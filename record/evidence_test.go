package record

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/textnorm"
)

func TestSectionBookAndEditorialEvidence(t *testing.T) {
	fsys := fstest.MapFS{
		"token.yaml": {Data: []byte(`version: 1
marks:
  - {open: "[", suffix: "?]", after: [мещанин], follow: title, enclosing: person}
`)},
		"record.yaml": {Data: []byte("version: 1\nfields: {witness: [local.yaml]}")},
		"local.yaml": {Data: []byte(`sets:
 - name: fields
   patterns:
    - name: two
      elements:
       - group:
          - {token: word, shape: {case: title}}
          - {token: word, shape: {case: title}}
         role: p
      actions: [{label: {role: p, type: person}}]
`)},
	}
	ctx := context.Background()
	cfg := Config{Analyzer: fakedict.NewAnalyzer(), Bundle: fsys}
	engine, err := Compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := "мещанин [Лука?] Павлов"
	req := Request{Record: Event{ID: "e", Kind: "marriage", Revision: "1"}, Fields: []Field{
		{ID: "a", Kind: "witness", Revision: "1", Text: s},
		{ID: "b", Kind: "other", Revision: "1", Text: s},
	}}
	got, err := engine.Extract(ctx, req)
	if err != nil || len(got.Mentions) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	sp := got.Mentions[0].Span
	if sp.Surface != "[Лука?] Павлов" || sp.Attrs["reading"] != "uncertain" || s[sp.Start:sp.End] != sp.Surface || string([]rune(s)[sp.RuneStart:sp.RuneEnd]) != sp.Surface {
		t.Fatal(sp)
	}
	fsys["record.yaml"].Data = []byte("version: 1\nfields: {witness: [../bad]}")
	if _, err = Compile(ctx, cfg); err == nil {
		t.Fatal("traversal")
	}
	if r, err := engine.Extract(ctx, req); err != nil || r.Version != got.Version {
		t.Fatal("snapshot", err)
	}
}

func FuzzTokenProfileRanges(f *testing.F) {
	p, err := LoadTokenProfile(strings.NewReader("version: 1\nsplit: [{prefixes: [девица], min_letters: 3}]\nmarks: [{open: '(', suffix: '?)', after: [мещанин], follow: title, enclosing: person}]"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add("девицаМария мещанин (Петр?) Павлов")
	f.Add("🙂 е\u0301 (Анна?)\n\nОтец")
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			t.Skip()
		}
		for _, tok := range textnorm.TokenizeProfile(textnorm.Rules{}, s, p) {
			if tok.Raw != s[tok.Start:tok.End] || tok.Raw != string([]rune(s)[tok.RuneStart:tok.RuneEnd]) {
				t.Fatal("offset mismatch")
			}
		}
	})
}
