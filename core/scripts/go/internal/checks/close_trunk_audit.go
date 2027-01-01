package checks

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeTrunkCalls is the two verbs the trunk audit asks.
type closeTrunkCalls struct {
	prior, commits func(w base.World, args []string) base.Result
}

// CloseTrunkAudit is the planning gate's verdict over the trunk audit of a carry-over project: it runs the
// audit now, and goes on past a failing commit only where an escalation that names it is authorized.
func CloseTrunkAudit(w base.World, args []string) base.Result {
	return closeTrunkAuditWith(w, args, closeTrunkCalls{prior: ClosePriorAnchor, commits: CloseTrunkCommits})
}

func closeTrunkAuditWith(w base.World, args []string, calls closeTrunkCalls) base.Result {
	a, ok := closeTrunkAuditParse(args)
	if !ok {
		return base.Usage(w, CloseTrunkAuditVerb)
	}
	say := func(f string, v ...any) { fmt.Fprintf(w.Stdout, f+"\n", v...) }
	end := func(exit int, outcome string, values map[string]string) base.Result {
		status, reason := closeTrunkStatus(outcome)
		return base.Result{Exit: exit, Status: status, Reason: reason, Values: values}
	}

	path := record.SnapshotPath(w)
	if a.Snapshot != "" {
		path = closeAbs(w, a.Snapshot)
	}
	say("root     : %s", base.ShownName(w.Root))
	say("snapshot : %s", base.ShownName(path))
	text, there, err := closeTrunkRead(w, path)
	if err != nil || !there {
		if err != nil {
			fmt.Fprintf(w.Stderr, "%s: %v\n", CloseTrunkAuditVerb, err)
		}
		return base.Refuse(w, "verdict  : FAIL -- no readable pipeline snapshot, so whether this sprint owes the step-1b audit cannot be decided.")
	}
	if !closeBmadPlain([]byte(text)) {
		return base.Refuse(w, "verdict  : FAIL -- the snapshot is not text, so whether this sprint owes the step-1b audit cannot be decided.")
	}
	variant := closeTrunkVariant([]byte(text))
	if variant == "" {
		return base.Refuse(w, "verdict  : FAIL -- the snapshot records no one pipeline_variant, so whether this sprint owes the step-1b audit cannot be decided.")
	}
	say("variant  : %s", variant)
	if variant != closeTrunkCarryOver && !closeTrunkVariantAgreed(text, variant) {
		return base.Refuse(w, "verdict  : FAIL -- the first pipeline_variant line of the snapshot does not give '%s', so whether this sprint owes the step-1b audit cannot be decided.", variant)
	}
	if variant != closeTrunkCarryOver {
		say("verdict  : NOT-APPLICABLE -- EXAMINED NOTHING -- pipeline_variant is '%s'; step 1b runs only in the carry-over variant.", variant)
		return end(0, closeTrunkNotApplicable, map[string]string{"outcome": closeTrunkNotApplicable})
	}

	var genesis []string
	mark, err := record.CloseWatermarkRead(w)
	if err != nil {
		return base.Refuse(w, "verdict  : FAIL -- the watermark %s cannot be read: %v", base.ShownName(record.CloseWatermarkPath(w)), err)
	}
	anchors := record.OutputPath(w, "audit-"+"anchors.md")
	switch {
	case mark.Present:
		say("genesis  : watermark (%s)", mark.Ref)
	case a.Sprint == "":
		say("genesis  : none (no watermark, and no --sprint)")
	default:
		res := closeCallOwn(w, calls.prior, anchors, a.Sprint)
		if sha := res.Values["sha"]; res.Exit == 0 && closeTrunkIsSha(sha) {
			genesis = []string{sha}
			say("genesis  : the prior sprint's anchor (%s); no watermark", sha)
			break
		}
		say("genesis  : none (no watermark, and the prior sprint's anchor did not resolve)")
		say("  | %s", closeTrunkFirstLine(string(res.PrintedErr), string(res.Printed)))
	}

	var counts closeTrunkCounts
	failed, by := "", ""
	var res base.Result
	var exit int
	var outcome string
	for round := 1; ; round++ {
		res = closeCallOwn(w, calls.commits, genesis...)
		counts.add(res.Values)
		run := closeTrunkRun{Exit: res.Exit, Outcome: res.Values["outcome"], Failed: res.Values["failed_sha"]}
		if run.Failed != "" && run.Failed != failed {
			failed, by = run.Failed, "" // the entry that authorized another commit says nothing of this one
		}
		say("audit_rc : %d", res.Exit)
		for _, l := range closeTrunkShow(string(res.Printed)+string(res.PrintedErr), 1, "AUDIT-TRUNK: ") {
			say("recorded : %s", l)
		}
		var next int
		if next, exit, outcome = closeTrunkNext(run, round, counts); next == closeTrunkEnd {
			break
		}
		selected, pending, err := closeTrunkEscalations(w, failed)
		if err != nil {
			return base.Refuse(w, "verdict  : FAIL -- the escalations cannot be read, so whether one authorizes passing over %s cannot be decided: %v", failed, err)
		}
		if selected == "" {
			say("exit     : none -- no escalation entry names %s", failed)
			break
		}
		ans := closeEscAuditPast(w, []byte(selected), pending, failed)
		if next, exit = closeTrunkAnswered(ans); next == closeTrunkEnd {
			if exit == 2 {
				for _, l := range ans.Lines {
					fmt.Fprintln(w.Stderr, l)
				}
				fmt.Fprintf(w.Stderr, "verdict  : FAIL -- an escalation names %s, and whether it is authorized could not be decided. This is not a clean result.\n", failed)
				return base.Result{Exit: 2, Values: counts.values("", failed, by)}
			}
			say("exit     : none -- an escalation names %s, but none is RESOLVED/OVERRIDDEN with a well-formed Operator authorization: or a timed decision that releases AUDIT-PAST %s", failed, failed)
			for _, l := range ans.Lines {
				say("  | %s", l)
			}
			break
		}
		say("exit     : %s -- %s; re-auditing from it", failed, base.ShownLine(ans.First))
		by, genesis = ans.First, []string{failed}
	}

	switch {
	case exit == 2 && res.Values["outcome"] == closeTrunkNotAdmitted:
		// The first line on the error output, which is the one a gate row gives as its reason: nothing goes before it.
		again := "Run the gate again"
		if r := res.Values[closeTrunkRemedyValue]; r != "Run it again" {
			again = "Fix what is named and run the gate again"
		}
		out := base.Refuse(w, "verdict  : FAIL -- admission refused, no finding about a commit. %s. %s", again, base.ShownName(res.Values[closeTrunkRefusalValue]))
		out.Values = counts.values(closeTrunkNotAdmitted, failed, by)
		return out
	case exit == 2:
		// The queue's own lines, one for each busy slice, are left out where any other line is there: they would fill
		// the excerpt and stand in the gate's row where the cause belongs.
		said := closeTrunkUnqueued(string(res.PrintedErr))
		for _, l := range closeTrunkShow(said, 5, "") {
			fmt.Fprintf(w.Stderr, "  | %s\n", l)
		}
		if o := closeGit(w, w.Root, "rev-parse", "--is-shallow-repository"); closeTrunkOK(o) && closeTrunkLine(o) == "true" {
			return base.Refuse(w, "verdict  : FAIL -- the trunk audit could not run, and this is a SHALLOW clone: the genesis commit is outside the fetched history, so it cannot resolve whatever the anchor says. Run 'git fetch --unshallow' and re-run; the anchor entry is not the cause. This is not a clean result.")
		}
		return base.Refuse(w, "verdict  : FAIL -- the trunk audit could not run (setup error). The genesis comes from %s, else from the prior sprint's sha in %s (step 1a's entry). Fix what is named above and re-run; this is not a clean result.", base.ShownName(record.CloseWatermarkPath(w)), base.ShownName(anchors))
	case exit == 1:
		for _, l := range closeTrunkShow(string(res.Printed)+string(res.PrintedErr), 20, "  FAIL ", "ERROR ") {
			say("  | %s", l)
		}
		say("verdict  : FAIL -- the trunk audit reported findings or a malformed taxonomy. File the step-1b HARD_BLOCK naming each FAIL sha as an escalation. A fix-forward does not clear it: the audit stops at the finding, so the watermark holds before it. The exit is the operator's: once that entry is **Status:** RESOLVED (or OVERRIDDEN) with an **Operator authorization:** citation or a **Timed decision:** that released AUDIT-PAST <sha>, re-run this check and it re-audits from that sha forward.")
	case outcome == closeTrunkWorklist:
		say("verdict  : WORKLIST -- EXAMINED NOTHING -- nothing was audited: this project declares no PR classes. File the backlog item; this is not a clean trunk.")
	case outcome == closeTrunkNotJudged:
		say("verdict  : NOT-JUDGED -- this program's own lines were re-run on no commit; %d commit(s) were passed over unjudged. This is not a clean trunk.", counts.Unjudged)
	default:
		say("verdict  : PASS -- the trunk audit re-ran clean at this gate; %d commit(s) were not judged.", counts.Unjudged)
	}
	return end(exit, outcome, counts.values(outcome, failed, by))
}

// closeTrunkEscalations is the entries of both pending files that name sha, and the files that are there.
func closeTrunkEscalations(w base.World, sha string) (selected string, files []string, err error) {
	dir := w.Root + "/docs" + "/escalations/"
	for _, n := range []string{"pending" + ".md", "pending-archive" + ".md"} {
		b, err := w.FS.ReadFile(dir + n)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		files = append(files, dir+n)
		selected += closeTrunkSelect(string(b), sha)
	}
	return selected, files, nil
}
