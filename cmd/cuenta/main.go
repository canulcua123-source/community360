// Crea o actualiza una cuenta del dashboard en cuentas_acceso. La contraseña se pide sin mostrarla.
//
//	go run ./cmd/cuenta -usuario jesus -rol operador
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/canuljesus/community360/internal/auth"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/entorno"
	"golang.org/x/term"
)

func main() {
	u := flag.String("usuario", "", "3 a 32: minúsculas, números, . _ -")
	rol := flag.String("rol", "analista", "analista u operador")
	gen := flag.String("generar", "", "crear contraseña aleatoria y guardarla en este archivo (solo lectura para ti)")
	flag.Parse()
	if err := correr(*u, *rol, *gen); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func correr(u, rol, gen string) error {
	if !regexp.MustCompile(`^[a-z0-9._-]{3,32}$`).MatchString(u) || (rol != "analista" && rol != "operador") {
		return errors.New("usuario o rol inválido")
	}
	entorno.Cargar(".env")
	a, err := clave(gen != "")
	if err != nil {
		return err
	}
	h, err := auth.Hash(string(a))
	if err != nil {
		return err
	}
	cfg, err := capella.ConfigDesdeEntorno()
	if err != nil {
		return err
	}
	cl, err := capella.Conectar(cfg)
	if err != nil {
		return err
	}
	defer cl.Cerrar()
	ctx, fin := context.WithTimeout(context.Background(), 15*time.Second)
	defer fin()
	if err := cl.GuardarCuenta(ctx, capella.Cuenta{Tipo: "cuenta", Usuario: u, Hash: h, Rol: rol, Activa: true, Creada: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		return fmt.Errorf("no se guardó (¿existe la colección cuentas_acceso?): %w", err)
	}
	if gen != "" {
		if err := os.WriteFile(gen, []byte("usuario: "+u+"\ncontraseña: "+string(a)+"\n"), 0o600); err != nil {
			return err
		}
		if err := os.Chmod(gen, 0o600); err != nil {
			return err
		}
	}
	fmt.Printf("Cuenta %q (%s) guardada en Capella con Argon2id.\n", u, rol)
	return nil
}

func clave(generar bool) ([]byte, error) {
	if generar {
		b := make([]byte, 15)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		return []byte(base64.RawURLEncoding.EncodeToString(b)), nil
	}
	fmt.Print("Contraseña (mínimo 12 caracteres, no se muestra): ")
	a, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return nil, fmt.Errorf("se necesita una terminal interactiva: %w", err)
	}
	fmt.Print("Repítela: ")
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return nil, err
	}
	if string(a) != string(b) {
		return nil, errors.New("no coinciden")
	}
	if utf8.RuneCount(a) < auth.MinPassword || len(a) > auth.MaxPassword {
		return nil, fmt.Errorf("usa de %d a %d caracteres", auth.MinPassword, auth.MaxPassword)
	}
	return a, nil
}
