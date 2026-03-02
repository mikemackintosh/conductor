package pty

import (
	"bytes"
	"sync"
)

// SyncDetector detects and extracts synchronized output blocks.
// Synchronized output is wrapped in DEC private mode 2026 markers:
// - Start: ESC [ ? 2026 h
// - End:   ESC [ ? 2026 l
type SyncDetector struct {
	mu          sync.Mutex
	buffer      []byte
	inSyncBlock bool
}

// NewSyncDetector creates a new sync block detector.
func NewSyncDetector() *SyncDetector {
	return &SyncDetector{
		buffer: make([]byte, 0, SyncBufferCapacity),
	}
}

// SyncResult holds the result of processing data through the sync detector.
type SyncResult struct {
	// BeforeSync is content that appeared before any sync block
	BeforeSync []byte
	// SyncContent is content inside the sync block (excluding markers)
	SyncContent []byte
	// AfterSync is content that appeared after the sync block ended
	AfterSync []byte
	// Complete indicates if a sync block was completed
	Complete bool
	// InProgress indicates if we're still inside a sync block
	InProgress bool
}

// Process handles incoming data, detecting sync block boundaries.
func (d *SyncDetector) Process(data []byte) SyncResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	result := SyncResult{}
	pos := 0

	for pos < len(data) {
		if d.inSyncBlock {
			// Look for sync end marker
			if idx := bytes.Index(data[pos:], SyncEnd); idx != -1 {
				// Found end marker
				d.buffer = append(d.buffer, data[pos:pos+idx]...)
				result.SyncContent = make([]byte, len(d.buffer))
				copy(result.SyncContent, d.buffer)
				result.Complete = true
				d.inSyncBlock = false
				d.buffer = d.buffer[:0]
				pos += idx + len(SyncEnd)

				// Check if there's more data after
				if pos < len(data) {
					result.AfterSync = make([]byte, len(data)-pos)
					copy(result.AfterSync, data[pos:])
				}
				return result
			}
			// No end marker found, buffer everything
			d.buffer = append(d.buffer, data[pos:]...)
			result.InProgress = true
			return result
		}

		// Not in sync block, look for sync start
		if idx := bytes.Index(data[pos:], SyncStart); idx != -1 {
			// Found start marker
			if idx > 0 {
				result.BeforeSync = make([]byte, idx)
				copy(result.BeforeSync, data[pos:pos+idx])
			}
			d.inSyncBlock = true
			d.buffer = d.buffer[:0]
			pos += idx + len(SyncStart)
		} else {
			// No sync markers, return as-is
			result.BeforeSync = make([]byte, len(data)-pos)
			copy(result.BeforeSync, data[pos:])
			return result
		}
	}

	if d.inSyncBlock {
		result.InProgress = true
	}
	return result
}

// InSyncBlock returns whether we're currently inside a sync block.
func (d *SyncDetector) InSyncBlock() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inSyncBlock
}

// Reset clears the sync detector state.
func (d *SyncDetector) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.buffer = d.buffer[:0]
	d.inSyncBlock = false
}

// BufferedContent returns the currently buffered sync content.
func (d *SyncDetector) BufferedContent() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.buffer) == 0 {
		return nil
	}
	result := make([]byte, len(d.buffer))
	copy(result, d.buffer)
	return result
}

// AltScreenDetector tracks alternate screen mode transitions.
type AltScreenDetector struct {
	mu          sync.Mutex
	inAltScreen bool
}

// NewAltScreenDetector creates a new alternate screen detector.
func NewAltScreenDetector() *AltScreenDetector {
	return &AltScreenDetector{}
}

// Process checks data for alternate screen enter/exit sequences.
// Returns true if the alternate screen state changed.
func (d *AltScreenDetector) Process(data []byte) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	changed := false

	// Check for enter (both modern and legacy sequences)
	if bytes.Contains(data, AltScreenEnter) || bytes.Contains(data, AltScreenEnterLegacy) {
		if !d.inAltScreen {
			d.inAltScreen = true
			changed = true
		}
	}

	// Check for exit (both modern and legacy sequences)
	if bytes.Contains(data, AltScreenExit) || bytes.Contains(data, AltScreenExitLegacy) {
		if d.inAltScreen {
			d.inAltScreen = false
			changed = true
		}
	}

	return changed
}

// InAltScreen returns whether we're in alternate screen mode.
func (d *AltScreenDetector) InAltScreen() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inAltScreen
}

// Reset clears the alternate screen state.
func (d *AltScreenDetector) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inAltScreen = false
}

// IsFullRedraw checks if sync content contains a full screen redraw
// (clear screen + cursor home), which indicates history should be cleared.
func IsFullRedraw(data []byte) bool {
	return bytes.Contains(data, ClearScreen) && bytes.Contains(data, CursorHome)
}
