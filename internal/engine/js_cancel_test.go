package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/flow"
)

func TestIssue462CancelStopsHangingHTTPInFlowEnv(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	src := "appId: app\nenv:\n  TOKEN: ${http.get('" + srv.URL + "/token').body}\n---\n- assertVisible: Home\n"
	fl, err := flow.ParseBytes(filepath.Join(t.TempDir(), "flow.yaml"), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	done := make(chan FlowResult, 1)
	f := &fakeDriver{screen: static(btn("Home", "", 100))}
	go func() { done <- New(f, quick).RunFlow(ctx, fl) }()
	select {
	case res := <-done:
		if res.Status != Failed {
			t.Fatalf("status %s, want failed", res.Status)
		}
		if !errors.Is(res.Err, context.Canceled) {
			t.Fatalf("err %v, want the run's cancellation", res.Err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RunFlow still running 2s after cancel: the flow env's http call ignored the run's context")
	}
}
