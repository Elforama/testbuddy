package engine

import (
	"context"
	"time"

	"github.com/elforama/testbuddy/internal/ui"
)

const (
	turnWithin = 2 * time.Second
	launchTurn = 500 * time.Millisecond
)

type displayMeasurer interface {
	DisplaySize(ctx context.Context) (w, h int)
}

func (r *Runner) displaySize(ctx context.Context) (int, int) {
	m, ok := r.Drv.(displayMeasurer)
	if !ok {
		return r.Drv.Size()
	}
	if time.Since(r.launchedAt) < turnWithin {
		t := time.Now()
		select {
		case <-ctx.Done():
		case <-time.After(launchTurn - time.Since(r.launchedAt)):
		}
		r.Drv.WaitSettled(ctx, turnWithin-time.Since(r.launchedAt))
		r.traceWait(t, "for the launched app to settle")
	}
	return m.DisplaySize(ctx)
}

func (r *Runner) turnedSinceRead(ctx context.Context, s *ui.Screen) bool {
	m, ok := r.Drv.(displayMeasurer)
	if !ok || time.Since(r.lastInteraction) >= turnWithin {
		return false
	}
	w, h := m.DisplaySize(ctx)
	return w != s.Width || h != s.Height
}

func displayTurned(a, b *ui.Screen) bool { return a.Width != b.Width || a.Height != b.Height }
