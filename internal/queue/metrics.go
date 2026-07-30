package queue

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Métricas do pipeline de processamento (worker) — expostas em
// GET /metrics no processo do worker (cmd/worker), separado do /metrics
// da API (que só cobre HTTP, ver internal/middleware/metrics.go).
var (
	cortesProcessadosTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "cortes_processados_total",
		Help: "Total de cortes processados pelo worker, por status final.",
	}, []string{"status"})

	corteProcessamentoDuracaoSegundos = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "corte_processamento_duracao_segundos",
		Help:    "Duração total do pipeline de um corte (download+encode+upload), em segundos.",
		Buckets: []float64{5, 15, 30, 60, 120, 300, 600, 1200},
	})

	corteEtapaDuracaoSegundos = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "corte_etapa_duracao_segundos",
		Help:    "Duração de cada etapa do pipeline (download, encode, legenda, upload...), em segundos.",
		Buckets: []float64{1, 5, 15, 30, 60, 120, 300},
	}, []string{"etapa"})
)
