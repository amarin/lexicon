package record

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/amarin/lexicon/rules"
	"go.yaml.in/yaml/v3"
)

type manifest struct {
	Prelude map[string][]string
	Version int
	Fields  map[string][]string
	Witness WitnessSelector
}

// configure keeps file access within the supplied bundle. Each field book
// replaces the default book for that field, preserving YAML order.
func configure(c *Config) error {
	if c.Bundle == nil {
		if len(c.FieldBooks) > 0 {
			return errors.New("field books require record.yaml")
		}
		return nil
	}
	f, err := c.Bundle.Open("record.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		if len(c.FieldBooks) > 0 {
			return errors.New("field books require record.yaml")
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	var spec manifest
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err = dec.Decode(&spec); err != nil {
		return err
	}
	if spec.Version != 1 || dec.Decode(new(any)) != io.EOF {
		return errors.New("expected a single record manifest v1")
	}
	if spec.Witness != (WitnessSelector{}) {
		if c.Witness != (WitnessSelector{}) {
			return errors.New("duplicate witness selector")
		}
		c.Witness = spec.Witness
	}
	for kind, paths := range spec.Prelude {
		if len(c.FieldBooks[kind]) == 0 || len(paths) == 0 {
			return fmt.Errorf("missing host rules for %s", kind)
		}
		if spec.Fields == nil {
			spec.Fields = map[string][]string{}
		}
		if _, exists := spec.Fields[kind]; exists {
			return fmt.Errorf("duplicate field %s", kind)
		}
		spec.Fields[kind] = paths
	}
	if len(spec.Fields) == 0 && len(c.FieldBooks) == 0 {
		return nil
	}
	if len(c.FieldRules) > 0 {
		return errors.New("duplicate field rule configuration")
	}
	c.FieldRules = make(map[string]*rules.Book)
	for kind, files := range c.FieldBooks {
		if _, ok := spec.Fields[kind]; ok {
			continue
		}
		if len(files) == 0 || kind == "" {
			return fmt.Errorf("invalid host book %q", kind)
		}
		book, err := rules.Compile(files...)
		if err != nil {
			return fmt.Errorf("%s: %w", kind, err)
		}
		c.FieldRules[kind] = book
	}
	for field, paths := range spec.Fields {
		if len(paths) == 0 {
			return fmt.Errorf("empty rule list for %q", field)
		}
		var files []rules.File
		for _, path := range paths {
			if !fs.ValidPath(path) {
				return fmt.Errorf("invalid book path %q", path)
			}
			input, err := c.Bundle.Open(path)
			if err != nil {
				return err
			}
			file, err := rules.LoadNamed(path, input)
			input.Close()
			if err != nil {
				return err
			}
			files = append(files, file)
		}
		if spec.Prelude[field] != nil {
			files = append(files, c.FieldBooks[field]...)
		}
		book, err := rules.Compile(files...)
		if err != nil {
			return err
		}
		c.FieldRules[field] = book
	}
	return nil
}
