package etl

import (
	"regexp"
	"sort"
	"strings"

	"github.com/canuljesus/community360/internal/reglas"
	"golang.org/x/text/unicode/norm"
)

// EnmascararGeoUsuario devuelve una copia del registro del padrón sin valores geográficos.
// Se aplica cuando el consentimiento es "no" o no se pudo determinar (privacidad por defecto).
func EnmascararGeoUsuario(c map[string]string) map[string]string {
	if cons, err := reglas.Booleano(c["consentimiento_datos"]); err == nil && cons != nil && *cons {
		return c
	}
	out := make(map[string]string, len(c))
	for k, v := range c {
		out[k] = v
	}
	for _, g := range reglas.CamposGeoUsuario {
		if !reglas.EsVacio(out[g]) {
			out[g] = reglas.Enmascarado
		}
	}
	return out
}

// Lugares es el catálogo ordenado de ciudades y estados del padrón para revisar texto libre.
type Lugares []*regexp.Regexp

// CatalogoLugares reúne ciudades y estados conocidos (orden determinista).
func CatalogoLugares(usuarios map[string]Usuario) Lugares {
	return CatalogoLugaresCon(usuarios, nil)
}

// CatalogoLugaresCon añade los lugares que aparecen en las columnas geográficas de otras filas.
func CatalogoLugaresCon(usuarios map[string]Usuario, filas []map[string]string) Lugares {
	set := map[string]bool{}
	for _, f := range filas {
		for _, col := range []string{"pais", "estado", "ciudad"} {
			if p := reglas.Texto(f[col]); p != nil && len([]rune(*p)) >= 4 {
				set[reglas.SinAcentos(strings.ToLower(*p))] = true
			}
		}
	}
	for _, u := range usuarios {
		if u.Ubicacion == nil {
			continue
		}
		for _, p := range []*string{u.Ubicacion.Ciudad, u.Ubicacion.Estado, u.Ubicacion.Pais} {
			if p != nil && len([]rune(*p)) >= 4 {
				set[reglas.SinAcentos(strings.ToLower(*p))] = true
			}
		}
	}
	nombres := make([]string, 0, len(set))
	for n := range set {
		nombres = append(nombres, n)
	}
	// los nombres más largos primero para que "ciudad de mexico" gane a "mexico"
	sort.Slice(nombres, func(i, j int) bool {
		if len(nombres[i]) != len(nombres[j]) {
			return len(nombres[i]) > len(nombres[j])
		}
		return nombres[i] < nombres[j]
	})
	out := make(Lugares, len(nombres))
	for i, n := range nombres {
		out[i] = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(n) + `\b`)
	}
	return out
}

// Menciones devuelve, ordenados, los lugares que aparecen en el texto.
func (l Lugares) Menciones(texto string) []string {
	t := reglas.SinAcentos(strings.ToLower(norm.NFC.String(texto)))
	var out []string
	for _, re := range l {
		if m := re.FindString(t); m != "" {
			out = append(out, m)
			t = re.ReplaceAllString(t, " ")
		}
	}
	sort.Strings(out)
	return out
}

// Enmascarar sustituye las menciones de lugares en un texto (se compara sin acentos).
func (l Lugares) Enmascarar(texto string) string {
	if texto == "" {
		return texto
	}
	texto = norm.NFC.String(texto) // "E\u0301" -> "É" para alinear posiciones
	plano := reglas.SinAcentos(texto)
	if len([]rune(plano)) != len([]rune(texto)) {
		// no se pueden alinear posiciones: si hay una mención, se retira el campo completo
		if len(l.Menciones(texto)) > 0 {
			return "[texto retirado por privacidad]"
		}
		return texto
	}
	for _, re := range l {
		locs := re.FindAllStringIndex(plano, -1)
		for k := len(locs) - 1; k >= 0; k-- {
			// mapear índices de bytes del texto plano a runas y luego al original
			ini := len([]rune(plano[:locs[k][0]]))
			fin := len([]rune(plano[:locs[k][1]]))
			r := []rune(texto)
			texto = string(r[:ini]) + "[lugar retirado]" + string(r[fin:])
			pr := []rune(plano)
			plano = string(pr[:ini]) + "[lugar retirado]" + string(pr[fin:])
		}
	}
	return texto
}

// EnmascararInteraccion quita columnas geográficas y menciones de lugares de un registro crudo.
func (l Lugares) EnmascararInteraccion(c map[string]string) map[string]string {
	out := make(map[string]string, len(c))
	for k, v := range c {
		switch {
		case reglas.EsVacio(v):
			out[k] = v
		case reglas.EsColumnaGeografica(k):
			out[k] = reglas.Enmascarado
		default:
			out[k] = l.Enmascarar(v)
		}
	}
	return out
}
