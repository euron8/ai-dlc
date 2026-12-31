package state

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func rowTexts(rows lookRows) (out []string) {
	for _, r := range rows {
		out = append(out, r.Text)
	}
	return out
}

func rowsAre(t *testing.T, what string, rows lookRows, want ...string) {
	t.Helper()
	if got := rowTexts(rows); !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// Must-not 9: the pass is the one the name ends in, and another step's directory is not this step's.
func TestLookRoundPass(t *testing.T) {
	for name, want := range map[string]int{"stories-p1": 1, "stories-x-p12": 12, "stories-repair-p2": 2, "stories": 0, "stories-p": 0, "stories-p0": 0,
		"stories-xp1": 0, "stories-p01": 0, "storiesx-p1": 0, "xstories-p1": 0, "stories-p1x": 0, "stories-1": 0} {
		if got, ok := lookRoundPass(name, "stories"); got != want || ok != (want > 0) {
			t.Errorf("%s: %d %v", name, got, ok)
		}
	}
}

// Must-not 10, 11: what a plan's lines give, before the join's record is there and after it.
func TestLookPlanRows(t *testing.T) {
	lines := []string{"note", "JOINED: r", "ESCALATED-COUNT: 1", "ESCALATED: 1.md F-1", "CROSS-COUNT: 2", "CROSS-OPEN: a", "LANE: 1 files: a", "LANE-ITEM: 1 a UNASSESSED: x", "FANIN: UNASSESSED y",
		"LANE-EDGES: UNASSESSED z", "LANE-EDGES: none", "text UNASSESSED"}
	head := []string{"p:2:JOINED: r", "p:3:ESCALATED-COUNT: 1", "p:5:CROSS-COUNT: 2"}
	lanes := []string{"p:7:LANE: 1 files: a", "UNRESOLVED p:8:LANE-ITEM: 1 a UNASSESSED: x", "UNRESOLVED p:9:FANIN: UNASSESSED y", "UNRESOLVED p:10:LANE-EDGES: UNASSESSED z"}
	var open, joined lookRoundRows
	open.lookPlanRows("p", lines, false)
	joined.lookPlanRows("p", lines, true)
	rowsAre(t, "head", open.Head, head...)
	rowsAre(t, "escalated, no record", open.Escalated, "p:4:ESCALATED: 1.md F-1", "p:6:CROSS-OPEN: a")
	rowsAre(t, "escalated, a record", joined.Escalated, "p:6:CROSS-OPEN: a")
	rowsAre(t, "lanes", joined.Lanes, lanes...)
	if _, n := lookLast(joined.Lanes); n != 3 {
		t.Errorf("%d open rows, want 3", n)
	}
	var bad lookRoundRows
	bad.lookPlanRows("p", []string{"JOINED: r", "LANE: 99999999999999999999 files: a", "LANE-ITEM: 1x F-1 a"}, true)
	rowsAre(t, "a lane not read", bad.Lanes, "UNRESOLVED p:2:LANE: 99999999999999999999 files: a (its lane cannot be read)", "UNRESOLVED p:3:LANE-ITEM: 1x F-1 a (its lane cannot be read)")
	var none lookRoundRows
	none.lookPlanRows("p", nil, true)
	rowsAre(t, "an empty plan", none.Head, "UNRESOLVED p: no JOINED or COUNT line")
}

// Must-not 10: every entry is counted once, and one that is not repaired is a row of its own.
func TestLookRoundEntries(t *testing.T) {
	text := "<!-- shard: 1.md -->\n### A\n- disposition: escalated\n- source: S-1\n### B\n- disposition: declined\n### C\n- disposition:\n" +
		"<!-- shard: 3.md -->\n### D\n- disposition: repaired\n- closes: 1.md A\n~~~\n### E\n- disposition: declined\n"
	var d lookRoundRows
	d.lookRoundEntries("", []round.LookFile{{Name: "r.md", Data: []byte(text)}}, true, []string{"1.md", "2.md"}, map[string]bool{"1.md": true, "2.md": false}, &d.Found)
	rowsAre(t, "counts", d.Head, "dispositions entries=4 escalated=1 declined=1 (none)=1 repaired=1", "part 1.md entries=3 escalated=1 declined=1 (none)=1 marker=complete",
		"part 2.md entries=0 marker=none", "part 3.md entries=1 repaired=1 marker=no-part-file", "UNRESOLVED r.md:13 a code fence opened here never closes; what stands below it was not read")
	rowsAre(t, "escalated", d.Escalated, "r.md:2 escalated closed-by=r.md:10 part=1.md A source=S-1")
	rowsAre(t, "found", d.Found, "r.md:5 declined part=1.md B", "r.md:7 (none) part=1.md C")

	// A heading, a source and a link that would end the line are quoted; a tab in the last two stays.
	odd := "<!-- shard: 1.md -->\n### A\u2028b\n- disposition: escalated\n- source: S\u2028T\n- closes: 1.md\tx\n### C\n- disposition: declined\n- source: S\tT\n- closes: 1.md A\u2028b\n"
	var o lookRoundRows
	o.lookRoundEntries("", []round.LookFile{{Name: "1.md", Data: []byte(odd)}}, false, nil, nil, &o.Found)
	rowsAre(t, "escalated, quoted", o.Escalated, "1.md:2 escalated part=1.md \"A\\u2028b\" source=\"S\\u2028T\" closes=1.md\tx")
	rowsAre(t, "found, quoted", o.Found, "1.md:6 declined part=1.md C source=S\tT closes=\"1.md A\\u2028b\"")
}

// Must-not 10: the counts are of findings, never of text that looks like one, and a record with no header says so.
func TestLookRoundFindings(t *testing.T) {
	text := "## Shard: part 1\n\n## Findings\n### F-1 CRITICAL a\nstories: 1\n### F-2 MINOR b\nstories: 1\n## Shard: part 2\n## Findings\n### F-1 MAJOR c\nstories: 2\n" +
		"```\n### F-9 MAJOR no\nstories: 1\n"
	var d lookRoundRows
	d.lookRoundFindings("", []round.LookFile{{Name: "r.md", Data: []byte(text)}}, true, &d.Found)
	rowsAre(t, "counts", d.Head, "UNRESOLVED r.md:12 a code fence opened here never closes; what stands below it was not read", "UNRESOLVED header (no provenance counts)",
		"body CRITICAL=1 MAJOR=1 MINOR=1 NIT=0")
	rowsAre(t, "found", d.Found, "r.md:4 shard=1.md stories=1 F-1 CRITICAL a", "r.md:10 shard=2.md stories=2 F-1 MAJOR c")
}

// Must-not 2, 9, 10, 11: the newest pass by number, a file that cannot be read is counted as that, and detail of
// seats that still write stands last.
func TestLookRoundStates(t *testing.T) {
	s := sceneNew(t)
	shards := scenePlanning + "/s3/shards/"
	finding := "## Findings\n\n### F-1 MAJOR a\nstories: 1\n"
	marker := "seat-complete: review reviewer 1 findings=1\n"
	s.put(shards+"stories-p9/1.md", finding)
	s.put(shards+"stories-p10/1.md", finding+marker)
	s.put(shards+"stories-p10/2.md", strings.Replace(finding, "F-1", "F-2", 1))
	s.put(shards+"stories-p10/.3.md", finding)
	s.link("nowhere", shards+"stories-gone-p10")
	out, _ := s.run(0, LookRoundVerb, "stories", "--sprint", "3")
	s.has(out, "UNRESOLVED "+shards+"stories-gone-p10 (cannot be read: …", "round stories pass=10 sprint=3", shards+"stories-p10/ seats=2 marked=1 kind=review", "body CRITICAL=0 MAJOR=2 MINOR=0 NIT=0",
		shards+"stories-p10/2.md:4 no seat-complete: last line", "stories-p10/1.md:3 stories=1 F-1 MAJOR a", "stories-p10/2.md:3 stories=1 F-2 MAJOR a", shards+"stories-p10/1.md:5:seat-complete: …")
	// With every seat marked the findings stand before the seats' own rows.
	s.put(shards+"stories-p10/2.md", strings.Replace(finding, "F-1", "F-2", 1)+marker)
	out, _ = s.run(0, LookRoundVerb, "stories", "--sprint", "3")
	s.has(out, "body CRITICAL=0 MAJOR=2 MINOR=0 NIT=0", "stories-p10/2.md:3 …", "WAITING …", shards+"stories-p10/1.md:5:seat-complete: …")
	// A record or a shard that cannot be read is no empty one.
	dir := s.abs(shards + "stories-p10")
	if err := os.Chmod(dir+"/2.md", 0); err != nil {
		t.Fatal(err)
	}
	out, _ = s.run(0, LookRoundVerb, "--dir", shards+"stories-p10")
	s.has(out, shards+"stories-p10/ seats=2 marked=1 kind=review", "UNRESOLVED 1 shards of "+shards+"stories-p10/ could not be read; the counts are without them", "UNRESOLVED "+shards+"stories-p10/2.md (cannot be read: …")
	rec := s.put(scenePlanning+"/s3/stories-adversarial-p10.md", finding)
	if err := os.Chmod(rec, 0); err != nil {
		t.Fatal(err)
	}
	out, _ = s.run(0, LookRoundVerb, "--dir", shards+"stories-p10")
	s.has(out, "UNRESOLVED record "+scenePlanning+"/s3/stories-adversarial-p10.md (cannot be read: …")
	s.hasNot(out, "not merged", "body ", "F-1")
	for _, p := range []string{rec, dir + "/2.md"} {
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Must-not 9: a directory no merge reads is its own record, and the one odd name a merge does read is not.
func TestLookRoundUnmerged(t *testing.T) {
	s := sceneNew(t)
	shards := scenePlanning + "/s3/shards/"
	for name, row := range map[string]string{"notes": "record none: no merge reads …", "requirements-elicitation": "ABSENT merged pass …", "stories-p1": "ABSENT merged pass …"} {
		s.put(shards+name+"/1.md", "## Findings\n")
		out, _ := s.run(0, LookRoundVerb, "--dir", shards+name)
		s.has(out, row)
	}
}

// Must-not 11: a damaged route file is an open row, never no routes.
func TestLookRoundRoutes(t *testing.T) {
	s := sceneNew(t)
	dir := scenePlanning + "/s3/shards/stories-repair-p1"
	s.put(dir+"/1.md", scenePart)
	out, _ := s.run(0, LookRoundVerb, "--dir", dir)
	s.hasNot(out, "routed=", "damaged")
	path := record.JoinPartitionPath(s.abs(dir))
	s.put(path, "no such line\n")
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, "UNRESOLVED "+lookRel(s.w.Root, path)+": 1 damaged lines: …")
}
