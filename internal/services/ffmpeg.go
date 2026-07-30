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

	// Marca d'água (Fase 4): aplicada na mesma passada do corte/crop,
	// diferente da legenda (que só pode acontecer numa segunda passada,
	// depois de transcrever o clipe já cortado — ver QueimarLegenda).
	MarcaDaguaPath    string // vazio = sem marca d'água
	MarcaDaguaPosicao string // "top-left" | "top-right" | "bottom-left" | "bottom-right"
}

// filtroDeVideo retorna o -vf apropriado para cada formato de saída.
// Vertical e quadrado sempre cortam (crop) a partir do centro do frame
// original antes de escalar — reenquadramento manual pelo usuário ainda
// não existe no frontend (ver limitações conhecidas no README).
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

// posicaoOverlay converte um nome de posição amigável na expressão x:y que
// o filtro `overlay` do ffmpeg entende, com uma margem de 10px da borda.
func posicaoOverlay(posicao string) string {
	switch posicao {
	case "top-left":
		return "10:10"
	case "top-right":
		return "main_w-overlay_w-10:10"
	case "bottom-left":
		return "10:main_h-overlay_h-10"
	case "bottom-right", "":
		return "main_w-overlay_w-10:main_h-overlay_h-10"
	default:
		return "main_w-overlay_w-10:main_h-overlay_h-10"
	}
}

// Cortar executa o ffmpeg. Modo rápido (Preciso=false) só é permitido para
// horizontal sem marca d'água, já que stream copy não pode aplicar
// crop/scale/overlay — essa regra é validada em internal/handlers/cortes.go.
func (s *FFmpegService) Cortar(ctx context.Context, opts OpcoesCorte, onProgresso ProgressoFunc) error {
	temMarcaDagua := opts.Preciso && opts.MarcaDaguaPath != ""

	args := []string{"-y", "-i", opts.InputPath}
	if temMarcaDagua {
		args = append(args, "-i", opts.MarcaDaguaPath)
	}
	args = append(args, "-t", strconv.Itoa(opts.DuracaoSegundos))

	if opts.Preciso {
		filtroVideo, err := filtroDeVideo(opts.Formato)
		if err != nil {
			return err
		}

		if temMarcaDagua {
			// filter_complex (em vez de -vf simples) porque overlay
			// combina dois inputs: o vídeo já cortado/escalado e o PNG da
			// marca d'água.
			filterComplex := fmt.Sprintf("[0:v]%s[base];[base][1:v]overlay=%s[saida]", filtroVideo, posicaoOverlay(opts.MarcaDaguaPosicao))
			args = append(args, "-filter_complex", filterComplex, "-map", "[saida]", "-map", "0:a?")
		} else {
			args = append(args, "-vf", filtroVideo)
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
			"-c:v", "libx264", "-preset", preset, "-crf", strconv.Itoa(crf),
			"-c:a", "aac", "-b:a", "128k",
			"-movflags", "+faststart",
		)
	} else {
		args = append(args, "-c", "copy")
	}

	return s.rodar(ctx, args, opts.OutputPath, opts.DuracaoSegundos, onProgresso)
}

// QueimarLegenda reencoda o clipe já cortado gravando (burn-in) o .srt
// transcrito diretamente nos frames — é uma segunda passada porque só dá
// pra transcrever depois que o clipe final (já cortado) existe. Reusa o
// mesmo áudio do input (-c:a copy: a trilha não muda, só o vídeo).
func (s *FFmpegService) QueimarLegenda(ctx context.Context, inputPath, srtPath, outputPath string, duracaoSegundos int, onProgresso ProgressoFunc) error {
	filtro := "subtitles=" + EscaparCaminhoParaFiltroSubtitles(srtPath)
	args := []string{
		"-y", "-i", inputPath,
		"-vf", filtro,
		"-c:v", "libx264", "-preset", "fast", "-crf", "23",
		"-c:a", "copy",
		"-movflags", "+faststart",
	}
	return s.rodar(ctx, args, outputPath, duracaoSegundos, onProgresso)
}

// rodar centraliza a execução do ffmpeg com -progress pipe:1 + captura de
// stderr para log de erro — usado tanto por Cortar quanto por QueimarLegenda.
// outputPath é recebido separado (em vez de já embutido em args) para não
// depender da convenção implícita "o último elemento do slice é a saída".
func (s *FFmpegService) rodar(ctx context.Context, args []string, outputPath string, duracaoSegundos int, onProgresso ProgressoFunc) error {
	// -progress pipe:1 faz o ffmpeg emitir "chave=valor" em stdout a cada
	// frame processado, sem precisar fazer parsing frágil da barra de
	// progresso humana que normalmente vai para stderr.
	args = append(args, "-progress", "pipe:1", "-nostats", outputPath)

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
		lerProgressoFFmpeg(stdout, duracaoSegundos, onProgresso)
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
