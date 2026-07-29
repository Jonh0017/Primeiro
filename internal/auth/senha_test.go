package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashSenha_VerificarSenha(t *testing.T) {
	hash, err := HashSenha("senha-super-secreta")
	require.NoError(t, err)
	assert.NotEqual(t, "senha-super-secreta", hash)

	assert.True(t, VerificarSenha(hash, "senha-super-secreta"))
	assert.False(t, VerificarSenha(hash, "senha-errada"))
}

func TestHashSenha_HashesDiferentesParaMesmaSenha(t *testing.T) {
	// bcrypt usa salt aleatório — dois hashes da mesma senha devem diferir.
	hash1, err := HashSenha("mesma-senha")
	require.NoError(t, err)
	hash2, err := HashSenha("mesma-senha")
	require.NoError(t, err)

	assert.NotEqual(t, hash1, hash2)
	assert.True(t, VerificarSenha(hash1, "mesma-senha"))
	assert.True(t, VerificarSenha(hash2, "mesma-senha"))
}
