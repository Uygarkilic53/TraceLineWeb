package controllers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/routes"
)

type stubPinger struct {
	err         error
	sawDeadline bool
	ttl         time.Duration
}

func (s *stubPinger) Ping(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok {
		s.sawDeadline = true
		s.ttl = time.Until(deadline)
	}
	return s.err
}

func TestHealthController_Live(t *testing.T) {
	e := echo.New()
	hc := controllers.NewHealthController(nil, nil, false, false)
	routes.SetupRoutes(e, routes.RouterConfig{
		HealthController: hc,
	})

	for _, path := range []string{"/health", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)

			var body controllers.HealthResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, "ok", body.Status)
			assert.Equal(t, "traceline-api", body.Service)
		})
	}
}

func TestHealthController_Ready(t *testing.T) {
	t.Run("returns 200 when neither postgres nor redis is configured", func(t *testing.T) {
		e := echo.New()
		hc := controllers.NewHealthController(nil, nil, false, false)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "ok", body.Status)
		assert.Equal(t, "traceline-api", body.Service)
		assert.Equal(t, "not_configured", body.Checks["postgres"])
		assert.Equal(t, "not_configured", body.Checks["redis"])
	})

	t.Run("returns 200 and applies 2s deadline when postgres and redis succeed", func(t *testing.T) {
		db := &stubPinger{}
		rdb := &stubPinger{}
		e := echo.New()
		hc := controllers.NewHealthControllerWithPingers(db, rdb, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, db.sawDeadline)
		assert.True(t, rdb.sawDeadline)
		assert.LessOrEqual(t, db.ttl, 2*time.Second)
		assert.Greater(t, db.ttl, time.Duration(0))

		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "ok", body.Status)
		assert.Equal(t, "ok", body.Checks["postgres"])
		assert.Equal(t, "ok", body.Checks["redis"])
	})

	t.Run("returns 503 when postgres is configured but client is nil", func(t *testing.T) {
		rdb := &stubPinger{}
		e := echo.New()
		hc := controllers.NewHealthControllerWithPingers(nil, rdb, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "unavailable", body.Status)
		assert.Equal(t, "unavailable", body.Checks["postgres"])
		assert.Equal(t, "ok", body.Checks["redis"])
	})

	t.Run("returns 503 when redis is configured but client is nil", func(t *testing.T) {
		db := &stubPinger{}
		e := echo.New()
		hc := controllers.NewHealthControllerWithPingers(db, nil, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "unavailable", body.Status)
		assert.Equal(t, "ok", body.Checks["postgres"])
		assert.Equal(t, "unavailable", body.Checks["redis"])
	})

	t.Run("returns 503 when postgres ping fails", func(t *testing.T) {
		db := &stubPinger{err: errors.New("connection refused")}
		rdb := &stubPinger{}
		e := echo.New()
		hc := controllers.NewHealthControllerWithPingers(db, rdb, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "unavailable", body.Status)
		assert.Equal(t, "unavailable", body.Checks["postgres"])
		assert.Equal(t, "ok", body.Checks["redis"])
	})

	t.Run("returns 503 when redis ping fails", func(t *testing.T) {
		db := &stubPinger{}
		rdb := &stubPinger{err: errors.New("i/o timeout")}
		e := echo.New()
		hc := controllers.NewHealthControllerWithPingers(db, rdb, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var body controllers.ReadinessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "unavailable", body.Status)
		assert.Equal(t, "ok", body.Checks["postgres"])
		assert.Equal(t, "unavailable", body.Checks["redis"])
	})

	t.Run("typed nil pgxpool and redis client passed to NewHealthController return 503", func(t *testing.T) {
		e := echo.New()
		hc := controllers.NewHealthController(nil, nil, true, true)
		routes.SetupRoutes(e, routes.RouterConfig{HealthController: hc})

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})
}
