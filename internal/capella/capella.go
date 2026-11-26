// Package capella conecta con Couchbase Capella mediante el SDK oficial de Go (gocb v2).
// Las credenciales se leen SOLO de variables de entorno; nunca se escriben en código ni en bitácoras.
package capella

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/couchbase/gocb/v2"
)

// Config de conexión.
type Config struct {
	ConnStr, Usuario, Password, Bucket, Scope string
}

// ConfigDesdeEntorno lee CAPELLA_CONNSTR, CAPELLA_USUARIO, CAPELLA_PASSWORD, CAPELLA_BUCKET y CAPELLA_SCOPE.
func ConfigDesdeEntorno() (Config, error) {
	c := Config{
		ConnStr:  os.Getenv("CAPELLA_CONNSTR"),
		Usuario:  os.Getenv("CAPELLA_USUARIO"),
		Password: os.Getenv("CAPELLA_PASSWORD"),
		Bucket:   valor(os.Getenv("CAPELLA_BUCKET"), "community360"),
		Scope:    valor(os.Getenv("CAPELLA_SCOPE"), "comunidad"),
	}
	var faltan []string
	for k, v := range map[string]string{"CAPELLA_CONNSTR": c.ConnStr, "CAPELLA_USUARIO": c.Usuario, "CAPELLA_PASSWORD": c.Password} {
		if v == "" {
			faltan = append(faltan, k)
		}
	}
	if len(faltan) > 0 {
		return c, fmt.Errorf("faltan variables de entorno: %s (ver .env.example)", strings.Join(faltan, ", "))
	}
	if !strings.HasPrefix(c.ConnStr, "couchbases://") {
		return c, errors.New("CAPELLA_CONNSTR debe usar TLS (couchbases://)")
	}
	return c, nil
}

func valor(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Cliente envuelve el clúster y el scope de trabajo.
type Cliente struct {
	cfg     Config
	cluster *gocb.Cluster
	bucket  *gocb.Bucket
	scope   *gocb.Scope
}

// Colecciones usadas por el proyecto.
var Colecciones = []string{"usuarios", "interacciones", "cuarentena", "bitacora_etl"}

// Conectar abre la conexión TLS y espera a que el bucket esté listo.
func Conectar(cfg Config) (*Cliente, error) {
	opts := gocb.ClusterOptions{Authenticator: gocb.PasswordAuthenticator{Username: cfg.Usuario, Password: cfg.Password}}
	if err := opts.ApplyProfile(gocb.ClusterConfigProfileWanDevelopment); err != nil {
		return nil, err
	}
	cl, err := gocb.Connect(cfg.ConnStr, opts)
	if err != nil {
		return nil, fmt.Errorf("conexión a Capella: %w", err)
	}
	b := cl.Bucket(cfg.Bucket)
	if err := b.WaitUntilReady(20*time.Second, nil); err != nil {
		return nil, fmt.Errorf("bucket %q no disponible (¿existe y el usuario tiene acceso?): %w", cfg.Bucket, err)
	}
	return &Cliente{cfg: cfg, cluster: cl, bucket: b, scope: b.Scope(cfg.Scope)}, nil
}

// Cerrar libera la conexión.
func (c *Cliente) Cerrar() { _ = c.cluster.Close(nil) }

// PrepararEsquema crea scope, colecciones e índices si no existen.
// Si la credencial no tiene permisos de administración, se limita a comprobar que existan
// (pueden crearse antes desde la consola con docs/capella_esquema.sql). Devuelve avisos no fatales.
func (c *Cliente) PrepararEsquema() ([]string, error) {
	var avisos []string
	mgr := c.bucket.CollectionsV2()
	if err := mgr.CreateScope(c.cfg.Scope, nil); err != nil && !errors.Is(err, gocb.ErrScopeExists) {
		avisos = append(avisos, "no se pudo crear el scope (se asume creado en consola): "+err.Error())
	}
	for _, col := range Colecciones {
		if err := mgr.CreateCollection(c.cfg.Scope, col, nil, nil); err != nil && !errors.Is(err, gocb.ErrCollectionExists) {
			avisos = append(avisos, "no se pudo crear la colección "+col+": "+err.Error())
		}
	}
	scopes, err := mgr.GetAllScopes(nil)
	if err == nil {
		existentes := map[string]bool{}
		for _, s := range scopes {
			if s.Name == c.cfg.Scope {
				for _, col := range s.Collections {
					existentes[col.Name] = true
				}
			}
		}
		for _, col := range Colecciones {
			if !existentes[col] {
				return avisos, fmt.Errorf("la colección %s.%s no existe y no se pudo crear; créala en la consola (docs/capella_esquema.sql)", c.cfg.Scope, col)
			}
		}
	}
	time.Sleep(2 * time.Second) // las colecciones nuevas tardan un momento en propagarse
	indices := []string{
		"CREATE PRIMARY INDEX IF NOT EXISTS ON %s.usuarios",
		"CREATE PRIMARY INDEX IF NOT EXISTS ON %s.interacciones",
		"CREATE PRIMARY INDEX IF NOT EXISTS ON %s.cuarentena",
		"CREATE INDEX IF NOT EXISTS idx_usr_estatus ON %s.usuarios(estatus, ultima_actividad)",
		"CREATE INDEX IF NOT EXISTS idx_usr_consent ON %s.usuarios(consentimiento_datos)",
		"CREATE INDEX IF NOT EXISTS idx_int_usuario_fecha ON %s.interacciones(id_usuario, fecha_hora)",
	}
	for _, q := range indices {
		if _, err := c.cluster.Query(fmt.Sprintf(q, c.ruta()), &gocb.QueryOptions{Timeout: 2 * time.Minute}); err != nil {
			avisos = append(avisos, "índice no creado ("+err.Error()+"); créalo en la consola con docs/capella_esquema.sql")
		}
	}
	return avisos, nil
}

func (c *Cliente) ruta() string { return fmt.Sprintf("`%s`.`%s`", c.cfg.Bucket, c.cfg.Scope) }

// Documento es cualquier valor con clave.
type Documento struct {
	Clave string
	Valor any
}

// ResultadoCarga registra operaciones confirmadas y fallidas (las fallas no se cuentan como cargas).
type ResultadoCarga struct {
	Coleccion   string   `json:"coleccion"`
	Enviados    int      `json:"enviados"`
	Confirmados int      `json:"confirmados"`
	Fallidos    int      `json:"fallidos"`
	Errores     []string `json:"errores,omitempty"`
}

// Upsert escribe documentos en paralelo (repetible: la misma clave se reemplaza, no se duplica).
func (c *Cliente) Upsert(coleccion string, docs []Documento) ResultadoCarga {
	col := c.scope.Collection(coleccion)
	r := ResultadoCarga{Coleccion: coleccion, Enviados: len(docs)}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for _, d := range docs {
		wg.Add(1)
		sem <- struct{}{}
		go func(d Documento) {
			defer wg.Done()
			defer func() { <-sem }()
			_, err := col.Upsert(d.Clave, d.Valor, &gocb.UpsertOptions{Timeout: 15 * time.Second})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				r.Fallidos++
				if len(r.Errores) < 10 {
					r.Errores = append(r.Errores, d.Clave+": "+err.Error())
				}
				return
			}
			r.Confirmados++
		}(d)
	}
	wg.Wait()
	return r
}

// Verificacion contiene los conteos consultados en Capella con SQL++.
type Verificacion struct {
	Consultas map[string]string `json:"consultas"`
	Valores   map[string]int    `json:"valores"`
}

// Verificar ejecuta consultas SQL++ con consistencia request_plus para ver la carga recién hecha.
// Los conteos "lote_*" se filtran por el lote actual para compararlos con lo aceptado por el ETL;
// "total_*" incluye documentos de cargas anteriores o creados después por la API.
func (c *Cliente) Verificar(ctx context.Context, lote string) (Verificacion, error) {
	r := c.ruta()
	v := Verificacion{Consultas: map[string]string{
		"lote_usuarios":              fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.usuarios WHERE lote_etl = $lote", r),
		"lote_interacciones":         fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.interacciones WHERE lote_etl = $lote", r),
		"lote_cuarentena":            fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.cuarentena WHERE lote_etl = $lote", r),
		"total_usuarios":             fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.usuarios", r),
		"total_interacciones":        fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.interacciones", r),
		"sin_consentimiento":         fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.usuarios WHERE consentimiento_datos = false", r),
		"sin_consentimiento_con_geo": fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.usuarios WHERE consentimiento_datos = false AND ubicacion IS NOT MISSING", r),
		// interacciones de usuarios sin consentimiento que conserven alguna clave geográfica en extra
		"interacciones_sin_consentimiento_con_geo": fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.interacciones i JOIN %s.usuarios u ON KEYS 'usuario::' || i.id_usuario "+
			"WHERE u.consentimiento_datos = false AND (i.ubicacion IS NOT MISSING OR ANY k IN OBJECT_NAMES(IFMISSINGORNULL(i.extra, {})) SATISFIES "+
			"REGEXP_CONTAINS(LOWER(k), '(^|_)(pais|estado|ciudad|municipio|localidad|colonia|direccion|ubicacion|geo|lat|latitud|lon|lng|longitud|coordenadas?|zona_horaria|timezone|cp|codigo_postal|ip)($|_)') END)", r, r),
		"interacciones_huerfanas":      fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.interacciones i WHERE NOT EXISTS (SELECT RAW 1 FROM %s.usuarios u USE KEYS 'usuario::' || i.id_usuario)", r, r),
		"usuarios_coordenadas_en_cero": fmt.Sprintf("SELECT RAW COUNT(*) FROM %s.usuarios WHERE ubicacion.latitud = 0 AND ubicacion.longitud = 0", r),
	}, Valores: map[string]int{}}
	for k, q := range v.Consultas {
		res, err := c.cluster.Query(q, &gocb.QueryOptions{ScanConsistency: gocb.QueryScanConsistencyRequestPlus, Context: ctx,
			NamedParameters: map[string]any{"lote": lote}})
		if err != nil {
			return v, fmt.Errorf("verificación %s: %w", k, err)
		}
		var n int
		if err := res.One(&n); err != nil {
			return v, fmt.Errorf("verificación %s: %w", k, err)
		}
		v.Valores[k] = n
	}
	return v, nil
}
