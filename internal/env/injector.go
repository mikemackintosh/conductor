package env

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Injector handles environment variable injection for subprocesses
type Injector struct {
	// Base environment (typically os.Environ())
	base []string

	// Additional variables to inject
	extra map[string]string

	// Variables to explicitly exclude
	exclude map[string]bool

	// Whether to expand variables (e.g., $HOME, ${VAR})
	expandVars bool
}

// NewInjector creates a new environment injector
func NewInjector() *Injector {
	return &Injector{
		base:       os.Environ(),
		extra:      make(map[string]string),
		exclude:    make(map[string]bool),
		expandVars: true,
	}
}

// WithBase sets the base environment (replaces os.Environ())
func (i *Injector) WithBase(env []string) *Injector {
	i.base = env
	return i
}

// Set adds or overrides an environment variable
func (i *Injector) Set(key, value string) *Injector {
	i.extra[key] = value
	return i
}

// SetMap adds multiple environment variables
func (i *Injector) SetMap(vars map[string]string) *Injector {
	for k, v := range vars {
		i.extra[k] = v
	}
	return i
}

// Exclude prevents a variable from being passed to subprocess
func (i *Injector) Exclude(keys ...string) *Injector {
	for _, k := range keys {
		i.exclude[k] = true
	}
	return i
}

// DisableExpansion disables variable expansion
func (i *Injector) DisableExpansion() *Injector {
	i.expandVars = false
	return i
}

// Build constructs the final environment slice
func (i *Injector) Build() []string {
	// Parse base environment into map
	envMap := make(map[string]string)
	for _, e := range i.base {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			envMap[parts[0]] = parts[1]
		}
	}

	// Apply extra variables
	for k, v := range i.extra {
		if i.expandVars {
			v = i.expand(v, envMap)
		}
		envMap[k] = v
	}

	// Remove excluded variables
	for k := range i.exclude {
		delete(envMap, k)
	}

	// Convert back to slice
	result := make([]string, 0, len(envMap))
	for k, v := range envMap {
		result = append(result, fmt.Sprintf("%s=%s", k, v))
	}

	return result
}

// expand performs variable expansion on a string
// Supports: $VAR, ${VAR}, ${VAR:-default}, ${VAR:+alternate}
func (i *Injector) expand(value string, env map[string]string) string {
	// Pattern for ${VAR}, ${VAR:-default}, ${VAR:+alternate}
	bracketPattern := regexp.MustCompile(`\$\{([^}]+)\}`)
	// Pattern for $VAR
	simplePattern := regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)

	// First handle bracketed expressions
	value = bracketPattern.ReplaceAllStringFunc(value, func(match string) string {
		// Remove ${ and }
		inner := match[2 : len(match)-1]

		// Check for :- (default value)
		if idx := strings.Index(inner, ":-"); idx != -1 {
			varName := inner[:idx]
			defaultVal := inner[idx+2:]
			if val, ok := env[varName]; ok && val != "" {
				return val
			}
			return defaultVal
		}

		// Check for :+ (alternate value)
		if idx := strings.Index(inner, ":+"); idx != -1 {
			varName := inner[:idx]
			altVal := inner[idx+2:]
			if val, ok := env[varName]; ok && val != "" {
				return altVal
			}
			return ""
		}

		// Simple variable
		if val, ok := env[inner]; ok {
			return val
		}
		return ""
	})

	// Then handle simple $VAR patterns
	value = simplePattern.ReplaceAllStringFunc(value, func(match string) string {
		varName := match[1:]
		if val, ok := env[varName]; ok {
			return val
		}
		return ""
	})

	return value
}

// Get retrieves a variable value from the built environment
func (i *Injector) Get(key string) string {
	// Check extra first
	if v, ok := i.extra[key]; ok {
		return v
	}

	// Check base
	for _, e := range i.base {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 && parts[0] == key {
			return parts[1]
		}
	}

	return ""
}

// FromFile loads environment variables from a file (KEY=VALUE format)
func (i *Injector) FromFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read env file: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// Remove surrounding quotes
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}

		i.extra[key] = value
	}

	return nil
}

// Clone creates a copy of the injector
func (i *Injector) Clone() *Injector {
	clone := &Injector{
		base:       make([]string, len(i.base)),
		extra:      make(map[string]string),
		exclude:    make(map[string]bool),
		expandVars: i.expandVars,
	}

	copy(clone.base, i.base)
	for k, v := range i.extra {
		clone.extra[k] = v
	}
	for k, v := range i.exclude {
		clone.exclude[k] = v
	}

	return clone
}
