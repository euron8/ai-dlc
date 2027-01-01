package derive

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The owed reader: what a pull left broken and nobody has repaired. It judges each OWED row of the record
// by re-running the derivation where it is NOW, and then sweeps the living documents for a broken
// derivation that reads an upstream-owned file, which no row may have recorded.

// OwedVerb reads the record of owed derivations and sweeps the living documents.
const OwedVerb = "derivation owed"

// The outcomes of the reader.
const (
	OwedClear   = "clear"
	OwedOpen    = "open"
	OwedRefused = "refused"
)

// OwedCommandWait is how long one command may take. It is asked of each start, never of the whole reading: a large tree
// holds more commands than any one bound for all of them allows. It is
// the gate's limit for each command of its arms too (armsLimit of package gate is this constant), so that nobody changes it
// for the owed reader alone: a derivation that ends in time at the gate ends in time in the reader.
const OwedCommandWait = 1800 * time.Second

// owedLedger is the one living document whose rows are never edited: a later row supersedes a stale one.
var owedLedger = out + "/" + updateDirName + "/push-candidate-ledger.md"

// OwedOptions are what the reader is given.
type OwedOptions struct {
	Root     string    // the tree; "" is the World's root
	Record   string    // the record; "" is the tree's own
	Deadline time.Time // zero: none
}

// An OwedReport is what the reader found.
type OwedReport struct {
	Lines      []string // the lines it prints, in order: UNMEASURED:, INFO and OPEN, tab-separated
	Open       int      // OPEN lines: owed rows and living documents together
	Unmeasured bool     // no record, or a record with no OWED row
	Outcome    string   // clear, open or refused
	Refused    string   // why nothing could be judged; Lines holds what was found before it
}

// Exit is the reader's exit: 0 nothing open, 1 something open, 2 refused.
func (r OwedReport) Exit() int {
	switch r.Outcome {
	case OwedRefused:
		return 2
	case OwedOpen:
		return 1
	}
	return 0
}

type owedRun struct {
	w       base.World
	o       OwedOptions
	root    string
	sc      *scoper
	judged  map[string]Report // a file's check, by its root-relative path
	covered map[string]bool   // <file>:<line> an owed row already reported on
	rep     OwedReport
	cut     owedCut
	hung    *owedHung
	s       *starter // reads the words of a command that is not run; made at the first one
	globs   []string // the core set, read with it
}

// owedHung is the git that did not return when it was asked whose repository GIT_DIR names; the zero value: none.
type owedHung struct {
	hit bool
	dir string // where it was started
}

// owedOwnAsks is w for the reader, with OwedCommandWait for every start that has no limit of its own. Those are the questions
// whose repository GIT_DIR names (base.OwnGitWorld): a recorded command and what is asked for it get theirs from the starter.
// After one of them did not return none is started again: each would take the whole limit once more. It is noted here, for the
// error base makes of it is text and can be another question's.
func owedOwnAsks(w base.World, hung *owedHung) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Timeout != 0 {
			return run(c)
		}
		if hung.hit {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		c.Timeout = OwedCommandWait
		out := run(c)
		if errors.Is(out.Err, base.ErrTimeout) {
			hung.hit, hung.dir = true, c.Dir
		}
		return out
	}
	return w
}

type owedRefusal struct{ why string }

// refuse ends the reading. Once a command reached its limit, that is the reason, whatever else is then missing.
func (r *owedRun) refuse(format string, a ...any) {
	r.stopAtCut()
	panic(owedRefusal{fmt.Sprintf(format, a...)})
}

// stopAtCut ends the reading when a command reached its limit.
func (r *owedRun) stopAtCut() {
	if r.cut.hit() {
		panic(owedRefusal{r.cut.why()})
	}
}

// stopAtHung ends the reading when git did not return from the question whose repository GIT_DIR names.
func (r *owedRun) stopAtHung() {
	if r.hung.hit {
		r.refuse("%s", r.hung.why())
	}
}

func (r *owedRun) say(line string) {
	r.rep.Lines = append(r.rep.Lines, line)
	if strings.HasPrefix(line, "OPEN\t") {
		r.rep.Open++
	}
}

func (r *owedRun) isFile(rel string) bool {
	st, err := r.w.FS.Stat(r.root + "/" + rel)
	return err == nil && !st.IsDir
}

// check runs the check over one file of the tree, once.
func (r *owedRun) check(rel string) Report {
	if rep, ok := r.judged[rel]; ok {
		return rep
	}
	rep := Run(r.w, Options{Targets: []string{r.root + "/" + rel}, Root: r.root, Deadline: r.o.Deadline, Wait: OwedCommandWait})
	r.stopAtHung()
	r.judged[rel] = rep
	if !r.cut.hit() {
		r.cut = owedCutOf(rel, rep.Derivations)
	}
	return rep
}

func (r *owedRun) resolve() {
	if err := r.sc.resolve(); err != nil {
		r.refuse("%v", err)
	}
}

// OwedCheck reads the record and sweeps the living documents. Nothing is printed.
func OwedCheck(w base.World, o OwedOptions) (rep OwedReport) {
	hung := &owedHung{}
	w = owedOwnAsks(w, hung)
	root := rootOf(w, o.Root)
	r := &owedRun{w: w, o: o, hung: hung, root: root, sc: &scoper{w: w, root: root}, judged: map[string]Report{}, covered: map[string]bool{}}
	defer func() {
		if p := recover(); p != nil {
			ref, ours := p.(owedRefusal)
			if !ours {
				panic(p)
			}
			rep = r.rep
			rep.Outcome, rep.Refused = OwedRefused, ref.why
		}
	}()
	// A root that does not resolve holds nothing that can be read: that is a refusal, never a clear record.
	given := o.Root
	if given == "" {
		given = w.Root
	}
	at, err := base.PhysicalPath(w.FS, w.Cwd, given)
	if err != nil {
		r.refuse("the root %s does not resolve, so what it owes is unknown: %v", given, err)
	}
	if st, err := w.FS.Stat(at); err != nil || !st.IsDir {
		r.refuse("the root %s is not a directory, so what it owes is unknown", given)
	}
	r.rows()
	r.stopAtCut()
	r.sweep()
	r.stopAtCut()
	r.rep.Outcome = OwedClear
	if r.rep.Open > 0 {
		r.rep.Outcome = OwedOpen
	}
	return r.rep
}

// rows judges the record's OWED rows.
func (r *owedRun) rows() {
	rec := r.o.Record
	if rec == "" {
		w := r.w
		w.Root = r.root
		rec = record.OwedPath(w)
	}
	rel := strings.TrimPrefix(resolved(r.w, rec), r.root+"/")
	// Absent is the only absence, and it is said: silence is what a clean record produces too. Anything
	// that exists and cannot be read in full is a refusal.
	rows, err := record.OwedRead(r.w, rec)
	if errors.Is(err, record.ErrOwedAbsent) {
		r.rep.Unmeasured = true
		r.say(unmeasuredAbsent(rel))
		return
	}
	if err != nil {
		r.refuse("the owed-derivations record cannot be read, so what it owes is unknown: %v", err)
	}
	var owed, repoints []record.OwedRow
	for _, row := range rows {
		switch row.Kind {
		case record.OwedKindOwed:
			owed = append(owed, row)
		case record.OwedKindRepointed:
			repoints = append(repoints, row)
		}
	}
	if len(owed) == 0 {
		r.rep.Unmeasured = true
		r.say(unmeasuredEmpty(rel))
		return
	}
	r.resolve()
	// Pass 1: scope each row and follow its re-points to the derivation that will be judged.
	type placed struct {
		row        record.OwedRow
		scope      string
		tkey, tcmd string
		hops       int
	}
	var all []placed
	for _, row := range owed {
		file, _ := splitKey(row.Key)
		p := placed{row: row, scope: r.sc.scope(file)}
		var ok bool
		if p.tkey, p.tcmd, p.hops, ok = repointTarget(row.Key, row.Command, repoints); !ok {
			r.refuse("the REPOINTED chain from %s runs past %d hops without reaching a derivation, so it is unbounded and the row cannot be placed.", row.Key, maxRepoints)
		}
		all = append(all, p)
	}
	// Pass 2: judge. A row of a finished sprint or of a history file is shown and never blocks.
	for _, p := range all {
		if p.scope == ScopeHistory || p.scope == ScopePast {
			r.say(infoLine(p.scope, p.row))
			continue
		}
		file, line := splitKey(p.tkey)
		if _, ran := r.judged[file]; r.cut.hit() && !ran {
			continue // nothing more is started; the refusal says that what is owed is not known
		}
		pre := ""
		if p.hops > 0 {
			pre = "REPOINTED-"
		}
		reason := r.judge(p.row.Key, file, line, p.tcmd)
		if reason != "" {
			r.say(openLine(p.row.Key, pre+reason, p.tcmd, p.row.Range, p.row.Log))
		}
	}
}

// judge is why one row is still open, "" when its derivation reproduces where it is now.
func (r *owedRun) judge(key, file string, line int, command string) string {
	if !r.isFile(file) {
		return "MOVED"
	}
	rep := r.check(file)
	// Here, and not where the rows end: a row that cannot be placed ends the reading below with the cut's refusal.
	if r.cut.hit() && r.cut.file == file && !r.cut.judged {
		r.cut.judged = true
		r.cut.named = r.sc.scope(file) != ScopeLiving
		r.cut.elsewhere = !r.cut.named && r.clearedElsewhere()
	}
	if rep.Refused != "" {
		r.refuse("%s could not be checked, so the row %s cannot be placed: %s", file, key, rep.Refused)
	}
	at := map[int]Derivation{}
	var lines []int
	for _, d := range rep.Derivations {
		at[d.Line] = d
		if d.Command == command {
			lines = append(lines, d.Line)
		}
	}
	at2, found, ok := locate(lines, line)
	if !ok {
		r.refuse("%s carries %d derived-fence copies of the recorded command for %s and none is at the recorded line, so the row cannot be placed.", file, len(lines), key)
	}
	if !found {
		return "MOVED"
	}
	// The covered set: the line this row judged and, below, the copy that superseded it. A broken line of
	// a living document inside it is this row's to report, and is not reported twice.
	r.covered[file+":"+strconv.Itoa(at2)] = true
	if r.cut.otherUnrun(file, rep.Derivations) {
		return "UNASSESSED"
	}
	d := at[at2]
	if r.cut.left(file, d) || d.Kind == KindSuperseded && r.cut.left(file, at[d.By]) {
		r.cut.row(key, max(at2, d.By))
		return "" // no verdict, and no line that claims one: the refusal stands for it
	}
	if d.Kind == KindSuperseded {
		r.covered[file+":"+strconv.Itoa(d.By)] = true
		if later := at[d.By]; failedKind(later.Kind) || later.Kind == KindUnrun {
			return "SUPERSEDED-STALE"
		}
		return ""
	}
	if failedKind(d.Kind) {
		return "STALE"
	}
	if d.Kind == KindUnrun {
		return "UNRUN"
	}
	return ""
}

// clearedElsewhere says whether re-pointing the owed rows judged in the living document of the cut clears it: none of its
// commands reads an upstream-owned file. The sweep still runs such a document, and its limit then ends nothing. Where
// one command's operands cannot be told the answer is no.
func (r *owedRun) clearedElsewhere() bool {
	for _, d := range r.judged[r.cut.file].Derivations {
		if core, why := r.readsUpstream(r.cut.file+":"+strconv.Itoa(d.Line), d.Command); core || why != "" {
			return false
		}
	}
	return true
}

// readsUpstream says whether a living derivation reads an upstream-owned file, or why that is unknown. What it needs is asked
// for at the first one.
func (r *owedRun) readsUpstream(key, command string) (core bool, why string) {
	if r.s == nil {
		w := r.w
		w.Root = r.root
		globs, _, err := base.CoreGlobs(w)
		if err != nil || len(globs) == 0 {
			return false, fmt.Sprintf("the ai-dlc core set is unknown (%v), so whether a LIVING derivation reads an ai-dlc core file cannot be decided; it is never assumed consumer-owned.", err)
		}
		s := newStarter(r.w, r.root, r.o.Deadline)
		if r.hung.hit {
			return false, r.hung.why()
		}
		s.wait = OwedCommandWait
		r.s, r.globs = s, globs
	}
	walks, unread := r.s.explain(command)
	if unread != "" {
		if file, line := splitKey(key); r.s.waited && !r.cut.hit() {
			r.cut = owedCutAt(file, line, command, r.judged[file].Derivations)
		}
		return false, fmt.Sprintf("the operands of the LIVING derivation at %s are unknown: %s", key, unread)
	}
	words, forced := askedWords(segments(walks), func(rel string) bool {
		st, err := r.w.FS.Lstat(r.root + "/" + rel)
		return err == nil && st.IsLink
	})
	return forced || readsCore(words, r.root, r.globs, func(p string) bool { _, ok := base.IsCore(r.globs, p); return ok }), ""
}

// sweep reports each living document's broken derivation that reads an upstream-owned file. A living
// document is edited in place and belongs to no sprint, so no row of a finished sprint excuses it; one
// that reads only the project's own code is the project's to keep, and is not reported here.
func (r *owedRun) sweep() {
	top := r.root + "/" + out
	if st, err := r.w.FS.Stat(top); err != nil || !st.IsDir {
		return
	}
	files, err := walkMarkdown(r.w.FS, top)
	if err != nil {
		r.refuse("could not list the markdown files under the output directory, so the LIVING sweep read nothing: %v", err)
	}
	sort.Strings(files)
	// First the files that carry an opener at all, so a tree with no derived block needs no sprint.
	var fenced []string
	for _, f := range files {
		b, err := readDoc(r.w.FS, f)
		if err != nil {
			r.refuse("could not read %s, so whether it carries a derived fence is unknown: %v", f, err)
		}
		if strings.Contains(string(b), opener) {
			fenced = append(fenced, strings.TrimPrefix(f, r.root+"/"))
		}
	}
	if len(fenced) == 0 {
		return
	}
	r.resolve()
	type candidate struct {
		key, kind, command string
	}
	var cands []candidate
	core := func(key, command string) bool {
		is, why := r.readsUpstream(key, command)
		if why != "" {
			r.refuse("%s", why)
		}
		return is
	}
	// flush prints the broken derivations found so far that read an upstream-owned file.
	flush := func() {
		for _, c := range cands {
			if core(c.key, c.command) {
				r.say(openLine(c.key, livingReason(c.kind), c.command, "-", "living-sweep"))
			}
		}
		cands = nil
	}
	for _, rel := range fenced {
		if r.sc.scope(rel) != ScopeLiving {
			continue
		}
		// A file the owed rows already ran is not run again. One of those with no verdict already
		// carries an open row; a file run here for the first time must have one.
		_, ran := r.judged[rel]
		rep := r.check(rel)
		if !ran && rep.Refused != "" {
			r.refuse("the LIVING sweep's check of %s gave no verdict, so the LIVING documents have not been shown to reproduce: %s", rel, rep.Refused)
		}
		ledger := rel == owedLedger
		for _, d := range rep.Derivations {
			if !failedKind(d.Kind) && d.Kind != KindUnrun || r.cut.left(rel, d) {
				continue
			}
			if r.covered[rel+":"+strconv.Itoa(d.Line)] {
				continue
			}
			// The ledger is append-only, so a stale row there is closed by a later row with the same
			// command that reproduces, never by an edit. This file only.
			if ledger && (laterReproduces(rep.Derivations, d) || r.cut.laterLeft(rel, rep.Derivations, d)) {
				continue
			}
			cands = append(cands, candidate{rel + ":" + strconv.Itoa(d.Line), d.Kind, d.Command})
		}
		// What the limit left without a verdict ends the sweep when any of it reads an upstream-owned file. When none
		// does, all of it is the project's to keep, like any other derivation here that has no verdict: the sweep goes on.
		if r.cut.hit() {
			flush()
			if slices.ContainsFunc(rep.Derivations, func(d Derivation) bool {
				return r.cut.left(rel, d) && core(rel+":"+strconv.Itoa(d.Line), d.Command)
			}) {
				break
			}
			r.cut = owedCut{}
		}
	}
	flush()
}

// Owed is the verb: exit 0 when nothing is open, 1 with an OPEN line for each thing that is, 2 when it
// could not judge. It never answers SKIP: a tree with no record is said to be unmeasured, on a line.
// With --summary the whole output goes to the file, written whole, and one count line and every OPEN line
// are printed; the exit is the reader's own.
func Owed(w base.World, args []string) base.Result {
	summary := ""
	if len(args) > 0 && args[0] == "--summary" {
		if len(args) < 2 || args[1] == "" {
			return base.Usage(w, OwedVerb)
		}
		summary, args = args[1], args[2:]
	}
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "-")) {
		return base.Usage(w, OwedVerb)
	}
	o := OwedOptions{}
	if len(args) == 1 {
		o.Record = args[0]
	}
	rep := OwedCheck(w, o)
	exit := rep.Exit()
	values := map[string]string{"outcome": rep.Outcome, "open": strconv.Itoa(rep.Open), "unmeasured": "0"}
	if rep.Unmeasured {
		values["unmeasured"] = "1"
	}
	res := base.Result{Exit: exit, Values: values}
	text := ""
	for _, l := range rep.Lines {
		text += l + "\n"
	}
	if rep.Refused != "" {
		fmt.Fprintf(w.Stderr, "REFUSED: %s\n", base.ShownName(rep.Refused))
	}
	if summary == "" {
		fmt.Fprint(w.Stdout, text)
		return res
	}
	// The file as the system resolves it, so the directories made for it are the ones it is written in:
	// a ".." after a directory that is not there is refused, and no directory is made for it.
	at, err := base.PhysicalFile(w.FS, w.Cwd, summary)
	if err != nil {
		return base.Refuse(w, "%s: the --summary file %s does not resolve: %v", OwedVerb, base.ShownName(summary), err)
	}
	if i := strings.LastIndexByte(at, '/'); i > 0 {
		if err := w.FS.Mkdir(at[:i], 0o755); err != nil {
			return base.Refuse(w, "%s: could not create the directory of the --summary file %s: %v", OwedVerb, base.ShownName(summary), err)
		}
	}
	if err := w.FS.WriteFile(at, []byte(text), 0o644); err != nil {
		return base.Refuse(w, "%s: could not write the --summary file %s: %v", OwedVerb, base.ShownName(summary), err)
	}
	fmt.Fprintln(w.Stdout, summaryLine(rep.Lines, exit, summary))
	for _, l := range rep.Lines {
		if strings.HasPrefix(l, "OPEN\t") {
			fmt.Fprintln(w.Stdout, l)
		}
	}
	return res
}

func init() {
	base.Register(base.Verb{Name: OwedVerb, Usage: "[--summary <file>] [<record>]", Run: Owed})
}
