package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/mikemackintosh/conductor/internal/events"
)

const (
	socketPath    = "/tmp/conductor-audit.sock"
	helperBinary  = "audit-helper"
	helperTimeout = 30 * time.Second
)

// HelperClient connects to the privileged audit helper
type HelperClient struct {
	conn       net.Conn
	bus        *events.Bus
	sessionID  string
	done       chan struct{}
	running    bool
	mu         sync.Mutex
	helperCmd  *exec.Cmd
}

// HelperEvent matches the JSON from audit-helper
type HelperEvent struct {
	Timestamp time.Time `json:"timestamp"`
	EventType uint16    `json:"event_type"`
	EventName string    `json:"event_name"`
	PID       int32     `json:"pid"`
	UID       uint32    `json:"uid"`
	Path      string    `json:"path,omitempty"`
	Path2     string    `json:"path2,omitempty"`
	ReturnVal int32     `json:"return_val"`
	Success   bool      `json:"success"`
	SockAddr  string    `json:"sock_addr,omitempty"`
	SockPort  uint16    `json:"sock_port,omitempty"`
}

// NewHelperClient creates a new client for the audit helper
func NewHelperClient(bus *events.Bus, sessionID string) *HelperClient {
	return &HelperClient{
		bus:       bus,
		sessionID: sessionID,
		done:      make(chan struct{}),
	}
}

// StartHelper launches the privileged helper with Touch ID authentication
func (c *HelperClient) StartHelper() error {
	// Find the helper binary
	helperPath, err := findHelperBinary()
	if err != nil {
		return fmt.Errorf("audit helper not found: %w", err)
	}

	// Use osascript to launch with admin privileges (triggers Touch ID)
	script := fmt.Sprintf(`do shell script "%s -socket %s" with administrator privileges`, helperPath, socketPath)

	cmd := exec.Command("osascript", "-e", script)
	cmd.Stdout = os.Stderr // Show helper output
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start audit helper: %w", err)
	}

	c.helperCmd = cmd

	// Wait for socket to be available
	deadline := time.Now().Add(helperTimeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(socketPath); err == nil {
			time.Sleep(100 * time.Millisecond) // Give it a moment to start listening
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Timeout - kill the process we started
	if c.helperCmd != nil && c.helperCmd.Process != nil {
		c.helperCmd.Process.Kill()
		c.helperCmd.Wait() // Reap the process
		c.helperCmd = nil
	}

	return fmt.Errorf("timeout waiting for audit helper socket")
}

// Connect connects to the audit helper socket
func (c *HelperClient) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		return nil
	}

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return fmt.Errorf("failed to connect to audit helper: %w", err)
	}

	c.conn = conn
	c.running = true

	// Start reading events
	go c.readLoop()

	return nil
}

// AddPID tells the helper to monitor a PID
func (c *HelperClient) AddPID(pid int32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return fmt.Errorf("not connected")
	}

	_, err := c.conn.Write([]byte(fmt.Sprintf("ADD_PID:%d\n", pid)))
	return err
}

// RemovePID tells the helper to stop monitoring a PID
func (c *HelperClient) RemovePID(pid int32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return fmt.Errorf("not connected")
	}

	_, err := c.conn.Write([]byte(fmt.Sprintf("REMOVE_PID:%d\n", pid)))
	return err
}

// Stop closes the connection and stops the helper
func (c *HelperClient) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return
	}

	close(c.done)
	c.running = false

	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}

	if c.helperCmd != nil && c.helperCmd.Process != nil {
		c.helperCmd.Process.Kill()
		c.helperCmd.Wait() // Reap the process to avoid zombies
		c.helperCmd = nil
	}
}

// IsRunning returns whether the client is connected
func (c *HelperClient) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// readLoop reads events from the helper and publishes them
func (c *HelperClient) readLoop() {
	scanner := bufio.NewScanner(c.conn)

	for {
		select {
		case <-c.done:
			return
		default:
			if !scanner.Scan() {
				return
			}

			line := scanner.Text()
			if line == "" {
				continue
			}

			var event HelperEvent
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				continue
			}

			c.emitEvent(&event)
		}
	}
}

// emitEvent converts helper events to conductor events
func (c *HelperClient) emitEvent(event *HelperEvent) {
	var eventType events.EventType
	var data interface{}

	switch event.EventName {
	case "file_open":
		eventType = events.EventTypeFileOpen
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "open",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "file_write":
		eventType = events.EventTypeFileWrite
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "write",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "file_read":
		eventType = events.EventTypeFileRead
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "read",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "file_delete":
		eventType = events.EventTypeFileDelete
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "delete",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "file_rename":
		eventType = events.EventTypeFileRename
		data = events.FileEventData{
			Path:      event.Path,
			Path2:     event.Path2,
			Operation: "rename",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "net_connect":
		eventType = events.EventTypeNetConnect
		data = events.NetworkEventData{
			Address:   event.SockAddr,
			Port:      event.SockPort,
			Operation: "connect",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "net_socket":
		eventType = events.EventTypeNetSocket
		data = events.NetworkEventData{
			Operation: "socket",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "net_bind":
		eventType = events.EventTypeNetBind
		data = events.NetworkEventData{
			Address:   event.SockAddr,
			Port:      event.SockPort,
			Operation: "bind",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "net_send":
		eventType = events.EventTypeNetSend
		data = events.NetworkEventData{
			Address:   event.SockAddr,
			Port:      event.SockPort,
			Operation: "send",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "net_recv":
		eventType = events.EventTypeNetRecv
		data = events.NetworkEventData{
			Address:   event.SockAddr,
			Port:      event.SockPort,
			Operation: "recv",
			Success:   event.Success,
			PID:       event.PID,
		}

	case "process_exec":
		eventType = events.EventTypeProcessExec
		data = events.ProcessEventData{
			Path:    event.Path,
			PID:     event.PID,
			UID:     event.UID,
			Success: event.Success,
		}

	default:
		return
	}

	c.bus.PublishNew(eventType, c.sessionID, data)
}

// findHelperBinary locates the audit-helper binary
func findHelperBinary() (string, error) {
	// Check next to the main binary
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		helper := filepath.Join(dir, helperBinary)
		if _, err := os.Stat(helper); err == nil {
			return helper, nil
		}
	}

	// Check in PATH
	if path, err := exec.LookPath(helperBinary); err == nil {
		return path, nil
	}

	// Check current directory
	if _, err := os.Stat(helperBinary); err == nil {
		abs, _ := filepath.Abs(helperBinary)
		return abs, nil
	}

	return "", fmt.Errorf("audit-helper binary not found")
}

// HelperAvailable checks if the helper can be used
func HelperAvailable() bool {
	_, err := findHelperBinary()
	return err == nil
}
