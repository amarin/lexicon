package kit_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/amarin/gomorphy/pkg/morphology"
	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/kit"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
	"github.com/amarin/lexicon/textnorm"
)

func mustNew(t *testing.T, cfg kit.Config) *kit.Kit {
	t.Helper()
	k, err := kit.New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
func mustCompile(t *testing.T, k *kit.Kit, dir string) {
	t.Helper()
	if err := k.Compile(dir); err != nil {
		t.Fatal(err)
	}
}
func mustLoad(t *testing.T, dir string) *kit.Kit {
	t.Helper()
	k, err := kit.Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
func TestCompileReportsObstructedComponent(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "gazetteer.tsv"), 0755); err != nil {
		t.Fatal(err)
	}
	err := mustNew(t, kit.Config{Name: "probe"}).Compile(dir)
	_, loadErr := kit.Load(t.Context(), dir)
	t.Logf("Compile: %v; Load: %v", err, loadErr)
	if err == nil {
		t.Error("Compile accepted failed file write")
	}
}
func TestAddFormsRejectsWholeInvalidBatch(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe"})
	err := k.AddForms("лёша", "NOUN", kit.Form{Word: "лёши", Tag: "NOUN,gent"}, kit.Form{})
	t.Logf("AddForms: %v; Covered lemma and genitive: %t", err, k.Covered("лёша", "лёши"))
	if err == nil || k.Covered("лёша") || k.Covered("лёша", "лёши") {
		t.Error("failed addition changed overlay")
	}
}
func TestAllRulesRoundTrip(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe", Rules: []rules.File{
		{Sets: []rules.RuleSet{{
			Name: "cities", When: []string{"places"},
			Triggers: []rules.Trigger{{Lemma: "город", Type: "city", Weight: 2}},
		}}},
		{Sets: []rules.RuleSet{{
			Name: "villages", When: []string{"places"},
			Triggers: []rules.Trigger{{Lemma: "деревня", Type: "village", Weight: 3}},
		}}},
	}})
	before, err := k.RulesBook()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mustCompile(t, k, dir)
	loaded := mustLoad(t, dir)
	after, err := loaded.RulesBook()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Sets(), after.Sets()) {
		t.Fatalf("rule set order changed: %v -> %v", before.Sets(), after.Sets())
	}

	analyzer := lexicon.NewAnalyzer(noDicts{}, textnorm.Modern, lexicon.AnalyzerOptions{})
	cfg := kit.PipelineConfig{Config: ner.Config{Analyzer: analyzer}}
	original, err := k.OpenPipeline(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := loaded.OpenPipeline(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ text, typ, surface string }{
		{"город Казань", "city", "Казань"},
		{"деревня Сидоровка", "village", "Сидоровка"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			doc := ner.Doc{Text: tc.text, Tags: []string{"places"}}
			want, err := original.Extract(t.Context(), doc)
			if err != nil {
				t.Fatal(err)
			}
			got, err := reloaded.Extract(t.Context(), doc)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Spans) != 1 || got.Spans[0].Type != tc.typ || got.Spans[0].Surface != tc.surface ||
				!reflect.DeepEqual(got.Spans, want.Spans) {
				t.Fatalf("reloaded spans = %+v, authored spans = %+v", got.Spans, want.Spans)
			}
		})
	}
}

func TestAttrWithoutFlags(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe"})
	want := kit.Entry{Type: "place", Alias: "Казань", Canonical: "Казань", Attrs: map[string]string{"province": "Казанская"}}
	if err := k.Add(want); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mustCompile(t, k, dir)
	if got := mustLoad(t, dir).Entries(); !reflect.DeepEqual(got, []kit.Entry{want}) {
		t.Fatalf("reloaded entries = %+v, want %+v", got, want)
	}
}

func TestOverlayExtensionToDense(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe"})
	if err := k.AddForms("лёша", "NOUN", kit.Form{Word: "лёши", Tag: "NOUN,gent"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mustCompile(t, k, dir)
	extended := mustNew(t, kit.Config{Name: "probe", KitPath: dir, Dense: true})
	out := t.TempDir()
	mustCompile(t, extended, out)
	loaded := mustLoad(t, out)
	base, hasBase := loaded.BaseDict()
	if !hasBase {
		t.Fatal("Dense ignored on overlay extension")
	}
	if _, hasOverlay := loaded.OverlayDict(); hasOverlay {
		t.Fatal("Dense kit still exposes the overlay")
	}
	reg, err := lexicon.Open(t.Context(), lexicon.Options{Base: base})
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	for _, rd := range reg.Parse("лёши", []lexicon.Kind{lexicon.KindBase}) {
		if rd.Normal == "лёша" && !rd.Predicted {
			return
		}
	}
	t.Fatal("the standalone base lost the inherited reading for лёши")
}
func TestOpenPipelineEquivalentNestingWithDuplicates(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe", Nesting: map[string][]string{"person": {"surname", "given_name"}}})
	an := lexicon.NewAnalyzer(noDicts{}, textnorm.Modern, lexicon.AnalyzerOptions{})
	_, err := k.OpenPipeline(t.Context(), kit.PipelineConfig{Config: ner.Config{Analyzer: an, Nesting: map[string][]string{"person": {"surname", "given_name", "surname"}}}})
	if err != nil {
		t.Fatal(err)
	}
}

type noDicts struct{}

func (noDicts) Parse(string, []lexicon.Kind) []lexicon.Reading { return nil }
func (noDicts) Version() string                                { return "empty" }

type twoDicts struct{}

func (twoDicts) Parse(_ string, kinds []lexicon.Kind) []lexicon.Reading {
	if len(kinds) > 0 && kinds[0] == "morph" {
		return []lexicon.Reading{{Normal: "мороз", Kind: "morph"}}
	}
	return []lexicon.Reading{{Normal: "холод", Kind: lexicon.KindBase}}
}
func (twoDicts) Version() string { return "two" }
func TestFailedPipelineContaminatesAnalyzer(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe"})
	if err := k.Add(kit.Entry{Type: "surname", Alias: "Мороз"}); err != nil {
		t.Fatal(err)
	}
	an := lexicon.NewAnalyzer(twoDicts{}, textnorm.Modern, lexicon.AnalyzerOptions{})
	expected := lexicon.Profile{Name: "same", Kinds: []lexicon.Kind{lexicon.KindBase}}
	_, err := k.OpenPipeline(t.Context(), kit.PipelineConfig{
		Config:       ner.Config{Analyzer: an, Profiles: map[string]lexicon.Profile{"": expected}},
		TypeProfiles: map[string]lexicon.Profile{"surname": {Name: "same", Kinds: []lexicon.Kind{"morph"}}},
	})
	if err == nil {
		t.Fatal("expected profile conflict")
	}
	lemma := an.Analyze("Мороз", expected, lexicon.ModeFull)[0].Lemmas[0].Text
	if lemma != "холод" {
		t.Fatalf("expected холод for base profile, got %q after %v", lemma, err)
	}
}
func TestValidationConflictingProfileCache(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe", Profiles: map[string]lexicon.Profile{
		"yes": {Name: "same", Kinds: []lexicon.Kind{"morph"}},
		"no":  {Name: "same", Kinds: []lexicon.Kind{"absent"}},
	}})
	if err := k.Add(kit.Entry{Type: "surname", Alias: "Лёша"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("лёша", "NOUN", kit.Form{Word: "лёши", Tag: "NOUN,gent"}); err != nil {
		t.Fatal(err)
	}
	yes := kit.Fixture{Doc: "Лёши", Profile: "yes", Expectations: []kit.Expectation{{EntryIndex: 0, Start: 0, End: len("Лёши")}}}
	no := yes
	no.Profile = "no"
	report, err := k.Validate(t.Context(), []kit.Fixture{yes, no}, kit.ValidateOptions{})
	if err == nil && len(report.Fails) != 1 {
		t.Fatalf("expected a profile error or one failed match, got %+v", report)
	}
}
func TestCoveredWithStressMark(t *testing.T) {
	k := mustNew(t, kit.Config{Name: "probe"})
	if err := k.AddForms("лёша", "NOUN", kit.Form{Word: "лёши", Tag: "NOUN,gent"}); err != nil {
		t.Fatal(err)
	}
	if err := k.Add(kit.Entry{Type: "surname", Alias: "Лёша"}); err != nil {
		t.Fatal(err)
	}
	text := "Лё́ши"
	report, err := k.Validate(t.Context(), []kit.Fixture{{Doc: text, Expectations: []kit.Expectation{{EntryIndex: 0, Start: 0, End: len(text)}}}}, kit.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fails) != 0 {
		t.Fatalf("validation did not match the stressed form: %+v", report.Fails)
	}
	if !k.Covered("лёша", text) {
		t.Fatal("Covered rejected the stressed form")
	}
}

func TestFailedRecompileBreaksOldKit(t *testing.T) {
	dir := t.TempDir()
	old := mustNew(t, kit.Config{Name: "old"})
	mustCompile(t, old, dir)
	b := morphology.NewBuilder(morphology.BuilderOptions{Language: "en"})
	if err := b.AddLemma("city", "NOUN"); err != nil {
		t.Fatal(err)
	}
	dictionary, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "en.dat")
	if err := dictionary.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	next := mustNew(t, kit.Config{Name: "next", BasePath: path, Dense: true})
	if err := next.AddForms("лёша", "NOUN"); err != nil {
		t.Fatal(err)
	}
	if err := next.Add(kit.Entry{Alias: "Лёша", Type: "name"}); err != nil {
		t.Fatal(err)
	}
	err = next.Compile(dir)
	_, loadErr := kit.Load(t.Context(), dir)
	t.Logf("failed compile=%v; formerly valid kit load=%v", err, loadErr)
	if err == nil || loadErr != nil {
		t.Error("failed rebuild damaged previously compiled kit")
	}
}

func TestEquivalentAnalyzerProfilesCanShareName(t *testing.T) {
	left := lexicon.Profile{
		Name: "names", Kinds: []lexicon.Kind{"base", "morph"},
		Grammemes: map[lexicon.Kind][]string{"morph": {"NOUN", "Name"}},
	}
	right := lexicon.Profile{
		Name: "names", Kinds: []lexicon.Kind{"morph", "base", "morph"},
		Grammemes: map[lexicon.Kind][]string{"base": {}, "morph": {"Name", "NOUN", "Name"}},
	}
	k := mustNew(t, kit.Config{Name: "names", Profiles: map[string]lexicon.Profile{"left": left, "right": right}})
	if err := k.Add(kit.Entry{Type: "name", Alias: "Лёша"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("лёша", "NOUN", kit.Form{Word: "лёши", Tag: "NOUN,gent"}); err != nil {
		t.Fatal(err)
	}
	const word = "Лёши"
	report, err := k.Validate(t.Context(), []kit.Fixture{
		{Doc: word, Profile: "left", Expectations: []kit.Expectation{{Start: 0, End: len(word)}}},
		{Doc: word, Profile: "right", Expectations: []kit.Expectation{{Start: 0, End: len(word)}}},
	}, kit.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fails) != 0 {
		t.Fatalf("expected a match under both profiles: %+v", report.Fails)
	}

	an := lexicon.NewAnalyzer(noDicts{}, textnorm.Modern, lexicon.AnalyzerOptions{})
	if _, err := k.OpenPipeline(t.Context(), kit.PipelineConfig{
		Config:       ner.Config{Analyzer: an, Profiles: map[string]lexicon.Profile{"left": right}},
		TypeProfiles: map[string]lexicon.Profile{"name": right},
	}); err != nil {
		t.Fatalf("equivalent host and kit profiles conflict: %v", err)
	}
}
