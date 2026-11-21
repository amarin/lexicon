package ner_test

import (
	"strconv"
	"testing"

	"github.com/amarin/lexicon/ner"
)

func span(start, end int, typ string, score float32) ner.Span {
	return ner.Span{Start: start, End: end, Type: typ, Score: score}
}
func TestMergeOuterAfterInner(t *testing.T) {
	cfg := ner.MergeConfig{Nesting: map[string][]string{"person": {"surname"}}}
	res := ner.MergeResults([]ner.Result{{Spans: []ner.Span{span(0, 10, "person", 0.7)}}, {Spans: []ner.Span{span(2, 8, "surname", 0.8)}}}, cfg)
	if len(res.Spans) != 2 || !res.Spans[1].Flags.Has(ner.Nested) {
		t.Fatalf("inner must be Nested: %+v", res.Spans)
	}
}
func TestMergeContainedRangesShareBoundary(t *testing.T) {
	cfg := ner.MergeConfig{Nesting: map[string][]string{"person": {"surname"}}}
	outer := span(0, 10, "person", 0.7)
	for _, inner := range []ner.Span{span(0, 5, "surname", 0.8), span(5, 10, "surname", 0.8)} {
		res := ner.MergeResults([]ner.Result{{Spans: []ner.Span{outer}}, {Spans: []ner.Span{inner}}}, cfg)
		if len(res.Spans) != 2 || !res.Spans[1].Flags.Has(ner.Nested) {
			t.Fatalf("merge of [%d,%d) with outer: %+v", inner.Start, inner.End, res.Spans)
		}
	}
}

func TestOrderingWithUnrelatedEarlyInputs(t *testing.T) {
	res := ner.MergeResults([]ner.Result{{Spans: []ner.Span{span(0, 1, "other", 1)}}, {Spans: []ner.Span{span(3, 6, "surname", 0.9)}}, {Spans: []ner.Span{span(3, 6, "person", 0.8), span(3, 6, "surname", 0.8)}}}, ner.MergeConfig{})
	if len(res.Spans) != 3 || res.Spans[1].Type != "person" {
		t.Fatalf("wrong order: %+v", res.Spans)
	}
}
func TestMergeVersionCollision(t *testing.T) {
	rs := []ner.Result{{Version: "v1", Spans: []ner.Span{span(0, 10, "A", 1)}}, {Version: "v2", Spans: []ner.Span{span(2, 8, "a", 0.5)}}}
	left := ner.MergeResults(rs, ner.MergeConfig{Nesting: map[string][]string{"A": {"a"}, "B|C": {"d"}}})
	right := ner.MergeResults(rs, ner.MergeConfig{Nesting: map[string][]string{"A": {"a|B"}, "C": {"d"}}})
	t.Logf("left=%s/%d right=%s/%d", left.Version, len(left.Spans), right.Version, len(right.Spans))
	if left.Version == right.Version && len(left.Spans) != len(right.Spans) {
		t.Error("same version for configurations with different results")
	}
}

func BenchmarkMergeDisjoint(b *testing.B) {
	for _, n := range []int{1000, 4000, 16000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			rs := make([]ner.Result, 2)
			for i := 0; i < n; i++ {
				rs[i%2].Spans = append(rs[i%2].Spans, span(2*i, 2*i+1, "A", 1))
			}
			b.ResetTimer()
			for b.Loop() {
				ner.MergeResults(rs, ner.MergeConfig{})
			}
		})
	}
}

func TestMergedAlternativeEvidenceInputOrder(t *testing.T) {
	loser := span(0, 8, "surname", 0.5)
	loser.Evidence = []string{"first"}
	survivor := span(0, 8, "person", 1)
	survivor.Alternatives = []ner.Alternative{{Type: "surname", Score: 0.4, Evidence: []string{"second"}}}
	results := []ner.Result{{Spans: []ner.Span{loser}}, {Spans: []ner.Span{survivor}}}
	got := ner.MergeResults(results, ner.MergeConfig{}).Spans[0].Alternatives[0].Evidence
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("evidence = %v", got)
	}
}

func TestMergeVersionPreservesInvalidUTF8Types(t *testing.T) {
	const inner = "\xff"
	inputs := []ner.Result{
		{Version: "outer", Spans: []ner.Span{span(0, 10, "person", 1)}},
		{Version: "inner", Spans: []ner.Span{span(0, 5, inner, 0.5)}},
	}
	allowed := ner.MergeResults(inputs, ner.MergeConfig{Nesting: map[string][]string{"person": {inner}}})
	disallowed := ner.MergeResults(inputs, ner.MergeConfig{Nesting: map[string][]string{"person": {"\xfe"}}})
	if len(allowed.Spans) != 2 || len(disallowed.Spans) != 1 {
		t.Fatalf("got %d and %d spans, want 2 and 1", len(allowed.Spans), len(disallowed.Spans))
	}
	if allowed.Version == disallowed.Version {
		t.Fatalf("same version for different output: %s", allowed.Version)
	}
}
