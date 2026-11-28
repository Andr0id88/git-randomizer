package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Andr0id88/git-randomizer/v2/internal/config"
	"github.com/Andr0id88/git-randomizer/v2/internal/llm"
)

/* ------------------------------ fixtures ------------------------------ */

// fakeLLM is an OpenAI-compatible server that replays canned replies.
type fakeLLM struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	replies []string
	prompts []string
	headers []http.Header
	paths   []string
}

func newFakeLLM(t *testing.T, replies ...string) *fakeLLM {
	f := &fakeLLM{t: t, replies: replies}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
			Contents []struct {
				Parts []struct{ Text string } `json:"parts"`
			} `json:"contents"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		p := ""
		if n := len(body.Messages); n > 0 {
			p = body.Messages[n-1].Content
		} else if len(body.Contents) > 0 {
			p = body.Contents[0].Parts[0].Text
		}
		f.prompts = append(f.prompts, p)
		f.headers = append(f.headers, r.Header.Clone())
		f.paths = append(f.paths, r.URL.RequestURI())
		reply := "default reply"
		if len(f.replies) > 0 {
			reply, f.replies = f.replies[0], f.replies[1:]
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "generateContent") {
			json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": reply}}}}}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": reply}}}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeLLM) calls() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.prompts) }

type fakePrompter struct {
	confirms []bool
	choices  []string
}

func (p *fakePrompter) Confirm(string) (bool, error) {
	if len(p.confirms) == 0 {
		return false, errAborted
	}
	c := p.confirms[0]
	p.confirms = p.confirms[1:]
	return c, nil
}

func (p *fakePrompter) Choose(_ string, items []string) (string, error) {
	if len(p.choices) == 0 {
		return "", errAborted
	}
	c := p.choices[0]
	p.choices = p.choices[1:]
	return c, nil
}

type env struct {
	t       *testing.T
	repo    string
	cfgPath string
	llm     *fakeLLM
	vars    map[string]string
	tty     bool
	stdin   string
	ui      prompter
	passes  []string
}

// newEnv makes a temp repo (cwd = repo/sub), an isolated git config and a
// gitr config pointing at the fake server.
func newEnv(t *testing.T, cfgYAML string, replies ...string) *env {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig-none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "Test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.invalid")
	}
	repo := filepath.Join(dir, "repo")
	gitIn(t, dir, "init", "-q", "-b", "main", repo)
	os.WriteFile(filepath.Join(repo, "README"), []byte("hi\n"), 0o644)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-qm", "init")
	sub := filepath.Join(repo, "sub", "deeper")
	os.MkdirAll(sub, 0o755)
	t.Chdir(sub)

	f := newFakeLLM(t, replies...)
	cfgPath := filepath.Join(dir, "cfg", "git-randomizer.yaml")
	os.MkdirAll(filepath.Dir(cfgPath), 0o755)
	if cfgYAML == "" {
		cfgYAML = config.Sample
	}
	cfgYAML = strings.ReplaceAll(cfgYAML, "BASEURL", f.srv.URL+"/v1")
	os.WriteFile(cfgPath, []byte(cfgYAML), 0o644)
	return &env{t: t, repo: repo, cfgPath: cfgPath, llm: f, vars: map[string]string{}, ui: &fakePrompter{}}
}

const openAICfg = `provider: openai
model: fake-model
base_url: BASEURL
include_diff: true
default_character: yoda
default_mood: sassy
tagline_enabled: false
custom_groups:
  my_buddies: [steve the intern]
`

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (e *env) stage(name, content string) {
	p := filepath.Join(e.repo, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(content), 0o644)
	gitIn(e.t, e.repo, "add", name)
}

func (e *env) run(args ...string) (stdout, stderr string, err error) {
	a := newApp()
	var out, errb bytes.Buffer
	a.in = strings.NewReader(e.stdin)
	a.out, a.errOut = &out, &errb
	a.stdinIsTTY = func() bool { return e.tty }
	a.getenv = func(k string) string { return e.vars[k] }
	a.passLookup = func(name string) (string, error) {
		e.passes = append(e.passes, name)
		return "", errors.New("no pass in tests")
	}
	a.ui = e.ui
	root := a.rootCmd(BuildInfo{Version: "v9.9.9-test"})
	root.SetArgs(append([]string{"--config", e.cfgPath}, args...))
	err = root.Execute()
	return out.String(), errb.String(), err
}

func (e *env) lastCommit() string {
	return strings.TrimSpace(gitIn(e.t, e.repo, "log", "-1", "--format=%B"))
}

/* -------------------------------- tests ------------------------------- */

func TestCommitNonInteractiveFromSubdir(t *testing.T) {
	e := newEnv(t, openAICfg, "```\n\"Fixed the login, I have. Hmm.\"\n```")
	e.stage("auth/login.go", "package auth\n// the fix\n")
	out, stderr, err := e.run("commit", "-m", "fix login bug", "-y")
	if err != nil {
		t.Fatalf("err=%v\nstderr=%s", err, stderr)
	}
	if got := e.lastCommit(); got != "Fixed the login, I have. Hmm." {
		t.Errorf("commit message = %q", got)
	}
	if !strings.Contains(out, "Git commit successful") {
		t.Errorf("stdout = %s", out)
	}
	if e.llm.calls() != 1 {
		t.Fatalf("calls = %d (tagline disabled)", e.llm.calls())
	}
	p := e.llm.prompts[0]
	for _, want := range []string{"fix login bug", "yoda", "sassy", "+// the fix", "auth/login.go"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
	if h := e.llm.headers[0].Get("Authorization"); h != "" {
		t.Errorf("local server got Authorization %q", h)
	}
}

func TestCommitNothingStagedNeverCallsLLM(t *testing.T) {
	e := newEnv(t, openAICfg)
	_, _, err := e.run("commit", "-m", "x", "-y")
	if err == nil || !strings.Contains(err.Error(), "nothing staged") {
		t.Fatalf("err = %v", err)
	}
	if e.llm.calls() != 0 {
		t.Error("LLM must not be called without staged changes")
	}
}

func TestCommitOutsideRepo(t *testing.T) {
	e := newEnv(t, openAICfg)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(e.repo))
	t.Chdir(filepath.Dir(e.repo))
	_, _, err := e.run("commit", "-m", "x", "-y")
	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Fatalf("err = %v", err)
	}
}

func TestCommitDryRun(t *testing.T) {
	e := newEnv(t, openAICfg, "Dry, this run is.")
	e.stage("a.txt", "a\n")
	before := e.lastCommit()
	out, _, err := e.run("commit", "--dry-run", "-m", "add a")
	if err != nil {
		t.Fatal(err)
	}
	if out != "Dry, this run is.\n" {
		t.Errorf("stdout = %q", out)
	}
	if e.lastCommit() != before {
		t.Error("dry-run must not commit")
	}
}

func TestCommitDiffOnlyAndNoDiff(t *testing.T) {
	e := newEnv(t, openAICfg, "Described from the diff, it is.")
	e.stage("b.txt", "bee\n")
	if _, _, err := e.run("commit", "-m", "", "-y"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.llm.prompts[0], "describing the staged changes") || !strings.Contains(e.llm.prompts[0], "+bee") {
		t.Errorf("diff-only prompt:\n%s", e.llm.prompts[0])
	}

	e.stage("c.txt", "sea\n")
	_, _, err := e.run("commit", "-m", "", "--no-diff", "-y")
	if err == nil || !strings.Contains(err.Error(), "nothing for the persona") {
		t.Fatalf("err = %v", err)
	}
	if _, _, err := e.run("commit", "-m", "add c", "--no-diff", "-y"); err != nil {
		t.Fatal(err)
	}
	if last := e.llm.prompts[len(e.llm.prompts)-1]; strings.Contains(last, "<diff>") || strings.Contains(last, "+sea") {
		t.Errorf("--no-diff leaked diff:\n%s", last)
	}
}

func TestCommitNonTTYNeedsYes(t *testing.T) {
	e := newEnv(t, openAICfg)
	e.stage("a.txt", "a\n")
	_, _, err := e.run("commit", "-m", "x")
	if err == nil || !strings.Contains(err.Error(), "-y") {
		t.Fatalf("err = %v", err)
	}
	if e.llm.calls() != 0 {
		t.Error("should fail before calling the LLM")
	}
}

func TestCommitMessageFromPipedStdin(t *testing.T) {
	e := newEnv(t, openAICfg, "Piped, the message was.")
	e.stage("a.txt", "a\n")
	e.stdin = "piped message\n"
	if _, _, err := e.run("commit", "-y"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.llm.prompts[0], `"""piped message"""`) {
		t.Errorf("prompt:\n%s", e.llm.prompts[0])
	}
}

func TestCommitInteractiveRerollThenAccept(t *testing.T) {
	e := newEnv(t, openAICfg, "first try", "second try")
	e.stage("a.txt", "a\n")
	e.tty = true
	e.stdin = "my msg\n"
	e.ui = &fakePrompter{confirms: []bool{false, true}, choices: []string{"Generate another"}}
	if _, _, err := e.run("commit"); err != nil {
		t.Fatal(err)
	}
	if e.lastCommit() != "second try" {
		t.Errorf("commit = %q", e.lastCommit())
	}
}

func TestCommitInteractiveUseOriginalAndCancel(t *testing.T) {
	e := newEnv(t, openAICfg, "nope")
	e.stage("a.txt", "a\n")
	e.tty = true
	e.stdin = "my original\n"
	e.ui = &fakePrompter{confirms: []bool{false}, choices: []string{"Use my original"}}
	if _, _, err := e.run("commit"); err != nil {
		t.Fatal(err)
	}
	if e.lastCommit() != "my original" {
		t.Errorf("commit = %q", e.lastCommit())
	}

	e.stage("b.txt", "b\n")
	e.stdin = "another\n"
	e.ui = &fakePrompter{confirms: []bool{false}, choices: []string{"Cancel"}}
	before := e.lastCommit()
	_, stderr, err := e.run("commit")
	// Cancel must fail the command, so `gitr commit && git push` stops.
	if !errors.Is(err, errAborted) || exitCode(err) != 1 || !strings.Contains(stderr, "Aborted") || e.lastCommit() != before {
		t.Errorf("cancel: err=%v code=%d stderr=%s", err, exitCode(err), stderr)
	}
}

func TestCommitTagline(t *testing.T) {
	cfg := strings.Replace(openAICfg, "tagline_enabled: false", "tagline_enabled: true\ntagline_persona: jim lahey", 1)
	e := newEnv(t, cfg, "the commit", "\"The shit-winds are blowing, Randy.\"")
	e.stage("a.txt", "a\n")
	out, _, err := e.run("commit", "-m", "x", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Jim Lahey says: The shit-winds are blowing, Randy.") {
		t.Errorf("stdout = %s", out)
	}
}

func TestTaglineFailureIsQuiet(t *testing.T) {
	cfg := strings.Replace(openAICfg, "tagline_enabled: false", "tagline_enabled: true", 1)
	e := newEnv(t, cfg, "the commit", "```\n```") // tagline reply cleans to nothing
	e.stage("a.txt", "a\n")
	out, stderr, err := e.run("commit", "-m", "x", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "says:") || !strings.Contains(stderr, "speechless") {
		t.Errorf("stdout=%q stderr=%q", out, stderr)
	}
}

func TestCommitSavePersistsExplicitFlags(t *testing.T) {
	e := newEnv(t, "", "ok")
	// Sample config, but pointed at the fake and keyless.
	if err := config.Save(e.cfgPath, map[string]any{"provider": "openai", "model": "fake-model", "base_url": e.llm.srv.URL + "/v1", "tagline_enabled": false}); err != nil {
		t.Fatal(err)
	}
	e.stage("a.txt", "a\n")
	_, stderr, err := e.run("commit", "-m", "x", "-y", "-S", "-g", "my_buddies", "-M", "random", "-l", "LONG", "--no-diff")
	if err == nil || !strings.Contains(err.Error(), "unknown persona group") {
		t.Fatalf("custom group not in sample config, want error; got %v %s", err, stderr)
	}
	_, stderr, err = e.run("commit", "-m", "x", "-y", "-S", "-g", "cartoons", "-M", "random", "-l", "LONG", "--no-diff", "--model", "fake-model")
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	cfg, err := config.Load(e.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultGroup != "cartoons" || cfg.DefaultCharacter != "random" || cfg.DefaultMood != "random" ||
		cfg.DefaultLength != "long" || cfg.IncludeDiff || !cfg.Confirm || cfg.Model != "fake-model" {
		t.Errorf("saved cfg = %+v", cfg)
	}
	// Unrelated keys and comments survive.
	data, _ := os.ReadFile(e.cfgPath)
	if cfg.TaglinePersona != "yoda" || !strings.Contains(string(data), "# --- Branch-name generator") {
		t.Errorf("config damaged:\n%s", data)
	}
}

func TestBranchPositionalYes(t *testing.T) {
	e := newEnv(t, openAICfg, "Sure! Here you go:\n```\n`feature/Liquor-Is-The-Login`\n```")
	out, stderr, err := e.run("branch", "-y", "add", "login", "page")
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	cur := strings.TrimSpace(gitIn(t, e.repo, "branch", "--show-current"))
	if cur != "feature-liquor-is-the" { // short = 25 chars, cut at a word
		t.Errorf("branch = %q (stdout %s)", cur, out)
	}
	if !strings.Contains(e.llm.prompts[0], `"""add login page"""`) {
		t.Errorf("prompt:\n%s", e.llm.prompts[0])
	}
}

func TestBranchDryRunAndFallback(t *testing.T) {
	e := newEnv(t, openAICfg, "🚀🚀🚀")
	out, _, err := e.run("branch", "--dry-run", "-l", "medium", "Fix the flaky tests")
	if err != nil {
		t.Fatal(err)
	}
	if out != "fix-the-flaky-tests\n" {
		t.Errorf("stdout = %q", out)
	}
	if cur := strings.TrimSpace(gitIn(t, e.repo, "branch", "--show-current")); cur != "main" {
		t.Errorf("dry-run switched branch to %s", cur)
	}
}

func TestBranchExistingNameGetsSuffix(t *testing.T) {
	e := newEnv(t, openAICfg, "taken", "taken")
	gitIn(t, e.repo, "branch", "taken")
	if _, _, err := e.run("branch", "-y", "x"); err != nil {
		t.Fatal(err)
	}
	if cur := strings.TrimSpace(gitIn(t, e.repo, "branch", "--show-current")); cur != "taken-2" {
		t.Errorf("branch = %s", cur)
	}
}

func TestBranchSave(t *testing.T) {
	e := newEnv(t, openAICfg, "slug")
	if _, _, err := e.run("branch", "--dry-run", "-y", "-S", "-s", "jim lahey", "-M", "drunk", "-l", "medium", "x"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load(e.cfgPath)
	if cfg.BranchPersona != "jim lahey" || cfg.BranchMood != "drunk" || cfg.BranchLength != "medium" {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.DefaultCharacter != "yoda" || cfg.DefaultMood != "sassy" || !cfg.Confirm { // -y is never saved
		t.Errorf("commit keys touched: %+v", cfg)
	}
}

func TestGeminiProviderEndToEnd(t *testing.T) {
	cfg := strings.Replace(openAICfg, "provider: openai\nmodel: fake-model\nbase_url: BASEURL", "provider: gemini\nbase_url: BASEURL", 1)
	e := newEnv(t, cfg, "Gemini says hi")
	e.vars["GEMINI_API_KEY"] = "g-key-123"
	e.stage("a.txt", "a\n")
	if _, stderr, err := e.run("commit", "-m", "x", "-y"); err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if got := e.llm.headers[0].Get("x-goog-api-key"); got != "g-key-123" {
		t.Errorf("x-goog-api-key = %q", got)
	}
	if want := "/v1/models/" + llm.DefaultGeminiModel + ":generateContent"; e.llm.paths[0] != want {
		t.Errorf("path = %s, want %s", e.llm.paths[0], want)
	}
	if len(e.passes) != 0 {
		t.Errorf("env key should win over pass, pass called with %v", e.passes)
	}
}

func TestBrokenConfigLeftAlone(t *testing.T) {
	e := newEnv(t, "default_mood: [oops\n")
	_, _, err := e.run("list")
	var pe *config.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	data, _ := os.ReadFile(e.cfgPath)
	if string(data) != "default_mood: [oops\n" {
		t.Errorf("config was modified: %q", data)
	}
}

func TestListAndLegacyFlags(t *testing.T) {
	e := newEnv(t, openAICfg)
	for _, args := range [][]string{{"list", "groups"}, {"commit", "-G"}, {"branch", "--list-groups"}, {"-G"}} {
		out, _, err := e.run(args...)
		if err != nil || !strings.Contains(out, "my_buddies (1)") || !strings.Contains(out, "trailer_park_boys") {
			t.Errorf("%v: err=%v out=%s", args, err, out)
		}
	}
	out, _, _ := e.run("commit", "-L")
	if !strings.Contains(out, "steve the intern") || !strings.Contains(out, "jim lahey") {
		t.Errorf("-L: %s", out)
	}
	out, _, _ = e.run("list", "trailer_park_boys")
	if !strings.Contains(out, "bubbles") {
		t.Errorf("group members: %s", out)
	}
	out, _, _ = e.run("--list-moods")
	if !strings.Contains(out, "gremlin") {
		t.Errorf("moods: %s", out)
	}
	if _, _, err := e.run("list", "nonsense"); err == nil {
		t.Error("unknown list target should error")
	}
	if e.llm.calls() != 0 {
		t.Error("listing must not call the LLM")
	}
}

func TestVersionFlag(t *testing.T) {
	e := newEnv(t, openAICfg)
	out, _, err := e.run("--version")
	if err != nil || strings.TrimSpace(out) != "gitr v9.9.9-test" {
		t.Errorf("out=%q err=%v", out, err)
	}
}

func TestFirstRunCreatesConfig(t *testing.T) {
	e := newEnv(t, openAICfg)
	e.cfgPath = filepath.Join(t.TempDir(), "new", "git-randomizer.yaml")
	_, stderr, err := e.run("list")
	if err != nil || !strings.Contains(stderr, "Created default config") {
		t.Fatalf("err=%v stderr=%s", err, stderr)
	}
	if data, _ := os.ReadFile(e.cfgPath); string(data) != config.Sample {
		t.Error("sample not written")
	}
}

func TestSampleMentionsDefaultModel(t *testing.T) {
	if !strings.Contains(config.Sample, llm.DefaultGeminiModel) {
		t.Errorf("sample config should mention %s", llm.DefaultGeminiModel)
	}
}

/* ---------------------------- unit helpers ---------------------------- */

func TestResolveAPIKeyPrecedence(t *testing.T) {
	type tc struct {
		name       string
		provider   string
		baseURL    string
		flagPass   string
		env        map[string]string
		cfgEnv     string
		cfgPass    string
		passOK     map[string]string
		want       string
		wantErr    bool
		wantLookup []string
	}
	tests := []tc{
		{name: "flag pass beats env", provider: "gemini", flagPass: "work/gemini", env: map[string]string{"GEMINI_API_KEY": "env"}, passOK: map[string]string{"work/gemini": "flagkey"}, want: "flagkey", wantLookup: []string{"work/gemini"}},
		{name: "flag pass failure is an error", provider: "gemini", flagPass: "missing", env: map[string]string{"GEMINI_API_KEY": "env"}, wantErr: true},
		{name: "env beats config pass", provider: "gemini", cfgPass: "gemini_api_key", env: map[string]string{"GEMINI_API_KEY": "env"}, passOK: map[string]string{"gemini_api_key": "pass"}, want: "env"},
		{name: "config pass as fallback", provider: "gemini", cfgPass: "gemini_api_key", passOK: map[string]string{"gemini_api_key": "pass"}, want: "pass", wantLookup: []string{"gemini_api_key"}},
		{name: "custom env var name", provider: "openai", cfgEnv: "OPENROUTER_KEY", baseURL: "https://openrouter.ai/api/v1", env: map[string]string{"OPENROUTER_KEY": "or", "OPENAI_API_KEY": "oa"}, want: "or"},
		{name: "openai default env", provider: "openai", env: map[string]string{"OPENAI_API_KEY": "oa", "GEMINI_API_KEY": "g"}, want: "oa"},
		{name: "legacy gemini pass skipped for openai", provider: "openai", baseURL: "http://localhost:11434/v1", cfgPass: "gemini_api_key", passOK: map[string]string{"gemini_api_key": "GEMINI-SECRET"}, want: ""},
		{name: "custom pass used for openai", provider: "openai", baseURL: "https://openrouter.ai/api/v1", cfgPass: "openrouter", passOK: map[string]string{"openrouter": "or-pass"}, want: "or-pass"},
		{name: "google alias uses legacy pass", provider: "google", cfgPass: "gemini_api_key", passOK: map[string]string{"gemini_api_key": "pass"}, want: "pass", wantLookup: []string{"gemini_api_key"}},
		{name: "Google alias uses legacy pass", provider: "Google", cfgPass: "gemini_api_key", passOK: map[string]string{"gemini_api_key": "pass"}, want: "pass", wantLookup: []string{"gemini_api_key"}},
		{name: "gemini nothing found errors", provider: "gemini", cfgPass: "gemini_api_key", wantErr: true},
		{name: "local server keyless ok", provider: "openai", baseURL: "http://localhost:1234/v1", cfgPass: "my/pass", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lookups []string
			a := &app{
				getenv:     func(k string) string { return tt.env[k] },
				passSecret: tt.flagPass,
				passLookup: func(n string) (string, error) {
					lookups = append(lookups, n)
					if k, ok := tt.passOK[n]; ok {
						return k, nil
					}
					return "", errors.New("nope")
				},
			}
			a.cfg.APIKeyEnv, a.cfg.PassSecret = tt.cfgEnv, tt.cfgPass
			got, err := a.resolveAPIKey(tt.provider, tt.baseURL, tt.flagPass != "")
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if got != tt.want {
				t.Errorf("key = %q, want %q", got, tt.want)
			}
			if tt.wantLookup != nil && strings.Join(lookups, ",") != strings.Join(tt.wantLookup, ",") {
				t.Errorf("lookups = %v", lookups)
			}
			if err != nil && strings.Contains(err.Error(), "GEMINI-SECRET") {
				t.Error("error leaks key")
			}
		})
	}
}

func TestLengths(t *testing.T) {
	var warned []string
	warn := func(s string) { warned = append(warned, s) }
	tests := []struct{ flag, cfg, want string }{
		{"", "medium", "medium"},
		{"SHORT", "medium", "short"},
		{"huge", "long", "long"}, // invalid flag falls back to config, not "medium"
		{"", "", "medium"},
		{"", "bogus", "medium"},
	}
	for _, tt := range tests {
		if got := commitLength(tt.flag, tt.cfg, warn); got != tt.want {
			t.Errorf("commitLength(%q,%q) = %q want %q", tt.flag, tt.cfg, got, tt.want)
		}
	}
	if len(warned) != 2 || !strings.Contains(warned[0], "using long") {
		t.Errorf("warnings = %v", warned)
	}
	if got := branchLength("", "medium", warn); got != "medium" {
		t.Errorf("branch length from config = %s", got)
	}
	if got := branchLength("", "", warn); got != "short" {
		t.Errorf("branch default = %s", got)
	}
	if got := branchLength("long", "short", warn); got != "long" {
		t.Errorf("branch flag = %s", got)
	}
}

func TestBuildInfoString(t *testing.T) {
	if s := (BuildInfo{Version: "v1.0.0", Commit: "abc1234", Date: "2026-11-27"}).String(); s != "v1.0.0 (abc1234, built 2026-11-27)" {
		t.Error(s)
	}
	if s := (BuildInfo{}).String(); s != "dev" {
		t.Error(s)
	}
}

/* --------------------------- regressions ---------------------------- */

func TestExitCodes(t *testing.T) {
	for err, want := range map[error]int{
		nil:                0,
		errors.New("boom"): 1,
		errAborted:         1,
		errInterrupted:     130,
		fmt.Errorf("wrapped: %w", errInterrupted): 130,
	} {
		if got := exitCode(err); got != want {
			t.Errorf("exitCode(%v) = %d, want %d", err, got, want)
		}
	}
}

func TestBranchCtrlCAtConfirmIsNonZero(t *testing.T) {
	e := newEnv(t, openAICfg, "slug")
	e.tty = true
	e.ui = &interruptPrompter{}
	_, stderr, err := e.run("branch", "x")
	if exitCode(err) != 130 || !strings.Contains(stderr, "Aborted") {
		t.Errorf("err=%v code=%d stderr=%s", err, exitCode(err), stderr)
	}
	if cur := strings.TrimSpace(gitIn(t, e.repo, "branch", "--show-current")); cur != "main" {
		t.Errorf("branch switched to %s", cur)
	}
}

type interruptPrompter struct{}

func (interruptPrompter) Confirm(string) (bool, error)            { return false, errInterrupted }
func (interruptPrompter) Choose(string, []string) (string, error) { return "", errInterrupted }

// labelPrompter records labels; promptui adds its own "?" in confirm mode.
type labelPrompter struct{ labels []string }

func (p *labelPrompter) Confirm(l string) (bool, error) {
	p.labels = append(p.labels, l)
	return true, nil
}
func (p *labelPrompter) Choose(l string, items []string) (string, error) {
	p.labels = append(p.labels, l)
	return items[0], nil
}

func TestConfirmLabelsHaveNoQuestionMark(t *testing.T) {
	e := newEnv(t, openAICfg, "msg", "slug")
	e.stage("a.txt", "a\n")
	e.tty = true
	ui := &labelPrompter{}
	e.ui = ui
	if _, _, err := e.run("commit", "-m", "x"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.run("branch", "x"); err != nil {
		t.Fatal(err)
	}
	if len(ui.labels) != 2 {
		t.Fatalf("labels = %q", ui.labels)
	}
	for _, l := range ui.labels {
		if strings.HasSuffix(l, "?") {
			t.Errorf("label %q ends in '?', promptui renders it as '??'", l)
		}
	}
}

// A 1.x config has no include_diff key: no code leaves the machine, and
// the user is told how to opt in.
func TestLegacyConfigDoesNotSendDiff(t *testing.T) {
	cfg := strings.Replace(openAICfg, "include_diff: true\n", "", 1)
	e := newEnv(t, cfg, "ok")
	e.stage("secret.env", "TOKEN=hunter2\n")
	_, stderr, err := e.run("commit", "-m", "add env", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.llm.prompts[0], "hunter2") || strings.Contains(e.llm.prompts[0], "<diff>") {
		t.Errorf("diff sent without opt-in:\n%s", e.llm.prompts[0])
	}
	if !strings.Contains(stderr, "include_diff") {
		t.Errorf("no opt-in hint: %s", stderr)
	}
	if data, _ := os.ReadFile(e.cfgPath); strings.Contains(string(data), "include_diff") {
		t.Error("config must not be rewritten behind the user's back")
	}
}

func TestSaveSkipsInvalidLength(t *testing.T) {
	e := newEnv(t, openAICfg, "ok", "slug")
	e.stage("a.txt", "a\n")
	_, stderr, err := e.run("commit", "--dry-run", "-m", "x", "-l", "huge", "-M", "grumpy", "-S")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.run("branch", "--dry-run", "-l", "enormous", "-S", "x"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load(e.cfgPath)
	if cfg.DefaultLength != "medium" || cfg.BranchLength != "short" || cfg.DefaultMood != "grumpy" {
		t.Errorf("cfg = %+v\nstderr=%s", cfg, stderr)
	}
	data, _ := os.ReadFile(e.cfgPath)
	if strings.Contains(string(data), "huge") || strings.Contains(string(data), "enormous") {
		t.Errorf("invalid length saved:\n%s", data)
	}
}

// -s random -S must save what -s random does at runtime: the whole catalog,
// not the configured group.
func TestSaveStyleRandomClearsGroup(t *testing.T) {
	cfg := openAICfg + "default_group: my_buddies\nbranch_persona_group: my_buddies\n"
	e := newEnv(t, cfg, "ok", "slug", "ok2")
	e.stage("a.txt", "a\n")
	if _, _, err := e.run("commit", "--dry-run", "-m", "x", "-s", "random", "-S"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.run("branch", "--dry-run", "-s", "random", "-S", "x"); err != nil {
		t.Fatal(err)
	}
	c, _ := config.Load(e.cfgPath)
	if c.DefaultCharacter != "random" || c.DefaultGroup != "" || c.BranchPersona != "random" || c.BranchPersonaGroup != "" {
		t.Errorf("cfg = %+v", c)
	}
	// With -g as well, the group wins at runtime, so it is what gets saved.
	if _, _, err := e.run("commit", "--dry-run", "-m", "x", "-s", "random", "-g", "cartoons", "-S"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(e.cfgPath); c.DefaultGroup != "cartoons" {
		t.Errorf("group = %q", c.DefaultGroup)
	}
}

func TestBranchAvoidsRefDirectoryConflict(t *testing.T) {
	e := newEnv(t, openAICfg, "fix")
	gitIn(t, e.repo, "branch", "fix/thing")
	if _, stderr, err := e.run("branch", "-y", "fix"); err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if cur := strings.TrimSpace(gitIn(t, e.repo, "branch", "--show-current")); cur != "fix-2" {
		t.Errorf("branch = %s", cur)
	}
}

func TestCompletionAndHelpLeaveConfigAlone(t *testing.T) {
	e := newEnv(t, openAICfg)
	for _, args := range [][]string{{"completion", "bash"}, {"help"}, {"help", "commit"}} {
		e.cfgPath = filepath.Join(t.TempDir(), "new.yaml")
		out, stderr, err := e.run(args...)
		if err != nil || out == "" {
			t.Errorf("%v: err=%v stderr=%s", args, err, stderr)
		}
		if _, err := os.Stat(e.cfgPath); err == nil {
			t.Errorf("%v created a config", args)
		}
	}
	e.cfgPath = filepath.Join(t.TempDir(), "bad.yaml")
	os.WriteFile(e.cfgPath, []byte("default_mood: [oops\n"), 0o644)
	if out, _, err := e.run("completion", "bash"); err != nil || !strings.Contains(out, "gitr") {
		t.Errorf("broken config broke completion: %v", err)
	}
}

// When a hook rejects the commit, the approved message is printed and saved.
func TestCommitHookFailureRescuesMessage(t *testing.T) {
	e := newEnv(t, openAICfg, "Fixed, the login is.")
	hook := filepath.Join(e.repo, ".git", "hooks", "pre-commit")
	os.WriteFile(hook, []byte("#!/bin/sh\necho 'lint: tabs found' >&2\nexit 1\n"), 0o755)
	e.stage("a.txt", "a\n")
	_, stderr, err := e.run("commit", "-m", "x", "-y")
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(stderr, "lint: tabs found") || !strings.Contains(stderr, "Fixed, the login is.") {
		t.Errorf("stderr = %s", stderr)
	}
	saved, rerr := os.ReadFile(filepath.Join(e.repo, ".git", "GITR_MSG"))
	if rerr != nil || strings.TrimSpace(string(saved)) != "Fixed, the login is." {
		t.Errorf("saved = %q err=%v", saved, rerr)
	}
}

func TestCommitHookWarningShownOnSuccess(t *testing.T) {
	e := newEnv(t, openAICfg, "ok")
	hook := filepath.Join(e.repo, ".git", "hooks", "pre-commit")
	os.WriteFile(hook, []byte("#!/bin/sh\necho 'WARNING: secret-looking string' >&2\n"), 0o755)
	e.stage("a.txt", "a\n")
	out, stderr, err := e.run("commit", "-m", "x", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "WARNING: secret-looking string") || !strings.Contains(out, "Git commit successful") {
		t.Errorf("stdout=%s stderr=%s", out, stderr)
	}
}
