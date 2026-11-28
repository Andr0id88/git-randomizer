// Package config loads, creates and updates the gitr YAML config file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"go.yaml.in/yaml/v3"
)

// Config mirrors the YAML file. Missing keys keep the values from Defaults.
type Config struct {
	// Commit defaults
	DefaultCharacter string `yaml:"default_character"`
	DefaultGroup     string `yaml:"default_group"`
	DefaultMood      string `yaml:"default_mood"`
	DefaultLength    string `yaml:"default_length"`
	Confirm          bool   `yaml:"confirm"`
	IncludeDiff      bool   `yaml:"include_diff"`
	DiffMaxBytes     int    `yaml:"diff_max_bytes"`

	// LLM provider
	Provider  string `yaml:"provider"`
	Model     string `yaml:"model"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`

	// API key storage
	PassSecret string `yaml:"pass_secret"`

	// Success tagline
	TaglineEnabled bool   `yaml:"tagline_enabled"`
	TaglinePersona string `yaml:"tagline_persona"`

	// Branch-name generator
	BranchPersona      string `yaml:"branch_persona"`
	BranchPersonaGroup string `yaml:"branch_persona_group"`
	BranchMood         string `yaml:"branch_mood"`
	BranchLength       string `yaml:"branch_length"`

	// Bring your own cast
	CustomGroups  map[string][]string `yaml:"custom_groups"`
	ExtraPersonas []string            `yaml:"extra_personas"`
	ExtraMoods    []string            `yaml:"extra_moods"`

	// IncludeDiffUnset is true when the file exists but has no include_diff
	// key, i.e. it predates diff-aware commits. Such configs get
	// IncludeDiff=false, so upgrading never starts shipping code to the
	// LLM without the user opting in.
	IncludeDiffUnset bool `yaml:"-"`
}

// LegacyPassSecret is the pass entry name the sample config has always
// shipped with. It is assumed to hold a Gemini key.
const LegacyPassSecret = "gemini_api_key"

// Defaults returns the built-in defaults, used for keys the file omits.
func Defaults() Config {
	return Config{
		DefaultCharacter: "random",
		DefaultMood:      "playful",
		DefaultLength:    "medium",
		Confirm:          true,
		IncludeDiff:      true,
		DiffMaxBytes:     8000,
		Provider:         "gemini",
		PassSecret:       LegacyPassSecret,
		TaglineEnabled:   true,
		TaglinePersona:   "yoda",
		BranchPersona:    "random",
		BranchLength:     "short",
	}
}

// DefaultPath is $XDG_CONFIG_HOME/git-randomizer/git-randomizer.yaml, falling
// back to ~/.config/git-randomizer/git-randomizer.yaml. On Windows the
// platform config dir (%AppData%) is used instead of ~/.config. macOS keeps
// ~/.config on purpose, since that is where the file has always lived.
func DefaultPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" && runtime.GOOS == "windows" {
		base, _ = os.UserConfigDir()
	}
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "git-randomizer", "git-randomizer.yaml")
}

// ErrNotExist is returned by Load when the file is missing.
var ErrNotExist = fs.ErrNotExist

// ParseError means the file exists but is not valid gitr YAML.
type ParseError struct {
	Path string
	Err  error
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("config file %s is broken: %v\n   Fix it, or move it away and gitr will write a fresh one", e.Path, e.Err)
}

func (e *ParseError) Unwrap() error { return e.Err }

// Load reads path on top of Defaults. A missing file yields an error that
// matches errors.Is(err, ErrNotExist); a malformed one yields *ParseError.
// A file without an include_diff key (written by gitr 1.x, or by hand)
// gets IncludeDiff=false and IncludeDiffUnset=true: sending staged code to
// the model is opt-in for configs that never heard of it.
// Load never writes anything.
func Load(path string) (Config, error) {
	cfg := Defaults()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := Parse(data, &cfg); err != nil {
		return Defaults(), &ParseError{Path: path, Err: err}
	}
	var keys map[string]any
	if err := yaml.Unmarshal(data, &keys); err != nil {
		return Defaults(), &ParseError{Path: path, Err: err}
	}
	if _, ok := keys["include_diff"]; !ok {
		cfg.IncludeDiff = false
		cfg.IncludeDiffUnset = true
	}
	return cfg, nil
}

// Parse decodes YAML into cfg, leaving fields absent from data untouched.
func Parse(data []byte, cfg *Config) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// CreateDefault writes the commented sample config. It refuses to overwrite
// an existing file (the error then matches errors.Is(err, fs.ErrExist)).
func CreateDefault(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(Sample); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// LoadOrCreate loads path, writing the sample first when the file does not
// exist yet. created reports whether that happened. A broken file is never
// touched; its *ParseError is returned.
func LoadOrCreate(path string) (cfg Config, created bool, err error) {
	cfg, err = Load(path)
	if !errors.Is(err, ErrNotExist) {
		return cfg, false, err
	}
	if err := CreateDefault(path); err != nil && !errors.Is(err, fs.ErrExist) {
		return Defaults(), false, fmt.Errorf("could not create default config: %w", err)
	} else if err == nil {
		created = true
	}
	cfg, err = Load(path)
	return cfg, created, err
}
