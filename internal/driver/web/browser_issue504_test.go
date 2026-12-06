package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/flow"
)

func TestIssue504ScaledFrameTapsLandInChrome(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	page := func(body string) []byte {
		return []byte(`<!doctype html><html><body style="margin:0">` + body + `</body></html>`)
	}
	inner := page(`<div id="said" style="height:200px">top of frame</div>
<button style="margin-left:400px;width:300px;height:100px" onclick="document.getElementById('said').textContent='clicked-right'">Right one</button>
<button style="width:300px;height:100px" onclick="document.getElementById('said').textContent='clicked-left'">Left one</button>`)
	frameSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write(inner)
	}))
	defer frameSrv.Close()
	crossURL := strings.Replace(frameSrv.URL, "127.0.0.1", "localhost", 1) + "/"
	scaled := func(src, transform string) []byte {
		return page(`<div id="out">none</div>
<div style="transform:` + transform + `;transform-origin:0 0;margin-top:20px">
<iframe src="` + src + `" style="width:800px;height:400px;border:0"></iframe>
</div>`)
	}
	pages := map[string][]byte{
		"/inner":         inner,
		"/same":          scaled("/inner", "scale(0.5)"),
		"/same-stretch":  scaled("/inner", "scale(0.5, 0.75)"),
		"/cross":         scaled(crossURL, "scale(0.5)"),
		"/cross-stretch": scaled(crossURL, "scale(0.75, 0.5)"),
		"/fractional": page(`<div style="width:333.33px;height:333.33px">
<iframe src="` + crossURL + `" style="width:100%;height:100%;border:1px solid;padding:3px;box-sizing:border-box"></iframe></div>`),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write(body)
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
	for _, path := range []string{"/same", "/same-stretch", "/cross", "/cross-stretch"} {
		f, err := flow.ParseBytes(filepath.Join(dir, strings.TrimPrefix(path, "/")+".yaml"), []byte("url: "+srv.URL+path+"\n---\n- launchApp\n"+
			"- extendedWaitUntil:\n    visible: top of frame\n    timeout: 10000\n"+
			"- tapOn: Right one\n- assertVisible: clicked-right\n- tapOn: Left one\n- assertVisible: clicked-left\n"))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		trace.Reset()
		o := engine.Options{LookupTimeout: 3 * time.Second, OptionalTimeout: 1500 * time.Millisecond, Trace: engine.NewTrace(&trace)}
		if res := engine.New(d, o).RunFlow(ctx, f); res.Status != engine.Passed {
			t.Errorf("%s: %v\ntrace:\n%s", path, res.Err, trace.String())
		}
	}

	if err := d.LaunchApp(ctx, srv.URL+"/fractional", driver.LaunchOpts{}); err != nil {
		t.Fatal(err)
	}
	var frame *rawFrame
	for end := time.Now().Add(10 * time.Second); frame == nil && time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		var js string
		if err := d.eval(ctx, "window.__tb ? window.__tb.snapshot() : ''", &js); err != nil || js == "" {
			continue
		}
		var snap struct {
			Nodes []rawNode `json:"nodes"`
		}
		if err := json.Unmarshal([]byte(js), &snap); err != nil {
			t.Fatal(err)
		}
		for _, n := range snap.Nodes {
			if n.Frame != nil {
				frame = n.Frame
			}
		}
	}
	if frame == nil {
		t.Fatal("/fractional: no frame node in the snapshot")
	}
	if frame.SX != 1 || frame.SY != 1 {
		t.Errorf("/fractional: unscaled frame got scale %v x %v, want exactly 1", frame.SX, frame.SY)
	}
}
