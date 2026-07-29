package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"time"

	"cortes-live/internal/models"
)

// DownloadService baixa apenas o trecho necessário do vídeo com yt-dlp.
type DownloadService struct {
	ytdlpPath string
	logger    *slog.Logger
}

func NewDownloadService(ytdlpPath string, logger *slog.Logger) *DownloadService {
	return &DownloadService{ytdlpPath: ytdlpPath, logger: logger}
}

// VideoInfo é o resultado de `yt-dlp --dump-json`, usado tanto pelo endpoint
// POST /videos/info quanto para validar duração antes de enfileirar o job.
type VideoInfo struct {
	Titulo          string
	DuracaoSegundos int
	Plataforma      models.Plataforma
	ThumbnailURL    string
}

type ytdlpInfoRaw struct {
	Title     string  `json:"title"`
	Duration  float64 `json:"duration"`
	Thumbnail string  `json:"thumbnail"`
}

// ObterInfo consulta metadados do vídeo sem baixar nenhum byte de mídia
// (--dump-json + --skip-download), usado pelo endpoint de preview no
// frontend antes do usuário confirmar o corte.
func (s *DownloadService) ObterInfo(ctx context.Context, videoURL string) (*VideoInfo, error) {
	plataforma, err := DetectarPlataforma(videoURL)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// "--" antes da URL impede que um valor começando com "-" seja
	// interpretado como flag do yt-dlp (defesa em profundidade além da
	// validação de host em DetectarPlataforma).
	cmd := exec.CommandContext(ctx, s.ytdlpPath,
		"--dump-json", "--skip-download", "--no-playlist", "--no-warnings",
		"--", videoURL,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		s.logger.Warn("yt-dlp --dump-json falhou", "url", videoURL, "stderr", stderr.String())
		return nil, fmt.Errorf("não foi possível obter informações do vídeo (indisponível, privado ou removido): %w", err)
	}

	var raw ytdlpInfoRaw
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("resposta inesperada do yt-dlp: %w", err)
	}

	return &VideoInfo{
		Titulo:          raw.Title,
		DuracaoSegundos: int(raw.Duration),
		Plataforma:      plataforma,
		ThumbnailURL:    raw.Thumbnail,
	}, nil
}

// BaixarTrecho baixa somente [inicio, fim] do vídeo (yt-dlp
// --download-sections), economizando banda e tempo em vídeos/lives longos.
// destDir deve ser um diretório temporário exclusivo do job (o chamador é
// responsável por criá-lo e limpá-lo com defer os.RemoveAll).
//
// Retorna o caminho do arquivo baixado. A extensão final depende do que o
// yt-dlp escolheu (mp4/mkv/webm), por isso usamos um template de saída e
// localizamos o arquivo resultante depois.
func (s *DownloadService) BaixarTrecho(ctx context.Context, videoURL string, inicioSegundos, fimSegundos int, destDir string) (string, error) {
	if _, err := DetectarPlataforma(videoURL); err != nil {
		return "", err
	}
	if fimSegundos <= inicioSegundos {
		return "", fmt.Errorf("intervalo inválido: fim (%d) deve ser maior que início (%d)", fimSegundos, inicioSegundos)
	}

	secao := fmt.Sprintf("*%d-%d", inicioSegundos, fimSegundos)
	outputTemplate := filepath.Join(destDir, "source.%(ext)s")

	cmd := exec.CommandContext(ctx, s.ytdlpPath,
		"--download-sections", secao,
		"--force-keyframes-at-cuts",
		"-f", "bv*+ba/b",
		"--no-playlist", "--no-warnings",
		"-o", outputTemplate,
		"--", videoURL,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	s.logger.Info("iniciando download do trecho", "url", videoURL, "inicio", inicioSegundos, "fim", fimSegundos)
	if err := cmd.Run(); err != nil {
		s.logger.Error("yt-dlp download falhou", "url", videoURL, "stderr", stderr.String())
		return "", fmt.Errorf("falha ao baixar o trecho do vídeo: %w", err)
	}

	matches, err := filepath.Glob(filepath.Join(destDir, "source.*"))
	if err != nil || len(matches) == 0 {
		return "", fmt.Errorf("yt-dlp não gerou nenhum arquivo de saída em %s", destDir)
	}
	return matches[0], nil
}
