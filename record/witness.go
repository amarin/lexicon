package record

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/ner"
)

// ErrStale indicates that the host dictionaries changed after compilation.
var ErrStale = errors.New("record: dictionary snapshot changed")

// WitnessSelector suggests a personal reading without changing geographic spans.
type WitnessSelector struct {
	Field, Heading, Join string
}

func (e *Engine) witnesses(out *Result, f Field) {
	terms := e.analyzer.Analyze(f.Text, e.profile, lexicon.ModeFull)
	spans := map[int][]ner.Span{}
	for _, m := range out.Mentions {
		if m.Field == f.ID {
			spans[m.Span.Start] = append(spans[m.Span.Start], m.Span)
		}
	}
	has := func(pos int, kind string) bool {
		for _, s := range spans[pos] {
			if s.Type == kind {
				return true
			}
		}
		return false
	}
	for j := 2; j < len(terms); j++ {
		place := terms[j]
		first := terms[j-1].Token
		prev := terms[j-2].Token
		if !has(first.Start, "given_name") || !has(place.Token.Start, "settlement") || first.SentenceEnd || prev.SentenceEnd {
			continue
		}
		for _, s := range spans[place.Token.Start] {
			if s.Type != "settlement" || s.End != place.Token.End {
				continue
			}
			why := "estate"
			if !has(prev.Start, "estate") {
				header := strings.ToLower(e.witness.Heading)
				prefix := strings.ToLower(f.Text[:prev.Start])
				pos := strings.LastIndex(prefix, header)
				if !strings.EqualFold(prev.Raw, e.witness.Join) || pos < 0 {
					continue
				}
				tail := strings.TrimSpace(prefix[pos+len(header):])
				if len(tail) == 0 || !strings.ContainsAny(tail[:1], ":-") || strings.ContainsAny(tail[1:], ":;\n") {
					continue
				}
				why = "conjunction"
			}

			for _, l := range place.Lemmas {
				if !slices.Contains(strings.FieldsFunc(l.Tag, func(c rune) bool { return c == ',' || c == ' ' }), "Surn") {
					continue
				}

				if !slices.ContainsFunc(s.Alternatives, func(a ner.Alternative) bool { return a.Type == "surname" }) {
					out.Issues = append(out.Issues, Issue{Code: "surname_blocked_by_settlement", Field: f.ID, Start: s.Start, End: s.End})
				}
				// Keep the winning place and its name part addressable. The
				// competing grouping does not fabricate a dictionary entry.
				candidate := Mention{
					ID:    strconv.Quote(f.ID) + ":" + why + ":" + strconv.Itoa(first.Start),
					Field: f.ID,
					Span: ner.Span{
						Start: first.Start, End: s.End, RuneStart: first.RuneStart, RuneEnd: s.RuneEnd,
						Surface: f.Text[first.Start:s.End], Type: "person",
						Evidence: []string{why, l.Tag},
					},
				}
				for _, part := range out.Mentions {
					if part.Field != f.ID {
						continue
					}
					if (part.Span.Start == first.Start && part.Span.Type == "given_name") || (part.Span.Start == s.Start && part.Span.End == s.End && part.Span.Type == "settlement") {
						candidate.Parts = append(candidate.Parts, part.ID)
					}
				}
				out.Candidates = append(out.Candidates, candidate)
				break
			}
		}
	}
}
