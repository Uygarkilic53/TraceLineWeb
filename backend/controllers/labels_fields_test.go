package controllers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/domain"
)

func TestLabelsAndIssueFields(t *testing.T) {
	app := setupIssueLifecycleTestApp(t)

	// 1. Viewer cannot create a label (403)
	rec, env := doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/labels", app.viewerToken, map[string]string{
		"name":      "Backend",
		"color_hex": "#4F46E5",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "FORBIDDEN", env.Error.Code)

	// 2. Invalid color_hex rejected (400)
	rec, env = doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/labels", app.memberToken, map[string]string{
		"name":      "Backend",
		"color_hex": "not-hex",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "INVALID_INPUT", env.Error.Code)

	// 3. Member creates two Alpha labels and Owner creates a Beta label
	rec, _ = doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/labels", app.memberToken, map[string]string{
		"name":      "Backend",
		"color_hex": "#4f46e5",
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var lblBackend domain.Label
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &lblBackend))
	assert.Equal(t, "#4F46E5", lblBackend.ColorHex)

	rec, _ = doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/labels", app.memberToken, map[string]string{
		"name":      "Urgent Fix",
		"color_hex": "#EF4444",
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var lblUrgent domain.Label
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &lblUrgent))

	// Duplicate label name -> 409 LABEL_NAME_IN_USE
	rec, env = doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/labels", app.memberToken, map[string]string{
		"name": "backend",
	})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "LABEL_NAME_IN_USE", env.Error.Code)

	// Beta label
	betaLblRec, _ := doRequest(app.e, http.MethodPost, "/api/v1/workspaces/beta-corp/labels", app.otherWSToken, map[string]string{
		"name":      "Beta Only",
		"color_hex": "#10B981",
	})
	require.Equal(t, http.StatusCreated, betaLblRec.Code)
	var lblBeta domain.Label
	require.NoError(t, json.Unmarshal(betaLblRec.Body.Bytes(), &lblBeta))

	// 4. Create issue with cross-tenant Beta label ID -> 400 INVALID_INPUT
	rec, env = doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", app.projAlpha.ID), app.memberToken, map[string]interface{}{
		"title":     "Cross-tenant label attempt",
		"column_id": app.colAlpha.ID,
		"label_ids": []string{lblBeta.ID},
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "INVALID_INPUT", env.Error.Code)

	// 5. Out-of-range estimate_points -> 400
	rec, env = doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", app.projAlpha.ID), app.memberToken, map[string]interface{}{
		"title":           "Too many points",
		"column_id":       app.colAlpha.ID,
		"estimate_points": 150,
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "INVALID_INPUT", env.Error.Code)

	// 6. Create issue with valid estimate_points, due_date (YYYY-MM-DD), and label_ids
	rec, _ = doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", app.projAlpha.ID), app.memberToken, map[string]interface{}{
		"title":           "Full Metadata Issue",
		"column_id":       app.colAlpha.ID,
		"estimate_points": 8,
		"due_date":        "2026-12-20",
		"label_ids":       []string{lblBackend.ID, lblUrgent.ID},
	})
	require.Equal(t, http.StatusCreated, rec.Code, "body=%s", rec.Body.String())
	var created domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotNil(t, created.EstimatePoints)
	assert.Equal(t, 8, *created.EstimatePoints)
	require.NotNil(t, created.DueDate)
	assert.Equal(t, "2026-12-20", created.DueDate.Format("2006-01-02"))
	require.Len(t, created.Labels, 2)

	// 7. Update issue: clear estimate_points & due_date with explicit null, replace labels with []
	rec, _ = doRequest(app.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", created.ID), app.memberToken, map[string]interface{}{
		"version":         created.Version,
		"estimate_points": nil,
		"due_date":        nil,
		"label_ids":       []string{},
	})
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var updated domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
	assert.Nil(t, updated.EstimatePoints)
	assert.Nil(t, updated.DueDate)
	assert.Empty(t, updated.Labels)

	// 8. Update & delete label + cross-tenant label delete check
	patchLblRec, _ := doRequest(app.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/labels/%s", lblBackend.ID), app.memberToken, map[string]string{
		"name":      "API",
		"color_hex": "#2563EB",
	})
	require.Equal(t, http.StatusOK, patchLblRec.Code)

	crossDelRec, _ := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/labels/%s", lblBeta.ID), app.ownerToken, nil)
	assert.Equal(t, http.StatusNotFound, crossDelRec.Code)

	delLblRec, _ := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/labels/%s", lblBackend.ID), app.memberToken, nil)
	assert.Equal(t, http.StatusNoContent, delLblRec.Code)
}
