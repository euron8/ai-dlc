package state

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/round"
)

// Must-not 34
func TestReviewVerdictsArgs(t *testing.T) {
	for _, c := range []struct {
		args  []string
		gate  string
		files []string
	}{
		{[]string{"a"}, "1", []string{"a"}},
		{[]string{"--gate", "2", "a", "b"}, "2", []string{"a", "b"}},
		{[]string{"--gate", "both", "a"}, "both", []string{"a"}},
		{[]string{"--gate", "1", "--gate", "2", "a"}, "2", []string{"a"}},
		{[]string{"--", "./-a", "b-c", "d/-e"}, "1", []string{"./-a", "b-c", "d/-e"}},
		{[]string{"--", "-a"}, "", nil}, {[]string{"a", "-b"}, "", nil}, {[]string{"a", "--gate"}, "", nil},
		{nil, "", nil}, {[]string{"--gate", "1"}, "", nil}, {[]string{"--gate"}, "", nil}, {[]string{"--"}, "", nil},
		{[]string{"--gate", "3", "a"}, "", nil}, {[]string{"--gate", "", "a"}, "", nil}, {[]string{"--gate=1", "a"}, "", nil},
		{[]string{"-x", "a"}, "", nil}, {[]string{"-"}, "", nil},
	} {
		gate, files, problem := reviewVerdictsArgs(c.args)
		if gate != c.gate || !reflect.DeepEqual(files, c.files) || (problem == "") != (c.files != nil) {
			t.Errorf("%q: %q %q %q", c.args, gate, files, problem)
		}
	}
}

// reviewVerdictsWorld is a project with the shipped files the verdict rules are read from.
func reviewVerdictsWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	k := &retroKit{t: t, w: w}
	for _, name := range []string{"skills/ai-dlc/steps/gate-validation", "team-roles/code-reviewer", "team-roles/qa"} {
		k.shipped("core/" + name + ".md")
	}
	return w, c
}

// Must-not 24, 27: which line is a verdict line, which value is read from it and what is refused; and the gate
// transition's reader gives every text the same answer.
func TestReviewVerdictsJudge(t *testing.T) {
	w, _ := reviewVerdictsWorld(t)
	w.Stdout = io.Discard
	rules := map[string][]reviewVerdictsRule{}
	for _, gate := range []string{"1", "2", "both"} {
		for _, g := range reviewVerdictsGates(gate) {
			r, err := round.MergeVerdictRulesOf(w, g[1])
			if err != nil {
				t.Fatal(err)
			}
			rules[gate] = append(rules[gate], reviewVerdictsRule{g[0], r})
		}
	}
	const (
		set  = "which is not one of"
		none = "Check 1 reads '<none>'"
		no   = "verdict pattern 0 time(s)"
		odd  = "a verdict line but for a character outside ASCII"
		text = "in text that is not valid UTF-8"
	)
	for _, c := range []struct{ text, gate, value, reason string }{
		{"Verdict: APPROVED\n", "1", "APPROVED", ""}, {"Verdict: PASS", "2", "PASS", ""}, {"DeCiSiOn: PASS\n", "2", "PASS", ""},
		{"**Verdict:** PASS\n", "2", "PASS", ""}, {"**Verdict**: **PASS**\n", "2", "PASS", ""}, {"- code-review verdict:PASS\n", "2", "PASS", ""},
		{"\v\tFinal Verdict\f: PASS\n", "2", "PASS", ""}, {"## Verdict\n\nPASS\n", "2", "PASS", ""}, {"## Verdict\n \t\n  ** PASS\nx\n", "2", "PASS", ""},
		{"Verdict: PASS, with notes\n", "2", "PASS", ""}, {"Verdict: PASS.\n", "2", "PASS", ""}, {"Verdict: PASS (x)\n", "2", "PASS", ""},
		{"Verdict: PASS)\n", "2", "PASS", ""}, {"Verdict: PASS\tx\n", "2", "PASS", ""},
		{"Verdict: APPROVED\nDecision: APPROVED.\n", "1", "APPROVED", ""}, {"Verdict: APPROVED \u2014 x\n", "1", "APPROVED", ""},
		{"Verdict: APPROVED\n\xff\n\u00a0\n", "1", "APPROVED", ""}, {"Verdict: APPROVED\nthe \u00a0verdict is out\n", "1", "APPROVED", ""},

		{"Verdict: NEEDS_REWORK\n", "2", "", "value 'NEEDS_REWORK' does not pass gate 2"},
		{"Verdict: BLOCKED\n", "1", "", "value 'BLOCKED' does not pass gate 1"},
		{"Verdict: APPROVED\n", "2", "", set}, {"Verdict: PASS\n", "1", "", set}, {"Verdict: PASS-pending-PVC x\n", "2", "", "'PASS-pending-PVC'"},
		{"Verdict: APPROVED\n", "both", "", set}, {"Verdict: PASS\n", "both", "", set}, {"Verdict: NEEDS_REWORK\n", "both", "", "does not pass gate 1"},
		{"Verdict: PASS;\n", "2", "", set}, {"Verdict: PASSed\n", "2", "", set}, {"Verdict: PASS\u00e9\n", "2", "", set}, {"Verdict: PASS\u00a0x\n", "2", "", set},
		{"Verdict: (PASS)\n", "2", "", set}, {"Verdict: pass\n", "2", "", set}, {"Verdict:: PASS\n", "2", "", set}, {"## Verdict\n\u00a0\nPASS\n", "2", "", set},
		{"## Verdict\r\n\r\nPASS\r\n", "2", "", set}, {"Verdict: PASS\r\n", "2", "", set},
		{"### Final Verdict:\nPASS\n", "2", "", none}, {"Verdict:\n", "2", "", none}, {"Verdict:\tPASS\n", "2", "", none}, {"## Verdict\n**\nPASS\n", "2", "", none},
		{"Verdict: PASS\nDecision: BLOCKED\n", "2", "", "2 different values (PASS BLOCKED)"}, {"## Verdict\nVerdict: PASS\n", "2", "", "2 different values"},
		{"Verdict: APPROVED\nVerdict:\n", "1", "", "2 different values"},
		{"", "2", "", no}, {"two words verdict: PASS\n", "2", "", no}, {"Verdicts: PASS\n", "2", "", no}, {"Verdict - PASS\n", "2", "", no},
		{"> Verdict: PASS\n", "2", "", no}, {"x1 verdict: PASS\n", "2", "", no}, {"_verdict: PASS\n", "2", "", no}, {"\u2014 Verdict: PASS\n", "2", "", no},
		{"\ufeffVerdict: PASS\n", "2", "", no}, {"Verdict\uff1a PASS\n", "2", "", no},
		{"Verdict: APPROVED\x00\n", "1", "", "holds a NUL byte"}, {"Verdict: APPROVED\n\x00\n", "1", "", "holds a NUL byte"},
		{"Verdict: APPROVED \xff\n", "1", "", text}, {"## Verdict\n\nAPPROVED \xff\n", "1", "", text},
		{"Verdict: APPROVED\n\u00a0Verdict: BLOCKED\n", "1", "", odd}, {"Verdict: APPROVED\n\u0085Verdict: BLOCKED\n", "1", "", odd},
		{"Verdict: APPROVED\nFinal\u2029Verdict: BLOCKED\n", "1", "", odd}, {"Verdict: APPROVED\nVerdict\u3000: BLOCKED\n", "1", "", odd},
		{"Verdict: APPROVED\n\u2009Verdict\n", "1", "", odd}, {"Verdict: APPROVED\nVerd\u0131ct: BLOCKED\n", "1", "", odd},
		{"Verdict: APPROVED\nVERD\u0130CT: BLOCKED\n", "1", "", odd}, {"Verdict: APPROVED\nDeci\u017fion: BLOCKED\n", "1", "", odd},
		{"Verdict: APPROVED\n\u212aey verdict: BLOCKED\n", "1", "", odd}, {"\u017f verdict: APPROVED\n", "1", "", odd},
	} {
		value, reason := reviewVerdictsJudge(rules[c.gate], []byte(c.text), "f.md")
		if value != c.value || (reason == "") != (c.reason == "") || !strings.Contains(reason, c.reason) {
			t.Errorf("%q at %s: %q %q", c.text, c.gate, value, reason)
		}
		if c.gate == "both" {
			continue
		}
		reviewSeatsWrite(t, w, map[string]string{"f.md": c.text})
		read := round.MergeReadVerdict(w, "f.md", reviewVerdictsGates(c.gate)[0][1])
		if passes := read.Exit == 0 && rules[c.gate][0].Passes(read.Values["verdict"]); passes != (reason == "") {
			t.Errorf("%q at %s: the gate transition's reader says %+v, this verb %q", c.text, c.gate, read, reason)
		}
	}
}

// Must-not 25, 26: by number, and the pass before the one read.
func TestReviewVerdictsPick(t *testing.T) {
	for _, c := range []struct {
		path     string
		names    []string
		read     string
		previous []string
	}{
		{"d/s.md", []string{"s.md"}, "d/s.md", nil},
		{"s.md", []string{"s-p2.md", "s.md"}, "./s-p2.md", []string{"s.md"}},
		{"d/s.md", []string{"s-p10.md", "s-p2.md", "s-p9.md", "s.md"}, "d/s-p10.md", []string{"d/s-p9.md"}},
		{"d/s-p9.md", []string{"s-p10.md", "s-p9.md"}, "d/s-p10.md", []string{"d/s-p9.md"}},
		{"d/s-p10.md", []string{"s-p10.md", "s-p9.md"}, "d/s-p10.md", []string{"d/s-p9.md"}},
		{"d/s-p3.md", []string{"s-p3.md", "s.md"}, "d/s-p3.md", nil},
		{"d/s-p2.md", []string{"s-p1.md", "s-p2.md", "s.md"}, "d/s-p2.md", []string{"d/s-p1.md", "d/s.md"}},
		{"d/s-p10.md", []string{"s-p09.md", "s-p10.md"}, "d/s-p10.md", []string{"d/s-p09.md"}},
		{"d/s.md", []string{"s-p008.md", "s-p7.md", "s.md"}, "d/s-p008.md", []string{"d/s-p7.md"}},
		{"d/s-p4.md", []string{"s-p04.md", "s-p4.md"}, "d/s-p4.md", nil},
		{"d/s-p0.md", []string{"s-p0.md", "s.md"}, "d/s-p0.md", nil},
		{"d/s-p1.md", []string{"s-p1.md", "s.md"}, "d/s-p1.md", nil},
		{"d/s.md", []string{"s-p9223372036854775807.md", "s.md"}, "d/s-p9223372036854775807.md", nil},
		{"d/s.md", []string{"s-p0009223372036854775807.md", "s.md"}, "d/s-p0009223372036854775807.md", nil},
		{"d/s.md", []string{"s-p\u0662.md", "s-p\u00b2.md", "s-p2\u00b2.md", "s-p\uff12.md", "s.md"}, "d/s.md", nil},
		{"d/s.md", []string{"s-p2.txt", "s-p2x.md", "s-px2.md", "s-p.md", "s1-p2.md", "s-q2.md", "s.md", "S-p2.md"}, "d/s.md", nil},
		{"/s.txt", []string{"s-p2.md", "s.txt", "s.txt-p2.md"}, "//s.txt-p2.md", []string{"/s.txt"}},
	} {
		read, previous, problem := reviewVerdictsPick(reviewVerdictsPasses(c.path, c.names))
		if problem != "" || read != c.read || !reflect.DeepEqual(previous, c.previous) {
			t.Errorf("%s among %q: %s %q", c.path, c.names, read, previous)
		}
	}
}

// Must-not 25, 27: with a pass number past the signed 64-bit range no pass is picked, and the file is named.
func TestReviewVerdictsPickTooLarge(t *testing.T) {
	for _, odd := range []string{"s-p9223372036854775808.md", "s-p0009223372036854775808.md", "s-p18446744073709551617.md"} {
		for path, names := range map[string][]string{"d/s.md": {"s-p2.md", odd, "s.md"}, "d/" + odd: {odd, "s.md"}} {
			if read, _, problem := reviewVerdictsPick(reviewVerdictsPasses(path, names)); read != "" || !strings.Contains(problem, "d/"+odd) {
				t.Errorf("%s among %q: %s %q", path, names, read, problem)
			}
		}
	}
}

// Must-not 25: the name is asked for byte for byte.
func TestReviewVerdictsUnclear(t *testing.T) {
	for path, want := range map[string]bool{
		"d/s-p010.md": true, "s-p08.md": true, "s-p00.md": true, "s-p01": true, "d-p01/s.md": false, "s-p01-p2.md": false,
		"s-p0.md": false, "s-p10.md": false, "s-p100.md": false, "s.md": false, "s-p01x.md": false, ".md": false,
		"s-p2-p.md": true, "s-p0-p.md": true, "s-p9x-p": true, "s-p2-p-p.md": true,
		"s-p.md": false, "s-p-p.md": false, "-p.md": false, "s-px-p.md": false, "d-p2/s-p.md": false, "s-p2-px.md": false,
	} {
		if got := reviewVerdictsUnclear(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestReviewVerdictsListed(t *testing.T) {
	names := []string{"a-p2.md", "a.md", "caf\u00e9.md"}
	for path, want := range map[string]bool{
		"a.md": true, "d/a.md": true, "d/caf\u00e9.md": true, "A.md": false, "d/a.MD": false, "d/cafe\u0301.md": false, "a": false, "d/": false,
	} {
		if got := reviewVerdictsListed(path, names); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

// Must-not 25, and the words a caller reads.
func TestReviewVerdictsReport(t *testing.T) {
	for _, c := range []struct{ file, read, value, reason, want string }{
		{"a.md", "a.md", "PASS", "", "PASS a.md PASS"},
		{"a.md", "./a-p2.md", "PASS", "", "PASS a.md -> ./a-p2.md PASS"},
		{"a.md", "a.md", "", "zero verdict lines", "FAIL a.md zero verdict lines"},
		{"a.md", "./a-p2.md", "", "why", "FAIL a.md -> ./a-p2.md why"},
		{"a.md", "a.md", "", "value '\x1b[31mBLOCKED' is not in the gate 1 set", `FAIL a.md "value '\x1b[31mBLOCKED' is not in the gate 1 set"`},
	} {
		if got := reviewVerdictsReport(c.file, c.read, c.value, c.reason); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	if reviewVerdictsFirstLine("one\ntwo\n", "x") != "one" || reviewVerdictsFirstLine("", "x") != "x" {
		t.Error("the first line printed, else the fallback")
	}
}

func TestReviewVerdictsUnlisted(t *testing.T) {
	for _, c := range []struct {
		path  string
		names []string
		want  string
	}{
		{"d/a-p2.md", []string{"a-p2.md", "A.md"}, "d/a.md"},
		{"d/a.md", []string{"a.md", "A-p2.md", "b-p2.md", "A-P03.MD"}, "d/a-p2.md d/a-p03.md"},
		{"a-p3.md", []string{"a-p3.md", "a.md", "a-p2.md"}, ""},
		{"a.md", []string{"a.md", "p2.txt", "md", "x.md"}, ""},
		{".md", []string{".md", "x-p2.md"}, "./.md.md ./.md-p2.md"},
	} {
		if got := strings.Join(reviewVerdictsUnlisted(c.path, c.names), " "); got != c.want {
			t.Errorf("%s of %q: %q, want %q", c.path, c.names, got, c.want)
		}
	}
}
