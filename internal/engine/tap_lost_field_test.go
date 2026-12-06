package engine

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/driver"
	"github.com/elforama/testbuddy/internal/ui"
	"github.com/elforama/testbuddy/internal/wire"
)

type busyAppDriver struct {
	*fakeDriver
	mu       sync.Mutex
	lost     int
	focused  bool
	text     string
	typeErrs int
}

func newBusyAppDriver(lostTaps int) *busyAppDriver {
	d := &busyAppDriver{fakeDriver: &fakeDriver{plat: "ios"}, lost: lostTaps}
	d.screen = func() []*ui.Node {
		d.mu.Lock()
		defer d.mu.Unlock()
		field := &ui.Node{Class: "TextField", ID: "transfer-amount", Bounds: ui.Rect{L: 17, T: 375, R: 385, B: 483},
			Enabled: true, Editable: true, Focused: d.focused, Text: d.text}
		if d.text == "" {
			field.Text, field.ShowingHint = "Amount", true
		}
		return []*ui.Node{btn("To: Savings", "transfer-pick", 114), field}
	}
	d.onTap = func(x, y int) {
		d.mu.Lock()
		if d.lost > 0 {
			d.lost--
			d.mu.Unlock()
			return
		}
		d.focused = true
		d.mu.Unlock()
		d.change(true)
	}
	return d
}

func (d *busyAppDriver) TypeText(ctx context.Context, t string, o driver.ActionOpts) (driver.ActionResult, error) {
	d.mu.Lock()
	if !d.focused {
		d.typeErrs++
		d.mu.Unlock()
		return driver.ActionResult{}, driver.FocusNotTaken(&wire.AgentError{Op: "type", Msg: "expected keyboard focus on transfer-amount, observed none"})
	}
	d.text += t
	d.mu.Unlock()
	d.change(true)
	return driver.ActionResult{Settle: driver.Changed}, nil
}

func TestIssue562LostTapOnFieldIsTappedAgainBeforeTyping(t *testing.T) {
	t.Parallel()
	d := newBusyAppDriver(1)
	mustPass(t, runWith(t, d, Options{LookupTimeout: 3 * time.Second, OptionalTimeout: time.Second}, `
- tapOn:
    id: transfer-amount
- inputText: '25'
- assertVisible:
    id: transfer-amount
    text: '25'
`))
	if n := len(d.taps); n != 2 {
		t.Errorf("%d taps on the field, want 2 (the lost one and one more before typing)", n)
	}
}

func TestIssue562FieldThatNeverTakesFocusStillFails(t *testing.T) {
	t.Parallel()
	d := newBusyAppDriver(100)
	mustFail(t, runWith(t, d, Options{LookupTimeout: 3 * time.Second, OptionalTimeout: time.Second}, `
- tapOn:
    id: transfer-amount
- inputText: '25'
`), "expected keyboard focus on transfer-amount, observed none")
	if d.typeErrs != 2 {
		t.Errorf("typed %d times without focus, want 2 (once, then once more after tapping again)", d.typeErrs)
	}
}
