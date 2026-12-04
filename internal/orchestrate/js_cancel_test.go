package orchestrate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/engine"
)

func TestIssue462ParallelFailureInterruptsPendingJSTimer(t *testing.T) {
	a, _, drivers := pair()
	a.launchFails = -1
	f := parseFlow(t, "multi", twoRoles+`- parallel:
    alice: [launchApp]
    bob:
      - evalScript: ${setTimeout(function(){}, 4000)}
`)
	start := time.Now()
	res := RunMulti(context.Background(), f, drivers, baseOpts(t))
	if res.Status != engine.Failed {
		t.Fatal("want failure")
	}
	if !strings.Contains(res.Err.Error(), "Unable to launch app com.app") {
		t.Fatalf("err %v, want alice's launch failure", res.Err)
	}
	if el := time.Since(start); el > 2*time.Second {
		t.Fatalf("RunMulti returned after %s: the cancelled role's pending setTimeout was not interrupted", el.Round(100*time.Millisecond))
	}
}
