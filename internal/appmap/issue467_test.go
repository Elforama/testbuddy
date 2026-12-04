package appmap

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/look"
)

type cancelAfterTap struct {
	*fakeApp
	tap    string
	at     int
	seen   int
	cancel context.CancelFunc
}

func (d *cancelAfterTap) Run(ctx context.Context, steps []string) error {
	err := d.fakeApp.Run(ctx, steps)
	if strings.Contains(steps[len(steps)-1], d.tap) {
		d.seen++
		if d.seen == d.at && d.cancel != nil {
			d.cancel()
		}
	}
	return err
}

type cancelAtCall struct {
	*fakeApp
	at     int
	during bool
	calls  int
	cancel context.CancelFunc
}

func (d *cancelAtCall) tick(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d.calls++
	if d.calls != d.at || d.cancel == nil {
		return nil
	}
	d.cancel()
	if d.during {
		return ctx.Err()
	}
	return nil
}

func (d *cancelAtCall) Run(ctx context.Context, steps []string) error {
	if err := d.tick(ctx); err != nil {
		return err
	}
	return d.fakeApp.Run(ctx, steps)
}

func (d *cancelAtCall) Read(ctx context.Context) (*look.Listing, error) {
	if err := d.tick(ctx); err != nil {
		return nil, err
	}
	return d.fakeApp.Read(ctx)
}

func homeLast(t *testing.T, m *Map) *Screen {
	t.Helper()
	home := screenNamed(t, m, "Shop")
	var rest []*Screen
	for _, s := range m.Screens {
		if s != home {
			rest = append(rest, s)
		}
	}
	m.Screens = append(rest, home)
	return home
}

func noSleep(context.Context, time.Duration) {}

func TestIssue467ACheckCancelledInsideTheLastScreenSaysSo(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	home := homeLast(t, m)
	forward := 0
	for _, e := range m.EdgesFrom(home.ID) {
		if e.Kind != "back" {
			forward++
		}
	}
	if forward < 2 {
		t.Fatalf("home needs two edges, has %d", forward)
	}
	dry := &cancelAfterTap{fakeApp: shop(), tap: "open_settings"}
	NewCrawler(m, dry, checker(m, f).Opt).Check(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dev := &cancelAfterTap{fakeApp: f, tap: "open_settings", at: dry.seen, cancel: cancel}
	rep := NewCrawler(m, dev, checker(m, f).Opt).Check(ctx)
	checked := 0
	for _, l := range rep.Lines {
		if l.From == home.Names.Display {
			checked++
		}
	}
	if checked >= forward {
		t.Fatalf("every edge of the last screen ran; the cancel came too late")
	}
	if rep.Passed() || rep.Stopped == "" || !strings.Contains(rep.Text(), "stopped early") {
		t.Fatalf("checked %d of %d edges of the last screen, yet the report passes (stopped=%q):\n%s", checked, forward, rep.Stopped, rep.Text())
	}
}

func TestIssue467ACheckCancelledAnywhereNeverPasses(t *testing.T) {
	f := shop()
	m, _ := crawl(t, f, Options{Back: true})
	homeLast(t, m)
	dry := &cancelAtCall{fakeApp: shop()}
	if rep := NewCrawler(m, dry, checker(m, f).Opt).Check(context.Background()); !rep.Passed() {
		t.Fatalf("the uncancelled check fails:\n%s", rep.Text())
	}
	if dry.calls < 4 {
		t.Fatalf("the check made only %d device calls", dry.calls)
	}
	failures := 0
	for _, during := range []bool{false, true} {
		for at := 0; at < dry.calls; at++ {
			ctx, cancel := context.WithCancel(context.Background())
			if at == 0 {
				cancel()
			}
			dev := &cancelAtCall{fakeApp: shop(), at: at, during: during, cancel: cancel}
			rep := NewCrawler(m, dev, checker(m, f).Opt).Check(ctx)
			cancel()
			if rep.Changed+rep.Failed+rep.Unreachable > 0 || strings.Contains(rep.Text(), "context canceled") {
				failures++
				if failures <= 3 {
					t.Errorf("cancelled at device call %d of %d (during=%v), the cancel is reported as a fault of the app:\n%s", at, dry.calls, during, rep.Text())
				}
				continue
			}
			if rep.Passed() || rep.Stopped != "stopped" {
				failures++
				if failures <= 3 {
					t.Errorf("cancelled at device call %d of %d (during=%v), yet the report does not say it stopped (passed=%v stopped=%q):\n%s", at, dry.calls, during, rep.Passed(), rep.Stopped, rep.Text())
				}
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d of %d cancelled checks blamed the app or did not say they stopped", failures, 2*dry.calls)
	}
}

func TestIssue467ACrawlCancelledAnywhereSaysItStopped(t *testing.T) {
	dry := &cancelAtCall{fakeApp: shop()}
	full := New(fakePkg, "android", []string{"launchApp"})
	c := NewCrawler(full, dry, Options{Back: true, Sleep: noSleep})
	if err := c.Crawl(context.Background()); err != nil || c.Stopped() != "" {
		t.Fatalf("the uncancelled crawl: err=%v stopped=%q", err, c.Stopped())
	}
	failures := 0
	for _, during := range []bool{false, true} {
		for at := 0; at < dry.calls; at++ {
			ctx, cancel := context.WithCancel(context.Background())
			if at == 0 {
				cancel()
			}
			dev := &cancelAtCall{fakeApp: shop(), at: at, during: during, cancel: cancel}
			m := New(fakePkg, "android", []string{"launchApp"})
			c := NewCrawler(m, dev, Options{Back: true, Sleep: noSleep})
			err := c.Crawl(ctx)
			cancel()
			if err == nil && c.Stopped() != "stopped" {
				failures++
				if failures <= 3 {
					t.Errorf("crawl cancelled at device call %d of %d (during=%v) reads as finished (stopped=%q): %d of %d screens", at, dry.calls, during, c.Stopped(), len(m.Screens), len(full.Screens))
				}
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d of %d cancelled crawls did not say they stopped", failures, 2*dry.calls)
	}
}
