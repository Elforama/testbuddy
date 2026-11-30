package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/appmap"
)

func writeMap(t *testing.T, dir string) string {
	t.Helper()
	m := appmap.New("com.example.shop", "android", []string{"launchApp"})
	home := &appmap.Screen{ID: "s1", Kind: appmap.KindScreen, Core: []string{"#open_settings"}, Heading: "Shop",
		Names:    appmap.Names{Title: "Shop"},
		Elements: []appmap.Element{{Kind: "Button", Label: "Settings", ID: "open_settings", Feature: "#open_settings", Tappable: true, Check: `{id: "open_settings"}`}},
		Actions:  []*appmap.Action{{Label: "Settings", Kind: "Button", ID: "open_settings", Selector: `{id: "open_settings"}`, Status: appmap.StatusDone, To: "s2"}}}
	settings := &appmap.Screen{ID: "s2", Kind: appmap.KindScreen, Core: []string{"#wifi"}, Heading: "Settings", Depth: 1,
		Names:    appmap.Names{Title: "Settings"},
		Path:     []string{`tapOn: {id: "open_settings"}`},
		Elements: []appmap.Element{{Kind: "Switch", Label: "Wi-Fi", ID: "wifi", Feature: "#wifi", Tappable: true, Check: `{id: "wifi"}`}},
		Actions:  []*appmap.Action{{Label: "Wi-Fi", Kind: "Switch", ID: "wifi", Selector: `{id: "wifi"}`, Status: appmap.StatusDone, To: "s2"}}}
	m.Screens = []*appmap.Screen{home, settings}
	m.Edges = []*appmap.Edge{{From: "s1", To: "s2", Steps: []string{`tapOn: {id: "open_settings"}`}, Label: "Settings", Kind: "tap"}}
	m.Finish()
	path := appmap.DefaultPath(dir, m.App, m.Platform)
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func mapDir(t *testing.T, dir string) {
	t.Helper()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func TestMapPathWritesAFlowToTheNamedScreen(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir)
	mapDir(t, dir)
	out := filepath.Join(dir, "flows", "settings.yaml")
	if code := cmdMap([]string{"path", "the settings screen", "-o", out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "appId: com.example.shop\nname: \"Reach Settings\"\n---\n- launchApp\n- assertVisible: {id: \"open_settings\"}\n- tapOn: {id: \"open_settings\"}\n- assertVisible: {id: \"wifi\"}\n"
	if string(data) != want {
		t.Fatalf("flow:\n%s\nwant:\n%s", data, want)
	}
}

func TestMapLeadsAnswersFromTheMapAndExitsOneWhenItDoesNot(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir)
	mapDir(t, dir)
	if code := cmdMap([]string{"leads", "Settings", "--to", "Settings", "--on", "Shop"}); code != 0 {
		t.Fatalf("Settings on Shop leads to Settings: exit %d", code)
	}
	if code := cmdMap([]string{"leads", "Wi-Fi", "--to", "Shop", "--on", "Settings"}); code != 1 {
		t.Fatalf("Wi-Fi does not lead to Shop: exit %d, want 1", code)
	}
	if code := cmdMap([]string{"leads", "Checkout", "--to", "Shop"}); code != 2 {
		t.Fatalf("no action called Checkout: exit %d, want 2", code)
	}
}

func TestMapNameIsSavedAndFindsTheScreen(t *testing.T) {
	dir := t.TempDir()
	path := writeMap(t, dir)
	mapDir(t, dir)
	if code := cmdMap([]string{"name", "Preferences", "--screen", "s2"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.Resolve("preferences")
	if err != nil || s.ID != "s2" || s.Names.Display != "Preferences" {
		t.Fatalf("Resolve(preferences) = %+v, %v", s, err)
	}
	if code := cmdMap([]string{"show", "nowhere"}); code != 2 {
		t.Fatalf("an unknown screen: exit %d, want 2", code)
	}
}

func TestMapWithoutAMapSaysToRunItFirst(t *testing.T) {
	mapDir(t, t.TempDir())
	if code := cmdMap([]string{"show"}); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestSplitWordsKeepsQuotedNamesWhole(t *testing.T) {
	got, err := splitWords(`leads Save --on 'Edit form' --to "Home screen" --run`)
	want := []string{"leads", "Save", "--on", "Edit form", "--to", "Home screen", "--run"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := splitWords(`find 'open`); err == nil || !strings.Contains(err.Error(), "unclosed") {
		t.Fatalf("an unclosed quote: %v", err)
	}
}

func TestMapAliasAddsSeveralNamesThatShowLists(t *testing.T) {
	dir := t.TempDir()
	path := writeMap(t, dir)
	mapDir(t, dir)
	if code := cmdMap([]string{"alias", "preferences,", "app", "options", "--screen", "Settings"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := m.Resolve("app options"); err != nil || s.ID != "s2" || s.Names.Display != "Settings" {
		t.Fatalf("Resolve(app options) = %+v, %v", s, err)
	}
	out, _ := capture(t, func() { cmdMap([]string{"show"}) })
	if !strings.Contains(out, "s2   Settings  aka preferences, app options\n") {
		t.Fatalf("show does not list the aliases:\n%s", out)
	}
	if code := cmdMap([]string{"alias", "Shop", "--screen", "s2"}); code != 2 {
		t.Fatalf("an alias another screen is called: exit %d, want 2", code)
	}
	if code := cmdMap([]string{"alias", "preferences", "--remove", "--screen", "s2"}); code != 0 {
		t.Fatalf("remove: exit %d", code)
	}
	out, _ = capture(t, func() { cmdMap([]string{"show"}) })
	if !strings.Contains(out, "s2   Settings  aka app options\n") {
		t.Fatalf("after remove:\n%s", out)
	}
}

func TestADeviceNamedBeforeTheCommandIsTakenAsIfAfterIt(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir)
	mapDir(t, dir)
	var code int
	out, _ := capture(t, func() { code = run([]string{"-d", "solo", "map", "show"}) })
	if code != 0 || !strings.Contains(out, "s2   Settings") {
		t.Fatalf("tb -d solo map show: exit %d\n%s", code, out)
	}
}

func TestALeadingDeviceGoesAfterTheSubcommandToo(t *testing.T) {
	cases := map[string]string{
		"-d x session stop":   "session stop -d x",
		"-d x daemon stop":    "daemon stop -d x",
		"-d=x -p ios look":    "look -d=x -p ios",
		"-d x test -- a.yaml": "test -d x -- a.yaml",
		"-d x":                "-d x",
		"look -d x":           "look -d x",
	}
	for in, want := range cases {
		if got := strings.Join(commandFirst(strings.Fields(in)), " "); got != want {
			t.Errorf("commandFirst(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapShowHTMLDoesNotWriteAScreenNameAsAFile(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir)
	mapDir(t, dir)
	if code := cmdMap([]string{"show", "Settings", "--html"}); code != 2 {
		t.Fatalf("show Settings --html: exit %d, want 2", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "Settings")); err == nil {
		t.Fatal("wrote the page to a file named Settings")
	}
	if code := cmdMap([]string{"show", "--html", "page.html"}); code != 0 {
		t.Fatalf("show --html page.html: exit %d", code)
	}
}

func TestMapLeadsGivesItsVerdictForAScreenWithNoAnchor(t *testing.T) {
	dir := t.TempDir()
	path := writeMap(t, dir)
	mapDir(t, dir)
	m, err := appmap.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m.Screen("s2").Anchor = ""
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	var code int
	out, _ := capture(t, func() { code = cmdMap([]string{"leads", "Settings", "--to", "s2"}) })
	if code != 0 || !strings.Contains(out, `yes: "Settings" on "Shop": it leads to "Settings"`) {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestMapSecretsAreReadFromTheEnvironmentByName(t *testing.T) {
	t.Setenv("TB_MAP_TEST_PW", "hunter2")
	got, err := secretsNamedIn("password: ${TB_MAP_TEST_PW}\nemail: qa@example.com\n")
	if err != nil || got["TB_MAP_TEST_PW"] != "hunter2" || len(got) != 1 {
		t.Fatalf("secrets %v, %v", got, err)
	}
	if _, err := secretsNamedIn("pin: ${TB_MAP_TEST_UNSET}"); err == nil || !strings.Contains(err.Error(), "TB_MAP_TEST_UNSET") {
		t.Fatalf("an unset name: %v", err)
	}
}

func TestMapSecretsComeFromEveryMapOfTheAppHere(t *testing.T) {
	dir := t.TempDir()
	mapDir(t, dir)
	t.Setenv("TB_MAP_TEST_PIN", "secret-pin")
	for _, platform := range []string{"android", "ios"} {
		m := appmap.New("com.example.shop", platform, []string{"launchApp"})
		m.Screens = []*appmap.Screen{{ID: "s1", Kind: appmap.KindScreen}}
		if platform == "ios" {
			m.Edges = []*appmap.Edge{{From: "s1", To: "s1", Steps: []string{`inputText: "${TB_MAP_TEST_PIN}"`}, Kind: "input"}}
		}
		if err := m.Save(appmap.DefaultPath(dir, m.App, platform)); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := parseArgs([]string{"Home"}, mapFlags...)
	req := map[string]any{}
	if err := addMapSecrets(a, req); err != nil {
		t.Fatal(err)
	}
	if got := req["secrets"].(map[string]string); got["TB_MAP_TEST_PIN"] != "secret-pin" {
		t.Fatalf("secrets %v", got)
	}
}

func TestMapSaysWhichMapFileItCouldNotRead(t *testing.T) {
	dir := t.TempDir()
	mapDir(t, dir)
	if err := os.MkdirAll(filepath.Join(".tb", "map"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".tb", "map", "com.app-android.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, _ := parseArgs(nil, mapFlags...)
	if _, _, err := findMap(a); err == nil || !strings.Contains(err.Error(), "com.app-android.json") {
		t.Fatalf("findMap: %v", err)
	}
}

func TestTheMapToolGivesACrawlATimeLimit(t *testing.T) {
	cases := map[string]string{
		"-d solo --app com.app":           "-d solo --app com.app --time 10m",
		"-d solo --app com.app --time 2m": "-d solo --app com.app --time 2m",
		"show":                            "show",
		"go Settings -d solo":             "go Settings -d solo",
	}
	for in, want := range cases {
		if got := strings.Join(mapToolArgs(strings.Fields(in)), " "); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestMapTakesNoWait(t *testing.T) {
	a, err := parseArgs([]string{"go", "Settings", "--no-wait"}, mapFlags...)
	if err != nil {
		t.Fatal(err)
	}
	if req := onDeviceRequest("go", a); req["no_wait"] != true {
		t.Fatalf("request %v", req)
	}
}
