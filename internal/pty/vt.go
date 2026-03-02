package pty

import (
	"bytes"
	"fmt"
	"sync"

	"github.com/hinshun/vt10x"
)

// VTScreen wraps a VT100 terminal emulator for tracking screen state.
// It provides differential rendering by comparing current and previous states.
type VTScreen struct {
	mu   sync.Mutex
	term vt10x.Terminal
	rows int
	cols int
}

// NewVTScreen creates a new VT screen with the specified dimensions.
func NewVTScreen(rows, cols int) *VTScreen {
	if rows <= 0 {
		rows = 24
	}
	if cols <= 0 {
		cols = 80
	}

	return &VTScreen{
		term: vt10x.New(vt10x.WithSize(cols, rows)),
		rows: rows,
		cols: cols,
	}
}

// Process feeds data through the VT emulator to update screen state.
func (v *VTScreen) Process(data []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Write(data)
}

// Resize updates the terminal dimensions.
func (v *VTScreen) Resize(rows, cols int) {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.rows = rows
	v.cols = cols
	v.term.Resize(cols, rows)
}

// Size returns the current terminal dimensions.
func (v *VTScreen) Size() (rows, cols int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.rows, v.cols
}

// Contents returns the current screen contents as formatted escape sequences.
// This includes positioning, colors, and attributes for full screen restoration.
func (v *VTScreen) Contents() []byte {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Lock()
	defer v.term.Unlock()

	var buf bytes.Buffer

	// Start with cursor home
	buf.Write(CursorHome)

	cols, rows := v.term.Size()

	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			glyph := v.term.Cell(x, y)
			if glyph.Char == 0 {
				buf.WriteByte(' ')
			} else {
				buf.WriteRune(glyph.Char)
			}
		}
		if y < rows-1 {
			buf.WriteString("\r\n")
		}
	}

	// Restore cursor position
	cursor := v.term.Cursor()
	buf.WriteString(fmt.Sprintf("\x1b[%d;%dH", cursor.Y+1, cursor.X+1))

	return buf.Bytes()
}

// ContentsFormatted returns screen contents with ANSI formatting preserved.
// This is more expensive but preserves colors and attributes.
func (v *VTScreen) ContentsFormatted() []byte {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Lock()
	defer v.term.Unlock()

	var buf bytes.Buffer

	cols, rows := v.term.Size()
	var lastFG, lastBG vt10x.Color
	var lastMode int16 = -1

	buf.Write(CursorHome)
	buf.Write(ResetAttributes)

	for y := 0; y < rows; y++ {
		if y > 0 {
			buf.WriteString("\r\n")
		}
		for x := 0; x < cols; x++ {
			glyph := v.term.Cell(x, y)

			// Check if we need to update attributes
			if glyph.FG != lastFG || glyph.BG != lastBG || glyph.Mode != lastMode {
				// Write SGR sequence for new attributes
				buf.Write(ResetAttributes)
				if glyph.FG != 0 {
					buf.WriteString(fmt.Sprintf("\x1b[38;5;%dm", glyph.FG))
				}
				if glyph.BG != 0 {
					buf.WriteString(fmt.Sprintf("\x1b[48;5;%dm", glyph.BG))
				}
				lastFG = glyph.FG
				lastBG = glyph.BG
				lastMode = glyph.Mode
			}

			if glyph.Char == 0 {
				buf.WriteByte(' ')
			} else {
				buf.WriteRune(glyph.Char)
			}
		}
	}

	buf.Write(ResetAttributes)

	// Restore cursor position
	cursor := v.term.Cursor()
	buf.WriteString(fmt.Sprintf("\x1b[%d;%dH", cursor.Y+1, cursor.X+1))

	// Restore cursor visibility
	if v.term.CursorVisible() {
		buf.Write(CursorShow)
	} else {
		buf.Write(CursorHide)
	}

	return buf.Bytes()
}

// Diff compares the current screen with a previous snapshot and returns
// only the escape sequences needed to update changed portions.
func (v *VTScreen) Diff(prev *VTScreenSnapshot) []byte {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Lock()
	defer v.term.Unlock()

	if prev == nil {
		// No previous state, return full contents
		v.term.Unlock()
		v.mu.Unlock()
		result := v.ContentsFormatted()
		v.mu.Lock()
		v.term.Lock()
		return result
	}

	cols, rows := v.term.Size()

	// If dimensions changed, return full contents
	if prev.Rows != rows || prev.Cols != cols {
		v.term.Unlock()
		v.mu.Unlock()
		result := v.ContentsFormatted()
		v.mu.Lock()
		v.term.Lock()
		return result
	}

	var buf bytes.Buffer
	var lastX, lastY int = -1, -1

	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			glyph := v.term.Cell(x, y)
			prevGlyph := prev.Cells[y*cols+x]

			// Check if cell changed
			if glyph.Char != prevGlyph.Char ||
				glyph.FG != prevGlyph.FG ||
				glyph.BG != prevGlyph.BG ||
				glyph.Mode != prevGlyph.Mode {

				// Position cursor if needed
				if lastX != x || lastY != y {
					buf.WriteString(fmt.Sprintf("\x1b[%d;%dH", y+1, x+1))
				}

				// Write attributes
				buf.Write(ResetAttributes)
				if glyph.FG != 0 {
					buf.WriteString(fmt.Sprintf("\x1b[38;5;%dm", glyph.FG))
				}
				if glyph.BG != 0 {
					buf.WriteString(fmt.Sprintf("\x1b[48;5;%dm", glyph.BG))
				}

				// Write character
				if glyph.Char == 0 {
					buf.WriteByte(' ')
				} else {
					buf.WriteRune(glyph.Char)
				}

				lastX = x + 1
				lastY = y
			}
		}
	}

	// Restore cursor position
	cursor := v.term.Cursor()
	buf.WriteString(fmt.Sprintf("\x1b[%d;%dH", cursor.Y+1, cursor.X+1))

	if v.term.CursorVisible() {
		buf.Write(CursorShow)
	} else {
		buf.Write(CursorHide)
	}

	return buf.Bytes()
}

// Snapshot captures the current screen state for later comparison.
func (v *VTScreen) Snapshot() *VTScreenSnapshot {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Lock()
	defer v.term.Unlock()

	cols, rows := v.term.Size()
	cells := make([]vt10x.Glyph, rows*cols)

	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			cells[y*cols+x] = v.term.Cell(x, y)
		}
	}

	cursor := v.term.Cursor()

	return &VTScreenSnapshot{
		Cells:   cells,
		Rows:    rows,
		Cols:    cols,
		CursorX: cursor.X,
		CursorY: cursor.Y,
	}
}

// VTScreenSnapshot holds a point-in-time capture of the screen state.
type VTScreenSnapshot struct {
	Cells   []vt10x.Glyph
	Rows    int
	Cols    int
	CursorX int
	CursorY int
}

// CursorPosition returns the formatted escape sequence to position the cursor.
func (v *VTScreen) CursorPosition() []byte {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.term.Lock()
	defer v.term.Unlock()

	cursor := v.term.Cursor()
	return []byte(fmt.Sprintf("\x1b[%d;%dH", cursor.Y+1, cursor.X+1))
}
