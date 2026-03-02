package wrapper

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/google/uuid"
	"github.com/mikemackintosh/conductor/internal/ansi"
	"github.com/mikemackintosh/conductor/internal/env"
	"github.com/mikemackintosh/conductor/internal/events"
	ptyproxy "github.com/mikemackintosh/conductor/internal/pty"
)

// Session represents a wrapped CLI session
type Session struct {
	ID        string
	Tool      string
	Args      []string
	StartTime time.Time
	EndTime   time.Time
	ExitCode  int

	cmd      *exec.Cmd
	ptyFile  *os.File
	bus      *events.Bus
	injector *env.Injector
	masker   *env.Masker
	workDir  string

	mu     sync.Mutex
	done   chan struct{}
	closed bool

	// PTY proxy for differential rendering and lookback
	proxy      *ptyproxy.Proxy
	proxyDone  chan struct{}
	useProxy   bool

	// Output buffering (used when proxy is disabled)
	outputBuffer   []byte
	outputMu       sync.Mutex
	outputTimer    *time.Timer
	bufferDuration time.Duration

	// Deduplication
	lastContent string

	// Stdin buffering (emit only on Enter)
	stdinBuffer []byte
	stdinMu     sync.Mutex
}

// Config holds configuration for a new session
type Config struct {
	Tool       string
	Args       []string
	Env        map[string]string
	WorkingDir string
	Bus        *events.Bus
	Injector   *env.Injector
	Masker     *env.Masker

	// EnableProxy enables the PTY proxy for differential rendering and lookback
	EnableProxy bool
	// ProxyConfig holds PTY proxy configuration (uses defaults if nil)
	ProxyConfig *ptyproxy.ProxyConfig
}

// NewSession creates a new wrapped session
func NewSession(cfg Config) (*Session, error) {
	if cfg.Tool == "" {
		return nil, fmt.Errorf("tool is required")
	}

	if cfg.Bus == nil {
		return nil, fmt.Errorf("event bus is required")
	}

	// Create default injector if not provided
	injector := cfg.Injector
	if injector == nil {
		injector = env.NewInjector()
	}

	// Apply additional env vars from config
	if cfg.Env != nil {
		injector.SetMap(cfg.Env)
	}

	// Create default masker if not provided
	masker := cfg.Masker
	if masker == nil {
		masker = env.NewMasker()
		// Auto-extract secrets from environment
		masker.ExtractFromEnv(injector.Build())
	}

	workDir := cfg.WorkingDir
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			workDir = "/"
		}
	}

	session := &Session{
		ID:             uuid.New().String(),
		Tool:           cfg.Tool,
		Args:           cfg.Args,
		bus:            cfg.Bus,
		injector:       injector,
		masker:         masker,
		workDir:        workDir,
		done:           make(chan struct{}),
		bufferDuration: 500 * time.Millisecond, // Batch output within 500ms windows
		useProxy:       cfg.EnableProxy,
	}

	return session, nil
}

// Start begins the wrapped process
func (s *Session) Start() error {
	return s.StartWithSize(24, 80)
}

// StartWithSize begins the wrapped process with specific terminal dimensions.
func (s *Session) StartWithSize(rows, cols int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return fmt.Errorf("session already closed")
	}

	s.StartTime = time.Now()

	// Find the tool binary
	toolPath, err := exec.LookPath(s.Tool)
	if err != nil {
		return fmt.Errorf("tool not found: %s: %w", s.Tool, err)
	}

	// Create the command
	s.cmd = exec.Command(toolPath, s.Args...)
	s.cmd.Env = s.injector.Build()
	s.cmd.Dir = s.workDir

	// Start with PTY for interactive support
	ptmx, err := pty.Start(s.cmd)
	if err != nil {
		return fmt.Errorf("failed to start with pty: %w", err)
	}
	s.ptyFile = ptmx

	// Set initial PTY size
	pty.Setsize(s.ptyFile, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})

	// Create PTY proxy if enabled
	if s.useProxy {
		s.proxyDone = make(chan struct{})
		proxyConfig := ptyproxy.DefaultProxyConfig()
		s.proxy = ptyproxy.NewProxy(s.ptyFile, rows, cols, proxyConfig)

		// Set up output callback for event logging
		s.proxy.SetOutputCallback(func(data []byte) {
			s.bufferOutput(data)
		})

		// Set up input callback for stdin event logging (buffers until Enter)
		s.proxy.SetInputCallback(func(data []byte) {
			s.bufferStdin(data)
		})
	}

	// Emit session start event
	s.bus.PublishNew(events.EventTypeSessionStart, s.ID, events.SessionStartData{
		Tool:       s.Tool,
		Args:       s.Args,
		WorkingDir: s.workDir,
	})

	s.bus.PublishNew(events.EventTypeProcessStart, s.ID, events.ProcessData{
		PID:     s.cmd.Process.Pid,
		Command: s.Tool,
		Args:    s.Args,
	})

	// Start I/O handlers (only if not using proxy)
	if !s.useProxy {
		go s.handleOutput()
	}

	return nil
}

// handleOutput reads from PTY and emits events
func (s *Session) handleOutput() {
	reader := bufio.NewReader(s.ptyFile)
	buf := make([]byte, 4096)

	for {
		select {
		case <-s.done:
			s.flushOutputBuffer()
			return
		default:
			n, err := reader.Read(buf)
			if n > 0 {
				// Get raw content for stdout
				rawContent := buf[:n]

				// Write to actual stdout immediately (unmasked for user)
				os.Stdout.Write(rawContent)

				// Buffer content for batched event emission
				s.bufferOutput(rawContent)
			}

			if err != nil {
				s.flushOutputBuffer()
				if err != io.EOF {
					s.bus.PublishNew(events.EventTypeError, s.ID, events.ErrorData{
						Message: fmt.Sprintf("read error: %v", err),
					})
				}
				return
			}
		}
	}
}

// bufferOutput adds content to the buffer and schedules a flush
func (s *Session) bufferOutput(data []byte) {
	s.outputMu.Lock()
	defer s.outputMu.Unlock()

	s.outputBuffer = append(s.outputBuffer, data...)

	// Reset or create the flush timer
	if s.outputTimer != nil {
		s.outputTimer.Stop()
	}
	s.outputTimer = time.AfterFunc(s.bufferDuration, s.flushOutputBuffer)
}

// flushOutputBuffer emits the buffered output as a single event
func (s *Session) flushOutputBuffer() {
	s.outputMu.Lock()
	defer s.outputMu.Unlock()

	if len(s.outputBuffer) == 0 {
		return
	}

	// Clean content for display (strips ANSI, decorative lines, etc.)
	cleanContent := ansi.CleanForDisplay(string(s.outputBuffer))
	cleanContent = strings.TrimSpace(cleanContent)
	maskedContent := s.masker.Mask(cleanContent)

	// Clear buffer first
	s.outputBuffer = s.outputBuffer[:0]

	// Skip if no meaningful content
	if len(maskedContent) < 3 || isJunkContent(maskedContent) {
		return
	}

	// Skip if this is similar to the last content (incremental typing)
	if isSimilarContent(s.lastContent, maskedContent) {
		return
	}

	// Update last content for deduplication
	s.lastContent = maskedContent

	s.bus.PublishNew(events.EventTypeStdoutRead, s.ID, events.IOData{
		Content: maskedContent,
		Size:    len(maskedContent),
	})
}

// isJunkContent checks if content is meaningless fragments
func isJunkContent(s string) bool {
	// Skip very short content that's likely escape sequence remnants
	if len(s) < 3 {
		return true
	}

	// Skip content that's mostly brackets/special chars (escape sequence remnants)
	special := 0
	letters := 0
	for _, r := range s {
		if r == '[' || r == '<' || r == '>' || r == ']' || r == '?' || r == '~' {
			special++
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			letters++
		}
	}

	// If more than half is special characters, it's junk
	if special > len(s)/2 {
		return true
	}

	// For short strings (< 20 chars), be more aggressive:
	// If it has brackets AND very few letters, it's likely escape sequence noise
	if len(s) < 20 && special > 0 && letters < 3 {
		return true
	}

	// Specific patterns that are terminal protocol noise
	trimmed := strings.TrimSpace(s)
	// Kitty keyboard protocol responses and similar
	if strings.Contains(trimmed, "[<") || strings.Contains(trimmed, "[>") ||
		strings.Contains(trimmed, "[?") {
		// If these patterns exist and string is short, it's noise
		if len(trimmed) < 30 {
			return true
		}
	}

	return false
}

// isPromptContent checks if content looks like a shell prompt (not actual command output)
func isPromptContent(s string) bool {
	trimmed := strings.TrimSpace(s)
	lines := strings.Split(trimmed, "\n")

	// If multi-line, only check last few lines (prompt is usually at end)
	checkLines := lines
	if len(lines) > 3 {
		checkLines = lines[len(lines)-3:]
	}

	promptIndicators := []string{
		"❯", "λ", "➜", "→", "▶", "›", // Common prompt symbols
		"$ ", "# ", "% ", "> ",         // Traditional prompts
	}

	for _, line := range checkLines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for _, indicator := range promptIndicators {
			if strings.Contains(line, indicator) {
				// Looks like a prompt line - if content is short, it's just prompt refresh
				if len(trimmed) < 200 {
					return true
				}
			}
		}
	}
	return false
}

// isSimilarContent checks if new content is just an incremental update of old content
// This handles cases like repeated TUI updates where only timestamps or line counts change
func isSimilarContent(old, new string) bool {
	if old == "" {
		return false
	}

	// If new content is just prompt refreshes, skip it
	if isPromptContent(new) && isPromptContent(old) {
		return true
	}

	// Detect single character additions (typing)
	if len(new) > 0 && len(old) > 0 {
		// Check if this is incremental typing (differs by 1-5 chars at the end)
		diff := len(new) - len(old)
		if diff >= 1 && diff <= 5 {
			// Check if old is a prefix of new (typing forward)
			if strings.HasPrefix(new, old) {
				return true
			}
		}
		// Check for backspace (new is shorter by 1-5 chars)
		if diff >= -5 && diff <= -1 {
			if strings.HasPrefix(old, new) {
				return true
			}
		}
	}

	oldLines := strings.Split(strings.TrimSpace(old), "\n")
	newLines := strings.Split(strings.TrimSpace(new), "\n")

	// Get first 3 non-empty lines from each for comparison
	oldFirst := getFirstNonEmptyLines(oldLines, 3)
	newFirst := getFirstNonEmptyLines(newLines, 3)

	// If the first few lines are identical, it's likely a TUI refresh
	if len(oldFirst) > 0 && len(newFirst) > 0 {
		allSame := true
		minLen := len(oldFirst)
		if len(newFirst) < minLen {
			minLen = len(newFirst)
		}
		for i := 0; i < minLen; i++ {
			if strings.TrimSpace(oldFirst[i]) != strings.TrimSpace(newFirst[i]) {
				allSame = false
				break
			}
		}
		if allSame && minLen >= 2 {
			return true
		}
	}

	// If new is a prefix of old (user deleted text), skip
	if strings.HasPrefix(old, new) && len(new) < len(old) {
		return true
	}

	// If old is a prefix of new (content being appended), check if it's minor
	if strings.HasPrefix(new, old) {
		diff := len(new) - len(old)
		// If only a small amount was added, it's incremental
		if diff > 0 && diff < 50 {
			return true
		}
	}

	// Check line-by-line similarity for same-length content
	if len(oldLines) == len(newLines) && len(oldLines) > 0 {
		same := 0
		for i := range oldLines {
			if strings.TrimSpace(oldLines[i]) == strings.TrimSpace(newLines[i]) {
				same++
			}
		}
		// If 70% or more lines are the same, consider it similar
		if float64(same)/float64(len(oldLines)) >= 0.7 {
			return true
		}
	}

	return false
}

// getFirstNonEmptyLines returns the first n non-empty lines
func getFirstNonEmptyLines(lines []string, n int) []string {
	var result []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			result = append(result, line)
			if len(result) >= n {
				break
			}
		}
	}
	return result
}

// WriteInput sends input to the wrapped process
func (s *Session) WriteInput(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.ptyFile == nil {
		return fmt.Errorf("session not running")
	}

	_, err := s.ptyFile.Write(data)
	if err != nil {
		return err
	}

	// Buffer stdin and only emit on Enter
	s.bufferStdin(data)

	return nil
}

// bufferStdin accumulates input and emits event only when Enter is pressed
func (s *Session) bufferStdin(data []byte) {
	s.stdinMu.Lock()
	defer s.stdinMu.Unlock()

	for _, b := range data {
		if b == '\r' || b == '\n' {
			// Enter pressed - emit the buffered input
			if len(s.stdinBuffer) > 0 {
				content := strings.TrimSpace(string(s.stdinBuffer))
				if content != "" {
					maskedContent := s.masker.Mask(content)
					s.bus.PublishNew(events.EventTypeStdinWrite, s.ID, events.IOData{
						Content: maskedContent,
						Size:    len(maskedContent),
					})
				}
				s.stdinBuffer = s.stdinBuffer[:0]
			}
		} else if b == 127 || b == 8 {
			// Backspace - remove last character from buffer
			if len(s.stdinBuffer) > 0 {
				s.stdinBuffer = s.stdinBuffer[:len(s.stdinBuffer)-1]
			}
		} else if b >= 32 {
			// Printable character - add to buffer
			s.stdinBuffer = append(s.stdinBuffer, b)
		}
		// Ignore other control characters
	}
}

// Wait waits for the process to complete
func (s *Session) Wait() error {
	if s.cmd == nil {
		return fmt.Errorf("session not started")
	}

	err := s.cmd.Wait()
	s.EndTime = time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cmd.ProcessState != nil {
		s.ExitCode = s.cmd.ProcessState.ExitCode()
	}

	// Emit process exit event
	s.bus.PublishNew(events.EventTypeProcessExit, s.ID, events.ProcessData{
		PID:      s.cmd.Process.Pid,
		Command:  s.Tool,
		ExitCode: s.ExitCode,
	})

	// Emit session end event
	s.bus.PublishNew(events.EventTypeSessionEnd, s.ID, events.SessionEndData{
		ExitCode: s.ExitCode,
		Duration: s.EndTime.Sub(s.StartTime),
	})

	return err
}

// Stop terminates the wrapped process
func (s *Session) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true
	close(s.done)

	if s.ptyFile != nil {
		s.ptyFile.Close()
	}

	if s.cmd != nil && s.cmd.Process != nil {
		return s.cmd.Process.Kill()
	}

	return nil
}

// Resize updates the PTY size
func (s *Session) Resize(rows, cols uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ptyFile == nil {
		return fmt.Errorf("session not running")
	}

	// Resize the proxy if enabled
	if s.proxy != nil {
		s.proxy.Resize(int(rows), int(cols))
	}

	return pty.Setsize(s.ptyFile, &pty.Winsize{
		Rows: rows,
		Cols: cols,
	})
}

// PTY returns the PTY file for direct access (stdin forwarding)
func (s *Session) PTY() *os.File {
	return s.ptyFile
}

// AddSecret adds a secret to be masked in output
func (s *Session) AddSecret(secret string) {
	s.masker.AddSecret(secret)
}

// Injector returns the environment injector
func (s *Session) Injector() *env.Injector {
	return s.injector
}

// Masker returns the secret masker
func (s *Session) Masker() *env.Masker {
	return s.masker
}

// RunProxy runs the PTY proxy, handling stdin/stdout.
// This blocks until the proxy exits. Only call this when proxy is enabled.
func (s *Session) RunProxy(stdin io.Reader, stdout io.Writer) error {
	if s.proxy == nil {
		return fmt.Errorf("proxy not enabled")
	}
	return s.proxy.Run(stdin, stdout)
}

// HasProxy returns whether the session has a proxy enabled.
func (s *Session) HasProxy() bool {
	return s.useProxy && s.proxy != nil
}

// Proxy returns the PTY proxy for advanced control.
func (s *Session) Proxy() *ptyproxy.Proxy {
	return s.proxy
}
