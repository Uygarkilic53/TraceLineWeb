package domain

import "math"

const (
	// InitialPositionOffset is added to the last item position when creating new issues or columns.
	InitialPositionOffset = 1000.0

	// RebalanceGapThreshold is the minimum allowed gap between adjacent card positions.
	// When the difference between adjacent cards drops below 0.0001, rebalancing is triggered.
	RebalanceGapThreshold = 0.0001

	// FloatEpsilon prevents floating-point inaccuracies (e.g. IEEE 754 precision artifacts)
	// from prematurely triggering rebalance on boundary values.
	FloatEpsilon = 1e-9
)

// CalculateMiddlePosition returns the midpoint between two adjacent positions.
func CalculateMiddlePosition(prevPos, nextPos float64) float64 {
	return (prevPos + nextPos) / 2.0
}

// CalculateAppendPosition calculates the position for a new item appended to the end of a column.
func CalculateAppendPosition(lastPos float64) float64 {
	if lastPos <= 0 {
		return InitialPositionOffset
	}
	return lastPos + InitialPositionOffset
}

// CalculatePrependPosition calculates the position for a new item dropped before the first card.
func CalculatePrependPosition(firstPos float64) float64 {
	if firstPos <= 0 {
		return InitialPositionOffset / 2.0
	}
	return firstPos / 2.0
}

// ShouldRebalance returns true if the gap between two adjacent cards is strictly less than RebalanceGapThreshold.
func ShouldRebalance(prevPos, nextPos float64) bool {
	gap := math.Abs(nextPos - prevPos)
	return (RebalanceGapThreshold - gap) > FloatEpsilon
}

// GenerateRebalancedPositions produces sequential positions spaced by InitialPositionOffset (1000.0, 2000.0, 3000.0...).
func GenerateRebalancedPositions(count int) []float64 {
	if count <= 0 {
		return []float64{}
	}
	positions := make([]float64, count)
	for i := 0; i < count; i++ {
		positions[i] = float64(i+1) * InitialPositionOffset
	}
	return positions
}
