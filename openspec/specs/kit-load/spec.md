# kit-load Specification

## Purpose
Load a compiled kit from disk or an embedded filesystem so a host can attach
its morphology and build a NER pipeline with its aliases and configuration.

Audience: engineering-only

## Requirements

### Requirement: Loading a compiled kit

`kit.Load(ctx, dir)` SHALL read `manifest.json` and only the components it
lists. It SHALL require `gazetteer.tsv` and accept at most one dictionary
component, `overlay.dat` or `base.dat`. It SHALL reject a missing or invalid
manifest, an unknown format, duplicate or unknown component names, missing
listed components, invalid component data, and file checksum or content
version mismatches. It SHALL return no partially loaded kit. An error SHALL
identify the manifest or the offending component.

#### Scenario: Gazetteer-only kit

- **WHEN** the manifest lists only `gazetteer.tsv`
- **THEN** the kit exposes its manifest, version and gazetteer source, with no
  dictionary, rules, profiles or nesting

#### Scenario: Corrupted dictionary

- **WHEN** a listed `overlay.dat` does not match its SHA-256 checksum
- **THEN** loading returns an error naming `overlay.dat` and no kit

#### Scenario: Leftover file from a previous compile

- **WHEN** a directory contains an old `overlay.dat` absent from the manifest
- **THEN** loading ignores the old file

### Requirement: Dictionaries attach to the registry

For a kit with an overlay, `Kit.OverlayDict()` SHALL expose a compatible
`lexicon.BuiltinDict` with Name `morph.<kit-name>` and Kind `morph`. Its
readings SHALL apply only to known words and only when the dictionary is
enabled and selected by the analyzer profile. For a Dense kit,
`Kit.BaseDict()` SHALL expose the compiled bytes for `lexicon.Options.Base`,
with ordinary base dictionary prediction semantics. Each accessor SHALL
return an absent value when its component is absent.

#### Scenario: Analyzer sees an attached overlay

- **WHEN** a host registers the overlay, includes `morph` in any restricted
  kind lists and analyzes a known oblique form with an applicable profile
- **THEN** the analyzer includes the exact overlay lemma

#### Scenario: Dense dictionary attaches as the base

- **WHEN** a host sets the Dense kit's bytes as its registry base
- **THEN** the registry uses both generations of exact readings and the base's
  configured prediction data

### Requirement: Kit pipeline assembly

`Kit.OpenPipeline(ctx, cfg)` SHALL build a fresh gazetteer from the kit source
and any additional host sources supplied before compilation. It SHALL use the
host analyzer and retain the host's gazetteer profile configuration when one
is supplied. The host MUST attach any required kit dictionary first.
`OpenPipeline` SHALL leave the host registry and any existing gazetteer intact.
A prebuilt gazetteer in the supplied NER configuration SHALL be rejected.

The pipeline SHALL use the kit rule book when no host book is supplied. Two
supplied books SHALL be rejected. Host and kit profile or nesting keys MAY
coexist. Equal duplicate values SHALL be accepted and conflicting values SHALL
return an error. An explicitly selected default profile MUST exist. With no
selected default and no profile at the empty key, the pipeline SHALL use the
zero profile, which consults all enabled dictionary kinds. Different
effective profile definitions with the same non-empty `Profile.Name` SHALL
return an error, including profiles used to compile the gazetteer. A failure
to compile the kit source SHALL return an error.

#### Scenario: One-call pipeline without a profile file

- **WHEN** the host supplies its analyzer with the required kit dictionary
  attached, and neither side configures a default or profiles
- **THEN** the pipeline uses the zero profile and resolves the kit's aliases

#### Scenario: Host and kit sources participate

- **WHEN** the host supplies additional source definitions and an analyzer
- **THEN** the newly built pipeline can extract mentions from both sets of
  sources

#### Scenario: Conflicting profile configuration

- **WHEN** the host and the kit define the same profile key with unequal values
- **THEN** assembly returns an error identifying the key

#### Scenario: Different keys share an analyzer profile name

- **WHEN** a document profile and a gazetteer profile use the same non-empty
  `Profile.Name` but select different dictionary kinds
- **THEN** assembly returns an error identifying the shared name

### Requirement: Embedded file system loading

`kit.LoadFS(ctx, fsys, dir)` SHALL load a kit directory from an `io/fs.FS`
without requiring disk files. It SHALL apply the same checks as `Load` and
provide equivalent results for the same kit bytes and host configuration.

#### Scenario: Embedded kit matches the disk kit

- **WHEN** both copies are loaded and used to extract the same document
- **THEN** the span sets are identical

### Requirement: Kit version visibility

`Kit.Version()` SHALL return the verified content version from the manifest.

#### Scenario: Republished kit changes the version

- **WHEN** a kit is recompiled with an added entry and reloaded
- **THEN** `Kit.Version()` differs from the previously loaded version

### Requirement: Coordination while loading a kit

`Load` SHALL wait for the publication phase of `Compile` within the same
process. `LoadFS` SHALL invoke a caller-provided filesystem without holding
the publication lock. Callers MUST provide a stable filesystem view for
`LoadFS` and coordinate access across processes that share a mutable
directory.

#### Scenario: Same-process reader sees a complete build

- **WHEN** the same process loads a kit with `Load` while publishing a
  replacement with `Compile`
- **THEN** the reader returns a complete old or new kit

#### Scenario: A filesystem callback publishes a kit

- **WHEN** a filesystem supplied to `LoadFS` calls `Compile` before returning
  the manifest
- **THEN** loading can finish after the callback returns

### Requirement: Equivalent profile filters share an analyzer name

When comparing definitions for the same analyzer profile name,
`OpenPipeline` and `Validate` SHALL treat kind and grammeme lists as sets.
Empty grammeme lists and filters on unselected kinds SHALL be ignored.

#### Scenario: Equivalent profiles appear under different keys

- **WHEN** two profiles share an analyzer name and only differ in the order
  of kinds or grammemes, repeated values, or empty grammar filters
- **THEN** validation and pipeline assembly accept both profiles
