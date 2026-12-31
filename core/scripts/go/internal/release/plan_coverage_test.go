package release

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const planReportName = planReportDir + "/" + planReportHead + "s900.md"

// planReportText is a report that links the runbook and covers the steps named.
func planReportText(steps ...string) string {
	return "# Report\n\nBy the runbook " + planDeclLink + ".\n\n### Steps\n\n" + planDecl + "`" + strings.Join(steps, "`, `") + "`\n\n" + strings.Join(steps, " and ") + " were read.\n"
}

func TestPlanStepsNamed(t *testing.T) {
	sec := "### A\n"
	for _, c := range []struct {
		label, doc string
		covered    bool
		bad        int
	}{
		{"declared and named", sec + planDecl + "`a.md`\nin a.md it\n", true, 0},
		{"two, joined by and", sec + planDecl + "`b.md` and `a.md`\nin a.md it\n", true, 0},
		{"declared alone", sec + planDecl + "`a.md`\n", false, 0},
		{"named in the next section", sec + planDecl + "`a.md`\n### B\na.md\n", false, 0},
		{"named under a deeper heading", sec + planDecl + "`a.md`\n#### B\na.md\n", false, 0},
		{"named inside a longer name", sec + planDecl + "`a.md`\nsee ba.md, x-a.md\n", false, 0},
		{"named as the start of a longer name", sec + planDecl + "`a.md`\nsee a.mdx\n", false, 0},
		{"named after a slash, before a period", sec + planDecl + "`a.md`\nsee steps/a.md.\n", true, 0},
		{"named after a letter outside ASCII", sec + planDecl + "`a.md`\nsee éa.md, and a.md\n", false, 1},
		{"named inside a fence", sec + planDecl + "`a.md`\n```\na.md\n```\n", true, 0},
		{"declared inside a fence", sec + "```\n" + planDecl + "`a.md`\n```\na.md\n", false, 0},
		{"declared outside a section", "## A\n" + planDecl + "`a.md`\na.md\n", false, 1},
		{"a path", sec + planDecl + "`steps/a.md`\na.md\n", false, 1},
		{"no backticks", sec + planDecl + "a.md\na.md\n", false, 1},
		{"stray words", sec + planDecl + "`a.md` too\na.md\n", true, 1},
		{"a no-break space", sec + planDecl + "`a.md`\u00a0\na.md\n", true, 1},
		{"a carriage return", sec + planDecl + "`a.md`\r\na.md\n", true, 1},
		{"a fence after a no-break space", "\u00a0```\n" + sec + planDecl + "`a.md`\na.md\n", true, 1},
		{"not text", sec + planDecl + "`a.md`\na.md \xff\n", false, 1},
	} {
		covered, bad := planStepsNamed("r", []byte(c.doc))
		if covered["a.md"] != c.covered || len(bad) != c.bad {
			t.Errorf("%s: covered %v, findings %v", c.label, covered, bad)
		}
	}
}

func TestPlanCoverageVerb(t *testing.T) {
	both := []string{"a.md", "b.md", planUpdateStep}
	put := func(w base.World, report string) {
		planPut(t, w, planStepsDir+"/a.md", "a\n")
		planPut(t, w, planStepsDir+"/b.md", "b\n")
		if report != "" {
			planPut(t, w, planReportName, report)
		}
	}
	commit := func(w base.World) {
		planGit(t, w, "add", "-A")
		planGit(t, w, "commit", "-q", "-m", "x")
	}
	for _, c := range []struct {
		label  string
		git    bool // the case changes the repository with git
		do     func(w base.World)
		exit   int
		status string
		found  int
	}{
		{"no report", false, func(w base.World) { put(w, "") }, 0, "SKIP", 0},
		{"every step", true, func(w base.World) { put(w, planReportText(both...)); commit(w) }, 0, "", 0},
		{"every step, not committed", false, func(w base.World) { put(w, planReportText(both...)) }, 0, "", 0},
		{"a step file missing", true, func(w base.World) { put(w, planReportText("a.md", planUpdateStep)); commit(w) }, 1, "", 1},
		{"the update entry missing", true, func(w base.World) { put(w, planReportText("a.md", "b.md")); commit(w) }, 1, "", 1},
		{"a step added after the report", true, func(w base.World) {
			put(w, planReportText(both...))
			commit(w)
			planPut(t, w, planStepsDir+"/c.md", "c\n")
			planPut(t, w, planReportName, planReportText(both...)+"more\n")
			commit(w)
		}, 0, "", 0},
		{"a step added, then the report edited in a later commit", true, func(w base.World) {
			put(w, planReportText(both...))
			commit(w)
			planPut(t, w, planStepsDir+"/c.md", "c\n")
			commit(w)
			planPut(t, w, planReportName, planReportText(both...)+"more\n")
			commit(w)
		}, 0, "", 0},
		{"the report deleted, a step added, the report added again", true, func(w base.World) {
			put(w, planReportText(both...))
			commit(w)
			os.Remove(w.Root + "/" + planReportName)
			commit(w)
			planPut(t, w, planStepsDir+"/c.md", "c\n")
			commit(w)
			planPut(t, w, planReportName, planReportText(both...))
			commit(w)
		}, 0, "", 0},
		{"the report renamed after a step was added: the new name's first commit is the rename", true, func(w base.World) {
			put(w, "")
			planPut(t, w, planReportDir+"/"+planReportHead+"s899.md", planReportText(both...))
			commit(w)
			planPut(t, w, planStepsDir+"/c.md", "c\n")
			commit(w)
			planGit(t, w, "mv", planReportDir+"/"+planReportHead+"s899.md", planReportName)
			commit(w)
			planPut(t, w, planStepsDir+"/d.md", "d\n") // not committed: no step of the rename's commit
		}, 1, "", 1},
		{"the report renamed after a step was added, in a repository set to follow renames", true, func(w base.World) {
			put(w, "")
			planGit(t, w, "config", "log.follow", "true")
			planPut(t, w, planReportDir+"/"+planReportHead+"s899.md", planReportText(both...))
			commit(w)
			planPut(t, w, planStepsDir+"/c.md", "c\n")
			commit(w)
			planGit(t, w, "mv", planReportDir+"/"+planReportHead+"s899.md", planReportName)
			commit(w)
		}, 1, "", 1},
		{"a step gone since the report", true, func(w base.World) {
			put(w, planReportText("a.md", planUpdateStep))
			commit(w)
			os.Remove(w.Root + "/" + planStepsDir + "/b.md")
			commit(w)
		}, 1, "", 1},
		{"a step file missing, and a replace ref to a commit without that step", true, func(w base.World) {
			put(w, planReportText("a.md", planUpdateStep))
			commit(w)
			bad := strings.TrimSpace(git(t, w, "rev-parse", "HEAD"))
			planGit(t, w, "rm", "-q", "--cached", planStepsDir+"/b.md")
			planGit(t, w, "commit", "-q", "--amend", "-m", "y")
			good := strings.TrimSpace(git(t, w, "rev-parse", "HEAD"))
			planGit(t, w, "reset", "-q", bad)
			planGit(t, w, "replace", bad, good)
		}, 1, "", 1},
		{"no step file", false, func(w base.World) { planPut(t, w, planReportName, planReportText(both...)) }, 2, "", 0},
		{"no step file at the report's commit", true, func(w base.World) {
			planPut(t, w, planReportName, planReportText(both...))
			commit(w)
			put(w, "")
			commit(w)
		}, 2, "", 0},
		{"a report that links nothing", false, func(w base.World) { put(w, "# Report\n") }, 1, "", 2},
		{"a link below the fifth line", false, func(w base.World) { put(w, "\n\n\n"+planReportText(both...)) }, 1, "", 2},
		{"old reports alone", false, func(w base.World) {
			put(w, "")
			planPut(t, w, planReportDir+"/"+planReportHead+"s317-s318.md", "# Old\n")
		}, 1, "", 1},
		{"a report that is a link", false, func(w base.World) {
			put(w, planReportText(both...))
			os.Symlink(w.Root+"/"+planReportName, w.Root+"/"+planReportDir+"/"+planReportHead+"s901.md")
		}, 1, "", 1},
	} {
		var w base.World
		var ctl *basetest.Control
		if c.git {
			w, ctl = basetest.WorldToChange(t, basetest.OnlyThisTest)
		} else {
			w, ctl = basetest.World(t)
		}
		c.do(w)
		res := planCoverage(w, nil)
		if res.Exit != c.exit || res.Status != c.status || len(res.Findings) != c.found {
			t.Errorf("%s: exit %d %q %v %s", c.label, res.Exit, res.Status, res.Findings, ctl.Stderr())
		}
		if c.status == "SKIP" && res.Reason != "empty" {
			t.Errorf("%s: reason %q", c.label, res.Reason)
		}
	}
	// A git that cannot say whether the report is tracked is no answer.
	wg, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	put(wg, planReportText(both...))
	commit(wg)
	real := wg.Run
	wg.Run = func(cmd base.Cmd) base.Out {
		for _, a := range cmd.Argv {
			if a == "ls-files" {
				return base.Out{Exit: 128, Stderr: []byte("fatal: index file corrupt\n")}
			}
		}
		return real(cmd)
	}
	if res := planCoverage(wg, nil); res.Exit != 2 || len(res.Findings) != 0 {
		t.Errorf("git cannot list the report: %+v", res)
	}
	w, _ := basetest.World(t)
	if res := planCoverage(w, []string{"x"}); res.Exit != 2 {
		t.Errorf("an argument: exit %d", res.Exit)
	}
}
