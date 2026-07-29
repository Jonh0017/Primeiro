package services

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"

	"cortes-live/internal/models"
)

// FFmpegService encapsula o corte/reencode do trecho já baixado.
type FFmpegService struct {
	ffmpegPath string
	logger     *slog.Logger
}

func NewFFmpegService(ffmpegPath string, logger *slog.Logger) *FFmpegService {
	return &FFmpegService{ffmpegPath: ffmpegPath, logger: logger}
}

// ProgressoFunc é chamada com o percentual (0-100) conforme o ffmpeg avança,
// permitindo ao worker atualizar `cortes.progresso` no Postgres em tempo real.
type ProgressoFunc func(percentual int)

// OpcoesCorte parametriza o comando ffmpeg gerado.
type OpcoesCorte struct {
	InputPath  string
	OutputPath string
	// Duração já é [fim-inicio]; o input local já foi pré-recortado pelo
	// yt-dlp (--download-sections), então aqui só aparamos qualquer folga
	// residual que sobrar do alinhamento em keyframes.
	DuracaoSegundos int
	Formato         models.FormatoSaida
	Preciso         bool   // false = stream copy (rápido, sem filtros); true = reencode
	Preset          string // ex.: "fast", "medium" (libx264 -preset)
	CRF             int    // qualidade libx264 (menor = melhor qualidade, maior arquivo)
}

// filtroDeVideo retorna o -vf apropriado para cada formato de saída.
// Vertical e quadrado sempre cortam (crop) a partir do centro do frame
// original antes de escalar — reenquadramento manual fica para a Fase 3
// (frontend permitirá ao usuário mover o foco do crop).
func filtroDeVideo(formato models.FormatoSaida) (string, error) {
	switch formato {
	case models.FormatoHorizontal:
		return "scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2", nil
	case models.FormatoVertical:
		return "crop=ih*9/16:ih,scale=1080:1920", nil
	case models.FormatoQuadrado:
		return "crop='min(iw,ih)':'min(iw,ih)',scale=1080:1080", nil
	default:
		return "", fmt.Errorf("formato de saída desconhecido: %s", formato)
	}
}

// Cortar executa o ffmpeg. Modo rápido (Preciso=false) só é permitido para
// horizontal, já que stream copy não pode aplicar crop/scale — essa regra é
// validada na camada de handler (ver internal/handlers/cortes.go).
func (s *FFmpegService) Cortar(ctx context.Context, opts OpcoesCorte, onProgresso ProgressoFunc) error {
	args := []string{"-y", "-i", opts.InputPath, "-t", strconv.Itoa(opts.DuracaoSegundos)}

	if opts.Preciso {
		filtro, err := filtroDeVideo(opts.Formato)
		if err != nil {
			return err
		}
		preset := opts.Preset
		if preset == "" {
			preset = "fast"
		}
		crf := opts.CRF
		if crf == 0 {
			crf = 23
		}
		args = append(args,
			"-vf", filtro,
			"-c:v", "libx264", "-preset", preset, "-crf", strconv.Itoa(crf),
			"-c:a", "aac", "-b:a", "128k",
			"-movflags", "+faststart",
		)
	} else {
		args = append(args, "-c", "copy")
	}

	// -progress pipe:1 faz o ffmpeg emitir "chave=valor" em stdout a cada
	// frame processado, sem precisar fazer parsing frágil da barra de
	// progresso humana que normalmente vai para stderr.
	args = append(args, "-progress", "pipe:1", "-nostats", opts.OutputPath)

	cmd := exec.CommandContext(ctx, s.ffmpegPath, args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg: falha ao abrir stdout: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg: falha ao iniciar: %w", err)
	}

	progressoDone := make(chan struct{})
	go func() {
		defer close(progressoDone)
		lerProgressoFFmpeg(stdout, opts.DuracaoSegundos, onProgresso)
	}()

	waitErr := cmd.Wait()
	<-progressoDone

	if waitErr != nil {
		s.logger.Error("ffmpeg falhou", "stderr", stderr.String())
		return fmt.Errorf("ffmpeg: falha ao processar vídeo: %w", waitErr)
	}
	return nil
}

// lerProgressoFFmpeg lê o stream "-progress pipe:1" (formato "chave=valor",
// um bloco por frame, terminado por "progress=continue" ou "progress=end")
// e converte out_time_us em percentual sobre a duração total do clipe.
func lerProgressoFFmpeg(r io.Reader, duracaoSegundos int, onProgresso ProgressoFunc) {
	if onProgresso == nil || duracaoSegundos <= 0 {
		return
	}
	duracaoUs := int64(duracaoSegundos) * 1_000_000

	scanner := bufio.NewScanner(r)
	ultimoPercentual := -1
	for scanner.Scan() {
		linha := scanner.Text()
		chave, valor, ok := strings.Cut(linha, "=")
		if !ok {
			continue
		}
		if chave != "out_time_us" && chave != "out_time_ms" {
			continue
		}
		atualUs, err := strconv.ParseInt(strings.TrimSpace(valor), 10, 64)
		if err != nil {
			continue
		}

		percentual := int(atualUs * 100 / duracaoUs)
		if percentual > 100 {
			percentual = 100
		}
		if percentual < 0 {
			percentual = 0
		}
		if percentual != ultimoPercentual {
			onProgresso(percentual)
			ultimoPercentual = percentual
		}
	}
}
