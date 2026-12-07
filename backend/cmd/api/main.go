// @title Traceline REST API
// @version 1.0
// @description High-velocity multi-tenant real-time issue tracker API.
// @host localhost:8080
// @BasePath /
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and your JWT access token.

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/config"
	"traceline/internal/cycle"
	"traceline/internal/database"
	"traceline/internal/issue"
	"traceline/internal/middleware"
	"traceline/internal/project"
	"traceline/internal/realtime"
	"traceline/internal/telemetry"
	"traceline/internal/workspace"
	"traceline/routes"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var repo auth.Repository
	var wsRepo workspace.Repository
	var projRepo project.Repository
	var issueRepo issue.Repository
	var cycleRepo cycle.Repository
	var telemetryRepo telemetry.Repository
	var dbPool *pgxpool.Pool
	var dbStatus string

	if cfg.DatabaseURL != "" {
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err == nil && pool.Ping(ctx) == nil {
			if migErr := auth.AutoMigrate(ctx, pool); migErr != nil {
				slog.Error("schema auto-migrate failed", "error", migErr)
				pool.Close()
				os.Exit(1)
			}
			dbPool = pool
			repo = auth.NewPostgresRepository(pool)
			wsRepo = workspace.NewPostgresRepository(pool)
			projRepo = project.NewPostgresRepository(pool)
			issueRepo = issue.NewPostgresRepository(pool)
			cycleRepo = cycle.NewPostgresRepository(pool)
			telemetryRepo = telemetry.NewPostgresRepository(pool)
			dbStatus = "PostgreSQL (Connected)"
		} else {
			if pool != nil {
				pool.Close()
			}
			repo = auth.NewMemoryRepository()
			wsRepo = workspace.NewMemoryRepository()
			projRepo = project.NewMemoryRepository()
			issueRepo = issue.NewMemoryRepository()
			cycleRepo = cycle.NewMemoryRepository()
			telemetryRepo = telemetry.NewMemoryRepository()
			dbStatus = fmt.Sprintf("In-Memory fallback (PostgreSQL unavailable: %v)", err)
		}
	} else {
		repo = auth.NewMemoryRepository()
		wsRepo = workspace.NewMemoryRepository()
		projRepo = project.NewMemoryRepository()
		issueRepo = issue.NewMemoryRepository()
		cycleRepo = cycle.NewMemoryRepository()
		telemetryRepo = telemetry.NewMemoryRepository()
		dbStatus = "In-Memory (No DATABASE_URL configured)"
	}

	var redisClient *redis.Client
	var redisStatus string
	var ticketStore realtime.TicketStore
	var eventPublisher realtime.EventPublisher = realtime.NewNoopEventPublisher()
	var roleCache workspace.MemberRoleCache

	if cfg.RedisURL != "" {
		rc, redisErr := database.NewRedisClient(ctx, cfg.RedisURL)
		if redisErr == nil {
			redisClient = rc
			ticketStore = realtime.NewRedisTicketStore(redisClient)
			eventPublisher = realtime.NewRedisEventPublisher(redisClient)
			roleCache = workspace.NewRedisRoleCache(redisClient)
			redisStatus = "Redis (Connected)"
		} else {
			slog.Warn("Redis unavailable at startup; falling back to local realtime mode", "error", redisErr)
			redisStatus = fmt.Sprintf("Local fallback (Redis unavailable: %v)", redisErr)
		}
	} else {
		redisStatus = "Local fallback (No REDIS_URL configured)"
	}

	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessExpires)
	mailer := auth.NewMaildogMailer(cfg.MaildogHost, cfg.MaildogPort, cfg.MaildogUsername, cfg.MaildogPassword, cfg.MaildogFrom)

	oauthClient := auth.NewDefaultOAuthClient(auth.OAuthProviderConfig{
		GoogleClientID:     cfg.GoogleClientID,
		GoogleClientSecret: cfg.GoogleClientSecret,
		GitHubClientID:     cfg.GitHubClientID,
		GitHubClientSecret: cfg.GitHubClientSecret,
		RedirectBaseURL:    cfg.OAuthRedirectBaseURL,
	}, nil)

	authService := auth.NewService(
		repo,
		hasher,
		tokenManager,
		mailer,
		oauthClient,
		cfg.FrontendURL,
		cfg.RefreshTokenExpires,
	)

	var avatarStorage auth.AvatarStorage
	if cfg.IsCloudinaryConfigured() {
		avatarStorage = auth.NewCloudinaryService(cfg.CloudinaryCloudName, cfg.CloudinaryAPIKey, cfg.CloudinaryAPISecret)
		slog.Info("Cloudinary avatar storage initialized", "folder", auth.CloudinaryAvatarFolder, "cloud", cfg.CloudinaryCloudName)
	} else {
		avatarStorage = auth.NewNoopAvatarStorage()
		slog.Info("Cloudinary avatar storage not configured; avatar upload will be disabled")
	}
	authService.SetAvatarStorage(avatarStorage)

	authController := controllers.NewAuthController(authService, cfg.FrontendURL)

	wsService := workspace.NewService(wsRepo)
	if roleCache != nil {
		wsService.SetRoleCache(roleCache)
	}
	if dbPool == nil {
		authService.SetAccountWorkspaceGuard(wsService.CheckAndTransferOwnershipOnUserDelete)
	}
	projService := project.NewService(projRepo)
	projService.SetEventPublisher(eventPublisher)
	issueService := issue.NewService(issueRepo)
	issueService.SetEventPublisher(eventPublisher)
	cycleService := cycle.NewService(cycleRepo)
	telemetryService := telemetry.NewService(telemetryRepo)

	hub := realtime.NewHub(redisClient)
	hubCtx, hubCancel := context.WithCancel(context.Background())
	go hub.Run(hubCtx)

	healthController := controllers.NewHealthController(dbPool, redisClient, cfg.DatabaseURL != "", cfg.RedisURL != "")
	wsController := controllers.NewWorkspaceController(wsService)
	projController := controllers.NewProjectController(projService)
	issueController := controllers.NewIssueController(issueService)
	cycleController := controllers.NewCycleController(cycleService)
	telemetryController := controllers.NewTelemetryController(telemetryService)
	realtimeController := controllers.NewRealtimeController(ticketStore, hub, projService, cfg.AllowedOrigins)
	contactController := controllers.NewContactController(mailer, cfg.ContactAdminEmail, tokenManager, redisClient)

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Use(middleware.RequestID())
	e.Use(middleware.CORS(cfg.FrontendURL))

	routes.SetupRoutes(e, routes.RouterConfig{
		HealthController:    healthController,
		AuthController:      authController,
		WorkspaceController: wsController,
		ProjectController:   projController,
		IssueController:     issueController,
		CycleController:     cycleController,
		TelemetryController: telemetryController,
		RealtimeController:  realtimeController,
		ContactController:   contactController,
		TokenValidator:      tokenManager,
		TenantResolver:      wsService,
		FrontendURL:         cfg.FrontendURL,
	})

	serverAddr := fmt.Sprintf(":%s", cfg.Port)

	fmt.Printf("\n🚀 Traceline API Server\n")
	fmt.Printf("   • Database:  %s\n", dbStatus)
	fmt.Printf("   • Redis:     %s\n", redisStatus)
	fmt.Printf("   • Server:    http://localhost:%s\n", cfg.Port)
	fmt.Printf("   • Auth UI:   http://localhost:%s/\n", cfg.Port)
	fmt.Printf("   • Swagger:   http://localhost:%s/docs\n\n", cfg.Port)

	go func() {
		if err := e.Start(serverAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server fatal error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	fmt.Println("\n🛑 Shutting down Traceline API server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := e.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced to shutdown", "error", err)
	}

	hubCancel()
	hub.Wait()

	if redisClient != nil {
		if err := redisClient.Close(); err != nil {
			slog.Warn("failed to close redis client", "error", err)
		}
	}
	if dbPool != nil {
		dbPool.Close()
	}

	fmt.Println("✅ Server exited cleanly.")
}
