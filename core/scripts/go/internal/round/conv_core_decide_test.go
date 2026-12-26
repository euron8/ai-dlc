package round

import (
	"reflect"
	"testing"
)

func TestConvArgsParse(t *testing.T) {
	a, fault := convArgsParse([]string{"--series", "x/a-", "p1.md", "--transcript", "t", "--transcript-dir", "d", "--series", "y/b-", "p2.md"})
	want := convArgs{Series: "y/b-", Transcript: "t", TranscriptDir: "d", Files: []string{"p1.md", "p2.md"}}
	if fault != "" || !reflect.DeepEqual(a, want) {
		t.Fatalf("got %+v %q", a, fault)
	}
	for _, bad := range [][]string{{"--series"}, {"x", "--transcript"}, {"--transcript-dir"}, {"--cycle-state"}, {"--kind-check"}, {"--arms", "K"}, {"-h"}, {"-"}, {"x", ""}} {
		if _, fault := convArgsParse(bad); fault == "" {
			t.Errorf("%q is taken", bad)
		}
	}
	if a, fault := convArgsParse(nil); fault != "" || a.Series != "" || a.Files != nil {
		t.Errorf("no arguments: %+v %q", a, fault)
	}
}

func TestConvSeriesMember(t *testing.T) {
	cases := []struct {
		name, part string
		want       bool
	}{
		{"prd-adversarial-p1.md", "prd-adversarial-", true},
		{"prd-adversarial-pass2-verification.md", "prd-adversarial-", true},
		{"prd-adversarial-p1.md", "arch-", false},
		{"prd-adversarial-resolution-p1.md", "prd-adversarial-", false},
		{"prd-adversarial-repair-p1.md", "prd-adversarial-", false},
		{"prd-adversarial-repair-notes.md", "prd-adversarial-", false},
		{"prd-adversarial-repairs.md", "prd-adversarial-", true},
		{"prd-adversarial-p2-focus.md", "prd-adversarial-", false},
		{"prd-adversarial-p2-focus.txt", "prd-adversarial-", false},
		{"prd-adversarial-p2-focused.md", "prd-adversarial-", true},
		{"prd-adversarial-p1.md.bak", "prd-adversarial-", false},
		{"prd-adversarial-p1.MD", "prd-adversarial-", false},
		{".hidden-p1.md", "", false},
		{".hidden-p1.md", ".hid", true},
		{"plain-p1.md", "", true},
	}
	for _, c := range cases {
		if got := convSeriesMember(c.name, c.part); got != c.want {
			t.Errorf("%q in %q: %v", c.name, c.part, got)
		}
	}
	if d, n := convSeriesSplit("a/b/prd-"); d != "a/b/" || n != "prd-" {
		t.Errorf("split: %q %q", d, n)
	}
	if d, n := convSeriesSplit("prd-"); d != "" || n != "prd-" {
		t.Errorf("split: %q %q", d, n)
	}
	if d, n := convSeriesSplit("a/"); d != "a/" || n != "" {
		t.Errorf("split: %q %q", d, n)
	}
}

func TestConvOrder(t *testing.T) {
	o := convOrder([]string{"d/x-p10.md", "d/x-p2.md", "d/x-p1.md", "d/notes.md", "d/x-pass13-verification.md", "d/x-p9.md"})
	wantFiles := []string{"d/x-p1.md", "d/x-p2.md", "d/x-p9.md", "d/x-p10.md", "d/x-pass13-verification.md"}
	if !reflect.DeepEqual(o.Files, wantFiles) || !reflect.DeepEqual(o.Unorderable, []string{"d/notes.md"}) || o.Dupes != nil {
		t.Fatalf("got %+v", o)
	}
	if !reflect.DeepEqual(o.Keys, []string{"001", "002", "009", "010", "013"}) {
		t.Fatalf("keys %v", o.Keys)
	}
	d := convOrder([]string{"x-p3.md", "y-p2.md", "x-pass2.md", "z-p3.md", "x-p1000.md"})
	if !reflect.DeepEqual(d.Dupes, []string{"2", "3"}) || d.Files[len(d.Files)-1] != "x-p1000.md" || d.Files[0] != "x-pass2.md" {
		t.Fatalf("dupes: %+v", d)
	}
	if e := convOrder(nil); e.Files != nil || e.Dupes != nil || e.Unorderable != nil {
		t.Fatalf("empty: %+v", e)
	}
	if !convNumLess("9", "10") || convNumLess("010", "9") || convNumLess("7", "007") || !convNumAtLeast("002", 2) || convNumAtLeast("001", 2) || !convNumAtLeast("10", 2) || convNumAtLeast("000", 2) {
		t.Fatalf("number compares")
	}
}

func TestConvNormalizeVerdict(t *testing.T) {
	cases := map[string]string{
		"EXIT_CONDITION_MET":                 "EXIT_CONDITION_MET",
		"exit condition met":                 "EXIT_CONDITION_MET",
		" `Exit-Condition--NOT  met`. ":      "EXIT_CONDITION_NOT_MET",
		"DIVERGENT_HARD_BLOCK (prior scope)": "DIVERGENT_HARD_BLOCK_PRIOR_SCOPE",
		"":                                   "",
		"__":                                 "",
		"42":                                 "",
		"mét":                                "M_T",
		"EXIT\u00a0CONDITION\vMET":           "EXIT_CONDITION_MET",
	}
	for in, want := range cases {
		if got := convNormalizeVerdict(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestConvFirstToken(t *testing.T) {
	cases := map[string]string{
		"none. The sixth file":   "none",
		"none (Recommended)":     "none",
		"`LR-S1-1` (and more)":   "lr",
		"-":                      "",
		"  \t\vREVERT_REPAIR, x": "revert_repair",
		"Cut;scope":              "cut",
		"a\u2014b":               "a",
		"a\u2013b":               "a",
		"a\u2012b":               "a\u2012b", // another dash is a letter of the word
		"ÉCOLE x":                "École",    // only A to Z are lowered
		"word\u00a0more next":    "word\u00a0more",
		"":                       "",
		"   ":                    "",
		"PENDING\fthe next pass": "pending",
		"`a``b` c":               "ab",
	}
	for in, want := range cases {
		if got := convFirstToken(in, false); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestConvShaKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ABCdef0123", "ABCdef0123"},
		{"sha256:ABCdef zz 01", "a256ABCdef01"},
		{"", ""},
		{"s1-b=AB12 s1-a@cd34", "s1-a=cd34 s1-b=ab12"},
		{"s1-a=cd34\ts1-b=AB12", "s1-a=cd34 s1-b=ab12"},
		{"s1-a=cd34 s1-b=", "1acd341b"},                  // a pair with no sha: the hex digits alone
		{"=cd34", "cd34"},                                // no stem
		{"s1-a=xd34", "1ad34"},                           // the sha does not open with a hex digit
		{"face=cd34", "face=cd34"},                       // a stem's letters are not read as hex
		{"s1-a=cd34\vs1-b=ab12", "s1-a=cd34\vs1-b=ab12"}, // a vertical tab does not part two pairs
	}
	for _, c := range cases {
		if got := convShaKey(c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
	if convShaKey("b=02 a=01") != convShaKey("a@01  b@02") {
		t.Errorf("one list in two orders and separators is one key")
	}
	if convShaKey("a=01 b=02") == convShaKey("a=01 b=03") {
		t.Errorf("two lists are two keys")
	}
}

func convCoreBlock(lines ...string) []byte {
	s := "# pass\n<!-- " + mergeAdvBlockOpen + "\n"
	for _, l := range lines {
		s += l + "\n"
	}
	return []byte(s + mergeAdvBlockClose + " -->\nbody\n")
}

func TestConvHeaderRead(t *testing.T) {
	h := convHeaderRead(convCoreBlock(
		"findings_major_underived: 2 (of 5)",
		"findings_major_underived: 9",
		"findings_major_repair_introduced: 1",
		"shard_tool_use_ids: 01=toolu_x",
		"repair_share_measure: words 120/400",
		"findings_critical_paired: 007",
	))
	want := convHeader{Underived: "25", Repair: "1", HasRepair: true, Merged: true, Measure: "words", Paired: "7"}
	if h != want {
		t.Fatalf("got %+v", h)
	}
	// The nearest misses: lines outside the block, a key with no digits, a measure with no second word.
	out := []byte("findings_major_underived: 4\nshard_tool_use_ids: x\n" + string(convCoreBlock("findings_major_repair_introduced: none", "repair_share_measure:words", "findings_critical_paired: 0")) + "findings_major_underived: 3\n")
	h = convHeaderRead(out)
	want = convHeader{HasRepair: true, Paired: "0"}
	if h != want {
		t.Fatalf("misses: got %+v", h)
	}
}

func TestConvRecordField(t *testing.T) {
	rec := []byte("resolution: OUTSIDE\n<!-- " + convRecordOpen + "\nresolution:  \tCUT_SCOPE now\nresolution: second\nresolution_kind: x\n" + convRecordClose + " -->\nafter: late\n")
	if got := convRecordField(rec, "resolution"); got != "CUT_SCOPE now" {
		t.Errorf("resolution: %q", got)
	}
	if got := convRecordField(rec, "after"); got != "" {
		t.Errorf("after the block: %q", got)
	}
	if got := convRecordField(rec, "resolut"); got != "" {
		t.Errorf("a key that only opens a line's key: %q", got)
	}
	if got := convRecordField(convCoreBlock("resolution: x"), "resolution"); got != "" {
		t.Errorf("a pass's block is no record's: %q", got)
	}
}

func TestConvPathParts(t *testing.T) {
	if convStateDir("/r/out/planning-artifacts/s1/x-p1.md") != "/r/out" || convStateDir("/r/out/plans/x-p1.md") != "" || convStateDir("a/planning-artifacts/b/planning-artifacts/c.md") != "a" {
		t.Errorf("state dir")
	}
	if convStem("prd-adversarial-p3.md") != "prd" || convStem("a-adversarial-p1-adversarial-p2.md") != "a-adversarial-p1" || convStem("notes.md") != "notes.md" {
		t.Errorf("stem")
	}
	if convDir("a/b/c.md") != "a/b" || convDir("c.md") != "." || convDir("/c.md") != "/" || convBase("a/b/c.md") != "c.md" || convBase("c.md") != "c.md" {
		t.Errorf("dir and base")
	}
	if convItoa(0) != "0" || convItoa(1203) != "1203" || convAtoi("0012") != 12 || convAtoi("") != 0 || !convNumGreater(4, "3") || convNumGreater(3, "3") || convNumGreater(3, "0010") {
		t.Errorf("numbers")
	}
}
