package ios

import (
	"context"
	"testing"
	"time"
)

const dialRetryWindow = 300 * time.Millisecond

func TestIssue567ReleaseDeviceSkipsRefusedPortsAtOnce(t *testing.T) {
	port := freePorts(t, portTries)
	udid := udidFor(t, port)
	start := time.Now()
	if err := ReleaseDevice(context.Background(), udid); err != nil {
		t.Fatal(err)
	}
	limit := time.Duration(portTries) * dialRetryWindow / 2
	if took := time.Since(start); took > limit {
		t.Errorf("ReleaseDevice with no runner listening took %v probing %d refused ports, want under %v", took, portTries, limit)
	}
}

func TestIssue569ProbeOfARefusedPreferredPortReturnsAtOnce(t *testing.T) {
	port := freePorts(t, 1)
	udid := udidFor(t, port)
	start := time.Now()
	c, in := probePort(preferredPort(udid))
	took := time.Since(start)
	if c != nil || in != nil {
		t.Fatalf("refused port answered: %v %+v", c, in)
	}
	if limit := dialRetryWindow * 5 / 6; took > limit {
		t.Errorf("probing the refused preferred port took %v before the runner could start, want under %v", took, limit)
	}
}
