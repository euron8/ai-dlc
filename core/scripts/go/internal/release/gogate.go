package release

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// GoGateVerb runs the Go tests of a push, and writes down what they took.
const GoGateVerb = "release go-gate"

const (
	goGateFile = "ai-dlc-gate-readings.jsonl" // the record, in the common git directory
	goGateRead = 30 * time.Second             // iostat answers in ten seconds
)

func init() {
	base.Register(base.Verb{Name: GoGateVerb, Usage: "", Run: LeadGoGate})
}

// LeadGoGate runs each package of the module as a go test of its own, a fixed number at a time, the longest first. When a
// package ends, what go printed goes out and what it took is added to the record; the verb's own lines go to standard error, the last
// ones saying what the gate took.
//
// Exit 0: every package passed. Exit 1, Values "outcome": T1 a package failed. Exit 2: it could not run. What it cannot measure, read or write down is told in a line and changes no answer.
func LeadGoGate(w base.World, args []string) base.Result {
	return leadStep(w, GoGateVerb, func(d *leadDesk) (map[string]string, error) {
		if len(args) > 0 {
			return nil, fmt.Errorf("it takes no argument")
		}
		env := goTestEnv(w)
		if env == nil {
			return nil, errGoTestCache
		}
		gate := fmt.Sprintf("%s %d", w.Now().UTC().Format(time.RFC3339), w.Pid)
		packages, err := goTestPackages(w, env, []string{"./..."})
		if err != nil {
			return nil, err
		}

		g := &goGate{gate: gate}
		wide, from := goGateWide(w.Env(goGateWidthEnv))
		g.goTestRun = newGoTestRun(d, nil, wide, func(pkg string) base.Out {
			own, at := env, g.starts(pkg)
			if w.FS.WriteFile(at, nil, 0o644) == nil {
				own = append(slices.Clone(env), base.StartsFileEnv+"="+at)
			}
			c := goTestCmd(w, goTestWords, own, pkg)
			c.Unset = []string{goGateWidthEnv}
			return w.Run(c)
		})
		g.tell("%d package(s) at a time: %s", wide, from)
		g.commit, err = leadRepo{w, w.Root}.line("rev-parse", "HEAD")
		if err != nil {
			g.tell("the commit is not known: %v", err)
		}
		g.box = goGateBox{runtime.NumCPU(), g.ask("sw_vers", "-productVersion"), g.ask("go", "version")}
		before := g.record()
		g.queue = goGateOrder(packages, before)

		over, read := make(chan struct{}), make(chan goGateBoxRead, 1)
		go func() { read <- goGateWatch(over, g.look) }()
		g.ended = g.keep
		begun := w.Now()
		err = g.all()
		wall := w.Now().Sub(begun)
		close(over)
		box := <-read // whatever became of the tests, the reading that runs has ended before the verb does
		if err != nil {
			return nil, err
		}
		whole := goGateWholeOf(g.now, wall, box)
		g.write(whole)
		g.tell("%d package(s) passed, %d failed", g.passed, len(g.failed))
		for _, l := range goGateSays(g.now, before, whole, box) {
			g.tell("%s", l)
		}
		return g.verdict()
	})
}

type goGate struct {
	*goTestRun
	gate, commit string
	box          goGateBox
	now          []goGateReading // of the packages that ended
	cut          bool            // the record ends inside a line, as a full disk leaves it
	unwritten    bool            // it has been told that the record cannot be written
}

func (g *goGate) file() string { return g.Common + "/" + goGateFile }

// look is one reading of the whole box, of ten seconds. A signal to the verb ends iostat with it: base has recorded its group.
func (g *goGate) look() (goGateShare, error) {
	out := g.W.Run(base.Cmd{Argv: []string{"iostat", "-n", "0", "-w", "10", "-c", "2"}, Env: []string{"LC_ALL=C"}, Timeout: goGateRead, OwnGroup: true})
	if out.Err != nil || out.Exit != 0 {
		return goGateShare{}, fmt.Errorf("iostat: exit %d, %v", out.Exit, out.Err)
	}
	return goGateIostat(out.Stdout)
}

// ask is the one line that a command prints about the box, or "" with a line that says why not.
func (g *goGate) ask(argv ...string) string {
	out := g.W.Run(base.Cmd{Dir: goTestModule(g.W), Argv: argv})
	said := base.TrimSpaceC(string(out.Stdout))
	if out.Err != nil || out.Exit != 0 {
		g.tell("%s: exit %d, %v: the record will not say it", strings.Join(argv, " "), out.Exit, out.Err)
		return ""
	}
	return said
}

// record is what the gates before this one wrote down. A file that cannot be read counts as none.
func (g *goGate) record() []goGateReading {
	f, err := g.read(g.file())
	if err != nil {
		g.tell("%v: it counts as empty", err)
		return nil
	}
	g.cut = len(f.Data) > 0 && f.Data[len(f.Data)-1] != '\n'
	all, bad := goGateReadings(f.Data)
	if bad > 0 {
		g.tell("%s: %d line(s) cannot be read and are passed over", g.file(), bad)
	}
	return all
}

// starts is the file in which the Worlds of a package's tests count the commands they start. It is made before they run; one that is not there is no count.
func (g *goGate) starts(pkg string) string {
	return fmt.Sprintf("%s/starts-%d-%s", goTestCacheDir(g.W), g.W.Pid, strings.ReplaceAll(pkg, "/", "-"))
}

// keep adds a package that ended to the record. Its starts file is a passage only, and goes.
func (g *goGate) keep(e goTestEnd) {
	if e.out.Err != nil {
		return // it did not run
	}
	r := goGateOf(e, g.gate, g.commit, g.width, g.box)
	at := g.starts(e.pkg)
	if text, err := g.W.FS.ReadFile(at); err == nil {
		r.Starts, r.GitStarts = goGateStarts(text)
	}
	g.W.FS.Remove(at)
	g.now = append(g.now, r)
	g.write(r)
}

// write adds a line to the record.
func (g *goGate) write(what any) {
	line, err := json.Marshal(what)
	if g.cut {
		line, g.cut = append([]byte("\n"), line...), false
	}
	// The common directory is the one of the gate's start. Where a test has moved it since, the reading is lost and told in a line, and
	// no answer changes.
	if err == nil {
		err = g.W.FS.Append(g.file(), append(line, '\n'), 0o644)
	}
	if err != nil && !g.unwritten {
		g.unwritten = true
		g.tell("what the gate took is not written down: %v", err)
	}
}
