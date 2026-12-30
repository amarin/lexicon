package record

import (
	"reflect"
	"strings"
	"testing"

	"github.com/amarin/lexicon/textnorm"
)

func TestTokenProfileCorpus(t *testing.T) {
	load := func(file string) *textnorm.TokenProfile {
		cfg := "version: 1\nmarks:\n  - {open: '(', suffix: '?)', after: [крестьянин], follow: title, enclosing: person}\n"
		prefixes := "девица, вдова"
		if file == "extended" {
			cfg += "  - {open: '[', suffix: '?]', after: [мещанин], follow: title, enclosing: person}\n"
			prefixes += ", восприемница"
		}
		p, e := LoadTokenProfile(strings.NewReader(cfg + "split: [{prefixes: [" + prefixes + "], min_letters: 3}]"))
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	basic, extended := load("tokenProfile"), load("extended")
	for _, test := range []struct {
		s    string
		a, b int
	}{
		{"крестьянин (Иван?) Петров", 3, 3},
		{"мещанин [Лука?] Павлов", 6, 3},
		{"восприемницаАнна", 1, 2},
		{"вдоваАнна", 2, 2},
		{"девицаАлександра", 2, 2},
		{"девицаанна", 1, 1},
		{"ИванПетров", 1, 1},
		{"Иван (Иванов?), оба", 7, 7},
		{"деревни (Название?) Иван", 6, 6},
		{"девицаА", 1, 1},
		{"Кто? Иван", 3, 3},
	} {
		for idx, p := range []*textnorm.TokenProfile{basic, extended} {
			ts := textnorm.TokenizeProfile(textnorm.Rules{}, test.s, p)
			if len(ts) != []int{test.a, test.b}[idx] {
				t.Errorf("%s profile %d count %d", test.s, idx, len(ts))
			}
			for _, tok := range ts {
				if tok.Raw != test.s[tok.Start:tok.End] || tok.Raw != string([]rune(test.s)[tok.RuneStart:tok.RuneEnd]) {
					t.Fatal("range")
				}
			}
		}
	}
	for _, raw := range []string{"version: 2", "version: 1\nunknown: true", "version: 1\n---\nversion: 1", "version: 1\nsplit: [{prefixes: [''], min_letters: 3}]"} {
		if _, err := LoadTokenProfile(strings.NewReader(raw)); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestQuestionAndParagraphs(t *testing.T) {
	p, err := LoadTokenProfile(strings.NewReader("version: 1\nmarks: [{open: '(', suffix: '?)', after: [крестьянин], follow: title, enclosing: person}]"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"крестьянин (Имя?)\n\nСело", "крестьянин (Отец?) правда", "крестьянин (Ива́н?)\n\nСледующий", "крестьянин (Имя?)? Следующий", "крестьянин (Имя?)\u2029Петров"} {
		if !reflect.DeepEqual(textnorm.TokenizeProfile(textnorm.Rules{}, s, p), textnorm.Tokenize(textnorm.Rules{}, s)) {
			t.Error(s)
		}
	}
}
