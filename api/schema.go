// The schema this package was generated from, embedded.
package api

import _ "embed"

// Schema is the simplex-json-schema document (JSON) that the *_gen.go
// files of this package were generated from, byte for byte. Other
// generators (for example of TypeScript types) can read it to stay on the
// exact same API version as this package. Do not modify it.
//
//go:embed schema_gen.json
var Schema []byte
