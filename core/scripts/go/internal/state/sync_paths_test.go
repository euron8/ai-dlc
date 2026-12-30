package state

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	syncPathsTestPlan = syncPathsHome + "/planning-artifacts"
	syncPathsTestDecl = "docs/declared-paths.txt" // where the test's project declares its own areas and ids
)

// syncPathsTree is a World whose root holds the declaring files and the given files, all committed.
type syncPathsTree struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

// The states of the path rule: a project that declares its artifact paths, with nothing else in it or with the three files.
var (
	syncPathsDeclaredOnly      = basetest.Prepare(syncPathsDeclare)
	syncPathsDeclaredInstalled = basetest.Prepare(syncPathsDeclare, basetest.Installed())
	syncPathsThreeMade         = basetest.Prepare(func(m *basetest.Making) error {
		files := syncPathsTestFiles(m.World.Layout, "")
		maps.Copy(files, syncPathsThree)
		return sessionTestCommit(m.World, "x", files)
	})
)

func syncPathsDeclare(m *basetest.Making) error {
	return sessionTestCommit(m.World, "x", syncPathsTestFiles(m.World.Layout, ""))
}

func syncPathsCopy(t *testing.T, made *basetest.Prepared) syncPathsTree {
	t.Helper()
	w, c, _ := made.Copy(t)
	return syncPathsTree{t, w, c}
}

// syncPathsToChange is syncPathsCopy for a test that changes the repository with git, and says why.
func syncPathsToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange) syncPathsTree {
	t.Helper()
	w, c, _ := made.CopyToChange(t, why)
	return syncPathsTree{t, w, c}
}

// syncPathsNew commits files of the test's own on top of the declaration.
func syncPathsNew(t *testing.T, files map[string]string, opts ...basetest.Option) syncPathsTree {
	t.Helper()
	return syncPathsOn(t, syncPathsDeclaredOnly, files, opts...)
}

func syncPathsOn(t *testing.T, made *basetest.Prepared, files map[string]string, opts ...basetest.Option) syncPathsTree {
	t.Helper()
	w, c, _ := made.CopyToChange(t, basetest.OnlyThisTest, opts...)
	x := syncPathsTree{t, w, c}
	for p, text := range files {
		x.put(p, text)
	}
	x.commit()
	return x
}

// declare writes the grammar, the contract and the project's own declaration for the tree's layout.
func (x syncPathsTree) declare(own string) {
	for rel, text := range syncPathsTestFiles(x.w.Layout, own) {
		x.put(rel, text)
	}
}

func syncPathsTestFiles(layout base.Layout, own string) map[string]string {
	skill := "core/skills/ai-dlc/"
	if layout == base.Installed {
		skill = ".claude/skills/ai-dlc/"
	}
	r := syncPathsTestRules()
	return map[string]string{
		skill + "artifact-path-grammar.md": "```\nareas:\n  " + strings.Join(r.Areas, "\n  ") + "\n```\n\n```scan-roots\n" + strings.Join(r.Roots, "\n") + "\n```\n",
		skill + "layer-contract.yaml":      "consumer_artifact_paths_file: " + syncPathsTestDecl + "\n",
		syncPathsTestDecl:                  own,
	}
}

func (x syncPathsTree) put(p, text string) {
	x.t.Helper()
	at := filepath.Join(x.w.Root, p)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x syncPathsTree) git(args ...string) string {
	x.t.Helper()
	out := base.Git(x.w, x.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@invalid", "-c", "commit.gpgsign=false", "-c", "core.quotePath=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		x.t.Fatalf("git %q: %v %s", args, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

func (x syncPathsTree) commit() {
	x.t.Helper()
	x.git("add", "-A", "-f")
	x.git("commit", "-q", "--allow-empty", "-m", "x")
}

func (x syncPathsTree) has(p string) bool {
	_, err := os.Lstat(filepath.Join(x.w.Root, p))
	return err == nil
}

func (x syncPathsTree) text(p string) string {
	b, err := os.ReadFile(filepath.Join(x.w.Root, p))
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// clean fails the test when the tree or the index differs from the last commit, or a directory was left.
func (x syncPathsTree) clean(label string, gone ...string) {
	x.t.Helper()
	if st := x.git("status", "--porcelain"); st != "" {
		x.t.Errorf("%s: the tree is not as it was:\n%s", label, st)
	}
	for _, d := range gone {
		if x.has(d) {
			x.t.Errorf("%s: %s was left", label, d)
		}
	}
}

func (x syncPathsTree) want(r base.Result, exit int, outcome string) {
	x.t.Helper()
	if r.Exit != exit || r.Values["outcome"] != outcome {
		x.t.Fatalf("exit %d outcome %q, want %d %q\n%s%s", r.Exit, r.Values["outcome"], exit, outcome, x.c.Stdout(), x.c.Stderr())
	}
}

func syncPathsRulesOf(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, strings.TrimPrefix(f.Rule, "sync-paths-")+" "+f.Path)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// syncPathsHook is a file system that tells a test what is about to be read and what was renamed.
type syncPathsHook struct {
	base.FS
	read    func(p string)
	renamed func(from, to string)
}

func (h syncPathsHook) ReadFile(p string) ([]byte, error) {
	if h.read != nil {
		h.read(p)
	}
	return h.FS.ReadFile(p)
}

func (h syncPathsHook) Rename(from, to string) error {
	err := h.FS.Rename(from, to)
	if h.renamed != nil {
		h.renamed(from, to)
	}
	return err
}

func syncPathsIsUpdate(c base.Cmd) bool { return len(c.Argv) > 1 && c.Argv[1] == "update-index" }

var syncPathsThree = map[string]string{
	"docs/reviews/s1-a.md": "a\n", "docs/reviews/s2-b.md": "b\n", "docs/reviews/s3-c.md": "c\n",
}

// The dry run changes nothing, and what it hands on is what the apply does, in number and order.
func TestSyncPathsPlanThenApply(t *testing.T) {
	for name, made := range map[string]*basetest.Prepared{"distribution": syncPathsDeclaredOnly, "installed": syncPathsDeclaredInstalled} {
		t.Run(name, func(t *testing.T) {
			story := syncPathsTestPlan + "/stories/"
			x := syncPathsOn(t, made, map[string]string{
				"docs/retro/sprint-299.md":          "r\n",
				"docs/reviews/s12-caf\u00e9 [x].md": "e\n",
				"docs/reviews/s13/kept.md":          "k\n",
				"docs/reviews/s1-s2-two.md":         "2\n",
				story + "bug-124-x.md":              "**Sprint:** S72\r\n",
				story + "story-102-1-y.md":          "**Sprint:** 53\n",
				story + "story-103-1-z.md":          "**Sprint:** TBD\n",
			})
			before := x.git("ls-files", "-s")
			plan := SyncArtifactPaths(x.w, nil)
			x.want(plan, 0, "planned")
			x.clean("dry run")
			if x.git("ls-files", "-s") != before {
				t.Error("the dry run changed the index")
			}
			if plan.Values["planned"] != "4" || plan.Values["refused"] != "2" {
				t.Errorf("%v", plan.Values)
			}
			if got := syncPathsRulesOf(plan); got != "ambiguous docs/reviews/s1-s2-two.md\nstory-no-sprint "+story+"story-103-1-z.md" {
				t.Errorf("refused:\n%s", got)
			}
			from, to := strings.Split(plan.Values["sources"], "\n"), strings.Split(plan.Values["destinations"], "\n")
			var pairs []string
			for i := range from {
				pairs = append(pairs, from[i]+"\t"+to[i])
			}
			want := []string{
				story + "bug-124-x.md\t" + syncPathsTestPlan + "/s72/stories/bug-124-x.md",
				story + "story-102-1-y.md\t" + syncPathsTestPlan + "/s53/stories/story-1-y.md",
				"docs/retro/sprint-299.md\tdocs/retro/s299/retro.md",
				"docs/reviews/s12-caf\u00e9 [x].md\tdocs/reviews/s12/caf\u00e9 [x].md",
			}
			if strings.Join(pairs, "\n") != strings.Join(want, "\n") {
				t.Errorf("pairs:\n%s", strings.Join(pairs, "\n"))
			}
			done := SyncArtifactPaths(x.w, []string{"--apply"})
			x.want(done, 0, "applied")
			if done.Values["moved"] != "4" || done.Values["planned"] != "4" || done.Values["refused"] != "2" {
				t.Errorf("%v", done.Values)
			}
			var rows []string
			for _, l := range want {
				rows = append(rows, "R100\t"+l)
			}
			got := strings.Split(strings.TrimSuffix(x.git("diff", "--cached", "--name-status", "-M"), "\n"), "\n")
			sort.Strings(rows)
			sort.Strings(got)
			if strings.Join(got, "\n") != strings.Join(rows, "\n") {
				t.Errorf("staged:\n%s", strings.Join(got, "\n"))
			}
			if rest := x.git("diff", "--name-status") + x.git("ls-files", "-o"); rest != "" {
				t.Errorf("tree and index differ:\n%s", rest)
			}
			if !strings.Contains(x.c.Stdout(), "VERDICT: 4 of 4 planned move(s) applied") {
				t.Errorf("%s", x.c.Stdout())
			}
		})
	}
}

func TestSyncPathsNothingToMove(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/s3/a.md": "a\n", "docs/reviews/notes.md": "n\n"})
	for _, args := range [][]string{nil, {"--apply"}} {
		if r := SyncArtifactPaths(x.w, args); r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" || r.Values["planned"] != "0" || r.Values["refused"] != "0" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	x.put("docs/reviews/s3-s4-b.md", "b\n")
	x.put("docs/reviews/s5-tab\there.md", "t\n")
	x.commit()
	for _, args := range [][]string{nil, {"--apply"}} {
		r := SyncArtifactPaths(x.w, args)
		x.want(r, 1, "refused")
		if got := syncPathsRulesOf(r); r.Status != "" || r.Values["refused"] != "2" || got != "ambiguous docs/reviews/s3-s4-b.md\nunsafe-name \"docs/reviews/s5-tab\\there.md\"" {
			t.Errorf("%v: %+v", args, r)
		}
		x.clean("refused")
	}
}

func TestSyncPathsCannotRun(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	for _, args := range [][]string{{"--root", "."}, {"--grammar"}, {"apply"}} {
		if r := SyncArtifactPaths(x.w, args); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	failing := func(word string) base.World {
		w := x.w
		w.Run = func(c base.Cmd) base.Out {
			if len(c.Argv) > 1 && c.Argv[1] == word {
				return base.Out{Exit: 128}
			}
			return x.w.Run(c)
		}
		return w
	}
	for _, word := range []string{"rev-parse", "ls-files", "status"} {
		if r := SyncArtifactPaths(failing(word), []string{"--apply"}); r.Exit != 2 || r.Status != "" {
			t.Errorf("git %s failing: %+v", word, r)
		}
	}
	bare := x.w
	bare.Root = t.TempDir()
	if r := SyncArtifactPaths(bare, nil); r.Exit != 2 {
		t.Errorf("no repository: %+v", r)
	}
	if r := SyncArtifactPaths(x.w, []string{"--grammar", "none.md"}); r.Exit != 2 {
		t.Errorf("no such grammar: %+v", r)
	}
	second := x.w
	second.Run = func(c base.Cmd) base.Out {
		if strings.HasSuffix(strings.Join(c.Argv, " "), "ls-files -z") {
			return base.Out{Exit: 128}
		}
		return x.w.Run(c)
	}
	if r := SyncArtifactPaths(second, []string{"--apply"}); r.Exit != 2 || r.Status != "" {
		t.Errorf("the listing of the whole index failing: %+v", r)
	}
	x.clean("nothing could run")

	x.put("untracked.txt", "u\n")
	if r := SyncArtifactPaths(x.w, []string{"--apply"}); r.Exit != 2 || !strings.Contains(x.c.Stderr(), "dirty") {
		t.Errorf("a dirty tree: %+v", r)
	}
	if !x.has("docs/reviews/s1-a.md") {
		t.Error("a dirty tree was moved")
	}
	x.want(SyncArtifactPaths(x.w, nil), 0, "planned") // the dry run needs no clean tree
}

// --grammar is taken from where the caller stands.
func TestSyncPathsGrammarFromCwd(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"notes/s3-a.md": "a\n"}, basetest.In("here"))
	x.put("here/g.md", "areas:\n  notes\n```scan-roots\nnotes \n```\n")
	r := SyncArtifactPaths(x.w, []string{"--grammar", "g.md"})
	x.want(r, 0, "planned")
	if r.Values["destinations"] != "notes/s3/a.md" {
		t.Errorf("%v", r.Values)
	}
}

// A root that is a directory inside the work tree: the index is still given whole paths.
func TestSyncPathsRootInsideWorkTree(t *testing.T) {
	x := syncPathsToChange(t, syncPathsDeclaredOnly, basetest.OnlyThisTest)
	x.w.Root += "/sub"
	x.declare("")
	x.put("docs/reviews/s3-a.md", "a\n")
	x.commit()
	x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 0, "applied")
	if got := x.git("diff", "--cached", "--name-status", "-M"); got != "R100\tsub/docs/reviews/s3-a.md\tsub/docs/reviews/s3/a.md\n" {
		t.Errorf("%s", got)
	}
}

// A destination that is taken, in every way it can be, is refused at the plan; its neighbour moves.
func TestSyncPathsDestinationTaken(t *testing.T) {
	for _, c := range []struct {
		label string
		files map[string]string
		seed  func(x syncPathsTree)
		want  string
	}{
		{"a file", map[string]string{"docs/reviews/s1/a.md": "other\n"}, nil, "dest-exists docs/reviews/s1-a.md"},
		{"a dangling link", nil, func(x syncPathsTree) { x.link("nowhere", "docs/reviews/s1/a.md") }, "dest-exists docs/reviews/s1-a.md"},
		{"a file above it", map[string]string{"docs/reviews/s1": "file\n"}, nil,
			"dest-exists docs/reviews/s1-a.md"},
		{"a link above it", nil, func(x syncPathsTree) { x.link("../retro", "docs/reviews/s1") }, "dest-exists docs/reviews/s1-a.md"},
		{"two sources", map[string]string{"docs/reviews/sprint-1-a.md": "other\n"}, nil,
			"collision docs/reviews/s1-a.md\ncollision docs/reviews/sprint-1-a.md"},
		{"a file that is not tracked, and ignored", map[string]string{".gitignore": "/docs/reviews/s1/\n"}, func(x syncPathsTree) { x.put("docs/reviews/s1/a.md", "other\n") },
			"dest-exists docs/reviews/s1-a.md"},
		{"a tracked file that is not on disk", map[string]string{"docs/reviews/s1/a.md": "other\n"}, func(x syncPathsTree) {
			x.git("update-index", "--skip-worktree", "docs/reviews/s1/a.md")
			if err := os.RemoveAll(filepath.Join(x.w.Root, "docs/reviews/s1")); err != nil {
				t.Fatal(err)
			}
		}, "dest-exists docs/reviews/s1-a.md"},
		{"a submodule above it", nil, func(x syncPathsTree) { x.submodule("docs/reviews/s1") }, "dest-exists docs/reviews/s1-a.md"},
		{"a submodule in another letter case", nil, func(x syncPathsTree) { x.submodule("docs/reviews/S1") },
			"dest-exists docs/reviews/S1\ndest-exists docs/reviews/s1-a.md"},
		{"a tracked file, not on disk, above it", map[string]string{"docs/reviews/s1": "file\n"}, func(x syncPathsTree) {
			x.git("update-index", "--skip-worktree", "docs/reviews/s1")
			if err := os.Remove(filepath.Join(x.w.Root, "docs/reviews/s1")); err != nil {
				t.Fatal(err)
			}
		}, "dest-exists docs/reviews/s1-a.md"},
	} {
		t.Run(c.label, func(t *testing.T) {
			files := map[string]string{"docs/reviews/s1-a.md": "a\n", "docs/reviews/s2-b.md": "b\n"}
			for p, text := range c.files {
				files[p] = text
			}
			x := syncPathsNew(t, files)
			if strings.HasSuffix(c.label, "above it") {
				// `s1` is itself a tracked file of sprint 1, and its own destination lies below it.
				c.want = "dest-exists docs/reviews/s1\n" + c.want
			}
			if c.seed != nil {
				c.seed(x)
				if !strings.Contains(c.label, "tracked") {
					x.commit()
				}
			}
			plan := SyncArtifactPaths(x.w, nil)
			x.want(plan, 0, "planned")
			if got := syncPathsRulesOf(plan); got != c.want {
				t.Errorf("refused:\n%s\nwant\n%s", got, c.want)
			}
			x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 0, "applied")
			if got := x.git("diff", "--cached", "--name-status", "-M"); got != "R100\tdocs/reviews/s2-b.md\tdocs/reviews/s2/b.md\n" {
				t.Errorf("staged:\n%s", got)
			}
		})
	}
}

// An area may lie outside every scan root; what the index holds there, which the scan does not read, is still seen.
func TestSyncPathsAreaOutsideRoots(t *testing.T) {
	for label, seed := range map[string]func(x syncPathsTree){
		"a submodule above the destination":  func(x syncPathsTree) { x.submodule("notes/s1") },
		"the destination, not on disk":       func(x syncPathsTree) { x.offDisk("notes/s1", "notes/s1/in/a.md") },
		"below the destination, not on disk": func(x syncPathsTree) { x.offDisk("notes/s1", "notes/s1/in/a.md/x") },
	} {
		t.Run(label, func(t *testing.T) {
			x := syncPathsNew(t, map[string]string{"notes/in/s1-a.md": "a\n", "notes/in/s2-b.md": "b\n"})
			x.put("g.md", "areas:\n  notes\n```scan-roots\nnotes/in\n```\n")
			seed(x)
			x.commit()
			held := x.git("ls-files", "-s", "notes/s1")
			x.want(SyncArtifactPaths(x.w, []string{"--grammar", "g.md"}), 0, "planned")
			r := SyncArtifactPaths(x.w, []string{"--grammar", "g.md", "--apply"})
			x.want(r, 0, "applied")
			if got := syncPathsRulesOf(r); got != "dest-exists notes/in/s1-a.md" {
				t.Errorf("refused:\n%s", got)
			}
			if got := x.git("ls-files", "-s", "notes/s1"); held == "" || got != held {
				t.Errorf("the index held %q and holds %q", held, got)
			}
		})
	}
}

// offDisk puts a file into the index alone, as a sparse checkout leaves it; dir is removed from the disk.
func (x syncPathsTree) offDisk(dir, at string) {
	x.t.Helper()
	x.put(at, "other\n")
	x.git("add", "--", at)
	x.git("update-index", "--skip-worktree", at)
	if err := os.RemoveAll(filepath.Join(x.w.Root, dir)); err != nil {
		x.t.Fatal(err)
	}
}

// submodule puts an entry of a submodule that is not checked out into the index, with its empty directory.
func (x syncPathsTree) submodule(at string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Join(x.w.Root, at), 0o755); err != nil {
		x.t.Fatal(err)
	}
	x.git("update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSuffix(x.git("rev-parse", "HEAD"), "\n")+","+at)
}

func (x syncPathsTree) link(to, at string) {
	x.t.Helper()
	at = filepath.Join(x.w.Root, at)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		x.t.Fatal(err)
	}
}

// folds skips the test on a volume that tells `A` from `a`.
func (x syncPathsTree) folds() {
	x.t.Helper()
	if x.put("case-probe", ""); !x.has("CASE-PROBE") {
		x.t.Skip("this volume tells letter case apart, so no name leads to a file spelled otherwise")
	}
	if err := os.Remove(filepath.Join(x.w.Root, "case-probe")); err != nil {
		x.t.Fatal(err)
	}
}

func TestSyncPathsLetterCase(t *testing.T) {
	x := syncPathsNew(t, map[string]string{
		"docs/reviews/S3/a.md":    "a\n", // its destination is itself under another case
		"docs/reviews/s4-B.md":    "b\n", // its destination is there as another file, b.md
		"docs/reviews/s4/b.md":    "other\n",
		"docs/reviews/s5-C.md":    "c\n", // these two want names the volume takes as one
		"docs/reviews/s5-c-.md":   "c2\n",
		"docs/reviews/s6-far.md":  "f\n",
		"docs/reviews/S6/near.md": "n\n",
	})
	x.folds()
	plan := SyncArtifactPaths(x.w, nil)
	x.want(plan, 0, "planned")
	if got := syncPathsRulesOf(plan); got != "collision docs/reviews/s5-C.md\ncollision docs/reviews/s5-c-.md\ndest-exists docs/reviews/s4-B.md" {
		t.Errorf("refused:\n%s", got)
	}
	x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 0, "applied")
	want := "R100\tdocs/reviews/S3/a.md\tdocs/reviews/s3/a.md\nR100\tdocs/reviews/s6-far.md\tdocs/reviews/s6/far.md\nR100\tdocs/reviews/S6/near.md\tdocs/reviews/s6/near.md\n"
	if got := x.git("diff", "--cached", "--name-status", "-M"); got != want {
		t.Errorf("staged:\n%s", got)
	}
	if x.text("docs/reviews/s3/a.md") != "a\n" || x.text("docs/reviews/s4/b.md") != "other\n" {
		t.Error("the wrong bytes are there")
	}
}

func TestSyncPathsLetterCasePutBack(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/S3/a.md": "a\n"})
	x.folds()
	x.put(".git/index.lock", "")
	x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 1, "failed")
	if err := os.Remove(filepath.Join(x.w.Root, ".git/index.lock")); err != nil {
		t.Fatal(err)
	}
	x.clean("put back")
	if names, _ := x.w.FS.ReadDir(x.w.Root + "/docs/reviews"); strings.Join(names, " ") != "S3" {
		t.Errorf("%q", names)
	}
}

// The index entry of the source is carried over: no filter reads the file again.
func TestSyncPathsKeepsBlobAndMode(t *testing.T) {
	x := syncPathsToChange(t, syncPathsDeclaredOnly, basetest.OnlyThisTest)
	x.put("docs/reviews/s3-crlf.md", "a\r\nb\r\n")
	at := filepath.Join(x.w.Root, "docs/reviews/s3-crlf.md")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(at, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
	x.commit()
	x.put(".gitattributes", "* text=auto\n")
	x.git("add", ".gitattributes")
	x.git("commit", "-q", "-m", "attributes")
	before, _, _ := strings.Cut(x.git("ls-files", "-s", "docs/reviews"), "\t")
	x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 0, "applied")
	after, _, _ := strings.Cut(x.git("ls-files", "-s", "docs/reviews"), "\t")
	if before != after || !strings.HasPrefix(before, "100755 ") {
		t.Errorf("%q became %q", before, after)
	}
	if hashed := x.git("hash-object", "docs/reviews/s3/crlf.md"); strings.Contains(before, strings.TrimSuffix(hashed, "\n")) {
		t.Error("hashing the file again gives the same blob, so this test shows nothing")
	}
}

func TestSyncPathsVerifiesEachFile(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	w := x.w
	w.FS = syncPathsHook{FS: x.w.FS, renamed: func(_, to string) {
		if strings.HasSuffix(to, "/s2/b.md") {
			if err := os.WriteFile(to, []byte("changed\n"), 0o644); err != nil {
				t.Error(err)
			}
		}
	}}
	r := SyncArtifactPaths(w, []string{"--apply"})
	x.want(r, 1, "failed")
	if !strings.Contains(x.c.Stderr(), "verification failed for docs/reviews/s2-b.md -> docs/reviews/s2/b.md") || r.Values["moved"] != "0" {
		t.Errorf("%v\n%s", r.Values, x.c.Stderr())
	}
	if st := x.git("status", "--porcelain"); st != " M docs/reviews/s2-b.md\n" {
		t.Errorf("%s", st)
	}
}

func TestSyncPathsIndexLocked(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	x.put(".git/index.lock", "")
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 1, "failed")
	if err := os.Remove(filepath.Join(x.w.Root, ".git/index.lock")); err != nil {
		t.Fatal(err)
	}
	x.clean("the index was locked", "docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3")
	x.want(SyncArtifactPaths(x.w, []string{"--apply"}), 0, "applied") // and the next run does it
}

// What stands in the way of a move back is left alone, and the file is named.
func TestSyncPathsPutBackNeverOverwrites(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	w := x.w
	w.Run = func(c base.Cmd) base.Out {
		if syncPathsIsUpdate(c) {
			x.put("docs/reviews/s2-b.md", "new\n")
			x.put("docs/reviews/s3/mine.md", "mine\n")
			return base.Out{Exit: 1}
		}
		return x.w.Run(c)
	}
	x.want(SyncArtifactPaths(w, []string{"--apply"}), 1, "failed")
	if x.text("docs/reviews/s2-b.md") != "new\n" || x.text("docs/reviews/s2/b.md") != "b\n" || x.text("docs/reviews/s3/mine.md") != "mine\n" {
		t.Error("a file was lost")
	}
	if !x.has("docs/reviews/s1-a.md") || !x.has("docs/reviews/s3-c.md") || x.has("docs/reviews/s1") {
		t.Error("the others were not put back")
	}
	var named []string
	for _, l := range strings.Split(x.c.Stderr(), "\n") {
		if strings.Contains(l, "was not moved back") {
			named = append(named, l)
		}
	}
	if len(named) != 1 || !strings.Contains(named[0], "docs/reviews/s2/b.md was not moved back to docs/reviews/s2-b.md") {
		t.Errorf("named: %q", named)
	}
}

// An index that cannot be read says nothing about what is staged: every file stays and is named.
func TestSyncPathsPutBackIndexUnread(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	w, broken := x.w, false
	w.Run = func(c base.Cmd) base.Out {
		if broken = broken || syncPathsIsUpdate(c); broken {
			return base.Out{Exit: 128}
		}
		return x.w.Run(c)
	}
	x.want(SyncArtifactPaths(w, []string{"--apply"}), 1, "failed")
	if n := strings.Count(x.c.Stderr(), "was not moved back"); n != 3 || !x.has("docs/reviews/s1/a.md") {
		t.Errorf("%d named\n%s", n, x.c.Stderr())
	}
}

// A failure in a later batch leaves the earlier ones staged, and says how many.
func TestSyncPathsSecondBatchFails(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < syncPathsBatch+3; i++ {
		files[fmt.Sprintf("docs/reviews/s1-%03d.md", i)] = fmt.Sprintln(i)
	}
	x := syncPathsNew(t, files)
	w, updates := x.w, 0
	w.Run = func(c base.Cmd) base.Out {
		if syncPathsIsUpdate(c) {
			if updates++; updates == 2 {
				return base.Out{Exit: 1}
			}
		}
		return x.w.Run(c)
	}
	r := SyncArtifactPaths(w, []string{"--apply"})
	x.want(r, 1, "failed")
	if r.Values["moved"] != fmt.Sprint(syncPathsBatch) {
		t.Errorf("%v", r.Values)
	}
	if n := strings.Count(x.git("diff", "--cached", "--name-status", "-M"), "R100\t"); n != syncPathsBatch {
		t.Errorf("%d staged", n)
	}
	if rest := x.git("diff", "--name-status") + x.git("ls-files", "-o"); rest != "" {
		t.Errorf("moved and not staged:\n%s", rest)
	}
}

// A file with no place to go is named, and stops no other.
func TestSyncPathsNamesAndGoesOn(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/sprint--7-s8.md": "a\n", "docs/reviews/s3-x.md": "b\n", "docs/my reviews/s4-x.md": "c\n"})
	for name, to := range map[string]string{"s5-link.md": "s3-x.md", "s6-gone.md": "none.md"} {
		if err := os.Symlink(to, filepath.Join(x.w.Root, "docs/reviews", name)); err != nil {
			t.Fatal(err)
		}
	}
	x.put("core/skills/ai-dlc/artifact-path-grammar.md", strings.Replace(x.text("core/skills/ai-dlc/artifact-path-grammar.md"), "scan-roots\n", "scan-roots\ndocs/my reviews\n", 1))
	x.commit()
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 0, "applied")
	if got := syncPathsRulesOf(r); got != "no-area docs/my reviews/s4-x.md\nno-file docs/reviews/s5-link.md\nno-file docs/reviews/s6-gone.md\nstill-refused docs/reviews/sprint--7-s8.md" {
		t.Errorf("named:\n%s", got)
	}
	if !x.has("docs/reviews/s3/x.md") || !x.has("docs/reviews/sprint--7-s8.md") || r.Values["moved"] != "1" {
		t.Errorf("%v\n%s", r.Values, x.git("ls-files"))
	}
}

// A move that cannot be made leaves its file and the tree as they were, is named, and stops no other.
func TestSyncPathsNotMoved(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/shut/s3-x.md": "a\n", "docs/reviews/s4-x.md": "b\n", "docs/reviews/s5-\u00c9.md": "c\n", "docs/reviews/sprint-5-\u00e9.md": "d\n"})
	x.folds()
	shut := filepath.Join(x.w.Root, "docs/reviews/shut")
	if err := os.Chmod(shut, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 1, "failed")
	if got := syncPathsRulesOf(r); got != "not-moved docs/reviews/shut/s3-x.md\nnot-moved docs/reviews/sprint-5-\u00e9.md" || r.Values["moved"] != "2" {
		t.Errorf("%v, named:\n%s", r.Values, got)
	}
	if x.text("docs/reviews/s4/x.md") != "b\n" || x.text("docs/reviews/s5/\u00c9.md") != "c\n" || x.text("docs/reviews/sprint-5-\u00e9.md") != "d\n" || x.has("docs/reviews/s3") {
		t.Errorf("not where they belong:\n%s", x.git("status", "--porcelain"))
	}
	if rest := x.git("diff", "--name-status") + x.git("ls-files", "-o"); rest != "" {
		t.Errorf("moved and not staged:\n%s", rest)
	}
}

func TestSyncPathsAreaWithASprint(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/sprint-5-pool/s6-a.md": "a\n"})
	x.declare("areas:\n  docs/reviews/sprint-5-pool\n")
	x.commit()
	x.want(SyncArtifactPaths(x.w, nil), 1, "refused") // the area names one sprint and the file another
	x.put("docs/reviews/sprint-5-pool/S5-b.md", "b\n")
	x.commit()
	for _, args := range [][]string{nil, {"--apply"}} {
		r := SyncArtifactPaths(x.w, args)
		x.want(r, 1, "refused")
		x.clean("refused")
		if len(r.Findings) != 2 {
			t.Errorf("%v", r.Findings)
		}
	}
	x.declare("not-sprint-ids:\n  sprint-5-pool\nareas:\n  docs/reviews/sprint-5-pool\n")
	x.commit()
	x.want(SyncArtifactPaths(x.w, nil), 0, "planned")
}

// syncPathsSignalled runs an apply whose undoing is e's, and fails the test on any rename after `after` is set.
func syncPathsSignalled(t *testing.T, x syncPathsTree, w base.World, h syncPathsHook, e *base.Exits, after *bool) base.Result {
	t.Helper()
	h.FS = x.w.FS
	h.renamed = func(from, to string) {
		if *after {
			t.Fatalf("renamed %s to %s after the exit function had run", from, to)
		}
	}
	w.FS = h
	return SyncArtifactPaths(w.WithExits(e), []string{"--apply"})
}

// A signal between two moves: what was moved goes back and nothing more is moved.
func TestSyncPathsSignalBetweenMoves(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	e, after := base.NewExits(), false
	w := x.w
	h := syncPathsHook{read: func(p string) {
		if strings.HasSuffix(p, "/s3-c.md") && !after { // two are moved; the third is about to be
			if !x.has("docs/reviews/s2/b.md") {
				t.Error("the second file was not moved yet, so this test shows nothing")
			}
			if p := e.Run(); len(p) > 0 {
				t.Errorf("panics: %v", p)
			}
			after = true
		}
	}}
	x.want(syncPathsSignalled(t, x, w, h, e, &after), 1, "failed")
	if !after {
		t.Fatal("the signal never came")
	}
	x.clean("a signal between two moves", "docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3")
	if !strings.Contains(x.c.Stderr(), "2 moved back, 0 staged") {
		t.Errorf("%s", x.c.Stderr())
	}
}

// The same with the runner's own way of ending on a signal, where the verb's World stops for good.
func TestSyncPathsEndOnSignal(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	e, after := base.NewExits(), false
	w := x.w
	w.Run = base.OSRunExits(w.Cwd, basetest.CleanEnv, e)
	w.FS = syncPathsHook{FS: x.w.FS}
	signalled := w.WithExits(e)
	h := syncPathsHook{read: func(p string) {
		if strings.HasSuffix(p, "/s3-c.md") && !after {
			if exit := base.EndOnSignal(signalled, "t", 15); exit != 143 {
				t.Errorf("exit %d", exit)
			}
			after = true
		}
	}}
	x.want(syncPathsSignalled(t, x, w, h, e, &after), 1, "failed")
	x.clean("ended on a signal", "docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3")
}

// A signal during the index update: the index itself says whether the update was made.
func TestSyncPathsSignalDuringIndexUpdate(t *testing.T) {
	for _, made := range []bool{false, true} {
		t.Run(fmt.Sprintf("update made %v", made), func(t *testing.T) {
			x := syncPathsCopy(t, syncPathsThreeMade)
			e, after := base.NewExits(), false
			w := x.w
			w.Run = func(c base.Cmd) base.Out {
				if !syncPathsIsUpdate(c) {
					return x.w.Run(c)
				}
				if made {
					if out := x.w.Run(c); out.Exit != 0 {
						t.Errorf("%s", out.Stderr)
					}
				}
				if p := e.Run(); len(p) > 0 {
					t.Errorf("panics: %v", p)
				}
				after = true
				return base.Out{Exit: 143}
			}
			x.want(syncPathsSignalled(t, x, w, syncPathsHook{}, e, &after), 1, "failed")
			if !after {
				t.Fatal("the signal never came")
			}
			if !made {
				x.clean("a signal before the update", "docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3")
				return
			}
			if n := strings.Count(x.git("diff", "--cached", "--name-status", "-M"), "R100\t"); n != 3 {
				t.Errorf("%d staged", n)
			}
			if rest := x.git("diff", "--name-status") + x.git("ls-files", "-o"); rest != "" {
				t.Errorf("tree and index differ:\n%s", rest)
			}
		})
	}
}

// An apply that ended well leaves its exit function nothing to undo.
func TestSyncPathsExitAfterSuccess(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	e := base.NewExits()
	x.want(SyncArtifactPaths(x.w.WithExits(e), []string{"--apply"}), 0, "applied")
	if p := e.Run(); len(p) > 0 || x.c.Stderr() != "" || !x.has("docs/reviews/s1/a.md") {
		t.Errorf("panics %v, said %q", p, x.c.Stderr())
	}
}

// A story whose file cannot be read is refused; its neighbour is not.
func TestSyncPathsStoryUnreadable(t *testing.T) {
	story := syncPathsTestPlan + "/stories/"
	x := syncPathsNew(t, map[string]string{story + "bug-1-a.md": "a\n", story + "bug-2-b.md": "b\n"})
	if err := os.Remove(filepath.Join(x.w.Root, story+"bug-1-a.md")); err != nil {
		t.Fatal(err)
	}
	r := SyncArtifactPaths(x.w, nil)
	x.want(r, 0, "planned")
	if got := syncPathsRulesOf(r); got != "story-no-sprint "+story+"bug-1-a.md" || r.Values["sources"] != story+"bug-2-b.md" {
		t.Errorf("%s\n%v", got, r.Values)
	}
}

// A directory that would become `..` once its sprint is out: the file beside it is not touched.
func TestSyncPathsNeverLeavesTheSprintDirectory(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/s1../foo.md": "mine\n", ".gitignore": "/docs/reviews/foo.md\n"})
	x.put("docs/reviews/foo.md", "other\n")
	before := x.git("ls-files", "-s")
	for _, args := range [][]string{nil, {"--apply"}} {
		r := SyncArtifactPaths(x.w, args)
		if got := syncPathsRulesOf(r); got != "unsafe-name docs/reviews/s1../foo.md" || r.Exit != 1 || r.Values["outcome"] != "refused" {
			t.Errorf("%v: %s\n%+v", args, got, r)
		}
		if x.text("docs/reviews/foo.md") != "other\n" || x.text("docs/reviews/s1../foo.md") != "mine\n" {
			t.Errorf("%v: the bytes changed", args)
		}
		if x.git("ls-files", "-s") != before {
			t.Errorf("%v: the index changed", args)
		}
		x.clean(fmt.Sprint(args), "docs/reviews/s1")
	}
}

// A sprint line that is not text names no sprint, and the number in the name does not take its place.
func TestSyncPathsStoryHeaderNoText(t *testing.T) {
	story := syncPathsTestPlan + "/stories/"
	x := syncPathsNew(t, map[string]string{story + "bug-224-y.md": "**Sprint:** 53 \xff\n", story + "bug-225-z.md": "**Sprint:** 53 \u00e9\n"})
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 0, "applied")
	if got := syncPathsRulesOf(r); got != "story-no-sprint "+story+"bug-224-y.md" {
		t.Errorf("refused:\n%s", got)
	}
	if !x.has(story+"bug-224-y.md") || !x.has(syncPathsTestPlan+"/s53/stories/bug-225-z.md") {
		t.Error("the wrong file was moved")
	}
}

// A story that leads to no regular file is not opened: what its header says is unknown, not absent.
func TestSyncPathsStoryNotRegular(t *testing.T) {
	story := syncPathsTestPlan + "/stories/"
	x := syncPathsNew(t, map[string]string{story + "bug-2-b.md": "b\n"})
	x.link(os.DevNull, story+"bug-1-a.md")
	x.commit()
	r := SyncArtifactPaths(x.w, nil)
	x.want(r, 0, "planned")
	if got := syncPathsRulesOf(r); got != "story-no-sprint "+story+"bug-1-a.md" || r.Values["sources"] != story+"bug-2-b.md" {
		t.Errorf("%s\n%v", got, r.Values)
	}
}

// A story that is a link is not read through: the header of the file it leads to is not the story's own.
func TestSyncPathsStoryLinkToFile(t *testing.T) {
	story := syncPathsTestPlan + "/stories/"
	x := syncPathsNew(t, map[string]string{"docs/real.md": "**Sprint:** 53\n", story + "bug-2-b.md": "b\n"})
	x.link("../../../docs/real.md", story+"bug-1-a.md")
	x.commit()
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 0, "applied")
	if got := syncPathsRulesOf(r); got != "story-no-sprint "+story+"bug-1-a.md" || r.Values["moved"] != "1" {
		t.Errorf("%s\n%v", got, r.Values)
	}
}

// A second name of the source's own file at the destination is a file there, not the source spelled otherwise.
func TestSyncPathsDestinationHardLink(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/s1-a.md": "a\n", "docs/reviews/s2-b.md": "b\n", ".gitignore": "/docs/reviews/s1/\n"})
	if err := os.MkdirAll(filepath.Join(x.w.Root, "docs/reviews/s1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(x.w.Root, "docs/reviews/s1-a.md"), filepath.Join(x.w.Root, "docs/reviews/s1/a.md")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args    []string
		outcome string
	}{{nil, "planned"}, {[]string{"--apply"}, "applied"}} {
		r := SyncArtifactPaths(x.w, c.args)
		x.want(r, 0, c.outcome)
		if got := syncPathsRulesOf(r); got != "dest-exists docs/reviews/s1-a.md" || r.Values["planned"] != "1" {
			t.Errorf("%v: %s\n%v", c.args, got, r.Values)
		}
	}
	if !x.has("docs/reviews/s1-a.md") || !x.has("docs/reviews/s1/a.md") {
		t.Error("a name is gone")
	}
}

// An index update that ends well and staged nothing is found by reading the index back.
func TestSyncPathsIndexReadBack(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	w := x.w
	w.Run = func(c base.Cmd) base.Out {
		if syncPathsIsUpdate(c) {
			return base.Out{}
		}
		return x.w.Run(c)
	}
	r := SyncArtifactPaths(w, []string{"--apply"})
	x.want(r, 1, "failed")
	if r.Values["moved"] != "0" || !strings.Contains(x.c.Stderr(), "the index does not hold docs/reviews/s1/a.md as the rename of docs/reviews/s1-a.md") {
		t.Errorf("%v\n%s", r.Values, x.c.Stderr())
	}
	x.clean("nothing was staged", "docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3")
}

// A source that is there after its rename fails the move, and neither file is overwritten.
func TestSyncPathsSourceStillThere(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/s1-a.md": "a\n"})
	w := x.w
	w.FS = syncPathsHook{FS: x.w.FS, renamed: func(from, _ string) {
		if err := os.WriteFile(from, []byte("again\n"), 0o644); err != nil {
			t.Error(err)
		}
	}}
	x.want(SyncArtifactPaths(w, []string{"--apply"}), 1, "failed")
	if !strings.Contains(x.c.Stderr(), "verification failed for docs/reviews/s1-a.md -> docs/reviews/s1/a.md: the source is still there") {
		t.Errorf("%s", x.c.Stderr())
	}
	if x.text("docs/reviews/s1-a.md") != "again\n" || x.text("docs/reviews/s1/a.md") != "a\n" {
		t.Error("a file was lost")
	}
}

// A file that came to the destination after the plan is not overwritten by the move.
func TestSyncPathsMoveLooksAgain(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	a := &syncPathsApply{}
	taken := syncPathsMoved{syncPathsMove: syncPathsMove{Src: "docs/reviews/s1-a.md", Dest: "docs/reviews/s1/a.md"}}
	free := syncPathsMoved{syncPathsMove: syncPathsMove{Src: "docs/reviews/s2-b.md", Dest: "docs/reviews/s2/b.md"}}
	x.put(taken.Dest, "late\n")
	if _, err := a.move(x.w, taken); err == nil || len(a.moved) != 0 {
		t.Errorf("moved onto a file: %v, %d noted", err, len(a.moved))
	}
	if x.text(taken.Dest) != "late\n" || x.text(taken.Src) != "a\n" {
		t.Error("the bytes changed")
	}
	if _, err := a.move(x.w, free); err != nil || len(a.moved) != 1 || x.text(free.Dest) != "b\n" {
		t.Errorf("the free one: %v, %d noted", err, len(a.moved))
	}
}

// The last file moved goes back first.
func TestSyncPathsPutBackOrder(t *testing.T) {
	x := syncPathsCopy(t, syncPathsThreeMade)
	w := x.w
	var order []string
	w.FS = syncPathsHook{FS: x.w.FS, renamed: func(from, _ string) {
		order = append(order, strings.TrimPrefix(from, x.w.Root+"/docs/reviews/"))
	}}
	w.Run = func(c base.Cmd) base.Out {
		if syncPathsIsUpdate(c) {
			return base.Out{Exit: 1}
		}
		return x.w.Run(c)
	}
	x.want(SyncArtifactPaths(w, []string{"--apply"}), 1, "failed")
	if got := strings.Join(order, " "); got != "s1-a.md s2-b.md s3-c.md s3/c.md s2/b.md s1/a.md" {
		t.Errorf("renamed in the order %s", got)
	}
	x.clean("put back")
}

// Directories made one inside the other all go, the lowest first.
func TestSyncPathsMadeDirectoriesGo(t *testing.T) {
	x := syncPathsNew(t, map[string]string{"docs/reviews/deep/er/s3-a.md": "a\n"})
	w := x.w
	w.Run = func(c base.Cmd) base.Out {
		if syncPathsIsUpdate(c) {
			if !x.has("docs/reviews/s3/deep/er/a.md") {
				t.Error("no directory was made inside another, so this test shows nothing")
			}
			return base.Out{Exit: 1}
		}
		return x.w.Run(c)
	}
	x.want(SyncArtifactPaths(w, []string{"--apply"}), 1, "failed")
	x.clean("put back", "docs/reviews/s3/deep/er", "docs/reviews/s3/deep", "docs/reviews/s3")
}

// What took a made directory's place is not removed: a file, or a link to an empty directory.
func TestSyncPathsMadeDirectoryReplaced(t *testing.T) {
	x := syncPathsCopy(t, syncPathsDeclaredOnly)
	x.put("docs/reviews/s1", "file\n")
	x.link("../empty", "docs/reviews/s2")
	for _, d := range []string{"docs/empty", "docs/reviews/s3"} {
		if err := os.MkdirAll(filepath.Join(x.w.Root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := &syncPathsApply{made: []string{"docs/reviews/s1", "docs/reviews/s2", "docs/reviews/s3"}}
	a.undo(x.w, false)
	if x.text("docs/reviews/s1") != "file\n" || !x.has("docs/reviews/s2") || !x.has("docs/empty") {
		t.Error("something that is no made directory was removed")
	}
	if x.has("docs/reviews/s3") {
		t.Error("the made directory was left")
	}
}

// A file put back whose source the index has lost gets its own entry again; one the index still holds needs none.
func TestSyncPathsPutBackRestoresEntry(t *testing.T) {
	const src, dest = "docs/reviews/s1-a.md", "docs/reviews/s1/a.md"
	for _, c := range []struct {
		label   string
		lost    bool
		updates int
	}{{"the index lost the source", true, 1}, {"the index holds the source", false, 0}} {
		t.Run(c.label, func(t *testing.T) {
			x := syncPathsToChange(t, syncPathsThreeMade, basetest.OnlyThisTest)
			at := filepath.Join(x.w.Root, src)
			if err := os.Chmod(at, 0o755); err != nil {
				t.Fatal(err)
			}
			x.commit()
			before := x.git("ls-files", "-s")
			f := strings.Split(strings.TrimSuffix(x.git("ls-files", "-s", src), " 0\t"+src+"\n"), " ")
			if len(f) != 2 || f[0] != "100755" {
				t.Fatalf("the source's entry: %q", f)
			}
			if err := os.Mkdir(filepath.Join(x.w.Root, "docs/reviews/s1"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(at, filepath.Join(x.w.Root, dest)); err != nil {
				t.Fatal(err)
			}
			if c.lost {
				if x.git("update-index", "--force-remove", src); x.git("ls-files", src) != "" {
					t.Fatal("the index still holds the source, so this test shows nothing")
				}
			}
			w, updates := x.w, 0
			w.Run = func(cmd base.Cmd) base.Out {
				if syncPathsIsUpdate(cmd) {
					updates++
				}
				return x.w.Run(cmd)
			}
			a := &syncPathsApply{made: []string{"docs/reviews/s1"}, moved: []syncPathsMoved{
				{syncPathsMove: syncPathsMove{Src: src, Dest: dest}, Entry: syncPathsEntry{Mode: f[0], Blob: f[1]}}}}
			if kept := a.undo(w, false); kept != 0 {
				t.Errorf("%d kept", kept)
			}
			if x.text(src) != "a\n" {
				t.Error("the file is not back")
			}
			if got := x.git("ls-files", "-s"); got != before {
				t.Errorf("the index holds\n%s\nwant\n%s", got, before)
			}
			if updates != c.updates {
				t.Errorf("%d index updates, want %d", updates, c.updates)
			}
			x.clean(c.label, "docs/reviews/s1")
		})
	}
}
