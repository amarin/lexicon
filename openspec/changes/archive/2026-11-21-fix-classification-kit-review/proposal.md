## Why

Review of the unreleased classification kits found publication failures,
lost rules, inconsistent morphology checks, and merge regressions.

## What Changes

- Preserve the previous kit when preparation fails or publication rolls
  back successfully, and retain every rule set.
- Validate loaded rules and profile configuration at the relevant boundaries.
- Correct cross-result nesting, span ordering and version encoding.

## Capabilities

### Modified Capabilities

- `kit-build`: preserve a published kit on failure and honor Dense extension.
- `kit-load`: document filesystem coordination and equivalent profiles.
- `ner-merge`: clarify containment and keep merge version inputs lossless.

## Impact

The changes affect the unreleased kit and merge APIs. The existing
extractor version stays unchanged. Builds using the earlier merge version
must re-extract stored merged results when adopting the corrected version.

## Non-goals

Toponym forms and existing single-pipeline extraction behavior.
