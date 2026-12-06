package android

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type leftoverForward struct {
	ln      net.Listener
	agent   int
	started string
	dead    atomic.Int32
}

func newLeftoverForward(t *testing.T, agentPort int, started string) *leftoverForward {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &leftoverForward{ln: ln, agent: agentPort, started: started}
	go f.serve()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *leftoverForward) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *leftoverForward) serve() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		if _, err := os.Stat(f.started); err != nil {
			f.dead.Add(1)
			c.Close()
			continue
		}
		go f.pipe(c)
	}
}

func (f *leftoverForward) pipe(c net.Conn) {
	defer c.Close()
	up, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", f.agent))
	if err != nil {
		return
	}
	defer up.Close()
	go io.Copy(up, c)
	io.Copy(c, up)
}

func TestIssue568StoppedAgentBehindLeftoverForwardIsNotRetried(t *testing.T) {
	t.Setenv("TB_NO_A11Y_SERVICE", "1")
	a := newFakeAgent(t)
	s := stubADB(t, nil)
	started := filepath.Join(s.dir, "started")
	fwd := newLeftoverForward(t, a.port(), started)
	s.rules([]stubRule{
		{match: "forward --list", out: forwardLine(fwd.port())},
		{match: "shell ls ", out: remoteAPK() + "\n"},
		{match: "nohup app_process", sh: "/usr/bin/touch " + sq(started) + ";"},
	})
	d := s.driver()
	t0 := time.Now()
	if err := d.connect(ctxT(t)); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	took := time.Since(t0)
	if n := fwd.dead.Load(); n != 1 {
		t.Errorf("dialed the stopped agent through the leftover forward %d times (connect took %s), want once", n, took)
	}
	if a.connCount() != 1 {
		t.Errorf("%d connections to the started agent, want 1", a.connCount())
	}
}
