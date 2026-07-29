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
// baixar -> cortar/reencode -> thumbnail -> upload -> atualizar status.
// É o asynq.Handler registrado no cmd/worker.
type ProcessadorCorte struct {
	cortesRepo *db.CortesRepository
	logsRepo   *db.LogsRepository
	download   *services.DownloadService
	ffmpeg     *services.FFmpegService
	thumbnail  *services.ThumbnailService
	storage    services.Storage
	logger     *slog.Logger
}

func NewProcessadorCorte(
	cortesRepo *db.CortesRepository,
	logsRepo *db.LogsRepository,
	download *services.DownloadService,
	ffmpeg *services.FFmpegService,
	thumbnail *services.ThumbnailService,
	storage services.Storage,
	logger *slog.Logger,
) *ProcessadorCorte {
	return &ProcessadorCorte{
		cortesRepo: cortesRepo,
		logsRepo:   logsRepo,
		download:   download,
		ffmpeg:     ffmpeg,
		thumbnail:  thumbnail,
		storage:    storage,
		logger:     logger,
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

	// 1) Download apenas do trecho necessário.
	sourcePath, err := p.download.BaixarTrecho(ctx, corte.VideoURL, corte.InicioSegundos, corte.FimSegundos, tmpDir)
	if err != nil {
		return p.marcarErro(ctx, corteID, "download", err)
	}
	p.registrarLog(ctx, corteID, "download", "concluido", sourcePath)

	// 2) Corte/reencode conforme o formato solicitado.
	// Modo rápido (stream copy) só é seguro para horizontal, pois não
	// aplica filtros de crop/scale; vertical e quadrado sempre reencodam.
	preciso := corte.Formato != models.FormatoHorizontal
	outputPath := filepath.Join(tmpDir, "output.mp4")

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

	opts := services.OpcoesCorte{
		InputPath:       sourcePath,
		OutputPath:      outputPath,
		DuracaoSegundos: corte.DuracaoSegundos,
		Formato:         corte.Formato,
		Preciso:         preciso,
		Preset:          "fast",
		CRF:             23,
	}
	if err := p.ffmpeg.Cortar(ctx, opts, onProgresso); err != nil {
		return p.marcarErro(ctx, corteID, "encode", err)
	}
	p.registrarLog(ctx, corteID, "encode", "concluido", outputPath)

	// 3) Thumbnail do clipe já cortado.
	thumbPath := filepath.Join(tmpDir, "thumbnail.jpg")
	if err := p.thumbnail.Gerar(ctx, outputPath, thumbPath, corte.DuracaoSegundos); err != nil {
		return p.marcarErro(ctx, corteID, "thumbnail", err)
	}
	p.registrarLog(ctx, corteID, "thumbnail", "concluido", thumbPath)

	// 4) Upload dos artefatos finais para o storage (MinIO/S3).
	videoKey := fmt.Sprintf("cortes/%s/video.mp4", corteID)
	thumbKey := fmt.Sprintf("cortes/%s/thumbnail.jpg", corteID)

	if err := p.storage.Upload(ctx, videoKey, outputPath, "video/mp4"); err != nil {
		return p.marcarErro(ctx, corteID, "upload_video", err)
	}
	if err := p.storage.Upload(ctx, thumbKey, thumbPath, "image/jpeg"); err != nil {
		return p.marcarErro(ctx, corteID, "upload_thumbnail", err)
	}
	p.registrarLog(ctx, corteID, "upload", "concluido", videoKey)

	info, err := os.Stat(outputPath)
	var tamanhoBytes int64
	if err == nil {
		tamanhoBytes = info.Size()
	}
	tempoProcessamentoMs := time.Since(inicioProcessamento).Milliseconds()

	// Os campos url_video_final/url_thumbnail guardam a *chave do objeto*
	// no bucket, não uma URL assinada — presigned URLs expiram, então
	// gerá-las sob demanda (GET /cortes/{id}/download) é o que evita
	// entregar ao usuário um link já vencido.
	if err := p.cortesRepo.AtualizarResultado(ctx, corteID, videoKey, thumbKey, tamanhoBytes, tempoProcessamentoMs); err != nil {
		return fmt.Errorf("falha ao salvar resultado final: %w", err)
	}
	p.registrarLog(ctx, corteID, "pipeline", "concluido", fmt.Sprintf("%dms", tempoProcessamentoMs))

	logger.Info("corte processado com sucesso", "tempo_ms", tempoProcessamentoMs, "tamanho_bytes", tamanhoBytes)
	return nil
}

func (p *ProcessadorCorte) marcarErro(ctx context.Context, corteID uuid.UUID, etapa string, causa error) error {
	msg := fmt.Sprintf("%s: %v", etapa, causa)
	p.registrarLog(ctx, corteID, etapa, "erro", msg)
	if err := p.cortesRepo.AtualizarStatus(ctx, corteID, models.StatusErro, 0, &msg); err != nil {
		p.logger.Error("falha ao marcar corte como erro", "corte_id", corteID, "erro", err)
	}
	return fmt.Errorf("etapa %q falhou: %w", etapa, causa)
}

func (p *ProcessadorCorte) registrarLog(ctx context.Context, corteID uuid.UUID, etapa, status, detalhe string) {
	if err := p.logsRepo.Registrar(ctx, corteID, etapa, status, detalhe); err != nil {
		// Auditoria é best-effort: nunca deve derrubar o pipeline principal.
		p.logger.Warn("falha ao registrar log de processamento", "erro", err)
	}
}
