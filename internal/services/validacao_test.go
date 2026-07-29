package services

import (
	"testing"

	"cortes-live/internal/models"

	"github.com/stretchr/testify/assert"
)

func TestDetectarPlataforma(t *testing.T) {
	casos := []struct {
		nome       string
		url        string
		plataforma models.Plataforma
		esperaErro bool
	}{
		{"youtube watch", "https://www.youtube.com/watch?v=abc123", models.PlataformaYouTube, false},
		{"youtube short link", "https://youtu.be/abc123", models.PlataformaYouTube, false},
		{"youtube mobile", "https://m.youtube.com/watch?v=abc123", models.PlataformaYouTube, false},
		{"twitch vod", "https://www.twitch.tv/videos/123456789", models.PlataformaTwitch, false},
		{"twitch canal ao vivo", "https://twitch.tv/algumcanal", models.PlataformaTwitch, false},

		{"esquema nao http", "ftp://youtube.com/watch?v=abc123", "", true},
		{"host desconhecido", "https://vimeo.com/12345", "", true},
		{"host que contem youtube mas nao eh", "https://evil.com/?redirect=youtube.com", "", true},
		{"argumento disfarcado de flag", "--exec=rm -rf /", "", true},
		{"string vazia", "", "", true},
		{"url malformada", "http://[::1", "", true},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p, err := DetectarPlataforma(c.url)
			if c.esperaErro {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, c.plataforma, p)
		})
	}
}
