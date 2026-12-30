package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const mergeRecordRole = ".claude/team-roles/" + mergeEraQA

// mergeRecordFx is a lead checkout with one frozen dev worktree beside it.
type mergeRecordFx struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	tree string // the dev worktree
	sha  string
}

func mergeRecordGit(t *testing.T, w base.World, dir string, args ...string) string {
	t.Helper()
	out, err := mergeMadeGit(w, dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mergeRecordPut(t *testing.T, path, text string) {
	t.Helper()
	if err := mergeMadePut(path, text); err != nil {
		t.Fatal(err)
	}
}

// newMergeRecordFx is a project with a role file, if one is given, and its dev worktree on the same commit. A test that changes either with git says why.
func newMergeRecordFx(t *testing.T, role string, why ...basetest.WhyChange) *mergeRecordFx {
	t.Helper()
	files := map[string]string{"a": "a\n"}
	if role != "" {
		files[mergeRecordRole] = role
	}
	return mergeRecordFxOf(t, mergeMadeOf(files, nil, false), why)
}

// mergeRecordOddTree has a second worktree, whose path ends in a line break.
var mergeRecordOddTree = mergeMade(map[string]string{"a": "a\n"}, nil, func(m *basetest.Making) error {
	_, err := mergeMadeGit(m.World, "", "worktree", "add", "-q", "--detach", m.Place("odd\r"))
	return err
})

// mergeRecordFxOf puts the dev worktree, and any other, into the TMPDIR of the test.
func mergeRecordFxOf(t *testing.T, made *mergeMadeTest, why []basetest.WhyChange) *mergeRecordFx {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(tmp, "dev")
	var beside []basetest.Option
	if made == mergeRecordOddTree {
		beside = append(beside, basetest.At("odd\r", filepath.Join(tmp, "odd\r")))
	}
	w, c := made.copy(t, tree, why, beside...)
	c.SetEnv("TMPDIR", tmp)
	return &mergeRecordFx{t: t, w: w, c: c, tree: tree, sha: made.base}
}

// shards makes the QA shard directory of story 1-1 with a manifest of the given fields.
func (f *mergeRecordFx) shards(manifest string) string {
	f.t.Helper()
	dir := filepath.Join(f.tree, mergePathReviews+"s1", "shards", "1-1-qa-validation-"+f.sha[:12])
	mergeRecordPut(f.t, record.PartDiffManifestPath(dir), manifest)
	return dir
}

func (f *mergeRecordFx) manifest() string {
	return "worktree\t" + f.tree + "\nbase\t" + f.sha + "\nsha\t" + f.sha + "\n"
}

// text is the story's record; "" when there is none.
func (f *mergeRecordFx) text() string {
	b, _ := os.ReadFile(filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"))
	return string(b)
}

// run answers a verb's result and what it printed on standard output.
func (f *mergeRecordFx) run(verb func(base.World, []string) base.Result, args ...string) (base.Result, string) {
	before := len(f.c.Stdout())
	res := verb(f.w, args)
	return res, f.c.Stdout()[before:]
}

func (f *mergeRecordFx) refused(name string, exit int, want string, verb func(base.World, []string) base.Result, args ...string) {
	f.t.Helper()
	had := f.text()
	res, out := f.run(verb, args...)
	if res.Exit != exit || !strings.HasPrefix(out, "REFUSED: ") || !strings.HasSuffix(out, " [owner: lead]\n") || !strings.Contains(out, want) || strings.Count(out, "\n") != 1 {
		f.t.Errorf("%s: exit %d %q, want %d and %q", name, res.Exit, out, exit, want)
	}
	if f.text() != had {
		f.t.Errorf("%s: the record changed", name)
	}
}

// Must-not 30, 32
func TestMergeRecordDispatch(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "", basetest.BetweenRuns)
	path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	res, out := f.run(MergeRecordDispatch, "s1-1-1", "HEAD")
	if res.Exit != 0 || out != "RECORDED: "+path+" dispatch: "+f.sha+"\n" || res.Values["result"] != "recorded" || res.Values["record"] != path || res.Values["dispatch"] != f.sha {
		t.Errorf("first: %+v %q", res, out)
	}
	mergeRecordGit(t, f.w, "", "commit", "-q", "--allow-empty", "-m", "two")
	for _, cwd := range []string{f.w.Root, f.tree} { // the dev worktree has the same record
		f.w.Cwd = cwd
		res, out = f.run(MergeRecordDispatch, "s1-1-1", mergeRecordGit(t, f.w, f.w.Root, "rev-parse", "HEAD"))
		if res.Exit != 0 || out != "RECORD-KEPT: "+path+" dispatch: "+f.sha+"\n" || res.Values["result"] != "kept" || res.Values["dispatch"] != f.sha {
			t.Errorf("again from %s: %+v %q", cwd, res, out)
		}
	}
	f.w.Cwd = f.w.Root
	f.refused("no such commit", 1, "nowhere is not a commit in "+f.w.Root, MergeRecordDispatch, "s1-1-2", "nowhere")
	f.refused("a dot in the index", 1, "'s1-1.1' is not s<N>-<story-index>", MergeRecordDispatch, "s1-1.1", "HEAD")
	for _, args := range [][]string{nil, {"s1-1"}, {"s1-1", ""}, {"", "HEAD"}, {"s1-1", "HEAD", "x"}} {
		if res, out := f.run(MergeRecordDispatch, args...); res.Exit != 2 || out != "" {
			t.Errorf("%q: %+v %q", args, res, out)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	f.refused("a record that cannot be read", 2, "cannot write "+path, MergeRecordDispatch, "s1-1-1", "HEAD")
}

// Must-not 33
func TestMergeSprintDispatched(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	ask := func(name, sprint, want string) {
		t.Helper()
		if res := MergeSprintDispatched(f.w, sprint); res.Exit != 0 || res.Values["dispatched"] != want {
			t.Errorf("%s: %+v", name, res)
		}
	}
	ask("no directory", "1", "no")
	put := func(name, key string) {
		t.Helper()
		path, err := record.MergeLeadPath(f.w, ".", name)
		if err != nil {
			t.Fatal(err)
		}
		if err := record.MergeLeadPut(f.w, path, key, "v"); err != nil {
			t.Fatal(err)
		}
	}
	put("s1-1", "partition-sha.x")
	put("s1-1", "dispatched")
	put("s11-1", "dispatch")
	ask("a record with no dispatch, another sprint with one", "1", "no")
	mergeRecordPut(t, filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1.tmp.9"), "dispatch: x\n")
	ask("a leftover file", "1", "no")
	put("s1-2", "dispatch")
	ask("one dispatched", "1", "yes")
	ask("the other sprint", "11", "yes")
	for sprint, want := range map[string]string{"": "is not digits", "x": "'x' is not digits", "1-1": "is not digits"} {
		before := len(f.c.Stdout())
		if res := MergeSprintDispatched(f.w, sprint); res.Exit != 2 || !strings.Contains(f.c.Stdout()[before:], want) {
			t.Errorf("sprint %q: %+v %q", sprint, res, f.c.Stdout()[before:])
		}
	}
	f.w.Cwd = t.TempDir()
	if res := MergeSprintDispatched(f.w, "1"); res.Exit != 2 || !strings.Contains(f.c.Stdout(), "is not in a git repository [owner: lead]") {
		t.Errorf("outside a repository: %+v", res)
	}
}

const mergeRecordOldRole = "a role file\n"
const mergeRecordHeldRole = "- " + mergeEraCanonSentinel + "\n- " + MergeRunSentinel + "\n"

// Must-not 19, 27, 32
func TestMergeRecordPartition(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, role, disk, qa, run string }{
		{"the role file at the base prescribes both", mergeRecordHeldRole, mergeRecordOldRole, "held", "held"},
		{"it prescribes the canonical run alone", mergeEraCanonSentinel, mergeRecordHeldRole, "held", "legacy"},
		{"it prescribes neither", mergeRecordOldRole, mergeRecordHeldRole, "legacy", "legacy"},
		{"untracked, read on disk", "", mergeRecordOldRole, "legacy", "legacy"},
		{"none to read", "", "", "held", "held"},
	} {
		f := newMergeRecordFx(t, c.role)
		dir := f.shards(f.manifest())
		if c.disk != "" {
			mergeRecordPut(t, filepath.Join(f.tree, mergeRecordRole), c.disk)
		}
		key := filepath.Base(dir)
		for range 2 { // recorded again, the keys are replaced
			res, out := f.run(MergeRecordPartition, dir+"/")
			path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
			if res.Exit != 0 || out != "RECORDED: "+path+" partition-base="+f.sha+" partition-sha="+f.sha+" qa-era="+c.qa+" run-era="+c.run+"\n" {
				t.Errorf("%s: %+v %q", c.name, res, out)
			}
			v := res.Values
			if v["record"] != path || v["base"] != f.sha || v["sha"] != f.sha || v["qa-era"] != c.qa || v["run-era"] != c.run {
				t.Errorf("%s: %v", c.name, v)
			}
			if got := f.text(); got != "partition-base."+key+": "+f.sha+"\npartition-sha."+key+": "+f.sha+"\nqa-era."+key+": "+c.qa+"\nrun-era."+key+": "+c.run+"\n" {
				t.Errorf("%s: %q", c.name, got)
			}
		}
	}
}

// Must-not 19, 25, 32, 41
func TestMergeRecordPartitionRefuses(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "", basetest.BetweenRuns)
	good := f.manifest()
	dir := f.shards(good)
	for _, c := range []struct{ name, manifest, want string }{
		{"no sha", "worktree\t" + f.tree + "\nbase\t" + f.sha + "\n", "carries no single 'sha' line"},
		{"two bases", good + "base\t" + f.sha + "\n", "carries no single 'base' line"},
		{"a worktree line with no value", strings.Replace(good, "worktree\t"+f.tree, "worktree", 1), "carries no single 'worktree' line"},
		{"a sha that is no hex", strings.Replace(good, "sha\t"+f.sha, "sha\tHEAD", 1), "names 'HEAD', not a full hex object name"},
		{"a base that is no commit", strings.Replace(good, "base\t"+f.sha, "base\t"+strings.Repeat("0", 40), 1), "is not a commit in the manifest's worktree"},
	} {
		mergeRecordPut(t, record.PartDiffManifestPath(dir), c.manifest)
		f.refused(c.name, 1, c.want, MergeRecordPartition, dir)
	}
	two := mergeRecordGit(t, f.w, "", "commit-tree", "-m", "two", "-p", f.sha, f.sha+"^{tree}")
	mergeRecordPut(t, record.PartDiffManifestPath(dir), strings.Replace(good, "sha\t"+f.sha, "sha\t"+two, 1))
	f.refused("another sha than the name's", 1, "is not <idx>-qa-validation-<sha12>[-p<M>] for the manifest's sha "+two, MergeRecordPartition, dir)
	mergeRecordPut(t, record.PartDiffManifestPath(dir), good)

	f.refused("no directory", 1, "does not exist; run "+mergeProgram+" part diff map", MergeRecordPartition, dir+"-none")
	shards := filepath.Dir(dir)
	noIndex := filepath.Join(shards, "-qa-validation-"+f.sha[:12])
	mergeRecordPut(t, record.PartDiffManifestPath(noIndex), good)
	f.refused("no index", 1, "names no story index", MergeRecordPartition, noIndex)
	bare := filepath.Join(shards, "bare")
	if err := os.Mkdir(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	f.refused("no manifest", 1, "no manifest at "+bare+"/.manifest", MergeRecordPartition, bare)
	stray := filepath.Join(f.tree, "x", filepath.Base(dir))
	mergeRecordPut(t, record.PartDiffManifestPath(stray), good)
	f.refused("a place that is no slot", 1, "sits at x/", MergeRecordPartition, stray)

	// A link that would file the partition under another sprint, and one that leads to the same place.
	other := filepath.Join(f.tree, mergePathReviews+"s2")
	if err := os.Symlink("s1", other); err != nil {
		t.Fatal(err)
	}
	f.refused("a linked sprint", 1, "is not spelled as the directory lies", MergeRecordPartition, filepath.Join(other, "shards", filepath.Base(dir)))
	if err := os.Symlink(dir, shards+"/link"); err != nil {
		t.Fatal(err)
	}
	f.refused("a linked shard directory", 1, "is not spelled as the directory lies", MergeRecordPartition, shards+"/link")
	f.refused("a doubled slash", 1, "is not spelled as the directory lies", MergeRecordPartition, filepath.Dir(shards)+"//shards/"+filepath.Base(dir))
	f.refused("a closing /.", 1, "is not spelled as the directory lies", MergeRecordPartition, dir+"/.")

	// The same directory in another repository.
	there, _ := basetest.World(t)
	foreign := filepath.Join(there.Root, mergePathReviews+"s1", "shards", filepath.Base(dir))
	mergeRecordPut(t, record.PartDiffManifestPath(foreign), good)
	f.refused("another repository", 1, "keeps its git common dir at "+there.Root+"/.git", MergeRecordPartition, foreign)
	f.refused("no repository", 1, "keeps its git common dir at <none>", MergeRecordPartition, t.TempDir())

	// The nearest quiet cases: a relative path, and a link above the worktree.
	top := filepath.Join(filepath.Dir(f.tree), "toplink")
	if err := os.Symlink(f.tree, top); err != nil {
		t.Fatal(err)
	}
	rel := strings.TrimPrefix(dir, f.tree)
	if res, out := f.run(MergeRecordPartition, top+rel); res.Exit != 0 {
		t.Errorf("a link above the worktree: %q", out)
	}
	f.w.Cwd, f.w.FS = f.tree, base.OSFS(f.tree)
	if res, out := f.run(MergeRecordPartition, "."+rel); res.Exit != 0 {
		t.Errorf("a relative path: %q", out)
	}
	if res, _ := f.run(MergeRecordPartition); res.Exit != 2 {
		t.Errorf("no argument: %+v", res)
	}
}

// Must-not 25, 32
func TestMergePathOneSprint(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	if err := os.Symlink("s1", filepath.Join(f.tree, mergePathReviews+"s2")); err != nil {
		t.Fatal(err)
	}
	up := func(p string) string { return mergePathUp(mergePathSpelled(f.w.Cwd, p), 2) }
	if err := mergePathOneSprint(f.w, up(dir)); err != nil {
		t.Errorf("one sprint: %v", err)
	}
	linked := strings.Replace(dir, "/s1/", "/s2/", 1)
	if err := mergePathOneSprint(f.w, up(linked)); err == nil || !strings.Contains(err.Error(), "reads sprint 2 and the physical directory "+f.tree+"/"+mergePathReviews+"s1 reads sprint 1") {
		t.Errorf("two sprints: %v", err)
	}
}

func (f *mergeRecordFx) script(name, body string) {
	f.t.Helper()
	mergeRecordPut(f.t, filepath.Join(f.tree, name), "#!/bin/sh\n"+body)
}

// Must-not 34
func TestMergeRecordRun(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	key := "run." + filepath.Base(dir)
	f.script("sub/pytest", "pwd -P\necho \"loc=$LC_ALL dir=$GIT_DIR in=$(cat)\"\necho '=== 2 passed, 1 failed in 0.1s ==='\necho '9 passed' >&2\nexit 3\n")
	res, out := f.run(MergeRecordRun, dir, "--dir", "sub", "--", "./pytest", "-q")
	v := res.Values
	path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	want := "RECORDED-RESULT: 2 passed, 1 failed in 0.1s\nRECORDED-RUN: ./pytest -q (in " + f.tree + "/sub, sha " + f.sha + ")\nRECORDED-CAPTURE: " +
		v["capture"] + " (exit 3, record " + path + " key " + key + ")\n"
	if res.Exit != 0 || out != want {
		t.Fatalf("%+v\n%s\nwant\n%s", res, out, want)
	}
	if v["record"] != path || v["sha"] != f.sha || v["exit"] != "3" || v["invocation"] != "./pytest -q" || v["summary"] != "2 passed, 1 failed in 0.1s" {
		t.Errorf("%v", v)
	}
	for k, want := range map[string]string{".sha": f.sha, ".exit": "3", ".dir": f.tree + "/sub", ".invocation": "./pytest -q", ".result": "2 passed, 1 failed in 0.1s"} {
		if got, _, err := record.MergeLeadGet(f.w, path, key+k); got != want || err != nil {
			t.Errorf("%s: %q %v", k, got, err)
		}
	}
	b, err := os.ReadFile(v["capture"])
	if err != nil || string(b) != f.tree+"/sub\nloc=C dir= in=\n=== 2 passed, 1 failed in 0.1s ===\n9 passed\n" {
		t.Errorf("the capture: %q %v", b, err)
	}

	// A later run replaces the five lines and takes another capture directory. Its summary is on standard error.
	f.script("pytest", "echo '4 passed' >&2\n")
	res, _ = f.run(MergeRecordRun, dir, "--", "./pytest")
	if res.Exit != 0 || res.Values["summary"] != "4 passed" || res.Values["exit"] != "0" || res.Values["capture"] == v["capture"] || strings.Count(f.text(), "\n") != 5 {
		t.Errorf("again: %+v\n%s", res, f.text())
	}

	// The serial form keeps the same record, under the review file's name.
	res, out = f.run(MergeRecordRun, f.tree+"/"+mergePathReviews+"s1/1-1-qa-validation-p2.md", "--frozen", f.sha, "--", "./pytest")
	if res.Exit != 0 || res.Values["record"] != path || !strings.HasSuffix(out, " key run.1-1-qa-validation-p2.md)\n") {
		t.Errorf("serial: %+v %q", res, out)
	}
}

// Must-not 32, 34
func TestMergeRecordRunRefuses(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "", basetest.BetweenRuns)
	dir := f.shards(f.manifest())
	ran := filepath.Join(f.tree, "ran")
	f.script("pytest", "echo ran >> ran\necho 1 passed\n")
	f.script("quiet", "echo no count here\nexit 1\n")
	serial := f.tree + "/" + mergePathReviews + "s1/1-1-qa-validation.md"
	run := MergeRecordRun

	f.refused("a filtered command", 1, "the check half would refuse this record: `./pytest -k x` ", run, dir, "--", "./pytest", "-k", "x")
	f.refused("a path the conventions do not declare", 1, "nothing was run or recorded", run, dir, "--", "./pytest", "tests/a.py")
	f.refused("--dir climbs", 1, "climbs out", run, dir, "--dir", "../x", "--", "./pytest")
	f.refused("--dir is not there", 1, f.tree+"/none is not a directory of the frozen worktree", run, dir, "--dir", "none", "--", "./pytest")
	f.refused("--frozen with a shard directory", 1, "--frozen is read only with a serial review file", run, dir, "--frozen", f.sha, "--", "./pytest")
	f.refused("serial with no --frozen", 1, "takes --frozen", run, serial, "--", "./pytest")
	f.refused("a short sha", 1, "is not a full sha", run, serial, "--frozen", f.sha[:12], "--", "./pytest")
	f.refused("a name for a sha", 1, "is not a full lowercase hex sha", run, serial, "--frozen", "HEAD", "--", "./pytest")
	f.refused("another sha", 1, "is at HEAD "+f.sha+", not the frozen sha ", run, serial, "--frozen", strings.Repeat("0", 40), "--", "./pytest")
	f.refused("a file of another name", 1, "names no story index", run, f.tree+"/"+mergePathReviews+"s1/1-1-code-review.md", "--frozen", f.sha, "--", "./pytest")
	f.refused("no such directory", 1, "does not exist", run, f.tree+"/none/1-1-qa-validation.md", "--frozen", f.sha, "--", "./pytest")
	f.refused("no slot", 1, "is not at "+mergePathReviews+"s<N>/", run, f.tree+"/1-1-qa-validation.md", "--frozen", f.sha, "--", "./pytest")
	f.refused("outside a worktree", 1, "is not inside a git worktree", run, t.TempDir()+"/1-1-qa-validation.md", "--frozen", f.sha, "--", "./pytest")
	if err := os.Symlink("s1", f.tree+"/"+mergePathReviews+"s2"); err != nil {
		t.Fatal(err)
	}
	f.refused("a linked sprint", 1, "in its own repository", run, f.tree+"/"+mergePathReviews+"s2/1-1-qa-validation.md", "--frozen", f.sha, "--", "./pytest")
	there, _ := basetest.World(t)
	mergeRecordPut(t, there.Root+"/"+mergePathReviews+"s1/x", "")
	f.refused("another repository", 1, "keeps its git common dir at", run, there.Root+"/"+mergePathReviews+"s1/1-1-qa-validation.md", "--frozen", f.sha, "--", "./pytest")
	if _, err := os.Stat(ran); err == nil {
		t.Error("a refused command was run")
	}

	f.refused("no summary line", 1, "the run exited 1 and its output (", run, dir, "--", "./quiet")
	f.refused("no such command", 1, "the run exited 127 ", run, dir, "--", "./pytest-none")

	mergeRecordGit(t, f.w, f.tree, "commit", "-q", "--allow-empty", "-m", "moved")
	f.refused("the worktree moved", 1, "not the frozen sha "+f.sha+", so the run would test other code; nothing was recorded", run, dir, "--", "./pytest")
	if _, err := os.Stat(ran); err == nil {
		t.Error("a refused command was run")
	}
	if res, out := f.run(run, dir, "--"); res.Exit != 2 || out != "" {
		t.Errorf("no command: %+v %q", res, out)
	}

	// With the worktree back at the sha and the path declared, the refused command runs.
	mergeRecordGit(t, f.w, f.tree, "checkout", "-q", "--detach", f.sha)
	mergeRecordPut(t, f.tree+"/docs/"+"coding-conventions.md", "The canonical run is `./pytest tests`.\n")
	if res, out := f.run(run, dir, "--", "./pytest", "tests"); res.Exit != 0 {
		t.Errorf("a declared path: %q", out)
	}
}

// Must-not 27, 29, 41
func TestMergeEraReads(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, mergeRecordHeldRole)
	mergeRecordPut(t, filepath.Join(f.tree, mergeRecordRole), mergeRecordOldRole)
	if got, _ := mergeEraAt(f.w, f.tree, f.sha, mergeEraCanonSentinel); got != mergeEraHeld {
		t.Errorf("tracked: %s", got)
	}
	at, _ := mergeEraQAAt(f.w, f.tree, f.sha, mergeEraQA)
	if !at.Tracked || at.At != mergeRecordRole+" at "+f.sha || string(at.Text) != mergeRecordHeldRole {
		t.Errorf("tracked: %+v", at)
	}
	disk := filepath.Join(f.tree, mergeRecordRole)
	if at, _ = mergeEraQAAt(f.w, f.tree, "", mergeEraQA); !at.Found || at.Tracked || at.At != disk || string(at.Text) != mergeRecordOldRole {
		t.Errorf("no commit: %+v", at)
	}
	dist := filepath.Join(f.tree, "core/team-roles", "other.md")
	mergeRecordPut(t, dist, "x")
	if at, _ = mergeEraQAAt(f.w, f.tree, f.sha, "other.md"); !at.Found || at.Tracked || at.At != dist+" (on disk, untracked at "+f.sha+")" {
		t.Errorf("untracked: %+v", at)
	}
	for _, repo := range []string{"", f.tree} {
		if at, _ = mergeEraQAAt(f.w, repo, f.sha, "none.md"); at.Found || at.At != "" {
			t.Errorf("none in %q: %+v", repo, at)
		}
	}
}

// An argument that would put a line break into the record is refused before anything is written. Must-not 31, 34
func TestMergeRecordLineBreak(t *testing.T) {
	basetest.Beside(t)
	f := mergeRecordFxOf(t, mergeRecordOddTree, nil)
	dir := f.shards(f.manifest())
	f.script("pytest", "echo ran >> ran\necho 1 passed\n")
	const want = " holds a line break"
	f.refused("a story", 1, `"s1-1-1\n"`+want, MergeRecordDispatch, "s1-1-1\n", "HEAD")
	f.refused("a commit", 1, `"HEAD\r"`+want, MergeRecordDispatch, "s1-1-1", "HEAD\r")
	f.refused("a shard directory", 1, `x\n"`+want, MergeRecordPartition, dir+"x\n")
	f.refused("a target", 1, want, MergeRecordRun, dir+"\n", "--", "./pytest")
	if err := os.Mkdir(filepath.Join(f.tree, "a\nb"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.refused("--dir", 1, `"a\nb"`+want, MergeRecordRun, dir, "--dir", "a\nb", "--", "./pytest")
	f.refused("a carriage return in the command", 1, `"-q\r"`+want, MergeRecordRun, dir, "--", "./pytest", "-q\r")
	odd := filepath.Join(filepath.Dir(f.tree), "odd\r")
	mergeRecordPut(t, record.PartDiffManifestPath(dir), strings.Replace(f.manifest(), f.tree, odd, 1))
	f.refused("the manifest's worktree", 1, "the directory ", MergeRecordRun, dir, "--", "./pytest")
	mergeRecordPut(t, record.PartDiffManifestPath(dir), f.manifest())
	if _, err := os.Stat(filepath.Join(f.tree, "ran")); err == nil {
		t.Error("a refused command was run")
	}
	// The command's own line feed is recorded as a blank.
	res, out := f.run(MergeRecordRun, dir, "--", "./pytest", "-q", "--color=no\n")
	if res.Exit != 0 || res.Values["invocation"] != "./pytest -q '--color=no '" {
		t.Errorf("a line feed in the command: %+v %q", res, out)
	}
}

// HEAD moved during the run: nothing is recorded. Must-not 34
func TestMergeRecordRunHeadMoved(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "", basetest.BetweenRuns)
	dir := f.shards(f.manifest())
	f.script("pytest", "git -c user.name=t -c user.email=t@t commit -q --allow-empty -m moved\necho 1 passed\n")
	f.refused("HEAD moved", 1, "moved during the run, from "+f.sha+" to ", MergeRecordRun, dir, "--", "./pytest")
	mergeRecordGit(t, f.w, f.tree, "checkout", "-q", "--detach", f.sha)
	f.script("pytest", "echo x > new\ngit add new\necho 1 passed\n")
	if res, out := f.run(MergeRecordRun, dir, "--", "./pytest"); res.Exit != 0 {
		t.Errorf("a run that changes files and leaves HEAD: %q", out)
	}
}

// A pass suffix must be digits. Must-not 32
func TestMergeRecordPass(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("pytest", "echo 1 passed\n")
	serial := f.tree + "/" + mergePathReviews + "s1/1-1-qa-validation"
	for suffix, ok := range map[string]bool{"-p2": true, "-p": false, "-pfoo": false, "-p-2": false, "-p2x": false} {
		mergeRecordPut(t, record.PartDiffManifestPath(dir+suffix), f.manifest())
		if ok {
			for name, res := range map[string]base.Result{
				"partition": MergeRecordPartition(f.w, []string{dir + suffix}),
				"run":       MergeRecordRun(f.w, []string{dir + suffix, "--", "./pytest"}),
				"serial":    MergeRecordRun(f.w, []string{serial + suffix + ".md", "--frozen", f.sha, "--", "./pytest"}),
			} {
				if res.Exit != 0 {
					t.Errorf("%s%s: %+v", name, suffix, res)
				}
			}
			continue
		}
		f.refused("partition"+suffix, 1, "[-p<M>]", MergeRecordPartition, dir+suffix)
		f.refused("run"+suffix, 1, "[-p<M>]", MergeRecordRun, dir+suffix, "--", "./pytest")
		f.refused("serial"+suffix, 1, "names no story index", MergeRecordRun, serial+suffix+".md", "--frozen", f.sha, "--", "./pytest")
	}
}

// A line feed in the command's own argument reaches the command as it is and is recorded as a blank, so text after
// it shaped like a record line adds none. Must-not 31, 34
func TestMergeRecordRunArgumentLineFeed(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("pytest", "printf '%s' \"$1\" > got\necho 1 passed\n")
	const argument = "--color=no\ndispatch: 0123"
	flat := strings.ReplaceAll(argument, "\n", " ")
	path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	keys := func(arg string) []string {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		res, out := f.run(MergeRecordRun, dir, "--", "./pytest", arg)
		if res.Exit != 0 {
			t.Fatalf("%q: %q", arg, out)
		}
		if got, err := os.ReadFile(filepath.Join(f.tree, "got")); err != nil || string(got) != arg {
			t.Errorf("the command received %q (%v), want %q", got, err, arg)
		}
		stored, _, err := record.MergeLeadGet(f.w, path, "run."+filepath.Base(dir)+".invocation")
		if want := "./pytest '" + flat + "'"; err != nil || stored != want || res.Values["invocation"] != want {
			t.Errorf("%q is stored as %q (%v), want %q", arg, stored, err, want)
		}
		var names []string
		for _, l := range strings.Split(strings.TrimSuffix(f.text(), "\n"), "\n") {
			k, _, _ := strings.Cut(l, ": ")
			names = append(names, k)
		}
		return names
	}
	broken, blank := keys(argument), keys(flat)
	if len(broken) != 5 || strings.Join(broken, "\n") != strings.Join(blank, "\n") {
		t.Errorf("the keys are %q, and with a blank %q", broken, blank)
	}
}

// The capture is one stream in the order written, whichever output each line went to, and the summary is that
// stream's. Must-not 34
func TestMergeRecordRunOneStream(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	for _, c := range []struct{ name, body, capture, summary string }{
		{"the later count on standard error", "echo '3 passed'\necho '=== 2 failed, 1 passed, 3 errors in 10.03s ===' >&2\n",
			"3 passed\n=== 2 failed, 1 passed, 3 errors in 10.03s ===\n", "2 failed, 1 passed, 3 errors in 10.03s"},
		{"the later count on standard output", "echo '3 passed' >&2\necho '2 failed'\n", "3 passed\n2 failed\n", "2 failed"},
		{"a session line before a bare count", "echo '=== 1 failed in 1s ===' >&2\necho '5 passed'\n", "=== 1 failed in 1s ===\n5 passed\n", "1 failed in 1s"},
		{"turns", "echo a >&2\necho b\necho '1 passed' >&2\necho c\necho '2 passed' >&2\necho d\n", "a\nb\n1 passed\nc\n2 passed\nd\n", "2 passed"},
		{"one line from both", "printf '4 pas'\nprintf 'sed\\n' >&2\n", "4 passed\n", "4 passed"},
	} {
		f.script("pytest", c.body)
		res, out := f.run(MergeRecordRun, dir, "--", "./pytest")
		if res.Exit != 0 || res.Values["summary"] != c.summary || !strings.HasPrefix(out, "RECORDED-RESULT: "+c.summary+"\n") {
			t.Errorf("%s: %+v %q", c.name, res, out)
			continue
		}
		if b, err := os.ReadFile(res.Values["capture"]); err != nil || string(b) != c.capture {
			t.Errorf("%s: the capture: %q %v", c.name, b, err)
		}
	}
}
