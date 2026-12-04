package web

import (
	"reflect"
	"slices"
	"sort"
	"sync"
	"testing"
)

type chromePermissions struct {
	mu          sync.Mutex
	unsupported map[string]bool
	granted     map[string][]string
}

func newChromePermissions(browser *fakeCDP, unsupported ...string) *chromePermissions {
	c := &chromePermissions{unsupported: map[string]bool{}, granted: map[string][]string{}}
	for _, p := range unsupported {
		c.unsupported[p] = true
	}
	browser.on("Browser.resetPermissions", func(cdpMsg) any {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.granted = map[string][]string{}
		return map[string]any{}
	})
	browser.on("Browser.grantPermissions", func(m cdpMsg) any {
		p := m.params()
		var list []string
		for _, v := range p["permissions"].([]any) {
			if c.unsupported[v.(string)] {
				return errReply{cdpError{Code: -32602, Message: "Unknown permission type: " + v.(string)}}
			}
			list = append(list, v.(string))
		}
		sort.Strings(list)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.granted[p["origin"].(string)] = list
		return map[string]any{}
	})
	return c
}

func (c *chromePermissions) grantedFor(origin string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.granted[origin]
}

func TestIssue471FallbackKeepsEverySupportedPermission(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissions(browser, "midi")
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"all": "allow"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"audioCapture", "clipboardReadWrite", "clipboardSanitizedWrite", "geolocation", "notifications", "sensors", "videoCapture"}
	if got := chrome.grantedFor("https://shop.example.com"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the fallback Chrome holds %v, want %v", got, want)
	}
}

func TestIssue471NoSupportedPermissionIsAnError(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	newChromePermissions(browser, "videoCapture")
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"camera": "allow"}); err == nil {
		t.Error("granting only unsupported permissions reported no error")
	}
}

func TestIssue471InUseGrantsLocation(t *testing.T) {
	for _, v := range []string{"inuse", "whileinuse", "InUse", "WhileInUse", "always", "ALWAYS"} {
		t.Run(v, func(t *testing.T) {
			page, browser := newFakeCDP(t), newFakeCDP(t)
			chrome := newChromePermissions(browser)
			d := newWebDriver(t, page, browser)
			if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"location": v}); err != nil {
				t.Fatal(err)
			}
			if got := chrome.grantedFor("https://shop.example.com"); !reflect.DeepEqual(got, []string{"geolocation"}) {
				t.Errorf("location: %s granted %v, want [geolocation]", v, got)
			}
		})
	}
	for _, v := range []string{"never", "Never"} {
		t.Run(v, func(t *testing.T) {
			page, browser := newFakeCDP(t), newFakeCDP(t)
			chrome := newChromePermissions(browser)
			d := newWebDriver(t, page, browser)
			if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"all": "allow", "location": v}); err != nil {
				t.Fatal(err)
			}
			got := chrome.grantedFor("https://shop.example.com")
			if slices.Contains(got, "geolocation") || !slices.Contains(got, "videoCapture") {
				t.Errorf("all: allow, location: %s granted %v, want everything but geolocation", v, got)
			}
		})
	}
}
