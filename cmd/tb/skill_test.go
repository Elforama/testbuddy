package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

var fakeSkill = fstest.MapFS{
	"SKILL.md":          {Data: []byte("---\nname: tb\ndescription: drive apps\n---\n# tb\n")},
	"references/cli.md": {Data: []byte("# CLI\n")},
}

func runSkillInstall(t *testing.T, base string, claude, dryRun bool) (string, int) {
	t.Helper()
	var b bytes.Buffer
	code := installSkills(fakeSkill, skillPlaces(base, "~", claude), dryRun, &b)
	return b.String(), code
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSkillInstallWritesTheSharedFolder(t *testing.T) {
	home := t.TempDir()
	out, code := runSkillInstall(t, home, false, false)
	wantLines(t, out, "wrote ~/.agents/skills/tb: the tb skill for Codex, Gemini CLI, GitHub Copilot and Cursor")
	if code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	if got := readFile(t, filepath.Join(home, ".agents", "skills", "tb", "references", "cli.md")); got != "# CLI\n" {
		t.Errorf("references/cli.md = %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
		t.Error("wrote a Claude Code copy without Claude Code")
	}
}

func TestSkillInstallAddsClaudeCodesFolder(t *testing.T) {
	home := t.TempDir()
	out, _ := runSkillInstall(t, home, true, false)
	wantLines(t, out, "wrote ~/.claude/skills/tb: the tb skill for Claude Code")
	if got := readFile(t, filepath.Join(home, ".claude", "skills", "tb", "SKILL.md")); !strings.Contains(got, "name: tb") {
		t.Errorf("SKILL.md = %q", got)
	}
}

func TestSkillInstallReplacesAnOlderCopy(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "skills", "tb")
	os.MkdirAll(filepath.Join(dir, "references"), 0o755)
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: tb\ndescription: old\n---\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "references", "gone.md"), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(dir, ".tb-skill"), []byte("old"), 0o644)
	if _, code := runSkillInstall(t, home, false, false); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "references", "gone.md")); err == nil {
		t.Error("a file of the older copy is still there")
	}
	if got := readFile(t, filepath.Join(dir, "SKILL.md")); !strings.Contains(got, "drive apps") {
		t.Errorf("SKILL.md not replaced: %q", got)
	}
}

func TestSkillInstallLeavesAnotherSkillAlone(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "skills", "tb")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: terabyte\ndescription: disks\n---\n"), 0o644)
	out, code := runSkillInstall(t, home, true, false)
	wantLines(t, out,
		"failed ~/.agents/skills/tb: tb skill install did not write it (your own copy, or tb's source?), left as it is: remove it to install",
		"wrote ~/.claude/skills/tb: the tb skill for Claude Code")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if got := readFile(t, filepath.Join(dir, "SKILL.md")); !strings.Contains(got, "terabyte") {
		t.Errorf("the other skill was changed: %q", got)
	}
}

func TestSkillInstallDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	out, code := runSkillInstall(t, home, true, true)
	wantLines(t, out,
		"would write ~/.agents/skills/tb: the tb skill for Codex, Gemini CLI, GitHub Copilot and Cursor",
		"would write ~/.claude/skills/tb: the tb skill for Claude Code")
	if files := homeFiles(t, home); len(files) != 0 || code != 0 {
		t.Errorf("exit %d, files %v", code, files)
	}
}

func TestSkillInstallProjectWritesUnderTheFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var b bytes.Buffer
	code := runSkill([]string{"install", "--project"}, skillEnv{home: t.TempDir(), lookPath: noClaude, src: fakeSkill}, &b, &b)
	wantLines(t, b.String(), "wrote .agents/skills/tb: the tb skill for Codex, Gemini CLI, GitHub Copilot and Cursor")
	if code != 0 {
		t.Errorf("exit %d\n%s", code, b.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "tb", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

func TestSkillInstallSkipsClaudeWithThePlugin(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude", "plugins"), 0o755)
	os.WriteFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"),
		[]byte(`{"plugins": {"test-buddy@test-buddy": []}}`), 0o644)
	var b bytes.Buffer
	code := runSkill([]string{"install"}, skillEnv{home: home, lookPath: withClaude, src: fakeSkill}, &b, &b)
	wantLines(t, b.String(), "skipped Claude Code: its test-buddy plugin has the skill")
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills")); err == nil || code != 0 {
		t.Errorf("exit %d, or wrote a Claude Code copy beside the plugin", code)
	}
}

func TestSkillRejectsBadInput(t *testing.T) {
	for _, argv := range [][]string{nil, {"remove"}, {"install", "extra"}, {"install", "--nope"}} {
		var b bytes.Buffer
		if code := runSkill(argv, skillEnv{home: t.TempDir(), lookPath: noClaude, src: fakeSkill}, &b, &b); code != 2 {
			t.Errorf("%v: exit %d, want 2", argv, code)
		}
	}
}

func TestInitInstallsTheSkill(t *testing.T) {
	f := newFakeInit(t, "claude")
	out, _ := f.init(false)
	wantLines(t, out,
		"wrote ~/.agents/skills/tb: the tb skill for Codex, Gemini CLI, GitHub Copilot and Cursor",
		"wrote ~/.claude/skills/tb: the tb skill for Claude Code")
	if _, err := os.Stat(filepath.Join(f.env.home, ".agents", "skills", "tb", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

func TestBuiltInSkillIsTheSharedFolder(t *testing.T) {
	src := builtInSkill()
	err := filepath.WalkDir(filepath.Join("..", "..", ".agents", "skills", "tb"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join("..", "..", ".agents", "skills", "tb"), p)
		got, err := fs.ReadFile(src, filepath.ToSlash(rel))
		if err != nil || string(got) != readFile(t, p) {
			t.Errorf("the built-in skill lacks or differs on %s: %v", rel, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedSkillFollowsTheAgentSkillsFormat(t *testing.T) {
	dir := filepath.Join("..", "..", ".agents", "skills", "tb")
	text := readFile(t, filepath.Join(dir, "SKILL.md"))
	parts := strings.SplitN(text, "---\n", 3)
	if len(parts) != 3 || parts[0] != "" {
		t.Fatal("SKILL.md does not start with --- frontmatter ---")
	}
	var front map[string]any
	if err := yaml.Unmarshal([]byte(parts[1]), &front); err != nil {
		t.Fatalf("frontmatter: %v", err)
	}
	allowed := map[string]bool{"name": true, "description": true, "license": true, "compatibility": true, "metadata": true, "allowed-tools": true}
	for k := range front {
		if !allowed[k] {
			t.Errorf("frontmatter key %q is not in the Agent Skills format: other agents may refuse the skill", k)
		}
	}
	name, _ := front["name"].(string)
	if name != filepath.Base(dir) || len(name) > 64 || !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(name) {
		t.Errorf("name %q: lowercase letters, digits and single hyphens, at most 64, and the folder's name", name)
	}
	if d, _ := front["description"].(string); d == "" || len(d) > 1024 {
		t.Errorf("description must be 1 to 1024 characters, is %d", len(d))
	}
	if c, ok := front["compatibility"].(string); ok && len(c) > 500 {
		t.Errorf("compatibility is %d characters, at most 500", len(c))
	}
	if n := strings.Count(parts[2], "\n"); n >= 500 {
		t.Errorf("SKILL.md body is %d lines: keep it under 500 and move detail to references/", n)
	}
	for _, m := range regexp.MustCompile(`\]\(([^)#:]+)(#[^)]*)?\)`).FindAllStringSubmatch(parts[2], -1) {
		if _, err := os.Stat(filepath.Join(dir, m[1])); err != nil {
			t.Errorf("SKILL.md links %s, which the skill folder lacks", m[1])
		}
	}
}

func noClaude(string) (string, error) { return "", os.ErrNotExist }

func withClaude(name string) (string, error) {
	if name == "claude" {
		return "/bin/claude", nil
	}
	return "", os.ErrNotExist
}

func installPlugin(t *testing.T, home string) {
	t.Helper()
	os.MkdirAll(filepath.Join(home, ".claude", "plugins"), 0o755)
	os.WriteFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"),
		[]byte(`{"plugins": {"test-buddy@test-buddy": []}}`), 0o644)
}

func TestSkillInstallRemovesItsClaudeCopyOnceThePluginIsThere(t *testing.T) {
	home := t.TempDir()
	runSkillInstall(t, home, true, false)
	installPlugin(t, home)
	var b bytes.Buffer
	code := runSkill([]string{"install"}, skillEnv{home: home, lookPath: withClaude, src: fakeSkill}, &b, &b)
	wantLines(t, b.String(), "removed ~/.claude/skills/tb: Claude Code's test-buddy plugin has the skill")
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "tb")); err == nil || code != 0 {
		t.Errorf("exit %d, or the Claude Code copy is still beside the plugin", code)
	}
}

func TestSkillInstallLeavesTheSourceFolderAlone(t *testing.T) {
	repo := t.TempDir()
	t.Chdir(repo)
	src := filepath.Join(repo, ".agents", "skills", "tb")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("---\nname: tb\ndescription: being edited\n---\n"), 0o644)
	var b bytes.Buffer
	code := runSkill([]string{"install", "--project"}, skillEnv{home: t.TempDir(), lookPath: noClaude, src: fakeSkill}, &b, &b)
	wantLines(t, b.String(), "failed .agents/skills/tb: tb skill install did not write it (your own copy, or tb's source?), left as it is: remove it to install")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if got := readFile(t, filepath.Join(src, "SKILL.md")); !strings.Contains(got, "being edited") {
		t.Errorf("the source folder was replaced: %q", got)
	}
}

func TestSkillInstallLeavesAHandMadeClaudeSkillBesideThePlugin(t *testing.T) {
	home := t.TempDir()
	installPlugin(t, home)
	own := filepath.Join(home, ".claude", "skills", "tb")
	os.MkdirAll(own, 0o755)
	os.WriteFile(filepath.Join(own, "SKILL.md"), []byte("---\nname: tb\ndescription: mine\n---\n"), 0o644)
	var b bytes.Buffer
	runSkill([]string{"install"}, skillEnv{home: home, lookPath: withClaude, src: fakeSkill}, &b, &b)
	wantLines(t, b.String(), "skipped Claude Code: its test-buddy plugin has the skill")
	if _, err := os.Stat(filepath.Join(own, "SKILL.md")); err != nil {
		t.Errorf("a skill tb did not write was removed: %v", err)
	}
}

func TestSkillInstallProjectWritesBothFoldersWhateverIsInstalledHere(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	home := t.TempDir()
	installPlugin(t, home)
	var b bytes.Buffer
	runSkill([]string{"install", "--project"}, skillEnv{home: home, lookPath: noClaude, src: fakeSkill}, &b, &b)
	for _, rel := range []string{".agents/skills/tb/SKILL.md", ".claude/skills/tb/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("%s: %v\n%s", rel, err, b.String())
		}
	}
}

func TestInitFailsWhenASkillFolderIsRefused(t *testing.T) {
	f := newFakeInit(t)
	f.write(t, ".agents/skills/tb/SKILL.md", "---\nname: terabyte\n---\n")
	out, code := f.init(false)
	wantLines(t, out, "failed ~/.agents/skills/tb: tb skill install did not write it (your own copy, or tb's source?), left as it is: remove it to install")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}

type brokenSkill struct{ fs.FS }

func (b brokenSkill) Open(name string) (fs.File, error) {
	if name == "references/cli.md" {
		return nil, fs.ErrPermission
	}
	return b.FS.Open(name)
}

func TestSkillInstallRecoversFromAFailedCopy(t *testing.T) {
	home := t.TempDir()
	var b bytes.Buffer
	if code := installSkills(brokenSkill{fakeSkill}, skillPlaces(home, "~", false), false, &b); code != 1 {
		t.Fatalf("exit %d, want 1 for the failed copy\n%s", code, b.String())
	}
	if out, code := runSkillInstall(t, home, false, false); code != 0 {
		t.Errorf("the next install refused the half-written folder: exit %d\n%s", code, out)
	}
}

func TestSkillInstallKeepsALinkedFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	os.MkdirAll(filepath.Join(dir, ".claude", "skills"), 0o755)
	if err := os.Symlink(filepath.Join("..", "..", ".agents", "skills", "tb"), filepath.Join(dir, ".claude", "skills", "tb")); err != nil {
		t.Skip(err)
	}
	var b bytes.Buffer
	for range 2 {
		b.Reset()
		if code := runSkill([]string{"install", "--project"}, skillEnv{home: t.TempDir(), lookPath: noClaude, src: fakeSkill}, &b, &b); code != 0 {
			t.Fatalf("exit %d\n%s", code, b.String())
		}
	}
	wantLines(t, b.String(), "kept .claude/skills/tb: a link, left as it is")
	if fi, err := os.Lstat(filepath.Join(dir, ".claude", "skills", "tb")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v", err)
	}
}

func TestInitSaysOnceThatThePluginHasTB(t *testing.T) {
	f := newFakeInit(t, "claude")
	installPlugin(t, f.env.home)
	out, _ := f.init(true)
	if n := strings.Count(out, "skipped Claude Code"); n != 1 {
		t.Errorf("%d skipped Claude Code lines, want 1:\n%s", n, out)
	}
}
