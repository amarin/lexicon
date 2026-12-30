# Stage 1–3 replay

Private regression gate, Genodex 1ced5818 in an isolated worktree with a consistent SQLite backup. Input order is citation ID, one-based. The private manifest pins database, morphology file, NER variants, Go adapter and Python role layer by SHA-256. No private source text or identifiers are needed by public tests.

The historical raw experiment used lexicon v0.5.0. This run used the local record branch via a temporary module replacement. Each variant used record.Compile and Engine.Extract with host NER books, field tags, dictionary sources, profile map and optional citation ranges. The adapter verifies field and citation UTF-8 byte and rune slices. It projects mentions, facts and extra witness candidates into the frozen Python role reader. Confirmed and suggested correspond to the earlier confirmed and suggested counts respectively. This is not a native role compiler.

| Pass | Roles | Confirmed / 25 | Automatic / 512 | Named age assignments / 83 |
|---|---:|---:|---:|---:|
| Host without record repairs | 636 | 23 | 397 | 80 |
| YAML repairs + witness alternatives, profile off | 643 | 23 | 397 | 80 |
| Mark handling only | 642 | 23 | 396 | 80 |
| Prefix splitting only | 644 | 23 | 397 | 80 |
| Both | 643 | 23 | 396 | 80 |
| Extended YAML, same binary | 643 | 23 | 396 | 80 |

158 events: 92 births, 17 marriages, 49 deaths. All 92 child fields retained an in-field given name or person. The kin variants before the other repairs reproduced 58, 60 and 61 pairs, with the three expected person boundary changes. #94 yielded [68,84) and [89,104). On the two competing-place cases an independent syntax check located the estate or coordinated pair in the bride-side witness list. Both suggestions remain hypotheses. A third pair came from the separate two-patronymic rule. All 302 settlement ranges survived. The two remaining-name lists in #105 describe the groom side only. All seven role cases in stage 3 were checked, including the unresolved mother suggestion.

The two scoped profile operations changed only #32 and #44. The marks variant combines the two fragments into [26,41) and leaves the uncertain name [27,32). The split variant gives [60,80). All other role coordinates stayed fixed. The extended profile yielded identical replay files. These comparisons concern ranges and labels; normal forms, scores and generalization to other collections are not independently assessed.

Genodex startup integration test: 1/1/2/1 terms under disabled / marks / both / marks. Same base analyzer, same persisted index metadata and exact search candidate list (567 hits). No entry into the rebuild logger. A simulated host-side version mismatch returned stale. A host test wrapper compared record versions for read preparation, retained the earlier engine after invalid YAML and rolled back. This exercises the snapshot contract without writing proposals to the database.

Always rerun with the original host and private snapshot before adoption. The following sections cover the native role and calendar pipeline. No application deployment or library release is implied by these gates.

## Stage 4–5 Go replay

The private copy differed in checksum from the archived snapshot. Both arms
used the same 158 rows ordered by citation ID. The earlier adapter left
aggregates only. A Go reconstruction from its rules and prior NER reproduced
643 names and 23 confirmed / 396 suggested matches. No stored hints entered
the rule context. The native run retained these matches and added three
unnamed subjects (#110, #126, #140). #32 and #44 kept their boundaries.
Six longer ranges include a second name component (#93 groom father,
#95/#102/#107 bride, #143/#153 deceased father). Retain competing place
readings for review. The uncertain mother remains unresolved.

Of 486 proposed links, 483 have both prior role endpoints, 468 also match
both ranges. The other three involve unnamed children. There was no saved
edge graph. Field checks covered 34 spouses and 49 deceased, including 31
death hints before a kin marker. No named subject preceded that marker.
This is a structural check. A subsequent text-first adjudication is described below.

All 83 estimates (80 named) matched a separate reference calculation over
the sample, including two compound durations and three fractional months.
#121 spans Julian 1896-02-29 through 1896-03-06. #145 yields an approximate
1896-07-24 through 1896-07-25. Original per-row estimates were unavailable.

## Stage 4.6 review protocol

Read the subject graphs from the original transcription first. Freeze
participants and boundaries before consulting NER, proposed bindings or host
labels. Reconcile annotated readings separately from identity. Require that
each typed age and its estimate share the independently selected participant.
Compare every reference role in field-local Unicode offsets and recheck all
confirmed positions with and without the host context. A generic role can
become more specific only inside the same mention. Preserve contradicting
confirmed assignments and return an issue for editorial resolution.

The review passed on the pinned shadow corpus. It covers the transcription,
not an independent reading of manuscript images. Host annotations come from the snapshot. The reference
adapter was reconstructed from preserved stage artifacts.
The private report records the full diff and its allowlist, including changes
to name bounds, supplemental readings and relation endpoints. Host acceptance
and review before archiving remain separate.
