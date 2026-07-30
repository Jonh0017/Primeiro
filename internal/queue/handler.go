package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"cortes-live/internal/db"
	"cortes-live/internal/models"
	"cortes-live/internal/services"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// ProcessadorCorte implementa o pipeline completo descrito na arquitetura:
// baixar -> cortar/reencode(+marca d'água) -> legendas (opcional) ->
// thumbnail -> upload -> atualizar status. É o asynq.Handler registrado
// no cmd/worker.
type ProcessadorCorte struct {
	cortesRepo *db.CortesRepository
	logsRepo   *db.LogsRepository
	download   *services.DownloadService
	ffmpeg     *services.FFmpegService
	thumbnail  *services.ThumbnailService
	subtitle   *services.SubtitleService
	storage    services.Storage

	watermarkPath    string
	watermarkPosicao string

	logger *slog.Logger
}

func NewProcessadorCorte(
	cortesRepo *db.CortesRepository,
	logsRepo *db.LogsRepository,
	download *services.DownloadService,
	ffmpeg *services.FFmpegService,
	thumbnail *services.ThumbnailService,
	subtitle *services.SubtitleService,
	storage services.Storage,
	watermarkPath, watermarkPosicao string,
	logger *slog.Logger,
) *ProcessadorCorte {
	return &ProcessadorCorte{
		cortesRepo:       cortesRepo,
		logsRepo:         logsRepo,
		download:         download,
		ffmpeg:           ffmpeg,
		thumbnail:        thumbnail,
		subtitle:         subtitle,
		storage:          storage,
		watermarkPath:    watermarkPath,
		watermarkPosicao: watermarkPosicao,
		logger:           logger,
	}
}

// ProcessTask satisfaz asynq.HandlerFunc. Qualquer erro retornado aqui faz
// o asynq reagendar a task com backoff exponencial, até MaxRetry — por
// isso cada etapa é logada em logs_processamento antes de propagar o erro.
func (p *ProcessadorCorte) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload PayloadProcessarCorte
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("payload inválido: %w: %w", err, asynq.SkipRetry)
	}

	corteID, err := uuid.Parse(payload.CorteID)
	if err != nil {
		return fmt.Errorf("corte_id inválido: %w: %w", err, asynq.SkipRetry)
	}

	inicioProcessamento := time.Now()
	logger := p.logger.With("corte_id", corteID.String())

	corte, err := p.cortesRepo.BuscarPorIDInterno(ctx, corteID)
	if err != nil {
		logger.Error("corte não encontrado", "erro", err)
		return fmt.Errorf("corte não encontrado: %w: %w", err, asynq.SkipRetry)
	}

	if err := p.cortesRepo.AtualizarStatus(ctx, corteID, models.StatusProcessando, 0, nil); err != nil {
		return fmt.Errorf("falha ao marcar como processando: %w", err)
	}
	p.registrarLog(ctx, corteID, "pipeline", "iniciado", "")

	tmpDir, err := os.MkdirTemp("", "cortes-live-"+corteID.String())
	if err != nil {
		return p.marcarErro(ctx, corteID, "criar diretório temporário", err)
	}
	defer func() {
		if err := os.RemoveAll(tmpDir); err != nil {
			logger.Warn("falha ao limpar diretório temporário", "dir", tmpDir, "erro", err)
		}
	}()

	ultimoPercentualSalvo := -1
	onProgresso := func(percentual int) {
		// Throttle: grava no Postgres a cada 5% para não gerar uma escrita
		// por frame (o ffmpeg reporta múltiplas vezes por segundo).
		if percentual-ultimoPercentualSalvo < 5 && percentual != 100 {
			return
		}
		ultimoPercentualSalvo = percentual
		if err := p.cortesRepo.AtualizarStatus(ctx, corteID, models.StatusProcessando, percentual, nil); err != nil {
			logger.Warn("falha ao atualizar progresso", "erro", err)
		}
	}

	// 1) Download apenas do trecho necessário.
	t0 := time.Now()
	sourcePath, err := p.download.BaixarTrecho(ctx, corte.VideoURL, corte.InicioSegundos, corte.FimSegundos, tmpDir)
	if err != nil {
		return p.marcarErro(ctx, corteID, "download", err)
	}
	corteEtapaDuracaoSegundos.WithLabelValues("download").Observe(time.Since(t0).Seconds())
	p.registrarLog(ctx, corteID, "download", "concluido", sourcePath)

	// 2) Corte/reencode conforme o formato solicitado (+ marca d'água, se
	// pedida, aplicada na mesma passada — ver services.FFmpegService.Cortar).
	// Modo rápido (stream copy) só é seguro para horizontal sem marca
	// d'água; qualquer um dos dois força reencode.
	preciso := corte.Formato != models.FormatoHorizontal || corte.ComMarcaDagua
	outputPath := filepath.Join(tmpDir, "output.mp4")

	opts := services.OpcoesCorte{
		InputPath:       sourcePath,
		OutputPath:      outputPath,
		DuracaoSegundos: corte.DuracaoSegundos,
		Formato:         corte.Formato,
		Preciso:         preciso,
		Preset:          "fast",
		CRF:             23,
	}
	if corte.ComMarcaDagua {
		opts.MarcaDaguaPath = p.watermarkPath
		opts.MarcaDaguaPosicao = p.watermarkPosicao
	}

	t0 = time.Now()
	if err := p.ffmpeg.Cortar(ctx, opts, onProgresso); err != nil {
		return p.marcarErro(ctx, corteID, "encode", err)
	}
	corteEtapaDuracaoSegundos.WithLabelValues("encode").Observe(time.Since(t0).Seconds())
	p.registrarLog(ctx, corteID, "encode", "concluido", outputPath)

	// 3) Legendas automáticas (opcional): transcreve o clipe já cortado
	// (não o vídeo original) e grava (burn-in) os textos nos frames — uma
	// segunda passada de encode, porque só dá pra transcrever depois que o
	// clipe final existe.
	var urlLegenda *string
	if corte.ComLegenda {
		t0 = time.Now()
		caminhoFinal, legendaKey, err := p.aplicarLegenda(ctx, corteID, tmpDir, outputPath, corte.DuracaoSegundos, onProgresso)
		if err != nil {
			return p.marcarErro(ctx, corteID, "legenda", err)
		}
		outputPath = caminhoFinal
		urlLegenda = &legendaKey
		corteEtapaDuracaoSegundos.WithLabelValues("legenda").Observe(time.Since(t0).Seconds())
		p.registrarLog(ctx, corteID, "legenda", "concluido", legendaKey)
	}

	// 4) Thumbnail do clipe final (já com marca d'água/legenda, se houver).
	thumbPath := filepath.Join(tmpDir, "thumbnail.jpg")
	if err := p.thumbnail.Gerar(ctx, outputPath, thumbPath, corte.DuracaoSegundos); err != nil {
		return p.marcarErro(ctx, corteID, "thumbnail", err)
	}
	p.registrarLog(ctx, corteID, "thumbnail", "concluido", thumbPath)

	// 5) Upload dos artefatos finais para o storage (MinIO/S3).
	videoKey := fmt.Sprintf("cortes/%s/video.mp4", corteID)
	thumbKey := fmt.Sprintf("cortes/%s/thumbnail.jpg", corteID)

	t0 = time.Now()
	if err := p.storage.Upload(ctx, videoKey, outputPath, "video/mp4"); err != nil {
		return p.marcarErro(ctx, corteID, "upload_video", err)
	}
	if err := p.storage.Upload(ctx, thumbKey, thumbPath, "image/jpeg"); err != nil {
		return p.marcarErro(ctx, corteID, "upload_thumbnail", err)
	}
	corteEtapaDuracaoSegundos.WithLabelValues("upload").Observe(time.Since(t0).Seconds())
	p.registrarLog(ctx, corteID, "upload", "concluido", videoKey)

	info, err := os.Stat(outputPath)
	var tamanhoBytes int64
	if err == nil {
		tamanhoBytes = info.Size()
	}
	tempoProcessamentoMs := time.Since(inicioProcessamento).Milliseconds()

	// Os campos url_video_final/url_thumbnail/url_legenda guardam a *chave
	// do objeto* no bucket, não uma URL assinada — presigned URLs expiram,
	// então gerá-las sob demanda (GET /cortes/{id}/download) é o que evita
	// entregar ao usuário um link já vencido.
	if err := p.cortesRepo.AtualizarResultado(ctx, corteID, videoKey, thumbKey, urlLegenda, tamanhoBytes, tempoProcessamentoMs); err != nil {
		return fmt.Errorf("falha ao salvar resultado final: %w", err)
	}
	p.registrarLog(ctx, corteID, "pipeline", "concluido", fmt.Sprintf("%dms", tempoProcessamentoMs))

	cortesProcessadosTotal.WithLabelValues(string(models.StatusConcluido)).Inc()
	corteProcessamentoDuracaoSegundos.Observe(time.Since(inicioProcessamento).Seconds())

	logger.Info("corte processado com sucesso", "tempo_ms", tempoProcessamentoMs, "tamanho_bytes", tamanhoBytes)
	return nil
}

// aplicarLegenda extrai o áudio do clipe já cortado, transcreve via
// whisper.cpp e grava os textos nos frames. Retorna o caminho do novo
// arquivo de vídeo (com legenda) e a chave sob a qual o .srt será
// publicado no storage.
func (p *ProcessadorCorte) aplicarLegenda(ctx context.Context, corteID uuid.UUID, tmpDir, videoPath string, duracaoSegundos int, onProgresso services.ProgressoFunc) (string, string, error) {
	audioPath := filepath.Join(tmpDir, "audio.wav")
	if err := p.subtitle.ExtrairAudio(ctx, videoPath, audioPath); err != nil {
		return "", "", err
	}
	defer services.LimparArquivo(audioPath, p.logger)

	srtPath, err := p.subtitle.Transcrever(ctx, audioPath, filepath.Join(tmpDir, "legenda"))
	if err != nil {
		return "", "", err
	}

	videoLegendadoPath := filepath.Join(tmpDir, "output_legendado.mp4")
	if err := p.ffmpeg.QueimarLegenda(ctx, videoPath, srtPath, videoLegendadoPath, duracaoSegundos, onProgresso); err != nil {
		return "", "", err
	}

	legendaKey := fmt.Sprintf("cortes/%s/legenda.srt", corteID)
	if err := p.storage.Upload(ctx, legendaKey, srtPath, "text/srt"); err != nil {
		return "", "", fmt.Errorf("falha ao publicar legenda: %w", err)
	}

	return videoLegendadoPath, legendaKey, nil
}

func (p *ProcessadorCorte) marcarErro(ctx context.Context, corteID uuid.UUID, etapa string, causa error) error {
	msg := fmt.Sprintf("%s: %v", etapa, causa)
	p.registrarLog(ctx, corteID, etapa, "erro", msg)
	if err := p.cortesRepo.AtualizarStatus(ctx, corteID, models.StatusErro, 0, &msg); err != nil {
		p.logger.Error("falha ao marcar corte como erro", "corte_id", corteID, "erro", err)
	}
	cortesProcessadosTotal.WithLabelValues(string(models.StatusErro)).Inc()
	return fmt.Errorf("etapa %q falhou: %w", etapa, causa)
}

func (p *ProcessadorCorte) registrarLog(ctx context.Context, corteID uuid.UUID, etapa, status, detalhe string) {
	if err := p.logsRepo.Registrar(ctx, corteID, etapa, status, detalhe); err != nil {
		// Auditoria é best-effort: nunca deve derrubar o pipeline principal.
		p.logger.Warn("falha ao registrar log de processamento", "erro", err)
	}
}
