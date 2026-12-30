// Package resultyaml handles the simulator's single-document YAML files.
package resultyaml

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Read accepts exactly one complete document, including fields whose value is
// zero (notably seed, sample_id, time.start and rejection counts).
func Read[T any](dir, name string, value *T) (err error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()

	dec := yaml.NewDecoder(f)
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return err
	}
	if err := dec.Decode(new(yaml.Node)); err != io.EOF {
		if err == nil {
			return errors.New("expected a single YAML document")
		}
		return err
	}

	if err := checkFor(reflect.TypeFor[T]())(doc.Content[0]); err != nil {
		return err
	}
	return doc.Decode(value)
}

// KnownFields alone allows missing keys, nulls and float-to-integer truncation.
// Build checks from the writer's tags once per document, not once per topology.
type check func(*yaml.Node) error

func fields(t reflect.Type, checks map[string]check, required map[string]bool) {
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, options, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if options == "inline" {
			fields(f.Type, checks, required)
			continue
		}

		checks[name] = checkFor(f.Type)
		if !strings.Contains(options, "omitempty") {
			required[name] = true
		}
	}
}

func checkFor(t reflect.Type) check {
	switch t.Kind() {
	case reflect.Pointer:
		return checkFor(t.Elem())
	case reflect.Struct:
		checks, required := make(map[string]check), make(map[string]bool)
		fields(t, checks, required)
		return func(n *yaml.Node) error {
			if n.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: expected %s mapping", n.Line, t)
			}
			count := 0
			for i := 0; i < len(n.Content); i += 2 {
				key := n.Content[i].Value
				if checks[key] == nil {
					return fmt.Errorf("line %d: unexpected %s field %q", n.Content[i].Line, t, key)
				}
				if required[key] {
					count++
				}
				if err := checks[key](n.Content[i+1]); err != nil {
					return fmt.Errorf("%s: %w", key, err)
				}
			}
			if count != len(required) {
				return fmt.Errorf("line %d: incomplete or duplicate fields in %s", n.Line, t)
			}
			return nil
		}
	case reflect.Map:
		elem := checkFor(t.Elem())
		return func(n *yaml.Node) error {
			if n.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: expected %s", n.Line, t)
			}
			for i := 0; i < len(n.Content); i += 2 {
				key := n.Content[i]
				id, err := strconv.Atoi(key.Value)
				if key.Tag != "!!int" || err != nil || id < 0 || key.Value != strconv.Itoa(id) {
					return fmt.Errorf("line %d: invalid topology ID %q", key.Line, key.Value)
				}
				if err := elem(n.Content[i+1]); err != nil {
					return fmt.Errorf("topology %s: %w", key.Value, err)
				}
			}
			return nil
		}
	case reflect.Slice:
		elem := checkFor(t.Elem())
		return func(n *yaml.Node) error {
			if n.Kind != yaml.SequenceNode {
				return fmt.Errorf("line %d: expected %s", n.Line, t)
			}
			for _, v := range n.Content {
				if err := elem(v); err != nil {
					return err
				}
			}
			return nil
		}
	default:
		// Fixed arrays use the sparse mappings checked by UnmarshalYAML.
		return func(n *yaml.Node) error {
			if n.Tag == "!!null" || n.Kind == yaml.AliasNode ||
				(t.Kind() == reflect.Uint64 || t.Kind() == reflect.Int) && n.Tag != "!!int" {
				return fmt.Errorf("line %d: invalid %s value %q", n.Line, t, n.Value)
			}
			return nil
		}
	}
}

// Write publishes the final name only once the complete document has been written.
func Write(output, name string, value any) error {
	f, err := os.CreateTemp(output, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())

	encoder := yaml.NewEncoder(f)
	encoder.SetIndent(2)
	encodeErr := encoder.Encode(value)
	if err := errors.Join(encodeErr, encoder.Close(), f.Close()); err != nil {
		return err
	}

	return os.Rename(f.Name(), filepath.Join(output, name))
}
