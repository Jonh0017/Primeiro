package services

import (
	"errors"
	"net/url"
	"strings"

	"cortes-live/internal/models"
)

var (
	ErrURLInvalida            = errors.New("url do vídeo é inválida")
	ErrPlataformaNaoSuportada = errors.New("plataforma não suportada (apenas youtube e twitch)")
)

// DetectarPlataforma valida estruturalmente a URL (via net/url, não regex
// sobre a string crua) e identifica a plataforma de origem.
//
// Importante para segurança: esta validação é a primeira barreira contra
// command injection / argument injection antes de qualquer valor do usuário
// chegar a um os/exec (yt-dlp). Só aceitamos esquemas http/https e hosts
// conhecidos — qualquer outra coisa (ex.: "-rm-rf", "file:///etc/passwd",
// "https://evil.com/?u=youtube.com") é rejeitada aqui.
func DetectarPlataforma(rawURL string) (models.Plataforma, error) {
	if len(rawURL) == 0 || len(rawURL) > 2048 {
		return "", ErrURLInvalida
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", ErrURLInvalida
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", ErrURLInvalida
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", ErrURLInvalida
	}

	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be":
		return models.PlataformaYouTube, nil
	case "twitch.tv", "www.twitch.tv", "m.twitch.tv", "clips.twitch.tv":
		return models.PlataformaTwitch, nil
	default:
		return "", ErrPlataformaNaoSuportada
	}
}
