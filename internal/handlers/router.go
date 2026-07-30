package handlers

import (
	"log/slog"
	"net/http"

	"cortes-live/internal/auth"
	custommw "cortes-live/internal/middleware"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

// NewRouter monta a árvore de rotas da API.
func NewRouter(
	cortesHandler *CortesHandler,
	videosHandler *VideosHandler,
	healthHandler *HealthHandler,
	authHandler *AuthHandler,
	billingHandler *BillingHandler,
	jwtSvc *auth.JWTService,
	redisClient *redis.Client,
	rateLimitCortesPorHora int,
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

	r.Route("/auth", func(r chi.Router) {
		r.Post("/registrar", authHandler.Registrar)
		r.Post("/login", authHandler.Login)
		r.Post("/refresh", authHandler.Refresh)
		r.Post("/logout", authHandler.Logout)
		r.Get("/oauth/google", authHandler.OAuthGoogleIniciar)
		r.Get("/oauth/twitch", authHandler.OAuthTwitchIniciar)
		r.Get("/callback", authHandler.OAuthCallback)
	})

	r.Route("/videos", func(r chi.Router) {
		r.Post("/info", videosHandler.Info)
	})

	r.Route("/cortes", func(r chi.Router) {
		// Todo /cortes exige JWT válido — substitui o shim temporário da
		// Fase 1 (removido junto com internal/middleware/usuario.go).
		//
		// Aplicado por rota (não via r.Use no grupo inteiro) porque
		// /{id}/stream precisa da variante que também aceita o token via
		// query param (EventSource não manda headers customizados) — as
		// demais rotas continuam exigindo só o header Authorization.
		autenticado := custommw.JWTAuth(jwtSvc, false)
		autenticadoParaLinkDireto := custommw.JWTAuth(jwtSvc, true)
		limitado := custommw.RateLimitCortesPorHora(redisClient, rateLimitCortesPorHora, logger)

		r.With(autenticado, limitado).Post("/", cortesHandler.Criar)
		r.With(autenticado).Get("/", cortesHandler.Listar)
		r.With(autenticado).Get("/{id}", cortesHandler.Detalhe)
		r.With(autenticadoParaLinkDireto).Get("/{id}/stream", cortesHandler.Stream)
		r.With(autenticadoParaLinkDireto).Get("/{id}/download", cortesHandler.Download)
		r.With(autenticado).Delete("/{id}", cortesHandler.Deletar)
	})

	r.Route("/billing", func(r chi.Router) {
		r.Use(custommw.JWTAuth(jwtSvc, false))
		r.Get("/plano", billingHandler.Consultar)
		r.Post("/upgrade", billingHandler.Upgrade)
	})

	return r
}
