package update

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullKit is U5's release and project, with the clone a step looks for.
type pullKit struct {
	*applyKit
	t      *testing.T
	gitDir string
	runs   *int
}

// pullScripts is where a project keeps core's scripts, in two pieces: a script that core does not ship is not told of whole.
const pullScripts = "scripts/" + "ai-dlc/"

func newPullKit(t *testing.T, opts ...basetest.Option) pullKit {
	t.Helper()
	k := newApplyKit(t, opts...)
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: k.r.Dist.dir})
	must(t, err)
	_, gitDir, err := pullProject(k.w)
	must(t, err)
	return pullKit{k, t, gitDir, new(int)}
}

// run is one step as a program of its own.
func (k pullKit) run(step func(base.World) base.Result) (base.Result, string, string) {
	var out, errOut bytes.Buffer
	exits := base.NewExits()
	w := k.w.WithExits(exits)
	// Each step a second later than the one before: a branch is named by its time.
	*k.runs++
	at := k.w.Now().Add(time.Duration(*k.runs) * time.Second)
	w.Now = func() time.Time { return at }
	w.Lock = base.OSLockExits(w.Pid, w.Alive, exits)
	w.Stdout, w.Stderr = &out, &errOut
	r := func() base.Result { defer exits.Run(); return step(w) }()
	return r, out.String(), errOut.String()
}

func (k pullKit) read(at string) string {
	k.t.Helper()
	b, err := os.ReadFile(at)
	if err != nil && !os.IsNotExist(err) {
		k.t.Fatal(err)
	}
	return string(b)
}

func TestPullFinishStep(t *testing.T) {
	basetest.Beside(t)
	k := newPullKit(t)
	finish := func(args ...string) (base.Result, string, string) {
		t.Helper()
		return k.run(func(w base.World) base.Result { return pullFinish(w, args, SelfupArtifacts) })
	}
	at := func(rel string) string { return filepath.Join(k.w.Root, rel) }
	const plain = ".claude/skills/ai-dlc/steps/plain.md"
	k.lay(t, k.now)
	git(t, k.w, k.w.Root, "add", "-A")
	git(t, k.w, k.w.Root, "commit", "-qm", "project")
	report := func(blocks string) func() {
		return func() {
			put(t, k.w.Root, ReportRel, "# r\n<!-- "+reportBegin+" -->\n_base_ `"+k.r.Base+"` → _theirs_ `"+k.r.Theirs[:9]+"`.\n<!-- "+reportEnd+" -->\n"+blocks)
		}
	}
	for _, c := range []struct {
		name    string
		before  bool // the project is still at base
		theirs  string
		change  func()
		exit    int
		out     []string // each in stdout
		last    string
		errOut  string
		stamped bool
		decided string
	}{
		{name: "nothing owed", stamped: true, last: "SKIP pre-gate-repair the escalation file could not be judged\n"},
		{name: "a file is missing", change: func() { must(t, os.Remove(at(plain))) }, exit: 1, out: []string{"DECIDE finish-declared-missing " + plain + " withheld\n"}, last: "PENDING finish withheld\n", errOut: "pull: 1 declared core file(s) missing; the full text"},
		{name: "nothing was applied", before: true, exit: 1, out: []string{"DECIDE finish-unapplied " + plain + " withheld\n"}, last: "PENDING finish withheld\n", errOut: "/finish.out\n"},
		{name: "another pull is in flight", theirs: k.r.Base, exit: 1, out: []string{"DECIDE restamp-identity-mismatch " + StampRel + " withheld\n"}, last: "PENDING finish withheld\n", errOut: "the project was written from"},
		{name: "a block that names no side", change: report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    bucket: conflict\n"), exit: 1, last: "REFUSED finish-side-unnamed rc=1\n", errOut: "the block b1 of core/skills/ai-dlc/steps/plain.md"},
		{name: "a block that leaves it to another", change: report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    confirmation_kind: blend\n    action: adjudicate\n"), exit: 1, last: "REFUSED finish-side-unnamed rc=1\n", errOut: "the block b1 of "},
		{name: "a conflict that is decided", change: report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    bucket: conflict\n    action: keep-ours\n    note: ours is stricter\n"), stamped: true, out: []string{"DECIDE classify-conflict " + plain + " keep-ours\n"}, decided: "\tmodel\tkeep-ours\tclassify block b1. The file before this update: `git show "},
		{name: "a word that is no side", change: report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    bucket: conflict\n    action: ask\n"), exit: 1, last: "REFUSED finish-side-unnamed rc=1\n", errOut: "the block b1 of "},
		{name: "a decision of the session's", change: report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b1\n    confirmation_kind: judgment\n"), stamped: true, out: []string{"DECIDE judgment " + plain + " decided\n"}, decided: "judgment\t" + plain + "\t-\tmodel\tdecided\tclassify block b1. "},
		{name: "a report cut short", change: report("<!-- " + reportBegin + " -->\n"), exit: 2, last: "REFUSED finish records rc=2\n", errOut: "does not end"},
		{name: "a damaged marker", change: func() { put(t, k.w.Root, applyMarkerRel, "junk\n") }, exit: 2, last: "REFUSED apply-finish rc=2\n", errOut: "marker"},
	} {
		if err := os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull/asks.tsv")); err != nil {
			t.Fatal(err)
		}
		k.lay(t, k.now)
		if c.before {
			k.lay(t, k.from)
		}
		k.mark(t, nil)
		report("")()
		if c.change != nil {
			c.change()
		}
		theirs := k.r.Theirs
		if c.theirs != "" {
			theirs = c.theirs
		}
		was := k.held(t)
		r, out, errOut := finish(k.r.Base, theirs)
		if r.Exit != c.exit || !strings.HasSuffix(out, c.last) || !strings.Contains(errOut, c.errOut) {
			t.Errorf("%s: %+v %q %q", c.name, r, out, errOut)
		}
		for _, l := range c.out {
			if !strings.Contains(out, l) {
				t.Errorf("%s: %q is not in %q", c.name, l, out)
			}
		}
		now := k.held(t)
		if got := now[KeyDecisionsRel]; c.decided != "" && (!strings.HasPrefix(got, ApplyDecisionHead+"\n") || !strings.Contains(got, c.decided)) {
			t.Errorf("%s: decided %q", c.name, now[KeyDecisionsRel])
		}
		if moved := now[StampRel] != was[StampRel]; moved != c.stamped {
			t.Errorf("%s: stamped %v", c.name, moved)
		}
		if _, marked := now[applyMarkerRel]; marked == c.stamped {
			t.Errorf("%s: marker %v", c.name, marked)
		}
		// Refused before the first write or not, the record is of the files as they are and of the pull in flight.
		record := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes"))
		if armed := !strings.HasSuffix(c.last, "records rc=2\n"); armed && !strings.HasPrefix(record, "ai-dlc-pull-writes 1 "+k.r.Theirs+"\n") {
			t.Errorf("%s: the record: %q", c.name, record)
		}
	}

	// A stamp that cannot be written: what was decided is kept.
	k.lay(t, k.now)
	k.mark(t, nil)
	must(t, os.RemoveAll(at(KeyDecisionsRel)))
	report("FILE: core/skills/ai-dlc/steps/plain.md\n  - id: b2\n    confirmation_kind: judgment\n")()
	w := k.w
	k.w.FS = applyFailFS{w.FS, StampRel}
	r, out, errOut := finish(k.r.Base, k.r.Theirs)
	k.w = w
	if got := k.read(at(KeyDecisionsRel)); r.Exit != 2 || !strings.HasSuffix(out, "REFUSED apply-finish rc=2\n") || !strings.Contains(got, "classify block b2. ") {
		t.Errorf("a stamp that cannot be written: %+v %q %q %q", r, out, errOut, got)
	}

	// What the next gate will fail is told by the run that stamps, never by one that withholds.
	rules, err := os.ReadFile("../../../../skills/ai-dlc/escalations.md")
	must(t, err)
	entry := "## 2026-12-01 a thing\n\nno status\n"
	for _, withheld := range []bool{true, false} {
		k.lay(t, k.now)
		k.mark(t, nil)
		report("")()
		put(t, k.w.Root, pullEscRel, string(rules))
		put(t, k.w.Root, "docs/escalations/pending.md", entry)
		if withheld {
			must(t, os.Remove(at(plain)))
		}
		k.w.Cwd = at(".claude/skills")
		_, out, errOut := finish(k.r.Base, k.r.Theirs)
		row := "WORKLIST pre-gate-repair docs/escalations/pending.md:1 "
		if strings.Contains(out, row) == withheld || strings.Contains(k.read(at(KeyDecisionsRel)), "pre-gate-repair\tdocs/escalations/pending.md:1\t-\tscript\tworklist\t") == withheld {
			t.Errorf("withheld %v: %q %q %q", withheld, out, errOut, k.read(at(KeyDecisionsRel)))
		}
	}

	// The release the project holds, asked for again: over only when every file the release declares is there.
	k.lay(t, k.now)
	pullStamp(t, k.w.Root, "commit: "+k.r.Theirs, "upstream: "+k.r.Dist.dir)
	if err := os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")); err != nil {
		t.Fatal(err)
	}
	git(t, k.w, k.w.Root, "checkout", "-q", "-B", "main")
	pair := "base=" + k.r.Theirs + " theirs=" + k.r.Theirs + " "
	for _, want := range []struct {
		gone, out string
		exit      int
	}{{"", "EMPTY-RANGE " + pair + pullEmptySentence + "\n", 0}, {plain, "REFUSED resolve not-equal-to-base rc=1\n", 1}} {
		if want.gone != "" {
			must(t, os.Remove(at(want.gone)))
		}
		r, out, errOut := k.run(func(w base.World) base.Result { return PullResolve(w, []string{k.r.Theirs}) })
		if r.Exit != want.exit || out != want.out {
			t.Errorf("the release it holds, %q gone: %+v %q %q", want.gone, r, out, errOut)
		}
	}
}

func TestPullBlocks(t *testing.T) {
	text := "FILE: core/a x\n\t- id: one two\n  bucket: conflict\n confirmation_kind: blend\n" +
		"<!-- " + reportBegin + " -->\nFILE: core/no\nbucket: conflict\n<!-- " + reportEnd + " -->\nbucket: conflict\nFILE:\nFILE: \nbucket: conflict\nbucket: clean\n"
	got, err := pullBlocks([]byte(text))
	// A block that is a conflict and a blend is asked for one side, and what the generated region holds is none of it.
	want := []pullBlock{{Kind: "classify-conflict", File: "core/a", ID: "one two"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v %v, not %v", got, err, want)
	}
	text = "FILE: core/a\n- id: 1\n  bucket: conflict\n  action: take-theirs | more\n  note:  why so: this \n- id: 2\n  bucket: keep\n  action: keep-ours\n" +
		"- id: 3\n  action: blend\n  confirmation_kind: blend\nFILE: core/b\n- id: 4\n  note: n\n  confirmation_kind: judgment\n"
	two := []pullBlock{{"classify-conflict", "core/a", "1", "take-theirs", "why so: this"}, {"blend", "core/a", "3", "blend", ""}, {"judgment", "core/b", "4", "", "n"}}
	if all, err := pullBlocks([]byte(text)); err != nil || !slices.Equal(all, two) {
		t.Errorf("%v %v, not %v", all, err, two)
	}
	// The digest is the shell's: an answer given to the shell's question still answers it.
	if got[0].row() != "classify\tcore/a\tone two\tclassify-conflict" {
		t.Errorf("%q", got[0].row())
	}
}
