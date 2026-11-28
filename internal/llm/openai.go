package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Reasoning models served locally (qwen3, deepseek-r1, ...) often inline
// their chain of thought. Nobody wants that in a commit message.
// Some chat templates (DeepSeek-R1 distills, some Qwen builds) put the
// opening <think> in the prompt, so the reply carries only "...</think>";
// everything up to a lone closing tag goes too.
var thinkRe = regexp.MustCompile(`(?s)<think>.*?</think>`)

func stripThinking(s string) string {
	s = thinkRe.ReplaceAllString(s, "")
	if i := strings.LastIndex(s, "</think>"); i >= 0 {
		s = s[i+len("</think>"):]
	}
	return strings.TrimSpace(s)
}

// openAI speaks the OpenAI chat/completions dialect, which OpenAI, Ollama
// (http://localhost:11434/v1), LM Studio, OpenRouter and friends all share.
type openAI struct {
	base, model, key string
	client           *http.Client
}

type oaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type oaRequest struct {
	Model    string      `json:"model"`
	Messages []oaMessage `json:"messages"`
}

type oaResponse struct {
	Choices []struct {
		Message struct {
			Content oaContent `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// oaContent decodes message.content, which is normally a string but which
// some gateways send as an array of parts: [{"type":"text","text":"..."}].
type oaContent string

func (c *oaContent) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*c = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*c = oaContent(s)
		return nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(b, &parts); err != nil {
		return fmt.Errorf("content is neither a string nor an array of parts: %w", err)
	}
	var sb strings.Builder
	for _, p := range parts {
		if p.Type == "" || p.Type == "text" || p.Type == "output_text" {
			sb.WriteString(p.Text)
		}
	}
	*c = oaContent(sb.String())
	return nil
}

func (o *openAI) Name() string { return "openai-compatible (" + o.model + ")" }

func (o *openAI) Generate(ctx context.Context, system, prompt string) (string, error) {
	req := oaRequest{Model: o.model}
	if system != "" {
		req.Messages = append(req.Messages, oaMessage{Role: "system", Content: system})
	}
	req.Messages = append(req.Messages, oaMessage{Role: "user", Content: prompt})
	headers := map[string]string{}
	if o.key != "" {
		headers["Authorization"] = "Bearer " + o.key
	}
	var resp oaResponse
	if err := postJSON(ctx, o.client, o.base+"/chat/completions", headers, o.key, req, &resp); err != nil {
		return "", fmt.Errorf("openai-compatible: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("openai-compatible: empty response")
	}
	out := stripThinking(string(resp.Choices[0].Message.Content))
	if out == "" {
		return "", fmt.Errorf("openai-compatible: no text in response")
	}
	return out, nil
}
