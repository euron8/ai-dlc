package update

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullOverridesRecord(t *testing.T) {
	basetest.Beside(t)
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	text := "ai-dlc-dirty-overrides 1 " + a + " run-1\n.claude/x y\ttaken\t" + b + "\né\tleft\t-\n/\"a\\tb\\nc\"\tlate\t" + b + "\n"
	r, err := pullOverridesParse([]byte(text))
	want := pullOverridesRecord{a, "run-1", []pullOverride{{".claude/x y", pullTaken, b}, {"é", pullLeft, "-"}, {"a\tb\nc", pullLate, b}}}
	if err != nil || !reflect.DeepEqual(r, want) || string(pullOverridesFormat(r)) != text {
		t.Errorf("%+v %v\n%s", r, err, pullOverridesFormat(r))
	}
	head := "ai-dlc-dirty-overrides 1 " + a + " r\n"
	for _, bad := range []string{"", "ai-dlc-dirty-overrides 2 " + a + " r\n", "ai-dlc-dirty-overrides 1 " + a + "\n", "ai-dlc-dirty-overrides 1 abc r\n",
		head + "p\ttaken\n", head + "p\tother\t-\n", head + "p\ttaken\t-\t\n", head + "p\ttaken\t" + a[1:] + "\n", head + "\ttaken\t-\n", head + "/p\ttaken\t-\n", head + "p\tleft\t-", head + "p\x00\tleft\t-\n"} {
		if r, err := pullOverridesParse([]byte(bad)); err == nil {
			t.Errorf("%q was read: %+v", bad, r)
		}
	}
}

func TestPullOverrideCases(t *testing.T) {
	basetest.Beside(t)
	row := func(p ...string) (out []pullStatusRow) {
		for _, x := range p {
			out = append(out, pullStatusRow{XY: " M", Path: x, Pair: "-"})
		}
		return out
	}
	live := []OvrRow{{Path: "taken", State: OvrStamped}, {Path: "new", State: OvrStamped}, {Path: "unsure", State: OvrUnsure}, {Path: "merged", State: OvrMerged},
		{Path: "clean", State: OvrStamped}, {Path: "done", State: OvrStamped}, {Path: "retired", State: OvrRetired}, {Path: "again", State: OvrStamped}}
	side := []pullOverride{{"taken", pullTaken, "-"}, {"void", pullLeft, "-"}, {"late", pullLate, "-"}, {"retired", pullLate, "-"}, {"again", pullLate, "-"}}
	got := ""
	for _, c := range pullOverrideCases(row("taken", "new", "unsure", "merged", "done", "again"), side, row("taken", "new", "unsure", "merged", "clean", "again"), live) {
		got += c.Path + " " + c.State + " " + c.Side + "\n"
	}
	if want := "taken stamped taken\nnew stamped -\nunsure unsure -\nagain stamped -\nvoid - left\nlate - late\n"; got != want {
		t.Errorf("the cases:\n%swant\n%s", got, want)
	}
}

func TestPullOverrideTakes(t *testing.T) {
	basetest.Beside(t)
	h := strings.Repeat("a", 40)
	in, not := pullOverrideFacts{How: pullMergeClean, InFile: true}, pullOverrideFacts{How: pullMergeClean}
	conflict, back := pullOverrideFacts{How: pullMergeConflict}, pullOverrideFacts{How: pullMergeConflict, Unstamped: true}
	for _, c := range []struct {
		name, state, side, head, ours string
		f                             pullOverrideFacts
		take, based                   bool
	}{
		{"in the file", OvrStamped, "-", h, h, in, true, false},
		{"in the file, seen before", OvrStamped, pullTaken, h, h, in, true, false},
		{"in the file, not told apart before", OvrStamped, pullLeft, h, h, in, true, true},
		{"not in the file", OvrStamped, pullTaken, h, h, not, false, false},
		{"edited on its lines", OvrStamped, "-", h, h, conflict, true, false},
		{"edited on its lines, not told apart before", OvrStamped, pullLeft, h, h, conflict, false, false},
		{"put back, then edited", OvrStamped, "-", h, h, back, false, false},
		{"not judged", OvrStamped, "-", h, h, pullOverrideFacts{}, false, false},
		{"a NUL", OvrStamped, "-", h, h, pullOverrideFacts{How: pullMergeBinary}, false, false},
		{"in no commit", OvrStamped, "-", "-", h, in, false, false},
		{"the operator's side not known", OvrStamped, "-", h, "?", in, false, false},
		{"unsure", OvrUnsure, "-", h, h, in, false, false},
		{"never stamped", OvrMerged, pullTaken, h, h, in, false, false},
		{"no live row", "-", pullTaken, "-", "-", in, false, false},
		{"retired", OvrRetired, pullTaken, h, h, pullOverrideFacts{Gone: true}, true, false},
		{"retired and back", OvrRetired, pullTaken, h, h, pullOverrideFacts{}, false, false},
		{"retired, not told apart", OvrRetired, pullLeft, h, h, pullOverrideFacts{Gone: true}, false, false},
	} {
		if take, based := pullOverrideTakes(pullOverrideCase{OvrRow{State: c.state, Head: c.head, Ours: c.ours}, c.side}, c.f); take != c.take || based != c.based {
			t.Errorf("%s: %v %v", c.name, take, based)
		}
	}
}

func TestPullOverrideNotes(t *testing.T) {
	basetest.Beside(t)
	h, n := strings.Repeat("a", 40), strings.Repeat("b", 40)
	in := pullOverrideNotesIn{Base: "B", Theirs: "T", Snapshot: pullSnapshot{Run: "r"},
		Overrides: pullOverridden{
			Side: []pullOverride{{"in it", pullTaken, h}, {"left", pullLeft, h}, {"gone", pullTaken, h}, {"known", pullLate, h}, {"clean", pullLate, h}},
			Late: []pullOverride{{"late", pullLate, h}, {"unsure", pullLate, h}},
			Live: []OvrRow{{Path: "merged", State: OvrMerged}, {Path: "left", State: OvrMerged}},
		},
		NewOverrides: []string{"it's new", "left"},
		Merged:       []pullEntry{{"in it", "100644", n}, {"late", "100644", n}, {"known", "100644", n}},
		Now:          []pullStatusRow{{Path: "in it"}, {Path: "left"}, {Path: "late"}, {Path: "unsure"}, {Path: "it's new"}},
		Take:         []pullStatusRow{{Path: "in it"}, {Path: "late"}, {Path: "gone"}},
	}
	lines := pullOverrideLines(in)
	from := ""
	for i := range lines {
		from += lines[i].Path + ":" + lines[i].From + " "
		if lines[i].From != "blob" {
			lines[i].Blob = lines[i].Head
		}
	}
	if from != "in it:blob left:head gone:worktree known:blob clean:head late:blob unsure:head it's new:head " {
		t.Errorf("where each is read: %s", from)
	}
	got := pullOverrideSay(lines, in)
	run := "`scripts/ai-dlc/go/" + "ai-dlc-update " // in two pieces: the join test reads a command with no verb here
	want := []string{
		"NOTE deliver-override-resolved in it was resolved for this pull and is in this update; it had uncommitted changes when the pull began. An edit you made before the pull began is left uncommitted; one you made between the first apply and this commit is in it, so read its diff",
		"NOTE deliver-override-uncommitted left was merged for this pull and never stamped, so nothing of it is in this update; stamp it (" + run + "apply readopt-stamp --theirs T left readopt`), name it (" + run + "pull record B T -- left`), and run " + run + "pull deliver B T`; deliver --whole does not take it",
		"NOTE deliver-override-uncommitted gone was resolved for this pull, but the file holds no change now, so nothing of it is in this update",
		"NOTE deliver-override-resolved known was resolved for this pull and is in this update; it had uncommitted changes when the pull began. An edit you made before the pull began is left uncommitted; one you made between the first apply and this commit is in it, so read its diff",
		"NOTE deliver-override-resolved late was resolved for this pull and is in this update; it had uncommitted changes when the pull began. An edit you made before the pull began is left uncommitted; one you made between the first apply and this commit is in it, so read its diff",
		"NOTE deliver-override-uncommitted unsure has changes the pull cannot tell from an edit of your own, so nothing of it is in this update; review it (`git --literal-pathspecs diff -- unsure`) and commit what belongs in the update yourself, or restore the file, merge and stamp it again (" + run + "pull merge B T unsure`, then " + run + "apply readopt-stamp --theirs T unsure readopt`), name it (" + run + "pull record B T -- unsure`) and run " + run + "pull deliver B T`; deliver --whole does not take it",
		"NOTE deliver-override-uncommitted it's new was not in any commit when the pull began, so nothing of it is in this update; commit it yourself if it belongs (`git --literal-pathspecs add -- 'it'\\''s new'`); deliver --whole does not take it",
	}
	if strings.Join(got.Notes, "\n") != strings.Join(want, "\n") {
		t.Errorf("the notes:\n%s", strings.Join(got.Notes, "\n"))
	}
	if got.Before != 1 || !reflect.DeepEqual(got.Join, []pullOverride{{"late", pullLate, h}}) || got.Noted["clean"] || !got.Noted["unsure"] {
		t.Errorf("before %d, to join %v, noted %v", got.Before, got.Join, got.Noted)
	}
	in.Snapshot.Run = "" // a snapshot of version 1 has no sidecar to join
	if got := pullOverrideSay(lines, in); got.Join != nil {
		t.Errorf("to join: %v", got.Join)
	}
	if note, resolved := pullOverrideNote(pullOverrideLine{pullOverride: pullOverride{"l", pullLeft, h}, Blob: n}, "B", "T", ""); !resolved || !strings.HasSuffix(note, " began. Any edit of yours still in the file is left uncommitted") {
		t.Errorf("a left one that is in: %s", note)
	}
}

func TestPullAskedNotes(t *testing.T) {
	basetest.Beside(t)
	ask := func(family, path, theirs string) KeyLedgerRow {
		return KeyLedgerRow{Family: family, Path: path, Theirs: theirs}
	}
	got := pullAskedNotes([]KeyLedgerRow{ask("conflict-hunk", "a b", "t"), ask("other", "a b", "t"), ask("conflict-hunk", "old", ""), ask("conflict-hunk", "noted", "t"),
		ask("conflict-hunk", "committed", "t"), ask("delete-consumer-modified", "scripts/x.sh", "t"), ask("conflict-hunk", "scripts/y.sh", "t")},
		pullSet([]string{"a b", "old", "noted", pullScripts + "x.sh", pullScripts + "y.sh"}), pullSet([]string{"noted"}))
	tail := " was already dirty at this pull's first apply, so its uncommitted content is not in this commit, the resolution of a conflict included; review it (`git --literal-pathspecs diff -- "
	want := []string{"NOTE deliver-asked-uncommitted a b" + tail + "'a b'`) and commit what belongs in the update",
		"NOTE deliver-asked-uncommitted " + pullScripts + "x.sh" + tail + pullScripts + "x.sh`) and commit what belongs in the update"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s", strings.Join(got, "\n"))
	}
}
