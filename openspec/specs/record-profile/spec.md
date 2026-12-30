# record-profile Specification

## Purpose
Interpret editorial readings and fused words while retaining verbatim source text.

## Requirements

### Requirement: Optional editorial profile

An explicitly configured profile SHALL recognise listed delimiters only in licensed contexts and preserve the original ranges of the marked word and enclosing mention.

#### Scenario: A doubtful name continues

- **WHEN** a marked name follows a configured status and precedes a qualifying second part
- **THEN** a single person includes both delimiters and the inner reading is flagged as uncertain; ordinary sentence questions remain boundaries.

### Requirement: Controlled word splitting

A configured prefix SHALL split only at an allowed case transition with a suffix meeting the configured minimum length. Raw slices MUST match both coordinate systems.

#### Scenario: New prefix

- **WHEN** a new prefix is loaded from YAML with the same executable
- **THEN** the eligible fused form produces two contiguous tokens while an unlisted transition, lowercase suffix and insufficient suffix stay intact.

### Requirement: Default compatibility

Disabling the profile SHALL preserve default tokenization, original ranges and sentence boundaries.

#### Scenario: Unrelated parenthesis

- **WHEN** a place is in parentheses without the configured personal context
- **THEN** no editorial name is introduced or joined to the following person.

### Requirement: Isolated analyzer and search compatibility

Analyzer.WithTokenProfile SHALL return an independent analyzer view; nil SHALL select default behaviour. record.Compile SHALL use the same effective token profile for its gazetteer and NER. Enabling or replacing only the record profile MUST leave the host's default analyzer version, indexed terms, query behaviour and existing search index unchanged.

#### Scenario: Profile round trip

- **WHEN** a host with an up-to-date search index switches from marks only to marks plus splitting and back using one executable
- **THEN** a qualified fused word yields one, two and one record terms respectively; the default analyzer keeps its original version and term sequence and no search rebuild is requested

#### Scenario: Real search drift

- **WHEN** the default index rules version differs from the persisted version
- **THEN** the host still detects a stale index even with a separate record profile
