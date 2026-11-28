package prompt

import (
	"fmt"
	"strings"
	"testing"
)

func TestCommitPromptWithMessageAndDiff(t *testing.T) {
	p := Commit(CommitInput{Persona: "yoda", Mood: "sassy", Length: "short", Message: "fix login bug", Diff: "diff --git a/x b/x\n+fixed"})
	for _, want := range []string{"Rewrite the following", "yoda", "sassy", "MAX 8-12 words", `"""fix login bug"""`, "<diff>\ndiff --git a/x b/x\n+fixed\n</diff>", "for context"} {
		if !strings.Contains(strings.ToLower(p), strings.ToLower(want)) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
}

func TestCommitPromptDiffOnly(t *testing.T) {
	p := Commit(CommitInput{Persona: "bender", Mood: "epic", Length: "long", Diff: "+x"})
	if !strings.Contains(p, "Write a git commit message describing the staged changes") {
		t.Errorf("diff-only prompt should ask to describe changes:\n%s", p)
	}
	if strings.Contains(p, "Commit message:") {
		t.Errorf("diff-only prompt should not contain an empty message block:\n%s", p)
	}
}

func TestCommitPromptNoDiff(t *testing.T) {
	p := Commit(CommitInput{Persona: "yoda", Mood: "epic", Length: "medium", Message: "msg"})
	if strings.Contains(p, "<diff>") {
		t.Errorf("prompt should not include diff block:\n%s", p)
	}
}

func TestNynorsk(t *testing.T) {
	if !strings.Contains(Commit(CommitInput{Persona: "Ivar Aasen", Message: "x", Length: "short"}), "Nynorsk") {
		t.Error("ivar aasen should trigger Nynorsk rule")
	}
	if !strings.Contains(Branch("ivar aasen", "epic", "short", "x"), "Nynorsk") {
		t.Error("ivar aasen branch should trigger Nynorsk rule")
	}
}

func TestBranchPrompt(t *testing.T) {
	p := Branch("jim lahey", "drunk", "medium", "  add login page ")
	for _, want := range []string{"jim lahey", "drunk", "kebab-case", "40 characters", `"""add login page"""`} {
		if !strings.Contains(p, want) {
			t.Errorf("branch prompt missing %q:\n%s", want, p)
		}
	}
}

func TestTrimDiff(t *testing.T) {
	small := "diff --git a/a b/a\n+one\n"
	if got := TrimDiff(small, "a | 1 +", 100); got != strings.TrimRight(small, "\n") {
		t.Errorf("small diff altered: %q", got)
	}
	if got := TrimDiff("", "stat", 100); got != "" {
		t.Errorf("empty diff should stay empty, got %q", got)
	}
	if got := TrimDiff(small, "", 0); got != "" {
		t.Errorf("maxBytes 0 disables diff, got %q", got)
	}

	var big strings.Builder
	for i := 0; i < 500; i++ {
		big.WriteString("+line number something something\n")
	}
	stat := " main.go | 500 +++++\n 1 file changed"
	got := TrimDiff(big.String(), stat, 1000)
	if !strings.Contains(got, stat) {
		t.Error("truncated diff should include stat summary")
	}
	if !strings.Contains(got, "diff truncated") {
		t.Error("truncated diff should be marked")
	}
	body := got[:strings.Index(got, "[... diff truncated")]
	if len(body) > 1000+1 {
		t.Errorf("trimmed body too large: %d", len(body))
	}
	if !strings.HasSuffix(body, "something\n") {
		t.Errorf("should cut on a line boundary, got tail %q", body[len(body)-20:])
	}
}

// A huge --stat (vendored deps, mass renames) must not blow past the cap.
func TestTrimDiffBoundsHugeStat(t *testing.T) {
	var stat, diff strings.Builder
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&stat, " vendor/pkg%04d/file.go | 12 ++++++++++++\n", i)
	}
	stat.WriteString(" 3000 files changed, 36000 insertions(+)")
	for i := 0; i < 1000; i++ {
		diff.WriteString("+some vendored line of code here\n")
	}
	const max = 8000
	got := TrimDiff(diff.String(), stat.String(), max)
	if len(got) > max+80 {
		t.Fatalf("TrimDiff returned %d bytes, cap is %d", len(got), max)
	}
	for _, want := range []string{"vendor/pkg0000/file.go", "3000 files changed", "more files", "+some vendored line", "diff truncated"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got[:200])
		}
	}
	// Tiny caps still hold.
	for _, m := range []int{1, 10, 50, 100, 300} {
		if got := TrimDiff(diff.String(), stat.String(), m); len(got) > m+80 {
			t.Errorf("maxBytes=%d -> %d bytes", m, len(got))
		}
	}
}
