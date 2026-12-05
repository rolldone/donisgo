package plugins

import (
	"github.com/rolldone/donisgo/storage"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
)

// MiddlewareDescriptor describes a plugin-provided middleware.
type MiddlewareDescriptor struct {
	Name     string          // unique middleware id
	Target   string          // "global", "admin", or "store"
	Priority int             // lower runs earlier
	Handler  gin.HandlerFunc // actual middleware function
}

// ServiceDeps groups shared service dependencies passed into plugins.
type ServiceDeps struct {
	// DB is the shared GORM handle.
	//
	// It may be nil: an application booted with app.Config.AllowNoDB and no
	// database configured passes nil here. A plugin that uses DB must check
	// for nil at the start of RegisterServices and degrade gracefully (skip
	// its DB-backed routes/services, or return a clear error) instead of
	// dereferencing it.
	DB *gorm.DB
	// Store is the shared storage backend.
	Store storage.Store
}

// RouteDeps groups shared route registration dependencies passed into plugins.
// (RouteDeps removed) route-specific router/groups are passed directly to RegisterRoutes.

// Plugin defines the hooks a plugin can implement.
type Plugin interface {
	ID() string
	RegisterServices(deps ServiceDeps) error
	RegisterMiddleware() []MiddlewareDescriptor
	RegisterRoutes(router *gin.Engine, admin *gin.RouterGroup, api *gin.RouterGroup) error
	Seed() error
	ConsoleCommands() []*cobra.Command
}
