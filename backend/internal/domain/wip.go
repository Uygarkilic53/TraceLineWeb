package domain

// WIPLimitPolicy defines whether an exceeded limit triggers an error or warning.
type WIPLimitPolicy string

const (
	WIPPolicyWarning WIPLimitPolicy = "warning"
	WIPPolicyStrict  WIPLimitPolicy = "strict"
)

// CheckWIPLimit evaluates whether adding a card to a column exceeds its WIP limit.
// Returns (exceeded bool, err error).
func CheckWIPLimit(currentCount, wipLimit int, policy WIPLimitPolicy) (bool, error) {
	if wipLimit <= 0 {
		// 0 indicates unlimited WIP
		return false, nil
	}

	if currentCount+1 > wipLimit {
		if policy == WIPPolicyStrict {
			return true, ErrWIPLimitExceeded
		}
		return true, nil // Exceeded but permitted under warning policy
	}

	return false, nil
}
