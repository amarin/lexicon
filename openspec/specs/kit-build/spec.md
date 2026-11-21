# kit-build Specification

## Purpose
Author and compile a classification kit from scratch or from an existing kit,
with gazetteer entries, morphology, and optional rules, profiles and nesting.

Audience: engineering-only

## Requirements

### Requirement: Kit creation modes

`kit.New(ctx, Config)` SHALL create a kit from a name, an optional base
dictionary path, an optional existing kit directory and an optional donor
dictionary path. Config SHALL also accept optional rules, named analyzer
profiles and nesting. An extension SHALL inherit existing entries, morphology
and optional components. An explicitly supplied optional component SHALL
replace its inherited value. A load failure SHALL identify the failing input
and return no kit.

#### Scenario: Empty kit

- **WHEN** a kit is created with a name and no paths
- **THEN** it is returned with no entries or dictionary readings

#### Scenario: Extend an existing overlay kit

- **WHEN** an overlay kit is extended, new entries and forms are added and the
  kit is compiled
- **THEN** both generations of entries and readings are present, and omitted
  optional components are retained

#### Scenario: Extend a Dense kit

- **WHEN** a kit containing `base.dat` is extended without a separate base
- **THEN** compilation retains Dense mode and `base.dat` contains the
  inherited and added readings

#### Scenario: Two bases supplied

- **WHEN** the existing kit contains `base.dat` and a separate base path is supplied
- **THEN** creation returns an error identifying the conflicting bases

### Requirement: Adding correspondence entries

`Kit.Add(Entry)` SHALL record one gazetteer entry, including its optional flags
and attributes. An empty canonical form SHALL default to the alias. An entry
that cannot round-trip through the kit TSV format SHALL be rejected without
changing the kit. `Kit.Entries()` SHALL return entries in insertion order,
including inherited entries. Several entries may share an alias.

#### Scenario: Add a hypocoristic mapping

- **WHEN** a kit records «Ваня» as an alias of «Иван»
- **THEN** the record appears in `Entries()` and the compiled gazetteer can
  resolve the alias to «Иван»

#### Scenario: Reject an unrepresentable entry

- **WHEN** an alias contains a tab that the gazetteer TSV format cannot encode
- **THEN** `Add` returns an error and the entry list is unchanged

### Requirement: Morphology coverage check

`Kit.Covered(lemma, requiredForms...)` SHALL check that the lemma itself and every
requested form have a non-predicted reading with that lemma in the combined
base and overlay, using the kit analyzer's spelling normalization. With no
requested forms it SHALL check the lemma itself.

#### Scenario: A partial paradigm is visible

- **WHEN** the base lacks «Лёша» and the overlay contains only its lemma form
- **THEN** `Covered("Лёша")` is true and `Covered("Лёша", "Лёши")` is false

#### Scenario: Predicted reading does not count

- **WHEN** the analyzer only predicts a reading for a requested form
- **THEN** `Covered` returns false

### Requirement: Filling the overlay

`Kit.AddForms(lemma, tag, forms...)` SHALL add the lemma with the given tag and
each supplied word form with its own tag. With no forms it SHALL add the lemma
form alone. `Kit.CopyForms(lemma)` SHALL copy the donor's exact paradigms whose
lemma matches the requested lemma. An invalid addition, absent donor or missing
exact donor lemma SHALL return an error and leave the overlay unchanged. Both
operations SHALL remain usable after validation and compilation.

#### Scenario: Copy forms alongside an existing base

- **WHEN** the donor has the masculine name «Генка» and its paradigm, and the
  kit has a base that lacks that reading
- **THEN** after `CopyForms("Генка")`, `Covered("Генка", "Генки", "Генке")` is true

#### Scenario: Donor knows the spelling only as another lemma's form

- **WHEN** the requested lemma occurs in the donor only as an inflected form
  of a different lemma
- **THEN** copying returns an error and leaves the overlay unchanged

### Requirement: Validation against synthetic texts

`Kit.Validate(ctx, docs)` SHALL use the kit's analyzer and gazetteer to check
expected alias occurrences in synthetic documents. A fixture MAY select a
named kit profile. If none is selected, validation SHALL use the profile
at the empty key, or the zero profile when that key is absent. Each
expectation SHALL identify an entry by its index in `Kit.Entries()` and an
exact half-open byte range. A match SHALL have the expected entry's alias, type,
ref, canonical form, flags and attributes at that range. The report SHALL
identify every unmet expectation by document index, entry index and byte
range. Entries without an expectation in a document SHALL contribute no
failure. An unknown profile or invalid entry index SHALL return an error.
A range SHALL be non-empty, within the document and aligned to UTF-8 code
point boundaries.
Validation SHALL check gazetteer matches before NER rules, filtering and
resolution. It SHALL write no files.

#### Scenario: Synthetic text exercises oblique cases

- **WHEN** a kit has «Лёша» → «Алексей» and the relevant forms, and the document
  expects that entry at «Лёши», «Лёше» and «Лёшей»
- **THEN** all three expectations pass

#### Scenario: Missing match is reported at its range

- **WHEN** a document expects «Ёлка» → «Елена» at «Ёлки» and the analyzer
  produces no matching key for that occurrence
- **THEN** validation reports the unmet expectation at «Ёлки»

#### Scenario: Another entry with the same canonical form matches

- **WHEN** only a different entry with the expected canonical form matches
  the range, and a third alias has no expectations in the document
- **THEN** validation reports the unmet expectation and no failure for the
  third alias

### Requirement: Compiling the kit directory

`Kit.Compile(dir)` SHALL write `manifest.json`, `gazetteer.tsv`, and any
configured optional components, stored as `rules.yaml`, `profiles.yaml` and
`nesting.yaml`. Outside Dense mode it SHALL write `overlay.dat` only when
there are overlay readings. In Dense mode it SHALL write a standalone
`base.dat` from the base and overlay, including base-only and overlay-only
kits. A Dense kit with neither dictionary SHALL have no dictionary component.
Validation and compilation SHALL preserve the authoring state.

#### Scenario: Recompile after validation and additions

- **WHEN** a kit is validated and compiled, then another entry and form are
  added and the kit is recompiled
- **THEN** both generations of entries and forms are present on reload

#### Scenario: Compile a standalone dictionary

- **WHEN** Dense mode is enabled and one or both of base and overlay are present
- **THEN** the manifest lists `base.dat` with all contributed readings and no
  `overlay.dat`

### Requirement: Kit manifest

The manifest SHALL record the kit name, format version, content version, and
the filename and exact-byte SHA-256 checksum of each component. The content
version SHALL identify the kit name, format and component contents. For a
dictionary it SHALL exclude build metadata. For other components it SHALL
cover the exact bytes. Unchanged kit state SHALL produce the same content
version across compilations.

#### Scenario: Adding an entry changes the version

- **WHEN** an entry is added to a compiled kit and it is recompiled
- **THEN** the content version changes

#### Scenario: A different build timestamp preserves the version

- **WHEN** an unchanged kit with a dictionary is compiled twice and the
  dictionary build timestamps differ
- **THEN** the dictionary checksums differ, the content versions are equal
  and both outputs load successfully

### Requirement: Failed compilation preserves an existing kit

A failed `Kit.Compile(dir)` SHALL return an error and leave unrelated files
in the destination intact. The previously published kit SHALL remain loadable
if preparation fails or publication rolls back successfully. If rollback
fails, the error SHALL identify the backup directory.

#### Scenario: Dense dictionary cannot be built

- **WHEN** a failed Dense build targets an existing valid kit directory
- **THEN** loading that directory still returns the previous kit version

#### Scenario: Publication fails and rollback succeeds

- **WHEN** an update fails after replacing some components and rollback succeeds
- **THEN** loading the destination returns the previous kit version

#### Scenario: Rollback itself fails

- **WHEN** publication fails and a rollback filesystem operation also fails
- **THEN** compilation returns an error that identifies the backup directory

### Requirement: Dense extension of an overlay kit

When extending an overlay kit, `kit.New` SHALL honor `Config.Dense`.

#### Scenario: Promote overlay to standalone base

- **WHEN** an overlay kit is extended with Dense enabled and no external base
- **THEN** compilation publishes its readings in `base.dat`
