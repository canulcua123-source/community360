package metricas

import (
	"testing"

	"github.com/canuljesus/community360/internal/etl"
)

func TestVacioNoInventaValores(t *testing.T) {
	i := CalcularIndicadores(nil, nil)
	if i.Sentimiento != nil || i.Total != 0 || len(i.Heatmap) != 168 || i.Serie == nil || i.Primera != nil || i.PorTema == nil {
		t.Errorf("%+v", i)
	}
	if r := CalcularResumen(nil); r.SentimientoPromedio != nil || r.TasaRiesgo != 0 {
		t.Errorf("%+v", r)
	}
	_ = AltasMensuales(nil)
	_ = CalcularGeo(nil)
}

func TestReglaDeEstatus(t *testing.T) {
	for d, e := range map[int]string{0: "activo", 14: "activo", 15: "en_riesgo", 60: "en_riesgo", 61: "inactivo"} {
		if EstatusEsperado(d) != e {
			t.Errorf("%d", d)
		}
	}
}

func TestZonaYEtiquetas(t *testing.T) {
	// lunes 2026-11-09 03:00Z es domingo 8 a las 21 h en UTC−6
	i := CalcularIndicadores([]etl.Interaccion{{IDInteraccion: "a", IDUsuario: "X", FechaHora: "2026-11-09T03:00:00Z", Etiquetas: []string{"e", "e"}}}, nil)
	if i.Heatmap[6*24+21].Total != 1 || i.Serie[0].Fecha != "2026-11-08" || i.Etiquetas[0].Total != 1 || i.FueraDelPadron != 1 || i.Cobertura != 0 {
		t.Errorf("%+v", i)
	}
}
