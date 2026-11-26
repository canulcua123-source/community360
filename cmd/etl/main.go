// ETL de Community 360 — Fase 2: limpieza, procesamiento y carga en Couchbase Capella.
//
//	go run ./cmd/etl                 # procesa data/raw y carga en Capella
//	go run ./cmd/etl -sin-carga      # solo genera archivos depurados, cuarentena y bitácora
//	go run ./cmd/etl -interacciones ruta.csv -fecha-corte 2026-11-23
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/etl"
)

func main() {
	var (
		rutaUsuarios = flag.String("usuarios", "data/raw/comunidad_virtual_usuarios.csv", "CSV del padrón")
		rutaInter    = flag.String("interacciones", "data/raw/comunidad_virtual_1000_interacciones.csv", "CSV de interacciones")
		fechaCorte   = flag.String("fecha-corte", time.Now().Format("2006-01-02"), "fechas posteriores se envían a cuarentena")
		sinCarga     = flag.Bool("sin-carga", false, "no conectar con Capella")
		salida       = flag.String("salida", "data", "carpeta de salida")
	)
	flag.Parse()
	cargarEnv(".env")

	inicio := time.Now()
	sufijo := make([]byte, 3)
	_, _ = rand.Read(sufijo)
	lote := "etl-" + inicio.Format("20060102-150405") + "-" + hex.EncodeToString(sufijo) // único aunque coincidan en el segundo
	fmt.Printf("\nCommunity 360 · ETL en Go · lote %s · fecha de corte %s\n\n", lote, *fechaCorte)
	for _, d := range []string{"clean", "rejected", "bitacora"} {
		must(os.MkdirAll(filepath.Join(*salida, d), 0o755))
	}

	// ---- Usuarios -------------------------------------------------------------------------
	filasU, colsU, err := etl.LeerCSV(*rutaUsuarios)
	must(err)
	faltantes := faltan(colsU, etl.ColumnasUsuario)
	if len(faltantes) > 0 {
		must(fmt.Errorf("el CSV de usuarios no tiene las columnas: %s", strings.Join(faltantes, ", ")))
	}
	antesU := etl.Perfil(filasU, etl.ColumnasUsuario)
	U := etl.ProcesarUsuarios(filasU, *fechaCorte, lote)
	filasCSV := make([][]string, 0, len(U.Aceptados))
	depurados := make([]map[string]string, 0, len(U.Aceptados))
	for _, u := range U.Aceptados {
		f := u.FilaCSV()
		filasCSV = append(filasCSV, f)
		m := map[string]string{}
		for i, c := range etl.ColumnasUsuario {
			m[c] = f[i]
		}
		depurados = append(depurados, m)
	}
	despuesU := etl.Perfil(depurados, etl.ColumnasUsuario)
	must(etl.EscribirCSV(filepath.Join(*salida, "clean/usuarios_depurados.csv"), etl.ColumnasUsuario, filasCSV))
	enc, rech := etl.FilasRechazo(U.Rechazados, etl.ColumnasUsuario)
	must(etl.EscribirCSV(filepath.Join(*salida, "rejected/cuarentena_usuarios.csv"), enc, rech))
	must(etl.EscribirJSON(filepath.Join(*salida, "clean/usuarios_documentos.json"), U.Aceptados))

	porID := map[string]etl.Usuario{}
	for _, u := range U.Aceptados {
		porID[u.IDUsuario] = u
	}
	enCuarentena := map[string]bool{}
	for _, r := range U.Rechazados {
		enCuarentena[strings.ToUpper(strings.TrimSpace(r.Registro["id_usuario"]))] = true
	}

	// ---- Interacciones --------------------------------------------------------------------
	var I etl.ResultadoInteracciones
	var antesI, despuesI *etl.PerfilCalidad
	hayInter := existe(*rutaInter)
	if hayInter {
		filasI, colsI, err := etl.LeerCSV(*rutaInter)
		must(err)
		p := etl.Perfil(filasI, colsI)
		antesI = &p
		I = etl.ProcesarInteracciones(filasI, colsI, porID, enCuarentena, *fechaCorte, lote)
		enc, filas := etl.FilasInteracciones(I.Aceptadas)
		must(etl.EscribirCSV(filepath.Join(*salida, "clean/interacciones_depuradas.csv"), enc, filas))
		mapas := make([]map[string]string, 0, len(filas))
		for _, f := range filas {
			m := map[string]string{}
			for i, c := range enc {
				m[c] = f[i]
			}
			mapas = append(mapas, m)
		}
		d := etl.Perfil(mapas, enc)
		despuesI = &d
		enc2, rech2 := etl.FilasRechazo(I.Rechazadas, colsI)
		must(etl.EscribirCSV(filepath.Join(*salida, "rejected/cuarentena_interacciones.csv"), enc2, rech2))
	} else {
		fmt.Printf("⚠  No se encontró %s: se procesa solo el padrón.\n\n", *rutaInter)
	}

	// ---- Ejemplo anonimizado --------------------------------------------------------------
	var ejemplo map[string]any
	for i, u := range U.Aceptados {
		if !u.ConsentimientoDatos {
			_ = i
			for _, f := range filasU {
				if strings.EqualFold(strings.TrimSpace(f["id_usuario"]), u.IDUsuario) {
					// el "antes" también se enmascara: la bitácora se persiste y no puede contener la ubicación
					ejemplo = map[string]any{"antes_csv": etl.EnmascararGeoUsuario(f), "despues_documento": u,
						"nota": "los campos marcados como retirados tenían valor en el CSV original y se eliminaron"}
					break
				}
			}
			break
		}
	}

	bit := map[string]any{
		"lote": lote, "inicio": inicio.Format(time.RFC3339), "fecha_corte": *fechaCorte,
		"archivos":            map[string]any{"usuarios": filepath.Base(*rutaUsuarios), "interacciones": map[bool]any{true: filepath.Base(*rutaInter), false: nil}[hayInter]},
		"usuarios":            map[string]any{"bitacora": U.Bitacora, "sin_consentimiento": U.SinConsentimiento, "valores_geo_eliminados": U.GeoEliminados},
		"calidad":             map[string]any{"usuarios": map[string]any{"antes": antesU, "despues": despuesU}, "interacciones": map[string]any{"antes": antesI, "despues": despuesI}},
		"ejemplo_anonimizado": ejemplo,
	}
	if hayInter {
		bit["interacciones"] = map[string]any{"bitacora": I.Bitacora, "mapeo_columnas": I.Mapeo, "huerfanas": I.Huerfanas, "valores_geo_eliminados": I.GeoEliminados}
	}

	// ---- Carga en Capella -----------------------------------------------------------------
	if !*sinCarga {
		cfg, err := capella.ConfigDesdeEntorno()
		must(err)
		fmt.Println("Conectando a Couchbase Capella (TLS)…")
		cl, err := capella.Conectar(cfg)
		must(err)
		defer cl.Cerrar()
		avisos, err := cl.PrepararEsquema()
		must(err)
		for _, a := range avisos {
			fmt.Println("  aviso:", a)
		}
		var cargas []capella.ResultadoCarga
		detener := func(r capella.ResultadoCarga) {
			cargas = append(cargas, r)
			fmt.Printf("  %-14s enviados %5d · confirmados %5d · fallidos %d\n", r.Coleccion, r.Enviados, r.Confirmados, r.Fallidos)
			if r.Fallidos > 0 {
				bit["carga"] = map[string]any{"operaciones": cargas, "estado": "abortada"}
				_ = etl.EscribirJSON(filepath.Join(*salida, "bitacora", lote+".json"), bit)
				for _, e := range r.Errores {
					fmt.Fprintln(os.Stderr, "   ", e)
				}
				must(fmt.Errorf("%d escrituras fallidas en %s: carga detenida para no dejar referencias incompletas", r.Fallidos, r.Coleccion))
			}
		}
		docsU := make([]capella.Documento, len(U.Aceptados))
		for i, u := range U.Aceptados {
			docsU[i] = capella.Documento{Clave: u.Clave(), Valor: u}
		}
		detener(cl.Upsert("usuarios", docsU)) // primero el padrón: las interacciones dependen de él
		docsI := make([]capella.Documento, len(I.Aceptadas))
		for i, x := range I.Aceptadas {
			docsI[i] = capella.Documento{Clave: x.Clave(), Valor: x}
		}
		detener(cl.Upsert("interacciones", docsI))
		var docsQ []capella.Documento
		for _, r := range append(append([]etl.Rechazo{}, U.Rechazados...), I.Rechazadas...) {
			docsQ = append(docsQ, capella.Documento{Clave: fmt.Sprintf("cuarentena::%s::%s::%d", r.Lote, r.Origen, r.FilaOrigen), Valor: r})
		}
		detener(cl.Upsert("cuarentena", docsQ))

		esperado := map[string]int{"lote_usuarios": len(docsU), "lote_interacciones": len(docsI), "lote_cuarentena": len(docsQ),
			"sin_consentimiento_con_geo": 0, "interacciones_sin_consentimiento_con_geo": 0, "interacciones_huerfanas": 0,
			"usuarios_coordenadas_en_cero": 0}
		ver, err := cl.Verificar(context.Background(), lote)
		if err != nil {
			bit["carga"] = map[string]any{"operaciones": cargas, "estado": "verificacion_fallida", "error": err.Error()}
			_ = etl.EscribirJSON(filepath.Join(*salida, "bitacora", lote+".json"), bit)
			must(err)
		}
		var diferencias []string
		for k, want := range esperado {
			if got := ver.Valores[k]; got != want {
				diferencias = append(diferencias, fmt.Sprintf("%s: esperado %d, Capella %d", k, want, got))
			}
		}
		sort.Strings(diferencias)
		bit["fin"] = time.Now().Format(time.RFC3339)
		bit["carga"] = map[string]any{"bucket": cfg.Bucket, "scope": cfg.Scope, "operaciones": cargas, "verificacion": ver,
			"esperado": esperado, "diferencias": diferencias, "avisos": avisos}
		rb := cl.Upsert("bitacora_etl", []capella.Documento{{Clave: "bitacora::" + lote, Valor: bit}})
		cargas = append(cargas, rb)
		if rb.Fallidos > 0 {
			diferencias = append(diferencias, "no se pudo guardar la bitácora en Capella: "+strings.Join(rb.Errores, "; "))
		}
		bit["carga"].(map[string]any)["operaciones"] = cargas
		bit["carga"].(map[string]any)["diferencias"] = diferencias
		fmt.Println("Verificación SQL++ en Capella (consistencia request_plus):")
		claves := make([]string, 0, len(ver.Valores))
		for k := range ver.Valores {
			claves = append(claves, k)
		}
		sort.Strings(claves)
		for _, k := range claves {
			fmt.Printf("  %-30s %d\n", k, ver.Valores[k])
		}
		if len(diferencias) > 0 {
			bit["carga"].(map[string]any)["estado"] = "con_diferencias"
			_ = etl.EscribirJSON(filepath.Join(*salida, "bitacora", lote+".json"), bit)
			must(fmt.Errorf("la verificación no coincide: %s", strings.Join(diferencias, "; ")))
		}
		fmt.Println("  ✓ conteos del lote, privacidad e integridad referencial verificados")
	}
	bit["fin"] = time.Now().Format(time.RFC3339)
	must(etl.EscribirJSON(filepath.Join(*salida, "bitacora", lote+".json"), bit))
	must(etl.EscribirJSON(filepath.Join(*salida, "bitacora", "ultima.json"), bit))

	fila := func(n string, b *etl.Bitacora) {
		if b == nil {
			b = &etl.Bitacora{}
		}
		fmt.Printf("%-14s recibidos %5d · aceptados %5d · transformados %5d · rechazados %5d\n", n, b.Recibidos, b.Aceptados, b.Transformados, b.Rechazados)
	}
	fmt.Println()
	fila("usuarios", U.Bitacora)
	fila("interacciones", I.Bitacora)
	fmt.Printf("sin consentimiento: %d usuarios · %d valores geográficos eliminados\n", U.SinConsentimiento, U.GeoEliminados)
	fmt.Printf("bitácora: %s\n\n", filepath.Join(*salida, "bitacora", lote+".json"))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func existe(p string) bool { _, err := os.Stat(p); return err == nil }

func faltan(tiene, quiere []string) []string {
	s := map[string]bool{}
	for _, c := range tiene {
		s[c] = true
	}
	var out []string
	for _, c := range quiere {
		if !s[c] {
			out = append(out, c)
		}
	}
	return out
}

// cargarEnv lee un archivo .env simple (CLAVE=valor) sin sobrescribir variables ya definidas.
func cargarEnv(ruta string) {
	f, err := os.Open(ruta)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}
