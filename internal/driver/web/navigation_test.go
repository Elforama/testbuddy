package web

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/driver"
)

func navPage(t *testing.T) (*fakeCDP, *Driver) {
	page, d := inputPage(t)
	page.on("Page.navigate", func(m cdpMsg) any {
		go func() {
			time.Sleep(30 * time.Millisecond)
			page.event("Page.loadEventFired", map[string]any{"timestamp": 1}, "")
		}()
		return map[string]any{"frameId": "F", "loaderId": "L1"}
	})
	return page, d
}

func TestLaunchApp(t *testing.T) {
	page, d := navPage(t)
	t0 := time.Now()
	if err := d.LaunchApp(ctxT(t), "https://shop.example.com/start?x=1", driver.LaunchOpts{ClearState: true}); err != nil {
		t.Fatal(err)
	}
	if time.Since(t0) < 25*time.Millisecond {
		t.Error("returned before the load event")
	}
	got := page.methods()
	if !reflect.DeepEqual(got, []string{"Storage.clearDataForOrigin", "Page.navigate"}) {
		t.Errorf("commands %v", got)
	}
	if p := page.calls("Storage.clearDataForOrigin")[0].params(); p["origin"] != "https://shop.example.com" || p["storageTypes"] != "all" {
		t.Errorf("clear params %v", p)
	}
	if p := page.calls("Page.navigate")[0].params(); p["url"] != "https://shop.example.com/start?x=1" {
		t.Errorf("navigate params %v", p)
	}
	if err := d.LaunchApp(ctxT(t), "com.example.app", driver.LaunchOpts{}); err == nil || !strings.Contains(err.Error(), "is not a URL") {
		t.Errorf("non-URL app: %v", err)
	}
	page.on("Storage.clearDataForOrigin", func(cdpMsg) any { return errReply{cdpError{Message: "denied"}} })
	if err := d.LaunchApp(ctxT(t), "https://x.example/", driver.LaunchOpts{ClearState: true}); err == nil {
		t.Error("clear failure not reported")
	}
}

func TestNavigate(t *testing.T) {
	page, d := inputPage(t)
	page.on("Page.navigate", func(cdpMsg) any { return map[string]any{"errorText": "net::ERR_NAME_NOT_RESOLVED"} })
	if err := d.OpenLink(ctxT(t), "https://nope.invalid/", "", false, false); err == nil ||
		err.Error() != "could not open https://nope.invalid/: net::ERR_NAME_NOT_RESOLVED" {
		t.Errorf("err = %v", err)
	}
	page.on("Page.navigate", func(cdpMsg) any { return map[string]any{"frameId": "F"} })
	t0 := time.Now()
	if err := d.OpenLink(ctxT(t), "https://shop.example.com/#reviews", "", false, false); err != nil || time.Since(t0) > time.Second {
		t.Errorf("same-document navigation: %v after %s", err, time.Since(t0))
	}
	page.on("Page.navigate", func(cdpMsg) any { return errReply{cdpError{Message: "Cannot navigate to invalid URL"}} })
	if err := d.StopApp(ctxT(t), "https://x/"); err == nil {
		t.Error("protocol error not reported")
	}

	defer func(v time.Duration) { navRetryFor = v }(navRetryFor)
	navRetryFor = 100 * time.Millisecond
	const hint = "nothing is listening on"
	callers := map[string]func(link string) error{
		"launchApp": func(link string) error { return d.LaunchApp(ctxT(t), link, driver.LaunchOpts{}) },
		"openLink":  func(link string) error { return d.OpenLink(ctxT(t), link, "", false, false) },
	}
	refusing := func(n int32) *atomic.Int32 {
		var calls atomic.Int32
		page.on("Page.navigate", func(cdpMsg) any {
			if c := calls.Add(1); n < 0 || c <= n {
				return map[string]any{"frameId": "F", "loaderId": "L", "errorText": "net::ERR_CONNECTION_REFUSED"}
			}
			return map[string]any{"frameId": "F"}
		})
		return &calls
	}
	for name, open := range callers {
		t.Run(name, func(t *testing.T) {
			navRetryFor = 3 * time.Second
			calls := refusing(2)
			if err := open("http://127.0.0.1:7357/x"); err != nil || calls.Load() != 3 {
				t.Errorf("starting server: %v after %d calls, want success after 3", err, calls.Load())
			}
			navRetryFor = 100 * time.Millisecond
			for link, at := range map[string]string{"http://127.0.0.1:7357/x": "127.0.0.1:7357", "http://localhost:7357/": "localhost:7357",
				"http://[::1]:7357/": "[::1]:7357", "http://app.localhost/": "app.localhost:80"} {
				calls = refusing(-1)
				t0 := time.Now()
				err := open(link)
				took := time.Since(t0)
				if err == nil || !strings.Contains(err.Error(), hint+" "+at+";") || !strings.Contains(err.Error(), "ERR_CONNECTION_REFUSED") {
					t.Errorf("%s never listening: %v, want the hint for %s", link, err, at)
				}
				if took < navRetryFor || took > navRetryFor+250*time.Millisecond || calls.Load() < 2 {
					t.Errorf("%s never listening: %d calls in %s, want retries for %s", link, calls.Load(), took, navRetryFor)
				}
			}
			for _, link := range []string{"https://shop.example.com/", "http://10.0.0.5:7357/", "http://localhost.example.com/"} {
				calls = refusing(-1)
				t0 := time.Now()
				err := open(link)
				if err == nil || err.Error() != "could not open "+link+": net::ERR_CONNECTION_REFUSED" || calls.Load() != 1 || time.Since(t0) > 200*time.Millisecond {
					t.Errorf("%s refused: %v after %d calls in %s, want one immediate bare failure", link, err, calls.Load(), time.Since(t0))
				}
			}
			calls.Store(0)
			page.on("Page.navigate", func(cdpMsg) any {
				calls.Add(1)
				return map[string]any{"frameId": "F", "errorText": "net::ERR_EMPTY_RESPONSE"}
			})
			if err := open("http://127.0.0.1:7357/x"); err == nil || strings.Contains(err.Error(), hint) || calls.Load() != 1 {
				t.Errorf("loopback empty response: %v after %d calls, want one bare failure", err, calls.Load())
			}
		})
	}
	navRetryFor = 2 * time.Second
	refusing(-1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)
	t0 = time.Now()
	err := d.OpenLink(ctx, "http://127.0.0.1:7357/x", "", false, false)
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), hint) || time.Since(t0) > time.Second {
		t.Errorf("cancelled retry: %v after %s, want context.Canceled without the hint", err, time.Since(t0))
	}
}

func TestStopKillClear(t *testing.T) {
	page, d := navPage(t)
	for _, run := range []func() error{
		func() error { return d.StopApp(ctxT(t), "https://shop.example.com") },
		func() error { return d.KillApp(ctxT(t), "https://shop.example.com") },
	} {
		page.reset()
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if n := page.calls("Page.navigate"); len(n) != 1 || n[0].params()["url"] != "about:blank" {
			t.Errorf("navigations %v", page.methods())
		}
	}
	page.reset()
	if err := d.ClearState(ctxT(t), "about:blank"); err != nil || len(page.calls("")) != 0 {
		t.Errorf("ClearState(about:blank): %v, %v", err, page.methods())
	}
}

func TestSetPermissions(t *testing.T) {
	cases := []struct {
		name     string
		perms    map[string]string
		settings map[string]string
	}{
		{"one", map[string]string{"camera": "allow", "microphone": "deny"}, map[string]string{"camera": "granted", "microphone": "denied"}},
		{"case", map[string]string{"Location": "ALLOW"}, map[string]string{"geolocation": "granted"}},
		{"group", map[string]string{"clipboard": "unset"}, map[string]string{"clipboard-read": "prompt", "clipboard-write": "granted"}},
		{"unknown", map[string]string{"camera": "deny", "unknown": "allow", "location": "sometimes"}, map[string]string{"camera": "denied"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			page, browser := newFakeCDP(t), newFakeCDP(t)
			chrome := newChromePermissionState(browser)
			d := newWebDriver(t, page, browser)
			if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", c.perms); err != nil {
				t.Fatal(err)
			}
			if got := chrome.settings["https://shop.example.com"]; !reflect.DeepEqual(got, c.settings) {
				t.Errorf("%v set %v, want %v", c.perms, got, c.settings)
			}
			if n := len(browser.calls("Browser.setPermission")); n != len(c.settings) {
				t.Errorf("%d setPermission calls, want %d: %v", n, len(c.settings), browser.methods())
			}
		})
	}
}

func TestSetPermissionsFallbacks(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissionState(browser, "clipboard-write")
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://a.example/", map[string]string{"clipboard": "allow", "camera": "allow"}); err != nil {
		t.Fatal(err)
	}
	if got := chrome.grantedFor("https://a.example"); !reflect.DeepEqual(got, []string{"camera", "clipboard-read"}) {
		t.Errorf("granted %v", got)
	}
	browser.reset()
	if err := d.SetPermissions(ctxT(t), "about:blank", map[string]string{"camera": "allow"}); err != nil || len(browser.calls("")) != 0 {
		t.Errorf("no origin: %v, %v", err, browser.methods())
	}
}
