package appmap

import (
	"strings"
	"testing"
)

func tabs(on string) []widget {
	var ws []widget
	for _, t := range []struct{ id, text string }{{"tab_lists", "Lists"}, {"tab_recipes", "Recipes"}, {"tab_you", "You"}} {
		w := button(t.id, t.text)
		if t.id == on {
			w = current(w)
		}
		ws = append(ws, w)
	}
	return ws
}

func tabbedApp() *fakeApp {
	f := newFakeApp()
	f.screen("home", append([]widget{title("Lists"), button("open_list", "Groceries")}, tabs("tab_lists")...)...)
	f.screen("recipes", append([]widget{title("Recipes"), button("open_recipe", "Pancakes")}, tabs("tab_recipes")...)...)
	f.screen("you", append([]widget{title("You"), label("email", "me@example.com")}, tabs("tab_you")...)...)
	f.screen("list", title("Groceries"), button("back", "Back"), label("milk", "Milk"))
	f.screen("recipe", title("Pancakes"), button("back", "Back"), label("eggs", "2 eggs"))
	for _, s := range []string{"home", "recipes", "you"} {
		f.link(s, "tab_lists", "home")
		f.link(s, "tab_recipes", "recipes")
		f.link(s, "tab_you", "you")
	}
	f.link("home", "open_list", "list")
	f.link("recipes", "open_recipe", "recipe")
	f.link("list", "back", "<back>")
	f.link("recipe", "back", "<back>")
	return f
}

func TestTabBarTakesTheMapBackWithoutRelaunching(t *testing.T) {
	for _, back := range []bool{false, true} {
		m, _ := crawl(t, tabbedApp(), Options{Back: back})
		for _, name := range []string{"Lists", "Recipes", "You", "Groceries", "Pancakes"} {
			screenNamed(t, m, name)
		}
		if m.Stats.Restores != 0 {
			t.Errorf("system back %v: %d relaunches, want none: each tab is one tap from the others", back, m.Stats.Restores)
		}
	}
}

func TestKnownLinksTakeTheMapAcrossScreensWithoutRelaunching(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_a", "Alpha"), button("open_b", "Beta"))
	f.screen("a", title("Alpha"), button("back", "Back"), button("open_a1", "Alpha one"))
	f.screen("a1", title("Alpha one"), button("back", "Back"), label("x", "deep"))
	f.screen("b", title("Beta"), button("back", "Back"), button("open_b1", "Beta one"))
	f.screen("b1", title("Beta one"), button("back", "Back"), label("y", "deeper"))
	f.link("home", "open_a", "a")
	f.link("home", "open_b", "b")
	f.link("a", "open_a1", "a1")
	f.link("b", "open_b1", "b1")
	for _, s := range []string{"a", "a1", "b", "b1"} {
		f.link(s, "back", "<back>")
	}
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Beta one")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: Alpha reaches Beta through Back and Home", m.Stats.Restores)
	}
}

func TestLeavingTheAppReopensItWhereItWas(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Shop"), button("open_help", "Help"))
	f.screen("help", title("Help"), button("back", "Back"), button("docs_link", "Open docs"), button("open_contact", "Contact us"))
	f.screen("contact", title("Contact"), button("back", "Back"), label("address", "1 Main Street"))
	f.screen("browser", title("Docs"))
	f.outside["browser"] = true
	f.link("home", "open_help", "help")
	f.link("help", "docs_link", "browser")
	f.link("help", "open_contact", "contact")
	f.link("help", "back", "<back>")
	f.link("contact", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Contact")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: the app comes back to Help when reopened", m.Stats.Restores)
	}
	reopened := false
	for _, r := range f.runs {
		reopened = reopened || strings.Join(r, "\n") == "launchApp: {stopApp: false}"
	}
	if !reopened {
		t.Errorf("the map never reopened the app without restarting it; runs: %q", f.runs)
	}
}

func TestScrolledScreenScrollsBackUpInsteadOfRelaunching(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_a", "Alpha"), onPage(1, button("open_b", "Beta")), onPage(2, button("open_c", "Gamma")))
	for _, s := range []string{"a", "b", "c"} {
		f.screen(s, title("Screen "+s), button("back", "Back"), label("x_"+s, "body "+s))
		f.link(s, "back", "<back>")
		f.link("home", "open_"+s, s)
	}
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Screen c")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: Home is only scrolled down", m.Stats.Restores)
	}
}

func TestDialogWithoutCancelClosesWithoutRelaunching(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_size", "Size"), button("open_info", "Info"))
	f.dialog("size", "home", title("Pick a size"), button("small", "Small"), button("large", "Large"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_size", "size")
	f.link("home", "open_info", "info")
	f.link("size", "small", "<back>")
	f.link("size", "large", "<back>")
	f.link("info", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Info")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: each choice closes the dialog", m.Stats.Restores)
	}
}

func TestSheetIsSwipedAwayInsteadOfRelaunching(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Recipes"), button("open_filter", "Filter"), button("open_info", "Info"))
	f.dialog("filter", "home", button("", "Sheet Grabber"), title("Meal"), button("breakfast", "Breakfast"), button("mains", "Mains"))
	f.sheet["filter"] = true
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_filter", "filter")
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Info")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: the sheet closes when swiped down", m.Stats.Restores)
	}
}

func TestRelaunchSaysWhy(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_end", "Dead end"), button("open_info", "Info"))
	f.screen("end", title("The end"), label("z", "nothing to tap"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_end", "end")
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	var said []string
	m, _ := crawl(t, f, Options{Progress: func(s string) { said = append(said, s) }})
	if m.Stats.Restores == 0 {
		t.Fatal("want a relaunch: The end has no way out")
	}
	for _, s := range said {
		if strings.Contains(s, "relaunch") && strings.Contains(s, `"The end"`) {
			return
		}
	}
	t.Errorf("no progress line says why the app was relaunched from The end:\n%s", strings.Join(said, "\n"))
}

func TestMenuClosesWithATapOutsideItInsteadOfRelaunching(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Lists"), button("open_more", "More"), button("open_info", "Info"))
	f.screen("more", button("edit_lists", "Edit lists"), button("sort", "Sort by name"))
	f.floating["more"] = true
	f.screen("edit", title("Edit lists"), button("back", "Back"), label("hint", "Drag to reorder"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_more", "more")
	f.link("home", "open_info", "info")
	f.link("more", "edit_lists", "edit")
	f.link("edit", "back", "<back>")
	f.link("info", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Edit lists")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: a tap outside the menu closes it", m.Stats.Restores)
	}
}

func TestATabTakesTheMapTowardsAScreenWithNoKnownRoute(t *testing.T) {
	f := tabbedApp()
	f.screen("you", append([]widget{title("You"), button("open_dev", "Developer")}, tabs("tab_you")...)...)
	f.screen("dev", title("Developer"), button("back", "Back"), button("open_flags", "Flags"))
	f.screen("alerts", append([]widget{title("Alerts"), label("a", "Push notifications")}, tabs("tab_you")...)...)
	f.screen("flags", title("Flags"), button("back", "Back"), label("f", "is_pantry_enabled"))
	f.link("you", "open_dev", "dev")
	f.link("dev", "back", "alerts")
	f.link("dev", "open_flags", "flags")
	f.link("flags", "back", "<back>")
	f.link("alerts", "tab_lists", "home")
	f.link("alerts", "tab_recipes", "recipes")
	f.link("alerts", "tab_you", "you")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Flags")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: the You tab on Alerts leads back towards Developer", m.Stats.Restores)
	}
}
