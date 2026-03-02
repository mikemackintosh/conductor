package pty

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Note: VT emulation (vt.go) is available but not used for rendering.
// It can be enabled later for differential rendering if needed.

// ProxyConfig holds configuration for the PTY proxy.
type ProxyConfig struct {
	// MaxHistoryLines is the maximum number of lines to store for lookback.
	// Default: 100000
	MaxHistoryLines int

	// LookbackKeyLegacy is the legacy escape sequence to toggle lookback mode.
	// Default: 0x1E (Ctrl+6)
	LookbackKeyLegacy []byte

	// LookbackKeyKitty is the Kitty protocol sequence to toggle lookback mode.
	// Default: ESC [ 54 ; 5 u
	LookbackKeyKitty []byte

	// AutoLookbackTimeout triggers automatic history dump after idle.
	// Set to 0 to disable. Default: 15s
	AutoLookbackTimeout time.Duration

	// RenderDelay is how long to wait before rendering VT screen.
	// Default: 5ms
	RenderDelay time.Duration

	// SyncBlockDelay is how long to wait during sync blocks.
	// Default: 50ms
	SyncBlockDelay time.Duration

	// LookbackKeyName is the human-readable name for the lookback key.
	// Default: "Ctrl+6"
	LookbackKeyName string
}

// DefaultProxyConfig returns the default proxy configuration.
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		MaxHistoryLines:     100000,
		LookbackKeyLegacy:   LegacyLookbackKey(),
		LookbackKeyKitty:    KittyLookbackKey(),
		AutoLookbackTimeout: 15 * time.Second,
		RenderDelay:         5 * time.Millisecond,
		SyncBlockDelay:      50 * time.Millisecond,
		LookbackKeyName:     "Ctrl+6",
	}
}

// Proxy is a PTY proxy that provides history buffering and lookback mode.
// Output is passed through directly (no differential rendering for now).
type Proxy struct {
	mu     sync.Mutex
	config ProxyConfig

	// PTY file descriptor
	master *os.File

	// History buffer for lookback
	history *LineBuffer

	// Sync block detection (for history management)
	syncDetector *SyncDetector
	altScreen    *AltScreenDetector

	// Kitty keyboard protocol tracking
	kitty *KittyTracker

	// State
	inLookbackMode   bool
	lookbackCache    []byte
	lookbackKeyBuf   []byte
	lastOutputTime   time.Time
	lastInputTime    time.Time
	lastAutoLookback time.Time

	// Callbacks
	onOutput func([]byte) // Called with raw output for event logging
	onInput  func([]byte) // Called with raw input for event logging
}

// NewProxy creates a new PTY proxy.
func NewProxy(master *os.File, rows, cols int, config ProxyConfig) *Proxy {
	if config.MaxHistoryLines <= 0 {
		config.MaxHistoryLines = 100000
	}
	if config.LookbackKeyLegacy == nil {
		config.LookbackKeyLegacy = LegacyLookbackKey()
	}
	if config.LookbackKeyKitty == nil {
		config.LookbackKeyKitty = KittyLookbackKey()
	}
	if config.LookbackKeyName == "" {
		config.LookbackKeyName = "Ctrl+6"
	}

	history := NewLineBuffer(config.MaxHistoryLines)
	// Seed history with clear screen so replay starts fresh
	history.Push(ClearScreen)
	history.Push(CursorHome)

	return &Proxy{
		config:         config,
		master:         master,
		history:        history,
		syncDetector:   NewSyncDetector(),
		altScreen:      NewAltScreenDetector(),
		kitty:          NewKittyTracker(),
		lookbackKeyBuf: make([]byte, 0, InputBufferCapacity),
	}
}

// SetOutputCallback sets a callback for raw output (for event logging).
func (p *Proxy) SetOutputCallback(cb func([]byte)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onOutput = cb
}

// SetInputCallback sets a callback for raw input (for event logging).
func (p *Proxy) SetInputCallback(cb func([]byte)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onInput = cb
}

// Run starts the proxy event loop.
// This blocks until the master PTY is closed or an error occurs.
func (p *Proxy) Run(stdin io.Reader, stdout io.Writer) error {
	// Channels for communication
	masterData := make(chan []byte, 16)
	stdinData := make(chan []byte, 16)
	errChan := make(chan error, 2)
	done := make(chan struct{})

	// Read from PTY master
	go func() {
		buf := make([]byte, 65536)
		for {
			select {
			case <-done:
				return
			default:
				n, err := p.master.Read(buf)
				if err != nil {
					if err != io.EOF {
						errChan <- err
					}
					close(masterData)
					return
				}
				if n > 0 {
					data := make([]byte, n)
					copy(data, buf[:n])
					masterData <- data
				}
			}
		}
	}()

	// Read from stdin
	go func() {
		buf := make([]byte, 1024)
		for {
			select {
			case <-done:
				return
			default:
				n, err := stdin.Read(buf)
				if err != nil {
					if err != io.EOF {
						errChan <- err
					}
					close(stdinData)
					return
				}
				if n > 0 {
					data := make([]byte, n)
					copy(data, buf[:n])
					stdinData <- data
				}
			}
		}
	}()

	// Render timer
	renderTimer := time.NewTimer(100 * time.Millisecond)
	defer renderTimer.Stop()

	// Auto-lookback timer
	var autoLookbackTimer <-chan time.Time
	if p.config.AutoLookbackTimeout > 0 {
		ticker := time.NewTicker(p.config.AutoLookbackTimeout)
		defer ticker.Stop()
		autoLookbackTimer = ticker.C
	}

	for {
		select {
		case data, ok := <-masterData:
			if !ok {
				close(done)
				// Final render
				p.flushRender(stdout)
				return nil
			}
			p.processOutput(data, stdout)

		case data, ok := <-stdinData:
			if !ok {
				close(done)
				return nil
			}
			p.processInput(data, stdout)

		case <-renderTimer.C:
			p.flushRender(stdout)
			renderTimer.Reset(100 * time.Millisecond)

		case <-autoLookbackTimer:
			p.checkAutoLookback(stdout)

		case err := <-errChan:
			close(done)
			return err
		}
	}
}

// processOutput handles data from the PTY master.
func (p *Proxy) processOutput(data []byte, stdout io.Writer) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.lastOutputTime = time.Now()

	// Call output callback if set
	if p.onOutput != nil {
		p.onOutput(data)
	}

	// Check for alternate screen transitions
	p.altScreen.Process(data)

	// If in lookback mode, cache output for later
	if p.inLookbackMode {
		p.lookbackCache = append(p.lookbackCache, data...)
		return
	}

	// Pass through ALL output directly - no buffering
	stdout.Write(data)

	// Add to history (unless in alternate screen mode like vim)
	if !p.altScreen.InAltScreen() {
		// Check for full redraw pattern to clear history
		if bytes.Contains(data, SyncStart) && IsFullRedraw(data) {
			p.history.Clear()
			p.history.Push(ClearScreen)
			p.history.Push(CursorHome)
		}
		p.history.Push(data)
	}

	// Track Kitty protocol state
	p.kitty.ProcessOutput(data)
}

// processInput handles data from stdin.
func (p *Proxy) processInput(data []byte, stdout io.Writer) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.lastInputTime = time.Now()

	// Call input callback if set (for stdin event logging)
	if p.onInput != nil {
		p.onInput(data)
	}

	// If in alternate screen, pass through directly
	if p.altScreen.InAltScreen() {
		p.master.Write(data)
		return
	}

	// Determine which lookback key sequence to use
	lookbackKey := p.config.LookbackKeyLegacy
	if p.kitty.Enabled() {
		lookbackKey = p.config.LookbackKeyKitty
	}

	// Process each byte for lookback key detection
	for _, b := range data {
		// Handle Ctrl+C in lookback mode
		if p.inLookbackMode && b == 0x03 {
			p.lookbackKeyBuf = p.lookbackKeyBuf[:0]
			p.exitLookbackMode(stdout)
			continue
		}

		// Check for lookback key match
		p.lookbackKeyBuf = append(p.lookbackKeyBuf, b)

		// Trim buffer if too long
		if len(p.lookbackKeyBuf) > len(lookbackKey) {
			excess := len(p.lookbackKeyBuf) - len(lookbackKey)
			p.lookbackKeyBuf = p.lookbackKeyBuf[excess:]
		}

		if bytes.Equal(p.lookbackKeyBuf, lookbackKey) {
			// Lookback key pressed
			p.lookbackKeyBuf = p.lookbackKeyBuf[:0]
			if p.inLookbackMode {
				p.exitLookbackMode(stdout)
			} else {
				p.enterLookbackMode(stdout)
			}
			continue
		}

		// Check for partial match
		if len(p.lookbackKeyBuf) > 0 && len(p.lookbackKeyBuf) < len(lookbackKey) {
			if bytes.Equal(p.lookbackKeyBuf, lookbackKey[:len(p.lookbackKeyBuf)]) {
				// Partial match, wait for more input
				continue
			}
		}

		// No match, forward buffered input to PTY
		if !p.inLookbackMode {
			p.master.Write(p.lookbackKeyBuf)
		}
		p.lookbackKeyBuf = p.lookbackKeyBuf[:0]
	}
}

// flushRender is a no-op now since we pass through directly.
// Kept for potential future use.
func (p *Proxy) flushRender(stdout io.Writer) {
	// No-op - we now pass through output directly
}

// checkAutoLookback triggers automatic lookback if idle.
func (p *Proxy) checkAutoLookback(stdout io.Writer) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.config.AutoLookbackTimeout == 0 {
		return
	}

	if p.inLookbackMode || p.altScreen.InAltScreen() {
		return
	}

	// Check if enough time has passed since last input
	if time.Since(p.lastInputTime) < p.config.AutoLookbackTimeout {
		return
	}

	// Check if there's been new output since last auto-lookback
	if !p.lastAutoLookback.IsZero() {
		if p.lastOutputTime.Before(p.lastAutoLookback) {
			return
		}
		if time.Since(p.lastAutoLookback) < p.config.AutoLookbackTimeout {
			return
		}
	}

	// Dump history
	p.dumpHistory(stdout)
	p.lastAutoLookback = time.Now()
}

// dumpHistory writes the full history buffer to stdout.
func (p *Proxy) dumpHistory(stdout io.Writer) {
	stdout.Write(ClearScreen)
	stdout.Write(CursorHome)
	stdout.Write(p.history.Bytes())
}

// enterLookbackMode enters lookback mode.
func (p *Proxy) enterLookbackMode(stdout io.Writer) {
	p.inLookbackMode = true
	p.lookbackCache = p.lookbackCache[:0]

	// Dump history
	stdout.Write(ClearScreen)
	stdout.Write(CursorHome)
	stdout.Write(p.history.Bytes())

	// Show lookback mode message
	msg := fmt.Sprintf("\r\n\x1b[7m--- LOOKBACK MODE: press %s or Ctrl+C to exit ---\x1b[0m\r\n",
		p.config.LookbackKeyName)
	stdout.Write([]byte(msg))
}

// exitLookbackMode exits lookback mode.
func (p *Proxy) exitLookbackMode(stdout io.Writer) {
	p.inLookbackMode = false

	// Reset sync state since we may have missed markers during lookback
	p.syncDetector.Reset()

	// Clear screen and trigger child to redraw by sending SIGWINCH
	// This is done by the resize handler in the caller

	// Write any cached output that arrived during lookback
	if len(p.lookbackCache) > 0 {
		cached := p.lookbackCache
		p.lookbackCache = nil

		// Add to history and write to stdout
		p.history.Push(cached)
		stdout.Write(cached)
	}
}

// Resize is called when the terminal size changes.
// Currently a no-op since we pass through directly, but kept for future use.
func (p *Proxy) Resize(rows, cols int) {
	// No-op - PTY resize is handled by the wrapper
}

// InLookbackMode returns whether lookback mode is active.
func (p *Proxy) InLookbackMode() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inLookbackMode
}

// InAltScreen returns whether alternate screen mode is active.
func (p *Proxy) InAltScreen() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.altScreen.InAltScreen()
}

// HistoryLineCount returns the number of lines in history.
func (p *Proxy) HistoryLineCount() int {
	return p.history.LineCount()
}

// HistoryBytes returns the total bytes in history.
func (p *Proxy) HistoryBytes() int {
	return p.history.TotalBytes()
}

// WriteToMaster writes data directly to the PTY master.
func (p *Proxy) WriteToMaster(data []byte) (int, error) {
	return p.master.Write(data)
}
