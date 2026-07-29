// Package db contém a conexão com o PostgreSQL e os repositórios.
//
// Decisão: pgx puro (pgxpool) em vez de sqlc.
// sqlc é excelente quando o schema já está relativamente estável e a equipe
// quer queries 100% tipadas geradas a partir de SQL. Mas ele introduz um
// passo extra de geração de código (binário `sqlc` + `sqlc generate` no
// pipeline de build) e, no ambiente atual (Windows nativo, sem Docker, sem
// Postgres necessariamente no ar durante o desenvolvimento), isso é atrito
// que atrasa o boot do projeto. pgx puro com repositórios explícitos:
//   - roda com o toolchain Go padrão, sem geração de código;
//   - é fácil de testar com testcontainers (Fase de testes de integração);
//   - dá controle direto sobre queries com CTE/joins que faremos a partir
//     da Fase 2 (cotas, histórico paginado).
//
// Se o número de queries crescer muito e a duplicação de scan/bind ficar
// cara de manter, migrar para sqlc é uma reavaliação legítima — mas não é
// a escolha certa para o MVP.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool cria o pool de conexões pgx e valida conectividade com um Ping,
// para falhar rápido no boot da API/worker em vez de só na primeira query.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("db: DATABASE_URL inválida: %w", err)
	}
	poolCfg.MaxConns = 10
	poolCfg.MaxConnLifetime = time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("db: falha ao criar pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: falha ao conectar (ping): %w", err)
	}

	return pool, nil
}
