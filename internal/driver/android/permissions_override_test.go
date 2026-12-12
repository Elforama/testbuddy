package android

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/elforama/testbuddy/internal/driver"
)

type grantDevice struct {
	mu      sync.Mutex
	app     string
	granted map[string]bool
}

func newGrantDevice(app string, granted map[string]bool) *grantDevice {
	return &grantDevice{app: app, granted: granted}
}

func (p *grantDevice) run(cmd string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.HasPrefix(cmd, "cmd package resolve-activity") {
		return resolveOut
	}
	if strings.HasPrefix(cmd, "dumpsys package "+p.app) {
		names := make([]string, 0, len(p.granted))
		for n := range p.granted {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		for _, n := range names {
			fmt.Fprintf(&b, "    %s: granted=%t\n", n, p.granted[n])
		}
		return b.String()
	}
	for _, part := range strings.Split(cmd, ";") {
		f := strings.Fields(part)
		if len(f) < 4 || f[0] != "pm" || f[2] != p.app {
			continue
		}
		if _, ok := p.granted[f[3]]; !ok {
			continue
		}
		switch f[1] {
		case "grant":
			p.granted[f[3]] = true
		case "revoke":
			p.granted[f[3]] = false
		}
	}
	return ""
}

func (p *grantDevice) state() map[string]bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]bool{}
	for k, v := range p.granted {
		out[k] = v
	}
	return out
}

func grantAgent(t *testing.T, dev *grantDevice) *fakeAgent {
	a := newFakeAgent(t)
	a.on("sh", func(req map[string]any) map[string]any {
		return map[string]any{"code": 0, "out": dev.run(fmt.Sprint(req["cmd"]))}
	})
	a.on("awaitPackage", func(map[string]any) map[string]any { return map[string]any{"found": true} })
	a.on("foreground", func(map[string]any) map[string]any { return map[string]any{"pkg": "com.android.launcher3"} })
	return a
}

func TestIssue583NamedPermissionOverridesAll(t *testing.T) {
	const app = "com.example.app"
	const camera = "android.permission.CAMERA"
	const audio = "android.permission.RECORD_AUDIO"
	const fine = "android.permission.ACCESS_FINE_LOCATION"
	const storage = "android.permission.READ_EXTERNAL_STORAGE"
	starts := map[string]map[string]bool{
		"nothing granted":    {camera: false, audio: false, fine: false, storage: false},
		"everything granted": {camera: true, audio: true, fine: true, storage: true},
		"mixed":              {camera: false, audio: true, fine: false, storage: true},
	}
	cases := []struct {
		name  string
		perms map[string]string
		want  map[string]bool
	}{
		{"all allow, camera deny", map[string]string{"all": "allow", "camera": "deny"}, map[string]bool{camera: false, audio: true, fine: true}},
		{"all deny, camera allow", map[string]string{"all": "deny", "camera": "allow"}, map[string]bool{camera: true, audio: false, fine: false}},
		{"all allow, qualified camera deny", map[string]string{"all": "allow", camera: "deny"}, map[string]bool{camera: false, audio: true, fine: true}},
		{"all deny, location allow", map[string]string{"all": "deny", "location": "allow"}, map[string]bool{camera: false, audio: false, fine: true}},
		{"all allow, location inuse", map[string]string{"all": "allow", "location": "inuse"}, map[string]bool{camera: true, audio: true, fine: true}},
		{"all allow, location always", map[string]string{"all": "allow", "location": "always"}, map[string]bool{camera: true, audio: true, fine: true}},
		{"all deny, location whileinuse", map[string]string{"all": "deny", "location": "whileinuse"}, map[string]bool{camera: false, audio: false, fine: true}},
		{"all allow, location never", map[string]string{"all": "allow", "location": "never"}, map[string]bool{camera: true, audio: true, fine: false}},
		{"all allow, camera unknown value", map[string]string{"all": "allow", "camera": "sometimes"}, map[string]bool{camera: true, audio: true, fine: true}},
		{"all deny, camera unknown value", map[string]string{"all": "deny", "camera": "sometimes"}, map[string]bool{camera: false, audio: false, fine: false}},
		{"overlapping groups, storage allow, photos deny", map[string]string{"storage": "allow", "photos": "deny"}, map[string]bool{storage: false}},
		{"overlapping groups, storage deny, photos allow", map[string]string{"storage": "deny", "photos": "allow"}, map[string]bool{storage: false}},
		{"overlapping groups, all deny, medialibrary allow, photos allow", map[string]string{"all": "deny", "medialibrary": "allow", "photos": "allow"}, map[string]bool{storage: true, camera: false}},
		{"qualified allow over group deny", map[string]string{"camera": "deny", camera: "allow"}, map[string]bool{camera: true}},
		{"qualified deny over group allow", map[string]string{"location": "allow", fine: "deny"}, map[string]bool{fine: false}},
		{"qualified deny over overlapping groups allow", map[string]string{"storage": "allow", "photos": "allow", storage: "deny"}, map[string]bool{storage: false}},
	}
	for _, via := range []string{"setPermissions", "launchApp"} {
		for startName, start := range starts {
			for _, c := range cases {
				t.Run(via+"/"+startName+"/"+c.name, func(t *testing.T) {
					initial := map[string]bool{}
					for k, v := range start {
						initial[k] = v
					}
					dev := newGrantDevice(app, initial)
					d := newDriver(t, grantAgent(t, dev))
					var err error
					if via == "launchApp" {
						err = d.LaunchApp(ctxT(t), app, driver.LaunchOpts{StopApp: true, Permissions: c.perms})
					} else {
						err = d.SetPermissions(ctxT(t), app, c.perms)
					}
					if err != nil {
						t.Fatal(err)
					}
					got := dev.state()
					for perm, want := range c.want {
						if got[perm] != want {
							t.Errorf("%s granted=%t, want %t (all: %v)", perm, got[perm], want, got)
						}
					}
				})
			}
		}
	}
}
