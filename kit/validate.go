package kit

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/textnorm"
)

// kitDicts is a kit-local, in-memory implementation of lexicon.Dictionaries
// mirroring the registry's parse semantics: dictionaries of a non-base kind
// are consulted only when they know the word, exact readings take precedence
// over predicted ones, and predictions come from base-kind dictionaries only.
type kitDicts struct {
	base        dictHandle
	overlay     dictHandle
	overlayName string
	version     string
}

// Parse implements lexicon.Dictionaries.
func (d *kitDicts) Parse(word string, kinds []lexicon.Kind) []lexicon.Reading {
	var (
		exact, predicted []lexicon.Reading
	)

	for _, x := range d.entries(kinds) {
		if x.kind != lexicon.KindBase && !x.h.d.IsKnown(word) {
			continue
		}
		for _, rd := range x.h.d.Parse(word) {
			out := lexicon.Reading{
				Normal:    rd.Normal,
				Tag:       rd.Tag,
				Kind:      x.kind,
				Dict:      x.name,
				Predicted: rd.Predicted,
			}
			switch {
			case !rd.Predicted:
				exact = append(exact, out)
			case x.kind == lexicon.KindBase:
				predicted = append(predicted, out)
			}
		}
	}

	if len(exact) > 0 {
		return exact
	}
	return predicted
}

// Version implements lexicon.Dictionaries.
func (d *kitDicts) Version() string { return d.version }

type kitDict struct {
	name string
	kind lexicon.Kind
	h    dictHandle
}

// entries returns the dictionaries selected by kinds (empty = all) in
// registration order: base first, then the overlay.
func (d *kitDicts) entries(kinds []lexicon.Kind) []kitDict {
	var all []kitDict
	if d.base.valid() {
		all = append(all, kitDict{name: "base.kit", kind: lexicon.KindBase, h: d.base})
	}
	if d.overlay.valid() {
		all = append(all, kitDict{name: "morph." + d.overlayName, kind: kindMorph, h: d.overlay})
	}
	if len(kinds) == 0 {
		return all
	}
	var out []kitDict
	for _, x := range all {
		if slices.Contains(kinds, x.kind) {
			out = append(out, x)
		}
	}
	return out
}

// validationBase returns the base dictionary to validate against: the
// effective merged base in Dense mode, or the external base otherwise.
func (k *Kit) validationBase() (dictHandle, error) {
	if k.dense {
		d, err := k.buildEffective()
		if err != nil {
			return dictHandle{}, err
		}
		if d == nil {
			return dictHandle{}, nil
		}
		return dictHandle{d: d}, nil
	}
	return k.base, nil
}

// validationOverlay returns the overlay dictionary to validate against in
// overlay mode; nil in Dense mode (its readings are in the effective base).
func (k *Kit) validationOverlay() (dictHandle, error) {
	if k.dense {
		return dictHandle{}, nil
	}
	overlay, err := k.buildOverlay()
	if err != nil {
		return dictHandle{}, err
	}
	if overlay == nil {
		return dictHandle{}, nil
	}
	return dictHandle{d: overlay}, nil
}

// Validate checks expected alias occurrences in synthetic documents using the
// kit's analyzer and gazetteer. A fixture may select a named kit profile; if
// none is selected, validation uses the profile at the empty key, or the zero
// profile when that key is absent. Each expectation identifies an entry by
// its index in [Kit.Entries] and an exact half-open byte range. The report
// identifies every unmet expectation by document index, entry index and byte
// range. An unknown profile or an invalid entry index is an error.
//
// Validation checks gazetteer matches before NER rules, filtering and
// resolution, and writes no files.
func (k *Kit) Validate(ctx context.Context, fixtures []Fixture, opts ValidateOptions) (*ValidateReport, error) {
	ortho := opts.Orthography
	if ortho.Name == "" {
		ortho = textnorm.Modern
	}

	base, err := k.validationBase()
	if err != nil {
		return nil, fmt.Errorf("kit: validate: %w", err)
	}
	overlay, err := k.validationOverlay()
	if err != nil {
		return nil, fmt.Errorf("kit: validate: %w", err)
	}
	dicts := &kitDicts{base: base, overlay: overlay, overlayName: k.name}
	analyzer := lexicon.NewAnalyzer(dicts, ortho, lexicon.AnalyzerOptions{})

	gaz, err := gazetteer.New(ctx, gazetteer.Config{
		Analyzer: analyzer,
		Sources:  []gazetteer.Source{gazetteer.NewTSVSourceData("kit:"+k.name, renderTSV(k.entries))},
	})
	if err != nil {
		return nil, fmt.Errorf("kit: validate: %w", err)
	}
	for _, rep := range gaz.Snapshot().Reports() {
		if rep.Err != nil {
			return nil, fmt.Errorf("kit: validate: source %s: %w", rep.Source, rep.Err)
		}
	}
	snap := gaz.Snapshot()

	report := &ValidateReport{}
	for i, fx := range fixtures {
		profile, err := k.fixtureProfile(fx.Profile)
		if err != nil {
			return nil, fmt.Errorf("kit: validate: document %d: %w", i, err)
		}
		tx := gazetteer.Prepare(analyzer.Analyze(fx.Doc, profile, lexicon.ModeFull))
		matches := snap.Match(tx, nil)

		for _, exp := range fx.Expectations {
			if err := checkExpectation(exp, len(k.entries), fx.Doc); err != nil {
				return nil, fmt.Errorf("kit: validate: document %d, entry %d: %w", i, exp.EntryIndex, err)
			}
			if !k.expectationMet(tx, matches, k.entries[exp.EntryIndex], exp.Start, exp.End) {
				report.Fails = append(report.Fails, FailedExpectation{
					DocIndex:   i,
					EntryIndex: exp.EntryIndex,
					Start:      exp.Start,
					End:        exp.End,
				})
			}
		}
	}
	return report, nil
}

// fixtureProfile resolves a fixture's profile selection: the named kit
// profile when one is selected and exists, the empty-key profile when that
// key is present, or the zero profile otherwise.
func (k *Kit) fixtureProfile(name string) (lexicon.Profile, error) {
	if name != "" {
		p, ok := k.profiles[name]
		if !ok {
			return lexicon.Profile{}, fmt.Errorf("unknown profile %q", name)
		}
		return p, nil
	}
	if p, ok := k.profiles[""]; ok {
		return p, nil
	}
	return lexicon.Profile{}, nil
}

// checkExpectation validates the shape of an expectation: a known entry index
// and a non-empty, in-document, UTF-8-aligned byte range.
func checkExpectation(exp Expectation, entryCount int, doc string) error {
	if exp.EntryIndex < 0 || exp.EntryIndex >= entryCount {
		return fmt.Errorf("entry index %d out of range (the kit has %d entries)", exp.EntryIndex, entryCount)
	}
	if exp.Start >= exp.End {
		return fmt.Errorf("empty range [%d, %d)", exp.Start, exp.End)
	}
	if exp.Start < 0 || exp.End > len(doc) {
		return fmt.Errorf("range [%d, %d) outside the document of length %d", exp.Start, exp.End, len(doc))
	}
	if !utf8.RuneStart([]byte(doc)[exp.Start]) {
		return fmt.Errorf("range [%d, %d) start not aligned to a UTF-8 code point boundary", exp.Start, exp.End)
	}
	if exp.End < len(doc) && !utf8.RuneStart([]byte(doc)[exp.End]) {
		return fmt.Errorf("range [%d, %d) end not aligned to a UTF-8 code point boundary", exp.Start, exp.End)
	}
	return nil
}

// expectationMet reports whether some match at [start, end) carries the
// expected entry value: alias, type, ref, canonical form, flags and
// attributes.
func (k *Kit) expectationMet(tx *gazetteer.Text, matches []gazetteer.Match, want Entry, start, end int) bool {
	for _, m := range matches {
		t0 := tx.Terms()[tx.TermIndex(m.Start)]
		t1 := tx.Terms()[tx.TermIndex(m.End-1)]
		if t0.Token.Start != start || t1.Token.End != end {
			continue
		}
		for _, a := range m.Aliases {
			if entryEqual(a.Entry, want) {
				return true
			}
		}
	}
	return false
}
