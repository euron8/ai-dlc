package update

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// upstream is a repository with a main, a tag, a branch, and a commit no ref of it names. A clone of dir copies every
// object there is; a clone of url gets what was asked for, as over a network.
type upstream struct{ dir, url, first, main, tag, branch, loose string }

// upstreamHeld is what a test has to know of the prepared upstream beside its files. Its place is the copy's own.
var upstreamHeld upstream

var upstreamMade = basetest.Prepare(func(m *basetest.Making) error {
	t, w, dir := preparing{}, m.World, m.World.Root
	gitMade(w, dir, "config", "uploadpack.allowAnySHA1InWant", "true")
	commit := func(text string) string {
		put(t, dir, "VERSION", text)
		gitMade(w, dir, "add", "-A")
		gitMade(dated(w), dir, "commit", "-qm", text)
		return gitMade(w, dir, "rev-parse", "HEAD")
	}
	u := upstream{first: commit("1")}
	gitMade(w, dir, "checkout", "-q", "-b", "side")
	u.branch = commit("side")
	gitMade(w, dir, "checkout", "-q", "--detach")
	u.tag = commit("tagged")
	gitMade(w, dir, "tag", "v1")
	u.loose = commit("loose")
	gitMade(w, dir, "checkout", "-q", "main")
	u.main = commit("2")
	upstreamHeld = u
	return nil
}, basetest.Named("up stream"))

// gitMade is git for a preparation, which has no test: what would fail one ends the preparation.
func gitMade(w base.World, dir string, args ...string) string {
	out := base.Git(w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		preparing{}.Fatalf("git %v: exit %d %v\n%s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// newUpstream is an upstream of the test's own, which it only fetches from. It is the copy's own project, and no other stands
// beside it: the World given is not asked here.
func newUpstream(t *testing.T, _ base.World) upstream {
	t.Helper()
	_, _, places := upstreamMade.Copy(t)
	return upstreamAt(places)
}

// newUpstreamToChange is newUpstream for a test that then moves its refs with git.
func newUpstreamToChange(t *testing.T, why basetest.WhyChange) upstream {
	t.Helper()
	_, _, places := upstreamMade.CopyToChange(t, why)
	return upstreamAt(places)
}

func upstreamAt(places basetest.Places) upstream {
	u := upstreamHeld
	u.dir = places[basetest.Project]
	u.url = "file://" + u.dir
	return u
}

func cloneIn(root string) string { return filepath.Join(root, ".git", cloneDir) }

// The shell's side is dist-clone.sh [--theirs <ref>] <project> <url> <first commit>: its exit, and the commit it printed.
func TestCloneFetchAgainstTheShell(t *testing.T) {
	basetest.Beside(t)
	calls := basetest.Kept(t, 24).Calls(t)
	w, _ := basetest.World(t, basetest.Installed())
	u := newUpstream(t, w)
	for _, theirs := range []string{"", "HEAD", "main", "origin/main", "origin/HEAD", "refs/heads/main", "v1", "refs/tags/v1", "side", "origin/side", "refs/heads/side", u.first, u.main[:9], u.loose,
		strings.ToUpper(u.first), "main~1", "nope", "abcd", strings.Repeat("0", 40), "main:VERSION", "*", "-q", "refs/tags/side", "a b"} {
		got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: theirs, Refs: []string{"", u.first}})
		out := calls.Answer(theirs)
		if got.Theirs != out.Out || (err == nil) != (out.Exit == 0) {
			t.Errorf("theirs %q: %q, %v; the shell says %q (exit %d)", theirs, got.Theirs, err, out.Out, out.Exit)
		}
		var stop *CloneStop
		if err != nil && (!errors.As(err, &stop) || stop.Remedy == "" || got.Dir != "") {
			t.Errorf("theirs %q: %v is no stop with a remedy, or a directory was offered: %q", theirs, err, got.Dir)
		}
		if err == nil && (got.Dir != cloneIn(w.Root) || got.Refs[u.first] != u.first || len(got.Refs) != 1) {
			t.Errorf("theirs %q: %+v", theirs, got)
		}
	}
	pins := []string{u.branch, u.loose, u.tag}
	sort.Strings(pins)
	if got := git(t, w, w.Root, "--git-dir="+cloneIn(w.Root), "for-each-ref", "--format=%(objectname)", clonePins); got != strings.Join(pins, "\n") {
		t.Errorf("pinned: %q, want the three commits that are not on main, %q", got, pins)
	}
	if left, _ := filepath.Glob(filepath.Join(w.Root, ".git/ai-dlc-dist*")); len(left) != 1 {
		t.Errorf("the clone is not alone: %v", left)
	}
}

// One row for each cause that stops a pull. None gives a directory, and what stood there stands there after.
func TestCloneStops(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	u := newUpstream(t, w)
	at := cloneIn(w.Root)
	spec := CloneSpec{Project: w.Root, Upstream: u.dir}
	_, err := CloneFetch(w, spec)
	must(t, err)
	clone, checkout := keptTree(t, at), keptTree(t, u.dir)
	must(t, os.RemoveAll(at))
	bare := func() { layTree(t, at, clone) }
	plain := filepath.Join(filepath.Dir(w.Root), "plain")
	must(t, os.MkdirAll(plain, 0o755))
	noMain := basetest.EmptyAt(t, w, filepath.Join(filepath.Dir(w.Root), "nomain"))
	for _, row := range []struct {
		name  string
		ready func()
		spec  CloneSpec
		say   string
	}{
		{"no upstream", nil, CloneSpec{Project: w.Root}, "names no repository"},
		{"an upstream that is an option", nil, CloneSpec{Project: w.Root, Upstream: "--upload-pack=x"}, "names no repository"},
		{"no project", nil, CloneSpec{Project: w.Root + "/nope", Upstream: u.dir}, "no directory"},
		{"a project that is no repository", nil, CloneSpec{Project: plain, Upstream: u.dir}, "no git directory"},
		{"an upstream that is not there", nil, CloneSpec{Project: w.Root, Upstream: u.dir + "x"}, "cloning main"},
		{"an upstream with no main", nil, CloneSpec{Project: w.Root, Upstream: noMain}, "cloning main"},
		{"a file in its place", func() { put(t, w.Root, ".git/"+cloneDir, "x") }, spec, "not a bare git repository"},
		{"an empty directory in its place", func() { must(t, os.Mkdir(at, 0o755)) }, spec, "not a bare git repository"},
		{"a link to nothing in its place", func() { must(t, os.Symlink("nowhere", at)) }, spec, "not a bare git repository"},
		{"a checkout in its place", func() { layTree(t, at, checkout) }, spec, "not a bare git repository"},
		{"no origin", func() { bare(); git(t, w, w.Root, "--git-dir="+at, "remote", "remove", "origin") }, spec, "a clone of"},
		{"another origin", func() { bare(); git(t, w, w.Root, "--git-dir="+at, "remote", "set-url", "origin", plain) }, spec, "and not of"},
		{"an origin that is gone", func() { bare(); git(t, w, w.Root, "--git-dir="+at, "remote", "set-url", "origin", u.dir+"x") }, CloneSpec{Project: w.Root, Upstream: u.dir + "x"}, "fetching main"},
	} {
		if row.ready != nil {
			row.ready()
		}
		before, _ := os.Lstat(at)
		got, err := CloneFetch(w, row.spec)
		var stop *CloneStop
		if !errors.As(err, &stop) || !strings.Contains(stop.Cause, row.say) || stop.Remedy == "" || got.Dir != "" {
			t.Errorf("%s: %+v, %v", row.name, got, err)
		}
		if after, _ := os.Lstat(at); (before == nil) != (after == nil) || before != nil && !os.SameFile(before, after) {
			t.Errorf("%s: what stood in the clone's place was changed", row.name)
		}
		if _, present, err := CloneFind(w, w.Root); row.ready != nil && strings.Contains(row.say, "bare") && (err == nil || present) {
			t.Errorf("%s: CloneFind found it: %v %v", row.name, present, err)
		}
		must(t, os.RemoveAll(at))
	}
	if left, _ := filepath.Glob(filepath.Join(w.Root, ".git/ai-dlc-dist*")); len(left) != 0 {
		t.Errorf("a stop left %v", left)
	}
	if dir, present, err := CloneFind(w, w.Root); err != nil || present || dir != "" {
		t.Errorf("CloneFind with no clone: %q %v %v", dir, present, err)
	}
	// The older engine's lock is not ours: a pull neither waits for it nor takes it away.
	theirs := filepath.Join(w.Root, ".git/ai-dlc-dist.lock")
	must(t, os.Mkdir(theirs, 0o755))
	// What a killed run left half made goes, and the same address in other spellings is the same place.
	must(t, os.MkdirAll(filepath.Join(w.Root, ".git", clonePart+"1/x"), 0o755))
	notOurs := filepath.Join(w.Root, ".git", clonePart+"mine")
	must(t, os.MkdirAll(notOurs, 0o755))
	for _, same := range []string{u.dir, u.dir + "/", "file://" + u.dir, u.dir + "/../up stream"} {
		if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: same}); err != nil {
			t.Errorf("upstream as %s: %v", same, err)
		}
	}
	left, _ := filepath.Glob(filepath.Join(w.Root, ".git/ai-dlc-dist*"))
	if len(left) != 3 || left[1] != notOurs || left[2] != theirs {
		t.Errorf("after the fetches there are %v", left)
	}
	if dir, present, err := CloneFind(w, w.Root); err != nil || !present || dir != at {
		t.Errorf("CloneFind: %q %v %v", dir, present, err)
	}
	w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("held") }
	if got, err := CloneFetch(w, spec); err == nil || got.Dir != "" {
		t.Errorf("without its lock: %+v %v", got, err)
	}
}

// The clone's main is where upstream's is after every fetch, also when all that was asked for is named by its id and
// there already: what is on main is read from the clone's HEAD.
func TestCloneFollowsMain(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	u := newUpstreamToChange(t, basetest.BetweenRuns)
	onMain := func(what, id string, want bool) {
		t.Helper()
		got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: id, Refs: []string{u.first}})
		if err != nil || got.Theirs != id {
			t.Fatalf("%s: %+v %v", what, got, err)
		}
		if on, err := DistOpen(w, got.Dir).IsAncestor(id, "HEAD"); err != nil || on != want {
			t.Errorf("%s: on main %v %v, want %v", what, on, err, want)
		}
	}
	onMain("on main", u.main, true)
	onMain("off main", u.loose, false)
	git(t, w, u.dir, "reset", "-q", "--hard", u.loose)
	onMain("main moved to it", u.loose, true)
	onMain("main moved off it", u.main, false)
	must(t, os.Rename(u.dir, u.dir+".away"))
	for _, theirs := range []string{"", "v1", u.loose, u.main[:12]} {
		if got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: theirs}); err == nil || got.Dir != "" {
			t.Errorf("%q with upstream away: %+v %v", theirs, got, err)
		}
	}
	if dir, present, err := CloneFind(w, w.Root); err != nil || !present || dir != cloneIn(w.Root) {
		t.Errorf("CloneFind with upstream away: %q %v %v", dir, present, err)
	}
}

// Several at once, making the clone and then fetching into it, under the lock: each is answered, with a whole clone, and there is one. Without
// the lock nothing promises that: whoever makes a clone first removes what others have half made.
func TestCloneFetchTogether(t *testing.T) {
	t.Run("locked", func(t *testing.T) {
		basetest.Beside(t)
		w, _ := basetest.World(t, basetest.Installed())
		u := newUpstream(t, w)
		answered, locks := 0, atomic.Int32{} // a race alone would show a missing lock only now and then
		for round := 0; round < 2; round++ {
			var wait sync.WaitGroup
			var mu sync.Mutex
			for i := 0; i < 4; i++ {
				wait.Add(1)
				go func() {
					defer wait.Done()
					q := w
					q.Pid = 100000 + i // each a process of its own, as far as its names go
					lock := base.OSLock(os.Getpid(), base.OSAlive)
					q.Lock = func(s base.LockSpec) (func(), error) {
						if filepath.Base(s.Dir) == cloneLock {
							locks.Add(1)
						}
						return lock(s)
					}
					got, err := CloneFetch(q, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: u.loose, Refs: []string{u.first}})
					if err != nil {
						t.Errorf("round %d: %v", round, err)
					} else {
						mu.Lock()
						answered++
						mu.Unlock()
						if text, present, err := DistOpen(w, got.Dir).Show(got.Theirs, "VERSION"); err != nil || !present || string(text) != "loose" {
							t.Errorf("the clone answered with is not whole: %q %v %v", text, present, err)
						}
					}
				}()
			}
			wait.Wait()
		}
		if answered != 8 || locks.Load() != 8 {
			t.Errorf("%d of 8 were answered, and %d took the lock", answered, locks.Load())
		}
		t.Logf("%d of 8 were answered", answered)
		if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir}); err != nil {
			t.Errorf("afterwards: %v", err)
		}
		inside, _ := filepath.Glob(cloneIn(w.Root) + "/" + clonePart + "*")
		if len(inside) != 0 {
			t.Errorf("a clone was moved into the clone: %v", inside)
		}
	})
}

// Nothing git starts for a pull can ask a person anything.
func TestCloneAsksNobody(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	u := newUpstream(t, w)
	run, network := w.Run, 0
	check := func(ssh string) {
		network = 0
		w.Run = func(cmd base.Cmd) base.Out {
			line := " " + strings.Join(cmd.Argv, " ") + " "
			if strings.Contains(line, " fetch ") || strings.Contains(line, " clone ") {
				network++
				env := "\n" + strings.Join(cmd.Env, "\n") + "\n"
				if !strings.Contains(env, "\nGIT_TERMINAL_PROMPT=0\n") || !strings.Contains(env, "\nGIT_ASKPASS=\n") || strings.Contains(env, "BatchMode=yes") != (ssh == "") || cmd.Timeout == 0 {
					t.Errorf("GIT_SSH_COMMAND=%q: %s ran with %q and the limit %v", ssh, line, cmd.Env, cmd.Timeout)
				}
			}
			return run(cmd)
		}
		if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir, Theirs: "v1"}); err != nil {
			t.Error(err)
		}
		if network < 2 {
			t.Errorf("%d calls went to upstream: the check saw nothing", network)
		}
	}
	check("")
	c.SetEnv("GIT_SSH_COMMAND", "ssh -i key")
	check("ssh -i key")
	for said, want := range map[string]bool{"fatal: could not read Username for 'https://x': terminal prompts disabled": true, "git@x: Permission denied (publickey).": true,
		"ERROR: Repository not found.": true, "fatal: unable to access 'x': Could not resolve host: x": false, "": false} {
		if cloneSignIn(said) != want {
			t.Errorf("%q names a failed sign-in: %v", said, !want)
		}
	}
}

func TestClonePlace(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	c := &cloneRepo{w: w}
	for _, row := range []struct {
		a, b string
		same bool
	}{{"https://h/r", "https://h/r.git", true}, {"https://h/r/", "https://h/r.git/", true}, {"git@h:o/r.git", "git@h:o/r", true}, {"https://h/r", "https://h/R", false},
		{"https://h/r", "http://h/r", false}, {"/nowhere/r", "file:///nowhere/r.git", true}, {"/nowhere/r", "/nowhere/s", false}} {
		a, err := c.place(row.a)
		must(t, err)
		b, err := c.place(row.b)
		must(t, err)
		if (a == b) != row.same {
			t.Errorf("%s and %s: %q and %q", row.a, row.b, a, b)
		}
	}
}

// A tag or a branch is what upstream has under that name now: never the copy an earlier fetch left in the clone.
func TestCloneRefsAreUpstreams(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	u := newUpstreamToChange(t, basetest.BetweenRuns)
	git(t, w, u.dir, "tag", "onmain", u.first)
	fetch := func(w base.World, ref string) (string, error) {
		got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: ref})
		return got.Theirs, err
	}
	if _, err := fetch(w, ""); err != nil {
		t.Fatal(err)
	}
	if refs := git(t, w, cloneIn(w.Root), "for-each-ref", "--format=%(refname)"); refs != cloneHead {
		t.Errorf("a new clone holds more than main: %q", refs)
	}
	names := []string{"v1", "refs/tags/v1", "side", "refs/heads/side", "origin/side", "side~0"}
	for _, ref := range names {
		if _, err := fetch(w, ref); err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
	}
	// A name of upstream's stays out of the clone, where it would stand in the way of a later one.
	if refs := git(t, w, cloneIn(w.Root), "for-each-ref", "--format=%(refname)", "refs/heads", "refs/tags"); refs != cloneHead {
		t.Errorf("the clone holds names of upstream: %q", refs)
	}
	git(t, w, u.dir, "branch", "-m", "side", "side/two")
	git(t, w, u.dir, "tag", "rel@2", u.main)
	for ref, want := range map[string]string{"side/two": u.branch, "rel@2": u.main, "onmain": u.first, "rel@2~1": git(t, w, u.dir, "rev-parse", "rel@2~1"), "main~1": git(t, w, u.dir, "rev-parse", "main~1")} {
		if id, err := fetch(w, ref); err != nil || id != want {
			t.Errorf("%s: %q %v, want %s", ref, id, err, want)
		}
	}
	git(t, w, u.dir, "branch", "-m", "side/two", "side")
	// Moved upstream, and the fetch of it is cut off.
	git(t, w, u.dir, "tag", "-f", "v1", u.loose)
	git(t, w, u.dir, "branch", "-f", "side", u.first)
	for _, call := range []string{"ls-remote", "fetch"} {
		cut := w
		cut.Run = func(cmd base.Cmd) base.Out {
			line := strings.Join(cmd.Argv, " ")
			if strings.Contains(line, " "+call+" ") && !strings.Contains(line, cloneHead) {
				return base.Out{Exit: 128, Stderr: []byte("fatal: could not read Username for 'https://h': terminal prompts disabled\n")}
			}
			return w.Run(cmd)
		}
		for _, ref := range names {
			if id, err := fetch(cut, ref); err == nil || id != "" || !strings.Contains(err.Error(), "signing in") {
				t.Errorf("%s with its %s cut off: %q %v", ref, call, id, err)
			}
		}
	}
	for ref, want := range map[string]string{"v1": u.loose, "side": u.first, "side~0": u.first} {
		if id, err := fetch(w, ref); err != nil || id != want {
			t.Errorf("%s moved: %q %v, want %s", ref, id, err, want)
		}
	}
	// Of a tag and a branch of one name the tag is meant, and a full name means itself.
	git(t, w, u.dir, "branch", "v1", u.first)
	git(t, w, u.dir, "tag", "side", u.loose)
	for ref, want := range map[string]string{"v1": u.loose, "refs/heads/v1": u.first, "side": u.loose, "origin/side": u.first, "refs/tags/side~0": u.loose} {
		if id, err := fetch(w, ref); err != nil || id != want {
			t.Errorf("%s of two: %q %v, want %s", ref, id, err, want)
		}
	}
	// The tag is deleted upstream and still in the clone: the branch is meant now.
	git(t, w, u.dir, "tag", "-d", "side")
	for _, ref := range []string{"side", "side~0"} {
		if id, err := fetch(w, ref); err != nil || id != u.first {
			t.Errorf("%s with its tag gone: %q %v, want %s", ref, id, err, u.first)
		}
	}
	// Deleted upstream.
	git(t, w, u.dir, "tag", "-d", "v1")
	git(t, w, u.dir, "branch", "-D", "v1", "side")
	for ref, says := range map[string]string{"v1": "no tag and no branch", "refs/tags/v1": "no tag and no branch", "side": "no tag and no branch", "refs/heads/side": "no tag and no branch",
		"origin/side": "no tag and no branch", "side~0": "no tag and no branch", ":/1": "no name of a commit", "~1": "no name of a commit", "abcdef0": "the start of an id cannot be fetched"} {
		if id, err := fetch(w, ref); err == nil || id != "" || !strings.Contains(err.Error(), says) {
			t.Errorf("%s is not there: %q %v", ref, id, err)
		}
	}
	git(t, w, cloneIn(w.Root), "config", "core.bare", "false")
	if _, err := fetch(w, ""); err == nil || !strings.Contains(err.Error(), "not a bare git repository") {
		t.Errorf("a clone that is no longer bare: %v", err)
	}
}

func TestCloneRefusesAColon(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	u := newUpstream(t, w)
	project := filepath.Join(filepath.Dir(w.Root), "a:b")
	basetest.EmptyAt(t, w, project)
	if _, err := CloneFetch(w, CloneSpec{Project: project, Upstream: u.url}); err == nil || !strings.Contains(err.Error(), "colon") {
		t.Errorf("a project whose path has a colon: %v", err)
	}
	if left, _ := filepath.Glob(project + "/.git/ai-dlc*"); len(left) != 0 {
		t.Errorf("it left %v", left)
	}
	// An upstream given from where the caller stands, that is there only with .git at its end.
	must(t, os.Rename(u.dir, filepath.Join(filepath.Dir(w.Root), "far.git")))
	if got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: "../far"}); err != nil || got.Theirs != u.main {
		t.Errorf("an upstream beside the project: %+v %v", got, err)
	}
}

// A command that cannot be started is told as that, whichever it is: nothing is said of the clone, no other command is
// run after it, and the clone stays as it was. A time limit is another matter: that command did run.
func TestCloneCommandNotStarted(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	u := newUpstream(t, w)
	git(t, w, w.Root, "config", "core.sshCommand", "my-ssh")
	why := errors.New("resource temporarily unavailable")
	at := cloneIn(w.Root)
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url})
	must(t, err)
	fresh := keptTree(t, at) // each call begins from a clone that holds main alone
	for _, row := range []struct {
		name   string
		theirs string
		first  bool // no clone yet
		calls  int  // at least
	}{
		{"main", "", false, 9}, {"a tag", "v1", false, 12}, {"a branch", "side", false, 12}, {"an id to fetch", u.loose, false, 12},
		{"the start of an id", u.main[:9], false, 9}, {"a commit before main", "main~1", false, 10}, {"the first clone", "", true, 9},
	} {
		for i := 1; ; i++ {
			must(t, os.RemoveAll(at))
			spec := CloneSpec{Project: w.Root, Upstream: u.url}
			if !row.first {
				layTree(t, at, fresh)
			}
			spec.Theirs = row.theirs
			n, after, hit := 0, 0, ""
			x := w
			x.Run = func(c base.Cmd) base.Out {
				if hit != "" && c.Argv[0] != "rm" {
					after++
				}
				if n++; n == i {
					hit = c.Argv[0]
					return base.Out{Exit: -1, Err: why}
				}
				return w.Run(c)
			}
			got, err := CloneFetch(x, spec)
			if hit == "" {
				if err != nil || i <= row.calls {
					t.Errorf("%s: with every command started, %d calls: %v", row.name, i-1, err)
				}
				break
			}
			var stop *CloneStop
			if !errors.As(err, &stop) || !strings.HasPrefix(stop.Cause, hit+" could not be started") || !strings.Contains(stop.Cause, why.Error()) || stop.Remedy != "run this again" || got.Dir != "" || after != 0 {
				t.Errorf("%s, call %d: %+v, %v; %d commands after it", row.name, i, got, err, after)
			}
			if _, err := os.Lstat(at); !row.first && err != nil {
				t.Errorf("%s, call %d: the clone is gone: %v", row.name, i, err)
			}
		}
	}
	slow := w
	slow.Run = func(c base.Cmd) base.Out {
		if c.Timeout > 0 {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return w.Run(c)
	}
	if _, err := CloneFetch(slow, CloneSpec{Project: w.Root, Upstream: u.url}); err == nil || !strings.Contains(err.Error(), "can be reached") {
		t.Errorf("a time limit: %v", err)
	}
	none := w
	none.Run = func(base.Cmd) base.Out { return base.Out{Exit: -1, Err: why} }
	if dir, present, err := CloneFind(none, w.Root); err == nil || !strings.Contains(err.Error(), "git could not be started") || present || dir != "" {
		t.Errorf("CloneFind: %q %v %v", dir, present, err)
	}
}
