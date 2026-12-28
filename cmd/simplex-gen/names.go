// Go identifiers from schema names, and a registry that fails on clashes.
package main

import (
	"fmt"
	"strings"
	"unicode"
)

// ident turns a schema name into an exported Go identifier. Parts split
// on "_" and "-" are capitalized and joined; all-caps parts become title
// case; a trailing "_" is kept, since the schema has fields "x" and "x_"
// that mean different things.
//
//	"chatId" -> "ChatId", "bad_request" -> "BadRequest",
//	"BAD_AUTH" -> "BadAuth", "intro-inv" -> "IntroInv",
//	"memberRole_" -> "MemberRole_"
func ident(name string) string {
	var b strings.Builder
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' })
	for _, p := range parts {
		if len(p) > 1 && strings.ToUpper(p) == p {
			p = p[:1] + strings.ToLower(p[1:])
		}
		r := []rune(p)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	if strings.HasSuffix(name, "_") {
		b.WriteString("_")
	}
	out := b.String()
	if out == "" || !unicode.IsLetter([]rune(out)[0]) {
		out = "X" + out
	}
	return out
}

// names hands out package-level Go names and fails when two schema names
// map to the same one.
type names struct {
	used map[string]string // Go name -> what it was made from
}

func newNames() *names {
	return &names{used: map[string]string{}}
}

func (n *names) claim(goName, from string) error {
	if prev, ok := n.used[goName]; ok {
		return fmt.Errorf("go name %s is made from both %s and %s", goName, prev, from)
	}
	n.used[goName] = from
	return nil
}
