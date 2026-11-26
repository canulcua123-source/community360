package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/canuljesus/community360/internal/etl"
)

func TestSaludNoNecesitaSesionNiRevelaDatos(t *testing.T) {
	ts, _, _ := montar(t)
	x, b := pedir(t, ts, "GET", "/healthz", "", "Host", "cualquiera.example")
	if x.StatusCode != 200 || b != "" {
		t.Errorf("salud = %d %q", x.StatusCode, b)
	}
}

func TestIPDetrasDelProxy(t *testing.T) {
	s := &Servidor{cfg: Config{SaltosIP: 1}}
	for xff, want := range map[string]string{"": "10.0.0.9", "203.0.113.5": "203.0.113.5", "1.1.1.1, 203.0.113.5": "203.0.113.5", "basura": "10.0.0.9"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.9:5000"
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		if got := s.ip(r); got != want {
			t.Errorf("XFF %q = %s, se esperaba %s (el cliente no debe elegir su IP)", xff, got, want)
		}
	}
	s.cfg.SaltosIP = 0
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:5000"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if s.ip(r) != "10.0.0.9" {
		t.Error("sin proxy se confió en X-Forwarded-For")
	}
}

type lento struct {
	Repo
	n     atomic.Int32
	falla atomic.Bool
}

func (l *lento) Usuarios(ctx context.Context) ([]etl.Usuario, error) {
	l.n.Add(1)
	time.Sleep(150 * time.Millisecond)
	if l.falla.Load() {
		return nil, errors.New("capella caída")
	}
	return []etl.Usuario{{IDUsuario: "U000001"}}, ctx.Err()
}

func TestPadronUnaCargaQueSobreviveCancelaciones(t *testing.T) {
	_, s, _ := montar(t)
	l := &lento{Repo: s.repo}
	s.repo = l
	cancelado, fin := context.WithCancel(context.Background())
	fin()
	if _, err := s.usuarios(cancelado); err == nil {
		t.Fatal("una petición cancelada debe salir de inmediato")
	}
	listo := make(chan error, 8)
	for range 8 {
		go func() { _, err := s.usuarios(context.Background()); listo <- err }()
	}
	for range 8 {
		if err := <-listo; err != nil {
			t.Fatal(err)
		}
	}
	if n := l.n.Load(); n != 1 {
		t.Errorf("se hicieron %d cargas; la cancelada debía aprovecharse y las simultáneas compartirse", n)
	}
	s.padMu.Lock()
	s.padExp = time.Time{}
	s.padMu.Unlock()
	l.falla.Store(true)
	if us, err := s.usuarios(context.Background()); err != nil || len(us) != 1 {
		t.Errorf("con Capella caída debía servir los últimos datos: %v %v", us, err)
	}
	s.padMu.Lock()
	s.padExp, s.padViejo = time.Time{}, time.Time{}
	s.padMu.Unlock()
	if _, err := s.usuarios(context.Background()); err == nil {
		t.Error("datos de más de 10 minutos no deben servirse")
	}
}

func TestCookieSeguraDetrasDeHTTPS(t *testing.T) {
	ts, s, _ := montar(t)
	s.cfg.TLS = true // como en Render: el balanceador termina HTTPS
	x, _ := pedir(t, ts, "POST", "/api/v1/auth/login", `{"usuario":"ana","password":"`+clavePrueba+`"}`)
	if x.StatusCode != 200 {
		t.Fatal(x.StatusCode)
	}
	c := x.Cookies()[0]
	if c.Name != "__Host-id" || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" {
		t.Errorf("cookie: %+v", c)
	}
	if x.Header.Get("Strict-Transport-Security") == "" {
		t.Error("falta HSTS")
	}
}
