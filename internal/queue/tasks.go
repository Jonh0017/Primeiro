// Package queue define as tasks assíncronas processadas via Redis + asynq.
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// TypeProcessarCorte é o nome da task enfileirada pela API e consumida
// pelo worker para rodar o pipeline completo de um corte.
const TypeProcessarCorte = "corte:processar"

// PayloadProcessarCorte carrega só o ID do corte — todo o resto do estado
// (URL, início/fim, formato, opções) já está persistido no Postgres, então
// o worker relê do banco em vez de confiar em dados desatualizados que
// viajariam na fila.
type PayloadProcessarCorte struct {
	CorteID string `json:"corte_id"`
}

// Client enfileira tasks. Usado pela API (cmd/api); o worker (cmd/worker)
// usa asynq.Server + Mux diretamente, não este Client.
type Client struct {
	asynqClient *asynq.Client
}

func NewClient(redisAddr string) *Client {
	return &Client{asynqClient: asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr})}
}

func (c *Client) Close() error {
	return c.asynqClient.Close()
}

// EnfileirarProcessarCorte publica a task de processamento. MaxRetry(3) com
// backoff exponencial (padrão do asynq) cobre falhas transitórias (rede,
// yt-dlp temporariamente indisponível); Timeout garante que um job travado
// não ocupe um worker indefinidamente.
func (c *Client) EnfileirarProcessarCorte(ctx context.Context, corteID uuid.UUID, jobTimeout time.Duration) error {
	payload, err := json.Marshal(PayloadProcessarCorte{CorteID: corteID.String()})
	if err != nil {
		return fmt.Errorf("queue: falha ao serializar payload: %w", err)
	}

	task := asynq.NewTask(TypeProcessarCorte, payload)
	_, err = c.asynqClient.EnqueueContext(ctx, task,
		asynq.MaxRetry(3),
		asynq.Timeout(jobTimeout),
		asynq.Queue("default"),
	)
	if err != nil {
		return fmt.Errorf("queue: falha ao enfileirar corte %s: %w", corteID, err)
	}
	return nil
}
