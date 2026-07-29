package services

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
)

// ThumbnailService extrai um frame representativo do clipe já cortado.
type ThumbnailService struct {
	ffmpegPath string
	logger     *slog.Logger
}

func NewThumbnailService(ffmpegPath string, logger *slog.Logger) *ThumbnailService {
	return &ThumbnailService{ffmpegPath: ffmpegPath, logger: logger}
}

// Gerar extrai um frame do meio do clipe (duracaoSegundos/2) como JPEG.
// Usa o vídeo já cortado (não o original), então o "meio" aqui já é
// relativo ao clipe final, que é o que o usuário vê como thumbnail.
func (s *ThumbnailService) Gerar(ctx context.Context, videoPath, outputPath string, duracaoSegundos int) error {
	momento := duracaoSegundos / 2
	if momento < 0 {
		momento = 0
	}

	cmd := exec.CommandContext(ctx, s.ffmpegPath,
		"-y",
		"-ss", strconv.Itoa(momento),
		"-i", videoPath,
		"-frames:v", "1",
		"-q:v", "2",
		outputPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		s.logger.Error("ffmpeg thumbnail falhou", "stderr", stderr.String())
		return fmt.Errorf("falha ao gerar thumbnail: %w", err)
	}
	return nil
}
