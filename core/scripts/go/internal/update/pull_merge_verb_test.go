package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPullMergeStep(t *testing.T) {
	basetest.Beside(t)
	const core = "core/skills/ai-dlc/"
	w, c, refs := classifyPairToChange(t, basetest.BetweenRuns, classifyFiles{core + "steps/a.md": applyMergeCore[0], core + "s.md": "## Rule\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n\n## Ru\rle\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n"},
		classifyFiles{core + "steps/a.md": applyMergeCore[1]}, classifyFiles{"mine.md": "head\n", "pulled.md": "head\n", ".claude/x": ""})
	from, err := refs.Dist.Commit(refs.Base)
	must(t, err)
	theirs, err := refs.Dist.Commit(refs.Theirs)
	must(t, err)
	pullStamp(t, w.Root, "commit: "+from, "upstream: "+refs.Dist.dir)
	head := func(shadows string) string { return applyMergeHead(refs, shadows) }
	put(t, w.Root, applyMergeAt, head("steps/a.md#One")+"committed\n")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "project")
	if r, out, errOut := pullRan(c, func() base.Result { return PullResolve(w, []string{theirs}) }); r.Exit != 0 {
		t.Fatal(out, errOut)
	}
	p, gitDir, err := pullProject(w)
	must(t, err)
	writes := filepath.Join(gitDir, "ai-dlc-pull/pull-writes")
	merge := func(args ...string) (base.Result, string, string) {
		t.Helper()
		return pullProgram(w, c, func(w base.World) base.Result {
			return pullMergeStep(w, args, func(base.World, string, string) ([]string, error) { return nil, nil })
		})
	}
	read := func(at string) string {
		t.Helper()
		b, err := os.ReadFile(at)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	clean, conflict := "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta\n", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n"
	lay := func(shadows, body string) { t.Helper(); put(t, w.Root, applyMergeAt, head(shadows)+body) }

	// Before the first apply of theirs: merged, and no record is made.
	put(t, w.Root, "mine.md", "mine\n")
	lay("steps/a.md#One", clean)
	r, out, errOut := merge(from, theirs, applyMergeAt)
	if r.Exit != 0 || out != "DECIDE override-drift "+applyMergeAt+" merged\n" || read(writes) != "" {
		t.Errorf("before an apply: %+v %q %q %q", r, out, errOut, read(writes))
	}
	blob, err := pullHeld(p, applyMergeAt)
	must(t, err)
	row := "override-drift\t" + applyMergeAt + "\t" + blob + "\tscript\tmerged\tpull merge: clean 3-way merge\n"
	decided := filepath.Join(w.Root, KeyDecisionsRel)
	if got := read(decided); got != ApplyDecisionHead+"\n"+row {
		t.Errorf("the decision: %q", got)
	}

	// The snapshot of the first apply holds the operator's side of that override, and not the merge.
	take := func() (side, errOut string) {
		_, _, errOut = pullProgram(w, c, func(w base.World) base.Result {
			r, err := pullStart(w, true)
			if err == nil {
				_, err = pullApplySnapshot(r, pullPair{root: w.Root, dist: refs.Dist.dir, from: from, theirs: theirs}, false, func(base.World, string, string) ([]string, error) { return nil, nil }, "again")
			}
			return pullStop(w, "snapshot", err)
		})
		return read(filepath.Join(gitDir, "ai-dlc-pull/dirty-snapshot.overrides")), errOut
	}
	putSide, errOut := take()
	ours := git(t, w, w.Root, "rev-parse", "HEAD:"+applyMergeAt)
	if !strings.HasSuffix(putSide, "\n"+applyMergeAt+"\ttaken\t"+ours+"\n") {
		t.Errorf("the overrides of the snapshot: %q %q", putSide, errOut)
	}
	took, _, err := pullRunsSnapshot(w, gitDir)
	must(t, err)
	for _, row := range took.Rows {
		if text := ""; row.Path == applyMergeAt {
			text = git(t, w, w.Root, "cat-file", "-p", row.Work)
			if text != strings.TrimSuffix(head("steps/a.md#One")+clean, "\n") {
				t.Errorf("the operator's side: %q", text)
			}
		}
	}
	// Git wrote the committed version again after the merge: what is changed now is all the operator's.
	for _, f := range []string{"dirty-snapshot", "dirty-snapshot.overrides"} {
		must(t, os.Remove(filepath.Join(gitDir, "ai-dlc-pull", f)))
	}
	git(t, w, w.Root, "checkout", "--", applyMergeAt)
	lay("steps/a.md#One", "all other words\n")
	if side, errOut := take(); !strings.HasSuffix(side, "\n"+applyMergeAt+"\tleft\t"+ours+"\n") {
		t.Errorf("the overrides once the merge is undone: %q %q", side, errOut)
	}
	rows, err := pullStatusNow(p, true)
	must(t, err)
	put(t, gitDir, "ai-dlc-pull/dirty-snapshot", string(pullSnapshotFormat(pullSnapshot{Theirs: theirs, Run: "run-1-1", Rows: rows})))
	put(t, w.Root, "pulled.md", "theirs\n")
	held, err := pullHeld(p, "pulled.md")
	must(t, err)
	record := string(pullWritesFormat(pullWrites{Theirs: theirs, Rows: []pullWrite{{"pulled.md", held}}}))
	put(t, w.Root, "pulled.md", "by hand\n")

	for _, x := range []struct {
		name, shadows, body string
		exit                int
		last, says          string
		wrote               bool
	}{
		{"merged", "steps/a.md#One", clean, 0, "DECIDE override-drift " + applyMergeAt + " merged", "", true},
		{"conflict", "steps/a.md#One", conflict, 1, "PENDING merge conflict", "DECIDE conflict-hunk " + applyMergeAt + " pending\n", true},
		{"a pointer", "s.md#Rule", "x\n", 1, "PENDING merge pointer-stub", "only points to", false},
		{"cannot be merged", "steps/a.md#Three", "x\n", 1, "REFUSED readopt-override rc=1", "#Three is no heading", false},
		{"cannot be merged, a heading with a carriage return", "steps/a.md#Th\rree", "x\n", 1, "REFUSED readopt-override rc=1", `#"Th\rree" is no heading`, false},
		{"cannot be merged, a heading with a tab", "steps/a.md#Th\tree", "x\n", 1, "REFUSED readopt-override rc=1", `"| #Th\tree is no heading in `, false},
		{"a pointer under a heading with a tab", "s.md#Ru\tle", "x\n", 1, "PENDING merge pointer-stub", `#Ru\tle (s.md) at `, false},
		{"a pointer under a heading with a carriage return", "s.md#Ru\rle", "x\n", 1, "PENDING merge pointer-stub", `#"Ru\rle" (s.md) at `, false},
	} {
		put(t, gitDir, "ai-dlc-pull/pull-writes", record)
		must(t, os.RemoveAll(filepath.Join(gitDir, "ai-dlc-pull/pull-writes.rerecorded")))
		lay(x.shadows, x.body)
		r, out, errOut := merge(from, theirs, applyMergeAt)
		if r.Exit != x.exit || !strings.HasSuffix(out, x.last+"\n") || !strings.Contains(out, x.says) || (read(filepath.Join(w.Root, applyMergeAt)) != head(x.shadows)+x.body) != x.wrote {
			t.Errorf("%s: %+v %q %q", x.name, r, out, errOut)
		}
		// Whatever the answer, what changed before the step is told of, and the record is of the files as they are left.
		if !strings.Contains(out, "NOTE pull-writes-absorbed pulled.md recorded "+held+" now ") || !strings.Contains(read(writes+".rerecorded"), "\npulled.md\tmerge\n") {
			t.Errorf("%s: what was absorbed: %q %q", x.name, out, read(writes+".rerecorded"))
		}
		now, err := pullHeld(p, "pulled.md")
		must(t, err)
		if got := read(writes); !strings.Contains(got, "\npulled.md\t"+now+"\n") || strings.Contains(got, "mine.md") {
			t.Errorf("%s: the record: %q", x.name, got)
		}
		if x.name == "conflict" {
			text := read(filepath.Join(w.Root, applyMergeAt))
			line := strings.Count(text[:strings.Index(text, "<<<<<<< ")], "\n") + 1
			if want := fmt.Sprintf(" from %s:%d on.", applyMergeAt, line); !strings.Contains(errOut, want) {
				t.Errorf("where the conflict is: %q, not %q", errOut, want)
			}
		}
	}
	if got := read(decided); strings.Count(got, "\tmerged\t") != 1 {
		t.Errorf("a decision made twice: %q", got)
	}

	// Another pull's record, not delivered, stays as it is, though the snapshot is of this one and its apply has run.
	other := strings.Replace(record, theirs, from, 1)
	put(t, gitDir, "ai-dlc-pull/pull-writes", other)
	put(t, gitDir, "ai-dlc-pull/"+took.Run+"/apply.out", "")
	lay("steps/a.md#One", clean)
	if r, out, _ := merge(from, theirs, applyMergeAt); r.Exit != 0 || strings.Contains(out, "absorbed") || read(writes) != other {
		t.Errorf("another pull's record: %+v %q %q", r, out, read(writes))
	}
	// Once that one is delivered, this one's takes its place, and tells nothing of what changed since.
	put(t, gitDir, "ai-dlc-pull/pull-writes.delivered", from+"\n")
	lay("steps/a.md#One", clean)
	if r, out, _ := merge(from, theirs, applyMergeAt); r.Exit != 0 || strings.Contains(out, "absorbed") || !strings.Contains(out, "NOTE pull-writes-unrecorded ") || !strings.HasPrefix(read(writes), "ai-dlc-pull-writes 1 "+theirs+"\n") {
		t.Errorf("a delivered pull's record: %+v %q %q", r, out, read(writes))
	}

	// Nothing is written where the records or the file cannot be judged.
	refuses := func(name string, exit int, last string, args ...string) {
		t.Helper()
		was, recorded := read(filepath.Join(w.Root, applyMergeAt)), read(writes)
		r, out, errOut := merge(args...)
		if r.Exit != exit || !strings.HasSuffix(out, last) || read(filepath.Join(w.Root, applyMergeAt)) != was || read(writes) != recorded {
			t.Errorf("%s: %+v %q %q", name, r, out, errOut)
		}
	}
	lay("steps/a.md#One", clean)
	refuses("a file that is no override", 2, "REFUSED readopt-override rc=2\n", from, theirs, "mine.md")
	refuses("no override named", 2, "", from, theirs)
	refuses("a branch for theirs", 2, "REFUSED merge theirs-not-full-id rc=2\n", from, "HEAD", applyMergeAt)
	put(t, w.Root, KeyDecisionsRel, "junk\n")
	refuses("damaged decisions", 2, "REFUSED merge records rc=2\n", from, theirs, applyMergeAt)
	must(t, os.Remove(decided))
	put(t, gitDir, "ai-dlc-pull/pull-writes", "junk\n")
	refuses("a damaged record", 2, "REFUSED merge records rc=2\n", from, theirs, applyMergeAt)
}

func TestPullDecisionsAdd(t *testing.T) {
	d := ApplyDecision{"k", "p", "-", "script", "v", "e"}
	line, err := ApplyDecisionLine(d)
	must(t, err)
	for text, want := range map[string]string{"": ApplyDecisionHead + "\n" + line + "\n", ApplyDecisionHead: ApplyDecisionHead + "\n" + line + "\n",
		ApplyDecisionHead + "\n" + line: ApplyDecisionHead + "\n" + line + "\n", "junk\n": ""} {
		if got, err := pullDecisionsAdd([]byte(text), []ApplyDecision{d, d}); string(got) != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q %v", text, got, err)
		}
	}
}
