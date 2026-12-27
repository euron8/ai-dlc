package update

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func selfupID(c string) string { return strings.Repeat(c, 40) }

func selfupSampleRecord() selfupRecord {
	return selfupRecord{
		Generated: "2026-12-26T18:00:00Z", Base: "v1", Theirs: "v2", Consumer: "/p", Dist: "/d",
		BaseSha: selfupID("a"), TheirsSha: selfupID("b"), SkillCommit: selfupID("c"), Verdict: SelfupOK,
		Rows:   []SelfupRow{{selfupRowCarry, "core/x", "edited"}, {selfupRowOK, "-", "go"}},
		Inputs: []selfupInput{{".githooks/pre-push", selfupID("1"), "core/git-hooks/pre-push"}, {"a b\u00a0c", selfupAbsent, "core/x"}},
	}
}

func TestSelfupRecordRoundTrip(t *testing.T) {
	want := selfupSampleRecord()
	text, err := selfupRecordText(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := selfupRecordParse(text)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Rows, want.Rows) || !reflect.DeepEqual(got.Inputs, want.Inputs) || got.Verdict != want.Verdict ||
		got.BaseSha != want.BaseSha || got.TheirsSha != want.TheirsSha || got.SkillCommit != want.SkillCommit {
		t.Errorf("read back\n%+v\nwant\n%+v", got, want)
	}
	for _, p := range []string{"a\tb", "a\nb", "a\rb", "a\x00b"} {
		bad := want
		bad.Inputs = []selfupInput{{p, selfupAbsent, "core/x"}}
		if _, err := selfupRecordText(bad); err == nil {
			t.Errorf("input %q was written", p)
		}
	}
}

// Each damage is one edit of a record that parses, so the edit is what is refused.
func TestSelfupRecordDamage(t *testing.T) {
	good, err := selfupRecordText(selfupSampleRecord())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, old, new string }{
		{"a NUL byte", "edited", "edi\x00ted"},
		{"a base that is no id", "# base-sha: " + selfupID("a"), "# base-sha: v1"},
		{"a base with a no-break space", "# base-sha: ", "# base-sha:\u00a0"},
		{"carriage returns", "\n", "\r\n"},
		{"one end only", "# theirs-sha: ", "# theirs: "},
		{"an end said twice", "# scope:", "# base-sha: " + selfupID("a") + "\n# scope:"},
		{"a skill commit that is no id", "# skill-commit: " + selfupID("c"), "# skill-commit: 1.2.3"},
		{"a verdict of another word", "# verdict: OK", "# verdict: ok"},
		{"no verdict", "# verdict: OK\n", ""},
		{"two verdicts", "# verdict: OK", "# verdict: OK\n# verdict: DEFER"},
		{"a verdict its rows do not say", selfupRowOK, selfupRowDefer},
		{"a row lost", selfupRowCarry + "\tcore/x\tedited\n", ""},
		{"a line that is no row", selfupRowCarry, "CARRY"},
		{"an input of two fields", "\tcore/git-hooks/pre-push", ""},
		{"an input with a short id", "\t" + selfupID("1"), "\t1111111"},
		{"an input not readable then", "\t" + selfupID("1"), "\tUNREADABLE"},
		{"an input with no path", "# input: .githooks/pre-push", "# input: "},
	} {
		bad := bytes.ReplaceAll(good, []byte(c.old), []byte(c.new))
		if bytes.Equal(bad, good) {
			t.Errorf("%s: the edit changed nothing", c.name)
		}
		if _, err := selfupRecordParse(bad); err == nil {
			t.Errorf("%s: read as a good record", c.name)
		}
	}
	if _, _, known, err := selfupRecordRange([]byte("# generated: x\n# verdict: OK\n")); known || err != nil {
		t.Errorf("a record from before the range lines: known %v, %v", known, err)
	}
}

func TestSelfupVerdict(t *testing.T) {
	for words, want := range map[string]string{
		"": SelfupUndecided, selfupRowCarry: SelfupUndecided, selfupRowOK: SelfupOK,
		selfupRowOK + " " + selfupRowCarry:                            SelfupOK,
		selfupRowOK + " " + selfupRowUndecided:                        SelfupUndecided,
		selfupRowUndecided + " " + selfupRowDefer + " " + selfupRowOK: SelfupDefer,
	} {
		var rows []SelfupRow
		for _, w := range strings.Split(words, " ") {
			rows = append(rows, SelfupRow{Word: w})
		}
		if got := selfupVerdict(rows); got != want {
			t.Errorf("%q: %s, want %s", words, got, want)
		}
	}
}

func TestSelfupInputJudge(t *testing.T) {
	b, m, th, x := selfupID("a"), selfupID("d"), selfupID("b"), selfupID("e")
	between := []string{b, m, th}
	for _, c := range []struct {
		name, digest string
		f            selfupFact
		want         string
	}{
		{"as recorded", b, selfupFact{true, b, b, th, "", between}, ""},
		{"written since, over base", b, selfupFact{true, th, b, th, "", between}, ""},
		{"written since, over a release between", m, selfupFact{true, th, b, th, "", between}, ""},
		{"written since, over an edit", x, selfupFact{true, th, b, th, "", between}, selfupInputMoved},
		{"edited since", b, selfupFact{true, x, b, th, "", between}, selfupInputMoved},
		{"an edit, untouched", x, selfupFact{true, x, b, th, "", between}, ""},
		{"gone since", b, selfupFact{false, "", b, th, "", between}, selfupInputMoved},
		{"a directory now", b, selfupFact{true, "", b, th, "", between}, selfupInputMoved},
		{"the gate ran after the write", th, selfupFact{true, th, b, th, "", between}, selfupPreWritten},
		{"an earlier self-update wrote it", th, selfupFact{true, th, b, th, th, between}, ""},
		{"the earlier self-update wrote another", th, selfupFact{true, th, b, th, m, between}, selfupPreWritten},
		{"a path the range does not change", th, selfupFact{true, th, th, th, "", []string{th}}, ""},
		{"absent, still", selfupAbsent, selfupFact{false, "", "", th, "", nil}, ""},
		{"absent, written since", selfupAbsent, selfupFact{true, th, "", th, "", nil}, ""},
		{"absent, made by another", selfupAbsent, selfupFact{true, x, "", th, "", nil}, selfupInputMoved},
		{"absent, a directory now, not shipped", selfupAbsent, selfupFact{true, "", "", "", "", nil}, selfupInputMoved},
	} {
		if got, _ := selfupInputJudge(selfupInput{"p", c.digest, "core/p"}, c.f); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	got := selfupInputsMissing([]selfupInput{{Path: "a"}, {Path: "c"}}, []string{"a", "b", "c", "d"})
	if !reflect.DeepEqual(got, []string{"b", "d"}) {
		t.Errorf("missing %v", got)
	}
}
