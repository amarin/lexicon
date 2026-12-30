package record

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
)

func TestEventEnvelope(t *testing.T) {
	ctx := context.Background()
	a := fakedict.NewAnalyzer()
	file, err := rules.Load(strings.NewReader(`sets:
 - name: record
   patterns:
    - name: name
      elements: [{token: word, role: name}]
      actions:
        - label: {role: name, type: given_name}
        - emit: {kind: name_only, args: {who: name}}
`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := rules.Compile(file)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Compile(ctx, Config{Analyzer: a, NER: ner.Config{Rules: b}})
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Record: Event{ID: "e", Kind: "birth", Revision: "1"}, Fields: []Field{
		{ID: "a", Kind: "child", Revision: "1", Text: "Лев", Section: "left"},
		{ID: "b", Kind: "child", Revision: "1", Text: "Лев", Section: "right"},
	}, Citation: &Citation{Text: "Лев; Лев", Ranges: map[string]Bounds{"a": {0, 6}, "b": {8, 14}}}}
	got, err := e.Extract(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Mentions) != 2 || len(got.Facts) != 2 {
		t.Fatalf("%+v", got)
	}
	for j, m := range got.Mentions {
		f := got.Facts[j]
		if f.ID == "" || f.Basis != "explicit" || len(f.Proofs) != 1 || !slices.Contains(f.Evidence, m.ID) || !slices.Contains(f.DependsOn, m.ID) || f.Values["who"].Value != m.ID || f.Values["who"].Type != "mention" {
			t.Fatal(f)
		}
		if m.Field != req.Fields[j].ID || m.Span.Start != 0 || m.Span.End != 6 || m.Span.RuneEnd != 3 || got.Facts[j].Args["who"] != m.ID {
			t.Fatal(m)
		}
	}
	saved := got.Facts[1].ID
	req.Focus = []string{"b"}
	focused, err := e.Extract(ctx, req)
	if err != nil || len(focused.Facts) != 1 || focused.Facts[0].ID != saved || len(focused.Mentions) != 1 || focused.Mentions[0].ID != got.Mentions[1].ID {
		t.Fatal(focused, err)
	}
	req.Citation = nil
	req.Fields = req.Fields[1:]
	only, err := e.Extract(ctx, req)
	if err != nil || len(only.Facts) != 1 || only.Facts[0].ID != saved {
		t.Fatal(err, only.Facts)
	}
	req.Fields = append([]Field{{ID: "a", Kind: "child", Revision: "1", Text: "Лев"}}, req.Fields...)
	req.Citation = &Citation{Text: "Лев; Лев", Ranges: map[string]Bounds{"a": {0, 6}, "b": {0, 6}}}
	if _, err = e.Extract(ctx, req); err == nil {
		t.Fatal("overlap")
	}
	req.Citation = nil
	req.Fields[1].ID = "a"
	if _, err = e.Extract(ctx, req); err == nil {
		t.Fatal("duplicate")
	}
	req.Focus = nil
	req.Fields = req.Fields[:1]
	req.Known.Roles = []Assignment{{Role: "child", Entity: "absent"}}
	if _, err = e.Extract(ctx, req); err == nil {
		t.Fatal("unknown entity")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = e.Extract(cancelCtx, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestProfileIsolation(t *testing.T) {
	a := fakedict.NewAnalyzer()
	initial := a.Version()
	compile := func(prefix string) Version {
		fsys := fstest.MapFS{"token.yaml": {Data: []byte("version: 1\nsplit: [{prefixes: [" + prefix + "], min_letters: 3}]")}}
		e, err := Compile(context.Background(), Config{Analyzer: a, Bundle: fsys})
		if err != nil {
			t.Fatal(err)
		}
		return e.Version()
	}
	first, second, again := compile("девица"), compile("жена"), compile("девица")
	if first != again || first.Analyzer == second.Analyzer || first.NER == second.NER || first.Rules != second.Rules || a.Version() != initial {
		t.Fatal("versions")
	}
}

func TestConcurrentSnapshots(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Analyzer: fakedict.NewAnalyzer()}
	old, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bundle = fstest.MapFS{"token.yaml": {Data: []byte("version: 1\nsplit: [{prefixes: [жена], min_letters: 3}]")}}
	next, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Record: Event{ID: "a", Kind: "event", Revision: "1"}, Fields: []Field{{ID: "f", Kind: "child", Revision: "1", Text: "женаАнна"}}}
	for _, engine := range []*Engine{old, next} {
		for range 4 {
			t.Run("snapshot", func(t *testing.T) {
				t.Parallel()
				for range 10 {
					got, err := engine.Extract(ctx, req)
					if err != nil || got.Version != engine.Version() {
						t.Fatal(got, err)
					}
				}
			})
		}
	}
}

func TestEventContextRevision(t *testing.T) {
	r := Request{
		Record: Event{ID: "e1", Kind: "death", Revision: "7"},
		Fields: []Field{{ID: "who", Kind: "deceased", Text: "Parent: Alex; child: Sam", Revision: "1"}, {ID: "n", Kind: "age", Text: "2 weeks", Revision: "2"}, {ID: "when", Kind: "died", Text: "1896-03-20", Revision: "1"}},
		Known: Context{Revision: "3", Entities: []Entity{{ID: "p1", Type: "person"}, {ID: "p2", Type: "person"}},
			Mentions: []Reference{{ID: "m1", Entity: "p1", Field: "who", Range: Bounds{8, 12}}, {ID: "m2", Entity: "p2", Field: "who", Range: Bounds{21, 24}}},
			Roles:    []Assignment{{ID: "r1", Role: "deceased", Entity: "p2", Evidence: []string{"m2"}, State: "confirmed"}},
			Values:   []KnownValue{{ID: "v1", Field: "when", Type: "date", Value: "1896-03-20", Calendar: "julian", Precision: "day"}}},
		Focus: []string{"n"},
	}
	if err := validate(r); err != nil {
		t.Fatal(err)
	}
	r.Known.Roles[0].Evidence = []string{"m1"}
	if validate(r) == nil {
		t.Fatal("wrong entity")
	}
}
