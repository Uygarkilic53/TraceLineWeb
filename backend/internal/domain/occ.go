package domain

import "fmt"

// ValidateOCCVersion checks if the client-provided version matches current server record version.
// If valid, returns the incremented next version (version + 1).
// If mismatch, returns 0 and ErrConflict.
func ValidateOCCVersion(clientVersion, serverVersion int) (int, error) {
	if clientVersion != serverVersion {
		return 0, fmt.Errorf("%w: client version %d does not match server version %d", ErrConflict, clientVersion, serverVersion)
	}
	return serverVersion + 1, nil
}

// FormatOCCUpdateQuery returns the standardized OCC SQL statement pattern used across issue mutations.
func FormatOCCUpdateQuery() string {
	return "UPDATE issues SET version = version + 1, updated_at = NOW() WHERE id = $1 AND workspace_id = $2 AND version = $3 RETURNING *"
}
