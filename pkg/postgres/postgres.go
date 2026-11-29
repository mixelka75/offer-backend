// Package postgres открывает пул sqlx поверх драйвера pgx и применяет встроенные миграции.
package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

// Ключ advisory-блокировки, чтобы несколько экземпляров API не применяли миграции одновременно.
const migrationLockKey = 762831

type Config struct {
	DSN      string `validate:"required"`
	MaxConns int    `validate:"gte=1"`
}

func Open(ctx context.Context, cfg Config) (db *sqlx.DB, err error) {
	connConfig, err := pgx.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("postgres.Open.ParseConfig: %w", err)
	}

	connConfig.RuntimeParams["timezone"] = "UTC"

	db = sqlx.NewDb(stdlib.OpenDB(*connConfig), "pgx")
	db.SetMaxOpenConns(cfg.MaxConns)

	if err = db.PingContext(ctx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("postgres.Open.Ping: %w", err)
	}

	return db, nil
}

// Rollback откатывает транзакцию в defer и логирует ошибку, если транзакция ещё не завершена.
func Rollback(tx *sqlx.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Error("postgres.Rollback", slog.Any("error", err))
	}
}

// Migrate применяет *.sql из files по имени. Изменённая после применения миграция — ошибка.
func Migrate(ctx context.Context, db *sqlx.DB, files fs.FS) (err error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres.Migrate.Begin: %w", err)
	}
	defer Rollback(tx)

	if _, err = tx.ExecContext(ctx, querySelectMigrationLock, migrationLockKey); err != nil {
		return fmt.Errorf("postgres.Migrate.Lock: %w", err)
	}

	if _, err = tx.ExecContext(ctx, queryCreateMigrationsTable); err != nil {
		return fmt.Errorf("postgres.Migrate.CreateTable: %w", err)
	}

	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return fmt.Errorf("postgres.Migrate.Glob: %w", err)
	}

	sort.Strings(names)

	for _, name := range names {
		if err = applyMigration(ctx, tx, files, name); err != nil {
			return err
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("postgres.Migrate.Commit: %w", err)
	}

	return nil
}

func applyMigration(ctx context.Context, tx *sqlx.Tx, files fs.FS, name string) (err error) {
	content, err := fs.ReadFile(files, name)
	if err != nil {
		return fmt.Errorf("postgres.applyMigration.ReadFile(name: %s): %w", name, err)
	}

	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])

	var previous string

	err = tx.GetContext(ctx, &previous, querySelectMigrationChecksum, name)
	if err == nil {
		if previous != digest {
			return fmt.Errorf("postgres.applyMigration: migration %s changed after application", name)
		}

		return nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("postgres.applyMigration.SelectChecksum(name: %s): %w", name, err)
	}

	if _, err = tx.ExecContext(ctx, string(content)); err != nil {
		return fmt.Errorf("postgres.applyMigration.Exec(name: %s): %w", name, err)
	}

	if _, err = tx.ExecContext(ctx, queryInsertMigration, name, digest); err != nil {
		return fmt.Errorf("postgres.applyMigration.Insert(name: %s): %w", name, err)
	}

	return nil
}

const (
	querySelectMigrationLock   = `select pg_advisory_xact_lock($1)`
	queryCreateMigrationsTable = `create table if not exists schema_migrations
(
    name       text primary key,
    checksum   text        not null,
    applied_at timestamptz not null default now()
)`
	querySelectMigrationChecksum = `select checksum from schema_migrations where name = $1`
	queryInsertMigration         = `insert into schema_migrations (name, checksum) values ($1, $2)`
)
