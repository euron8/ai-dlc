package state

import (
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestRetroGateJudge(t *testing.T) {
	basetest.Beside(t)
	say := func(exit int, status, reason, printed string, f ...base.Finding) base.Result {
		return base.Result{Exit: exit, Status: status, Reason: reason, Printed: []byte(printed), Findings: f}
	}
	for _, c := range []struct{ name, examined, want string }{
		{"pass", "2", "x\tPASS\t2\treason=ok\trule exit 0: fine"},
		{"nothing examined", "0", "x\tSKIP\t0\treason=empty\trule exit 0: fine"},
		{"no count", "", "x\tSKIP\t0\treason=empty\trule exit 0: fine"},
		{"no number", "2x", "x\tSKIP\t0\treason=empty\trule exit 0: fine"},
	} {
		if got := retroGateJudge("x", "rule", say(0, "", "", "\nfine\n"), c.examined).row(); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	for _, c := range []struct {
		name string
		r    base.Result
		want string
	}{
		{"skip with a reason", say(0, "SKIP", "pre-adoption", "n"), "x\tSKIP\t3\treason=pre-adoption\trule exit 0: n"},
		{"could not run", say(2, "", "", "a.md:3 broken"), "x\tFAIL\t3\treason=could-not-run\trule exit 2: a.md:3 broken"},
		{"failed with no place", say(1, "", "", "bad\tthing"), "x\tFAIL\t3\treason=exit-1\trule exit 1: bad thing"},
		{"failed at a printed place", say(1, "", "", "bad\na.md:3: worse"), "x\tFAIL\t3\ta.md:3\trule exit 1: bad"},
		{"failed with a finding", say(1, "", "", "", base.Finding{Rule: "r", Path: "b.md", Line: 4, Text: "t"}), "x\tFAIL\t3\tb.md:4\trule exit 1: r: b.md:4: t"},
	} {
		if got := retroGateJudge("x", "rule", c.r, "3").row(); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	for n, want := range map[string]string{"0": "x\tPASS\t3\treason=ok\trule exit 0: fine", "2": "x\tPASS\t3\treason=ok\trule exit 0: unjudged=2 fine"} {
		r := base.Result{Printed: []byte("fine\n"), Values: map[string]string{"unjudged": n}}
		if got := retroGateJudge("x", "rule", r, "3").row(); got != want {
			t.Errorf("unjudged %s: %q", n, got)
		}
	}
	r := base.Result{Printed: []byte("fine\n"), Values: map[string]string{"unsafe": "3", "skipped": "2 5"}}
	if got := retroGateJudge("x", "rule", r, "3").row(); got != "x\tPASS\t3\treason=ok\trule exit 0: unsafe=3 skipped=2,5 fine" {
		t.Errorf("names not judged and checks skipped: %q", got)
	}
	if got := retroCut("a\u00e9\xffb", 3); got != "a\u00e9\xff" {
		t.Errorf("%q", got)
	}
}

func TestRetroGate(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns, basetest.In("deep"))
	for _, s := range []string{"provenance-block.json", "audit-anchors.json", "sprint-status.json", "pipeline-state-paths.json"} {
		k.schema(s)
	}
	k.shipped("core/skills/ai-dlc/artifact-path-grammar" + ".md")
	k.shipped("core/skills/ai-dlc/layer-contract.yaml")
	k.want("no document", 2, "", RetroGate, []string{"--sprint", "3"}, "is absent")
	k.put(retroDocRel("3"), "# Retro\n")
	k.commit("base")
	three := []string{"--sprint", "3"}
	k.put(retroDocRel("3"), "# Retro\n\n<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: bmad-party-mode\ninvoked_at: 2026-01-02T03:04:05Z\ntool_use_id: NOT_ACCESSIBLE\nmode: subagent\nlead_role: retro"+
		"\ntranscript_path: "+retroStateRel("party-mode-transcripts", "s3", "retro"+".md")+"@"+strings.Repeat("a", 40)+"\nfindings_critical: 0\nfindings_major: 0\nfindings_minor: 0\nSKILL_INVOCATION_PROVENANCE_END -->\n")
	k.want("a party-mode block", 1, "failed", RetroGate, three, "GATE-ARM retro-2 PASS examined=1 reason=ok ")
	k.put(retroDocRel("3"), "# Retro\n")
	k.want("no anchors file", 1, "failed", RetroGate, three, "GATE-ARM retro-2 FAIL examined=0 ", "GATE-ARM retro-3 FAIL examined=", "GATE-ARM retro-4 FAIL examined=0 ", "GATE-ARM retro-artifact-paths PASS examined=1 ")
	k.want("an entry", 0, "done", RetroAnchor, []string{"3"})
	// A name with a line end in it is printed as one line.
	bad := retroStateRel(retroPlanning, "notes-s9-\u2028.md")
	k.put(bad, "x")
	k.commit("a sprint number out of its place")
	k.want("anchors, and a bad path", 1, "failed", RetroGate, three, "GATE-ARM retro-4 PASS examined=1 reason=ok ", "GATE-ARM retro-artifact-paths FAIL examined=", `notes-s9-\u2028.md`)
	before := k.git("status", "--porcelain", "--ignored")
	r, _ := k.run(RetroGate, three...)
	if got := k.git("status", "--porcelain", "--ignored"); got != before {
		t.Errorf("the gate wrote: %s", got)
	}
	rows := strings.Split(r.Values["arms"], "\n")
	sum := 0
	for _, row := range rows {
		f := strings.Split(row, "\t")
		if len(f) != 5 {
			t.Fatalf("%q", row)
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			t.Errorf("%q", row)
		}
		sum += n
	}
	if len(rows) != 5 || r.Values["examined"] != strconv.Itoa(sum) {
		t.Errorf("%q", r.Values)
	}
	k.want("no sprint", 2, "", RetroGate, nil)
}

func TestRetroGateTotal(t *testing.T) {
	basetest.Beside(t)
	pass, skip, fail := retroGateArm{ID: "a", Verdict: "PASS", Examined: 2}, retroGateArm{ID: "b", Verdict: "SKIP"}, retroGateArm{ID: "c", Verdict: "FAIL", Examined: 3}
	for _, c := range []struct {
		arms                   []retroGateArm
		exit                   int
		outcome, examined, ids string
	}{
		{[]retroGateArm{pass, skip}, 0, "passed", "2", "ab"},
		{[]retroGateArm{fail, pass}, 1, "failed", "5", "ca"},
	} {
		r := retroGateTotal(c.arms)
		ids := ""
		for _, row := range retroLines(r.Values["arms"]) {
			ids += row[:1]
		}
		if r.Exit != c.exit || r.Values["outcome"] != c.outcome || r.Values["examined"] != c.examined || ids != c.ids {
			t.Errorf("%v: %d %q", c.arms, r.Exit, r.Values)
		}
	}
}

// The size arm fails for the snapshot and for the pool, and only warns of another record.
func TestRetroGateSize(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns)
	k.schema("provenance-block.json")
	k.schema("audit-anchors.json")
	k.schema("pipeline-state-paths.json")
	k.put(retroDocRel("3"), "# Retro\n")
	k.commit("base")
	three := []string{"--sprint", "3"}
	k.want("nothing too long", 1, "failed", RetroGate, three, "GATE-ARM retro-5 SKIP examined=0")
	for name, want := range map[string]string{record.SnapshotName: "FAIL", "audit-anchors" + ".md": "PASS", "planning-artifacts/prd" + ".md": "FAIL"} {
		k.put(retroStateRel(name), strings.Repeat("- a line of a record that is far too long for one reading of it\n", 5000))
		k.git("add", "-A")
		k.want(name, 1, "failed", RetroGate, three, "GATE-ARM retro-5 "+want+" examined=")
		k.git("rm", "-q", "-f", retroStateRel(name))
	}
}

// A teammate whose dispatch time nothing tells passes and is counted; a damaged record of the dispatches fails.
func TestRetroGateFlight(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest)
	for _, s := range []string{"provenance-block.json", "audit-anchors.json", "pipeline-state-paths.json"} {
		k.schema(s)
	}
	k.put(retroDocRel("3"), "# Retro\n")
	at := basetest.Start.Add(-time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	k.put(retroStateRel(record.SnapshotName), "## In-Flight Teammates\n\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n| a1 | dev | a file | "+at+" | in-flight |\n")
	k.commit("base")
	three := []string{"--sprint", "3"}
	k.want("no ledger", 1, "failed", RetroGate, three, "GATE-ARM retro-5 PASS examined=", " exit 0: unjudged=1 ")
	k.put(retroStateRel("spawn-ledger"+".jsonl"), "\x00\n")
	k.want("a damaged ledger", 1, "failed", RetroGate, three, "GATE-ARM retro-5 FAIL examined=", "reason=could-not-run")
}

func TestRetroFalseField(t *testing.T) {
	basetest.Beside(t)
	for line, want := range map[string]string{
		"Falsifier: `git log`": "ok git log", "- **Falsifier:** `a`": "ok a", "**falsifier**: `a`": "ok a", "\tFALSIFIER:`a`": "ok a",
		"Falsifier: `` a `b` ``": "ok a `b`", "Falsifier: ``a``": "ok a",
		"Falsifier: a": "bad ", "Falsifier: `a` b": "bad ", "Falsifier:": "bad ", "Falsifier: ` `": "bad ", "Falsifier: `` a `` b ``": "bad ", "Falsifier: ````": "bad ",
		"Falsifiers: `a`": "near ", "*Falsifier* : `a`": "near ", "Falsifier\u00a0: `a`": "near ", "\u00a0**Falsifier:** `a`": "near ", "-\u2003Falsifier: `a`": "near ",
		"FALS\u0130FIER: `a`": "near ", "FALS\u0130FIER: no span": "near ",
		"The Falsifier: `a`": " ", "Falsifier `a`": " ", "Fal\u017fifier: `a`": " ",
	} {
		if kind, command := retroFalseField(line); kind+" "+command != want {
			t.Errorf("%q: %q %q", line, kind, command)
		}
	}
}

func TestRetroFalsifiers(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t, basetest.In("deep"))
	k.rules()
	k.want("neither file", 1, "no-input", RetroFalsifiers, []string{"3"}, "HARD_BLOCK neither")
	report := retroScratchRel() + "/s3/falsifiers" + ".md"
	if k.there(report) {
		t.Error("a report of nothing")
	}
	k.put("f.txt", "one\n````\n")
	k.put(retroBacklogRel(), "## CO-1 first\n**Status:** OPEN\nFalsifier: `cat f.txt`\n\n## CO-2 second\n**Status:** CLOSED\nFalsifier: `cat f.txt`\n"+
		"\n## CO-3 third\n**Status:** DEFERRED\nFalsifier: `touch made`\n\n## CO-4 fourth\n**Status:** ODD\nFalsifier: `cat f.txt`\n\n## CO-5 fifth\nFalsifier: `cat f.txt`\n"+
		"\n## CO-6 sixth\n**Status:** PARTIAL\nFalsifier: `grep -c zzz f.txt`\n")
	k.want("the backlog alone", 0, "ran", RetroFalsifiers, []string{"3"}, "pending.md is absent", "FALSIFIER CO-1 "+retroBacklogRel()+":3 exit 0",
		"SKIPPED-CLOSED CO-2 ", "NOT-RUN CO-3 "+retroBacklogRel()+":11 (allowlist: ", "UNCLASSIFIED "+retroBacklogRel()+":15 CO-4: status ODD is outside", "CO-5: the entry has no Status line",
		"FALSIFIER CO-6 "+retroBacklogRel()+":22 exit 1", "RESULT ran=2 not_run=1 malformed=0 unclassified=2 closed=1 examined=6")
	if k.there("made") {
		t.Error("a refused command was run")
	}
	if text := k.get(report); !strings.Contains(text, "- output:\n\n`````text\none\n````\n`````\n") || strings.Count(text, "\n## ") != 6 {
		t.Errorf("%s", text)
	}
	k.put("docs/escalations/pending"+".md", "Falsifier: `cat f.txt`\n## [2026-01-01T00:00Z] a\nFalsifier: `cat f.txt`\n**Status:** OPEN\n## [2026-01-02T00:00Z] b\n**Status:** OPEN\n**Falsifier:** `cat f.txt`\nFalsifier: `cat f.txt`\n"+
		"**[E-4]** Status: RESOLVED\nFalsifier: `cat f.txt`\n\n**[E-5]** Status: HARD_BLOCK\n\n**[E-5]** Status: HARD_BLOCK\nFalsifier: `cat f.txt`\n")
	k.want("both files", 1, "malformed", RetroFalsifiers, []string{"3"}, "UNCLASSIFIED docs/escalations/pending"+".md:1 (no entry): ",
		"MALFORMED docs/escalations/pending"+".md:3 [2026-01-01T00:00Z] a: the Falsifier line is not after", "pending.md:8 [2026-01-02T00:00Z] b: a second Falsifier line in one entry (the first is line 7)",
		"SKIPPED-CLOSED **[E-4]** ", "FALSIFIER **[E-5]** docs/escalations/pending"+".md:15 exit 0", " examined=10")
	k.put("docs/escalations/pending"+".md", "\x00\n")
	k.want("escalations that are no text", 2, "", RetroFalsifiers, []string{"3"}, "pending"+".md: line 1 holds a NUL")
	k.put(retroBacklogRel(), "## CO-1 first\n\xff\n")
	k.want("a backlog that is no text", 2, "", RetroFalsifiers, []string{"3"}, "line 2 holds a NUL or bytes that are not UTF-8 text")
}

func TestRetroFalseBody(t *testing.T) {
	basetest.Beside(t)
	if got := retroFalseBody([]byte("\n\n")); got != "(no output)" {
		t.Errorf("%q", got)
	}
	long := strings.Repeat("\u00e9", 201) + "\n" + strings.Repeat("x\n", 40)
	got := retroLines(retroFalseBody([]byte(long)))
	if len(got) != 41 || got[0] != strings.Repeat("\u00e9", 200)+" [truncated]" || got[40] != "[truncated: 1 more line(s)]" {
		t.Errorf("%d %q", len(got), got[40])
	}
	if got := retroFalseFence("a"); got != "````" {
		t.Errorf("%q", got)
	}
}

func TestRetroCommit(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest)
	k.schema("pipeline-state-paths.json")
	k.shipped("core/skills/ai-dlc/core-manifest" + ".md")
	k.put("core/skills/a/SKILL"+".md", "# A skill\n")
	k.put("code", "1\n")
	k.put("CLAUDE.md", "# Rules\n\nRead it.\n")
	k.put(".gitignore", retroStateRel("spawn-ledger"+".jsonl")+"\n")
	k.commit("base")
	k.put("CLAUDE.md", "\xff\n")
	k.git("update-index", "--assume-unchanged", "CLAUDE.md")
	k.want("nothing", 0, "none", RetroCommit, []string{"3"}, "COMMIT: none") // the audit, which would refuse, did not run
	k.put("code", "2\n")
	k.put("loose", "2\n")
	k.put(retroDocRel("3"), "r\n")
	docs := []string{"docs/ai-dlc-feedback" + ".md", "docs/escalations/pending" + ".md", "docs/reviews/one.txt"}
	for _, d := range docs {
		k.put(d, "d\n")
	}
	k.put(retroStateRel("compaction-log"+".md"), "c\n")
	k.put(retroStateRel(record.StepChangesName), "s\n")
	k.put(retroStateRel("pipeline-paused"+".flag"), "")
	k.put(retroStateRel("spawn-ledger"+".jsonl"), "s\n")
	head := k.git("rev-parse", "HEAD")
	k.want("an audit that could not run", 2, "", RetroCommit, []string{"3"}, "COMMIT: HARD_BLOCK rule-file audit unevaluable; nothing committed")
	k.put("CLAUDE.md", "# Rules\n\nRead it [BL-12].\nAlways read it, when you can.\n\nSince 2026-01-02 it holds.\n")
	out := k.want("a gating finding", 1, "rule-files", RetroCommit, []string{"3"}, "COMMIT: HARD_BLOCK rule-file audit", "  EMBEDDED_DATE: CLAUDE.md:6: ", "then re-run `scripts/ai-dlc/go/ai-dlc retro commit 3`")
	if strings.Contains(out, "NOT JUDGED") || strings.Contains(out, " files\n") {
		t.Errorf("more than the findings that hold the commit:\n%s", out)
	}
	if k.git("rev-parse", "HEAD") != head || k.git("diff", "--cached", "--name-only") == "" {
		t.Error("a refusal keeps the changes staged and commits nothing")
	}
	// A soft word is a finding that does not hold the commit.
	k.put("CLAUDE.md", "# Rules\n\nThe dev should attach evidence; a gap is a violation.\n")
	k.want("done", 0, "committed", RetroCommit, []string{"3"}, "COMMIT: ")
	if got := k.git("show", "--name-only", "--format=%s", "HEAD"); got != "docs(retro): sprint 3 retrospective, reviews, and process improvements\n\n"+retroStateRel("compaction-log"+".md")+"\n"+retroStateRel(record.StepChangesName)+"\ncode\n"+docs[0]+"\n"+docs[1]+"\n"+retroDocRel("3")+"\n"+docs[2] {
		t.Errorf("%s", got)
	}
}

func TestRetroRotatePlan(t *testing.T) {
	basetest.Beside(t)
	b := func(s string) []byte {
		if s == "-" {
			return nil
		}
		return append([]byte{}, s...)
	}
	const head = "# Gate Log\n"
	old := head + "## Gate Log: Sprint 2\n"
	for _, c := range []struct {
		name, live, archive string
		committed           bool
		want                string
	}{
		{"no log", "-", "-", false, retroRotateAbsent},
		{"first time", old, "-", false, retroRotateMove},
		{"again", head, "x", false, retroRotateDone},
		{"lines after the rotation", head + "new\n", "x", true, retroRotateDone},
		{"lines, and no rotation on record", head + "new\n", "x", false, retroRotateRefused},
		{"ended between the two writes", old, "<!-- covers s2..s3 -->\n" + old, false, retroRotateMove},
	} {
		if got := retroRotatePlan(b(c.live), b(c.archive), []byte(head), "3", c.committed); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
	for text, want := range map[string]string{"Gate Log: Sprint 3\nGate Log: Sprint 12": "", "Gate Log: Sprint 12\nGate Log: Sprint 2": "<!-- covers s2..s3 -->\n", "none": ""} {
		if got := string(retroRotated([]byte(text), "3")); got != want+text {
			t.Errorf("%q", got)
		}
	}
	if got := string(retroRotated([]byte("Gate Log: Sprint 2"), "")); got != "Gate Log: Sprint 2" {
		t.Errorf("%q", got)
	}
}

var finishAt = map[string]string{"gate": retroStateRel(retroImpl, "gate-log"+".md"), "gateOld": retroStateRel(retroImpl, "s3", "gate-log-archive"+".md"),
	"log": retroStateRel("compaction-log" + ".md"), "logOld": retroStateRel(retroImpl, "s3", "compaction-log-archive"+".md"),
	"anchors": retroStateRel("audit-anchors" + ".md"), "words": "words.txt"}

// finishMade is a project whose sprint 3 is merged and anchored, with a remote that has it.
var finishMade = retroPrepare(func(x *retroMaking) {
	x.schema("pipeline-state-paths.json")
	x.schema("audit-anchors.json")
	x.put(retroStateRel("keep"), "")
	x.verb("", record.SnapshotUpdate, "--init", "retro"+".md", "3")
	x.put(finishAt["gate"], "# Gate Log\n## Gate Log: Sprint 2\nx\n")
	x.put(finishAt["log"], "c\n")
	x.verb("done", RetroAnchor, "3")
	x.put(retroDocRel("3"), "# Retro\n<!-- retro-commentary-amendment s30 -->\n")
	x.commit("merged")
	x.remote()
})

func finishNew(t *testing.T, why ...basetest.WhyChange) (*retroKit, map[string]string) {
	t.Helper()
	k := retroFrom(t, finishMade, why)
	k.put(retroScratchRel()+"/s3/deep/x", "x")
	k.put("kept/y", "y")
	if err := os.Symlink(k.w.Root+"/kept", k.w.Root+"/"+retroScratchRel()+"/link"); err != nil {
		t.Fatal(err)
	}
	k.put("words.txt", "Good work.\n")
	return k, maps.Clone(finishAt)
}

func TestRetroFinish(t *testing.T) {
	basetest.Beside(t)
	k, at := finishNew(t, basetest.BetweenRuns)
	merged := k.git("rev-parse", "HEAD")
	if !strings.Contains(k.get(retroStateRel(record.SnapshotName)), "\n- scope_confirmed_cite: ") {
		t.Fatal("the snapshot has no routing key to take out")
	}
	k.put("loose", "mine\n")
	k.git("add", "loose")
	args := []string{"3", "7", "--commentary-file", "words.txt"}
	k.want("done", 0, "closed", RetroFinish, args, "operator commentary committed", "ROTATE: "+at["gate"]+" -> "+at["gateOld"], "rotation committed",
		"audit-anchor backfilled with "+merged, "terminal snapshot committed", "FINISH: sprint 3 closed and pushed")
	for rel, want := range map[string]string{at["gate"]: "# Gate Log\n", at["log"]: "", at["logOld"]: "c\n",
		at["gateOld"]:    "<!-- covers s2..s3 -->\n# Gate Log\n## Gate Log: Sprint 2\nx\n",
		retroDocRel("3"): "# Retro\n<!-- retro-commentary-amendment s30 -->\n\n<!-- retro-commentary-amendment s3 -->\n## Operator Commentary\n\nGood work.\n", "kept/y": "y"} {
		if got := k.get(rel); got != want {
			t.Errorf("%s holds %q", rel, got)
		}
	}
	if text := k.get(at["anchors"]); !strings.Contains(text, "\n- sprint: 3\n  sha: "+merged+"\n  closed_at: 20") || strings.Contains(text, "at: PENDING") {
		t.Errorf("the anchors hold %s", text)
	}
	if k.there(retroScratchRel()) {
		t.Error("the scratch is still there")
	}
	if text := k.get(retroStateRel(record.SnapshotName)); strings.Contains(text, "scope_confirmed_cite") || !strings.Contains(text, "(sprint 3 closed") {
		t.Errorf("the snapshot holds %s", text)
	}
	if got := k.git("log", "--reverse", "--format=%s", merged+"..HEAD"); got != "docs(retro): s3 operator commentary\nchore(s3): rotate gate-log, compaction-log and gate-adjudication post-retro-merge\nchore(s3): backfill audit-anchor SHA after retro PR #7 merge\nchore(s3): finalize snapshot — sprint 3 closed" {
		t.Errorf("%s", got)
	}
	if got := k.git("show", "--name-only", "--format=", "HEAD^"); got != at["anchors"] {
		t.Errorf("the backfill's commit holds %s", got)
	}
	if got := k.git("diff", "--cached", "--name-only"); got != "loose" {
		t.Errorf("staged: %s", got)
	}
	head := k.git("rev-parse", "HEAD")
	if k.git("rev-parse", "origin/main") != head {
		t.Error("not pushed")
	}
	// A compaction between two runs writes to the fresh log.
	k.put(at["log"], "later\n")
	k.want("again", 0, "closed", RetroFinish, args, "already rotated to")
	if k.git("rev-parse", "HEAD") != head || k.get(at["log"]) != "later\n" || k.get(at["logOld"]) != "c\n" {
		t.Errorf("the second run: %s", k.git("log", "--oneline", "--stat", head+"..HEAD"))
	}
	k.git("commit", "-q", "-m", "later", "--", at["log"])
	head = k.git("rev-parse", "HEAD")
	k.want("a third time", 0, "closed", RetroFinish, args)
	if k.git("rev-parse", "HEAD") != head {
		t.Error("a run with nothing to do made a commit")
	}
}

// The finish that moves the snapshot to the retro step commits the row it adds, also when the project had no record yet, and
// leaves nothing behind in the state directory.
func TestRetroFinishCommitsStepChange(t *testing.T) {
	basetest.Beside(t)
	k, _ := finishNew(t, basetest.OnlyThisTest)
	rel, snap := retroStateRel(record.StepChangesName), retroStateRel(record.SnapshotName)
	k.put(snap, strings.Replace(k.get(snap), "current_step_file: retro.md", "current_step_file: sprint-review.md", 1))
	k.git("rm", "-q", "--cached", "--", rel)
	if err := k.w.FS.Remove(k.w.Root + "/" + rel); err != nil {
		t.Fatal(err)
	}
	k.git("commit", "-q", "-m", "at the review", "--", snap, rel)
	k.want("done", 0, "closed", RetroFinish, []string{"3", "7"}, "terminal snapshot committed")
	rows, skipped := record.StepChangesParse([]byte(k.get(rel)))
	if len(rows) != 1 || skipped != 0 || rows[0].From != "sprint-review.md" || rows[0].To != "retro.md" || rows[0].Sprint != "3" {
		t.Errorf("the record holds %+v, %d skipped", rows, skipped)
	}
	if got := k.git("show", "--name-only", "--format=", "HEAD"); got != snap+"\n"+rel {
		t.Errorf("the last commit holds %s", got)
	}
	if got := k.git("status", "--porcelain", "--", record.OutputName); got != "" {
		t.Errorf("left behind: %s", got)
	}
}

// finishRouting puts lines in the snapshot's position and others in a section of their own at its end.
func finishRouting(k *retroKit, position, elsewhere string) {
	k.t.Helper()
	rel, head := retroStateRel(record.SnapshotName), "## "+deployPosition+"\n"
	text := k.get(rel)
	if strings.Count(text, head) != 1 {
		k.t.Fatalf("the snapshot is %s", text)
	}
	text = strings.Replace(text, head, head+position, 1)
	if elsewhere != "" {
		text = strings.TrimRight(text, "\n") + "\n\n## Elsewhere\n" + elsewhere
	}
	k.put(rel, text)
}

// A routing key the writer cannot take out holds the close: nothing is pushed and the snapshot keeps its bytes.
func TestRetroFinishRoutingKey(t *testing.T) {
	basetest.Beside(t)
	k, _ := finishNew(t)
	rel, trunk := retroStateRel(record.SnapshotName), k.git("rev-parse", "HEAD")
	const key = "- scope_confirmed: none\n"
	full := k.get(rel)
	clean := strings.Replace(full, key, "", 1)
	if clean == full {
		t.Fatalf("the snapshot is %s", full)
	}
	snapshot := finishPart(func(f *retroFinishing, _ string) error { return f.snapshot() })
	for _, c := range []struct {
		name, position, elsewhere string
		run                       func(base.World, []string) base.Result
	}{{"twice", "- scope_confirmed: a\n- scope_confirmed: b\n", "", RetroFinish}, {"in another section", "", "- scope_confirmed: a\n", snapshot}} {
		k.put(rel, clean)
		finishRouting(k, c.position, c.elsewhere)
		held := k.get(rel)
		k.want(c.name, 2, "", c.run, []string{"3", "7"}, "terminal snapshot write refused")
		if k.get(rel) != held {
			t.Errorf("%s: the snapshot was written", c.name)
		}
		if c.name == "twice" && k.git("rev-parse", "origin/main") != trunk { // the other row cannot push
			t.Error("the sprint was pushed")
		}
	}
	// The nearest miss: a line that only mentions the key.
	k.put(rel, clean)
	finishRouting(k, "", "- the scope_confirmed: key is gone\n")
	k.want("a mention", 0, "done", snapshot, []string{"3", "7"})
}

func TestRetroFinishRefused(t *testing.T) {
	basetest.Beside(t)
	k, at := finishNew(t, basetest.BetweenRuns)
	head := k.git("rev-parse", "HEAD")
	k.want("no commentary file", 1, "no-commentary", RetroFinish, []string{"3", "7", "--commentary-file", "no\u2028ne"}, "HARD_BLOCK commentary file", `no\u2028ne`)
	k.want("arguments", 2, "", RetroFinish, []string{"3", "7", "words.txt"})
	k.put(at["gateOld"], "another\n")
	k.want("another archive", 1, "archive-exists", RetroFinish, []string{"3", "7"}, "ROTATE: HARD_BLOCK "+at["gateOld"])
	if k.get(at["gateOld"]) != "another\n" || !strings.Contains(k.get(at["gate"]), "Sprint 2") {
		t.Error("the refused rotation wrote")
	}
	if err := os.Remove(k.w.Root + "/" + at["gateOld"]); err != nil {
		t.Fatal(err)
	}
	retroRotates.Store(k.w.Root, func(w base.World, args []string) base.Result {
		w.Stdout.Write([]byte("REMEDY: do " + strings.Join(args, " ") + "\n"))
		return base.Result{Exit: 1}
	})
	k.want("the gate refuses", 1, "rotation-refused", RetroFinish, []string{"3", "7"}, "REMEDY: do --sprint s3 --apply", "refused; apply its printed remedy and re-run `scripts/ai-dlc/go/ai-dlc retro finish 3 7`")
	if k.git("rev-parse", "HEAD") != head || k.git("rev-parse", "origin/main") != head {
		t.Error("a refused run committed or pushed")
	}
	retroRotates.Delete(k.w.Root)
	// The remote refuses: what the hook recorded decides, not what the push printed.
	k.git("remote", "set-url", "--push", "origin", k.w.Root+"/nowhere")
	k.want("a failed push", 1, retroPushNoVerdict, RetroFinish, []string{"3", "7"}, "ROTATE: ", "HARD_BLOCK push failed")
	if ok, err := record.HandoffPaused(k.w); err != nil || !ok {
		t.Errorf("the pause flag: %v %v", ok, err)
	}
	k.git("checkout", "-q", "-b", "other")
	k.want("another branch", 1, "not-on-main", RetroFinish, []string{"3", "7"}, "HARD_BLOCK not on main")
	k.git("checkout", "-q", "-B", "main", head)
	k.put("n", "n")
	k.commitStaged("on the trunk")
	k.git("update-ref", "refs/remotes/origin/main", k.git("rev-parse", "HEAD"))
	k.git("reset", "-q", "--soft", "HEAD^")
	k.want("behind", 1, "not-on-main", RetroFinish, []string{"3", "7"}, "main lacks origin/main")
}

// Without the rules file no status set is known, and no entry of the escalation file can be judged.
func TestRetroFalsifiersNoRules(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.put("docs/escalations/pending"+".md", "## [2026-01-02T00:00Z] b\n**Status:** HARD_BLOCK\nFalsifier: `cat f.txt`\n")
	k.want("no rules", 2, "", RetroFalsifiers, []string{"3"}, "could not be read: ask `scripts/ai-dlc/go/"+"ai-dlc ")
}
