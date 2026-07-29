package middleware

import (
	"context"
	"net/http"
	"strings"

	"cortes-live/internal/auth"
	"cortes-live/internal/handlers/respond"

	"github.com/google/uuid"
)

type contextKey string

const usuarioIDContextKey contextKey = "usuario_id"

// JWTAuth substitui o shim temporário da Fase 1 (internal/middleware/usuario.go,
// removido nesta fase). Exige um Bearer token válido emitido por
// internal/auth.JWTService em toda rota protegida.
func JWTAuth(jwtSvc *auth.JWTService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cabecalho := r.Header.Get("Authorization")
			tokenString, ok := strings.CutPrefix(cabecalho, "Bearer ")
			if !ok || tokenString == "" {
				respond.Erro(w, http.StatusUnauthorized, "nao_autenticado", "token de acesso ausente")
				return
			}

			claims, err := jwtSvc.ValidarAccessToken(tokenString)
			if err != nil {
				respond.Erro(w, http.StatusUnauthorized, "token_invalido", "token de acesso inválido ou expirado")
				return
			}

			usuarioID, err := uuid.Parse(claims.UsuarioID)
			if err != nil {
				respond.Erro(w, http.StatusUnauthorized, "token_invalido", "token de acesso inválido")
				return
			}

			ctx := context.WithValue(r.Context(), usuarioIDContextKey, usuarioID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UsuarioIDFromContext extrai o usuário autenticado da requisição atual.
func UsuarioIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(usuarioIDContextKey).(uuid.UUID)
	return v, ok
}
