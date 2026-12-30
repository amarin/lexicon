## Why

A single NER result can identify names but cannot bind a separate age column to the correct participant or explain why an earlier name belongs to a parent. Trials on 158 metric records exposed both failures and showed that contextual rules can preserve competing readings.

## What Changes

- Add an opt-in record engine over existing NER results. Accept typed, repeated fields and known context, and return local participants, evidence, observations, typed facts and unresolved choices.
- Compile declarative field, role and derivation rules with an existing kit. Allow a host to replace a validated bundle without rebuilding Go.
- Provide source-preserving editorial marks and word splits, contextual name boundaries, competing readings and calendar-aware durations.
- Ship synthetic fixtures and a private host replay protocol with separate acceptance gates. Existing plain extraction remains available.

## Capabilities

### New Capabilities

- `record-extraction`: event scope, evidence, roles, alternatives and focused evaluation.
- `record-profile`: opt-in editorial marks and joined words with original coordinates.
- `record-values`: durations and calendar estimates.
- `record-bundle`: versioned YAML compilation, activation and replay.

### Modified Capabilities

None. The record bundle wraps existing kit artifacts and keeps their format and validation intact.

## Non-goals

No database lookup, identity resolution against a family tree, permission checks, writes, automatic acceptance, arbitrary scripts, HTTP service, or cross-event reasoning. The host supplies domain conventions and owns review. Raw personal records stay with the host.

## Impact

Add record.Compile, Engine.Extract, Engine.Version and Analyzer.WithTokenProfile. Keep YAML outside textnorm. A record-only profile changes record analysis and dependent extraction versions. It preserves the default search analyzer version, terms and index. No global analyzerVersion or ner.extractorVersion bump solely for this opt-in path. Shared term changes still require ⚠ reindex; shared span changes require ⚠ re-extract. Existing orthography tables stay unchanged. This proposal changes no runtime behaviour.
