package state

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// DriveMerge is the verb: one adversarial merge, then the round's digest, its series' state and its line in the
// snapshot. The merge's answer and its exit are its own; once it has written the record, nothing that fails after
// it changes the exit.
func DriveMerge(w base.World, args []string) base.Result {
	series, snapshot, rest, ok := driveSplit(args)
	if !ok {
		return base.Usage(w, DriveMergeVerb)
	}
	ask, taken := round.LookMergeArgs(rest)
	d, res, stop := driveStart(w, DriveMergeVerb)
	if stop {
		return res
	}
	if taken && ask.DryRun {
		return base.Refuse(w, "%s: a dry run writes no record, so there is no round to report. Run it directly: %s", DriveMergeVerb,
			d.program(round.MergeAdversarialVerb, rest...))
	}
	if res = round.MergeAdversarial(w, rest); res.Exit != 0 {
		return res
	}
	dir := ""
	if path, err := base.PhysicalPath(w.FS, w.Cwd, ask.Dir); taken && err == nil {
		dir = path
	}
	return d.report(res, driveRound{Word: "merged", Facts: driveMergeFacts, Dir: dir, Series: series, Snapshot: snapshot,
		Elicitation: ask.Elicitation, Unchanged: res.Values["result"] == "unchanged"})
}

// DriveJoin is the verb: one join of repair parts, then the same.
func DriveJoin(w base.World, args []string) base.Result {
	series, snapshot, rest, ok := driveSplit(args)
	if !ok {
		return base.Usage(w, DriveJoinVerb)
	}
	d, res, stop := driveStart(w, DriveJoinVerb)
	if stop {
		return res
	}
	if res = round.Join(w, rest); res.Exit != 0 {
		return res
	}
	dir, _, _ := lookCutLast(res.Values["plan_file"], "/")
	return d.report(res, driveRound{Word: "joined", Facts: driveJoinFacts, Dir: dir, Series: series, Snapshot: snapshot, Join: true})
}

// lookCutLast parts a text at the last separator; with none, before is "" and ok false.
func lookCutLast(s, sep string) (before, after string, ok bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return "", s, false
}

// driveRound is one round that was just merged or joined.
type driveRound struct {
	Word             string
	Facts            []string
	Dir              string // its shard directory, "" when the callee did not say
	Series, Snapshot string
	Join             bool
	Elicitation      bool
	Unchanged        bool // the record was there and was not written again
}

// driveStart finds the tree the round is in.
func driveStart(w base.World, verb string) (l *lookRun, res base.Result, stop bool) {
	return lookStart(w, verb, nil, nil)
}

// program is a printed command as the caller pastes it where it stands.
func (l *lookRun) program(verb string, words ...string) string {
	return lookCommand(l.w.Root, l.cwd(), verb, words...)
}

func (l *lookRun) say(format string, a ...any) {
	fmt.Fprintln(l.w.Stdout, lookLineEnds.Replace(fmt.Sprintf(format, a...)))
}

// report prints what follows a record that was written.
func (l *lookRun) report(res base.Result, r driveRound) base.Result {
	values := map[string]string{}
	for k, v := range res.Values {
		values[k] = v
	}
	res.Values = values
	rec := values["record"]
	if rec == "" {
		l.say("NO-RECORD-LINE %s ended well and named no record; no digest, nothing written", l.verb)
		return res
	}
	if path, err := base.PhysicalFile(l.w.FS, l.w.Cwd, rec); err == nil {
		rec = path
	}
	if r.Dir == "" {
		at, name, _ := lookCutLast(rec, "/")
		r.Dir = at + "/shards/" + strings.TrimSuffix(name, ".md")
	}
	_, name, _ := lookCutLast(r.Dir, "/")
	values[driveValueDir] = r.Dir

	if r.Join && values["plan_file"] == "" {
		l.say("PLAN-NOT-WRITTEN the join filed no plan; its lines above are the plan")
	}
	digest, err := lookRoundDir(l.w, r.Dir, lookRoundAsk{NoPlan: r.Join, Status: true})
	if values[driveValueDigest] = "printed"; err != nil {
		values[driveValueDigest] = "absent"
		l.say("ABSENT digest of %s (%v)", l.rel(r.Dir), err)
	} else {
		again := []string{lookDirFlag, lookRel(l.w.Root, r.Dir)}
		if r.Join {
			again = append(again, lookNoPlanFlag)
		}
		l.rows, l.more = lookRoundJoin([]lookRoundRows{digest}), l.command(LookRoundVerb, again...)
		l.end()
	}

	l.driveState(r, values)
	if r.Unchanged {
		values[driveValueSnapshot] = "unchanged"
		l.say("SNAPSHOT-UNCHANGED (re-run)")
		return res
	}
	l.driveSnapshot(r, values, name, rec, digest.Dispositions)
	if r.Join {
		l.driveNextRow(r.Dir, values)
	}
	return res
}

// driveState prints the row of the series' state. The rule writes to a buffer: its answer is one row here.
func (l *lookRun) driveState(r driveRound, values map[string]string) {
	switch {
	case r.Series == "":
		values[driveValueState] = "skipped"
		l.say("SKIPPED cycle-state (no %s)", driveSeriesFlag)
	case r.Elicitation:
		values[driveValueState] = "skipped"
		l.say("SKIPPED cycle-state (an elicitation round is no convergence pass)")
	default:
		w := l.w
		var out, errs bytes.Buffer
		w.Stdout, w.Stderr = &out, &errs
		got := round.ConvergeState(w, []string{"--series", r.Series})
		row, state := driveCycle(got, out.Bytes(), errs.Bytes())
		values[driveValueState], values[driveValueExit] = state, strconv.Itoa(got.Exit)
		l.say("%s", row)
	}
}

// driveSnapshot writes the round's activity line and closes its open item, in one update.
func (l *lookRun) driveSnapshot(r driveRound, values map[string]string, name, rec, dispositions string) {
	snapshot := r.Snapshot
	if snapshot == "" {
		snapshot = record.SnapshotPath(l.w)
	}
	stamp := l.w.Now().UTC().Format("2006-01-02T15:04:05Z")
	args := []string{"--snapshot", snapshot, "--activity",
		driveActivity(stamp, r.Word, name, l.rel(rec), r.Facts, values, dispositions)}
	values[driveValueSnapshot] = "not-written"
	data, there, err := lookRead(l.w, snapshot)
	if !there || err != nil {
		why := "no snapshot at " + l.rel(snapshot)
		if err != nil {
			why = fmt.Sprintf("%s cannot be read: %v", l.rel(snapshot), err)
		}
		l.say("SNAPSHOT-NOT-WRITTEN %s; the command: %s", why, l.program(record.SnapshotUpdateVerb, args...))
		return
	}
	mine, closes := record.DriveOpenItems(data, driveItem(name))
	if closes {
		args = append(args, "--close-item", driveItem(name))
	}
	if got := record.SnapshotUpdate(l.w, args); got.Exit != 0 {
		values[driveValueRefused] = got.Values[record.SnapshotRefusedKey]
		l.say("SNAPSHOT-NOT-WRITTEN %s exit %d (its reason is above); the command: %s", record.SnapshotUpdateVerb, got.Exit,
			l.program(record.SnapshotUpdateVerb, args...))
		return
	}
	values[driveValueSnapshot] = "written"
	if values[driveValueItem] = "closed"; closes {
		return
	}
	values[driveValueItem] = "not-closed"
	rounds, _ := record.DriveOpenItems(data, record.DriveRoundItem)
	l.say("OPEN-ITEM-NOT-CLOSED %d lines of Open Items hold '%s'; an item is closed only when it opens with that and is the one line that holds it. Lines there that name a round: %d",
		len(mine), driveItem(name), len(rounds))
	for _, item := range rounds {
		l.say("%s", lookCut(item, lookRowCut))
	}
	if len(rounds) > 0 {
		l.say("close the one this round opened: %s --close-item '<text of that line>'", l.program(record.SnapshotUpdateVerb, "--snapshot", snapshot))
	}
}

// driveNextRow says what the plan of a join opens.
func (l *lookRun) driveNextRow(dir string, values map[string]string) {
	path := values["plan_file"]
	values[driveValueNext] = "none"
	if path == "" {
		return // the row that says so stands above
	}
	plan, err := record.JoinPlanRead(l.w, dir)
	if err != nil {
		values[driveValueNext] = driveNextUnread
		l.say("NEXT the plan %s cannot be read (%v); its lines above are the plan", l.rel(path), err)
		return
	}
	next, unassessed := driveNext(plan)
	values[driveValueNext] = next
	switch {
	case next == driveNextUnread:
		l.say("NEXT nothing is dealt from %s: %d of its lines name a lane that cannot be read; run %s <the arguments of this round's join> again or repair the plan", l.rel(path), len(plan.Unread), l.program(round.JoinVerb))
	case next == "brief":
		l.say("NEXT %s <the arguments of this round's first run> --plan-file %s", l.program(round.BriefCrossVerb), lookQuoted(path))
	case next == "lanes":
		l.say("NEXT dispatch the lanes and fan-in from %s; it names no CROSS: item, so there is no brief to write", l.rel(path))
	}
	if unassessed > 0 {
		l.say("UNASSESSED %d items of %s could not be assessed; none of them is passed", unassessed, l.rel(path))
	}
}
