package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() {
		_ = database.Close()
	})
	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	return database
}

func TestOpenAppliesPragmas(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	var journalMode string
	if err := database.Write.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}

	var fk int
	if err := database.Write.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&fk); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}

	var busyTimeout int
	if err := database.Write.QueryRowContext(ctx, "PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("expected busy_timeout=5000, got %d", busyTimeout)
	}

	// SQLite maps synchronous=FULL to integer 2.
	var synchronous int
	if err := database.Write.QueryRowContext(ctx, "PRAGMA synchronous;").Scan(&synchronous); err != nil {
		t.Fatalf("read synchronous: %v", err)
	}
	if synchronous != 2 {
		t.Fatalf("expected synchronous=2 (FULL), got %d", synchronous)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}

	var count int
	if err := database.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 3 {
		t.Fatalf("expected 3 applied migrations, got %d", count)
	}
}

func TestSchemaConstraintsProtectHistoryAndStock(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	if _, err := database.BootstrapAdmin(ctx, 12345678, "Jefe Demo"); err != nil {
		t.Fatalf("BootstrapAdmin: %v", err)
	}
	created, err := database.BootstrapAdmin(ctx, 12345678, "Otro Nombre")
	if err != nil {
		t.Fatalf("second BootstrapAdmin: %v", err)
	}
	if created {
		t.Fatalf("expected second BootstrapAdmin to be idempotent no-op")
	}

	if _, err := database.Write.ExecContext(ctx, `INSERT INTO medicamentos (nombre, tipo) VALUES ('Paracetamol', 'Tableta')`); err != nil {
		t.Fatalf("insert medicamento: %v", err)
	}

	// Negative stock must be rejected by CHECK constraint.
	if _, err := database.Write.ExecContext(ctx, `INSERT INTO lotes (medicamento_id, codigo, cantidad) VALUES (1, 'L1', -5)`); err == nil {
		t.Fatalf("expected negative cantidad to fail CHECK constraint")
	}

	if _, err := database.Write.ExecContext(ctx, `INSERT INTO lotes (medicamento_id, codigo, cantidad) VALUES (1, 'L1', 10)`); err != nil {
		t.Fatalf("insert lote: %v", err)
	}

	if _, err := database.Write.ExecContext(ctx, `INSERT INTO pedidos (usuario_id, medicamento_id, lote_id, cantidad, fecha) VALUES (12345678, 1, 1, 2, '2026-12-28')`); err != nil {
		t.Fatalf("insert pedido: %v", err)
	}

	// ON DELETE RESTRICT must block deleting a lote referenced by pedidos.
	if _, err := database.Write.ExecContext(ctx, `DELETE FROM lotes WHERE id = 1`); err == nil {
		t.Fatalf("expected deleting referenced lote to fail with RESTRICT")
	}
}

func TestWithTxImmediateRollback(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	sentinel := errors.New("abort tx")
	err := database.WithTxImmediate(ctx, func(q Querier) error {
		if _, err := q.ExecContext(ctx, `INSERT INTO medicamentos (nombre, tipo) VALUES ('Temp', 'Ampolla')`); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}

	var count int
	if err := database.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM medicamentos`).Scan(&count); err != nil {
		t.Fatalf("count medicamentos: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected rollback to leave 0 rows, got %d", count)
	}
}
