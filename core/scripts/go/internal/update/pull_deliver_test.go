package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// pullDeliverRig is one project that a pull has finished in, on its update branch, with a bare remote and a stub gh. Every row
// starts from the same bytes: reset puts them back without starting git. The release's own repository is gone.
type pullDeliverRig struct {
	t     *testing.T
	w     base.World
	c     *basetest.Control
	base  string
	ships string
	kept  string // the bytes every row starts from
	gh    string
	seam  func(*pullDeliverCalls)
	run   func(base.Cmd) (base.Out, bool) // stands in for a command
}

const (
	pullDeliverBranch = "ai-dlc-update/1.2.3-reconcile-x"
	pullDeliverLeft   = "tests/fixtures/g/run.sh" // what the release ships, untracked when the pull began
)

// pullDeliverHeld is the ids of the releases of the prepared rig.
var pullDeliverHeld struct{ base, ships string }

// pullDeliverMade is the rig as git makes it, once in this process: the finished project on its update branch, the bare remote in
// the place "remote.git" and the stub gh in "gh". The release's repository is removed again, and no record names where it was made.
var pullDeliverMade = basetest.Prepare(func(m *basetest.Making) error {
	t, w := preparing{}, m.World
	gitIn := func(args ...string) string { return gitMade(w, w.Root, args...) }
	releases := m.Place("release")
	must(t, os.Mkdir(releases, 0o755))
	gitMade(w, releases, "init", "-q", "-b", "main")
	const list = "```yaml\ncore_manifest:\n  - core-manifest.md\n```\n"
	u := pullUpBuild(t, releases, func(args ...string) string { return gitMade(w, releases, args...) }, "core/skills/ai-dlc/core-manifest.md", list)
	pullDeliverHeld.base, pullDeliverHeld.ships = u.base, u.ships
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir})
	must(t, err)
	must(t, os.RemoveAll(u.dir))

	put(t, w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+u.base+"\n")
	put(t, w.Root, ".claude/skills/ai-dlc/core-manifest.md", list)
	put(t, w.Root, pullScripts+"a.sh", "a\n")
	put(t, w.Root, pullScripts+"b.sh", "b\n")
	for _, f := range []string{"mixed.md", "mine.md", "pulled.md"} {
		put(t, w.Root, f, pullText("H"))
	}
	put(t, w.Root, classifyOut+"private/s", "state\n")
	typedBystanders(t, w.Root)
	gitIn("add", "-A")
	gitIn("commit", "-qm", "project")
	gitIn("checkout", "-q", "-b", "work")
	put(t, w.Root, "mixed.md", pullText("O"))
	put(t, w.Root, "mine.md", pullText("O"))
	put(t, w.Root, "untracked mine", "mine\n")
	put(t, w.Root, "staged mine", "mine\n")
	gitIn("add", "--", "staged mine")
	put(t, w.Root, pullDeliverLeft, "g\n")
	put(t, w.Root, "new.md", "mine\n")
	p, gitDir, err := pullProject(w)
	must(t, err)
	before, err := pullStatusNow(p, true)
	must(t, err)
	gitIn("checkout", "-q", "-b", pullDeliverBranch)
	put(t, w.Root, "mixed.md", pullText("OP"))
	put(t, w.Root, "pulled.md", pullText("P"))
	put(t, w.Root, "added.md", "the pull's\n")
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+u.ships+"\n")
	put(t, w.Root, classifyOut+"private/s", "more state\n")
	keep := func(name string, text []byte) { put(t, gitDir, "ai-dlc-pull/"+name, string(text)) }
	keep("dirty-snapshot", pullSnapshotFormat(pullSnapshot{Theirs: u.ships, Run: "run-1-1", Rows: before}))
	keep("run-1-1/apply.out", []byte("RESOLVED\tx\tmixed.md\td\nRESOLVED\tx\t"+pullDeliverLeft+"\td\nNOTE\treport-verified\tr\td\n"))
	var rows []pullWrite
	for _, f := range []string{"mixed.md", "pulled.md", "added.md", pullDeliverLeft} {
		id, err := pullHeld(p, f)
		must(t, err)
		rows = append(rows, pullWrite{f, id})
	}
	keep("pull-writes", pullWritesFormat(pullWrites{Theirs: u.ships, Rows: rows}))

	remote := m.Place("remote.git")
	gitIn("init", "-q", "--bare", remote)
	gitIn("remote", "add", "origin", remote)
	gh := m.Place("gh")
	put(t, gh, "gh", `#!/bin/sh
cd "${0%/*}" || exit 9
for a in "$@"; do printf '[%s]' "$a" >> log; done; echo >> log
[ ! -e "fail-$2" ] || { echo "gh: no" >&2; [ "$2" != create ] || echo https://example.invalid/none; exit 1; }
case "$2" in
list) cat open 2>/dev/null; exit 0 ;;
create) echo x >> made; printf '7\thttps://example.invalid/pull/7\n' > open; echo https://example.invalid/pull/7 ;;
esac
`)
	must(t, os.Chmod(filepath.Join(gh, "gh"), 0o755))
	// A copy rewrites what git owns, and no record of the steps is to need it.
	return filepath.WalkDir(filepath.Join(gitDir, "ai-dlc-pull"), func(at string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		text, err := os.ReadFile(at)
		if err == nil && strings.Contains(string(text), filepath.Dir(w.Root)) {
			err = fmt.Errorf("%s names the place the rig was made in", at)
		}
		return err
	})
}, basetest.Installed())

// newPullDeliverRig is a copy of the prepared rig for one test.
func newPullDeliverRig(t *testing.T) *pullDeliverRig {
	t.Helper()
	w, c, places := pullDeliverMade.CopyToChange(t, basetest.OtherChange("the tests of this rig begin from one finished pull, and most then commit, stage or restore in the project with git, before or between the runs of the program"))
	g := &pullDeliverRig{t: t, w: w, c: c, gh: places["gh"], kept: t.TempDir(), base: pullDeliverHeld.base, ships: pullDeliverHeld.ships}
	run := w.Run
	g.w.Run = func(x base.Cmd) base.Out {
		if g.run != nil {
			if out, took := g.run(x); took {
				return out
			}
		}
		if x.Argv[0] == "gh" {
			x.Argv = append([]string{g.gh + "/gh"}, x.Argv[1:]...)
		}
		x.Env = append([]string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}, x.Env...)
		return run(x)
	}
	for _, at := range g.places() {
		pullCopyTree(t, at, filepath.Join(g.kept, filepath.Base(at)))
	}
	return g
}

// scriptless commits a project without the release's scripts.
func (g *pullDeliverRig) scriptless() {
	g.t.Helper()
	g.git("rm", "-q", "--", pullScripts+"a.sh", pullScripts+"b.sh")
	g.git("commit", "-q", "-m", "no scripts", "--", pullScripts+"a.sh", pullScripts+"b.sh")
}

// records runs `pull record` with the paths.
func (g *pullDeliverRig) records(paths ...string) {
	g.t.Helper()
	none := func(base.World, string, string) ([]string, error) { return nil, nil }
	if r, _, errOut := pullProgram(g.w, g.c, func(w base.World) base.Result {
		return pullRecord(w, append([]string{g.base, g.ships, "--"}, paths...), none)
	}); r.Exit != 0 {
		g.t.Fatal(errOut)
	}
}

func (g *pullDeliverRig) places() []string {
	return []string{g.w.Root, filepath.Join(filepath.Dir(g.w.Root), "remote.git"), g.gh}
}

// reset puts the project, the remote and the stub back.
func (g *pullDeliverRig) reset() {
	g.t.Helper()
	g.seam, g.run = nil, nil
	for _, at := range g.places() {
		must(g.t, os.RemoveAll(at))
		pullCopyTree(g.t, filepath.Join(g.kept, filepath.Base(at)), at)
	}
}

// pullCopyTree copies plain files and directories, with the times git compares.
func pullCopyTree(t *testing.T, from, to string) {
	t.Helper()
	must(t, filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		at := to + strings.TrimPrefix(p, from)
		if e.IsDir() {
			return os.MkdirAll(at, 0o755)
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(at, b, info.Mode()|0o200); err != nil {
			return err
		}
		return os.Chtimes(at, info.ModTime(), info.ModTime())
	}))
}

// each runs one check of a row under its own name; what of the rig fails in it fails there.
func (g *pullDeliverRig) each(t *testing.T, name string, check func(t *testing.T)) {
	was := g.t
	defer func() { g.t = was }()
	t.Run(name, func(t *testing.T) {
		g.t = t
		check(t)
	})
}

// pullRunDir is the directory of one run below the git dir, whose name a note gives.
var pullRunDir = regexp.MustCompile(`ai-dlc-pull/run-[^/ ]+/`)

// sameNotes: the NOTE lines that a run printed are these, each of them once, in any order.
func sameNotes(t *testing.T, what, out string, want []string) {
	t.Helper()
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "NOTE ") {
			got = append(got, pullRunDir.ReplaceAllString(l, "ai-dlc-pull/RUN/"))
		}
	}
	want = slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	if slices.Equal(got, want) {
		return
	}
	for _, l := range want {
		if !slices.Contains(got, l) {
			t.Errorf("%s: a note is missing: %s", what, l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			t.Errorf("%s: a note that is not wanted: %s", what, l)
		}
	}
	if !t.Failed() {
		t.Errorf("%s: a note is there twice: %q", what, got)
	}
}

func (g *pullDeliverRig) git(args ...string) string {
	g.t.Helper()
	return git(g.t, g.w, g.w.Root, args...)
}

func (g *pullDeliverRig) hook(name, body string) {
	g.t.Helper()
	put(g.t, g.w.Root, ".git/hooks/"+name, "#!/bin/sh\n"+body+"\n")
	must(g.t, os.Chmod(filepath.Join(g.w.Root, ".git/hooks", name), 0o755))
}

func (g *pullDeliverRig) deliver(whole ...string) (base.Result, string, string) {
	g.t.Helper()
	var args []string
	for _, p := range whole {
		args = append(args, "--whole", p)
	}
	calls := pullDeliverCalls{
		Artifacts:   func(base.World, string, string) ([]string, error) { return nil, nil },
		Drain:       func(base.World, string, string) ([]LedgerBlock, error) { return nil, nil },
		Adjudicable: ClassifyAdjudicable,
		Bmad:        func(base.World, []string) base.Result { return base.Result{} },
		Body:        pullPRBody,
	}
	if g.seam != nil {
		g.seam(&calls)
	}
	return pullProgram(g.w, g.c, func(w base.World) base.Result { return pullDeliver(w, append(args, g.base, g.ships), calls) })
}

// ends is the exit and the last line of a run, and fails when they are others.
func (g *pullDeliverRig) ends(what string, exit int, last string, whole ...string) (out, errOut string) {
	g.t.Helper()
	r, out, errOut := g.deliver(whole...)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if r.Exit != exit || !strings.HasPrefix(lines[len(lines)-1], last) {
		g.t.Errorf("%s: exit %d, last line %q; want %d, %q\nstdout %s\nstderr %s", what, r.Exit, lines[len(lines)-1], exit, last, out, errOut)
	}
	return out, errOut
}

// wrote adds a file to the record of what the pull wrote.
func (g *pullDeliverRig) wrote(path string) {
	g.t.Helper()
	at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/pull-writes")
	text, err := os.ReadFile(at)
	must(g.t, err)
	r, err := pullWritesParse(text)
	must(g.t, err)
	p, _, err := pullProject(g.w)
	must(g.t, err)
	id, err := pullHeld(p, path)
	must(g.t, err)
	r.Rows = append(r.Rows, pullWrite{path, id})
	must(g.t, os.WriteFile(at, pullWritesFormat(r), 0o644))
}

// state is the commit, the index and every file of the project.
func (g *pullDeliverRig) state(less ...string) string {
	g.t.Helper()
	var b strings.Builder
	for _, l := range strings.Split(g.git("ls-files", "-s"), "\n") {
		if _, p, _ := strings.Cut(l, "\t"); !slices.Contains(less, p) {
			b.WriteString(l + "\n")
		}
	}
	must(g.t, filepath.WalkDir(g.w.Root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.Name() == ".git" {
			if err == nil {
				return filepath.SkipDir
			}
			return err
		}
		if rel, _ := filepath.Rel(g.w.Root, p); !e.IsDir() && !slices.Contains(less, rel) {
			text, err := os.ReadFile(p)
			fmt.Fprintf(&b, "%s %q\n", rel, text)
			return err
		}
		return nil
	}))
	return b.String()
}

func (g *pullDeliverRig) blob(text string) string {
	g.t.Helper()
	out := g.w.Run(base.Cmd{Dir: g.w.Root, Argv: []string{"git", "hash-object", "-w", "--stdin"}, Stdin: []byte(text)})
	if out.Exit != 0 {
		g.t.Fatalf("%s", out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (g *pullDeliverRig) head() string    { return g.git("rev-parse", "HEAD") }
func (g *pullDeliverRig) commits() string { return g.git("rev-list", "--count", "work..HEAD") }
func (g *pullDeliverRig) pushed() string {
	return g.git("ls-remote", "origin", "refs/heads/"+pullDeliverBranch)
}
func (g *pullDeliverRig) asked() string {
	b, _ := os.ReadFile(filepath.Join(g.gh, "log"))
	return string(b)
}

// refuses: the step stops with this line, and nothing of the project, the remote or the pull request changed.
func (g *pullDeliverRig) refuses(what string, exit int, last string, whole ...string) (out, errOut string) {
	g.t.Helper()
	was, head := g.state(), g.head()
	out, errOut = g.ends(what, exit, last, whole...)
	if g.state() != was || g.head() != head || strings.Contains(g.asked(), "[create]") || strings.Contains(g.asked(), "[edit]") {
		g.t.Errorf("%s: a refusal changed something", what)
	}
	return out, errOut
}

var pullDeliverOurs = []string{StampRel, "mixed.md", "pulled.md", "added.md", pullDeliverLeft}

func TestPullDeliver(t *testing.T) { inParts(t, pullDeliverRows) }

func pullDeliverRows(t *testing.T, mine func() bool) {
	g := newPullDeliverRig(t)
	const opened = "DECIDE pr https://example.invalid/pull/7 opened"
	row := func(name string, run func(t *testing.T)) {
		if !mine() {
			return
		}
		t.Run(name, func(t *testing.T) {
			g.t = t
			g.reset()
			run(t)
		})
	}
	delivered := func(t *testing.T) {
		t.Helper()
		if n := g.commits(); n != "1" {
			t.Errorf("%s commits", n)
		}
		if at := g.pushed(); !strings.HasPrefix(at, g.head()) {
			t.Errorf("the remote holds %q", at)
		}
		if n, _ := os.ReadFile(filepath.Join(g.gh, "made")); len(n) > 2 {
			t.Errorf("more than one pull request was made")
		}
	}

	const noManifest = "NOTE bmad-probe no-manifest"
	rerecorded := func(path string) string {
		return "NOTE pull-writes-rerecorded " + path + " re-recorded by pull record at the operator's request; your change to it is in this commit"
	}

	row("a pull is delivered, and delivered again", func(t *testing.T) {
		less := append([]string{"mixed.md"}, pullDeliverOurs...)
		was, mixed := g.state(less...), pullText("OP")
		out, _ := g.ends("the first run", 0, opened)
		delivered(t)
		if g.state(less...) != was {
			t.Error("something outside the pull's files changed")
		}
		if now, _ := os.ReadFile(filepath.Join(g.w.Root, "mixed.md")); string(now) != mixed {
			t.Error("the file taken apart changed")
		}
		if g.git("show", "HEAD:mixed.md")+"\n" != pullText("P") || g.git("rev-parse", ":mixed.md") != g.git("rev-parse", "HEAD:mixed.md") {
			t.Error("the commit does not hold the pull's change of mixed.md alone, or the index is not at it")
		}
		if in := g.git("show", "--format=", "--name-only", "HEAD"); in != StampRel+"\nadded.md\nmixed.md\npulled.md\n"+pullDeliverLeft {
			t.Errorf("the commit holds %q", in)
		}
		said := g.git("log", "-1", "--format=%B")
		for _, part := range []string{"chore(ai-dlc-update): reconcile distribution " + g.base + " → " + g.ships + "\n\nBuckets applied: 2. Conflicts", "NOTE report-verified r d"} {
			if !strings.Contains(said, part) {
				t.Errorf("no %q in the message %q", part, said)
			}
		}
		if !strings.Contains(g.asked(), "[pr][create][--base][work][--head]["+pullDeliverBranch+"][--title][chore(ai-dlc-update): ") {
			t.Errorf("gh was asked %q", g.asked())
		}
		if strings.Contains(out, "deliver-hook") {
			t.Error(out)
		}
		g.ends("the second run", 0, "DECIDE pr https://example.invalid/pull/7 updated")
		delivered(t)
	})

	// Each of these is told of, or not, in the notes of an ordinary delivery alone, and each is about files of its own.
	row("one delivery over files that each have a state of their own", func(t *testing.T) {
		// A copy of the project's own agent file, which `pull record` is told of before anything else is changed.
		put(t, g.w.Root, ".claude/agents/dev.md", "the project's\n")
		put(t, g.w.Root, settingsPath, `{"aiDlcModels":{"m":"x"},"aiDlcRoles":{"dev":{"model":"m"}}}`)
		if r, _, errOut := pullProgram(g.w, g.c, func(w base.World) base.Result { return state.SyncAgents(w, nil) }); r.Exit != 0 {
			t.Fatal(errOut)
		}
		g.records(settingsPath, ".claude/agents/dev.md")

		// A mode of the operator's on a file with the release's content, and a file that the operator deleted.
		const script = pullScripts + "a.sh"
		put(t, g.w.Root, script, "a\n")
		put(t, g.w.Root, "gone.md", "x\n")
		g.git("add", "--", script, "gone.md")
		g.git("commit", "-q", "-m", "a script", "--", script, "gone.md")
		must(t, os.Remove(filepath.Join(g.w.Root, "gone.md")))
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		snap, _, err := pullRunsSnapshot(g.w, gitDir)
		must(t, err)
		must(t, os.Chmod(filepath.Join(g.w.Root, script), 0o755))
		id := g.blob("a\n")
		snap.Rows = append(snap.Rows, pullStatusRow{XY: " M", Index: id, Work: id, Path: script, Pair: "-"},
			pullStatusRow{XY: " D", Index: g.blob("x\n"), Work: "-", Path: "gone.md", Pair: "-"})
		put(t, gitDir, "ai-dlc-pull/dirty-snapshot", string(pullSnapshotFormat(snap)))

		// A file that is taken apart, out of the index and ignored.
		put(t, g.w.Root, ".git/info/exclude", "mixed.md\n")
		g.git("rm", "-q", "--cached", "--", "mixed.md")
		// A file announced to git and not staged.
		g.git("add", "-N", "--", "added.md")
		// A file made and one staged since the last step, both named.
		put(t, g.w.Root, "notes of mine.txt", "mine\n")
		g.git("add", "--", "mine.md")
		// A version staged, and a mode of the operator's, of a file that the pull wrote.
		put(t, g.w.Root, "pulled.md", "staged\n")
		g.git("add", "--", "pulled.md")
		put(t, g.w.Root, "pulled.md", pullText("P"))
		must(t, os.Chmod(filepath.Join(g.w.Root, "pulled.md"), 0o755))
		// The operator approved this pull's merge.
		g.c.SetEnv("CLAUDE_CODE_SESSION_ID", "s1")
		defer g.c.SetEnv("CLAUDE_CODE_SESSION_ID", "")
		put(t, g.w.Root, pullRequestsRel, pullTestEntry("02", "/ai-dlc-update", "s1", "merges-approved"))

		out, _ := g.ends("delivered", 0, opened, "mine.md", "notes of mine.txt")
		sameNotes(t, "delivered", out, []string{
			noManifest, rerecorded(settingsPath),
			pullWholeNote("mine.md"), pullWholeNote("notes of mine.txt"),
			pullModeNote("pulled.md"), pullReplacedNote("pulled.md", g.blob("staged\n")),
		})
		g.each(t, "the project's agent file", func(t *testing.T) {
			if in := g.git("show", "--format=", "--name-only", "HEAD"); !strings.Contains(in, ".claude/agents/dev.md") || strings.Contains(in, "agents-replaced") {
				t.Errorf("the commit holds %q", in)
			}
			if b, _ := os.ReadFile(filepath.Join(g.w.Root, ".claude/agents-replaced/dev.md")); string(b) != "the project's\n" {
				t.Errorf("the copy reads %q", b)
			}
		})
		g.each(t, script, func(t *testing.T) {
			if got := g.git("ls-tree", "HEAD", "--", script); !strings.HasPrefix(got, "100644 ") {
				t.Errorf("the update holds %s", got)
			}
		})
		g.each(t, "gone.md", func(t *testing.T) {
			if g.git("ls-tree", "--name-only", "HEAD", "gone.md") != "gone.md" {
				t.Error("the operator's deletion is in the update")
			}
		})
		g.each(t, "mixed.md", func(t *testing.T) {
			if g.git("ls-tree", "--name-only", "HEAD", "mixed.md") == "" {
				t.Error("the file that is taken apart is not in the update")
			}
		})
		g.each(t, "the approval", func(t *testing.T) {
			if text, err := os.ReadFile(filepath.Join(g.w.Root, ".git/ai-dlc-pull/merge-approvals")); err != nil || string(text) != "2026-12-26T10:02:00Z -- /ai-dlc-update\t"+g.ships+"\n" {
				t.Errorf("%q %v", text, err)
			}
		})
	})

	row("git is ended after it made the commit", func(t *testing.T) {
		g.hook("post-commit", "kill -TERM $PPID; sleep 1")
		out, errOut := g.ends("ended", 2, "REFUSED ")
		if g.commits() != "1" || !strings.Contains(errOut, "git made the commit and then failed") || strings.Contains(errOut, "git did not commit") {
			t.Errorf("%s commits, %q %q", g.commits(), out, errOut)
		}
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/post-commit")))
	})

	row("a push the hook refuses", func(t *testing.T) {
		g.hook("pre-push", "echo not today; exit 1")
		out, errOut := g.ends("refused", 1, "PENDING deliver push-red")
		if !strings.Contains(errOut, "pull: git push ended with 1; ") {
			t.Errorf("how git ended is not told: %q", errOut)
		}
		at := regexp.MustCompile(`DECIDE push-red (\S+)\n`).FindStringSubmatch(out)
		if at == nil {
			t.Fatal(out)
		}
		if log, err := os.ReadFile(at[1]); err != nil || !strings.Contains(string(log), "not today") {
			t.Errorf("the log %q %v", log, err)
		}
		if g.pushed() != "" || g.commits() != "1" || strings.Contains(g.asked(), "[create]") {
			t.Error("a refused push went on")
		}
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-push")))
		g.ends("again", 0, opened)
		delivered(t)
	})

	row("gh fails at create", func(t *testing.T) {
		put(t, g.gh, "fail-create", "")
		g.ends("failed", 1, "PENDING deliver pr-failed")
		must(t, os.Remove(filepath.Join(g.gh, "fail-create")))
		g.ends("again", 0, opened)
		delivered(t)
		put(t, g.gh, "fail-edit", "")
		g.ends("the edit", 1, "PENDING deliver pr-failed")
	})

	row("ended after the commit, before the index is settled", func(t *testing.T) {
		less := append([]string{"mixed.md"}, pullDeliverOurs...)
		g.git("update-index", "--add", "--cacheinfo", "100644,"+g.blob(pullText("O"))+",mixed.md") // the operator staged their side
		was, committed := g.state(less...), false
		g.run = func(x base.Cmd) (base.Out, bool) {
			committed = committed || slices.Contains(x.Argv, "commit")
			if committed && slices.Contains(x.Argv, "ls-files") {
				return base.Out{Exit: 128}, true
			}
			return base.Out{}, false
		}
		_, errOut := g.ends("not settled", 2, "REFUSED deliver-index-reset rc=2")
		g.typed("not settled", errOut, []string{PullDeliverVerb, g.base, g.ships})
		g.run = nil
		g.git("update-ref", "HEAD", g.git("commit-tree", "-m", "mine", "-p", "HEAD", "HEAD^{tree}")) // the operator went on from it
		out, _ := g.ends("again", 0, opened)
		if g.git("show", ":mixed.md")+"\n" != pullText("OP") || strings.Contains(out, "deliver-staged-kept") {
			t.Errorf("what was staged is lost: %s", out)
		}
		if left := g.git("diff", "--cached", "--name-only"); left != "mixed.md\nstaged mine" {
			t.Errorf("staged after it: %q", left)
		}
		if n := g.commits(); n != "2" {
			t.Errorf("%s commits", n)
		}
		if g.state(less...) != was {
			t.Error("something outside the pull's files changed")
		}
	})

	row("after the merge, by a squash too", func(t *testing.T) { // the old branch opens no second pull request
		g.ends("the delivery", 0, opened)
		put(t, g.gh, "open", "7\thttps://example.invalid/pull/7\t"+g.head()+"\n")
		if asked := g.asked(); !strings.Contains(asked, "[pr][list][--head]["+pullDeliverBranch+"][--state][all]") || !strings.Contains(asked, "headRefOid") {
			t.Error(asked)
		}
		_, errOut := g.ends("merged", 1, "REFUSED deliver-no-commit rc=1")
		if made, err := os.ReadFile(filepath.Join(g.gh, "made")); err != nil || string(made) != "x\n" || !strings.Contains(errOut, "https://example.invalid/pull/7 of this branch is merged") {
			t.Errorf("%q %v %s", made, err, errOut)
		}
		put(t, g.gh, "open", "7\thttps://example.invalid/pull/7\t"+strings.Repeat("a1", 20)+"\n")
		g.ends("a later commit", 0, opened)
	})
	row("the body cannot be made", func(t *testing.T) {
		before := g.head()
		g.seam = func(c *pullDeliverCalls) {
			c.Body = func(base.World, ...string) ([]byte, error) { return nil, errors.New("no") }
		}
		g.ends("no body", 2, "REFUSED deliver-pr-body rc=2")
		g.seam = func(c *pullDeliverCalls) {
			c.Body = func(base.World, ...string) ([]byte, error) { return make([]byte, 60001), nil }
		}
		_, errOut := g.ends("60001", 1, "REFUSED deliver-pr-body-oversize rc=1")
		g.typed("60001", errOut, []string{PullDeliverVerb, g.base, g.ships})
		g.seam = func(c *pullDeliverCalls) {
			c.Body = func(base.World, ...string) ([]byte, error) { return nil, &pullBodyFull{50000} }
		}
		_, errOut = g.ends("rows that do not fit", 1, "REFUSED deliver-pr-body-oversize rc=1")
		g.typed("rows that do not fit", errOut, []string{PullDeliverVerb, g.base, g.ships})
		if g.head() != before || !strings.Contains(errOut, "No commit was made") {
			t.Errorf("it is committed: %s", errOut)
		}
		// Notes that the commit itself brings can be too much after it.
		asked := 0
		g.seam = func(c *pullDeliverCalls) {
			c.Body = func(base.World, ...string) ([]byte, error) { asked++; return make([]byte, 60000*asked), nil }
		}
		_, errOut = g.ends("after the commit", 1, "REFUSED deliver-pr-body-oversize rc=1")
		g.typed("after the commit", errOut, []string{PullDeliverVerb, g.base, g.ships})
		if g.head() == before || !strings.Contains(errOut, "is committed and not pushed") {
			t.Errorf("not committed: %s", errOut)
		}
		if g.pushed() != "" {
			t.Error("pushed with a body that is too long")
		}
		g.seam = func(c *pullDeliverCalls) {
			c.Body = func(base.World, ...string) ([]byte, error) { return make([]byte, 60000), nil }
		}
		g.ends("60000", 0, opened)
		delivered(t)
	})

	row("a hook adds the operator's edit", func(t *testing.T) {
		put(t, g.w.Root, "staged mine", "mine, and more\n")
		entries := []string{"ls-files", "-s", "--", "mine.md", "staged mine", "untracked mine"}
		index, head := g.git(entries...), g.head()
		g.hook("pre-commit", "git add mixed.md mine.md 'untracked mine' 'staged mine'")
		stop := "REFUSED deliver-hook-changed rc=1"
		out, errOut := g.ends("added", 1, stop)
		for _, p := range []string{"mixed.md", "mine.md", "untracked mine", "staged mine"} {
			if !strings.Contains(out, "NOTE deliver-hook-changed "+p+" ") {
				t.Errorf("%s is not named: %s", p, out)
			}
		}
		g.ends("run again", 1, stop)
		g.ends("one of four named", 1, stop, "mixed.md")
		if g.pushed() != "" || g.commits() != "1" {
			t.Error("the edit was pushed, or committed twice")
		}
		// The way back, as printed.
		undo := regexp.MustCompile("`(git reset --soft [^`]*)`").FindStringSubmatch(errOut)
		if undo == nil {
			t.Fatal(errOut)
		}
		if out := g.w.Run(base.Cmd{Dir: g.w.Root, Argv: []string{"sh", "-c", undo[1]}}); out.Exit != 0 {
			t.Fatalf("%s: %s", undo[1], out.Stderr)
		}
		if g.head() != head || g.git(entries...) != index || g.git("show", ":mixed.md")+"\n" != pullText("P") {
			t.Error("the commit was not taken back")
		}
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		put(t, g.w.Root, "fixed", "the hook\n") // and the operator commits something before the next run
		g.git("add", "fixed")
		g.git("commit", "-q", "-m", "mine", "--", "fixed")
		g.ends("without the hook", 0, opened)
		if g.git("diff", "--name-only", "HEAD^", "HEAD", "--", "mine.md", "untracked mine", "staged mine") != "" || g.git("show", "HEAD:mixed.md")+"\n" != pullText("P") || g.git(entries...) != index {
			t.Error("the operator's edit is in the update")
		}
	})

	row("a hook's edits are let in", func(t *testing.T) {
		g.hook("pre-commit", "git add mixed.md mine.md 'untracked mine'")
		g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		out, _ := g.ends("every one named", 0, opened, "mixed.md", "mine.md", "untracked mine")
		if strings.Count(out, "NOTE deliver-dirty-whole ") != 3 {
			t.Errorf("not told: %s", out)
		}
		delivered(t)
		if left := g.git("status", "--porcelain", "--", "mixed.md", "mine.md", "untracked mine"); left != "" {
			t.Errorf("the project's index was left behind: %q", left)
		}
		g.ends("named no more", 0, "DECIDE pr https://example.invalid/pull/7 updated")
	})

	row("a hook's edits named before it adds them", func(t *testing.T) {
		g.hook("pre-commit", "git add mixed.md mine.md 'untracked mine'")
		out, _ := g.ends("named", 0, opened, "mine.md", "untracked mine", "mixed.md")
		if strings.Count(out, "NOTE deliver-dirty-whole mine.md ") != 1 {
			t.Errorf("not told: %s", out)
		}
		delivered(t)
		if left := g.git("status", "--porcelain", "--", "mixed.md", "mine.md", "untracked mine"); left != "" {
			t.Errorf("the project's index was left behind: %q", left)
		}
	})

	row("the commit is amended without the edit", func(t *testing.T) {
		g.hook("pre-commit", "git add mine.md")
		g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		must(t, os.WriteFile(filepath.Join(g.w.Root, ".git/ai-dlc-pull/kept"), nil, 0o644))
		g.git("commit", "-q", "--amend", "--only", "-m", "without", "--", "added.md")
		g.ends("amended, the edit still in it", 1, "REFUSED deliver-hook-changed rc=1")
		g.git("reset", "-q", "--soft", "HEAD^")
		g.git("reset", "-q", "--", "mine.md")
		g.ends("taken back", 0, opened)
		delivered(t)
	})

	row("a hook that changes the pull's own files", func(t *testing.T) {
		g.hook("pre-commit", "echo made > made.txt; echo hooked >> pulled.md; git add made.txt pulled.md")
		g.ends("its own", 0, opened)
		if !strings.HasSuffix(g.git("show", "HEAD:pulled.md"), "hooked") || g.git("show", "HEAD:made.txt") != "made" {
			t.Error("the hook's work is not in the commit")
		}
	})

	row("a hook that refuses the commit", func(t *testing.T) {
		g.hook("pre-commit", "echo no >&2; exit 1")
		_, errOut := g.refuses("refused", 2, "REFUSED deliver-commit rc=2")
		if !strings.Contains(errOut, "no") {
			t.Error(errOut)
		}
		// The operator's own commit after it is not taken for the update's.
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		g.git("commit", "-q", "-m", "mine", "--", "mine.md", "pulled.md")
		g.ends("again", 0, opened)
	})

	row("whether git committed cannot be read", func(t *testing.T) {
		g.hook("post-commit", "mv .git/HEAD .git/HEAD.away")
		_, errOut := g.ends("not known", 2, "REFUSED deliver-commit rc=2")
		must(t, os.Rename(filepath.Join(g.w.Root, ".git/HEAD.away"), filepath.Join(g.w.Root, ".git/HEAD")))
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/post-commit")))
		if n := g.commits(); n != "1" {
			t.Fatalf("%s commits: %s", n, errOut)
		}
		g.ends("again", 0, opened)
	})

	row("no commit was made and that is not known, then one by hand", func(t *testing.T) {
		g.hook("pre-commit", "mv .git/HEAD .git/HEAD.away; exit 1")
		g.ends("not known", 2, "REFUSED deliver-commit rc=2")
		must(t, os.Rename(filepath.Join(g.w.Root, ".git/HEAD.away"), filepath.Join(g.w.Root, ".git/HEAD")))
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		if n := g.commits(); n != "0" {
			t.Fatalf("%s commits", n)
		}
		g.git("commit", "-q", "-m", "by hand", "--", "mine.md", "pulled.md")
		_, errOut := g.ends("with an edit of the operator's", 1, "REFUSED deliver-hook-changed rc=1")
		take := "git reset --soft " + g.head() + "^"
		if !strings.Contains(errOut, "or you made that commit yourself") || !strings.Contains(errOut, "`"+take+"`") {
			t.Error(errOut)
		}
		g.git(strings.Fields(take)[1:]...)
		// The edit is staged now, and the refusal says how to take it out of the index.
		if _, errOut = g.ends("taken back", 1, "REFUSED deliver-pull-writes-moved rc=1"); !strings.Contains(errOut, "`git --literal-pathspecs restore --staged -- <path>`") {
			t.Error(errOut)
		}
		g.git("restore", "--staged", "--", "mine.md")
		g.ends("unstaged", 0, opened)
	})

	row("every file committed by hand, and the words of each stop followed", func(t *testing.T) {
		g.hook("pre-commit", "mv .git/HEAD .git/HEAD.away; exit 1")
		g.ends("not known", 2, "REFUSED deliver-commit rc=2")
		must(t, os.Rename(filepath.Join(g.w.Root, ".git/HEAD.away"), filepath.Join(g.w.Root, ".git/HEAD")))
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		put(t, g.w.Root, "later.md", "made since\n")
		g.git("add", "-A")
		g.git("commit", "-q", "-m", "by hand")
		g.ends("committed", 1, "REFUSED deliver-hook-changed rc=1")
		g.git("reset", "--soft", g.head()+"^")
		named := func(out string) (paths []string) {
			for _, l := range strings.Split(out, "\n") {
				if l, ok := strings.CutPrefix(l, "NOTE pull-writes-moved "); ok {
					path, _, _ := strings.Cut(l, " recorded ")
					paths = append(paths, path)
				}
			}
			return paths
		}
		out, _ := g.ends("staged", 1, "REFUSED deliver-pull-writes-moved rc=1")
		staged := named(out)
		if !slices.Contains(staged, "later.md") || !slices.Contains(staged, "new.md") || !slices.Contains(staged, "mine.md") {
			t.Fatalf("named %q", staged)
		}
		g.git(append([]string{"restore", "--staged", "--"}, staged...)...)
		// Only what was made since the last step is still named, and that is moved out.
		out, errOut := g.ends("unstaged", 1, "REFUSED deliver-pull-writes-moved rc=1")
		if left := named(out); !slices.Equal(left, []string{"later.md"}) || !strings.Contains(errOut, "staged out of git's index, a new one too") {
			t.Fatalf("still named %q: %s", left, errOut)
		}
		must(t, os.Rename(filepath.Join(g.w.Root, "later.md"), filepath.Join(t.TempDir(), "later.md")))
		g.ends("moved out", 0, opened)
		for _, p := range staged {
			if _, err := os.Lstat(filepath.Join(g.w.Root, p)); p != "later.md" && err != nil {
				t.Error(err)
			}
		}
	})

	// The line of each file says what is recorded of it, and the way that the refusal prints for it is followed, staged or not.
	type edit struct {
		file, recorded, way string // recorded "": the file's content before the edit
		staged              bool
	}
	for _, p := range []struct {
		name  string
		wrote bool // the pull wrote the files
		edits []edit
	}{
		{"files that the pull did not write", false, []edit{
			{"fresh.md", "none", "stash", false}, {"fresh-staged.md", "none", "out", true},
			{"theirs.md", "none", "stash", true}, {"theirs-gone.md", "none", "gone", false},
			{"dropped.md", "-", "out", false},
		}},
		{"files that the pull wrote", true, []edit{{"pulled.md", "", "undo", true}, {"added.md", "", "undo", false}, {"mixed.md", "", "undo", false}}},
	} {
		row("an edit since the last step, "+p.name, func(t *testing.T) {
			for _, f := range []string{"theirs.md", "theirs-gone.md", "dropped.md"} {
				put(t, g.w.Root, f, f+"\n")
			}
			g.git("add", "theirs.md", "theirs-gone.md", "dropped.md")
			g.git("commit", "-qm", "more", "--", "theirs.md", "theirs-gone.md", "dropped.md")
			must(t, os.Remove(filepath.Join(g.w.Root, "dropped.md")))
			g.records("mixed.md", "pulled.md", "added.md", pullDeliverLeft, "dropped.md")
			was := map[string]string{}
			var want, staged []string
			for _, s := range p.edits {
				at := filepath.Join(g.w.Root, s.file)
				text, err := os.ReadFile(at)
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				was[s.file] = string(text)
				put(t, g.w.Root, s.file, string(text)+"mine\n")
				now := "-"
				if s.way == "gone" {
					must(t, os.Remove(at))
				} else {
					now = g.blob(string(text) + "mine\n")
				}
				recorded := s.recorded
				if recorded == "" {
					recorded = g.blob(string(text))
				}
				want = append(want, "NOTE pull-writes-moved "+s.file+" recorded "+recorded+" now "+now)
				if s.staged {
					g.git("add", "--", s.file)
					staged = append(staged, s.file)
				}
			}
			named := func(what string) {
				t.Helper()
				out, errOut := g.ends(what, 1, "REFUSED deliver-pull-writes-moved rc=1")
				sameNotes(t, what, out, want)
				if t.Failed() {
					t.FailNow()
				}
				if !strings.Contains(errOut, "the pull wrote the file, and a stash or a commit would take") ||
					!strings.Contains(errOut, "did not write it: stash it, `git --literal-pathspecs stash push -u -- <path>`, or, if it is a new file that no commit holds, move it out") {
					t.Fatalf("%s: %s", what, errOut)
				}
			}
			named("named")
			g.git(append([]string{"restore", "--staged", "--"}, staged...)...)
			named("unstaged")
			for _, s := range p.edits {
				switch s.way {
				case "stash", "gone":
					g.git("stash", "push", "-u", "--", s.file)
				case "undo":
					put(t, g.w.Root, s.file, was[s.file])
				default:
					must(t, os.Rename(filepath.Join(g.w.Root, s.file), filepath.Join(t.TempDir(), "aside")))
				}
			}
			g.ends("then", 0, opened)
			if !p.wrote {
				return
			}
			for _, s := range p.edits {
				g.each(t, s.file, func(t *testing.T) {
					if text := strings.ReplaceAll(was[s.file], pullText("OP"), pullText("P")); g.git("show", "HEAD:"+s.file)+"\n" != text {
						t.Error("the pull's own change is not in the update")
					}
				})
			}
		})
	}

	row("a file that was there and in no commit", func(t *testing.T) {
		at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/run-1-1/apply.out")
		rows, err := os.ReadFile(at)
		must(t, err)
		must(t, os.WriteFile(at, append(rows, "WORKLIST\tx\tnew.md\td\nWORKLIST\tx\tstaged mine\td\n"...), 0o644))
		put(t, g.w.Root, "new.md", "mine\nthe pull's\n")
		out, errOut := g.refuses("not named", 1, "REFUSED deliver-dirty-overlap rc=1")
		if !strings.Contains(out, "NOTE deliver-dirty-overlap new.md new\n") || !strings.Contains(out, "NOTE deliver-dirty-overlap staged mine new\n") || strings.Contains(out, pullDeliverLeft) {
			t.Error(out)
		}
		if command := NextStep(PullDeliverVerb, "--whole", "staged mine", "--whole", "new.md", g.base, g.ships); !strings.Contains(errOut, command) {
			t.Errorf("no %q in %q", command, errOut)
		}
		g.refuses("one named", 1, "REFUSED deliver-dirty-overlap rc=1", "new.md")
		out, _ = g.ends("both named", 0, opened, "new.md", "staged mine")
		if strings.Count(out, "NOTE deliver-dirty-whole new.md ") != 1 || !strings.Contains(g.git("log", "-1", "--format=%B"), "NOTE deliver-dirty-whole new.md ") || g.git("show", "HEAD:new.md") != "mine\nthe pull's" {
			t.Error("the file is not in the commit, or not told of")
		}
	})

	row("the release's own bytes under another name, and a changed leftover", func(t *testing.T) {
		put(t, g.w.Root, pullDeliverLeft, "g, by hand\n")
		g.refuses("moved", 1, "REFUSED deliver-pull-writes-moved rc=1")
		id := projBlobID([]byte("g, by hand\n"))
		at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/pull-writes")
		text, err := os.ReadFile(at)
		must(t, err)
		must(t, os.WriteFile(at, regexp.MustCompile(`(run\.sh\t)[0-9a-f]+`).ReplaceAll(text, []byte("${1}"+id)), 0o644))
		out, _ := g.refuses("recorded, and not the release's", 1, "REFUSED deliver-dirty-overlap rc=1")
		if !strings.Contains(out, "NOTE deliver-dirty-overlap "+pullDeliverLeft+" new\n") {
			t.Error(out)
		}
	})

	row("a file that is not merged", func(t *testing.T) {
		g.git("update-index", "--force-remove", "pulled.md")
		in := base.Cmd{Dir: g.w.Root, Argv: []string{"git", "update-index", "--index-info"}, Stdin: []byte(
			"100644 " + g.git("rev-parse", "HEAD:mixed.md") + " 2\tpulled.md\n100644 " + g.git("rev-parse", "HEAD:mine.md") + " 3\tpulled.md\n")}
		if out := g.w.Run(in); out.Exit != 0 {
			t.Fatalf("%s", out.Stderr)
		}
		_, errOut := g.refuses("unmerged", 1, "REFUSED deliver-unmerged pulled.md rc=1")
		g.typed("unmerged", errOut, []string{PullDeliverVerb, g.base, g.ships})
		if r, _, _ := g.deliver(); r.Values["refused"] != "deliver-unmerged" || r.Values["outcome"] != "refused" {
			t.Error(r.Values)
		}
	})

	row("both changed the same lines", func(t *testing.T) {
		g.git("commit", "-q", "--allow-empty", "-m", "x")
		put(t, g.w.Root, "mixed.md", pullText("X"))
		at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/pull-writes")
		must(t, os.Remove(at))
		out, _ := g.refuses("overlap", 1, "REFUSED deliver-dirty-overlap rc=1")
		if !strings.Contains(out, "NOTE pull-writes-unrecorded ") || !strings.Contains(out, "NOTE deliver-dirty-overlap mixed.md overlap\n") {
			t.Error(out)
		}
	})

	row("an edit since the last step", func(t *testing.T) {
		put(t, g.w.Root, "pulled.md", "by hand\n")
		out, errOut := g.refuses("moved", 1, "REFUSED deliver-pull-writes-moved rc=1")
		if strings.Count(out, "NOTE pull-writes-moved pulled.md recorded ") != 1 || !strings.Contains(errOut, NextStep(PullRecordVerb, g.base, g.ships, "--", "pulled.md")) || !strings.Contains(errOut, NextStep(PullDeliverVerb, g.base, g.ships)) {
			t.Errorf("%s%s", out, errOut)
		}
		r, _, _ := pullProgram(g.w, g.c, func(w base.World) base.Result {
			return pullRecord(w, []string{g.base, g.ships, "--", "pulled.md"}, func(base.World, string, string) ([]string, error) { return nil, nil })
		})
		if r.Exit != 0 {
			t.Fatal(r)
		}
		out, _ = g.ends("recorded", 0, opened)
		if !strings.Contains(out, "NOTE pull-writes-rerecorded pulled.md re-recorded by pull record at the operator's request; ") {
			t.Error(out)
		}
	})

	row("made or staged since the last step", func(t *testing.T) {
		put(t, g.w.Root, "notes of mine.txt", "mine\n")
		put(t, g.w.Root, "another", "mine\n")
		g.git("add", "--", "another", "mine.md")
		// What the update's own rows ask for after its last step is not the operator's.
		put(t, g.w.Root, ledgerDir+"reconcile-log-1.md", "the log\n")
		put(t, g.w.Root, applyAgentsAt+"made.md", "---\n<!-- AI/DLC GENERATED: by a later program -->\n")
		put(t, g.w.Root, applyAgentsAt+"mine.md", "---\nLeave a file with "+pullAgentStart+" alone.\n")
		defer os.RemoveAll(filepath.Join(g.w.Root, ".claude/agents"))
		names := []string{applyAgentsAt + "mine.md", "another", "mine.md", "notes of mine.txt"}
		out, errOut := g.refuses("not named", 1, "REFUSED deliver-pull-writes-moved rc=1")
		for _, p := range names {
			if !strings.Contains(out, "NOTE pull-writes-moved "+p+" recorded none now ") {
				t.Errorf("%s is not named: %s", p, out)
			}
		}
		if strings.Count(out, "NOTE pull-writes-moved ") != 4 || !strings.Contains(errOut, "git --literal-pathspecs restore --staged") {
			t.Errorf("%s%s", out, errOut)
		}
		must(t, os.Remove(filepath.Join(g.w.Root, applyAgentsAt+"mine.md")))
		// The next step takes the new ones, told of. A file that was the operator's before the pull is never taken.
		none := func(base.World, string, string) ([]string, error) { return nil, nil }
		_, out, _ = pullProgram(g.w, g.c, func(w base.World) base.Result {
			r, err := pullStart(w, true)
			must(t, err)
			pair, _, err := pullCommits(w, g.base, g.ships)
			must(t, err)
			must(t, pullArm(r, pair, "finish", none))
			return base.Result{}
		})
		if out != "NOTE pull-writes-absorbed another recorded none now "+g.blob("mine\n")+" by finish\nNOTE pull-writes-absorbed notes of mine.txt recorded none now "+g.blob("mine\n")+" by finish\n" {
			t.Errorf("the next step says %q", out)
		}
		out, _ = g.refuses("after the next step", 1, "REFUSED deliver-pull-writes-moved rc=1")
		if strings.Count(out, "NOTE pull-writes-moved ") != 1 || !strings.Contains(out, " mine.md recorded none") {
			t.Error(out)
		}
		g.git("restore", "--staged", "--", "mine.md")
		g.ends("unstaged", 0, opened)
		if got := g.git("diff", "--name-only", "HEAD^", "HEAD", "--", "mine.md", applyAgentsAt, ledgerDir+"reconcile-log-1.md"); got != applyAgentsAt+"made.md\n"+ledgerDir+"reconcile-log-1.md" {
			t.Errorf("the update holds %q", got)
		}
	})

	row("made or staged since, and recorded", func(t *testing.T) {
		// The command that the refusal prints is the whole of what is to be done.
		put(t, g.w.Root, "notes of mine.txt", "mine\n")
		g.git("add", "--", "mine.md")
		_, errOut := g.refuses("not named", 1, "REFUSED deliver-pull-writes-moved rc=1")
		named := []string{g.base, g.ships, "--", "mine.md", "notes of mine.txt"}
		_, told, _ := strings.Cut(errOut, "run this one command")
		again := []string{PullDeliverVerb, g.base, g.ships}
		g.typed("not named", told, append([]string{PullRecordVerb}, named...), again)
		r, _, said := pullProgram(g.w, g.c, func(w base.World) base.Result {
			return pullRecord(w, named, func(base.World, string, string) ([]string, error) { return nil, nil })
		})
		if r.Exit != 0 {
			t.Fatal(r, said)
		}
		g.ends("recorded", 0, opened)
		if got := g.git("diff", "--name-only", "HEAD^", "HEAD", "--", "mine.md", "notes of mine.txt"); got != "mine.md\nnotes of mine.txt" {
			t.Errorf("the update holds %q", got)
		}
	})

	row("every other way a file can have changed since the last step", func(t *testing.T) {
		at := func(p string) string { return filepath.Join(g.w.Root, p) }
		link := func(to, p string) { must(t, os.Symlink(to, at(p))) }
		state := classifyOut + "private/s"
		old, gone := applyAgentsAt+"old.md", applyAgentsAt+"gone.md"
		staged, byHand, out2 := applyAgentsAt+"staged.md", applyAgentsAt+"by-hand.md", applyAgentsAt+"unindexed.md"
		for _, p := range []string{"mode", "kind", "staged alone", byHand} {
			put(t, g.w.Root, p, "x\n")
		}
		for _, p := range []string{old, gone, staged, out2} {
			put(t, g.w.Root, p, "---\n"+pullAgentStart+" -->\n")
		}
		link("mode", "link")
		mine := []string{"mode", "kind", "staged alone", "link", old, gone, staged, byHand, out2}
		g.git(append([]string{"add", "--"}, mine...)...)
		g.git(append([]string{"commit", "-q", "-m", "more of the project", "--"}, mine...)...)
		// The state file was changed when the pull began.
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		k, err := pullKeptRead(g.w, gitDir)
		must(t, err)
		text, err := os.ReadFile(at(state))
		must(t, err)
		k.Snapshot.Rows = append(k.Snapshot.Rows, pullStatusRow{XY: " M", Index: g.git("rev-parse", "HEAD:"+state), Work: g.blob(string(text)), Path: state, Pair: "-"})
		must(t, os.WriteFile(pullRunsFile(gitDir, "dirty-snapshot"), pullSnapshotFormat(k.Snapshot), 0o644))

		must(t, os.Chmod(at("mode"), 0o755))
		must(t, os.Remove(at("kind")))
		must(t, os.Remove(at("link")))
		link("mode", "kind")
		link("staged alone", "link")
		put(t, g.w.Root, "staged alone", "y\n")
		g.git("add", "--", "staged alone", state)
		put(t, g.w.Root, "staged alone", "x\n")
		g.git("rm", "-q", "--cached", "--", out2)
		for _, p := range []string{old, staged, out2} {
			put(t, g.w.Root, p, "---\n"+pullAgentStart+" -->\nnew\n")
		}
		g.git("add", "--", staged)
		must(t, os.Remove(at(byHand)))
		must(t, os.Remove(at(gone))) // the program takes the definition of a role away that is no more
		out, _ := g.refuses("not named", 1, "REFUSED deliver-pull-writes-moved rc=1")
		for _, p := range []string{"mode", "kind", "staged alone", "link", old, state, staged, byHand, out2} {
			if !strings.Contains(out, "NOTE pull-writes-moved "+p+" recorded none now ") {
				t.Errorf("%s is not named: %s", p, out)
			}
		}
		if strings.Count(out, "NOTE pull-writes-moved ") != 9 {
			t.Error(out)
		}
	})

	row("a new file between two applies", func(t *testing.T) {
		put(t, g.w.Root, "notes of mine.txt", "mine\n")
		none := func(base.World, string, string) ([]string, error) { return nil, nil }
		_, out, _ := pullProgram(g.w, g.c, func(w base.World) base.Result {
			r, err := pullStart(w, true)
			must(t, err)
			pair, _, err := pullCommits(w, g.base, g.ships)
			must(t, err)
			must(t, pullArm(r, pair, "apply", none))
			return base.Result{}
		})
		if out != "NOTE pull-writes-absorbed notes of mine.txt recorded none now "+g.blob("mine\n")+" by apply\n" {
			t.Errorf("the apply says %q", out)
		}
		if out, _ = g.ends("delivered", 0, opened); !strings.Contains(out, "NOTE pull-writes-rerecorded notes of mine.txt ") {
			t.Error(out)
		}
	})

	row("a hook that also makes a file", func(t *testing.T) {
		g.hook("pre-commit", "echo made > made.txt; echo hook >> tool.sh; echo hook >> pulled.md; echo hook >> mixed.md; git add made.txt tool.sh pulled.md mixed.md mine.md")
		put(t, g.w.Root, "tool.sh", "x\n")
		g.git("add", "--", "tool.sh")
		g.git("commit", "-q", "--no-verify", "-m", "a tool", "--", "tool.sh")
		_, errOut := g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		if !strings.Contains(errOut, applyRun(PullRecordVerb, g.base, g.ships, "--", "made.txt", "pulled.md", "tool.sh", "mixed.md")+", which takes these files as they are on disk now") {
			t.Error(errOut)
		}
		g.git("reset", "-q", "--soft", "HEAD^")
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		g.records("made.txt", "pulled.md", "tool.sh", "mixed.md")
		g.ends("as printed", 0, opened)
	})

	row("the record of another pull's commit", func(t *testing.T) {
		g.hook("pre-commit", "git add mine.md")
		g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/deliver-commit."+g.ships)
		text, err := os.ReadFile(at)
		must(t, err)
		must(t, os.WriteFile(at, []byte(strings.Replace(string(text), g.ships, g.base, 1)), 0o644))
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		g.git("add", "--", "mine.md", "mixed.md")
		index := g.git("ls-files", "-s")
		g.ends("another pull's", 0, opened)
		if g.git("ls-files", "-s") != index {
			t.Error("what was staged since is lost")
		}
	})

	row("rows of another pull's record", func(t *testing.T) {
		p, gitDir, err := pullProject(g.w)
		must(t, err)
		g.git("add", "--", "mine.md")
		id, err := pullHeld(p, "mine.md")
		must(t, err)
		must(t, os.WriteFile(pullRunsFile(gitDir, "pull-writes"), pullWritesFormat(pullWrites{Theirs: g.base, Rows: []pullWrite{{"mine.md", id}}}), 0o644))
		none := func(base.World, string, string) ([]string, error) { return nil, nil }
		pullProgram(g.w, g.c, func(w base.World) base.Result {
			r, err := pullStart(w, true)
			must(t, err)
			pair, _, err := pullCommits(w, g.base, g.ships)
			must(t, err)
			must(t, pullArm(r, pair, "apply", none))
			return base.Result{}
		})
		k, err := pullKeptRead(g.w, gitDir)
		must(t, err)
		if k.Writes.Theirs != g.ships || len(k.Writes.Rows) == 0 {
			t.Fatalf("%+v", k.Writes)
		}
		for _, r := range k.Writes.Rows {
			if r.Path == "mine.md" {
				t.Error("the operator's edit became this pull's")
			}
		}
	})

	row("taken out of the index, still on disk", func(t *testing.T) {
		put(t, g.w.Root, "tool.log", "x\n")
		g.git("add", "--", "tool.log")
		g.git("commit", "-q", "-m", "a log", "--", "tool.log")
		g.git("rm", "-q", "--cached", "--", "tool.log")
		if _, errOut := g.refuses("not named", 1, "REFUSED deliver-pull-writes-moved rc=1"); !strings.Contains(errOut, "tool.log was taken out of git's index") {
			t.Error(errOut)
		}
		g.records("tool.log")
		g.ends("recorded", 0, opened)
		if g.git("ls-tree", "--name-only", "HEAD", "tool.log") != "tool.log" || g.git("status", "--porcelain", "--", "tool.log") != "" {
			t.Error("the file is not committed as it is on disk")
		}
	})

	row("a file changed before the pull that now holds what the release ships", func(t *testing.T) {
		const at = pullScripts + "a.sh"
		put(t, g.w.Root, at, "old\n")
		g.git("add", "--", at)
		g.git("commit", "-q", "-m", "a script", "--", at)
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		snap, _, err := pullRunsSnapshot(g.w, gitDir)
		must(t, err)
		put(t, g.w.Root, at, "mine\n")
		snap.Rows = append(snap.Rows, pullStatusRow{XY: " M", Index: g.blob("old\n"), Work: g.git("hash-object", "-w", "--", at), Path: at, Pair: "-"})
		put(t, gitDir, "ai-dlc-pull/dirty-snapshot", string(pullSnapshotFormat(snap)))
		g.git("add", "--", at)
		put(t, g.w.Root, at, "a\n")
		if out, _ := g.refuses("another version is staged", 1, "REFUSED deliver-pull-writes-moved rc=1"); !strings.Contains(out, " "+at+" ") {
			t.Error(out)
		}
		g.git("restore", "--staged", "--", at)
		g.ends("nothing is staged", 0, opened)
		if got := g.git("rev-parse", "HEAD:"+at); got != g.blob("a\n") {
			t.Errorf("the update holds %s", got)
		}
	})

	row("files out of the index that are committed all the same", func(t *testing.T) {
		const at = pullScripts + "a.sh" // out of the index before the pull, with the release's content
		g.git("rm", "-q", "--cached", "--", at)
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		snap, _, err := pullRunsSnapshot(g.w, gitDir)
		must(t, err)
		id := g.blob("a\n")
		snap.Rows = append(snap.Rows, pullStatusRow{XY: "D ", Index: "-", Work: id, Path: at, Pair: "-"}, pullStatusRow{XY: "??", Index: "-", Work: id, Path: at, Pair: "-"})
		put(t, gitDir, "ai-dlc-pull/dirty-snapshot", string(pullSnapshotFormat(snap)))
		g.git("rm", "-q", "--cached", "--", "pulled.md") // and a file of the pull since
		out, _ := g.ends("delivered", 0, opened)
		sameNotes(t, "delivered", out, []string{noManifest})
		g.each(t, "pulled.md", func(t *testing.T) {
			if got := g.git("rev-parse", "HEAD:pulled.md"); got != g.blob(pullText("P")) {
				t.Errorf("the update holds %s", got)
			}
		})
		g.each(t, at, func(t *testing.T) {
			if got := g.git("status", "--porcelain", "--", at); got != "D  "+at+"\n?? "+at {
				t.Errorf("the operator's removal: %q", got)
			}
		})
	})

	row("a file of the pull out of the index and ignored, and the mode of a new release file", func(t *testing.T) {
		f, other := pullScripts+"a.sh", pullScripts+"b.sh"
		g.scriptless()
		put(t, g.w.Root, f, "a\n")
		put(t, g.w.Root, other, "b\n")
		g.records(f, other)
		must(t, os.Chmod(filepath.Join(g.w.Root, f), 0o755))
		put(t, g.w.Root, ".git/info/exclude", "pulled.md\n")
		g.git("rm", "-q", "--cached", "--", "pulled.md")
		out, _ := g.ends("told", 0, opened)
		sameNotes(t, "told", out, []string{
			noManifest, rerecorded(f), rerecorded(other),
			"NOTE deliver-untracked pulled.md was taken out of git's index and is still on disk: the update commits its removal",
			pullModeLeft(pullPair{from: g.base, theirs: g.ships}, nil, f, "644"),
		})
		g.each(t, "pulled.md", func(t *testing.T) {
			if !strings.Contains(g.git("log", "-1", "--format=%B"), "NOTE deliver-untracked pulled.md ") {
				t.Error("the message does not tell of the removal")
			}
			if g.git("ls-tree", "--name-only", "HEAD", "pulled.md") != "" {
				t.Error("the removal is not committed")
			}
		})
	})

	row("a clean file of the operator's, out of the index", func(t *testing.T) {
		put(t, g.w.Root, "own.md", "own\n")
		g.git("add", "--", "own.md")
		g.git("commit", "-q", "-m", "own", "--", "own.md")
		g.git("rm", "-q", "--cached", "--", "own.md")
		for ignored, commits := range map[string]string{"": "it as it is on disk", "own.md\n": "its removal"} {
			put(t, g.w.Root, ".git/info/exclude", ignored)
			if _, out, errOut := g.deliver(); !strings.Contains(errOut, "own.md was taken out of git's index and is still on disk: the update commits "+commits+" once") {
				t.Errorf("ignored %q: %s%s", ignored, out, errOut)
			} else {
				_, way, _ := strings.Cut(errOut, "once the record names it;")
				(typedProject{t: t, w: g.w}).line(typedFill(lineOf(t, way, "git --literal-pathspecs restore --staged -- "), "own.md"), "index:own.md")
				if g.git("ls-files", "--", "own.md") == "" {
					t.Errorf("ignored %q: it is not back in the index", ignored)
				}
				g.git("rm", "-q", "--cached", "--", "own.md")
			}
		}
		must(t, os.Remove(filepath.Join(g.w.Root, "own.md")))
		put(t, g.w.Root, "own.md/x", "x\n")
		if _, out, errOut := g.deliver(); strings.Contains(errOut, "is still on disk") || !strings.Contains(out, "own.md") {
			t.Errorf("a directory: %s%s", out, errOut)
		}
	})

	row("a rename by letter case, and release files that the commit does not hold", func(t *testing.T) {
		ignored, staged := pullScripts+"a.sh", pullScripts+"b.sh"
		g.scriptless()
		g.git("mv", "pulled.md", "Pulled.md")
		renamed := []string{noManifest, rerecorded("Pulled.md")}
		// Where the volume tells the two names apart, the old one is gone, and the record is told of that too.
		if _, err := os.Lstat(filepath.Join(g.w.Root, "pulled.md")); os.IsNotExist(err) {
			renamed = append(renamed, rerecorded("pulled.md"))
		} else {
			must(t, err)
		}
		g.records("pulled.md", "Pulled.md")
		put(t, g.w.Root, ignored, "a\n")
		put(t, g.w.Root, staged, "b\n")
		put(t, g.w.Root, ".git/info/exclude", "a.sh\n")
		g.git("add", "--", staged)
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		k, err := pullKeptRead(g.w, gitDir)
		must(t, err)
		id := g.blob("b\n")
		k.Snapshot.Rows = append(k.Snapshot.Rows, pullStatusRow{XY: "A ", Index: id, Work: id, Path: staged, Pair: "-"})
		must(t, os.WriteFile(pullRunsFile(gitDir, "dirty-snapshot"), pullSnapshotFormat(k.Snapshot), 0o644))
		out, _ := g.ends("told", 0, opened)
		sameNotes(t, "told", out, append(renamed,
			// The rename moved the index's entry, which is the project's commit's text under the old name; the pull's change is on disk
			// alone. Nothing staged is lost, so sameNotes allows no note of a replaced version.
			pullLacksNote([]string{ignored, staged}, "ai-dlc-pull/RUN/deliver.lacks under the git dir", pullDeliverAgain(pullPair{from: g.base, theirs: g.ships}, nil)),
		))
		g.each(t, ignored+" and "+staged, func(t *testing.T) {
			if !strings.Contains(g.git("log", "-1", "--format=%B"), "deliver-not-in-commit") {
				t.Error("the message does not tell of them")
			}
		})
		_, note, _ := strings.Cut(out, "NOTE deliver-not-in-commit ")
		note, _, _ = strings.Cut(note, "\n")
		g.typed("the note", note, []string{PullDeliverVerb, g.base, g.ships})
	})

	row("a rename, and another file at the old name that git ignores", func(t *testing.T) {
		g.git("mv", "pulled.md", "moved.md")
		put(t, g.w.Root, "pulled.md", "another file\n")
		put(t, g.w.Root, ".git/info/exclude", "pulled.md\n")
		g.records("pulled.md", "moved.md")
		out, _ := g.ends("told", 0, opened)
		sameNotes(t, "told", out, []string{
			noManifest, rerecorded("pulled.md"), rerecorded("moved.md"),
			"NOTE deliver-untracked pulled.md was taken out of git's index and is still on disk: the update commits its removal",
		})
		if got := g.git("ls-tree", "--name-only", "HEAD", "moved.md", "pulled.md"); got != "moved.md" {
			t.Errorf("of the two names the commit holds %q", got)
		}
	})

	row("a file changed before the pull and deleted since, which no step recorded", func(t *testing.T) {
		none := func(base.World, string, string) ([]string, error) { return nil, nil }
		at := filepath.Join(g.w.Root, ".git/ai-dlc-pull/pull-writes")
		text, err := os.ReadFile(at)
		must(t, err)
		r, err := pullWritesParse(text)
		must(t, err)
		r.Rows = slices.DeleteFunc(r.Rows, func(x pullWrite) bool { return x.Path == "mixed.md" })
		must(t, os.Remove(filepath.Join(g.w.Root, "mixed.md")))
		for _, step := range []string{"apply", "finish", "merge"} {
			must(t, os.WriteFile(at, pullWritesFormat(r), 0o644))
			_, out, errOut := pullProgram(g.w, g.c, func(w base.World) base.Result {
				pair, _, err := pullCommits(w, g.base, g.ships)
				must(t, err)
				run, err := pullStart(w, true)
				must(t, err)
				must(t, pullArm(run, pair, step, none))
				return base.Result{}
			})
			if !strings.Contains(out, "NOTE pull-writes-absorbed mixed.md recorded none now - by "+step) {
				t.Errorf("%s: %s%s", step, out, errOut)
			}
		}
		must(t, os.WriteFile(at, pullWritesFormat(r), 0o644))
		must(t, os.Remove(at+".rerecorded"))
		if r, out, errOut := g.deliver(); r.Values["refused"] != "deliver-dirty-overlap" || !strings.Contains(errOut, "For an unrecorded file ") {
			t.Errorf("deliver: %+v %s%s", r, out, errOut)
		} else {
			g.typed("deliver", errOut, []string{PullRecordVerb, g.base, g.ships, "--", "mixed.md"}, []string{PullDeliverVerb, g.base, g.ships}, []string{PullDeliverVerb, "--whole", "mixed.md", g.base, g.ships})
		}
		if r, out, errOut := pullProgram(g.w, g.c, func(w base.World) base.Result { return pullRecord(w, []string{g.base, g.ships}, none) }); r.Values["refused"] != "record-path-unnamed" || !strings.Contains(out, "NOTE pull-writes-moved mixed.md ") {
			t.Errorf("record: %+v %s%s", r, out, errOut)
		} else {
			g.typed("record", errOut, []string{PullRecordVerb, g.base, g.ships, "--", "mixed.md"})
		}
		g.records("mixed.md")
		if out, _ := g.ends("recorded", 0, opened); !strings.Contains(out, "pull-writes-rerecorded mixed.md ") || g.git("ls-tree", "--name-only", "HEAD", "mixed.md") != "" {
			t.Error(out)
		}
	})

	row("clean files that are gone, one of them named by the pull", func(t *testing.T) {
		made, plan := applyAgentsAt+"made.md", ledgerDir+"old-plan.md"
		put(t, g.w.Root, "kept.md", "kept\n")
		put(t, g.w.Root, plan, "plan\n")
		put(t, g.w.Root, made, "---\n"+pullAgentStart+" -->\n")
		g.git("add", "-f", "--", "kept.md", plan, made)
		g.git("commit", "-q", "-m", "own", "--", "kept.md", plan, made)
		rows := filepath.Join(g.w.Root, ".git/ai-dlc-pull/run-1-1/apply.out")
		text, err := os.ReadFile(rows)
		must(t, err)
		must(t, os.WriteFile(rows, append(text, "RESOLVED\tx\tkept.md\td\n"...), 0o644))
		for _, p := range []string{"kept.md", plan, made} {
			must(t, os.Remove(filepath.Join(g.w.Root, p)))
		}
		out, _ := g.refuses("not recorded", 1, "REFUSED deliver-pull-writes-moved rc=1")
		if strings.Count(out, "NOTE pull-writes-moved ") != 2 || !strings.Contains(out, "moved kept.md recorded none now -") || !strings.Contains(out, "moved "+plan+" recorded none now -") {
			t.Error(out)
		}
		g.records("kept.md", plan)
		if out, _ = g.ends("recorded", 0, opened); !strings.Contains(out, "rerecorded kept.md ") || !strings.Contains(out, "rerecorded "+plan+" ") || strings.Count(out, "NOTE deliver-gone ") != 1 {
			t.Error(out)
		}
	})

	row("files that no step asks about, gone", func(t *testing.T) {
		named, two, agent := classifyOut+"private/s", classifyOut+"private/two", applyAgentsAt+"my.md"
		gone := []string{agent, LedgerArchiveFile, LedgerFile, pullAnswersRel, pullBmadRel, two}
		for _, p := range gone {
			put(t, g.w.Root, p, "x\n")
		}
		g.git(append([]string{"add", "-f", "--"}, gone...)...)
		g.git(append([]string{"commit", "-q", "-m", "own", "--"}, gone...)...)
		rows := filepath.Join(g.w.Root, ".git/ai-dlc-pull/run-1-1/apply.out")
		text, err := os.ReadFile(rows)
		must(t, err)
		must(t, os.WriteFile(rows, append(text, "RESOLVED\tx\t"+named+"\td\nRESOLVED\tx\t"+two+"\td\n"...), 0o644))
		gone = append(gone, named)
		for _, p := range gone {
			must(t, os.Remove(filepath.Join(g.w.Root, p)))
		}
		g.records(agent)
		out, _ := g.ends("told", 0, opened)
		said := g.git("log", "-1", "--format=%B")
		for _, p := range gone {
			if line := "NOTE deliver-gone " + p + " is gone: the update commits its removal"; strings.Count(out, line) != 1 || !strings.Contains(said, line) || g.git("ls-tree", "--name-only", "HEAD", p) != "" {
				t.Errorf("%s: %s", p, out)
			}
		}
	})

	row("a file gone while the state is not known", func(t *testing.T) {
		put(t, g.w.Root, "kept.md", "kept\n")
		g.git("add", "--", "kept.md")
		g.git("commit", "-q", "-m", "own", "--", "kept.md")
		must(t, os.Remove(filepath.Join(g.w.Root, "kept.md")))
		schema := ".claude/schemas/pipeline-state-paths.json"
		put(t, g.w.Root, schema, "{}")
		g.records("kept.md", schema) // it names nothing itself: it cannot tell what is the operator's
		if out, _ := g.ends("told", 0, opened); strings.Count(out, "NOTE deliver-gone kept.md ") != 1 {
			t.Error(out)
		}
	})

	row("release files that git holds in another form", func(t *testing.T) {
		g.scriptless()
		g.git("config", "filter.up.clean", "tr g G")
		put(t, g.w.Root, ".git/info/attributes", "run.sh filter=up\n")
		put(t, g.w.Root, "elsewhere/b.sh", "b\n")
		put(t, g.w.Root, "elsewhere/a.sh", "a\n")
		must(t, os.Chmod(filepath.Join(g.w.Root, "elsewhere/a.sh"), 0o755))
		must(t, os.MkdirAll(filepath.Join(g.w.Root, "scripts"), 0o755))
		must(t, os.Symlink("../elsewhere", filepath.Join(g.w.Root, strings.TrimSuffix(pullScripts, "/"))))
		g.records("elsewhere/a.sh", "elsewhere/b.sh", strings.TrimSuffix(pullScripts, "/"))
		if out, _ := g.ends("quiet", 0, opened); strings.Contains(out, "deliver-not-in-commit") || strings.Contains(out, "NOTE deliver-mode") || g.git("show", "HEAD:"+pullDeliverLeft) != "G" {
			t.Error(out)
		}
	})

	row("files moved out of a directory that is now a link to where they are", func(t *testing.T) {
		link := strings.TrimSuffix(pullScripts, "/")
		must(t, os.Mkdir(filepath.Join(g.w.Root, "elsewhere"), 0o755))
		g.git("mv", pullScripts+"a.sh", pullScripts+"b.sh", "elsewhere")
		must(t, os.RemoveAll(filepath.Join(g.w.Root, link)))
		must(t, os.Symlink("../elsewhere", filepath.Join(g.w.Root, link)))
		g.git("add", "--", link)
		paths := []string{pullScripts + "a.sh", pullScripts + "b.sh", "elsewhere/a.sh", "elsewhere/b.sh", link}
		g.records(paths...)
		out, _ := g.ends("told", 0, opened)
		want := []string{noManifest}
		for _, path := range paths {
			want = append(want, rerecorded(path))
		}
		for _, path := range paths[:2] { // the link finds a file under each old name, and git holds nothing below a link
			want = append(want, "NOTE deliver-gone "+path+" is gone: the update commits its removal")
		}
		sameNotes(t, "told", out, want)
		if got := g.git("ls-tree", "-r", "--name-only", "HEAD", "scripts", "elsewhere"); got != "elsewhere/a.sh\nelsewhere/b.sh\n"+link {
			t.Errorf("the commit holds %q", got)
		}
	})

	row("the update's own version staged, and a hook that changes the file", func(t *testing.T) {
		g.git("add", "--", "pulled.md")
		g.hook("pre-commit", "echo hook >> pulled.md; git add pulled.md")
		if out, _ := g.ends("the update's own", 0, opened); strings.Contains(out, "deliver-staged-replaced") {
			t.Error(out)
		}
	})

	row("a version staged, and a hook that stops the step", func(t *testing.T) {
		put(t, g.w.Root, "pulled.md", "staged\n")
		g.git("add", "--", "pulled.md")
		put(t, g.w.Root, "pulled.md", pullText("P"))
		g.hook("pre-commit", "git add mixed.md")
		if out, _ := g.ends("stopped", 1, "REFUSED "+pullHookedWhat+" rc=1"); strings.Count(out, "NOTE deliver-staged-replaced pulled.md ") != 1 {
			t.Error(out)
		}
	})

	row("a file that the release takes away and the operator had removed", func(t *testing.T) {
		// A base that ships two files more than the release: a commit made in the project's own clone, with an index of its own.
		dist := cloneIn(g.w.Root)
		index := "GIT_INDEX_FILE=" + filepath.Join(t.TempDir(), "index")
		made := func(in string, args ...string) string {
			t.Helper()
			out := g.w.Run(base.Cmd{Dir: dist, Argv: append([]string{"git"}, args...), Env: []string{index}, Stdin: []byte(in)})
			if out.Err != nil || out.Exit != 0 {
				t.Fatalf("git %v: exit %d %v\n%s", args, out.Exit, out.Err, out.Stderr)
			}
			return strings.TrimSuffix(string(out.Stdout), "\n")
		}
		made("", "read-tree", "HEAD")
		for _, f := range []string{"gone", "stays"} {
			made("", "update-index", "--add", "--cacheinfo", "100644,"+made(f+"\n", "hash-object", "-w", "--stdin")+",core/scripts/"+f+".sh")
		}
		was := g.base
		g.base = made("", "commit-tree", "-m", "more", "-p", "HEAD", made("", "write-tree"))
		defer func() { g.base = was }()
		gone, stays := pullScripts+"gone.sh", pullScripts+"stays.sh"
		put(t, g.w.Root, gone, "gone\n")
		put(t, g.w.Root, stays, "stays\n")
		g.git("add", "--", gone, stays)
		g.git("commit", "-q", "-m", "core", "--", gone, stays)
		g.git("rm", "-q", "--", gone)
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		k, err := pullKeptRead(g.w, gitDir)
		must(t, err)
		k.Snapshot.Rows = append(k.Snapshot.Rows, pullStatusRow{XY: "D ", Index: "-", Work: "-", Path: gone, Pair: "-"})
		must(t, os.WriteFile(pullRunsFile(gitDir, "dirty-snapshot"), pullSnapshotFormat(k.Snapshot), 0o644))
		// The one that still stands holds the delivery; the answer that an earlier engine was given lets it stay.
		g.refuses("stands", 1, "REFUSED deliver-not-whole rc=1")
		p, err := ProjOpen(g.w, g.w.Root)
		must(t, err)
		digest, err := KeyDigest(DistOpen(g.w, dist), g.ships, p, stays, applyDropFamily+"\tscripts/stays.sh")
		must(t, err)
		answers := record.HistoryAnswersPath(g.w)
		put(t, "/", answers, answersEntry(answersWhen+applyAnswerHead, "- Question 1: "+digest, "Keep it"))
		defer os.Remove(answers)
		if out, _ := g.ends("told", 0, opened); strings.Count(out, "NOTE deliver-not-removed 1 file(s) ") != 1 || !strings.Contains(out, ": "+gone+" (full list: ") {
			t.Error(out)
		}
		g.git("commit", "-q", "-m", "out", "--", gone)
		if out, _ := g.ends("taken out", 0, "DECIDE pr https://example.invalid/pull/7 updated"); strings.Contains(out, "deliver-not-removed") {
			t.Error(out)
		}
	})

	row("an untangle beside the record of a release that was given up", func(t *testing.T) {
		g.git("branch", "-m", "ai-dlc-update/untangle-x")
		defer g.git("branch", "-m", pullDeliverBranch)
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/ai-dlc-pull/dirty-snapshot")))
		put(t, g.w.Root, ".git/ai-dlc-pull/pull-writes", string(pullWritesFormat(pullWrites{Theirs: g.base})))
		g.refuses("by hand", 1, "REFUSED deliver-untangle rc=1")
	})

	row("no apply of this release has begun", func(t *testing.T) {
		state := filepath.Join(g.w.Root, ".git/ai-dlc-pull")
		put(t, state, "pull-writes", string(pullWritesFormat(pullWrites{Theirs: g.base})))
		put(t, state, "pull-writes.delivered", g.base+"\n")
		if _, errOut := g.refuses("the record is of a delivered release", 1, "REFUSED deliver-not-applied rc=1"); !strings.Contains(errOut, NextStep(PullApplyVerb, g.base, g.ships)) {
			t.Error(errOut)
		}
		pullStamp(t, g.w.Root, "commit: "+g.ships)
		if _, errOut := g.refuses("the stamp names it", 1, "REFUSED deliver-not-applied rc=1"); !strings.Contains(errOut, "`git checkout HEAD -- "+StampRel+"`), then run") {
			t.Error(errOut)
		}
		g.git("checkout", "HEAD", "--", StampRel) // as printed
		must(t, os.Remove(state+"/pull-writes"))
		must(t, os.Remove(state+"/pull-writes.delivered"))
		must(t, os.Remove(state+"/run-1-1/apply.out"))
		g.refuses("only the snapshot is there", 1, "REFUSED deliver-not-applied rc=1")
	})

	row("committed, and the records are another release's", func(t *testing.T) {
		push := ""
		pullStamp(t, g.w.Root, "commit: "+g.ships)
		g.git("add", "-f", "--", StampRel)
		g.git("commit", "-q", "-m", "the update", "--", StampRel)
		state := filepath.Join(g.w.Root, ".git/ai-dlc-pull")
		put(t, state, "pull-writes", string(pullWritesFormat(pullWrites{Theirs: g.base})))
		if _, errOut := g.refuses("its branch, the other not delivered", 1, "REFUSED deliver-committed rc=1"); !strings.Contains(errOut, "`git push -u origin "+pullDeliverBranch+"`") || strings.Contains(errOut, "put the stamp back") {
			t.Error(errOut)
		} else {
			push = lineOf(t, errOut, "git push -u origin ")
			if out := (typedProject{t: t, w: g.w}).line(lineOf(t, errOut, "git log --stat")); !strings.Contains(string(out.Stdout), "the update") {
				t.Errorf("the log: %d %s%s", out.Exit, out.Stdout, out.Stderr)
			}
		}
		pullStamp(t, g.w.Root, "commit: "+g.base)
		g.refuses("the other one's branch", 1, "REFUSED deliver-pull-unfinished rc=1")
		put(t, state, "pull-writes.delivered", g.base+"\n")
		g.refuses("both committed here", 1, "REFUSED deliver-committed rc=1")
		later := strings.Repeat("ab", 20)
		pullStamp(t, g.w.Root, "commit: "+later)
		g.git("commit", "-q", "-m", "a later update", "--", StampRel)
		if _, errOut := g.refuses("a later one committed on it", 1, "REFUSED deliver-not-applied rc=1"); strings.Contains(errOut, PullApplyVerb) || !strings.Contains(errOut, later) || !strings.Contains(errOut, PullResolveVerb) {
			t.Error(errOut)
		}
		if g.pushed() != "" {
			t.Error("pushed")
		}
		if out := (typedProject{t: t, w: g.w}).line(push, typedRemote); out.Exit != 0 || !strings.HasPrefix(g.pushed(), g.head()) {
			t.Errorf("%s: %d %s", push, out.Exit, out.Stderr)
		}
	})

	row("a commit that a hook stop holds back, after another release was delivered", func(t *testing.T) {
		pullStamp(t, g.w.Root, "commit: "+g.ships)
		g.records(StampRel)
		g.hook("pre-commit", "git add mixed.md")
		g.ends("stopped", 1, "REFUSED "+pullHookedWhat+" rc=1")
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		// What a delivery of the other one leaves.
		_, gitDir, err := pullProject(g.w)
		must(t, err)
		put(t, gitDir, "ai-dlc-pull/pull-writes", string(pullWritesFormat(pullWrites{Theirs: g.base})))
		put(t, gitDir, "ai-dlc-pull/pull-writes.delivered", g.base+"\n")
		(&pullDelivery{pullRun: &pullRun{W: g.w, GitDir: gitDir}, pair: pullPair{theirs: g.base}}).delivered()
		g.refuses("still stopped", 1, "REFUSED "+pullHookedWhat+" rc=1")
	})

	row("another release is not delivered", func(t *testing.T) {
		put(t, g.w.Root, ".git/ai-dlc-pull/pull-writes", string(pullWritesFormat(pullWrites{Theirs: g.base})))
		if _, errOut := g.refuses("named", 1, "REFUSED deliver-pull-unfinished rc=1"); !strings.Contains(errOut, "the update to "+g.base+", ") {
			t.Error(errOut)
		}
	})

	row("a file of before the pull that it does not name, out of the index", func(t *testing.T) {
		g.git("rm", "-q", "--cached", "--", "mine.md")
		if _, errOut := g.refuses("not named", 1, "REFUSED deliver-pull-writes-moved rc=1"); !strings.Contains(errOut, "the update commits it as it is on disk, with what you had changed in it before the update, once") {
			t.Error(errOut)
		}
	})

	row("a commit hook takes files away and leaves files of the update out", func(t *testing.T) {
		put(t, g.w.Root, "kept.md", "kept\n")
		put(t, g.w.Root, "own.md", "own\n")
		g.git("add", "--", "kept.md", "own.md")
		g.git("commit", "-q", "-m", "own", "--", "kept.md", "own.md")
		must(t, os.Remove(filepath.Join(g.w.Root, "own.md")))
		g.records("own.md")
		g.hook("pre-commit", "git rm -q --cached kept.md added.md; rm kept.md added.md; git reset -q -- pulled.md")
		out, _ := g.ends("told", 0, opened)
		leftOut := func(p string) string {
			return "NOTE deliver-left-out " + p + ": a commit hook of this project took it out of the update's commit, or left it there as it was before"
		}
		// own.md, whose removal a step recorded, is not told of as gone.
		sameNotes(t, "told", out, []string{noManifest, rerecorded("own.md"), leftOut("kept.md"), leftOut("added.md"), leftOut("pulled.md")})
	})

	row("a commit hook leaves every file of the update out", func(t *testing.T) {
		g.hook("pre-commit", "git reset -q")
		out, _ := g.ends("told", 0, opened)
		for _, p := range []string{"added.md", "mixed.md", "pulled.md"} {
			if strings.Count(out, "NOTE deliver-left-out "+p+": ") != 1 {
				t.Error(p, out)
			}
		}
	})

	row("a commit hook leaves a file out and adds the operator's edit, and the next run commits both", func(t *testing.T) {
		g.hook("pre-commit", "git rm -q --cached added.md; git add mixed.md")
		if out, _ := g.ends("stopped", 1, "REFUSED "+pullHookedWhat+" rc=1"); strings.Count(out, "NOTE deliver-left-out added.md: ") != 1 {
			t.Error(out)
		}
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		if out, _ := g.ends("named", 0, opened, "mixed.md"); strings.Contains(out, "deliver-left-out") || g.git("ls-tree", "--name-only", "HEAD", "added.md") == "" {
			t.Error(out)
		}
	})

	row("a file of the update goes between the check and the commit", func(t *testing.T) {
		g.seam = func(c *pullDeliverCalls) {
			c.Drain = func(base.World, string, string) ([]LedgerBlock, error) {
				return nil, os.Remove(filepath.Join(g.w.Root, "pulled.md"))
			}
		}
		defer func() { g.seam = nil }()
		if out, _ := g.ends("told", 0, opened); strings.Count(out, "NOTE deliver-gone pulled.md ") != 1 {
			t.Error(out)
		}
	})

	row("a file that is taken apart, out of the index and edited since", func(t *testing.T) {
		g.git("rm", "-q", "--cached", "--", "mixed.md")
		put(t, g.w.Root, "mixed.md", pullText("OP")+"later\n")
		if _, out, errOut := g.deliver(); !strings.Contains(errOut, "mixed.md was taken out of git's index and is still on disk: the update commits only what the update changed in it once") {
			t.Errorf("%s%s", out, errOut)
		}
	})

	row("an ignored directory where a file of the pull was", func(t *testing.T) {
		put(t, g.w.Root, ".git/info/exclude", "pulled.md\n")
		g.git("rm", "-q", "-f", "--", "pulled.md")
		put(t, g.w.Root, "pulled.md/x", "x\n")
		g.records("pulled.md")
		if out, _ := g.ends("recorded", 0, opened); strings.Contains(out, "deliver-untracked") || g.git("ls-tree", "-r", "--name-only", "HEAD", "pulled.md") != "" {
			t.Error(out)
		}
	})

	row("a file of the pull recorded as gone and put back on disk", func(t *testing.T) {
		g.git("rm", "-q", "-f", "--", "pulled.md")
		g.records("pulled.md")
		put(t, g.w.Root, "pulled.md", pullText("P"))
		g.refuses("put back", 1, "REFUSED deliver-pull-writes-moved rc=1")
		g.records("pulled.md")
		g.ends("recorded again", 0, opened)
		if got := g.git("rev-parse", "HEAD:pulled.md"); got != g.blob(pullText("P")) {
			t.Errorf("the update holds %s", got)
		}
	})

	row("a hook's own files, and a pull request that fails", func(t *testing.T) {
		put(t, g.w.Root, "index.md", "0\n")
		g.git("add", "--", "index.md")
		g.git("commit", "-q", "-m", "an index", "--", "index.md")
		g.hook("pre-commit", "echo made > made.txt; echo 1 > index.md; git add made.txt index.md")
		was := g.commits()
		must(t, os.WriteFile(filepath.Join(g.gh, "fail-create"), nil, 0o644))
		g.ends("no pull request", 1, "PENDING deliver pr-failed")
		must(t, os.Remove(filepath.Join(g.gh, "fail-create")))
		hooked := g.head()
		g.ends("again", 0, opened)
		if g.head() != hooked || g.commits() == was || g.git("status", "--porcelain", "--", "made.txt", "index.md") != "" {
			t.Errorf("a second commit, or an index behind the first: %s", g.git("status", "--porcelain"))
		}
	})

	row("staged again after a rebase", func(t *testing.T) {
		put(t, g.w.Root, "tool.sh", "x\n")
		g.git("add", "--", "tool.sh")
		g.git("commit", "-q", "-m", "a tool", "--", "tool.sh")
		g.hook("pre-commit", "git add mine.md")
		g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/hooks/pre-commit")))
		hooked := g.head()
		// The same commit on one that changes tool.sh.
		put(t, g.w.Root, "tool.sh", "y\n")
		g.git("add", "--", "tool.sh")
		all := g.git("commit-tree", "-m", "both", "-p", "HEAD^", g.git("write-tree"))
		below := g.git("commit-tree", "-m", "below", "-p", hooked+"^", g.git("merge-tree", "--write-tree", "--merge-base="+hooked, hooked+"^", all))
		g.git("update-ref", "HEAD", g.git("commit-tree", "-m", "rebased", "-p", below, g.git("merge-tree", "--write-tree", "--merge-base="+hooked+"^", hooked, below)))
		x := g.git("rev-parse", hooked+":tool.sh")
		g.git("update-index", "--cacheinfo", "100644,"+x+",tool.sh")
		g.deliver("mine.md")
		if got := g.git("rev-parse", ":tool.sh"); got != x {
			t.Errorf("the staged version is lost: %s", got)
		}
	})

	row("the branch was rewritten since the pull's commit", func(t *testing.T) {
		g.hook("pre-commit", "git add mine.md")
		g.ends("added", 1, "REFUSED deliver-hook-changed rc=1")
		p, gitDir, err := pullProject(g.w)
		must(t, err)
		text, err := os.ReadFile(pullCommitAt(gitDir, g.ships))
		must(t, err)
		r, err := pullCommitParse(text)
		must(t, err)
		commit := func(tree string, parent ...string) string {
			args := []string{"commit-tree", "-m", "rewritten", tree}
			for _, c := range parent {
				args = append(args, "-p", c)
			}
			return g.git(args...)
		}
		// edited is from's tree with one file of the top directory set.
		edited := func(from, name string) string {
			out := g.w.Run(base.Cmd{Dir: g.w.Root, Argv: []string{"sh", "-c", `b=$(echo "$2" | git hash-object -w --stdin) && { git ls-tree "$1" | awk -F "\t" -v n="$2" '$2 != n'; printf '100644 blob %s\t%s\n' "$b" "$2"; } | git mktree`, "sh", from, name}})
			if out.Exit != 0 {
				t.Fatalf("%s", out.Stderr)
			}
			return strings.TrimSuffix(string(out.Stdout), "\n")
		}
		hooked := g.head()
		upstream := commit(edited(r.Head, "upstream"), r.Head)
		apart := commit(edited(r.Head, "upstream"))
		squashed := commit(hooked + "^{tree}")
		rebased := commit(edited(hooked, "upstream"), upstream)
		touched := commit(edited(r.Head, "pulled.md"), r.Head)
		both := commit(edited(hooked, "pulled.md"), touched)
		clean := commit(r.Tree, r.Head)
		later := commit(edited(hooked, "pulled.md"), clean) // the operator's own commit after a good delivery
		for _, s := range []struct{ what, head, commit, paths string }{
			{"as it was made", hooked, hooked, "mine.md"},
			{"squashed into the one below", squashed, squashed, "mine.md"},
			{"rebased", rebased, rebased, "mine.md"},
			{"rebased on one that holds a file of the pull", both, both, "mine.md"},
			{"another line without it", apart, "", ""},
			{"taken back", r.Head, "", ""},
			{"a later one of the operator's", later, clean, ""},
		} {
			g.git("update-ref", "HEAD", s.head)
			if h, err := pullHookedNow(p, r); err != nil || h.Commit != s.commit || strings.Join(h.Paths, " ") != s.paths || len(h.Others) > 0 {
				t.Errorf("%s: %+v %v", s.what, h, err)
			}
		}
	})

	row("refused before a write", func(t *testing.T) {
		pull := ".git/ai-dlc-pull/"
		for _, s := range []struct {
			what, last string
			exit       int
			set, unset func()
		}{
			{"the lookup fails", "REFUSED deliver-gh-pr-lookup rc=2", 2, func() { put(t, g.gh, "fail-list", "") }, func() { must(t, os.Remove(g.gh+"/fail-list")) }},
			{"gh prints no pull request", "REFUSED deliver-gh-pr-lookup rc=2", 2, func() { put(t, g.gh, "open", "seven\n") }, nil},
			{"two are open", "REFUSED deliver-gh-pr-multiple rc=1", 1, func() { put(t, g.gh, "open", "7\thttps://a\n8\thttps://b\n") }, func() { must(t, os.Remove(g.gh+"/open")) }},
			{"an unfinished pull", "REFUSED deliver-pull-unfinished rc=1", 1, func() { put(t, g.w.Root, ".claude/.ai-dlc-applying", "theirs: x\n") }, func() { must(t, os.Remove(g.w.Root+"/.claude/.ai-dlc-applying")) }},
			{"a damaged record of the commit", "REFUSED deliver-records rc=2", 2, func() { put(t, g.w.Root, pull+"deliver-commit."+g.ships, "junk\n") }, func() { must(t, os.Remove(g.w.Root+"/"+pull+"deliver-commit."+g.ships)) }},
			{"damaged decisions", "REFUSED decisions-read rc=2", 2, func() { put(t, g.w.Root, KeyDecisionsRel, "junk\n") }, func() { must(t, os.RemoveAll(g.w.Root+"/_bmad-output/ai-dlc-update")) }},
			{"the lock is held", "REFUSED apply-running pid=", 1, func() { put(t, g.w.Root, pull+"driver.go.lock/pid", fmt.Sprintf("%d\n", os.Getpid())) }, func() { must(t, os.RemoveAll(g.w.Root+"/"+pull+"driver.go.lock")) }},
			{"another branch", "REFUSED deliver-not-on-update-branch rc=1", 1, func() { g.git("symbolic-ref", "HEAD", "refs/heads/work") }, func() { g.git("symbolic-ref", "HEAD", "refs/heads/"+pullDeliverBranch) }},
		} {
			s.set()
			_, errOut := g.refuses(s.what, s.exit, s.last)
			if strings.Contains(s.last, "deliver-gh-pr-") {
				g.typed(s.what, errOut, []string{PullDeliverVerb, g.base, g.ships})
			}
			if errOut == "" {
				t.Errorf("%s: no reason was given", s.what)
			}
			if s.unset != nil {
				s.unset()
			}
		}
		g.ends("and then none of them", 0, opened)
	})

	row("a register of layer verdicts that cannot be read", func(t *testing.T) {
		put(t, g.w.Root, KeyRegisterRel, "junk\n")
		_, errOut := g.ends("a junk register", 0, opened)
		g.typed("a junk register", errOut, []string{PullDeliverVerb, g.base, g.ships})
	})

	row("HEAD moves before the commit", func(t *testing.T) {
		g.seam = func(c *pullDeliverCalls) {
			body := c.Body
			c.Body = func(w base.World, notes ...string) ([]byte, error) {
				g.git("update-ref", "HEAD", g.git("commit-tree", "-m", "mine", "-p", "HEAD", "HEAD^{tree}"))
				return body(w, notes...)
			}
		}
		_, errOut := g.ends("moved", 2, "REFUSED deliver-commit rc=2")
		g.typed("moved", errOut, []string{PullDeliverVerb, g.base, g.ships})
	})

	row("what cannot be told or written", func(t *testing.T) {
		fails := func(word string, exit int) {
			g.run = func(x base.Cmd) (base.Out, bool) { return base.Out{Exit: exit}, slices.Contains(x.Argv, word) }
		}
		for _, s := range []struct{ what, word, last string }{
			{"the branch", "symbolic-ref", "deliver-branch"}, {"the remote", "get-url", "deliver-remote"}, {"the changed files", "status", "deliver-status"},
		} {
			fails(s.word, 128)
			if _, errOut := g.refuses(s.what, 2, "REFUSED "+s.last+" rc=2"); errOut == "" {
				t.Errorf("%s: no reason was given", s.what)
			}
		}
		g.run = nil
		// Names that a list of paths cannot hold. A blank and another letter are names like any other.
		for _, name := range []string{"a\tb", "a\nb"} {
			put(t, g.w.Root, name, "x\n")
			_, errOut := g.refuses("an odd name", 2, "REFUSED deliver-path-name rc=2")
			g.typed("an odd name", errOut, []string{PullDeliverVerb, g.base, g.ships})
			if !strings.Contains(errOut, base.ShownName(name)) {
				t.Errorf("the name is not told: %s", errOut)
			}
			must(t, os.Remove(filepath.Join(g.w.Root, name)))
		}
		put(t, g.w.Root, "a b \u00e9", "x\n")
		g.wrote("a b \u00e9")
		g.run = nil
		put(t, g.w.Root, ".git/info/exclude", "_bmad/\n")
		put(t, g.w.Root, "_bmad/_config/manifest.yaml", "v: 1\n")
		put(t, g.w.Root, pullBmadRel, "junk\n")
		g.refuses("a damaged record of the manifest", 2, "REFUSED deliver-bmad-record rc=2")
		must(t, os.Remove(filepath.Join(g.w.Root, pullBmadRel)))

		// A file of the step's own that cannot be written: nothing is committed.
		layer, head := g.w.FS, g.head()
		put(t, g.w.Root, pullRequestsRel, pullTestEntry("01", "(typed)", "s1", "ai-dlc-update merges pre-approved"))
		for _, s := range []struct{ at, last string }{{KeyDecisionsRel, "decisions-write"}, {pullBmadRel, "deliver-bmad-record"}, {"/deliver-commit." + g.ships, "deliver-records"}} {
			g.w.FS = applyFailFS{layer, s.at}
			g.ends(s.at, 2, "REFUSED "+s.last+" rc=2")
			g.w.FS = layer
			if g.head() != head {
				t.Fatalf("%s: a commit was made", s.at)
			}
		}
		// A push that does not start is not a push the project refused.
		g.run = func(x base.Cmd) (base.Out, bool) {
			return base.Out{Err: errors.New("no such program")}, slices.Contains(x.Argv, "push")
		}
		_, errOut := g.ends("the push", 2, "REFUSED deliver-push rc=2")
		g.typed("the push", errOut, []string{PullDeliverVerb, g.base, g.ships})
		g.run = nil
		g.ends("and then", 0, opened)
		if g.git("show", "HEAD:a b \u00e9") != "x" {
			t.Error("a name with a blank and another letter is not in the commit")
		}
		delivered(t)
	})

	row("no remote, then one without a known base", func(t *testing.T) {
		url := g.git("remote", "get-url", "origin")
		g.git("remote", "remove", "origin")
		g.ends("no remote", 1, "REFUSED deliver-no-remote rc=1")
		if g.commits() != "1" || g.asked() != "" {
			t.Error("not committed, or gh was asked")
		}
		g.git("remote", "add", "origin", url)
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/logs/HEAD")))
		out, _ := g.ends("no reflog", 1, "PENDING deliver base-confirm")
		if !strings.Contains(out, "ASK base-confirm "+pullDeliverBranch+" ") || strings.Contains(g.asked(), "[create]") {
			t.Error(out)
		}
		g.creates(strings.Replace(lineOf(t, out, "gh pr create "), "<that branch>", "work", 1), "--base", "work", "--head", pullDeliverBranch, "--title", g.git("log", "-1", "--format=%s"), "--body-file", "")
		delivered(t)
	})

	row("cut from a branch the update cuts", func(t *testing.T) {
		g.git("symbolic-ref", "HEAD", "refs/heads/ai-dlc-update/self-update-1")
		g.git("update-ref", "HEAD", "work")
		g.git("checkout", "-q", "-b", "ai-dlc-update/two")
		g.refuses("a skill branch", 1, "REFUSED deliver-cut-from-skill-branch rc=1")
	})

	row("no snapshot", func(t *testing.T) {
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/ai-dlc-pull/dirty-snapshot")))
		must(t, os.Remove(filepath.Join(g.w.Root, ".git/ai-dlc-pull/pull-writes")))
		g.git("symbolic-ref", "HEAD", "refs/heads/work")
		g.git("checkout", "-q", "-b", "ai-dlc-update/untangle-1")
		_, errOut := g.refuses("an untangle", 1, "REFUSED deliver-untangle rc=1")
		for _, part := range []string{"this is an untangle branch", "Nothing was written.", "step 8 of .claude/skills/ai-dlc-update/untangle.md"} {
			if !strings.Contains(errOut, part) {
				t.Errorf("no %q in %q", part, errOut)
			}
		}
		for _, part := range []string{"git ", "gh ", PullCutFromVerb} { // the recipe is the skill's to state
			if strings.Contains(errOut, part) {
				t.Errorf("%q in %q", part, errOut)
			}
		}
		if r, out, said := pullProgram(g.w, g.c, func(w base.World) base.Result { return PullCutFrom(w, []string{"ai-dlc-update/untangle-1"}) }); r.Exit != 0 || out != "work\n" {
			t.Errorf("the branch of the pull request: %d %q %s", r.Exit, out, said)
		}
		g.git("branch", "-M", pullDeliverBranch)
		pullStamp(t, g.w.Root, "commit: "+g.base)
		g.refuses("an ordinary update branch", 1, "REFUSED deliver-unrecorded rc=1")
	})

	row("the step's own files", func(t *testing.T) {
		put(t, g.w.Root, "_bmad/_config/manifest.yaml", "v: 1\n")
		put(t, g.w.Root, ".git/info/exclude", "_bmad/\n")
		answer := base.Result{Exit: 1, Findings: []base.Finding{{Rule: "R", Path: "p", Line: 1, Text: "gone"}}}
		g.seam = func(c *pullDeliverCalls) {
			c.Bmad = func(base.World, []string) base.Result { return answer }
			c.Drain = func(base.World, string, string) ([]LedgerBlock, error) { return nil, errors.New("not today") }
		}
		put(t, g.w.Root, pullRequestsRel, pullTestEntry("01", "(typed)", "s1", "ai-dlc-update merges pre-approved"))
		out, errOut := g.ends("the first check", 0, opened)
		if !strings.Contains(out, "NOTE bmad-probe no-baseline rc=1\nREFUSED push-drain rc=2\n") || !strings.Contains(errOut, "gone") {
			t.Errorf("%s%s", out, errOut)
		}
		g.typed("the first check", errOut, []string{PullDeliverVerb, g.base, g.ships})
		if !strings.HasPrefix(g.git("show", "HEAD:"+pullBmadRel), "ai-dlc-bmad-manifest 1 ") {
			t.Error("the manifest that was checked is not in the commit")
		}
		if rows := g.git("show", "HEAD:"+KeyDecisionsRel); strings.Count(rows, pullApproved+"\t-\t-\tscript\tstanding\t") != 1 {
			t.Errorf("the operator's approval in the commit: %q", rows)
		}
		put(t, g.w.Root, "_bmad/_config/manifest.yaml", "v: 2\n")
		_, errOut = g.ends("a changed manifest", 1, "REFUSED deliver-bmad-invocations rc=1")
		g.typed("a changed manifest", errOut, []string{PullDeliverVerb, g.base, g.ships})
		answer = base.Result{Exit: 2}
		g.ends("a check that could not run", 0, "DECIDE pr https://example.invalid/pull/7 updated")
		if n := g.commits(); n != "1" {
			t.Errorf("%s commits", n)
		}
	})
}
