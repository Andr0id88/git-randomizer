package fakellm

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Andr0id88/git-randomizer/v2/internal/prompt"
)

// The fake keys off gitr's real prompt wording; these tests fail loudly if
// the prompts drift so far that the demo would fall back to filler lines.
func TestClassifyRealPrompts(t *testing.T) {
	tests := []struct {
		name, prompt                string
		wantKind, wantPersona, want string
	}{
		{
			name: "commit with message",
			prompt: prompt.Commit(prompt.CommitInput{Persona: "yoda", Mood: "playful", Length: "medium",
				Message: "fix typo in login form", Diff: "-Pasword\n+Password"}),
			wantKind: KindCommit, wantPersona: "yoda", want: "login",
		},
		{
			name: "commit from diff only",
			prompt: prompt.Commit(prompt.CommitInput{Persona: "jim lahey", Mood: "angry", Length: "short",
				Diff: "-  console.log(user)\n"}),
			wantKind: KindCommit, wantPersona: "jim lahey", want: "logs",
		},
		{
			name:     "branch",
			prompt:   prompt.Branch("jim lahey", "eccentric", "short", "fix the flaky login tests"),
			wantKind: KindBranch, wantPersona: "jim lahey", want: "tests",
		},
		{
			name:     "tagline",
			prompt:   prompt.Tagline("donald trump"),
			wantKind: KindTagline, wantPersona: "donald trump",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, persona, topic := Classify(tt.prompt)
			if kind != tt.wantKind || persona != tt.wantPersona {
				t.Fatalf("Classify = %s/%q, want %s/%q", kind, persona, tt.wantKind, tt.wantPersona)
			}
			if tt.want != "" && topic != tt.want {
				t.Fatalf("topic = %q, want %q", topic, tt.want)
			}
		})
	}
}

func TestRerollRotates(t *testing.T) {
	p := NewPicker()
	in := prompt.Commit(prompt.CommitInput{Persona: "yoda", Mood: "playful", Length: "medium", Message: "fix typo in login form"})
	_, _, _, a := p.Reply(in)
	_, _, _, b := p.Reply(in)
	if a == b {
		t.Fatalf("re-roll returned the same line twice: %q", a)
	}
	// commit.tape waits for the second line; keep the punchline there.
	if !strings.Contains(b, "Strong in spelling") {
		t.Fatalf("second Yoda login line = %q, commit.tape waits for 'Strong in spelling'", b)
	}
}

func TestBranchRepliesAreSlugs(t *testing.T) {
	for persona, byTopic := range branches {
		if _, ok := byTopic["any"]; !ok {
			t.Errorf("%s: no \"any\" branch lines", persona)
		}
		for topic, ls := range byTopic {
			for _, l := range ls {
				if got := prompt.BranchName(l, "", prompt.BranchMaxLen["short"]); got != l {
					t.Errorf("%s/%s: %q would be cut to %q at the default short length", persona, topic, l, got)
				}
			}
		}
	}
}

func TestCommitLinesFitOneLine(t *testing.T) {
	for persona, byTopic := range commits {
		if _, ok := byTopic["any"]; !ok {
			t.Errorf("%s: no \"any\" commit lines", persona)
		}
		for topic, ls := range byTopic {
			for _, l := range ls {
				if len(l) > 72 || strings.Contains(l, "\n") {
					t.Errorf("%s/%s: %d chars: %q", persona, topic, len(l), l)
				}
			}
		}
	}
}

func TestTopicsHaveLines(t *testing.T) {
	used := map[string]bool{}
	for _, byTopic := range commits {
		for topic := range byTopic {
			used[topic] = true
		}
	}
	for _, tp := range topics {
		if !used[tp.name] {
			t.Errorf("topic %q has no commit lines for anyone", tp.name)
		}
	}
}

var (
	// __demo_seed "persona" "message" / __demo_change file 'line' "persona" "message"
	seedRe = regexp.MustCompile(`^\s*(?:git add -A && )?__demo_(?:seed|change)\b.*"([^"]+)" "([^"]+)"`)
	// Type '... gitr commit -s persona ... -m "message"'
	tapeCommitRe = regexp.MustCompile(`gitr commit -s (?:"([^"]+)"|(\S+))[^']*? -m "([^"]+)"`)
	// Type 'gitr branch -s persona [-flags] description'
	tapeBranchRe = regexp.MustCompile(`gitr branch -s (?:"([^"]+)"|(\S+))((?: -\w+)*) ([^'"]+)'`)
)

func readDemo(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every commit and branch the demo makes, hidden or on screen, must get a
// line written for its topic, not the generic "any" filler: the chaos log
// is the payoff, and filler there reads like a random quote generator.
func TestDemoScriptsHitTopics(t *testing.T) {
	type call struct{ where, persona, text string }
	var commitCalls, branchCalls []call
	var chaosVoices []string

	for _, line := range strings.Split(readDemo(t, "setup.sh"), "\n") {
		if m := seedRe.FindStringSubmatch(line); m != nil {
			commitCalls = append(commitCalls, call{"setup.sh", m[1], m[2]})
			chaosVoices = append(chaosVoices, m[1])
		}
	}
	if len(commitCalls) < 5 {
		t.Fatalf("found only %d seed commits in setup.sh; did the call format change?", len(commitCalls))
	}
	for _, tape := range []string{"commit.tape", "branch.tape", "chaos.tape"} {
		for _, m := range tapeCommitRe.FindAllStringSubmatch(readDemo(t, tape), -1) {
			commitCalls = append(commitCalls, call{tape, m[1] + m[2], m[3]})
			if tape == "chaos.tape" {
				chaosVoices = append(chaosVoices, m[1]+m[2])
			}
		}
		for _, m := range tapeBranchRe.FindAllStringSubmatch(readDemo(t, tape), -1) {
			branchCalls = append(branchCalls, call{tape, m[1] + m[2], m[4]})
		}
	}
	if len(branchCalls) == 0 {
		t.Fatal("found no gitr branch runs in the tapes")
	}

	for _, c := range commitCalls {
		_, persona, topic := Classify(prompt.Commit(prompt.CommitInput{Persona: c.persona, Mood: "playful", Length: "medium", Message: c.text}))
		if topic == "any" {
			t.Errorf("%s: %s %q matches no topic", c.where, c.persona, c.text)
			continue
		}
		if _, ok := commits[persona][topic]; !ok {
			t.Errorf("%s: %s has no %q commit line for %q", c.where, c.persona, topic, c.text)
		}
	}
	for _, c := range branchCalls {
		_, persona, topic := Classify(prompt.Branch(c.persona, "playful", "short", c.text))
		if _, ok := branches[persona][topic]; !ok || topic == "any" {
			t.Errorf("%s: %s has no %q branch line for %q", c.where, c.persona, topic, c.text)
		}
	}

	// One voice per line of the chaos log.
	seen := map[string]bool{}
	for _, v := range chaosVoices {
		if seen[v] {
			t.Errorf("persona %q appears twice in the chaos history", v)
		}
		seen[v] = true
	}
}
