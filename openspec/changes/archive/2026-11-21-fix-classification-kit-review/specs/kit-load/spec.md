## ADDED Requirements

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
