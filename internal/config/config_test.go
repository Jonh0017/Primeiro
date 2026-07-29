package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_CamposObrigatoriosAusentes(t *testing.T) {
	// Sem DATABASE_URL nem credenciais do MinIO, Load deve falhar rápido em
	// vez de deixar a aplicação subir com uma config inválida.
	t.Setenv("DATABASE_URL", "")
	t.Setenv("MINIO_ACCESS_KEY", "")
	t.Setenv("MINIO_SECRET_KEY", "")

	_, err := Load()
	assert.Error(t, err)
}

func TestLoad_ComVariaveisObrigatorias(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/cortes_live?sslmode=disable")
	t.Setenv("MINIO_ACCESS_KEY", "minioadmin")
	t.Setenv("MINIO_SECRET_KEY", "minioadmin")
	t.Setenv("MAX_CORTE_DURACAO", "600")

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "8080", cfg.Port)
	assert.Equal(t, 600, cfg.MaxCorteDuracaoSegundos)
	assert.Equal(t, "ffmpeg", cfg.FFmpegPath)
	assert.Equal(t, "yt-dlp", cfg.YtDlpPath)
	assert.NotEmpty(t, cfg.CORSAllowedOrigins)
}

func TestLoad_ValorInvalidoParaInteiro(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/cortes_live?sslmode=disable")
	t.Setenv("MINIO_ACCESS_KEY", "minioadmin")
	t.Setenv("MINIO_SECRET_KEY", "minioadmin")
	t.Setenv("WORKER_CONCURRENCY", "nao-eh-numero")

	_, err := Load()
	assert.Error(t, err)
}
