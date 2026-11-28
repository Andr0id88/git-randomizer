package styles

import "testing"

func TestDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"jim lahey":        "Jim Lahey",
		"glados":           "GLaDOS",
		"GLaDOS":           "GLaDOS",
		" hal 9000 ":       "HAL 9000",
		"randy (tpb)":      "Randy (TPB)",
		"j.r.r. tolkien":   "J.R.R. Tolkien",
		"notorious b.i.g.": "Notorious B.I.G.",
		"wall-e":           "WALL-E",
		"roboCop":          "RoboCop",
		"":                 "",
		"Ünïcode persona":  "Ünïcode Persona",
		"bluey's dad":      "Bluey's Dad",
	} {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q want %q", in, got, want)
		}
	}
}

// Every override must name a real built-in, or it is dead weight.
func TestDisplayNamesAreBuiltins(t *testing.T) {
	c := NewCatalog(Extras{})
	known := map[string]bool{}
	for _, p := range c.Personas() {
		known[toKey(p)] = true
	}
	for k := range displayNames {
		if !known[k] {
			t.Errorf("display override %q is not a built-in persona", k)
		}
	}
}
