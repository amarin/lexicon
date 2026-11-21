## MODIFIED Requirements

### Requirement: Resolving conflicts between finished results

After equivalent spans are combined, `MergeResults` SHALL consider spans by
descending score, using the earlier input result and then the earlier span
position of the highest-scoring occurrence to break ties. A span SHALL be
kept if it is compatible with every previously kept span. Two spans that
coexisted in any input SHALL be compatible. Otherwise disjoint spans SHALL
be compatible, and proper containment (including one shared boundary) SHALL be compatible only if
`MergeConfig.Nesting` allows the inner type under the outer type. A retained
inner span in such a pair SHALL gain `Nested`. Other overlapping spans SHALL
compete, including unlike types with equal ranges.

A losing span SHALL become an alternative of the highest-priority conflicting
survivor if their ranges are equal. Input alternatives of surviving spans SHALL
be preserved. Alternatives whose type survived at that range SHALL be omitted.
Multiple alternatives of the same type SHALL be combined using the same refs,
normal forms, attributes, evidence and score rules as equivalent spans.
Alternatives SHALL be sorted by descending score, then by type. A surviving
span SHALL gain `Ambiguous` when an alternative ties its own score.

#### Scenario: Lower-scoring type becomes an alternative

- **WHEN** two pipelines propose different types for «Иван» at scores 0.9 and 0.5
- **THEN** the 0.9 span survives with the 0.5 alternative, which alone does
  not set `Ambiguous`

#### Scenario: Earlier result wins a type tie

- **WHEN** two pipelines propose different types at the same range and score
- **THEN** the earlier input's span survives and gains `Ambiguous`

#### Scenario: Same-range parts coexist with an unrelated span

- **WHEN** one input contains a same-range `person` and its nested `surname`
  and another input contributes a disjoint span
- **THEN** all three spans survive and the `person` precedes its part

#### Scenario: Each new span must fit the retained set

- **WHEN** A overlaps B, B overlaps C, A and C are disjoint and scores are
  A > B > C
- **THEN** A and C survive and B is dropped

#### Scenario: Configured nesting permits cross-result containment

- **WHEN** one result has an outer `person`, another has a strictly contained
  `given_name`, and the config permits the pair
- **THEN** both survive and the `given_name` carries `Nested`

#### Scenario: Nested span shares a boundary

- **WHEN** two results contain a permitted nested pair sharing a start or end
  offset
- **THEN** both spans survive and the inner span carries `Nested`

### Requirement: Merged result version

For multiple inputs, `Result.Version` SHALL be derived from the merge
algorithm version, input versions in order with repetitions, and the
effective nesting allowlist. Equivalent nesting maps SHALL yield the same
version. Merging SHALL leave the versions of pipeline extraction unchanged.

#### Scenario: Configuration and priority affect the version

- **WHEN** the same distinct-version inputs are swapped, or the effective
  nesting allowlist is changed
- **THEN** the merged version changes

#### Scenario: Non-UTF-8 type bytes affect the version

- **WHEN** the same inputs are merged with allowlists that differ only by
  the distinct non-UTF-8 bytes of an allowed type
- **THEN** the versions differ
