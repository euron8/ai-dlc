package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// selfupPushWorld is a project at release 1.1.0 and a release 1.2.0 that changes the tool file and the pre-push
// file, and in the Go tree changes, drops, adds and re-modes a file. The project has a bare remote, origin.
type selfupPushWorld struct {
	*selfupWorld
	bare string
	old  string // the branch the project is on
}

const selfupHookText = "#!/bin/sh\nprintf '%s|%s|' \"$1\" \"$2\" >.git/hook.seen\ncat >>.git/hook.seen\necho judged\n"

// selfupPushHeld is what the world knows of itself beside its files, as it was made.
var selfupPushHeld struct {
	selfupHeld
	old                  string
	record, said, listed string // the gate's OK of it: the record's path and text, the paths in it left out, and the list of artifacts
}

// selfupPathsLine is the one line of a gate record that names the project's place and the releases'.
func selfupPathsLine(project, releases string) string {
	return "\n# consumer: " + project + "   dist: " + releases + "\n"
}

// selfupPushMade is the world, made once in this process: the project, the releases in the place "releases" and the remote in "origin.git".
var selfupPushMade = basetest.Prepare(func(m *basetest.Making) error {
	releases := m.World
	releases.Root = m.Place("releases")
	t := preparing{}
	mine, dist := selfupRepoOver(t, m.World, m.Control), selfupRepoOver(t, releases, m.Control)
	mine.git("init", "-q", "-b", "main", releases.Root)
	x := selfupPushWorldBuild(selfupWorldFill(mine, dist), m.Place("origin.git"))
	h := &selfupPushHeld
	h.v, h.old, h.head, h.on, h.release, h.line = slices.Clone(x.v), x.old, x.head, x.on, x.dist.head, x.dist.on
	// The gate's OK is kept beside the world and taken out of it again: a test asks for it with ready or passed, and most ask a changed world.
	h.record = x.ready()
	said, line := x.read(h.record), selfupPathsLine(x.w.Root, x.dist.w.Root)
	h.said, h.listed = strings.Replace(said, line, selfupPathsLine("", ""), 1), x.read(selfupArtifactsFile(".git"))
	if made := filepath.Dir(x.w.Root); h.said == said || strings.Contains(h.said+h.listed, made) {
		return fmt.Errorf("the gate's files name their place elsewhere than in one line:\n%s\n%s", said, h.listed)
	}
	return errors.Join(os.RemoveAll(filepath.Join(x.w.Root, filepath.Dir(selfupReports))), os.RemoveAll(filepath.Join(x.w.Root, selfupArtifactsDir(".git"))))
}, basetest.Installed())

// preparing stands for the test in a preparation, which has none: what would fail the test ends the preparation with those words.
type preparing struct{ testing.TB }

func (preparing) Helper()                         {}
func (preparing) Fatal(said ...any)               { panic(fmt.Sprint(said...)) }
func (preparing) Fatalf(form string, said ...any) { panic(fmt.Sprintf(form, said...)) }

// selfupPushWorldMake is a copy of the world for one test.
func selfupPushWorldMake(t *testing.T) *selfupPushWorld {
	t.Helper()
	w, c, places := selfupPushMade.CopyToChange(t, basetest.OtherChange("many tests begin from this world, and most go on to change it with git, each in its own way"))
	h := &selfupPushHeld
	return &selfupPushWorld{selfupWorld: selfupWorldOver(t, w, c, places, &h.selfupHeld), old: h.old, bare: places["origin.git"]}
}

func selfupPushWorldBuild(first *selfupWorld, bare string) *selfupPushWorld {
	x := &selfupPushWorld{selfupWorld: first, bare: bare}
	was := goTree("a/gone.go", "package a // gone\n", "a/tool", "run me\n")
	from := x.goRelease("1.1.0", was)
	x.dist.goLay(incomingGo, goTree("a/f.go", "package a // new\n", "b/new.go", "package b\n", "a/tool", "run me\n"))
	must(x.t, os.Chmod(filepath.Join(x.dist.w.Root, incomingGo, "a/tool"), 0o755))
	x.release("1.2.0", map[string]string{selfupTool: "1.2.0\n", selfupHookFile: selfupHookText + "# 1.2.0\n"})
	x.v = x.v[1:]
	x.goLay(x.place(incomingGo), was)
	x.put(x.place(selfupTool), "1.1.0\n")
	x.put(StampRel, "version: 1.1.0\ncommit: "+from+"\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n")
	x.put("mine/work", "one\n")
	x.git("add", "-A")
	x.git("commit", "-q", "-m", "at 1.1.0")
	x.head, x.old = x.git("rev-parse", "HEAD"), x.git("symbolic-ref", "--short", "HEAD")
	x.git("init", "-q", "--bare", x.bare)
	x.git("remote", "add", "origin", x.bare)
	x.hook(selfupHookText)
	return x
}

// hook makes the file git runs before a push.
func (x *selfupPushWorld) hook(text string) {
	x.t.Helper()
	x.put(".git/hooks/pre-push", text)
	if err := os.Chmod(filepath.Join(x.w.Root, ".git/hooks/pre-push"), 0o755); err != nil {
		x.t.Fatal(err)
	}
}

// save keeps the project and its remote as they are now; the function it answers puts both back.
func (x *selfupPushWorld) save() (again func()) {
	head := x.head
	kept := x.keep(x.w.Root, x.bare)
	return func() {
		kept()
		x.head = head
	}
}

// push answers the call and what it printed.
func (x *selfupPushWorld) push() (base.Result, string) {
	before := len(x.c.Stdout())
	r := selfupPushWith(x.w, x.ask, []string{x.v[0], x.v[1], x.w.Root, "origin"})
	return r, x.c.Stdout()[before:]
}

// ready takes the gate's OK, which every push rests on.
func (x *selfupPushWorld) ready() string {
	x.t.Helper()
	a := x.gate()
	if a.Outcome != SelfupOK {
		x.t.Fatalf("the gate: %s\n%s", a.Outcome, selfupShown(a))
	}
	return a.Record
}

// passed is ready for a world nothing has changed since it was made: it lays down the files in which the gate said OK of that world, with this
// copy's paths, and asks no gate.
func (x *selfupPushWorld) passed() string {
	x.t.Helper()
	h := &selfupPushHeld
	x.put(h.record, strings.Replace(h.said, selfupPathsLine("", ""), selfupPathsLine(x.w.Root, x.dist.w.Root), 1))
	x.put(selfupArtifactsFile(".git"), h.listed)
	return h.record
}

// asBefore: the project is on its old branch, whole, and only its reports are new.
func (x *selfupPushWorld) asBefore(name string) {
	x.t.Helper()
	seen := map[string]bool{}
	for _, l := range strings.Split(x.git("status", "--porcelain=v2", "--branch", "-uall"), "\n") {
		seen[l] = true
		if !strings.HasPrefix(l, "# branch.") && !strings.HasPrefix(l, "? "+selfupReports+"/") {
			x.t.Errorf("%s: %s", name, l)
		}
	}
	if !seen["# branch.oid "+x.head] || !seen["# branch.head "+x.old] {
		x.t.Errorf("%s: the project is not on %s at %s", name, x.old, x.head)
	}
	// No git command here packs refs, so a branch is a file.
	if left, _ := filepath.Glob(filepath.Join(x.w.Root, ".git/refs/heads", selfupBranchHead+"*")); len(left) > 0 {
		x.t.Errorf("%s: a branch is left: %s", name, left)
	}
	if _, err := os.Stat(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupNoteName)); err == nil {
		x.t.Errorf("%s: a note is left", name)
	}
	if _, err := os.Stat(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupIndexName)); err == nil {
		x.t.Errorf("%s: an index is left", name)
	}
}

func (x *selfupPushWorld) remote() string {
	x.t.Helper()
	return x.git("--git-dir", x.bare, "for-each-ref", "--format=%(objectname) %(refname)")
}

func TestSelfupPushLands(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.git("config", "push.followTags", "true")
	x.git("config", "push.recurseSubmodules", "only") // git alone would answer 0 and push nothing
	x.git("config", "hook.off.event", "pre-push")
	x.git("config", "hook.off.enabled", "false")
	x.git("update-index", "--really-refresh")
	x.git("update-index", "--assume-unchanged", x.place(selfupTool)) // hidden, and as committed
	x.hook(strings.TrimPrefix(selfupHookText, "#!/bin/sh\n"))
	x.put(".git/ai-dlc-pull/"+selfupIndexName+".lock", "") // left by a git that was killed
	x.git("tag", "-a", "-m", "t", "mine")
	record := x.ready()
	x.put("mine/work", "two\n")
	x.git("add", "mine/work")
	x.put("mine/work", "three\n")
	x.put("mine/new", "n\n")
	r, out := x.push()
	if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\nbranch: "+selfupBranchHead+"1.2.0-") || !strings.Contains(out, "\npre-commit: not run") {
		t.Fatalf("%+v\n%s\n%s", r, out, x.c.Stderr())
	}
	branch, sha := r.Values["branch"], r.Values["sha"]
	if x.git("symbolic-ref", "--short", "HEAD") != branch || x.git("rev-parse", "HEAD") != sha || x.git("rev-parse", "HEAD^") != x.head {
		t.Error("the project is not on the commit that was pushed")
	}
	if got := x.remote(); got != sha+" refs/heads/"+branch {
		t.Errorf("the remote holds %q", got)
	}
	place := x.place(incomingGo)
	if x.git("rev-parse", sha+":"+place) != x.dist.git("rev-parse", x.v[1]+":"+incomingGo) {
		t.Error("the Go tree in the commit is not the release's")
	}
	if x.read(place+"/a/gone.go") == "package a // gone\n" || x.read(place+"/b/new.go") != "package b\n" || x.read(x.place(selfupTool)) != "1.2.0\n" {
		t.Error("the project's files are not the release's")
	}
	if got := x.git("diff-tree", "-r", "--no-commit-id", "--no-renames", "--name-only", sha); strings.Contains(got, "mine/") || !strings.Contains(got, record) {
		t.Errorf("the commit holds\n%s", got)
	}
	want := "version: 1.1.0\ncommit: " + x.v[0] + "\nskill_version: 1.2.0\nskill_commit: " + x.v[1] + "\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n"
	if got := x.read(StampRel); got != want {
		t.Errorf("the stamp:\n%s", got)
	}
	if got := x.git("show", ":mine/work"); got != "two" || x.read("mine/work") != "three\n" || x.read("mine/new") != "n\n" {
		t.Error("work beside the self-update was touched")
	}
	zero := strings.Repeat("0", len(sha))
	if got := x.read(".git/hook.seen"); got != "origin|"+x.bare+"|refs/heads/"+branch+" "+sha+" refs/heads/"+branch+" "+zero+"\n" {
		t.Errorf("the pre-push file was given %q", got)
	}
	if !strings.Contains(x.c.Stderr(), "judged\n") || strings.Contains(out, "judged") {
		t.Error("the pre-push file's output is not on stderr alone")
	}
	if got := x.git("rev-parse", "--abbrev-ref", branch+"@{upstream}"); got != "origin/"+branch {
		t.Errorf("upstream %s", got)
	}
	// Again after it landed: the gate has nothing to stop, and the push nothing to do.
	if a := x.gate(); a.Outcome != SelfupOK {
		t.Errorf("the gate after: %s\n%s", a.Outcome, selfupShown(a))
	}
	if r, out := x.push(); r.Exit != 0 || out != "NOTHING\nbranch: "+branch+"\n" || x.git("rev-parse", "HEAD") != sha {
		t.Errorf("again: %+v\n%s", r, out)
	}
}

// Whatever stops it, the project is as it was and the remote has nothing.
func TestSelfupPushStops(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	again := x.save()
	for name, k := range map[string]struct {
		spoil func(*selfupPushWorld)
		first string
		exit  int
		also  string // in stdout
	}{
		"the pre-push file refuses": {func(x *selfupPushWorld) {
			x.hook("#!/bin/sh\nprintf '── lint\\n   FAIL x\\n'\nexit 7\n")
		}, "HOOK-REFUSED 7 lint\n", 1, "\npush-record: "},
		"no remote there": {func(x *selfupPushWorld) { os.RemoveAll(x.bare) }, "TRANSPORT 128\n", 2, "\ngate-record: "},
		"the remote refuses": {func(x *selfupPushWorld) {
			hook := filepath.Join(x.bare, "hooks/pre-receive")
			os.MkdirAll(filepath.Dir(hook), 0o755)
			if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
				x.t.Fatal(err)
			}
		}, "TRANSPORT 1\n", 2, ""},
		"no gate record": {func(x *selfupPushWorld) { os.RemoveAll(filepath.Join(x.w.Root, selfupReports)) }, "GATE-RECORD-REFUSED NO-RECORD ", 1, "\npush-record: "},
		"a later DEFER": {func(x *selfupPushWorld) {
			x.safe[x.v[1]] = IncomingVerdict{Outcome: IncomingRunFailed}
			x.gate()
			delete(x.safe, x.v[1])
		}, "GATE-RECORD-REFUSED NOT-OK ", 1, "DEFER"},
		"an input moved": {func(x *selfupPushWorld) {
			x.put(x.place(selfupGateFile), selfupAnchorText("a")+"mine\n")
			x.git("commit", "-qam", "mine")
			x.head = x.git("rev-parse", "HEAD")
		}, "GATE-RECORD-REFUSED INPUT-MOVED ", 1, ""},
		"written before the gate": {func(x *selfupPushWorld) {
			os.RemoveAll(filepath.Join(x.w.Root, selfupReports))
			x.put(x.place(selfupHookFile), selfupHookText+"# 1.2.0\n")
			x.ready()
			x.git("commit", "-qam", "by hand")
			x.head = x.git("rev-parse", "HEAD")
		}, "GATE-RECORD-REFUSED PRE-WRITTEN ", 1, ""},
		"a record that cannot be read": {func(x *selfupPushWorld) {
			x.put(selfupReports+"/self-update-gate-99999999T000000Z.md", "# base-sha: "+x.v[0]+"\n")
		}, selfupRowUndecided + "\tgate record\t", 2, "99999999"},
		"the Go tree edited since": {func(x *selfupPushWorld) { x.safe[x.v[1]] = IncomingVerdict{Outcome: IncomingEdited} }, selfupRowDefer + "\t", 1, ""},
		"the classifier": {func(x *selfupPushWorld) {
			x.ask.buckets = func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFile] { return ClassifyAnswer[ClassifyFile]{} }
		}, selfupRowUndecided + "\t", 2, ""},
		"a signing setting that is no answer": {func(x *selfupPushWorld) {
			x.git("config", "commit.gpgSign", "perhaps")
		}, selfupRowUndecided + "\t", 2, ""},
		"an apply that began since": {func(x *selfupPushWorld) {
			x.put(".git/info/exclude", KeyApplyingRel+"\n")
			x.put(KeyApplyingRel, "")
		}, "GATE-RECORD-REFUSED INPUT-MOVED " + KeyApplyingRel, 1, ""},
		"an edit committed meanwhile": {func(x *selfupPushWorld) {
			safe := x.ask.safe
			x.ask.safe = func(w base.World, d *Dist, p Proj, s Stamp, theirs string) (IncomingVerdict, error) {
				x.put(x.place(selfupTool), "mine\n")
				x.git("commit", "-qam", "mine")
				x.head = x.git("rev-parse", "HEAD")
				return safe(w, d, p, s, theirs)
			}
		}, selfupRowUndecided + "\t", 2, "somebody worked in it"},
		"a merge in progress": {func(x *selfupPushWorld) { x.put(".git/MERGE_HEAD", x.head+"\n") }, selfupRowUndecided + "\t", 2, "a merge is in progress"},
		"a file git does not look at": {func(x *selfupPushWorld) {
			x.git("update-index", "--assume-unchanged", x.place(selfupTool))
			x.put(x.place(selfupTool), "1.2.0\n") // the release's content, which no commit holds
			x.gate()
		}, selfupRowUndecided + "\t", 2, "told not to look at"},
		"a hook in git's settings refuses": {func(x *selfupPushWorld) {
			x.git("config", "hook.mine.event", "pre-push")
			x.git("config", "hook.mine.command", "cat; exit 9; :")
		}, "HOOK-REFUSED ", 1, ""},
		"an apply that begins during the builds": {func(x *selfupPushWorld) {
			x.put(".git/info/exclude", KeyApplyingRel+"\n")
			x.ask.safe = func(base.World, *Dist, Proj, Stamp, string) (IncomingVerdict, error) {
				x.put(KeyApplyingRel, "")
				return IncomingVerdict{Outcome: IncomingOK}, nil
			}
		}, selfupRowUndecided + "\t", 2, "an apply began"},
		"the url changed by the pre-push file": {func(x *selfupPushWorld) {
			x.hook("#!/bin/sh\ngit remote set-url origin elsewhere\n")
		}, selfupRowUndecided + "\torigin\t", 2, ""},
	} {
		again()
		errs := len(x.c.Stderr())
		k.spoil(x)
		r, out := x.push()
		if r.Exit != k.exit || !strings.HasPrefix(out, k.first) || !strings.Contains(out, k.also) {
			t.Errorf("%s: exit %d\n%s\n%s", name, r.Exit, out, x.c.Stderr()[errs:])
		}
		if k.also == "somebody worked in it" || k.also == "an apply began" {
			for _, fault := range (typedProject{t: t, w: x.w}).typed(out, []string{SelfupGateVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root}) {
				t.Errorf("%s: %s", name, fault)
			}
		}
		x.asBefore(name)
		if _, err := os.Stat(x.bare); err == nil && x.remote() != "" {
			t.Errorf("%s: the remote got something", name)
		}
	}
}

func TestSelfupPushRefusesTwoUrls(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.git("remote", "set-url", "--add", "origin", "elsewhere")
	if r, out := x.push(); r.Exit != 2 || out != "" || !strings.Contains(x.c.Stderr(), "2 push urls") {
		t.Errorf("%+v %q\n%s", r, out, x.c.Stderr())
	}
	x.asBefore("two urls")
	// The url a push goes to is not the one a fetch comes from.
	other := filepath.Join(t.TempDir(), "other.git")
	x.git("remote", "set-url", "--delete", "origin", "elsewhere")
	basetest.EmptyBareAtToChange(t, x.w, other, basetest.OnlyThisTest)
	x.git("remote", "set-url", "--push", "origin", other)
	x.git("remote", "set-url", "origin", x.bare+".is.not.there")
	r, out := x.push()
	if r.Exit != 0 || x.remote() != "" || x.git("--git-dir", other, "for-each-ref", "--format=%(objectname)") != r.Values["sha"] || !strings.Contains(x.read(".git/hook.seen"), "|"+other+"|") {
		t.Errorf("%+v\n%s", r, out)
	}
}

func TestSelfupPushWithoutARemote(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.git("remote", "remove", "origin")
	r, out := x.push()
	if r.Exit != 0 || !strings.HasPrefix(out, "NO-REMOTE\nbranch: ") || x.git("rev-parse", "HEAD") != r.Values["sha"] {
		t.Errorf("%+v\n%s", r, out)
	}
}

func TestSelfupPushUncommitted(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.put(".gitignore", "*.ign\n")
	x.git("add", "-A")
	x.git("commit", "-qm", "ignore")
	x.head = x.git("rev-parse", "HEAD")
	x.ready()
	for name, k := range map[string]struct{ path, body string }{
		"the stamp":      {StampRel, x.read(StampRel) + "\n"},
		"the Go tree":    {x.place(incomingGo) + "/a/f.go", "mine\n"},
		"an ignored one": {x.place(incomingGo) + "/a/x.ign", "mine\n"},
	} {
		x.put(k.path, k.body)
		r, out := x.push()
		if r.Exit != 1 || !strings.HasPrefix(out, "PATH-UNCOMMITTED 1\n") || !strings.Contains(out, "\npath: "+k.path+"\n") || x.read(k.path) != k.body {
			t.Errorf("%s: %+v\n%s", name, r, out)
		}
		x.git("checkout", "-q", "--", ".")
		os.Remove(filepath.Join(x.w.Root, x.place(incomingGo), "a/x.ign"))
		x.asBefore(name)
	}
}

func TestSelfupPushHookMovesTheBranch(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.hook("#!/bin/sh\ngit commit -q --allow-empty -m more\n")
	r, out := x.push()
	if r.Exit != 1 || !strings.HasPrefix(out, "BRANCH-MOVED\nbranch: "+selfupBranchHead) || strings.Contains(out, "\nsha: ") || x.remote() != "" {
		t.Errorf("%+v\n%s", r, out)
	}
	if x.git("symbolic-ref", "--short", "HEAD") != r.Values["branch"] {
		t.Error("the project was moved off the branch")
	}
}

// selfupReads are the git commands that change nothing: a kill after one leaves what the kill before it left.
// Nor do the ones that only add objects: nothing looks for an object no name leads to.
const selfupReads = " hash-object unpack-objects read-tree write-tree commit-tree rev-parse symbolic-ref cat-file ls-tree for-each-ref config status --literal-pathspecs remote diff-tree diff-index rev-list ls-remote hook "

// A kill after any call that changes something leaves what a second call finishes, or puts right. One push is made, and
// the project and its remote are kept as they were after each such call: that is what a kill there leaves.
func TestSelfupPushAfterAKill(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	type death struct {
		after string
		moved bool // the project was on the self-update by then
		again func()
	}
	var deaths []death
	count := func(what string) {
		if strings.HasPrefix(what, selfupIndexName) {
			return // the scratch index, which the next call drops unread
		}
		moved := strings.HasPrefix(x.read(".git/HEAD"), "ref: refs/heads/"+selfupBranchHead)
		deaths = append(deaths, death{what, moved, x.save()})
	}
	whole := x.w
	x.w.Run = func(c base.Cmd) base.Out {
		if filepath.Base(c.Argv[0]) == "pre-push" && c.Group != base.GroupShared {
			t.Errorf("the pre-push file shares its group's signals as %d", c.Group)
		}
		out := whole.Run(c)
		if c.Dir == x.w.Root && (c.Argv[0] != "git" || !strings.Contains(selfupReads, " "+c.Argv[1]+" ")) {
			count(filepath.Base(c.Argv[0]) + " " + c.Argv[1])
		}
		return out
	}
	before := x.save()
	x.w.FS = selfupCountFS{whole.FS, count}
	first, _ := x.push()
	landing := len(deaths)
	// A push that is refused goes back: its first steps are the same, up to the pre-push file.
	before()
	x.hook("#!/bin/sh\nexit 1\n")
	refused, _ := x.push()
	x.w = whole
	if first.Exit != 0 || landing < 9 || refused.Exit != 1 || len(deaths) < 2*landing-2 {
		t.Fatalf("nobody killed these: %d steps, %+v; %d steps, %+v", landing, first, len(deaths)-landing, refused)
	}
	for i, d := range deaths[landing:] {
		if strings.HasPrefix(d.after, "pre-push") {
			deaths = append(deaths[:landing], deaths[landing+i:]...)
			break
		}
	}
	asked := false
	for _, d := range deaths {
		for _, gate := range []bool{false, true} {
			if gate && (!d.moved || asked) {
				continue
			}
			asked = asked || gate
			d.again()
			x.hook(selfupHookText)
			os.RemoveAll(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName))
			if gate {
				if a := x.gate(); a.Outcome == SelfupDefer {
					t.Errorf("killed after %s: the gate said\n%s", d.after, selfupShown(a))
				}
			}
			r, out := x.push()
			if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") && !strings.HasPrefix(out, "NOTHING\n") {
				t.Errorf("killed after %s: %+v\n%s\n%s", d.after, r, out, x.c.Stderr())
				continue
			}
			if got := x.remote(); strings.Count(got, "\n") != 0 || !strings.HasPrefix(got, x.git("rev-parse", "HEAD")+" ") {
				t.Errorf("killed after %s: the remote holds %q", d.after, got)
			}
			if b := x.git("for-each-ref", "--format=%(refname)", "refs/heads/"+selfupBranchHead+"*"); strings.Count(b, "\n") != 0 {
				t.Errorf("killed after %s: branches left:\n%s", d.after, b)
			}
			if got := x.git("status", "--porcelain", "--untracked-files=no"); got != "" {
				t.Errorf("killed after %s: %s", d.after, got)
			}
		}
	}
}

// selfupCountFS tells of each call that changes a file.
type selfupCountFS struct {
	base.FS
	count func(string)
}

func (f selfupCountFS) WriteFile(p string, b []byte, mode uint32) error {
	err := f.FS.WriteFile(p, b, mode)
	f.count(filepath.Base(p))
	return err
}

func (f selfupCountFS) Remove(p string) error {
	err := f.FS.Remove(p)
	f.count(filepath.Base(p))
	return err
}

// A branch of the note's name that holds something else is never pushed.
func TestSelfupPushResumesOnlyItsOwn(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.hook("#!/bin/sh\ncp .git/ai-dlc-pull/" + selfupNoteName + " .git/kept\n")
	r, _ := x.push()
	again := x.save() // pushed, and its note kept
	for name, change := range map[string]func(*selfupPushWorld){
		"a file taken out": func(x *selfupPushWorld) { x.git("rm", "-q", "mine/work") },
		"a file more":      func(x *selfupPushWorld) { x.put("mine/more", "m"); x.git("add", "-A") },
		"a Go file": func(x *selfupPushWorld) {
			x.put(x.place(incomingGo)+"/b/new.go", "package b // x\n")
			x.git("add", "-A")
		},
	} {
		again()
		change(x)
		x.git("commit", "-q", "--amend", "--no-edit")
		note := strings.Replace(x.read(".git/kept"), r.Values["sha"], x.git("rev-parse", "HEAD"), 1)
		x.put(".git/ai-dlc-pull/"+selfupNoteName, note)
		before := x.remote()
		if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, selfupRowDefer+"\t"+selfupBranchHead) || x.remote() != before {
			t.Errorf("%s: %+v\n%s", name, r, out)
		}
	}
}

func TestSelfupPushOneAtATime(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	unlock, err := x.w.Lock(base.LockSpec{Dir: filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName)})
	if err != nil {
		t.Fatal(err)
	}
	if r, out := x.push(); r.Exit != 2 || out != "" {
		t.Errorf("%+v %q", r, out)
	}
	unlock()
	x.asBefore("the lock is held")
}

// What is the release's on the disk alone would be missing from a commit made over the project's last one.
func TestSelfupPushAtTheirsButUncommitted(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	again := x.save()
	theirs := goTree("a/f.go", "package a // new\n", "b/new.go", "package b\n", "a/tool", "run me\n")
	layGo := func() {
		x.goLay(x.place(incomingGo), theirs)
		if err := os.Chmod(filepath.Join(x.w.Root, x.place(incomingGo), "a/tool"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, lay := range map[string]func(){
		"the Go tree":   layGo,
		"the tool file": func() { x.put(x.place(selfupTool), "1.2.0\n") },
		"everything": func() {
			layGo()
			x.put(x.place(selfupTool), "1.2.0\n")
			x.put(x.place(selfupHookFile), selfupHookText+"# 1.2.0\n")
		},
	} {
		again()
		lay()
		x.ready()
		if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "PATH-UNCOMMITTED ") || x.git("rev-parse", "HEAD") != x.head || x.remote() != "" {
			t.Errorf("%s: %+v\n%s", name, r, out)
		}
	}
}

// A hook that refuses and has edited a file of the self-update keeps git from going back: the answer says where the
// project is, and nothing is lost.
func TestSelfupPushHookEditsAndRefuses(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.hook("#!/bin/sh\necho edited >>" + x.place(selfupTool) + "\nexit 3\n")
	r, out := x.push()
	on := x.git("symbolic-ref", "--short", "HEAD")
	if r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 3 ") || !strings.HasPrefix(on, selfupBranchHead) || !strings.Contains(out, "\nbranch: "+on+"\n") {
		t.Fatalf("on %s: %+v\n%s", on, r, out)
	}
	if r, out = x.push(); !strings.HasPrefix(out, "PATH-UNCOMMITTED 1\nbranch: "+on+"\n") {
		t.Errorf("again: %+v\n%s", r, out)
	}
	x.git("checkout", "-q", "--", x.place(selfupTool))
	x.hook(selfupHookText)
	if r, out = x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\nbranch: "+on+"\n") {
		t.Errorf("after the file was put back: %+v\n%s", r, out)
	}
}

func TestSelfupPushOnAnotherSelfUpdate(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.git("checkout", "-q", "-b", selfupBranchHead+"1.1.5-x")
	x.ready()
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, selfupRowDefer+"\t"+selfupBranchHead+"1.1.5-x\t") {
		t.Errorf("%+v\n%s", r, out)
	}
}

func TestSelfupPushRecordOfAnotherRange(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	record := x.passed()
	text := x.read(record)
	x.put(record, strings.ReplaceAll(text, "# theirs-sha: "+x.v[1], "# theirs-sha: "+x.v[0]))
	// A record of another range is no record, and the push prints the gate's command whole.
	r, out := x.push()
	line, _, _ := strings.Cut(out, "\n")
	if r.Exit != 1 {
		t.Fatalf("%+v\n%s", r, out)
	}
	p := typedProject{t: t, w: x.w}
	if faults := p.typed(line, []string{SelfupGateVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root}); len(faults) > 0 {
		t.Fatal(faults, out)
	}
	if !strings.HasPrefix(out, "GATE-RECORD-REFUSED NO-RECORD ") || !strings.Contains(out, "run `scripts/ai-dlc/go/ai-dlc-update self-update gate --dist ") {
		t.Errorf("another range: %+v\n%s", r, out)
	}
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "# input: "+x.place(selfupTool)+"\t") {
			kept = append(kept, l)
		}
	}
	x.put(record, strings.Join(kept, "\n"))
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "GATE-RECORD-REFUSED INPUT-MISSING ") || !strings.Contains(out, "\ngate-record: "+record+"\n") {
		t.Errorf("an input left out: %+v\n%s", r, out)
	}
	x.asBefore("records")
}

// A branch that cannot be read is said, never passed over: no line at all means the old branch.
func TestSelfupPushBranchUnread(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.hook("#!/bin/sh\nrm .git/HEAD\nexit 1\n")
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 1 <no output>\nbranch: unread\n") {
		t.Errorf("%+v\n%s", r, out)
	}
	// The record is not listed for a project whose git directory the hook broke, and that is said.
	if said := x.c.Stderr(); !strings.Contains(said, "the push record could not be kept: "+x.w.Root+" has no git directory") {
		t.Errorf("the push said %q", said)
	}
}

// How the pre-push file may behave without refusing, and what it is fed.
func TestSelfupPushHookShapes(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed() // the gate reads neither the pre-push file git runs nor git's settings of one
	again := x.save()
	at := filepath.Join(x.w.Root, ".git/hooks/pre-push")
	run, toEnd := x.w.Run, 0
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == at { // what a child prints after the file has ended is heard only by a call like this
			if toEnd++; !c.ToOutputEnd {
				t.Errorf("%q is not read to its output's end", c.Argv)
			}
		}
		return run(c)
	}
	for name, k := range map[string]struct {
		lay         func()
		first, says string
	}{
		"none":           {func() { os.Remove(at) }, "PUSHED\n", "git runs no pre-push file here"},
		"not executable": {func() { os.Chmod(at, 0o644) }, "PUSHED\n", "git runs no pre-push file here"},
		"late":           {func() { x.hook("#!/bin/sh\necho late >&2\nexit 5\n") }, "HOOK-REFUSED 5 ", "late\n"},
		"a child left": {func() {
			x.hook("#!/bin/sh\n(while kill -0 $$ 2>/dev/null; do sleep 0.05; done; echo from the child) &\necho mine\n")
		}, "PUSHED\n", "from the child\n"},
		"in the settings too": {func() {
			x.git("config", "hook.mine.event", "pre-push")
			x.git("config", "hook.mine.command", "sed 's/^/mine: /'; :")
			x.hook("#!/bin/sh\necho both\nsed 's/^/file: /'\n")
		}, "PUSHED\n", "both\nfile: refs/heads/"},
		"reads nothing": {func() { x.hook("#!/bin/sh\nexec <&-\necho none\n") }, "PUSHED\n", "none\n"},
	} {
		again()
		k.lay()
		if r, out := x.push(); !strings.HasPrefix(out, k.first) || !strings.Contains(x.c.Stderr(), k.says) || (x.remote() != "") != (r.Exit == 0) {
			t.Errorf("%s: %+v\n%s\n%s", name, r, out, x.c.Stderr())
		}
	}
	if toEnd == 0 {
		t.Error("the pre-push file's own call was never seen")
	}
	// The branch is on the remote already: git feeds its pre-push file nothing, and so do we.
	again()
	x.hook("#!/bin/sh\n[ -e .git/kept ] || cp .git/ai-dlc-pull/" + selfupNoteName + " .git/kept\nprintf '<' >.git/hook.seen\ncat >>.git/hook.seen\n")
	first, _ := x.push()
	if x.read(".git/hook.seen") == "<" {
		t.Error("the first time the pre-push file was fed nothing")
	}
	x.put(".git/ai-dlc-pull/"+selfupNoteName, x.read(".git/kept"))
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || r.Values["sha"] != first.Values["sha"] || x.read(".git/hook.seen") != "<" {
		t.Errorf("up to date: %+v\n%s\nfed %q", r, out, x.read(".git/hook.seen"))
	}
}

// A GIT_DIR in the caller's environment that is not the project's own: no verb answers for the project, and none
// writes into it.
func TestSelfupForeignGitDir(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	before := x.git("status", "--porcelain", "--untracked-files=all")
	args := []string{x.v[0], x.v[1], x.w.Root}
	verbs := map[string]func(base.World) base.Result{
		SelfupGateVerb: func(w base.World) base.Result { return selfupGateWith(w, x.ask, args) },
		SelfupPushVerb: func(w base.World) base.Result { return selfupPushWith(w, x.ask, append(args, "origin")) },
	}
	for _, at := range []string{x.w.Root + "/is.not.there", x.dist.w.Root + "/.git"} {
		for verb, run := range verbs {
			o, e := len(x.c.Stdout()), len(x.c.Stderr())
			r := run(inheriting(x.w, "GIT_DIR="+at))
			if out := x.c.Stdout()[o:] + x.c.Stderr()[e:]; r.Exit != 2 || !strings.Contains(out, "GIT_DIR") {
				t.Errorf("%s with GIT_DIR %s: %+v\n%s", verb, at, r, out)
			}
			for _, fault := range (typedProject{t: t, w: x.w}).typed(x.c.Stdout()[o:]+x.c.Stderr()[e:], []string{SelfupGateVerb, x.v[0], x.v[1], x.w.Root}) {
				t.Errorf("%s: %s", verb, fault)
			}
		}
	}
	if got := x.git("status", "--porcelain", "--untracked-files=all"); got != before || x.remote() != "" {
		t.Errorf("something was written:\n%s", got)
	}
	if r := verbs[SelfupPushVerb](inheriting(x.w, "GIT_DIR="+x.w.Root+"/.git")); r.Exit != 0 || x.remote() == "" {
		t.Errorf("with the project's own GIT_DIR: %+v\n%s", r, x.c.Stdout())
	}
}
