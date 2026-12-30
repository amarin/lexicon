package record

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync/atomic"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// Snapshot identifies the content and revisions used by one request.
type Snapshot struct {
	Bundle, Extractor, Event, Context, Dictionary string
	Fields                                        map[string]string
}

// Registry publishes a compiled replacement only after validation.
// Its zero value has no active engine.
type Registry struct{ active atomic.Pointer[Engine] }

// Current pins the current engine for the lifetime of a request.
func (r *Registry) Current() *Engine { return r.active.Load() }

// Activate requires a sealed bundle. Failed loads preserve the current engine.
func (r *Registry) Activate(ctx context.Context, c Config) error {
	c.RequireManifest = true
	next, err := Compile(ctx, c)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	r.active.Store(next)
	return nil
}

type seal struct {
	Version       int
	Files         map[string]string
	Analyzer, NER string
}

func freeze(c *Config) (seal, string, error) {
	var s seal
	if c.Bundle == nil && !c.RequireManifest {
		return s, "", nil
	}
	if c.Bundle == nil {
		return s, "", errors.New("missing bundle")
	}
	raw, err := fs.ReadFile(c.Bundle, "manifest.yaml")
	if errors.Is(err, fs.ErrNotExist) && !c.RequireManifest {
		return s, "", nil
	}
	if err != nil {
		return s, "", err
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err = dec.Decode(&s); err != nil {
		return s, "", err
	}
	if dec.Decode(new(any)) != io.EOF || s.Version != 1 || len(s.Files) == 0 {
		return s, "", errors.New("invalid manifest v1")
	}
	frozen := fstest.MapFS{}
	for path, want := range s.Files {
		if !fs.ValidPath(path) || path == "manifest.yaml" {
			return s, "", fmt.Errorf("invalid file %q", path)
		}
		data, err := fs.ReadFile(c.Bundle, path)
		if err != nil {
			return s, "", err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != want {
			return s, "", fmt.Errorf("%s: SHA-256 mismatch", path)
		}
		frozen[path] = &fstest.MapFile{Data: bytes.Clone(data)}
	}
	for _, path := range []string{"record.yaml", "events.yaml", "token.yaml"} {
		if frozen[path] != nil {
			continue
		}
		if _, err := fs.Stat(c.Bundle, path); !errors.Is(err, fs.ErrNotExist) {
			return s, "", fmt.Errorf("unverified %s", path)
		}
	}
	c.Bundle = frozen
	canonical, err := json.Marshal(s)
	return s, fmt.Sprintf("%x", sha256.Sum256(canonical)), err
}
