package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

const slowFailingFlow = `appId: com.example.app
name: Waits for a missing button
---
- launchApp
- extendedWaitUntil: {visible: Checkout, timeout: 1500}
`

func TestIssue499JUnitSuiteTimestampIsRunStart(t *testing.T) {
	withFakePhone(t)
	dir := t.TempDir()
	flow := writeFlow(t, dir, "slow.yaml", slowFailingFlow)
	out := filepath.Join(dir, "report.xml")
	before := time.Now().Truncate(time.Second)
	var code int
	stdout, errOut := capture(t, func() {
		code = cmdTest([]string{flow, "-p", "android", "--format", "junit", "--output", out, "--debug-output", filepath.Join(dir, "debug")})
	})
	after := time.Now()
	if code != 1 {
		t.Fatalf("exit %d, want 1\nstdout: %s\nstderr: %s", code, stdout, errOut)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	report := string(b)
	suite := stampOf(t, regexp.MustCompile(`<testsuite [^>]*timestamp="([^"]+)"`), report)
	flowStart := stampOf(t, regexp.MustCompile(`<testcase [^>]*timestamp="([^"]+)"`), report)
	if suite.Before(before) || suite.After(after) {
		t.Fatalf("suite timestamp %s outside the run %s to %s", suite, before, after)
	}
	if suite.After(flowStart) {
		t.Errorf("suite timestamp %s is after its first flow started at %s; want the time the run started", suite.Format(time.TimeOnly), flowStart.Format(time.TimeOnly))
	}
}

func stampOf(t *testing.T, re *regexp.Regexp, report string) time.Time {
	t.Helper()
	m := re.FindStringSubmatch(report)
	if m == nil {
		t.Fatalf("no match for %s in:\n%s", re, report)
	}
	ts, err := time.ParseInLocation("2006-01-02T15:04:05", m[1], time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}
