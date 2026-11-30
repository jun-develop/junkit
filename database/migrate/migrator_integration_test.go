package migrate_test

// =============================================================================
// TEST CASE OVERVIEW
// =============================================================================
//
// File: migrator_integration_test.go
// Purpose: Verify Migrate / Rollback / Status against a real PostgreSQL. Skipped unless
//          MIGRATE_TEST_DSN is set (e.g. postgres://postgres:postgres@localhost:5432/postgres).
// Type: Integration
//
// Test functions: 4
// Total scenarios: 4
//
// #  Test Case                                              Scenario                              Expected Result
// 1  TestMigrator_Integration_MigrateIsIdempotent           Migrate twice                         All applied in batch 1, second run applies nothing
// 2  TestMigrator_Integration_ConcurrentMigrate             Two migrators run at the same time    No error, each migration applied exactly once
// 3  TestMigrator_Integration_RollbackStepsNewestBatchFirst Lower version merged in later batch   Rollback(1) reverts the later-batch migration
// 4  TestMigrator_Integration_RollbackBatchAndReset         Rollback batch, then Reset            Last batch reverted, then everything reverted
//
// =============================================================================

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jun-develop/junkit/database/migrate"
	"github.com/jun-develop/junkit/database/postgres"
)

// newTestDB returns a DB whose search_path is a fresh schema dropped after the test.
func newTestDB(t *testing.T) *postgres.DB {
	t.Helper()

	dsn := os.Getenv("MIGRATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MIGRATE_TEST_DSN not set")
	}

	ctx := context.Background()
	schema := fmt.Sprintf("migrate_test_%d", time.Now().UnixNano())

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	return postgres.FromPool(pool)
}

func tableMigration(name string) (up, down *fstest.MapFile) {
	return &fstest.MapFile{Data: []byte("CREATE TABLE " + name + " (id INT);")},
		&fstest.MapFile{Data: []byte("DROP TABLE " + name + ";")}
}

func migrationFS(names ...string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, n := range names {
		table := n[strings.Index(n, "_")+1:]
		fsys[n+".up.sql"], fsys[n+".down.sql"] = tableMigration(table)
	}
	return fsys
}

func batches(t *testing.T, m *migrate.Migrator) map[string]int {
	t.Helper()

	records, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}

	got := map[string]int{}
	for _, r := range records {
		got[r.Name] = r.Batch
	}
	return got
}

func TestMigrator_Integration_MigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	m := migrate.New(newTestDB(t), migrationFS("000001_a", "000002_b"))

	applied, err := m.Migrate(ctx)
	if err != nil || len(applied) != 2 {
		t.Fatalf("first Migrate() = %v, %v; want 2 applied", applied, err)
	}

	applied, err = m.Migrate(ctx)
	if err != nil || len(applied) != 0 {
		t.Fatalf("second Migrate() = %v, %v; want none applied", applied, err)
	}

	if got := batches(t, m); got["000001_a"] != 1 || got["000002_b"] != 1 {
		t.Errorf("batches = %v, want both in batch 1", got)
	}
}

func TestMigrator_Integration_ConcurrentMigrate(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	fsys := migrationFS("000001_a", "000002_b", "000003_c", "000004_d")

	var wg sync.WaitGroup
	results := make([][]string, 4)
	errs := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = migrate.New(db, fsys).Migrate(ctx)
		}()
	}
	wg.Wait()

	seen := map[string]int{}
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("migrator %d error: %v", i, errs[i])
		}
		for _, name := range results[i] {
			seen[name]++
		}
	}

	if len(seen) != 4 {
		t.Errorf("applied = %v, want 4 distinct migrations", seen)
	}
	for name, n := range seen {
		if n != 1 {
			t.Errorf("%s applied %d times, want 1", name, n)
		}
	}
}

func TestMigrator_Integration_RollbackStepsNewestBatchFirst(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	if _, err := migrate.New(db, migrationFS("000005_late")).Migrate(ctx); err != nil {
		t.Fatalf("Migrate() batch 1 error: %v", err)
	}

	// 000004 is merged after 000005 already ran, so it lands in batch 2.
	m := migrate.New(db, migrationFS("000004_merged", "000005_late"))
	if _, err := m.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() batch 2 error: %v", err)
	}

	reverted, err := m.Rollback(ctx, 1, false)
	if err != nil {
		t.Fatalf("Rollback() error: %v", err)
	}
	if len(reverted) != 1 || reverted[0] != "000004_merged" {
		t.Errorf("reverted = %v, want [000004_merged]", reverted)
	}
}

func TestMigrator_Integration_RollbackBatchAndReset(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	if _, err := migrate.New(db, migrationFS("000001_a")).Migrate(ctx); err != nil {
		t.Fatalf("Migrate() batch 1 error: %v", err)
	}

	m := migrate.New(db, migrationFS("000001_a", "000002_b", "000003_c"))
	if _, err := m.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() batch 2 error: %v", err)
	}

	reverted, err := m.Rollback(ctx, 0, true)
	if err != nil {
		t.Fatalf("Rollback(batch) error: %v", err)
	}
	if strings.Join(reverted, ",") != "000003_c,000002_b" {
		t.Errorf("Rollback(batch) = %v, want [000003_c 000002_b]", reverted)
	}

	reverted, err = m.Reset(ctx)
	if err != nil {
		t.Fatalf("Reset() error: %v", err)
	}
	if strings.Join(reverted, ",") != "000001_a" {
		t.Errorf("Reset() = %v, want [000001_a]", reverted)
	}

	for name, batch := range batches(t, m) {
		if batch != 0 {
			t.Errorf("%s still applied in batch %d after Reset", name, batch)
		}
	}
}
