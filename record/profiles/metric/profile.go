// Package metric embeds the sealed Russian parish register profile.
// Supply the host's ordered person rules in record.Config.FieldBooks["deceased"].
package metric

import (
	"embed"
	"io/fs"
)

//go:embed *.yaml
var files embed.FS

// Bundle exposes the read-only profile. Hosts may also load the same files
// from an external directory to change rules independently of the executable.
func Bundle() fs.FS { return files }
