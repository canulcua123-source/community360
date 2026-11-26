// Package api expone la API REST y el WebSocket de Community 360.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/canuljesus/community360/internal/auth"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/etl"
	"github.com/canuljesus/community360/internal/metricas"
	"golang.org/x/time/rate"
)

// Repo es lo que la API necesita de la base de datos.
type Repo interface {
	Usuarios(context.Context) ([]etl.Usuario, error)
	Interacciones(context.Context) ([]etl.Interaccion, error)
	Motivos(context.Context, string) ([]metricas.Motivo, error)
	Buscar(context.Context, capella.Filtro) ([]etl.Interaccion, int, error)
	Usuario(context.Context, string) (etl.Usuario, error)
	Interaccion(context.Context, string) (etl.Interaccion, uint64, error)
	Crear(context.Context, etl.Interaccion) (uint64, error)
	Reemplazar(context.Context, etl.Interaccion, uint64) (uint64, error)
	Eliminar(context.Context, string, uint64) error
	Cuenta(context.Context, string) (capella.Cuenta, error)
}

type Config struct {
	TLS      bool     // HTTPS, propio o del proxy de la plataforma: cookies Secure y HSTS
	SaltosIP int      // >0: la IP del cliente es la entrada N, contando desde la derecha, de X-Forwarded-For
	Hosts    []string // valores de Host aceptados (evita DNS rebinding)
	Origenes []string // orígenes aceptados para WebSocket y CSRF
	Web      string   // carpeta web/dist
}

type Servidor struct {
	repo     Repo
	ses      *auth.Sesiones
	cfg      Config
	log      *slog.Logger
	hub      *hub
	lim      *limites
	limIP    *limites
	limLogin *limites
	argon    chan struct{} // Argon2 usa 19 MiB por intento: se limita la concurrencia
	senuelo  string

	padMu    sync.Mutex
	padron   []etl.Usuario
	padExp   time.Time // fresco hasta aquí
	padViejo time.Time // se puede servir aunque Capella falle hasta aquí
	padCarga chan struct{}
	padErr   error
}

func Nuevo(repo Repo, cfg Config, log *slog.Logger) (*Servidor, error) {
	sen, err := auth.Hash("senuelo-" + idCorto())
	if err != nil {
		return nil, err
	}
	s := &Servidor{repo: repo, ses: auth.NuevasSesiones(), cfg: cfg, log: log, senuelo: sen, argon: make(chan struct{}, 2),
		lim: nuevosLimites(rate.Limit(10), 40), limIP: nuevosLimites(rate.Limit(20), 80), limLogin: nuevosLimites(rate.Every(12*time.Second), 5)}
	s.hub = nuevoHub(s)
	s.ses.AlCerrar = s.hub.cerrarSesion
	return s, nil
}

func (s *Servidor) Handler() (http.Handler, error) {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/v1/auth/login", s.login)
	m.HandleFunc("POST /api/v1/auth/token", s.token)
	m.HandleFunc("POST /api/v1/auth/logout", s.con(s.logout))
	m.HandleFunc("GET /api/v1/auth/me", s.con(s.me))
	e := "GET /api/v1/estadisticas/"
	m.HandleFunc(e+"resumen", s.con(s.estad(func(us []etl.Usuario) any { return metricas.CalcularResumen(us) })))
	m.HandleFunc(e+"altas-mensuales", s.con(s.estad(func(us []etl.Usuario) any { return metricas.AltasMensuales(us) })))
	m.HandleFunc(e+"riesgo-matriz", s.con(s.estad(func(us []etl.Usuario) any { return metricas.MatrizRiesgo(us) })))
	m.HandleFunc(e+"geo", s.con(s.estad(func(us []etl.Usuario) any { return metricas.CalcularGeo(us) })))
	m.HandleFunc(e+"dimension/{dim}", s.con(s.dimension))
	m.HandleFunc(e+"proximos-inactivos", s.con(s.proximos))
	m.HandleFunc(e+"calidad", s.con(s.calidad))
	m.HandleFunc(e+"interacciones", s.con(s.indicadores))
	m.HandleFunc("GET /api/v1/interacciones", s.con(s.listar))
	m.HandleFunc("GET /api/v1/interacciones/{id}", s.con(s.obtener))
	m.HandleFunc("POST /api/v1/interacciones", s.con(s.escritura(s.crear)))
	m.HandleFunc("PUT /api/v1/interacciones/{id}", s.con(s.escritura(s.reemplazar)))
	m.HandleFunc("PATCH /api/v1/interacciones/{id}", s.con(s.escritura(s.parchar)))
	m.HandleFunc("DELETE /api/v1/interacciones/{id}", s.con(s.escritura(s.eliminar)))
	m.HandleFunc("GET /api/v1/ws", s.con(s.ws))

	raiz := http.NewServeMux()
	raiz.Handle("/api/", errores405(m))
	if err := s.paginas(raiz); err != nil {
		return nil, err
	}
	csrf := http.NewCrossOriginProtection()
	for _, o := range s.cfg.Origenes {
		if err := csrf.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.fallo(w, r, 403, "origen_no_permitido", "Origen no permitido", nil)
	}))
	return s.base(csrf.Handler(raiz)), nil
}

// errores405 da formato JSON a los 404 y 405 que genera el enrutador.
func errores405(m *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, p := m.Handler(r); p != "" {
			m.ServeHTTP(w, r)
			return
		}
		c := &soloEstado{h: http.Header{}}
		m.ServeHTTP(c, r)
		if a := c.h.Get("Allow"); c.st == 405 && a != "" {
			w.Header().Set("Allow", a)
			escribirError(w, r, 405, "metodo_no_permitido", "Método no permitido", nil)
			return
		}
		escribirError(w, r, 404, "no_encontrado", "Ruta inexistente", nil)
	})
}

type soloEstado struct {
	h  http.Header
	st int
}

func (c *soloEstado) Header() http.Header         { return c.h }
func (c *soloEstado) Write(b []byte) (int, error) { return len(b), nil }
func (c *soloEstado) WriteHeader(n int)           { c.st = n }

type clave int

const (
	claveID clave = iota
	claveSesion
)

func idCorto() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type registro struct {
	http.ResponseWriter
	st int
}

func (r *registro) WriteHeader(n int) {
	if r.st == 0 {
		r.st = n
	}
	r.ResponseWriter.WriteHeader(n)
}

func (r *registro) Write(b []byte) (int, error) {
	if r.st == 0 {
		r.st = 200
	}
	return r.ResponseWriter.Write(b)
}

func (r *registro) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// ip devuelve la IP del cliente. Sin proxy se usa la conexión; detrás de un proxy, solo la entrada
// que agregó el proxy de confianza (contando desde la derecha), porque el cliente controla las de la izquierda.
func (s *Servidor) ip(r *http.Request) string {
	if s.cfg.SaltosIP > 0 {
		var todas []string
		for _, v := range r.Header.Values("X-Forwarded-For") {
			for _, x := range strings.Split(v, ",") {
				todas = append(todas, strings.TrimSpace(x))
			}
		}
		if i := len(todas) - s.cfg.SaltosIP; i >= 0 && i < len(todas) {
			if a := net.ParseIP(todas[i]); a != nil {
				return a.String()
			}
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// base: id de petición, cabeceras, Host, límite por IP, recuperación y bitácora sin datos sensibles.
func (s *Servidor) base(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ini, id := time.Now(), idCorto()
		r = r.WithContext(context.WithValue(r.Context(), claveID, id))
		rw := &registro{ResponseWriter: w}
		c := rw.Header()
		c.Set("X-Request-Id", id)
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		c.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://tile.openstreetmap.org; connect-src 'self'; script-src 'self'; style-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			c.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			c.Set("Cache-Control", "no-store")
		}
		if s.cfg.TLS {
			c.Set("Strict-Transport-Security", "max-age=31536000")
		}
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				s.log.Error("panico", "request_id", id, "pila", string(debug.Stack()))
				if rw.st == 0 {
					s.fallo(rw, r, 500, "interno", "Error interno", nil)
				}
			}
			s.log.Info("http", "request_id", id, "metodo", r.Method, "ruta", r.URL.Path, "estado", rw.st, "ms", time.Since(ini).Milliseconds(), "ip", s.ip(r))
		}()
		if r.URL.Path == "/healthz" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			rw.Header().Set("Cache-Control", "no-store")
			rw.WriteHeader(http.StatusOK) // solo dice que el proceso vive; no revela nada de la base
			return
		}
		if !contiene(s.cfg.Hosts, r.Host) {
			s.fallo(rw, r, 403, "host_no_permitido", "Host no permitido", nil)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !s.limIP.permitir(s.ip(r)) {
			s.limitado(rw, r)
			return
		}
		h.ServeHTTP(rw, r)
	})
}

func contiene(xs []string, v string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func (s *Servidor) limitado(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "12")
	s.fallo(w, r, 429, "limite", "Demasiadas peticiones", nil)
}

func (s *Servidor) cookieNombre() string {
	if s.cfg.TLS {
		return "__Host-id"
	}
	return "id_local" // solo se permite sin TLS en loopback
}

// tokenDe: la cookie y el encabezado no se mezclan; el token nunca se acepta en la URL.
func (s *Servidor) tokenDe(r *http.Request) (tok string, bearer bool) {
	if h := r.Header.Get("Authorization"); h != "" {
		if t, ok := strings.CutPrefix(h, "Bearer "); ok {
			return t, true
		}
		return "", true
	}
	if c, err := r.Cookie(s.cookieNombre()); err == nil {
		return c.Value, false
	}
	return "", false
}

func (s *Servidor) sesionDe(r *http.Request) (auth.Sesion, bool) {
	t, b := s.tokenDe(r)
	if t == "" || len(t) > 100 {
		return auth.Sesion{}, false
	}
	x, ok := s.ses.Validar(t)
	return x, ok && x.Bearer == b // un token de cookie no sirve como Bearer ni al revés
}

func (s *Servidor) con(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		x, ok := s.sesionDe(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			s.fallo(w, r, 401, "no_autenticado", "Sesión ausente o vencida", nil)
			return
		}
		if !s.lim.permitir(x.ID) {
			s.limitado(w, r)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), claveSesion, x)))
	}
}

func sesion(r *http.Request) auth.Sesion {
	x, _ := r.Context().Value(claveSesion).(auth.Sesion)
	return x
}

// escritura: solo rol operador con Bearer. El navegador (cookie) nunca puede modificar datos.
func (s *Servidor) escritura(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if x := sesion(r); x.Rol != "operador" || !x.Bearer {
			s.log.Warn("acceso_denegado", "request_id", r.Context().Value(claveID), "usuario", x.Usuario, "ruta", r.URL.Path)
			s.fallo(w, r, 403, "sin_permiso", "Se requiere rol operador con token Bearer", nil)
			return
		}
		h(w, r)
	}
}

// ---- respuestas

func responder(w http.ResponseWriter, st int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(st)
	_ = json.NewEncoder(w).Encode(v)
}

func escribirError(w http.ResponseWriter, r *http.Request, st int, cod, msg string, campos map[string]string) {
	id, _ := r.Context().Value(claveID).(string)
	e := map[string]any{"codigo": cod, "mensaje": msg}
	if len(campos) > 0 {
		e["campos"] = campos
	}
	responder(w, st, map[string]any{"error": e, "request_id": id})
}

func (s *Servidor) fallo(w http.ResponseWriter, r *http.Request, st int, cod, msg string, campos map[string]string) {
	escribirError(w, r, st, cod, msg, campos)
}

// falloBD nunca devuelve detalles internos al cliente.
func (s *Servidor) falloBD(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, capella.ErrNoExiste):
		s.fallo(w, r, 404, "no_encontrado", "No existe", nil)
	case errors.Is(err, capella.ErrConflicto):
		s.fallo(w, r, 409, "conflicto", "El registro cambió mientras se procesaba", nil)
	default:
		s.log.Error("capella", "request_id", r.Context().Value(claveID), "error", err.Error())
		s.fallo(w, r, 503, "base_no_disponible", "La base de datos no respondió", nil)
	}
}

// ---- límites de tasa en memoria, con tope de claves

type limites struct {
	mu sync.Mutex
	m  map[string]*entrada
	r  rate.Limit
	b  int
}

type entrada struct {
	l *rate.Limiter
	t time.Time
}

func nuevosLimites(r rate.Limit, b int) *limites {
	return &limites{m: map[string]*entrada{}, r: r, b: b}
}

func (l *limites) permitir(k string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.m) > 5000 {
		for c, e := range l.m {
			if now.Sub(e.t) > 10*time.Minute {
				delete(l.m, c)
			}
		}
		if len(l.m) > 10000 {
			return false
		}
	}
	e := l.m[k]
	if e == nil {
		e = &entrada{l: rate.NewLimiter(l.r, l.b)}
		l.m[k] = e
	}
	e.t = now
	return e.l.Allow()
}

// ---- páginas

func (s *Servidor) paginas(m *http.ServeMux) error {
	if s.cfg.Web == "" {
		return nil
	}
	raiz, err := os.OpenRoot(s.cfg.Web) // os.Root impide salir de la carpeta
	if err != nil {
		return err
	}
	fs := http.FileServerFS(raiz.FS())
	pagina := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, raiz.FS(), "index.html")
	}
	m.HandleFunc("GET /login", pagina)
	m.HandleFunc("GET /dashboard", func(w http.ResponseWriter, r *http.Request) {
		if x, ok := s.sesionDe(r); !ok || x.Bearer {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		pagina(w, r)
	})
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/dashboard", http.StatusSeeOther) })
	m.Handle("GET /assets/", fs)
	return nil
}
