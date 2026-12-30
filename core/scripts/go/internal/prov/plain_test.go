package prov

import (
	"strings"
	"testing"
)

func TestPlainBlocks(t *testing.T) {
	s := tSchema(t, nil)
	text := "a\u2028b\n" + kv{"skill", "x", "tool_use_id", "T"}.block() + "\n"
	b, err := PlainBlocks(s, text)
	if err != nil || len(b) != 1 || !b[0].Closed || b[0].Line != 2 {
		t.Fatalf("%+v, %v", b, err)
	}
	if v, clash := PlainField(b[0].Body, "tool_use_id"); v != "T" || clash {
		t.Errorf("tool_use_id %q %v", v, clash)
	}
	for name, was := range map[string][2]string{
		"another line end":           {"tool_use_id: T", "tool_use_id: T\u2028x: hidden"},
		"the marker inside":          {"skill: x", "note: " + s.Marker + "\nskill: x"},
		"a skill outside plain text": {"skill: x", "skill: \u00e9"},
	} {
		if b, err := PlainBlocks(s, strings.Replace(text, was[0], was[1], 1)); err == nil {
			t.Errorf("%s was read: %+v", name, b)
		}
	}
	if got, err := PlainBlocks(s, strings.Replace(text, tOpen, "<!-- another", 1)); err != nil || len(got) != 0 {
		t.Errorf("a text with no block: %+v, %v", got, err)
	}
	if got, err := PlainBlocks(s, strings.Replace(text, tClose, "", 1)); err != nil || len(got) != 1 || got[0].Closed {
		t.Errorf("a block that never closes: %+v, %v", got, err)
	}
}

func TestPlainField(t *testing.T) {
	for body, want := range map[string]string{
		"k: a # b": "a # b", "k:\ta ": "a", "k: a\nk: a": "a", "k: a\nk: b": "a!", "k: a\n  b": "a", " k: a": "", "kk: a": "",
	} {
		v, clash := PlainField(body, "k")
		if clash {
			v += "!"
		}
		if v != want {
			t.Errorf("%q: %q, want %q", body, v, want)
		}
	}
}

func TestPlainText(t *testing.T) {
	for raw, ok := range map[string]bool{"a\r\nb\n": true, "a\rb": false, "a\r": false, "a\xffb": false} {
		if text, err := PlainText([]byte(raw)); (err == nil) != ok || ok && text != "a\nb\n" {
			t.Errorf("%q: %q, %v", raw, text, err)
		}
	}
}
