Each checkbox is one work unit of at most two hours. Split any overrunning item before starting it. Gates are cumulative. Run private replay through a local host adapter; commit only synthetic fixtures and aggregate reports without names or record IDs. If a pinned input is missing, record the affected gate as pending. The 158 documents are a regression corpus, not independent gold.

Stages 1–3 replay and limitations: [local verification](replay.md). The search and role checks use a temporary host adapter, not an installed Genodex migration.

## 1. Freeze the reference and event envelope

- [x] 1.1 Use the agreed Compile, Extract, Version and WithTokenProfile signatures from design.md. Compile a host example with fs.FS and verify the dependency graph and Go version.
- [x] 1.2 Build a synthetic fixture mirroring example.yaml, including two repeated fields, identical text on opposite sides and invalid source slices.
- [x] 1.3 Define request validation, local references and full-citation versus field segmentation.
- [x] 1.4 Adapt current NER spans and facts to per-field coordinates; test duplicate labels and a name-only child.
- [x] 1.5 Pin private inputs (158 in citation ID order from 1: 92 births, 17 marriages, 49 deaths), dictionary snapshots, adapters, variants and hashes. Distinguish the raw v0.5.0 pass from the later YAML fixes and Python role layer. Reconcile label aliases before comparing counts.
- [x] 1.6 Gate: reject duplicate IDs and invalid references; require exact UTF-8 and rune slices for every span. Replay the reference with 92 single-name children retained as mentions. Verify all IDs remain local and no source text enters public reports.

## 2. Contextual candidates and name boundaries

- [x] 2.1 Export competing readings with their parts and source evidence. Explain a morphology reading blocked before candidate creation.
- [x] 2.2 Implement opt-in grouping boundaries by field. Test an intact historical surname construction elsewhere.
- [x] 2.3 Add the morphology-based repair after a kin marker and the two independent witness selectors (status and conjunction within a headed section).
- [x] 2.4 Add side candidates for competing place and person readings; preserve initial geographic output.
- [x] 2.5 Gate: reproduce 58 → 60 → 61 kin_pair matches. Only #94, #120 and #136 change person boundaries under the kin fix. In #94 the citation ranges are [68,84) and [89,104). Add exactly two bride-side witnesses (#95, #107); keep all 302 settlement coordinates. Check #103 separately; #105 contains only two groom-side witnesses. Reject broad relabelling that lost 23 places. Verify #95 and #107 independently of the unconfirmed automatic hints.

## 3. Source-preserving metric profile

- [x] 3.1 Compile v1 delimiters, required context, suffix shape and prefix lists; reject unknown keys and unsafe empty definitions. Keep compiled data in textnorm and decoding outside it.
- [x] 3.2 Implement marked readings with outer evidence and inner uncertainty. Test graphemes, paragraph boundaries and literal questions.
- [x] 3.3 Implement controlled prefix splitting and trace the original raw ranges. Test unlisted mixed case and too-short suffixes.
- [x] 3.4 Port the seven-case YAML checks. Recover four witnesses in #103, the parents in #5 and female witnesses in #79 and #85. Keep #82 as possible_mother until reviewed. Preserve original spelling and do not fabricate witnesses in #105.
- [x] 3.5 Gate: freeze the pre-profile adapter (643 roles, 397 suggested matches, 23 confirmed matches). Replay off / marks / split / both: 643 / 642 / 644 / 643 roles. In #32 replace two godfather ranges [27,32), [35,41) with [26,41); retain uncertain name [27,32). Add godmother [60,80) in #44 and retire its glued_review issue. Compare all other 156 records by type, field, role and both offsets. Only the #32 automatic hit may disappear (396 remain). Keep 23 of 25 confirmed matches, all 302 places, 61 kin pairs and 80 named age bindings. Guard #5, #6 and #102 against the broad mark regression.
- [x] 3.6 Gate: add square brackets and another prefix via YAML alone on synthetic inputs. Verify changed fixtures with one binary, unchanged replay output on the snapshot, and exact original slices with both Go fuzz targets.

- [x] 3.7 Gate: use a consistent local SQLite backup with 158 records, matching dictionaries and a current nonempty Genodex index. Attach the unchanged search analyzer. In one binary exercise disabled → marks → marks plus split → marks through record.Compile and Extract. Assert the fused sample gives 1/1/2/1 terms, Analyzer and NER fingerprints change and return to their prior values, and stale record proposals fail verification.
- [x] 3.8 Gate: call the host startup ensureSearchIndex for every variant. Require zero full-build entries, unchanged persisted search rules and dictionary versions, ModeIndex terms and query results. Supply a deliberately different search rules version to searchIndexStale and require a rebuild reason. Test stale sources, failed activation and rollback. Use no primary database writes.

## 4. Record rules and assignments

- [x] 4.1 Compile selectors, typed declarations, variable binding and phase ordering. Add negative tests for unknown operators, wrong signatures and cycles.
- [x] 4.2 Implement explicit scope and unique selection, preserving repeated support for the same participant.
- [x] 4.3 Implement accepted and rejected role precedence, exclusive alternatives, unresolved observations and bounded execution.
- [x] 4.4 Support local unnamed entities and pronoun links. Test one antecedent, two candidates, a semicolon and two witness sides.
- [x] 4.5 Test widowhood, spouse status, daughter designation, shared religion, negation and reading doubt on synthetic phrases. Require separate proof for attributing status to an implied relative.
- [x] 4.6 Gate: replace the external role layer in a shadow run. Diff every role against stage 3; require no unreviewed changes and no lost confirmed matches. Include #32 and #44. Check all 17 brides and 17 grooms and 49 death fields using independent role review. Treat the 31 earlier parent/child disagreements as review cases. Preserve #110, #126 and #140 as unnamed subjects where supported, never bind child age to the father.

## 5. Values and derivation

- [x] 5.1 Implement unit lexicons, rational fractions, compounds and invalid-input diagnostics. Add synthetic joined and spaced examples and a bare number without a field default.
- [x] 5.2 Implement source-calendar arithmetic and end-of-month tests, including 1900 in both calendars and forward verification of completed-unit intervals.
- [x] 5.3 Connect subjects, event dates and age observations. Cover both spouses in one event and partial or conflicting dates.
- [x] 5.4 Gate: parse 83/83 age fields (49 death, 34 marriage), including 3 mixed fractional months and 2 compound groom ages. Preserve all 80 named bindings or document owner-reviewed corrections. Keep the remaining three observations even if no participant is resolved. No fabricated exact birth date. Check the Julian interval in example.yaml and missing/ambiguous mutations.

## 6. Versioned bundle and host handoff

- [x] 6.1 Validate sidecar hashes and immutable snapshot compatibility. Test invalid activation and concurrent requests with the race detector.
- [x] 6.2 Implement dependency closure for focused requests and verify full-run equivalence after corrections, removal and a second candidate.
- [x] 6.3 Gate: add a new status and a new fact signature by YAML with the same executable. Reject broken bundles while the old one still runs. Demonstrate host display of unknown kinds without persistence using a fake.
- [x] 6.4 Measure matched baseline and new runs (build time, ns/op, bytes/op, allocations, hypothesis counts). Publish differences and review outliers. Keep independent evaluation separate from the tuned replay.
- [x] 6.5 Prepare English and Russian scenario and library updates, README, example, godoc and Unreleased entry. Document version bumps and rollback. Verify CLI documentation if affected.
- [x] 6.6 Gate: compare all 158 outputs with the stage-specific allowlists, record any outstanding host checks, and obtain review before archival. Keep integration and private replay reports outside the public repository.
- [x] 6.7 Run go build ./..., go vet ./..., gofmt -l . (empty), go test ./... -count=1, go test -race ./... -count=1 and openspec validate add-record-extraction --strict.

Gate 4.6 passed after a text-first reading, separate from the extractor and
the host's role labels. The shadow comparison accounted for every stage-three
assignment, using the reconstructed adapter on the pinned input. The reviewed
differences cover full and trimmed name bounds, child readings, parental
links and sponsor refinements. Existing confirmed decisions survive; a new
dictionary disagreement is surfaced for editorial review. The case-by-case
ledger is private. See replay.md for the protocol.

Gate 6.6 passed after the final review findings were fixed and retested.
The host compared all 158 results with the stage-specific allowances. The
private ledger covers evidence, references, fact identity, source revisions,
host decisions, failed activation, rollback and search isolation. The host
also tested decision edits and rejected fragments on synthetic data. Corpus
coverage ends at read-only extraction. Release pinning, default service
activation and proposal persistence are separate host work. No archival or
release is performed by this gate.
