package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

var sceneLayouts = map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}}

// Must-not 1, 2, 6: with nothing there, every look-up says what it looked for, exits 0 and leaves the project as
// it was; a call it cannot take is exit 2 and prints no row.
func TestLookOnNothing(t *testing.T) {
	for name, opts := range sceneLayouts {
		s := sceneNew(t, opts...)
		s.put("tasks/README", "x")
		s.quiet(func() {
			for _, c := range [][]string{
				{LookStoryVerb, "1-2"}, {LookRoundVerb, "stories"}, {LookRoundVerb, "--dir", "nowhere"}, {LookRoundVerb, "--sprint", "3", "stories"},
				{LookGateVerb, "planning", "--tasks-dir", s.abs("tasks")}, {LookGateVerb, "1-2", "--sprint", "3", "--tasks-dir", s.abs("tasks")},
				{LookTaskVerb, "x", "--tasks-dir", s.abs("tasks")}, {LookTaskVerb, "newest", "--tasks-dir", s.abs("gone")},
				{LookRuleVerb, "gate", "planning"}, {LookScriptVerb, "no", "such"},
			} {
				out, res := s.run(0, c[0], c[1:]...)
				if res.Values["unresolved"] == "0" || !strings.HasSuffix(out, " unresolved\n") || len(res.PrintedErr) != 0 {
					t.Errorf("%s %q: %s%s", name, c, out, res.PrintedErr)
				}
				for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
					if !lookOpens("ABSENT ", "UNRESOLVED ", "look: ")(line) {
						t.Errorf("%s %q: %q", name, c, line)
					}
				}
			}
			for _, c := range [][]string{
				{LookStoryVerb}, {LookStoryVerb, "x"}, {LookStoryVerb, "1-2", "1-3"}, {LookStoryVerb, "1-2", "--sprint", "0"}, {LookStoryVerb, "1-2", "--sprint", "x"},
				{LookStoryVerb, "--other", "1-2"}, {LookRoundVerb}, {LookRoundVerb, "a/b"}, {LookRoundVerb, "a", "--pass", "0"}, {LookRoundVerb, "a", "--from", "0"},
				{LookRoundVerb, "a", "--dir", "b"}, {LookRoundVerb, "--dir", "b", "--pass", "1"}, {LookGateVerb}, {LookGateVerb, ".."},
				{LookGateVerb, "planning", "--gate", "1"}, {LookTaskVerb}, {LookTaskVerb, "a/b"}, {LookCitesVerb}, {LookCitesVerb, "f", "--cite", "a:1"},
				{LookCitesVerb, "--cite", "a:1", "--finding", "F-1"}, {LookCitesVerb, "f", "--context", "-1"}, {LookScriptVerb}, {LookRuleVerb}, {LookRuleVerb, ""},
				{LookScriptVerb, "look", "--root", "nowhere"}, {LookCitesVerb, "no-such-file"},
			} {
				if _, res := s.run(2, c[0], c[1:]...); len(res.Printed) != 0 || len(res.PrintedErr) == 0 {
					t.Errorf("%s %q: %q %q", name, c, res.Printed, res.PrintedErr)
				}
			}
		})
	}
}

// Must-not 26: every form's command is a verb of the program, and the table names each verb once.
func TestReplacedT3(t *testing.T) {
	verbs := map[string]bool{}
	for _, v := range base.Verbs() {
		verbs[v.Name] = true
	}
	want := []string{LookStoryVerb, LookRoundVerb, LookScriptVerb, LookGateVerb, LookTaskVerb, LookCitesVerb, LookRuleVerb, DriveMergeVerb, DriveJoinVerb}
	var got []string
	for _, r := range replacedT3Verbs() {
		got = append(got, r[2])
		if !verbs[r[2]] {
			t.Errorf("%s is no verb", r[2])
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for _, v := range []string{round.MergeAdversarialVerb, record.SnapshotUpdateVerb} {
		if !verbs[v] {
			t.Errorf("a printed command names %s, which is no verb", v)
		}
	}
}

func TestLookScript(t *testing.T) {
	s := sceneNew(t)
	out, _ := s.run(0, LookScriptVerb, "drive", "merge")
	at := slices.IndexFunc(base.Verbs(), func(v base.Verb) bool { return v.Name == DriveMergeVerb })
	if usage := base.Verbs()[at].Usage; !strings.HasPrefix(usage, driveUsage) || out != lookProgram+" "+DriveMergeVerb+" "+usage+"\nlook: 1 rows, 0 unresolved\n" {
		t.Errorf("%q", out)
	}
	out, _ = s.run(0, LookScriptVerb, "drive")
	s.has(out, "ai-dlc drive join …", "ai-dlc drive merge …", "look: 2 rows, 0 unresolved")
	out, _ = s.run(0, LookScriptVerb, "driv")
	s.has(out, "ABSENT verb driv …", "look: 1 rows, 1 unresolved")
}

// lookSprint is a project with sprint 3 at a commit: story 3-1 and story 3-10.
func lookSprint(t *testing.T, opts ...basetest.Option) (s *scene, story string) {
	t.Helper()
	s = sceneNew(t, opts...)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(schema, sceneSchema(t))
	s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\nstories:\n"+
		"  story-3-1:\n    status: review\n    file: story-3-1-alpha.md\n  story-3-10:\n    status: ready\n    file: story-3-10-beta.md\n")
	story = scenePlanning + "/s3/stories/story-3-1-alpha.md"
	s.put(story, "---\n"+"status"+": review\n---\n\n# Story\n")
	s.put(scenePlanning+"/s3/stories/story-3-10-beta.md", "---\n"+"status"+": ready\n---\n")
	s.commit()
	return s, story
}

// sceneSchema is the schema of the repository this test lives in.
func sceneSchema(t *testing.T) string {
	t.Helper()
	for dir := "."; len(dir) < 60; dir += "/.." {
		for _, p := range []string{"/core/schemas/", "/.claude/schemas/"} {
			if data, err := os.ReadFile(dir + p + "sprint-status.json"); err == nil {
				return string(data)
			}
		}
	}
	t.Fatal("no schema above this test")
	return ""
}

// Must-not 2, 6, 8: the entry as HEAD has it, a changed story file flagged, and no other story's rows.
func TestLookStory(t *testing.T) {
	for name, opts := range sceneLayouts {
		s, story := lookSprint(t, opts...)
		s.put("docs/reviews/s3/3-1-review.md", "x\nverdict: APPROVED\nreviewed-sha: abc\n")
		s.put("docs/reviews/s3/3-10-review.md", "verdict: OTHER\n")
		s.put("docs/reviews/s3/3-1-empty.md", "nothing\n")
		s.put("docs/"+"escalations/pending"+".md", "## 3-10 other\n## Story 3.1 stuck\n")
		s.put(record.OutputName+"/spawn-ledger.jsonl", `{"ts":"T1","sprint":3,"name":"dev-3-1","role":"dev"}`+"\n"+`{"ts":"T2","sprint":3,"name":"dev-3-10","role":"dev"}`+"\nnot json\n")
		s.put(sceneImpl+"/gate-log.md", "## Gate 3-10\n## Gate 1 story-3-1 PASS\n")
		s.quiet(func() {
			out, _ := s.run(0, LookStoryVerb, "3.1")
			s.has(out, "at …", "row story-3-1 status=review file=story-3-1-alpha.md resolved="+story, "story-status@…", "docs/reviews/s3/3-1-empty.md: no verdict:…",
				"docs/reviews/s3/3-1-review.md:2:verdict: APPROVED", record.OutputName+"/spawn-ledger.jsonl:1 ts=T1 name=dev-3-1 role=dev shard=-", "UNRESOLVED "+record.OutputName+"/spawn-ledger.jsonl: 1 damaged …",
				"ABSENT "+record.OutputName+"/.beat-inflight (no beat in flight)", "docs/"+"escalations/pending"+".md:2:## Story 3.1 stuck", sceneImpl+"/gate-log.md:2:## Gate 1 story-3-1 PASS")
			s.hasNot(out, "3-10", "DIRTY")
			if name == "distribution" {
				out, _ = s.run(0, LookStoryVerb, "3-2")
				s.has(out, "ABSENT implementation-view entry for story 3-2 at HEAD", "ABSENT review file docs/reviews/s3/3-2-*.md", "ABSENT spawn-ledger row naming story 3-2", "ABSENT gate-log heading naming story 3-2")
			}
		})
		// The working tree moves on; the entry shown stays HEAD's.
		s.put(story, "---\n"+"status"+": done\n---\n")
		s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\n")
		s.quiet(func() {
			out, _ := s.run(0, LookStoryVerb, "3-1")
			s.has(out, "row story-3-1 status=review …", "DIRTY "+story+" …", story+":2:"+"status"+": done")
		})
	}
}

// Must-not 1: a file that is no plain file is said, and never opened: a pipe would hold the reader.
func TestLookReadNoFile(t *testing.T) {
	s := sceneNew(t)
	s.put("d/x", "")
	if _, there, err := lookRead(s.w, s.abs("d")); !there || err == nil || err.Error() != "it is no regular file" {
		t.Errorf("a directory: %v %v", there, err)
	}
	if _, there, err := lookRead(s.w, s.abs("gone")); there || err != nil {
		t.Errorf("nothing: %v %v", there, err)
	}
	s.link("gone", "dead")
	if _, there, err := lookRead(s.w, s.abs("dead")); !there || err == nil {
		t.Errorf("a link to nothing: %v %v", there, err)
	}
}

// Must-not 8: a lease that has run out is no beat in flight.
func TestLookStoryLease(t *testing.T) {
	s, _ := lookSprint(t)
	for _, c := range []struct {
		until int64
		word  string
	}{{1, "in flight"}, {-1, "run out"}} {
		s.put(record.LeasePath(s.w), fmt.Sprintf("%d %d\n", s.w.Now().Unix()+c.until, 77))
		out, _ := s.run(0, LookStoryVerb, "3-1")
		if !strings.Contains(out, ": "+c.word+", until=") {
			t.Errorf("no %q in:\n%s", c.word, out)
		}
	}
}

// Must-not 15: the newest gate state by the time it was written, never a set-aside or another gate's.
func TestLookGateStory(t *testing.T) {
	s := sceneNew(t)
	dir := record.MergePlanDir(s.w, "3")
	plan := func(name string, minute int) string {
		path := s.put(dir+"/"+name, "verdict: "+name+"\nother: x\n"+record.LookPlanGateLog+": a\n"+record.LookPlanGateLog+": b\n")
		s.at(path, minute)
		return lookRel(s.w.Root, path)
	}
	s.put(dir+"/3-9-g1-p1.plan", "sha: abc\ncaptures: d\nnot-a-key: x\n")
	first := plan("3-1-g1-p2.plan", 5)
	second := plan("3-1-g2-p1.plan", 9)
	plan("3-1-g2-p2.plan.bak", 20)
	plan("3-10-g2-p3.plan", 20)
	plan("3-2-g1-p2.plan", 7)
	last := plan("3-2-g1-p10.plan", 7)
	dirRel := lookRel(s.w.Root, dir)
	s.put("tasks/a.output", "text\n")
	s.quiet(func() {
		out, _ := s.run(0, LookGateVerb, "3-1", "--sprint", "3", "--tasks-dir", s.abs("tasks"))
		s.has(out, second+": "+record.LookPlanGateLog+" lines=2", "ABSENT task output holding a GATE-RUN line")
		s.hasNot(out, "g1-p2", "3-10", ".bak")
		out, _ = s.run(0, LookGateVerb, "3-1", "--sprint", "3", "--gate", "1", "--tasks-dir", s.abs("tasks"))
		s.has(out, first+": "+record.LookPlanGateLog+" lines=2")
		s.hasNot(out, "g2-p1")
		out, _ = s.run(0, LookGateVerb, "3-2", "--sprint", "3", "--tasks-dir", s.abs("tasks"))
		s.has(out, last+": "+record.LookPlanGateLog+" lines=2")
		s.hasNot(out, "3-2-g1-p2.")
		out, _ = s.run(0, LookGateVerb, "3-1", "--sprint", "3", "--gate", "3", "--tasks-dir", s.abs("tasks"))
		s.has(out, "ABSENT gate-transition plan …")
		// The plan's own keys, and no other line of it.
		out, _ = s.run(0, LookGateVerb, "3.9", "--sprint", "3", "--tasks-dir", s.abs("tasks"))
		s.has(out, dirRel+"/3-9-g1-p1.plan:1:sha: abc", dirRel+"/3-9-g1-p1.plan:2:captures: d")
		s.hasNot(out, "not-a-key")
		// A longer id is another story's, and a word with a name in it is no story.
		for _, word := range []string{"3-1-2", "3-1-alpha", "story-3-1"} {
			out, _ = s.run(0, LookGateVerb, word, "--sprint", "3", "--tasks-dir", s.abs("tasks"))
			s.has(out, "ABSENT …")
			s.hasNot(out, ".plan:", "lines=")
		}
	})
}

// Must-not 15: a type's ledger is not that of a longer type, and a check that is not PASS is never left out.
func TestLookGateType(t *testing.T) {
	s := sceneNew(t)
	dir := record.CheckpointDir(s.w)
	ledger := func(name, text string, minute int) { s.at(s.put(dir+"/"+name, text), minute) }
	ledger("sprint-20300101T000000Z.tsv", "1\tPASS\tT1\t\n2\tFAIL\tT1\tx\n2\tPASS\tT2\t\n3\tFAIL\tT1\tbroken\n4\tWAIVED\tT1\tw\n", 5)
	ledger("sprint-20291231T000000Z.tsv", "6\tFAIL\tT\told\n", 0)
	ledger("sprint-20300105T000000Z.tsv", "7\tFAIL\tT\told\n", 1)
	s.put(dir+"/sprint-20300106T000000Z.tsv/x", "")
	ledger("sprint-20300102T000000Z.tsv.bak", "9\tFAIL\tT\t\n", 30)
	ledger("sprint-review-20300103T000000Z.tsv", "8\tPASS\tT1\t\n", 20)
	var rows []record.LookWorklistRow
	for i := 1; i <= 7; i++ {
		rows = append(rows, record.LookWorklistRow{Check: fmt.Sprint(i), Offset: i, Limit: 10})
	}
	if _, err := record.LookWorklistWrite(s.w, "sprint-20300101T000000Z", rows); err != nil {
		t.Fatal(err)
	}
	s.put("tasks/a.output", "x\n")
	tasks := []string{"--tasks-dir", s.abs("tasks")}
	out, _ := s.run(0, LookGateVerb, append([]string{"sprint"}, tasks...)...)
	at := lookRel(s.w.Root, dir)
	s.has(out, "UNRESOLVED "+at+"/sprint-20300106T000000Z.tsv (cannot be read)", at+"/sprint-20300101T000000Z.tsv: checks=4 pass=2", at+"/sprint-20300101T000000Z.tsv: 3 FAIL T1 broken", at+"/sprint-20300101T000000Z.tsv: 4 WAIVED T1 w")
	s.hasNot(out, "review", ": 9 ", ": 7 FAIL", ": 6 FAIL", "every check PASS")
	if n := strings.Count(out, rows[4].Line()); !strings.Contains(out, ": checks=7\n") || n != 1 || strings.Contains(out, rows[5].Line()) {
		t.Errorf("the worklist:\n%s", out)
	}
	out, _ = s.run(0, LookGateVerb, append([]string{"sprint-review"}, tasks...)...)
	s.has(out, at+"/sprint-review-20300103T000000Z.tsv: checks=1 pass=1", at+"/sprint-review-20300103T000000Z.tsv: every check PASS", "ABSENT worklist …")
	out, _ = s.run(0, LookGateVerb, append([]string{"retro"}, tasks...)...)
	s.has(out, "ABSENT checkpoint ledger …")
}

// Must-not 16: the newest task output, its own lines, and nothing said of an exit it does not print.
func TestLookTask(t *testing.T) {
	s := sceneNew(t)
	s.at(s.put("tasks/a.output", "exit code 3\nEXIT=1\nexited\nrc=2\n"), -10)
	s.at(s.put("tasks/b.output", strings.Repeat("line\n", 9)+"last"), -5)
	s.at(s.put("tasks/.c.output", "x\n"), 0)
	s.at(s.put("tasks/d.outputs", "x\n"), 0)
	s.quiet(func() {
		out, _ := s.run(0, LookTaskVerb, "newest", "--tasks-dir", s.abs("tasks"))
		s.has(out, round.WaitWordDelivered+"…", s.abs("tasks/b.output")+" lines=10 last written 5m0s ago", "tasks/b.output: no GATE-RESULT, GATE-RUN or exit line", s.abs("tasks/b.output")+":3: line",
			s.abs("tasks/b.output")+":10: last", "look: …")
		s.hasNot(out, ":2: line", "a.output")
		s.c.SetEnv(lookTasksEnv, s.abs("tasks"))
		out, _ = s.run(0, LookTaskVerb, "a")
		s.has(out, "tasks/a.output:1:exit code 3", "tasks/a.output:2:EXIT=1", "tasks/a.output:4:rc=2", s.abs("tasks/a.output")+":3: exited")
		s.hasNot(out, "tasks/a.output:3:exited")
		out, _ = s.run(0, LookTaskVerb, "c")
		s.has(out, "ABSENT task output c.output")
	})
	s.link("gone", "tasks/e.output")
	out, _ := s.run(0, LookTaskVerb, "newest", "--tasks-dir", s.abs("tasks"))
	s.has(out, "UNRESOLVED 1 task outputs in …")
}

// Must-not 16: only this project's own task directories, each once however it is reached.
func TestLookTaskDirs(t *testing.T) {
	s := sceneNew(t)
	l, _, _ := lookStart(s.w, LookTaskVerb, nil, nil)
	slug := record.TranscriptSlug(l.w.Root)
	s.put("r/claude-5/"+slug+"/one/tasks/a.output", "x")
	s.put("r/claude-5/other/two/tasks/a.output", "x")
	s.put("r/else/"+slug+"/three/tasks/a.output", "x")
	s.put("r/claude-5/"+slug+"/four/file", "x")
	if err := os.Chmod(s.abs("r/claude-5"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.link("r", "r2")
	if got := l.taskDirs([]string{s.abs("r2"), s.abs("r"), s.abs("no")}); !slices.Equal(got, []string{s.abs("r2/claude-5/" + slug + "/one/tasks")}) {
		t.Errorf("%q", got)
	}
}

// Must-not 17: a rule is a place to read, never its text.
func TestLookRule(t *testing.T) {
	for name, skill := range map[string]string{"distribution": "core/skills/ai-dlc", "installed": ".claude/skills/ai-dlc"} {
		s := sceneNew(t, sceneLayouts[name]...)
		anchor := func(id string) string { return "<!-- CHECK_LOADED: " + id + " -->\n" }
		s.put(skill+"/steps/gate-validation.md", "# Gate\n\n<!-- GATE_MANIFEST"+" v1 -->\n| universal | 1 |\n| planning | 7 |\n<!-- GATE_MANIFEST"+"_END -->\n\n### 1. One\n"+
			anchor("1")+"body one SECRET\n\n### 7. Seven\n"+anchor("7")+"body\n")
		s.put(skill+"/extensions/x/arms.md", "# X\n## Arm\n"+anchor("X1")+"t\n")
		s.put(skill+"/steps/plan.md", "# Plan\nSome Phrase here\n### deep\nmore\n## Two\n```\n# fenced\n```\nsome phrase\nand some PHRASE\n")
		s.quiet(func() {
			out, _ := s.run(0, LookRuleVerb, "gate", "planning")
			s.has(out, skill+"/steps/gate-validation.md:1 offset=1 limit=15 checks=1,7")
			s.hasNot(out, "SECRET")
			out, _ = s.run(0, LookRuleVerb, "gate", "nope")
			s.has(out, "UNRESOLVED read plan for gate nope …")
			out, _ = s.run(0, LookRuleVerb, "check", "7")
			s.has(out, skill+"/steps/gate-validation.md:12 offset=12 limit=3 ### 7. Seven", "look: 1 rows, 0 unresolved")
			out, _ = s.run(0, LookRuleVerb, "check", "X1")
			s.has(out, skill+"/extensions/x/arms.md:2 offset=2 limit=3 ## Arm")
			out, _ = s.run(0, LookRuleVerb, "check", "X")
			s.has(out, "ABSENT anchor of check X in …")
			out, _ = s.run(0, LookRuleVerb, "plan")
			s.has(out, skill+"/steps/plan.md:1 offset=1 limit=10 # Plan", skill+"/steps/plan.md:5 offset=5 limit=6 ## Two", "look: 2 rows, 0 unresolved")
			out, _ = s.run(0, LookRuleVerb, "SOME", "phrase")
			s.has(out, skill+"/steps/plan.md:1 offset=1 limit=10 # Plan", skill+"/steps/plan.md:5 offset=5 limit=6 ## Two", "look: 2 rows, 0 unresolved")
			out, _ = s.run(0, LookRuleVerb, "not in any file")
			s.has(out, `ABSENT "not in any file" in …`)
			s.run(2, LookRuleVerb, "gate")
			s.run(2, LookRuleVerb, "check", "7", "8")
		})
	}
}

// Must-not 12, 13, 14: the lines of an unprotected file, and of a protected one only where to read them, reached
// by either name: a link in either direction is judged at both its ends.
func TestLookCites(t *testing.T) {
	for name, opts := range sceneLayouts {
		s := sceneNew(t, opts...)
		s.put("src/a.go", "one\ntwo\nthree\nfour\n")
		s.put("CLAUDE.md", "SECRET 1\nSECRET 2\nSECRET 3\n")
		s.put("sub/CLAUDE.md", "SECRET\n")
		s.link("../CLAUDE.md", "src/open.md")
		s.link("../../src/a.go", "docs/stories/x.md")
		s.link("nowhere", "src/dead.md")
		s.link("../claude.md", "src/low.md")
		s.put("core/skills/stories/x.md", "SECRET\nHIDDEN words\n")
		s.put("src/whole.md", "### F-1 MAJOR a\nquote: x: HIDDEN words\n")
		s.link("../core/skills/stories", "sub/open")
		s.put("src/find.md", "# F\n\n### F-1 MAJOR a\n- src/a.go:1\n\n### F-2 MAJOR b\n- CLAUDE.md:2\n")
		s.quiet(func() {
			out, _ := s.run(0, LookCitesVerb, "--cite", "src/a.go:2-3")
			s.has(out, "CITE src/a.go:2-3…", "2: two", "3: three", "show-cites: 1 examined, 1 printed…", "look: …")
			s.hasNot(out, "1: one", "4: four", "protected")
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/a.go:3", "--context", "1")
			s.has(out, "2: two", "3: three", "4: four")
			for file, read := range map[string]string{"CLAUDE.md": "CLAUDE.md", "sub/CLAUDE.md": "sub/CLAUDE.md", "src/open.md": "src/open.md", "docs/stories/x.md": "docs/stories/x.md", "sub/open/x.md": "sub/open/x.md"} {
				out, res := s.run(0, LookCitesVerb, "--cite", file+":1")
				s.has(out, "UNRESOLVED "+file+":1 protected", "PLAN "+read+" offset=1 limit=1", "show-cites: …", "look: 3 rows, 1 unresolved")
				s.hasNot(out, "SECRET", "one")
				if !strings.Contains(out, "(1 withheld as protected)") || res.Values["unresolved"] != "1" {
					t.Errorf("%s %s: %s", name, file, out)
				}
			}
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/none.go:1", "--cite", "src/dead.md:1")
			s.has(out, "UNRESOLVED src/none.go:1 …", "UNRESOLVED src/dead.md:1 …", "look: 3 rows, 2 unresolved")
			// A link that names its target in another letter case leads to the same file where the disk says so.
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/low.md:1")
			s.hasNot(out, "SECRET")
			// A tree named by a flag is judged by the caller's own project too.
			out, _ = s.run(0, LookCitesVerb, "--root", s.abs("sub"), "--cite", "CLAUDE.md:1")
			s.hasNot(out, "SECRET")
			out, _ = s.run(0, LookCitesVerb, "src/find.md", "--finding", "F-2")
			s.has(out, "UNRESOLVED CLAUDE.md:2 protected", "PLAN CLAUDE.md offset=2 limit=1")
			s.hasNot(out, "SECRET", "a.go")
			out, _ = s.run(0, LookCitesVerb, "src/find.md")
			s.has(out, "CITE src/a.go:1…", "1: one", "UNRESOLVED CLAUDE.md:2 protected")
			s.hasNot(out, "SECRET")
			// A path cited with no line, and a quote: the same test, and the lines that hold the quote are named.
			out, _ = s.run(0, LookCitesVerb, "src/whole.md", "--subject-dir", "sub/open")
			s.has(out, "UNRESOLVED quote:x protected", "PLAN sub/open/x.md offset=2 limit=1")
			s.hasNot(out, "SECRET", "HIDDEN")
			out, _ = s.run(0, LookCitesVerb, "--cite", "CLAUDE.md")
			s.has(out, "UNRESOLVED CLAUDE.md protected", "PLAN CLAUDE.md", "look: 3 rows, 1 unresolved")
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/a.go")
			s.has(out, "CITE src/a.go", "look: 2 rows, 0 unresolved")
			s.hasNot(out, "protected")
			// A name in another letter case opens the same file on some disks, and none of its lines on any.
			out, _ = s.run(0, LookCitesVerb, "--cite", "claude.md:1")
			s.hasNot(out, "SECRET")
		})
	}
}

// Must-not 14: with a consumer file that cannot be read as one, every file is protected.
func TestLookCitesMalformedSet(t *testing.T) {
	s := sceneNew(t, basetest.Installed())
	ext := ".claude/skills/ai-dlc/extensions/protected-paths.json"
	s.put("sub/x.go", "one\n")
	s.put(ext, `{"protected_paths":["sub/*"]}`)
	if out, _ := s.run(0, LookCitesVerb, "--root", s.abs("sub"), "--cite", "x.go:1"); strings.Contains(out, "1: one") || !strings.Contains(out, "x.go:1 protected") {
		t.Errorf("a file the caller's own project protects: %s", out)
	}
	s.put("src/a.go", "one\n")
	for text, shown := range map[string]bool{"{": false, `{"protected_paths":["src/*"]}`: false, `{"protected_paths":["other/*"]}`: true, `{}`: true} {
		s.put(ext, text)
		out, _ := s.run(0, LookCitesVerb, "--cite", "src/a.go:1")
		if strings.Contains(out, "1: one") != shown || strings.Contains(out, "src/a.go:1 protected") == shown {
			t.Errorf("%s: %s", text, out)
		}
	}
}

// A story in the declared place is withheld, in any letter case, and the file beside it is shown.
func TestLookCitesStoriesPlace(t *testing.T) {
	s := sceneNew(t, basetest.Installed())
	s.put("s3/a.md", "one\n")
	s.put("work/s3/a.md", "one\n")
	s.put("docs/s3/a.md", "one\n")
	for dir, held := range map[string]string{"S{sprint}": "s3/a.md", "Work/s{sprint}": "work/s3/a.md"} {
		s.put(".claude/schemas/sprint-status.json", `{"story_file":{"stories_dir":"`+dir+`","stories_dir_sprint_placeholder":"{sprint}"}}`)
		for _, file := range []string{"s3/a.md", "work/s3/a.md", "docs/s3/a.md"} {
			out, _ := s.run(0, LookCitesVerb, "--cite", file+":1")
			if shown := file != held; strings.Contains(out, "1: one") != shown || strings.Contains(out, file+":1 protected") == shown {
				t.Errorf("%s: %s: %s", dir, file, out)
			}
		}
	}
}

// Must-not 3, 9, 10: a pass over two directories: every count stands before the detail, the next page goes on
// where the first ended, and the directory asked for by name is the one read.
func TestLookRoundPages(t *testing.T) {
	s := sceneNew(t)
	shards := scenePlanning + "/s3/shards/"
	for _, d := range []string{"stories-p1", "stories-p2", "stories-late-p2", "storiesx-p9", "stories-px"} {
		text := "## Findings\n\n"
		for i := 1; i <= 40; i++ {
			text += fmt.Sprintf("### F-%d MAJOR in %s\nstories: 1\n\n", i, d)
		}
		s.put(shards+d+"/1.md", text+"seat-complete: review reviewer 1 findings=40\n")
	}
	s.quiet(func() {
		out, res := s.run(0, LookRoundVerb, "stories", "--sprint", "3")
		s.has(out, "round stories pass=2 sprint=3", shards+"stories-late-p2/ seats=1 marked=1 kind=review", "body CRITICAL=0 MAJOR=40 MINOR=0 NIT=0", shards+"stories-p2/ seats=1 marked=1 kind=review", "body CRITICAL=0 MAJOR=40 MINOR=0 NIT=0",
			"stories-late-p2/1.md:3 …", "TRUNCATED …", "look: …")
		s.hasNot(out, "stories-p1/", "storiesx")
		rows := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(rows) > lookMaxRows+2 || len(out) > lookMaxBytes+400 || res.Values["truncated"] == "0" {
			t.Errorf("%d rows, %d bytes", len(rows), len(out))
		}
		// The printed command prints the next page.
		seen := rows[:len(rows)-2]
		for n := 0; strings.HasPrefix(rows[len(rows)-2], "TRUNCATED "); n++ {
			_, cmd, _ := strings.Cut(rows[len(rows)-2], "(the rest: ")
			words := strings.Fields(strings.TrimSuffix(cmd, ")"))
			if n > 9 || len(words) < 4 {
				t.Fatalf("the pages do not end: %q", words)
			}
			out, _ = s.run(0, words[1]+" "+words[2], words[3:]...)
			rows = strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			seen = append(seen, rows[:len(rows)-1]...)
			if strings.HasPrefix(rows[len(rows)-2], "TRUNCATED ") {
				seen = seen[:len(seen)-1]
			}
		}
		for i := 1; i <= 40; i++ {
			for _, d := range []string{"stories-p2", "stories-late-p2"} {
				if n := len(slices.DeleteFunc(slices.Clone(seen), func(l string) bool { return !strings.HasSuffix(l, fmt.Sprintf("F-%d MAJOR in %s", i, d)) })); n != 1 {
					t.Errorf("F-%d of %s stands %d times", i, d, n)
				}
			}
		}
		out, _ = s.run(0, LookRoundVerb, "--sprint", "3", "stories", "--pass", "1")
		s.has(out, "round stories pass=1 sprint=3", shards+"stories-p1/ …")
		out, _ = s.run(0, LookRoundVerb, "--dir", shards+"stories-p1/")
		s.has(out, shards+"stories-p1/ seats=1 …")
		s.hasNot(out, "stories-p2")
		out, _ = s.run(0, LookRoundVerb, "--sprint", "3", "stories", "--pass", "7")
		s.has(out, "ABSENT shard directory …")
	})
}

// Must-not 7, 11: the digest for a caller that keeps it only when the directory asked for was read in time.
func TestLookRoundDir(t *testing.T) {
	s, dir := mergeReady(t)
	s.w.Run = func(c base.Cmd) base.Out {
		t.Errorf("a command was started: %q", c.Argv)
		return base.Out{Exit: 1}
	}
	s.quiet(func() {
		for _, name := range []string{dir, s.abs(dir)} {
			rows, ok := LookRoundDir(s.w, name, false, time.Time{})
			if !ok || len(rows) == 0 || rows[0] != dir+"/ seats=3 marked=0 kind=review" || slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, "look: ") }) {
				t.Errorf("%v %q", ok, rows)
			}
		}
		if rows, ok := LookRoundDir(s.w, dir, false, s.w.Now().Add(time.Second)); !ok || len(rows) == 0 {
			t.Errorf("before the deadline: %v %q", ok, rows)
		}
		for name, c := range map[string]struct {
			dir   string
			until time.Time
		}{"at the deadline": {dir, s.w.Now()}, "past it": {dir, s.w.Now().Add(-1)}, "absent": {dir + "0", time.Time{}}, "a file": {dir + "/1.md", time.Time{}}} {
			if rows, ok := LookRoundDir(s.w, c.dir, false, c.until); ok || rows != nil {
				t.Errorf("%s: answered %q", name, rows)
			}
		}
	})
}

// Must-not 10, 11: an item nobody could assess is an open row, and a damaged file is never an empty one.
func TestLookRoundRepair(t *testing.T) {
	s, dir, args := joinReady(t, scenePart)
	if res := base.Call(s.w, round.JoinVerb, args...); res.Exit != 0 {
		t.Fatalf("the join: %s%s", res.Printed, res.PrintedErr)
	}
	out, _ := s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, dir+"/ seats=1 marked=0 kind=repair", dir+"/.join-plan:1:JOINED: …", "dispositions entries=1 repaired=1")
	all, _ := s.run(0, LookRoundVerb, "--dir", dir, "--no-plan")
	s.hasNot(all, ".join-plan")
	s.put(dir+"/.join-plan", "JOINED: r (1 parts, 1 writers)\n"+record.JoinPlanLaneItemWord+"1 a.md UNASSESSED: x\n")
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, "UNRESOLVED "+dir+"/.join-plan:2:"+record.JoinPlanLaneItemWord+"1 a.md UNASSESSED: x")
	// A part that was handed on is told by the plan until the record is there, and by the record after.
	const plan = "JOINED: r (1 parts, 1 writers)\nESCALATED: 1.md F-1\n"
	s.put(dir+"/.join-plan", plan)
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.hasNot(out, "ESCALATED: ")
	open := strings.Replace(dir, "-p1", "-p2", 1)
	s.put(open+"/1.md", scenePart)
	s.put(open+"/.join-plan", plan)
	out, _ = s.run(0, LookRoundVerb, "--dir", open)
	s.has(out, "ABSENT joined record …", open+"/.join-plan:2:ESCALATED: 1.md F-1")
	s.put(dir+"/.join-plan", "")
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, "UNRESOLVED "+dir+"/.join-plan: no JOINED or COUNT line")
}

// Must-not 8: two entries of one story are said, and neither is shown as the story's.
func TestLookStorySeveral(t *testing.T) {
	s, _ := lookSprint(t)
	s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\nstories:\n"+
		"  story-3-1:\n    status: review\n    file: story-3-1-alpha.md\n  story-3-1b:\n    status: ready\n    file: story-3-1-again.md\n")
	s.put(scenePlanning+"/s3/stories/story-3-1-again.md", "---\n"+"status"+": ready\n---\n")
	s.commit()
	out, _ := s.run(0, LookStoryVerb, "3-1")
	s.has(out, "UNRESOLVED story 3-1 at HEAD: 2 entries name it: …")
	s.hasNot(out, "row story-", "story-status@")
	out, _ = s.run(0, LookStoryVerb, "story-3-1")
	s.has(out, "row story-3-1 status=review …")
}

// Must-not 8: an entry asked for by its key is the story its file names.
func TestLookStoryByKey(t *testing.T) {
	s, _ := lookSprint(t)
	s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\nstories:\n  3-9:\n    status: review\n    file: story-3-1-alpha.md\n")
	s.commit()
	s.put("docs/reviews/s3/3-1-a.md", "verdict: A\n")
	s.put("docs/reviews/s3/3-9-a.md", "verdict: B\n")
	out, _ := s.run(0, LookStoryVerb, "3-9")
	s.has(out, "row 3-9 …", "docs/reviews/s3/3-1-a.md:1:verdict: A")
	s.hasNot(out, "3-9-a.md")
}

// The story is read in the project's own repository, or not at all: a GIT_DIR that names another, or none, is
// refused, and the worktree's own, as a git hook exports it, is not.
func TestLookStoryGitDir(t *testing.T) {
	s, _ := lookSprint(t)
	s.commit()
	other := t.TempDir()
	if out := s.w.Run(base.Cmd{Dir: other, Argv: []string{"git", "init", "-q"}}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("%v %s", out.Err, out.Stderr)
	}
	own := s.w.Root + "/.git"
	run, env := s.w.Run, s.w.Env
	for _, c := range []struct{ name, value, plain, says string }{
		{"GIT_DIR", own, own, ""},
		{"GIT_COMMON_DIR", other + "/nowhere", "", ""}, // no answer of its own: it is dropped
		{"GIT_DIR", other + "/.git", other + "/.git", "names " + other + "/.git, and"},
		{"GIT_DIR", other + "/nowhere", "", "names no git repository"},
		{"GIT_DIR", "", "", "names no git repository"},
	} {
		// The test kit hands on no git variable, so it is put into each command that does not drop it.
		s.w.Env = func(name string) string {
			if name == c.name {
				return c.value
			}
			return env(name)
		}
		s.w.Run = func(cmd base.Cmd) base.Out {
			if !strings.Contains(" "+strings.Join(cmd.Unset, " ")+" ", " "+c.name+" ") {
				cmd.Env = append([]string{c.name + "=" + c.value}, cmd.Env...)
			}
			return run(cmd)
		}
		if out := base.Git(s.w, s.w.Root, "rev-parse", "--absolute-git-dir"); base.TrimSpaceC(string(out.Stdout)) != c.plain {
			t.Fatalf("the control: with %s=%q plain git says %q, want %q", c.name, c.value, out.Stdout, c.plain)
		}
		if c.says == "" {
			out, _ := s.run(0, LookStoryVerb, "3-1")
			s.has(out, "at …", "row story-3-1 …")
			continue
		}
		out, res := s.run(2, LookStoryVerb, "3-1")
		if out != "" || !strings.Contains(string(res.PrintedErr), "GIT_DIR") || !strings.Contains(string(res.PrintedErr), c.says) {
			t.Errorf("GIT_DIR=%q: %q %q, want a refusal that says %q", c.value, out, res.PrintedErr, c.says)
		}
	}
}

// A repository git cannot read is never "no HEAD": only a project in no repository, or with no commit, is that.
func TestLookStoryBrokenGit(t *testing.T) {
	s, _ := lookSprint(t)
	s.commit()
	own := s.w.Root + "/.git"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	refused := func(says string) {
		t.Helper()
		if out, res := s.run(2, LookStoryVerb, "3-1"); out != "" || !strings.Contains(string(res.PrintedErr), says) {
			t.Errorf("%q %q, want a refusal that says %q", out, res.PrintedErr, says)
		}
	}
	head, err := os.ReadFile(own + "/HEAD")
	must(err)
	// A HEAD that names a commit the repository does not hold.
	must(os.WriteFile(own+"/HEAD", []byte(strings.Repeat("1", 40)+"\n"), 0o644))
	out, _ := s.run(0, LookStoryVerb, "3-1")
	s.has(out, "UNRESOLVED implementation view at HEAD …")
	s.hasNot(out, "ABSENT implementation view")
	must(os.WriteFile(own+"/HEAD", []byte("junk\n"), 0o644))
	refused("not a git repository")
	// A branch with no commit yet has no HEAD.
	must(os.WriteFile(own+"/HEAD", []byte("ref: refs/heads/none-yet\n"), 0o644))
	out, _ = s.run(0, LookStoryVerb, "3-1")
	s.has(out, "ABSENT HEAD commit in …")
	must(os.WriteFile(own+"/HEAD", head, 0o644))
	// A branch file git cannot read is not a branch with no commit.
	branch := own + "/" + strings.TrimPrefix(base.TrimSpaceC(string(head)), "ref: ")
	sha, err := os.ReadFile(branch)
	must(err)
	for _, damaged := range []string{"", "junk\n"} {
		must(os.WriteFile(branch, []byte(damaged), 0o644))
		out, _ = s.run(0, LookStoryVerb, "3-1")
		s.has(out, "UNRESOLVED HEAD commit in …")
		s.hasNot(out, "ABSENT HEAD")
	}
	must(os.WriteFile(branch, sha, 0o644))
	// A tree on the way to the view that the repository does not hold.
	tree := s.w.Run(base.Cmd{Dir: s.w.Root, Argv: []string{"git", "rev-parse", "HEAD:" + strings.SplitN(sceneImpl, "/", 2)[0]}, Unset: base.GitVars()})
	id := base.TrimSpaceC(string(tree.Stdout))
	object := own + "/objects/" + id[:2] + "/" + id[2:]
	must(os.Rename(object, object+".gone"))
	out, _ = s.run(0, LookStoryVerb, "3-1")
	s.has(out, "UNRESOLVED implementation view at HEAD …")
	s.hasNot(out, "ABSENT implementation view")
	must(os.Rename(object+".gone", object))

	// Git that does not start, at every call and at the look-up's own first one.
	run := s.w.Run
	for _, from := range []string{"rev-parse", "--verify"} {
		s.w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[0] == "git" && strings.Contains(strings.Join(cmd.Argv, " "), from) {
				return base.Out{Err: errors.New("no git here")}
			}
			return run(cmd)
		}
		if from == "rev-parse" {
			refused("no git here")
			continue
		}
		out, _ = s.run(0, LookStoryVerb, "3-1")
		s.has(out, "UNRESOLVED HEAD commit in …")
	}
	s.w.Run = run

	// In no repository there is no HEAD, and that is an answer; a .git that leads nowhere, in the project's directory
	// or above it, is a repository git cannot read.
	must(os.RemoveAll(own))
	out, _ = s.run(0, LookStoryVerb, "3-1")
	s.has(out, "ABSENT HEAD commit in …")
	s.w.Run = func(base.Cmd) base.Out { return base.Out{Err: errors.New("no git here")} }
	refused("no git here")
	s.w.Run = run
	for _, at := range []string{own, filepath.Dir(s.w.Root) + "/.git"} {
		must(os.WriteFile(at, []byte("gitdir: "+s.w.Root+"/gone\n"), 0o644))
		refused("git finds no repository")
		must(os.Remove(at))
	}
}
