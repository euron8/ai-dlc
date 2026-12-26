package record

import (
	"ai-dlc/internal/basetest"
	"reflect"
	"strings"
	"testing"
)

// The two lists are the shell library's, whose kept entries stand one on a line.
func TestProtectedCoreListIsTheShells(t *testing.T) {
	calls := basetest.Kept(t, 2).Calls(t, "{OUT}", OutputName)
	s := protectedCore("/r")
	if got := strings.Split(calls.Answer("PROTECTED_PATTERNS").Out, "\n"); len(got) != 15 || !reflect.DeepEqual(got, s.Patterns) {
		t.Errorf("the library has %d patterns %q\nGo has %q", len(got), got, s.Patterns)
	}
	if got := strings.Split(calls.Answer("EXCLUDED_PATTERNS").Out, "\n"); len(got) != 6 || !reflect.DeepEqual(got, s.Excludes) {
		t.Errorf("the library excludes %q\nGo excludes %q", got, s.Excludes)
	}
}

func TestProtectedGlob(t *testing.T) {
	for _, c := range protectedGlobCases {
		if got := protectedGlob(c.pattern, c.text); got != c.want {
			t.Errorf("%q against %q: got %v", c.pattern, c.text, got)
		}
	}
}

var protectedGlobCases = []struct {
	pattern, text string
	want          bool
}{
	{"a/*", "a/b/c", true}, // a star crosses a slash
	{"a/*", "a/", true},
	{"a/*", "a", false},
	{"*/x.md", "a/b/x.md", true},
	{"*/x.md", "x.md", false},
	{"*-history.md", "a/b-history.md", true},
	{"*-history.md", "a/b-history.mdx", false},
	{"a*b*c", "aXbYbZc", true},
	{"a*b*c", "aXbYbZ", false},
	{"a?c", "a/c", true},
	{"a?c", "ac", false},
	{"[ab]c", "bc", true},
	{"[ab]c", "cc", false},
	{"[!ab]c", "cc", true},
	{"[^ab]c", "ac", false},
	{"[a-c]x", "bx", true},
	{"[a-c]x", "dx", false},
	{"[]]x", "]x", true},
	{"[[:digit:]]x", "7x", true},
	{"[[:digit:]]x", "ax", false},
	{"[ab", "[ab", true}, // nothing closes it
	{"[ab", "a", false},
	{`a\*b`, "a*b", true},
	{`a\*b`, "aXb", false},
	{"", "", true},
	{"", "a", false},
	{"**", "", true},
}

func TestProtectedExtend(t *testing.T) {
	core := protectedCore("/r")
	good := protectedExtend(core, "f", []byte(`{"protected_paths":["notes/a.md","","one\ntwo"],"excluded_paths":["notes/old/*"],"other":1}`))
	if good.BadFile != "" || !reflect.DeepEqual(good.Patterns[15:], []string{"notes/a.md", "one", "two"}) || !reflect.DeepEqual(good.Excludes[6:], []string{"notes/old/*"}) {
		t.Errorf("%+v", good)
	}
	if len(core.Patterns) != 15 || len(core.Excludes) != 6 {
		t.Error("the core lists were changed")
	}
	for _, ok := range []string{`{}`, `{"protected_paths":null}`, `{"excluded_paths":false}`, `{"Protected_Paths":3}`} {
		if s := protectedExtend(core, "f", []byte(ok)); s.BadFile != "" || len(s.Patterns) != 15 {
			t.Errorf("%s: %+v", ok, s)
		}
	}
	for _, bad := range []string{"", "{", "null", "[]", `"x"`, `{} {}`, `{"protected_paths":"a"}`, `{"protected_paths":true}`,
		`{"protected_paths":[1]}`, `{"protected_paths":[null]}`, `{"protected_paths":["a"],"excluded_paths":{}}`} {
		s := protectedExtend(core, "f", []byte(bad))
		if s.BadFile != "f" {
			t.Errorf("%q is not named malformed", bad)
		}
		for _, p := range []string{"src/main.go", "a-history.md", "", "/elsewhere/x"} {
			if !s.Protected(p) || s.Excluded(p) {
				t.Errorf("%q: with a malformed file %q must be protected", bad, p)
			}
		}
	}
}
