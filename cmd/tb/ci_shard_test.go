package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func shardRun(t *testing.T, dir string, shard string) (int, []string, string) {
	t.Helper()
	var code int
	out, errOut := capture(t, func() {
		code = cmdTest([]string{dir, "-p", "android", "--json", "--shard", shard,
			"--debug-output", filepath.Join(t.TempDir(), "debug")})
	})
	var got struct {
		Flows []struct {
			Name string `json:"name"`
		} `json:"flows"`
	}
	if code != 2 {
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("shard %s: %v\nstdout: %s\nstderr: %s", shard, err, out, errOut)
		}
	}
	var names []string
	for _, f := range got.Flows {
		names = append(names, f.Name)
	}
	return code, names, errOut
}

func TestCmdTestShardRunsOnlyThisMachinesSlice(t *testing.T) {
	withFakePhone(t)
	startFakeDaemon(t)
	dir := t.TempDir()
	for _, n := range []string{"One", "Two", "Three"} {
		writeFlow(t, dir, strings.ToLower(n)+".yaml",
			strings.Replace(passingFlow, "name: Go to details and back", "name: "+n, 1))
	}
	want := map[string][]string{"1/2": {"One", "Two"}, "2/2": {"Three"}}
	for shard, names := range want {
		code, got, errOut := shardRun(t, dir, shard)
		if code != 0 || !reflect.DeepEqual(got, names) {
			t.Errorf("--shard %s: exit %d, ran %v; want 0 and %v\nstderr: %s", shard, code, got, names, errOut)
		}
	}
}

func TestCmdTestShardWithNoFlowsPasses(t *testing.T) {
	withFakePhone(t)
	startFakeDaemon(t)
	dir := t.TempDir()
	writeFlow(t, dir, "only.yaml", passingFlow)
	code, got, errOut := shardRun(t, dir, "2/2")
	if code != 0 || len(got) != 0 || !strings.Contains(errOut, "shard 2/2 got no flows") {
		t.Errorf("exit %d, ran %v, stderr %q; want 0, none, and a note", code, got, errOut)
	}
}

func TestCmdTestEmptyShardStillWritesItsReportAndAnEmptyList(t *testing.T) {
	dir := t.TempDir()
	writeFlow(t, dir, "only.yaml", passingFlow)
	report := filepath.Join(t.TempDir(), "report.xml")
	var code int
	out, errOut := capture(t, func() {
		code = cmdTest([]string{dir, "-p", "android", "--shard", "2/2", "--json", "--format", "junit", "--output", report})
	})
	if code != 0 || !strings.Contains(out, `"flows": []`) {
		t.Errorf("exit %d, stdout %q; want 0 and an empty flows list\nstderr: %s", code, out, errOut)
	}
	data, err := os.ReadFile(report)
	if err != nil || !strings.Contains(string(data), `tests="0"`) {
		t.Errorf("junit report: %v\n%s", err, data)
	}
}

func TestCmdTestEmptyShardStillChecksTheOtherOptions(t *testing.T) {
	dir := t.TempDir()
	writeFlow(t, dir, "only.yaml", passingFlow)
	for _, extra := range [][]string{{"--annotate"}, {"--wait-for-device", "soon"}} {
		var code int
		_, errOut := capture(t, func() {
			code = cmdTest(append([]string{dir, "-p", "android", "--shard", "2/2"}, extra...))
		})
		if code != 2 {
			t.Errorf("%v on an empty share: exit %d, stderr %q; want 2", extra, code, errOut)
		}
	}
}

func TestCmdTestShardRejectsBadValues(t *testing.T) {
	dir := t.TempDir()
	writeFlow(t, dir, "only.yaml", passingFlow)
	for _, v := range []string{"", "3", "0/2", "3/2", "a/b", "1/0", "1/2/3"} {
		var code int
		_, errOut := capture(t, func() { code = cmdTest([]string{dir, "-p", "android", "--shard", v}) })
		if code != 2 || !strings.HasPrefix(errOut, "--shard: ") {
			t.Errorf("--shard %s: exit %d, stderr %q; want 2 and a --shard error", v, code, errOut)
		}
	}
}
