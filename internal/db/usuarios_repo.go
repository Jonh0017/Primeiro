package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cortes-live/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UsuariosRepository struct {
	pool *pgxpool.Pool
}

func NewUsuariosRepository(pool *pgxpool.Pool) *UsuariosRepository {
	return &UsuariosRepository{pool: pool}
}

var usuarioColunas = `
	id, email, senha_hash, nome, provedor_oauth, avatar_url,
	plano, cota_mensal, cota_usada, cota_periodo_inicio, criado_em, atualizado_em`

func scanUsuario(row pgx.Row) (*models.Usuario, error) {
	var u models.Usuario
	err := row.Scan(
		&u.ID, &u.Email, &u.SenhaHash, &u.Nome, &u.ProvedorOAuth, &u.AvatarURL,
		&u.Plano, &u.CotaMensal, &u.CotaUsada, &u.CotaPeriodoInicio, &u.CriadoEm, &u.AtualizadoEm,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNaoEncontrado
		}
		return nil, err
	}
	return &u, nil
}

// Criar insere um novo usuário (cadastro por email/senha). Retorna
// ErrEmailJaCadastrado se o email já existir (constraint UNIQUE).
func (r *UsuariosRepository) Criar(ctx context.Context, u *models.Usuario) error {
	const q = `
		INSERT INTO usuarios (id, email, senha_hash, nome, provedor_oauth, avatar_url, plano, cota_mensal)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING cota_usada, criado_em, atualizado_em`

	err := r.pool.QueryRow(ctx, q,
		u.ID, u.Email, u.SenhaHash, u.Nome, u.ProvedorOAuth, u.AvatarURL, u.Plano, u.CotaMensal,
	).Scan(&u.CotaUsada, &u.CriadoEm, &u.AtualizadoEm)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return ErrEmailJaCadastrado
		}
		return fmt.Errorf("db: criar usuário: %w", err)
	}
	return nil
}

func (r *UsuariosRepository) BuscarPorEmail(ctx context.Context, email string) (*models.Usuario, error) {
	q := fmt.Sprintf(`SELECT %s FROM usuarios WHERE email = $1`, usuarioColunas)
	u, err := scanUsuario(r.pool.QueryRow(ctx, q, email))
	if err != nil {
		return nil, fmt.Errorf("db: buscar usuário por email: %w", err)
	}
	return u, nil
}

func (r *UsuariosRepository) BuscarPorID(ctx context.Context, id uuid.UUID) (*models.Usuario, error) {
	q := fmt.Sprintf(`SELECT %s FROM usuarios WHERE id = $1`, usuarioColunas)
	u, err := scanUsuario(r.pool.QueryRow(ctx, q, id))
	if err != nil {
		return nil, fmt.Errorf("db: buscar usuário por id: %w", err)
	}
	return u, nil
}

// BuscarOuCriarPorOAuth implementa o login social: se já existe um usuário
// com este email, atualiza provedor_oauth/avatar e faz login nele
// (permitindo que a mesma pessoa entre por senha OU OAuth); caso
// contrário, cria um novo usuário sem senha (SenhaHash nil — login por
// senha fica indisponível até ela definir uma, fora do escopo da Fase 2).
func (r *UsuariosRepository) BuscarOuCriarPorOAuth(ctx context.Context, email, nome, avatarURL, provedor string) (*models.Usuario, error) {
	existente, err := r.BuscarPorEmail(ctx, email)
	if err == nil {
		if _, err := r.pool.Exec(ctx, `UPDATE usuarios SET provedor_oauth = $2, avatar_url = $3, atualizado_em = now() WHERE id = $1`,
			existente.ID, provedor, avatarURL); err != nil {
			return nil, fmt.Errorf("db: atualizar usuário oauth: %w", err)
		}
		return r.BuscarPorID(ctx, existente.ID)
	}
	if !errors.Is(err, ErrNaoEncontrado) {
		return nil, err
	}

	novo := &models.Usuario{
		ID:            uuid.New(),
		Email:         email,
		Nome:          nome,
		ProvedorOAuth: &provedor,
		AvatarURL:     &avatarURL,
		Plano:         models.PlanoFree,
		CotaMensal:    20,
	}
	if err := r.Criar(ctx, novo); err != nil {
		return nil, err
	}
	return novo, nil
}

// IncrementarCotaUsada é chamado a cada corte criado com sucesso (ver
// internal/handlers/cortes.go).
func (r *UsuariosRepository) IncrementarCotaUsada(ctx context.Context, id uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `UPDATE usuarios SET cota_usada = cota_usada + 1, atualizado_em = now() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("db: incrementar cota usada: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// ResetarCotasVencidas zera cota_usada e avança cota_periodo_inicio para
// todo usuário cujo período vigente começou antes do mês de `hoje` —
// chamado pela limpeza periódica (Fase 4). Retorna quantos usuários foram
// afetados, só para log.
func (r *UsuariosRepository) ResetarCotasVencidas(ctx context.Context, hoje time.Time) (int64, error) {
	inicioMesAtual := time.Date(hoje.Year(), hoje.Month(), 1, 0, 0, 0, 0, hoje.UTC().Location())
	const q = `
		UPDATE usuarios
		SET cota_usada = 0, cota_periodo_inicio = $1, atualizado_em = now()
		WHERE cota_periodo_inicio < $1`
	ct, err := r.pool.Exec(ctx, q, inicioMesAtual)
	if err != nil {
		return 0, fmt.Errorf("db: resetar cotas vencidas: %w", err)
	}
	return ct.RowsAffected(), nil
}

// AtualizarPlano troca o plano do usuário e sua cota mensal — usado pelo
// endpoint de billing (ver internal/handlers/billing.go). Não mexe em
// cota_usada: o usuário não perde o que já consumiu no período vigente ao
// fazer upgrade no meio do mês.
func (r *UsuariosRepository) AtualizarPlano(ctx context.Context, id uuid.UUID, plano models.Plano, cotaMensal int) error {
	ct, err := r.pool.Exec(ctx,
		`UPDATE usuarios SET plano = $2, cota_mensal = $3, atualizado_em = now() WHERE id = $1`,
		id, plano, cotaMensal)
	if err != nil {
		return fmt.Errorf("db: atualizar plano: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNaoEncontrado
	}
	return nil
}
