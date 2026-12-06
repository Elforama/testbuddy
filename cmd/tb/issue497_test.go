package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIssue497OutputParentFolderIsCreated(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("appId: x\n---\n- launchApp\n"), 0o644)
	out := filepath.Join(t.TempDir(), "missing", "dir", "report.xml")
	var code int
	_, errOut := capture(t, func() {
		code = cmdTest([]string{dir, "-p", "android", "--shard", "2/2", "--format", "junit", "--output", out})
	})
	if code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errOut)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("no report at %s: %v; stderr %q", out, err, errOut)
	}
}

func TestIssue497UnwritableReportFailsTheRun(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("appId: x\n---\n- launchApp\n"), 0o644)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	out := filepath.Join(blocker, "report.xml")
	var code int
	_, errOut := capture(t, func() {
		code = cmdTest([]string{dir, "-p", "android", "--shard", "2/2", "--format", "junit", "--output", out})
	})
	if code == 0 {
		t.Fatalf("exit 0 though the report could not be written; stderr %q", errOut)
	}
}
