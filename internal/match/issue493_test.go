package match

import "testing"

func TestIssue493JavaRegexClasses(t *testing.T) {
	for _, c := range []struct {
		pattern, text string
		match         bool
	}{
		{`\p{Upper}cenarios`, "Scenarios", true},
		{`Code \p{Digit}+`, "Code 1234", true},
		{`Code \p{Digit}+`, "Code 12a4", false},
		{`\p{Upper}\p{Lower}+`, "Hello", true},
		{`\p{Alnum}+`, "abc123", true},
		{`\p{Alpha}+`, "abc123", false},
		{`[\p{Alpha}\p{Digit}-]+`, "ab-12", true},
		{`\P{Digit}+`, "abc", true},
		{`\p{Punct}\p{Space}\p{Punct}`, "$ !", true},
		{`Total:\h+\$5`, "Total:\t $5", true},
		{`\p{IsLatin}+`, "Hola", true},
		{`\\p{Digit}`, `\p{Digit}`, true},
		{`Hello (world`, "Hello (world", true},
	} {
		if got := TextMatches(c.pattern, c.text); got != c.match {
			t.Errorf("TextMatches(%q, %q) = %v, want %v (compiles=%v)", c.pattern, c.text, got, c.match, Compiles(c.pattern))
		}
	}
}
