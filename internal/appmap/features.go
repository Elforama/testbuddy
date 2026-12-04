package appmap

import (
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/elforama/testbuddy/internal/look"
)

const (
	SameScreen     = 0.80
	ExpectedScreen = 0.55
	PartOfScreen   = 0.70
	rowsInList     = 4
	rowsAnywhere   = 8
	rowsOfAFamily  = 6
)

type View struct {
	Features []string
	ByRef    map[int]string
	Group    map[int]string
	Shape    map[int]string
	Title    string
	Headings []string
	Route    string
	Modal    bool
	Overlay  string
}

var digitRun = regexp.MustCompile(`\d+`)

const normCut = 40

func norm(s string) string {
	s = normWhole(s)
	r := []rune(s)
	if len(r) > normCut {
		s = string(r[:normCut])
	}
	return s
}

func normWhole(s string) string {
	return digitRun.ReplaceAllString(strings.Join(strings.Fields(s), " "), "0")
}

var lastPart = regexp.MustCompile(`[-_.:/][^-_.:/]+$`)

var uuidEnd = regexp.MustCompile(`([-_.:/])[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

var wholeUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func family(id string) string {
	if wholeUUID.MatchString(id) {
		return "<uuid>*"
	}
	if loc := uuidEnd.FindStringSubmatchIndex(id); loc != nil && loc[0] > 0 {
		return id[:loc[0]+1] + "*"
	}
	if loc := lastPart.FindStringIndex(id); loc != nil && loc[0] > 0 {
		return id[:loc[0]+1] + "*"
	}
	return id
}

func isField(kind string) bool {
	return kind == "Field" || kind == "SecureField" || kind == "SearchField"
}

func ownID(e *look.Element, ids map[string]int) string {
	if e.ID != "" {
		return e.ID
	}
	if e.Node != nil && e.Node.ID != "" && ids[e.Node.ID] == 1 {
		return look.ShortID(e.Node.ID)
	}
	return ""
}

func idCounts(l *look.Listing) map[string]int {
	ids := map[string]int{}
	if l.Screen == nil {
		return ids
	}
	for _, n := range l.Screen.Nodes {
		if n.ID != "" {
			ids[n.ID]++
		}
	}
	return ids
}

func elementFeature(e *look.Element, ids map[string]int) string {
	switch id := ownID(e, ids); {
	case id != "":
		return "#" + norm(id)
	case e.Tappable || isField(e.Kind):
		label := e.Label
		if label == "" {
			label = e.Hint
		}
		if label == "" {
			return ""
		}
		return e.Kind + ":" + norm(label)
	case e.Kind == "Heading" && e.Label != "":
		return "Heading:" + norm(e.Label)
	}
	return ""
}

var sheetMark = regexp.MustCompile(`(?i)^(sheet grabber|drag handle|dismiss popup)$|^PopoverDismissRegion$|(^|[_.:/])(design_)?bottom_?sheet$`)

func overlayForm(l *look.Listing) string {
	if l.Dialog != "" {
		return "dialog"
	}
	for _, e := range l.Elements {
		if sheetMark.MatchString(e.Label) || sheetMark.MatchString(e.ID) {
			return "sheet"
		}
	}
	if l.Screen != nil {
		own := 0
		form := ""
		for _, w := range l.Screen.Windows {
			if w.Type == "app" && w.Package == l.App && len(w.Nodes) > 0 {
				own++
			}
			for _, n := range w.Nodes {
				c := n.ShortClass()
				switch {
				case strings.HasSuffix(c, "BottomSheetDialog") || strings.HasSuffix(c, "BottomSheetDragHandleView") || sheetMark.MatchString(n.ID):
					return "sheet"
				case c == "Alert" || strings.HasSuffix(c, "AlertDialog") || strings.HasSuffix(c, "AlertController"):
					form = "dialog"
				}
			}
		}
		if form != "" {
			return form
		}
		if own >= 2 {
			top, area := -1, 0
			for i, w := range l.Screen.Windows {
				if a := w.Bounds.W() * w.Bounds.H(); w.Type == "app" && w.Package == l.App && len(w.Nodes) > 0 && (top < 0 || a < area) {
					top, area = i, a
				}
			}
			if bySize(l, func(e *look.Element) bool { return e.Node != nil && e.Node.Window == top }) == "menu" {
				return "menu"
			}
			return "dialog"
		}
	}
	if l.Platform == "web" {
		return ""
	}
	return bySize(l, func(*look.Element) bool { return true })
}

const fewElements = 12

func bySize(l *look.Listing, in func(*look.Element) bool) string {
	if l.Width == 0 || l.Height == 0 {
		return ""
	}
	left, top, right, bottom, tappable, text, n := l.Width, l.Height, 0, 0, false, false, 0
	for _, e := range l.Elements {
		if e.Covered != "" || e.Bounds[2] <= e.Bounds[0] || !in(e) {
			continue
		}
		n++
		left, top = min(left, e.Bounds[0]), min(top, e.Bounds[1])
		right, bottom = max(right, e.Bounds[2]), max(bottom, e.Bounds[3])
		tappable = tappable || e.Tappable
		text = text || (!e.Tappable && e.Kind == "Text")
	}
	if tappable && n <= fewElements && (right-left)*100 < l.Width*85 && (bottom-top)*100 < l.Height*70 {
		if text {
			return "dialog"
		}
		return "menu"
	}
	return ""
}

func Extract(l *look.Listing) *View {
	v := &View{ByRef: map[int]string{}, Group: map[int]string{}, Shape: map[int]string{}}
	ids := idCounts(l)
	byRef := map[int]*look.Element{}
	for _, e := range l.Elements {
		byRef[e.Ref] = e
		if e.Covered == "modal" {
			v.Modal = true
		}
	}
	if l.Dialog != "" {
		v.Modal = true
	}
	if l.Screen != nil {
		own := 0
		for _, w := range l.Screen.Windows {
			if w.Type == "app" && w.Package == l.App && len(w.Nodes) > 0 {
				own++
			}
		}
		if own >= 2 {
			v.Modal = true
		}
	}
	if first, any := l.Height, false; l.Height > 0 {
		for _, e := range l.Elements {
			if e.Covered == "" {
				any = true
				first = min(first, e.Bounds[1])
			}
		}
		if any && first > l.Height/5 {
			v.Modal = true
		}
	}
	v.Overlay = overlayForm(l)
	if v.Overlay == "" && v.Modal {
		v.Overlay = "pop-up"
	}
	v.Modal = v.Overlay != ""
	collapsed := map[int]string{}
	var shape func(b *look.Block, loose bool) string
	shape = func(b *look.Block, loose bool) string {
		var s string
		if b.Ref != 0 {
			e := byRef[b.Ref]
			if e == nil {
				return "?"
			}
			s = e.Kind
			switch {
			case e.ID != "" && loose:
				s += "#" + family(e.ID)
			case e.ID != "":
				s += "#" + norm(e.ID)
			case e.Tappable:
				s += ":*"
			}
		} else {
			s = b.Layout
		}
		if len(b.Children) > 0 && !loose {
			parts := make([]string, len(b.Children))
			for i, c := range b.Children {
				parts[i] = shape(c, loose)
			}
			s += "(" + strings.Join(parts, ",") + ")"
		}
		return s
	}
	var refs func(b *look.Block, out *[]int)
	refs = func(b *look.Block, out *[]int) {
		if b.Ref != 0 {
			*out = append(*out, b.Ref)
		}
		for _, c := range b.Children {
			refs(c, out)
		}
	}
	var walk func(blocks []*look.Block, scrolls bool)
	walk = func(blocks []*look.Block, scrolls bool) {
		count := map[string]int{}
		shapes := make([]string, len(blocks))
		for i, b := range blocks {
			shapes[i] = shape(b, false)
			count[shapes[i]]++
		}
		families := map[string]int{}
		for _, b := range blocks {
			if e := byRef[b.Ref]; e != nil && e.Tappable && e.ID != "" && family(e.ID) != e.ID {
				families[shape(b, true)]++
			}
		}
		for i, b := range blocks {
			if e := byRef[b.Ref]; e != nil && e.Tappable && len(b.Children) > 0 {
				v.Shape[b.Ref] = shapes[i]
			}
			n := count[shapes[i]]
			if e := byRef[b.Ref]; n < rowsInList && e != nil && e.Tappable && e.ID != "" && families[shape(b, true)] >= rowsOfAFamily {
				v.Group[b.Ref] = shape(b, true)
			}
			if n >= rowsInList {
				var in []int
				refs(b, &in)
				for _, r := range in {
					v.Group[r] = shapes[i]
				}
				if !strings.Contains(shapes[i], "#") && (n >= rowsAnywhere || scrolls) {
					for _, r := range in {
						collapsed[r] = shapes[i]
					}
					continue
				}
			}
			if len(b.Children) > 0 {
				walk(b.Children, b.Scrollable && b.More != nil)
			}
		}
	}
	walk(l.Blocks, l.More != nil)
	set := map[string]bool{}
	var texts []string
	for _, e := range l.Elements {
		if s, ok := collapsed[e.Ref]; ok {
			f := "rows:" + s
			set[f] = true
			v.ByRef[e.Ref] = f
			continue
		}
		f := elementFeature(e, ids)
		if f == "" {
			if e.Label != "" && len(texts) < 12 {
				texts = append(texts, "Text:"+norm(e.Label))
			}
			continue
		}
		set[f] = true
		v.ByRef[e.Ref] = f
	}
	v.Title = Title(l, nil)
	v.Headings = Headings(l, nil)
	if len(set) < 2 {
		for _, t := range texts {
			set[t] = true
		}
	}
	if l.Platform == "web" {
		v.Route = webRoute(l.App)
		if v.Route != "" {
			set["route:"+v.Route] = true
		}
	}
	if l.Dialog != "" {
		set["window:dialog"] = true
	}
	for f := range set {
		v.Features = append(v.Features, f)
	}
	sort.Strings(v.Features)
	return v
}

func webRoute(app string) string {
	u, err := url.Parse(app)
	if err != nil || u.Host == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		if digitRun.MatchString(p) && len(digitRun.ReplaceAllString(p, "")) <= len(p)/2 {
			parts[i] = ":n"
		}
	}
	route := "/" + strings.Join(parts, "/")
	if strings.HasPrefix(u.Fragment, "/") || strings.HasPrefix(u.Fragment, "!/") {
		route += "#" + digitRun.ReplaceAllString(u.Fragment, "0")
	}
	return route
}

func sameHost(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && ua.Host == ub.Host
}

func (m *Map) index() {
	m.df = map[string]int{}
	for _, s := range m.Screens {
		for f := range s.features() {
			m.df[f]++
		}
	}
}

func (m *Map) weight(f string) float64 {
	n := float64(len(m.Screens))
	if n < 1 {
		n = 1
	}
	df := float64(m.df[f])
	if df < 1 {
		df = 0.5
	}
	return math.Log(1 + n/df)
}

func (m *Map) fit(s *Screen, features []string) (precision, recall float64) {
	if m.df == nil {
		m.index()
	}
	own := s.features()
	seen := map[string]bool{}
	var in, all float64
	for _, f := range features {
		seen[f] = true
		w := m.weight(f)
		all += w
		if own[f] {
			in += w
		}
	}
	if all > 0 {
		precision = in / all
	}
	var coreIn, core float64
	for _, f := range s.Core {
		w := m.weight(f)
		core += w
		if seen[f] {
			coreIn += w
		}
	}
	if core > 0 {
		recall = coreIn / core
	}
	return precision, recall
}

func (m *Map) Score(s *Screen, features []string) float64 {
	if len(features) == 0 {
		if len(s.Core) == 0 && s.Kind != KindExternal {
			return 1
		}
		return 0
	}
	precision, recall := m.fit(s, features)
	return precision * (0.8 + 0.2*recall)
}

func (m *Map) distinct(s *Screen) int {
	if m.df == nil {
		m.index()
	}
	n := 0
	for _, f := range s.Core {
		if m.df[f] == 1 {
			n++
		}
	}
	return n
}

func (m *Map) ScoreView(s *Screen, v *View) float64 {
	score := m.Score(s, v.Features)
	if s.Heading != "" && v.Title != "" && norm(s.Heading) != norm(v.Title) && !s.TitleVaries && (s.TitleMatters || m.distinct(s) < 2) {
		score *= 0.5
	}
	return score
}

func (m *Map) partOf(s *Screen, features []string) bool {
	precision, recall := m.fit(s, features)
	return recall >= PartOfScreen || precision >= 0.6
}

type Match struct {
	Screen *Screen
	Score  float64
	Next   *Screen
	NextAt float64
}

func (m *Map) Match(v *View) Match {
	var out Match
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		sc := m.ScoreView(s, v)
		switch {
		case sc > out.Score:
			out.Next, out.NextAt = out.Screen, out.Score
			out.Screen, out.Score = s, sc
		case sc > out.NextAt:
			out.Next, out.NextAt = s, sc
		}
	}
	return out
}

func (m *Map) Locate(l *look.Listing) Match {
	return m.Match(Extract(m.hideListing(l)))
}

func (m *Map) isExternal(l *look.Listing) bool {
	if l.App == "" || m.App == "" {
		return false
	}
	if l.Platform == "web" {
		return !sameHost(l.App, m.App)
	}
	return l.App != m.App && l.Dialog == ""
}

func (m *Map) external(l *look.Listing) *Screen {
	if !m.isExternal(l) {
		return nil
	}
	for _, s := range m.Screens {
		if s.Kind == KindExternal && s.Route == l.App {
			return s
		}
	}
	return nil
}
