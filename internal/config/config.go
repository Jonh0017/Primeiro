// Package config centraliza a leitura de variáveis de ambiente.
//
// Decisão de design: usamos apenas os/exec + strconv em vez de viper.
// Para ~20 variáveis simples (strings, ints, bools) o viper adiciona uma
// dependência pesada (reflection, watchers de arquivo, múltiplas fontes)
// sem benefício real neste estágio. Se no futuro precisarmos de hot-reload
// de config ou múltiplos formatos (yaml/toml), reavaliar.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config agrega toda a configuração da aplicação (API e Worker compartilham
// esta struct para evitar duas fontes de verdade divergentes).
type Config struct {
	// Geral
	Env                string // "dev" | "prod"
	Port               string
	CORSAllowedOrigins []string

	// Banco de dados
	DatabaseURL string

	// Redis (compartilhado entre asynq e cache)
	RedisURL string

	// JWT (usado a partir da Fase 2, mas o contrato de env já é definido
	// agora para não quebrar o .env entre fases)
	JWTSecret        string
	JWTRefreshSecret string
	JWTAccessTTL     time.Duration
	JWTRefreshTTL    time.Duration

	// OAuth (Fase 2)
	GoogleOAuthID     string
	GoogleOAuthSecret string
	TwitchOAuthID     string
	TwitchOAuthSecret string
	OAuthRedirectURL  string

	// URL do frontend (Fase 3): para onde GET /auth/callback redireciona
	// depois do login social, com os tokens no fragmento da URL.
	FrontendURL string

	// Storage (MinIO em dev, compatível com S3 em prod via mesma interface)
	MinioEndpoint  string
	MinioAccessKey string
	MinioSecretKey string
	MinioBucket    string
	MinioUseSSL    bool

	// Regras de negócio
	MaxCorteDuracaoSegundos int
	WorkerConcurrency       int
	JobTimeout              time.Duration
	RateLimitCortesPorHora  int

	// Binários externos invocados via os/exec
	FFmpegPath       string
	YtDlpPath        string
	WhisperPath      string // binário do whisper.cpp (ex.: whisper-cli.exe)
	WhisperModel     string // nome do modelo (informativo/logs)
	WhisperModelPath string // caminho do arquivo do modelo (ex.: ggml-base.bin)

	// Marca d'água (Fase 4): se WatermarkPath estiver vazio, com_marca_dagua
	// é recusado na criação do corte (ver internal/handlers/cortes.go) em
	// vez de silenciosamente processar sem marca d'água.
	WatermarkPath    string
	WatermarkPosicao string // "top-left" | "top-right" | "bottom-left" | "bottom-right"

	// Limpeza periódica (Fase 4) — ver internal/services/limpeza.go
	RetencaoDiasClipes   int
	CleanupIntervalHours int

	// Porta HTTP do worker só para expor /health e /metrics (Fase 4) —
	// a API já expõe as suas próprias em cfg.Port.
	WorkerMetricsPort string
}

// Load lê o .env (se existir; em produção as env vars reais prevalecem) e
// monta a Config. Retorna erro se uma variável obrigatória estiver ausente,
// para falhar rápido no boot em vez de falhar de forma confusa depois.
func Load() (*Config, error) {
	_ = godotenv.Load() // ignorado propositalmente: em prod não haverá .env

	cfg := &Config{
		Env:                getEnvDefault("ENV", "dev"),
		Port:               getEnvDefault("PORT", "8080"),
		CORSAllowedOrigins: strings.Split(getEnvDefault("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000"), ","),

		DatabaseURL: os.Getenv("DATABASE_URL"),
		RedisURL:    getEnvDefault("REDIS_URL", "localhost:6379"),

		JWTSecret:        getEnvDefault("JWT_SECRET", ""),
		JWTRefreshSecret: getEnvDefault("JWT_REFRESH_SECRET", ""),

		GoogleOAuthID:     os.Getenv("GOOGLE_OAUTH_ID"),
		GoogleOAuthSecret: os.Getenv("GOOGLE_OAUTH_SECRET"),
		TwitchOAuthID:     os.Getenv("TWITCH_OAUTH_ID"),
		TwitchOAuthSecret: os.Getenv("TWITCH_OAUTH_SECRET"),
		OAuthRedirectURL:  getEnvDefault("OAUTH_REDIRECT_URL", "http://localhost:8080/auth/callback"),
		FrontendURL:       getEnvDefault("FRONTEND_URL", "http://localhost:5173"),

		MinioEndpoint:  getEnvDefault("MINIO_ENDPOINT", "localhost:9000"),
		MinioAccessKey: os.Getenv("MINIO_ACCESS_KEY"),
		MinioSecretKey: os.Getenv("MINIO_SECRET_KEY"),
		MinioBucket:    getEnvDefault("MINIO_BUCKET", "cortes-live"),

		FFmpegPath:       getEnvDefault("FFMPEG_PATH", "ffmpeg"),
		YtDlpPath:        getEnvDefault("YTDLP_PATH", "yt-dlp"),
		WhisperPath:      getEnvDefault("WHISPER_PATH", "whisper-cli"),
		WhisperModel:     getEnvDefault("WHISPER_MODEL", "base"),
		WhisperModelPath: os.Getenv("WHISPER_MODEL_PATH"),

		WatermarkPath:    os.Getenv("WATERMARK_PATH"),
		WatermarkPosicao: getEnvDefault("WATERMARK_POSICAO", "bottom-right"),

		WorkerMetricsPort: getEnvDefault("WORKER_METRICS_PORT", "9090"),
	}

	var err error
	if cfg.MinioUseSSL, err = strconv.ParseBool(getEnvDefault("MINIO_USE_SSL", "false")); err != nil {
		return nil, fmt.Errorf("config: MINIO_USE_SSL inválido: %w", err)
	}
	if cfg.MaxCorteDuracaoSegundos, err = strconv.Atoi(getEnvDefault("MAX_CORTE_DURACAO", "300")); err != nil {
		return nil, fmt.Errorf("config: MAX_CORTE_DURACAO inválido: %w", err)
	}
	if cfg.WorkerConcurrency, err = strconv.Atoi(getEnvDefault("WORKER_CONCURRENCY", "3")); err != nil {
		return nil, fmt.Errorf("config: WORKER_CONCURRENCY inválido: %w", err)
	}
	if cfg.RateLimitCortesPorHora, err = strconv.Atoi(getEnvDefault("RATE_LIMIT_CORTES_POR_HORA", "10")); err != nil {
		return nil, fmt.Errorf("config: RATE_LIMIT_CORTES_POR_HORA inválido: %w", err)
	}
	if cfg.RetencaoDiasClipes, err = strconv.Atoi(getEnvDefault("RETENCAO_DIAS_CLIPES", "30")); err != nil {
		return nil, fmt.Errorf("config: RETENCAO_DIAS_CLIPES inválido: %w", err)
	}
	if cfg.CleanupIntervalHours, err = strconv.Atoi(getEnvDefault("CLEANUP_INTERVAL_HOURS", "24")); err != nil {
		return nil, fmt.Errorf("config: CLEANUP_INTERVAL_HOURS inválido: %w", err)
	}
	jobTimeoutSec, err := strconv.Atoi(getEnvDefault("JOB_TIMEOUT_SECONDS", "600"))
	if err != nil {
		return nil, fmt.Errorf("config: JOB_TIMEOUT_SECONDS inválido: %w", err)
	}
	cfg.JobTimeout = time.Duration(jobTimeoutSec) * time.Second

	accessTTLMin, err := strconv.Atoi(getEnvDefault("JWT_ACCESS_TTL_MINUTES", "15"))
	if err != nil {
		return nil, fmt.Errorf("config: JWT_ACCESS_TTL_MINUTES inválido: %w", err)
	}
	cfg.JWTAccessTTL = time.Duration(accessTTLMin) * time.Minute

	refreshTTLHours, err := strconv.Atoi(getEnvDefault("JWT_REFRESH_TTL_HOURS", "168"))
	if err != nil {
		return nil, fmt.Errorf("config: JWT_REFRESH_TTL_HOURS inválido: %w", err)
	}
	cfg.JWTRefreshTTL = time.Duration(refreshTTLHours) * time.Hour

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("config: DATABASE_URL é obrigatória")
	}
	if cfg.MinioAccessKey == "" || cfg.MinioSecretKey == "" {
		return nil, fmt.Errorf("config: MINIO_ACCESS_KEY e MINIO_SECRET_KEY são obrigatórias")
	}
	if cfg.JWTSecret == "" || cfg.JWTRefreshSecret == "" {
		return nil, fmt.Errorf("config: JWT_SECRET e JWT_REFRESH_SECRET são obrigatórias (Fase 2: autenticação)")
	}

	return cfg, nil
}

func getEnvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
