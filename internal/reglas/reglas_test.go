package reglas

import (
	"slices"
	"testing"
)

func valor[T comparable](t *testing.T, entrada string, got *T, err error, want T) {
	t.Helper()
	if err != nil || got == nil {
		t.Fatalf("%q: valor ausente o error %v", entrada, err)
	}
	if *got != want {
		t.Errorf("%q: se obtuvo %v, se esperaba %v", entrada, *got, want)
	}
}

func TestFechaISO(t *testing.T) {
	for entrada, want := range map[string]string{"04/05/2026": "2026-05-04", "12/31/2025": "2025-12-31", "29/02/2024": "2024-02-29"} {
		got, err := FechaISO(entrada)
		valor(t, entrada, got, err, want)
	}
	for _, s := range []string{"29/02/2025", "31/04/2026"} {
		if _, err := FechaISO(s); err == nil {
			t.Errorf("fecha imposible aceptada: %s", s)
		}
	}
}

func TestVacios(t *testing.T) {
	for _, s := range []string{"", " ", " NA ", "null", "-"} {
		f, e1 := FechaISO(s)
		i, e2 := Entero(s)
		r, e3 := Real(s)
		b, e4 := Booleano(s)
		if !EsVacio(s) || Texto(s) != nil || Plataforma(s) != nil || f != nil || i != nil || r != nil || b != nil || e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			t.Errorf("marcador mal interpretado: %q", s)
		}
	}
}

func TestNumeros(t *testing.T) {
	i, e := Entero("1,234")
	valor(t, "1,234", i, e, 1234)
	if _, e := Entero("1.5"); e == nil {
		t.Error("aceptó un entero fraccionario")
	}
	r, e := Real("-0,75")
	valor(t, "-0,75", r, e, -0.75)
	if _, e := Real("1,2,3"); e == nil {
		t.Error("aceptó un decimal mal formado")
	}
}

func TestCategorias(t *testing.T) {
	for s, w := range map[string]bool{" Sí ": true, "0": false, "false": false, "1": true} {
		g, e := Booleano(s)
		valor(t, s, g, e, w)
	}
	if _, e := Booleano("quizá"); e == nil {
		t.Error("booleano desconocido aceptado")
	}
	for s, w := range map[string]string{"Activa": "activo", "en riesgo": "en_riesgo", "inactive": "inactivo"} {
		g, e := Estatus(s)
		if e != nil || g != w {
			t.Errorf("Estatus(%q) = %q, %v", s, g, e)
		}
	}
	if _, e := Estatus("pendiente"); e == nil {
		t.Error("estatus desconocido aceptado")
	}
	for s, w := range map[string]string{" tg ": "Telegram", "X": "Twitter/X", "ig": "Instagram"} {
		valor(t, s, Plataforma(s), nil, w)
	}
	for s, w := range map[string]string{"Comentario": "comentario", "like": "reaccion", "MSG": "mensaje", "votación": "encuesta", "foto": "otro"} {
		if g := TipoInteraccion(s); g != w {
			t.Errorf("TipoInteraccion(%q) = %q", s, g)
		}
	}
}

func TestListaYGeo(t *testing.T) {
	if g := SepararLista("Streaming/Contenido|#Arte;arte;JUEGO"); !slices.Equal(g, []string{"streaming/contenido", "arte", "juego"}) {
		t.Errorf("lista = %q", g)
	}
	for s, w := range map[string]bool{"Ciudad": true, "Código postal": true, "zona-horaria": true, "origen_latitud": true, "plataforma": false, "tipo": false} {
		if EsColumnaGeografica(s) != w {
			t.Errorf("clasificación incorrecta: %q", s)
		}
	}
}
