## Correctness

- [x] Stage and verify publication, preserve prior files, and round-trip rule sets.
- [x] Correct and test kit configuration, validation and manifest access.
- [x] Correct and test merge ordering, nesting, evidence and version encoding.
- [x] Benchmark disjoint spans and verify with build, vet, gofmt, ordinary
  and race tests and strict OpenSpec validation.

## Repeat review

- [x] Allow a filesystem read callback to publish without deadlocking.
- [x] Hash raw nesting type bytes and accept semantically equivalent profiles.
- [x] Strengthen rules, TSV, Dense, and morphology coverage regressions.
- [x] Document process boundaries and run standard and race tests.
