package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/amarin/gomorphy/pkg/morphology"
	"go.yaml.in/yaml/v3"
)

// Compile writes the kit directory to dir: manifest.json, gazetteer.tsv and
// any configured optional components (rules.yaml, profiles.yaml,
// nesting.yaml). Outside Dense mode it writes overlay.dat only when there are
// overlay readings; in Dense mode it writes a standalone base.dat from the
// base and overlay, including base-only and overlay-only kits. The manifest is
// written after its components. Validation and compilation preserve the
// authoring state, so the kit can be extended and recompiled.
func (k *Kit) Compile(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	var comps []Component
	var digests []digest
	add := func(name string, data []byte, dictDigest string) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return
		}
		sum := sha256.Sum256(data)
		checksum := hex.EncodeToString(sum[:])
		comps = append(comps, Component{File: name, Checksum: checksum})
		if dictDigest != "" {
			digests = append(digests, digest{File: name, Digest: dictDigest})
		} else {
			digests = append(digests, digest{File: name, Digest: checksum})
		}
	}

	// gazetteer.tsv — always present, may be empty.
	add(fileGazetteer, renderTSV(k.entries), "")

	// dictionary component.
	overlay, err := k.buildOverlay()
	if err != nil {
		return err
	}
	var base *morphology.Dictionary
	if k.base.valid() {
		base = k.base.d
	}

	if k.dense {
		var out *morphology.Dictionary
		switch {
		case base == nil && overlay == nil:
			out = nil
		case base == nil:
			out = overlay
		case overlay == nil:
			out = base
		default:
			out, err = morphology.MergeWithOptions(base, []*morphology.Dictionary{overlay}, morphology.MergeOptions{
				Mode:              morphology.MergeAdd,
				RebuildPrediction: true,
			})
			if err != nil {
				return fmt.Errorf("kit: dense merge: %w", err)
			}
		}
		if out != nil {
			data, err := dictBytes(out)
			if err != nil {
				return err
			}
			add(fileBase, data, out.ContentHash())
		}
	} else if overlay != nil {
		data, err := dictBytes(overlay)
		if err != nil {
			return err
		}
		add(fileOverlay, data, overlay.ContentHash())
	}

	// optional components.
	if len(k.rules) > 0 {
		rf := k.rules[0]
		meta := make(map[string]string, len(rf.Meta)+1)
		for kk, vv := range rf.Meta {
			meta[kk] = vv
		}
		meta["kit"] = k.name
		rf.Meta = meta
		data, err := yaml.Marshal(rf)
		if err != nil {
			return err
		}
		add(fileRules, data, "")
	}
	if len(k.profiles) > 0 {
		data, err := yaml.Marshal(k.profiles)
		if err != nil {
			return err
		}
		add(fileProfiles, data, "")
	}
	if len(k.nesting) > 0 {
		data, err := yaml.Marshal(k.nesting)
		if err != nil {
			return err
		}
		add(fileNesting, data, "")
	}

	// manifest.json, written after its components.
	manifest := Manifest{
		Name:           k.name,
		Format:         Format,
		ContentVersion: computeContentVersion(k.name, Format, digests),
		Components:     comps,
	}
	mdata, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), mdata, 0o644)
}

// dictBytes saves d to a temporary file and reads it back, returning the GMOR
// bytes.
func dictBytes(d *morphology.Dictionary) ([]byte, error) {
	f, err := os.CreateTemp("", "kit-dict-*.dat")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	defer os.Remove(path)
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := d.SaveTo(path); err != nil {
		return nil, fmt.Errorf("kit: save dictionary: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return data, nil
}
