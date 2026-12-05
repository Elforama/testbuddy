package workspace

import (
	"path/filepath"
	"reflect"
	"testing"
	"unicode/utf16"

	"github.com/elforama/testbuddy/internal/flow"
)

func utf16Bytes(s string, bigEndian bool) string {
	out := []byte{0xFF, 0xFE}
	if bigEndian {
		out = []byte{0xFE, 0xFF}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return string(out)
}

func TestIssue514UTF16FlowFoundInFolder(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"a.yaml":     flowSrc(""),
		"le.yaml":    utf16Bytes(flowSrc(""), false),
		"be.yaml":    utf16Bytes(flowSrc(""), true),
		"notes.yaml": utf16Bytes("key: value\n", false),
	})
	for _, name := range []string{"le.yaml", "be.yaml"} {
		if _, err := flow.ParseFile(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s does not parse on its own: %v", name, err)
		}
	}
	p, err := Build([]string{dir}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.yaml", "be.yaml", "le.yaml"}
	if got := rels(t, dir, p); !reflect.DeepEqual(got, want) {
		t.Fatalf("folder run picks %v, want %v", got, want)
	}
}
