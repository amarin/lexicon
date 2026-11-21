package kit

import (
	"context"
	"maps"
	"sort"
	"strings"

	"github.com/amarin/lexicon/gazetteer"
)

// entryEqual reports whether two entries carry the same alias, type, ref,
// canonical form, flags and attributes.
func entryEqual(a, b Entry) bool {
	return a.Alias == b.Alias &&
		a.Type == b.Type &&
		a.Ref == b.Ref &&
		a.Canonical == b.Canonical &&
		a.Flags == b.Flags &&
		maps.Equal(a.Attrs, b.Attrs)
}

// renderTSV renders entries as gazetteer TSV lines — the format read back by
// [gazetteer.TSVSource] on extension and at load. Lines are emitted in
// insertion order; attribute keys are sorted for deterministic output. The
// resulting slice is owned by the caller.
func renderTSV(entries []Entry) []byte {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(entryLine(e))
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// entryLine renders one entry as a single TSV line:
//
//	type<TAB>ref<TAB>canonical<TAB>alias[<TAB>flags[<TAB>k=v;k=v]]
//
// with sorted attribute keys. The canonical form is never empty here: [Add]
// defaults it to the alias before the entry is stored.
func entryLine(e Entry) string {
	var fields []string
	fields = append(fields, e.Type, e.Ref, e.Canonical, e.Alias)
	if e.Flags != 0 || len(e.Attrs) > 0 {
		fields = append(fields, e.Flags.String())
	}
	if len(e.Attrs) > 0 {
		keys := make([]string, 0, len(e.Attrs))
		for k := range e.Attrs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		kv := make([]string, 0, len(keys))
		for _, k := range keys {
			kv = append(kv, k+"="+e.Attrs[k])
		}
		fields = append(fields, strings.Join(kv, ";"))
	}
	return strings.Join(fields, "\t")
}

// checkTSVRoundTrip renders e as a TSV line and re-parses it through the
// gazetteer TSV source, rejecting an entry that would not survive the round
// trip. The canonical form must already be defaulted to the alias (see
// [Kit.Add]) so that re-parse is expected to be identical.
func checkTSVRoundTrip(e Entry) error {
	src := gazetteer.NewTSVSourceData("roundtrip", []byte(entryLine(e)+"\n"))
	var out []Entry
	if err := src.Entries(context.Background(), func(en Entry) error {
		out = append(out, en)
		return nil
	}); err != nil {
		return err
	}
	if len(out) != 1 {
		return &roundTripError{entry: e, got: Entry{}}
	}
	if !entryEqual(out[0], e) {
		return &roundTripError{entry: e, got: out[0]}
	}
	return nil
}

// roundTripError describes an entry that changes on a TSV round trip.
type roundTripError struct {
	entry Entry
	got   Entry
}

func (r *roundTripError) Error() string {
	return "kit: entry does not round-trip through the gazetteer TSV format"
}
