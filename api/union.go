// JSON helpers for the generated unions (*_gen.go). A union is a JSON
// object whose "type" field names the member; the member's own fields sit
// next to it.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// unionTag reads the "type" field of a union object.
func unionTag(data []byte) (string, error) {
	var head struct {
		Type *string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return "", err
	}
	if head.Type == nil {
		return "", fmt.Errorf("no \"type\" field")
	}
	return *head.Type, nil
}

// marshalTagged writes member v as a JSON object with "type": tag first.
func marshalTagged(tag string, v any) ([]byte, error) {
	fields, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(fields) < 2 || fields[0] != '{' {
		return nil, fmt.Errorf("api: union member %q is not a JSON object", tag)
	}
	tagJSON, err := json.Marshal(tag)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(`{"type":`)
	out.Write(tagJSON)
	if rest := bytes.TrimSpace(fields[1:]); len(rest) > 0 && rest[0] != '}' {
		out.WriteByte(',')
	}
	out.Write(fields[1:])
	return out.Bytes(), nil
}

// marshalUnlisted writes a member with a tag the schema does not list:
// the raw object as received, or just its tag when built in Go.
func marshalUnlisted(tag string, raw json.RawMessage) ([]byte, error) {
	if raw != nil {
		return raw, nil
	}
	return marshalTagged(tag, struct{}{})
}
