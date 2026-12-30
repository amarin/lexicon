# record-values Specification

## Purpose
Read exact quantities and derive event-relative date estimates with explicit assumptions.

## Requirements

### Requirement: Duration grammar

A duration parser SHALL preserve the source, ordered units and rational values. It SHALL support spaced and joined forms, terminal fractions and field-specific defaults.

#### Scenario: Mixed fraction

- **WHEN** the input denotes one and a half weeks
- **THEN** the value is three halves of a week, with no silent rounding to days.

### Requirement: Invalid or unbound age

The engine SHALL reject repeated units, zero denominators and trailing garbage as value issues. A valid quantity without a unique eligible subject SHALL remain inspectable.

#### Scenario: Age with no subject

- **WHEN** no participant satisfies the selector
- **THEN** the age observation has a missing issue and no birth estimate.

### Requirement: Calendar inference

Calendar derivation SHALL retain the input calendar, dependency IDs and policy. It SHALL distinguish estimates from recorded birth dates and handle incomplete dates or unsupported fractions explicitly.

#### Scenario: Completed weeks

- **WHEN** a death dated 1896-03-20 Julian gives two completed weeks
- **THEN** the inclusive birth interval is 1896-02-29 through 1896-03-06 Julian and the approximate date is 1896-03-06.

### Requirement: Calendar boundaries

Calendar arithmetic SHALL apply the source leap rule and validate completed-unit bounds by forward addition.

#### Scenario: Century leap

- **WHEN** one day is subtracted from March 1 in 1900
- **THEN** the estimate is February 29 Julian and February 28 Gregorian respectively.
