package kit

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadRejectsInvalidRuleComponents(t *testing.T) {
	for _, tc := range []struct{ name, yaml string }{
		{"unknown field", "sets: []\nsets_typo: []\n"},
		{"duplicate set", "sets: [{name: x}, {name: x}]\n"},
		{"second document", "sets: []\n---\nsets: []\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := compileKit(t, mustKit(t))
			manifest := readManifest(t, dir)
			data := []byte(tc.yaml)
			if err := os.WriteFile(filepath.Join(dir, fileRules), data, 0o644); err != nil {
				t.Fatal(err)
			}
			manifest.Components = append(manifest.Components, Component{
				File: fileRules, Checksum: fmt.Sprintf("%x", sha256.Sum256(data)),
			})
			var digests []digest
			for _, component := range manifest.Components {
				digests = append(digests, digest{File: component.File, Digest: component.Checksum})
			}
			manifest.ContentVersion = computeContentVersion(manifest.Name, manifest.Format, digests)
			writeManifest(t, dir, manifest)
			if loaded, err := Load(t.Context(), dir); loaded != nil || err == nil || !strings.Contains(err.Error(), fileRules) {
				t.Fatalf("Load: kit=%v err=%v", loaded != nil, err)
			}
		})
	}
}

func TestLoadedKitExposesManifest(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	k, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	m := k.Manifest()
	if m.ContentVersion != k.Version() || len(m.Components) != 1 || m.Components[0].File != fileGazetteer {
		t.Fatalf("manifest = %+v", m)
	}
	m.Components[0].File = "changed"
	if k.Manifest().Components[0].File != fileGazetteer {
		t.Fatal("caller changed the verified manifest")
	}
}

type lazyKitFS struct {
	fs.FS
	publish func() error
}

func (f lazyKitFS) ReadFile(name string) ([]byte, error) {
	if name == "manifest.json" {
		if err := f.publish(); err != nil {
			return nil, err
		}
	}
	return fs.ReadFile(f.FS, name)
}

func TestLoadFSCanPublishFromReadCallback(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	other := filepath.Join(t.TempDir(), "other")
	author := mustKit(t)
	finished := make(chan struct{})
	var publishErr error
	fsys := lazyKitFS{FS: os.DirFS(dir), publish: func() error {
		go func() {
			defer close(finished)
			publishErr = author.Compile(other)
		}()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-finished:
			return publishErr
		case <-timer.C:
			return errors.New("publication blocked by LoadFS")
		}
	}}
	_, err := LoadFS(t.Context(), fsys, ".")
	<-finished // Allow the publish goroutine to finish even if LoadFS failed.
	if err != nil {
		t.Fatal(err)
	}
	if otherKit, err := Load(t.Context(), other); err != nil || otherKit.Version() == "" {
		t.Fatalf("published kit not loadable: %v", err)
	}
}
