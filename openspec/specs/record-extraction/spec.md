# record-extraction Specification

## Purpose
Extract grounded observations and facts from the separate fields of one event.

## Requirements

### Requirement: Source identity

The engine SHALL require one event, unique field instance IDs, kinds, original text and revisions. It SHALL preserve repeated sections and reject invalid references or coordinates.

#### Scenario: Repeated values

- **WHEN** two fields contain identical names on different witness sides
- **THEN** each mention refers to its own field and section, with half-open byte and Unicode scalar offsets on original grapheme boundaries.

### Requirement: Context and scope

Rules SHALL accept host-supplied entities, role decisions and values, restrict references to the declared scope and count distinct entities. Confirmed assignments take precedence over suggestions; rejected bindings SHALL stay rejected for the same source revision.

#### Scenario: Pronoun with two possible antecedents

- **WHEN** two eligible participants remain in the allowed clause
- **THEN** the result reports ambiguous with both assignments and emits no unconditional relationship.

### Requirement: Conflict handling

The engine SHALL preserve alternative joint assignments, honour explicit scope changes and report conflicts without mixing exclusive branches.

#### Scenario: Two confirmed subjects

- **WHEN** two different confirmed entities occupy a singleton role
- **THEN** the result reports conflict and no dependent conclusion.

### Requirement: Local participants

The engine SHALL distinguish mention, event role, local participant and host identity. It SHALL support an unnamed participant with a grounded role.

#### Scenario: Unclear child name

- **WHEN** a named parent precedes a child marker in the death field and the child name is unreadable
- **THEN** the duration can refer to the local deceased child identified by the marker; the parent receives no such age and the name remains unresolved.

### Requirement: Competing interpretations

The engine SHALL expose nested name parts, same-range readings and competing groupings with rule evidence. It SHALL allow contextual boundaries before name assembly and additional candidates without deleting existing places.

#### Scenario: Witness and settlement

- **WHEN** a surname reading is licensed by morphology after an existing witness and conjunction in the same section
- **THEN** the expanded witness candidate and original settlement are both available with distinct evidence and no forced identity.

### Requirement: Evidence and open types

Results SHALL expose mentions, entities, observations, facts and issues. Each fact SHALL carry a declared kind, typed arguments, rule ID, explicit or inferred basis, source evidence and dependencies. Negation, uncertainty and identity ambiguity SHALL remain separate.

#### Scenario: Unnamed relative

- **WHEN** a phrase describes a spouse by occupation without naming the spouse
- **THEN** the occupation belongs to a distinct local spouse with the supporting phrase; equal occupations alone never merge entities.

### Requirement: Focused extraction

Focused extraction SHALL evaluate transitive dependencies and return the same target facts, issues and evidence as a full run, including cardinality dependencies.

#### Scenario: An additional subject appears

- **WHEN** a second eligible subject is introduced outside the requested age field
- **THEN** the old binding and derived estimate disappear and the duration survives as an ambiguous observation.

### Requirement: Additive Go entry points

The record package SHALL expose Compile(ctx context.Context, cfg Config) (*Engine, error), (*Engine).Extract(ctx context.Context, req Request) (Result, error) and (*Engine).Version() Version. Config SHALL accept Bundle fs.FS, Analyzer *lexicon.Analyzer and Sources []gazetteer.Source. Request SHALL expose Record, Fields, Citation, Known and Focus. Result SHALL expose Mentions, Entities, Roles, Observations, Facts, Issues and Version.

#### Scenario: Nonblocking snapshot check

- **WHEN** a replacement is being prepared and a caller reads Version on the current engine
- **THEN** it returns the loaded Analyzer, NER and Rules version strings without I/O or waiting for the replacement; the next activated engine exposes the new snapshot

### Requirement: Reading-based list roles

A list class MAY restrict its role by a nested part type and a set of required
attributes. When configured, the matcher SHALL require a unique resolved
part in that participant's field and range. It SHALL retain the full name
and the supporting part as evidence. Earlier matching classes take priority.
Absence of the attribute SHALL leave the fallback available.

#### Scenario: Another sponsor without a repeated title

- **WHEN** a single given name in the second name carries the configured attribute and no prior class applies
- **THEN** the proposal is refined without changing the boundary or the sponsor relationship

#### Scenario: A host has already assigned the other class

- **WHEN** a confirmed assignment in the same list references exactly this reading and conflicts with a nested attribute class
- **THEN** extraction keeps the decision, reports role_disagreement and emits no competing proposal for that reading
