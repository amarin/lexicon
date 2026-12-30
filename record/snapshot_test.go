package record

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/amarin/lexicon/internal/fakedict"
	"github.com/amarin/lexicon/record/profiles/metric"
	"github.com/amarin/lexicon/rules"
)

func sealedProgram(raw string) fstest.MapFS {
	return fstest.MapFS{"events.yaml": {Data: []byte(raw)}, "manifest.yaml": {Data: []byte(fmt.Sprintf("version: 1\nfiles:\n  events.yaml: %x\n", sha256.Sum256([]byte(raw))))}}
}

func TestHotSwap(t *testing.T) {
	ctx := context.Background()
	var reg Registry
	cfg := Config{Analyzer: fakedict.NewAnalyzer(), Bundle: sealedProgram(familyScript)}
	if err := reg.Activate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	prev := reg.Current()
	changed := strings.Replace(familyScript, "kinds:", "labels: {civil_state: Состояние}\nkinds:", 1)
	changed = strings.ReplaceAll(changed, "status: {subject", "civil_state: {subject")
	changed = strings.ReplaceAll(changed, "kind: status", "kind: civil_state")
	changed = strings.ReplaceAll(changed, "concept: widow", "concept: former_spouse")
	var wg sync.WaitGroup
	defer wg.Wait()
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 30 {
				e := reg.Current()
				res, err := e.Extract(ctx, phrase("вдова"))
				if err != nil || len(res.Facts) != 1 || res.Version != e.Version() {
					t.Error("inconsistent snapshot", err)
					return
				}
				f := res.Facts[0]
				if e == prev && f.Kind != "status" || e != prev && f.Label != "Состояние" {
					t.Error(f)
					return
				}
			}
		}()
	}
	bad := sealedProgram(familyScript)
	bad["events.yaml"].Data = []byte(changed)
	for _, bundle := range []fstest.MapFS{bad, sealedProgram("version: 9"), sealedProgram("version: 1\nlabels: {missing: invalid}")} {
		cfg.Bundle = bundle
		if reg.Activate(ctx, cfg) == nil || reg.Current() != prev {
			t.Fatal("failed activation changed engine")
		}
	}
	cfg.Bundle = sealedProgram(changed)
	if err := reg.Activate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Bundle.(fstest.MapFS)["events.yaml"].Data = nil
	next := reg.Current()
	if next.Version().NER != prev.Version().NER || next.Version().Analyzer != prev.Version().Analyzer || next.Version().Rules == prev.Version().Rules {
		t.Fatal("invalid version scope")
	}
	result, err := next.Extract(ctx, phrase("вдова"))
	if err != nil || len(result.Facts) != 1 {
		t.Fatal(err, result.Issues)
	}
	f := result.Facts[0]
	// A read-only host can render unfamiliar declarations without a kind switch.
	if fmt.Sprint(f.Label, " ", f.Args["concept"]) != "Состояние former_spouse" || len(f.Evidence) == 0 || f.Rule == "" {
		t.Fatal(f)
	}
}

func TestMetricReading(t *testing.T) {
	books := map[string][]rules.File{}
	for _, kind := range []string{"deceased"} {
		books[kind] = []rules.File{{}}
	}
	e, err := Compile(context.Background(), Config{Analyzer: fakedict.NewAnalyzer(), Bundle: metric.Bundle(), FieldBooks: books, RequireManifest: true})
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Record: Event{ID: "e", Kind: "metric_death", Revision: "1"}, Fields: []Field{{ID: "who", Kind: "deceased", Revision: "1", Text: "отца сын (Уяр?)"}}}
	got, err := e.Extract(context.Background(), req)
	if err != nil || len(got.Roles) != 1 || !got.Roles[0].Uncertain || got.Entities[0].Unnamed || len(got.Roles[0].Evidence) != 2 {
		t.Fatal(err, got.Roles, got.Issues)
	}
	for i, text := range []string{"Уяр", "(Уяр?)"} {
		var m Mention
		for _, v := range got.Mentions {
			if v.ID == got.Roles[0].Evidence[i] {
				m = v
			}
		}
		if m.ID != got.Roles[0].Evidence[i] || req.Fields[0].Text[m.Span.Start:m.Span.End] != text || string([]rune(req.Fields[0].Text)[m.Span.RuneStart:m.Span.RuneEnd]) != text {
			t.Fatal(m)
		}
	}
}

func TestFocusAfterEdits(t *testing.T) {
	e := eventEngine(t)
	r := Request{Record: Event{ID: "e", Kind: "metric_death", Revision: "1"}, Fields: []Field{{ID: "who", Kind: "deceased", Text: "Имя", Revision: "1"}, {ID: "n", Kind: "age", Text: "2н", Revision: "1"}, {ID: "date", Kind: "died", Text: "1896-03-20", Revision: "1"}}, Known: Context{Revision: "3", Values: []KnownValue{{ID: "d", Field: "date", Type: "date", Value: "1896-03-20", Precision: "day", Calendar: "julian"}}}}
	check := func(expected int) {
		t.Helper()
		full, err := e.Extract(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		focused := r
		focused.Focus = []string{"n"}
		got, err := e.Extract(context.Background(), focused)
		if err != nil || len(got.Facts) != expected || !reflect.DeepEqual(got, full) {
			t.Fatal(err, got.Issues, len(got.Facts))
		}
	}
	add := func(id string) {
		r.Known.Entities = append(r.Known.Entities, Entity{ID: id, Type: "person"})
		r.Known.Roles = append(r.Known.Roles, Assignment{ID: "r" + id, Role: "deceased", Field: "who", Entity: id, State: "confirmed"})
	}
	add("one")
	check(2)
	r.Known.Values[0].Value = "1896-04-20"
	r.Known.Revision = "4"
	check(2)
	add("two")
	r.Known.Revision = "5"
	check(0)
	r.Known.Roles = r.Known.Roles[:1]
	r.Known.Revision = "6"
	r.Known.Values = nil
	check(1)
	r.Fields = r.Fields[:2]
	check(1)
}

func TestLimitedReadings(t *testing.T) {
	raw := strings.Replace(familyScript, "role: widow, scope: field, count: 1", "role: widow, scope: field, count: 1, limit: 1", 1)
	e, err := compileScript(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Extract(context.Background(), phrase("вдова; вдова"))
	if err != nil || len(got.Roles) != 2 || len(got.Facts) != 0 || len(got.Issues) == 0 || got.Issues[0].Code != "limit_exceeded" {
		t.Fatal(err, got.Issues, got.Roles)
	}
}

func TestSealedCompatibility(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Analyzer: fakedict.NewAnalyzer()}
	for _, pin := range []string{"analyzer", "ner"} {
		bundle := sealedProgram(familyScript)
		bundle["manifest.yaml"].Data = append(bundle["manifest.yaml"].Data, []byte(pin+": wrong\n")...)
		cfg.Bundle = bundle
		if _, err := Compile(ctx, cfg); err == nil || !strings.Contains(err.Error(), "manifest.yaml") {
			t.Fatal(pin, err)
		}
	}
	b := sealedProgram(familyScript)
	b["token.yaml"] = &fstest.MapFile{Data: []byte("version: 1")}
	cfg.Bundle = b
	if _, err := Compile(ctx, cfg); err == nil {
		t.Fatal("unsealed profile input")
	}
	cfg.Bundle = sealedProgram(strings.Replace(familyScript, "mode: implicit", "mode: implicit, doubt: '.'", 1))
	if _, err := Compile(ctx, cfg); err == nil {
		t.Fatal("invalid reading pattern")
	}
}

func TestDoubtRequiresCompleteAnnotation(t *testing.T) {
	e := eventEngine(t)
	for _, sample := range []struct {
		text      string
		uncertain bool
	}{
		{"сын (Уяр?)", true},
		{"дочь (Рада?)", true},
		{"сын (?)", false},
		{"сын (Иван?) Иванов", false},
		{"сын (Имя? ещё)", false},
		{"сын (Имя)", false},
	} {
		r := phrase(sample.text)
		r.Record.Kind = "metric_death"
		r.Fields[0].Kind = "deceased"
		res, err := e.Extract(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		var annotations int
		for _, m := range res.Mentions {
			if m.Span.Type == "annotation" {
				annotations++
			}
		}
		if (annotations == 1) != sample.uncertain {
			t.Fatal(sample, annotations)
		}
	}
}

func TestIdenticalBooksSharePipeline(t *testing.T) {
	a, b := []rules.File{{}}, []rules.File{{}}
	engine, err := Compile(context.Background(), Config{Analyzer: fakedict.NewAnalyzer(), Bundle: metric.Bundle(), FieldBooks: map[string][]rules.File{"deceased": a, "groom": a, "bride": b}})
	if err != nil {
		t.Fatal(err)
	}
	if engine.fields["bride"] != engine.fields["groom"] || engine.fields["deceased"] == engine.fields["bride"] {
		t.Fatal("book sharing must respect field preludes")
	}
}
