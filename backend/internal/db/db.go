package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"farmacia-inventario/backend/internal/domain"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Querier is satisfied by *sql.DB, *sql.Conn, and *sql.Tx so repositories can work inside BEGIN IMMEDIATE transactions.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB wraps separate single-writer and bounded read-only SQLite connection pools.
type DB struct {
	Write *sql.DB
	Read  *sql.DB
	path  string
}

// Open initializes SQLite with WAL, foreign keys, busy timeout, and low-memory pragmas.
func Open(ctx context.Context, dbPath string) (*DB, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("db path must not be empty")
	}
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	writeDSN := buildDSN(absPath, false)
	writeDB, err := sql.Open("sqlite", writeDSN)
	if err != nil {
		return nil, fmt.Errorf("open write sqlite pool: %w", err)
	}
	writeDB.SetMaxOpenConns(1)
	writeDB.SetMaxIdleConns(1)
	writeDB.SetConnMaxLifetime(0)

	if err := writeDB.PingContext(ctx); err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("ping write sqlite pool: %w", err)
	}

	// Ensure WAL mode is persisted on the database header before opening read-only connections.
	if _, err := writeDB.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("enable WAL mode: %w", err)
	}

	readDSN := buildDSN(absPath, true)
	readDB, err := sql.Open("sqlite", readDSN)
	if err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("open read sqlite pool: %w", err)
	}
	readDB.SetMaxOpenConns(4)
	readDB.SetMaxIdleConns(4)
	readDB.SetConnMaxLifetime(0)

	if err := readDB.PingContext(ctx); err != nil {
		_ = readDB.Close()
		_ = writeDB.Close()
		return nil, fmt.Errorf("ping read sqlite pool: %w", err)
	}

	return &DB{
		Write: writeDB,
		Read:  readDB,
		path:  absPath,
	}, nil
}

func buildDSN(absPath string, readOnly bool) string {
	// Convert Windows backslashes to forward slashes for SQLite URI compatibility.
	uriPath := filepath.ToSlash(absPath)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", "temp_store(MEMORY)")
	q.Add("_pragma", "cache_size(-16000)")
	if readOnly {
		q.Add("mode", "ro")
		q.Add("_pragma", "query_only(ON)")
	} else {
		q.Add("mode", "rwc")
		q.Add("_pragma", "journal_mode(WAL)")
	}
	return "file:" + uriPath + "?" + q.Encode()
}

// Close closes both read and write SQLite pools gracefully.
func (d *DB) Close() error {
	var errs []error
	if d.Read != nil {
		if err := d.Read.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if d.Write != nil {
		if err := d.Write.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// Ping verifies database connectivity.
func (d *DB) Ping(ctx context.Context) error {
	var ok int
	if err := d.Read.QueryRowContext(ctx, "SELECT 1").Scan(&ok); err != nil {
		return err
	}
	return nil
}

// WithTxImmediate runs fn inside a SQLite BEGIN IMMEDIATE transaction on the writer pool.
// Using BEGIN IMMEDIATE prevents writer-upgrade SQLITE_BUSY deadlocks under concurrent requests.
func (d *DB) WithTxImmediate(ctx context.Context, fn func(q Querier) error) (err error) {
	conn, err := d.Write.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire write connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin immediate transaction: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			panic(r)
		}
		if err != nil {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if err = fn(conn); err != nil {
		return err
	}

	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// Migrate applies all pending embedded SQL migrations in ascending version order.
func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.Write.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			applied_at TEXT    NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	type migration struct {
		version int
		name    string
		path    string
	}
	var list []migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		ver, err := strconv.Atoi(parts[0])
		if err != nil {
			return fmt.Errorf("invalid migration filename %q: %w", entry.Name(), err)
		}
		list = append(list, migration{
			version: ver,
			name:    entry.Name(),
			path:    "migrations/" + entry.Name(),
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].version < list[j].version
	})

	for _, m := range list {
		var exists int
		err := d.Write.QueryRowContext(ctx, "SELECT COUNT(1) FROM schema_migrations WHERE version = ?", m.version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if exists > 0 {
			continue
		}

		content, err := migrationsFS.ReadFile(m.path)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", m.name, err)
		}

		if err := d.WithTxImmediate(ctx, func(q Querier) error {
			if _, err := q.ExecContext(ctx, string(content)); err != nil {
				return fmt.Errorf("execute migration %s: %w", m.name, err)
			}
			now := time.Now().UTC().Format(time.RFC3339)
			if _, err := q.ExecContext(ctx,
				"INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)",
				m.version, now,
			); err != nil {
				return fmt.Errorf("record migration %d: %w", m.version, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}

	return nil
}

// BootstrapAdmin idempotently creates the initial jefe_almacen user with NULL password_hash.
// On first login, the user sets their own password via the two-step CI login flow.
func (d *DB) BootstrapAdmin(ctx context.Context, ci int64, nombre string) (bool, error) {
	if ci <= 0 || strings.TrimSpace(nombre) == "" {
		return false, domain.NewAppError(domain.ErrInvalidInput, "INVALID_BOOTSTRAP", "CI y nombre son obligatorios para el administrador inicial.")
	}
	res, err := d.Write.ExecContext(ctx, `
		INSERT OR IGNORE INTO usuarios (ci, nombre, cargo, password_hash, activo)
		VALUES (?, ?, ?, NULL, 1)
	`, ci, strings.TrimSpace(nombre), domain.RoleJefeAlmacen)
	if err != nil {
		return false, fmt.Errorf("bootstrap admin: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("bootstrap admin rows affected: %w", err)
	}
	return affected > 0, nil
}
