package appmap

import (
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	clipMark       = "…"
	shortestHidden = 4
)

type secretForms struct {
	normed string
	forms  []string
	as     string
}

func (m *Map) secretForms() []secretForms {
	var out []secretForms
	for value, as := range m.Secrets {
		spaced := strings.Join(strings.Fields(value), " ")
		normed := normWhole(value)
		out = append(out, secretForms{normed: normed, forms: []string{spaced, normed}, as: as})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].normed) != len(out[j].normed) {
			return len(out[i].normed) > len(out[j].normed)
		}
		return out[i].normed+out[i].as < out[j].normed+out[j].as
	})
	return out
}

func (m *Map) hideText(text string) string {
	secrets := m.secretForms()
	text = hideNormCut(text, secrets)
	text = hideClipped(text, secrets)
	if m.Hide != nil {
		text = m.Hide.Replace(text)
	}
	for _, s := range secrets {
		if utf8.RuneCountInString(s.normed) >= shortestHidden {
			text = strings.ReplaceAll(text, s.normed, s.as)
		}
	}
	return text
}

func hideNormCut(text string, secrets []secretForms) string {
	r := []rune(text)
	start := len(r) - normCut
	if start < 1 || (r[start-1] != ':' && r[start-1] != '#') {
		return text
	}
	head, tail := string(r[:start]), string(r[start:])
	for _, s := range secrets {
		if n := startOfCutSecret(tail, []string{s.normed}); n > 0 {
			return head + tail[:len(tail)-n] + s.as
		}
	}
	return text
}

func hideClipped(text string, secrets []secretForms) string {
	if !strings.Contains(text, clipMark) {
		return text
	}
	parts := strings.Split(text, clipMark)
	for i := range parts[:len(parts)-1] {
		for _, s := range secrets {
			if n := startOfCutSecret(parts[i], s.forms); n > 0 {
				parts[i] = parts[i][:len(parts[i])-n] + s.as
				break
			}
		}
	}
	return strings.Join(parts, clipMark)
}

func startOfCutSecret(text string, forms []string) int {
	longest := 0
	for _, form := range forms {
		runes := []rune(form)
		for n := len(runes); n >= shortestHidden; n-- {
			if start := string(runes[:n]); strings.HasSuffix(text, start) {
				longest = max(longest, len(start))
				break
			}
		}
	}
	return longest
}
