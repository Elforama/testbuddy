package appmap

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const Version = 1

const (
	KindScreen   = "screen"
	KindOverlay  = "overlay"
	KindState    = "state"
	KindExternal = "external"
)

const (
	StatusPending   = "pending"
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusGone      = "gone"
	StatusDenied    = "denied"
	StatusInput     = "input"
	StatusFilled    = "filled"
	StatusDisabled  = "disabled"
	StatusSampled   = "sampled"
	StatusInherited = "inherited"
	StatusNoTarget  = "no-selector"
)

type Map struct {
	Version  int       `json:"version"`
	App      string    `json:"app"`
	Platform string    `json:"platform"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Start    []string  `json:"start"`
	Deny     string    `json:"deny,omitempty"`
	Allow    string    `json:"allow,omitempty"`
	Screens  []*Screen `json:"screens"`
	Edges    []*Edge   `json:"edges"`
	Stats    Stats     `json:"stats"`

	df      map[string]int
	Hide    *strings.Replacer `json:"-"`
	Secrets map[string]string `json:"-"`
}

type Stats struct {
	Actions  int     `json:"actions"`
	Restores int     `json:"restores"`
	Failed   int     `json:"failed"`
	Seconds  float64 `json:"seconds"`
}

type Screen struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Form         string    `json:"form,omitempty"`
	Parent       string    `json:"parent,omitempty"`
	Names        Names     `json:"names"`
	Route        string    `json:"route,omitempty"`
	Heading      string    `json:"heading,omitempty"`
	TitleMatters bool      `json:"titleMatters,omitempty"`
	TitleVaries  bool      `json:"titleVaries,omitempty"`
	Core         []string  `json:"core"`
	Extra        []string  `json:"extra,omitempty"`
	Anchor       string    `json:"anchor,omitempty"`
	AnchorWeak   bool      `json:"anchorWeak,omitempty"`
	Path         []string  `json:"path"`
	Depth        int       `json:"depth"`
	Elements     []Element `json:"elements"`
	Actions      []*Action `json:"actions"`
	Listing      string    `json:"listing"`
	Scrolled     bool      `json:"scrolled,omitempty"`
	Unreachable  string    `json:"unreachable,omitempty"`
	Shot         string    `json:"shot,omitempty"`
}

type Names struct {
	Display  string   `json:"display"`
	Title    string   `json:"title,omitempty"`
	Headings []string `json:"headings,omitempty"`
	Via      string   `json:"via,omitempty"`
	Route    string   `json:"route,omitempty"`
	Given    []string `json:"given,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
}

func (n Names) All() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		k := strings.ToLower(strings.TrimSpace(s))
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	for _, g := range n.Given {
		add(g)
	}
	add(n.Display)
	for _, a := range n.Aliases {
		add(a)
	}
	add(n.Title)
	for _, h := range n.Headings {
		add(h)
	}
	add(n.Via)
	add(n.Route)
	return out
}

type Element struct {
	Kind     string `json:"kind"`
	Label    string `json:"label,omitempty"`
	ID       string `json:"id,omitempty"`
	Hint     string `json:"hint,omitempty"`
	Selector string `json:"selector,omitempty"`
	Check    string `json:"check,omitempty"`
	Feature  string `json:"feature,omitempty"`
	Tappable bool   `json:"tappable,omitempty"`
	Field    bool   `json:"field,omitempty"`
	Top      int    `json:"top"`
}

type Action struct {
	Label     string   `json:"label"`
	Kind      string   `json:"kind"`
	Selector  string   `json:"selector"`
	Feature   string   `json:"feature,omitempty"`
	Reach     []string `json:"reach,omitempty"`
	Status    string   `json:"status"`
	To        string   `json:"to,omitempty"`
	Note      string   `json:"note,omitempty"`
	Group     string   `json:"group,omitempty"`
	Shape     string   `json:"shape,omitempty"`
	Field     bool     `json:"field,omitempty"`
	InputType string   `json:"inputType,omitempty"`
	Selected  bool     `json:"selected,omitempty"`
	Hint      string   `json:"hint,omitempty"`
	ID        string   `json:"id,omitempty"`
}

type Edge struct {
	From  string    `json:"from"`
	To    string    `json:"to"`
	Steps []string  `json:"steps"`
	Label string    `json:"label"`
	Kind  string    `json:"kind"`
	Seen  time.Time `json:"seen"`
}

func New(app, platform string, start []string) *Map {
	now := time.Now().UTC()
	return &Map{Version: Version, App: app, Platform: platform, Created: now, Updated: now, Start: start}
}

func Load(path string) (*Map, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := &Map{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if m.Version != Version {
		return nil, fmt.Errorf("%s: map version %d, this tb reads version %d: map the app again", path, m.Version, Version)
	}
	return m, nil
}

func (m *Map) Save(path string) error {
	m.Updated = time.Now().UTC()
	data, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	if m.Hide != nil || len(m.Secrets) > 0 {
		data = hideInStrings(data, m.hideText)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

var jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

func hideInStrings(data []byte, hide func(string) string) []byte {
	return jsonString.ReplaceAllFunc(data, func(lit []byte) []byte {
		var text string
		if json.Unmarshal(lit, &text) != nil {
			return lit
		}
		hidden := hide(text)
		if hidden == text {
			return lit
		}
		out, _ := json.Marshal(hidden)
		return out
	})
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func DefaultPath(dir, app, platform string) string {
	name := strings.Trim(unsafeName.ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(app, "https://"), "http://"), "-"), "-")
	if name == "" {
		name = "app"
	}
	return filepath.Join(dir, ".tb", "map", name+"-"+platform+".json")
}

func (m *Map) Screen(id string) *Screen {
	for _, s := range m.Screens {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (m *Map) Root() *Screen {
	for _, s := range m.Screens {
		if s.Depth == 0 && s.Kind == KindScreen {
			return s
		}
	}
	return nil
}

func (m *Map) nextID() string {
	return fmt.Sprintf("s%d", len(m.Screens)+1)
}

func (m *Map) EdgesFrom(id string) []*Edge {
	var out []*Edge
	for _, e := range m.Edges {
		if e.From == id {
			out = append(out, e)
		}
	}
	return out
}

func (m *Map) addEdge(from, to *Screen, steps []string, label, kind string) *Edge {
	for _, e := range m.Edges {
		if e.From == from.ID && sameSteps(e.Steps, steps) {
			e.To = to.ID
			e.Seen = time.Now().UTC()
			return e
		}
	}
	e := &Edge{From: from.ID, To: to.ID, Steps: append([]string(nil), steps...), Label: label, Kind: kind, Seen: time.Now().UTC()}
	m.Edges = append(m.Edges, e)
	return e
}

func sameSteps(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && !(strings.HasPrefix(a[i], "inputText: ") && strings.HasPrefix(b[i], "inputText: ")) {
			return false
		}
	}
	return true
}

func (s *Screen) features() map[string]bool {
	out := make(map[string]bool, len(s.Core)+len(s.Extra))
	for _, f := range s.Core {
		out[f] = true
	}
	for _, f := range s.Extra {
		out[f] = true
	}
	return out
}

func (s *Screen) Pending() int {
	n := 0
	for _, a := range s.Actions {
		if a.Status == StatusPending {
			n++
		}
	}
	return n
}

func (m *Map) retryFailed() int {
	n := 0
	for _, s := range m.Screens {
		if s.Unreachable != "" {
			s.Unreachable = ""
			n++
		}
		for _, a := range s.Actions {
			if a.Status == StatusFailed {
				a.Status = StatusPending
				n++
			}
		}
	}
	return n
}

func (m *Map) TakeGivenNames(disk *Map) {
	for _, d := range disk.Screens {
		if s := m.Screen(d.ID); s != nil {
			s.Names.Given, s.Names.Aliases = d.Names.Given, d.Names.Aliases
		}
	}
	m.Rename()
}

func (m *Map) Denied() []string {
	var lines []string
	for _, s := range m.Screens {
		if list := denied(s.Actions); list != "" {
			lines = append(lines, screenName(s)+": "+list)
		}
	}
	return lines
}
