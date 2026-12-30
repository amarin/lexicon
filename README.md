# lexicon

**lexicon** is a Go library for analyzing Russian text and extracting named
entities with dictionaries, rules and morphology. It needs no ML models, no
LLMs and no external services.

It gives you a single analysis pipeline that works the same way whether you
are building a search index, parsing a user query or marking up entities in
a document:

- **Normalization** *(0.1.0)*. Modern and pre-reform orthography (ѣ, і,
  ѳ, final ъ), Latin/Cyrillic homoglyph repair for OCR and typed input, and
  tokenization whose byte, rune and UTF-16 offsets always point back into
  the original text.
- **Morphology** *(0.1.0)*. Lemmatization through
  [gomorphy](https://github.com/amarin/gomorphy), with a separate dictionary
  profile for each field (names, places, general vocabulary); pre-reform
  adjective endings and abbreviations of records; search-index terms,
  search-query parsing and per-token markup from one analyzer; word forms
  by grammemes and agreement with a count («5 уездов») *(0.3.0)*.
- **Dictionary NER** *(0.2.0)*. Multi-word aliases matched by
  lemmas or surface forms, variant groups, abbreviation hints, trigger
  words, and rule sets switched on by document tags; sequence patterns that
  retype, create and group spans — a person as one span over its name parts —
  and emit facts *(0.4.0)*. Overlapping matches are resolved, and every span can
  explain why it was produced. A golden-set harness measures precision and
  recall per entity type.
- **Dates** *(0.5.0)*. The `dates` package reads dates from
  parish records — «21 генваря 1883», «3 сент.», «21.01» — with pre-reform
  month spelling and a context year for dates written without one.
- **Classification kits** *(0.6.0)*. The `kit` package packages a
  domain — gazetteer entries, word forms, rules, profiles, nesting — into a
  directory you author, validate, ship and load back; `ner.MergeResults`
  merges the extraction results of several pipelines over the same document.
- **Record extraction** *(0.7, unreleased)*. The [record engine](docs/en/library.md#event-evidence)
  connects participants across fields, retains uncertain readings and
  derives birth intervals from ages. See the [example](examples/record/main.go)
  and the [parish register profile](record/profiles/metric/).
- **Dictionaries as data.** Morphology dictionaries are gomorphy `.dat` or
  TSV files with provenance manifests, switched on and off and hot-reloaded
  without locking readers *(0.1.0)*. Gazetteers as TSV and rules as YAML,
  rebuilt one source in milliseconds and swapped in atomically *(0.2.0)*.

What each feature is for, how to use it and since which version:
[usage scenarios](docs/en/scenarios.md) ([по-русски](docs/ru/scenarios.md)).

## Use cases

- Search engines that need matching normalization at index time and at
  query time *(0.1.0)*
- Entity extraction from archival and historical documents (parish
  registers, censuses, letters) — the text analysis *(0.1.0)*, dictionary
  NER *(0.2.0)*
- Genealogy and digital-humanities tools
- Pre-annotation of text before human review, or a lightweight provider
  inside a larger NER pipeline — per-token markup *(0.1.0)*, entity spans
  *(0.2.0)*
- Domain-specific NER where you control the entity types and dictionaries
  *(0.2.0)*

lexicon only marks up text. It does not link the spans it finds to your
data: resolving a mention to a specific person or place, storing the
annotations and exposing an HTTP or MCP API are left to the host application.

## Status

0.1.0 is released: text analysis — `textnorm` orthography and
tokenization, the dictionary `Registry`, and the `Analyzer` (`ModeIndex`,
`ModeFull`, `ParseQuery`), plus `basefetch` and the `lexicon` CLI.

0.2.0 is released: dictionary NER — `gazetteer`, `rules`, `ner`, `nertest`,
and the `lexicon extract`/`lexicon golden` CLI commands, with rule sets
scoped by document tags (`When`, `Book.Active`).

0.3.0 is released: word forms by grammemes — `Registry.Inflect` and
`NumeralGrammemes`.

0.4.0 is released: sequence patterns in rule sets — a person as one span
over its name parts — and facts (`Result.Facts`); a span ending in a dotted
abbreviation includes the dot (hosts re-extract).

0.6.0 adds the `kit` package — classification kits
authored, validated, compiled to a directory and loaded back — and
`ner.MergeResults`, which merges the results of several pipelines over the
same document. What is next: the [roadmap](docs/todo.md).

## Installation

```bash
go get github.com/amarin/lexicon
```

lexicon requires [gomorphy](https://github.com/amarin/gomorphy) v1.3.0 or
later. It ships no dictionary data: fetch the OpenCorpora base dictionary
with the CLI (network access, ~15 MB, CC BY-SA 4.0 — see Attribution) —

```bash
go run github.com/amarin/lexicon/cmd/lexicon dicts fetch
```

— or supply your own base bytes through `Options.Base`. Requirements, what
each package pulls into your binary, platforms:
[installation](docs/en/installation.md).

## Usage

```go
reg, err := lexicon.Open(ctx, lexicon.Options{
	Dir:     "/var/lib/app/dicts",                              // base.opencorpora.dat, surname.parish.tsv, ...
	Builtin: []lexicon.BuiltinDict{abbrevs},                    // host data, e.g. //go:embed
	Kinds:   []lexicon.Kind{"surname", "given", "patronymic"}, // the host's own dictionary kinds
})
if err != nil { ... }
defer reg.Close()

a := lexicon.NewAnalyzer(reg, textnorm.PreReform, lexicon.AnalyzerOptions{})
name := lexicon.Profile{
	Name:      "name",
	Kinds:     []lexicon.Kind{lexicon.KindBase, "surname", "given", "patronymic"},
	Grammemes: map[lexicon.Kind][]string{lexicon.KindBase: {"Name", "Surn", "Patr"}},
}
terms := a.Analyze("Кузнецова Ивана", name, lexicon.ModeIndex) // index terms with lemmas
query := a.ParseQuery("Кузнецов", name)                         // for a search box
version := a.Version() // store with derived data; rebuild when it changes
```

Dictionary NER *(0.2.0)* on the same analyzer:

```go
text := lexicon.Profile{Name: "text"} // all dictionaries
gz, err := gazetteer.New(ctx, gazetteer.Config{
	Analyzer: a, DefaultProfile: text,
	Sources:  []gazetteer.Source{gazetteer.NewTSVSource("places", "place.tsv")}, // type, ref, canonical, alias
})
rf, err := rules.LoadFile("place.yaml") // hints, triggers, rule sets by document tags
book, err := rules.Compile(rf)
p, err := ner.New(ner.Config{Analyzer: a, Gazetteer: gz, Rules: book,
	Profiles: map[string]lexicon.Profile{"text": text}, DefaultProfile: "text"})
res, err := p.Extract(ctx, ner.Doc{Text: "из деревни Лягушкино Боровского уезда", Tags: []string{"period:pre1917"}})
// res.Spans: offsets, type, host refs, normal forms, flags; res.Version to store
```

Runnable programs for every scenario, most with no download:
[examples/](examples/README.md) (`go run ./examples/index`, `go run
./examples/ner`).

Replace dictionary files atomically (write a temporary file, rename), then call
`reg.Reload(ctx)`: `.dat` files are memory-mapped.

## CLI

```bash
go run ./cmd/lexicon dicts fetch                      # base dictionary into ~/.local/share/lexicon/dicts
go run ./cmd/lexicon dicts list
go run ./cmd/lexicon analyze --ortho prereform "Кр-нин с. Покровскаго, 1834 г."
go run ./cmd/lexicon analyze --mode full --profile 'name:base[Name|Surn|Patr],surname' "У Ивана сын Петр"
go run ./cmd/lexicon extract --gazetteer place.tsv --rules place.yaml "деревня Покровское"  # 0.2.0
go run ./cmd/lexicon golden --gazetteer place.tsv --rules place.yaml --cases cases.jsonl    # 0.2.0
```

Flags, output format and sample output: [CLI](docs/en/cli.md).

## Attribution

lexicon ships no dictionary data. The base dictionary fetched by `basefetch` is
built from [OpenCorpora](http://opencorpora.org) data (via pymorphy2-dicts-ru),
distributed under CC BY-SA; hosts that distribute it must attribute it — the
provenance is in `Entry.Manifest` (`lexicon dicts list`).

## Documentation

User documentation is in English and Russian; project documents are in
English only. Index: [docs/en/index.md](docs/en/index.md),
[docs/ru/index.md](docs/ru/index.md).

| Document | English | Русский |
|---|---|---|
| Usage scenarios: what each feature is for, since which version | [docs/en/scenarios.md](docs/en/scenarios.md) | [docs/ru/scenarios.md](docs/ru/scenarios.md) |
| Installation | [docs/en/installation.md](docs/en/installation.md) | [docs/ru/installation.md](docs/ru/installation.md) |
| CLI: `analyze`, `dicts list`, `dicts fetch`, `extract`, `golden` | [docs/en/cli.md](docs/en/cli.md) | [docs/ru/cli.md](docs/ru/cli.md) |
| Library reference: packages, types, contracts | [docs/en/library.md](docs/en/library.md) | [docs/ru/library.md](docs/ru/library.md) |
| Runnable examples | [examples/](examples/README.md) | — |
| Roadmap and open questions | [docs/todo.md](docs/todo.md) | — |
| Design spec, implementation plans and write-ups | [docs/en/index.md](docs/en/index.md#project-english-only) | — |
| Release history | [CHANGELOG.md](CHANGELOG.md) | — |

## Development

See [AGENTS.md](AGENTS.md).
