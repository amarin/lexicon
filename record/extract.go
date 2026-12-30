package record

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/amarin/lexicon/ner"
)

func validate(req Request) error {
	if req.Record.ID == "" || req.Record.Kind == "" || req.Record.Revision == "" || len(req.Fields) == 0 {
		return fmt.Errorf("record: incomplete event")
	}
	ids := map[string]bool{}
	var intervals []Bounds
	if c := req.Citation; c != nil && (!utf8.ValidString(c.Text) || len(c.Ranges) != len(req.Fields)) {
		return fmt.Errorf("invalid citation")
	}
	var edges map[int]bool
	if req.Citation != nil {
		edges = boundaries(req.Citation.Text)
	}
	for _, f := range req.Fields {
		if f.ID == "" || f.Kind == "" || f.Revision == "" || ids[f.ID] || !utf8.ValidString(f.Text) {
			return fmt.Errorf("invalid field %q", f.ID)
		}
		ids[f.ID] = true
		if c := req.Citation; c != nil {
			b, ok := c.Ranges[f.ID]
			if !ok || b.Start < 0 || b.End < b.Start || b.End > len(c.Text) || !edges[b.Start] || !edges[b.End] || c.Text[b.Start:b.End] != f.Text {
				return fmt.Errorf("invalid citation range for %q", f.ID)
			}
			for _, other := range intervals {
				if b.Start != b.End && other.Start != other.End && b.Start < other.End && other.Start < b.End {
					return fmt.Errorf("overlapping fields")
				}
			}
			intervals = append(intervals, b)
		}
	}
	for _, id := range req.Focus {
		if !ids[id] {
			return fmt.Errorf("unknown focus: %q", id)
		}
	}
	known := map[string]bool{}
	for _, ent := range req.Known.Entities {
		if ent.ID == "" || ent.Type == "" || known[ent.ID] {
			return fmt.Errorf("invalid entity")
		}
		known[ent.ID] = true
	}
	if (len(known) > 0 || len(req.Known.Values) > 0) && req.Known.Revision == "" {
		return fmt.Errorf("missing context revision")
	}
	fields := map[string]string{}
	for _, f := range req.Fields {
		fields[f.ID] = f.Text
	}
	for _, v := range req.Known.Values {
		if v.ID == "" || v.Type == "" || !ids[v.Field] || known[v.ID] {
			return fmt.Errorf("invalid known value")
		}
		known[v.ID] = true
	}
	cuts := map[string]map[int]bool{}
	refFields := map[string]string{}
	refs := map[string]string{}
	for _, m := range req.Known.Mentions {
		text := fields[m.Field]
		if cuts[m.Field] == nil {
			cuts[m.Field] = boundaries(text)
		}
		b := m.Range
		if !ids[m.Field] || m.ID == "" || known[m.ID] || !slices.ContainsFunc(req.Known.Entities, func(ent Entity) bool { return ent.ID == m.Entity }) || b.Start < 0 || b.End <= b.Start || b.End > len(text) || !cuts[m.Field][b.Start] || !cuts[m.Field][b.End] {
			return fmt.Errorf("invalid known mention")
		}
		known[m.ID] = true
		refs[m.ID] = m.Entity
		refFields[m.ID] = m.Field
	}
	roleIDs := map[string]bool{}
	for _, r := range req.Known.Roles {
		roleIDs[r.ID] = true
		if r.Field != "" && !ids[r.Field] {
			return fmt.Errorf("unknown assignment field")
		}
		if r.State != "" && r.State != "proposed" && r.State != "confirmed" && r.State != "rejected" {
			return fmt.Errorf("invalid assignment state")
		}
		if r.ID == "" || known[r.ID] || r.Role == "" || !slices.ContainsFunc(req.Known.Entities, func(ent Entity) bool { return ent.ID == r.Entity }) {
			return fmt.Errorf("invalid assignment")
		}
		known[r.ID] = true
		for _, id := range r.Evidence {
			if refs[id] != r.Entity || r.Field != "" && refFields[id] != r.Field {
				return fmt.Errorf("invalid role evidence")
			}
		}

	}
	for _, group := range req.Known.Alternatives {
		used := map[string]bool{}
		if len(group) == 0 {
			return fmt.Errorf("empty alternative")
		}
		for _, id := range group {
			if used[id] {
				return fmt.Errorf("duplicate role in alternative %q", id)
			}
			used[id] = true
			if !roleIDs[id] {
				return fmt.Errorf("unknown role in alternative %q", id)
			}
		}
	}
	return nil
}

// Extract resolves one event against the compiled dictionary snapshot.
func (e *Engine) Extract(ctx context.Context, req Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := validate(req); err != nil {
		return Result{}, err
	}
	if e.analyzer.Version() != e.version.Analyzer {
		return Result{}, ErrStale
	}
	out := Result{Version: e.version, Entities: slices.Clone(req.Known.Entities), Roles: slices.Clone(req.Known.Roles)}
	out.Snapshot = Snapshot{Bundle: e.digest, Dictionary: e.dictionary, Extractor: "record-v5", Event: req.Record.Revision, Context: req.Known.Revision, Fields: map[string]string{}}
	for _, f := range req.Fields {
		out.Snapshot.Fields[f.ID] = f.Revision
	}
	run := func(pipe *ner.Pipeline, text string) (ner.Result, error) {
		return pipe.Extract(ctx, ner.Doc{Text: text, Tags: req.Tags}, ner.Explain())
	}
	if req.Citation != nil {
		doc, err := run(e.pipeline, req.Citation.Text)
		if err != nil {
			return Result{}, err
		}
		out.Document = doc
	}
	special := map[*ner.Pipeline]ner.Result{}
	for _, f := range req.Fields {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if e.program == nil && len(req.Focus) > 0 && !slices.Contains(req.Focus, f.ID) {
			continue
		}
		doc := out.Document
		off, ro := 0, 0
		if req.Citation == nil && e.fields[f.Kind] == nil {
			var err error
			doc, err = run(e.pipeline, f.Text)
			if err != nil {
				return Result{}, err
			}
		} else if req.Citation != nil {
			off = req.Citation.Ranges[f.ID].Start
			ro = utf8.RuneCountInString(req.Citation.Text[:off])
		}
		if pipe := e.fields[f.Kind]; pipe != nil {
			var err error
			if req.Citation != nil {
				var ok bool
				doc, ok = special[pipe]
				if !ok {
					doc, err = run(pipe, req.Citation.Text)
					special[pipe] = doc
				}
			} else {
				doc, err = run(pipe, f.Text)
			}
			if err != nil {
				return Result{}, err
			}
		}
		out.bind(req.Record.ID, f, doc, off, ro)
		if e.witness.Field != "" && f.Kind == e.witness.Field {
			e.witnesses(&out, f)
		}
	}
	if e.analyzer.Version() != e.version.Analyzer {
		return Result{}, ErrStale
	}
	if len(req.Known.Alternatives) > 0 {
		return e.branches(ctx, req, out)
	}
	if e.program != nil {
		if err := e.evaluate(ctx, req, &out); err != nil {
			return Result{}, err
		}
		out.focusFacts(req)
	}
	return out, nil
}

func (out *Result) bind(event string, f Field, doc ner.Result, off, ro int) {
	local := map[int]string{}
	start := len(out.Mentions)
	for n, s := range doc.Spans {
		if s.Start < off || s.End > off+len(f.Text) {
			continue
		}
		s.Start -= off
		s.End -= off
		s.RuneStart -= ro
		s.RuneEnd -= ro
		id := strconv.Quote(f.ID) + fmt.Sprintf(":%d:%d:%s:%d", s.Start, s.End, s.Type, len(out.Mentions)-start)
		local[n] = id
		out.Mentions = append(out.Mentions, Mention{ID: id, Field: f.ID, Span: s})
	}
	for i := range out.Mentions[start:] {
		m := &out.Mentions[start+i]
		if m.Span.Type != "person" {
			continue
		}
		for _, inner := range out.Mentions[start:] {
			if inner.ID != m.ID && inner.Span.Start >= m.Span.Start && inner.Span.End <= m.Span.End {
				m.Parts = append(m.Parts, inner.ID)
			}
		}
	}
	for _, fact := range doc.Facts {
		args := map[string]string{}
		for role, index := range fact.Args {
			if id, ok := local[index]; ok {
				args[role] = id
			}
		}
		if len(args) > 0 && len(args) == len(fact.Args) {
			evidence := []string{}
			values := map[string]Argument{}
			for _, k := range sortedKeys(args) {
				id := args[k]
				evidence = append(evidence, id)
				values[k] = Argument{Type: "mention", Value: id}
			}
			proof := Proof{Rule: fact.Rule, Basis: "explicit", Evidence: slices.Clone(evidence), DependsOn: slices.Clone(evidence)}
			out.Facts = append(out.Facts, Fact{ID: factID(event, "ner:"+fact.Rule, fact.Kind, args, false, false), Kind: fact.Kind, Rule: fact.Rule, Args: args, Values: values, Basis: "explicit", Evidence: evidence, DependsOn: slices.Clone(evidence), Proofs: []Proof{proof}})
		}
	}
}

// Keep the evidence graph available even when only some facts are requested.
func (out *Result) focusFacts(req Request) {
	if len(req.Focus) == 0 {
		return
	}
	selected := map[string]bool{}
	for _, m := range out.Mentions {
		selected[m.ID] = slices.Contains(req.Focus, m.Field)
	}
	for _, m := range req.Known.Mentions {
		selected[m.ID] = slices.Contains(req.Focus, m.Field)
	}
	for _, v := range req.Known.Values {
		selected[v.ID] = slices.Contains(req.Focus, v.Field)
	}
	for _, a := range out.Roles {
		selected[a.ID] = slices.Contains(req.Focus, a.Field)
	}
	// Follow dependent facts first, then include their prerequisites. Never
	// propagate back down unrelated branches through a shared prerequisite.
	children := map[string][]string{}
	parents := map[string][]string{}
	queue := []string{}
	for id, ok := range selected {
		if ok {
			queue = append(queue, id)
		}
	}
	for _, f := range out.Facts {
		if f.ID == "" {
			continue
		}
		for _, id := range f.Evidence {
			children[id] = append(children[id], f.ID)
		}
		for _, id := range f.DependsOn {
			children[id] = append(children[id], f.ID)
			parents[f.ID] = append(parents[f.ID], id)
		}
	}
	for _, a := range out.Roles {
		for _, ref := range a.Evidence {
			children[ref] = append(children[ref], a.ID)
		}
	}
	for _, graph := range []map[string][]string{children, parents} {
		for i := 0; i < len(queue); i++ {
			for _, next := range graph[queue[i]] {
				if !selected[next] {
					selected[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	relevant := map[string]bool{}
	for _, field := range req.Focus {
		relevant[field] = true
	}
	for _, m := range out.Mentions {
		if selected[m.ID] {
			relevant[m.Field] = true
		}
	}
	for _, a := range out.Roles {
		if selected[a.ID] {
			relevant[a.Field] = true
		}
	}
	out.Issues = slices.DeleteFunc(out.Issues, func(i Issue) bool {
		if len(i.Evidence) > 0 || len(i.DependsOn) > 0 {
			return !slices.ContainsFunc(i.Evidence, func(id string) bool { return selected[id] }) && !slices.ContainsFunc(i.DependsOn, func(id string) bool { return selected[id] })
		}
		return i.Field != "" && !relevant[i.Field]
	})
	out.Facts = slices.DeleteFunc(out.Facts, func(f Fact) bool {
		if f.ID != "" {
			return !selected[f.ID]
		}
		for _, id := range f.Args {
			if selected[id] {
				return false
			}
		}
		return true
	})
}
