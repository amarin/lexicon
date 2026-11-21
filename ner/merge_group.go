package ner

import "slices"

// mergeGroup is the equivalence class of spans that share the same byte
// range and type across the inputs of MergeResults. Members are kept in
// input-then-position order, so members[0] is the earliest occurrence.
type mergeGroup struct {
	start, end int
	typ        string
	members    []Span // raw input spans
	in         []int  // parallel: input index of members[i]
	pos        []int  // parallel: span position of members[i] in its input
	priority   int
	index      int
	nested     bool // set by resolution: strictly inside a kept span
}

func newMergeGroup(s Span, in, pos int) *mergeGroup {
	return &mergeGroup{
		start: s.Start, end: s.End, typ: s.Type,
		members: []Span{s}, in: []int{in}, pos: []int{pos},
	}
}

func (g *mergeGroup) add(s Span, in, pos int) {
	g.members = append(g.members, s)
	g.in = append(g.in, in)
	g.pos = append(g.pos, pos)
}

func (g *mergeGroup) firstInput() int { return g.in[0] }
func (g *mergeGroup) firstPos() int   { return g.pos[0] }

// best returns the group's highest score and the input and span position of
// the earliest occurrence that achieves it.
func (g *mergeGroup) best() (float32, int, int) {
	max := g.members[0].Score
	for _, m := range g.members {
		if m.Score > max {
			max = m.Score
		}
	}
	for i, m := range g.members {
		if m.Score == max {
			return max, g.in[i], g.pos[i]
		}
	}
	return max, g.in[0], g.pos[0]
}

// coexist reports whether g and o both have a member in one input result.
func (g *mergeGroup) coexist(o *mergeGroup) bool {
	for i, j := 0, 0; i < len(g.in) && j < len(o.in); {
		switch {
		case g.in[i] < o.in[j]:
			i++
		case g.in[i] > o.in[j]:
			j++
		default:
			return true
		}
	}
	return false
}

// span combines the group's members into one output span: sorted distinct
// unions of refs and normal forms, attributes whose values conflict are
// dropped, the highest score, the union of flags, and distinct evidence in
// input order. It gains Ambiguous when the merged refs or normal forms are
// multiple.
func (g *mergeGroup) span() Span {
	m := g.members[0]
	sp := Span{
		Start:     m.Start,
		End:       m.End,
		RuneStart: m.RuneStart,
		RuneEnd:   m.RuneEnd,
		Surface:   m.Surface,
		Type:      m.Type,
	}
	var refs, normal, evidence []string
	attrs := map[string]string{}
	conflict := map[string]bool{}
	var flags SpanFlag
	score := m.Score
	for _, mem := range g.members {
		flags |= mem.Flags
		if mem.Score > score {
			score = mem.Score
		}
		refs = appendDistinct(refs, mem.Refs...)
		normal = appendDistinct(normal, mem.Normal...)
		evidence = appendDistinct(evidence, mem.Evidence...)
		for k, v := range mem.Attrs {
			if conflict[k] {
				continue
			}
			if old, ok := attrs[k]; ok && old != v {
				delete(attrs, k)
				conflict[k] = true
				continue
			}
			attrs[k] = v
		}
	}
	sp.Refs = sortedDistinct(refs)
	sp.Normal = sortedDistinct(normal)
	sp.Evidence = evidence
	sp.Flags = flags
	sp.Score = score
	if len(attrs) > 0 {
		sp.Attrs = attrs
	}
	if len(sp.Refs) > 1 || len(sp.Normal) > 1 {
		sp.Flags |= Ambiguous
	}
	return sp
}

// appendDistinct appends xs to dst that are not already present.
func appendDistinct(dst []string, xs ...string) []string {
	for _, x := range xs {
		if !slices.Contains(dst, x) {
			dst = append(dst, x)
		}
	}
	return dst
}

// sortedDistinct sorts and deduplicates xs.
func sortedDistinct(xs []string) []string {
	out := slices.Clone(xs)
	slices.Sort(out)
	return slices.Compact(out)
}
