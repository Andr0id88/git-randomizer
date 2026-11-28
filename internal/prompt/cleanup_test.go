package prompt

import (
	"strings"
	"testing"
)

func TestCleanCommit(t *testing.T) {
	tests := []struct {
		name, raw, length, want string
	}{
		{"plain", "Fix the bug, I did.", "short", "Fix the bug, I did."},
		{"quoted", `"Fix the bug, I did."`, "medium", "Fix the bug, I did."},
		{"smart quotes", "“Fix it, I did.”", "medium", "Fix it, I did."},
		{"fenced", "```\nFix the bug\n```", "short", "Fix the bug"},
		{"fenced with lang", "```text\n\"Fix the bug\"\n```\n", "short", "Fix the bug"},
		{"preamble line", "Here's your commit message:\n\nFix the bug", "short", "Fix the bug"},
		{"inline label", "Commit message: Fix the bug", "short", "Fix the bug"},
		{"multi-line short keeps first", "Fix the bug\nAlso refactor stuff\n", "short", "Fix the bug"},
		{"long keeps body", "Fix the bug\nAlso refactor stuff\nAnd more\nAnd too much", "long", "Fix the bug\n\nAlso refactor stuff\nAnd more"},
		{"inner quotes kept", `Say "hello" to my little commit`, "short", `Say "hello" to my little commit`},
		{"empty", "```\n```", "short", ""},
		{"triple quotes", `"""Fixed the login, young padawan"""`, "medium", "Fixed the login, young padawan"},
		{"triple quotes long", "\"\"\"Fixed the login\nFor real\"\"\"", "long", "Fixed the login\n\nFor real"},
		{"preamble keeps later colons", "Sure, folks: we fixed the login. Note: tests pass", "medium", "we fixed the login. Note: tests pass"},
		{"here's keeps later colons", "Here's the deal: login fixed: tests pass", "medium", "login fixed: tests pass"},
		{"okay keeps later colons", "Okay, randy: fix: login", "medium", "fix: login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CleanCommit(tt.raw, tt.length); got != tt.want {
				t.Errorf("CleanCommit(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"Add Login Page", 40, "add-login-page"},
		{"  feature/foo_bar!!  ", 40, "feature-foo-bar"},
		{"Bøtte med Ærfugl på Åsen", 40, "botte-med-aerfugl-pa-asen"},
		{"I find your lack of tests disturbing", 25, "i-find-your-lack-of-tests"},
		{"supercalifragilisticexpialidocious-word", 10, "supercalif"},
		{"one two three", 7, "one-two"},
		{"🚀🔥", 40, ""},
		{"--weird---dashes--", 40, "weird-dashes"},
		{"x", 0, "x"},
	}
	for _, tt := range tests {
		got := Slugify(tt.in, tt.max)
		if got != tt.want {
			t.Errorf("Slugify(%q,%d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
		if tt.max > 0 && len(got) > tt.max {
			t.Errorf("Slugify(%q,%d) too long: %q", tt.in, tt.max, got)
		}
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Errorf("Slugify(%q) has dangling dash: %q", tt.in, got)
		}
	}
}

func TestBranchName(t *testing.T) {
	tests := []struct {
		name, raw, desc string
		max             int
		want            string
	}{
		{"clean", "the-dude-abides", "x", 40, "the-dude-abides"},
		{"fenced and quoted", "```\n`liquor-is-the-login`\n```", "x", 40, "liquor-is-the-login"},
		{"label", "Branch name: shit-hawk-auth", "x", 40, "shit-hawk-auth"},
		{"git command", "git checkout -b feature/storm-the-db", "x", 40, "feature-storm-the-db"},
		{"multi-line junk", "Sure! Here you go:\nshitstorm-coming\n(This is a pun)", "x", 40, "shitstorm-coming"},
		{"empty reply falls back to input", "", "Add login page", 40, "add-login-page"},
		{"emoji reply falls back to input", "🚀🚀", "Add login page", 40, "add-login-page"},
		{"nothing usable", "🚀", "🔥", 40, FallbackBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BranchName(tt.raw, tt.desc, tt.max); got != tt.want {
				t.Errorf("BranchName(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
