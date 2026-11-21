## ADDED Requirements

### Requirement: Failed compilation preserves an existing kit

A failed `Kit.Compile(dir)` SHALL return an error and leave unrelated files
in the destination intact. The previously published kit SHALL remain loadable
if preparation fails or publication rolls back successfully. If rollback
fails, the error SHALL identify the backup directory.

#### Scenario: Dense dictionary cannot be built

- **WHEN** a failed Dense build targets an existing valid kit directory
- **THEN** loading that directory still returns the previous kit version

#### Scenario: Publication fails and rollback succeeds

- **WHEN** an update fails after replacing some components and rollback succeeds
- **THEN** loading the destination returns the previous kit version

#### Scenario: Rollback itself fails

- **WHEN** publication fails and a rollback filesystem operation also fails
- **THEN** compilation returns an error that identifies the backup directory

### Requirement: Dense extension of an overlay kit

When extending an overlay kit, `kit.New` SHALL honor `Config.Dense`.

#### Scenario: Promote overlay to standalone base

- **WHEN** an overlay kit is extended with Dense enabled and no external base
- **THEN** compilation publishes its readings in `base.dat`
