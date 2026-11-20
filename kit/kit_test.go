package kit

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/amarin/gomorphy/pkg/morphology"
	"github.com/amarin/lexicon"
)

// saveDict writes d as a GMOR file under dir and returns its path.
func saveDict(t *testing.T, dir string, name string, d *morphology.Dictionary) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := d.SaveTo(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// donorDict is a small donor dictionary with one full paradigm.
func donorDict(t *testing.T, dir string) string {
	t.Helper()
	b := morphology.NewBuilder(morphology.BuilderOptions{})
	for _, f := range [][3]string{
		{"иванов", "иванов", "NOUN,anim,masc,sing,nomn"},
		{"иванова", "иванов", "NOUN,anim,masc,sing,gent"},
		{"иванову", "иванов", "NOUN,anim,masc,sing,datv"},
		{"иванова", "иванов", "NOUN,anim,masc,sing,acct"},
		{"ивановым", "иванов", "NOUN,anim,masc,sing,inst"},
		{"иванове", "иванов", "NOUN,anim,masc,sing,loct"},
		{"ивановы", "иванов", "NOUN,anim,masc,plur,nomn"},
	} {
		if err := b.AddForm(f[0], f[1], f[2]); err != nil {
			t.Fatal(err)
		}
	}
	d, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	return saveDict(t, dir, "donor.dat", d)
}

// formWords returns the distinct word forms staged by AddForms/CopyForms.
func formWords(t *testing.T, k *Kit) []string {
	t.Helper()
	words := map[string]bool{}
	for _, p := range k.pending {
		words[strings.ToLower(p.word)] = true
	}
	out := make([]string, 0, len(words))
	for w := range words {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

// compileKit compiles k to a fresh directory.
func compileKit(t *testing.T, k *Kit) string {
	t.Helper()
	dir := t.TempDir()
	if err := k.Compile(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAddFormsStagesLemmaAndForms(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("Иванов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "Иванова", Tag: "NOUN,anim,masc,sing,gent"},
		Form{Word: "Ивановы", Tag: "NOUN,anim,masc,plur,nomn"},
	); err != nil {
		t.Fatal(err)
	}
	got := formWords(t, k)
	want := []string{"иванов", "иванова", "ивановы"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("staged forms = %v, want %v", got, want)
	}
}

func TestAddFormsErrors(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.AddForms("  ", "NOUN"); err == nil {
		t.Error("empty lemma: want error")
	}
	if err := k.AddForms("Иванов", "NOUN", Form{Word: ""}); err == nil {
		t.Error("empty form word: want error")
	}
}

func TestCopyFormsCopiesParadigm(t *testing.T) {
	dir := t.TempDir()
	donor := donorDict(t, dir)

	k, err := New(context.Background(), Config{Name: "test", DonorPath: donor})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.CopyForms("иванов"); err != nil {
		t.Fatal(err)
	}
	got := formWords(t, k)
	for _, w := range []string{"иванов", "иванова", "иванову", "ивановым", "иванове", "ивановы"} {
		if !contains(got, w) {
			t.Errorf("copied forms missing %q: %v", w, got)
		}
	}
}

func TestCopyFormsWithoutDonor(t *testing.T) {
	k, err := New(context.Background(), Config{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.CopyForms("иванов"); err == nil {
		t.Error("want error when no donor is configured")
	}
}

func TestCopyFormsUnknownLemma(t *testing.T) {
	dir := t.TempDir()
	donor := donorDict(t, dir)

	k, err := New(context.Background(), Config{Name: "test", DonorPath: donor})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.CopyForms("пушкин"); err == nil {
		t.Error("want error for a lemma absent from the donor")
	}
	if got := formWords(t, k); len(got) != 0 {
		t.Errorf("overlay must stay unchanged on failure, got %v", got)
	}
}

func TestCovered(t *testing.T) {
	dir := t.TempDir()
	donor := donorDict(t, dir)

	k, err := New(context.Background(), Config{Name: "test", DonorPath: donor})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing is staged yet: nothing is covered.
	if k.Covered("иванов") {
		t.Error("lemma covered before it was staged")
	}
	if err := k.CopyForms("иванов"); err != nil {
		t.Fatal(err)
	}
	if !k.Covered("иванов") {
		t.Error("staged lemma must be covered")
	}
	if !k.Covered("иванов", "иванова", "ивановы") {
		t.Error("staged forms must be covered")
	}
	if k.Covered("иванов", "неизвестное слово") {
		t.Error("an unstaged form must not be covered")
	}
}

func TestExtendOverlayKit(t *testing.T) {
	// Generation 1: one surname, overlay mode.
	k1, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k1.AddForms("иванов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "иванова", Tag: "NOUN,anim,masc,sing,gent"},
	); err != nil {
		t.Fatal(err)
	}
	dir1 := compileKit(t, k1)
	if _, err := os.Stat(filepath.Join(dir1, fileOverlay)); err != nil {
		t.Fatalf("generation 1 must write overlay.dat: %v", err)
	}

	// Generation 2 extends generation 1 and adds another surname.
	k2, err := New(context.Background(), Config{Name: "names", KitPath: dir1})
	if err != nil {
		t.Fatal(err)
	}
	if err := k2.Add(Entry{Alias: "Смирнов", Type: "surname", Ref: "surname:2"}); err != nil {
		t.Fatal(err)
	}
	if err := k2.AddForms("смирнов", "NOUN,anim,masc,sing,nomn",
		Form{Word: "смирнова", Tag: "NOUN,anim,masc,sing,gent"},
	); err != nil {
		t.Fatal(err)
	}
	dir2 := compileKit(t, k2)

	k2l, err := Load(context.Background(), dir2)
	if err != nil {
		t.Fatal(err)
	}
	// Inherited entries plus the new one, in order.
	var aliases []string
	for _, e := range k2l.Entries() {
		aliases = append(aliases, e.Alias)
	}
	if strings.Join(aliases, ",") != "Иванов,Смирнов" {
		t.Fatalf("entries = %v, want both generations in order", aliases)
	}
	// Both generations' morphology: the generation-1 genitive and the
	// generation-2 nominative must parse with the right lemma.
	d, ok := k2l.OverlayDict()
	if !ok {
		t.Fatal("generation 2 must keep the overlay")
	}
	od, err := morphology.OpenBytes(d.Data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { od.Close() })
	if !parsesTo(t, od, "иванова", "иванов") {
		t.Error("generation-1 form must survive in generation 2")
	}
	if !parsesTo(t, od, "смирнов", "смирнов") {
		t.Error("generation-2 form must parse")
	}
}

func TestExtendDenseKitKeepsDense(t *testing.T) {
	k1, err := New(context.Background(), Config{Name: "names", Dense: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k1.AddForms("иванов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	dir1 := compileKit(t, k1)
	if _, err := os.Stat(filepath.Join(dir1, fileBase)); err != nil {
		t.Fatalf("Dense generation 1 must write base.dat: %v", err)
	}

	k2, err := New(context.Background(), Config{Name: "names", KitPath: dir1})
	if err != nil {
		t.Fatal(err)
	}
	if !k2.dense {
		t.Fatal("extending a Dense kit must keep Dense mode")
	}
	if err := k2.AddForms("смирнов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	dir2 := compileKit(t, k2)
	k2l, err := Load(context.Background(), dir2)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k2l.BaseDict(); !ok {
		t.Fatal("generation 2 must expose base.dat")
	}
	if _, ok := k2l.OverlayDict(); ok {
		t.Fatal("Dense generation 2 must not write overlay.dat")
	}
}

func TestExtendDenseKitRejectsBasePath(t *testing.T) {
	k1, err := New(context.Background(), Config{Name: "names", Dense: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k1.AddForms("иванов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	dir1 := compileKit(t, k1)

	dir := t.TempDir()
	base := saveDict(t, dir, "base.dat", mustBuild(t, "слово", "слово", "NOUN"))
	if _, err := New(context.Background(), Config{Name: "names", KitPath: dir1, BasePath: base}); err == nil {
		t.Error("want ErrConflictingBase when a Dense kit is extended with BasePath")
	}
}

func TestOverlayExtensionAdoptsBasePath(t *testing.T) {
	k1, err := New(context.Background(), Config{Name: "names"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	if err := k1.AddForms("иванов", "NOUN,anim,masc,sing,nomn"); err != nil {
		t.Fatal(err)
	}
	dir1 := compileKit(t, k1)

	dir := t.TempDir()
	base := saveDict(t, dir, "base.dat", mustBuild(t, "слово", "слово", "NOUN"))
	k2, err := New(context.Background(), Config{Name: "names", KitPath: dir1, BasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	if k2.dense {
		t.Error("overlay extension with BasePath must stay in overlay mode")
	}
	dir2 := compileKit(t, k2)
	k2l, err := Load(context.Background(), dir2)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k2l.OverlayDict(); !ok {
		t.Fatal("overlay extension must keep overlay.dat")
	}
	if _, ok := k2l.BaseDict(); ok {
		t.Fatal("overlay extension must not write base.dat")
	}
}

func TestOptionalComponentsOverride(t *testing.T) {
	k1, err := New(context.Background(), Config{Name: "names",
		Profiles: map[string]lexicon.Profile{"a": {}},
		Nesting:  map[string][]string{"place": {"part"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Add(Entry{Alias: "Иванов", Type: "surname", Ref: "surname:1"}); err != nil {
		t.Fatal(err)
	}
	dir1 := compileKit(t, k1)

	// Inherited.
	k2, err := New(context.Background(), Config{Name: "names", KitPath: dir1})
	if err != nil {
		t.Fatal(err)
	}
	if got := k2.Profiles(); len(got) != 1 {
		t.Errorf("profiles not inherited: %v", got)
	}
	if got := k2.Nesting(); len(got) != 1 {
		t.Errorf("nesting not inherited: %v", got)
	}

	// Replaced by non-nil values.
	k3, err := New(context.Background(), Config{Name: "names", KitPath: dir1,
		Profiles: map[string]lexicon.Profile{"b": {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := k3.Profiles()
	if _, ok := got["b"]; !ok || len(got) != 1 {
		t.Errorf("profiles not replaced: %v", got)
	}
	// Nesting was not replaced, so it must still be inherited.
	if got := k3.Nesting(); len(got) != 1 {
		t.Errorf("nesting must be inherited when not replaced: %v", got)
	}
}

func mustBuild(t *testing.T, word, lemma, tag string) *morphology.Dictionary {
	t.Helper()
	b := morphology.NewBuilder(morphology.BuilderOptions{})
	if err := b.AddForm(word, lemma, tag); err != nil {
		t.Fatal(err)
	}
	d, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// parsesTo reports whether d has a non-predicted reading of word with the
// given lemma.
func parsesTo(t *testing.T, d *morphology.Dictionary, word, lemma string) bool {
	t.Helper()
	for _, r := range d.Parse(word) {
		if !r.Predicted && r.Normal == lemma {
			return true
		}
	}
	return false
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
