package pty

import (
	"bytes"
	"sync"
)

// KittyTracker tracks the Kitty keyboard protocol state.
// The Kitty keyboard protocol uses a stack-based approach where:
// - ESC [ > flags u  pushes a new keyboard mode onto the stack
// - ESC [ = flags u  sets keyboard mode (replaces if stack empty, else updates top)
// - ESC [ < n u      pops n modes from the stack (default n=1)
//
// See: https://sw.kovidgoyal.net/kitty/keyboard-protocol/
type KittyTracker struct {
	mu        sync.Mutex
	supported bool // Terminal supports Kitty protocol
	stack     int  // Stack depth (number of pushed modes)
}

// NewKittyTracker creates a new Kitty protocol tracker.
func NewKittyTracker() *KittyTracker {
	return &KittyTracker{}
}

// ProcessOutput scans output for Kitty keyboard protocol sequences.
// This updates the internal state to track whether Kitty mode is active.
func (k *KittyTracker) ProcessOutput(data []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()

	// Scan for Kitty keyboard sequences
	// Push: ESC [ > n u (where n is flags, optional)
	// Pop:  ESC [ < n u (where n is count, optional)
	// Set:  ESC [ = n u

	pos := 0
	for pos < len(data) {
		// Look for ESC [
		idx := bytes.Index(data[pos:], []byte("\x1b["))
		if idx == -1 {
			break
		}
		pos += idx + 2 // Move past ESC [

		if pos >= len(data) {
			break
		}

		// Check for >, <, or = (Kitty keyboard modifiers)
		switch data[pos] {
		case '>': // Push
			if k.supported {
				// Find the 'u' terminator
				end := bytes.IndexByte(data[pos:], 'u')
				if end != -1 {
					k.stack++
					pos += end + 1
				} else {
					pos++
				}
			} else {
				pos++
			}
		case '<': // Pop
			// Find the 'u' terminator
			end := bytes.IndexByte(data[pos:], 'u')
			if end != -1 {
				// Parse count if present
				count := 1
				if end > 1 {
					// Try to parse number between < and u
					numStr := data[pos+1 : pos+end]
					for _, b := range numStr {
						if b >= '0' && b <= '9' {
							count = count*10 + int(b-'0')
						}
					}
				}
				if k.stack > 0 {
					k.stack -= count
					if k.stack < 0 {
						k.stack = 0
					}
				}
				pos += end + 1
			} else {
				pos++
			}
		case '=': // Set
			if k.supported {
				end := bytes.IndexByte(data[pos:], 'u')
				if end != -1 {
					// Set mode - if stack is 0, this pushes
					if k.stack == 0 {
						k.stack = 1
					}
					pos += end + 1
				} else {
					pos++
				}
			} else {
				pos++
			}
		default:
			// Not a Kitty sequence, continue
		}
	}
}

// ProcessInput scans input for Kitty keyboard protocol query responses.
// A response of ESC [ ? flags u indicates the terminal supports Kitty protocol.
func (k *KittyTracker) ProcessInput(data []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()

	// Look for query response: ESC [ ? n u
	if bytes.Contains(data, []byte("\x1b[?")) {
		idx := bytes.Index(data, []byte("\x1b[?"))
		end := bytes.IndexByte(data[idx+3:], 'u')
		if end != -1 {
			k.supported = true
		}
	}
}

// Enabled returns whether Kitty keyboard mode is currently active.
func (k *KittyTracker) Enabled() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.stack > 0
}

// Supported returns whether the terminal supports Kitty protocol.
func (k *KittyTracker) Supported() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.supported
}

// SetSupported explicitly sets whether Kitty protocol is supported.
// This is useful when detection is done externally.
func (k *KittyTracker) SetSupported(supported bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.supported = supported
}

// StackDepth returns the current Kitty mode stack depth.
func (k *KittyTracker) StackDepth() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.stack
}

// Reset clears all Kitty protocol state.
func (k *KittyTracker) Reset() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.stack = 0
	k.supported = false
}

// LegacyLookbackKey returns the legacy escape sequence for Ctrl+6 (0x1E).
func LegacyLookbackKey() []byte {
	return []byte{0x1E}
}

// KittyLookbackKey returns the Kitty keyboard protocol sequence for Ctrl+6.
// Ctrl+6 in Kitty: ESC [ 54 ; 5 u (keycode 54 = '6', modifier 5 = ctrl)
func KittyLookbackKey() []byte {
	return []byte("\x1b[54;5u")
}
