// Package reglas contiene las reglas de normalización y validación de Community 360.
// Son funciones puras: no leen archivos ni acceden a la base de datos.
package reglas

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// SinAcentos elimina diacríticos: "Yucatán" -> "Yucatan".
func SinAcentos(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	r, _, err := transform.String(t, s)
	if err != nil {
		return s
	}
	return r
}

var reSeparadoresClave = regexp.MustCompile(`[\s\-.]+`)

// NormalizarClave convierte un encabezado a minúsculas, sin acentos ni BOM, con "_" como separador.
func NormalizarClave(k string) string {
	k = strings.TrimPrefix(k, "\uFEFF")
	k = SinAcentos(strings.ToLower(strings.TrimSpace(k)))
	return reSeparadoresClave.ReplaceAllString(k, "_")
}

var marcadoresVacio = map[string]bool{
	"": true, "na": true, "n/a": true, "nan": true, "null": true, "none": true, "nil": true,
	"-": true, "--": true, "?": true, "sin dato": true, "sin_dato": true, "desconocido": true, "undefined": true,
}

// EsVacio indica si el valor es vacío o un marcador de ausencia.
func EsVacio(v string) bool {
	return marcadoresVacio[strings.ToLower(strings.TrimSpace(v))]
}

var reEspacios = regexp.MustCompile(`\s+`)

// Texto limpia espacios repetidos; devuelve nil si el valor es vacío.
func Texto(v string) *string {
	if EsVacio(v) {
		return nil
	}
	s := reEspacios.ReplaceAllString(strings.TrimSpace(v), " ")
	return &s
}

var (
	reISO    = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$`)
	reDMY    = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{2,4})$`)
	reHora   = regexp.MustCompile(`(\d{1,2}):(\d{2})(?::(\d{2}))?`)
	rePM     = regexp.MustCompile(`(?i)p\.?\s?m`)
	reNumero = regexp.MustCompile(`^[+-]?\d+(\.\d+)?$`)
	reMiles  = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+$`)
)

func fechaValida(a, m, d int) bool {
	t := time.Date(a, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return t.Year() == a && int(t.Month()) == m && t.Day() == d
}

// FechaISO acepta dd/mm/aaaa (formato del padrón), dd-mm-aaaa, aaaa-mm-dd y dd/mm/aa.
// Devuelve (nil, nil) si está vacío y error si no se puede interpretar.
func FechaISO(v string) (*string, error) {
	if EsVacio(v) {
		return nil, nil
	}
	campos := strings.Fields(strings.ReplaceAll(strings.TrimSpace(v), "T", " "))
	if len(campos) == 0 {
		return nil, fmt.Errorf("fecha no reconocida: %q", v)
	}
	s := campos[0]
	var a, m, d int
	if g := reISO.FindStringSubmatch(s); g != nil {
		a, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := reDMY.FindStringSubmatch(s); g != nil {
		d, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		a, _ = strconv.Atoi(g[3])
		if a < 100 {
			a += 2000
		}
		if m > 12 && d <= 12 { // venía como mm/dd
			d, m = m, d
		}
	} else {
		return nil, fmt.Errorf("fecha no reconocida: %q", v)
	}
	if !fechaValida(a, m, d) {
		return nil, fmt.Errorf("fecha inexistente: %q", v)
	}
	r := fmt.Sprintf("%04d-%02d-%02d", a, m, d)
	return &r, nil
}

// FechaHoraISO devuelve "AAAA-MM-DDTHH:MM:SS". La hora puede venir en la misma celda o en otra columna.
func FechaHoraISO(v, horaSeparada string) (*string, error) {
	if EsVacio(v) {
		return nil, nil
	}
	// Con zona explícita (Z u offset) se conserva el instante en UTC.
	if t, e := time.Parse(time.RFC3339, strings.TrimSpace(v)); e == nil {
		r := t.UTC().Format("2006-01-02T15:04:05Z")
		return &r, nil
	}
	f, err := FechaISO(v)
	if err != nil {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
			if t, e := time.Parse(layout, strings.TrimSpace(v)); e == nil {
				r := t.Format("2006-01-02T15:04:05")
				return &r, nil
			}
		}
		return nil, err
	}
	h, mi, se := 0, 0, 0
	g := reHora.FindStringSubmatch(v)
	if g == nil && horaSeparada != "" {
		g = reHora.FindStringSubmatch(horaSeparada)
	}
	if g != nil {
		h, _ = strconv.Atoi(g[1])
		mi, _ = strconv.Atoi(g[2])
		if g[3] != "" {
			se, _ = strconv.Atoi(g[3])
		}
		if rePM.MatchString(v+horaSeparada) && h < 12 {
			h += 12
		}
	}
	if h > 23 || mi > 59 || se > 59 {
		return nil, fmt.Errorf("hora inválida: %q", v)
	}
	r := fmt.Sprintf("%sT%02d:%02d:%02d", *f, h, mi, se)
	return &r, nil
}

// Entero interpreta un entero; nil si está vacío.
func Entero(v string) (*int, error) {
	if EsVacio(v) {
		return nil, nil
	}
	s := strings.TrimSpace(v)
	if strings.Contains(s, ",") {
		// solo se acepta la coma como separador de miles bien formado (1,234); "1,5" es ambiguo
		if !reMiles.MatchString(s) {
			return nil, fmt.Errorf("separador ambiguo en entero: %q", v)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !reNumero.MatchString(s) {
		return nil, fmt.Errorf("no es número: %q", v)
	}
	f, _ := strconv.ParseFloat(s, 64)
	if f != math.Trunc(f) {
		return nil, fmt.Errorf("no es entero: %q", v)
	}
	n := int(f)
	return &n, nil
}

// Real interpreta un decimal (acepta coma decimal); nil si está vacío.
func Real(v string) (*float64, error) {
	if EsVacio(v) {
		return nil, nil
	}
	s := strings.Replace(strings.TrimSpace(v), ",", ".", 1)
	if !reNumero.MatchString(s) {
		return nil, fmt.Errorf("no es número: %q", v)
	}
	f, _ := strconv.ParseFloat(s, 64)
	return &f, nil
}

// Booleano interpreta 1/0, sí/no, true/false.
func Booleano(v string) (*bool, error) {
	if EsVacio(v) {
		return nil, nil
	}
	switch SinAcentos(strings.ToLower(strings.TrimSpace(v))) {
	case "1", "si", "s", "true", "verdadero", "yes", "y":
		t := true
		return &t, nil
	case "0", "no", "n", "false", "falso":
		f := false
		return &f, nil
	}
	return nil, fmt.Errorf("booleano no reconocido: %q", v)
}

// Estatus devuelve activo | en_riesgo | inactivo.
func Estatus(v string) (string, error) {
	s := strings.NewReplacer(" ", "_", "-", "_").Replace(SinAcentos(strings.ToLower(strings.TrimSpace(v))))
	switch s {
	case "activo", "activa", "active":
		return "activo", nil
	case "en_riesgo", "riesgo", "at_risk", "enriesgo":
		return "en_riesgo", nil
	case "inactivo", "inactiva", "inactive":
		return "inactivo", nil
	}
	return "", fmt.Errorf("estatus desconocido: %q", v)
}

var plataformas = map[string]string{
	"telegram": "Telegram", "tg": "Telegram", "discord": "Discord", "tiktok": "TikTok", "tik tok": "TikTok",
	"instagram": "Instagram", "ig": "Instagram", "facebook": "Facebook", "fb": "Facebook",
	"twitter": "Twitter/X", "x": "Twitter/X", "twitter/x": "Twitter/X", "x/twitter": "Twitter/X",
	"presencial": "Presencial",
}

// Plataforma estandariza el nombre de la red social.
func Plataforma(v string) *string {
	t := Texto(v)
	if t == nil {
		return nil
	}
	if c, ok := plataformas[SinAcentos(strings.ToLower(*t))]; ok {
		return &c
	}
	return t
}

// TiposInteraccion son los valores canónicos del campo tipo.
var TiposInteraccion = []string{"mensaje", "comentario", "encuesta", "reaccion", "rsvp_evento", "otro"}

var reTipos = []struct {
	re   *regexp.Regexp
	tipo string
}{
	{regexp.MustCompile(`^(mensaj|message|msg|chat)`), "mensaje"},
	{regexp.MustCompile(`^respuesta[ _-]?encuesta`), "encuesta"}, // antes de "respuesta"
	{regexp.MustCompile(`^rsvp`), "rsvp_evento"},
	{regexp.MustCompile(`^(coment|comment|respuesta|reply)`), "comentario"},
	{regexp.MustCompile(`^(encuest|poll|voto|votacion)`), "encuesta"},
	{regexp.MustCompile(`^(reacc|reaction|like|emoji|me gusta)`), "reaccion"},
}

// TipoInteraccion clasifica el tipo; devuelve "otro" si no coincide.
func TipoInteraccion(v string) string {
	s := SinAcentos(strings.ToLower(strings.TrimSpace(v)))
	for _, t := range reTipos {
		if t.re.MatchString(s) {
			return t.tipo
		}
	}
	return "otro"
}

// SepararLista divide un campo multivaluado SOLO por "|" o ";" (o por "," si viene entre corchetes).
// No divide por "/" para no romper categorías como "Streaming/Contenido".
func SepararLista(v string) []string {
	if EsVacio(v) {
		return nil
	}
	s := strings.TrimSpace(v)
	sep := func(r rune) bool { return r == '|' || r == ';' }
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = strings.Trim(s, "[]")
		sep = func(r rune) bool { return r == '|' || r == ';' || r == ',' }
	}
	vistos := map[string]bool{}
	var out []string
	for _, p := range strings.FieldsFunc(s, sep) {
		p = strings.Trim(strings.TrimSpace(p), `"'`)
		p = strings.ToLower(strings.TrimPrefix(p, "#"))
		if p != "" && !EsVacio(p) && !vistos[p] {
			vistos[p] = true
			out = append(out, p)
		}
	}
	return out
}

// CamposGeoUsuario son los atributos que permiten inferir ubicación en el padrón.
var CamposGeoUsuario = []string{"pais", "estado", "ciudad", "latitud", "longitud", "zona_horaria"}

var reColGeo = regexp.MustCompile(`(^|_)(pais|estado|ciudad|municipio|localidad|colonia|direccion|ubicacion|geo|lat|latitud|lon|lng|longitud|coordenadas?|zona_horaria|timezone|cp|codigo_postal|ip)($|_)`)

// EsColumnaGeografica detecta encabezados con información de ubicación.
func EsColumnaGeografica(k string) bool {
	n := NormalizarClave(k)
	if n == "longitud_texto" || n == "longitud_mensaje" || n == "longitud_contenido" {
		return false // largo del texto, no coordenada
	}
	return reColGeo.MatchString(n)
}

// Enmascarado es el valor que sustituye datos geográficos en bitácoras y cuarentena.
const Enmascarado = "[retirado por privacidad]"
