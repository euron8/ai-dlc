package release

import (
	"fmt"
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
	goTestCacheEnv = "AI_DLC_GO_CACHE"      // package basetest refuses a run that has none
)

func init() {
	base.Register(base.Verb{Name: GoTestVerb, Usage: "[-<go test flag>[=<value>]]... <package>...", Run: LeadGoTest})
}

type goTestEnd struct {
	pkg  string
	out  base.Out
	wall time.Duration
}

// LeadGoTest runs each named package as a `go test -count=1 -p 1` of its own, two at a time, also while a push gate runs. What go
// printed goes out when its package has ended; the verb's own lines go to standard error. After the last package it trims Go's shared build
// cache (trimCache), which changes nothing of the answer.
//
// Exit 0: every package passed. Exit 1, Values "outcome": T1 a package failed. Exit 2: it could not run.
func LeadGoTest(w base.World, args []string) base.Result {
	return leadStep(w, GoTestVerb, func(d *leadDesk) (map[string]string, error) {
		flags, patterns, err := goTestAsk(args)
		if err != nil {
			return nil, err
		}
		cache := goTestEnv(w)
		if cache == nil {
			return nil, errGoTestCache
		}
		queue, err := goTestPackages(w, nil, patterns)
		if err != nil {
			return nil, fmt.Errorf("%w (a flag and its value are one word: -run=TestX)", err)
		}
		words := append(slices.Clone(goTestWords), flags...)
		r := newGoTestRun(d, queue, goTestWidth, func(pkg string) base.Out { return w.Run(goTestCmd(w, words, cache, pkg)) })
		if err := r.all(); err != nil {
			return nil, err
		}
		r.tell("%d package(s) passed, %d failed", r.passed, len(r.failed))
		r.tellTrim()
		return r.verdict()
	})
}

var errGoTestCache = fmt.Errorf("no place for the build cache: neither %s nor HOME is set", goTestCacheEnv)

func goTestModule(w base.World) string { return w.Root + "/core/scripts/go" }

// goTestPackages is the packages that go finds for the patterns, in its order; there is at least one.
func goTestPackages(w base.World, env, patterns []string) ([]string, error) {
	list := w.Run(base.Cmd{Dir: goTestModule(w), Argv: append([]string{"go", "list"}, patterns...), Env: env})
	if list.Err != nil || list.Exit != 0 {
		return nil, fmt.Errorf("go list: exit %d %v: %s", list.Exit, list.Err, base.TrimSpaceC(string(list.Stderr)))
	}
	packages := base.FieldsAwk(string(list.Stdout))
	if len(packages) == 0 {
		return nil, fmt.Errorf("%s: no package", strings.Join(patterns, " "))
	}
	return packages, nil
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
}

// newGoTestRun is a run whose packages are started by start.
func newGoTestRun(d *leadDesk, queue []string, width int, start func(pkg string) base.Out) *goTestRun {
	return &goTestRun{leadDesk: d, queue: queue, width: width, start: start, ends: make(chan goTestEnd, width), ended: func(goTestEnd) {}}
}

// goTestCmd is `go <words> <package>`. A signal ends go at once and leaves its test program, which then ends the commands of its tests.
func goTestCmd(w base.World, words, env []string, pkg string) base.Cmd {
	return base.Cmd{Dir: goTestModule(w), Argv: append(append([]string{"go"}, words...), pkg), Env: env, OwnGroup: true, EndsOwn: true}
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
				r.ends <- goTestEnd{pkg, out, r.W.Now().Sub(from)}
			}()
		}
		if r.running == 0 {
			return r.broken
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

// goTestCacheDir is the directory of the programs built by core/scripts/go/launch: the one the caller has set, else launch's default.
// "": no HOME. It is not Go's own build cache.
func goTestCacheDir(w base.World) string {
	at := w.Env(goTestCacheEnv)
	if at == "" && w.Env("HOME") != "" {
		at = w.Env("HOME") + "/.cache/ai-dlc/go-build"
	}
	return at
}

// goTestEnv is what every go test is started with: the variable without which package basetest refuses one, and the flags of the push
// hook's go (goTestFlags). A go that a test starts itself, as package basetest/share does, inherits both. A receipt of the backlog gets
// them too, for it starts go test itself.
// None: no HOME.
func goTestEnv(w base.World) []string {
	at := goTestCacheDir(w)
	if at == "" {
		return nil
	}
	return []string{goTestCacheEnv + "=" + at, "GOFLAGS=" + goTestFlags(w.Env("GOFLAGS"))}
}
