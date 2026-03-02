package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

// OnePasswordProvider reads secrets from 1Password CLI
type OnePasswordProvider struct {
	// Vault to use (optional, uses default if empty)
	vault string

	// Account to use (optional)
	account string

	// Path to op binary
	opPath string

	// Cache for availability check
	mu        sync.RWMutex
	available *bool
}

// OnePasswordConfig holds configuration for 1Password provider
type OnePasswordConfig struct {
	Vault   string
	Account string
	OpPath  string
}

// NewOnePasswordProvider creates a new 1Password provider
func NewOnePasswordProvider(cfg OnePasswordConfig) *OnePasswordProvider {
	opPath := cfg.OpPath
	if opPath == "" {
		opPath = "op"
	}

	return &OnePasswordProvider{
		vault:   cfg.Vault,
		account: cfg.Account,
		opPath:  opPath,
	}
}

// Name returns the provider name
func (p *OnePasswordProvider) Name() string {
	return "1password"
}

// Get retrieves a secret from 1Password
// Key format: "vault/item/field" or "item/field" or just "item" (returns password field)
func (p *OnePasswordProvider) Get(ctx context.Context, key string) (string, error) {
	// Parse the key
	parts := strings.Split(key, "/")

	var vault, item, field string
	switch len(parts) {
	case 1:
		// Just item name, get password field
		item = parts[0]
		field = "password"
	case 2:
		// item/field
		item = parts[0]
		field = parts[1]
	case 3:
		// vault/item/field
		vault = parts[0]
		item = parts[1]
		field = parts[2]
	default:
		return "", fmt.Errorf("invalid key format: %s (expected vault/item/field)", key)
	}

	// Use configured vault if not specified
	if vault == "" {
		vault = p.vault
	}

	// Build command
	args := []string{"item", "get", item, "--field", field, "--format", "json"}
	if vault != "" {
		args = append(args, "--vault", vault)
	}
	if p.account != "" {
		args = append(args, "--account", p.account)
	}

	cmd := exec.CommandContext(ctx, p.opPath, args...)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("1password error: %w", err)
	}

	// Parse JSON response
	var result struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		// Try as plain text
		return strings.TrimSpace(string(output)), nil
	}

	return result.Value, nil
}

// GetMultiple retrieves multiple secrets
func (p *OnePasswordProvider) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, key := range keys {
		value, err := p.Get(ctx, key)
		if err == nil && value != "" {
			result[key] = value
		}
	}
	return result, nil
}

// List lists items in the vault
func (p *OnePasswordProvider) List(ctx context.Context) ([]string, error) {
	args := []string{"item", "list", "--format", "json"}
	if p.vault != "" {
		args = append(args, "--vault", p.vault)
	}
	if p.account != "" {
		args = append(args, "--account", p.account)
	}

	cmd := exec.CommandContext(ctx, p.opPath, args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("1password error: %w", err)
	}

	var items []struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(output, &items); err != nil {
		return nil, err
	}

	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = item.Title
	}

	return keys, nil
}

// Available checks if 1Password CLI is available and authenticated
func (p *OnePasswordProvider) Available() bool {
	p.mu.RLock()
	if p.available != nil {
		result := *p.available
		p.mu.RUnlock()
		return result
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	// Check if op command exists
	_, err := exec.LookPath(p.opPath)
	if err != nil {
		available := false
		p.available = &available
		return false
	}

	// Check if signed in
	cmd := exec.Command(p.opPath, "account", "list", "--format", "json")
	output, err := cmd.Output()
	if err != nil {
		available := false
		p.available = &available
		return false
	}

	// Check if there are any accounts
	var accounts []interface{}
	if err := json.Unmarshal(output, &accounts); err != nil {
		available := false
		p.available = &available
		return false
	}

	available := len(accounts) > 0
	p.available = &available
	return available
}

// Inject uses 1Password's native injection feature
// This runs: op run --env-file=<file> -- <command>
func (p *OnePasswordProvider) Inject(ctx context.Context, envFile string, command []string) *exec.Cmd {
	args := []string{"run"}
	if envFile != "" {
		args = append(args, "--env-file", envFile)
	}
	if p.account != "" {
		args = append(args, "--account", p.account)
	}
	args = append(args, "--")
	args = append(args, command...)

	return exec.CommandContext(ctx, p.opPath, args...)
}
