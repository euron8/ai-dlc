package record

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestJoinPlan(t *testing.T) {
	lines := []string{
		"JOINED: /r/a b/x-repair-p1.md (2 parts, 2 writers, 1 alias rows)", "ESCALATED: 1.md FANIN: CROSS: no", "ESCALATED-COUNT: 1", "CROSS-COUNT: 2",
		"LANE-ARTIFACT: x-serial --pass 1", "LANE-ARTIFACT-PATH: st/s 3", "LANE-SECTIONS: kept -- here", "LANE-EDGES: files",
		"LANE: 1 files: st/a.md st/b.md parts: 1.md 2.md", "LANE-ITEM: 1 CROSS: d/1.md#F-1 files: st/a.md", "LANE-ITEM: 1 ESCALATED: 1.md CROSS: no", "LANE: 2 files: st/c.md parts:",
		"FANIN: CROSS: 2.md#F-2 files: - (lanes out)", "FANIN: sweep -- all", "LANE-COUNT: 2", "FANIN-COUNT: 2", "WORKLIST-COUNT: 0", "SPEC-RENDER: OK", "LANE-COUNT: 7",
	}
	w, _ := basetest.World(t)
	dir := w.Root + "/shards"
	if _, err := JoinPlanRead(w, dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := JoinPlanWrite(w, dir, lines); err == nil {
		t.Error("a directory that is not there was written")
	}
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := JoinPlanWrite(w, dir, lines); err != nil {
		t.Fatal(err)
	}
	printed := JoinPlanBytes(lines)
	if data, err := w.FS.ReadFile(dir + "/." + "join-plan"); err != nil || string(data) != string(printed) {
		t.Fatalf("%q %v", data, err)
	}
	if names, err := w.FS.ReadDir(dir); err != nil || len(names) != 1 {
		t.Error(names, err)
	}
	file, err := JoinPlanRead(w, dir)
	if err != nil {
		t.Fatal(err)
	}
	out := JoinPlanParse([]byte("NOTE: first\nLANE-COUNT: 9\n" + string(printed) + JoinPlanFileLine(dir) + "\n"))
	if file.PlanFile != "" || out.PlanFile != dir+"/."+"join-plan" || !slices.Equal(file.Lines, lines) || len(out.Lines) != len(lines)+1 {
		t.Errorf("%+v\n%+v", file, out)
	}
	for _, p := range []JoinPlan{file, out} {
		if p.Record != "/r/a b/x-repair-p1.md" || p.Facts != "(2 parts, 2 writers, 1 alias rows)" || p.Artifact != "x-serial" || p.Pass != "1" || p.ArtifactPath != "st/s 3" ||
			p.Sections != "kept -- here" || p.Edges != "files" {
			t.Errorf("%+v", p)
		}
		for i, c := range []JoinPlanCount{p.Escalated, p.Cross, p.Lanes, p.Fanins, p.Worklist} {
			if want := []int{1, 2, 2, 2, 0}[i]; !c.OK || c.N != want {
				t.Errorf("count %d: %+v", i, c)
			}
		}
		if len(p.Lane) != 2 || !slices.Equal(p.Lane[0].Files, []string{"st/a.md", "st/b.md"}) || !slices.Equal(p.Lane[0].Parts, []string{"1.md", "2.md"}) || p.Lane[1].N != 2 || p.Lane[1].Parts != nil {
			t.Errorf("%+v", p.Lane)
		}
		if !slices.Equal(p.LaneItems, []JoinPlanItem{{1, "CROSS: d/1.md#F-1 files: st/a.md", true, "d/1.md#F-1"}, {1, "ESCALATED: 1.md CROSS: no", false, ""}}) ||
			!slices.Equal(p.Fanin, []JoinPlanItem{{0, "CROSS: 2.md#F-2 files: - (lanes out)", true, "2.md#F-2"}, {0, "sweep -- all", false, ""}}) {
			t.Errorf("%+v %+v", p.LaneItems, p.Fanin)
		}
	}
	p := JoinPlanParse([]byte("LANE-COUNT: two\nLANE-ARTIFACT: x-serial --pass\nLANE: x files: a parts: b\nLANE-ITEM: CROSS: a.md#1\n"))
	if p.Record != "" || len(p.Lines) != 4 || p.Lanes.OK || p.Fanins.OK || p.Artifact != "" || p.Lane != nil || p.LaneItems != nil {
		t.Errorf("%+v", p)
	}
	if p := JoinPlanParse([]byte("JOINED: /r/x (1 parts)\n")); p.Record != "/r/x" || p.Facts != "(1 parts)" {
		t.Errorf("%+v", p)
	}
}

// A lane line whose number cannot be held is told, and is not read as no lane.
func TestJoinPlanUnread(t *testing.T) {
	const far = "99999999999999999999"
	for in, want := range map[string]int{
		"LANE: 1 files: a.md parts: 1.md\nLANE-ITEM: 1 ESCALATED: x\n":          0,
		"LANE: " + far + " files: a.md parts: 1.md\n":                           1,
		"LANE-ITEM: " + far + " ESCALATED: x\n":                                 1,
		"LANE: x files: a.md\nLANE-ITEM: ESCALATED: x\nLANE: 2\nLANE: 3 f: a\n": 4,
	} {
		if p := JoinPlanParse([]byte(in)); len(p.Unread) != want {
			t.Errorf("%q: %q, want %d", in, p.Unread, want)
		}
	}
}
