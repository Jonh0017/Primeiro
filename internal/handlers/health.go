package handlers

import (
	"context"
	"net/http"
	"time"

	"cortes-live/internal/handlers/respond"
	"cortes-live/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// HealthHandler verifica conectividade com as dependências externas da
// aplicação (Postgres, Redis, MinIO/S3) — usado por orquestradores
// (Docker healthcheck, Kubernetes liveness/readiness probes) para saber se
// a instância está apta a receber tráfego.
type HealthHandler struct {
	pool        *pgxpool.Pool
	redisClient *redis.Client
	storage     services.Storage
}

func NewHealthHandler(pool *pgxpool.Pool, redisAddr string, storage services.Storage) *HealthHandler {
	return &HealthHandler{
		pool:        pool,
		redisClient: redis.NewClient(&redis.Options{Addr: redisAddr}),
		storage:     storage,
	}
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	checks := map[string]string{}
	tudoOk := true

	registrar := func(nome string, err error) {
		if err != nil {
			checks[nome] = "erro: " + err.Error()
			tudoOk = false
			return
		}
		checks[nome] = "ok"
	}

	registrar("database", h.pool.Ping(ctx))
	registrar("redis", h.redisClient.Ping(ctx).Err())
	registrar("storage", h.storage.Healthy(ctx))

	status := http.StatusOK
	geral := "ok"
	if !tudoOk {
		status = http.StatusServiceUnavailable
		geral = "degradado"
	}

	respond.JSON(w, status, map[string]any{
		"status": geral,
		"checks": checks,
	})
}
