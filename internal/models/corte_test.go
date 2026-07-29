package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPlataformaSuportada(t *testing.T) {
	assert.True(t, PlataformaSuportada(PlataformaYouTube))
	assert.True(t, PlataformaSuportada(PlataformaTwitch))
	assert.False(t, PlataformaSuportada(Plataforma("vimeo")))
	assert.False(t, PlataformaSuportada(Plataforma("")))
}

func TestFormatoValido(t *testing.T) {
	assert.True(t, FormatoValido(FormatoHorizontal))
	assert.True(t, FormatoValido(FormatoVertical))
	assert.True(t, FormatoValido(FormatoQuadrado))
	assert.False(t, FormatoValido(FormatoSaida("panoramico")))
}
