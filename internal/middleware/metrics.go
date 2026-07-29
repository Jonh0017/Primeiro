package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total de requisições HTTP recebidas, por método/rota/status.",
	}, []string{"metodo", "rota", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Latência das requisições HTTP em segundos.",
		Buckets: prometheus.DefBuckets,
	}, []string{"metodo", "rota"})
)

// Metrics instrumenta cada requisição para o endpoint GET /metrics
// (Prometheus). A rota usada como label é o *padrão* da rota (ex.:
// "/cortes/{id}"), não o path literal — isso evita explosão de séries
// temporais com um UUID diferente por corte.
func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		rota := chi.RouteContext(r.Context()).RoutePattern()
		if rota == "" {
			rota = r.URL.Path
		}

		httpRequestsTotal.WithLabelValues(r.Method, rota, strconv.Itoa(ww.Status())).Inc()
		httpRequestDuration.WithLabelValues(r.Method, rota).Observe(time.Since(inicio).Seconds())
	})
}
