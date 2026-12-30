package release

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The access-time rule (R13): an open receipt that reads a file must say it cannot measure once that file
// is gone. Each open shell receipt is run once with every file's access time set back, the files it read
// are taken from the access times, and it is run again with each named file it read removed, and once more
// with every other file it read removed together.

const (
	backlogTraceEpoch   = "200001010000" // what every access time is set back to
	backlogTraceMarkAt  = "200001010001" // a file read after the epoch has an access time later than this
	backlogTraceStore   = "ai-dlc-r13-records"
	backlogTraceJudge   = "r13-judge go 1" // first line of every record's manifest; raise the number when the rule's reading changes
	backlogTraceEnumTag = "ENUMERATED"
)

// backlogTraceEnv makes the git a receipt starts not trust a file's change time, which the epoch moves on
// every file.
var backlogTraceEnv = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.trustctime", "GIT_CONFIG_VALUE_0=false"}

// backlogTracer runs the rule for one ledger.
type backlogTracer struct {
	s      *backlogScorer
	w      base.World
	work   string
	store  string
	common string // the manifest lines every receipt shares
	n      int
}

// backlogTraceOne is one receipt's state.
type backlogTraceOne struct {
	e        backlogEntry
	text     string
	state    string // replay, refused, baseline-cm, excluded, overflow, judge
	detail   string
	key      string
	manifest string
	plan     backlogTracePlan
	rows     []backlogTraceRow
	pop      [3]int // named removals, named files not read, files read and not named
}

// touch sets times on paths, a few hundred to a call.
func (t *backlogTracer) touch(flags []string, paths ...string) bool {
	for len(paths) > 0 {
		n := len(paths)
		if n > 200 {
			n = 200
		}
		out := t.w.Run(base.Cmd{Dir: t.work, Argv: append(append([]string{"touch"}, flags...), paths[:n]...)})
		if out.Err != nil || out.Exit != 0 {
			return false
		}
		paths = paths[n:]
	}
	return true
}

// walk lists every path under dir, dir itself first, the tree's own git entry left out.
func (t *backlogTracer) walk(dir string, top bool, out *[]string) error {
	*out = append(*out, dir)
	names, err := t.w.FS.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if top && name == ".git" {
			continue
		}
		p := dir + "/" + name
		info, err := t.w.FS.Lstat(p)
		if err != nil {
			return err
		}
		if info.IsDir && !info.IsLink {
			if err := t.walk(p, false, out); err != nil {
				return err
			}
			continue
		}
		*out = append(*out, p)
	}
	return nil
}

// readAfter says whether a plain file was read after mark. known is false when the system gives no access
// time for it.
func (t *backlogTracer) readAfter(path string, mark time.Time) (read, known bool) {
	info, err := t.w.FS.Lstat(path)
	if err != nil || !info.IsRegular {
		return false, true
	}
	if info.AccessTime.IsZero() {
		return false, false
	}
	return info.AccessTime.After(mark), true
}

func (t *backlogTracer) cat(path string) {
	t.w.Run(base.Cmd{Dir: t.work, Argv: []string{"cat", path}, Stdout: io.Discard})
}

// mark makes the file whose time separates "read" from "not read" and returns that time.
func (t *backlogTracer) mark(path string) (time.Time, bool) {
	if err := t.w.FS.WriteFile(path, nil, 0o644); err != nil || !t.touch([]string{"-t", backlogTraceMarkAt}, path) {
		return time.Time{}, false
	}
	info, err := t.w.FS.Stat(path)
	return info.ModTime, err == nil
}

// probe proves that access times work as a record of reads where the checkouts are made: a file read moves,
// a file not opened does not, a file read before the epoch does not, and after a second epoch a second read
// moves again. It returns what failed, "" when all held.
func (t *backlogTracer) probe() string {
	d := filepath.Join(t.work, "r13i")
	read, unread, spare := d+"/read", d+"/unread", d+"/spare"
	if t.w.FS.Mkdir(d, 0o755) != nil {
		return "setup"
	}
	for p, text := range map[string]string{read: "r\n", unread: "u\n", spare: "s\n"} {
		if t.w.FS.WriteFile(p, []byte(text), 0o644) != nil {
			return "setup"
		}
	}
	mark, ok := t.mark(d + "/mark")
	if !ok {
		return "setup"
	}
	epoch := []string{"-a", "-h", "-t", backlogTraceEpoch}
	moved := func(p string) (bool, bool) { return t.readAfter(p, mark) }
	t.cat(spare)
	if !t.touch(epoch, read, unread, spare) {
		return "epoch-refused"
	}
	t.cat(read)
	if m, known := moved(read); !known {
		return "no-access-time"
	} else if !m {
		return "read-not-moved"
	}
	if m, _ := moved(unread); m {
		return "unread-moved"
	}
	if m, _ := moved(spare); m {
		return "reset-not-applied"
	}
	if !t.touch(epoch, read) {
		return "epoch-refused"
	}
	if m, _ := moved(read); m {
		return "second-reset-not-applied"
	}
	t.cat(read)
	if m, _ := moved(read); !m {
		return "second-read-not-moved"
	}
	return ""
}

// commonLines are the manifest lines every receipt of this run shares.
func (t *backlogTracer) commonLines() (string, error) {
	bash := t.w.Run(base.Cmd{Dir: t.work, Argv: []string{"bash", "-c", `printf '%s' "$BASH_VERSION"`}, Unset: backlogGitUnset})
	git := backlogGit(t.w, t.work, "--version")
	if bash.Err != nil || bash.Exit != 0 || git.Err != nil || git.Exit != 0 {
		return "", fmt.Errorf("the shell's or git's version cannot be read, so no record can be keyed")
	}
	return backlogTraceJudge + "\nbash " + string(bash.Stdout) + "\ngit " + strings.TrimRight(string(git.Stdout), "\n") + "\nbase " + t.s.base + "\n", nil
}

// manifest is what a receipt's record is keyed on: the shared lines, the entry, the receipt, and each named
// file with its content id at the pushed commit and whether the base holds it.
func (t *backlogTracer) manifest(tree string, o *backlogTraceOne, named []string) (string, bool) {
	var b strings.Builder
	b.WriteString(t.common + "label " + o.e.Label + "\nreceipt " + o.text + "\n")
	for _, p := range named {
		at, had, err := backlogScoreAt(t.w, tree, t.s.r.Head, p)
		if err != nil || !had {
			return "", false
		}
		_, inBase, err := backlogScoreAt(t.w, tree, t.s.base, p)
		if err != nil {
			return "", false
		}
		b.WriteString("named " + p + " " + at.Sha + " base=" + strconv.FormatBool(inBase) + "\n")
	}
	return b.String(), true
}

// settle makes the checkout's index older than nothing in it, so a git the receipt starts reads no file
// just to compare it.
func (t *backlogTracer) settle(tree string) bool {
	out := backlogGit(t.w, tree, "rev-parse", "--git-path", "index")
	if out.Err != nil || out.Exit != 0 {
		return false
	}
	ix := strings.TrimRight(string(out.Stdout), "\n")
	if !strings.HasPrefix(ix, "/") {
		ix = tree + "/" + ix
	}
	if info, err := t.w.FS.Stat(ix); err != nil || !info.IsRegular {
		return false
	}
	forward := []string{"-m", "-A", "0100"}
	if !t.touch(forward, ix) {
		return false
	}
	backlogGit(t.w, tree, "-c", "core.trustctime=false", "update-index", "-q", "--refresh")
	return t.touch(forward, ix)
}

// run runs a receipt in a checkout the way the first run and every removal run are run.
func (t *backlogTracer) run(label, dir, text string) (base.Out, error) {
	c := t.s.r.backlogReceiptCmd(dir, text)
	c.Unset = append(append([]string(nil), c.Unset...), backlogScoreMemo)
	c.Env = append(append([]string(nil), c.Env...), backlogTraceEnv...)
	c.Stdout = io.Discard
	out := t.w.Run(c)
	if out.Err != nil {
		return out, fmt.Errorf("the receipt of %s could not be run: %v", label, out.Err)
	}
	return out, nil
}

// first traces one receipt: what it names, its record if one answers for it, and otherwise its first run
// and the plan of its removals. traced is false for a receipt that is never run (empty, or not one command).
func (t *backlogTracer) first(e backlogEntry) (o *backlogTraceOne, traced bool, err error) {
	t.n++
	o = &backlogTraceOne{e: e, text: backlogReceiptRead(e).Text}
	refuse := func(why string) (*backlogTraceOne, bool, error) {
		o.state, o.detail = "refused", why
		return o, true, nil
	}
	if o.text == "" {
		return o, false, nil
	}
	whole, err := t.s.parses(e.Label, o.text)
	if err != nil || !whole {
		return o, false, err
	}
	tree, err := t.s.tree()
	if err != nil {
		return nil, false, err
	}
	defer t.s.drop(tree)
	ls := backlogGit(t.w, tree, "ls-files")
	if ls.Err != nil || ls.Exit != 0 || len(ls.Stdout) == 0 {
		return refuse("closure-no-tracked-set")
	}
	tracked := strings.Split(strings.TrimSuffix(string(ls.Stdout), "\n"), "\n")
	named, each, unread := backlogTraceNamed(o.text, tracked, func(p string) ([]byte, bool) {
		data, err := t.w.FS.ReadFile(tree + "/" + p)
		return data, err == nil
	})
	if unread != 0 {
		return refuse("closure-unread-script(" + strconv.Itoa(unread) + ")")
	}
	driver := ""
	if ops := backlogScoreDriverOps(o.text); len(ops) > 0 {
		driver = ops[0].Path
		for strings.HasPrefix(driver, "./") {
			driver = driver[2:]
		}
	}
	var ok bool
	if o.manifest, ok = t.manifest(tree, o, named); !ok {
		return refuse("key-unreadable")
	}
	key := t.w.Run(base.Cmd{Dir: t.work, Argv: []string{"git", "hash-object", "--stdin"}, Stdin: []byte(o.manifest), Unset: backlogGitUnset, Env: backlogGitEnv})
	o.key = strings.TrimRight(string(key.Stdout), "\n")
	if key.Err != nil || key.Exit != 0 || o.key == "" {
		return refuse("key-unhashable")
	}
	if rec, err := t.w.FS.ReadFile(filepath.Join(t.store, o.key+".green")); err == nil {
		if rows, a, b, c, good := backlogTraceReplay(string(rec), o.manifest); good {
			o.state, o.rows, o.pop = "replay", rows, [3]int{a, b, c}
			return o, true, nil
		}
	}

	ctl := filepath.Join(t.work, "ctl-"+strconv.Itoa(t.n))
	control := ctl + "/unread"
	if t.w.FS.Mkdir(ctl, 0o755) != nil || t.w.FS.WriteFile(control, []byte("u\n"), 0o644) != nil {
		return refuse("control-setup")
	}
	mark, ok := t.mark(filepath.Join(t.work, "mark-"+strconv.Itoa(t.n)))
	if !ok {
		return refuse("control-setup")
	}
	if !t.settle(tree) {
		return refuse("index-settle")
	}
	// Nothing reads the tree between the epoch and the receipt.
	var all []string
	if err := t.walk(tree, true, &all); err != nil {
		return refuse("epoch-walk")
	}
	if !t.touch([]string{"-a", "-h", "-t", backlogTraceEpoch}, append(all, ctl, control)...) {
		return refuse("epoch-refused")
	}
	out, err := t.run(e.Label, tree, o.text)
	if err != nil {
		return nil, false, err
	}
	var reads []string
	for _, p := range tracked {
		read, known := t.readAfter(tree+"/"+p, mark)
		if !known {
			return refuse("no-access-time")
		}
		if read {
			reads = append(reads, p)
		}
	}
	sort.Strings(reads)
	if moved, _ := t.readAfter(control, mark); moved {
		return refuse("must-miss")
	}
	member, _, err := t.s.noAnswer(tree, o.text, out)
	if err != nil {
		return nil, false, err
	}
	if member != "" {
		// A receipt that measures nothing while it is traced is believed only when it measures nothing, for
		// the same reason, run as every other rule runs it.
		plain, err := t.s.run(e.Label, tree, o.text)
		if err != nil {
			return nil, false, err
		}
		again, _, err := t.s.noAnswer(tree, o.text, plain)
		if err != nil {
			return nil, false, err
		}
		if again != member || plain.Exit != out.Exit {
			return refuse("traced-run-differs")
		}
	}
	switch {
	case member == backlogScoreNeverBuilt:
		o.state = "excluded"
		return o, true, nil
	case member != "":
		o.state, o.detail = "baseline-cm", member
		return o, true, nil
	}
	o.plan = backlogTraceDecideAll(named, each, reads, driver)
	o.state, o.detail = o.plan.Verdict, o.plan.Detail
	o.pop = [3]int{len(o.plan.Remove), o.plan.Unread, len(o.plan.Enum)}
	return o, true, nil
}

// removed runs a receipt in a fresh checkout with paths gone from the commit and from disk.
func (t *backlogTracer) removed(o *backlogTraceOne, name string, paths []string) (backlogTraceRow, error) {
	broken := func(why string) (backlogTraceRow, error) {
		return backlogTraceRow{}, fmt.Errorf("R13: the removal of %s for %s could not be made (%s); this is no reading", name, o.e.Label, why)
	}
	tree, err := t.s.tree()
	if err != nil {
		return backlogTraceRow{}, err
	}
	defer t.s.drop(tree)
	t.n++
	spec := filepath.Join(t.work, "paths-"+strconv.Itoa(t.n))
	if err := t.w.FS.WriteFile(spec, []byte(strings.Join(paths, "\x00")+"\x00"), 0o644); err != nil {
		return broken("no-path-list")
	}
	rm := backlogGit(t.w, tree, "--literal-pathspecs", "rm", "-q", "--pathspec-from-file="+spec, "--pathspec-file-nul")
	if rm.Err != nil || rm.Exit != 0 {
		return broken("removal-did-not-commit")
	}
	commit := backlogGit(t.w, tree, "-c", "user.email=r13@local", "-c", "user.name=r13", "-c", "commit.gpgsign=false",
		"-c", "core.hooksPath=/dev/null", "-c", "maintenance.auto=false", "commit", "-q", "--no-verify", "-m", "r13 removal")
	if commit.Err != nil || commit.Exit != 0 {
		return broken("removal-did-not-commit")
	}
	for _, p := range paths {
		if _, err := t.w.FS.Lstat(tree + "/" + p); err == nil {
			return broken("removal-not-applied")
		}
	}
	ls := backlogGit(t.w, tree, "ls-files", "-z")
	st := backlogGit(t.w, tree, "--no-optional-locks", "status", "--porcelain")
	if ls.Err != nil || ls.Exit != 0 || len(ls.Stdout) == 0 || st.Err != nil || st.Exit != 0 || len(st.Stdout) != 0 {
		return broken("removal-not-applied")
	}
	gone := map[string]bool{}
	for _, p := range paths {
		gone[p] = true
	}
	for _, p := range strings.Split(string(ls.Stdout), "\x00") {
		if gone[p] {
			return broken("removal-not-applied")
		}
	}
	out, err := t.run(o.e.Label, tree, o.text)
	if err != nil {
		return backlogTraceRow{}, err
	}
	// A removal stands for a rename inside a release: the commit before it is what is asked about the script.
	why, err := backlogScoreReason(t.w, out.Exit, out.Stderr, tree, o.text, t.s.r.Head)
	if err != nil {
		return backlogTraceRow{}, err
	}
	row := backlogTraceRow{Guarded: why != "", Label: o.e.Label, Path: name, Exit: out.Exit, Why: why}
	if why == "" {
		row.Why = "-"
	}
	return row, nil
}

// backlogTraceRule judges R13 over the open shell receipts of the live ledger.
func backlogTraceRule(r *backlogRun) backlogVerdict {
	switch {
	case !r.Limits.TracedRemoval:
		return backlogVerdict{Notes: []string{"R13: not run: no receipt was traced and nothing was removed; that is not a clean result"}}
	case r.Reentered:
		return backlogVerdict{Notes: []string{"R13: not run: this run was started from inside a receipt of the same ledger"}}
	case r.MergeBase == "":
		return backlogVerdict{Err: errBacklogScoreBase}
	}
	open := backlogScoreSort(r.L.Path, r.L.Doc, BacklogDeclaredEmpty(r.L.Raw))
	ceiling := r.Limits.Unguarded
	if len(open.Shell) == 0 {
		v := backlogVerdict{Notes: []string{"R13: 0 open shell receipts, so nothing was traced; that is not a clean result"}}
		if ceiling > 0 {
			v.Findings = []base.Finding{{Rule: "R13", Path: r.L.Path, Text: "no open shell receipt is left, so the count of unguarded reads is 0, below the ceiling of " + strconv.Itoa(ceiling) + "; lower the ceiling to 0"}}
		}
		return v
	}
	fail := func(err error) backlogVerdict { return backlogVerdict{Err: err} }
	s, err := backlogScoreStart(r)
	if err != nil {
		return fail(err)
	}
	work, err := r.backlogWork()
	if err != nil {
		return fail(err)
	}
	t := &backlogTracer{s: s, w: r.W, work: work, store: filepath.Join(r.Common, backlogTraceStore)}
	if why := t.probe(); why != "" {
		return fail(fmt.Errorf("R13: access times do not record reads under %s (%s), so no set of files read there can be trusted; nothing was judged", work, why))
	}
	if err := r.W.FS.Mkdir(t.store, 0o755); err != nil {
		return fail(fmt.Errorf("R13: the record directory %s cannot be made: %v", t.store, err))
	}
	if t.common, err = t.commonLines(); err != nil {
		return fail(err)
	}

	var ones []*backlogTraceOne
	count := map[string]int{}
	var refused []string
	for _, e := range open.Shell {
		o, traced, err := t.first(e)
		if err != nil {
			return fail(err)
		}
		if !traced {
			count["not-run"]++
			continue
		}
		ones = append(ones, o)
		count[o.state]++
		switch o.state {
		case "refused":
			refused = append(refused, "R13-REFUSED "+e.Label+" "+o.detail)
		case "overflow":
			refused = append(refused, "R13-NAMED-OVERFLOW "+e.Label+" "+o.detail)
		}
	}
	if len(refused) > 0 {
		return fail(backlogListErr{fmt.Sprintf("R13: %d receipt(s) could not be traced, or name more than %d files they read (never cut short); nothing was judged and no record was written:",
			len(refused), backlogTraceMaxRemovals), refused})
	}
	var rows []backlogTraceRow
	var pop [3]int
	for _, o := range ones {
		if o.state == "judge" {
			for _, p := range o.plan.Remove {
				row, err := t.removed(o, p, []string{p})
				if err != nil {
					return fail(err)
				}
				o.rows = append(o.rows, row)
			}
			if n := len(o.plan.Enum); n > 0 {
				row, err := t.removed(o, backlogTraceEnumTag+"("+strconv.Itoa(n)+")", o.plan.Enum)
				if err != nil {
					return fail(err)
				}
				o.rows = append(o.rows, row)
			}
		}
		if o.state == "judge" || o.state == "replay" {
			rows = append(rows, o.rows...)
			for i := range pop {
				pop[i] += o.pop[i]
			}
		}
	}
	if err := s.done(); err != nil {
		return fail(err)
	}

	var v backlogVerdict
	unguarded := 0
	lineOf := map[string]int{}
	for _, o := range ones {
		lineOf[o.e.Label] = o.e.Start + 1
	}
	for _, row := range rows {
		v.Notes = append(v.Notes, row.String())
		if !row.Guarded {
			unguarded++
		}
	}
	judged := count["judge"] + count["replay"]
	v.Notes = append(v.Notes, fmt.Sprintf("R13: %d open shell receipt(s): %d judged, %d replayed from their records, %d that measure nothing as they stand, %d whose script was never built, %d not run; %d named removals, %d named files not read, %d other files read (removed together); %d unguarded read(s), ceiling %d",
		len(open.Shell), count["judge"], count["replay"], count["baseline-cm"], count["excluded"], count["not-run"], pop[0], pop[1], pop[2], unguarded, ceiling))
	if why := backlogTraceCeiling(unguarded, judged, ceiling); why != "" {
		if unguarded > ceiling {
			for _, row := range rows {
				if !row.Guarded {
					v.Findings = append(v.Findings, base.Finding{Rule: "R13", Path: r.L.Path, Line: lineOf[row.Label],
						Text: row.Label + ": with " + row.Path + " removed the receipt still exits " + strconv.Itoa(row.Exit) + ", which reads as a measurement"})
				}
			}
		}
		v.Findings = append(v.Findings, base.Finding{Rule: "R13", Path: r.L.Path, Text: why})
		return v
	}
	for _, o := range ones {
		if o.state != "judge" {
			continue
		}
		rec := backlogTraceRecord(o.manifest, o.pop[0], o.pop[1], o.pop[2], o.rows)
		if err := r.W.FS.WriteFile(filepath.Join(t.store, o.key+".green"), []byte(rec), 0o644); err == nil {
			v.Notes = append(v.Notes, "R13: record written for "+o.e.Label+" ("+o.key+")")
		}
	}
	return v
}
