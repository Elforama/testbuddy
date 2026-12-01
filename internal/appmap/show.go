package appmap

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
)

func (m *Map) count() (screens, overlays, states, external int) {
	for _, s := range m.Screens {
		switch s.Kind {
		case KindOverlay:
			overlays++
		case KindState:
			states++
		case KindExternal:
			external++
		default:
			screens++
		}
	}
	return
}

var formNames = []struct{ form, one, many string }{
	{"sheet", "bottom sheet", "bottom sheets"}, {"menu", "menu", "menus"}, {"dialog", "dialog", "dialogs"},
	{"pop-up", "pop-up", "pop-ups"},
}

func (m *Map) forms() string {
	count := map[string]int{}
	for _, s := range m.Screens {
		if s.Kind == KindOverlay && s.Form != "" {
			count[s.Form]++
		}
	}
	var parts []string
	for _, f := range formNames {
		switch n := count[f.form]; {
		case n == 1:
			parts = append(parts, "1 "+f.one)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, f.many))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func (m *Map) Headline() string {
	sc, ov, st, ex := m.count()
	pending, unreachable := 0, 0
	for _, s := range m.Screens {
		pending += s.Pending()
		if s.Unreachable != "" {
			unreachable++
		}
	}
	line := fmt.Sprintf("%s %s: %d screens, %d overlays%s, %d states, %d edges", m.Platform, m.App, sc, ov, m.forms(), st, len(m.Edges))
	if ex > 0 {
		line += fmt.Sprintf(", %d links out of the app", ex)
	}
	if pending > 0 {
		line += fmt.Sprintf(", %d actions not tried yet", pending)
	}
	if unreachable > 0 {
		line += fmt.Sprintf(", %d screens it could not get back to", unreachable)
	}
	return line
}

func (m *Map) Summary(edges bool) string {
	var b strings.Builder
	b.WriteString(m.Headline() + "\n")
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		kind := ""
		if s.Kind != KindScreen {
			kind = " [" + s.Kind + "]"
		}
		for _, f := range formNames {
			if s.Kind == KindOverlay && s.Form == f.form {
				kind = " [" + f.one + "]"
			}
		}
		aka := ""
		if len(s.Names.Aliases) > 0 {
			aka = "  aka " + strings.Join(s.Names.Aliases, ", ")
		}
		fmt.Fprintf(&b, "%-4s %s%s%s\n", s.ID, s.Names.Display, kind, aka)
		if !edges {
			continue
		}
		for _, e := range m.EdgesFrom(s.ID) {
			if e.To == e.From {
				continue
			}
			t := m.Screen(e.To)
			if t == nil {
				continue
			}
			fmt.Fprintf(&b, "       %s %q -> %s %s\n", e.Kind, e.Label, t.ID, t.Names.Display)
		}
	}
	return b.String()
}

func (m *Map) Detail(s *Screen) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s [%s, depth %d]\n", s.ID, s.Names.Display, s.Kind, s.Depth)
	if names := s.Names.All(); len(names) > 1 {
		fmt.Fprintf(&b, "also called: %s\n", strings.Join(names[1:], ", "))
	}
	if p := m.Screen(s.Parent); p != nil {
		fmt.Fprintf(&b, "over: %s %s\n", p.ID, p.Names.Display)
	}
	if s.Anchor != "" {
		weak := ""
		if s.AnchorWeak {
			weak = " (also on other screens)"
		}
		fmt.Fprintf(&b, "anchor: %s%s\n", s.Anchor, weak)
	}
	if s.Unreachable != "" {
		fmt.Fprintf(&b, "could not get back to it: %s\n", firstLine(s.Unreachable))
	}
	var from []string
	for _, e := range m.Edges {
		if o := m.Screen(e.From); e.To == s.ID && e.From != s.ID && e.Kind != "back" && o != nil {
			via := fmt.Sprintf("%s %q", e.Kind, e.Label)
			if e.Label == "" && len(e.Steps) > 0 {
				via = e.Steps[len(e.Steps)-1]
			}
			from = append(from, fmt.Sprintf("%s %s (%s)", o.ID, o.Names.Display, via))
		}
	}
	if len(from) > 5 {
		from = append(from[:5:5], fmt.Sprintf("and %d more", len(from)-5))
	}
	if len(from) > 0 {
		fmt.Fprintf(&b, "reached from: %s\n", strings.Join(from, ", "))
	}
	b.WriteString("path from launch:\n")
	for _, st := range append(append([]string(nil), m.Start...), s.Path...) {
		fmt.Fprintf(&b, "  - %s\n", st)
	}
	b.WriteString("actions:\n")
	folded := map[string][]string{}
	var order []string
	for _, a := range s.Actions {
		if a.Status == StatusSampled || a.Status == StatusInherited {
			key := a.Status
			if t := m.Screen(a.To); t != nil {
				key += " -> " + t.ID + " " + t.Names.Display
			}
			if folded[key] == nil {
				order = append(order, key)
			}
			folded[key] = append(folded[key], strconv.Quote(a.Label))
			continue
		}
		line := fmt.Sprintf("  %-9s %s %q", a.Status, a.Kind, a.Label)
		if t := m.Screen(a.To); t != nil && a.Status == StatusDone {
			if t.ID == s.ID {
				line += " -> stays here"
			} else {
				line += " -> " + t.ID + " " + t.Names.Display
			}
			line += "  " + a.Selector
		}
		if (a.Status == StatusFailed || a.Status == StatusGone) && a.Note != "" {
			line += " (" + firstLine(a.Note) + ")"
		}
		b.WriteString(line + "\n")
	}
	for _, key := range order {
		labels := folded[key]
		shown := labels
		if len(shown) > 3 {
			shown = append(shown[:3:3], "...")
		}
		fmt.Fprintf(&b, "  %d %s: %s\n", len(labels), key, strings.Join(shown, ", "))
	}
	b.WriteString("screen:\n")
	for _, l := range strings.Split(strings.TrimRight(s.Listing, "\n"), "\n") {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

func (m *Map) HTML() string {
	esc := html.EscapeString
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	fmt.Fprintf(&b, "<title>tb map: %s</title>", esc(m.App))
	b.WriteString(`<style>
:root{--bg:#fff;--fg:#1c1c1e;--muted:#6b6b70;--line:#d9d9de;--card:#f6f6f8;--accent:#0a66d8;--overlay:#8a4fd3;--state:#b8730a}
@media (prefers-color-scheme: dark){:root{--bg:#141416;--fg:#ececf0;--muted:#9a9aa2;--line:#34343a;--card:#1d1d21;--accent:#5aa2ff;--overlay:#b58cf0;--state:#e0a340}}
body{background:var(--bg);color:var(--fg);font:14px/1.45 -apple-system,system-ui,sans-serif;margin:0;padding:16px}
h1{font-size:18px;margin:0 0 4px}p.head{color:var(--muted);margin:0 0 16px}
svg{max-width:100%;height:auto;border:1px solid var(--line);border-radius:8px;background:var(--card)}
svg text{font:11px -apple-system,system-ui,sans-serif;fill:var(--fg)}svg line{stroke:var(--line);stroke-width:1}
svg rect{fill:var(--bg);stroke:var(--accent);rx:5}svg rect.overlay{stroke:var(--overlay)}svg rect.state{stroke:var(--state)}
section{border:1px solid var(--line);border-radius:8px;padding:12px;margin:12px 0;background:var(--card)}
section h2{font-size:15px;margin:0 0 6px}section h2 small{color:var(--muted);font-weight:normal}
pre{overflow-x:auto;background:var(--bg);border:1px solid var(--line);border-radius:6px;padding:8px;font-size:12px}
a{color:var(--accent);text-decoration:none}ul{margin:4px 0;padding-left:20px}code{font-size:12px}
</style></head><body>`)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"head\">%s. Mapped %s.</p>", esc(m.App), esc(m.Headline()), m.Updated.Format("2006-01-02 15:04"))
	byDepth := map[int][]*Screen{}
	maxDepth, maxRows := 0, 0
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		byDepth[s.Depth] = append(byDepth[s.Depth], s)
		maxDepth = max(maxDepth, s.Depth)
		maxRows = max(maxRows, len(byDepth[s.Depth]))
	}
	const colW, rowH, boxW, boxH = 210, 30, 180, 22
	pos := map[string][2]int{}
	for d := 0; d <= maxDepth; d++ {
		for i, s := range byDepth[d] {
			pos[s.ID] = [2]int{10 + d*colW, 10 + i*rowH}
		}
	}
	fmt.Fprintf(&b, "<svg viewBox=\"0 0 %d %d\" xmlns=\"http://www.w3.org/2000/svg\">", 20+(maxDepth+1)*colW, 20+maxRows*rowH)
	for _, e := range m.Edges {
		p, ok1 := pos[e.From]
		q, ok2 := pos[e.To]
		if !ok1 || !ok2 || e.From == e.To || e.Kind == "back" || q[0] <= p[0] {
			continue
		}
		fmt.Fprintf(&b, "<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\"/>", p[0]+boxW, p[1]+boxH/2, q[0], q[1]+boxH/2)
	}
	ids := make([]string, 0, len(pos))
	for id := range pos {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := m.Screen(id)
		p := pos[id]
		name := []rune(s.Names.Display)
		if len(name) > 27 {
			name = append(name[:26], '…')
		}
		fmt.Fprintf(&b, "<a href=\"#%s\"><rect class=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"/><text x=\"%d\" y=\"%d\">%s</text></a>",
			s.ID, s.Kind, p[0], p[1], boxW, boxH, p[0]+6, p[1]+15, esc(string(name)))
	}
	b.WriteString("</svg>")
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		fmt.Fprintf(&b, "<section id=\"%s\"><h2>%s <small>%s, %s, depth %d</small></h2>", s.ID, esc(s.Names.Display), s.ID, s.Kind, s.Depth)
		if names := s.Names.All(); len(names) > 1 {
			fmt.Fprintf(&b, "<div>Also called: %s</div>", esc(strings.Join(names[1:], ", ")))
		}
		if s.Anchor != "" {
			fmt.Fprintf(&b, "<div>Anchor: <code>%s</code></div>", esc(s.Anchor))
		}
		b.WriteString("<ul>")
		for _, e := range m.EdgesFrom(s.ID) {
			t := m.Screen(e.To)
			if t == nil || e.To == e.From {
				continue
			}
			if t.Kind == KindExternal {
				fmt.Fprintf(&b, "<li>%s %s leaves the app (%s)</li>", esc(e.Kind), esc(quoted(e.Label)), esc(t.Route))
				continue
			}
			fmt.Fprintf(&b, "<li>%s %s leads to <a href=\"#%s\">%s</a></li>", esc(e.Kind), esc(quoted(e.Label)), t.ID, esc(t.Names.Display))
		}
		b.WriteString("</ul>")
		fmt.Fprintf(&b, "<pre>%s</pre></section>", esc(s.Listing))
	}
	b.WriteString("</body></html>\n")
	return b.String()
}
