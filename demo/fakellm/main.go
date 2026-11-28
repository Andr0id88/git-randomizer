//go:build demo

// Command fakellm is a tiny OpenAI-compatible stand-in used to record the
// README demo GIFs. It answers POST /v1/chat/completions with the
// hand-written lines in demo/internal/fakellm, picked by persona, request
// kind (commit, branch, tagline) and topic, so the recordings are
// reproducible and no real model, key or network is involved. It listens
// on loopback only and logs every request it serves.
//
// The demo build tag keeps it out of `go build ./...` and `go install`:
//
//	go build -tags demo -o bin/fakellm ./demo/fakellm
//	bin/fakellm -addr 127.0.0.1:11435 -log /some/dir/requests.log
//
// FAKELLM_ADDR and FAKELLM_LOG work as defaults for the flags.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Andr0id88/git-randomizer/v2/demo/internal/fakellm"
)

type chatRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func main() {
	addr := flag.String("addr", envOr("FAKELLM_ADDR", "127.0.0.1:11435"), "listen address (loopback only)")
	logPath := flag.String("log", os.Getenv("FAKELLM_LOG"), "append a line per request to this file (default stderr)")
	minDelay := flag.Duration("min-delay", 300*time.Millisecond, "shortest fake thinking time")
	maxDelay := flag.Duration("max-delay", 700*time.Millisecond, "longest fake thinking time")
	ttl := flag.Duration("ttl", 0, "exit after this long, so a forgotten fake does not linger (0 = never)")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("fakellm: bad -addr: %v", err)
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		log.Fatalf("fakellm: refusing to listen on non-loopback address %q", *addr)
	}

	var out io.Writer = os.Stderr
	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			log.Fatalf("fakellm: %v", err)
		}
		defer f.Close()
		out = f
	}
	reqLog := log.New(out, "", log.LstdFlags|log.Lmicroseconds)

	p := fakellm.NewPicker()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		reqLog.Printf("%s %s host=%s", r.Method, r.URL.Path, r.Host)
		writeJSON(w, map[string]any{"object": "list", "data": []map[string]any{
			{"id": "demo", "object": "model", "owned_by": "fakellm"},
		}})
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			reqLog.Printf("%s %s host=%s bad request: %v", r.Method, r.URL.Path, r.Host, err)
			http.Error(w, `{"error":{"message":"bad json"}}`, http.StatusBadRequest)
			return
		}
		prompt := ""
		for _, m := range req.Messages {
			if m.Role == "user" {
				prompt = m.Content
			}
		}
		kind, persona, topic, text := p.Reply(prompt)
		reqLog.Printf("%s %s host=%s model=%s auth=%t kind=%s persona=%q topic=%s reply=%q",
			r.Method, r.URL.Path, r.Host, req.Model, r.Header.Get("Authorization") != "", kind, persona, topic, text)

		d := *minDelay
		if *maxDelay > d {
			d += rand.N(*maxDelay - d)
		}
		time.Sleep(d)
		writeJSON(w, map[string]any{
			"id":      fmt.Sprintf("chatcmpl-demo-%d", time.Now().UnixNano()),
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"finish_reason": "stop",
				"message":       map[string]string{"role": "assistant", "content": text},
			}},
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		reqLog.Printf("%s %s host=%s unhandled", r.Method, r.URL.Path, r.Host)
		http.NotFound(w, r)
	})

	if *ttl > 0 {
		time.AfterFunc(*ttl, func() {
			reqLog.Printf("ttl of %s reached, exiting", *ttl)
			os.Exit(0)
		})
	}
	reqLog.Printf("listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
