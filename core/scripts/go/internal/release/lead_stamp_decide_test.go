package release

import (
	"slices"
	"strings"
	"testing"
)

// What git printed of a commit is cut into the parents and the message, and an answer whose parents cannot be read is
// refused. The message is handed on as printed and is not judged by the cut.
func TestLeadSaidCut(t *testing.T) {
	t.Parallel()
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, c := range []struct {
		name, said string
		parents    []string
		message    string
	}{
		{"no parent", "\x00s\x00b\n", nil, "s\x00b\n"},
		{"one parent", a + "\x00s\x00b\n", []string{a}, "s\x00b\n"},
		{"two parents", a + " " + b + "\x00s\x00b\n", []string{a, b}, "s\x00b\n"},
	} {
		parents, message, err := leadSaidCut([]byte(c.said), "c")
		if err != nil || !slices.Equal(parents, c.parents) || string(message) != c.message {
			t.Errorf("%s: %q %q %v, want %q %q", c.name, parents, message, err, c.parents, c.message)
		}
	}
	for _, c := range []struct{ name, said string }{
		{"nothing", ""},
		{"a name and no NUL", a},
		{"a short name", a[1:] + "\x00s\x00b\n"},
		{"two spaces between names", a + "  " + b + "\x00s\x00b\n"},
		{"a trailing space", a + " \x00s\x00b\n"},
	} {
		parents, message, err := leadSaidCut([]byte(c.said), "c")
		if err == nil || !strings.Contains(err.Error(), "cannot be read from what git printed") || parents != nil || message != nil {
			t.Errorf("%s: %q %q %v, want a refusal", c.name, parents, message, err)
		}
	}
	_, message, err := leadSaidCut([]byte(a+"\x00\xff\x00b\n"), "c")
	if err != nil || string(message) != "\xff\x00b\n" {
		t.Errorf("a message that is not UTF-8: the cut answered %q %v", message, err)
	}
	if _, _, err := leadCommitWords(message, "c"); err == nil || !strings.Contains(err.Error(), "not UTF-8") {
		t.Errorf("a message that is not UTF-8: its words answered %v", err)
	}
}
