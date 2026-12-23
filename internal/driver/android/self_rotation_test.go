package android

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/engine"
	"github.com/elforama/testbuddy/internal/flow"
)

func turningAgent(t *testing.T) (a *fakeAgent, turn func(w, h int)) {
	a = shAgent(t, map[string]shAnswer{"resolve-activity": {resolveOut, 0}})
	turn = func(w, h int) {
		a.on("info", func(map[string]any) map[string]any { return map[string]any{"w": w, "h": h, "sdk": 34} })
		a.on("tree", func(map[string]any) map[string]any {
			return map[string]any{"seq": 0, "windows": []any{map[string]any{
				"id": 7, "type": 1, "active": true, "focused": true, "pkg": "com.example.app", "b": []int{0, 0, w, h},
				"nodes": []any{
					map[string]any{"d": 0, "b": []int{0, 0, w, h}, "c": "android.widget.FrameLayout", "f": 4098},
					map[string]any{"d": 1, "b": []int{w - 200, h - 200, w, h}, "c": "android.widget.Button", "t": "Play", "f": 4099},
				}}}}
		})
	}
	a.on("quiet", func(map[string]any) map[string]any { return map[string]any{"quiet": true, "seq": 0} })
	a.on("tap", func(map[string]any) map[string]any { return map[string]any{"result": "changed", "seq": 0} })
	turn(1080, 2400)
	return a, turn
}

func TestScreenFollowsAnAppThatTurnsTheDisplay(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	for _, size := range [][2]int{{1080, 2400}, {2400, 1080}, {1080, 2400}} {
		turn(size[0], size[1])
		s, err := d.Screen(ctxT(t))
		if err != nil {
			t.Fatal(err)
		}
		if w, h := d.Size(); s.Width != size[0] || s.Height != size[1] || w != size[0] || h != size[1] {
			t.Errorf("display %v: screen %dx%d, driver %dx%d", size, s.Width, s.Height, w, h)
		}
	}
}

func TestTapInAnAppThatTurnedTheDisplay(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	turn(2400, 1080)
	runSteps(t, d, "- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 2300 || num(t, tap, "y") != 980 {
		t.Errorf("tapped at %v, %v; want 2300, 980", tap["x"], tap["y"])
	}
}

func TestPercentStepsAfterAnAppTurnsTheDisplayLate(t *testing.T) {
	for _, c := range []struct {
		step, op string
		want     map[string]float64
	}{
		{"tapOn: {point: '85%,50%'}", "tap", map[string]float64{"x": 2040, "y": 540}},
		{"swipe: {start: '90%,50%', end: '10%,50%'}", "swipe", map[string]float64{"x1": 2160, "y1": 540, "x2": 240, "y2": 540}},
		{"scroll", "swipe", map[string]float64{"x1": 1200, "y1": 540, "x2": 1200, "y2": 108}},
	} {
		t.Run(c.step, func(t *testing.T) {
			a, turn := turningAgent(t)
			a.on("swipe", func(map[string]any) map[string]any { return map[string]any{"result": "changed", "seq": 0} })
			d := newDriver(t, a)
			a.on("quiet", func(map[string]any) map[string]any {
				turn(2400, 1080)
				return map[string]any{"quiet": true, "seq": 0}
			})
			runSteps(t, d, "- launchApp\n- "+c.step+"\n")
			got := a.last(c.op)
			for k, want := range c.want {
				if num(t, got, k) != want {
					t.Errorf("%s = %v, want %v", k, got[k], want)
				}
			}
		})
	}
}

func TestTapFollowsAButtonThatMovedWhenTheDisplayTurnedAfterLaunch(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	turned := false
	a.on("info", func(map[string]any) map[string]any {
		if !turned {
			turned = true
			turn(2400, 1080)
		}
		return map[string]any{"w": 2400, "h": 1080, "sdk": 34}
	})
	runSteps(t, d, "- launchApp\n- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 2300 || num(t, tap, "y") != 980 {
		t.Errorf("tapped at %v, %v; want 2300, 980", tap["x"], tap["y"])
	}
}

func TestTouchWaitsForTheTurnAnimation(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	var touched time.Time
	a.on("tap", func(map[string]any) map[string]any {
		touched = time.Now()
		return map[string]any{"result": "changed", "seq": 0}
	})
	runSteps(t, d, "- tapOn: {point: '85%,50%'}\n")
	turn(2400, 1080)
	start := time.Now()
	runSteps(t, d, "- tapOn: {point: '85%,50%'}\n")
	if waited := touched.Sub(start); waited < turnAnimation {
		t.Errorf("tapped %s after the turn, want at least %s", waited, turnAnimation)
	}
}

func TestTapIgnoresPositionsReadDuringTheTurnAnimation(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	runSteps(t, d, "- assertVisible: Play\n")
	turn(2400, 1080)
	a.mu.Lock()
	settled := a.handlers["tree"]
	a.mu.Unlock()
	start := time.Now()
	a.on("tree", func(p map[string]any) map[string]any {
		if time.Since(start) > 400*time.Millisecond {
			return settled(p)
		}
		return map[string]any{"seq": 0, "windows": []any{map[string]any{
			"id": 7, "type": 1, "active": true, "focused": true, "pkg": "com.example.app", "b": []int{0, 0, 2400, 1080},
			"nodes": []any{
				map[string]any{"d": 0, "b": []int{0, 0, 2400, 1080}, "c": "android.widget.FrameLayout", "f": 4098},
				map[string]any{"d": 1, "b": []int{1631, 0, 2131, 258}, "c": "android.widget.Button", "t": "Play", "f": 4099},
			}}}}
	})
	runSteps(t, d, "- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 2300 || num(t, tap, "y") != 980 {
		t.Errorf("tapped at %v, %v; want 2300, 980", tap["x"], tap["y"])
	}
}

func TestAnAppWindowPastTheDisplayEdgeIsNotATurn(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	turn(1300, 2400)
	a.on("info", func(map[string]any) map[string]any { return map[string]any{"w": 1080, "h": 2400, "sdk": 34} })
	start := time.Now()
	s, err := d.Screen(ctxT(t))
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); s.Width != 1080 || took >= turnAnimation {
		t.Errorf("width %d after %s, want 1080 without the wait for a turn", s.Width, took)
	}
}

func TestStepsGoOnWhenTheSizeCannotBeRead(t *testing.T) {
	a, _ := turningAgent(t)
	d := newDriver(t, a)
	a.on("info", func(map[string]any) map[string]any { return map[string]any{"err": "no display"} })
	runSteps(t, d, "- launchApp\n- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 980 || num(t, tap, "y") != 2300 {
		t.Errorf("text tap at %v, %v; want 980, 2300", tap["x"], tap["y"])
	}
	runSteps(t, d, "- tapOn: {point: '50%,50%'}\n")
	if tap := a.last("tap"); num(t, tap, "x") != 540 || num(t, tap, "y") != 1200 {
		t.Errorf("percent tap at %v, %v; want 540, 1200", tap["x"], tap["y"])
	}
}

func TestTapAfterTheDisplayTurnsBackToPortrait(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	turn(2400, 1080)
	runSteps(t, d, "- tapOn: Play\n")
	turn(1080, 2400)
	runSteps(t, d, "- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 980 || num(t, tap, "y") != 2300 {
		t.Errorf("tapped at %v, %v; want 980, 2300", tap["x"], tap["y"])
	}
}

func TestPercentTapWaitsForATurnThatStartsAfterTheLaunchedAppSettled(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	opened := time.AfterFunc(280*time.Millisecond, func() { turn(2400, 1080) })
	defer opened.Stop()
	runSteps(t, d, "- launchApp\n- tapOn: {point: '85%,50%'}\n")
	if tap := a.last("tap"); num(t, tap, "x") != 2040 || num(t, tap, "y") != 540 {
		t.Errorf("tapped at %v, %v; want 2040, 540", tap["x"], tap["y"])
	}
}

func TestAButtonThatIsShorterOnceTheDisplayTurnedIsNotCutOff(t *testing.T) {
	a, turn := turningAgent(t)
	d := newDriver(t, a)
	reads := 0
	button := func(w, h int, b []int) map[string]any {
		return map[string]any{"seq": 0, "windows": []any{map[string]any{
			"id": 7, "type": 1, "active": true, "focused": true, "pkg": "com.example.app", "b": []int{0, 0, w, h},
			"nodes": []any{
				map[string]any{"d": 0, "b": []int{0, 0, w, h}, "c": "android.widget.FrameLayout", "f": 4098},
				map[string]any{"d": 1, "b": b, "c": "android.widget.Button", "t": "Play", "f": 4099},
			}}}}
	}
	turn(2400, 1080)
	a.on("tree", func(map[string]any) map[string]any {
		if reads++; reads == 1 {
			return button(1080, 2400, []int{341, 1837, 635, 2230})
		}
		return button(2400, 1080, []int{1850, 390, 2250, 690})
	})
	start := time.Now()
	runSteps(t, d, "- tapOn: Play\n")
	if tap := a.last("tap"); num(t, tap, "x") != 2050 || num(t, tap, "y") != 540 {
		t.Errorf("tapped at %v, %v; want 2050, 540", tap["x"], tap["y"])
	}
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Errorf("the tap took %s: it waited for a button that was already at rest", took)
	}
}

func runSteps(t *testing.T, d *Driver, steps string) {
	t.Helper()
	fl, err := flow.ParseBytes(filepath.Join(t.TempDir(), "flow.yaml"), []byte("appId: com.example.app\n---\n"+steps))
	if err != nil {
		t.Fatal(err)
	}
	if res := engine.New(d, engine.Options{LookupTimeout: 500 * time.Millisecond}).RunFlow(ctxT(t), fl); res.Err != nil {
		t.Fatal(res.Err)
	}
}
