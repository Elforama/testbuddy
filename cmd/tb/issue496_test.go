package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssue496UnknownFormatIsRejected(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("appId: x\n---\n- launchApp\n"), 0o644)
	for _, tc := range []struct {
		format string
		code   int
	}{{"xml", 2}, {"json", 2}, {"junit", 0}} {
		t.Run(tc.format, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "report.out")
			var code int
			_, errOut := capture(t, func() {
				code = cmdTest([]string{dir, "-p", "android", "--shard", "2/2", "--format", tc.format, "--output", out})
			})
			if code != tc.code {
				t.Fatalf("--format %s: exit %d, want %d; stderr %q", tc.format, code, tc.code, errOut)
			}
			_, statErr := os.Stat(out)
			if tc.code == 2 {
				if !strings.Contains(errOut, "--format") || !strings.Contains(errOut, "junit, html, html-detailed, noop") {
					t.Errorf("--format %s: stderr %q does not name the valid formats", tc.format, errOut)
				}
				if statErr == nil {
					t.Errorf("--format %s: a report was written", tc.format)
				}
			} else if statErr != nil {
				t.Errorf("--format %s: no report: %v", tc.format, statErr)
			}
		})
	}
}
