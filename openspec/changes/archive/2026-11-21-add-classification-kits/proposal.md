# Classification kits

## Why

Hosts running NER across several domains, such as given names and toponyms,
currently assemble gazetteer entries, morphology, rules and profiles by
hand. Classification kits package these components for authoring, validation,
versioned distribution and loading into a host.

## What Changes

- New package `kit`:
  - `kit.New(ctx, Config)` starts a kit: a name, an optional base morphological
    dictionary, an optional existing kit directory to extend, and an optional
    donor dictionary to copy word forms from;
  - `Kit.Add(Entry)` records a gazetteer entry; `Kit.Covered(lemma, forms...)` checks
    whether the analyzer knows the lemma and specified forms; `Kit.AddForms` /
    `Kit.CopyForms` fill the morphological overlay directly or from the donor;
  - `Kit.Validate(ctx, docs)` checks in-memory gazetteer matches and reports unmet
    expectations for particular gazetteer entries and ranges in synthetic texts;
  - `Kit.Compile(dir)` writes the kit directory: `gazetteer.tsv`, `overlay.dat`
    (or, in Dense mode, a standalone `base.dat`), optional rules/profiles/nesting
    and a `manifest.json` with file checksums and a stable content version;
  - `kit.Load` / `kit.LoadFS` open a compiled kit (disk or `//go:embed`) with
    hash verification and expose `OverlayDict()` (a `lexicon.BuiltinDict` for
    the registry), `BaseDict()` (Dense bytes for `lexicon.Options.Base`),
    `GazetteerSource()`, `Rules()`, `Profiles()`, `Nesting()`,
    `Version()`, plus `Kit.OpenPipeline` assembling an `ner.Pipeline` in one
    call.
- `ner.MergeResults(results, cfg)` merges the outputs of several pipelines run
  over the same document into one `Result`: equivalent spans merge,
  existing compatible spans can coexist, and cross-result conflicts are
  resolved by score and nesting. Facts follow surviving arguments. A single
  result passes through unchanged.

Usage modes: **multi-pipeline** (one kit per pipeline + `MergeResults`) is in
scope; **single-pipeline multi-kit** is future work with its open questions
recorded in design.md (D9).

## Capabilities

### New Capabilities

- `kit-build`: authoring and compiling a classification kit.
- `kit-load`: loading a compiled kit and attaching it to a host.
- `ner-merge`: merging extraction results of several pipelines.

## Impact

- New exported API in `kit` and one function in `ner`; no existing behavior
  changes, `ner.extractorVersion` is not bumped (extraction itself is
  untouched, `MergeResults` only combines finished results).
- No new module dependency: `kit` uses `morphology.Builder`, `MergeWithOptions`,
  `SaveTo`, `ContentHash`, `Forms`, `Parse` from gomorphy v1.3.0 (already required);
  `kit` imports `lexicon`, `gazetteer`, `rules`, `ner`.
- Docs: scenarios EN+RU, `library.md`, README, a runnable example.

## Non-goals

- No pymorphy2 wrapper; a kit base is built from host-supplied entries only.
- No automatic recognition of hypocoristics: entries are added manually.
- No single-pipeline multi-kit merge (namespace rule sets, profile/weight
  conflict policy) — future change, questions recorded in design.md.
- No ready-made kit data shipped: this change delivers the mechanism.
- No change to gazetteer matching or the ner extraction pipeline itself.

## Dependencies

gomorphy v1.3.0 (already required). No new modules.
