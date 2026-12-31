package update

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

var pullTestDigest = regexp.MustCompile(`[0-9a-f]{64}`)

func TestPullApplyStep(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t) // changed with git between two runs of the apply: degree 4
	const (
		fresh = ".claude/skills/ai-dlc/steps/new.md"
		one   = pullScripts + "one.sh"
		both  = ".claude/skills/ai-dlc/steps/both.md"
		mine  = "a mine\nb\nc\nd\ne\nf\ng\n"
	)
	drops := k.drops // a second release, which drops a file
	at := func(rel string) string { return filepath.Join(k.w.Root, rel) }
	state := func(name string) string { return filepath.Join(k.gitDir, "ai-dlc-pull", name) }
	k.lay(t, k.from)
	rows := ApplyDecisionHead + "\nold\told\t-\tscript\told\told\n"
	put(t, k.w.Root, KeyDecisionsRel, rows)
	git(t, k.w, k.w.Root, "add", "-A")
	git(t, k.w, k.w.Root, "commit", "-qm", "project")
	start := git(t, k.w, k.w.Root, "rev-parse", "HEAD")
	reset := func() {
		t.Helper()
		git(t, k.w, k.w.Root, "checkout", "-q", "-f", "-B", "main", start)
		git(t, k.w, k.w.Root, "clean", "-qfdx")
		for _, on := range strings.Fields(git(t, k.w, k.w.Root, "for-each-ref", "--format=%(refname:short)", "refs/heads/ai-dlc-update")) {
			git(t, k.w, k.w.Root, "branch", "-qD", on)
		}
		dir, err := os.ReadDir(state(""))
		must(t, err)
		for _, e := range dir {
			must(t, os.RemoveAll(state(e.Name())))
		}
		must(t, os.RemoveAll(filepath.Join(k.gitDir, reportRecordName)))
	}
	apply := func(args ...string) (base.Result, string, string) {
		t.Helper()
		return k.run(func(w base.World) base.Result { return pullApply(w, args, SelfupArtifacts) })
	}
	commit := func(rel, text string) {
		t.Helper()
		put(t, k.w.Root, rel, text)
		git(t, k.w, k.w.Root, "add", "-A")
		git(t, k.w, k.w.Root, "commit", "-qm", "changed")
	}
	check := func(name string, r base.Result, out, errOut string, exit int, last string, says ...string) {
		t.Helper()
		if r.Exit != exit || !strings.HasSuffix(out, last) {
			t.Errorf("%s: exit %d, %q\n%s", name, r.Exit, out, errOut)
		}
		for _, s := range says {
			if !strings.Contains(out, s) {
				t.Errorf("%s: %q is not in %q", name, s, out)
			}
		}
	}
	untouched := func(name string) {
		t.Helper()
		if on := git(t, k.w, k.w.Root, "branch", "--show-current"); on != "main" || k.read(at(fresh)) != "" {
			t.Errorf("%s: on %s, written", name, on)
		}
	}
	b, th := k.r.Base, k.r.Theirs
	pair := []string{b, th}
	next := "NEXT " + NextStep(PullFinishVerb, b, th) + "\n"

	// The whole way, with the operator's own change beside it.
	put(t, k.w.Root, "notes.md", "op\n")
	r, out, errOut := apply(b, th)
	check("nothing asked", r, out, errOut, 0, next, "APPLY-STARTED pid=", "TIMING ", "PULL run=")
	if on := git(t, k.w, k.w.Root, "branch", "--show-current"); !strings.HasPrefix(on, "ai-dlc-update/1.1.0-reconcile-") || k.read(at(pullScripts+"one.sh")) != "one 2\n" {
		t.Errorf("on %s, one.sh %q", on, k.read(at(pullScripts+"one.sh")))
	}
	if got := k.read(at(KeyDecisionsRel)); got != ApplyDecisionHead+"\n" || k.read(state("decisions-theirs")) != th+"\n" {
		t.Errorf("the decisions of an earlier pull: %q", got)
	}
	if w := k.read(state("pull-writes")); !strings.Contains(w, "\n"+pullScripts+"one.sh\t") || strings.Contains(w, "notes.md") || !strings.Contains(k.read(state("dirty-snapshot")), "\tnotes.md") {
		t.Errorf("the record %q and the snapshot %q", w, k.read(state("dirty-snapshot")))
	}
	// A finish that names another release leaves the record to the pull it is of.
	r, out, errOut = k.run(func(w base.World) base.Result { return pullFinish(w, []string{b, drops}, SelfupArtifacts) })
	check("the finish of another release", r, out, errOut, 1, "PENDING finish withheld\n", "restamp-identity-mismatch")
	if w := k.read(state("pull-writes")); !strings.HasPrefix(w, "ai-dlc-pull-writes 1 "+th+"\n") {
		t.Errorf("the record of the pull in flight: %q", w)
	}
	// Another release while that one is not finished: on its branch, and with its writes committed there. Nothing of the first is touched.
	records := func() string {
		var all strings.Builder
		dir, err := os.ReadDir(state(""))
		must(t, err)
		for _, e := range dir {
			if !e.IsDir() {
				all.WriteString(e.Name() + "\n" + k.read(state(e.Name())))
			}
		}
		return all.String() + k.read(at(ReportRel)) + k.read(at(KeyDecisionsRel)) + git(t, k.w, k.w.Root, "for-each-ref") + git(t, k.w, k.w.Root, "status", "--porcelain")
	}
	over := func(name string) {
		t.Helper()
		was := records()
		r, out, errOut := apply(b, drops)
		check(name, r, out, errOut, 1, "REFUSED apply-pull-unfinished rc=1\n")
		if strings.Contains(out, "ASK ") || strings.Contains(out, "HARD ") || !strings.Contains(errOut, NextStep(PullFinishVerb, b, th)) {
			t.Errorf("%s: %s%s", name, out, errOut)
		}
		if now := records(); now != was {
			t.Errorf("%s: a record changed\n%s\n%s", name, was, now)
		}
	}
	over("on the branch of an unfinished pull")
	branch := git(t, k.w, k.w.Root, "branch", "--show-current")
	git(t, k.w, k.w.Root, "add", "-A", "--", ".", ":(exclude)"+applyMarkerRel)
	git(t, k.w, k.w.Root, "commit", "-qm", "by hand")
	git(t, k.w, k.w.Root, "checkout", "-q", "main")
	over("its writes committed, on another branch")
	git(t, k.w, k.w.Root, "checkout", "-q", branch)
	git(t, k.w, k.w.Root, "reset", "-q", "HEAD^")
	// The decisions of this pull stay. A block of the report is the finish's to record.
	const was = "judgment\tx\t-\tmodel\tdecided\tearlier\n"
	rows = ApplyDecisionHead + "\n" + was
	put(t, k.w.Root, KeyDecisionsRel, rows)
	block := func() {
		put(t, k.w.Root, ReportRel, k.read(at(ReportRel))+"\nFILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    confirmation_kind: judgment\n")
	}
	block()
	// Again, off the branch: what the first one wrote was edited since.
	git(t, k.w, k.w.Root, "checkout", "-q", "main")
	put(t, k.w.Root, pullScripts+"one.sh", "one the session's words\n")
	r, out, errOut = apply(b, th)
	check("an edit after the apply", r, out, errOut, 1, "REFUSED apply-pull-writes-moved rc=1\n", pullScripts+"one.sh")
	put(t, k.w.Root, pullScripts+"one.sh", "one 2\n")
	r, out, errOut = apply(pullCarriedFlag, b, th)
	check("again", r, out, errOut, 0, "NEXT "+NextStep(PullFinishVerb, pullCarriedFlag, b, th)+"\n")
	if got := k.read(at(KeyDecisionsRel)); pullUnseenOnly(got, ApplyDecisionHead+"\n"+was) != "" {
		t.Errorf("the decisions of this pull: %q", got)
	}
	// Another theirs while that one is not delivered.
	git(t, k.w, k.w.Root, "checkout", "-q", "main")
	over("over an unfinished pull")
	r, out, errOut = apply(pullCarriedFlag, th, drops)
	check("a stale base, with the flag", r, out, errOut, 1, "REFUSED apply-base-stale rc=1\n")
	if !strings.Contains(errOut, "run "+applyRun(PullApplyVerb, pullCarriedFlag, b, drops)+".") {
		t.Errorf("the way on: %s", errOut)
	}

	for _, c := range []struct {
		name, base, theirs string
		change             func()
		exit               int
		last               string
		says               []string
		owed               []string // every file handed to the session to merge, and every one that is missing
		tree               bool     // written
	}{
		{name: "both changed a file, and a core file is gone", change: func() { must(t, os.Remove(at(".claude/hooks/ai-dlc-h.sh"))); commit(one, "one mine\n") }, last: next,
			owed: []string{"WORK classify core/scripts/one.sh", "DECIDE declared-missing .claude/hooks/ai-dlc-h.sh pending"}, tree: true},
		{name: "a base that is not the stamp's", base: th, theirs: drops, exit: 1, last: "REFUSED apply-base-stale rc=1\n"},
		{name: "the stamp is at theirs", change: func() {
			commit(StampRel, strings.ReplaceAll(k.read(at(StampRel)), "\ncommit: "+b, "\ncommit: "+th))
		}, exit: 1, last: "REFUSED apply-already-applied rc=1\n"},
		{name: "a Go file changed here", change: func() { commit("scripts/ai-dlc/go/a.go", "package mine\n") }, exit: 1, last: "REFUSED apply-go-tree-conflict rc=1\n", says: []string{"go-tree-conflict"}},
		{name: "a branch for theirs", theirs: "main", exit: 2, last: "REFUSED apply theirs-not-full-id rc=2\n"},
		{name: "a damaged record", change: func() { put(t, k.gitDir, "ai-dlc-pull/hard-remedies", "junk\n") }, exit: 2, last: "REFUSED dirty-snapshot rc=2\n"},
	} {
		reset()
		if c.change != nil {
			c.change()
		}
		if c.base == "" {
			c.base = b
		}
		if c.theirs == "" {
			c.theirs = th
		}
		r, out, errOut := apply(c.base, c.theirs)
		check(c.name, r, out, errOut, c.exit, c.last, c.says...)
		var owed []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "WORK ") || strings.HasPrefix(l, "DECIDE declared-missing ") {
				owed = append(owed, l)
			}
		}
		if !slices.Equal(owed, c.owed) {
			t.Errorf("%s: owed %q, not %q", c.name, owed, c.owed)
		}
		if wrote := k.read(at(fresh)) != ""; wrote != c.tree {
			t.Errorf("%s: written %v\n%s", c.name, wrote, errOut)
		}
	}

	// A pull that was committed is told so, and how its delivery goes on.
	reset()
	commit(StampRel, strings.ReplaceAll(k.read(at(StampRel)), "\ncommit: "+b, "\ncommit: "+th))
	for _, delivered := range []bool{false, true} {
		if delivered {
			put(t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", th+"\n")
		}
		if _, _, errOut := apply(b, th); strings.Contains(errOut, "the update is committed. If its pull request is neither open nor merged, run ") != delivered || !strings.Contains(errOut, "run "+applyRun(PullDeliverVerb)+" with this pull's base and this theirs after it (the `commit` line of `git show ") {
			t.Errorf("delivered %v: %q", delivered, errOut)
		}
	}

	// A file that the release drops and that the project changed stays, and so it does when git would not remove the engine's own bytes
	// over the committed edit. The rows of an earlier release are dropped, whether they were answered or not.
	reset()
	commit(one, "one mine\n")
	put(t, k.gitDir, "ai-dlc-pull/asks.tsv", "blend\told\t"+answersDigest+"\tMISSING\t"+b+"\nblend\tkept\t"+strings.Repeat("c3", 32)+"\tMISSING\t"+drops+"\n")
	kept, nextDrops := "DECIDE delete-consumer-modified "+one+" kept\n", "NEXT "+NextStep(PullFinishVerb, b, drops)+"\n"
	r, out, errOut = apply(b, drops)
	check("the project's own stays", r, out, errOut, 0, nextDrops, kept)
	if got := k.read(state("asks.tsv")); strings.Contains(got, answersDigest) || !strings.Contains(got, "\tkept\t") {
		t.Errorf("the rows of an earlier theirs: %q", got)
	}
	put(t, k.w.Root, one, "one 1\n")
	r, out, errOut = apply(b, drops)
	check("the engine's own bytes stay", r, out, errOut, 0, nextDrops, kept)
	if k.read(at(fresh)) == "" || k.read(at(one)) != "one 1\n" || strings.Count(k.read(at(KeyDecisionsRel)), "delete-consumer-modified\t"+one+"\t") != 1 {
		t.Errorf("after the write: %q", k.read(at(KeyDecisionsRel)))
	}
	if on := strings.Fields(git(t, k.w, k.w.Root, "for-each-ref", "--format=%(refname:short)", "refs/heads/ai-dlc-update")); len(on) != 1 {
		t.Errorf("a second try on the branch of the pull cut another: %q", on)
	}

	// A HARD row holds the pull before its branch, and the files that its remedy writes are the pull's.
	reset()
	commit(both, mine)
	r, out, errOut = apply(b, th)
	check("a HARD row", r, out, errOut, 1, "PENDING apply hard\n", "HARD HARD-UNREGISTERED-CORE-DRIFT skills/ai-dlc/steps/both.md\n")
	untouched("a HARD row")
	if got := k.read(state("hard-remedies")); !strings.Contains(got, "\n"+both+"\n") {
		t.Errorf("the files of the remedies: %q", got)
	}

	// A write that fails leaves the record, and the same command goes on.
	reset()
	r, out, errOut = k.run(func(w base.World) base.Result { return PullDryRun(w, pair) })
	check("the report ahead of it", r, out, errOut, 0, "\n", "PULL run=")
	block()
	w := k.w
	k.w.FS = applyFailFS{w.FS, both}
	r, out, errOut = apply(b, th)
	k.w = w
	check("a write that fails", r, out, errOut, 2, "REFUSED apply rc=2\n")
	if got := k.read(at(KeyDecisionsRel)); pullUnseenOnly(got, ApplyDecisionHead+"\n") != "" {
		t.Errorf("the decisions of a write that fails: %q", got)
	}
	if !strings.Contains(errOut, "Files of the project were changed") || !strings.Contains(k.read(state("pull-writes")), "\n"+pullScripts+"one.sh\t") {
		t.Errorf("a write that fails: %q %q", errOut, k.read(state("pull-writes")))
	}
	r, out, errOut = apply(b, th)
	check("the next try", r, out, errOut, 0, next)

	// Another step holds the lock. None waits.
	unlock, err := k.w.Lock(base.LockSpec{Dir: state("driver.go.lock")})
	must(t, err)
	other := k.w.Pid
	k.w.Pid++
	forms := map[string]func(base.World) base.Result{}
	forms["apply"] = func(w base.World) base.Result { return pullApply(w, pair, SelfupArtifacts) }
	forms["finish"] = func(w base.World) base.Result { return pullFinish(w, pair, SelfupArtifacts) }
	forms["record"] = func(w base.World) base.Result { return PullRecord(w, pair) }
	forms["merge"] = func(w base.World) base.Result {
		return pullMergeStep(w, append(slices.Clone(pair), applyMergeAt), SelfupArtifacts)
	}
	for name, form := range forms {
		_, out, errOut := k.run(form)
		if !strings.Contains(out, "REFUSED apply-running pid=") || !strings.HasSuffix(out, "/driver.go.lock rc=1\n") {
			t.Errorf("%s while the lock is held: %q %q", name, out, errOut)
		}
	}
	k.w.Pid = other
	unlock()
}

func TestPullDryRunStep(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t) // no copy has the project's own edit committed, and no other test begins from it: degree 4
	k.lay(t, k.from)
	put(t, k.w.Root, ".claude/skills/ai-dlc/steps/both.md", "a mine\nb\nc\nd\ne\nf\ng\n")
	git(t, k.w, k.w.Root, "add", "-A")
	git(t, k.w, k.w.Root, "commit", "-qm", "project")
	dry := func(from, theirs string) (base.Result, string, string) {
		return k.run(func(w base.World) base.Result { return PullDryRun(w, []string{from, theirs}) })
	}
	was := k.held(t)
	r, out, errOut := dry(k.r.Base, k.r.Theirs)
	if r.Exit != 0 || !strings.HasSuffix(out, "WORK classify core/skills/ai-dlc/steps/both.md\n") || !strings.Contains(out, "HARD ") {
		t.Errorf("%+v %q %q", r, out, errOut)
	}
	now := k.held(t)
	report := now[ReportRel]
	delete(now, ReportRel)
	if len(now) != len(was) {
		t.Errorf("it wrote more than the report: %d files, %d before", len(now), len(was))
	}
	if got := k.read(filepath.Join(k.gitDir, reportMarkName)); got != "" {
		t.Errorf("the region is marked as one a pull recorded: %q", got)
	}
	// The session's words stay in the report of the same pull, and are set aside with another's.
	put(t, k.w.Root, ReportRel, report+"\nthe session's words\n")
	if r, out, _ := dry(k.r.Base, k.r.Theirs); r.Exit != 0 || !strings.HasSuffix(k.read(filepath.Join(k.w.Root, ReportRel)), "\nthe session's words\n") || strings.Contains(out, "report-restarted") {
		t.Errorf("the same pull: %+v %q", r, out)
	}
	old, err := pullRestartedFormat(pullRestarted{Theirs: k.r.Base, Rows: []ApplyRow{{Kind: ApplyNote, Code: pullRestartedCode, Subject: "ai-dlc-pull/run-0/report.previous.md", Detail: "old"}}})
	must(t, err)
	put(t, k.gitDir, "ai-dlc-pull/report-restarted", string(old))
	put(t, k.w.Root, ReportRel, strings.Replace(report, "_theirs_ `"+k.r.Theirs, "_theirs_ `"+k.r.Base, 1)+"\nthe session's words\n")
	r, out, _ = dry(k.r.Base, k.r.Theirs)
	if r.Exit != 0 || strings.Contains(k.read(filepath.Join(k.w.Root, ReportRel)), "the session's words") || !strings.Contains(out, "NOTE report-restarted "+k.r.Base[:12]+".."+k.r.Base[:12]+" -> "+k.r.Base[:12]+".."+k.r.Theirs[:12]) {
		t.Errorf("another pull's: %+v %q", r, out)
	}
	if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/report-restarted")); strings.Count(got, "\nNOTE\treport-restarted\tai-dlc-pull/run-") != 1 {
		t.Errorf("the record of it: %q", got)
	}
}

func TestPullChecked(t *testing.T) {
	if got := pullWorkClassify("core/fixtures/a\tb"); got != `WORK classify "core/fixtures/a\tb"` {
		t.Errorf("a name with a tab: %q", got)
	}
	got := pullChecked([]ApplyCheck{{Core: "core/a", Clean: true}, {Core: "core/b"}, {Core: "core/c", Clean: true}, {Core: "core/d"}})
	if want := []string{"WORK classify core/b", "WORK classify core/d", "DECIDE setup-site-merge a script", "DECIDE setup-site-merge c script"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestPullOwnState(t *testing.T) {
	row := OvrRow{Path: "p", Ours: "o", Resolved: "x", Head: "h", State: OvrMerged, Index: "i"}
	snap := pullStatusRow{XY: " M", Work: "w", Path: "p"}
	for _, c := range []struct {
		name        string
		change      func(*pullOwnFacts)
		state, work string
	}{
		{"it is not in the file", func(f *pullOwnFacts) { f.How, f.Without = pullMergeClean, "w" }, "", ""},
		{"it comes out", func(f *pullOwnFacts) { f.How, f.Without = pullMergeClean, "v" }, pullTaken, "v"},
		{"a merge that cannot be taken out", func(f *pullOwnFacts) { f.How = pullMergeConflict }, pullTaken, "o"},
		{"and was undone", func(f *pullOwnFacts) { f.How, f.Restored = pullMergeConflict, true }, pullLeft, ""},
		{"a stamp that cannot be taken out", func(f *pullOwnFacts) { f.How, f.Row.State = pullMergeConflict, OvrStamped }, pullLeft, ""},
		{"a blob is gone", func(f *pullOwnFacts) { f.How = pullMergeNone }, pullLeft, ""},
		{"not in git", func(f *pullOwnFacts) { f.Snap.XY = "??" }, pullLeft, ""},
		{"retired and gone", func(f *pullOwnFacts) { f.Row.State, f.Row.Resolved, f.Snap.Work = OvrRetired, "-", "-" }, pullTaken, ""},
		{"retired and there again", func(f *pullOwnFacts) { f.Row.State, f.Row.Resolved = OvrRetired, "-" }, pullLeft, ""},
	} {
		f := pullOwnFacts{Row: row, Snap: snap}
		c.change(&f)
		if state, work := pullOwnState(f); state != c.state || work != c.work {
			t.Errorf("%s: %q %q", c.name, state, work)
		}
	}
}

// pullUnseenOnly says what is wrong in the decisions after the ones a test names: only rows of a report not seen may
// follow, and none twice.
func pullUnseenOnly(got, named string) string {
	rest, ok := strings.CutPrefix(got, named)
	if !ok {
		return "it does not begin with the rows named"
	}
	seen := map[string]bool{}
	for _, l := range strings.SplitAfter(rest, "\n") {
		if l != "" && !strings.HasPrefix(l, "unseen-row\t") || seen[l] {
			return "this row stands there: " + l
		}
		seen[l] = l != ""
	}
	return ""
}

// An apply that a changed Go file stops after its first write says so, and keeps what was decided.
func TestPullApplyStoppedAfterAWrite(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	r := &pullRun{W: w, Proj: p}
	for _, wrote := range []bool{false, true} {
		rep := ApplyReport{Outcome: ApplyGoTreeConflict, Wrote: wrote, Decisions: []ApplyDecision{{"k", "p", "-", "script", "done", "e"}}}
		got, out, errOut := pullRan(c, func() base.Result { return pullApplyStopped(r, rep, nil) })
		text, _, err := p.Read(KeyDecisionsRel)
		must(t, err)
		if got.Exit != 1 || out != "REFUSED apply-go-tree-conflict rc=1\n" || strings.Contains(errOut, "nothing of the release was written") == wrote || strings.Contains(string(text), "k\tp\t-\tscript\tdone\te\n") != wrote {
			t.Errorf("wrote %v: %+v %q %q %q", wrote, got, out, errOut, text)
		}
	}
}

// A row that cannot be a line refuses the stopped apply, and the row is named. Rows that can are printed as they are.
func TestPullApplyStoppedRefusesARow(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	r := &pullRun{W: w}
	good := ApplyRow{Kind: ApplyNote, Code: "good", Subject: "core/a", Detail: "d"}
	stopped := func(rows ...ApplyRow) (base.Result, string, string) {
		rep := ApplyReport{Outcome: ApplyGoTreeConflict, Rows: rows}
		return pullRan(c, func() base.Result { return pullApplyStopped(r, rep, nil) })
	}
	line := ApplyNote + "\tgood\tcore/a\td\n"
	if got, out, errOut := stopped(good, good); got.Exit != 1 || out != line+line+"REFUSED apply-go-tree-conflict rc=1\n" {
		t.Errorf("rows that can be printed: %+v %q %q", got, out, errOut)
	}
	for _, bad := range []ApplyRow{{Kind: "no-such-kind", Code: "bad", Subject: "core/b"}, {Kind: ApplyNote, Code: "bad", Subject: "core\tb"}} {
		got, out, errOut := stopped(good, bad)
		if got.Exit != 2 || out != "REFUSED apply rc=2\n" || !strings.Contains(errOut, `the row "bad" cannot be printed: `) {
			t.Errorf("%+v: %+v %q %q", bad, got, out, errOut)
		}
	}
}

// Rows of a run that are not kept are told apart: one of them is refused, or the file could not be written.
func TestPullRowsKeepSaysWhy(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	good := ApplyRow{Kind: ApplyNote, Code: "good", Subject: "core/a"}
	keep := func(dir string, rows ...ApplyRow) (string, error) {
		return pullRowsKeep(&pullRun{W: w, Dir: dir}, "rows.out", rows)
	}
	at, err := keep(w.Root, good)
	must(t, err)
	if text, err := w.FS.ReadFile(at); err != nil || string(text) != ApplyNote+"\tgood\tcore/a\n" {
		t.Errorf("rows that can be kept: %q %v", text, err)
	}
	at, err = keep(w.Root, good, ApplyRow{Kind: ApplyNote, Code: "bad", Subject: "core\tb"})
	if err == nil || !strings.HasPrefix(err.Error(), at+` was not written, for a row of it is refused: the row "bad" cannot be printed: `) || strings.Contains(err.Error(), "could not be written") {
		t.Errorf("a refused row: %v", err)
	}
	at, err = keep(w.Root+"/none", good)
	if err == nil || !strings.HasPrefix(err.Error(), at+" could not be written: ") || strings.Contains(err.Error(), "refused") {
		t.Errorf("a write that fails: %v", err)
	}
}

// A judgment that cannot be a line of the decisions is found before any question of the report is kept.
func TestPullClassifyRefusesAJudgment(t *testing.T) {
	basetest.Beside(t)
	w, p, d, head := keyWorld(t)
	put(t, p.Root(), ReportRel, "FILE: core/a\n- id: a1\nbucket: conflict\naction: blend\nFILE: core/b\n- id: b1\tx\nconfirmation_kind: judgment\n")
	made, err := pullClassifyTaken(&pullRun{W: w, Proj: p, GitDir: p.Root() + "/.git"}, d, head)
	rows, lerr := KeyLedgerRead(p)
	if err == nil || lerr != nil || len(rows) != 0 || !strings.Contains(err.Error(), ReportRel+": the block ") {
		t.Errorf("%v %v %v %v", made, err, rows, lerr)
	}
	blocks, err := pullBlocks([]byte("FILE: core/b\r\n- id: b1\r\nconfirmation_kind: judgment\r\n"))
	if err != nil || len(blocks) != 1 || blocks[0] != (pullBlock{Kind: pullJudgment, File: "core/b", ID: "b1"}) {
		t.Errorf("line ends of another system: %q %v", blocks, err)
	}
}

// An apply asks where the project's git directory is once for each stretch in which nothing ran that may have moved it, and always
// after a hook of its checkout and a receipt of the ledger. Its end asks anew. That the other commands end the answer is held by
// TestProjForgetsWhereItIs and TestProgramsOfAReleaseEndWhereItIs.
func TestPullApplyAsksAnewAfterTheProjectRan(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.t = t
	k.at(k.from, k.b)
	put(t, k.w.Root, LedgerFile, "## PC-S1-ONE\n\n- verify: sh : \"$THEIRS\"; exit 1\n")
	k.commit()
	const asks, checkout, receipt = "asks", "CHECKOUT", "RECEIPT"
	may := []string{"add", "commit", "diff", "diff-index", "read-tree", "rm", "show", "status", "update-index", "worktree"}
	var seen []string
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		what := ""
		switch line := strings.Join(c.Argv, " "); {
		case c.Dir != k.w.Root:
		case line == "git rev-parse --absolute-git-dir":
			what = asks
		case strings.HasPrefix(line, "git checkout "):
			what = checkout
		case strings.HasPrefix(line, "bash -c "):
			what = receipt
		case c.Argv[0] != "git" && c.Argv[0] != "bash":
			what = "program"
		case slices.ContainsFunc(c.Argv[1:], func(a string) bool { return slices.Contains(may, a) || strings.HasPrefix(a, "--path=") }):
			what = strings.Join(c.Argv[1:min(4, len(c.Argv))], " ")
		}
		if n := len(seen); what != "" && (what != receipt || n == 0 || seen[n-1] != receipt) { // receipts in a row are one
			seen = append(seen, what)
		}
		return run(c)
	}
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	all := strings.Join(seen, "\n")
	left := false // the end of the step opens the project anew: once, and nothing of the project runs after it
	n, asked, ran := map[string]int{}, false, ""
	for i, what := range seen {
		n[what]++
		switch what {
		case asks:
			if asked && !left {
				left = true
			} else if asked {
				t.Errorf("asked again at %d, and nothing ran since the last time:\n%s", i, all)
			}
			asked, ran = true, ""
		case checkout, receipt:
			if ran != "" {
				t.Errorf("not asked between the %s and the %s at %d:\n%s", ran, what, i, all)
			}
			asked, ran = false, what
			if left {
				t.Errorf("asked again ahead of the %s at %d, and nothing ran since the last time:\n%s", what, i, all)
			}
		default:
			asked = false
		}
	}
	if !left {
		t.Errorf("the end did not ask anew:\n%s", all)
	}
	if ran != "" {
		t.Errorf("not asked after the last %s:\n%s", ran, all)
	}
	if n[checkout] != 1 || n[receipt] < 2 {
		t.Errorf("the apply did not go as this test needs it:\n%s", all)
	}
}
