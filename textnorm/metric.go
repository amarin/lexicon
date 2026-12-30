package textnorm

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkRule permits a marked word to continue into the following name.
type MarkRule struct {
	Enclosing string
	Open      string
	Suffix    string
	After     []string
	Follow    string
}

// SplitRule separates a known lowercase prefix from a title-case suffix.
type SplitRule struct {
	Prefixes []string
	Min      int `yaml:"min_letters"`
}

// TokenProfile is a validated, opt-in tokenization policy.
type TokenProfile struct {
	Version int
	Marks   []MarkRule
	Split   []SplitRule
}

// Validate rejects unsupported versions and malformed boundaries.
func (p *TokenProfile) Validate() error {
	if p.Version != 1 {
		return fmt.Errorf("unsupported token version")
	}
	for _, m := range p.Marks {
		for _, word := range m.After {
			if strings.TrimSpace(word) == "" {
				return fmt.Errorf("empty context")
			}
		}
		if m.Enclosing == "" || utf8.RuneCountInString(m.Open) != 1 || m.Suffix == "" || len(m.After) == 0 || m.Follow != "title" {
			return fmt.Errorf("invalid mark")
		}
		for _, c := range m.Open + m.Suffix {
			if !unicode.IsPunct(c) {
				return fmt.Errorf("expected punctuation")
			}
		}
	}
	for _, s := range p.Split {
		if s.Min < 2 || len(s.Prefixes) == 0 {
			return fmt.Errorf("invalid split")
		}
		for _, pre := range s.Prefixes {
			if pre == "" {
				return fmt.Errorf("empty prefix")
			}
			for _, c := range pre {
				if !unicode.IsLower(c) {
					return fmt.Errorf("expected lowercase prefix")
				}
			}
		}
	}
	return nil
}
func lowerName(raw string) bool {
	first, n := utf8.DecodeRuneInString(raw)
	if !unicode.IsUpper(first) || n == len(raw) {
		return false
	}
	for _, r := range raw[n:] {
		if !unicode.IsLower(r) {
			return false
		}
	}
	return true
}
func (p *TokenProfile) splitAt(raw string) int {
	for _, s := range p.Split {
		for _, prefix := range s.Prefixes {
			if sub, ok := strings.CutPrefix(raw, prefix); ok && lowerName(sub) && utf8.RuneCountInString(sub) >= s.Min {
				return len(prefix)
			}
		}
	}
	return 0
}
func (p *TokenProfile) marked(tokens []Token, i int, input string) (int, string) {
	if i == 0 || i+2 >= len(tokens) || tokens[i].Kind != TokenPunct {
		return 0, ""
	}
	prev, open, name := tokens[i-1], tokens[i], tokens[i+1]
	if prev.SentenceEnd || input[prev.End:open.Start] != " " || open.End != name.Start || !lowerName(name.Raw) {
		return 0, ""
	}
	for _, rule := range p.Marks {
		if open.Raw != rule.Open || !strings.HasPrefix(input[name.End:], rule.Suffix) {
			continue
		}
		end := name.End + len(rule.Suffix)
		next := i + 2 + utf8.RuneCountInString(rule.Suffix)
		if next >= len(tokens) || tokens[next-1].End != end || tokens[next].Start != end+1 || input[end:tokens[next].Start] != " " || tokens[next].Case != CaseTitle {
			continue
		}
		for _, w := range rule.After {
			if strings.EqualFold(w, prev.Raw) {
				return next, rule.Enclosing
			}
		}
	}
	return 0, ""
}
