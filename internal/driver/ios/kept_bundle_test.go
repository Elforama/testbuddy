//go:build !windows

package ios

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/driver"
)

const appGone = "An error was encountered processing the command (domain=NSPOSIXErrorDomain, code=2):\nNo such file or directory"

func TestClearStateSecondInstallGetsItsOwnTime(t *testing.T) {
	defer func(v time.Duration) { reinstallWait = v }(reinstallWait)
	reinstallWait = 600 * time.Millisecond
	ts := stubTools(t)
	bundle := makeBundle(t, ts.home)
	tried := filepath.Join(t.TempDir(), "tried")
	ts.set("xcrun", []stubRule{
		{match: app + " app", out: bundle + "\n"},
		{match: "simctl uninstall " + testUDID, sh: "/bin/sleep 0.4;"},
		{match: "simctl install " + testUDID, sh: "if [ ! -e " + sq(tried) + " ]; then : > " + sq(tried) + "; exec /bin/sleep 30; fi;"},
	})
	if err := (&Driver{info: testInfo()}).ClearState(ctxT(t), app); err != nil {
		t.Fatalf("the second install had no time left: %v (simctl %q)", err, ts.simctl())
	}
}

func failClearStateLeavingAppUninstalled(t *testing.T, ts *tools, bundle, installed string) {
	t.Helper()
	ts.set("xcrun", []stubRule{
		{match: app + " app", sh: "[ -e " + sq(installed) + " ] || { printf '%s' " + sq(appGone) + "; exit 2; };", out: bundle + "\n"},
		{match: "simctl uninstall " + testUDID, sh: "/bin/rm -f " + sq(installed) + ";"},
		{match: "simctl install " + testUDID, out: "install timed out", code: 1},
	})
	if err := (&Driver{info: testInfo()}).ClearState(ctxT(t), app); err == nil {
		t.Fatal("ClearState passed, want its reinstall to fail")
	}
	if _, err := os.Stat(installed); err == nil {
		t.Fatal("the app is still installed, want it left uninstalled")
	}
}

func restoringRules(bundle, installed string) []stubRule {
	return []stubRule{
		{match: app + " app", sh: "[ -e " + sq(installed) + " ] || { printf '%s' " + sq(appGone) + "; exit 2; };", out: bundle + "\n"},
		{match: "simctl uninstall " + testUDID, sh: "/bin/rm -f " + sq(installed) + ";"},
		{match: "simctl install " + testUDID, sh: `[ -f "$4/Info.plist" ] || exit 3; : > ` + sq(installed) + ";"},
		{match: "simctl launch", out: "stopped here", code: 1},
	}
}

func TestAFailedClearStateIsRepairedByTheNextClearState(t *testing.T) {
	ts := stubTools(t)
	bundle := makeBundle(t, ts.home)
	installed := filepath.Join(t.TempDir(), "installed")
	os.WriteFile(installed, nil, 0o644)
	failClearStateLeavingAppUninstalled(t, ts, bundle, installed)

	ts.set("xcrun", restoringRules(bundle, installed))
	if err := (&Driver{info: testInfo()}).ClearState(ctxT(t), app); err != nil {
		t.Fatalf("a later run's ClearState: %v (simctl %q)", err, ts.simctl())
	}
	if _, err := os.Stat(installed); err != nil {
		t.Errorf("the app was not put back (simctl %q)", ts.simctl())
	}
	assertNoKeptCopy(t)
}

func TestAFailedClearStateIsRepairedByTheNextLaunch(t *testing.T) {
	ts := stubTools(t)
	bundle := makeBundle(t, ts.home)
	installed := filepath.Join(t.TempDir(), "installed")
	os.WriteFile(installed, nil, 0o644)
	failClearStateLeavingAppUninstalled(t, ts, bundle, installed)

	ts.set("xcrun", restoringRules(bundle, installed))
	before := len(ts.simctl())
	d := &Driver{info: testInfo()}
	d.LaunchApp(ctxT(t), app, driver.LaunchOpts{})
	if _, err := os.Stat(installed); err != nil {
		t.Errorf("the app was not put back before the launch (simctl %q)", ts.simctl())
	}
	var order []string
	for _, c := range ts.simctl()[before:] {
		order = append(order, strings.Fields(c)[0])
	}
	if got := strings.Join(order, " "); !strings.Contains(got, "install") || strings.Index(got, "install") > strings.Index(got, "launch") {
		t.Errorf("simctl %s, want the install before the launch", got)
	}
	assertNoKeptCopy(t)
}

func TestNoKeptCopyMeansNoExtraSimctlCallOnLaunch(t *testing.T) {
	ts := stubTools(t)
	ts.set("xcrun", []stubRule{{match: "simctl launch", out: "stopped here", code: 1}})
	(&Driver{info: testInfo()}).LaunchApp(ctxT(t), app, driver.LaunchOpts{})
	for _, c := range ts.simctl() {
		if f := strings.Fields(c)[0]; f == "get_app_container" || f == "install" {
			t.Errorf("simctl %q with no kept copy", ts.simctl())
		}
	}
}

func assertNoKeptCopy(t *testing.T) {
	t.Helper()
	dir, err := keptDir(testUDID, app)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the kept copy at %s was not removed after the app was put back", dir)
	}
}

func TestAKeptCopyWithoutItsInfoPlistIsDropped(t *testing.T) {
	ts := stubTools(t)
	dir, err := keptDir(testUDID, app)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "App.app"), 0o755)
	ts.set("xcrun", []stubRule{
		{match: app + " app", out: appGone, code: 2},
		{match: "simctl launch", out: "stopped here", code: 1},
	})
	(&Driver{info: testInfo()}).LaunchApp(ctxT(t), app, driver.LaunchOpts{})
	for _, c := range ts.simctl() {
		if strings.HasPrefix(c, "install ") {
			t.Errorf("installed a half-written copy: simctl %q", ts.simctl())
		}
	}
	assertNoKeptCopy(t)
}

func TestFastClearStateAlsoPutsBackAFailedReinstall(t *testing.T) {
	ts := stubTools(t)
	bundle := makeBundle(t, ts.home)
	installed := filepath.Join(t.TempDir(), "installed")
	os.WriteFile(installed, nil, 0o644)
	failClearStateLeavingAppUninstalled(t, ts, bundle, installed)

	t.Setenv("TB_IOS_FAST_CLEARSTATE", "1")
	data := filepath.Join(ts.home, "Library/Developer/CoreSimulator/Devices", testUDID, "data/Containers/Data/Application/APP-UUID")
	os.MkdirAll(data, 0o755)
	rules := restoringRules(bundle, installed)
	rules = append([]stubRule{{match: app + " data", out: data + "\n"}}, rules...)
	ts.set("xcrun", rules)
	if err := (&Driver{info: testInfo()}).ClearState(ctxT(t), app); err != nil {
		t.Fatalf("ClearState: %v (simctl %q)", err, ts.simctl())
	}
	if _, err := os.Stat(installed); err != nil {
		t.Errorf("the app was not put back (simctl %q)", ts.simctl())
	}
	assertNoKeptCopy(t)
}
