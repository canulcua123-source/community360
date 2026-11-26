package etl

import "testing"

func TestSegundaRondaPrivacidad(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	for _, ciudad := range []string{"MÉRIDA", "ME\u0301RIDA"} {
		fila := map[string]string{"id_usuario": "U000004", "fecha_hora": "2026-11-20", "contenido": ciudad}
		r := ProcesarInteracciones([]map[string]string{fila}, []string{"id_usuario", "fecha_hora", "contenido"}, usuarios, nil, "2026-11-23", "l")
		if len(r.Rechazadas) != 1 || r.Rechazadas[0].Registro["contenido"] != "[lugar retirado]" {
			t.Errorf("%q: se esperaba una mención retirada, obtenido %+v", ciudad, r.Rechazadas)
		}
	}
	fila := map[string]string{"id_usuario": "U000004", "fecha_hora": "2026-11-20", "plataforma": "Mérida"}
	r := ProcesarInteracciones([]map[string]string{fila}, []string{"id_usuario", "fecha_hora", "plataforma"}, usuarios, nil, "2026-11-23", "l")
	if len(r.Aceptadas) > 0 {
		t.Errorf("aceptó plataforma %q", *r.Aceptadas[0].Plataforma)
	}
}

func TestSegundaRondaFirma(t *testing.T) {
	usuarios, _ := padronPrueba(t)
	for _, inverso := range []bool{false, true} {
		a := map[string]string{"id_usuario": "U000001", "id_interaccion": "D1", "fecha_hora": "2026-11-20", "a": "1|b=2"}
		b := map[string]string{"id_usuario": "U000001", "id_interaccion": "D1", "fecha_hora": "2026-11-20", "a": "1", "b": "2"}
		if inverso {
			a, b = b, a
		}
		r := ProcesarInteracciones([]map[string]string{a, b}, []string{"id_usuario", "id_interaccion", "fecha_hora", "a", "b"}, usuarios, nil, "2026-11-23", "l")
		if len(r.Aceptadas) > 0 {
			t.Errorf("aceptó una versión contradictoria: %#v", r.Aceptadas[0].Extra)
		}
	}
}
