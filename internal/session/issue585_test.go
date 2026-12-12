package session

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/daemon"
	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/look"
	"github.com/elforama/testbuddy/internal/ui"
)

type activitySwitch struct {
	*fakeDriver
	gap, bare time.Duration
	next      []item
	nextApp   bool
	mu        sync.Mutex
	tapped    time.Time
}

func newActivitySwitch(gap, bare time.Duration, next ...item) *activitySwitch {
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(label("Scenarios", 0), button("Controls", 100))
	return &activitySwitch{fakeDriver: f, gap: gap, bare: bare, next: next, nextApp: true}
}

func (a *activitySwitch) moments() []time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tapped.IsZero() || !a.nextApp {
		return nil
	}
	return []time.Time{a.tapped.Add(a.gap), a.tapped.Add(a.gap + a.bare)}
}

func (a *activitySwitch) phase() int {
	a.mu.Lock()
	tapped := a.tapped
	a.mu.Unlock()
	if tapped.IsZero() {
		return -1
	}
	p := 0
	for _, m := range a.moments() {
		if !time.Now().Before(m) {
			p++
		}
	}
	return p
}

func (a *activitySwitch) Tap(ctx context.Context, x, y int, o driver.ActionOpts) (driver.ActionResult, error) {
	a.fakeDriver.Tap(ctx, x, y, o)
	a.mu.Lock()
	a.tapped = time.Now()
	a.mu.Unlock()
	a.fakeDriver.show()
	return driver.ActionResult{Settle: driver.Changed}, nil
}

func (a *activitySwitch) seqNow() int64 {
	return a.fakeDriver.Seq() + int64(max(a.phase(), 0))
}

func (a *activitySwitch) Screen(ctx context.Context) (*ui.Screen, error) {
	p := a.phase()
	if p < 0 {
		return a.fakeDriver.Screen(ctx)
	}
	system := &ui.Window{Type: "system", Package: "com.android.systemui", Bounds: ui.Rect{R: 400, B: 30},
		Nodes: []*ui.Node{{Class: "android.widget.FrameLayout", Bounds: ui.Rect{R: 400, B: 30}, Enabled: true, Visible: true}}}
	s := &ui.Screen{Platform: "android", Width: 400, Height: 800, Seq: a.seqNow(), Windows: []*ui.Window{system}}
	if p >= 1 {
		if p == 1 {
			a.fakeDriver.showSilently()
		} else {
			a.fakeDriver.showSilently(a.next...)
		}
		app, _ := a.fakeDriver.Screen(ctx)
		if p == 1 {
			app.Windows[0].Nodes = app.Windows[0].Nodes[:1]
		}
		s.Windows = append(app.Windows, system)
	}
	s.Link()
	return s, nil
}

func (a *activitySwitch) Settle(ctx context.Context, since int64, noChangeMs int, timeout time.Duration) (driver.SettleResult, error) {
	if since < a.seqNow() {
		return driver.Changed, nil
	}
	wait := time.Duration(noChangeMs) * time.Millisecond
	for _, m := range a.moments() {
		if left := time.Until(m); left > 0 && left <= wait {
			time.Sleep(left)
			return driver.Changed, nil
		}
	}
	time.Sleep(wait)
	return driver.NoChange, nil
}

func addSwitchDev(s *Service, a *activitySwitch) *Dev {
	d := &Dev{Info: a.info, Drv: a, refs: look.NewRefs()}
	d.runner = engine.New(a, engine.Options{ArtifactsDir: filepath.Join(daemon.Dir(), "artifacts"),
		LookupTimeout: 300 * time.Millisecond, OptionalTimeout: 100 * time.Millisecond})
	s.mu.Lock()
	s.devs[a.info.Serial] = d
	s.mu.Unlock()
	return d
}

func controlsScreen() []item {
	return []item{button("Back", 0), label("Controls", 100), label("Tabs", 200)}
}

func TestIssue585DoWaitsForTheNewActivityWindowAfterATap(t *testing.T) {
	s := New()
	a := newActivitySwitch(400*time.Millisecond, 0, controlsScreen()...)
	addSwitchDev(s, a)
	call(t, s.look, nil, "")
	resp, _ := call(t, s.do, map[string]any{"commands": "tapOn: Controls"}, "")
	if !resp.OK {
		t.Fatalf("resp %+v", resp)
	}
	if strings.Contains(resp.Text, "0 elements") || !strings.Contains(resp.Text, `Text "Tabs"`) {
		t.Errorf("tb do reported the screen between two Activities as settled, not the new Activity:\n%s", resp.Text)
	}
}

func TestIssue585DoWaitsForTheNewActivityWindowToFillItsRoot(t *testing.T) {
	s := New()
	a := newActivitySwitch(0, 400*time.Millisecond, controlsScreen()...)
	addSwitchDev(s, a)
	call(t, s.look, nil, "")
	resp, _ := call(t, s.do, map[string]any{"commands": "tapOn: Controls"}, "")
	if !resp.OK {
		t.Fatalf("resp %+v", resp)
	}
	if !strings.Contains(resp.Text, `Text "Tabs"`) {
		t.Errorf("tb do reported the new Activity's window before its views were in it:\n%s", resp.Text)
	}
}

func TestIssue585DoWaitIsBoundedWhenNoAppWindowComes(t *testing.T) {
	s := New()
	a := newActivitySwitch(time.Hour, 0)
	a.nextApp = false
	addSwitchDev(s, a)
	call(t, s.look, nil, "")
	t0 := time.Now()
	resp, _ := call(t, s.do, map[string]any{"commands": "tapOn: Controls"}, "")
	took := time.Since(t0)
	if !resp.OK {
		t.Fatalf("resp %+v", resp)
	}
	if limit := appWindowWait() + time.Second; took > limit {
		t.Errorf("tb do waited %s for an app window that never came, over %s", took, limit)
	}
}

func TestIssue585DoDoesNotWaitOnAnAppThatShowsNothing(t *testing.T) {
	s := New()
	a := newActivitySwitch(0, 0, item{class: "android.widget.FrameLayout", id: "android:id/content", top: 0})
	d := addSwitchDev(s, a)
	call(t, s.look, nil, "")
	t0 := time.Now()
	call(t, s.do, map[string]any{"commands": "tapOn: Controls"}, "")
	if took := time.Since(t0); took > 300*time.Millisecond {
		t.Errorf("tb do took %s on an app that shows an empty screen", took)
	}
	if d.last == nil || !appShown(d.last.Screen) {
		t.Error("the empty app screen should be the screen reported")
	}
}

func TestIssue585DoDoesNotWaitWhenThereWasNoAppWindowBefore(t *testing.T) {
	s := New()
	a := newActivitySwitch(time.Hour, 0)
	a.nextApp = false
	a.tapped = time.Now()
	addSwitchDev(s, a)
	call(t, s.look, nil, "")
	t0 := time.Now()
	call(t, s.do, map[string]any{"commands": "inputText: x"}, "")
	if took := time.Since(t0); took > 300*time.Millisecond {
		t.Errorf("tb do took %s on a device that already showed no app window", took)
	}
}
