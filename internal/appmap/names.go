package appmap

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/elforama/testbuddy/internal/look"
)

var notTitles = map[string]bool{"back": true, "close": true, "cancel": true, "done": true, "menu": true, "ok": true}

func titleWorthy(label string) bool {
	if label == "" || len([]rune(label)) > 48 || notTitles[strings.ToLower(label)] || strings.HasSuffix(strings.TrimSpace(label), ":") {
		return false
	}
	letters := 0
	for _, r := range label {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2
}

func onScreen(e *look.Element) bool { return e.Bounds[1]+e.Bounds[3] >= 0 }

func notTitlePlaces(l *look.Listing) map[int]bool {
	byRef := map[int]*look.Element{}
	for _, e := range l.Elements {
		byRef[e.Ref] = e
	}
	skip := map[int]bool{}
	var walk func(blocks []*look.Block, inElement, tabs bool)
	walk = func(blocks []*look.Block, inElement, tabs bool) {
		for _, b := range blocks {
			if b.Ref != 0 {
				if inElement || tabs {
					skip[b.Ref] = true
				}
				e := byRef[b.Ref]
				walk(b.Children, inElement || e == nil || e.Tappable, false)
				continue
			}
			tappable := 0
			for _, c := range b.Children {
				if e := byRef[c.Ref]; e != nil && e.Tappable && !backLike.MatchString(e.Label) && !backLike.MatchString(e.ID) {
					tappable++
				}
			}
			walk(b.Children, inElement, b.Layout == "row" && tappable >= 2)
		}
	}
	walk(l.Blocks, false, false)
	return skip
}

func Title(l *look.Listing, only map[int]bool) string {
	skip := notTitlePlaces(l)
	system := func(e *look.Element) bool {
		band := l.Platform != "web" && l.Height > 0 && e.Bounds[1] >= 0 && e.Bounds[3]*100 < l.Height*6
		return sheetMark.MatchString(e.Label) || sheetMark.MatchString(e.ID) || band
	}
	use := func(e *look.Element) bool {
		return (only == nil || only[e.Ref]) && e.Covered == "" && onScreen(e) && titleWorthy(e.Label) && !system(e)
	}
	for _, e := range l.Elements {
		if e.Kind == "Heading" && use(e) {
			return e.Label
		}
	}
	if only == nil {
		if bar := besideBack(l, use); bar != "" {
			return bar
		}
	}
	var best *look.Element
	first := l.Height
	for _, e := range l.Elements {
		if e.Covered == "" && onScreen(e) && !system(e) && e.Bounds[1] < first {
			first = e.Bounds[1]
		}
	}
	limit := first + l.Height/4
	if only != nil {
		limit = l.Height
	}
	for _, e := range l.Elements {
		if e.Tappable || isField(e.Kind) || !use(e) || skip[e.Ref] || (e.Kind != "Text" && e.Kind != "View") || inSelected(e) {
			continue
		}
		if e.Bounds[1] > limit {
			continue
		}
		if best == nil || e.Bounds[1] < best.Bounds[1] {
			best = e
		}
	}
	if best == nil && only == nil {
		for _, e := range l.Elements {
			if e.Tappable && e.Kind == "Button" && e.ID == "" && e.Bounds[0]*2 < l.Width && use(e) && !inSelected(e) && e.Bounds[1] <= limit &&
				(best == nil || e.Bounds[1] < best.Bounds[1]) {
				best = e
			}
		}
	}
	if best != nil {
		return best.Label
	}
	return ""
}

func besideBack(l *look.Listing, use func(*look.Element) bool) string {
	for _, b := range l.Elements {
		if !b.Tappable || !(backLike.MatchString(b.Label) || backLike.MatchString(b.ID)) || b.Bounds[1] > l.Height/4 {
			continue
		}
		var best *look.Element
		for _, e := range l.Elements {
			cy := (e.Bounds[1] + e.Bounds[3]) / 2
			if isField(e.Kind) && e != b && e.Covered == "" && onScreen(e) && cy >= b.Bounds[1] && cy <= b.Bounds[3] && e.Bounds[0] >= b.Bounds[2] {
				if hint := fieldHint(l, e); titleWorthy(hint) && (best == nil || e.Bounds[0] < best.Bounds[0]) {
					return hint
				}
				continue
			}
			if e == b || cy < b.Bounds[1] || cy > b.Bounds[3] || e.Bounds[0] < b.Bounds[2] || !use(e) || isField(e.Kind) || inControl(l, e) {
				continue
			}
			if e.Kind != "Text" && e.Kind != "View" && e.Kind != "Button" {
				continue
			}
			if e.Tappable && (e.ID != "" || e.Bounds[0]*2 > l.Width) {
				continue
			}
			if best == nil || e.Bounds[0] < best.Bounds[0] {
				best = e
			}
		}
		if best != nil {
			return best.Label
		}
	}
	return ""
}

func fieldHint(l *look.Listing, f *look.Element) string {
	if f.Hint != "" || f.Node == nil {
		return f.Hint
	}
	for _, e := range l.Elements {
		if e.Node != nil && e.Node.Parent == f.Node && e.Label != "" {
			return e.Label
		}
	}
	return ""
}

func inControl(l *look.Listing, e *look.Element) bool {
	if e.Node == nil {
		return false
	}
	for n := e.Node.Parent; n != nil; n = n.Parent {
		if n.Clickable && n.Bounds.W()*10 < l.Width*6 {
			return true
		}
	}
	return false
}

func inSelected(e *look.Element) bool {
	if e.Node == nil {
		return false
	}
	for n := e.Node; n != nil; n = n.Parent {
		if n.Selected {
			return true
		}
	}
	return false
}

func Headings(l *look.Listing, only map[int]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range l.Elements {
		if e.Kind != "Heading" || e.Covered != "" || !onScreen(e) || !titleWorthy(e.Label) || (only != nil && !only[e.Ref]) || seen[e.Label] {
			continue
		}
		seen[e.Label] = true
		out = append(out, e.Label)
		if len(out) == 4 {
			break
		}
	}
	return out
}

func tidy(label string) string {
	return strings.TrimRight(label, " ,;:·›»>→…")
}

func routeName(route string) string {
	route = strings.TrimSuffix(route, "/")
	if i := strings.LastIndexAny(route, "/#."); i >= 0 {
		route = route[i+1:]
	}
	for _, suffix := range []string{"Activity", "Fragment", "ViewController", "Screen"} {
		if strings.HasSuffix(route, suffix) && len(route) > len(suffix) {
			route = strings.TrimSuffix(route, suffix)
		}
	}
	if route == ":n" {
		return ""
	}
	return route
}

func (m *Map) Rename() {
	used := map[string]bool{}
	claim := func(name string) string {
		base := name
		for i := 2; used[nameKey(name)]; i++ {
			name = fmt.Sprintf("%s (%d)", base, i)
		}
		used[nameKey(name)] = true
		return name
	}
	free := func(name string) bool { return name != "" && !used[nameKey(name)] }
	for _, s := range m.Screens {
		s.Names.Route = routeName(s.Route)
		if s.Kind == KindExternal {
			s.Names.Display = claim("outside the app: " + s.Route)
			continue
		}
		if len(s.Names.Given) > 0 {
			s.Names.Display = claim(s.Names.Given[0])
			continue
		}
		parent := m.Screen(s.Parent)
		if parent != nil && s.Kind != KindScreen {
			own := s.Names.Via
			if s.Names.Title != "" && s.Names.Title != parent.Names.Title {
				own = s.Names.Title
			}
			if backLike.MatchString(own) && s.Names.Title != "" {
				own = s.Names.Title
			}
			if own == "" {
				own = s.Kind
			}
			s.Names.Display = claim(parent.Names.Display + " / " + own)
			continue
		}
		if s.TitleVaries {
			name := "item"
			for _, e := range m.Edges {
				if from := m.Screen(e.From); e.To == s.ID && from != nil && from != s && from.Names.Display != "" {
					name = from.Names.Display + " item"
					break
				}
			}
			s.Names.Display = claim(name)
			continue
		}
		picked := ""
		options := []string{s.Names.Title}
		if len(s.Names.Headings) <= 2 {
			options = append(options, s.Names.Headings...)
		}
		via := s.Names.Via
		if backLike.MatchString(via) {
			via = ""
		}
		for _, c := range append(options, via, s.Names.Route) {
			if free(c) {
				picked = c
				break
			}
		}
		if picked == "" {
			switch {
			case s.Names.Title != "" && via != "" && !strings.EqualFold(s.Names.Title, via):
				picked = s.Names.Title + " (" + via + ")"
			case s.Names.Title != "":
				picked = s.Names.Title
			case via != "":
				picked = via
			default:
				picked = "screen " + s.ID
			}
		}
		s.Names.Display = claim(picked)
	}
}

var wordSplit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

var fillerWords = map[string]bool{"the": true, "screen": true, "page": true, "view": true, "a": true, "an": true, "of": true, "to": true, "on": true}

func words(s string) []string {
	var out []string
	spaced := regexp.MustCompile(`([a-z0-9])([A-Z])`).ReplaceAllString(s, "$1 $2")
	for _, w := range wordSplit.Split(strings.ToLower(spaced), -1) {
		if w != "" && !fillerWords[w] {
			out = append(out, w)
		}
	}
	return out
}

func nameScore(query, name string) float64 {
	q, n := words(query), words(name)
	if len(q) == 0 || len(n) == 0 {
		return 0
	}
	if strings.Join(q, "") == strings.Join(n, "") {
		return 1
	}
	in := map[string]bool{}
	for _, w := range n {
		in[w] = true
	}
	hit := 0
	for _, w := range q {
		if in[w] {
			hit++
			continue
		}
		for _, x := range n {
			if len(w) >= 3 && (strings.HasPrefix(x, w) || strings.HasPrefix(w, x) && len(x) >= 3) {
				hit++
				break
			}
		}
	}
	if hit == 0 {
		return 0
	}
	if hit == len(q) {
		return 0.6 + 0.3*float64(len(q))/float64(len(n))
	}
	return 0.5 * float64(hit) / float64(len(q))
}

type Hit struct {
	Screen *Screen `json:"-"`
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Score  float64 `json:"score"`
	Why    string  `json:"why"`
}

func (m *Map) Find(query string) []Hit {
	var hits []Hit
	shown := map[string]string{}
	for _, s := range m.Screens {
		shown[strings.ToLower(s.Names.Display)] = s.ID
	}
	for _, s := range m.Screens {
		if strings.EqualFold(s.ID, strings.TrimSpace(query)) {
			return []Hit{{Screen: s, ID: s.ID, Name: s.Names.Display, Score: 1, Why: "id"}}
		}
	}
	for _, s := range m.Screens {
		for _, a := range s.Names.Aliases {
			if sameName(query, a) {
				return []Hit{{Screen: s, ID: s.ID, Name: s.Names.Display, Score: 1, Why: "alias " + quoted(a)}}
			}
		}
	}
	for _, s := range m.Screens {
		best, why := 0.0, ""
		for _, n := range s.Names.All() {
			sc := nameScore(query, n)
			if owner, taken := shown[strings.ToLower(n)]; taken && owner != s.ID {
				sc *= 0.8
			}
			if sc > best {
				best, why = sc, "name "+quoted(n)
			}
		}
		for _, e := range s.Elements {
			for _, text := range []string{e.Label, e.ID} {
				if sc := 0.55 * nameScore(query, text); sc > best {
					best, why = sc, "has "+e.Kind+" "+quoted(text)
				}
			}
		}
		if best >= 0.25 {
			hits = append(hits, Hit{Screen: s, ID: s.ID, Name: s.Names.Display, Score: best, Why: why})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Screen.Depth < hits[j].Screen.Depth
	})
	if len(hits) > 8 {
		hits = hits[:8]
	}
	return hits
}

func quoted(s string) string { return fmt.Sprintf("%q", s) }

type Ambiguous struct {
	Query   string
	Hits    []Hit
	Screens []*Screen
}

const shownCandidates = 40

func (a *Ambiguous) Candidates() []*Screen {
	if len(a.Hits) == 0 {
		return a.Screens
	}
	var out []*Screen
	for _, h := range a.Hits {
		out = append(out, h.Screen)
	}
	return out
}

func (a *Ambiguous) Error() string {
	var b strings.Builder
	if len(a.Hits) == 0 {
		fmt.Fprintf(&b, "no screen called %q in the map. The screens, closest first:\n", a.Query)
	} else {
		fmt.Fprintf(&b, "%q could be several screens:\n", a.Query)
	}
	cands := a.Candidates()
	for i, s := range cands {
		if i == shownCandidates {
			fmt.Fprintf(&b, "  and %d more: tb map show lists them\n", len(cands)-i)
			break
		}
		b.WriteString("  " + candidateLine(s) + "\n")
	}
	fmt.Fprintf(&b, "Use the id of the one you mean, then tb map alias %q --screen <id> so this name finds it next time", a.Query)
	return b.String()
}

func candidateLine(s *Screen) string {
	line := s.ID + "  " + s.Names.Display
	if len(s.Names.Aliases) > 0 {
		line += "  aka " + strings.Join(s.Names.Aliases, ", ")
	}
	var labels []string
	seen := map[string]bool{}
	for _, e := range s.Elements {
		if !e.Tappable || e.Label == "" || seen[e.Label] || backLike.MatchString(e.Label) {
			continue
		}
		seen[e.Label] = true
		label := e.Label
		if r := []rune(label); len(r) > 30 {
			label = string(r[:29]) + "…"
		}
		labels = append(labels, label)
		if len(labels) == 3 {
			break
		}
	}
	if len(labels) > 0 {
		line += "  (" + strings.Join(labels, ", ") + ")"
	}
	return line
}

func (m *Map) Resolve(query string) (*Screen, error) {
	hits := m.Find(query)
	if len(hits) == 0 || hits[0].Score < 0.6 {
		return nil, &Ambiguous{Query: query, Screens: m.closest(hits)}
	}
	top := hits[0]
	clear := len(hits) == 1 || top.Score-hits[1].Score >= 0.1
	if top.Score >= 0.6 && clear {
		return top.Screen, nil
	}
	return nil, &Ambiguous{Query: query, Hits: hits}
}

func (m *Map) closest(hits []Hit) []*Screen {
	var out []*Screen
	seen := map[*Screen]bool{}
	for _, h := range hits {
		seen[h.Screen] = true
		out = append(out, h.Screen)
	}
	for _, s := range m.Screens {
		if s.Kind == KindScreen && !seen[s] {
			out = append(out, s)
		}
	}
	return out
}

func nameKey(s string) string {
	if k := strings.Join(words(s), ""); k != "" {
		return k
	}
	return strings.ToLower(strings.TrimSpace(s))
}

func sameName(a, b string) bool { return nameKey(a) == nameKey(b) }

var idShaped = regexp.MustCompile(`(?i)^s\d+$`)

func (m *Map) AddAliases(s *Screen, names []string) ([]string, error) {
	for _, n := range names {
		if idShaped.MatchString(strings.TrimSpace(n)) {
			return nil, fmt.Errorf("%q looks like a screen id: an alias cannot, or a later screen with that id would hide it", n)
		}
	}
	for _, n := range names {
		for _, o := range m.Screens {
			if o == s {
				continue
			}
			if sameName(n, o.ID) {
				return nil, fmt.Errorf("%q is the id of %s %q: an alias cannot be a screen id", n, o.ID, o.Names.Display)
			}
			for _, taken := range o.Names.All() {
				if sameName(n, taken) {
					return nil, fmt.Errorf("%q already names %s %q: an alias must name one screen", n, o.ID, o.Names.Display)
				}
			}
		}
	}
	var added []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if len(words(n)) == 0 {
			continue
		}
		known := false
		for _, have := range append(s.Names.All(), added...) {
			if sameName(n, have) {
				known = true
				break
			}
		}
		if !known {
			added = append(added, n)
		}
	}
	s.Names.Aliases = append(s.Names.Aliases, added...)
	return added, nil
}

func (s *Screen) RemoveAliases(names []string) []string {
	var kept, gone []string
	for _, a := range s.Names.Aliases {
		drop := false
		for _, n := range names {
			if sameName(a, n) {
				drop = true
				break
			}
		}
		if drop {
			gone = append(gone, a)
		} else {
			kept = append(kept, a)
		}
	}
	s.Names.Aliases = kept
	return gone
}

func (m *Map) FindAction(s *Screen, query string) (*Action, error) {
	var best *Action
	bestScore, ties := 0.0, 0
	for _, a := range s.Actions {
		if a.Field {
			continue
		}
		sc := nameScore(query, a.Label)
		if id := nameScore(query, a.ID); id > sc {
			sc = id
		}
		if strings.TrimSpace(query) == a.Selector {
			sc = 1
		}
		switch {
		case sc > bestScore:
			best, bestScore, ties = a, sc, 1
		case sc == bestScore && sc > 0:
			ties++
		}
	}
	if best == nil || bestScore < 0.6 {
		var have []string
		for _, a := range s.Actions {
			if !a.Field && a.Label != "" {
				have = append(have, quoted(a.Label))
			}
		}
		return nil, fmt.Errorf("no action called %q on %q; it has %s", query, s.Names.Display, strings.Join(have, ", "))
	}
	if ties > 1 {
		return nil, fmt.Errorf("%q matches %d actions on %q: use its id or selector", query, ties, s.Names.Display)
	}
	return best, nil
}
