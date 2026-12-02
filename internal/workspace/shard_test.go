package workspace

import (
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestShardSplitsFlowsEvenlyAndCoversEachOnce(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"a.yaml": flowSrc(""), "b.yaml": flowSrc(""), "c.yaml": flowSrc(""),
		"d.yaml": flowSrc(""), "e.yaml": flowSrc(""),
	})
	want := [][]string{{"a.yaml", "d.yaml"}, {"b.yaml", "e.yaml"}, {"c.yaml"}}
	for i := 1; i <= 3; i++ {
		p := mustBuild(t, []string{dir}, Options{})
		if err := p.Shard(i, 3); err != nil {
			t.Fatal(err)
		}
		if got := rels(t, dir, p); !reflect.DeepEqual(got, want[i-1]) {
			t.Errorf("shard %d/3: got %v want %v", i, got, want[i-1])
		}
	}
}

func TestShardKeepsExecutionOrderTogether(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"config.yaml": "executionOrder:\n  flowsOrder:\n    - login\n    - checkout\n",
		"login.yaml":  flowSrc("login"), "checkout.yaml": flowSrc("checkout"),
		"x.yaml": flowSrc(""), "y.yaml": flowSrc(""), "z.yaml": flowSrc(""),
	})
	got := map[int][]string{}
	seq := map[int]int{}
	for i := 1; i <= 2; i++ {
		p := mustBuild(t, []string{dir}, Options{})
		if err := p.Shard(i, 2); err != nil {
			t.Fatal(err)
		}
		got[i], seq[i] = rels(t, dir, p), p.Sequential
	}
	if want := []string{"login.yaml", "checkout.yaml", "z.yaml"}; !reflect.DeepEqual(got[1], want) || seq[1] != 2 {
		t.Errorf("shard 1/2: got %v (sequential %d), want %v (sequential 2)", got[1], seq[1], want)
	}
	if want := []string{"x.yaml", "y.yaml"}; !reflect.DeepEqual(got[2], want) || seq[2] != 0 {
		t.Errorf("shard 2/2: got %v (sequential %d), want %v (sequential 0)", got[2], seq[2], want)
	}
}

func TestShardWithMoreMachinesThanFlowsLeavesSomeEmpty(t *testing.T) {
	dir := writeTree(t, map[string]string{"a.yaml": flowSrc(""), "b.yaml": flowSrc("")})
	p := mustBuild(t, []string{dir}, Options{})
	if err := p.Shard(4, 4); err != nil {
		t.Fatal(err)
	}
	if len(p.Flows) != 0 {
		t.Errorf("shard 4/4 of 2 flows: got %v, want none", rels(t, dir, p))
	}
}

func TestShardRejectsBadNumbers(t *testing.T) {
	dir := writeTree(t, map[string]string{"a.yaml": flowSrc("")})
	for _, c := range [][2]int{{0, 2}, {3, 2}, {1, 0}, {-1, 3}} {
		p := mustBuild(t, []string{dir}, Options{})
		if err := p.Shard(c[0], c[1]); err == nil {
			t.Errorf("Shard(%d, %d): no error", c[0], c[1])
		}
	}
}

func TestShardIsTheSameWhateverOrderTheFilesAreGivenIn(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"a.yaml": flowSrc(""), "B.yaml": flowSrc(""), "c_x.yaml": flowSrc(""), "c-x.yaml": flowSrc(""),
	})
	files := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, filepath.Join(dir, n))
		}
		return out
	}
	share := func(paths []string, i int) []string {
		p := mustBuild(t, paths, Options{})
		if err := p.Shard(i, 2); err != nil {
			t.Fatal(err)
		}
		got := rels(t, dir, p)
		sort.Strings(got)
		return got
	}
	one := files("a.yaml", "B.yaml", "c_x.yaml", "c-x.yaml")
	other := files("c-x.yaml", "a.yaml", "c_x.yaml", "B.yaml")
	for i := 1; i <= 2; i++ {
		if a, b := share(one, i), share(other, i); !reflect.DeepEqual(a, b) {
			t.Errorf("shard %d/2: %v from one order, %v from another", i, a, b)
		}
	}
}
