# design.md — Classification kits

## Context

A kit bundles everything one classification domain needs:

1. A gazetteer source: alias → (type, ref, canonical) records.
2. An optional morphological overlay: words (and paradigms) the host's base
   dictionary does not contain — e.g. rare hypocoristics the analyzer cannot
   lemmatize.
3. Optional ner rules, analyzer profiles and a nesting map.

Lifecycle (the user's 11 steps): init (name, base, correspondence source,
donor) → work (fill morphology, add correspondences) → validate on synthetic
texts → compile → publish; on the host side — load and attach "one click".

Key existing facts this design leans on:

- gomorphy v1.3.0 exposes `NewBuilder`/`AddForm`/`AddLemma`/`Build`,
  `Open`, `MergeWithOptions` (`MergeAdd`/`MergeReplace`, `RebuildPrediction`),
  `Dictionary.SaveTo` (GMOR format), `Lemma`, `Forms`, `Parse`, `IsKnown`.
- `lexicon.Registry` consults every enabled dictionary for exact readings
  (`snapshot.parse`: non-base kinds only when `IsKnown`); predicted readings
  come only from `KindBase`. So an overlay attached as a separate dictionary
  extends lemmatization without touching the base — no reindex of the base.
- `gazetteer.TSVSource` parses `type⇥ref⇥canonical⇥alias[⇥flags[⇥attrs]]` and
  exports `Entries(ctx, yield)` for reading records back.
- `rules.Compile(files...)` rejects duplicate set names across files.
- `ner.Result` is a finished span/fact set; nothing merges two results today.

## Goals / Non-Goals

**Goals:** a stable authoring API (create/extend/validate/compile), a stable
loading API (attach to registry, build pipeline, embed), and reproducible
content versions.

**Non-goals:** single-pipeline multi-kit merging (future, see D9); shipping
kit data; changes to extraction; pymorphy2 integration.

## Decisions

### D1. Kit format — directory of plain files (chosen)

```
<kit-name>/
  manifest.json     # required, outside the component list
  gazetteer.tsv     # required (may be empty)
  overlay.dat       # present when the overlay is non-empty
  base.dat          # Dense compiled base, mutually exclusive with overlay.dat
  rules.yaml        # optional
  profiles.yaml     # optional
  nesting.yaml      # optional
```

Rejected: a packed archive (`.lkit`) — needs an unpack step or a custom reader,
buys nothing over `fs.FS` loading (D8); rejected: one combined file — worse
diffability and hash granularity. A directory matches `--dicts` habits, stays
hand-editable, and each component hashes separately for the manifest.

### D2. Morphology: reusable authoring state and compiled dictionaries

Keep the authoring form triples and the inherited dictionary as separate
state. Build pending triples using a fresh single-use `morphology.Builder`,
then merge with the inherited overlay using `MergeAdd`. This keeps every
inherited reading, including words absent from the gazetteer, without a
dictionary-wide iterator. The builder labels its tag set `builder` in
v1.3.0. Use OpenCorpora grammeme strings for Russian forms and let
`MergeWithOptions` enforce supported language and tag-set compatibility.

`AddForms(lemma, tag, forms ...Form)` accepts explicit word/tag pairs.
`CopyForms` filters donor `Parse` results to exact readings of the requested
lemma, then copies each paradigm via `Forms`. Stage all triples before
appending them. `Covered(lemma, requiredForms ...string)` checks normalized
exact readings across both dictionaries. A bare lemma does not imply a
complete paradigm.

In overlay mode save the inherited and added overlay as `overlay.dat`.
In Dense mode, if both dictionaries exist, use `MergeAdd` with
`RebuildPrediction: true` and save `base.dat`. With only one dictionary,
save it as the base. With neither, omit the dictionary component. A
loaded Dense kit supplies its base to an extension, which inherits Dense
mode. A separate configured base would compete with the inherited one,
so creation rejects that combination. An overlay kit inherits its overlay
and may select a different external base.

Register an overlay as Name `morph.<kit-name>`, Kind `morph`. Predictions
come from the enabled base only. A host with a kind allowlist declares
`morph` and selects it in any applicable restricted profile.

### D2a. Validation fixtures

Each fixture identifies a document and expected entry indices with half-open
byte ranges. Use a kit-local in-memory implementation of
`lexicon.Dictionaries` with registry-compatible kind selection, exact
reading precedence and base-only prediction. Use the effective merged
base in Dense mode. Create `lexicon.NewAnalyzer` over this view with
Modern orthography by default and allow the author to supply the
orthography. Use the zero profile for gazetteer compilation, as in
`OpenPipeline` without host overrides. Analyze a fixture with its selected
named profile or the empty-key profile (zero by default).

Compare `Snapshot.Match` results by entry value and the byte bounds of
the first and last matched content tokens. Ignore missing entries that a
fixture does not expect. A malformed fixture or a source compilation
failure is a validation error. A missing match is a report item. Checking
`Snapshot.Canonical` would lose the occurrence and record identity.
Validation tests the gazetteer stage. Host end-to-end tests cover rules,
filtering and final NER spans.

### D3. Correspondence source — the gazetteer TSV, reused as-is

`Add(gazetteer.Entry)` appends to an in-memory slice rendered as TSV lines in
`Compile`; extending an existing kit (`Config.KitPath`) reads its
`gazetteer.tsv` back through `TSVSource.Entries`. The ё→е normalization stays
the gazetteer's business (D28 there). Reject entries that would change on
a TSV round trip, except for defaulting an empty canonical form to the
alias. Sort attribute keys during serialization.

### D4. Rule-set names — kit-scoped, no auto-prefixing in v1

In the multi-pipeline mode each kit compiles its own `rules.Book` — duplicate
set names across kits cannot clash. The kit writes its rules file with
`meta.kit: <name>` for provenance. Auto-prefixing (needed for D9's future mode)
is deliberately not added now: it would rewrite rule references (hints and
patterns address sets by name) for no present benefit. Recorded for D9.

### D5. Profiles and nesting — YAML mirrors of the Go values

`profiles.yaml` maps profile names to the name, kinds and grammeme filters of
`lexicon.Profile`. `nesting.yaml` is `type: [inner, ...]`. A kit author may
supply these and a `rules.File` in `Config`; nil means inherit on extension.
A non-nil empty value replaces what was inherited. Retain parsed rule
source alongside the compiled book so extensions can write it again.

### D6. Manifest and content version

The manifest records name, format and content version, with one
`{file, sha256}` entry per component. File checksums use SHA-256 over the
stored bytes. The manifest is not its own component. Load treats the list
as authoritative, so a leftover file from an earlier compilation does not
affect the kit. Require `gazetteer.tsv`, allow at most one dictionary and
reject duplicate or unknown component names.

Derive `content_version` as `sha256:<hex>` from a JSON tuple of format, kit
name, and sorted filename/digest pairs. Use the raw-file SHA-256 for
text components and `Dictionary.ContentHash()` for each dictionary, which
ignores GMOR build metadata. A version derived from all file checksums would
change whenever `SaveTo` stamps a new build time. Recompute the content
version when loading after verifying file checksums and decoding the
components. Write the manifest after its components.

### D7. Loading and pipeline assembly

`Load` and `LoadFS` return a kit with its manifest, gazetteer source (named
`kit:<name>`), rules, profiles, nesting and version. `OverlayDict()` returns
a built-in dictionary descriptor plus a presence indicator. `BaseDict()`
returns the Dense bytes or nil. Hosts attach the overlay through
`Options.Builtin` or the base through `Options.Base` before constructing
their analyzer. The registry retains its existing replacement, profile and
kind rules.

`OpenPipeline(ctx, PipelineConfig)` takes an `NER ner.Config`, optional
host gazetteer sources, type profiles and a gazetteer default profile.
Build a fresh gazetteer using the NER analyzer and clone the source list
before appending the kit. An existing `NER.Gazetteer` cannot accept sources
through its snapshot-only interface and is rejected. Check the kit's
source report before returning `ner.New`.

Use the kit rule book if the host book is nil; reject two books. Merge the
named profiles and nesting, accepting equal values and rejecting conflicts.
Nesting lists are compared as sets. If the host did not select a default
profile, use profile key `""`, inserting a zero profile when absent. A
non-empty default key must exist. Across the effective analyzer profiles,
including the gazetteer profiles, a non-empty `Profile.Name` may be shared
only by equivalent definitions because the analyzer uses it as a cache
key. The host chooses how its analyzer is built and retains ownership of
its registry.

### D8. Embedding — fs.FS, no archive

`LoadFS` over `//go:embed kits/persons` of the directory. The same code path
serves disk (`os.DirFS`) and embed; `Load` is `LoadFS(os.DirFS(dir), ".")`.

### D9. Future: single-pipeline multi-kit — recorded open questions

Not in this change. When revisited, these must be settled:

1. **Set-name collisions** across kits (`rules.Compile` rejects duplicates) —
   kit-prefixed set names with reference rewriting, or a host contract that
   kits use globally unique names.
2. **Profile collisions** — same name, different tables: error, priority or
   rename. A kit profile is compiled into analyzer terms, so silent merge is
   dangerous.
3. **Weights** — per-kit `ner.Weights` for the same type: no obvious winner.
4. **Nesting union** — merging maps is easy; merging *meanings* (A nests X in
   P, B forbids it) is not.
5. **extractorVersion** — one pipeline, many kits: the version must cover the
   union (kit content versions in `Result.Version`).
6. **`gazetteer.Config.Forms` and type-profile gating** per kit type.

The stance for now: kit authors merge kits *by data* (the user's operator
model — combine women's+men's name kits into one names kit before use, which
`Kit` supports via `Config.KitPath` extension), and pipelines stay one-per-kit
with `MergeResults`.

### D10. ner.MergeResults — combine finished outputs

For zero or one input, return an empty result or the original result
respectively. For multiple inputs, group spans by byte range and type,
keeping the source positions for tie-breaking and fact reindexing.
Combine equivalent spans before resolving overlaps. Preserve provenance
so spans that already coexisted remain compatible, including the
same-range label/part case.

Process groups by score, then input and span order of their best
occurrence. Retain a group only if compatible with every retained group.
For a pair with no shared provenance, allow disjoint ranges and configured
strict nesting. Record the first retained conflict for a losing group;
if it has the same range, add the loser as an alternative. Keep existing
alternatives from surviving occurrences, combine alternatives by type and
exclude types present among the survivors at that range. Preserve input
flags and add ambiguity on a tie or multiple refs/normal forms. Facts
follow surviving groups by source index and original span position.

Use a merge-specific version prefix and a SHA-256 digest of an unambiguous
encoding of the ordered input versions and canonical nesting pairs.
Changing input priority or effective nesting can change the output even
when the individual pipeline versions are unchanged.

Re-running the existing weighted interval scheduler would choose a new
subset of already resolved spans and could discard one pipeline's legal
label/part pair. The agreed merge policy keeps compatible inputs and
resolves conflicts by score. It does not claim equivalence to running all
candidates in one pipeline. The extraction algorithm and its version
stay unchanged. Hosts switching from one extraction to multi-kit merging
should recompute previously stored spans.

## Risks / Trade-offs

- **Overlay word count vs registry cost:** every enabled non-base dictionary is
  consulted per word (`IsKnown` check) — kits must stay small (thousands of
  words). Documented; no technical gate in v1.
- **Tag compatibility:** author-supplied tags are opaque to the builder.
  Use the base's grammeme vocabulary. Report any incompatibility detected
  by `MergeWithOptions` as a compile error.
- **Dense rebuild cost:** `RebuildPrediction: true` over a full OpenCorpora
  base is slow (seconds–minutes) — acceptable for an offline compile; the
  non-dense path avoids it entirely.
- **MergeResults ties across kits:** equal scores from different pipelines are
  frequent (same origin weights); deterministic tie-break by result order is
  documented and tested.

## Migration / Rollout

Additive: new package `kit`, new exported function+types in `ner`. No existing
API or behaviour changes. The existing textnorm, analyzer and extractor
versions stay unchanged. The new merge result version covers merge behavior.
Document the feature in the EN/RU scenarios and library pages, README and
CHANGELOG. The runnable example authors a small names kit, validates its
fixtures, compiles to a temporary directory, and loads it into a registry
and pipeline.
