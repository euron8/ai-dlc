package round

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const (
	joinLaneTestSlot  = "st/s3"
	joinLaneTestFiles = "files, by edit set (files mode keeps no pre-repair copy: no worklist, so no MOVED-CITE edge)"
	joinLaneTestSweep = "FANIN: sweep -- after every lane, grep -rn -F the text each lane replaced over the assembled files; a lane edit can leave a hit in another lane"
	joinLaneTestHand  = " -- grep each replaced text and walk every cite into an edited file by hand"
)

func joinLaneTestStory(n string) string { return joinLaneTestSlot + "/stories/" + n + ".md" }

// joinLaneTestRound is a files round: each part `<n>.md` edited the stories given for it.
func joinLaneTestRound(parts ...[]string) joinLaneIn {
	in := joinLaneIn{Mode: joinLaneFiles, Artifact: "stories-serial", Pass: "1", Slot: joinLaneTestSlot, Stories: joinLaneTestSlot + "/stories"}
	var written []string
	for i, p := range parts {
		q := joinLanePart{Part: string(rune('1'+i)) + ".md"}
		for _, s := range p {
			written = append(written, joinLaneTestStory(s))
			q.Tokens = append(q.Tokens, "stories/"+s+".md")
		}
		in.Parts = append(in.Parts, q)
	}
	in.Nodes = joinLaneNodes(joinLaneFiles, false, written, "")
	return in
}

// joinLaneTestSubject is a subject round whose part i edited file i in place.
func joinLaneTestSubject(files ...string) joinLaneIn {
	in := joinLaneIn{Mode: joinLaneSubject, Artifact: "requirements-serial", Pass: "2", StateName: "st", Work: joinLaneWork{Ran: true}}
	var parts []record.PartSubjectPart
	for i, f := range files {
		parts = append(parts, record.PartSubjectPart{PartSubjectRow: record.PartSubjectRow{File: "deep/st/" + f, Stem: "prd"}, Section: "-"})
		in.Parts = append(in.Parts, joinLanePart{string(rune('1'+i)) + ".md", []string{"st/" + f}})
	}
	in.Nodes = joinLaneSubjectNodes(parts, "deep/st", "st")
	return in
}

func joinLaneTestWant(t *testing.T, name string, got joinLaneOut, want ...string) {
	t.Helper()
	if !slices.Equal(got.Lines, want) {
		t.Errorf("%s:\n got %s\nwant %s", name, strings.Join(got.Lines, "\n     "), strings.Join(want, "\n     "))
	}
}

func TestJoinLaneFilesRound(t *testing.T) {
	a, b, c := joinLaneTestStory("a"), joinLaneTestStory("b"), joinLaneTestStory("c")
	head := []string{"LANE-ARTIFACT: stories-serial --pass 1", "LANE-ARTIFACT-PATH: " + joinLaneTestSlot, "LANE-EDGES: " + joinLaneTestFiles}
	one, two := "LANE: 1 files: "+a+" parts: 1.md", "LANE: 2 files: "+b+" parts: 2.md"
	tail := func(l, f string) []string {
		return []string{"LANE-COUNT: " + l, "FANIN-COUNT: " + f, "WORKLIST-COUNT: 0"}
	}

	in := joinLaneTestRound([]string{"a"}, []string{"b"})
	got := joinLaneReport(in)
	joinLaneTestWant(t, "two disjoint parts", got, slices.Concat(head, []string{one, two}, tail("2", "0"))...)
	if v := got.Values; v["lanes"] != "2" || v["fanin"] != "0" || v["worklist"] != "0" || v["lane_artifact"] != "stories-serial" || v["lane_pass"] != "1" || v["lane_artifact_path"] != joinLaneTestSlot {
		t.Errorf("values %v", v)
	}
	if _, ok := got.Values["cross"]; ok {
		t.Error("cross without a route file")
	}
	in.Routed = true
	if joinLaneReport(in).Values["cross"] != "0" {
		t.Error("no cross for a route file without rows")
	}

	joinLaneTestWant(t, "a part over two files", joinLaneReport(joinLaneTestRound([]string{"a", "c"}, []string{"b"})),
		slices.Concat(head, []string{"LANE: 1 files: " + a + " " + c + " parts: 1.md", two}, tail("2", "0"))...)

	for _, k := range []struct {
		name   string
		tokens []string
		disk   []string
		want   []string // after the head
	}{
		{"in one lane", []string{a}, nil, slices.Concat([]string{one, "LANE-ITEM: 1 ESCALATED: 1.md F-1", two, joinLaneTestSweep}, tail("2", "1"))},
		{"in two lanes", []string{b, a}, nil, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes 2 1)"}, tail("2", "1"))},
		{"naming no file", nil, nil, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
		{"an unedited story on disk", []string{c}, []string{c}, slices.Concat([]string{one, two, "LANE: 3 files: " + c + " parts:", "LANE-ITEM: 3 ESCALATED: 1.md F-1", joinLaneTestSweep}, tail("3", "1"))},
		{"an unedited story not on disk", []string{c}, nil, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
		{"an unedited story and one lane", []string{c, b}, []string{c}, slices.Concat([]string{one, "LANE: 2 files: " + b + " " + c + " parts: 2.md", "LANE-ITEM: 2 ESCALATED: 1.md F-1", joinLaneTestSweep}, tail("2", "1"))},
		{"an unedited story and two lanes", []string{c, b, a}, []string{c}, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out 2 1)"}, tail("2", "1"))},
		{"a file outside the slot", []string{"st/s4/stories/c.md"}, []string{"st/s4/stories/c.md"}, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
		{"a record of the slot", []string{joinLaneTestSlot + "/x.md"}, []string{joinLaneTestSlot + "/x.md"}, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
		{"a step upwards", []string{joinLaneTestSlot + "/stories/../a.md"}, []string{joinLaneTestSlot + "/stories/../a.md"}, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
		{"a step to the same directory", []string{joinLaneTestSlot + "/stories/./a.md"}, []string{joinLaneTestSlot + "/stories/./a.md"}, slices.Concat([]string{one, two, "FANIN: ESCALATED: 1.md F-1 (lanes out)"}, tail("2", "1"))},
	} {
		in := joinLaneTestRound([]string{"a"}, []string{"b"})
		in.Escalations = []joinLaneEscalation{{"1.md F-1", k.tokens}}
		in.Escalated = []string{"1.md F-1"}
		in.OnDisk = map[string]bool{}
		for _, d := range k.disk {
			in.OnDisk[d] = true
		}
		joinLaneTestWant(t, "an escalation "+k.name, joinLaneReport(in), slices.Concat(head, k.want)...)
	}

	// An open escalation whose entry was not read goes to the fan-in; one read and not open is no item.
	in = joinLaneTestRound([]string{"a"})
	in.Escalated = []string{"9.md lost"}
	in.Escalations = []joinLaneEscalation{{"1.md closed", []string{a}}}
	joinLaneTestWant(t, "an unread entry", joinLaneReport(in), slices.Concat(head, []string{one, "FANIN: ESCALATED: 9.md lost (lanes out)"}, tail("1", "1"))...)

	in = joinLaneTestRound([]string{"a"}, []string{"b"})
	in.Routed = true
	in.Route = []record.JoinPartitionRow{{Key: "1.md#F-1", Files: b}, {Key: "1.md#F-2", Files: a + " " + b}, {Key: "1.md#F-3", Files: "-"}, {Key: "1.md#F-4", Files: c}}
	got = joinLaneReport(in)
	joinLaneTestWant(t, "routed findings", got, slices.Concat(head, []string{one, two, "LANE-ITEM: 2 CROSS: 1.md#F-1 files: " + b,
		"FANIN: CROSS: 1.md#F-2 files: " + a + " " + b + " (lanes 1 2)", "FANIN: CROSS: 1.md#F-3 files: - (lanes out)",
		"FANIN: CROSS: 1.md#F-4 files: " + c + " (lanes out)", joinLaneTestSweep}, tail("2", "4"))...)
	if got.Values["cross"] != "4" {
		t.Error(got.Values)
	}

	// The plan reads back as it was decided.
	p := record.JoinPlanParse(record.JoinPlanBytes(got.Lines))
	if p.Lanes.N != 2 || p.Fanins.N != len(p.Fanin) || len(p.LaneItems) != 1 || p.LaneItems[0].Lane != 2 || p.LaneItems[0].Token != "1.md#F-1" || len(p.Lane) != 2 || p.ArtifactPath != joinLaneTestSlot {
		t.Errorf("%+v", p)
	}
	in = joinLaneIn{Mode: joinLaneFiles}
	joinLaneTestWant(t, "no part cites a file, no lane name", joinLaneReport(in), slices.Concat(head[2:], tail("0", "0"))...)
}

func TestJoinLaneWorklist(t *testing.T) {
	head := []string{"LANE-ARTIFACT: requirements-serial --pass 2", "LANE-ARTIFACT-PATH: st"}
	edges := func(n string) string {
		return "LANE-EDGES: files, by edit set and " + n + " MOVED-CITE edge(s) from serial-remediation-worklist" + ".s" + "h"
	}
	one, two := "LANE: 1 files: st/a.md parts: 1.md", "LANE: 2 files: st/b.md parts: 2.md"

	in := joinLaneTestSubject("a.md", "b.md")
	in.Work.Hits = []joinLaneHit{
		{"the text of a", []joinLaneSpot{{"deep/st/a.md", 4}, {"deep/st/a.md", 9}}},
		{"the text\tof both", []joinLaneSpot{{"deep/st/b.md", 1}, {"deep/st/a.md", 2}}},
		{"gone everywhere", nil},
	}
	joinLaneTestWant(t, "a hit in one lane and one across", joinLaneReport(in), slices.Concat(head, []string{edges("0"), one,
		"LANE-ITEM: 1 HIT \"the text of a\" at deep/st/a.md:4, deep/st/a.md:9", two,
		"FANIN: HIT \"the text\" at deep/st/b.md:1, deep/st/a.md:2 (lanes 2 1)", joinLaneTestSweep,
		"LANE-COUNT: 2", "FANIN-COUNT: 2", "WORKLIST-COUNT: 2"})...)

	in.Work.Hits = nil
	in.Work.Moved = []joinLaneMove{{joinLaneSpot{"deep/st/b.md", 7}, "a.md", 3, 5}, {joinLaneSpot{"deep/st/b.md", 8}, "a.md", 4, 0}, {joinLaneSpot{"other.md", 8}, "a.md", 4, 0}}
	joinLaneTestWant(t, "a moved cite joins", joinLaneReport(in), slices.Concat(head, []string{edges("2"),
		"LANE: 1 files: st/a.md st/b.md parts: 1.md 2.md", "LANE-ITEM: 1 MOVED-CITE deep/st/b.md:7  a.md:3 -> 5",
		"LANE-ITEM: 1 MOVED-CITE deep/st/b.md:8  a.md:4 -> gone", "FANIN: MOVED-CITE other.md:8  a.md:4 -> gone (lanes out 1)",
		"LANE-COUNT: 1", "FANIN-COUNT: 1", "WORKLIST-COUNT: 3"})...)

	bad := func(fault string) string {
		return "LANE-EDGES: UNASSESSED -- the worklist did not run clean (" + fault + "); every file is ONE lane"
	}
	all := "LANE: 1 files: st/a.md st/b.md parts: 1.md 2.md"
	in.Work = joinLaneWork{Ran: true, Unassessed: true, Fault: "UNASSESSABLE b.md: gone", Hits: []joinLaneHit{{"part of a list", []joinLaneSpot{{"st/a.md", 1}}}}}
	joinLaneTestWant(t, "a partial list", joinLaneReport(in), slices.Concat(head, []string{bad("exit 1: UNASSESSABLE b.md: gone"), all,
		"LANE-ITEM: 1 HIT \"part of a list\" at st/a.md:1", "LANE-ITEM: 1 WORKLIST UNASSESSED: exit 1: UNASSESSABLE b.md: gone" + joinLaneTestHand,
		"LANE-COUNT: 1", "FANIN-COUNT: 0", "WORKLIST-COUNT: 2"})...)
	in.Work.Ran, in.Work.Unassessed, in.Work.Fault = false, false, "ERROR: no\nmore"
	joinLaneTestWant(t, "a list that did not run", joinLaneReport(in), slices.Concat(head, []string{bad("exit 2: ERROR: no"), all,
		"LANE-ITEM: 1 WORKLIST UNASSESSED: exit 2: ERROR: no" + joinLaneTestHand, "LANE-COUNT: 1", "FANIN-COUNT: 0", "WORKLIST-COUNT: 1"})...)
	in.Parts = nil
	joinLaneTestWant(t, "a list that did not run and no lane", joinLaneReport(in), slices.Concat(head, []string{bad("exit 2: ERROR: no"),
		"FANIN: WORKLIST UNASSESSED: exit 2: ERROR: no" + joinLaneTestHand, "LANE-COUNT: 0", "FANIN-COUNT: 1", "WORKLIST-COUNT: 1"})...)
}

// A document of ten lines: part 1 is lines 1-3, a gap 4-5, part 2 is 6-8, part 3 is 9-10. The repair adds two
// lines to part 1.
func TestJoinLaneSections(t *testing.T) {
	copies := "st/shards/x/sections"
	in := joinLaneIn{Mode: joinLaneDocument, KeepCopies: true, Artifact: "x-serial", Pass: "1", DocumentPath: "st/x.md", DocumentRel: "deep/st/x.md", CopiesPath: copies,
		Nodes: joinLaneNodes(joinLaneDocument, true, []string{copies + "/1.md", copies + "/2.md", copies + "/3.md"}, "deep/st/x.md"),
		Parts: []joinLanePart{{"1.md", []string{copies + "/1.md"}}, {"2.md", []string{"sections/2.md"}}, {"3.md", []string{"3.md"}}},
		Copies: joinLaneCopies{Lines: map[string]int{"1": 5, "2": 3, "3": 2}, Document: []byte("a1\na2\na3\na4\na5\ng1\ng2\nb1\tx\r\nb2\nb3\nc1\nc2\n"),
			Tiles: []record.PartSectionTile{{PartSectionRow: record.PartSectionRow{Ordinal: "1", First: 1, Last: 3}}, {Gap: true, PartSectionRow: record.PartSectionRow{First: 4, Last: 5}},
				{PartSectionRow: record.PartSectionRow{Ordinal: "2", First: 6, Last: 8}}, {PartSectionRow: record.PartSectionRow{Ordinal: "3", First: 9, Last: 10}}}},
		Work: joinLaneWork{Ran: true,
			Hits: []joinLaneHit{{"in one", []joinLaneSpot{{"deep/st/x.md", 5}}}, {"in the gap", []joinLaneSpot{{"deep/st/x.md", 6}}}, {"in two", []joinLaneSpot{{"deep/st/x.md", 8}, {"deep/st/x.md", 12}}}},
			Moved: []joinLaneMove{
				{joinLaneSpot{"deep/st/x.md", 8}, "x.md", 7, 9},   // part 2 into part 2
				{joinLaneSpot{"deep/st/x.md", 8}, "x.md", 2, 8},   // part 2 into part 1, whose line now stands in part 2
				{joinLaneSpot{"deep/st/x.md", 9}, "x.md", 3, 0},   // and a line that is gone
				{joinLaneSpot{"deep/st/x.md", 11}, "x.md", 4, 6},  // part 3 into the gap
				{joinLaneSpot{"deep/st/x.md", 7}, "x.md", 1, 2},   // the gap into part 1
				{joinLaneSpot{"deep/st/x.md", 40}, "x.md", 1, 2}}, // past the end
		}}
	s := func(n string) string { return copies + "/" + n + ".md" }
	joinLaneTestWant(t, "kept copies", joinLaneReport(in),
		"LANE-ARTIFACT: x-serial --pass 1", "LANE-ARTIFACT-PATH: "+copies,
		"LANE-SECTIONS: kept -- lanes edit "+copies+"/<n>.md, section-local lines; the lane join (--artifact x-serial --pass 1 --artifact-path "+copies+") reassembles the document once",
		"LANE-EDGES: files, by edit set and 3 MOVED-CITE edge(s) from serial-remediation-worklist"+".s"+"h",
		"LANE: 1 files: "+s("1")+" "+s("2")+" parts: 1.md 2.md",
		"LANE-ITEM: 1 HIT \"in one\" at "+s("1")+":5",
		"LANE-ITEM: 1 MOVED-CITE "+s("2")+":1  "+s("2")+":2 -> 2 \"b1 x\"",
		"LANE-ITEM: 1 MOVED-CITE "+s("2")+":1  "+s("1")+":2 -> doc:8 \"b1 x\"",
		"LANE-ITEM: 1 MOVED-CITE "+s("2")+":2  "+s("1")+":3 -> gone \"b2\"",
		"LANE: 2 files: "+s("3")+" parts: 3.md",
		"FANIN: HIT \"in the gap\" at deep/st/x.md:6 (lanes out)",
		"FANIN: HIT \"in two\" at "+s("2")+":1, "+s("3")+":2 (lanes 1 2)",
		"FANIN: MOVED-CITE deep/st/x.md:11  x.md:4 -> 6 \"c1\" (lanes out)",
		"FANIN: MOVED-CITE deep/st/x.md:7  x.md:1 -> 2 \"g2\" (lanes out)",
		"FANIN: MOVED-CITE deep/st/x.md:40  x.md:1 -> 2 (lanes out)",
		joinLaneTestSweep, "LANE-COUNT: 2", "FANIN-COUNT: 6", "WORKLIST-COUNT: 9")

	// A partial list keeps the document's lines and says nothing of the copies.
	in.Work.Unassessed, in.Work.Fault, in.Work.Moved, in.Work.Hits = true, "UNASSESSABLE", nil, in.Work.Hits[:1]
	got := joinLaneReport(in).Lines
	if text := strings.Join(got, "\n"); strings.Contains(text, "LANE-SECTIONS") || !strings.Contains(text, "FANIN: HIT \"in one\" at deep/st/x.md:5 (lanes out)") || !strings.Contains(text, "\nLANE-COUNT: 1\n") {
		t.Error(text)
	}

	// Without the copies the document is the one file.
	in.KeepCopies, in.Work = false, joinLaneWork{Ran: true, Hits: in.Work.Hits}
	in.Nodes = joinLaneNodes(joinLaneDocument, false, []string{copies + "/1.md", copies + "/2.md", copies + "/3.md"}, "deep/st/x.md")
	joinLaneTestWant(t, "no copies", joinLaneReport(in), "LANE-ARTIFACT: x-serial --pass 1", "LANE-ARTIFACT-PATH: st/x.md",
		"LANE-EDGES: files, by edit set and 0 MOVED-CITE edge(s) from serial-remediation-worklist"+".s"+"h",
		"LANE: 1 files: deep/st/x.md parts: 1.md 2.md 3.md", "LANE-ITEM: 1 HIT \"in one\" at deep/st/x.md:5",
		"LANE-COUNT: 1", "FANIN-COUNT: 0", "WORKLIST-COUNT: 1")
}

func TestJoinLaneSpellings(t *testing.T) {
	for _, c := range []struct {
		token, want string
		mode        joinLaneMode
	}{
		{"/r/deep/st/a.md", "st/a.md", joinLaneFiles}, {"/link/deep/st/a.md", "st/a.md", joinLaneSubject},
		{"deep/st/a.md", "st/a.md", joinLaneSubject}, {"deep/st/a.md", "deep/st/a.md", joinLaneFiles}, {"deep/stx/a.md", "deep/stx/a.md", joinLaneSubject},
	} {
		if got := joinLaneSpell(c.token, []string{"/link/deep/", "/r/deep/"}, c.mode, "deep/st", "st"); got != c.want {
			t.Errorf("%s: %s, want %s", c.token, got, c.want)
		}
	}
	mem := "/." + "memlog.md"
	got := joinLaneSubjectNodes([]record.PartSubjectPart{
		{PartSubjectRow: record.PartSubjectRow{File: "deep/st/k/SPEC.md", Stem: "SPEC"}, Section: "-"},
		{PartSubjectRow: record.PartSubjectRow{File: "deep/st/prd.md", Stem: "prd"}, Section: "deep/st/r/1.md"},
	}, "deep/st", "st")
	if !slices.Equal(got, []joinLaneNode{{"st/k/SPEC.md", "st/k/SPEC.md"}, {"st/k" + mem, "st/k/SPEC.md"}, {"st/r/1.md", "st/prd.md"}}) {
		t.Error(got)
	}
	a := joinLaneTestStory("a")
	if got := joinLaneDiskAsk(joinLaneTestSlot, joinLaneTestSlot+"/stories", []joinLaneEscalation{{"x", []string{a, "st/other.md", a}}, {"y", []string{joinLaneTestSlot + "/epics/e.md"}}}); !slices.Equal(got, []string{a, joinLaneTestSlot + "/epics/e.md"}) {
		t.Error(got)
	}
}
