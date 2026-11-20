package kit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/amarin/gomorphy/pkg/morphology"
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

// buildEffective builds the dictionary set used for morphology coverage
// checks and, in Dense mode, for the compiled base. In Dense mode it merges
// the base and overlay with a rebuilt prediction and returns the standalone
// base; with only one dictionary it returns that one; with neither it returns
// nil. In overlay mode it returns the external base (nil when absent).
func (k *Kit) buildEffective() (*morphology.Dictionary, error) {
	overlay, err := k.buildOverlay()
	if err != nil {
		return nil, err
	}

	var base *morphology.Dictionary
	if k.base.valid() {
		base = k.base.d
	}

	switch {
	case k.dense:
		switch {
		case base == nil && overlay == nil:
			return nil, nil
		case base == nil:
			return overlay, nil
		case overlay == nil:
			return base, nil
		default:
			merged, err := morphology.MergeWithOptions(base, []*morphology.Dictionary{overlay}, morphology.MergeOptions{
				Mode:              morphology.MergeAdd,
				RebuildPrediction: true,
			})
			if err != nil {
				return nil, fmt.Errorf("kit: dense merge: %w", err)
			}
			return merged, nil
		}
	default:
		return base, nil
	}
}

// AddForms stages the lemma with the given tag and each supplied word form
// with its own tag for later compilation. With no forms it stages the lemma
// form alone. The lemma and every word form must be non-empty.
func (k *Kit) AddForms(lemma, tag string, forms ...Form) error {
	if strings.TrimSpace(lemma) == "" {
		return errors.New("kit: AddForms: lemma must not be empty")
	}
	k.pending = append(k.pending, formTriple{word: lemma, lemma: lemma, tag: tag})
	for _, f := range forms {
		if strings.TrimSpace(f.Word) == "" {
			return errors.New("kit: AddForms: form word must not be empty")
		}
		k.pending = append(k.pending, formTriple{word: f.Word, lemma: lemma, tag: f.Tag})
	}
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

// coverageDicts returns the dictionaries whose non-predicted readings count
// for [Kit.Covered]: the combined base and overlay. In Dense mode the merged
// effective base is returned as a single dictionary; in overlay mode the
// external base and the overlay are returned separately.
func (k *Kit) coverageDicts() ([]*morphology.Dictionary, error) {
	overlay, err := k.buildOverlay()
	if err != nil {
		return nil, err
	}
	var base *morphology.Dictionary
	if k.base.valid() {
		base = k.base.d
	}

	if k.dense {
		switch {
		case base == nil && overlay == nil:
			return nil, nil
		case base == nil:
			return []*morphology.Dictionary{overlay}, nil
		case overlay == nil:
			return []*morphology.Dictionary{base}, nil
		default:
			merged, err := morphology.MergeWithOptions(base, []*morphology.Dictionary{overlay}, morphology.MergeOptions{
				Mode:              morphology.MergeAdd,
				RebuildPrediction: true,
			})
			if err != nil {
				return nil, fmt.Errorf("kit: dense merge: %w", err)
			}
			return []*morphology.Dictionary{merged}, nil
		}
	}

	var out []*morphology.Dictionary
	if base != nil {
		out = append(out, base)
	}
	if overlay != nil {
		out = append(out, overlay)
	}
	return out, nil
}

// Covered checks that the lemma itself and every requested form have a
// non-predicted reading with that lemma in the combined base and overlay,
// using the kit analyzer's spelling normalization. With no requested forms it
// checks the lemma alone.
func (k *Kit) Covered(lemma string, forms ...string) bool {
	dicts, err := k.coverageDicts()
	if err != nil || len(dicts) == 0 {
		return false
	}
	wanted := strings.ToLower(lemma)
	wants := append([]string{wanted}, forms...)
	for _, w := range wants {
		found := false
		for _, d := range dicts {
			if hasExactReading(d, w, wanted) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// hasExactReading reports whether d has a non-predicted reading of word whose
// lemma is lemma.
func hasExactReading(d *morphology.Dictionary, word, lemma string) bool {
	for _, r := range d.Parse(word) {
		if !r.Predicted && r.Normal == lemma {
			return true
		}
	}
	return false
}
