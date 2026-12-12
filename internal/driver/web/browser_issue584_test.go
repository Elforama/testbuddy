package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/look"
)

const editablePage = `<!doctype html><html><head><style>
body { margin: 0; font-size: 10px; line-height: 12px }
div, textarea, input { display: block; margin: 2px; width: 300px }
p { margin: 4px 0 }
</style></head><body>
<label for="notes">Notes</label><div id="notes" contenteditable>Buy milk</div>
<div id="plain" contenteditable>Buy bread</div>
<div id="nested" contenteditable><p>a</p><p>b</p></div>
<div id="lines" contenteditable>Hello<div id="world">world</div></div>
<div id="gap" contenteditable><p>a</p><p><br></p><p>b</p></div>
<div id="divs" contenteditable><div>a</div><div><br></div><div>b</div></div>
<div id="typed" contenteditable style="white-space: pre-wrap">a

b</div>
<div id="trail" contenteditable>a<br><br></div>
<div id="indented" contenteditable>
   <p>x</p>
   <p>y</p>
</div>
<div id="masked" contenteditable>shown<span style="display:none"> secret</span></div>
<div contenteditable><p id="inner">Inner line</p></div>
<div id="mention" contenteditable>Hi <span id="chip" contenteditable="false">@Bob</span> there</div>
<div id="spaced" contenteditable>two&nbsp;&nbsp;spaces<br></div>
<input id="name" value="Ann">
<input id="email" placeholder="Email">
<textarea id="bio">line one
line two</textarea>
<div id="said">ready</div>
</body></html>`

func TestIssue584ReadAndCopyAContentEditableField(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(editablePage))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dir := t.TempDir()

	run := func(name, steps string) {
		t.Helper()
		f, err := flow.ParseBytes(filepath.Join(dir, name+".yaml"), []byte("url: "+srv.URL+"/\n---\n- launchApp\n- assertVisible: ready\n"+steps))
		if err != nil {
			t.Fatal(err)
		}
		var trace strings.Builder
		res := engine.New(d, engine.Options{LookupTimeout: 3 * time.Second, Trace: engine.NewTrace(&trace)}).RunFlow(ctx, f)
		if res.Status != engine.Passed {
			t.Errorf("%s: %v\n%s", name, res.Err, trace.String())
		}
	}
	run("open", "")

	s, err := d.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listing := look.Build(s, look.NewRefs())
	for _, c := range []struct{ query, want string }{
		{"Notes", "Buy milk"},
		{"#plain", "Buy bread"},
		{"#nested", "a\nb"},
		{"#lines", "Hello\nworld"},
		{"#world", "world"},
		{"#gap", "a\n\nb"},
		{"#divs", "a\n\nb"},
		{"#typed", "a\n\nb"},
		{"#trail", "a\n"},
		{"#indented", "x\ny"},
		{"#masked", "shown"},
		{"#inner", "Inner line"},
		{"#mention", "Hi @Bob there"},
		{"#chip", "@Bob"},
		{"#spaced", "two  spaces"},
		{"#name", "Ann"},
		{"#email", ""},
		{"#bio", "line one\nline two"},
	} {
		r, _ := listing.Read(c.query)
		switch {
		case r == nil:
			t.Errorf("read %s found nothing, want %q", c.query, c.want)
		case r.Value != c.want:
			t.Errorf("read %s = %q, want %q", c.query, r.Value, c.want)
		}
	}

	for _, c := range []struct{ id, want string }{
		{"plain", "Buy bread"},
		{"nested", "a\\nb"},
		{"lines", "Hello\\nworld"},
		{"world", "world"},
		{"gap", "a\\n\\nb"},
		{"inner", "Inner line"},
		{"mention", "Hi @Bob there"},
		{"name", "Ann"},
		{"email", "Email"},
		{"bio", "line one\\nline two"},
	} {
		run("copy-"+c.id, "- copyTextFrom: {id: "+c.id+"}\n- assertTrue: ${maestro.copiedText == \""+c.want+"\"}\n")
	}
}
