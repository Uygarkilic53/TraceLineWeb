package controllers

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
)

const readinessTimeout = 2 * time.Second

// DBPinger abstracts PostgreSQL readiness checks.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// RedisPinger abstracts Redis readiness checks.
type RedisPinger interface {
	Ping(ctx context.Context) error
}

type redisPingerAdapter struct {
	client *redis.Client
}

func (a redisPingerAdapter) Ping(ctx context.Context) error {
	return a.client.Ping(ctx).Err()
}

// HealthResponse represents the JSON payload returned by liveness endpoints.
type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

// ReadinessResponse represents the JSON payload returned by /readyz.
type ReadinessResponse struct {
	Status  string            `json:"status"`
	Service string            `json:"service"`
	Checks  map[string]string `json:"checks"`
}

// HealthController handles liveness (/health, /healthz) and readiness (/readyz) probes.
type HealthController struct {
	db              DBPinger
	redis           RedisPinger
	dbConfigured    bool
	redisConfigured bool
}

// NewHealthController constructs a HealthController using live pgxpool and Redis clients.
func NewHealthController(dbPool *pgxpool.Pool, redisClient *redis.Client, dbConfigured, redisConfigured bool) *HealthController {
	var db DBPinger
	if dbPool != nil {
		db = dbPool
	}
	var rdb RedisPinger
	if redisClient != nil {
		rdb = redisPingerAdapter{client: redisClient}
	}
	return &HealthController{
		db:              db,
		redis:           rdb,
		dbConfigured:    dbConfigured,
		redisConfigured: redisConfigured,
	}
}

// NewHealthControllerWithPingers constructs a HealthController with custom pingers for unit testing.
func NewHealthControllerWithPingers(db DBPinger, redis RedisPinger, dbConfigured, redisConfigured bool) *HealthController {
	return &HealthController{
		db:              db,
		redis:           redis,
		dbConfigured:    dbConfigured,
		redisConfigured: redisConfigured,
	}
}

// Live godoc
// @Summary Liveness health check
// @Description Returns HTTP 200 when the Traceline API process is alive.
// @Tags health
// @Produce json
// @Success 200 {object} HealthResponse "Service is alive"
// @Router /healthz [get]
func (ctrl *HealthController) Live(c echo.Context) error {
	return c.JSON(http.StatusOK, HealthResponse{
		Status:  "ok",
		Service: "traceline-api",
	})
}

// Ready godoc
// @Summary Readiness probe
// @Description Pings PostgreSQL and Redis (when configured) with a 2-second timeout and returns 503 if any configured dependency is unavailable.
// @Tags health
// @Produce json
// @Success 200 {object} ReadinessResponse "Service is ready"
// @Failure 503 {object} ReadinessResponse "One or more configured dependencies are unavailable"
// @Router /readyz [get]
func (ctrl *HealthController) Ready(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), readinessTimeout)
	defer cancel()

	checks := make(map[string]string, 2)
	ready := true

	if ctrl.dbConfigured {
		if ctrl.db == nil || ctrl.db.Ping(ctx) != nil {
			checks["postgres"] = "unavailable"
			ready = false
		} else {
			checks["postgres"] = "ok"
		}
	} else {
		checks["postgres"] = "not_configured"
	}

	if ctrl.redisConfigured {
		if ctrl.redis == nil || ctrl.redis.Ping(ctx) != nil {
			checks["redis"] = "unavailable"
			ready = false
		} else {
			checks["redis"] = "ok"
		}
	} else {
		checks["redis"] = "not_configured"
	}

	if !ready {
		return c.JSON(http.StatusServiceUnavailable, ReadinessResponse{
			Status:  "unavailable",
			Service: "traceline-api",
			Checks:  checks,
		})
	}

	return c.JSON(http.StatusOK, ReadinessResponse{
		Status:  "ok",
		Service: "traceline-api",
		Checks:  checks,
	})
}
