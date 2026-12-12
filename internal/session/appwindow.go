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

func appWindowQuiet() time.Duration {
	if ci.On() {
		return 2 * time.Second
	}
	return time.Second
}

func screenShown(s *ui.Screen) bool {
	if s == nil {
		return false
	}
	for _, w := range s.Windows {
		if len(w.Nodes) > 1 && (w.Type == "app" || coversHalf(s, w.Bounds)) {
			return true
		}
	}
	return false
}

func coversHalf(s *ui.Screen, b ui.Rect) bool {
	if s.Width <= 0 || s.Height <= 0 {
		return true
	}
	w := min(b.R, s.Width) - max(b.L, 0)
	h := min(b.B, s.Height) - max(b.T, 0)
	return w > 0 && h > 0 && 2*w*h >= s.Width*s.Height
}

func betweenWindows(s *ui.Screen) bool {
	return s != nil && len(s.Windows) > 0 && !screenShown(s)
}

func windowsSwitching(before *look.Listing, now *ui.Screen) bool {
	return before != nil && screenShown(before.Screen) && betweenWindows(now)
}

func readWithAppWindow(ctx context.Context, d *Dev, before *look.Listing) (*ui.Screen, error) {
	scr, err := readNow(ctx, d)
	if err != nil || !windowsSwitching(before, scr) {
		return scr, err
	}
	deadline := time.Now().Add(appWindowWait())
	for betweenWindows(scr) {
		left := time.Until(deadline)
		if left <= 0 || ctx.Err() != nil {
			break
		}
		quiet := min(appWindowQuiet(), left)
		res, err := d.Drv.Settle(ctx, scr.Seq, int(quiet.Milliseconds()), left)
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
