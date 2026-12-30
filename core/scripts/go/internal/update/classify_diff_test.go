package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// classifyFence is a document of derived blocks: each pair a command and its recorded output.
func classifyFence(pairs ...string) string {
	var b strings.Builder
	for i := 0; i < len(pairs); i += 2 {
		b.WriteString("```derived\n$ " + pairs[i] + "\n" + pairs[i+1] + "```\n")
	}
	return b.String()
}

const classifyRulePath = ".claude/rules/x.md"

// classifyPulled is a project that holds the base release in its history and theirs in its files, with one record of
// each outcome. Nothing of the pull is committed.
type classifyPulled struct {
	w     base.World
	c     *basetest.Control
	r     ClassifyRefs
	first string // the project's commit with the base release
}

// classifyPulledState is that project and its release, prepared once for the tests that begin from them.
type classifyPulledState struct {
	made  *basetest.Prepared
	first string // written while it is made
}

func classifyPulledMade(more classifyFiles, then ...func(m *basetest.Making, first string)) *classifyPulledState {
	s := &classifyPulledState{}
	s.made = basetest.Prepare(func(m *basetest.Making) error {
		dist := m.Place("release")
		must(preparing{}, os.Mkdir(dist, 0o755))
		gitMade(m.World, dist, "init", "-q", "-b", "main")
		s.first = classifyPulledLay(preparing{}, m.World, dist, classifyLiveSchema(preparing{}), more)
		for _, f := range then {
			f(m, s.first)
		}
		return nil
	}, basetest.Installed())
	return s
}

var (
	classifyPulledPlain = classifyPulledMade(nil)
	classifyPulledGit   = classifyPulledMade(classifyFiles{classifyOut + "git.md": classifyFence("git grep -c alpha -- "+classifyRulePath, classifyRulePath+":2\n")}) // one record asks git
	// classifyPulledBefore has beside it a worktree of the project's commit with the base release (before).
	classifyPulledBefore = classifyPulledMade(nil, func(m *basetest.Making, first string) { classifyTree(m.World, m.Place("before"), first) })
	// classifyPulledOthers has two worktrees of other runs; the files of the second are not where git lists them, as in another container.
	classifyPulledOthers = classifyPulledMade(nil, func(m *basetest.Making, first string) {
		classifyTree(m.World, filepath.Join(m.Place("ai-dlc-classify.999999.1"), "base"), first)
		gone := m.Place("ai-dlc-classify.999998.1")
		classifyTree(m.World, filepath.Join(gone, "ai-dlc-classify.1f"), first)
		must(preparing{}, os.Rename(gone, m.Place("ai-dlc-classify.999998.1.away")))
	})
)

// classifyTree has git make a worktree of the commit at, for a preparation.
func classifyTree(w base.World, path, at string) {
	gitMade(w, w.Root, "worktree", "add", "-q", "--detach", path, at)
}

// copied is a copy for a test that changes no repository with git.
func (s *classifyPulledState) copied(t *testing.T) classifyPulled {
	t.Helper()
	w, c, places := s.made.Copy(t)
	return classifyPulled{w, c, classifyPulledRefs(t, w, places["release"]), s.first}
}

// copiedToChange is a copy for a test that does.
func (s *classifyPulledState) copiedToChange(t *testing.T, why basetest.WhyChange) classifyPulled {
	t.Helper()
	w, c, places := s.made.CopyToChange(t, why)
	return classifyPulled{w, c, classifyPulledRefs(t, w, places["release"]), s.first}
}

func classifyPulledRefs(t *testing.T, w base.World, dist string) ClassifyRefs {
	t.Helper()
	r, err := ClassifyOpen(w, dist, "HEAD~1", "HEAD", w.Root)
	must(t, err)
	return r
}

func classifyLiveSchema(t testing.TB) string {
	t.Helper()
	schema, err := os.ReadFile("../../../../schemas/sprint-status.json")
	must(t, err)
	return string(schema)
}

// newClassifyPulled is that project with files of the test's own beside the records; with none it is a copy.
func newClassifyPulled(t *testing.T, more classifyFiles) classifyPulled {
	t.Helper()
	if len(more) == 0 {
		return classifyPulledPlain.copied(t)
	}
	return newClassifyPulledOf(t, classifyLiveSchema(t), more)
}

// newClassifyPulledOf is that project with a text for the schema of the sprint's file, for the one test that begins from it.
func newClassifyPulledOf(t *testing.T, schema string, more classifyFiles) classifyPulled {
	t.Helper()
	w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	dist := basetest.EmptyAtToChange(t, w, filepath.Join(t.TempDir(), "release"), basetest.OnlyThisTest)
	first := classifyPulledLay(t, w, dist, schema, more)
	return classifyPulled{w, c, classifyPulledRefs(t, w, dist), first}
}

// classifyPulledLay lays the two releases in dist and the project in w's root, both empty repositories. It is the one maker of the state, for a preparation
// and for a test, and gives the project's commit. The days are fixed: the ids are the same in every run.
func classifyPulledLay(t testing.TB, w base.World, dist, schema string, more classifyFiles) (first string) {
	t.Helper()
	// The shell asks these two of the release for the scope of a record; the real ones start python3.
	const scope = "#!/bin/bash\n# SHIFTED\nif [ \"$1\" = --scope ]; then echo LIVING; else sed 's/^/LIVING\t/'; fi\n"
	const pulled = "gamma\none\nalpha\nnew\nbeta\n"
	from := classifyFiles{
		"core/rules/x.md": "one\nalpha\nalpha two\nbeta\n", "core/rules/y.md": "same\n",
		"core/scripts/check-owed-derivations.sh": scope, "core/scripts/sprint-status.sh": "exit 1\n", "core/schemas/sprint-status.json": schema,
	}
	project := classifyFiles{
		classifyRulePath: from["core/rules/x.md"], ".claude/rules/y.md": "same\n", ".claude/schemas/sprint-status.json": schema,
		"scripts/ai-dlc/check-owed-derivations.sh": scope, ".gitignore": "*.log\n", "data/a.txt": "alpha\n", "mixed/a.txt": "alpha\n",
		classifyOut + "a.md": classifyFence(
			"grep -c alpha "+classifyRulePath, "2\n", // broken
			"grep -n beta "+classifyRulePath, "4:beta\n", // its line moved
			"grep -c gamma "+classifyRulePath, "1\n", // repaired
			"grep -c one "+classifyRulePath, "7\n", // stale before and after
			"grep -c beta "+classifyRulePath, "1\n",
			"rm "+classifyRulePath, "",
		),
		classifyOut + "b.md": classifyFence(
			"grep -rl alpha data", "data/a.txt\n", // an ignored file adds a line
			"grep -rc alpha mixed "+classifyRulePath, "mixed/a.txt:1\n"+classifyRulePath+":2\n", // so it does here, and the pull changes another
			"sed -n 1p .claude/rules/y.md", "same\n",
		),
		classifyOut + "none.md": "no block\n",
	}
	maps.Copy(project, more)
	run := func(dir string, args ...string) string {
		t.Helper()
		const day = "2026-01-02T03:04:05Z"
		out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...),
			Env: []string{"GIT_AUTHOR_DATE=" + day, "GIT_COMMITTER_DATE=" + day}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: exit %d %v\n%s", args, out.Exit, out.Err, out.Stderr)
		}
		return strings.TrimSuffix(string(out.Stdout), "\n")
	}
	commit := func(dir, message string, files classifyFiles) string {
		t.Helper()
		for name, text := range files {
			put(t, dir, name, text)
		}
		run(dir, "add", "-A")
		run(dir, "commit", "-qm", message)
		return run(dir, "rev-parse", "HEAD")
	}
	stamped := commit(dist, "base", from)
	commit(dist, "theirs", classifyFiles{"core/rules/x.md": pulled})
	project[StampRel] = "version: 1.0.0\ncommit: " + stamped + "\n"
	first = commit(w.Root, "the base release", project)
	for name, text := range map[string]string{classifyRulePath: pulled, "data/b.log": "alpha\n", "mixed/b.log": "alpha\n", "docs/note.txt": "x"} {
		put(t, w.Root, name, text)
	}
	return first
}

func classifyDiffLines(rep ClassifyDiffReport) (rows []string) {
	for _, r := range rep.Rows {
		rows = append(rows, fmt.Sprintf("%s\t%s:%d\tbase=%s consumer=%s", r.Status, r.File, r.Line, r.Before, r.After))
	}
	return rows
}

func classifyNotes(rep ClassifyDiffReport, reason string) (out []string) {
	for _, n := range rep.Notes {
		if n.Reason == reason {
			out = append(out, n.Subject)
		}
	}
	return out
}

func classifyOwedOf(t *testing.T, w base.World) string {
	t.Helper()
	text, err := os.ReadFile(record.OwedPath(w))
	if errors.Is(err, os.ErrNotExist) {
		return "absent"
	}
	must(t, err)
	return string(text)
}

// This engine on the project the deleted shell engine was asked about: the rows, the end and the record are the recorded ones.
// The project is laid with the schema of that day, not the live one.
func TestClassifyDifferentialAgainstRecordedAnswers(t *testing.T) {
	basetest.Beside(t)
	p := newClassifyPulledOf(t, classifyOldText(t, "sprint-status.json"), nil)
	owed := record.OwedPath(p.w)
	dist, root := p.r.Dist.Dir(), p.w.Root
	out := classifyRecorded(t, 1).of(t, dist, root).ask(t, "LC_ALL=C", root, "derivation-differential.sh", dist, p.r.Base, root, p.r.Theirs, "--record-owed", owed, "--log-name", "log")
	var shell []string
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		status, _, _ := strings.Cut(line, "\t")
		if strings.Contains("NEWLY-FAILING LINE-SHIFTED NEWLY-PASSING STALE-BOTH UNASSESSABLE", status) && status != "" {
			row, _, _ := strings.Cut(line, "  $ ")
			shell = append(shell, row)
		}
	}
	slices.SortFunc(shell, func(a, b string) int { return strings.Compare(a[strings.Index(a, "\t"):], b[strings.Index(b, "\t"):]) })
	want := []string{
		"NEWLY-FAILING\t" + classifyOut + "a.md:2\tbase=PASS consumer=STALE", "LINE-SHIFTED\t" + classifyOut + "a.md:6\tbase=PASS consumer=STALE",
		"NEWLY-PASSING\t" + classifyOut + "a.md:10\tbase=STALE consumer=PASS", "STALE-BOTH\t" + classifyOut + "a.md:14\tbase=STALE consumer=STALE",
		"UNASSESSABLE\t" + classifyOut + "a.md:22\tbase=ALLOWLIST consumer=ALLOWLIST", "STALE-BOTH\t" + classifyOut + "b.md:2\tbase=STALE consumer=STALE",
		"NEWLY-FAILING\t" + classifyOut + "b.md:6\tbase=PASS consumer=STALE",
	}
	inOrder := slices.Clone(want)
	slices.SortFunc(inOrder, func(a, b string) int { return strings.Compare(a[strings.Index(a, "\t"):], b[strings.Index(b, "\t"):]) })
	if out.Exit != 1 || !slices.Equal(shell, inOrder) {
		t.Fatalf("the shell: exit %d\n%s\n%s", out.Exit, out.Stdout, out.Stderr)
	}
	record1 := string(out.Stderr) // the record it wrote

	rep, err := ClassifyDifferential(p.w, p.r, ClassifyDiffOptions{Record: true, LogName: "log"})
	must(t, err)
	if got := classifyDiffLines(rep); rep.Outcome != ClassifyDiffBroken || !slices.Equal(got, want) {
		t.Errorf("%s\n%s", rep.Outcome, strings.Join(got, "\n"))
	}
	if got := classifyOwedOf(t, p.w); got != record1 || strings.Count(got, "\n") != 3 {
		t.Errorf("the record:\n%s\nthe shell's:\n%s", got, record1)
	}
	if got := classifyNotes(rep, "uncommitted"); !slices.Equal(got, []string{"docs/"}) {
		t.Errorf("uncommitted: %q", got)
	}

	// The same pull again writes nothing twice, also after a record that lost its last newline.
	have := strings.TrimSuffix(record1, "\n")
	have = have[:strings.LastIndex(have, "\n")]
	for _, id := range []string{p.r.Base, p.r.Theirs} { // the shell wrote a range as it was typed
		have = strings.ReplaceAll(have, id, id[:9])
	}
	want1 := have + record1[strings.LastIndex(strings.TrimSuffix(record1, "\n"), "\n"):]
	must(t, os.WriteFile(owed, []byte(have), 0o644))
	rep, err = ClassifyDifferential(p.w, p.r, ClassifyDiffOptions{Record: true, LogName: "log"})
	must(t, err)
	if got := classifyNotes(rep, "uncommitted"); !slices.Equal(got, []string{"docs/"}) { // not the record, the one file of a new directory
		t.Errorf("uncommitted, with a record: %q", got)
	}
	if got := classifyOwedOf(t, p.w); got != want1 || len(classifyNotes(rep, "recorded")) != 1 {
		t.Errorf("written again:\n%s", got)
	}
	if left := git(t, p.w, p.w.Root, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
		t.Errorf("a worktree is left:\n%s", left)
	}

	// A pull the record names by a commit git cannot read may be this one, so nothing is written beside it.
	damaged := strings.Repeat("ab", 20)
	put(t, dist, ".git/objects/"+damaged[:2]+"/"+damaged[2:], "x")
	have = strings.Replace(want1, p.r.Theirs, damaged, 1)
	must(t, os.WriteFile(owed, []byte(have), 0o644))
	rep, err = ClassifyDifferential(p.w, p.r, ClassifyDiffOptions{Record: true, LogName: "log"})
	if err == nil || rep.Outcome != ClassifyDiffRefused || !strings.Contains(err.Error(), "could not be told") || have == want1 || classifyOwedOf(t, p.w) != have {
		t.Errorf("a pull git cannot read: %+v %v", rep, err)
	}
}

func TestClassifyDifferentialTrees(t *testing.T) {
	basetest.Beside(t)
	p := classifyPulledBefore.copiedToChange(t, basetest.BetweenRuns)
	r := p.r
	owed := record.OwedPath(p.w)

	other := filepath.Join(filepath.Dir(p.w.Root), "before")
	rep, err := ClassifyDifferential(p.w, r, ClassifyDiffOptions{BaseRoot: other})
	must(t, err)
	// Only records that name a changed file; and nothing is laid into a tree that was given.
	if got := strings.Join(classifyDiffLines(rep), "\n"); !strings.Contains(got, "NEWLY-FAILING\t"+classifyOut+"b.md:2\t") || classifyOwedOf(t, p.w) != "absent" {
		t.Errorf("a given tree:\n%s", got)
	}
	if _, err := os.Stat(other + "/data/b.log"); err == nil {
		t.Error("the given tree was written to")
	}

	refused := func(name, cause string, r ClassifyRefs, o ClassifyDiffOptions) {
		t.Helper()
		rep, err := ClassifyDifferential(p.w, r, o)
		if err == nil || rep.Outcome != ClassifyDiffRefused || rep.Cause != cause || classifyOwedOf(t, p.w) != "absent" {
			t.Errorf("%s: %s %q (%v), record %q", name, rep.Outcome, rep.Cause, err, classifyOwedOf(t, p.w))
		}
	}
	stamp := func(text string) { put(t, other, StampRel, text) }
	stamp("version: 2\ncommit: " + r.Theirs + "\n")
	refused("a tree of another release", "base-root", r, ClassifyDiffOptions{BaseRoot: other, Record: true})
	stamp("version: 2\ncommit: " + r.Base + "\nskill_commit: " + r.Theirs + "\n")
	refused("an update tool past the base", "base-root", r, ClassifyDiffOptions{BaseRoot: other, Record: true})
	stamp("version: 2\ncommit: " + r.Base + "\nskill_commit:\n")
	refused("an update tool with no commit", "base-root", r, ClassifyDiffOptions{BaseRoot: other, Record: true})
	stamp("version: 2\ncommit: " + r.Base + "\n")
	for _, f := range []string{classifyRulePath, ".claude/rules/y.md", "data/a.txt", "mixed/a.txt"} {
		put(t, other, f, "another project's\n")
	}
	refused("a tree where nothing reproduces", "base-root", r, ClassifyDiffOptions{BaseRoot: other, Record: true})
	refused("no such tree", "base-root", r, ClassifyDiffOptions{BaseRoot: other + "x", Record: true})
	refused("the project itself", "control", r, ClassifyDiffOptions{BaseRoot: p.w.Root, Record: true})
	refused("a log's name", "usage", r, ClassifyDiffOptions{Record: true, LogName: "a/b"})
	put(t, other, classifyRulePath, "gamma\none\nalpha\nnew\nbeta\n")
	must(t, os.Chmod(filepath.Join(other, classifyRulePath), 0o755))
	refused("a tree that differs in a mode alone", "control", r, ClassifyDiffOptions{BaseRoot: other, Record: true})
	back := r
	back.Base, back.Theirs = r.Theirs, r.Base
	refused("a base no commit is stamped with", "base-root", back, ClassifyDiffOptions{Record: true})
	same := r
	same.Theirs = r.Base
	refused("a pull that changes nothing", "join", same, ClassifyDiffOptions{})

	put(t, p.w.Root, classifyOut+"odd.md", classifyFence(`printf '\377'`, "x\n"))
	refused("a command that ends without a verdict in both trees", "unrun", r, ClassifyDiffOptions{Record: true})
	must(t, os.Remove(filepath.Join(p.w.Root, classifyOut+"odd.md")))
	must(t, os.Rename(filepath.Join(p.w.Root, "_bmad-output"), filepath.Join(p.w.Root, "records")))
	must(t, os.Symlink("records", filepath.Join(p.w.Root, "_bmad-output")))
	refused("records behind a link", "corpus", r, ClassifyDiffOptions{Record: true})
	must(t, os.Remove(filepath.Join(p.w.Root, "_bmad-output")))
	must(t, os.Rename(filepath.Join(p.w.Root, "records"), filepath.Join(p.w.Root, "_bmad-output")))
	shut := filepath.Join(p.w.Root, classifyOut+"none.md")
	must(t, os.Chmod(shut, 0))
	refused("a record that cannot be read", "join", r, ClassifyDiffOptions{Record: true})
	must(t, os.Chmod(shut, 0o644))
	const schema = ".claude/schemas/sprint-status.json"
	kept, err := os.ReadFile(filepath.Join(p.w.Root, schema))
	must(t, err)
	put(t, p.w.Root, schema, "x")
	refused("a sprint that cannot be told", "scope", r, ClassifyDiffOptions{Record: true})
	put(t, p.w.Root, schema, string(kept))

	run := p.w.Run
	late := p.w
	late.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " ")+string(c.Stdin), "grep -c alpha") {
			p.c.Advance(classifyDeriveLimit + time.Second)
		}
		return run(c)
	}
	rep, err = ClassifyDifferential(late, r, ClassifyDiffOptions{Record: true})
	if err == nil || rep.Cause != "time-limit" || !strings.Contains(rep.Text, "Run it again") || classifyOwedOf(t, p.w) != "absent" {
		t.Errorf("past the limit: %+v %v", rep, err)
	}

	// Git may run a hook of the project while the comparison runs. One that broke the git directory leaves the record no place for its lock.
	head := filepath.Join(p.w.Root, ".git/HEAD")
	broken, hooked := r, p.w
	hooked.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "worktree list") {
			must(t, os.Rename(head, head+".away"))
		}
		return run(c)
	}
	broken.Proj, err = ProjOpen(hooked, p.w.Root)
	must(t, err)
	_, err = broken.Proj.OwnGit()
	must(t, err)
	rep, err = ClassifyDifferential(p.w, broken, ClassifyDiffOptions{Record: true})
	must(t, os.Rename(head+".away", head))
	git(t, p.w, p.w.Root, "worktree", "prune") // the comparison could not take its own off git's list
	if err == nil || !strings.Contains(err.Error(), "has no place: ") || classifyOwedOf(t, p.w) != "absent" {
		t.Errorf("a git directory broken on the way: %+v %v, record %q", rep, err, classifyOwedOf(t, p.w))
	}

	// Nothing differs from the base commit but the marker of the pull: no derivation runs, and the record says so.
	git(t, p.w, p.w.Root, "checkout", "-q", p.first, "--", ".")
	for _, f := range []string{"data/b.log", "mixed/b.log", "docs/note.txt"} {
		must(t, os.Remove(filepath.Join(p.w.Root, f)))
	}
	put(t, p.w.Root, KeyApplyingRel, "x")
	rep, err = ClassifyDifferential(p.w, r, ClassifyDiffOptions{Record: true})
	must(t, err)
	if rep.Outcome != ClassifyDiffNone || len(classifyNotes(rep, "unmoved")) != 1 || classifyOwedOf(t, p.w) != "" {
		t.Errorf("unmoved: %+v, record %q", rep, classifyOwedOf(t, p.w))
	}
	put(t, p.w.Root, "stray.log", "x")
	rep, err = ClassifyDifferential(p.w, r, ClassifyDiffOptions{Record: true})
	must(t, err)
	if rep.Outcome != ClassifyDiffNone || len(classifyNotes(rep, "unmoved")) != 0 || len(classifyNotes(rep, "control")) != 1 {
		t.Errorf("an ignored file is a difference: %+v", rep)
	}
	must(t, os.Remove(owed))
}

// A signal while the derivations run: what this run made goes, what others left stays and is named by the next, with
// no command that takes it away, whether its files are here or not.
func TestClassifyDifferentialStopped(t *testing.T) {
	basetest.Beside(t)
	p := classifyPulledOthers.copied(t) // with two worktrees of other runs
	theirs := filepath.Join(filepath.Dir(p.w.Root), "ai-dlc-classify.999999.1", "base")
	gone := filepath.Join(filepath.Dir(p.w.Root), "ai-dlc-classify.999998.1", "ai-dlc-classify.1f")
	w := p.w
	var mu sync.Mutex
	var exits []func(base.World)
	w.AtExit = func(f func(base.World)) { mu.Lock(); exits = append(exits, f); mu.Unlock() }
	stopped := false
	func() {
		defer func() { _ = recover() }()
		w.Run = func(c base.Cmd) base.Out {
			if strings.Contains(strings.Join(c.Argv, " "), "worktree add") {
				p.w.Run(c)
				stopped = true
				panic("a signal")
			}
			return p.w.Run(c)
		}
		r, err := ClassifyOpen(w, p.r.Dist.Dir(), p.r.Base, p.r.Theirs, p.w.Root)
		must(t, err)
		_, _ = ClassifyDifferential(w, r, ClassifyDiffOptions{Record: true})
	}()
	left := func() string { return git(t, p.w, p.w.Root, "worktree", "list", "--porcelain") }
	if !stopped || strings.Count(left(), "worktree ") != 4 {
		t.Fatalf("the run was not stopped with its worktree there:\n%s", left())
	}
	for _, f := range slices.Backward(exits) {
		f(p.w)
	}
	if got := left(); strings.Count(got, "worktree ") != 3 || !strings.Contains(got, theirs) || !strings.Contains(got, gone) {
		t.Errorf("left:\n%s", got)
	}
	if classifyOwedOf(t, p.w) != "absent" {
		t.Error("a stopped run left a record")
	}
	rep, err := ClassifyDifferential(p.w, p.r, ClassifyDiffOptions{})
	must(t, err)
	said := map[string]bool{} // whether the notice gives a command that takes it away
	for _, n := range rep.Notes {
		if n.Reason == "worktree" {
			said[strings.TrimPrefix(n.Subject, filepath.Dir(p.w.Root)+"/")] = strings.Contains(n.Text, "worktree remove") || strings.Contains(n.Text, "`")
		}
	}
	if want := map[string]bool{"ai-dlc-classify.999999.1/base": false, "ai-dlc-classify.999998.1/ai-dlc-classify.1f": false}; !maps.Equal(said, want) {
		t.Errorf("the worktrees of other runs: %v, want %v", said, want)
	}
}

func TestClassifyOwedNew(t *testing.T) {
	row := func(kind, key, rng, recorded string) record.OwedRow {
		return record.OwedRow{Kind: kind, Key: key, Command: "c\td", Recorded: recorded, Actual: "ab", Range: rng, Log: "l"}
	}
	a, b := row(record.OwedKindOwed, "f:1", "x..y", "1"), row(record.OwedKindShifted, "f:2", "x..y", "12")
	all := a.Text() + "\n" + b.Text() + "\n"
	for _, c := range []struct {
		name, have string
		rows       []record.OwedRow
		want       string
		already    int
	}{
		{"nothing", "", nil, "", 0},
		{"new", "", []record.OwedRow{a, b}, all, 0},
		{"again", all, []record.OwedRow{a, b}, "", 2},
		{"no last newline", a.Text(), []record.OwedRow{a, b}, "\n" + b.Text() + "\n", 1},
		{"a damaged line", "OWED\tx\n" + a.Text() + "\n", []record.OwedRow{a}, "", 1},
		{"the range as it was typed", strings.ReplaceAll(all, "x..y", "x_..y"), []record.OwedRow{a, b}, "", 2},
		{"another pull", all, []record.OwedRow{row(record.OwedKindOwed, "f:1", "y..z", "1")}, row(record.OwedKindOwed, "f:1", "y..z", "1").Text() + "\n", 0},
		{"owed, now printing something else", all, []record.OwedRow{row(record.OwedKindOwed, "f:1", "x..y", "2")}, "", 1},
		{"shifted to another text", all, []record.OwedRow{row(record.OwedKindShifted, "f:2", "x..y", "34")}, row(record.OwedKindShifted, "f:2", "x..y", "34").Text() + "\n", 0},
	} {
		if text, already := classifyOwedNew(c.have, c.rows, func(r string) string { return strings.Replace(r, "x_..", "x..", 1) }); text != c.want || already != c.already {
			t.Errorf("%s: %q, %d already", c.name, text, already)
		}
	}
}

func TestClassifyOperandsAndIgnored(t *testing.T) {
	if got := classifyOperands("grep -c 'a b' \"x/y\" /etc ./z $HOME a*b '' \t| wc"); strings.Join(got, ",") != "grep,a,b,x/y,./z,wc" {
		t.Errorf("operands: %q", got)
	}
	kept := []string{".claude/", "CLAUDE.md"}
	for _, c := range []struct{ status, want, why string }{
		{"!! a.log\x00 M b\x00?? c\x00!! .claude/x\x00!! CLAUDE.md\x00!! CLAUDE.md.log\x00!! d/é\x00", "a.log,CLAUDE.md.log,d/é", ""},
		{"", "", ""},
		{"!! a.log\x00!! dir/\x00", "", "dir/"},
		{"!! ../x\x00", "", "../x"},
		{"!! a/../b\x00", "", "a/../b"},
	} {
		got, why := classifyIgnored(c.status, kept)
		if strings.Join(got, ",") != c.want || (why == "") != (c.why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%q: %q, %s", c.status, got, why)
		}
	}
	got := classifyKeptPlaces([]string{"core/scripts/a.sh", "core/loose.md", "core/unknown-top/x"}, []string{"core/skills/s/SKILL.md"})
	for _, want := range []string{".claude/", classifyOut, "CLAUDE.md", "scripts/ai-dlc/", ".claude/skills/"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is not among the places the pull writes: %q", want, got)
		}
	}
}

// A derivation only one side could judge is told apart from one that broke, whichever side it is.
func TestClassifyDerivedCounts(t *testing.T) {
	of := func(from, into string) classifyDerived {
		return classifyDerived{from: derive.Derivation{Kind: from}, into: derive.Derivation{Kind: into}}
	}
	ran, broke, none := derive.KindReproduced, derive.KindStale, derive.KindUnrun
	for _, c := range []struct {
		from, into string
		unrun      bool
	}{{ran, ran, false}, {ran, broke, false}, {none, none, true}, {none, ran, true}, {broke, none, true}} {
		if _, _, _, unrun := classifyDerivedCounts([]classifyDerived{of(ran, ran), of(c.from, c.into)}); (unrun != nil) != c.unrun {
			t.Errorf("%s, %s: %v", c.from, c.into, unrun)
		}
	}
	if from, into, gone, _ := classifyDerivedCounts([]classifyDerived{of(ran, broke), of(ran, ran), of(derive.KindSuperseded, derive.KindSuperseded)}); from != 2 || into != 1 || gone != 1 {
		t.Errorf("%d %d %d", from, into, gone)
	}
}

// Where a word of a command leads is what the file system says, not what its text looks like.
func TestClassifyInside(t *testing.T) {
	w, _ := basetest.World(t)
	put(t, w.Root, "data/a.txt", "x")
	must(t, os.Symlink(filepath.Dir(w.Root), filepath.Join(w.Root, "out")))
	must(t, os.Symlink("data", filepath.Join(w.Root, "in")))
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	c := &classifyDiffer{w: w, r: ClassifyRefs{Proj: p}}
	for word, want := range map[string]string{
		"data/a.txt": "data/a.txt", "./data//a.txt": "data/a.txt", "data/": "data", "data/../data": "data", "in/a.txt": "data/a.txt",
		".": "", "data/..": "", "..": "", "../x": "", "out": "", "out/x": "", "none/x": "", "data/a.txt/..": "",
	} {
		if got := c.inside(word); got != want {
			t.Errorf("%s: %q, want %q", word, got, want)
		}
	}
}

// classifySame is one of two comparisons that run in processes of their own, as in two containers on one project.
type classifySame struct {
	Root, Dist, Base, Theirs, Tmp, Results string
	Shared                                 bool // one directory for temporary files, else each sees its own at the one path
	Drawn                                  bool // the system gives both the same random bytes
	Second                                 bool
}

const classifySameEnv = "AI_DLC_TEST_CLASSIFY_SAME"

// start runs the comparison in a new test process.
func (s classifySame) start(t *testing.T) {
	t.Helper()
	text, err := json.Marshal(s)
	must(t, err)
	cmd := exec.Command(os.Args[0], "-test.run=^TestClassifyDifferentialSamePath$", "-test.timeout=5m")
	cmd.Dir = t.TempDir()
	cmd.Env = append(basetest.CleanEnv(), classifySameEnv+"="+string(text))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the comparison's process: %v\n%s", err, out)
	}
}

// run is the comparison. The first one stands at its new worktree while the second runs whole.
func (s classifySame) run(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	w.Root, w.Cwd, w.Pid = s.Root, s.Root, 7
	c.SetEnv("TMPDIR", s.Tmp)
	real := base.OSRunEnv(s.Root, basetest.CleanEnv)
	if s.Drawn {
		w.Random = func(b []byte) error { copy(b, "0123456789abcdef"); return nil }
	}
	w.Run = func(k base.Cmd) base.Out {
		out := real(k)
		if i := slices.Index(k.Argv, "add"); s.Second || i < 1 || k.Argv[i-1] != "worktree" {
			return out
		}
		list := func() string {
			return string(real(base.Cmd{Dir: s.Root, Argv: []string{"git", "worktree", "list", "--porcelain"}}).Stdout)
		}
		at, before := k.Argv[len(k.Argv)-2], list()
		if out.Exit != 0 || strings.Count(before, "worktree ") != 2 {
			t.Fatalf("the first has no worktree: %+v\n%s", out, before)
		}
		if !s.Shared {
			must(t, os.Rename(s.Tmp, s.Tmp+".first"))
			must(t, os.Mkdir(s.Tmp, 0o700))
		}
		second := s
		second.Second = true
		second.start(t)
		if !s.Shared {
			must(t, os.Remove(s.Tmp)) // the second left nothing in it
			must(t, os.Rename(s.Tmp+".first", s.Tmp))
		}
		if after := list(); after != before {
			t.Errorf("git listed\n%s\nand after the second comparison\n%s", before, after)
		}
		if text, err := os.ReadFile(filepath.Join(at, classifyRulePath)); err != nil || !strings.HasPrefix(string(text), "one\n") {
			t.Errorf("the first one's worktree after the second comparison: %q %v", text, err)
		}
		return out
	}
	res, out, said := classifyCall(t, w, c, ClassifyDiffVerb, "--dist", s.Dist, "--base", s.Base, "--theirs", s.Theirs)
	name := map[bool]string{true: "second", false: "first"}[s.Second]
	put(t, s.Results, name, fmt.Sprintf("exit %d\n%s%s", res.Exit, out, said))
	if t.Failed() {
		t.Logf("%s:\nexit %d\n%s%s", name, res.Exit, out, said)
	}
}

// Two comparisons of one project by processes of one number, as in two containers: both see what git keeps in the project. Whatever
// becomes of the second, the first one's worktree stays git's, with its files, and its report is the right one: the pull broke a
// derivation that git answers.
func TestClassifyDifferentialSamePath(t *testing.T) {
	if text := os.Getenv(classifySameEnv); text != "" {
		var s classifySame
		must(t, json.Unmarshal([]byte(text), &s))
		s.run(t)
		return
	}
	for _, c := range []struct {
		name          string
		shared, drawn bool
		second        string // how the second's answer begins, and what stands in it
		says          string
	}{
		{"each with its own directory for temporary files", false, false, "exit 1\n", ClassifyDerivedFailing + "\t" + classifyOut + "git.md:2"},
		{"with one directory for temporary files", true, false, "exit 1\n", ClassifyDerivedFailing + "\t" + classifyOut + "git.md:2"},
		{"each with its own, and the same random bytes", false, true, "exit 2\n", "a worktree of "},
		{"with one, and the same random bytes", true, true, "exit 2\n", "could not be made"},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			p := classifyPulledGit.copied(t)
			s := classifySame{Root: p.w.Root, Dist: p.r.Dist.Dir(), Base: p.r.Base, Theirs: p.r.Theirs, Tmp: filepath.Join(t.TempDir(), "tmp"), Results: t.TempDir(), Shared: c.shared, Drawn: c.drawn}
			must(t, os.Mkdir(s.Tmp, 0o700))
			s.start(t)
			first, err := os.ReadFile(filepath.Join(s.Results, "first"))
			must(t, err)
			second, err := os.ReadFile(filepath.Join(s.Results, "second"))
			must(t, err)
			for _, want := range []string{"exit 1\n", ClassifyDerivedFailing + "\t" + classifyOut + "git.md:2", ClassifyDerivedShifted + "\t" + classifyOut + "a.md:6"} {
				if !strings.Contains(string(first), want) {
					t.Errorf("the first does not say %q:\n%s", want, first)
				}
			}
			if !strings.HasPrefix(string(second), c.second) || !strings.Contains(string(second), c.says) {
				t.Errorf("the second does not say %q and %q:\n%s", c.second, c.says, second)
			}
			if left, err := os.ReadDir(s.Tmp); err != nil || len(left) != 0 {
				t.Errorf("left in the directory for temporary files: %v %v", left, err)
			}
			if left := git(t, p.w, p.w.Root, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
				t.Errorf("git still lists a worktree:\n%s", left)
			}
		})
	}
}

// Git that could not make the worktree has taken away what it made of it, so nothing is asked to be removed: a name in its list would
// be another run's. Git that was killed has not, and a hook that failed leaves the worktree whole, so there it is asked.
func TestClassifyDifferentialAddFails(t *testing.T) {
	basetest.Beside(t)
	p := newClassifyPulled(t, classifyFiles{".gitattributes": "data/* filter=x\n"})
	tmp := t.TempDir()
	p.c.SetEnv("TMPDIR", tmp)
	for _, c := range []struct {
		name, smudge, hook string
		killed             bool
		asked              int
	}{
		{"it failed late, in the checkout", "false", "true", false, 0},
		{"it was killed, its entry made and its .git file not", "cat", "true", true, 2}, // git refuses the first time
		{"a hook of git's settings failed, and all of it stands", "cat", "false", false, 1},
	} {
		for key, value := range map[string]string{"smudge": c.smudge, "clean": "cat", "required": "true"} {
			git(t, p.w, p.w.Root, "config", "filter.x."+key, value)
		}
		git(t, p.w, p.w.Root, "config", "hook.x.event", "post-checkout")
		git(t, p.w, p.w.Root, "config", "hook.x.command", c.hook)
		w, asked, added := p.w, 0, false
		w.Run = func(k base.Cmd) base.Out {
			out := p.w.Run(k)
			switch line := strings.Join(k.Argv, " "); {
			case strings.Contains(line, "worktree add"):
				if added = true; (out.Exit == 0) != c.killed {
					t.Errorf("%s: %+v", c.name, out)
				}
				if c.killed {
					must(t, os.Remove(filepath.Join(k.Argv[len(k.Argv)-2], ".git")))
					out.Exit = 137
				}
			case strings.Contains(line, "worktree remove"):
				asked++
			}
			return out
		}
		res, out, _ := classifyCall(t, w, p.c, ClassifyDiffVerb, "--dist", p.r.Dist.Dir(), "--base", p.r.Base, "--theirs", p.r.Theirs)
		if !added || res.Exit != 2 || !strings.Contains(out, "could not be made") || asked != c.asked {
			t.Errorf("%s: a removal asked for %d times, want %d; %+v\n%s", c.name, asked, c.asked, res, out)
		}
		if left := git(t, p.w, p.w.Root, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
			t.Errorf("%s: git still lists a worktree:\n%s", c.name, left)
		}
		if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
			t.Errorf("%s: left in the directory for temporary files: %v %v", c.name, left, err)
		}
	}
}
