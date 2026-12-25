package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// FrameContextCap is the most characters of joined context the harness delivers whole for one event. A
// row fits its own text to Payload.ContextLeft; the frame joins and never cuts.
const FrameContextCap = 10000

// frameJoin is what stands between two rows' texts.
const frameJoin = "\n\n"

// frameTimeUp is why a row could not run when the process clock ran out before it answered.
const frameTimeUp = "its time ran out"

// frameResult is what one row left: its answer, or why it could not run (a panic, a matcher that is no
// pattern, the clock).
type frameResult struct {
	Row    Row
	Answer Answer
	Failed string
}

// frameTotal is every row's answer so far, combined.
type frameTotal struct {
	Event      string
	StopActive bool // a Stop payload that says a stop hook already blocked this stop
	Deny       []string
	Allow      []string
	Context    []string
	ctxChecks  []string
	Message    []string
	Feedback   []string
	Terminal   string
	Rewrite    json.RawMessage
}

// frameCanBeDenied says whether a deny means anything on an event: a tool call can be refused, and a stop
// or a subagent's stop can be held.
func frameCanBeDenied(event string) bool {
	return event == evPre || event == evStop || event == evSub
}

// add takes one row's result into the total.
func (t *frameTotal) add(r frameResult) {
	if r.Failed == "" && r.Row.Phase == 2 && len(r.Answer.Rewrite) > 0 && !frameIsObject(r.Answer.Rewrite) {
		r.Failed = "its rewrite is not a JSON object"
	}
	if r.Failed != "" {
		text := r.Row.Check + " could not run: " + r.Failed
		switch {
		case !r.Row.CanDeny || !frameCanBeDenied(t.Event):
			t.Message = append(t.Message, text)
		case t.Event == evStop && t.StopActive:
			// Only for a failure to run, never for a deny the check decides: a stop that was already
			// blocked once is let through, so that a session can end.
			t.Message = append(t.Message, text+" (this stop was already held once, so it is let through)")
		default:
			t.Deny = append(t.Deny, text)
		}
		return
	}
	a := r.Answer
	if a.Deny != "" {
		if frameCanBeDenied(t.Event) {
			t.Deny = append(t.Deny, a.Deny)
		} else {
			t.Message = append(t.Message, fmt.Sprintf("%s answered a deny, which %s cannot take: %s", r.Row.Check, t.Event, a.Deny))
		}
	}
	if a.Allow != "" && t.Event == evPre {
		t.Allow = append(t.Allow, a.Allow)
	}
	if a.Context != "" {
		t.Context = append(t.Context, a.Context)
		t.ctxChecks = append(t.ctxChecks, r.Row.Check)
	}
	if a.Message != "" {
		t.Message = append(t.Message, a.Message)
	}
	if a.Feedback != "" {
		if t.Event == evPost {
			t.Feedback = append(t.Feedback, a.Feedback)
		} else {
			t.Message = append(t.Message, a.Feedback)
		}
	}
	t.Terminal += a.Terminal
	if len(a.Rewrite) > 0 {
		switch {
		case r.Row.Phase != 2 || t.Event != evPre:
			t.Message = append(t.Message, r.Row.Check+" gave a rewrite outside phase 2 of a tool call; it is not used")
		case a.Deny == "":
			t.Rewrite = append(json.RawMessage(nil), a.Rewrite...)
		}
	}
}

// frameIsObject says whether b is one JSON object: a tool's input is never anything else.
func frameIsObject(b []byte) bool {
	return json.Valid(b) && strings.HasPrefix(base.TrimSpaceC(string(b)), "{")
}

// denied says whether any row so far denied: phase 2 does not start, and a phase-2 deny ends it.
func (t *frameTotal) denied() bool { return len(t.Deny) > 0 }

// contextSize is the joined context's length in characters.
func (t *frameTotal) contextSize() int {
	n := 0
	for i, c := range t.Context {
		if i > 0 {
			n += utf8.RuneCountInString(frameJoin)
		}
		n += utf8.RuneCountInString(c)
	}
	return n
}

// contextLeft is how many characters the next row's context may have: what is left under the cap after the
// rows before it and the join that would stand in front of it. Never below 0.
func (t *frameTotal) contextLeft() int {
	left := FrameContextCap - t.contextSize()
	if len(t.Context) > 0 {
		left -= utf8.RuneCountInString(frameJoin)
	}
	if left < 0 {
		return 0
	}
	return left
}

// messages is every line for the operator, in order: the note `launch` gave (an earlier build is
// answering), a note of the frame's own, the rows' messages, and the notice that the joined context passed
// the cap.
func (t *frameTotal) messages(notes ...string) []string {
	var out []string
	for _, n := range notes {
		if n != "" {
			out = append(out, n)
		}
	}
	out = append(out, t.Message...)
	if n := t.contextSize(); n > FrameContextCap {
		out = append(out, fmt.Sprintf("ai-dlc-hook: the context for %s is %d characters, over the %d the harness delivers whole (from: %s)",
			t.Event, n, FrameContextCap, strings.Join(t.ctxChecks, ", ")))
	}
	return out
}
