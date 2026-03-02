// Package netfilter provides a client for the NetworkExtension content filter
// This communicates with the NEFilterDataProvider system extension via Unix socket
package netfilter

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
	DefaultSocketPath = "/tmp/conductor-net.sock"
)

// FlowEvent represents a network flow event from the NetworkExtension filter
type FlowEvent struct {
	Type       string    `json:"type"`
	Timestamp  time.Time `json:"timestamp"`
	PID        int32     `json:"pid"`
	RemoteAddr string    `json:"remote_addr"`
	RemotePort uint16    `json:"remote_port"`
	LocalAddr  string    `json:"local_addr"`
	LocalPort  uint16    `json:"local_port"`
	Protocol   string    `json:"protocol"`
	Hostname   string    `json:"hostname,omitempty"`
	Allowed    bool      `json:"allowed"`
}

// Client connects to the NetworkExtension content filter
type Client struct {
	socketPath string
	conn       net.Conn
	bus        *events.Bus
	sessionID  string
	running    bool
	mu         sync.Mutex
	done       chan struct{}
}

// NewClient creates a new network filter client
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

// Connect establishes connection to the network extension
func (c *Client) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, err := net.Dial("unix", c.socketPath)
	if err != nil {
		return fmt.Errorf("failed to connect to network filter at %s: %w", c.socketPath, err)
	}

	c.conn = conn
	c.running = true
	log.Info().Str("socket", c.socketPath).Msg("connected to network filter extension")

	return nil
}

// Start begins listening for flow events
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

// readLoop reads flow events from the extension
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
			log.Debug().Err(err).Msg("network filter client read error")
			return
		}

		if len(line) == 0 {
			continue
		}

		var event FlowEvent
		if err := json.Unmarshal(line, &event); err != nil {
			log.Warn().Err(err).Msg("failed to parse network filter event")
			continue
		}

		c.handleEvent(event)
	}
}

// handleEvent processes a flow event from the extension
func (c *Client) handleEvent(event FlowEvent) {
	var eventType events.EventType

	switch event.Type {
	case "net_connect":
		eventType = events.EventTypeNetConnect
	case "net_send":
		eventType = events.EventTypeNetSend
	default:
		log.Debug().Str("type", event.Type).Msg("unknown network filter event type")
		return
	}

	addr := event.RemoteAddr
	if event.Hostname != "" {
		addr = event.Hostname
	}

	data := events.NetworkEventData{
		Address:    addr,
		Port:       event.RemotePort,
		LocalAddr:  event.LocalAddr,
		LocalPort:  event.LocalPort,
		RemoteAddr: event.RemoteAddr,
		RemotePort: event.RemotePort,
		Protocol:   event.Protocol,
		Operation:  event.Type,
		Success:    event.Allowed,
		PID:        event.PID,
	}

	if !event.Allowed {
		data.Operation = "BLOCKED: " + data.Operation
	}

	c.bus.PublishNew(eventType, c.sessionID, data)
}

// IsAvailable checks if the network filter extension socket exists
func IsAvailable() bool {
	conn, err := net.Dial("unix", DefaultSocketPath)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
