package appmap

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func (m *Map) Route(from, to *Screen) ([]*Edge, error) {
	if from == nil {
		from = m.Root()
	}
	if from == nil || to == nil {
		return nil, fmt.Errorf("the map has no screens: run tb map first")
	}
	if from == to {
		return nil, nil
	}
	type hop struct {
		prev *hop
		edge *Edge
		at   string
	}
	seen := map[string]bool{from.ID: true}
	queue := []*hop{{at: from.ID}}
	for pass := 0; pass < 2; pass++ {
		for len(queue) > 0 {
			h := queue[0]
			queue = queue[1:]
			for _, e := range m.EdgesFrom(h.at) {
				if seen[e.To] || e.To == e.From || (pass == 0 && e.Kind == "back") {
					continue
				}
				if t := m.Screen(e.To); t == nil || t.Kind == KindExternal {
					continue
				}
				seen[e.To] = true
				next := &hop{prev: h, edge: e, at: e.To}
				if e.To == to.ID {
					var out []*Edge
					for x := next; x.edge != nil; x = x.prev {
						out = append([]*Edge{x.edge}, out...)
					}
					return out, nil
				}
				queue = append(queue, next)
			}
		}
		seen = map[string]bool{from.ID: true}
		queue = []*hop{{at: from.ID}}
	}
	return nil, fmt.Errorf("the map has no way from %q to %q", from.Names.Display, to.Names.Display)
}

func (m *Map) FromLaunch(to *Screen) ([]*Edge, error) {
	return m.Route(m.Root(), to)
}

func (m *Map) header() string {
	if m.Platform == "web" {
		return "url: " + strconv.Quote(m.App)
	}
	return "appId: " + m.App
}

type FlowStep struct {
	Text   string
	Assert bool
}

func (m *Map) Steps(edges []*Edge) []FlowStep {
	var out []FlowStep
	for _, s := range m.Start {
		out = append(out, FlowStep{Text: s})
	}
	if root := m.Root(); root != nil && root.Anchor != "" && !root.AnchorWeak {
		out = append(out, FlowStep{Text: "assertVisible: " + root.Anchor, Assert: true})
	}
	for _, e := range edges {
		for _, s := range e.Steps {
			out = append(out, FlowStep{Text: s})
		}
		if t := m.Screen(e.To); t != nil && t.Anchor != "" && t.Kind != KindExternal {
			out = append(out, FlowStep{Text: "assertVisible: " + t.Anchor, Assert: true})
		}
	}
	return out
}

func (m *Map) Flow(name string, edges []*Edge) string {
	var b strings.Builder
	b.WriteString(m.header() + "\n")
	if name != "" {
		b.WriteString("name: " + strconv.Quote(name) + "\n")
	}
	b.WriteString("---\n")
	for _, s := range m.Steps(edges) {
		b.WriteString("- " + s.Text + "\n")
	}
	return b.String()
}

var hasDigit = regexp.MustCompile(`\d`)

func (m *Map) Anchors() {
	titles := map[string]int{}
	for _, s := range m.Screens {
		if s.Names.Title != "" {
			titles[s.Names.Title]++
		}
	}
	under := func(s, top *Screen) bool {
		for hops := 0; s != nil && hops < 16; hops++ {
			if s.Parent == top.ID {
				return true
			}
			s = m.Screen(s.Parent)
		}
		return false
	}
	have := map[string]map[string]bool{}
	for _, s := range m.Screens {
		have[s.ID] = s.features()
	}
	for _, s := range m.Screens {
		s.Anchor, s.AnchorWeak = "", false
		if s.Kind == KindExternal {
			continue
		}
		core := map[string]bool{}
		for _, f := range s.Core {
			core[f] = true
		}
		elsewhere := func(feature string) int {
			n := 0
			for _, o := range m.Screens {
				if o != s && have[o.ID][feature] && !under(o, s) {
					n++
				}
			}
			return n
		}
		type cand struct {
			sel  string
			rank int
			top  int
		}
		var cands []cand
		for _, e := range s.Elements {
			if e.Feature == "" || !core[e.Feature] || e.Field || e.Kind == "Progress" || strings.HasPrefix(e.Feature, "rows:") {
				continue
			}
			others := elsewhere(e.Feature)
			rank := 0
			switch {
			case e.ID != "" && !e.Tappable:
				rank = 1
			case e.ID != "":
				rank = 2
			case e.Check != "":
				rank = 3
			default:
				continue
			}
			sel := e.Check
			if e.ID != "" {
				sel = "{id: " + strconv.Quote(regexp.QuoteMeta(e.ID)) + "}"
				if hasDigit.MatchString(e.ID) {
					rank += 3
				}
			}
			if others > 0 {
				rank += 10 * (others + 1)
			}
			cands = append(cands, cand{sel, rank, e.Top})
		}
		if t := s.Names.Title; t != "" && titles[t] == 1 && !s.TitleVaries {
			for _, e := range s.Elements {
				if e.Label == t && e.Check != "" && !e.Tappable {
					cands = append(cands, cand{e.Check, 4, e.Top})
					break
				}
			}
		}
		if len(cands) == 0 {
			continue
		}
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].rank != cands[j].rank {
				return cands[i].rank < cands[j].rank
			}
			return cands[i].top < cands[j].top
		})
		s.Anchor = cands[0].sel
		s.AnchorWeak = cands[0].rank >= 10
	}
}

func (m *Map) Finish() {
	m.Rename()
	m.Anchors()
}
