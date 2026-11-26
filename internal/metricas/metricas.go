// Package metricas calcula los indicadores de docs/INDICADORES.md.
// Son funciones puras sobre los documentos leídos de Capella: no guardan estado ni usan el reloj.
package metricas

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/canuljesus/community360/internal/etl"
)

// Zona de la comunidad: America/Merida es UTC−6 fijo.
var Zona = time.FixedZone("UTC-6", -6*3600)

const (
	NMinimoMatriz = 10
	KGeo          = 5
)

type Conteo struct {
	Etiqueta string `json:"etiqueta"`
	Total    int    `json:"total"`
}

func redondear(x float64, d int) float64 { p := math.Pow10(d); return math.Round(x*p) / p }

func razon(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return redondear(float64(a)/float64(b), 6)
}

func media(suma float64, n int) *float64 {
	if n == 0 {
		return nil
	}
	m := redondear(suma/float64(n), 6)
	return &m
}

func txt(p *string) string {
	if p == nil || *p == "" {
		return "Sin dato"
	}
	return *p
}

// conteos ordena por total descendente y, en empate, por etiqueta.
func conteos(m map[string]int) []Conteo {
	out := make([]Conteo, 0, len(m))
	for k, v := range m {
		out = append(out, Conteo{k, v})
	}
	slices.SortFunc(out, func(a, b Conteo) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Etiqueta, b.Etiqueta))
	})
	return out
}

// ---------------------------------------------------------------- Padrón

// FechaReferencia es la última actividad más reciente del padrón.
func FechaReferencia(us []etl.Usuario) string {
	f := ""
	for _, u := range us {
		if u.UltimaActividad != nil && *u.UltimaActividad > f {
			f = *u.UltimaActividad
		}
	}
	return f
}

func diasEntre(desde, hasta string) (int, bool) {
	a, e1 := time.Parse(time.DateOnly, desde)
	b, e2 := time.Parse(time.DateOnly, hasta)
	if e1 != nil || e2 != nil {
		return 0, false
	}
	return int(b.Sub(a).Hours() / 24), true
}

// EstatusEsperado aplica la regla observada en el archivo.
func EstatusEsperado(dias int) string {
	switch {
	case dias <= 14:
		return "activo"
	case dias <= 60:
		return "en_riesgo"
	}
	return "inactivo"
}

type Mensajes struct {
	Mediana float64 `json:"mediana"`
	Media   float64 `json:"media"`
	P95     int     `json:"p95"`
	Total   int     `json:"total"`
}

type Resumen struct {
	Total               int      `json:"total"`
	Activos             int      `json:"activos"`
	EnRiesgo            int      `json:"en_riesgo"`
	Inactivos           int      `json:"inactivos"`
	TasaRiesgo          float64  `json:"tasa_riesgo"`
	TasaInactividad     float64  `json:"tasa_inactividad"`
	ConConsentimiento   int      `json:"con_consentimiento"`
	SinConsentimiento   int      `json:"sin_consentimiento"`
	TasaConsentimiento  float64  `json:"tasa_consentimiento"`
	Artistas            int      `json:"artistas"`
	SentimientoPromedio *float64 `json:"sentimiento_promedio"`
	Mensajes30d         Mensajes `json:"mensajes_30d"`
	Incongruentes       int      `json:"estatus_incongruentes"`
}

func CalcularResumen(us []etl.Usuario) Resumen {
	r := Resumen{Total: len(us)}
	f := FechaReferencia(us)
	var sent float64
	nSent := 0
	ms := make([]int, 0, len(us))
	for _, u := range us {
		switch u.Estatus {
		case "activo":
			r.Activos++
		case "en_riesgo":
			r.EnRiesgo++
		case "inactivo":
			r.Inactivos++
		}
		if u.ConsentimientoDatos {
			r.ConConsentimiento++
		} else {
			r.SinConsentimiento++
		}
		if u.EsArtista {
			r.Artistas++
		}
		if u.SentimientoPromedio != nil {
			sent += *u.SentimientoPromedio
			nSent++
		}
		if u.UltimaActividad != nil {
			if d, ok := diasEntre(*u.UltimaActividad, f); ok && EstatusEsperado(d) != u.Estatus {
				r.Incongruentes++
			}
		}
		ms = append(ms, u.Mensajes30d)
		r.Mensajes30d.Total += u.Mensajes30d
	}
	r.TasaRiesgo, r.TasaInactividad = razon(r.EnRiesgo, r.Total), razon(r.Inactivos, r.Total)
	r.TasaConsentimiento = razon(r.ConConsentimiento, r.Total)
	r.SentimientoPromedio = media(sent, nSent)
	if n := len(ms); n > 0 {
		slices.Sort(ms)
		r.Mensajes30d.Mediana = float64(ms[(n-1)/2]+ms[n/2]) / 2
		r.Mensajes30d.Media = razon(r.Mensajes30d.Total, n)
		r.Mensajes30d.P95 = ms[(95*n+99)/100-1]
	}
	return r
}

type Grupo struct {
	Etiqueta   string  `json:"etiqueta"`
	Total      int     `json:"total"`
	Activo     int     `json:"activo"`
	EnRiesgo   int     `json:"en_riesgo"`
	Inactivo   int     `json:"inactivo"`
	TasaRiesgo float64 `json:"tasa_riesgo"`
}

// PorDimension agrupa por plataforma, interes o edad. El segundo valor es falso si la dimensión no existe.
func PorDimension(us []etl.Usuario, dim string) ([]Grupo, bool) {
	var clave func(etl.Usuario) string
	switch dim {
	case "plataforma":
		clave = func(u etl.Usuario) string { return txt(u.PlataformaPrincipal) }
	case "interes":
		clave = func(u etl.Usuario) string { return txt(u.InteresPrincipal) }
	case "edad":
		clave = func(u etl.Usuario) string { return txt(u.RangoEdad) }
	default:
		return nil, false
	}
	m := map[string]*Grupo{}
	for _, u := range us {
		k := clave(u)
		g := m[k]
		if g == nil {
			g = &Grupo{Etiqueta: k}
			m[k] = g
		}
		g.Total++
		switch u.Estatus {
		case "activo":
			g.Activo++
		case "en_riesgo":
			g.EnRiesgo++
		case "inactivo":
			g.Inactivo++
		}
	}
	out := make([]Grupo, 0, len(m))
	for _, g := range m {
		g.TasaRiesgo = razon(g.EnRiesgo, g.Total)
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b Grupo) int {
		if dim == "edad" { // categoría ordinal: se conserva su orden
			return cmp.Compare(a.Etiqueta, b.Etiqueta)
		}
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Etiqueta, b.Etiqueta))
	})
	return out, true
}

type Alta struct {
	Mes     string `json:"mes"`
	Total   int    `json:"total"`
	Parcial bool   `json:"parcial"`
}

func AltasMensuales(us []etl.Usuario) []Alta {
	m := map[string]int{}
	min, f := "", FechaReferencia(us)
	for _, u := range us {
		if u.FechaIngreso == nil || len(*u.FechaIngreso) < 7 {
			continue
		}
		k := (*u.FechaIngreso)[:7]
		m[k]++
		if min == "" || k < min {
			min = k
		}
	}
	out := []Alta{}
	if min == "" || len(f) < 7 {
		return out
	}
	t, err := time.Parse("2006-01", min)
	if err != nil {
		return out
	}
	for ; t.Format("2006-01") <= f[:7]; t = t.AddDate(0, 1, 0) {
		k := t.Format("2006-01")
		out = append(out, Alta{k, m[k], k == f[:7]})
	}
	return out
}

type Celda struct {
	Plataforma string   `json:"plataforma"`
	Interes    string   `json:"interes"`
	N          int      `json:"n"`
	EnRiesgo   int      `json:"en_riesgo"`
	Tasa       *float64 `json:"tasa"`
}

type Matriz struct {
	Filas    []string `json:"filas"`
	Columnas []string `json:"columnas"`
	Celdas   []Celda  `json:"celdas"`
	NMinimo  int      `json:"n_minimo"`
}

func MatrizRiesgo(us []etl.Usuario) Matriz {
	pl, _ := PorDimension(us, "plataforma")
	in, _ := PorDimension(us, "interes")
	m := map[[2]string]*Celda{}
	for _, u := range us {
		k := [2]string{txt(u.PlataformaPrincipal), txt(u.InteresPrincipal)}
		c := m[k]
		if c == nil {
			c = &Celda{Plataforma: k[0], Interes: k[1]}
			m[k] = c
		}
		c.N++
		if u.Estatus == "en_riesgo" {
			c.EnRiesgo++
		}
	}
	out := Matriz{Filas: []string{}, Columnas: []string{}, Celdas: []Celda{}, NMinimo: NMinimoMatriz}
	for _, p := range pl {
		out.Filas = append(out.Filas, p.Etiqueta)
	}
	for _, i := range in {
		out.Columnas = append(out.Columnas, i.Etiqueta)
	}
	for _, f := range out.Filas {
		for _, c := range out.Columnas {
			x := Celda{Plataforma: f, Interes: c}
			if p := m[[2]string{f, c}]; p != nil {
				x = *p
			}
			if x.N >= NMinimoMatriz {
				t := razon(x.EnRiesgo, x.N)
				x.Tasa = &t
			}
			out.Celdas = append(out.Celdas, x)
		}
	}
	return out
}

type Ciudad struct {
	Pais     string  `json:"pais"`
	Estado   string  `json:"estado"`
	Ciudad   string  `json:"ciudad"`
	Latitud  float64 `json:"latitud"`
	Longitud float64 `json:"longitud"`
	Total    int     `json:"total"`
}

type Geo struct {
	Ciudades          []Ciudad `json:"ciudades"`
	Ubicados          int      `json:"ubicados"`
	SinCoordenadas    int      `json:"sin_coordenadas"`
	SinConsentimiento int      `json:"sin_consentimiento"`
	Suprimidos        int      `json:"suprimidos"`
	K                 int      `json:"k"`
}

func CalcularGeo(us []etl.Usuario) Geo {
	g := Geo{Ciudades: []Ciudad{}, K: KGeo}
	m := map[[3]string]*Ciudad{}
	for _, u := range us {
		if !u.ConsentimientoDatos {
			g.SinConsentimiento++
			continue
		}
		if u.Ubicacion == nil || u.Ubicacion.Latitud == nil || u.Ubicacion.Longitud == nil {
			g.SinCoordenadas++
			continue
		}
		k := [3]string{txt(u.Ubicacion.Pais), txt(u.Ubicacion.Estado), txt(u.Ubicacion.Ciudad)}
		c := m[k]
		if c == nil {
			c = &Ciudad{Pais: k[0], Estado: k[1], Ciudad: k[2]}
			m[k] = c
		}
		c.Latitud += *u.Ubicacion.Latitud
		c.Longitud += *u.Ubicacion.Longitud
		c.Total++
	}
	for _, c := range m {
		if c.Total < KGeo {
			g.Suprimidos += c.Total
			continue
		}
		c.Latitud = redondear(c.Latitud/float64(c.Total), 2)
		c.Longitud = redondear(c.Longitud/float64(c.Total), 2)
		g.Ubicados += c.Total
		g.Ciudades = append(g.Ciudades, *c)
	}
	slices.SortFunc(g.Ciudades, func(a, b Ciudad) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Pais+a.Estado+a.Ciudad, b.Pais+b.Estado+b.Ciudad))
	})
	return g
}

type Proximo struct {
	ID            string `json:"id_usuario"`
	Plataforma    string `json:"plataforma"`
	Interes       string `json:"interes"`
	Dias          int    `json:"dias"`
	DiasRestantes int    `json:"dias_restantes"`
}

func ProximosInactivos(us []etl.Usuario, limite int) []Proximo {
	f := FechaReferencia(us)
	out := []Proximo{}
	for _, u := range us {
		if u.Estatus != "en_riesgo" || u.UltimaActividad == nil {
			continue
		}
		if d, ok := diasEntre(*u.UltimaActividad, f); ok {
			out = append(out, Proximo{u.IDUsuario, txt(u.PlataformaPrincipal), txt(u.InteresPrincipal), d, 61 - d})
		}
	}
	slices.SortFunc(out, func(a, b Proximo) int { return cmp.Or(cmp.Compare(b.Dias, a.Dias), cmp.Compare(a.ID, b.ID)) })
	if len(out) > limite {
		out = out[:limite]
	}
	return out
}

// ---------------------------------------------------------------- Interacciones

type Tema struct {
	Etiqueta     string   `json:"etiqueta"`
	Total        int      `json:"total"`
	NSentimiento int      `json:"n_sentimiento"`
	Sentimiento  *float64 `json:"sentimiento"`
}

type Calor struct {
	Dia   int `json:"dia"`
	Hora  int `json:"hora"`
	Total int `json:"total"`
}

type Dia struct {
	Fecha string `json:"fecha"`
	Total int    `json:"total"`
}

type Participacion struct {
	Etiqueta      string  `json:"etiqueta"`
	Participantes int     `json:"participantes"`
	Padron        int     `json:"padron"`
	Tasa          float64 `json:"tasa"`
}

// Evento es la vista mínima de una interacción: sin texto, usuario ni ubicación.
type Evento struct {
	ID          string   `json:"id_interaccion"`
	Tipo        string   `json:"tipo_interaccion"`
	Plataforma  string   `json:"plataforma"`
	Tema        string   `json:"tema"`
	Sentimiento *float64 `json:"sentimiento"`
	FechaHora   string   `json:"fecha_hora"`
}

func EventoDe(x etl.Interaccion) Evento {
	return Evento{x.IDInteraccion, x.TipoInter, txt(x.Plataforma), txt(x.Tema), x.Sentimiento, x.FechaHora}
}

type Polaridad struct {
	Negativo int `json:"negativo"`
	Neutro   int `json:"neutro"`
	Positivo int `json:"positivo"`
}

type Indicadores struct {
	Total           int             `json:"total"`
	Participantes   int             `json:"participantes"`
	PorParticipante float64         `json:"interacciones_por_participante"`
	Cobertura       float64         `json:"cobertura_padron"`
	NSentimiento    int             `json:"n_sentimiento"`
	Sentimiento     *float64        `json:"sentimiento_promedio"`
	Polaridad       Polaridad       `json:"sentimiento"`
	PorTipo         []Conteo        `json:"por_tipo"`
	PorPlataforma   []Conteo        `json:"por_plataforma"`
	PorTema         []Tema          `json:"por_tema"`
	Etiquetas       []Conteo        `json:"etiquetas"`
	Heatmap         []Calor         `json:"heatmap"`
	Serie           []Dia           `json:"serie"`
	PorEstatus      []Participacion `json:"por_estatus"`
	Ultimas         []Evento        `json:"ultimas"`
	Primera         *string         `json:"primera"`
	Ultima          *string         `json:"ultima"`
	FechasInvalidas int             `json:"fechas_invalidas"`
	FueraDelPadron  int             `json:"fuera_del_padron"`
	ZonaHoraria     string          `json:"zona"`
}

func CalcularIndicadores(xs []etl.Interaccion, us []etl.Usuario) Indicadores {
	est := make(map[string]string, len(us))
	padron := map[string]int{}
	for _, u := range us {
		est[u.IDUsuario] = u.Estatus
		padron[u.Estatus]++
	}
	r := Indicadores{Total: len(xs), Heatmap: make([]Calor, 168), Serie: []Dia{}, Ultimas: []Evento{}, ZonaHoraria: "UTC-6"}
	for i := range r.Heatmap {
		r.Heatmap[i] = Calor{Dia: i / 24, Hora: i % 24}
	}
	tipo, plat, etq, dias := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	type acum struct {
		n, ns int
		s     float64
	}
	temas := map[string]*acum{}
	vistos := map[string]bool{}
	var suma float64
	var min, max time.Time
	for _, x := range xs {
		vistos[x.IDUsuario] = true
		tipo[x.TipoInter]++
		plat[txt(x.Plataforma)]++
		t := temas[txt(x.Tema)]
		if t == nil {
			t = &acum{}
			temas[txt(x.Tema)] = t
		}
		t.n++
		if x.Sentimiento != nil {
			s := *x.Sentimiento
			suma += s
			r.NSentimiento++
			t.s += s
			t.ns++
			switch {
			case s < 0:
				r.Polaridad.Negativo++
			case s > 0:
				r.Polaridad.Positivo++
			default:
				r.Polaridad.Neutro++
			}
		}
		unicas := map[string]bool{}
		for _, e := range x.Etiquetas {
			if !unicas[e] {
				unicas[e] = true
				etq[e]++
			}
		}
		ts, err := time.Parse(time.RFC3339, x.FechaHora)
		if err != nil {
			r.FechasInvalidas++
			continue
		}
		l := ts.In(Zona)
		r.Heatmap[(int(l.Weekday())+6)%7*24+l.Hour()].Total++
		dias[l.Format(time.DateOnly)]++
		if min.IsZero() || ts.Before(min) {
			min = ts
		}
		if max.IsZero() || ts.After(max) {
			max = ts
		}
	}
	enPadron := 0
	part := map[string]int{}
	for id := range vistos {
		e, ok := est[id]
		if !ok {
			r.FueraDelPadron++
			continue
		}
		enPadron++
		part[e]++
	}
	r.Participantes = len(vistos)
	r.PorParticipante = razon(r.Total, r.Participantes)
	r.Cobertura = razon(enPadron, len(us))
	r.Sentimiento = media(suma, r.NSentimiento)
	r.PorTipo, r.PorPlataforma, r.Etiquetas = conteos(tipo), conteos(plat), conteos(etq)
	r.PorTema = []Tema{}
	for k, a := range temas {
		r.PorTema = append(r.PorTema, Tema{k, a.n, a.ns, media(a.s, a.ns)})
	}
	slices.SortFunc(r.PorTema, func(a, b Tema) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Etiqueta, b.Etiqueta))
	})
	for _, e := range []string{"activo", "en_riesgo", "inactivo"} {
		r.PorEstatus = append(r.PorEstatus, Participacion{e, part[e], padron[e], razon(part[e], padron[e])})
	}
	if !min.IsZero() {
		a, b := min.UTC().Format(time.RFC3339), max.UTC().Format(time.RFC3339)
		r.Primera, r.Ultima = &a, &b
		fin := max.In(Zona).Format(time.DateOnly)
		// tope de 3660 días: una fecha anómala no debe generar una serie sin límite
		for d, i := min.In(Zona), 0; d.Format(time.DateOnly) <= fin && i < 3660; d, i = d.AddDate(0, 0, 1), i+1 {
			k := d.Format(time.DateOnly)
			r.Serie = append(r.Serie, Dia{k, dias[k]})
		}
	}
	orden := slices.Clone(xs)
	slices.SortFunc(orden, func(a, b etl.Interaccion) int {
		return cmp.Or(cmp.Compare(b.FechaHora, a.FechaHora), cmp.Compare(a.IDInteraccion, b.IDInteraccion))
	})
	for _, x := range orden[:min10(len(orden))] {
		r.Ultimas = append(r.Ultimas, EventoDe(x))
	}
	return r
}

func min10(n int) int {
	if n > 10 {
		return 10
	}
	return n
}

// Calidad resume el lote cargado.
type Calidad struct {
	Lote           string   `json:"lote"`
	Usuarios       int      `json:"usuarios"`
	Recibidas      int      `json:"interacciones_recibidas"`
	Aceptadas      int      `json:"aceptadas"`
	Cuarentena     int      `json:"cuarentena"`
	TasaCuarentena float64  `json:"tasa_cuarentena"`
	Motivos        []Motivo `json:"motivos"`
}

type Motivo struct {
	Motivo string `json:"motivo"`
	Total  int    `json:"total"`
}

func CalcularCalidad(us []etl.Usuario, xs []etl.Interaccion, lote string, motivos []Motivo) Calidad {
	c := Calidad{Lote: lote, Usuarios: len(us), Motivos: motivos}
	if c.Motivos == nil {
		c.Motivos = []Motivo{}
	}
	for _, x := range xs {
		if x.Lote == lote {
			c.Aceptadas++
		}
	}
	for _, m := range c.Motivos {
		c.Cuarentena += m.Total
	}
	c.Recibidas = c.Aceptadas + c.Cuarentena
	c.TasaCuarentena = razon(c.Cuarentena, c.Recibidas)
	return c
}

// LoteActual es el lote más reciente del padrón (el id empieza con la fecha, así que ordena bien).
func LoteActual(us []etl.Usuario) string {
	l := ""
	for _, u := range us {
		if u.Lote > l {
			l = u.Lote
		}
	}
	return l
}
