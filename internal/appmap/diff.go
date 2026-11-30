package appmap

import (
	"fmt"
	"sort"
	"strings"
)

type ScreenChange struct {
	Screen  string   `json:"screen"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Moved   []string `json:"moved,omitempty"`
}

type DiffReport struct {
	Added   []string       `json:"added"`
	Removed []string       `json:"removed"`
	Changed []ScreenChange `json:"changed"`
}

func (d *DiffReport) Empty() bool { return len(d.Added)+len(d.Removed)+len(d.Changed) == 0 }

func (d *DiffReport) Text() string {
	if d.Empty() {
		return "no differences\n"
	}
	var b strings.Builder
	for _, s := range d.Added {
		fmt.Fprintf(&b, "+ screen %q\n", s)
	}
	for _, s := range d.Removed {
		fmt.Fprintf(&b, "- screen %q\n", s)
	}
	for _, c := range d.Changed {
		fmt.Fprintf(&b, "~ screen %q\n", c.Screen)
		for _, a := range c.Added {
			fmt.Fprintf(&b, "    + %s\n", a)
		}
		for _, a := range c.Removed {
			fmt.Fprintf(&b, "    - %s\n", a)
		}
		for _, a := range c.Moved {
			fmt.Fprintf(&b, "    ~ %s\n", a)
		}
	}
	return b.String()
}

func actionKeys(old, new *Screen) func(*Action) string {
	shared := map[string]bool{}
	for _, s := range []*Screen{old, new} {
		seen := map[string]bool{}
		for _, a := range s.Actions {
			if seen[a.Feature] || strings.HasPrefix(a.Feature, "rows:") {
				shared[a.Feature] = true
			}
			seen[a.Feature] = true
		}
	}
	return func(a *Action) string {
		if a.Feature != "" && !shared[a.Feature] {
			return a.Feature
		}
		return a.Feature + "|" + a.Kind + ":" + a.Label
	}
}

func pairScreens(old, new *Map) map[string]*Screen {
	pair := map[string]*Screen{}
	taken := map[string]bool{}
	for _, o := range old.Screens {
		if o.Kind == KindExternal {
			continue
		}
		var best *Screen
		bestAt := 0.0
		for _, n := range new.Screens {
			if n.Kind == KindExternal || taken[n.ID] {
				continue
			}
			if sc := new.ScoreView(n, &View{Features: o.Core, Title: o.Heading}); sc > bestAt {
				best, bestAt = n, sc
			}
		}
		if best != nil && bestAt >= ExpectedScreen {
			pair[o.ID] = best
			taken[best.ID] = true
		}
	}
	return pair
}

func (m *Map) KeepNames(old *Map, skip map[string]bool) {
	pair := pairScreens(old, m)
	for id, n := range pair {
		if skip[n.ID] {
			delete(pair, id)
		}
	}
	for id, n := range pair {
		if o := old.Screen(id); len(n.Names.Given) == 0 {
			n.Names.Given = o.Names.Given
		}
	}
	m.Rename()
	for _, o := range old.Screens {
		if n := pair[o.ID]; n != nil {
			for _, a := range o.Names.Aliases {
				m.AddAliases(n, []string{a})
			}
		}
	}
	m.Rename()
}

func Diff(old, new *Map) *DiffReport {
	rep := &DiffReport{}
	pair := pairScreens(old, new)
	taken := map[string]bool{}
	for _, n := range pair {
		taken[n.ID] = true
	}
	for _, o := range old.Screens {
		if o.Kind != KindExternal && pair[o.ID] == nil {
			rep.Removed = append(rep.Removed, o.Names.Display)
		}
	}
	for _, n := range new.Screens {
		if n.Kind != KindExternal && !taken[n.ID] {
			rep.Added = append(rep.Added, n.Names.Display)
		}
	}
	name := func(m *Map, id string) string {
		if s := m.Screen(id); s != nil {
			return s.Names.Display
		}
		return ""
	}
	for _, o := range old.Screens {
		n := pair[o.ID]
		if n == nil {
			continue
		}
		ch := ScreenChange{Screen: n.Names.Display}
		key := actionKeys(o, n)
		was := map[string]*Action{}
		for _, a := range o.Actions {
			was[key(a)] = a
		}
		now := map[string]*Action{}
		for _, a := range n.Actions {
			now[key(a)] = a
			b, had := was[key(a)]
			if !had {
				ch.Added = append(ch.Added, a.Kind+" "+quoted(a.Label))
				continue
			}
			if a.Status == StatusDone && b.Status == StatusDone {
				before, after := name(old, b.To), name(new, a.To)
				mapped := ""
				if p := pair[b.To]; p != nil {
					mapped = p.Names.Display
				}
				if after != mapped && before != after {
					ch.Moved = append(ch.Moved, fmt.Sprintf("%s led to %q, now %q", quoted(a.Label), before, after))
				}
			}
		}
		for _, a := range o.Actions {
			if now[key(a)] == nil {
				ch.Removed = append(ch.Removed, a.Kind+" "+quoted(a.Label))
			}
		}
		if len(ch.Added)+len(ch.Removed)+len(ch.Moved) > 0 {
			sort.Strings(ch.Added)
			sort.Strings(ch.Removed)
			rep.Changed = append(rep.Changed, ch)
		}
	}
	return rep
}
