// cmd/api inicializa o servidor HTTP: valida requisições, persiste jobs e
// enfileira o processamento — nunca processa vídeo de forma síncrona aqui
// (isso é responsabilidade exclusiva do cmd/worker).
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cortes-live/internal/config"
	"cortes-live/internal/db"
	"cortes-live/internal/handlers"
	"cortes-live/internal/queue"
	"cortes-live/internal/services"

	"github.com/google/uuid"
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

	usuarioPadraoID, err := uuid.Parse(cfg.UsuarioPadraoID)
	if err != nil {
		logger.Error("USUARIO_PADRAO_ID inválido", "erro", err)
		os.Exit(1)
	}

	cortesRepo := db.NewCortesRepository(pool)
	downloadSvc := services.NewDownloadService(cfg.YtDlpPath, logger)

	queueClient := queue.NewClient(cfg.RedisURL)
	defer func() {
		if err := queueClient.Close(); err != nil {
			logger.Warn("falha ao fechar cliente da fila", "erro", err)
		}
	}()

	cortesHandler := handlers.NewCortesHandler(cortesRepo, queueClient, downloadSvc, storage, cfg.MaxCorteDuracaoSegundos, cfg.JobTimeout, logger)
	videosHandler := handlers.NewVideosHandler(downloadSvc, logger)
	healthHandler := handlers.NewHealthHandler(pool, cfg.RedisURL, storage)

	router := handlers.NewRouter(cortesHandler, videosHandler, healthHandler, usuarioPadraoID, cfg.CORSAllowedOrigins, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("api iniciada", "porta", cfg.Port, "ambiente", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("erro no servidor http", "erro", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	logger.Info("desligando api...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("erro durante o shutdown", "erro", err)
	}
}
