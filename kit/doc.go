// Package kit provides authoring and loading of classification kits —
// self-contained bundles of gazetteer entries, optional morphology overlays,
// and NER configuration (rules, profiles, nesting).
//
// A compiled kit is a directory containing:
//
//   - manifest.json — required; records kit name, format version, content
//     version, and SHA-256 checksums of every component.
//   - gazetteer.tsv — required; alias → (type, ref, canonical) records.
//   - overlay.dat — present when the overlay is non-empty (overlay mode).
//   - base.dat — present in Dense mode; a standalone dictionary combining
//     base and overlay readings. overlay.dat and base.dat are mutually
//     exclusive.
//   - rules.yaml — optional; rule book for the NER pipeline.
//   - profiles.yaml — optional; named analyzer profiles.
//   - nesting.yaml — optional; type nesting allowlist (type → [inner, …]).
//
// Authoring flow: create a kit with [New], fill morphology with
// [Kit.AddForms] / [Kit.CopyForms], add gazetteer entries with [Kit.Add],
// validate against synthetic texts with [Kit.Validate], then compile to a
// directory with [Kit.Compile].
//
// Loading flow: [Load] or [LoadFS] reads a compiled kit, verifies checksums,
// and exposes the gazetteer source, optional dictionary, rules, profiles,
// nesting, the verified manifest, and content version. [Kit.OpenPipeline] assembles a NER pipeline
// from the loaded kit and a host analyzer.
//
// User documentation: docs/en/scenarios.md.
package kit
