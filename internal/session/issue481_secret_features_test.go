package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/appmap"
	"github.com/elforama/testbuddy/internal/look"
)

var issue481Secrets = []struct {
	name, secret, normalised string
}{
	{"digit run", "hunter42pass", "hunter0pass"},
	{"odd whitespace", "open  sesame\tnow 7x", "open sesame now 0x"},
	{"longer than the cut", "correct horse battery staple 2024 and more words", "correct horse battery staple 0 and more words"},
	{"mixed case", "MiXeD 99 CaSe Word", "MiXeD 0 CaSe Word"},
}

func issue481Screen(m *appmap.Map, id string, l *look.Listing) *appmap.Screen {
	v := m.View(l)
	s := &appmap.Screen{ID: id, Kind: appmap.KindScreen, Core: v.Features, Listing: l.Text(), Heading: v.Title,
		Names: appmap.Names{Display: id, Title: v.Title, Headings: v.Headings}}
	for _, e := range l.Elements {
		s.Elements = append(s.Elements, appmap.Element{Kind: e.Kind, Label: e.Label, Feature: v.ByRef[e.Ref], Tappable: e.Tappable})
		if e.Tappable {
			s.Actions = append(s.Actions, &appmap.Action{Label: e.Label, Kind: e.Kind, Feature: v.ByRef[e.Ref], Status: appmap.StatusInput})
		}
	}
	return s
}

func TestIssue481SavedMapHidesSecretsInFeaturesAndCores(t *testing.T) {
	for _, c := range issue481Secrets {
		t.Run(c.name, func(t *testing.T) {
			d := &Dev{}
			if err := d.keepSecrets(map[string]string{"PW": c.secret}); err != nil {
				t.Fatal(err)
			}
			app := "com.example.shop"
			listings := []*look.Listing{
				{Platform: "android", App: app, Elements: []*look.Element{{Ref: 1, Kind: "TextField", Label: c.secret, Tappable: true}}},
				{Platform: "android", App: app, Elements: []*look.Element{{Ref: 1, Kind: "Text", Label: "Signed in as " + c.secret}}},
				{Platform: "android", App: app, Elements: []*look.Element{{Ref: 1, Kind: "Heading", Label: "Hi " + c.secret}}},
			}
			m := appmap.New(app, "android", []string{"launchApp"})
			d.hideSecretsIn(m)
			for i, l := range listings {
				m.Screens = append(m.Screens, issue481Screen(m, "s"+string(rune('1'+i)), l))
			}
			path := filepath.Join(t.TempDir(), "map.json")
			if err := m.Save(path); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			saved := string(data)
			prefix := string([]rune(c.normalised)[:10])
			for what, form := range map[string]string{"secret": c.secret, "normalised form": c.normalised, "normalised prefix": prefix} {
				if strings.Contains(saved, form) {
					t.Errorf("the saved map holds the secret's %s %q:\n%s", what, form, saved)
				}
			}
			if !strings.Contains(saved, "${PW}") {
				t.Errorf("the saved map does not name the secret:\n%s", saved)
			}
		})
	}
}
