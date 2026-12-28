package update

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullEntries(t *testing.T) {
	basetest.Beside(t)
	a := strings.Repeat("a", 40)
	at, unmerged, err := pullEntries([]byte("100644 "+a+" 0\t-a\tb\nc\x00100755 "+a+" 1\tu\x00100755 "+a+" 2\tu\x00"), false)
	if err != nil || len(at) != 1 || at["-a\tb\nc"] != (pullEntry{"-a\tb\nc", "100644", a}) || len(unmerged) != 1 || !unmerged["u"] {
		t.Errorf("the index: %v %v %v", at, unmerged, err)
	}
	if at, _, err = pullEntries([]byte("120000 blob "+a+"\tl\x00"), true); err != nil || at["l"] != (pullEntry{"l", "120000", a}) {
		t.Errorf("the tree: %v %v", at, err)
	}
	for _, bad := range []string{"100644 " + a + " 0\tf", "100644 " + a + " 0\t\x00", "100644 " + a + "\tf\x00", "100644 " + a[1:] + " 0\tf\x00", "x\x00"} {
		if at, _, err := pullEntries([]byte(bad), false); err == nil {
			t.Errorf("%q was read: %v", bad, at)
		}
	}
	got := string(pullIndexInfo([]pullEntry{{"new", "100644", a}, {Path: "old\tone"}}))
	if want := "0 " + strings.Repeat("0", 40) + "\told\tone\x00100644 " + a + "\tnew\x00"; got != want {
		t.Errorf("for the index: %q", got)
	}
}

func TestPullMergeCases(t *testing.T) {
	basetest.Beside(t)
	theirs, w, b := "t", strings.Repeat("a", 40), strings.Repeat("b", 40)
	in := pullMergeIn{Snapshot: &pullSnapshot{Version: "2", Theirs: theirs}, Keep: map[string]bool{}, Always: pullSet([]string{"always"}),
		Overrides: pullOverridden{Take: pullSet([]string{"override"}), Base: map[string]string{"override": b}},
		Writes:    &pullWrites{Theirs: theirs, Rows: []pullWrite{{"wrote", w}}}, State: []string{"state"}, Unlisted: pullSet([]string{"ledger"})}
	head := map[string]pullEntry{}
	before := func(xy, path, work, pair string) {
		in.Snapshot.Rows = append(in.Snapshot.Rows, pullStatusRow{XY: xy, Path: path, Work: work, Pair: pair, Index: "-"})
	}
	now := func(path, pair string, keep, committed bool) {
		in.Take = append(in.Take, pullStatusRow{XY: " M", Path: path, Pair: pair, Work: "-", Index: "-"})
		if keep {
			in.Keep[path] = true
		}
		if committed {
			head[path] = pullEntry{path, "100644", w}
		}
	}
	for _, p := range []string{"wrote", "late", "ledger", "state/x", "always", "not named", "untracked", "override", "twice"} {
		before(" M", p, w, "-")
		now(p, "-", p != "not named" && p != "override", p != "untracked")
	}
	now("twice", "-", true, true)
	now("clean before", "-", true, true)
	before(" D", "deleted", "-", "-")
	now("deleted", "-", true, true)
	before("D ", "unindexed", w, "-")
	before("??", "unindexed", "-", "-")
	now("unindexed", "-", true, true)
	before("D ", "unindexed, ignored", w, "-")
	now("unindexed, ignored", "-", true, true)
	before(" M", "renamed", w, "-")
	now("renamed", "1", true, false)
	show := func() (out string) {
		for _, c := range pullMergeCases(in, head) {
			was := map[string]string{w: "was", b: "base", "-": "-"}[c.Before]
			out += strings.TrimSpace(fmt.Sprintln(c.Path, was, map[bool]string{true: "absent"}[c.Absent], map[bool]string{true: "paired"}[c.Paired], map[bool]string{true: "joined"}[c.Joined])) + "\n"
		}
		return strings.ReplaceAll(strings.ReplaceAll(out, "   ", " "), "  ", " ")
	}
	want := "wrote was\nlate was joined\nledger was\nstate/x was\noverride base joined\ntwice was joined\ndeleted - absent joined\nunindexed was joined\nunindexed, ignored was joined\nrenamed was paired joined\n"
	if got := show(); got != want {
		t.Errorf("the cases:\n%swant\n%s", got, want)
	}
	plain := strings.ReplaceAll(want, " joined", "")
	in.State = nil
	if got := show(); got != plain {
		t.Errorf("the state paths not known:\n%s", got)
	}
	in.State, in.Writes.Theirs = []string{"state"}, "other"
	if got := show(); got != plain {
		t.Errorf("a record of another pull:\n%s", got)
	}
	in.Snapshot.Version = "1"
	if got := show(); !strings.HasPrefix(got, "wrote -\n") || !strings.Contains(got, "override base\n") || !strings.Contains(got, "deleted - absent\nunindexed -\n") {
		t.Errorf("version 1:\n%s", got)
	}
	in.Snapshot = nil
	if got := show(); got != "" {
		t.Errorf("no snapshot:\n%s", got)
	}
}

func TestPullMergeFirst(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name                                  string
		c                                     pullMergeCase
		there, regular, retired, known, moved bool
		act                                   pullMergeAct
		why                                   string
	}{
		{"known", pullMergeCase{}, true, true, false, true, true, pullActMerge, ""},
		{"not known", pullMergeCase{}, true, true, false, false, true, pullActRefuse, "unrecorded"},
		{"no plain file", pullMergeCase{}, true, false, false, true, true, pullActRefuse, "unrecorded"},
		{"joined later, moved", pullMergeCase{Joined: true}, true, true, false, true, true, pullActRefuse, "unrecorded"},
		{"joined later, as it was", pullMergeCase{Joined: true}, true, true, false, true, false, pullActMerge, ""},
		{"deleted since, and no step recorded it", pullMergeCase{Joined: true}, false, false, false, false, true, pullActRefuse, "unrecorded"},
		{"deleted since", pullMergeCase{}, false, false, false, false, true, pullActWhole, ""},
		{"deleted before", pullMergeCase{Absent: true}, false, false, false, false, true, pullActNothing, ""},
		{"an override the pull retired before", pullMergeCase{Absent: true}, false, false, true, false, true, pullActWhole, ""},
		{"renamed", pullMergeCase{Paired: true}, true, true, false, true, true, pullActRefuse, "overlap"},
		{"renamed, the old name", pullMergeCase{Paired: true, Absent: true}, false, false, false, false, true, pullActRefuse, "overlap"},
	} {
		if act, why := pullMergeFirst(c.c, c.there, c.regular, c.retired, c.known, c.moved); act != c.act || why != c.why {
			t.Errorf("%s: %v %q", c.name, act, why)
		}
	}
}

func TestPullSettle(t *testing.T) {
	basetest.Beside(t)
	const file, exec, link = "100644", "100755", "120000"
	e := func(mode, blob string) pullEntry { return pullEntry{"f", mode, blob} }
	none := pullEntry{}
	for _, c := range []struct {
		name             string
		whole            bool
		staged, old, now pullEntry
		want             pullEntry
		merge, kept      bool
	}{
		{"nothing staged", false, e(file, "old"), e(file, "old"), e(file, "new"), e(file, "new"), false, false},
		{"a version staged", false, e(file, "mine"), e(file, "old"), e(file, "new"), e(file, "mine"), true, false},
		{"a version staged, whole", true, e(file, "mine"), e(file, "old"), e(file, "new"), e(file, "new"), false, false},
		{"a mode staged", false, e(exec, "old"), e(file, "old"), e(file, "new"), e(exec, "new"), false, false},
		{"both staged", false, e(exec, "mine"), e(file, "old"), e(file, "new"), e(exec, "mine"), true, false},
		{"a mode moved by a hook", false, e(file, "mine"), e(file, "old"), e(exec, "old"), e(exec, "mine"), false, false},
		{"nothing of it committed", false, e(file, "mine"), e(file, "old"), e(file, "old"), e(file, "mine"), false, false},
		{"the new version is there already", false, e(file, "new"), none, e(file, "new"), e(file, "new"), false, false},
		{"a removal staged", false, none, e(file, "old"), e(file, "new"), none, false, false},
		{"a link staged with the old bytes", false, e(link, "old"), e(file, "old"), e(file, "new"), e(link, "old"), false, true},
		{"a link staged", false, e(link, "mine"), e(file, "old"), e(file, "new"), e(link, "mine"), false, true},
		{"removed by a hook", false, e(file, "mine"), e(file, "old"), none, e(file, "mine"), false, true},
		{"whole and removed", true, e(file, "mine"), e(file, "old"), none, none, false, false},
	} {
		if want, merge, kept := pullSettle(!c.whole, c.staged, c.old, c.now); want != c.want || merge != c.merge || kept != c.kept {
			t.Errorf("%s: %v merge %v kept %v", c.name, want, merge, kept)
		}
	}
	if got := pullKeptNote("a b"); got != "NOTE deliver-staged-kept a b had a version staged that overlaps what this update committed, so your staged version is kept as it was; committing it would undo the update's change to this file, so unstage it (`git --literal-pathspecs restore --staged -- 'a b'`) or merge the two first" {
		t.Error(got)
	}
	if got := pullWholeNote("a b"); got != "NOTE deliver-dirty-whole a b delivered whole at the operator's request; your uncommitted edits in it, or its removal, are in this commit" {
		t.Error(got)
	}
}
