package etl

import (
	"slices"
	"strings"
	"testing"
)

func TestPadronEInteracciones(t *testing.T) {
	const corte = "2026-11-23"
	const lote = "prueba"
	filas, _, err := LeerCSV("../../data/raw/comunidad_virtual_usuarios.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(filas) != 1068 {
		t.Fatalf("padrón: %d filas", len(filas))
	}
	// Introducir una copia exacta solo en memoria para ejercitar la rama de deduplicación.
	u := ProcesarUsuarios(append(filas, filas[0]), corte, lote)
	b := u.Bitacora
	if b.Recibidos != 1069 || b.DuplicadosEliminados != 1 || b.Aceptados != 1068 || b.Rechazados != 0 || b.Recibidos != b.Aceptados+b.Rechazados+b.DuplicadosEliminados {
		t.Fatalf("bitácora usuarios: %+v", b)
	}
	usuarios := map[string]Usuario{}
	for _, v := range u.Aceptados {
		usuarios[v.IDUsuario] = v
	}
	sinConsentimiento, sinCoordenadas := 0, 0
	for _, f := range filas {
		id := f["id_usuario"]
		v, ok := usuarios[id]
		if !ok {
			t.Fatalf("usuario ausente: %s", id)
		}
		if f["consentimiento_datos"] == "no" {
			sinConsentimiento++
			if v.ConsentimientoDatos || v.Ubicacion != nil {
				t.Errorf("%s conserva ubicación o cambió su consentimiento", id)
			}
		} else if f["latitud"] == "" && f["longitud"] == "" {
			sinCoordenadas++
			if v.Ubicacion != nil && (v.Ubicacion.Latitud != nil || v.Ubicacion.Longitud != nil) {
				t.Errorf("%s recibió coordenadas", id)
			}
		}
	}
	if sinConsentimiento != 171 || sinCoordenadas != 104 {
		t.Fatalf("casos del padrón: sin consentimiento %d, consentidos sin coordenadas %d", sinConsentimiento, sinCoordenadas)
	}
	eventos, cols, err := LeerCSV("testdata/interacciones_prueba.csv")
	if err != nil {
		t.Fatal(err)
	}
	r := ProcesarInteracciones(eventos, cols, usuarios, nil, corte, lote)
	b = r.Bitacora
	if b.Recibidos != 40 || b.Aceptados != 34 || b.Rechazados != 6 || b.Recibidos != b.Aceptados+b.Rechazados || len(r.Rechazadas) != 6 || len(r.Aceptadas) != 34 || r.Huerfanas != 1 || b.DuplicadosEliminados != 2 {
		t.Fatalf("bitácora interacciones: %+v, huérfanas %d", b, r.Huerfanas)
	}
	motivos := map[int]string{3: "inexistente", 4: "fecha", 5: "sentimiento", 6: "ubicación", 40: "duplicado exacto", 41: "duplicado exacto"}
	for _, q := range r.Rechazadas {
		m, ok := motivos[q.FilaOrigen]
		if !ok || !strings.Contains(q.Motivo, m) || q.Tipo != "cuarentena" || q.Registro["id_interaccion"] != eventos[q.FilaOrigen-2]["id_interaccion"] {
			t.Errorf("rechazo inesperado en fila %d: %q", q.FilaOrigen, q.Motivo)
		}
		delete(motivos, q.FilaOrigen)
	}
	vistos := map[string]bool{}
	for _, x := range r.Aceptadas {
		if vistos[x.IDInteraccion] {
			t.Errorf("aceptado repetido %s", x.IDInteraccion)
		}
		vistos[x.IDInteraccion] = true
		_, ciudad := x.Extra["ciudad"]
		ciudad = ciudad || (x.Ubicacion != nil && x.Ubicacion.Ciudad != nil)
		if x.IDUsuario == "U000004" {
			if ciudad || x.IDInteraccion != "S01" {
				t.Errorf("privacidad %s: ciudad presente=%t", x.IDInteraccion, ciudad)
			}
		} else if !ciudad {
			t.Errorf("%s perdió su columna consentida", x.IDInteraccion)
		}
		if !slices.Equal(x.Etiquetas, []string{"arte", "juego", "streaming/contenido"}) || x.FechaHora != "2026-11-21T00:00:00" {
			t.Errorf("normalización %s: %q %q", x.IDInteraccion, x.Etiquetas, x.FechaHora)
		}
	}
	if !vistos["S01"] || !vistos["S37"] || !vistos["S38"] || len(motivos) != 0 {
		t.Error("faltan casos esperados")
	}
}

func TestEtiquetaGeograficaSinConsentimiento(t *testing.T) {
	fila := map[string]string{"id_usuario": "U000004", "fecha": "2026-11-21", "etiquetas": "Mérida"}
	ciudad := "Mérida"
	usuarios := map[string]Usuario{"U000004": {}, "U000001": {ConsentimientoDatos: true, Ubicacion: &Ubicacion{Ciudad: &ciudad}}}
	r := ProcesarInteracciones([]map[string]string{fila}, []string{"id_usuario", "fecha", "etiquetas"}, usuarios, nil, "2026-11-23", "prueba")
	for _, x := range r.Aceptadas {
		if slices.Contains(x.Etiquetas, "mérida") {
			t.Fatal("se aceptó la etiqueta geográfica sin consentimiento")
		}
	}
}
