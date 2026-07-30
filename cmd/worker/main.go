// cmd/worker consome a fila asynq e executa o pipeline completo do corte:
// download (yt-dlp) -> encode+marca d'água (ffmpeg) -> legendas (whisper.cpp,
// opcional) -> thumbnail -> upload (MinIO/S3) -> atualização de status no
// PostgreSQL. Também expõe /metrics (Prometheus) e roda a limpeza
// periódica (reset de cotas + remoção de clipes expirados) em background.
package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"cortes-live/internal/config"
	"cortes-live/internal/db"
	"cortes-live/internal/limpeza"
	"cortes-live/internal/queue"
	"cortes-live/internal/services"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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
	usuariosRepo := db.NewUsuariosRepository(pool)
	logsRepo := db.NewLogsRepository(pool)
	downloadSvc := services.NewDownloadService(cfg.YtDlpPath, logger)
	ffmpegSvc := services.NewFFmpegService(cfg.FFmpegPath, logger)
	thumbnailSvc := services.NewThumbnailService(cfg.FFmpegPath, logger)
	subtitleSvc := services.NewSubtitleService(cfg.FFmpegPath, cfg.WhisperPath, cfg.WhisperModelPath, logger)

	processador := queue.NewProcessadorCorte(
		cortesRepo, logsRepo, downloadSvc, ffmpegSvc, thumbnailSvc, subtitleSvc, storage,
		cfg.WatermarkPath, cfg.WatermarkPosicao, logger,
	)

	iniciarServidorMetricas(cfg.WorkerMetricsPort, logger)
	iniciarLimpezaPeriodica(ctx, cortesRepo, usuariosRepo, storage, cfg, logger)

	// Concorrência limitada (WORKER_CONCURRENCY) funciona como o "circuit
	// breaker" de recursos citado nos requisitos: cada job usa ffmpeg/yt-dlp
	// (CPU/memória pesados), então processar sem limite estouraria a
	// máquina com poucos jobs simultâneos. Rodar múltiplos *processos* de
	// worker (docker compose up --scale worker=N, ou réplicas no k8s — ver
	// deployments/) escala horizontalmente: o asynq distribui as tasks do
	// Redis entre todas as instâncias automaticamente, sem coordenação
	// adicional no código.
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

	logger.Info("worker iniciado", "concorrencia", cfg.WorkerConcurrency, "metrics_port", cfg.WorkerMetricsPort)

	// srv.Run bloqueia e já trata SIGINT/SIGTERM internamente para
	// shutdown gracioso (aguarda jobs em andamento antes de sair).
	if err := srv.Run(mux); err != nil {
		logger.Error("erro no worker", "erro", err)
		os.Exit(1)
	}
}

// iniciarServidorMetricas sobe um HTTP server só para /metrics — o worker
// não atende tráfego de usuário, então não precisa do chi/middlewares da
// API, só o handler padrão do client_golang.
func iniciarServidorMetricas(porta string, logger *slog.Logger) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	go func() {
		if err := http.ListenAndServe(":"+porta, mux); err != nil && err != http.ErrServerClosed {
			logger.Error("erro no servidor de métricas do worker", "erro", err)
		}
	}()
}

// iniciarLimpezaPeriodica roda o job de manutenção (reset mensal de cota +
// remoção de clipes expirados) uma vez no boot e depois a cada
// CLEANUP_INTERVAL_HOURS, em background. Não bloqueia o processamento de
// jobs — roda numa goroutine separada, com sua própria cadência.
func iniciarLimpezaPeriodica(ctx context.Context, cortesRepo *db.CortesRepository, usuariosRepo *db.UsuariosRepository, storage services.Storage, cfg *config.Config, logger *slog.Logger) {
	servico := limpeza.NewService(cortesRepo, usuariosRepo, storage, cfg.RetencaoDiasClipes, logger)

	go func() {
		rodar := func() {
			if err := servico.Rodar(ctx); err != nil {
				logger.Error("falha na limpeza periódica", "erro", err)
			}
		}

		rodar() // primeira passada já no boot, não só depois do primeiro intervalo

		intervalo := time.Duration(cfg.CleanupIntervalHours) * time.Hour
		ticker := time.NewTicker(intervalo)
		defer ticker.Stop()
		for range ticker.C {
			rodar()
		}
	}()
}
