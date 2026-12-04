package daemon

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestIssue456TwoDaemonsStartedTogetherOnlyOneServes(t *testing.T) {
	home(t)
	var wrongLoss string
	for trial := 0; trial < 200; trial++ {
		a, b := NewServer(time.Hour), NewServer(time.Hour)
		start := make(chan struct{})
		doneA, doneB := make(chan error, 1), make(chan error, 1)
		go func() { <-start; doneA <- a.Serve() }()
		go func() { <-start; doneB <- b.Serve() }()
		close(start)
		var errA, errB error
		returnedA, returnedB := false, false
		select {
		case errA = <-doneA:
			returnedA = true
		case errB = <-doneB:
			returnedB = true
		case <-time.After(300 * time.Millisecond):
		}
		winnerStillReachable := Running()
		a.Stop()
		b.Stop()
		if !returnedA {
			errA = <-doneA
		}
		if !returnedB {
			errB = <-doneB
		}
		if !returnedA && !returnedB {
			t.Fatalf("trial %d: two daemons started together both served (neither failed within 300ms; after Stop: %v, %v)", trial, errA, errB)
		}
		loserErr := errA
		if returnedB {
			loserErr = errB
		}
		if wrongLoss == "" && (loserErr == nil || loserErr.Error() != "a tb daemon is already running") {
			wrongLoss = fmt.Sprintf("trial %d: the daemon that lost returned %v", trial, loserErr)
		}
		if wrongLoss == "" && !winnerStillReachable {
			wrongLoss = fmt.Sprintf("trial %d: the daemon that lost removed the winner's socket", trial)
		}
	}
	if wrongLoss != "" {
		t.Fatal(wrongLoss)
	}
}

func TestIssue456DaemonWaitsForAStoppingDaemonToReleaseTheHome(t *testing.T) {
	home(t)
	held, err := acquireServeLock(make(chan struct{}))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SocketPath(), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewServer(time.Hour)
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("Serve returned while another daemon still held the home: %v", err)
	default:
	}
	if Running() {
		t.Fatal("served while another daemon still held the home")
	}
	held.release()
	deadline := time.Now().Add(wait)
	for !Running() {
		if time.Now().After(deadline) {
			t.Fatal("did not serve after the other daemon released the home")
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.Stop()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v", err)
	}
}

func TestIssue456ConnectReportsABrokenDaemonWithoutWaitingForAStop(t *testing.T) {
	home(t)
	t.Setenv(childEnv, "1")
	defer func(old time.Duration) { spawnStartWait = old }(spawnStartWait)
	spawnStartWait = 200 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		cl, err := Connect()
		if cl != nil {
			cl.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Connect succeeded with a daemon that exits at once")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Connect still waiting 5s after spawning a daemon that exits at once, with no other daemon holding the home")
	}
}

func TestIssue456ConnectWaitsWhileAnotherDaemonHoldsTheHome(t *testing.T) {
	home(t)
	t.Setenv(childEnv, "1")
	defer func(old time.Duration) { spawnStartWait = old }(spawnStartWait)
	spawnStartWait = 100 * time.Millisecond
	held, err := acquireServeLock(make(chan struct{}))
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		cl  *Client
		err error
	}
	done := make(chan result, 1)
	go func() {
		cl, err := Connect()
		done <- result{cl, err}
	}()
	time.Sleep(500 * time.Millisecond)
	select {
	case r := <-done:
		t.Fatalf("Connect gave up while another daemon still held the home: %v", r.err)
	default:
	}
	held.release()
	time.Sleep(100 * time.Millisecond)
	serve(t, nil)
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("Connect = %v", r.err)
		}
		r.cl.Close()
	case <-time.After(wait):
		t.Fatal("Connect did not reach the daemon that took over the home")
	}
}
