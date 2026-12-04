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
