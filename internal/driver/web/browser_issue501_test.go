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
)

func TestIssue501SameOriginFrameClipsItsContentInChrome(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	pages := map[string]string{
		"/": `<div id="out">none</div>
<button onclick="document.getElementById('out').textContent='under'" style="position:absolute;top:540px;left:20px;width:300px;height:60px">Under button</button>
<iframe src="/inner" style="position:absolute;top:300px;left:0;width:400px;height:200px;border:0"></iframe>`,
		"/inner": `<div style="height:240px">top of frame</div>
<button onclick="parent.document.getElementById('out').textContent='frame tapped'" style="height:40px">Frame deep</button>`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><html><body style="margin:0">` + body + `</body></html>`))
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
	var trace strings.Builder
	run := func(name, steps string) engine.FlowResult {
		t.Helper()
		f, err := flow.ParseBytes(filepath.Join(dir, name+".yaml"), []byte("url: "+srv.URL+"/\n---\n- launchApp\n"+
			"- extendedWaitUntil:\n    visible: top of frame\n    timeout: 10000\n"+steps))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		trace.Reset()
		o := engine.Options{LookupTimeout: 3 * time.Second, OptionalTimeout: 1500 * time.Millisecond, Trace: engine.NewTrace(&trace)}
		return engine.New(d, o).RunFlow(ctx, f)
	}
	pass := func(name, steps string) {
		t.Helper()
		if res := run(name, steps); res.Status != engine.Passed {
			t.Errorf("%s: %v\ntrace:\n%s", name, res.Err, trace.String())
		}
	}

	pass("scrolled out", "- assertNotVisible: Frame deep\n")
	pass("scrolled into view", "- scrollUntilVisible:\n    element: Frame deep\n- tapOn: Frame deep\n- assertVisible: frame tapped\n")
}
