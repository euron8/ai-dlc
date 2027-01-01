package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullUp is a release repository. base is what the project holds; each later commit on main adds one kind of
// change to the one before. old is before base and differs from it in the machinery alone; side is off main.
// The classifier of `classify` does not read templates/, so only the list of changed paths sees that one.
type pullUp struct{ dir, old, base, docs, private, ships, templates, side string }

// pullUpBuild makes the releases in dir, which is empty and has git run by git; more is files, each a path and its text, that all of them hold.
func pullUpBuild(t testing.TB, dir string, git func(args ...string) string, more ...string) pullUp {
	u := pullUp{dir: dir}
	commit := func(files ...string) string {
		for i := 0; i < len(files); i += 2 {
			put(t, dir, files[i], files[i+1])
		}
		git("add", "-A")
		git("commit", "-qm", files[0])
		return git("rev-parse", "HEAD")
	}
	u.old = commit(append([]string{"core/scripts/a.sh", "old\n", "core/scripts/b.sh", "b\n", "core/rules/r.md", "r\n"}, more...)...)
	u.base = commit("core/scripts/a.sh", "a\n")
	git("checkout", "-q", "-b", "side")
	u.side = commit("docs/side", "s\n")
	git("checkout", "-q", "main")
	u.docs = commit("docs/x", "x\n")
	u.private = commit("core/fixtures/f/.dist-only", "", "core/fixtures/f/run.sh", "f\n")
	u.ships = commit("core/fixtures/g/run.sh", "g\n")
	u.templates = commit("templates/t", "t\n")
	return u
}

// pullUpHeld is the ids of the prepared releases.
var pullUpHeld pullUp

var pullUpMade = basetest.Prepare(func(m *basetest.Making) error {
	dir := m.World.Root
	pullUpHeld = pullUpBuild(preparing{}, dir, func(args ...string) string { return gitMade(m.World, dir, args...) })
	return nil
}, basetest.Named("release"))

// newPullUp is the releases for one test, which only reads them: a copy of the prepared ones.
func newPullUp(t *testing.T) pullUp {
	t.Helper()
	_, _, places := pullUpMade.Copy(t)
	u := pullUpHeld
	u.dir = places[basetest.Project]
	return u
}

// newPullUpToChange is a copy of the prepared releases for a test that then changes them with git, through the World given.
func newPullUpToChange(t *testing.T, why basetest.WhyChange) (pullUp, base.World) {
	t.Helper()
	w, _, places := pullUpMade.CopyToChange(t, why)
	u := pullUpHeld
	u.dir = places[basetest.Project]
	return u, w
}

// pullStamp writes the project's stamp: the lines given, after the version.
func pullStamp(t *testing.T, root string, lines ...string) {
	t.Helper()
	put(t, root, StampRel, "version: 1.0.0\n"+strings.Join(lines, "\n")+"\n")
}

// pullRan runs a step and gives what it printed on each stream.
func pullRan(c *basetest.Control, step func() base.Result) (r base.Result, out, errOut string) {
	o, e := len(c.Stdout()), len(c.Stderr())
	r = step()
	return r, c.Stdout()[o:], c.Stderr()[e:]
}

func pullDeclares(paths ...string) pullDeclared {
	return func(*Dist, string) ([]string, error) { return paths, nil }
}

func TestPullResolveEmptyRange(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	u := newPullUp(t)
	git(t, w, w.Root, "commit", "-q", "--allow-empty", "-m", "project")
	git(t, w, w.Root, "checkout", "-q", "-B", "main")
	stamp := func(more ...string) {
		pullStamp(t, w.Root, append([]string{"commit: " + u.base, "upstream: " + u.dir}, more...)...)
	}
	stamp()
	put(t, w.Root, pullScripts+"a.sh", "a\n")
	put(t, w.Root, pullScripts+"b.sh", "b\n")
	dests := pullDeclares(pullScripts + "a.sh")
	writes := filepath.Join(w.Root, ".git/ai-dlc-pull/pull-writes")

	// row runs the whole verb. One stands for each of its answers; what makes a range open is asked of pullRangeOpen itself, by opens.
	row := func(name, theirs string, declared pullDeclared, empty bool) (errOut string) {
		t.Helper()
		r, out, errOut := pullRan(c, func() base.Result { return pullResolve(w, []string{theirs}, declared) })
		want, outcome := "RESOLVE base="+u.base+" theirs="+theirs+"\n", "resolved"
		if empty {
			want, outcome = "EMPTY-RANGE base="+u.base+" theirs="+theirs+" "+pullEmptySentence+"\n", "empty-range"
		}
		if r.Exit != 0 || out != want || r.Values["outcome"] != outcome {
			t.Errorf("%s: %+v %q %q", name, r, out, errOut)
		}
		return errOut
	}
	opens := func(name, from, theirs string, declared pullDeclared, want string) {
		t.Helper()
		p, _, err := pullProject(w)
		must(t, err)
		s, _, err := StampRead(p)
		must(t, err)
		open, err := pullRangeOpen(w, p, DistOpen(w, cloneIn(w.Root)), s, from, theirs, declared)
		if err != nil {
			open = "not told: " + err.Error()
		}
		if open != want {
			t.Errorf("%s: %q, want %q", name, open, want)
		}
	}
	undo := func(path string) { must(t, os.RemoveAll(path)) }

	row("the whole verb", u.templates, dests, false) // the clone then holds every release
	row("documents only", u.docs, dests, true)
	// What the clone resolved is not asked again by the reader of the releases.
	counted, count := startsOf(w)
	if r := pullResolve(counted, []string{u.docs}, dests); r.Exit != 0 || r.Values["outcome"] != "empty-range" {
		t.Errorf("counted: %+v %s", r, c.Stderr())
	}
	for _, id := range []string{u.base, u.docs} {
		if n := count(" rev-parse -q --verify --end-of-options " + id + "^{commit}"); n != 1 {
			t.Errorf("the id %s was asked for %d times, want once", id, n)
		}
	}
	placedOnce(t, w.Root, count)
	opens("a private fixture", u.base, u.private, dests, "")
	opens("a fixture that ships", u.base, u.ships, dests, "the range changes a fixture that is installed: g")
	// The changed paths answer before anything dearer is asked.
	opens("a fixture that ships, asked no further", u.base, u.ships, func(*Dist, string) ([]string, error) {
		t.Error("the list of what is placed was asked for")
		return nil, nil
	}, "the range changes a fixture that is installed: g")
	pullStamp(t, w.Root, "commit: "+u.ships, "upstream: "+u.dir)
	opens("a template", u.ships, u.templates, dests, "the range changes files that are installed")
	stamp()

	// A pair of one commit: the same proof ends the pull, and anything short of it is the refusal, never RESOLVE.
	equal := func(name, open string) {
		t.Helper()
		r, out, errOut := pullRan(c, func() base.Result { return pullResolve(w, []string{u.base}, dests) })
		exit, outcome, want := 1, "refused", "REFUSED resolve not-equal-to-base rc=1\n"
		if open == "" {
			exit, outcome, want = 0, "empty-range", "EMPTY-RANGE base="+u.base+" theirs="+u.base+" "+pullEmptySentence+"\n"
		}
		if r.Exit != exit || r.Values["outcome"] != outcome || out != want || open == "" && errOut != "" || open != "" && !strings.Contains(errOut, u.base+" already, and something is open: "+open+"\n") {
			t.Errorf("an equal pair, %s: %+v %q %q", name, r, out, errOut)
		}
	}
	equal("nothing owed", "")
	git(t, w, w.Root, "checkout", "-q", "--detach")
	opens("an equal pair, no branch", u.base, u.base, dests, "the project is on no branch")
	// An approval belongs to the release that is looked up first after it, also when that is refused, and on no branch.
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s1")
	approval := pullTestEntry("02", "/ai-dlc-update", "s1", "merges-approved")
	put(t, w.Root, pullRequestsRel, approval)
	equal("an approval before it", "the project is on no branch")
	covers := func(name, theirs string, exit int) {
		t.Helper()
		p, dir, err := pullProject(w)
		must(t, err)
		if a := pullApprovalOf(w, p, dir, theirs); a.Exit != exit {
			t.Errorf("%s: %+v", name, a)
		}
	}
	covers("the release refused", u.base, 0)
	row("a later release", u.templates, dests, false)
	covers("a later release", u.templates, 1)
	put(t, w.Root, pullRequestsRel, approval+pullTestEntry("03", "(typed)", "s1", "go on"))
	covers("the release refused, after a message", u.base, 0)
	approvals := filepath.Join(w.Root, ".git/ai-dlc-pull", pullApprovalsName)
	undo(approvals)
	row("a message before the first release", u.templates, dests, false)
	covers("a message before the first release", u.templates, 1)
	if _, err := os.Lstat(approvals); !os.IsNotExist(err) {
		t.Errorf("an ended approval was bound: %v", err)
	}
	undo(filepath.Join(w.Root, pullRequestsRel))
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "")
	git(t, w, w.Root, "checkout", "-q", "-B", "ai-dlc-update/1.0.0-reconcile-y")
	opens("an equal pair, an update branch", u.base, u.base, dests, "the project is on an update branch: ai-dlc-update/1.0.0-reconcile-y")
	git(t, w, w.Root, "checkout", "-q", "main")
	put(t, w.Root, ".claude/.ai-dlc-applying", "")
	opens("an equal pair, an apply in flight", u.base, u.base, dests, "an apply is not finished")
	must(t, os.Remove(filepath.Join(w.Root, ".claude/.ai-dlc-applying")))
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base+"\n")
	equal("a pull not delivered", "the update to "+u.base+" is not delivered")
	must(t, os.Remove(writes))
	stamp("skill_commit: " + u.old)
	opens("an equal pair, engine files owed", u.base, u.base, dests, "the update engine's own files are owed: "+StampRel+" has them at "+u.old)
	stamp()
	must(t, os.Rename(filepath.Join(w.Root, pullScripts+"a.sh"), filepath.Join(w.Root, "aside")))
	opens("an equal pair, a file missing", u.base, u.base, dests, "a file the release installs is missing: "+pullScripts+"a.sh")
	must(t, os.Rename(filepath.Join(w.Root, "aside"), filepath.Join(w.Root, pullScripts+"a.sh")))
	put(t, w.Root, "scripts/a.sh", "a\n")
	opens("an equal pair, an old copy", u.base, u.base, dests, "an old copy of a file stands at its former place: scripts/a.sh")
	put(t, w.Root, "scripts/a.sh", "old\n")
	opens("an equal pair, a copy that an earlier release shipped", u.base, u.base, dests, "an old copy of a file stands at its former place: scripts/a.sh")
	// Any other file at that place is the project's: nothing is owed for it.
	put(t, w.Root, "scripts/a.sh", "a\nmine\n")
	opens("an equal pair, an edited copy", u.base, u.base, dests, "")
	put(t, w.Root, "scripts/a.sh", "b\n")
	opens("an equal pair, the content of another script", u.base, u.base, dests, "")
	must(t, os.Remove(filepath.Join(w.Root, "scripts/a.sh")))
	must(t, os.Symlink("ai-dlc/a.sh", filepath.Join(w.Root, "scripts/a.sh")))
	opens("an equal pair, a link to the script", u.base, u.base, dests, "")
	must(t, os.Remove(filepath.Join(w.Root, "scripts/a.sh")))
	// A clone without its whole history does not say whose the file is.
	put(t, u.dir, ".git/shallow", u.base+"\n")
	put(t, w.Root, "scripts/a.sh", "old\n")
	proj, _, err := pullProject(w)
	must(t, err)
	if ours, err := pullOldCopy(proj, DistOpen(w, u.dir), u.base, "scripts/a.sh"); ours || err == nil || !strings.Contains(err.Error(), "whether a release shipped scripts/a.sh cannot be told") {
		t.Errorf("a clone cut short: %v %v", ours, err)
	}
	must(t, os.Remove(filepath.Join(u.dir, ".git/shallow")))
	must(t, os.Remove(filepath.Join(w.Root, "scripts/a.sh")))

	// Another repository named by the environment: no step goes on.
	plain := w
	w = inheriting(w, "GIT_DIR="+u.dir+"/.git")
	for name, step := range map[string]func() base.Result{
		"resolve":        func() base.Result { return pullResolve(w, []string{u.docs}, dests) },
		"gate":           func() base.Result { return PullGate(w, []string{u.base, u.docs}) },
		"register-drift": func() base.Result { return PullRegisterDrift(w, []string{u.base, u.docs, "x"}) },
	} {
		if r, out, errOut := pullRan(c, step); r.Exit != 2 || out != "REFUSED "+name+" consumer-git-dir rc=2\n" || !strings.Contains(errOut, "GIT_DIR") {
			t.Errorf("another repository, %s: %+v %q %q", name, r, out, errOut)
		}
	}
	w = plain

	git(t, w, w.Root, "checkout", "-q", "-b", "ai-dlc-update/1.0.0-reconcile-x")
	opens("an update branch", u.base, u.docs, dests, "the project is on an update branch: ai-dlc-update/1.0.0-reconcile-x")
	// A tag of the branch's name does not hide what branch it is.
	git(t, w, w.Root, "tag", "ai-dlc-update/1.0.0-reconcile-x")
	opens("an update branch beside a tag of its name", u.base, u.docs, dests, "the project is on an update branch: ai-dlc-update/1.0.0-reconcile-x")
	git(t, w, w.Root, "checkout", "-q", "--detach")
	opens("no branch", u.base, u.docs, dests, "the project is on no branch")
	git(t, w, w.Root, "checkout", "-q", "main")

	marker := filepath.Join(w.Root, ".claude/.ai-dlc-applying")
	put(t, w.Root, ".claude/.ai-dlc-applying", "")
	opens("an apply in flight", u.base, u.docs, dests, "an apply is not finished")
	undo(marker)
	must(t, os.Symlink("nowhere", marker))
	opens("a marker that is a link", u.base, u.docs, dests, "an apply is not finished")
	undo(marker)

	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base+"\n")
	opens("writes not delivered", u.base, u.docs, dests, "the update to "+u.base+" is not delivered")
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes.delivered", u.old+"\n")
	opens("another pull's delivery", u.base, u.docs, dests, "the update to "+u.base+" is not delivered")
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes.delivered", u.base+"\n")
	opens("writes delivered", u.base, u.docs, dests, "")
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base)
	if errOut := row("a record cut short", u.docs, dests, false); !strings.Contains(errOut, "could not be told") || !strings.Contains(errOut, writes+": ") {
		t.Errorf("a damaged record is not named: %q", errOut)
	}
	undo(writes)
	must(t, os.Symlink("nowhere", writes))
	opens("a record that is a link to nothing", u.base, u.docs, dests, "not told: "+writes+" cannot be read: stat "+writes+": no such file or directory")
	undo(writes)

	stamp("skill_commit: " + u.base)
	opens("the machinery at the stamp's commit for it", u.base, u.docs, dests, "")
	stamp("skill_commit: " + u.old)
	opens("a machinery slice left behind", u.base, u.docs, dests, "the update engine's own files are owed: "+StampRel+" has them at "+u.old)
	stamp("skill_commit:")
	opens("a skill_commit line with no value", u.base, u.docs, dests, "not told: the stamp does not say which commit the update tool is at")
	stamp()

	opens("no list of what is placed", u.base, u.docs, func(*Dist, string) ([]string, error) { return nil, errors.New("no list") }, "not told: no list")
	opens("an empty list of what is placed", u.base, u.docs, pullDeclares(), "the release declares no file to install")
	opens("a file not placed", u.base, u.docs, pullDeclares(pullScripts+"a.sh", pullScripts+"none.sh"), "a file the release installs is missing: "+pullScripts+"none.sh")
	opens("a directory where a file goes", u.base, u.docs, pullDeclares("scripts/ai-dlc"), "a file the release installs is missing: scripts/ai-dlc")
	put(t, w.Root, "scripts/a.sh", "a\n")
	opens("a copy at the old place", u.base, u.docs, dests, "an old copy of a file stands at its former place: scripts/a.sh")
	undo(filepath.Join(w.Root, "scripts/a.sh"))
	// The declared list does not name b.sh: the classifier alone sees it has to move.
	undo(filepath.Join(w.Root, pullScripts+"b.sh"))
	put(t, w.Root, "scripts/b.sh", "b\n")
	opens("the classifier has work", u.base, u.docs, dests, "a changed file is not settled: RELOCATE-MOVE core/scripts/b.sh")
}

func TestPullResolveWithNoMachinery(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	dir := filepath.Join(filepath.Dir(w.Root), "nomachinery")
	basetest.EmptyAtToChange(t, w, dir, basetest.OnlyThisTest)
	var ids []string
	for _, name := range []string{"one", "two"} {
		put(t, dir, "docs/"+name, name)
		git(t, w, dir, "add", "-A")
		git(t, w, dir, "commit", "-qm", name)
		ids = append(ids, git(t, w, dir, "rev-parse", "HEAD"))
	}
	pullStamp(t, w.Root, "commit: "+ids[0], "upstream: "+dir)
	put(t, w.Root, pullScripts+"a.sh", "a\n")
	r, out, errOut := pullRan(c, func() base.Result { return pullResolve(w, nil, pullDeclares(pullScripts+"a.sh")) })
	if r.Exit != 0 || !strings.HasPrefix(out, "RESOLVE ") {
		t.Errorf("%+v %q %q", r, out, errOut)
	}
}

func TestPullResolveRefusals(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	u := newPullUp(t)
	// Where the release is known, an approval typed before the step is bound to it.
	approvals := filepath.Join(w.Root, ".git/ai-dlc-pull", pullApprovalsName)
	binds := map[string]string{"no ref: main": u.templates, "an empty ref: main": u.templates, "base is theirs": u.base, "theirs older than base": u.old, "theirs off main": u.side}
	row := func(name string, stamp []string, args []string, exit int, outcome, refused, line string) {
		t.Helper()
		must(t, os.RemoveAll(filepath.Join(w.Root, StampRel)))
		if stamp != nil {
			pullStamp(t, w.Root, stamp...)
		}
		r, out, errOut := pullRan(c, func() base.Result { return PullResolve(w, args) })
		if r.Exit != exit || r.Values["outcome"] != outcome || r.Values["refused"] != refused || out != line {
			t.Errorf("%s: %+v %q %q", name, r, out, errOut)
		}
		text, _ := os.ReadFile(approvals)
		if want := binds[name]; (want == "") != (len(text) == 0) || !strings.HasSuffix(string(text), want+"\n") && want != "" {
			t.Errorf("%s: the approval is bound as %q, want %q", name, text, want)
		}
		_ = os.Remove(approvals) // the next row reads its own alone
	}
	good := []string{"commit: " + u.base, "upstream: " + u.dir}
	// Each row is run with an approval typed before it.
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s1")
	put(t, w.Root, pullRequestsRel, pullTestEntry("02", "/ai-dlc-update", "s1", "merges-approved"))
	refused := func(what string, exit int) string {
		return "REFUSED resolve " + what + " rc=" + string(rune('0'+exit)) + "\n"
	}
	asked := pullUpstreamAsk + "\nPENDING resolve asked\n"

	row("no stamp", nil, nil, 2, "", "stamp-absent", refused("stamp-absent", 2))
	row("no commit", []string{"upstream: " + u.dir}, nil, 2, "", "stamp-unreadable", refused("stamp-unreadable", 2))
	row("a CRLF stamp", []string{"commit: " + u.base + "\r", "upstream: " + u.dir + "\r"}, nil, 2, "", "stamp-unreadable", refused("stamp-unreadable", 2))
	row("no upstream", good[:1], nil, 1, "asked", "", asked)
	row("an empty upstream", []string{good[0], "upstream:"}, nil, 1, "asked", "", asked)
	row("an upstream that is not there", []string{good[0], "upstream: " + u.dir + "-none"}, nil, 2, "", "dist-clone", refused("dist-clone", 2))
	row("no ref: main", good, nil, 0, "resolved", "", "RESOLVE base="+u.base+" theirs="+u.templates+"\n")
	row("an empty ref: main", good, []string{""}, 0, "resolved", "", "RESOLVE base="+u.base+" theirs="+u.templates+"\n")
	row("an unknown ref", good, []string{"nope"}, 2, "", "dist-clone", refused("dist-clone", 2))
	row("base is theirs", good, []string{u.base}, 2, "", "empty-range-unproven", refused("empty-range-unproven", 2))
	row("theirs older than base", good, []string{u.old}, 1, "refused", "base-is-ancestor", refused("base-is-ancestor", 1))
	row("theirs off main", good, []string{"side"}, 1, "refused", "reachable-from-default-branch", refused("reachable-from-default-branch", 1))
	row("two refs", good, []string{"a", "b"}, 2, "", "", "")
	// A binding that cannot be written stops the update; records that cannot be read bind nothing and are told.
	must(t, os.RemoveAll(filepath.Dir(approvals)))
	put(t, w.Root, ".git/ai-dlc-pull", "")
	row("no place for a binding", good, nil, 2, "", "approval-write", refused("approval-write", 2))
	must(t, os.Remove(filepath.Dir(approvals)))
	put(t, w.Root, pullRequestsRel, "\x00")
	row("a history that cannot be read", good, nil, 0, "resolved", "", "RESOLVE base="+u.base+" theirs="+u.templates+"\n")
	if !strings.Contains(c.Stderr(), PullResolveVerb+": whether an approval of the merge belongs to this update could not be told") {
		t.Errorf("the history is not named: %q", c.Stderr())
	}
}
