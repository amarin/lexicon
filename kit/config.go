package kit

import (
	"github.com/amarin/lexicon"
	"github.com/amarin/lexicon/rules"
)

// Config configures a kit under construction.
type Config struct {
	// Name is the kit name recorded in the manifest.
	Name string
	// BasePath is an existing compiled base dictionary the kit builds on;
	// "" means an empty base.
	BasePath string
	// KitPath is an existing compiled kit directory to extend; "" means
	// a new kit.
	KitPath string
	// DonorPath is a dictionary to copy word forms from; "" means no
	// donor.
	DonorPath string
	// Dense compiles base and overlay into one standalone base.dat
	// instead of a separate overlay.dat.
	Dense bool
	// Rules are NER rule files shipped with the kit.
	Rules []rules.File
	// Profiles are named lexicon profiles shipped with the kit.
	Profiles map[string]lexicon.Profile
	// Nesting maps an outer fact type to the inner fact types it may
	// contain.
	Nesting map[string][]string
}
