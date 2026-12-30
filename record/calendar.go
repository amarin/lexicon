package record

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

// BirthEstimate is a source-calendar inference. All endpoints are inclusive.
// Approx bounds cover rounding; From and To describe completed units.
type BirthEstimate struct {
	Calendar, Policy, ApproxFrom, ApproxTo, From, To string
}

type civilDay struct {
	year, month, day int
	calendar         string
}

func (d civilDay) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.year, d.month, d.day) }
func (d civilDay) length() int {
	leap := d.year%4 == 0 && (d.calendar == "julian" || d.year%100 != 0 || d.year%400 == 0)
	if d.month == 2 && leap {
		return 29
	}
	return [...]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[d.month]
}

// ordinal is local to the source calendar; no calendar conversion occurs.
func (d civilDay) ordinal() int {
	y := d.year - 1
	n := y*365 + y/4 + d.day
	if d.calendar == "gregorian" {
		n += y/400 - y/100
	}
	for d.month > 1 {
		d.month--
		n += d.length()
	}
	return n
}
func (d civilDay) at(n int) civilDay {
	d.month, d.day = 1, 1
	d.year = sort.Search(10001, func(y int) bool { d.year = y; return d.ordinal() > n }) - 1
	for d.month < 12 && n-d.ordinal() >= d.length() {
		d.month++
	}
	d.day = n - d.ordinal() + 1
	return d
}
func (d civilDay) shift(months int) civilDay {
	v := d.year*12 + d.month - 1 + months
	d.year, d.month = v/12, v%12+1
	d.day = min(d.day, d.length())
	return d
}
func parseCivil(v KnownValue) (civilDay, error) {
	if v.Calendar != "julian" && v.Calendar != "gregorian" {
		return civilDay{}, errors.New("unknown_calendar")
	}
	if v.Precision != "day" {
		return civilDay{}, errors.New("imprecise_date")
	}
	d := civilDay{calendar: v.Calendar}
	_, err := fmt.Sscanf(v.Value, "%d-%d-%d", &d.year, &d.month, &d.day)
	if err != nil || d.year < 1 || d.year > 9999 || d.month < 1 || d.month > 12 || d.day < 1 || d.day > d.length() || d.String() != v.Value {
		return civilDay{}, errors.New("invalid_date")
	}
	return d, nil
}

// EstimateBirth applies the completed-unit convention in the original calendar.
// preceding_interval interpolates fractional months between the last two anniversaries.
func EstimateBirth(event KnownValue, age Duration, policy string) (BirthEstimate, error) {
	d, err := parseCivil(event)
	if err != nil {
		return BirthEstimate{}, err
	}
	invalid := errors.New("invalid_duration")
	if len(age.Parts) == 0 {
		return BirthEstimate{}, invalid
	}
	months, days := 0, 0
	extra := new(big.Rat)
	step, more, prior := 0, 0, -1
	for j, q := range age.Parts {
		if q.Numerator < 0 || q.Denominator <= 0 || q.Numerator/q.Denominator > 3660000 || q.Denominator != 1 && j != len(age.Parts)-1 {
			return BirthEstimate{}, invalid
		}
		n := new(big.Rat).SetFrac64(q.Numerator, q.Denominator)
		idx := -1
		for i, u := range unitNames {
			if u == q.Unit {
				idx = i
			}
		}
		if idx <= prior {
			return BirthEstimate{}, invalid
		}
		prior = idx
		scale := []int{12, 1, 7, 1}[idx]
		n.Mul(n, big.NewRat(int64(scale), 1))
		count := int(new(big.Int).Quo(n.Num(), n.Denom()).Int64())
		extra.Sub(n, big.NewRat(int64(count), 1))
		if idx < 2 {
			months += count
			step = scale
		} else {
			days += count
			step = 0
			more = scale
		}
	}
	if months >= d.year*12 || days >= d.ordinal() {
		return BirthEstimate{}, errors.New("date_out_of_range")
	}
	target := d.ordinal() - days
	if d.at(target).year*12+d.at(target).month-1-months < 13 {
		return BirthEstimate{}, errors.New("date_out_of_range")
	}
	base := d.at(target).shift(-months)
	if prior < 2 && extra.Sign() != 0 {
		if policy != "preceding_interval" {
			return BirthEstimate{}, errors.New("fraction_policy_required")
		}
		extra.Mul(extra, big.NewRat(int64(base.ordinal()-base.shift(-1).ordinal()), 1))
	}
	floor := int(new(big.Int).Quo(extra.Num(), extra.Denom()).Int64())
	top := base.ordinal() - floor
	low := top
	if !extra.IsInt() {
		low--
	}
	if low < 1 {
		return BirthEstimate{}, errors.New("date_out_of_range")
	}
	out := BirthEstimate{Calendar: d.calendar, Policy: policy, ApproxFrom: d.at(low).String(), ApproxTo: d.at(top).String()}
	if age.Parts[len(age.Parts)-1].Denominator != 1 {
		return out, nil
	}
	// Monotone even when multiple birthdays clamp to February's last day.
	boundary := func(m, k int) int {
		return 1 + sort.Search(d.ordinal(), func(i int) bool { return d.at(i+1).shift(m).ordinal()+k > d.ordinal() })
	}
	lo, hi := boundary(months+step, days+more), boundary(months, days)-1
	if hi < lo {
		return out, errors.New("empty_interval")
	}
	out.From, out.To = d.at(lo).String(), d.at(hi).String()
	return out, nil
}
