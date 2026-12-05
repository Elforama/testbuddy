package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

var chromePermissionNames = map[string]string{
	"geolocation": "geolocation", "videoCapture": "camera", "audioCapture": "microphone",
	"notifications": "notifications", "clipboardReadWrite": "clipboard-read",
	"clipboardSanitizedWrite": "clipboard-write", "sensors": "accelerometer", "midi": "midi",
}

type chromePermissionState struct {
	mu          sync.Mutex
	unsupported map[string]bool
	settings    map[string]map[string]string
}

func newChromePermissionState(browser *fakeCDP, unsupported ...string) *chromePermissionState {
	c := &chromePermissionState{unsupported: map[string]bool{}, settings: map[string]map[string]string{}}
	for _, name := range unsupported {
		c.unsupported[name] = true
	}
	browser.on("Browser.resetPermissions", func(m cdpMsg) any {
		c.mu.Lock()
		defer c.mu.Unlock()
		if o, ok := m.params()["origin"].(string); ok {
			delete(c.settings, o)
		} else {
			c.settings = map[string]map[string]string{}
		}
		return map[string]any{}
	})
	browser.on("Browser.grantPermissions", func(m cdpMsg) any {
		p := m.params()
		s := map[string]string{}
		for _, name := range chromePermissionNames {
			s[name] = "denied"
		}
		for _, v := range p["permissions"].([]any) {
			s[chromePermissionNames[v.(string)]] = "granted"
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.settings[p["origin"].(string)] = s
		return map[string]any{}
	})
	browser.on("Browser.setPermission", func(m cdpMsg) any {
		p := m.params()
		o, _ := p["origin"].(string)
		name := p["permission"].(map[string]any)["name"].(string)
		if c.unsupported[name] {
			return errReply{cdpError{Code: -32602, Message: "Unknown permission type: " + name}}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.settings[o] == nil {
			c.settings[o] = map[string]string{}
		}
		c.settings[o][name] = p["setting"].(string)
		return map[string]any{}
	})
	return c
}

func (c *chromePermissionState) query(origin, name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.settings[origin][name]; ok {
		return s
	}
	return "prompt"
}

func (c *chromePermissionState) grantedFor(origin string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var granted []string
	for name, s := range c.settings[origin] {
		if s == "granted" {
			granted = append(granted, name)
		}
	}
	sort.Strings(granted)
	return granted
}

func TestIssue522DenyMakesPermissionDenied(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissionState(browser)
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"location": "deny"}); err != nil {
		t.Fatal(err)
	}
	if got := chrome.query("https://shop.example.com", "geolocation"); got != "denied" {
		t.Errorf("after location: deny the page sees geolocation %q, want denied", got)
	}
}

func TestIssue522SetPermissionsKeepsUnnamedPermissions(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissionState(browser)
	d := newWebDriver(t, page, browser)
	for _, perms := range []map[string]string{{"location": "allow"}, {"notifications": "allow"}} {
		if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", perms); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"geolocation", "notifications"} {
		if got := chrome.query("https://shop.example.com", name); got != "granted" {
			t.Errorf("%s is %q after allowing location then notifications, want granted", name, got)
		}
	}
}

func TestIssue522SetPermissionsLeavesOtherOrigins(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissionState(browser)
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://other.example/", map[string]string{"location": "allow"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"all": "unset"}); err != nil {
		t.Fatal(err)
	}
	if got := chrome.query("https://other.example", "geolocation"); got != "granted" {
		t.Errorf("another origin's geolocation is %q after setting permissions for shop.example.com, want granted", got)
	}
}

const issue522Page = `<!doctype html><html><body><h1>Perms</h1></body></html>`

func TestIssue522PermissionsInChrome(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(issue522Page))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	app := srv.URL + "/"
	if err := d.LaunchApp(ctx, app, driver.LaunchOpts{}); err != nil {
		t.Fatal(err)
	}
	state := func(name string) string {
		var s string
		if err := d.eval(ctx, "navigator.permissions.query({name: '"+name+"'}).then(p => p.state)", &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	every := []string{"geolocation", "camera", "microphone", "notifications", "clipboard-read", "clipboard-write", "accelerometer", "gyroscope", "midi"}
	fresh := map[string]string{}
	for _, name := range every {
		fresh[name] = state(name)
	}
	set := func(perms map[string]string) {
		if err := d.SetPermissions(ctx, app, perms); err != nil {
			t.Fatal(err)
		}
	}

	set(map[string]string{"location": "deny"})
	if got := state("geolocation"); got != "denied" {
		t.Errorf("after location: deny geolocation is %q, want denied", got)
	}
	set(map[string]string{"location": "allow"})
	set(map[string]string{"notifications": "allow"})
	if got := state("geolocation"); got != "granted" {
		t.Errorf("after location: allow then notifications: allow geolocation is %q, want granted", got)
	}
	if got := state("notifications"); got != "granted" {
		t.Errorf("notifications is %q, want granted", got)
	}
	set(map[string]string{"all": "allow"})
	for _, name := range every {
		if got := state(name); got != "granted" {
			t.Errorf("after all: allow %s is %q, want granted", name, got)
		}
	}
	set(map[string]string{"all": "unset"})
	for _, name := range every {
		if got := state(name); got != fresh[name] {
			t.Errorf("after all: unset %s is %q, want %q as in a fresh browser", name, got, fresh[name])
		}
	}
}
