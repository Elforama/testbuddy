package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

const popupCounterPage = `<!doctype html><html><body style="margin:0">
<button id="open" style="display:block;width:200px;height:40px" onclick="window.open('/popup')">Open</button>
<button id="plus" style="display:block;width:200px;height:40px" onclick="setTimeout(() => { document.getElementById('c').textContent = 'count 1'; }, 300)">Plus</button>
<div id="c">count 0</div>
</body></html>`

func TestIssue523PopupChangesReported(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/popup" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(popupCounterPage))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.LaunchApp(ctx, srv.URL+"/", driver.LaunchOpts{}); err != nil {
		t.Fatal(err)
	}
	events, stop := d.Events()
	defer stop()
	tapPlus := func(where string) {
		t.Helper()
		s := screenWith(t, d, ctx, "plus")
		b := find(s, "plus").Bounds
		if _, err := d.Tap(ctx, (b.L+b.R)/2, (b.T+b.B)/2, driver.ActionOpts{React: true}); err != nil {
			t.Fatal(err)
		}
		read, err := d.Screen(ctx)
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.After(time.Second)
		for {
			select {
			case e := <-events:
				if e.Seq > read.Seq {
					return
				}
				continue
			case <-deadline:
			}
			break
		}
		now, _ := d.Screen(ctx)
		t.Errorf("%s: #c went from %q to %q, but no event came within 1 s of the read", where, find(read, "c").Text, find(now, "c").Text)
	}
	tapPlus("first tab")
	s := screenWith(t, d, ctx, "open")
	b := find(s, "open").Bounds
	if _, err := d.Tap(ctx, (b.L+b.R)/2, (b.T+b.B)/2, driver.ActionOpts{React: true}); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		href, _ := d.Foreground(ctx)
		if strings.HasSuffix(href, "/popup") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the popup never became the driven tab (at %s)", href)
		}
	}
	screenWith(t, d, ctx, "plus")
	tapPlus("same-origin window.open popup")
}

func TestIssue523PopupTimerClearedAfterReinstall(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/popup" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(popupCounterPage + `<script>window.__loadTimer = setTimeout(() => {}, 900);</script>`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.LaunchApp(ctx, srv.URL+"/", driver.LaunchOpts{}); err != nil {
		t.Fatal(err)
	}
	s := screenWith(t, d, ctx, "open")
	b := find(s, "open").Bounds
	if _, err := d.Tap(ctx, (b.L+b.R)/2, (b.T+b.B)/2, driver.ActionOpts{React: true}); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		href, _ := d.Foreground(ctx)
		if strings.HasSuffix(href, "/popup") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the popup never became the driven tab (at %s)", href)
		}
	}
	screenWith(t, d, ctx, "plus")
	if err := d.eval(ctx, "clearTimeout(window.__loadTimer)", nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	d.mu.Lock()
	n := d.timerCount()
	d.mu.Unlock()
	if n != 0 {
		t.Errorf("the popup's load timer was cleared, but %d timers are still counted", n)
	}
}
