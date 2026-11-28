package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type gemini struct {
	base, model, key string
	client           *http.Client
}

type gPart struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type gContent struct {
	Role  string  `json:"role,omitempty"`
	Parts []gPart `json:"parts"`
}

type gRequest struct {
	SystemInstruction *gContent  `json:"systemInstruction,omitempty"`
	Contents          []gContent `json:"contents"`
}

type gResponse struct {
	Candidates []struct {
		Content      gContent `json:"content"`
		FinishReason string   `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

func (g *gemini) Name() string { return "gemini (" + g.model + ")" }

// Generate calls models/{model}:generateContent. The key travels in the
// x-goog-api-key header, never in the URL, so it stays out of proxy logs
// and error messages.
func (g *gemini) Generate(ctx context.Context, system, prompt string) (string, error) {
	req := gRequest{Contents: []gContent{{Role: "user", Parts: []gPart{{Text: prompt}}}}}
	if system != "" {
		req.SystemInstruction = &gContent{Parts: []gPart{{Text: system}}}
	}
	// The ListModels API names models "models/gemini-...", so people paste
	// that form; escaping it would turn the slash into %2F and 404.
	model := strings.TrimPrefix(g.model, "models/")
	endpoint := g.base + "/models/" + url.PathEscape(model) + ":generateContent"
	var resp gResponse
	if err := postJSON(ctx, g.client, endpoint, map[string]string{"x-goog-api-key": g.key}, g.key, req, &resp); err != nil {
		return "", fmt.Errorf("gemini: %w", err)
	}
	if r := resp.PromptFeedback.BlockReason; r != "" {
		return "", fmt.Errorf("gemini refused the prompt (%s); the persona was too spicy", r)
	}
	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("gemini: empty response")
	}
	var b strings.Builder
	for _, p := range resp.Candidates[0].Content.Parts {
		if !p.Thought {
			b.WriteString(p.Text)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", fmt.Errorf("gemini: no text in response (finish reason %q)", resp.Candidates[0].FinishReason)
	}
	return out, nil
}
