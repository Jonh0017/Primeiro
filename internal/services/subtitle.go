package services

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SubtitleService gera legendas automáticas via whisper.cpp, invocado como
// binário externo (mesmo padrão de ffmpeg/yt-dlp: os/exec + timeout, sem
// vincular o projeto a uma API paga). O usuário precisa instalar o
// whisper.cpp e baixar um modelo .bin (ver README) — a aplicação não faz
// esse download sozinha, assim como não instala ffmpeg/yt-dlp.
type SubtitleService struct {
	ffmpegPath  string
	whisperPath string
	modelPath   string
	logger      *slog.Logger
}

func NewSubtitleService(ffmpegPath, whisperPath, modelPath string, logger *slog.Logger) *SubtitleService {
	return &SubtitleService{ffmpegPath: ffmpegPath, whisperPath: whisperPath, modelPath: modelPath, logger: logger}
}

// Configurado reporta se um WHISPER_MODEL_PATH foi definido — usado pelo
// handler para recusar com_legenda=true cedo (422) em vez de deixar o job
// falhar no worker minutos depois.
func (s *SubtitleService) Configurado() bool {
	return s.modelPath != ""
}

// ExtrairAudio converte a faixa de áudio do clipe já cortado para WAV
// 16kHz mono PCM — o formato que o whisper.cpp espera.
func (s *SubtitleService) ExtrairAudio(ctx context.Context, videoPath, audioPath string) error {
	cmd := exec.CommandContext(ctx, s.ffmpegPath,
		"-y", "-i", videoPath,
		"-vn", "-acodec", "pcm_s16le", "-ar", "16000", "-ac", "1",
		audioPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		s.logger.Error("ffmpeg falhou ao extrair áudio", "stderr", stderr.String())
		return fmt.Errorf("falha ao extrair áudio para transcrição: %w", err)
	}
	return nil
}

// Transcrever roda o whisper.cpp sobre o áudio e retorna o caminho do
// .srt gerado. prefixoSaida é o caminho completo sem extensão (o
// whisper.cpp adiciona ".srt" sozinho quando --output-srt é passado).
//
// Flags no padrão do CLI oficial do whisper.cpp (examples/main /
// whisper-cli: --model, --file, --output-srt, --output-file). Builds ou
// forks diferentes podem nomear essas flags de outro jeito — se
// WHISPER_PATH apontar para um binário assim, ajuste os argumentos aqui.
func (s *SubtitleService) Transcrever(ctx context.Context, audioPath, prefixoSaida string) (string, error) {
	cmd := exec.CommandContext(ctx, s.whisperPath,
		"--model", s.modelPath,
		"--file", audioPath,
		"--output-srt",
		"--output-file", prefixoSaida,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		s.logger.Error("whisper.cpp falhou", "stderr", stderr.String())
		return "", fmt.Errorf("falha ao transcrever áudio: %w", err)
	}

	srtPath := prefixoSaida + ".srt"
	if _, err := os.Stat(srtPath); err != nil {
		return "", fmt.Errorf("whisper.cpp não gerou o arquivo .srt esperado em %s: %w", srtPath, err)
	}
	return srtPath, nil
}

// EscaparCaminhoParaFiltroSubtitles escapa um caminho de arquivo para uso
// no filtro `subtitles=` do ffmpeg, cuja sintaxe reaproveita ':' e ','
// como separadores — em Windows isso colide direto com o ':' depois da
// letra de unidade (ex.: "C:\clipes\legenda.srt"). Sem isso, o ffmpeg
// interpreta "C" como o começo de outra opção do filtro e falha.
func EscaparCaminhoParaFiltroSubtitles(caminho string) string {
	c := strings.ReplaceAll(caminho, `\`, `/`)
	c = strings.ReplaceAll(c, `:`, `\:`)
	return c
}

// LimparPrefixo apaga artefatos intermediários (áudio extraído) que não
// fazem parte do resultado final entregue ao usuário.
func LimparArquivo(caminho string, logger *slog.Logger) {
	if caminho == "" {
		return
	}
	if err := os.Remove(caminho); err != nil && !os.IsNotExist(err) {
		logger.Warn("falha ao remover arquivo temporário", "caminho", filepath.Base(caminho), "erro", err)
	}
}
