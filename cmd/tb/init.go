package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const initUsage = `tb init: offer tb to the coding agents on this machine, then check the setup

  tb init [--dry-run]

For each client it finds on PATH, tb init registers tb's MCP server (tb mcp) with the
client's own command, for every project of this user:

  Claude Code   claude mcp add --scope user tb -- <tb> mcp
  Codex         codex mcp add tb -- <tb> mcp
  Gemini CLI    gemini mcp add --scope user tb <tb> mcp

One line per client: added, skipped (not installed, or it already has tb: an MCP server
named tb, or Claude Code's test-buddy plugin) or failed. Then it writes tb's agent skill
where the agents look for it, as tb skill install does (tb skill -h). <tb> is
the tb on PATH when that is the tb that ran, else the full path of the one that ran; a
temporary build (go run) is refused. It ends with the checks of tb doctor. Other clients: see "Use with AI coding agents" in the README.

  --dry-run   print the commands it would run and the folders it would write, and change nothing

Exit status: 0 ok, 1 a client's command failed or a skill folder could not be written,
2 bad input or a temporary build. tb doctor's status says whether the setup itself is ready.
`

type initEnv struct {
	home     string
	tb       string
	tempDir  string
	lookPath func(string) (string, error)
	run      func(name string, args ...string) (string, error)
	skill    fs.FS
	doctor   doctorEnv
}

type agentClient struct {
	name string
	exe  string
	has  func(home string) string
	add  func(tb string) []string
}

var agentClients = []agentClient{
	{"Claude Code", "claude", claudeHasTB, func(tb string) []string {
		return []string{"mcp", "add", "--scope", "user", "tb", "--", tb, "mcp"}
	}},
	{"Codex", "codex", codexHasTB, func(tb string) []string {
		return []string{"mcp", "add", "tb", "--", tb, "mcp"}
	}},
	{"Gemini CLI", "gemini", geminiHasTB, func(tb string) []string {
		return []string{"mcp", "add", "--scope", "user", "tb", tb, "mcp"}
	}},
}

func jsonHasKey(path string, keys ...string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		return false
	}
	for _, k := range keys {
		m, _ := v.(map[string]any)
		if v = m[k]; v == nil {
			return false
		}
	}
	return true
}

func claudeHasTB(home string) string {
	if jsonHasKey(filepath.Join(home, ".claude.json"), "mcpServers", "tb") {
		return "MCP server tb in ~/.claude.json"
	}
	if claudeHasPlugin(home) {
		return "the test-buddy plugin: the tb CLI and skill"
	}
	return ""
}

func codexHasTB(home string) string {
	b, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "[mcp_servers.tb]" {
			return "MCP server tb in ~/.codex/config.toml"
		}
	}
	return ""
}

func geminiHasTB(home string) string {
	if jsonHasKey(filepath.Join(home, ".gemini", "settings.json"), "mcpServers", "tb") {
		return "MCP server tb in ~/.gemini/settings.json"
	}
	return ""
}

func shellLine(exe string, args []string) string {
	words := []string{exe}
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"'") {
			a = fmt.Sprintf("%q", a)
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func (e initEnv) registeredTB() (string, error) {
	if onPath, err := e.lookPath("tb"); err == nil && sameFile(onPath, e.tb) {
		return onPath, nil
	}
	if rel, err := filepath.Rel(e.tempDir, e.tb); err == nil && filepath.IsLocal(rel) {
		return "", fmt.Errorf("tb init: this tb is a temporary build (%s), which agents could not start later: install tb (README, Install) and run that tb's init", e.tb)
	}
	return e.tb, nil
}

func runInit(e initEnv, dryRun bool, w, errw io.Writer) int {
	tb, err := e.registeredTB()
	if err != nil {
		fmt.Fprintln(errw, err)
		return 2
	}
	code, found := 0, false
	for _, c := range agentClients {
		exe, err := e.lookPath(c.exe)
		if err != nil {
			fmt.Fprintf(w, "skipped %s: not installed (no %s on PATH)\n", c.name, c.exe)
			continue
		}
		found = true
		if how := c.has(e.home); how != "" {
			fmt.Fprintf(w, "skipped %s: already has tb (%s)\n", c.name, how)
			continue
		}
		args := c.add(tb)
		line := shellLine(c.exe, args)
		if dryRun {
			fmt.Fprintf(w, "would run for %s: %s\n", c.name, line)
			continue
		}
		if out, err := e.run(exe, args...); err != nil {
			said := strings.TrimSpace(out)
			if said == "" {
				said = err.Error()
			}
			fmt.Fprintf(w, "failed %s: %s: %s\n", c.name, line, said)
			code = 1
			continue
		}
		fmt.Fprintf(w, "added %s: %s\n", c.name, line)
	}
	if !found {
		fmt.Fprintln(w, "no supported coding agent found: tb agent-guide prints instructions any agent can use")
	}
	code = max(code, installForHome(e.skill, e.home, e.lookPath, dryRun, w))
	if dryRun {
		fmt.Fprintln(w, "dry run: nothing was changed")
	}
	doctor(e.doctor, false, w)
	return code
}

func cmdInit(argv []string) int {
	a, err := parseArgs(argv, flagSpec{[]string{"dry-run"}, boolFlag}, flagSpec{[]string{"help", "h"}, boolFlag})
	if err == nil {
		err = a.noPos()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n\n%s", err, initUsage)
		return 2
	}
	if a.flag("help") {
		fmt.Print(initUsage)
		return 0
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	tb, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	e := initEnv{home: home, tb: resolved(tb), tempDir: resolved(os.TempDir()), lookPath: exec.LookPath,
		run: runCommand, skill: builtInSkill(), doctor: systemDoctorEnv()}
	return runInit(e, a.flag("dry-run"), os.Stdout, os.Stderr)
}

func resolved(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return path
}
