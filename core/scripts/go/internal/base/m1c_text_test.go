package base

import (
	"reflect"
	"strings"
	"testing"
)

// The bytes the Go library takes as space and the shell programs may not, and which of them [[:space:]] is
// under the C locale.
var m1cSpaces = []struct {
	s string
	c bool
}{
	{" ", true}, {"\t", true}, {"\r", true}, {"\v", true}, {"\f", true},
	{"\u0085", false}, {"\u00a0", false}, {"\u2003", false},
}

func TestM1cCoreEntriesSplitOnBlanksAlone(t *testing.T) {
	for _, w := range m1cSpaces {
		blank := w.s == " " || w.s == "\t"
		var opened, trimmed []string
		if blank {
			opened, trimmed = []string{"a"}, []string{"a", "b"}
		} else {
			trimmed = []string{"a" + w.s, "b"}
		}
		if got := coreEntries("core_manifest:" + w.s + "\n  - a\n"); !reflect.DeepEqual(got, opened) {
			t.Errorf("%q after the key: %q, want %q", w.s, got, opened)
		}
		if got := coreEntries("core_manifest:\n  - a" + w.s + "\n  - b\n"); !reflect.DeepEqual(got, trimmed) {
			t.Errorf("%q after an item: %q, want %q", w.s, got, trimmed)
		}
		var after []string
		if blank {
			after = []string{"b"}
		}
		if got := coreEntries("core_manifest:\n" + w.s + "\n  - b\n"); !reflect.DeepEqual(got, after) {
			t.Errorf("%q alone on a line: %q, want %q", w.s, got, after)
		}
	}
}

// A set and a ? are read letter by letter: no letter outside ASCII is an ASCII one, and a set of one letter
// holds that letter alone.
func TestM1cCoreMatchLetters(t *testing.T) {
	for _, c := range []struct {
		pat, s string
		want   bool
	}{
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"steps/[0-9]x", "steps/5x", true},
		{"steps/[0-9]x", "steps/ax", false},
		{"steps/[k]ick.md", "steps/kick.md", true},
		{"steps/[k]ick.md", "steps/Kick.md", false},
		{"a/\u017f.md", "a/s.md", false},
	} {
		if got := coreMatch(c.pat, c.s); got != c.want {
			t.Errorf("%q against %q: %v", c.pat, c.s, got)
		}
	}
}

// Where the locale would decide, a path that may be core is core.
func TestM1cCoreMatchOutsideASCII(t *testing.T) {
	for _, c := range []struct {
		pat, s string
		want   bool
	}{
		{"a?c", "a\u00e9c", true},
		{"a??c", "a\u00e9c", true},
		{"a?c", "ac", false},
		{"a?c", "a\u00e9d", false},
		{"a?c", "b\u00e9c", false},
		{"a?c", "a\u2003c", true},
		{"a[b]c", "a\u212ac", true},
		{"a[!b]c", "a\u212ac", true},
		{"a[\u00e9]c", "axc", true},
		{"a[\u00e9]c", "axd", false},
		{"a[b]c\u00e9", "abc\u00e9", true},
		{"a[b]c\u00e9", "axc\u00e9", false},
		{"*/[a-z]*.md", "\u00e9/b\u00e9.md", true},
		{"*/[a-z]*.md", "\u00e9/B.md", true},
		{"steps/[a-z]*.md", "steps/Kick.md", true},
		{"steps/[a-z]*.md", "steps/kick.md", true},
		{"steps/[a-z]*.md", "steps/1.md", false},
		{"steps/[!a-z]*.md", "steps/Kick.md", true},
		{"steps/[!a-z]*.md", "steps/kick.md", false},
		{"steps/[!a-z]*.md", "steps/1.md", true},
		{"steps/[0-9]x", "steps/5x", true},
		{"steps/[0-9]x", "steps/ax", false},
		{"steps/[k]ick.md", "steps/Kick.md", false},
		{`a\?[b]`, "a?\u00e9", true},
		{`a\?[b]`, "ax\u00e9", false},
		{`a?\`, "a\u00e9\\", true},
		{"a?[x", "a\u00e9[x", true},
		{"a?[x", "a\u00e9x", false},
		{"a/*.md", "a/\u00e9.md", true},
		{"a/\u017f.md", "a/s.md", false},
	} {
		if got := coreMatch(c.pat, c.s); got != c.want {
			t.Errorf("%q against %q: %v", c.pat, c.s, got)
		}
	}
}

func TestM1cArtifactSpaces(t *testing.T) {
	for _, w := range m1cSpaces {
		want := "p.txt"
		if !w.c {
			want = w.s + want + w.s
		}
		if got := artifactConsumerPath("consumer_artifact_paths_file:" + w.s + "p.txt" + w.s + "\n"); got != want {
			t.Errorf("%q around the path: %q, want %q", w.s, got, want)
		}

		// A line of white space alone leaves the block open, so the tab line after it is still judged.
		f := artifactFiles{
			Grammar:  ArtifactFile{Path: "g", State: ArtifactFileRead},
			Consumer: ArtifactFile{Path: "c", State: ArtifactFileRead, Text: "not-sprint-ids:\n  s9-1\n" + w.s + "\n\ts9-2\n"},
		}
		got, err := decideArtifactConsumerSyntax(f)
		if err != nil || (len(got) == 1) != w.c || len(got) > 1 {
			t.Errorf("%q alone on a line of the block: %q, %v", w.s, got, err)
		}
	}
	for id, want := range map[string]bool{
		"a-s9": true, "a": false, "a/b-s9": false, "a b-s9": false, "a\rb-s9": false, "a\vb-s9": false, "a\x01b-s9": false, "a\x7fb-s9": false,
		"a-\u017f9": false,
	} {
		if got := artifactCanMask(id); got != want {
			t.Errorf("%q can be a mask: %v", id, got)
		}
	}
	if got := artifactLower("A\u212a\u0130\u017fZ"); got != "a\u212a\u0130\u017fz" {
		t.Errorf("lowered to %q", got)
	}
}

// An id is refused for a character either reading refuses.
func TestM1cArtifactMaskOfEitherLocale(t *testing.T) {
	for id, want := range map[string]bool{
		"a\u0085b-s9": false, "a\u00a0b-s9": false, "a\u00adb-s9": false,
		"a\u2003b-s9": true, "a\u00e9b-s9": true,
	} {
		if got := artifactCanMask(id); got != want {
			t.Errorf("%q can be a mask: %v", id, got)
		}
	}
}

func TestM1cVersionAndHolderSpaces(t *testing.T) {
	for _, w := range m1cSpaces {
		want := "1.2.3"
		if !w.c {
			want = w.s + want + w.s
		}
		if got, ok := versionFrom(Distribution, w.s+"1.2.3"+w.s+"\n"); got != want || !ok {
			t.Errorf("VERSION with %q: %q %v, want %q", w.s, got, ok, want)
		}
		if got, ok := versionFrom(Installed, "x\nversion:"+w.s+"1.2.3"+w.s+"\n"); got != want || !ok {
			t.Errorf("a stamp with %q: %q %v, want %q", w.s, got, ok, want)
		}

		pid, started := holderFromFiles(w.s+"12"+w.s+"\n", w.s+"34"+w.s+"\n")
		if w.c && (pid != 12 || started != 34) || !w.c && (pid != 0 || started != 0) {
			t.Errorf("a lock with %q: %d %d", w.s, pid, started)
		}
		if pid, started = holderFromFiles("12\n", "34"+w.s); pid != 12 || (started == 34) != w.c {
			t.Errorf("a start with %q: %d %d", w.s, pid, started)
		}
	}
}

// No shell counterpart: an argument line is cut into words as awk cuts it.
func TestM1cPickReplacementSpaces(t *testing.T) {
	rows := []Replacement{{Form: "--a", Verb: "one"}, {Form: "", Verb: "none"}}
	for _, w := range m1cSpaces {
		want := "none"
		if w.s == " " || w.s == "\t" {
			want = "one"
		}
		if r, _, ok := PickReplacement(rows, "--a"+w.s+"x"); !ok || r.Verb != want {
			t.Errorf("--a%qx: %q %v, want %q", w.s, r.Verb, ok, want)
		}
		if _, whole, ok := PickReplacement(rows, w.s+"--a"+w.s); !ok || whole != w.c {
			t.Errorf("%q around the whole form: whole %v, %v", w.s, whole, ok)
		}
	}
	if got := strings.Join(splitWords("a\u00a0b\tc"), "|"); got != "a\u00a0b|c" {
		t.Errorf("words: %s", got)
	}
}
