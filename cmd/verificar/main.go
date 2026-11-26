// Compara cada indicador calculado en Go contra una agregación SQL++ independiente en Capella. Solo lee.
// Con -json imprime los indicadores para contrastarlos con otra herramienta.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/entorno"
	"github.com/canuljesus/community360/internal/metricas"
)

func main() {
	js := flag.Bool("json", false, "imprimir indicadores en JSON")
	flag.Parse()
	if err := correr(*js); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func correr(js bool) error {
	entorno.Cargar(".env")
	cfg, err := capella.ConfigDesdeEntorno()
	if err != nil {
		return err
	}
	cl, err := capella.Conectar(cfg)
	if err != nil {
		return err
	}
	defer cl.Cerrar()
	ctx, fin := context.WithTimeout(context.Background(), 2*time.Minute)
	defer fin()
	us, err := cl.Usuarios(ctx)
	if err != nil {
		return err
	}
	xs, err := cl.Interacciones(ctx)
	if err != nil {
		return err
	}
	lote := metricas.LoteActual(us)
	mo, err := cl.Motivos(ctx, lote)
	if err != nil {
		return err
	}
	r, i, c, g := metricas.CalcularResumen(us), metricas.CalcularIndicadores(xs, us), metricas.CalcularCalidad(us, xs, lote, mo), metricas.CalcularGeo(us)
	if js {
		dim := map[string]any{}
		for _, d := range []string{"plataforma", "interes", "edad"} {
			dim[d], _ = metricas.PorDimension(us, d)
		}
		e := json.NewEncoder(os.Stdout)
		return e.Encode(map[string]any{"resumen": r, "indicadores": i, "calidad": c, "geo": g, "dimension": dim, "altas": metricas.AltasMensuales(us),
			"matriz": metricas.MatrizRiesgo(us), "proximos": metricas.ProximosInactivos(us, 10), "fecha_referencia": metricas.FechaReferencia(us)})
	}
	U, I := cl.Ruta()+".usuarios", cl.Ruta()+".interacciones"
	f := func(p *float64) float64 {
		if p == nil {
			return math.NaN()
		}
		return *p
	}
	calor := func(cond func(metricas.Calor) bool) float64 {
		n := 0
		for _, h := range i.Heatmap {
			if cond(h) {
				n += h.Total
			}
		}
		return float64(n)
	}
	suma := 0
	for _, e := range i.Etiquetas {
		suma += e.Total
	}
	local := "DATE_ADD_STR(i.fecha_hora, -6, 'hour')"
	casos := []struct {
		n, q string
		go_  float64
	}{
		{"usuarios", "SELECT RAW COUNT(*) FROM " + U, float64(r.Total)},
		{"en_riesgo", "SELECT RAW COUNT(*) FROM " + U + " WHERE estatus='en_riesgo'", float64(r.EnRiesgo)},
		{"tasa_riesgo", "SELECT RAW AVG(CASE WHEN estatus='en_riesgo' THEN 1 ELSE 0 END) FROM " + U, r.TasaRiesgo},
		{"mensajes media", "SELECT RAW AVG(mensajes_30d) FROM " + U, r.Mensajes30d.Media},
		{"mensajes mediana", "SELECT RAW MEDIAN(mensajes_30d) FROM " + U, r.Mensajes30d.Mediana},
		{"sentimiento padrón", "SELECT RAW AVG(sentimiento_promedio) FROM " + U, f(r.SentimientoPromedio)},
		{"interacciones", "SELECT RAW COUNT(*) FROM " + I, float64(i.Total)},
		{"participantes", "SELECT RAW COUNT(DISTINCT id_usuario) FROM " + I, float64(i.Participantes)},
		{"sentimiento", "SELECT RAW AVG(sentimiento) FROM " + I, f(i.Sentimiento)},
		{"negativas", "SELECT RAW COUNT(*) FROM " + I + " WHERE sentimiento < 0", float64(i.Polaridad.Negativo)},
		{"positivas", "SELECT RAW COUNT(*) FROM " + I + " WHERE sentimiento > 0", float64(i.Polaridad.Positivo)},
		{"etiquetas (suma)", "SELECT RAW COUNT(*) FROM " + I + " i UNNEST i.etiquetas e", float64(suma)},
		{"calor: lunes local", "SELECT RAW COUNT(*) FROM " + I + " i WHERE DATE_PART_STR(" + local + ",'day_of_week')=1", calor(func(h metricas.Calor) bool { return h.Dia == 0 })},
		{"calor: domingo local", "SELECT RAW COUNT(*) FROM " + I + " i WHERE DATE_PART_STR(" + local + ",'day_of_week')=0", calor(func(h metricas.Calor) bool { return h.Dia == 6 })},
		{"calor: 18 h local", "SELECT RAW COUNT(*) FROM " + I + " i WHERE DATE_PART_STR(" + local + ",'hour')=18", calor(func(h metricas.Calor) bool { return h.Hora == 18 })},
		{"participantes en riesgo", "SELECT RAW COUNT(DISTINCT i.id_usuario) FROM " + I + " i JOIN " + U + " u ON KEYS 'usuario::'||i.id_usuario WHERE u.estatus='en_riesgo'", float64(i.PorEstatus[1].Participantes)},
		{"cuarentena del lote", "SELECT RAW COUNT(*) FROM " + cl.Ruta() + ".cuarentena q WHERE q.origen='interacciones' AND q.lote_etl = (SELECT RAW MAX(lote_etl) FROM " + U + ")[0]", float64(c.Cuarentena)},
		{"ubicados", "SELECT RAW COUNT(*) FROM " + U + " WHERE consentimiento_datos AND ubicacion.latitud IS NOT MISSING", float64(g.Ubicados + g.Suprimidos)},
		{"privacidad: geo sin consentimiento", "SELECT RAW COUNT(*) FROM " + U + " WHERE consentimiento_datos=false AND ubicacion IS NOT MISSING", 0},
	}
	mal := 0
	for _, k := range casos {
		v, err := cl.Enteros(ctx, k.q)
		ok := err == nil && math.Abs(v-k.go_) < 1e-5
		if !ok {
			mal++
		}
		fmt.Printf("%-4s %-36s Go %-12.6g SQL++ %-12.6g %s\n", map[bool]string{true: "OK", false: "MAL"}[ok], k.n, k.go_, v, errTxt(err))
	}
	fmt.Printf("estatus incongruentes con la regla: %d · fechas inválidas: %d · fuera del padrón: %d\n", r.Incongruentes, i.FechasInvalidas, i.FueraDelPadron)
	if mal > 0 {
		return fmt.Errorf("%d indicadores no coinciden", mal)
	}
	fmt.Printf("%d de %d coinciden\n", len(casos), len(casos))
	return nil
}

func errTxt(err error) string {
	if err == nil {
		return ""
	}
	return strings.SplitN(err.Error(), "|", 2)[0]
}
