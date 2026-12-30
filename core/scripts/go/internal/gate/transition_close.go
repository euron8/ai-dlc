package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// close is the end of a story's gate 3: its ledger holds a PASS of check 26, and a check 22 that entries waived
// is waived by the adjudicator too, or was by a script.
func (t *transitionRun) close() {
	const check = "close"
	j, err := t.judged()
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "the gate-3 plans of %s: %v", t.ask.Index, err)
		return
	}
	rerun := transitionNextLine(t.ask, transitionThree, j.next(), t.tree)
	nonce := j.Nonce
	switch {
	case j.Aside:
		t.refuse(check, "run gate 3 again and pass it: "+rerun, "the newest gate 3 of %s was armed again and wrote no plan; %s is what the one before it left", t.ask.Index, base.ShownName(j.Path))
		return
	case j.Pass > 0 && nonce == "":
		t.refuse(check, "run gate 3 again and pass it: "+rerun, "the newest gate-3 plan %s names no nonce", base.ShownName(j.Path))
		return
	case j.Pass == 0:
		if nonce = t.liveVerdict(check); nonce == "" {
			return
		}
	}
	rows, err := record.CheckpointRows(t.w, nonce)
	switch {
	case err != nil:
		t.cannotRun(check, "mend what it names, then "+t.again(), "the gate-3 ledger of nonce %s: %v", nonce, err)
	case len(rows) == 0:
		t.refuse(check, "close from the checkout that ran gate 3, or run gate 3 again: "+rerun, "this checkout has no gate-3 ledger for nonce %s", nonce)
	case transitionVerdictOf(rows, "26") != record.CheckpointPass:
		t.refuse(check, "gate 3 has not passed; finish it through check 26, then "+t.again(), "the gate-3 ledger of nonce %s has no '26 PASS' row", nonce)
	}
	if t.stopped() {
		return
	}
	if j.Pass > 0 {
		t.closeWaiver(check, j, transitionVerdictOf(rows, checkSpawnLedger))
	}
	t.plan.Nonce, t.plan.Route = nonce, "close 26 PASS"
}

// closeWaiver holds a gate 3 whose check 22 was recorded, not passed, to a waiver.
func (t *transitionRun) closeWaiver(check string, j transitionJudged, row string) {
	p, there, err := record.GatePlanRead(t.w, j.Path)
	if err == nil && !there {
		err = fmt.Errorf("%s went away while it was read", base.ShownName(j.Path))
	}
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
		return
	}
	recorded, headings := transitionWaivers(p)
	if !recorded {
		return
	}
	if row == record.CheckpointWaived {
		t.plan.Add(record.GatePlanCheck22, "row 22 WAIVED in the gate-3 ledger for nonce "+j.Nonce+": a standing waiver, decided by script")
		return
	}
	path := record.AdjudVerdictPath(t.w, j.Nonce)
	v, err := record.AdjudVerdictRead(t.w, path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.cannotRun(check, "mend what it names, then "+t.again(), "the verdict %s: %v", base.ShownName(path), err)
		return
	}
	why := "it is not there"
	if err == nil {
		why = transitionWaived(v, headings)
	}
	if why != "" {
		t.refuse(check, "have check 22r recorded as "+record.AdjudWaived+", with waiver_id one of the plan's check22-waiver headings, then "+t.again(),
			"gate 3 recorded violations of check 22 that entries name (%s), and the verdict %s does not waive them: %s", base.ShownName(j.Path), base.ShownName(path), why)
	}
}

// liveVerdict is the nonce of a gate 3 that left no plan, by its verdict. "" when there is none; the refusal is
// said then.
func (t *transitionRun) liveVerdict(check string) string {
	dir := record.AdjudDir(t.w)
	names, err := t.w.FS.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.cannotRun(check, "mend what it names, then "+t.again(), "the verdicts in %s cannot be listed: %v", base.ShownName(dir), err)
		return ""
	}
	var files []record.AdjudVerdict
	for _, n := range names {
		if !strings.HasPrefix(n, "implementation-") || !strings.HasSuffix(n, record.AdjudVerdictSuffix) {
			continue
		}
		v, err := record.AdjudVerdictRead(t.w, dir+"/"+n)
		if err != nil {
			t.cannotRun(check, "mend what it names, then "+t.again(), "the verdict %s: %v", base.ShownName(dir+"/"+n), err)
			return ""
		}
		files = append(files, v)
	}
	nonce, storyless := transitionLiveVerdict(files, t.ask.Index, t.ask.Sprint)
	switch {
	case nonce == "":
		t.refuse(check, "run gate 3 and pass it: "+transitionNextLine(t.ask, transitionThree, "", t.tree), "no gate-3 plan and no verdict of story %s in sprint %s names a nonce", t.ask.Index, t.ask.Sprint)
	case storyless:
		t.plan.Add(record.GatePlanScope, fmt.Sprintf("sprint-scoped gate 3 (implementation-s%s-<TS>, no story slug): its verdict names no story, so this close cannot bind to story %s", t.ask.Sprint, t.ask.Index))
	}
	return nonce
}

// transitionAfterClose prints the gate-3 command of every story whose gates 1 and 2 have passed and, with a
// transcript directory, starts the first of them. What becomes of that is not the close's answer.
func transitionAfterClose(w base.World, a transitionAsk) {
	args := []string{a.Sprint}
	if a.Transcripts != "" {
		args = append(args, "--transcript-dir", a.Transcripts)
	}
	r := runRule(atRoot(base.GitWorld(w), w.Root), transitionNextGate3, args)
	for _, l := range linesOf(string(r.Result.Printed)) {
		if a.Transcripts != "" || strings.HasPrefix(l, "next: ") {
			fmt.Fprintln(w.Stdout, l)
		}
	}
}

var transitionNextGate3 ruleFunc = round.MergeNextGate3
