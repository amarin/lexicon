package record

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func TestWrittenDurations(t *testing.T) {
	p := eventEngine(t).program.parsers["ru"]
	for _, tc := range []struct {
		q, unit  string
		num, den int64
	}{
		{"1 1/2 нед", "week", 3, 2}, {"2 мес 3 дня", "day", 3, 1}, {"2м3д", "day", 3, 1}, {"1,5мес", "month", 3, 2}, {"17л 6м 10д", "day", 10, 1}, {"17 лет 8 месяцев 25 дней", "day", 25, 1}, {"1/7н", "week", 1, 7}, {"3дн.", "day", 3, 1}, {"3 л", "year", 3, 1}, {"1 г.", "year", 1, 1}, {"2 недели", "week", 2, 1}, {"2мѣс", "month", 2, 1},
	} {
		got, err := p.Parse(tc.q, "")
		if err != nil {
			t.Fatal(tc.q, err)
		}
		if got.Raw != tc.q || got.Parts[len(got.Parts)-1] != (Quantity{tc.unit, tc.num, tc.den}) {
			t.Errorf("%s: %+v", tc.q, got)
		}
	}
	for _, raw := range []string{"1", "1/0 мес", "2 г 1 год", "2 д 3 м", "?", "3 нед потом", "2 мес. 1/0 д", "1/2н 2д", "-4", "1 2/2 л", "2мес 1мес", "1м.1м", "1год1л", "12..", "0/0", "1 1/2 4м"} {
		if _, err := p.Parse(raw, ""); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
func TestSourceCalendar(t *testing.T) {
	parser := eventEngine(t).program.parsers["ru"]
	for _, tc := range []struct{ iso, calendar, age, low, high, start, end string }{
		{"1896-03-20", "julian", "2 нед", "1896-03-06", "1896-03-06", "1896-02-29", "1896-03-06"},
		{"1900-03-01", "julian", "1д", "1900-02-29", "1900-02-29", "1900-02-29", "1900-02-29"},
		{"1900-03-01", "gregorian", "1д", "1900-02-28", "1900-02-28", "1900-02-28", "1900-02-28"},
		{"1900-03-01", "julian", "1 1/2 нед", "1900-02-19", "1900-02-20", "", ""},
		{"1896-06-05", "julian", "1 1/2 мес", "1896-04-20", "1896-04-20", "", ""},
		{"1900-02-28", "gregorian", "1 месяц", "1900-01-28", "1900-01-28", "1900-01-01", "1900-01-31"},
		{"1896-01-07", "julian", "17 лет 8 месяцев 25 дней", "1878-04-13", "1878-04-13", "1878-04-13", "1878-04-13"},
		{"1900-03-20", "julian", "2 мес 3 дня", "1900-01-17", "1900-01-17", "1900-01-17", "1900-01-17"},
	} {
		a, err := parser.Parse(tc.age, "")
		if err != nil {
			t.Fatal(err)
		}
		val := KnownValue{Value: tc.iso, Calendar: tc.calendar, Precision: "day"}
		got, err := EstimateBirth(val, a, "preceding_interval")
		if err != nil || got.From != tc.start || got.To != tc.end || got.ApproxFrom != tc.low || got.ApproxTo != tc.high || got.Calendar != tc.calendar {
			t.Fatalf("%+v => %+v %v", tc, got, err)
		}
	}
}
func TestCompletedMonthRoundTrip(t *testing.T) {
	for _, cal := range []string{"gregorian", "julian"} {
		for y := 1899; y <= 1901; y++ {
			for month := 1; month <= 12; month++ {
				event := civilDay{year: y, month: month, day: 1, calendar: cal}
				event.day = event.length()
				for n := 1; n <= 13; n++ {
					d := Duration{Parts: []Quantity{{"month", int64(n), 1}}}
					got, err := EstimateBirth(KnownValue{Value: event.String(), Calendar: cal, Precision: "day"}, d, "")
					if err != nil {
						t.Fatal(err)
					}
					for _, test := range []struct {
						key   string
						delta int
						ok    bool
					}{{got.From, -1, false}, {got.From, 0, true}, {got.To, 0, true}, {got.To, 1, false}} {
						b, err := parseCivil(KnownValue{Value: test.key, Calendar: cal, Precision: "day"})
						if err != nil {
							t.Fatal(err)
						}
						b = b.at(b.ordinal() + test.delta)
						ok := b.shift(n).ordinal() <= event.ordinal() && b.shift(n+1).ordinal() > event.ordinal()
						if ok != test.ok {
							t.Fatal(cal, event, n, b, got)
						}
					}
				}
			}
		}
	}
}
func TestAgeSubjectCardinality(t *testing.T) {
	e := eventEngine(t)
	req := Request{Record: Event{ID: "e", Kind: "metric_death", Revision: "1"}, Fields: []Field{
		{ID: "who", Kind: "deceased", Text: "Имя", Revision: "1"},
		{ID: "n", Kind: "age", Text: "2н", Revision: "1"},
		{ID: "date", Kind: "died", Text: "1896-03-20", Revision: "1"}},
		Known: Context{Revision: "3", Values: []KnownValue{{ID: "d", Field: "date", Type: "date", Value: "1896-03-20", Precision: "day", Calendar: "julian"}}}}
	run := func(code string, expected int) {
		t.Helper()
		got, err := e.Extract(context.Background(), req)
		if err != nil || len(got.Observations) != 1 || len(got.Facts) != expected || code != "" && !slices.ContainsFunc(got.Issues, func(i Issue) bool { return i.Code == code }) {
			t.Fatal(err, code, got.Issues, got.Facts)
		}
	}
	run("missing", 0)
	add := func(id, state string) {
		req.Known.Entities = append(req.Known.Entities, Entity{ID: id, Type: "person"})
		req.Known.Mentions = append(req.Known.Mentions, Reference{ID: "m" + id, Entity: id, Field: "who", Range: Bounds{0, 6}})
		req.Known.Roles = append(req.Known.Roles, Assignment{ID: "r" + id, Role: "deceased", Entity: id, Evidence: []string{"m" + id}, State: state})
	}
	add("a", "proposed")
	run("", 2)
	add("b", "proposed")
	run("ambiguous", 0)
	req.Known.Roles[1].State = "confirmed"
	run("", 2)
	req.Known.Roles[0].State = "confirmed"
	run("conflict", 0)
	req.Known.Roles[0].State = "rejected"
	run("", 2)
	req.Known.Values[0].Precision = "year"
	run("imprecise_date", 1)
	req.Known.Values[0].Precision = "day"
	req.Known.Values[0].Calendar = ""
	run("unknown_calendar", 1)
	req.Known.Values[0].Calendar = "julian"
	other := req.Known.Values[0]
	other.ID = "d2"
	other.Value = "1896-03-21"
	req.Known.Values = append(req.Known.Values, other)
	run("ambiguous", 1)
	req.Known.Values = nil
	run("missing_date", 1)
}
func TestUnknownChildAndTwoSpouses(t *testing.T) {
	e := eventEngine(t)
	run := func(kind string, values ...string) Result {
		req := Request{Record: Event{ID: "e", Kind: kind, Revision: "1"}}
		for n := 0; n < len(values); n += 2 {
			k := values[n]
			req.Fields = append(req.Fields, Field{ID: k, Kind: k, Revision: "1", Text: values[n+1]})
			if k == "date" || k == "died" {
				req.Known.Revision = "1"
				req.Known.Values = []KnownValue{{ID: "d", Field: k, Type: "date", Value: values[n+1], Precision: "day", Calendar: "julian"}}
			}
		}
		res, err := e.Extract(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	got := run("metric_death", "deceased", "крестьянина Льва сын <...>", "age", "2н", "died", "1896-03-20")
	if len(got.Entities) != 1 || !got.Entities[0].Unnamed || len(got.Facts) != 2 || got.Facts[0].Args["subject"] != got.Entities[0].ID {
		t.Fatal(got.Roles, got.Facts)
	}
	req := Request{Record: Event{ID: "m", Kind: "metric_marriage", Revision: "1"}, Known: Context{Revision: "1", Values: []KnownValue{{ID: "day", Field: "date", Type: "date", Precision: "day", Calendar: "julian", Value: "1896-01-07"}}}}
	for _, k := range []string{"groom", "bride", "groom_age", "bride_age", "date"} {
		req.Fields = append(req.Fields, Field{ID: k, Kind: k, Revision: "1", Text: map[string]string{"groom_age": "19", "bride_age": "24", "date": "1896-01-07"}[k]})
		if k == "groom" || k == "bride" {
			id := fmt.Sprintf("%s-id", k)
			req.Known.Entities = append(req.Known.Entities, Entity{ID: id, Type: "person"})
			req.Known.Roles = append(req.Known.Roles, Assignment{ID: "claim-" + id, Role: k, Entity: id, State: "confirmed", Field: k})
		}
	}
	got, err := e.Extract(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	estimates := map[string]string{}
	for _, f := range got.Facts {
		if f.Kind == "birth_estimate" {
			estimates[f.Args["subject"]] = f.Values["estimate"].Estimate.ApproxFrom
		}
	}
	if len(estimates) != 2 || estimates["bride-id"] != "1872-01-07" || estimates["groom-id"] != "1877-01-07" {
		t.Fatal(estimates, got.Issues)
	}
}

func TestFocusedAge(t *testing.T) {
	e := eventEngine(t)
	req := Request{Record: Event{ID: "m", Kind: "metric_marriage", Revision: "1"}, Known: Context{Revision: "1"}, Focus: []string{"bride_age"}}
	for _, role := range []string{"bride", "groom"} {
		req.Fields = append(req.Fields, Field{ID: role, Kind: role, Revision: "1"}, Field{ID: role + "_age", Kind: role + "_age", Revision: "1", Text: "19"})
		req.Known.Entities = append(req.Known.Entities, Entity{ID: role, Type: "person"})
		req.Known.Roles = append(req.Known.Roles, Assignment{ID: "r-" + role, Role: role, Entity: role, State: "confirmed", Field: role})
	}
	got, err := e.Extract(context.Background(), req)
	if err != nil || len(got.Facts) != 1 || got.Facts[0].Args["subject"] != "bride" {
		t.Fatal(err, got.Facts)
	}
}

func TestAlternativeLimitKeepsSharedInputs(t *testing.T) {
	e := eventEngine(t)
	req := Request{Record: Event{ID: "m", Kind: "metric_marriage", Revision: "1"}, Known: Context{Revision: "1"}, Focus: []string{"bride_age"}}
	for _, role := range []string{"bride", "groom"} {
		req.Fields = append(req.Fields, Field{ID: role, Kind: role, Revision: "1"}, Field{ID: role + "_age", Kind: role + "_age", Revision: "1", Text: "19"})
		req.Known.Entities = append(req.Known.Entities, Entity{ID: role, Type: "person"})
		req.Known.Roles = append(req.Known.Roles, Assignment{ID: "r-" + role, Role: role, Entity: role, State: "confirmed", Field: role})
	}
	req.Known.Alternatives = make([][]string, 65)
	for i := range req.Known.Alternatives {
		req.Known.Alternatives[i] = []string{"r-groom"}
	}
	got, err := e.Extract(context.Background(), req)
	if err != nil || len(got.Issues) != 1 || got.Issues[0].Code != "limit_exceeded" || len(got.Roles) != 1 || got.Roles[0].ID != "r-bride" || len(got.Observations) != 2 || len(got.Facts) != 0 || len(got.Alternatives) != 0 {
		t.Fatal(err, got.Issues, got.Roles, got.Observations, got.Facts)
	}
}
