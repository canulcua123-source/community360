package etl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/canuljesus/community360/internal/reglas"
)

// ColumnasUsuario es el orden de columnas del CSV original y del CSV depurado.
var ColumnasUsuario = []string{
	"id_usuario", "alias", "fecha_ingreso", "pais", "estado", "ciudad", "latitud", "longitud", "zona_horaria",
	"rango_edad", "especie_fursona", "interes_principal", "plataforma_principal", "es_artista", "mensajes_30d",
	"reacciones_30d", "eventos_asistidos", "comisiones_compradas", "sentimiento_promedio", "ultima_actividad",
	"estatus", "consentimiento_datos",
}

// ResultadoUsuarios agrupa la salida del procesamiento del padrón.
type ResultadoUsuarios struct {
	Aceptados         []Usuario
	Rechazados        []Rechazo
	Bitacora          *Bitacora
	GeoEliminados     int // valores geográficos no vacíos eliminados
	SinConsentimiento int
}

// ProcesarUsuarios aplica las 8 reglas de la Fase 2 al padrón.
// fechaCorte (AAAA-MM-DD) se usa para detectar fechas futuras.
func ProcesarUsuarios(filas []map[string]string, fechaCorte, lote string) ResultadoUsuarios {
	b := nuevaBitacora()
	b.Recibidos = len(filas)
	res := ResultadoUsuarios{Bitacora: b}
	rechazar := func(fila int, crudo map[string]string, motivo string) {
		// privacidad: la cuarentena tampoco conserva ubicación de quien no consintió
		res.Rechazados = append(res.Rechazados, Rechazo{Tipo: "cuarentena", Origen: "usuarios", FilaOrigen: fila, Motivo: motivo, Registro: EnmascararGeoUsuario(crudo), Lote: lote})
		b.MotivosRechazo[motivo]++
	}

	var validos []Usuario
	for i, c := range filas {
		fila := i + 2 // encabezado + base 1
		cambio := false
		marca := func(k string) { b.Transformaciones[k]++; cambio = true }
		u := Usuario{Tipo: "usuario", Lote: lote, fila: fila, firmaOriginal: firma(c)}
		if c[CampoMalFormado] != "" {
			rechazar(fila, c, "fila mal formada: "+c[CampoMalFormado])
			continue
		}

		// 4. Validación de tipos y obligatorios ------------------------------------------
		id := strings.ToUpper(strings.TrimSpace(c["id_usuario"]))
		if id != c["id_usuario"] {
			marca("id_normalizado")
		}
		if id == "" || !strings.HasPrefix(id, "U") || len(id) < 2 {
			rechazar(fila, c, "id_usuario ausente o con formato inválido")
			continue
		}
		u.IDUsuario = id
		alias := reglas.Texto(c["alias"])
		if alias == nil {
			rechazar(fila, c, "alias vacío")
			continue
		}
		u.Alias = *alias

		est, err := reglas.Estatus(c["estatus"])
		if err != nil {
			rechazar(fila, c, "estatus ausente o desconocido")
			continue
		}
		if est != c["estatus"] {
			marca("estatus_estandarizado")
		}
		u.Estatus = est

		cons, err := reglas.Booleano(c["consentimiento_datos"])
		if err != nil || cons == nil {
			// Sin evidencia de consentimiento no se puede tratar la ubicación: se envía a revisión.
			rechazar(fila, c, "consentimiento_datos ausente o inválido")
			continue
		}
		u.ConsentimientoDatos = *cons

		// 3. Estandarización de fechas ------------------------------------------------------
		var errFecha bool
		for _, campo := range []string{"fecha_ingreso", "ultima_actividad"} {
			f, err := reglas.FechaISO(c[campo])
			if err != nil {
				errFecha = true
				break
			}
			if f != nil && *f != c[campo] {
				marca("fecha_a_ISO")
			}
			if campo == "fecha_ingreso" {
				u.FechaIngreso = f
			} else {
				u.UltimaActividad = f
			}
		}
		if errFecha {
			rechazar(fila, c, "fecha con formato inválido")
			continue
		}
		if u.FechaIngreso == nil {
			rechazar(fila, c, "fecha_ingreso vacía")
			continue
		}
		if *u.FechaIngreso > fechaCorte || (u.UltimaActividad != nil && *u.UltimaActividad > fechaCorte) {
			rechazar(fila, c, "fecha posterior a la fecha de corte")
			continue
		}
		if u.UltimaActividad != nil && *u.UltimaActividad < *u.FechaIngreso {
			rechazar(fila, c, "ultima_actividad anterior a fecha_ingreso")
			continue
		}

		// 2. Normalización de vacíos en texto categórico -----------------------------------
		u.RangoEdad = texto(c, "rango_edad", marca)
		u.EspecieFursona = texto(c, "especie_fursona", marca)
		u.InteresPrincipal = texto(c, "interes_principal", marca) // texto, no lista: no se divide por "/"
		u.PlataformaPrincipal = reglas.Plataforma(c["plataforma_principal"])
		if u.PlataformaPrincipal != nil && *u.PlataformaPrincipal != strings.TrimSpace(c["plataforma_principal"]) {
			marca("plataforma_estandarizada")
		}

		// 4. Tipos numéricos -----------------------------------------------------------------
		var errNum string
		for _, par := range []struct {
			campo string
			dest  *int
		}{{"mensajes_30d", &u.Mensajes30d}, {"reacciones_30d", &u.Reacciones30d}, {"eventos_asistidos", &u.EventosAsistidos}, {"comisiones_compradas", &u.ComisionesCompradas}} {
			n, err := reglas.Entero(c[par.campo])
			switch {
			case err != nil:
				errNum = par.campo + " no es entero"
			case n == nil:
				marca(par.campo + "_vacio_a_0")
			case *n < 0:
				errNum = par.campo + " negativo"
			default:
				*par.dest = *n
			}
		}
		if errNum != "" {
			rechazar(fila, c, errNum)
			continue
		}
		s, err := reglas.Real(c["sentimiento_promedio"])
		if err != nil || (s != nil && (*s < -1 || *s > 1)) {
			rechazar(fila, c, "sentimiento_promedio fuera de [-1, 1] o no numérico")
			continue
		}
		u.SentimientoPromedio = s
		art, err := reglas.Booleano(c["es_artista"])
		if err != nil || art == nil {
			rechazar(fila, c, "es_artista inválido")
			continue
		}
		u.EsArtista = *art
		marca("es_artista_a_booleano")

		// Ubicación: coordenadas ausentes NO se sustituyen por cero.
		lat, e1 := reglas.Real(c["latitud"])
		lon, e2 := reglas.Real(c["longitud"])
		if e1 != nil || e2 != nil || (lat != nil && (*lat < -90 || *lat > 90)) || (lon != nil && (*lon < -180 || *lon > 180)) {
			rechazar(fila, c, "coordenadas no numéricas o fuera de rango")
			continue
		}
		if lat != nil && lon != nil && *lat == 0 && *lon == 0 {
			rechazar(fila, c, "coordenadas (0,0): marcador de ausencia, no una ubicación real")
			continue
		}
		if (lat == nil) != (lon == nil) {
			rechazar(fila, c, "coordenada incompleta (solo latitud o solo longitud)")
			continue
		}

		// 6. Privacidad geográfica -----------------------------------------------------------
		if u.ConsentimientoDatos {
			ub := Ubicacion{Pais: reglas.Texto(c["pais"]), Estado: reglas.Texto(c["estado"]), Ciudad: reglas.Texto(c["ciudad"]),
				Latitud: lat, Longitud: lon, ZonaHoraria: reglas.Texto(c["zona_horaria"])}
			if ub != (Ubicacion{}) {
				u.Ubicacion = &ub
			}
		} else {
			res.SinConsentimiento++
			for _, g := range reglas.CamposGeoUsuario {
				if !reglas.EsVacio(c[g]) {
					res.GeoEliminados++
				}
			}
			marca("geo_eliminada_sin_consentimiento")
		}

		u.transformado = cambio
		validos = append(validos, u)
	}

	// 1. Duplicados ----------------------------------------------------------------------------
	// - Duplicado exacto (misma fila completa): se conserva el primero y se registra en la bitácora.
	// - Mismo id_usuario con datos distintos, o mismo alias normalizado con distinto id: NO se fusionan;
	//   todas las copias van a cuarentena para revisión manual.
	porID := map[string][]int{}
	porAlias := map[string][]int{}
	for i, u := range validos {
		porID[u.IDUsuario] = append(porID[u.IDUsuario], i)
		porAlias[reglas.SinAcentos(strings.ToLower(u.Alias))] = append(porAlias[reglas.SinAcentos(strings.ToLower(u.Alias))], i)
	}
	descartar := map[int]string{}
	for _, idx := range porID {
		if len(idx) < 2 {
			continue
		}
		iguales := true
		for _, j := range idx[1:] {
			if validos[j].firmaOriginal != validos[idx[0]].firmaOriginal {
				iguales = false
			}
		}
		if iguales {
			for _, j := range idx[1:] {
				descartar[j] = ""
				b.DuplicadosEliminados++
			}
		} else {
			for _, j := range idx {
				descartar[j] = "id_usuario duplicado con datos contradictorios"
			}
		}
	}
	for _, idx := range porAlias {
		ids := map[string]bool{}
		for _, j := range idx {
			ids[validos[j].IDUsuario] = true
		}
		if len(ids) > 1 {
			for _, j := range idx {
				if _, ya := descartar[j]; !ya {
					descartar[j] = "alias duplicado en distintos id_usuario"
				}
			}
		}
	}
	filasOriginales := map[int]map[string]string{}
	for i := range filas {
		filasOriginales[i+2] = filas[i]
	}
	for i, u := range validos {
		motivo, fuera := descartar[i]
		if !fuera {
			res.Aceptados = append(res.Aceptados, u)
			continue
		}
		if motivo != "" {
			rechazar(u.fila, filasOriginales[u.fila], motivo)
		}
	}
	sort.SliceStable(res.Rechazados, func(i, j int) bool { return res.Rechazados[i].FilaOrigen < res.Rechazados[j].FilaOrigen })

	b.Aceptados = len(res.Aceptados)
	b.Rechazados = len(res.Rechazados)
	for _, u := range res.Aceptados {
		if u.transformado {
			b.Transformados++
		}
	}
	b.Notas = append(b.Notas,
		fmt.Sprintf("%d usuarios sin consentimiento: %d valores geográficos no vacíos eliminados", res.SinConsentimiento, res.GeoEliminados),
		"interes_principal y especie_fursona se tratan como texto único (no se dividen por '/')",
		"las coordenadas ausentes se conservan como ausentes, nunca como 0")
	return res
}

func texto(c map[string]string, campo string, marca func(string)) *string {
	v := reglas.Texto(c[campo])
	if v == nil && c[campo] != "" {
		marca("marcador_de_vacio_a_null")
	}
	return v
}

func firma(c map[string]string) string {
	var sb strings.Builder
	for _, k := range ColumnasUsuario {
		sb.WriteString(strings.TrimSpace(c[k]))
		sb.WriteByte('\x1f')
	}
	return sb.String()
}

// FilaCSV convierte un usuario aceptado a fila del CSV depurado (geo vacía si no hay consentimiento).
func (u Usuario) FilaCSV() []string {
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	f := func(p *float64) string {
		if p == nil {
			return ""
		}
		return fmt.Sprintf("%g", *p)
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	ub := Ubicacion{}
	if u.Ubicacion != nil {
		ub = *u.Ubicacion
	}
	cons := "no"
	if u.ConsentimientoDatos {
		cons = "si"
	}
	return []string{u.IDUsuario, u.Alias, s(u.FechaIngreso), s(ub.Pais), s(ub.Estado), s(ub.Ciudad), f(ub.Latitud), f(ub.Longitud),
		s(ub.ZonaHoraria), s(u.RangoEdad), s(u.EspecieFursona), s(u.InteresPrincipal), s(u.PlataformaPrincipal), b(u.EsArtista),
		fmt.Sprint(u.Mensajes30d), fmt.Sprint(u.Reacciones30d), fmt.Sprint(u.EventosAsistidos), fmt.Sprint(u.ComisionesCompradas),
		f(u.SentimientoPromedio), s(u.UltimaActividad), u.Estatus, cons}
}
