package gate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// Arms is the verb: it runs a gate's first half and prints every row. Exit 0 when no row failed: the nonce is
// minted and the gate is open. Exit 1 when one did, 2 when the gate could not be run.
func Arms(w base.World, args []string) base.Result {
	ask, root, refused := armsFlags(args)
	if refused != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", ArmsVerb, refused)
		return base.Usage(w, ArmsVerb)
	}
	at, err := namedRoot(w, root)
	if err != nil {
		return base.Refuse(w, "%s: %v", ArmsVerb, err)
	}
	if _, err := inOwnRepo(at, at.Root); err != nil { // before any rule asks git about the project
		return base.Refuse(w, "%s: %v", ArmsVerb, err)
	}
	o := armsGate(at, ask)
	if o.Exit == 2 {
		return base.Refuse(w, "%s: %s", ArmsVerb, o.Why)
	}
	for _, l := range armsLines(ask.Gate, o, Command(ArmsVerb)) {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Exit: o.Exit, Values: map[string]string{"nonce": o.Nonce, "worklist": o.Worklist, "lead_rows": strings.Join(o.LeadRows, " ")}}
}

// armsGate runs a gate's first half in w, whose Root and Cwd are the project's root (atRoot). It prints
// nothing.
func armsGate(w base.World, ask armsAsk) armsOutcome {
	g, ok := Table(ask.Gate)
	if !ok {
		return armsOutcome{Exit: 2, Why: fmt.Sprintf("--gate %q is not a gate", ask.Gate)}
	}
	return armsWith(w, ask, g, ruleFuncs)
}

// armsRun is one run of a gate's first half.
type armsRun struct {
	w       base.World
	ask     armsAsk
	gate    GateRows
	rules   map[string]ruleFunc
	stories []string // absolute
	values  rowValues
	plan    record.GateslicePlanResult
	exts    []armsExt
	reused  []record.GatesliceExtCheck // the project's checks that have the number of a core row, and no row
	calls   map[string][][]string      // the argument lists of each row that runs
	early   map[string]answer          // the rows whose answer is known before anything runs
	stage   string                     // where the rows' output is kept, from the root
	preDone bool
	pre     *answer // the answer of a row that skips before spec adoption; nil when the sprint is past it
	// Of a run with repaired checks: what check 2t said with their expired suppressions set aside.
	suppressions ruleRun
	aside        []checks.SuppressAside
}

// armsWith is armsGate on a gate and a set of rules of the caller's.
func armsWith(w base.World, ask armsAsk, g GateRows, known map[string]ruleFunc) armsOutcome {
	now := w.Now().UTC()
	w = base.GitWorld(w) // the caller's GIT_DIR is judged by now, and a row names the directory it asks about
	r := &armsRun{w: w, ask: ask, gate: g, rules: known, calls: map[string][][]string{}, early: map[string]answer{},
		stage: outDir + "/" + armsRunDir + "/" + now.Format("20060102T150405") + "-" + strconv.Itoa(w.Pid)}
	if err := r.ready(); err != nil {
		return armsOutcome{Exit: 2, Why: err.Error()}
	}
	rows, err := r.runAll()
	if err != nil {
		return armsOutcome{Exit: 2, Why: err.Error()}
	}
	if armsCount(rows, resFail) > 0 {
		return armsOutcome{Exit: 1, Rows: rows, Reused: r.reused, Notes: armsRepairedNotes(r.aside, r.stories, w.Root)}
	}
	o, err := r.open(now, rows)
	if err != nil {
		return armsOutcome{Exit: 2, Why: err.Error()}
	}
	o.Notes = armsRepairedNotes(r.aside, r.stories, w.Root)
	return o
}

const armsRunDir = "gate-run"

// ready asks everything that can stop the gate before a row runs, and writes nothing.
func (r *armsRun) ready() (err error) {
	if why := armsRefusal(r.ask); why != "" {
		return errors.New(why)
	}
	if why := armsRepairedWrong(r.gate, r.ask.Repaired, r.ask.ByTransition); why != "" {
		return errors.New(why + "; nothing was written")
	}
	if err := armsLive(r.w, r.gate.ID); err != nil {
		return err
	}
	for _, row := range r.gate.Rows {
		if row.Kind == KindScript && !row.atClose() && r.rules[row.Rule] == nil {
			return fmt.Errorf("row %s names a rule that is not there: %s", row.ID, row.Rule)
		}
	}
	if r.plan, err = record.GateslicePlan(r.w, record.GatesliceRequest{Type: r.gate.Type, Root: r.w.Root}); err != nil {
		return err
	}
	if err := r.expected(); err != nil {
		return err
	}
	var refused string
	if r.exts, r.reused, refused = armsExtensions(r.gate, r.plan.ExtensionChecks); refused != "" {
		return errors.New(refused)
	}
	if r.stories, err = armsStories(r.w, r.ask); err != nil {
		return err
	}
	r.values = armsValues(r.ask, r.w.Root, r.stories)
	if err := r.fill(); err != nil {
		return err
	}
	return r.setAside()
}

// armsLive refuses to open a gate over another that is open. The same gate is opened again.
func armsLive(w base.World, gate string) error {
	open, err := record.CheckpointOpenNonce(w)
	if err != nil {
		return err
	}
	if open.Nonce == "" {
		return nil
	}
	live, err := record.AdjudRunRead(w, open.Nonce)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	abandon := Command(record.CheckpointCloseVerb, "--nonce", ShellWord(open.Nonce))
	if err != nil {
		return fmt.Errorf("nonce %s is open and which gate it is of cannot be read, so nothing was written: %v. If it is abandoned: %s, or, when that refuses the nonce, delete the file %s", open.Nonce, err, abandon,
			ShellWord(record.CheckpointDir(w)+"/OPEN"))
	}
	if live.Gate == gate {
		return nil
	}
	return fmt.Errorf("nonce %s of gate %s is open; %s --gate %s would overwrite it, so nothing was written. Finish it first: %s ..., "+
		"or, if it is abandoned, SKILL.md Rule 32 touchpoint G2 then %s", open.Nonce, live.Gate, ArmsVerb, gate,
		Command(CloseVerb, "--gate", ShellWord(live.Gate), "--nonce", ShellWord(open.Nonce), "--sprint", live.Sprint, "--step", ShellWord(live.Step)), abandon)
}

// expected holds the gate's judgment rows to the set the adjudication rule itself names.
func (r *armsRun) expected() error {
	run := runRule(r.w, checks.AdjudExpected, []string{r.gate.Type})
	ids, ok := run.Result.Values["checks"]
	if run.Panic != "" || run.Result.Exit != 0 || !ok {
		_, text := run.says()
		return fmt.Errorf("the checks an adjudicator judges at %s cannot be told: %s%s", r.gate.Type, run.Panic, text)
	}
	if bad := armsDisagrees(r.gate, linesOf(ids)); len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("the judgment rows of %s disagree with the checks an adjudicator judges at %s: %s", r.gate.ID, r.gate.Type, strings.Join(bad, ","))
	}
	return nil
}

// armsStories is the stories the gate is about, absolute: those named, else every one of the sprint.
func armsStories(w base.World, ask armsAsk) (out []string, err error) {
	for _, s := range ask.Stories {
		if !strings.HasPrefix(s, "/") {
			s = w.Root + "/" + s
		}
		out = append(out, s)
	}
	if len(out) > 0 {
		return out, nil
	}
	n, err := strconv.Atoi(ask.Sprint)
	if err != nil {
		return nil, fmt.Errorf("sprint %s is not a sprint number: %w", ask.Sprint, err)
	}
	if strconv.Itoa(n) != ask.Sprint {
		return nil, fmt.Errorf("sprint %s is not a number as its directories are named: write it without zeros in front", ask.Sprint)
	}
	rel, err := record.SprintStoriesDir(w, n)
	if err != nil {
		return nil, fmt.Errorf("where the stories of sprint %s are cannot be told: %w", ask.Sprint, err)
	}
	dir := w.Root + "/" + rel
	names, err := w.FS.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("the stories of sprint %s cannot be listed: %w", ask.Sprint, err)
	}
	for _, n := range names {
		if strings.HasSuffix(n, ".md") && n[0] != '.' {
			if st, err := w.FS.Stat(dir + "/" + n); err == nil && !st.IsDir && !st.IsRegular {
				return nil, fmt.Errorf("the story %s cannot be read: it is no plain file", base.ShownName(dir+"/"+n))
			}
			out = append(out, dir+"/"+n)
		}
	}
	return out, nil
}

// setAside has check 2t judge the project with the expired suppressions of the repaired checks set aside, before
// any row runs: a check that is named and has none stops the gate with nothing written.
func (r *armsRun) setAside() error {
	// Gate 3 has no row 2t: the transition set them aside before it asked for the gate.
	if len(r.ask.Repaired) == 0 || r.gate.ID == GateImplementation3 {
		return nil
	}
	r.suppressions = runRule(r.w, func(w base.World, args []string) (res base.Result) {
		res, r.aside = checks.SuppressRepaired(w, args, r.ask.Repaired)
		return res
	}, r.calls[checkSuppressions][0])
	if run := r.suppressions; run.Panic != "" || run.Result.Exit == 2 {
		_, said := run.says()
		return fmt.Errorf("check %s could not run, so whether a suppression has expired is not known and nothing was written: %s", checkSuppressions, clip(oneLine(run.Panic+" "+said), 300))
	}
	if none := armsNoExpiry(r.ask.Repaired, r.aside); none != nil {
		_, said := r.suppressions.says()
		return fmt.Errorf("%s %s: no expired suppression of it is found, so there is nothing to set aside and nothing was written; run the gate without the flag for it (check %s: %s)",
			armsRepairedFlag, strings.Join(none, " "), checkSuppressions, clip(oneLine(said), 200))
	}
	return nil
}

// runRepaired is row 2t of a gate with repaired checks. It never passes here: it fails on any other finding, and
// else waits for close, where the checks have been judged.
func (r *armsRun) runRepaired(row Row) (answer, error) {
	run, err := keepRun(r.w, r.suppressions, r.stage+"/"+armsFile(row.ID, 0, 1))
	if err != nil {
		return answer{}, err
	}
	if a := judgeRun(run, row.Skips); a.Result != resPass {
		return a, nil
	}
	return pending("runs at close"), nil
}

// fill makes every row's argument lists before any row runs. A value that cannot be filled stops the gate for a
// row of ours, and fails its own row for a project's.
func (r *armsRun) fill() error {
	for _, row := range r.gate.Rows {
		if row.Kind != KindScript || row.atClose() || r.preAdoption(row) {
			continue
		}
		if why := r.fillRow(row); why != "" {
			return fmt.Errorf("row %s: %s", row.ID, why)
		}
	}
	for _, e := range r.exts {
		if e.Fail != nil {
			r.early[e.Row.ID] = *e.Fail
			continue
		}
		if e.Row.Kind != KindScript || r.preAdoption(e.Row) {
			continue
		}
		if why := r.fillRow(e.Row); why != "" {
			r.early[e.Row.ID] = answer{Result: resFail, Examined: "-", Evidence: fmt.Sprintf("%s:%d", base.ShownName(e.Entry), e.Line),
				Message: clip(oneLine("GATE_ARM arm refused: "+why), 300)}
		}
	}
	return nil
}

func (r *armsRun) fillRow(row Row) (refused string) {
	calls, none, refused := armsCalls(row.Args, r.values, r.stories, r.ask.Series)
	if refused != "" {
		return refused
	}
	if none {
		r.early[row.ID] = armsNoStories(row.Skips)
		return ""
	}
	for _, words := range calls {
		for i, word := range words {
			if strings.Contains(word, "*") {
				if words[i], refused = armsFirstDir(r.w, word); refused != "" {
					return refused
				}
			}
		}
	}
	r.calls[row.ID] = calls
	return ""
}

// armsFirstDir is the first directory under the root, in name order, that a pattern names. A name that opens with a
// dot is taken only where the pattern has that dot. A set in brackets and a backslash are refused: programs differ on what they match.
func armsFirstDir(w base.World, pattern string) (dir, refused string) {
	if strings.ContainsAny(pattern, `[\`) {
		return "", base.ShownName(pattern) + " holds a bracket or a backslash beside its *: name the directory with * and ? alone"
	}
	hits, err := w.FS.Glob(pattern)
	if err != nil {
		return "", fmt.Sprintf("%s cannot be looked for: %v", base.ShownName(pattern), err)
	}
	for _, h := range hits {
		if armsHidden(pattern, h) {
			continue
		}
		st, err := w.FS.Stat(h)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Sprintf("%s cannot be read: %v", base.ShownName(h), err)
		}
		if err == nil && st.IsDir {
			return armsRoot(h, w.Root), ""
		}
	}
	return "", base.ShownName(pattern) + " matches no directory under the root"
}

// preAdoption says whether a row is skipped because the sprint is from before spec adoption, which the spec
// adoption rule says once for the whole gate. That rule's own row always runs, and so does a project's check whose script has that rule's old name. Only that skip skips a row; any other answer runs the row.
func (r *armsRun) preAdoption(row Row) bool {
	rule := r.rules[ruleSpecAdoption]
	named := row.Rule == "" && len(row.Args) > 0 && strings.HasPrefix(row.Args[0], adoptScript)
	if named || row.Rule == ruleSpecAdoption || !contains(row.Skips, skipPreAdoption) || rule == nil {
		return false
	}
	if !r.preDone {
		r.preDone = true
		if run := runRule(r.w, rule, []string{r.ask.Sprint}); run.Panic == "" && run.Result.Exit == 0 && run.Result.Status == resSkip && run.Result.Reason == skipPreAdoption {
			_, text := run.says()
			r.pre = &answer{Result: resSkip, Examined: "-", Evidence: "reason=" + skipPreAdoption, Message: clip(oneLine(text), 140)}
		}
	}
	if r.pre != nil {
		r.early[row.ID] = *r.pre
	}
	return r.pre != nil
}

// runAll runs every row in order. An error is only this gate's own: a row's output could not be kept.
func (r *armsRun) runAll() (rows []armsRow, err error) {
	if err := r.w.FS.Mkdir(r.w.Root+"/"+r.stage, 0o755); err != nil {
		return nil, err
	}
	shared := map[string]answer{}
	for _, row := range r.gate.Rows {
		a, known := r.early[row.ID]
		switch {
		case known:
		case row.Kind == KindJudgment:
			a = pending("adjudicator")
		case row.Kind == KindLead:
			a = pending("lead")
		case row.Kind == KindMulti:
			if a, known = shared[row.ID]; !known {
				a = answer{Result: resFail, Examined: "-", Evidence: "-", Message: "no-verdict"}
			}
		case row.ID == checkSuppressions && len(r.ask.Repaired) > 0:
			if a, err = r.runRepaired(row); err != nil {
				return nil, err
			}
		case row.atClose():
			a = pending("runs at close")
		default:
			if a, err = r.runOurs(row, shared); err != nil {
				return nil, err
			}
		}
		rows = append(rows, armsRow{ID: row.ID, Kind: row.Kind, answer: a})
	}
	home := ""
	for _, e := range r.exts {
		a, known := r.early[e.Row.ID]
		if !known && e.Row.Kind == KindLead {
			a = pending("lead (extension " + e.Entry + ")")
		} else if !known {
			if home == "" {
				if home, err = armsHomeOf(r.w); err != nil {
					return nil, err
				}
			}
			if a, err = r.runTheirs(e, home); err != nil {
				return nil, err
			}
		}
		rows = append(rows, armsRow{ID: e.Row.ID, Kind: e.Row.Kind, answer: a})
	}
	return rows, nil
}

// runOurs runs a row's rule, once for each of its argument lists. The rows that share its rule get their
// answers in shared.
func (r *armsRun) runOurs(row Row, shared map[string]answer) (answer, error) {
	ids, skips := []string{row.ID}, map[string][]string{row.ID: row.Skips}
	for _, x := range r.gate.Rows {
		if x.Kind == KindMulti && x.From == row.ID {
			ids, skips[x.ID] = append(ids, x.ID), x.Skips
		}
	}
	var as []answer
	for k, words := range r.calls[row.ID] {
		run, err := keepRun(r.w, runRule(r.w, r.rules[row.Rule], words), r.stage+"/"+armsFile(row.ID, k, len(r.calls[row.ID])))
		if err != nil {
			return answer{}, err
		}
		if len(ids) > 1 {
			for id, a := range armsShared(run, ids, skips) {
				shared[id] = a
			}
			return shared[row.ID], nil
		}
		as = append(as, judgeRun(run, row.Skips))
	}
	return foldRuns(as, asksFor(row.Args, "STORY")), nil
}

// armsHomeOf reads where the project keeps its own arms, from the first manifest that says so.
func armsHomeOf(w base.World) (string, error) {
	for _, l := range []base.Layout{base.Installed, base.Distribution} {
		p, ok := base.InLayout(l, "core/skills/ai-dlc/core-manifest.md")
		if !ok {
			continue
		}
		data, err := w.FS.ReadFile(w.Root + "/" + p)
		if err == nil && !utf8.Valid(data) {
			return "", fmt.Errorf("where the project keeps its own arms cannot be read: %s is not UTF-8 text", p)
		}
		if err == nil {
			if home, said := armsHome(string(data)); said {
				return home, nil
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("where the project keeps its own arms cannot be read: %w", err)
		}
	}
	return armsDefaultHome, nil
}

// armsLimit is how long a gate waits for one command, a project's own check or one that a rule starts.
// It is the limit the owed reader gives each recorded command, which then ends at the same time here and there.
const armsLimit = derive.OwedCommandWait

// adoptScript is how the name of the script opens that answers whether a sprint is from before spec adoption.
const adoptScript = "validate-spec-adoption" + ".sh"

// runTheirs starts a project's own arm, once for each of its argument lists. Whatever goes wrong with it is
// this one row's FAIL. Its output is read until everything that holds it has closed it: a FAIL line of a
// child it left running counts.
func (r *armsRun) runTheirs(e armsExt, home string) (answer, error) {
	fail := func(why string) answer {
		return answer{Result: resFail, Examined: "-", Evidence: fmt.Sprintf("%s:%d", base.ShownName(e.Entry), e.Line), Message: clip(oneLine(why), 300)}
	}
	script := home + "/" + e.Row.Args[0]
	path := script
	if !strings.HasPrefix(path, "/") {
		path = r.w.Root + "/" + path
	}
	info, err := r.w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail("GATE_ARM script " + e.Row.Args[0] + " is not in the consumer machinery home at " + home), nil
	}
	if err != nil {
		return fail(fmt.Sprintf("GATE_ARM script %s cannot be read: %v", base.ShownName(script), err)), nil
	}
	calls := r.calls[e.Row.ID]
	var as []answer
	for k, words := range calls {
		argv, refused := armsStarts(path, info, words[1:])
		if refused != "" {
			return fail("GATE_ARM script " + script + " " + refused), nil
		}
		// The row is about the project's own repository, also where a transition took the GIT_DIR of a story's worktree.
		var said bytes.Buffer // both streams, in the order written
		out := r.w.Run(base.Cmd{Dir: r.w.Root, Argv: argv, Env: []string{"AI_DLC_PROJECT_ROOT=" + r.w.Root}, Unset: base.GitVars(),
			// A signal the arm's group gets ends this gate too, INT also when the arm ignores it.
			Stdout: &said, Stderr: &said, Timeout: armsLimit, ToOutputEnd: true, Group: base.GroupSharedINT})
		run := ruleRun{Result: base.Result{Exit: out.Exit}, Lines: linesOf(said.String())}
		stopped := ""
		if errors.Is(out.Err, base.ErrTimeout) {
			stopped = fmt.Sprintf("it, or a child that held its output open, did not end in %d s", int(armsLimit/time.Second))
		} else if out.Err != nil {
			stopped = "it did not run: " + out.Err.Error()
		}
		if run, err = keepRun(r.w, run, r.stage+"/"+armsFile(e.Row.ID, k, len(calls))); err != nil {
			return answer{}, err
		}
		as = append(as, armsNative(e.Row.ID, run, stopped, e.Row.Skips))
	}
	return armsFoldNative(as), nil
}

// open mints the nonce and writes what a gate with no failed row leaves: the worklist, the ledger rows and the
// run record, and last the marker that says the gate is live. It asks again, for the rows took their time, whether
// another gate has opened, and it writes nothing at a nonce that has a gate already: another run of the same second.
// When a write fails, what was written is taken away and the marker is what it was.
func (r *armsRun) open(now time.Time, rows []armsRow) (o armsOutcome, err error) {
	o = armsOutcome{Rows: rows, Reused: r.reused, Nonce: r.gate.Type + "-" + now.Format("20060102T150405Z")}
	rec := record.GateRun{AdjudRun: record.AdjudRun{Gate: r.gate.ID, GateType: r.gate.Type, Sprint: r.ask.Sprint, Step: r.ask.Step,
		Nonce: o.Nonce, TS: now.Format("2006-01-02T15:04:05Z"), Stories: r.stories}, Repaired: r.ask.Repaired, Story: r.ask.Story}
	for _, e := range r.exts {
		rec.Ext = append(rec.Ext, record.GateRunExt{ID: e.Row.ID, Entry: e.Entry})
	}
	for _, row := range rows {
		rec.Rows = append(rec.Rows, record.GateRunRow{ID: row.ID, Kind: row.Kind, Result: row.Result, Examined: row.Examined, Evidence: row.Evidence, Message: row.Message})
		if row.Kind == KindJudgment {
			rec.Judgment = append(rec.Judgment, row.ID)
		}
	}
	o.LeadRows = closeOwedRows(rec.Rows, rec.Ext)

	if err := armsUnused(r.w, o.Nonce); err != nil {
		return o, err
	}
	written := []string{record.CheckpointLedgerPath(r.w, o.Nonce)}
	defer func() {
		if err == nil {
			return
		}
		for _, p := range written {
			if rerr := r.w.FS.Remove(p); rerr != nil {
				err = fmt.Errorf("%w; and %s stays: %v", err, base.ShownName(p), rerr)
			}
		}
	}()
	if list := armsWorklist(rows, r.plan); len(list) > 0 {
		if o.Worklist, err = record.LookWorklistWrite(r.w, o.Nonce, list); err != nil {
			return o, err
		}
		written = append(written, o.Worklist)
	}
	for _, row := range armsLedger(rows) {
		if _, _, err = record.CheckpointRecord(r.w, o.Nonce, row.ID, row.Verdict, row.Note); err != nil {
			return o, fmt.Errorf("the ledger row of check %s: %w", row.ID, err)
		}
	}
	path, err := record.GateRunWrite(r.w, rec)
	if err != nil {
		return o, err
	}
	written = append(written, path)
	if err = armsLive(r.w, r.gate.ID); err != nil {
		return o, err
	}
	return o, armsMark(r.w, o.Nonce)
}

// armsUnused refuses a nonce that a ledger or a run record stands at.
func armsUnused(w base.World, nonce string) error {
	rows, err := record.CheckpointRows(w, nonce)
	if err != nil {
		return err
	}
	if _, err = record.AdjudRunRead(w, nonce); len(rows) == 0 && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("nonce %s has a gate already, opened in the same second, so nothing was written; run this again", nonce)
}

// armsMark makes the nonce the live gate. When that fails half way, the marker is given back what it held.
func armsMark(w base.World, nonce string) error {
	marker := record.CheckpointDir(w) + "/OPEN"
	before, err := w.FS.ReadFile(marker)
	there := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err = record.CheckpointOpenGate(w, nonce); err == nil {
		return nil
	}
	unlock, lerr := w.Lock(record.CheckpointMarkersLock(w))
	if lerr != nil {
		return fmt.Errorf("%w; and %s may name nonce %s, which is no gate: %v", err, base.ShownName(marker), nonce, lerr)
	}
	defer unlock()
	open, rerr := record.CheckpointOpenNonce(w)
	if rerr == nil && open.Nonce != nonce {
		return err
	}
	if rerr == nil && there {
		rerr = w.FS.WriteFile(marker, before, 0o644)
	} else if rerr == nil {
		rerr = w.FS.Remove(marker)
	}
	if rerr != nil {
		return fmt.Errorf("%w; and %s may name nonce %s, which is no gate: %v", err, base.ShownName(marker), nonce, rerr)
	}
	return err
}

// armsLedger is the rows the gate's first half records: every one a rule answered, and those the adjudicator owes.
func armsLedger(rows []armsRow) (out []record.CheckpointRow) {
	for _, row := range rows {
		switch {
		case row.Kind == KindJudgment:
			out = append(out, record.CheckpointRow{ID: row.ID, Verdict: resPending})
		case row.Kind != KindLead && row.Result != resPending:
			out = append(out, record.CheckpointRow{ID: row.ID, Verdict: row.Result, Note: row.Evidence})
		}
	}
	return out
}
