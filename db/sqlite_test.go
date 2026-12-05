package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/gorm"
)

// sqliteItem is a tiny model used to prove the sqlite dialector can migrate,
// insert and query without CGO. The table name must not start with "sqlite_"
// (reserved by SQLite itself).
type sqliteItem struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

// TableName pins the table name away from GORM's "sqlite_items" default.
func (sqliteItem) TableName() string { return "items" }

func openSQLiteTestDB(t *testing.T, cfg Config) *gorm.DB {
	t.Helper()

	gdb, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open(sqlite): %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return gdb
}

// TestOpen_SQLiteInMemory covers the in-memory DSN form requested by the spec.
func TestOpen_SQLiteInMemory(t *testing.T) {
	gdb := openSQLiteTestDB(t, Config{
		Driver:       "sqlite",
		DSN:          ":memory:",
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})

	if err := gdb.AutoMigrate(&sqliteItem{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	if err := gdb.Create(&sqliteItem{Name: "embedded"}).Error; err != nil {
		t.Fatalf("Create: %v", err)
	}

	var got sqliteItem
	if err := gdb.First(&got, "name = ?", "embedded").Error; err != nil {
		t.Fatalf("First: %v", err)
	}
	if got.Name != "embedded" {
		t.Fatalf("Name = %q, want embedded", got.Name)
	}
}

// TestOpen_SQLiteFile covers a file-backed database and proves the data
// survives closing and reopening the handle.
func TestOpen_SQLiteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	cfg := Config{Driver: "sqlite", DSN: path}

	gdb := openSQLiteTestDB(t, cfg)
	if err := gdb.AutoMigrate(&sqliteItem{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	if err := gdb.Create(&sqliteItem{Name: "persisted"}).Error; err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		_ = sqlDB.Close()
	}

	reopened := openSQLiteTestDB(t, cfg)
	var count int64
	if err := reopened.Model(&sqliteItem{}).Count(&count).Error; err != nil {
		t.Fatalf("Count after reopen: %v", err)
	}
	if count != 1 {
		t.Fatalf("count after reopen = %d, want 1", count)
	}
}

// TestWithTransaction_SQLite proves the shared transaction helper works on
// sqlite: a successful callback commits, an error rolls back.
func TestWithTransaction_SQLite(t *testing.T) {
	gdb := openSQLiteTestDB(t, Config{
		Driver: "sqlite",
		DSN:    "file::memory:?cache=shared",
	})

	if err := gdb.AutoMigrate(&sqliteItem{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}

	ctx := context.Background()
	if err := WithTransaction(ctx, gdb, func(tx *gorm.DB) error {
		return tx.Create(&sqliteItem{Name: "committed"}).Error
	}); err != nil {
		t.Fatalf("WithTransaction (commit): %v", err)
	}

	wantErr := errors.New("boom")
	err := WithTransaction(ctx, gdb, func(tx *gorm.DB) error {
		if err := tx.Create(&sqliteItem{Name: "rolled back"}).Error; err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("WithTransaction (rollback) = %v, want %v", err, wantErr)
	}

	var names []string
	if err := gdb.Model(&sqliteItem{}).Pluck("name", &names).Error; err != nil {
		t.Fatalf("Pluck: %v", err)
	}
	if len(names) != 1 || names[0] != "committed" {
		t.Fatalf("rows = %v, want [committed]", names)
	}
}

// TestConfigFromEnv_SQLite covers DB_TYPE=sqlite DSN passthrough. The DSN must
// be returned byte-for-byte, with no host/port assembly and no extra params.
func TestConfigFromEnv_SQLite(t *testing.T) {
	for _, key := range []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME", "DB_SSLMODE", "DATABASE_URL"} {
		t.Setenv(key, "")
	}

	const dsn = "file:app.db?_pragma=busy_timeout(5000)"
	t.Setenv("DB_TYPE", "SQLITE")
	t.Setenv("DB_DSN", dsn)

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv (sqlite): %v", err)
	}
	if cfg.Driver != "sqlite" {
		t.Fatalf("driver = %q, want sqlite", cfg.Driver)
	}
	if cfg.DSN != dsn {
		t.Fatalf("DSN = %q, want passthrough %q", cfg.DSN, dsn)
	}

	// DATABASE_URL is the fallback when DB_DSN is unset.
	t.Setenv("DB_DSN", "")
	t.Setenv("DATABASE_URL", ":memory:")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv (sqlite via DATABASE_URL): %v", err)
	}
	if cfg.DSN != ":memory:" {
		t.Fatalf("DSN = %q, want :memory:", cfg.DSN)
	}

	// No DSN at all is still a configuration error.
	t.Setenv("DATABASE_URL", "")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("ConfigFromEnv (sqlite, no DSN): expected error, got nil")
	}
}
