package round

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const tBriefFindHead = "Apply ALL of these findings; read each finding's full text in its source file, in `offset`/`limit` chunks of at most 16 KB; when a chunk is refused for size, halve its limit (the token is `<file>#<id>`):"

// tBriefRepair seeds a files-axis repair on top of tBriefFiles: one part with a finding and one cross
// finding. It answers the repair directory, the out directory, the cross token and the arguments.
func tBriefRepair(t *testing.T, w base.World) (rd, out, cross string, args []string) {
	t.Helper()
	for rel, text := range tBriefRepairText() {
		tWaitPut(t, w, rel, text)
	}
	return tBriefRepairAsk()
}

// tBriefRepairText is what tBriefRepair writes, by path from the project root.
func tBriefRepairText() map[string]string {
	_, _, cross, _ := tBriefRepairAsk()
	files := tBriefFilesText()
	files["in/find/1.txt"] = tBriefShards("stories-p1") + "/1.md#F-1 the gap\n\n"
	files["in/find/cross.txt"] = cross + " the seam\n"
	return files
}

// tBriefRepairAsk is what tBriefRepair answers.
func tBriefRepairAsk() (rd, out, cross string, args []string) {
	rd, out = tBriefShards("stories-repair-p1"), tBriefRounds("r1")
	cross = tBriefShards("stories-p1") + "/cross.md#F-9"
	args = []string{"--axis", "files", "--sprint", tBriefSprint, "--artifact", "stories", "--pass", "1", "--shard-dir", rd,
		"--map", "in/map.tsv", "--findings-dir", "in/find", "--out-dir", out, "--subject-dir", "stories"}
	return rd, out, cross, args
}

// tBriefRuledMade is an installed project holding the files of tBriefRepair and the rulebook, committed at second 1000;
// tBriefSeatedMade goes on to commit one seat of step stories at second 1200, and tBriefMarkedMade one marked seat
// of step prd.
var tBriefRuledMade, tBriefSeatedMade, tBriefMarkedMade = tBriefSeatState("", ""), tBriefSeatState("stories-pm-1.md", "# pm 1\n"),
	tBriefSeatState("prd-pm-1.md", "# pm 1\n\n"+waitMarkLine(WaitSeatToken, "prd pm 1", strings.Repeat("0123456789abcdef", 4), WaitFindingsField+"1")+"\n")

func tBriefSeatState(seat, text string) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		w := m.World
		commit := func(at int, files map[string]string) error {
			for path, text := range files {
				if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
					return err
				}
				if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
					return err
				}
			}
			if err := joinSeatTestGit(w, at, "add", "-A"); err != nil {
				return err
			}
			return joinSeatTestGit(w, at, "commit", "-q", "--allow-empty", "-m", "x")
		}
		ruled := map[string]string{w.Root + "/" + joinSeatRulebook: "x\nThe " + joinSeatRowToken + ".\n"}
		for rel, text := range tBriefRepairText() {
			ruled[w.Root+"/"+rel] = text
		}
		if err := commit(1000, ruled); err != nil || seat == "" {
			return err
		}
		return commit(1200, map[string]string{record.OutputPath(w, joinSeatParty+"/s7") + "/" + seat: text})
	}, basetest.Installed())
}

// tBriefSeatScene is the seat scene in a copy of tBriefSeatedMade, for a test that commits nothing more.
func tBriefSeatScene(t *testing.T) *joinSeatScene {
	t.Helper()
	w, _, _ := tBriefSeatedMade.Copy(t)
	return &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
}

// tBriefMarkedScene is the seat scene in a copy of tBriefMarkedMade, for a test that commits nothing more.
func tBriefMarkedScene(t *testing.T) *joinSeatScene {
	t.Helper()
	w, _, _ := tBriefMarkedMade.Copy(t)
	return &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
}

// tBriefRuledSceneToChange is the seat scene in a copy of tBriefRuledMade, for a test that then commits.
func tBriefRuledSceneToChange(t *testing.T) *joinSeatScene {
	t.Helper()
	w, _, _ := tBriefRuledMade.CopyToChange(t, basetest.OnlyThisTest)
	return &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
}

func TestBriefRepairWritesAPartBriefAndRoutesTheCrossFinding(t *testing.T) {
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		tBriefCurrent(t, false)
		rd, out, cross, args := tBriefRepair(t, w)
		r := BriefRepair(w, args)
		if r.Exit != 0 || r.Values[BriefValueBriefs] != "1" {
			t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
		}
		role := tBriefRoleFile("remediator")
		mark := tBriefEngine(w) + "/go/ai-dlc round mark " + rd + "/1.md stories remediator 1 findings=<n>"
		want := "You are one shard of the AI/DLC stories repair (sprint 7, files axis, pass 1). FIRST action: Read " + role + " (whole file, " + tBriefChunks + "; when a chunk is refused for size, halve its limit) and follow it exactly." +
			"\n\nDeliverable: " + rd + "/1.md\nshard: 1/2 a.md\nrole: remediator\n<lead engine>: " + tBriefEngine(w) + "\n\nSubject: ONE story file, stories/a.md. " + tBriefFindHead + "\n" +
			tBriefShards("stories-p1") + "/1.md#F-1 the gap" +
			"\n\nEdit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path.\n" +
			"Write your part record EARLY and grow it as you work: its header first, then each entry as soon as that finding is applied; the lead's `--complete` beat reads a part that never grows as not delivered.\n" +
			"When you have finished, and only then, close your record with ONE Bash call: `" + mark + "`, where <n> is the number of entries in your record. Never write its closing line yourself and never edit the record after that call.\n"
		if got := tWaitRead(t, filepath.Join(w.Root, out, "1.brief")); got != want {
			t.Errorf("1.brief:\n%s\nwant:\n%s", got, want)
		}
		join := WaitCommand(WaitVerb, "--complete", rd+"/1.md")
		if got := tWaitRead(t, filepath.Join(w.Root, out, "join.cmd")); got != join+"\n" {
			t.Errorf("join.cmd %q, want %q", got, join+"\n")
		}
		route := record.JoinPartitionHeader + "\nserial\t" + cross + "\t-\n"
		if got := tWaitRead(t, filepath.Join(w.Root, record.JoinPartitionPath(rd))); got != route {
			t.Errorf("route file %q, want %q", got, route)
		}
		wantOut := "cross: in/find/cross.txt is routed through " + record.JoinPartitionPath(rd) + " (1 row(s) added, files -); after this join prints PLAN-FILE: run `" + briefProgram + " " + BriefCrossVerb + "` with these arguments and --plan-file " + record.JoinPlanPath(rd) + "\n" +
			BriefRepairVerb + ": wrote 1 brief(s) under " + out + "\njoin: " + join + "\ndispatch prompts, one per brief:\n" +
			tBriefContract("remediator") + "role: remediator\nBrief: " + out + "/1.brief\nRead that brief file whole and follow it.\n\n"
		if got := c.Stdout(); got != wantOut {
			t.Errorf("printed:\n%s\nwant:\n%s", got, wantOut)
		}
		if _, err := os.Stat(filepath.Join(w.Root, out, "2.brief")); err == nil {
			t.Errorf("a part with no finding got a brief")
		}
		// A second run routes nothing twice.
		if r := BriefRepair(w, args); r.Exit != 0 {
			t.Fatalf("second run: exit %d: %s", r.Exit, c.Stderr())
		}
		if got := tWaitRead(t, filepath.Join(w.Root, record.JoinPartitionPath(rd))); got != route {
			t.Errorf("route file after a second run %q, want %q", got, route)
		}
		if !strings.Contains(c.Stdout(), "(0 row(s) added, files -)") {
			t.Errorf("the second run does not say it added no row:\n%s", c.Stdout())
		}
	})
}

func TestBriefRepairRefusesBeforeItWrites(t *testing.T) {
	rows := []struct {
		name string
		seed func(t *testing.T, w base.World, rd, cross string)
		args func(args []string) []string
		exit int
		word string
	}{
		{"a findings file no ordinal names", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/find/9.txt", "x#F-1\n") }, nil, 1, BriefRefusedFindings},
		{"a findings file named by another spelling", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/find/01.txt", "x#F-1\n") }, nil, 1, BriefRefusedFindings},
		{"a cross finding a part lists too", func(t *testing.T, w base.World, _, cross string) {
			tWaitPut(t, w, "in/find/2.txt", "other/"+filepath.Base(cross)+" again\n")
		}, nil, 1, BriefRefusedOwner},
		{"no part with a finding", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/find/1.txt", "") }, nil, 1, BriefRefusedEmpty},
		{"a route file with another header", func(t *testing.T, w base.World, rd, _ string) {
			tWaitPut(t, w, record.JoinPartitionPath(rd), "# other\n")
		}, nil, 1, BriefRefusedRouteFile},
		{"a cross token that is no route key", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/find/cross.txt", "no-key\n") }, nil, 1, BriefRefusedRouteFile},
		{"a findings file with a NUL byte", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/find/1.txt", "a\x00b\n") }, nil, 2, ""},
		{"no findings directory", nil, func(a []string) []string { return tBriefSet(a, "--findings-dir", "in/absent") }, 2, ""},
		{"a map row with too few fields", func(t *testing.T, w base.World, _, _ string) { tWaitPut(t, w, "in/map.tsv", "1\n") }, nil, 1, BriefRefusedMapRow},
		{"a party repair of a step that is no step name", nil, func(a []string) []string { return tBriefSet(a, "--artifact", "prd.v2-party") }, 1, BriefRefusedSeatRows},
		{"a party repair of a sprint spelled with a zero", nil, func(a []string) []string {
			rd := strings.Replace(tBriefShards("stories-repair-p1"), "/s"+tBriefSprint+"/", "/s0"+tBriefSprint+"/", 1)
			return tBriefSet(tBriefSet(tBriefSet(a, "--artifact", "stories-party"), "--sprint", "0"+tBriefSprint), "--shard-dir", rd)
		}, 2, ""},
		{"a party repair of a sprint no number holds", nil, func(a []string) []string {
			n := "99999999999999999999"
			rd := strings.Replace(tBriefShards("stories-repair-p1"), "/s"+tBriefSprint+"/", "/s"+n+"/", 1)
			return tBriefSet(tBriefSet(tBriefSet(a, "--artifact", "stories-party"), "--sprint", n), "--shard-dir", rd)
		}, 2, ""},
		{"a flag of the review", nil, func(a []string) []string { return append(a, "--focus", "in/focus.txt") }, 2, ""},
		{"the second run's flag", nil, func(a []string) []string { return append(a, "--plan-file", "x") }, 2, ""},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t)
			tBriefCurrent(t, false)
			rd, _, cross, args := tBriefRepair(t, w)
			if row.seed != nil {
				row.seed(t, w, rd, cross)
			}
			if row.args != nil {
				args = row.args(args)
			}
			before := tWaitTree(t, w)
			tBriefRefused(t, row.name, BriefRepair(w, args), row.exit, row.word)
			tWaitSameTree(t, row.name, before, tWaitTree(t, w))
			if c.Stdout() != "" {
				t.Errorf("a refused run printed:\n%s", c.Stdout())
			}
		})
	}
}

func TestBriefRepairOfSectionsJoinsTheMapToTheSplit(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	rd := tBriefShards("prd-repair-p1")
	tWaitPut(t, w, "in/prd.md", "# P\n\n## One\n\ntext\n\n## Two\n\ntext\n")
	tWaitPut(t, w, "in/map.tsv", "1\t1\t5\tOne\n2\t6\t9\tTwo\n")
	tWaitPut(t, w, "in/find/2.txt", "x/2.md#F-1\n")
	args := []string{"--axis", "sections", "--sprint", tBriefSprint, "--artifact", "prd", "--pass", "1", "--shard-dir", rd,
		"--map", "in/map.tsv", "--findings-dir", "in/find", "--out-dir", out, "--doc", "in/prd.md"}
	before := tWaitTree(t, w)
	tBriefRefused(t, "no split", BriefRepair(w, args), 1, BriefRefusedSplit)
	tWaitSameTree(t, "no split", before, tWaitTree(t, w))
	manifest := rd + "/sections/." + "manifest"
	tWaitPut(t, w, manifest, "part\t1\t1\t5\tOne\npart\t2\t6\t8\tTwo\n")
	tWaitPut(t, w, rd+"/sections/2.md", "## Two\n")
	before = tWaitTree(t, w)
	tBriefRefused(t, "another span", BriefRepair(w, args), 1, BriefRefusedSplit)
	tWaitSameTree(t, "another span", before, tWaitTree(t, w))
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
	// The split the map names: the part is sent to its own copy, by the map's lines.
	tWaitPut(t, w, manifest, "part\t1\t1\t5\tOne\npart\t2\t6\t9\tTwo\n")
	if r := BriefRepair(w, args); r.Exit != 0 || r.Values[BriefValueBriefs] != "1" {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
	}
	brief := tWaitRead(t, filepath.Join(w.Root, out, "2.brief"))
	for _, want := range []string{
		"\nDeliverable: " + rd + "/2.md\nshard: 2/2 Two\nrole: remediator\n<lead engine>: " + tBriefEngine(w) + "\n\nYour part: lines 6-9 of in/prd.md, split into your section file " + rd + "/sections/2.md. Edit ONLY that section file, never in/prd.md. A finding's document line L is line L-6+1 of your section file.",
		"\nx/2.md#F-1\n\nEdit with Write or Edit, never Bash.",
		" " + rd + "/2.md " + WaitStepWord(rd) + " remediator 2 findings=<n>`",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief does not hold %q:\n%s", want, brief)
		}
	}
}

// tBriefPlan writes the plan a parallel join leaves in a repair directory.
func tBriefPlan(t *testing.T, w base.World, rd string, lines ...string) string {
	t.Helper()
	tWaitPut(t, w, record.JoinPlanPath(rd), strings.Join(lines, "\n")+"\n")
	return record.JoinPlanPath(rd)
}

func TestBriefCrossWritesTheNoteAndNothingElse(t *testing.T) {
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		tBriefCurrent(t, false)
		rd, out, cross, args := tBriefRepair(t, w)
		plan := tBriefPlan(t, w, rd, "JOINED: "+rd+"/joined.md parts 1", "LANE-ARTIFACT: stories-lane --pass 2", "LANE-ARTIFACT-PATH: stories/lane.md",
			"LANE: 1 files: stories/a.md parts: 1", "LANE-ITEM: 1 CROSS: "+cross+" files: -")
		before := tWaitTree(t, w)
		r := BriefCross(w, append(args, "--plan-file", plan))
		if r.Exit != 0 {
			t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
		}
		after := tWaitTree(t, w)
		for p := range after {
			if _, was := before[p]; !was && !strings.HasSuffix(p, "/") && p != filepath.Join(w.Root, out, "cross.brief") {
				t.Errorf("the run wrote %s", p)
			}
		}
		note := tWaitRead(t, filepath.Join(w.Root, out, "cross.brief"))
		for _, want := range []string{
			"CROSS NOTE of the AI/DLC stories repair (sprint 7, files axis, pass 2): append this text to the brief of every lane remediator",
			"These cross findings are listed in in/find/cross.txt:\n" + cross + " the seam\n\nThe cross findings were written against the bytes from BEFORE the parallel part repairs, and the lane remediators' edits come after those: they are two rounds of edits stale. Before applying a CROSS item, run `" + briefProgram + " derivation check <file-or-dir>...` on each source file",
			"so the join's CROSS-OPEN report closes it.\n",
		} {
			if !strings.Contains(note, want) {
				t.Errorf("the note does not hold %q:\n%s", want, note)
			}
		}
		wantOut := BriefCrossVerb + ": wrote cross.brief (the CROSS NOTE for the lane and fan-in briefs of the round stories-lane --pass 2) under " + out + "\n" +
			"lane join: " + briefProgram + " drive join -- --sprint 7 --artifact stories-lane --pass 2 --artifact-path stories/lane.md --since <ISO> --until <ISO>\n"
		if got := c.Stdout(); got != wantOut {
			t.Errorf("printed:\n%s\nwant:\n%s", got, wantOut)
		}
	})
}

// A plan item whose worklist was not assessed is work still to dispatch: a lane's opens the lane round as any
// lane item does, and the fan-in's leaves the note written.
func TestBriefCrossCountsAPlanItemThatWasNotAssessed(t *testing.T) {
	const not = "WORKLIST UNASSESSED: exit 2: ERROR: no worklist"
	rows := []struct {
		name string
		item string
		lane bool
	}{
		{"a lane's item", "LANE-ITEM: 1 " + not, true},
		{"the fan-in's item", "FANIN: " + not, false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t)
			tBriefCurrent(t, false)
			rd, out, cross, args := tBriefRepair(t, w)
			plan := tBriefPlan(t, w, rd, "LANE-ARTIFACT: stories-lane --pass 2", "LANE-ARTIFACT-PATH: stories/lane.md",
				"LANE: 1 files: stories/a.md parts: 1", row.item, "FANIN: CROSS: "+cross+" files: -")
			if r := BriefCross(w, append(args, "--plan-file", plan)); r.Exit != 0 {
				t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
			}
			note := tWaitRead(t, filepath.Join(w.Root, out, "cross.brief"))
			if got := strings.Contains(note, "they are two rounds of edits stale"); got != row.lane {
				t.Errorf("the note counts a lane item: %v, want %v:\n%s", got, row.lane, note)
			}
			if got := strings.Contains(note, "the plan lists no lane item"); got == row.lane {
				t.Errorf("the note says no lane item: %v:\n%s", got, note)
			}
			if got := strings.Contains(c.Stdout(), "\nlane join: "+briefProgram+" drive join -- --sprint 7 --artifact stories-lane --pass 2 "); got != row.lane {
				t.Errorf("the lane join line is printed: %v, want %v:\n%s", got, row.lane, c.Stdout())
			}
		})
	}
}

func TestBriefCrossRefusesAPlanThatDoesNotOwnEachFindingOnce(t *testing.T) {
	lane := "LANE-ARTIFACT: stories-lane --pass 2"
	rows := []struct {
		name  string
		lines func(cross string) []string
		seed  func(t *testing.T, w base.World)
		exit  int
		word  string
	}{
		{"no lane round", func(cross string) []string { return []string{"FANIN: CROSS: " + cross + " files: -"} }, nil, 1, BriefRefusedPlan},
		{"a pass that is no number", func(cross string) []string {
			return []string{"LANE-ARTIFACT: stories-lane --pass two", "FANIN: CROSS: " + cross + " files: -"}
		}, nil, 1, BriefRefusedPlan},
		{"no owner", func(string) []string { return []string{lane, "FANIN: CROSS: other/cross.md#F-1 files: -"} }, nil, 1, BriefRefusedPlan},
		{"a lane line whose number cannot be read", func(cross string) []string {
			return []string{lane, "LANE: one files: stories/a.md parts: 1", "FANIN: CROSS: " + cross + " files: -"}
		}, nil, 1, BriefRefusedPlan},
		{"two owners", func(cross string) []string {
			return []string{lane, "LANE-ITEM: 1 CROSS: " + cross + " files: -", "FANIN: CROSS: x/" + filepath.Base(cross) + " files: -"}
		}, nil, 1, BriefRefusedPlan},
		{"a lane line cut by a tab", func(cross string) []string {
			return []string{"LANE-ARTIFACT:\tstories-lane --pass 2", "FANIN: CROSS: " + cross + " files: -"}
		}, nil, 1, BriefRefusedPlan},
		{"an item line cut by two spaces", func(cross string) []string {
			return []string{lane, "FANIN:  CROSS: " + cross + " files: -"}
		}, nil, 1, BriefRefusedPlan},
		{"no cross finding", func(cross string) []string { return []string{lane, "FANIN: CROSS: " + cross + " files: -"} },
			func(t *testing.T, w base.World) { tWaitPut(t, w, "in/find/cross.txt", "") }, 1, BriefRefusedEmpty},
		{"a cross finding a part lists too", func(cross string) []string { return []string{lane, "FANIN: CROSS: " + cross + " files: -"} },
			func(t *testing.T, w base.World) {
				tWaitPut(t, w, "in/find/2.txt", "elsewhere/cross.md#F-9\n")
			}, 1, BriefRefusedOwner},
		{"a findings file no ordinal names", func(cross string) []string { return []string{lane, "FANIN: CROSS: " + cross + " files: -"} },
			func(t *testing.T, w base.World) { tWaitPut(t, w, "in/find/9.txt", "x#F-1\n") }, 1, BriefRefusedFindings},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t)
			tBriefCurrent(t, false)
			rd, _, cross, args := tBriefRepair(t, w)
			plan := tBriefPlan(t, w, rd, row.lines(cross)...)
			if row.seed != nil {
				row.seed(t, w)
			}
			before := tWaitTree(t, w)
			tBriefRefused(t, row.name, BriefCross(w, append(args, "--plan-file", plan)), row.exit, row.word)
			if said := c.Stderr(); row.name == "no owner" && !strings.Contains(said,
				"re-run `scripts/ai-dlc/go/ai-dlc round brief repair <the arguments of this round's first run>` and `scripts/ai-dlc/go/ai-dlc round join <the arguments of this round's join>`, or brief each") {
				t.Errorf("the way on: %s", said)
			}
			tWaitSameTree(t, row.name, before, tWaitTree(t, w))
			if c.Stdout() != "" {
				t.Errorf("a refused run printed:\n%s", c.Stdout())
			}
		})
	}
	w, _ := basetest.World(t)
	_, _, _, args := tBriefRepair(t, w)
	before := tWaitTree(t, w)
	tBriefRefused(t, "no plan file named", BriefCross(w, args), 2, "")
	tBriefRefused(t, "a plan file that is not there", BriefCross(w, append(args, "--plan-file", "in/absent")), 2, "")
	tWaitSameTree(t, "no plan", before, tWaitTree(t, w))
}

func TestBriefPartyRepairAsksTheJoinForItsSeats(t *testing.T) {
	s := joinSeatTestSceneToChange(t, basetest.BetweenRuns)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	party := tBriefSet(args, "--artifact", "stories-party")
	// A round whose seats the join does not judge is noted and repaired.
	s.seat("stories-pm-1.md", "# pm 1\n")
	if r := BriefRepair(w, tBriefSet(party, "--out-dir", tBriefRounds("r0"))); r.Exit != 0 || !strings.Contains(said.String(), "NOTE: SEAT-ROWS: SKIP") {
		t.Fatalf("a round the join skips: exit %d: %s", r.Exit, said.String())
	}
	// A seat that came after the rulebook's sentence and has no spawn row refuses the repair.
	s.rulebook()
	s.commit(1000)
	s.seat("stories-pm-cross.md", "# pm cross\n")
	s.commit(1200)
	said.Reset()
	before := tWaitTree(t, w)
	for _, verb := range []func(base.World, []string) base.Result{BriefRepair, func(w base.World, a []string) base.Result {
		return BriefCross(w, append(a, "--plan-file", "in/absent"))
	}} {
		tBriefRefused(t, "a seat with no spawn row", verb(w, party), 1, BriefRefusedSeatRows)
		if !strings.Contains(said.String(), "REFUSED: ") {
			t.Errorf("the join's refusal lines were not printed: %s", said.String())
		}
		tWaitSameTree(t, "a seat with no spawn row", before, tWaitTree(t, w))
		said.Reset()
	}
	// The same repair under an artifact that is no party's is not held to the seats.
	if r := BriefRepair(w, args); r.Exit != 0 {
		t.Errorf("a repair of no party round: exit %d: %s", r.Exit, said.String())
	}
}

// The step whose seats are checked is the one the cited seat files' markers carry, not the artifact's.
func TestBriefPartyRepairChecksTheStepItsCitedSeatsAreMarkedWith(t *testing.T) {
	s := tBriefMarkedScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepairAsk()
	party := tBriefSet(args, "--artifact", "stories-party")
	if step, marked := JoinSeatMarked([]byte(tWaitRead(t, s.seats+"/prd-pm-1.md"))); !marked || step != "prd" {
		t.Fatalf("the seat file does not end in a marker of step prd: %q %v", step, marked)
	}
	tWaitPut(t, w, "in/find/1.txt", "x/prd-pm-1.md#F-1 the gap\n")
	before := tWaitTree(t, w)
	tBriefRefused(t, "a cited seat of another step with no spawn row", BriefRepair(w, party), 1, BriefRefusedSeatRows)
	if !strings.Contains(said.String(), "the party repair of prd (sprint") {
		t.Errorf("the refusal does not name the cited seats' step: %s", said.String())
	}
	tWaitSameTree(t, "a cited seat of another step", before, tWaitTree(t, w))
}

// A party repair whose seats could not be checked is not written; the refusal names what could not be read.
func TestBriefPartyRepairIsNotWrittenWhenItsSeatsCouldNotBeChecked(t *testing.T) {
	scene := func(t *testing.T) (*joinSeatScene, base.World, *bytes.Buffer, []string) {
		s, said := joinSeatTestScene(t), &bytes.Buffer{}
		w := s.w
		w.Stderr = said
		tBriefCurrent(t, false)
		_, _, _, args := tBriefRepair(t, w)
		s.seat("prd-aa.md", "# aa\n")
		s.seat("prd-pm-1.md", "# pm 1\n\n"+waitMarkLine(WaitSeatToken, "prd pm 1", strings.Repeat("0123456789abcdef", 4), WaitFindingsField+"1")+"\n")
		tWaitPut(t, w, "in/find/1.txt", "x/prd-pm-1.md#F-1 the gap\n")
		tWaitPut(t, w, "in/find/9.txt", "x\n")
		return s, w, said, tBriefSet(args, "--artifact", "stories-party")
	}
	modes := []struct {
		name, path string
		mode       os.FileMode
		names      string
	}{
		{"a seat directory that is closed", "", 0, "prd-pm-1.md"},
		{"a seat directory that cannot be listed", "", 0o111, "cannot list the seat directory"},
		{"a cited seat file that cannot be read", "/prd-pm-1.md", 0, "cannot read the seat file"},
		{"a findings directory that cannot be listed", "find", 0o111, "cannot list --findings-dir"},
	}
	for _, row := range modes {
		t.Run(row.name, func(t *testing.T) {
			s, w, said, args := scene(t)
			at := s.seats + row.path
			if row.path == "find" {
				at = filepath.Join(w.Root, "in/find")
			}
			before := tWaitTree(t, w)
			st, err := os.Stat(at)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(at, st.Mode().Perm()) })
			if err := os.Chmod(at, row.mode); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadDir(at); err == nil {
				t.Skip("this user reads past the permission bits")
			}
			r := BriefRepair(w, args)
			if err := os.Chmod(at, st.Mode().Perm()); err != nil {
				t.Fatal(err)
			}
			tBriefRefused(t, row.name, r, 2, "")
			if !strings.Contains(said.String(), row.names) || strings.Contains(said.String(), "NOTE:") {
				t.Errorf("the refusal does not say %q alone: %s", row.names, said.String())
			}
			tWaitSameTree(t, row.name, before, tWaitTree(t, w))
		})
	}
	t.Run("a link that leads round to itself", func(t *testing.T) {
		s, w, said, args := scene(t)
		seats, err := filepath.Rel(w.Root, s.seats)
		if err != nil {
			t.Fatal(err)
		}
		for _, rel := range []string{"in/find/9.txt", seats + "/prd-pm-1.md", seats + "/prd-aa.md"} {
			tBriefUnlooked(t, w, rel, rel, said.String, func() base.Result { return BriefRepair(w, args) })
		}
	})
	t.Run("the join's own check", func(t *testing.T) {
		s := joinSeatTestScene(t)
		var said bytes.Buffer
		w := s.w
		w.Stderr = &said
		tBriefCurrent(t, false)
		_, _, _, args := tBriefRepair(t, w)
		s.seat("stories-pm-1.md", "# pm 1\n")
		before := tWaitTree(t, w)
		t.Cleanup(func() { os.Chmod(s.seats, 0o755) })
		if err := os.Chmod(s.seats, 0o111); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir(s.seats); err == nil {
			t.Skip("this user lists a directory with no read bit")
		}
		r := BriefRepair(w, tBriefSet(args, "--artifact", "stories-party"))
		if err := os.Chmod(s.seats, 0o755); err != nil {
			t.Fatal(err)
		}
		tBriefRefused(t, "a fault of the join's check", r, 2, "")
		if !strings.Contains(said.String(), "the seat records of step stories could not be checked") {
			t.Errorf("the refusal does not say why: %s", said.String())
		}
		tWaitSameTree(t, "a fault of the join's check", before, tWaitTree(t, w))
	})
}

// A spawn ledger that is there and cannot be read is no ground to write a party repair on.
func TestBriefPartyRepairIsNotWrittenOverALedgerThatCannotBeRead(t *testing.T) {
	s := tBriefSeatScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepairAsk()
	party := tBriefSet(args, "--artifact", "stories-party")
	ledger := record.SpawnLedgerPath(w)
	s.put(ledger, "")
	before := tWaitTree(t, w)
	if err := os.Chmod(ledger, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(ledger); err == nil {
		t.Skip("this user reads a file with no permission bit")
	}
	r := BriefRepair(w, party)
	if err := os.Chmod(ledger, 0o644); err != nil {
		t.Fatal(err)
	}
	tBriefRefused(t, "a ledger that cannot be read", r, 2, "")
	if !strings.Contains(said.String(), "is there and cannot be read") {
		t.Errorf("the refusal does not say why: %s", said.String())
	}
	tWaitSameTree(t, "a ledger that cannot be read", before, tWaitTree(t, w))
	// The same ledger, readable and with no row for the seat, refuses the repair by the join's rule.
	tBriefRefused(t, "a ledger with no row", BriefRepair(w, party), 1, BriefRefusedSeatRows)
	// The rulebook the seat rule is read from, there and unreadable, is the same ground.
	rules := filepath.Join(w.Root, joinSeatRulebook)
	if err := os.Chmod(rules, 0); err != nil {
		t.Fatal(err)
	}
	said.Reset()
	r = BriefRepair(w, party)
	if err := os.Chmod(rules, 0o644); err != nil {
		t.Fatal(err)
	}
	tBriefRefused(t, "a rulebook that cannot be read", r, 2, "")
	if !strings.Contains(said.String(), "is there and cannot be read") {
		t.Errorf("the refusal does not say why: %s", said.String())
	}
	tWaitSameTree(t, "a rulebook that cannot be read", before, tWaitTree(t, w))
}
