package shard

import (
	"reflect"
	"testing"
)

var citeTestTracked = []string{
	"core/scripts/look.py",
	"core/scripts/lib/util.py",
	"core/hooks/util.py",
	"core/hooks/guard.py",
	"notes/plan.md",
	"top.md",
}

// Must-not 1, 2, 3 and 7: each class beside its nearest neighbour.
func TestCiteResolveClass(t *testing.T) {
	cited := []string{
		"core/scripts/look.py", // a tracked file, exactly
		"core/scripts",         // a tracked directory
		"core/scripts/",        // the same with a trailing slash
		"scripts/look.py",      // one tracked file ends in it
		"scripts/lib",          // one tracked directory ends in it
		"util.py",              // two tracked files end in it
		"hooks/util.py",        // one, though the name alone is ambiguous
		"core/scripts/gone.py", // nothing
		"ooks/guard.py",        // ends in it by characters, not by components
		"local/untracked.py",   // on disk only
		"top.md",               // a tracked file at the root
		"look.py/",             // a file's name with a slash still finds the file by its components
	}
	onDisk := map[string]bool{"local/untracked.py": true}
	want := []citeResolveRow{
		{Cited: "core/scripts/look.py", Kind: "FOUND"},
		{Cited: "core/scripts", Kind: "FOUND"},
		{Cited: "core/scripts/", Kind: "FOUND"},
		{Cited: "scripts/look.py", Kind: "SUFFIX", Target: "core/scripts/look.py"},
		{Cited: "scripts/lib", Kind: "SUFFIX", Target: "core/scripts/lib"},
		{Cited: "util.py", Kind: "AMBIGUOUS", Count: 2},
		{Cited: "hooks/util.py", Kind: "SUFFIX", Target: "core/hooks/util.py"},
		{Cited: "core/scripts/gone.py", Kind: "ABSENT"},
		{Cited: "ooks/guard.py", Kind: "ABSENT"},
		{Cited: "local/untracked.py", Kind: "FOUND"},
		{Cited: "top.md", Kind: "FOUND"},
		{Cited: "look.py/", Kind: "SUFFIX", Target: "core/scripts/look.py"},
	}
	got := citeResolveClass(cited, citeTestTracked, onDisk)
	if !reflect.DeepEqual(got, want) {
		for i := range want {
			if i >= len(got) || got[i] != want[i] {
				t.Errorf("row %d: got %+v, want %+v", i, got[i], want[i])
			}
		}
	}
	// a path listed twice (an unmerged file) is one path: a suffix cite of it stays SUFFIX
	twice := citeResolveClass([]string{"scripts/look.py"}, append([]string{"core/scripts/look.py"}, citeTestTracked...), nil)
	if twice[0].Kind != "SUFFIX" {
		t.Errorf("a path listed twice: %+v", twice[0])
	}
}

// Must-not 7 and 10: the header's counts are the lines' counts, the lines are the paths that did not resolve as
// cited, each once, in order of first citation, and the words are the ones role prose acts on.
func TestCiteResolveText(t *testing.T) {
	texts := [][]byte{
		[]byte("`util.py` then `core/scripts/gone.py`, `core/scripts/look.py`\nand `scripts/look.py`\n"),
		[]byte("again `core/scripts/gone.py` (not adjacent to its first) and bare gone/b.py:3 and `fetch`\n"),
	}
	cited := citeResolvePaths(texts)
	wantCited := []string{"util.py", "core/scripts/gone.py", "core/scripts/look.py", "scripts/look.py"}
	if !reflect.DeepEqual(cited, wantCited) {
		t.Fatalf("cited paths: got %q, want %q", cited, wantCited)
	}
	got := citeResolveText(len(texts), citeResolveClass(cited, citeTestTracked, nil))
	want := "cited-paths: 2 subject file(s), 4 cited, 1 found, 1 resolved by suffix, 1 ambiguous, 1 absent\n" +
		"AMBIGUOUS util.py 2\n" +
		"ABSENT core/scripts/gone.py\n" +
		"SUFFIX scripts/look.py core/scripts/look.py\n"
	if got != want {
		t.Errorf("block:\n got %q\nwant %q", got, want)
	}
	// nothing cited: the header alone, never an empty block (must-not 6)
	if got := citeResolveText(1, citeResolveClass(nil, citeTestTracked, nil)); got !=
		"cited-paths: 1 subject file(s), 0 cited, 0 found, 0 resolved by suffix, 0 ambiguous, 0 absent\n" {
		t.Errorf("nothing cited: %q", got)
	}
}

func TestCiteResolveTracked(t *testing.T) {
	got := citeResolveTracked([]byte("a/b.py\x00name with\nnewline.md\x00c\x00"))
	if want := []string{"a/b.py", "name with\nnewline.md", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := citeResolveTracked(nil); got != nil {
		t.Errorf("an empty listing gave %q", got)
	}
}
