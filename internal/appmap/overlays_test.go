package appmap

import (
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/ui"
)

func node(depth int, class, text, id string, b ui.Rect, tap bool) *ui.Node {
	return &ui.Node{Depth: depth, Class: class, Text: text, ID: id, Bounds: b, Enabled: true, Clickable: tap}
}

func TestOverlaysAreToldApart(t *testing.T) {
	cases := map[string]struct {
		want  string
		nodes []*ui.Node
	}{
		"sheet": {"sheet", []*ui.Node{
			node(1, "Other", "dismiss popup", "PopoverDismissRegion", ui.Rect{R: 390, B: 844}, false),
			node(1, "Button", "Sheet Grabber", "", ui.Rect{L: 147, T: 170, R: 243, B: 193}, true),
			node(1, "StaticText", "New list", "", ui.Rect{L: 27, T: 193, R: 103, B: 218}, false),
			node(1, "Button", "Cancel", "cancel", ui.Rect{L: 209, T: 420, R: 253, B: 462}, true),
		}},
		"menu": {"menu", []*ui.Node{
			node(1, "Button", "Add shared list", "add_shared", ui.Rect{L: 150, T: 100, R: 380, B: 144}, true),
			node(1, "Button", "Edit lists", "edit_lists", ui.Rect{L: 150, T: 144, R: 380, B: 188}, true),
			node(1, "Button", "Clear local data", "clear", ui.Rect{L: 150, T: 188, R: 380, B: 232}, true),
		}},
		"dialog": {"dialog", []*ui.Node{
			node(1, "Alert", "", "", ui.Rect{L: 60, T: 330, R: 330, B: 520}, false),
			node(2, "StaticText", "Delete this list?", "", ui.Rect{L: 80, T: 350, R: 310, B: 380}, false),
			node(2, "Button", "Cancel", "", ui.Rect{L: 60, T: 470, R: 195, B: 520}, true),
			node(2, "Button", "Delete", "", ui.Rect{L: 195, T: 470, R: 330, B: 520}, true),
		}},
		"android dialog": {"dialog", []*ui.Node{
			node(1, "StaticText", "Test Store Purchase", "", ui.Rect{L: 50, T: 300, R: 340, B: 340}, false),
			node(1, "StaticText", "This is a test purchase", "", ui.Rect{L: 50, T: 350, R: 340, B: 400}, false),
			node(1, "Button", "Test valid purchase", "", ui.Rect{L: 50, T: 420, R: 340, B: 460}, true),
			node(1, "Button", "Cancel", "", ui.Rect{L: 50, T: 470, R: 340, B: 510}, true),
		}},
		"screen": {"", []*ui.Node{
			node(1, "StaticText", "Recipes", "", ui.Rect{L: 20, T: 60, R: 200, B: 100}, false),
			node(1, "Button", "Breakfast", "chip_breakfast", ui.Rect{L: 20, T: 120, R: 130, B: 160}, true),
			node(1, "Button", "Pancakes", "card_pancakes", ui.Rect{L: 20, T: 200, R: 370, B: 420}, true),
			node(1, "Button", "Lists", "tab_lists", ui.Rect{L: 0, T: 760, R: 130, B: 844}, true),
		}},
	}
	for name, c := range cases {
		v := Extract(iosScreen(c.nodes...))
		if v.Overlay != c.want || v.Modal != (c.want != "") {
			t.Errorf("%s: overlay %q modal %v, want %q", name, v.Overlay, v.Modal, c.want)
		}
	}
}

func TestTheHeadlineSplitsOverlaysByForm(t *testing.T) {
	m := New(fakePkg, "ios", []string{"launchApp"})
	m.Screens = []*Screen{
		{ID: "s1", Kind: KindScreen}, {ID: "s2", Kind: KindScreen},
		{ID: "s3", Kind: KindOverlay, Form: "sheet"}, {ID: "s4", Kind: KindOverlay, Form: "sheet"},
		{ID: "s5", Kind: KindOverlay, Form: "menu"}, {ID: "s6", Kind: KindOverlay, Form: "dialog"},
		{ID: "s7", Kind: KindState},
	}
	got := m.Headline()
	if !strings.Contains(got, "2 screens, 4 overlays (2 bottom sheets, 1 menu, 1 dialog), 1 states") {
		t.Errorf("headline %q", got)
	}
}

func TestTheSummaryNamesAnOverlaysForm(t *testing.T) {
	m := New(fakePkg, "ios", []string{"launchApp"})
	m.Screens = []*Screen{{ID: "s1", Kind: KindScreen, Names: Names{Display: "Lists"}},
		{ID: "s2", Kind: KindOverlay, Form: "sheet", Parent: "s1", Names: Names{Display: "Lists / New list"}}}
	if got := m.Summary(false); !strings.Contains(got, "Lists / New list [bottom sheet]") {
		t.Errorf("summary:\n%s", got)
	}
}

func TestASheetIsNamedByItsOwnTitle(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "Other", "dismiss popup", "PopoverDismissRegion", ui.Rect{R: 390, B: 844}, false),
		node(1, "Button", "Sheet Grabber", "", ui.Rect{L: 147, T: 170, R: 243, B: 193}, true),
		node(1, "StaticText", "New list", "", ui.Rect{L: 27, T: 193, R: 103, B: 218}, false),
		node(1, "Button", "Cancel", "cancel", ui.Rect{L: 209, T: 420, R: 253, B: 462}, true),
	))
	if v.Title != "New list" {
		t.Errorf("the sheet is titled %q, want New list", v.Title)
	}
}

func TestATitleIsNotTakenFromASelectedChip(t *testing.T) {
	chip := node(1, "Other", "", "home_filter_all", ui.Rect{L: 20, T: 200, R: 160, B: 250}, false)
	chip.Selected = true
	tab := node(1, "Other", "", "grocery_lists", ui.Rect{L: 0, T: 760, R: 130, B: 844}, false)
	tab.Selected = true
	v := Extract(iosScreen(
		node(1, "Button", "Lists", "", ui.Rect{L: 20, T: 100, R: 200, B: 150}, true),
		node(1, "Button", "Search lists", "home_search_toggle_button", ui.Rect{L: 300, T: 100, R: 340, B: 150}, true),
		chip, node(2, "StaticText", "All · 2", "", ui.Rect{L: 30, T: 210, R: 150, B: 240}, false),
		node(1, "Button", "Shared · 1", "home_filter_shared", ui.Rect{L: 170, T: 200, R: 300, B: 250}, true),
		node(1, "Button", "UIT Restore, Shopping List", "", ui.Rect{L: 0, T: 300, R: 390, B: 400}, true),
		tab, node(2, "StaticText", "Lists", "", ui.Rect{L: 20, T: 780, R: 110, B: 820}, false),
		node(1, "Button", "Recipes", "recipes", ui.Rect{L: 130, T: 760, R: 260, B: 844}, true),
	))
	if v.Title != "Lists" {
		t.Errorf("titled %q, want Lists", v.Title)
	}
}

func TestATitleComesFromTheTopBarBesideBack(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "Button", "Back", "", ui.Rect{L: 0, T: 60, R: 60, B: 110}, true),
		node(1, "Button", "TB Groceries", "", ui.Rect{L: 70, T: 60, R: 300, B: 110}, true),
		node(1, "Button", "More options", "list_overflow_menu_button", ui.Rect{L: 330, T: 60, R: 380, B: 110}, true),
		node(1, "StaticText", "TO DO", "", ui.Rect{L: 20, T: 160, R: 120, B: 190}, false),
		node(1, "Button", "Milk", "item_name_cdaff486-4f01-4a50-bf05-a999654af094", ui.Rect{L: 20, T: 200, R: 370, B: 260}, true),
	))
	if v.Title != "TB Groceries" {
		t.Errorf("titled %q, want TB Groceries", v.Title)
	}
}

func TestASheetWhoseDismissAreaHasNoIDIsNamedByItsTitle(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "Other", "dismiss popup", "", ui.Rect{R: 390, B: 844}, false),
		node(1, "StaticText", "Meal", "", ui.Rect{L: 27, T: 193, R: 103, B: 218}, false),
		node(1, "Button", "Breakfast", "meal_breakfast", ui.Rect{L: 27, T: 260, R: 150, B: 300}, true),
	))
	if v.Title != "Meal" || v.Overlay != "sheet" {
		t.Errorf("titled %q as %q, want Meal as a sheet", v.Title, v.Overlay)
	}
}

func TestTextInTheStatusBarBandIsNotATitle(t *testing.T) {
	v := Extract(iosScreen(
		node(1, "StaticText", "PAID", "", ui.Rect{L: 0, T: 0, R: 60, B: 30}, false),
		node(1, "Button", "Lists", "", ui.Rect{L: 20, T: 60, R: 120, B: 110}, true),
		node(1, "Button", "Search lists", "home_search_toggle_button", ui.Rect{L: 300, T: 60, R: 340, B: 110}, true),
		node(1, "Button", "TB Groceries, Shopping List", "", ui.Rect{L: 0, T: 200, R: 390, B: 280}, true),
	))
	if v.Title != "Lists" {
		t.Errorf("titled %q, want Lists", v.Title)
	}
}
