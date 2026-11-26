package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHash(t *testing.T) {
	a, _ := Hash("una clave larga")
	b, _ := Hash("una clave larga")
	if a == b || !strings.HasPrefix(a, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Error(a)
	}
	if ok, _ := Verificar("una clave larga", a); !ok {
		t.Error("no verifica")
	}
	if ok, _ := Verificar("otra", a); ok {
		t.Error("acepta otra")
	}
	for _, m := range []string{"", "texto", strings.Replace(a, "m=19456", "m=4000000000", 1), strings.Replace(a, "t=2", "t=0", 1)} {
		if ok, err := Verificar("una clave larga", m); ok || err == nil {
			t.Errorf("aceptó %.30s", m)
		}
	}
}

func TestExpiracion(t *testing.T) {
	s := NuevasSesiones()
	now := time.Now()
	s.ahora = func() time.Time { return now }
	var cerradas int
	s.AlCerrar = func(string) { cerradas++ }
	tok, x, _ := s.Crear("a", "analista", false)
	for range 3 { // la actividad renueva
		now = now.Add(20 * time.Minute)
		if _, ok := s.Validar(tok); !ok {
			t.Fatal("expiró con actividad")
		}
	}
	now = now.Add(20 * time.Minute)
	if !s.Vigente(x.ID) {
		t.Error("vigente")
	}
	now = now.Add(11 * time.Minute) // Vigente no renueva
	if _, ok := s.Validar(tok); ok || cerradas != 1 {
		t.Error("no expiró por inactividad")
	}
	tok, _, _ = s.Crear("a", "analista", false)
	for range 23 {
		now = now.Add(20 * time.Minute)
		s.Validar(tok)
	}
	now = now.Add(21 * time.Minute)
	if _, ok := s.Validar(tok); ok {
		t.Error("superó el tope absoluto de 8 h")
	}
	for range 15 {
		s.Crear("b", "analista", false)
	}
	if len(s.m) > 10 {
		t.Error("sin tope por usuario", len(s.m))
	}
}
