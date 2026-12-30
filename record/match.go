package record

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/amarin/lexicon/ner"
)

// ErrBudget signals that the entire tentative result must be discarded.
var ErrBudget = errors.New("record: execution limit exceeded")

func (x *execution) persons(f Field, m *matcher) []ner.Span {
	var people []ner.Span
	spans := map[string]bool{}
	for _, v := range x.out.Mentions {
		if v.Field != f.ID {
			continue
		}
		s := v.Span
		spans[fmt.Sprintf("%s:%d:%d", s.Type, s.Start, s.End)] = true
		if s.Type == "person" {
			people = append(people, s)
		}
	}
	for _, v := range x.out.Candidates {
		if v.Field == f.ID {
			people = append(people, v.Span)
		}
	}
	for _, candidate := range x.out.Mentions {
		if candidate.Field != f.ID || !slices.Contains(m.Fallback, candidate.Span.Type) {
			continue
		}
		c := candidate.Span
		if m.reject != nil && m.reject.MatchString(c.Surface) {
			continue
		}
		// Slot fallback is resolved within its capture, after whole persons.
		if m.Mode == "slot" && m.after == nil {
			continue
		}
		if m.after != nil {
			loc := m.after.FindStringIndex(f.Text[c.End:])
			if loc == nil || loc[0] != 0 {
				continue
			}
			c.End += loc[1]
			if slices.ContainsFunc(x.out.Mentions, func(v Mention) bool {
				return v.Field == f.ID && slices.Contains(m.Exclude, v.Span.Type) && v.Span.Start < c.End && v.Span.End > c.Start
			}) {
				continue
			}
			c.Surface = f.Text[c.Start:c.End]
		}
		people = append(people, c)
	}
	slices.SortStableFunc(people, func(a, b ner.Span) int { return a.Start - b.Start })
	if m.join != nil {
		merged := []ner.Span{}
		for _, c := range people {
			if len(merged) > 0 {
				prev := &merged[len(merged)-1]
				if prev.End < c.Start && m.join.MatchString(f.Text[prev.End:c.Start]) && spans[fmt.Sprintf("given_name:%d:%d", prev.Start, prev.End)] && spans[fmt.Sprintf("patronymic:%d:%d", c.Start, c.End)] {
					prev.End = c.End
					continue
				}
			}
			merged = append(merged, c)
		}
		people = merged
	}
	return people
}

func (x *execution) match(r statement, f Field, consume func(binding) error) error {
	m := r.Match
	source := f.Text
	people := x.persons(f, m)
	process := func(a, b int, role string, vars map[string]Argument, partID string) error {
		if err := x.spend(); err != nil {
			return err
		}
		originalA, originalB := a, b
		if m.Mode == "slot" {
			for a < b && strings.ContainsRune(" ,.?()\t\n", rune(source[a])) {
				a++
			}
			for b > a && strings.ContainsRune(" ,.?()\t\n", rune(source[b-1])) {
				b--
			}
		}
		missing := a == b || strings.Contains(source[a:b], "<")
		if m.Mode == "slot" && m.reject != nil && m.reject.MatchString(source[a:b]) {
			return nil
		}
		doubt := m.Mode == "slot" && !missing && m.doubt != nil && m.doubt.MatchString(source[originalA:originalB])
		if doubt {
			x.issue("uncertain_reading", binding{field: f, start: originalA, end: originalB})
		} else if m.Mode == "slot" && !missing {
			hits := []ner.Span{}
			for _, s := range people {
				if a < s.End && b > s.Start && (!m.AtStart || s.Start == a) {
					hits = append(hits, s)
				}
			}
			if len(hits) == 0 && !m.AtStart {
				for _, v := range x.out.Mentions {
					if v.Field == f.ID && slices.Contains(m.Fallback, v.Span.Type) && a <= v.Span.Start && v.Span.End <= b {
						hits = append(hits, v.Span)
					}
				}
			}
			switch {
			case len(hits) == 0:
				missing = true
			case m.before != nil && m.before.MatchString(source): // keep the template bounds
			case len(hits) == 1:
				a, b = hits[0].Start, hits[0].End
			default:
				x.issue("ambiguous_mention", binding{field: f, start: a, end: b})
				return nil
			}
		}
		if m.Review != "" && missing {
			x.issue(m.Review, binding{field: f, start: a, end: b})
		}
		if missing && !m.Unnamed {
			return nil
		}
		if missing {
			marker := m.before.FindStringIndex(source)
			if marker == nil {
				return nil
			}
			a, b = marker[0], marker[1]
		}
		reading := source[a:b]
		if m.Mode == "slot" && m.before != nil && !missing && len(strings.Fields(reading)) > 1 {
			for _, token := range x.out.Mentions {
				if token.Field == f.ID && token.Span.Start >= a && token.Span.End <= b && token.Span.Type == "settlement" {
					x.issue("alternative_place", binding{field: f, start: token.Span.Start, end: token.Span.End})
					break
				}
			}
		}
		if missing {
			x.issue("unresolved_name", binding{field: f, start: originalA, end: originalB})
		}

		evidence := x.mention(f, a, b, "reading")
		bind := binding{field: f, start: a, end: b, vars: vars, evidence: []string{evidence}, uncertain: doubt || missing || strings.Contains(reading, "?") || strings.Contains(source[originalA:originalB], "?")}
		if partID != "" {
			if x.classConflict(m, role, bind, partID) {
				return nil
			}
			bind.evidence = append(bind.evidence, partID)
		}
		if doubt {
			bind.evidence = append(bind.evidence, x.mention(f, originalA, originalB, "annotation"))
		}
		bind.vars["$event"] = Argument{Type: "event", Value: x.req.Record.ID}
		bind.vars["$match"] = Argument{Type: "text", Value: reading}
		if m.Mode == "property" {
			bind.negative = strings.HasSuffix(strings.TrimSpace(source[:a]), " не") || strings.TrimSpace(source[:a]) == "не"
		} else {
			id := ""
			if m.Mode == "pronoun" {
				var ok bool
				id, ok = x.unique(&bind, selector{Role: m.Pronoun, Scope: m.Scope})
				if !ok {
					return nil
				}
				bind.evidence = bind.evidence[:1]
				x.out.Roles = append(x.out.Roles, Assignment{ID: "reference:" + r.ID + ":" + evidence, Role: role, Entity: id, Rule: r.ID, State: "proposed", Uncertain: bind.uncertain, Evidence: []string{evidence}, Field: f.ID})
			} else {
				id = x.assign(r, bind, role, missing || m.Mode == "implicit")
			}
			if id == "" {
				return nil
			}
			bind.vars["$self"] = Argument{Type: "entity.person", Value: id}
		}
		return consume(bind)
	}
	if m.Mode == "list" {
		role := m.Role
		headers := sortedKeys(m.Headers)
		for _, v := range clauses.FindAllStringIndex(source, x.remaining+1) {

			for _, s := range people {
				if s.Start < v[0] || s.End > v[1] {
					continue
				}
				prefix := source[v[0]:s.Start]
				rightmost := -1
				for _, k := range headers {
					if n := lastHeading(source[:s.Start], k); n > rightmost {
						role = m.Headers[k]
						rightmost = n
					}
				}
				label := role
				if m.Join != "" {
					if n := strings.LastIndex(prefix, m.Join); n >= 0 {
						prefix = prefix[n+len(m.Join):]
					}
				}
				partID := ""
				for j, c := range m.Classes {
					if !m.classes[j].MatchString(prefix) {
						continue
					}
					if c.Part != "" {
						partID = partEvidence(x.out.Mentions, f.ID, s, c.Part, c.Attrs)
						if partID == "" {
							continue
						}
					}
					label = c.Role
					break
				}
				if err := process(s.Start, s.End, label, map[string]Argument{}, partID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, match := range m.re.FindAllStringSubmatchIndex(source, x.remaining+1) {
		a, b := match[0], match[1]
		vars := map[string]Argument{}
		for j, name := range m.re.SubexpNames() {
			if name == "" || match[2*j] < 0 {
				continue
			}
			u, v := match[2*j], match[2*j+1]
			vars["$"+name] = Argument{Type: "text", Value: source[u:v]}
			if name == "who" {
				a, b = u, v
			}
		}
		if m.Mode == "slot" && m.re.SubexpIndex("who") >= 0 && match[2*m.re.SubexpIndex("who")] < 0 {
			continue
		}
		if err := process(a, b, m.Role, vars, ""); err != nil {
			return err
		}
	}
	return nil
}

var clauses = regexp.MustCompile(`[^:.,;\n]+`)

func (e *Engine) evaluate(ctx context.Context, req Request, out *Result) error {
	return e.evaluateRules(ctx, req, out, false)
}

// On budget exhaustion, read literal values without resolving participants
// or emitting any conclusions from the incomplete set of alternatives.
func (e *Engine) evaluateRules(ctx context.Context, req Request, out *Result, observationsOnly bool) error {
	p := e.program
	x := execution{ctx: ctx, p: p, req: req, out: out, remaining: p.Budget, fields: map[string]Field{}, mentions: map[string]Mention{}, assignments: map[string]bool{}, facts: map[string]int{}}
	for _, f := range req.Fields {
		x.fields[f.ID] = f
	}
	for _, m := range out.Mentions {
		x.mentions[m.ID] = m
	}
	for _, ref := range req.Known.Mentions {
		f := x.fields[ref.Field]
		x.mentions[ref.ID] = Mention{ID: ref.ID, Field: f.ID, Span: ner.Span{Start: ref.Range.Start, End: ref.Range.End, RuneStart: utf8.RuneCountInString(f.Text[:ref.Range.Start]), RuneEnd: utf8.RuneCountInString(f.Text[:ref.Range.End]), Surface: f.Text[ref.Range.Start:ref.Range.End], Type: "person"}}
	}
	for _, rule := range p.Rules {
		if observationsOnly && rule.Parse == nil {
			continue
		}
		if rule.Event != "" && rule.Event != req.Record.Kind {
			continue
		}
		for _, f := range req.Fields {
			if rule.Field != "" && rule.Field != f.Kind {
				continue
			}
			if err := x.spend(); err != nil {
				return err
			}
			if rule.Each != nil {
				ids, deps := x.resolve(*rule.Each, binding{field: f})
				if rule.Each.Limit > 0 && len(ids) > rule.Each.Limit {
					x.issue("limit_exceeded", binding{field: f})
					break
				}
				for _, entity := range ids {
					b := binding{field: f, vars: map[string]Argument{"$self": {Type: "entity.person", Value: entity}, "$event": {Type: "event", Value: req.Record.ID}}}
					for _, a := range out.Roles {
						if a.Entity == entity && slices.Contains(deps, a.ID) {
							b.deps = append(b.deps, a.ID)
							b.evidence = append(b.evidence, a.Evidence...)
							b.uncertain = b.uncertain || a.Uncertain
						}
					}
					if err := x.apply(rule, b); err != nil {
						return err
					}
				}
				break
			}
			if rule.Match != nil {
				if err := x.match(rule, f, func(b binding) error { return x.apply(rule, b) }); err != nil {
					return err
				}
				continue
			}
			b := binding{field: f, end: len(f.Text), vars: map[string]Argument{}}
			b.vars["$event"] = Argument{Type: "event", Value: req.Record.ID}
			if rule.Parse != nil {
				a := rule.Parse
				id := x.mention(f, 0, len(f.Text), "duration")
				b.evidence = []string{id}
				value, err := p.parsers[a.Lexicon].Parse(f.Text, a.Default)
				if err != nil {
					x.issue("invalid_duration", b)
					continue
				}
				out.Observations = append(out.Observations, Observation{Kind: "duration", Mention: id, Duration: &value})
				if observationsOnly {
					if rule.Field == "" {
						break
					}
					continue
				}
				b.vars["$"+a.As] = Argument{Type: "duration", Value: id, Duration: &value}
			}
			if err := x.apply(rule, b); err != nil {
				return err
			}
			if rule.Field == "" {
				break
			}
		}
	}
	return nil
}

// A header applies only to following names. Ignore substrings inside words.
func lastHeading(prefix, header string) int {
	for header != "" {
		n := strings.LastIndex(prefix, header)
		if n < 0 {
			return -1
		}
		left, _ := utf8.DecodeLastRuneInString(prefix[:n])
		right, _ := utf8.DecodeRuneInString(prefix[n+len(header):])
		if !unicode.IsLetter(left) && !unicode.IsLetter(right) {
			return n
		}
		prefix = prefix[:n]
	}
	return -1
}

// partEvidence requires a single resolved reading inside the current list
// item. Never borrow attributes from a neighbour or a competing reading.
func partEvidence(all []Mention, field string, person ner.Span, kind string, attrs map[string]string) string {
	id := ""
	for _, v := range all {
		p := v.Span
		if v.Field != field || p.Type != kind || p.Start < person.Start || p.End > person.End {
			continue
		}
		if id != "" {
			return ""
		}
		for key, value := range attrs {
			if p.Attrs[key] != value {
				return ""
			}
		}
		id = v.ID
	}
	return id
}

// A dictionary-based list refinement must not overwrite an editor's choice
// for this very reading. Roles outside this list are independent of it.
func (x *execution) classConflict(m *matcher, role string, b binding, partID string) bool {
	for _, known := range x.req.Known.Roles {
		if known.State != "confirmed" || known.Role == role || known.Field != "" && known.Field != b.field.ID {
			continue
		}
		if known.Role != m.Role && !slices.ContainsFunc(m.Classes, func(c listClass) bool { return c.Role == known.Role }) {
			continue
		}
		for _, ref := range known.Evidence {
			v := x.mentions[ref]
			if v.Field == b.field.ID && v.Span.Start == b.start && v.Span.End == b.end {
				b.evidence = append(b.evidence, partID, ref)
				b.deps = append(b.deps, known.ID)
				x.issue("role_disagreement", b, known.ID)
				return true
			}
		}
	}
	return false
}
