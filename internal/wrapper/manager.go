package wrapper

import (
	"fmt"
	"sync"

	"github.com/mikemackintosh/conductor/internal/eswatch"
	"github.com/mikemackintosh/conductor/internal/events"
	"github.com/mikemackintosh/conductor/internal/netfilter"
	"github.com/rs/zerolog/log"
)

// Manager tracks all active sessions
type Manager struct {
	mu              sync.RWMutex
	sessions        map[string]*Session
	bus             *events.Bus
	esClient        *eswatch.Client
	netFilter       *netfilter.Client
	eswatchActive   bool
	netFilterActive bool
}

// NewManager creates a new session manager
func NewManager(bus *events.Bus) *Manager {
	m := &Manager{
		sessions: make(map[string]*Session),
		bus:      bus,
	}

	return m
}

// EnableESMonitoring enables EndpointSecurity-based monitoring (requires extension)
// This provides blocking capabilities for file and network operations
func (m *Manager) EnableESMonitoring() error {
	if m.eswatchActive {
		return nil
	}

	// Check if the ES extension is available
	if !eswatch.IsAvailable() {
		return fmt.Errorf("EndpointSecurity extension not running (socket not found)")
	}

	client := eswatch.NewClient(m.bus, "")
	if err := client.Start(); err != nil {
		return fmt.Errorf("failed to connect to ES extension: %w", err)
	}

	m.esClient = client
	m.eswatchActive = true
	log.Info().Msg("EndpointSecurity monitoring enabled (blocking capable)")
	return nil
}

// ESWatchEnabled returns whether EndpointSecurity monitoring is active
func (m *Manager) ESWatchEnabled() bool {
	return m.eswatchActive
}

// EnableNetworkFilter enables NetworkExtension content filter monitoring (requires extension)
// This provides TCP/UDP flow visibility and blocking capabilities
func (m *Manager) EnableNetworkFilter() error {
	if m.netFilterActive {
		return nil
	}

	if !netfilter.IsAvailable() {
		return fmt.Errorf("network filter extension not running (socket not found)")
	}

	client := netfilter.NewClient(m.bus, "")
	if err := client.Start(); err != nil {
		return fmt.Errorf("failed to connect to network filter extension: %w", err)
	}

	m.netFilter = client
	m.netFilterActive = true
	log.Info().Msg("network filter enabled (flow blocking capable)")
	return nil
}

// NetFilterEnabled returns whether network filter monitoring is active
func (m *Manager) NetFilterEnabled() bool {
	return m.netFilterActive
}

// Create creates and starts a new session
func (m *Manager) Create(cfg Config) (*Session, error) {
	return m.CreateWithSize(cfg, 24, 80)
}

// CreateWithSize creates and starts a new session with specific terminal dimensions.
func (m *Manager) CreateWithSize(cfg Config, rows, cols int) (*Session, error) {
	cfg.Bus = m.bus

	session, err := NewSession(cfg)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.sessions[session.ID] = session
	m.mu.Unlock()

	if err := session.StartWithSize(rows, cols); err != nil {
		m.mu.Lock()
		delete(m.sessions, session.ID)
		m.mu.Unlock()
		return nil, err
	}

	pid := int32(0)
	if session.cmd != nil && session.cmd.Process != nil {
		pid = int32(session.cmd.Process.Pid)
	}

	// Register with EndpointSecurity extension if active
	if m.eswatchActive && m.esClient != nil && pid > 0 {
		if err := m.esClient.AddPID(pid); err != nil {
			log.Warn().Err(err).Int("pid", int(pid)).Msg("failed to register PID with ES extension")
		} else {
			log.Debug().Int("pid", int(pid)).Msg("registered PID with ES extension")
		}
	}

	// Register with network filter extension if active
	if m.netFilterActive && m.netFilter != nil && pid > 0 {
		if err := m.netFilter.AddPID(pid); err != nil {
			log.Warn().Err(err).Int("pid", int(pid)).Msg("failed to register PID with network filter")
		} else {
			log.Debug().Int("pid", int(pid)).Msg("registered PID with network filter")
		}
	}

	return session, nil
}

// Get returns a session by ID
func (m *Manager) Get(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	session, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	return session, nil
}

// List returns all active sessions
func (m *Manager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	return sessions
}

// Remove removes a session from tracking
func (m *Manager) Remove(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
}

// Stop stops a session by ID
func (m *Manager) Stop(id string) error {
	session, err := m.Get(id)
	if err != nil {
		return err
	}

	pid := int32(0)
	if session.cmd != nil && session.cmd.Process != nil {
		pid = int32(session.cmd.Process.Pid)
	}

	// Unregister from EndpointSecurity extension
	if m.eswatchActive && m.esClient != nil && pid > 0 {
		m.esClient.RemovePID(pid)
	}

	// Unregister from network filter extension
	if m.netFilterActive && m.netFilter != nil && pid > 0 {
		m.netFilter.RemovePID(pid)
	}

	if err := session.Stop(); err != nil {
		return err
	}

	m.Remove(id)
	return nil
}

// StopAll stops all sessions
func (m *Manager) StopAll() {
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()

	for _, s := range sessions {
		s.Stop()
	}

	m.mu.Lock()
	m.sessions = make(map[string]*Session)
	m.mu.Unlock()
}

// Count returns the number of active sessions
func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.sessions)
}

// Close stops all sessions and monitoring
func (m *Manager) Close() {
	m.StopAll()

	if m.esClient != nil {
		m.esClient.Stop()
		m.esClient = nil
		m.eswatchActive = false
		log.Debug().Msg("ES client stopped")
	}

	if m.netFilter != nil {
		m.netFilter.Stop()
		m.netFilter = nil
		m.netFilterActive = false
		log.Debug().Msg("network filter stopped")
	}
}
