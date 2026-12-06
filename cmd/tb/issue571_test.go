package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func listerLogs(t *testing.T) (adbLog, xcrunLog string) {
	t.Helper()
	dir := t.TempDir()
	adbLog, xcrunLog = filepath.Join(dir, "adb.log"), filepath.Join(dir, "xcrun.log")
	tool := func(path, log string) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho \"$*\" >> '"+log+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tool(filepath.Join(dir, "sdk", "platform-tools", "adb"), adbLog)
	tool(filepath.Join(dir, "bin", "xcrun"), xcrunLog)
	t.Setenv("ANDROID_HOME", filepath.Join(dir, "sdk"))
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	return adbLog, xcrunLog
}

func ran(log string) bool {
	_, err := os.Stat(log)
	return err == nil
}

func TestIssue571TestListsOnlyThePlatformAsked(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("simctl is listed on macOS only")
	}
	t.Setenv("TB_CI", "1")
	t.Setenv("TB_DEVICE", "")
	flow := writeFlow(t, t.TempDir(), "pass.yaml", passingFlow)
	cases := []struct {
		args             []string
		wantADB, wantSim bool
	}{
		{[]string{"-p", "android"}, true, false},
		{[]string{"-p", "ios"}, false, true},
		{[]string{"-p", "web"}, false, false},
		{nil, true, true},
	}
	for _, c := range cases {
		adbLog, xcrunLog := listerLogs(t)
		capture(t, func() { cmdTest(append([]string{flow, "--debug-output", t.TempDir()}, c.args...)) })
		if ran(adbLog) != c.wantADB || ran(xcrunLog) != c.wantSim {
			t.Errorf("tb test %v: adb ran %v (want %v), simctl ran %v (want %v)", c.args, ran(adbLog), c.wantADB, ran(xcrunLog), c.wantSim)
		}
	}
}
