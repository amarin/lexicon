// The same text appears twice, but field IDs distinguish the observations.
package main

import (
	"context"
	"fmt"
	"testing/fstest"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/record"
)

func main() {
	ctx := context.Background()
	cfg := record.Config{Analyzer: fakedict.NewAnalyzer(), Bundle: fstest.MapFS{
		"record.yaml": {Data: []byte("version: 1\nfields: {child: [name.yaml]}")},
		"name.yaml": {Data: []byte(`sets:
 - name: child
   patterns:
    - name: first
      elements: [{token: word, role: name}]
      actions: [{label: {role: name, type: given_name}}]
`)},
	}}
	e, err := record.Compile(ctx, cfg)
	if err != nil {
		panic(err)
	}
	request := record.Request{
		Record: record.Event{ID: "event", Kind: "birth", Revision: "1"},
		Fields: []record.Field{
			{ID: "a", Kind: "child", Revision: "1", Text: "Лев"},
			{ID: "b", Kind: "child", Revision: "1", Text: "Лев"},
		},
	}
	result, err := e.Extract(ctx, request)
	if err != nil {
		panic(err)
	}
	for _, fact := range result.Facts {
		label := fact.Label
		if label == "" {
			label = fact.Kind
		}
		fmt.Println(label, fact.Args, fact.Rule, fact.Evidence)
	}
	for _, m := range result.Mentions {
		fmt.Println(m.Field, m.Span.Type, m.Span.RuneStart, m.Span.RuneEnd)
	}
}

// Output:
// a given_name 0 3
// b given_name 0 3
