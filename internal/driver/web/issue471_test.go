package web

import (
	"reflect"
	"testing"
)

func TestIssue471FallbackKeepsEverySupportedPermission(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	chrome := newChromePermissionState(browser, "midi")
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"all": "allow"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"accelerometer", "camera", "clipboard-read", "clipboard-write", "geolocation", "microphone", "notifications"}
	if got := chrome.grantedFor("https://shop.example.com"); !reflect.DeepEqual(got, want) {
		t.Errorf("Chrome holds %v granted, want %v", got, want)
	}
}

func TestIssue471NoSupportedPermissionIsAnError(t *testing.T) {
	page, browser := newFakeCDP(t), newFakeCDP(t)
	newChromePermissionState(browser, "camera")
	d := newWebDriver(t, page, browser)
	if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"camera": "allow"}); err == nil {
		t.Error("granting only unsupported permissions reported no error")
	}
}

func TestIssue471InUseGrantsLocation(t *testing.T) {
	for _, v := range []string{"inuse", "whileinuse", "InUse", "WhileInUse", "always", "ALWAYS"} {
		t.Run(v, func(t *testing.T) {
			page, browser := newFakeCDP(t), newFakeCDP(t)
			chrome := newChromePermissionState(browser)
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
			chrome := newChromePermissionState(browser)
			d := newWebDriver(t, page, browser)
			if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", map[string]string{"all": "allow", "location": v}); err != nil {
				t.Fatal(err)
			}
			if got := chrome.query("https://shop.example.com", "geolocation"); got != "denied" {
				t.Errorf("all: allow, location: %s left geolocation %q, want denied", v, got)
			}
			if got := chrome.query("https://shop.example.com", "camera"); got != "granted" {
				t.Errorf("all: allow, location: %s left camera %q, want granted", v, got)
			}
		})
	}
}
