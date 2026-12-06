package engine

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/ui"
)

func searchFieldBehindKeyboard(f *fakeDriver, text string) func() bool {
	kb := ui.Rect{T: 500, R: 400, B: 800}
	f.keyboard, f.kbShown = &kb, true
	hides, tapsAtHide, caret := 0, 0, len(text)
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
			Enabled: true, Clickable: true, Editable: true, Focused: on, Text: text}
		if text == "" {
			field.Text, field.ShowingHint = "Search Wikipedia", true
		}
		return []*ui.Node{field, btn("Recent searches", "recent", 200)}
	}
	f.onTap = func(x, y int) {
		f.mu.Lock()
		defer f.mu.Unlock()
		caret = len(text) / 2
	}
	f.onCaret = func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		caret = len(text)
	}
	f.onType = func(typed string) {
		f.mu.Lock()
		on := focused()
		if on {
			text = text[:caret] + typed + text[caret:]
			caret += len(typed)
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
	focused := searchFieldBehindKeyboard(f, "")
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

func TestIssue561MissedOptionalTapKeepsTypingAtTheEnd(t *testing.T) {
	t.Parallel()
	f := &fakeDriver{}
	searchFieldBehindKeyboard(f, strings.Repeat("a", 48))
	o := Options{LookupTimeout: 5 * time.Second, OptionalTimeout: 2 * time.Second}
	mustPass(t, runWith(t, f, o, `
- tapOn:
    text: Non existent view
    optional: true
- inputText: ZZZ
- assertVisible: `+strings.Repeat("a", 48)+`ZZZ
`))
}
