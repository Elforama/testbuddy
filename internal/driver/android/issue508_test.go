package android

import (
	"testing"

	"github.com/elforama/testbuddy/internal/driver"
	"github.com/elforama/testbuddy/internal/flow"
)

func TestIssue508TVInputKeysThatFlowsAcceptPressOnAndroid(t *testing.T) {
	var sent []any
	a := newFakeAgent(t)
	a.on("key", func(p map[string]any) map[string]any {
		sent = append(sent, p["code"])
		return map[string]any{"result": "settled"}
	})
	d := newDriver(t, a)
	want := map[string]float64{"TV Input": 178, "TV Input HDMI 1": 243, "TV Input HDMI 2": 244, "TV Input HDMI 3": 245}
	for _, k := range []string{"TV Input", "TV Input HDMI 1", "TV Input HDMI 2", "TV Input HDMI 3"} {
		if _, err := flow.ParseBytes("f.yaml", []byte("appId: com.example\n---\n- pressKey: "+k+"\n")); err != nil {
			t.Fatalf("flow with pressKey %q does not parse: %v", k, err)
		}
		sent = nil
		if _, err := d.PressKey(ctxT(t), k, driver.ActionOpts{}); err != nil {
			t.Errorf("pressKey %q passes flow validation but the Android driver says: %v", k, err)
			continue
		}
		if len(sent) != 1 || sent[0] != want[k] {
			t.Errorf("pressKey %q sent codes %v, want %v", k, sent, want[k])
		}
	}
}
