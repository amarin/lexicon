package record

import "sort"

type interval struct{ lo, hi rune }

func hasProperty(r rune, table []interval) bool {
	i := sort.Search(len(table), func(i int) bool { return table[i].hi >= r })
	return i < len(table) && table[i].lo <= r
}

func hangul(r rune) rune {
	switch {
	case r >= 0xac00 && r <= 0xd7a3:
		if (r-0xac00)%28 == 0 {
			return 'V'
		}
		return 'T'
	case hasProperty(r, gbL):
		return 'L'
	case hasProperty(r, gbV):
		return 'V'
	case hasProperty(r, gbT):
		return 'T'
	}
	return 0
}

func control(r rune) bool { return r == '\r' || r == '\n' || hasProperty(r, gbControl) }

// boundaries implements extended grapheme breaks from Unicode 17 UAX #29.
// Keep context for Indic conjuncts, emoji sequences and regional flag pairs.
func boundaries(text string) map[int]bool {
	ends := map[int]bool{0: true, len(text): true}
	var prev, syllable rune
	var pict, joined, consonant, link bool
	regional := 0
	for pos, r := range text {
		if r < 0x7f && prev < 0x7f {
			if prev != '\r' || r != '\n' {
				ends[pos] = true
			}
			prev = r
			syllable = 0
			pict, joined, consonant, link = false, false, false, false
			regional = 0
			continue
		}
		h := hangul(r)
		extend := hasProperty(r, gbExtend)
		emoji := hasProperty(r, gbExtended_Pictographic)
		flag := hasProperty(r, gbRegional_Indicator)
		letter := hasProperty(r, gbIndicConsonant)
		switch {
		case pos == 0, prev == '\r' && r == '\n':
		case control(prev) || control(r):
			ends[pos] = true
		case syllable == 'L' && (h == 'L' || h == 'V' || h == 'T' && r >= 0xac00 && r <= 0xd7a3):
		case syllable == 'V' && (hasProperty(r, gbV) || hasProperty(r, gbT)):
		case syllable == 'T' && hasProperty(r, gbT):
		case extend || r == '\u200d' || hasProperty(r, gbSpacingMark) || hasProperty(prev, gbPrepend):
		case letter && consonant && link:
		case joined && emoji:
		case flag && regional%2 == 1:
		default:
			ends[pos] = true
		}
		if letter {
			consonant = true
			link = false
		} else if hasProperty(r, gbIndicLinker) {
			link = true
		} else if !hasProperty(r, gbIndicExtend) {
			consonant = false
			link = false
		}
		joined = pict && r == '\u200d'
		pict = emoji || pict && extend
		if flag {
			regional++
		} else {
			regional = 0
		}
		prev, syllable = r, h
	}
	return ends
}
