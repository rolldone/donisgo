package app

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

	"github.com/rolldone/donisgo/db"
	"github.com/rolldone/donisgo/plugins"
)

// clearDBEnv blanks every variable that could make boot find a database.
// godotenv.Overload in ConfigFromEnv is harmless here: these dirs hold no .env.
func clearDBEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME",
		"DB_TYPE", "DB_SSLMODE", "DB_DSN", "DATABASE_URL",
		"KEYDB_HOST", "KEYDB_PORT",
	} {
		t.Setenv(key, "")
	}
}

// capturePlugin records the ServiceDeps it receives during boot.
type capturePlugin struct {
	deps plugins.ServiceDeps
}

func (p *capturePlugin) ID() string { return "capture" }
func (p *capturePlugin) RegisterServices(deps plugins.ServiceDeps) error {
	p.deps = deps
	return nil
}
func (p *capturePlugin) RegisterMiddleware() []plugins.MiddlewareDescriptor { return nil }
func (p *capturePlugin) RegisterRoutes(*gin.Engine, *gin.RouterGroup, *gin.RouterGroup) error {
	return nil
}
func (p *capturePlugin) Seed() error                       { return nil }
func (p *capturePlugin) ConsoleCommands() []*cobra.Command { return nil }

// TestNew_AllowNoDBBootsWithoutDatabase covers the opt-in path: with
// AllowNoDB and no DB configuration at all, New must succeed, keep a nil
// handle, and deliver a nil ServiceDeps.DB to plugins.
func TestNew_AllowNoDBBootsWithoutDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clearDBEnv(t)

	p := &capturePlugin{}
	application, err := New(Config{
		AllowNoDB: true,
		Store:     fakeStore{},
		Plugins:   []plugins.Plugin{p},
	})
	if err != nil {
		t.Fatalf("New(AllowNoDB: true) without DB env: %v", err)
	}
	if application.gdb != nil {
		t.Fatal("expected nil DB handle when booting with AllowNoDB")
	}
	if p.deps.DB != nil {
		t.Fatal("expected plugins.ServiceDeps.DB == nil in no-DB mode")
	}
	if p.deps.Store == nil {
		t.Fatal("storage must still be wired in no-DB mode")
	}
}

// TestNew_DefaultStillRequiresDatabase is the regression guard: without the
// flag, a missing DB configuration must keep failing exactly as before.
func TestNew_DefaultStillRequiresDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clearDBEnv(t)

	if _, err := New(Config{AllowNoDB: false, Store: fakeStore{}}); err == nil {
		t.Fatal("New without AllowNoDB and without DB env: expected error, got nil")
	}
}

// TestNew_InjectedDBWins proves an explicit handle is used regardless of the
// flag, so the opt-in never overrides a callers' own database.
func TestNew_InjectedDBWins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clearDBEnv(t)

	gdb, err := db.Open(db.Config{
		Driver:       "sqlite",
		DSN:          ":memory:",
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatalf("db.Open(sqlite): %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	p := &capturePlugin{}
	application, err := New(Config{
		DB:        gdb,
		AllowNoDB: true,
		Store:     fakeStore{},
		Plugins:   []plugins.Plugin{p},
	})
	if err != nil {
		t.Fatalf("New with injected DB: %v", err)
	}
	if application.gdb != gdb {
		t.Fatal("injected DB handle must win over AllowNoDB")
	}
	if p.deps.DB != gdb {
		t.Fatal("plugins must receive the injected DB handle")
	}
}
