package record

import (
	"context"
	"errors"
	"testing"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/textnorm"
)

type liveTerms struct {
	lexicon.Dictionaries
	revision string
}

func (d *liveTerms) Version() string { return d.revision }

func TestReloadRequiresFreshCompile(t *testing.T) {
	d := &liveTerms{Dictionaries: fakedict.Genealogy(), revision: "one"}
	cfg := Config{Analyzer: lexicon.NewAnalyzer(d, textnorm.PreReform, lexicon.AnalyzerOptions{})}
	ctx := context.Background()
	e, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	old := e.Version()
	d.revision = "two"
	if e.Version() != old {
		t.Fatal("version drift")
	}
	req := Request{Record: Event{ID: "e", Kind: "death", Revision: "1"}, Fields: []Field{{ID: "who", Kind: "deceased", Text: "Лев", Revision: "1"}}}
	if _, err = e.Extract(ctx, req); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	e, err = Compile(ctx, cfg)
	if err != nil || old.Analyzer == e.Version().Analyzer {
		t.Fatal(err)
	}
}
