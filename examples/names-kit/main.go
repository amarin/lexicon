// Command names-kit shows a classification kit end to end: author two kits
// (a names kit with inflected surnames the base does not know, and a places
// kit), validate the names kit against a synthetic document, compile both to
// directories and load them back, then extract the same document through a
// pipeline opened from each kit and merge the two results with
// ner.MergeResults. The base is a tiny TSV registered in code, so the
// example needs no download.
//
// Run: go run ./examples/names-kit
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/kit"
	"github.com/amarin/lexicon/ner"
	"github.com/amarin/lexicon/textnorm"
)

// base is a stand-in for the OpenCorpora base: lemma<TAB>wordform<TAB>tag.
// «Мороз» is known only as «frost», so the surname reading comes from the
// names kit's overlay.
const base = `мороз	мороз	NOUN,inan,masc sing,nomn
`

func main() {
	ctx := context.Background()

	// Author the names kit: one surname entry plus the genitive form the
	// base does not know («мороза» — the base knows «мороз» only as «frost»).
	kits := []struct {
		name string
		kit  *kit.Kit
	}{}
	names, err := kit.New(ctx, kit.Config{Name: "names"})
	if err != nil {
		log.Fatal(err)
	}
	if err := names.Add(kit.Entry{Alias: "Мороз", Type: "surname", Ref: "s1"}); err != nil {
		log.Fatal(err)
	}
	if err := names.AddForms("мороз", "NOUN,anim,masc,Surn sing,nomn", kit.Form{Word: "мороза", Tag: "NOUN,anim,masc,Surn sing,gent"}); err != nil {
		log.Fatal(err)
	}
	if !names.Covered("мороз", "мороза") {
		log.Fatal("мороза not covered after AddForms")
	}
	kits = append(kits, struct {
		name string
		kit  *kit.Kit
	}{"names", names})

	// Validate: the genitive «Мороза» must match the Мороз entry.
	rep, err := names.Validate(ctx, []kit.Fixture{{
		Doc: "Мороза видели",
		Expectations: []kit.Expectation{
			{EntryIndex: 0, Start: 0, End: len("Мороза")},
		},
	}}, kit.ValidateOptions{})
	if err != nil {
		log.Fatal(err)
	}
	if len(rep.Fails) != 0 {
		log.Fatalf("validation failed: %v", rep.Fails)
	}

	// Author the places kit: one entry, no morphology of its own.
	places, err := kit.New(ctx, kit.Config{Name: "places"})
	if err != nil {
		log.Fatal(err)
	}
	if err := places.Add(kit.Entry{Alias: "Лягушкино", Type: "division", Ref: "d1"}); err != nil {
		log.Fatal(err)
	}
	kits = append(kits, struct {
		name string
		kit  *kit.Kit
	}{"places", places})

	// Compile both kits to directories and load them back.
	loaded := make([]*kit.Kit, len(kits))
	for i, e := range kits {
		dir, err := os.MkdirTemp("", "names-kit")
		if err != nil {
			log.Fatal(err)
		}
		if err := e.kit.Compile(dir); err != nil {
			log.Fatal(err)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		lk, err := kit.Load(ctx, dir)
		if err != nil {
			log.Fatal(err)
		}
		loaded[i] = lk
		if lk.Version() == "" {
			log.Fatalf("kit %s: empty version after load", e.name)
		}
	}

	// Host registry: the tiny base plus both kit overlays.
	var builtin []lexicon.BuiltinDict
	for _, lk := range loaded {
		if od, ok := lk.OverlayDict(); ok {
			builtin = append(builtin, od)
		}
	}
	reg, err := lexicon.Open(ctx, lexicon.Options{
		Kinds:   []lexicon.Kind{lexicon.KindBase, "morph"},
		Builtin: builtin,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = reg.Close() }()
	an := lexicon.NewAnalyzer(reg, textnorm.PreReform, lexicon.AnalyzerOptions{})

	// One pipeline per kit; each gazetteer holds only that kit's source.
	var results []ner.Result
	for _, lk := range loaded {
		p, err := lk.OpenPipeline(ctx, kit.PipelineConfig{Config: ner.Config{Analyzer: an}})
		if err != nil {
			log.Fatal(err)
		}
		res, err := p.Extract(ctx, ner.Doc{Text: "Мороза видели у Лягушкино"})
		if err != nil {
			log.Fatal(err)
		}
		results = append(results, res)
	}

	// Merge the two single-kit extractions into one result.
	merged := ner.MergeResults(results, ner.MergeConfig{})
	fmt.Println("merged spans:")
	for _, s := range merged.Spans {
		fmt.Printf("  %2d-%-3d %-8s %-12s normal=%s ref=%s\n", s.RuneStart, s.RuneEnd, s.Type, s.Surface,
			strings.Join(s.Normal, "|"), strings.Join(s.Refs, "|"))
	}
	fmt.Println("merged version:", merged.Version[:16]+"…")

	// Output:
	// merged spans:
	//    0-6   surname  Мороза       normal=Мороз ref=s1
	//   16-25  division Лягушкино    normal=Лягушкино ref=d1
	// merged version: a812fbf778edbc7c…
}
