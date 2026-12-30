package prov

import (
	"errors"
	"strings"
	"testing"
)

// twiceCases is a block's edit and the key that then has two values, "" for none.
var twiceCases = []struct {
	name, old, text, key string
}{
	{"a verdict", "verdict: EXIT_CONDITION_MET", "verdict: EXIT_CONDITION_NOT_MET\nverdict: EXIT_CONDITION_MET", "verdict"},
	{"not beside the first", "findings_minor: ", "findings_critical: 7\nfindings_minor: ", "findings_critical"},
	{"a value after an empty one", "mode: ", "mode:\nmode: ", "mode"},
	{"an optional field", "mode: ", "artifact: a.md\nartifact: b.md\nmode: ", "artifact"},
	{"the merge's shard ids", "mode: ", shardIDs + ": 1=a\n" + shardIDs + ": 1=b\nmode: ", shardIDs},
	{"the third line differs", "mode: ", "artifact: a.md\nartifact: a.md\nartifact: b.md\nmode: ", "artifact"},
	{"a continuation differs", "mode: ", "artifact: a.md\n  and b\nartifact: a.md\nmode: ", "artifact"},
	{"the same value twice", "mode: ", "artifact: a.md\nartifact: a.md\nmode: ", ""},
	{"two comments", "mode: ", "artifact: a.md # one\nartifact: a.md   # two\nmode: ", ""},
	{"a required value, a comment on one", "mode: ", "lead_role: steps/x.md # again\nmode: ", ""},
	{"an optional value, a comment on one", "mode: ", "artifact: a.md\nartifact: a.md # again\nmode: ", ""},
	{"a note", "mode: ", "note: one\nnote: two\nmode: ", ""},
}

func twiceEdit(t *testing.T, block, old, text string) string {
	t.Helper()
	if strings.Count(block, "\n"+old) != 1 {
		t.Fatalf("%q does not stand once in the block", old)
	}
	return strings.Replace(block, "\n"+old, "\n"+text, 1)
}

// A key given twice with two values is refused by the check and by the stamp; the same value twice, and a key that is
// no field, are not.
func TestTwice(t *testing.T) {
	s := tSchema(t, nil)
	for _, c := range twiceCases {
		block := twiceEdit(t, native().block(), c.old, c.text)
		say := "`" + c.key + "` is given twice with different values"
		a := judge(t, s, doc(block), nil)
		if got := strings.Contains(texts(a), say); c.key != "" && (a.Exit != 1 || !got || !strings.Contains(texts(a), "Give the key once")) {
			t.Errorf("%s: the check: exit %d, %s", c.name, a.Exit, texts(a))
		}
		if c.key != "" {
			refused(t, c.name, s, DefaultProfile, passOf(block), "", 1, say)
			continue
		}
		wantPass(t, c.name, a)
		plan(t, s, DefaultProfile, passOf(block), "")
	}
	// A one-shot review has no next pass, so its refusal names what can be done.
	one := twiceEdit(t, oneShot().block(), "mode: ", "findings_major: 7\nmode: ")
	refused(t, "a one-shot", s, "bug-story-provenance", passOf(one), "", 1, "Have the reviewer give the key once")
	refused(t, "a pass of a series", s, DefaultProfile, passOf(twiceEdit(t, native().block(), "mode: ", "findings_major: 7\nmode: ")), "", 1, "Write the next pass")
	plan(t, s, "bug-story-provenance", passOf(twiceEdit(t, oneShot().block(), "mode: ", "artifact: "+tStory+"\nmode: ")), "")
	// The check judges every block; the stamp takes none of two that differ.
	bad := twiceEdit(t, native().block(), "mode: ", "artifact: a.md\nartifact: b.md\nmode: ")
	wantRules(t, "the first of two blocks", judge(t, s, doc(bad, native().block()), nil), RuleField)
	refused(t, "a key the last of two blocks lacks", s, DefaultProfile, passOf(bad, native().block()), "", 1, "differ in `artifact`")
}

// A reader of lines asks for the schema only when a key has two values in one block, and hands its error on.
func TestClashesIn(t *testing.T) {
	s := tSchema(t, nil)
	asked := 0
	give := func() (Schema, error) { asked++; return s, nil }
	lines := func(blocks ...string) []string { return strings.Split(passOf(blocks...), "\n") }
	good := native().block()
	two := twiceEdit(t, good, "mode: ", "artifact: a.md\nartifact: b.md\nmode: ")
	other := native().with("verdict", "EXIT_CONDITION_NOT_MET").block()
	for _, c := range []struct {
		name        string
		lines       []string
		want, asked int
	}{
		{"none", lines(good), 0, 0},
		{"two blocks that differ", lines(good, other), 0, 0},
		{"a note", lines(twiceEdit(t, good, "mode: ", "note: 1\nnote: 2\nmode: ")), 0, 1},
		{"in the second block", lines(good, two), 1, 1},
		{"a block that is not closed", strings.Split(strings.Split(two, tClose)[0], "\n"), 1, 1},
		{"outside a block", append(lines(good), "artifact: a.md", "artifact: b.md"), 0, 0},
	} {
		asked = 0
		got, err := ClashesIn(c.lines, give)
		if err != nil || len(got) != c.want || asked != c.asked {
			t.Errorf("%s: %v %v, the schema asked for %d times", c.name, got, err, asked)
		}
	}
	gone := errors.New("no schema")
	if got, err := ClashesIn(lines(two), func() (Schema, error) { return Schema{}, gone }); !errors.Is(err, gone) || got != nil {
		t.Errorf("without a schema: %v %v", got, err)
	}
}

// The blocks of one file are held against each other. A reader of lines asks for the schema only when two of them are
// not the same text, and hands its error on.
func TestDiffering(t *testing.T) {
	s := tSchema(t, nil)
	asked := 0
	give := func() (Schema, error) { asked++; return s, nil }
	good, not := native().block(), native().with("verdict", "CONTINUE").block()
	mention := "The block opens with " + tMarker + ", as ever."
	with := func(text string) string { return twiceEdit(t, good, "mode: ", text+"\nmode: ") }
	crlf := func(block string) string { return strings.ReplaceAll(block, "\n", "\r\n") }
	for _, c := range []struct {
		name, text, want string
		asked            int
		strict           bool // the whole blocks give the same answer
	}{
		{"one block", passOf(good), "", 0, true},
		{"two that differ", passOf(good, not), "verdict", 1, true},
		{"the third alone differs", passOf(good, good, not), "verdict", 1, true},
		{"the second lacks a key", passOf(good, native().without("findings_major").block()), "findings_major", 1, true},
		{"the first lacks a key", passOf(good, with("artifact: a.md")), "artifact", 1, true},
		{"a key with no value, and none", passOf(good, with("artifact:")), "artifact", 1, true},
		{"two keys, in the order they stand", passOf(good, native().with("findings_minor", "2").with("mode", "solo").block()), "mode,findings_minor", 1, true},
		{"the merge's shard ids", passOf(with(shardIDs+": 1=a"), with(shardIDs+": 1=b")), shardIDs, 1, true},
		{"alike", passOf(good, good), "", 0, true},
		{"the second of three has a key more", passOf(good, with("artifact: a.md # one"), good), "artifact", 1, true},
		{"a comment alone", passOf(with("artifact: a.md"), with("artifact: a.md # again")), "", 1, true},
		{"a comment for a required value", passOf(native().with("lead_role", "# a").block(), native().with("lead_role", "# b").block()), "", 1, true},
		{"a comment that goes on", passOf(native().with("lead_role", "# a\n  b").block(), native().with("lead_role", "# a b").block()), "lead_role", 1, true},
		{"CRLF beside LF", passOf(crlf(good), good), "", 0, true},
		{"CRLF beside LF, and a note", passOf(crlf(with("note: x")), good), "", 1, true},
		{"a note", passOf(good, with("note: x")), "", 1, true},
		{"the later value of a key given twice", passOf(with("artifact: a.md\nartifact: b.md"), with("artifact: a.md\nartifact: c.md")), "artifact", 1, true},
		{"a key given twice, and once", passOf(with("artifact: a.md\nartifact: b.md"), with("artifact: a.md")), "artifact", 1, true},
		{"the same value twice, and once", passOf(with("artifact: a.md\nartifact: a.md"), with("artifact: a.md")), "", 1, true},
		{"a mention above", mention + "\nIts lines follow.\n" + passOf(good), "", 0, true},
		{"a mention below", passOf(good) + mention + "\nIts lines stand above.\n", "", 0, true},
		{"a mention below, a note under it", passOf(good) + mention + "\nnote: x\n", "", 1, true},
		{"a mention below, a key under it", passOf(good) + mention + "\nverdict: CONTINUE\n", "skill,invoked_at,tool_use_id,mode,lead_role,findings_critical,findings_major,findings_minor,verdict", 1, false},
		{"a key below the block", passOf(good) + "verdict: CONTINUE\n", "", 0, true},
		{"no block", "text\n", "", 0, true},
	} {
		asked = 0
		got, err := DifferingIn(strings.Split(c.text, "\n"), give)
		if err != nil || strings.Join(got, ",") != c.want || asked != c.asked {
			t.Errorf("%s: %v %v, want %q; the schema asked for %d times", c.name, got, err, c.want, asked)
		}
		whole := ""
		if c.strict {
			whole = c.want
		}
		text, _ := Text([]byte(c.text)) // as the stamp reads a file; the lines above keep their CR
		if got := strings.Join(Differing(s, Blocks(s, text)), ","); got != whole {
			t.Errorf("%s: the whole blocks: %q, want %q", c.name, got, whole)
		}
	}
	gone := errors.New("no schema")
	if got, err := DifferingIn(strings.Split(passOf(good, not), "\n"), func() (Schema, error) { return Schema{}, gone }); !errors.Is(err, gone) || got != nil {
		t.Errorf("without a schema: %v %v", got, err)
	}
}
