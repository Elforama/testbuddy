package session

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func openEndCycles(t *testing.T, end func(s *Service, info device.Info)) {
	t.Helper()
	t.Setenv("TB_HOME", t.TempDir())
	s := New()
	s.openDrv = func(context.Context, device.Info) (driver.Driver, error) {
		f := newFake("emulator-5554", "Pixel 7", device.Android)
		f.show(loginScreen()...)
		return f, nil
	}
	info := newFake("emulator-5554", "Pixel 7", device.Android).info
	settle := func() int {
		time.Sleep(100 * time.Millisecond)
		return runtime.NumGoroutine()
	}
	before := settle()
	const cycles = 20
	for range cycles {
		if _, err := s.connect(context.Background(), info, "alice", ""); err != nil {
			t.Fatal(err)
		}
		end(s, info)
	}
	after := settle()
	if after-before >= cycles {
		t.Errorf("%d open/end cycles left %d more goroutines running (%d before, %d after): each ended session's event watcher never stops", cycles, after-before, before, after)
	}
}

func TestIssue507ClosedSessionEndsEventWatcher(t *testing.T) {
	openEndCycles(t, func(s *Service, _ device.Info) {
		r, _ := call(t, s.close, map[string]any{"device": "alice"}, "")
		if !r.OK {
			t.Fatalf("close: %+v", r)
		}
	})
}

func TestIssue507YieldedSessionEndsEventWatcher(t *testing.T) {
	openEndCycles(t, func(s *Service, info device.Info) {
		r, _ := call(t, s.yield, map[string]any{"serial": info.Serial}, "")
		if !r.OK {
			t.Fatalf("yield: %+v", r)
		}
		s.mu.Lock()
		delete(s.dropped, info.Serial)
		s.mu.Unlock()
	})
}
