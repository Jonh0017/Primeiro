package services

import (
	"strings"
	"testing"

	"cortes-live/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFiltroDeVideo(t *testing.T) {
	horizontal, err := filtroDeVideo(models.FormatoHorizontal)
	require.NoError(t, err)
	assert.Contains(t, horizontal, "1920:1080")

	vertical, err := filtroDeVideo(models.FormatoVertical)
	require.NoError(t, err)
	assert.Contains(t, vertical, "1080:1920")
	assert.Contains(t, vertical, "crop=")

	quadrado, err := filtroDeVideo(models.FormatoQuadrado)
	require.NoError(t, err)
	assert.Contains(t, quadrado, "1080:1080")

	_, err = filtroDeVideo(models.FormatoSaida("invalido"))
	assert.Error(t, err)
}

// TestLerProgressoFFmpeg valida o parser do stream "-progress pipe:1" do
// ffmpeg sem precisar invocar o binário real (o os/exec é isolado em
// FFmpegService.Cortar; esta função é testada isoladamente por receber um
// io.Reader genérico).
func TestLerProgressoFFmpeg(t *testing.T) {
	// Simula a saída do ffmpeg para um clipe de 10s (10_000_000 us),
	// reportando progresso em 25%, 50%, 100%.
	saidaSimulada := strings.Join([]string{
		"frame=1",
		"out_time_us=2500000",
		"progress=continue",
		"frame=2",
		"out_time_us=5000000",
		"progress=continue",
		"frame=3",
		"out_time_us=10000000",
		"progress=end",
		"",
	}, "\n")

	var percentuaisRecebidos []int
	lerProgressoFFmpeg(strings.NewReader(saidaSimulada), 10, func(p int) {
		percentuaisRecebidos = append(percentuaisRecebidos, p)
	})

	require.NotEmpty(t, percentuaisRecebidos)
	assert.Equal(t, 25, percentuaisRecebidos[0])
	assert.Equal(t, 50, percentuaisRecebidos[1])
	assert.Equal(t, 100, percentuaisRecebidos[len(percentuaisRecebidos)-1])
}

func TestLerProgressoFFmpeg_IgnoraCallbackNulo(t *testing.T) {
	// Não deve entrar em pânico quando onProgresso é nil (ex.: chamador
	// que não quer acompanhar progresso).
	assert.NotPanics(t, func() {
		lerProgressoFFmpeg(strings.NewReader("out_time_us=1000000\n"), 10, nil)
	})
}

func TestPosicaoOverlay(t *testing.T) {
	casos := map[string]string{
		"top-left":      "10:10",
		"top-right":     "main_w-overlay_w-10:10",
		"bottom-left":   "10:main_h-overlay_h-10",
		"bottom-right":  "main_w-overlay_w-10:main_h-overlay_h-10",
		"":              "main_w-overlay_w-10:main_h-overlay_h-10", // default
		"desconhecida!": "main_w-overlay_w-10:main_h-overlay_h-10", // default
	}
	for posicao, esperado := range casos {
		assert.Equal(t, esperado, posicaoOverlay(posicao), "posicao=%q", posicao)
	}
}
