# ner-merge Specification

## Purpose
Combine finished extraction results from several pipelines run over the same
document, preserving surviving spans and their facts across classification kits.

Audience: engineering-only

## Requirements

### Requirement: Merging finished results

`ner.MergeResults(results []Result, cfg MergeConfig)` SHALL combine finished
results. Callers MUST supply results extracted from the same document text.
The function SHALL preserve each surviving span's byte and rune offsets,
surface and type. It SHALL return an empty result for no inputs and preserve
the entire result, including its version, for one input. With multiple inputs,
it SHALL order spans by ascending start offset, then descending length.
For surviving spans at an identical range, it SHALL first emit members of
the earliest input containing at least two of them, in that input's order.
It SHALL then emit any remaining members by their first input and span
positions.

#### Scenario: Single result preserves same-range nesting

- **WHEN** the only input contains a labelled `person` and a nested `surname`
  at the same range, with facts referring to them
- **THEN** both spans, their order, the fact indices and the version are unchanged

#### Scenario: Disjoint spans merge

- **WHEN** two pipelines return spans on disjoint ranges
- **THEN** the merged result contains both spans in document order

### Requirement: Combining equivalent spans

Spans with the same byte range and type SHALL become one span. Its refs and
normal forms SHALL be sorted distinct unions, attributes with conflicting
values SHALL be omitted, and its score SHALL be the highest input score.
It SHALL carry the union of input flags and SHALL gain `Ambiguous` when its
merged refs or normal forms contain multiple values. Distinct evidence
entries SHALL be preserved in input order.

#### Scenario: Separate refs become ambiguous

- **WHEN** two pipelines return the same range and type with distinct refs
  and neither marks it ambiguous
- **THEN** the merged span has both refs and carries `Ambiguous`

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

### Requirement: Fact reindexing

`MergeResults` SHALL carry over facts in input result and fact order when
each argument maps to a surviving span of the same type and range. It SHALL
replace each argument index with its position in the merged output. A fact
whose argument was dropped or survives only as an alternative SHALL be omitted.

#### Scenario: Fact follows a coalesced span

- **WHEN** a fact refers to a span that coalesces with an equivalent span
- **THEN** the fact refers to the index of the combined span

#### Scenario: Fact with a dropped span is omitted

- **WHEN** a fact refers to a span that loses conflict resolution
- **THEN** the merged result omits the fact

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
