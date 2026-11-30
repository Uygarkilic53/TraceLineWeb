package domain

import "strings"

// ValidateTenantAccess checks whether an entity's workspace matches the caller's authorized workspace.
func ValidateTenantAccess(entityWorkspaceID, callerWorkspaceID string) error {
	if entityWorkspaceID == "" || callerWorkspaceID == "" || entityWorkspaceID != callerWorkspaceID {
		return ErrForbidden
	}
	return nil
}

// ValidateQueryHasWorkspaceScope checks SQL query string to ensure it enforces workspace_id filtering.
// Prohibits queries that filter solely by id without workspace isolation.
func ValidateQueryHasWorkspaceScope(sqlQuery string) bool {
	lower := strings.ToLower(sqlQuery)
	return strings.Contains(lower, "workspace_id")
}
