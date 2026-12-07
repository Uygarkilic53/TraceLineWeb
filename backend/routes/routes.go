package routes

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/labstack/echo/v4"
	echoSwagger "github.com/swaggo/echo-swagger"
	"traceline/controllers"
	_ "traceline/docs"
	"traceline/internal/middleware"
)

// RouterConfig defines the dependencies needed to mount all application routes.
type RouterConfig struct {
	HealthController    *controllers.HealthController
	AuthController      *controllers.AuthController
	WorkspaceController *controllers.WorkspaceController
	ProjectController   *controllers.ProjectController
	IssueController     *controllers.IssueController
	CycleController     *controllers.CycleController
	TelemetryController *controllers.TelemetryController
	RealtimeController  *controllers.RealtimeController
	ContactController   *controllers.ContactController
	TokenValidator      middleware.TokenValidator
	TenantResolver      middleware.TenantResolver
	FrontendURL         string
}

// SetupRoutes mounts all routes, static prototype screen handlers, and health endpoints onto the Echo instance.
func SetupRoutes(e *echo.Echo, cfg RouterConfig) {
	// Swagger documentation endpoint (served at /docs)
	e.GET("/docs", func(c echo.Context) error {
		return c.Redirect(http.StatusMovedPermanently, "/docs/index.html")
	})
	e.GET("/docs/", func(c echo.Context) error {
		return c.Redirect(http.StatusMovedPermanently, "/docs/index.html")
	})
	e.GET("/docs/*", echoSwagger.WrapHandler)

	// Health check & readiness probe endpoints
	healthCtrl := cfg.HealthController
	if healthCtrl == nil {
		healthCtrl = controllers.NewHealthController(nil, nil, false, false)
	}
	e.GET("/health", healthCtrl.Live)
	e.GET("/healthz", healthCtrl.Live)
	e.GET("/readyz", healthCtrl.Ready)

	// Static prototype routes for frontend stitch-screens
	screensCandidates := []string{
		"frontend/stitch-screens",
		"../frontend/stitch-screens",
		"../../frontend/stitch-screens",
	}
	for _, sc := range screensCandidates {
		if fi, err := os.Stat(sc); err == nil && fi.IsDir() {
			e.Static("/stitch-screens", sc)
			authPage := filepath.Join(sc, "screen-1-auth.html")
			if _, err := os.Stat(authPage); err == nil {
				e.File("/", authPage)
				e.File("/auth", authPage)
			}
			break
		}
	}

	// API v1 route groups
	api := e.Group("/api/v1")
	if cfg.AuthController != nil {
		RegisterAuthRoutes(api.Group("/auth"), cfg.AuthController, cfg.TokenValidator)
	}
	if cfg.ContactController != nil {
		api.POST("/contact", cfg.ContactController.SubmitContact)
	}

	if cfg.WorkspaceController != nil && cfg.ProjectController != nil && cfg.IssueController != nil && cfg.TenantResolver != nil && cfg.TokenValidator != nil {
		authMW := middleware.AuthMiddleware(cfg.TokenValidator)
		RegisterWorkspaceRoutes(api, authMW, cfg.TenantResolver, cfg.WorkspaceController, cfg.ProjectController, cfg.IssueController)
		if cfg.CycleController != nil {
			RegisterCycleRoutes(api, authMW, cfg.TenantResolver, cfg.CycleController)
		}
		if cfg.TelemetryController != nil {
			RegisterTelemetryRoutes(api, authMW, cfg.TenantResolver, cfg.TelemetryController)
		}
		if cfg.RealtimeController != nil {
			RegisterRealtimeRoutes(api, authMW, cfg.TenantResolver, cfg.RealtimeController)
		}
	}
}
