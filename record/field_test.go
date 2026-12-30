package record

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/ner"
)

func TestChildFieldAndFactScope(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Analyzer: fakedict.NewAnalyzer(), Bundle: fstest.MapFS{
		"record.yaml": {Data: []byte("version: 1\nfields: {child: [name.yaml]}")},
		"name.yaml": {Data: []byte(`sets:
 - name: one
   patterns:
    - name: single
      elements: [{token: word, role: name}]
      actions:
        - label: {role: name, type: given_name}
        - emit: {kind: name_only, args: {who: name}}
`)},
	}}
	e, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Record: Event{ID: "x", Kind: "birth", Revision: "1"}, Fields: []Field{
		{ID: "child", Kind: "child", Revision: "1", Text: "Лев"},
		{ID: "father", Kind: "father", Revision: "1", Text: "Лев"},
	}, Citation: &Citation{Text: "Лев; Лев", Ranges: map[string]Bounds{"child": {8, 14}, "father": {0, 6}}}}
	res, err := e.Extract(ctx, req)
	if err != nil || len(res.Mentions) != 1 || len(res.Facts) != 1 || res.Mentions[0].Field != "child" || res.Facts[0].Args["who"] != res.Mentions[0].ID {
		t.Fatal(res, err)
	}
	req.Citation.Ranges["child"] = Bounds{8, 13}
	if _, err = e.Extract(ctx, req); err == nil {
		t.Fatal("broken slice")
	}
}

func TestCompetingWitnessReadings(t *testing.T) {
	a := fakedict.NewAnalyzer()
	ctx := context.Background()
	src := gazetteer.NewSliceSource("test", "v1", []gazetteer.Entry{
		{Alias: "Петров", Type: "settlement", Ref: "town"},
		{Alias: "Иван", Type: "given_name", Ref: "name"},
		{Alias: "солдат", Type: "estate", Ref: "status"},
	})
	cfg := Config{Analyzer: a, Sources: []gazetteer.Source{src}, NER: ner.Config{Profiles: fakedict.Profiles(), DefaultProfile: "text"},
		Witness: WitnessSelector{Field: "witnesses", Heading: "по невесте", Join: "и"}}
	e, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		text string
		want int
	}{
		{"солдат Иван Петров", 1},
		{"По невесте: один и Иван Петров", 1},
		{"Без заголовка и Иван Петров", 0},
		{"По невесте: один. По жениху: двое и Иван Петров", 0},
	} {
		r, err := e.Extract(ctx, Request{Record: Event{ID: "evt", Revision: "1", Kind: "marriage"}, Fields: []Field{{Kind: "witnesses", ID: "one", Revision: "2", Text: sample.text}}})
		if err != nil || len(r.Candidates) != sample.want {
			t.Fatalf("%s: %+v %v", sample.text, r, err)
		}
		found := false
		for _, m := range r.Mentions {
			if m.Span.Type == "settlement" && m.Span.Surface == "Петров" {
				found = true
			}
		}
		if !found {
			t.Fatal("lost settlement")
		}
	}
}
