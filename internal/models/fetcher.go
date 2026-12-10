package models

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sammcj/skint/internal/config"
)

// ModelInfo represents a model available from a provider.
type ModelInfo struct {
	ID          string
	DisplayName string // optional, falls back to ID
	Created     int64  // unix timestamp, 0 if unknown
}

// Label returns the display name if set, otherwise the ID.
func (m ModelInfo) Label() string {
	if m.DisplayName != "" {
		return m.DisplayName
	}
	return m.ID
}

// FetchResult holds the result of a model fetch operation.
type FetchResult struct {
	Models []ModelInfo
	Err    error
}

// Target describes the endpoint to list models from.
type Target struct {
	// Type is the config provider type (config.ProviderType*).
	Type string
	// Name is the registry name. It only picks the strategy for builtin and
	// local providers, so a custom provider can't borrow a built-in's
	// strategy by reusing its name.
	Name    string
	BaseURL string
	APIKey  string
}

// fetchTimeout is the HTTP client timeout for model fetches.
const fetchTimeout = 5 * time.Second

// maxResponseBytes caps a models listing. OpenRouter's catalogue is the
// largest seen and is a few MB, so this leaves plenty of headroom.
const maxResponseBytes = 8 << 20

// errResponseTooLarge is returned instead of a misleading parse error when a
// listing exceeds maxResponseBytes.
var errResponseTooLarge = fmt.Errorf("response too large (over %d MB)", maxResponseBytes>>20)

// FetchModels lists the models available from t. Cancelling ctx aborts the
// request. Providers without a listing endpoint return an empty result.
func FetchModels(ctx context.Context, t Target) FetchResult {
	strategy := selectStrategy(t)
	if strategy == nil {
		return FetchResult{}
	}
	return strategy(ctx, t.BaseURL, t.APIKey)
}

type fetchFunc func(ctx context.Context, baseURL, apiKey string) FetchResult

func selectStrategy(t Target) fetchFunc {
	switch t.Type {
	case config.ProviderTypeOpenRouter:
		return fetchOpenRouter
	case config.ProviderTypeBuiltin:
		if t.Name == "native" || t.Name == "anthropic" {
			// Anthropic models are well known; no listing endpoint needed.
			return nil
		}
	case config.ProviderTypeLocal:
		switch t.Name {
		case "ollama":
			return fetchOllama
		case "llamacpp":
			// llama.cpp may or may not support /v1/models; try it but tolerate failure.
			return fetchOpenAICompatibleSilent
		}
	}
	if t.BaseURL == "" {
		return nil
	}
	return fetchOpenAICompatible
}

// getJSON GETs url and decodes the JSON body into v.
func getJSON(ctx context.Context, url, apiKey string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("models endpoint returned status %d", resp.StatusCode)
	}

	// Read one byte past the cap so an oversized body is reported as such
	// rather than as truncated JSON.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return errResponseTooLarge
	}

	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("parsing response: %w", err)
	}
	return nil
}

// fetchOpenAICompatible fetches models from an OpenAI-compatible /v1/models endpoint.
func fetchOpenAICompatible(ctx context.Context, baseURL, apiKey string) FetchResult {
	trimmed := strings.TrimRight(baseURL, "/")
	url := trimmed + "/v1/models"
	if strings.HasSuffix(trimmed, "/v1") {
		url = trimmed + "/models"
	}

	var response struct {
		Data []struct {
			ID      string `json:"id"`
			Created int64  `json:"created"`
		} `json:"data"`
	}
	if err := getJSON(ctx, url, apiKey, &response); err != nil {
		return FetchResult{Err: err}
	}

	models := make([]ModelInfo, 0, len(response.Data))
	for _, m := range response.Data {
		if m.ID != "" {
			models = append(models, ModelInfo{ID: m.ID, Created: m.Created})
		}
	}

	sortModels(models)
	return FetchResult{Models: models}
}

// fetchOpenAICompatibleSilent is like fetchOpenAICompatible but returns empty on error
// instead of propagating the error (for providers that may not support the endpoint).
// An oversized response is still reported, as that is not an unsupported endpoint.
func fetchOpenAICompatibleSilent(ctx context.Context, baseURL, apiKey string) FetchResult {
	result := fetchOpenAICompatible(ctx, baseURL, apiKey)
	if result.Err != nil && !errors.Is(result.Err, errResponseTooLarge) {
		return FetchResult{}
	}
	return result
}

// fetchOllama fetches models from the Ollama /api/tags endpoint.
func fetchOllama(ctx context.Context, baseURL, _ string) FetchResult {
	url := strings.TrimRight(baseURL, "/") + "/api/tags"

	var response struct {
		Models []struct {
			Name       string `json:"name"`
			ModifiedAt string `json:"modified_at"`
		} `json:"models"`
	}
	if err := getJSON(ctx, url, "", &response); err != nil {
		return FetchResult{Err: fmt.Errorf("ollama: %w", err)}
	}

	models := make([]ModelInfo, 0, len(response.Models))
	for _, m := range response.Models {
		if m.Name != "" {
			var created int64
			if t, err := time.Parse(time.RFC3339Nano, m.ModifiedAt); err == nil {
				created = t.Unix()
			}
			models = append(models, ModelInfo{ID: m.Name, Created: created})
		}
	}

	sortModels(models)
	return FetchResult{Models: models}
}

// fetchOpenRouter fetches models from the OpenRouter models endpoint.
// Falls back to the public endpoint if baseURL is empty.
func fetchOpenRouter(ctx context.Context, baseURL string, _ string) FetchResult {
	url := "https://openrouter.ai/api/v1/models"
	if baseURL != "" {
		url = strings.TrimRight(baseURL, "/") + "/v1/models"
	}

	var response struct {
		Data []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Created int64  `json:"created"`
		} `json:"data"`
	}
	if err := getJSON(ctx, url, "", &response); err != nil {
		return FetchResult{Err: fmt.Errorf("openrouter: %w", err)}
	}

	models := make([]ModelInfo, 0, len(response.Data))
	for _, m := range response.Data {
		if m.ID != "" {
			models = append(models, ModelInfo{ID: m.ID, DisplayName: m.Name, Created: m.Created})
		}
	}

	sortModels(models)
	return FetchResult{Models: models}
}

// sortModels sorts by most recent first when timestamps are available,
// falling back to alphabetical by ID.
func sortModels(models []ModelInfo) {
	hasTimestamps := false
	for _, m := range models {
		if m.Created > 0 {
			hasTimestamps = true
			break
		}
	}

	slices.SortFunc(models, func(a, b ModelInfo) int {
		if hasTimestamps {
			if a.Created != b.Created {
				return cmp.Compare(b.Created, a.Created) // newest first
			}
		}
		return cmp.Compare(a.ID, b.ID)
	})
}
