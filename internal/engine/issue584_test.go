package engine

import (
	"reflect"
	"testing"

	"github.com/elforama/testbuddy/internal/ui"
)

func TestIssue584CopyTextFromAWebEditableTakesItsWholeText(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    *ui.Node
		want string
	}{
		{"nested blocks", &ui.Node{Class: "div", Editable: true, Value: "a\nb"}, "a\nb"},
		{"text then a block", &ui.Node{Class: "div", Editable: true, Text: "Hello", Value: "Hello\nworld"}, "Hello\nworld"},
		{"input keeps its text", &ui.Node{Class: "input:text", Editable: true, Text: "Bob", Value: "Bob"}, "Bob"},
		{"empty input keeps its placeholder", &ui.Node{Class: "input:text", Editable: true, Text: "Email", Hint: "Email"}, "Email"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := tc.n
			n.ID, n.Bounds, n.Enabled = "src", ui.Rect{R: 400, B: 50}, true
			f := &fakeDriver{screen: static(n), plat: "web"}
			mustPass(t, runWith(t, f, quick, "- copyTextFrom: {id: src}\n- pasteText"))
			if want := []string{tc.want}; !reflect.DeepEqual(f.typed, want) {
				t.Errorf("pasted %q, want %q", f.typed, want)
			}
		})
	}
}
