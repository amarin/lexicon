# Справочник по библиотеке

> English version: [docs/en/library.md](../en/library.md).

Справочник по публичному API, по пакетам. Зачем нужна каждая часть и
работающие примеры — в [scenarios.md](scenarios.md). Последнее слово за
godoc каждого символа; эта страница группирует их и фиксирует контракты.

- [textnorm](#textnorm) — орфография и токены, без словарей
- [lexicon](#lexicon) — словари (`Registry`), `Profile`, `Analyzer`
- [basefetch](#basefetch) — скачивание базового словаря
- [gazetteer](#gazetteer) — записи хоста, скомпилированные для сопоставления *(0.2.0)*
- [rules](#rules) — подсказки, триггеры, наборы правил по тегам документа *(0.2.0)*
- [ner](#ner) — конвейер извлечения *(0.2.0)*
- [nertest](#nertest) — оценка на эталонном наборе *(0.2.0)*
- [dates](#dates) — даты из граф записей *(0.5.0)*
- [Контракты](#контракты) — смещения, версии, конкурентность, ошибки

## textnorm

`import "github.com/amarin/lexicon/textnorm"`

### Наборы правил

```go
type Rules struct {
    Name, Version     string
    Letters           map[rune]string // после нижнего регистра и декомпозиции: ѣ→е, ѯ→кс
    KeepMarks         []rune          // составные буквы, которые не разбираются: й
    DropFinalHardSign bool            // NormalizeWord удаляет конечный ъ каждой части через дефис
    Homoglyphs        map[rune]rune   // похожие латинские буквы в кириллических частях слова
}
var Modern, PreReform Rules
```

`Modern` и `PreReform` менять нельзя; для своих правил создайте новое
значение `Rules` со своими `Name` и `Version`. Любое изменение таблицы
требует новой `Version` (она входит в `Analyzer.Version()`).

| Функция | Результат |
|---|---|
| `Orthography(r, s) string` | `s` для сравнения: NFC, гомоглифы заменены, нижний регистр, диакритика удалена (кроме `KeepMarks`), применены `Letters`; конечный ъ остаётся |
| `NormalizeWord(r, w) string` | `Orthography` плюс правило конечного ъ: форма, по которой слово индексируется |
| `ReformVariants(form) []string` | современные написания дореформенного окончания прилагательного в порядке перебора; nil, если окончание не дореформенное |

### Токены

```go
func Tokenize(r Rules, input string) []Token
type Token struct {
    Raw         string    // input[Start:End]
    Form        string    // слова: NormalizeWord(Raw); числа: цифры; иначе ""
    Start, End  int       // байтовые смещения во входе
    RuneStart   int       // смещения в кодовых точках
    RuneEnd     int
    Kind        TokenKind // TokenWord, TokenNumber, TokenPunct, TokenSymbol
    Script      Script    // только слова: ScriptCyrillic, ScriptLatin, …
    Case        Case      // только слова: CaseLower, CaseTitle, CaseUpper, …
    Dotted      bool      // сразу за словом идёт '.'
    SentenceEnd bool      // '.', '!', '?', ';', '…' или последний токен перед пустой строкой / U+2029
}
func SplitHyphen(t Token) []Token             // части слова через дефис; иначе nil
func UTF16Offsets(input string, byteOffs ...int) []int
```

Возвращаются все токены входа — слова любой письменности, числа,
пунктуация, символы. Границы токенов проходят по графемным кластерам.
`UTF16Offsets` паникует на смещении вне `[0, len(input)]`.

## lexicon

`import "github.com/amarin/lexicon"`

### Виды и файлы словарей

`Kind` — строка вида `[a-z][a-z0-9_]*`. Библиотека определяет `KindBase`
("base": общая морфология, единственный вид, чьи предсказания
используются) и `KindAbbrev` ("abbrev": сокращение → полное слово); все
остальные виды задаёт хост и объявляет в `Options.Kinds`.

Словарь называется `<kind>.<name>`. В каталоге это файл `<kind>.<name>.dat`
(бинарный формат gomorphy, отображается в память) или `<kind>.<name>.tsv`
(`lemma<TAB>wordform[<TAB>tags]`, собирается при загрузке);
`ManifestPath(path)` — путь его необязательного файла происхождения
`<file>.meta`.

### Открытие реестра

```go
func Open(ctx context.Context, o Options) (*Registry, error)

type Options struct {
    Dir          string        // файлы <kind>.<name>.dat|tsv; "" или нет каталога — нет файлов; не создаётся
    Base         []byte        // встроенная база в бинарном формате gomorphy, регистрируется как BaseBuiltinName
    BaseManifest Manifest      // происхождение Base (.meta от basefetch, через ParseManifest)
    Builtin      []BuiltinDict // словари хоста, регистрируются после базы по порядку
    Kinds        []Kind        // виды хоста помимо base и abbrev; nil — любой допустимый вид
    State        StateStore    // хранение вкл/выкл; nil — в памяти, всё включено
}

type BuiltinDict struct {
    Name     string // "<kind>.<name>"
    Kind     Kind   // "" — взять из имени
    Format   Format // FormatDat или FormatTSV
    Data     []byte // данные FormatDat используются на месте: не меняйте их, пока жив реестр
    Manifest Manifest
}
```

Порядок реестра: файлы `base.*` (или встроенная база), встроенные словари
по порядку (файл с тем же именем заменяет встроенный на его месте),
остальные файлы по имени. `Open` падает только при ошибке хранилища
состояния, нечитаемом каталоге, недопустимом элементе `Options.Kinds` или
встроенном словаре необъявленного вида (ошибка программиста). Испорченный
файл, необъявленный вид, повтор имени или битая символическая ссылка
выводятся с `Entry.Error` и в разборе не участвуют.

### Registry

| Метод | |
|---|---|
| `Parse(word, kinds) []Reading` | разборы из включённых словарей видов `kinds` (пусто — все) в порядке реестра: точные, а если их нет — предсказания словарей `base` |
| `Inflect(word, kinds, from, want) []string` | *(0.3.0)* формы слова `word` со всеми граммемами из `want` — от точных разборов, у которых есть все граммемы из `from` (пусто — любой), в словарях видов `kinds` (пусто — все): различные формы строчными буквами, как в словаре (база хранит ё), в порядке реестра, ближайшая форма первой; пустой `want` — все формы. Предсказанные разборы не склоняются; nil, когда ничего не найдено и после `Close` |
| `List() []Entry` | копии всех записей, включая сломанные |
| `Summary() string` | строка для логов хоста: `dictionaries: N of M enabled; base: yes; broken: K` |
| `Version() string` | идентифицирует набор включённых словарей и их содержимое |
| `SetEnabled(ctx, name, on) error` | сохранить состояние, подменить снимок; `ErrUnknownDictionary` для неизвестного имени |
| `Reload(ctx) error` | пересканировать `Dir`, переоткрыть всё, перечитать состояние, подменить снимок |
| `Close() error` | освободить словари после завершения начатых вызовов; идемпотентен. После него `Parse` и `Inflect` возвращают nil, `List` пуст, `SetEnabled` и `Reload` возвращают `ErrClosed` |

```go
type Entry struct {
    Name     string
    Kind     Kind
    Format   Format
    Origin   string   // OriginBuiltin или путь к файлу
    Hash     string   // хэш содержимого, hex
    Enabled  bool
    Manifest Manifest // Source, License, Version, URL, GeneratedFrom, Extra
    Error    string   // ошибка загрузки; "" если загружен
}
type Reading struct {
    Normal, Tag string // лемма как в словаре (может содержать ё); тег gomorphy, первой идёт часть речи
    Kind        Kind
    Dict        string
    Predicted   bool
}
type StateStore interface {
    Enabled(ctx context.Context) (map[string]bool, error) // нет записи — включён
    SetEnabled(ctx context.Context, name string, on bool) error
}
```

`MemState` — `StateStore` в памяти. `ParseManifest(r)` читает файл
происхождения (строки `key: value`, комментарии `#`, ключи без учёта
регистра); `Manifest.WriteTo` его пишет; `Manifest.String()` — сводка в
одну строку.

`NumeralGrammemes(n) []string` *(0.3.0)* — граммемы
существительного после числа `n` во фразе в именительном падеже, для
`want` в `Inflect`: 1, 21 → `nomn sing`; 2–4, 22 → `gent sing`; 0, 5–20,
11–14 → `gent plur`
([сценарий 22](scenarios.md#22-формы-слова-и-согласование-с-числом)).

### Профили

```go
type Profile struct {
    Name      string            // ключ кэша; уникален в пределах Analyzer; "" отключает кэш
    Kinds     []Kind            // словари, по которым ищем; пусто — все
    Grammemes map[Kind][]string // для вида: разбор остаётся, только если в теге есть одна из граммем
}
```

Граммема совпадает с целым токеном тега (gomorphy `HasGrammeme`; токены
разделяются `,`, пробелом и `;` — так покрыты теги OpenCorpora и UniMorph).

Профили — конфигурация хоста и в `Analyzer.Version()` не входят.

### Analyzer

```go
func NewAnalyzer(d Dictionaries, r textnorm.Rules, opts AnalyzerOptions) *Analyzer
type AnalyzerOptions struct{ CacheSize int } // 0 — DefaultCacheSize (50 000), отрицательное — без кэша

func (a *Analyzer) Analyze(text string, p Profile, m Mode) []Term // ModeIndex или ModeFull
func (a *Analyzer) ParseQuery(q string, p Profile) Query
func (a *Analyzer) Version() string

type Dictionaries interface { // реализует *Registry; в тестах можно передать фейк
    Parse(word string, kinds []Kind) []Reading
    Version() string
}
type Term struct {
    Token  textnorm.Token
    Form   string  // форма поиска; «с.» с точкой для сокращения с точкой
    Lemmas []Lemma // нет у пунктуации и символов
}
type Lemma struct {
    Text  string // нормализована как слова (textnorm.NormalizeWord)
    Flags Flag   // FlagAmbiguous, FlagPredicted, FlagUnknown, FlagAbbrev, FlagStop, FlagReform
    Tag   string // тег первого разбора, давшего лемму
    Kind  Kind   // "" у лемм unknown
    Dict  string
}
type Query struct {
    Terms   []Term // законченные слова, как в ModeIndex
    Partial *Term  // последнее слово, если после него ничего нет; иначе nil
}
```

Поиск одного слова: точные разборы (затем дореформенные варианты
окончаний, флаг `reform`); если все точные разборы — служебные части речи
(PREP, CONJ, PRCL, INTJ; разборы `Abbr` не учитываются) — стоп-слово;
иначе профиль фильтрует разборы; если точных разборов нет вовсе —
предсказания базы (`predicted`); ничего — сама форма (`unknown`). Если
различных лемм несколько, все они `ambiguous`. Слова с точкой сначала
ищутся с точкой в словарях `abbrev`, слова через дефис — сначала целиком;
поиск сокращений не учитывает виды профиля.

`ModeIndex`: только кириллические слова и числа, стоп-слова отброшены,
слово через дефис — целиком и по частям. `ModeFull`: ровно один терм на
токен, стоп-слова сохраняются с `FlagStop`, числа и некириллические слова
`unknown` без поиска, пунктуация без лемм. `Flag.String()` даёт имена
`ambiguous,predicted,unknown,abbrev,stop,reform`.

## basefetch

`import "github.com/amarin/lexicon/basefetch"`

```go
const DefaultName = "base.opencorpora.dat"
func Fetch(dst string) (version string, err error)
```

Скачивает pymorphy2-dicts-ru, компилирует его и атомарно (временный файл
+ переименование) записывает `dst` и файл происхождения
`lexicon.ManifestPath(dst)`. Нужна сеть. Пакет тянет загрузчик pymorphy
из gomorphy и zap; импортируйте его только там, где скачиваете.

## gazetteer

`import "github.com/amarin/lexicon/gazetteer"` — *(0.2.0)*

Компилирует псевдонимы записей хоста в префиксные деревья по токенам и
сопоставляет их с разобранным текстом. Сообщает о каждом совпадении,
включая пересекающиеся; выбирать между ними — работа `ner`. Импортирует
только корневой пакет и `textnorm`.

### Записи и источники

```go
type Entry struct {
    Alias     string            // текст псевдонима: «дер. Лягушкино», «СПб»
    Type      string            // тип сущности хоста: "surname", "division", …
    Ref       string            // непрозрачный ключ хоста; псевдонимы с общим Ref — варианты одной записи
    Canonical string            // нормальная форма записи; пусто — Alias
    Attrs     map[string]string // передаются в спаны как есть
    Flags     EntryFlag         // RequiresContext, SurfaceOnly, CaseSensitive, Blocked
}
type Source interface {
    Name() string                                                // уникально в пределах Gazetteer
    Version(ctx context.Context) (string, error)                 // дешёвый; не изменилась — без перекомпиляции
    Entries(ctx context.Context, yield func(Entry) error) error // останавливается на первой ошибке yield
}
func NewTSVSource(name, path string) *TSVSource        // читает path при каждом Version/Entries
func NewTSVSourceData(name string, data []byte) *TSVSource // из памяти, например //go:embed
func NewSliceSource(name, version string, entries []Entry) *SliceSource
```

TSV: `type<TAB>ref<TAB>canonical<TAB>alias[<TAB>flags[<TAB>k=v;k=v]]`,
флаги через запятую (`requires_context,surface_only,case_sensitive,blocked`,
`ParseEntryFlags`); строки на `#` — комментарии, строки `# key: value`
(ключи `[a-z_]`) до первой записи образуют манифест
(`TSVSource.Manifest()`). В строке от 4 до 6 полей, каждое обрезается по
краям. `Version` — sha256 содержимого: `NewTSVSource` читает и хэширует
весь файл при каждом вызове. Плохая строка пропускается и возвращается как
`*ParseErrors` после всех хороших записей — сборщик кладёт её в отчёт;
строка длиннее 1 МиБ роняет весь источник (`SourceReport.Err`).
`Manifest()` пуст до первого вызова `Entries`.

| Флаг | Действие |
|---|---|
| `RequiresContext` | остаётся, только если совпадение поддержала подсказка или триггер |
| `SurfaceOnly` | без ключа по леммам: сопоставляется только по нормализованной форме |
| `CaseSensitive` | остаётся, только если у каждого слова регистр как у псевдонима |
| `Blocked` | запрещает любое совпадение типа записи на этом диапазоне, независимо от остальных флагов |

### Gazetteer

```go
func New(ctx context.Context, cfg Config) (*Gazetteer, error)
type Config struct {
    Analyzer       Analyzer                   // *lexicon.Analyzer; его Version входит в каждый скомпилированный источник
    TypeProfiles   map[string]lexicon.Profile // профиль на тип записи
    DefaultProfile lexicon.Profile            // для остальных типов
    Sources        []Source                   // компилируются по порядку; имена уникальны и непусты
}
```

| Метод | |
|---|---|
| `Snapshot() *Snapshot` | текущее скомпилированное состояние, без блокировок; держите его на время одной операции |
| `Refresh(ctx) ([]SourceReport, error)` | перекомпилировать источники, у которых изменилась `Version` (или версия анализатора); атомарная подмена |
| `RefreshSource(ctx, name) (SourceReport, error)` | перекомпилировать один источник независимо от версии; `ErrUnknownSource` |
| `Canonical(key)`, `Expand(lemma)` | делегируют текущему снимку |

`New` падает на неверной конфигурации или отменённом `ctx` (он выполняет
первый `Refresh`); сбой источника виден в `Snapshot().Reports()`.
`Refresh` и `RefreshSource` выполняются по очереди, поэтому один
`Gazetteer` никогда не вызывает `Source` конкурентно. `Refresh` также
повторяет каждый источник, который ещё ни разу не собрался; он возвращает
отчёты пересобранных источников и тех, у которых не удался `Version`.
Каждый псевдоним разбирается (`ModeFull`) с профилем своего типа в ключ по
поверхностной форме и ключи по леммам —
неоднозначное слово раскрывается в комбинации, не больше `MaxLemmaKeys`
(8) на псевдоним. `SourceReport` считает записи, псевдонимы, ключи по
леммам и по поверхностной форме, урезанные и заблокированные псевдонимы,
пропущенные пустые, длительность и нефатальные `Errors`; `Err` — фатальный
сбой, после которого источник сохраняет прежние данные.

### Snapshot и сопоставление

| Метод | |
|---|---|
| `Match(tx *Text, out []Match) []Match` | дописать в `out` каждое совпадение псевдонима в `tx`; память выделяется только на рост `out` |
| `Version() string` | меняется, когда источник пересобран из новой `Version` или новым анализатором (принудительный `RefreshSource` без изменений её сохраняет) |
| `Reports() []SourceReport` | последний отчёт каждого источника, в порядке конфигурации |
| `Canonical(key) []string` | канонические формы псевдонимов, чей ключ по леммам или по поверхностной форме (через пробел) равен `key` |
| `Expand(lemma) []string` | ключи по леммам всех групп вариантов, содержащих `lemma`, — для расширения запроса |

Группы вариантов — псевдонимы одного источника с общим `Ref`; псевдонимы
с пустым `Ref` или без ключей по леммам (`SurfaceOnly`) ни в одну группу
не входят. Псевдонимы с `Blocked` входят, а неоднозначный псевдоним даёт
все свои леммы (`Expand("сталь")` → `[сталь стать]`). Ключи — нормализованные
строки в нижнем регистре. `ner` группы не использует: `Normal` спана
берётся из `Entry.Canonical`.

`Prepare(terms)` строит `Text` из термов `Analyzer.Analyze(ModeFull)`.
`Match` — это значимые позиции `[Start, End)` (слова и числа; обратно в
термы — через `Text.TermIndex`), способ `Kind` (`ByLemma`, `BySurface`) и
псевдонимы `Aliases`, чей ключ закончился здесь. Совпадение покрывает
только подряд идущие слова: любая пунктуация или символ между словами его
прерывает (собственная точка сокращения — нет). Псевдонимы и снимки общие и только для чтения.

## rules

`import "github.com/amarin/lexicon/rules"` — *(0.2.0)*

Правила как данные, проверенные и собранные в неизменяемую `Book`.
Импортирует `go.yaml.in/yaml/v3`.

```go
func Load(r io.Reader) (File, error)              // в ошибках — "<input>"
func LoadNamed(name string, r io.Reader) (File, error)
func LoadFile(path string) (File, error)          // .yaml, .yml или .json
func Compile(files ...File) (*Book, error)        // имена наборов уникальны во всех файлах

type File struct {
    Meta map[string]string // `meta:` — source, license, version, url, generated_from
    Sets []RuleSet         // `sets:`
}
type RuleSet struct {
    Name     string    // `name:`
    When     []string  // `when:` — активен, когда у документа есть ВСЕ эти теги; пусто — всегда
    Hints    []Hint
    Triggers []Trigger
    Patterns []Pattern // `patterns:` (0.4)
}
```

Один документ YAML на файл (JSON — тоже YAML); неизвестные поля —
ошибка. Ошибки правил выглядят как `<file>:<line>: <message>`, ошибки
`Compile` — `<file>:<line>: <set>/<rule>: <message>` (`hint 0`,
`trigger 1`); у файла, который не открылся (`rules: open …`) или пуст
(`<file>: empty rule file`), номера строки нет.

| Поле подсказки | YAML | По умолчанию | |
|---|---|---|---|
| `Lemma` | `lemma` | — | лемма или форма ключевого слова, варианты через `\|` |
| `Dotted` | `dotted` | false | за ключевым словом должна идти «.» |
| `Type` | `type` | — | тип спанов, которые она поддерживает |
| `Dir` | `dir` | `right` | `right`, `left`, `both` |
| `Window` | `window` | 1 | расстояние в значимых словах от ключевого слова до границы спана, ≤ `MaxWindow` (8); 1 — вплотную |
| `Weight` | `weight` | 1 | прибавляется к оценке спана |
| `Absorb` | `absorb` | false | расширить соседний спан на ключевое слово |

У подсказок нет `shape`, и на кандидатов от триггеров они не действуют
(выполняются раньше).

У `Trigger` те же `lemma`, `dotted`, `type`, `weight`, `absorb`, а
также `dir` (`right` или `left`), `window` как диапазон (`N` = 1..N,
`"min..max"`), `shape` (`case`: `lower`/`title`/`upper`, `script`:
`cyrillic`/`latin`) и `stop_at` (`punct` подразумевается, `stop`,
`number`, `latin`), ограничивающие покрываемые слова, и `negative`.
Триггер предлагает `Candidate` на покрытых словах, если их не перекрывает
ни один спан газетира его типа, а иначе усиливает эти спаны; его `weight`
прибавляется в обоих случаях, а `absorb` расширяет и тех, и других на
соседнее ключевое слово. Триггер с `negative` только вычитает вес из
перекрывающих спанов газетира. Кандидат не предлагается на диапазоне,
пересекающем совпадение с `Blocked` того же типа.

**Паттерны** *(0.4.0)* — последовательности по термам и спанам-кандидатам
([сценарий 23](scenarios.md#23-последовательные-паттерны)):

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

`Weight` по умолчанию 1. `Compile` отвергает: элемент без условий, `any` с
другими условиями, `group` с условиями, неизвестный вид токена или форму,
`not` вместе с `role`/`repeat`/`group`/`any`/`not`, действие над неизвестной
ролью, `relabel` над ролью, не привязанной к элементу `type`, `label` над
ролью, привязанной к нему, `boost` или аргумент `emit` над ролью, которая
не спан. Ошибки читаются как `<файл>:<строка>: <набор>/pattern "<имя>":
<сообщение>` со строкой проблемного элемента.

`Program`, `Lattice`, `LatticeSpan`, `Capture` и `PatternMatch` — то, чем
`ner` выполняет паттерны; хосту они не нужны.

| Метод `Book` | |
|---|---|
| `Active(tags) Active` | подсказки, триггеры и паттерны наборов, все теги `When` которых есть в `tags`, в порядке файлов и наборов; общие, не изменяйте |
| `Sets() []string` | имена наборов по порядку |
| `Version() string` | меняется при изменении любого правила или значения meta |

Ключевые слова сравниваются после `textnorm.NormalizeWord(textnorm.PreReform, …)`
и без завершающей точки, какую бы орфографию ни использовал документ.

## ner

`import "github.com/amarin/lexicon/ner"` — *(0.2.0)*

```go
func New(cfg Config) (*Pipeline, error)
type Config struct {
    Analyzer           Analyzer                   // *lexicon.Analyzer
    Gazetteer          Gazetteer                  // *gazetteer.Gazetteer
    Rules              *rules.Book                // nil — без правил
    Profiles           map[string]lexicon.Profile // Doc.Profile → профиль анализатора
    DefaultProfile     string
    Nesting            map[string][]string        // внешний тип → внутренние типы, допустимые внутри него
    Weights            Weights                    // DefaultWeights(), если Surface, Lemma и Trigger все 0
    MinLemmaMatchRunes int                        // отбрасывать однословные совпадения только по лемме у более коротких псевдонимов; 0 → 3
}
func (p *Pipeline) Extract(ctx context.Context, d Doc, opts ...Option) (Result, error)
func Explain() Option // заполнить Span.Evidence

type Doc struct {
    Text    string
    Profile string   // пусто — Config.DefaultProfile; неизвестный — ErrUnknownProfile
    Tags    []string // выбирают наборы правил
    Types   []string // фильтр результата, после разрешения
}
type Result struct {
    Spans   []Span // по Start, затем длинные первыми, затем размеченный спан раньше своей части на том же диапазоне, затем по Type
    Facts   []Fact // из паттернов (0.4); каждый аргумент — спан этого Result
    Version string // экстрактор, анализатор, снимок газетира, правила, конфигурация
}
type Fact struct {
    Kind string
    Args map[string]int // роль факта → индекс в Result.Spans
    Rule string         // имя паттерна
}
type Span struct {
    Start, End         int // байты в Doc.Text; Doc.Text[Start:End] == Surface
    RuneStart, RuneEnd int // кодовые точки
    Surface, Type      string
    Normal             []string          // канонические формы; >1 при неоднозначности
    Refs               []string          // ссылки газетира; пусто у кандидата
    Attrs              map[string]string // атрибуты записей, конфликтующие ключи отброшены
    Flags              SpanFlag          // Ambiguous, Predicted, Abbrev, Candidate, Nested
    Score              float32
    Evidence           []string          // с Explain
    Alternatives       []Alternative     // проигравшие типы на том же диапазоне, лучшие первыми
}
```

`Extract` выполняет: разбор (`ModeFull`) → совпадения газетира → фильтры
(`Blocked`, `CaseSensitive`, короткие совпадения по лемме) → подсказки →
триггеры → паттерны → фильтр `RequiresContext` → оценка → взвешенное
планирование интервалов (без пересечений; вложенность только для пар из
`Config.Nesting`, где спан, созданный паттерном `label`, может содержать
внутренний спан и на своём диапазоне целиком) → фильтр `Doc.Types` →
факты. Оценка = (вес происхождения +
`Types[type]`) × слова + `LengthBonus` × (слова − 1) + вклад подсказок и
триггеров − `AmbiguityPenalty` × (max(различные ссылки, различные
нормальные формы, 1) − 1), с округлением до 1e-6; кандидаты с оценкой 0
или ниже отбрасываются до разрешения. `DefaultWeights()`: поверхность 3,
лемма 2, триггер 1, бонус за длину 0,5, штраф за неоднозначность 0,25; он
заменяет `Config.Weights`, только если `Surface`, `Lemma` и `Trigger` все
нулевые (`Types` сохраняются) — задав один вес происхождения, задавайте
все. Отрицательный `MinLemmaMatchRunes` отключает фильтр коротких лемм.
Точная ничья между типами помечает спан `Ambiguous` и разрешается по
имени типа. `Span.Flags`: `Ambiguous` — несколько ссылок или нормальных
форм, ничья типов или покрытое неоднозначное сокращение, не поглощённое
правилом (омонимия обычного слова не считается); `Predicted` — покрытое
слово известно только по предсказанным леммам (не ставится у совпадений
по поверхностной форме); `Abbrev`, `Candidate`, `Nested`. `Normal`
кандидата от триггера — последовательности лемм его слов в нижнем
регистре (без поглощённого ключевого слова, не больше
`gazetteer.MaxLemmaKeys`). Спан, созданный паттерном, оценивается с весом
происхождения триггера плюс веса действий. `Normal` размеченного спана с
вложенными частями склеивает первые нормальные формы частей (у прочих слов —
их лемму). Спан, чьё последнее слово — сокращение с точкой, кончается после
точки. Размеченный спан — не поверхностное совпадение, поэтому он
`Predicted`, если у покрытого слова только предсказанные леммы; с
вложенными частями он берёт `Predicted` и `Ambiguous` от сокращения только
у слов вне своих частей
([сценарий 24](scenarios.md#24-персона-одним-спаном)).

`New` возвращает ошибку при nil `Analyzer` или `Gazetteer` и при
`DefaultProfile`, которого нет в `Profiles`; карты хоста он копирует.
`Extract` проверяет `ctx` между этапами. Он линеен по размеру документа
для книг правил, в паттернах которых нет неограниченного повтора;
неограниченный повтор (`{any: true, repeat: "*"}`) стоит времени,
квадратичного по длине предложения
([сценарий 23](scenarios.md#23-последовательные-паттерны)).

*(0.6.0)* `MergeResults(results []Result, cfg MergeConfig)
Result` складывает `Result` нескольких пайплайнов, запущенных над одним и
тем же документом, в том порядке, как они переданы. Один вход проходит
неизменным, включая `Version`; ноль входов дают пустой `Result`. Эквивалентные
спаны (одинаковый диапазон и тип) схлопываются: различные refs и нормальные
формы, наивысший балл, объединение флагов, `Ambiguous`, когда refs или
нормальные формы различаются. Спаны, сосуществовавшие во входе, остаются
совместимы; несвязные спаны сосуществуют; вложенность между результатами
выживает только для пар из `MergeConfig.Nesting`, и внутренний спан получает
`Nested`; остальные пересечения конкурируют по баллу, затем по более раннему
входу и позиции спана. Проигравший спан с тем же диапазоном становится
`Alternative` высшего по приоритету конфликтующего выжившего, альтернативы
одного типа объединяются, а выживший помечается `Ambiguous`, если какая-то
альтернатива делит с ним балл. Факты сохраняются только когда каждый
аргумент — выживший спан того же диапазона и типа, с переписанными индексами
аргументов на слитые спаны. Выходные спаны упорядочены по началу, затем
длиннее, затем ранний вход, содержащий несколько спанов одного диапазона.
Слитая `Version` — `merge-3` по упорядоченным версиям входов и парам
вложенности; само извлечение не тронуто, поэтому `ner.extractorVersion` не
меняется — хосты, перешедшие на слияние, пересчитывают сохранённые спаны
слитых результатов (⚠ переизвлечение для слитых результатов).

## nertest

`import "github.com/amarin/lexicon/nertest"` — *(0.2.0)*

```go
type Case struct {
    ID      string            `json:"id,omitempty"`      // нет — "line<N>"
    Text    string            `json:"text"`
    Profile string            `json:"profile,omitempty"`
    Tags    []string          `json:"tags,omitempty"`
    Spans   []Gold            `json:"spans"`
    Context map[string]string `json:"context,omitempty"` // данные хоста, игнорируются без WithTags
}
type Gold struct {
    Text       string `json:"text"`
    Type       string `json:"type"`
    Occurrence int    `json:"occurrence,omitempty"` // с 1, по умолчанию 1
}
func LoadCases(r io.Reader) ([]Case, error) // JSON Lines; пустые строки пропускаются; неизвестные поля — ошибка
func LoadCasesFile(path string) ([]Case, error)
func Run(ctx context.Context, ex Extractor, cases []Case, opts ...Option) (*Report, error)
func WithTags(f func(Case) []string) Option // дополнительные теги только для извлечения
```

`Extractor` — всё, у чего есть `Extract` как у `ner.Pipeline`. В `Report`
есть `Cases`, `Types map[string]*TypeScore` (`Strict` — точные байты и
тип, `Partial` — пересечение и тип; каждый — `Counts{TP, FP, FN}` с
`Precision()`, `Recall()`, `F1()`) и `Failures` (строгие пропущенные
(`missed`) и лишние (`spurious`) спаны). `Report.Write(w)` печатает таблицу
и расхождения (`Failures`); `Report.Check(minPrecision, minRecall)`
возвращает по сообщению на каждый нарушенный порог, например `surname:
strict recall 0.500 < 0.900`.

`Run` оценивает все спаны результата, включая `Nested` и `Candidate`;
задать `Doc.Types` он не может и останавливается на первой ошибке
`Extract`. `LoadCases` также отвергает эталонные спаны с пустым текстом или
типом и строки длиннее 4 МиБ.

## dates

`import "github.com/amarin/lexicon/dates"` — импортирует только `textnorm`.

- `Month(word string) (int, bool)` — номер месяца 1..12 по слову:
  именительный и родительный падеж, сокращения с точкой и без («янв.»,
  «сент.»), дореформенная орфография («іюня», «генваря», «ѳевраля»),
  любой регистр.
- `Date{Year, Month, Day int; YearFromContext bool}`.
- `Parse(text string, ctxYear int) (Date, bool)` — «21 янв.», «21 генваря
  1883 года», «21-го января», «21.01», «21.01.1884». Необязательный
  суффикс «г.»/«года». Год из текста побеждает; иначе берётся `ctxYear`
  (0 — нет контекста, тогда дата без года не разбирается) и выставляется
  `YearFromContext`. Год — четыре цифры, 1000..9999. Числовые формы —
  день.месяц[.год], разделитель `.`, `/` или `-`. Несуществующие даты,
  в том числе 29 февраля не в високосный год, и всё неразбираемое дают
  `ok=false`. Не паникует. Даты берутся как написаны: пересчёта
  юлианского календаря в григорианский нет.

## kit

`import "github.com/amarin/lexicon/kit"` — *(0.6.0)* — импортирует
`lexicon`, `gazetteer`, `rules`, `ner` и пакет `morphology` gomorphy. Кит —
это директория: `manifest.json` (имя, формат, версия содержимого, SHA-256
каждого компонента), обязательный `gazetteer.tsv`, не более одного
словарного компонента — `overlay.dat` (режим оверлея) или `base.dat`
(Dense-режим, взаимоисключающие) — и необязательные `rules.yaml`,
`profiles.yaml`, `nesting.yaml`.

```go
func New(ctx context.Context, cfg Config) (*Kit, error)
func Load(ctx context.Context, dir string) (*Kit, error)
func LoadFS(ctx context.Context, fsys fs.FS, dir string) // диск или //go:embed

type Config struct {
    Name, BasePath, KitPath, DonorPath string // продолжить кит, базовый словарь, донор форм
    Dense bool                               // один автономный base.dat вместо overlay.dat
    Rules    []rules.File
    Profiles map[string]lexicon.Profile
    Nesting  map[string][]string
}

type Entry = gazetteer.Entry
type Form struct{ Word, Tag string }

func (k *Kit) Add(e Entry) error                     // отклоняет запись, не возвращаемую из TSV
func (k *Kit) Entries() []Entry
func (k *Kit) Covered(lemma string, forms ...string) bool
func (k *Kit) AddForms(lemma, tag string, forms ...Form) error
func (k *Kit) CopyForms(lemma string) error          // целый парадигм из донора
func (k *Kit) Validate(ctx context.Context, fixtures []Fixture, opts ValidateOptions) (*ValidateReport, error)
func (k *Kit) Compile(dir string) error

type Fixture struct{ Doc, Profile string; Expectations []Expectation }
type Expectation struct{ EntryIndex, Start, End int } // полуоткрытый байтовый диапазон
type ValidateReport struct{ Fails []FailedExpectation }

func (k *Kit) OverlayDict() (lexicon.BuiltinDict, bool) // имя "morph.<имя-кита>", вид "morph"
func (k *Kit) BaseDict() ([]byte, bool)                 // Dense-байты для lexicon.Options.Base
func (k *Kit) GazetteerSource() gazetteer.Source        // имя "kit:<имя-кита>"
func (k *Kit) Rules() []rules.File
func (k *Kit) RulesBook() (*rules.Book, error)
func (k *Kit) Manifest() Manifest // копия проверенного манифеста
func (k *Kit) Profiles() map[string]lexicon.Profile
func (k *Kit) Nesting() map[string][]string
func (k *Kit) Version() string                           // проверенная версия содержимого

type PipelineConfig struct {
    Config       ner.Config      // Gazetteer обязателен nil
    Sources      []gazetteer.Source
    TypeProfiles map[string]lexicon.Profile
    DefaultProfile lexicon.Profile
}
func (k *Kit) OpenPipeline(ctx context.Context, cfg PipelineConfig) (*ner.Pipeline, error)
```

Создание: `New` начинает кит; `KitPath` наследует записи, оверлей (или
Dense-базу) и необязательные компоненты скомпилированного кита — Dense-кит
вместе с `BasePath` — ошибка создания. `Add` добавляет запись (пустой
канонический по умолчанию равен псевдониму); `AddForms` и `CopyForms`
оставляют формы слов, которые `Compile` пишет в `overlay.dat` (или в
`base.dat` в Dense-режиме). `Validate` проверяет документы-фикстуры по
оставленному состоянию кит-локальным анализатором; файлы не пишет и не
меняет авторское состояние. `Compile` проверяет подготовленные компоненты
перед публикацией, а `manifest.json` записывает последним. Предыдущий кит
доступен, если подготовка завершилась ошибкой или откат публикации прошёл
успешно. Если откат завершился ошибкой, `Compile` указывает путь к резервной
копии. В `rules.yaml` попадают наборы из всех файлов правил в исходном
порядке. Версия содержимого — `sha256:` по формату, имени кита и
дайджестам файлов — сырой SHA-256 для текстовых файлов и `ContentHash` для
словарей, поэтому пересборка того же состояния даёт ту же версию, хотя байты
`.dat` отличаются метаданными сборки.

Загрузка: `Load`/`LoadFS` проверяют контрольную сумму каждого компонента и
пересчитывают версию содержимого до того, как что-либо отдадут; невалидный,
отсутствующий или несовпадающий компонент — ошибка с его именем, файлы вне
манифеста игнорируются.

**Параллельная публикация.** В одном Go-процессе `Load` ждёт завершения
публикации в `Compile`. `LoadFS` читает переданную файловую систему
напрямую. Передавайте неизменяемый снимок, например встроенный кит, или
синхронизируйте обновления в вызывающем коде.

Если несколько процессов используют один обновляемый каталог, все они
должны соблюдать общий внешний замок. Например, храните файл замка вне
каталога кита и берите исключительную блокировку на весь вызов `Compile`,
а разделяемую на весь вызов `Load` или `LoadFS`. Другой вариант —
публиковать каждую сборку в отдельный неизменяемый каталог. Перед загрузкой
один раз определите конкретный путь выбранной версии и сохраняйте этот
каталог, пока читатели не закончат работу. Замок не восстанавливает файлы,
если процесс остановился посреди публикации.

`OpenPipeline` отклоняет готовый `ner.Gazetteer`,
добавляет источник кита к копии источников хоста, использует книгу правил
кита, если книга хоста `nil` (две книги — ошибка), объединяет именованные
профили и вложенность — равные дубликаты допустимы, конфликтующий ключ или
общее непустое `Profile.Name` с разными действующими фильтрами — ошибка — и
возвращает пайплайн. Словарь кита нужно сначала прикрепить к реестру хоста
(`Options.Builtin` плюс `morph` в `Options.Kinds` для оверлея, `Options.Base`
для Dense-кита) до извлечения.

## Контракты

- **Смещения.** Смещения указывают на вход ровно в том виде, как он
  передан: байтовые смещения и смещения в кодовых точках у каждого токена,
  границы по графемным кластерам, `input[Start:End] == Raw`. Смещения
  никогда не указывают на нормализованную строку.
- **Версии.** `Analyzer.Version()` = `analyzer-<N>/<имя правил>-<версия
  правил>/<Registry.Version()>`. Изменения библиотеки, меняющие формы или
  термы, поднимают `Rules.Version` или версию анализатора; храните значение
  с производными данными и пересобирайте их при изменении
  ([сценарий 13](scenarios.md#13-понять-когда-переиндексировать)).
  `ner.Result.Version` делает то же для извлечённых спанов: покрывает
  версию экстрактора, `Analyzer.Version()`, `Snapshot.Version()` газетира,
  `Book.Version()` и конфигурацию конвейера.
- **Конкурентность.** `Registry` и `Analyzer` безопасны для конкурентного
  использования. `Parse` не блокируется; `SetEnabled`, `Reload` и `Close`
  атомарно подменяют снимки и закрывают старые словари после начатых
  вызовов.
  `Gazetteer`, `Snapshot`, `Book` и `Pipeline` тоже безопасны для
  конкурентного использования: `Refresh` атомарно подменяет снимки
  газетира, а каждый `Extract` фиксирует один снимок (только снимок —
  анализатор и его реестр остаются живыми).
- **Файлы.** Заменяйте файлы словарей атомарно (временный файл +
  переименование): `.dat` отображается в память.
- **Ошибки, без логирования.** Пакеты возвращают ошибки и показывают
  состояние (`List`, `Summary`); логирует хост.
- **Только разметка.** lexicon не связывает спаны с данными хоста, не
  хранит разметку и не поднимает HTTP/MCP.

## Свидетельства в графах записи

Доступно с 0.7.0. Передайте в record.Compile исходный анализатор, словари и
необязательную fs.FS. Движок соберёт свой газеттир и NER. При record.ErrStale
соберите новый движок и повторите запрос. Version() читает версии анализа,
NER и логики записи. Версии исходных граф проверяет вызывающая сторона.

В record.Request нужны Event с ID, Kind, Revision и графы с уникальными ID,
Kind, Revision и текстом Text. Citation.Ranges задаёт байтовые полуинтервалы.
В Mentions координаты по байтам и кодовым точкам отсчитываются внутри графы.
Document хранит общий разбор цитаты даже при Focus. Для конкретных граф
используйте Mentions и Facts. Без Citation графы разбираются отдельно.
Движок проверяет ссылки Known. Межполевые роли и расчёт дат относятся
к следующим этапам.

В record.yaml версии 1 свойство fields задаёт файлы правил по типам граф.
Список заменяет основные правила для графы. Параметры witness (field, heading,
join) добавляют варианты ФИО в Candidates с сохранением топонимов. Parts
ссылается на части имени. Для спорного чтения доступно объяснение.

В token.yaml задайте marks для сомнительных чтений и split для слитных слов.
Например, после «крестьянин» можно разрешить помету «(Иван?)» перед отчеством.
Нужен один пробел с обеих сторон. После слитного префикса имя должно
начинаться с заглавной буквы. Схема приведена в английской версии раздела.
record.LoadTokenProfile читает один документ со строгой проверкой ключей.
Analyzer.WithTokenProfile копирует списки правил. nil восстанавливает
обычный режим. Поиск можно оставить на исходном анализаторе. Если профиль
используется и в самом индексе, применяйте его также к запросам и обновляйте
индекс при изменении токенизации.

### Участники записи и расчёт возраста

Положите events.yaml в корень Bundle. После правок снова вызовите Compile.
[Профиль метрических книг](../../record/profiles/metric/events.yaml) задаёт типы
фактов в kinds, единицы в units и правила в rules. [Пример Go](../../record/program_test.go)
показывает передачу контекста. Фаза roles назначает роли, facts использует
участников, derive получает ранее выведенные факты. Для slot укажите
именованную группу who. Селектор с count: 1 требует одного участника
в области field, section или event. Проверяйте Issues и Observations.
Предложения и безымянные участники действуют в пределах записи.
Focus сохраняет контекст для проверки доказательств.

Передайте дату события в Known.Values с ID графы, точностью day и календарём
julian или gregorian. Число без единицы требует настройки графы.
ApproxFrom и ApproxTo дают оценку вычитанием. Интервал полных единиц
включает обе границы и проверяется прибавлением возраста к дате рождения.
Для дроби месяца расчёт использует длину предыдущего месяца и возвращает
только оценку.

### Проверка профиля записи до активации

Загрузите [metric.Bundle()](../../record/profiles/metric/profile.go) или каталог
той же структуры. Передайте упорядоченные файлы правил персон в
`FieldBooks["deceased"]`. В record.yaml секция prelude подключает children.yaml
перед этими правилами. Остальные книги граф работают в исходном порядке.
Хост предоставляет словари, типы персон и графы из events.yaml.

После изменения внешних файлов обновите manifest.yaml. Для версии 1 в files
укажите путь каждого входного файла и SHA-256 его байтов в нижнем регистре,
включая контрольные примеры. Ключи analyzer и ner позволяют закрепить версии
из Engine.Version. Доставляйте манифест по доверенному каналу.

Registry.Activate публикует профиль после проверки и компиляции. Получите
Registry.Current один раз на запрос. До первой активации он возвращает nil.
Для отката верните прежний комплект со словарями и повторите разбор
затронутых записей. Compile принимает прежние комплекты без манифеста,
если выключен RequireManifest. Result.Snapshot хранит версии комплекта,
извлекателя, словаря и входных данных. При правке правил фактов меняется
Rules, при замене книги имён меняется NER. Правки token.yaml требуют
повторного анализа граф. Поисковый анализатор хоста работает отдельно.
Focus учитывает запись целиком, отбирает связанные факты и сохраняет контекст.

Параметр doubt у slot позволяет сохранить сомнительное чтение без попадания
в словарь. Первое доказательство роли указывает на имя, второе охватывает
помету целиком. Координаты отсчитываются в байтах и рунах от начала графы,
правая граница исключена. Учитывайте Uncertain и при показе производных
фактов. Для count: 1 параметр limit ограничивает число кандидатов. При
превышении появится limit_exceeded. Общий бюджет прерывает весь запрос.
Для неизвестного факта покажите Label из labels или Kind, аргументы,
идентификатор правила и доказательства.

### Проверка ролей перед импортом

В Known.Revision передайте версию решений пользователя, в Assignment.Field —
ID экземпляра графы, в Evidence — ссылки на Known.Mentions. Два разных
человека на одном отрезке текста дают ambiguous_identity. В одиночной роли
приоритет получает подтверждённая привязка. Для списка библиотека учитывает
отклонённые привязки в области выбора и собирает доказательства каждого
участника. В фактах правил each тоже проверяйте Uncertain.

Если известны две совместимые пары, передайте группы ID назначений в
Known.Alternatives. Например, `[][]string{{"сын-а","отец-а"},{"сын-б","отец-б"}}`
разрешает только эти пары. Остальные роли общие для всех вариантов.
Подтверждённое назначение за пределами группы исключает её, как и отклонённое
внутри. Единственный оставшийся вариант возвращается напрямую. Когда
осталось несколько, показывайте каждый Result из Result.Alternatives отдельно.
При превышении 64 групп или меньшего бюджета возвращается limit_exceeded.
Группы передаёт хост. Порядок ролей в списке не задаёт родство.

ID факта учитывает ID события, источник, вид, аргументы, отрицание и сомнение.
Сохраняйте с ним ревизию и версии. После перехода на record-v5 пересчитайте
предложения по записям. Аргумент NER типа mention указывает на упоминание
в графе, исходное правило сохранено в Proofs. Focus отбирает связанные
факты и диагностику, сохраняя контекст. Ссылки на графы в цитате и на
известные упоминания проверяются по границам графем Unicode 17.

### Уточнение роли в списке по данным словаря

В режиме `mode: list` условия classes проверяются в порядке YAML. Условие
может одновременно учитывать текст перед человеком и атрибуты части имени.
Сначала поставьте явные указания на роль. В конце списка восприемников
в метрическом профиле стоят две строки.

```yaml
        - {part: given_name, attrs: {gender: female}, role: godmother}
        - {part: given_name, attrs: {gender: male}, role: godfather}
```

В границах участника той же графы должно быть ровно одно упоминание
заданного типа. Все указанные атрибуты проверяются на нём. При двух именах,
отсутствии признака или наличии только фамилии сохраняется общая роль,
если другое условие не подошло. В доказательства входит ссылка на личное имя.

Передайте подтверждённое назначение в Known.Roles со ссылкой на точный
диапазон в Known.Mentions. Если словарное уточнение противоречит этому
решению, библиотека сохраняет выбор хоста и возвращает role_disagreement.
Хост сам решает, как показать разногласие. Помета в скобках перед именем
самостоятельно записанного умершего доступна как reading_note. Она относится
к тому же участнику. Для первой загрузки нужен движок с поддержкой part
и attrs. При последующей правке обновите SHA-256 в manifest.yaml и снова
активируйте комплект.

Если указаны и part, и attrs, можно опустить pattern. Без part действует
прежняя проверка непустого префикса. Подходит первое совпадение. В комплекте
для метрических книг явная роль в тексте имеет приоритет перед словарным
признаком. Участник без признака не получает роль по порядку перечисления.
После правки events.yaml обновите его SHA-256 в manifest.yaml и заново
разберите затронутые записи. Правила ролей не меняют словарь поискового индекса.
