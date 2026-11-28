package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Andr0id88/git-randomizer/v2/internal/git"
	"github.com/Andr0id88/git-randomizer/v2/internal/prompt"
	"github.com/Andr0id88/git-randomizer/v2/internal/styles"
	"github.com/spf13/cobra"
)

type branchOpts struct {
	style  string
	random bool
	group  string
	mood   string
	length string
	yes    bool
	save   bool
	dryRun bool
}

func (a *app) branchCmd() *cobra.Command {
	o := &branchOpts{}
	cmd := &cobra.Command{
		Use:   "branch [description...]",
		Short: "Generate a punny branch name in character and check it out",
		Example: "  gitr branch\n" +
			"  gitr branch add login page\n" +
			"  gitr branch -s \"jim lahey\" -y \"fix the flaky tests\"\n" +
			"  gitr branch --dry-run -g supervillains world domination",
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := a.handleListFlags(); done {
				return err
			}
			err := a.runBranch(cmd, o, args)
			if isAbort(err) {
				fmt.Fprintln(a.errOut, "🚫 Aborted.")
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVarP(&o.style, "style", "s", "", "persona (or 'random')")
	f.BoolVarP(&o.random, "random", "r", false, "fully random persona")
	f.StringVarP(&o.group, "group", "g", "", "random persona from this group")
	f.StringVarP(&o.mood, "mood", "M", "", "mood or 'random'")
	f.StringVarP(&o.length, "length", "l", "", "short | medium | long (config: branch_length)")
	f.BoolVarP(&o.yes, "yes", "y", false, "skip confirmation prompt")
	f.BoolVarP(&o.save, "save", "S", false, "save the flags you passed as branch defaults")
	f.BoolVar(&o.dryRun, "dry-run", false, "print the branch name, don't create it")
	return cmd
}

func branchLength(flag, cfg string, warn func(string)) string {
	flag, cfg = strings.ToLower(strings.TrimSpace(flag)), strings.ToLower(strings.TrimSpace(cfg))
	fallback := "short"
	if prompt.ValidBranchLength(cfg) {
		fallback = cfg
	} else if cfg != "" {
		warn(fmt.Sprintf("⚠️  invalid branch_length %q in config; using %s", cfg, fallback))
	}
	if flag == "" {
		return fallback
	}
	if prompt.ValidBranchLength(flag) {
		return flag
	}
	warn(fmt.Sprintf("⚠️  invalid length %q (want short | medium | long); using %s", flag, fallback))
	return fallback
}

func (a *app) runBranch(cmd *cobra.Command, o *branchOpts, args []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if !git.IsInsideWorkTree(ctx, "") {
		return errors.New("not inside a git repository")
	}
	personas, err := a.cat.ResolvePersona(styles.PersonaOptions{
		Style: o.style, Random: o.random, Group: o.group,
		ConfigPersona: a.cfg.BranchPersona, ConfigGroup: a.cfg.BranchPersonaGroup,
	})
	if err != nil {
		return err
	}
	moods := a.cat.ResolveMood(o.mood, pick(a.cfg.BranchMood, a.cfg.DefaultMood))
	length := branchLength(o.length, a.cfg.BranchLength, a.warn)
	maxLen := prompt.BranchMaxLen[length]
	needConfirm := !o.yes && !o.dryRun && a.cfg.Confirm
	if needConfirm && !a.stdinIsTTY() {
		return errors.New("stdin is not a terminal, so I can't ask for confirmation: add -y (or --dry-run)")
	}

	prov, err := a.newProvider(cmd)
	if err != nil {
		return err
	}

	desc := strings.TrimSpace(strings.Join(args, " "))
	if desc == "" {
		if desc, err = a.readLine("📝 Base branch description: "); err != nil {
			return err
		}
	}
	if desc == "" {
		return errors.New("no description given; the persona needs at least a hint")
	}

	persona, mood := personas.Next(), moods.Next()
	var slug string
	for {
		fmt.Fprintf(a.errOut, "🧠 Summoning %s (%s, %s) via %s...\n", styles.DisplayName(persona), mood, length, prov.Name())
		raw, err := generate(ctx, prov, prompt.System, prompt.Branch(persona, mood, length, desc))
		if err != nil {
			return err
		}
		gen := uniqueBranch(ctx, prompt.BranchName(raw, desc, maxLen))
		if o.dryRun {
			fmt.Fprintln(a.out, gen)
			return a.maybeSave(cmd, o.save, a.branchSaveMapping(o))
		}
		if !needConfirm {
			slug = gen
			break
		}
		fmt.Fprintf(a.out, "\n🌿 Suggested branch (%s, %s): %s\n\n", persona, mood, gen)
		ok, err := a.ui.Confirm("✅ Use this branch name")
		if err != nil {
			return err
		}
		if ok {
			slug = gen
			break
		}
		choice, err := a.ui.Choose("❓ What next?", []string{"Generate another", "Use my original text", "Cancel"})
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
		case "Use my original text":
			slug = uniqueBranch(ctx, prompt.BranchName("", desc, maxLen))
		default:
			return errAborted
		}
		break
	}

	if err := git.CreateBranch(ctx, "", slug); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "✅ Switched to new branch %s\n", slug)
	return a.maybeSave(cmd, o.save, a.branchSaveMapping(o))
}

// uniqueBranch appends -2, -3, ... if the name is taken, either by a
// branch of that name or by branches below it ("fix" vs "fix/thing").
func uniqueBranch(ctx context.Context, name string) string {
	if !git.BranchNameTaken(ctx, "", name) {
		return name
	}
	for i := 2; i < 100; i++ {
		c := fmt.Sprintf("%s-%d", name, i)
		if !git.BranchNameTaken(ctx, "", c) {
			return c
		}
	}
	return name
}

func (a *app) branchSaveMapping(o *branchOpts) map[string]func() map[string]any {
	m := a.sharedSaveMapping()
	kv := func(k string, v any) func() map[string]any {
		return func() map[string]any { return map[string]any{k: v} }
	}
	m["style"] = func() map[string]any {
		out := map[string]any{"branch_persona": o.style}
		if strings.EqualFold(strings.TrimSpace(o.style), "random") && o.group == "" {
			out["branch_persona_group"] = "" // see commitSaveMapping
		}
		return out
	}
	m["random"] = func() map[string]any {
		if o.random {
			return map[string]any{"branch_persona": "random", "branch_persona_group": ""}
		}
		return nil
	}
	m["group"] = func() map[string]any {
		out := map[string]any{"branch_persona_group": o.group}
		if o.style == "" {
			out["branch_persona"] = "random"
		}
		return out
	}
	m["mood"] = kv("branch_mood", o.mood)
	m["length"] = validLength(a, "branch_length", o.length, prompt.ValidBranchLength)
	return m
}
