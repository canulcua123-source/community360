// Package etl implementa la Fase 2 de Community 360: limpieza, transformación y carga.
package etl

// Ubicacion solo se incluye en el documento si consentimiento_datos = true.
type Ubicacion struct {
	Pais        *string  `json:"pais,omitempty"`
	Estado      *string  `json:"estado,omitempty"`
	Ciudad      *string  `json:"ciudad,omitempty"`
	Latitud     *float64 `json:"latitud,omitempty"`
	Longitud    *float64 `json:"longitud,omitempty"`
	ZonaHoraria *string  `json:"zona_horaria,omitempty"`
}

// Usuario es el documento de la colección comunidad.usuarios (clave usuario::<id_usuario>).
type Usuario struct {
	Tipo                string     `json:"tipo"`
	IDUsuario           string     `json:"id_usuario"`
	Alias               string     `json:"alias"`
	FechaIngreso        *string    `json:"fecha_ingreso"`
	Ubicacion           *Ubicacion `json:"ubicacion,omitempty"`
	RangoEdad           *string    `json:"rango_edad"`
	EspecieFursona      *string    `json:"especie_fursona"`
	InteresPrincipal    *string    `json:"interes_principal"`
	PlataformaPrincipal *string    `json:"plataforma_principal"`
	EsArtista           bool       `json:"es_artista"`
	Mensajes30d         int        `json:"mensajes_30d"`
	Reacciones30d       int        `json:"reacciones_30d"`
	EventosAsistidos    int        `json:"eventos_asistidos"`
	ComisionesCompradas int        `json:"comisiones_compradas"`
	SentimientoPromedio *float64   `json:"sentimiento_promedio"`
	UltimaActividad     *string    `json:"ultima_actividad"`
	Estatus             string     `json:"estatus"`
	ConsentimientoDatos bool       `json:"consentimiento_datos"`
	Lote                string     `json:"lote_etl"`

	fila          int
	transformado  bool
	firmaOriginal string
}

// Clave del documento en Capella.
func (u Usuario) Clave() string { return "usuario::" + u.IDUsuario }

// Interaccion es el documento de la colección comunidad.interacciones (clave interaccion::<id>).
type Interaccion struct {
	Tipo          string            `json:"tipo"`
	IDInteraccion string            `json:"id_interaccion"`
	IDUsuario     string            `json:"id_usuario"`
	FechaHora     string            `json:"fecha_hora"`
	Plataforma    *string           `json:"plataforma"`
	TipoInter     string            `json:"tipo_interaccion"`
	Tema          *string           `json:"tema"`
	Contenido     *string           `json:"contenido"`
	Sentimiento   *float64          `json:"sentimiento"`
	Etiquetas     []string          `json:"etiquetas"`
	Idioma        *string           `json:"idioma,omitempty"`
	Dispositivo   *string           `json:"dispositivo,omitempty"`
	LongitudTexto *int              `json:"longitud_texto,omitempty"`
	Reacciones    *int              `json:"reacciones_recibidas,omitempty"`
	Ubicacion     *Ubicacion        `json:"ubicacion,omitempty"` // solo con consentimiento
	Extra         map[string]string `json:"extra,omitempty"`
	Lote          string            `json:"lote_etl"`

	fila         int
	transformado bool
}

// Clave del documento en Capella.
func (i Interaccion) Clave() string { return "interaccion::" + i.IDInteraccion }

// Rechazo es un registro en cuarentena: nunca se descarta en silencio.
type Rechazo struct {
	Tipo       string            `json:"tipo"`
	Origen     string            `json:"origen"`
	FilaOrigen int               `json:"fila_origen"`
	Motivo     string            `json:"motivo"`
	Registro   map[string]string `json:"registro"`
	Lote       string            `json:"lote_etl"`
}

// Bitacora resume una entidad procesada.
type Bitacora struct {
	Recibidos            int            `json:"recibidos"`
	Aceptados            int            `json:"aceptados"`
	Transformados        int            `json:"transformados"`
	Rechazados           int            `json:"rechazados"`
	DuplicadosEliminados int            `json:"duplicados_exactos_eliminados"`
	Transformaciones     map[string]int `json:"transformaciones"`
	MotivosRechazo       map[string]int `json:"motivos_rechazo"`
	Notas                []string       `json:"notas,omitempty"`
}

func nuevaBitacora() *Bitacora {
	return &Bitacora{Transformaciones: map[string]int{}, MotivosRechazo: map[string]int{}}
}

// PerfilCalidad describe un conjunto de registros (antes o después del proceso).
type PerfilCalidad struct {
	Registros        int            `json:"registros"`
	VaciosPorColumna map[string]int `json:"vacios_por_columna"`
	Distintos        map[string]int `json:"valores_distintos"`
}
