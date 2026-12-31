package state

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// storyAdmit is a sprint tree whose suite is a stand-in: it prints a pass line, and notes what it was started as.
type storyAdmit struct {
	*storyIntegrateWorldT
	suites []base.Cmd
	during func(k base.Cmd) // what a test looks at while the suite runs
}

// With a poll as long as a slice, a slice starts two shells for its probe and not one every 15 seconds.
const (
	storyAdmitPoll  = "AI_DLC_SUITE_ADMISSION_POLL"
	storyAdmitSlice = "480"
)

func storyAdmitWorld(t *testing.T) *storyAdmit {
	t.Helper()
	return storyAdmitOver(t, storyIntegrateWorld(t))
}

func storyAdmitOver(t *testing.T, world *storyIntegrateWorldT) *storyAdmit {
	t.Helper()
	f := &storyAdmit{storyIntegrateWorldT: world}
	run := f.w.Run
	f.w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] != "bash" || k.OutputFile == "" {
			return run(k)
		}
		f.suites = append(f.suites, k)
		if err := os.WriteFile(k.OutputFile, []byte("ok 1\n"), 0o644); err != nil {
			t.Error(err)
		}
		if f.during != nil {
			f.during(k)
		}
		return base.Out{}
	}
	return f
}

var storyAdmitArgs = []string{"--story-file", "story.md", "--suite", "the suite", "--suite-summary", "out/sum.txt"}

const storyAdmitPassed = "RESULT PASS examined branches=0 story-files=1 logs=0 test-files=0 suites=1\n"

// With no probe declared the run is what it was: the same words on both streams and in the summary, nothing added to the
// suite's environment, no directory and no lock.
func TestStoryIntegrateNoProbe(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state := t.TempDir()
	f.c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", state)
	f.w.Lock = func(base.LockSpec) (func(), error) { t.Error("it took a lock"); return nil, os.ErrExist }
	f.w.Sleep = func(time.Duration) { t.Error("it waited") }
	out, stderr := f.run(0, storyAdmitArgs...)
	if len(f.suites) != 1 {
		t.Fatalf("the suite ran %d times", len(f.suites))
	}
	k := f.suites[0]
	if want := "SUITE-SUMMARY out/sum.txt\n" + storyAdmitPassed; out != want {
		t.Errorf("stdout %q, want %q", out, want)
	}
	if want := "story integrate: the suite is running and writes to " + k.OutputFile + "; it is ended when nothing reaches that log for at least 1800 seconds (AI_DLC_SUITE_SILENCE)\n"; stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
	if got, want := f.get("out/sum.txt"), "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n"; got != want {
		t.Errorf("summary %q, want %q", got, want)
	}
	if slices.ContainsFunc(k.Env, func(e string) bool { return strings.HasPrefix(e, sessionAdmittedEnv+"=") }) {
		t.Errorf("the suite's environment %q", k.Env)
	}
	if got := sessionTestDirs(t, state); got != "" {
		t.Errorf("it made %s", got)
	}
}

// A probe that refuses: the suite never starts, one line per slice, and with no sprint number the sixth is a refusal that
// names the flag and no command.
func TestStoryIntegrateAdmissionRefused(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	_, probe := sessionTestAdmission(t, f.c)
	probe(3)
	f.c.SetEnv(storyAdmitPoll, storyAdmitSlice)
	start := f.w.Now()
	out, stderr := f.run(2, storyAdmitArgs...)
	if len(f.suites) != 0 {
		t.Fatal("the suite ran")
	}
	if n := strings.Count(out, "SUITE-ADMISSION: TICKET "); n != 1 {
		t.Errorf("%d ticket lines:\n%s", n, out)
	}
	for i := 1; i <= SessionMaxRefusals; i++ {
		sessionTestHas(t, "a slice", out, "reason=refused refusals="+strconv.Itoa(i)+"/6\n")
	}
	if n := strings.Count(out, "SUITE-ADMISSION: WAITING ticket="); n != SessionMaxRefusals || strings.Contains(out, "--ticket") || strings.Contains(out, "QUEUED") {
		t.Errorf("%d slice lines:\n%s", n, out)
	}
	if !strings.Contains(stderr, "--sprint <N>") || strings.Contains(stderr, "--ticket") || strings.Contains(stderr, "run it again") {
		t.Errorf("stderr %q", stderr)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteOpen {
		t.Errorf("summary %q", got)
	}
	if d := f.w.Now().Sub(start); d < SessionMaxRefusals*sessionSliceDefault {
		t.Errorf("it gave up after %v", d)
	}
}

// The sixth refused slice of a run with a sprint number is the entry `session admit` prints, a finding of its own, a
// summary that says the suite was not admitted and a failed result.
func TestStoryIntegrateAdmissionEscalates(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	_, probe := sessionTestAdmission(t, f.c)
	probe(3)
	f.c.SetEnv(storyAdmitPoll, storyAdmitSlice)
	out, _ := f.run(1, append([]string{"--sprint", "7"}, storyAdmitArgs...)...)
	if len(f.suites) != 0 {
		t.Fatalf("the suite ran:\n%s", out)
	}
	_, ticket, _ := strings.Cut(out, "SUITE-ADMISSION: TICKET ")
	ticket, _, _ = strings.Cut(ticket, "\n")
	command, err := sessionQuote(f.w, []string{"bash", "-c", "the suite"})
	if err != nil {
		t.Fatal(err)
	}
	entry := sessionEscalation(StoryIntegrateVerb, "7", ticket, f.w.Env(sessionTestProbe), command, f.w.Now())
	sessionTestHas(t, "escalate", out, entry, "SUITE-SUMMARY out/sum.txt\nSUITE-NOT-ADMITTED\nRESULT FAIL 1 examined ")
	sessionTestHas(t, "the verb that queued", out, "Running the suite through "+sessionProgram+"story integrate; ")
	if strings.Contains(out, StoryIntegrateSuiteFail) || strings.Contains(out, StoryIntegrateSuiteVacuous) {
		t.Errorf("a finding on a suite that did not run:\n%s", out)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteRefused {
		t.Errorf("summary %q", got)
	}
}

// A refusal, then an admission in a later slice, in one call: the suite runs while the box's lock is held, with the mark,
// and started as it is with no probe.
func TestStoryIntegrateAdmitted(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state, probe := sessionTestAdmission(t, f.c)
	probe(3)
	start := f.w.Now()
	sleep := f.w.Sleep
	f.w.Sleep = func(d time.Duration) {
		if f.w.Now().Sub(start) >= sessionSliceDefault {
			probe(0)
		}
		sleep(d)
	}
	looked := false
	f.during = func(base.Cmd) {
		looked = true
		if pid, err := os.ReadFile(state + "/lock/pid"); err != nil || string(pid) != strconv.Itoa(f.w.Pid)+"\n" {
			t.Errorf("while the suite ran the lock held %q (%v)", pid, err)
		}
		if unlock, err := f.w.Lock(base.LockSpec{Dir: state + "/lock"}); err == nil {
			unlock()
			t.Error("the lock could be taken while the suite ran")
		}
	}
	out, _ := f.run(0, storyAdmitArgs...)
	if !looked || len(f.suites) != 1 {
		t.Fatalf("the suite ran %d times:\n%s", len(f.suites), out)
	}
	sessionTestHas(t, "admitted", out, "reason=refused refusals=1/6\n", "SUITE-SUMMARY out/sum.txt\n"+storyAdmitPassed)
	k := f.suites[0]
	if !slices.Contains(k.Env, sessionAdmittedEnv+"=1") {
		t.Errorf("the suite's environment %q", k.Env)
	}
	if !k.OwnGroup || k.Group != base.GroupShared || k.Outlast || k.Idle != storyIntegrateSilenceDefault*time.Second || k.OutputFile == "" {
		t.Errorf("the suite was started as %+v", k)
	}
	if got := sessionTestDirs(t, state) + "|" + sessionTestDirs(t, state+"/tickets"); got != "tickets|" {
		t.Errorf("left %s", got)
	}
}

// Slices in which another suite holds the lock spend nothing, however many there are.
func TestStoryIntegrateAdmissionBusy(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state, probe := sessionTestAdmission(t, f.c)
	probe(0)
	f.c.SetAlive(4242, basetest.Start)
	if err := errors.Join(os.MkdirAll(state+"/lock", 0o755), os.WriteFile(state+"/lock/pid", []byte("4242\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	start := f.w.Now()
	sleep := f.w.Sleep
	f.w.Sleep = func(d time.Duration) {
		if f.w.Now().Sub(start) >= 2*SessionMaxRefusals*sessionSliceDefault {
			f.c.SetDead(4242)
		}
		sleep(d)
	}
	out, _ := f.run(0, storyAdmitArgs...)
	if len(f.suites) != 1 {
		t.Fatalf("the suite ran %d times:\n%s", len(f.suites), out)
	}
	if n := strings.Count(out, "reason=busy refusals=0/6\n"); n <= SessionMaxRefusals || strings.Contains(out, "ESCALATE") {
		t.Errorf("%d busy slices:\n%s", n, out)
	}
}

// A probe that answers neither admits nor refuses: the suite is not run and the summary says it has not finished.
func TestStoryIntegrateAdmissionProbeError(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state, probe := sessionTestAdmission(t, f.c)
	probe(1)
	_, stderr := f.run(2, storyAdmitArgs...)
	if len(f.suites) != 0 || !strings.Contains(stderr, "PROBE-ERROR rc=1") {
		t.Errorf("%d suite runs, stderr %q", len(f.suites), stderr)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteOpen {
		t.Errorf("summary %q", got)
	}
	if got := sessionTestDirs(t, state); got != "tickets" {
		t.Errorf("it left %s", got)
	}
}

// Inside an admitted suite the run does not queue behind its own parent: with the mark it runs at once while another
// process holds the box's lock, and without it the same run waits for that lock. TestSessionAdmitNested is the same for
// `session admit`.
func TestStoryIntegrateAdmittedAlready(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state, probe := sessionTestAdmission(t, f.c)
	probe(0)
	f.c.SetAlive(4242, basetest.Start)
	if err := errors.Join(os.MkdirAll(state+"/lock", 0o755), os.WriteFile(state+"/lock/pid", []byte("4242\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	f.c.SetEnv(sessionAdmittedEnv, "1")
	out, _ := f.run(0, storyAdmitArgs...)
	if len(f.suites) != 1 || strings.Contains(out, "SUITE-ADMISSION") {
		t.Errorf("with the mark, %d suite runs:\n%s", len(f.suites), out)
	}

	f.c.SetEnv(sessionAdmittedEnv, "")
	start := f.w.Now()
	sleep := f.w.Sleep
	f.w.Sleep = func(d time.Duration) {
		if f.w.Now().Sub(start) >= sessionSliceDefault {
			f.c.SetDead(4242)
		}
		sleep(d)
	}
	out, _ = f.run(0, storyAdmitArgs...)
	if len(f.suites) != 2 {
		t.Errorf("without the mark, %d suite runs:\n%s", len(f.suites), out)
	}
	sessionTestHas(t, "without the mark", out, "reason=busy refusals=0/6\n")
}

// The probe is a command of the project and a call can wait long for it, so the branch and its commit are asked again
// under the lock: a suite is not run on another tree than the one that was merged and checked.
func TestStoryIntegrateAdmissionHeadMoved(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	state, _ := sessionTestAdmission(t, f.c)
	f.c.SetEnv(sessionTestProbe, "echo 'ref: refs/heads/main' > .git/HEAD")
	_, stderr := f.run(2, storyAdmitArgs...)
	if len(f.suites) != 0 || stderr != "story integrate: HEAD moved: it was sprint and is main; check out sprint and run again\n" {
		t.Errorf("%d suite runs, stderr %q", len(f.suites), stderr)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteOpen {
		t.Errorf("summary %q", got)
	}
	if got := sessionTestDirs(t, state); got != "tickets" {
		t.Errorf("it left %s", got)
	}
}

// --sprint is read as `session admit` reads it: a number, and a value that is there.
func TestStoryIntegrateSprintArgument(t *testing.T) {
	for _, c := range []struct {
		args   []string
		sprint string
		why    string
	}{
		{args: []string{"--sprint", "7"}, sprint: "7"},
		{args: []string{"--sprint", "7", "--sprint", "12"}, sprint: "12"},
		{args: []string{"--sprint"}, why: "--sprint needs a value"},
		{args: []string{"--sprint", ""}, why: "the value of --sprint is empty or holds a line break"},
		{args: []string{"--sprint", "7\n8"}, why: "the value of --sprint is empty or holds a line break"},
		{args: []string{"--sprint", "7a"}, why: "--sprint takes a number"},
		{args: []string{"--sprint", "-7"}, why: "--sprint takes a number"},
		{args: []string{"--sprint", "S7"}, why: "--sprint takes a number"},
		{args: []string{"--sprint", "\u0667"}, why: "--sprint takes a number"},
	} {
		a, why := storyIntegrateParse(append([]string{"--story-file", "f"}, c.args...))
		if why != c.why || c.why == "" && a.Sprint != c.sprint {
			t.Errorf("%q: sprint %q, why %q, want %q and %q", c.args, a.Sprint, why, c.sprint, c.why)
		}
	}
}

// A tracked file written to while the run waited is not what was merged and checked: the suite is not run on it.
func TestStoryIntegrateAdmissionTreeChanged(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	_, _ = sessionTestAdmission(t, f.c)
	f.c.SetEnv(sessionTestProbe, "echo edited >> shared.txt")
	_, stderr := f.run(2, storyAdmitArgs...)
	if len(f.suites) != 0 || stderr != "story integrate: the sprint tree has uncommitted changes: [\"shared.txt\"]\n" {
		t.Errorf("%d suite runs, stderr %q", len(f.suites), stderr)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteOpen {
		t.Errorf("summary %q", got)
	}
}

// The summary file may be tracked: this run's own writing of it is no change of the tree, however the path is given.
func TestStoryIntegrateAdmittedCommittedSummary(t *testing.T) {
	storySideBySide(t)
	for _, absolute := range []bool{false, true} {
		f := storyAdmitWorld(t)
		_, probe := sessionTestAdmission(t, f.c)
		probe(0)
		summary := "shared.txt" // a file the tree has committed
		if absolute {
			summary = f.path(summary)
		}
		out, _ := f.run(0, "--story-file", "story.md", "--suite", "the suite", "--suite-summary", summary)
		if len(f.suites) != 1 {
			t.Errorf("%s: %d suite runs:\n%s", summary, len(f.suites), out)
		}
	}
}

// After a story branch was merged, HEAD and the tree are those of the merge, and the suite runs.
func TestStoryIntegrateAdmittedAfterMerge(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitOver(t, storyIntegrateCopy(t, storyIntegrateOneStory))
	_, probe := sessionTestAdmission(t, f.c)
	probe(0)
	out, _ := f.run(0, "--onto", "sprint", "--suite", "the suite", "--suite-summary", "out/sum.txt", "s1")
	if len(f.suites) != 1 || !strings.HasPrefix(out, "MERGED s1\n") {
		t.Errorf("%d suite runs:\n%s", len(f.suites), out)
	}
}

// The branch moved while the admission was being given up: the refused summary is not written into the other tree.
func TestStoryIntegrateAdmissionGivenUpHeadMoved(t *testing.T) {
	storySideBySide(t)
	f := storyAdmitWorld(t)
	_, _ = sessionTestAdmission(t, f.c)
	f.c.SetEnv(sessionTestProbe, "echo 'ref: refs/heads/main' > .git/HEAD; exit 3")
	f.c.SetEnv(storyAdmitPoll, storyAdmitSlice)
	_, stderr := f.run(2, append([]string{"--sprint", "7"}, storyAdmitArgs...)...)
	if len(f.suites) != 0 || stderr != "story integrate: HEAD moved: it was sprint and is main; check out sprint and run again\n" {
		t.Errorf("%d suite runs, stderr %q", len(f.suites), stderr)
	}
	if got := f.get("out/sum.txt"); got != storyIntegrateSuiteOpen {
		t.Errorf("summary %q", got)
	}
}
