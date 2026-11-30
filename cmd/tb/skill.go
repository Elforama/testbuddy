package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/elforama/testbuddy"
)

const skillUsage = `tb skill install: put tb's agent skill where coding agents look for it

  tb skill install [--project] [--dry-run]

Writes the tb skill (SKILL.md and references/, as of this tb's version) to:

  ~/.agents/skills/tb   Codex, Gemini CLI, GitHub Copilot (CLI, VS Code, Visual Studio), Cursor
  ~/.claude/skills/tb   Claude Code, when it is installed and its test-buddy plugin is not
                        (with the plugin, an earlier copy there is removed)

Run it again after updating tb: it replaces the folder with this tb's copy. It replaces only
a folder it wrote (it leaves a .tb-skill file there): a tb folder of your own, or tb's
source folder in a TestBuddy checkout, is left as it is (exit 1), and a link is kept as it is.
tb init runs it too.

  --project   write .agents/skills/tb and .claude/skills/tb under the current folder instead,
              to commit with the project
  --dry-run   print what it would write, and change nothing

Exit status: 0 ok, 1 a folder could not be written, 2 bad input.
`

type skillPlace struct {
	dir, shown, who string
}

type skillEnv struct {
	home     string
	lookPath func(string) (string, error)
	src      fs.FS
}

func builtInSkill() fs.FS {
	src, err := fs.Sub(testbuddy.Skill, ".agents/skills/tb")
	if err != nil {
		panic(err)
	}
	return src
}

func skillPlaces(base, shownBase string, claude bool) []skillPlace {
	place := func(agentDir, who string) skillPlace {
		rel := agentDir + "/skills/tb"
		shown := rel
		if shownBase != "" {
			shown = shownBase + "/" + rel
		}
		return skillPlace{filepath.Join(base, filepath.FromSlash(rel)), shown, who}
	}
	places := []skillPlace{place(".agents", "Codex, Gemini CLI, GitHub Copilot and Cursor")}
	if claude {
		places = append(places, place(".claude", "Claude Code"))
	}
	return places
}

func claudeHasPlugin(home string) bool {
	return jsonHasKey(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), "plugins", "test-buddy@test-buddy")
}

func homeSkillPlaces(home string, lookPath func(string) (string, error)) []skillPlace {
	_, err := lookPath("claude")
	return skillPlaces(home, "~", err == nil && !claudeHasPlugin(home))
}

const skillMarker = ".tb-skill"

func wroteSkill(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, skillMarker))
	return err == nil
}

func isLink(dir string) bool {
	fi, err := os.Lstat(dir)
	return err == nil && fi.Mode()&fs.ModeSymlink != 0
}

func holdsOtherSkill(dir string) bool {
	_, err := os.Lstat(dir)
	return err == nil && !wroteSkill(dir)
}

func dropClaudeCopy(home string, dryRun bool, w io.Writer) int {
	if !claudeHasPlugin(home) {
		return 0
	}
	dir := filepath.Join(home, ".claude", "skills", "tb")
	switch {
	case isLink(dir) || !wroteSkill(dir):
	case dryRun:
		fmt.Fprintln(w, "would remove ~/.claude/skills/tb: Claude Code's test-buddy plugin has the skill")
	default:
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(w, "failed ~/.claude/skills/tb: %v\n", err)
			return 1
		}
		fmt.Fprintln(w, "removed ~/.claude/skills/tb: Claude Code's test-buddy plugin has the skill")
	}
	return 0
}

func installForHome(src fs.FS, home string, lookPath func(string) (string, error), dryRun bool, w io.Writer) int {
	code := dropClaudeCopy(home, dryRun, w)
	return max(code, installSkills(src, homeSkillPlaces(home, lookPath), dryRun, w))
}

func writeSkill(src fs.FS, dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	note := "written by tb skill install (tb " + version + "); tb replaces this folder\n"
	if err := os.WriteFile(filepath.Join(dir, skillMarker), []byte(note), 0o644); err != nil {
		return err
	}
	return os.CopyFS(dir, src)
}

func installSkills(src fs.FS, places []skillPlace, dryRun bool, w io.Writer) int {
	code := 0
	for _, p := range places {
		switch {
		case isLink(p.dir):
			fmt.Fprintf(w, "kept %s: a link, left as it is\n", p.shown)
		case holdsOtherSkill(p.dir):
			fmt.Fprintf(w, "failed %s: tb skill install did not write it (your own copy, or tb's source?), left as it is: remove it to install\n", p.shown)
			code = 1
		case dryRun:
			fmt.Fprintf(w, "would write %s: the tb skill for %s\n", p.shown, p.who)
		default:
			if err := writeSkill(src, p.dir); err != nil {
				fmt.Fprintf(w, "failed %s: %v\n", p.shown, err)
				code = 1
				continue
			}
			fmt.Fprintf(w, "wrote %s: the tb skill for %s\n", p.shown, p.who)
		}
	}
	return code
}

func runSkill(argv []string, e skillEnv, w, errw io.Writer) int {
	if len(argv) > 0 && (argv[0] == "-h" || argv[0] == "--help" || argv[0] == "help") {
		fmt.Fprint(w, skillUsage)
		return 0
	}
	if len(argv) == 0 || argv[0] != "install" {
		fmt.Fprintf(errw, "tb skill: the command is install\n\n%s", skillUsage)
		return 2
	}
	a, err := parseArgs(argv[1:], flagSpec{[]string{"project"}, boolFlag}, flagSpec{[]string{"dry-run"}, boolFlag},
		flagSpec{[]string{"help", "h"}, boolFlag})
	if err == nil {
		err = a.noPos()
	}
	if err != nil {
		fmt.Fprintf(errw, "%v\n\n%s", err, skillUsage)
		return 2
	}
	if a.flag("help") {
		fmt.Fprint(w, skillUsage)
		return 0
	}
	if !a.flag("project") {
		if claudeHasPlugin(e.home) {
			fmt.Fprintln(w, "skipped Claude Code: its test-buddy plugin has the skill")
		}
		return installForHome(e.src, e.home, e.lookPath, a.flag("dry-run"), w)
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(errw, err)
		return 1
	}
	return installSkills(e.src, skillPlaces(dir, "", true), a.flag("dry-run"), w)
}

func cmdSkill(argv []string) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return runSkill(argv, skillEnv{home: home, lookPath: exec.LookPath, src: builtInSkill()}, os.Stdout, os.Stderr)
}
