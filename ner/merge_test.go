package ner

import (
	"reflect"
	"sort"
	"testing"
)

// ms builds a span with a fixed range and a few fields.
func ms(start, end int, typ string, refs, normal []string, score float32, flags SpanFlag) Span {
	return Span{
		Start: start, End: end, RuneStart: start, RuneEnd: end,
		Surface: typ, Type: typ,
		Normal: normal, Refs: refs, Score: score, Flags: flags,
	}
}

func TestMergeResultsEmpty(t *testing.T) {
	got := MergeResults(nil, MergeConfig{})
	if got.Version != "" || len(got.Spans) != 0 || len(got.Facts) != 0 {
		t.Fatalf("want empty result, got %+v", got)
	}
}

func TestMergeResultsSinglePassthrough(t *testing.T) {
	in := Result{
		Spans: []Span{
			ms(0, 6, "person", []string{"p1"}, []string{"Иванов"}, 0.9, 0),
			ms(0, 6, "surname", []string{"s1"}, []string{"Иванов"}, 0.8, 0),
		},
		Facts:   []Fact{{Kind: "born", Args: map[string]int{"p": 0}, Rule: "born"}},
		Version: "v1",
	}
	in.Spans[0].Surface = "Иванов"
	in.Spans[1].Surface = "Иванов"
	got := MergeResults([]Result{in}, MergeConfig{})
	if got.Version != "v1" {
		t.Fatalf("version = %q, want v1", got.Version)
	}
	if !reflect.DeepEqual(got.Spans, in.Spans) || !reflect.DeepEqual(got.Facts, in.Facts) {
		t.Fatalf("result changed:\n got %+v\nwant %+v", got, in)
	}
}

func TestMergeResultsDisjoint(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 3, "surname", nil, nil, 0.5, 0)}}
	b := Result{Spans: []Span{ms(5, 9, "place", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Spans) != 2 {
		t.Fatalf("want 2 spans, got %d", len(got.Spans))
	}
	if got.Spans[0].Start != 0 || got.Spans[1].Start != 5 {
		t.Fatalf("not in document order: %+v", got.Spans)
	}
}

func TestMergeResultsSeparateRefsAmbiguous(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 3, "surname", []string{"r1"}, nil, 0.5, 0)}}
	b := Result{Spans: []Span{ms(0, 3, "surname", []string{"r2"}, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Spans) != 1 {
		t.Fatalf("want 1 span, got %d", len(got.Spans))
	}
	s := got.Spans[0]
	if !s.Flags.Has(Ambiguous) {
		t.Fatalf("want Ambiguous, flags %v", s.Flags)
	}
	if !reflect.DeepEqual(s.Refs, []string{"r1", "r2"}) {
		t.Fatalf("refs = %v", s.Refs)
	}
}

func TestMergeResultsConflictingAttrsDropped(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 3, "surname", nil, nil, 0.5, 0)}}
	a.Spans[0].Attrs = map[string]string{"x": "1", "y": "same"}
	b := Result{Spans: []Span{ms(0, 3, "surname", nil, nil, 0.5, 0)}}
	b.Spans[0].Attrs = map[string]string{"x": "2", "y": "same"}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	s := got.Spans[0]
	if v, ok := s.Attrs["x"]; ok {
		t.Fatalf("conflicting attr x kept = %q", v)
	}
	if v, ok := s.Attrs["y"]; !ok || v != "same" {
		t.Fatalf("equal attr y lost: %v", s.Attrs)
	}
}

func TestMergeResultsLowerScoreAlternative(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 2, "person", nil, nil, 0.9, 0)}}
	b := Result{Spans: []Span{ms(0, 2, "given_name", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Spans) != 1 {
		t.Fatalf("want 1 span, got %d", len(got.Spans))
	}
	s := got.Spans[0]
	if s.Type != "person" {
		t.Fatalf("survivor type = %q", s.Type)
	}
	if s.Flags.Has(Ambiguous) {
		t.Fatalf("a lone lower alternative must not set Ambiguous")
	}
	if len(s.Alternatives) != 1 || s.Alternatives[0].Type != "given_name" {
		t.Fatalf("alternatives = %+v", s.Alternatives)
	}
}

func TestMergeResultsTypeTieEarlierWins(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 2, "person", nil, nil, 0.7, 0)}}
	b := Result{Spans: []Span{ms(0, 2, "given_name", nil, nil, 0.7, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	s := got.Spans[0]
	if s.Type != "person" {
		t.Fatalf("survivor = %q, want person (earlier input)", s.Type)
	}
	if !s.Flags.Has(Ambiguous) {
		t.Fatalf("tie between types must set Ambiguous")
	}
}

func TestMergeResultsSameRangePartsCoexist(t *testing.T) {
	// One input has a same-range person + nested surname; another a disjoint span.
	a := Result{Spans: []Span{
		ms(0, 10, "person", nil, nil, 0.9, 0),
		ms(4, 10, "surname", nil, nil, 0.8, 0),
	}}
	b := Result{Spans: []Span{ms(12, 16, "place", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Spans) != 3 {
		t.Fatalf("want 3 spans, got %d: %+v", len(got.Spans), got.Spans)
	}
	// person precedes its part at the same start? No: person at 0, surname at 4, place at 12.
	if got.Spans[0].Type != "person" || got.Spans[1].Type != "surname" || got.Spans[2].Type != "place" {
		t.Fatalf("order = %+v", typesOf(got.Spans))
	}
}

// TestMergeResultsTransitiveConflict: A overlaps B, B overlaps C, A and C
// disjoint, scores A > B > C. A and C survive, B dropped.
func TestMergeResultsTransitiveConflict(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 5, "A", nil, nil, 0.9, 0)}}
	b := Result{Spans: []Span{ms(3, 8, "B", nil, nil, 0.6, 0)}}
	c := Result{Spans: []Span{ms(7, 12, "C", nil, nil, 0.3, 0)}}
	got := MergeResults([]Result{a, b, c}, MergeConfig{})
	gotT := typesOf(got.Spans)
	sort.Strings(gotT)
	if !reflect.DeepEqual(gotT, []string{"A", "C"}) {
		t.Fatalf("survivors = %v, want [A C]", gotT)
	}
}

func TestMergeResultsCrossResultNesting(t *testing.T) {
	outer := Result{Spans: []Span{ms(0, 10, "person", nil, nil, 0.9, 0)}}
	inner := Result{Spans: []Span{ms(4, 8, "given_name", nil, nil, 0.8, 0)}}
	got := MergeResults([]Result{outer, inner}, MergeConfig{Nesting: map[string][]string{"person": {"given_name"}}})
	if len(got.Spans) != 2 {
		t.Fatalf("want 2 spans, got %d", len(got.Spans))
	}
	var g Span
	for _, s := range got.Spans {
		if s.Type == "given_name" {
			g = s
		}
	}
	if !g.Flags.Has(Nested) {
		t.Fatalf("given_name should be Nested, flags %v", g.Flags)
	}
}

func TestMergeResultsCrossResultNestingDisallowed(t *testing.T) {
	outer := Result{Spans: []Span{ms(0, 10, "person", nil, nil, 0.9, 0)}}
	inner := Result{Spans: []Span{ms(4, 8, "given_name", nil, nil, 0.8, 0)}}
	got := MergeResults([]Result{outer, inner}, MergeConfig{})
	// Without nesting config the contained cross-result span is dropped.
	if len(got.Spans) != 1 || got.Spans[0].Type != "person" {
		t.Fatalf("without nesting only person survives: %+v", typesOf(got.Spans))
	}
}

func TestMergeResultsFactFollowsCoalescedSpan(t *testing.T) {
	a := Result{
		Spans: []Span{ms(0, 3, "surname", []string{"r1"}, nil, 0.5, 0)},
		Facts: []Fact{{Kind: "k", Args: map[string]int{"s": 0}, Rule: "r"}},
	}
	b := Result{Spans: []Span{ms(0, 3, "surname", []string{"r2"}, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Facts) != 1 {
		t.Fatalf("want 1 fact, got %d", len(got.Facts))
	}
	if got.Facts[0].Args["s"] != 0 {
		t.Fatalf("fact arg = %d, want 0 (coalesced span position)", got.Facts[0].Args["s"])
	}
}

func TestMergeResultsFactDroppedSpanOmitted(t *testing.T) {
	a := Result{
		Spans: []Span{ms(0, 3, "person", nil, nil, 0.9, 0)},
		Facts: []Fact{{Kind: "k", Args: map[string]int{"s": 0}, Rule: "r"}},
	}
	b := Result{Spans: []Span{ms(0, 3, "given_name", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	// a's span (person) survives, so its fact survives too.
	if len(got.Facts) != 1 {
		t.Fatalf("surviving span's fact should remain, got %d", len(got.Facts))
	}
}

func TestMergeResultsFactOmittedWhenArgumentLoses(t *testing.T) {
	// a's given_name loses to b's person on the same range.
	a := Result{
		Spans: []Span{ms(0, 3, "given_name", nil, nil, 0.4, 0)},
		Facts: []Fact{{Kind: "k", Args: map[string]int{"s": 0}, Rule: "r"}},
	}
	b := Result{Spans: []Span{ms(0, 3, "person", nil, nil, 0.9, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	if len(got.Facts) != 0 {
		t.Fatalf("fact with a losing argument must be omitted, got %d", len(got.Facts))
	}
}

func TestMergeResultsVersionChangesWithInputOrder(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 3, "surname", nil, nil, 0.5, 0)}, Version: "va"}
	b := Result{Spans: []Span{ms(0, 3, "given_name", nil, nil, 0.5, 0)}, Version: "vb"}
	got1 := MergeResults([]Result{a, b}, MergeConfig{})
	got2 := MergeResults([]Result{b, a}, MergeConfig{})
	if got1.Version == got2.Version {
		t.Fatalf("version must change when input order changes")
	}
	if got1.Version == "" || got1.Version == "va" || got1.Version == "vb" {
		t.Fatalf("version not merge-specific: %q", got1.Version)
	}
}

func TestMergeResultsVersionStableUnderNestingKeyOrder(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 10, "person", nil, nil, 0.9, 0)}, Version: "va"}
	b := Result{Spans: []Span{ms(12, 16, "place", nil, nil, 0.5, 0)}, Version: "vb"}
	n1 := MergeConfig{Nesting: map[string][]string{"person": {"given_name", "surname"}}}
	n2 := MergeConfig{Nesting: map[string][]string{"person": {"surname", "given_name"}}}
	got1 := MergeResults([]Result{a, b}, n1)
	got2 := MergeResults([]Result{a, b}, n2)
	if got1.Version != got2.Version {
		t.Fatalf("equivalent nesting must give the same version")
	}
}

func TestMergeResultsVersionChangesWithNesting(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 10, "person", nil, nil, 0.9, 0)}, Version: "va"}
	b := Result{Spans: []Span{ms(12, 16, "place", nil, nil, 0.5, 0)}, Version: "vb"}
	got1 := MergeResults([]Result{a, b}, MergeConfig{})
	got2 := MergeResults([]Result{a, b}, MergeConfig{Nesting: map[string][]string{"person": {"given_name"}}})
	if got1.Version == got2.Version {
		t.Fatalf("version must change when nesting changes")
	}
}

// TestMergeResultsSameRangeEarliestInputFirst: at an identical range the
// earliest input holding ≥2 members is emitted first, in that input's order.
func TestMergeResultsSameRangeEarliestInputFirst(t *testing.T) {
	// Input 0 has surname + person on the same range; input 1 adds a disjoint one.
	a := Result{Spans: []Span{
		ms(0, 3, "person", nil, nil, 0.9, 0),
		ms(0, 3, "surname", nil, nil, 0.8, 0),
	}}
	b := Result{Spans: []Span{ms(4, 7, "place", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	// person (idx0) before surname (idx1) within the same range, then place.
	if got.Spans[0].Type != "person" || got.Spans[1].Type != "surname" || got.Spans[2].Type != "place" {
		t.Fatalf("same-range order wrong: %+v", typesOf(got.Spans))
	}
}

// TestMergeResultsInputAlternativesPreserved: a surviving span's own
// alternatives are carried over, except when the alternative's type survives
// as a span at that range.
func TestMergeResultsInputAlternativesPreserved(t *testing.T) {
	a := Result{Spans: []Span{
		ms(0, 3, "person", nil, nil, 0.9, 0),
	}}
	a.Spans[0].Alternatives = []Alternative{{Type: "place", Score: 0.2}}
	b := Result{Spans: []Span{ms(4, 7, "place", nil, nil, 0.5, 0)}}
	got := MergeResults([]Result{a, b}, MergeConfig{})
	p := got.Spans[0]
	if len(p.Alternatives) != 1 || p.Alternatives[0].Type != "place" {
		t.Fatalf("input alternative not preserved: %+v", p.Alternatives)
	}

	// Now place coexists with person in the same input (same range): both
	// survive, so person's input alternative of type place is omitted.
	c := Result{Spans: []Span{
		ms(0, 3, "person", nil, nil, 0.9, 0),
		ms(0, 3, "place", nil, nil, 0.8, 0),
	}}
	c.Spans[0].Alternatives = []Alternative{{Type: "place", Score: 0.2}}
	d := Result{Spans: []Span{ms(0, 3, "place", nil, nil, 0.8, 0)}}
	got = MergeResults([]Result{c, d}, MergeConfig{})
	for _, s := range got.Spans {
		if s.Type == "person" && len(s.Alternatives) != 0 {
			t.Fatalf("alternative whose type survived at the range must be omitted: %+v", s.Alternatives)
		}
	}
}

func TestMergeResultsMultipleSameTypeAltsCombined(t *testing.T) {
	a := Result{Spans: []Span{ms(0, 2, "person", []string{"r0"}, nil, 0.9, 0)}}
	b := Result{Spans: []Span{ms(0, 2, "given_name", []string{"r1"}, []string{"Иван"}, 0.5, 0)}}
	c := Result{Spans: []Span{ms(0, 2, "given_name", []string{"r2"}, []string{"Иван"}, 0.4, 0)}}
	got := MergeResults([]Result{a, b, c}, MergeConfig{})
	s := got.Spans[0]
	if s.Type != "person" {
		t.Fatalf("survivor = %q", s.Type)
	}
	if len(s.Alternatives) != 1 {
		t.Fatalf("want 1 combined alternative, got %+v", s.Alternatives)
	}
	al := s.Alternatives[0]
	if !reflect.DeepEqual(al.Refs, []string{"r1", "r2"}) {
		t.Fatalf("combined refs = %v", al.Refs)
	}
	if al.Score != 0.5 {
		t.Fatalf("combined score = %v, want 0.5", al.Score)
	}
}

func typesOf(spans []Span) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Type
	}
	return out
}
