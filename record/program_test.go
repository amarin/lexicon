package record

import (
	"context"
	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/record/profiles/metric"
	"github.com/amarin/lexicon/rules"
	"testing"
)

func eventEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := Compile(context.Background(), Config{Analyzer: fakedict.NewAnalyzer(), Bundle: metric.Bundle(), FieldBooks: map[string][]rules.File{"deceased": {{}}}})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestAgeRule(t *testing.T) {
	e := eventEngine(t)
	req := Request{Record: Event{ID: "e", Kind: "metric_death", Revision: "1"}, Fields: []Field{
		{ID: "who", Kind: "deceased", Text: "?", Revision: "1"},
		{ID: "n", Kind: "age", Text: "2 нед", Revision: "1"},
		{ID: "when", Kind: "died", Text: "1896-03-20", Revision: "1"},
	}, Known: Context{Revision: "3", Entities: []Entity{{ID: "p2", Type: "person"}},
		Roles:    []Assignment{{ID: "r1", Role: "deceased", Entity: "p2", State: "confirmed", Evidence: []string{"m"}}},
		Mentions: []Reference{{ID: "m", Entity: "p2", Field: "who", Range: Bounds{0, 1}}},
		Values:   []KnownValue{{ID: "date", Field: "when", Type: "date", Value: "1896-03-20", Precision: "day", Calendar: "julian"}}}, Focus: []string{"n"}}
	got, err := e.Extract(context.Background(), req)
	if err != nil || len(got.Facts) != 2 {
		t.Fatal(err, got.Issues, got.Facts)
	}
}
