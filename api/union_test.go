// Tests of union JSON decoding and encoding at the package interface.
package api_test

import (
	"encoding/json"
	"testing"

	"github.com/Minnowo/simplex-go/api"
)

func TestUnionDecodesKnownMember(t *testing.T) {
	var mc api.MsgContent
	if err := json.Unmarshal([]byte(`{"type":"text","text":"hi"}`), &mc); err != nil {
		t.Fatal(err)
	}
	v, ok := mc.Value.(*api.MsgContentText)
	if !ok {
		t.Fatalf("Value is %T, want *api.MsgContentText", mc.Value)
	}
	if v.Text != "hi" || mc.Tag() != "text" {
		t.Fatalf("got %+v, tag %q", v, mc.Tag())
	}
}

func TestUnionEncodesTagFirst(t *testing.T) {
	out, err := json.Marshal(api.MsgContent{Value: &api.MsgContentText{Text: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"type":"text","text":"hi"}` {
		t.Fatalf("got %s", out)
	}
}

func TestUnionEncodesMemberWithoutFields(t *testing.T) {
	out, err := json.Marshal(api.ChatDeleteMode{Value: &api.ChatDeleteModeMessages{}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"type":"messages"}` {
		t.Fatalf("got %s", out)
	}
}

// A content type from a newer peer: the core sends the raw object, which
// must survive a decode and encode unchanged.
func TestUnionKeepsUnlistedTagAsRaw(t *testing.T) {
	in := `{"type":"hologram","text":"x","depth":3}`
	var mc api.MsgContent
	if err := json.Unmarshal([]byte(in), &mc); err != nil {
		t.Fatal(err)
	}
	v, ok := mc.Value.(*api.MsgContentUnlisted)
	if !ok {
		t.Fatalf("Value is %T, want *api.MsgContentUnlisted", mc.Value)
	}
	if v.Type != "hologram" || mc.Tag() != "hologram" {
		t.Fatalf("got type %q", v.Type)
	}
	out, err := json.Marshal(mc)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Fatalf("got %s, want %s", out, in)
	}
}

func TestUnionWithoutTypeIsAnError(t *testing.T) {
	var mc api.MsgContent
	if err := json.Unmarshal([]byte(`{"text":"hi"}`), &mc); err == nil {
		t.Fatal("want an error")
	}
}

func TestUnionWithNoValueDoesNotEncode(t *testing.T) {
	if _, err := json.Marshal(api.MsgContent{}); err == nil {
		t.Fatal("want an error")
	}
}

func TestEnumKeepsUnknownValues(t *testing.T) {
	var m api.CIDeleteMode
	if err := json.Unmarshal([]byte(`"vanish"`), &m); err != nil {
		t.Fatal(err)
	}
	if m != "vanish" {
		t.Fatalf("got %q", m)
	}
}
