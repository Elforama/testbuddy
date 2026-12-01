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
