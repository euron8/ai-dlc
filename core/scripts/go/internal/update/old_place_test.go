package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Before 0.126.0 a script of ours stood in scripts/, a directory that is the project's. A file there with such a name is
// removed by the shell engine only when a release shipped its content, and by the Go never.

// oldPlaceEngine is the shell update engine's directory.
func oldPlaceEngine(t *testing.T) string {
	t.Helper()
	engine := classifyReconcile(t)
	if _, err := os.Stat(engine + "/apply.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	return engine
}

// oldPlaceRows is the rows of one kind, less their detail.
func oldPlaceRows(out, word, kind string) (names []string) {
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Split(l, "\t"); len(f) > 3 && f[0] == word && f[1] == kind {
			names = append(names, f[2])
		}
	}
	return names
}

// The shipped apply.sh, over one project that holds every shape at once.
func TestOldPlaceShellEngineRemovesOnlyWhatAReleaseShipped(t *testing.T) {
	basetest.Beside(t)
	engine := oldPlaceEngine(t)
	w, _ := basetest.World(t, basetest.Installed())
	r, dist := w.Root, filepath.Join(filepath.Dir(w.Root), "release")
	must(t, os.MkdirAll(dist, 0o755))
	git(t, w, dist, "init", "-q", "-b", "main")
	names := []string{"changed", "committed", "edited", "equal", "former", "link", "other", "own", "stuck"}
	release := func(text string) string {
		for _, n := range names {
			put(t, dist, "core/scripts/"+n+".sh", n+" "+text+"\n")
		}
		put(t, dist, "core/scripts/lib/run.sh", "lib "+text+"\n")
		git(t, w, dist, "add", "-A")
		git(t, w, dist, "commit", "-qm", text)
		return git(t, w, dist, "rev-parse", "HEAD")
	}
	release("1")
	from := release("2")
	theirs := release("3")

	for _, n := range names {
		if n != "stuck" {
			put(t, r, pullScripts+n+".sh", n+" 2\n")
		}
	}
	put(t, r, pullScripts+"lib/run.sh", "lib 2\n")
	put(t, r, pullScripts+"stuck.sh/in-the-way", "x\n") // a directory stands where the script goes
	old := map[string]string{
		"changed": "changed 2\n", "equal": "equal 3\n", "former": "former 1\n", // base's, theirs', an earlier release's
		"stuck":     "stuck 2\n",                 // a release's own, and the new copy cannot be placed
		"other":     "equal 3\n",                 // the content of another script
		"edited":    "edited 2\n",                // a line is added below, without a commit
		"committed": "committed 2\nthe team's\n", // an edit that git holds
	}
	for n, text := range old {
		put(t, r, "scripts/"+n+".sh", text)
	}
	git(t, w, r, "add", "-A", "-f")
	git(t, w, r, "commit", "-qm", "project")
	old["edited"] += "never committed\n"
	old["own"] = "the project's own\n"
	put(t, r, "scripts/edited.sh", old["edited"])
	put(t, r, "scripts/own.sh", old["own"])
	must(t, os.Symlink("ai-dlc/link.sh", filepath.Join(r, "scripts/link.sh")))
	const left, mine = pullScripts + "lib/lib.incoming.12", pullScripts + "lib/lib.incoming.13"
	put(t, r, left, "tree "+from+":core/scripts/lib\n\nrun.sh\n") // what an older engine wrote
	put(t, r, mine, "the project's own\n")

	out := w.Run(base.Cmd{Dir: r, Argv: []string{"bash", engine + "/apply.sh", dist, from, r, theirs}})
	must(t, out.Err)
	said := string(out.Stdout)

	gone := []string{"changed", "equal", "former"}
	for n, text := range old {
		got, err := os.ReadFile(filepath.Join(r, "scripts", n+".sh"))
		if slices.Contains(gone, n) {
			if !os.IsNotExist(err) {
				t.Errorf("%s, a release's own, still stands: %q %v", n, got, err)
			}
		} else if err != nil || string(got) != text {
			t.Errorf("%s holds %q, want %q: %v", n, got, text, err)
		}
	}
	if to, err := os.Readlink(filepath.Join(r, "scripts/link.sh")); err != nil || to != "ai-dlc/link.sh" {
		t.Errorf("the link: %q %v", to, err)
	}
	place := func(names ...string) (out []string) {
		for _, n := range names {
			out = append(out, "scripts/"+n+".sh")
		}
		return out
	}
	if got, want := oldPlaceRows(said, "RESOLVED", "relocate-move"), place(gone...); !slices.Equal(got, want) {
		t.Errorf("removed: %q, want %q\n%s%s", got, want, said, out.Stderr)
	}
	if got, want := oldPlaceRows(said, "NOTE", "relocate-kept"), place("committed", "edited", "link", "other", "own", "stuck"); !slices.Equal(got, want) {
		t.Errorf("kept: %q, want %q\n%s%s", got, want, said, out.Stderr)
	}
	// The one that could not be placed is a decision of the user's, and the directory in its way is as it was.
	if got := oldPlaceRows(said, "DECISION", "unmapped-path"); !slices.Contains(got, "scripts/stuck.sh") {
		t.Errorf("not placed: %q\n%s", got, said)
	}
	if in, err := os.ReadDir(filepath.Join(r, pullScripts+"stuck.sh")); err != nil || len(in) != 1 {
		t.Errorf("the directory in the way holds %v: %v", in, err)
	}
	if got := oldPlaceRows(said, "RESOLVED", "stray-removed"); !slices.Equal(got, []string{left}) {
		t.Errorf("the staging files removed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(r, left)); !os.IsNotExist(err) {
		t.Errorf("the staging file still stands: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(r, mine)); err != nil || string(got) != "the project's own\n" {
		t.Errorf("the project's file under a staging name: %q %v", got, err)
	}

	// The same project asks whether it is owed anything: of the files at the old place only a release's own copy is.
	owed := func() string {
		out := w.Run(base.Cmd{Dir: r, Argv: []string{"bash", "-c", `DIST="$1" BASE="$2" THEIRS="$3"
eval "$(awk '/^script_shipped\(\) \{/,/^\}/' "$4/apply.sh")"
set -f; IFS="$(printf '\n_')"; IFS="${IFS%_}"
for f in "$5"/changed "$5"/own; do script_shipped "$f.sh" "${f##*/}.sh"; echo "$?"; done`, "x", dist, from, theirs, engine, filepath.Join(r, "scripts")}})
		must(t, out.Err)
		return string(out.Stdout)
	}
	put(t, r, "scripts/changed.sh", old["changed"])
	if got := owed(); got != "0\n1\n" {
		t.Errorf("a release's own and the project's: %q", got)
	}
	// A clone without its whole history cannot say that no release shipped a content.
	put(t, dist, ".git/shallow", from+"\n")
	if got := owed(); got != "0\n2\n" {
		t.Errorf("a clone cut short: %q", got)
	}
}

// oldPlaceProject is a project at the kit's base with four files at the old place of scripts that theirs changes: a
// release's own copy, a copy with a line that is not committed, one whose change is committed, and a file of the project's
// own that never was. A fifth, committed, the user has deleted since. Three more files of its own were never committed:
// they have the names of a script that theirs drops, of one in a directory, and of one that theirs does not change.
func oldPlaceProject(t *testing.T) (k *newerKit, mine map[string]string) {
	t.Helper()
	k = newNewerKit(t)
	files := k.typedRelease(
		classifyFiles{"core/scripts/equal.sh": "equal 1\n", "core/scripts/edited.sh": "edited 1\n", "core/scripts/late.sh": "late 1\n", "core/scripts/removed.sh": "removed 1\n", "core/scripts/own.sh": "own 1\n", "core/scripts/dropped.sh": "dropped 1\n", "core/scripts/lib/run.sh": "run 1\n", "core/scripts/still.sh": "still\n"},
		classifyFiles{"core/scripts/equal.sh": "equal 2\n", "core/scripts/edited.sh": "edited 2\n", "core/scripts/late.sh": "late 2\n", "core/scripts/removed.sh": "removed 2\n", "core/scripts/own.sh": "own 2\n", "core/scripts/dropped.sh": "", "core/scripts/lib/run.sh": "run 2\n"})
	k.at(files, k.b)
	put(t, k.w.Root, "scripts/equal.sh", "equal, edited and committed\n")
	put(t, k.w.Root, "scripts/edited.sh", "edited 1\n")
	put(t, k.w.Root, "scripts/late.sh", "late, edited and committed\n")
	put(t, k.w.Root, "scripts/removed.sh", "the project's own\n")
	k.commit()
	must(t, os.Remove(filepath.Join(k.w.Root, "scripts/removed.sh"))) // the user's own deletion, not committed
	put(t, k.w.Root, "scripts/equal.sh", "equal 1\n")                 // put back without a commit: changed when the update begins
	mine = map[string]string{"scripts/edited.sh": "edited 1\nnever committed\n", "scripts/own.sh": "the project's own\n",
		"scripts/late.sh": "late, edited and committed\n", "scripts/dropped.sh": "the project's own\n", "scripts/lib/run.sh": "the project's own\n", "scripts/still.sh": "the project's own\n"}
	for name, text := range mine {
		put(t, k.w.Root, name, text)
	}
	return k, mine
}

// oldPlaceDelivered holds that the update's commit has the scripts and nothing of the project's files at the old place.
func oldPlaceDelivered(t *testing.T, k *newerKit, mine map[string]string) {
	t.Helper()
	in := strings.Split(git(t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD"), "\n")
	for _, name := range []string{"scripts/own.sh", "scripts/dropped.sh", "scripts/lib/run.sh", "scripts/still.sh"} {
		if slices.Contains(in, name) {
			t.Errorf("the commit holds the project's own %s", name)
		}
	}
	if !slices.Contains(in, "scripts/removed.sh") {
		t.Error("the commit holds the user's own deletion of scripts/removed.sh")
	}
	if slices.Contains(in, pullScripts+"dropped.sh") {
		t.Error("the commit still holds the script that theirs dropped")
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:scripts/edited.sh"); got != "edited 1" {
		t.Errorf("the commit holds the line that was not committed: %q", got)
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:scripts/late.sh"); got != "late, edited and committed" {
		t.Errorf("the commit holds the line that was added during the update: %q", got)
	}
	for _, n := range []string{"edited", "late", "removed", "own", "lib/run"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+pullScripts+n+".sh"); got != filepath.Base(n)+" 2" {
			t.Errorf("the update did not commit %s: %q", n, got)
		}
	}
	for name, text := range mine {
		if got := k.read(filepath.Join(k.w.Root, name)); got != text {
			t.Errorf("%s holds %q, want %q", name, got, text)
		}
	}
}

// The shell engine's whole update: what it keeps is named as it runs and in the pull request, and is not in its commit,
// though its own row for each script reads as the project's file of that name.
func TestDeliverOldPlaceShellEngineLeavesTheProjects(t *testing.T) {
	basetest.Beside(t)
	engine := oldPlaceEngine(t)
	k, mine := oldPlaceProject(t)
	step := func(name string, exit int) string {
		t.Helper()
		out := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"bash", engine + "/pull.sh", name, k.r.Dist.dir, k.b, k.w.Root, k.th}})
		said := string(out.Stdout) + string(out.Stderr)
		if out.Err != nil || out.Exit != exit {
			t.Fatalf("%s: exit %d, want %d: %v\n%s", name, out.Exit, exit, out.Err, said)
		}
		return said
	}
	said := step("apply", 0)
	for _, name := range []string{"scripts/edited.sh", "scripts/own.sh", "scripts/still.sh"} {
		if !strings.Contains(said, "NOTE relocate-kept "+name+" ") {
			t.Errorf("the apply does not name %s:\n%s", name, said)
		}
	}
	if !strings.Contains(said, "DECIDE relocate-move scripts/equal.sh removed") {
		t.Errorf("the apply does not name what it removed:\n%s", said)
	}
	step("finish", 0)
	git(t, k.w, k.w.Root, "add", "scripts/still.sh", "scripts/dropped.sh") // the user stages two of them meanwhile
	mine["scripts/late.sh"] += "a line added after the finish\n"           // and edits one that was clean
	put(t, k.w.Root, "scripts/late.sh", mine["scripts/late.sh"])
	if said := step("deliver", 2); !strings.Contains(said, "REFUSED deliver-no-remote ") {
		t.Fatalf("it did not go on to the push:\n%s", said)
	}
	oldPlaceDelivered(t, k, mine)
	if slices.Contains(strings.Split(git(t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD"), "\n"), "scripts/equal.sh") {
		t.Error("the removal of the release's own copy is not in the commit")
	}
	body := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"bash", engine + "/pull.sh", "pr-body", k.w.Root}})
	for _, want := range []string{"NOTE relocate-kept scripts/edited.sh ", "NOTE relocate-kept scripts/own.sh ", "| relocate-move | `scripts/equal.sh` |"} {
		if body.Exit != 0 || !strings.Contains(string(body.Stdout), want) {
			t.Errorf("the pull request does not say %q: exit %d\n%s%s", want, body.Exit, body.Stdout, body.Stderr)
		}
	}
	// A file that one run kept and that is gone since is not said to stay.
	must(t, os.Remove(filepath.Join(k.w.Root, "scripts/edited.sh")))
	body = k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"bash", engine + "/pull.sh", "pr-body", k.w.Root}})
	if text := string(body.Stdout); body.Exit != 0 || strings.Contains(text, "relocate-kept scripts/edited.sh") || !strings.Contains(text, "NOTE relocate-kept scripts/own.sh ") {
		t.Errorf("a kept file that is gone: exit %d\n%s%s", body.Exit, text, body.Stderr)
	}
}

// The Go update leaves every one of them where it is, the release's own copy too, and commits nothing of them.
func TestOldPlaceGoUpdateLeavesEveryFile(t *testing.T) {
	basetest.Beside(t)
	k, mine := oldPlaceProject(t)
	mine["scripts/equal.sh"] = "equal 1\n"
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	k.delivers("the delivery", []string{k.b, k.th})
	oldPlaceDelivered(t, k, mine)
}

// The shell's `pull.sh resolve`, over a range that delivers nothing: a file of the project's own at the old place leaves
// it at that, and a release's own copy is still owed.
func TestOldPlaceShellResolve(t *testing.T) {
	basetest.Beside(t)
	engine := oldPlaceEngine(t)
	w, _ := basetest.World(t, basetest.Installed())
	u := newPullUp(t, w)
	pullStamp(t, w.Root, "commit: "+u.base, "upstream: "+u.dir)
	put(t, w.Root, pullScripts+"a.sh", "a\n")
	put(t, w.Root, pullScripts+"b.sh", "b\n")
	git(t, w, w.Root, "add", "-A", "-f")
	git(t, w, w.Root, "commit", "-qm", "project")
	git(t, w, w.Root, "checkout", "-q", "-B", "main")
	for _, c := range []struct{ name, text, want string }{
		{"no such file", "", "EMPTY-RANGE "},
		{"the project's own", "mine\n", "EMPTY-RANGE "},
		{"an earlier release's copy", "old\n", "RESOLVE "},
	} {
		if c.text != "" {
			put(t, w.Root, "scripts/a.sh", c.text)
		}
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"bash", engine + "/pull.sh", "resolve", w.Root, u.docs}})
		if out.Err != nil || out.Exit != 0 || !strings.HasPrefix(string(out.Stdout), c.want) {
			t.Errorf("%s: exit %d %v, want %s\n%s%s", c.name, out.Exit, out.Err, c.want, out.Stdout, out.Stderr)
		}
	}
}
