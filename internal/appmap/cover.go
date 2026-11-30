package appmap

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/elforama/testbuddy/internal/flow"
)

type Coverage struct {
	Screens    int      `json:"screens"`
	Covered    int      `json:"covered"`
	Edges      int      `json:"edges"`
	EdgesHit   int      `json:"edgesCovered"`
	Missing    []string `json:"missing"`
	Unresolved int      `json:"unresolved"`
	Taps       int      `json:"taps"`
}

func (c *Coverage) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "flows reach %d of %d screens and %d of %d edges", c.Covered, c.Screens, c.EdgesHit, c.Edges)
	if c.Unresolved > 0 {
		fmt.Fprintf(&b, " (%d of %d taps could not be followed on the map)", c.Unresolved, c.Taps)
	}
	b.WriteString("\n")
	for _, s := range c.Missing {
		fmt.Fprintf(&b, "not reached: %s\n", s)
	}
	return b.String()
}

func whole(pattern, text string) bool {
	if pattern == "" {
		return false
	}
	if pattern == text {
		return true
	}
	re, err := regexp.Compile("(?s)^(?:" + pattern + ")$")
	return err == nil && re.MatchString(text)
}

var flowVar = regexp.MustCompile(`\$\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}`)

func expand(text string, env map[string]string) string {
	return flowVar.ReplaceAllStringFunc(text, func(v string) string {
		if value, ok := env[flowVar.FindStringSubmatch(v)[1]]; ok {
			return value
		}
		return v
	})
}

func (m *Map) actionFor(s *Screen, sel *flow.Selector, env map[string]string) *Action {
	if sel == nil {
		return nil
	}
	id, text := expand(sel.ID, env), expand(sel.Text, env)
	if id == "" && text == "" {
		return nil
	}
	var first *Action
	for _, a := range s.Actions {
		if id != "" && !whole(id, a.ID) {
			continue
		}
		if text != "" && !whole(text, a.Label) && !whole(text, a.Hint) {
			continue
		}
		if a.To != "" {
			return a
		}
		if first == nil {
			first = a
		}
	}
	return first
}

func (m *Map) onlyScreenWith(sel *flow.Selector, env map[string]string) *Screen {
	var found *Screen
	for _, s := range m.Screens {
		if s.Kind == KindExternal || m.actionFor(s, sel, env) == nil {
			continue
		}
		if found != nil {
			return nil
		}
		found = s
	}
	return found
}

func (m *Map) Cover(flows []*flow.Flow) *Coverage {
	hitScreen := map[string]bool{}
	hitEdge := map[*Edge]bool{}
	cov := &Coverage{}
	var walk func(cmds []*flow.Command, at *Screen, env map[string]string) *Screen
	walk = func(cmds []*flow.Command, at *Screen, env map[string]string) *Screen {
		for _, c := range cmds {
			switch c.Name {
			case "launchApp":
				at = m.Root()
				if at != nil {
					hitScreen[at.ID] = true
				}
			case "runFlow", "repeat", "retry":
				inner := env
				if len(c.Env) > 0 {
					inner = map[string]string{}
					for k, v := range env {
						inner[k] = v
					}
					for _, kv := range c.Env {
						inner[kv.Key] = expand(kv.Value, env)
					}
				}
				at = walk(c.Commands, at, inner)
				if c.SubFlow != nil {
					at = walk(c.SubFlow.Commands, at, inner)
				}
			case "tapOn", "doubleTapOn", "longPressOn":
				cov.Taps++
				if at == nil {
					if at = m.onlyScreenWith(c.Selector, env); at != nil {
						hitScreen[at.ID] = true
					}
				}
				if at == nil {
					cov.Unresolved++
					continue
				}
				a := m.actionFor(at, c.Selector, env)
				if a == nil {
					at = nil
				}
				if a == nil || a.To == "" {
					cov.Unresolved++
					continue
				}
				for _, e := range m.EdgesFrom(at.ID) {
					if e.To == a.To && e.Label == a.Label {
						hitEdge[e] = true
					}
				}
				if t := m.Screen(a.To); t != nil && t.Kind != KindExternal {
					at = t
					hitScreen[t.ID] = true
				}
			case "back":
				if at == nil {
					continue
				}
				for _, e := range m.EdgesFrom(at.ID) {
					if e.Kind == "back" {
						hitEdge[e] = true
						if t := m.Screen(e.To); t != nil {
							at = t
							hitScreen[t.ID] = true
						}
						break
					}
				}
			}
		}
		return at
	}
	for _, f := range flows {
		env := map[string]string{}
		for _, kv := range f.Config.Env {
			env[kv.Key] = kv.Value
		}
		walk(f.Commands, nil, env)
	}
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		cov.Screens++
		if hitScreen[s.ID] {
			cov.Covered++
		} else {
			cov.Missing = append(cov.Missing, s.Names.Display)
		}
	}
	for _, e := range m.Edges {
		if e.Kind == "back" {
			continue
		}
		cov.Edges++
		if hitEdge[e] {
			cov.EdgesHit++
		}
	}
	return cov
}
