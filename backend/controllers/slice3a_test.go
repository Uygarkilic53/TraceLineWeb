package controllers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/domain"
	"traceline/internal/project"
)

func TestSlice3A_MemberManagement_HTTP(t *testing.T) {
	t.Run("POST /members validation, RBAC, and activity log", func(t *testing.T) {
		s := setupSlice2TestApp(t)

		outsider := &domain.User{
			ID:        uuid.New().String(),
			Email:     "newjoiner@alpha.com",
			FullName:  "New Joiner",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.repo.SetUser(outsider)

		tests := []struct {
			name           string
			token          string
			body           map[string]string
			expectedStatus int
			expectedCode   string
		}{
			{
				name:           "member cannot add member -> 403",
				token:          s.memberToken,
				body:           map[string]string{"email": outsider.Email, "role": "member"},
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "viewer cannot add member -> 403",
				token:          s.viewerToken,
				body:           map[string]string{"email": outsider.Email, "role": "member"},
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "cannot assign owner role on add -> 400",
				token:          s.ownerToken,
				body:           map[string]string{"email": outsider.Email, "role": "owner"},
				expectedStatus: http.StatusBadRequest,
				expectedCode:   "INVALID_INPUT",
			},
			{
				name:           "unknown email returns 404 USER_NOT_FOUND",
				token:          s.adminToken,
				body:           map[string]string{"email": "missing@alpha.com", "role": "member"},
				expectedStatus: http.StatusNotFound,
				expectedCode:   "USER_NOT_FOUND",
			},
			{
				name:           "already member returns 409 ALREADY_MEMBER",
				token:          s.ownerToken,
				body:           map[string]string{"email": s.memberUser.Email, "role": "admin"},
				expectedStatus: http.StatusConflict,
				expectedCode:   "ALREADY_MEMBER",
			},
			{
				name:           "admin adds existing user -> 201",
				token:          s.adminToken,
				body:           map[string]string{"email": "  " + outsider.Email + " ", "role": "member"},
				expectedStatus: http.StatusCreated,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec, env := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/members", tc.token, tc.body)
				assert.Equal(t, tc.expectedStatus, rec.Code, "Body: %s", rec.Body.String())
				if tc.expectedCode != "" {
					assert.Equal(t, tc.expectedCode, env.Error.Code)
				}
				if tc.expectedStatus == http.StatusCreated {
					var added map[string]interface{}
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &added))
					assert.Equal(t, outsider.ID, added["id"])
					assert.Equal(t, outsider.ID, added["user_id"])
					assert.Equal(t, outsider.ID, added["userId"])
					assert.Equal(t, "member", added["role"])

					var foundLog *domain.ActivityLog
					for _, l := range s.repo.activityLogs {
						if l.ActionType == "MEMBER_ADDED" && l.EntityID != nil && *l.EntityID == outsider.ID {
							foundLog = l
						}
					}
					require.NotNil(t, foundLog)
					assert.Equal(t, "member", foundLog.EntityType)
					assert.Equal(t, outsider.Email, foundLog.Metadata["email"])
					assert.Equal(t, outsider.FullName, foundLog.Metadata["full_name"])
					assert.Equal(t, "member", foundLog.Metadata["role"])
				}
			})
		}
	})

	t.Run("PATCH /members/:userId and DELETE /members/:userId RBAC, last-owner, and issue unassignment", func(t *testing.T) {
		s := setupSlice2TestApp(t)

		// Create an issue assigned to memberUser in Alpha and another in Beta (to check tenant scoping)
		recIss, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID), s.ownerToken, controllers.CreateIssueRequest{
			Title:      "Assigned to member",
			ColumnID:   s.colAlpha.ID,
			AssigneeID: &s.memberUser.ID,
		})
		require.Equal(t, http.StatusCreated, recIss.Code)
		var alphaIssue domain.IssueDetail
		require.NoError(t, json.Unmarshal(recIss.Body.Bytes(), &alphaIssue))
		require.NotNil(t, alphaIssue.AssigneeID)
		assert.Equal(t, s.memberUser.ID, *alphaIssue.AssigneeID)

		// RBAC & Last Owner checks on PATCH /members/:userId
		patchTests := []struct {
			name           string
			token          string
			targetUserID   string
			role           string
			expectedStatus int
			expectedCode   string
		}{
			{
				name:           "member cannot patch role -> 403",
				token:          s.memberToken,
				targetUserID:   s.viewerUser.ID,
				role:           domain.RoleMember,
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "admin cannot modify owner -> 403",
				token:          s.adminToken,
				targetUserID:   s.ownerUser.ID,
				role:           domain.RoleAdmin,
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "admin cannot promote member to owner -> 403",
				token:          s.adminToken,
				targetUserID:   s.memberUser.ID,
				role:           domain.RoleOwner,
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "last owner cannot demote self -> 400 LAST_OWNER_REQUIRED",
				token:          s.ownerToken,
				targetUserID:   s.ownerUser.ID,
				role:           domain.RoleAdmin,
				expectedStatus: http.StatusBadRequest,
				expectedCode:   "LAST_OWNER_REQUIRED",
			},
			{
				name:           "owner promotes admin to owner -> 200",
				token:          s.ownerToken,
				targetUserID:   s.adminUser.ID,
				role:           domain.RoleOwner,
				expectedStatus: http.StatusOK,
			},
			{
				name:           "owner can demote second owner when two owners exist -> 200",
				token:          s.ownerToken,
				targetUserID:   s.adminUser.ID,
				role:           domain.RoleAdmin,
				expectedStatus: http.StatusOK,
			},
		}

		for _, tc := range patchTests {
			t.Run(tc.name, func(t *testing.T) {
				path := fmt.Sprintf("/api/v1/workspaces/alpha-corp/members/%s", tc.targetUserID)
				rec, env := doRequest(s.e, http.MethodPatch, path, tc.token, controllers.UpdateMemberRoleRequest{Role: tc.role})
				assert.Equal(t, tc.expectedStatus, rec.Code, "Body: %s", rec.Body.String())
				if tc.expectedCode != "" {
					assert.Equal(t, tc.expectedCode, env.Error.Code)
				}
			})
		}

		// DELETE /members/:userId checks
		deleteTests := []struct {
			name           string
			token          string
			targetUserID   string
			expectedStatus int
			expectedCode   string
		}{
			{
				name:           "member cannot delete viewer -> 403",
				token:          s.memberToken,
				targetUserID:   s.viewerUser.ID,
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "admin cannot delete owner -> 403",
				token:          s.adminToken,
				targetUserID:   s.ownerUser.ID,
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "last owner cannot delete self -> 400 LAST_OWNER_REQUIRED",
				token:          s.ownerToken,
				targetUserID:   s.ownerUser.ID,
				expectedStatus: http.StatusBadRequest,
				expectedCode:   "LAST_OWNER_REQUIRED",
			},
			{
				name:           "admin deletes member -> 204 and unassigns issues",
				token:          s.adminToken,
				targetUserID:   s.memberUser.ID,
				expectedStatus: http.StatusNoContent,
			},
		}

		for _, tc := range deleteTests {
			t.Run(tc.name, func(t *testing.T) {
				path := fmt.Sprintf("/api/v1/workspaces/alpha-corp/members/%s", tc.targetUserID)
				rec, env := doRequest(s.e, http.MethodDelete, path, tc.token, nil)
				assert.Equal(t, tc.expectedStatus, rec.Code, "Body: %s", rec.Body.String())
				if tc.expectedCode != "" {
					assert.Equal(t, tc.expectedCode, env.Error.Code)
				}
			})
		}

		// Verify removed member's issue was unassigned and MEMBER_REMOVED was logged
		updatedIss, err := s.repo.GetIssueByID(context.Background(), s.wsAlpha.ID, alphaIssue.ID)
		require.NoError(t, err)
		assert.Nil(t, updatedIss.AssigneeID)

		var removedLog *domain.ActivityLog
		for _, l := range s.repo.activityLogs {
			if l.ActionType == "MEMBER_REMOVED" && l.EntityID != nil && *l.EntityID == s.memberUser.ID {
				removedLog = l
			}
		}
		require.NotNil(t, removedLog)
		assert.Equal(t, "member", removedLog.EntityType)
		assert.Equal(t, s.memberUser.Email, removedLog.Metadata["email"])
		assert.Equal(t, s.memberUser.FullName, removedLog.Metadata["full_name"])
		assert.Equal(t, domain.RoleMember, removedLog.Metadata["role"])
	})
}

func TestSlice3A_MoveIssue_HTTP(t *testing.T) {
	s := setupSlice2TestApp(t)

	// Create a dedicated project so we have clean columns and can set a WIP limit
	projSvc := project.NewService(s.repo)
	proj, err := projSvc.CreateProject(context.Background(), s.wsAlpha.ID, s.ownerUser.ID, project.CreateProjectInput{
		Name: "Kanban Move",
		Key:  "MOV",
	})
	require.NoError(t, err)
	cols, err := s.repo.GetColumnsByProjectID(context.Background(), s.wsAlpha.ID, proj.ID)
	require.NoError(t, err)
	require.Len(t, cols, 4)

	backlogCol := cols[0]
	todoCol := cols[1]
	inProgCol := cols[2]
	// Set WIP limit of 1 on In Progress
	s.repo.columns[inProgCol.ID].WipLimit = 1

	createTask := func(title, colID string) domain.IssueDetail {
		rec, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", proj.ID), s.memberToken, controllers.CreateIssueRequest{
			Title:    title,
			ColumnID: colID,
		})
		require.Equal(t, http.StatusCreated, rec.Code, "Body: %s", rec.Body.String())
		var iss domain.IssueDetail
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &iss))
		return iss
	}

	iss1 := createTask("Task 1", backlogCol.ID) // pos 1000
	iss2 := createTask("Task 2", backlogCol.ID) // pos 2000
	_ = createTask("WIP Occupant", inProgCol.ID)

	t.Run("viewer cannot move issue -> 403", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss1.ID), s.viewerToken, map[string]interface{}{
			"target_column_id": todoCol.ID,
			"new_position":     500.0,
			"version":          iss1.Version,
		})
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "FORBIDDEN", env.Error.Code)
	})

	t.Run("same-column reorder increments version and does NOT append ISSUE_MOVED log", func(t *testing.T) {
		beforeLogs, err := s.repo.GetIssueActivityLogs(context.Background(), s.wsAlpha.ID, iss1.ID)
		require.NoError(t, err)

		rec, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss1.ID), s.memberToken, map[string]interface{}{
			"target_column_id": backlogCol.ID,
			"new_position":     2500.0,
			"version":          iss1.Version,
		})
		require.Equal(t, http.StatusOK, rec.Code, "Body: %s", rec.Body.String())

		var res domain.MoveIssueResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, 2, res.Issue.Version)
		assert.Equal(t, 2500.0, res.Issue.Position)
		assert.False(t, res.Rebalanced)
		iss1 = *res.Issue

		afterLogs, err := s.repo.GetIssueActivityLogs(context.Background(), s.wsAlpha.ID, iss1.ID)
		require.NoError(t, err)
		assert.Len(t, afterLogs, len(beforeLogs))
	})

	t.Run("stale version returns 409 VERSION_CONFLICT with current_issue", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss1.ID), s.memberToken, map[string]interface{}{
			"target_column_id": todoCol.ID,
			"new_position":     1000.0,
			"version":          1, // stale, current is 2
		})
		require.Equal(t, http.StatusConflict, rec.Code, "Body: %s", rec.Body.String())
		assert.Equal(t, "VERSION_CONFLICT", env.Error.Code)
		curIssue, ok := env.Error.Details["current_issue"].(map[string]interface{})
		require.True(t, ok, "expected details.current_issue in %+v", env.Error.Details)
		assert.Equal(t, float64(2), curIssue["version"])
		assert.Equal(t, iss1.ID, curIssue["id"])
	})

	t.Run("moving into column at WIP limit returns 422 WIP_LIMIT_EXCEEDED", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss1.ID), s.memberToken, map[string]interface{}{
			"target_column_id": inProgCol.ID,
			"new_position":     2000.0,
			"version":          iss1.Version,
		})
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "Body: %s", rec.Body.String())
		assert.Equal(t, "WIP_LIMIT_EXCEEDED", env.Error.Code)
		assert.Contains(t, env.Error.Message, inProgCol.Name)
	})

	t.Run("cross-column move logs ISSUE_MOVED and triggers rebalance when gap < 0.0001", func(t *testing.T) {
		// Move iss2 to todoCol at 1000.0
		rec2, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss2.ID), s.memberToken, map[string]interface{}{
			"target_column_id": todoCol.ID,
			"new_position":     1000.0,
			"version":          iss2.Version,
		})
		require.Equal(t, http.StatusOK, rec2.Code, "Body: %s", rec2.Body.String())

		// Verify ISSUE_MOVED log
		logs2, err := s.repo.GetIssueActivityLogs(context.Background(), s.wsAlpha.ID, iss2.ID)
		require.NoError(t, err)
		var movedLog *domain.ActivityLog
		for _, l := range logs2 {
			if l.ActionType == "ISSUE_MOVED" {
				movedLog = l
			}
		}
		require.NotNil(t, movedLog)
		assert.Equal(t, backlogCol.ID, movedLog.Metadata["from_column_id"])
		assert.Equal(t, todoCol.ID, movedLog.Metadata["to_column_id"])

		// Move iss1 into todoCol within 0.00005 of iss2 (1000.0) -> triggers rebalance!
		rec1, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/move", iss1.ID), s.memberToken, map[string]interface{}{
			"targetColumnId": todoCol.ID,
			"newPosition":    1000.00005,
			"version":        iss1.Version,
		})
		require.Equal(t, http.StatusOK, rec1.Code, "Body: %s", rec1.Body.String())

		var moveRes domain.MoveIssueResult
		require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &moveRes))
		assert.True(t, moveRes.Rebalanced)
		require.Len(t, moveRes.ColumnPositions, 2)
		assert.Equal(t, 1000.0, moveRes.ColumnPositions[0].Position)
		assert.Equal(t, 2000.0, moveRes.ColumnPositions[1].Position)
	})
}

func TestSlice3A_UpdateIssue_HTTP(t *testing.T) {
	s := setupSlice2TestApp(t)

	cols, err := s.repo.GetColumnsByProjectID(context.Background(), s.wsAlpha.ID, s.projAlpha.ID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cols), 3)
	colTodo := cols[1]
	colInProg := cols[2]
	s.repo.columns[colInProg.ID].WipLimit = 1

	// Create occupant in colInProg
	recOcc, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID), s.memberToken, controllers.CreateIssueRequest{
		Title:    "In Progress Occupant",
		ColumnID: colInProg.ID,
	})
	require.Equal(t, http.StatusCreated, recOcc.Code)

	// Create target issue assigned to memberUser
	recCreate, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID), s.memberToken, controllers.CreateIssueRequest{
		Title:      "Original Title",
		ColumnID:   s.colAlpha.ID,
		Priority:   "low",
		AssigneeID: &s.memberUser.ID,
	})
	require.Equal(t, http.StatusCreated, recCreate.Code)
	var iss domain.IssueDetail
	require.NoError(t, json.Unmarshal(recCreate.Body.Bytes(), &iss))

	t.Run("viewer cannot update issue -> 403", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.viewerToken, map[string]interface{}{
			"title":   "Viewer Edit",
			"version": iss.Version,
		})
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "FORBIDDEN", env.Error.Code)
	})

	t.Run("partial update changes title, priority, column, and clears assignee_id to null with logs", func(t *testing.T) {
		rec, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.memberToken, map[string]interface{}{
			"title":       "Updated Title",
			"priority":    "urgent",
			"assignee_id": nil,
			"column_id":   colTodo.ID,
			"version":     iss.Version,
		})
		require.Equal(t, http.StatusOK, rec.Code, "Body: %s", rec.Body.String())

		var updated domain.IssueDetail
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
		assert.Equal(t, "Updated Title", updated.Title)
		assert.Equal(t, "urgent", updated.Priority)
		assert.Nil(t, updated.AssigneeID)
		assert.Equal(t, colTodo.ID, updated.ColumnID)
		assert.Equal(t, 2, updated.Version)
		iss = updated

		logs, err := s.repo.GetIssueActivityLogs(context.Background(), s.wsAlpha.ID, iss.ID)
		require.NoError(t, err)
		actionTypes := make(map[string]bool)
		for _, l := range logs {
			actionTypes[l.ActionType] = true
		}
		assert.True(t, actionTypes["ISSUE_MOVED"])
		assert.True(t, actionTypes["PRIORITY_CHANGED"])
		assert.True(t, actionTypes["ASSIGNEE_CHANGED"])
		assert.True(t, actionTypes["ISSUE_UPDATED"])
	})

	t.Run("omitting assignee_id preserves existing assignee when reassigned", func(t *testing.T) {
		// Assign to admin first
		recAssign, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.memberToken, map[string]interface{}{
			"assigneeId": s.adminUser.ID,
			"version":    iss.Version,
		})
		require.Equal(t, http.StatusOK, recAssign.Code)
		require.NoError(t, json.Unmarshal(recAssign.Body.Bytes(), &iss))
		require.NotNil(t, iss.AssigneeID)
		assert.Equal(t, s.adminUser.ID, *iss.AssigneeID)

		// Patch only title without assignee_id
		recTitle, _ := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.memberToken, map[string]interface{}{
			"title":   "Second Title",
			"version": iss.Version,
		})
		require.Equal(t, http.StatusOK, recTitle.Code)
		require.NoError(t, json.Unmarshal(recTitle.Body.Bytes(), &iss))
		require.NotNil(t, iss.AssigneeID)
		assert.Equal(t, s.adminUser.ID, *iss.AssigneeID)
	})

	t.Run("stale version returns 409 VERSION_CONFLICT with current_issue", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.memberToken, map[string]interface{}{
			"title":   "Stale Edit",
			"version": 1,
		})
		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "VERSION_CONFLICT", env.Error.Code)
		curIssue, ok := env.Error.Details["current_issue"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, float64(iss.Version), curIssue["version"])
	})

	t.Run("column change into full WIP limit column returns 422 WIP_LIMIT_EXCEEDED", func(t *testing.T) {
		rec, env := doRequest(s.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), s.memberToken, map[string]interface{}{
			"column_id": colInProg.ID,
			"version":   iss.Version,
		})
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, "WIP_LIMIT_EXCEEDED", env.Error.Code)
	})
}

func TestSlice3A_InvitationsAndNotifications_HTTP(t *testing.T) {
	t.Run("invitation creation RBAC, validation, 404/409, and listing", func(t *testing.T) {
		s := setupSlice2TestApp(t)

		invitee := &domain.User{
			ID:        uuid.New().String(),
			Email:     "invitee@alpha.com",
			FullName:  "Invited User",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.repo.SetUser(invitee)

		tests := []struct {
			name           string
			token          string
			body           map[string]string
			expectedStatus int
			expectedCode   string
		}{
			{
				name:           "member cannot invite -> 403",
				token:          s.memberToken,
				body:           map[string]string{"email": invitee.Email, "role": "member"},
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "viewer cannot invite -> 403",
				token:          s.viewerToken,
				body:           map[string]string{"email": invitee.Email, "role": "member"},
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
			{
				name:           "owner role rejected -> 400",
				token:          s.ownerToken,
				body:           map[string]string{"email": invitee.Email, "role": "owner"},
				expectedStatus: http.StatusBadRequest,
				expectedCode:   "INVALID_INPUT",
			},
			{
				name:           "unknown email returns 404 USER_NOT_FOUND",
				token:          s.adminToken,
				body:           map[string]string{"email": "missing@alpha.com", "role": "member"},
				expectedStatus: http.StatusNotFound,
				expectedCode:   "USER_NOT_FOUND",
			},
			{
				name:           "already member returns 409 ALREADY_MEMBER",
				token:          s.ownerToken,
				body:           map[string]string{"email": s.memberUser.Email, "role": "admin"},
				expectedStatus: http.StatusConflict,
				expectedCode:   "ALREADY_MEMBER",
			},
			{
				name:           "admin creates pending invitation -> 201",
				token:          s.adminToken,
				body:           map[string]string{"email": "  " + strings.ToUpper(invitee.Email) + " ", "role": "member"},
				expectedStatus: http.StatusCreated,
			},
			{
				name:           "duplicate pending invitation returns 409 INVITATION_PENDING",
				token:          s.ownerToken,
				body:           map[string]string{"email": invitee.Email, "role": "admin"},
				expectedStatus: http.StatusConflict,
				expectedCode:   "INVITATION_PENDING",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec, env := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/invitations", tc.token, tc.body)
				assert.Equal(t, tc.expectedStatus, rec.Code, "Body: %s", rec.Body.String())
				if tc.expectedCode != "" {
					assert.Equal(t, tc.expectedCode, env.Error.Code)
				}
				if tc.expectedStatus == http.StatusCreated {
					var inv map[string]interface{}
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &inv))
					assert.Equal(t, "pending", inv["status"])
					assert.Equal(t, "member", inv["role"])
					assert.Equal(t, invitee.ID, inv["invitee_id"])
					assert.Equal(t, invitee.ID, inv["inviteeId"])
					assert.Equal(t, s.wsAlpha.ID, inv["workspace_id"])
					assert.Equal(t, s.wsAlpha.ID, inv["workspaceId"])
				}
			})
		}

		// RBAC on GET /invitations
		recMemberList, envMemberList := doRequest(s.e, http.MethodGet, "/api/v1/workspaces/alpha-corp/invitations", s.memberToken, nil)
		assert.Equal(t, http.StatusForbidden, recMemberList.Code)
		assert.Equal(t, "FORBIDDEN", envMemberList.Error.Code)

		recAdminList, _ := doRequest(s.e, http.MethodGet, "/api/v1/workspaces/alpha-corp/invitations", s.adminToken, nil)
		require.Equal(t, http.StatusOK, recAdminList.Code)
		var list []domain.WorkspaceInvitation
		require.NoError(t, json.Unmarshal(recAdminList.Body.Bytes(), &list))
		require.Len(t, list, 1)
		assert.Equal(t, invitee.ID, list[0].InviteeID)
	})

	t.Run("accept invitation adds member, exposes workspace in ListUserWorkspaces, logs MEMBER_ADDED", func(t *testing.T) {
		s := setupSlice2TestApp(t)

		invitee := &domain.User{
			ID:        uuid.New().String(),
			Email:     "consent-accept@alpha.com",
			FullName:  "Consent Accept User",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.repo.SetUser(invitee)
		inviteeToken, err := s.tokenManager.GenerateAccessToken(invitee)
		require.NoError(t, err)

		// Create invitation for invitee
		recCreate, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/invitations", s.ownerToken, map[string]string{
			"email": invitee.Email,
			"role":  "admin",
		})
		require.Equal(t, http.StatusCreated, recCreate.Code)
		var inv domain.WorkspaceInvitation
		require.NoError(t, json.Unmarshal(recCreate.Body.Bytes(), &inv))

		// Invitee is NOT yet a member before accepting
		_, err = s.repo.GetWorkspaceMember(context.Background(), s.wsAlpha.ID, invitee.ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		// GET /api/v1/notifications for invitee shows the invitation
		recNotif, _ := doRequest(s.e, http.MethodGet, "/api/v1/notifications", inviteeToken, nil)
		require.Equal(t, http.StatusOK, recNotif.Code)
		var notifResp domain.NotificationsResponse
		require.NoError(t, json.Unmarshal(recNotif.Body.Bytes(), &notifResp))
		require.Len(t, notifResp.Invitations, 1)
		assert.Equal(t, inv.ID, notifResp.Invitations[0].ID)

		// Another user (otherWSToken) cannot accept someone else's invitation -> 404
		recOtherAccept, envOtherAccept := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/accept", inv.ID), s.otherWSToken, nil)
		assert.Equal(t, http.StatusNotFound, recOtherAccept.Code)
		assert.Equal(t, "NOT_FOUND", envOtherAccept.Error.Code)

		// Invitee accepts the invitation -> 200 AcceptInvitationResult
		recAccept, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/accept", inv.ID), inviteeToken, nil)
		require.Equal(t, http.StatusOK, recAccept.Code, "Body: %s", recAccept.Body.String())

		var acceptRes domain.AcceptInvitationResult
		require.NoError(t, json.Unmarshal(recAccept.Body.Bytes(), &acceptRes))
		require.NotNil(t, acceptRes.Workspace)
		require.NotNil(t, acceptRes.Member)
		assert.Equal(t, s.wsAlpha.ID, acceptRes.Workspace.ID)
		assert.Equal(t, domain.RoleAdmin, acceptRes.Workspace.Role)
		assert.Equal(t, invitee.ID, acceptRes.Member.ID)
		assert.Equal(t, domain.RoleAdmin, acceptRes.Member.Role)

		// Invitee is now in workspace_members and GET /api/v1/workspaces includes alpha-corp
		mem, err := s.repo.GetWorkspaceMember(context.Background(), s.wsAlpha.ID, invitee.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.RoleAdmin, mem.Role)

		recWorkspaces, _ := doRequest(s.e, http.MethodGet, "/api/v1/workspaces", inviteeToken, nil)
		require.Equal(t, http.StatusOK, recWorkspaces.Code)
		var workspaces []domain.WorkspaceWithRole
		require.NoError(t, json.Unmarshal(recWorkspaces.Body.Bytes(), &workspaces))
		require.Len(t, workspaces, 1)
		assert.Equal(t, s.wsAlpha.ID, workspaces[0].ID)

		// Notifications list is now empty
		recNotifAfter, _ := doRequest(s.e, http.MethodGet, "/api/v1/notifications", inviteeToken, nil)
		require.Equal(t, http.StatusOK, recNotifAfter.Code)
		var notifAfter domain.NotificationsResponse
		require.NoError(t, json.Unmarshal(recNotifAfter.Body.Bytes(), &notifAfter))
		assert.Empty(t, notifAfter.Invitations)

		// Verify MEMBER_ADDED activity log
		var addedLog *domain.ActivityLog
		for _, l := range s.repo.activityLogs {
			if l.ActionType == "MEMBER_ADDED" && l.EntityID != nil && *l.EntityID == invitee.ID {
				addedLog = l
			}
		}
		require.NotNil(t, addedLog)
		assert.Equal(t, s.wsAlpha.ID, addedLog.WorkspaceID)
		assert.Equal(t, "member", addedLog.EntityType)
	})

	t.Run("decline and cancel invitations do NOT add to workspace_members", func(t *testing.T) {
		s := setupSlice2TestApp(t)

		invitee := &domain.User{
			ID:        uuid.New().String(),
			Email:     "consent-decline@alpha.com",
			FullName:  "Consent Decline User",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.repo.SetUser(invitee)
		inviteeToken, err := s.tokenManager.GenerateAccessToken(invitee)
		require.NoError(t, err)

		// Create first invitation
		recCreate1, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/invitations", s.ownerToken, map[string]string{
			"email": invitee.Email,
			"role":  "member",
		})
		require.Equal(t, http.StatusCreated, recCreate1.Code)
		var inv1 domain.WorkspaceInvitation
		require.NoError(t, json.Unmarshal(recCreate1.Body.Bytes(), &inv1))

		// Another user cannot decline -> 404
		recOtherDecline, envOtherDecline := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/decline", inv1.ID), s.otherWSToken, nil)
		assert.Equal(t, http.StatusNotFound, recOtherDecline.Code)
		assert.Equal(t, "NOT_FOUND", envOtherDecline.Error.Code)

		// Invitee declines -> 200
		recDecline, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/decline", inv1.ID), inviteeToken, nil)
		require.Equal(t, http.StatusOK, recDecline.Code)

		// Verify NOT added to workspace_members
		_, err = s.repo.GetWorkspaceMember(context.Background(), s.wsAlpha.ID, invitee.ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		// Accepting an already-declined invitation -> 400 INVALID_INPUT
		recAcceptDeclined, envAcceptDeclined := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/accept", inv1.ID), inviteeToken, nil)
		assert.Equal(t, http.StatusBadRequest, recAcceptDeclined.Code)
		assert.Equal(t, "INVALID_INPUT", envAcceptDeclined.Error.Code)

		// Create second invitation, verify cross-workspace cancel isolation & cancel flow
		recCreate2, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/invitations", s.adminToken, map[string]string{
			"email": invitee.Email,
			"role":  "viewer",
		})
		require.Equal(t, http.StatusCreated, recCreate2.Code)
		var inv2 domain.WorkspaceInvitation
		require.NoError(t, json.Unmarshal(recCreate2.Body.Bytes(), &inv2))

		// Beta owner cannot cancel Alpha's invitation via beta-corp -> 404
		recCrossCancel, _ := doRequest(s.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/beta-corp/invitations/%s", inv2.ID), s.otherWSToken, nil)
		assert.Equal(t, http.StatusNotFound, recCrossCancel.Code)

		// Member cannot cancel -> 403
		recMemberCancel, _ := doRequest(s.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/invitations/%s", inv2.ID), s.memberToken, nil)
		assert.Equal(t, http.StatusForbidden, recMemberCancel.Code)

		// Alpha admin cancels -> 204
		recCancel, _ := doRequest(s.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/invitations/%s", inv2.ID), s.adminToken, nil)
		assert.Equal(t, http.StatusNoContent, recCancel.Code)

		// Invitee notifications should be empty
		recNotif, _ := doRequest(s.e, http.MethodGet, "/api/v1/notifications", inviteeToken, nil)
		require.Equal(t, http.StatusOK, recNotif.Code)
		var notifResp domain.NotificationsResponse
		require.NoError(t, json.Unmarshal(recNotif.Body.Bytes(), &notifResp))
		assert.Empty(t, notifResp.Invitations)
	})
}

func TestSlice3A_GetWorkspaceIncludesMembers_HTTP(t *testing.T) {
	s := setupSlice2TestApp(t)

	// Verify WorkspaceDetail.MarshalJSON guarantees non-nil empty [] for members and preserves Workspace fields
	emptyDetail := domain.WorkspaceDetail{
		Workspace: *s.wsBeta,
		Members:   nil,
	}
	emptyRaw, err := json.Marshal(emptyDetail)
	require.NoError(t, err)
	var emptyPayload map[string]interface{}
	require.NoError(t, json.Unmarshal(emptyRaw, &emptyPayload))
	assert.Equal(t, s.wsBeta.ID, emptyPayload["id"])
	assert.Equal(t, s.wsBeta.Name, emptyPayload["name"])
	assert.Equal(t, s.wsBeta.Slug, emptyPayload["slug"])
	assert.Equal(t, s.wsBeta.OwnerID, emptyPayload["owner_id"])
	assert.Equal(t, s.wsBeta.OwnerID, emptyPayload["ownerId"])
	assert.NotEmpty(t, emptyPayload["created_at"])
	assert.NotEmpty(t, emptyPayload["createdAt"])
	assert.NotEmpty(t, emptyPayload["updated_at"])
	assert.NotEmpty(t, emptyPayload["updatedAt"])
	emptyMembers, ok := emptyPayload["members"].([]interface{})
	require.True(t, ok, "expected members to be serialized as JSON array, got %T (%s)", emptyPayload["members"], string(emptyRaw))
	assert.Empty(t, emptyMembers)

	createInvitee := func(email, fullName string) (*domain.User, string) {
		u := &domain.User{
			ID:        uuid.New().String(),
			Email:     email,
			FullName:  fullName,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.repo.SetUser(u)
		tok, err := s.tokenManager.GenerateAccessToken(u)
		require.NoError(t, err)
		return u, tok
	}

	userA, _ := createInvitee("user-a@beta.com", "User A")
	userB, userBToken := createInvitee("user-b@beta.com", "User B")
	userC, userCToken := createInvitee("user-c@beta.com", "User C")

	fetchMembers := func() []map[string]interface{} {
		rec, _ := doRequest(s.e, http.MethodGet, "/api/v1/workspaces/beta-corp", s.otherWSToken, nil)
		require.Equal(t, http.StatusOK, rec.Code, "Body: %s", rec.Body.String())

		var raw map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		assert.Equal(t, s.wsBeta.ID, raw["id"])
		assert.Equal(t, s.wsBeta.Slug, raw["slug"])
		assert.Equal(t, s.wsBeta.OwnerID, raw["owner_id"])
		assert.Equal(t, s.wsBeta.OwnerID, raw["ownerId"])

		membersAny, ok := raw["members"].([]interface{})
		require.True(t, ok, "expected members JSON array in GET /api/v1/workspaces/beta-corp, body: %s", rec.Body.String())

		out := make([]map[string]interface{}, 0, len(membersAny))
		for _, item := range membersAny {
			m, ok := item.(map[string]interface{})
			require.True(t, ok)
			out = append(out, m)
		}
		return out
	}

	// 1. Initially, GET /api/v1/workspaces/:slug returns members containing only the workspace owner (count = 1).
	members := fetchMembers()
	require.Len(t, members, 1)
	assert.Equal(t, s.otherWSUser.ID, members[0]["id"])
	assert.Equal(t, s.otherWSUser.ID, members[0]["user_id"])
	assert.Equal(t, s.otherWSUser.FullName, members[0]["full_name"])
	assert.Equal(t, s.otherWSUser.Email, members[0]["email"])
	assert.Equal(t, domain.RoleOwner, members[0]["role"])

	// 2. Invite user A (pending) and user B (declined); members still only has the owner.
	recInvA, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/beta-corp/invitations", s.otherWSToken, map[string]string{
		"email": userA.Email,
		"role":  domain.RoleMember,
	})
	require.Equal(t, http.StatusCreated, recInvA.Code)

	recInvB, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/beta-corp/invitations", s.otherWSToken, map[string]string{
		"email": userB.Email,
		"role":  domain.RoleMember,
	})
	require.Equal(t, http.StatusCreated, recInvB.Code)
	var invB domain.WorkspaceInvitation
	require.NoError(t, json.Unmarshal(recInvB.Body.Bytes(), &invB))

	recDeclineB, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/decline", invB.ID), userBToken, nil)
	require.Equal(t, http.StatusOK, recDeclineB.Code)

	members = fetchMembers()
	require.Len(t, members, 1)
	assert.Equal(t, s.otherWSUser.ID, members[0]["id"])

	// 3. Invite user C and have user C accept; members now includes both owner and user C.
	recInvC, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/beta-corp/invitations", s.otherWSToken, map[string]string{
		"email": userC.Email,
		"role":  domain.RoleAdmin,
	})
	require.Equal(t, http.StatusCreated, recInvC.Code)
	var invC domain.WorkspaceInvitation
	require.NoError(t, json.Unmarshal(recInvC.Body.Bytes(), &invC))

	recAcceptC, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/notifications/invitations/%s/accept", invC.ID), userCToken, nil)
	require.Equal(t, http.StatusOK, recAcceptC.Code)

	members = fetchMembers()
	require.Len(t, members, 2)
	byID := make(map[string]map[string]interface{}, len(members))
	for _, m := range members {
		id, _ := m["id"].(string)
		byID[id] = m
	}
	require.Contains(t, byID, s.otherWSUser.ID)
	require.Contains(t, byID, userC.ID)
	assert.Equal(t, userC.ID, byID[userC.ID]["user_id"])
	assert.Equal(t, userC.FullName, byID[userC.ID]["full_name"])
	assert.Equal(t, userC.Email, byID[userC.ID]["email"])
	assert.Equal(t, domain.RoleAdmin, byID[userC.ID]["role"])

	// 4. Owner removes user C via DELETE /api/v1/workspaces/:slug/members/:userId; members no longer includes user C.
	recRemoveC, _ := doRequest(s.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/beta-corp/members/%s", userC.ID), s.otherWSToken, nil)
	require.Equal(t, http.StatusNoContent, recRemoveC.Code)

	members = fetchMembers()
	require.Len(t, members, 1)
	assert.Equal(t, s.otherWSUser.ID, members[0]["id"])
}
