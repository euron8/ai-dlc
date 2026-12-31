package checks

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const closeTrunkTestContract = "core/skills/ai-dlc/layer-contract.yaml"

// closeTrunkRepo is a project with a class file and a first commit; the class file is not committed.
type closeTrunkRepo struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

func (r closeTrunkRepo) write(path, text string) {
	r.t.Helper()
	p := filepath.Join(r.w.Root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func (r closeTrunkRepo) git(args ...string) string {
	r.t.Helper()
	o := closeGit(r.w, r.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if !closeTrunkOK(o) {
		r.t.Fatalf("git %v: %v %s", args, o.Err, o.Stderr)
	}
	return closeTrunkLine(o)
}

// commit writes the files (an empty text removes one) and commits them alone.
func (r closeTrunkRepo) commit(files ...string) string {
	r.t.Helper()
	add := []string{"add", "-f"}
	for i := 0; i < len(files); i += 2 {
		if files[i+1] == "" {
			r.git("rm", "-q", files[i])
			continue
		}
		r.write(files[i], files[i+1])
		add = append(add, files[i])
	}
	if len(add) > 2 {
		r.git(add...)
	}
	r.git("commit", "-q", "-m", "c")
	return closeHead(r.t, r.w.Root)
}

func (r closeTrunkRepo) classes(lines ...string) {
	r.write("classes.md", closeTrunkFenced(strings.Join(lines, "\n")))
}

func closeTrunkNewRepo(t *testing.T, opts ...basetest.Option) (closeTrunkRepo, string) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	r, made := closeTrunkLaid(t, w, c)
	return r, made[0]
}

// closeTrunkNewRepoToChange is closeTrunkNewRepo for a test that then changes the repository with git itself.
func closeTrunkNewRepoToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) (closeTrunkRepo, string) {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	r, made := closeTrunkLaid(t, w, c)
	return r, made[0]
}

// closeTrunkWith is closeTrunkNewRepo with further commits, each given as commit takes its files. It answers all the
// commits, the first one of closeTrunkNewRepo before them.
func closeTrunkWith(t *testing.T, commits ...[]string) (closeTrunkRepo, []string) {
	t.Helper()
	w, c := basetest.World(t)
	return closeTrunkLaid(t, w, c, commits...)
}

// closeTrunkWithToChange is closeTrunkWith for a test that then changes the repository with git itself.
func closeTrunkWithToChange(t *testing.T, why basetest.WhyChange, commits ...[]string) (closeTrunkRepo, []string) {
	t.Helper()
	w, c := basetest.WorldToChange(t, why)
	return closeTrunkLaid(t, w, c, commits...)
}

// Commits that more than one test begins after.
var (
	closeTrunkOneMore = []string{"a", "1\n"}
	closeTrunkBad     = []string{"bad", "x\n"}
	closeTrunkBadGone = []string{"bad", ""}
	closeTrunkProgram = []string{"d/v", "#!/bin/sh\nexit 0\n"}
)

// closeTrunkLaid puts the project into w, made once for each list of commits.
func closeTrunkLaid(t *testing.T, w base.World, c *basetest.Control, commits ...[]string) (closeTrunkRepo, []string) {
	t.Helper()
	c.SetEnv("TMPDIR", t.TempDir())
	made := closeSeeded(t, w, fmt.Sprintf("trunk %q", commits), nil, func(w base.World, _ []string) []string {
		r := closeTrunkRepo{t: t, w: w}
		r.write(closeTrunkTestContract, closeTrunkContractKey+" classes.md\n")
		r.write(".git/info/exclude", "classes.md\n"+closeTrunkTestContract+"\n"+record.OutputName+"\n")
		made := []string{r.commit("seed", "s\n")}
		for _, files := range commits {
			made = append(made, r.commit(files...))
		}
		return made
	})
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	return closeTrunkRepo{t, w, c}, made
}

func (r closeTrunkRepo) mark() string {
	b, err := os.ReadFile(record.CloseWatermarkPath(r.w))
	if err != nil {
		return "absent"
	}
	return strings.TrimSuffix(string(b), "\n")
}

// want runs the verb and checks its exit, its outcome and the watermark, that no worktree is left, and that
// the caller's checkout is as it was.
func (r closeTrunkRepo) want(exit int, outcome, mark string, args ...string) base.Result {
	r.t.Helper()
	state := func() string { return r.git("status", "--porcelain") + "\n" + closeRepoState(r.t, r.w.Root) }
	before := state()
	res := closeCallOwn(r.w, CloseTrunkCommits, args...)
	if res.Exit != exit || res.Values["outcome"] != outcome {
		r.t.Errorf("exit %d outcome %q, want %d %q\n%s%s", res.Exit, res.Values["outcome"], exit, outcome, res.Printed, res.PrintedErr)
	}
	if got := r.mark(); got != mark {
		r.t.Errorf("watermark %s, want %s", got, mark)
	}
	after := state()
	if after != before {
		r.t.Errorf("the checkout changed: %q, was %q", after, before)
	}
	if strings.Contains(after, closeTrunkTemp) {
		r.t.Errorf("a worktree is left: %s", after)
	}
	if l, err := os.ReadDir(r.w.Env("TMPDIR")); err != nil || len(l) != 0 {
		r.t.Errorf("the temporary directory is left: %v %v", l, err)
	}
	return res
}

func TestCloseTrunkCommitsWatermark(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepoToChange(t, basetest.BetweenRuns)
	r.classes("class: all", "paths: .", "validator: test ! -f bad")
	c1 := r.commit("a", "1\n")
	c2 := r.commit("a", "2\n")
	r.want(0, closeTrunkPass, c2, seed)
	c3 := r.commit("bad", "x\n")
	r.commit("bad", "")
	c5 := r.commit("a", "3\n")

	if err := os.Remove(record.CloseWatermarkPath(r.w)); err != nil {
		t.Fatal(err)
	}
	res := r.want(1, closeTrunkFindings, c2, seed)
	if res.Values["failed_sha"] != c3 {
		t.Errorf("failed %s, want %s", res.Values["failed_sha"], c3)
	}
	if s := string(res.Printed); !strings.Contains(s, "AUDIT-TRUNK: audited=3 of=5 clean=2 findings=1 not-judged=0 classes=1 watermark="+c2) || !strings.Contains(s, "  FAIL    "+c3+" (all)") {
		t.Errorf("%s", s)
	}
	// From the watermark the first commit fails: the record stays as it was, whatever it holds.
	r.want(1, closeTrunkFindings, c2)
	r.want(1, closeTrunkFindings, c2, c2[:12])
	if _, err := record.CloseWatermarkWrite(r.w, c1); err != nil {
		t.Fatal(err)
	}
	r.want(1, closeTrunkFindings, c1, c2)
	if err := os.Remove(record.CloseWatermarkPath(r.w)); err != nil {
		t.Fatal(err)
	}
	r.want(1, closeTrunkFindings, "absent", c2)
	r.want(0, closeTrunkPass, c5, c3)
	r.want(0, closeTrunkEmptyRange, c5)

	if err := os.RemoveAll(record.OutputDir(r.w)); err != nil {
		t.Fatal(err)
	}
	r.want(0, closeTrunkPass, "absent", c3)
	if _, err := os.Stat(record.OutputDir(r.w)); err == nil {
		t.Error("the output directory was made")
	}
}

func TestCloseTrunkCommitsNothingAudited(t *testing.T) {
	basetest.Beside(t)
	r, made := closeTrunkWith(t, closeTrunkOneMore)
	seed := made[0]
	skip := func(label, word string) {
		t.Helper()
		res := r.want(0, closeTrunkWorklist, "absent", seed)
		if res.Status != "SKIP" || res.Reason != "empty" || !strings.Contains(string(res.Printed), "AUDIT-TRUNK: WORKLIST -- EXAMINED NOTHING") || !strings.Contains(string(res.Printed), word) {
			t.Errorf("%s: %+v %s", label, res, res.Printed)
		}
	}
	skip("no class file", "scaffolded")
	r.write("classes.md", "no fence\n")
	skip("no block", "no taxonomy block")
	r.classes("none")
	skip("none", "'none'")
	r.write(closeTrunkTestContract, "x: y\n")
	skip("an older contract", "predates")
	r.write(closeTrunkTestContract, closeTrunkContractKey+" classes.md\n")

	r.classes("class: a", "paths: .")
	if res := r.want(1, closeTrunkBadTaxonomy, "absent", seed); !strings.Contains(string(res.PrintedErr), "NOTHING was audited") {
		t.Errorf("%s", res.PrintedErr)
	}
	r.classes("class: a", "paths: \\d", "validator: none")
	if res := r.want(2, "", "absent", seed); !strings.Contains(string(res.PrintedErr), `'\d'`) {
		t.Errorf("%s", res.PrintedErr)
	}
	// A line of the class file that would end a line of the report is quoted; a tab in one stays.
	for _, c := range []struct{ line, want string }{{"pa\u2028ths: .", `ERROR  classes.md: "unknown key 'pa\u2028ths'.`}, {"pa\tths: .", "ERROR  classes.md: unknown key 'pa\tths'."}} {
		r.classes("class: a", c.line)
		if res := r.want(1, closeTrunkBadTaxonomy, "absent", seed); !strings.Contains(string(res.PrintedErr), c.want) {
			t.Errorf("no %q in %q", c.want, res.PrintedErr)
		}
	}
	r.classes("class: a", "paths: \\d\u2028", "validator: none")
	if res := r.want(2, "", "absent", seed); strings.Contains(string(res.PrintedErr), "\u2028") || !strings.Contains(string(res.PrintedErr), `'\\d\u2028'`) {
		t.Errorf("%q", res.PrintedErr)
	}
	r.classes("class: a", "paths: .", "validator: none")
	r.want(0, closeTrunkEmptyRange, "absent", "HEAD")
	r.want(2, "", "absent")             // no genesis
	r.want(2, "", "absent", "nosuch")   // one that is no commit
	r.want(2, "", "absent", seed, seed) // two
	r.c.SetEnv("AI_DLC_TRUNK", "nosuch")
	r.want(2, "", "absent", seed)
	r.c.SetEnv("AI_DLC_TRUNK", "")
	if err := os.Mkdir(record.CloseWatermarkPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	r.want(2, "", "absent")
	if err := os.Remove(record.CloseWatermarkPath(r.w)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(r.w.Root, "classes.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(r.w.Root, "classes.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.want(2, "", "absent", seed) // a class file that is no file
	if err := os.Remove(filepath.Join(r.w.Root, closeTrunkTestContract)); err != nil {
		t.Fatal(err)
	}
	r.want(2, "", "absent", seed) // no contract
}

func TestCloseTrunkCommitsLines(t *testing.T) {
	r, seed := closeTrunkNewRepoToChange(t, basetest.OnlyThisTest)
	c1 := r.commit("d/s7/r", "+x\n", "v"+closeShell, "test \"$1\" = 7\n")
	run, lines := r.w.Run, 0
	r.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" { // what a line's child prints after the line has ended is heard only by a call that reads to the output's end
			if lines++; c.Group != base.GroupSharedINT || !c.ToOutputEnd {
				t.Errorf("%q shares its group's signals as %d, and is read to its output's end: %v", c.Argv, c.Group, c.ToOutputEnd)
			}
		}
		return run(c)
	}
	for _, c := range []struct {
		label   string
		classes []string
		exit    int
		said    []string // one that opens with ! is not said
	}{
		// An audit runs every line of a class and says of each that fails why, so lines that need nothing of their own share one.
		{"lines that pass", []string{"capture: n ^d/s([0-9]+)/r$", "validator: test -f d/s7/r && test ! -e classes.md", "validator: bash v" + closeShell + " {n}",
			"validator: test -z \"$AI_DLC_PROJECT_ROOT\""}, 0, nil},
		{"lines that fail, one that reads its input first", []string{"validator: cat", "validator: read -r x; true", "validator: false", "validator: echo one; exit 3", "validator: echo two >&2; exit 1",
			"validator: ./nosuch x", "validator: d/s7 x", "validator: nosuch-command-here"}, 1,
			[]string{"'false' exits non-zero", "(it printed nothing)", "said: one", "said: two", "'./nosuch' does not exist", "'d/s7' does not exist", "'nosuch-command-here' exits non-zero", "!'cat'", "!'read"}},
		{"no captured value", []string{"capture: n ^q/([0-9]+)$", "validator: bash v" + closeShell + " {n}"}, 1, []string{"capture 'n' took a value from none"}},
		{"none", []string{"validator: none"}, 0, nil},
		{"what it left prints late", []string{"validator: (while kill -0 $$ 2>/dev/null; do sleep 0.05; done; echo late) & exit 1"}, 1, []string{"said: late"}},
		{"the first line is the first written", []string{"validator: echo why >&2; (while kill -0 $$ 2>/dev/null; do sleep 0.05; done; echo late) & exit 1"}, 1, []string{"said: why"}},
		{"it takes its own worktree away", []string{"validator: rm -f .git"}, 0, nil},
	} {
		os.Remove(record.CloseWatermarkPath(r.w))
		r.classes(append([]string{"class: a", "paths: ^d/"}, c.classes...)...)
		outcome, mark := closeTrunkPass, c1
		if c.exit == 1 {
			outcome, mark = closeTrunkFindings, "absent"
		}
		t.Run(c.label, func(t *testing.T) {
			q := r
			q.t = t
			t.Setenv("AI_DLC_PROJECT_ROOT", r.w.Root)
			res := q.want(c.exit, outcome, mark, seed)
			for _, said := range c.said {
				if text, not := strings.CutPrefix(said, "!"); strings.Contains(string(res.Printed), text) == not {
					t.Errorf("%q in %s", said, res.Printed)
				}
			}
		})
	}
	if lines == 0 {
		t.Error("no line was seen to run")
	}
	os.Remove(record.CloseWatermarkPath(r.w))
	r.classes("class: a", "paths: ^q/", "validator: none")
	if res := r.want(1, closeTrunkFindings, "absent", seed); !strings.Contains(string(res.Printed), "(UNRESOLVED)") {
		t.Errorf("%s", res.Printed)
	}
	r.classes("class: a", "added: ^\\+\\+x", "validator: none")
	r.want(0, closeTrunkPass, c1, seed)
}

// closeTrunkLinked is the project of closeTrunkNewRepo with one commit more, and a linked worktree at its first.
var closeTrunkLinked = basetest.Prepare(func(k *basetest.Making) error {
	m := making{w: k.World}
	m.files(m.w.Root, ".git/info/exclude", "classes.md\n"+closeTrunkTestContract+"\n"+record.OutputName+"\n", closeTrunkTestContract, closeTrunkContractKey+" classes.md\n")
	seed := m.commit("seed", "s\n")
	m.commit("a", "1\n")
	m.git(m.w.Root, "worktree", "add", "-q", "--detach", k.Place(linkedName), seed)
	return m.err
})

func closeTrunkLinkedRepo(t *testing.T, opts ...basetest.Option) (r closeTrunkRepo, link string) {
	t.Helper()
	w, c, places := closeTrunkLinked.Copy(t, opts...)
	c.SetEnv("TMPDIR", t.TempDir())
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	return closeTrunkRepo{t, w, c}, places[linkedName]
}

// From a linked worktree the audit reads that worktree's class file and leaves both checkouts alone.
func TestCloseTrunkCommitsLinked(t *testing.T) {
	basetest.Beside(t)
	r, link := closeTrunkLinkedRepo(t, basetest.In("sub"))
	seed, c1 := closeHead(t, link), testTip(t, r.w.Root, "")
	q := r
	q.w = closeWorldAt(r.w, link)
	q.write(closeTrunkTestContract, closeTrunkContractKey+" classes.md\n")
	q.classes("class: a", "paths: .", "validator: test -f a")
	if err := os.MkdirAll(record.OutputDir(q.w), 0o755); err != nil {
		t.Fatal(err)
	}
	q.want(0, closeTrunkPass, c1, seed)
	if r.mark() != "absent" {
		t.Error("the main checkout's watermark was written")
	}
	q.w.Root = filepath.Join(r.w.Root, "sub")
	q.write(closeTrunkTestContract, closeTrunkContractKey+" classes.md\n")
	q.classes("class: a", "paths: .", "validator: none")
	if res := closeCallOwn(q.w, CloseTrunkCommits, seed); res.Exit != 2 {
		t.Errorf("a root below the checkout's top: %+v", res)
	}
}

// One history over the four kinds of tree, with a class whose line is this program's own.
func TestCloseTrunkCommitsMarker(t *testing.T) {
	r, seed := closeTrunkNewRepoToChange(t, basetest.BetweenRuns)
	entry, shell := closeTrunkEntryFiles()[0], closeTrunkShellFiles()[0]
	verb := "check " + "close-trunk-stand-in"
	var seen []string
	basetest.Stub(t, verb, func(w base.World, args []string) base.Result {
		in, _ := io.ReadAll(w.Stdin)
		b, _ := w.FS.ReadFile("a")
		seen = append(seen, strings.TrimRight(string(b), "\n")+strings.Join(args, ",")+string(in)+w.Env(closeTrunkRootName))
		if w.Root != w.Cwd || w.Root == r.w.Root {
			t.Errorf("root %s, cwd %s", w.Root, w.Cwd)
		}
		if strings.HasPrefix(string(b), "bad") {
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "stand-in", Path: "a", Line: 1, Text: "is bad"}}}
		}
		return base.Result{}
	})
	r.c.SetStdin([]byte("the caller's input"))
	r.c.SetEnv(closeTrunkRootName, r.w.Root)
	ours := "validator: " + entry + " " + verb + " {n}"
	r.classes("class: theirs", "paths: ^t$", "validator: none",
		"class: mixed", "paths: ^m$", "capture: n ^(m)$", ours, "validator: test ! -f badm",
		"class: ours", "paths: ^a$", "capture: n ^(a)$", ours)

	r.commit("a", "neither\n")
	r.commit("a", "shell\n", shell, "x\n")
	both := r.commit("a", "both\n", entry, "x\n")
	res := r.want(0, closeTrunkNotJudged, both, seed)
	for k, want := range map[string]string{"unjudged": "3", "unjudged_both": "1", "unjudged_shell": "1", "unjudged_neither": "1", "kept_file": shell} {
		if res.Values[k] != want {
			t.Errorf("%s: %q, want %q", k, res.Values[k], want)
		}
	}
	if len(seen) != 0 || res.Status != "" || !strings.Contains(string(res.Printed), "audited=0 of=3 clean=0 findings=0 not-judged=3") {
		t.Errorf("%q %+v %s", seen, res, res.Printed)
	}
	// A class with the project's own lines alone is audited whatever the tree holds, and makes no run a pass.
	theirs := r.commit("t", "1\n")
	if res = r.want(0, closeTrunkNotJudged, theirs, seed); !strings.Contains(string(res.Printed), "audited=1 of=4 clean=1 findings=0 not-judged=3") {
		t.Errorf("%s", res.Printed)
	}
	mixed := r.commit("m", "1\n")
	if res = r.want(0, closeTrunkNotJudged, mixed, seed); res.Values["unjudged"] != "4" || res.Values["unjudged_both"] != "2" {
		t.Errorf("%+v", res.Values)
	}
	judged := r.commit("a", "judged\n", shell, "")
	res = r.want(0, closeTrunkPass, judged, seed)
	if len(seen) != 1 || seen[0] != "judgeda" || res.Values["unjudged"] != "4" || !strings.Contains(string(res.Printed), "audited=2 of=6 clean=2 findings=0 not-judged=4") {
		t.Errorf("%q %+v %s", seen, res.Values, res.Printed)
	}
	bad := r.commit("a", "bad\n")
	res = r.want(1, closeTrunkFindings, judged, judged)
	if res.Values["failed_sha"] != bad || !strings.Contains(string(res.Printed), "stand-in: a:1: is bad") {
		t.Errorf("%+v %s", res.Values, res.Printed)
	}
	// The project's own line of a mixed class still finds on a tree that is not judged.
	r.commit("a", "ok\n")
	before := r.commit(shell, "y\n", "t", "2\n")
	r.commit("m", "2\n", "badm", "x\n")
	if res = r.want(1, closeTrunkFindings, before, bad); !strings.Contains(string(res.Printed), "test ! -f badm") {
		t.Errorf("%s", res.Printed)
	}
}

// An audit cut short between its worktree and its removal leaves none: the function given to AtExit takes it
// away through the World it is handed.
func TestCloseTrunkTreeAtExit(t *testing.T) {
	r, seed := closeTrunkNewRepo(t)
	basetest.Stub(t, "check "+"close-trunk-cut", func(w base.World, _ []string) base.Result {
		tree, err := closeTrunkTreeNew(w)
		if err != nil {
			t.Fatal(err)
		}
		if at, _, ok := tree.add(seed); !ok {
			t.Errorf("no worktree at %s", at)
		} else if _, err := os.Stat(at + "/seed"); err != nil {
			t.Error(err)
		}
		panic("cut")
	})
	if exit := base.RunProgram(r.w, "ai-dlc", []string{"check", "close-trunk-cut"}); exit != 2 {
		t.Errorf("exit %d", exit)
	}
	if l := r.git("worktree", "list"); strings.Contains(l, "ai-dlc-audit") {
		t.Errorf("a worktree is left: %s", l)
	}
	if l, err := os.ReadDir(r.w.Env("TMPDIR")); err != nil || len(l) != 0 {
		t.Errorf("the temporary directory is left: %v %v", l, err)
	}
}

// What a validator can reach from the commit's tree is the commit's alone: nothing of the caller's checkout
// stands above it, and its path has no git directory in it.
func TestCloseTrunkCommitsTreeStandsOutside(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepoToChange(t, basetest.OnlyThisTest)
	bad := r.commit("a.bad", "x\n")
	r.write("MARK", "x\n")
	r.classes("class: a", "paths: .", `validator: test -z "$(find "$PWD" -name "*.bad" -not -path "*/.git/*")"`)
	if res := r.want(1, closeTrunkFindings, "absent", seed); res.Values["failed_sha"] != bad {
		t.Errorf("%+v", res.Values)
	}
	r.classes("class: a", "paths: .", `validator: d=$PWD; while test "$d" != /; do test -e "$d/MARK" && exit 0; d=$(dirname "$d"); done; exit 1`)
	r.want(1, closeTrunkFindings, "absent", seed)
	r.classes("class: a", "paths: .", "validator: touch ../left; mkdir -p ../x/y")
	r.want(0, closeTrunkPass, bad, seed)
}

func TestCloseTrunkCommitsTemporaryDirectory(t *testing.T) {
	basetest.Beside(t)
	r, made := closeTrunkWith(t, closeTrunkOneMore)
	seed := made[0]
	r.classes("class: a", "paths: .", "validator: none")
	elsewhere := r.w.Env("TMPDIR")
	link := filepath.Join(elsewhere, "link")
	if err := os.Symlink(filepath.Join(r.w.Root, "tmp"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.w.Root, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{r.w.Root, r.w.Root + "/tmp", "tmp", r.w.Root + "/.git", link, elsewhere + "/nosuch"} {
		r.c.SetEnv("TMPDIR", d)
		res := closeCallOwn(r.w, CloseTrunkCommits, seed)
		if res.Exit != 2 || r.mark() != "absent" || !strings.Contains(string(res.PrintedErr), "temporary directory") {
			t.Errorf("%s: %+v %s", d, res.Exit, res.PrintedErr)
		}
		if l, _ := filepath.Glob(d + "/" + closeTrunkTemp + "*"); len(l) != 0 {
			t.Errorf("%s: left %q", d, l)
		}
	}
	if l, _ := filepath.Glob(r.w.Root + "/tmp/*"); len(l) != 0 {
		t.Errorf("left %q", l)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	r.c.SetEnv("TMPDIR", elsewhere)
	r.want(0, closeTrunkPass, r.git("rev-parse", "HEAD"), seed)
}

// A pattern that cannot be asked about a commit's text ends the audit without a verdict on the commit.
func TestCloseTrunkCommitsTextOutsideASCII(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepoToChange(t, basetest.OnlyThisTest)
	r.commit("a", "\u2014\n")
	r.classes("class: dash", `added: ^\+[^[:punct:]]$`, "validator: none")
	if res := r.want(2, "", "absent", seed); !strings.Contains(string(res.PrintedErr), "class 'dash'") || !strings.Contains(string(res.PrintedErr), `"+\u2014"`) {
		t.Errorf("%s", res.PrintedErr)
	}
	r.classes("class: dash", `added: ^\+.$`, "validator: none")
	r.want(0, closeTrunkPass, r.git("rev-parse", "HEAD"), seed)
}
