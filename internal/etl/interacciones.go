package etl

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/canuljesus/community360/internal/reglas"
)

// aliasColumnas permite leer el CSV de interacciones aunque sus encabezados varíen.
// El mapeo efectivo se registra en la bitácora para verificarlo contra el archivo real.
var aliasColumnas = map[string][]string{
	"id_interaccion": {"id_interaccion", "id", "id_registro", "interaccion_id", "id_evento", "id_mensaje"},
	"id_usuario":     {"id_usuario", "usuario_id", "user_id", "id_user"},
	"fecha_hora":     {"fecha_hora", "timestamp", "fecha", "datetime", "fecha_interaccion", "fecha_publicacion"},
	"hora":           {"hora", "time"},
	"plataforma":     {"plataforma", "red_social", "red", "canal", "origen"},
	"tipo":           {"tipo", "tipo_interaccion", "accion", "tipo_evento"},
	"tema":           {"tema", "topico", "tema_principal", "asunto", "categoria"},
	"contenido":      {"contenido", "mensaje", "texto", "comentario", "descripcion"},
	"sentimiento":    {"sentimiento", "sentimiento_score", "puntaje_sentimiento", "polaridad", "sentiment"},
	"etiquetas":      {"etiquetas", "tags", "hashtags", "etiqueta", "palabras_clave"},
}

// ResolverColumnas devuelve canónico -> columna real presente en el CSV.
func ResolverColumnas(columnas []string) map[string]string {
	presentes := map[string]bool{}
	for _, c := range columnas {
		presentes[c] = true
	}
	m := map[string]string{}
	for canon, alias := range aliasColumnas {
		for _, a := range alias {
			if presentes[a] {
				m[canon] = a
				break
			}
		}
	}
	return m
}

// ResultadoInteracciones agrupa la salida del procesamiento de interacciones.
type ResultadoInteracciones struct {
	Aceptadas     []Interaccion
	Rechazadas    []Rechazo
	Bitacora      *Bitacora
	Mapeo         map[string]string
	Huerfanas     int
	GeoEliminados int
}

// ProcesarInteracciones valida cada interacción contra el padrón ya depurado.
// cuarentenaUsuarios contiene los id_usuario enviados a cuarentena (para distinguir el motivo).
func ProcesarInteracciones(filas []map[string]string, columnas []string, usuarios map[string]Usuario,
	cuarentenaUsuarios map[string]bool, fechaCorte, lote string) ResultadoInteracciones {

	b := nuevaBitacora()
	b.Recibidos = len(filas)
	m := ResolverColumnas(columnas)
	res := ResultadoInteracciones{Bitacora: b, Mapeo: m}
	lugares := CatalogoLugaresCon(usuarios, filas)

	// La cuarentena solo conserva datos geográficos si el usuario existe y consintió.
	rechazar := func(fila int, crudo map[string]string, motivo string) {
		reg := crudo
		idU := strings.ToUpper(strings.TrimSpace(crudo[m["id_usuario"]]))
		if u, ok := usuarios[idU]; !ok || !u.ConsentimientoDatos {
			reg = lugares.EnmascararInteraccion(crudo)
		}
		res.Rechazadas = append(res.Rechazadas, Rechazo{Tipo: "cuarentena", Origen: "interacciones", FilaOrigen: fila, Motivo: motivo, Registro: reg, Lote: lote})
		b.MotivosRechazo[motivo]++
	}
	for _, req := range []string{"id_usuario", "fecha_hora"} {
		if m[req] == "" {
			b.Notas = append(b.Notas, "columna obligatoria no encontrada: "+req)
		}
	}
	mapeadas := map[string]bool{CampoMalFormado: true}
	for _, v := range m {
		mapeadas[v] = true
	}
	get := func(c map[string]string, canon string) string {
		if col := m[canon]; col != "" {
			return c[col]
		}
		return ""
	}

	type candidata struct {
		x     Interaccion
		crudo map[string]string
		firma string
	}
	var candidatas []candidata
	for i, c := range filas {
		fila := i + 2
		cambio := false
		marca := func(k string) { b.Transformaciones[k]++; cambio = true }
		x := Interaccion{Tipo: "interaccion", Lote: lote, fila: fila}

		if c[CampoMalFormado] != "" {
			rechazar(fila, c, "fila mal formada: "+c[CampoMalFormado])
			continue
		}

		// 5. Integridad referencial ----------------------------------------------------------
		x.IDUsuario = strings.ToUpper(strings.TrimSpace(get(c, "id_usuario")))
		if x.IDUsuario == "" {
			rechazar(fila, c, "id_usuario vacío")
			continue
		}
		u, existe := usuarios[x.IDUsuario]
		if !existe {
			res.Huerfanas++
			if cuarentenaUsuarios[x.IDUsuario] {
				rechazar(fila, c, "usuario referenciado está en cuarentena")
			} else {
				rechazar(fila, c, "referencia a usuario inexistente")
			}
			continue
		}

		// 3-4. Fecha y tipos ----------------------------------------------------------------
		fh, err := reglas.FechaHoraISO(get(c, "fecha_hora"), get(c, "hora"))
		if err != nil || fh == nil {
			rechazar(fila, c, "fecha_hora ausente o inválida")
			continue
		}
		if (*fh)[:10] > fechaCorte {
			rechazar(fila, c, "fecha_hora posterior a la fecha de corte")
			continue
		}
		if *fh != get(c, "fecha_hora") {
			marca("fecha_hora_a_ISO")
		}
		x.FechaHora = *fh

		x.Plataforma = reglas.Plataforma(get(c, "plataforma"))
		if x.Plataforma != nil && *x.Plataforma != strings.TrimSpace(get(c, "plataforma")) {
			marca("plataforma_estandarizada")
		}
		x.TipoInter = reglas.TipoInteraccion(get(c, "tipo"))
		if x.TipoInter != strings.TrimSpace(get(c, "tipo")) {
			marca("tipo_estandarizado")
		}
		x.Tema = reglas.Texto(get(c, "tema"))
		x.Contenido = reglas.Texto(get(c, "contenido"))
		s, err := reglas.Real(get(c, "sentimiento"))
		if err != nil || (s != nil && (*s < -1 || *s > 1)) {
			rechazar(fila, c, "sentimiento fuera de [-1, 1] o no numérico")
			continue
		}
		x.Sentimiento = s
		x.Etiquetas = reglas.SepararLista(get(c, "etiquetas"))
		if x.Etiquetas == nil {
			x.Etiquetas = []string{}
		} else {
			marca("etiquetas_a_lista")
		}

		// 6. Privacidad: columnas geográficas y ubicación en cualquier texto libre ----------
		for k, v := range c {
			if mapeadas[k] || reglas.EsVacio(v) {
				continue
			}
			if reglas.EsColumnaGeografica(k) && !u.ConsentimientoDatos {
				res.GeoEliminados++
				marca("geo_eliminada_sin_consentimiento")
				continue
			}
			if x.Extra == nil {
				x.Extra = map[string]string{}
			}
			x.Extra[k] = strings.TrimSpace(v)
		}
		if !u.ConsentimientoDatos {
			partes := append([]string{}, x.Etiquetas...)
			for _, p := range []*string{x.Contenido, x.Tema, x.Plataforma} {
				if p != nil {
					partes = append(partes, *p)
				}
			}
			for _, v := range x.Extra {
				partes = append(partes, v)
			}
			if lug := lugares.Menciones(strings.Join(partes, " | ")); len(lug) > 0 {
				// La ubicación en texto libre no puede retirarse de forma confiable: va a revisión.
				rechazar(fila, c, "texto menciona ubicación de usuario sin consentimiento")
				continue
			}
		}

		// Columnas propias del archivo con tipo definido
		tomar := func(k string) string {
			v := x.Extra[k]
			delete(x.Extra, k)
			return v
		}
		x.Idioma, x.Dispositivo = reglas.Texto(tomar("idioma")), reglas.Texto(tomar("dispositivo"))
		if u.ConsentimientoDatos {
			ub := Ubicacion{Pais: reglas.Texto(tomar("pais")), Estado: reglas.Texto(tomar("estado")), Ciudad: reglas.Texto(tomar("ciudad"))}
			if ub != (Ubicacion{}) {
				x.Ubicacion = &ub
			}
		}
		lt, e1 := reglas.Entero(tomar("longitud_texto"))
		rr, e2 := reglas.Entero(tomar("reacciones_recibidas"))
		if e1 != nil || e2 != nil || (lt != nil && *lt < 0) || (rr != nil && *rr < 0) {
			rechazar(fila, c, "longitud_texto o reacciones_recibidas no es entero no negativo")
			continue
		}
		x.LongitudTexto, x.Reacciones = lt, rr
		if len(x.Extra) == 0 {
			x.Extra = nil
		}

		if id := reglas.Texto(get(c, "id_interaccion")); id != nil {
			x.IDInteraccion = *id
		}
		x.transformado = cambio
		candidatas = append(candidatas, candidata{x: x, crudo: c, firma: firmaInteraccion(x)})
	}

	// 1. Duplicados (segunda pasada, independiente del orden de las filas) -------------------
	//  - mismo id_interaccion y mismo contenido canónico: duplicado exacto, se conserva una copia;
	//  - mismo id_interaccion con contenido distinto: contradictorio, TODAS las copias a cuarentena;
	//  - sin id: se genera uno determinista a partir del contenido canónico (las copias exactas colapsan).
	grupos := map[string][]int{}
	for i := range candidatas {
		if candidatas[i].x.IDInteraccion == "" {
			h := sha1.Sum([]byte(candidatas[i].firma))
			candidatas[i].x.IDInteraccion = "I-" + hex.EncodeToString(h[:])[:12]
			candidatas[i].x.transformado = true
			b.Transformaciones["id_interaccion_generado"]++
		}
		grupos[candidatas[i].x.IDInteraccion] = append(grupos[candidatas[i].x.IDInteraccion], i)
	}
	descartar := map[int]string{}
	for _, idx := range grupos {
		if len(idx) < 2 {
			continue
		}
		iguales := true
		for _, j := range idx[1:] {
			if candidatas[j].firma != candidatas[idx[0]].firma {
				iguales = false
			}
		}
		for k, j := range idx {
			switch {
			case !iguales:
				descartar[j] = "id_interaccion repetido con datos contradictorios"
			case k > 0:
				descartar[j] = "duplicado exacto"
				b.DuplicadosEliminados++
			}
		}
	}
	// posibles duplicados con distinto id: se informan, no se eliminan (pueden ser eventos legítimos)
	porFirma := map[string]int{}
	for i, cd := range candidatas {
		if _, fuera := descartar[i]; !fuera {
			porFirma[cd.firma]++
		}
	}
	posibles := 0
	for _, n := range porFirma {
		if n > 1 {
			posibles += n - 1
		}
	}
	if posibles > 0 {
		b.Notas = append(b.Notas, fmt.Sprintf("%d interacciones con distinto id pero contenido idéntico (se conservan; revisar)", posibles))
	}
	for i, cd := range candidatas {
		if motivo, fuera := descartar[i]; fuera {
			rechazar(cd.x.fila, cd.crudo, motivo)
			continue
		}
		res.Aceptadas = append(res.Aceptadas, cd.x)
	}

	sort.SliceStable(res.Rechazadas, func(i, j int) bool { return res.Rechazadas[i].FilaOrigen < res.Rechazadas[j].FilaOrigen })
	b.Aceptados, b.Rechazados = len(res.Aceptadas), len(res.Rechazadas)
	for _, x := range res.Aceptadas {
		if x.transformado {
			b.Transformados++
		}
	}
	return res
}

// firmaInteraccion es el contenido canónico (todos los campos salvo el id).
func firmaInteraccion(x Interaccion) string {
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	sent := ""
	if x.Sentimiento != nil {
		sent = fmt.Sprintf("%g", *x.Sentimiento)
	}
	// JSON evita ambigüedades: {a:"1|b=2"} y {a:"1",b:"2"} producen firmas distintas
	extra, _ := json.Marshal(x.Extra) // encoding/json ordena las claves del mapa
	partes, _ := json.Marshal([]any{x.IDUsuario, x.FechaHora, x.TipoInter, s(x.Plataforma), s(x.Tema), s(x.Contenido), sent,
		x.Etiquetas, string(extra), x.Idioma, x.Dispositivo, x.LongitudTexto, x.Reacciones, x.Ubicacion})
	return string(partes)
}
