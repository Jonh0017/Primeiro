package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type contextKey string

const usuarioIDContextKey contextKey = "usuario_id"

// UsuarioAtual é um SHIM TEMPORÁRIO da Fase 1.
//
// A autenticação real (JWT + OAuth) chega na Fase 2. Até lá, para não
// bloquear o desenvolvimento e o teste do pipeline de corte, todo request
// é associado a um usuário fixo (config.UsuarioPadraoID), a menos que o
// chamador envie o header "X-User-Id" (útil em testes manuais/integração
// para simular usuários distintos e validar o isolamento de dados por
// usuário nas queries).
//
// Este middleware deve ser DELETADO quando o middleware de JWT (Fase 2)
// for implementado — ele intencionalmente não faz nenhuma validação de
// identidade, só propaga um ID.
func UsuarioAtual(usuarioPadraoID uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			usuarioID := usuarioPadraoID
			if header := r.Header.Get("X-User-Id"); header != "" {
				if parsed, err := uuid.Parse(header); err == nil {
					usuarioID = parsed
				}
			}
			ctx := context.WithValue(r.Context(), usuarioIDContextKey, usuarioID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UsuarioIDFromContext extrai o usuário associado à requisição atual.
func UsuarioIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(usuarioIDContextKey).(uuid.UUID)
	return v, ok
}
