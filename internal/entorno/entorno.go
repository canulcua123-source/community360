// Package entorno carga variables desde un archivo .env sin sobrescribir las ya definidas.
package entorno

import (
	"bufio"
	"os"
	"strings"
)

func Cargar(ruta string) {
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
			_ = os.Setenv(k, v)
		}
	}
}

// Valor devuelve la variable o un valor por defecto.
func Valor(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
