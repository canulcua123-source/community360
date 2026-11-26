package etl

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/canuljesus/community360/internal/reglas"
)

// CampoMalFormado marca filas cuyo número de campos no coincide con el encabezado.
const CampoMalFormado = "_fila_mal_formada"

// LeerCSV lee un CSV en modo solo lectura, detecta el separador y normaliza encabezados.
func LeerCSV(ruta string) (filas []map[string]string, columnas []string, err error) {
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return nil, nil, err
	}
	datos = bytes.TrimPrefix(datos, []byte("\uFEFF"))
	primera := string(datos)
	if i := strings.IndexByte(primera, '\n'); i >= 0 {
		primera = primera[:i]
	}
	r := csv.NewReader(bytes.NewReader(datos))
	if strings.Count(primera, ";") > strings.Count(primera, ",") {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1 // se valida abajo para registrar filas mal formadas
	registros, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("CSV mal formado: %w", err)
	}
	if len(registros) == 0 {
		return nil, nil, fmt.Errorf("CSV vacío")
	}
	for _, h := range registros[0] {
		columnas = append(columnas, reglas.NormalizarClave(h))
	}
	for _, reg := range registros[1:] {
		if len(reg) == 1 && strings.TrimSpace(reg[0]) == "" {
			continue
		}
		f := make(map[string]string, len(columnas))
		for j, col := range columnas {
			if j < len(reg) {
				f[col] = reg[j]
			}
		}
		if len(reg) != len(columnas) {
			f[CampoMalFormado] = fmt.Sprintf("%d campos, se esperaban %d", len(reg), len(columnas))
		}
		filas = append(filas, f)
	}
	return filas, columnas, nil
}

// Perfil calcula vacíos y valores distintos por columna.
func Perfil(filas []map[string]string, columnas []string) PerfilCalidad {
	p := PerfilCalidad{Registros: len(filas), VaciosPorColumna: map[string]int{}, Distintos: map[string]int{}}
	for _, c := range columnas {
		d := map[string]bool{}
		for _, f := range filas {
			if reglas.EsVacio(f[c]) {
				p.VaciosPorColumna[c]++
			}
			d[f[c]] = true
		}
		p.Distintos[c] = len(d)
	}
	return p
}

// EscribirCSV escribe con BOM UTF-8 para que Excel muestre bien los acentos.
func EscribirCSV(ruta string, encabezado []string, filas [][]string) error {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	if err := w.Write(encabezado); err != nil {
		return err
	}
	if err := w.WriteAll(filas); err != nil {
		return err
	}
	return os.WriteFile(ruta, buf.Bytes(), 0o644)
}

// EscribirJSON guarda un valor con sangría.
func EscribirJSON(ruta string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, b, 0o644)
}

// FilasRechazo convierte la cuarentena a filas CSV: fila_origen, motivo y el registro original.
func FilasRechazo(rs []Rechazo, columnas []string) ([]string, [][]string) {
	enc := append([]string{"fila_origen", "motivo"}, columnas...)
	var out [][]string
	for _, r := range rs {
		f := []string{fmt.Sprint(r.FilaOrigen), r.Motivo}
		for _, c := range columnas {
			f = append(f, r.Registro[c])
		}
		out = append(out, f)
	}
	return enc, out
}

// FilasInteracciones convierte las interacciones aceptadas a CSV (etiquetas separadas por "|").
func FilasInteracciones(xs []Interaccion) ([]string, [][]string) {
	enc := []string{"id_interaccion", "id_usuario", "fecha_hora", "plataforma", "tipo_interaccion", "tema", "contenido", "sentimiento", "etiquetas",
		"idioma", "dispositivo", "longitud_texto", "reacciones_recibidas", "pais", "estado", "ciudad", "extra"}
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	var out [][]string
	n := func(p *int) string {
		if p == nil {
			return ""
		}
		return fmt.Sprint(*p)
	}
	for _, x := range xs {
		ub := Ubicacion{}
		if x.Ubicacion != nil {
			ub = *x.Ubicacion
		}
		sent := ""
		if x.Sentimiento != nil {
			sent = fmt.Sprintf("%g", *x.Sentimiento)
		}
		extra := ""
		if len(x.Extra) > 0 {
			ks := make([]string, 0, len(x.Extra))
			for k := range x.Extra {
				ks = append(ks, k)
			}
			sort.Strings(ks)
			b, _ := json.Marshal(x.Extra)
			extra = string(b)
		}
		out = append(out, []string{x.IDInteraccion, x.IDUsuario, x.FechaHora, s(x.Plataforma), x.TipoInter, s(x.Tema), s(x.Contenido), sent, strings.Join(x.Etiquetas, "|"),
			s(x.Idioma), s(x.Dispositivo), n(x.LongitudTexto), n(x.Reacciones), s(ub.Pais), s(ub.Estado), s(ub.Ciudad), extra})
	}
	return enc, out
}
