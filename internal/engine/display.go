package engine

import (
	"context"
	"time"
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
