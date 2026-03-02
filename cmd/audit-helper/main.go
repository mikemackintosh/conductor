// audit-helper is a minimal privileged helper that reads from /dev/auditpipe
// and sends events to the main conductor process via a Unix socket.
// This binary should be run with elevated privileges (via Touch ID auth)
// while the main conductor process and Claude remain unprivileged.
package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// AuditEvent represents a parsed audit event
type AuditEvent struct {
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

// Event types we care about
const (
	AUE_OPEN       = 72
	AUE_OPEN_R     = 73
	AUE_OPEN_RC    = 74
	AUE_OPEN_RTC   = 75
	AUE_OPEN_RT    = 76
	AUE_OPEN_RW    = 77
	AUE_OPEN_RWC   = 78
	AUE_OPEN_RWTC  = 79
	AUE_OPEN_RWT   = 80
	AUE_OPEN_W     = 81
	AUE_OPEN_WC    = 82
	AUE_OPEN_WTC   = 83
	AUE_OPEN_WT    = 84
	AUE_WRITE      = 4
	AUE_READ       = 3
	AUE_CLOSE      = 112
	AUE_UNLINK     = 10
	AUE_RENAME     = 128
	AUE_EXECVE     = 23
	AUE_FORK       = 2
	AUE_EXIT       = 1
	AUE_CONNECT    = 25202
	AUE_SOCKET     = 25201
	AUE_BIND       = 25204
	AUE_SENDTO     = 25205
	AUE_RECVFROM   = 25206
)

// Token types
const (
	AUT_HEADER32    = 0x14
	AUT_HEADER64    = 0x74
	AUT_SUBJECT32   = 0x24
	AUT_SUBJECT64   = 0x77
	AUT_PATH        = 0x23
	AUT_RETURN32    = 0x27
	AUT_SOCKINET32  = 0x80
	AUT_SOCKINET128 = 0x81
	AUT_TRAILER     = 0x13
)

var (
	socketPath string
	targetPIDs map[int32]bool
	allPIDs    map[int32]int32 // child -> parent mapping
	pidMu      sync.RWMutex
)

func main() {
	flag.StringVar(&socketPath, "socket", "/tmp/conductor-audit.sock", "Unix socket path")
	pidsFlag := flag.String("pids", "", "Comma-separated list of PIDs to monitor")
	flag.Parse()

	targetPIDs = make(map[int32]bool)
	allPIDs = make(map[int32]int32)

	// Parse initial PIDs
	if *pidsFlag != "" {
		for _, p := range strings.Split(*pidsFlag, ",") {
			if pid, err := strconv.ParseInt(strings.TrimSpace(p), 10, 32); err == nil {
				targetPIDs[int32(pid)] = true
				allPIDs[int32(pid)] = 0
				// Scan for existing children
				scanChildren(int32(pid))
			}
		}
	}

	// Remove old socket
	os.Remove(socketPath)

	// Create Unix socket listener
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create socket: %v\n", err)
		os.Exit(1)
	}
	defer listener.Close()
	defer os.Remove(socketPath)

	// Make socket accessible to non-root users
	os.Chmod(socketPath, 0666)

	fmt.Fprintf(os.Stderr, "Audit helper started, socket: %s\n", socketPath)

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Track connected clients
	clients := make(map[net.Conn]bool)
	clientsMu := sync.Mutex{}
	eventChan := make(chan *AuditEvent, 1000)

	// Accept connections
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			clientsMu.Lock()
			clients[conn] = true
			clientsMu.Unlock()

			// Handle incoming commands (like adding PIDs)
			go handleClient(conn, &clientsMu, clients)
		}
	}()

	// Broadcast events to clients
	go func() {
		for event := range eventChan {
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			data = append(data, '\n')

			clientsMu.Lock()
			for conn := range clients {
				conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
				if _, err := conn.Write(data); err != nil {
					conn.Close()
					delete(clients, conn)
				}
			}
			clientsMu.Unlock()
		}
	}()

	// Open audit pipe
	fd, err := syscall.Open("/dev/auditpipe", syscall.O_RDONLY, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open /dev/auditpipe: %v\n", err)
		os.Exit(1)
	}
	defer syscall.Close(fd)

	fmt.Fprintf(os.Stderr, "Reading from audit pipe...\n")

	// Start child scanner
	go childScanner()

	// Read loop
	buf := make([]byte, 64*1024)
	done := make(chan struct{})

	go func() {
		<-sigChan
		close(done)
		syscall.Close(fd)
	}()

	for {
		select {
		case <-done:
			return
		default:
			n, err := syscall.Read(fd, buf)
			if err != nil {
				if err == syscall.EINTR {
					continue
				}
				return
			}
			if n > 0 {
				if event := parseRecord(buf[:n]); event != nil {
					eventChan <- event
				}
			}
		}
	}
}

func handleClient(conn net.Conn, mu *sync.Mutex, clients map[net.Conn]bool) {
	defer func() {
		mu.Lock()
		delete(clients, conn)
		mu.Unlock()
		conn.Close()
	}()

	buf := make([]byte, 1024)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return
		}

		// Parse command: "ADD_PID:1234" or "REMOVE_PID:1234"
		cmd := strings.TrimSpace(string(buf[:n]))
		if strings.HasPrefix(cmd, "ADD_PID:") {
			pidStr := strings.TrimPrefix(cmd, "ADD_PID:")
			if pid, err := strconv.ParseInt(pidStr, 10, 32); err == nil {
				pidMu.Lock()
				targetPIDs[int32(pid)] = true
				allPIDs[int32(pid)] = 0
				scanChildrenLocked(int32(pid))
				pidMu.Unlock()
				fmt.Fprintf(os.Stderr, "Added PID: %d\n", pid)
			}
		} else if strings.HasPrefix(cmd, "REMOVE_PID:") {
			pidStr := strings.TrimPrefix(cmd, "REMOVE_PID:")
			if pid, err := strconv.ParseInt(pidStr, 10, 32); err == nil {
				pidMu.Lock()
				delete(targetPIDs, int32(pid))
				pidMu.Unlock()
				fmt.Fprintf(os.Stderr, "Removed PID: %d\n", pid)
			}
		}
	}
}

func hasPID(pid int32) bool {
	pidMu.RLock()
	defer pidMu.RUnlock()

	if targetPIDs[pid] {
		return true
	}
	if _, exists := allPIDs[pid]; exists {
		return true
	}
	return false
}

func childScanner() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		pidMu.Lock()
		for pid := range targetPIDs {
			scanChildrenLocked(pid)
		}
		for pid := range allPIDs {
			scanChildrenLocked(pid)
		}
		pidMu.Unlock()
	}
}

func scanChildren(parentPID int32) {
	pidMu.Lock()
	defer pidMu.Unlock()
	scanChildrenLocked(parentPID)
}

func scanChildrenLocked(parentPID int32) {
	children := getChildPIDs(parentPID)
	for _, child := range children {
		if _, exists := allPIDs[child]; !exists {
			allPIDs[child] = parentPID
			scanChildrenLocked(child)
		}
	}
}

func getChildPIDs(parentPID int32) []int32 {
	var children []int32

	// Use pgrep to find children
	out, err := exec.Command("pgrep", "-P", fmt.Sprintf("%d", parentPID)).Output()
	if err != nil {
		return children
	}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if pid, err := strconv.ParseInt(line, 10, 32); err == nil {
			children = append(children, int32(pid))
		}
	}
	return children
}

func parseRecord(data []byte) *AuditEvent {
	if len(data) < 18 {
		return nil
	}

	event := &AuditEvent{}
	pos := 0

	for pos < len(data) {
		if pos >= len(data) {
			break
		}

		tokenType := data[pos]
		pos++

		switch tokenType {
		case AUT_HEADER32:
			if pos+17 > len(data) {
				return nil
			}
			pos += 5
			event.EventType = binary.BigEndian.Uint16(data[pos:])
			pos += 2
			pos += 2
			secs := binary.BigEndian.Uint32(data[pos:])
			pos += 4
			nsecs := binary.BigEndian.Uint32(data[pos:])
			pos += 4
			event.Timestamp = time.Unix(int64(secs), int64(nsecs))

		case AUT_HEADER64:
			if pos+21 > len(data) {
				return nil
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
				return nil
			}
			pos += 4 // auid
			pos += 4 // euid
			pos += 4 // egid
			pos += 4 // ruid
			pos += 4 // rgid
			event.PID = int32(binary.BigEndian.Uint32(data[pos:]))
			pos += 4
			pos += 4 // sid
			pos += 4 // tid

		case AUT_SUBJECT64:
			if pos+36 > len(data) {
				return nil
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
				return nil
			}
			pathLen := int(binary.BigEndian.Uint16(data[pos:]))
			pos += 2
			if pos+pathLen > len(data) {
				return nil
			}
			path := string(data[pos : pos+pathLen-1])
			if event.Path == "" {
				event.Path = path
			} else {
				event.Path2 = path
			}
			pos += pathLen

		case AUT_RETURN32:
			if pos+5 > len(data) {
				return nil
			}
			errNo := data[pos]
			pos++
			event.ReturnVal = int32(binary.BigEndian.Uint32(data[pos:]))
			pos += 4
			event.Success = errNo == 0

		case AUT_SOCKINET32:
			if pos+8 > len(data) {
				return nil
			}
			// family (2) + port (2) + addr (4) = 8 bytes
			pos += 2 // family
			event.SockPort = binary.BigEndian.Uint16(data[pos:])
			pos += 2
			addr := data[pos : pos+4]
			event.SockAddr = fmt.Sprintf("%d.%d.%d.%d", addr[0], addr[1], addr[2], addr[3])
			pos += 4

		case AUT_TRAILER:
			pos += 6
			goto done

		default:
			pos++
		}
	}

done:
	event.EventName = eventTypeName(event.EventType)

	// Handle fork - track child
	if event.EventType == AUE_FORK && event.Success && event.ReturnVal > 0 {
		if hasPID(event.PID) {
			pidMu.Lock()
			allPIDs[event.ReturnVal] = event.PID
			pidMu.Unlock()
		}
	}

	// Filter by PID
	if event.PID != 0 && hasPID(event.PID) {
		return event
	}

	return nil
}

func eventTypeName(eventType uint16) string {
	switch eventType {
	case AUE_OPEN, AUE_OPEN_R, AUE_OPEN_RC, AUE_OPEN_RTC, AUE_OPEN_RT,
		AUE_OPEN_RW, AUE_OPEN_RWC, AUE_OPEN_RWTC, AUE_OPEN_RWT,
		AUE_OPEN_W, AUE_OPEN_WC, AUE_OPEN_WTC, AUE_OPEN_WT:
		return "file_open"
	case AUE_WRITE:
		return "file_write"
	case AUE_READ:
		return "file_read"
	case AUE_UNLINK:
		return "file_delete"
	case AUE_RENAME:
		return "file_rename"
	case AUE_EXECVE:
		return "process_exec"
	case AUE_FORK:
		return "fork"
	case AUE_CONNECT:
		return "net_connect"
	case AUE_SOCKET:
		return "net_socket"
	case AUE_BIND:
		return "net_bind"
	case AUE_SENDTO:
		return "net_send"
	case AUE_RECVFROM:
		return "net_recv"
	default:
		return fmt.Sprintf("unknown_%d", eventType)
	}
}
