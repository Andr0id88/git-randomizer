package styles

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
)

// Catalog is the merged view of built-in and user-defined personas, groups
// and moods. Build one with NewCatalog; the zero value is not useful.
type Catalog struct {
	groups   map[string][]string
	personas []string
	moods    []string
}

// Extras are the user-defined additions from the config file.
type Extras struct {
	// CustomGroups adds new groups, or extends a built-in group of the same
	// name (group names are case-insensitive).
	CustomGroups map[string][]string
	// ExtraPersonas joins the random pool without belonging to a group.
	ExtraPersonas []string
	// ExtraMoods are appended to the built-in moods.
	ExtraMoods []string
}

// NewCatalog merges the built-ins with the user's extras. Duplicates
// (compared case-insensitively) are dropped; blank names are ignored.
func NewCatalog(x Extras) *Catalog {
	c := &Catalog{groups: map[string][]string{}}
	addGroup := func(name string, members []string) {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" {
			return
		}
		c.groups[key] = appendUnique(c.groups[key], members...)
	}
	for name, members := range Groups {
		addGroup(name, members)
	}
	// Deterministic merge order for custom groups.
	names := make([]string, 0, len(x.CustomGroups))
	for name := range x.CustomGroups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		addGroup(name, x.CustomGroups[name])
	}

	var all []string
	for _, members := range c.groups {
		all = appendUnique(all, members...)
	}
	all = appendUnique(all, x.ExtraPersonas...)
	sort.Slice(all, func(i, j int) bool { return strings.ToLower(all[i]) < strings.ToLower(all[j]) })
	c.personas = all

	c.moods = appendUnique(slices.Clone(Moods), x.ExtraMoods...)
	return c
}

func appendUnique(dst []string, items ...string) []string {
	seen := make(map[string]bool, len(dst))
	for _, d := range dst {
		seen[strings.ToLower(d)] = true
	}
	for _, it := range items {
		it = strings.TrimSpace(it)
		k := strings.ToLower(it)
		if it == "" || seen[k] {
			continue
		}
		seen[k] = true
		dst = append(dst, it)
	}
	return dst
}

// Personas returns every persona, sorted.
func (c *Catalog) Personas() []string { return slices.Clone(c.personas) }

// Moods returns every mood, built-ins first.
func (c *Catalog) Moods() []string { return slices.Clone(c.moods) }

// GroupNames returns the sorted group names.
func (c *Catalog) GroupNames() []string {
	names := make([]string, 0, len(c.groups))
	for k := range c.groups {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Group returns the members of a group (case-insensitive lookup).
func (c *Catalog) Group(name string) ([]string, bool) {
	m, ok := c.groups[strings.ToLower(strings.TrimSpace(name))]
	return slices.Clone(m), ok && len(m) > 0
}

// Pick is a resolved choice: either a fixed value or a pool to draw from.
// A pool means "re-roll on every generation".
type Pick struct {
	Fixed  string
	Pool   []string
	Source string // human-readable origin, e.g. "group cartoons"
}

// Next returns the fixed value, or a random member of the pool.
func (p Pick) Next() string {
	if p.Fixed != "" || len(p.Pool) == 0 {
		return p.Fixed
	}
	return p.Pool[rand.IntN(len(p.Pool))]
}

// Rerolls reports whether every generation may get a different value.
func (p Pick) Rerolls() bool { return p.Fixed == "" && len(p.Pool) > 1 }

func isRandom(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "random") }

// PersonaOptions are the inputs to ResolvePersona, CLI flags first.
type PersonaOptions struct {
	Style  string // --style; "random" means any persona
	Random bool   // --random
	Group  string // --group
	// From the config file:
	ConfigPersona string // e.g. default_character / branch_persona
	ConfigGroup   string // e.g. default_group / branch_persona_group
}

// ResolvePersona decides who narrates. Precedence, highest first:
//
//  1. --style <name>             that persona, always
//  2. --group <group>            random member of that group
//  3. --random / --style random  anyone at all
//  4. config persona (not "random")
//  5. config group
//  6. anyone at all
//
// An unknown group is an error rather than a silent fallback, so typos get
// noticed.
func (c *Catalog) ResolvePersona(o PersonaOptions) (Pick, error) {
	style := strings.TrimSpace(o.Style)
	if style != "" && !isRandom(style) {
		return Pick{Fixed: style, Source: "--style"}, nil
	}
	if g := strings.TrimSpace(o.Group); g != "" {
		return c.groupPick(g, "--group")
	}
	if o.Random || isRandom(style) {
		return Pick{Pool: c.personas, Source: "random"}, nil
	}
	if p := strings.TrimSpace(o.ConfigPersona); p != "" && !isRandom(p) {
		return Pick{Fixed: p, Source: "config"}, nil
	}
	if g := strings.TrimSpace(o.ConfigGroup); g != "" {
		return c.groupPick(g, "config group")
	}
	return Pick{Pool: c.personas, Source: "random"}, nil
}

func (c *Catalog) groupPick(g, origin string) (Pick, error) {
	members, ok := c.Group(g)
	if !ok {
		return Pick{}, fmt.Errorf("unknown persona group %q (from %s); try `gitr list groups`", g, origin)
	}
	return Pick{Pool: members, Source: "group " + strings.ToLower(g)}, nil
}

// ResolveMood: an explicit flag wins over the config value; "random" (or an
// empty value everywhere) re-rolls the mood on every generation.
func (c *Catalog) ResolveMood(flagMood, configMood string) Pick {
	for _, m := range []string{flagMood, configMood} {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if isRandom(m) {
			return Pick{Pool: c.moods, Source: "random"}
		}
		return Pick{Fixed: m}
	}
	return Pick{Pool: c.moods, Source: "random"}
}

// RandomPersona returns any persona from the catalog.
func (c *Catalog) RandomPersona() string { return Pick{Pool: c.personas}.Next() }
