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
		{"deny location", map[string]string{"all": "allow", "location": "deny"}, []string{"audioCapture", "clipboardReadWrite", "clipboardSanitizedWrite", "midi", "notifications", "sensors", "videoCapture"}},
		{"unset clipboard", map[string]string{"ALL": "Allow", "Clipboard": "unset"}, []string{"audioCapture", "geolocation", "midi", "notifications", "sensors", "videoCapture"}},
		{"allow camera", map[string]string{"all": "deny", "camera": "allow"}, []string{"videoCapture"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for range 20 {
				page, browser := newFakeCDP(t), newFakeCDP(t)
				d := newWebDriver(t, page, browser)
				if err := d.SetPermissions(ctxT(t), "https://shop.example.com/x", c.perms); err != nil {
					t.Fatal(err)
				}
				grants := browser.calls("Browser.grantPermissions")
				if len(grants) != 1 {
					t.Fatalf("grants %v", browser.methods())
				}
				var got []string
				for _, g := range grants[0].params()["permissions"].([]any) {
					got = append(got, g.(string))
				}
				sortStrings(got)
				if !reflect.DeepEqual(got, c.grant) {
					t.Fatalf("%v granted %v, want %v", c.perms, got, c.grant)
				}
			}
		})
	}
}
