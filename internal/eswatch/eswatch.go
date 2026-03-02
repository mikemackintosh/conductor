// Package eswatch provides a client for the EndpointSecurity system extension
// This communicates with the Swift-based system extension via Unix socket
package eswatch

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/mikemackintosh/conductor/internal/events"
	"github.com/rs/zerolog/log"
)

const (
	DefaultSocketPath = "/tmp/conductor-es.sock"
)

// ESEvent represents an event from the EndpointSecurity extension
type ESEvent struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	PID       int32     `json:"pid"`
	PPID      int32     `json:"ppid"`
	Path      string    `json:"path,omitempty"`
	Path2     string    `json:"path2,omitempty"`
	Address   string    `json:"address,omitempty"`
	Port      uint16    `json:"port,omitempty"`
	Protocol  string    `json:"protocol,omitempty"`
	Allowed   bool      `json:"allowed"`
}

// Client connects to the EndpointSecurity extension
type Client struct {
	socketPath string
	conn       net.Conn
	bus        *events.Bus
	sessionID  string
	running    bool
	mu         sync.Mutex
	done       chan struct{}
}

// NewClient creates a new ES client
func NewClient(bus *events.Bus, sessionID string) *Client {
	return &Client{
		socketPath: DefaultSocketPath,
		bus:        bus,
		sessionID:  sessionID,
		done:       make(chan struct{}),
	}
}

// SetSocketPath sets a custom socket path
func (c *Client) SetSocketPath(path string) {
	c.socketPath = path
}

// Connect establishes connection to the extension
func (c *Client) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, err := net.Dial("unix", c.socketPath)
	if err != nil {
		return fmt.Errorf("failed to connect to ES extension at %s: %w", c.socketPath, err)
	}

	c.conn = conn
	c.running = true
	log.Info().Str("socket", c.socketPath).Msg("connected to EndpointSecurity extension")

	return nil
}

// Start begins listening for events
func (c *Client) Start() error {
	if err := c.Connect(); err != nil {
		return err
	}

	go c.readLoop()
	return nil
}

// Stop disconnects from the extension
func (c *Client) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return
	}

	c.running = false
	close(c.done)

	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

// AddPID sends a command to track a new PID
func (c *Client) AddPID(pid int32) error {
	return c.sendCommand(fmt.Sprintf("ADD_PID:%d", pid))
}

// RemovePID sends a command to stop tracking a PID
func (c *Client) RemovePID(pid int32) error {
	return c.sendCommand(fmt.Sprintf("REMOVE_PID:%d", pid))
}

// sendCommand sends a command to the extension
func (c *Client) sendCommand(cmd string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return fmt.Errorf("not connected")
	}

	_, err := c.conn.Write([]byte(cmd + "\n"))
	return err
}

// readLoop reads events from the extension
func (c *Client) readLoop() {
	reader := bufio.NewReader(c.conn)

	for {
		select {
		case <-c.done:
			return
		default:
		}

		// Set read deadline for responsiveness
		c.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))

		line, err := reader.ReadBytes('\n')
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			// Connection closed or error
			log.Debug().Err(err).Msg("ES client read error")
			return
		}

		if len(line) == 0 {
			continue
		}

		var event ESEvent
		if err := json.Unmarshal(line, &event); err != nil {
			log.Warn().Err(err).Msg("failed to parse ES event")
			continue
		}

		c.handleEvent(event)
	}
}

// handleEvent processes an event from the extension
func (c *Client) handleEvent(event ESEvent) {
	var eventType events.EventType
	var data interface{}

	switch event.Type {
	case "file_open", "file_read":
		eventType = events.EventTypeFileRead
		data = events.FileEventData{
			Path:      event.Path,
			Operation: event.Type,
			Success:   event.Allowed,
			PID:       event.PID,
		}

	case "file_write", "file_create":
		eventType = events.EventTypeFileWrite
		data = events.FileEventData{
			Path:      event.Path,
			Operation: event.Type,
			Success:   event.Allowed,
			PID:       event.PID,
		}

	case "file_delete":
		eventType = events.EventTypeFileDelete
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "delete",
			Success:   event.Allowed,
			PID:       event.PID,
		}

	case "file_rename":
		eventType = events.EventTypeFileRename
		data = events.FileEventData{
			Path:      event.Path,
			Path2:     event.Path2,
			Operation: "rename",
			Success:   event.Allowed,
			PID:       event.PID,
		}

	case "net_connect":
		eventType = events.EventTypeNetConnect
		data = events.NetworkEventData{
			Address:   event.Address,
			Port:      event.Port,
			Protocol:  event.Protocol,
			Operation: "connect",
			Success:   event.Allowed,
			PID:       event.PID,
		}

	case "process_exec":
		eventType = events.EventTypeProcessExec
		data = events.ProcessEventData{
			PID:  event.PID,
			PPID: event.PPID,
			Path: event.Path,
		}

	case "process_fork":
		eventType = events.EventTypeFork
		data = events.ProcessEventData{
			PID:  event.PID,
			PPID: event.PPID,
		}

	default:
		log.Debug().Str("type", event.Type).Msg("unknown ES event type")
		return
	}

	// Add blocked indicator to operation if not allowed
	if !event.Allowed {
		switch d := data.(type) {
		case events.FileEventData:
			d.Operation = "BLOCKED: " + d.Operation
			data = d
		case events.NetworkEventData:
			d.Operation = "BLOCKED: " + d.Operation
			data = d
		}
	}

	c.bus.PublishNew(eventType, c.sessionID, data)
}

// IsAvailable checks if the ES extension socket exists
func IsAvailable() bool {
	_, err := net.Dial("unix", DefaultSocketPath)
	return err == nil
}
