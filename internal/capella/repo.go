package capella

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/canuljesus/community360/internal/etl"
	"github.com/canuljesus/community360/internal/metricas"
	"github.com/couchbase/gocb/v2"
)

var (
	ErrNoExiste  = errors.New("no existe")
	ErrConflicto = errors.New("el documento cambió o ya existe")
)

// Cuenta de acceso al dashboard (colección cuentas_acceso, clave cuenta::<usuario>).
type Cuenta struct {
	Tipo    string `json:"tipo"`
	Usuario string `json:"usuario"`
	Hash    string `json:"hash"`
	Rol     string `json:"rol"`
	Activa  bool   `json:"activa"`
	Creada  string `json:"creada"`
}

// Filtro de interacciones. Todo valor viaja como parámetro, nunca concatenado.
type Filtro struct {
	Tipo, Plataforma, Tema, IDUsuario, Desde, Hasta string
	Pagina, Limite                                  int
}

func traducir(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gocb.ErrDocumentNotFound):
		return ErrNoExiste
	case errors.Is(err, gocb.ErrCasMismatch), errors.Is(err, gocb.ErrDocumentExists):
		return ErrConflicto
	}
	return err
}

func leer[T any](ctx context.Context, c *Cliente, q string, p map[string]any) ([]T, error) {
	r, err := c.cluster.Query(q, &gocb.QueryOptions{ScanConsistency: gocb.QueryScanConsistencyRequestPlus, Context: ctx, NamedParameters: p, Readonly: true, Timeout: 20 * time.Second})
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []T{}
	for r.Next() {
		var x T
		if err := r.Row(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, r.Err()
}

func (c *Cliente) Usuarios(ctx context.Context) ([]etl.Usuario, error) {
	return leer[etl.Usuario](ctx, c, "SELECT RAW u FROM "+c.ruta()+".usuarios u", nil)
}

func (c *Cliente) Interacciones(ctx context.Context) ([]etl.Interaccion, error) {
	return leer[etl.Interaccion](ctx, c, "SELECT RAW i FROM "+c.ruta()+".interacciones i", nil)
}

func (c *Cliente) Motivos(ctx context.Context, lote string) ([]metricas.Motivo, error) {
	return leer[metricas.Motivo](ctx, c, "SELECT q.motivo, COUNT(*) AS total FROM "+c.ruta()+".cuarentena q WHERE q.lote_etl = $lote AND q.origen = 'interacciones' GROUP BY q.motivo ORDER BY total DESC", map[string]any{"lote": lote})
}

func (c *Cliente) Buscar(ctx context.Context, f Filtro) ([]etl.Interaccion, int, error) {
	w, p := " WHERE TRUE", map[string]any{}
	for _, x := range []struct{ campo, op, nombre, valor string }{
		{"tipo_interaccion", "=", "tipo", f.Tipo}, {"plataforma", "=", "plataforma", f.Plataforma}, {"tema", "=", "tema", f.Tema},
		{"id_usuario", "=", "usuario", f.IDUsuario}, {"fecha_hora", ">=", "desde", f.Desde}, {"fecha_hora", "<", "hasta", f.Hasta}} {
		if x.valor != "" {
			w += fmt.Sprintf(" AND i.%s %s $%s", x.campo, x.op, x.nombre)
			p[x.nombre] = x.valor
		}
	}
	n, err := leer[int](ctx, c, "SELECT RAW COUNT(*) FROM "+c.ruta()+".interacciones i"+w, p)
	if err != nil {
		return nil, 0, err
	}
	p["lim"], p["off"] = f.Limite, (f.Pagina-1)*f.Limite
	xs, err := leer[etl.Interaccion](ctx, c, "SELECT RAW i FROM "+c.ruta()+".interacciones i"+w+" ORDER BY i.fecha_hora DESC, i.id_interaccion LIMIT $lim OFFSET $off", p)
	if err != nil || len(n) == 0 {
		return nil, 0, err
	}
	return xs, n[0], nil
}

func (c *Cliente) Usuario(ctx context.Context, id string) (u etl.Usuario, err error) {
	_, err = c.obtener(ctx, "usuarios", "usuario::"+id, &u)
	return u, err
}

func (c *Cliente) Interaccion(ctx context.Context, id string) (x etl.Interaccion, cas uint64, err error) {
	cas, err = c.obtener(ctx, "interacciones", "interaccion::"+id, &x)
	return x, cas, err
}

func (c *Cliente) Cuenta(ctx context.Context, usuario string) (a Cuenta, err error) {
	_, err = c.obtener(ctx, "cuentas_acceso", "cuenta::"+usuario, &a)
	return a, err
}

func (c *Cliente) obtener(ctx context.Context, col, clave string, dest any) (uint64, error) {
	r, err := c.scope.Collection(col).Get(clave, &gocb.GetOptions{Context: ctx, Timeout: 5 * time.Second})
	if err != nil {
		return 0, traducir(err)
	}
	return uint64(r.Cas()), r.Content(dest)
}

func (c *Cliente) Crear(ctx context.Context, x etl.Interaccion) (uint64, error) {
	r, err := c.scope.Collection("interacciones").Insert(x.Clave(), x, &gocb.InsertOptions{Context: ctx, Timeout: 10 * time.Second})
	if err != nil {
		return 0, traducir(err)
	}
	return uint64(r.Cas()), nil
}

// Reemplazar exige el CAS leído: dos ediciones simultáneas no se pisan.
func (c *Cliente) Reemplazar(ctx context.Context, x etl.Interaccion, cas uint64) (uint64, error) {
	r, err := c.scope.Collection("interacciones").Replace(x.Clave(), x, &gocb.ReplaceOptions{Context: ctx, Cas: gocb.Cas(cas), Timeout: 10 * time.Second})
	if err != nil {
		return 0, traducir(err)
	}
	return uint64(r.Cas()), nil
}

func (c *Cliente) Eliminar(ctx context.Context, id string, cas uint64) error {
	_, err := c.scope.Collection("interacciones").Remove("interaccion::"+id, &gocb.RemoveOptions{Context: ctx, Cas: gocb.Cas(cas), Timeout: 10 * time.Second})
	return traducir(err)
}

func (c *Cliente) GuardarCuenta(ctx context.Context, a Cuenta) error {
	_, err := c.scope.Collection("cuentas_acceso").Upsert("cuenta::"+a.Usuario, a, &gocb.UpsertOptions{Context: ctx, Timeout: 10 * time.Second})
	return traducir(err)
}

// Enteros ejecuta una agregación que devuelve un solo número (para cmd/verificar).
func (c *Cliente) Enteros(ctx context.Context, q string) (float64, error) {
	r, err := leer[float64](ctx, c, q, nil)
	if err != nil {
		return 0, err
	}
	if len(r) != 1 {
		return 0, fmt.Errorf("se esperaba un valor, hubo %d", len(r))
	}
	return r[0], nil
}

// Ruta es `bucket`.`scope`.
func (c *Cliente) Ruta() string { return c.ruta() }
