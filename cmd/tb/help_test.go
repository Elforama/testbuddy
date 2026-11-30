package main

import (
	"regexp"
	"strings"
	"testing"
)

func usageCommands() []string {
	seen := map[string]bool{}
	var cmds []string
	for _, m := range regexp.MustCompile(`(?m)^  tb ([a-z][a-z0-9-]*)`).FindAllStringSubmatch(usage, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			cmds = append(cmds, m[1])
		}
	}
	return cmds
}

func TestEveryCommandPrintsHelp(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	cmds := usageCommands()
	if len(cmds) < 25 {
		t.Fatalf("found only %d commands in the usage: %v", len(cmds), cmds)
	}
	for _, cmd := range cmds {
		for _, flag := range []string{"-h", "--help"} {
			var code int
			var out, errOut string
			withStdin(t, "", func() { out, errOut = capture(t, func() { code = run([]string{cmd, flag}) }) })
			if code != 0 || !strings.Contains(out, "tb "+cmd) {
				t.Errorf("tb %s %s: exit %d, want 0 and its usage\nstdout: %.200s\nstderr: %.200s", cmd, flag, code, out, errOut)
			}
		}
	}
}

func TestHelpFlagAfterOtherArguments(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	var code int
	out, _ := capture(t, func() { code = run([]string{"look", "-d", "alice", "--help"}) })
	if code != 0 || !strings.Contains(out, "tb look") {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestHelpColumnsLineUp(t *testing.T) {
	descStart := regexp.MustCompile(`\S {2,}(\S)`)
	for i, line := range strings.Split(usage, "\n") {
		switch {
		case strings.HasPrefix(line, "  tb "):
			if m := descStart.FindStringSubmatchIndex(line); m != nil && m[2] != helpColumn {
				t.Errorf("usage line %d: description at column %d, want %d (or on the next line):\n%s", i+1, m[2], helpColumn, line)
			}
		case strings.HasPrefix(line, "   ") && strings.TrimSpace(line) != "":
			if n := len(line) - len(strings.TrimLeft(line, " ")); n != helpColumn {
				t.Errorf("usage line %d: continuation at column %d, want %d:\n%s", i+1, n, helpColumn, line)
			}
		}
	}
}

func dispatchedCommands(t *testing.T) []string {
	t.Helper()
	src := readFile(t, "main.go")
	i := strings.Index(src, "func run(argv []string) int {")
	j := strings.Index(src[i:], "\n}\n")
	if i < 0 || j < 0 {
		t.Fatal("run not found in main.go")
	}
	var cmds []string
	for _, m := range regexp.MustCompile(`(?m)^\tcase ((?:"[^"]+"(?:, )?)+):`).FindAllStringSubmatch(src[i:i+j], -1) {
		for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
			if !strings.HasPrefix(q[1], "-") && q[1] != "help" {
				cmds = append(cmds, q[1])
			}
		}
	}
	return cmds
}

func TestEveryCommandNameAndAliasAnswersHelp(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	cmds := dispatchedCommands(t)
	if len(cmds) < 30 {
		t.Fatalf("found only %d command names in run: %v", len(cmds), cmds)
	}
	for _, cmd := range cmds {
		var code int
		var out string
		withStdin(t, "", func() { out, _ = capture(t, func() { code = run([]string{cmd, "-h"}) }) })
		if code != 0 || !strings.Contains(out, "tb ") {
			t.Errorf("tb %s -h: exit %d, want 0 and its usage\n%.200s", cmd, code, out)
		}
	}
}

func TestAliasesGetTheFullUsage(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	for alias, want := range map[string]string{"check-syntax": "tb check", "accessibility": "tb a11y"} {
		var code int
		out, _ := capture(t, func() { code = run([]string{alias, "-h"}) })
		if code != 0 || strings.Count(out, "\n") < 8 || !strings.Contains(out, want) {
			t.Errorf("tb %s -h: exit %d, want the full usage of %s:\n%s", alias, code, want, out)
		}
	}
}

func TestSessionSubcommandHelp(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	for sub, want := range map[string]string{"stop": "tb close", "save": "tb save", "log": "tb log"} {
		var code int
		out, _ := capture(t, func() { code = run([]string{"session", sub, "-h"}) })
		if code != 0 || !strings.Contains(out, want) || strings.Contains(out, "tb open") {
			t.Errorf("tb session %s -h: exit %d, want %s's usage:\n%s", sub, code, want, out)
		}
	}
}
