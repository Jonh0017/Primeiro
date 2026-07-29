package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrTokenInvalido = errors.New("token de acesso inválido ou expirado")
)

// Claims carrega o usuário e email no access token. HS256 (segredo
// simétrico) em vez de RS256: com um único serviço emitindo e validando
// tokens (sem terceiros verificando a assinatura), a chave pública do
// RS256 não traz benefício — só complexidade extra de rotação de chaves.
// Se no futuro outro serviço precisar validar tokens sem conhecer o
// segredo, essa é a reavaliação natural para RS256.
type Claims struct {
	UsuarioID string `json:"usuario_id"`
	Email     string `json:"email"`
	jwt.RegisteredClaims
}

type JWTService struct {
	segredo   []byte
	accessTTL time.Duration
}

func NewJWTService(segredo string, accessTTL time.Duration) *JWTService {
	return &JWTService{segredo: []byte(segredo), accessTTL: accessTTL}
}

func (s *JWTService) GerarAccessToken(usuarioID uuid.UUID, email string) (string, error) {
	agora := time.Now()
	claims := Claims{
		UsuarioID: usuarioID.String(),
		Email:     email,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(agora),
			ExpiresAt: jwt.NewNumericDate(agora.Add(s.accessTTL)),
			Subject:   usuarioID.String(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	assinado, err := token.SignedString(s.segredo)
	if err != nil {
		return "", fmt.Errorf("auth: falha ao assinar access token: %w", err)
	}
	return assinado, nil
}

func (s *JWTService) ValidarAccessToken(tokenString string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("método de assinatura inesperado: %v", t.Header["alg"])
		}
		return s.segredo, nil
	})
	if err != nil || !token.Valid {
		return nil, ErrTokenInvalido
	}
	return claims, nil
}
