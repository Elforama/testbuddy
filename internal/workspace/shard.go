package workspace

import (
	"fmt"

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
	for _, f := range p.Flows[p.Sequential:] {
		units = append(units, []*flow.Flow{f})
	}
	sizes := make([]int, count)
	var mine []*flow.Flow
	sequential := 0
	for k, u := range units {
		b := lightest(sizes)
		sizes[b] += len(u)
		if b != index-1 {
			continue
		}
		if k == 0 && p.Sequential > 0 {
			sequential = len(u)
		}
		mine = append(mine, u...)
	}
	p.Flows, p.Sequential = mine, sequential
	return nil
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
