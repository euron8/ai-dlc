package round

import (
	"reflect"
	"testing"
)

func TestWaitMarkLogicalKeepsTheSpellingAndRefusesAStepUp(t *testing.T) {
	for _, c := range []struct {
		cwd, file, want string
		ok              bool
	}{
		{"/r", "a/b.md", "/r/a/b.md", true},
		{"/r", "/x/b.md", "/x/b.md", true},
		{"/r", "./a//b.md", "/r/a/b.md", true},
		{"/r", "a/./b.md", "/r/a/b.md", true},
		{"/r/", "a/b.md", "/r/a/b.md", true},
		{"/r", "a/../b.md", "", false},
		{"/r", "../b.md", "", false},
		{"/r/..", "b.md", "", false},
		{"/r", "a/..b.md", "/r/a/..b.md", true},
		{"/r", "a/.../b.md", "/r/a/.../b.md", true},
	} {
		got, ok := waitMarkLogical(c.cwd, c.file)
		if got != c.want || ok != c.ok {
			t.Errorf("waitMarkLogical(%q, %q) = %q, %v; want %q, %v", c.cwd, c.file, got, ok, c.want, c.ok)
		}
	}
}

func TestWaitMarkStateIsTheTextBeforeTheFirstPlanningDirectory(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"/r/out/planning-artifacts/s1/x.md", "/r/out"},
		{"/r/out/planning-artifacts/s1/planning-artifacts/x.md", "/r/out"},
		{"/r/out/planning-artifacts", ""},
		{"/r/out/Planning-artifacts/x.md", ""},
		{"/r/out/xplanning-artifacts/x.md", ""},
		{"/planning-artifacts/x.md", ""},
	} {
		if got := waitMarkState(c.path); got != c.want {
			t.Errorf("waitMarkState(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestWaitMarkShardFileIsAFileInADirectoryOfASprintsShards(t *testing.T) {
	for _, c := range []struct {
		path string
		want bool
	}{
		{"/r/o/planning-artifacts/s1/shards/adv/a.md", true},
		{"/r/o/planning-artifacts/s12/x/shards/adv/a.md", true},
		{"/r/o/planning-artifacts/s1/shards/adv/.md", false},
		{"/r/o/planning-artifacts/s1/shards/adv/a.MD", false},
		{"/r/o/planning-artifacts/s1/shards/adv/a.txt", false},
		{"/r/o/planning-artifacts/s1/shards/a.md", false},
		{"/r/o/planning-artifacts/s1/shards/adv/deep/a.md", false},
		{"/r/o/planning-artifacts/sx/shards/adv/a.md", false},
		{"/r/o/planning-artifacts/s١/shards/adv/a.md", false},
		{"/r/o/planning-artifacts/s1/Shards/adv/a.md", false},
	} {
		if got := waitMarkShardFile(c.path); got != c.want {
			t.Errorf("waitMarkShardFile(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestWaitMarkStatesReplayReadsTheDerivationsLine(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"derivations: not replayed\n", true},
		{"  - derivations: not replayed\n", true},
		{"- **derivations**: Not Replayed\n", true},
		{"\t-\t`derivations`: NOT REPLAYED\r\n", true},
		{"derivations: replayed 3\n", true},
		{"derivations: replayed `3`\n", true},
		{"derivations:not replayed\n", true},
		{"x\n\nderivations: not replayed", true},
		{"derivations: replayed\n", false},
		{"derivations: replayed n\n", false},
		{"derivations: replayed ٣\n", false},
		{"derivations: deferred to the join (section/subject shard)\n", false},
		{"Derivations: not replayed\n", false},
		{"DERIVATIONS: not replayed\n", false},
		{"derivations : not replayed\n", false},
		{"> derivations: not replayed\n", false},
		{"the derivations: not replayed\n", false},
		{"\u00a0derivations: not replayed\n", false},
		{"derivations: not\u00a0replayed\n", false},
		{"derivations: not  replayed\n", false},
		{"derivations: none\nnot replayed\n", false},
		{"", false},
	} {
		if got := waitMarkStatesReplay([]byte(c.text)); got != c.want {
			t.Errorf("waitMarkStatesReplay(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestWaitMarkReplayedRewritesOnlyTheNamedLines(t *testing.T) {
	in := "a\n  - derivations: not replayed\r\n\t-- **derivations**: not replayed\nderivations: not replayed"
	got := string(waitMarkReplayed([]byte(in), []int{2, 4}, 7))
	want := "a\n  - derivations: replayed 7\n\t-- **derivations**: not replayed\nderivations: replayed 7\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if got := string(waitMarkReplayed([]byte("x\n"), []int{5}, 1)); got != "x\n" {
		t.Errorf("a line number past the end changed the text: %q", got)
	}
}

func TestWaitMarkSegmentsSplitsAfterTheLastClosingLineOutsideAFence(t *testing.T) {
	for _, c := range []struct{ name, body, head, own string }{
		{"no closing line", "a\nb\n", "", "a\nb\n"},
		{"one repair line", "a\nrepair-complete: serial 1 sha=0\nb\n", "a\nrepair-complete: serial 1 sha=0\n", "b\n"},
		{"a seat line counts", "a\nseat-complete: x y z\nb\n", "a\nseat-complete: x y z\n", "b\n"},
		{"the last of two", "repair-complete: 1\na\nseat-complete: 2\nb\n", "repair-complete: 1\na\nseat-complete: 2\n", "b\n"},
		{"an indented line is not one", "a\n repair-complete: serial 1\nb\n", "", "a\n repair-complete: serial 1\nb\n"},
		{"a capital is not one", "a\nRepair-complete: serial 1\nb\n", "", "a\nRepair-complete: serial 1\nb\n"},
		{"one inside a fence is not one", "a\n```\nrepair-complete: serial 1\n```\nb\n", "", "a\n```\nrepair-complete: serial 1\n```\nb\n"},
		{"one after a closed fence is", "```\nx\n```\nrepair-complete: 1\nb\n", "```\nx\n```\nrepair-complete: 1\n", "b\n"},
		{"a tilde fence", "~~~\nrepair-complete: 1\n~~~\nb\n", "", "~~~\nrepair-complete: 1\n~~~\nb\n"},
		{"a shorter run does not close", "````\n```\nrepair-complete: 1\n````\n", "", "````\n```\nrepair-complete: 1\n````\n"},
		{"backticks after the run open no fence", "``` a `b`\nrepair-complete: 1\nb\n", "``` a `b`\nrepair-complete: 1\n", "b\n"},
		{"text after the closing run keeps it open", "```\n``` x\nrepair-complete: 1\n", "", "```\n``` x\nrepair-complete: 1\n"},
		{"a carriage return after the closing run closes", "```\n```\r\nrepair-complete: 1\nb\n", "```\n```\r\nrepair-complete: 1\n", "b\n"},
		{"two backticks open nothing", "``\nrepair-complete: 1\nb\n", "``\nrepair-complete: 1\n", "b\n"},
		{"the closing line last", "a\nrepair-complete: 1\n", "a\nrepair-complete: 1\n", ""},
	} {
		head, own := waitMarkSegments([]byte(c.body))
		if string(head) != c.head || string(own) != c.own {
			t.Errorf("%s: head %q, own %q; want %q, %q", c.name, head, own, c.head, c.own)
		}
	}
}

func TestWaitMarkOwnRecordIsARoundsOwnRepairRecord(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"x-party-repair.md", true},
		{"x-party-repair-p1.md", true},
		{"x-party-repair-p12", true},
		{"x-party-repair-p.md", false},
		{"x-party-repair-p1-answer-1.md", false},
		{"x-party-repair-p1-correction.md", false},
		{"x-party-repair-p١.md", false},
		{"x-party-repair-P1.md", false},
		{"x-party-fanin.md", false},
		{"x-repair-p1-repair.md", true},
	} {
		if got := waitMarkOwnRecord(c.name); got != c.want {
			t.Errorf("waitMarkOwnRecord(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWaitMarkParseReadsTheTwoForms(t *testing.T) {
	m, why := waitMarkParse([]string{"f.md", "s1", "dev", "1", "of", "3", "findings=04"})
	want := waitMarkWords{File: "f.md", Fields: "s1 dev 1 of 3", Tail: "findings=04", Findings: 4, Token: WaitSeatToken}
	if why != "" || !reflect.DeepEqual(m, want) {
		t.Errorf("a seat's mark: %+v, %q", m, why)
	}
	m, why = waitMarkParse([]string{WaitMarkRepairFlag, "f.md", "2"})
	want = waitMarkWords{Repair: true, File: "f.md", Fields: "2", Token: WaitRepairToken}
	if why != "" || !reflect.DeepEqual(m, want) {
		t.Errorf("a repair's mark: %+v, %q", m, why)
	}
	if got := waitMarkLine(WaitSeatToken, "a b c", "ff", "findings=1"); got != "seat-complete: a b c sha=ff findings=1" {
		t.Errorf("a seat's line: %q", got)
	}
	if got := waitMarkLine(WaitRepairToken, "2", "ff", ""); got != "repair-complete: serial 2 sha=ff" {
		t.Errorf("a repair's line: %q", got)
	}
}
