package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"cortes-live/internal/handlers/respond"

	"github.com/redis/go-redis/v9"
)

// RateLimitCortesPorHora limita quantos cortes um usuário pode criar por
// hora. Implementado como contador no Redis (janela fixa por hora,
// identificada no nome da chave) em vez de em memória do processo: a API
// pode rodar em múltiplas réplicas atrás de um load balancer, e um limite
// em memória local seria furado trivialmente (cada réplica contaria do
// zero). Precisa rodar depois de JWTAuth (usa o usuário do contexto).
func RateLimitCortesPorHora(redisClient *redis.Client, limite int, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			usuarioID, ok := UsuarioIDFromContext(r.Context())
			if !ok {
				// Não deveria acontecer com JWTAuth antes na cadeia; falha
				// de forma segura recusando em vez de deixar passar sem limite.
				respond.Erro(w, http.StatusUnauthorized, "nao_autenticado", "token de acesso ausente")
				return
			}

			ctx := r.Context()
			chave := fmt.Sprintf("ratelimit:cortes:%s:%s", usuarioID, time.Now().UTC().Format("2006010215"))

			contagem, err := redisClient.Incr(ctx, chave).Result()
			if err != nil {
				// Fail-open: uma falha do Redis não pode derrubar a
				// criação de cortes — rate limiting é proteção, não o
				// caminho crítico do produto.
				logger.Warn("rate limit: falha ao consultar redis, permitindo requisição", "erro", err)
				next.ServeHTTP(w, r)
				return
			}
			if contagem == 1 {
				redisClient.Expire(ctx, chave, time.Hour)
			}

			if int(contagem) > limite {
				w.Header().Set("Retry-After", strconv.Itoa(60*60))
				respond.Erro(w, http.StatusTooManyRequests, "limite_de_cortes_excedido",
					fmt.Sprintf("limite de %d cortes por hora atingido, tente novamente mais tarde", limite))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
