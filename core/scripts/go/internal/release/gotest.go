package release

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// GoTestVerb runs Go tests of this module, and gives way to a push.
const GoTestVerb = "release go-test"

const (
	goTestWidth    = 2                      // packages at a time
	goTestLook     = 250 * time.Millisecond // between two looks for a gate while tests run
	goTestWaitLook = time.Second            // while a gate runs
	goTestSlow     = 30 * time.Second       // after this long a stop that is not over is told, once
	goTestCacheEnv = "AI_DLC_GO_CACHE"      // package basetest refuses a run that has none
)

func init() {
	base.Register(base.Verb{Name: GoTestVerb, Usage: "[-<go test flag>[=<value>]]... <package>...", Run: LeadGoTest})
}

type goTestEnd struct {
	pkg string
	out base.Out
}

// LeadGoTest runs each named package as a `go test -count=1 -p 1` of its own, two at a time. A push is never kept
// waiting: while a push gate's marker is live no package starts, and one that runs is stopped and run again when the
// gate has ended. A stop sends TERM to the group of that go test and to every group found under it, and waits until every process that
// was found under it has ended; it never sends KILL. A package that passed is not run again. What go printed goes out when its package has
// ended; the verb's own lines go to standard error. After the last package it trims Go's shared build cache (trimCache), which changes
// nothing of the answer.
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
			return nil, fmt.Errorf("no place for the build cache: neither %s nor HOME is set", goTestCacheEnv)
		}
		module := w.Root + "/core/scripts/go"
		list := w.Run(base.Cmd{Dir: module, Argv: append([]string{"go", "list"}, patterns...)})
		if list.Err != nil || list.Exit != 0 {
			return nil, fmt.Errorf("go list: exit %d %v: %s (a flag and its value are one word: -run=TestX)", list.Exit, list.Err, base.TrimSpaceC(string(list.Stderr)))
		}
		queue := base.FieldsAwk(string(list.Stdout))
		if len(queue) == 0 {
			return nil, fmt.Errorf("%s: no package", strings.Join(patterns, " "))
		}
		r := goTestRun{leadDesk: d, queue: queue, ends: make(chan goTestEnd, goTestWidth)}
		r.start = func(pkg string) base.Out {
			argv := append(append(append([]string{"go"}, goTestWords...), flags...), pkg)
			return w.Run(base.Cmd{Dir: module, Argv: argv, Env: cache, OwnGroup: true})
		}
		return r.all()
	})
}

type goTestRun struct {
	*leadDesk
	start         func(pkg string) base.Out
	queue, failed []string
	ends          chan goTestEnd
	running       int
	stop          *goTestStop // nil: none is being stopped
	since         time.Time   // when the stop began
	slow          bool        // it has been told that the stop takes long
	unread        bool        // it has been told that ps cannot be read
	stops, passed int
	broken        error  // why the verb cannot go on: no package starts any more
	told          string // the gates last told
}

func (r *goTestRun) tell(format string, a ...any) {
	fmt.Fprintf(r.W.Stderr, "%s: %s\n", r.Verb, base.ShownName(fmt.Sprintf(format, a...)))
}

func (r *goTestRun) all() (map[string]string, error) {
	for {
		r.collect()
		if r.running == 0 && r.stop == nil && (len(r.queue) == 0 || r.broken != nil) {
			break
		}
		live, _, err := r.liveGates()
		if err != nil && r.running == 0 && r.stop == nil {
			return nil, err
		}
		if gates := strings.Join(live, " "); gates != r.told {
			if r.told = gates; gates != "" {
				r.tell("a push gate runs (pid %s): no package runs until it has ended", gates)
			}
		}
		if len(live) > 0 && r.running > 0 || r.stop != nil {
			r.stopping(len(live) > 0)
		}
		if err != nil || len(live) > 0 || r.stop != nil {
			r.W.Sleep(goTestWaitLook)
			continue
		}
		for r.running < goTestWidth && len(r.queue) > 0 && r.broken == nil {
			pkg := r.queue[0]
			r.queue = r.queue[1:]
			r.running++
			go func() { r.ends <- goTestEnd{pkg, r.start(pkg)} }()
		}
		r.W.Sleep(goTestLook)
	}
	if r.broken != nil {
		return nil, r.broken
	}
	r.tell("%d package(s) passed, %d failed; %d run(s) were stopped for a push gate and run again", r.passed, len(r.failed), r.stops)
	r.tellTrim()
	values := map[string]string{"passed": strconv.Itoa(r.passed), "stopped": strconv.Itoa(r.stops)}
	if len(r.failed) > 0 {
		return values, leadRefuse("T1", fmt.Sprintf("%d package(s) failed", len(r.failed)), strings.Join(r.failed, " "), "")
	}
	return values, nil
}

// collect takes the ends that are there. A run that ended with a failure after a TERM was sent is run again.
func (r *goTestRun) collect() {
	for {
		select {
		case e := <-r.ends:
			r.running--
			if r.stop != nil && len(r.stop.Groups) > 0 && e.out.Err == nil && e.out.Exit != 0 {
				r.stops++
				r.queue = append([]string{e.pkg}, r.queue...)
				r.tell("%s: stopped for the push gate, not failed: it runs again when the gate has ended", e.pkg)
				if said := string(e.out.Stdout) + string(e.out.Stderr); said != "" {
					fmt.Fprintf(r.W.Stderr, "%s: what it had printed by then:\n%s", r.Verb, said)
				}
				continue
			}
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
		default:
			return
		}
	}
}

// stopping sends TERM to the groups that have had none: those of the runs while a gate is live, and at any look those found under a
// stopped run. It ends the stop when all that was found is gone.
func (r *goTestRun) stopping(live bool) {
	if r.stop == nil {
		r.stop = &goTestStop{Groups: map[int]bool{}, Listed: map[int]string{}}
		r.since, r.slow = r.W.Now(), false
	}
	out := r.W.Run(base.Cmd{Argv: goTestPS, Env: []string{"LC_ALL=C"}})
	procs, err := goTestProcs(out.Stdout)
	if out.Err != nil || out.Exit != 0 || err != nil {
		why := fmt.Errorf("the processes cannot be listed (exit %d, %v, %v)", out.Exit, out.Err, err)
		if r.running == 0 {
			if len(r.stop.Groups) > 0 {
				r.broken = fmt.Errorf("%v: whether a stopped run left some behind is not known", why)
			}
			r.stop = nil
		} else if !r.unread {
			r.unread = true
			r.tell("%v: what runs now cannot be stopped, or not be seen to end", why)
		}
		return
	}
	for _, g := range r.stop.add(procs, r.W.Pid, live) {
		r.W.Run(base.Cmd{Argv: []string{"kill", "-TERM", "--", "-" + strconv.Itoa(g)}}) // it fails when the run has just ended
	}
	left := r.stop.left(procs)
	if r.running == 0 && len(left) == 0 {
		r.stop = nil
		return
	}
	if !r.slow && r.W.Now().Sub(r.since) >= goTestSlow {
		r.slow = true
		r.tell("%d s after the stop these are still there: %v; waiting for them, no KILL is sent", int(goTestSlow/time.Second), left)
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
// them too, for it starts go test itself: the push hook runs receipts, and the verb would wait there for the very gate it is part of.
// None: no HOME.
func goTestEnv(w base.World) []string {
	at := goTestCacheDir(w)
	if at == "" {
		return nil
	}
	return []string{goTestCacheEnv + "=" + at, "GOFLAGS=" + goTestFlags(w.Env("GOFLAGS"))}
}
