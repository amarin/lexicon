package kit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/amarin/lexicon/rules"
	"go.yaml.in/yaml/v3"
)

// Compile stages and verifies the kit before publishing it in dir. The
// previous kit remains loadable after a preparation error or a successful
// rollback. If rollback fails, the returned error names the backup directory.
func (k *Kit) Compile(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".kit-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	names, err := k.compileInto(stage)
	if err != nil {
		return err
	}
	if _, err := loadFromFS(context.Background(), os.DirFS(stage)); err != nil {
		return fmt.Errorf("kit: verify staged build: %w", err)
	}
	return publishKit(stage, dir, names)
}

func (k *Kit) compileInto(dir string) ([]string, error) {
	var components []Component
	var digests []digest
	var names []string
	record := func(name string, data []byte, contentDigest string) {
		sum := sha256.Sum256(data)
		checksum := hex.EncodeToString(sum[:])
		if contentDigest == "" {
			contentDigest = checksum
		}
		components = append(components, Component{File: name, Checksum: checksum})
		digests = append(digests, digest{File: name, Digest: contentDigest})
		names = append(names, name)
	}
	write := func(name string, data []byte) error {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
		record(name, data, "")
		return nil
	}
	if err := write(fileGazetteer, renderTSV(k.entries)); err != nil {
		return nil, err
	}

	dict, err := k.buildDictionary()
	if err != nil {
		return nil, err
	}
	if dict != nil {
		name := fileOverlay
		if k.dense {
			name = fileBase
		}
		path := filepath.Join(dir, name)
		if err := dict.SaveTo(path); err != nil {
			return nil, fmt.Errorf("kit: save %s: %w", name, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		record(name, data, dict.ContentHash())
	}

	if len(k.rules) > 0 {
		if _, err := k.RulesBook(); err != nil {
			return nil, fmt.Errorf("kit: %s: %w", fileRules, err)
		}
		file := rules.File{Meta: map[string]string{}}
		for _, original := range k.rules {
			file.Sets = append(file.Sets, original.Sets...)
			for key, value := range original.Meta {
				if _, exists := file.Meta[key]; !exists {
					file.Meta[key] = value
				}
			}
		}
		file.Meta["kit"] = k.name
		data, err := yaml.Marshal(file)
		if err != nil {
			return nil, err
		}
		if err := write(fileRules, data); err != nil {
			return nil, err
		}
	}
	if len(k.profiles) > 0 {
		data, err := yaml.Marshal(k.profiles)
		if err != nil {
			return nil, err
		}
		if err := write(fileProfiles, data); err != nil {
			return nil, err
		}
	}
	if len(k.nesting) > 0 {
		data, err := yaml.Marshal(k.nesting)
		if err != nil {
			return nil, err
		}
		if err := write(fileNesting, data); err != nil {
			return nil, err
		}
	}

	manifest := Manifest{
		Name:           k.name,
		Format:         Format,
		ContentVersion: computeContentVersion(k.name, Format, digests),
		Components:     components,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644); err != nil {
		return nil, err
	}
	return append(names, "manifest.json"), nil
}
