package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/canuljesus/community360/internal/auth"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/etl"
	"github.com/canuljesus/community360/internal/metricas"
	"github.com/coder/websocket"
)

const clavePrueba = "clave-larga-de-prueba"

// memoria es un repositorio falso: estas pruebas no tocan Capella.
type memoria struct {
	mu   sync.Mutex
	us   map[string]etl.Usuario
	xs   map[string]etl.Interaccion
	cas  map[string]uint64
	n    uint64
	ctas map[string]capella.Cuenta
}

func (m *memoria) Usuarios(context.Context) (o []etl.Usuario, _ error) {
	for _, u := range m.us {
		o = append(o, u)
	}
	return o, nil
}
func (m *memoria) Interacciones(context.Context) (o []etl.Interaccion, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.xs {
		o = append(o, x)
	}
	return o, nil
}
func (m *memoria) Motivos(context.Context, string) ([]metricas.Motivo, error) { return nil, nil }
func (m *memoria) Buscar(c context.Context, f capella.Filtro) ([]etl.Interaccion, int, error) {
	o, _ := m.Interacciones(c)
	return o, len(o), nil
}
func (m *memoria) Usuario(_ context.Context, id string) (etl.Usuario, error) {
	if u, ok := m.us[id]; ok {
		return u, nil
	}
	return etl.Usuario{}, capella.ErrNoExiste
}
func (m *memoria) Interaccion(_ context.Context, id string) (etl.Interaccion, uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.xs[id]; ok {
		return x, m.cas[id], nil
	}
	return etl.Interaccion{}, 0, capella.ErrNoExiste
}
func (m *memoria) Crear(_ context.Context, x etl.Interaccion) (uint64, error) { return m.poner(x), nil }
func (m *memoria) poner(x etl.Interaccion) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n++
	m.xs[x.IDInteraccion], m.cas[x.IDInteraccion] = x, m.n
	return m.n
}
func (m *memoria) Reemplazar(_ context.Context, x etl.Interaccion, cas uint64) (uint64, error) {
	m.mu.Lock()
	ok := m.cas[x.IDInteraccion] == cas
	m.mu.Unlock()
	if !ok {
		return 0, capella.ErrConflicto
	}
	return m.poner(x), nil
}
func (m *memoria) Eliminar(_ context.Context, id string, cas uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cas[id] != cas {
		return capella.ErrConflicto
	}
	delete(m.xs, id)
	return nil
}
func (m *memoria) Cuenta(_ context.Context, u string) (capella.Cuenta, error) {
	if c, ok := m.ctas[u]; ok {
		return c, nil
	}
	return capella.Cuenta{}, capella.ErrNoExiste
}

func p(s string) *string { return &s }

func montar(t *testing.T) (*httptest.Server, *Servidor, *memoria) {
	t.Helper()
	h, err := auth.Hash(clavePrueba)
	if err != nil {
		t.Fatal(err)
	}
	m := &memoria{xs: map[string]etl.Interaccion{}, cas: map[string]uint64{}, us: map[string]etl.Usuario{
		"U000001": {IDUsuario: "U000001", Estatus: "activo", UltimaActividad: p("2026-11-09"), FechaIngreso: p("2026-01-01"), ConsentimientoDatos: true, Ubicacion: &etl.Ubicacion{Ciudad: p("Mérida")}},
		"U000002": {IDUsuario: "U000002", Estatus: "en_riesgo", UltimaActividad: p("2026-10-09"), FechaIngreso: p("2026-01-01")},
	}, ctas: map[string]capella.Cuenta{"ana": {Usuario: "ana", Hash: h, Rol: "analista", Activa: true}, "oper": {Usuario: "oper", Hash: h, Rol: "operador", Activa: true}, "baja": {Usuario: "baja", Hash: h, Rol: "operador"}}}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/index.html", []byte("<title>c360</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	host := ts.Listener.Addr().String()
	s, err := Nuevo(m, Config{Hosts: []string{host}, Origenes: []string{"http://" + host}, Web: dir}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.limLogin = nuevosLimites(1000, 1000)
	s.lim, s.limIP = nuevosLimites(1000, 1000), nuevosLimites(1000, 1000)
	ts.Config.Handler, err = s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	ts.Start()
	t.Cleanup(ts.Close)
	return ts, s, m
}

func pedir(t *testing.T, ts *httptest.Server, met, ruta, cuerpo string, hs ...string) (*http.Response, string) {
	t.Helper()
	r, _ := http.NewRequest(met, ts.URL+ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hs); i += 2 {
		if hs[i] == "Host" {
			r.Host = hs[i+1]
		}
		r.Header.Set(hs[i], hs[i+1])
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	x, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Body.Close()
	b, _ := io.ReadAll(x.Body)
	return x, string(b)
}

func bearer(t *testing.T, ts *httptest.Server, u string) string {
	t.Helper()
	x, b := pedir(t, ts, "POST", "/api/v1/auth/token", `{"usuario":"`+u+`","password":"`+clavePrueba+`"}`)
	var v struct{ Token string }
	if x.StatusCode != 200 || json.Unmarshal([]byte(b), &v) != nil || v.Token == "" {
		t.Fatalf("token %d %s", x.StatusCode, b)
	}
	return "Bearer " + v.Token
}

func cookie(t *testing.T, ts *httptest.Server, u string) string {
	t.Helper()
	x, b := pedir(t, ts, "POST", "/api/v1/auth/login", `{"usuario":"`+u+`","password":"`+clavePrueba+`"}`)
	if x.StatusCode != 200 || strings.Contains(b, "token") {
		t.Fatalf("login %d %s", x.StatusCode, b)
	}
	c := x.Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Errorf("cookie insegura: %+v", c)
	}
	return c.Name + "=" + c.Value
}

const buena = `{"id_usuario":"U000001","fecha_hora":"2026-11-08T12:00:00Z","plataforma":"Discord","tipo_interaccion":"comentario","tema":"videojuegos","contenido":"hola","sentimiento":0.5,"etiquetas":["Arte","arte"]}`

func TestTodasLasRutasExigenSesion(t *testing.T) {
	ts, _, _ := montar(t)
	for _, r := range []string{"GET /auth/me", "POST /auth/logout", "GET /estadisticas/resumen", "GET /estadisticas/dimension/edad", "GET /estadisticas/altas-mensuales", "GET /estadisticas/riesgo-matriz", "GET /estadisticas/geo", "GET /estadisticas/proximos-inactivos", "GET /estadisticas/calidad", "GET /estadisticas/interacciones", "GET /interacciones", "GET /interacciones/x", "POST /interacciones", "PUT /interacciones/x", "PATCH /interacciones/x", "DELETE /interacciones/x", "GET /ws"} {
		met, ruta, _ := strings.Cut(r, " ")
		for _, h := range [][]string{nil, {"Authorization", "Bearer inventado"}, {"Cookie", "id_local=inventado"}} {
			if x, _ := pedir(t, ts, met, "/api/v1"+ruta, "", h...); x.StatusCode != 401 {
				t.Errorf("%s con %v = %d", r, h, x.StatusCode)
			}
		}
	}
	if x, _ := pedir(t, ts, "GET", "/dashboard", ""); x.StatusCode != 303 || x.Header.Get("Location") != "/login" {
		t.Errorf("dashboard sin sesión = %d", x.StatusCode)
	}
	if x, _ := pedir(t, ts, "GET", "/dashboard", "", "Cookie", cookie(t, ts, "ana")); x.StatusCode != 200 {
		t.Errorf("dashboard con sesión = %d", x.StatusCode)
	}
}

func TestCredencialesYSeparacionDeSesiones(t *testing.T) {
	ts, _, _ := montar(t)
	var cuerpos []string
	for _, c := range []string{`{"usuario":"ana","password":"mala"}`, `{"usuario":"nadie","password":"mala"}`, `{"usuario":"baja","password":"` + clavePrueba + `"}`, `{"usuario":"' OR 1=1","password":"x"}`} {
		x, b := pedir(t, ts, "POST", "/api/v1/auth/login", c)
		if x.StatusCode != 401 {
			t.Errorf("%s = %d", c, x.StatusCode)
		}
		cuerpos = append(cuerpos, strings.Split(b, "request_id")[0])
	}
	for _, b := range cuerpos {
		if b != cuerpos[0] {
			t.Error("el mensaje revela si la cuenta existe")
		}
	}
	tok := strings.TrimPrefix(bearer(t, ts, "oper"), "Bearer ")
	_, val, _ := strings.Cut(cookie(t, ts, "oper"), "=")
	if x, _ := pedir(t, ts, "GET", "/api/v1/auth/me", "", "Cookie", "id_local="+tok); x.StatusCode != 401 {
		t.Error("un Bearer sirvió como cookie")
	}
	if x, _ := pedir(t, ts, "POST", "/api/v1/interacciones", buena, "Authorization", "Bearer "+val); x.StatusCode != 401 {
		t.Error("una cookie sirvió como Bearer")
	}
	if x, _ := pedir(t, ts, "GET", "/api/v1/auth/me?token="+tok, ""); x.StatusCode != 401 {
		t.Error("token aceptado en la URL")
	}
}

func TestPermisosDeEscritura(t *testing.T) {
	ts, _, m := montar(t)
	m.poner(etl.Interaccion{IDInteraccion: "A1", IDUsuario: "U000001"})
	for n, h := range map[string][]string{"analista": {"Authorization", bearer(t, ts, "ana")}, "operador con cookie": {"Cookie", cookie(t, ts, "oper")}} {
		for _, r := range []string{"POST /interacciones", "PUT /interacciones/A1", "PATCH /interacciones/A1", "DELETE /interacciones/A1"} {
			met, ruta, _ := strings.Cut(r, " ")
			if x, _ := pedir(t, ts, met, "/api/v1"+ruta, buena, h...); x.StatusCode != 403 {
				t.Errorf("%s %s = %d", n, r, x.StatusCode)
			}
		}
	}
}

func TestCRUDYConcurrencia(t *testing.T) {
	ts, _, m := montar(t)
	a := bearer(t, ts, "oper")
	x, b := pedir(t, ts, "POST", "/api/v1/interacciones", buena, "Authorization", a)
	if x.StatusCode != 201 {
		t.Fatalf("%d %s", x.StatusCode, b)
	}
	loc, et := x.Header.Get("Location"), x.Header.Get("ETag")
	var d etl.Interaccion
	_ = json.Unmarshal([]byte(b), &d)
	if len(d.Etiquetas) != 1 || d.Lote != "api" || *d.LongitudTexto != 4 {
		t.Errorf("%+v", d)
	}
	if x, _ = pedir(t, ts, "PATCH", loc, `{"sentimiento":-1}`, "Authorization", a, "If-Match", et); x.StatusCode != 200 {
		t.Fatal(x.StatusCode)
	}
	if got := m.xs[d.IDInteraccion]; *got.Sentimiento != -1 || *got.Tema != "videojuegos" {
		t.Errorf("PATCH perdió datos: %+v", got)
	}
	if x, _ = pedir(t, ts, "DELETE", loc, "", "Authorization", a, "If-Match", et); x.StatusCode != 412 {
		t.Errorf("ETag viejo = %d", x.StatusCode)
	}
	if x, _ = pedir(t, ts, "DELETE", loc, "", "Authorization", a); x.StatusCode != 204 {
		t.Error(x.StatusCode)
	}
	if x, _ = pedir(t, ts, "GET", loc, "", "Authorization", a); x.StatusCode != 404 {
		t.Error(x.StatusCode)
	}
}

func TestValidacion(t *testing.T) {
	ts, _, m := montar(t)
	a := bearer(t, ts, "oper")
	con := func(v, n string) string { return strings.Replace(buena, v, n, 1) }
	for n, c := range map[string]struct {
		b  string
		st int
	}{
		"malformado": {`{"id`, 400}, "sobrante": {buena + `{}`, 400}, "grande": {`{"contenido":"` + strings.Repeat("a", 20000) + `"}`, 413},
		"vacío": {`{}`, 422}, "campo extra": {con(`{`, `{"lote_etl":"x",`), 422}, "geo": {con(`{`, `{"ubicacion":{"ciudad":"x"},`), 422}, "tipo json": {con(`0.5`, `"0.5"`), 422},
		"rango": {con(`0.5`, `2`), 422}, "futuro": {con(`2026-11-08`, `2999-11-08`), 422}, "usuario": {con(`U000001`, `U999999`), 422}, "formato": {con(`U000001`, `U1' OR '1`), 422}, "lista": {con(`Discord`, `MySpace`), 422},
		"lugar sin consentimiento": {strings.Replace(con(`U000001`, `U000002`), `hola`, `voy a MERIDA`, 1), 422}, "lugar en etiqueta": {strings.Replace(con(`U000001`, `U000002`), `"Arte"`, `"mérida"`, 1), 422}, "lugar en tema": {strings.Replace(con(`U000001`, `U000002`), `videojuegos`, `reunion_merida`, 1), 422},
	} {
		if x, b := pedir(t, ts, "POST", "/api/v1/interacciones", c.b, "Authorization", a); x.StatusCode != c.st {
			t.Errorf("%s = %d %s", n, x.StatusCode, b)
		}
	}
	if len(m.xs) != 0 {
		t.Error("se guardó una interacción inválida")
	}
	if x, _ := pedir(t, ts, "POST", "/api/v1/interacciones", buena, "Authorization", a, "Content-Type", "text/plain"); x.StatusCode != 415 {
		t.Error(x.StatusCode)
	}
	for r, st := range map[string]int{"/interacciones?limit=101": 422, "/interacciones?x=1": 422, "/interacciones?desde=ayer": 422, "/interacciones/..%2f..": 404, "/estadisticas/dimension/hash": 404, "/nada": 404} {
		if x, _ := pedir(t, ts, "GET", "/api/v1"+r, "", "Authorization", a); x.StatusCode != st {
			t.Errorf("%s = %d", r, x.StatusCode)
		}
	}
	if x, b := pedir(t, ts, "PUT", "/api/v1/interacciones", "{}", "Authorization", a); x.StatusCode != 405 || x.Header.Get("Allow") == "" || !strings.Contains(b, "request_id") {
		t.Errorf("405: %d %q %s", x.StatusCode, x.Header.Get("Allow"), b)
	}
}

func TestCambiarDeUsuarioNoArrastraUbicacion(t *testing.T) {
	ts, _, m := montar(t)
	m.poner(etl.Interaccion{IDInteraccion: "A1", IDUsuario: "U000001", FechaHora: "2026-11-08T12:00:00Z", Ubicacion: &etl.Ubicacion{Ciudad: p("Mérida")}})
	if x, b := pedir(t, ts, "PATCH", "/api/v1/interacciones/A1", `{"id_usuario":"U000002"}`, "Authorization", bearer(t, ts, "oper")); x.StatusCode != 200 {
		t.Fatal(b)
	}
	if m.xs["A1"].Ubicacion != nil {
		t.Error("un usuario sin consentimiento heredó la ubicación")
	}
}

func TestOrigenHostYCabeceras(t *testing.T) {
	ts, _, _ := montar(t)
	c := cookie(t, ts, "ana")
	if x, _ := pedir(t, ts, "POST", "/api/v1/auth/logout", "", "Cookie", c, "Origin", "https://malo.example", "Sec-Fetch-Site", "cross-site"); x.StatusCode != 403 {
		t.Errorf("CSRF = %d", x.StatusCode)
	}
	if x, _ := pedir(t, ts, "GET", "/api/v1/auth/me", "", "Cookie", c, "Host", "malo.example"); x.StatusCode != 403 {
		t.Errorf("Host = %d", x.StatusCode)
	}
	x, _ := pedir(t, ts, "GET", "/api/v1/auth/me", "", "Cookie", c, "Origin", "https://malo.example")
	for h, v := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY"} {
		if x.Header.Get(h) != v {
			t.Errorf("%s=%q", h, x.Header.Get(h))
		}
	}
	if x.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("no debe haber CORS")
	}
}

func TestLimiteDeLogin(t *testing.T) {
	ts, s, _ := montar(t)
	s.limLogin = nuevosLimites(0.01, 3)
	st := 0
	for range 4 {
		x, _ := pedir(t, ts, "POST", "/api/v1/auth/login", `{"usuario":"ana","password":"mala"}`)
		st = x.StatusCode
	}
	if st != 429 {
		t.Errorf("cuarto intento = %d", st)
	}
}

func leerWS(t *testing.T, c *websocket.Conn, tipo string) mensaje {
	t.Helper()
	ctx, f := context.WithTimeout(context.Background(), 5*time.Second)
	defer f()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(tipo, err)
		}
		var m mensaje
		_ = json.Unmarshal(b, &m)
		if m.Tipo == tipo {
			return m
		}
	}
}

func marcar(ts *httptest.Server, hs ...string) (*websocket.Conn, *http.Response, error) {
	h := http.Header{}
	for i := 0; i+1 < len(hs); i += 2 {
		h.Set(hs[i], hs[i+1])
	}
	return websocket.Dial(context.Background(), ts.URL+"/api/v1/ws", &websocket.DialOptions{HTTPHeader: h})
}

func TestWebSocketReflejaAltaCambioYBaja(t *testing.T) {
	ts, s, _ := montar(t)
	ck, a := cookie(t, ts, "ana"), bearer(t, ts, "oper")
	for _, o := range [][]string{{"Cookie", ck}, {"Cookie", ck, "Origin", "https://malo.example"}, {"Cookie", ck, "Origin", "null"}} {
		if _, x, err := marcar(ts, o...); err == nil || x == nil || x.StatusCode != 403 {
			t.Errorf("handshake aceptado con %v", o[2:])
		}
	}
	c, _, err := marcar(ts, "Cookie", ck, "Origin", ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	m := leerWS(t, c, "snapshot")
	if m.Indicadores.Total != 0 {
		t.Error(m.Indicadores.Total)
	}
	v := m.Version
	x, _ := pedir(t, ts, "POST", "/api/v1/interacciones", buena, "Authorization", a)
	loc := x.Header.Get("Location")
	m = leerWS(t, c, "interaccion.creada")
	if m.Indicadores.Total != 1 || m.Version <= v || *m.Indicadores.Sentimiento != 0.5 {
		t.Errorf("alta: %+v", m)
	}
	pedir(t, ts, "PATCH", loc, `{"sentimiento":-0.5}`, "Authorization", a)
	if m = leerWS(t, c, "interaccion.actualizada"); m.Indicadores.Total != 1 || m.Indicadores.Polaridad.Negativo != 1 || m.Indicadores.Polaridad.Positivo != 0 {
		t.Errorf("cambio: %+v", m.Indicadores)
	}
	pedir(t, ts, "DELETE", loc, "", "Authorization", a)
	if m = leerWS(t, c, "interaccion.eliminada"); m.Indicadores.Total != 0 || m.Indicadores.Sentimiento != nil {
		t.Errorf("baja: %+v", m.Indicadores)
	}
	pedir(t, ts, "POST", "/api/v1/auth/logout", "", "Cookie", ck)
	ctx, f := context.WithTimeout(context.Background(), 5*time.Second)
	defer f()
	for err = nil; err == nil; {
		_, _, err = c.Read(ctx)
	}
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("logout no cerró el WebSocket: %v", err)
	}
	_ = s
}

func TestWebSocketRechazaMensajesInvalidos(t *testing.T) {
	ts, _, _ := montar(t)
	for _, msg := range []string{"no json", `{"tipo":"borrar"}`, `{"tipo":"` + strings.Repeat("a", 5000) + `"}`} {
		c, _, err := marcar(ts, "Authorization", bearer(t, ts, "ana"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, f := context.WithTimeout(context.Background(), 5*time.Second)
		_ = c.Write(ctx, websocket.MessageText, []byte(msg))
		for err = nil; err == nil; {
			_, _, err = c.Read(ctx)
		}
		if st := websocket.CloseStatus(err); st != websocket.StatusPolicyViolation && st != websocket.StatusMessageTooBig {
			t.Errorf("%.20s: %v", msg, err)
		}
		f()
	}
}

func TestErroresNoFiltranDetalles(t *testing.T) {
	ts, s, _ := montar(t)
	a := bearer(t, ts, "ana")
	s.repo = roto{s.repo}
	x, b := pedir(t, ts, "GET", "/api/v1/estadisticas/resumen", "", "Authorization", a)
	if x.StatusCode != 503 || strings.Contains(b, "secreto") {
		t.Errorf("%d %s", x.StatusCode, b)
	}
}

type roto struct{ Repo }

func (roto) Usuarios(context.Context) ([]etl.Usuario, error) { return nil, io.ErrUnexpectedEOF }
