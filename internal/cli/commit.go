package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Andr0id88/git-randomizer/v2/internal/git"
	"github.com/Andr0id88/git-randomizer/v2/internal/llm"
	"github.com/Andr0id88/git-randomizer/v2/internal/prompt"
	"github.com/Andr0id88/git-randomizer/v2/internal/styles"
	"github.com/spf13/cobra"
)

type commitOpts struct {
	message   string
	style     string
	random    bool
	group     string
	mood      string
	length    string
	yes       bool
	save      bool
	tagline   string
	noTagline bool
	noDiff    bool
	dryRun    bool
}

func (a *app) commitCmd() *cobra.Command {
	o := &commitOpts{}
	cmd := &cobra.Command{
		Use:   "commit",
		Short: "Generate & apply a stylised git commit message",
		Long: "Rewrites your commit message in character. By default the persona also reads the\n" +
			"staged diff (trimmed), so you can even leave the message empty and let it describe\n" +
			"the change. Use --no-diff to keep your code to yourself.",
		Example: "  gitr commit\n" +
			"  gitr commit -s yoda -m \"fix login bug\"\n" +
			"  gitr commit -g trailer_park_boys -y -m \"\"   # empty message: persona reads the diff\n" +
			"  gitr commit --dry-run -s \"jim lahey\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if done, err := a.handleListFlags(); done {
				return err
			}
			err := a.runCommit(cmd, o)
			if isAbort(err) {
				fmt.Fprintln(a.errOut, "🚫 Aborted.")
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVarP(&o.message, "message", "m", "", "your commit message (skips the prompt; \"\" = let the persona read the diff)")
	f.StringVarP(&o.style, "style", "s", "", "persona style or 'random'")
	f.BoolVarP(&o.random, "random", "r", false, "fully random persona")
	f.StringVarP(&o.group, "group", "g", "", "random persona from this group")
	f.StringVarP(&o.mood, "mood", "M", "", "mood or 'random'")
	f.StringVarP(&o.length, "length", "l", "", "short | medium | long")
	f.BoolVarP(&o.yes, "yes", "y", false, "skip confirmation prompt")
	f.BoolVarP(&o.save, "save", "S", false, "save the flags you passed as config defaults")
	f.StringVarP(&o.tagline, "tagline-style", "t", "", "persona for success tagline (or 'random')")
	f.BoolVarP(&o.noTagline, "no-tagline", "T", false, "suppress success tagline")
	f.BoolVar(&o.noDiff, "no-diff", false, "don't send the staged diff to the model (config: include_diff)")
	f.BoolVar(&o.dryRun, "dry-run", false, "print the message, don't commit")
	return cmd
}

// commitLength: a valid flag wins, then a valid config value, then medium.
func commitLength(flag, cfg string, warn func(string)) string {
	flag, cfg = strings.ToLower(strings.TrimSpace(flag)), strings.ToLower(strings.TrimSpace(cfg))
	fallback := "medium"
	if prompt.ValidCommitLength(cfg) {
		fallback = cfg
	} else if cfg != "" {
		warn(fmt.Sprintf("⚠️  invalid default_length %q in config; using %s", cfg, fallback))
	}
	if flag == "" {
		return fallback
	}
	if prompt.ValidCommitLength(flag) {
		return flag
	}
	warn(fmt.Sprintf("⚠️  invalid length %q (want short | medium | long); using %s", flag, fallback))
	return fallback
}

func (a *app) warn(s string) { fmt.Fprintln(a.errOut, s) }

func (a *app) runCommit(cmd *cobra.Command, o *commitOpts) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if !git.IsInsideWorkTree(ctx, "") {
		return errors.New("not inside a git repository")
	}
	staged, err := git.HasStagedChanges(ctx, "")
	if err != nil {
		return err
	}
	if !staged && !o.dryRun {
		return errors.New("nothing staged to commit. `git add` something first, even Yoda needs material")
	}

	personas, err := a.cat.ResolvePersona(styles.PersonaOptions{
		Style: o.style, Random: o.random, Group: o.group,
		ConfigPersona: a.cfg.DefaultCharacter, ConfigGroup: a.cfg.DefaultGroup,
	})
	if err != nil {
		return err
	}
	moods := a.cat.ResolveMood(o.mood, a.cfg.DefaultMood)
	length := commitLength(o.length, a.cfg.DefaultLength, a.warn)
	useDiff := a.cfg.IncludeDiff && !o.noDiff && staged
	if a.cfg.IncludeDiffUnset && !o.noDiff {
		// A config from before diff-aware commits: stay in privacy mode, but
		// say how to opt in (and how to make this note go away).
		fmt.Fprintf(a.errOut, "ℹ️  include_diff is not set in %s, so the persona only sees your message.\n"+
			"   Add 'include_diff: true' to let it read the staged diff (or 'include_diff: false' to hush this note).\n", a.cfgPath)
	}
	needConfirm := !o.yes && !o.dryRun && a.cfg.Confirm

	// Fail fast on things that don't need the network.
	if needConfirm && !a.stdinIsTTY() {
		return errors.New("stdin is not a terminal, so I can't ask for confirmation: add -y (or --dry-run)")
	}

	// Resolve the key before asking for a message, so a missing key
	// doesn't eat what you just typed.
	prov, err := a.newProvider(cmd)
	if err != nil {
		return err
	}

	msg := o.message
	if !cmd.Flags().Changed("message") {
		label := "💬 Enter your commit message: "
		if useDiff {
			label = "💬 Commit message (Enter = persona reads the diff): "
		}
		if msg, err = a.readLine(label); err != nil {
			return err
		}
	}
	msg = strings.TrimSpace(msg)

	diff := ""
	if useDiff {
		d, stat, err := git.StagedDiff(ctx, "")
		if err != nil {
			return err
		}
		diff = prompt.TrimDiff(d, stat, a.cfg.DiffMaxBytes)
	}
	if msg == "" && diff == "" {
		return errors.New("nothing for the persona to riff on: give a message (-m) or let it read the diff (drop --no-diff)")
	}

	persona, mood := personas.Next(), moods.Next()
	var final string
	for {
		fmt.Fprintf(a.errOut, "🧠 Summoning %s (%s, %s) via %s...\n", styles.DisplayName(persona), mood, length, prov.Name())
		raw, err := generate(ctx, prov, prompt.System, prompt.Commit(prompt.CommitInput{
			Persona: persona, Mood: mood, Length: length, Message: msg, Diff: diff,
		}))
		if err != nil {
			return err
		}
		gen := prompt.CleanCommit(raw, length)
		if gen == "" {
			return errors.New("the model answered with nothing usable; try again or pick another persona")
		}
		if o.dryRun {
			fmt.Fprintln(a.out, gen)
			return a.maybeSave(cmd, o.save, a.commitSaveMapping(o))
		}
		if !needConfirm {
			final = gen
			break
		}

		fmt.Fprintf(a.out, "\n🧠 Generated commit message (%s, %s, %s):\n\n\"%s\"\n\n", persona, mood, length, gen)
		ok, err := a.ui.Confirm("✅ Use this message")
		if err != nil {
			return err
		}
		if ok {
			final = gen
			break
		}
		items := []string{"Generate another"}
		if msg != "" {
			items = append(items, "Use my original")
		}
		items = append(items, "Cancel")
		choice, err := a.ui.Choose("❓ What next?", items)
		if err != nil {
			return err
		}
		switch choice {
		case "Generate another":
			if personas.Rerolls() {
				persona = personas.Next()
			}
			if moods.Rerolls() {
				mood = moods.Next()
			}
			continue
		case "Use my original":
			final = msg
		default:
			return errAborted
		}
		break
	}

	if err := git.Commit(ctx, "", final, a.out, a.errOut); err != nil {
		a.rescueMessage(ctx, final)
		return err
	}
	fmt.Fprintln(a.out, "🎉 Git commit successful!")

	if !o.noTagline && a.cfg.TaglineEnabled {
		a.tagline(ctx, prov, o.tagline)
	}
	return a.maybeSave(cmd, o.save, a.commitSaveMapping(o))
}

// rescueMessage keeps a generated message alive when git refuses the
// commit (a hook said no, say), so fixing the lint error doesn't mean
// paying for a new generation.
func (a *app) rescueMessage(ctx context.Context, msg string) {
	fmt.Fprintf(a.errOut, "\n💾 Your message survived the crash:\n\n%s\n\n", msg)
	p, err := git.GitPath(ctx, "", "GITR_MSG")
	if err != nil {
		return
	}
	if err := os.WriteFile(p, []byte(msg+"\n"), 0o644); err != nil {
		return
	}
	fmt.Fprintf(a.errOut, "   Saved to %s. Once git is happy again:\n   git commit -F %s\n", p, shellQuote(p))
}

// shellQuote quotes s for a POSIX shell when it needs it.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r == '/' || r == '.' || r == '-' || r == '_' || r == ':' || r == '\\' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// tagline prints the celebratory one-liner. It is pure decoration, so any
// failure is a one-line shrug, never an error.
func (a *app) tagline(ctx context.Context, prov llm.Provider, flag string) {
	persona := pick(flag, a.cfg.TaglinePersona)
	if persona == "" || strings.EqualFold(persona, "random") {
		persona = a.cat.RandomPersona()
	}
	raw, err := generate(ctx, prov, prompt.System, prompt.Tagline(persona))
	line := prompt.CleanLine(raw)
	if err != nil || line == "" {
		fmt.Fprintf(a.errOut, "🤐 %s is speechless today (tagline skipped)\n", styles.DisplayName(persona))
		return
	}
	fmt.Fprintf(a.out, "%s says: %s\n", styles.DisplayName(persona), line)
}

func (a *app) maybeSave(cmd *cobra.Command, save bool, mapping map[string]func() map[string]any) error {
	if !save {
		return nil
	}
	return a.saveFlags(cmd, mapping)
}

func (a *app) commitSaveMapping(o *commitOpts) map[string]func() map[string]any {
	m := a.sharedSaveMapping()
	kv := func(k string, v any) func() map[string]any {
		return func() map[string]any { return map[string]any{k: v} }
	}
	m["style"] = func() map[string]any {
		out := map[string]any{"default_character": o.style}
		// At runtime `-s random` means the whole catalog, beating the config
		// group; keep that true on later runs unless -g was given too.
		if strings.EqualFold(strings.TrimSpace(o.style), "random") && o.group == "" {
			out["default_group"] = ""
		}
		return out
	}
	m["random"] = func() map[string]any {
		if o.random {
			return map[string]any{"default_character": "random", "default_group": ""}
		}
		return nil
	}
	m["group"] = func() map[string]any {
		out := map[string]any{"default_group": o.group}
		if o.style == "" { // a fixed default_character would shadow the group
			out["default_character"] = "random"
		}
		return out
	}
	m["mood"] = kv("default_mood", o.mood)
	m["length"] = validLength(a, "default_length", o.length, prompt.ValidCommitLength)
	m["tagline-style"] = kv("tagline_persona", o.tagline)
	m["no-tagline"] = kv("tagline_enabled", !o.noTagline)
	m["no-diff"] = kv("include_diff", !o.noDiff)
	return m
}

// validLength saves a --length only if it is valid; an invalid one was
// already warned about and replaced at runtime, and saving it would make
// every later run warn about the config instead.
func validLength(a *app, key, flag string, valid func(string) bool) func() map[string]any {
	return func() map[string]any {
		l := strings.ToLower(strings.TrimSpace(flag))
		if !valid(l) {
			a.warn(fmt.Sprintf("⚠️  not saving invalid length %q", flag))
			return nil
		}
		return map[string]any{key: l}
	}
}
