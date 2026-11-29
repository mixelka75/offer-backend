package offer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"offer-backend/db/migrations"
	"sort"
)

type DB struct{ Pool *pgxpool.Pool }

func Open(ctx context.Context, url string) (*DB, error) {
	config, e := pgxpool.ParseConfig(url)
	if e != nil {
		return nil, e
	}
	config.ConnConfig.RuntimeParams["timezone"] = "UTC"
	config.MaxConns = 16
	p, e := pgxpool.NewWithConfig(ctx, config)
	if e != nil {
		return nil, e
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, e
	}
	return &DB{p}, nil
}
func (d *DB) Migrate(ctx context.Context) error {
	tx, e := d.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(762831)"); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations(name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())"); e != nil {
		return e
	}
	entries, e := migrations.Files.ReadDir(".")
	if e != nil {
		return e
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		content, e := migrations.Files.ReadFile(name)
		if e != nil {
			return e
		}
		digest := hash(string(content))
		var previous string
		e = tx.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE name=$1", name).Scan(&previous)
		if e == nil {
			if previous != digest {
				return fmt.Errorf("migration %s changed after application", name)
			}
			continue
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if _, e = tx.Exec(ctx, string(content)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO schema_migrations(name,checksum) VALUES($1,$2)", name, digest); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

func ID() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

var ErrConflict = errors.New("Данные обновились. Обновите экран; ваш черновик сохранён.")

func (d *DB) State(ctx context.Context, uid string) (State, error) {
	var b []byte
	var rev int
	e := d.Pool.QueryRow(ctx, "SELECT state,revision FROM users WHERE id=$1", uid).Scan(&b, &rev)
	if e != nil {
		return State{}, e
	}
	var s State
	e = json.Unmarshal(b, &s)
	s.Revision = rev
	return s, e
}
func saveTx(ctx context.Context, tx pgx.Tx, uid string, s State) error {
	rev := s.Revision
	s.Revision++
	tag, e := tx.Exec(ctx, "UPDATE users SET state=$1,revision=revision+1 WHERE id=$2 AND revision=$3", bytesOf(s), uid, rev)
	if e == nil && tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return e
}
func (d *DB) Change(ctx context.Context, uid string, rev int, fn func(*State) error) (State, error) {
	tx, e := d.Pool.Begin(ctx)
	if e != nil {
		return State{}, e
	}
	defer tx.Rollback(ctx)
	var b []byte
	var current int
	if e = tx.QueryRow(ctx, "SELECT state,revision FROM users WHERE id=$1 FOR UPDATE", uid).Scan(&b, &current); e != nil {
		return State{}, e
	}
	if current != rev {
		return State{}, ErrConflict
	}
	var s State
	if e = json.Unmarshal(b, &s); e != nil {
		return s, e
	}
	s.Revision = current
	var pending int
	if e = tx.QueryRow(ctx, "SELECT count(*) FROM ai_requests WHERE user_id=$1 AND status='pending'", uid).Scan(&pending); e != nil {
		return s, e
	}
	if pending > 0 {
		return s, apiError(409, "Дождитесь текущего ответа ИИ")
	}
	if e = fn(&s); e != nil {
		return s, e
	}
	if e = saveTx(ctx, tx, uid, s); e != nil {
		return s, e
	}
	s.Revision++
	return s, tx.Commit(ctx)
}
func (d *DB) AuthLimit(ctx context.Context, key string, limit int) bool {
	var n int
	e := d.Pool.QueryRow(ctx, `INSERT INTO auth_attempts(bucket,hits,window_start) VALUES($1,1,now()) ON CONFLICT(bucket) DO UPDATE SET hits=CASE WHEN auth_attempts.window_start<now()-interval '15 minutes' THEN 1 ELSE auth_attempts.hits+1 END,window_start=CASE WHEN auth_attempts.window_start<now()-interval '15 minutes' THEN now() ELSE auth_attempts.window_start END RETURNING hits`, hash(key)).Scan(&n)
	return e == nil && n <= limit
}
func apiError(code int, msg string) error { return &HTTPError{code, msg} }

type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%s", e.Message) }
