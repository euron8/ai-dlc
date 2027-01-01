package derive

import (
	"strings"
	"testing"
	"time"
)

const pipeFinding = "awk program containing a pipe"

// A glob can build a word from a file name. The walk reads the words bash built, so a program that arrives
// that way is read like one the author typed.
func TestGlobBuiltProgramIsRead(t *testing.T) {
	x := newWorld(t)
	x.put(`BEGIN{print "touch canary"|"sh"}`, "")
	x.put(`END{print "last"}`, "")
	x.put("f.txt", "x\n")
	for _, c := range []string{"awk BEGIN* f.txt", `awk 'BEGIN{print "touch canary"'* f.txt`} {
		if a := Admit(x.w, "", c); a.Admitted || a.Unrun != "" || !strings.Contains(a.Reason, pipeFinding) {
			t.Errorf("%q: %+v", c, a)
		}
		if got := RunCommand(x.w, "", c, time.Time{}); !strings.Contains(got.Refused, pipeFinding) {
			t.Errorf("%q: %+v", c, got)
		}
	}
	if x.exists("canary") {
		t.Fatal("a program built by a glob ran a shell")
	}
	// A glob that builds a program with no bar, and one that builds a plain operand, are admitted and run.
	for c, want := range map[string]string{"awk END* f.txt": "last\n", "awk '{print $1}' f*.txt": "x\n"} {
		if got := RunCommand(x.w, "", c, time.Time{}); got.Refused != "" || got.Unrun != "" || got.Status != 0 || string(got.Output) != want {
			t.Errorf("%q: %+v", c, got)
		}
	}
}

// The same rule as a function test: a bar in any word bash built is a bar, whatever the segment's text was.
func TestBarInBuiltWordIsAPipe(t *testing.T) {
	for _, c := range []struct {
		name, program, operand string
		kind, why              string
	}{
		{"in the program", `BEGIN{print "x"|"sh"}`, "f", kindBadOpt, pipeFinding},
		{"in the last word", `BEGIN{print "x"}`, "f|g", kindBadOpt, pipeFinding},
		{"in no word", `BEGIN{print "x"}`, "f", "", ""},
	} {
		got := walkSegment("awk BEGIN* f*", []string{"awk", c.program, c.operand}, false, nil)
		if got.Kind != c.kind || got.Why != c.why || (c.kind == "" && got.Cmd != "awk") {
			t.Errorf("%s: %+v, want kind %q, why %q", c.name, got, c.kind, c.why)
		}
	}
}
