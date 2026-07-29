package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RefreshTokensRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokensRepository(pool *pgxpool.Pool) *RefreshTokensRepository {
	return &RefreshTokensRepository{pool: pool}
}

// Criar persiste a hash do refresh token (nunca o token em texto puro).
func (r *RefreshTokensRepository) Criar(ctx context.Context, usuarioID uuid.UUID, tokenHash string, expiraEm time.Time) error {
	const q = `INSERT INTO refresh_tokens (id, usuario_id, token_hash, expira_em) VALUES ($1, $2, $3, $4)`
	if _, err := r.pool.Exec(ctx, q, uuid.New(), usuarioID, tokenHash, expiraEm); err != nil {
		return fmt.Errorf("db: criar refresh token: %w", err)
	}
	return nil
}

// UsuarioIDValido retorna o usuário dono de um refresh token, desde que
// ele exista, não tenha expirado e não tenha sido revogado. Usado tanto em
// POST /auth/refresh quanto POST /auth/logout.
func (r *RefreshTokensRepository) UsuarioIDValido(ctx context.Context, tokenHash string) (uuid.UUID, error) {
	const q = `
		SELECT usuario_id FROM refresh_tokens
		WHERE token_hash = $1 AND revogado_em IS NULL AND expira_em > now()`

	var usuarioID uuid.UUID
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(&usuarioID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNaoEncontrado
		}
		return uuid.Nil, fmt.Errorf("db: validar refresh token: %w", err)
	}
	return usuarioID, nil
}

// Revogar marca o token como revogado — usado tanto no logout quanto na
// rotação (o refresh antigo é revogado assim que um novo é emitido, para
// que um token de refresh roubado só possa ser usado uma vez).
func (r *RefreshTokensRepository) Revogar(ctx context.Context, tokenHash string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE refresh_tokens SET revogado_em = now() WHERE token_hash = $1 AND revogado_em IS NULL`, tokenHash); err != nil {
		return fmt.Errorf("db: revogar refresh token: %w", err)
	}
	return nil
}
