package kit

import "fmt"

var (
	// ErrInvalidManifest is returned when the manifest is missing or cannot
	// be decoded.
	ErrInvalidManifest = fmt.Errorf("kit: invalid manifest")

	// ErrUnknownFormat is returned when the manifest format version is not
	// supported.
	ErrUnknownFormat = fmt.Errorf("kit: unknown format version")

	// ErrChecksumMismatch is returned when a listed component's file SHA-256
	// does not match the checksum recorded in the manifest.
	ErrChecksumMismatch = fmt.Errorf("kit: checksum mismatch")

	// ErrDuplicateComponent is returned when the manifest lists the same
	// component filename more than once.
	ErrDuplicateComponent = fmt.Errorf("kit: duplicate component")

	// ErrMissingComponent is returned when a component listed in the manifest
	// is absent from the kit directory.
	ErrMissingComponent = fmt.Errorf("kit: missing component")

	// ErrConflictingBase is returned when an existing kit contains base.dat
	// and a separate base path is also supplied during creation.
	ErrConflictingBase = fmt.Errorf("kit: conflicting base")

	// ErrUnknownComponent is returned when a component name is not one of
	// the recognised kit files.
	ErrUnknownComponent = fmt.Errorf("kit: unknown component name")

	// ErrInvalidData is returned when a listed component's data cannot be
	// decoded.
	ErrInvalidData = fmt.Errorf("kit: invalid component data")

	// ErrContentVersionMismatch is returned when the computed content version
	// does not match the one recorded in the manifest.
	ErrContentVersionMismatch = fmt.Errorf("kit: content version mismatch")
)
