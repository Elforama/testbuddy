package android

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/device"
)

func TestIssue570SetupRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		onDisk bool
		adb    int
		agent  int
	}{
		{"agent APK on the device", true, 5, 7},
		{"agent APK pushed", false, 7, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TB_NO_A11Y_SERVICE", "")
			forgetAnimations(t)
			a := newFakeAgent(t)
			a.greet(func(n int) map[string]any {
				return map[string]any{"ev": "hello", "version": map[bool]string{true: "old", false: agentVersion()}[n == 1]}
			})
			a.on("animations", func(map[string]any) map[string]any { return nil })
			rules := []stubRule{{match: "forward tcp:0", out: fmt.Sprint(a.port())}}
			if c.onDisk {
				rules = append(rules, stubRule{match: "tb-agent-*.apk", out: remoteAPK() + "\n"})
			}
			s := stubADB(t, rules)
			d, err := Open(ctxT(t), device.Info{Platform: device.Android, Serial: testSerial, Name: "Pixel"})
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if _, err := d.DisableAnimations(ctxT(t)); err != nil {
				t.Fatal(err)
			}
			adb, agent := s.joined(), a.ops()
			if len(adb) != c.adb || len(agent) != c.agent {
				t.Errorf("issue #570: %d adb calls and %d agent calls from Open to animations off, want %d and %d\nadb:\n%s\nagent: %v",
					len(adb), len(agent), c.adb, c.agent, strings.Join(adb, "\n"), agent)
			}
		})
	}
}
