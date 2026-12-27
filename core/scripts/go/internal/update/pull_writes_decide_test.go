package update

import (
	"errors"
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullOwnWrites(t *testing.T) {
	basetest.Beside(t)
	row := func(xy, path string) pullStatusRow {
		return pullStatusRow{XY: xy, Index: "-", Work: "-", Path: path, Pair: "-"}
	}
	pair := row("M ", "half")
	pair.Pair = "1"
	in := pullOwnIn{
		Take: []pullStatusRow{row(" M", "clean"), row(" M", "clean"), row(" M", "named"), row(" M", "report"), row("??", "new"), row(" D", "gone"),
			row("R ", "moved"), pair, row(" M", "out/state/x"), row(" M", "out/statement"), row(" M", "ledger"), row(" M", "kept"), {XY: "M ", Index: "new", Path: "staged", Pair: "-"}},
		Except: pullSet([]string{"report", "ledger"}), Begun: true, Named: pullSet([]string{"named"}), Keep: pullSet([]string{"kept"}),
		Before: []pullStatusRow{{XY: " M", Index: "-", Path: "kept", Work: "w"}, {XY: " M", Index: "-", Path: "staged", Work: "w"}},
		State:  []string{"out/state"},
	}
	if got, want := pullOwnPaths(in), []string{"clean", "named", "new", "gone", "moved", "half", "out/state/x", "out/statement", "kept"}; !reflect.DeepEqual(got, want) {
		t.Errorf("recorded: %q", got)
	}
	clean := []pullEdited{{Path: "clean"}, {Path: "out/statement"}}
	if got := pullEditedOf(in, pullEditsFor{}); !reflect.DeepEqual(got, clean) {
		t.Errorf("edited: %+v", got)
	}
	if got := pullEditedOf(in, pullEditsFor{Late: true}); !reflect.DeepEqual(got, append(clean, pullEdited{Path: "kept", Dirty: true, Was: "w"})) {
		t.Errorf("edited, late: %+v", got)
	}
	came := func(p string) pullEdited { return pullEdited{Path: p, Sure: true, Came: true} }
	staged := pullEdited{Path: "staged", Dirty: true, Was: "w", Sure: true}
	if got, want := pullEditedOf(in, pullEditsFor{Added: true}), []pullEdited{{Path: "clean"}, came("new"), came("gone"), came("moved"), came("half"), {Path: "out/statement"}, staged}; !reflect.DeepEqual(got, want) {
		t.Errorf("with those that came and went: %+v", got)
	}
	if got := pullEditedOf(in, pullEditsFor{Added: true, Told: true}); len(got) != 6 || got[5].Path != "out/statement" {
		t.Errorf("told of: %+v", got)
	}
	in.Keep["new"], in.Keep["staged"] = true, true
	if got := pullEditedOf(in, pullEditsFor{Added: true}); len(got) != 5 {
		t.Errorf("named by the pull: %+v", got)
	}
	in.Keep["gone"], in.Keep["moved"] = true, true
	in.Take = append(in.Take, row(" D", ledgerDir+"gone"), row("??", ledgerDir+"new"), pullStatusRow{XY: "R ", Index: "-", Work: "-", Path: "old", Pair: "1o"})
	in.Keep["old"] = true
	if got, want := pullEditedOf(in, pullEditsFor{Added: true}), []pullEdited{{Path: "clean"}, came("gone"), came("half"), {Path: "out/statement"}, came(ledgerDir + "gone"), came("old")}; !reflect.DeepEqual(got, want) {
		t.Errorf("gone, and named by the pull: %+v", got)
	}
	in.Take = in.Take[:len(in.Take)-3]
	// What a file held when the pull began may not be known: that is not "gone already".
	known := in.Before
	in.Before = []pullStatusRow{row("??", "kept"), {XY: " D", Index: "x", Work: "-", Path: "left", Pair: "-"}}
	in.Take, in.Keep["left"] = append(in.Take, row(" D", "left")), true
	got := map[string]string{}
	for _, e := range pullEditedOf(in, pullEditsFor{Late: true}) {
		got[e.Path] = e.Was
	}
	if got["kept"] != "" || got["left"] != "-" {
		t.Errorf("held before the pull: %q", got)
	}
	in.Before, in.Take = known, in.Take[:len(in.Take)-1]
	delete(in.Keep, "staged")
	in.Named["staged"] = true
	if got := pullOwnPaths(in); got[len(got)-1] != "staged" {
		t.Errorf("named by a person: %q", got)
	}
	in.Begun = false
	if got := pullEditedOf(in, pullEditsFor{Late: true, Added: true}); got != nil {
		t.Errorf("no snapshot of this pull: %+v", got)
	}
	in.Begun, in.State = true, nil
	if got := pullEditedOf(in, pullEditsFor{Late: true, Added: true}); got != nil {
		t.Errorf("no state paths: %+v", got)
	}

	rows := []pullWrite{{Path: "same", Blob: "1"}, {Path: "a\nb", Blob: "1"}, {Path: "gone", Blob: "1"}}
	held := func(p string) (string, error) {
		return map[string]string{"same": "1", "a\nb": "2", "gone": "-"}[p], nil
	}
	moved, err := pullMovedOf(rows, held)
	if err != nil || !reflect.DeepEqual(moved, []pullAbsorbed{{"a\nb", "1", "2"}, {"gone", "1", "-"}}) {
		t.Errorf("moved: %+v %v", moved, err)
	}
	if _, err := pullMovedOf(rows, func(string) (string, error) { return "", errors.New("no") }); err == nil {
		t.Error("a file that could not be read was passed over")
	}
	for _, c := range []struct {
		a    pullAbsorbed
		want string
	}{{moved[1], "NOTE pull-writes-absorbed gone recorded 1 now - by apply"}, {pullAbsorbed{Path: "new", Now: "3"}, "NOTE pull-writes-absorbed new recorded none now 3 by apply"}} {
		if got := pullAbsorbedNote(c.a, "apply"); got != c.want {
			t.Errorf("%q", got)
		}
	}
}
