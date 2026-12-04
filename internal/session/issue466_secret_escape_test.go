package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/appmap"
	"github.com/elforama/testbuddy/internal/daemon"
)

var issue466Secrets = map[string]string{
	"ampersand":      "P&ss<1>",
	"quotes":         `say "hi" 1`,
	"backslash":      `back\slash1`,
	"newline":        "line\nbreak",
	"tab":            "tab\there",
	"control":        "ctrl\x01char",
	"non-ascii":      "pässwörd",
	"line separator": "sep arator",
}

func jsonSpelled(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b[1 : len(b)-1])
}

func TestIssue466SavedMapHidesSecretsWhateverCharactersTheyHold(t *testing.T) {
	for name, secret := range issue466Secrets {
		t.Run(name, func(t *testing.T) {
			m := appmap.New("com.example.shop", "android", []string{"launchApp"})
			m.Screens = []*appmap.Screen{{
				ID:      "s1",
				Names:   appmap.Names{Display: "Account"},
				Listing: "Signed in as " + secret,
				Elements: []appmap.Element{{
					Kind:     "text",
					Label:    secret,
					Selector: "{text: " + strconv.Quote(regexp.QuoteMeta(secret)) + "}",
				}},
			}}
			m.Hide = replacer(map[string]string{secret: "${PASSWORD}"})
			path := filepath.Join(t.TempDir(), "map.json")
			if err := m.Save(path); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			back, err := appmap.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			sc := back.Screens[0]
			for where, got := range map[string]string{"listing": sc.Listing, "label": sc.Elements[0].Label, "selector": sc.Elements[0].Selector} {
				if strings.Contains(got, secret) || strings.Contains(got, regexp.QuoteMeta(secret)) || !strings.Contains(got, "${PASSWORD}") {
					t.Errorf("the saved map's %s holds the secret: it reads %q", where, got)
				}
			}
			if strings.Contains(string(data), jsonSpelled(t, secret)) {
				t.Errorf("the saved map holds the secret's JSON spelling:\n%s", data)
			}
		})
	}
}

func TestIssue466ResponsesHideSecretsSpelledAsJSON(t *testing.T) {
	for name, secret := range issue466Secrets {
		t.Run(name, func(t *testing.T) {
			d := &Dev{}
			if err := d.keepSecrets(map[string]string{"PW": secret}); err != nil {
				t.Fatal(err)
			}
			quoted, _ := json.Marshal(secret)
			r := d.hide(daemon.Response{Text: "tapOn: " + string(quoted) + "\n"})
			if strings.Contains(r.Text, jsonSpelled(t, secret)) || !strings.Contains(r.Text, hiddenText) {
				t.Errorf("the response text shows the secret spelled as JSON: %q", r.Text)
			}
			named := replacer(d.secretNames()).Replace("- tapOn: " + string(quoted))
			if named != `- tapOn: "${PW}"` {
				t.Errorf("a recorded step spelled as JSON keeps the secret: %q", named)
			}
		})
	}
}
