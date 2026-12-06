package session

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func TestIssue518ConsoleLogShowsInDoOutput(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	t.Setenv("TB_LOCK_DIR", t.TempDir())
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(loginScreen()...)
	s := New()
	s.openDrv = func(context.Context, device.Info) (driver.Driver, error) { return f, nil }
	if _, err := s.connect(context.Background(), f.info, "", ""); err != nil {
		t.Fatal(err)
	}
	defer s.CloseAll(context.Background())
	resp, _ := call(t, s.do, map[string]any{"commands": "- evalScript: ${console.log(\"hi from 518\")}\n"}, "")
	if !resp.OK || !strings.Contains(resp.Text, "log: hi from 518") {
		t.Errorf("console.log output is missing from tb do's output:\n%s", resp.Text)
	}
	resp, _ = call(t, s.do, map[string]any{"commands": "- evalScript: ${console.log(\"again\")}\n", "json": true}, "")
	var res actionResult
	if err := json.Unmarshal(resp.JSON, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Steps) != 1 || strings.Join(res.Steps[0].Notes, "|") != "log: again" {
		t.Errorf("console.log output is missing from tb do's JSON step: %+v", res.Steps)
	}
}
