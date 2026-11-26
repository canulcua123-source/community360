//go:build e2e

package api

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/canuljesus/community360/internal/auth"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/entorno"
)

// Datos reales de Capella con cuentas en memoria. Solo existe al compilar las pruebas con -tags e2e.
type conCuentas struct {
	*capella.Cliente
	hash string
}

func (c conCuentas) Cuenta(_ context.Context, u string) (capella.Cuenta, error) {
	if u == "e2e-lector" {
		return capella.Cuenta{Usuario: u, Hash: c.hash, Rol: "analista", Activa: true}, nil
	}
	if u == "e2e-operador" {
		return capella.Cuenta{Usuario: u, Hash: c.hash, Rol: "operador", Activa: true}, nil
	}
	return capella.Cuenta{}, capella.ErrNoExiste
}

func TestServidorE2E(t *testing.T) {
	pw := os.Getenv("E2E_PASSWORD")
	if len(pw) < 16 {
		t.Skip("falta E2E_PASSWORD")
	}
	entorno.Cargar("../../.env")
	cfg, err := capella.ConfigDesdeEntorno()
	if err != nil {
		t.Fatal(err)
	}
	cl, err := capella.Conectar(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Cerrar()
	h, _ := auth.Hash(pw)
	s, err := Nuevo(conCuentas{cl, h}, Config{Hosts: []string{"localhost:3361"}, Origenes: []string{"http://localhost:3361"}, Web: "../../web/dist"}, slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err != nil {
		t.Fatal(err)
	}
	hd, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Addr: "127.0.0.1:3361", Handler: hd}
	go func() { time.Sleep(4 * time.Minute); srv.Close() }()
	go func() {
		for {
			if _, err := os.Stat(os.Getenv("E2E_FIN")); err == nil {
				srv.Close()
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
	}()
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		t.Fatal(err)
	}
}
