package gate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// closePass is a gate pass that nothing holds any more: all that its writes need, read before the first of them.
type closePass struct {
	w     base.World // at the project's root
	ask   closeAsk
	again string // the command that runs this close again
	run   record.GateRun

	rows      []closeRow
	titles    map[string]string
	stories   []record.GatelogStory
	reminders []string
	metrics   []record.GatelogMetric

	snapped bool // the snapshot holds this gate already, or stands at a later one
	later   bool // it stands at a later one and nothing says that it held this one
	logged  bool // the gate log does

	budget string // what the budget rule said
	entry  []byte // the gate log's entry, once the evidence rule passed it
}

// Close ends a gate: it adopts the adjudicator's verdict, records the gate in the snapshot, the metrics, the gate
// log and the ledger, and closes the checkpoint. Every test that can refuse the close runs before the first write.
// Each write happens once for a nonce: a close that was cut goes on, when it is run again, where it stopped.
func Close(w base.World, args []string) base.Result {
	p, stopped := closeStart(w, args)
	if p == nil {
		return stopped
	}
	for _, step := range p.steps() {
		if stop := step(); stop != nil {
			return p.stop(*stop)
		}
	}
	return closeSay(w, closePassLines(p.run.Gate, p.run.Nonce, p.rows), 0)
}

// closeSay prints a close's lines and answers with its exit.
func closeSay(w base.World, text string, exit int) base.Result {
	if _, err := io.WriteString(w.Stdout, text); err != nil {
		return base.Refuse(w, "%s: its lines could not be printed: %v", CloseVerb, err)
	}
	return base.Result{Exit: exit}
}

// stop ends a close that a step stopped.
func (p *closePass) stop(s closeStop) base.Result {
	if s.ID == "" {
		return base.Refuse(p.w, "%s: %s; what was written stays, and this goes on from there: %s", CloseVerb, s.Why, p.again)
	}
	s.Fix = trimBlanks(s.Fix + " then run it again: " + p.again)
	return closeSay(p.w, closeStopLines(p.run.Gate, p.run.Nonce, []closeStop{s}, ""), s.Exit)
}

// closeStart runs every test that can refuse the close and reads what its writes need. No pass: the close is over
// with the result. It writes nothing, but that it closes the checkpoint of a gate only the adjudicator's own FAIL
// holds.
func closeStart(w base.World, args []string) (*closePass, base.Result) {
	ask, wrong := closeParse(args)
	if wrong != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", CloseVerb, wrong)
		return nil, base.Usage(w, CloseVerb)
	}
	cannot := func(format string, a ...any) (*closePass, base.Result) {
		return nil, base.Refuse(w, "%s: %s; nothing was written", CloseVerb, fmt.Sprintf(format, a...))
	}
	g, ok := Table(ask.Gate)
	if !ok {
		return cannot("there is no gate %q", ask.Gate)
	}
	at, err := namedRoot(w, ask.Root)
	if err != nil {
		return cannot("%v", err)
	}
	if _, err := base.OwnGitDir(at, at.Root); err != nil {
		return cannot("%v", err)
	}
	open, err := record.CheckpointOpenNonce(at)
	if err != nil {
		return cannot("which gate is open cannot be told: %v", err)
	}
	if open.Present && open.Nonce != ask.Nonce {
		return cannot("%s is not the open gate (that is %q): close that one first, or, when no gate can have that name, delete the file %s", ask.Nonce, open.Nonce,
			ShellWord(record.CheckpointDir(at)+"/OPEN"))
	}
	run, err := record.GateRunRead(at, ask.Nonce)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(w.Stderr, "%s: the gate's first half left no record at %s: run it first: %s\n", CloseVerb, ask.Nonce,
			Command(ArmsVerb, "--gate", ask.Gate, "--sprint", ask.Sprint, "--step", ask.Step))
		return nil, base.Result{Exit: 1}
	}
	if err != nil {
		return cannot("the record of the gate's first half cannot be read: %v", err)
	}
	if why := closeOtherGate(ask, run); why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", CloseVerb, why)
		return nil, base.Result{Exit: 1}
	}
	if why := closeRecordWrong(run, g.Type); why != "" {
		return cannot("the record %s is damaged: %s", base.ShownName(run.Path), why)
	}
	p := &closePass{w: at, ask: ask, run: run}
	words := make([]string, len(args))
	for i, a := range args {
		words[i] = ShellWord(a)
	}
	p.again = Command(CloseVerb, words...)

	ledger, err := record.CheckpointRows(at, ask.Nonce)
	if err != nil {
		return cannot("the ledger cannot be read: %v", err)
	}
	judged, stops, failed := p.tests(g, ledger, open)
	if len(stops) > 0 {
		return nil, p.refused(stops, failed)
	}
	p.rows = closeRows(run, judged, ledger)
	if stop := p.facts(); stop != nil {
		if stop.ID == "" {
			return cannot("%s", stop.Why)
		}
		return nil, p.stop(*stop)
	}
	return p, base.Result{}
}

// refused prints every reason the gate does not close. failed is the checks the adjudicator failed, when nothing
// else holds the gate: that ends the nonce, since the next pass has one of its own, and so its checkpoint is
// closed here. In every other case the gate stays open for the same close to be run again.
func (p *closePass) refused(stops []closeStop, failed []string) base.Result {
	exit, note := 1, ""
	for i, s := range stops {
		if !s.Own {
			stops[i].Fix = "fix it, then run it again: " + p.again
		}
		exit = max(exit, s.Exit)
	}
	if len(failed) > 0 {
		if err := record.CheckpointCloseGate(p.w, p.run.Nonce); err != nil {
			exit, note = 2, fmt.Sprintf("%s: %s carries a FAIL verdict, and its checkpoint could not be closed: %v", CloseVerb, p.run.Nonce, err)
		} else {
			redo := Command(ArmsVerb, append(append([]string{"--gate", p.run.Gate}, repairedWords(p.run.Repaired)...), "<flags>")...)
			if p.run.Gate == GateImplementation3 {
				redo = Command(TransitionVerb, append(append([]string{"<story>", "3"}, repairedWords(p.run.Repaired)...), "<flags>")...)
			}
			stops[0].Fix = fmt.Sprintf("take %s through Gate Failure; this nonce is closed, and the re-dispatch mints a fresh one: %s", strings.Join(failed, ", "), redo)
			note = fmt.Sprintf("%s: %s is closed on a FAIL verdict; the next pass has a nonce of its own", CloseVerb, p.run.Nonce)
		}
	}
	return closeSay(p.w, closeStopLines(p.run.Gate, p.run.Nonce, stops, note), exit)
}

// firstFlags is what a close knows of the words its gate was opened with, beyond the gate, sprint and step.
func (p *closePass) firstFlags() (words []string) {
	for _, s := range p.run.Stories {
		words = append(words, "--story", ShellWord(armsRoot(s, p.w.Root)))
	}
	for _, f := range [][2]string{{"--transcript", p.ask.Transcript}, {"--transcript-dir", p.ask.TranscriptDir}, {"--root", p.ask.Root}} {
		if f[1] != "" {
			words = append(words, f[0], ShellWord(f[1]))
		}
	}
	return words
}

// tests is every reason the gate does not close, and the adjudicator's answers when there is none. failed: see
// closeSoleFail.
func (p *closePass) tests(g GateRows, ledger []record.CheckpointRow, open record.CheckpointOpenMark) (judged map[string]closeJudged, stops []closeStop, failed []string) {
	stops = closeLedgerStops(p.run, ledger)
	hold := func(exit int, format string, a ...any) {
		stops = append(stops, closeStop{ID: "26", Exit: exit, Why: fmt.Sprintf(format, a...)})
	}
	nonce := p.run.Nonce

	expected := runRule(p.w, checks.AdjudExpected, []string{p.run.GateType})
	list, there, err := record.LookWorklistRead(p.w, nonce)
	if why, exit := closeRunWrong(expected); exit != 0 {
		hold(2, "the escalated set cannot be derived: %s", why)
	} else if err != nil {
		hold(2, "the worklist cannot be read: %v", err)
	} else if !there {
		hold(1, "the worklist of %s is missing", nonce)
	} else if why := closeWorklistWrong(list, p.run.Judgment, linesOf(expected.Result.Values["checks"]), g.ID == g.Type); why != "" {
		hold(1, "%s", why)
	}

	path := p.ask.Verdict
	if path == "" {
		path = record.AdjudVerdictPath(p.w, nonce)
	}
	if there, err := record.AdjudThere(p.w, path); err != nil {
		hold(2, "the verdict %s cannot be read: %v", base.ShownName(path), err)
		return nil, stops, nil
	} else if !there {
		hold(1, "there is no verdict at %s", base.ShownName(path))
		return nil, stops, nil
	}
	words := []string{p.run.GateType, path}
	if p.ask.Transcript != "" {
		words = append(words, "--transcript", p.ask.Transcript)
	}
	if p.ask.TranscriptDir != "" {
		words = append(words, "--transcript-dir", p.ask.TranscriptDir)
	}
	ruled := runRule(p.w, checks.AdjudVerdict, words)
	outcome := ruled.Result.Values["outcome"]
	why, exit := closeAdjudicated(ruled, nonce)
	if exit != 0 {
		hold(exit, "%s", why)
		if outcome != "blocked" {
			return nil, stops, nil
		}
	}
	v, err := record.AdjudVerdictRead(p.w, path)
	switch {
	case err != nil:
		hold(2, "the verdict cannot be read: %v", err)
	case exit != 0:
		failed = closeSoleFail(stops, ruled, v, nonce, open)
	default:
		covers, err := record.GatelogCoversParse(ruled.Result.Values[checks.AdjudSuppressedBy])
		if err != nil {
			hold(2, "the suppressions the adjudication rule named cannot be read: %v", err)
			return nil, stops, nil
		}
		if judged, why = closeVerdictRows(v, nonce, p.run.Judgment, outcome, covers); why != "" {
			hold(1, "%s", why)
		}
		if len(stops) == 0 {
			if why := closeUnrepaired(p.run.Repaired, v); why != "" {
				stop := closeStop{ID: checkSuppressions, Exit: 1, Why: why, Own: true, Fix: ""}
				if p.run.Gate == GateImplementation3 {
					story := ""
					if len(p.run.Stories) == 1 {
						story = armsRoot(p.run.Stories[0], p.w.Root)
					}
					index, pass := closeThreePlan(p.w, p.run.Sprint, p.run.Nonce)
					stop.ID, stop.Fix = "2", closeUnrepairedThree(p.run, story, p.ask.TranscriptDir, index, pass)
				} else {
					stop.Fix = closeUnrepairedFix(g, p.run, p.firstFlags())
				}
				stops = append(stops, stop)
			}
		}
	}
	return judged, stops, failed
}

// closeThreePlan is the story index and the pass of the gate-3 plan that names this nonce, as the transition was
// asked for them; "" for both when no plan can be read that does.
func closeThreePlan(w base.World, sprint, nonce string) (index, pass string) {
	plans, err := record.MergePlanList(w, sprint)
	if err != nil {
		return "", ""
	}
	for _, m := range plans {
		if m.Gate != transitionThree {
			continue
		}
		if p, _, err := record.GatePlanRead(w, m.Path); err == nil && p.Nonce == nonce {
			return m.Index, strconv.Itoa(m.Pass)
		}
	}
	return "", ""
}
