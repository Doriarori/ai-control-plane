package approval

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/acpdev/acp/internal/models"
)

// Manager holds in-flight approval requests and routes decisions back to waiting goroutines.
type Manager struct {
	mu      sync.Mutex
	pending map[string]chan models.ApprovalEvent
	timeout time.Duration
}

func NewManager(timeoutSeconds int) *Manager {
	return &Manager{
		pending: make(map[string]chan models.ApprovalEvent),
		timeout: time.Duration(timeoutSeconds) * time.Second,
	}
}

// Wait blocks until the action is approved/denied or the timeout expires.
// Returns (approved, resolvedBy, error).
func (m *Manager) Wait(ctx context.Context, actionID string) (bool, string, error) {
	ch := make(chan models.ApprovalEvent, 1)
	m.mu.Lock()
	m.pending[actionID] = ch
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.pending, actionID)
		m.mu.Unlock()
	}()

	select {
	case evt := <-ch:
		return evt.Approved, evt.By, nil
	case <-time.After(m.timeout):
		return false, "", fmt.Errorf("approval timeout after %v", m.timeout)
	case <-ctx.Done():
		return false, "", ctx.Err()
	}
}

// Resolve delivers an approval/denial decision to a waiting gateway goroutine.
// Returns false if no pending approval exists for that actionID.
func (m *Manager) Resolve(actionID string, approved bool, by string) bool {
	m.mu.Lock()
	ch, ok := m.pending[actionID]
	m.mu.Unlock()
	if !ok {
		return false
	}
	ch <- models.ApprovalEvent{ActionID: actionID, Approved: approved, By: by}
	return true
}

// PendingIDs returns the list of action IDs currently awaiting approval.
func (m *Manager) PendingIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.pending))
	for id := range m.pending {
		ids = append(ids, id)
	}
	return ids
}
