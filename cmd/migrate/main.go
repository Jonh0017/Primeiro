// cmd/migrate aplica/reverte migrations do PostgreSQL.
//
// Decisão: em vez de exigir a instalação do binário `migrate` (CLI oficial
// do golang-migrate, que no Windows nativo sem Docker/choco é mais um
// binário para baixar e colocar no PATH manualmente), embutimos a
// biblioteca golang-migrate/migrate/v4 num comando Go próprio. Assim
// `go run ./cmd/migrate up` funciona com o toolchain que já está instalado.
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"cortes-live/internal/config"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	if len(os.Args) < 2 {
		logger.Error("uso: migrate <up|down|version> [steps]")
		os.Exit(1)
	}
	cmd := os.Args[1]

	cfg, err := config.Load()
	if err != nil {
		logger.Error("falha ao carregar config", "erro", err)
		os.Exit(1)
	}

	migrationsPath := os.Getenv("MIGRATIONS_PATH")
	if migrationsPath == "" {
		migrationsPath = "migrations"
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		logger.Error("falha ao conectar no banco", "erro", err)
		os.Exit(1)
	}
	defer db.Close()

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		logger.Error("falha ao criar driver de migration", "erro", err)
		os.Exit(1)
	}

	m, err := migrate.NewWithDatabaseInstance("file://"+migrationsPath, "postgres", driver)
	if err != nil {
		logger.Error("falha ao inicializar migrate", "erro", err)
		os.Exit(1)
	}

	switch cmd {
	case "up":
		err = m.Up()
	case "down":
		err = m.Down()
	case "version":
		v, dirty, verr := m.Version()
		if verr != nil {
			logger.Error("falha ao obter versão", "erro", verr)
			os.Exit(1)
		}
		fmt.Printf("versão atual: %d (dirty=%v)\n", v, dirty)
		return
	default:
		logger.Error("comando desconhecido", "comando", cmd, "esperado", "up|down|version")
		os.Exit(1)
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		logger.Error("falha ao rodar migration", "comando", cmd, "erro", err)
		os.Exit(1)
	}

	logger.Info("migration concluída", "comando", cmd)
}
