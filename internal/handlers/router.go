package handlers

import (
	"log/slog"
	"net/http"

	custommw "cortes-live/internal/middleware"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewRouter monta a árvore de rotas da API (Fase 1: sem autenticação real —
// ver internal/middleware/usuario.go — auth JWT/OAuth chega na Fase 2).
func NewRouter(
	cortesHandler *CortesHandler,
	videosHandler *VideosHandler,
	healthHandler *HealthHandler,
	usuarioPadraoID uuid.UUID,
	allowedOrigins []string,
	logger *slog.Logger,
) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(custommw.Recover(logger))
	r.Use(custommw.Logging(logger))
	r.Use(custommw.CORS(allowedOrigins))
	r.Use(custommw.Metrics)

	r.Get("/health", healthHandler.Check)
	r.Handle("/metrics", promhttp.Handler())

	r.Route("/videos", func(r chi.Router) {
		r.Post("/info", videosHandler.Info)
	})

	r.Route("/cortes", func(r chi.Router) {
		// Shim temporário de usuário — ver comentário em
		// internal/middleware/usuario.go. Substituir por middleware de JWT
		// na Fase 2, sem alterar a assinatura dos handlers (eles já lêem o
		// usuário do contexto via UsuarioIDFromContext).
		r.Use(custommw.UsuarioAtual(usuarioPadraoID))

		r.Post("/", cortesHandler.Criar)
		r.Get("/", cortesHandler.Listar)
		r.Get("/{id}", cortesHandler.Detalhe)
		r.Get("/{id}/download", cortesHandler.Download)
		r.Delete("/{id}", cortesHandler.Deletar)
	})

	return r
}
