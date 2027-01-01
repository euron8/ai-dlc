package state

// The rows of check trunk-commits, check trunk-audit and decision pre-act that need the box's suite queue, which
// those verbs reach through record.SuiteQueued.

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const (
	seamContract = "core/skills/ai-dlc/layer-contract.yaml"
	seamMatch    = "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"
)

// seamTrunk is a project of two commits, the second of the class the tests declare.
var seamTrunk = basetest.Prepare(func(m *basetest.Making) error {
	return errors.Join(sessionTestFirst(m), sessionTestCommit(m.World, "second", map[string]string{"d/r": "x\n"}))
})

// seam is a project with its admission state and a probe whose answer the test sets; each run of the probe adds a
// line to asked.
type seam struct {
	t                    *testing.T
	w                    base.World
	c                    *basetest.Control
	state, asked, tmp    string
	answer, out, genesis string
}

func newSeam(t *testing.T) *seam {
	t.Helper()
	w, c := sessionTestCopy(t, seamTrunk)
	dir := t.TempDir()
	s := &seam{t: t, w: w, c: c, state: t.TempDir(), asked: filepath.Join(dir, "asked"), answer: filepath.Join(dir, "answer"), out: filepath.Join(dir, "out"), tmp: t.TempDir()}
	c.SetEnv(record.SuiteAdmittedEnv, "")
	c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", s.state)
	c.SetEnv("AI_DLC_SUITE_ADMISSION_SLICE", "0")
	c.SetEnv("AI_DLC_SUITE_ADMISSION_POLL", "")
	c.SetEnv("TMPDIR", s.tmp)
	c.SetEnv("AI_DLC_TRUNK", "HEAD")
	s.probe(0)
	c.SetEnv(record.SuiteProbeEnv, "echo asked >> '"+s.asked+"'; exit $(cat '"+s.answer+"')")
	s.genesis = sessionTestGit(t, w, "rev-parse", "HEAD~1")
	return s
}

func (s *seam) put(rel, text string) {
	s.t.Helper()
	if err := sessionTestFiles(s.w, map[string]string{rel: text}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *seam) probe(exit int) {
	s.t.Helper()
	if err := os.WriteFile(s.answer, []byte(strconv.Itoa(exit)), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *seam) read(path string) string {
	s.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		s.t.Fatal(err)
	}
	return string(b)
}

// onSleep calls f with the number of each sleep before it is slept.
func (s *seam) onSleep(f func(n int)) {
	sleep, n := s.w.Sleep, 0
	s.w.Sleep = func(d time.Duration) {
		n++
		f(n)
		if n > 1000 {
			s.t.Fatal("the queue does not end")
		}
		sleep(d)
	}
}

// hold takes the box's lock as another suite would.
func (s *seam) hold() func() {
	s.t.Helper()
	unlock, err := s.w.Lock(base.LockSpec{Dir: s.state + "/lock"})
	if err != nil {
		s.t.Fatal(err)
	}
	return unlock
}

// classes declares one class over the second commit, with the lines as its validators.
func (s *seam) classes(lines ...string) {
	s.put(seamContract, "consumer_pr_class_file: classes.md\n")
	s.put("classes.md", "```\nclass: a\npaths: ^d/\nvalidator: "+strings.Join(lines, "\nvalidator: ")+"\n```\n")
	if err := os.MkdirAll(record.OutputDir(s.w), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

// commits runs check trunk-commits from the first commit and answers what it came to and the watermark.
func (s *seam) commits() (base.Result, string) {
	r := checks.CloseTrunkCommits(s.w, []string{s.genesis})
	mark := s.read(record.CloseWatermarkPath(s.w))
	if left := sessionTestDirs(s.t, s.tmp); left != "" {
		s.t.Errorf("left %s in the temporary directory", left)
	}
	return r, mark
}

// held is a line that passes only where it runs marked, with no probe of its own, and writes who holds the lock.
func (s *seam) held() string {
	return `test "$AI_DLC_SUITE_ADMITTED" = 1 && test -z "$AI_DLC_SUITE_ADMISSION_PROBE" && cat '` + s.state + `/lock/pid' >> '` + s.out + `'`
}

func TestSuiteSeamTrunkWaits(t *testing.T) {
	s := newSeam(t)
	s.classes(s.held(), s.held())
	s.probe(3)
	s.onSleep(func(n int) {
		if n == 2 {
			s.probe(0)
		}
	})
	r, mark := s.commits()
	pid := strconv.Itoa(s.w.Pid) + "\n"
	if r.Exit != 0 || r.Values["outcome"] != "pass" || mark == "" || s.read(s.out) != pid+pid {
		t.Fatalf("exit %d %v mark %q out %q\n%s%s", r.Exit, r.Values, mark, s.read(s.out), s.c.Stdout(), s.c.Stderr())
	}
	// Each line queued on its own, and neither the lock nor a ticket is left.
	if n := strings.Count(s.c.Stdout(), "SUITE-ADMISSION: TICKET "); n != 2 {
		t.Errorf("%d tickets", n)
	}
	if got := sessionTestDirs(t, s.state) + "|" + sessionTestDirs(t, s.state+"/tickets"); got != "tickets|" {
		t.Errorf("left %s", got)
	}
}

func TestSuiteSeamTrunkBusy(t *testing.T) {
	s := newSeam(t)
	s.classes(s.held())
	unlock := s.hold()
	freed := false
	s.onSleep(func(n int) {
		if n == 9 {
			freed = true
			unlock()
		}
	})
	// The line ran, once the other suite had let the lock go: the probe is asked once, then.
	if r, _ := s.commits(); r.Exit != 0 || s.read(s.out) == "" || !freed || s.read(s.asked) != "asked\n" {
		t.Fatalf("exit %d %v\n%s", r.Exit, r.Values, s.c.Stderr())
	}
}

func TestSuiteSeamTrunkRefused(t *testing.T) {
	for _, c := range []struct {
		label, slice string
		exit         int
		remedy, why  string
	}{
		{"six refused slices", "0", 3, "Run it again", "refused 6 slices"},
		{"a probe error", "0", 1, "Fix what is named and run it again", "PROBE-ERROR rc=1"},
		{"a bad pacing variable", "5m", 0, "Fix what is named and run it again", "take a number of seconds"},
	} {
		t.Run(c.label, func(t *testing.T) {
			s := newSeam(t)
			s.classes("echo ran >> '" + s.out + "'")
			s.probe(c.exit)
			s.c.SetEnv("AI_DLC_SUITE_ADMISSION_SLICE", c.slice)
			r, mark := s.commits()
			if r.Exit != 2 || r.Values["outcome"] != "not-admitted" || r.Values["remedy"] != c.remedy || !strings.Contains(r.Values["refusal"], c.why) || mark != "" || s.read(s.out) != "" {
				t.Fatalf("exit %d %v mark %q ran %q\n%s", r.Exit, r.Values, mark, s.read(s.out), s.c.Stderr())
			}
			sessionTestHas(t, "what was not run", s.c.Stderr(), "the line 'echo ran", "was not run", c.why, "watermark is unchanged", c.remedy+".")
			if strings.Contains(s.c.Stderr()+s.c.Stdout(), "--sprint") {
				t.Errorf("the queue's sprint text:\n%s%s", s.c.Stdout(), s.c.Stderr())
			}
			if got := sessionTestDirs(t, s.state+"/tickets"); got != "" {
				t.Errorf("left %s", got)
			}
			if _, err := os.Lstat(s.state + "/escalation-open"); !os.IsNotExist(err) {
				t.Errorf("an escalation is open: %v", err)
			}
		})
	}
}

// A line that ends and leaves a child on its output does not keep the box's lock: the child here ends only when
// the test lets it, after the audit has answered, and says so if it had to give up waiting.
func TestSuiteSeamTrunkChildOnOutput(t *testing.T) {
	s := newSeam(t)
	release, gaveUp, ended := s.out+".release", s.out+".gaveup", s.out+".ended"
	s.classes("(i=0; while [ ! -e '" + release + "' ] && [ $i -lt 1200 ]; do sleep 0.05; i=$((i+1)); done; [ -e '" + release + "' ] || echo x > '" + gaveUp + "'; echo x > '" + ended + "') & echo ran >> '" + s.out + "'")
	// The child is waited for: the test's directories are removed when it returns, and it would poll on without them.
	// It ends on its own at its last look.
	defer func() {
		if err := os.WriteFile(release, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		for s.read(s.out) != "" && s.read(ended) == "" { // a line that never ran left no child
			time.Sleep(10 * time.Millisecond)
		}
	}()
	run, seen := s.w.Run, 0
	s.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" && strings.Contains(c.Argv[len(c.Argv)-1], gaveUp) {
			if seen++; c.ToOutputEnd || !c.Outlast {
				t.Errorf("a queued line: to its output's end %v, outlasts %v", c.ToOutputEnd, c.Outlast)
			}
		}
		return run(c)
	}
	r, _ := s.commits()
	if r.Exit != 0 || seen != 1 || s.read(s.out) != "ran\n" || s.read(gaveUp) != "" {
		t.Fatalf("exit %d, %d lines seen, gave up %q\n%s", r.Exit, seen, s.read(gaveUp), s.c.Stderr())
	}
	s.hold()()
}

// A mark already set runs the line at once, with no probe for it to queue behind; a file that is not in the
// commit's tree queues nothing either.
func TestSuiteSeamTrunkNoQueue(t *testing.T) {
	s := newSeam(t)
	s.probe(3)
	s.c.SetEnv(record.SuiteAdmittedEnv, "1")
	s.classes(`test -z "$AI_DLC_SUITE_ADMISSION_PROBE" && echo ran >> '` + s.out + `'`)
	if r, _ := s.commits(); r.Exit != 0 || s.read(s.out) != "ran\n" || s.read(s.asked) != "" {
		t.Fatalf("marked: exit %d, asked %q\n%s", r.Exit, s.read(s.asked), s.c.Stderr())
	}
	s.c.SetEnv(record.SuiteAdmittedEnv, "")
	if err := os.Remove(record.CloseWatermarkPath(s.w)); err != nil {
		t.Fatal(err)
	}
	s.classes("./nosuch")
	if r, _ := s.commits(); r.Exit != 1 || s.read(s.asked) != "" || !strings.Contains(s.c.Stdout(), "'./nosuch' does not exist") {
		t.Fatalf("absent: exit %d, asked %q\n%s%s", r.Exit, s.read(s.asked), s.c.Stdout(), s.c.Stderr())
	}
}

// The audit says of a refused admission that it is one, on the first line of its error output, also when the busy
// slices before it have filled the lines it shows of the audit under it.
func TestSuiteSeamAuditRefused(t *testing.T) {
	s := newSeam(t)
	s.classes("echo ran >> '" + s.out + "'")
	s.put(strings.TrimPrefix(record.SnapshotPath(s.w), s.w.Root+"/"), "# S\n\n## "+record.SnapshotSectionPosition+"\n- pipeline_variant: carry-over\n")
	if _, err := record.CloseWatermarkWrite(s.w, s.genesis); err != nil {
		t.Fatal(err)
	}
	s.probe(3)
	unlock := s.hold()
	s.onSleep(func(n int) {
		if n == 8 {
			unlock()
		}
	})
	r := checks.CloseTrunkAudit(s.w, nil)
	first, _, _ := strings.Cut(s.c.Stderr(), "\n")
	if r.Exit != 2 || r.Values["outcome"] != "not-admitted" || s.read(s.out) != "" {
		t.Fatalf("exit %d %v\n%s%s", r.Exit, r.Values, s.c.Stdout(), s.c.Stderr())
	}
	sessionTestHas(t, "the first line", first, "verdict  : FAIL -- admission refused", "no finding about a commit", "Run the gate again.", "refused 6 slices")
	if all := s.c.Stdout() + s.c.Stderr(); strings.Contains(all, "setup error") || strings.Contains(all, "genesis comes from") {
		t.Errorf("the setup error's text:\n%s", all)
	}
	if got := strings.TrimSpace(s.read(record.CloseWatermarkPath(s.w))); got != s.genesis {
		t.Errorf("the watermark moved to %s", got)
	}
}

// decision seeds one timed decision whose act is act, a session of this project and a steering check that answers
// what answer says.
func (s *seam) decision(act string, answer func() (int, string)) string {
	s.t.Helper()
	pending := record.DecPendingPaths(s.w)[0]
	text := "# Pending\n\n## E-1 2030-01-02T02:00:00Z which way\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n" +
		"**Veto window:** open \u2014 DP-7-1\n**Filed at step:** requirements.md\n**Proceeds at:** 2030-01-02T03:00:00Z\n" +
		"**Irreversible act:** `" + act + "`\n**Act performer:** lead\n\n"
	s.put(strings.TrimPrefix(pending, s.w.Root+"/"), text)
	home := s.t.TempDir()
	s.c.SetEnv("HOME", home)
	s.c.SetEnv("CLAUDE_CODE_SESSION_ID", "sess-1")
	at := filepath.Join(home, ".claude", "projects", record.TranscriptSlug(s.w.Root), "sess-1.jsonl")
	if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte("{}\n"), 0o644)); err != nil {
		s.t.Fatal(err)
	}
	basetest.Stub(s.t, record.DecSteeringVerb, func(base.World, []string) base.Result {
		exit, said := answer()
		return base.Result{Exit: exit, Values: map[string]string{"answer": said}}
	})
	return pending
}

func seamMatches() (int, string) { return 0, seamMatch }

func (s *seam) preAct(args ...string) base.Result {
	return record.DecPreAct(s.w, append([]string{"DP-7-1"}, args...))
}

func TestSuiteSeamPreActOneTry(t *testing.T) {
	s := newSeam(t)
	act := `test "$AI_DLC_SUITE_ADMITTED" = 1 && cat '` + s.state + `/lock/pid' >> '` + s.out + `'`
	pending := s.decision(act, seamMatches)
	before := s.read(pending)
	sleep := s.w.Sleep
	s.w.Sleep = func(d time.Duration) { t.Error("pre-act waited"); sleep(d) }
	refused := func(label string, exit int, said ...string) {
		t.Helper()
		at, errAt := len(s.c.Stdout()), len(s.c.Stderr())
		r := s.preAct("--", act)
		if r.Exit != exit || s.read(pending) != before || s.read(s.out) != "" {
			t.Fatalf("%s: exit %d %v ran %q\n%s", label, r.Exit, r.Values, s.read(s.out), s.read(pending))
		}
		sessionTestHas(t, label, s.c.Stdout()[at:]+s.c.Stderr()[errAt:], said...)
	}
	s.probe(3)
	refused("the probe refuses", 1, "TIMED-NOT-ADMITTED DP-7-1 was not run", "run it again")
	s.probe(1)
	refused("a probe error", 2, "the act was not run", "PROBE-ERROR rc=1")
	s.probe(0)
	unlock := s.hold()
	refused("the lock is held", 1, "TIMED-NOT-ADMITTED", "lock is not free")
	unlock()
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s.c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", plain+"/under")
	refused("no lock can be made", 2, "the act was not run")
	s.c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", s.state)
	if got := sessionTestDirs(t, s.state); got != "" {
		t.Errorf("a refusal left %s", got)
	}

	r := s.preAct("--", act)
	if r.Exit != 0 || r.Values["outcome"] != record.DecReleased || s.read(s.out) != strconv.Itoa(s.w.Pid)+"\n" {
		t.Fatalf("admitted: exit %d %v ran %q\n%s%s", r.Exit, r.Values, s.read(s.out), s.c.Stdout(), s.c.Stderr())
	}
	sessionTestHas(t, "the entry", s.read(pending), "**Act check:**", "**Act result:**", "rc=0")
	s.hold()()
}

// A reply that arrives between the first check and the lock stops the act: the check is made again under the lock.
func TestSuiteSeamPreActChecksAgain(t *testing.T) {
	s := newSeam(t)
	act := "echo ran >> '" + s.out + "'"
	pending := s.decision(act, func() (int, string) {
		if s.read(s.asked) != "" {
			return 1, "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:10Z"
		}
		return seamMatches()
	})
	before := s.read(pending)
	if r := s.preAct("--", act); r.Exit != 1 || s.read(s.asked) == "" || s.read(s.out) != "" || s.read(pending) != before {
		t.Fatalf("exit %d %v ran %q\n%s%s", r.Exit, r.Values, s.read(s.out), s.c.Stdout(), s.c.Stderr())
	}
}

// Nothing queues with a mark already set, nor for a check with no act.
func TestSuiteSeamPreActNoQueue(t *testing.T) {
	for _, c := range []struct {
		label, mark string
		run         bool
	}{{"marked", "1", true}, {"no act given", "", false}} {
		t.Run(c.label, func(t *testing.T) {
			s := newSeam(t)
			act := "echo ran >> '" + s.out + "'"
			pending := s.decision(act, seamMatches)
			s.c.SetEnv(record.SuiteAdmittedEnv, c.mark)
			s.probe(3)
			var args []string
			if c.run {
				args = []string{"--", act}
			}
			r := s.preAct(args...)
			if r.Exit != 0 || s.read(s.asked) != "" || (s.read(s.out) == "ran\n") != c.run || !strings.Contains(s.read(pending), "**Act check:**") {
				t.Fatalf("exit %d %v asked %q\n%s%s", r.Exit, r.Values, s.read(s.asked), s.c.Stdout(), s.c.Stderr())
			}
			if got := sessionTestDirs(t, s.state); got != "" {
				t.Errorf("left %s", got)
			}
		})
	}
}

// An audit that could not run after waiting behind a held lock shows its cause, not the queue's lines, on the first
// line of its error output, which is the one a gate row gives as its reason.
func TestSuiteSeamAuditCauseAfterWaiting(t *testing.T) {
	s := newSeam(t)
	s.classes("echo queued-line")
	s.put(strings.TrimPrefix(record.SnapshotPath(s.w), s.w.Root+"/"), "# S\n\n## "+record.SnapshotSectionPosition+"\n- pipeline_variant: carry-over\n")
	if _, err := record.CloseWatermarkWrite(s.w, s.genesis); err != nil {
		t.Fatal(err)
	}
	unlock := s.hold()
	s.onSleep(func(n int) {
		if n == 8 {
			unlock()
		}
	})
	run := s.w.Run
	s.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" && c.Argv[len(c.Argv)-1] == "echo queued-line" {
			return base.Out{Err: errors.New("no shell to be had")}
		}
		return run(c)
	}
	r := checks.CloseTrunkAudit(s.w, nil)
	first, _, _ := strings.Cut(s.c.Stderr(), "\n")
	if r.Exit != 2 || r.Values["outcome"] == "not-admitted" {
		t.Fatalf("exit %d %v\n%s%s", r.Exit, r.Values, s.c.Stdout(), s.c.Stderr())
	}
	sessionTestHas(t, "the first line", first, "audit-trunk: ", "no shell to be had")
	if strings.Contains(s.c.Stderr(), "SUITE-ADMISSION: ") {
		t.Errorf("the queue's lines are shown:\n%s", s.c.Stderr())
	}
}
