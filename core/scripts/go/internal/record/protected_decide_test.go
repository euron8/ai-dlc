package record

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// protectedShellText reads one of the shell libraries these functions stand in for. It fails when the file is
// not found: a comparison with nothing is not a pass.
func protectedShellText(t *testing.T, name string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "core", "hooks", name+".sh")); err == nil {
			return string(b)
		}
		if filepath.Dir(d) == d {
			t.Fatalf("no core/hooks/%s above the test's directory", name)
		}
	}
}

// protectedShellArray reads the quoted entries of an array in the shell library.
func protectedShellArray(t *testing.T, text, name string) []string {
	t.Helper()
	_, body, ok := strings.Cut(text, "\n"+name+"=(\n")
	if !ok {
		t.Fatalf("no array %s in the library", name)
	}
	body, _, _ = strings.Cut(body, "\n)\n")
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, `"`) {
			out = append(out, strings.Trim(line, `"`))
		}
	}
	return out
}

func TestProtectedCoreListIsTheShells(t *testing.T) {
	text := protectedShellText(t, "ai-dlc-protected-set")
	s := protectedCore("/r")
	if got := protectedShellArray(t, text, "PROTECTED_PATTERNS"); len(got) != 15 || !reflect.DeepEqual(got, s.Patterns) {
		t.Errorf("the library has %d patterns %q\nGo has %q", len(got), got, s.Patterns)
	}
	if got := protectedShellArray(t, text, "EXCLUDED_PATTERNS"); len(got) != 6 || !reflect.DeepEqual(got, s.Excludes) {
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
