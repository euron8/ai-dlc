package state

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	lookGateFlag  = "--gate"
	lookLedgerEnd = ".tsv"
)

// LookGate is the verb: where a gate stands. A story's is its newest plan; a gate type's is the newest ledger,
// with the checks that did not pass and the head of the worklist. Both end in the newest gate run a task printed.
func LookGate(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookGateVerb, args, map[string]int{lookGateFlag: lookFlagValue, lookTasksFlag: lookFlagValue})
	if stop {
		return res
	}
	if len(l.args.Words) != 1 || !lookPlainName(l.args.Words[0]) {
		return base.Usage(w, LookGateVerb)
	}
	subject := l.args.Words[0]
	if story := lookGateStory(subject); story != "" {
		l.gatePlan(story, l.args.Value[lookGateFlag])
	} else if l.args.has(lookGateFlag) {
		return base.Usage(w, LookGateVerb) // a gate type has no gates 1 to 3
	} else {
		l.gateLedger(subject)
	}
	l.taskGateRun()
	return l.end()
}

func (l *lookRun) gatePlan(story, gate string) {
	sprint := l.sprint()
	if sprint == "" {
		return
	}
	dir := l.rel(record.MergePlanDir(l.w, sprint))
	plans, err := record.MergePlanList(l.w, sprint)
	if err != nil {
		l.rows.unresolved("%s (%v)", dir, err)
		return
	}
	var newest *lookTaskFile
	pass := 0
	for _, p := range plans {
		if p.Index != story || gate != "" && p.Gate != gate {
			continue
		}
		i, err := l.w.FS.Stat(p.Path)
		if err != nil {
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(p.Path), err)
			continue
		}
		if newest == nil || i.ModTime.After(newest.Time) || i.ModTime.Equal(newest.Time) && p.Pass > pass {
			newest, pass = &lookTaskFile{Path: p.Path, Time: i.ModTime}, p.Pass
		}
	}
	if newest == nil {
		if gate == "" {
			gate = "<N>"
		}
		l.rows.absent("gate-transition plan %s/%s-g%s-p<K>.plan", dir, story, gate)
		return
	}
	lines, ok := l.lines(newest.Path)
	if !ok {
		return
	}
	keys := record.LookPlanKeys()
	l.quoteHits(newest.Path, lookHits(lines, func(line string) bool {
		key, _, is := strings.Cut(line, ":")
		return is && slices.Contains(keys, key)
	}), 20)
	l.rows.add("%s: %s lines=%d", l.rel(newest.Path), record.LookPlanGateLog, len(lookHits(lines, lookOpens(record.LookPlanGateLog+": "))))
}

// lookLedgerOf is the nonce of a gate type's ledger: the type, a hyphen, and a time that opens with a digit, so
// that one type is never taken for another whose name begins with it.
func lookLedgerOf(name, gate string) (nonce string, ok bool) {
	nonce, ok = strings.CutSuffix(name, lookLedgerEnd)
	stamp, is := strings.CutPrefix(nonce, gate+"-")
	return nonce, ok && is && stamp != "" && base.IsDigitC(stamp[0])
}

func (l *lookRun) gateLedger(gate string) {
	dir := record.CheckpointDir(l.w)
	names, _, err := lookNames(l.w, dir)
	if err != nil {
		l.rows.unresolved("%s (cannot be listed: %v)", l.rel(dir), err)
		return
	}
	var newest lookTaskFile
	nonce := ""
	for _, n := range names {
		at, ok := lookLedgerOf(n, gate)
		if !ok {
			continue
		}
		i, err := l.w.FS.Stat(dir + "/" + n)
		if err != nil || !i.IsRegular {
			l.rows.unresolved("%s (cannot be read)", l.rel(dir+"/"+n))
			continue
		}
		if nonce == "" || lookNewer(i.ModTime, at, newest.Time, nonce) {
			newest, nonce = lookTaskFile{Path: dir + "/" + n, Time: i.ModTime}, at
		}
	}
	if nonce == "" {
		l.rows.absent("checkpoint ledger %s/%s-<nonce>%s", l.rel(dir), gate, lookLedgerEnd)
		return
	}
	path := l.rel(newest.Path)
	rows, err := record.CheckpointRows(l.w, nonce)
	if err != nil {
		l.rows.unresolved("%s (%v)", path, err)
		return
	}
	pass := 0
	var rest lookRows
	for _, r := range rows {
		if r.Verdict == record.CheckpointPass {
			pass++
			continue
		}
		rest.quote("%s: %s %s %s %s", path, r.ID, lookOr(r.Verdict), lookOr(r.At), r.Note)
	}
	l.rows.add("%s: checks=%d pass=%d", path, len(rows), pass)
	l.rows = append(l.rows, rest...)
	if len(rest) == 0 && len(rows) > 0 {
		l.rows.add("%s: every check PASS", path)
	}
	l.gateWorklist(nonce)
}

func (l *lookRun) gateWorklist(nonce string) {
	path, err := record.LookWorklistPath(l.w, nonce)
	if err != nil {
		l.rows.unresolved("worklist of %s (%v)", nonce, err)
		return
	}
	rows, there, err := record.LookWorklistRead(l.w, nonce)
	switch {
	case err != nil:
		l.rows.unresolved("worklist: %v", err)
	case !there:
		l.rows.absent("worklist %s", l.rel(path))
	default:
		l.rows.add("%s: checks=%d", l.rel(path), len(rows))
		for i, r := range rows[:min(len(rows), 5)] {
			l.rows.add("%s:%d: %s", l.rel(path), i+1, lookCut(r.Line(), lookTextCut))
		}
	}
}
