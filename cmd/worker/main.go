// cmd/worker consome a fila asynq e executa o pipeline completo do corte:
// download (yt-dlp) -> encode (ffmpeg) -> thumbnail -> upload (MinIO/S3) ->
// atualização de status no PostgreSQL.
package main

import (
	"context"
	"os"

	"cortes-live/internal/config"
	"cortes-live/internal/db"
	"cortes-live/internal/queue"
	"cortes-live/internal/services"

	"github.com/hibiken/asynq"
	"log/slog"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("falha ao carregar configuração", "erro", err)
		os.Exit(1)
	}

	ctx := context.Background()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("falha ao conectar no postgres", "erro", err)
		os.Exit(1)
	}
	defer pool.Close()

	storage, err := services.NewMinioStorage(ctx, cfg.MinioEndpoint, cfg.MinioAccessKey, cfg.MinioSecretKey, cfg.MinioBucket, cfg.MinioUseSSL)
	if err != nil {
		logger.Error("falha ao conectar no storage", "erro", err)
		os.Exit(1)
	}

	cortesRepo := db.NewCortesRepository(pool)
	logsRepo := db.NewLogsRepository(pool)
	downloadSvc := services.NewDownloadService(cfg.YtDlpPath, logger)
	ffmpegSvc := services.NewFFmpegService(cfg.FFmpegPath, logger)
	thumbnailSvc := services.NewThumbnailService(cfg.FFmpegPath, logger)

	processador := queue.NewProcessadorCorte(cortesRepo, logsRepo, downloadSvc, ffmpegSvc, thumbnailSvc, storage, logger)

	// Concorrência limitada (WORKER_CONCURRENCY) funciona como o "circuit
	// breaker" de recursos citado nos requisitos: cada job usa ffmpeg/yt-dlp
	// (CPU/memória pesados), então processar sem limite estouraria a
	// máquina com poucos jobs simultâneos.
	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisURL},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues: map[string]int{
				"default": 1,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeProcessarCorte, processador.ProcessTask)

	logger.Info("worker iniciado", "concorrencia", cfg.WorkerConcurrency)

	// srv.Run bloqueia e já trata SIGINT/SIGTERM internamente para
	// shutdown gracioso (aguarda jobs em andamento antes de sair).
	if err := srv.Run(mux); err != nil {
		logger.Error("erro no worker", "erro", err)
		os.Exit(1)
	}
}
