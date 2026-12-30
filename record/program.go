package record

import (
	"bytes"
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

type program struct {
	Version int
	Budget  int
	Labels  map[string]string
	Kinds   map[string]map[string]string
	Units   map[string]Units
	Rules   []statement
	parsers map[string]*DurationParser
}

type statement struct {
	Each                    *selector
	ID, Phase, Event, Field string
	Match                   *matcher
	Parse                   *parser
	Select                  map[string]selector
	Require                 map[string]selector
	Compute                 map[string]operation
	Emit                    []emission
	OnMissing               string `yaml:"on_missing"`
	OnMultiple              string `yaml:"on_multiple"`
}

type listClass struct {
	Pattern, Role, Part string
	Attrs               map[string]string
}

type matcher struct {
	Doubt                                                            string
	doubt                                                            *regexp.Regexp
	Review                                                           string
	AtStart                                                          bool
	Pattern, Mode, Role, Pronoun, Scope, Join, Reject, Before, After string
	Headers                                                          map[string]string
	Classes                                                          []listClass
	classes                                                          []*regexp.Regexp
	Fallback, Exclude                                                []string
	Unnamed                                                          bool
	re, reject, before, after, join                                  *regexp.Regexp
}
type parser struct{ Type, Lexicon, As, Default string }
type selector struct {
	Limit                                           int
	Role, Field, Scope, Kind, From, Type, Precision string
	Count                                           int
}
type emission struct {
	Kind, Basis string
	Args        map[string]string
}
type operation struct{ Op, Date, Duration, Policy, Fraction string }

func loadProgram(bundle fs.FS) (*program, error) {
	if bundle == nil {
		return nil, nil
	}
	raw, err := fs.ReadFile(bundle, "events.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p program
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	if err = d.Decode(&p); err != nil {
		return nil, err
	}
	if d.Decode(new(any)) != io.EOF || p.Version != 1 {
		return nil, errors.New("expected one event program v1")
	}
	if p.Budget == 0 {
		p.Budget = 4096
	}
	if p.Budget < 1 || p.Budget > 100000 {
		return nil, errors.New("invalid execution budget")
	}
	p.parsers = map[string]*DurationParser{}
	for key, u := range p.Units {
		q, err := CompileUnits(u)
		if err != nil {
			return nil, fmt.Errorf("units.%s: %w", key, err)
		}
		p.parsers[key] = q
	}
	for k, label := range p.Labels {
		if p.Kinds[k] == nil || strings.TrimSpace(label) == "" {
			return nil, fmt.Errorf("labels.%s: missing signature or label", k)
		}
	}
	for kind, sig := range p.Kinds {
		if kind == "" || len(sig) == 0 {
			return nil, errors.New("invalid fact signature")
		}
		for arg, typ := range sig {
			switch typ {
			case "entity.person", "event", "duration", "date_range", "concept", "text", "integer", "date", "fact", "list":
			default:
				return nil, fmt.Errorf("%s.%s: unknown type %q", kind, arg, typ)
			}
		}
	}
	if err := p.order(); err != nil {
		return nil, err
	}
	return &p, nil
}

// order resolves forward references, rejects cycles and keeps independent
// declarations in source order within each phase.
func (p *program) order() error {
	phases := map[string]int{"roles": 1, "facts": 2, "derive": 3}
	ids := map[string]int{}
	for j, r := range p.Rules {
		if r.ID == "" || phases[r.Phase] == 0 || ids[r.ID] > 0 {
			return fmt.Errorf("invalid or duplicate rule %q", r.ID)
		}
		ids[r.ID] = j + 1
	}
	var ordered []statement
	seen := map[string]bool{}
	for phase := 1; phase <= 3; phase++ {
		for {
			progress, waiting := false, false
			for j := range p.Rules {
				r := &p.Rules[j]
				if seen[r.ID] || phases[r.Phase] != phase {
					continue
				}
				ready := true
				for _, sel := range r.Require {
					if sel.From == "" {
						continue
					}
					idx := ids[sel.From]
					if idx == 0 || phases[p.Rules[idx-1].Phase] > phase {
						return fmt.Errorf("%s: invalid dependency %q", r.ID, sel.From)
					}
					if !seen[sel.From] {
						ready = false
					}
				}
				if !ready {
					waiting = true
					continue
				}
				if err := p.validate(r); err != nil {
					return fmt.Errorf("rules[%d] %s: %w", j, r.ID, err)
				}
				ordered = append(ordered, *r)
				seen[r.ID] = true
				progress = true
			}
			if !waiting {
				break
			}
			if !progress {
				return errors.New("cyclic rule graph")
			}
		}
	}
	p.Rules = ordered
	return nil
}

func (p *program) validate(r *statement) error {
	bad := errors.New("invalid signature")
	vars := map[string]string{"$event": "event"}
	bind := func(key, typ string) error {
		if key == "" || strings.ContainsAny(key, "$. ") || vars["$"+key] != "" {
			return fmt.Errorf("invalid binding %q", key)
		}
		vars["$"+key] = typ
		return nil
	}
	if r.Each != nil {
		if r.Each.Limit < 0 || r.Each.Limit > p.Budget {
			return bad
		}
		if r.Match != nil || r.Parse != nil || r.Phase != "facts" || r.Each.Role == "" || r.Each.Scope != "event" || r.Each.Count != 0 {
			return bad
		}
		vars["$self"] = "entity.person"
	}
	if r.Match != nil {
		m := r.Match
		if r.Phase == "roles" && len(r.Select) > 0 {
			return bad
		}
		if r.Field == "" || r.Phase == "derive" {
			return bad
		}
		switch m.Mode {
		case "slot", "list", "implicit", "pronoun", "property":
		default:
			return fmt.Errorf("unknown match %q", m.Mode)
		}
		if m.Mode != "property" && m.Role == "" {
			return bad
		}
		if m.Scope != "" && m.Scope != "clause" && m.Scope != "field" && m.Scope != "section" && m.Scope != "event" {
			return bad
		}
		for _, pair := range []struct {
			pat  string
			dest **regexp.Regexp
		}{{m.Doubt, &m.doubt}, {m.Pattern, &m.re}, {m.Reject, &m.reject}, {m.Before, &m.before}, {m.After, &m.after}, {m.Join, &m.join}} {
			if pair.pat == "" {
				continue
			}
			re, err := regexp.Compile(pair.pat)
			if err != nil {
				return err
			}
			if re.MatchString("") {
				return errors.New("empty match")
			}
			*pair.dest = re
		}
		if m.Unnamed && m.before == nil {
			return bad
		}
		for _, class := range m.Classes {
			if m.Mode != "list" || (class.Part == "") != (len(class.Attrs) == 0) || strings.TrimSpace(class.Part) != class.Part {
				return fmt.Errorf("class attributes require a part and nonempty attributes")
			}
			for key, value := range class.Attrs {
				if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
					return fmt.Errorf("empty class attribute")
				}
			}
			rx, err := regexp.Compile(class.Pattern)
			if err != nil || class.Role == "" || class.Part == "" && rx.MatchString("") {
				return bad
			}
			m.classes = append(m.classes, rx)
		}
		if m.doubt != nil && (m.Mode != "slot" || m.doubt.MatchString("")) {
			return fmt.Errorf("doubt requires a nonempty slot expression")
		}
		if m.Mode != "list" && m.re == nil {
			return bad
		}
		if m.Mode == "pronoun" && m.Scope == "" {
			m.Scope = "clause"
		}
		if m.Mode == "pronoun" && m.Pronoun == "" {
			return bad
		}
		if m.Mode == "slot" && m.re.SubexpIndex("who") < 0 {
			return errors.New("missing who capture")
		}
		vars["$match"] = "text"
		if m.Mode != "property" {
			vars["$self"] = "entity.person"
		}
		for _, name := range m.reNames() {
			if name != "" {
				if err := bind(name, "text"); err != nil {
					return err
				}
			}
		}
	}
	if r.Parse != nil {
		a := r.Parse
		if r.Field == "" || a.Type != "duration" || p.parsers[a.Lexicon] == nil || r.Phase != "facts" || r.Match != nil {
			return bad
		}
		if a.Default != "" && a.Default != "year" && a.Default != "month" && a.Default != "week" && a.Default != "day" {
			return bad
		}
		if err := bind(a.As, a.Type); err != nil {
			return err
		}
	}
	for k, s := range r.Select {
		if s.Limit < 0 || s.Limit > p.Budget {
			return fmt.Errorf("invalid selector limit")
		}
		if s.Role == "" || s.Count != 1 || s.Scope != "event" && s.Scope != "field" && s.Scope != "section" && s.Scope != "clause" && s.Scope != "" {
			return bad
		}
		if err := bind(k, "entity.person"); err != nil {
			return err
		}
	}
	for k, s := range r.Require {
		if s.Count != 1 {
			return bad
		}
		if s.From == "" {
			if s.Type != "date" || s.Field == "" || s.Precision != "day" {
				return bad
			}
			if err := bind(k, "date"); err != nil {
				return err
			}
			continue
		}
		if err := bind(k, "fact"); err != nil {
			return err
		}
		found := false
		for _, source := range p.Rules {
			if source.ID != s.From {
				continue
			}
			for _, em := range source.Emit {
				if em.Kind == s.Kind {
					found = true
				}
			}
		}
		if !found {
			return bad
		}
		for arg, t := range p.Kinds[s.Kind] {
			vars["$"+k+"."+arg] = t
		}
	}
	for k, c := range r.Compute {
		if r.Phase != "derive" || c.Op != "calendar_before" || vars[c.Date] != "date" || vars[c.Duration] != "duration" || c.Policy != "completed_units" || c.Fraction != "" && c.Fraction != "preceding_interval" {
			return fmt.Errorf("invalid compute %s", c.Op)
		}
		if err := bind(k, "date_range"); err != nil {
			return err
		}
	}
	if r.OnMissing != "" && r.OnMissing != "keep_unbound" || r.OnMultiple != "" && r.OnMultiple != "alternatives" {
		return bad
	}
	if r.Match == nil && len(r.Emit) == 0 {
		return bad
	}
	for _, a := range r.Emit {
		sig := p.Kinds[a.Kind]
		if sig == nil || len(a.Args) != len(sig) || a.Basis != "explicit" && a.Basis != "inferred" {
			return bad
		}
		for k, v := range a.Args {
			typ := vars[v]
			if !strings.HasPrefix(v, "$") {
				typ = "concept"
			}
			if typ == "" || sig[k] != typ {
				return fmt.Errorf("%s.%s: expected %s, got %s", a.Kind, k, sig[k], typ)
			}
		}
	}
	return nil
}

func (m *matcher) reNames() []string {
	if m.re == nil {
		return nil
	}
	return m.re.SubexpNames()
}
