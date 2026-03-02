package events

import (
	"encoding/json"
	"time"
)

// EventType represents the type of event
type EventType string

const (
	EventTypeSessionStart   EventType = "session_start"
	EventTypeSessionEnd     EventType = "session_end"
	EventTypeStdinWrite     EventType = "stdin_write"
	EventTypeStdoutRead     EventType = "stdout_read"
	EventTypeStderrRead     EventType = "stderr_read"
	EventTypeAPIRequest     EventType = "api_request"
	EventTypeAPIResponse    EventType = "api_response"
	EventTypeProcessStart   EventType = "process_start"
	EventTypeProcessExit    EventType = "process_exit"
	EventTypeProcessExec    EventType = "process_exec"
	EventTypeFork           EventType = "fork"
	EventTypeError          EventType = "error"

	// File system events (from audit subsystem)
	EventTypeFileOpen   EventType = "file_open"
	EventTypeFileRead   EventType = "file_read"
	EventTypeFileWrite  EventType = "file_write"
	EventTypeFileDelete EventType = "file_delete"
	EventTypeFileRename EventType = "file_rename"

	// Network events (from audit subsystem)
	EventTypeNetConnect EventType = "net_connect"
	EventTypeNetSocket  EventType = "net_socket"
	EventTypeNetBind    EventType = "net_bind"
	EventTypeNetSend    EventType = "net_send"
	EventTypeNetRecv    EventType = "net_recv"
)

// Event represents a single event in the system
type Event struct {
	ID        string          `json:"id"`
	Type      EventType       `json:"type"`
	SessionID string          `json:"session_id"`
	Timestamp time.Time       `json:"timestamp"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// SessionStartData contains data for session start events
type SessionStartData struct {
	Tool       string            `json:"tool"`
	Args       []string          `json:"args"`
	WorkingDir string            `json:"working_dir"`
	Env        map[string]string `json:"env,omitempty"`
}

// SessionEndData contains data for session end events
type SessionEndData struct {
	ExitCode int           `json:"exit_code"`
	Duration time.Duration `json:"duration"`
}

// IOData contains data for stdin/stdout/stderr events
type IOData struct {
	Content  string `json:"content"`
	IsBinary bool   `json:"is_binary"`
	Size     int    `json:"size"`
}

// ProcessData contains data for process events
type ProcessData struct {
	PID        int    `json:"pid"`
	Command    string `json:"command"`
	Args       []string `json:"args"`
	ExitCode   int    `json:"exit_code,omitempty"`
	Signal     string `json:"signal,omitempty"`
}

// APIRequestData contains data for API request events
type APIRequestData struct {
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body,omitempty"`
	ContentType string            `json:"content_type,omitempty"`
}

// APIResponseData contains data for API response events
type APIResponseData struct {
	StatusCode  int               `json:"status_code"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body,omitempty"`
	Latency     time.Duration     `json:"latency"`
	TokensIn    int               `json:"tokens_in,omitempty"`
	TokensOut   int               `json:"tokens_out,omitempty"`
}

// ErrorData contains data for error events
type ErrorData struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Stack   string `json:"stack,omitempty"`
}

// FileEventData contains data for file system events
type FileEventData struct {
	Path      string `json:"path"`
	Path2     string `json:"path2,omitempty"` // For rename operations (destination)
	Operation string `json:"operation"`       // open, read, write, delete, rename
	Success   bool   `json:"success"`
	PID       int32  `json:"pid,omitempty"`
}

// NetworkEventData contains data for network events
type NetworkEventData struct {
	Address     string `json:"address,omitempty"`      // Deprecated: use RemoteAddr
	Port        uint16 `json:"port,omitempty"`         // Deprecated: use RemotePort
	LocalAddr   string `json:"local_addr,omitempty"`   // Local/source IP address
	LocalPort   uint16 `json:"local_port,omitempty"`   // Local/source port
	RemoteAddr  string `json:"remote_addr,omitempty"`  // Remote/destination IP address
	RemotePort  uint16 `json:"remote_port,omitempty"`  // Remote/destination port
	Protocol    string `json:"protocol,omitempty"`     // tcp, udp
	State       string `json:"state,omitempty"`        // ESTABLISHED, SYN_SENT, etc.
	Operation   string `json:"operation"`              // connect, socket, bind, send, recv
	Success     bool   `json:"success"`
	PID         int32  `json:"pid,omitempty"`
	ProcessName string `json:"process_name,omitempty"` // Name of the process
}

// ProcessEventData contains data for process execution events from audit
type ProcessEventData struct {
	Path    string   `json:"path"`
	Args    []string `json:"args,omitempty"`
	PID     int32    `json:"pid"`
	PPID    int32    `json:"ppid,omitempty"`
	UID     uint32   `json:"uid,omitempty"`
	Success bool     `json:"success"`
}

// NewEvent creates a new event with the given type and session ID
func NewEvent(eventType EventType, sessionID string, data interface{}) (*Event, error) {
	var rawData json.RawMessage
	if data != nil {
		encoded, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		rawData = encoded
	}

	return &Event{
		ID:        generateID(),
		Type:      eventType,
		SessionID: sessionID,
		Timestamp: time.Now(),
		Data:      rawData,
	}, nil
}

// generateID creates a unique event ID
func generateID() string {
	return time.Now().Format("20060102150405.000000000")
}
