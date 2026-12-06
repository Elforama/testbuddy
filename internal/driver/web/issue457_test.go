package web

import (
	"reflect"
	"testing"
)

func TestIssue457NamedPermissionOverridesAll(t *testing.T) {
	cases := []struct {
		name  string
		perms map[string]string
		grant []string
	}{
		{"deny location", map[string]string{"all": "allow", "location": "deny"}, []string{"accelerometer", "camera", "clipboard-read", "clipboard-write", "microphone", "midi", "notifications"}},
		{"unset clipboard", map[string]string{"ALL": "Allow", "Clipboard": "unset"}, []string{"accelerometer", "camera", "clipboard-write", "geolocation", "microphone", "midi", "notifications"}},
		{"allow camera", map[string]string{"all": "deny", "camera": "allow"}, []string{"camera"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for range 20 {
				page, browser := newFakeCDP(t), newFakeCDP(t)
				chrome := newChromePermissionState(browser)
				d := newWebDriver(t, page, browser)
				if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", c.perms); err != nil {
					t.Fatal(err)
				}
				if got := chrome.grantedFor("https://shop.example.com"); !reflect.DeepEqual(got, c.grant) {
					t.Fatalf("%v granted %v, want %v", c.perms, got, c.grant)
				}
			}
		})
	}
}
