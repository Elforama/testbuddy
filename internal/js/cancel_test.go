package js

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func cancelSoon(d time.Duration) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(d, cancel)
	return ctx
}

func evalWithin(t *testing.T, e *Engine, src string, sc *Scope, limit time.Duration) error {
	t.Helper()
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := e.Eval(src, sc)
		done <- err
	}()
	select {
	case err := <-done:
		if el := time.Since(start); el > limit {
			t.Fatalf("Eval returned after %s, want under %s: the cancelled context was ignored", el.Round(100*time.Millisecond), limit)
		}
		return err
	case <-time.After(limit + 2*time.Second):
		e.rt.Interrupt("test gave up")
		t.Fatalf("Eval still running %s after the context was cancelled", limit+2*time.Second)
		return nil
	}
}

func wantCancelled(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("Eval succeeded although the run was cancelled")
	}
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("error %q does not say the run was cancelled", err)
	}
}

func wantLockReleased(t *testing.T, e *Engine) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		v, _ := e.Eval("1+1", nil)
		got <- Display(v)
	}()
	select {
	case v := <-got:
		if v != "2" {
			t.Fatalf("next Eval gave %q", v)
		}
	case <-time.After(time.Second):
		t.Fatal("the JS engine lock was still held after the cancelled Eval")
	}
}

func TestIssue462CancelEndsPendingTimer(t *testing.T) {
	e := New("android")
	err := evalWithin(t, e, "setTimeout(function(){}, 3000)", &Scope{Ctx: cancelSoon(100 * time.Millisecond)}, time.Second)
	wantCancelled(t, err)
	wantLockReleased(t, e)
}

func TestIssue462CancelEndsInFlightHTTP(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	e := New("android")
	err := evalWithin(t, e, "http.get('"+srv.URL+"/hang')", &Scope{Ctx: cancelSoon(100 * time.Millisecond)}, time.Second)
	wantCancelled(t, err)
	wantLockReleased(t, e)
}

func TestIssue462CancelInterruptsBusyLoop(t *testing.T) {
	e := New("android")
	err := evalWithin(t, e, "while (true) {}", &Scope{Ctx: cancelSoon(100 * time.Millisecond)}, time.Second)
	wantCancelled(t, err)
	wantLockReleased(t, e)
}

func TestIssue462AlreadyCancelledContextRunsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := New("android")
	_, err := e.Eval("output.ran = true", &Scope{Ctx: ctx})
	wantCancelled(t, err)
	if _, ran := e.Output()["ran"]; ran {
		t.Fatal("the script ran although the run was already cancelled")
	}
}

func TestIssue462LiveContextKeepsTimers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := New("android")
	start := time.Now()
	_, err := e.Eval("setTimeout(function(){ output.fired = true }, 150)", &Scope{Ctx: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el < 150*time.Millisecond {
		t.Fatalf("timer fired after %s, before its 150ms delay", el)
	}
	if e.Output()["fired"] != true {
		t.Fatal("timer did not fire")
	}
}
