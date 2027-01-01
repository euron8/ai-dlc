package shard

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const partDirForeign = "belongs to another checkout's state"

// partDirClosed asks for a pass of an artifact in a state directory that is not its repository's own: first as
// everything stands, then with one directory that may be entered but not listed. The first call gets the
// ownership check's refusal, the second is refused because a name cannot be resolved, and neither makes
// anything.
func partDirClosed(t *testing.T, w base.World, artifact, closed string) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory")
	}
	made := filepath.Dir(artifact) + "/shards"
	if r, out, errb := partDocVerb(w, PartDirVerb, artifact, "1"); r.Exit != 1 || out != "" || !strings.Contains(errb, partDirForeign) || partDocExists(w, made) {
		t.Errorf("with every directory listable: %d %q %s", r.Exit, out, errb)
	}
	if err := os.Chmod(closed, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(closed, 0o755) })
	if r, out, errb := partDocVerb(w, PartDirVerb, artifact, "1"); r.Exit != 2 || out != "" || !strings.Contains(errb, "cannot resolve "+closed+"/") || partDocExists(w, made) {
		t.Errorf("with %s not listable: exit %d, out %q, err %q, directory made: %v", closed, r.Exit, out, errb, partDocExists(w, made))
	}
}

func partDirInState(dir string) string {
	return dir + "/" + record.OutputName + "/planning-artifacts/s3/epic.md"
}

// The repository's common git directory cannot be resolved: that is not "no repository".
func TestPartDirUnresolvedRepository(t *testing.T) {
	w, _, places := partDirLinkedMade.Copy(t)
	tree := places["linked"]
	partDocWrite(t, partDirInState(tree), partDocThree)
	there := w
	there.Root, there.Cwd, there.FS, there.Run = tree, tree, base.OSFS(tree), base.OSRunEnv(tree, basetest.CleanEnv)
	partDirClosed(t, there, partDirInState(tree), w.Root)
}

// The artifact's directory cannot be resolved: the repository it is in is not looked for above it.
func TestPartDirUnresolvedArtifact(t *testing.T) {
	w, _ := basetest.World(t)
	bare, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inner := bare + "/closed/repo"
	partDocWrite(t, partDirInState(inner+"/sub"), partDocThree)
	basetest.EmptyAt(t, w, inner)
	partDirClosed(t, w, partDirInState(inner+"/sub"), bare+"/closed")
}

// The parent of the state directory cannot be resolved, below a repository that can.
func TestPartDirUnresolvedStateParent(t *testing.T) {
	w, _ := basetest.World(t)
	partDocWrite(t, partDirInState(w.Root+"/closed/in"), partDocThree)
	partDirClosed(t, w, partDirInState(w.Root+"/closed/in"), w.Root+"/closed")
}

// What is not there, or lies under a file, is still climbed past, and no repository is still none.
func TestPartDirNothingToResolve(t *testing.T) {
	w, _ := basetest.World(t)
	bare, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(bare+"/missing"), "1"); r.Exit != 0 || out != filepath.Dir(partDirInState(bare+"/missing"))+"/shards/epic-p1\n" {
		t.Errorf("no repository: %d %q %s", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, bare+"/none/epic.md", "1", "--sprint", "3"); r.Exit != 2 || !strings.Contains(errb, "cannot find a git repository above") {
		t.Errorf("no repository and no state: %d %s", r.Exit, errb)
	}
	partDocWrite(t, partDirInState(w.Root), partDocThree)
	for i, under := range []string{"/x.md", "//y.md", "/deep//z.md", "/../v.md"} {
		if r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root)+under, "1"); r.Exit != 0 || out == "" {
			t.Errorf("%d, under a file: %d %q %s", i, r.Exit, out, errb)
		}
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root+"/missing"), "1"); r.Exit != 1 || !strings.Contains(errb, partDirForeign) {
		t.Errorf("a state directory not there: %d %s", r.Exit, errb)
	}
}

// partDirOtherName is a name that is not the stored name and opens, in dir, what the stored name opens
// there: the first such among the candidates tried. "" when this disk has none of them.
func partDirOtherName(t *testing.T, dir, stored string) string {
	t.Helper()
	want, err := os.Lstat(dir + "/" + stored)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return string(b)
			}
		}
	}
	return ""
}

// An artifact whose state directory is asked for by another name than the stored one, at any name above
// it or in the text of a link, is no checkout's own.
func TestPartDirAskedByAnotherName(t *testing.T) {
	w, _ := basetest.World(t)
	repo := w.Root + "/Kestrel/Marlow"
	partDocWrite(t, partDirInState(repo), partDocThree)
	basetest.EmptyAt(t, w, repo)
	above, own := partDirOtherName(t, w.Root, "Kestrel"), partDirOtherName(t, w.Root+"/Kestrel", "Marlow")
	if above == "" || own == "" {
		t.Skip("on this disk a name opens by its stored name alone, so no other name can be asked for: " +
			"the stored names are checked by TestPartDirNothingToResolve")
	}
	if err := os.Symlink(above+"/Marlow", w.Root+"/Way.In"); err != nil { // its text holds no stored name
		t.Fatal(err)
	}
	if err := os.Symlink("Kestrel/Marlow", w.Root+"/Way.Two"); err != nil { // its text is the stored names
		t.Fatal(err)
	}
	made := repo + "/" + record.OutputName + "/planning-artifacts/s3/shards"
	for _, asked := range []string{
		w.Root + "/" + above + "/Marlow",
		w.Root + "/Kestrel/" + own,
		w.Root + "/" + above + "/" + own,
		w.Root + "/Way.In",
	} {
		r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(asked), "1")
		if r.Exit != 1 || out != "" || !strings.Contains(errb, partDirForeign) {
			t.Errorf("%s: exit %d, out %q, err %q", asked, r.Exit, out, errb)
		}
		if partDocExists(w, made) {
			t.Fatalf("%s: a refused run made the directory", asked)
		}
	}
	// Through a link whose text is the stored names, and by the stored names: the checkout's own.
	for _, asked := range []string{w.Root + "/Way.Two", repo} {
		if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(asked), "1", "--existing"); r.Exit != 1 || strings.Contains(errb, partDirForeign) {
			t.Errorf("%s: exit %d, err %q", asked, r.Exit, errb)
		}
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root+"/Way.Two"), "1"); r.Exit != 0 {
		t.Errorf("through a link whose text is the stored names: exit %d, err %q", r.Exit, errb)
	}
}

const partNoOtherName = "on this disk a name opens by its stored name alone, so no other name can be asked for: " +
	"the answers under the stored names are checked by the other tests of the same verb"

func partStandIn(w base.World, root string) base.World {
	w.Root, w.Cwd, w.FS, w.Run = root, root, base.OSFS(root), base.OSRunEnv(root, basetest.CleanEnv)
	return w
}

// partOtherWorld moves a world's tree to a directory that opens by another name too. other is the tree by
// that name, and way a link to it whose text holds that name.
func partOtherWorld(t *testing.T, w base.World) (moved base.World, other, way string) {
	t.Helper()
	above, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(w.Root, above+"/Kestrel"); err != nil {
		t.Fatal(err)
	}
	name := partDirOtherName(t, above, "Kestrel")
	if name == "" {
		t.Skip(partNoOtherName)
	}
	if err := os.Symlink(name, above+"/Way.In"); err != nil {
		t.Fatal(err)
	}
	return partStandIn(w, above+"/Kestrel"), above + "/" + name, above + "/Way.In"
}

// A story asked for by another name than the stored one is no path of the repository, for every question
// asked about a story.
func TestPartStoryAskedByAnotherName(t *testing.T) {
	seeded, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	text := partRoReady + "more\n"
	partDocWrite(t, seeded.Root+"/Marlow.Dir/Finch.md", partRoReady)
	from := partDocCommit(t, seeded)
	partDocWrite(t, seeded.Root+"/Marlow.Dir/Finch.md", text)
	to := partDocCommit(t, seeded)
	w, other, way := partOtherWorld(t, seeded)
	ask := func(w base.World, story string) map[string]PartRo {
		return map[string]PartRo{"rel": PartStoryRel(w, ".", story), "paths": PartRecordPaths(w, ".", story, from, to),
			"story-base": PartStoryBase(w, ".", story, from, ""), "waiver": PartWaiver(w, ".", story, from, "none, AC-1 waives it")}
	}
	stored := w.Root + "/Marlow.Dir/Finch.md"
	for fn, got := range ask(w, stored) {
		if got.Answer != PartRoYes {
			t.Errorf("%s by the stored names: %v %s", fn, got.Answer, got.Text)
		}
	}
	refused := func(what string, w base.World, story string) {
		t.Helper()
		for fn, got := range ask(w, story) {
			if got.Answer != PartRoUnevaluable || !strings.Contains(got.Text, "is outside the repository") {
				t.Errorf("%s, %s: %v %s", fn, what, got.Answer, got.Text)
			}
		}
	}
	refused("the root by another name", w, other+"/Marlow.Dir/Finch.md")
	refused("a directory below it", w, w.Root+"/"+partDirOtherName(t, w.Root, "Marlow.Dir")+"/Finch.md")
	refused("a link whose text holds another name", w, way+"/Marlow.Dir/Finch.md")
	// The repository's own top named by another name: the stored one is not under it.
	conf := partDocText(t, w.Root+"/.git/config")
	partDocWrite(t, w.Root+"/.git/config", conf+"[core]\n\tworktree = "+other+"\n")
	refused("the top by another name", w, stored)
}

// A repair directory and the project root are compared by the names both were asked for.
func TestPartSubjectSplitAskedByAnotherName(t *testing.T) {
	for _, c := range []struct {
		name string
		exit int
		ask  func(w base.World, other, way string) (base.World, string)
	}{
		{"the stored names", 0, func(w base.World, other, way string) (base.World, string) { return w, w.Root + "/rep" }},
		{"the stored names, dots after a missing directory", 0, func(w base.World, other, way string) (base.World, string) { return w, "none/../rep" }},
		{"root and directory by the same other name", 0, func(w base.World, other, way string) (base.World, string) { return partStandIn(w, other), "rep" }},
		{"the directory by another name", 2, func(w base.World, other, way string) (base.World, string) { return w, other + "/rep" }},
		{"a link whose text holds another name", 2, func(w base.World, other, way string) (base.World, string) { return w, way + "/rep" }},
		{"another name, dots after a missing directory", 2, func(w base.World, other, way string) (base.World, string) { return w, other + "/none/../rep" }},
		{"another name after such dots", 2, func(w base.World, other, way string) (base.World, string) {
			return w, filepath.Dir(other) + "/none/../" + filepath.Base(other) + "/rep"
		}},
		{"the root by another name", 2, func(w base.World, other, way string) (base.World, string) {
			return partStandIn(w, other), w.Root + "/rep"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			seeded, commit := partSubjWorld(t, "two")
			w, other, way := partOtherWorld(t, seeded)
			asked, dir := c.ask(w, other, way)
			r, out, errb := partDocVerb(asked, PartSubjectSplitVerb, "3", dir, "--base", commit)
			if r.Exit != c.exit || (c.exit != 0 && !strings.Contains(errb, "is not under the project root")) {
				t.Errorf("exit %d, out %q, err %q", r.Exit, out, errb)
			}
			if got := partDocExists(w, w.Root+"/rep/.subject"); got != (c.exit == 0) {
				t.Errorf("a split was recorded: %v", got)
			}
		})
	}
}

// The repository's common git directory named by another name than the stored one: its parent is no state
// directory's parent by the stored names.
func TestPartDirRepositoryAskedByAnotherName(t *testing.T) {
	seeded, _ := basetest.World(t)
	partDocWrite(t, partDirInState(seeded.Root), partDocThree)
	w, other, _ := partOtherWorld(t, seeded)
	if err := os.Rename(w.Root+"/.git", w.Root+"/Marlow.Git"); err != nil {
		t.Fatal(err)
	}
	partDocWrite(t, w.Root+"/.git", "gitdir: "+other+"/Marlow.Git\n")
	if r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1"); r.Exit != 1 || out != "" || !strings.Contains(errb, partDirForeign) {
		t.Errorf("by another name: exit %d, out %q, err %q", r.Exit, out, errb)
	}
	partDocWrite(t, w.Root+"/.git", "gitdir: "+w.Root+"/Marlow.Git\n")
	if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1"); r.Exit != 0 {
		t.Errorf("by the stored names: exit %d, err %q", r.Exit, errb)
	}
}

// A partition of a worktree, or from a prior review, asked for by another name is another partition: the
// manifest that is there is not taken for its own.
func TestPartDiffManifestAskedByAnotherName(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	w, other, way := partOtherWorld(t, r.w)
	run := func(what string, exit int, wt, from, to string, more ...string) {
		t.Helper()
		got := base.Call(w, PartDiffMapVerb, append([]string{wt, r.refs[from], r.refs[to]}, more...)...)
		if got.Exit != exit || (exit != 0 && !strings.Contains(string(got.PrintedErr), "never overwritten")) {
			t.Errorf("%s: exit %d, %q, %q", what, got.Exit, got.Printed, got.PrintedErr)
		}
	}
	run("the first", 0, w.Root, "c0", "big", "--shard-dir", "run/sd/a")
	run("the same again", 0, w.Root, "c0", "big", "--shard-dir", "run/sd/a")
	run("the worktree by another name", 1, other, "c0", "big", "--shard-dir", "run/sd/a")
	run("a link whose text holds another name", 1, way, "c0", "big", "--shard-dir", "run/sd/a")
	narrow := func(prior string) []string {
		return []string{"--min-files", "1", "--shard-dir", "run/sd/n", "--narrow-from", prior}
	}
	run("the first narrowed", 0, w.Root, "big", "rework", narrow("run/code.md")...)
	run("the same narrowed again", 0, w.Root, "big", "rework", narrow(w.Root+"/run/code.md")...)
	run("the prior review by another name", 1, w.Root, "big", "rework", narrow(other+"/run/code.md")...)
	run("the prior review's directory by another name", 1, w.Root, "big", "rework", narrow(partDirOtherName(t, w.Root, "run")+"/code.md")...)
	// The work tree the prior review lies in, named by another name: the review is not relative to it.
	conf := partDocText(t, w.Root+"/.git/config")
	partDocWrite(t, w.Root+"/.git/config", conf+"[core]\n\tworktree = "+other+"\n")
	run("the prior review's work tree by another name", 1, w.Root, "big", "rework", narrow("run/code.md")...)
}

// A pass directory that could not be resolved once made is refused before anything is made.
func TestPartDirUnlistedPassParent(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	w, _ := basetest.World(t)
	partDocWrite(t, partDirInState(w.Root), partDocThree)
	shards := w.Root + "/" + record.OutputName + "/planning-artifacts/s3/shards"
	if err := os.MkdirAll(shards, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(shards, 0o333)
	r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1")
	os.Chmod(shards, 0o755)
	if r.Exit == 0 || out != "" || !strings.Contains(errb, "cannot resolve") {
		t.Errorf("exit %d, out %q, err %q", r.Exit, out, errb)
	}
	if names, err := os.ReadDir(shards); err != nil || len(names) != 0 {
		t.Errorf("a refused run left %d name(s) behind, %v", len(names), err)
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1"); r.Exit != 0 {
		t.Errorf("once it can be listed: exit %d, err %q", r.Exit, errb)
	}
}

// A repair directory that could not be resolved once made is refused before anything is made.
func TestPartSubjectSplitUnlistedParent(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	w, commit := partSubjWorld(t, "two")
	closed := w.Root + "/Closed"
	if err := os.Mkdir(closed, 0o333); err != nil {
		t.Fatal(err)
	}
	os.Chmod(closed, 0o333)
	r, out, errb := partDocVerb(w, PartSubjectSplitVerb, "3", closed+"/rep", "--base", commit)
	os.Chmod(closed, 0o755)
	if r.Exit == 0 || !strings.Contains(errb, "cannot resolve") {
		t.Errorf("exit %d, out %q, err %q", r.Exit, out, errb)
	}
	if names, err := os.ReadDir(closed); err != nil || len(names) != 0 {
		t.Errorf("a refused split left %d name(s) behind, %v", len(names), err)
	}
	if r, _, errb := partDocVerb(w, PartSubjectSplitVerb, "3", closed+"/rep", "--base", commit); r.Exit != 0 {
		t.Errorf("once it can be listed: exit %d, err %q", r.Exit, errb)
	}
}

// The same one directory further up: with the pass directory's parent there or not, a sprint directory that
// cannot be listed is refused before anything is made.
func TestPartDirUnlistedAbove(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	for _, shardsThere := range []bool{true, false} {
		w, _ := basetest.World(t)
		partDocWrite(t, partDirInState(w.Root), partDocThree)
		sprint := w.Root + "/" + record.OutputName + "/planning-artifacts/s3"
		if shardsThere {
			if err := os.Mkdir(sprint+"/shards", 0o755); err != nil {
				t.Fatal(err)
			}
		}
		before, _ := os.ReadDir(sprint)
		os.Chmod(sprint, 0o333)
		r, out, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1")
		os.Chmod(sprint, 0o755)
		if r.Exit == 0 || out != "" {
			t.Errorf("parent there %v: exit %d, out %q, err %q", shardsThere, r.Exit, out, errb)
		}
		after, _ := os.ReadDir(sprint)
		inside, _ := os.ReadDir(sprint + "/shards")
		if len(after) != len(before) || len(inside) != 0 {
			t.Errorf("parent there %v: a refused run made something: %d name(s) became %d, %d inside", shardsThere, len(before), len(after), len(inside))
		}
		if r, _, errb := partDocVerb(w, PartDirVerb, partDirInState(w.Root), "1"); r.Exit != 0 {
			t.Errorf("parent there %v, once it can be listed: exit %d, err %q", shardsThere, r.Exit, errb)
		}
	}
}

// A pass whose earlier round cannot be placed under the present rules or before them, because the marker file
// cannot be read, is refused before its directory is made.
func TestPartDirRoundMarkerUnread(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser reads every file: nothing to check")
	}
	w, plan, prd := partDirWorld(t)
	if r, _, errb := partDocVerb(w, PartDirVerb, prd, "1", "--sprint", "3"); r.Exit != 0 {
		t.Fatal(errb)
	}
	partDocWrite(t, plan+"/s3/prd-repair-p1.md", "x")
	marker := plan + "/s3/shards/prd-p1/.era"
	if err := os.Chmod(marker, 0); err != nil {
		t.Fatal(err)
	}
	r, out, errb := partDocVerb(w, PartDirVerb, prd, "2", "--sprint", "3")
	os.Chmod(marker, 0o644)
	if r.Exit != 2 || out != "" || !strings.Contains(errb, "cannot tell whether pass 1 of prd owes its commit") || strings.Contains(errb, "SKIP") || partDocExists(w, plan+"/s3/shards/prd-p2") {
		t.Errorf("exit %d, out %q, err %q", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, prd, "2", "--sprint", "3"); r.Exit != 1 || !strings.Contains(errb, "pass 1's accepted repair is uncommitted") {
		t.Errorf("once it can be read: exit %d, err %q", r.Exit, errb)
	}
}

// git that cannot say whether the round before is committed refuses the pass; with no repository there is
// nothing to commit, and the pass opens.
func TestPartDirRoundGitCannotAnswer(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser reads every file: nothing to check")
	}
	w, plan, prd := partDirWorld(t)
	if r, _, errb := partDocVerb(w, PartDirVerb, prd, "1", "--sprint", "3"); r.Exit != 0 {
		t.Fatal(errb)
	}
	partDocWrite(t, plan+"/s3/prd-repair-p1.md", "x")
	index := w.Root + "/.git/index"
	if err := os.Chmod(index, 0); err != nil {
		t.Fatal(err)
	}
	r, out, errb := partDocVerb(w, PartDirVerb, prd, "2", "--sprint", "3")
	os.Chmod(index, 0o644)
	if r.Exit != 2 || out != "" || !strings.Contains(errb, "git cannot say whether") || partDocExists(w, plan+"/s3/shards/prd-p2") {
		t.Errorf("exit %d, out %q, err %q", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, prd, "2", "--sprint", "3"); r.Exit != 1 || !strings.Contains(errb, "pass 1's accepted repair is uncommitted") {
		t.Errorf("once git can answer: exit %d, err %q", r.Exit, errb)
	}

	bare, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	epic := partDirInState(bare)
	if r, _, errb := partDocVerb(w, PartDirVerb, epic, "1"); r.Exit != 0 {
		t.Fatal(errb)
	}
	partDocWrite(t, filepath.Dir(epic)+"/epic-repair-p1.md", "x")
	// git takes an empty .git for no repository, and it does not say that there is none.
	os.Mkdir(bare+"/.git", 0o755)
	for _, pass := range []string{"1", "2"} {
		if r, _, errb := partDocVerb(w, PartDirVerb, epic, pass); r.Exit != 2 || !strings.Contains(errb, "git cannot name the repository that holds") {
			t.Errorf("a repository git cannot read, pass %s: exit %d, err %q", pass, r.Exit, errb)
		}
	}
	os.Remove(bare + "/.git")
	// git answers where the repository is, and nothing from the question about the round on.
	basetest.EmptyAt(t, w, bare)
	silent, run := false, w.Run
	quiet := w
	quiet.Run = func(c base.Cmd) base.Out {
		if silent = silent || slices.Contains(c.Argv, "status"); silent {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	if r, _, errb := partDocVerb(quiet, PartDirVerb, epic, "2"); r.Exit != 2 || !strings.Contains(errb, "git cannot say whether") {
		t.Errorf("git that stops answering: exit %d, err %q", r.Exit, errb)
	}
	os.RemoveAll(bare + "/.git")
	if r, _, errb := partDocVerb(w, PartDirVerb, epic, "2"); r.Exit != 0 || strings.Contains(errb, "SKIP") {
		t.Errorf("no repository: exit %d, err %q", r.Exit, errb)
	}
}

// A linked worktree that git names by another name than the stored one still holds a copy that is compared
// with the main checkout's.
func TestPartDirLinkedWorktreeNamedOtherwise(t *testing.T) {
	w, _, places := partDirLinkedMade.Copy(t)
	away := filepath.Dir(places["linked"])
	other := partDirOtherName(t, away, "linked")
	if other == "" {
		t.Skip(partNoOtherName)
	}
	other = away + "/" + other
	conf := partDocText(t, w.Root+"/.git/config")
	partDocWrite(t, w.Root+"/.git/config", conf+"[extensions]\n\tworktreeConfig = true\n")
	partDocWrite(t, w.Root+"/.git/worktrees/linked/config.worktree", "[core]\n\tworktree = "+other+"\n")
	there := w
	there.Cwd = other
	if r, _, errb := partDocVerb(there, PartDirVerb, other+"/notes/design.md", "1", "--sprint", "3"); r.Exit != 0 {
		t.Errorf("the same text: exit %d, err %q", r.Exit, errb)
	}
	partDocWrite(t, other+"/notes/design.md", partDocThree+"more\n")
	if r, _, errb := partDocVerb(there, PartDirVerb, other+"/notes/design.md", "2", "--sprint", "3"); r.Exit != 1 || !strings.Contains(errb, "differs from, or has no counterpart at") {
		t.Errorf("another text: exit %d, err %q", r.Exit, errb)
	}
}

// An artifact in a linked worktree lies outside the state directory's checkout: each path is asked for in its
// own, and the pass opens when both are committed.
func TestPartDirRoundInLinkedWorktree(t *testing.T) {
	w, _, places := partDirLinkedMade.CopyToChange(t, basetest.BetweenRuns)
	plan, _ := partDirPaths(w)
	tree := places["linked"]
	there := w
	there.Cwd = tree
	run := func(pass string) (int, string) {
		r, _, errb := partDocVerb(there, PartDirVerb, "notes/design.md", pass, "--sprint", "3")
		return r.Exit, errb
	}
	if exit, says := run("1"); exit != 0 {
		t.Fatal(says)
	}
	partDocWrite(t, plan+"/s3/design-repair-p1.md", "x")
	if exit, says := run("2"); exit != 1 || !strings.Contains(says, "pass 1's accepted repair is uncommitted") {
		t.Errorf("the repair is not committed: exit %d, err %q", exit, says)
	}
	partDocCommit(t, w)
	if exit, says := run("2"); exit != 0 {
		t.Errorf("both committed: exit %d, err %q", exit, says)
	}
}

// A split's directory is under the project only when both can be resolved.
func TestPartSubjInsideUnresolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := top + "/Shut/Proj"
	if err := os.MkdirAll(root+"/docs", 0o755); err != nil {
		t.Fatal(err)
	}
	w := base.World{Root: root, Cwd: root, FS: base.OSFS(root)} // told of no project: every closed listing refuses
	if !partSubjInside(w, root+"/docs", root+"/docs") {
		t.Fatal("while the root resolves, a directory in it is inside")
	}
	t.Cleanup(func() { os.Chmod(top+"/Shut", 0o755) })
	os.Chmod(top+"/Shut", 0o111)
	if partSubjInside(w, root+"/docs", root+"/docs") {
		t.Error("the root cannot be resolved, and a directory was taken as inside it")
	}
}

// A slash at the end of the path says nothing of what is there: a file and a path to nothing get the record they get
// without it, and a directory gets none either way.
func TestPartDirSlash(t *testing.T) {
	w, _ := basetest.World(t)
	plan := filepath.Dir(partDirInState(w.Root))
	partDocWrite(t, plan+"/file.md", partDocThree)
	partDocWrite(t, plan+"/stories/one.md", partDocThree)
	for name, want := range map[string]string{"file.md": record.PartMapMapped, "gone.md": record.PartMapUnread, "stories": ""} {
		var got [2]record.PartMapRecord
		for i, slash := range []string{"", "/"} {
			pass := strconv.Itoa(i + 1)
			dir := plan + "/shards/" + strings.TrimSuffix(name, ".md") + "-p" + pass
			r, out, errb := partDocVerb(w, PartDirVerb, plan+"/"+name+slash, pass)
			if r.Exit != 0 || out != dir+"\n" || !partDocExists(w, dir) {
				t.Fatalf("%s%s: %d %q %s", name, slash, r.Exit, out, errb)
			}
			if there := partDocExists(w, dir+"/"+record.PartMapName); there != (want != "") {
				t.Errorf("%s%s: a record is there: %v", name, slash, there)
			} else if there {
				rec, err := record.PartMapRead(w, dir)
				if err != nil || rec.Answer != want || rec.Files[0].Path != plan+"/"+name {
					t.Errorf("%s%s: %+v %v", name, slash, rec, err)
				}
				rec.Pass = 0
				got[i] = rec
			}
		}
		if !reflect.DeepEqual(got[0], got[1]) {
			t.Errorf("%s: %+v without the slash, %+v with it", name, got[0], got[1])
		}
	}
}
