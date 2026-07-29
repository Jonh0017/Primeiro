package db

import (
	"context"
	"errors"
	"fmt"

	"cortes-live/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgUniqueViolation = "23505"

// CortesRepository encapsula todo acesso SQL à tabela `cortes`.
type CortesRepository struct {
	pool *pgxpool.Pool
}

func NewCortesRepository(pool *pgxpool.Pool) *CortesRepository {
	return &CortesRepository{pool: pool}
}

// Criar insere um novo corte com status "pendente". Retorna ErrDuplicado se
// já existir um corte idêntico ativo (ver índice único parcial na migration),
// implementando a regra de idempotência sem precisar de um SELECT prévio
// sujeito a race condition.
func (r *CortesRepository) Criar(ctx context.Context, c *models.Corte) error {
	const q = `
		INSERT INTO cortes (
			id, usuario_id, video_url, plataforma, titulo_original,
			inicio_segundos, fim_segundos, duracao_segundos, formato,
			com_legenda, com_marca_dagua, status, progresso
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING criado_em, atualizado_em`

	err := r.pool.QueryRow(ctx, q,
		c.ID, c.UsuarioID, c.VideoURL, c.Plataforma, c.TituloOriginal,
		c.InicioSegundos, c.FimSegundos, c.DuracaoSegundos, c.Formato,
		c.ComLegenda, c.ComMarcaDagua, c.Status, c.Progresso,
	).Scan(&c.CriadoEm, &c.AtualizadoEm)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return ErrDuplicado
		}
		return fmt.Errorf("db: criar corte: %w", err)
	}
	return nil
}

var corteColunas = `
	id, usuario_id, video_url, plataforma, titulo_original,
	inicio_segundos, fim_segundos, duracao_segundos, formato,
	com_legenda, com_marca_dagua, status, progresso, mensagem_erro,
	url_video_final, url_thumbnail, tamanho_bytes, tempo_processamento_ms,
	criado_em, atualizado_em, concluido_em`

func scanCorte(row pgx.Row) (*models.Corte, error) {
	var c models.Corte
	err := row.Scan(
		&c.ID, &c.UsuarioID, &c.VideoURL, &c.Plataforma, &c.TituloOriginal,
		&c.InicioSegundos, &c.FimSegundos, &c.DuracaoSegundos, &c.Formato,
		&c.ComLegenda, &c.ComMarcaDagua, &c.Status, &c.Progresso, &c.MensagemErro,
		&c.URLVideoFinal, &c.URLThumbnail, &c.TamanhoBytes, &c.TempoProcessamentoMs,
		&c.CriadoEm, &c.AtualizadoEm, &c.ConcluidoEm,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNaoEncontrado
		}
		return nil, err
	}
	return &c, nil
}

// BuscarPorID retorna o corte, restrito ao dono (usuarioID), para não
// vazar jobs de outros usuários mesmo antes do middleware de auth (Fase 2)
// existir — o padrão de "sempre filtrar por dono" já fica correto agora.
func (r *CortesRepository) BuscarPorID(ctx context.Context, id, usuarioID uuid.UUID) (*models.Corte, error) {
	q := fmt.Sprintf(`SELECT %s FROM cortes WHERE id = $1 AND usuario_id = $2`, corteColunas)
	c, err := scanCorte(r.pool.QueryRow(ctx, q, id, usuarioID))
	if err != nil {
		return nil, fmt.Errorf("db: buscar corte: %w", err)
	}
	return c, nil
}

// BuscarPorIDInterno busca sem filtrar por dono. Uso exclusivo do worker
// (internal/queue), que só recebe o ID do corte via payload da própria
// fila que ele mesmo enfileirou — nunca a partir de input HTTP direto do
// usuário, então dispensar o filtro de propriedade aqui é seguro. Handlers
// HTTP devem sempre usar BuscarPorID.
func (r *CortesRepository) BuscarPorIDInterno(ctx context.Context, id uuid.UUID) (*models.Corte, error) {
	q := fmt.Sprintf(`SELECT %s FROM cortes WHERE id = $1`, corteColunas)
	c, err := scanCorte(r.pool.QueryRow(ctx, q, id))
	if err != nil {
		return nil, fmt.Errorf("db: buscar corte (interno): %w", err)
	}
	return c, nil
}

// ListarResultado agrega os itens da página e o total (para paginação no frontend).
type ListarResultado struct {
	Itens []models.Corte
	Total int
}

// Listar retorna os cortes do usuário, opcionalmente filtrados por status,
// em ordem decrescente de criação (mais recentes primeiro).
func (r *CortesRepository) Listar(ctx context.Context, usuarioID uuid.UUID, status *models.StatusCorte, limit, offset int) (*ListarResultado, error) {
	args := []any{usuarioID}
	filtroStatus := ""
	if status != nil {
		args = append(args, *status)
		filtroStatus = fmt.Sprintf(" AND status = $%d", len(args))
	}

	var total int
	qCount := `SELECT count(*) FROM cortes WHERE usuario_id = $1` + filtroStatus
	if err := r.pool.QueryRow(ctx, qCount, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("db: contar cortes: %w", err)
	}

	args = append(args, limit, offset)
	q := fmt.Sprintf(`SELECT %s FROM cortes WHERE usuario_id = $1%s ORDER BY criado_em DESC LIMIT $%d OFFSET $%d`,
		corteColunas, filtroStatus, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("db: listar cortes: %w", err)
	}
	defer rows.Close()

	itens := make([]models.Corte, 0, limit)
	for rows.Next() {
		c, err := scanCorte(rows)
		if err != nil {
			return nil, fmt.Errorf("db: escanear corte: %w", err)
		}
		itens = append(itens, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: iterar cortes: %w", err)
	}

	return &ListarResultado{Itens: itens, Total: total}, nil
}

// AtualizarStatus é usado pelo worker para reportar progresso durante o
// pipeline (pendente -> processando -> concluido/erro).
func (r *CortesRepository) AtualizarStatus(ctx context.Context, id uuid.UUID, status models.StatusCorte, progresso int, mensagemErro *string) error {
	const q = `
		UPDATE cortes
		SET status = $2, progresso = $3, mensagem_erro = $4, atualizado_em = now()
		WHERE id = $1`
	ct, err := r.pool.Exec(ctx, q, id, status, progresso, mensagemErro)
	if err != nil {
		return fmt.Errorf("db: atualizar status do corte: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// AtualizarResultado marca o corte como concluído com os artefatos finais.
func (r *CortesRepository) AtualizarResultado(ctx context.Context, id uuid.UUID, urlVideo, urlThumbnail string, tamanhoBytes, tempoProcessamentoMs int64) error {
	const q = `
		UPDATE cortes
		SET status = $2, progresso = 100, url_video_final = $3, url_thumbnail = $4,
		    tamanho_bytes = $5, tempo_processamento_ms = $6, concluido_em = now(), atualizado_em = now()
		WHERE id = $1`
	ct, err := r.pool.Exec(ctx, q, id, models.StatusConcluido, urlVideo, urlThumbnail, tamanhoBytes, tempoProcessamentoMs)
	if err != nil {
		return fmt.Errorf("db: atualizar resultado do corte: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// Deletar remove o corte do usuário. Não apaga os arquivos no storage —
// isso é responsabilidade do handler, que chama o storage.Service antes de
// (ou depois de) chamar este método, mantendo a camada de DB livre de I/O
// externo.
func (r *CortesRepository) Deletar(ctx context.Context, id, usuarioID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM cortes WHERE id = $1 AND usuario_id = $2`, id, usuarioID)
	if err != nil {
		return fmt.Errorf("db: deletar corte: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNaoEncontrado
	}
	return nil
}
