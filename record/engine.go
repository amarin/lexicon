// Package record extracts local evidence across fields of one event.
package record

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/rules"
	"github.com/amarin/lexicon/textnorm"
	"go.yaml.in/yaml/v3"
)

// Config supplies the host's NER settings and optional token.yaml.
// See profiles/metric for the versioned parish register bundle.
// Non-empty FieldRules replace the default book per field kind.
// NER.Analyzer and NER.Gazetteer are always built from Analyzer and Sources.
type Config struct {
	// FieldBooks supplies host rules after field-specific YAML prerequisites.
	FieldBooks      map[string][]rules.File
	RequireManifest bool
	Bundle          fs.FS
	Analyzer        *lexicon.Analyzer
	Sources         []gazetteer.Source
	NER             ner.Config
	FieldRules      map[string]*rules.Book
	Witness         WitnessSelector
	TypeProfiles    map[string]lexicon.Profile
}

// Version separates analysis, span generation and event logic.
type Version struct{ Analyzer, NER, Rules string }

// Engine holds a fixed record pipeline.
type Engine struct {
	digest     string
	dictionary string
	program    *program
	fields     map[string]*ner.Pipeline
	witness    WitnessSelector
	pipeline   *ner.Pipeline
	version    Version
	analyzer   *lexicon.Analyzer
	profile    lexicon.Profile
}

// LoadTokenProfile decodes a single strict profile.
func LoadTokenProfile(r io.Reader) (*textnorm.TokenProfile, error) {
	var p textnorm.TokenProfile
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("expected a single YAML document")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// Compile builds the alias snapshot and document pipeline with one analyzer.
func Compile(ctx context.Context, cfg Config) (*Engine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.Analyzer == nil {
		return nil, errors.New("record: missing analyzer")
	}
	seal, digest, err := freeze(&cfg)
	if err != nil {
		return nil, fmt.Errorf("manifest.yaml: %w", err)
	}
	if err := configure(&cfg); err != nil {
		return nil, fmt.Errorf("record.yaml: %w", err)
	}
	prog, err := loadProgram(cfg.Bundle)
	if err != nil {
		return nil, fmt.Errorf("events.yaml: %w", err)
	}
	a := cfg.Analyzer
	initial := a.Version()
	if cfg.Bundle != nil {
		f, err := cfg.Bundle.Open("token.yaml")
		if err == nil {
			p, e := LoadTokenProfile(f)
			f.Close()
			if e != nil {
				return nil, fmt.Errorf("token.yaml: %w", e)
			}
			a = a.WithTokenProfile(p)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	n := cfg.NER
	if n.Profiles == nil {
		n.Profiles = map[string]lexicon.Profile{"default": {Name: "default"}}
		n.DefaultProfile = "default"
	}
	prof, ok := n.Profiles[n.DefaultProfile]
	if !ok {
		return nil, errors.New("record: undefined default profile")
	}
	gz, err := gazetteer.New(ctx, gazetteer.Config{Analyzer: a, TypeProfiles: cfg.TypeProfiles, DefaultProfile: prof, Sources: cfg.Sources})
	if err != nil {
		return nil, err
	}
	for _, report := range gz.Snapshot().Reports() {
		if report.Err != nil {
			return nil, report.Err
		}
	}
	n.Analyzer = a
	n.Gazetteer = gz
	pipe, err := ner.New(n)
	if err != nil {
		return nil, err
	}
	snapshot, err := pipe.Extract(ctx, ner.Doc{})
	if err != nil {
		return nil, err
	}
	fields := map[string]*ner.Pipeline{}
	versions := []string{snapshot.Version}
	compiled := map[string]*ner.Pipeline{}
	for kind, book := range cfg.FieldRules {
		if book == nil || book.Version() == "" || kind == "" {
			return nil, errors.New("invalid field book")
		}
		n.Rules = book
		if compiled[book.Version()] == nil {
			compiled[book.Version()], err = ner.New(n)
		}
		fields[kind] = compiled[book.Version()]
		if err != nil {
			return nil, err
		}
		versions = append(versions, fmt.Sprintf("%q:%s", kind, book.Version()))
	}
	sort.Strings(versions)
	if cfg.Witness != (WitnessSelector{}) && (cfg.Witness.Field == "" || cfg.Witness.Heading == "" || cfg.Witness.Join == "") {
		return nil, errors.New("invalid witness selector")
	}
	if cfg.Analyzer.Version() != initial {
		return nil, ErrStale
	}
	encoded, err := json.Marshal(prog)
	if err != nil {
		return nil, err
	}
	engine := &Engine{digest: digest, dictionary: gz.Snapshot().Version(), program: prog, fields: fields, witness: cfg.Witness, pipeline: pipe, analyzer: a, profile: prof, version: Version{Analyzer: a.Version(), NER: fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(versions, "/")))), Rules: fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("record-v5:%#v:%s", cfg.Witness, encoded))))}}
	if seal.Analyzer != "" && seal.Analyzer != engine.version.Analyzer || seal.NER != "" && seal.NER != engine.version.NER {
		return nil, fmt.Errorf("manifest.yaml: incompatible analyzer or NER snapshot")
	}
	return engine, nil
}

// Version reads the published snapshot without touching host resources.
func (e *Engine) Version() Version { return e.version }
