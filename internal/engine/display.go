package engine

import (
	"context"
	"time"

	"github.com/elforama/testbuddy/internal/ui"
)

const launchTurn = 2 * time.Second

type displayMeasurer interface {
	DisplaySize(ctx context.Context) (w, h int)
}

func (r *Runner) displaySize(ctx context.Context) (int, int) {
	m, ok := r.Drv.(displayMeasurer)
	if !ok {
		return r.Drv.Size()
	}
	if left := launchTurn - time.Since(r.launchedAt); left > 0 {
		t := time.Now()
		r.Drv.WaitSettled(ctx, left)
		r.traceWait(t, "for the launched app to settle")
	}
	return m.DisplaySize(ctx)
}

func (r *Runner) turnedAfterLaunch(ctx context.Context, s *ui.Screen) bool {
	m, ok := r.Drv.(displayMeasurer)
	if !ok || time.Since(r.launchedAt) >= launchTurn {
		return false
	}
	w, h := m.DisplaySize(ctx)
	return w != s.Width || h != s.Height
}
