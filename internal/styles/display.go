package styles

import (
	"strings"
	"unicode"
)

// displayNames holds built-in personas whose proper spelling title case
// gets wrong. Keys are lower-case catalog names.
var displayNames = map[string]string{
	"glados":                      "GLaDOS",
	"hal 9000":                    "HAL 9000",
	"randy (tpb)":                 "Randy (TPB)",
	"ray (tpb)":                   "Ray (TPB)",
	"phil collins (tpb)":          "Phil Collins (TPB)",
	"j.r.r. tolkien":              "J.R.R. Tolkien",
	"notorious b.i.g.":            "Notorious B.I.G.",
	"wall-e":                      "WALL-E",
	"robocop":                     "RoboCop",
	"spongebob":                   "SpongeBob",
	"butt-head":                   "Butt-Head",
	"pac-man":                     "Pac-Man",
	"qanon shaman":                "QAnon Shaman",
	"chatgpt hallucination":       "ChatGPT Hallucination",
	"arnold schwarzenegger (gov)": "Arnold Schwarzenegger (Gov.)",
}

func toKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// DisplayName is how a persona is shown on screen: the proper spelling for
// built-ins that have one ("glados" -> "GLaDOS"), title case otherwise
// ("jim lahey" -> "Jim Lahey").
func DisplayName(persona string) string {
	if n, ok := displayNames[toKey(persona)]; ok {
		return n
	}
	return titleCase(strings.TrimSpace(persona))
}

// titleCase upper-cases the first letter of every word. Replaces the
// deprecated strings.Title.
func titleCase(s string) string {
	prev := ' '
	return strings.Map(func(r rune) rune {
		up := unicode.IsSpace(prev) || prev == '('
		prev = r
		if up {
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}
