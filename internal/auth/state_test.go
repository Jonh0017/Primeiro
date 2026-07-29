package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssinarEVerificarState(t *testing.T) {
	segredo := []byte("segredo-de-teste")

	state, err := AssinarState(segredo, "google")
	require.NoError(t, err)

	provider, err := VerificarState(segredo, state)
	require.NoError(t, err)
	assert.Equal(t, "google", provider)
}

func TestVerificarState_SegredoErrado(t *testing.T) {
	state, err := AssinarState([]byte("segredo-1"), "twitch")
	require.NoError(t, err)

	_, err = VerificarState([]byte("segredo-2"), state)
	assert.ErrorIs(t, err, ErrStateInvalido)
}

func TestVerificarState_Adulterado(t *testing.T) {
	segredo := []byte("segredo-de-teste")
	state, err := AssinarState(segredo, "google")
	require.NoError(t, err)

	// Troca o provider embutido sem re-assinar — deve ser rejeitado.
	adulterado := "twitch" + state[len("google"):]

	_, err = VerificarState(segredo, adulterado)
	assert.ErrorIs(t, err, ErrStateInvalido)
}

func TestVerificarState_FormatoInvalido(t *testing.T) {
	_, err := VerificarState([]byte("segredo"), "isto-nao-e-um-state-valido")
	assert.ErrorIs(t, err, ErrStateInvalido)
}
