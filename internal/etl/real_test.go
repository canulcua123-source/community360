package etl

import (
	"testing"

	"github.com/canuljesus/community360/internal/reglas"
)

func TestColumnasDelCSVReal(t *testing.T) {
	for in, want := range map[string]string{"respuesta_encuesta": "encuesta", "rsvp_evento": "rsvp_evento", "respuesta": "comentario", "reaccion": "reaccion"} {
		if got := reglas.TipoInteraccion(in); got != want {
			t.Errorf("%s = %s, se esperaba %s", in, got, want)
		}
	}
	if reglas.EsColumnaGeografica("longitud_texto") || !reglas.EsColumnaGeografica("longitud") {
		t.Error("longitud_texto no es geográfica y longitud sí")
	}
	usuarios, _ := padronPrueba(t)
	filas, cols, err := LeerCSV("../../data/raw/comunidad_virtual_1000_interacciones.csv")
	if err != nil {
		t.Fatal(err)
	}
	r := ProcesarInteracciones(filas, cols, usuarios, nil, "2026-11-24", "l")
	if r.Mapeo["plataforma"] != "canal" || r.Mapeo["fecha_hora"] != "timestamp" || r.Mapeo["contenido"] != "texto" {
		t.Errorf("mapeo: %v", r.Mapeo)
	}
	if r.Huerfanas != 793 || len(r.Aceptadas)+len(r.Rechazadas) != 1000 {
		t.Errorf("huérfanas %d, total %d", r.Huerfanas, len(r.Aceptadas)+len(r.Rechazadas))
	}
	for _, x := range r.Aceptadas {
		if !usuarios[x.IDUsuario].ConsentimientoDatos && (x.Ubicacion != nil || x.Extra["ciudad"] != "") {
			t.Errorf("%s conserva ubicación", x.IDInteraccion)
		}
		if x.Plataforma == nil || x.LongitudTexto == nil || x.FechaHora[len(x.FechaHora)-1] != 'Z' {
			t.Errorf("%s incompleta: %+v", x.IDInteraccion, x)
		}
	}
}
