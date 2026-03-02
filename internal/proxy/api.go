package proxy

import (
	"encoding/json"
	"strings"
)

// extractTokenCounts attempts to extract token usage from API responses
func extractTokenCounts(body []byte, host string) (tokensIn, tokensOut int) {
	if len(body) == 0 {
		return 0, 0
	}

	// Try to parse as JSON
	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return 0, 0
	}

	// Handle different API formats
	switch {
	case strings.Contains(host, "anthropic"):
		return extractAnthropicTokens(data)
	case strings.Contains(host, "openai"):
		return extractOpenAITokens(data)
	case strings.Contains(host, "googleapis"):
		return extractGoogleTokens(data)
	default:
		return extractGenericTokens(data)
	}
}

// extractAnthropicTokens extracts tokens from Anthropic API response
func extractAnthropicTokens(data map[string]interface{}) (int, int) {
	usage, ok := data["usage"].(map[string]interface{})
	if !ok {
		return 0, 0
	}

	inputTokens := getInt(usage, "input_tokens")
	outputTokens := getInt(usage, "output_tokens")

	return inputTokens, outputTokens
}

// extractOpenAITokens extracts tokens from OpenAI API response
func extractOpenAITokens(data map[string]interface{}) (int, int) {
	usage, ok := data["usage"].(map[string]interface{})
	if !ok {
		return 0, 0
	}

	promptTokens := getInt(usage, "prompt_tokens")
	completionTokens := getInt(usage, "completion_tokens")

	return promptTokens, completionTokens
}

// extractGoogleTokens extracts tokens from Google AI API response
func extractGoogleTokens(data map[string]interface{}) (int, int) {
	usageMetadata, ok := data["usageMetadata"].(map[string]interface{})
	if !ok {
		return 0, 0
	}

	promptTokens := getInt(usageMetadata, "promptTokenCount")
	candidatesTokens := getInt(usageMetadata, "candidatesTokenCount")

	return promptTokens, candidatesTokens
}

// extractGenericTokens tries common field names
func extractGenericTokens(data map[string]interface{}) (int, int) {
	// Try common patterns
	patterns := []struct {
		usageKey   string
		inputKey   string
		outputKey  string
	}{
		{"usage", "input_tokens", "output_tokens"},
		{"usage", "prompt_tokens", "completion_tokens"},
		{"token_usage", "input", "output"},
		{"tokens", "input", "output"},
	}

	for _, p := range patterns {
		if usage, ok := data[p.usageKey].(map[string]interface{}); ok {
			input := getInt(usage, p.inputKey)
			output := getInt(usage, p.outputKey)
			if input > 0 || output > 0 {
				return input, output
			}
		}
	}

	return 0, 0
}

// getInt safely extracts an integer from a map
func getInt(data map[string]interface{}, key string) int {
	v, ok := data[key]
	if !ok {
		return 0
	}

	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}

// APIInfo contains parsed information about an API request
type APIInfo struct {
	Provider    string
	Model       string
	IsStreaming bool
	Endpoint    string
}

// ParseAPIRequest extracts information from an API request
func ParseAPIRequest(host, path string, body []byte) *APIInfo {
	info := &APIInfo{}

	switch {
	case strings.Contains(host, "anthropic"):
		info.Provider = "anthropic"
		info.Endpoint = path
		parseAnthropicRequest(body, info)

	case strings.Contains(host, "openai"):
		info.Provider = "openai"
		info.Endpoint = path
		parseOpenAIRequest(body, info)

	case strings.Contains(host, "googleapis"):
		info.Provider = "google"
		info.Endpoint = path
		parseGoogleRequest(path, body, info)

	default:
		info.Provider = "unknown"
		info.Endpoint = path
	}

	return info
}

func parseAnthropicRequest(body []byte, info *APIInfo) {
	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return
	}

	if model, ok := data["model"].(string); ok {
		info.Model = model
	}
	if stream, ok := data["stream"].(bool); ok {
		info.IsStreaming = stream
	}
}

func parseOpenAIRequest(body []byte, info *APIInfo) {
	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return
	}

	if model, ok := data["model"].(string); ok {
		info.Model = model
	}
	if stream, ok := data["stream"].(bool); ok {
		info.IsStreaming = stream
	}
}

func parseGoogleRequest(path string, body []byte, info *APIInfo) {
	// Extract model from path: /v1/models/{model}:generateContent
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "models" && i+1 < len(parts) {
			model := parts[i+1]
			// Remove :method suffix
			if idx := strings.Index(model, ":"); idx != -1 {
				model = model[:idx]
			}
			info.Model = model
			break
		}
	}

	// Check for streaming in path
	info.IsStreaming = strings.Contains(path, "streamGenerateContent")
}

// AuthType represents the authentication method used
type AuthType string

const (
	AuthTypeAPIKey  AuthType = "api_key"
	AuthTypeOAuth   AuthType = "oauth"
	AuthTypeBearer  AuthType = "bearer"
	AuthTypeUnknown AuthType = "unknown"
)

// DetectAuthType determines the authentication method from headers
func DetectAuthType(headers map[string][]string) AuthType {
	// Check for API key headers
	if _, ok := headers["X-Api-Key"]; ok {
		return AuthTypeAPIKey
	}
	if _, ok := headers["Api-Key"]; ok {
		return AuthTypeAPIKey
	}

	// Check Authorization header
	if auth, ok := headers["Authorization"]; ok && len(auth) > 0 {
		authValue := auth[0]
		if strings.HasPrefix(authValue, "Bearer ") {
			// Could be OAuth or API key in bearer format
			token := strings.TrimPrefix(authValue, "Bearer ")

			// OAuth tokens are typically longer and have specific formats
			if len(token) > 100 || strings.Contains(token, ".") {
				return AuthTypeOAuth
			}
			return AuthTypeBearer
		}
	}

	return AuthTypeUnknown
}
