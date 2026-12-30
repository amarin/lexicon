package record

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Quantity is an exact nonnegative number of one calendar unit.
type Quantity struct {
	Unit                   string
	Numerator, Denominator int64
}

// Duration preserves the input and the resolution of the last written unit.
type Duration struct {
	Raw   string
	Parts []Quantity
}

// Units supplies RE2 alternatives, one per unit, without implicit defaults.
type Units struct{ Years, Months, Weeks, Days string }

// DurationParser is an immutable vocabulary shared by fields.
type DurationParser struct{ units [4]*regexp.Regexp }

var number = regexp.MustCompile(`^([0-9]+ +[0-9]+/[0-9]+|[0-9]+/[0-9]+|[0-9]+(?:[.,][0-9]+)?) *`)
var unitNames = []string{"year", "month", "week", "day"}

// CompileUnits prepares the longest matching unit at the current position.
func CompileUnits(u Units) (*DurationParser, error) {
	p := new(DurationParser)
	for i, pattern := range []string{u.Years, u.Months, u.Weeks, u.Days} {
		if pattern == "" {
			continue
		}
		r, err := regexp.Compile("(?i)^(?:" + pattern + ")")
		if err != nil {
			return nil, err
		}
		if r.MatchString("") {
			return nil, errors.New("empty unit")
		}
		r.Longest()
		p.units[i] = r
	}
	return p, nil
}

func rational(s string) (Quantity, error) {
	if len(s) > 64 {
		return Quantity{}, errors.New("quantity too long")
	}
	value := new(big.Rat)
	for i, n := range strings.Fields(strings.ReplaceAll(s, ",", ".")) {
		part, ok := new(big.Rat).SetString(n)
		if !ok || (i > 0 && part.Cmp(big.NewRat(1, 1)) >= 0) {
			return Quantity{}, errors.New("invalid fraction")
		}
		value.Add(value, part)
	}
	if !value.Num().IsInt64() || !value.Denom().IsInt64() {
		return Quantity{}, errors.New("quantity overflow")
	}
	return Quantity{Numerator: value.Num().Int64(), Denominator: value.Denom().Int64()}, nil
}

// Parse accepts decreasing units and a fraction in the last position.
// bare sets a unit only for a single integer without a unit.
func (p *DurationParser) Parse(raw, bare string) (Duration, error) {
	out := Duration{Raw: raw}
	rest := strings.Join(strings.Fields(raw), " ")
	last := -1
	for rest != "" {
		match := number.FindStringSubmatch(rest)
		if match == nil {
			return Duration{}, errors.New("invalid quantity")
		}
		q, err := rational(match[1])
		if err != nil {
			return Duration{}, err
		}
		rest = rest[len(match[0]):]
		idx, size := -1, 0
		for i, r := range p.units {
			if r == nil {
				continue
			}
			n := len(r.FindString(rest))
			if n > size {
				idx, size = i, n
			} else if n > 0 && n == size {
				idx = -1
			}
		}
		if rest == "" && last < 0 && !strings.ContainsAny(match[1], " ,./") {
			for j, unit := range unitNames {
				if bare == unit {
					idx = j
				}
			}
		}
		if idx <= last {
			return Duration{}, fmt.Errorf("unknown, repeated or unordered unit at part %d", len(out.Parts)+1)
		}
		q.Unit = unitNames[idx]
		out.Parts = append(out.Parts, q)
		last = idx
		rest = strings.TrimSpace(strings.TrimPrefix(rest[size:], "."))
		if q.Denominator != 1 && rest != "" {
			return Duration{}, errors.New("fraction must be last")
		}
	}
	if last < 0 {
		return Duration{}, errors.New("empty duration")
	}
	return out, nil
}
