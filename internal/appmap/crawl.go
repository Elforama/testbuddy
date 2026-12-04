package appmap

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/elforama/testbuddy/internal/look"
)

type Device interface {
	Read(ctx context.Context) (*look.Listing, error)
	Run(ctx context.Context, steps []string) error
}

type Options struct {
	MaxDepth   int
	MaxScreens int
	MaxActions int
	MaxScrolls int
	MaxStates  int
	Sample     int
	Deadline   time.Time
	Deny       *regexp.Regexp
	Allow      *regexp.Regexp
	Inputs     *Inputs
	Back       bool
	TapTimeout int
	Progress   func(string)
	Checkpoint func(*Map)
	Shot       func(*Screen)
	Sleep      func(context.Context, time.Duration)
}

const denyWords = `delete|remove|erase|pay|buy|purchase|place order|order now|send|sign ?out|log ?out|reset|unsubscribe|deactivate|close account|uninstall|clear all|clear data|wipe`

var DefaultDeny = regexp.MustCompile(`(?i)^\W*(` + denyWords + `)\b`)

var shortDeny = regexp.MustCompile(`(?i)\b(` + denyWords + `)\b`)

var hasLetter = regexp.MustCompile(`\pL`)

var backLike = regexp.MustCompile(`(?i)^(back|backbutton|header[-_ ]?back|nav[-_ ]?back|navigate up|close|dismiss|dismiss popup|cancel|not now|no thanks|exit|(exit|close) (edit mode|editing|search|selection|select mode|full ?screen|preview|photo|image|reader( view)?|sheet|menu|dialog|panel))$`)

var sheetGrabber = regexp.MustCompile(`(?i)^sheet grabber$`)

type Crawler struct {
	Map *Map
	Dev Device
	Opt Options

	at       *Screen
	top      bool
	done     int
	kbTried  string
	why      string
	sinceCkp int
	stopped  string
}

func NewCrawler(m *Map, dev Device, opt Options) *Crawler {
	if opt.MaxDepth == 0 {
		opt.MaxDepth = 6
	}
	if opt.MaxScreens == 0 {
		opt.MaxScreens = 200
	}
	if opt.MaxActions == 0 {
		opt.MaxActions = 2000
	}
	if opt.MaxScrolls == 0 {
		opt.MaxScrolls = 6
	}
	if opt.MaxStates == 0 {
		opt.MaxStates = 6
	}
	if opt.Sample == 0 {
		opt.Sample = 3
	}
	if opt.TapTimeout == 0 {
		opt.TapTimeout = 4000
	}
	if opt.Deny == nil {
		opt.Deny = DefaultDeny
	}
	if opt.Progress == nil {
		opt.Progress = func(string) {}
	}
	if opt.Sleep == nil {
		opt.Sleep = func(ctx context.Context, d time.Duration) {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
			case <-t.C:
			}
		}
	}
	return &Crawler{Map: m, Dev: hidingDevice{Device: dev, m: m}, Opt: opt}
}

func (c *Crawler) say(format string, args ...any) {
	c.Opt.Progress(fmt.Sprintf(format, args...))
}

func (c *Crawler) Stopped() string { return c.stopped }

func (c *Crawler) over(ctx context.Context) bool {
	switch {
	case ctx.Err() != nil:
		c.stopped = "stopped"
	case !c.Opt.Deadline.IsZero() && time.Now().After(c.Opt.Deadline):
		c.stopped = "the time budget ran out"
	case c.done >= c.Opt.MaxActions:
		c.stopped = "the action budget ran out"
	case len(c.Map.Screens) >= c.Opt.MaxScreens:
		c.stopped = "the screen budget ran out"
	default:
		return false
	}
	return true
}

func withTimeout(step string, ms int) string {
	sel, ok := strings.CutPrefix(step, "tapOn: ")
	if !ok || ms <= 0 {
		return step
	}
	if strings.HasPrefix(sel, "{") && strings.HasSuffix(sel, "}") {
		return "tapOn: " + strings.TrimSuffix(sel, "}") + ", timeout: " + strconv.Itoa(ms) + "}"
	}
	return "tapOn: {text: " + sel + ", timeout: " + strconv.Itoa(ms) + "}"
}

func (c *Crawler) read(ctx context.Context) (*look.Listing, *View, error) {
	l, err := c.Dev.Read(ctx)
	if err != nil {
		return nil, nil, err
	}
	if sig := strings.Join(Extract(l).Features, "|"); l.Keyboard && !c.Map.isExternal(l) && sig != c.kbTried {
		c.kbTried = sig
		if c.Dev.Run(ctx, []string{"hideKeyboard"}) == nil {
			if next, err := c.Dev.Read(ctx); err == nil {
				l = next
			}
		}
	}
	for i := 0; i < 20 && len(l.Elements) == 0 && ctx.Err() == nil; i++ {
		c.Opt.Sleep(ctx, 500*time.Millisecond)
		if next, err := c.Dev.Read(ctx); err == nil {
			l = next
		}
	}
	v := Extract(l)
	for i := 0; i < 8 && ctx.Err() == nil; i++ {
		c.Opt.Sleep(ctx, 250*time.Millisecond)
		next, err := c.Dev.Read(ctx)
		if err != nil {
			break
		}
		nv := Extract(next)
		same := slices.Equal(nv.Features, v.Features)
		l, v = next, nv
		if same {
			break
		}
	}
	return l, v, nil
}

func (c *Crawler) launched(ctx context.Context) (*look.Listing, *View, error) {
	until := time.Now().Add(5 * time.Second)
	l, v, err := c.read(ctx)
	if !c.Opt.Deadline.IsZero() && c.Opt.Deadline.Before(until) {
		until = c.Opt.Deadline
	}
	for i := 0; i < 10 && err == nil && ctx.Err() == nil && time.Now().Before(until) && !c.canTap(l, v); i++ {
		c.Opt.Sleep(ctx, 500*time.Millisecond)
		l, v, err = c.read(ctx)
	}
	return l, v, err
}

func (c *Crawler) canTap(l *look.Listing, v *View) bool {
	_, acts := c.parts(l, v)
	for _, a := range acts {
		if a.Status != StatusDisabled && a.Status != StatusNoTarget {
			return true
		}
	}
	return false
}

func (c *Crawler) after(ctx context.Context, from *Screen) (*look.Listing, *View, error) {
	l, v, err := c.read(ctx)
	if err != nil || c.Map.isExternal(l) || c.Map.ScoreView(from, v) < SameScreen {
		return l, v, err
	}
	for _, wait := range []time.Duration{400 * time.Millisecond, 800 * time.Millisecond} {
		c.Opt.Sleep(ctx, wait)
		again, rerr := c.Dev.Read(ctx)
		if rerr != nil {
			return l, v, nil
		}
		if av := Extract(again); !slices.Equal(av.Features, v.Features) {
			return c.read(ctx)
		}
	}
	return l, v, nil
}

var idWordEdge = regexp.MustCompile(`([a-z0-9])([A-Z])|[_\-.]+`)

func (c *Crawler) denied(label, id string) bool {
	text := label
	if !hasLetter.MatchString(label) {
		text = idWordEdge.ReplaceAllString(id, "$1 $2")
	}
	if text == "" || (c.Opt.Allow != nil && (c.Opt.Allow.MatchString(label) || c.Opt.Allow.MatchString(text))) {
		return false
	}
	short := c.Opt.Deny == DefaultDeny && len(strings.Fields(text)) <= 4 && shortDeny.MatchString(text)
	return short || c.Opt.Deny.MatchString(text)
}

func (c *Crawler) parts(l *look.Listing, v *View) ([]Element, []*Action) {
	var els []Element
	var acts []*Action
	seen := map[string]bool{}
	ids := idCounts(l)
	for _, e := range l.Elements {
		field := isField(e.Kind)
		el := Element{Kind: e.Kind, Label: e.Label, ID: ownID(e, ids), Hint: e.Hint, Feature: v.ByRef[e.Ref],
			Tappable: e.Tappable, Field: field, Top: e.Bounds[1]}
		if e.Node != nil && l.Screen != nil {
			if e.Label != "" || el.ID != "" {
				el.Check = look.SelectorFor(l.Screen, e, true)
			}
			if e.Tappable || field {
				el.Selector = look.SelectorFor(l.Screen, e, false)
			}
		}
		els = append(els, el)
		if el.Selector == "" || e.Covered != "" || seen[el.Selector] {
			continue
		}
		seen[el.Selector] = true
		label := e.Label
		if label == "" {
			label = e.Hint
		}
		if label == "" && el.ID != "" {
			label = "#" + el.ID
		}
		a := &Action{Label: label, Kind: e.Kind, Selector: el.Selector, Feature: el.Feature, Status: StatusPending,
			Field: field, InputType: e.InputType, Hint: e.Hint, ID: el.ID, Group: v.Group[e.Ref], Shape: v.Shape[e.Ref]}
		disabled := false
		for _, st := range e.States {
			switch st {
			case "disabled":
				disabled = true
			case "selected":
				a.Selected = true
			}
		}
		switch {
		case field:
			a.Status = StatusInput
		case c.denied(e.Label, el.ID):
			a.Status = StatusDenied
		case disabled:
			a.Status = StatusDisabled
		case strings.Contains(a.Selector, "point:"):
			a.Status = StatusNoTarget
		}
		acts = append(acts, a)
	}
	return els, acts
}

func (c *Crawler) record(l *look.Listing, v *View, kind string, parent *Screen, path []string, depth int, via string) *Screen {
	m := c.Map
	form := ""
	if kind == KindOverlay {
		form = v.Overlay
	}
	s := &Screen{ID: m.nextID(), Kind: kind, Form: form, Route: v.Route, Core: v.Features, Path: append([]string(nil), path...),
		Depth: depth, Listing: l.Text(), Heading: v.Title}
	s.Elements, s.Actions = c.parts(l, v)
	s.Scrolled = !scrollsFurther(l)
	s.Names.Title, s.Names.Via, s.Names.Headings = v.Title, tidy(via), v.Headings
	if parent != nil && kind != KindScreen {
		s.Parent = parent.ID
		own := parent.features()
		fresh := map[int]bool{}
		shown := map[string]bool{}
		for _, e := range parent.Elements {
			shown[e.Kind+"\x00"+e.Label] = true
		}
		for _, e := range l.Elements {
			if f := v.ByRef[e.Ref]; (f == "" && !shown[e.Kind+"\x00"+e.Label]) || (f != "" && !own[f]) {
				fresh[e.Ref] = true
			}
		}
		s.Names.Title = Title(l, fresh)
		s.Names.Headings = Headings(l, fresh)
		had := map[string]bool{}
		for _, a := range parent.Actions {
			had[a.Selector] = true
		}
		for _, a := range s.Actions {
			if a.Status == StatusPending && had[a.Selector] && own[a.Feature] {
				a.Status = StatusInherited
			}
		}
	}
	m.Screens = append(m.Screens, s)
	m.df = nil
	c.sayDenied(s, s.Actions)
	if c.Opt.Shot != nil {
		c.Opt.Shot(s)
	}
	return s
}

func (c *Crawler) recordExternal(l *look.Listing, depth int) *Screen {
	if s := c.Map.external(l); s != nil {
		return s
	}
	s := &Screen{ID: c.Map.nextID(), Kind: KindExternal, Route: l.App, Depth: depth}
	c.Map.Screens = append(c.Map.Screens, s)
	return s
}

func (c *Crawler) states(parent *Screen) int {
	n := 0
	for _, s := range c.Map.Screens {
		if s.Parent == parent.ID {
			n++
		}
	}
	return n
}

func (c *Crawler) classify(from *Screen, l *look.Listing, v *View, steps []string, a *Action) (*Screen, bool) {
	m := c.Map
	if m.isExternal(l) {
		return c.recordExternal(l, from.Depth+1), false
	}
	if from.Kind == KindScreen && from.Names.Via != "" && from.Names.Via == a.Label && retitled(from, v) && m.Score(from, v.Features) >= SameScreen {
		from.TitleVaries = true
		return from, false
	}
	got := m.Match(v)
	if x := got.Screen; x != nil && got.Score >= SameScreen && x.Kind == KindScreen && retitled(x, v) && !scrollsBack(l) && !c.leadsTo(from, a, x) {
		if rowKey(from, a) == "" || x == from || !c.rowsAgree(from, a, x) {
			x.TitleMatters = true
			got = m.Match(v)
		} else {
			x.TitleVaries = true
		}
	}
	if got.Screen != nil && got.Score >= SameScreen {
		return got.Screen, false
	}
	if relabelled(from, v, a) {
		return from, false
	}
	kind, parent := KindScreen, (*Screen)(nil)
	switch {
	case v.Modal || (m.partOf(from, v.Features) && !retitled(from, v)):
		parent = from
	case got.Screen != nil && got.Screen.Kind != KindExternal && !got.Screen.TitleMatters && m.partOf(got.Screen, v.Features) &&
		got.Screen.Heading != "" && norm(got.Screen.Heading) == norm(v.Title):
		parent = got.Screen
	}
	if parent != nil {
		kind = KindState
		if v.Modal {
			kind = KindOverlay
		}
		if c.states(parent) >= c.Opt.MaxStates {
			return nil, false
		}
	}
	path := append(append([]string(nil), from.Path...), steps...)
	s := c.record(l, v, kind, parent, path, from.Depth+1, a.Label)
	if kind == KindScreen && got.Screen != nil && got.Screen.TitleMatters && m.Score(got.Screen, v.Features) >= SameScreen {
		s.TitleMatters = true
	}
	return s, true
}

func relabelled(from *Screen, v *View, a *Action) bool {
	if a == nil || a.Feature == "" || from.Kind == KindExternal || retitled(from, v) {
		return false
	}
	have := map[string]bool{}
	for _, f := range v.Features {
		have[f] = true
	}
	rows := map[string]bool{}
	for _, b := range from.Actions {
		rows[b.Feature] = true
	}
	core := map[string]bool{}
	missing, kept := 0, 0
	for _, f := range from.Core {
		core[f] = true
		switch {
		case have[f]:
			kept++
		case !rows[f]:
			return false
		default:
			missing++
		}
	}
	added := 0
	for _, f := range v.Features {
		if !core[f] {
			added++
		}
	}
	if v.Modal || have[a.Feature] || added != missing || kept < 2 {
		return false
	}
	var gone []string
	for _, f := range from.Core {
		if !have[f] {
			gone = append(gone, f)
		}
	}
	for _, f := range v.Features {
		if !core[f] && !slices.ContainsFunc(gone, func(g string) bool { return sameStart(f, g) }) {
			return false
		}
	}
	return true
}

func sameStart(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && ra[n] == rb[n] {
		n++
	}
	return n >= min(len(ra), len(rb), 16)
}

func retitled(s *Screen, v *View) bool {
	return !s.TitleVaries && s.Heading != "" && v.Title != "" && norm(s.Heading) != norm(v.Title)
}

func (c *Crawler) rowsAgree(from *Screen, a *Action, to *Screen) bool {
	key := rowKey(from, a)
	for _, b := range from.Actions {
		if b != a && b.Status == StatusDone && rowKey(from, b) == key && b.To != to.ID {
			return false
		}
	}
	return true
}

func (c *Crawler) leadsTo(from *Screen, a *Action, to *Screen) bool {
	for _, e := range c.Map.EdgesFrom(from.ID) {
		if e.To == to.ID && e.Label == a.Label {
			return true
		}
	}
	return false
}

func (c *Crawler) soften(s *Screen, v *View) {
	have := map[string]bool{}
	for _, f := range v.Features {
		have[f] = true
	}
	var core []string
	extra := map[string]bool{}
	for _, f := range s.Extra {
		extra[f] = true
	}
	for _, f := range s.Core {
		if have[f] {
			core = append(core, f)
		} else {
			extra[f] = true
		}
	}
	own := s.features()
	for _, f := range v.Features {
		if !own[f] {
			extra[f] = true
		}
	}
	if len(core) == 0 {
		return
	}
	s.Core = core
	s.Extra = s.Extra[:0]
	for f := range extra {
		s.Extra = append(s.Extra, f)
	}
	sort.Strings(s.Extra)
	c.Map.df = nil
}

func (c *Crawler) arrive(ctx context.Context, s *Screen) (bool, error) {
	var best Match
	for try := 0; try < 8 && ctx.Err() == nil; try++ {
		if try > 0 {
			c.Opt.Sleep(ctx, 400*time.Millisecond)
		}
		l, v, err := c.read(ctx)
		if err != nil {
			c.at = nil
			return false, err
		}
		if c.Map.isExternal(l) {
			best = Match{}
			continue
		}
		score := c.Map.ScoreView(s, v)
		best = c.Map.Match(v)
		loose := s.Kind != KindState && score >= ExpectedScreen && !retitled(s, v) && (best.Screen == s || best.Score-score < 0.1)
		if (score >= SameScreen && (s.Kind != KindState || best.Screen == s)) || loose {
			if score < SameScreen {
				c.soften(s, v)
			}
			c.at, c.top = s, !scrollsBack(l)
			return true, nil
		}
	}
	c.at = nil
	if best.Screen != nil && best.Score >= SameScreen {
		c.at, c.top = best.Screen, false
	}
	return false, nil
}

func (c *Crawler) restore(ctx context.Context, s *Screen) error {
	c.Map.Stats.Restores++
	err := c.replay(ctx, s)
	if err != nil && ctx.Err() == nil {
		err = c.replay(ctx, s)
	}
	return err
}

func (c *Crawler) replay(ctx context.Context, s *Screen) error {
	if err := c.Dev.Run(ctx, c.Map.Start); err != nil {
		c.at = nil
		return err
	}
	if _, _, err := c.launched(ctx); err != nil {
		c.at = nil
		return err
	}
	if len(s.Path) > 0 {
		if err := c.Dev.Run(ctx, s.Path); err != nil {
			c.at = nil
			return err
		}
	}
	ok, err := c.arrive(ctx, s)
	if err != nil {
		return err
	}
	if !ok {
		if c.at != nil {
			return fmt.Errorf("its path now ends on %s", c.name(c.at))
		}
		return fmt.Errorf("its path now ends on another screen")
	}
	return nil
}

func (c *Crawler) shortcut(from, to *Screen) *Edge {
	for _, e := range c.Map.EdgesFrom(from.ID) {
		if e.To == to.ID && len(e.Steps) == 1 && e.Kind != "input" {
			return e
		}
	}
	return nil
}

func (c *Crawler) route(from, to *Screen, hops int) []*Edge {
	via := map[string]*Edge{from.ID: nil}
	level := []string{from.ID}
	for n := 0; n < hops && len(level) > 0; n++ {
		var next []string
		for _, id := range level {
			for _, e := range c.edgesFrom(id) {
				if _, seen := via[e.To]; seen || (e.Kind != "tap" && e.Kind != "dismiss") {
					continue
				}
				if s := c.Map.Screen(e.To); s == nil || s.Kind == KindExternal {
					continue
				}
				via[e.To] = e
				if e.To == to.ID {
					var r []*Edge
					for e := via[to.ID]; e != nil; e = via[e.From] {
						r = append([]*Edge{e}, r...)
					}
					return r
				}
				next = append(next, e.To)
			}
		}
		level = next
	}
	return nil
}

const maxHops = 4

func (c *Crawler) edgesFrom(id string) []*Edge {
	edges := c.Map.EdgesFrom(id)
	x := c.Map.Screen(id)
	if x == nil || x.Kind == KindScreen || x.Parent == "" {
		return edges
	}
	inherited := map[string]bool{}
	for _, a := range x.Actions {
		if a.Status == StatusInherited {
			inherited["tapOn: "+a.Selector] = true
		}
	}
	for _, e := range c.Map.EdgesFrom(x.Parent) {
		if e.To != id && len(e.Steps) == 1 && inherited[e.Steps[0]] {
			edges = append(edges, &Edge{From: id, To: e.To, Steps: e.Steps, Label: e.Label, Kind: e.Kind})
		}
	}
	return edges
}

func scrolls(steps []string) bool {
	for _, st := range steps {
		if strings.HasPrefix(st, "scrollUntilVisible") {
			return true
		}
	}
	return false
}

func (c *Crawler) walk(ctx context.Context, s *Screen) bool {
	for _, e := range c.route(c.at, s, maxHops) {
		if scrolls(e.Steps) && !c.top && !c.toTop(ctx, c.at) {
			return false
		}
		steps := append([]string(nil), e.Steps...)
		steps[len(steps)-1] = withTimeout(steps[len(steps)-1], c.Opt.TapTimeout)
		if err := c.Dev.Run(ctx, steps); err != nil {
			c.why = fmt.Sprintf("%q failed: %s", e.Label, firstLine(err.Error()))
			c.at = nil
			return false
		}
		if ok, _ := c.arrive(ctx, c.Map.Screen(e.To)); !ok {
			c.why = fmt.Sprintf("%q led to %s, not %s", e.Label, c.name(c.at), c.name(c.Map.Screen(e.To)))
			return false
		}
		c.why = ""
	}
	return c.at == s
}

func (c *Crawler) reopen(ctx context.Context) {
	l, err := c.Dev.Read(ctx)
	if err != nil || !c.Map.isExternal(l) {
		return
	}
	var steps []string
	if c.Opt.Back {
		steps = append(steps, "back")
	}
	steps = append(steps, "launchApp: {stopApp: false}")
	for _, step := range steps {
		if err := c.Dev.Run(ctx, []string{step}); err != nil {
			continue
		}
		l, v, err := c.read(ctx)
		if err != nil || c.Map.isExternal(l) {
			continue
		}
		if u, _ := c.landed(l, v); u != nil {
			c.at, c.top = u, false
		}
		return
	}
}

func (c *Crawler) goTo(ctx context.Context, s *Screen) error {
	c.why = ""
	if c.at == nil {
		c.reopen(ctx)
	}
	unknown := ""
	if c.at == nil {
		if l, v, err := c.read(ctx); err == nil {
			var best Match
			c.at, best = c.landed(l, v)
			c.top = false
			if c.at == nil && best.Screen != nil && best.Score >= ExpectedScreen && best.Screen.Kind != KindExternal {
				c.at = best.Screen
			}
			if c.at == nil && !c.Map.isExternal(l) {
				unknown = v.Title
				t := &Screen{}
				t.Elements, t.Actions = c.parts(l, v)
				c.escape(ctx, t, true)
			}
		}
	}
	if c.at != nil && c.at != s {
		if e := c.shortcut(c.at, s); e != nil {
			if err := c.Dev.Run(ctx, []string{withTimeout(e.Steps[0], c.Opt.TapTimeout)}); err != nil {
				c.why = fmt.Sprintf("%q failed: %s", e.Label, firstLine(err.Error()))
			} else if ok, _ := c.arrive(ctx, s); !ok {
				c.why = fmt.Sprintf("%q led to %s", e.Label, c.name(c.at))
			}
		}
	}
	for i := 0; i < maxHops && c.at != nil; i++ {
		if c.at == s {
			if c.top || c.toTop(ctx, s) {
				return nil
			}
			break
		}
		from := c.at
		if c.walk(ctx, s) {
			return nil
		}
		if c.at == nil || c.at == s || c.at != from || c.viaTab(ctx, s) {
			continue
		}
		if !c.escape(ctx, c.at, true) {
			break
		}
	}
	from := "a screen it does not know"
	if unknown != "" {
		from += fmt.Sprintf(" (%q)", unknown)
	}
	if c.at != nil {
		from = c.name(c.at)
	}
	if c.why != "" {
		from += " (" + c.why + ")"
	}
	c.say("%s: relaunching the app to get back to it from %s", c.name(s), from)
	err := c.restore(ctx, s)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if edges, rerr := c.Map.FromLaunch(s); rerr == nil && len(edges) > 0 {
		var alt []string
		for _, e := range edges {
			alt = append(alt, e.Steps...)
		}
		if !sameSteps(alt, s.Path) {
			old := s.Path
			s.Path = alt
			if err2 := c.restore(ctx, s); err2 == nil {
				return nil
			}
			s.Path = old
		}
	}
	return err
}

func (c *Crawler) viaTab(ctx context.Context, s *Screen) bool {
	t := c.at
	for _, x := range c.Map.Screens {
		if x == t || x.Kind == KindExternal || (x != s && c.route(x, s, maxHops) == nil) {
			continue
		}
		for _, own := range x.Actions {
			if !inBar(x, t, own) {
				continue
			}
			for _, b := range t.Actions {
				if control(t, b) != control(x, own) || b.Status != StatusPending || len(b.Reach) > 0 {
					continue
				}
				u, err := c.try(ctx, t, b, nil, "tap")
				if err != nil {
					b.Status, b.Note = StatusFailed, err.Error()
					return false
				}
				b.Status, b.To = StatusDone, u.ID
				return c.at != nil && c.at != t
			}
		}
	}
	return false
}

func scrollsBack(l *look.Listing) bool {
	if l.More != nil && l.More.Above != 0 {
		return true
	}
	var any func(bs []*look.Block) bool
	any = func(bs []*look.Block) bool {
		for _, b := range bs {
			if (b.More != nil && b.More.Above != 0) || any(b.Children) {
				return true
			}
		}
		return false
	}
	return any(l.Blocks)
}

func (c *Crawler) toTop(ctx context.Context, s *Screen) bool {
	for i := 0; i < c.Opt.MaxScrolls; i++ {
		l, err := c.Dev.Read(ctx)
		if err != nil {
			return false
		}
		if !scrollsBack(l) {
			break
		}
		if err := c.Dev.Run(ctx, []string{"swipe: {direction: DOWN}"}); err != nil {
			return false
		}
		next, err := c.Dev.Read(ctx)
		if err != nil {
			return false
		}
		if slices.Equal(Extract(next).Features, Extract(l).Features) {
			break
		}
	}
	ok, _ := c.arrive(ctx, s)
	return ok
}

func dismissStep(t *Screen) (string, string) {
	for _, e := range t.Elements {
		if sheetGrabber.MatchString(e.Label) {
			return "swipe: {from: {text: " + strconv.Quote(e.Label) + "}, direction: DOWN}", "swipe the sheet down"
		}
	}
	for _, e := range t.Elements {
		if !e.Tappable && e.Check != "" && backLike.MatchString(e.Label) {
			return "tapOn: " + e.Check, e.Label
		}
	}
	return "", ""
}

func outsideTap(l *look.Listing) string {
	if l == nil || l.Height == 0 || len(l.Elements) == 0 {
		return ""
	}
	top, bottom := l.Height, 0
	for _, e := range l.Elements {
		if e.Bounds[3] > e.Bounds[1] {
			top, bottom = min(top, e.Bounds[1]), max(bottom, e.Bounds[3])
		}
	}
	if bottom-top > l.Height*60/100 {
		return ""
	}
	y := -1
	switch {
	case top > l.Height*15/100:
		y = top / 2
	case bottom < l.Height*85/100:
		y = (bottom + l.Height) / 2
	}
	if y < 0 {
		return ""
	}
	return fmt.Sprintf(`tapOn: {point: "50%%,%d%%"}`, y*100/l.Height)
}

func (c *Crawler) escape(ctx context.Context, t *Screen, back bool) bool {
	type way struct{ step, label, kind string }
	var ways []way
	shown := map[string]bool{}
	for _, a := range t.Actions {
		shown[a.Selector] = true
		if isBack(a) && (a.Status == StatusPending || a.Status == StatusInherited || a.Status == StatusDone) {
			ways = append(ways, way{"tapOn: " + a.Selector, a.Label, "tap"})
		}
	}
	if step, label := dismissStep(t); step != "" {
		ways = append(ways, way{step, label, "dismiss"})
	}
	if back && c.Opt.Back {
		ways = append(ways, way{"back", "back", "back"})
	}
	if !c.Opt.Back && c.Map.Platform == "ios" && t.Depth > 0 {
		ways = append(ways, way{`swipe: {start: "1%,50%", end: "80%,50%"}`, "swipe from the left edge", "dismiss"})
	}
	if l, err := c.Dev.Read(ctx); err == nil && !c.Map.isExternal(l) {
		if step := outsideTap(l); step != "" {
			ways = append(ways, way{step, "tap outside", "outside"})
		}
	}
	for _, e := range t.Elements {
		if e.Tappable && e.Check != "" && !shown[e.Selector] && backLike.MatchString(e.Label) {
			ways = append(ways, way{"tapOn: " + e.Check, e.Label, "tap"})
		}
	}
	for _, w := range ways {
		if err := c.Dev.Run(ctx, []string{w.step}); err != nil {
			continue
		}
		read := c.read
		if t.ID != "" {
			read = func(ctx context.Context) (*look.Listing, *View, error) { return c.after(ctx, t) }
		}
		l, v, err := read(ctx)
		if err != nil {
			c.at = nil
			return false
		}
		if c.Map.isExternal(l) {
			c.at = nil
			return true
		}
		u, _ := c.landed(l, v)
		c.at, c.top = u, false
		if u == t || (u == nil && t.ID == "") {
			continue
		}
		if u != nil && t.ID != "" && w.kind != "outside" {
			c.Map.addEdge(t, u, []string{w.step}, w.label, w.kind)
		}
		return true
	}
	return false
}

func (c *Crawler) GoTo(ctx context.Context, s *Screen) error {
	c.at = nil
	if _, v, err := c.read(ctx); err == nil {
		if got := c.Map.Match(v); got.Screen != nil && got.Score >= SameScreen {
			c.at, c.top = got.Screen, true
		}
	}
	return c.goTo(ctx, s)
}

func sampleKey(a *Action) string {
	if a.Group != "" {
		return a.Kind + "\x00" + a.Group
	}
	if a.Feature != "" && hasDigit.MatchString(a.ID) {
		return a.Kind + "\x00" + a.Feature
	}
	return ""
}

const rowsOfAShape = 3

func idFamily(a *Action) string {
	if f := family(a.ID); f != a.ID {
		return f
	}
	return ""
}

func rowShape(a *Action) string { return a.Shape }

func rowKey(s *Screen, a *Action) string {
	if a.Group != "" {
		return sampleKey(a)
	}
	for _, k := range []struct {
		name string
		of   func(*Action) string
	}{{"family", idFamily}, {"shape", rowShape}} {
		key := k.of(a)
		if key == "" || (k.name == "shape" && a.To == s.ID) {
			continue
		}
		n := 0
		for _, b := range s.Actions {
			if b.Kind == a.Kind && k.of(b) == key {
				n++
			}
		}
		if n >= rowsOfAShape {
			return a.Kind + "\x00" + k.name + "\x00" + key
		}
	}
	return sampleKey(a)
}

func (c *Crawler) sampled(s *Screen, a *Action) (string, bool) {
	key := rowKey(s, a)
	if key == "" {
		return "", false
	}
	to, n := "", 0
	for _, b := range s.Actions {
		if b == a || b.Status != StatusDone || rowKey(s, b) != key {
			continue
		}
		if n > 0 && b.To != to {
			return "", false
		}
		to = b.To
		n++
	}
	return to, n >= c.Opt.Sample
}

func denied(acts []*Action) string {
	var labels []string
	for _, a := range acts {
		if a.Status == StatusDenied {
			labels = append(labels, strconv.Quote(a.Label))
		}
	}
	return strings.Join(labels, ", ")
}

func (c *Crawler) sayDenied(s *Screen, acts []*Action) {
	if list := denied(acts); list != "" {
		c.say("%s: not tapped, on the deny list: %s", c.name(s), list)
	}
}

func (c *Crawler) checkpoint() {
	c.sinceCkp++
	if c.sinceCkp >= 15 && c.Opt.Checkpoint != nil {
		c.sinceCkp = 0
		c.Opt.Checkpoint(c.Map)
	}
}

func (c *Crawler) name(s *Screen) string { return screenName(s) }

func screenName(s *Screen) string {
	if s == nil {
		return "?"
	}
	n := s.Names.Title
	if n == "" {
		n = s.Names.Via
	}
	if s.Kind == KindExternal {
		n = "outside the app (" + s.Route + ")"
	}
	return s.ID + " " + strconv.Quote(n)
}

func (c *Crawler) try(ctx context.Context, s *Screen, a *Action, before []string, kind string) (*Screen, error) {
	steps := append(append(append([]string(nil), before...), a.Reach...), "tapOn: "+a.Selector)
	run := append([]string(nil), steps...)
	run[len(run)-1] = withTimeout(run[len(run)-1], c.Opt.TapTimeout)
	c.done++
	c.Map.Stats.Actions++
	if err := c.Dev.Run(ctx, run); err != nil {
		c.at = nil
		c.Map.Stats.Failed++
		return nil, err
	}
	l, v, err := c.after(ctx, s)
	if err != nil {
		c.at = nil
		return nil, err
	}
	t, fresh := c.classify(s, l, v, steps, a)
	if t == nil {
		c.at = nil
		return nil, errStateLimit
	}
	c.Map.addEdge(s, t, steps, a.Label, kind)
	c.at, c.top = t, (t != s || (len(a.Reach) == 0 && len(before) == 0)) && !scrollsBack(l)
	if t.Kind == KindExternal {
		c.at = nil
	}
	what := "stays on"
	switch {
	case fresh:
		what = "new " + t.Kind
	case t != s:
		what = "goes to"
	}
	c.say("%s: tap %q: %s %s", c.name(s), a.Label, what, c.name(t))
	return t, nil
}

var errStateLimit = errors.New("opens one more state or overlay of this screen than the map keeps")

func (c *Crawler) comeBack(ctx context.Context, s, t *Screen, fromTop bool) {
	if t == s || t.Kind == KindExternal || c.at != t {
		return
	}
	if c.shortcut(t, s) != nil {
		return
	}
	if c.Opt.Back {
		if err := c.Dev.Run(ctx, []string{"back"}); err != nil {
			c.at = nil
			return
		}
		l, v, err := c.after(ctx, t)
		if err != nil {
			c.at = nil
			return
		}
		u, _ := c.landed(l, v)
		if u != nil {
			c.Map.addEdge(t, u, []string{"back"}, "back", "back")
		}
		c.at, c.top = u, u == s && fromTop
		if u == s {
			return
		}
		if u != t {
			return
		}
	}
	if t.Depth >= c.Opt.MaxDepth {
		return
	}
	if a := wayBack(s, t); a != nil {
		u, err := c.try(ctx, t, a, nil, "tap")
		if err != nil {
			a.Status, a.Note = StatusFailed, err.Error()
			return
		}
		a.Status, a.To = StatusDone, u.ID
		if u == s {
			c.top = fromTop
		}
		return
	}
	if c.escape(ctx, t, false) || c.at != t {
		return
	}
	if t.Kind == KindOverlay && t.Parent == s.ID {
		c.closeOverlay(ctx, t)
	}
}

func (c *Crawler) closeOverlay(ctx context.Context, t *Screen) {
	for _, a := range t.Actions {
		if c.at != t || c.over(ctx) {
			return
		}
		if a.Status != StatusPending || len(a.Reach) > 0 {
			continue
		}
		if _, ok := c.sampled(t, a); ok {
			continue
		}
		u, err := c.try(ctx, t, a, nil, "tap")
		if err != nil {
			a.Status, a.Note = StatusFailed, err.Error()
			return
		}
		a.Status, a.To = StatusDone, u.ID
	}
}

func isBack(a *Action) bool {
	return len(a.Reach) == 0 && (backLike.MatchString(a.Label) || backLike.MatchString(a.ID))
}

func wayBack(s, t *Screen) *Action {
	for _, a := range t.Actions {
		if (a.Status == StatusPending || a.Status == StatusInherited) && isBack(a) {
			return a
		}
	}
	for _, own := range s.Actions {
		if !inBar(s, t, own) {
			continue
		}
		for _, a := range t.Actions {
			if a.Status == StatusPending && !a.Selected && control(t, a) == control(s, own) {
				return a
			}
		}
	}
	return nil
}

const barSize = 3

func control(on *Screen, a *Action) string {
	if a.ID == "" {
		return a.Selector
	}
	for _, b := range on.Actions {
		if b != a && b.ID == a.ID {
			return a.Selector
		}
	}
	return "#" + a.ID
}

func inBar(s, t *Screen, own *Action) bool {
	if !own.Selected {
		return false
	}
	on := map[string]bool{}
	for _, a := range t.Actions {
		on[control(t, a)] = true
	}
	i := slices.Index(s.Actions, own)
	if i < 0 || !on[control(s, own)] {
		return false
	}
	lo, hi := i, i
	for lo > 0 && on[control(s, s.Actions[lo-1])] {
		lo--
	}
	for hi < len(s.Actions)-1 && on[control(s, s.Actions[hi+1])] {
		hi++
	}
	return hi-lo+1 >= barSize
}

func (c *Crawler) landed(l *look.Listing, v *View) (*Screen, Match) {
	if c.Map.isExternal(l) {
		return nil, Match{}
	}
	got := c.Map.Match(v)
	if got.Screen != nil && got.Score >= SameScreen {
		return got.Screen, got
	}
	return nil, got
}

func (c *Crawler) explore(ctx context.Context, s *Screen) {
	for i := 0; i < len(s.Actions); i++ {
		a := s.Actions[i]
		if a.Status != StatusPending {
			continue
		}
		if c.over(ctx) {
			return
		}
		if to, ok := c.sampled(s, a); ok {
			a.Status, a.To = StatusSampled, to
			continue
		}
		reachable := c.at == s && (c.top || len(a.Reach) > 0)
		if !reachable {
			if err := c.goTo(ctx, s); err != nil {
				if ctx.Err() == nil {
					s.Unreachable = err.Error()
					c.say("%s: cannot get back to it: %v", c.name(s), err)
				}
				return
			}
		}
		t, err := c.try(ctx, s, a, nil, "tap")
		if err != nil && !errors.Is(err, errStateLimit) && ctx.Err() == nil && len(a.Reach) == 0 {
			switch c.onScreen(ctx, s, a) {
			case shownNow:
				c.at, c.top = s, true
				t, err = c.try(ctx, s, a, nil, "tap")
			case notShown:
				a.Status, a.Note = StatusGone, "not on the screen when tried: "+firstLine(err.Error())
				c.say("%s: tap %q failed: %v", c.name(s), a.Label, firstLine(err.Error()))
				continue
			}
		}
		if errors.Is(err, errStateLimit) {
			a.Status, a.Note = StatusDone, err.Error()
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			a.Status, a.Note = StatusFailed, err.Error()
			c.say("%s: tap %q failed: %v", c.name(s), a.Label, firstLine(err.Error()))
			continue
		}
		a.Status, a.To, a.Note = StatusDone, t.ID, ""
		c.comeBack(ctx, s, t, len(a.Reach) == 0)
		c.checkpoint()
	}
}

const (
	unsure = iota
	shownNow
	notShown
)

func (c *Crawler) onScreen(ctx context.Context, s *Screen, a *Action) int {
	for try := 0; try < 3; try++ {
		if try > 0 {
			c.Opt.Sleep(ctx, time.Second)
		}
		l, err := c.Dev.Read(ctx)
		if err != nil || c.Map.isExternal(l) {
			return unsure
		}
		v := Extract(l)
		if u, _ := c.landed(l, v); u != s {
			return unsure
		}
		els, _ := c.parts(l, v)
		for _, e := range els {
			if (e.Selector != "" && e.Selector == a.Selector) || (a.ID != "" && e.ID == a.ID) || (a.ID == "" && e.Label == a.Label && e.Kind == a.Kind) {
				return shownNow
			}
		}
	}
	return notShown
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func scrollsFurther(l *look.Listing) bool {
	if l.More != nil && l.More.Below != 0 {
		return true
	}
	var any func(bs []*look.Block) bool
	any = func(bs []*look.Block) bool {
		for _, b := range bs {
			if b.More != nil && b.More.Below != 0 {
				return true
			}
			if any(b.Children) {
				return true
			}
		}
		return false
	}
	return any(l.Blocks)
}

func (c *Crawler) scan(ctx context.Context, s *Screen) {
	if err := c.goTo(ctx, s); err != nil {
		return
	}
	l, _, err := c.read(ctx)
	if err != nil || !scrollsFurther(l) {
		return
	}
	known := s.features()
	have := map[string]bool{}
	for _, a := range s.Actions {
		have[a.Selector] = true
	}
	parentHas := map[string]bool{}
	if parent := c.Map.Screen(s.Parent); parent != nil {
		for _, a := range parent.Actions {
			parentHas[a.Selector] = true
		}
	}
	added := 0
	for i := 0; i < c.Opt.MaxScrolls && !c.over(ctx); i++ {
		if err := c.Dev.Run(ctx, []string{"scroll"}); err != nil {
			break
		}
		l, v, err := c.read(ctx)
		if err != nil || c.Map.isExternal(l) {
			break
		}
		fresh := 0
		for _, f := range v.Features {
			if !known[f] {
				known[f] = true
				s.Extra = append(s.Extra, f)
				fresh++
			}
		}
		els, acts := c.parts(l, v)
		seenEl := map[string]bool{}
		for _, e := range s.Elements {
			seenEl[e.Kind+"\x00"+e.Label+"\x00"+e.ID] = true
		}
		for _, e := range els {
			if k := e.Kind + "\x00" + e.Label + "\x00" + e.ID; !seenEl[k] {
				seenEl[k] = true
				s.Elements = append(s.Elements, e)
			}
		}
		for _, a := range acts {
			if have[a.Selector] {
				continue
			}
			have[a.Selector] = true
			a.Reach = []string{"scrollUntilVisible: {element: " + a.Selector + ", direction: DOWN}"}
			if a.Status == StatusPending && parentHas[a.Selector] && !strings.Contains(a.Selector, "index:") {
				a.Status = StatusInherited
			}
			s.Actions = append(s.Actions, a)
			added++
			fresh++
		}
		if fresh == 0 || !scrollsFurther(l) {
			break
		}
	}
	sort.Strings(s.Extra)
	c.Map.df = nil
	c.sayDenied(s, s.Actions[len(s.Actions)-added:])
	c.at = nil
	if l, v, err := c.read(ctx); err == nil {
		if u, _ := c.landed(l, v); u == s {
			c.at, c.top = s, false
			c.toTop(ctx, s)
		}
	}
	if added > 0 {
		c.say("%s: scrolling showed %d more actions", c.name(s), added)
	}
}

func (c *Crawler) fill(ctx context.Context, s *Screen) {
	if c.Opt.Inputs == nil {
		return
	}
	var fields []*Action
	for _, a := range s.Actions {
		if !a.Field || a.Status != StatusInput {
			continue
		}
		if _, ok := c.Opt.Inputs.For(a); ok {
			fields = append(fields, a)
		}
	}
	if len(fields) == 0 {
		return
	}
	typing := func() []string {
		var steps []string
		for _, a := range fields {
			value, _ := c.Opt.Inputs.For(a)
			steps = append(steps, append(append([]string(nil), a.Reach...), "tapOn: "+a.Selector, "inputText: "+strconv.Quote(value))...)
		}
		return steps
	}
	tried := 0
	for _, a := range s.Actions {
		if a.Field || tried >= 6 || !(a.Status == StatusDisabled || (a.Status == StatusDone && a.To == s.ID)) {
			continue
		}
		if backLike.MatchString(a.Label) || backLike.MatchString(a.ID) {
			continue
		}
		if c.over(ctx) {
			return
		}
		c.at = nil
		if err := c.goTo(ctx, s); err != nil {
			return
		}
		tried++
		t, err := c.try(ctx, s, a, typing(), "input")
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if t != s {
			a.Status, a.To, a.Note = StatusDone, t.ID, "after filling the fields"
		}
		c.at = nil
	}
	for _, f := range fields {
		f.Status = StatusFilled
	}
}

func (c *Crawler) next() *Screen {
	for _, s := range c.Map.Screens {
		if s.Kind == KindExternal || s.Unreachable != "" || s.Depth >= c.Opt.MaxDepth {
			continue
		}
		if s.Pending() > 0 || !s.Scrolled {
			return s
		}
	}
	return nil
}

func (c *Crawler) Crawl(ctx context.Context) error {
	started := time.Now()
	m := c.Map
	defer func() {
		m.Stats.Seconds += time.Since(started).Seconds()
		m.Finish()
	}()
	if len(m.Screens) == 0 {
		err := c.Dev.Run(ctx, m.Start)
		if err != nil && ctx.Err() == nil {
			c.Opt.Sleep(ctx, 2*time.Second)
			err = c.Dev.Run(ctx, m.Start)
		}
		if err != nil {
			return fmt.Errorf("starting the app: %v", err)
		}
		l, v, err := c.launched(ctx)
		if err != nil {
			return err
		}
		root := c.record(l, v, KindScreen, nil, nil, 0, "")
		c.at, c.top = root, true
		c.say("%s: the first screen, %d actions", c.name(root), root.Pending())
	}
	retried := false
	for !c.over(ctx) {
		s := c.next()
		if s == nil && !retried {
			retried = true
			if m.retryFailed() > 0 {
				continue
			}
		}
		if s == nil {
			break
		}
		c.explore(ctx, s)
		if c.stopped != "" || ctx.Err() != nil {
			break
		}
		if s.Unreachable != "" {
			continue
		}
		if !s.Scrolled {
			s.Scrolled = true
			c.scan(ctx, s)
			if s.Pending() > 0 {
				continue
			}
		}
		c.fill(ctx, s)
	}
	if ctx.Err() != nil && c.stopped == "" {
		c.stopped = "stopped"
	}
	return nil
}
