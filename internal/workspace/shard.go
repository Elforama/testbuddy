package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/elforama/testbuddy/internal/flow"
)

func (p *Plan) Shard(index, count int) error {
	if count < 1 {
		return fmt.Errorf("want at least 1 shard, not %d", count)
	}
	if index < 1 || index > count {
		return fmt.Errorf("shard %d is not one of 1 to %d", index, count)
	}
	var units [][]*flow.Flow
	if p.Sequential > 0 {
		units = append(units, p.Flows[:p.Sequential])
	}
	rest := append([]*flow.Flow(nil), p.Flows[p.Sequential:]...)
	sort.SliceStable(rest, func(i, j int) bool { return shardKey(rest[i]) < shardKey(rest[j]) })
	for _, f := range rest {
		units = append(units, []*flow.Flow{f})
	}
	sizes := make([]int, count)
	mine := map[*flow.Flow]bool{}
	for _, u := range units {
		b := lightest(sizes)
		sizes[b] += len(u)
		if b == index-1 {
			for _, f := range u {
				mine[f] = true
			}
		}
	}
	var kept []*flow.Flow
	sequential := 0
	for i, f := range p.Flows {
		if !mine[f] {
			continue
		}
		if i < p.Sequential {
			sequential++
		}
		kept = append(kept, f)
	}
	p.Flows, p.Sequential = kept, sequential
	return nil
}

func shardKey(f *flow.Flow) string {
	abs, err := filepath.Abs(f.Path)
	if err != nil {
		return filepath.ToSlash(f.Path)
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, abs); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

func lightest(sizes []int) int {
	best := 0
	for i, n := range sizes {
		if n < sizes[best] {
			best = i
		}
	}
	return best
}
