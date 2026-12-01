package appmap

import (
	"regexp"
	"testing"
)

func TestAutoInputsGiveASampleOfEachType(t *testing.T) {
	in := AutoInputs()
	shapes := map[string]*regexp.Regexp{
		"email":    regexp.MustCompile(`^tester\+[a-z0-9]{4}@example\.com$`),
		"password": regexp.MustCompile(`^Test-[a-z0-9]{4}9!$`),
		"phone":    regexp.MustCompile(`^20255501\d\d$`),
		"number":   regexp.MustCompile(`^[1-9]\d?$`),
		"url":      regexp.MustCompile(`^https://example\.com/[a-z0-9]{4}$`),
		"date":     regexp.MustCompile(`^2026-01-[12]\d$`),
		"text":     regexp.MustCompile(`^test [a-z0-9]{4}$`),
	}
	for kind, shape := range shapes {
		got, ok := in.For(&Action{Field: true, InputType: kind, Label: "Anything"})
		if !ok || !shape.MatchString(got) {
			t.Errorf("a %s field gets %q", kind, got)
		}
	}
}

func TestAFieldsOwnTypeWinsOverItsName(t *testing.T) {
	in := AutoInputs()
	if got := in.Kind(&Action{ID: "contact", InputType: "email"}); got != "email" {
		t.Errorf("an email field named contact is %q", got)
	}
	if got := in.Kind(&Action{ID: "email", InputType: "text"}); got != "email" {
		t.Errorf("a plain text field named email is %q", got)
	}
}

func TestAutoInputsDoNotRepeatThemselves(t *testing.T) {
	in := AutoInputs()
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		v, _ := in.For(&Action{ID: "list_name"})
		seen[v] = true
	}
	if len(seen) < 15 {
		t.Errorf("20 list names gave only %d different texts", len(seen))
	}
}
