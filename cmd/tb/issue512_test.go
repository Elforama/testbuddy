package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssue512CheckFindsWhatTestRuns(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Login.YAML", "appId: com.app\n---\n- back\n")
	write("data.yaml", "colors:\n  - red\n")
	write(".cache/old.yaml", "appId: com.app\n---\n- notARealCommand: 1\n")
	var code int
	out, _ := capture(t, func() { code = cmdCheck([]string{dir}) })
	want := "ok " + filepath.Join(dir, "Login.YAML") + "\n"
	if code != 0 || out != want {
		t.Fatalf("tb check %s: code %d, out %q; want code 0, out %q", dir, code, out, want)
	}
}

func TestIssue512CheckNothingIsBadInput(t *testing.T) {
	empty := t.TempDir()
	cases := map[string][]string{
		"no arguments":     {"--lint"},
		"empty folder":     {"--lint", empty},
		"misspelled path":  {"--lint", filepath.Join(empty, "flwos")},
		"empty, with json": {"--lint", "--json", empty},
	}
	for name, argv := range cases {
		var code int
		_, errOut := capture(t, func() { code = cmdCheck(argv) })
		if code != 2 || strings.TrimSpace(errOut) == "" {
			t.Errorf("%s: code %d, stderr %q; want code 2 and a message", name, code, errOut)
		}
	}
}
