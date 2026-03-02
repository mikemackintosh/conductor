package env

import (
	"io"
	"regexp"
	"strings"
	"sync"
)

// Masker replaces sensitive values in text with a mask string
type Masker struct {
	mu       sync.RWMutex
	secrets  map[string]bool
	patterns []*regexp.Regexp
	mask     string
	minLen   int
}

// NewMasker creates a new secret masker
func NewMasker() *Masker {
	return &Masker{
		secrets:  make(map[string]bool),
		patterns: defaultPatterns(),
		mask:     "[MASKED]",
		minLen:   8, // Don't mask very short strings
	}
}

// defaultPatterns returns common patterns for detecting secrets
func defaultPatterns() []*regexp.Regexp {
	patterns := []string{
		// API keys with common prefixes
		`(?i)(sk-[a-zA-Z0-9]{20,})`,                     // OpenAI/Anthropic style
		`(?i)(api[_-]?key[=:]\s*["']?)([a-zA-Z0-9_-]+)`, // Generic API key
		`(?i)(bearer\s+)([a-zA-Z0-9_.-]+)`,              // Bearer tokens
		`(?i)(token[=:]\s*["']?)([a-zA-Z0-9_.-]+)`,      // Generic tokens

		// AWS
		`(AKIA[0-9A-Z]{16})`,           // AWS Access Key ID
		`(?i)(aws[_-]?secret[_-]?access[_-]?key[=:]\s*["']?)([a-zA-Z0-9/+=]+)`,

		// GitHub
		`(ghp_[a-zA-Z0-9]{36})`,  // GitHub personal access token
		`(gho_[a-zA-Z0-9]{36})`,  // GitHub OAuth token
		`(ghu_[a-zA-Z0-9]{36})`,  // GitHub user-to-server token
		`(ghs_[a-zA-Z0-9]{36})`,  // GitHub server-to-server token
		`(ghr_[a-zA-Z0-9]{36})`,  // GitHub refresh token

		// Slack
		`(xox[baprs]-[0-9]{10,13}-[0-9]{10,13}[a-zA-Z0-9-]*)`,

		// Private keys
		`(?s)(-----BEGIN [A-Z]+ PRIVATE KEY-----.*?-----END [A-Z]+ PRIVATE KEY-----)`,

		// Common password patterns in configs
		`(?i)(password[=:]\s*["']?)([^\s"']+)`,
		`(?i)(passwd[=:]\s*["']?)([^\s"']+)`,
		`(?i)(secret[=:]\s*["']?)([^\s"']+)`,
	}

	compiled := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		if re, err := regexp.Compile(p); err == nil {
			compiled = append(compiled, re)
		}
	}
	return compiled
}

// SetMask sets the replacement string for masked values
func (m *Masker) SetMask(mask string) *Masker {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mask = mask
	return m
}

// SetMinLength sets the minimum length for a string to be maskable
func (m *Masker) SetMinLength(length int) *Masker {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.minLen = length
	return m
}

// AddSecret adds a secret value to mask
func (m *Masker) AddSecret(secret string) *Masker {
	if len(secret) < m.minLen {
		return m
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[secret] = true
	return m
}

// AddSecrets adds multiple secret values to mask
func (m *Masker) AddSecrets(secrets ...string) *Masker {
	for _, s := range secrets {
		m.AddSecret(s)
	}
	return m
}

// AddPattern adds a custom regex pattern for detecting secrets
func (m *Masker) AddPattern(pattern string) error {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.patterns = append(m.patterns, re)
	return nil
}

// Mask replaces all known secrets in the input string
func (m *Masker) Mask(input string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := input

	// First, mask known secrets (exact matches)
	for secret := range m.secrets {
		result = strings.ReplaceAll(result, secret, m.mask)
	}

	// Then, mask pattern matches
	for _, pattern := range m.patterns {
		result = pattern.ReplaceAllStringFunc(result, func(match string) string {
			// For patterns with groups, we want to preserve context
			// and only mask the sensitive part
			return m.mask
		})
	}

	return result
}

// MaskBytes masks secrets in a byte slice
func (m *Masker) MaskBytes(input []byte) []byte {
	return []byte(m.Mask(string(input)))
}

// MaskingWriter wraps an io.Writer and masks output
type MaskingWriter struct {
	writer io.Writer
	masker *Masker
}

// NewMaskingWriter creates a writer that masks secrets
func NewMaskingWriter(w io.Writer, masker *Masker) *MaskingWriter {
	return &MaskingWriter{
		writer: w,
		masker: masker,
	}
}

// Write implements io.Writer, masking secrets before writing
func (w *MaskingWriter) Write(p []byte) (n int, err error) {
	masked := w.masker.MaskBytes(p)
	written, err := w.writer.Write(masked)
	// Return original length to not confuse callers
	if err == nil {
		return len(p), nil
	}
	return written, err
}

// MaskingReader wraps an io.Reader and masks input
type MaskingReader struct {
	reader io.Reader
	masker *Masker
	buffer []byte
}

// NewMaskingReader creates a reader that masks secrets
func NewMaskingReader(r io.Reader, masker *Masker) *MaskingReader {
	return &MaskingReader{
		reader: r,
		masker: masker,
	}
}

// Read implements io.Reader, masking secrets after reading
func (r *MaskingReader) Read(p []byte) (n int, err error) {
	n, err = r.reader.Read(p)
	if n > 0 {
		masked := r.masker.MaskBytes(p[:n])
		copy(p, masked)
		// Note: masking might change length, but we keep original
		// to maintain io.Reader contract
	}
	return n, err
}

// ExtractFromEnv extracts potential secrets from environment variables
// based on common secret-related variable names
func (m *Masker) ExtractFromEnv(env []string) *Masker {
	secretPatterns := []string{
		"KEY", "SECRET", "TOKEN", "PASSWORD", "PASSWD", "CREDENTIAL",
		"AUTH", "API_KEY", "APIKEY", "PRIVATE", "CERT",
	}

	for _, e := range env {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) != 2 {
			continue
		}

		name := strings.ToUpper(parts[0])
		value := parts[1]

		// Skip empty values
		if value == "" || len(value) < m.minLen {
			continue
		}

		// Check if variable name suggests it's a secret
		for _, pattern := range secretPatterns {
			if strings.Contains(name, pattern) {
				m.AddSecret(value)
				break
			}
		}
	}

	return m
}
