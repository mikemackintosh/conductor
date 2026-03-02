package secrets

import (
	"context"
	"fmt"
)

// Provider is the interface for secret providers
type Provider interface {
	// Name returns the provider name
	Name() string

	// Get retrieves a secret by key
	Get(ctx context.Context, key string) (string, error)

	// GetMultiple retrieves multiple secrets by keys
	GetMultiple(ctx context.Context, keys []string) (map[string]string, error)

	// List lists available secret keys (if supported)
	List(ctx context.Context) ([]string, error)

	// Available checks if the provider is available/configured
	Available() bool
}

// Secret represents a retrieved secret
type Secret struct {
	Key      string
	Value    string
	Provider string
	Metadata map[string]string
}

// Manager manages multiple secret providers
type Manager struct {
	providers []Provider
	cache     map[string]*Secret
}

// NewManager creates a new secret manager
func NewManager() *Manager {
	return &Manager{
		providers: make([]Provider, 0),
		cache:     make(map[string]*Secret),
	}
}

// AddProvider adds a secret provider
func (m *Manager) AddProvider(p Provider) {
	m.providers = append(m.providers, p)
}

// Get retrieves a secret from the first provider that has it
func (m *Manager) Get(ctx context.Context, key string) (*Secret, error) {
	// Check cache first
	if s, ok := m.cache[key]; ok {
		return s, nil
	}

	// Try each provider
	for _, p := range m.providers {
		if !p.Available() {
			continue
		}

		value, err := p.Get(ctx, key)
		if err == nil && value != "" {
			secret := &Secret{
				Key:      key,
				Value:    value,
				Provider: p.Name(),
			}
			m.cache[key] = secret
			return secret, nil
		}
	}

	return nil, fmt.Errorf("secret not found: %s", key)
}

// GetValue is a convenience method that returns just the value
func (m *Manager) GetValue(ctx context.Context, key string) (string, error) {
	secret, err := m.Get(ctx, key)
	if err != nil {
		return "", err
	}
	return secret.Value, nil
}

// GetMultiple retrieves multiple secrets
func (m *Manager) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string)
	var lastErr error

	for _, key := range keys {
		value, err := m.GetValue(ctx, key)
		if err != nil {
			lastErr = err
			continue
		}
		result[key] = value
	}

	if len(result) == 0 && lastErr != nil {
		return nil, lastErr
	}

	return result, nil
}

// ClearCache clears the secret cache
func (m *Manager) ClearCache() {
	m.cache = make(map[string]*Secret)
}

// AvailableProviders returns names of available providers
func (m *Manager) AvailableProviders() []string {
	names := make([]string, 0)
	for _, p := range m.providers {
		if p.Available() {
			names = append(names, p.Name())
		}
	}
	return names
}
