package appmap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/look"
	"github.com/elforama/testbuddy/internal/ui"
)

func TestCrawlMapsScreensAndNamesThemByTitle(t *testing.T) {
	f := shop()
	m, c := crawl(t, f, Options{Back: true})
	if why := c.Stopped(); why != "" {
		t.Fatalf("stopped early: %s", why)
	}
	for _, name := range []string{"Shop", "Settings", "Account", "Catalog", "Product", "Welcome back", "Help", "Contact"} {
		screenNamed(t, m, name)
	}
	screens, _, _, external := m.count()
	if screens != 8 || external != 1 {
		t.Fatalf("want 8 screens and 1 link out of the app, got %d and %d:\n%s", screens, external, m.Summary(true))
	}
	account := screenNamed(t, m, "Account")
	want := []string{`tapOn: {id: "open_settings"}`, `tapOn: {id: "open_account"}`}
	if strings.Join(account.Path, "|") != strings.Join(want, "|") {
		t.Fatalf("path to Account = %q", account.Path)
	}
}

func TestDestructiveLabelsAreNotTapped(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	a := actionOn(t, screenNamed(t, m, "Settings"), "Delete account")
	if a.Status != StatusDenied || f.tapped("settings/delete_account") != 0 {
		t.Fatalf("Delete account: status %s, tapped %d times", a.Status, f.tapped("settings/delete_account"))
	}
	f = shop()
	m, _ = crawl(t, f, Options{Back: true, Allow: regexp.MustCompile("Delete account")})
	if a := actionOn(t, screenNamed(t, m, "Settings"), "Delete account"); a.Status != StatusDone {
		t.Fatalf("with --allow, status %s", a.Status)
	}
}

func TestRowsOfAListAreSampledOnceTheyLeadToTheSameScreen(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	catalog := screenNamed(t, m, "Catalog")
	done, sampled := 0, 0
	for _, a := range catalog.Actions {
		if !strings.HasPrefix(a.ID, "item_") {
			continue
		}
		switch a.Status {
		case StatusDone:
			done++
		case StatusSampled:
			sampled++
			if a.To != screenNamed(t, m, "Product").ID {
				t.Fatalf("sampled row %q leads to %q", a.Label, a.To)
			}
		}
	}
	if done != 3 || sampled != 3 {
		t.Fatalf("want 3 rows tapped and 3 sampled, got %d and %d", done, sampled)
	}
}

func TestAScrolledViewIsTheSameScreen(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	help := screenNamed(t, m, "Help")
	contact := actionOn(t, help, "Contact us")
	if len(contact.Reach) != 1 || !strings.HasPrefix(contact.Reach[0], "scrollUntilVisible:") {
		t.Fatalf("Contact us is below the fold: reach = %q", contact.Reach)
	}
	if contact.To != screenNamed(t, m, "Contact").ID {
		t.Fatalf("Contact us leads to %q", contact.To)
	}
	f.Run(context.Background(), []string{"launchApp", `tapOn: {id: "open_help"}`, "scroll"})
	l, _ := f.Read(context.Background())
	if place := m.Where(l); !place.Known || place.ID != help.ID {
		t.Fatalf("scrolled Help is read as %+v", place)
	}
}

func TestLinksOutOfTheAppAreRecordedNotFollowed(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	docs := actionOn(t, screenNamed(t, m, "Help"), "Open docs")
	out := m.Screen(docs.To)
	if out == nil || out.Kind != KindExternal || len(out.Actions) != 0 {
		t.Fatalf("Open docs leads to %+v", out)
	}
}

func TestInputsLetTheCrawlPassAForm(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	for _, s := range m.Screens {
		if s.Names.Title == "Hello" {
			t.Fatal("reached the signed-in screen without typing an email")
		}
	}
	f = shop()
	m, _ = crawl(t, f, Options{Back: true, Inputs: AutoInputs()})
	hello := screenNamed(t, m, "Hello")
	edges, err := m.FromLaunch(hello)
	if err != nil {
		t.Fatal(err)
	}
	last := edges[len(edges)-1]
	want := []string{`tapOn: {id: "email"}`, `inputText: "tester@example.com"`, `tapOn: {id: "continue"}`}
	if last.Kind != "input" || strings.Join(last.Steps, "|") != strings.Join(want, "|") {
		t.Fatalf("edge into Hello: %s %q", last.Kind, last.Steps)
	}
}

func TestACrawlStoppedByItsBudgetContinues(t *testing.T) {
	f := shop()
	m, c := crawl(t, f, Options{Back: true, MaxActions: 5})
	if c.Stopped() == "" {
		t.Fatal("5 actions should not finish the map")
	}
	path := filepath.Join(t.TempDir(), "map.json")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c := resume(t, f, loaded, Options{Back: true}); c.Stopped() != "" {
		t.Fatalf("second run stopped: %s", c.Stopped())
	}
	full, _ := crawl(t, shop(), Options{Back: true})
	if got, want := len(loaded.Screens), len(full.Screens); got != want {
		t.Fatalf("resumed map has %d screens, a single run %d:\n%s", got, want, loaded.Summary(true))
	}
}

func TestPathFlowAssertsEachScreenByItsAnchor(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	account := screenNamed(t, m, "Account")
	edges, err := m.FromLaunch(account)
	if err != nil {
		t.Fatal(err)
	}
	yaml := m.Flow("Reach Account", edges)
	want := `appId: com.example.shop
name: "Reach Account"
---
- launchApp
- assertVisible: {id: "open_settings"}
- tapOn: {id: "open_settings"}
- assertVisible: {id: "wifi"}
- tapOn: {id: "open_account"}
- assertVisible: {id: "plan"}
`
	if yaml != want {
		t.Fatalf("flow:\n%s\nwant:\n%s", yaml, want)
	}
	if _, err := flow.ParseCommands("", []byte(strings.SplitN(yaml, "---\n", 2)[1])); err != nil {
		t.Fatalf("the flow does not parse: %v", err)
	}
}

func TestScreensAreFoundByAnyNameOrByWhatTheyHold(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	for query, want := range map[string]string{
		"settings":            "Settings",
		"the Settings screen": "Settings",
		"welcome back":        "Welcome back",
		"sign in":             "Welcome back",
		"catalog page":        "Catalog",
	} {
		s, err := m.Resolve(query)
		if err != nil || s.Names.Display != want {
			t.Errorf("Resolve(%q) = %v, %v; want %q", query, s, err, want)
		}
	}
	hits := m.Find("add to cart")
	if len(hits) == 0 || hits[0].Name != "Product" {
		t.Fatalf("Find(add to cart) = %+v", hits)
	}
	if _, err := m.Resolve("checkout"); err == nil {
		t.Fatal("no screen is called checkout")
	}
	screenNamed(t, m, "Help").Names.Given = []string{"Info"}
	screenNamed(t, m, "Contact").Names.Given = []string{"Info"}
	_, err := m.Resolve("info")
	if amb, ok := err.(*Ambiguous); !ok || len(amb.Hits) != 2 {
		t.Fatalf("two screens are called Info: Resolve gives %v", err)
	}
}

func TestAGivenNameWinsAndSurvivesRename(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	s := screenNamed(t, m, "Welcome back")
	s.Names.Given = []string{"Login"}
	m.Rename()
	if s.Names.Display != "Login" {
		t.Fatalf("display = %q", s.Names.Display)
	}
	if got, err := m.Resolve("welcome back"); err != nil || got != s {
		t.Fatalf("the title still finds it: %v %v", got, err)
	}
}

func TestCheckReportsALinkThatMoved(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	c := checker(m, f)
	if rep := c.Check(context.Background()); !rep.Passed() {
		t.Fatalf("an unchanged app fails its check:\n%s", rep.Text())
	}
	f.link("settings", "open_account", "help")
	rep := checker(m, f).Check(context.Background())
	if rep.Changed != 1 || rep.Failed != 0 {
		t.Fatalf("want 1 changed link:\n%s", rep.Text())
	}
	if !strings.Contains(rep.Text(), `Settings: Account now leads to Help, not Account`) {
		t.Fatalf("report:\n%s", rep.Text())
	}
}

func TestCheckReportsAButtonThatIsGone(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"), button("delete_account", "Delete account"))
	rep := checker(m, f).Check(context.Background())
	if rep.Failed == 0 {
		t.Fatalf("the Account button is gone:\n%s", rep.Text())
	}
}

func TestDiffListsWhatChangedBetweenTwoMaps(t *testing.T) {
	old, _ := crawl(t, shop(), Options{Back: true})
	f := shop()
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"),
		button("open_privacy", "Privacy"), button("delete_account", "Delete account"))
	f.screen("privacy", title("Privacy"), button("back", "Back"), label("policy", "We keep nothing"))
	f.link("settings", "open_privacy", "privacy")
	f.link("privacy", "back", "<back>")
	now, _ := crawl(t, f, Options{Back: true})
	text := Diff(old, now).Text()
	for _, want := range []string{`+ screen "Privacy"`, `- screen "Account"`, `+ Button "Privacy"`, `- Button "Account"`} {
		if !strings.Contains(text, want) {
			t.Errorf("diff lacks %q:\n%s", want, text)
		}
	}
	if !Diff(old, old).Empty() {
		t.Fatalf("a map differs from itself:\n%s", Diff(old, old).Text())
	}
}

func TestCoverFollowsFlowsOverTheMap(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	cmds, err := flow.ParseCommands("", []byte("- launchApp\n- tapOn: {id: open_settings}\n- tapOn: Account\n- assertVisible: Plan.*\n"))
	if err != nil {
		t.Fatal(err)
	}
	cov := m.Cover([]*flow.Flow{{Commands: cmds}})
	if cov.Covered != 3 || cov.Unresolved != 0 {
		t.Fatalf("coverage: %+v", cov)
	}
}

func TestTwoItemsOfOneTemplateAreOneScreen(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	f.screen("detail", title("Espresso machine"), button("back", "Back"), button("add_to_cart", "Add to cart"), label("price", "$340"))
	f.Run(context.Background(), []string{"launchApp", `tapOn: {id: "open_catalog"}`, `tapOn: {id: "item_5"}`})
	l, _ := f.Read(context.Background())
	if place := m.Where(l); !place.Known || place.Screen != "Product" {
		t.Fatalf("another product is read as %+v", place)
	}
}

func TestAnUnknownScreenIsNotForcedOntoAKnownOne(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	f.screen("home", title("Maintenance"), label("notice", "Back soon"), button("retry", "Retry"))
	f.Run(context.Background(), []string{"launchApp"})
	l, _ := f.Read(context.Background())
	if place := m.Where(l); place.Known {
		t.Fatalf("a screen the map never saw is read as %+v", place)
	}
}

func TestAFailedTapIsRecordedAndTheCrawlGoesOn(t *testing.T) {
	f := shop()
	f.fail["settings/wifi"] = true
	m, _ := crawl(t, f, Options{Back: true})
	if a := actionOn(t, screenNamed(t, m, "Settings"), "Wi-Fi"); a.Status != StatusFailed {
		t.Fatalf("Wi-Fi: %s", a.Status)
	}
	screenNamed(t, m, "Account")
}

func TestWithoutABackKeyItReturnsByTheScreensOwnBackButton(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{})
	screens, _, _, _ := m.count()
	if screens != 8 {
		t.Fatalf("want 8 screens without a back key, got %d:\n%s", screens, m.Summary(true))
	}
	if m.Stats.Restores > 12 {
		t.Fatalf("%d relaunches: the Back buttons should save most of them", m.Stats.Restores)
	}
}

func TestSameLayoutUnderDifferentTitlesFromDifferentButtonsIsTwoScreens(t *testing.T) {
	f := shop()
	f.screen("home", title("Shop"), button("open_terms", "Terms"), button("open_privacy", "Privacy"))
	f.screen("terms", title("Terms of use"), button("back", "Back"), label("doc_body", "You agree."), button("doc_print", "Print"))
	f.screen("privacy", title("Privacy policy"), button("back", "Back"), label("doc_body", "We keep nothing."), button("doc_print", "Print"))
	f.link("home", "open_terms", "terms")
	f.link("home", "open_privacy", "privacy")
	f.link("terms", "back", "<back>")
	f.link("privacy", "back", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	terms, privacy := screenNamed(t, m, "Terms of use"), screenNamed(t, m, "Privacy policy")
	f.Run(context.Background(), []string{"launchApp", `tapOn: {id: "open_privacy"}`})
	l, _ := f.Read(context.Background())
	if place := m.Where(l); !place.Known || place.ID != privacy.ID {
		t.Fatalf("Privacy policy is read as %+v (terms is %s)", place, terms.ID)
	}
}

func TestContentThatLoadsLateIsAStateOfItsScreen(t *testing.T) {
	f := shop()
	f.screen("home", title("Shop"), button("open_orders", "Orders"))
	f.screen("orders", title("Orders"), button("back", "Back"), button("open_order", "Latest order"), label("orders_status", "Loading"))
	f.screen("order", title("Order"), button("back", "Back"), label("order_total", "$20"))
	f.screen("orders_loaded", title("Orders"), button("back", "Back"), button("open_order", "Latest order"), label("orders_status", "Loaded"),
		label("orders_count", "3 orders"), button("orders_filter", "Filter"), button("orders_export", "Export"), button("orders_sort", "Sort"))
	f.link("home", "open_orders", "orders")
	f.link("orders", "back", "<back>")
	f.link("orders", "open_order", "order")
	f.link("order", "back", "orders_loaded")
	m, _ := crawl(t, f, Options{})
	orders := screenNamed(t, m, "Orders")
	for _, s := range m.Screens {
		if s != orders && s.Heading == "Orders" && (s.Kind != KindState || s.Parent != orders.ID) {
			t.Fatalf("the loaded Orders screen is %s %q with parent %q:\n%s", s.Kind, s.Names.Display, s.Parent, m.Summary(true))
		}
	}
}

func TestAScreenStillChangingWhenFirstReadIsMappedOnce(t *testing.T) {
	steady, _ := crawl(t, shop(), Options{Back: true})
	f := shop()
	f.lag = 2
	m, _ := crawl(t, f, Options{Back: true})
	if got, want := m.Summary(true), steady.Summary(true); got != want {
		t.Fatalf("a slow transition changed the map:\n%s\nwant:\n%s", got, want)
	}
	if rep := checker(m, f).Check(context.Background()); !rep.Passed() {
		t.Fatalf("check on the slow app:\n%s", rep.Text())
	}
}

func TestADialogInItsOwnWindowIsAnOverlayOfTheScreenUnderIt(t *testing.T) {
	f := shop()
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"), button("open_reset", "Clear cache"))
	f.dialog("confirm", "settings", title("Clear the cache?"), button("confirm_no", "Keep"), button("confirm_yes", "Clear"))
	f.link("settings", "open_reset", "confirm")
	f.link("confirm", "confirm_no", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	dialog := screenNamed(t, m, "Settings / Clear the cache?")
	if dialog.Kind != KindOverlay || dialog.Parent != screenNamed(t, m, "Settings").ID {
		t.Fatalf("the dialog is %s with parent %q", dialog.Kind, dialog.Parent)
	}
	if a := actionOn(t, dialog, "Keep"); a.To != dialog.Parent {
		t.Fatalf("Keep leads to %q", a.To)
	}
}

func TestAScreensAnchorMayAlsoShowUnderItsOwnOverlay(t *testing.T) {
	f := shop()
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"), button("open_reset", "Clear cache"))
	f.dialog("confirm", "settings", title("Clear the cache?"), button("confirm_no", "Keep"), button("confirm_yes", "Clear"))
	f.link("settings", "open_reset", "confirm")
	f.link("confirm", "confirm_no", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	settings := screenNamed(t, m, "Settings")
	dialog := screenNamed(t, m, "Settings / Clear the cache?")
	if settings.Anchor == "" || settings.AnchorWeak {
		t.Fatalf("Settings anchor %q weak=%v: its own dialog should not count against it", settings.Anchor, settings.AnchorWeak)
	}
	if dialog.Anchor != `{id: "confirm_no"}` || dialog.AnchorWeak {
		t.Fatalf("the dialog's anchor is %q weak=%v", dialog.Anchor, dialog.AnchorWeak)
	}
}

func TestScreensWithTheSameLayoutAreAnchoredByTheirTitle(t *testing.T) {
	f := shop()
	f.screen("home", title("Shop"), button("open_terms", "Terms"), button("open_privacy", "Privacy"))
	f.screen("terms", title("Terms of use"), button("back", "Back"), label("doc_body", "You agree."), button("doc_print", "Print"))
	f.screen("privacy", title("Privacy policy"), button("back", "Back"), label("doc_body", "We keep nothing."), button("doc_print", "Print"))
	f.link("home", "open_terms", "terms")
	f.link("home", "open_privacy", "privacy")
	f.link("terms", "back", "<back>")
	f.link("privacy", "back", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	if got := screenNamed(t, m, "Privacy policy").Anchor; got != `"Privacy policy"` {
		t.Fatalf("anchor = %s", got)
	}
}

func TestContentFloatingInTheMiddleOfTheScreenIsAnOverlay(t *testing.T) {
	f := shop()
	f.screen("settings", title("Settings"), button("back", "Back"), button("wifi", "Wi-Fi"), button("open_reset", "Clear cache"))
	f.dialog("confirm", "", title("Clear the cache?"), button("confirm_no", "Keep"), button("confirm_yes", "Clear"))
	f.floating["confirm"] = true
	f.link("settings", "open_reset", "confirm")
	f.link("confirm", "confirm_no", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	dialog := screenNamed(t, m, "Settings / Clear the cache?")
	if dialog.Kind != KindOverlay {
		t.Fatalf("a dialog listed alone is %s", dialog.Kind)
	}
}

func TestSiblingScreensThatShareMostIdsAreNotStatesOfEachOther(t *testing.T) {
	f := shop()
	f.screen("home", title("Shop"), button("open_list", "As a list"), button("open_grid", "As a grid"))
	f.screen("list", title("List"), button("back", "Back"), label("cell_a", "Kettle"), label("cell_b", "Toaster"), label("cell_c", "Mixer"), label("list_hint", "One per row"))
	f.screen("grid", title("Grid"), button("back", "Back"), label("cell_a", "Kettle"), label("cell_b", "Toaster"), label("cell_c", "Mixer"), label("grid_hint", "Three per row"))
	f.link("home", "open_list", "list")
	f.link("home", "open_grid", "grid")
	f.link("list", "back", "<back>")
	f.link("grid", "back", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	if grid := screenNamed(t, m, "Grid"); grid.Kind != KindScreen || grid.Parent != "" {
		t.Fatalf("Grid is %s with parent %q", grid.Kind, grid.Parent)
	}
}

func TestNumberedActionsFoundWhileScrollingAreSampledToo(t *testing.T) {
	f := shop()
	f.screen("home", title("Feed"), button("like_1", "Like 12"), button("like_2", "Like 7"),
		onPage(1, button("like_3", "Like 30")), onPage(1, button("like_4", "Like 2")),
		onPage(2, button("like_5", "Like 9")), onPage(2, button("like_6", "Like 41")))
	m, _ := crawl(t, f, Options{Back: true})
	if got := f.tapped("home/like_1") + f.tapped("home/like_2") + f.tapped("home/like_3") + f.tapped("home/like_4") + f.tapped("home/like_5") + f.tapped("home/like_6"); got != 3 {
		t.Fatalf("%d Like buttons tapped, want 3 and the rest sampled:\n%s", got, m.Detail(m.Root()))
	}
}

func TestRowsNamedByWhatTheyShowOpenOneScreenWhoseTitleVaries(t *testing.T) {
	f := shop()
	people := []string{"maya", "leo", "ava", "noah", "zoe", "liam", "emma"}
	rows := []widget{title("Chats")}
	for _, p := range people {
		rows = append(rows, button("chat-"+p, "Chat with "+p))
		f.screen("thread-"+p, title(strings.ToUpper(p[:1])+p[1:]), button("back", "Back"), field("message", "Message"), button("send", "Send"), label("thread_status", "Online"))
		f.link("chats", "chat-"+p, "thread-"+p)
		f.link("thread-"+p, "back", "<back>")
	}
	f.screen("home", title("Shop"), button("open_chats", "Chats"))
	f.screen("chats", rows...)
	f.link("home", "open_chats", "chats")
	m, _ := crawl(t, f, Options{Back: true})
	screens, _, _, _ := m.count()
	if screens != 3 {
		t.Fatalf("want Shop, Chats and one thread screen, got %d:\n%s", screens, m.Summary(true))
	}
	thread := screenNamed(t, m, "Chats item")
	if !thread.TitleVaries || thread.Anchor == `"Maya"` {
		t.Fatalf("thread: titleVaries=%v anchor=%s", thread.TitleVaries, thread.Anchor)
	}
	tapped := 0
	for _, p := range people {
		if f.tapped("chats/chat-"+p) > 0 {
			tapped++
		}
	}
	if tapped != 3 {
		t.Fatalf("%d chat rows tapped, want 3 and the rest sampled", tapped)
	}
}

func TestAnAppThatDrawsItsFirstFrameLateIsStillMapped(t *testing.T) {
	f := shop()
	f.slowStart = 3
	m, _ := crawl(t, f, Options{Back: true})
	screens, _, _, _ := m.count()
	if screens != 8 || m.Root().Names.Display != "Shop" {
		t.Fatalf("want the whole shop from a first screen that starts empty, got %d screens:\n%s", screens, m.Summary(false))
	}
}

func TestCoverFollowsASubFlowAndItsVariables(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	dir := t.TempDir()
	open := filepath.Join(dir, "open.yaml")
	if err := os.WriteFile(open, []byte("appId: com.example.shop\n---\n- launchApp\n- tapOn: {id: \"open_${WHERE}\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "account.yaml")
	if err := os.WriteFile(main, []byte("appId: com.example.shop\n---\n- runFlow: {file: open.yaml, env: {WHERE: settings}}\n- tapOn: {id: open_account}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := flow.ParseFile(main)
	if err != nil {
		t.Fatal(err)
	}
	cov := m.Cover([]*flow.Flow{f})
	if cov.Covered != 3 || cov.Unresolved != 0 {
		t.Fatalf("coverage through a sub-flow: %+v", cov)
	}
}

func TestAMenuWhoseIdsShareAPrefixIsNotAListOfRows(t *testing.T) {
	f := shop()
	f.screen("home", title("Examples"), button("open_list", "Long list"), button("open_grid", "Grid"), button("open_form", "Form"),
		button("open_about", "About"), button("open_refresh", "Pull to refresh"), button("open_feed", "Endless feed"))
	f.screen("list", title("Long list"), button("back", "Back"), label("list_count", "100 rows"), button("list_top", "Top"))
	f.screen("grid", title("Grid"), button("back", "Back"), label("grid_cols", "3 columns"), button("grid_more", "More"))
	f.screen("form", title("Form"), button("back", "Back"), field("form_name", "Name"), button("form_save", "Save"))
	f.screen("about", title("About"), button("back", "Back"), label("about_version", "Version 2"))
	f.screen("refresh", title("Pull to refresh"), button("back", "Back"), label("feed_status", "Idle"), button("feed_row", "Row"))
	f.screen("feed", title("Endless feed"), button("back", "Back"), label("feed_status", "Idle"), button("feed_row", "Row"))
	for _, name := range []string{"list", "grid", "form", "about", "refresh", "feed"} {
		f.link("home", "open_"+name, name)
		f.link(name, "back", "<back>")
	}
	m, _ := crawl(t, f, Options{Back: true})
	refresh, feed := screenNamed(t, m, "Pull to refresh"), screenNamed(t, m, "Endless feed")
	if refresh == feed || refresh.TitleVaries || feed.TitleVaries {
		t.Fatalf("two menu entries with one layout were merged:\n%s", m.Summary(true))
	}
	edges, err := m.FromLaunch(feed)
	if err != nil || len(edges) != 1 || edges[0].Label != "Endless feed" {
		t.Fatalf("path to Endless feed: %v %v", edges, err)
	}
}

func TestShotIsTakenOnceForEachRecordedScreen(t *testing.T) {
	seen := map[string]int{}
	m, _ := crawl(t, shop(), Options{Back: true, Shot: func(s *Screen) {
		seen[s.ID]++
		s.Shot = s.ID + ".png"
	}})
	for _, s := range m.Screens {
		if s.Kind == KindExternal {
			continue
		}
		if seen[s.ID] != 1 || s.Shot != s.ID+".png" {
			t.Errorf("%s %q: shot taken %d times, saved as %q", s.ID, s.Names.Display, seen[s.ID], s.Shot)
		}
	}
}

func TestReturnByRelaunchSurvivesAnAppThatDropsATapSentBeforeItsFirstScreenIsRead(t *testing.T) {
	plain, _ := crawl(t, shop(), Options{})
	f := shop()
	f.deaf = true
	m, _ := crawl(t, f, Options{})
	if len(m.Screens) != len(plain.Screens) || len(m.Edges) != len(plain.Edges) {
		t.Errorf("mapped %d screens and %d links, want %d and %d", len(m.Screens), len(m.Edges), len(plain.Screens), len(plain.Edges))
	}
	for _, s := range m.Screens {
		if s.Unreachable != "" {
			t.Errorf("%s %q: %s", s.ID, s.Names.Display, s.Unreachable)
		}
	}
}

func TestAliasesFindTheScreenWithoutRenamingIt(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	s := screenNamed(t, m, "Settings")
	if _, err := m.Resolve("preferences"); err == nil {
		t.Fatal("before the alias, nothing is called preferences")
	}
	added, err := m.AddAliases(s, []string{"preferences", "app options", "Preferences"})
	if err != nil || len(added) != 2 {
		t.Fatalf("AddAliases = %q, %v; want two new aliases", added, err)
	}
	m.Rename()
	if s.Names.Display != "Settings" {
		t.Fatalf("an alias renamed the screen: %q", s.Names.Display)
	}
	for _, q := range []string{"preferences", "app options", "the Settings screen"} {
		if got, err := m.Resolve(q); err != nil || got != s {
			t.Errorf("Resolve(%q) = %v, %v", q, got, err)
		}
	}
	if gone := s.RemoveAliases([]string{"PREFERENCES", "nothing"}); len(gone) != 1 {
		t.Fatalf("RemoveAliases removed %q", gone)
	}
	if !reflect.DeepEqual(s.Names.Aliases, []string{"app options"}) {
		t.Fatalf("aliases left: %q", s.Names.Aliases)
	}
}

func TestAnAliasThatNamesAnotherScreenIsRefused(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	s := screenNamed(t, m, "Settings")
	_, err := m.AddAliases(s, []string{"basket", "Catalog"})
	if err == nil || !strings.Contains(err.Error(), "Catalog") {
		t.Fatalf("an alias another screen is called: %v", err)
	}
	if len(s.Names.Aliases) != 0 {
		t.Fatalf("a refused call added %q", s.Names.Aliases)
	}
}

func TestAFirstScreenWithNothingToTapIsWaitedOut(t *testing.T) {
	f := shop()
	f.screen("<splash>", title("Loading..."))
	f.splash = 12
	f.screens["home"] = append(f.screens["home"], button("open_end", "Dead end"))
	f.screen("end", title("The end"), label("z", "no way out"))
	f.link("home", "open_end", "end")
	m, _ := crawl(t, f, Options{})
	screens, _, _, _ := m.count()
	if screens != 9 || m.Root().Names.Display != "Shop" || m.Stats.Restores == 0 {
		t.Fatalf("want the whole shop behind a splash that shows nothing to tap, also after %d relaunches, got %d screens:\n%s", m.Stats.Restores, screens, m.Summary(true))
	}
}

func iosScreen(nodes ...*ui.Node) *look.Listing {
	win := &ui.Window{ID: 1, Type: "app", Package: fakePkg, Active: true, Focused: true, Bounds: ui.Rect{R: 390, B: 844}}
	root := &ui.Node{Depth: 0, Class: "Application", Bounds: ui.Rect{R: 390, B: 844}, Enabled: true}
	win.Nodes = append([]*ui.Node{root}, nodes...)
	s := &ui.Screen{Platform: "ios", Width: 390, Height: 844, Windows: []*ui.Window{win}}
	s.Link()
	return look.Build(s, look.NewRefs())
}

func TestATitleInsideANavigationBarNamesTheScreen(t *testing.T) {
	l := iosScreen(
		&ui.Node{Depth: 1, Class: "Other", ID: "Lists", Bounds: ui.Rect{T: 47, R: 390, B: 150}, Enabled: true},
		&ui.Node{Depth: 2, Class: "Button", Text: "More", ID: "overflow", Clickable: true, Bounds: ui.Rect{L: 340, T: 51, R: 380, B: 90}, Enabled: true},
		&ui.Node{Depth: 2, Class: "StaticText", Text: "Lists", Bounds: ui.Rect{L: 16, T: 105, R: 200, B: 140}, Enabled: true},
		&ui.Node{Depth: 1, Class: "Button", Text: "All", ID: "filter_all", Clickable: true, Bounds: ui.Rect{L: 16, T: 161, R: 100, B: 200}, Enabled: true},
	)
	if got := Title(l, nil); got != "Lists" {
		t.Fatalf("Title = %q, want Lists:\n%s", got, l.Text())
	}
}

func TestAViewAboveTheTopOfTheScreenIsNotTheTitle(t *testing.T) {
	l := iosScreen(
		&ui.Node{Depth: 1, Class: "Other", Text: "dismiss popup", Bounds: ui.Rect{T: -844, R: 390, B: 543}, Enabled: true},
		&ui.Node{Depth: 1, Class: "StaticText", Text: "Meal", Bounds: ui.Rect{L: 16, T: 574, R: 200, B: 600}, Enabled: true},
		&ui.Node{Depth: 1, Class: "Button", Text: "Breakfast", ID: "meal_breakfast", Clickable: true, Bounds: ui.Rect{L: 16, T: 623, R: 150, B: 660}, Enabled: true},
	)
	if got := Title(l, nil); got != "Meal" {
		t.Fatalf("Title = %q, want Meal:\n%s", got, l.Text())
	}
}

func TestTextInsideATappableCardIsStillNotTheTitle(t *testing.T) {
	l := iosScreen(
		&ui.Node{Depth: 1, Class: "Button", Desc: "Recipe", ID: "recipe_card", Clickable: true, Bounds: ui.Rect{T: 47, R: 390, B: 150}, Enabled: true},
		&ui.Node{Depth: 2, Class: "StaticText", Text: "Pancakes", Bounds: ui.Rect{L: 16, T: 60, R: 200, B: 90}, Enabled: true},
		&ui.Node{Depth: 2, Class: "StaticText", Text: "20 min", Bounds: ui.Rect{L: 16, T: 100, R: 200, B: 130}, Enabled: true},
	)
	if got := Title(l, nil); got == "Pancakes" || got == "20 min" {
		t.Fatalf("Title = %q, the text of a tappable card:\n%s", got, l.Text())
	}
}

func TestATitleScrolledPartlyAboveTheScreenStillNamesIt(t *testing.T) {
	l := iosScreen(
		&ui.Node{Depth: 1, Class: "StaticText", Text: "Lists", Bounds: ui.Rect{L: 16, T: -6, R: 200, B: 40}, Enabled: true},
		&ui.Node{Depth: 1, Class: "StaticText", Text: "Groceries", Bounds: ui.Rect{L: 16, T: 120, R: 200, B: 150}, Enabled: true},
		&ui.Node{Depth: 1, Class: "Button", Text: "All", ID: "filter_all", Clickable: true, Bounds: ui.Rect{L: 16, T: 161, R: 100, B: 200}, Enabled: true},
	)
	if got := Title(l, nil); got != "Lists" {
		t.Fatalf("Title = %q, want Lists:\n%s", got, l.Text())
	}
}

func TestAnAliasKeepsItsScreenWhenALaterScreenTakesTheName(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	settings := screenNamed(t, m, "Settings")
	if _, err := m.AddAliases(settings, []string{"Checkout"}); err != nil {
		t.Fatal(err)
	}
	help := screenNamed(t, m, "Help")
	help.Names.Title = "Checkout"
	m.Rename()
	if got, err := m.Resolve("Checkout"); err != nil || got != settings {
		t.Fatalf("Resolve(Checkout) = %v, %v; want the screen whose alias it is", got, err)
	}
	if _, err := m.AddAliases(help, []string{"the " + settings.ID + " screen"}); err == nil {
		t.Fatalf("an alias equal to another screen's id %s was taken", settings.ID)
	}
	help.Names.Aliases = append(help.Names.Aliases, settings.ID)
	if got, err := m.Resolve(settings.ID); err != nil || got != settings {
		t.Fatalf("Resolve(%s) = %v, %v; an id beats another screen's alias", settings.ID, got, err)
	}
}

func TestANameThatFitsNoScreenListsCandidatesAndHowToAliasOne(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	settings := screenNamed(t, m, "Settings")
	_, err := m.Resolve("shopping basket")
	if err == nil {
		t.Fatal("shopping basket resolved")
	}
	msg := err.Error()
	for _, want := range []string{settings.ID + "  Settings", "Wi-Fi", `tb map alias "shopping basket" --screen `} {
		if !strings.Contains(msg, want) {
			t.Errorf("the miss does not show %q:\n%s", want, msg)
		}
	}
	_, err = m.Resolve("o")
	if amb, ok := err.(*Ambiguous); !ok || len(amb.Candidates()) == 0 {
		t.Fatalf("a miss has no candidates: %v", err)
	}
}

func TestDenyRulesCatchDestructiveButtonsByAnyWordOrIdAndWhileDisabled(t *testing.T) {
	f := shop()
	f.screen("account", title("Account"), button("back", "Back"), label("plan", "Plan: Free"),
		plainButton("Yes, delete"), button("btn_delete", "🗑"), button("removeItem", ""),
		button("reset_password", "Forgot password?"), plainButton("Can you send me the file today?"),
		field("card", "Card number"), widget{id: "pay", text: "Pay now", tap: true, off: true})
	f.link("account", "pay", "home")
	m, _ := crawl(t, f, Options{Back: true, Deny: DefaultDeny, Inputs: AutoInputs()})
	account := screenNamed(t, m, "Account")
	for _, label := range []string{"Yes, delete", "🗑", "#removeItem", "Pay now"} {
		if a := actionOn(t, account, label); a.Status != StatusDenied {
			t.Errorf("%s: status %s, want denied", label, a.Status)
		}
	}
	for _, key := range []string{"account/btn_delete", "account/removeItem", "account/pay"} {
		if n := f.tapped(key); n != 0 {
			t.Errorf("%s tapped %d times", key, n)
		}
	}
	if n := f.tapped("account/Yes, delete"); n != 0 {
		t.Errorf("Yes, delete tapped %d times", n)
	}
	for _, label := range []string{"Forgot password?", "Can you send me the file today?"} {
		if a := actionOn(t, account, label); a.Status == StatusDenied {
			t.Errorf("%s was denied: it names where it goes, or is a long text", label)
		}
	}
}

func TestATabThatShowsOnlyTheSharedTabBarIsItsOwnScreen(t *testing.T) {
	f := newFakeApp()
	f.screen("home", title("Shop"), button("tab_home", "Home"), button("tab_saved", "Saved"), button("tab_you", "You"),
		button("open_catalog", "Catalog"), button("open_help", "Help"), button("open_deals", "Deals"))
	f.screen("saved", title("Saved"), label("", "Nothing saved yet"), button("tab_home", "Home"), button("tab_saved", "Saved"), button("tab_you", "You"))
	f.screen("catalog", title("Catalog"), button("back", "Back"), label("", "Kettle"))
	f.screen("help", title("Help"), button("back", "Back"), label("", "FAQ"))
	f.screen("deals", title("Deals"), button("back", "Back"), label("", "None today"))
	f.screen("you", title("You"), button("back", "Back"), label("", "Profile"))
	f.link("home", "tab_saved", "saved")
	f.link("home", "tab_you", "you")
	f.link("home", "open_catalog", "catalog")
	f.link("home", "open_help", "help")
	f.link("home", "open_deals", "deals")
	f.link("saved", "tab_home", "home")
	f.link("saved", "tab_you", "you")
	for _, s := range []string{"catalog", "help", "deals", "you"} {
		f.link(s, "back", "<back>")
	}
	m, _ := crawl(t, f, Options{Back: true})
	if s := m.Root(); s.Names.Display != "Shop" {
		t.Fatalf("root %q", s.Names.Display)
	}
	for _, s := range m.Screens {
		if s.Names.Display == "Saved" && s.Kind == KindScreen {
			return
		}
	}
	t.Fatalf("the Saved tab was folded into Shop:\n%s", m.Summary(true))
}

func TestARowWhoseScreenShowsOnlyTheTabBarIsNotTheListItself(t *testing.T) {
	f := newFakeApp()
	tabs := []widget{button("tab_home", "Home"), button("tab_you", "You")}
	home := []widget{title("Shop")}
	for i := 1; i <= 4; i++ {
		home = append(home, button(fmt.Sprintf("item_%d", i), fmt.Sprintf("Item %d", i)))
		f.link("home", fmt.Sprintf("item_%d", i), fmt.Sprintf("detail%d", i))
		f.screen(fmt.Sprintf("detail%d", i), append([]widget{title(fmt.Sprintf("Item %d", i)), label("", "In stock")}, tabs...)...)
	}
	f.screen("home", append(home, tabs...)...)
	m, _ := crawl(t, f, Options{Back: true})
	if r := m.Root(); r.Names.Display != "Shop" || r.TitleVaries {
		t.Fatalf("the list became %q (title varies %v):\n%s", r.Names.Display, r.TitleVaries, m.Summary(false))
	}
	if screens, _, _, _ := m.count(); screens < 2 {
		t.Fatalf("the item screen was folded into the list:\n%s", m.Summary(false))
	}
}

func TestAPagerThatRetitlesTheSameScreenIsMappedOnce(t *testing.T) {
	f := newFakeApp()
	months := []string{"January", "February", "March", "April", "May", "June", "July", "August"}
	f.screen("home", title("Home"), button("open_cal", "Calendar"))
	f.link("home", "open_cal", "m0")
	for i, name := range months {
		f.screen(fmt.Sprintf("m%d", i), title(name+" 2026"), button("back", "Back"), button("next", "Next month"), button("today", "Today"))
		f.link(fmt.Sprintf("m%d", i), "back", "<back>")
		if i+1 < len(months) {
			f.link(fmt.Sprintf("m%d", i), "next", fmt.Sprintf("m%d", i+1))
		}
	}
	m, _ := crawl(t, f, Options{Back: true})
	if screens, _, _, _ := m.count(); screens > 3 {
		t.Fatalf("a month pager mapped as %d screens:\n%s", screens, m.Summary(false))
	}
}

func TestPastTheStateLimitTheCrawlKnowsItIsNotOnTheScreen(t *testing.T) {
	f := newFakeApp()
	home := []widget{title("Home")}
	for _, w := range []string{"rename", "sort", "filter", "share", "export", "print", "copy", "move", "tag"} {
		home = append(home, button("open_"+w, "Open "+w))
		f.dialog(w, "home", title("About "+w), button(w+"_keep", "Keep"), button(w+"_more", "More on "+w))
		f.link("home", "open_"+w, w)
		f.link(w, w+"_keep", "<back>")
	}
	f.screen("home", home...)
	m, _ := crawl(t, f, Options{Back: true})
	for _, a := range m.Root().Actions {
		if a.Status == StatusFailed {
			t.Errorf("%s failed: %s", a.Label, a.Note)
		}
	}
	for _, e := range m.Edges {
		if e.From == m.Root().ID && e.To == m.Root().ID && e.Kind == "tap" {
			t.Errorf("a dialog past the limit was recorded as staying on Home: %q", e.Steps)
		}
	}
	if _, overlays, _, _ := m.count(); overlays != 6 {
		t.Fatalf("want 6 overlays, the limit, got %d:\n%s", overlays, m.Summary(true))
	}
}

func TestAViewWithNothingToReadIsOneScreenWhereverItIsReachedFrom(t *testing.T) {
	f := shop()
	f.screen("game", widget{})
	f.screen("help", title("Help"), button("back", "Back"), button("play_help", "Play the demo"))
	f.link("home", "open_catalog", "game")
	f.link("help", "play_help", "game")
	f.link("game", "", "<back>")
	m, _ := crawl(t, f, Options{Back: true})
	blank := 0
	for _, s := range m.Screens {
		if len(s.Core) == 0 && s.Kind != KindExternal {
			blank++
		}
	}
	if blank != 1 {
		t.Fatalf("want one blank screen, got %d:\n%s", blank, m.Summary(true))
	}
}

func TestARunAfterAFailedTapTriesItAgain(t *testing.T) {
	f := shop()
	f.fail["settings/wifi"] = true
	f.fail["home/open_help"] = true
	m, _ := crawl(t, f, Options{Back: true})
	if a := actionOn(t, screenNamed(t, m, "Settings"), "Wi-Fi"); a.Status != StatusFailed {
		t.Fatalf("first run: Wi-Fi %s", a.Status)
	}
	f.fail = map[string]bool{}
	resume(t, f, m, Options{Back: true})
	if a := actionOn(t, screenNamed(t, m, "Settings"), "Wi-Fi"); a.Status == StatusFailed {
		t.Fatalf("the second run did not try Wi-Fi again: %s", a.Note)
	}
	screenNamed(t, m, "Help")
}

func TestARunAfterAScreenWasUnreachableExploresItAgain(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true, MaxActions: 3})
	settings := screenNamed(t, m, "Settings")
	settings.Unreachable = "its path now ends on another screen"
	resume(t, f, m, Options{Back: true})
	if settings.Unreachable != "" || settings.Pending() != 0 {
		t.Fatalf("Settings was not explored again: unreachable %q, %d pending", settings.Unreachable, settings.Pending())
	}
	screenNamed(t, m, "Account")
}

func TestSaveReplacesTheMapAndLeavesNoTempFile(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	dir := t.TempDir()
	path := filepath.Join(dir, "map.json")
	for i := 0; i < 2; i++ {
		if err := m.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Fatalf("temp files left: %q", left)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}

func TestDiffOfAMapWithRowsToDifferentScreensAgainstItselfIsEmpty(t *testing.T) {
	f := newFakeApp()
	home := []widget{title("Home")}
	for i, name := range []string{"Inbox", "Outbox", "Archive", "Spam"} {
		id := fmt.Sprintf("item_%d", i+1)
		home = append(home, button(id, name))
		f.screen(name, title(name), button("back", "Back"), label(strings.ToLower(name)+"_body", "Body of "+name))
		f.link("home", id, name)
		f.link(name, "back", "<back>")
	}
	f.screen("home", home...)
	m, _ := crawl(t, f, Options{Back: true})
	if !Diff(m, m).Empty() {
		t.Fatalf("a map differs from itself:\n%s", Diff(m, m).Text())
	}
}

func TestDiffKeepsARowWhenItsListGrows(t *testing.T) {
	inbox := func(rows ...string) *Map {
		m := New(fakePkg, "android", []string{"launchApp"})
		home := &Screen{ID: "s1", Kind: KindScreen, Names: Names{Display: "Home"}}
		for _, r := range rows {
			home.Actions = append(home.Actions, &Action{Label: r, Kind: "Button", Feature: "rows:mail", Status: StatusPending})
		}
		m.Screens = []*Screen{home}
		return m
	}
	if text := Diff(inbox("Inbox"), inbox("Inbox", "Spam")).Text(); strings.Contains(text, `- Button "Inbox"`) || !strings.Contains(text, `+ Button "Spam"`) {
		t.Fatalf("diff of a list that grew:\n%s", text)
	}
}

func TestATapThatNavigatesLateIsRecordedWhereItLeads(t *testing.T) {
	f := shop()
	f.slow = map[string]int{"home/open_settings": 3}
	m, _ := crawl(t, f, Options{Back: true})
	shop := screenNamed(t, m, "Shop")
	if a := actionOn(t, shop, "Settings"); a.To != screenNamed(t, m, "Settings").ID {
		t.Fatalf("Settings leads to %q:\n%s", a.To, m.Summary(true))
	}
	for _, a := range shop.Actions {
		if a.Status == StatusFailed {
			t.Errorf("%s failed: %s", a.Label, a.Note)
		}
	}
}

func TestALaunchThatLandsOnAnotherScreenDoesNotChangeTheExpectedOne(t *testing.T) {
	f := shop()
	m, c := crawl(t, f, Options{Back: true})
	settings := screenNamed(t, m, "Settings")
	core := strings.Join(settings.Core, ",")
	f.screen("settings", title("Session expired"), button("back", "Back"), button("wifi", "Wi-Fi"),
		button("open_account", "Account"), button("sign_again", "Sign in again"))
	err := c.GoTo(context.Background(), settings)
	if got := strings.Join(settings.Core, ","); got != core || len(settings.Extra) != 0 {
		t.Fatalf("arriving on another screen changed Settings: core %s -> %s, extra %q (err %v)", core, got, settings.Extra, err)
	}
}

func TestARouteNeverUsesABackRecordedUnderAnotherHistory(t *testing.T) {
	m := New(fakePkg, "android", []string{"launchApp"})
	for _, id := range []string{"s1", "s2", "s3"} {
		m.Screens = append(m.Screens, &Screen{ID: id, Kind: KindScreen, Names: Names{Display: id}})
	}
	m.Edges = []*Edge{
		{From: "s1", To: "s2", Steps: []string{`tapOn: {id: "open"}`}, Kind: "tap"},
		{From: "s2", To: "s3", Steps: []string{"back"}, Kind: "back"},
	}
	if route, err := m.Route(m.Screen("s1"), m.Screen("s3")); err == nil {
		t.Fatalf("a back recorded from another history became a route: %d hops", len(route))
	}
	if route, err := m.Route(m.Screen("s2"), m.Screen("s3")); err == nil {
		t.Fatalf("a path --from s2 used its recorded back: %d hops", len(route))
	}
}

func TestCheckDoesNotReplayABackRecordedUnderAnotherHistory(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	account, help := screenNamed(t, m, "Account"), screenNamed(t, m, "Help")
	for _, e := range m.EdgesFrom(account.ID) {
		if e.Kind == "back" {
			e.To = help.ID
		}
	}
	if rep := checker(m, f).Check(context.Background()); !rep.Passed() {
		t.Fatalf("a back recorded from another history failed the check:\n%s", rep.Text())
	}
}

func TestCoverDoesNotGuessWhereAnUnknownTapLed(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	cmds, err := flow.ParseCommands("", []byte("- launchApp\n- tapOn: Mystery promo\n- tapOn: {id: back}\n- tapOn: {id: open_account}\n"))
	if err != nil {
		t.Fatal(err)
	}
	cov := m.Cover([]*flow.Flow{{Commands: cmds}})
	if cov.Unresolved != 2 {
		t.Fatalf("the unknown tap and the Back that many screens have should both be unresolved: %+v", cov)
	}
	if slices.Contains(cov.Missing, "Account") {
		t.Fatalf("open_account is on one screen only, so the flow is back on the map there: %+v", cov)
	}
}

func TestCoverStaysOnAScreenAfterTappingItsField(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	cmds, err := flow.ParseCommands("", []byte("- launchApp\n- tapOn: {id: open_signin}\n- tapOn: {id: email}\n- inputText: a@b.c\n- tapOn: {id: back}\n"))
	if err != nil {
		t.Fatal(err)
	}
	cov := m.Cover([]*flow.Flow{{Commands: cmds}})
	if cov.Unresolved != 1 || cov.EdgesHit < 2 {
		t.Fatalf("after the field, Back on the sign-in screen should still resolve: %+v", cov)
	}
}

func TestAStateDoesNotTapAgainWhatItsScreenHasBelowTheFold(t *testing.T) {
	f := shop()
	help := []widget{title("Help"), button("back", "Back"), button("docs_link", "Open docs"), button("expand", "Show more"),
		onPage(1, button("contact", "Contact us")), onPage(1, label("version", "Version 1"))}
	f.screen("help", help...)
	f.screen("help_more", append(append([]widget{}, help...), label("faq", "More answers"))...)
	f.link("help", "expand", "help_more")
	f.link("help_more", "contact", "contact")
	m, _ := crawl(t, f, Options{Back: true})
	for _, s := range m.Screens {
		if s.Kind != KindState {
			continue
		}
		for _, a := range s.Actions {
			if a.Label == "Contact us" && a.Status != StatusInherited {
				t.Fatalf("the state explored its screen's Contact us again (%s):\n%s", a.Status, m.Summary(true))
			}
		}
	}
}

func TestGoFromWhereTheDeviceIsSkipsTheRelaunch(t *testing.T) {
	f := shop()
	m, c := crawl(t, f, Options{Back: true})
	f.Run(context.Background(), []string{"launchApp", `tapOn: {id: "open_settings"}`})
	launches := func() int {
		n := 0
		for _, r := range f.runs {
			if slices.Contains(r, "launchApp") {
				n++
			}
		}
		return n
	}
	before := launches()
	for _, name := range []string{"Settings", "Account"} {
		if err := c.GoTo(context.Background(), screenNamed(t, m, name)); err != nil {
			t.Fatalf("go %s: %v", name, err)
		}
	}
	if n := launches() - before; n != 0 {
		t.Fatalf("relaunched %d times to reach a screen the device was on, or one tap from it", n)
	}
	f.link("settings", "open_account", "help")
	f.Run(context.Background(), []string{"launchApp"})
	err := c.GoTo(context.Background(), screenNamed(t, m, "Account"))
	if err == nil || !strings.Contains(err.Error(), "Help") {
		t.Fatalf("a path that ends elsewhere should name where: %v", err)
	}
}

func TestScreenDetailFoldsRepeatedRowsAndShowsWhereItIsReachedFrom(t *testing.T) {
	m, _ := crawl(t, shop(), Options{Back: true})
	catalog := screenNamed(t, m, "Catalog")
	text := m.Detail(catalog)
	if n := strings.Count(text, "sampled"); n != 1 {
		t.Fatalf("want the sampled rows on one line, got %d:\n%s", n, text)
	}
	for _, want := range []string{"reached from: s1 Shop (tap \"Catalog\")", `{id: "item_1"}`} {
		if !strings.Contains(text, want) {
			t.Errorf("detail lacks %q:\n%s", want, text)
		}
	}
}

func TestNamesMatchWithOrWithoutTheirSpaces(t *testing.T) {
	f := shop()
	f.screen("signin", title("Login"), button("back", "Back"), field("email", "Email"), button("continue", "Continue"))
	m, _ := crawl(t, f, Options{Back: true})
	login := screenNamed(t, m, "Login")
	if got, err := m.Resolve("log in"); err != nil || got != login {
		t.Fatalf("Resolve(log in) = %v, %v", got, err)
	}
	if _, err := m.AddAliases(screenNamed(t, m, "Help"), []string{"log-in"}); err == nil {
		t.Fatal("log-in names Login already")
	}
	if _, err := m.AddAliases(login, []string{"s40"}); err == nil {
		t.Fatal("an alias shaped like a screen id was taken; a later crawl's s40 would shadow it")
	}
}

func TestAutoInputsMatchWholeWordsOfAField(t *testing.T) {
	in := AutoInputs()
	cases := map[string]string{
		"shipping_address": "test", "message": "test", "hotel_name": "Test User", "last_update": "test",
		"pin": "Test-1234", "userEmail": "tester@example.com", "phone_tel": "5550100", "birth_date": "2026-01-15",
		"edtemail": "tester@example.com", "txtpassword": "Test-1234", "phonenumber": "5550100", "zipcode": "94103",
		"postcode": "94103", "pin_code": "94103", "otpcode": "42", "passcode": "Test-1234",
	}
	for id, want := range cases {
		if got, _ := in.For(&Action{ID: id}); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestACheckCutShortByItsTimeSaysSo(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	c := checker(m, f)
	c.Opt.Deadline = time.Now().Add(-time.Second)
	rep := c.Check(context.Background())
	if rep.Stopped == "" || rep.Passed() || !strings.Contains(rep.Text(), "stopped early") {
		t.Fatalf("a check past its time reads as complete:\n%s", rep.Text())
	}
}
