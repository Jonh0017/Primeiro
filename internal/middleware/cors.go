package middleware

import (
	"net/http"

	"github.com/go-chi/cors"
)

// CORS libera o frontend (React/Vite, normalmente em outra origem durante
// o desenvolvimento) a chamar a API. As origens permitidas vêm de
// allowedOrigins para não ficar hardcoded — em produção deve ser restrito
// ao(s) domínio(s) real(is) do frontend, nunca "*".
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	return cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-User-Id"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	})
}
