package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/appmap"
	"github.com/elforama/testbuddy/internal/device"
)

func quietMapSleep(t *testing.T) {
	t.Helper()
	old := mapSleep
	mapSleep = func(context.Context, time.Duration) {}
	t.Cleanup(func() { mapSleep = old })
}

func mapSettingsScreen() []item {
	return []item{label("Settings", 60), {text: "Wi-Fi", class: "android.widget.Button", id: "com.app:id/wifi", top: 200},
		{text: "Delete account", class: "android.widget.Button", id: "com.app:id/delete_account", top: 320}}
}

func TestMapCrawlSavesTheScreenAndWhereFindsIt(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir)
	if !resp.OK {
		t.Fatalf("crawl: %s", resp.Text)
	}
	path := appmap.DefaultPath(dir, "com.app", "android")
	if !strings.Contains(resp.Text, "saved "+path) {
		t.Fatalf("crawl output:\n%s", resp.Text)
	}
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Screens) != 1 || m.Screens[0].Names.Display != "Settings" {
		t.Fatalf("map:\n%s", m.Summary(true))
	}
	status := map[string]string{}
	for _, a := range m.Screens[0].Actions {
		status[a.Label] = a.Status
	}
	if status["Wi-Fi"] != appmap.StatusDone || status["Delete account"] != appmap.StatusDenied {
		t.Fatalf("actions: %v", status)
	}
	if len(f.taps) != 1 {
		t.Fatalf("taps on the device: %v, want Wi-Fi alone", f.taps)
	}
	resp, _ = call(t, s.appMap, map[string]any{"mode": "where", "app": "com.app"}, dir)
	var place appmap.Place
	if err := json.Unmarshal(resp.JSON, &place); err != nil || !place.Known || place.Screen != "Settings" {
		t.Fatalf("where: %s %v", resp.Text, err)
	}
}

func TestMapCommandsNeedAMapAndTheRightApp(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	resp, _ := call(t, s.appMap, map[string]any{"mode": "where", "app": "com.app"}, dir)
	if resp.Exit != 2 || !strings.Contains(resp.Text, "run tb map first") {
		t.Fatalf("where without a map: exit %d %q", resp.Exit, resp.Text)
	}
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir)
	file := filepath.Join(".tb", "map", "com.app-android.json")
	resp, _ = call(t, s.appMap, map[string]any{"mode": "where", "app": "com.other", "file": file}, dir)
	if resp.Exit != 2 || !strings.Contains(resp.Text, "maps com.app on android, not com.other") {
		t.Fatalf("another app's map: exit %d %q", resp.Exit, resp.Text)
	}
	resp, _ = call(t, s.appMap, map[string]any{"mode": "go", "app": "com.app", "screen": "checkout"}, dir)
	if resp.Exit != 2 || !strings.Contains(resp.Text, `no screen called "checkout"`) {
		t.Fatalf("an unknown screen: exit %d %q", resp.Exit, resp.Text)
	}
}

func TestASecondDeviceCannotMapIntoTheFileAnotherCrawlIsWriting(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	path := appmap.DefaultPath(dir, "com.app", "android")
	s.mapping[path] = true
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir)
	if resp.OK || !strings.Contains(resp.Text, "being mapped") {
		t.Fatalf("a second crawl into %s: %v %s", path, resp.OK, resp.Text)
	}
	delete(s.mapping, path)
	if resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir); !resp.OK {
		t.Fatalf("once the first is done: %s", resp.Text)
	}
	if len(s.mapping) != 0 {
		t.Fatalf("the crawl left %v marked", s.mapping)
	}
}

func TestMapInputsTakeSecretsByNameAndTheMapKeepsOnlyTheName(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(append(mapSettingsScreen(), item{class: "android.widget.EditText", hint: "Password", id: "com.app:id/pw", top: 400},
		label("Signed in with hunter2", 500))...)
	addDev(s, f, "")
	dir := t.TempDir()
	inputs := filepath.Join(dir, "inputs.yaml")
	if err := os.WriteFile(inputs, []byte("password: ${TB_MAP_PW}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "inputs": inputs,
		"secrets": map[string]string{"TB_MAP_PW": "hunter2"}}, dir)
	if !resp.OK {
		t.Fatalf("crawl: %s", resp.Text)
	}
	if !slices.Contains(f.typed, "hunter2") {
		t.Fatalf("typed %q, want the secret's value", f.typed)
	}
	data, err := os.ReadFile(appmap.DefaultPath(dir, "com.app", "android"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "hunter2") || !strings.Contains(string(data), "${TB_MAP_PW}") {
		t.Fatalf("the map holds the value, or not the name:\n%s", data)
	}
}

func TestMapTakesTheAppFromTheMapNotFromWhatIsInFront(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	f.fg = "com.android.launcher"
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl"}, dir)
	if resp.Exit != 2 || !strings.Contains(resp.Text, "--app") {
		t.Fatalf("a crawl without --app: exit %d %q", resp.Exit, resp.Text)
	}
	if resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir); !resp.OK {
		t.Fatalf("crawl: %s", resp.Text)
	}
	s = New()
	addDev(s, f, "")
	f.fg = "com.android.launcher"
	f.onLaunch = func() {
		f.mu.Lock()
		f.fg = "com.app"
		f.mu.Unlock()
	}
	resp, _ = call(t, s.appMap, map[string]any{"mode": "go", "screen": "Settings"}, dir)
	if !resp.OK || !strings.Contains(resp.Text, "Settings") {
		t.Fatalf("go with the launcher in front: exit %d %q", resp.Exit, resp.Text)
	}
}

func TestAFreshCrawlKeepsTheNamesAndAliasesGivenToItsScreens(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir)
	path := appmap.DefaultPath(dir, "com.app", "android")
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m.Screens[0].Names.Given = []string{"Preferences"}
	m.Screens[0].Names.Aliases = []string{"options"}
	m.Rename()
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	if resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "fresh": true}, dir); !resp.OK {
		t.Fatalf("fresh crawl: %s", resp.Text)
	}
	if m, err = appmap.Load(path); err != nil {
		t.Fatal(err)
	}
	if n := m.Screens[0].Names; n.Display != "Preferences" || !slices.Contains(n.Aliases, "options") {
		t.Fatalf("after --fresh: %+v", n)
	}
}

func TestAStartFlowIsSavedRelativeAndAResumeSaysItIsKept(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "flows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flows", "login.yaml"), []byte("appId: com.app\n---\n- waitForAnimationToEnd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "startFlow": "flows/login.yaml"}, dir); !resp.OK {
		t.Fatalf("crawl: %s", resp.Text)
	}
	m, err := appmap.Load(appmap.DefaultPath(dir, "com.app", "android"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Start, "|"); got != `launchApp|runFlow: "flows/login.yaml"` {
		t.Fatalf("start %q", got)
	}
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "clearState": true}, dir)
	if !resp.OK || !strings.Contains(resp.Text, "--fresh") {
		t.Fatalf("a resume with --clear-state should say it keeps the saved start: %s", resp.Text)
	}
}

func TestAnAliasAddedWhileACrawlRunsIsKept(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir)
	path := appmap.DefaultPath(dir, "com.app", "android")
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range m.Screens[0].Actions {
		if a.Label == "Wi-Fi" {
			a.Status = appmap.StatusPending
		}
	}
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	f.onScreen = func() {
		m, err := appmap.Load(path)
		if err != nil {
			return
		}
		if _, err := m.AddAliases(m.Screens[0], []string{"options"}); err == nil {
			m.Save(path)
		}
	}
	if resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app"}, dir); !resp.OK {
		t.Fatalf("crawl: %s", resp.Text)
	}
	if m, err = appmap.Load(path); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Screens[0].Names.Aliases, "options") {
		t.Fatalf("the crawl's save dropped an alias added meanwhile: %+v", m.Screens[0].Names)
	}
}

func TestTheFirstCrawlsDenyListIsKeptForTheApp(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "deny": "^wi-fi"}, dir)
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "fresh": true}, dir)
	m, err := appmap.Load(appmap.DefaultPath(dir, "com.app", "android"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Deny != "^wi-fi" {
		t.Errorf("the map keeps deny %q, want the first crawl's ^wi-fi", m.Deny)
	}
	for _, a := range m.Screens[0].Actions {
		if a.Label == "Wi-Fi" && a.Status != appmap.StatusDenied {
			t.Errorf("the second crawl tapped Wi-Fi (%s): it should use the app's saved deny list", a.Status)
		}
	}
}

func TestTheCrawlReportListsWhatTheDenyListBlocked(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "deny": "^wi-fi"}, t.TempDir())
	if !strings.Contains(resp.Text, "deny list") || !strings.Contains(resp.Text, `"Wi-Fi"`) {
		t.Errorf("the report does not list the denied Wi-Fi:\n%s", resp.Text)
	}
}

func TestASavedAllowListIsNamedAndCanBeReset(t *testing.T) {
	quietMapSleep(t)
	s := New()
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(mapSettingsScreen()...)
	addDev(s, f, "")
	dir := t.TempDir()
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "allow": "^wi-fi"}, dir)
	resp, _ := call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "fresh": true}, dir)
	if !strings.Contains(resp.Text, "^wi-fi") || !strings.Contains(resp.Text, "--allow default") {
		t.Errorf("a run with the saved allow list does not say so:\n%s", resp.Text)
	}
	call(t, s.appMap, map[string]any{"mode": "crawl", "app": "com.app", "fresh": true, "allow": "default"}, dir)
	m, err := appmap.Load(appmap.DefaultPath(dir, "com.app", "android"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Allow != "" {
		t.Errorf("--allow default left %q saved", m.Allow)
	}
}

func TestIssue467AStoppedCheckAnswersStoppedWithAFailingExit(t *testing.T) {
	resp := checkAnswer(&appmap.CheckReport{OK: 17, Stopped: "stopped"})
	if resp.OK || resp.Exit == 0 || !strings.Contains(resp.Text, "stopped early: stopped") {
		t.Fatalf("a stopped check answers ok=%v exit=%d:\n%s", resp.OK, resp.Exit, resp.Text)
	}
	var back appmap.CheckReport
	if err := json.Unmarshal(resp.JSON, &back); err != nil || back.Stopped != "stopped" {
		t.Fatalf("the JSON answer loses the stop: %v %s", err, resp.JSON)
	}
	if resp := checkAnswer(&appmap.CheckReport{OK: 17}); !resp.OK || resp.Exit != 0 {
		t.Fatalf("a complete check answers ok=%v exit=%d", resp.OK, resp.Exit)
	}
}
