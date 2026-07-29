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
//
// permitirQueryParam habilita um fallback: aceitar o token via
// "?access_token=" além do header Authorization. Existe só para as duas
// rotas onde a requisição não é feita via fetch/XHR (que poderiam mandar
// o header normalmente), e sim por navegação direta do navegador:
//   - GET /cortes/{id}/stream: a API EventSource não permite headers customizados;
//   - GET /cortes/{id}/download: o frontend usa um <a href> normal (302
//     para o storage) em vez de fetch, para não precisar lidar com CORS
//     ao seguir o redirect manualmente.
//
// Deixado como opt-in por rota (em vez de aceitar em toda /cortes/*) para
// não normalizar token em URL onde não é necessário — token em query
// string pode acabar em logs de proxy/access log.
func JWTAuth(jwtSvc *auth.JWTService, permitirQueryParam bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenString, ok := extrairToken(r, permitirQueryParam)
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

func extrairToken(r *http.Request, permitirQueryParam bool) (string, bool) {
	if cabecalho := r.Header.Get("Authorization"); cabecalho != "" {
		token, ok := strings.CutPrefix(cabecalho, "Bearer ")
		return token, ok
	}
	if permitirQueryParam {
		if token := r.URL.Query().Get("access_token"); token != "" {
			return token, true
		}
	}
	return "", false
}
