package appmap

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestAStateTakesTheBackButtonOfItsScreen(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Recipes"), button("open_recipe", "Pancakes"), button("open_info", "Info"))
	recipe := []widget{title("Pancakes"), button("edit", "Edit"), button("back", "Back"), button("open_print", "Print"), label("serves", "2 servings")}
	f.screen("print", title("Print"), button("back", "Back"), label("p", "Printer"))
	f.link("recipe", "open_print", "print")
	f.link("print", "back", "<back>")
	f.screen("recipe", recipe...)
	f.screen("editing", append(append([]widget{}, recipe...), label("editing", "Editing"))...)
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_recipe", "recipe")
	f.link("home", "open_info", "info")
	f.link("recipe", "edit", "editing")
	for _, s := range []string{"recipe", "editing", "info"} {
		f.link(s, "back", "<back>")
	}
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Print")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: the editing state has its screen's Back button", m.Stats.Restores)
	}
}

func TestAnIOSScreenWithNoBackButtonIsSwipedBackFromTheEdge(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Upgrade"), button("open_terms", "Terms"), button("open_info", "Info"))
	f.screen("terms", title("example.com"), button("stop", "Stop"))
	f.edgeSwipe["terms"] = true
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_terms", "terms")
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	m := New(fakePkg, "ios", []string{"launchApp"})
	resume(t, f, m, Options{})
	screenNamed(t, m, "Info")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: a swipe from the left edge closes the page", m.Stats.Restores)
	}
}

func TestAStateUsesTheLinksOfItsScreen(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Recipes"), button("open_cuisine", "Cuisine"), button("open_filter", "Meal"), label("count", "12 recipes"))
	f.dialog("filter", "home", title("Meal"), button("show", "Show 3 recipes"))
	f.screen("filtered", title("Recipes"), button("clear", "Clear all"), button("open_cuisine", "Cuisine"), button("open_filter", "Meal"), label("count", "3 recipes"))
	f.screen("cuisine", title("Cuisine"), button("back", "Back"), button("italian", "Italian"))
	f.link("home", "open_filter", "filter")
	f.link("home", "open_cuisine", "cuisine")
	f.link("filtered", "open_filter", "filter")
	f.link("filtered", "open_cuisine", "cuisine")
	f.link("filtered", "clear", "filtered")
	f.link("filter", "show", "filtered")
	f.link("cuisine", "back", "<back>")
	m, _ := crawl(t, f, Options{Deny: regexp.MustCompile(`(?i)^clear`)})
	screenNamed(t, m, "Cuisine")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: filtered Recipes has the same Cuisine button", m.Stats.Restores)
	}
}

func TestScrollingBackUpStopsAtTheTop(t *testing.T) {
	ctx := context.Background()
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_a", "Alpha"), onPage(1, button("open_b", "Beta")), onPage(2, button("open_c", "Gamma")))
	m := New(fakePkg, "android", []string{"launchApp"})
	c := NewCrawler(m, f, Options{Sleep: func(context.Context, time.Duration) {}})
	f.Run(ctx, []string{"launchApp"})
	l, v, _ := c.read(ctx)
	s := c.record(l, v, KindScreen, nil, nil, 0, "")
	f.runs = nil
	if !c.toTop(ctx, s) || len(f.runs) != 0 {
		t.Errorf("already at the top, it ran %q", f.runs)
	}
	f.page, f.runs = 2, nil
	if !c.toTop(ctx, s) || f.page != 0 || len(f.runs) > 2 {
		t.Errorf("two pages down, it ran %q and ended on page %d", f.runs, f.page)
	}
}

func TestAnUnknownScreenIsLeftByItsCloseButton(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_info", "Info"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.screen("promo", title("New feature"), button("close", "Close"), label("p", "Try it"))
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	f.link("promo", "close", "<back>")
	m, c := crawl(t, f, Options{})
	f.stack = []string{"home"}
	f.open("promo")
	f.runs = nil
	if err := c.GoTo(context.Background(), screenNamed(t, m, "Info")); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.runs {
		if len(r) > 0 && r[0] == "launchApp" {
			t.Fatalf("relaunched to leave a screen it did not know; runs: %q", f.runs)
		}
	}
}

func topicName(i int) string {
	return []string{"Apples", "Bread", "Cheese", "Dates", "Eggs", "Figs", "Grapes", "Honey", "Ice", "Jam", "Kale", "Lemons"}[i-1]
}

func feedApp(leadsTo func(i int) string) *fakeApp {
	f := newFakeApp()
	ws := []widget{title("Feed")}
	for i := 1; i <= 12; i++ {
		ws = append(ws, onPage((i-1)/3, row(plainButton(fmt.Sprintf("Post %c", 'A'+i-1)), fmt.Sprintf("Story %c", 'A'+i-1), "2 min read")))
		f.link("home", fmt.Sprintf("Post %c", 'A'+i-1), leadsTo(i))
	}
	f.screen("home", ws...)
	f.screen("post", title("Post"), button("back", "Back"), label("body", "Text"))
	f.link("post", "back", "<back>")
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("topic_%d", i)
		topic := topicName(i)
		f.screen(name, title(topic), button("back", "Back"), button("follow_"+strings.ToLower(topic), "Follow "+topic))
		f.link(name, "back", "<back>")
	}
	return f
}

func TestRowsOfAFeedAreSampledAcrossScrolls(t *testing.T) {
	f := feedApp(func(int) string { return "post" })
	m, _ := crawl(t, f, Options{})
	opened := 0
	for _, tap := range f.taps {
		if strings.HasPrefix(tap, "home/Post ") {
			opened++
		}
	}
	if opened > 4 {
		t.Errorf("opened %d posts of a feed whose posts all lead to the same screen, want a sample:\n%s", opened, m.Summary(true))
	}
}

func TestRowsThatLeadToDifferentScreensAreAllTapped(t *testing.T) {
	f := feedApp(func(i int) string { return fmt.Sprintf("topic_%d", i) })
	m, _ := crawl(t, f, Options{})
	for i := 1; i <= 12; i++ {
		screenNamed(t, m, topicName(i))
	}
}

func TestPostsWithTheirOwnTitlesAreSampled(t *testing.T) {
	f := feedApp(func(i int) string { return fmt.Sprintf("story_%d", i) })
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("story_%d", i)
		f.screen(name, title(topicName(i)+" stories"), button("back", "Back"), label("byline", "By the desk"),
			label("read", "2 min read"), label("comments", "Comments"), label("related", "Related stories"), label("footer", "End of story"))
		f.link(name, "back", "<back>")
	}
	m, _ := crawl(t, f, Options{})
	opened := 0
	for _, tap := range f.taps {
		if strings.HasPrefix(tap, "home/Post ") {
			opened++
		}
	}
	if opened > 4 {
		t.Errorf("opened %d posts whose pages share one layout, want a sample:\n%s", opened, m.Summary(true))
	}
}

func TestASelectedChipIsNotTakenForATab(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Lists"), current(button("chip_all", "All")), button("chip_mine", "Mine"), button("open_detail", "Groceries"), button("open_info", "Info"))
	f.screen("info", title("Info"), button("back", "Back"))
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	f.screen("detail", title("Groceries"), button("chip_all", "All"), label("milk", "Milk"))
	f.link("home", "open_detail", "detail")
	crawl(t, f, Options{})
	i := slices.Index(f.taps, "home/open_detail")
	if i < 0 || i+1 >= len(f.taps) || f.taps[i+1] == "detail/chip_all" {
		t.Fatalf("tapped the All chip as a way back from Groceries; taps: %q", f.taps)
	}
}

func TestLeavingAnUnknownScreenStopsWhenTheAppIsLeft(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Home"), button("open_info", "Info"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.screen("promo", title("New feature"), label("p", "Try it"))
	f.screen("launcher", title("Apps"))
	f.outside["launcher"] = true
	f.link("home", "open_info", "info")
	f.link("info", "back", "<back>")
	m, c := crawl(t, f, Options{Back: true})
	f.stack = nil
	f.open("promo")
	f.runs = nil
	c.GoTo(context.Background(), screenNamed(t, m, "Info"))
	left := false
	for _, r := range f.runs {
		step := strings.Join(r, "\n")
		if left && strings.Contains(step, "point:") {
			t.Fatalf("tapped a point after leaving the app; runs: %q", f.runs)
		}
		left = left || step == "back"
	}
}

func TestDeniedActionsAreNamedWithTheirScreen(t *testing.T) {
	var said []string
	m, _ := crawl(t, shop(), Options{Back: true, Progress: func(s string) { said = append(said, s) }})
	found := false
	for _, s := range said {
		found = found || (strings.Contains(s, `"Settings"`) && strings.Contains(s, `"Delete account"`) && strings.Contains(s, "deny list"))
	}
	if !found {
		t.Errorf("no progress line names Settings and its denied Delete account:\n%s", strings.Join(said, "\n"))
	}
	if got := strings.Join(m.Denied(), "\n"); !strings.Contains(got, `"Settings"`) || !strings.Contains(got, `"Delete account"`) {
		t.Errorf("Denied() = %q, want Settings and Delete account", got)
	}
}

func TestAScreenThatOpensWithTheKeyboardIsReadWithoutIt(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Lists"), button("open_new", "New list"))
	f.screen("new", title("New list"), field("name", "List name"), button("cancel", "Cancel"), button("icons", "Icons"),
		button("scan", "Scan"), button("plain", "Plain"), button("pretty", "Pretty"), button("pastel", "Pastel"), button("paper", "Paper"), button("picnic", "Picnic"))
	f.keyboard["new"] = true
	f.link("home", "open_new", "new")
	f.link("new", "cancel", "<back>")
	f.link("new", "picnic", "picnic")
	f.screen("picnic", title("Picnic"), button("back", "Back"), label("x", "Basket"))
	f.link("picnic", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Picnic")
}

func TestATabBarIsKnownByItsIDsWhenASelectorNeedsMore(t *testing.T) {
	tab := func(id, sel string, selected bool) *Action {
		return &Action{Label: id, ID: id, Selector: sel, Status: StatusPending, Selected: selected}
	}
	lists := &Screen{ID: "s1", Kind: KindScreen, Actions: []*Action{
		tab("lists", `{id: "lists"}`, true), tab("recipes", `{id: "recipes"}`, false), tab("pantry", `{id: "pantry"}`, false)}}
	pantry := &Screen{ID: "s4", Kind: KindScreen, Actions: []*Action{
		{Label: "Pantry", ID: "pantry_filter_pantry", Selector: `{id: "pantry_filter_pantry"}`, Status: StatusPending},
		tab("lists", `{id: "lists"}`, false), tab("recipes", `{id: "recipes"}`, false), tab("pantry", `{id: "pantry", text: "Pantry"}`, true)}}
	if a := wayBack(lists, pantry); a == nil || a.ID != "lists" {
		t.Fatalf("way back from Pantry to Lists: %+v, want the Lists tab", a)
	}
}

func TestCardsWhoseIDsShareAStemAreSampled(t *testing.T) {
	f := newFakeApp()
	ws := []widget{title("Recipes")}
	ids := []string{"69b0d4df-5c26-42f8-88d9-e0ea71f37c83", "761c8712-6007-4fc2-80ba-1521084c4de9", "71445c07-de4b-4f0a-8f8f-fdd81bb4f236",
		"818c6f14-d1f5-4b44-a8fb-a46fb7179cae", "2a848051-13e8-47ab-af08-b5c1d2e3f4a5", "9f1c2a7e-0b3d-4e11-8c77-a9f02d1e5b6c",
		"e08f2d94-f6a3-41b5-ba2c-9e870b5f17d3", "c3a1b2d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d"}
	for i, uid := range ids {
		id := "recipe_card_" + uid
		ws = append(ws, onPage(i/2, button(id, topicName(i+1)+" pie")))
		f.link("home", id, "recipe")
	}
	f.screen("home", ws...)
	f.screen("recipe", title("Recipe"), button("back", "Back"), label("serves", "2 servings"), label("steps", "Steps"))
	f.link("recipe", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	opened := 0
	for _, tap := range f.taps {
		if strings.HasPrefix(tap, "home/recipe_card_") {
			opened++
		}
	}
	if opened > 4 {
		t.Errorf("opened %d recipe cards that all lead to the same recipe page:\n%s", opened, m.Summary(true))
	}
}

func TestAScreenCloseToAKnownOneIsLeftByThatOnesLinks(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Recipes"), button("chip_meal", "Meal"), button("chip_cuisine", "Cuisine"), button("open_info", "Info"),
		label("count", "12 recipes"), label("tip", "Swipe for more"), label("shelf", "Breakfast"))
	f.screen("filtered", title("Recipes"), button("chip_meal", "Meal"), button("chip_cuisine", "Cuisine"), button("open_info", "Info"),
		label("count", "3 recipes"), label("tip", "Swipe for more"), label("clear_hint", "Filters on"))
	f.screen("info", title("Info"), button("back", "Back"), label("v", "Version 1"))
	f.link("home", "open_info", "info")
	f.link("filtered", "open_info", "info")
	f.link("info", "back", "<back>")
	m, c := crawl(t, f, Options{})
	f.stack = nil
	f.open("filtered")
	f.runs = nil
	if err := c.GoTo(context.Background(), screenNamed(t, m, "Info")); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.runs {
		if len(r) > 0 && r[0] == "launchApp" {
			t.Fatalf("relaunched from a screen that is Recipes with a filter on; runs: %q", f.runs)
		}
	}
}

func TestACustomTabOnTopOfTheAppIsClosedWithBack(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Shop"), button("open_help", "Help"))
	f.screen("help", title("Help"), button("back", "Back"), button("terms", "Terms"), button("privacy", "Privacy"), button("open_contact", "Contact us"))
	f.screen("contact", title("Contact"), button("back", "Back"), label("address", "1 Main Street"))
	f.screen("tab", title("example.com"))
	f.outside["tab"], f.inTask["tab"] = true, true
	f.link("home", "open_help", "help")
	f.link("help", "terms", "tab")
	f.link("help", "privacy", "tab")
	f.link("help", "open_contact", "contact")
	f.link("help", "back", "<back>")
	f.link("contact", "back", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	screenNamed(t, m, "Contact")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: Back closes the custom tab", m.Stats.Restores)
	}
}

func TestAScreenComingBackScrolledIsNotANewScreen(t *testing.T) {
	f := tabbedApp()
	f.screen("you", append([]widget{button("open_profile", "Edit profile"), title("You"), label("email", "me@example.com"),
		onPage(1, label("alerts", "Alerts when someone changes a shared list")), onPage(1, button("open_dev", "Developer settings"))},
		tabs("tab_you")...)...)
	f.keepPage["you"] = true
	f.screen("profile", title("Profile"), button("back", "Back"), label("name", "Test User"))
	f.screen("dev", title("Developer"), button("back", "Back"), label("mode", "Storage"))
	f.link("you", "open_profile", "profile")
	f.link("you", "open_dev", "dev")
	f.link("profile", "back", "<back>")
	f.link("dev", "back", "<back>")
	m, _ := crawl(t, f, Options{})
	for _, s := range m.Screens {
		if s.Names.Display == "Alerts when someone changes a shared list" {
			t.Fatalf("You scrolled down became a screen of its own:\n%s", m.Summary(true))
		}
	}
}

func TestEditModeIsLeftByItsExitButton(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Lists"), button("open_more", "More"), label("row", "Groceries"), label("row2", "Party"))
	f.screen("more", button("edit_lists", "Edit lists"), button("sort", "Sort by name"))
	f.floating["more"] = true
	f.screen("editing", title("Lists"), button("exit_edit", "Exit edit mode"), label("row", "Groceries"), label("row2", "Party"))
	f.link("home", "open_more", "more")
	f.link("more", "edit_lists", "editing")
	f.link("editing", "exit_edit", "home")
	m, _ := crawl(t, f, Options{})
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: Exit edit mode leaves edit mode:\n%s", m.Stats.Restores, m.Summary(true))
	}
}

func TestARouteThatScrollsDownStartsFromTheTop(t *testing.T) {
	f := newFakeApp()
	f.screen("you", title("You"), button("open_edit", "Edit profile"), onPage(1, button("open_dev", "Developer settings")),
		onPage(2, button("open_rate", "Rate the app")))
	f.keepPage["you"] = true
	f.screen("dev", title("Developer"), button("back", "Back"), button("flags", "Flags"))
	f.screen("rate", title("Rate"), button("back", "Back"), label("stars", "Five stars"))
	f.screen("edit", title("Edit"), button("back", "Back"), label("name", "Test User"))
	f.screen("flags", title("Flags"), button("back", "Back"), label("f", "is_pantry_enabled"))
	f.link("you", "open_edit", "edit")
	f.link("you", "open_dev", "dev")
	f.link("you", "open_rate", "rate")
	f.link("dev", "flags", "flags")
	for _, s := range []string{"dev", "rate", "edit", "flags"} {
		f.link(s, "back", "<back>")
	}
	f.screens["home"] = f.screens["you"]
	for k, v := range map[string]string{"open_edit": "edit", "open_dev": "dev", "open_rate": "rate"} {
		f.link("home", k, v)
	}
	f.keepPage["home"] = true
	m, _ := crawl(t, f, Options{})
	screenNamed(t, m, "Flags")
	if m.Stats.Restores != 0 {
		t.Errorf("%d relaunches, want none: You is only scrolled further down than the route starts", m.Stats.Restores)
	}
}

func TestAStartThatFailsOnceIsTriedAgain(t *testing.T) {
	f := shop()
	f.failLaunches = 1
	m := New(fakePkg, "android", []string{"launchApp"})
	c := NewCrawler(m, f, Options{Back: true, Sleep: func(context.Context, time.Duration) {}})
	if err := c.Crawl(context.Background()); err != nil {
		t.Fatalf("one failed start ended the map: %v", err)
	}
	screenNamed(t, m, "Settings")
}

func TestComingBackToAScrolledScreenKnowsItIsScrolled(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("You"), button("open_edit", "Edit profile"), onPage(1, button("open_dev", "Developer settings")),
		onPage(2, button("open_rate", "Rate the app")))
	f.keepPage["home"] = true
	f.screen("rate", title("Rate"), button("back", "Back"), label("stars", "Five stars"))
	f.screen("edit", title("Edit"), button("back", "Back"), label("name", "Test User"))
	f.screen("dev", title("Developer"), button("back", "Back"), label("mode", "Storage"))
	for k, v := range map[string]string{"open_edit": "edit", "open_dev": "dev", "open_rate": "rate"} {
		f.link("home", k, v)
		f.link(v, "back", "<back>")
	}
	m, c := crawl(t, f, Options{})
	rate := screenNamed(t, m, "Rate")
	f.Run(context.Background(), []string{"launchApp", `scrollUntilVisible: {element: {id: "open_rate"}, direction: DOWN}`, `tapOn: {id: "open_rate"}`})
	c.at, c.top = rate, true
	if _, err := c.try(context.Background(), rate, actionOn(t, rate, "Back"), nil, "tap"); err != nil {
		t.Fatal(err)
	}
	if c.at != m.Root() || c.top {
		t.Errorf("back on You scrolled to its bottom: at %s, top %v; want You, not at the top", c.name(c.at), c.top)
	}
}

func TestArrivingAtAStateNeedsTheStateNotItsScreen(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("TB Groceries"), button("aisle", "Aisle"), button("milk", "Milk"), button("eggs", "Eggs"), button("bread", "Bread"),
		label("todo", "To do"))
	f.screen("aisles", title("TB Groceries"), button("aisle", "Aisle"), button("milk", "Milk"), button("eggs", "Eggs"), button("bread", "Bread"),
		label("todo", "To do"), button("dairy", "Dairy & eggs"), button("other", "Other"))
	f.link("home", "aisle", "aisles")
	m, c := crawl(t, f, Options{})
	var aisles *Screen
	for _, s := range m.Screens {
		if s.Kind == KindState {
			aisles = s
		}
	}
	if aisles == nil {
		t.Fatalf("no state for the aisle view:\n%s", m.Summary(true))
	}
	f.Run(context.Background(), []string{"launchApp"})
	if ok, _ := c.arrive(context.Background(), aisles); ok {
		t.Errorf("the plain list was taken for its aisle view")
	}
}
