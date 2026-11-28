// Package prompt builds the instructions sent to the model and cleans up
// whatever the model sends back (code fences, quotes, chatty preambles).
package prompt

import (
	"fmt"
	"strings"
)

// System is the shared system instruction for every request.
const System = "You are a comedy writer who rewrites developer text in the voice of famous personas. " +
	"Stay safe for work, stay technically accurate, and answer with the requested text only: " +
	"no preamble, no explanations, no markdown, no code fences, no surrounding quotes."

var commitLengthRule = map[string]string{
	"short":  "Keep it to MAX 8-12 words.",
	"medium": "Aim for one punchy line (max 20 words).",
	"long":   "You may use up to ~40 words (a subject line, optionally followed by one short line).",
}

var branchLengthRule = map[string]string{
	"short":  "Max 3-4 words, at most 25 characters.",
	"medium": "Max 5-6 words, at most 40 characters.",
	"long":   "Max 8 words, at most 60 characters.",
}

// BranchMaxLen is the slug length cap per branch length setting.
var BranchMaxLen = map[string]int{"short": 25, "medium": 40, "long": 60}

// ValidCommitLength reports whether l is a known commit length.
func ValidCommitLength(l string) bool { _, ok := commitLengthRule[l]; return ok }

// ValidBranchLength reports whether l is a known branch length.
func ValidBranchLength(l string) bool { _, ok := branchLengthRule[l]; return ok }

func nynorskRule(persona string) string {
	if strings.Contains(strings.ToLower(persona), "ivar aasen") {
		return " Translate the text into contemporary Nynorsk (New Norwegian) before applying the persona."
	}
	return ""
}

// CommitInput is everything that shapes a commit message prompt.
type CommitInput struct {
	Persona string
	Mood    string
	Length  string // short | medium | long
	Message string // what the human typed; may be empty
	Diff    string // already trimmed staged diff; may be empty
}

// Commit builds the commit prompt. With a message, the model rewrites it
// using the diff as context; without one, it writes from the diff alone.
func Commit(in CommitInput) string {
	var b strings.Builder
	msg := strings.TrimSpace(in.Message)
	if msg != "" {
		fmt.Fprintf(&b, "Rewrite the following git commit message in the style of %s with a %s mood.", in.Persona, in.Mood)
	} else {
		fmt.Fprintf(&b, "Write a git commit message describing the staged changes below, in the style of %s with a %s mood.", in.Persona, in.Mood)
	}
	b.WriteString(nynorskRule(in.Persona))
	b.WriteString(" ")
	b.WriteString(commitLengthRule[in.Length])
	b.WriteString("\nIt must still make clear what actually changed.")
	b.WriteString("\nRespond ONLY with the final commit message itself: no preamble, no bullet points, no code fences, no quotes.\n")
	if msg != "" {
		fmt.Fprintf(&b, "\nCommit message:\n\"\"\"%s\"\"\"\n", msg)
	}
	if d := strings.TrimSpace(in.Diff); d != "" {
		if msg != "" {
			b.WriteString("\nFor context, the staged diff (do not quote it):\n")
		} else {
			b.WriteString("\nStaged diff:\n")
		}
		fmt.Fprintf(&b, "<diff>\n%s\n</diff>\n", d)
	}
	return b.String()
}

// Branch builds the branch-name prompt.
func Branch(persona, mood, length, description string) string {
	return fmt.Sprintf(`Turn the description below into a punny git branch name in the style of %s with a %s vibe.%s
Use lowercase kebab-case (letters, digits and hyphens only). %s
Respond with the branch name only.

Description:
"""%s"""
`, persona, mood, nynorskRule(persona), branchLengthRule[length], strings.TrimSpace(description))
}

// Tagline builds the celebratory one-liner prompt printed after a commit.
func Tagline(persona string) string {
	return fmt.Sprintf("In the voice of %s, celebrate a successful git commit with one witty, excited one-liner (max 12 words). Respond with the line only.", persona)
}

// TrimDiff keeps the prompt affordable. A diff that fits in maxBytes is
// returned as is. A larger one becomes the --stat summary plus as many
// whole lines of the diff as fit, with a truncation marker. The stat gets
// at most half the budget (a vendored-dependency commit can have a stat
// far bigger than the cap), so the result never exceeds maxBytes by more
// than the length of the truncation marker.
func TrimDiff(diff, stat string, maxBytes int) string {
	diff = strings.TrimRight(diff, "\n")
	if diff == "" || maxBytes <= 0 {
		return ""
	}
	if len(diff) <= maxBytes {
		return diff
	}
	const statHeader = "Summary (git diff --cached --stat):\n"
	var b strings.Builder
	stat = strings.TrimRight(stat, "\n")
	if room := maxBytes/2 - len(statHeader) - 2; stat != "" && room > 0 {
		if st := trimStat(stat, room); len(st) <= room {
			b.WriteString(statHeader)
			b.WriteString(st)
			b.WriteString("\n\n")
		}
	}
	budget := maxBytes - b.Len()
	if budget < 0 {
		budget = 0
	}
	head := diff[:budget]
	if i := strings.LastIndexByte(head, '\n'); i > 0 {
		head = head[:i]
	}
	if head != "" {
		b.WriteString(head)
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "[... diff truncated, %d of %d bytes shown ...]", len(head), len(diff))
	return b.String()
}

// trimStat shortens a `git diff --stat` listing to about maxBytes: it keeps
// the leading file lines that fit, notes how many were dropped, and always
// keeps the final "N files changed" line. The result can still exceed
// maxBytes when even that summary does not fit; the caller checks.
func trimStat(stat string, maxBytes int) string {
	if len(stat) <= maxBytes {
		return stat
	}
	ls := strings.Split(stat, "\n")
	summary, files := ls[len(ls)-1], ls[:len(ls)-1]
	var b strings.Builder
	kept := 0
	for _, l := range files {
		// Leave room for the omission note and the summary line.
		if b.Len()+len(l)+1+len(summary)+40 > maxBytes {
			break
		}
		b.WriteString(l)
		b.WriteByte('\n')
		kept++
	}
	if n := len(files) - kept; n > 0 {
		fmt.Fprintf(&b, " ... and %d more files\n", n)
	}
	b.WriteString(summary)
	return b.String()
}
