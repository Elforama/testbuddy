package android

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestServiceInstallRecoversOnlyOwnHelperSigningMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executes the Android POSIX setup shell locally")
	}
	for _, mismatch := range []bool{true, false} {
		t.Run(map[bool]string{true: "signing mismatch", false: "other install failure"}[mismatch], func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "calls")
			scripts := map[string]string{
				"cmp":      "#!/bin/sh\nexit 1\n",
				"sleep":    "#!/bin/sh\nexit 0\n",
				"settings": "#!/bin/sh\necho null\n",
				"pm": `#!/bin/sh
echo "$*" >> "$TASK_PM_LOG"
case "$1" in
path) echo package:/fake/old.apk ;;
uninstall) test "$2" = dev.testbuddy.agent || exit 2; touch "$TASK_PM_MARK"; echo Success ;;
install)
 if test -f "$TASK_PM_MARK"; then echo Success
 elif test "$TASK_PM_MISMATCH" = yes; then echo 'Failure [INSTALL_FAILED_UPDATE_INCOMPATIBLE: signatures do not match]'; exit 1
 else echo 'Failure [INSTALL_FAILED_INSUFFICIENT_STORAGE]'; exit 1; fi ;;
esac
`,
			}
			for name, body := range scripts {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/sh", "-c", serviceSetup("/data/local/tmp/agent.apk"))
			value := "no"
			if mismatch {
				value = "yes"
			}
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TASK_PM_LOG="+log, "TASK_PM_MARK="+filepath.Join(dir, "removed"), "TASK_PM_MISMATCH="+value)
			output, err := cmd.CombinedOutput()
			calls, _ := os.ReadFile(log)
			if mismatch {
				if err != nil || !strings.Contains(string(calls), "uninstall dev.testbuddy.agent\n") || strings.Count(string(calls), "install ") != 3 {
					t.Fatalf("did not replace only the stale helper: error=%v output=%s calls=%s", err, output, calls)
				}
			} else if err == nil || strings.Contains(string(calls), "uninstall") || !strings.Contains(string(output), "INSTALL_FAILED_INSUFFICIENT_STORAGE") {
				t.Fatalf("silently ignored or destructively retried install failure: error=%v output=%s calls=%s", err, output, calls)
			}
		})
	}
}

func TestIssue600ServiceSetupPutsTheServiceAgainWhenALateUninstallDropsIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executes the Android POSIX setup shell locally")
	}
	dir := t.TempDir()
	scripts := map[string]string{
		"cmp":   "#!/bin/sh\nexit 1\n",
		"sleep": "#!/bin/sh\nexit 0\n",
		"pm": `#!/bin/sh
case "$1" in
path) echo package:/fake/old.apk ;;
uninstall) touch "$TASK_DIR/removed"; echo Success ;;
install)
 if test -f "$TASK_DIR/removed"; then echo Success
 else echo 'Failure [INSTALL_FAILED_UPDATE_INCOMPATIBLE: signatures do not match]'; exit 1; fi ;;
esac
`,
		"settings": `#!/bin/sh
test "$3" = enabled_accessibility_services || exit 0
case "$1" in
get)
 if test -f "$TASK_DIR/drop"; then rm -f "$TASK_DIR/drop" "$TASK_DIR/enabled"; fi
 if test -s "$TASK_DIR/enabled"; then cat "$TASK_DIR/enabled"; else echo null; fi ;;
put)
 echo "$4" > "$TASK_DIR/enabled"
 if test -f "$TASK_DIR/removed" && ! test -f "$TASK_DIR/dropped"; then touch "$TASK_DIR/drop" "$TASK_DIR/dropped"; fi ;;
esac
`,
		"pidof": `#!/bin/sh
test "$1" = dev.testbuddy.agent && grep -q NoopService "$TASK_DIR/enabled" 2>/dev/null
`,
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	env := append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TASK_DIR="+dir)
	cmd := exec.Command("/bin/sh", "-c", serviceSetup("/data/local/tmp/agent.apk"))
	cmd.Env = env
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("setup failed: %v %s", err, output)
	}
	get := exec.Command(filepath.Join(dir, "settings"), "get", "secure", "enabled_accessibility_services")
	get.Env = env
	got, err := get.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), noopService) {
		t.Fatalf("after setup, enabled_accessibility_services = %q, want it to hold %s", strings.TrimSpace(string(got)), noopService)
	}
}
