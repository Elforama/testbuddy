package web

import (
	"testing"

	"github.com/elforama/testbuddy/internal/match"
)

func TestIssue502ElementTextJoinsInlineChildrenAndImageAlt(t *testing.T) {
	d, ctx := openPage(t, `<!doctype html><html><body>
<button id="split"><span>Buy</span> now</button>
<a id="learn" href="#x">Learn <b>more</b></a>
<p id="lines">Line one<br>Line two</p>
<button id="close"><img src="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==" width="24" height="24" alt="Close dialog"></button>
<ul><li id="item"><a id="home" href="#home">Home</a></li></ul>
<div id="box"><p>First</p><p>Second</p></div>
<label id="emlabel" for="em">Email <span>*</span></label><input id="em">
<a id="signup" href="#s">Sign up <span>New</span></a>
<p id="savep">Save <b id="saveb">Save</b></p>
</body></html>`)
	s := screenWith(t, d, ctx, "box")
	for _, c := range []struct{ id, want string }{
		{"split", "Buy now"},
		{"learn", "Learn more"},
		{"lines", "Line one Line two"},
		{"close", "Close dialog"},
		{"home", "Home"},
		{"item", ""},
		{"box", ""},
	} {
		n := find(s, c.id)
		if n == nil {
			t.Errorf("#%s not listed", c.id)
		} else if n.Text != c.want {
			t.Errorf("#%s text %q, want %q", c.id, n.Text, c.want)
		}
	}
	for _, c := range []struct{ text, id string }{
		{"Email", "emlabel"},
		{"Email *", "emlabel"},
		{"Sign up", "signup"},
		{"Sign up New", "signup"},
		{"Buy now", "split"},
		{"Save", "saveb"},
		{"Save Save", "savep"},
	} {
		n, _, err := match.Find(s, &match.Selector{Text: c.text})
		if err != nil || n == nil || n.ID != c.id {
			t.Errorf("%q matched %+v (err %v), want #%s", c.text, n, err, c.id)
		}
	}
}
