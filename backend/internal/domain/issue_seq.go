package domain

import (
	"fmt"
	"sync/atomic"
)

// FormatIssueKey formats project key and sequence number into ticket identifier (e.g., "ENG-42").
func FormatIssueKey(projectKey string, number int) string {
	return fmt.Sprintf("%s-%d", projectKey, number)
}

// AtomicProjectCounter models the atomic issue sequence generation per project.
type AtomicProjectCounter struct {
	seq int64
}

// NewAtomicProjectCounter creates a new sequence counter starting from initialSeq.
func NewAtomicProjectCounter(initialSeq int64) *AtomicProjectCounter {
	return &AtomicProjectCounter{seq: initialSeq}
}

// NextAtomicIssueNumber atomically increments and returns the next issue number.
func (c *AtomicProjectCounter) NextAtomicIssueNumber() int {
	return int(atomic.AddInt64(&c.seq, 1))
}
