package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/canuljesus/community360/internal/auth"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/etl"
	"github.com/canuljesus/community360/internal/metricas"
	"github.com/canuljesus/community360/internal/reglas"
)

const maxCuerpo = 16 << 10

// leerJSON exige JSON, limita el tamaño, rechaza campos desconocidos y datos sobrantes.
func (s *Servidor) leerJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		s.fallo(w, r, 415, "tipo_no_soportado", "Se requiere Content-Type: application/json", nil)
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCuerpo))
	d.DisallowUnknownFields()
	err := d.Decode(dest)
	if err == nil {
		if _, e := d.Token(); e != io.EOF {
			err = errors.New("datos sobrantes")
		}
	}
	if err == nil {
		return true
	}
	var grande *http.MaxBytesError
	var tipo *json.UnmarshalTypeError
	switch {
	case errors.As(err, &grande):
		s.fallo(w, r, 413, "cuerpo_grande", "El cuerpo excede 16 KB", nil)
	case errors.As(err, &tipo):
		s.fallo(w, r, 422, "validacion", "Tipo de dato inválido", map[string]string{tipo.Field: "tipo inválido"})
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		s.fallo(w, r, 422, "validacion", "Campo no permitido", map[string]string{strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`): "no permitido"})
	default:
		s.fallo(w, r, 400, "json_invalido", "JSON malformado", nil)
	}
	return false
}

// ---------------------------------------------------------------- sesión

var reCuenta = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

type credenciales struct {
	Usuario  string `json:"usuario"`
	Password string `json:"password"`
}

func (s *Servidor) autenticar(w http.ResponseWriter, r *http.Request) (capella.Cuenta, bool) {
	var c credenciales
	if !s.limLogin.permitir("ip:" + s.ip(r)) {
		s.limitado(w, r)
		return capella.Cuenta{}, false
	}
	if !s.leerJSON(w, r, &c) {
		return capella.Cuenta{}, false
	}
	c.Usuario = strings.ToLower(strings.TrimSpace(c.Usuario))
	valida := reCuenta.MatchString(c.Usuario) && len(c.Password) > 0 && len(c.Password) <= auth.MaxPassword
	if valida && !s.limLogin.permitir("cuenta:"+c.Usuario) {
		s.limitado(w, r)
		return capella.Cuenta{}, false
	}
	select {
	case s.argon <- struct{}{}:
		defer func() { <-s.argon }()
	case <-time.After(3 * time.Second):
		s.limitado(w, r)
		return capella.Cuenta{}, false
	}
	a, hash, existe := capella.Cuenta{}, s.senuelo, false
	if valida {
		var err error
		a, err = s.repo.Cuenta(r.Context(), c.Usuario)
		if err != nil && !errors.Is(err, capella.ErrNoExiste) {
			s.falloBD(w, r, err)
			return a, false
		}
		if err == nil && a.Activa && (a.Rol == "analista" || a.Rol == "operador") {
			hash, existe = a.Hash, true
		}
	}
	// siempre se calcula un Argon2 para no revelar por tiempo si la cuenta existe
	ok, err := auth.Verificar(c.Password, hash)
	if err != nil {
		s.log.Error("hash", "request_id", r.Context().Value(claveID), "error", err.Error())
	}
	if !ok || !existe {
		s.log.Warn("login_fallido", "request_id", r.Context().Value(claveID), "ip", s.ip(r))
		s.fallo(w, r, 401, "credenciales", "Usuario o contraseña incorrectos", nil)
		return a, false
	}
	return a, true
}

func (s *Servidor) login(w http.ResponseWriter, r *http.Request) {
	a, ok := s.autenticar(w, r)
	if !ok {
		return
	}
	if v, b := s.tokenDe(r); !b && v != "" { // se destruye la sesión anterior del navegador
		if x, ok := s.ses.Validar(v); ok {
			s.ses.Cerrar(x.ID)
		}
	}
	tok, x, err := s.ses.Crear(a.Usuario, a.Rol, false)
	if err != nil {
		s.fallo(w, r, 500, "interno", "Error interno", nil)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieNombre(), Value: tok, Path: "/", HttpOnly: true, Secure: s.cfg.TLS, SameSite: http.SameSiteStrictMode})
	s.log.Info("login", "request_id", r.Context().Value(claveID), "usuario", a.Usuario)
	responder(w, 200, map[string]any{"usuario": a.Usuario, "rol": a.Rol, "expira_en": x.Expira.UTC().Format(time.RFC3339)})
}

func (s *Servidor) token(w http.ResponseWriter, r *http.Request) {
	a, ok := s.autenticar(w, r)
	if !ok {
		return
	}
	tok, x, err := s.ses.Crear(a.Usuario, a.Rol, true)
	if err != nil {
		s.fallo(w, r, 500, "interno", "Error interno", nil)
		return
	}
	s.log.Info("token", "request_id", r.Context().Value(claveID), "usuario", a.Usuario)
	responder(w, 200, map[string]any{"token": tok, "tipo": "Bearer", "rol": a.Rol, "expira_en": x.Expira.UTC().Format(time.RFC3339)})
}

func (s *Servidor) logout(w http.ResponseWriter, r *http.Request) {
	x := sesion(r)
	s.ses.Cerrar(x.ID)
	if !x.Bearer {
		http.SetCookie(w, &http.Cookie{Name: s.cookieNombre(), Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.TLS, SameSite: http.SameSiteStrictMode})
	}
	s.log.Info("logout", "request_id", r.Context().Value(claveID), "usuario", x.Usuario)
	w.WriteHeader(204)
}

func (s *Servidor) me(w http.ResponseWriter, r *http.Request) {
	x := sesion(r)
	responder(w, 200, map[string]any{"usuario": x.Usuario, "rol": x.Rol, "expira_en": x.Expira.UTC().Format(time.RFC3339)})
}

// ---------------------------------------------------------------- estadísticas

// usuarios guarda el padrón 15 s. Una sola carga a la vez, ligada a su propio plazo y no a la petición:
// si el navegador cancela, la carga sigue y la aprovecha la siguiente petición. Si Capella falla,
// se sirven los últimos datos buenos hasta por 10 minutos.
func (s *Servidor) usuarios(ctx context.Context) ([]etl.Usuario, error) {
	s.padMu.Lock()
	if s.padron != nil && time.Now().Before(s.padExp) {
		us := s.padron
		s.padMu.Unlock()
		return us, nil
	}
	if s.padCarga == nil {
		listo := make(chan struct{})
		s.padCarga = listo
		go func() {
			c, fin := context.WithTimeout(context.Background(), 25*time.Second)
			defer fin()
			us, err := s.repo.Usuarios(c)
			s.padMu.Lock()
			if err == nil {
				s.padron, s.padExp, s.padViejo = us, time.Now().Add(15*time.Second), time.Now().Add(10*time.Minute)
			} else {
				s.log.Error("padron", "error", err.Error())
			}
			s.padErr, s.padCarga = err, nil
			s.padMu.Unlock()
			close(listo)
		}()
	}
	listo := s.padCarga
	s.padMu.Unlock()
	select {
	case <-listo:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s.padMu.Lock()
	defer s.padMu.Unlock()
	if s.padErr == nil || (s.padron != nil && time.Now().Before(s.padViejo)) {
		return s.padron, nil
	}
	return nil, s.padErr
}

func (s *Servidor) datos(w http.ResponseWriter, us []etl.Usuario, ini time.Time, v any) {
	responder(w, 200, map[string]any{"data": v, "meta": map[string]any{"fuente": "capella", "generado_en": time.Now().UTC().Format(time.RFC3339),
		"fecha_referencia": metricas.FechaReferencia(us), "ms": time.Since(ini).Milliseconds()}})
}

func (s *Servidor) estad(f func([]etl.Usuario) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ini := time.Now()
		us, err := s.usuarios(r.Context())
		if err != nil {
			s.falloBD(w, r, err)
			return
		}
		s.datos(w, us, ini, f(us))
	}
}

func (s *Servidor) dimension(w http.ResponseWriter, r *http.Request) {
	ini := time.Now()
	dim := r.PathValue("dim")
	if !slices.Contains([]string{"plataforma", "interes", "edad"}, dim) {
		s.fallo(w, r, 404, "no_encontrado", "Dimensión inexistente", nil)
		return
	}
	us, err := s.usuarios(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	g, _ := metricas.PorDimension(us, dim)
	s.datos(w, us, ini, g)
}

func (s *Servidor) proximos(w http.ResponseWriter, r *http.Request) {
	ini := time.Now()
	n, ok := entero(r.URL.Query().Get("limit"), 10, 1, 50)
	if !ok {
		s.fallo(w, r, 422, "validacion", "Parámetro inválido", map[string]string{"limit": "entero de 1 a 50"})
		return
	}
	us, err := s.usuarios(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.datos(w, us, ini, metricas.ProximosInactivos(us, n))
}

func (s *Servidor) calidad(w http.ResponseWriter, r *http.Request) {
	ini := time.Now()
	us, err := s.usuarios(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	lote := metricas.LoteActual(us)
	xs, err := s.repo.Interacciones(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	mo, err := s.repo.Motivos(r.Context(), lote)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.datos(w, us, ini, metricas.CalcularCalidad(us, xs, lote, mo))
}

func (s *Servidor) indicadores(w http.ResponseWriter, r *http.Request) {
	ini := time.Now()
	us, err := s.usuarios(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	xs, err := s.repo.Interacciones(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.datos(w, us, ini, metricas.CalcularIndicadores(xs, us))
}

func entero(v string, def, min, max int) (int, bool) {
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= min && n <= max
}

// ---------------------------------------------------------------- interacciones

var (
	reID         = regexp.MustCompile(`^[A-Za-z0-9-]{1,40}$`)
	reUsuario    = regexp.MustCompile(`^U[0-9]{6}$`)
	reTema       = regexp.MustCompile(`^[\p{L}\p{N} _/.-]{1,60}$`)
	reEtiqueta   = regexp.MustCompile(`^[\p{L}\p{N} _/.-]{1,40}$`)
	reIdioma     = regexp.MustCompile(`^[a-z]{2}$`)
	plataformas  = []string{"Telegram", "Discord", "TikTok", "Instagram", "Facebook", "Twitter/X"}
	dispositivos = []string{"Android", "iOS", "Web", "Escritorio"}
)

// entradaInter solo contiene los campos que el cliente puede escribir (evita asignación masiva).
type entradaInter struct {
	IDUsuario   *string   `json:"id_usuario"`
	FechaHora   *string   `json:"fecha_hora"`
	Plataforma  *string   `json:"plataforma"`
	Tipo        *string   `json:"tipo_interaccion"`
	Tema        *string   `json:"tema"`
	Contenido   *string   `json:"contenido"`
	Sentimiento *float64  `json:"sentimiento"`
	Etiquetas   *[]string `json:"etiquetas"`
	Idioma      *string   `json:"idioma"`
	Dispositivo *string   `json:"dispositivo"`
	Reacciones  *int      `json:"reacciones_recibidas"`
}

// aplicar valida y copia los campos presentes sobre x. Con completo=true exige los obligatorios.
func (e entradaInter) aplicar(x *etl.Interaccion, completo bool) map[string]string {
	m := map[string]string{}
	falta := func(p *string, c string) bool {
		if p == nil && completo {
			m[c] = "obligatorio"
		}
		return p == nil
	}
	if !falta(e.IDUsuario, "id_usuario") {
		if !reUsuario.MatchString(*e.IDUsuario) {
			m["id_usuario"] = "formato U000000"
		}
		if x.IDUsuario != *e.IDUsuario { // la ubicación pertenecía al usuario anterior
			x.Ubicacion, x.Extra = nil, nil
		}
		x.IDUsuario = *e.IDUsuario
	}
	if !falta(e.FechaHora, "fecha_hora") {
		t, err := time.Parse(time.RFC3339, *e.FechaHora)
		if err != nil || t.Year() < 2020 || t.After(time.Now().Add(5*time.Minute)) {
			m["fecha_hora"] = "RFC3339 entre 2020 y ahora"
		} else {
			x.FechaHora = t.UTC().Format("2006-01-02T15:04:05Z")
		}
	}
	lista := func(p *string, c string, ok []string) {
		if p != nil && !slices.Contains(ok, *p) {
			m[c] = "uno de: " + strings.Join(ok, ", ")
		}
	}
	if !falta(e.Plataforma, "plataforma") {
		lista(e.Plataforma, "plataforma", plataformas)
		x.Plataforma = e.Plataforma
	}
	if !falta(e.Tipo, "tipo_interaccion") {
		lista(e.Tipo, "tipo_interaccion", reglas.TiposInteraccion)
		x.TipoInter = *e.Tipo
	}
	if !falta(e.Tema, "tema") {
		if !reTema.MatchString(*e.Tema) {
			m["tema"] = "1 a 60 letras, números, espacio o _/.-"
		}
		x.Tema = e.Tema
	}
	if e.Contenido != nil || completo {
		if e.Contenido != nil && (utf8.RuneCountInString(*e.Contenido) > 2000 || strings.ContainsRune(*e.Contenido, 0)) {
			m["contenido"] = "máximo 2000 caracteres"
		}
		x.Contenido, x.LongitudTexto = e.Contenido, nil
		if e.Contenido != nil {
			n := utf8.RuneCountInString(*e.Contenido)
			x.LongitudTexto = &n
		}
	}
	if e.Sentimiento != nil || completo {
		if e.Sentimiento != nil && (*e.Sentimiento < -1 || *e.Sentimiento > 1) {
			m["sentimiento"] = "entre -1 y 1"
		}
		x.Sentimiento = e.Sentimiento
	}
	if e.Etiquetas != nil || completo {
		x.Etiquetas = []string{}
		if e.Etiquetas != nil {
			if len(*e.Etiquetas) > 10 {
				m["etiquetas"] = "máximo 10"
			} else {
				for _, t := range *e.Etiquetas {
					t = strings.ToLower(strings.TrimSpace(t))
					if !reEtiqueta.MatchString(t) {
						m["etiquetas"] = "1 a 40 letras, números, espacio o _/.-"
					} else if !slices.Contains(x.Etiquetas, t) {
						x.Etiquetas = append(x.Etiquetas, t)
					}
				}
			}
		}
	}
	if e.Idioma != nil || completo {
		if e.Idioma != nil && !reIdioma.MatchString(*e.Idioma) {
			m["idioma"] = "código de dos letras"
		}
		x.Idioma = e.Idioma
	}
	if e.Dispositivo != nil || completo {
		lista(e.Dispositivo, "dispositivo", dispositivos)
		x.Dispositivo = e.Dispositivo
	}
	if e.Reacciones != nil || completo {
		if e.Reacciones != nil && (*e.Reacciones < 0 || *e.Reacciones > 1_000_000) {
			m["reacciones_recibidas"] = "entero de 0 a 1000000"
		}
		x.Reacciones = e.Reacciones
	}
	return m
}

// revisar comprueba integridad referencial y privacidad contra el padrón.
func (s *Servidor) revisar(w http.ResponseWriter, r *http.Request, x *etl.Interaccion) bool {
	u, err := s.repo.Usuario(r.Context(), x.IDUsuario)
	if errors.Is(err, capella.ErrNoExiste) {
		s.fallo(w, r, 422, "validacion", "Referencia inválida", map[string]string{"id_usuario": "no existe en el padrón"})
		return false
	}
	if err != nil {
		s.falloBD(w, r, err)
		return false
	}
	if u.ConsentimientoDatos {
		return true
	}
	x.Ubicacion, x.Extra = nil, nil
	us, err := s.usuarios(r.Context())
	if err != nil {
		s.falloBD(w, r, err)
		return false
	}
	porID := make(map[string]etl.Usuario, len(us))
	for _, o := range us {
		porID[o.IDUsuario] = o
	}
	partes := append([]string{}, x.Etiquetas...)
	for _, p := range []*string{x.Contenido, x.Tema} {
		if p != nil {
			partes = append(partes, *p)
		}
	}
	texto := strings.NewReplacer("_", " ", "-", " ", "/", " ", ".", " ").Replace(strings.Join(partes, " | "))
	if len(etl.CatalogoLugares(porID).Menciones(texto)) > 0 {
		s.fallo(w, r, 422, "privacidad", "El usuario no autorizó datos de ubicación", map[string]string{"contenido": "menciona un lugar"})
		return false
	}
	return true
}

func etag(cas uint64) string { return fmt.Sprintf(`"%x"`, cas) }

func (s *Servidor) idRuta(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !reID.MatchString(id) {
		s.fallo(w, r, 404, "no_encontrado", "No existe", nil)
		return "", false
	}
	return id, true
}

func (s *Servidor) listar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	m := map[string]string{}
	for k := range q {
		if !slices.Contains([]string{"tipo", "plataforma", "tema", "id_usuario", "desde", "hasta", "page", "limit"}, k) {
			m[k] = "no permitido"
		}
	}
	f := capella.Filtro{Tipo: q.Get("tipo"), Plataforma: q.Get("plataforma"), Tema: q.Get("tema"), IDUsuario: q.Get("id_usuario")}
	if f.Tipo != "" && !slices.Contains(reglas.TiposInteraccion, f.Tipo) {
		m["tipo"] = "desconocido"
	}
	if f.Plataforma != "" && !slices.Contains(plataformas, f.Plataforma) {
		m["plataforma"] = "desconocida"
	}
	if f.Tema != "" && !reTema.MatchString(f.Tema) {
		m["tema"] = "formato inválido"
	}
	if f.IDUsuario != "" && !reUsuario.MatchString(f.IDUsuario) {
		m["id_usuario"] = "formato U000000"
	}
	for _, p := range []struct {
		k    string
		dest *string
		mas  int
	}{{"desde", &f.Desde, 0}, {"hasta", &f.Hasta, 1}} { // días UTC, "hasta" inclusive
		if v := q.Get(p.k); v != "" {
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				m[p.k] = "AAAA-MM-DD"
			} else {
				*p.dest = t.AddDate(0, 0, p.mas).Format(time.DateOnly)
			}
		}
	}
	var a, b bool
	if f.Pagina, a = entero(q.Get("page"), 1, 1, 1000); !a {
		m["page"] = "entero de 1 a 1000"
	}
	if f.Limite, b = entero(q.Get("limit"), 20, 1, 100); !b {
		m["limit"] = "entero de 1 a 100"
	}
	if len(m) > 0 {
		s.fallo(w, r, 422, "validacion", "Parámetros inválidos", m)
		return
	}
	xs, n, err := s.repo.Buscar(r.Context(), f)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	out := make([]metricas.Evento, 0, len(xs))
	for _, x := range xs {
		out = append(out, metricas.EventoDe(x))
	}
	responder(w, 200, map[string]any{"data": out, "page": f.Pagina, "limit": f.Limite, "total": n})
}

func (s *Servidor) obtener(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idRuta(w, r)
	if !ok {
		return
	}
	x, cas, err := s.repo.Interaccion(r.Context(), id)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(cas))
	responder(w, 200, x)
}

func (s *Servidor) auditar(r *http.Request, accion, id string) {
	s.log.Info("auditoria", "request_id", r.Context().Value(claveID), "usuario", sesion(r).Usuario, "accion", accion, "id", id)
}

func (s *Servidor) crear(w http.ResponseWriter, r *http.Request) {
	var e entradaInter
	if !s.leerJSON(w, r, &e) {
		return
	}
	x := etl.Interaccion{Tipo: "interaccion", IDInteraccion: "I-" + idCorto(), Lote: "api"}
	if m := e.aplicar(&x, true); len(m) > 0 {
		s.fallo(w, r, 422, "validacion", "Datos inválidos", m)
		return
	}
	if !s.revisar(w, r, &x) {
		return
	}
	cas, err := s.repo.Crear(r.Context(), x)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.auditar(r, "crear", x.IDInteraccion)
	s.hub.cambio("interaccion.creada", metricas.EventoDe(x))
	w.Header().Set("Location", "/api/v1/interacciones/"+x.IDInteraccion)
	w.Header().Set("ETag", etag(cas))
	responder(w, 201, x)
}

func (s *Servidor) reemplazar(w http.ResponseWriter, r *http.Request) { s.editar(w, r, true) }
func (s *Servidor) parchar(w http.ResponseWriter, r *http.Request)    { s.editar(w, r, false) }

func (s *Servidor) editar(w http.ResponseWriter, r *http.Request, completo bool) {
	id, ok := s.idRuta(w, r)
	if !ok {
		return
	}
	var e entradaInter
	if !s.leerJSON(w, r, &e) {
		return
	}
	if !completo && e == (entradaInter{}) {
		s.fallo(w, r, 422, "validacion", "No hay cambios", nil)
		return
	}
	x, cas, err := s.repo.Interaccion(r.Context(), id)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	if !s.coincide(w, r, cas) {
		return
	}
	if m := e.aplicar(&x, completo); len(m) > 0 {
		s.fallo(w, r, 422, "validacion", "Datos inválidos", m)
		return
	}
	if !s.revisar(w, r, &x) {
		return
	}
	cas, err = s.repo.Reemplazar(r.Context(), x, cas)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.auditar(r, "actualizar", id)
	s.hub.cambio("interaccion.actualizada", metricas.EventoDe(x))
	w.Header().Set("ETag", etag(cas))
	responder(w, 200, x)
}

func (s *Servidor) coincide(w http.ResponseWriter, r *http.Request, cas uint64) bool {
	if v := r.Header.Get("If-Match"); v != "" && v != "*" && v != etag(cas) {
		s.fallo(w, r, 412, "version", "El registro cambió desde que lo leíste", nil)
		return false
	}
	return true
}

func (s *Servidor) eliminar(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idRuta(w, r)
	if !ok {
		return
	}
	x, cas, err := s.repo.Interaccion(r.Context(), id)
	if err != nil {
		s.falloBD(w, r, err)
		return
	}
	if !s.coincide(w, r, cas) {
		return
	}
	if err := s.repo.Eliminar(r.Context(), id, cas); err != nil {
		s.falloBD(w, r, err)
		return
	}
	s.auditar(r, "eliminar", id)
	s.hub.cambio("interaccion.eliminada", metricas.EventoDe(x))
	w.WriteHeader(204)
}
