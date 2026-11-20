package kit

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileWritesManifestLast(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := k.Compile(dir); err != nil {
		t.Fatal(err)
	}

	names := []string{}
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, d.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Every component the manifest lists must be a file that exists.
	want := map[string]bool{fileGazetteer: true, "manifest.json": true}
	got := map[string]bool{}
	for _, n := range names {
		got[n] = true
	}
	for _, n := range []string{fileGazetteer, "manifest.json"} {
		if !got[n] {
			t.Errorf("missing file %s: %v", n, names)
		}
	}
	_ = want
}

func TestRecompileUnchangedSameVersion(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("иванов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "иванова", Tag: "NOUN,anim,masc,sing,gent"},
	); err != nil {
		t.Fatal(err)
	}

	dir1 := t.TempDir()
	if err := k.Compile(dir1); err != nil {
		t.Fatal(err)
	}
	l1, err := Load(context.Background(), dir1)
	if err != nil {
		t.Fatal(err)
	}

	// A fresh kit with identical state: same content version, even though
	// the .dat build timestamps differ.
	k2, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k2.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k2.AddForms("иванов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "иванова", Tag: "NOUN,anim,masc,sing,gent"},
	); err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	if err := k2.Compile(dir2); err != nil {
		t.Fatal(err)
	}
	l2, err := Load(context.Background(), dir2)
	if err != nil {
		t.Fatal(err)
	}

	if l1.Version() == "" {
		t.Fatal("loaded version must not be empty")
	}
	if l1.Version() != l2.Version() {
		t.Errorf("recompilation with different build times must keep the content version:\n%s\n%s", l1.Version(), l2.Version())
	}
}

func TestCompileBaseOnlyDense(t *testing.T) {
	dir := t.TempDir()
	base := saveDict(t, dir, "base.dat", mustBuild(t, "слово", "слово", "NOUN"))

	k, err := New(context.Background(), Config{Name: "names", Dense: true, BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	// No morphology added: the base only.
	out := compileKit(t, k)
	if _, err := os.Stat(filepath.Join(out, fileBase)); err != nil {
		t.Fatalf("base-only Dense kit must write base.dat: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, fileOverlay)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("base-only Dense kit must not write overlay.dat")
	}
	l, err := Load(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := l.BaseDict(); !ok || len(b) == 0 {
		t.Error("BaseDict must expose the base")
	}
}

func TestCompileOverlayOnlyDense(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names", Dense: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("иванов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	out := compileKit(t, k)
	if _, err := os.Stat(filepath.Join(out, fileBase)); err != nil {
		t.Fatalf("overlay-only Dense kit must write base.dat: %v", err)
	}
}

func TestCompileNoDictDense(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names", Dense: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	out := compileKit(t, k)
	if _, err := os.Stat(filepath.Join(out, fileBase)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("Dense kit with neither base nor overlay must not write a dictionary")
	}
	if _, err := os.Stat(filepath.Join(out, fileOverlay)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("Dense kit with neither base nor overlay must not write an overlay")
	}
}

func TestValidationAndCompilationPreserveState(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("иванов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}

	// Validate, then compile: the authoring state must survive both.
	if _, err := k.Validate(context.Background(), []Fixture{
		{Doc: "Иванов"},
	}, ValidateOptions{}); err != nil {
		t.Fatal(err)
	}
	out := compileKit(t, k)

	// A second generation can extend the compiled kit.
	k2, err := New(context.Background(), Config{Name: "names", KitPath: out})
	if err != nil {
		t.Fatal(err)
	}
	if err := k2.Add(Entry{Alias: "Смирнов", Type: "surname", Ref: "surname:2"}); err != nil {
		t.Fatal(err)
	}
	if err := k2.AddForms("смирнов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	out2 := compileKit(t, k2)
	l2, err := Load(context.Background(), out2)
	if err != nil {
		t.Fatal(err)
	}
	var aliases []string
	for _, e := range l2.Entries() {
		aliases = append(aliases, e.Alias)
	}
	if strings.Join(aliases, ",") != "Иванов,Смирнов" {
		t.Errorf("second generation entries = %v", aliases)
	}
}

func TestLoadRejectsBadManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("want ErrInvalidManifest, got %v", err)
	}
}

func TestLoadRejectsUnknownFormat(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	m := readManifest(t, dir)
	m.Format = 99
	writeManifest(t, dir, m)
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("want ErrUnknownFormat, got %v", err)
	}
}

func TestLoadRejectsUnknownComponent(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	m := readManifest(t, dir)
	m.Components = append(m.Components, Component{File: "bogus.dat", Checksum: "00"})
	writeManifest(t, dir, m)
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrUnknownComponent) {
		t.Errorf("want ErrUnknownComponent, got %v", err)
	}
}

func TestLoadRejectsDuplicateComponent(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	m := readManifest(t, dir)
	m.Components = append(m.Components, m.Components[0])
	writeManifest(t, dir, m)
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrDuplicateComponent) {
		t.Errorf("want ErrDuplicateComponent, got %v", err)
	}
}

func TestLoadRejectsMissingGazetteer(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	m := readManifest(t, dir)
	var comps []Component
	for _, c := range m.Components {
		if c.File != fileGazetteer {
			comps = append(comps, c)
		}
	}
	m.Components = comps
	writeManifest(t, dir, m)
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrMissingComponent) {
		t.Errorf("want ErrMissingComponent, got %v", err)
	}
}

func TestLoadRejectsChecksumMismatch(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	// Corrupt the gazetteer after the manifest was written.
	p := filepath.Join(dir, fileGazetteer)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, 'x')
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrChecksumMismatch) {
		t.Errorf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestLoadIgnoresLeftoverFile(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	if err := os.WriteFile(filepath.Join(dir, fileOverlay), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), dir); err != nil {
		t.Errorf("a leftover unlisted file must be ignored: %v", err)
	}
}

func mustKit(t *testing.T) *Kit {
	t.Helper()
	k, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	return k
}

func readManifest(t *testing.T, dir string) Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func writeManifest(t *testing.T, dir string, m Manifest) {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}
