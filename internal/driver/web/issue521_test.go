package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func TestIssue521LaunchAppGrantsPermissionsInChrome(t *testing.T) {
	if os.Getenv("TB_BROWSER_TESTS") != "1" {
		t.Skip("needs Chrome: run with TB_BROWSER_TESTS=1")
	}
	t.Setenv("TB_WEB_HEADLESS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><html><body><h1>Geo</h1></body></html>`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d, err := Open(ctx, device.Info{Platform: device.Web, Serial: "chrome", Name: "Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	state := func(name string) string {
		var s string
		if err := d.eval(ctx, `navigator.permissions.query({name: "`+name+`"}).then(p => p.state)`, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	if err := d.LaunchApp(ctx, srv.URL+"/", driver.LaunchOpts{Permissions: map[string]string{"location": "allow"}}); err != nil {
		t.Fatal(err)
	}
	if got := state("geolocation"); got != "granted" {
		t.Errorf("after launchApp with location: allow, geolocation is %q, want granted", got)
	}
	if got := state("notifications"); got == "granted" {
		t.Errorf("launchApp granted notifications, which it was not asked to: %q", got)
	}
}
