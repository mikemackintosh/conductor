package ansi

import (
	"regexp"
	"strings"
)

var (
	// Match ANSI escape sequences
	// CSI sequences: ESC [ ... final_byte
	// OSC sequences: ESC ] ... ST
	// Other sequences: ESC followed by various characters
	ansiRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[PX^_][^\x1b]*\x1b\\|\x1b[@-Z\\-_]|\x1b\([0-9A-Za-z]`)

	// Match common control characters (but keep newlines, tabs)
	controlRegex = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1a\x1c-\x1f]`)

	// Match lines that are just decorative (underscores, dashes, equals, boxes)
	decorativeLineRegex = regexp.MustCompile(`^[\s_\-=─━┄┅┈┉╌╍═│┃┆┇┊┋║├┤┬┴┼╔╗╚╝╠╣╦╩╬░▒▓█▀▄▌▐]+$`)

	// Match bare bracket sequences (terminal protocol responses without escape byte)
	// Kitty keyboard protocol: [<u, [>Xu, [?Xu (where X is digits)
	// Bracketed paste mode remnants: [200~, [201~
	// Terminal query responses: [?1u, [?2u, etc.
	bareBracketRegex = regexp.MustCompile(`\[[\<\>\?]?[0-9]*[a-zA-Z~]`)
)

// Strip removes ANSI escape sequences from a string
func Strip(s string) string {
	// Remove ANSI sequences
	result := ansiRegex.ReplaceAllString(s, "")

	// Remove bare bracket sequences (Kitty keyboard protocol, etc.)
	result = bareBracketRegex.ReplaceAllString(result, "")

	// Remove other control characters
	result = controlRegex.ReplaceAllString(result, "")

	return result
}

// StripPreserveNewlines removes ANSI but keeps the text readable
func StripPreserveNewlines(s string) string {
	result := Strip(s)

	// Clean up excessive whitespace while preserving structure
	lines := strings.Split(result, "\n")
	var cleaned []string
	for _, line := range lines {
		// Trim trailing whitespace but preserve leading (indentation)
		line = strings.TrimRight(line, " \t\r")
		cleaned = append(cleaned, line)
	}

	return strings.Join(cleaned, "\n")
}

// CleanForDisplay removes ANSI, decorative lines, and cleans up for dashboard display
func CleanForDisplay(s string) string {
	result := Strip(s)

	lines := strings.Split(result, "\n")
	var cleaned []string
	var lastNonEmpty string

	for _, line := range lines {
		line = strings.TrimRight(line, " \t\r")

		// Skip empty lines at the start
		if len(cleaned) == 0 && line == "" {
			continue
		}

		// Skip decorative lines (just underscores, dashes, box chars, etc.)
		if decorativeLineRegex.MatchString(line) {
			continue
		}

		// Skip lines that are just repeated characters (progress bars, separators)
		if isRepeatedCharLine(line) {
			continue
		}

		// Skip TUI status/chrome lines
		if isTUIChromeLine(line) {
			continue
		}

		// Skip duplicate consecutive non-empty lines
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && trimmed == lastNonEmpty {
			continue
		}
		if trimmed != "" {
			lastNonEmpty = trimmed
		}

		cleaned = append(cleaned, line)
	}

	// Remove trailing empty lines
	for len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
		cleaned = cleaned[:len(cleaned)-1]
	}

	// Collapse multiple consecutive empty lines into one
	var collapsed []string
	prevEmpty := false
	for _, line := range cleaned {
		isEmpty := line == ""
		if isEmpty && prevEmpty {
			continue
		}
		collapsed = append(collapsed, line)
		prevEmpty = isEmpty
	}

	return strings.Join(collapsed, "\n")
}

// isTUIChromeLine detects TUI status bars, indicators, and other chrome
// but preserves meaningful content like tool calls
func isTUIChromeLine(line string) bool {
	trimmed := strings.TrimSpace(line)

	// Skip very short lines (likely fragments)
	if len(trimmed) < 3 {
		return true
	}

	// KEEP tool call lines - these are important!
	// Format: "● ToolName(args)" or "○ ToolName(args)"
	if (strings.HasPrefix(trimmed, "●") || strings.HasPrefix(trimmed, "○")) &&
		strings.Contains(trimmed, "(") {
		return false // Keep this line!
	}

	// KEEP lines that look like tool output with tree structure
	// Format: "└ something" or "├ something"
	if strings.HasPrefix(trimmed, "└") || strings.HasPrefix(trimmed, "├") ||
		strings.HasPrefix(trimmed, "│") {
		return false // Keep this line!
	}

	// Status indicators without parens are usually just status, not tool calls
	if strings.HasPrefix(trimmed, "○ /") || strings.HasPrefix(trimmed, "● /") {
		return true // Skip "/mcp", "/ide" status
	}

	// "failed · /mcp" type status lines
	if strings.Contains(trimmed, " · /") {
		return true
	}

	// MCP server status lines (but not tool output about MCP)
	if trimmed == "1 MCP server" || strings.HasSuffix(trimmed, "MCP server") {
		return true
	}

	// IDE indicator lines
	if strings.HasPrefix(trimmed, "/ide") || strings.Contains(trimmed, " /ide for") {
		return true
	}

	// Partial prompt input (just "> " followed by very short text that looks like typing)
	if strings.HasPrefix(trimmed, "> ") || strings.HasPrefix(trimmed, "› ") {
		content := strings.TrimPrefix(strings.TrimPrefix(trimmed, "> "), "› ")
		// If it's very short and no spaces, it's likely someone typing
		if len(content) < 15 && !strings.Contains(content, " ") {
			return true
		}
	}

	return false
}

// isRepeatedCharLine checks if a line is just the same character repeated
func isRepeatedCharLine(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 3 {
		return false
	}

	// Check if it's the same character repeated
	first := rune(s[0])
	for _, r := range s {
		if r != first && r != ' ' {
			return false
		}
	}
	return true
}

// IsControlSequence checks if a string is primarily control sequences
func IsControlSequence(s string) bool {
	stripped := Strip(s)
	// If stripping removes most of the content, it was mostly control sequences
	return len(strings.TrimSpace(stripped)) < len(s)/4
}
