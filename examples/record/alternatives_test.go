package main

import (
	"context"
	"fmt"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/record"
	"github.com/amarin/lexicon/record/profiles/metric"
	"github.com/amarin/lexicon/rules"
)

// The editor can inspect both readings before confirming a relationship.
func Example_jointReadings() {
	cfg := record.Config{Analyzer: fakedict.NewAnalyzer(), Bundle: metric.Bundle(), FieldBooks: map[string][]rules.File{"deceased": {{}}}}
	ctx := context.Background()
	e, err := record.Compile(ctx, cfg)
	if err != nil {
		panic(err)
	}
	req := record.Request{
		Record: record.Event{ID: "evt", Kind: "metric_birth", Revision: "1"},
		Fields: []record.Field{{ID: "f", Kind: "child", Revision: "1"}},
		Known: record.Context{Revision: "3", Alternatives: [][]string{{"first"}, {"second"}},
			Entities: []record.Entity{{ID: "baby", Type: "person"}, {ID: "one", Type: "person"}, {ID: "two", Type: "person"}},
			Roles: []record.Assignment{
				{ID: "kid", Entity: "baby", Role: "child", Field: "f", State: "confirmed"},
				{ID: "first", Entity: "one", Role: "godfather", Field: "f", State: "proposed"},
				{ID: "second", Entity: "two", Role: "godfather", Field: "f", State: "proposed"},
			}},
	}
	got, err := e.Extract(ctx, req)
	if err != nil {
		panic(err)
	}
	fmt.Println(len(got.Facts), len(got.Alternatives))
	for _, branch := range got.Alternatives {
		fmt.Println(branch.Assignments[0], branch.Result.Facts[0].Args["sponsor"])
	}
	// Output:
	// 0 2
	// first one
	// second two
}
