package checks

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func (a adjudTree) armed(nonce string, edit ...string) {
	a.t.Helper()
	text := `{"gate":"plan","gate_type":"planning","sprint":"4","step":"planning.md","nonce":"` + nonce + `","ts":"2030-01-02T03:00:00Z","judgment":["3"],"stories":[]}`
	a.putAbs(record.AdjudRunPath(a.w, nonce), strings.NewReplacer(edit...).Replace(text))
}

func (a adjudTree) at(ts string) {
	a.t.Helper()
	at, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		a.t.Fatal(err)
	}
	a.c.SetNow(at)
}

// judged is a whole earlier pass: its subjects recorded, its adjudicator started, its two parts written and
// merged. Checks 3, 5 and 6 pass and 7 fails.
func (a adjudTree) judged() {
	a.t.Helper()
	a.armed(adjudPrior)
	a.at("2030-01-02T01:00:10Z")
	a.want(a.run("subjects", "planning", adjudPrior), 0, "attested: yes")
	line := func(id, verdict string) string { return adjudPartLine(id, verdict, adjudNow, adjudPrior) }
	one := a.part(adjudPrior, 1, 2, line("3", "PASS"), line("5", "PASS"))
	two := a.part(adjudPrior, 2, 2, line("6", "PASS"), line("7", "FAIL"))
	a.sealed(one, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T01:01:00Z")
	a.sealed(two, "a1123456789abcdef", "u2", "gate-adjudicator", "2030-01-02T01:01:30Z")
	a.at("2030-01-02T01:10:00Z")
	a.want(a.run("merge", a.mergeArgs(adjudPrior, one, two)...), 0, "MERGED")
	a.at("2030-01-02T03:00:10Z")
	a.armed(adjudNow)
}

func (a adjudTree) plans(want string) {
	a.t.Helper()
	r := a.run("carry-plan", "planning", adjudNow)
	if r.Exit != 0 || string(r.Printed) != want {
		a.t.Errorf("the plan: exit %d %q %q, want %q", r.Exit, r.Printed, r.PrintedErr, want)
	}
}

func adjudAllJudged(why string) string {
	return "ADJUDICATE 3 CARRY-REFUSED-CHECK\nADJUDICATE 5 " + why + "\nADJUDICATE 6 " + why + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 4\n"
}

const adjudCarryNone = "CARRY none\nUNCARRIED-COUNT 4\n"

func TestAdjudSubjects(t *testing.T) {
	a := newAdjudTree(t)
	path := record.AdjudSubjectsPath(a.w, adjudNow)
	a.want(a.run("subjects", "planning", adjudNow), 2, "SUBJECTS-NO-ARMS")
	a.armed(adjudNow, `"planning"`, `"story"`)
	a.want(a.run("subjects", "planning", adjudNow), 2, "SUBJECTS-NO-ARMS")
	a.armed(adjudNow)
	a.want(a.run("subjects", "implementation", "implementation-"+adjudT1), 2, "SUBJECTS-IMPLEMENTATION")
	a.want(a.run("subjects", "planning", "story-"+adjudT1), 2, "SUBJECTS-NONCE")
	r := a.run("subjects", "planning", adjudNow)
	if r.Exit != 0 || r.Values["outcome"] != "recorded" || r.Values["attested"] != "yes" {
		t.Fatalf("the first run: %+v", r)
	}
	s, err := record.AdjudSubjectsRead(a.w, path)
	if err != nil || len(s.Combined) != 2 || s.Combined["5"] != s.Combined["6"] || len(s.Combined["5"]) != 64 {
		t.Errorf("the record: %+v %v", s, err)
	}
	var files []string
	for _, f := range s.Files {
		files = append(files, f.Path)
	}
	if want := []string{"core/schemas/gate-adjudication-verdict.json", adjudMapAt, "notes/plan-4/a.md"}; !slices.Equal(files, want) {
		t.Errorf("the files: %q", files) // notes/run-4.md is excluded
	}
	first, _ := os.ReadFile(path)
	ledger, _ := os.ReadFile(record.OutputDir(a.w) + "/planning-artifacts/.artifact-writes.jsonl")
	a.put("notes/plan-4/a.md", "changed\n")
	if r := a.run("subjects", "planning", adjudNow); r.Exit != 0 || r.Values["outcome"] != "already-recorded" || r.Values["attested"] != "yes" {
		t.Errorf("the second run: %+v", r)
	}
	again, _ := os.ReadFile(path)
	rows, _ := os.ReadFile(record.OutputDir(a.w) + "/planning-artifacts/.artifact-writes.jsonl")
	if string(again) != string(first) || string(rows) != string(ledger) || len(ledger) == 0 {
		t.Error("the second run wrote the record or a seal row")
	}
	a.putAbs(path, string(first)+"\n")
	if r := a.run("subjects", "planning", adjudNow); r.Values["attested"] != "no" {
		t.Errorf("a record other bytes stand in: %+v", r)
	}
}

func TestAdjudCarry(t *testing.T) {
	a := newAdjudTree(t)
	a.judged()
	a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
	want := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
	a.plans(want)
	path := record.AdjudCarryPath(a.w, adjudNow)
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := os.ReadFile(record.OutputDir(a.w) + "/planning-artifacts/.artifact-writes.jsonl")
	a.plans(strings.NewReplacer("CARRY-REFUSED-CHECK", "CARRY-RECORDED", "NOT-DECLARED", "CARRY-RECORDED").Replace(want))
	if again, _ := os.ReadFile(path); string(again) != string(first) || len(rows) == 0 {
		t.Error("a second plan changed the first")
	}
	if now, _ := os.ReadFile(record.OutputDir(a.w) + "/planning-artifacts/.artifact-writes.jsonl"); string(now) != string(rows) {
		t.Error("a second plan left a seal row")
	}

	if r := a.run("expected", "planning", "--shard", "1/1", "--nonce", adjudNow); string(r.Printed) != "3\n7\n" {
		t.Errorf("the checks left: %+v", r)
	}
	a.want(a.run("expected", "planning", "--shard", "1/3", "--nonce", adjudNow), 2, "2 checks")

	part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	a.put("notes/plan-4/a.md", "changed\n")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 2, "CARRY-SUBJECT-MOVED")
	a.put("notes/plan-4/a.md", "plan\n")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 0, "MERGED")
	vp := record.AdjudVerdictPath(a.w, adjudNow)
	v, err := record.AdjudVerdictRead(a.w, vp)
	if err != nil || !slices.Equal(v.Carried.Checks, []string{"5", "6"}) || !v.Verdicts[1].Evidence.Is("carried from "+adjudPrior+", subjects unchanged: seen 5") {
		t.Errorf("the merged verdict: %+v %v", v, err)
	}
	a.want(a.run("verdict", "planning", vp), 0, "PASS")

	// The close asks everything again.
	good := string(v.Data)
	for _, k := range []struct {
		name string
		do   func()
		says string
	}{
		{"a row that lost its origin", func() { a.putAbs(vp, strings.Replace(good, "carried from "+adjudPrior+", ", "", 1)) }, "CARRY-ROW"},
		{"a carried check that fails", func() {
			a.putAbs(vp, strings.Replace(good, `"check_id": "5",
      "verdict": "PASS"`, `"check_id": "5",
      "verdict": "FAIL"`, 1))
		}, "CARRY-ROW"},
		{"a run record of another gate type", func() { a.armed(adjudNow, `"planning"`, `"story"`) }, "CARRY-NO-ARMS"},
		{"a carried field that is a list", func() { a.putAbs(vp, good[:strings.Index(good, `"carried": {`)]+`"carried": []}`) }, "CARRY-ENVELOPE-MISMATCH"},
		{"another origin", func() { a.putAbs(vp, strings.Replace(good, `"5": "`+adjudPrior, `"5": "`+adjudNow, 1)) }, "CARRY-ENVELOPE-MISMATCH"},
		{"nothing carried", func() { a.putAbs(vp, good[:strings.Index(good, `"carried": {`)]+`"carried": {}}`) }, "CARRY-ENVELOPE-MISMATCH"},
		{"a subject that moved", func() { a.put("notes/plan-4/a.md", "changed\n") }, "CARRY-SUBJECT-MOVED"},
		{"a subject more", func() { a.put("notes/plan-4/b.txt", "") }, "CARRY-SUBJECT-MOVED"},
		{"the plan's bytes", func() { a.putAbs(path, string(first)+"\n") }, "CARRY-UNATTESTED"},
		{"no plan", func() { a.drop(path) }, "CARRY-UNATTESTED"},
		{"no run record", func() { a.drop(record.AdjudRunPath(a.w, adjudNow)) }, "CARRY-NO-ARMS"},
		{"the origin's record changed", func() { a.putAbs(record.AdjudMergeSubjectsPath(a.w, adjudPrior), "") }, "CARRY-MERGE-RECORD-UNATTESTED"},
	} {
		origin, _ := os.ReadFile(record.AdjudMergeSubjectsPath(a.w, adjudPrior))
		k.do()
		r := a.run("verdict", "planning", vp)
		if r.Exit != 1 || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, k.says) || r.Values["outcome"] != "invalid" {
			t.Errorf("%s: %+v %s", k.name, r, r.PrintedErr)
		}
		a.putAbs(vp, good)
		a.putAbs(path, string(first))
		a.putAbs(record.AdjudMergeSubjectsPath(a.w, adjudPrior), string(origin))
		a.put("notes/plan-4/a.md", "plan\n")
		os.Remove(a.w.Root + "/notes/plan-4/b.txt")
		a.armed(adjudNow)
	}
	a.want(a.run("verdict", "planning", vp), 0, "PASS")

	// What was carried once is not carried again.
	next := "planning-20300102T033000Z"
	a.armed(next)
	if r := a.run("carry-plan", "planning", next); !strings.Contains(string(r.Printed), "ADJUDICATE 5 CARRY-CHAINED") || r.Values["carried"] != "" {
		t.Errorf("a chained carry: %+v", r)
	}
}

// Every check was judged after all: the plan is not acted on.
func TestAdjudCarryUnused(t *testing.T) {
	a := newAdjudTree(t)
	a.judged()
	a.run("carry-plan", "planning", adjudNow)
	part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("5", "PASS"), adjudPartLine("6", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 0, "MERGED")
	if v, err := record.AdjudVerdictRead(a.w, record.AdjudVerdictPath(a.w, adjudNow)); err != nil || v.Carried.Kind != record.AdjudAbsent {
		t.Errorf("the verdict carries: %+v %v", v.Carried, err)
	}
}

func TestAdjudCarryPlanRefuses(t *testing.T) {
	basetest.Beside(t)
	wrote := func(a adjudTree, ts, path, agent string) {
		if err := record.ArtifactWriteAppend(a.w, record.ArtifactWrite{TS: ts, Path: path, AgentID: agent, Tool: "Edit", Root: a.w.Root}); err != nil {
			a.t.Fatal(err)
		}
	}
	carries := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
	derived := func(out string) string { return "```derived\n$ cat notes/n.txt\n" + out + "\n```\n" }
	for _, k := range []struct {
		name          string
		before, after func(a adjudTree) // before and after the earlier pass
		want          string
	}{
		{"nothing moved", nil, nil, carries},
		{"a subject moved", nil, func(a adjudTree) { a.put("notes/plan-4/a.md", "x\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"a subject came", nil, func(a adjudTree) { a.put("notes/new.md", "x\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"a file that is excluded moved", nil, func(a adjudTree) { a.put("notes/run-4.md", "x\n") }, carries},
		{"the map moved", nil, func(a adjudTree) { a.put(adjudMapAt, adjudMapTxt+"# x\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"a file a derivation reads moved", func(a adjudTree) {
			a.put("notes/n.txt", "1\n")
			a.put("notes/plan-4/a.md", strings.Replace(derived("1"), "cat", "grep -c 1", 1))
		}, func(a adjudTree) { a.put("notes/n.txt", "1\n2\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"a derivation holds", func(a adjudTree) {
			a.put("notes/n.txt", "1\n")
			a.put("notes/plan-4/a.md", derived("1"))
		}, nil, carries},
		{"a derivation is stale", func(a adjudTree) {
			a.put("notes/n.txt", "1\n")
			a.put("notes/plan-4/a.md", derived("7"))
		}, nil, adjudAllJudged("CARRY-DERIVATIONS-FAIL")},
		{"no subject", func(a adjudTree) {
			a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["notes/none/**"]}`)
		}, nil, adjudAllJudged("CARRY-EMPTY-SUBJECT")},
		{"the one subject excluded, its path ending in a dot", func(a adjudTree) { adjudOnlyPlan(a, "notes/plan-4/a.md/.") }, nil, adjudAllJudged("CARRY-EMPTY-SUBJECT")},
		{"the one subject excluded, by a pattern and a dot", func(a adjudTree) { adjudOnlyPlan(a, "notes/plan-4/*.md/.") }, nil, adjudAllJudged("CARRY-EMPTY-SUBJECT")},
		{"an exclusion that ends in a slash", func(a adjudTree) { adjudOnlyPlan(a, "notes/plan-4/a.md/") }, nil, carries},
		{"an agent wrote a subject in the window", nil, func(a adjudTree) { wrote(a, "2030-01-02T01:05:00Z", "notes/plan-4/a.md", "a1") }, adjudAllJudged("CARRY-WRITTEN-IN-WINDOW")},
		{"at a time that cannot be read", nil, func(a adjudTree) { wrote(a, "soon", "notes/plan-4/a.md", "a1") }, adjudAllJudged("CARRY-WRITTEN-IN-WINDOW")},
		{"after the window", nil, func(a adjudTree) { wrote(a, "2030-01-02T01:10:01Z", "notes/plan-4/a.md", "a1") }, carries},
		{"another file in the window", nil, func(a adjudTree) { wrote(a, "2030-01-02T01:05:00Z", "notes/other.txt", "a1") }, carries},
		{"the session in the window", nil, func(a adjudTree) { wrote(a, "2030-01-02T01:05:00Z", "notes/plan-4/a.md", "") }, carries},
		{"a subject record that is gone", nil, func(a adjudTree) { a.drop(record.AdjudSubjectsPath(a.w, adjudPrior)) }, adjudAllJudged("CARRY-SUBJECTS-UNATTESTED")},
		{"a merge record that is gone", nil, func(a adjudTree) { a.drop(record.AdjudMergeSubjectsPath(a.w, adjudPrior)) }, adjudAllJudged("CARRY-MERGE-RECORD-UNATTESTED")},
		{"a verdict that was edited", nil, func(a adjudTree) {
			p := record.AdjudVerdictPath(a.w, adjudPrior)
			b, _ := os.ReadFile(p)
			a.putAbs(p, string(b)+"\n")
		}, adjudAllJudged("CARRY-PRIOR-UNATTESTED")},
		{"a verdict that cannot be parsed", nil, func(a adjudTree) { a.verdict(adjudPrior, "{") }, adjudAllJudged("CARRY-PRIOR-NO-VERDICT")},
		{"a part that was edited", nil, func(a adjudTree) {
			a.part(adjudPrior, 1, 2, adjudPartLine("5", "PASS", adjudNow, adjudPrior))
		}, adjudAllJudged("CARRY-PART-UNSEALED")},
		{"a part that is gone", nil, func(a adjudTree) {
			a.drop(fmt.Sprintf("%s/%s.part-1of2.jsonl", record.AdjudDir(a.w), adjudPrior))
		}, adjudAllJudged("CARRY-PRIOR-UNSHARDED")},
		{"a spawn line that cannot be read", nil, func(a adjudTree) {
			p := record.OutputDir(a.w) + "/spawn-ledger.jsonl"
			b, _ := os.ReadFile(p)
			os.WriteFile(p, append(b, "{\n"...), 0o644)
		}, adjudAllJudged("CARRY-NO-DISPATCH-WINDOW")},
		{"an adjudicator before the record", nil, func(a adjudTree) { a.spawn("2030-01-02T01:00:05Z", "gate-adjudicator", "u9") }, adjudAllJudged("CARRY-SUBJECTS-LATE")},
		{"another agent before the record", nil, func(a adjudTree) { a.spawn("2030-01-02T01:00:05Z", "dev", "u9") }, carries},
		{"another gate before", nil, func(a adjudTree) { a.armed(adjudPrior, `"plan"`, `"other"`) }, adjudCarryNone},
		{"another sprint before", nil, func(a adjudTree) { a.armed(adjudPrior, `"4"`, `"3"`) }, adjudCarryNone},
		{"another story before", nil, func(a adjudTree) { a.armed(adjudPrior, `[]`, `["a.md"]`) }, adjudCarryNone},
		{"a newer pass that cannot be read", nil, func(a adjudTree) { a.putAbs(record.AdjudRunPath(a.w, "planning-20300102T020000Z"), "{") }, adjudCarryNone},
		{"a newer pass with no verdict", nil, func(a adjudTree) { a.armed("planning-20300102T020000Z") }, adjudCarryNone},
		{"a verdict of this pass and no part", nil, func(a adjudTree) { a.verdict(adjudNow, "{}") }, adjudCarryNone},
		{"no run record", nil, func(a adjudTree) { a.drop(record.AdjudRunPath(a.w, adjudNow)) }, adjudCarryNone},
		{"a part of this pass", nil, func(a adjudTree) { a.part(adjudNow, 1, 1, "") }, adjudCarryNone},
		{"no roots", func(a adjudTree) { a.drop(a.w.Root + "/core/skills/ai-dlc/" + manifestRootsName) }, nil, adjudCarryNone},
		{"an adjudicator started past the window", nil, func(a adjudTree) { adjudOnlySpawn(a, "2030-01-02T01:15:01Z") }, adjudAllJudged("CARRY-NO-DISPATCH-WINDOW")},
		{"one started at its end", nil, func(a adjudTree) { adjudOnlySpawn(a, "2030-01-02T01:15:00Z") }, carries},
		{"a verdict of another pass", nil, func(a adjudTree) {
			a.verdict(adjudPrior, adjudVerdictText(adjudNow, adjudSeries4, nil))
		}, adjudAllJudged("CARRY-PRIOR-MISMATCH")},
		{"a file named by a pattern in a derivation moved", func(a adjudTree) {
			a.put("notes/more/n.txt", "1\n")
			a.put("notes/plan-4/a.md", "```derived\n$ grep -h 1 notes/more/*.txt\n1\n```\n")
		}, func(a adjudTree) { a.put("notes/more/n.txt", "1\n2\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"a file in a directory a derivation reads moved", func(a adjudTree) {
			a.put("notes/more/n.txt", "1\n")
			a.put("notes/plan-4/a.md", "```derived\n$ grep -rh 1 notes/more\n1\n```\n")
		}, func(a adjudTree) { a.put("notes/more/n.txt", "1\n2\n") }, adjudAllJudged("CARRY-SUBJECT-MOVED")},
		{"every check could be carried", func(a adjudTree) {
			all := strings.Replace(adjudMapTxt, "gate_types: [planning, story]\n    adjudication: llm\n  - id: \"5\"", "gate_types: [story]\n    adjudication: llm\n  - id: \"5\"", 1)
			a.put(adjudMapAt, strings.Replace(all, "{planning: llm}", "{planning: lead}", 1))
		}, nil, "CARRY none\nUNCARRIED-COUNT 2\n"},
	} {
		a := newAdjudTree(t)
		if k.before != nil {
			k.before(a)
		}
		if k.name == "every check could be carried" {
			a.armed(adjudPrior)
			a.at("2030-01-02T01:00:10Z")
			a.run("subjects", "planning", adjudPrior)
			p := a.part(adjudPrior, 1, 1, adjudPartLine("5", "PASS", adjudNow, adjudPrior), adjudPartLine("6", "PASS", adjudNow, adjudPrior))
			a.sealed(p, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T01:01:00Z")
			a.at("2030-01-02T01:10:00Z")
			a.want(a.run("merge", a.mergeArgs(adjudPrior, p)...), 0, "MERGED")
			a.at("2030-01-02T03:00:10Z")
			a.armed(adjudNow)
		} else {
			a.judged()
		}
		if k.after != nil {
			k.after(a)
		}
		r := a.run("carry-plan", "planning", adjudNow)
		if r.Exit != 0 || string(r.Printed) != k.want {
			t.Errorf("%s: %d %q %q", k.name, r.Exit, r.Printed, r.PrintedErr)
		}
		if _, err := os.Stat(record.AdjudCarryPath(a.w, adjudNow)); (err == nil) != (k.want == carries) {
			t.Errorf("%s: the plan's file: %v", k.name, err)
		}
	}

	a := newAdjudTree(t)
	a.judged()
	a.want(a.run("carry-plan", "implementation", "implementation-"+adjudT1), 0, "CARRY-GATE")
	a.want(a.run("carry-plan", "planning", "x"), 0, "CARRY-NONCE")
	a.putAbs(record.AdjudCarryPath(a.w, adjudNow), "5\t"+adjudPrior+"\t"+strings.Repeat("a", 64)+"\n")
	a.want(a.run("carry-plan", "planning", adjudNow), 2, "CARRY-UNATTESTED")
	a.want(a.run("expected", "planning", "--shard", "1/1", "--nonce", adjudNow), 2, "CARRY-UNATTESTED")
}

// Derivations that outlast their time are unrun, and nothing is carried on them.
func TestAdjudCarryDerivationsUnrun(t *testing.T) {
	a := newAdjudTree(t)
	a.put("notes/n.txt", "1\n")
	a.put("notes/plan-4/a.md", "```derived\n$ cat notes/n.txt\n1\n```\n")
	a.judged()
	now, asked := a.w.Now, 0
	a.w.Now = func() time.Time { // the first look at the clock sets the deadline
		asked++
		if asked == 1 {
			return now()
		}
		return now().Add(adjudDeriveWait + time.Second)
	}
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	asked = 0
	p, err := c.carryPlan(adjudNow)
	if err != nil || p.reasons["5"] != "CARRY-DERIVATIONS-UNRUN" || len(p.carried) != 0 {
		t.Errorf("the plan: %+v %v", p, err)
	}
}

// A carry whose derivations cannot be run to an end is not judged: exit 2 at the merge and at the close, and the
// verdict stands once they can be run.
func TestAdjudCarryVerdictUnrun(t *testing.T) {
	a := newAdjudTree(t)
	a.put("notes/n.txt", "1\n")
	a.put("notes/plan-4/a.md", "```derived\n$ cat notes/n.txt\n1\n```\n")
	a.judged()
	a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
	a.want(a.run("carry-plan", "planning", adjudNow), 0, "CARRY 5 "+adjudPrior)
	part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	vp := record.AdjudVerdictPath(a.w, adjudNow)
	now := a.w.Now
	// Each look at the clock is past the deadline the look before it set.
	const says = "CARRY-DERIVATIONS-UNRUN: the derivations recorded in the gate's files could not be run to an end; run this command again; if it says so again, take a fresh nonce and adjudicate the pass again"
	late := func() {
		at := now()
		a.w.Now = func() time.Time {
			at = at.Add(adjudDeriveWait + time.Second)
			return at
		}
	}

	late()
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 2, says)
	a.w.Now = now
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 0, "MERGED")
	a.want(a.run("verdict", "planning", vp), 0, "PASS")
	late()
	a.want(a.run("verdict", "planning", vp), 2, says)
}

// adjudOnlyPlan leaves the plan's directory as the one read root, and one path excluded.
func adjudOnlyPlan(a adjudTree, exclude string) {
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["notes/plan-{sprint}/**"]}`)
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, "notes/run-{sprint}.md", exclude, 1))
}

func TestAdjudMatch(t *testing.T) {
	for _, k := range []struct {
		pattern, name string
		want          bool
	}{
		{"*.md", "a.md", true}, {"*.md", ".a.md", false}, {".*", ".a", true}, {"a?c", "abc", true}, {"a?c", "ac", false}, {"[ab]", "b", true},
		{"[!ab]", "b", false}, {"[!ab]", "c", true}, {"[a-c]x", "bx", true}, {"[a-c]x", "dx", false}, {"[a", "[a", true}, {"[]a]", "]", true},
		{"a*b*c", "aXbYc", true}, {"a*b*c", "aXbY", false}, {"é?", "éa", true}, {"", "", true},
		// The matcher is untouched by the exclusion side's refusal of a byte that is no character: ? and a
		// negated class still take each byte that is no character as one character — a truncated multi-byte
		// sequence is as many as it has bytes (\xe2\x82 is two) — and a multi-byte character is never split.
		{"a?b", "a\xffb", true}, {"[!a]", "\xff", true}, {"a?", "a\xc3", true}, {"?", "é", true}, {"a\uFFFDb", "a\xffX", false},
	} {
		if got := adjudMatch(k.pattern, k.name); got != k.want {
			t.Errorf("%q with %q: %v", k.pattern, k.name, got)
		}
	}
	for _, k := range []struct {
		template, path string
		want           bool
	}{
		{"d/**", "d/a/b", true}, {"d/**", "d", false}, {"d/**", "dd/a", false}, {"./**", "a", true}, {"d/*.md", "d/a.md", true},
		{"d/*.md", "d/e/a.md", false}, {"d/a.md/", "d/a.md", false}, {"d/s{sprint}", "d/s4", true},
		{"d/a.md/.", "d/a.md", true}, {"d/a.md/./.", "d/a.md", true}, {"d/*.md/.", "d/a.md", true}, {"d/a.md/./", "d/a.md", false}, {"d/a.md/.", "d/b.md", false}, {"d/./a.md", "d/a.md", true}, {"d/a.", "d/a.", true},
		// The exclusion side refuses a byte that is no character to every specific pattern element: a member
		// spelled with U+FFFD does not match a name that holds the raw byte in its place, and a class holding
		// U+FFFD does not match a single stray byte. A real U+FFFD still matches both, and the class still
		// matches its plain member. The exclusion never matches more than the matcher did: a negated class
		// takes a stray byte only where the matcher took it, so a negated class holding U+FFFD does not hold
		// the stray byte, while [!a] still does.
		{"d/a\uFFFDb", "d/a\xffb", false}, {"d/a\uFFFDb", "d/a\uFFFDb", true}, {"d/[\uFFFDb]", "d/\xff", false}, {"d/[\uFFFDb]", "d/\ufffd", true}, {"d/[\uFFFDb]", "d/b", true},
		{"d/[!\uFFFDb]", "d/\xff", false}, {"d/a[!\uFFFD-\uFFFF]b", "d/a\xffb", false}, {"d/[!a]", "d/\xff", true}, {"d/a?b", "d/a\xffb", true},
	} {
		tm, err := adjudFill(k.template, "4")
		if got := err == nil && adjudExcludes(tm, strings.Split(k.path, "/")); got != k.want {
			t.Errorf("%q with %q: %v (%v)", k.template, k.path, got, err)
		}
	}
	for _, bad := range []string{"", "/a", "a/../b", "{x}/a", "a/**/b", "**", "a**", "}"} {
		if _, err := adjudFill(bad, "4"); err == nil {
			t.Errorf("the template %q is accepted", bad)
		}
	}
}

func TestAdjudWords(t *testing.T) {
	for command, want := range map[string]string{
		`wc -l "a b.md"`: "a b.md", `cat 'x'y`: "xy", `cat a\ b`: "a b", `wc -l <in.txt`: "in.txt", `cat a|wc`: "a", `x --file=c.md`: "c.md",
		`echo "open d.md`: "d.md", `n=$(cat e.md)`: "e.md",
		"cat a # it's\u00a0b.md": "b.md", "cat a # it's\u2003b.md": "b.md", "cat a # it's\vb.md": "b.md", "cat a # it's\fb.md": "b.md",
		"cat a # it's\x1cb.md": "b.md", "cat a\u00a0b.md": "a\u00a0b.md",
		// A quoted name keeps its bytes: a blank and a raw byte inside quotes join into one word, a real
		// U+FFFD keeps its spelling, and a valid multi-byte name is unchanged.
		`cat "a b.md"`: "a b.md", `cat "a é b.md"`: "a é b.md", "cat \"a \uFFFDb.md\"": "a \uFFFDb.md",
		"cat \"a b\xff.md\"": "a b\xff.md",
	} {
		if got := adjudWords(command); !slices.Contains(got, want) {
			t.Errorf("%s: %q lacks %q", command, got, want)
		}
	}
}

// adjudStrayFS lists and stats a file whose name holds the raw byte \xff. A disk that takes no such name is
// what it stands in for: the name is met only through this FS.
type adjudStrayFS struct{ base.FS }

func (f adjudStrayFS) ReadDir(dir string) ([]string, error) {
	names, err := f.FS.ReadDir(dir)
	if err == nil && strings.HasSuffix(dir, "/d") {
		return append(names, "a\xffb"), nil
	}
	return names, err
}

func (f adjudStrayFS) statStray(p string) (base.Info, bool) {
	if strings.HasSuffix(p, "/d/a\xffb") {
		return base.Info{IsRegular: true, Size: 2}, true
	}
	return base.Info{}, false
}

func (f adjudStrayFS) Stat(p string) (base.Info, error) {
	if st, stray := f.statStray(p); stray {
		return st, nil
	}
	return f.FS.Stat(p)
}

func (f adjudStrayFS) Lstat(p string) (base.Info, error) {
	if st, stray := f.statStray(p); stray {
		return st, nil
	}
	return f.FS.Lstat(p)
}

func (f adjudStrayFS) ReadFile(p string) ([]byte, error) {
	if _, stray := f.statStray(p); stray {
		return []byte("s\n"), nil
	}
	return f.FS.ReadFile(p)
}

// A read root globbed by ? or by a class still finds the stray-byte file: the read roots keep the glob they
// always had. And a world whose stray-byte file is not excluded keeps the raw name in its recorded row and in
// the hash input: nothing turns the byte into text.
func TestAdjudSubjectStrayFile(t *testing.T) {
	a := newAdjudTree(t)
	a.put("d/real.txt", "x")
	a.w.FS = adjudStrayFS{a.w.FS}
	for _, template := range []string{"d/a?b", "d/[a-c][\uFFFD]b"} {
		files := map[string]bool{}
		if err := (&adjudSubject{w: a.w}).expand(template, files); err != nil {
			t.Fatalf("%s: %v", template, err)
		}
		if !files["d/a\xffb"] || len(files) != 1 {
			t.Errorf("%s: %v, want only d/a\xffb", template, slices.Sorted(maps.Keys(files)))
		}
	}
	// The world's members: a magic one that holds the plain name, and a U+FFFD member that the base's
	// aliasing held the stray-byte name through — now() refuses that member no longer, so the stray-byte file
	// is recorded by its raw name.
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, `"notes/run-{sprint}.md"`, "\"d/*.txt\", \"d/a\uFFFDb\"", 1))
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["d/**"]}`)
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	now, err := c.subject("4", false).now()
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	got := false
	for _, f := range now.files {
		text.WriteString(f.Path + "\x00" + f.SHA + "\n")
		if f.Path == "d/a\xffb" {
			got = true
		}
		if f.Path == "d/real.txt" {
			t.Error("the magic exclusion did not hold the plain name")
		}
	}
	if !got {
		t.Errorf("the stray-byte file is not recorded: %v", now.files)
	}
	if seal.Sha([]byte(text.String())) != now.combined || now.combined == record.AdjudEmptySubject {
		t.Errorf("the hash does not cover the recorded raw name: %q", now.combined)
	}
}

// adjudHashUnmoved is the hash over the recorded rows of the world below, without the schema row, taken
// before the exclusion side began refusing a byte that is no character. A test that records and re-checks
// with the same binary agrees with itself whatever the matcher does; the literal is the point. The shipped
// schema's row is left out of it: the world copies the live schema, and a correct future edit of it must not
// move the pin and blame the matcher.
const adjudHashUnmoved = "d4e759c6a92041e39bf8711d4c84b8d3d2a16d30b54d4ac5dba7c706a65de954"

// A magic exclusion is compared with non-ASCII names of the same part count, so the changed code is reached:
// notes/é.md, notes/ü.md and notes/run-4.md each meet the member notes/*.md. No verdict moves on valid
// UTF-8: the hash over the recorded rows is the literal taken before the change. An adjudExcludeMatch that
// always refused would leave the excluded files in the record and move this hash.
func TestAdjudSubjectHashUnmoved(t *testing.T) {
	a := newAdjudTree(t)
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, `"notes/run-{sprint}.md"`, `"notes/*.md"`, 1))
	a.put("notes/é.md", "é\n")
	a.put("notes/ü.md", "ü\n")
	a.armed(adjudNow)
	a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
	s, err := record.AdjudSubjectsRead(a.w, record.AdjudSubjectsPath(a.w, adjudNow))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	var text strings.Builder
	schemaSeen := false
	for _, f := range s.Files {
		files = append(files, f.Path)
		if strings.HasSuffix(f.Path, "/gate-adjudication-verdict.json") {
			schemaSeen = true
			continue
		}
		text.WriteString(f.Path + "\x00" + f.SHA + "\n")
	}
	if !schemaSeen {
		t.Errorf("the record has no schema row: %q", files)
	}
	if want := []string{"core/schemas/gate-adjudication-verdict.json", adjudMapAt, "notes/plan-4/a.md"}; !slices.Equal(files, want) {
		t.Errorf("the files: %q, want %q", files, want)
	}
	if got := seal.Sha([]byte(text.String())); got != adjudHashUnmoved {
		t.Errorf("the hash over the recorded rows: %q, want the literal %q", got, adjudHashUnmoved)
	}
}

// A link whose text holds a byte that is no character: the member spelled with U+FFFD does not hold it, so the
// link stays, and every verb that hashes the subject refuses it CARRY-UNREADABLE — subjects before any
// adjudicator starts (exit 2), the carry plan (exit 2), the merge (exit 2), and the close of a carried
// verdict (exit 1, a finding, invalid). A fresh nonce alone does not help while the link is there: the
// project must remove or repair the link. The twin: a link whose text holds the U+FFFD character itself is
// still held by the member, as before.
func TestAdjudSubjectLinkRawByte(t *testing.T) {
	setup := func(a adjudTree) {
		a.t.Helper()
		a.put(adjudMapAt, strings.Replace(adjudMapTxt, "notes/run-{sprint}.md", "state/b\uFFFDb", 1))
		a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["r/**"]}`)
		a.put("state/x", "x")
		a.put("r/a", "x")
		a.put("r/z", "x")
	}
	// The link is there before any verb runs: each of the three refuses it.
	a := newAdjudTree(t)
	setup(a)
	a.judged()
	adjudLinks(a, "r/l", "../state/b\xffb")
	if to, err := os.Readlink(a.w.Root + "/r/l"); err != nil || to != "../state/b\xffb" {
		t.Fatalf("the disk holds the link as %q, %v: the case is not made", to, err)
	}
	a.want(a.run("subjects", "planning", adjudNow), 2, "CARRY-UNREADABLE")
	a.want(a.run("carry-plan", "planning", adjudNow), 2, "CARRY-UNREADABLE")
	part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("5", "PASS"), adjudPartLine("6", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 2, "CARRY-UNREADABLE")

	// The verdict is merged before the link is there; the close of the carried verdict asks the subject
	// again, and refuses the link that has since arrived.
	c := newAdjudTree(t)
	setup(c)
	c.judged()
	c.want(c.run("subjects", "planning", adjudNow), 0, "recorded")
	c.want(c.run("carry-plan", "planning", adjudNow), 0, "CARRY 5 "+adjudPrior)
	part = c.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("7", "PASS"))
	c.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	c.want(c.run("merge", c.mergeArgs(adjudNow, part)...), 0, "MERGED")
	vp := record.AdjudVerdictPath(c.w, adjudNow)
	if v, err := record.AdjudVerdictRead(c.w, vp); err != nil || !slices.Equal(v.Carried.Checks, []string{"5", "6"}) {
		t.Fatalf("the merged verdict: %+v %v", v, err)
	}
	c.want(c.run("verdict", "planning", vp), 0, "PASS")
	adjudLinks(c, "r/l", "../state/b\xffb")
	if to, err := os.Readlink(c.w.Root + "/r/l"); err != nil || to != "../state/b\xffb" {
		t.Fatalf("the disk holds the link as %q, %v: the case is not made", to, err)
	}
	if r := c.run("verdict", "planning", vp); r.Exit != 1 || len(r.Findings) != 1 ||
		!strings.Contains(r.Findings[0].Text, "CARRY-UNREADABLE") || r.Values["outcome"] != "invalid" {
		t.Errorf("the close of a carried verdict: %+v %s", r, r.PrintedErr)
	}

	// The twin: the member holds a link whose text holds the U+FFFD character.
	b := newAdjudTree(t)
	setup(b)
	b.armed(adjudNow)
	adjudLinks(b, "r/l", "../state/b\uFFFDb")
	if to, err := os.Readlink(b.w.Root + "/r/l"); err != nil || to != "../state/b\uFFFDb" {
		t.Fatalf("the disk holds the link as %q, %v: the case is not made", to, err)
	}
	b.want(b.run("subjects", "planning", adjudNow), 0, "recorded")
}

func TestAdjudSubjectWalk(t *testing.T) {
	a := newAdjudTree(t)
	a.put("d/A.md", "x")
	a.put("d/.git/x", "x")
	a.put("d/node_modules/x", "x")
	a.put("d/sub/.hidden", "x")
	a.put("out/x", "x")
	os.Symlink("../out", a.w.Root+"/d/link")
	s := &adjudSubject{w: a.w}
	list := func(template string) string {
		t.Helper()
		files := map[string]bool{}
		if err := s.expand(template, files); err != nil {
			t.Error(err)
		}
		var out []string
		for f := range files {
			out = append(out, f)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	for template, want := range map[string]string{"d/**": "d/A.md d/sub/.hidden", "d/*": "d/A.md", "d/*/x": "d/link/x d/node_modules/x", "d/A.md": "d/A.md",
		"none/**": "", "none/*": "", "d/A.md/x": "", "d/sub/": "", "d/A.md/": "", "d/A.md/.": "", "d/./A.md": "d/A.md"} {
		if got := list(template); got != want {
			t.Errorf("%s: %q", template, got)
		}
	}
	if same, err := a.w.FS.SameFile(a.w.Root+"/d/A.md", a.w.Root+"/D/a.md"); err == nil && same {
		if got := list("D/a.md") + " " + list("D/**"); got != "d/A.md d/A.md d/sub/.hidden" {
			t.Errorf("in another case: %q", got)
		}
	}
	if os.Getuid() != 0 {
		for _, mode := range []os.FileMode{0, 0o444} { // not listed, and listed with nothing in it to be looked at
			os.Chmod(a.w.Root+"/d/sub", mode)
			if err := (&adjudSubject{w: a.w}).expand("d/**", map[string]bool{}); err == nil {
				t.Error("a directory that cannot be read is left out")
			}
		}
		os.Chmod(a.w.Root+"/d/sub", 0o755)
	}
	os.Symlink("none", a.w.Root+"/d/dangling")
	s = &adjudSubject{w: a.w}
	files := map[string]bool{"d/dangling": true}
	if _, err := s.hash(files, nil); err == nil {
		t.Error("a file that is there and cannot be read is left out")
	}
	if n, err := s.hash(map[string]bool{"d/gone": true}, nil); err != nil || n.combined != record.AdjudEmptySubject {
		t.Errorf("a file that went: %+v %v", n, err)
	}
	if _, err := s.hash(map[string]bool{"d/A.md": true}, []string{"gone"}); err == nil {
		t.Error("a file that decides how a check is judged went, and is left out")
	}
}

// adjudOnlySpawn leaves one gate adjudicator in the spawn ledger.
func adjudOnlySpawn(a adjudTree, ts string) {
	a.t.Helper()
	a.drop(record.OutputDir(a.w) + "/spawn-ledger.jsonl")
	a.spawn(ts, "gate-adjudicator", "u9")
}

// A check that failed is judged again, though nothing it is judged over moved.
func TestAdjudCarryFailed(t *testing.T) {
	a := newAdjudTree(t)
	a.armed(adjudPrior)
	a.at("2030-01-02T01:00:10Z")
	a.run("subjects", "planning", adjudPrior)
	line := func(id, verdict string) string { return adjudPartLine(id, verdict, adjudNow, adjudPrior) }
	p := a.part(adjudPrior, 1, 1, line("3", "PASS"), line("5", "FAIL"), line("6", "PASS"), line("7", "PASS"))
	a.sealed(p, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T01:01:00Z")
	a.at("2030-01-02T01:10:00Z")
	a.want(a.run("merge", a.mergeArgs(adjudPrior, p)...), 0, "MERGED")
	a.armed(adjudNow)
	a.plans("ADJUDICATE 3 CARRY-REFUSED-CHECK\nADJUDICATE 5 CARRY-NOT-PASS\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 3\n")
}

// A plan that is attested is still held to what may be carried.
func TestAdjudCarryPlanHeld(t *testing.T) {
	basetest.Beside(t)
	for _, k := range []struct {
		name, ids, sha, says string
	}{
		{"what the pass before allows", "5 6", "", ""},
		{"a check that is never carried", "3 5", "", "CARRY-NOT-EXPECTED"},
		{"a check that is not escalated", "1 5", "", "CARRY-NOT-EXPECTED"},
		{"every check but the one never carried", "5 6 7", "", "CARRY-NOT-DECLARED"},
		{"another subject", "5 6", strings.Repeat("a", 64), "when the carry was planned"},
		{"a subject the pass before did not see", "5 6", "now", "when " + adjudPrior + " was merged"},
	} {
		a := newAdjudTree(t)
		a.judged()
		s, err := record.AdjudSubjectsRead(a.w, record.AdjudMergeSubjectsPath(a.w, adjudPrior))
		if err != nil {
			t.Fatal(err)
		}
		sha := k.sha
		if sha == "now" {
			a.put("notes/plan-4/a.md", "changed\n")
			c, err := adjudOpen(a.w, "planning")
			if err != nil {
				t.Fatal(err)
			}
			now, err := c.subject("4", false).now()
			if err != nil {
				t.Fatal(err)
			}
			sha = now.combined
		}
		if sha == "" {
			sha = s.Combined["5"]
		}
		var plan record.AdjudCarry
		var left []string
		for _, id := range adjudIDs {
			if !slices.Contains(strings.FieldsFunc(k.ids, adjudBlank), id) {
				left = append(left, adjudPartLine(id, "PASS"))
			}
		}
		for _, id := range strings.FieldsFunc(k.ids, adjudBlank) {
			plan = append(plan, record.AdjudCarryRow{Check: id, Origin: adjudPrior, SHA: sha})
		}
		data, err := record.AdjudCarryEncode(plan)
		if err != nil {
			t.Fatal(err)
		}
		c, err := adjudOpen(a.w, "planning")
		if err != nil {
			t.Fatal(err)
		}
		if err := c.writeOnce(adjudSealCarry, record.AdjudCarryPath(a.w, adjudNow), data); err != nil {
			t.Fatal(err)
		}
		if k.name == "every check but the one never carried" {
			// 7 passed in no pass that stands, so only the question whether it is declared is put.
			if err := c.standing(adjudNow, plan); err == nil || !strings.Contains(err.Error(), k.says) {
				t.Errorf("%s: %v", k.name, err)
			}
			continue
		}
		part := a.part(adjudNow, 1, 1, left...)
		a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
		r := a.run("merge", a.mergeArgs(adjudNow, part)...)
		if k.says == "" {
			a.want(r, 0, "MERGED")
		} else {
			a.want(r, 2, k.says)
		}
	}
	c := &adjudCase{expected: []string{"5"}}
	if _, err := c.planLeaves(record.AdjudCarry{{Check: "5"}}); err == nil || !strings.Contains(err.Error(), "CARRY-ALL") {
		t.Errorf("a plan that leaves nothing: %v", err)
	}
}

// A write ledger with a line that is no JSON attests nothing, so no plan is made on it.
func TestAdjudCarryLedgerDamaged(t *testing.T) {
	a := newAdjudTree(t)
	a.judged()
	p := record.OutputDir(a.w) + "/planning-artifacts/.artifact-writes.jsonl"
	b, _ := os.ReadFile(p)
	os.WriteFile(p, append(b, "{\n"...), 0o644)
	a.want(a.run("carry-plan", "planning", adjudNow), 2, "nothing is carried")
	c := &adjudCase{w: a.w, state: a.w}
	if in, err := c.writtenIn(adjudPrior, "2030-01-02T01:10:00Z", nil); !in || err != nil {
		t.Error("a damaged ledger shows no write in the window")
	}
}

// A subject that moved while the pass before was judged carries nothing, whichever of its two states is back.
func TestAdjudCarryMovedMeanwhile(t *testing.T) {
	for _, after := range []string{"plan\n", "meanwhile\n"} {
		a := newAdjudTree(t)
		a.armed(adjudPrior)
		a.at("2030-01-02T01:00:10Z")
		a.run("subjects", "planning", adjudPrior)
		line := func(id string) string { return adjudPartLine(id, "PASS", adjudNow, adjudPrior) }
		p := a.part(adjudPrior, 1, 1, line("3"), line("5"), line("6"), line("7"))
		a.sealed(p, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T01:01:00Z")
		a.put("notes/plan-4/a.md", "meanwhile\n")
		a.want(a.run("merge", a.mergeArgs(adjudPrior, p)...), 0, "MERGED")
		a.put("notes/plan-4/a.md", after)
		a.armed(adjudNow)
		a.plans(adjudAllJudged("CARRY-SUBJECT-MOVED"))
	}
}

// A derived command that reads the whole tree reads files no subject hashes; the merge and the close run it again.
// The pattern does not match its own text, so only the files outside the read roots are in the output.
func TestAdjudCarryDerivationsMoved(t *testing.T) {
	a := newAdjudTree(t)
	a.put("other/x.txt", "zqxv\n")
	a.put("notes/plan-4/a.md", "```derived\n$ grep -rl 'zqx[v]' .\n./other/x.txt\n```\n")
	a.judged()
	a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
	a.plans("ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n")
	part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
	vp := record.AdjudVerdictPath(a.w, adjudNow)
	const says = "CARRY-DERIVATIONS-MOVED: the derivations recorded in the gate's files did not reproduce when run again (CARRY-DERIVATIONS-FAIL); take a fresh nonce and adjudicate the pass again"
	second := a.w.Root + "/other/y.txt"

	// The output changes after the plan: no verdict is merged.
	a.put("other/y.txt", "zqxv\n")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 2, says)
	a.drop(second)

	// A change outside that leaves the output as it was passes the merge and the close.
	a.put("other/x.txt", "zqxv\nmore\n")
	a.put("other/z.txt", "none\n")
	a.want(a.run("merge", a.mergeArgs(adjudNow, part)...), 0, "MERGED")
	a.want(a.run("verdict", "planning", vp), 0, "PASS")

	// The output changes after a clean merge: the close refuses.
	a.put("other/y.txt", "zqxv\n")
	a.want(a.run("verdict", "planning", vp), 1, says)
}

// The whole way of two passes, in both layouts, from the root and from a directory below it, with each path
// given as the caller stands.
func TestAdjudWholeWay(t *testing.T) {
	basetest.Beside(t)
	for name, opts := range map[string][]basetest.Option{
		"distribution": nil, "installed": {basetest.Installed()},
		"distribution, below": {basetest.In("sub/dir")}, "installed, below": {basetest.Installed(), basetest.In("sub/dir")},
	} {
		a := newAdjudTree(t, opts...)
		a.put("notes/n.txt", "1\n")
		a.put("notes/plan-4/a.md", "```derived\n$ cat notes/n.txt\n1\n```\n")
		a.judged()
		a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
		a.want(a.run("carry-plan", "planning", adjudNow), 0, "CARRY 5 "+adjudPrior)
		part := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("7", "PASS"))
		a.sealed(part, adjudAgent, "u3", "gate-adjudicator", "2030-01-02T03:01:00Z")
		rel := func(p string) string {
			r := strings.TrimPrefix(p, a.w.Root+"/")
			if a.w.Cwd != a.w.Root {
				r = "../../" + r
			}
			return r
		}
		vp := rel(record.AdjudVerdictPath(a.w, adjudNow))
		a.want(a.run("check-part", rel(part)), 0, "PART-OK")
		a.want(a.run("merge", "planning", vp, rel(part)), 0, "MERGED")
		if v, err := record.AdjudVerdictRead(a.w, vp); err != nil || !v.AdjudicatorAgentID.Is(adjudAgent) || len(v.Carried.Checks) != 2 {
			t.Errorf("%s: the seal of the part was not read: %+v %v", name, v, err)
		}
		a.want(a.run("coverage", "planning", vp), 0, "COVERAGE-OK")
		a.want(a.run("verdict", "planning", vp), 0, "PASS")
		a.want(a.run("series", rel(record.AdjudDir(a.w))), 1, "MISSING REPAIR RECORD") // check 7 was repaired, and nobody said how
		a.put("notes/n.txt", "2\n")
		a.want(a.run("verdict", "planning", vp), 1, "CARRY-SUBJECT-MOVED")
		if t.Failed() {
			t.Fatalf("in: %s", name)
		}
	}
}

func TestAdjudSubjectOperands(t *testing.T) {
	a := newAdjudTree(t)
	a.put("notes/n.txt", "1\n")
	a.put("d.md", "```derived\n$ cat notes/n.txt /notes/plan-4/a.md -h -- notes/../notes/run-4.md .\n1\n```\n")
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.subject("4", true).operands(map[string]bool{"d.md": true})
	if err != nil || len(got) != 1 || !got["notes/n.txt"] {
		t.Errorf("the operands: %v %v", got, err)
	}
}

// adjudLinks makes the links of a tree, each given as its path and its text.
func adjudLinks(a adjudTree, links ...string) {
	a.t.Helper()
	for i := 0; i < len(links); i += 2 {
		if err := os.Symlink(links[i+1], a.w.Root+"/"+links[i]); err != nil {
			a.t.Fatal(err)
		}
	}
}

// adjudOperandsOf is the files one derived command reads, in a project whose root is at.
func adjudOperandsOf(a adjudTree, at, command string) string {
	a.t.Helper()
	a.put(at+"d.md", "```derived\n$ "+command+"\n1\n```\n")
	w := a.w
	w.Root = strings.TrimSuffix(w.Root+"/"+at, "/")
	w.Cwd = w.Root
	got, err := (&adjudSubject{w: w}).operands(map[string]bool{"d.md": true})
	if err != nil {
		a.t.Errorf("%s: %v", command, err)
	}
	return strings.Join(slices.Sorted(maps.Keys(got)), " ")
}

// A directory named through a link is walked by where the link leads: not into a pruned directory, and not when it
// leads to the project or to a directory that holds it. Beside each stands p, a link to a plain directory.
func TestAdjudSubjectOperandLinks(t *testing.T) {
	a := newAdjudTree(t)
	a.put("dep/node_modules/x", "x")
	a.put("dep/node_modules/pkg/y", "y")
	a.put("plain/x", "x")
	adjudLinks(a, "l", "dep/node_modules", "l2", "dep/node_modules/pkg", "p", "plain", "node_modules", "plain", "root", ".", "up", "..")
	for _, k := range [][2]string{
		{"ls l p", "p/x"}, {"ls l2 p", "p/x"}, {"ls l/pkg p", "p/x"}, {"ls root p", "p/x"}, {"ls up p", "p/x"},
		{"ls node_modules p", "p/x"}, // the link's own name is a pruned one
		{"ls p", "p/x"}, {"cat l/x", "l/x"}, {"cat node_modules/x", "node_modules/x"},
	} {
		if got := adjudOperandsOf(a, "", k[0]); got != k[1] {
			t.Errorf("%s: %q, want %q", k[0], got, k[1])
		}
	}
	// The project lies below a node_modules itself: what is above its root is no reason to leave a file out, and
	// neither is what is above a directory outside it.
	a.put("far/node_modules/own/sub/a", "a")
	a.put("far/node_modules/own/node_modules/b", "b")
	a.put("far/node_modules/shared/data/c", "c")
	adjudLinks(a, "far/node_modules/own/in", "sub", "far/node_modules/own/out", "../shared/data", "far/node_modules/own/l", "node_modules")
	if got := adjudOperandsOf(a, "far/node_modules/own/", "ls sub in out l"); got != "in/a out/c sub/a" {
		t.Errorf("a project below a node_modules: %q", got)
	}
}

// An exclusion holds for a file by the path it is recorded by and by where that path leads, and a file it does not
// name stays recorded by the path it was met by.
func TestAdjudSubjectExcludeLinks(t *testing.T) {
	a := newAdjudTree(t)
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, `"notes/run-{sprint}.md"`,
		`"state/run/**", "state/snapshot.md", "state/cur.md", "named/**"`, 1))
	a.put("state/run/x", "x")
	a.put("state/snapshot.md", "s")
	a.put("state/keep.md", "k")
	a.put("plain/y", "y")
	a.put("links/z", "z")
	adjudLinks(a, "o", "state", "named", "plain", "other", "plain", "root", ".",
		"state/cur.md", "../plain/y", "links/snap", "../state/snapshot.md", "links/kept", "../state/keep.md")
	now := func(root, command string) (string, string) {
		t.Helper()
		a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["notes/plan-{sprint}/**"`+root+`]}`)
		a.put("notes/plan-4/a.md", "```derived\n$ "+command+"\n1\n```\n")
		c, err := adjudOpen(a.w, "planning")
		if err != nil {
			t.Fatal(err)
		}
		n, err := c.subject("4", false).now()
		if err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		var files []string
		for _, f := range n.files {
			if !strings.HasPrefix(f.Path, "core/") && !strings.HasPrefix(f.Path, "notes/") {
				files = append(files, f.Path)
			}
		}
		return strings.Join(files, " "), n.combined
	}
	for _, k := range []struct{ root, command, want string }{
		{"", "ls state", "state/keep.md"},
		{"", "ls o", "o/keep.md"},
		{"", "cat o/snapshot.md o/cur.md o/run/x o/keep.md", "o/keep.md"},
		{"", "ls o/run other", "other/y"},
		{"", "ls links", "links/kept links/z"},
		{"", "cat links/snap links/z", "links/z"},
		{"", "ls named other", "other/y"}, // the exclusion names the link
		{"", "cat named/y other/y", "other/y"},
		{`, "o/**"`, "true", "o/keep.md"},
		{`, "o/snapshot.md", "o/keep.md"`, "true", "o/keep.md"},
		{`, "root/o/**", "root/state/**"`, "true", "root/o/keep.md root/state/keep.md"},
	} {
		if got, _ := now(k.root, k.command); got != k.want {
			t.Errorf("roots %q, %s: %q, want %q", k.root, k.command, got, k.want)
		}
	}
	// A root that is a link to the project holds the excluded files below their own names.
	if got, _ := now(`, "root/**"`, "true"); !strings.Contains(got, "root/state/keep.md") || strings.Contains(got, "root/state/run/x") ||
		strings.Contains(got, "root/state/snapshot.md") {
		t.Errorf("a root that leads to the project: %q", got)
	}
	_, first := now("", "ls o")
	a.put("state/snapshot.md", "moved")
	a.put("state/run/x", "moved")
	if _, again := now("", "ls o"); again != first {
		t.Error("an excluded file moves the hash")
	}
	a.put("state/keep.md", "moved")
	if _, again := now("", "ls o"); again == first {
		t.Error("a file that is not excluded does not move the hash")
	}
}

// Where a link led when the roots were first listed says nothing once it is a directory of its own: derivations lists
// them and runs the recorded commands before the files are hashed, and another process can write meanwhile.
func TestAdjudSubjectLinkMoved(t *testing.T) {
	a := newAdjudTree(t)
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, `"notes/run-{sprint}.md"`, `"state/snapshot.md"`, 1))
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["o/**"]}`)
	a.put("state/snapshot.md", "s")
	adjudLinks(a, "o", "state")
	for _, moved := range []bool{false, true} {
		c, err := adjudOpen(a.w, "planning")
		if err != nil {
			t.Fatal(err)
		}
		s := c.subject("4", false)
		if files, err := s.rootFiles(); err != nil || !files["o/snapshot.md"] {
			t.Fatalf("the roots: %v %v", files, err)
		}
		if moved {
			a.drop(a.w.Root + "/o")
			a.put("o/snapshot.md", "own")
		}
		now, err := s.now()
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.ContainsFunc(now.files, func(f record.AdjudSubjectFile) bool { return f.Path == "o/snapshot.md" }); got != moved {
			t.Errorf("the link moved %v: recorded %v", moved, got)
		}
	}
}

// The files hashed are those that are there when they are hashed, not those an earlier listing of the same subject
// met: a file or a directory made since, or given another name, is in, and one that was removed is out.
func TestAdjudSubjectListedAgain(t *testing.T) {
	a := newAdjudTree(t)
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["r/**", "late/**"]}`)
	for _, f := range []string{"r/stays", "r/old", "r/gone", "r/d/stays"} {
		a.put(f, "x")
	}
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	s := c.subject("4", false)
	if files, err := s.rootFiles(); err != nil || len(files) != 4 {
		t.Fatalf("the roots: %v %v", files, err)
	}
	a.put("r/made", "x")
	a.put("r/d/made", "x")
	a.put("r/newdir/x", "x")
	a.put("late/x", "x")
	a.drop(a.w.Root + "/r/gone")
	if err := os.Rename(a.w.Root+"/r/old", a.w.Root+"/r/renamed"); err != nil {
		t.Fatal(err)
	}
	now, err := s.now()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range now.files {
		if !strings.HasPrefix(f.Path, "core/") {
			got = append(got, f.Path)
		}
	}
	if want := "late/x r/d/made r/d/stays r/made r/newdir/x r/renamed r/stays"; strings.Join(got, " ") != want {
		t.Errorf("the files: %q, want %q", got, want)
	}
}

// Where the disk takes a name in any case, a file is excluded in any case too.
func TestAdjudSubjectExcludeCase(t *testing.T) {
	a := newAdjudTree(t)
	if same, err := a.w.FS.SameFile(a.w.Root+"/notes/run-4.md", a.w.Root+"/notes/RUN-4.md"); err != nil || !same {
		t.Skip("SKIP exact-names: this disk tells names in another case apart")
	}
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, "notes/run-", "notes/RUN-", 1))
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	now, err := c.subject("4", true).now()
	if err != nil || slices.ContainsFunc(now.files, func(f record.AdjudSubjectFile) bool { return f.Path == "notes/run-4.md" }) {
		t.Errorf("the files: %v %v", now, err)
	}
}

// Where the disk takes a name in any case, a link may spell where it leads in another case than the disk holds. The
// file is excluded, and the pruned directory passed over, by the stored name. Beside each stands a link, spelled so
// too, to a directory that is neither.
func TestAdjudSubjectLinkCase(t *testing.T) {
	a := newAdjudTree(t)
	if same, err := a.w.FS.SameFile(a.w.Root+"/notes/run-4.md", a.w.Root+"/notes/RUN-4.md"); err != nil || !same {
		t.Skip("SKIP exact-names: this disk tells names in another case apart")
	}
	a.put(adjudMapAt, strings.Replace(adjudMapTxt, `"notes/run-{sprint}.md"`, `"state/**"`, 1))
	a.put("state/x", "x")
	a.put("dep/node_modules/x", "x")
	a.put("plain/y", "y")
	adjudLinks(a, "o", "STATE", "l", "DEP/NODE_MODULES", "p", "PLAIN")
	a.put("notes/plan-4/a.md", "```derived\n$ ls o p\n1\n```\n")
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	now, err := c.subject("4", false).now()
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range now.files {
		if !strings.HasPrefix(f.Path, "core/") && !strings.HasPrefix(f.Path, "notes/") {
			files = append(files, f.Path)
		}
	}
	if got := strings.Join(files, " "); got != "p/y" {
		t.Errorf("a link to an excluded directory: %q, want %q", got, "p/y")
	}
	if got := adjudOperandsOf(a, "", "ls l p"); got != "p/y" {
		t.Errorf("a link to a pruned directory: %q, want %q", got, "p/y")
	}
}

// Where the disk takes a name in any case, a link may spell the project, or a directory that holds it, in another
// case than the disk holds, and so may the path the project is opened by. Neither is walked, and a directory below
// the project is still judged by its place in it.
func TestAdjudSubjectRootCase(t *testing.T) {
	a := newAdjudTree(t)
	if same, err := a.w.FS.SameFile(a.w.Root+"/notes/run-4.md", a.w.Root+"/notes/RUN-4.md"); err != nil || !same {
		t.Skip("SKIP exact-names: this disk tells names in another case apart")
	}
	a.put("hold/proj/plain/y", "y")
	a.put("hold/proj/node_modules/x", "x")
	adjudLinks(a, "hold/proj/root", "../PROJ", "hold/proj/up", "../../HOLD",
		"hold/proj/l", "../PROJ/node_modules", "hold/proj/p", "../PROJ/plain")
	for _, at := range []string{"hold/proj/", "HOLD/PROJ/"} {
		for _, k := range []string{"ls root p", "ls up p", "ls l p"} {
			if got := adjudOperandsOf(a, at, k); got != "p/y" {
				t.Errorf("the project opened as %s, %s: %q, want %q", at, k, got, "p/y")
			}
		}
	}
}

// The text of a link may hold a byte that is not UTF-8, and the place it names is judged all the same: an exclusion
// that names the place leaves the link out, and ? takes the byte as one character. No case here tells the byte from
// U+FFFD. A link with the same byte to a place that no exclusion names stays in the subject. The place itself is not
// there, as a disk may take no such name, so that link cannot be read, and it is named.
func TestAdjudSubjectLinkBytes(t *testing.T) {
	a := newAdjudTree(t)
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["r/**"]}`)
	for _, f := range []string{"state/x", "plain/x", "r/a", "r/z"} {
		a.put(f, "x")
	}
	for _, k := range []struct{ exclude, to, want string }{
		{"state/**", "../state/b\xffd", "r/a r/z"},
		{"state/b?d", "../state/b\xffd", "r/a r/z"}, // the byte is one character
		{"state/**", "../plain/b\xffd", "CARRY-UNREADABLE: the subject file r/l cannot be read"},
		{"state/b?d", "../plain/b\xffd", "CARRY-UNREADABLE: the subject file r/l cannot be read"},
	} {
		a.put(adjudMapAt, strings.Replace(adjudMapTxt, "notes/run-{sprint}.md", k.exclude, 1))
		adjudLinks(a, "r/l", k.to)
		if to, err := os.Readlink(a.w.Root + "/r/l"); err != nil || to != k.to {
			t.Fatalf("the disk holds the link as %q, %v: the case is not made", to, err)
		}
		c, err := adjudOpen(a.w, "planning")
		if err != nil {
			t.Fatal(err)
		}
		now, err := c.subject("4", false).now()
		var files []string
		for _, f := range now.files {
			if !strings.HasPrefix(f.Path, "core/") {
				files = append(files, f.Path)
			}
		}
		got := strings.Join(files, " ")
		if err != nil {
			got = err.Error()
		}
		if got != k.want && !(strings.HasPrefix(k.want, "CARRY-") && strings.HasPrefix(got, k.want)) {
			t.Errorf("%s, a link to %q: %q, want %q", k.exclude, k.to, got, k.want)
		}
		a.drop(a.w.Root + "/r/l")
	}
}

// adjudGoneFS lists one name that is no longer there when it is looked at.
type adjudGoneFS struct{ base.FS }

func (f adjudGoneFS) ReadDir(dir string) ([]string, error) {
	names, err := f.FS.ReadDir(dir)
	return append(names, "went"), err
}

func TestAdjudSubjectWent(t *testing.T) {
	a := newAdjudTree(t)
	a.w.FS = adjudGoneFS{a.w.FS}
	files := map[string]bool{}
	if err := (&adjudSubject{w: a.w}).expand("notes/plan-4/**", files); err != nil || len(files) != 1 {
		t.Errorf("a file that went while the directory was read: %v %v", files, err)
	}
}

// A check `gate arms --repaired` named is judged afresh: a PASS from before the failing row clears nothing.
func TestAdjudCarryRepaired(t *testing.T) {
	a := newAdjudTree(t)
	a.judged()
	a.armed(adjudNow, `"stories":[]`, `"stories":[],"repaired":["5"]`)
	a.want(a.run("subjects", "planning", adjudNow), 0, "recorded")
	a.plans("ADJUDICATE 3 CARRY-REFUSED-CHECK\nADJUDICATE 5 CARRY-REPAIRED\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 3\n")

	for _, bad := range []string{`null`, `"5"`, `[""]`, `[5]`} {
		b := newAdjudTree(t)
		b.judged()
		b.armed(adjudNow, `"stories":[]`, `"stories":[],"repaired":`+bad)
		b.want(b.run("subjects", "planning", adjudNow), 0, "recorded")
		b.want(b.run("carry-plan", "planning", adjudNow), 2, "CARRY-REPAIRED-UNREADABLE")
	}
}
