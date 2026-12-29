// Tests of NewCommand (the command lookup by schema name) and Schema (the
// embedded schema document).
package api_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Minnowo/simplex-go/api"
)

// Every command the schema lists has a NewCommand entry that returns a
// pointer to a zero value of the same Go type the examples use.
func TestNewCommandEverySchemaCommand(t *testing.T) {
	goTypes := map[string]reflect.Type{}
	for _, tc := range allCommands {
		name, _, _ := strings.Cut(tc.name, "/")
		goTypes[name] = reflect.TypeOf(tc.cmd)
	}
	names := schemaCommandNames(t)
	if len(names) != len(goTypes) {
		t.Fatalf("api.Schema lists %d commands, the examples %d", len(names), len(goTypes))
	}
	for _, name := range names {
		cmd, ok := api.NewCommand(name)
		if !ok || cmd == nil {
			t.Errorf("NewCommand(%q) = %v, %v; want a command", name, cmd, ok)
			continue
		}
		typ := reflect.TypeOf(cmd)
		if typ.Kind() != reflect.Pointer || typ.Elem() != goTypes[name] {
			t.Errorf("NewCommand(%q) is a %v, want *%v", name, typ, goTypes[name])
			continue
		}
		if !reflect.ValueOf(cmd).Elem().IsZero() {
			t.Errorf("NewCommand(%q) is not a zero value", name)
		}
	}
}

func TestNewCommandUnknown(t *testing.T) {
	for _, name := range []string{"", "NoSuchCommand", "apiGetChats", "CmdString", "APIGetChats/all"} {
		cmd, ok := api.NewCommand(name)
		if ok || cmd != nil {
			t.Errorf("NewCommand(%q) = %v, %v; want nil, false", name, cmd, ok)
		}
	}
}

func TestNewCommandReturnsFreshValues(t *testing.T) {
	a, _ := api.NewCommand("APIShowMyAddress")
	b, _ := api.NewCommand("APIShowMyAddress")
	a.(*api.APIShowMyAddress).UserId = 7
	if b.(*api.APIShowMyAddress).UserId != 0 {
		t.Fatal("NewCommand returned the same value twice")
	}
}

// Every example command survives JSON -> NewCommand -> json.Unmarshal with
// the same command text, which is how a server receives commands.
func TestNewCommandDecodesEveryCommand(t *testing.T) {
	for _, tc := range allCommands {
		name, _, _ := strings.Cut(tc.name, "/")
		want, err := tc.cmd.CmdString()
		if err != nil {
			t.Fatalf("%s: CmdString of the example: %v", tc.name, err)
		}
		params, err := json.Marshal(tc.cmd)
		if err != nil {
			t.Fatalf("%s: encoding the example: %v", tc.name, err)
		}
		cmd, ok := api.NewCommand(name)
		if !ok {
			t.Fatalf("%s: NewCommand(%q) failed", tc.name, name)
		}
		if err := json.Unmarshal(params, cmd); err != nil {
			t.Fatalf("%s: decoding %s: %v", tc.name, params, err)
		}
		got, err := cmd.CmdString()
		if err != nil {
			t.Fatalf("%s: CmdString: %v", tc.name, err)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", tc.name, got, want)
		}
	}
}

// api.Schema is the schema of this API version: same core version, same
// commands as the generated code.
func TestSchemaMatchesGeneratedCode(t *testing.T) {
	examples := uniqueCommandNames()
	names := schemaCommandNames(t)
	if len(names) != len(examples) {
		t.Fatalf("api.Schema lists %d commands, the generated code %d", len(names), len(examples))
	}
	for _, name := range names {
		if !examples[name] {
			t.Errorf("api.Schema lists %s, the generated code does not", name)
		}
	}
}

// schemaCommandNames reads the command names from the embedded schema,
// checking its version.
func schemaCommandNames(t *testing.T) []string {
	t.Helper()
	var doc struct {
		Version  string `json:"x-simplex-chat-version"`
		Commands []struct {
			Name string `json:"name"`
		} `json:"x-commands"`
	}
	if err := json.Unmarshal(api.Schema, &doc); err != nil {
		t.Fatalf("api.Schema is not JSON: %v", err)
	}
	if doc.Version != api.CoreVersion {
		t.Fatalf("api.Schema is for core %q, api.CoreVersion is %q", doc.Version, api.CoreVersion)
	}
	var names []string
	for _, c := range doc.Commands {
		names = append(names, c.Name)
	}
	if len(names) == 0 {
		t.Fatal("api.Schema lists no commands")
	}
	return names
}

// uniqueCommandNames are the command names of the generated examples.
func uniqueCommandNames() map[string]bool {
	names := map[string]bool{}
	for _, tc := range allCommands {
		name, _, _ := strings.Cut(tc.name, "/")
		names[name] = true
	}
	return names
}
