package record

import (
	"context"
	"slices"
)

// Alternative is a complete, conditional reading of the same request.
// Its IDs and proofs are local to Result and the supplied host context.
type Alternative struct {
	Assignments []string
	Result      *Result
}

// Evaluate exclusive host hypotheses in isolation. Keep shared evidence and
// observations in the parent but only publish facts supported in every case.
func (e *Engine) branches(ctx context.Context, req Request, base Result) (Result, error) {
	groups := req.Known.Alternatives
	base.Roles = nil
	exclusive := map[string]bool{}
	for _, g := range groups {
		for _, id := range g {
			exclusive[id] = true
		}
	}
	known := req.Known.Roles
	for _, a := range known {
		if !exclusive[a.ID] {
			base.Roles = append(base.Roles, a)
		}
	}
	req.Known.Alternatives = nil
	if len(groups) > 64 || e.program != nil && len(groups) > e.program.Budget {
		if e.program != nil {
			if err := e.evaluateRules(ctx, req, &base, true); err != nil {
				return Result{}, err
			}
		}
		base.Issues = append(base.Issues, Issue{Code: "limit_exceeded"})
		base.focusFacts(req)
		return base, nil
	}
	var choices []Alternative
	for _, g := range groups {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		selected := map[string]bool{}
		for _, id := range g {
			selected[id] = true
		}
		req.Known.Roles = nil
		viable := true
		for _, a := range known {
			if exclusive[a.ID] && !selected[a.ID] {
				if a.State == "confirmed" {
					viable = false
					break
				}
				if a.State != "rejected" {
					continue
				}
			}
			if selected[a.ID] && a.State == "rejected" {
				viable = false
				break
			}
			req.Known.Roles = append(req.Known.Roles, a)
		}
		if !viable {
			continue
		}
		got := base
		got.Roles = slices.Clone(req.Known.Roles)
		got.Mentions = slices.Clone(base.Mentions)
		got.Entities = slices.Clone(base.Entities)
		got.Facts = slices.Clone(base.Facts)
		got.Issues = slices.Clone(base.Issues)
		var err error
		if e.program != nil {
			err = e.evaluate(ctx, req, &got)
		}
		got.focusFacts(req)
		if err != nil {
			return Result{}, err
		}
		choices = append(choices, Alternative{Assignments: slices.Clone(g), Result: &got})
	}
	if e.analyzer.Version() != e.version.Analyzer {
		return Result{}, ErrStale
	}
	if len(choices) == 1 {
		return *choices[0].Result, nil
	}
	if len(choices) == 0 {
		base.Issues = append(base.Issues, Issue{Code: "conflict"})
		base.focusFacts(req)
		return base, nil
	}
	// No branch-specific proof can be asserted unconditionally.
	base.Alternatives = choices
	groups = nil
	for _, choice := range choices {
		groups = append(groups, choice.Assignments)
	}
	base.Issues = append(base.Issues, Issue{Code: "ambiguous", Alternatives: groups})
	base.Observations = slices.Clone(choices[0].Result.Observations)
	observed := map[string]bool{}
	for _, v := range base.Observations {
		observed[v.Mention] = true
	}
	for _, v := range base.Mentions {
		delete(observed, v.ID)
	}
	for _, m := range choices[0].Result.Mentions {
		if observed[m.ID] {
			base.Mentions = append(base.Mentions, m)
		}
	}
	base.focusFacts(req)
	return base, nil
}
