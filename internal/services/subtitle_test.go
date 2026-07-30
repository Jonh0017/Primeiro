package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEscaparCaminhoParaFiltroSubtitles(t *testing.T) {
	casos := []struct {
		nome     string
		entrada  string
		esperado string
	}{
		{
			nome:     "caminho windows com letra de unidade",
			entrada:  `C:\clipes\legenda.srt`,
			esperado: `C\:/clipes/legenda.srt`,
		},
		{
			nome:     "caminho unix simples",
			entrada:  `/tmp/cortes-live-123/legenda.srt`,
			esperado: `/tmp/cortes-live-123/legenda.srt`,
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			assert.Equal(t, c.esperado, EscaparCaminhoParaFiltroSubtitles(c.entrada))
		})
	}
}
