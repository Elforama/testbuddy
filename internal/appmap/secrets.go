package appmap

import (
	"context"
	"sort"
	"strings"

	"github.com/elforama/testbuddy/internal/look"
)

const (
	clipMark       = "…"
	shortestHidden = 6
)

type secretForm struct {
	spaced string
	as     string
}

func (m *Map) secretForms() []secretForm {
	var out []secretForm
	for value, as := range m.Secrets {
		out = append(out, secretForm{spaced: strings.Join(strings.Fields(value), " "), as: as})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].spaced) != len(out[j].spaced) {
			return len(out[i].spaced) > len(out[j].spaced)
		}
		return out[i].spaced+out[i].as < out[j].spaced+out[j].as
	})
	return out
}

func (m *Map) hideText(text string) string {
	text = hideClipped(text, m.secretForms())
	if m.Hide != nil {
		text = m.Hide.Replace(text)
	}
	return text
}

func (m *Map) View(l *look.Listing) *View {
	return Extract(m.hideListing(l))
}

func hideClipped(text string, secrets []secretForm) string {
	if !strings.Contains(text, clipMark) {
		return text
	}
	parts := strings.Split(text, clipMark)
	for i := range parts[:len(parts)-1] {
		for _, s := range secrets {
			if n := startOfCutSecret(parts[i], s.spaced); n > 0 {
				parts[i] = parts[i][:len(parts[i])-n] + s.as
				break
			}
		}
	}
	return strings.Join(parts, clipMark)
}

func startOfCutSecret(text, secret string) int {
	runes := []rune(secret)
	for n := len(runes); n >= shortestHidden; n-- {
		if start := string(runes[:n]); strings.HasSuffix(text, start) {
			return len(start)
		}
	}
	return 0
}

func (m *Map) hidesSecrets() bool {
	return m.Hide != nil || len(m.Secrets) > 0
}

func (m *Map) hideListing(l *look.Listing) *look.Listing {
	if l == nil || !m.hidesSecrets() {
		return l
	}
	out := *l
	out.Dialog = m.hideText(l.Dialog)
	out.Elements = make([]*look.Element, len(l.Elements))
	for i, e := range l.Elements {
		hidden := *e
		hidden.Label, hidden.Hint, hidden.Value = m.hideText(e.Label), m.hideText(e.Hint), m.hideText(e.Value)
		hidden.States = make([]string, len(e.States))
		for j, st := range e.States {
			hidden.States[j] = m.hideText(st)
		}
		out.Elements[i] = &hidden
	}
	return &out
}

type hidingDevice struct {
	Device
	m *Map
}

func (d hidingDevice) Read(ctx context.Context) (*look.Listing, error) {
	l, err := d.Device.Read(ctx)
	if err != nil {
		return l, err
	}
	return d.m.hideListing(l), nil
}
