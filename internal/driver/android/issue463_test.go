package android

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type slidingDeadline struct {
	context.Context
	left time.Duration
}

func (c slidingDeadline) Deadline() (time.Time, bool) { return time.Now().Add(c.left), true }

func TestIssue463StartLinkUnderAMillisecondLeftIsADeadlineError(t *testing.T) {
	a := newFakeAgent(t)
	d := newDriver(t, a)
	for _, left := range []time.Duration{700 * time.Microsecond, 200 * time.Microsecond, time.Nanosecond} {
		a.reset()
		ctx := slidingDeadline{Context: ctxT(t), left: left}
		_, err := d.startLink(ctx, "start -W -a android.intent.action.VIEW -d 'x://'")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s left: err %v, want context.DeadlineExceeded", left, err)
		}
		if sent := a.requests("sh"); len(sent) != 0 {
			t.Errorf("%s left: sent %v to the agent, want nothing", left, sent)
		}
	}
}

func TestIssue463BoundedAMNeverGivesTimeoutAZeroLimit(t *testing.T) {
	for _, wait := range []time.Duration{time.Millisecond, 1500 * time.Microsecond, 1999 * time.Microsecond, 2 * time.Millisecond, 900 * time.Millisecond, 20 * time.Second} {
		cmd := boundedAM(wait, "start -W x")
		if strings.Contains(cmd, "'timeout 0'") || strings.Contains(cmd, "'timeout -") {
			t.Errorf("boundedAM(%s) = %q, gives timeout no limit", wait, cmd)
		}
	}
}
