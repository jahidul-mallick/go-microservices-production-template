package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// advisoryLockKey serializes migrations across concurrently-booting replicas so
// two pods never race to apply the same migration. Any stable constant works.
const advisoryLockKey int64 = 0x6D6967726174 // "migrat"

type migration struct {
	version int64
	name    string
	upSQL   string
	downSQL string
}

// Migrate applies every not-yet-applied "*.up.sql" file from fsys (under dir),
// in ascending version order, each in its own transaction. Migration files are
// named like "0001_create_users.up.sql" / "0001_create_users.down.sql".
//
// It is safe to call on every boot: applied migrations are recorded in
// schema_migrations and skipped, and a Postgres advisory lock prevents races.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, dir string) error {
	migrations, err := loadMigrations(fsys, dir)
	if err != nil {
		return err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, advisoryLockKey); err != nil {
		return fmt.Errorf("acquire advisory lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, advisoryLockKey) }()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    BIGINT PRIMARY KEY,
			name       TEXT NOT NULL,
			checksum   TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	applied := map[int64]bool{}
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("read applied migrations: %w", err)
	}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.Exec(ctx, m.upSQL); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO schema_migrations (version, name, checksum) VALUES ($1,$2,$3)`,
			m.version, m.name, checksum(m.upSQL),
		); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

// Rollback reverts the most recently applied migration using its down script.
func Rollback(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, dir string) error {
	migrations, err := loadMigrations(fsys, dir)
	if err != nil {
		return err
	}
	byVersion := map[int64]migration{}
	for _, m := range migrations {
		byVersion[m.version] = m
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()

	var latest int64
	if err := conn.QueryRow(ctx,
		`SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&latest); err != nil {
		return fmt.Errorf("no applied migration to roll back: %w", err)
	}
	m, ok := byVersion[latest]
	if !ok || strings.TrimSpace(m.downSQL) == "" {
		return fmt.Errorf("no down migration for version %d", latest)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, m.downSQL); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("rollback %d (%s): %w", m.version, m.name, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, latest); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func loadMigrations(fsys fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir %q: %w", dir, err)
	}

	byVersion := map[int64]*migration{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		version, base, isUp, err := parseMigrationName(name)
		if err != nil {
			return nil, err
		}
		content, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		m := byVersion[version]
		if m == nil {
			m = &migration{version: version, name: base}
			byVersion[version] = m
		}
		if isUp {
			m.upSQL = string(content)
		} else {
			m.downSQL = string(content)
		}
	}

	out := make([]migration, 0, len(byVersion))
	for _, m := range byVersion {
		if strings.TrimSpace(m.upSQL) == "" {
			return nil, fmt.Errorf("migration %d (%s) has no up script", m.version, m.name)
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// parseMigrationName parses "0001_create_users.up.sql" → (1, "create_users", true).
func parseMigrationName(name string) (version int64, base string, isUp bool, err error) {
	switch {
	case strings.HasSuffix(name, ".up.sql"):
		isUp = true
		name = strings.TrimSuffix(name, ".up.sql")
	case strings.HasSuffix(name, ".down.sql"):
		name = strings.TrimSuffix(name, ".down.sql")
	default:
		return 0, "", false, fmt.Errorf("migration %q must end with .up.sql or .down.sql", name)
	}
	prefix, rest, ok := strings.Cut(name, "_")
	if !ok {
		return 0, "", false, fmt.Errorf("migration %q must be NNNN_name", name)
	}
	version, err = strconv.ParseInt(prefix, 10, 64)
	if err != nil {
		return 0, "", false, fmt.Errorf("migration %q has non-numeric version: %w", name, err)
	}
	return version, rest, isUp, nil
}

func checksum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
