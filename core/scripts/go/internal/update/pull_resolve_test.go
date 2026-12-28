package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullUp is a release repository. base is what the project holds; each later commit on main adds one kind of
// change to the one before. old is before base and differs from it in the machinery alone; side is off main.
// The classifier of `classify` does not read templates/, so only the list of changed paths sees that one.
type pullUp struct{ dir, old, base, docs, private, ships, templates, side string }

// newPullUp makes the releases; more is files, each a path and its text, that all of them hold.
func newPullUp(t *testing.T, w base.World, more ...string) pullUp {
	t.Helper()
	u := pullUp{dir: filepath.Join(filepath.Dir(w.Root), "release")}
	must(t, os.MkdirAll(u.dir, 0o755))
	git(t, w, u.dir, "init", "-q", "-b", "main")
	commit := func(files ...string) string {
		for i := 0; i < len(files); i += 2 {
			put(t, u.dir, files[i], files[i+1])
		}
		git(t, w, u.dir, "add", "-A")
		git(t, w, u.dir, "commit", "-qm", files[0])
		return git(t, w, u.dir, "rev-parse", "HEAD")
	}
	u.old = commit(append([]string{"core/scripts/a.sh", "old\n", "core/scripts/b.sh", "b\n", "core/rules/r.md", "r\n"}, more...)...)
	u.base = commit("core/scripts/a.sh", "a\n")
	git(t, w, u.dir, "checkout", "-q", "-b", "side")
	u.side = commit("docs/side", "s\n")
	git(t, w, u.dir, "checkout", "-q", "main")
	u.docs = commit("docs/x", "x\n")
	u.private = commit("core/fixtures/f/.dist-only", "", "core/fixtures/f/run.sh", "f\n")
	u.ships = commit("core/fixtures/g/run.sh", "g\n")
	u.templates = commit("templates/t", "t\n")
	return u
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
	w, c := basetest.World(t, basetest.Installed())
	u := newPullUp(t, w)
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

	row := func(name, theirs string, declared pullDeclared, empty bool) {
		t.Helper()
		r, out, errOut := pullRan(c, func() base.Result { return pullResolve(w, []string{theirs}, declared) })
		want, outcome := "RESOLVE base="+u.base+" theirs="+theirs+"\n", "resolved"
		if empty {
			want, outcome = "EMPTY-RANGE base="+u.base+" theirs="+theirs+" "+pullEmptySentence+"\n", "empty-range"
		}
		if r.Exit != 0 || out != want || r.Values["outcome"] != outcome {
			t.Errorf("%s: %+v %q %q", name, r, out, errOut)
		}
	}
	undo := func(path string) { must(t, os.RemoveAll(path)) }

	row("documents only", u.docs, dests, true)
	row("a private fixture", u.private, dests, true)
	row("a fixture that ships", u.ships, dests, false)
	// The changed paths answer before anything dearer is asked.
	row("a fixture that ships, asked no further", u.ships, func(*Dist, string) ([]string, error) {
		t.Error("the list of what is placed was asked for")
		return nil, nil
	}, false)
	pullStamp(t, w.Root, "commit: "+u.ships, "upstream: "+u.dir)
	if r, out, errOut := pullRan(c, func() base.Result { return pullResolve(w, []string{u.templates}, dests) }); r.Exit != 0 || !strings.HasPrefix(out, "RESOLVE ") {
		t.Errorf("a template: %+v %q %q", r, out, errOut)
	}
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
	equal("no branch", "the project is on no branch")
	git(t, w, w.Root, "checkout", "-q", "-B", "ai-dlc-update/1.0.0-reconcile-y")
	equal("an update branch", "the project is on an update branch: ai-dlc-update/1.0.0-reconcile-y")
	git(t, w, w.Root, "checkout", "-q", "main")
	put(t, w.Root, ".claude/.ai-dlc-applying", "")
	equal("an apply in flight", "an apply is not finished")
	must(t, os.Remove(filepath.Join(w.Root, ".claude/.ai-dlc-applying")))
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base+"\n")
	equal("a pull not delivered", "the update to "+u.base+" is not delivered")
	must(t, os.Remove(writes))
	stamp("skill_commit: " + u.old)
	equal("engine files owed", "the update engine's own files are owed: "+StampRel+" has them at "+u.old)
	stamp()
	must(t, os.Rename(filepath.Join(w.Root, pullScripts+"a.sh"), filepath.Join(w.Root, "aside")))
	equal("a file missing", "a file the release installs is missing: "+pullScripts+"a.sh")
	must(t, os.Rename(filepath.Join(w.Root, "aside"), filepath.Join(w.Root, pullScripts+"a.sh")))
	put(t, w.Root, "scripts/a.sh", "a\n")
	equal("an old copy", "an old copy of a file stands at its former place: scripts/a.sh")
	put(t, w.Root, "scripts/a.sh", "old\n")
	equal("a copy that an earlier release shipped", "an old copy of a file stands at its former place: scripts/a.sh")
	// Any other file at that place is the project's: nothing is owed for it, and no line names it.
	put(t, w.Root, "scripts/a.sh", "a\nmine\n")
	equal("an edited copy", "")
	put(t, w.Root, "scripts/a.sh", "b\n")
	equal("the content of another script", "")
	must(t, os.Remove(filepath.Join(w.Root, "scripts/a.sh")))
	must(t, os.Symlink("ai-dlc/a.sh", filepath.Join(w.Root, "scripts/a.sh")))
	equal("a link to the script", "")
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
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		out := run(cmd)
		if !slices.Contains(cmd.Unset, "GIT_DIR") {
			out.Stdout = []byte(u.dir + "/.git\n")
		}
		return out
	}
	for name, step := range map[string]func() base.Result{
		"resolve":        func() base.Result { return pullResolve(w, []string{u.docs}, dests) },
		"gate":           func() base.Result { return PullGate(w, []string{u.base, u.docs}) },
		"register-drift": func() base.Result { return PullRegisterDrift(w, []string{u.base, u.docs, "x"}) },
	} {
		if r, out, errOut := pullRan(c, step); r.Exit != 2 || out != "REFUSED "+name+" consumer-git-dir rc=2\n" || !strings.Contains(errOut, "GIT_DIR") {
			t.Errorf("another repository, %s: %+v %q %q", name, r, out, errOut)
		}
	}
	w.Run = run

	git(t, w, w.Root, "checkout", "-q", "-b", "ai-dlc-update/1.0.0-reconcile-x")
	row("an update branch", u.docs, dests, false)
	// A tag of the branch's name does not hide what branch it is.
	git(t, w, w.Root, "tag", "ai-dlc-update/1.0.0-reconcile-x")
	row("an update branch beside a tag of its name", u.docs, dests, false)
	git(t, w, w.Root, "checkout", "-q", "--detach")
	row("no branch", u.docs, dests, false)
	git(t, w, w.Root, "checkout", "-q", "main")

	marker := filepath.Join(w.Root, ".claude/.ai-dlc-applying")
	put(t, w.Root, ".claude/.ai-dlc-applying", "")
	row("an apply in flight", u.docs, dests, false)
	undo(marker)
	must(t, os.Symlink("nowhere", marker))
	row("a marker that is a link", u.docs, dests, false)
	undo(marker)

	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base+"\n")
	row("writes not delivered", u.docs, dests, false)
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes.delivered", u.old+"\n")
	row("another pull's delivery", u.docs, dests, false)
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes.delivered", u.base+"\n")
	row("writes delivered", u.docs, dests, true)
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "ai-dlc-pull-writes 1 "+u.base)
	if _, _, errOut := pullRan(c, func() base.Result { return pullResolve(w, []string{u.docs}, dests) }); !strings.Contains(errOut, "could not be told") || !strings.Contains(errOut, writes+": ") {
		t.Errorf("a damaged record is not named: %q", errOut)
	}
	row("a record cut short", u.docs, dests, false)
	undo(writes)
	must(t, os.Symlink("nowhere", writes))
	row("a record that is a link to nothing", u.docs, dests, false)
	undo(writes)

	stamp("skill_commit: " + u.base)
	row("the machinery at the stamp's commit for it", u.docs, dests, true)
	stamp("skill_commit: " + u.old)
	row("a machinery slice left behind", u.docs, dests, false)
	stamp("skill_commit:")
	row("a skill_commit line with no value", u.docs, dests, false)
	stamp()

	row("no list of what is placed", u.docs, func(*Dist, string) ([]string, error) { return nil, errors.New("no list") }, false)
	row("an empty list of what is placed", u.docs, pullDeclares(), false)
	row("a file not placed", u.docs, pullDeclares(pullScripts+"a.sh", pullScripts+"none.sh"), false)
	row("a directory where a file goes", u.docs, pullDeclares("scripts/ai-dlc"), false)
	put(t, w.Root, "scripts/a.sh", "a\n")
	row("a copy at the old place", u.docs, dests, false)
	undo(filepath.Join(w.Root, "scripts/a.sh"))
	// The declared list does not name b.sh: the classifier alone sees it has to move.
	undo(filepath.Join(w.Root, pullScripts+"b.sh"))
	put(t, w.Root, "scripts/b.sh", "b\n")
	row("the classifier has work", u.docs, dests, false)
}

func TestPullResolveWithNoMachinery(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	dir := filepath.Join(filepath.Dir(w.Root), "nomachinery")
	must(t, os.MkdirAll(dir, 0o755))
	git(t, w, dir, "init", "-q", "-b", "main")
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
	u := newPullUp(t, w)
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
	}
	good := []string{"commit: " + u.base, "upstream: " + u.dir}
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
}
