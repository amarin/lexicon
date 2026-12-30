package record

import (
	"context"
	"errors"
	"github.com/amarin/lexicon/internal/fakedict"
	"testing"
	"testing/fstest"
)

const familyScript = `version: 1
kinds:
  spouse: {left: entity.person, right: entity.person}
  status: {subject: entity.person, concept: concept}
  child_of: {parent: entity.person, child: entity.person}
  attribute: {subject: entity.person, label: text}
rules:
  - id: local-widow
    phase: roles
    field: notes
    match: {mode: implicit, role: widow, pattern: 'вдова'}
  - id: spouse
    phase: roles
    field: notes
    match: {mode: implicit, role: former, pattern: 'умершего солдата'}
  - id: male
    phase: roles
    field: notes
    match: {mode: implicit, role: man, pattern: 'дворянин|мещанин'}
  - id: owner
    phase: roles
    field: notes
    match: {mode: pronoun, role: antecedent, pronoun: man, scope: clause, pattern: 'его'}
  - id: juvenile
    phase: roles
    field: notes
    match: {mode: implicit, role: daughter, pattern: 'дочь'}
  - id: bind
    phase: facts
    field: notes
    match: {mode: property, pattern: 'дочь'}
    select:
      parent: {role: antecedent, scope: clause, count: 1}
      kid: {role: daughter, scope: field, count: 1}
    emit: [{kind: child_of, args: {child: $kid, parent: $parent}, basis: explicit}]
  - id: status
    phase: facts
    field: notes
    match: {mode: property, pattern: 'вдова'}
    select:
      widow: {role: widow, scope: field, count: 1}
    emit: [{kind: status, args: {subject: $widow, concept: widow}, basis: explicit}]
  - id: implicit-spouse
    phase: facts
    field: notes
    match: {mode: property, pattern: 'умершего солдата'}
    select:
      lady: {role: widow, scope: clause, count: 1}
      soldier: {role: former, scope: field, count: 1}
    emit:
      - {kind: spouse, args: {left: $lady, right: $soldier}, basis: inferred}
      - {kind: status, args: {subject: $soldier, concept: soldier}, basis: explicit}
  - id: shared
    phase: facts
    field: notes
    match: {mode: property, pattern: 'оба (?P<belief>православные)'}
    select:
      a: {role: man, scope: clause, count: 1}
      b: {role: widow, scope: clause, count: 1}
    emit:
      - {kind: attribute, args: {subject: $a, label: $belief}, basis: explicit}
      - {kind: attribute, args: {subject: $b, label: $belief}, basis: explicit}
`

func compileScript(raw string) (*Engine, error) {
	return Compile(context.Background(), Config{Analyzer: fakedict.NewAnalyzer(), Bundle: fstest.MapFS{"events.yaml": {Data: []byte(raw)}}})
}
func phrase(raw string) Request {
	return Request{Record: Event{ID: "e", Kind: "notes", Revision: "1"}, Fields: []Field{{ID: "n", Kind: "notes", Revision: "1", Text: raw}}}
}
func TestScopedReadings(t *testing.T) {
	e, err := compileScript(familyScript)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		text  string
		n     int
		issue string
	}{
		{"дворянин и его дочь", 1, ""},
		{"дворянин и мещанин и его дочь", 0, "ambiguous"},
		{"дворянин; его дочь", 0, "missing"},
		{"дворянин и вдова, оба православные", 3, ""},
		{"не вдова", 1, ""},
		{"вдова умершего солдата", 3, ""},
		{"вдова", 1, ""},
	} {
		r, err := e.Extract(context.Background(), phrase(c.text))
		if err != nil || len(r.Facts) != c.n {
			t.Fatal(c, err, r.Issues, len(r.Facts))
		}
		if c.issue != "" && (len(r.Issues) == 0 || r.Issues[0].Code != c.issue) {
			t.Fatal(c, r.Issues)
		}
		if c.text == "не вдова" && !r.Facts[0].Negative {
			t.Fatal("negation")
		}
		if c.text == "вдова умершего солдата" && r.Facts[0].Args["subject"] == r.Facts[2].Args["subject"] {
			t.Fatal("shared status")
		}
	}
}
func TestCompletionGuards(t *testing.T) {
	for _, doc := range []string{
		"version: 1\nrules: [{id: wrong, phase: roles, field: x, match: {mode: unknown, role: helper}}]",
		"version: 1\nrules: [{id: x, phase: derive, require: {a: {from: y, kind: a, count: 1}}}, {id: y, phase: derive, require: {b: {from: x, kind: b, count: 1}}}]",
		"version: 1\nkinds: {a: {b: entity.person}}\nrules: [{id: x, phase: facts, emit: [{kind: a, args: {b: $event}, basis: explicit}]}]",
		"version: 1\nkinds: {a: {b: entity.person}}\nrules: [{id: x, phase: facts, emit: [{kind: a, args: {b: $missing}, basis: explicit}]}]",
		"version: 1\nrules: [{id: x, phase: roles, field: who, match: {mode: slot, role: p, pattern: '(bad'}}]",
	} {
		if _, err := compileScript(doc); err == nil {
			t.Fatal(doc)
		}
	}
	eng, err := compileScript("version: 1\nbudget: 1\nrules: [{id: x, phase: roles, field: notes, match: {mode: implicit, role: p, pattern: 'name'}}]")
	if err != nil {
		t.Fatal(err)
	}
	got, err := eng.Extract(context.Background(), phrase("name name name"))
	if !errors.Is(err, ErrBudget) || len(got.Roles) != 0 {
		t.Fatal(got, err)
	}
}
