package kit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/gazetteer"
	"github.com/amarin/lexicon/rules"
	"go.yaml.in/yaml/v3"
)

// Recognised kit component filenames. manifest.json is not a component.
const (
	fileGazetteer = "gazetteer.tsv"
	fileOverlay   = "overlay.dat"
	fileBase      = "base.dat"
	fileRules     = "rules.yaml"
	fileProfiles  = "profiles.yaml"
	fileNesting   = "nesting.yaml"
)

var knownComponents = map[string]bool{
	fileGazetteer: true,
	fileOverlay:   true,
	fileBase:      true,
	fileRules:     true,
	fileProfiles:  true,
	fileNesting:   true,
}

// Load reads a compiled kit from the directory at dir.
func Load(ctx context.Context, dir string) (*Kit, error) {
	return LoadFS(ctx, os.DirFS(dir), ".")
}

// LoadFS reads a compiled kit from the fs.FS rooted at dir. The manifest is
// authoritative: only the components it lists are read, and a leftover file
// from an earlier compilation is ignored.
func LoadFS(ctx context.Context, fsys fs.FS, dir string) (*Kit, error) {
	if dir != "." {
		sub, err := fs.Sub(fsys, dir)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalidManifest, dir, err)
		}
		fsys = sub
	}
	return loadFromFS(ctx, fsys)
}

// loadFromFS loads a kit from a filesystem rooted at the kit directory.
func loadFromFS(ctx context.Context, fsys fs.FS) (*Kit, error) {
	raw, err := fs.ReadFile(fsys, "manifest.json")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if m.Format != Format {
		return nil, fmt.Errorf("%w: %d", ErrUnknownFormat, m.Format)
	}

	seen := map[string]bool{}
	for _, c := range m.Components {
		if seen[c.File] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateComponent, c.File)
		}
		seen[c.File] = true
		if !knownComponents[c.File] {
			return nil, fmt.Errorf("%w: %s", ErrUnknownComponent, c.File)
		}
	}
	if !seen[fileGazetteer] {
		return nil, fmt.Errorf("%w: %s", ErrMissingComponent, fileGazetteer)
	}
	if seen[fileOverlay] && seen[fileBase] {
		return nil, fmt.Errorf("%w: %s and %s are both listed", ErrDuplicateComponent, fileOverlay, fileBase)
	}

	var digests []digest
	data := map[string][]byte{}
	for _, c := range m.Components {
		b, err := fs.ReadFile(fsys, c.File)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrMissingComponent, c.File)
		}
		sum := sha256.Sum256(b)
		checksum := hex.EncodeToString(sum[:])
		if checksum != c.Checksum {
			return nil, fmt.Errorf("%w: %s", ErrChecksumMismatch, c.File)
		}

		if c.File == fileOverlay || c.File == fileBase {
			dh, err := openDictData(b)
			if err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrInvalidData, c.File, err)
			}
			h := dh.d.ContentHash()
			if h == "" {
				return nil, fmt.Errorf("%w: %s", ErrInvalidData, c.File)
			}
			digests = append(digests, digest{File: c.File, Digest: h})
		} else {
			digests = append(digests, digest{File: c.File, Digest: checksum})
		}
		data[c.File] = b
	}

	version := computeContentVersion(m.Name, m.Format, digests)
	if version != m.ContentVersion {
		return nil, fmt.Errorf("%w: computed %s, manifest has %s", ErrContentVersionMismatch, version, m.ContentVersion)
	}

	k, err := buildLoadedKit(m, data, version)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// buildLoadedKit assembles a loaded Kit from the verified manifest and the
// decoded component bytes.
func buildLoadedKit(m Manifest, data map[string][]byte, version string) (*Kit, error) {
	k := &Kit{name: m.Name, loaded: true, version: version}

	gazData := data[fileGazetteer]
	var entries []Entry
	if err := gazetteer.NewTSVSourceData("kit:"+m.Name, gazData).Entries(context.Background(), func(e Entry) error {
		entries = append(entries, e)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("kit: gazetteer.tsv: %w", err)
	}
	k.entries = entries
	k.gazRaw = gazData

	for file, b := range data {
		switch file {
		case fileOverlay:
			k.overlayData = b
		case fileBase:
			k.baseData = b
		case fileRules:
			var f rules.File
			if err := yaml.Unmarshal(b, &f); err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrInvalidData, file, err)
			}
			k.rules = []rules.File{f}
		case fileProfiles:
			p := map[string]lexicon.Profile{}
			if err := yaml.Unmarshal(b, &p); err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrInvalidData, file, err)
			}
			k.profiles = p
		case fileNesting:
			n := map[string][]string{}
			if err := yaml.Unmarshal(b, &n); err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrInvalidData, file, err)
			}
			k.nesting = n
		}
	}

	return k, nil
}
