package record

import "github.com/amarin/lexicon/ner"

// Event identifies a single host revision.
type Event struct{ ID, Kind, Revision string }

// Field identifies one occurrence, even when its text is repeated.
type Field struct {
	ID, Kind, Revision, Text, Section string
	Ordinal                           int
}

// Bounds are half-open byte bounds within the original citation.
type Bounds struct{ Start, End int }

// Citation maps field IDs to exact source slices.
type Citation struct {
	Text   string
	Ranges map[string]Bounds
}

// Context supplies the immutable revision of known host observations.
type Context struct {
	// Alternatives lists mutually exclusive sets of role IDs. Unlisted roles are shared.
	Alternatives [][]string
	Revision     string
	Entities     []Entity
	Roles        []Assignment
	Mentions     []Reference
	Values       []KnownValue
}

// Request describes one extraction. Focus contains instance IDs.
type Request struct {
	Record   Event
	Fields   []Field
	Citation *Citation
	Known    Context
	Focus    []string
	Tags     []string
}

// Mention is local to a field. Parts refer to nested mention IDs.
type Mention struct {
	ID, Field string
	Span      ner.Span
	Parts     []string
}

// Entity identifies a participant within this event.
type Entity struct {
	ID, Type string
	Unnamed  bool
}

// Assignment attaches a role to a participant.
type Assignment struct {
	Rule, Field             string
	Uncertain               bool
	ID, Role, Entity, State string
	Evidence                []string
}

// Reference points at a host reading using field-local byte offsets.
type Reference struct {
	ID, Entity, Field string
	Range             Bounds
}

// KnownValue retains a host reading, including calendar and precision.
type KnownValue struct {
	ID, Field, Type, Value, Calendar, Precision string
}

// Observation retains a reading with its supporting mention.
type Observation struct {
	Kind, Mention string
	Duration      *Duration
}

// Fact binds argument names to local mention IDs.
type Fact struct {
	Label               string
	ID, Basis           string
	Negative, Uncertain bool
	Values              map[string]Argument
	Proofs              []Proof
	Evidence, DependsOn []string
	Kind, Rule          string
	Args                map[string]string
}

// Issue is a recoverable diagnostic.
type Issue struct {
	Evidence, DependsOn []string
	Candidates          []string
	// Alternatives groups proof IDs by mutually exclusive reading.
	Alternatives [][]string
	Code, Field  string
	Start, End   int
}

// Result preserves field-local coordinates and optional full citation NER.
type Result struct {
	// Alternatives contains independent outcomes, never a Cartesian product.
	Alternatives []Alternative
	Snapshot     Snapshot
	Mentions     []Mention
	Entities     []Entity
	Roles        []Assignment
	Observations []Observation
	Facts        []Fact
	Issues       []Issue
	Version      Version
	Document     ner.Result
	Candidates   []Mention
}
