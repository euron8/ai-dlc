package checks

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// ArtifactBudgetVerb measures the artifacts the pipeline reads whole and judges the snapshot's shape and stamps.
const ArtifactBudgetVerb = "check artifact-budget"

func init() {
	base.Register(base.Verb{Name: ArtifactBudgetVerb, Run: ArtifactBudget,
		Usage: "[--only <name>] [--warn-only] [--fail-on <name>]... | --stamps <candidate> --payload <file> | --measure <candidate>"})
}

// ArtifactBudget is the verb. It writes nothing, takes no lock and never waits: the snapshot's writer asks the
// --stamps and --measure forms while it holds the snapshot's lock.
func ArtifactBudget(w base.World, args []string) base.Result {
	call, why := artifactBudgetArgs(args)
	if why != "" {
		base.Refuse(w, "%s: %s", ArtifactBudgetVerb, artifactBudgetOneLine(why))
		return base.Usage(w, ArtifactBudgetVerb)
	}
	if err := artifactBudgetRoot(w); err != nil {
		return artifactBudgetBroken(w, err)
	}
	// The stamps form uses no size setting: a bad one must not stop every write.
	if call.Form == artifactBudgetFormStamps {
		if _, err := artifactBudgetStrike(w.Env); err != nil {
			return artifactBudgetBroken(w, err)
		}
		return artifactBudgetStamps(w, call)
	}
	set, err := artifactBudgetSettingsOf(w.Env)
	if err != nil {
		return artifactBudgetBroken(w, err)
	}
	if call.Form == artifactBudgetFormMeasure {
		return artifactBudgetMeasure(w, call.Candidate, set)
	}
	return artifactBudgetSweep(w, call, set)
}

// artifactBudgetBroken answers a call that could not be judged.
func artifactBudgetBroken(w base.World, err error) base.Result {
	return base.Refuse(w, "FAIL: %s could not run: %s", ArtifactBudgetVerb, artifactBudgetOneLine(err.Error()))
}

func artifactBudgetRoot(w base.World) error {
	st, err := w.FS.Stat(w.Root)
	if err != nil {
		return fmt.Errorf("the project root cannot be read: %w", err)
	}
	if !st.IsDir {
		return fmt.Errorf("the project root %s is not a directory", base.ShownName(w.Root))
	}
	return nil
}

// artifactBudgetRead is the bytes of a plain file. Nothing at the path, and a thing whose bytes have no end, are
// errors as well.
func artifactBudgetRead(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	return w.FS.ReadFile(path)
}

// artifactBudgetReadText is artifactBudgetRead for a file judged line by line.
func artifactBudgetReadText(w base.World, path string) ([]byte, error) {
	data, err := artifactBudgetRead(w, path)
	if err == nil && !artifactBudgetIsPlain(data) {
		err = fmt.Errorf("%s holds a NUL byte, so its lines cannot be told", base.ShownName(path))
	}
	return data, err
}

// artifactBudgetMeasure answers one file's size in tokens against the snapshot's budget.
func artifactBudgetMeasure(w base.World, path string, set artifactBudgetSettings) base.Result {
	data, err := artifactBudgetRead(w, path)
	if err != nil {
		return artifactBudgetBroken(w, fmt.Errorf("the candidate cannot be read: %w", err))
	}
	v := artifactBudgetFigures(int64(len(data))/set.BPT, set.Snapshot, set)
	fmt.Fprintf(w.Stdout, "tokens=%s budget=%s ceiling=%s bytes_per_token=%s\n", v["tokens"], v["budget"], v["ceiling"], v["bytes_per_token"])
	return base.Result{Values: v}
}

// artifactBudgetStamps judges the lines a write added to the snapshot, and no other. It answers on Stderr alone:
// the lines of a refusal, and lines that open with WARN, which the writer passes on.
func artifactBudgetStamps(w base.World, call artifactBudgetCall) base.Result {
	cand, err := artifactBudgetReadText(w, call.Candidate)
	if err != nil {
		return artifactBudgetBroken(w, fmt.Errorf("the candidate cannot be read: %w", err))
	}
	pay, err := artifactBudgetReadText(w, call.Payload)
	if err != nil {
		return artifactBudgetBroken(w, fmt.Errorf("the payload cannot be read: %w", err))
	}
	doc := record.SnapshotParse(cand)
	keep, missing := artifactBudgetAdded(doc.Lines, record.SnapshotParse(pay).Lines)
	if missing != "" {
		return artifactBudgetBroken(w, fmt.Errorf("the candidate does not hold a line of the payload: %q", artifactBudgetCut(missing, 60)))
	}
	rel, now := base.ShownName(filepath.Base(call.Candidate)), w.Now().Unix()
	bad := artifactBudgetFuture(doc, rel, now, keep)
	bad = append(bad, artifactBudgetMalformed(doc, rel, keep)...)
	warns := artifactBudgetEstimated(doc, rel, now, keep)

	t := artifactBudgetTimes(w, doc, rel, artifactBudgetBeside(call.Candidate), keep)
	bad = append(append(bad, t.Backdated...), t.Late...)
	warns = append(append(warns, artifactBudgetNotes(t.Notes, rel)...), t.Damaged...)
	unsettled := t.Unsettled
	if len(t.Skipped) > 0 {
		// A new row with a stamp is of a dispatch just made, so one that nothing tells the time of is refused too. One
		// that was in flight before may be of an earlier session, and is judged as the sweep judges it, as is every row
		// with no stamp: it is not asked whether it is new.
		var stamped, bare []artifactBudgetSkipped
		for _, s := range t.Skipped {
			if s.Row.Stamp == "" {
				bare = append(bare, s)
			} else {
				stamped = append(stamped, s)
			}
		}
		warns = append(warns, artifactBudgetSkipLines(bare)...)
		if len(stamped) > 0 {
			had, err := artifactBudgetHadRows(w, call.Candidate)
			if err != nil {
				return artifactBudgetBroken(w, fmt.Errorf("the snapshot this write replaces cannot be read: %w", err))
			}
			added, old := artifactBudgetNewRows(stamped, artifactBudgetDispatchRows(doc, nil), had)
			unsettled = append(unsettled, added...)
			warns = append(warns, artifactBudgetSkipLines(old)...)
		}
	}
	for _, l := range append(warns, unsettled...) {
		fmt.Fprintln(w.Stderr, l)
	}
	res := base.Result{Values: map[string]string{artifactBudgetUnjudgedKey: strconv.Itoa(len(t.Unsettled) + len(t.Skipped))}}
	if len(bad) == 0 {
		if len(unsettled) > 0 {
			fmt.Fprintln(w.Stderr, "ERROR: "+artifactBudgetUnsettledLine)
			res.Exit = 2
		}
		return res
	}
	fmt.Fprintf(w.Stderr, "FAIL: this write to %s carries a stamp the snapshot must not hold:\n%s\n%s", rel, strings.Join(bad, "\n"), artifactBudgetStampsRemedy)
	res.Exit = 1
	return res
}

// artifactBudgetBeside is what to put before a name to reach the directory of path, as the caller wrote it: with a
// link and `..` in it, cleaned text would name another one.
func artifactBudgetBeside(path string) string { return path[:strings.LastIndexByte(path, '/')+1] }

// artifactBudgetTimed is what the dispatch times of a snapshot's in-flight rows came to.
type artifactBudgetTimed struct {
	NoLedger        bool // no row in flight holds a stamp, and there is no ledger or an empty one
	Unread          int  // ledger lines that gave no dispatch
	Backdated, Late []string
	Unsettled       []string // a line for each row whose dispatch time is not known, for something damaged
	Skipped         []artifactBudgetSkipped
	Damaged         []string // a line for each row that passed by the time in a damaged transcript
	Notes           []string // what the resolver said beside its answers, each once
}

// artifactBudgetSkipped is a row whose dispatch time nothing there tells, and the line that says so.
type artifactBudgetSkipped struct {
	Row  artifactBudgetDispatchRow
	Line string
}

// artifactBudgetHadRows lists the in-flight rows of the snapshot a candidate is to replace, which stands beside it
// until the write is done. There are none when there is no snapshot, and none when the candidate is the snapshot
// itself: the write is then done, and nothing says what stood there before.
func artifactBudgetHadRows(w base.World, candidate string) ([]artifactBudgetDispatchRow, error) {
	path := artifactBudgetBeside(candidate) + record.SnapshotName
	switch same, err := w.FS.SameFile(candidate, path); {
	case base.NothingThere(err) || err == nil && same:
		return nil, nil
	case err != nil:
		return nil, err
	}
	data, err := artifactBudgetReadText(w, path)
	if err != nil {
		return nil, err
	}
	return artifactBudgetDispatchRows(record.SnapshotParse(data), nil), nil
}

// artifactBudgetTimes compares the in-flight rows of a snapshot with the ledger beside it. A table with no row in
// flight asks nothing and reads nothing. Where none of its rows holds a stamp, it says when there is no ledger.
func artifactBudgetTimes(w base.World, d record.SnapshotDoc, rel, dir string, keep map[int]bool) (t artifactBudgetTimed) {
	rows := artifactBudgetDispatchRows(d, keep)
	path := dir + filepath.Base(record.SpawnLedgerPath(w))
	if !slices.ContainsFunc(rows, func(r artifactBudgetDispatchRow) bool { return r.Stamp != "" }) {
		st, err := w.FS.Stat(path)
		t.NoLedger = base.NothingThere(err) || err == nil && st.Size == 0
	}
	if len(rows) == 0 {
		return t
	}
	data, err := artifactBudgetRead(w, path)
	if err != nil || len(data) == 0 {
		absent := err == nil || base.NothingThere(err)
		why := "the spawn ledger " + base.ShownName(path) + " is empty"
		if absent && err != nil {
			why = "there is no spawn ledger at " + base.ShownName(path)
		} else if err != nil {
			why = "the spawn ledger cannot be read: " + err.Error()
		}
		for _, r := range rows {
			if line := artifactBudgetUnsettled(r, rel, why); absent || r.Stamp == "" {
				t.Skipped = append(t.Skipped, artifactBudgetSkipped{r, line})
			} else {
				t.Unsettled = append(t.Unsettled, line)
			}
		}
		return t
	}
	var ledger []artifactBudgetDispatched
	ledger, t.Unread = artifactBudgetLedger(data)
	common := new(string)                     // git names it once for all the ids: nothing here changes the repository
	var unmatched []artifactBudgetDispatchRow // the rows whose cell no record matched: only they can be back-dated
	for _, r := range rows {
		var answers []round.WaitDispatch
		for _, id := range artifactBudgetCandidates(r.Agent) {
			a := round.WaitDispatchTimeAgain(w, id, path, common)
			if a.Note != "" && !slices.Contains(t.Notes, a.Note) {
				t.Notes = append(t.Notes, a.Note)
			}
			answers = append(answers, a)
		}
		verdict, line := artifactBudgetLateRow(r, answers, t.Unread, rel)
		if verdict != artifactBudgetHonest && verdict != artifactBudgetIsDamaged {
			unmatched = append(unmatched, r)
		}
		switch verdict {
		case artifactBudgetIsLate:
			t.Late = append(t.Late, line)
		case artifactBudgetIsUnsettled:
			t.Unsettled = append(t.Unsettled, line)
		case artifactBudgetIsDamaged:
			t.Damaged = append(t.Damaged, line)
		case artifactBudgetIsSkipped:
			t.Skipped = append(t.Skipped, artifactBudgetSkipped{r, line})
		}
	}
	t.Backdated = artifactBudgetBackdated(unmatched, ledger, round.MergeBackdateTolerance, rel)
	return t
}

// artifactBudgetSweep measures every living artifact there is and judges each snapshot.
func artifactBudgetSweep(w base.World, call artifactBudgetCall, set artifactBudgetSettings) base.Result {
	files, err := artifactBudgetWalk(w)
	if err != nil {
		return artifactBudgetBroken(w, err)
	}
	found := artifactBudgetFound{Root: w.Root}
	if call.Only == "" || artifactBudgetIsPooled(call.Only) {
		if err := artifactBudgetPool(w, call, set, files, &found); err != nil {
			return artifactBudgetBroken(w, err)
		}
	}
	for _, row := range artifactBudgetTable() {
		if call.Only != "" && call.Only != row.Name {
			continue
		}
		budget, err := artifactBudgetOf(w.Env, row.Name)
		if err != nil {
			return artifactBudgetBroken(w, err)
		}
		rels, err := artifactBudgetNamed(w, files, row.Name)
		if err != nil {
			return artifactBudgetBroken(w, err)
		}
		for _, rel := range rels {
			m := artifactBudgetMeasured{Rel: rel, Name: row.Name, Budget: budget, Remedy: row.Remedy}
			if row.Name == record.SnapshotName {
				err = artifactBudgetJudge(w, set, &m)
			} else {
				var data []byte
				data, err = artifactBudgetRead(w, w.Root+"/"+rel)
				m.Tokens = int64(len(data)) / set.BPT
			}
			if err != nil {
				return artifactBudgetBroken(w, err)
			}
			found.Measured = append(found.Measured, m)
		}
	}
	if call.Only == "" {
		if err := artifactBudgetUngoverned(w, set, files, &found); err != nil {
			return artifactBudgetBroken(w, err)
		}
	}
	rep := artifactBudgetReport(call, set, found)
	for _, l := range rep.Lines {
		out := w.Stdout
		if l.Err {
			out = w.Stderr
		}
		fmt.Fprintln(out, l.Text)
	}
	return rep.Result
}

// artifactBudgetJudge reads one snapshot: its size, its shape, its stamps.
func artifactBudgetJudge(w base.World, set artifactBudgetSettings, m *artifactBudgetMeasured) error {
	path := w.Root + "/" + m.Rel
	data, err := artifactBudgetReadText(w, path)
	if err != nil {
		return err
	}
	m.Tokens = int64(len(data)) / set.BPT
	doc := record.SnapshotParse(data)
	snap := artifactBudgetReadSnapshot(doc, base.ShownName(m.Rel), set, w.Now().Unix())
	t := artifactBudgetTimes(w, doc, base.ShownName(m.Rel), artifactBudgetBeside(path), nil)
	snap.Backdated, snap.Late, snap.Unsettled, snap.Skipped = t.Backdated, t.Late, t.Unsettled, t.Skipped
	snap.Unjudged = artifactBudgetUnjudged(t, base.ShownName(m.Rel), base.ShownName(artifactBudgetBeside(path)+filepath.Base(record.SpawnLedgerPath(w))))
	m.Snapshot = &snap
	return nil
}

// artifactBudgetFile is a file under one of the two trees the sweep looks in, its path from the root.
type artifactBudgetFile struct {
	Rel  string
	Link bool
}

// artifactBudgetWalk lists the files under the state directory and docs, in name order. A tree that is not there
// holds none; a directory that cannot be listed is an error, because an artifact in it would go unmeasured. A
// link to a directory is not entered.
func artifactBudgetWalk(w base.World) ([]artifactBudgetFile, error) {
	var out []artifactBudgetFile
	var walk func(rel string) error
	walk = func(rel string) error {
		names, err := w.FS.ReadDir(w.Root + "/" + rel)
		if base.NothingThere(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("a directory of artifacts cannot be listed: %w", err)
		}
		for _, n := range names {
			at := rel + "/" + n
			st, err := w.FS.Lstat(w.Root + "/" + at)
			switch {
			case base.NothingThere(err): // gone since it was listed
			case err != nil:
				return err
			case st.IsDir && !artifactBudgetApart(n):
				if err := walk(at); err != nil {
					return err
				}
			case st.IsLink || st.IsRegular:
				out = append(out, artifactBudgetFile{Rel: at, Link: st.IsLink})
			}
		}
		return nil
	}
	for _, top := range []string{record.OutputName, "docs"} {
		st, err := w.FS.Stat(w.Root + "/" + top)
		if base.NothingThere(err) || err == nil && !st.IsDir {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := walk(top); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// artifactBudgetNamed is the live artifacts of one name, archives left out. A link counts for the file it leads
// to, unless that file is listed already. The project's own snapshot counts under whatever letter case the disk
// holds its name in, because its readers open it by path.
func artifactBudgetNamed(w base.World, files []artifactBudgetFile, name string) ([]string, error) {
	var out []string
	known := func(rel string) (bool, error) {
		for _, have := range out {
			same, err := w.FS.SameFile(w.Root+"/"+have, w.Root+"/"+rel)
			if err != nil || same {
				return same, err
			}
		}
		return false, nil
	}
	add := func(rel string) error {
		st, err := w.FS.Stat(w.Root + "/" + rel)
		if base.NothingThere(err) || err == nil && !st.IsRegular {
			return nil
		}
		if err != nil {
			return err
		}
		have, err := known(rel)
		if err == nil && !have {
			out = append(out, rel)
		}
		return err
	}
	var links []string
	for _, f := range files {
		if artifactBudgetBase(f.Rel) != name || artifactBudgetArchived(f.Rel) {
			continue
		}
		if f.Link {
			links = append(links, f.Rel)
		} else {
			out = append(out, f.Rel)
		}
	}
	if name == record.SnapshotName {
		links = append(links, record.OutputName+"/"+name)
	}
	for _, rel := range links {
		if err := add(rel); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// artifactBudgetPool sums the artifacts the analyst reads whole.
func artifactBudgetPool(w base.World, call artifactBudgetCall, set artifactBudgetSettings, files []artifactBudgetFile, found *artifactBudgetFound) error {
	p := &artifactBudgetPooledSum{}
	var err error
	if p.Window, p.Source, err = artifactBudgetWindow(w); err != nil {
		return err
	}
	if p.Share, err = artifactBudgetNumber(artifactBudgetEnvShare, w.Env(artifactBudgetEnvShare), 33, 1); err != nil {
		return err
	}
	if p.Pool = p.Window * p.Share / 100; p.Pool < 1 {
		return fmt.Errorf("%d%% of a window of %d tokens leaves no pool to measure against", p.Share, p.Window)
	}
	count := func(rel string) error {
		data, err := artifactBudgetRead(w, w.Root+"/"+rel)
		if err != nil {
			return err
		}
		p.Files = append(p.Files, artifactBudgetMeasured{Rel: rel, Tokens: int64(len(data)) / set.BPT})
		return nil
	}
	for _, name := range artifactBudgetPooled() {
		rels, err := artifactBudgetNamed(w, files, name)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			if !artifactBudgetInSlot(rel) {
				if err := count(rel); err != nil {
					return err
				}
			}
		}
	}
	sprint, sprintErr := record.SprintNext(w, w.Root)
	if sprintErr == nil {
		rel := record.OutputName + "/planning-artifacts/s" + strconv.Itoa(sprint) + "/" + artifactBudgetSlotted
		switch st, err := w.FS.Stat(w.Root + "/" + rel); {
		case base.NothingThere(err):
		case err != nil:
			return err
		case st.IsRegular:
			if err := count(rel); err != nil {
				return err
			}
		}
	} else {
		// With no such file in any sprint's directory the number changes nothing.
		for _, f := range files {
			if artifactBudgetBase(f.Rel) == artifactBudgetSlotted && artifactBudgetInSlot(f.Rel) {
				return fmt.Errorf("the live sprint cannot be resolved, so its %s cannot be told from a past sprint's: %w", artifactBudgetSlotted, sprintErr)
			}
		}
		p.Note = "live sprint unresolved -- " + artifactBudgetSlotted + " not pooled"
	}
	found.Pool = p
	if p.total() > artifactBudgetCeiling(p.Pool, set.Grace) && call.WarnOnly && call.hard(artifactBudgetPoolToken) {
		for _, f := range p.Files {
			if artifactBudgetBase(f.Rel) != artifactBudgetBacklogName || p.Recorded != "" {
				continue
			}
			// Read as text: what stands behind a zero byte is no part of its line to every reader.
			data, err := artifactBudgetReadText(w, w.Root+"/"+f.Rel)
			if err != nil {
				return fmt.Errorf("the backlog that may record the breach cannot be read: %w", err)
			}
			p.Recorded = artifactBudgetPoolItem(record.CloseBacklogParse(data).Entries)
		}
	}
	return nil
}

// artifactBudgetWindow is the context window of the analyst and what says so.
func artifactBudgetWindow(w base.World) (window int64, source string, err error) {
	if raw := w.Env(artifactBudgetEnvWindow); raw != "" {
		window, err = artifactBudgetNumber(artifactBudgetEnvWindow, raw, 0, 1)
		return window, artifactBudgetEnvWindow, err
	}
	project := filepath.Join(w.Root, ".claude", "settings.json")
	local := filepath.Join(w.Root, ".claude", "settings.local.json")
	// The window's own reader takes a file it cannot read for one that sets nothing.
	if _, err := w.FS.ReadFile(local); err != nil && !base.NothingThere(err) {
		return 0, "", err
	}
	// An analyst no setting names gets the window of a model nothing is known of, the smaller of the two sizes.
	unknown, _ := record.WindowAliasDefault("")
	const from = ".claude/settings.json "
	data, err := w.FS.ReadFile(project)
	if base.NothingThere(err) {
		return unknown, from + "no .claude/settings.json", nil
	}
	if err != nil {
		return 0, "", err
	}
	model, why := artifactBudgetAnalyst(data)
	if why != "" {
		return unknown, from + why, nil
	}
	a := record.WindowModelWindow(w, model, local, project)
	return a.Window, from + "aiDlcRoles.analyst -> " + artifactBudgetOneLine(model) + ", " + a.Source, nil
}

// artifactBudgetUngoverned lists the large artifacts the step files name and no budget covers.
func artifactBudgetUngoverned(w base.World, set artifactBudgetSettings, files []artifactBudgetFile, found *artifactBudgetFound) error {
	floor, err := artifactBudgetNumber(artifactBudgetEnvFloor, w.Env(artifactBudgetEnvFloor), 2000, 0)
	if err != nil {
		return err
	}
	found.Floor = floor
	dir, ok := record.OursPath(w, "core/skills/ai-dlc/steps")
	if !ok {
		return nil
	}
	names, err := w.FS.ReadDir(dir)
	if base.NothingThere(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("the step files cannot be listed: %w", err)
	}
	var steps []string
	for _, n := range names {
		if !strings.HasSuffix(n, ".md") || strings.HasPrefix(n, ".") {
			continue
		}
		data, err := artifactBudgetRead(w, filepath.Join(dir, n))
		if err != nil {
			return fmt.Errorf("a step file cannot be read: %w", err)
		}
		steps = append(steps, string(data))
	}
	for _, name := range artifactBudgetReadPath(steps) {
		rels, err := artifactBudgetNamed(w, files, name)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			st, err := w.FS.Stat(w.Root + "/" + rel)
			if err != nil {
				return err
			}
			if t := st.Size / set.BPT; t >= floor {
				found.Ungoverned = append(found.Ungoverned, artifactBudgetMeasured{Rel: rel, Tokens: t})
			}
		}
	}
	return nil
}
