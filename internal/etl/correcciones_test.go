package etl

import (
	"strings"
	"testing"

	"github.com/canuljesus/community360/internal/reglas"
)

// Pruebas de regresión para los hallazgos de la revisión de Codex.

func padronPrueba(t *testing.T) (map[string]Usuario, []map[string]string) {
	t.Helper()
	filas, _, err := LeerCSV("../../data/raw/comunidad_virtual_usuarios.csv")
	if err != nil {
		t.Fatal(err)
	}
	r := ProcesarUsuarios(filas, "2026-11-23", "lote-prueba")
	m := map[string]Usuario{}
	for _, u := range r.Aceptados {
		m[u.IDUsuario] = u
	}
	return m, filas
}

func TestCuarentenaUsuarioSinConsentimientoNoConservaGeo(t *testing.T) {
	fila := map[string]string{"id_usuario": "U900001", "alias": "", "pais": "México", "ciudad": "Mérida", "latitud": "20.9",
		"longitud": "-89.6", "estado": "Yucatán", "zona_horaria": "America/Merida", "consentimiento_datos": "no", "estatus": "activo"}
	r := ProcesarUsuarios([]map[string]string{fila}, "2026-11-23", "l")
	if len(r.Rechazados) != 1 {
		t.Fatalf("se esperaba 1 rechazo, hubo %d", len(r.Rechazados))
	}
	for _, g := range reglas.CamposGeoUsuario {
		if v := r.Rechazados[0].Registro[g]; v != reglas.Enmascarado {
			t.Errorf("%s en cuarentena = %q, se esperaba enmascarado", g, v)
		}
	}
	if fila["ciudad"] != "Mérida" {
		t.Error("se modificó el registro original en memoria")
	}
}

func TestUbicacionEnEtiquetasYExtraSinConsentimiento(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	cols := []string{"id_interaccion", "id_usuario", "fecha_hora", "tipo", "contenido", "etiquetas", "nota"}
	filas := []map[string]string{
		{"id_interaccion": "A1", "id_usuario": "U000004", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "hola", "etiquetas": "evento|Mérida"},
		{"id_interaccion": "A2", "id_usuario": "U000004", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "hola 2", "nota": "nos vemos en Guadalajara"},
		{"id_interaccion": "A3", "id_usuario": "U000001", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "Estoy en Mérida"},
	}
	r := ProcesarInteracciones(filas, cols, usuarios, nil, "2026-11-23", "l")
	if len(r.Aceptadas) != 1 || r.Aceptadas[0].IDInteraccion != "A3" {
		t.Fatalf("solo debía aceptarse A3 (usuario con consentimiento); aceptadas=%v", r.Aceptadas)
	}
	for _, q := range r.Rechazadas {
		todo := strings.ToLower(strings.Join([]string{q.Registro["etiquetas"], q.Registro["nota"], q.Registro["contenido"]}, " "))
		if strings.Contains(todo, "mérida") || strings.Contains(todo, "guadalajara") {
			t.Errorf("la cuarentena conserva el lugar: %v", q.Registro)
		}
	}
}

func TestDuplicadosIndependientesDelOrden(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	cols := []string{"id_interaccion", "id_usuario", "fecha_hora", "tipo", "contenido", "plataforma"}
	a := map[string]string{"id_interaccion": "D1", "id_usuario": "U000001", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "x", "plataforma": "Discord"}
	b := map[string]string{"id_interaccion": "D1", "id_usuario": "U000001", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "y", "plataforma": "Discord"}
	c := map[string]string{"id_interaccion": "D2", "id_usuario": "U000001", "fecha_hora": "2026-11-20", "tipo": "mensaje", "contenido": "x", "plataforma": "Telegram"}
	for _, orden := range [][]map[string]string{{a, b, c}, {b, a, c}} {
		r := ProcesarInteracciones(orden, cols, usuarios, nil, "2026-11-23", "l")
		if len(r.Aceptadas) != 1 || r.Aceptadas[0].IDInteraccion != "D2" {
			t.Errorf("D1 contradictorio debe ir completo a cuarentena y D2 (otra plataforma) aceptarse; aceptadas=%d", len(r.Aceptadas))
		}
		if r.Bitacora.MotivosRechazo["id_interaccion repetido con datos contradictorios"] != 2 {
			t.Errorf("motivos: %v", r.Bitacora.MotivosRechazo)
		}
	}
}

func TestFilaConCamposDeMasVaACuarentena(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	fila := map[string]string{"id_interaccion": "F1", "id_usuario": "U000001", "fecha_hora": "2026-11-20", "tipo": "mensaje", CampoMalFormado: "6 campos, se esperaban 5"}
	r := ProcesarInteracciones([]map[string]string{fila}, []string{"id_interaccion", "id_usuario", "fecha_hora", "tipo", "contenido"}, usuarios, nil, "2026-11-23", "l")
	if len(r.Aceptadas) != 0 || len(r.Rechazadas) != 1 || !strings.Contains(r.Rechazadas[0].Motivo, "mal formada") {
		t.Fatalf("fila mal formada aceptada: %+v", r.Rechazadas)
	}
}

func TestFechaSoloTNoProvocaPanico(t *testing.T) {
	if _, err := reglas.FechaHoraISO("T", ""); err == nil {
		t.Error("se esperaba error para 'T'")
	}
}

func TestEnteroConComaAmbigua(t *testing.T) {
	if _, err := reglas.Entero("1,5"); err == nil {
		t.Error("'1,5' debe rechazarse por ambiguo")
	}
	if n, err := reglas.Entero("1,234"); err != nil || *n != 1234 {
		t.Errorf("'1,234' = %v, %v", n, err)
	}
}

func TestMencionesDeterministas(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	l := CatalogoLugares(usuarios)
	for i := 0; i < 20; i++ {
		if got := strings.Join(l.Menciones("Mérida y Guadalajara"), ","); got != "guadalajara,merida" {
			t.Fatalf("menciones = %q", got)
		}
	}
}
