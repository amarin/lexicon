package kit

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/rules"
	"github.com/amarin/lexicon/textnorm"
)

// Entry is a gazetteer correspondence entry recorded in a kit. It is exactly a
// [gazetteer.Entry]: alias, type, ref, canonical form, attributes and flags.
type Entry = gazetteer.Entry

// Form is one word form with its grammeme tag, as supplied to [Kit.AddForms].
type Form struct {
	// Word is the word form (e.g. "Лёши").
	Word string
	// Tag is the grammeme tag of the form (e.g. "NOUN,masc,sing,gent").
	Tag string
}

// formTriple is a staged (word, lemma, tag) correspondence. Staged triples are
// held in authoring state and folded into the overlay at Compile.
type formTriple struct {
	word  string
	lemma string
	tag   string
}

// Fixture is one synthetic document for [Kit.Validate]: the document text, an
// optional named kit profile and the expectations that must hold in it.
type Fixture struct {
	// Doc is the document text to analyze.
	Doc string
	// Profile selects a named kit profile; "" means the empty-key profile or
	// the zero profile when that key is absent.
	Profile string
	// Expectations are the expected alias occurrences.
	Expectations []Expectation
}

// Expectation identifies one expected gazetteer match in a synthetic document:
// the index of the entry in [Kit.Entries] and the exact half-open byte range
// where the match must occur.
type Expectation struct {
	// EntryIndex is the index of the expected entry in [Kit.Entries].
	EntryIndex int
	// Start and End are byte offsets into the document text. The range is
	// half-open [Start, End), non-empty, within the document and aligned to
	// UTF-8 code point boundaries.
	Start int
	End   int
}

// ValidateOptions configure [Kit.Validate].
type ValidateOptions struct {
	// Orthography is the textnorm rules used for analysis; the zero value
	// means the Modern orthography.
	Orthography textnorm.Rules
}

// ValidateReport contains the results of [Kit.Validate].
type ValidateReport struct {
	// Fails identifies every unmet expectation by document index, entry index
	// and byte range. An empty slice means every expectation was met.
	Fails []FailedExpectation
}

// FailedExpectation identifies an unmet validation expectation.
type FailedExpectation struct {
	// DocIndex is the index of the document in the validation input.
	DocIndex int
	// EntryIndex is the index of the expected entry in [Kit.Entries].
	EntryIndex int
	// Start and End are the expected byte range.
	Start int
	End   int
}

// Kit is a classification kit. It carries either authoring state (populated
// by [New]) or loaded state (populated by [Load]/[LoadFS]). Authoring methods
// ([Kit.Add], [Kit.AddForms], [Kit.CopyForms], [Kit.Covered], [Kit.Validate],
// [Kit.Compile]) operate on an authored kit; the loaded accessors
// ([Kit.OverlayDict], [Kit.BaseDict], [Kit.GazetteerSource], [Kit.Version])
// operate on a loaded kit. [Kit.OpenPipeline] works on both.
type Kit struct {
	name   string
	loaded bool

	// entries are held in insertion order for both authored and loaded kits.
	entries []Entry
	// rules, profiles and nesting are the kit's NER configuration; identical
	// for authored (from Config) and loaded (from component files) kits.
	rules    []rules.File
	profiles map[string]lexicon.Profile
	nesting  map[string][]string

	// authoring state
	base             dictHandle // base: BasePath, inherited base.dat (Dense) or external base (overlay extension)
	inheritedOverlay dictHandle // inherited overlay.dat (overlay-mode extension)
	donor            dictHandle
	pending          []formTriple
	dense            bool

	// loaded state
	gazRaw      []byte   // raw gazetteer.tsv bytes
	overlayData []byte   // compiled overlay.dat bytes (overlay mode)
	baseData    []byte   // compiled base.dat bytes (Dense mode)
	manifest    Manifest // verified manifest
}

// New creates a kit from the given configuration. When KitPath is set the kit
// inherits the existing kit's entries, morphology and optional components; an
// explicitly supplied optional component (a non-nil Rules, Profiles or
// Nesting) replaces its inherited value. A load failure returns an error
// identifying the failing input and no kit.
func New(ctx context.Context, cfg Config) (*Kit, error) {
	if strings.TrimSpace(cfg.Name) == "" {
		return nil, fmt.Errorf("kit: name must not be empty")
	}

	k := &Kit{
		name: cfg.Name,
	}

	if cfg.DonorPath != "" {
		h, err := openDict(cfg.DonorPath)
		if err != nil {
			return nil, err
		}
		k.donor = h
	}

	if cfg.KitPath != "" {
		lk, err := Load(ctx, cfg.KitPath)
		if err != nil {
			return nil, fmt.Errorf("kit: extend %s: %w", cfg.KitPath, err)
		}
		// Inherit the existing kit's state.
		k.entries = lk.entries
		k.rules = lk.rules
		k.profiles = lk.profiles
		k.nesting = lk.nesting
		if len(lk.baseData) > 0 {
			// Extend a Dense kit: inherit Dense mode and its base.
			h, err := openDictData(lk.baseData)
			if err != nil {
				return nil, err
			}
			k.base = h
			k.dense = true
			if cfg.BasePath != "" {
				return nil, fmt.Errorf("%w: %s contains base.dat and BasePath %s are both set", ErrConflictingBase, cfg.KitPath, cfg.BasePath)
			}
		} else {
			// Extend an overlay (or empty) kit: inherit the overlay and adopt
			// the external base for coverage checks.
			if len(lk.overlayData) > 0 {
				h, err := openDictData(lk.overlayData)
				if err != nil {
					return nil, err
				}
				k.inheritedOverlay = h
			}
			k.dense = cfg.Dense
			if cfg.BasePath != "" {
				h, err := openDict(cfg.BasePath)
				if err != nil {
					return nil, err
				}
				k.base = h
			}
		}
		// Explicitly supplied optional components replace what was inherited.
		if cfg.Rules != nil {
			k.rules = cfg.Rules
		}
		if cfg.Profiles != nil {
			k.profiles = cfg.Profiles
		}
		if cfg.Nesting != nil {
			k.nesting = cfg.Nesting
		}
		return k, nil
	}

	k.rules = cfg.Rules
	k.profiles = cfg.Profiles
	k.nesting = cfg.Nesting
	k.dense = cfg.Dense
	if cfg.BasePath != "" {
		h, err := openDict(cfg.BasePath)
		if err != nil {
			return nil, err
		}
		k.base = h
	}
	return k, nil
}

// Add records one gazetteer entry, including its optional flags and
// attributes. An empty canonical form defaults to the alias. An entry that
// cannot round-trip through the kit TSV format is rejected without changing
// the kit. Several entries may share an alias.
func (k *Kit) Add(e Entry) error {
	if e.Canonical == "" {
		e.Canonical = e.Alias
	}
	if err := checkTSVRoundTrip(e); err != nil {
		return err
	}
	k.entries = append(k.entries, e)
	return nil
}

// Entries returns the kit's entries in insertion order, including inherited
// entries.
func (k *Kit) Entries() []Entry {
	out := make([]Entry, len(k.entries))
	copy(out, k.entries)
	return out
}

// Rules returns the kit's NER rule files.
func (k *Kit) Rules() []rules.File {
	out := make([]rules.File, len(k.rules))
	copy(out, k.rules)
	return out
}

// RulesBook compiles the kit's rule files into a book; nil when the kit has
// no rules.
func (k *Kit) RulesBook() (*rules.Book, error) {
	if len(k.rules) == 0 {
		return nil, nil
	}
	return rules.Compile(k.rules...)
}

// Profiles returns the kit's named analyzer profiles.
func (k *Kit) Profiles() map[string]lexicon.Profile {
	out := make(map[string]lexicon.Profile, len(k.profiles))
	for n, p := range k.profiles {
		out[n] = p
	}
	return out
}

// Nesting returns the kit's type nesting allowlist.
func (k *Kit) Nesting() map[string][]string {
	out := make(map[string][]string, len(k.nesting))
	for t, inners := range k.nesting {
		out[t] = append([]string(nil), inners...)
	}
	return out
}

// OverlayDict returns a built-in dictionary descriptor for the kit overlay,
// to be registered under Kind "morph" and Name "morph.<name>". The second
// result is false when the kit has no overlay component.
func (k *Kit) OverlayDict() (lexicon.BuiltinDict, bool) {
	if k.loaded && len(k.overlayData) > 0 {
		return lexicon.BuiltinDict{
			Name:   "morph." + k.name,
			Kind:   kindMorph,
			Format: lexicon.FormatDat,
			Data:   k.overlayData,
		}, true
	}
	return lexicon.BuiltinDict{}, false
}

// BaseDict returns the compiled base dictionary bytes for a Dense kit, to be
// supplied via lexicon.Options.Base. The second result is false when the kit
// has no base component.
func (k *Kit) BaseDict() ([]byte, bool) {
	if k.loaded && len(k.baseData) > 0 {
		return k.baseData, true
	}
	return nil, false
}

// sourceName is the kit's gazetteer source name.
func (k *Kit) sourceName() string {
	return "kit:" + k.name
}

// GazetteerSource returns the kit's gazetteer source, named "kit:<name>".
func (k *Kit) GazetteerSource() gazetteer.Source {
	if k.loaded {
		return gazetteer.NewTSVSourceData(k.sourceName(), k.gazRaw)
	}
	return gazetteer.NewTSVSourceData(k.sourceName(), renderTSV(k.entries))
}

// Version returns the verified content version from the manifest. It is empty
// for an authored (not yet loaded) kit.
func (k *Kit) Version() string {
	return k.manifest.ContentVersion
}

// Manifest returns a copy of the verified manifest. For an authored kit it
// returns the zero value.
func (k *Kit) Manifest() Manifest {
	m := k.manifest
	m.Components = slices.Clone(m.Components)
	return m
}
