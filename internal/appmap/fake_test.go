package appmap

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/look"
	"github.com/elforama/testbuddy/internal/ui"
)

const fakePkg = "com.example.shop"

type widget struct {
	id, text, hint string
	tap, field     bool
	off, selected  bool
	page           int
	sub            []string
}

func title(text string) widget           { return widget{text: text} }
func label(id, text string) widget       { return widget{id: id, text: text} }
func button(id, text string) widget      { return widget{id: id, text: text, tap: true} }
func plainButton(text string) widget     { return widget{text: text, tap: true} }
func field(id, hint string) widget       { return widget{id: id, hint: hint, field: true} }
func onPage(page int, w widget) widget   { w.page = page; return w }
func current(w widget) widget            { w.selected = true; return w }
func row(w widget, sub ...string) widget { w.sub = sub; return w }

type fakeApp struct {
	screens      map[string][]widget
	leads        map[string]string
	gated        map[string]string
	slow         map[string]int
	outside      map[string]bool
	at           string
	stack        []string
	page         int
	typed        map[string]string
	focus        string
	refs         *look.Refs
	over         map[string]string
	floating     map[string]bool
	sheet        map[string]bool
	edgeSwipe    map[string]bool
	keyboard     map[string]bool
	inTask       map[string]bool
	keepPage     map[string]bool
	failLaunches int
	lastPage     map[string]int
	typing       bool
	blank        int
	slowStart    int
	splash       int
	splashing    int
	lag          int
	stale        int
	before       string
	runs         [][]string
	taps         []string
	fail         map[string]bool
	deaf         bool
	unread       bool
}

func newFakeApp() *fakeApp {
	return &fakeApp{screens: map[string][]widget{}, leads: map[string]string{}, gated: map[string]string{},
		outside: map[string]bool{}, typed: map[string]string{}, refs: look.NewRefs(), fail: map[string]bool{}, over: map[string]string{}, floating: map[string]bool{}, sheet: map[string]bool{}, edgeSwipe: map[string]bool{}, keyboard: map[string]bool{}, inTask: map[string]bool{}, keepPage: map[string]bool{}, lastPage: map[string]int{}}
}

func (f *fakeApp) screen(name string, widgets ...widget) { f.screens[name] = widgets }

func (f *fakeApp) link(screen, key, to string) { f.leads[screen+"/"+key] = to }

func (f *fakeApp) dialog(name, under string, widgets ...widget) {
	f.screens[name] = widgets
	f.over[name] = under
}

func (f *fakeApp) pages() int {
	n := 0
	for _, w := range f.screens[f.at] {
		n = max(n, w.page)
	}
	return n
}

func (f *fakeApp) window(id int, name string, page int) *ui.Window {
	pkg := fakePkg
	if f.outside[name] {
		pkg = "com.android.chrome"
	}
	win := &ui.Window{ID: id, Type: "app", Package: pkg, Active: id == 1, Focused: id == 1, Bounds: ui.Rect{R: 1080, B: 2400}}
	root := &ui.Node{Depth: 0, Class: "android.widget.FrameLayout", Bounds: ui.Rect{R: 1080, B: 2400}, Enabled: true}
	list := &ui.Node{Depth: 1, Class: "androidx.recyclerview.widget.RecyclerView", Bounds: ui.Rect{T: 100, R: 1080, B: 2400}, Enabled: true}
	pages := 0
	for _, w := range f.screens[name] {
		pages = max(pages, w.page)
	}
	if pages > 0 {
		list.Scrollable = true
		list.MoreAfter = page < pages
		list.MoreBefore = page > 0
	}
	win.Nodes = append(win.Nodes, root, list)
	row := 0
	first := 120
	if f.over[name] != "" || f.floating[name] {
		first = 900
		win.Bounds = ui.Rect{L: 100, T: 800, R: 980, B: 1600}
		root.Bounds, list.Bounds = win.Bounds, win.Bounds
	}
	for i, w := range f.screens[name] {
		if w.page != page && i != 0 {
			continue
		}
		top := first + row*150
		row++
		n := &ui.Node{Depth: 2, Bounds: ui.Rect{L: win.Bounds.L, T: top, R: win.Bounds.R, B: top + 120}, Enabled: !w.off, Selected: w.selected, Text: w.text, Hint: w.hint}
		if w.id != "" {
			n.ID = fakePkg + ":id/" + w.id
		}
		switch {
		case w.field:
			n.Class, n.Editable, n.Clickable = "android.widget.EditText", true, true
			n.Text = f.typed[w.id]
		case w.tap:
			n.Class, n.Clickable = "android.widget.Button", true
		default:
			n.Class = "android.widget.TextView"
		}
		win.Nodes = append(win.Nodes, n)
		for j, text := range w.sub {
			win.Nodes = append(win.Nodes, &ui.Node{Depth: 3, Class: "android.widget.TextView", Enabled: true, Text: text,
				Bounds: ui.Rect{L: win.Bounds.L + 20, T: top + 10 + j*50, R: win.Bounds.R - 20, B: top + 55 + j*50}})
		}
	}
	return win
}

func (f *fakeApp) Read(ctx context.Context) (*look.Listing, error) {
	f.unread = false
	at, page := f.at, f.page
	if f.stale > 0 && f.before != "" {
		f.stale--
		at, page = f.before, 0
	}
	if f.blank > 0 {
		f.blank--
		at = "<blank>"
	} else if f.splashing > 0 {
		f.splashing--
		at = "<splash>"
	}
	wins := []*ui.Window{f.window(1, at, page)}
	if f.typing {
		wins = append([]*ui.Window{{ID: 3, Type: "keyboard", Package: fakePkg, Bounds: ui.Rect{T: 1400, R: 1080, B: 2400},
			Nodes: []*ui.Node{{Depth: 0, Class: "Keyboard", Bounds: ui.Rect{T: 1400, R: 1080, B: 2400}, Enabled: true}}}}, wins...)
	}
	if under := f.over[at]; under != "" {
		wins = append(wins, f.window(2, under, 0))
	}
	s := &ui.Screen{Platform: "android", Width: 1080, Height: 2400, Windows: wins}
	s.Link()
	return look.Build(s, f.refs), nil
}

var (
	selID   = regexp.MustCompile(`id: "((?:[^"\\]|\\.)*)"`)
	selText = regexp.MustCompile(`(?:text: |element: |^)"((?:[^"\\]|\\.)*)"`)
)

func unescape(quoted string) string {
	s, err := strconv.Unquote(`"` + quoted + `"`)
	if err != nil {
		s = quoted
	}
	return strings.ReplaceAll(s, `\`, "")
}

func (f *fakeApp) find(sel string) (*widget, error) {
	id, text := "", ""
	if m := selID.FindStringSubmatch(sel); m != nil {
		id = unescape(m[1])
	} else if m := selText.FindStringSubmatch(sel); m != nil {
		text = unescape(m[1])
	}
	for i := range f.screens[f.at] {
		w := &f.screens[f.at][i]
		if (id != "" && w.id == id) || (text != "" && (w.text == text || w.hint == text)) {
			return w, nil
		}
	}
	return nil, fmt.Errorf("no element matches %s on %s", sel, f.at)
}

func (f *fakeApp) open(name string) {
	if name != f.at {
		f.before, f.stale = f.at, f.lag
	}
	f.typing = f.keyboard[name]
	f.lastPage[f.at] = f.page
	f.at, f.page, f.typed, f.focus = name, 0, map[string]string{}, ""
	if f.keepPage[name] {
		f.page = f.lastPage[name]
	}
}

func (f *fakeApp) Run(ctx context.Context, steps []string) error {
	f.runs = append(f.runs, steps)
	for _, step := range steps {
		name, arg, _ := strings.Cut(step, ": ")
		switch name {
		case "launchApp":
			if f.failLaunches > 0 {
				f.failLaunches--
				return fmt.Errorf("agent did not answer \"awaitPackage\" within 25s")
			}
			if arg == "{stopApp: false}" && f.inTask[f.at] {
				continue
			}
			if arg == "{stopApp: false}" && f.outside[f.at] && len(f.stack) > 0 {
				prev := f.stack[len(f.stack)-1]
				f.stack = f.stack[:len(f.stack)-1]
				f.open(prev)
				continue
			}
			f.stack = nil
			f.lastPage = map[string]int{}
			f.open("home")
			f.blank = f.slowStart
			f.splashing = f.splash
			f.unread = true
		case "back":
			if len(f.stack) == 0 {
				f.open("launcher")
				continue
			}
			prev := f.stack[len(f.stack)-1]
			f.stack = f.stack[:len(f.stack)-1]
			f.open(prev)
		case "hideKeyboard":
			f.typing = false
		case "scroll":
			if f.page < f.pages() {
				f.page++
			}
		case "scrollUntilVisible":
			w, err := f.find(arg)
			if err != nil {
				return err
			}
			if w.page < f.page && !strings.Contains(arg, "direction: UP") {
				return fmt.Errorf("%s is above the view", arg)
			}
			f.page = w.page
		case "swipe":
			if arg == "{direction: DOWN}" {
				if f.page > 0 {
					f.page--
				}
				continue
			}
			if strings.Contains(arg, `start: "1%,50%"`) && f.edgeSwipe[f.at] && len(f.stack) > 0 {
				prev := f.stack[len(f.stack)-1]
				f.stack = f.stack[:len(f.stack)-1]
				f.open(prev)
				continue
			}
			if !strings.Contains(arg, `"Sheet Grabber"`) || !strings.Contains(arg, "direction: DOWN") || !f.sheet[f.at] {
				continue
			}
			prev := f.stack[len(f.stack)-1]
			f.stack = f.stack[:len(f.stack)-1]
			f.open(prev)
		case "inputText":
			f.typed[f.focus] = unescape(strings.Trim(arg, `"`))
		case "tapOn":
			if strings.Contains(arg, "point:") {
				if f.floating[f.at] && len(f.stack) > 0 {
					prev := f.stack[len(f.stack)-1]
					f.stack = f.stack[:len(f.stack)-1]
					f.open(prev)
				}
				continue
			}
			if f.splashing > 0 {
				return fmt.Errorf("no element matches %s on the splash", arg)
			}
			w, err := f.find(arg)
			if err != nil {
				return err
			}
			if f.deaf && f.unread {
				continue
			}
			if w.page != f.page {
				return fmt.Errorf("%s is not in view", arg)
			}
			key := w.id
			if key == "" {
				key = w.text
			}
			f.taps = append(f.taps, f.at+"/"+key)
			if f.fail[f.at+"/"+key] {
				return fmt.Errorf("%s did not respond", arg)
			}
			if w.field {
				f.focus = w.id
				continue
			}
			if w.off {
				continue
			}
			if need := f.gated[f.at+"/"+key]; need != "" && f.typed[need] == "" {
				continue
			}
			to, ok := f.leads[f.at+"/"+key]
			if !ok {
				continue
			}
			if to == "<back>" {
				prev := f.stack[len(f.stack)-1]
				f.stack = f.stack[:len(f.stack)-1]
				f.open(prev)
				continue
			}
			from := f.at
			f.stack = append(f.stack, f.at)
			f.open(to)
			if n := f.slow[from+"/"+key]; n > 0 {
				f.before, f.stale = from, n
			}
		default:
			return fmt.Errorf("the fake app does not know %q", step)
		}
	}
	return nil
}

func (f *fakeApp) tapped(key string) int {
	n := 0
	for _, t := range f.taps {
		if t == key {
			n++
		}
	}
	return n
}

func shop() *fakeApp {
	f := newFakeApp()
	f.screen("home", title("Shop"), button("open_settings", "Settings"), button("open_catalog", "Catalog"),
		button("open_signin", "Sign in"), button("open_help", "Help"))
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"),
		button("open_account", "Account"), button("delete_account", "Delete account"))
	f.screen("account", title("Account"), button("back", "Back"), label("plan", "Plan: Free"))
	f.screen("catalog", title("Catalog"), button("back", "Back"),
		button("item_1", "Kettle"), button("item_2", "Toaster"), button("item_3", "Mixer"),
		button("item_4", "Blender"), button("item_5", "Grinder"), button("item_6", "Juicer"))
	f.screen("detail", title("Product"), button("back", "Back"), button("add_to_cart", "Add to cart"), label("price", "$20"))
	f.screen("signin", title("Welcome back"), button("back", "Back"), field("email", "Email"), button("continue", "Continue"))
	f.screen("welcome", title("Hello"), label("greeting", "Signed in"))
	f.screen("help", title("Help"), button("back", "Back"), button("docs_link", "Open docs"),
		onPage(1, button("contact", "Contact us")), onPage(1, label("version", "Version 1")))
	f.screen("contact", title("Contact"), button("back", "Back"), label("address", "1 Main Street"))
	f.screen("browser", title("Docs"))
	f.screen("launcher", title("Apps"))
	f.outside["browser"], f.outside["launcher"] = true, true
	f.link("home", "open_settings", "settings")
	f.link("home", "open_catalog", "catalog")
	f.link("home", "open_signin", "signin")
	f.link("home", "open_help", "help")
	f.link("settings", "open_account", "account")
	f.link("settings", "delete_account", "home")
	for i := 1; i <= 6; i++ {
		f.link("catalog", fmt.Sprintf("item_%d", i), "detail")
	}
	f.link("signin", "continue", "welcome")
	f.gated["signin/continue"] = "email"
	f.link("help", "contact", "contact")
	f.link("help", "docs_link", "browser")
	for _, s := range []string{"settings", "account", "catalog", "detail", "signin", "help", "contact"} {
		f.link(s, "back", "<back>")
	}
	return f
}

func crawl(t *testing.T, f *fakeApp, opt Options) (*Map, *Crawler) {
	t.Helper()
	m := New(fakePkg, "android", []string{"launchApp"})
	return m, resume(t, f, m, opt)
}

func resume(t *testing.T, f *fakeApp, m *Map, opt Options) *Crawler {
	t.Helper()
	opt.Sleep = func(context.Context, time.Duration) {}
	c := NewCrawler(m, f, opt)
	if err := c.Crawl(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func screenNamed(t *testing.T, m *Map, name string) *Screen {
	t.Helper()
	for _, s := range m.Screens {
		if s.Names.Display == name {
			return s
		}
	}
	t.Fatalf("no screen named %q; the map has:\n%s", name, m.Summary(true))
	return nil
}

func actionOn(t *testing.T, s *Screen, label string) *Action {
	t.Helper()
	for _, a := range s.Actions {
		if a.Label == label {
			return a
		}
	}
	t.Fatalf("%q has no action %q", s.Names.Display, label)
	return nil
}

func checker(m *Map, f *fakeApp) *Crawler {
	return NewCrawler(m, f, Options{Back: true, Sleep: func(context.Context, time.Duration) {}})
}
