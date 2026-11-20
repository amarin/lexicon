package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// Format is the current kit directory format version.
const Format = 1

// Manifest records the kit name, format version, content version, and the
// filename and exact-byte SHA-256 checksum of each component.
//
// The manifest is not itself a component — it is not listed in Components
// and is not included in the content version computation.
type Manifest struct {
	// Name is the kit name.
	Name string `json:"name"`
	// Format is the directory format version (currently 1).
	Format int `json:"format"`
	// ContentVersion identifies the kit name, format and component contents
	// (see computeContentVersion).
	ContentVersion string `json:"content_version"`
	// Components lists every kit component with its filename and checksum.
	Components []Component `json:"components"`
}

// Component is one file in a compiled kit directory.
type Component struct {
	// File is the filename within the kit directory (e.g. "gazetteer.tsv").
	File string `json:"file"`
	// Checksum is the hex-encoded SHA-256 of the file's exact bytes, used
	// for integrity verification at load time.
	Checksum string `json:"sha256"`
}

// digest is a component filename with the digest used for the content
// version: the raw file SHA-256 for text components and the stable
// Dictionary.ContentHash() for dictionary components, which excludes GMOR
// build metadata (SaveTo stamps a fresh build time on every save, so the
// raw bytes of a dictionary change on every compilation of identical
// content).
type digest struct {
	File   string
	Digest string
}

// MarshalJSON produces deterministic JSON: Components are sorted by File
// before encoding.
func (m Manifest) MarshalJSON() ([]byte, error) {
	sorted := make([]Component, len(m.Components))
	copy(sorted, m.Components)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].File < sorted[j].File
	})

	type alias Manifest
	return json.Marshal(struct {
		alias
		Components []Component `json:"components"`
	}{
		alias:      alias(m),
		Components: sorted,
	})
}

// UnmarshalJSON decodes a manifest into m.
func (m *Manifest) UnmarshalJSON(data []byte) error {
	type alias Manifest
	var aux struct {
		alias
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return fmt.Errorf("kit: manifest: %w", err)
	}
	*m = Manifest(aux.alias)
	return nil
}

// computeContentVersion derives the content version from the kit name,
// format and the per-component digests.
//
// The canonical encoding is a JSON tuple of the format, the kit name and
// the digests sorted by filename:
//
//	[format, name, [["file", "digest"], ...]]
//
// hashed with SHA-256. The result is returned as a hex string prefixed
// with "sha256:".
func computeContentVersion(name string, format int, digests []digest) string {
	sorted := make([]digest, len(digests))
	copy(sorted, digests)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].File < sorted[j].File
	})

	enc, err := json.Marshal(struct {
		Format  int
		Name    string
		Digests []digest
	}{format, name, sorted})
	if err != nil {
		// The struct contains only strings and an int; encoding cannot fail.
		panic(err)
	}

	sum := sha256.Sum256(enc)
	return "sha256:" + hex.EncodeToString(sum[:])
}
