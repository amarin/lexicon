package record

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/amarin/lexicon/ner"
)

// Argument holds one typed reading. Value is a local reference or a literal.
type Argument struct {
	Type, Value string
	Duration    *Duration
	Estimate    *BirthEstimate
}

// Proof is an independent justification of an observation.
type Proof struct {
	Rule, Basis         string
	Evidence, DependsOn []string
}

type execution struct {
	ctx         context.Context
	req         Request
	out         *Result
	p           *program
	remaining   int
	fields      map[string]Field
	mentions    map[string]Mention
	assignments map[string]bool
	facts       map[string]int
}

type binding struct {
	vars                map[string]Argument
	evidence, deps      []string
	field               Field
	start, end          int
	uncertain, negative bool
}

func (x *execution) spend() error {
	if err := x.ctx.Err(); err != nil {
		return err
	}
	x.remaining--
	if x.remaining < 0 {
		return ErrBudget
	}
	return nil
}

func (x *execution) issue(code string, b binding, candidates ...string) {
	x.out.Issues = append(x.out.Issues, Issue{Evidence: slices.Clone(b.evidence), DependsOn: slices.Clone(b.deps), Code: code, Field: b.field.ID, Start: b.start, End: b.end, Candidates: candidates})
}

func (x *execution) mention(f Field, a, b int, kind string) string {
	for _, m := range x.out.Mentions {
		if m.Field == f.ID && m.Span.Start == a && m.Span.End == b && m.Span.Type == kind {
			return m.ID
		}
	}
	id := fmt.Sprintf("evidence:%q:%d:%d:%s", f.ID, a, b, kind)
	span := ner.Span{Start: a, End: b, Surface: f.Text[a:b], Type: kind, RuneStart: utf8.RuneCountInString(f.Text[:a]), RuneEnd: utf8.RuneCountInString(f.Text[:b])}
	x.out.Mentions = append(x.out.Mentions, Mention{ID: id, Field: f.ID, Span: span})
	x.mentions[id] = x.out.Mentions[len(x.out.Mentions)-1]
	return id
}

func (x *execution) eligible(sel selector, b binding) []Assignment {
	var roles []Assignment
	for _, a := range x.out.Roles {
		if a.Role != sel.Role {
			continue
		}
		matched := sel.Field == "" && (sel.Scope == "" || sel.Scope == "event")
		if len(a.Evidence) == 0 && a.Field != "" {
			f, ok := x.fields[a.Field]
			if !ok || sel.Field != "" && sel.Field != f.Kind {
				continue
			}
			matched = sel.Scope == "" || sel.Scope == "event" || sel.Scope == "field" && a.Field == b.field.ID || sel.Scope == "section" && f.Section != "" && f.Section == b.field.Section
		}
		for _, id := range a.Evidence {
			m, ok := x.mentions[id]
			if !ok {
				continue
			}
			f := x.fields[m.Field]
			if sel.Field != "" && f.Kind != sel.Field {
				continue
			}
			switch sel.Scope {
			case "field":
				if f.ID != b.field.ID {
					continue
				}
			case "section":
				if f.Section == "" || f.Section != b.field.Section {
					continue
				}
			case "clause":
				if f.ID != b.field.ID || m.Span.End > b.start || strings.ContainsAny(f.Text[m.Span.End:b.start], ";.!?\n") {
					continue
				}
			}
			matched = true
		}
		if !matched {
			continue
		}
		roles = append(roles, a)
	}
	return roles
}

func (x *execution) resolve(sel selector, b binding) ([]string, []string) {
	roles := x.eligible(sel, b)
	denied := map[string]bool{}
	for _, a := range roles {
		if a.State == "rejected" {
			denied[a.Entity] = true
		}
	}
	levels := map[string]int{}
	support := map[string][]string{}
	for _, a := range roles {
		if denied[a.Entity] || a.State == "rejected" {
			continue
		}
		levels[a.Entity] = max(levels[a.Entity], 1)
		if a.State == "confirmed" {
			levels[a.Entity] = 2
		}
		support[a.Entity] = append(support[a.Entity], a.ID)
	}
	ids, proof := []string{}, []string{}
	top := 0
	for _, level := range levels {
		top = max(top, level)
	}
	for id, level := range levels {
		if level == top || sel.Count == 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		proof = append(proof, support[id]...)
	}
	return ids, proof
}

func (x *execution) assign(r statement, b binding, role string, anonymous bool) string {
	id := "local:" + b.evidence[0]
	if anonymous {
		id += ":implicit:" + r.ID
	}
	if !anonymous {
		candidates := map[string]bool{}
		for _, m := range x.req.Known.Mentions {
			if m.Field == b.field.ID && m.Range == (Bounds{b.start, b.end}) {
				candidates[m.Entity] = true
			}
		}
		if len(candidates) > 0 {
			confirmed := map[string]bool{}
			rejected := map[string]bool{}
			for _, a := range x.req.Known.Roles {
				if a.Role != role || !candidates[a.Entity] || a.Field != "" && a.Field != b.field.ID {
					continue
				}
				exact := slices.ContainsFunc(a.Evidence, func(ref string) bool {
					m := x.mentions[ref]
					return m.Field == b.field.ID && m.Span.Start == b.start && m.Span.End == b.end
				})
				if a.State == "rejected" && (exact || len(a.Evidence) == 0) {
					rejected[a.Entity] = true
				}
				if a.State == "confirmed" && (exact || len(a.Evidence) == 0) {
					confirmed[a.Entity] = true
				}
			}
			for k := range rejected {
				if confirmed[k] {
					x.issue("conflict", b, k)
					return ""
				}
				delete(candidates, k)
			}
			if len(confirmed) > 0 {
				candidates = confirmed
			}
			if len(candidates) != 1 {
				if len(candidates) > 1 {
					code := "ambiguous_identity"
					if len(confirmed) > 1 {
						code = "conflict"
					}
					ids := sortedKeys(candidates)
					x.issue(code, b, ids...)
					if code == "ambiguous_identity" {
						refs := map[string][]string{}
						for _, v := range x.req.Known.Mentions {
							if v.Field == b.field.ID && v.Range == (Bounds{b.start, b.end}) {
								refs[v.Entity] = append(refs[v.Entity], v.ID)
							}
						}
						diagnostic := &x.out.Issues[len(x.out.Issues)-1]
						for _, candidate := range ids {
							sort.Strings(refs[candidate])
							diagnostic.Alternatives = append(diagnostic.Alternatives, refs[candidate])
						}
					}
				}
				return ""
			}
			for k := range candidates {
				id = k
			}
		}
	}
	for _, a := range x.req.Known.Roles {
		if a.Role != role || a.Entity != id {
			continue
		}
		if a.Field != "" && a.Field != b.field.ID {
			continue
		}
		if len(a.Evidence) == 0 && a.State == "confirmed" && a.Field == b.field.ID {
			return id
		}
		if len(a.Evidence) == 0 && a.State == "rejected" {
			return ""
		}
		for _, ref := range a.Evidence {
			m := x.mentions[ref]
			if m.Field == b.field.ID && m.Span.Start == b.start && m.Span.End == b.end {
				return id
			}
		}
	}
	if !slices.ContainsFunc(x.out.Entities, func(p Entity) bool { return p.ID == id }) {
		x.out.Entities = append(x.out.Entities, Entity{ID: id, Type: "person", Unnamed: anonymous})
	}
	key := strconv.Quote(role) + ":" + id + ":" + b.evidence[0]
	if !x.assignments[key] {
		x.assignments[key] = true
		x.out.Roles = append(x.out.Roles, Assignment{ID: "role:" + key, Role: role, Entity: id, State: "proposed", Evidence: slices.Clone(b.evidence), Rule: r.ID, Field: b.field.ID, Uncertain: b.uncertain})
	}
	return id
}

func (x *execution) unique(b *binding, s selector) (string, bool) {
	ids, deps := x.resolve(s, *b)
	if s.Limit > 0 && len(ids) > s.Limit {
		x.issue("limit_exceeded", *b)
		return "", false
	}
	if len(ids) != 1 {
		code := "missing"
		if len(ids) > 1 {
			code = "ambiguous"
			for _, a := range x.out.Roles {
				if a.Role == s.Role && a.State == "confirmed" && slices.Contains(deps, a.ID) {
					code = "conflict"
				}
			}
		}
		x.issue(code, *b, ids...)
		if code == "ambiguous" {
			x.out.Issues[len(x.out.Issues)-1].Alternatives = groupProofs(x.out.Roles, deps)
		}
		return "", false
	}
	x.support(b, deps)
	return ids[0], true
}

func sortedKeys[V any](m map[string]V) []string {
	a := make([]string, 0, len(m))
	for k := range m {
		a = append(a, k)
	}
	sort.Strings(a)
	return a
}

func (x *execution) apply(r statement, b binding) error {
	for _, k := range sortedKeys(r.Select) {
		id, ok := x.unique(&b, r.Select[k])
		if !ok {
			return nil
		}
		b.vars["$"+k] = Argument{Type: "entity.person", Value: id}
	}
	keys := sortedKeys(r.Require)
	// A failed observation already explains the missing input. Never diagnose a
	// missing date for another participant before finding the age it supports.
	slices.SortStableFunc(keys, func(a, c string) int {
		// Resolve the observation before looking up its calendar input.
		if (r.Require[a].From == "") == (r.Require[c].From == "") {
			return 0
		}
		if r.Require[a].From != "" {
			return -1
		}
		return 1
	})
	for _, k := range keys {
		s := r.Require[k]
		var options []string
		if s.From == "" {
			for _, v := range x.req.Known.Values {
				if x.fields[v.Field].Kind == s.Field && v.Type == s.Type {
					b.vars["$"+k] = Argument{Type: "date", Value: v.ID}
					options = append(options, v.ID)
				}
			}
		} else {
			for _, f := range x.out.Facts {
				if f.Kind != s.Kind || !slices.ContainsFunc(f.Proofs, func(p Proof) bool { return p.Rule == s.From }) {
					continue
				}
				options = append(options, f.ID)
				b.vars["$"+k] = Argument{Type: "fact", Value: f.ID}
				for arg, v := range f.Values {
					b.vars["$"+k+"."+arg] = v
				}
				b.evidence = append(b.evidence, f.Evidence...)
				b.uncertain = b.uncertain || f.Uncertain
				b.negative = b.negative || f.Negative
			}
		}
		if len(options) != 1 {
			if len(options) > 1 {
				sort.Strings(options)
				x.issue("ambiguous", b, options...)
			} else if s.From == "" {
				x.issue("missing_date", b)
			}
			return nil
		}
		b.deps = append(b.deps, options[0])
	}
	for _, k := range sortedKeys(r.Compute) {
		c := r.Compute[k]
		for _, v := range x.req.Known.Values {
			if v.ID != b.vars[c.Date].Value {
				continue
			}
			birth, err := EstimateBirth(v, *b.vars[c.Duration].Duration, c.Fraction)
			if err != nil {
				x.issue(err.Error(), b)
				return nil
			}
			b.vars["$"+k] = Argument{Type: "date_range", Value: fmt.Sprintf("%#v", birth), Estimate: &birth}
		}
	}
	for _, a := range r.Emit {
		if err := x.spend(); err != nil {
			return err
		}
		args := map[string]string{}
		vals := map[string]Argument{}
		for key, expr := range a.Args {
			v, ok := b.vars[expr]
			if !ok {
				v = Argument{Type: "concept", Value: expr}
			}
			if !ok && strings.HasPrefix(expr, "$") {
				x.issue("missing_capture", b)
				return nil
			}
			args[key] = v.Value
			vals[key] = v
		}
		key := factID(x.req.Record.ID, "yaml", a.Kind, args, b.negative, b.uncertain)
		proof := Proof{Rule: r.ID, Basis: a.Basis, Evidence: slices.Clone(b.evidence), DependsOn: slices.Clone(b.deps)}
		if n, ok := x.facts[key]; ok {
			f := &x.out.Facts[n]
			f.Proofs = append(f.Proofs, proof)
			f.Evidence = append(f.Evidence, b.evidence...)
			f.DependsOn = append(f.DependsOn, b.deps...)
			continue
		}
		x.facts[key] = len(x.out.Facts)
		x.out.Facts = append(x.out.Facts, Fact{Label: x.p.Labels[a.Kind], ID: key, Kind: a.Kind, Rule: r.ID, Args: args, Values: vals, Proofs: []Proof{proof}, Basis: a.Basis, Evidence: b.evidence, DependsOn: b.deps, Negative: b.negative, Uncertain: b.uncertain})
	}
	return nil
}

// factID is independent of request order, map iteration and unrelated emissions.
func factID(event, layer, kind string, args map[string]string, negative, uncertain bool) string {
	raw, _ := json.Marshal([]any{event, layer, kind, args, negative, uncertain})
	return fmt.Sprintf("fact:%x", sha256.Sum256(raw))
}

func groupProofs(roles []Assignment, refs []string) [][]string {
	byEntity := map[string][]string{}
	for _, a := range roles {
		if slices.Contains(refs, a.ID) {
			byEntity[a.Entity] = append(byEntity[a.Entity], a.ID)
		}
	}
	groups := [][]string{}
	for _, id := range sortedKeys(byEntity) {
		groups = append(groups, byEntity[id])
	}
	return groups
}

func (x *execution) support(b *binding, refs []string) {
	b.deps = append(b.deps, refs...)
	for _, a := range x.out.Roles {
		if slices.Contains(refs, a.ID) {
			b.evidence = append(b.evidence, a.Evidence...)
			b.uncertain = b.uncertain || a.Uncertain
		}
	}
}
