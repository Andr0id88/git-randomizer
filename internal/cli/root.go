// Package cli wires the gitr cobra commands together.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Andr0id88/git-randomizer/v2/internal/config"
	"github.com/Andr0id88/git-randomizer/v2/internal/llm"
	"github.com/Andr0id88/git-randomizer/v2/internal/styles"
	"github.com/spf13/cobra"
)

// BuildInfo is stamped into the binary by the main package (see
// cmd/gitr/main.go for the -ldflags variables).
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

func (b BuildInfo) String() string {
	s := b.Version
	if s == "" {
		s = "dev"
	}
	var extra []string
	if b.Commit != "" {
		extra = append(extra, b.Commit)
	}
	if b.Date != "" {
		extra = append(extra, "built "+b.Date)
	}
	if len(extra) > 0 {
		s += " (" + strings.Join(extra, ", ") + ")"
	}
	return s
}

// app holds per-invocation state so commands are testable without globals.
type app struct {
	in     io.Reader
	out    io.Writer
	errOut io.Writer

	// Seams for tests.
	stdinIsTTY func() bool
	getenv     func(string) string
	passLookup func(name string) (string, error)
	ui         prompter

	// Persistent flags.
	cfgPath    string
	provider   string
	model      string
	baseURL    string
	passSecret string
	listStyles bool
	listGroups bool
	listMoods  bool

	cfg config.Config
	cat *styles.Catalog
}

func newApp() *app {
	return &app{
		in:         os.Stdin,
		out:        os.Stdout,
		errOut:     os.Stderr,
		stdinIsTTY: stdinIsTerminal,
		getenv:     os.Getenv,
		passLookup: passShow,
		ui:         promptuiPrompter{},
	}
}

// Execute runs gitr and returns the process exit code.
func Execute(info BuildInfo) int {
	a := newApp()
	root := a.rootCmd(info)
	err := root.Execute()
	if err != nil && !isAbort(err) { // aborts already said "Aborted."
		fmt.Fprintf(a.errOut, "❌ %v\n", err)
	}
	return exitCode(err)
}

func (a *app) rootCmd(info BuildInfo) *cobra.Command {
	root := &cobra.Command{
		Use:   "gitr",
		Short: "Git randomizer: Rewrite git commit messages in outrageous personas",
		Long: "Git randomizer: jazzes up your git life: commits, branches, and celebratory one-liners, all in character!\n\n" +
			"Config: " + config.DefaultPath() + " (created on first run)",
		Version:       info.String(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if skipsConfig(cmd) {
				return nil
			}
			return a.loadConfig()
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if done, err := a.handleListFlags(); done {
				return err
			}
			return cmd.Help()
		},
	}
	root.SetIn(a.in)
	root.SetOut(a.out)
	root.SetErr(a.errOut)
	root.SetVersionTemplate("gitr {{.Version}}\n")

	pf := root.PersistentFlags()
	pf.StringVar(&a.cfgPath, "config", config.DefaultPath(), "config file")
	pf.StringVar(&a.provider, "provider", "", "LLM provider: gemini | openai (config: provider)")
	pf.StringVar(&a.model, "model", "", "model id (default "+llm.DefaultGeminiModel+" for gemini; config: model)")
	pf.StringVar(&a.baseURL, "base-url", "", "API base URL, e.g. http://localhost:11434/v1 for Ollama (config: base_url)")
	pf.StringVarP(&a.passSecret, "pass-secret", "p", "", "read the API key from this 'pass' entry (beats env and config)")
	pf.BoolVarP(&a.listStyles, "list-styles", "L", false, "list personas & exit")
	pf.BoolVarP(&a.listGroups, "list-groups", "G", false, "list persona groups & exit")
	pf.BoolVar(&a.listMoods, "list-moods", false, "list moods & exit")

	root.AddCommand(a.commitCmd(), a.branchCmd(), a.listCmd())
	return root
}

// skipsConfig reports whether cmd works without the config: `help` and
// cobra's `completion` scripts. `source <(gitr completion bash)` in a shell
// rc must neither create a config at shell startup nor die on a broken one.
func skipsConfig(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Name() == "help" || c.Name() == "completion" {
			return true
		}
	}
	return false
}

func (a *app) loadConfig() error {
	cfg, created, err := config.LoadOrCreate(a.cfgPath)
	if err != nil {
		return err
	}
	if created {
		fmt.Fprintf(a.errOut, "📝 Created default config at %s\n", a.cfgPath)
	}
	a.cfg = cfg
	a.cat = styles.NewCatalog(styles.Extras{
		CustomGroups:  cfg.CustomGroups,
		ExtraPersonas: cfg.ExtraPersonas,
		ExtraMoods:    cfg.ExtraMoods,
	})
	return nil
}

// handleListFlags prints a listing if -L/-G/--list-moods was given.
func (a *app) handleListFlags() (bool, error) {
	switch {
	case a.listStyles:
		return true, a.printList("personas")
	case a.listGroups:
		return true, a.printList("groups")
	case a.listMoods:
		return true, a.printList("moods")
	}
	return false, nil
}

func (a *app) listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list [personas|groups|moods|<group>]",
		Short: "List personas, groups, moods, or the members of one group",
		Example: "  gitr list groups\n" +
			"  gitr list trailer_park_boys",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			what := "groups"
			if len(args) == 1 {
				what = args[0]
			}
			return a.printList(what)
		},
	}
}

func (a *app) printList(what string) error {
	switch strings.ToLower(what) {
	case "personas", "persona", "styles", "style":
		fmt.Fprintln(a.out, "Available personas:")
		for _, p := range a.cat.Personas() {
			fmt.Fprintf(a.out, "  • %s\n", p)
		}
	case "groups", "group":
		fmt.Fprintln(a.out, "Available groups:")
		for _, g := range a.cat.GroupNames() {
			m, _ := a.cat.Group(g)
			fmt.Fprintf(a.out, "  • %s (%d)\n", g, len(m))
		}
	case "moods", "mood":
		fmt.Fprintln(a.out, "Available moods:")
		for _, m := range a.cat.Moods() {
			fmt.Fprintf(a.out, "  • %s\n", m)
		}
	default:
		members, ok := a.cat.Group(what)
		if !ok {
			return errors.New("nothing called " + fmt.Sprintf("%q", what) + " here; try personas, groups, moods or a group name")
		}
		fmt.Fprintf(a.out, "Group %s:\n", strings.ToLower(what))
		for _, p := range members {
			fmt.Fprintf(a.out, "  • %s\n", p)
		}
	}
	return nil
}
