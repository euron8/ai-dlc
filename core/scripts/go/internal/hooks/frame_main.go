package hooks

import (
	"fmt"
	"io"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// frameNoteEnv carries, from `launch`, the line that an earlier build of the program is answering.
const frameNoteEnv = "AI_DLC_HOOK_NOTE"

const frameProgram = "ai-dlc-hook"

func init() { base.SetMain(frameProgram, frameMain) }

// frameMain is the hook program: one payload on standard input, the table's rows that match it, one answer
// on standard output. Its one argument is the event the registration names, used only when the payload
// gives none. It sequences; every choice is in a *_decide.go file.
func frameMain(w base.World, args []string) (exit int) {
	// A git hook exports GIT_DIR and its like to all that runs under it, and a check answers for the project it stands
	// in: no git started here gets them, so base.OwnGitWorld refuses none. Env still shows them, because the command a
	// check judges can name them.
	w = base.GitWorld(w)
	start := w.Now() // the process clock runs from here, before anything is read
	arg := ""
	if len(args) > 0 {
		arg = args[0]
	}
	event := arg
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: the frame could not answer: %v\n", frameProgram, p)
			exit = frameFailExit(event, base.FrameIsEvent)
		}
	}()

	// The clock covers the read too: a payload that never ends must not hold the program until the harness
	// cuts it off. Until the payload names the event, the clock is the registration's event's.
	run := frameRunner{w: w, end: start.Add(frameClockOf(frameTable, frameFloor, arg))}
	run.expired = frameAlarm(w, run.end)
	type frameRead struct {
		raw []byte
		err error
	}
	got := make(chan frameRead, 1)
	go func() {
		b, err := io.ReadAll(w.Stdin)
		got <- frameRead{b, err}
	}()
	var in frameRead
	select {
	case in = <-got:
	case <-run.expired:
		select {
		case in = <-got:
		default:
			fmt.Fprintf(w.Stderr, "%s: the payload did not end in time\n", frameProgram)
			return frameFailExit(arg, base.FrameIsEvent)
		}
	}
	raw := in.raw
	p, parseErr := frameParse(raw)
	if in.err != nil {
		parseErr = fmt.Errorf("the payload cannot be read: %v", in.err)
	}
	frameCapture(w, p.Event, raw)
	ev, ok, why, eventNote := frameEvent(p.Event, parseErr, arg, base.FrameIsEvent)
	if !ok {
		fmt.Fprintf(w.Stderr, "%s: %s\n", frameProgram, base.ShownName(why))
		return frameFailExit(arg, base.FrameIsEvent)
	}
	event = ev
	if event != arg {
		// The payload's event is the one that is run, and its limit is the one that counts.
		run.end = start.Add(frameClockOf(frameTable, frameFloor, event))
		run.expired = frameAlarm(w, run.end)
	}

	total := frameTotal{Event: event, StopActive: event == evStop && p.StopHookActive}
	for _, sel := range frameSelect(frameTable, event, p.MatchField, 1) {
		if r, ran := run.row(sel, p, &total); ran {
			total.add(r)
		}
	}
	if !total.denied() {
		second := frameSelect(frameTable, event, p.MatchField, 2)
		// The second phase's rows share one wait: the largest among them, counted from here.
		var waits []Row
		for _, sel := range second {
			waits = append(waits, sel.Row)
		}
		if most := frameLargestWait(waits); most > 0 {
			run.shared = w.Now().Add(most)
		}
		for _, sel := range second {
			r, ran := run.row(sel, p, &total)
			if !ran {
				continue
			}
			total.add(r)
			if total.denied() {
				break
			}
			if r.Failed == "" && len(r.Answer.Rewrite) > 0 && len(total.Rewrite) > 0 {
				// The rewrite was checked to be JSON when it was added; the rows after it see the call
				// as rewritten so far.
				if next, err := frameWithInput(p, total.Rewrite); err == nil {
					p = next
				}
			}
		}
	}

	stdout, stderr := frameRender(total, w.Env(frameNoteEnv), eventNote)
	if len(stderr) > 0 {
		w.Stderr.Write(stderr)
	}
	if len(stdout) > 0 {
		if _, err := w.Stdout.Write(stdout); err != nil {
			// An answer that did not go out must not read as "nothing to say" with exit 0. When the reader is
			// gone the process is already ending with 141; this exit is for any other failure of the write.
			fmt.Fprintf(w.Stderr, "%s: the answer could not be written: %s\n", frameProgram, base.ShownName(err.Error()))
			return frameFailExit(event, base.FrameIsEvent)
		}
	}
	return 0
}

// frameAlarm is a channel that closes when the World's clock reaches end.
func frameAlarm(w base.World, end time.Time) chan struct{} {
	expired := make(chan struct{})
	go func() {
		if left := end.Sub(w.Now()); left > 0 {
			w.Sleep(left)
		}
		close(expired)
	}()
	return expired
}

// frameRunner runs rows where the frame can stop waiting for them: one clock for the whole process.
type frameRunner struct {
	w       base.World
	end     time.Time
	shared  time.Time // the second phase's start plus the largest Wait among its rows; zero before it
	expired chan struct{}
}

type frameDone struct {
	answer Answer
	failed string
}

// row runs one chosen row. ran is false for a row with nothing attached, which is skipped. A row that
// panics, whose matcher is broken, or that has not answered when the clock runs out could not run; so could
// every row the clock left no time to start.
func (fr frameRunner) row(sel frameSel, p Payload, total *frameTotal) (res frameResult, ran bool) {
	f := frameFuncOf(sel.Row)
	if f == nil {
		return frameResult{}, false
	}
	res = frameResult{Row: sel.Row}
	if sel.Broken != "" {
		res.Failed = sel.Broken
		return res, true
	}
	select {
	case <-fr.expired:
		res.Failed = frameTimeUp
		return res, true
	default:
	}
	p.ContextLeft = total.contextLeft()
	shared := time.Time{}
	if sel.Row.Phase == 2 {
		shared = fr.shared
	}
	p.Deadline = frameDeadline(fr.w.Now(), fr.end, shared, sel.Row.Wait)
	rw := fr.w
	rw.Stdout = io.Discard // the one object on standard output is the frame's to print
	done := make(chan frameDone, 1)
	go func() {
		defer func() {
			if v := recover(); v != nil {
				// A failure is told from an answer by this text being there: it is never empty.
				text := fmt.Sprint(v)
				if base.TrimSpaceC(text) == "" {
					text = "it panicked with no text"
				}
				done <- frameDone{failed: text}
			}
		}()
		done <- frameDone{answer: f(rw, p)}
	}()
	select {
	case d := <-done:
		res.Answer, res.Failed = d.answer, d.failed
	case <-fr.expired:
		select {
		case d := <-done:
			res.Answer, res.Failed = d.answer, d.failed
		default:
			res.Failed = frameTimeUp
		}
	}
	// A block whose nonce is not stored fails the check the lead is told to make; the hook that wrote it drops
	// that error, so it is said here, to the operator.
	if res.Failed == "" && record.ProvenanceUnstored(fr.w, res.Answer.Context) {
		line := "AI/DLC: the context block just given carries a provenance nonce that is not in " +
			record.ProvenancePath(fr.w) + " (or that file cannot be read), so it will not verify, although an AI/DLC hook wrote it."
		if res.Answer.Message != "" {
			line = res.Answer.Message + "\n" + line
		}
		res.Answer.Message = line
	}
	return res, true
}
