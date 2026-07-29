package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWTService_GerarEValidar(t *testing.T) {
	svc := NewJWTService("segredo-de-teste", time.Hour)
	usuarioID := uuid.New()

	token, err := svc.GerarAccessToken(usuarioID, "usuario@example.com")
	require.NoError(t, err)
	require.NotEmpty(t, token)

	claims, err := svc.ValidarAccessToken(token)
	require.NoError(t, err)
	assert.Equal(t, usuarioID.String(), claims.UsuarioID)
	assert.Equal(t, "usuario@example.com", claims.Email)
}

func TestJWTService_TokenExpirado(t *testing.T) {
	svc := NewJWTService("segredo-de-teste", -time.Hour) // já nasce expirado
	token, err := svc.GerarAccessToken(uuid.New(), "usuario@example.com")
	require.NoError(t, err)

	_, err = svc.ValidarAccessToken(token)
	assert.ErrorIs(t, err, ErrTokenInvalido)
}

func TestJWTService_SegredoErrado(t *testing.T) {
	svc1 := NewJWTService("segredo-1", time.Hour)
	svc2 := NewJWTService("segredo-2", time.Hour)

	token, err := svc1.GerarAccessToken(uuid.New(), "usuario@example.com")
	require.NoError(t, err)

	_, err = svc2.ValidarAccessToken(token)
	assert.ErrorIs(t, err, ErrTokenInvalido)
}

func TestJWTService_TokenMalformado(t *testing.T) {
	svc := NewJWTService("segredo-de-teste", time.Hour)
	_, err := svc.ValidarAccessToken("isto-nao-e-um-jwt")
	assert.ErrorIs(t, err, ErrTokenInvalido)
}
