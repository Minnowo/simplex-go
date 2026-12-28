// Go types for property schemas (docs/format.md of simplex-json-schema,
// "Types", lists the shapes).
package main

import (
	"fmt"
)

// goType is the Go type of a field with this schema. Optional fields are
// pointers, except slices, maps and json.RawMessage, where nil already
// means absent.
func (g *gen) goType(s node, optional bool) (string, error) {
	t, err := g.baseType(s)
	if err != nil {
		return "", err
	}
	if optional && !nilable(t) {
		return "*" + t, nil
	}
	return t, nil
}

func (g *gen) baseType(s node) (string, error) {
	if name := refName(s); name != "" {
		if _, ok := g.doc.defs[name]; !ok {
			return "", fmt.Errorf("unresolved $ref %s", name)
		}
		return ident(name), nil
	}
	if alts := s.nodes("anyOf"); len(alts) == 2 && alts[1].str("type") == "null" {
		t, err := g.baseType(alts[0])
		if err != nil {
			return "", err
		}
		if nilable(t) {
			return t, nil
		}
		return "*" + t, nil
	}
	switch s.str("type") {
	case "boolean":
		return "bool", nil
	case "string":
		if s.str("format") == "date-time" {
			g.file.use("time")
			return "time.Time", nil
		}
		return "string", nil
	case "integer":
		switch s.str("format") {
		case "int64":
			return "int64", nil
		case "uint32":
			return "uint32", nil
		}
		return "", fmt.Errorf("integer with format %q", s.str("format"))
	case "number":
		return "float64", nil
	case "array":
		elem, err := g.baseType(s.obj("items"))
		if err != nil {
			return "", err
		}
		return "[]" + elem, nil
	case "object":
		if s.has("additionalProperties") {
			val, err := g.baseType(s.obj("additionalProperties"))
			if err != nil {
				return "", err
			}
			switch s.str("x-key-type") {
			case "string":
				return "map[string]" + val, nil
			case "int64":
				return "map[int64]" + val, nil
			}
			return "", fmt.Errorf("map with key type %q", s.str("x-key-type"))
		}
		if !s.has("properties") {
			g.file.use("encoding/json")
			return "json.RawMessage", nil
		}
	}
	return "", fmt.Errorf("unsupported property schema (type %q)", s.str("type"))
}

func nilable(t string) bool {
	return len(t) >= 2 && t[:2] == "[]" || len(t) >= 4 && t[:4] == "map[" || t == "json.RawMessage"
}
