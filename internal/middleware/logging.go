package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// Logging registra cada requisição em formato estruturado (slog), incluindo
// o request ID gerado pelo middleware.RequestID do chi para correlacionar
// logs de uma mesma requisição entre API e (futuramente) worker.
func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			logger.Info("requisição HTTP",
				"metodo", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duracao_ms", time.Since(inicio).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
				"bytes", ww.BytesWritten(),
			)
		})
	}
}
