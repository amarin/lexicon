# Library reference

> Russian version: [docs/ru/library.md](../ru/library.md).

The reference for the public API, package by package. What each part is
for, with runnable examples: [scenarios.md](scenarios.md). The godoc of every
symbol is the final word; this page groups them and states the contracts.

- [textnorm](#textnorm) — orthography and tokens, no dictionaries
- [lexicon](#lexicon) — dictionaries (`Registry`), `Profile`, `Analyzer`
- [basefetch](#basefetch) — download the base dictionary
- [gazetteer](#gazetteer) — host records compiled for matching *(0.2.0)*
- [rules](#rules) — hints, triggers, rule sets by document tags *(0.2.0)*
- [ner](#ner) — the extraction pipeline *(0.2.0)*
- [nertest](#nertest) — golden-set scoring *(0.2.0)*
- [dates](#dates) — dates from record columns *(0.5.0)*
- [Contracts](#contracts) — offsets, versions, concurrency, errors

## textnorm

`import "github.com/amarin/lexicon/textnorm"`

### Rule sets

```go
type Rules struct {
    Name, Version     string
    Letters           map[rune]string // after lower-casing and decomposition: ѣ→е, ѯ→кс
    KeepMarks         []rune          // precomposed letters kept intact: й
    DropFinalHardSign bool            // NormalizeWord drops a final ъ of every hyphen part
    Homoglyphs        map[rune]rune   // Latin look-alikes inside Cyrillic word parts
}
var Modern, PreReform Rules
```

`Modern` and `PreReform` must not be modified; build a new `Rules` value
with its own `Name` and `Version` to customise. Any table change needs a
new `Version` (it is part of `Analyzer.Version()`).

| Function | Result |
|---|---|
| `Orthography(r, s) string` | `s` for comparison: NFC, homoglyphs replaced, lower case, marks dropped (except `KeepMarks`), `Letters` applied; the final ъ stays |
| `NormalizeWord(r, w) string` | `Orthography` plus the final ъ rule: the form a word is indexed by |
| `ReformVariants(form) []string` | modern spellings of a pre-reform adjective ending in the order to try; nil when the ending is not pre-reform |

### Tokens

```go
func Tokenize(r Rules, input string) []Token
type Token struct {
    Raw         string    // input[Start:End]
    Form        string    // words: NormalizeWord(Raw); numbers: the digits; "" otherwise
    Start, End  int       // byte offsets in the input
    RuneStart   int       // code-point offsets
    RuneEnd     int
    Kind        TokenKind // TokenWord, TokenNumber, TokenPunct, TokenSymbol
    Script      Script    // words only: ScriptCyrillic, ScriptLatin, …
    Case        Case      // words only: CaseLower, CaseTitle, CaseUpper, …
    Dotted      bool      // word directly followed by '.'
    SentenceEnd bool      // '.', '!', '?', ';', '…', or last token before a blank line / U+2029
}
func SplitHyphen(t Token) []Token             // parts of a hyphenated word; nil otherwise
func UTF16Offsets(input string, byteOffs ...int) []int
```

Every token of the input is returned — words of any script, numbers,
punctuation, symbols. Token boundaries fall on grapheme clusters.
`UTF16Offsets` panics on an offset outside `[0, len(input)]`.

## lexicon

`import "github.com/amarin/lexicon"`

### Kinds and dictionary files

`Kind` is a string matching `[a-z][a-z0-9_]*`. The library defines
`KindBase` ("base": general morphology, the only kind whose predictions
are used) and `KindAbbrev` ("abbrev": abbreviation → full word); every
other kind is host-defined and declared in `Options.Kinds`.

A dictionary is named `<kind>.<name>`. In a directory it is a file
`<kind>.<name>.dat` (gomorphy binary, memory-mapped) or
`<kind>.<name>.tsv` (`lemma<TAB>wordform[<TAB>tags]`, built at load);
`ManifestPath(path)` is its optional provenance sidecar `<file>.meta`.

### Opening a registry

```go
func Open(ctx context.Context, o Options) (*Registry, error)

type Options struct {
    Dir          string        // <kind>.<name>.dat|tsv files; "" or missing = none; never created
    Base         []byte        // built-in base in gomorphy binary format, registered as BaseBuiltinName
    BaseManifest Manifest      // provenance of Base (the .meta basefetch writes, via ParseManifest)
    Builtin      []BuiltinDict // host dictionaries, registered after the base, in order
    Kinds        []Kind        // host kinds besides base and abbrev; nil = any valid kind
    State        StateStore    // enabled/disabled persistence; nil = in memory, all enabled
}

type BuiltinDict struct {
    Name     string // "<kind>.<name>"
    Kind     Kind   // "" = from the name
    Format   Format // FormatDat or FormatTSV
    Data     []byte // FormatDat data is used in place: do not modify it while the registry lives
    Manifest Manifest
}
```

Registry order: `base.*` files (or the built-in base), built-ins in order
(a file with the same name replaces a built-in in place), remaining files
by name. `Open` fails only on a state-store error, an unreadable directory,
an invalid `Options.Kinds` entry, or a built-in of an undeclared kind (a
programming error). A broken file, an undeclared kind, a duplicate name or
a dangling symlink is listed with `Entry.Error` and does not take part in
parsing.

### Registry

| Method | |
|---|---|
| `Parse(word, kinds) []Reading` | readings from enabled dictionaries of `kinds` (empty = all), in registry order: exact ones, or — when there are none — predictions of `base` dictionaries |
| `Inflect(word, kinds, from, want) []string` | *(0.3.0)* forms of `word` having every grammeme of `want`, from exact readings that have every grammeme of `from` (empty = any), in dictionaries of `kinds` (empty = all): distinct lower-case forms as stored (ё kept by the base), registry order, the closest form first; empty `want` = every form. Predicted readings are not inflected; nil when nothing matches or after `Close` |
| `List() []Entry` | copies of all entries, broken ones included |
| `Summary() string` | one line for host logs: `dictionaries: N of M enabled; base: yes; broken: K` |
| `Version() string` | identifies the enabled set and its contents |
| `SetEnabled(ctx, name, on) error` | store the state, swap in a new snapshot; `ErrUnknownDictionary` for an unknown name |
| `Reload(ctx) error` | rescan `Dir`, reopen everything, re-read the state, swap |
| `Close() error` | release dictionaries once in-flight calls finish; idempotent. Afterwards `Parse` and `Inflect` return nil, `List` is empty, `SetEnabled` and `Reload` fail with `ErrClosed` |

```go
type Entry struct {
    Name     string
    Kind     Kind
    Format   Format
    Origin   string   // OriginBuiltin or the file path
    Hash     string   // content hash, hex
    Enabled  bool
    Manifest Manifest // Source, License, Version, URL, GeneratedFrom, Extra
    Error    string   // load error; "" when loaded
}
type Reading struct {
    Normal, Tag string // lemma as stored (may contain ё); gomorphy tag, part of speech first
    Kind        Kind
    Dict        string
    Predicted   bool
}
type StateStore interface {
    Enabled(ctx context.Context) (map[string]bool, error) // no record = enabled
    SetEnabled(ctx context.Context, name string, on bool) error
}
```

`MemState` is the in-memory `StateStore`. `ParseManifest(r)` reads a
sidecar (`key: value` lines, `#` comments, case-insensitive keys);
`Manifest.WriteTo` writes one; `Manifest.String()` is a one-line summary.

`NumeralGrammemes(n) []string` *(0.3.0)* — the grammemes of a noun
after the count `n` in a nominative phrase, for `Inflect`'s `want`: 1, 21 →
`nomn sing`; 2–4, 22 → `gent sing`; 0, 5–20, 11–14 → `gent plur`
([scenario 22](scenarios.md#22-word-forms-and-number-agreement)).

### Profiles

```go
type Profile struct {
    Name      string            // cache key; unique per Analyzer; "" disables caching
    Kinds     []Kind            // dictionaries consulted; empty = all
    Grammemes map[Kind][]string // per kind: keep a reading only if its tag has one of these
}
```

A grammeme matches a whole tag token (gomorphy `HasGrammeme`; tokens are
split on `,`, space and `;`, covering OpenCorpora and UniMorph tags).

Profiles are host configuration and are not part of `Analyzer.Version()`.

### Analyzer

```go
func NewAnalyzer(d Dictionaries, r textnorm.Rules, opts AnalyzerOptions) *Analyzer
type AnalyzerOptions struct{ CacheSize int } // 0 = DefaultCacheSize (50 000), negative = no cache

func (a *Analyzer) Analyze(text string, p Profile, m Mode) []Term // ModeIndex or ModeFull
func (a *Analyzer) ParseQuery(q string, p Profile) Query
func (a *Analyzer) Version() string

type Dictionaries interface { // *Registry implements it; tests can pass a fake
    Parse(word string, kinds []Kind) []Reading
    Version() string
}
type Term struct {
    Token  textnorm.Token
    Form   string  // the form looked up; «с.» with its dot for a dotted abbreviation
    Lemmas []Lemma // none for punctuation and symbols
}
type Lemma struct {
    Text  string // normalized like words (textnorm.NormalizeWord)
    Flags Flag   // FlagAmbiguous, FlagPredicted, FlagUnknown, FlagAbbrev, FlagStop, FlagReform
    Tag   string // tag of the first reading that gave the lemma
    Kind  Kind   // "" for unknown lemmas
    Dict  string
}
type Query struct {
    Terms   []Term // complete words, as ModeIndex
    Partial *Term  // the last word when nothing follows it; nil otherwise
}
```

Lookup of one word: exact readings (then pre-reform ending variants, flag
`reform`); if all exact readings are service parts of speech (PREP, CONJ,
PRCL, INTJ; `Abbr` readings ignored) — a stop word; otherwise the profile
filters the readings; with no exact readings at all — base predictions
(`predicted`); nothing — the form itself (`unknown`). Several distinct
lemmas are all `ambiguous`. Dotted words are first looked up with their dot
in `abbrev` dictionaries, hyphenated words first whole; abbreviation
lookups ignore the profile's kinds.

`ModeIndex`: Cyrillic words and numbers only, stop words dropped, a
hyphenated word whole and by parts. `ModeFull`: exactly one term per token,
stop words kept with `FlagStop`, numbers and non-Cyrillic words `unknown`
without lookup, punctuation without lemmas. `Flag.String()` gives
`ambiguous,predicted,unknown,abbrev,stop,reform` names.

## basefetch

`import "github.com/amarin/lexicon/basefetch"`

```go
const DefaultName = "base.opencorpora.dat"
func Fetch(dst string) (version string, err error)
```

Downloads pymorphy2-dicts-ru, compiles it, and writes `dst` and its sidecar
`lexicon.ManifestPath(dst)` atomically (temporary file + rename). Needs
network access. This package pulls gomorphy's pymorphy loader and zap;
import it only where you fetch.

## gazetteer

`import "github.com/amarin/lexicon/gazetteer"` — *(0.2.0)*

Compiles aliases of host records into token tries and matches them against
analyzed text. It reports every match, overlapping ones included; choosing
between them is `ner`'s job. Imports only the root package and `textnorm`.

### Entries and sources

```go
type Entry struct {
    Alias     string            // surface text: «дер. Лягушкино», «СПб»
    Type      string            // host entity type: "surname", "division", …
    Ref       string            // opaque host key; aliases sharing a Ref are variants of one record
    Canonical string            // normal form of the record; Alias when empty
    Attrs     map[string]string // passthrough to spans
    Flags     EntryFlag         // RequiresContext, SurfaceOnly, CaseSensitive, Blocked
}
type Source interface {
    Name() string                                                // unique within a Gazetteer
    Version(ctx context.Context) (string, error)                 // cheap; unchanged = no recompilation
    Entries(ctx context.Context, yield func(Entry) error) error // stops at the first yield error
}
func NewTSVSource(name, path string) *TSVSource        // reads path on every Version/Entries call
func NewTSVSourceData(name string, data []byte) *TSVSource // in-memory, e.g. //go:embed
func NewSliceSource(name, version string, entries []Entry) *SliceSource
```

TSV: `type<TAB>ref<TAB>canonical<TAB>alias[<TAB>flags[<TAB>k=v;k=v]]`,
flags comma-separated (`requires_context,surface_only,case_sensitive,blocked`,
`ParseEntryFlags`); `#` lines are comments, `# key: value` lines (keys
`[a-z_]`) before the first entry form the manifest (`TSVSource.Manifest()`).
A line has 4 to 6 fields, each trimmed. Its `Version` is the sha256 of
the content — `NewTSVSource` reads and hashes the whole file on every call.
A bad line is skipped and returned as `*ParseErrors` after every good
entry — the builder puts it in the report; a line longer than 1 MiB fails
the whole source (`SourceReport.Err`). `Manifest()` is empty until the
first `Entries` call.

| Flag | Effect |
|---|---|
| `RequiresContext` | kept only when a hint or trigger supports the match |
| `SurfaceOnly` | no lemma key: matched by normalized form only |
| `CaseSensitive` | kept only when every word has the alias's letter case |
| `Blocked` | vetoes every match of the entry's type on the matched range, whatever its other flags |

### Gazetteer

```go
func New(ctx context.Context, cfg Config) (*Gazetteer, error)
type Config struct {
    Analyzer       Analyzer                   // *lexicon.Analyzer; its Version is part of every compiled source
    TypeProfiles   map[string]lexicon.Profile // profile per entry type
    DefaultProfile lexicon.Profile            // for other types
    Sources        []Source                   // compiled in order; unique non-empty names
}
```

| Method | |
|---|---|
| `Snapshot() *Snapshot` | the current compiled state, lock-free; hold it for one operation |
| `Refresh(ctx) ([]SourceReport, error)` | recompile the sources whose `Version` (or the analyzer version) changed; swap atomically |
| `RefreshSource(ctx, name) (SourceReport, error)` | recompile one source regardless of its version; `ErrUnknownSource` |
| `Canonical(key)`, `Expand(lemma)` | delegate to the current snapshot |

`New` fails on an invalid configuration or a cancelled `ctx` (it runs the
first `Refresh`); a failing source is in `Snapshot().Reports()`.
`Refresh` and `RefreshSource` are serialized, so a `Source` is never called
concurrently by one `Gazetteer`. `Refresh` also retries every source that
has never built; it returns reports of the sources it rebuilt or whose
`Version` failed. Each alias is analysed (`ModeFull`) with its
type's profile into a surface key and lemma keys — an ambiguous word
expands into combinations, at most `MaxLemmaKeys` (8) per alias.
`SourceReport` counts entries, aliases, lemma and surface keys, capped and
blocked aliases, skipped empty ones, the duration and non-fatal `Errors`;
`Err` is a fatal failure, after which the source keeps its previous data.

### Snapshot and matching

| Method | |
|---|---|
| `Match(tx *Text, out []Match) []Match` | append every alias match in `tx`; allocates only to grow `out` |
| `Version() string` | changes when a source is rebuilt from a new `Version` or with a new analyzer version (a forced `RefreshSource` of unchanged content keeps it) |
| `Reports() []SourceReport` | the last report of every source, in configuration order |
| `Canonical(key) []string` | canonical forms of the aliases whose lemma or surface key (space-joined) is `key` |
| `Expand(lemma) []string` | lemma keys of every variant group containing `lemma` — for query expansion |

Variant groups are aliases of one source sharing a `Ref`; aliases with an
empty `Ref` or without lemma keys (`SurfaceOnly`) are not in any group.
`Blocked` aliases are, and an ambiguous alias contributes every lemma
(`Expand("сталь")` → `[сталь стать]`). Keys are lower-case normalized
strings. `ner` does not use the groups: span `Normal` comes from
`Entry.Canonical`.

`Prepare(terms)` builds a `Text` from `Analyzer.Analyze(ModeFull)` terms.
A `Match` is content positions `[Start, End)` (words and numbers; map back
with `Text.TermIndex`), its `Kind` (`ByLemma`, `BySurface`) and the
`Aliases` whose key ended there. A match covers consecutive words only:
any punctuation or symbol between words breaks it (an abbreviation's own
dot does not).
Aliases and snapshots are shared and read-only.

## rules

`import "github.com/amarin/lexicon/rules"` — *(0.2.0)*

Rules as data, validated into an immutable `Book`. Imports
`go.yaml.in/yaml/v3`.

```go
func Load(r io.Reader) (File, error)              // errors say "<input>"
func LoadNamed(name string, r io.Reader) (File, error)
func LoadFile(path string) (File, error)          // .yaml, .yml or .json
func Compile(files ...File) (*Book, error)        // set names unique across files

type File struct {
    Meta map[string]string // `meta:` — source, license, version, url, generated_from
    Sets []RuleSet         // `sets:`
}
type RuleSet struct {
    Name     string    // `name:`
    When     []string  // `when:` — active when the document has ALL these tags; empty = always
    Hints    []Hint
    Triggers []Trigger
    Patterns []Pattern // `patterns:` (0.4)
}
```

One YAML document per file (JSON is valid YAML); unknown fields are
errors. Rule errors read `<file>:<line>: <message>`, `Compile` errors
`<file>:<line>: <set>/<rule>: <message>` (`hint 0`, `trigger 1`); a file
that cannot be opened (`rules: open …`) or is empty (`<file>: empty rule
file`) has no line.

| Hint field | YAML | Default | |
|---|---|---|---|
| `Lemma` | `lemma` | — | keyword lemma or form, alternatives with `\|` |
| `Dotted` | `dotted` | false | keyword must be followed by «.» |
| `Type` | `type` | — | span type it supports |
| `Dir` | `dir` | `right` | `right`, `left`, `both` |
| `Window` | `window` | 1 | distance in content words from the keyword to the span's edge, ≤ `MaxWindow` (8); 1 = right next to it |
| `Weight` | `weight` | 1 | added to the span's score |
| `Absorb` | `absorb` | false | extend an adjacent span over the keyword |

Hints have no `shape` and never affect trigger candidates (they run
first).

A `Trigger` has the same `lemma`, `dotted`, `type`, `weight`, `absorb`,
plus `dir` (`right` or `left`), `window` as a range (`N` = 1..N,
`"min..max"`), `shape` (`case`: `lower`/`title`/`upper`, `script`:
`cyrillic`/`latin`) and `stop_at` (`punct` implied, `stop`, `number`,
`latin`) restricting the words it covers, and `negative`. A trigger
proposes a `Candidate` over the covered words when no gazetteer span of
its type overlaps them, and otherwise boosts those spans; its `weight` is
added in both cases and `absorb` extends both over an adjacent keyword. A
`negative` trigger only subtracts its weight from overlapping gazetteer
spans. No candidate is proposed over a range overlapping a `Blocked` match
of the type.

**Patterns** *(0.4.0)* — sequences over terms and candidate spans
([scenario 23](scenarios.md#23-sequence-patterns)):

```go
type Pattern struct {
    Name     string    // `name:` — required, appears in evidence and Fact.Rule
    Elements []Element // `elements:`
    Actions  []Action  // `actions:` — exactly one of relabel, boost, label, emit each
}
type Element struct {
    Type, Lemma, Grammeme, Token string // alternatives with "|"
    Shape  Shape     // `shape: {case, script}`
    Not    *Element  // `not:` — type, lemma, grammeme, token, shape only
    Any    bool      // `any: true` — one term, no other condition
    Group  []Element // `group:` — no conditions next to it
    Repeat Repeat    // `repeat:` "?", "*", "+" — quoted in YAML
    Role   string    // `role:`
}
type Relabel struct { Role, Type string; Weight float32 } // role bound to a type element
type Boost   struct { Role string; Weight float32 }
type Label   struct { Role, Type string; Weight float32 } // role bound to a group or a term element
type Emit    struct { Kind string; Args map[string]string } // fact role → pattern role (a span)
```

`Weight` defaults to 1. `Compile` rejects: an element with no condition,
`any` with other conditions, a `group` with conditions, an unknown token
kind or shape, `not` with `role`/`repeat`/`group`/`any`/`not`, an action
on an unknown role, `relabel` on a role not bound to a `type` element,
`label` on a role bound to one, `boost` or an `emit` argument on a role
that is not a span. Errors read `<file>:<line>: <set>/pattern "<name>":
<message>` with the line of the offending element.

`Program`, `Lattice`, `LatticeSpan`, `Capture` and `PatternMatch` are what
`ner` runs patterns with; a host does not need them.

| `Book` method | |
|---|---|
| `Active(tags) Active` | hints, triggers and patterns of the sets whose `When` tags are all in `tags`, in file and set order; shared, do not modify |
| `Sets() []string` | set names in order |
| `Version() string` | changes when any rule or meta value changes |

Keywords are compared after `textnorm.NormalizeWord(textnorm.PreReform, …)`
and without a trailing dot, whatever orthography the document uses.

## ner

`import "github.com/amarin/lexicon/ner"` — *(0.2.0)*

```go
func New(cfg Config) (*Pipeline, error)
type Config struct {
    Analyzer           Analyzer                   // *lexicon.Analyzer
    Gazetteer          Gazetteer                  // *gazetteer.Gazetteer
    Rules              *rules.Book                // nil: no rules
    Profiles           map[string]lexicon.Profile // Doc.Profile → analyzer profile
    DefaultProfile     string
    Nesting            map[string][]string        // outer type → inner types allowed inside it
    Weights            Weights                    // DefaultWeights() when Surface, Lemma, Trigger are all 0
    MinLemmaMatchRunes int                        // drop one-word lemma-only matches of shorter aliases; 0 → 3
}
func (p *Pipeline) Extract(ctx context.Context, d Doc, opts ...Option) (Result, error)
func Explain() Option // fill Span.Evidence

type Doc struct {
    Text    string
    Profile string   // Config.DefaultProfile when empty; unknown → ErrUnknownProfile
    Tags    []string // select rule sets
    Types   []string // output filter, applied after resolution
}
type Result struct {
    Spans   []Span // by Start, then longer first, then a labelled span before its same-range part, then Type
    Facts   []Fact // from patterns (0.4); every argument is a span of this Result
    Version string // extractor, analyzer, gazetteer snapshot, rules, configuration
}
type Fact struct {
    Kind string
    Args map[string]int // fact role → index in Result.Spans
    Rule string         // pattern name
}
type Span struct {
    Start, End         int // bytes in Doc.Text; Doc.Text[Start:End] == Surface
    RuneStart, RuneEnd int // code points
    Surface, Type      string
    Normal             []string          // canonical forms; >1 when ambiguous
    Refs               []string          // gazetteer refs; empty for a candidate
    Attrs              map[string]string // entry attributes, conflicting keys dropped
    Flags              SpanFlag          // Ambiguous, Predicted, Abbrev, Candidate, Nested
    Score              float32
    Evidence           []string          // with Explain
    Alternatives       []Alternative     // losing types on the same range, best first
}
```

`Extract` runs: analysis (`ModeFull`) → gazetteer matches → filters
(`Blocked`, `CaseSensitive`, short lemma matches) → hints → triggers →
patterns → `RequiresContext` filter → scoring → weighted interval
scheduling (no crossing spans; nesting only for `Config.Nesting` pairs,
where a span created by a pattern `label` may also hold an inner span on
its own whole range) → the `Doc.Types` filter → facts. Score = (origin weight + `Types[type]`) × words +
`LengthBonus` × (words − 1) + hint/trigger evidence − `AmbiguityPenalty` ×
(max(distinct refs, distinct normal forms, 1) − 1), rounded to 1e-6;
candidates scoring 0 or below are dropped before resolution.
`DefaultWeights()` is surface 3, lemma 2, trigger 1, length bonus 0.5,
ambiguity penalty 0.25; it replaces `Config.Weights` only when `Surface`,
`Lemma` and `Trigger` are all 0 (keeping `Types`) — set one origin weight
and you set them all. A negative `MinLemmaMatchRunes` disables the short
lemma filter. An exact tie between types marks the span `Ambiguous` and
goes to the type name. `Span.Flags`: `Ambiguous` — several refs or normal
forms, a type tie, or a covered ambiguous abbreviation no rule absorbed
(homonymy of an ordinary word does not count); `Predicted` — a covered
word known only by predicted lemmas (not set on surface matches); `Abbrev`,
`Candidate`, `Nested`. A trigger candidate's `Normal` is the lower-case
lemma sequences of its words (the absorbed keyword excluded, at most
`gazetteer.MaxLemmaKeys`). A pattern-created span scores with the trigger
origin weight plus the action weights. The `Normal` of a labelled span with
nested parts joins the parts' first normal forms (other words: their
lemma). A span whose last word is a dotted abbreviation ends after the dot.
A labelled span is not a surface match, so it is `Predicted` when a
covered word has only predicted lemmas; with nested parts it takes
`Predicted` and the abbreviation `Ambiguous` only from the words outside
its parts ([scenario 24](scenarios.md#24-a-person-as-one-span)).

*(0.6.0)* `MergeResults(results []Result, cfg MergeConfig)
Result` merges the `Result`s of several pipelines run over the same
document, in the order given. One input passes through unchanged, including
its `Version`; zero inputs give an empty `Result`. Equivalent spans (same
range and type) coalesce: distinct refs and normal forms, the highest score,
the union of flags, `Ambiguous` when the refs or normal forms differ. Spans
that coexisted in an input stay compatible, disjoint spans coexist, and a
cross-result containment survives only for `MergeConfig.Nesting` pairs, the
inner span gaining `Nested`; other overlaps compete by score, then by the
earlier input and span position. A losing same-range span becomes an
`Alternative` of the highest-priority conflicting survivor, same-type
alternatives combine, and a survivor is `Ambiguous` when an alternative ties
its score. Facts are kept only when every argument is a surviving span of
the same range and type, with the argument indices rewritten to the merged
spans. Output spans are ordered by start, then longer first, then the
earliest input holding several of a same-range run. The merged `Version` is
`merge-3` over the ordered input versions and the nesting pairs; extraction
itself is untouched, so `ner.extractorVersion` is not bumped — hosts that
switch to merging recompute their stored spans of merged results (⚠
re-extract for merged results only).

`New` returns an error for a nil `Analyzer` or `Gazetteer` and for a
`DefaultProfile` missing from `Profiles`; it copies the host's maps.
`Extract` checks `ctx` between stages. It is linear in the document size
for rule books whose patterns have no unbounded repeat; an unbounded repeat
(`{any: true, repeat: "*"}`) costs time quadratic in the length of a
sentence ([scenario 23](scenarios.md#23-sequence-patterns)).

## nertest

`import "github.com/amarin/lexicon/nertest"` — *(0.2.0)*

```go
type Case struct {
    ID      string            `json:"id,omitempty"`      // "line<N>" when missing
    Text    string            `json:"text"`
    Profile string            `json:"profile,omitempty"`
    Tags    []string          `json:"tags,omitempty"`
    Spans   []Gold            `json:"spans"`
    Context map[string]string `json:"context,omitempty"` // host data, ignored unless WithTags
}
type Gold struct {
    Text       string `json:"text"`
    Type       string `json:"type"`
    Occurrence int    `json:"occurrence,omitempty"` // 1-based, default 1
}
func LoadCases(r io.Reader) ([]Case, error) // JSON lines; blank lines skipped; unknown fields are errors
func LoadCasesFile(path string) ([]Case, error)
func Run(ctx context.Context, ex Extractor, cases []Case, opts ...Option) (*Report, error)
func WithTags(f func(Case) []string) Option // extra tags for the extraction only
```

`Extractor` is anything with `ner.Pipeline`'s `Extract`. `Report` has
`Cases`, `Types map[string]*TypeScore` (`Strict` — exact bytes and type,
`Partial` — overlap and type; each `Counts{TP, FP, FN}` with
`Precision()`, `Recall()`, `F1()`) and `Failures` (strict `missed` and
`spurious` spans). `Report.Write(w)` prints the table and failures;
`Report.Check(minPrecision, minRecall)` returns one message per failed
threshold, e.g. `surname: strict recall 0.500 < 0.900`.

`Run` scores every output span, `Nested` and `Candidate` ones included;
it cannot set `Doc.Types` and stops at the first `Extract` error.
`LoadCases` also rejects gold spans with empty text or type, and lines
over 4 MiB.

## dates

`import "github.com/amarin/lexicon/dates"` — imports only `textnorm`.

- `Month(word string) (int, bool)` — month number 1..12 from a month word:
  nominative and genitive, abbreviations with or without a dot («янв.»,
  «сент.»), pre-reform spelling («іюня», «генваря», «ѳевраля»), any case.
- `Date{Year, Month, Day int; YearFromContext bool}`.
- `Parse(text string, ctxYear int) (Date, bool)` — «21 янв.», «21 генваря
  1883 года», «21-го января», «21.01», «21.01.1884». Optional «г.»/«года»
  suffix. The year from the text wins; otherwise `ctxYear` (0 = none, then
  a date without a year fails) and `YearFromContext` is set. Years are four
  digits, 1000..9999. Numeric forms are day.month[.year] with `.`, `/` or
  `-` as the separator. Invalid calendar dates, including 29 February in a
  non-leap year, and anything unparsable return `ok=false`. Never panics.
  Dates are taken as written: no Julian/Gregorian conversion.

## kit

`import "github.com/amarin/lexicon/kit"` — *(0.6.0)* — imports
`lexicon`, `gazetteer`, `rules`, `ner` and the gomorphy `morphology`
package. A kit is a directory: `manifest.json` (name, format, content
version, per-component SHA-256), the required `gazetteer.tsv`, at most one
dictionary component — `overlay.dat` (overlay mode) or `base.dat` (Dense
mode, mutually exclusive) — and optional `rules.yaml`, `profiles.yaml`,
`nesting.yaml`.

```go
func New(ctx context.Context, cfg Config) (*Kit, error)
func Load(ctx context.Context, dir string) (*Kit, error)
func LoadFS(ctx context.Context, fsys fs.FS, dir string) // disk or //go:embed

type Config struct {
    Name, BasePath, KitPath, DonorPath string // extend a kit, build on a base, copy forms from a donor
    Dense bool                               // one standalone base.dat instead of overlay.dat
    Rules    []rules.File
    Profiles map[string]lexicon.Profile
    Nesting  map[string][]string
}

type Entry = gazetteer.Entry
type Form struct{ Word, Tag string }

func (k *Kit) Add(e Entry) error                     // reject an entry that cannot TSV round-trip
func (k *Kit) Entries() []Entry
func (k *Kit) Covered(lemma string, forms ...string) bool
func (k *Kit) AddForms(lemma, tag string, forms ...Form) error
func (k *Kit) CopyForms(lemma string) error          // whole paradigms from the donor
func (k *Kit) Validate(ctx context.Context, fixtures []Fixture, opts ValidateOptions) (*ValidateReport, error)
func (k *Kit) Compile(dir string) error

type Fixture struct{ Doc, Profile string; Expectations []Expectation }
type Expectation struct{ EntryIndex, Start, End int } // half-open byte range
type ValidateReport struct{ Fails []FailedExpectation }

func (k *Kit) OverlayDict() (lexicon.BuiltinDict, bool) // name "morph.<kit-name>", kind "morph"
func (k *Kit) BaseDict() ([]byte, bool)                 // Dense bytes for lexicon.Options.Base
func (k *Kit) GazetteerSource() gazetteer.Source        // named "kit:<kit-name>"
func (k *Kit) Rules() []rules.File
func (k *Kit) RulesBook() (*rules.Book, error)
func (k *Kit) Profiles() map[string]lexicon.Profile
func (k *Kit) Nesting() map[string][]string
func (k *Kit) Manifest() Manifest                        // copy of the verified manifest
func (k *Kit) Version() string                           // verified content version

type PipelineConfig struct {
    Config       ner.Config      // Gazetteer must be nil
    Sources      []gazetteer.Source
    TypeProfiles map[string]lexicon.Profile
    DefaultProfile lexicon.Profile
}
func (k *Kit) OpenPipeline(ctx context.Context, cfg PipelineConfig) (*ner.Pipeline, error)
```

Authoring: `New` starts a kit; `KitPath` inherits the compiled kit's
entries, overlay (or Dense base) and optional components — a Dense kit and
`BasePath` together are a creation error. `Add` appends an entry (an empty
canonical defaults to the alias); `AddForms` and `CopyForms` stage word
forms that `Compile` writes to `overlay.dat` (or into `base.dat` in Dense
mode). `Validate` checks fixture documents against the staged state with a
kit-local analyzer; it writes no files and leaves the authoring state
untouched. `Compile` stages and verifies all components, then publishes
them with `manifest.json` last. The previous kit remains loadable if
preparation fails or publication rolls back successfully. If rollback
fails, the error names the backup directory. Multiple input rule files
produce one `rules.yaml` with all their sets in order. The content version is `sha256:` over the format, the kit name and the
per-file digests — raw SHA-256 for text files, `ContentHash` for
dictionaries, so recompiling the same state gives the same version even
though the `.dat` bytes differ by build metadata.

Loading: `Load`/`LoadFS` verify every component checksum and recompute the
content version before exposing anything; an invalid, missing or mismatched
component is an error naming it, and unlisted files are ignored.
`Manifest()` returns a copy of the verified manifest.

**Concurrent publication.** In one Go process, `Load` waits for the
publication phase of `Compile` to finish. `LoadFS` calls the supplied
filesystem directly. Pass an immutable filesystem, such as an embedded
kit, or coordinate updates in the caller.

When several processes share a mutable kit directory, all of them must
participate in the same external lock. For example, keep a lock file
outside the kit directory, take an exclusive lock for the entire
`Compile` call, and a shared lock for the entire `Load` or `LoadFS` call.
Alternatively, publish each build to a separate immutable directory.
Resolve the selected version to a concrete directory once per load and
retain that directory until its readers finish. A lock does not restore
files if a process is stopped midway through publication.

`OpenPipeline` rejects a prebuilt `ner.Gazetteer`, appends the kit source to
a clone of the host's sources, uses the kit rule book when the host book is
`nil` (two books is an error), merges the named profiles and nesting — equal
duplicates are fine, a conflicting key or a shared non-empty `Profile.Name`
with different effective filters is an error — and returns the pipeline. The kit
dictionary must be attached to the host registry (`Options.Builtin` plus
`morph` in `Options.Kinds` for the overlay, `Options.Base` for a Dense kit)
before extraction.

## Contracts

- **Offsets.** Offsets refer to the input exactly as passed: byte and
  code-point offsets on every token, boundaries on grapheme clusters,
  `input[Start:End] == Raw`. Offsets never refer to a normalized string.
- **Versions.** `Analyzer.Version()` = `analyzer-<N>/<rules name>-<rules
  version>/<Registry.Version()>`. Library changes that alter forms or terms
  bump `Rules.Version` or the analyzer version; store the value with
  derived data and rebuild when it changes
  ([scenario 13](scenarios.md#13-know-when-to-reindex)).
  `ner.Result.Version` does the same for extracted spans: it covers the
  extractor version, `Analyzer.Version()`, the gazetteer
  `Snapshot.Version()`, `Book.Version()` and the pipeline configuration.
- **Concurrency.** `Registry` and `Analyzer` are safe for concurrent use.
  `Parse` never locks; `SetEnabled`, `Reload` and `Close` swap snapshots
  atomically and close old dictionaries after in-flight calls.
  `Gazetteer`, `Snapshot`, `Book` and `Pipeline` are safe for concurrent
  use too: `Refresh` swaps gazetteer snapshots atomically, and each
  `Extract` pins one snapshot (only the snapshot — the analyzer and its
  registry stay live).
- **Files.** Replace dictionary files atomically (temporary file + rename):
  `.dat` files are memory-mapped.
- **Errors, no logging.** Packages return errors and expose state
  (`List`, `Summary`); the host logs.
- **Marking up only.** lexicon never links a span to host data, stores
  annotations or serves HTTP/MCP.

## Event evidence

Unreleased. Compile a record engine with a base analyzer, dictionary
sources and an optional fs.FS. The engine builds its own gazetteer and NER
pipeline. The caller owns the source registry. On record.ErrStale compile
a fresh engine and repeat the request. Version() reads the pinned identities
of analysis, NER and record rules. Compare input revisions independently.

A record.Request requires an Event (ID, Kind, Revision) and ordered fields
with unique IDs, Kind, Revision and verbatim Text. Citation.Ranges uses
half-open bytes; spans in Mentions refer to field-local bytes and code
points. Document is the default full citation, even with Focus. Use Mentions
and Facts for scoped output. Without a Citation each field runs independently.
Known references are checked; the current stage returns local NER evidence,
not derived cross-field roles or calendar estimates.

An optional record.yaml (version 1) maps fields to ordered lists of YAML
books by field kind. A field list replaces the base book. A witness selector
(field, heading, join) adds competing Candidates while preserving places.
Mention.Parts holds local links. A blocked surname reading is reported for
eligible geographic conflicts. Rebuild the engine to activate changes.

An optional token.yaml configures the isolated analyzer. record.LoadTokenProfile
reads one strict document. Analyzer.WithTokenProfile copies it, including
nested lists. Nil restores the base rules. Use the same profile when building
and querying a profiled index. The host can keep the search analyzer unchanged.

```yaml
version: 1
marks:
  - {open: '(', suffix: '?)', after: [status], follow: title, enclosing: person}
split:
  - {prefixes: [widow], min_letters: 3}
```

Marks require a single space on either side of the bracketed word.
Keep the full source; a marked person has an uncertain reading and its
inner token retains the original letters. Splits require a listed prefix
and a title-case suffix. The dictionary host controls the lists.

### Record participants and computed values

Place events.yaml at the bundle root and compile again after edits. See
[the executable metric profile](../../record/profiles/metric/events.yaml) and
[the Go request](../../record/program_test.go). Version 1 declares typed
fact signatures in kinds, unit expressions in units and ordered rules in rules.
The roles phase binds participants, facts reads roles, and derive consumes
prior facts. Use a named who capture for a slot. Scope a selector to field,
section or event and use count: 1 to require a unique entity. Inspect Issues
and Observations for unresolved readings. Proposed roles and local unnamed
entities apply to one request. Focus retains supporting context.

Supply a day-precision date via Known.Values with its field ID, calendar
(julian or gregorian) and precision. A bare age needs a configured default.
ApproxFrom and ApproxTo describe subtraction. The completed-unit interval
uses inclusive endpoints and a forward calendar check. Fractional months
use the preceding calendar month and omit the completed-unit interval.

### Sealed record profiles (unreleased)

Use [metric.Bundle()](../../record/profiles/metric/profile.go) or a directory
with the same layout. Pass the host's ordered person files as
`FieldBooks["deceased"]`. The prelude in record.yaml runs children.yaml before
those files. Other host books run as supplied. The profile expects the
host's person types, names, dictionaries and field kinds in events.yaml.
For an external directory, regenerate manifest.yaml after editing. Set
version to 1 and map each input path in files to its lowercase SHA-256
over the exact bytes, including fixtures. Optional analyzer and ner keys
pin the corresponding Engine.Version values. Distribute this manifest
through a trusted channel. Its checksum detects mismatches, not authorship.

Registry.Activate validates the manifest, compiles privately and publishes
on success. Pin Registry.Current once per request and handle nil before the
first activation. Keep the previous configuration and its source versions
for rollback. Reactivate it and recompute affected records. Compile accepts
unsealed legacy bundles unless RequireManifest is set. Result.Snapshot
identifies bundle, extractor, dictionary and input revisions. A rules-only
edit changes Rules. A field book edit also changes NER. A token change
invalidates the record analyzer, field spans and derived readings. Keep the
host's search analyzer separate. Focus evaluates the full event to preserve
absence and cardinality checks, projects facts and retains supporting context.

A slot can use doubt to accept a bounded transcription without a dictionary
hit. The first role evidence item covers the reading, the second covers the
source annotation. Both use half-open, field-local byte and rune ranges.
Propagate Uncertain when presenting derived facts. Keep review separate
from accepting identities. A selector with count: 1 and a positive limit
reports limit_exceeded above that number of eligible entities. The global
execution budget still aborts the request. Use labels keyed by declared kind
to display new facts. Fall back to Kind and show Args, Rule and Evidence.

### Reviewing assignments before import

Use Known.Revision for the host decision snapshot. Refer to a field instance
by Assignment.Field and to evidence by Known.Mentions IDs. Supplying several
identities at identical offsets produces ambiguous_identity until a decision
resolves them. At a single-valued selector, a confirmed assignment takes
priority. Lists retain distinct participants, collect their supporting IDs
and exclude rejected bindings within the selected scope. Inspect Uncertain on
the fact itself, including links generated by each.

When two readings must travel together, set Known.Alternatives to a list
of complete, mutually exclusive groups of assignment IDs. For example,
`[][]string{{"subject-a", "parent-a"}, {"subject-b", "parent-b"}}` permits
only those two pairings. Unlisted roles are shared. Confirmations outside a
group and rejections inside it remove that group. A surviving single reading
returns directly. Multiple possible readings appear in Result.Alternatives.
Inspect each conditional Result separately. More than 64 groups or a smaller
configured execution budget produces limit_exceeded. The host supplies these
correlations. Lexicon does not infer a pairing merely from list order.

A Fact ID hashes the event ID, producer namespace, kind, arguments and
polarity or uncertainty. Store the event revision and version alongside it.
Recompute cached record proposals after moving to record-v5. NER arguments
of type mention refer to the field-local mention, with the original rule in
Proofs. A focused request retains context for audit and filters unrelated
diagnostics and facts. References into citations and known mentions use
Unicode 17 extended grapheme boundaries.

### Refining a list role with dictionary evidence

In a version 1 `mode: list` matcher, classes are tried in YAML order.
A class can require both a prefix pattern and the attributes of one NER
part. Put explicit wording first. For example, the metric godparents list
ends with these two entries:

```yaml
        - {part: given_name, attrs: {gender: female}, role: godmother}
        - {part: given_name, attrs: {gender: male}, role: godfather}
```

The part must lie entirely inside the current participant in the same field.
Exactly one mention of that type must be present. All configured attributes
must match it. Unknown gender, two given names or a surname alone leave the
generic role when no other class applies. The nested reference is included
in the proposed role's evidence. This reading is a proposal for that record.

Send confirmed decisions in Known.Roles with Known.Mentions pointing to the
exact byte range. A competing dictionary class keeps the host decision and
adds role_disagreement with both readings. The library never updates the host.
The profile also emits reading_note for an editorial word in parentheses
before a standalone deceased name. Present the note for review without
creating another death. Deploy a build supporting part and attrs before
enabling this YAML; for later edits reseal events.yaml and activate again.

A list entry can omit pattern when both part and attrs are present. Without
part, the existing nonempty prefix matcher still applies. Multiple classes
use the first match. In the bundled profile an explicit title has priority
over dictionary evidence. A missing gender does not establish a role from
order. Use the same host's name dictionary during compilation and extraction.
For sealed profiles, update the events.yaml hash in manifest.yaml after an
edit. Rule changes require re-extracting affected records. The record-only
matcher does not alter indexed vocabulary.
