package prov

import (
	"reflect"
	"strings"
	"testing"
)

// Each line's place, one letter a line: . outside, O opening, i inside, C closing.
func TestScan(t *testing.T) {
	both := "<!-- " + tMarker + " " + tClose
	for _, c := range []struct {
		name      string
		lines     []string
		want      string
		closeWins string // the answer with CloseWins, "" for the same
	}{
		{"one block", []string{"a", tOpen, "k: v", tClose, "a"}, ".OiC.", ""},
		{"two blocks", []string{tOpen, "k: v", tClose, "a", tOpen, "k: v", tClose}, "OiC.OiC", ""},
		{"never closed", []string{"a", tOpen, "k: v", ""}, ".Oii", ""},
		{"a closing alone", []string{"a", tClose, "a"}, ".C.", ""},
		{"an opening inside a block", []string{tOpen, "k: v", tOpen, "k: v", tClose}, "OiOiC", ""},
		{"words in the middle of a line", []string{"x " + tMarker + "y", "k", "x " + tWord + "_ENDy", "k"}, "OiC.", ""},
		{"another version", []string{"<!-- " + tWord + " v2", "k"}, "..", ""},
		{"other letters", []string{strings.ToLower(tOpen), "k"}, "..", ""},
		{"a carriage return and bytes of no character", []string{tOpen + "\r", "\xff", tClose + "\r", "\xff"}, "OiC.", ""},
		{"both words on one line", []string{both, "k", tClose, "k"}, "OiC.", "C.C."},
		{"both words on one line of a block", []string{tOpen, both, "k"}, "OOi", "OC."},
	} {
		for _, wins := range []bool{false, true} {
			want := c.want
			if wins && c.closeWins != "" {
				want = c.closeWins
			}
			s, got := BlockScan(), ""
			s.CloseWins = wins
			for _, l := range c.lines {
				got += string(".OiC"[s.Next(l)])
			}
			if got != want {
				t.Errorf("%s, CloseWins %v: %s, want %s", c.name, wins, got, want)
			}
		}
	}
}

// A key's value on every line that gives it, read as Fields reads one, past a line that is no field.
func TestFieldAll(t *testing.T) {
	s := tSchema(t, nil)
	body := "ids: a=A   # who\nmode: subagent\nids: b=B\n  c=C # and\n# ids: d=D\nno field\n  ids: e=E\nids:\nidsx: f=F\nids: g=G"
	if got, want := FieldAll(s, body, "ids"), []string{"a=A", "b=B c=C", "", "g=G"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, bad, ok := Fields(s, body); ok || bad != "no field" {
		t.Errorf("Fields: %q %v, want the first line that is no field", bad, ok)
	}
	if got := FieldAll(s, body, "none"); got != nil {
		t.Errorf("a key no line gives: %q", got)
	}
}
