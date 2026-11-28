// Package llm talks to the language model. It is deliberately tiny: plain
// net/http, no SDKs, one request per generation.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Provider generates text from a system instruction and a user prompt.
type Provider interface {
	Generate(ctx context.Context, system, prompt string) (string, error)
	// Name is a short label for messages, e.g. "gemini (gemini-3.8-flash)".
	Name() string
}

// Provider identifiers accepted in the config.
const (
	ProviderGemini = "gemini"
	ProviderOpenAI = "openai"
)

// DefaultGeminiModel is the model used when none is configured.
// Verified 2026-11-27 against the Gemini API model list, where it is listed
// as a Stable Flash model (gemini-2.0-flash is shut down, 2.5-flash deprecated).
const DefaultGeminiModel = "gemini-3.8-flash"

// Default API endpoints.
const (
	DefaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	DefaultOpenAIBaseURL = "https://api.openai.com/v1"
)

// DefaultTimeout bounds a single request.
const DefaultTimeout = 60 * time.Second

// Options configure a provider.
type Options struct {
	Provider string // gemini | openai
	Model    string
	BaseURL  string // empty = official endpoint
	APIKey   string // may be empty for local openai-compatible servers
	Client   *http.Client
}

// KeyRequired reports whether these options need an API key: Gemini always
// does, and so does the official OpenAI endpoint. A custom base_url for the
// openai provider (Ollama, LM Studio, ...) may work without one.
func KeyRequired(provider, baseURL string) bool {
	switch normalize(provider) {
	case ProviderOpenAI:
		return strings.TrimSpace(baseURL) == ""
	default:
		return true
	}
}

// DefaultKeyEnv is the environment variable consulted for a provider's key.
func DefaultKeyEnv(provider string) string {
	if normalize(provider) == ProviderOpenAI {
		return "OPENAI_API_KEY"
	}
	return "GEMINI_API_KEY"
}

// IsGemini reports whether provider names the Gemini backend, accepting the
// same aliases as New ("", "gemini", "google", any case).
func IsGemini(provider string) bool { return normalize(provider) == ProviderGemini }

func normalize(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	switch p {
	case "", "google":
		return ProviderGemini
	case "openai-compatible", "ollama", "lmstudio", "openrouter":
		return ProviderOpenAI
	}
	return p
}

// New builds a provider from options.
func New(o Options) (Provider, error) {
	client := o.Client
	if client == nil {
		client = &http.Client{Timeout: DefaultTimeout, CheckRedirect: dropKeysAcrossHosts}
	}
	base := strings.TrimRight(strings.TrimSpace(o.BaseURL), "/")
	model := strings.TrimSpace(o.Model)
	prov := normalize(o.Provider)
	if KeyRequired(prov, base) && o.APIKey == "" {
		return nil, fmt.Errorf("%s needs an API key", prov)
	}
	switch prov {
	case ProviderGemini:
		if base == "" {
			base = DefaultGeminiBaseURL
		}
		if model == "" {
			model = DefaultGeminiModel
		}
		return &gemini{base: base, model: model, key: o.APIKey, client: client}, nil
	case ProviderOpenAI:
		if base == "" {
			base = DefaultOpenAIBaseURL
		}
		if model == "" {
			return nil, errors.New(`the openai provider needs a model: set "model" in the config or pass --model (e.g. gpt-4o-mini, or llama3.2 for Ollama)`)
		}
		return &openAI{base: base, model: model, key: o.APIKey, client: client}, nil
	default:
		return nil, fmt.Errorf("unknown provider %q (want gemini or openai)", o.Provider)
	}
}

// dropKeysAcrossHosts follows redirects like the default client, but never
// carries the API key to another host (or from https to http). Go already
// drops Authorization across hosts, but not custom headers such as
// x-goog-api-key, and a 307/308 replays the POST to wherever it points.
func dropKeysAcrossHosts(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	first := via[0].URL
	if req.URL.Host != first.Host || req.URL.Scheme != first.Scheme {
		req.Header.Del("x-goog-api-key")
		req.Header.Del("Authorization")
	}
	return nil
}

// postJSON sends body and decodes a 2xx JSON reply into out. Error messages
// carry a trimmed response body with the API key scrubbed from it, so a
// chatty server can't echo the key into your terminal.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, key string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New(scrub(err.Error(), key))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Body: scrub(snippet(raw), key)}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("could not decode response: %w", err)
	}
	return nil
}

// APIError is a non-2xx reply.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	hint := ""
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		hint = " (check your API key)"
	case http.StatusNotFound:
		hint = " (check model and base_url)"
	case http.StatusTooManyRequests:
		hint = " (rate limited, the persona needs a nap)"
	}
	return fmt.Sprintf("API returned HTTP %d%s: %s", e.Status, hint, e.Body)
}

func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 400 {
		s = s[:400] + "..."
	}
	return s
}

func scrub(s, key string) string {
	if key == "" {
		return s
	}
	return strings.ReplaceAll(s, key, "[REDACTED]")
}
