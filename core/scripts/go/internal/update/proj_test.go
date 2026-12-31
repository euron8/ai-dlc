package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func openProj(t *testing.T, opts ...basetest.Option) (base.World, Proj) {
	t.Helper()
	w, _ := basetest.World(t, append([]basetest.Option{basetest.Installed()}, opts...)...)
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	return w, p
}

// openProjToChange is openProj for a test that then changes the project with git.
func openProjToChange(t *testing.T, why basetest.WhyChange) (base.World, Proj) {
	t.Helper()
	w, _ := basetest.WorldToChange(t, why, basetest.Installed())
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	return w, p
}

// A name that could leave the project is refused by every reader, and never called absent.
func TestProjRefusesAPathThatLeaves(t *testing.T) {
	basetest.Beside(t)
	_, p := openProj(t)
	put(t, p.Root(), "a/f", "x")
	readers := map[string]func(string) error{
		"Path":  func(s string) error { _, err := p.Path(s); return err },
		"Stat":  func(s string) error { _, _, err := p.Stat(s); return err },
		"Lstat": func(s string) error { _, _, err := p.Lstat(s); return err },
		"Read":  func(s string) error { _, _, err := p.Read(s); return err },
		"Hash":  func(s string) error { _, _, err := p.Hash(s); return err },
		"Walk":  func(s string) error { _, _, err := p.Walk(s); return err },
		"Dirs":  func(s string) error { _, _, err := p.Dirs(s); return err },
	}
	for name, read := range readers {
		for _, bad := range []string{"", "/", "/a/f", "..", "../a", "a/..", "a/../a/f", "a\x00"} {
			if read(bad) == nil {
				t.Errorf("%s took %q", name, bad)
			}
		}
		for _, near := range []string{"..a", "a..", "a/..f", "none/there"} {
			if err := read(near); err != nil {
				t.Errorf("%s refused %q: %v", name, near, err)
			}
		}
	}
	if err := (Proj{}).Git(nil, "version").Err; err == nil {
		t.Error("a project that was not opened ran git")
	}
}

func TestProjReads(t *testing.T) {
	basetest.Beside(t)
	w, p := openProj(t)
	r := p.Root()
	put(t, r, "a/f", "x\n")
	put(t, r, "a/.dot/g", "")
	put(t, r, "a/sub/h é", "h")
	put(t, r, "a-b", "beside")
	put(t, r, "far/k", "k")
	must(t, os.Symlink("../far", filepath.Join(r, "a/tofar")))
	must(t, os.Symlink("nowhere", filepath.Join(r, "a/tonothing")))
	must(t, os.Symlink("f", filepath.Join(r, "a/tof")))

	if got, present, err := p.Read("a/f"); err != nil || !present || string(got) != "x\n" {
		t.Errorf("Read: %q %v %v", got, present, err)
	}
	if got, present, err := p.Read("a/.dot/g"); err != nil || !present || len(got) != 0 {
		t.Errorf("Read of an empty file: %q %v %v", got, present, err)
	}
	for _, absent := range []string{"nope", "a/f/under", "a/tonothing"} {
		if _, present, err := p.Read(absent); err != nil || present {
			t.Errorf("Read %s: %v %v", absent, present, err)
		}
	}
	must(t, os.Symlink("/dev/null", filepath.Join(r, "far/device")))
	for _, not := range []string{"a", "far/device"} {
		if _, present, err := p.Read(not); err == nil || present {
			t.Errorf("Read of %s, no plain file: %v %v", not, present, err)
		}
	}
	if info, present, err := p.Lstat("a/tonothing"); err != nil || !present || !info.IsLink {
		t.Errorf("Lstat of a link to nothing: %v %v %v", info, present, err)
	}
	for _, f := range []string{"a/f", "a/.dot/g", "a/sub/h é"} {
		want := git(t, w, r, "hash-object", "--no-filters", "--", f)
		if got, _, err := p.Hash(f); err != nil || got != want {
			t.Errorf("Hash %s: %s %v; git says %s", f, got, err, want)
		}
	}
	put(t, r, "a/sub-x", "x") // by its bytes it comes ahead of what is in a/sub
	if _, _, err := p.Read("a/sub"); err == nil || !strings.Contains(err.Error(), "is not a plain file") {
		t.Errorf("Read of a directory: %v", err)
	}
	for rel, want := range map[string]string{"a": "a/.dot/g|a/f|a/sub-x|a/sub/h é", "a/": "a/.dot/g|a/f|a/sub-x|a/sub/h é", "a/f": "a/f", "a/tofar": ""} {
		got, present, err := p.Walk(rel)
		if err != nil || !present || strings.Join(got, "|") != want {
			t.Errorf("Walk %s: %q %v %v; want %s", rel, got, present, err, want)
		}
	}
	if _, present, err := p.Walk("nope"); err != nil || present {
		t.Errorf("Walk of nothing: %v %v", present, err)
	}
	if got, present, err := p.Dirs("a"); err != nil || !present || strings.Join(got, "|") != "a/sub|a/tofar" {
		t.Errorf("Dirs: %q %v %v", got, present, err)
	}
	for _, not := range []string{"nope", "a/f"} {
		if _, present, err := p.Dirs(not); err != nil || present {
			t.Errorf("Dirs %s: %v %v", not, present, err)
		}
	}
	// A directory that may not be listed fails the walk whole.
	if os.Getuid() != 0 {
		must(t, os.Chmod(filepath.Join(r, "a/sub"), 0o000))
		if got, present, err := p.Walk("a"); err == nil || present || got != nil {
			t.Errorf("a walk that could not list a directory answered %q %v", got, present)
		}
		if got, present, err := p.Dirs("a/sub"); err == nil || present || got != nil {
			t.Errorf("Dirs of a directory that is shut: %q %v %v", got, present, err)
		}
		// What is in it is neither there nor absent.
		for what, look := range map[string]func(string) (base.Info, bool, error){"Stat": p.Stat, "Lstat": p.Lstat} {
			if _, present, err := look("a/sub/nope"); err == nil || present {
				t.Errorf("%s in a directory that is shut: %v %v", what, present, err)
			}
		}
		must(t, os.Chmod(filepath.Join(r, "a/sub"), 0o755))
	}
	if _, err := ProjOpen(w, filepath.Join(r, "a/f")); err == nil {
		t.Error("ProjOpen took a file")
	}
	if _, err := ProjOpen(w, ""); err == nil {
		t.Error("ProjOpen took no name")
	}
}

func TestProjAsksGit(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OtherChange("a loose object of its own commit is moved aside, and a prepared copy holds its objects packed"), basetest.Installed())
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	r := p.Root()
	put(t, r, "a/f é", "committed")
	if _, present, err := p.Head("a/f é"); err == nil || present {
		t.Errorf("Head with no commit: %v %v", present, err)
	}
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "one")
	put(t, r, "a/f é", "moved")
	put(t, r, "a/new", "new")
	want := git(t, w, r, "rev-parse", "HEAD:a/f é")
	if got, present, err := p.Head("a/f é"); err != nil || !present || got != want {
		t.Errorf("Head: %s %v %v; want %s", got, present, err, want)
	}
	for _, absent := range []string{"a/new", "nope", "a//f é", "a/f é/", ":(glob)a/*"} {
		if got, present, err := p.Head(absent); err != nil || present {
			t.Errorf("Head %q: %s %v %v", absent, got, present, err)
		}
	}
	aside(t, object(r, git(t, w, r, "rev-parse", "HEAD:a")), func() {
		if _, _, err := p.Head("a/f é"); err == nil {
			t.Error("Head answered with a directory's object gone")
		}
	})
	aside(t, object(r, want), func() {
		if _, _, err := p.Head("a/f é"); err == nil {
			t.Error("Head answered with the file's object gone")
		}
	})
	// A linked worktree is a shape: the one that ownRepositories has, and only reads are asked of it.
	lw, _, places := ownRepositories.ReadOnly(t)
	first, err := ProjOpen(lw, lw.Root)
	must(t, err)
	p2, err := ProjOpen(lw, places["linked"])
	must(t, err)
	own, err := p2.GitDir()
	must(t, err)
	shared, err := p2.CommonDir()
	must(t, err)
	if own != filepath.Join(lw.Root, ".git/worktrees/linked") || shared != filepath.Join(lw.Root, ".git") {
		t.Errorf("a second worktree: own %s, shared %s", own, shared)
	}
	if own, err := first.GitDir(); err != nil || own != filepath.Join(lw.Root, ".git") {
		t.Errorf("the first worktree: %s %v", own, err)
	}
	if out := p.Run(base.Cmd{Dir: "/", Argv: []string{"pwd", "-P"}}); strings.TrimSpace(string(out.Stdout)) != r {
		t.Errorf("Run ran in %q", out.Stdout)
	}
}

// inheriting is w for a caller with these variables too: w says they are set, and one reaches a command that does not
// unset it. The test kit itself hands on no git variable.
func inheriting(w base.World, vars ...string) base.World {
	run, env, has := w.Run, w.Env, w.EnvSet
	given := map[string]string{}
	for _, kv := range vars {
		name, value, _ := strings.Cut(kv, "=")
		given[name] = value
	}
	w.Env = func(n string) string {
		if v, ok := given[n]; ok {
			return v
		}
		return env(n)
	}
	w.HasEnv = func(n string) bool { _, ok := given[n]; return ok || has(n) }
	w.Run = func(cmd base.Cmd) base.Out {
		var add []string
		for _, kv := range vars {
			name, _, _ := strings.Cut(kv, "=")
			dropped := false
			for _, u := range cmd.Unset {
				dropped = dropped || u == name
			}
			if !dropped {
				add = append(add, kv)
			}
		}
		cmd.Env = append(add, cmd.Env...)
		return run(cmd)
	}
	return w
}

// dated is w with one date for every commit its git makes, so that the ids are the same on every run.
func dated(w base.World) base.World {
	return inheriting(w, "GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
}

// A caller whose GIT_DIR is not the project's is told so by OwnGit, and no other git call follows one: not the project's, not the release's, not the
// clone's.
func TestInheritedGitVariables(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	u := newUpstream(t, w)
	other := filepath.Join(filepath.Dir(w.Root), "other")
	basetest.EmptyAtToChange(t, w, other, basetest.OnlyThisTest)
	want := map[string]string{}
	for _, dir := range []string{w.Root, other} {
		put(t, dir, "f", dir)
		git(t, w, dir, "add", "-A")
		git(t, w, dir, "commit", "-qm", "one")
		want[dir] = git(t, w, dir, "rev-parse", "HEAD:f")
	}
	elsewhere := []string{"GIT_INDEX_FILE=" + other + "/.git/index", "GIT_OBJECT_DIRECTORY=" + other + "/.git/objects", "GIT_WORK_TREE=" + other}
	for _, row := range []struct {
		dir string
		ok  bool
	}{{other + "/.git", false}, {other + "/nowhere", false}, {"", false}, {w.Root + "/.git", true}, {".git", true}} {
		w := inheriting(w, append([]string{"GIT_DIR=" + row.dir}, elsewhere...)...)
		p, err := ProjOpen(w, w.Root)
		must(t, err)
		if dir, err := p.OwnGit(); (err == nil) != row.ok || (dir == filepath.Join(w.Root, ".git")) != row.ok || err != nil && (!strings.Contains(err.Error(), "GIT_DIR") || !strings.Contains(err.Error(), w.Root+"/.git")) {
			t.Errorf("GIT_DIR=%s: OwnGit %q %v", row.dir, dir, err)
		}
		// Past that question, no git call here follows the variable.
		if got, _, err := p.Head("f"); err != nil || got != want[w.Root] {
			t.Errorf("GIT_DIR=%s: Head %s %v, want %s", row.dir, got, err, want[w.Root])
		}
		if got, _, err := DistOpen(w, w.Root).Blob("HEAD", "f"); err != nil || got != want[w.Root] {
			t.Errorf("GIT_DIR=%s: a release %s %v, want %s", row.dir, got, err, want[w.Root])
		}
		got, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.url, Theirs: "v1"})
		var stop *CloneStop
		if row.ok && (err != nil || got.Theirs != u.tag || got.Dir != cloneIn(w.Root)) || !row.ok && (!errors.As(err, &stop) || got.Dir != "") {
			t.Errorf("GIT_DIR=%s: CloneFetch %+v %v", row.dir, got, err)
		}
	}
	control := inheriting(w, "GIT_DIR="+other+"/.git", "GIT_WORK_TREE="+other)
	if out := base.Git(control, w.Root, "rev-parse", "HEAD:f"); strings.TrimSpace(string(out.Stdout)) != want[other] {
		t.Fatalf("the control: git alone was to answer from the other repository, and said %s %s", out.Stdout, out.Stderr)
	}
	if left, _ := filepath.Glob(other + "/.git/ai-dlc*"); len(left) != 0 {
		t.Errorf("the other repository got %v", left)
	}
}

// One opening of a project finds its git directory once. The guard on the caller's GIT_DIR judges anew each time all the same.
func TestProjFindsItsGitDirectoryOnce(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	asks, value, has := 0, "", false
	run, env, hasEnv := w.Run, w.Env, w.EnvSet
	w.Env = func(n string) string {
		if n == "GIT_DIR" {
			return value
		}
		return env(n)
	}
	w.HasEnv = func(n string) bool { return n == "GIT_DIR" && has || n != "GIT_DIR" && hasEnv(n) }
	w.Run = func(c base.Cmd) base.Out {
		asks++
		if has && !slices.Contains(c.Unset, "GIT_DIR") {
			c.Env = append([]string{"GIT_DIR=" + value}, c.Env...)
		}
		return run(c)
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	for range 3 {
		if at, err := p.GitDir(); err != nil || at != w.Root+"/.git" {
			t.Errorf("%q %v", at, err)
		}
	}
	if asks != 1 {
		t.Errorf("git was asked %d times", asks)
	}
	if _, err := p.OwnGit(); err != nil {
		t.Errorf("no GIT_DIR: %v", err)
	}
	has, value = true, w.Root+"/nowhere" // the environment changes inside one command
	if at, err := p.OwnGit(); err == nil || !strings.Contains(err.Error(), "names no git repository") {
		t.Errorf("a wrong GIT_DIR after a right answer: %q %v", at, err)
	}
	value = w.Root + "/.git"
	if at, err := p.OwnGit(); err != nil || at != w.Root+"/.git" {
		t.Errorf("a right one after a wrong one: %q %v", at, err)
	}
}

// An opening handed on keeps what it found: the git directory and the blobs read by id. One of another project, or none, keeps
// nothing, and a blob that was not there is looked for again.
func TestProjSharedKeepsWhatWasFound(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	other, _ := basetest.World(t, basetest.Installed())
	var asked []string
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		asked = append(asked, strings.Join(c.Argv[1:], " "))
		return run(c)
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	_, err = p.OwnGit()
	must(t, err)
	const absent = "257cc5642cb1a054f08cc83f2d943e56fd3ebe99" // the blob "foo\n"
	if _, err := ovrBlob(p, absent); err == nil {
		t.Error("a blob nobody stored was read")
	}
	id, err := ovrStore(p, []byte("foo\n"))
	must(t, err)
	for _, x := range []struct {
		name string
		had  Proj
		root string
		dir  string
		asks int
	}{
		{"the same project", p, w.Root, w.Root + "/.git", 1}, // the blob, for the first time
		{"the same project again", p, w.Root, w.Root + "/.git", 0},
		{"by another name", p, w.Root + "/.", w.Root + "/.git", 0},
		{"no opening", Proj{}, w.Root, w.Root + "/.git", 2},
		{"another project", p, other.Root, other.Root + "/.git", 1},
	} {
		asked = nil
		q, err := projShared(w, x.had, x.root)
		must(t, err)
		if at, err := q.OwnGit(); err != nil || at != x.dir {
			t.Errorf("%s: %q %v", x.name, at, err)
		}
		if x.root != other.Root {
			if data, err := ovrBlob(q, id); err != nil || string(data) != "foo\n" {
				t.Errorf("%s: %q %v", x.name, data, err)
			}
		}
		if len(asked) != x.asks {
			t.Errorf("%s: git was asked %d times, want %d: %q", x.name, len(asked), x.asks, asked)
		}
	}
}

// Where the git directory is holds until something runs that may have moved it. A command that is not known ends it.
func TestProjForgetsWhereItIs(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	run, asks := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--absolute-git-dir") {
			asks++
			return run(c)
		}
		return base.Out{} // what is asked here is only whether it ends the answer
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	q, err := projShared(w, p, w.Root)
	must(t, err)
	for line, ends := range map[string]bool{
		"git rev-parse HEAD": false, "git hash-object -w --stdin": false, "git --no-optional-locks -c a.b=c ls-files -z": false, "git -C sub cat-file blob x": false, "bash -n -c x": false,
		"git checkout -q -b x": true, "git status": true, "git --no-pager diff --quiet": true, "git hash-object --stdin --path=a": true, "git --literal-pathspecs commit -q": true, "git -c status push": true, "git worktree list": true,
		"git hook run pre-push": true, "git": true, "git --version": true, "git --git-dir status push": true, "git no-such": true, "bash -c x": true, ".git/hooks/pre-push": true,
	} {
		_, err := p.GitDir()
		must(t, err)
		q.Run(base.Cmd{Argv: strings.Fields(line)}) // by another holder of the same opening
		asks = 0
		if at, err := p.GitDir(); err != nil || at != w.Root+"/.git" || (asks == 1) != ends {
			t.Errorf("after %q: %q %v, asked %d times, want again: %v", line, at, err, asks, ends)
		}
	}
}

// A question that failed is asked again by the next one who needs it.
func TestFailuresAreAskedAgain(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	run, fails := k.w.Run, 0
	w := k.w
	w.Run = func(c base.Cmd) base.Out {
		if fails > 0 && c.Dir == k.w.Root && slices.Contains(c.Argv, "--verify") {
			fails--
			return base.Out{Exit: 3}
		}
		return run(c)
	}
	proj, err := ProjOpen(w, w.Root)
	must(t, err)
	k.at(k.from, k.b)
	k.commit()
	l := classifyLayerOpen(ClassifyRefs{Dist: k.r.Dist, Proj: proj, Base: k.b, Theirs: k.th}, "x")
	own := strings.TrimSpace(git(t, k.w, k.w.Root, "rev-parse", "HEAD"))
	fails = 1
	if b, ok := l.commit(own); !ok || b.Project || b.Unasked == "" {
		t.Errorf("a git that failed: %+v %v", b, ok)
	}
	if b, ok := l.commit(own); !ok || !b.Project || b.Unasked != "" || l.in.Bases[own] != b {
		t.Errorf("asked again: %+v %v, kept %+v", b, ok, l.in.Bases[own])
	}
}

// A program of a release that an update starts in the project may run what the project recorded: it ends what GitDir found.
func TestProgramsOfAReleaseEndWhereItIs(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	must(t, os.MkdirAll(filepath.Join(k.w.Root, record.OutputName), 0o755))
	run, w, asks := k.w.Run, k.w, 0
	started := false
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--absolute-git-dir") {
			asks++
		}
		if c.Argv[0] == "stand-in" {
			started = true
			return base.Out{}
		}
		return run(c)
	}
	proj, err := ProjOpen(w, w.Root)
	must(t, err)
	refs := ClassifyRefs{Dist: k.r.Dist, Proj: proj, Base: k.b, Theirs: k.th}
	in := Incoming{Launch: "stand-in", Dir: t.TempDir()}
	for _, x := range []struct {
		name   string
		starts bool
		do     func()
	}{
		{"the derivations", true, func() { _, _, _ = applyDeriveRun(w, refs, in, ClassifyJoined{}, false) }},
		{"the judgement after an apply", true, func() { _ = (&applyPull{w: w, refs: refs}).after(in) }},
		{"the hook check", false, func() { reportHookCheck(w, refs) }},
		{"the rules of both releases", false, func() { ClassifyPredicates(w, refs) }},
	} {
		_, err := proj.GitDir()
		must(t, err)
		started = false
		x.do()
		if x.starts && !started {
			t.Errorf("%s: nothing was started", x.name)
		}
		asks = 0
		if at, err := proj.GitDir(); err != nil || at != w.Root+"/.git" || asks != 1 {
			t.Errorf("after %s: %q %v, asked %d times, want once", x.name, at, err, asks)
		}
	}
}

// startsOf is w with each git that is started through it noted, and how many of them end in the words given: a directory, a space
// and the command line. The count may be taken after the verb has run.
func startsOf(w base.World) (base.World, func(end string) int) {
	var mu sync.Mutex
	var lines []string
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "git" {
			mu.Lock()
			lines = append(lines, c.Dir+" "+strings.Join(c.Argv, " "))
			mu.Unlock()
		}
		return run(c)
	}
	return w, func(end string) (n int) {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range lines {
			if strings.HasSuffix(l, end) {
				n++
			}
		}
		return n
	}
}

// placedOnce holds a verb that opened the project and the project's clone to one question for each of the project's two git directories.
func placedOnce(t *testing.T, project string, count func(string) int) {
	t.Helper()
	for _, flag := range []string{"--absolute-git-dir", "--git-common-dir"} {
		if n := count(project + " git rev-parse " + flag); n != 1 {
			t.Errorf("rev-parse %s was started %d times in the project, want once", flag, n)
		}
	}
}

// The directory that the worktrees share is asked for once, under the rule of the git directory.
func TestProjAsksTheSharedDirectoryOnce(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	w, count := startsOf(w)
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	q, err := projShared(w, p, w.Root)
	must(t, err)
	asked := func(want int, when string) {
		t.Helper()
		for _, holder := range []Proj{p, q, p} {
			if at, err := holder.CommonDir(); err != nil || at != w.Root+"/.git" {
				t.Fatalf("%s: %q %v", when, at, err)
			}
		}
		if n := count(" git rev-parse --git-common-dir"); n != want {
			t.Errorf("%s: asked %d times, want %d", when, n, want)
		}
	}
	asked(1, "at first")
	q.Run(base.Cmd{Argv: []string{"git", "rev-parse", "HEAD"}})
	asked(1, "after a read")
	q.Run(base.Cmd{Argv: []string{"git", "status"}})
	asked(2, "after a command that may move it")
}
