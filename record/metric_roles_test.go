package record

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/amarin/lexicon/ner"
)

// Provide resolved NER inputs directly so the checks never depend on the
// host dictionary, the private corpus, or ordering in the local database.
func runMetricRole(t *testing.T, e *Engine, kind, text string, known Context, spans ...ner.Span) Result {
	t.Helper()
	f := Field{ID: "f", Kind: kind, Revision: "1", Text: text}
	r := Request{Record: Event{ID: "e", Kind: "synthetic", Revision: "1"}, Fields: []Field{f}, Known: known}
	if err := validate(r); err != nil {
		t.Fatal(err)
	}
	out := Result{Roles: slices.Clone(known.Roles), Entities: slices.Clone(known.Entities)}
	for i, s := range spans {
		out.Mentions = append(out.Mentions, Mention{ID: string(rune('A' + i)), Field: f.ID, Span: s})
	}
	if err := e.evaluate(context.Background(), r, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSponsorClassificationByNestedAttributes(t *testing.T) {
	e := eventEngine(t)
	text := "крестьяне Егор Петров и Ирина Львова"
	second := strings.Index(text, "Ирина")
	spans := []ner.Span{
		{Start: strings.Index(text, "Егор"), End: strings.Index(text, " и "), Type: "person"},
		{Start: second, End: len(text), Type: "person"},
		{Start: second, End: second + len("Ирина"), Type: "given_name", Attrs: map[string]string{"gender": "female"}},
	}
	run := func(k Context, expected string) {
		t.Helper()
		res := runMetricRole(t, e, "godparents", text, k, spans...)
		if len(res.Roles) != 2 || res.Roles[0].Role != "godfather" || res.Roles[1].Role != expected {
			t.Fatal(res.Roles)
		}
		if expected == "godmother" && !slices.Contains(res.Roles[1].Evidence, "C") {
			t.Fatal("missing nested given name")
		}
	}
	run(Context{}, "godmother")
	spans[2].Attrs = map[string]string{"gender": "unresolved"}
	run(Context{}, "godparent")
	spans[2].Attrs = nil
	run(Context{}, "godparent")
	spans[2].Attrs = map[string]string{"gender": "male"}
	run(Context{}, "godfather")
	spans[2].Attrs = map[string]string{"gender": "female"}
	spans = append(spans, ner.Span{Start: second + len("Ирина "), End: len(text), Type: "given_name", Attrs: map[string]string{"gender": "male"}})
	run(Context{}, "godparent")
	spans = spans[:3]
	// A matching title must win before the fallback dictionary entry.
	explicit := strings.Replace(text, " и ", " и солдатка ", 1)
	offset := len(explicit) - len(text)
	changed := slices.Clone(spans)
	for i := 1; i < len(changed); i++ {
		changed[i].Start += offset
		changed[i].End += offset
	}
	changed[2].Attrs = map[string]string{"gender": "male"}
	marked := runMetricRole(t, e, "godparents", explicit, Context{}, changed...)
	if len(marked.Roles) != 2 || marked.Roles[1].Role != "godmother" || slices.Contains(marked.Roles[1].Evidence, "C") {
		t.Fatal(marked.Roles)
	}
	known := Context{Revision: "2", Entities: []Entity{{ID: "named", Type: "person"}}, Mentions: []Reference{{ID: "m", Field: "f", Entity: "named", Range: Bounds{second, len(text)}}}, Roles: []Assignment{{ID: "editor", Role: "godfather", Entity: "named", Field: "f", State: "confirmed", Evidence: []string{"m"}}}}
	got := runMetricRole(t, e, "godparents", text, known, spans...)
	if len(got.Roles) != 2 || got.Roles[0].State != "confirmed" || len(got.Issues) != 1 || got.Issues[0].Code != "role_disagreement" || !slices.Contains(got.Issues[0].DependsOn, "editor") {
		t.Fatal(got.Roles, got.Issues)
	}
	known.Roles[0].Role = "godmother"
	got = runMetricRole(t, e, "godparents", text, known, spans...)
	if len(got.Roles) != 2 || len(got.Issues) != 0 {
		t.Fatal(got.Roles, got.Issues)
	}
}

func TestSlotBoundsWithPartialDictionary(t *testing.T) {
	e := eventEngine(t)
	for _, sample := range []struct{ kind, text, hit, tag, role, want string }{
		{"deceased", "Деревни Озерной крестьянина Луки Иванова сын Павел", "Иванова", "patronymic", "father", "Луки Иванова"},
		{"deceased", "Села Высокого крестьянин (Петр) Иван Андреев", "Иван", "given_name", "deceased", "Иван Андреев"},
		{"deceased", "Села Высокого крестьянская вдова  Ирина Петрова", "Ирина", "given_name", "deceased", "Ирина Петрова"},
		{"bride", "Крестьянина Луки Сергеева дочь Ирина Лукина православного вероисповедания", "Ирина", "given_name", "bride", "Ирина Лукина"},
		{"groom", "крестьянина Луки Сергеева сын Иван Лукин правосланого вероисповедания", "Иван", "given_name", "groom", "Иван Лукин"},
	} {
		start := strings.Index(sample.text, sample.hit)
		result := runMetricRole(t, e, sample.kind, sample.text, Context{}, ner.Span{Type: sample.tag, Start: start, End: start + len(sample.hit), Surface: sample.hit})
		if !slices.ContainsFunc(result.Roles, func(a Assignment) bool {
			return a.Role == sample.role && slices.ContainsFunc(result.Mentions, func(m Mention) bool { return m.ID == a.Evidence[0] && m.Span.Surface == sample.want })
		}) {
			t.Fatal(sample, result.Roles, result.Issues)
		}
	}
}

func TestSponsorFallbackStaysWithinOneReading(t *testing.T) {
	e := eventEngine(t)
	text := "вдова Нина Сергеева и Юрий Иванов"
	a, b := strings.Index(text, "Нина"), strings.Index(text, " и ")
	c := strings.Index(text, "Юрий")
	spans := []ner.Span{
		{Start: a, End: b, Type: "person"},
		{Start: c, End: len(text), Type: "person"},
		{Start: a, End: a + len("Нина"), Type: "given_name", Attrs: map[string]string{"gender": "female"}},
		{Start: c + len("Юрий "), End: len(text), Type: "surname", Attrs: map[string]string{"gender": "male"}},
	}
	// The surname cannot stand in for the configured given_name.
	if id := partEvidence([]Mention{{ID: "label", Field: "other", Span: spans[2]}}, "f", spans[0], "given_name", map[string]string{"gender": "female"}); id != "" {
		t.Fatal(id)
	}
	got := runMetricRole(t, e, "godparents", text, Context{}, spans...)
	if len(got.Roles) != 2 || got.Roles[0].Role != "godmother" || got.Roles[1].Role != "godparent" {
		t.Fatal(got.Roles)
	}
	for _, class := range []string{"{role: x, attrs: {gender: female}}", "{role: x, part: given_name}", "{role: x, part: given_name, attrs: {gender: ''}}", "{role: x, part: given_name, attrs: {gender: female}, pattern: '['}"} {
		if _, err := compileScript("version: 1\nrules: [{id: bad, phase: roles, field: x, match: {mode: list, role: p, classes: [" + class + "]}}]"); err == nil {
			t.Fatal(class)
		}
	}
}

func TestBracketedWordIsNotASecondDeceased(t *testing.T) {
	e := eventEngine(t)
	for _, note := range []string{"", "(Михаил) "} {
		raw := "Села Высокого крестьянин " + note + "Антон Степанов"
		idx := strings.Index(raw, "Антон")
		got := runMetricRole(t, e, "deceased", raw, Context{}, ner.Span{Start: idx, End: idx + len("Антон"), Type: "given_name", Surface: "Антон"})
		if len(got.Roles) != 1 || got.Roles[0].Role != "deceased" || len(got.Entities) != 1 {
			t.Fatal(got.Roles)
		}
		if note == "" {
			if len(got.Facts) != 0 {
				t.Fatal(got.Facts)
			}
			continue
		}
		if len(got.Facts) != 1 || got.Facts[0].Kind != "reading_note" || got.Facts[0].Args["note"] != "Михаил" || got.Facts[0].Args["subject"] != got.Roles[0].Entity || len(got.Facts[0].Evidence) == 0 {
			t.Fatal(got.Facts)
		}
	}
}

func TestRelativeDoesNotReceiveAge(t *testing.T) {
	e := eventEngine(t)
	for _, marker := range []string{"сын", "дочь", "жена"} {
		end := "Елена"
		if marker == "сын" {
			end = "Лев"
		}
		words := "Села Высокого крестьянина Петра Андреева " + marker + " " + end
		if marker == "жена" {
			words += " Петрова"
		}
		start := strings.Index(words, "Петра")
		field := Field{ID: "person", Kind: "deceased", Text: words, Revision: "1"}
		req := Request{Record: Event{ID: "ev", Kind: "metric_death", Revision: "1"}, Fields: []Field{field, {ID: "how", Kind: "age", Revision: "1", Text: "5 дней"}}}
		out := Result{Mentions: []Mention{{ID: "parent", Field: "person", Span: ner.Span{Type: "given_name", Start: start, End: start + len("Петра")}}, {ID: "kid", Field: "person", Span: ner.Span{Type: "given_name", Start: strings.Index(words, end), End: strings.Index(words, end) + len(end)}}}}
		if err := e.evaluate(context.Background(), req, &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Roles) != 2 {
			t.Fatal(marker, out.Roles)
		}
		var who string
		for _, a := range out.Roles {
			if a.Role == "deceased" {
				who = a.Entity
			}
		}
		if who == "" || !slices.ContainsFunc(out.Facts, func(q Fact) bool { return q.Kind == "age_at_event" && q.Args["subject"] == who }) {
			t.Fatal(marker, out.Facts)
		}
		if !slices.ContainsFunc(out.Mentions, func(m Mention) bool { return strings.HasSuffix(who, m.ID) && strings.HasPrefix(m.Span.Surface, end) }) {
			t.Fatal(marker, who)
		}
	}
}
