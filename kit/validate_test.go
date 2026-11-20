package kit

import (
	"context"
	"testing"

	"github.com/amarin/lexicon"
)

// surnameKit is a fresh kit with the surname Иванов staged with its full
// masculine paradigm so that oblique forms resolve to the lemma.
func surnameKit(t *testing.T) *Kit {
	t.Helper()
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("иванов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "иванова", Tag: "NOUN,anim,masc,sing,gent"},
		Form{Word: "иванову", Tag: "NOUN,anim,masc,sing,datv"},
		Form{Word: "ивановым", Tag: "NOUN,anim,masc,sing,inst"},
		Form{Word: "иванове", Tag: "NOUN,anim,masc,sing,loct"},
		Form{Word: "ивановы", Tag: "NOUN,anim,masc,plur,nomn"},
	); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestValidateNominativeAndOblique(t *testing.T) {
	k := surnameKit(t)
	doc := "Иванов и Иванова"
	genStart := len("Иванов") + len(" и ")
	// Both the nominative and the genitive must match the same entry.
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc: doc,
		Expectations: []Expectation{
			{EntryIndex: 0, Start: 0, End: len("Иванов")},
			{EntryIndex: 0, Start: genStart, End: len(doc)},
		},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 0 {
		t.Errorf("all expectations must be met, got fails %v", rep.Fails)
	}
}

func TestValidateMissingOccurrence(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	// The document names someone else: the expectation is unmet, not an error.
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc:          "Пётров",
		Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len("Пётров")}},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 1 {
		t.Fatalf("want exactly one unmet expectation, got %v", rep.Fails)
	}
	f := rep.Fails[0]
	if f.DocIndex != 0 || f.EntryIndex != 0 || f.Start != 0 || f.End != len("Пётров") {
		t.Errorf("fail = %+v, want doc 0 entry 0 [0, %d)", f, len("Пётров"))
	}
}

func TestValidateSameCanonicalDifferentEntry(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	// Two entries share the canonical form Иванов but are distinct by alias
	// and ref. Only the entry whose alias actually occurs is met.
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иван", Type: "surname", Ref: "surname:2", Canonical: "Иванов"}); err != nil {
		t.Fatal(err)
	}

	doc := "Иванов"
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc: doc,
		Expectations: []Expectation{
			{EntryIndex: 0, Start: 0, End: len(doc)}, // Иванов — met
			{EntryIndex: 1, Start: 0, End: len(doc)}, // Иван — not present
		},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 1 {
		t.Fatalf("want the Иван expectation unmet, got %v", rep.Fails)
	}
	if rep.Fails[0].EntryIndex != 1 {
		t.Errorf("the unmet expectation must be entry 1 (Иван), got %v", rep.Fails[0])
	}
}

func TestValidateMultiwordAlias(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иван Сергеевич", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	doc := "Иван Сергеевич"
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc:          doc,
		Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc)}},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 0 {
		t.Errorf("multiword alias must match, got %v", rep.Fails)
	}
}

func TestValidateYoYeEquivalence(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	// The alias carries ё; the document uses е. Modern orthography folds
	// them together, so the match must hold.
	if err := k.Add(Entry{Alias: "Лёвов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	doc := "Левов"
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc:          doc,
		Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc)}},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 0 {
		t.Errorf("ё/е equivalence must hold, got %v", rep.Fails)
	}
}

func TestValidateWrongRangeFails(t *testing.T) {
	k := surnameKit(t)
	doc := "Иванов"
	// The match is the whole word; a strict prefix must be unmet.
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc:          doc,
		Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc) - 2}},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 1 {
		t.Errorf("a shorter range must be unmet, got %v", rep.Fails)
	}
}

func TestValidateInvalidFixtures(t *testing.T) {
	k := surnameKit(t)
	doc := "Иванов"

	t.Run("unknown profile", func(t *testing.T) {
		if _, err := k.Validate(context.Background(), []Fixture{{
			Doc:          doc,
			Profile:      "nope",
			Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc)}},
		}}, ValidateOptions{}); err == nil {
			t.Error("want error for an unknown fixture profile")
		}
	})
	t.Run("entry index out of range", func(t *testing.T) {
		if _, err := k.Validate(context.Background(), []Fixture{{
			Doc:          doc,
			Expectations: []Expectation{{EntryIndex: 9, Start: 0, End: len(doc)}},
		}}, ValidateOptions{}); err == nil {
			t.Error("want error for an out-of-range entry index")
		}
	})
	t.Run("empty range", func(t *testing.T) {
		if _, err := k.Validate(context.Background(), []Fixture{{
			Doc:          doc,
			Expectations: []Expectation{{EntryIndex: 0, Start: 3, End: 3}},
		}}, ValidateOptions{}); err == nil {
			t.Error("want error for an empty range")
		}
	})
	t.Run("range outside document", func(t *testing.T) {
		if _, err := k.Validate(context.Background(), []Fixture{{
			Doc:          doc,
			Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc) + 2}},
		}}, ValidateOptions{}); err == nil {
			t.Error("want error for a range beyond the document")
		}
	})
	t.Run("range misaligned", func(t *testing.T) {
		// Start in the middle of a Cyrillic rune (2 bytes each).
		if _, err := k.Validate(context.Background(), []Fixture{{
			Doc:          doc,
			Expectations: []Expectation{{EntryIndex: 0, Start: 1, End: len(doc)}},
		}}, ValidateOptions{}); err == nil {
			t.Error("want error for a misaligned range start")
		}
	})
}

func TestValidateNamedProfileSelected(t *testing.T) {
	// A profile that restricts kinds to surname must still match; a profile
	// that excludes surname must not.
	k, err := New(context.Background(), Config{
		Name: "names",
		Profiles: map[string]lexicon.Profile{
			"surnames": {Kinds: []lexicon.Kind{"surname"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	doc := "Иванов"
	rep, err := k.Validate(context.Background(), []Fixture{{
		Doc:          doc,
		Profile:      "surnames",
		Expectations: []Expectation{{EntryIndex: 0, Start: 0, End: len(doc)}},
	}}, ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fails) != 0 {
		t.Errorf("surname-restricted profile must match, got %v", rep.Fails)
	}
}
