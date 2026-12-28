package migrator

import (
	"context"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"locale-hub-migration/migrations"
)

func TestLoadEmbeddedMigrations(t *testing.T) {
	list, err := Load(migrations.FS)
	if err != nil {
		t.Fatalf("Load(migrations.FS) failed: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected at least 1 embedded migration")
	}
	if list[0].Version != 1 || list[0].Filename != "000001_init.sql" {
		t.Fatalf("unexpected first migration: %+v", list[0])
	}
	if len(list[0].Checksum) != 64 {
		t.Fatalf("expected 64-char sha256 checksum, got %d", len(list[0].Checksum))
	}
}

func TestLoadValidationErrors(t *testing.T) {
	t.Run("duplicate versions", func(t *testing.T) {
		fsys := fstest.MapFS{
			"000001_a.sql": {Data: []byte("SELECT 1;")},
			"000001_b.sql": {Data: []byte("SELECT 2;")},
		}
		if _, err := Load(fsys); err == nil {
			t.Fatal("expected error for duplicate migration version")
		}
	})

	t.Run("invalid filename", func(t *testing.T) {
		fsys := fstest.MapFS{
			"badname.sql": {Data: []byte("SELECT 1;")},
		}
		if _, err := Load(fsys); err == nil {
			t.Fatal("expected error for invalid migration filename")
		}
	})
}

func TestRunnerIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := WaitForDatabase(ctx, dbURL, 10*time.Second, nil)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer pool.Close()

	// Test inside an isolated temporary schema to avoid mutating public state.
	schemaName := "migrator_test_iso"
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schemaName+" CASCADE; CREATE SCHEMA "+schemaName); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schemaName+" CASCADE")
	}()

	fsys := fstest.MapFS{
		"000001_create_items.sql": {Data: []byte(`CREATE TABLE ` + schemaName + `.items (id INT PRIMARY KEY);`)},
	}

	// Scope the test pool's search_path to the isolated schema.
	sep := "?"
	for i := 0; i < len(dbURL); i++ {
		if dbURL[i] == '?' {
			sep = "&"
			break
		}
	}
	scopedPool, err := WaitForDatabase(ctx, dbURL+sep+"search_path="+schemaName+",public", 5*time.Second, nil)
	if err != nil {
		t.Fatalf("connect scoped db: %v", err)
	}
	defer scopedPool.Close()

	runner := New(scopedPool, fsys, nil)

	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("first Up failed: %v", err)
	}
	if applied != 1 {
		t.Fatalf("expected 1 applied migration, got %d", applied)
	}

	// Second run must be idempotent.
	applied2, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if applied2 != 0 {
		t.Fatalf("expected 0 applied migrations on idempotent re-run, got %d", applied2)
	}

	if err := runner.Verify(ctx); err != nil {
		t.Fatalf("Verify failed: %v", err)
	}

	// Mutating SQL after apply must trigger checksum drift failure.
	driftedFS := fstest.MapFS{
		"000001_create_items.sql": {Data: []byte(`CREATE TABLE ` + schemaName + `.items (id BIGINT PRIMARY KEY);`)},
	}
	driftedRunner := New(scopedPool, driftedFS, nil)
	if _, err := driftedRunner.Up(ctx); err == nil {
		t.Fatal("expected checksum mismatch error on tampered migration")
	}
}
