package shard

import (
	"reflect"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The order of two names in a part, by the comparison the shell program writes, run by the same awk on names
// split from one line under each locale.
func TestPartOrderOfNumbersBesideAwk(t *testing.T) {
	cases := []struct {
		a, b  string
		after bool
	}{
		{"10", "9", true},
		{"9", "10", false},
		{"a10", "a9", false},
		{"0x10", "9", true},
		{"0x10", "9a", false},
		{"10\r", "9", true},
		{"10\r", "9\r", true},
		{"10\v", "9", false},
		{"10\f", "9", false},
		{"10\u0085", "9", false},
		{"10\u00a0", "9", false},
		{"10\u2003", "9", false},
		{"nan", "9", false},
		{"9", "nan", false},
		{"1e1", "9", true},
	}
	for _, c := range cases {
		if got := partDiffAfter(c.a, c.b); got != c.after {
			t.Errorf("partDiffAfter(%q, %q) = %v", c.a, c.b, got)
		}
	}
	w, _ := basetest.World(t)
	run := func(locale, prog, stdin string) int {
		out := w.Run(base.Cmd{Argv: []string{"awk", prog}, Stdin: []byte(stdin), Env: []string{"LC_ALL=" + locale}})
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		return out.Exit
	}
	if run("C", `{ split($0, a, "\t"); exit a[1] == 16 }`, "0x10\n") != 1 {
		t.Skip("this awk does not read 0x10 as a number; the order is compared with one that does")
	}
	for _, c := range cases {
		for _, l := range []string{"C", "en_US.UTF-8"} {
			if got := run(l, `{ split($0, a, "\t"); exit a[1] > a[2] }`, c.a+"\t"+c.b+"\n") == 1; got != c.after {
				t.Errorf("awk under %s: %q after %q is %v, the table says %v", l, c.a, c.b, got, c.after)
			}
		}
	}
}

// A cite list has no shell counterpart: the ASCII white space round an entry is dropped and nothing else is.
func TestCiteEntriesTrim(t *testing.T) {
	got := citeShowEntries([]string{" a.go:1 ,\tb.go:2\v\f\r\nc.go:3", "\u00a0d.go:4", "e.go:5\u0085", "\u2003,"})
	want := []string{"a.go:1", "b.go:2", "c.go:3", "\u00a0d.go:4", "e.go:5\u0085", "\u2003"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries %q, want %q", got, want)
	}
}

// The words nan and inf are read in either case of their ASCII letters and of no other letter.
func TestRunNumberWords(t *testing.T) {
	for s, want := range map[string]bool{"NaN": true, "-INF": true, "-Infinity": true, "-\u0130nf": false, "-\u0131nf": false, "-inf\u0130nity": false} {
		if _, ok := partRunNumberOf(s); ok != want {
			t.Errorf("partRunNumberOf(%q) reads a number: %v", s, ok)
		}
	}
}
