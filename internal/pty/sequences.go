package pty

// VT escape sequences for terminal control
var (
	// Synchronized output markers (DEC private mode 2026)
	// These wrap atomic screen updates to prevent flicker
	SyncStart = []byte("\x1b[?2026h")
	SyncEnd   = []byte("\x1b[?2026l")

	// Screen control
	ClearScreen      = []byte("\x1b[2J")
	ClearScrollback  = []byte("\x1b[3J")
	CursorHome       = []byte("\x1b[H")
	CursorSave       = []byte("\x1b[s")
	CursorRestore    = []byte("\x1b[u")
	CursorShow       = []byte("\x1b[?25h")
	CursorHide       = []byte("\x1b[?25l")

	// Alternate screen buffer (used by TUI apps like vim, less)
	AltScreenEnter       = []byte("\x1b[?1049h")
	AltScreenExit        = []byte("\x1b[?1049l")
	AltScreenEnterLegacy = []byte("\x1b[?47h")
	AltScreenExitLegacy  = []byte("\x1b[?47l")

	// Text attributes
	ResetAttributes = []byte("\x1b[0m")
	ReverseVideo    = []byte("\x1b[7m")

	// Kitty keyboard protocol
	KittyQuery = []byte("\x1b[?u")
	KittyPush  = []byte("\x1b[>")  // Followed by flags and 'u'
	KittyPop   = []byte("\x1b[<u") // Pop keyboard mode

	// Device attributes query (used for terminal capability detection)
	DeviceAttributesQuery = []byte("\x1b[c")
)

// Buffer sizes
const (
	SyncBufferCapacity   = 1024 * 1024 // 1MB for sync block content
	OutputBufferCapacity = 32768       // 32KB for output batching
	InputBufferCapacity  = 64          // Small buffer for input sequence detection
)
