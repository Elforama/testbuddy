package web

import "testing"

func TestIssue502ElementTextJoinsInlineChildrenAndImageAlt(t *testing.T) {
	d, ctx := openPage(t, `<!doctype html><html><body>
<button id="split"><span>Buy</span> now</button>
<a id="learn" href="#x">Learn <b>more</b></a>
<p id="lines">Line one<br>Line two</p>
<button id="close"><img src="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==" width="24" height="24" alt="Close dialog"></button>
<ul><li id="item"><a id="home" href="#home">Home</a></li></ul>
<div id="box"><p>First</p><p>Second</p></div>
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
}
