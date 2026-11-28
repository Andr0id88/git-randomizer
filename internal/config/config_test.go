package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSampleMatchesDefaults(t *testing.T) {
	got := Config{}
	if err := Parse([]byte(Sample), &got); err != nil {
		t.Fatalf("sample does not parse: %v", err)
	}
	want := Defaults()
	// The sample spells out empty collections; normalise for comparison.
	got.CustomGroups, got.ExtraPersonas, got.ExtraMoods = nil, nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sample and Defaults() disagree:\n got  %+v\n want %+v", got, want)
	}
}

func TestLoadOrCreateCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "git-randomizer.yaml")
	cfg, created, err := LoadOrCreate(path)
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if !reflect.DeepEqual(cfg.Provider, "gemini") || !cfg.Confirm {
		t.Errorf("unexpected cfg %+v", cfg)
	}
	data, _ := os.ReadFile(path)
	if string(data) != Sample {
		t.Error("created file is not the sample")
	}
	// Second call loads, does not recreate.
	if _, created, err := LoadOrCreate(path); err != nil || created {
		t.Errorf("second call: created=%v err=%v", created, err)
	}
}

func TestBrokenConfigIsNeverOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "git-randomizer.yaml")
	broken := "default_mood: [unclosed\nconfirm: true\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	_, created, err := LoadOrCreate(path)
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("want *ParseError, got %v", err)
	}
	if created {
		t.Error("must not report creation")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error should name the file: %v", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != broken {
		t.Errorf("broken file was modified: %q", data)
	}
}

func TestWrongTypeIsParseError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, []byte("confirm: maybe\n"), 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("want error for non-bool confirm")
	}
}

func TestCreateDefaultRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, []byte("mine: true\n"), 0o644)
	err := CreateDefault(path)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("want ErrExist, got %v", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "mine: true\n" {
		t.Error("existing file clobbered")
	}
}

func TestLoadPartialFileKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, []byte("default_mood: sassy\ncustom_groups:\n  pals: [bob, alice]\n"), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultMood != "sassy" || cfg.DefaultLength != "medium" || !cfg.TaglineEnabled || cfg.DiffMaxBytes != 8000 {
		t.Errorf("unexpected merge: %+v", cfg)
	}
	if len(cfg.CustomGroups["pals"]) != 2 {
		t.Errorf("custom groups: %v", cfg.CustomGroups)
	}
}

func TestEmptyFileIsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, nil, 0o644)
	cfg, err := Load(path)
	want := Defaults()
	want.IncludeDiff, want.IncludeDiffUnset = false, true // no include_diff key: opt-in
	if err != nil || !reflect.DeepEqual(cfg, want) {
		t.Errorf("cfg=%+v err=%v", cfg, err)
	}
}

// A 1.x config has no include_diff key. Upgrading must not silently start
// sending staged code to the LLM.
func TestLegacyConfigWithoutIncludeDiffKeepsDiffOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, []byte("default_character: random\ndefault_mood: playful\npass_secret: \"gemini_api_key\"\n"), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IncludeDiff || !cfg.IncludeDiffUnset {
		t.Errorf("legacy config: IncludeDiff=%v Unset=%v, want false/true", cfg.IncludeDiff, cfg.IncludeDiffUnset)
	}
	for _, v := range []string{"true", "false"} {
		os.WriteFile(path, []byte("include_diff: "+v+"\n"), 0o644)
		cfg, err := Load(path)
		if err != nil || cfg.IncludeDiffUnset || cfg.IncludeDiff != (v == "true") {
			t.Errorf("include_diff: %s -> %+v err=%v", v, cfg, err)
		}
	}
	// A fresh sample config opts in explicitly.
	fresh := filepath.Join(t.TempDir(), "fresh.yaml")
	if cfg, _, err := LoadOrCreate(fresh); err != nil || !cfg.IncludeDiff || cfg.IncludeDiffUnset {
		t.Errorf("fresh sample: %+v err=%v", cfg, err)
	}
}

// --save must write through a symlinked config (e.g. into a dotfiles repo)
// instead of replacing the link with a plain file.
func TestSaveFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "gitr.yaml")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("default_mood: playful # keep me\n"), 0o600)
	link := filepath.Join(dir, "cfg", "git-randomizer.yaml")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if err := Save(link, map[string]any{"default_mood": "grumpy"}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(link)
	if err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced by a plain file (mode %v, err %v)", st.Mode(), err)
	}
	data, _ := os.ReadFile(target)
	if !strings.Contains(string(data), "default_mood: grumpy") || !strings.Contains(string(data), "# keep me") {
		t.Errorf("target not updated:\n%s", data)
	}
	if st, _ := os.Stat(target); st.Mode().Perm() != 0o600 {
		t.Errorf("target mode = %v", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestDefaultPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got := DefaultPath(); got != filepath.Join("/xdg", "git-randomizer", "git-randomizer.yaml") {
		t.Errorf("got %s", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/someone")
	if got := DefaultPath(); got != "/home/someone/.config/git-randomizer/git-randomizer.yaml" {
		t.Errorf("got %s", got)
	}
}

func TestSavePreservesCommentsAndUnrelatedKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	if err := CreateDefault(path); err != nil {
		t.Fatal(err)
	}
	err := Save(path, map[string]any{
		"default_character": "donald trump",
		"default_mood":      "random",
		"confirm":           false,
		"model":             "gemini-x",
		"default_group":     "yes", // must be quoted to stay a string
		"brand_new_key":     "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	for _, want := range []string{
		`default_character: donald trump # persona, e.g. "yoda" or "donald trump"`,
		"default_mood: random        # 'playful', 'sarcastic', or 'random'",
		"confirm: false              # true = ask before committing",
		"# --- Branch-name generator",
		"#  my_buddies:",
		"brand_new_key: hello\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("saved file missing %q:\n%s", want, text)
		}
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultCharacter != "donald trump" || cfg.DefaultMood != "random" || cfg.Confirm ||
		cfg.Model != "gemini-x" || cfg.DefaultGroup != "yes" {
		t.Errorf("values not saved: %+v", cfg)
	}
	// Untouched keys stay as they were.
	if cfg.TaglinePersona != "yoda" || cfg.BranchLength != "short" || cfg.PassSecret != LegacyPassSecret {
		t.Errorf("unrelated keys changed: %+v", cfg)
	}
}

func TestSaveHandlesHashInsideQuotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	os.WriteFile(path, []byte("tagline_persona: \"c# wizard\" # who\nother: 1\n"), 0o600)
	if err := Save(path, map[string]any{"tagline_persona": "bob"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "tagline_persona: bob         # who\nother: 1\n" {
		t.Errorf("got %q", data)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Errorf("mode changed to %v", st.Mode().Perm())
	}
}

func TestSaveCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "c.yaml")
	if err := Save(path, map[string]any{"branch_length": "medium"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.BranchLength != "medium" {
		t.Errorf("cfg=%+v err=%v", cfg, err)
	}
}
