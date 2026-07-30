//go:build integration

// Teste de integração real contra um PostgreSQL efêmero via testcontainers-go.
//
// Não roda em `go test ./...` normal (por isso a build tag "integration") —
// exige Docker, que não faz parte do fluxo de desenvolvimento nativo no
// Windows usado neste projeto. Use em CI ou em uma máquina com Docker:
//
//	go test -tags=integration ./internal/db/...
package db_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"cortes-live/internal/db"
	"cortes-live/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestCortesRepository_Integracao(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := postgres.Run(ctx, "postgres:15-alpine",
		postgres.WithDatabase("cortes_live_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := db.NewPool(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	aplicarMigrationInicial(t, ctx, pool)

	usuarioID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	cortesRepo := db.NewCortesRepository(pool)

	corte := &models.Corte{
		ID:              uuid.New(),
		UsuarioID:       usuarioID,
		VideoURL:        "https://www.youtube.com/watch?v=abc123",
		Plataforma:      models.PlataformaYouTube,
		TituloOriginal:  "Live de teste",
		InicioSegundos:  10,
		FimSegundos:     70,
		DuracaoSegundos: 60,
		Formato:         models.FormatoVertical,
		Status:          models.StatusPendente,
	}

	require.NoError(t, cortesRepo.Criar(ctx, corte))

	// Idempotência: mesmo usuário/vídeo/trecho/formato enquanto ativo deve falhar.
	duplicado := *corte
	duplicado.ID = uuid.New()
	err = cortesRepo.Criar(ctx, &duplicado)
	require.ErrorIs(t, err, db.ErrDuplicado)

	encontrado, err := cortesRepo.BuscarPorID(ctx, corte.ID, usuarioID)
	require.NoError(t, err)
	require.Equal(t, corte.VideoURL, encontrado.VideoURL)
	require.Equal(t, models.StatusPendente, encontrado.Status)

	require.NoError(t, cortesRepo.AtualizarStatus(ctx, corte.ID, models.StatusProcessando, 42, nil))
	require.NoError(t, cortesRepo.AtualizarResultado(ctx, corte.ID, "cortes/x/video.mp4", "cortes/x/thumb.jpg", nil, 1024, 5000))

	concluido, err := cortesRepo.BuscarPorID(ctx, corte.ID, usuarioID)
	require.NoError(t, err)
	require.Equal(t, models.StatusConcluido, concluido.Status)
	require.Equal(t, 100, concluido.Progresso)
	require.NotNil(t, concluido.URLVideoFinal)

	resultado, err := cortesRepo.Listar(ctx, usuarioID, nil, 10, 0)
	require.NoError(t, err)
	require.Equal(t, 1, resultado.Total)

	require.NoError(t, cortesRepo.Deletar(ctx, corte.ID, usuarioID))
	_, err = cortesRepo.BuscarPorID(ctx, corte.ID, usuarioID)
	require.ErrorIs(t, err, db.ErrNaoEncontrado)
}

// TestFase4_Integracao cobre os repositórios adicionados na Fase 4: reset
// de cota vencida, listagem/remoção de clipes expirados e troca de plano.
func TestFase4_Integracao(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := postgres.Run(ctx, "postgres:15-alpine",
		postgres.WithDatabase("cortes_live_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := db.NewPool(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	aplicarMigrationInicial(t, ctx, pool)

	usuariosRepo := db.NewUsuariosRepository(pool)
	cortesRepo := db.NewCortesRepository(pool)
	usuarioID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	// Força o período de cota do usuário seed para o mês passado, para que
	// o reset o pegue.
	mesPassado := time.Now().AddDate(0, -1, 0)
	_, err = pool.Exec(ctx, `UPDATE usuarios SET cota_usada = 5, cota_periodo_inicio = $2 WHERE id = $1`, usuarioID, mesPassado)
	require.NoError(t, err)

	afetados, err := usuariosRepo.ResetarCotasVencidas(ctx, time.Now())
	require.NoError(t, err)
	require.Equal(t, int64(1), afetados)

	usuario, err := usuariosRepo.BuscarPorID(ctx, usuarioID)
	require.NoError(t, err)
	require.Equal(t, 0, usuario.CotaUsada)

	require.NoError(t, usuariosRepo.AtualizarPlano(ctx, usuarioID, models.PlanoPro, 200))
	usuario, err = usuariosRepo.BuscarPorID(ctx, usuarioID)
	require.NoError(t, err)
	require.Equal(t, models.PlanoPro, usuario.Plano)
	require.Equal(t, 200, usuario.CotaMensal)

	// Clipe "antigo": criado_em forçado para 60 dias atrás, direto via SQL
	// (criado_em tem DEFAULT now(), não dá pra passar pelo Criar()).
	corteAntigo := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO cortes (id, usuario_id, video_url, plataforma, inicio_segundos, fim_segundos, duracao_segundos, formato, status, criado_em)
		VALUES ($1, $2, 'https://www.youtube.com/watch?v=old', 'youtube', 0, 30, 30, 'horizontal', 'concluido', now() - interval '60 days')`,
		corteAntigo, usuarioID)
	require.NoError(t, err)

	expirados, err := cortesRepo.ListarExpirados(ctx, time.Now().Add(-30*24*time.Hour))
	require.NoError(t, err)
	require.Len(t, expirados, 1)
	require.Equal(t, corteAntigo, expirados[0].ID)

	require.NoError(t, cortesRepo.DeletarComoSistema(ctx, corteAntigo))
	expirados, err = cortesRepo.ListarExpirados(ctx, time.Now().Add(-30*24*time.Hour))
	require.NoError(t, err)
	require.Empty(t, expirados)
}

// aplicarMigrationInicial roda todos os *.up.sql em migrations/, em ordem,
// diretamente contra o container. Evita depender do binário
// `migrate`/golang-migrate dentro do teste — o objetivo aqui é validar os
// repositórios contra um Postgres real com o schema completo, não testar
// a ferramenta de migration em si.
func aplicarMigrationInicial(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	diretorio := filepath.Join("..", "..", "migrations")
	arquivos, err := filepath.Glob(filepath.Join(diretorio, "*.up.sql"))
	require.NoError(t, err)
	sort.Strings(arquivos)
	require.NotEmpty(t, arquivos)

	for _, caminho := range arquivos {
		sql, err := os.ReadFile(caminho)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(sql))
		require.NoErrorf(t, err, "aplicando %s", filepath.Base(caminho))
	}
}
