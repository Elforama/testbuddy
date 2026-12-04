package flow

import (
	"reflect"
	"testing"
)

func TestIssue460HooksBeforeDevicesParse(t *testing.T) {
	src := `appId: com.app
onFlowStart:
  - alice: [{inputText: x}]
  - parallel:
      alice: back
      bob: back
onFlowComplete:
  - bob: [{inputText: done}]
devices:
  alice: android
  bob: android
---
- bob: [{inputText: y}]
`
	f := mustParse(t, src)
	c := f.Config
	if len(c.Devices) != 2 {
		t.Fatalf("devices: %+v", c.Devices)
	}
	if got := names(c.OnFlowStart); !reflect.DeepEqual(got, []string{"on", "parallel"}) {
		t.Fatalf("onFlowStart: %v", got)
	}
	if s := c.OnFlowStart[0]; s.On != "alice" || s.Line != 3 || s.Commands[0].Name != "inputText" {
		t.Errorf("onFlowStart role block: %+v", s)
	}
	if p := c.OnFlowStart[1]; !reflect.DeepEqual(p.ParallelOrder, []string{"alice", "bob"}) {
		t.Errorf("onFlowStart parallel: %+v", p)
	}
	if e := c.OnFlowComplete; len(e) != 1 || e[0].On != "bob" || e[0].Line != 8 {
		t.Errorf("onFlowComplete role block: %+v", e)
	}

	devicesFirst := mustParse(t, `appId: com.app
devices:
  alice: android
  bob: android
onFlowStart:
  - alice: [{inputText: x}]
  - parallel:
      alice: back
      bob: back
onFlowComplete:
  - bob: [{inputText: done}]
---
- bob: [{inputText: y}]
`).Config
	if !reflect.DeepEqual(names(devicesFirst.OnFlowStart), names(c.OnFlowStart)) || !reflect.DeepEqual(names(devicesFirst.OnFlowComplete), names(c.OnFlowComplete)) {
		t.Errorf("key order changed the hooks: %v %v", names(devicesFirst.OnFlowStart), names(c.OnFlowStart))
	}
}

func TestIssue460HookErrorsBeforeDevices(t *testing.T) {
	runErrCases(t, "", []errCase{
		{"bad inner command", "onFlowStart:\n  - alice:\n      - back\n      - tapOnn: X\ndevices:\n  alice: ios\n---\n- back\n", "Did you mean tapOn", 4},
		{"undeclared role", "onFlowComplete:\n  - carol: [back]\ndevices:\n  alice: ios\n---\n- back\n", `Invalid Command: "carol"`, 2},
		{"parallel with unknown role", "onFlowStart:\n  - parallel:\n      carol: back\ndevices:\n  alice: ios\n---\n- back\n", `unknown device role "carol"`, 3},
		{"role block without devices", "appId: com.app\nonFlowStart:\n  - alice: [back]\n---\n- back\n", `Invalid Command: "alice"`, 3},
		{"parallel without devices", "appId: com.app\nonFlowStart:\n  - parallel: {alice: back}\n---\n- back\n", "parallel is only for multi-device flows", 3},
		{"bad devices after hook", "onFlowStart:\n  - back\ndevices: [alice]\n---\n- back\n", "devices must map role names", 3},
	})
}
