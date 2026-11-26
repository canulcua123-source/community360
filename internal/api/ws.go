package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/canuljesus/community360/internal/metricas"
	"github.com/coder/websocket"
)

const (
	maxConexiones   = 100
	maxPorUsuarioWS = 5
	maxMensajeWS    = 4 << 10
)

type cliente struct {
	ses, usuario string
	sal          chan []byte
	fin          context.CancelCauseFunc
}

type cierre struct {
	cod   websocket.StatusCode
	texto string
}

func (c cierre) Error() string { return c.texto }

// hub difunde cambios. version crece bajo el mismo candado que la lectura, así el orden es consistente.
type hub struct {
	s       *Servidor
	mu      sync.Mutex
	cs      map[*cliente]struct{}
	calc    sync.Mutex
	version int64
}

func nuevoHub(s *Servidor) *hub {
	// parte del reloj para que la versión siga creciendo si el servidor se reinicia
	return &hub{s: s, cs: map[*cliente]struct{}{}, version: time.Now().UnixMilli()}
}

type mensaje struct {
	Tipo        string                `json:"tipo"`
	Evento      *metricas.Evento      `json:"evento,omitempty"`
	Indicadores *metricas.Indicadores `json:"indicadores,omitempty"`
	Version     int64                 `json:"version,omitempty"`
	Total       *int                  `json:"total,omitempty"`
	TS          string                `json:"ts"`
}

func ahora() string { return time.Now().UTC().Format(time.RFC3339) }

// foto calcula los indicadores desde Capella y entrega el mensaje sin soltar el candado.
func (h *hub) foto(tipo string, ev *metricas.Evento, entregar func([]byte)) error {
	h.calc.Lock()
	defer h.calc.Unlock()
	ctx, fin := context.WithTimeout(context.Background(), 20*time.Second)
	defer fin()
	us, err := h.s.usuarios(ctx)
	if err != nil {
		return err
	}
	xs, err := h.s.repo.Interacciones(ctx)
	if err != nil {
		return err
	}
	h.version++
	ind := metricas.CalcularIndicadores(xs, us)
	b, err := json.Marshal(mensaje{Tipo: tipo, Evento: ev, Indicadores: &ind, Version: h.version, TS: ahora()})
	if err != nil {
		return err
	}
	entregar(b)
	return nil
}

// cambio se llama después de que Capella confirmó la escritura.
func (h *hub) cambio(tipo string, ev metricas.Evento) {
	go func() {
		if err := h.foto(tipo, &ev, h.difundir); err != nil {
			// la escritura ya se confirmó: se cierran los clientes para que reconecten y pidan una foto nueva
			h.s.log.Error("ws_recalculo", "error", err.Error())
			h.cerrarTodos(cierre{websocket.StatusTryAgainLater, "reintentar"})
		}
	}()
}

func (h *hub) difundir(b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.cs {
		h.enviar(c, b)
	}
}

// enviar no bloquea: un cliente lento se desconecta en vez de frenar a los demás.
func (h *hub) enviar(c *cliente, b []byte) {
	select {
	case c.sal <- b:
	default:
		c.fin(cierre{websocket.StatusTryAgainLater, "cliente lento"})
	}
}

func (h *hub) cerrarSesion(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.cs {
		if c.ses == id {
			c.fin(cierre{websocket.StatusPolicyViolation, "sesion terminada"})
		}
	}
}

func (h *hub) cerrarTodos(x cierre) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.cs {
		c.fin(x)
	}
}

func (h *hub) entrar(c *cliente) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for o := range h.cs {
		if o.usuario == c.usuario {
			n++
		}
	}
	if len(h.cs) >= maxConexiones || n >= maxPorUsuarioWS {
		return false
	}
	h.cs[c] = struct{}{}
	return true
}

func (h *hub) conexiones() {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := len(h.cs)
	b, _ := json.Marshal(mensaje{Tipo: "conexiones", Total: &n, TS: ahora()})
	for c := range h.cs {
		h.enviar(c, b)
	}
}

func (h *hub) salir(c *cliente) {
	h.mu.Lock()
	delete(h.cs, c)
	h.mu.Unlock()
	h.conexiones()
}

func (s *Servidor) ws(w http.ResponseWriter, r *http.Request) {
	x := sesion(r)
	var pats []string
	for _, o := range s.cfg.Origenes {
		if u, err := url.Parse(o); err == nil {
			pats = append(pats, u.Host)
		}
	}
	// El GET del handshake no pasa por la protección CSRF: se valida Origin aquí.
	if o := r.Header.Get("Origin"); o != "" {
		if !contiene(s.cfg.Origenes, o) {
			s.fallo(w, r, 403, "origen_no_permitido", "Origen no permitido", nil)
			return
		}
	} else if !x.Bearer {
		s.fallo(w, r, 403, "origen_no_permitido", "Falta Origin", nil)
		return
	}
	con, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: pats, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	con.SetReadLimit(maxMensajeWS)
	ctx, fin := context.WithCancelCause(context.Background())
	defer fin(nil)
	c := &cliente{ses: x.ID, usuario: x.Usuario, sal: make(chan []byte, 32), fin: fin}
	if !s.hub.entrar(c) {
		_ = con.Close(websocket.StatusTryAgainLater, "demasiadas conexiones")
		return
	}
	defer s.hub.salir(c)
	if !s.ses.Vigente(x.ID) { // pudo cerrarse entre la autenticación y el registro
		_ = con.Close(websocket.StatusPolicyViolation, "sesion terminada")
		return
	}
	s.hub.conexiones()
	pedir := func() {
		if err := s.hub.foto("snapshot", nil, func(b []byte) { s.hub.enviar(c, b) }); err != nil {
			s.log.Error("ws_foto", "error", err.Error())
			fin(cierre{websocket.StatusTryAgainLater, "reintentar"})
		}
	}
	go pedir()
	go s.leerWS(con, c, pedir)

	tic := time.NewTicker(30 * time.Second)
	defer tic.Stop()
	for {
		select {
		case <-ctx.Done():
			cod, txt := websocket.StatusNormalClosure, ""
			if x, ok := context.Cause(ctx).(cierre); ok {
				cod, txt = x.cod, x.texto
			}
			_ = con.Close(cod, txt)
			return
		case b := <-c.sal:
			e, f := context.WithTimeout(context.Background(), 10*time.Second)
			err := con.Write(e, websocket.MessageText, b)
			f()
			if err != nil && ctx.Err() == nil {
				_ = con.CloseNow()
				return
			}
		case <-tic.C:
			if !s.ses.Vigente(c.ses) {
				fin(cierre{websocket.StatusPolicyViolation, "sesion terminada"})
				continue
			}
			e, f := context.WithTimeout(context.Background(), 10*time.Second)
			err := con.Ping(e)
			f()
			if err != nil && ctx.Err() == nil {
				_ = con.CloseNow()
				return
			}
		}
	}
}

// leerWS no usa el contexto de la conexión: cancelarlo cortaría el socket antes de enviar el código de cierre.
func (s *Servidor) leerWS(con *websocket.Conn, c *cliente, pedir func()) {
	lim := nuevosLimites(1, 20) // 60 mensajes por minuto
	var ult time.Time
	for {
		t, b, err := con.Read(context.Background())
		if err != nil {
			c.fin(nil)
			return
		}
		var m struct {
			Tipo string `json:"tipo"`
		}
		if t != websocket.MessageText || json.Unmarshal(b, &m) != nil || !lim.permitir("x") {
			c.fin(cierre{websocket.StatusPolicyViolation, "mensaje invalido"})
			return
		}
		switch m.Tipo {
		case "ping":
			p, _ := json.Marshal(mensaje{Tipo: "pong", TS: ahora()})
			s.hub.enviar(c, p)
		case "snapshot":
			if time.Since(ult) > 2*time.Second { // cada foto consulta la base
				ult = time.Now()
				go pedir()
			}
		default:
			c.fin(cierre{websocket.StatusPolicyViolation, "tipo desconocido"})
			return
		}
	}
}
