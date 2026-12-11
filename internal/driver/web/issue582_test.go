package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/flow"
	"github.com/elforama/testbuddy/internal/ui"
)

func snapshotOf(session string) map[string]any {
	return value(`{"W":800,"H":600,"URL":"https://shop.example.com/` + session + `","Title":"` + session + `","Nodes":[]}`)
}

func screenWithin(t *testing.T, d *Driver, limit time.Duration) (*ui.Screen, error) {
	t.Helper()
	type read struct {
		s   *ui.Screen
		err error
	}
	got := make(chan read, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s, err := d.Screen(ctx)
		got <- read{s, err}
	}()
	select {
	case r := <-got:
		return r.s, r.err
	case <-time.After(limit):
		t.Fatalf("the screen read did not return within %v", limit)
		return nil, nil
	}
}

func TestIssue582ReadPendingWhenTheTabClosesGoesToTheOpener(t *testing.T) {
	d, page := tabsDriver(t)
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	page.evaluator(func(expr, session string) any {
		switch {
		case expr == "document.readyState":
			return value("complete")
		case session == "S1":
			return noAnswer
		}
		return snapshotOf(session)
	})
	type read struct {
		s   *ui.Screen
		err error
	}
	got := make(chan read, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s, err := d.Screen(ctx)
		got <- read{s, err}
	}()
	eventually(t, "the read sent to the popup", func() bool { return contains(sent(page, "S1"), "Runtime.evaluate") })
	detachTab(d, "S1", "T1")
	select {
	case r := <-got:
		if r.err != nil {
			t.Fatalf("the read after the popup closed failed: %v", r.err)
		}
		if r.s.Windows[0].Package != "https://shop.example.com/S0" {
			t.Errorf("the read shows %s, want the opener", r.s.Windows[0].Package)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the read sent to the popup still waits 3 s after the popup closed")
	}
}

func TestIssue582ReadRightAfterTheTabClosedGoesToTheOpener(t *testing.T) {
	d, page := tabsDriver(t)
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	page.evaluator(func(expr, session string) any {
		switch {
		case expr == "document.readyState":
			return value("complete")
		case session == "S1":
			return errReply{cdpError{Code: -32001, Message: "Session with given id not found."}}
		}
		return snapshotOf(session)
	})
	page.on("Page.getFrameTree", func(m cdpMsg) any {
		time.Sleep(300 * time.Millisecond)
		return map[string]any{"frameTree": map[string]any{"frame": map[string]any{"id": "F-" + m.SessionID, "url": "https://shop.example.com/" + m.SessionID}}}
	})
	detachTab(d, "S1", "T1")
	s, err := screenWithin(t, d, 5*time.Second)
	if err != nil {
		t.Fatalf("the read right after the popup closed failed: %v", err)
	}
	if s.Windows[0].Package != "https://shop.example.com/S0" {
		t.Errorf("the read shows %s, want the opener", s.Windows[0].Package)
	}
}

func TestIssue582CallToAClosedSessionFailsFast(t *testing.T) {
	d, page := tabsDriver(t)
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	detachTab(d, "S1", "T1")
	driving(t, d, "S0")
	page.on("DOM.getDocument", func(m cdpMsg) any { return noAnswer })
	done := make(chan error, 1)
	go func() { done <- d.page.callIn(context.Background(), "S1", "DOM.getDocument", nil, nil) }()
	select {
	case err := <-done:
		if !errors.Is(err, errSessionGone) {
			t.Errorf("a call to the closed tab's session: %v, want errSessionGone", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a call to the closed tab's session waits")
	}
}

func TestIssue582LastTabClosedFailsFast(t *testing.T) {
	d, page := tabsDriver(t)
	page.evaluator(func(expr, session string) any { return noAnswer })
	detachTab(d, "S0", "T0")
	done := make(chan error, 1)
	go func() {
		_, err := d.Screen(context.Background())
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errSessionGone) {
			t.Errorf("a read after the last tab closed: %v, want errSessionGone", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a read after the last tab closed waits")
	}
}

func TestIssue582CallsHaveADeadline(t *testing.T) {
	f := newFakeCDP(t)
	f.on("Runtime.evaluate", func(m cdpMsg) any { return noAnswer })
	c := dialFake(t, f, nil)
	defer func(old time.Duration) { callTimeout = old }(callTimeout)
	callTimeout = 200 * time.Millisecond
	done := make(chan error, 1)
	go func() { done <- c.call(context.Background(), "Runtime.evaluate", nil, nil) }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a call Chrome never answers returned no error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a call Chrome never answers waits with no deadline")
	}
}

func TestIssue582NavigationWaitsPastTheCallDeadline(t *testing.T) {
	f := newFakeCDP(t)
	f.on("Page.navigate", func(m cdpMsg) any {
		time.Sleep(600 * time.Millisecond)
		return map[string]any{"frameId": "F1"}
	})
	c := dialFake(t, f, nil)
	defer func(old time.Duration) { callTimeout = old }(callTimeout)
	callTimeout = 100 * time.Millisecond
	if err := c.call(context.Background(), "Page.navigate", map[string]any{"url": "http://slow.example.com/"}, nil); err != nil {
		t.Errorf("a navigation the server answers late: %v", err)
	}
}

func TestIssue582InputToTheClosedTabIsNotReplayedOnTheOpener(t *testing.T) {
	d, page := tabsDriver(t)
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	page.on("Page.getFrameTree", func(m cdpMsg) any {
		time.Sleep(300 * time.Millisecond)
		return map[string]any{"frameTree": map[string]any{"frame": map[string]any{"id": "F", "url": "https://shop.example.com/"}}}
	})
	page.on("Input.dispatchMouseEvent", func(m cdpMsg) any {
		if m.SessionID == "S1" {
			return errReply{cdpError{Code: -32001, Message: "Session with given id not found."}}
		}
		return map[string]any{}
	})
	detachTab(d, "S1", "T1")
	press := map[string]any{"type": "mousePressed", "x": 10, "y": 10}
	if err := d.page.call(ctxT(t), "Input.dispatchMouseEvent", press, nil); !errors.Is(err, errSessionGone) {
		t.Errorf("a press while tb goes back to the opener: %v, want errSessionGone", err)
	}
	driving(t, d, "S0")
	for _, m := range page.calls("Input.dispatchMouseEvent") {
		if m.SessionID == "S0" {
			t.Errorf("the press meant for the closed popup went to the opener")
		}
	}
	if err := d.page.call(ctxT(t), "Input.dispatchMouseEvent", press, nil); err != nil {
		t.Errorf("a press once back on the opener: %v", err)
	}
}

func TestIssue582DrivenTabClosesWhileAnotherIsSetUp(t *testing.T) {
	d, page := tabsDriver(t)
	page.evaluator(func(expr, session string) any { return value("x") })
	opening := newTab("T2", "S2", "T0", 1)
	d.mu.Lock()
	d.tabs = append(d.tabs, opening)
	d.mu.Unlock()
	detachTab(d, "S0", "T0")
	done := make(chan error, 1)
	go func() {
		done <- d.page.call(reading(context.Background()), "Runtime.evaluate", map[string]any{"expression": "1"}, nil)
	}()
	select {
	case err := <-done:
		t.Fatalf("a call while a new tab is set up returned at once: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	detachTab(d, "S2", "T2")
	select {
	case err := <-done:
		if !errors.Is(err, errSessionGone) {
			t.Errorf("a call once no tab is left: %v, want errSessionGone", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a call still waits after the tab being set up closed too")
	}
}

func TestIssue582TabSwitchedBackToClosesToo(t *testing.T) {
	d, page := tabsDriver(t)
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	page.on("Page.getFrameTree", func(m cdpMsg) any {
		time.Sleep(300 * time.Millisecond)
		return map[string]any{"frameTree": map[string]any{"frame": map[string]any{"id": "F", "url": "https://shop.example.com/"}}}
	})
	detachTab(d, "S1", "T1")
	detachTab(d, "S0", "T0")
	done := make(chan error, 1)
	go func() {
		done <- d.page.call(reading(context.Background()), "Runtime.evaluate", map[string]any{"expression": "1"}, nil)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errSessionGone) {
			t.Errorf("a call once no tab is left: %v, want errSessionGone", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a call waits after the tab tb was going back to closed too")
	}
}

func TestIssue582ClosedSessionsAreCapped(t *testing.T) {
	c := &cdp{pending: map[int64]*pendingCall{}, tab: "current"}
	for i := 0; i < 3*goneMax; i++ {
		c.detached("S" + strconv.Itoa(i))
	}
	if len(c.gone) > goneMax || len(c.goneList) > goneMax {
		t.Errorf("%d closed sessions kept, want at most %d", len(c.gone), goneMax)
	}
}

func TestIssue582PopupThatClosesItselfInChrome(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	pages := map[string]string{
		"/": `<h1>Opener page</h1>
<button onclick="window.open('/popup','_blank','width=400,height=400')">Open popup</button>
<a href="/help" target="_blank">Open help</a>
<p id="out">waiting</p>`,
		"/popup": `<h1>Popup page</h1>
<button onclick="if (window.opener) { window.opener.document.getElementById('out').textContent = 'popup done' }; window.close()">Finish</button>`,
		"/help": `<h1>Help</h1><button onclick="window.close()">Close help</button>`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><html><body>` + body + `</body></html>`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dir := t.TempDir()
	var trace strings.Builder
	pass := func(name, steps string) {
		t.Helper()
		f, err := flow.ParseBytes(filepath.Join(dir, name+".yaml"), []byte("url: "+srv.URL+"/\n---\n- launchApp\n"+steps))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		trace.Reset()
		o := engine.Options{LookupTimeout: 5 * time.Second, OptionalTimeout: 1500 * time.Millisecond, Trace: engine.NewTrace(&trace)}
		done := make(chan engine.FlowResult, 1)
		go func() { done <- engine.New(d, o).RunFlow(ctx, f) }()
		select {
		case res := <-done:
			if res.Status != engine.Passed {
				t.Errorf("%s: %v\ntrace:\n%s", name, res.Err, trace.String())
			}
		case <-time.After(40 * time.Second):
			t.Fatalf("%s: the flow still runs after 40 s\ntrace:\n%s", name, trace.String())
		}
	}
	for i := 0; i < 3; i++ {
		pass("popup", "- tapOn: Open popup\n- tapOn: Finish\n- assertVisible: popup done\n")
		pass("blank", "- tapOn: Open help\n- tapOn: Close help\n- assertVisible: waiting\n")
	}
}
