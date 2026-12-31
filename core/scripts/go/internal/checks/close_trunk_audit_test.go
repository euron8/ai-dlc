package checks

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func closeTrunkSnapshot(variant string) string {
	return "# S\n\n## " + record.SnapshotSectionPosition + "\n- pipeline_variant: " + variant + "\n"
}

func closeTrunkEscStandIn(t *testing.T, f func(selected string, pending []string, sha string) closeEscAnswer) {
	basetest.Alone(t)
	old := closeEscAuditPast
	closeEscAuditPast = func(_ base.World, selected []byte, pending []string, sha string) closeEscAnswer {
		return f(string(selected), pending, sha)
	}
	t.Cleanup(func() { closeEscAuditPast = old })
}

func closeTrunkRunAudit(w base.World, calls closeTrunkCalls, args ...string) base.Result {
	return closeCallOwn(w, func(w base.World, a []string) base.Result { return closeTrunkAuditWith(w, a, calls) }, args...)
}

func TestCloseTrunkAuditVerb(t *testing.T) {
	basetest.Beside(t)
	r, _ := closeTrunkNewRepo(t, basetest.In("sub"))
	snap := strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/")
	var got [][]string
	answer := base.Result{Values: map[string]string{"outcome": closeTrunkPass}}
	prior := base.Result{Exit: 1}
	calls := closeTrunkCalls{
		prior:   func(_ base.World, a []string) base.Result { got = append(got, a); return prior },
		commits: func(_ base.World, a []string) base.Result { got = append(got, a); return answer },
	}
	check := func(label string, exit int, outcome, skip, word string, args ...string) base.Result {
		t.Helper()
		got = nil
		res := closeTrunkRunAudit(r.w, calls, args...)
		if res.Exit != exit || res.Values["outcome"] != outcome || res.Reason != skip || (res.Status == "SKIP") != (skip != "") {
			t.Errorf("%s: %+v\n%s%s", label, res, res.Printed, res.PrintedErr)
		}
		if !strings.Contains(string(res.Printed)+string(res.PrintedErr), "verdict  : "+word) {
			t.Errorf("%s: %s%s", label, res.Printed, res.PrintedErr)
		}
		return res
	}
	check("no snapshot", 2, "", "", "FAIL")
	r.write(snap, "# S\n")
	check("no variant", 2, "", "", "FAIL")
	r.write(snap, closeTrunkSnapshot("feature"))
	if check("another variant", 0, closeTrunkNotApplicable, "empty", "NOT-APPLICABLE -- EXAMINED NOTHING"); len(got) != 0 {
		t.Errorf("the audit ran: %q", got)
	}
	for label, text := range map[string]string{
		"another variant first, no dash":             "pipeline_variant: carry-over\n" + closeTrunkSnapshot("feature"),
		"another variant first, a star":              "* pipeline_variant: carry-over\n" + closeTrunkSnapshot("feature"),
		"another variant first, a wide blank":        "-\u00a0pipeline_variant: carry-over\n" + closeTrunkSnapshot("feature"),
		"an empty variant first":                     "pipeline_variant:\n" + closeTrunkSnapshot("feature"),
		"no plain line":                              strings.Replace(closeTrunkSnapshot("feature"), "pipeline_variant:", "**pipeline_variant:**", 1),
		"no line at all, the colon outside the bold": strings.Replace(closeTrunkSnapshot("feature"), "pipeline_variant:", "**pipeline_variant**:", 1),
		"an invalid byte":                            closeTrunkSnapshot("carry\xff-over"),
		"a line one locale alone takes":              "\u0085pipeline_variant: feature\n\u00a0pipeline_variant: carry-over\n" + closeTrunkSnapshot("feature"),
		"the same behind a control character":        "\x1cpipeline_variant: feature\n\u00a0pipeline_variant: carry-over\n" + closeTrunkSnapshot("feature"),
		"a value behind a blank one locale takes":    "\u00a0pipeline_variant:\u0085feature\n" + closeTrunkSnapshot("feature"),
		"a NUL": closeTrunkSnapshot("feature") + "\x00",
	} {
		r.write(snap, text)
		check(label, 2, "", "", "FAIL")
	}
	r.write(snap, "pipeline_variant: feature (x)\n"+closeTrunkSnapshot("feature")+"\n## H\n- pipeline_variant: carry-over\n")
	check("the same variant first, another later", 0, closeTrunkNotApplicable, "empty", "NOT-APPLICABLE")
	r.write("sub/s.md", closeTrunkSnapshot("carry-over"))
	check("a snapshot named from where the caller stands", 0, closeTrunkPass, "", "PASS", "--snapshot", "s.md")
	r.write(snap, closeTrunkSnapshot("carry-over"))
	check("a snapshot that is not there", 2, "", "", "FAIL", "--snapshot", "s2.md")
	if check("pass", 0, closeTrunkPass, "", "PASS"); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("%q", got)
	}
	if check("no anchor", 0, closeTrunkPass, "", "PASS", "--sprint", "9"); len(got) != 2 || got[0][1] != "9" || len(got[1]) != 0 {
		t.Errorf("%q", got)
	}
	prior = base.Result{Values: map[string]string{"sha": closeTrunkShaA}}
	if check("an anchor", 0, closeTrunkPass, "", "PASS", "--sprint", "9"); len(got) != 2 || len(got[1]) != 1 || got[1][0] != closeTrunkShaA {
		t.Errorf("%q", got)
	}
	prior = base.Result{Values: map[string]string{"sha": "abc"}}
	if check("part of a sha", 0, closeTrunkPass, "", "PASS", "--sprint", "9"); len(got[1]) != 0 {
		t.Errorf("%q", got)
	}
	if _, err := record.CloseWatermarkWrite(r.w, closeTrunkShaB); err != nil {
		t.Fatal(err)
	}
	if check("the watermark wins", 0, closeTrunkPass, "", "PASS", "--sprint", "9"); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("%q", got)
	}
	answer = base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"outcome": closeTrunkWorklist}}
	check("worklist", 0, closeTrunkWorklist, "empty", "WORKLIST -- EXAMINED NOTHING")
	answer = base.Result{Values: map[string]string{"outcome": closeTrunkEmptyRange}}
	check("empty range", 0, closeTrunkPass, "", "PASS")
	answer = base.Result{Values: map[string]string{"outcome": closeTrunkNotJudged, "unjudged": "3", "unjudged_both": "3", "kept_file": "k"}}
	if res := check("not judged", 0, closeTrunkNotJudged, "not-judged", "NOT-JUDGED"); res.Values["unjudged"] != "3" || res.Values["unjudged_both"] != "3" || res.Values["kept_file"] != "k" {
		t.Errorf("%+v", res.Values)
	}
	answer = base.Result{Exit: 1, Values: map[string]string{"outcome": closeTrunkBadTaxonomy}}
	check("bad taxonomy", 1, closeTrunkFindings, "", "FAIL")
	answer = base.Result{Exit: 2}
	check("could not run", 2, "", "", "FAIL -- the trunk audit could not run (setup error)")
	if res := closeTrunkRunAudit(r.w, calls, "--sprint", "x"); res.Exit != 2 || !strings.Contains(string(res.PrintedErr), "usage:") {
		t.Errorf("%+v", res)
	}
}

func TestCloseTrunkAuditEscalations(t *testing.T) {
	r, _ := closeTrunkNewRepo(t)
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	runs, asked := 0, 0
	var genesis []string
	calls := closeTrunkCalls{commits: func(_ base.World, a []string) base.Result {
		runs++
		genesis = a
		if len(a) == 1 && a[0] == closeTrunkShaA {
			return base.Result{Values: map[string]string{"outcome": closeTrunkPass, "judged": "1", "unjudged": "1", "unjudged_shell": "1"}}
		}
		return base.Result{Exit: 1, Values: map[string]string{"outcome": closeTrunkFindings, "failed_sha": closeTrunkShaA, "unjudged": "2", "unjudged_shell": "2"}}
	}}
	run := func(label string, exit, wantRuns, wantAsked int) base.Result {
		t.Helper()
		runs, asked = 0, 0
		res := closeTrunkRunAudit(r.w, calls)
		if res.Exit != exit || runs != wantRuns || asked != wantAsked || res.Values["failed_sha"] != closeTrunkShaA {
			t.Errorf("%s: %+v, %d runs, %d asked\n%s%s", label, res, runs, asked, res.Printed, res.PrintedErr)
		}
		return res
	}
	pend, arch := "docs"+"/escalations/pending"+".md", "docs"+"/escalations/pending-archive"+".md"
	mine := "## HB-1\ncommit " + closeTrunkShaA[:9] + "\n"

	r.write(pend, mine)
	var ans closeEscAnswer
	closeTrunkEscStandIn(t, func(selected string, pending []string, sha string) closeEscAnswer {
		asked++
		if selected != mine || sha != closeTrunkShaA || len(pending) == 0 {
			t.Errorf("asked about %q, %q, %q", selected, pending, sha)
		}
		return ans
	})
	ans = closeEscAnswer{Accepted: true, First: "## HB-1"}
	res := run("authorized", 0, 2, 1)
	if res.Values["authorized_by"] != "## HB-1" || res.Values["outcome"] != closeTrunkPass || res.Values["unjudged"] != "3" || genesis[0] != closeTrunkShaA {
		t.Errorf("%+v %q", res.Values, genesis)
	}
	if !strings.Contains(string(res.Printed), " -- ## HB-1; re-auditing from it\n") {
		t.Errorf("%s", res.Printed)
	}
	ans = closeEscAnswer{Accepted: true, First: "## HB\u20281"}
	if res = run("authorized under a heading that ends a line", 0, 2, 1); !strings.Contains(string(res.Printed), ` -- "## HB\u20281"; re-auditing from it`) || res.Values["authorized_by"] != ans.First {
		t.Errorf("%+v %s", res.Values, res.Printed)
	}
	ans = closeEscAnswer{Exit: 1, Lines: []string{"DP-1 is open"}}
	if res = run("refused", 1, 1, 1); !strings.Contains(string(res.Printed), "DP-1 is open") || res.Values["outcome"] != closeTrunkFindings {
		t.Errorf("%s", res.Printed)
	}
	ans = closeEscAnswer{Exit: 2, Lines: []string{"cannot read"}}
	if res = run("could not be asked", 2, 1, 1); !strings.Contains(string(res.PrintedErr), "cannot read") {
		t.Errorf("%s", res.PrintedErr)
	}
	ans = closeEscAnswer{Accepted: true}
	r.write(pend, "## HB-2\ncommit "+closeTrunkShaB+"\n")
	run("an entry for another commit", 1, 1, 0)
	r.write(arch, "## HB-3\nold\n"+mine)
	run("in the archive", 0, 2, 1)
	if err := os.Remove(filepath.Join(r.w.Root, pend)); err != nil {
		t.Fatal(err)
	}
	run("the archive alone", 0, 2, 1)
	if err := os.Mkdir(filepath.Join(r.w.Root, pend), 0o755); err != nil {
		t.Fatal(err)
	}
	run2 := closeTrunkRunAudit(r.w, calls)
	if run2.Exit != 2 {
		t.Errorf("pending that cannot be read: %+v", run2)
	}
	if err := os.RemoveAll(filepath.Join(r.w.Root, "docs")); err != nil {
		t.Fatal(err)
	}
	run("no escalations", 1, 1, 0)
}

// The audit ends even where every commit fails and every one is authorized.
func TestCloseTrunkAuditRounds(t *testing.T) {
	r, _ := closeTrunkNewRepo(t)
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	r.write("docs"+"/escalations/pending"+".md", "## HB-1\n"+closeTrunkShaA+"\n")
	closeTrunkEscStandIn(t, func(string, []string, string) closeEscAnswer { return closeEscAnswer{Accepted: true} })
	runs := 0
	res := closeTrunkRunAudit(r.w, closeTrunkCalls{commits: func(base.World, []string) base.Result {
		if runs++; runs > closeTrunkRounds+5 {
			t.Fatal("the audit does not end at " + strconv.Itoa(runs))
		}
		return base.Result{Exit: 1, Values: map[string]string{"outcome": closeTrunkFindings, "failed_sha": closeTrunkShaA}}
	}})
	if res.Exit != 1 || runs != closeTrunkRounds+1 {
		t.Errorf("%+v after %d", res.Exit, runs)
	}
}

// The verb with the real audit of a real history: a failing commit, then the same one authorized.
func TestCloseTrunkAuditReal(t *testing.T) {
	r, made := closeTrunkWithToChange(t, basetest.BetweenRuns, closeTrunkOneMore, closeTrunkBad, closeTrunkBadGone)
	seed, c1, bad, c3 := made[0], made[1], made[2], made[3]
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	if _, err := record.CloseWatermarkWrite(r.w, seed); err != nil {
		t.Fatal(err)
	}
	if res := closeCallOwn(r.w, CloseTrunkAudit); res.Exit != 1 || res.Values["failed_sha"] != bad || r.mark() != c1 {
		t.Errorf("%+v %s\n%s", res.Values, r.mark(), res.Printed)
	}
	r.write("docs"+"/escalations/pending"+".md", "## HB-1\n"+bad+"\n")
	closeTrunkEscStandIn(t, func(_ string, _ []string, sha string) closeEscAnswer {
		return closeEscAnswer{Accepted: sha == bad, First: "## HB-1"}
	})
	if res := closeCallOwn(r.w, CloseTrunkAudit); res.Exit != 0 || res.Values["outcome"] != closeTrunkPass || res.Values["authorized_by"] != "## HB-1" || r.mark() != c3 {
		t.Errorf("%+v %s\n%s", res.Values, r.mark(), res.Printed)
	}
	r.git("branch", "-q", "-m", "other")
	if res := closeCallOwn(r.w, CloseTrunkAudit); res.Exit != 2 {
		t.Errorf("no trunk: %+v", res)
	}
}

// The verb through the escalation rule itself, no stand-in: a failing commit is passed over only when an
// entry that names it carries the operator's authorization.
func TestCloseTrunkAuditThroughTheEscalationRule(t *testing.T) {
	basetest.Beside(t)
	r, made := closeTrunkWithToChange(t, basetest.BetweenRuns, closeTrunkOneMore, closeTrunkBad, closeTrunkBadGone)
	seed, c1, bad, c3 := made[0], made[1], made[2], made[3]
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	if _, err := record.CloseWatermarkWrite(r.w, seed); err != nil {
		t.Fatal(err)
	}
	pend := "docs" + "/escalations/pending" + ".md"
	head := "## HB-1 audit base " + bad
	yes := escTestEntry(head, "RESOLVED", "**Operator authorization:** "+escTestQuote)
	other := escTestEntry("## HB-2 audit base "+c1, "RESOLVED", "**Operator authorization:** "+escTestQuote)
	for _, c := range []struct {
		name, text string
		exit       int
		mark, by   string
		says       string
	}{
		{"resolved with no authorization", escTestEntry(head, "RESOLVED", "**Context:** nothing"), 1, c1, "", "exit     : none -- an escalation names " + bad},
		{"still open", escTestEntry(head, "PENDING", "**Operator authorization:** "+escTestQuote), 1, c1, "", "exit     : none -- an escalation names " + bad},
		{"the authorization is on an entry for another commit", other, 1, c1, "", "no escalation entry names " + bad},
		{"an entry the rule's reader refuses", escTestEntry(head+" \xff", "RESOLVED", "**Operator authorization:** "+escTestQuote), 2, c1, "", ""},
		{"authorized", other + yes, 0, c3, "HB-1 audit base " + bad, "re-auditing from it"},
	} {
		r.write(pend, c.text)
		res := closeCallOwn(r.w, CloseTrunkAudit)
		if res.Exit != c.exit || r.mark() != c.mark || res.Values["authorized_by"] != c.by || res.Values["failed_sha"] != bad ||
			!strings.Contains(string(res.Printed), c.says) || (c.exit == 0) != (res.Values["outcome"] == closeTrunkPass) {
			t.Errorf("%s: exit %d mark %s %+v\n%s%s", c.name, res.Exit, r.mark(), res.Values, res.Printed, res.PrintedErr)
		}
	}
	// A second failing commit, with no entry of its own, is not passed on the first one's entry, and that
	// entry is not named beside it.
	bad2 := r.commit("bad", "y\n")
	if _, err := record.CloseWatermarkWrite(r.w, seed); err != nil {
		t.Fatal(err)
	}
	res := closeCallOwn(r.w, CloseTrunkAudit)
	if res.Exit != 1 || res.Values["failed_sha"] != bad2 || res.Values["authorized_by"] != "" || r.mark() != c3 ||
		!strings.Contains(string(res.Printed), "re-auditing from it") || !strings.Contains(string(res.Printed), "no escalation entry names "+bad2) {
		t.Errorf("a second failing commit: exit %d mark %s %+v\n%s%s", res.Exit, r.mark(), res.Values, res.Printed, res.PrintedErr)
	}
}

// A failing commit released by a timed decision, through the escalation rule and the timed-decision check; only
// the steering check is a stand-in. The decision does not name the commit, so it is found only in the files the
// audit hands on, and both files are handed on.
func TestCloseTrunkAuditOnATimedDecision(t *testing.T) {
	r, made := closeTrunkWith(t, closeTrunkOneMore, closeTrunkBad, closeTrunkBadGone)
	seed, c1, bad, c3 := made[0], made[1], made[2], made[3]
	origin, err := os.ReadFile("../../../../schemas/harness-origin.json")
	if err != nil {
		t.Fatal(err)
	}
	r.c.SetEnv("TZ", "UTC")
	r.c.SetEnv("HOME", t.TempDir())
	escUpSession(t, r.w, r.c)
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	r.write(strings.TrimPrefix(record.SnapshotPath(r.w), r.w.Root+"/"), closeTrunkSnapshot("carry-over"))
	r.write("core/schemas/harness-origin.json", string(origin))
	edit := escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1")
	decision := strings.Replace(escUpDecision("DP-7-1"), edit, "", 1)
	entry := escTestEntry("## S50 audit base "+bad, "RESOLVED", escTimedLabel+" DP-7-1")
	if strings.Contains(decision, bad) || decision == escUpDecision("DP-7-1") {
		t.Fatal("the decision is not apart from the entry")
	}
	for _, c := range []struct {
		name, pending, archive, literal string
		exit                            int
		mark                            string
	}{
		{"in the file beside the entry", decision + entry, "", bad, 0, c3},
		{"in the archive", entry, decision, bad, 0, c3},
		{"for another commit", decision + entry, "", c1, 1, c1},
	} {
		escUpSteering(t, "AUDIT-PAST "+c.literal)
		r.write("docs"+"/escalations/pending"+".md", c.pending)
		r.write("docs"+"/escalations/pending-archive"+".md", c.archive)
		if _, err := record.CloseWatermarkWrite(r.w, seed); err != nil {
			t.Fatal(err)
		}
		res := closeCallOwn(r.w, CloseTrunkAudit)
		if res.Exit != c.exit || r.mark() != c.mark || (res.Values["authorized_by"] == "S50 audit base "+bad) != (c.exit == 0) {
			t.Errorf("%s: exit %d mark %s %+v\n%s%s", c.name, res.Exit, r.mark(), res.Values, res.Printed, res.PrintedErr)
		}
	}
}
