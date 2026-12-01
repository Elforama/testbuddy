package appmap

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/look"
	"github.com/elforama/testbuddy/internal/ui"
)

func webScreen(nodes ...*ui.Node) *look.Listing {
	win := &ui.Window{ID: 1, Type: "app", Package: "https://example.com/login", Active: true, Focused: true, Bounds: ui.Rect{R: 1280, B: 800}}
	root := &ui.Node{Depth: 0, Class: "body", Bounds: ui.Rect{R: 1280, B: 800}, Enabled: true}
	win.Nodes = append([]*ui.Node{root}, nodes...)
	s := &ui.Screen{Platform: "web", Width: 1280, Height: 800, Windows: []*ui.Window{win}}
	s.Link()
	return look.Build(s, look.NewRefs())
}

func TestACentredCardOnAWebPageIsNotAnOverlay(t *testing.T) {
	v := Extract(webScreen(
		node(1, "h1", "Sign in", "", ui.Rect{L: 440, T: 30, R: 840, B: 70}, false),
		node(1, "input:email", "", "email", ui.Rect{L: 440, T: 200, R: 840, B: 240}, false),
		node(1, "button", "Continue", "continue", ui.Rect{L: 440, T: 260, R: 840, B: 300}, true),
	))
	if v.Modal || v.Overlay != "" {
		t.Errorf("a login card is a %q overlay", v.Overlay)
	}
}

func TestAShowSheetButtonDoesNotMakeASheet(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "StaticText", "Settings", "", ui.Rect{L: 20, T: 60, R: 200, B: 100}, false),
		node(1, "Button", "Options", "show_bottom_sheet_button", ui.Rect{L: 0, T: 200, R: 390, B: 260}, true),
		node(1, "Button", "Reorder", "", ui.Rect{L: 0, T: 300, R: 390, B: 360}, true),
		node(1, "Button", "Help", "help", ui.Rect{L: 0, T: 700, R: 390, B: 760}, true),
	))
	if v.Overlay == "sheet" {
		t.Errorf("a screen with a show-sheet button is a sheet")
	}
}

func TestTabsSharingOneIDAreToldApartByTheirSelector(t *testing.T) {
	tab := func(label string, selected bool) *Action {
		return &Action{Label: label, ID: "tab_button", Selector: `{id: "tab_button", text: "` + label + `"}`, Status: StatusPending, Selected: selected}
	}
	lists := &Screen{ID: "s1", Kind: KindScreen, Actions: []*Action{tab("Lists", true), tab("Recipes", false), tab("You", false)}}
	recipes := &Screen{ID: "s2", Kind: KindScreen, Actions: []*Action{tab("You", false), tab("Recipes", true), tab("Lists", false)}}
	if a := wayBack(lists, recipes); a == nil || a.Label != "Lists" {
		t.Fatalf("way back from Recipes: %+v, want the Lists tab", a)
	}
}

func TestOnlyNavigationExitsAreWaysBack(t *testing.T) {
	for label, want := range map[string]bool{"Exit edit mode": true, "Close search": true, "Exit": true,
		"Exit group": false, "Close ticket": false, "Close all tabs": false, "Exit without saving": false} {
		if got := backLike.MatchString(label); got != want {
			t.Errorf("%q back-like %v, want %v", label, got, want)
		}
	}
}

func TestATrailingButtonBesideBackIsNotATitle(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "Button", "Back", "", ui.Rect{L: 0, T: 60, R: 60, B: 110}, true),
		node(1, "Button", "Edit", "", ui.Rect{L: 320, T: 60, R: 380, B: 110}, true),
		node(1, "StaticText", "Pancakes", "", ui.Rect{L: 20, T: 160, R: 300, B: 200}, false),
	))
	if v.Title == "Edit" {
		t.Errorf("titled by the trailing Edit button")
	}
}

func TestAWebTitleAtTheTopOfThePageIsATitle(t *testing.T) {
	v := Extract(webScreen(
		node(1, "h1", "Dashboard", "", ui.Rect{L: 20, T: 8, R: 400, B: 40}, false),
		node(1, "a", "Reports", "reports", ui.Rect{L: 20, T: 100, R: 1260, B: 140}, true),
		node(1, "a", "Settings", "settings", ui.Rect{L: 20, T: 150, R: 1260, B: 190}, true),
		node(1, "p", "Welcome back", "", ui.Rect{L: 20, T: 220, R: 1260, B: 600}, false),
	))
	if v.Title != "Dashboard" {
		t.Errorf("titled %q, want Dashboard", v.Title)
	}
}

func TestARepeatedFormIsOneLinkWhateverWasTyped(t *testing.T) {
	m := New(fakePkg, "android", []string{"launchApp"})
	a, b := &Screen{ID: "s1"}, &Screen{ID: "s2"}
	m.Screens = []*Screen{a, b}
	m.addEdge(a, b, []string{`tapOn: {id: "email"}`, `inputText: "tester+k3f9@example.com"`, `tapOn: {id: "continue"}`}, "Continue", "input")
	m.addEdge(a, b, []string{`tapOn: {id: "email"}`, `inputText: "tester+p2q8@example.com"`, `tapOn: {id: "continue"}`}, "Continue", "input")
	if len(m.Edges) != 1 {
		t.Errorf("%d edges for one form filled twice, want 1", len(m.Edges))
	}
}

func TestABareUUIDIdSharesAStem(t *testing.T) {
	if family("69b0d4df-5c26-42f8-88d9-e0ea71f37c83") != family("761c8712-6007-4fc2-80ba-1521084c4de9") {
		t.Errorf("two bare UUID ids are different kinds")
	}
}

func TestAnAndroidPopupMenuWindowIsAMenu(t *testing.T) {
	main := &ui.Window{ID: 1, Type: "app", Package: fakePkg, Bounds: ui.Rect{R: 1080, B: 2400},
		Nodes: []*ui.Node{{Depth: 0, Class: "android.widget.FrameLayout", Bounds: ui.Rect{R: 1080, B: 2400}, Enabled: true},
			{Depth: 1, Class: "android.widget.TextView", Text: "Lists", Bounds: ui.Rect{L: 40, T: 120, R: 400, B: 200}, Enabled: true}}}
	pop := &ui.Window{ID: 2, Type: "app", Package: fakePkg, Active: true, Focused: true, Bounds: ui.Rect{L: 600, T: 150, R: 1060, B: 600},
		Nodes: []*ui.Node{{Depth: 0, Class: "android.widget.FrameLayout", Bounds: ui.Rect{L: 600, T: 150, R: 1060, B: 600}, Enabled: true},
			{Depth: 1, Class: "android.widget.TextView", Text: "Share", Clickable: true, Bounds: ui.Rect{L: 600, T: 160, R: 1060, B: 280}, Enabled: true},
			{Depth: 1, Class: "android.widget.TextView", Text: "Rename", Clickable: true, Bounds: ui.Rect{L: 600, T: 290, R: 1060, B: 410}, Enabled: true}}}
	s := &ui.Screen{Platform: "android", Width: 1080, Height: 2400, Windows: []*ui.Window{pop, main}}
	s.Link()
	if v := Extract(look.Build(s, look.NewRefs())); v.Overlay != "menu" {
		t.Errorf("a pop-up menu window is %q", v.Overlay)
	}
}

func TestAnIconInsideAButtonBesideBackIsNotATitle(t *testing.T) {
	options := node(1, "Button", "Recipe options", "recipe_overflow_menu_button", ui.Rect{L: 320, T: 60, R: 380, B: 110}, true)
	v := Extract(iosScreen(
		node(1, "Button", "Recipes", "BackButton", ui.Rect{L: 0, T: 60, R: 100, B: 110}, true),
		options,
		&ui.Node{Depth: 2, Class: "Image", Desc: "More", ID: "ellipsis", Bounds: ui.Rect{L: 330, T: 70, R: 370, B: 100}, Enabled: true},
		node(1, "StaticText", "TB Pancakes", "", ui.Rect{L: 20, T: 200, R: 300, B: 240}, false),
	))
	if v.Title == "More" {
		t.Errorf("titled by the icon inside Recipe options")
	}
}

func TestATapOnSomethingNoLongerThereIsNotRetried(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Groceries"), button("milk", "Milk"), button("eggs", "Eggs"), label("todo", "To do"))
	m := New(fakePkg, "android", []string{"launchApp"})
	c := NewCrawler(m, f, Options{Sleep: func(context.Context, time.Duration) {}})
	f.Run(context.Background(), []string{"launchApp"})
	l, v, _ := c.read(context.Background())
	s := c.record(l, v, KindScreen, nil, nil, 0, "")
	s.Actions = append(s.Actions, &Action{Label: "Dairy & eggs", Selector: `{id: "header_dairy"}`, Status: StatusPending, Kind: "Button"})
	c.at, c.top = s, true
	c.explore(context.Background(), s)
	gone := s.Actions[len(s.Actions)-1]
	if gone.Status != StatusGone {
		t.Errorf("a header no longer on the screen is %s, want gone", gone.Status)
	}
}

func TestATapThatOnlyRelabelsItsRowStaysOnTheScreen(t *testing.T) {
	f := newFakeApp()
	names := []string{"Tiles", "Rings", "Orbits", "Blobs"}
	key := func(paused map[string]bool) string {
		k := "home"
		for _, n := range names {
			if paused[n] {
				k += "_" + n
			}
		}
		return k
	}
	var build func(i int, paused map[string]bool)
	build = func(i int, paused map[string]bool) {
		if i == len(names) {
			ws := []widget{title("Animations"), button("open_info", "About"), label("hint", "Tap one to pause it")}
			for _, n := range names {
				l := n + " loader"
				if paused[n] {
					l += ", Paused"
				}
				ws = append(ws, plainButton(l))
			}
			f.screen(key(paused), ws...)
			f.link(key(paused), "open_info", "info")
			for _, n := range names {
				next := map[string]bool{}
				for k, v := range paused {
					next[k] = v
				}
				next[n] = !paused[n]
				l := n + " loader"
				if paused[n] {
					l += ", Paused"
				}
				f.link(key(paused), l, key(next))
			}
			return
		}
		build(i+1, paused)
		with := map[string]bool{names[i]: true}
		for k, v := range paused {
			with[k] = v
		}
		build(i+1, with)
	}
	build(0, map[string]bool{})
	f.screen("info", title("About"), button("back", "Back"), label("v", "Version 1"))
	f.link("info", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	for _, s := range m.Screens {
		if s.Kind == KindState {
			t.Fatalf("pausing an animation made a state %q:\n%s", s.Names.Display, m.Summary(true))
		}
	}
}

func TestARelaunchSaysWhatWentWrongOnTheWayBack(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_a", "Alpha"), button("open_b", "Beta"))
	f.screen("a", title("Alpha"), button("back", "Back"), label("x", "a"))
	f.screen("b", title("Beta"), button("back", "Back"), label("y", "b"))
	f.link("home", "open_a", "a")
	f.link("home", "open_b", "b")
	f.link("a", "back", "<back>")
	f.link("b", "back", "<back>")
	m, c := crawl(t, f, Options{})
	var said []string
	c.Opt.Progress = func(s string) { said = append(said, s) }
	f.fail["a/back"] = true
	f.stack = []string{"home"}
	f.open("a")
	c.GoTo(context.Background(), screenNamed(t, m, "Beta"))
	for _, s := range said {
		if strings.Contains(s, "relaunching") && strings.Contains(s, "did not respond") {
			return
		}
	}
	t.Errorf("the relaunch does not say the Back tap failed:\n%s", strings.Join(said, "\n"))
}

func TestASearchFieldBesideBackNamesTheScreen(t *testing.T) {
	field := &ui.Node{Depth: 1, Class: "TextField", Hint: "Search items", ID: "list_search_field", Bounds: ui.Rect{L: 70, T: 60, R: 300, B: 110}, Enabled: true, Focused: true, Clickable: true}
	v := Extract(iosScreen(
		node(1, "Button", "Back", "", ui.Rect{L: 0, T: 60, R: 60, B: 110}, true),
		field,
		node(1, "Button", "Clear search", "", ui.Rect{L: 320, T: 60, R: 380, B: 110}, true),
		node(1, "StaticText", "TO DO", "", ui.Rect{L: 20, T: 160, R: 120, B: 190}, false),
		node(1, "Button", "Milk", "item_name_cdaff486-4f01-4a50-bf05-a999654af094", ui.Rect{L: 20, T: 200, R: 370, B: 260}, true),
	))
	if v.Title != "Search items" {
		t.Errorf("titled %q, want Search items", v.Title)
	}
}

func TestAStepThatLandsElsewhereGoesOnFromThere(t *testing.T) {
	f := tabbedApp()
	f.screen("home", append([]widget{title("Lists"), button("open_pay", "Upgrade")}, tabs("tab_lists")...)...)
	f.screen("you", append([]widget{title("You"), button("open_pay", "Upgrade"), button("open_dev", "Developer")}, tabs("tab_you")...)...)
	f.screen("pay", title("Go Pro"), button("close", "Close"), label("price", "$9.99"))
	f.screen("dev", title("Developer"), button("back", "Back"), label("mode", "Storage"))
	f.link("home", "open_pay", "pay")
	f.link("you", "open_pay", "pay")
	f.link("you", "open_dev", "dev")
	f.link("pay", "close", "<back>")
	f.link("dev", "back", "<back>")
	m, c := crawl(t, f, Options{})
	f.Run(context.Background(), []string{"launchApp", `tapOn: {id: "open_pay"}`})
	c.at, c.top = screenNamed(t, m, "Go Pro"), true
	f.runs = nil
	if err := c.GoTo(context.Background(), screenNamed(t, m, "Developer")); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.runs {
		if len(r) > 0 && r[0] == "launchApp" {
			t.Fatalf("relaunched though Close led to Lists, two taps from Developer; runs: %q", f.runs)
		}
	}
}

func TestARowThatLoadsLateIsNotGone(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Lists"), button("local", "TB Groceries"), label("todo", "Your lists"), button("search", "Search lists"),
		button("more", "More options"), button("all", "All"), button("mine", "Mine"), button("tab_recipes", "Recipes"), button("tab_you", "You"))
	m := New(fakePkg, "android", []string{"launchApp"})
	reads := 0
	c := NewCrawler(m, f, Options{Sleep: func(context.Context, time.Duration) {
		reads++
		if reads == 2 {
			f.screens["home"] = append(f.screens["home"], plainButton("Shared list"))
		}
	}})
	f.Run(context.Background(), []string{"launchApp"})
	l, v, _ := c.read(context.Background())
	s := c.record(l, v, KindScreen, nil, nil, 0, "")
	reads = 0
	late := &Action{Label: "Shared list", Selector: `"Shared list"`, Status: StatusPending, Kind: "Button"}
	s.Actions = []*Action{late}
	c.at, c.top = s, true
	c.explore(context.Background(), s)
	if late.Status != StatusDone {
		t.Errorf("a row that showed up a moment later is %s, want it tapped once it is there", late.Status)
	}
}

func TestAnAndroidSearchFieldsPlaceholderNamesTheScreen(t *testing.T) {
	w := &ui.Window{ID: 1, Type: "app", Package: fakePkg, Active: true, Focused: true, Bounds: ui.Rect{R: 1280, B: 2856}}
	w.Nodes = []*ui.Node{
		{Depth: 0, Class: "android.widget.FrameLayout", Bounds: ui.Rect{R: 1280, B: 2856}, Enabled: true},
		{Depth: 1, Class: "android.widget.ImageButton", Desc: "Back", Clickable: true, Bounds: ui.Rect{L: 20, T: 180, R: 160, B: 320}, Enabled: true},
		{Depth: 1, Class: "android.widget.EditText", Editable: true, Focused: true, Clickable: true, Bounds: ui.Rect{L: 180, T: 180, R: 1000, B: 320}, Enabled: true},
		{Depth: 2, Class: "android.widget.TextView", Text: "Search items", Bounds: ui.Rect{L: 200, T: 210, R: 600, B: 290}, Enabled: true},
		{Depth: 1, Class: "android.widget.ImageButton", Desc: "Clear search", Clickable: true, Bounds: ui.Rect{L: 1100, T: 180, R: 1240, B: 320}, Enabled: true},
		{Depth: 1, Class: "android.widget.TextView", Text: "TO DO", Bounds: ui.Rect{L: 40, T: 500, R: 300, B: 580}, Enabled: true},
		{Depth: 1, Class: "android.widget.TextView", Text: "Milk", Clickable: true, Bounds: ui.Rect{L: 40, T: 620, R: 1240, B: 760}, Enabled: true},
	}
	s := &ui.Screen{Platform: "android", Width: 1280, Height: 2856, Windows: []*ui.Window{w}}
	s.Link()
	if got := Extract(look.Build(s, look.NewRefs())).Title; got != "Search items" {
		t.Errorf("titled %q, want Search items", got)
	}
}

func TestATapThatFailsOnAnotherScreenIsNotGone(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Groceries"), button("milk", "Milk"), button("eggs", "Eggs"), label("todo", "To do"))
	f.screen("other", title("Settings"), button("wifi", "Wi-Fi"), label("v", "Version 1"))
	m := New(fakePkg, "android", []string{"launchApp"})
	c := NewCrawler(m, f, Options{Sleep: func(context.Context, time.Duration) {}})
	f.Run(context.Background(), []string{"launchApp"})
	l, v, _ := c.read(context.Background())
	s := c.record(l, v, KindScreen, nil, nil, 0, "")
	f.open("other")
	if c.onScreen(context.Background(), s, s.Actions[0]) == notShown {
		t.Errorf("Milk counts as gone while the device shows another screen")
	}
}
