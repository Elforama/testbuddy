package orchestrate

import (
	"reflect"
	"testing"

	"github.com/elforama/testbuddy/internal/engine"
)

func TestIssue459TopLevelSetClipboardReachesEveryRole(t *testing.T) {
	for i := 0; i < 20; i++ {
		a, b, drivers := pair()
		res := runMulti(t, twoRoles+"- setClipboard: copied\n- alice: [pasteText]\n- bob: [pasteText]\n", drivers)
		if res.Status != engine.Passed {
			t.Fatalf("run %d: %v", i, res.Err)
		}
		if !reflect.DeepEqual(a.Typed(), []string{"copied"}) || !reflect.DeepEqual(b.Typed(), []string{"copied"}) {
			t.Fatalf("run %d: alice pasted %q, bob pasted %q", i, a.Typed(), b.Typed())
		}
	}
}

func TestIssue459TopLevelScriptSeesOnlySharedEnv(t *testing.T) {
	for i := 0; i < 20; i++ {
		a, _, drivers := pair()
		res := runMulti(t, `appId: com.app
env:
  GREETING: hi
devices:
  alice: { platform: android, env: { USER: alice@x } }
  bob: { platform: android, env: { USER: bob@x } }
---
- evalScript: ${output.seen = [typeof TB_ROLE, typeof USER, GREETING].join('/')}
- alice: [{inputText: "${output.seen}"}]
`, drivers)
		if res.Status != engine.Passed {
			t.Fatalf("run %d: %v", i, res.Err)
		}
		if got := a.Typed(); !reflect.DeepEqual(got, []string{"undefined/undefined/hi"}) {
			t.Fatalf("run %d: top-level script saw TB_ROLE/USER/GREETING as %q", i, got)
		}
	}
}
