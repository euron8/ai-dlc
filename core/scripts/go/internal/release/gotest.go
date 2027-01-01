package release

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// GoTestVerb runs Go tests of this module.
const GoTestVerb = "release go-test"

const (
	goTestWidth    = 2                      // packages at a time
	goTestLook     = 250 * time.Millisecond // between two looks at what runs
	goTestSilence  = 600 * time.Second      // a package that has written nothing for that long is stopped
	goTestQuit     = 30 * time.Second       // so long it may say where it stood and end what it started; basetest and basetest/share need less
	goTestCacheEnv = "AI_DLC_GO_CACHE"      // package basetest refuses a run that has none
	goTestAllEnv   = "AI_DLC_GO_TEST_ALL"   // 1: no pass is used, and every package runs
	goTestPlaceEnv = "AI_DLC_GO_TEST_PLACE" // where the tests make their files; package basetest reads it
)

func init() {
	base.Register(base.Verb{Name: GoTestVerb, Usage: "[-all] [-<go test flag>[=<value>]]... [<package>...]", Run: LeadGoTest})
}

type goTestEnd struct {
	pkg  string
	out  base.Out
	from time.Time // when it started
	wall time.Duration
}

// LeadGoTest runs each named package, or with none named each of the module, as a `go test -count=1 -p 1` of its own, two at a time, also
// while a push gate runs. A package whose tests passed and of which no input has changed since does not run (goPasses): a line says when it
// passed. With -all every package runs, and with a flag of go test or with base.ListMakersEnv too. A package that writes nothing for ten
// minutes is stopped and has failed, and so is one whose processes hold more memory than goHoldLimit (goTester.holds); one that does neither may take as
// long as it does. No run waits for another, and nothing limits how many the box has. What go printed goes out when its package has ended; the verb's own
// lines go to standard error. After the last package it trims Go's shared build cache (trimCache), which changes nothing of the answer.
//
// Exit 0: every package passed, now or before. Exit 1, Values "outcome": T1 a package failed. Exit 2: it could not run.
func LeadGoTest(w base.World, args []string) base.Result {
	return leadStep(w, GoTestVerb, func(d *leadDesk) (map[string]string, error) {
		flags, patterns, all, err := goTestAsk(args)
		if err != nil {
			return nil, err
		}
		t, err := newGoTester(d, goTestWidth, flags, all)
		if err != nil {
			return nil, err
		}
		t.listMakers()
		packages, err := goTestPackages(w, t.env, patterns)
		if err != nil {
			return nil, fmt.Errorf("%w (a flag and its value are one word: -run=TestX)", err)
		}
		t.plan(packages)
		t.useMemory()
		if err := t.all(); err != nil {
			return nil, err
		}
		t.sayEnd()
		t.tellTrim()
		return t.verdict()
	})
}

var errGoTestCache = fmt.Errorf("no place for the build cache: neither %s nor HOME is set", goTestCacheEnv)

func goTestModule(w base.World) string { return w.Root + "/core/scripts/go" }

// goTestPackages is the packages that go finds for the patterns, in its order; there is at least one.
func goTestPackages(w base.World, env, patterns []string) ([]string, error) {
	list := goTestWith(w, env, append([]string{"go", "list"}, patterns...)...)
	if list.Err != nil || list.Exit != 0 {
		return nil, fmt.Errorf("go list: exit %d %v: %s", list.Exit, list.Err, base.TrimSpaceC(string(list.Stderr)))
	}
	packages := base.FieldsAwk(string(list.Stdout))
	if len(packages) == 0 {
		return nil, fmt.Errorf("%s: no package", strings.Join(patterns, " "))
	}
	return packages, nil
}

// goTestPath is where every run finds its programs, whoever starts it: go, git, node, gh, jq and those of the system. It is written here
// alone. A program that is in none of these directories is not found, and what a session has before them on its own PATH is not used.
const goTestPath = "/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// goTestTrim is GOFLAGS for every go test. Without -trimpath the directory of a package is in the key of its compiled form, so each worktree
// would compile the module again and keep all of it in the shared cache. .githooks/pre-push gives its go the same after the caller's flags.
const goTestTrim = "GOFLAGS=-trimpath"

// goTestPlaces is the variables that only say where something lies: they are no input of a pass. Sessions have each a HOME of their own.
var goTestPlaces = []string{"HOME", "TMPDIR", "GOCACHE", goTestCacheEnv, goTestPlaceEnv, base.StartsFileEnv}

// goTestWhole is every variable that a go started here gets. Nothing else of the caller's reaches it, so that a test answers the same
// under every session and under the push hook. nil: there is no place for the build cache.
func goTestWhole(w base.World) []string {
	at := goTestCacheDir(w)
	if at == "" {
		return nil
	}
	if !strings.HasPrefix(at, "/") {
		at = w.Cwd + "/" + at // a test stands in its package's directory
	}
	env := []string{"PATH=" + goTestPath, "LANG=en_US.UTF-8", goTestTrim, "GOPROXY=off", "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", goTestCacheEnv + "=" + at}
	for _, name := range []string{"HOME", "TMPDIR", "GOCACHE"} {
		if value := w.Env(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	// Go says where its own cache is, for a test that has another HOME. When it does not, the variable stays as the caller has it.
	if out := goTestWith(w, env, "go", "env", "GOCACHE"); out.Err == nil && out.Exit == 0 && base.TrimSpaceC(string(out.Stdout)) != "" {
		env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "GOCACHE=") })
		env = append(env, "GOCACHE="+base.TrimSpaceC(string(out.Stdout)))
	}
	slices.Sort(env)
	return env
}

// goTestCmd is a command in the module with these variables and no other. A signal ends go at once and leaves its test program, which then
// ends the commands of its tests.
func goTestCmd(w base.World, env []string, argv ...string) base.Cmd {
	return base.Cmd{Dir: goTestModule(w), Argv: append(append([]string{"/usr/bin/env", "-i"}, env...), argv...), OwnGroup: true, EndsOwn: true}
}

// goTestWith runs goTestCmd.
func goTestWith(w base.World, env []string, argv ...string) base.Out {
	return goTestStarted(w.Run(goTestCmd(w, env, argv...)), argv[0])
}

// goTestStarted is what goTestCmd left, with env's own word for a program that does not start as the error it is.
func goTestStarted(out base.Out, program string) base.Out {
	if out.Err == nil && (out.Exit == 126 || out.Exit == 127) {
		out.Err = fmt.Errorf("%s does not start: %s", program, base.TrimSpaceC(string(out.Stderr)))
	}
	return out
}

// goTestRun runs the packages of queue, each as one command, no more than width at a time.
type goTestRun struct {
	*leadDesk
	start         func(pkg string) base.Out
	width         int
	queue, failed []string
	ends          chan goTestEnd
	running       int
	passed        int
	ended         func(goTestEnd) // called for each package that ended, one after another
	broken        error           // why the verb cannot go on: no package starts any more
	hold          func()          // as look, and before it: reads what the packages that run hold, and stops those that hold too much
	look          func()          // called again and again while packages run; nil: the tests have no volume in memory
}

// newGoTestRun is a run whose packages are started by start.
func newGoTestRun(d *leadDesk, queue []string, width int, start func(pkg string) base.Out) *goTestRun {
	return &goTestRun{leadDesk: d, queue: queue, width: width, start: start, ends: make(chan goTestEnd, width), ended: func(goTestEnd) {}}
}

func (r *goTestRun) tell(format string, a ...any) {
	fmt.Fprintf(r.W.Stderr, "%s: %s\n", r.Verb, base.ShownName(fmt.Sprintf(format, a...)))
}

// all runs them all; one that fails does not stop the rest. Its error is why they could not be run.
func (r *goTestRun) all() error {
	for {
		r.collect()
		for r.running < r.width && len(r.queue) > 0 && r.broken == nil {
			pkg := r.queue[0]
			r.queue = r.queue[1:]
			r.running++
			go func() {
				from := r.W.Now()
				out := r.start(pkg)
				r.ends <- goTestEnd{pkg, out, from, r.W.Now().Sub(from)}
			}()
		}
		if r.running == 0 {
			return r.broken
		}
		if r.hold != nil {
			r.hold()
		}
		if r.look != nil {
			r.look()
		}
		r.W.Sleep(goTestLook)
	}
}

// verdict is the verb's answer once all have run.
func (r *goTestRun) verdict() (map[string]string, error) {
	values := map[string]string{"passed": strconv.Itoa(r.passed)}
	if len(r.failed) > 0 {
		return values, leadRefuse("T1", fmt.Sprintf("%d package(s) failed", len(r.failed)), strings.Join(r.failed, " "), "")
	}
	return values, nil
}

// collect takes the ends that are there.
func (r *goTestRun) collect() {
	for {
		select {
		case e := <-r.ends:
			r.running--
			r.W.Stdout.Write(e.out.Stdout)
			r.W.Stderr.Write(e.out.Stderr)
			switch {
			case e.out.Err != nil:
				r.broken = fmt.Errorf("go test %s: %v", e.pkg, e.out.Err)
			case e.out.Exit != 0:
				r.failed = append(r.failed, e.pkg)
			default:
				r.passed++
			}
			r.ended(e)
		default:
			return
		}
	}
}

// goTester is a goTestRun of go test itself, for both verbs: it leaves out the packages with a pass that still holds, and keeps the passes
// of those that run.
type goTester struct {
	*goTestRun
	env, flags []string
	every      bool      // no pass is used
	bare       string    // why no pass is used or kept, when that is so from the start
	passes     *goPasses // nil: none is read or kept
	commit     string    // "" when it is not known
	aside      string    // the directory of what a run leaves for this verb, and the beginning of the names
	left       int       // packages that did not run
	told       func(e goTestEnd, starts *base.Starts)
	held       goHolds
}

// goTestLogs is the kinds of the logs that a run leaves: its own, and for a share of package update the one of the go test it starts.
var goTestLogs = []string{"log", "log.share"}

func newGoTester(d *leadDesk, width int, flags []string, every bool) (*goTester, error) {
	env := goTestWhole(d.W)
	if env == nil {
		return nil, errGoTestCache
	}
	t := &goTester{env: env, flags: flags, every: every || d.W.Env(goTestAllEnv) == "1", told: func(goTestEnd, *base.Starts) {}}
	if len(flags) > 0 {
		t.bare = "a flag of go test is given"
	}
	for _, kv := range env {
		if at, is := strings.CutPrefix(kv, goTestCacheEnv+"="); is {
			t.aside = fmt.Sprintf("%s/run-%d-", at, d.W.Pid)
		}
	}
	t.goTestRun = newGoTestRun(d, nil, width, t.goTest)
	t.ended = t.end
	return t, nil
}

func (t *goTester) file(pkg, kind string) string {
	return t.aside + strings.ReplaceAll(pkg, "/", "-") + "." + kind
}

// listMakers hands base.ListMakersEnv on when the caller has set it. The tests refuse less then, so no pass comes of it.
func (t *goTester) listMakers() {
	at := t.W.Env(base.ListMakersEnv)
	if at == "" {
		return
	}
	if !strings.HasPrefix(at, "/") {
		at = t.W.Cwd + "/" + at // a test stands in its package's directory
	}
	t.env, t.bare = append(t.env, base.ListMakersEnv+"="+at), base.ListMakersEnv+" is set"
}

// plan makes the queue: the packages without a pass that still holds. It says which do not run and why the others do.
func (t *goTester) plan(packages []string) {
	t.queue = packages
	if t.W.AtExit != nil { // a run that a signal stops leaves nothing: this runs when the groups of its commands are gone
		t.W.AtExit(func(base.World) { t.clear(packages) })
	}
	if t.bare != "" {
		t.tell("%s: every package runs, and no pass is kept", t.bare)
		return
	}
	commit, err := leadRepo{t.W, t.W.Root}.line("rev-parse", "HEAD")
	if err != nil {
		t.tell("the commit is not known: %v", err)
	}
	t.commit = commit
	if t.passes, err = newGoPasses(t.W, t.Common, t.env, packages, t.commit); err != nil {
		t.tell("every package runs, and no pass is kept: %v", err)
		return
	}
	repo, why, took := t.passes.look(), map[string]string{}, map[string]float64{}
	t.queue = nil
	for _, pkg := range packages {
		pass, last, because := repo.valid(pkg)
		if last != nil {
			took[pkg] = last.Wall
		}
		if pass != nil && !t.every {
			t.left++
			t.tell("does not run %s: it passed on %s with HEAD at %.12s, and nothing it rests on has changed", pkg, pass.When.Format("2006-01-02 15:04 UTC"), pass.Commit)
			continue
		}
		if t.every && goPassAlways[pkg] == "" {
			because = "every package is asked for"
		}
		t.queue, why[pkg] = append(t.queue, pkg), because
	}
	for _, line := range goPassSays(t.queue, why, len(packages)) {
		t.tell("%s", line)
	}
	if len(t.queue) > 0 {
		t.tell("%s", goPassCost(t.queue, took))
	}
}

// goTest is one package's go test. It has no limit on its time: it is stopped when it has written nothing for goTestSilence, or when it holds too
// much memory, and is then a package that failed, with Exit -1, which names the tests that had not ended. What its tests start and read is written down beside the
// build cache; where that cannot be, they run all the same and leave no pass. There too lies the
// directory for temporary files that go gets; where that cannot be made, go has the caller's. It is not GOTMPDIR, which package testing obeys
// too: a test's directory would not lie where basetest puts the others of its process.
func (t *goTester) goTest(pkg string) base.Out {
	argv := append(append([]string{"go"}, goTestWords...), goTestHanded(t.flags)...)
	argv, env := append(argv, pkg), slices.Clone(t.env)
	// What another run left at that name goes first, so that go does not write through a link. A place that is not there is not made.
	place, err := t.W.FS.Stat(t.aside[:strings.LastIndex(t.aside, "/")])
	if work := t.file(pkg, goTestWork); err == nil && place.IsDir && !goTestKeepsWork(t.flags) && t.dropWork(work) == nil && t.W.FS.Mkdir(work, 0o700) == nil {
		env = append(slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "TMPDIR=") }), "TMPDIR="+work)
	}
	if starts := t.file(pkg, "starts"); t.bare == "" && t.W.FS.WriteFile(starts, base.StartsHead(t.W.Root), 0o644) == nil {
		env = append(env, base.StartsFileEnv+"="+starts)
		argv = append(argv, "-args", "-test.testlogfile="+t.file(pkg, goTestLogs[0]))
	}
	var silent time.Time // since when it is being stopped
	c := goTestCmd(t.W, env, argv...)
	c.Idle, c.IdleQuit = goTestSilence, goTestQuit
	c.Alive = func() bool { silent = t.W.Now(); return false }
	run := t.held.begin(pkg)
	c.Started, c.Stop = run.started, run.halt
	out := t.W.Run(c)
	held, at := t.held.ended(run)
	// Only base knows what ended the command: one that was told to stop can have ended by itself first.
	idle, over := errors.Is(out.Err, base.ErrIdle), errors.Is(out.Err, base.ErrStopped)
	stopped, until := idle || over, time.Time{}
	switch {
	case idle:
		until = silent
	case over:
		until = at
	}
	said := goTestRead(out.Stdout, until)
	if stopped {
		out.Err, out.Exit = nil, -1
	}
	if events, every := goTestShows(t.flags); !events {
		out.Stdout = []byte(said.plain(out.Exit != 0, every))
	}
	if stopped {
		if n := len(out.Stdout); n > 0 && out.Stdout[n-1] != '\n' { // go ended within a line
			out.Stdout = append(out.Stdout, '\n')
		}
		if over {
			out.Stdout = append(out.Stdout, said.over(pkg, held)...)
		} else {
			out.Stdout = append(out.Stdout, said.silent(pkg, goTestSilence)...)
		}
	}
	return goTestStarted(out, argv[0])
}

// end takes what a package's run left, and keeps its pass.
func (t *goTester) end(e goTestEnd) {
	var starts *base.Starts
	if text, err := t.W.FS.ReadFile(t.file(e.pkg, "starts")); err == nil {
		if s, whole := base.ReadStarts(text); whole {
			starts = &s
		}
	}
	unread := t.held.unread(e.pkg)
	if t.passes != nil && e.out.Err == nil && e.out.Exit == 0 && unread {
		t.tell("the pass of %s is not kept: %v", e.pkg, errGoHoldUnread)
	} else if t.passes != nil && e.out.Err == nil && e.out.Exit == 0 {
		read := func(kind string) ([]byte, error) { return t.W.FS.ReadFile(t.file(e.pkg, kind)) }
		if err := t.passes.keep(e, starts, read); err != nil {
			t.tell("the pass of %s is not kept: %v", e.pkg, err)
		}
	}
	t.clear([]string{e.pkg})
	t.told(e, starts)
}

// clear removes what runs of these packages left for this verb.
func (t *goTester) clear(packages []string) {
	for _, pkg := range packages {
		for _, kind := range append([]string{"starts"}, goTestLogs...) {
			t.W.FS.Remove(t.file(pkg, kind))
		}
		if err := t.dropWork(t.file(pkg, goTestWork)); err != nil {
			t.tell("the temporary directory of %s stays: %v", pkg, err)
		}
	}
}

// dropWork removes a goTestWork directory of this run with all that is in it, and no other path.
func (t *goTester) dropWork(at string) error {
	if !goTestOwnWork(t.aside, at) {
		return fmt.Errorf("%s is not a temporary directory of this run", at)
	}
	return goTestRemove(t.W.FS, at)
}

// goTestRemove removes what is at a path, a directory with all that is in it and a link as a link. Nothing there is no error.
// What cannot be removed does not keep the rest.
func goTestRemove(files base.FS, at string) error {
	is, err := files.Lstat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if is.IsDir && !is.IsLink {
		names, err := files.ReadDir(at)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		var stay []error
		for _, name := range names {
			stay = append(stay, goTestRemove(files, at+"/"+name))
		}
		if err := errors.Join(stay...); err != nil {
			return err
		}
	}
	return files.Remove(at)
}

func (t *goTester) sayEnd() {
	t.tell("%d package(s) passed, %d failed, %d did not run for they passed before", t.passed, len(t.failed), t.left)
	t.sayHeld()
}

// verdict is the run's, with how many packages did not run.
func (t *goTester) verdict() (map[string]string, error) {
	values, err := t.goTestRun.verdict()
	values["unchanged"] = strconv.Itoa(t.left)
	return values, err
}

// goTestCacheDir is the directory of the programs built by core/scripts/go/launch: the one the caller has set, else launch's default.
// "": no HOME. It is not Go's own build cache.
func goTestCacheDir(w base.World) string {
	at := w.Env(goTestCacheEnv)
	if at == "" && w.Env("HOME") != "" {
		at = w.Env("HOME") + "/.cache/ai-dlc/go-build"
	}
	return at
}

// goTestEnv is what a receipt of the backlog gets, for it starts go test itself: the variable without which package basetest refuses a
// go test, and goTestTrim. None: no HOME.
func goTestEnv(w base.World) []string {
	at := goTestCacheDir(w)
	if at == "" {
		return nil
	}
	return []string{goTestCacheEnv + "=" + at, goTestTrim}
}
