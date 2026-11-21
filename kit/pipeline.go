package kit

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
)

// PipelineConfig supplies the host-side parts of a pipeline built on a
// compiled kit: the NER configuration (without a prebuilt gazetteer), extra
// gazetteer sources to compile alongside the kit source, and the gazetteer's
// type-profile configuration (nil/zero = default, all kinds).
type PipelineConfig struct {
	// Config is the NER configuration. Its Gazetteer field must be nil;
	// OpenPipeline builds the gazetteer itself.
	Config       ner.Config
	Sources      []gazetteer.Source
	TypeProfiles map[string]lexicon.Profile
	// DefaultProfile is the gazetteer's default profile; zero = all kinds.
	DefaultProfile lexicon.Profile
}

// OpenPipeline builds a pipeline that extracts the kit's aliases together
// with the host's own sources. The host must attach any required kit
// dictionary (via OverlayDict or BaseDict) to the analyzer before calling.
// It never touches the host's registry or an existing gazetteer.
func (k *Kit) OpenPipeline(ctx context.Context, cfg PipelineConfig) (*ner.Pipeline, error) {
	if cfg.Config.Gazetteer != nil {
		return nil, errors.New("kit: OpenPipeline: a prebuilt gazetteer is not allowed; the kit builds its own")
	}
	if cfg.Config.Analyzer == nil {
		return nil, errors.New("kit: OpenPipeline: Config.Analyzer is nil")
	}

	kitBook, err := k.RulesBook()
	if err != nil {
		return nil, fmt.Errorf("kit: OpenPipeline: %w", err)
	}
	book, err := mergeRules(cfg.Config.Rules, kitBook)
	if err != nil {
		return nil, err
	}
	profiles, err := mergeProfiles(cfg.Config.Profiles, k.profiles)
	if err != nil {
		return nil, err
	}
	nesting, err := mergeNesting(cfg.Config.Nesting, k.nesting)
	if err != nil {
		return nil, err
	}
	if err := checkDefaultProfile(cfg.Config.DefaultProfile, profiles); err != nil {
		return nil, err
	}
	if err := checkSharedProfileNames(profiles, cfg.TypeProfiles, cfg.DefaultProfile); err != nil {
		return nil, fmt.Errorf("kit: OpenPipeline: %w", err)
	}

	sources := make([]gazetteer.Source, 0, len(cfg.Sources)+1)
	sources = append(sources, cfg.Sources...)
	sources = append(sources, k.GazetteerSource())
	g, err := gazetteer.New(ctx, gazetteer.Config{
		Analyzer:       cfg.Config.Analyzer,
		TypeProfiles:   cfg.TypeProfiles,
		DefaultProfile: cfg.DefaultProfile,
		Sources:        sources,
	})
	if err != nil {
		return nil, fmt.Errorf("kit: OpenPipeline: %w", err)
	}
	if err := k.kitSourceError(g.Snapshot()); err != nil {
		return nil, err
	}

	return ner.New(ner.Config{
		Analyzer:           cfg.Config.Analyzer,
		Gazetteer:          g,
		Rules:              book,
		Profiles:           profiles,
		DefaultProfile:     cfg.Config.DefaultProfile,
		Nesting:            nesting,
		Weights:            cfg.Config.Weights,
		MinLemmaMatchRunes: cfg.Config.MinLemmaMatchRunes,
	})
}

// kitSourceError returns an error when the kit's own source failed to
// compile into the snapshot.
func (k *Kit) kitSourceError(snap *gazetteer.Snapshot) error {
	for _, r := range snap.Reports() {
		if r.Source != k.sourceName() {
			continue
		}
		if r.Err == nil {
			return nil
		}
		return fmt.Errorf("kit: source %q: %w", r.Source, r.Err)
	}
	return fmt.Errorf("kit: source %q: no compile report", k.sourceName())
}

// mergeRules picks the rule book: the kit's when the host supplied none;
// two books is an error.
func mergeRules(host, kitBook *rules.Book) (*rules.Book, error) {
	if host != nil && kitBook != nil {
		return nil, errors.New("kit: OpenPipeline: both the host and the kit supply a rule book")
	}
	if kitBook != nil {
		return kitBook, nil
	}
	return host, nil
}

// mergeProfiles unifies the host and kit profile maps: equal duplicate
// values are accepted, conflicting ones are rejected.
func mergeProfiles(host, kit map[string]lexicon.Profile) (map[string]lexicon.Profile, error) {
	out := make(map[string]lexicon.Profile, len(host)+len(kit))
	maps.Copy(out, host)
	for name, p := range kit {
		if old, ok := out[name]; ok {
			if !profilesEqual(old, p) {
				return nil, fmt.Errorf("kit: OpenPipeline: conflicting profile %q between host and kit", name)
			}
			continue
		}
		out[name] = p
	}
	return out, nil
}

// mergeNesting unifies the host and kit nesting maps, comparing inner-type
// lists as sets.
func mergeNesting(host, kit map[string][]string) (map[string][]string, error) {
	out := make(map[string][]string, len(host)+len(kit))
	maps.Copy(out, host)
	for outer, inners := range kit {
		if old, ok := out[outer]; ok {
			if !sameSet(old, inners) {
				return nil, fmt.Errorf("kit: OpenPipeline: conflicting nesting for type %q between host and kit", outer)
			}
			continue
		}
		out[outer] = inners
	}
	return out, nil
}

// checkDefaultProfile ensures an explicitly selected default profile exists
// and inserts the empty-key zero profile when neither is given.
func checkDefaultProfile(def string, profiles map[string]lexicon.Profile) error {
	if def != "" {
		if _, ok := profiles[def]; !ok {
			return fmt.Errorf("kit: OpenPipeline: default profile %q is not in the merged profiles", def)
		}
		return nil
	}
	if _, ok := profiles[""]; !ok {
		profiles[""] = lexicon.Profile{}
	}
	return nil
}

// checkSharedProfileNames rejects profiles with the same non-empty
// Profile.Name but different effective definitions, across the document
// profiles, the gazetteer type profiles and the gazetteer default profile.
func checkSharedProfileNames(profiles map[string]lexicon.Profile, typeProfiles map[string]lexicon.Profile, def lexicon.Profile) error {
	seen := map[string]lexicon.Profile{}
	var bad []string
	add := func(p lexicon.Profile) {
		if p.Name == "" {
			return
		}
		old, ok := seen[p.Name]
		if !ok {
			seen[p.Name] = p
			return
		}
		if !profilesEqual(old, p) {
			bad = append(bad, p.Name)
		}
	}
	for _, p := range profiles {
		add(p)
	}
	for _, p := range typeProfiles {
		add(p)
	}
	add(def)
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	uniq := slices.Compact(bad)
	return fmt.Errorf("profile name %s is shared by different profile definitions", strings.Join(uniq, ", "))
}

// profilesEqual compares the profile name and effective dictionary filters.
// Kinds and grammemes are membership tests. Empty grammeme lists keep all
// readings, and filters for kinds outside an explicit selection are unused.
func profilesEqual(a, b lexicon.Profile) bool {
	if a.Name != b.Name || !sameSet(a.Kinds, b.Kinds) {
		return false
	}
	matchFilters := func(left, right map[lexicon.Kind][]string) bool {
		for kind, allowed := range left {
			if len(allowed) == 0 || (len(a.Kinds) > 0 && !slices.Contains(a.Kinds, kind)) {
				continue
			}
			if !sameSet(allowed, right[kind]) {
				return false
			}
		}
		return true
	}
	return matchFilters(a.Grammemes, b.Grammemes) && matchFilters(b.Grammemes, a.Grammemes)
}

// sameSet reports whether both lists allow the same values.
func sameSet[S ~string](a, b []S) bool {
	return slices.Equal(sortedUnique(a), sortedUnique(b))
}

func sortedUnique[S ~string](values []S) []S {
	out := slices.Clone(values)
	slices.Sort(out)
	return slices.Compact(out)
}
