package pty

import "sync"

// LineBuffer stores terminal output lines for history/lookback functionality.
// It maintains a fixed maximum number of lines, evicting oldest lines when full.
type LineBuffer struct {
	mu          sync.RWMutex
	lines       [][]byte
	currentLine []byte
	maxLines    int
	totalBytes  int
}

// NewLineBuffer creates a new line buffer with the specified maximum lines.
func NewLineBuffer(maxLines int) *LineBuffer {
	if maxLines <= 0 {
		maxLines = 100000 // Default: 100k lines
	}
	return &LineBuffer{
		lines:    make([][]byte, 0, min(maxLines, 1000)),
		maxLines: maxLines,
	}
}

// Push adds data to the buffer, handling line breaks appropriately.
func (b *LineBuffer) Push(data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, c := range data {
		if c == '\n' {
			// Complete the current line
			line := make([]byte, len(b.currentLine))
			copy(line, b.currentLine)
			b.lines = append(b.lines, line)
			b.totalBytes += len(line) + 1 // +1 for newline

			// Evict oldest if over limit
			if len(b.lines) > b.maxLines {
				b.totalBytes -= len(b.lines[0]) + 1
				b.lines = b.lines[1:]
			}

			b.currentLine = b.currentLine[:0]
		} else {
			b.currentLine = append(b.currentLine, c)
		}
	}
}

// Clear removes all stored content.
func (b *LineBuffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.lines = b.lines[:0]
	b.currentLine = b.currentLine[:0]
	b.totalBytes = 0
}

// Bytes returns all stored content as a byte slice.
func (b *LineBuffer) Bytes() []byte {
	b.mu.RLock()
	defer b.mu.RUnlock()

	// Pre-allocate based on known size
	result := make([]byte, 0, b.totalBytes+len(b.currentLine))

	for _, line := range b.lines {
		result = append(result, line...)
		result = append(result, '\n')
	}

	if len(b.currentLine) > 0 {
		result = append(result, b.currentLine...)
	}

	return result
}

// LastNLines returns the last n lines as a byte slice.
func (b *LineBuffer) LastNLines(n int) []byte {
	b.mu.RLock()
	defer b.mu.RUnlock()

	totalLines := len(b.lines)
	if len(b.currentLine) > 0 {
		totalLines++
	}

	if n <= 0 || totalLines == 0 {
		return nil
	}

	linesToSkip := 0
	if totalLines > n {
		linesToSkip = totalLines - n
	}

	// Calculate completed lines to skip
	completedLinesToSkip := linesToSkip
	if completedLinesToSkip > len(b.lines) {
		completedLinesToSkip = len(b.lines)
	}

	// Estimate size
	estimatedSize := 0
	for i := completedLinesToSkip; i < len(b.lines); i++ {
		estimatedSize += len(b.lines[i]) + 1
	}
	if len(b.currentLine) > 0 && linesToSkip < totalLines {
		estimatedSize += len(b.currentLine)
	}

	result := make([]byte, 0, estimatedSize)

	for i := completedLinesToSkip; i < len(b.lines); i++ {
		result = append(result, b.lines[i]...)
		result = append(result, '\n')
	}

	if len(b.currentLine) > 0 && linesToSkip < totalLines {
		result = append(result, b.currentLine...)
	}

	return result
}

// LineCount returns the total number of lines (including partial current line).
func (b *LineBuffer) LineCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	count := len(b.lines)
	if len(b.currentLine) > 0 {
		count++
	}
	return count
}

// TotalBytes returns the total bytes stored (including newlines).
func (b *LineBuffer) TotalBytes() int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.totalBytes + len(b.currentLine)
}
