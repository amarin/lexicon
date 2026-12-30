# record-bundle Specification

## Purpose
Compile, validate and activate repeatable record profiles over existing NER kits.

## Requirements

### Requirement: Declarative extension

A bundle SHALL allow new typed fact declarations, lexicons and compositions of registered operations without recompiling the host. Existing standalone kits SHALL remain loadable.

#### Scenario: New kind

- **WHEN** the host loads an additional declared status rule with a supported argument signature
- **THEN** the same binary emits the new kind with its label, rule and evidence.

### Requirement: Validation and isolation

Compilation SHALL reject unsupported versions, unknown operations, cycles, unbound variables and mismatched types with a source path. Each request SHALL use one coherent engine snapshot.

#### Scenario: Failed replacement

- **WHEN** an invalid bundle is offered during extraction
- **THEN** the previous engine remains usable and no request mixes old and new artifacts.

### Requirement: Bounded deterministic evaluation

Results SHALL expose versions of request context, rules, profile, engine and dictionaries. Exceeding an explicit alternative budget SHALL return limit_exceeded with no arbitrary winner.

#### Scenario: Candidate limit

- **WHEN** a rule produces more choices than its configured budget
- **THEN** the unresolved observation remains available and derived facts requiring that choice are withheld.

### Requirement: Scoped invalidation

Version.Analyzer SHALL fingerprint the effective analysis profile. Version.NER SHALL depend on it and NER inputs. Version.Rules SHALL identify cross-field semantics independently of the source revision.

#### Scenario: Rules alone change

- **WHEN** only a role selector changes
- **THEN** Rules changes while Analyzer and NER remain reusable for unchanged documents

#### Scenario: Record tokenization changes

- **WHEN** a split prefix changes the effective record profile
- **THEN** Analyzer and NER change, and the previous record gazetteer, spans and dependent facts cannot be published as fresh under the new version
