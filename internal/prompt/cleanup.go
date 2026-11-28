package prompt

import (
	"regexp"
	"strings"
	"unicode"
)

var quotePairs = [][2]string{
	{`"`, `"`}, {"'", "'"}, {"`", "`"}, {"“", "”"}, {"‘", "’"}, {"«", "»"}, {"„", "“"},
}

func trimQuotes(s string) string {
	for {
		s = strings.TrimSpace(s)
		changed := false
		for _, q := range quotePairs {
			if len(s) >= len(q[0])+len(q[1]) && strings.HasPrefix(s, q[0]) && strings.HasSuffix(s, q[1]) {
				inner := s[len(q[0]) : len(s)-len(q[1])]
				// Don't strip `'tis fine'`-style text where the quote is
				// clearly part of the content: require the inner text to not
				// contain the same quote char.
				if strings.Contains(inner, q[0]) && q[0] == q[1] {
					continue
				}
				s = inner
				changed = true
			}
		}
		if !changed {
			return s
		}
	}
}

// preambleRe matches chatty openers like "Here's your commit message:". The
// free-text branches are lazy (.*?) so only the text up to the FIRST colon
// goes; a greedy match would eat real message text up to the last colon.
var preambleRe = regexp.MustCompile(`(?i)^(here(?:'s| is)\b.*?|sure[,!.].*?|okay[,!.].*?|commit message|branch name|branch|commit|subject|slug)\s*:\s*`)

// lines strips code fences and blank lines and returns the remaining lines.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			continue
		}
		// The prompts wrap the user's text in """...""", and models like to
		// echo those marks around their answer, on its own line or not.
		t = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, `"""`), `"""`))
		if t == "" {
			continue
		}
		out = append(out, t)
	}
	// A lone chatty preamble line like "Here's your commit message:".
	if len(out) > 1 && strings.HasSuffix(out[0], ":") && preambleRe.MatchString(out[0]) {
		out = out[1:]
	}
	return out
}

func cleanLine(l string) string {
	l = trimQuotes(l)
	if m := preambleRe.FindStringIndex(l); m != nil && m[1] < len(l) {
		l = trimQuotes(l[m[1]:])
	}
	l = strings.TrimLeft(l, "-*• ")
	return strings.TrimSpace(l)
}

// CleanCommit tidies a model reply into a commit message. Short and medium
// messages are a single subject line; long ones may keep up to 3 lines.
func CleanCommit(raw, length string) string {
	ls := lines(raw)
	keep := 1
	if length == "long" {
		keep = 3
	}
	var out []string
	for _, l := range ls {
		if c := cleanLine(l); c != "" {
			out = append(out, c)
		}
		if len(out) == keep {
			break
		}
	}
	if len(out) == 0 {
		return ""
	}
	if len(out) > 1 {
		// git convention: subject, blank line, body.
		return out[0] + "\n\n" + strings.Join(out[1:], "\n")
	}
	return out[0]
}

// CleanLine returns the first meaningful line of a reply (used for taglines).
func CleanLine(raw string) string {
	for _, l := range lines(raw) {
		if c := cleanLine(l); c != "" {
			return c
		}
	}
	return ""
}

var translit = strings.NewReplacer(
	"æ", "ae", "ø", "o", "å", "a", "ä", "a", "ö", "o", "ü", "u", "ß", "ss",
	"é", "e", "è", "e", "ê", "e", "á", "a", "à", "a", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "ç", "c",
)

// Slugify turns text into a kebab-case branch name of at most maxLen bytes,
// cutting at a word boundary when it can. It may return "" for input with
// no usable characters; see BranchName for a never-empty variant.
func Slugify(in string, maxLen int) string {
	s := translit.Replace(strings.ToLower(in))
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !(r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)))
	})
	if maxLen <= 0 {
		maxLen = 40
	}
	var b strings.Builder
	for _, w := range words {
		need := len(w)
		if b.Len() > 0 {
			need++
		}
		if b.Len()+need > maxLen {
			if b.Len() == 0 { // a single monster word: hard cut
				b.WriteString(w[:maxLen])
			}
			break
		}
		if b.Len() > 0 {
			b.WriteByte('-')
		}
		b.WriteString(w)
	}
	return b.String()
}

// FallbackBranch is used when neither the model nor the user gave us
// anything slug-worthy (emoji-only descriptions, for instance).
const FallbackBranch = "gitr-mystery-branch"

// BranchName extracts a branch slug from a model reply. It never returns an
// empty string: it falls back to the slugified user description, then to
// FallbackBranch.
func BranchName(raw, description string, maxLen int) string {
	candidate := ""
	for _, l := range lines(raw) {
		l = cleanLine(l)
		l = strings.TrimPrefix(l, "git checkout -b ")
		l = strings.TrimPrefix(l, "git switch -c ")
		if l != "" {
			candidate = l
			break
		}
	}
	if s := Slugify(candidate, maxLen); s != "" {
		return s
	}
	if s := Slugify(description, maxLen); s != "" {
		return s
	}
	return FallbackBranch
}
