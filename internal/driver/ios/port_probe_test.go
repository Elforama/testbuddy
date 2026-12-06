package ios

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
)

func TestIssue567ReleaseDeviceSkipsRefusedPortsAtOnce(t *testing.T) {
	port := freePorts(t, portTries)
	udid := udidFor(t, port)
	start := time.Now()
	if err := ReleaseDevice(context.Background(), udid); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("ReleaseDevice with no runner listening took %v probing %d refused ports, want well under 1s", took, portTries)
	}
}

func TestIssue569ConnectStartsRunnerWithoutWaitingOnARefusedPort(t *testing.T) {
	ts := stubTools(t)
	port := freePorts(t, 1)
	udid := udidFor(t, port)
	ts.hide()
	start := time.Now()
	_, err := Open(ctxT(t), device.Info{Platform: device.IOS, Serial: udid})
	took := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "starting xcodebuild") {
		t.Fatalf("err = %v", err)
	}
	if took > 250*time.Millisecond {
		t.Errorf("Open took %v before trying to start the runner, want under 250ms with the preferred port refusing", took)
	}
}
