package lexicon

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/amarin/lexicon/textnorm"
)

// analyzerVersion changes whenever analysis rules of this package change the
// produced terms (hosts reindex).
const analyzerVersion = "2"

// Analyzer turns text into terms with lemmas: textnorm tokens, abbreviations,
// lemmas from Dictionaries filtered by a Profile, stop words. One Analyzer
// serves index building, query parsing and NER, so they cannot diverge. Safe
// for concurrent use.
type Analyzer struct {
	tokenProfile *textnorm.TokenProfile
	dicts        Dictionaries
	rules        textnorm.Rules
	cache        *lemmaCache // nil when disabled
}

// NewAnalyzer returns an analyzer over d with orthography rules r.
func NewAnalyzer(d Dictionaries, r textnorm.Rules, opts AnalyzerOptions) *Analyzer {
	a := &Analyzer{dicts: d, rules: r}

	size := opts.CacheSize
	if size == 0 {
		size = DefaultCacheSize
	}

	if size > 0 {
		a.cache = newLemmaCache(size)
	}

	return a
}

// cacheAt is the lemma cache of the current dictionary set; nil when disabled.
func (a *Analyzer) cacheAt() *lru {
	if a.cache == nil {
		return nil
	}

	return a.cache.at(a.dicts.Version())
}

// Analyze returns the terms of text under profile p: in ModeIndex the index
// terms (genodex P1), otherwise exactly one term per token.
func (a *Analyzer) Analyze(text string, p Profile, m Mode) []Term {
	toks := textnorm.TokenizeProfile(a.rules, text, a.tokenProfile)

	if m != ModeIndex {
		out := make([]Term, len(toks))
		for i, tok := range toks {
			out[i] = a.fullTerm(tok, p)
		}

		return out
	}

	var out []Term

	for _, tok := range toks {
		out = append(out, a.indexTerms(tok, p)...)
	}

	return out
}

// Version identifies what the library contributes to terms: analyzer rules,
// orthography rule set and the dictionary set. Hosts store it with derived
// data and recompute on change. Profiles are host definitions and are not
// part of Version: a host that changes a profile versions it itself.
func (a *Analyzer) Version() string {
	suffix := ""
	if a.tokenProfile != nil {
		suffix = fmt.Sprintf("/record-v1-%x", sha256.Sum256([]byte(fmt.Sprintf("%#v", *a.tokenProfile))))
	}
	return "analyzer-" + analyzerVersion + "/" + a.rules.Name + "-" + a.rules.Version + suffix + "/" + a.dicts.Version()
}

// WithTokenProfile returns an independent view. Nil restores default tokenization.
func (a *Analyzer) WithTokenProfile(p *textnorm.TokenProfile) *Analyzer {
	copy := *a
	if p != nil {
		profile := *p
		profile.Marks = slices.Clone(p.Marks)
		for i := range profile.Marks {
			profile.Marks[i].After = slices.Clone(p.Marks[i].After)
		}
		profile.Split = slices.Clone(p.Split)
		for i := range profile.Split {
			profile.Split[i].Prefixes = slices.Clone(p.Split[i].Prefixes)
		}
		p = &profile
	}
	copy.tokenProfile = p
	return &copy
}
