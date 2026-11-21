package kit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublicationRestoresFilesAfterPartialInstall(t *testing.T) {
	dir := compileKit(t, mustKit(t))
	before, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(note, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	for _, name := range []string{fileGazetteer, fileNesting} {
		if err := os.WriteFile(filepath.Join(stage, name), []byte("replacement"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A missing staged manifest forces a failure after one replacement and
	// one new component have both already been installed.
	if err := publishKit(stage, dir, []string{fileGazetteer, fileNesting, "manifest.json"}); err == nil {
		t.Fatal("publication succeeded without a staged manifest")
	}
	after, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if before.Version() != after.Version() {
		t.Fatalf("version changed after rollback: %s -> %s", before.Version(), after.Version())
	}
	if _, err := os.Stat(filepath.Join(dir, fileNesting)); !os.IsNotExist(err) {
		t.Fatalf("unpublished file remains in the destination: %v", err)
	}
	if got, err := os.ReadFile(note); err != nil || string(got) != "keep me" {
		t.Fatalf("unrelated file: %q, %v", got, err)
	}
}

func TestLoadSeesConsistentConcurrentPublication(t *testing.T) {
	makeKit := func(name string) *Kit {
		k, err := New(t.Context(), Config{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Add(Entry{Type: "place", Alias: name}); err != nil {
			t.Fatal(err)
		}
		return k
	}
	first, second := makeKit("Москва"), makeKit("Казань")
	dir := compileKit(t, first)

	published := make(chan error, 1)
	go func() {
		for i := 0; i < 20; i++ {
			for _, k := range []*Kit{second, first} {
				if err := k.Compile(dir); err != nil {
					published <- err
					return
				}
			}
		}
		published <- nil
	}()
	defer func() {
		if err := <-published; err != nil {
			t.Error(err)
		}
	}()

	for i := 0; i < 100; i++ {
		k, err := Load(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		entries := k.Entries()
		if len(entries) != 1 || entries[0].Alias != k.Manifest().Name {
			t.Fatalf("loaded mixed kit: manifest=%+v entries=%+v", k.Manifest(), entries)
		}
	}
}
