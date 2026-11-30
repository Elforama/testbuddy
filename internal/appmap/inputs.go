package appmap

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type InputRule struct {
	Match *regexp.Regexp
	Value string
}

type Inputs struct {
	Rules []InputRule
}

var autoInputs = []struct{ pattern, value string }{
	{`e-?mail`, "tester@example.com"},
	{`zip|postal|post.?code|pin.?code`, "94103"},
	{`pass(word|code)?|\bpin\b`, "Test-1234"},
	{`phone|mobile|\btel(ephone)?\b`, "5550100"},
	{`\bage\b|number|amount|quantity|\bcount\b|code\b`, "42"},
	{`url|website|\blink\b`, "https://example.com"},
	{`\bdate\b|birth`, "2026-01-15"},
	{`first.?name`, "Test"},
	{`last.?name|surname`, "User"},
	{`user.?name|login`, "tester"},
	{`name`, "Test User"},
	{`city`, "Springfield"},
	{`country`, "Canada"},
	{`search|query|\bfind\b`, "test"},
	{`.`, "test"},
}

func AutoInputs() *Inputs {
	in := &Inputs{}
	for _, a := range autoInputs {
		in.Rules = append(in.Rules, InputRule{regexp.MustCompile("(?i)" + a.pattern), a.value})
	}
	return in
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
	for _, r := range in.Rules {
		for _, text := range []string{a.ID, a.Hint, strings.TrimPrefix(a.Label, "#")} {
			if text != "" && (r.Match.MatchString(text) || r.Match.MatchString(idWordEdge.ReplaceAllString(text, "$1 $2"))) {
				return r.Value, true
			}
		}
	}
	return "", false
}
