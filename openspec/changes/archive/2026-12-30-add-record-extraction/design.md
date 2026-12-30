## Context

Genodex used lexicon v0.5.0 and an external role adapter. The local kit pipeline can assemble NER rules and dictionaries. A ner.Fact refers to spans within one result. Indexes into two such arrays collide. See [acceptance gates](tasks.md) and [the proposed example](example.yaml).

## Goals / Non-Goals

**Goals:** extract one event with traceable cross-field bindings; reuse the current NER; support new domain kinds through data; keep ambiguous evidence available for review.

**Non-goals:** attaching people to persistent IDs, applying edits, inferring across books or shipping private fixtures. Genodex provides accessible context, geography, dates with provenance, historical conventions, candidate ranking and review.

## Decisions

### API and sources

Agreed additive exports in package record:

```go
type Config struct {
    Bundle fs.FS
    Analyzer *lexicon.Analyzer
    Sources []gazetteer.Source
}
type Request struct {
    Record Event
    Fields []Field
    Citation *Citation
    Known Context
    Focus []string
}
type Result struct {
    Mentions []Mention
    Entities []Entity
    Roles []Assignment
    Observations []Observation
    Facts []Fact
    Issues []Issue
    Version Version
}
type Version struct {
    Analyzer string
    NER string
    Rules string
}
func Compile(ctx context.Context, cfg Config) (*Engine, error)
func (e *Engine) Extract(ctx context.Context, req Request) (Result, error)
func (e *Engine) Version() Version
```

Add func (a *Analyzer) WithTokenProfile(profile *textnorm.TokenProfile) *Analyzer in the root package. Nil selects unchanged default behaviour. Compile derives a separate analyzer and uses it for both gazetteer compilation and NER. Do not mutate the supplied analyzer. Accept an external os.DirFS or embedded fs.FS. Event has ID, Kind and Revision. Focus refers to field instance IDs. Keep document NER, Analyzer.Analyze, Analyzer.Version and existing kit signatures compatible. Consumer interfaces live in deps.go. Use the existing YAML module outside textnorm.

The Genodex adapter owns ExtractRecordFresh(context.Context, record.Request) (record.Result, error) outside the store transaction and RecordVersion(context.Context) (record.Version, error) inside a read snapshot. The adapter returns ErrSnapshotNotReady for stale or pending sources. Engine.Version returns the loaded snapshot without I/O or waiting for refresh. Compare source revisions and known decisions separately before apply. Keep SnapshotExtractor, search indexing and query parsing on their existing paths.

Request carries schema lexicon.record/v1, one record (ID, kind, revision), fields (instance ID, kind, revision, original text, optional section and ordinal), optional citation with supplied field ranges, known entities, mentions, decisions, typed values, context revision and optional focus IDs. Prefer full citation NER when supplied; check exact slice equality, never locate a repeated field by first occurrence. Otherwise process fields independently. Record segmentation mode. No implicit matches across delimiters. Reject invalid requests or cancellation as Go errors. Missing evidence is a successful partial result.

Result contains mentions, entities, role assignments, observations, facts, issues and versions. Each reference resolves in the response or supplied context. Use source field ID and revision with half-open byte and rune ranges, including nested uncertain readings. Preserve raw evidence. Use deterministic IDs based on record, field, source interval, rule and local role, independent of call order. Facts carry rule, typed arguments, explicit/inferred basis, polarity, evidence and dependencies. Keep a disputed reading independent of assignment and identity. Dates calculated from reported age never upgrade to directly recorded evidence.

### Execution

1. Validate input, pin one snapshot. Apply a domain token profile. Preserve a trace of marked and split tokens. Compile YAML in record, keep tokenization free of YAML imports. Match allowed prefixes and check title-case suffixes, length and grapheme boundaries. Restrict editorial punctuation to the configured neighbourhood. Carry intervals through assembly instead of subtracting a fixed byte count.
2. Run field-aware NER. Use existing rules for morphological relabel, label and emit. Expose candidates before destructive grouping. Preserve both the status of a primary match and a local grouping hypothesis. A Surn reading does not imply a surname candidate if the gazetteer already chose a settlement. Keep pre-filter reasons in explain mode. Do not ban kin words globally.
3. Bind local roles and relationship arguments. Selection defaults to a clause; explicitly allow field, section and event. Count unique entities, retain all supporting mentions. Require explicit evidence for merging. Confirmed context wins over proposals; rejected assignments are excluded at that revision. Conflicting confirmations block dependent conclusions. Support implicit participants and coherent sets of competing assignments. Missing, ambiguous, conflict and limit_exceeded preserve the observation.
4. Evaluate a typed acyclic rule graph in phases (roles, facts, derive). Independent matches run in stable source order; deduplicate identical facts and retain all proofs. Never combine mutually exclusive assignments. No arbitrary code. Declare argument types (entity, event, concept, text, integer, duration, date, range, fact, list). Adding a kind or a composition of supported operators is configuration; a new operator requires library work.
5. For focus, compute prerequisite closure and include transitive evidence. Track negative selectors and cardinality as dependencies. On edits the host can rerun the entire event; the focused result must match full evaluation projected to the same scope.

### Calendar arithmetic

Use dates for source reading where supported. Parse integer, decimal and rational values exactly, fractions last. Permit bare years only by column convention. For completed units find every day B such that B + age <= event < B + (age plus one least unit). Add calendar months including years first, clamp to month end, then weeks and days. Validate by forward calculation. Estimates subtract fixed days before calendar months. Round fractional days outward. Fractional months require a named policy (e.g. preceding anniversary interval); missing policy or imprecise event keeps the observation with an issue. Preserve Julian or Gregorian source calendar; no implicit conversion.

### Bundle and versions

Wrap an existing kit with a sidecar manifest covering its content version, record rules, token profile, value lexicons, signatures and fixtures. Compile off-path, validate and publish immutable engines via host swap. Reject stale analyzer/gazetteer combinations. Old requests finish on their snapshot. Include semantic profile fingerprint, bundle content digest, analyzer, extractor, dictionary and context versions in the result. Plain kit contents and standalone kit APIs stay compatible.

Version.Analyzer includes base version and canonical effective token profile. Version.NER includes Analyzer, extractor semantics, dictionaries, compiled aliases and NER book. Version.Rules identifies record operators, units, signatures, calendar conventions and cross-field rules. Track source and context revisions beside this tuple. A role-only change invalidates dependent facts; an NER-only change re-extracts affected documents; a record token change rebuilds the matching gazetteer and re-extracts affected records. Reuse an old snapshot only if its version and evidence are compatible.

An opt-in record-only change leaves the default analyzer version byte-for-byte identical, including the dictionary suffix. No global analyzerVersion, ner.extractorVersion, orthography or host IndexVersion bump for that path. Version new semantics in the record fingerprint. Genodex computes search.rules_version from the base analyzer without its dictionary suffix plus IndexVersion. A global bump would trigger a full rebuild even with record disabled. Keep search terms and query parsing on the base analyzer: a fused name found by record need not be separately searchable. If a host explicitly indexes with a profile, fingerprint that index and use the matching query profile. A shared term change requires analyzerVersion and ⚠ reindex; shared span changes require ner.extractorVersion and ⚠ re-extract in the release commit subject to the unreleased rule. Orthography table changes require the corresponding textnorm version.

## Alternatives considered

- Concatenating columns with newlines loses repeated field identity and can bind a name across witness sides.
- Adding cross-document indexes to ner.Fact breaks consumers and cannot express a value without an existing span.
- Global settlement relabelling removed 23 primary place spans. Keep side candidates instead.
- Treating every parenthesized question as transparent changed cases 5, 6 and 102. Require context.
- A general scripting runtime adds a dependency and undermines bounded evaluation. Use a finite operator registry.

## Risks / Trade-offs

The 158 records informed tuning. Replay measures compatibility; independent annotations are needed for accuracy. A host without the private snapshot can run synthetic CI but cannot sign off the host gate. Pin snapshot fingerprints and map ordinal cases privately. Preserve accepted decisions when spans move by returning a review issue instead of silently rebinding. Compare cold assembly and warm extraction, allocations and candidate counts against matched configurations. Version skew and candidate growth are reasons to stop activation.

## Migration Plan

Ship additive APIs behind explicit configuration. Compare the old adapter with the new engine locally in read-only mode. Validate focused and full runs and review every difference before host adoption. Roll back by selecting the previous compatible bundle and its matching index and recomputing dependent outputs. Archive only after review.

## Open Questions

The host must choose which source conventions allow fractional-month interpretation and which proposals can enter its review queue.
