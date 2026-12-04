package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

var errAlreadyRunning = errors.New("a tb daemon is already running")

const serveLockPoll = 10 * time.Millisecond

func serveLockPath() string { return filepath.Join(Dir(), "daemon.lock") }

type serveLock struct{ f *os.File }

func (l *serveLock) release() {
	unlockFile(l.f)
	l.f.Close()
}

func serveLockHeld() bool {
	f, err := os.OpenFile(serveLockPath(), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	held, err := lockFile(f)
	if err == nil && !held {
		unlockFile(f)
	}
	return held
}

func acquireServeLock(stop <-chan struct{}) (*serveLock, error) {
	f, err := os.OpenFile(serveLockPath(), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(stopWait)
	for {
		held, err := lockFile(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		if !held {
			return &serveLock{f: f}, nil
		}
		if Running() || time.Now().After(deadline) {
			f.Close()
			return nil, errAlreadyRunning
		}
		select {
		case <-stop:
			f.Close()
			return nil, errAlreadyRunning
		case <-time.After(serveLockPoll):
		}
	}
}
