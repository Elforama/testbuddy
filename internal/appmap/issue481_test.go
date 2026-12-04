package appmap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var issue481Lead = strings.Repeat("a ", 35)

func issue481Shop() *fakeApp {
	f := shop()
	f.screen("home", title("Shop"), button("open_settings", "Settings"), button("open_catalog", "Catalog"),
		button("open_signin", "Sign in"), button("open_help", "Help"),
		button("open_profile", "s3cret!:"), button("open_card", issue481Lead+"hunter42pass"))
	f.screen("account", title("Account"), button("back", "Back"), title("Signed in as hunter42pass"))
	f.screen("profile", title("Profile"), button("back", "Back"), title("User hunterpass"))
	f.screen("card", title("Card"), button("back", "Back"))
	f.link("home", "open_profile", "profile")
	f.link("home", "open_card", "card")
	f.link("profile", "back", "<back>")
	f.link("card", "back", "<back>")
	return f
}

func issue481Secrets(m *Map) {
	m.Secrets = map[string]string{"hunter42pass": "${PW}", "hunterpass": "${NAME}", "s3cret!:": "${KEY}"}
	m.Hide = strings.NewReplacer("hunter42pass", "${PW}", "hunterpass", "${NAME}", "s3cret!:", "${KEY}")
}

func issue481Saved(t *testing.T) (*fakeApp, *Map, string) {
	t.Helper()
	f := issue481Shop()
	m := New(fakePkg, "android", []string{"launchApp"})
	issue481Secrets(m)
	resume(t, f, m, Options{Back: true})
	path := filepath.Join(t.TempDir(), "map.json")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	issue481Secrets(loaded)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return f, loaded, string(data)
}

func TestIssue481ALoadedMapKnowsScreensThatShowASecret(t *testing.T) {
	f, m, _ := issue481Saved(t)
	f.at, f.stack = "home", nil
	rep := checker(m, f).Check(context.Background())
	if !rep.Passed() {
		t.Errorf("check of the saved map fails on the same app:\n%s", rep.Text())
	}
	for _, name := range []string{"account", "profile"} {
		f.open(name)
		l, err := f.Read(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if p := m.Where(l); !p.Known || !strings.EqualFold(p.Screen, name) {
			t.Errorf("tb map where on %s: %+v", name, p)
		}
	}
	account := screenNamed(t, m, "Account")
	f.at, f.stack = "home", nil
	if err := checker(m, f).GoTo(context.Background(), account); err != nil {
		t.Errorf("tb map go Account: %v", err)
	}
}

func TestIssue481ALookAlikeOfADigitSecretStaysAsItIs(t *testing.T) {
	f := shop()
	f.screen("account", title("Account"), button("back", "Back"), title("Support +1 800 222 3333"))
	secrets := func(m *Map) {
		m.Secrets = map[string]string{"+1 555 123 4567": "${PHONE}"}
		m.Hide = strings.NewReplacer("+1 555 123 4567", "${PHONE}")
	}
	m := New(fakePkg, "android", []string{"launchApp"})
	secrets(m)
	resume(t, f, m, Options{Back: true})
	path := filepath.Join(t.TempDir(), "map.json")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	secrets(loaded)
	f.at, f.stack = "home", nil
	if rep := checker(loaded, f).Check(context.Background()); !rep.Passed() {
		t.Errorf("check of the saved map fails on the same app:\n%s", rep.Text())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Text:Support +0 0 0 0") || strings.Contains(string(data), "${PHONE}") {
		t.Errorf("the saved map masks a number that only looks like the secret")
	}
}

func TestIssue481SavedNamesHideTidiedSecrets(t *testing.T) {
	_, _, saved := issue481Saved(t)
	for _, form := range []string{"s3cret!", "hunter42p", "hunter0p", "hunterpass"} {
		if strings.Contains(saved, form) {
			t.Errorf("the saved map holds %q", form)
		}
	}
}

func TestIssue481HidingLeavesTextThatOnlyStartsLikeASecret(t *testing.T) {
	m := New(fakePkg, "android", nil)
	m.Secrets = map[string]string{"item98765": "${B}", "password123": "${PW}"}
	for _, text := range []string{"Text:item0", "Enter your pass…", "Forgot passw…", "Button:Use item0 now", "Text:Signed in as password0"} {
		if got := m.hideText(text); got != text {
			t.Errorf("hiding %q gives %q", text, got)
		}
	}
	for text, want := range map[string]string{"Signed in as password1…": "Signed in as ${PW}…", "Signed in as passwo…": "Signed in as ${PW}…"} {
		if got := m.hideText(text); got != want {
			t.Errorf("hiding %q gives %q, want %q", text, got, want)
		}
	}
}
