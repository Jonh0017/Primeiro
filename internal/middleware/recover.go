package middleware

import (
	"log/slog"
	"net/http"

	"cortes-live/internal/handlers/respond"
)

// Recover captura panics em qualquer handler downstream e responde 500 em
// vez de derrubar o processo da API — essencial num servidor que atende
// múltiplos usuários simultâneos (um panic não pode afetar outras requisições).
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic recuperado", "erro", rec, "path", r.URL.Path)
					respond.Erro(w, http.StatusInternalServerError, "erro_interno", "algo deu errado, tente novamente")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
