# Changelog

Notable changes of the project are recorded in this file (format inspired by
[Keep a Changelog](https://keepachangelog.com/); versions follow semver).

## [Unreleased]

## [0.7.0] - 2026-12-30

### Added

- The opt-in `record` engine extracts roles, relationships and typed facts
  across the fields of an event. It preserves source offsets, alternative
  readings and supporting evidence. Confirmed and rejected bindings travel
  with the host's revision.
- Sealed YAML profiles support validation, atomic activation and rollback.
  The embedded `record/profiles/metric` bundle handles parish registers,
  uncertain readings, joined words, compound ages and estimated birth
  intervals in the Julian and Gregorian calendars.
- Re-extract records when their profile changes. The default analyzer and
  search index keep their versions. ⚠ Reindex only indexes whose own token
  profile changes the terms they store.

## [0.6.0] - 2026-11-21

### Fixed

- Classification kits verify all components before publication and retain the
  prior kit after a preparation error or a successful rollback. All rule
  sets survive the compile/load cycle.
  `LoadFS` can read a filesystem that compiles kits on demand. Kit validation
  accepts equivalent profiles that share an analyzer cache name.
- NER merge preserves allowed nesting at shared boundaries, uses input order
  for equivalent evidence, and avoids scanning disjoint spans. Stored merged
  results from earlier builds use a different version (⚠ re-extract). The
  version encoding preserves the original bytes of all type names.

### Added

- `kit`: new package for classification kits — self-contained bundles of
  gazetteer entries, an optional morphology overlay (or a standalone Dense
  base) and NER configuration (rules, profiles, nesting). Authoring:
  `kit.New`, `Kit.Add`, `Kit.AddForms` / `Kit.CopyForms` (from a donor
  dictionary), `Kit.Covered`, `Kit.Validate` (in-memory fixture check),
  `Kit.Compile` (a directory with `manifest.json`, `gazetteer.tsv`,
  `overlay.dat` or `base.dat`, optional `rules.yaml`, `profiles.yaml`,
  `nesting.yaml`; per-file SHA-256 checksums and a stable content version
  that ignores build metadata). Loading: `kit.Load` / `kit.LoadFS` (disk or
  `//go:embed`) with checksum and content-version verification, exposing
  `OverlayDict()` (a `lexicon.BuiltinDict`), `BaseDict()`,
  `GazetteerSource()`, `Manifest()`, `Rules()`, `RulesBook()`, `Profiles()`, `Nesting()`,
  `Version()`, and `Kit.OpenPipeline` — one call to an `ner.Pipeline` over
  the kit source plus the host's gazetteer sources. Extending a compiled kit
  inherits its entries, overlay/base and optional components.
- `ner`: `MergeResults(results, MergeConfig)` merges the `Result`s of
  several pipelines run over the same document: equivalent spans (same
  range and type) coalesce, compatible spans coexist, cross-result conflicts
  are resolved by score with nesting as the containment rule, losing
  same-range spans become `Alternatives`, and facts follow surviving
  arguments. One input passes through unchanged, including its `Version`;
  the merged version is `merge-3` over the ordered input versions and the
  nesting pairs, so hosts recompute stored spans when they switch to
  merging (⚠ re-extract for the merged results only).
- Example `examples/names-kit` (scenario 27): two kits (a surname with
  oblique forms, a place), validated and compiled, loaded, and one
  extraction merged with `MergeResults`.

## [0.5.1] - 2026-10-07

### Added

- Example `examples/dates` (scenario 26): `dates.Parse` and `dates.Month`
  on record-style dates, with a context year.

### Changed

- Documentation of `dates`: numeric separators (`.`, `/`, `-`), the «-го»
  day form, the «г.» suffix needing a year and the lack of Julian/Gregorian
  conversion are described in scenario 26 and `library.md` (EN + RU); the
  `Parse` godoc is reflowed; scenario 26 is added to the scenario tables. Write-up:
  `docs/implementation/v0.5-dates.md`.

## [0.5.0] - 2026-10-07

### Added

- `dates`: new package for dates in pre-reform Russian records. `Month`
  returns a month number from a month word (nominative, genitive,
  abbreviations, pre-reform spelling: «іюня», «генваря»); `Date` and `Parse`
  read «21 янв.», «21 генваря 1883 года», «21.01», «21.01.1884». The year
  from the text wins over the context year; `Date.YearFromContext` marks a
  substituted year; impossible dates and garbage give `ok=false`. Imports
  only `textnorm`; no `textnorm` table changed, no version bumped
  (requested by genodex record entry).

## [0.4.0] - 2026-10-04

### Added

- `rules`: sequence patterns in rule sets (`patterns:`): elements match a
  candidate span type, a lemma, a grammeme, a token kind or a word shape
  (`shape: {case: title}`), combine on one element, can be negated (`not:`),
  grouped and repeated (`"?"`, `"*"`, `"+"`); actions `relabel` (retype a
  span, the previous reading stays in `Alternatives`), `boost`, `label`
  (create a span over the captured words) and `emit` (a fact). New types:
  `Pattern`, `Element`, `Repeat`, `Action`, `Relabel`, `Boost`, `Label`,
  `Emit`, `Program`, `PatternMatch`, `Capture`, `LatticeSpan`, `Lattice`;
  `RuleSet.Patterns`, `Active.Patterns`. Patterns are gated by document tags
  like hints and triggers.
- `ner`: patterns run after triggers, per sentence, over the candidates
  before resolution. `Result.Facts` and `Fact{Kind, Args, Rule}` — facts
  whose argument spans are all in the output, in match order; a fact
  follows its argument when a later pattern relabels it.
- `ner`: a span created by `label` over other spans is a composite: with
  `Config.Nesting` pairs its parts are output inside it, and a part may
  cover the same range as the composite (a one-word person keeps its
  surname part, a dictionary one or one an earlier pattern labelled). Its
  `Normal` is built from the parts. The match is the context of the parts,
  so a `requires_context` part is kept («Иван Мороз»). The composite takes
  the word flags `Predicted` and `Ambiguous` only from words outside its
  parts; other readings of a range it shares with a part are alternatives
  of the part.
- Person assembly as rule data: fixture `nertest/testdata/persons.*`
  (23 golden cases, modern and pre-reform spelling) and example `persons`.
- `lexicon extract` prints facts (table rows of type `fact`, JSONL lines
  with `fact`, `args`, `rule`).

### Changed

- ⚠ re-extract. A span whose last word is a dotted abbreviation now ends
  after the dot («Калужской губ.», «крест.»); `ner.extractorVersion` is
  `ner-3`, so `Result.Version` changes for every host.

## [0.3.0] - 2026-10-01

### Added

- `lexicon`: `Registry.Inflect(word, kinds, from, want) []string` — forms of
  a word by grammemes («уезд» → «уезды», «уезда», «уездов») through gomorphy
  1.3.0's `Inflect`. `from` selects the source reading among homonyms,
  `want` names the form; exact readings only (predicted ones are not
  inflected), distinct forms in registry order, ё as the dictionary stores
  it, nil when nothing matches. `NumeralGrammemes(n)` gives the grammemes of
  a noun after a count (`nomn sing` / `gent sing` / `gent plur`). Requested
  by genodex for number-dependent labels. Index terms and spans do not
  change: `analyzerVersion` and `ner.extractorVersion` stay as they are.
  Scenario 22 (EN + RU), example `inflect`, `ExampleRegistry_Inflect`,
  `ExampleNumeralGrammemes`.

### Changed

- Roadmap: this release is 0.3; the patterns milestone moves to 0.4.

### Documentation

- Scenario 21 (EN + RU): sharing a dictionary directory with the gomorphy
  CLI — building or refreshing dictionaries with `gomorphy build|update|
  import|merge`, reading the directory with `gomorphy lookup`, file names,
  the missing `.meta` sidecar, format-version compatibility, content-hash
  changes after a rebuild (reindex), atomic replacement and the OpenCorpora
  tag vocabulary. Linked from scenario 11, `cli.md` and `installation.md`.

## [0.2.2] - 2026-09-28

### Changed

- Requires gomorphy v1.3.0 (was v1.2.0). Grammeme checks use gomorphy's
  `HasGrammeme`/`POS` instead of a local helper (decision D27); dictionary
  lookups use `ParseAppend` and no longer clone gomorphy's strings, which
  gomorphy documents as independent copies valid after `Close` (Q5, D22) —
  fewer allocations per `Registry.Parse`. Lemmas and index terms are
  unchanged (`analyzerVersion` stays "2", no reindex).
- gomorphy 1.3.0's `ImportTSV` groups homonymous lemmas of different parts
  of speech («знать» NOUN and INFN) into separate lemmas. Host TSV
  dictionaries give the same lemmas and terms through lexicon as before
  (checked on such a TSV, with and without a grammeme profile).
- Docs: `Profile.Grammemes` matches a whole tag token (godoc, `library.md`,
  scenario 6); agreed normal forms via gomorphy `Inflect` listed as under
  consideration in "Planned".

## [0.2.1] - 2026-09-26

### Fixed

- `lexicon`: `FlagAbbrev` marks only an abbreviated form. A full word that an
  abbreviation dictionary also lists as a lemma («сын», «деревня», «город»)
  got `abbrev` when its lemma came from that dictionary's reading (no base
  dictionary, or a profile filtering the base readings out); now the flag
  is set only when the analysed form (normalized like the lemma) differs
  from the lemma text. «с.», «г.», «кр-нин» are unchanged; lemmas and index
  terms are unchanged (`analyzerVersion` stays "2", no reindex).
- `ner`, `gazetteer`: through the fix above, a span over such a full word is
  no longer flagged `Abbrev` (nor `Ambiguous` by it), and a sentence dot
  after it («…Покровское село.») ends the sentence instead of being taken
  for an abbreviation dot. `extractorVersion` is `ner-2` (⚠ re-extract).

## [0.2.0] - 2026-09-26

### Added

- `gazetteer`: `Entry`/`EntryFlag` (`RequiresContext`, `SurfaceOnly`,
  `CaseSensitive`, `Blocked`); `TSVSource` (files or in-memory data via
  `NewTSVSourceData`, `# key: value` manifest, bad lines listed not fatal)
  and `SliceSource`; a process-wide interner; per-source token tries over
  lemma and surface keys (lemma keys expand combinations, capped at 8);
  zero-allocation matching from every token, branching over lemma
  alternatives, bounded by the longest alias and sentence ends, overlaps
  allowed; variant groups (`Canonical`, `Expand`) by `(source, Ref)`;
  `TypeProfiles`; versioned `Snapshot` swapped atomically on `Refresh`/
  `RefreshSource`; a build report (entries, aliases, keys, capped, blocked,
  duration, errors).
- `rules`: `RuleSet`/`When`, `Hint`, `Trigger` compiled into a `Book`;
  YAML (`go.yaml.in/yaml/v3`) and JSON rule files with a top-level `meta:`
  manifest and tag-gated rule sets; `Load`/`LoadNamed`/`LoadFile` errors
  carry `<file>:<line>` (`Compile` errors additionally `<set>/<rule>`).
- `ner`: the extraction pipeline — `Doc`, `Span`, `SpanFlag`, `Result`,
  `Config` (weights, `Nesting`), `New`/`Extract`, `Explain`; filters
  (`Blocked`, `RequiresContext`, `CaseSensitive`, `MinLemmaMatchRunes`);
  hints and triggers with context windows, absorption and boosts;
  negative triggers subtracting weight from overlapping gazetteer
  candidates; a weighted-sum score (origin and type weight per word,
  length bonus, evidence, ambiguity penalty) with exact ties broken by
  type name; weighted interval scheduling over overlapping spans with
  configurable nesting; same-range losers of other types kept as
  `Span.Alternatives`; a `Types` filter applied after resolution; one
  pinned gazetteer snapshot per `Extract` call (the analyzer and its
  registry stay live), safe for concurrent use; `Result.Version` covering
  the extractor version, analyzer, snapshot (including the gazetteer's
  profiles), rules and pipeline configuration; linear in document size.
- `nertest`: a golden-JSONL test harness (`Case`, `Run`) reporting strict
  and partial precision/recall/F1 per entity type; `Case.Context` for
  host document metadata plus `WithTags` to derive rule-set tags from it.
- CLI: `lexicon extract` (text args or `-` for stdin, one document per
  line; table or JSONL output, `--gazetteer`, `--rules`, `--nest`,
  `--tags`, `--types`, `--explain`) and `lexicon golden` (`--cases`,
  `--min-precision`, `--min-recall`).
- New dependency: `go.yaml.in/yaml/v3` (v3.0.5), for `rules` YAML files.

### Fixed

Found in the pre-release review (2026-09-26); they change behaviour added
above before 0.2.0 was tagged.

- `ner`: a span is `Ambiguous` from its covered words only for an
  ambiguous abbreviation no rule absorbed; homonymy of an ordinary word
  («стали») no longer flags it (on the real base most spans were flagged).
- `ner`: a trigger's `weight` is added to the candidate it proposes (it
  was ignored there), and `absorb` also extends a gazetteer span the
  trigger boosts (span ranges depended on whether the gazetteer knew the
  name).
- CLI: `extract -` keeps stdin lines as read — trimming shifted offsets
  against the offsets contract; the usage text marks the optional
  `extract`/`golden` flags as optional.

### Documentation

- Usage scenarios — what each feature is for, since which version, with
  per-feature history and reindex marks — plus installation, CLI and
  library reference pages, in English (`docs/en/`) and Russian
  (`docs/ru/`).
- Runnable examples in `examples/` (all but `base` need no download; their
  output is checked by `go test ./examples/`) and godoc `Example*`
  functions for `textnorm` and `lexicon`.
- `docs/todo.md`: roadmap, open questions carried over from v0.1,
  follow-ups.
- README marks every feature with the version it appears in and separates
  released from planned.
- Dictionary NER in the user documentation (EN + RU): scenarios 15–20
  (entities with dictionaries, rules and document tags, overlaps and
  explanations, gazetteer refresh, golden sets, the CLI), `gazetteer`,
  `rules`, `ner` and `nertest` in the library reference, `extract` and
  `golden` in the CLI page; runnable examples `ner`, `gazetteer` and
  `golden`, checked by `go test ./examples/`.
- Review of the 0.2 documentation against the code: hint windows, trigger
  weight and absorb, `Ambiguous`, the ambiguity penalty, match breaks at
  punctuation, `Snapshot.Version`, `Report.Check`, CLI synopsis and sample
  output; library details (errors of `ner.New` and `gazetteer.New`,
  weight defaults, `Refresh`, TSV limits, variant groups, `nertest.Run`);
  a "⚠ re-extract" mark and the `Result.Version` table in scenario 13;
  godoc examples for `gazetteer`, `rules`, `ner` and `nertest`; Russian
  wording fixes.

## [0.1.0] - 2026-09-25

### Added

- `textnorm`: `Modern` and `PreReform` orthography rule sets with versions;
  tokenizer emitting every token (words of any script, numbers, punctuation,
  symbols) with byte and code-point offsets into the input as passed,
  grapheme-cluster boundaries, script, case, dotted and sentence-end marks;
  `SplitHyphen`, `UTF16Offsets`, pre-reform ending variants.
- `lexicon`: dictionary `Registry` (host built-ins, `<kind>.<name>.dat|tsv`
  files, provenance sidecars, broken files listed not fatal, content-hash
  version, enable/disable through a `StateStore`, hot `Reload` with
  reference-counted retirement); host-defined `Profile`s; `Analyzer` with
  `ModeIndex` (genodex search P1 behaviour), `ModeFull` (one term per token)
  and `ParseQuery`; per-analyzer lemma cache. Stop words are words whose
  exact readings are all service parts of speech (PREP, CONJ, PRCL, INTJ),
  readings tagged `Abbr` ignored (OpenCorpora letter-name readings of «в»,
  «с», «и»). Base predictions are used only when neither the form nor any
  pre-reform variant has exact readings: exact readings all filtered out by
  the profile give the unknown lemma. Symlinked dictionary files are
  followed.
- `basefetch`: download and compile the OpenCorpora base dictionary.
- CLI `lexicon analyze`, `lexicon dicts list|fetch`.
