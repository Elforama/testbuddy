package appmap

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type InputRule struct {
	Match *regexp.Regexp
	Value string
}

type Inputs struct {
	Rules []InputRule
	auto  bool
}

var kindsByName = []struct{ pattern, kind string }{
	{`e-?mail`, "email"},
	{`zip|postal|post.?code|pin.?code`, "zip"},
	{`pass(word|code)?|\bpin\b`, "password"},
	{`phone|mobile|\btel(ephone)?\b`, "phone"},
	{`\bage\b|number|amount|quantity|\bcount\b|code\b`, "number"},
	{`url|website|\blink\b`, "url"},
	{`\bdate\b|birth`, "date"},
	{`first.?name`, "first name"},
	{`last.?name|surname`, "last name"},
	{`user.?name|login`, "username"},
	{`name`, "name"},
	{`city`, "city"},
	{`country`, "country"},
	{`search|query|\bfind\b`, "search"},
}

var nameKinds = func() []InputRule {
	var rules []InputRule
	for _, k := range kindsByName {
		rules = append(rules, InputRule{regexp.MustCompile("(?i)" + k.pattern), k.kind})
	}
	return rules
}()

func token() string {
	const letters = "abcdefghijkmnpqrstuvwxyz23456789"
	b := make([]byte, 4)
	for i := range b {
		b[i] = letters[rand.IntN(len(letters))]
	}
	return string(b)
}

func Sample(kind string) string {
	switch kind {
	case "email":
		return "tester+" + token() + "@example.com"
	case "password":
		return "Test-" + token() + "9!"
	case "phone":
		return fmt.Sprintf("20255501%02d", rand.IntN(100))
	case "number":
		return strconv.Itoa(1 + rand.IntN(99))
	case "url":
		return "https://example.com/" + token()
	case "date":
		return fmt.Sprintf("2026-01-%02d", 10+rand.IntN(19))
	case "time":
		return fmt.Sprintf("%02d:%02d", 8+rand.IntN(10), 5*rand.IntN(12))
	case "zip":
		return "94103"
	case "first name":
		return "Test"
	case "last name":
		return "User"
	case "username":
		return "tester" + token()
	case "name":
		return "Test " + strings.ToUpper(token()[:1]) + token()
	case "city":
		return "Springfield"
	case "country":
		return "Canada"
	case "search":
		return "test"
	}
	return "test " + token()
}

func AutoInputs() *Inputs {
	return &Inputs{auto: true}
}

func fieldTexts(a *Action) []string {
	return []string{a.ID, a.Hint, strings.TrimPrefix(a.Label, "#")}
}

func match(rules []InputRule, a *Action) (string, bool) {
	for _, r := range rules {
		for _, text := range fieldTexts(a) {
			if text != "" && (r.Match.MatchString(text) || r.Match.MatchString(idWordEdge.ReplaceAllString(text, "$1 $2"))) {
				return r.Value, true
			}
		}
	}
	return "", false
}

func (in *Inputs) Kind(a *Action) string {
	if a.InputType != "" && a.InputType != "text" {
		return a.InputType
	}
	if kind, ok := match(nameKinds, a); ok {
		return kind
	}
	return "text"
}

func LoadInputs(path string) (*Inputs, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	in := &Inputs{}
	if len(doc.Content) == 0 {
		return in, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: expected a map of field pattern to value, like  email: qa@example.com", path)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		re, err := regexp.Compile("(?i)" + root.Content[i].Value)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %v", path, root.Content[i].Line, err)
		}
		in.Rules = append(in.Rules, InputRule{re, root.Content[i+1].Value})
	}
	return in, nil
}

func (in *Inputs) For(a *Action) (string, bool) {
	if in == nil {
		return "", false
	}
	if value, ok := match(in.Rules, a); ok {
		return value, true
	}
	if in.auto {
		return Sample(in.Kind(a)), true
	}
	return "", false
}
