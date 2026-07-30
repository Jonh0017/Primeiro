// cmd/api inicializa o servidor HTTP: autentica, valida requisições,
// persiste jobs e enfileira o processamento — nunca processa vídeo de
// forma síncrona aqui (isso é responsabilidade exclusiva do cmd/worker).
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cortes-live/internal/auth"
	"cortes-live/internal/config"
	"cortes-live/internal/db"
	"cortes-live/internal/handlers"
	"cortes-live/internal/queue"
	"cortes-live/internal/services"

	"github.com/redis/go-redis/v9"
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

	// Cliente Redis compartilhado entre health check e rate limiting —
	// evita abrir duas pools de conexão para o mesmo Redis.
	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisURL})
	defer func() {
		if err := redisClient.Close(); err != nil {
			logger.Warn("falha ao fechar cliente redis", "erro", err)
		}
	}()

	cortesRepo := db.NewCortesRepository(pool)
	usuariosRepo := db.NewUsuariosRepository(pool)
	refreshRepo := db.NewRefreshTokensRepository(pool)
	downloadSvc := services.NewDownloadService(cfg.YtDlpPath, logger)

	queueClient := queue.NewClient(cfg.RedisURL)
	defer func() {
		if err := queueClient.Close(); err != nil {
			logger.Warn("falha ao fechar cliente da fila", "erro", err)
		}
	}()

	jwtSvc := auth.NewJWTService(cfg.JWTSecret, cfg.JWTAccessTTL)

	// Provedores OAuth ficam nil quando as credenciais não estão
	// configuradas — os endpoints correspondentes respondem 503 em vez de
	// impedir o boot da API (útil em dev, onde nem sempre se tem app OAuth
	// cadastrado no Google/Twitch).
	var googleProvider auth.Provider
	if cfg.GoogleOAuthID != "" && cfg.GoogleOAuthSecret != "" {
		googleProvider = auth.NewGoogleProvider(cfg.GoogleOAuthID, cfg.GoogleOAuthSecret, cfg.OAuthRedirectURL)
	}
	var twitchProvider auth.Provider
	if cfg.TwitchOAuthID != "" && cfg.TwitchOAuthSecret != "" {
		twitchProvider = auth.NewTwitchProvider(cfg.TwitchOAuthID, cfg.TwitchOAuthSecret, cfg.OAuthRedirectURL)
	}

	// JWT_REFRESH_SECRET assina o `state` do OAuth (proteção CSRF), não os
	// refresh tokens em si (esses são opacos — ver internal/auth/refresh.go).
	// Usar um segredo diferente do JWT_SECRET (que assina os access tokens)
	// limita o dano se um dos dois vazar.
	// subtitleSvc só é usado aqui pra checar Configurado() antes de
	// enfileirar um corte com legendas — quem de fato transcreve é o worker.
	subtitleSvc := services.NewSubtitleService(cfg.FFmpegPath, cfg.WhisperPath, cfg.WhisperModelPath, logger)

	authHandler := handlers.NewAuthHandler(usuariosRepo, refreshRepo, jwtSvc, cfg.JWTRefreshTTL, []byte(cfg.JWTRefreshSecret), cfg.FrontendURL, googleProvider, twitchProvider, logger)
	cortesHandler := handlers.NewCortesHandler(cortesRepo, usuariosRepo, queueClient, downloadSvc, subtitleSvc, storage, pool, cfg.WatermarkPath, cfg.MaxCorteDuracaoSegundos, cfg.JobTimeout, logger)
	videosHandler := handlers.NewVideosHandler(downloadSvc, logger)
	healthHandler := handlers.NewHealthHandler(pool, redisClient, storage)
	billingHandler := handlers.NewBillingHandler(usuariosRepo, logger)

	router := handlers.NewRouter(cortesHandler, videosHandler, healthHandler, authHandler, billingHandler, jwtSvc, redisClient, cfg.RateLimitCortesPorHora, cfg.CORSAllowedOrigins, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Sem WriteTimeout: GET /cortes/{id}/stream (SSE) mantém a conexão
		// aberta por minutos enquanto o corte processa. Um WriteTimeout
		// fixo cortaria esse stream no meio. A proteção contra handlers
		// travados fica por conta do context.Context de cada requisição
		// (cancelado quando o cliente desconecta) e do JobTimeout no worker.
		IdleTimeout: 60 * time.Second,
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
