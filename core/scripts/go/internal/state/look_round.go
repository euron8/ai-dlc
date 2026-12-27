package state

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const (
	lookPassFlag   = "--pass"
	lookDirFlag    = "--dir"
	lookFromFlag   = "--from"
	lookNoPlanFlag = "--no-plan"
)

// errLookLate stops the reading of a directory at its deadline.
var errLookLate = errors.New("the time is up")

// lookRoundAsk is how one shard directory is read.
type lookRoundAsk struct {
	NoPlan   bool      // leave the plan's rows out
	Status   bool      // ask whether each seat is delivered, which reads transcripts and may start git
	Deadline time.Time // the zero time is none
}

// LookRound is the verb: one fan-out round from its shard directories.
func LookRound(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookRoundVerb, args, map[string]int{
		lookPassFlag: lookFlagValue, lookDirFlag: lookFlagValue, lookFromFlag: lookFlagValue, lookNoPlanFlag: lookFlagOnly,
	})
	if stop {
		return res
	}
	v := l.args.Value
	ok, pass := true, 0
	if l.args.has(lookPassFlag) {
		pass, ok = lookNumber(v[lookPassFlag])
	}
	if ok && l.args.has(lookFromFlag) {
		l.from, ok = lookNumber(v[lookFromFlag])
	}
	byDir := l.args.has(lookDirFlag)
	if byDir {
		ok = ok && len(l.args.Words) == 0 && pass == 0
	} else {
		ok = ok && len(l.args.Words) == 1 && lookPlainName(l.args.Words[0])
	}
	if !ok {
		return base.Usage(w, LookRoundVerb)
	}
	ask := lookRoundAsk{NoPlan: l.args.has(lookNoPlanFlag), Status: true}
	var again []string
	if byDir {
		again = l.roundOf(v[lookDirFlag], ask)
	} else {
		again = l.roundStep(l.args.Words[0], pass, ask)
	}
	if ask.NoPlan {
		again = append(again, lookNoPlanFlag)
	}
	l.more = l.command(LookRoundVerb, again...)
	return l.end()
}

// lookRoundFind is the shard directory a caller names: from the root, else from where it stands.
func lookRoundFind(w base.World, dir string) (path string, there bool, err error) {
	for _, from := range []string{w.Root, w.Cwd} {
		full := dir
		if !strings.HasPrefix(dir, "/") {
			full = from + "/" + dir
		}
		path, err = base.PhysicalPath(w.FS, from, dir)
		if err != nil {
			if lookAbsentErr(w, full, err) {
				continue
			}
			return "", true, err
		}
		i, err := w.FS.Stat(path)
		if err != nil && !lookAbsentErr(w, full, err) {
			return "", true, err
		}
		if err == nil && i.IsDir {
			return path, true, nil
		}
	}
	return "", false, nil
}

func (l *lookRun) roundOf(dir string, ask lookRoundAsk) (again []string) {
	path, there, err := lookRoundFind(l.w, dir)
	switch {
	case err != nil:
		l.rows.unresolved("shard directory %s (%v)", base.ShownName(dir), err)
	case !there:
		l.rows.absent("shard directory %s", base.ShownName(dir))
	default:
		rows, err := lookRoundDir(l.w, path, ask)
		if err != nil {
			l.rows.unresolved("%s (%v)", l.rel(path), err)
		}
		l.rows = append(l.rows, lookRoundJoin([]lookRoundRows{rows})...)
		dir = lookRel(l.w.Root, path)
	}
	return []string{lookDirFlag, dir}
}

func (l *lookRun) roundStep(step string, pass int, ask lookRoundAsk) (again []string) {
	again = []string{step}
	sprint := l.sprint()
	if sprint == "" {
		return again
	}
	again = append([]string{lookSprintFlag, sprint}, again...)
	dir := record.OutputPath(l.w, "planning-artifacts/s"+sprint+"/shards")
	names, there, err := lookNames(l.w, dir)
	if !there {
		l.rows.absent("%s/", l.rel(dir))
		return again
	}
	if err != nil {
		l.rows.unresolved("%s (cannot be listed: %v)", l.rel(dir), err)
		return again
	}
	of := map[int][]string{}
	newest, unread := 0, false
	for _, n := range names {
		k, ok := lookRoundPass(n, step)
		if !ok && (pass != 0 || !lookRoundOddPass(n, step)) {
			continue
		}
		if i, err := l.w.FS.Stat(dir + "/" + n); err != nil {
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(dir+"/"+n), err)
			unread = true
			continue
		} else if !i.IsDir {
			continue
		}
		if !ok {
			l.rows.unresolved("%s (its pass number cannot be read, so it may be the newest)", l.rel(dir+"/"+n))
			unread = true
			continue
		}
		of[k] = append(of[k], dir+"/"+n)
		newest = max(newest, k)
	}
	if pass == 0 {
		if pass = newest; pass == 0 && unread {
			return again // its open row stands above: one is there
		} else if pass == 0 {
			l.rows.absent("shard directory %s/%s-p<N> or %s-*-p<N>", l.rel(dir), step, step)
			return again
		}
	}
	again = append(again, lookPassFlag, strconv.Itoa(pass))
	l.rows.add("round %s pass=%d sprint=%s", step, pass, sprint)
	var all []lookRoundRows
	for _, d := range of[pass] {
		rows, err := lookRoundDir(l.w, d, ask)
		if err != nil {
			rows.Head.unresolved("%s (%v)", l.rel(d), err)
		}
		all = append(all, rows)
	}
	if len(all) == 0 {
		l.rows.absent("shard directory %s/%s-p%d or %s-*-p%d", l.rel(dir), step, pass, step, pass)
	}
	l.rows = append(l.rows, lookRoundJoin(all)...)
	return again
}

// LookRoundDir is one shard directory's digest, for a caller that keeps it only when that directory was read: the
// rows a look-up prints of it, cut to the same bounds, with no closing count. answered is false when the
// directory is not there, cannot be read, or was not read whole by the deadline; the zero time is no deadline.
// It starts no command and leaves out the seats' delivery status, whose reading has no bound.
func LookRoundDir(w base.World, dir string, noPlan bool, deadline time.Time) (rows []string, answered bool) {
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if w.Root == "" || err != nil {
		return nil, false
	}
	w = lookAt(w, root)
	path, there, err := lookRoundFind(w, dir)
	if err != nil || !there {
		return nil, false
	}
	got, err := lookRoundDir(w, path, lookRoundAsk{NoPlan: noPlan, Deadline: deadline})
	if err != nil {
		return nil, false
	}
	all := lookRoundJoin([]lookRoundRows{got})
	shown := lookCap(all, 1)
	rows = shown.Rows
	if shown.Left > 0 {
		words := []string{lookDirFlag, lookRel(root, path)}
		if noPlan {
			words = append(words, lookNoPlanFlag)
		}
		rows = append(rows, lookTruncated(shown, lookCommand(root, root, LookRoundVerb, words...)))
	}
	return rows, true
}

// lookRoundDir reads one shard directory. An error is a directory that could not be listed, or the deadline.
func lookRoundDir(w base.World, dir string, ask lookRoundAsk) (d lookRoundRows, err error) {
	shown := func(path string) string { return base.ShownName(lookRel(w.Root, path)) }
	rel := shown(dir)
	name := dir[strings.LastIndexByte(dir, '/')+1:]
	late := func() bool { return !ask.Deadline.IsZero() && !w.Now().Before(ask.Deadline) }
	read := func(path string) ([]byte, bool, error) {
		if late() {
			return nil, true, errLookLate
		}
		return lookRead(w, path)
	}
	names, there, err := lookNames(w, dir)
	if err != nil {
		return d, err
	}
	if !there {
		return d, errors.New("it is not there")
	}

	// The seats.
	var seats []round.LookFile
	var paths, order []string
	marks := map[string]bool{}
	marked, unread := 0, 0
	for _, n := range names {
		if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".md") {
			continue
		}
		path := dir + "/" + n
		if i, err := w.FS.Stat(path); err == nil && i.IsDir {
			continue
		}
		data, _, err := read(path)
		if errors.Is(err, errLookLate) {
			return d, err
		}
		paths, order = append(paths, path), append(order, n)
		marks[n] = false
		if err != nil {
			unread++
			d.Unmarked.unresolved("%s (cannot be read: %v)", shown(path), err)
			continue
		}
		line, nr, ok := round.LookMarked(data)
		if marks[n] = ok; ok {
			marked++
			d.Marked.add("%s:%s", shown(path), lookCut(lookHit{nr, line}.String(), 180))
		} else {
			d.Unmarked.add("%s:%d no seat-complete: last line", shown(path), nr)
		}
		seats = append(seats, round.LookFile{Name: n, Data: data})
	}
	repair := round.LookRepairRound(name)
	kind := "review"
	if repair {
		kind = "repair"
	}
	d.Head.add("%s/ seats=%d marked=%d kind=%s", rel, len(paths), marked, kind)

	// The record: its place comes from the directory's name, never from a path the plan carries.
	parent := dir[:strings.LastIndexByte(dir, '/')]
	if strings.HasSuffix(parent, "/shards") {
		parent = strings.TrimSuffix(parent, "/shards")
	}
	var rec []byte
	recName, recBad := "", false
	for _, n := range round.LookRecordNames(name) {
		data, there, err := read(parent + "/" + n)
		if errors.Is(err, errLookLate) {
			return d, err
		}
		if err != nil {
			d.Head.unresolved("record %s (cannot be read: %v)", shown(parent+"/"+n), err)
			recBad = true
		}
		if there {
			if len(data) > 0 {
				rec, recName = data, n
			}
			break
		}
	}

	// The plan.
	planPath := record.JoinPlanPath(dir)
	planRel := shown(planPath)
	plan, planThere, planErr := read(planPath)
	if errors.Is(planErr, errLookLate) {
		return d, planErr
	}
	if planErr != nil {
		d.Head.unresolved("%s (cannot be read: %v)", planRel, planErr)
	} else if planThere && !ask.NoPlan {
		d.lookPlanRows(planRel, lookLines(plan), rec != nil)
	}
	switch first := shown(parent + "/" + round.LookRecordNames(name)[0]); {
	case rec != nil:
		d.Head.add("record %s", shown(parent+"/"+recName))
	case recBad:
	case !repair && lookRoundUnmerged(w, dir, name):
		d.Head.add("record none: no merge reads %s/, the shard files are the record", rel)
	case !repair:
		d.Head.absent("merged pass %s (not merged)", first)
	case planThere:
		d.Head.absent("joined record %s", first)
	default:
		d.Head.absent("%s (not joined)", planRel)
	}
	d.lookRoundRoutes(w, dir)
	if ask.Status && len(paths) > 0 {
		d.lookRoundStatus(w, rel, paths)
	}

	// The findings or the entries: the record's, else the shards'.
	detail := &d.Early
	if rec != nil || marked == len(paths) {
		detail = &d.Found
	}
	files, prefix := seats, name+"/"
	if rec != nil {
		files, prefix = []round.LookFile{{Name: recName, Data: rec}}, ""
	}
	switch {
	case late():
		return d, errLookLate
	case recBad || len(files) == 0:
	case repair:
		d.lookRoundEntries(prefix, files, rec != nil, order, marks, detail)
	default:
		d.lookRoundFindings(prefix, files, rec != nil, detail)
	}
	if unread > 0 && rec == nil {
		d.Head.unresolved("%d shards of %s/ could not be read; the counts are without them", unread, rel)
	}
	return d, nil
}

// lookRoundUnmerged says whether no merge reads a directory of that name. requirements-elicitation is the one
// such name a merge does read, by its elicitation form.
func lookRoundUnmerged(w base.World, dir, name string) bool {
	if name == "requirements-elicitation" {
		return false
	}
	rows, err := round.MergeAdvCheckShardDirs(w, []string{dir})
	return err == nil && len(rows) == 1 && rows[0].State == round.MergeAdvDirSkip
}

// lookRoundRoutes adds the count of the findings a repair round routed to serial work.
func (d *lookRoundRows) lookRoundRoutes(w base.World, dir string) {
	rows, faults, there, err := record.JoinPartitionRead(w, dir)
	path := base.ShownName(lookRel(w.Root, record.JoinPartitionPath(dir)))
	switch {
	case err != nil:
		d.Head.unresolved("%s (cannot be read: %v)", path, err)
	case len(faults) > 0:
		d.Head.unresolved("%s: %d damaged lines: %s", path, len(faults), lookCut(faults[0].Text, lookTextCut))
	case there:
		d.Head.add("%s: routed=%d", path, len(rows))
	}
}

func (d *lookRoundRows) lookRoundStatus(w base.World, rel string, paths []string) {
	status, err := round.WaitStatusOf(w, round.WaitStatusOptions{Complete: true}, paths)
	if err != nil {
		d.Head.unresolved("status of the seats of %s/ (%v)", rel, err)
	}
	for _, line := range status.Lines {
		switch {
		case lookOpens(round.WaitWordStatus)(line):
			d.Head.quote("%s/ %s", rel, line)
		case !lookOpens(round.WaitWordDelivered, round.WaitWordMarked)(line):
			d.Waiting.quote("%s", strings.Replace(line, w.Root+"/", "", 1))
		}
	}
}
