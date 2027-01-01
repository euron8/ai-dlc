package state

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// checks and record import neither this package nor each other's queue: they ask it through record's seam.
func init() { record.SuiteQueued = sessionQueued }

// SessionProbe asks the project's admission probe whether a suite may run now. Values: outcome, admit or
// no-probe (exit 0) or refused (exit 1); an error of the probe is exit 2 with probe_exit. It prints nothing
// and takes neither the lock nor a ticket.
func SessionProbe(w base.World) base.Result {
	probe := w.Env(record.SuiteProbeEnv)
	if probe == "" {
		return base.Result{Values: map[string]string{sessionOutcome: "no-probe"}}
	}
	out := w.Run(base.Cmd{Dir: w.Cwd, Argv: []string{"bash", "-c", probe}, Timeout: sessionProbeLimit})
	switch sessionProbeJudge(out.Err == nil, out.Exit) {
	case sessionLookAdmitted:
		return base.Result{Values: map[string]string{sessionOutcome: "admit"}}
	case sessionLookRefused:
		return base.Result{Exit: 1, Values: map[string]string{sessionOutcome: "refused"}}
	}
	return base.Result{Exit: 2, Values: map[string]string{sessionOutcome: "probe-error", "probe_exit": strconv.Itoa(out.Exit)}}
}

// sessionQuote is a command as one line a shell can run again: bash's own printf writes it.
func sessionQuote(w base.World, argv []string) (string, error) {
	out := w.Run(base.Cmd{Dir: w.Cwd, Argv: append([]string{"bash", "-c", `printf '%q ' "$@"`, "bash"}, argv...)})
	if out.Err != nil || out.Exit != 0 || len(out.Stdout) == 0 {
		return "", errors.New("bash did not quote the command: " + base.TrimSpaceC(string(out.Stderr)))
	}
	return string(out.Stdout), nil
}

// sessionAdmission is one call of the verb.
type sessionAdmission struct {
	w           base.World
	git         base.World // w for the capture's own git calls
	a           sessionAdmitArgs
	probe       string
	verb        string // the verb that queues, which the escalation entry names
	state, logs string // directories, absolute
	// waits: the caller cannot be run again, so a slice that ends without admission is followed by another one
	// in this process.
	waits bool
	// noEntry: the caller has no sprint, so six refused slices print no escalation entry and record none.
	noEntry bool
	why     string // the last refusal of this call, for a caller that gives its own text
}

// sessionQueued is record.SuiteQueued.
func sessionQueued(w base.World, verb string, wait bool, run func()) record.SuiteAnswer {
	s := &sessionAdmission{w: w, probe: record.SuiteProbeDeclared(w), verb: verb, waits: wait, noEntry: true}
	cannot := func() record.SuiteAnswer { return record.SuiteAnswer{Outcome: record.SuiteCannot, Reason: s.why} }
	if err := s.dirs(); err != nil {
		s.why = base.ShownName(err.Error())
		return cannot()
	}
	if !wait {
		return s.try(run)
	}
	slice, poll, why := s.pacing()
	if why != "" {
		s.why = why
		return cannot()
	}
	ran := false
	res := s.queue(slice, poll, func() base.Result {
		ran = true
		run()
		return base.Result{}
	})
	switch {
	case ran:
		return record.SuiteAnswer{Outcome: record.SuiteRan}
	case res.Values[sessionOutcome] == "escalate":
		return record.SuiteAnswer{Outcome: record.SuiteRefused, Reason: fmt.Sprintf("the admission probe refused %d slices", SessionMaxRefusals)}
	}
	return cannot()
}

// try is one look at the box: one try at the lock and one run of the probe. It writes no ticket, no count and no
// escalation, and prints nothing. An admission clears the box's open escalation, as every admission does.
func (s *sessionAdmission) try(run func()) record.SuiteAnswer {
	answer := func(o record.SuiteOutcome, why string) record.SuiteAnswer {
		return record.SuiteAnswer{Outcome: o, Reason: why}
	}
	w := s.w
	if err := w.FS.Mkdir(s.state, 0o755); err != nil {
		return answer(record.SuiteCannot, base.ShownName(err.Error()))
	}
	unlock, held := s.lockBox()
	if held != nil {
		if err := s.lockable(); err != nil {
			return answer(record.SuiteCannot, "the box's suite lock cannot be taken: "+base.ShownName(err.Error()))
		}
		return answer(record.SuiteRefused, "the box's suite lock is not free ("+base.ShownName(held.Error())+")")
	}
	defer unlock()
	switch res := SessionProbe(w); res.Exit {
	case 0:
		if err := s.clearEscalation(); err != nil {
			return answer(record.SuiteCannot, "the box's open escalation could not be cleared: "+base.ShownName(err.Error()))
		}
		run()
		return answer(record.SuiteRan, "")
	case 1:
		return answer(record.SuiteRefused, "the admission probe refuses")
	default:
		return answer(record.SuiteCannot, "PROBE-ERROR rc="+res.Values["probe_exit"])
	}
}

// pacing reads how long a slice lasts and how long a call sleeps between two looks.
func (s *sessionAdmission) pacing() (slice, poll time.Duration, why string) {
	slice, ok := sessionSeconds(s.w.Env("AI_DLC_SUITE_ADMISSION_SLICE"), sessionSliceDefault)
	poll, ok2 := sessionSeconds(s.w.Env("AI_DLC_SUITE_ADMISSION_POLL"), sessionPollDefault)
	if !ok || !ok2 {
		return 0, 0, "AI_DLC_SUITE_ADMISSION_SLICE and AI_DLC_SUITE_ADMISSION_POLL take a number of seconds, a day at most"
	}
	return slice, poll, ""
}

func (s *sessionAdmission) line(format string, a ...any) {
	fmt.Fprintf(s.w.Stdout, sessionAdmitTag+format+"\n", a...)
}

func (s *sessionAdmission) refuse(format string, a ...any) base.Result {
	s.why = fmt.Sprintf(format, storyShown(a)...)
	return sessionCannot(s.w, sessionAdmitTag+format, a...)
}

func (s *sessionAdmission) answer(exit int, outcome string) base.Result {
	v := map[string]string{sessionOutcome: outcome}
	if s.a.Ticket != "" {
		v["ticket"] = s.a.Ticket
	}
	return base.Result{Exit: exit, Values: v}
}

// SessionAdmit runs the project's test suite. With no admission probe declared it runs at once. With one,
// one suite at a time runs on the box, and only while the probe admits it: a call waits inside one slice and
// then answers QUEUED, and the caller runs it again with the same ticket; six slices that end refused
// answer ESCALATE. Values: outcome (exit 0 passed; exit 1 failed, queued, escalate), suite_exit, ticket. The
// suite's own exit is the last line printed. A signal stops the suite before the lock is free. A call made
// inside an admitted suite runs its command at once.
func SessionAdmit(w base.World, args []string) base.Result {
	a, why := sessionAdmitParse(args)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", SessionAdmitVerb, base.ShownName(why))
		return base.Usage(w, SessionAdmitVerb)
	}
	s := &sessionAdmission{w: w, a: a, probe: record.SuiteProbeDeclared(w), verb: SessionAdmitVerb}
	if s.probe != "" || a.Capture != "" {
		if err := s.dirs(); err != nil {
			return s.refuse("%v", err)
		}
	}
	if a.Capture != "" {
		// The capture says which commit the suite ran on: the one where the suite runs, not where GIT_DIR points.
		var err error
		if s.git, err = base.OwnGitWorld(w, w.Cwd); err != nil {
			return s.refuse("the commit the suite would run on is not known: %v; the suite was not run", err)
		}
		if err := s.captureReady(); err != nil {
			return s.refuse("the capture could not be written: %v; the suite was not run", err)
		}
	}
	if s.probe == "" {
		s.a.Ticket = "" // no queue, so no ticket either
		return s.suite()
	}
	slice, poll, why := s.pacing()
	if why != "" {
		return s.refuse("%s", why)
	}
	return s.queue(slice, poll, s.suite)
}

// dirs finds where the box keeps its admission state and the suite logs.
func (s *sessionAdmission) dirs() error {
	at := s.w.Env("AI_DLC_SUITE_ADMISSION_DIR")
	if at == "" {
		home := s.w.Env("HOME")
		if home == "" {
			return errors.New("neither AI_DLC_SUITE_ADMISSION_DIR nor HOME is set")
		}
		at = home + "/.cache/ai-dlc/suite-admission"
	}
	var err error
	if s.state, err = base.PhysicalNew(s.w.FS, s.w.Cwd, at); err != nil {
		return err
	}
	s.logs = s.state + "/logs"
	if at := s.w.Env("AI_DLC_SUITE_LOG_DIR"); at != "" {
		s.logs, err = base.PhysicalNew(s.w.FS, s.w.Cwd, at)
	}
	return err
}

// captureReady finds what would keep the capture from being written before the suite is run for it.
func (s *sessionAdmission) captureReady() error {
	if err := s.w.FS.Mkdir(s.logs, 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(s.a.Capture, "/") {
		return errors.New(s.a.Capture + " names a directory")
	}
	if st, err := s.w.FS.Lstat(s.a.Capture); err == nil && st.IsLink {
		// The file the link leads to is written, and the link stays.
		to, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.a.Capture)
		if err != nil {
			return err
		}
		s.a.Capture = to
	}
	st, err := s.w.FS.Stat(s.a.Capture)
	if err == nil && !st.IsRegular {
		return errors.New(s.a.Capture + " is not a plain file")
	}
	if err != nil && !base.NothingThere(err) {
		return err
	}
	dir := s.a.Capture[:strings.LastIndex(s.a.Capture, "/")+1] + "."
	if st, err = s.w.FS.Stat(dir); err != nil {
		return err
	}
	if !st.IsDir {
		return errors.New(dir + " is not a directory")
	}
	return nil
}

// lockBox takes the box's one suite lock, without waiting.
func (s *sessionAdmission) lockBox() (unlock func(), held error) {
	return s.w.Lock(base.LockSpec{Dir: s.state + "/lock"})
}

// lockable is nil when this process can make a directory where the box's lock goes. When it cannot, waiting
// for another suite to end would never give it the lock.
func (s *sessionAdmission) lockable() error {
	at := s.state + "/lock-try." + strconv.Itoa(s.w.Pid)
	if err := s.w.FS.Mkdir(at, 0o755); err != nil {
		return err
	}
	return s.w.FS.Remove(at)
}

func (s *sessionAdmission) ticketPath() string {
	return s.state + "/tickets/" + s.a.Ticket + ".refusals"
}

// queue holds the box's lock while run runs. It answers run's result, or why the suite was not run: queued,
// escalate, or a refusal. With waits it never answers queued.
func (s *sessionAdmission) queue(slice, poll time.Duration, run func() base.Result) base.Result {
	w := s.w
	if err := w.FS.Mkdir(s.state+"/tickets", 0o755); err != nil {
		return s.refuse("%v", err)
	}
	if s.a.Ticket == "" {
		s.a.Ticket = "t" + w.Now().UTC().Format("20060102T150405Z") + "-" + strconv.Itoa(w.Pid)
	}
	s.line("TICKET %s", s.a.Ticket) // before any wait: a call that is cut off still leaves it
	n := 0
	data, err := w.FS.ReadFile(s.ticketPath())
	switch {
	case err == nil:
		n = sessionRefusals(string(data))
	case !base.NothingThere(err):
		return s.refuse("the ticket's count cannot be read: %v", err)
	}
	if n >= SessionMaxRefusals {
		return s.escalate()
	}

	for {
		deadline := w.Now().Add(slice)
		last := sessionLookBusy
		var held error
		for {
			var unlock func()
			// The lock is taken without waiting and held across the probe and the suite. It is free while this
			// call sleeps.
			if unlock, held = s.lockBox(); held != nil {
				if err := s.lockable(); err != nil {
					return s.refuse("the box's suite lock cannot be taken: %v; the suite was not run", err)
				}
				last = sessionLookBusy
			} else {
				res := SessionProbe(w)
				switch res.Exit {
				case 0:
					defer unlock() // the loops are left here
					if err := s.admitted(); err != nil {
						return s.refuse("the box's record of refusals could not be cleared, so the suite was not run: %v", err)
					}
					return run()
				case 1:
					unlock()
					last = sessionLookRefused
				default:
					unlock()
					return s.refuse("PROBE-ERROR rc=%s", res.Values["probe_exit"])
				}
			}
			wait, stop := sessionPause(w.Now(), deadline, poll)
			if stop {
				break
			}
			w.Sleep(wait)
		}
		reason := "refused"
		if last == sessionLookBusy {
			reason = "busy"
			fmt.Fprintf(w.Stderr, "%sthe last look: %s\n", sessionAdmitTag, base.ShownName(held.Error()))
		}
		if spent := sessionSpent(last, n); spent != n {
			n = spent
			if err := w.FS.WriteFile(s.ticketPath(), []byte(strconv.Itoa(n)+"\n"), 0o644); err != nil {
				return s.refuse("the ticket's count could not be written: %v", err)
			}
		}
		if s.waits {
			s.line("WAITING ticket=%s reason=%s refusals=%d/%d", s.a.Ticket, reason, n, SessionMaxRefusals)
		}
		if n >= SessionMaxRefusals {
			return s.escalate()
		}
		if !s.waits {
			s.line("QUEUED ticket=%s reason=%s refusals=%d/%d (run it again with --ticket %s)", s.a.Ticket, reason, n, SessionMaxRefusals, s.a.Ticket)
			return s.answer(1, "queued")
		}
		w.Sleep(max(poll, time.Second)) // a slice of no length must not spin
	}
}

func (s *sessionAdmission) openRecord() string { return s.state + "/escalation-open" }

// admitted clears what refusals left: this ticket's count, and the box's one open escalation.
func (s *sessionAdmission) admitted() error {
	if err := s.w.FS.Remove(s.ticketPath()); err != nil {
		return err
	}
	return s.clearEscalation()
}

func (s *sessionAdmission) clearEscalation() error {
	fs := s.w.FS
	// Taken away under another name first, so that a record another call is opening is never half removed.
	gone := s.openRecord() + ".cleared." + strconv.Itoa(s.w.Pid)
	if err := fs.Rename(s.openRecord(), gone); err != nil {
		if base.NothingThere(err) {
			return nil
		}
		return err
	}
	names, err := fs.ReadDir(gone)
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := fs.Remove(gone + "/" + n); err != nil {
			return err
		}
	}
	return fs.Remove(gone)
}

// escalate prints the one entry of this cause, or a reference to it when another ticket has printed it.
// The lead appends it: a seat may not write that file.
func (s *sessionAdmission) escalate() base.Result {
	w := s.w
	if s.noEntry {
		if err := w.FS.Remove(s.ticketPath()); err != nil {
			return s.refuse("the ticket's count could not be removed: %v", err)
		}
		return s.answer(1, "escalate")
	}
	if s.a.Sprint == "" && s.waits {
		return s.refuse("ESCALATE ticket=%s: the admission probe refused %d slices and the entry header needs a sprint number, --sprint <N>; the suite was not run", s.a.Ticket, SessionMaxRefusals)
	}
	if s.a.Sprint == "" {
		return s.refuse("ESCALATE ticket=%s needs --sprint <N> (the entry header must carry [S<N>]); run it again with --ticket %s --sprint <N>", s.a.Ticket, s.a.Ticket)
	}
	command, err := sessionQuote(w, s.a.Command)
	if err != nil {
		return s.refuse("%v", err)
	}
	unlock, err := w.Lock(base.LockSpec{Dir: s.state + "/escalation-lock", Wait: 10 * time.Second})
	if err != nil {
		return s.refuse("%v", err)
	}
	defer unlock()
	read := func(name string) (string, error) {
		data, err := w.FS.ReadFile(s.openRecord() + "/" + name)
		if err != nil && !base.NothingThere(err) {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	opened, err := read("ticket")
	if err != nil {
		return s.refuse("the open escalation cannot be read: %v", err)
	}
	if opened != "" && opened != s.a.Ticket {
		sprint, err := read("sprint")
		if err != nil {
			return s.refuse("the open escalation cannot be read: %v", err)
		}
		s.line("ESCALATE ticket=%s -- the open escalation for ticket %s already covers this cause; no new entry (the lead's entry [SUITE-ADMISSION] [S%s] [%s] stands)", s.a.Ticket, opened, sprint, opened)
		return s.answer(1, "escalate")
	}
	if opened == "" {
		err := w.FS.Mkdir(s.openRecord(), 0o755)
		if err == nil {
			err = w.FS.WriteFile(s.openRecord()+"/sprint", []byte(s.a.Sprint+"\n"), 0o644)
		}
		if err == nil {
			err = w.FS.WriteFile(s.openRecord()+"/ticket", []byte(s.a.Ticket+"\n"), 0o644)
		}
		if err != nil {
			return s.refuse("the escalation could not be recorded: %v", err)
		}
	}
	fmt.Fprint(w.Stdout, sessionEscalation(s.verb, s.a.Sprint, s.a.Ticket, s.probe, command, w.Now()))
	s.line("ESCALATE ticket=%s (append the entry above to %s)", s.a.Ticket, sessionPending)
	return s.answer(1, "escalate")
}

// suite runs the suite where the caller stands and says how it ended. With --capture the suite writes both its
// streams into its log itself, so that a call that is cut off leaves what the suite had said, and the capture is
// made from the log as it stands when the suite has ended: not from what a child it left running prints later.
func (s *sessionAdmission) suite() base.Result {
	w := s.w
	// bash runs the words as the command they are; a file with no interpreter line and a command that is
	// not there answer as they would in the caller's own shell.
	cmd := base.Cmd{Dir: w.Cwd, Argv: append([]string{"bash", "-c", `"$@"`, "bash"}, s.a.Command...), Stdout: w.Stdout, Stderr: w.Stderr,
		Group: base.GroupShared}
	if s.probe != "" {
		cmd.Group = base.GroupSharedINT // a run that holds the box's lock ends at an interrupt, whatever the suite makes of it
		cmd.Outlast = true              // and holds it until the suite has ended, also when only this program is told to end
		cmd.Env = []string{sessionAdmittedEnv + "=1"}
	}
	command, head, dirty, log := "", "unknown", false, ""
	if s.a.Capture != "" {
		quoted, err := sessionQuote(w, s.a.Command)
		if err != nil {
			return s.refuse("%v; the suite was not run", err)
		}
		command = strings.TrimSuffix(quoted, " ")
		if s.probe != "" {
			// The probe is a command of the project, and a call can wait in the queue: whose repository this is was asked before both.
			if s.git, err = base.OwnGitWorld(w, w.Cwd); err != nil {
				return s.refuse("the commit the suite would run on is no longer known: %v; the suite was not run", err)
			}
		}
		// The commit and the state of the tree the suite is about to run on, not what it leaves.
		at := base.Git(s.git, w.Cwd, "rev-parse", "HEAD")
		st := base.Git(s.git, w.Cwd, "status", "--porcelain", "--untracked-files=normal")
		if at.Err == nil && at.Exit == 0 && st.Err == nil && st.Exit == 0 {
			head, dirty = strings.TrimRight(string(at.Stdout), "\n"), len(st.Stdout) > 0
		}
		log = s.logs + "/suite-" + w.Now().UTC().Format("20060102T150405Z") + "-" + strconv.Itoa(w.Pid) + ".log"
		if err := w.FS.WriteFile(log, nil, 0o644); err != nil {
			return s.refuse("the suite's log cannot be written: %v; the suite was not run", err)
		}
		cmd.Stdout, cmd.Stderr, cmd.OutputFile = nil, nil, log
	}
	out := w.Run(cmd)
	if out.Err != nil {
		return s.refuse("the suite could not be run: %v", out.Err)
	}
	if log != "" {
		if err := s.capture(command, head, dirty, out.Exit, log); err != nil {
			s.line("SUITE-EXIT %d", out.Exit)
			return s.refuse("the suite ran and its capture was not written: %v (full log: %s)", err, log)
		}
	}
	s.line("SUITE-EXIT %d", out.Exit)
	res := s.answer(0, "passed")
	if out.Exit != 0 {
		res = s.answer(1, "failed")
	}
	res.Values["suite_exit"] = strconv.Itoa(out.Exit)
	return res
}

func (s *sessionAdmission) capture(command, head string, dirty bool, exit int, log string) error {
	data, err := s.w.FS.ReadFile(log)
	if err != nil {
		return err
	}
	text := sessionCaptureText(command, head, dirty, exit, data, base.ShownName(log))
	if err := s.w.FS.WriteFile(s.a.Capture, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Fprint(s.w.Stdout, text)
	return nil
}
