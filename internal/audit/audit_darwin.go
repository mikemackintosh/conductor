//go:build darwin

package audit

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mikemackintosh/conductor/internal/events"
)

// Event types we care about (from audit_kevents.h)
const (
	AUE_OPEN       = 72   // open(2)
	AUE_OPEN_R     = 73   // open(2) - read
	AUE_OPEN_RC    = 74   // open(2) - read,creat
	AUE_OPEN_RTC   = 75   // open(2) - read,creat,trunc
	AUE_OPEN_RT    = 76   // open(2) - read,trunc
	AUE_OPEN_RW    = 77   // open(2) - read,write
	AUE_OPEN_RWC   = 78   // open(2) - read,write,creat
	AUE_OPEN_RWTC  = 79   // open(2) - read,write,creat,trunc
	AUE_OPEN_RWT   = 80   // open(2) - read,write,trunc
	AUE_OPEN_W     = 81   // open(2) - write
	AUE_OPEN_WC    = 82   // open(2) - write,creat
	AUE_OPEN_WTC   = 83   // open(2) - write,creat,trunc
	AUE_OPEN_WT    = 84   // open(2) - write,trunc
	AUE_WRITE      = 4    // write(2)
	AUE_READ       = 3    // read(2)
	AUE_CLOSE      = 112  // close(2)
	AUE_UNLINK     = 10   // unlink(2)
	AUE_RENAME     = 128  // rename(2)
	AUE_EXECVE     = 23   // execve(2)
	AUE_FORK       = 2    // fork(2)
	AUE_EXIT       = 1    // exit(2)
	AUE_CONNECT    = 25202 // connect(2)
	AUE_SOCKET     = 25201 // socket(2)
	AUE_BIND       = 25204 // bind(2)
	AUE_SENDTO     = 25205 // sendto(2)
	AUE_RECVFROM   = 25206 // recvfrom(2)
)

// Token types (from bsm/audit_record.h)
const (
	AUT_HEADER32       = 0x14
	AUT_HEADER64       = 0x74
	AUT_SUBJECT32      = 0x24
	AUT_SUBJECT64      = 0x77
	AUT_PROCESS32      = 0x26
	AUT_PROCESS64      = 0x79
	AUT_RETURN32       = 0x27
	AUT_RETURN64       = 0x72
	AUT_PATH           = 0x23
	AUT_ATTR32         = 0x3e
	AUT_ATTR64         = 0x73
	AUT_ARG32          = 0x2d
	AUT_ARG64          = 0x71
	AUT_TEXT           = 0x28
	AUT_SOCKINET32     = 0x80
	AUT_SOCKINET128    = 0x81
	AUT_TRAILER        = 0x13
)

// AuditEvent represents a parsed audit event
type AuditEvent struct {
	Timestamp time.Time
	EventType uint16
	EventName string
	PID       int32
	UID       uint32
	Path      string
	Path2     string // For rename operations
	ReturnVal int32
	Success   bool
	SockAddr  string
	SockPort  uint16
}

// Monitor handles reading from /dev/auditpipe
type Monitor struct {
	fd         int
	targetPIDs map[int32]bool   // Root PIDs we're tracking
	allPIDs    map[int32]int32  // All tracked PIDs -> their parent PID
	pidMu      sync.RWMutex
	bus        *events.Bus
	sessionID  string
	done       chan struct{}
	running    bool
	mu         sync.Mutex
}

// NewMonitor creates a new audit monitor
func NewMonitor(bus *events.Bus, sessionID string) *Monitor {
	return &Monitor{
		fd:         -1,
		targetPIDs: make(map[int32]bool),
		allPIDs:    make(map[int32]int32),
		bus:        bus,
		sessionID:  sessionID,
		done:       make(chan struct{}),
	}
}

// AddPID adds a PID to monitor (including all its descendants)
func (m *Monitor) AddPID(pid int32) {
	m.pidMu.Lock()
	defer m.pidMu.Unlock()
	m.targetPIDs[pid] = true
	m.allPIDs[pid] = 0 // Root PID has no parent in our tracking

	// Scan for existing children of this PID
	m.scanChildrenLocked(pid)
}

// scanChildrenLocked scans for existing child processes (must hold pidMu lock)
func (m *Monitor) scanChildrenLocked(parentPID int32) {
	// Use pgrep to find children - this is a simple approach
	// In production, you'd use sysctl or libproc
	children := getChildPIDs(parentPID)
	for _, childPID := range children {
		if _, exists := m.allPIDs[childPID]; !exists {
			m.allPIDs[childPID] = parentPID
			// Recursively scan children's children
			m.scanChildrenLocked(childPID)
		}
	}
}

// addChildPID adds a child PID when we detect a fork
func (m *Monitor) addChildPID(childPID, parentPID int32) {
	m.pidMu.Lock()
	defer m.pidMu.Unlock()

	// Only add if parent is being tracked
	if m.isTrackedLocked(parentPID) {
		m.allPIDs[childPID] = parentPID
	}
}

// RemovePID removes a PID from monitoring
func (m *Monitor) RemovePID(pid int32) {
	m.pidMu.Lock()
	defer m.pidMu.Unlock()
	delete(m.targetPIDs, pid)
	// Note: we don't remove from allPIDs to keep tracking descendants
}

// hasPID checks if a PID is being monitored (including descendants)
func (m *Monitor) hasPID(pid int32) bool {
	m.pidMu.RLock()
	defer m.pidMu.RUnlock()
	return m.isTrackedLocked(pid)
}

// isTrackedLocked checks if PID is tracked (must hold pidMu lock)
func (m *Monitor) isTrackedLocked(pid int32) bool {
	// Direct root PID
	if m.targetPIDs[pid] {
		return true
	}
	// Descendant PID
	if _, exists := m.allPIDs[pid]; exists {
		return true
	}
	return false
}

// Start begins monitoring the audit pipe
func (m *Monitor) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return fmt.Errorf("monitor already running")
	}

	// Open the audit pipe
	fd, err := syscall.Open("/dev/auditpipe", syscall.O_RDONLY, 0)
	if err != nil {
		return fmt.Errorf("failed to open /dev/auditpipe (requires root): %w", err)
	}
	m.fd = fd
	m.running = true

	// Start reading in background
	go m.readLoop()

	// Start periodic child process scanner
	go m.childScanner()

	return nil
}

// childScanner periodically scans for new child processes
func (m *Monitor) childScanner() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.done:
			return
		case <-ticker.C:
			m.rescanAllChildren()
		}
	}
}

// rescanAllChildren scans all root PIDs for new children
func (m *Monitor) rescanAllChildren() {
	m.pidMu.Lock()
	defer m.pidMu.Unlock()

	// Scan from all root PIDs
	for pid := range m.targetPIDs {
		m.scanChildrenLocked(pid)
	}

	// Also scan from all known children (to catch grandchildren)
	for pid := range m.allPIDs {
		m.scanChildrenLocked(pid)
	}
}

// Stop stops the monitor
func (m *Monitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return
	}

	close(m.done)
	if m.fd >= 0 {
		syscall.Close(m.fd)
		m.fd = -1
	}
	m.running = false
}

// readLoop continuously reads from the audit pipe
func (m *Monitor) readLoop() {
	buf := make([]byte, 64*1024) // 64KB buffer

	for {
		select {
		case <-m.done:
			return
		default:
			n, err := syscall.Read(m.fd, buf)
			if err != nil {
				if err == syscall.EINTR {
					continue
				}
				return
			}
			if n > 0 {
				m.parseRecord(buf[:n])
			}
		}
	}
}

// parseRecord parses a BSM audit record
func (m *Monitor) parseRecord(data []byte) {
	if len(data) < 18 { // Minimum header size
		return
	}

	event := &AuditEvent{}
	pos := 0

	// Parse tokens
	for pos < len(data) {
		if pos >= len(data) {
			break
		}

		tokenType := data[pos]
		pos++

		switch tokenType {
		case AUT_HEADER32:
			if pos+17 > len(data) {
				return
			}
			// Skip record length (4 bytes), version (1 byte)
			pos += 5
			event.EventType = binary.BigEndian.Uint16(data[pos:])
			pos += 2
			// Skip modifier (2 bytes)
			pos += 2
			// Timestamp (seconds + nanoseconds)
			secs := binary.BigEndian.Uint32(data[pos:])
			pos += 4
			nsecs := binary.BigEndian.Uint32(data[pos:])
			pos += 4
			event.Timestamp = time.Unix(int64(secs), int64(nsecs))

		case AUT_HEADER64:
			if pos+21 > len(data) {
				return
			}
			pos += 5
			event.EventType = binary.BigEndian.Uint16(data[pos:])
			pos += 2
			pos += 2
			secs := binary.BigEndian.Uint64(data[pos:])
			pos += 8
			nsecs := binary.BigEndian.Uint32(data[pos:])
			pos += 4
			event.Timestamp = time.Unix(int64(secs), int64(nsecs))

		case AUT_SUBJECT32:
			if pos+28 > len(data) {
				return
			}
			// auid, euid, egid, ruid, rgid, pid, sid, tid
			pos += 4 // auid
			pos += 4 // euid
			pos += 4 // egid
			pos += 4 // ruid
			pos += 4 // rgid
			event.PID = int32(binary.BigEndian.Uint32(data[pos:]))
			pos += 4
			pos += 4 // sid
			pos += 4 // tid (port + addr)

		case AUT_SUBJECT64:
			if pos+36 > len(data) {
				return
			}
			pos += 4 // auid
			event.UID = binary.BigEndian.Uint32(data[pos:])
			pos += 4 // euid
			pos += 4 // egid
			pos += 4 // ruid
			pos += 4 // rgid
			event.PID = int32(binary.BigEndian.Uint32(data[pos:]))
			pos += 4
			pos += 8 // sid + extra

		case AUT_PATH:
			if pos+2 > len(data) {
				return
			}
			pathLen := int(binary.BigEndian.Uint16(data[pos:]))
			pos += 2
			if pos+pathLen > len(data) {
				return
			}
			path := string(data[pos : pos+pathLen-1]) // -1 for null terminator
			if event.Path == "" {
				event.Path = path
			} else {
				event.Path2 = path
			}
			pos += pathLen

		case AUT_RETURN32:
			if pos+5 > len(data) {
				return
			}
			errNo := data[pos]
			pos++
			event.ReturnVal = int32(binary.BigEndian.Uint32(data[pos:]))
			pos += 4
			event.Success = errNo == 0

		case AUT_SOCKINET32:
			if pos+8 > len(data) {
				return
			}
			// family (2) + port (2) + addr (4) = 8 bytes
			pos += 2 // family
			event.SockPort = binary.BigEndian.Uint16(data[pos:])
			pos += 2
			addr := data[pos : pos+4]
			event.SockAddr = fmt.Sprintf("%d.%d.%d.%d", addr[0], addr[1], addr[2], addr[3])
			pos += 4

		case AUT_TRAILER:
			// End of record
			pos += 6
			goto done

		default:
			// Skip unknown token - try to find next valid token
			// This is a simplification; real implementation would need token length table
			pos++
		}
	}

done:
	// Set event name
	event.EventName = eventTypeName(event.EventType)

	// Handle fork events to track child processes
	if event.EventType == AUE_FORK && event.Success {
		// The return value contains the child PID for fork
		if event.ReturnVal > 0 && m.hasPID(event.PID) {
			m.addChildPID(event.ReturnVal, event.PID)
		}
	}

	// Filter by PID - check if this PID or any ancestor is tracked
	if event.PID != 0 && m.hasPID(event.PID) {
		m.emitEvent(event)
	}
}

// emitEvent sends the audit event to the event bus
func (m *Monitor) emitEvent(event *AuditEvent) {
	var eventType events.EventType
	var data interface{}

	switch event.EventType {
	case AUE_OPEN, AUE_OPEN_R, AUE_OPEN_RC, AUE_OPEN_RTC, AUE_OPEN_RT,
		AUE_OPEN_RW, AUE_OPEN_RWC, AUE_OPEN_RWTC, AUE_OPEN_RWT,
		AUE_OPEN_W, AUE_OPEN_WC, AUE_OPEN_WTC, AUE_OPEN_WT:
		eventType = events.EventTypeFileOpen
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "open",
			Success:   event.Success,
		}

	case AUE_WRITE:
		eventType = events.EventTypeFileWrite
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "write",
			Success:   event.Success,
		}

	case AUE_READ:
		eventType = events.EventTypeFileRead
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "read",
			Success:   event.Success,
		}

	case AUE_UNLINK:
		eventType = events.EventTypeFileDelete
		data = events.FileEventData{
			Path:      event.Path,
			Operation: "delete",
			Success:   event.Success,
		}

	case AUE_RENAME:
		eventType = events.EventTypeFileRename
		data = events.FileEventData{
			Path:      event.Path,
			Path2:     event.Path2,
			Operation: "rename",
			Success:   event.Success,
		}

	case AUE_CONNECT:
		eventType = events.EventTypeNetConnect
		data = events.NetworkEventData{
			Address:   event.SockAddr,
			Port:      event.SockPort,
			Operation: "connect",
			Success:   event.Success,
		}

	case AUE_SOCKET:
		eventType = events.EventTypeNetSocket
		data = events.NetworkEventData{
			Operation: "socket",
			Success:   event.Success,
		}

	case AUE_EXECVE:
		eventType = events.EventTypeProcessExec
		data = events.ProcessEventData{
			Path:    event.Path,
			PID:     event.PID,
			Success: event.Success,
		}

	default:
		return // Unknown event type
	}

	m.bus.PublishNew(eventType, m.sessionID, data)
}

// eventTypeName returns a human-readable name for an event type
func eventTypeName(eventType uint16) string {
	switch eventType {
	case AUE_OPEN, AUE_OPEN_R, AUE_OPEN_RC, AUE_OPEN_RTC, AUE_OPEN_RT,
		AUE_OPEN_RW, AUE_OPEN_RWC, AUE_OPEN_RWTC, AUE_OPEN_RWT,
		AUE_OPEN_W, AUE_OPEN_WC, AUE_OPEN_WTC, AUE_OPEN_WT:
		return "open"
	case AUE_WRITE:
		return "write"
	case AUE_READ:
		return "read"
	case AUE_CLOSE:
		return "close"
	case AUE_UNLINK:
		return "unlink"
	case AUE_RENAME:
		return "rename"
	case AUE_EXECVE:
		return "execve"
	case AUE_FORK:
		return "fork"
	case AUE_EXIT:
		return "exit"
	case AUE_CONNECT:
		return "connect"
	case AUE_SOCKET:
		return "socket"
	case AUE_BIND:
		return "bind"
	case AUE_SENDTO:
		return "sendto"
	case AUE_RECVFROM:
		return "recvfrom"
	default:
		return fmt.Sprintf("unknown(%d)", eventType)
	}
}

// IsAvailable checks if audit monitoring is available on this system
func IsAvailable() bool {
	_, err := os.Stat("/dev/auditpipe")
	return err == nil
}

// RequiresRoot returns true since audit monitoring requires root
func RequiresRoot() bool {
	return true
}

// getChildPIDs returns all direct child PIDs of a process using pgrep
func getChildPIDs(parentPID int32) []int32 {
	var children []int32

	// Use pgrep to find direct children
	cmd := fmt.Sprintf("pgrep -P %d 2>/dev/null", parentPID)
	out, err := execCommand(cmd)
	if err != nil {
		return children
	}

	// Parse output - one PID per line
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var pid int64
		pid, err = strconv.ParseInt(line, 10, 32)
		if err == nil {
			children = append(children, int32(pid))
		}
	}

	return children
}

// execCommand runs a shell command and returns output
func execCommand(cmd string) (string, error) {
	out, err := exec.Command("sh", "-c", cmd).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}
