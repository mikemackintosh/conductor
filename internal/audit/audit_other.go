//go:build !darwin

package audit

import (
	"github.com/mikemackintosh/conductor/internal/events"
)

// Monitor is a no-op on non-darwin systems
type Monitor struct{}

// NewMonitor creates a no-op monitor on non-darwin systems
func NewMonitor(bus *events.Bus, sessionID string) *Monitor {
	return &Monitor{}
}

// AddPID is a no-op on non-darwin systems
func (m *Monitor) AddPID(pid int32) {}

// RemovePID is a no-op on non-darwin systems
func (m *Monitor) RemovePID(pid int32) {}

// Start is a no-op on non-darwin systems
func (m *Monitor) Start() error {
	return nil
}

// Stop is a no-op on non-darwin systems
func (m *Monitor) Stop() {}

// IsAvailable returns false on non-darwin systems
func IsAvailable() bool {
	return false
}

// RequiresRoot returns false on non-darwin systems
func RequiresRoot() bool {
	return false
}
