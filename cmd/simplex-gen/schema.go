// Reading the schema document into the few shapes the generator needs.
// Objects keep their key order, so generated struct fields follow the
// schema's property order.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// node is one JSON object of the schema, with its keys in file order. A
// nil node is an empty object.
type node = *object

type object struct {
	keys []string
	vals map[string]any
}

// document is the parts of the schema the generator uses.
type document struct {
	version  string
	raw      []byte // the file as read, embedded as api.Schema
	commands []node
	defs     map[string]node
	defNames []string // sorted, so output is stable
}

func loadSchema(path string) (*document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	root, ok := v.(node)
	if !ok {
		return nil, fmt.Errorf("%s: not a JSON object", path)
	}
	if root.str("$schema") != "https://json-schema.org/draft/2020-12/schema" {
		return nil, fmt.Errorf("%s: not a JSON Schema 2020-12 document", path)
	}
	doc := &document{version: root.str("x-simplex-chat-version"), raw: data, defs: map[string]node{}}
	if doc.version == "" {
		return nil, fmt.Errorf("%s: no x-simplex-chat-version", path)
	}
	defs := root.obj("$defs")
	for _, name := range defs.keyList() {
		def := defs.obj(name)
		if def == nil {
			return nil, fmt.Errorf("$defs/%s is not an object", name)
		}
		doc.defs[name] = def
		doc.defNames = append(doc.defNames, name)
	}
	sort.Strings(doc.defNames)
	doc.commands = root.nodes("x-commands")
	return doc, nil
}

// decodeValue reads one JSON value, keeping object key order.
func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &object{vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("object key is not a string")
				}
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				if _, dup := o.vals[k]; dup {
					return nil, fmt.Errorf("duplicate object key %q", k)
				}
				o.keys = append(o.keys, k)
				o.vals[k] = v
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			var l []any
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				l = append(l, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return l, nil
		}
		return nil, fmt.Errorf("unexpected %v", t)
	default:
		return t, nil
	}
}

// defKind is the Go shape of a named type.
type defKind int

const (
	kindRecord defKind = iota
	kindUnion
	kindEnum
)

// kindOf tells records, unions and enums apart by the keywords
// simplex-json-schema writes for each (docs/format.md, "Types").
func kindOf(def node) (defKind, error) {
	if def.str("x-discriminator") == "type" {
		return kindUnion, nil
	}
	if members := def.nodes("oneOf"); len(members) > 0 {
		if members[0].has("enum") {
			return kindEnum, nil
		}
	}
	if def.str("type") == "object" {
		return kindRecord, nil
	}
	return 0, fmt.Errorf("unrecognized type definition")
}

// unionMember is one tagged member of a union (the x-unknown catch-all is
// not listed).
type unionMember struct {
	tag    string
	schema node
}

func unionMembers(def node) ([]unionMember, error) {
	var members []unionMember
	for _, m := range def.nodes("oneOf") {
		if m.boolean("x-unknown") {
			continue
		}
		tag := m.obj("properties").obj("type").str("const")
		if tag == "" {
			return nil, fmt.Errorf("union member without a type const")
		}
		members = append(members, unionMember{tag: tag, schema: m})
	}
	return members, nil
}

// enumValues are the listed values of an open enum.
func enumValues(def node) []string {
	var values []string
	for _, m := range def.nodes("oneOf") {
		if m.boolean("x-unknown") {
			continue
		}
		for _, v := range m.list("enum") {
			if s, ok := v.(string); ok {
				values = append(values, s)
			}
		}
	}
	return values
}

// property is one field of an object schema.
type property struct {
	name     string
	schema   node
	required bool
}

// properties lists an object schema's fields in schema order, without the
// "type" tag of union members.
func properties(obj node) []property {
	props := obj.obj("properties")
	required := map[string]bool{}
	for _, r := range obj.list("required") {
		if s, ok := r.(string); ok {
			required[s] = true
		}
	}
	var out []property
	for _, name := range props.keyList() {
		if name == "type" {
			continue
		}
		out = append(out, property{name: name, schema: props.obj(name), required: required[name]})
	}
	return out
}

// refName is the $defs name a "$ref" points at, or "".
func refName(s node) string {
	return strings.TrimPrefix(s.str("$ref"), "#/$defs/")
}

func (n node) keyList() []string {
	if n == nil {
		return nil
	}
	return n.keys
}

func (n node) has(k string) bool {
	if n == nil {
		return false
	}
	_, ok := n.vals[k]
	return ok
}

func (n node) get(k string) any {
	if n == nil {
		return nil
	}
	return n.vals[k]
}

func (n node) str(k string) string {
	s, _ := n.get(k).(string)
	return s
}

func (n node) boolean(k string) bool {
	b, _ := n.get(k).(bool)
	return b
}

func (n node) obj(k string) node {
	o, _ := n.get(k).(node)
	return o
}

func (n node) list(k string) []any {
	l, _ := n.get(k).([]any)
	return l
}

func (n node) nodes(k string) []node {
	var out []node
	for _, v := range n.list(k) {
		if o, ok := v.(node); ok {
			out = append(out, o)
		}
	}
	return out
}
