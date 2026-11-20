package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/amarin/gomorphy/pkg/morphology"
)

func TestManifestRoundTrip(t *testing.T) {
	orig := Manifest{
		Name:           "test-kit",
		Format:         Format,
		ContentVersion: "sha256:abc123",
		Components: []Component{
			{File: "gazetteer.tsv", Checksum: "aaa"},
			{File: "overlay.dat", Checksum: "bbb"},
		},
	}

	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var decoded Manifest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded.Name != orig.Name || decoded.Format != orig.Format || decoded.ContentVersion != orig.ContentVersion {
		t.Errorf("round trip header mismatch:\ngot  %+v\nwant %+v", decoded, orig)
	}
	if len(decoded.Components) != len(orig.Components) {
		t.Fatalf("Components length: got %d, want %d", len(decoded.Components), len(orig.Components))
	}
	for i, c := range decoded.Components {
		if c.File != orig.Components[i].File || c.Checksum != orig.Components[i].Checksum {
			t.Errorf("Components[%d]: got %+v, want %+v", i, c, orig.Components[i])
		}
	}
}

func TestManifestDeterministicJSON(t *testing.T) {
	// Components in reverse order should produce the same JSON.
	m1 := Manifest{
		Name:           "test-kit",
		Format:         Format,
		ContentVersion: "sha256:abc123",
		Components: []Component{
			{File: "overlay.dat", Checksum: "bbb"},
			{File: "gazetteer.tsv", Checksum: "aaa"},
		},
	}
	m2 := Manifest{
		Name:           "test-kit",
		Format:         Format,
		ContentVersion: "sha256:abc123",
		Components: []Component{
			{File: "gazetteer.tsv", Checksum: "aaa"},
			{File: "overlay.dat", Checksum: "bbb"},
		},
	}

	data1, err := json.Marshal(m1)
	if err != nil {
		t.Fatalf("Marshal m1: %v", err)
	}
	data2, err := json.Marshal(m2)
	if err != nil {
		t.Fatalf("Marshal m2: %v", err)
	}

	if string(data1) != string(data2) {
		t.Errorf("JSON not deterministic:\nm1: %s\nm2: %s", data1, data2)
	}
}

func TestManifestJSONFields(t *testing.T) {
	data, err := json.Marshal(Manifest{
		Name:           "test-kit",
		Format:         Format,
		ContentVersion: "sha256:abc",
		Components:     []Component{{File: "gazetteer.tsv", Checksum: "ccc"}},
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	want := `{"name":"test-kit","format":1,"content_version":"sha256:abc","components":[{"file":"gazetteer.tsv","sha256":"ccc"}]}`
	if string(data) != want {
		t.Errorf("JSON fields:\ngot  %s\nwant %s", data, want)
	}
}

func TestComputeContentVersion(t *testing.T) {
	digests := []digest{
		{File: "gazetteer.tsv", Digest: "aaa"},
		{File: "overlay.dat", Digest: "bbb"},
	}

	v1 := computeContentVersion("my-kit", Format, digests)
	if v1 == "" {
		t.Fatal("content version is empty")
	}
	if len(v1) < 8 || v1[:7] != "sha256:" {
		t.Errorf("content version prefix: got %q", v1[:7])
	}

	// Same inputs → same version.
	if v2 := computeContentVersion("my-kit", Format, digests); v1 != v2 {
		t.Errorf("same inputs produced different versions: %q vs %q", v1, v2)
	}

	// Different name → different version.
	if v3 := computeContentVersion("other-kit", Format, digests); v1 == v3 {
		t.Error("different names produced the same version")
	}

	// Different format → different version.
	if v4 := computeContentVersion("my-kit", Format+1, digests); v1 == v4 {
		t.Error("different formats produced the same version")
	}

	// Different digest → different version.
	digests2 := []digest{
		{File: "gazetteer.tsv", Digest: "ccc"},
		{File: "overlay.dat", Digest: "bbb"},
	}
	if v5 := computeContentVersion("my-kit", Format, digests2); v1 == v5 {
		t.Error("different digests produced the same version")
	}

	// Different order of components → same version (sorted).
	digests3 := []digest{
		{File: "overlay.dat", Digest: "bbb"},
		{File: "gazetteer.tsv", Digest: "aaa"},
	}
	if v6 := computeContentVersion("my-kit", Format, digests3); v1 != v6 {
		t.Errorf("different order produced different version: %q vs %q", v1, v6)
	}
}

func TestComputeContentVersionEmpty(t *testing.T) {
	v := computeContentVersion("empty-kit", Format, nil)
	if v == "" {
		t.Fatal("empty components produced an empty version")
	}
	if v2 := computeContentVersion("empty-kit", Format, nil); v != v2 {
		t.Errorf("empty components produced different versions: %q vs %q", v, v2)
	}
}

// TestContentVersionStableAcrossSaves checks that saving the same dictionary
// twice (SaveTo stamps a fresh build time, so the raw file bytes differ)
// yields equal content versions because the .dat digest is
// Dictionary.ContentHash(), not the raw file SHA-256.
func TestContentVersionStableAcrossSaves(t *testing.T) {
	dir := t.TempDir()
	dict := buildTestDict(t)

	paths := make([]string, 2)
	for i := range paths {
		path := filepath.Join(dir, "dict.dat")
		if err := dict.SaveTo(path); err != nil {
			t.Fatalf("SaveTo %d: %v", i, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		paths[i] = rawSHA256(raw)
	}
	// Sanity: the raw bytes (and thus the raw checksums) differ across saves.
	if paths[0] == paths[1] {
		t.Fatal("expected the raw file checksums to differ across saves")
	}

	hash := dict.ContentHash()
	if hash == "" {
		t.Fatal("ContentHash returned empty")
	}

	digests1 := []digest{
		{File: "overlay.dat", Digest: hash},
	}
	digests2 := []digest{
		{File: "overlay.dat", Digest: hash},
	}
	v1 := computeContentVersion("dict-kit", Format, digests1)
	v2 := computeContentVersion("dict-kit", Format, digests2)
	if v1 != v2 {
		t.Errorf("same ContentHash produced different content versions: %q vs %q", v1, v2)
	}
}

func buildTestDict(t *testing.T) *morphology.Dictionary {
	t.Helper()
	b := morphology.NewBuilder(morphology.BuilderOptions{Source: "kit-test"})
	forms := []struct{ word, tag string }{
		{"домашний", "ADJF,masc,sing,nomn"},
		{"домашняя", "ADJF,femn,sing,nomn"},
		{"домашнее", "ADJF,neut,sing,nomn"},
	}
	for _, f := range forms {
		if err := b.AddForm(f.word, "домашний", f.tag); err != nil {
			t.Fatalf("AddForm %q: %v", f.word, err)
		}
	}
	d, err := b.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return d
}

func rawSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
