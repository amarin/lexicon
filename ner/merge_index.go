package ner

import (
	"slices"
	"sort"
)

// mergeIndex indexes retained groups by start. Each tree node tracks the
// greatest retained end in its subtree. A query prunes subtrees whose ends
// are too early or whose starts are too late to overlap.
type mergeIndex struct {
	groups []*mergeGroup
	ends   []int
	size   int
}

func newMergeIndex(groups []*mergeGroup) *mergeIndex {
	sorted := slices.Clone(groups)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })
	size := 1
	for size < len(sorted) {
		size *= 2
	}
	for i, group := range sorted {
		group.index = i
	}
	return &mergeIndex{groups: sorted, ends: make([]int, 2*size), size: size}
}

func (x *mergeIndex) add(group *mergeGroup) {
	for node := x.size + group.index; node > 0 && x.ends[node] < group.end; node /= 2 {
		x.ends[node] = group.end
	}
}

func (x *mergeIndex) overlaps(group *mergeGroup, out []*mergeGroup) []*mergeGroup {
	limit := sort.Search(len(x.groups), func(i int) bool { return x.groups[i].start >= group.end })
	return x.visit(1, 0, x.size, limit, group.start, out)
}

func (x *mergeIndex) visit(node, lo, hi, limit, start int, out []*mergeGroup) []*mergeGroup {
	if lo >= limit || x.ends[node] <= start {
		return out
	}
	if hi-lo == 1 {
		return append(out, x.groups[lo])
	}
	mid := (lo + hi) / 2
	out = x.visit(2*node, lo, mid, limit, start, out)
	return x.visit(2*node+1, mid, hi, limit, start, out)
}
