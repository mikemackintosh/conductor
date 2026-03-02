package secrets

import (
	"context"
	"os"
	"strings"
)

// EnvProvider reads secrets from environment variables
type EnvProvider struct {
	// Prefix to look for (e.g., "CONDUCTOR_SECRET_")
	prefix string
}

// NewEnvProvider creates a new environment variable provider
func NewEnvProvider(prefix string) *EnvProvider {
	return &EnvProvider{
		prefix: prefix,
	}
}

// Name returns the provider name
func (p *EnvProvider) Name() string {
	return "env"
}

// Get retrieves a secret from environment variables
func (p *EnvProvider) Get(ctx context.Context, key string) (string, error) {
	// First try with prefix
	if p.prefix != "" {
		if value := os.Getenv(p.prefix + key); value != "" {
			return value, nil
		}
	}

	// Then try the key directly
	if value := os.Getenv(key); value != "" {
		return value, nil
	}

	// Try uppercase version
	if value := os.Getenv(strings.ToUpper(key)); value != "" {
		return value, nil
	}

	return "", nil
}

// GetMultiple retrieves multiple secrets
func (p *EnvProvider) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, key := range keys {
		if value, err := p.Get(ctx, key); err == nil && value != "" {
			result[key] = value
		}
	}
	return result, nil
}

// List lists all environment variables with the prefix
func (p *EnvProvider) List(ctx context.Context) ([]string, error) {
	keys := make([]string, 0)

	for _, env := range os.Environ() {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) != 2 {
			continue
		}

		name := parts[0]
		if p.prefix == "" || strings.HasPrefix(name, p.prefix) {
			if p.prefix != "" {
				name = strings.TrimPrefix(name, p.prefix)
			}
			keys = append(keys, name)
		}
	}

	return keys, nil
}

// Available returns true (env is always available)
func (p *EnvProvider) Available() bool {
	return true
}
