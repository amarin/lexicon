package record

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
)

func reviewRequest(names ...string) Request {
	req := Request{Record: Event{ID: "e", Kind: "metric_birth", Revision: "1"}, Fields: []Field{{ID: "f", Kind: "child", Revision: "1"}}, Known: Context{Revision: "1"}}
	for _, name := range names {
		req.Known.Entities = append(req.Known.Entities, Entity{ID: name, Type: "person"})
	}
	return req
}

func reviewRun(t *testing.T, e *Engine, r Request) Result {
	t.Helper()
	got, err := e.Extract(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEachHonoursDecisionsAndDoubt(t *testing.T) {
	e := eventEngine(t)
	r := reviewRequest("c", "p", "q")
	r.Known.Roles = []Assignment{
		{ID: "r-child", Entity: "c", Role: "child", State: "confirmed", Field: "f"},
		{ID: "p1", Entity: "p", Role: "godfather", State: "proposed", Field: "f", Uncertain: true},
		{ID: "p2", Entity: "p", Role: "godfather", State: "rejected", Field: "f"},
		{ID: "r-q", Entity: "q", Role: "godfather", State: "confirmed", Field: "f"},
	}
	got := reviewRun(t, e, r)
	if len(got.Facts) != 1 || got.Facts[0].Args["sponsor"] != "q" || got.Facts[0].Uncertain {
		t.Fatal(got.Facts)
	}
	slices.Reverse(r.Known.Roles)
	if len(reviewRun(t, e, r).Facts) != 1 {
		t.Fatal("order changed rejection")
	}
	r.Known.Roles = slices.Delete(r.Known.Roles, 1, 2)
	r.Known.Roles = append(r.Known.Roles, Assignment{ID: "second-proof", Entity: "p", Role: "godfather", State: "proposed", Field: "f"})
	got = reviewRun(t, e, r)
	if len(got.Facts) != 2 {
		t.Fatal(got.Facts)
	}
	for _, f := range got.Facts {
		if f.Args["sponsor"] == "p" && (!f.Uncertain || !slices.Contains(f.DependsOn, "p1") || !slices.Contains(f.DependsOn, "second-proof")) {
			t.Fatal(f)
		}
	}
	if !slices.ContainsFunc(got.Facts, func(f Fact) bool { return f.Args["sponsor"] == "p" }) {
		t.Fatal(got.Facts)
	}

}

func TestTwoJointReadings(t *testing.T) {
	e := eventEngine(t)
	r := reviewRequest("p", "q", "a", "b")
	r.Known.Roles = []Assignment{{ID: "p1", Role: "godfather", Entity: "p"}, {ID: "p2", Role: "godfather", Entity: "q"}, {ID: "c1", Role: "child", Entity: "a"}, {ID: "c2", Role: "child", Entity: "b"}}
	for i := range r.Known.Roles {
		a := &r.Known.Roles[i]
		a.State = "proposed"
		a.Field = "f"
	}
	r.Known.Alternatives = [][]string{{"p1", "c1"}, {"p2", "c2"}}
	res := reviewRun(t, e, r)
	if len(res.Facts) != 0 || len(res.Roles) != 0 || len(res.Alternatives) != 2 {
		t.Fatal(res.Facts, res.Issues)
	}
	for i, a := range res.Alternatives {
		if len(a.Result.Facts) != 1 || a.Result.Facts[0].Args["sponsor"] != []string{"p", "q"}[i] || a.Result.Facts[0].Args["child"] != []string{"a", "b"}[i] {
			t.Fatal(a.Result.Facts)
		}
	}
	r.Known.Roles[0].State = "confirmed"
	if got := reviewRun(t, e, r); len(got.Facts) != 1 || got.Facts[0].Args["child"] != "a" {
		t.Fatal(got.Facts)
	}
	r.Known.Roles[3].State = "confirmed"
	if got := reviewRun(t, e, r); len(got.Facts) != 0 || got.Issues[0].Code != "conflict" {
		t.Fatal(got.Issues)
	}
	r.Known.Alternatives = [][]string{{"p1", "p1"}}
	if _, err := e.Extract(context.Background(), r); err == nil {
		t.Fatal("duplicate reference")
	}
	r.Known.Alternatives = [][]string{{"unknown"}}
	if _, err := e.Extract(context.Background(), r); err == nil {
		t.Fatal("dangling role ID")
	}
}

func TestHostReadingCollision(t *testing.T) {
	e, err := compileScript("version: 1\nrules: [{id: slot, phase: roles, field: notes, match: {mode: slot, role: reader, doubt: '^Anna$', pattern: '(?P<who>Anna)'}}]")
	if err != nil {
		t.Fatal(err)
	}
	req := phrase("Anna")
	req.Known.Revision = "1"
	for _, id := range []string{"p", "q"} {
		req.Known.Entities = append(req.Known.Entities, Entity{ID: id, Type: "person"})
		req.Known.Mentions = append(req.Known.Mentions, Reference{ID: "r" + id, Field: "n", Entity: id, Range: Bounds{0, 4}})
	}
	a := reviewRun(t, e, req)
	slices.Reverse(req.Known.Mentions)
	b := reviewRun(t, e, req)
	if len(a.Roles) != 0 || !slices.ContainsFunc(a.Issues, func(i Issue) bool { return i.Code == "ambiguous_identity" && len(i.Alternatives) == 2 }) || !reflect.DeepEqual(a.Issues, b.Issues) {
		t.Fatal(a.Roles, a.Issues, b.Issues)
	}
	req.Known.Roles = []Assignment{{ID: "choice", Entity: "p", Role: "reader", State: "confirmed", Evidence: []string{"rp"}}}
	got := reviewRun(t, e, req)
	if len(got.Roles) != 1 || got.Roles[0].Entity != "p" {
		t.Fatal(got.Roles)
	}
}

func TestExtendedClusters(t *testing.T) {
	for _, item := range []struct {
		cluster string
		offset  int
	}{{"🇦🇲", 4}, {"👍🏻", 4}, {"\u1100\u1161", 3}, {"\r\n", 1}, {"е\u0301", 2}, {"👨‍👧", 4}} {
		r := phrase(item.cluster)
		r.Known = Context{Revision: "1", Entities: []Entity{{ID: "p", Type: "person"}}, Mentions: []Reference{{ID: "m", Field: "n", Entity: "p", Range: Bounds{0, item.offset}}}}
		if validate(r) == nil {
			t.Fatal(item)
		}
		r.Known.Mentions[0].Range.End = len(item.cluster)
		if err := validate(r); err != nil {
			t.Fatal(err)
		}
		r.Known = Context{}
		r.Fields[0].Text = item.cluster[:item.offset]
		r.Citation = &Citation{Text: item.cluster, Ranges: map[string]Bounds{"n": {0, item.offset}}}
		if validate(r) == nil {
			t.Fatal("citation split", item)
		}
	}
}

func TestEachHonoursFieldAndMultipleSponsors(t *testing.T) {
	raw := `version: 1
kinds: {support: {who: entity.person}}
rules:
 - id: emit-support
   phase: facts
   each: {role: helper, scope: event, field: left}
   emit: [{kind: support, args: {who: $self}, basis: explicit}]
`
	e, err := compileScript(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := reviewRequest("one", "two")
	r.Fields[0].Kind = "left"
	r.Fields = append(r.Fields, Field{ID: "second", Kind: "right", Revision: "1"})
	r.Known.Roles = []Assignment{{ID: "yes", Role: "helper", Entity: "one", Field: "f", State: "proposed"}, {ID: "no", Role: "helper", Entity: "one", Field: "second", State: "rejected"}, {ID: "elsewhere", Role: "helper", Entity: "two", Field: "second", State: "confirmed"}}
	got := reviewRun(t, e, r)
	if len(got.Facts) != 1 || got.Facts[0].Args["who"] != "one" {
		t.Fatal(got.Facts)
	}
}

func TestFocusRemovesNeighbourIssues(t *testing.T) {
	e := eventEngine(t)
	r := reviewRequest()
	r.Record.Kind = "metric_marriage"
	r.Fields = []Field{{ID: "ba", Kind: "bride_age", Text: "?", Revision: "1"}, {ID: "ga", Kind: "groom_age", Text: "23", Revision: "1"}}
	full := reviewRun(t, e, r)
	if len(full.Issues) < 2 {
		t.Fatal(full.Issues)
	}
	for _, id := range []string{"ga", "ba"} {
		r.Focus = []string{id}
		got := reviewRun(t, e, r)
		if len(got.Issues) == 0 || slices.ContainsFunc(got.Issues, func(i Issue) bool { return i.Field != id }) {
			t.Fatal(got.Issues)
		}
	}
}

func TestHeaderAttributionInOneClause(t *testing.T) {
	raw := `version: 1
rules:
 - id: sides
   phase: roles
   field: notes
   match:
     mode: list
     role: unknown
     headers: {left: left_hand, right: right_hand}
     fallback: [given_name]
     reject: '^(left|right|и)$'
`
	file, err := rules.Load(strings.NewReader(`sets:
 - name: record
   patterns:
    - name: name
      elements: [{token: word, role: name}]
      actions:
        - label: {role: name, type: given_name}
`))
	if err != nil {
		t.Fatal(err)
	}
	book, err := rules.Compile(file)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Compile(context.Background(), Config{Analyzer: fakedict.NewAnalyzer(), Bundle: fstest.MapFS{"events.yaml": {Data: []byte(raw)}}, NER: ner.Config{Rules: book}})
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []string{"left: Иван right: Лев", "left Иван right Лев", "right Иван left Лев"} {
		got := reviewRun(t, e, phrase(sample))
		expected := []string{"left_hand", "right_hand"}
		if strings.HasPrefix(sample, "right") {
			slices.Reverse(expected)
		}
		if len(got.Roles) != 2 || got.Roles[0].Role != expected[0] || got.Roles[1].Role != expected[1] {
			t.Fatal(sample, got.Roles, got.Mentions)
		}
	}
}

func TestParallelGroupsLimitAndRejectedChoice(t *testing.T) {
	r := reviewRequest("one", "two", "kid")
	r.Known.Roles = []Assignment{{ID: "a", Role: "godfather", Entity: "one", Field: "f", State: "proposed"}, {ID: "b", Role: "godfather", Entity: "two", Field: "f", State: "rejected"}, {ID: "k", Role: "child", Entity: "kid", Field: "f", State: "confirmed"}}
	e := eventEngine(t)
	r.Known.Alternatives = [][]string{{"a"}, {"b"}}
	got := reviewRun(t, e, r)
	if len(got.Facts) != 1 || got.Facts[0].Args["sponsor"] != "one" {
		t.Fatal(got.Facts)
	}
	r.Known.Alternatives = make([][]string, 65)
	for i := range r.Known.Alternatives {
		r.Known.Alternatives[i] = []string{"a"}
	}
	got = reviewRun(t, e, r)
	if len(got.Alternatives) != 0 || len(got.Facts) != 0 || got.Issues[0].Code != "limit_exceeded" {
		t.Fatal(got.Issues)
	}
}

func TestSponsorEvidenceInAnotherSection(t *testing.T) {
	r := reviewRequest("a", "c")
	r.Fields = append(r.Fields, Field{ID: "from", Kind: "godparents", Revision: "1", Text: "Лев"})
	r.Known.Mentions = []Reference{{ID: "mm", Entity: "a", Field: "from", Range: Bounds{0, len("Лев")}}}
	r.Known.Roles = []Assignment{{ID: "source", Role: "godfather", Entity: "a", Field: "f", Evidence: []string{"mm"}}}
	if validate(r) == nil {
		t.Fatal("evidence from an unrelated field")
	}
}
