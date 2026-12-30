package state

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// Must-not 25: what stands after `--` is never read here.
func TestDriveSplit(t *testing.T) {
	series, snapshot, rest, ok := driveSplit([]string{"--snapshot", "s.md", "--series", "x", "--", "--series", "--", "d"})
	if !ok || series != "x" || snapshot != "s.md" || !slices.Equal(rest, []string{"--series", "--", "d"}) {
		t.Errorf("%q %q %q %v", series, snapshot, rest, ok)
	}
	for _, args := range [][]string{nil, {"--"}, {"d"}, {"--series"}, {"--series", "x"}, {"--series", "", "--", "d"}, {"--series", "x", "--series", "x", "--", "d"},
		{"--other", "--", "d"}, {"d", "--", "d"}, {"--series=x", "--", "d"}} {
		if _, _, _, ok := driveSplit(args); ok {
			t.Errorf("%q was taken", args)
		}
	}
}

// Must-not 23: a stop is a row, and an exit that says no state never reads as one.
func TestDriveCycle(t *testing.T) {
	state := func(exit int, state string) base.Result {
		return base.Result{Exit: exit, Values: map[string]string{"state": state}}
	}
	for name, c := range map[string]struct {
		res       base.Result
		out, err  string
		row, want string
	}{
		"go on":                {state(0, "CONTINUE"), "a\nCONTINUE pass 2\n", "", "cycle-state exit=0 CONTINUE pass 2", "CONTINUE"},
		"a stop":               {state(1, "STALLED"), "STALLED at 3\n\n", "e\n", "cycle-state exit=1 STALLED at 3 | e", "STALLED"},
		"a name with the word": {state(1, "STALLED"), "x-STALLED-p3.md\n", "", "cycle-state exit=1 STALLED x-STALLED-p3.md", "STALLED"},
		"the state unprinted":  {state(1, "STALLED"), "", "", "cycle-state exit=1 STALLED", "STALLED"},
		"could not run":        {base.Result{Exit: 2}, "", "x: not built\n", "cycle-state exit=2 x: not built", "none"},
		"looked twice": {base.Result{Exit: 2}, "", "x: a: shut\nx: judged once more\nx: a: shut\n",
			"cycle-state exit=2 x: a: shut | x: judged once more", "none"},
		"a stop, a file unread": {base.Result{Exit: 1, Values: map[string]string{"state": "STALLED", "unjudged": "M\tlegacy\nREAD\tunreadable"}}, "STALLED\tx-p3.md\n", "e\n",
			"cycle-state exit=1 STALLED x-p3.md unjudged=M:legacy,READ:unreadable | e", "STALLED"},
		"a stop, the ledger unread": {base.Result{Exit: 1, Values: map[string]string{"state": "STALLED", "unjudged": "ATTESTATION\tunreadable"}}, "STALLED\tx-p3.md\n", "e\n",
			"cycle-state exit=1 STALLED x-p3.md unjudged=ATTESTATION:unreadable | e", "STALLED"},
		"an arm unjudged": {base.Result{Values: map[string]string{"state": "CONTINUE", "unjudged": "M\tREAD\nSPREAD\tlegacy"}}, "CONTINUE\tx-p3.md\n", "e\n",
			"cycle-state exit=0 CONTINUE x-p3.md unjudged=M:READ,SPREAD:legacy", "CONTINUE"},
		"silent":              {base.Result{Exit: 2}, "", "", "cycle-state exit=2 no state was given", "none"},
		"exit 0 and no state": {base.Result{}, "fine\n", "", "cycle-state exit=0 fine", "none"},
		"skipped":             {base.Result{Status: "SKIP", Reason: "no series"}, "", "", "cycle-state exit=0 SKIP no series", "skipped"},
		"refused, yet counted": {base.Result{Exit: 1, Values: map[string]string{"state": "UNFILLED", "outcome": "unadjudicable", "fix": "do this"}}, "UNFILLED\tx-p2.md\tdo this\n", "",
			"cycle-state exit=1 UNFILLED x-p2.md do this outcome=unadjudicable", "UNFILLED"},
		"a reason": {base.Result{Exit: 1, Findings: []base.Finding{{Path: "x-p1.md", Text: "no counts"}, {Path: "y", Text: "z"}}}, "", "",
			"cycle-state exit=1 no state was given: " + base.FindingLine(base.Finding{Path: "x-p1.md", Text: "no counts"}) + " | " + base.FindingLine(base.Finding{Path: "y", Text: "z"}), "none"},
	} {
		if row, got := driveCycle(c.res, []byte(c.out), []byte(c.err)); row != c.row || got != c.want {
			t.Errorf("%s: %q %q", name, row, got)
		}
	}
}

// Must-not 28: a brief only for a routed finding, and an item nobody could assess is no passed item.
func TestDriveNext(t *testing.T) {
	item := func(text string, cross bool) record.JoinPlanItem {
		return record.JoinPlanItem{Text: text, Cross: cross}
	}
	for name, c := range map[string]struct {
		plan       record.JoinPlan
		next       string
		unassessed int
	}{
		"nothing":             {record.JoinPlan{}, "none", 0},
		"a lane":              {record.JoinPlan{LaneItems: []record.JoinPlanItem{item("a", false)}}, "lanes", 0},
		"a lane of no item":   {record.JoinPlan{Lane: []record.JoinPlanLane{{N: 1}}}, "lanes", 0},
		"a fan-in":            {record.JoinPlan{Fanin: []record.JoinPlanItem{item("a", false)}}, "lanes", 0},
		"routed in a lane":    {record.JoinPlan{LaneItems: []record.JoinPlanItem{item("a", true), item("b", false)}}, "brief", 0},
		"routed in a fan-in":  {record.JoinPlan{LaneItems: []record.JoinPlanItem{item("a", false)}, Fanin: []record.JoinPlanItem{item("b", true)}}, "brief", 0},
		"unassessed":          {record.JoinPlan{Fanin: []record.JoinPlanItem{item("a UNASSESSED x", false)}}, "lanes", 1},
		"a lane not read":     {record.JoinPlan{Unread: []string{"LANE: x"}}, "unread", 0},
		"beside a good lane":  {record.JoinPlan{Unread: []string{"LANE: x"}, Lane: []record.JoinPlanLane{{N: 1}}}, "unread", 0},
		"beside a routed one": {record.JoinPlan{Unread: []string{"LANE: x"}, LaneItems: []record.JoinPlanItem{item("a", true)}}, "unread", 0},
		"unassessed edges":    {record.JoinPlan{Edges: "UNASSESSED x"}, "lanes", 1},
	} {
		if next, n := driveNext(c.plan); next != c.next || n != c.unassessed {
			t.Errorf("%s: %s %d", name, next, n)
		}
	}
}

func TestDriveActivity(t *testing.T) {
	got := driveActivity("T", "merged", "d", "r\n.md", driveMergeFacts, map[string]string{"major": "1", "verdict": "V", "other": "x"}, "e")
	if got != "T merged round d: r .md verdict=V major=1 e" {
		t.Error(got)
	}
}

func driveUnder(s *scene) *lookRun {
	s.t.Helper()
	l, res, stop := driveStart(s.w, DriveMergeVerb)
	if stop {
		s.t.Fatalf("no start: %+v", res)
	}
	return l
}

// Must-not 19, 22, 24: with the record written, whatever is missing after it is a row, and the exit stays 0.
func TestDriveReportRows(t *testing.T) {
	s := sceneNew(t)
	report := func(res base.Result, r driveRound) (string, base.Result) {
		s.t.Helper()
		had := len(s.c.Stdout())
		out := driveUnder(s).report(res, r)
		if out.Exit != 0 {
			t.Errorf("exit %d", out.Exit)
		}
		return s.c.Stdout()[had:], out
	}
	out, _ := report(base.Result{}, driveRound{Word: "merged"})
	if out != "NO-RECORD-LINE drive merge ended well and named no record; no digest, nothing written\n" {
		t.Errorf("%q", out)
	}
	given := map[string]string{"record": scenePlanning + "/s9/stories-repair-p1.md", "parts": "1"}
	out, res := report(base.Result{Values: given, Findings: []base.Finding{{}}}, driveRound{Word: "joined", Facts: driveJoinFacts, Join: true})
	s.has(out, "PLAN-NOT-WRITTEN …", "ABSENT digest of …", "SKIPPED cycle-state …", "SNAPSHOT-NOT-WRITTEN no snapshot at …")
	s.hasNot(out, "NEXT")
	s.values(res, map[string]string{"digest": "absent", "next": "none", "snapshot": "not-written", "parts": "1"})
	if !strings.HasSuffix(res.Values["shard_dir"], "/s9/shards/stories-repair-p1") || len(res.Findings) != 1 || len(given) != 2 {
		t.Errorf("%+v, given %v", res, given)
	}
	out, _ = report(base.Result{Values: given}, driveRound{Word: "merged", Series: "x", Elicitation: true, Unchanged: true})
	s.has(out, "SKIPPED cycle-state (an elicitation round …", "SNAPSHOT-UNCHANGED (re-run)")

	// The plan decides what comes next.
	dir := scenePlanning + "/s9/shards/stories-repair-p1"
	next := func(plan string) string {
		given["plan_file"] = s.put(dir+"/.join-plan", plan)
		out, _ := report(base.Result{Values: given}, driveRound{Word: "joined", Join: true, Dir: s.abs(dir)})
		return out
	}
	s.hasNot(next("JOINED: r (1 parts, 1 writers)\n"), "NEXT")
	const head = "JOINED: r (1 parts, 1 writers)\n" + record.JoinPlanLaneWord + "1 files: a.md\n" + record.JoinPlanLaneItemWord
	out = next(head + "1 fix a.md\n")
	s.has(out, "SNAPSHOT-NOT-WRITTEN …", "NEXT dispatch the lanes and fan-in from "+dir+"/.join-plan; it names no CROSS: item, so there is no brief to write")
	s.hasNot(out, "brief for", "UNASSESSED")
	s.has(next(head+"1 a.md UNASSESSED: no reader\n"), "NEXT dispatch …", "UNASSESSED 1 items of "+dir+"/.join-plan could not be assessed; none of them is passed")
	for _, good := range []string{"", record.JoinPlanLaneItemWord + "1 fix a.md\n", record.JoinPlanLaneItemWord + "1 " + record.JoinPlanCrossWord + "1.md-F-1 x\n"} {
		out = next("JOINED: r (1 parts, 1 writers)\n" + record.JoinPlanLaneWord + "99999999999999999999 files: a.md\n" + record.JoinPlanLaneItemWord + "1x F-1 a\n" + good)
		s.has(out, "NEXT nothing is dealt from "+dir+"/.join-plan: 2 of its lines name a lane that cannot be read; run scripts/ai-dlc/go/ai-dlc round join <the arguments of this round's join> again or repair the plan")
		s.hasNot(out, "NEXT dispatch", round.BriefCrossVerb)
	}
	s.has(next(head+"1 "+record.JoinPlanCrossWord+"1.md-F-1 x\n"),
		"NEXT "+sceneProgram+" "+round.BriefCrossVerb+" <the arguments of this round's first run> --plan-file "+s.abs(dir)+"/.join-plan")
}

// The command a lane round's brief prints and the one a join prints for the next brief are verbs of the program.
func TestDriveNamesOfTheBriefs(t *testing.T) {
	if round.BriefDriveJoinCommand != DriveJoinVerb {
		t.Errorf("the brief prints %q, the verb is %q", round.BriefDriveJoinCommand, DriveJoinVerb)
	}
	found := map[string]bool{}
	for _, v := range base.Verbs() {
		found[v.Name] = true
	}
	for _, name := range []string{round.BriefDriveJoinCommand, round.BriefCrossVerb} {
		if !found[name] {
			t.Errorf("%q is no verb", name)
		}
	}
}
