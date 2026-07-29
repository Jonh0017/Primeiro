package db

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LogsRepository registra o histórico de etapas do pipeline de
// processamento (tabela de auditoria `logs_processamento`).
type LogsRepository struct {
	pool *pgxpool.Pool
}

func NewLogsRepository(pool *pgxpool.Pool) *LogsRepository {
	return &LogsRepository{pool: pool}
}

// Registrar grava uma linha de auditoria. Erros aqui são logados pelo
// chamador mas nunca devem interromper o pipeline principal — auditoria é
// best-effort, não pode derrubar o corte do usuário.
func (r *LogsRepository) Registrar(ctx context.Context, corteID uuid.UUID, etapa, status, detalhe string) error {
	const q = `
		INSERT INTO logs_processamento (id, corte_id, etapa, status, detalhe, "timestamp")
		VALUES ($1, $2, $3, $4, $5, now())`
	if _, err := r.pool.Exec(ctx, q, uuid.New(), corteID, etapa, status, detalhe); err != nil {
		return fmt.Errorf("db: registrar log de processamento: %w", err)
	}
	return nil
}
