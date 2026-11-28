package styles

import (
	"slices"
	"strings"
	"testing"
)

func TestNewCatalogMergesExtras(t *testing.T) {
	c := NewCatalog(Extras{
		CustomGroups: map[string][]string{
			"My_Buddies": {"grandma in caps lock", "steve the intern", ""},
			"cartoons":   {"Yoda", "scooby doo"}, // extend built-in, dup ignored
		},
		ExtraPersonas: []string{"the build server", "YODA"},
		ExtraMoods:    []string{"caffeinated", "playful"},
	})

	if m, ok := c.Group("my_buddies"); !ok || len(m) != 2 {
		t.Fatalf("custom group: got %v %v", m, ok)
	}
	cartoons, _ := c.Group("cartoons")
	if !slices.Contains(cartoons, "scooby doo") {
		t.Errorf("cartoons not extended: %v", cartoons)
	}
	if n := countFold(cartoons, "yoda"); n != 1 {
		t.Errorf("yoda appears %d times in cartoons", n)
	}
	all := c.Personas()
	for _, want := range []string{"the build server", "grandma in caps lock", "jim lahey"} {
		if !slices.Contains(all, want) {
			t.Errorf("personas missing %q", want)
		}
	}
	if n := countFold(all, "yoda"); n != 1 {
		t.Errorf("yoda appears %d times in personas", n)
	}
	moods := c.Moods()
	if !slices.Contains(moods, "caffeinated") || countFold(moods, "playful") != 1 {
		t.Errorf("moods merge wrong: %v", moods)
	}
	// Built-ins are not mutated by merging.
	if slices.Contains(Groups["cartoons"], "scooby doo") || slices.Contains(Moods, "caffeinated") {
		t.Error("built-in data was mutated")
	}
}

func TestBuiltinPersonasAllPresent(t *testing.T) {
	c := NewCatalog(Extras{})
	all := c.Personas()
	for g, members := range Groups {
		for _, p := range members {
			if countFold(all, p) != 1 {
				t.Errorf("group %s persona %q missing or duplicated", g, p)
			}
		}
	}
}

func countFold(list []string, s string) int {
	n := 0
	for _, x := range list {
		if strings.EqualFold(x, s) {
			n++
		}
	}
	return n
}

func TestResolvePersonaPrecedence(t *testing.T) {
	c := NewCatalog(Extras{CustomGroups: map[string][]string{"solo": {"only one"}}})
	tests := []struct {
		name      string
		opts      PersonaOptions
		wantFixed string
		wantGroup string // expect pool == this group
		wantAll   bool   // expect pool == all personas
		wantErr   bool
	}{
		{name: "style wins over everything", opts: PersonaOptions{Style: "Yoda", Random: true, Group: "cartoons", ConfigPersona: "bender"}, wantFixed: "Yoda"},
		{name: "group beats random", opts: PersonaOptions{Random: true, Group: "cartoons"}, wantGroup: "cartoons"},
		{name: "style random plus group uses group", opts: PersonaOptions{Style: "RANDOM", Group: "solo"}, wantGroup: "solo"},
		{name: "random flag beats config", opts: PersonaOptions{Random: true, ConfigPersona: "bender"}, wantAll: true},
		{name: "style random beats config", opts: PersonaOptions{Style: "random", ConfigPersona: "bender"}, wantAll: true},
		{name: "config persona", opts: PersonaOptions{ConfigPersona: "bender", ConfigGroup: "cartoons"}, wantFixed: "bender"},
		{name: "config random falls to config group", opts: PersonaOptions{ConfigPersona: "random", ConfigGroup: "Cartoons"}, wantGroup: "cartoons"},
		{name: "nothing set is random", opts: PersonaOptions{}, wantAll: true},
		{name: "unknown flag group errors", opts: PersonaOptions{Group: "nope"}, wantErr: true},
		{name: "unknown config group errors", opts: PersonaOptions{ConfigGroup: "nope"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := c.ResolvePersona(tt.opts)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", p)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tt.wantFixed != "":
				if p.Fixed != tt.wantFixed || p.Rerolls() {
					t.Errorf("got %+v, want fixed %q", p, tt.wantFixed)
				}
				if p.Next() != tt.wantFixed {
					t.Errorf("Next() = %q", p.Next())
				}
			case tt.wantGroup != "":
				want, _ := c.Group(tt.wantGroup)
				if p.Fixed != "" || !slices.Equal(p.Pool, want) {
					t.Errorf("got %+v, want pool of %s", p, tt.wantGroup)
				}
				if !slices.Contains(want, p.Next()) {
					t.Error("Next() outside group")
				}
			case tt.wantAll:
				if p.Fixed != "" || len(p.Pool) != len(c.Personas()) || !p.Rerolls() {
					t.Errorf("got %+v, want all personas", p)
				}
			}
		})
	}
}

func TestResolveMood(t *testing.T) {
	c := NewCatalog(Extras{})
	tests := []struct {
		flag, cfg, wantFixed string
	}{
		{"sarcastic", "playful", "sarcastic"},
		{"", "playful", "playful"},
		{"random", "playful", ""},
		{"", "Random", ""},
		{"", "", ""},
		{"epic", "random", "epic"},
	}
	for _, tt := range tests {
		p := c.ResolveMood(tt.flag, tt.cfg)
		if p.Fixed != tt.wantFixed {
			t.Errorf("ResolveMood(%q,%q) fixed=%q want %q", tt.flag, tt.cfg, p.Fixed, tt.wantFixed)
		}
		if tt.wantFixed == "" && (!p.Rerolls() || p.Next() == "") {
			t.Errorf("ResolveMood(%q,%q) should be a random pool", tt.flag, tt.cfg)
		}
	}
}
