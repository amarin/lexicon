package kit

import (
	"context"
	"testing"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
	"github.com/amarin/lexicon/textnorm"
)

// hostAnalyzer builds a real *lexicon.Analyzer over an empty registry,
// sufficient for gazetteer surface matching.
func hostAnalyzer(t *testing.T) *lexicon.Analyzer {
	t.Helper()
	reg, err := lexicon.Open(context.Background(), lexicon.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	return lexicon.NewAnalyzer(reg, textnorm.Modern, lexicon.AnalyzerOptions{})
}

// compileLoad compiles k to a temp dir and loads it back, returning the
// loaded kit (the state OpenPipeline operates on).
func compileLoad(t *testing.T, k *Kit) *Kit {
	t.Helper()
	dir := compileKit(t, k)
	l, err := Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestOpenPipelineExtraction(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)

	k, err := New(ctx, Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	loaded := compileLoad(t, k)

	hostSource := gazetteer.NewSliceSource("host-places", "v1", []Entry{
		{Alias: "Москва", Type: "place", Ref: "place:1"},
	})

	p, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config:  ner.Config{Analyzer: host},
		Sources: []gazetteer.Source{hostSource},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Extract(ctx, ner.Doc{Text: "Иванов и Москва"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Spans) != 2 {
		t.Fatalf("want 2 spans (kit + host source), got %d: %+v", len(res.Spans), res.Spans)
	}
	types := map[string]bool{}
	for _, s := range res.Spans {
		types[s.Type] = true
	}
	if !types["surname"] || !types["place"] {
		t.Errorf("want both kit and host types, got %v", types)
	}
}

func TestOpenPipelineRejectsPrebuiltGazetteer(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	g, err := gazetteer.New(ctx, gazetteer.Config{Analyzer: host})
	if err != nil {
		t.Fatal(err)
	}
	loaded := compileLoad(t, mustKit(t))
	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{Analyzer: host, Gazetteer: g},
	}); err == nil {
		t.Error("want error for a prebuilt gazetteer")
	}
}

func TestOpenPipelineRejectsNilAnalyzer(t *testing.T) {
	loaded := compileLoad(t, mustKit(t))
	if _, err := loaded.OpenPipeline(context.Background(), PipelineConfig{
		Config: ner.Config{},
	}); err == nil {
		t.Error("want error for a nil analyzer")
	}
}

func TestOpenPipelineConflictingProfile(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	k, err := New(ctx, Config{
		Name:     "names",
		Profiles: map[string]lexicon.Profile{"p": {Kinds: []lexicon.Kind{"surname"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	loaded := compileLoad(t, k)

	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{
			Analyzer:       host,
			Profiles:       map[string]lexicon.Profile{"p": {Kinds: []lexicon.Kind{"place"}}},
			DefaultProfile: "p",
		},
	}); err == nil {
		t.Error("want error for a conflicting profile key")
	}
}

func TestOpenPipelineConflictingNesting(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	k, err := New(ctx, Config{
		Name:    "names",
		Nesting: map[string][]string{"place": {"part"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	loaded := compileLoad(t, k)

	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{
			Analyzer:       host,
			Nesting:        map[string][]string{"place": {"country"}},
			DefaultProfile: "p",
			Profiles:       map[string]lexicon.Profile{"p": {}},
		},
	}); err == nil {
		t.Error("want error for a conflicting nesting type")
	}
}

func TestOpenPipelineTwoRuleBooks(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	k, err := New(ctx, Config{
		Name:  "names",
		Rules: []rules.File{{Sets: []rules.RuleSet{{Name: "kit-set"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	loaded := compileLoad(t, k)

	hostBook, err := rules.Compile(rules.File{Sets: []rules.RuleSet{{Name: "host-set"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{
			Analyzer:       host,
			Rules:          hostBook,
			DefaultProfile: "p",
			Profiles:       map[string]lexicon.Profile{"p": {}},
		},
	}); err == nil {
		t.Error("want error when both host and kit supply a rule book")
	}
}

func TestOpenPipelineDefaultProfileMissing(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	loaded := compileLoad(t, mustKit(t))
	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{
			Analyzer:       host,
			DefaultProfile: "missing",
			Profiles:       map[string]lexicon.Profile{"other": {}},
		},
	}); err == nil {
		t.Error("want error when the default profile is not in the merged profiles")
	}
}

func TestOpenPipelineSharedProfileNameConflict(t *testing.T) {
	ctx := context.Background()
	host := hostAnalyzer(t)
	loaded := compileLoad(t, mustKit(t))
	// A document profile and a gazetteer type profile share the cache-key
	// name "shared" but carry different definitions.
	if _, err := loaded.OpenPipeline(ctx, PipelineConfig{
		Config: ner.Config{
			Analyzer: host,
			Profiles: map[string]lexicon.Profile{"doc": {Name: "shared", Kinds: []lexicon.Kind{"surname"}}},
		},
		TypeProfiles: map[string]lexicon.Profile{"surname": {Name: "shared", Kinds: []lexicon.Kind{"place"}}},
	}); err == nil {
		t.Error("want error when a shared Profile.Name has different definitions")
	}
}
