package session

import (
	"context"
	"time"

	"github.com/elforama/testbuddy/internal/ci"
	"github.com/elforama/testbuddy/internal/driver"
	"github.com/elforama/testbuddy/internal/look"
	"github.com/elforama/testbuddy/internal/ui"
)

func appWindowWait() time.Duration {
	if ci.On() {
		return 6 * time.Second
	}
	return 3 * time.Second
}

func appShown(s *ui.Screen) bool {
	if s == nil {
		return false
	}
	for _, w := range s.Windows {
		if w.Type == "app" && len(w.Nodes) > 1 {
			return true
		}
	}
	return false
}

func appWindowLeft(before *look.Listing, now *ui.Screen) bool {
	if appShown(now) {
		return false
	}
	return before == nil || appShown(before.Screen)
}

func readWithAppWindow(ctx context.Context, d *Dev, before *look.Listing) (*ui.Screen, error) {
	scr, err := readNow(ctx, d)
	if err != nil || !appWindowLeft(before, scr) {
		return scr, err
	}
	deadline := time.Now().Add(appWindowWait())
	for !appShown(scr) {
		left := time.Until(deadline)
		if left <= 0 || ctx.Err() != nil {
			break
		}
		res, err := d.Drv.Settle(ctx, scr.Seq, int(left.Milliseconds()), left+3*time.Second)
		if err != nil || res == driver.NoChange {
			break
		}
		next, err := readNow(ctx, d)
		if err != nil {
			break
		}
		scr = next
	}
	return scr, nil
}
