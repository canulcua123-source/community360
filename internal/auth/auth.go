// Package auth: contraseñas Argon2id y sesiones opacas del lado del servidor.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// Parámetros mínimos de OWASP para Argon2id: 19 MiB, t=2, p=1.
const (
	memoria     = 19456
	iteraciones = 2
	hilos       = 1
	MinPassword = 12
	MaxPassword = 128
)

func Hash(pw string) (string, error) {
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return "", err
	}
	h := argon2.IDKey([]byte(pw), sal, iteraciones, memoria, hilos, 32)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memoria, iteraciones, hilos, b.EncodeToString(sal), b.EncodeToString(h)), nil
}

// Verificar compara en tiempo constante. Rechaza parámetros fuera de rango para que un documento
// alterado no pueda pedir memoria sin límite.
func Verificar(pw, phc string) (bool, error) {
	p := strings.Split(phc, "$")
	if len(p) != 6 || p[1] != "argon2id" || p[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errors.New("formato de hash no soportado")
	}
	var m, t uint32
	var h uint8
	if n, err := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &m, &t, &h); err != nil || n != 3 || m < 7168 || m > 65536 || t < 1 || t > 10 || h < 1 || h > 4 {
		return false, errors.New("parámetros de hash fuera de rango")
	}
	sal, e1 := base64.RawStdEncoding.DecodeString(p[4])
	want, e2 := base64.RawStdEncoding.DecodeString(p[5])
	if e1 != nil || e2 != nil || len(sal) < 16 || len(want) != 32 {
		return false, errors.New("hash corrupto")
	}
	got := argon2.IDKey([]byte(pw), sal, t, m, h, 32)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// Sesion vive solo en memoria del servidor: reiniciar la API cierra todas.
type Sesion struct {
	ID      string // sha256 del token; nunca el token
	Usuario string
	Rol     string
	Bearer  bool
	Expira  time.Time // tope absoluto
	visto   time.Time
}

type Sesiones struct {
	mu                   sync.Mutex
	m                    map[string]*Sesion
	Inactividad          time.Duration
	Absoluta, AbsolutaBr time.Duration
	MaxPorUsuario        int
	ahora                func() time.Time
	AlCerrar             func(id string)
}

func NuevasSesiones() *Sesiones {
	return &Sesiones{m: map[string]*Sesion{}, Inactividad: 30 * time.Minute, Absoluta: 8 * time.Hour, AbsolutaBr: time.Hour,
		MaxPorUsuario: 10, ahora: time.Now, AlCerrar: func(string) {}}
}

func idDe(token string) string {
	h := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// Crear emite un token nuevo de 256 bits en cada inicio de sesión (evita fijación).
func (s *Sesiones) Crear(usuario, rol string, bearer bool) (string, Sesion, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", Sesion{}, err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	now := s.ahora()
	abs := s.Absoluta
	if bearer {
		abs = s.AbsolutaBr
	}
	x := &Sesion{ID: idDe(tok), Usuario: usuario, Rol: rol, Bearer: bearer, Expira: now.Add(abs), visto: now}
	var cerradas []string
	s.mu.Lock()
	for id, o := range s.m {
		if s.vencida(o, now) {
			delete(s.m, id)
			cerradas = append(cerradas, id)
		}
	}
	for {
		n, viejo := 0, (*Sesion)(nil)
		for _, o := range s.m {
			if o.Usuario == usuario {
				n++
				if viejo == nil || o.visto.Before(viejo.visto) {
					viejo = o
				}
			}
		}
		if n < s.MaxPorUsuario {
			break
		}
		delete(s.m, viejo.ID)
		cerradas = append(cerradas, viejo.ID)
	}
	s.m[x.ID] = x
	s.mu.Unlock()
	for _, id := range cerradas {
		s.AlCerrar(id)
	}
	return tok, *x, nil
}

func (s *Sesiones) vencida(x *Sesion, now time.Time) bool {
	return !now.Before(x.Expira) || now.Sub(x.visto) >= s.Inactividad
}

// Validar devuelve la sesión y renueva la inactividad.
func (s *Sesiones) Validar(token string) (Sesion, bool) { return s.buscar(idDe(token), true) }

// Vigente consulta sin renovar (para WebSocket: tener la página abierta no cuenta como actividad).
func (s *Sesiones) Vigente(id string) bool { _, ok := s.buscar(id, false); return ok }

func (s *Sesiones) buscar(id string, tocar bool) (Sesion, bool) {
	s.mu.Lock()
	x, ok := s.m[id]
	now := s.ahora()
	if !ok {
		s.mu.Unlock()
		return Sesion{}, false
	}
	if s.vencida(x, now) {
		delete(s.m, id)
		s.mu.Unlock()
		s.AlCerrar(id)
		return Sesion{}, false
	}
	if tocar {
		x.visto = now
	}
	c := *x
	s.mu.Unlock()
	return c, true
}

func (s *Sesiones) Cerrar(id string) {
	s.mu.Lock()
	delete(s.m, id)
	s.mu.Unlock()
	s.AlCerrar(id)
}
