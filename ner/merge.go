package ner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

// mergeVersion identifies the MergeResults algorithm; it is part of the
// merged Result.Version. Bump it on any change of merge behaviour so hosts
// invalidate spans stored from an older build.
const mergeVersion = "merge-1"

// MergeResults combines finished results extracted from the same document
// text, preserving surviving spans and their facts across classification
// kits. It returns an empty result for no inputs and the single input
// unchanged (including its version) for one. See the ner-merge spec.
func MergeResults(results []Result, cfg MergeConfig) Result {
	switch len(results) {
	case 0:
		return Result{}
	case 1:
		return results[0]
	}
	nesting := nestingMap(cfg.Nesting)
	groups := coalesceSpans(results)

	// Resolution order: descending score, then the earlier input result,
	// then the earlier span position of the highest-scoring occurrence.
	ordered := make([]*mergeGroup, len(groups))
	copy(ordered, groups)
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		as, ai, ap := a.best()
		bs, bi, bp := b.best()
		switch {
		case as != bs:
			return as > bs
		case ai != bi:
			return ai < bi
		default:
			return ap < bp
		}
	})

	var kept []*mergeGroup
	altFor := map[*mergeGroup][]*mergeGroup{} // survivor -> equal-range losers
	for _, g := range ordered {
		var blocker *mergeGroup
		for _, k := range kept {
			if !compatible(g, k, nesting) {
				blocker = k
				break
			}
		}
		if blocker != nil {
			if sameRange(g, blocker) {
				altFor[blocker] = append(altFor[blocker], g)
			}
			continue
		}
		for _, k := range kept {
			if inner, _, ok := strictContainment(g, k); ok && nestingAllows(nesting, inner.typ, k.typ) {
				inner.nested = true
			}
		}
		kept = append(kept, g)
	}

	// Map each input span to the kept group it coalesced into, then to its
	// output position.
	groupOf := make([][]*mergeGroup, len(results))
	for in, r := range results {
		groupOf[in] = make([]*mergeGroup, len(r.Spans))
		for pos, s := range r.Spans {
			groupOf[in][pos] = groupByKey(groups, s.Start, s.End, s.Type)
		}
	}
	posOf := make(map[*mergeGroup]int, len(kept))
	spans := outputOrder(kept, altFor, posOf)

	return Result{
		Spans:   spans,
		Facts:   remapFacts(results, groupOf, posOf),
		Version: mergeResultVersion(results, cfg.Nesting),
	}
}

// coalesceSpans groups every input span by byte range and type, keeping
// members in input-then-position order.
func coalesceSpans(results []Result) []*mergeGroup {
	keyed := map[rangeKey]*mergeGroup{}
	var order []*mergeGroup
	for in, r := range results {
		for pos, s := range r.Spans {
			k := rangeKey{s.Start, s.End, s.Type}
			if g, ok := keyed[k]; ok {
				g.add(s, in, pos)
				continue
			}
			g := newMergeGroup(s, in, pos)
			keyed[k] = g
			order = append(order, g)
		}
	}
	return order
}

// groupByKey recovers the group of an input span's range and type.
func groupByKey(groups []*mergeGroup, start, end int, typ string) *mergeGroup {
	for _, g := range groups {
		if g.start == start && g.end == end && g.typ == typ {
			return g
		}
	}
	return nil
}

// outputOrder lays the kept groups out in document order: ascending start,
// then descending length. It records each group's output position in posOf.
func outputOrder(kept []*mergeGroup, altFor map[*mergeGroup][]*mergeGroup, posOf map[*mergeGroup]int) []Span {
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].start != kept[j].start {
			return kept[i].start < kept[j].start
		}
		return kept[i].end > kept[j].end
	})

	var out []Span
	pos := 0
	i := 0
	for i < len(kept) {
		j := i
		for j < len(kept) && sameRange(kept[i], kept[j]) {
			j++
		}
		keptTypes := make(map[string]bool, j-i)
		for _, g := range kept[i:j] {
			keptTypes[g.typ] = true
		}
		for _, g := range orderSameRange(kept[i:j]) {
			posOf[g] = pos
			pos++
			sp := g.span()
			if g.nested {
				sp.Flags |= Nested
			}
			sp.Alternatives = alternativesFor(g, altFor[g], keptTypes)
			for _, a := range sp.Alternatives {
				if a.Score == sp.Score {
					sp.Flags |= Ambiguous
					break
				}
			}
			out = append(out, sp)
		}
		i = j
	}
	return out
}

// orderSameRange orders the groups of one range: first the members of the
// earliest input holding two or more of them (in that input's order), then
// the rest by first input and span position.
func orderSameRange(run []*mergeGroup) []*mergeGroup {
	e := earliestInputWithTwo(run)
	var head, rest []*mergeGroup
	if e >= 0 {
		for _, g := range run {
			if g.posIn(e) >= 0 {
				head = append(head, g)
			} else {
				rest = append(rest, g)
			}
		}
		sort.SliceStable(head, func(i, j int) bool { return head[i].posIn(e) < head[j].posIn(e) })
	} else {
		rest = run
	}
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].firstInput() != rest[j].firstInput() {
			return rest[i].firstInput() < rest[j].firstInput()
		}
		return rest[i].firstPos() < rest[j].firstPos()
	})
	return append(head, rest...)
}

// posIn returns the span position of the group's member in input e, or -1.
func (g *mergeGroup) posIn(e int) int {
	best := -1
	for i, in := range g.in {
		if in == e && (best < 0 || g.pos[i] < best) {
			best = g.pos[i]
		}
	}
	return best
}

// earliestInputWithTwo returns the smallest input index holding members of
// at least two of the groups, or -1 when no input holds two.
func earliestInputWithTwo(run []*mergeGroup) int {
	for e := 0; ; e++ {
		n := 0
		for _, g := range run {
			if g.posIn(e) >= 0 {
				n++
			}
		}
		if n >= 2 {
			return e
		}
		if n == 0 {
			return -1
		}
	}
}

// altSource is one raw alternative before it is combined by type.
type altSource struct {
	typ      string
	refs     []string
	normal   []string
	attrs    map[string]string
	score    float32
	evidence []string
}

// alternativesFor assembles a survivor's alternatives: the input
// alternatives of its members plus the equal-range losers, dropping any type
// that survived at the range, combined by type and sorted by descending
// score then type. It sets Ambiguous on sp when an alternative ties the
// survivor's score.
func alternativesFor(g *mergeGroup, losers []*mergeGroup, keptTypes map[string]bool) []Alternative {
	var srcs []altSource
	for _, m := range g.members {
		for _, a := range m.Alternatives {
			if keptTypes[a.Type] {
				continue
			}
			srcs = append(srcs, altSource{a.Type, a.Refs, a.Normal, a.Attrs, a.Score, a.Evidence})
		}
	}
	for _, l := range losers {
		for _, m := range l.members {
			srcs = append(srcs, altSource{l.typ, m.Refs, m.Normal, m.Attrs, m.Score, m.Evidence})
		}
	}
	if len(srcs) == 0 {
		return nil
	}

	byType := map[string][]altSource{}
	var order []string
	for _, s := range srcs {
		if _, ok := byType[s.typ]; !ok {
			order = append(order, s.typ)
		}
		byType[s.typ] = append(byType[s.typ], s)
	}

	alts := make([]Alternative, 0, len(order))
	for _, typ := range order {
		ss := byType[typ]
		a := Alternative{Type: typ, Score: ss[0].score}
		var refs, normal, evidence []string
		attrs := map[string]string{}
		conflict := map[string]bool{}
		for _, s := range ss {
			if s.score > a.Score {
				a.Score = s.score
			}
			refs = appendDistinct(refs, s.refs...)
			normal = appendDistinct(normal, s.normal...)
			evidence = appendDistinct(evidence, s.evidence...)
			for k, v := range s.attrs {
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
		a.Refs = sortedDistinct(refs)
		a.Normal = sortedDistinct(normal)
		a.Evidence = evidence
		if len(attrs) > 0 {
			a.Attrs = attrs
		}
		alts = append(alts, a)
	}
	sort.SliceStable(alts, func(i, j int) bool {
		if alts[i].Score != alts[j].Score {
			return alts[i].Score > alts[j].Score
		}
		return alts[i].Type < alts[j].Type
	})
	return alts
}

// nestingMap indexes cfg nesting for O(1) inner-under-outer lookup.
func nestingMap(in map[string][]string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for outer, inners := range in {
		m := map[string]bool{}
		for _, i := range inners {
			m[i] = true
		}
		out[outer] = m
	}
	return out
}

func nestingAllows(nesting map[string]map[string]bool, inner, outer string) bool {
	m, ok := nesting[outer]
	return ok && m[inner]
}

func sameRange(a, b *mergeGroup) bool { return a.start == b.start && a.end == b.end }

func disjoint(a, b *mergeGroup) bool { return a.end <= b.start || b.end <= a.start }

// strictContainment reports whether one range strictly contains the other,
// returning the inner group.
func strictContainment(a, b *mergeGroup) (inner, outer *mergeGroup, ok bool) {
	switch {
	case a.start > b.start && a.end < b.end:
		return a, b, true
	case b.start > a.start && b.end < a.end:
		return b, a, true
	}
	return nil, nil, false
}

func compatible(a, b *mergeGroup, nesting map[string]map[string]bool) bool {
	switch {
	case a.coexist(b):
		return true
	case disjoint(a, b):
		return true
	}
	inner, outer, ok := strictContainment(a, b)
	return ok && nestingAllows(nesting, inner.typ, outer.typ)
}

// remapFacts carries over facts in input result and fact order, rewriting
// each argument to the merged position of its surviving group, and omits a
// fact when any argument was dropped or survives only as an alternative.
func remapFacts(results []Result, groupOf [][]*mergeGroup, posOf map[*mergeGroup]int) []Fact {
	var out []Fact
	for in, r := range results {
		for _, f := range r.Facts {
			args := make(map[string]int, len(f.Args))
			ok := true
			for role, idx := range f.Args {
				g := groupOf[in][idx]
				p, kept := posOf[g]
				if !kept {
					ok = false
					break
				}
				args[role] = p
			}
			if ok {
				out = append(out, Fact{Kind: f.Kind, Args: args, Rule: f.Rule})
			}
		}
	}
	return out
}

// mergeResultVersion derives the merged version from the merge algorithm
// version, the input versions in order with repetitions, and the effective
// nesting allowlist. Equivalent nesting maps yield the same version.
func mergeResultVersion(results []Result, nesting map[string][]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s", mergeVersion)
	for _, r := range results {
		fmt.Fprintf(h, "\x00%s", r.Version)
	}
	set := map[string]bool{}
	for outer, inners := range nesting {
		for _, in := range inners {
			set[outer+">\x00"+in] = true
		}
	}
	pairs := make([]string, 0, len(set))
	for p := range set {
		pairs = append(pairs, p)
	}
	sort.Strings(pairs)
	fmt.Fprintf(h, "\x00nesting\x00%d", len(pairs))
	for _, p := range pairs {
		fmt.Fprintf(h, "%s|", p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
