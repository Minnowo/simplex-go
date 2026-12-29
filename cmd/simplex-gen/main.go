// simplex-gen writes the Go API of this module (package api) from a
// simplex-json-schema document: every type, the ChatResponse and ChatEvent
// unions, and one struct per command with a CmdString method built from
// the command's syntax tree. The schema format is described in
// simplex-json-schema's docs/format.md.
//
// Usage: simplex-gen -schema FILE -out DIR
// Writes DIR/types_gen.go, DIR/responses_gen.go, DIR/events_gen.go,
// DIR/commands_gen.go (with NewCommand) and the test data
// DIR/commands_all_gen_test.go, gofmt-formatted, and copies the schema to
// DIR/schema_gen.json (embedded as api.Schema). Exits 1 if the schema holds
// something it cannot express in Go (the message names it), 2 on bad
// usage or I/O errors.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	schemaPath := flag.String("schema", "", "simplex-json-schema document to read")
	outDir := flag.String("out", "", "directory to write the generated files to")
	flag.Parse()
	if *schemaPath == "" || *outDir == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: simplex-gen -schema FILE -out DIR")
		os.Exit(2)
	}

	doc, err := loadSchema(*schemaPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "simplex-gen:", err)
		os.Exit(2)
	}
	files, err := generate(doc)
	if err != nil {
		fmt.Fprintln(os.Stderr, "simplex-gen:", err)
		os.Exit(1)
	}
	for _, f := range files {
		path := filepath.Join(*outDir, f.name)
		if err := os.WriteFile(path, f.content, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "simplex-gen:", err)
			os.Exit(2)
		}
	}
}
