// Example command values for the all-commands test: every command with
// only its required fields, and again with every optional field set. The values are simple ("x", 1, the first enum value, the first
// union member) and only need to make text the core's parser accepts.
package main

import (
	"fmt"
	"strings"
)

// sampleLink is a valid one-time invitation link, from simplex-chat's
// tests/ProtocolTests.hs at the pinned commit.
const sampleLink = "simplex:/invitation#/?v=1&smp=smp%3A%2F%2F1234-w%3D%3D%40smp.simplex.im%3A5223%2F3456-w%3D%3D%23%2F%3Fv%3D1-4%26dh%3DMCowBQYDK2VuAyEAjiswwI3O_NlS8Fk3HJUW870EY2bAwmttMBsvRB9eV3o%253D&e2e=v%3D3%26x3dh%3DMEIwBQYDK2VvAzkAmKuSYeQ_m0SixPDS8Wq8VBaTS1cW-Lp0n0h4Diu-kUpR-qXx4SDJ32YGEFoGFGSbGPry5Ychr6U%3D%2CMEIwBQYDK2VvAzkAmKuSYeQ_m0SixPDS8Wq8VBaTS1cW-Lp0n0h4Diu-kUpR-qXx4SDJ32YGEFoGFGSbGPry5Ychr6U%3D"

// sampleContactLink is a valid contact address link, from simplex-chat's
// docs/ABOUT.md at the pinned commit.
const sampleContactLink = "https://simplex.chat/contact#/?v=2&smp=smp%3A%2F%2FPQUV2eL0t7OStZOoAsPEV2QYWt4-xilbakvGUGOItUo%3D%40smp6.simplex.im%2FK1rslx-m5bpXVIdMZg9NLUZ_8JBm8xTt%23%2F%3Fv%3D1%26dh%3DMCowBQYDK2VuAyEALDeVe-sG8mRY22LsXlPgiwTNs9dbiLrNuA7f3ZMAJ2w%253D%26srv%3Dbylepyau3ty4czmn77q4fglvperknl4bi2eb2fdy2bh4jxtf32kf73yd.onion"

// exampleOverrides are example values for fields whose format the schema
// does not describe (it says "string"; the core's parser checks the
// format), by "Type.field", or "Command.field" for command parameters.
// Formats from simplex-chat's parsers (Library/Commands.hs) and the
// types' StrEncoding/FromJSON instances.
var exampleOverrides = map[string]string{
	"CreatedConnLink.connFullLink":     "sampleLink",                                           // ConnectionRequestUri
	"CreatedConnLink.connShortLink":    "sampleLink",                                           // parsed as a link
	"APIPrepareGroup.connLinkContact":  "api.CreatedConnLink{ConnFullLink: sampleContactLink}", // contact link only
	"APIConnectPlan.connectTarget":     "sampleLink",                                           // a link or a SimpleX name
	"Connect.connTarget_":              "sampleLink",                                           // a link or a SimpleX name
	"APISetUserDomain.simplexDomain":   `"example.simplex"`,                                    // SimplexDomain: name.simplex
	"APIPrepareContact.verifiedDomain": `"example.simplex"`,                                    // SimplexDomain
	"APIPrepareGroup.verifiedDomain":   `"example.simplex"`,                                    // SimplexDomain
	"MsgReactionEmoji.emoji":           `"\U0001F44D"`,                                         // one of the 8 allowed reactions (mrEmojiChar)
	"GroupOwnerContact.memberId":       `"MTIz"`,                                               // base64url
	"LinkOwnerSig.ownerId":             `"MTIz"`,                                               // base64url
	"LinkOwnerSig.chatBinding":         `"MTIz"`,                                               // base64url
	"LinkOwnerSig.ownerSig":            `"` + zeroSignature + `"`,                              // Ed25519 signature, 64 bytes
	"APISendServiceResponse.requestId": `"MTIz"`,                                               // AgentInvId, base64url
}

// zeroSignature is 64 zero bytes in base64url: a well-formed Ed25519
// signature (it is parsed, not verified).
const zeroSignature = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="

// enumExamples pick another value than the first where commands do not
// accept the first (GroupMemberRole "relay" is not a role you can give).
var enumExamples = map[string]string{
	"GroupMemberRole": "member",
}

// exampleFile writes commands_all_gen_test.go (package api_test).
func (g *gen) exampleFile() error {
	g.file.use("github.com/Minnowo/simplex-go/api")
	g.file.p("func exPtr[T any](v T) *T { return &v }\n\n")
	g.file.p("// sampleLink is a valid invitation link from simplex-chat's tests.\n")
	g.file.p("const sampleLink = %q\n\n", sampleLink)
	g.file.p("// sampleContactLink is a valid contact link from simplex-chat's docs.\n")
	g.file.p("const sampleContactLink = %q\n\n", sampleContactLink)
	g.file.p("// allCommands has every command with only its required fields\n")
	g.file.p("// (\"/required\") and, if it has optional fields, with all of them set\n")
	g.file.p("// (\"/all\").\n")
	g.file.p("var allCommands = []struct {\n\tname string\n\tcmd  api.Command\n}{\n")
	for _, cmd := range g.doc.commands {
		name := ident(cmd.str("name"))
		variants := []bool{false}
		for _, prop := range properties(cmd.obj("params")) {
			if !prop.required {
				variants = append(variants, true)
				break
			}
		}
		for _, full := range variants {
			lit, err := g.exampleRecord(cmd.str("name"), "api."+name, cmd.obj("params"), full, writtenParams(cmd.obj("syntax")), map[string]bool{})
			if err != nil {
				return fmt.Errorf("command %s: %w", cmd.str("name"), err)
			}
			variant := "required"
			if full {
				variant = "all"
			}
			g.file.p("\t{%q, %s},\n", name+"/"+variant, lit)
		}
	}
	g.file.p("}\n")
	return nil
}

// exampleRecord is a composite literal of goType with an example for
// every required field, and for every optional one when full is set.
// Nested values only get their required fields.
// owner is the schema name of the type (or command) for
// exampleOverrides; needed are optional fields to set anyway because the
// syntax writes them outside an "optional" node.
func (g *gen) exampleRecord(owner, goType string, obj node, full bool, needed map[string]bool, stack map[string]bool) (string, error) {
	var b strings.Builder
	b.WriteString(goType + "{")
	for _, prop := range properties(obj) {
		if !prop.required && !full && !needed[prop.name] {
			continue
		}
		t, err := g.goType(prop.schema, !prop.required)
		if err != nil {
			return "", err
		}
		v, ok := exampleOverrides[owner+"."+prop.name]
		if !ok {
			v, err = g.example(prop.schema, full, stack)
			if err != nil {
				return "", fmt.Errorf("field %s: %w", prop.name, err)
			}
		}
		if strings.HasPrefix(t, "*") {
			v = "exPtr(" + v + ")"
		}
		fmt.Fprintf(&b, "%s: %s, ", ident(prop.name), v)
	}
	b.WriteString("}")
	return b.String(), nil
}

// example is a Go expression of the base (non-pointer) type of s.
func (g *gen) example(s node, full bool, stack map[string]bool) (string, error) {
	if name := refName(s); name != "" {
		return g.exampleDef(name, stack)
	}
	if alts := s.nodes("anyOf"); len(alts) == 2 {
		return g.example(alts[0], full, stack)
	}
	switch s.str("type") {
	case "boolean":
		if full {
			return "true", nil
		}
		return "false", nil
	case "string":
		if s.str("format") == "date-time" {
			g.file.use("time")
			return "time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)", nil
		}
		return `"x"`, nil
	case "integer":
		t, err := g.baseType(s)
		if err != nil {
			return "", err
		}
		return t + "(1)", nil
	case "number":
		return "float64(1)", nil
	case "array":
		t, err := g.baseType(s)
		if err != nil {
			return "", err
		}
		el, err := g.example(s.obj("items"), false, stack)
		if err != nil {
			return "", err
		}
		return qualify(t) + "{" + el + "}", nil
	case "object":
		t, err := g.baseType(s)
		if err != nil {
			return "", err
		}
		if t == "json.RawMessage" {
			return `json.RawMessage("{}")`, nil
		}
		val, err := g.example(s.obj("additionalProperties"), false, stack)
		if err != nil {
			return "", err
		}
		key := `"x"`
		if s.str("x-key-type") == "int64" {
			key = "1"
		}
		return qualify(t) + "{" + key + ": " + val + "}", nil
	}
	return "", fmt.Errorf("no example for schema of type %q", s.str("type"))
}

func (g *gen) exampleDef(name string, stack map[string]bool) (string, error) {
	if stack[name] {
		return "", fmt.Errorf("recursive type %s", name)
	}
	stack[name] = true
	defer delete(stack, name)
	def := g.doc.defs[name]
	goName := "api." + ident(name)
	kind, err := kindOf(def)
	if err != nil {
		return "", err
	}
	switch kind {
	case kindEnum:
		values := enumValues(def)
		if len(values) == 0 {
			return "", fmt.Errorf("enum %s has no values", name)
		}
		if v, ok := enumExamples[name]; ok {
			return goName + ident(v), nil
		}
		return goName + ident(values[0]), nil
	case kindUnion:
		members, err := unionMembers(def)
		if err != nil {
			return "", err
		}
		var lastErr error
		for _, m := range members {
			lit, err := g.exampleRecord(name+ident(m.tag), goName+ident(m.tag), m.schema, false, nil, stack)
			if err == nil {
				return goName + "{Value: &" + lit + "}", nil
			}
			lastErr = err
		}
		return "", fmt.Errorf("no member of %s can be built: %w", name, lastErr)
	}
	return g.exampleRecord(name, goName, def, false, nil, stack)
}

// writtenParams are the parameters a syntax tree writes outside any
// "optional" node: the text needs them even if the schema says optional.
func writtenParams(syntax node) map[string]bool {
	out := map[string]bool{}
	var walk func(n node)
	walk = func(n node) {
		switch n.str("kind") {
		case "concat":
			for _, item := range n.nodes("items") {
				walk(item)
			}
		case "optional":
			walk(n.obj("absent"))
		case "choice":
			for _, c := range n.nodes("cases") {
				walk(c.obj("expr"))
			}
			walk(n.obj("default"))
		case "param", "join", "json", "onOff":
			out[n.str("param")] = true
		}
	}
	walk(syntax)
	return out
}

// qualify prefixes the api type names in a Go type with "api.".
func qualify(t string) string {
	switch {
	case strings.HasPrefix(t, "[]"):
		return "[]" + qualify(t[2:])
	case strings.HasPrefix(t, "*"):
		return "*" + qualify(t[1:])
	case strings.HasPrefix(t, "map["):
		end := strings.Index(t, "]")
		return "map[" + qualify(t[4:end]) + "]" + qualify(t[end+1:])
	}
	switch t {
	case "string", "bool", "int64", "uint32", "float64", "json.RawMessage", "time.Time":
		return t
	}
	return "api." + t
}
