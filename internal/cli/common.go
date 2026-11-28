package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/Andr0id88/git-randomizer/v2/internal/config"
	"github.com/Andr0id88/git-randomizer/v2/internal/llm"
	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

/* ------------------------------ API key ------------------------------ */

// resolveAPIKey finds the API key. First match wins:
//
//  1. --pass-secret <entry> on the command line: `pass show <entry>`.
//     Asking explicitly means a failure is an error, not a shrug.
//  2. The environment variable named by api_key_env in the config, or the
//     provider default (GEMINI_API_KEY for gemini, OPENAI_API_KEY for openai).
//  3. pass_secret from the config file. The sample's legacy default
//     ("gemini_api_key") is only consulted for the gemini provider, so a
//     Gemini key is never shipped off to some other endpoint by accident.
//
// Local openai-compatible servers (any custom base_url) may run keyless; in
// that case finding nothing is fine and "" is returned.
func (a *app) resolveAPIKey(provider, baseURL string, flagPassSet bool) (string, error) {
	if flagPassSet {
		k, err := a.passLookup(a.passSecret)
		if err != nil {
			return "", fmt.Errorf("could not read API key from pass entry %q: %w", a.passSecret, err)
		}
		return k, nil
	}

	envName := strings.TrimSpace(a.cfg.APIKeyEnv)
	if envName == "" {
		envName = llm.DefaultKeyEnv(provider)
	}
	if k := strings.TrimSpace(a.getenv(envName)); k != "" {
		return k, nil
	}

	required := llm.KeyRequired(provider, baseURL)
	ps := strings.TrimSpace(a.cfg.PassSecret)
	isGemini := llm.IsGemini(provider) // "google" counts too, like in llm.New
	if ps != "" && (isGemini || ps != config.LegacyPassSecret) {
		k, err := a.passLookup(ps)
		if err == nil {
			return k, nil
		}
		if required {
			return "", fmt.Errorf("no API key: $%s is empty and pass entry %q failed (%v)", envName, ps, err)
		}
	}
	if required {
		return "", fmt.Errorf("no API key: set $%s, use --pass-secret, or set pass_secret in %s", envName, a.cfgPath)
	}
	return "", nil
}

func passShow(name string) (string, error) {
	out, err := exec.Command("pass", "show", name).Output()
	if err != nil {
		return "", err
	}
	// First line only: pass entries often carry metadata below the secret.
	k := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if k == "" {
		return "", errors.New("entry is empty")
	}
	return k, nil
}

// newProvider builds the LLM client from flags > config.
func (a *app) newProvider(cmd *cobra.Command) (llm.Provider, error) {
	provider := pick(a.provider, a.cfg.Provider)
	model := pick(a.model, a.cfg.Model)
	baseURL := pick(a.baseURL, a.cfg.BaseURL)
	key, err := a.resolveAPIKey(provider, baseURL, cmd.Flags().Changed("pass-secret"))
	if err != nil {
		return nil, err
	}
	return llm.New(llm.Options{Provider: provider, Model: model, BaseURL: baseURL, APIKey: key})
}

func pick(flag, cfg string) string {
	if strings.TrimSpace(flag) != "" {
		return strings.TrimSpace(flag)
	}
	return strings.TrimSpace(cfg)
}

/* ------------------------------ input ------------------------------ */

// stdinIsTerminal uses a real isatty check: a ModeCharDevice test would
// also accept </dev/null, which is a character device but not a human.
func stdinIsTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// errAborted means the user bailed out (Cancel, Ctrl-D). errInterrupted is
// Ctrl-C inside a prompt. Neither prints an error, but both exit non-zero
// (1 and 130, like a shell), so `gitr branch && git push` stops right there.
var (
	errAborted     = errors.New("aborted")
	errInterrupted = errors.New("interrupted")
)

// exitCode maps an error from a command to the process exit status.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errInterrupted):
		return 130
	default:
		return 1
	}
}

// isAbort reports whether err is the user bailing out rather than a failure.
func isAbort(err error) bool { return errors.Is(err, errAborted) || errors.Is(err, errInterrupted) }

// readLine prompts on a terminal, or slurps piped stdin otherwise.
func (a *app) readLine(label string) (string, error) {
	if !a.stdinIsTTY() {
		b, err := io.ReadAll(io.LimitReader(a.in, 64<<10))
		return strings.TrimSpace(string(b)), err
	}
	fmt.Fprint(a.errOut, label)
	s, err := bufio.NewReader(a.in).ReadString('\n')
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(a.errOut)
		return "", errAborted
	}
	return strings.TrimSpace(s), err
}

/* ------------------------------ prompts ------------------------------ */

// prompter is the interactive part, swapped out in tests.
type prompter interface {
	// Confirm asks a yes/no question defaulting to yes.
	Confirm(label string) (yes bool, err error)
	// Choose shows a menu and returns the chosen item.
	Choose(label string, items []string) (string, error)
}

type promptuiPrompter struct{}

// dropTypeAhead throws away input queued while the model was thinking: a
// second Enter would otherwise accept the default "Y" unseen, and the rest
// of a pasted multi-line message would answer the menu.
func dropTypeAhead() {
	if stdinIsTerminal() {
		_ = flushInput(int(os.Stdin.Fd()))
	}
}

// Confirm asks label as a yes/no question. promptui appends the "?" itself,
// so labels must not end in one.
func (promptuiPrompter) Confirm(label string) (bool, error) {
	dropTypeAhead()
	p := promptui.Prompt{Label: label, IsConfirm: true, Default: "Y"}
	ans, err := p.Run()
	switch {
	case errors.Is(err, promptui.ErrInterrupt):
		return false, errInterrupted
	case errors.Is(err, promptui.ErrEOF):
		return false, errAborted
	case errors.Is(err, promptui.ErrAbort):
		return false, nil
	case err != nil:
		return false, err
	}
	return ans == "" || strings.EqualFold(ans, "y"), nil
}

func (promptuiPrompter) Choose(label string, items []string) (string, error) {
	dropTypeAhead()
	s := promptui.Select{
		Label: label,
		Items: items,
		// The menu collapses to one line that keeps the answer in the
		// scrollback ("❓ What next? Generate another"), so a re-roll
		// doesn't look like the same question answered twice.
		Templates: &promptui.SelectTemplates{
			Label:    "{{ . }}",
			Active:   "❯ {{ . | cyan }}",
			Inactive: "  {{ . }}",
			Selected: label + " {{ . | cyan }}",
		},
	}
	_, item, err := s.Run()
	if errors.Is(err, promptui.ErrInterrupt) {
		return "", errInterrupted
	}
	if errors.Is(err, promptui.ErrEOF) {
		return "", errAborted
	}
	return item, err
}

/* ------------------------------ misc ------------------------------ */

func generate(ctx context.Context, p llm.Provider, system, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, llm.DefaultTimeout)
	defer cancel()
	return p.Generate(ctx, system, prompt)
}

// saveFlags persists every explicitly set flag that has a config twin.
// mapping: flag name -> func returning the config key/value pairs; a func
// may return nil to skip a value it rejects (an invalid --length, say).
// One-shot flags (-m, -y, --dry-run, --config, list flags) are deliberately
// not saved: a single `gitr branch -y -S` must not silently switch off
// confirmation for every future commit. Set confirm: false by hand for that.
func (a *app) saveFlags(cmd *cobra.Command, mapping map[string]func() map[string]any) error {
	values := map[string]any{}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if fn, ok := mapping[f.Name]; ok {
			for k, v := range fn() {
				values[k] = v
			}
		}
	})
	if len(values) == 0 {
		fmt.Fprintln(a.errOut, "💾 --save: no savable flags given, config unchanged")
		return nil
	}
	if err := config.Save(a.cfgPath, values); err != nil {
		return fmt.Errorf("could not save defaults: %w", err)
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(a.errOut, "💾 Saved new defaults to %s: %s\n", a.cfgPath, strings.Join(keys, ", "))
	return nil
}

// sharedSaveMapping covers the persistent flags.
func (a *app) sharedSaveMapping() map[string]func() map[string]any {
	return map[string]func() map[string]any{
		"provider":    func() map[string]any { return map[string]any{"provider": a.provider} },
		"model":       func() map[string]any { return map[string]any{"model": a.model} },
		"base-url":    func() map[string]any { return map[string]any{"base_url": a.baseURL} },
		"pass-secret": func() map[string]any { return map[string]any{"pass_secret": a.passSecret} },
	}
}
