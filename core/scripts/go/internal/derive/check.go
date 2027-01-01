package derive

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The check of derived blocks: every command of every block is re-run and its output compared with the
// output recorded under it.

// The kinds of a derivation's outcome.
const (
	KindReproduced = "reproduced"
	KindStale      = "stale"         // its command no longer prints what is recorded
	KindRefused    = "refused"       // the checker will not run its command
	KindReadsStdin = "reads-stdin"   // its command read its standard input
	KindUnrun      = "unrun"         // it did not run to completion, or could not be judged: no verdict
	KindSuperseded = "superseded-by" // a later copy in the same record re-derives it; not run, not counted
	KindLineShift  = "line-shift"    // stale by line numbers alone, and the pull recorded that shift
)

// The outcomes of a run.
const (
	OutcomeReproduce = "reproduce"
	OutcomeStale     = "stale"
	OutcomeUnrun     = "unrun"
)

// The rules of the findings.
const (
	RuleStale      = "derivation-stale"
	RuleRefused    = "derivation-refused"
	RuleReadsStdin = "derivation-reads-stdin"
	RuleGrammar    = "derivation-grammar"
)

// Options are what a run is given.
type Options struct {
	Targets []string // files and directories; a relative one is taken against the World's Cwd
	All     bool     // walk a directory's frozen records and shards too
	Root    string   // where every command runs; "" is the World's root
	// SupersedeFrom names the ONE real file a single masked target stands for: which of its commands a
	// later copy supersedes is read from the real file, and so is whether it is a record.
	SupersedeFrom string
	ShiftRecord   string    // the record of line shifts; "" is the root's own
	ShiftRoot     string    // the tree that record's file names are relative to; "" is Root
	Deadline      time.Time // zero: none. Past it nothing is started, and what was running is unrun
	// Wait is how long one start may take; zero: no such limit. An earlier Deadline ends a start first.
	Wait       time.Duration
	KeepOutput bool // keep each compared derivation's normalised actual output in the report
}

// A Derivation is one command of a block and what became of it.
type Derivation struct {
	Path    string // the file, as the target named it
	Line    int    // the `$ ` line
	Command string
	Kind    string
	By      int    // superseded-by: the later line
	Why     string // refused: the reason; unrun: what stopped it
	Limit   bool   // unrun: one of its own starts took all of Options.Wait. Those after it are unrun and carry no mark
	// Recorded and Actual, on a stale derivation: each side joined and cut at 160 columns.
	Recorded, Actual string
	Compared         bool     // its output was compared with the recorded one
	Output           []string // with Options.KeepOutput and Compared: the normalised actual output
}

// A GrammarFinding is a block the check cannot read as one.
type GrammarFinding struct {
	Path string
	Line int // the opener
	Text string
}

// An Exclusion is what a directory target's walk left out.
type Exclusion struct {
	Target  string
	Shards  int // files under a shards/ directory below the target
	Records int // review and repair records of a sprint slot
}

// A Report is what a run found.
type Report struct {
	Derivations []Derivation
	Grammar     []GrammarFinding
	Excluded    []Exclusion
	Checked     int    // commands judged; a superseded one is not
	Blocks      int    // blocks read
	Files       int    // files read
	Failed      int    // stale, refused and stdin-reading derivations, and grammar findings
	Unrun       int    // derivations with no verdict
	Outcome     string // reproduce, stale, or unrun; unrun outranks stale
	Refused     string // why the whole run has no verdict (a target that cannot be read); Outcome is unrun
}

// A Listed is one command the check would judge.
type Listed struct {
	Path    string
	Line    int
	Command string
}

type target struct {
	name  string
	files []string
}

func baseName(p string) string {
	p = strings.TrimRight(p, "/")
	return p[strings.LastIndexByte(p, '/')+1:]
}

// parentName is the name of the directory a file is in, as its path spells it.
func parentName(cwd, p string) string {
	i := strings.LastIndexByte(p, '/')
	d := "."
	if i >= 0 {
		d = p[:i]
	}
	if d == "." || d == "" {
		d = cwd
	}
	return baseName(d)
}

// walkMarkdown lists the regular .md files under a directory, links not followed.
func walkMarkdown(fsys base.FS, dir string) ([]string, error) {
	var out []string
	names, err := fsys.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		p := dir + "/" + n
		st, err := fsys.Lstat(p)
		if err != nil {
			return nil, err
		}
		switch {
		case st.IsLink:
		case st.IsDir:
			sub, err := walkMarkdown(fsys, p)
			if err != nil {
				return nil, err
			}
			out = append(out, sub...)
		case st.IsRegular && strings.HasSuffix(n, ".md"):
			out = append(out, p)
		}
	}
	return out, nil
}

// readDoc reads a document. Only a regular file is opened: opening a pipe, a socket or a device can wait for
// ever, and none of them is a document.
func readDoc(fsys base.FS, p string) ([]byte, error) {
	st, err := fsys.Stat(p)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s is not a regular file", base.ShownName(p))
	}
	return fsys.ReadFile(p)
}

// targets resolves every target before anything runs: a file is itself, a directory is the documents a
// repair can edit, unless all is set. A slot also holds records that are frozen once written (every copy
// under shards/, every review and repair record); a command in one that a later edit moved stays stale for
// the rest of the sprint and no repair may touch it, so the default walk skips them, by path and never by
// content. A file target is never excluded.
func targets(w base.World, o Options) ([]target, []Exclusion, string) {
	var out []target
	var excl []Exclusion
	for _, t := range o.Targets {
		st, err := w.FS.Stat(t)
		if err != nil {
			return nil, nil, "no such file or directory: " + base.ShownName(t)
		}
		if !st.IsDir {
			out = append(out, target{name: t, files: []string{t}})
			continue
		}
		top := strings.TrimRight(t, "/")
		if top == "" {
			top = "/"
		}
		files, err := walkMarkdown(w.FS, top)
		if err != nil {
			return nil, nil, fmt.Sprintf("could not list the markdown files under %s (%v), so its derivations were never read; no verdict. Re-run once the fault is gone.", base.ShownName(t), err)
		}
		sort.Strings(files)
		if !o.All {
			tbase := baseName(resolved(w, t))
			var keep []string
			x := Exclusion{Target: t}
			for _, f := range files {
				parts := strings.Split(strings.TrimPrefix(f, top+"/"), "/")
				n := len(parts)
				parent := tbase
				if n > 1 {
					parent = parts[n-2]
				}
				switch {
				case inList(parts[:n-1], "shards"):
					x.Shards++
				case isRecord(parent, parts[n-1]):
					x.Records++
				default:
					keep = append(keep, f)
				}
			}
			if x.Shards+x.Records > 0 {
				excl = append(excl, x)
			}
			files = keep
		}
		out = append(out, target{name: t, files: files})
	}
	return out, excl, ""
}

// refusedRun is a run with no verdict at all.
func refusedRun(why string) Report { return Report{Outcome: OutcomeUnrun, Refused: why} }

// Run checks every derivation of every target. Nothing is printed: the report says it all.
func Run(w base.World, o Options) Report {
	if tables().bad != "" {
		return refusedRun(tables().bad)
	}
	ts, excl, why := targets(w, o)
	if why != "" {
		return refusedRun(why)
	}
	var real []Pair
	if o.SupersedeFrom != "" {
		if len(ts) != 1 || len(o.Targets) != 1 || len(ts[0].files) != 1 || ts[0].files[0] != o.Targets[0] {
			return refusedRun("a supersession source (" + base.ShownName(o.SupersedeFrom) + ") needs exactly one file target; no verdict.")
		}
		st, err := w.FS.Stat(o.SupersedeFrom)
		var b []byte
		if err == nil && !st.IsDir {
			b, err = readDoc(w.FS, o.SupersedeFrom)
		}
		if err != nil || st.IsDir {
			return refusedRun("the supersession source " + base.ShownName(o.SupersedeFrom) + " is not a readable file; no verdict.")
		}
		real = allPairs(Blocks(b))
	}
	s := newStarter(w, o.Root, o.Deadline)
	s.wait = o.Wait
	rep := Report{Excluded: excl}
	for _, t := range ts {
		for _, f := range t.files {
			b, err := readDoc(w.FS, f)
			if err != nil {
				return refusedRun(fmt.Sprintf("could not read %s (%v), so its derivations were never read; no verdict.", base.ShownName(f), err))
			}
			blocks, lines := walkBlocks(string(b))
			pairs := allPairs(blocks)
			from, later := f, pairs
			if o.SupersedeFrom != "" {
				// Every command of the masked target must be a command of the real file, same line, same
				// bytes, or which of them a later copy supersedes is unknown.
				if !carries(real, pairs) {
					return refusedRun(fmt.Sprintf("the supersession source %s does not carry the commands of %s at the same lines, so which of them a later copy supersedes is unknown; no verdict.", base.ShownName(o.SupersedeFrom), base.ShownName(f)))
				}
				from, later = o.SupersedeFrom, real
			}
			var sup map[int]int
			if isRecord(parentName(w.Cwd, from), baseName(from)) {
				sup = superseded(pairs, later)
			}
			rep.Files++
			for _, bl := range blocks {
				if bl.CRLF {
					rep.Grammar = append(rep.Grammar, GrammarFinding{Path: f, Line: bl.Open, Text: "opens a ```derived block with a carriage return after the word (a file with CRLF line ends), so the block opens nothing and none of its commands is checked; save the file with LF line ends"})
					rep.Failed++
					continue
				}
				rep.Blocks++
				for _, p := range bl.Pairs {
					before := s.waited
					d := s.judge(o, from, Derivation{Path: f, Line: p.Line, Command: p.Command, By: sup[p.Line]}, recorded(lines, bl.Indent, p))
					d.Limit = s.waited && !before
					rep.count(d)
				}
				if bl.Close == 0 {
					rep.Grammar = append(rep.Grammar, GrammarFinding{Path: f, Line: bl.Open, Text: "opens a ```derived block that is never closed"})
					rep.Failed++
				}
			}
		}
	}
	rep.Outcome = OutcomeReproduce
	if rep.Failed > 0 {
		rep.Outcome = OutcomeStale
	}
	if rep.Unrun > 0 {
		rep.Outcome = OutcomeUnrun
	}
	return rep
}

func (r *Report) count(d Derivation) {
	r.Derivations = append(r.Derivations, d)
	switch d.Kind {
	case KindSuperseded:
		return
	case KindStale, KindRefused, KindReadsStdin:
		r.Failed++
	case KindUnrun:
		r.Unrun++
	}
	r.Checked++
}

// judge runs one derivation and compares. from is the file the line-shift record knows it by.
func (s *starter) judge(o Options, from string, d Derivation, rec []string) Derivation {
	if d.By != 0 {
		d.Kind = KindSuperseded
		return d
	}
	unrun := func(why string) Derivation { d.Kind, d.Why = KindUnrun, why; return d }
	a := s.admit(d.Command, false)
	if a.Unrun != "" {
		return unrun(a.Unrun)
	}
	if a.Refused != "" {
		d.Kind, d.Why = KindRefused, a.Refused
		return d
	}
	r, why := s.run(d.Command)
	if why != "" {
		return unrun(why)
	}
	// A derivation runs with no input of its own, so a command that reads its standard input derives from
	// nothing: `grep -c X` with no file counts an empty stream, which matches a recorded 0 whatever the
	// tree holds. This detects by execution; no operand parser decides which command reads.
	if !r.Whole {
		d.Kind = KindReadsStdin
		return d
	}
	// A non-zero status is no failure by itself: grep exiting 1 on no hits is a derivation of a negative,
	// and its block records nothing, which compares equal to nothing printed.
	printed := textLines(string(r.Stdout))
	if !readable(rec, a.Chars) {
		return unrun("it ran, but its output could not be compared: the recorded output is not UTF-8 text")
	}
	if !readable(printed, a.Chars) {
		return unrun("it ran, but its output could not be compared: what it printed is not UTF-8 text")
	}
	nexp, nout := normLines(rec, a.Chars), normLines(printed, a.Chars)
	d.Compared = true
	if o.KeepOutput {
		d.Output = nout
	}
	if sameLines(nexp, nout) {
		d.Kind = KindReproduced
		return d
	}
	switch got, _ := s.shiftAccepts(shiftInputs{Record: o.ShiftRecord, Root: o.ShiftRoot}, from, d.Command, a.Walks, nexp, nout); got {
	case shiftYes:
		d.Kind = KindLineShift
		return d
	case shiftUnrun:
		return unrun("it ran, but the text its line numbers point at could not be read")
	}
	d.Kind = KindStale
	d.Recorded, d.Actual = Render160(nexp, a.Chars), Render160(nout, a.Chars)
	return d
}

// List is every command the check would judge in the targets, superseded ones included. An error means a
// target could not be read.
func List(w base.World, o Options) ([]Listed, error) {
	ts, _, why := targets(w, o)
	if why != "" {
		return nil, fmt.Errorf("%s", why)
	}
	var out []Listed
	for _, t := range ts {
		for _, f := range t.files {
			b, err := readDoc(w.FS, f)
			if err != nil {
				return nil, fmt.Errorf("could not read %s: %v", base.ShownName(f), err)
			}
			for _, p := range allPairs(Blocks(b)) {
				out = append(out, Listed{Path: f, Line: p.Line, Command: p.Command})
			}
		}
	}
	return out, nil
}

// CheckVerb re-runs the derivations of files and directories.
const CheckVerb = "derivation check"

// findingOf is the finding of a failed derivation.
func findingOf(d Derivation) (base.Finding, bool) {
	f := base.Finding{Path: d.Path, Line: d.Line}
	switch d.Kind {
	case KindStale:
		f.Rule = RuleStale
		f.Text = "`$ " + d.Command + "` records an output its own command no longer produces; recorded: " + d.Recorded + "; actual: " + d.Actual
	case KindRefused:
		f.Rule = RuleRefused
		f.Text = "`$ " + d.Command + "` is a command this checker refuses to run: " + d.Why
	case KindReadsStdin:
		f.Rule = RuleReadsStdin
		f.Text = "`$ " + d.Command + "` reads its standard input, so it derives from nothing; name the file it measures as an operand"
	default:
		return f, false
	}
	return f, true
}

// Findings are the report's findings, in the order the run met them within each kind.
func (r Report) Findings() []base.Finding {
	var out []base.Finding
	for _, d := range r.Derivations {
		if f, ok := findingOf(d); ok {
			out = append(out, f)
		}
	}
	for _, g := range r.Grammar {
		out = append(out, base.Finding{Rule: RuleGrammar, Path: g.Path, Line: g.Line, Text: g.Text})
	}
	return out
}

// Check is the verb: exit 0 when every derivation reproduces, 1 with a finding for each that does not, 2
// with no finding when any did not run to completion or a target could not be read.
func Check(w base.World, args []string) base.Result {
	o := Options{}
	for len(args) > 0 && args[0] == "--all" {
		o.All = true
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return base.Usage(w, CheckVerb)
	}
	o.Targets = args
	rep := Run(w, o)
	values := map[string]string{"outcome": rep.Outcome, "checked": strconv.Itoa(rep.Checked), "failed": strconv.Itoa(rep.Failed)}
	if rep.Refused != "" {
		fmt.Fprintf(w.Stderr, "REFUSED: %s\n", base.ShownName(rep.Refused))
		return base.Result{Exit: 2, Values: values}
	}
	for _, x := range rep.Excluded {
		fmt.Fprintf(w.Stdout, "EXCLUDED: %d frozen file(s) under %s not walked (%d under shards/, %d review/repair record(s)); pass --all to walk them.\n",
			x.Shards+x.Records, base.ShownName(x.Target), x.Shards, x.Records)
	}
	for _, d := range rep.Derivations {
		switch d.Kind {
		case KindSuperseded:
			fmt.Fprintf(w.Stderr, "SUPERSEDED: %s:%d by %s:%d\n", base.ShownName(d.Path), d.Line, base.ShownName(d.Path), d.By)
		case KindLineShift:
			fmt.Fprintf(w.Stderr, "LINE-SHIFT: %s:%d only the line numbers moved, and the pull recorded that shift: $ %s\n", base.ShownName(d.Path), d.Line, base.ShownLine(d.Command))
		case KindUnrun:
			fmt.Fprintf(w.Stderr, "UNRUN: %s:%d did not run to completion (%s), so it has no verdict: $ %s\n", base.ShownName(d.Path), d.Line, d.Why, base.ShownLine(d.Command))
		}
	}
	// Unrun outranks every verdict: a run in which any derivation did not execute has not measured the
	// files, so neither its clean count nor its stale count says anything about the tree.
	if rep.Unrun > 0 {
		fmt.Fprintf(w.Stderr, "REFUSED: %d derivation(s) did not run to completion (each named in an UNRUN line above); no verdict. %d stale or unrunnable finding(s) among the %d checked are not a verdict either. Re-run once the fault is gone.\n",
			rep.Unrun, rep.Failed, rep.Checked)
		return base.Result{Exit: 2, Values: values}
	}
	if rep.Failed > 0 {
		fmt.Fprintf(w.Stderr, "FAIL: %d stale or unrunnable derivation(s) of %d checked in %d file(s).\n", rep.Failed, rep.Checked, rep.Files)
		return base.Result{Exit: 1, Findings: rep.Findings(), Values: values}
	}
	fmt.Fprintf(w.Stdout, "OK: %d derivation(s) in %d block(s) across %d file(s) reproduce.\n", rep.Checked, rep.Blocks, rep.Files)
	return base.Result{Values: values}
}

func init() {
	base.Register(base.Verb{Name: CheckVerb, Usage: "[--all] <file-or-dir>...", Run: Check})
}
