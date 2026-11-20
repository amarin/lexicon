package ner

// MergeConfig configures MergeResults.
type MergeConfig struct {
	// Nesting allows a strict containment between results: an inner type is
	// kept inside an outer one only if listed here (like Config.Nesting).
	Nesting map[string][]string
}
