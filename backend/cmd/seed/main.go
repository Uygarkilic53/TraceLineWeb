package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/auth"
	"traceline/internal/config"
)

const (
	defaultDemoPassword = "TracelineDemo!2026"
	seedPasswordEnvVar  = "SEED_DEMO_PASSWORD"
)

var seedNamespace = uuid.MustParse("7c9e6679-7425-40de-944b-e07fc1f90ae7")

type seedTx interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type seedUser struct {
	ID       string
	Email    string
	FullName string
	Role     string
}

type seedWorkspace struct {
	ID         string
	Name       string
	Slug       string
	OwnerEmail string
}

type seedProject struct {
	ID          string
	Key         string
	Name        string
	Description string
	AccentColor string
}

type seedColumn struct {
	ID         string
	ProjectKey string
	Name       string
	Category   string
	Position   float64
	WipLimit   int
}

type seedCycle struct {
	ID         string
	ProjectKey string
	Name       string
	Status     string
	StartDate  time.Time
	EndDate    time.Time
}

type seedLabel struct {
	ID       string
	Name     string
	ColorHex string
}

type seedIssue struct {
	ID             string
	ProjectKey     string
	Number         int
	ColumnName     string
	CycleName      string
	Title          string
	Description    string
	Priority       string
	AssigneeEmail  string
	ReporterEmail  string
	Position       float64
	EstimatePoints *int
	DueDate        *time.Time
	Labels         []string
}

type seedComment struct {
	ID          string
	ProjectKey  string
	IssueNumber int
	AuthorEmail string
	Body        string
	CreatedAt   time.Time
}

type seedActivity struct {
	ID          string
	EntityType  string
	EntityKey   string
	ProjectKey  string
	IssueNumber int
	ActorEmail  string
	ActionType  string
	Body        string
	Metadata    map[string]any
	CreatedAt   time.Time
}

type seedPlan struct {
	Users      []seedUser
	Workspace  seedWorkspace
	Projects   []seedProject
	Columns    []seedColumn
	Cycles     []seedCycle
	Labels     []seedLabel
	Issues     []seedIssue
	Comments   []seedComment
	Activities []seedActivity
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		slog.Error("DATABASE_URL is required to run seed CLI")
		os.Exit(1)
	}

	demoPassword, err := resolveDemoPassword()
	if err != nil {
		slog.Error("invalid seed demo password", "error", err)
		os.Exit(1)
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Error("failed to ping PostgreSQL", "error", err)
		os.Exit(1)
	}

	if err := auth.AutoMigrate(ctx, pool); err != nil {
		slog.Error("schema auto-migrate failed", "error", err)
		os.Exit(1)
	}

	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	passwordHash, err := hasher.HashPassword(demoPassword)
	if err != nil {
		slog.Error("failed to hash demo password", "error", err)
		os.Exit(1)
	}

	plan := buildSeedPlan(time.Now().UTC())
	if err := runSeed(ctx, pool, plan, passwordHash); err != nil {
		slog.Error("database seed failed", "error", err)
		os.Exit(1)
	}

	slog.Info("Traceline demo seed completed successfully",
		"workspace", plan.Workspace.Slug,
		"projects", len(plan.Projects),
		"issues", len(plan.Issues),
		"users", len(plan.Users),
	)
}

func resolveDemoPassword() (string, error) {
	pw := strings.TrimSpace(os.Getenv(seedPasswordEnvVar))
	if pw == "" {
		pw = defaultDemoPassword
	}
	if err := auth.ValidatePasswordStrength(pw); err != nil {
		return "", fmt.Errorf("%s failed password policy: %w", seedPasswordEnvVar, err)
	}
	return pw, nil
}

func deterministicID(parts ...string) string {
	return uuid.NewSHA1(seedNamespace, []byte(strings.Join(parts, ":"))).String()
}

func intPtr(v int) *int {
	return &v
}

func timePtr(t time.Time) *time.Time {
	return &t
}

func buildSeedPlan(now time.Time) seedPlan {
	baseNow := now.UTC()

	users := []seedUser{
		{
			ID:       deterministicID("user", "owner@traceline.dev"),
			Email:    "owner@traceline.dev",
			FullName: "Ada Lovelace",
			Role:     "owner",
		},
		{
			ID:       deterministicID("user", "member@traceline.dev"),
			Email:    "member@traceline.dev",
			FullName: "Grace Hopper",
			Role:     "member",
		},
		{
			ID:       deterministicID("user", "viewer@traceline.dev"),
			Email:    "viewer@traceline.dev",
			FullName: "Alan Turing",
			Role:     "viewer",
		},
	}

	ws := seedWorkspace{
		ID:         deterministicID("workspace", "acme"),
		Name:       "Acme Corp",
		Slug:       "acme",
		OwnerEmail: "owner@traceline.dev",
	}

	projects := []seedProject{
		{
			ID:          deterministicID("project", "acme", "ENG"),
			Key:         "ENG",
			Name:        "Engineering",
			Description: "Core backend API, multi-tenant data layer, and real-time sync engine.",
			AccentColor: "#4F46E5",
		},
		{
			ID:          deterministicID("project", "acme", "WEB"),
			Key:         "WEB",
			Name:        "Web Platform",
			Description: "Vue 3 Kanban experience, keyboard navigation, and live board telemetry.",
			AccentColor: "#0EA5E9",
		},
	}

	colSpecs := []struct {
		name     string
		category string
		position float64
		wipLimit int
	}{
		{name: "Backlog", category: "backlog", position: 1000, wipLimit: 0},
		{name: "Todo", category: "unstarted", position: 2000, wipLimit: 0},
		{name: "In Progress", category: "started", position: 3000, wipLimit: 3},
		{name: "Done", category: "completed", position: 4000, wipLimit: 0},
	}

	var columns []seedColumn
	var cycles []seedCycle
	for _, p := range projects {
		for _, cs := range colSpecs {
			columns = append(columns, seedColumn{
				ID:         deterministicID("column", "acme", p.Key, cs.name),
				ProjectKey: p.Key,
				Name:       cs.name,
				Category:   cs.category,
				Position:   cs.position,
				WipLimit:   cs.wipLimit,
			})
		}

		cycles = append(cycles,
			seedCycle{
				ID:         deterministicID("cycle", "acme", p.Key, "Sprint 1"),
				ProjectKey: p.Key,
				Name:       "Sprint 1",
				Status:     "completed",
				StartDate:  baseNow.Add(-21 * 24 * time.Hour),
				EndDate:    baseNow.Add(-7 * 24 * time.Hour),
			},
			seedCycle{
				ID:         deterministicID("cycle", "acme", p.Key, "Sprint 2"),
				ProjectKey: p.Key,
				Name:       "Sprint 2",
				Status:     "active",
				StartDate:  baseNow.Add(-6 * 24 * time.Hour),
				EndDate:    baseNow.Add(8 * 24 * time.Hour),
			},
		)
	}

	labels := []seedLabel{
		{ID: deterministicID("label", "acme", "bug"), Name: "bug", ColorHex: "#EF4444"},
		{ID: deterministicID("label", "acme", "feature"), Name: "feature", ColorHex: "#3B82F6"},
		{ID: deterministicID("label", "acme", "infra"), Name: "infra", ColorHex: "#8B5CF6"},
		{ID: deterministicID("label", "acme", "ux"), Name: "ux", ColorHex: "#EC4899"},
		{ID: deterministicID("label", "acme", "security"), Name: "security", ColorHex: "#F59E0B"},
	}

	issues := []seedIssue{
		// ENG — Done (completed cycle + 1 active cycle)
		{
			ID:             deterministicID("issue", "acme", "ENG", "1"),
			ProjectKey:     "ENG",
			Number:         1,
			ColumnName:     "Done",
			CycleName:      "Sprint 1",
			Title:          "Bootstrap multi-tenant PostgreSQL schema & migrations",
			Description:    "Provisioned compound tenant foreign keys, fractional column indexing, and idempotent SQL migrations.",
			Priority:       "high",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(5),
			Labels:         []string{"infra"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "2"),
			ProjectKey:     "ENG",
			Number:         2,
			ColumnName:     "Done",
			CycleName:      "Sprint 1",
			Title:          "Implement Argon2id authentication & refresh token rotation",
			Description:    "Added Argon2id password hashing, HttpOnly refresh cookie rotation, and token family reuse detection.",
			Priority:       "urgent",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       2000,
			EstimatePoints: intPtr(8),
			Labels:         []string{"security", "feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "3"),
			ProjectKey:     "ENG",
			Number:         3,
			ColumnName:     "Done",
			CycleName:      "Sprint 2",
			Title:          "Enforce WIP limit validation on column moves",
			Description:    "Prevent moving issues into started columns when target WIP limit is reached without override.",
			Priority:       "medium",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       3000,
			EstimatePoints: intPtr(3),
			Labels:         []string{"feature"},
		},
		// ENG — In Progress (3 issues -> at wip_limit = 3)
		{
			ID:             deterministicID("issue", "acme", "ENG", "4"),
			ProjectKey:     "ENG",
			Number:         4,
			ColumnName:     "In Progress",
			CycleName:      "Sprint 2",
			Title:          "Harden Redis WebSocket ticket & pub/sub fan-out",
			Description:    "Ensure single-use WebSocket upgrade tickets expire cleanly and pub/sub broadcasts survive transient reconnects.",
			Priority:       "urgent",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(5),
			DueDate:        timePtr(baseNow.Add(3 * 24 * time.Hour)),
			Labels:         []string{"infra", "security"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "5"),
			ProjectKey:     "ENG",
			Number:         5,
			ColumnName:     "In Progress",
			CycleName:      "Sprint 2",
			Title:          "Add optimistic concurrency conflict handling for board moves",
			Description:    "Return structured 409 conflict envelopes when concurrent drag operations collide on stale issue version.",
			Priority:       "high",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       2000,
			EstimatePoints: intPtr(3),
			DueDate:        timePtr(baseNow.Add(5 * 24 * time.Hour)),
			Labels:         []string{"bug", "feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "6"),
			ProjectKey:     "ENG",
			Number:         6,
			ColumnName:     "In Progress",
			CycleName:      "Sprint 2",
			Title:          "Instrument workspace audit activity search indexing",
			Description:    "Expose actor, entity_type, action_type, and metadata search filters on the workspace audit feed.",
			Priority:       "medium",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "member@traceline.dev",
			Position:       3000,
			EstimatePoints: intPtr(2),
			Labels:         []string{"feature"},
		},
		// ENG — Todo
		{
			ID:             deterministicID("issue", "acme", "ENG", "7"),
			ProjectKey:     "ENG",
			Number:         7,
			ColumnName:     "Todo",
			CycleName:      "Sprint 2",
			Title:          "Add cycle velocity breakdown to project telemetry",
			Description:    "Include completed story points and completion percentage per cycle in the telemetry summary.",
			Priority:       "medium",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "member@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(3),
			DueDate:        timePtr(baseNow.Add(7 * 24 * time.Hour)),
			Labels:         []string{"feature"},
		},
		// ENG — Backlog (8 issues total -> demonstrates 6-per-column pagination on seeded board)
		{
			ID:             deterministicID("issue", "acme", "ENG", "8"),
			ProjectKey:     "ENG",
			Number:         8,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Evaluate read-replica routing for heavy telemetry queries",
			Description:    "Benchmark read-only telemetry aggregations against primary vs read replica connection pools.",
			Priority:       "low",
			AssigneeEmail:  "",
			ReporterEmail:  "owner@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(5),
			Labels:         []string{"infra"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "9"),
			ProjectKey:     "ENG",
			Number:         9,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Add Prometheus metrics exporter for WebSocket hub depth",
			Description:    "Expose active room counts, Redis pub/sub lag, and broadcast fan-out latency histograms.",
			Priority:       "medium",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       2000,
			EstimatePoints: intPtr(3),
			Labels:         []string{"infra", "feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "10"),
			ProjectKey:     "ENG",
			Number:         10,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Implement workspace invitation expiry cleanup worker",
			Description:    "Periodically prune or mark expired pending workspace invitations older than 14 days.",
			Priority:       "low",
			AssigneeEmail:  "",
			ReporterEmail:  "member@traceline.dev",
			Position:       3000,
			EstimatePoints: intPtr(2),
			Labels:         []string{"infra"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "11"),
			ProjectKey:     "ENG",
			Number:         11,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Support CSV export for workspace audit activity logs",
			Description:    "Stream filtered workspace audit logs as RFC 4180 CSV for compliance reviews.",
			Priority:       "medium",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       4000,
			EstimatePoints: intPtr(5),
			Labels:         []string{"feature", "security"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "12"),
			ProjectKey:     "ENG",
			Number:         12,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Enforce per-workspace rate limiting on auth & invite endpoints",
			Description:    "Add Redis sliding-window rate limiter middleware to protect login and invitation routes.",
			Priority:       "high",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       5000,
			EstimatePoints: intPtr(5),
			Labels:         []string{"security", "infra"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "13"),
			ProjectKey:     "ENG",
			Number:         13,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Fix edge case when rebalancing column positions near float64 floor",
			Description:    "Ensure deterministic ordering when two concurrent moves insert between identical adjacent positions.",
			Priority:       "high",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "member@traceline.dev",
			Position:       6000,
			EstimatePoints: intPtr(3),
			Labels:         []string{"bug"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "14"),
			ProjectKey:     "ENG",
			Number:         14,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Add bulk label assignment endpoint for issue triage",
			Description:    "Allow updating labels across multiple selected issues in a single workspace-scoped transaction.",
			Priority:       "low",
			AssigneeEmail:  "",
			ReporterEmail:  "member@traceline.dev",
			Position:       7000,
			EstimatePoints: intPtr(3),
			Labels:         []string{"feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "ENG", "15"),
			ProjectKey:     "ENG",
			Number:         15,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Document PostgreSQL compound tenant FK strategy in architecture ADR",
			Description:    "Capture rationale and query plan verification for composite (workspace_id, id) foreign keys.",
			Priority:       "none",
			AssigneeEmail:  "",
			ReporterEmail:  "owner@traceline.dev",
			Position:       8000,
			EstimatePoints: intPtr(1),
			Labels:         []string{"infra"},
		},
		// WEB — Done, In Progress, Todo, Backlog
		{
			ID:             deterministicID("issue", "acme", "WEB", "1"),
			ProjectKey:     "WEB",
			Number:         1,
			ColumnName:     "Done",
			CycleName:      "Sprint 1",
			Title:          "Ship responsive Kanban board drag-and-drop",
			Description:    "Implemented optimistic card reordering with fractional positioning and server reconciliation.",
			Priority:       "high",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(5),
			Labels:         []string{"ux", "feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "WEB", "2"),
			ProjectKey:     "WEB",
			Number:         2,
			ColumnName:     "In Progress",
			CycleName:      "Sprint 2",
			Title:          "Polish WIP limit banner & conflict toast messaging",
			Description:    "Display clear WIP capacity feedback and automatically resync board state on 409 OCC conflicts.",
			Priority:       "medium",
			AssigneeEmail:  "member@traceline.dev",
			ReporterEmail:  "owner@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(3),
			DueDate:        timePtr(baseNow.Add(4 * 24 * time.Hour)),
			Labels:         []string{"ux", "bug"},
		},
		{
			ID:             deterministicID("issue", "acme", "WEB", "3"),
			ProjectKey:     "WEB",
			Number:         3,
			ColumnName:     "Todo",
			CycleName:      "Sprint 2",
			Title:          "Add label filter chips to project board toolbar",
			Description:    "Allow filtering visible Kanban cards by workspace labels and priority levels.",
			Priority:       "medium",
			AssigneeEmail:  "owner@traceline.dev",
			ReporterEmail:  "member@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(2),
			Labels:         []string{"ux", "feature"},
		},
		{
			ID:             deterministicID("issue", "acme", "WEB", "4"),
			ProjectKey:     "WEB",
			Number:         4,
			ColumnName:     "Backlog",
			CycleName:      "",
			Title:          "Support keyboard shortcuts for quick issue triage",
			Description:    "Add j/k card navigation and shortcut modal for fast keyboard-driven triage.",
			Priority:       "low",
			AssigneeEmail:  "",
			ReporterEmail:  "member@traceline.dev",
			Position:       1000,
			EstimatePoints: intPtr(2),
			Labels:         []string{"ux"},
		},
	}

	comments := []seedComment{
		{
			ID:          deterministicID("comment", "acme", "ENG", "2", "1"),
			ProjectKey:  "ENG",
			IssueNumber: 2,
			AuthorEmail: "owner@traceline.dev",
			Body:        "Verified token family revocation triggers cleanly when a rotated refresh token is replayed.",
			CreatedAt:   baseNow.Add(-10 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("comment", "acme", "ENG", "4", "1"),
			ProjectKey:  "ENG",
			IssueNumber: 4,
			AuthorEmail: "member@traceline.dev",
			Body:        "Added exponential backoff to WebSocket reconnects and confirmed single-use ticket consumption in Redis.",
			CreatedAt:   baseNow.Add(-2 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("comment", "acme", "ENG", "5", "1"),
			ProjectKey:  "ENG",
			IssueNumber: 5,
			AuthorEmail: "owner@traceline.dev",
			Body:        "Make sure the 409 response includes current server version so the board store can reconcile cleanly.",
			CreatedAt:   baseNow.Add(-1 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("comment", "acme", "WEB", "2", "1"),
			ProjectKey:  "WEB",
			IssueNumber: 2,
			AuthorEmail: "member@traceline.dev",
			Body:        "Notice ENG In Progress is currently at 3/3 WIP capacity — great test case for the limit badge.",
			CreatedAt:   baseNow.Add(-12 * time.Hour),
		},
	}

	activities := []seedActivity{
		{
			ID:         deterministicID("activity", "acme", "workspace-created"),
			EntityType: "workspace",
			EntityKey:  "workspace:acme",
			ActorEmail: "owner@traceline.dev",
			ActionType: "WORKSPACE_CREATED",
			Body:       "Workspace 'Acme Corp' created",
			Metadata:   map[string]any{"name": "Acme Corp", "slug": "acme"},
			CreatedAt:  baseNow.Add(-22 * 24 * time.Hour),
		},
		{
			ID:         deterministicID("activity", "acme", "member-added-member"),
			EntityType: "member",
			EntityKey:  "user:member@traceline.dev",
			ActorEmail: "owner@traceline.dev",
			ActionType: "MEMBER_ADDED",
			Body:       "Grace Hopper joined Acme Corp as member",
			Metadata:   map[string]any{"email": "member@traceline.dev", "role": "member"},
			CreatedAt:  baseNow.Add(-22 * 24 * time.Hour).Add(5 * time.Minute),
		},
		{
			ID:         deterministicID("activity", "acme", "member-added-viewer"),
			EntityType: "member",
			EntityKey:  "user:viewer@traceline.dev",
			ActorEmail: "owner@traceline.dev",
			ActionType: "MEMBER_ADDED",
			Body:       "Alan Turing joined Acme Corp as viewer",
			Metadata:   map[string]any{"email": "viewer@traceline.dev", "role": "viewer"},
			CreatedAt:  baseNow.Add(-22 * 24 * time.Hour).Add(10 * time.Minute),
		},
		{
			ID:         deterministicID("activity", "acme", "project-eng-created"),
			EntityType: "project",
			EntityKey:  "project:ENG",
			ProjectKey: "ENG",
			ActorEmail: "owner@traceline.dev",
			ActionType: "PROJECT_CREATED",
			Body:       "Project 'Engineering' (ENG) created",
			Metadata:   map[string]any{"name": "Engineering", "key": "ENG"},
			CreatedAt:  baseNow.Add(-21 * 24 * time.Hour),
		},
		{
			ID:         deterministicID("activity", "acme", "project-web-created"),
			EntityType: "project",
			EntityKey:  "project:WEB",
			ProjectKey: "WEB",
			ActorEmail: "owner@traceline.dev",
			ActionType: "PROJECT_CREATED",
			Body:       "Project 'Web Platform' (WEB) created",
			Metadata:   map[string]any{"name": "Web Platform", "key": "WEB"},
			CreatedAt:  baseNow.Add(-21 * 24 * time.Hour).Add(15 * time.Minute),
		},
		{
			ID:         deterministicID("activity", "acme", "cycle-eng-sprint2"),
			EntityType: "cycle",
			EntityKey:  "cycle:ENG:Sprint 2",
			ProjectKey: "ENG",
			ActorEmail: "owner@traceline.dev",
			ActionType: "CYCLE_CREATED",
			Body:       "Cycle 'Sprint 2' started in ENG",
			Metadata:   map[string]any{"name": "Sprint 2", "status": "active", "project_key": "ENG"},
			CreatedAt:  baseNow.Add(-6 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("activity", "acme", "issue-eng-4-created"),
			EntityType:  "issue",
			EntityKey:   "issue:ENG:4",
			ProjectKey:  "ENG",
			IssueNumber: 4,
			ActorEmail:  "owner@traceline.dev",
			ActionType:  "ISSUE_CREATED",
			Body:        "Issue 'Harden Redis WebSocket ticket & pub/sub fan-out' created",
			Metadata:    map[string]any{"issue_key": "ENG-4", "column_name": "In Progress", "priority": "urgent"},
			CreatedAt:   baseNow.Add(-4 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("activity", "acme", "issue-eng-5-moved"),
			EntityType:  "issue",
			EntityKey:   "issue:ENG:5",
			ProjectKey:  "ENG",
			IssueNumber: 5,
			ActorEmail:  "member@traceline.dev",
			ActionType:  "ISSUE_MOVED",
			Body:        "Moved ENG-5 from Todo to In Progress",
			Metadata:    map[string]any{"issue_key": "ENG-5", "from_column": "Todo", "to_column": "In Progress"},
			CreatedAt:   baseNow.Add(-2 * 24 * time.Hour),
		},
		{
			ID:          deterministicID("activity", "acme", "comment-web-2-added"),
			EntityType:  "issue",
			EntityKey:   "issue:WEB:2",
			ProjectKey:  "WEB",
			IssueNumber: 2,
			ActorEmail:  "member@traceline.dev",
			ActionType:  "COMMENT_ADDED",
			Body:        "Notice ENG In Progress is currently at 3/3 WIP capacity — great test case for the limit badge.",
			Metadata:    map[string]any{"issue_key": "WEB-2", "comment_id": deterministicID("comment", "acme", "WEB", "2", "1")},
			CreatedAt:   baseNow.Add(-12 * time.Hour),
		},
	}

	return seedPlan{
		Users:      users,
		Workspace:  ws,
		Projects:   projects,
		Columns:    columns,
		Cycles:     cycles,
		Labels:     labels,
		Issues:     issues,
		Comments:   comments,
		Activities: activities,
	}
}

func runSeed(ctx context.Context, pool *pgxpool.Pool, plan seedPlan, passwordHash string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := applySeedPlan(ctx, tx, plan, passwordHash); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit seed transaction: %w", err)
	}
	return nil
}

func applySeedPlan(ctx context.Context, tx seedTx, plan seedPlan, passwordHash string) error {
	userIDs := make(map[string]string, len(plan.Users))
	for _, u := range plan.Users {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, password_hash, full_name, auth_provider)
			VALUES ($1, $2, $3, $4, 'local')
			ON CONFLICT DO NOTHING
		`, u.ID, u.Email, passwordHash, u.FullName); err != nil {
			return fmt.Errorf("upsert user %s: %w", u.Email, err)
		}

		var resolvedID string
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE LOWER(email) = LOWER($1) LIMIT 1`, u.Email).Scan(&resolvedID); err != nil {
			return fmt.Errorf("resolve user %s: %w", u.Email, err)
		}
		userIDs[u.Email] = resolvedID
	}

	ownerID := userIDs[plan.Workspace.OwnerEmail]
	if _, err := tx.Exec(ctx, `
		INSERT INTO workspaces (id, name, slug, owner_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (slug) DO NOTHING
	`, plan.Workspace.ID, plan.Workspace.Name, plan.Workspace.Slug, ownerID); err != nil {
		return fmt.Errorf("upsert workspace %s: %w", plan.Workspace.Slug, err)
	}

	var workspaceID string
	if err := tx.QueryRow(ctx, `SELECT id FROM workspaces WHERE slug = $1 LIMIT 1`, plan.Workspace.Slug).Scan(&workspaceID); err != nil {
		return fmt.Errorf("resolve workspace %s: %w", plan.Workspace.Slug, err)
	}

	for _, u := range plan.Users {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_members (workspace_id, user_id, role)
			VALUES ($1, $2, $3)
			ON CONFLICT (workspace_id, user_id) DO NOTHING
		`, workspaceID, userIDs[u.Email], u.Role); err != nil {
			return fmt.Errorf("upsert workspace member %s: %w", u.Email, err)
		}
	}

	projectIDs := make(map[string]string, len(plan.Projects))
	for _, p := range plan.Projects {
		if _, err := tx.Exec(ctx, `
			INSERT INTO projects (id, workspace_id, name, key, description, issue_seq, accent_color)
			VALUES ($1, $2, $3, $4, $5, 0, $6)
			ON CONFLICT (workspace_id, key) DO NOTHING
		`, p.ID, workspaceID, p.Name, p.Key, p.Description, p.AccentColor); err != nil {
			return fmt.Errorf("upsert project %s: %w", p.Key, err)
		}

		var resolvedProjID string
		if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE workspace_id = $1 AND key = $2 LIMIT 1`, workspaceID, p.Key).Scan(&resolvedProjID); err != nil {
			return fmt.Errorf("resolve project %s: %w", p.Key, err)
		}
		projectIDs[p.Key] = resolvedProjID
	}

	columnIDs := make(map[string]string, len(plan.Columns))
	for _, col := range plan.Columns {
		projID := projectIDs[col.ProjectKey]
		if _, err := tx.Exec(ctx, `
			INSERT INTO columns (id, workspace_id, project_id, name, category, position, wip_limit)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (project_id, name) DO NOTHING
		`, col.ID, workspaceID, projID, col.Name, col.Category, col.Position, col.WipLimit); err != nil {
			return fmt.Errorf("upsert column %s/%s: %w", col.ProjectKey, col.Name, err)
		}

		var resolvedColID string
		if err := tx.QueryRow(ctx, `SELECT id FROM columns WHERE project_id = $1 AND name = $2 LIMIT 1`, projID, col.Name).Scan(&resolvedColID); err != nil {
			return fmt.Errorf("resolve column %s/%s: %w", col.ProjectKey, col.Name, err)
		}
		columnIDs[col.ProjectKey+":"+col.Name] = resolvedColID
	}

	cycleIDs := make(map[string]string, len(plan.Cycles))
	for _, cyc := range plan.Cycles {
		projID := projectIDs[cyc.ProjectKey]
		resolvedCycleID, err := upsertCycle(ctx, tx, workspaceID, projID, cyc)
		if err != nil {
			return err
		}
		cycleIDs[cyc.ProjectKey+":"+cyc.Name] = resolvedCycleID
	}

	labelIDs := make(map[string]string, len(plan.Labels))
	for _, lbl := range plan.Labels {
		if _, err := tx.Exec(ctx, `
			INSERT INTO labels (id, workspace_id, name, color_hex)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (workspace_id, name) DO NOTHING
		`, lbl.ID, workspaceID, lbl.Name, lbl.ColorHex); err != nil {
			return fmt.Errorf("upsert label %s: %w", lbl.Name, err)
		}

		var resolvedLabelID string
		if err := tx.QueryRow(ctx, `SELECT id FROM labels WHERE workspace_id = $1 AND name = $2 LIMIT 1`, workspaceID, lbl.Name).Scan(&resolvedLabelID); err != nil {
			return fmt.Errorf("resolve label %s: %w", lbl.Name, err)
		}
		labelIDs[lbl.Name] = resolvedLabelID
	}

	issueIDs := make(map[string]string, len(plan.Issues))
	for _, iss := range plan.Issues {
		projID := projectIDs[iss.ProjectKey]
		colID := columnIDs[iss.ProjectKey+":"+iss.ColumnName]
		reporterID := userIDs[iss.ReporterEmail]

		var cycleID *string
		if iss.CycleName != "" {
			if cid, ok := cycleIDs[iss.ProjectKey+":"+iss.CycleName]; ok {
				cycleID = &cid
			}
		}

		var assigneeID *string
		if iss.AssigneeEmail != "" {
			if aid, ok := userIDs[iss.AssigneeEmail]; ok {
				assigneeID = &aid
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO issues (
				id, workspace_id, project_id, column_id, cycle_id,
				number, title, description, priority, assignee_id, reporter_id,
				position, version, due_date, estimate_points
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, $13, $14)
			ON CONFLICT DO NOTHING
		`, iss.ID, workspaceID, projID, colID, cycleID,
			iss.Number, iss.Title, iss.Description, iss.Priority, assigneeID, reporterID,
			iss.Position, iss.DueDate, iss.EstimatePoints); err != nil {
			return fmt.Errorf("upsert issue %s-%d: %w", iss.ProjectKey, iss.Number, err)
		}

		var resolvedIssueID string
		if err := tx.QueryRow(ctx, `SELECT id FROM issues WHERE project_id = $1 AND number = $2 LIMIT 1`, projID, iss.Number).Scan(&resolvedIssueID); err != nil {
			return fmt.Errorf("resolve issue %s-%d: %w", iss.ProjectKey, iss.Number, err)
		}
		issueKey := fmt.Sprintf("%s:%d", iss.ProjectKey, iss.Number)
		issueIDs[issueKey] = resolvedIssueID

		for _, lblName := range iss.Labels {
			lblID := labelIDs[lblName]
			if _, err := tx.Exec(ctx, `
				INSERT INTO issue_labels (workspace_id, issue_id, label_id)
				VALUES ($1, $2, $3)
				ON CONFLICT (issue_id, label_id) DO NOTHING
			`, workspaceID, resolvedIssueID, lblID); err != nil {
				return fmt.Errorf("attach label %s to %s-%d: %w", lblName, iss.ProjectKey, iss.Number, err)
			}
		}
	}

	for _, p := range plan.Projects {
		projID := projectIDs[p.Key]
		if _, err := tx.Exec(ctx, `
			UPDATE projects
			SET issue_seq = GREATEST(issue_seq, COALESCE((SELECT MAX(number) FROM issues WHERE project_id = $1), 0))
			WHERE id = $1
		`, projID); err != nil {
			return fmt.Errorf("sync issue_seq for project %s: %w", p.Key, err)
		}
	}

	for _, cmt := range plan.Comments {
		issueID := issueIDs[fmt.Sprintf("%s:%d", cmt.ProjectKey, cmt.IssueNumber)]
		authorID := userIDs[cmt.AuthorEmail]
		if _, err := tx.Exec(ctx, `
			INSERT INTO comments (id, workspace_id, issue_id, author_id, body, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $6)
			ON CONFLICT (id) DO NOTHING
		`, cmt.ID, workspaceID, issueID, authorID, cmt.Body, cmt.CreatedAt); err != nil {
			return fmt.Errorf("upsert comment %s: %w", cmt.ID, err)
		}
	}

	for _, act := range plan.Activities {
		actorID := userIDs[act.ActorEmail]
		var issueID *string
		var entityID *string

		switch act.EntityType {
		case "workspace":
			entityID = &workspaceID
		case "member":
			if uid, ok := userIDs[strings.TrimPrefix(act.EntityKey, "user:")]; ok {
				entityID = &uid
			}
		case "project":
			if pid, ok := projectIDs[act.ProjectKey]; ok {
				entityID = &pid
			}
		case "cycle":
			cycName := strings.TrimPrefix(act.EntityKey, "cycle:"+act.ProjectKey+":")
			if cid, ok := cycleIDs[act.ProjectKey+":"+cycName]; ok {
				entityID = &cid
			}
		case "issue":
			if iid, ok := issueIDs[fmt.Sprintf("%s:%d", act.ProjectKey, act.IssueNumber)]; ok {
				issueID = &iid
				entityID = &iid
			}
		}

		metaJSON, err := json.Marshal(act.Metadata)
		if err != nil {
			metaJSON = []byte("{}")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (id) DO NOTHING
		`, act.ID, workspaceID, issueID, act.EntityType, entityID, actorID, act.ActionType, act.Body, metaJSON, act.CreatedAt); err != nil {
			return fmt.Errorf("upsert activity_log %s: %w", act.ID, err)
		}
	}

	return nil
}

func upsertCycle(ctx context.Context, tx seedTx, workspaceID, projectID string, cyc seedCycle) (string, error) {
	var existingID string
	var lookupErr error

	if cyc.Status == "active" {
		// Respect uq_cycles_one_active_per_project: reuse any existing active cycle on this project.
		lookupErr = tx.QueryRow(ctx, `
			SELECT id FROM cycles
			WHERE workspace_id = $1 AND project_id = $2 AND status = 'active'
			LIMIT 1
		`, workspaceID, projectID).Scan(&existingID)
	} else {
		lookupErr = tx.QueryRow(ctx, `
			SELECT id FROM cycles
			WHERE workspace_id = $1 AND project_id = $2 AND name = $3
			LIMIT 1
		`, workspaceID, projectID, cyc.Name).Scan(&existingID)
	}

	if lookupErr == nil && existingID != "" {
		return existingID, nil
	}
	if lookupErr != nil && !errors.Is(lookupErr, pgx.ErrNoRows) {
		return "", fmt.Errorf("lookup cycle %s/%s: %w", cyc.ProjectKey, cyc.Name, lookupErr)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO cycles (id, workspace_id, project_id, name, start_date, end_date, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT DO NOTHING
	`, cyc.ID, workspaceID, projectID, cyc.Name, cyc.StartDate, cyc.EndDate, cyc.Status); err != nil {
		return "", fmt.Errorf("insert cycle %s/%s: %w", cyc.ProjectKey, cyc.Name, err)
	}

	if cyc.Status == "active" {
		if err := tx.QueryRow(ctx, `
			SELECT id FROM cycles
			WHERE workspace_id = $1 AND project_id = $2 AND status = 'active'
			LIMIT 1
		`, workspaceID, projectID).Scan(&existingID); err != nil {
			return "", fmt.Errorf("resolve active cycle %s/%s: %w", cyc.ProjectKey, cyc.Name, err)
		}
		return existingID, nil
	}

	if err := tx.QueryRow(ctx, `
		SELECT id FROM cycles
		WHERE workspace_id = $1 AND project_id = $2 AND name = $3
		LIMIT 1
	`, workspaceID, projectID, cyc.Name).Scan(&existingID); err != nil {
		return "", fmt.Errorf("resolve cycle %s/%s: %w", cyc.ProjectKey, cyc.Name, err)
	}
	return existingID, nil
}
