package web

import (
	"testing"
	"time"
)

func lastEmulation(page *fakeCDP, session, method string) map[string]any {
	var last map[string]any
	for _, m := range page.calls(method) {
		if m.SessionID == session {
			last = m.params()
		}
	}
	return last
}

func colorScheme(p map[string]any) any {
	if p == nil {
		return nil
	}
	features, _ := p["features"].([]any)
	for _, f := range features {
		if m, ok := f.(map[string]any); ok && m["name"] == "prefers-color-scheme" {
			return m["value"]
		}
	}
	return nil
}

func emulatedBeforeResume(page *fakeCDP, session string) []string {
	var before []string
	for _, m := range sent(page, session) {
		if m == "Runtime.runIfWaitingForDebugger" {
			return before
		}
		switch m {
		case "Network.emulateNetworkConditions", "Emulation.setGeolocationOverride", "Emulation.setEmulatedMedia":
			before = append(before, m)
		}
	}
	return nil
}

func checkEmulation(t *testing.T, page *fakeCDP, session string, offline bool, lat, lon float64, scheme string) {
	t.Helper()
	if p := lastEmulation(page, session, "Network.emulateNetworkConditions"); p == nil || p["offline"] != offline {
		t.Errorf("tab %s: airplane mode %v, network conditions sent %v; sent to %s: %v", session, offline, p, session, sent(page, session))
	}
	if p := lastEmulation(page, session, "Emulation.setGeolocationOverride"); p == nil || p["latitude"] != lat || p["longitude"] != lon {
		t.Errorf("tab %s: location %v,%v, geolocation override sent %v", session, lat, lon, p)
	}
	if got := colorScheme(lastEmulation(page, session, "Emulation.setEmulatedMedia")); got != scheme {
		t.Errorf("tab %s: color scheme %s, emulated media sent %v", session, scheme, got)
	}
}

func TestIssue458EmulationReachesNewTab(t *testing.T) {
	d, page := tabsDriver(t)
	ctx := ctxT(t)
	if err := d.SetAirplaneMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLocation(ctx, 48.8584, 2.2945); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDarkMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	checkEmulation(t, page, "S1", true, 48.8584, 2.2945, "dark")
	if got := emulatedBeforeResume(page, "S1"); len(got) != 3 {
		t.Errorf("the new tab resumed before its emulation was set: emulation before Runtime.runIfWaitingForDebugger %v; sent %v", got, sent(page, "S1"))
	}
}

func TestIssue458EmulationReachesTabSwitchedBackTo(t *testing.T) {
	d, page := tabsDriver(t)
	ctx := ctxT(t)
	if err := d.SetAirplaneMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLocation(ctx, 48.8584, 2.2945); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDarkMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	attachTab(d, "S1", "T1", "T0")
	driving(t, d, "S1")
	if err := d.ToggleAirplaneMode(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLocation(ctx, 51.5007, -0.1246); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDarkMode(ctx, false); err != nil {
		t.Fatal(err)
	}
	detachTab(d, "S1", "T1")
	driving(t, d, "S0")
	checkEmulation(t, page, "S0", false, 51.5007, -0.1246, "light")
}

func TestIssue458EmulationReachesOOPIF(t *testing.T) {
	d, page := tabsDriver(t)
	ctx := ctxT(t)
	if err := d.SetAirplaneMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLocation(ctx, 48.8584, 2.2945); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDarkMode(ctx, true); err != nil {
		t.Fatal(err)
	}
	d.onTabEvent("Target.attachedToTarget", raw(map[string]any{"sessionId": "F1", "waitingForDebugger": true,
		"targetInfo": map[string]any{"targetId": "TF1", "type": "iframe", "url": "https://pay.example.net/card"}}), "S0", "S0")
	eventually(t, "the frame's setup", func() bool {
		for _, m := range page.calls("Runtime.evaluate") {
			if m.SessionID == "F1" {
				return true
			}
		}
		return false
	})
	checkEmulation(t, page, "F1", true, 48.8584, 2.2945, "dark")
	if got := emulatedBeforeResume(page, "F1"); len(got) != 3 {
		t.Errorf("the iframe resumed before its emulation was set: emulation before Runtime.runIfWaitingForDebugger %v; sent %v", got, sent(page, "F1"))
	}
	if err := d.ToggleAirplaneMode(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLocation(ctx, 51.5007, -0.1246); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDarkMode(ctx, false); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if colorScheme(lastEmulation(page, "F1", "Emulation.setEmulatedMedia")) == "light" {
			break
		}
	}
	checkEmulation(t, page, "F1", false, 51.5007, -0.1246, "light")
}
