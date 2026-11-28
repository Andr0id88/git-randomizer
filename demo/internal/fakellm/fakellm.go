// Package fakellm holds the script for the demo's fake model: it reads a
// gitr prompt, works out what was asked (commit, branch or tagline), as
// whom and about what, and answers with a hand-written line. The server
// around it lives in demo/fakellm (built only with -tags demo).
package fakellm

import (
	"regexp"
	"strings"
	"sync"
)

// Request kinds, detected from gitr's prompt wording.
const (
	KindCommit  = "commit"
	KindBranch  = "branch"
	KindTagline = "tagline"
)

var (
	commitPersonaRe  = regexp.MustCompile(`(?i)in the style of (.+?) with an? `)
	taglinePersonaRe = regexp.MustCompile(`(?i)in the voice of (.+?), celebrate`)
	quotedRe         = regexp.MustCompile(`(?s)"""(.*?)"""`)
)

// Classify works out what gitr asked for, as whom, and about what.
func Classify(prompt string) (kind, persona, topic string) {
	switch {
	case taglinePersonaRe.MatchString(prompt):
		kind = KindTagline
		persona = taglinePersonaRe.FindStringSubmatch(prompt)[1]
	case strings.Contains(prompt, "git branch name"):
		kind = KindBranch
	default:
		kind = KindCommit
	}
	if persona == "" {
		if m := commitPersonaRe.FindStringSubmatch(prompt); m != nil {
			persona = m[1]
		}
	}
	persona = strings.ToLower(strings.TrimSpace(persona))

	// The topic comes from what the human typed; with an empty message the
	// diff is all there is.
	about := prompt
	if m := quotedRe.FindStringSubmatch(prompt); m != nil && strings.TrimSpace(m[1]) != "" {
		about = m[1]
	}
	return kind, persona, topicOf(about)
}

// First match wins. Words are kept specific on purpose: a diff-only prompt
// is matched against gitr's whole instruction text, so a word like "style"
// would match every one of them.
var topics = []struct {
	name  string
	words []string
}{
	{"darkmode", []string{"dark mode", "dark-mode", "darkmode", "theme"}},
	{"logs", []string{"console.log", "debug log", "logging", "logs"}},
	{"deps", []string{"bump", "dependenc", "deps", "upgrade"}},
	{"tests", []string{"flaky", "test"}},
	{"cache", []string{"cache"}},
	{"login", []string{"login", "password", "pasword", "typo", "sign in"}},
	{"refactor", []string{"refactor"}},
	{"docs", []string{"readme", "docs", "documentation"}},
	{"wip", []string{"wip", "work in progress"}},
	{"buttons", []string{"button", "css", "border-radius"}},
	{"initial", []string{"initial commit", "first commit"}},
}

func topicOf(s string) string {
	s = strings.ToLower(s)
	for _, t := range topics {
		for _, w := range t.words {
			if strings.Contains(s, w) {
				return t.name
			}
		}
	}
	return "any"
}

// commits[persona][topic] holds the commit lines; "any" is the fallback.
// Lines rotate per persona and topic, so the first one is what a first
// request gets and a "Generate another" moves on to the next.
var commits = map[string]map[string][]string{
	"yoda": {
		"login": {
			// Deliberately limp, so turning it down in commit.gif makes sense.
			"Fixed, the typo is. Hmm.",
			"Pasword, it was. Password, it is. Strong in spelling, I am.",
			"Hidden in the login form, the typo was. Found it, I have.",
		},
		"tests":    {"Flaky, the tests were. A setTimeout, the culprit was. Hmm."},
		"deps":     {"Bumped, the dependencies are. Fear the lockfile, I do not."},
		"logs":     {"Removed console.log, I have. Debug in silence, a Jedi does."},
		"darkmode": {"Dark mode, added it is. Tempting, the dark side of the UI is."},
		"cache":    {"Stale, the cache was. Invalidated it, I have. Fresh, the data is."},
		"wip":      {"Work in progress, this is. Finished, it is not. Patience, you must."},
		"any":      {"Changed, the code is. Better, perhaps. Clouded, the future is."},
	},
	"jim lahey": {
		"login": {
			"Fixed the login typo, Randy. The shit-hawks can log in now, bud.",
			"It wasn't me spelled it 'Pasword', Randy. It was the liquor.",
			"Typo's gone, bud. The shit-tide has receded from the login form.",
		},
		"tests":    {"Fixed the flaky tests. Drifting like a shit-leaf in the wind, Randy."},
		"deps":     {"Bumped the deps, Randy. Zod and vitest. A real shit-blizzard."},
		"logs":     {"Pulled the console.logs. The liquor was doing the debugging, bud."},
		"darkmode": {"Added dark mode. Darker than my liquor cabinet at 3am, Randy."},
		"cache":    {"Stale cache cleared. The shit-clouds were rolling in, Randy."},
		"wip":      {"WIP, Randy. Work In Progress. Like my sobriety."},
		"any":      {"Changed some code, Randy. Don't ask me what. Ask the liquor."},
	},
	"donald trump": {
		"login": {
			"Fixed the login typo. Tremendous spelling, the best. Everyone agrees.",
			"'Pasword' was FAKE NEWS. Login form now spelled perfectly. Believe me!",
			"Nobody fixes typos like me. Login form, totally fixed, beautiful!",
		},
		"tests":    {"Flaky tests? Not anymore. Tremendous tests, the strongest ever!"},
		"deps":     {"Bumped the deps. Huge upgrade. Many people are saying the best!"},
		"logs":     {"Removed console.logs. Very leaky, total disaster. Now? Beautiful."},
		"darkmode": {"Dark mode added. Many people are saying the darkest mode ever."},
		"cache":    {"The cache was RIGGED. Stale! We invalidated it. Believe me."},
		"docs":     {"Updated the README. Nobody reads READMEs better than me. Nobody."},
		"any":      {"Tremendous commit. Maybe the best commit in the history of git."},
	},
	"gandalf": {
		"login": {
			"Fixed the typo in the login form. A wizard is never misspelled.",
			"You shall not pass... with 'Pasword'. Login form spelling restored.",
			"Fly, you fools! The typo in the login form is vanquished.",
		},
		"tests":    {"Fixed flaky tests. They pass precisely when they mean to."},
		"deps":     {"Bumped the deps. Even the very wise cannot read all lockfiles."},
		"logs":     {"Removed console.log. Keep it secret. Keep it out of production."},
		"darkmode": {"Added dark mode. All we have to decide is which theme to use."},
		"cache":    {"Cache invalidated. Its data was older than the Elder Days."},
		"refactor": {"Refactored the form fields. One <Field /> to rule them all."},
		"any":      {"A commit is never late, nor is it early. It lands precisely now."},
	},
	"doge": {
		"login": {
			"Such typo. Very login. Much password now spelled. Wow.",
			"Wow. Login form fixed. Such spelling. Very authenticate.",
			"Much fix. Very form. Letter 's' returned to password. Wow.",
		},
		"tests":    {"Such flaky. Much retry. Very pass now. Wow."},
		"deps":     {"Many dependency. Such bump. Very lockfile. Wow."},
		"logs":     {"Much console.log. Such delete. Very quiet. Wow."},
		"darkmode": {"Such dark. Very mode. Much easy on eyes. Wow."},
		"cache":    {"Such stale. Much invalidate. Very fresh cache. Wow."},
		"buttons":  {"Such button. Very round. Much border-radius. Wow."},
		"any":      {"Much commit. Very change. Such git. Wow."},
	},
	"shakespeare": {
		"login": {
			"Ye olde letter-polish hath been administered to the login, verily!",
			"To 'Pasword' or not to 'Pasword'? The login form now spells aright.",
			"A typo by any other name would still break the login. 'Tis mended.",
		},
		"tests":    {"Out, out, damned flake! The tests do pass, forsooth."},
		"deps":     {"Dependencies bumped. Something is rotten in the lockfile of Denmark."},
		"logs":     {"Removed console.log. All the world's a stage, but not stdout."},
		"darkmode": {"Dark mode is come. But soft, what light through yonder toggle breaks?"},
		"cache":    {"Cache invalidated. Stale data, thou art more rotten than a fish."},
		"any":      {"This commit, though it be but little, it is fierce."},
	},
	"alex jones": {
		"login": {
			"THEY put a typo in the login form! I FIXED IT. Wake up, people!",
			"The globalists misspelled PASSWORD to keep you out! Login fixed!",
			"'Pasword' was a PSYOP! Login form spelled correctly. WAKE UP!",
		},
		"tests":    {"The tests were flaky ON PURPOSE! Fixed. They don't want you to know!"},
		"deps":     {"Bumped zod and vitest! THEY wanted you on old versions. WAKE UP!"},
		"logs":     {"Removed console.logs! THEY were reading them! Wake up, sheeple!"},
		"darkmode": {"Dark mode added! Now THEY can't see your screen. Fight back!"},
		"cache":    {"THEY hid the stale cache from you. I invalidated it ANYWAY."},
		"any":      {"This commit is a FALSE FLAG and I'm the only one brave enough!"},
	},
	"eric cartman": {
		"login": {
			"Fixed the login typo. Respect my authoritah! And my spelling!",
			"Screw you guys, I fixed the login typo. Kyle spelled it, probably.",
			"Login typo fixed. Whatever, whatever, I do what I want!",
		},
		"tests":    {"Killed the setTimeout. Tests pass. Screw you guys, I'm going home."},
		"deps":     {"Bumped the deps. Screw you guys, I'm upgrading at home."},
		"logs":     {"Removed console.logs. Nobody saw anything. Seriously, you guys."},
		"darkmode": {"Added dark mode. Respect my authoritah, and my retinas."},
		"cache":    {"Cache invalidated. Kyle's data was stale, seriously, so lame."},
		"any":      {"Screw you guys, I'm committing at home."},
	},
	"bob ross": {
		"login": {
			"No mistakes, just happy little typos. Fixed the login password label.",
			"Let's give the login form a happy little 's'. There. Beautiful.",
			"We don't make typos, just happy little accidents. Login form fixed.",
		},
		"tests":    {"Fixed flaky tests. Every test needs a friend, even the failing ones."},
		"deps":     {"Bumped dependencies. Let's beat the devil out of that lockfile."},
		"logs":     {"Removed console.log. Let's give the terminal some happy little quiet."},
		"darkmode": {"Added dark mode. A little Van Dyke Brown, a little midnight black."},
		"cache":    {"Cache invalidated. We wash the stale data right out. Beat the devil."},
		"initial":  {"Every repo starts with a happy little initial commit. Right here."},
		"any":      {"A happy little commit. It lives right here, on this branch."},
	},
	"glados": {
		"login": {
			"Fixed a typo in the login form. You'd have missed it. You always do.",
			"Login form spelled correctly now. This was a triumph. For me.",
			"Repaired 'Pasword'. Your typing remains an ongoing test subject.",
		},
		"tests":    {"Fixed the flaky tests. Unlike you, they now pass. For science."},
		"deps":     {"Bumped the deps. Don't worry, the neurotoxin is a devDependency."},
		"logs":     {"Stopped logging your password. I had already memorized it."},
		"darkmode": {"Added dark mode. Now you can't see the deadly lasers either."},
		"cache":    {"Cache invalidated. It was stale. Like the cake. There was no cake."},
		"refactor": {"Refactored the form fields. They still don't love you. Neither do I."},
		"any":      {"Commit complete. No improvement detected. I'm making a note."},
	},
	"deadpool": {
		"login": {
			"Fixed the login typo. Maximum effort. Slightly more letters.",
			"Login typo fixed. Chimichangas for everyone who can log in now.",
			"Hi, code reviewer! Yes, you. Fourth wall says: login typo fixed.",
		},
		"tests":    {"Fixed flaky tests. They kept regenerating, like my hand did."},
		"deps":     {"Bumped deps. Do a little lockfile dance, make a little conflict."},
		"logs":     {"Removed console.logs. Nobody needs my internal monologue. Lies."},
		"darkmode": {"Added dark mode. So nobody sees the bugs bleed. Red suit logic."},
		"cache":    {"Cache invalidated. It came back. Like me. Twice. Maximum effort."},
		"refactor": {"Refactored the API client. Same bugs, better posture. Maximum effort."},
		"any":      {"Committed this. Who wrote it? Oh right, me. Maximum effort."},
	},
}

// branches[persona][topic], same idea as commits.
var branches = map[string]map[string][]string{
	"jim lahey": {
		"tests": {"shit-winds-in-the-ci", "the-tests-are-drunk"},
		"any":   {"the-liquor-fixed-it", "shit-winds-of-change"},
	},
	"yoda":         {"any": {"fixed-the-login-is", "flaky-no-more-we-are"}},
	"donald trump": {"any": {"tremendous-login-fix", "make-auth-great-again"}},
	"gandalf":      {"any": {"you-shall-not-flake", "one-fix-to-rule-them"}},
	"doge": {
		"darkmode": {"such-dark-very-mode", "much-theme-wow"},
		"any":      {"such-branch-very-fix", "much-login-wow"},
	},
	"shakespeare":  {"any": {"to-login-or-not-to", "a-fix-by-any-name"}},
	"alex jones":   {"any": {"wake-up-sheeple-auth", "globalist-login-fix"}},
	"eric cartman": {"any": {"respect-my-auth", "screw-you-guys-fix"}},
	"bob ross":     {"any": {"happy-little-fix", "happy-little-auth"}},
	"glados":       {"any": {"this-was-a-triumph", "the-fix-is-a-lie"}},
	"deadpool":     {"any": {"maximum-effort-fix", "chimichanga-auth"}},
}

var taglines = map[string][]string{
	"yoda":         {"Committed, your code is. Proud, I am. Push it, you must.", "Strong with this one, the commit is."},
	"jim lahey":    {"Way she goes, Randy. Way she goes.", "The liquor's proud of you, bud.", "The liquor approves this commit, bud."},
	"donald trump": {"Tremendous commit. The best. People are crying, very emotional."},
	"gandalf":      {"It is done. Now push, you fools!"},
	"doge":         {"Such commit. Very success. Wow."},
	"shakespeare":  {"All's well that commits well!"},
	"alex jones":   {"The commit went through! THEY couldn't stop it!"},
	"eric cartman": {"Sweet! Kewl! Committed, and Kyle can't do anything about it!"},
	"bob ross":     {"What a happy little commit. Let's leave it right there."},
	"glados":       {"Commit successful. I'm making a note here: huge success."},
	"deadpool":     {"Committed! Somebody cue the Celine Dion."},
}

// Picker hands out lines, rotating through them per persona, kind and
// topic, so a "Generate another" shows a new one. Safe for concurrent use.
type Picker struct {
	mu   sync.Mutex
	seen map[string]int
}

func NewPicker() *Picker { return &Picker{seen: map[string]int{}} }

func (p *Picker) pick(key string, lines []string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := p.seen[key]
	p.seen[key] = i + 1
	return lines[i%len(lines)]
}

func titleCase(s string) string {
	ws := strings.Fields(s)
	for i, w := range ws {
		ws[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(ws, " ")
}

// byTopic returns the lines for topic, falling back to "any".
func byTopic(m map[string][]string, topic string) []string {
	if ls, ok := m[topic]; ok {
		return ls
	}
	return m["any"]
}

// Reply returns the scripted line for a prompt, plus what it made of it.
func (p *Picker) Reply(prompt string) (kind, persona, topic, text string) {
	kind, persona, topic = Classify(prompt)
	switch kind {
	case KindTagline:
		if ls, ok := taglines[persona]; ok {
			return kind, persona, topic, p.pick(kind+"|"+persona, ls)
		}
		return kind, persona, topic, titleCase(persona) + " approves this commit. Reluctantly."
	case KindBranch:
		if m, ok := branches[persona]; ok {
			return kind, persona, topic, p.pick(kind+"|"+persona+"|"+topic, byTopic(m, topic))
		}
		return kind, persona, topic, "mystery-fix-in-progress"
	}
	m, ok := commits[persona]
	if !ok {
		return kind, persona, topic, titleCase(persona) + " reviewed this change and nodded slowly."
	}
	return kind, persona, topic, p.pick(kind+"|"+persona+"|"+topic, byTopic(m, topic))
}
