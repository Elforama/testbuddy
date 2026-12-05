package flow

import (
	"strings"
	"testing"
)

func TestIssue490SelfReferencingAliasIsAnError(t *testing.T) {
	_, err := parse(t, "appId: com.x\n---\n- &c {repeat: {times: 1, commands: [*c]}}\n")
	if err == nil || !strings.Contains(err.Error(), "alias *c refers to a node that contains it") {
		t.Fatalf("err = %v, want an error naming alias *c", err)
	}
}

func TestIssue490AliasedScalarInSelector(t *testing.T) {
	f, err := parse(t, `appId: com.x
---
- tapOn:
    text: &missing "No such text"
- assertVisible:
    text: *missing
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s := f.Commands[1].Selector; s == nil || s.Text != "No such text" {
		t.Errorf("assertVisible {text: *missing} selector = %+v, want text %q", s, "No such text")
	}
}

func TestIssue490AliasedSelector(t *testing.T) {
	f, err := parse(t, `appId: com.x
---
- tapOn: &ok
    text: OK
- tapOn: *ok
`)
	if err != nil {
		t.Fatalf("an aliased selector is valid YAML, got %v", err)
	}
	if s := f.Commands[1].Selector; s == nil || s.Text != "OK" {
		t.Errorf("second tapOn selector = %+v, want text OK", s)
	}
}

func TestIssue490AliasedCommand(t *testing.T) {
	src := "- &login\n  tapOn: Login\n- *login\n"
	f, err := parse(t, "appId: com.x\n---\n"+src)
	if err != nil {
		t.Fatalf("an aliased command is valid YAML, got %v", err)
	}
	inline, err := ParseCommands(t.TempDir(), []byte(src))
	if err != nil {
		t.Fatalf("ParseCommands: an aliased command is valid YAML, got %v", err)
	}
	for _, cmds := range [][]*Command{f.Commands, inline} {
		if len(cmds) != 2 || cmds[1].Name != "tapOn" || cmds[1].Selector == nil || cmds[1].Selector.Text != "Login" {
			t.Errorf("commands = %+v, want two tapOn Login", cmds)
		}
	}
}
