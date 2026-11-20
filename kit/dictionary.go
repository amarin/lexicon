package kit

import (
	"fmt"
	"os"

	"github.com/amarin/gomorphy/pkg/morphology"
	"github.com/amarin/lexicon"
)

// kindMorph is the dictionary kind under which a kit overlay is registered in
// a host registry. Hosts with a kind allowlist must declare it and select it
// in any applicable restricted profile.
const kindMorph lexicon.Kind = "morph"

// dictHandle holds a gomorphy dictionary and, when it was opened from in-memory
// bytes, the bytes themselves — OpenBytes does not copy, so the backing bytes
// must stay alive for the dictionary's lifetime. Built or merged dictionaries
// carry a nil data.
type dictHandle struct {
	d    *morphology.Dictionary
	data []byte
}

// valid reports whether the handle wraps a usable dictionary.
func (h dictHandle) valid() bool { return h.d != nil }

// openDict reads path and opens the GMOR dictionary from the in-memory bytes.
func openDict(path string) (dictHandle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return dictHandle{}, fmt.Errorf("kit: open dictionary %s: %w", path, err)
	}
	d, err := morphology.OpenBytes(data)
	if err != nil {
		return dictHandle{}, fmt.Errorf("kit: open dictionary %s: %w", path, err)
	}
	return dictHandle{d: d, data: data}, nil
}

// openDictData opens a GMOR dictionary from in-memory bytes, keeping the bytes
// alive.
func openDictData(data []byte) (dictHandle, error) {
	d, err := morphology.OpenBytes(data)
	if err != nil {
		return dictHandle{}, fmt.Errorf("kit: open dictionary: %w", err)
	}
	return dictHandle{d: d, data: data}, nil
}
