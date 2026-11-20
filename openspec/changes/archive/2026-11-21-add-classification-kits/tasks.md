## 1. Package and manifest

- [x] 1.1 Define Kit, Config, manifest, component and form types. Use separate authoring and loaded state behind the public Kit type. Include author-supplied rules, profiles and nesting. (2h)
- [x] 1.2 Implement canonical content version encoding and exact file checksums. Test stable dictionary content versions across saves with different build timestamps. (1.5h)

## 2. Authoring

- [x] 2.1 Implement AddForms and CopyForms with staged changes, explicit forms, and exact donor paradigms filtered by lemma. Build fresh dictionaries from pending triples. Test failed copies and repeated use after a build. (2h)
- [x] 2.2 Implement Covered over exact base and overlay readings, including a partial paradigm and a base with gaps that the overlay fills. (1h)
- [x] 2.3 Implement Add, Entries and deterministic TSV rendering. Test a successful round trip with attributes and rejection of unrepresentable entries. (1.5h)
- [x] 2.4 Extend loaded kits. Preserve inherited overlays without enumerating lemmas. Reuse Dense bases and reject a competing BasePath. Apply optional component overrides. (2h)
- [x] 2.5 Implement Compile for overlay, Dense and empty kits, with the manifest written after its listed files. Test unchanged recompilation, base-only and overlay-only Dense compilation, and a second generation after validation or compilation. (2h)

## 3. Validation

- [x] 3.1 Build a temporary analyzer with a kit-local implementation of lexicon.Dictionaries. Use the effective Dense base or the external base plus exact-only overlay. Test kind filtering, lookup normalization and base-only prediction. (2h)
- [x] 3.2 Validate fixture entry indices and ranges. Match and report by document, entry and byte range. Test oblique forms, a different entry with the same canonical form, multiword aliases, ё/е normalization, invalid fixtures and no expected occurrence. (2h)

## 4. Loading and attaching

- [x] 4.1 Implement LoadFS and Load. Check manifest format, component names, exact file checksums and derived content version. Decode all listed files. Reject invalid or missing listed data and ignore files outside the component list. (2h)
- [x] 4.2 Expose loaded accessors and test overlay Name/Kind with the real registry, Dense base attachment, gazetteer-only loading and disk/embedded equivalence. (2h)
- [x] 4.3 Implement OpenPipeline from an analyzer and uncompiled sources. Test host and kit sources, prebuilt-gazetteer rejection, kit source failure, default profiles and conflicts in rules, profile keys, analyzer profile names and nesting. (2h)

## 5. Merging NER results

- [x] 5.1 Coalesce equivalent spans and retain source positions for compatibility, stable ordering and fact remapping. Cover union, conflicting attributes, ambiguity and evidence. (2h)
- [x] 5.2 Resolve overlaps in score order. Preserve spans that coexisted in any input, support configured cross-result nesting, and carry forward alternatives. Test score ties, a three-span conflict and same-range nesting. (2h)
- [x] 5.3 Remap surviving fact arguments. Test empty and single-result passthrough, dropped and coalesced arguments, and version changes by input priority and nesting. (2h)

## 6. Examples, docs and verification

- [x] 6.1 Add a runnable names-kit example with explicit forms and fixture expectations. Show compile, reload, registry attachment and pipeline assembly. (1.5h)
- [x] 6.2 Update CHANGELOG, README, scenarios and library docs in EN and RU. Explain Dense attachment, content versions, and recomputing stored spans when first adopting multi-kit merge. (1.5h)
- [x] 6.3 Run go build ./..., go vet ./..., gofmt -l ., go test ./... -count=1, go test -race ./... -count=1 and openspec validate add-classification-kits --strict. Exercise FuzzExtractOffsets using the repository's documented command. (1h)
