package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIssue513SymlinkedFlowsFolderIsWalked(t *testing.T) {
	real := writeTree(t, map[string]string{"a.yaml": flowSrc(""), "b.yaml": flowSrc("")})
	link := filepath.Join(t.TempDir(), "flows")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{link, link + string(filepath.Separator)} {
		p, err := Build([]string{arg}, Options{})
		if err != nil {
			t.Fatalf("Build(%q): %v", arg, err)
		}
		if got, want := rels(t, link, p), []string{"a.yaml", "b.yaml"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("Build(%q) found %v, want %v", arg, got, want)
		}
	}
}
