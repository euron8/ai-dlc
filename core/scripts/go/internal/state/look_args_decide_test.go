package state

import (
	"slices"
	"testing"
)

func TestLookArgsRead(t *testing.T) {
	flags := map[string]int{"--dir": lookFlagValue, "--no-plan": lookFlagOnly, "--cite": lookFlagMany}
	a, ok := lookArgsRead([]string{"x", "--cite", "a", "--dir", "-d", "--no-plan", "--cite", "b", "", "--", "--dir", "--"}, flags)
	if !ok || !slices.Equal(a.Words, []string{"x", "", "--dir", "--"}) || a.Value["--dir"] != "-d" || !a.has("--no-plan") ||
		!slices.Equal(a.Many["--cite"], []string{"a", "b"}) {
		t.Errorf("%v %v", a, ok)
	}
	for _, args := range [][]string{{"--dir"}, {"--dir", ""}, {"--dir", "a", "--dir", "a"}, {"--no-plan", "--no-plan"}, {"--other"},
		{"-h"}, {"-"}, {"--cite", ""}, {"--cite"}, {"--dir=a"}} {
		if a, ok := lookArgsRead(args, flags); ok {
			t.Errorf("%q was read: %v", args, a)
		}
	}
}

func TestLookPlainName(t *testing.T) {
	for s, want := range map[string]bool{"a": true, "a.b": true, "..a": true, "a b": true, "": false, ".": false, "..": false, "a/b": false,
		"/": false, "a\n": false, "a\x00": false} {
		if got := lookPlainName(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}
