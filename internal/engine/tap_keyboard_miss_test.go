package engine

import (
	"slices"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/ui"
)

func searchFieldBehindKeyboard(f *fakeDriver) func() bool {
	kb := ui.Rect{T: 500, R: 400, B: 800}
	f.keyboard, f.kbShown = &kb, true
	hides, tapsAtHide, typed := 0, 0, ""
	focused := func() bool {
		if n := len(slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return c != "HideKeyboard" })); n > hides {
			hides, tapsAtHide = n, len(f.taps)
		}
		return hides == 0 || len(f.taps) > tapsAtHide
	}
	f.screen = func() []*ui.Node {
		on := focused()
		if on {
			f.keyboard, f.kbShown = &kb, true
		} else {
			f.keyboard, f.kbShown = nil, false
		}
		field := &ui.Node{Class: "android.widget.EditText", ID: "search_src_text", Bounds: ui.Rect{L: 0, T: 100, R: 400, B: 150},
			Enabled: true, Clickable: true, Editable: true, Focused: on, Text: typed}
		if typed == "" {
			field.Text, field.ShowingHint = "Search Wikipedia", true
		}
		return []*ui.Node{field, btn("Recent searches", "recent", 200)}
	}
	f.onType = func(text string) {
		f.mu.Lock()
		on := focused()
		if on {
			typed += text
		}
		f.mu.Unlock()
		if on {
			f.change(true)
		}
	}
	return func() bool { f.mu.Lock(); defer f.mu.Unlock(); return focused() }
}

func TestIssue561MissedOptionalTapKeepsKeyboardAndFocus(t *testing.T) {
	t.Parallel()
	f := &fakeDriver{}
	focused := searchFieldBehindKeyboard(f)
	o := Options{LookupTimeout: 5 * time.Second, OptionalTimeout: 2 * time.Second}
	res := runWith(t, f, o, `
- tapOn:
    text: Non existent view
    optional: true
- inputText: qwerty
- assertVisible: qwerty
`)
	if !focused() {
		t.Errorf("the search field lost its focus after the missed tap (calls %v, taps %v)", f.called("HideKeyboard"), f.taps)
	}
	mustPass(t, res)
}
