package kit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/amarin/gomorphy/pkg/morphology"
	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/textnorm"
)

// buildOverlay builds the kit's overlay dictionary from the inherited overlay
// and the staged form triples. A fresh single-use builder is used for the
// staged triples, then merged with the inherited overlay using MergeAdd, so
// every inherited reading — including words absent from the gazetteer — is
// preserved without enumerating the dictionary.
//
// Returns the overlay dictionary, or an error when the additions are invalid
// or incompatible with the inherited dictionary. A kit with no inherited
// overlay and no staged triples has no overlay and returns a nil dictionary.
func (k *Kit) buildOverlay() (*morphology.Dictionary, error) {
	if len(k.pending) == 0 {
		if k.inheritedOverlay.valid() {
			return k.inheritedOverlay.d, nil
		}
		return nil, nil
	}

	b := morphology.NewBuilder(morphology.BuilderOptions{Source: "kit:" + k.name})
	for _, t := range k.pending {
		if err := b.AddForm(t.word, t.lemma, t.tag); err != nil {
			return nil, fmt.Errorf("kit: add form %q: %w", t.word, err)
		}
	}
	built, err := b.Build()
	if err != nil {
		return nil, fmt.Errorf("kit: build overlay: %w", err)
	}

	if k.inheritedOverlay.valid() {
		merged, err := morphology.MergeWithOptions(k.inheritedOverlay.d, []*morphology.Dictionary{built}, morphology.MergeOptions{Mode: morphology.MergeAdd})
		if err != nil {
			return nil, fmt.Errorf("kit: merge overlay: %w", err)
		}
		return merged, nil
	}
	return built, nil
}

// buildDictionary returns the overlay or, in Dense mode, the standalone base.
func (k *Kit) buildDictionary() (*morphology.Dictionary, error) {
	overlay, err := k.buildOverlay()
	if err != nil || !k.dense || !k.base.valid() {
		return overlay, err
	}
	if overlay == nil {
		return k.base.d, nil
	}
	dict, err := morphology.MergeWithOptions(k.base.d, []*morphology.Dictionary{overlay}, morphology.MergeOptions{
		Mode: morphology.MergeAdd, RebuildPrediction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("kit: dense merge: %w", err)
	}
	return dict, nil
}

// AddForms stages the lemma with the given tag and each supplied word form
// with its own tag for later compilation. With no forms it stages the lemma
// form alone. The lemma and every word form must be non-empty.
func (k *Kit) AddForms(lemma, tag string, forms ...Form) error {
	if strings.TrimSpace(lemma) == "" {
		return errors.New("kit: AddForms: lemma must not be empty")
	}
	staged := make([]formTriple, 1, len(forms)+1)
	staged[0] = formTriple{word: lemma, lemma: lemma, tag: tag}
	for _, f := range forms {
		if strings.TrimSpace(f.Word) == "" {
			return errors.New("kit: AddForms: form word must not be empty")
		}
		staged = append(staged, formTriple{word: f.Word, lemma: lemma, tag: f.Tag})
	}
	k.pending = append(k.pending, staged...)
	return nil
}

// CopyForms copies the donor's exact paradigms whose lemma matches the
// requested lemma. The donor must be configured, and the lemma must occur in
// the donor as the base form of an exact (non-predicted) reading. An error is
// returned and the overlay is left unchanged when the donor is absent, the
// word has no exact reading of the lemma, or a copied form is invalid.
func (k *Kit) CopyForms(lemma string) error {
	if strings.TrimSpace(lemma) == "" {
		return errors.New("kit: CopyForms: lemma must not be empty")
	}
	if !k.donor.valid() {
		return errors.New("kit: CopyForms: no donor dictionary configured")
	}

	// Deduplicate by (Normal, Tag, Para, Shard): the same paradigm reached
	// through several readings is copied once.
	type paradigmKey struct {
		normal, tag string
		para        uint16
		shard       int
	}
	seen := map[paradigmKey]bool{}
	var staged []formTriple

	for _, r := range k.donor.d.Parse(lemma) {
		if r.Predicted || r.Normal != strings.ToLower(lemma) {
			continue
		}
		key := paradigmKey{normal: r.Normal, tag: r.Tag, para: r.Para, shard: r.Shard}
		if seen[key] {
			continue
		}
		seen[key] = true
		paradigm := k.donor.d.Forms(r)
		if len(paradigm) == 0 {
			return fmt.Errorf("kit: CopyForms: no paradigm for reading of lemma %q", lemma)
		}
		for _, form := range paradigm {
			if strings.TrimSpace(form.Word) == "" {
				return fmt.Errorf("kit: CopyForms: empty form of lemma %q", lemma)
			}
			staged = append(staged, formTriple{word: form.Word, lemma: form.Normal, tag: form.Tag})
		}
	}

	if len(staged) == 0 {
		return fmt.Errorf("kit: CopyForms: donor has no exact reading of lemma %q", lemma)
	}
	k.pending = append(k.pending, staged...)
	return nil
}

// Covered reports whether the lemma and all requested forms resolve exactly
// to the lemma under the kit's default Modern orthography.
func (k *Kit) Covered(lemma string, forms ...string) bool {
	dicts, err := k.dictionaryView()
	if err != nil {
		return false
	}
	analyzer := lexicon.NewAnalyzer(dicts, textnorm.Modern, lexicon.AnalyzerOptions{CacheSize: -1})
	wanted := textnorm.NormalizeWord(textnorm.Modern, lemma)
	for _, word := range append([]string{lemma}, forms...) {
		terms := analyzer.Analyze(word, lexicon.Profile{}, lexicon.ModeFull)
		if len(terms) != 1 {
			return false
		}
		matched := false
		for _, reading := range terms[0].Lemmas {
			if reading.Text == wanted && reading.Flags&(lexicon.FlagPredicted|lexicon.FlagUnknown) == 0 {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
