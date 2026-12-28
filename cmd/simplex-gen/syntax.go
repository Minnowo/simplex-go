// Go code for command syntax trees. The rules for each node kind are the
// ones in simplex-json-schema's docs/format.md ("Command syntax"); its
// render-command tool is the reference, checked against the core's own
// command parser.
package main

import (
	"bytes"
	"fmt"
	"strings"
)

// binding is what a syntax parameter name stands for in Go.
type binding struct {
	expr     string // Go expression
	schema   node   // property schema (nil for a literal tag)
	goType   string // Go type of expr
	optional bool   // the field is optional (a pointer or nilable type)
	literal  bool   // expr is a Go string literal (a union member's tag)
}

// scope is everything a syntax tree can name.
type scope struct {
	params map[string]binding
	// unionTag is the member's tag while writing a union member's syntax,
	// so "choice" on self is decided when generating.
	unionTag string
	// enumSelf is the receiver while writing an enum's syntax, so
	// "choice" on self switches on its value; enumValues are the values
	// the schema lists.
	enumSelf   string
	enumValues []string
}

// recordScope binds the fields of an object schema to recv.Field.
func recordScope(recv string, obj node) *scope {
	sc := &scope{params: map[string]binding{}}
	for _, prop := range properties(obj) {
		sc.params[prop.name] = binding{
			expr:     recv + "." + ident(prop.name),
			schema:   prop.schema,
			optional: !prop.required,
		}
	}
	return sc
}

// syntaxBody is the Go statements that write the tree to b, a
// strings.Builder, returning "", err on failure.
func (g *gen) syntaxBody(syntax node, sc *scope) (string, error) {
	e := &emitter{g: g}
	if err := e.bindTypes(sc); err != nil {
		return "", err
	}
	if err := e.emit(syntax, sc); err != nil {
		return "", err
	}
	return e.w.String(), nil
}

type emitter struct {
	g *gen
	w bytes.Buffer
	n int // counter for temporary variable names
}

func (e *emitter) bindTypes(sc *scope) error {
	for name, b := range sc.params {
		if b.literal {
			continue
		}
		t, err := e.g.goType(b.schema, b.optional)
		if err != nil {
			return fmt.Errorf("parameter %s: %w", name, err)
		}
		b.goType = t
		sc.params[name] = b
	}
	return nil
}

func (e *emitter) p(format string, args ...any) {
	fmt.Fprintf(&e.w, format, args...)
}

func (e *emitter) tmp(prefix string) string {
	e.n++
	return fmt.Sprintf("%s%d", prefix, e.n)
}

func (e *emitter) emit(n node, sc *scope) error {
	switch kind := n.str("kind"); kind {
	case "concat":
		for _, item := range n.nodes("items") {
			if err := e.emit(item, sc); err != nil {
				return err
			}
		}
	case "text":
		if v := n.str("value"); v != "" {
			e.p("b.WriteString(%q)\n", v)
		}
	case "param":
		b, err := e.lookup(n, sc)
		if err != nil {
			return err
		}
		return e.writeValue(b)
	case "optional":
		return e.emitOptional(n, sc)
	case "choice":
		return e.emitChoice(n, sc)
	case "join":
		return e.emitJoin(n, sc)
	case "json":
		b, err := e.lookup(n, sc)
		if err != nil {
			return err
		}
		e.g.file.use("encoding/json")
		j := e.tmp("j")
		e.p("%s, err := json.Marshal(%s)\nif err != nil {\nreturn \"\", err\n}\nb.Write(%s)\n", j, b.expr, j)
	case "onOff":
		b, err := e.lookup(n, sc)
		if err != nil {
			return err
		}
		if b.goType != "bool" {
			return fmt.Errorf("onOff on %s, not bool", b.goType)
		}
		e.p("if %s {\nb.WriteString(\"on\")\n} else {\nb.WriteString(\"off\")\n}\n", b.expr)
	case "onOffParam":
		return e.emitOnOffParam(n, sc)
	default:
		return fmt.Errorf("unknown syntax node %q", kind)
	}
	return nil
}

func (e *emitter) lookup(n node, sc *scope) (binding, error) {
	name := n.str("param")
	b, ok := sc.params[name]
	if !ok {
		return binding{}, fmt.Errorf("unknown parameter %q", name)
	}
	return b, nil
}

// writeValue writes a parameter: with its type's own syntax if it has
// one, otherwise plain (strings as they are, integers in decimal, enums
// as their string).
func (e *emitter) writeValue(b binding) error {
	if b.literal {
		e.p("b.WriteString(%s)\n", b.expr)
		return nil
	}
	if strings.HasPrefix(b.goType, "*") {
		// An optional field written outside an "optional" node (upstream
		// does this, for example APIConnectPlan's connectTarget): the text
		// needs it, so not setting it is an error, as in render-command.
		e.g.file.use("fmt")
		e.p("if %s == nil {\nreturn \"\", fmt.Errorf(\"api: %s must be set\")\n}\n", b.expr, strings.TrimPrefix(b.expr, "c."))
		inner := b
		inner.expr = "(*" + b.expr + ")"
		inner.goType = strings.TrimPrefix(b.goType, "*")
		return e.writeValue(inner)
	}
	if name := refName(b.schema); name != "" {
		def := e.g.doc.defs[name]
		if def.has("x-syntax") {
			s := e.tmp("s")
			e.p("%s, err := %s.CmdString()\nif err != nil {\nreturn \"\", err\n}\nb.WriteString(%s)\n", s, b.expr, s)
			return nil
		}
		kind, err := kindOf(def)
		if err != nil {
			return err
		}
		if kind == kindEnum {
			e.p("b.WriteString(string(%s))\n", b.expr)
			return nil
		}
		return fmt.Errorf("parameter %s of type %s has no syntax", b.expr, name)
	}
	return e.writePlain(b.expr, b.goType)
}

func (e *emitter) writePlain(expr, goType string) error {
	switch goType {
	case "string":
		e.p("b.WriteString(%s)\n", expr)
	case "int64":
		e.g.file.use("strconv")
		e.p("b.WriteString(strconv.FormatInt(%s, 10))\n", expr)
	case "uint32":
		e.g.file.use("strconv")
		e.p("b.WriteString(strconv.FormatUint(uint64(%s), 10))\n", expr)
	default:
		return fmt.Errorf("cannot write %s of type %s as plain text", expr, goType)
	}
	return nil
}

// emitOptional writes "present" when the parameter is set (not nil),
// otherwise "absent". Inside "present" the parameter is the value itself.
func (e *emitter) emitOptional(n node, sc *scope) error {
	b, err := e.lookup(n, sc)
	if err != nil {
		return err
	}
	inner := b
	switch {
	case strings.HasPrefix(b.goType, "*"):
		inner.expr = "(*" + b.expr + ")"
		inner.goType = strings.TrimPrefix(b.goType, "*")
	case nilable(b.goType):
	default:
		return fmt.Errorf("optional on %s, which is required", b.expr)
	}
	presentScope := sc.with(n.str("param"), inner)
	e.p("if %s != nil {\n", b.expr)
	if err := e.emit(n.obj("present"), presentScope); err != nil {
		return err
	}
	absent := n.obj("absent")
	if absent.str("kind") != "text" || absent.str("value") != "" {
		e.p("} else {\n")
		if err := e.emit(absent, sc); err != nil {
			return err
		}
	}
	e.p("}\n")
	return nil
}

// emitChoice handles "choice" on self: for a union member the case is
// picked while generating; for an enum the code switches on the value.
func (e *emitter) emitChoice(n node, sc *scope) error {
	if n.str("param") != "self" {
		return fmt.Errorf("choice on %q (only self is supported)", n.str("param"))
	}
	cases := n.nodes("cases")
	switch {
	case sc.unionTag != "":
		for _, c := range cases {
			if c.str("tag") == sc.unionTag {
				return e.emit(c.obj("expr"), sc)
			}
		}
		return e.emit(n.obj("default"), sc)
	case sc.enumSelf != "":
		// Listed values without a case take the default; a value the
		// schema does not list (or "", the Go zero value) is an error
		// rather than silently writing the default.
		inCase := map[string]bool{}
		e.p("switch %s {\n", sc.enumSelf)
		for _, c := range cases {
			inCase[c.str("tag")] = true
			e.p("case %q:\n", c.str("tag"))
			if err := e.emit(c.obj("expr"), sc); err != nil {
				return err
			}
		}
		var rest []string
		for _, v := range sc.enumValues {
			if !inCase[v] {
				rest = append(rest, fmt.Sprintf("%q", v))
			}
		}
		if len(rest) > 0 {
			e.p("case %s:\n", strings.Join(rest, ", "))
			if err := e.emit(n.obj("default"), sc); err != nil {
				return err
			}
		}
		e.g.file.use("fmt")
		e.p("default:\nreturn \"\", fmt.Errorf(\"api: cannot write %%q as command text: not a listed value\", string(%s))\n}\n", sc.enumSelf)
		return nil
	}
	return fmt.Errorf("choice on self outside a union or enum")
}

// emitJoin writes an array's elements as plain values with the
// separator between them.
func (e *emitter) emitJoin(n node, sc *scope) error {
	b, err := e.lookup(n, sc)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(b.goType, "[]") {
		return fmt.Errorf("join on %s, not an array", b.expr)
	}
	i, el := e.tmp("i"), e.tmp("e")
	e.p("for %s, %s := range %s {\nif %s > 0 {\nb.WriteString(%q)\n}\n", i, el, b.expr, i, n.str("separator"))
	if err := e.writePlain(el, strings.TrimPrefix(b.goType, "[]")); err != nil {
		return err
	}
	e.p("}\n")
	return nil
}

// emitOnOffParam writes " label=on" / " label=off" by the default:
// null: from the value, nothing if not set; false: " label=on" only when
// true; true: " label=off" unless true (also when not set).
func (e *emitter) emitOnOffParam(n node, sc *scope) error {
	b, err := e.lookup(n, sc)
	if err != nil {
		return err
	}
	label := n.str("label")
	var set, isTrue string
	switch b.goType {
	case "bool":
		set, isTrue = "true", b.expr
	case "*bool":
		set, isTrue = b.expr+" != nil", b.expr+" != nil && *"+b.expr
	default:
		return fmt.Errorf("onOffParam on %s, not bool", b.goType)
	}
	switch def := n.get("default").(type) {
	case nil:
		value := b.expr
		if b.goType == "*bool" {
			value = "*" + b.expr // only read inside the != nil check below
		}
		write := fmt.Sprintf("if %s {\nb.WriteString(%q)\n} else {\nb.WriteString(%q)\n}\n", value, " "+label+"=on", " "+label+"=off")
		if set == "true" {
			e.p("%s", write)
		} else {
			e.p("if %s {\n%s}\n", set, write)
		}
	case bool:
		if def {
			e.p("if !(%s) {\nb.WriteString(%q)\n}\n", isTrue, " "+label+"=off")
		} else {
			e.p("if %s {\nb.WriteString(%q)\n}\n", isTrue, " "+label+"=on")
		}
	default:
		return fmt.Errorf("onOffParam default %v", def)
	}
	return nil
}

// with is a copy of the scope with one name rebound.
func (sc *scope) with(name string, b binding) *scope {
	params := make(map[string]binding, len(sc.params))
	for k, v := range sc.params {
		params[k] = v
	}
	params[name] = b
	return &scope{params: params, unionTag: sc.unionTag, enumSelf: sc.enumSelf, enumValues: sc.enumValues}
}
