package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const fakeKey = "sk-test-SECRET-123"

type captured struct {
	method, path, rawQuery string
	header                 http.Header
	body                   map[string]any
}

func fakeServer(t *testing.T, status int, reply string) (*httptest.Server, *captured) {
	t.Helper()
	c := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.method, c.path, c.rawQuery, c.header = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone()
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &c.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func TestGeminiHeaderAuthAndRequestShape(t *testing.T) {
	srv, c := fakeServer(t, 200, `{"candidates":[{"content":{"parts":[{"text":"thinking...","thought":true},{"text":"  Fixed, the bug is.  "}]}}]}`)
	p, err := New(Options{Provider: "gemini", BaseURL: srv.URL, APIKey: fakeKey})
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Generate(context.Background(), "be funny", "rewrite this")
	if err != nil {
		t.Fatal(err)
	}
	if out != "Fixed, the bug is." {
		t.Errorf("out = %q", out)
	}
	if c.method != http.MethodPost || c.path != "/models/"+DefaultGeminiModel+":generateContent" {
		t.Errorf("hit %s %s", c.method, c.path)
	}
	if got := c.header.Get("x-goog-api-key"); got != fakeKey {
		t.Errorf("x-goog-api-key = %q", got)
	}
	if strings.Contains(c.rawQuery, fakeKey) || c.rawQuery != "" {
		t.Errorf("key leaked into URL query: %q", c.rawQuery)
	}
	si := c.body["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]
	if si != "be funny" {
		t.Errorf("system instruction = %v", si)
	}
	txt := c.body["contents"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]
	if txt != "rewrite this" {
		t.Errorf("prompt = %v", txt)
	}
}

func TestGeminiCustomModel(t *testing.T) {
	srv, c := fakeServer(t, 200, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`)
	p, _ := New(Options{Provider: "gemini", Model: "gemini-4-hydrogen", BaseURL: srv.URL + "/", APIKey: fakeKey})
	if _, err := p.Generate(context.Background(), "", "x"); err != nil {
		t.Fatal(err)
	}
	if c.path != "/models/gemini-4-hydrogen:generateContent" {
		t.Errorf("path = %s", c.path)
	}
	if _, ok := c.body["systemInstruction"]; ok {
		t.Error("empty system instruction should be omitted")
	}
}

func TestErrorsNeverContainKey(t *testing.T) {
	echo := `{"error":{"message":"API key ` + fakeKey + ` not valid"}}`
	for _, prov := range []string{"gemini", "openai"} {
		t.Run(prov, func(t *testing.T) {
			srv, _ := fakeServer(t, 401, echo)
			p, err := New(Options{Provider: prov, Model: "m", BaseURL: srv.URL, APIKey: fakeKey})
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Generate(context.Background(), "", "x")
			if err == nil {
				t.Fatal("want error")
			}
			if strings.Contains(err.Error(), fakeKey) {
				t.Errorf("error leaks key: %v", err)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.Status != 401 {
				t.Errorf("want APIError 401, got %v", err)
			}
			if !strings.Contains(err.Error(), "check your API key") {
				t.Errorf("want hint, got %v", err)
			}
		})
	}
}

func TestTransportErrorNeverContainsKey(t *testing.T) {
	srv, _ := fakeServer(t, 200, `{}`)
	url := srv.URL
	srv.Close() // connection refused
	p, _ := New(Options{Provider: "gemini", BaseURL: url, APIKey: fakeKey})
	_, err := p.Generate(context.Background(), "", "x")
	if err == nil || strings.Contains(err.Error(), fakeKey) {
		t.Errorf("err = %v", err)
	}
}

func TestGeminiBlockedAndEmpty(t *testing.T) {
	srv, _ := fakeServer(t, 200, `{"promptFeedback":{"blockReason":"SAFETY"}}`)
	p, _ := New(Options{BaseURL: srv.URL, APIKey: fakeKey})
	if _, err := p.Generate(context.Background(), "", "x"); err == nil || !strings.Contains(err.Error(), "SAFETY") {
		t.Errorf("blocked: %v", err)
	}
	srv2, _ := fakeServer(t, 200, `{"candidates":[]}`)
	p2, _ := New(Options{BaseURL: srv2.URL, APIKey: fakeKey})
	if _, err := p2.Generate(context.Background(), "", "x"); err == nil {
		t.Error("empty candidates should error")
	}
}

func TestOpenAICompatible(t *testing.T) {
	srv, c := fakeServer(t, 200, `{"choices":[{"message":{"role":"assistant","content":"<think>hmm</think>\nWorst. Commit. Ever."}}]}`)
	p, err := New(Options{Provider: "openai", Model: "llama3.2", BaseURL: srv.URL + "/v1", APIKey: fakeKey})
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Generate(context.Background(), "sys", "user prompt")
	if err != nil {
		t.Fatal(err)
	}
	if out != "Worst. Commit. Ever." {
		t.Errorf("out = %q", out)
	}
	if c.path != "/v1/chat/completions" {
		t.Errorf("path = %s", c.path)
	}
	if got := c.header.Get("Authorization"); got != "Bearer "+fakeKey {
		t.Errorf("Authorization = %q", got)
	}
	if c.rawQuery != "" {
		t.Errorf("query = %q", c.rawQuery)
	}
	if c.body["model"] != "llama3.2" {
		t.Errorf("model = %v", c.body["model"])
	}
	msgs := c.body["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" || msgs[1].(map[string]any)["content"] != "user prompt" {
		t.Errorf("messages = %v", msgs)
	}
}

func TestOpenAINoKeyForLocalServer(t *testing.T) {
	srv, c := fakeServer(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	p, err := New(Options{Provider: "ollama", Model: "llama3.2", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Generate(context.Background(), "", "x"); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.header["Authorization"]; ok {
		t.Error("no Authorization header expected without a key")
	}
}

func TestNewValidation(t *testing.T) {
	tests := []struct {
		name string
		o    Options
		ok   bool
	}{
		{"gemini needs key", Options{Provider: "gemini"}, false},
		{"gemini default", Options{APIKey: "k"}, true},
		{"official openai needs key", Options{Provider: "openai", Model: "m"}, false},
		{"openai needs model", Options{Provider: "openai", BaseURL: "http://x", APIKey: "k"}, false},
		{"local openai no key", Options{Provider: "openai", Model: "m", BaseURL: "http://localhost:11434/v1"}, true},
		{"unknown provider", Options{Provider: "clippy", APIKey: "k"}, false},
	}
	for _, tt := range tests {
		_, err := New(tt.o)
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
}

func TestKeyHelpers(t *testing.T) {
	if DefaultKeyEnv("openai") != "OPENAI_API_KEY" || DefaultKeyEnv("") != "GEMINI_API_KEY" {
		t.Error("DefaultKeyEnv")
	}
	if !KeyRequired("gemini", "http://x") || KeyRequired("openai", "http://x") || !KeyRequired("openai", "") {
		t.Error("KeyRequired")
	}
}

func TestContextCancel(t *testing.T) {
	srv, _ := fakeServer(t, 200, `{}`)
	p, _ := New(Options{BaseURL: srv.URL, APIKey: fakeKey})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Generate(ctx, "", "x"); err == nil {
		t.Error("cancelled context should fail")
	}
}

func TestGeminiModelsPrefixIsStripped(t *testing.T) {
	srv, c := fakeServer(t, 200, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`)
	p, _ := New(Options{Provider: "gemini", Model: "models/gemini-2.5-flash", BaseURL: srv.URL, APIKey: fakeKey})
	if _, err := p.Generate(context.Background(), "", "x"); err != nil {
		t.Fatal(err)
	}
	if c.path != "/models/gemini-2.5-flash:generateContent" {
		t.Errorf("path = %s", c.path)
	}
}

func TestOpenAIOpenThinkTagInPrompt(t *testing.T) {
	srv, _ := fakeServer(t, 200, `{"choices":[{"message":{"content":"Okay the user wants yoda.\n</think>\n\nFixed, the login is."}}]}`)
	p, _ := New(Options{Provider: "openai", Model: "r1", BaseURL: srv.URL})
	out, err := p.Generate(context.Background(), "", "x")
	if err != nil || out != "Fixed, the login is." {
		t.Errorf("out=%q err=%v", out, err)
	}
}

func TestOpenAIContentAsParts(t *testing.T) {
	srv, _ := fakeServer(t, 200, `{"choices":[{"message":{"role":"assistant","content":[{"type":"text","text":"Worst. "},{"type":"image_url","image_url":{"url":"x"}},{"type":"text","text":"Commit."}]}}]}`)
	p, _ := New(Options{Provider: "openai", Model: "m", BaseURL: srv.URL})
	out, err := p.Generate(context.Background(), "", "x")
	if err != nil || out != "Worst. Commit." {
		t.Errorf("out=%q err=%v", out, err)
	}
}

func TestIsGeminiAliases(t *testing.T) {
	for _, p := range []string{"", "gemini", "Gemini", "google", " Google "} {
		if !IsGemini(p) {
			t.Errorf("IsGemini(%q) = false", p)
		}
	}
	for _, p := range []string{"openai", "ollama", "clippy"} {
		if IsGemini(p) {
			t.Errorf("IsGemini(%q) = true", p)
		}
	}
}

// A redirect to another host must not carry the API key along. Go drops
// Authorization by itself, but not x-goog-api-key.
func TestRedirectToOtherHostDropsKey(t *testing.T) {
	for _, prov := range []string{"gemini", "openai"} {
		t.Run(prov, func(t *testing.T) {
			target, c := fakeServer(t, 200, `{"candidates":[{"content":{"parts":[{"text":"hi"}]}}],"choices":[{"message":{"content":"hi"}}]}`)
			// Same server, reached through a different host name.
			other := strings.Replace(target.URL, "127.0.0.1", "localhost", 1)
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, other+r.URL.Path, http.StatusTemporaryRedirect)
			}))
			t.Cleanup(front.Close)
			p, err := New(Options{Provider: prov, Model: "m", BaseURL: front.URL, APIKey: fakeKey})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Generate(context.Background(), "", "x"); err != nil {
				t.Fatal(err)
			}
			if c.path == "" {
				t.Fatal("redirect target never hit")
			}
			for _, h := range []string{"x-goog-api-key", "Authorization"} {
				if v := c.header.Get(h); v != "" {
					t.Errorf("%s leaked to other host: %q", h, v)
				}
			}
		})
	}
}

func TestRedirectSameHostKeepsKey(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/real") {
			http.Redirect(w, r, "/real"+r.URL.Path, http.StatusPermanentRedirect)
			return
		}
		got = r.Header.Get("x-goog-api-key")
		io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hi"}]}}]}`)
	}))
	t.Cleanup(srv.Close)
	p, _ := New(Options{Provider: "gemini", BaseURL: srv.URL, APIKey: fakeKey})
	if _, err := p.Generate(context.Background(), "", "x"); err != nil {
		t.Fatal(err)
	}
	if got != fakeKey {
		t.Errorf("same-host redirect lost the key: %q", got)
	}
}
