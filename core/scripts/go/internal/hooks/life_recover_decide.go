package hooks

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/gate"
	"ai-dlc/internal/record"
)

const (
	lifeRecoverPathMax     = 300 // characters of a step file's path; a longer one is not usable
	lifeRecoverPositionMax = 1200
)

// lifeRecoverStepValue is the step file the position gives, "" for none. A name taken from outside the
// position section is read as a position bullet's is.
func lifeRecoverStepValue(r record.SnapshotPositionReading) string {
	if r.Ambiguous || !r.Loose {
		return r.StepFile
	}
	d := record.SnapshotParse([]byte("## " + record.SnapshotSectionPosition + "\n- current_step: " + r.StepFile + "\n"))
	return record.SnapshotPosition(d).StepFile
}

// lifeRecoverUsable says whether a step file's name can stand in the block and in the marker as it is: a
// name that would have to be changed there would mandate another file.
func lifeRecoverUsable(name string) bool {
	return name != "" && lifeRecoverPlain(name) == name && lifeRecoverLen(name) <= lifeRecoverPathMax
}

var (
	lifeRecoverSubRE    = regexp.MustCompile(`^[ \t\v\f\r]*- sub_step: ([A-Za-z0-9._-]+\.md#[A-Za-z0-9._-]+)[ \t\v\f\r]*$`)
	lifeRecoverRangesRE = regexp.MustCompile(`^1-([1-9][0-9]{0,8}) ([1-9][0-9]{0,8})-([1-9][0-9]{0,8})$`)
)

// lifeRecoverSubStep is the sub-step of a step file, "<file>.md#<section>", when the position carries exactly
// one and it names that file; else "".
func lifeRecoverSubStep(d record.SnapshotDoc, stepFile string) string {
	span, n := d.Section(record.SnapshotSectionPosition)
	if n != 1 {
		return ""
	}
	var found []string
	for _, l := range d.Lines[span.Line+1 : span.End] {
		if m := lifeRecoverSubRE.FindStringSubmatch(l); m != nil {
			found = append(found, m[1])
		}
	}
	if len(found) != 1 || lifeRecoverLen(found[0]) > lifeRecoverPathMax {
		return ""
	}
	file, _, _ := strings.Cut(found[0], "#")
	if file != stepFile[strings.LastIndex(stepFile, "/")+1:] {
		return ""
	}
	return found[0]
}

// lifeRecoverRangesOK says whether a text is two ranges that follow one another, the first from line 1.
func lifeRecoverRangesOK(ranges string) bool {
	m := lifeRecoverRangesRE.FindStringSubmatch(ranges)
	if m == nil {
		return false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	c, _ := strconv.Atoi(m[3])
	return a < b && b <= c
}

// lifeRecoverPosition is the text of the position section, at most most bytes of it.
func lifeRecoverPosition(d record.SnapshotDoc, most int) string {
	var lines []string
	for _, s := range d.Sections {
		if strings.HasPrefix(s.Name, record.SnapshotSectionPosition) {
			lines = append(lines, d.Lines[s.Line+1:s.End]...)
		}
	}
	text := strings.Join(lines, "\n")
	if len(text) > most {
		text = text[:most]
	}
	text = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	return base.TrimRightSpaceC(text)
}

// lifeRecoverTimed is one line for each entry that is an open timed decision.
func lifeRecoverTimed(entries []record.DecEntry, now time.Time) []string {
	var out []string
	for _, e := range entries {
		if !record.DecEntryOpen(e) {
			continue
		}
		line := "- " + lifeRecoverCut(e.ID, 40)
		switch at := base.TrimBlank(lifeRecoverPlain(e.ProceedsAt)); {
		case record.DecEntryDue(e, now):
			line += " proceeds at " + at + " -- DUE NOW"
		case at == "" || at == "-":
			line += " gives no time to proceed at"
		default:
			line += " proceeds at " + lifeRecoverCut(at, 60)
		}
		out = append(out, line)
	}
	return out
}

// lifeRecoverSlice is the snapshot without its activity section; "" when the whole snapshot fits one Read or
// the rest does not.
func lifeRecoverSlice(snapshot []byte) string {
	if len(snapshot) <= lifeReadChunk {
		return ""
	}
	var b strings.Builder
	skip := false
	for _, l := range strings.SplitAfter(string(snapshot), "\n") {
		if strings.HasPrefix(l, "## ") {
			skip = strings.TrimSuffix(l, "\n") == "## "+record.SnapshotSectionActivity
		}
		if !skip {
			b.WriteString(l)
		}
	}
	if b.Len() > lifeReadChunk {
		return ""
	}
	return b.String()
}

// lifeRecoverLimit is the harness's limit, or a lower one that the environment sets.
func lifeRecoverLimit(env string) int {
	return min(lifeRecoverNumber(env, FrameContextCap), FrameContextCap)
}

func lifeRecoverNumber(env string, otherwise int) int {
	for i := 0; i < len(env); i++ {
		if !base.IsDigitC(env[i]) {
			return otherwise
		}
	}
	if n, err := strconv.Atoi(env); err == nil {
		return n
	}
	return otherwise
}

var lifeRecoverNonceRE = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,79}$`)

// What one call of the lead means for a gate.
const (
	lifeRecoverOpens   = 'O' // a gate opens
	lifeRecoverCloses  = 'C' // it is closed
	lifeRecoverReturns = 'V' // the lead works on it
	lifeRecoverWhole   = 'W' // a step file is read whole
	lifeRecoverPart    = 'P' // a part of one is read
)

type lifeRecoverEvent struct {
	Kind   rune
	At     string // the time of the call's line, on an open
	Step   string // on a Read: the step's name as it was asked for
	Failed bool   // a Read that was refused or failed
}

var lifeRecoverStepRE = regexp.MustCompile(`skills/ai-dlc(?:-update)?/steps/([A-Za-z0-9_.-]+)\.md$`)

// lifeRecoverEvents is what the calls of a transcript mean for a gate, in order.
func lifeRecoverEvents(lines []record.TranscriptLine) []lifeRecoverEvent {
	failed := map[string]bool{}
	for _, l := range lines {
		for _, b := range l.Blocks() {
			if b.IsError && b.ToolUseID != "" {
				failed[b.ToolUseID] = true
			}
		}
	}
	var out []lifeRecoverEvent
	for _, l := range lines {
		if l.Type != "assistant" {
			continue
		}
		for _, b := range l.Blocks() {
			if b.Type != "tool_use" {
				continue
			}
			switch b.Name {
			case "Bash":
				command, _ := shcmdCommand(Payload{ToolInput: b.Fields["input"]})
				if kind := lifeRecoverCommand(command); kind != 0 {
					var at string
					_ = json.Unmarshal(l.Fields["timestamp"], &at) // a line without a time binds to no gate
					out = append(out, lifeRecoverEvent{Kind: kind, At: at})
				}
			case "Read":
				var in map[string]json.RawMessage
				var path string
				if json.Unmarshal(b.Fields["input"], &in) != nil || json.Unmarshal(in["file_path"], &path) != nil {
					continue
				}
				m := lifeRecoverStepRE.FindStringSubmatch(path)
				if m == nil {
					continue
				}
				_, offset := in["offset"]
				_, limit := in["limit"]
				kind := lifeRecoverWhole
				if offset || limit {
					kind = lifeRecoverPart
				}
				out = append(out, lifeRecoverEvent{Kind: kind, Step: m[1], Failed: failed[b.ID]})
			}
		}
	}
	return out
}

// lifeRecoverCommand is what a command line means for a gate, 0 for nothing: its last open or close, else
// that it works on one. Text that was not read as commands counts as work, so that no gate is taken for left
// on its account.
func lifeRecoverCommand(command string) rune {
	if !strings.Contains(command, "gate") && !strings.Contains(command, "checkpoint") {
		return 0
	}
	first := FrameShell(command)
	reads := []FrameShellCmd{first}
	for _, h := range first.Heredocs {
		reads = append(reads, FrameShell(h))
	}
	var last rune
	works := false
	for _, c := range reads {
		works = works || c.Unread
		for _, s := range c.Segs {
			switch kind := lifeRecoverSegment(s); kind {
			case lifeRecoverOpens, lifeRecoverCloses:
				last = kind
			case lifeRecoverReturns:
				works = true
			}
		}
	}
	if last == 0 && works {
		return lifeRecoverReturns
	}
	return last
}

// lifeRecoverOldTransition is the file name the step from gate to gate had before the verbs.
const lifeRecoverOldTransition = "gate-transition" + shcmdExt

func lifeRecoverSegment(s FrameShellSeg) rune {
	for _, v := range []struct {
		verb string
		kind rune
	}{
		{record.CheckpointOpenVerb, lifeRecoverOpens}, {shcmdGateArms, lifeRecoverOpens},
		{record.CheckpointCloseVerb, lifeRecoverCloses}, {shcmdGateClose, lifeRecoverCloses},
		{record.CheckpointPutVerb, lifeRecoverReturns}, {record.CheckpointDoneVerb, lifeRecoverReturns},
		{record.CheckpointListVerb, lifeRecoverReturns},
	} {
		if _, ok := shcmdVerb(s, v.verb); ok {
			return v.kind
		}
	}
	if args, ok := shcmdOld(s, shcmdOldCheckpoint); ok {
		switch {
		case shcmdHas(args, "close"):
			return lifeRecoverCloses
		case shcmdHas(args, "open"):
			return lifeRecoverOpens
		case shcmdHas(args, "record"), shcmdHas(args, "done"), shcmdHas(args, "list"):
			return lifeRecoverReturns
		}
	}
	if args, ok := shcmdOld(s, shcmdOldGateRun); ok && len(args) > 0 {
		switch args[0].Text {
		case "arms":
			return lifeRecoverOpens
		case "close":
			return lifeRecoverCloses
		}
	}
	args, ok := shcmdVerb(s, gate.TransitionVerb)
	if !ok {
		args, ok = shcmdOld(s, lifeRecoverOldTransition)
	}
	if ok {
		var words []string
		for _, a := range args {
			if !strings.HasPrefix(a.Text, "-") {
				words = append(words, a.Text)
			}
		}
		if len(words) > 1 && words[1] == "3" {
			return lifeRecoverOpens
		}
	}
	return 0
}

// lifeRecoverLeaving is a gate the lead walked away from.
type lifeRecoverLeaving struct {
	To, GateStep string
	OpenedAt     string // the time of the call that opened it
}

// lifeRecoverLeft says whether the last gate opened was left when the events end: the lead read another step
// file whole and did not come back to the gate. A Read that failed loaded nothing and leaves no gate; it still
// shows a lead that turned back to one. The gate file, the shared procedures (a name that starts with
// "_"), route and handoff are read inside a gate and never leave one. Step names are compared without letter
// case, so that one file asked for by two names is one step.
func lifeRecoverLeft(events []lifeRecoverEvent) (lifeRecoverLeaving, bool) {
	var now, left lifeRecoverLeaving
	gate, main := false, ""
	whole := map[string]bool{}
	for _, e := range events {
		switch e.Kind {
		case lifeRecoverOpens:
			gate, left = true, lifeRecoverLeaving{}
			now = lifeRecoverLeaving{GateStep: main, OpenedAt: e.At}
		case lifeRecoverCloses:
			gate, left = false, lifeRecoverLeaving{}
		case lifeRecoverReturns:
			left = lifeRecoverLeaving{}
		default:
			step := base.LowerASCII(e.Step)
			switch {
			case step == "gate-validation":
				left = lifeRecoverLeaving{}
				continue
			case strings.HasPrefix(step, "_"), step == "route", step == "handoff":
				continue
			}
			isWhole := e.Kind == lifeRecoverWhole
			if isWhole && !e.Failed && gate && now.GateStep != "" && step != base.LowerASCII(now.GateStep) {
				left = lifeRecoverLeaving{To: e.Step, GateStep: now.GateStep, OpenedAt: now.OpenedAt}
			}
			if isWhole || !whole[step] {
				main = e.Step
			}
			if isWhole {
				whole[step] = true
			}
		}
	}
	return left, left.To != ""
}

var lifeRecoverMintRE = regexp.MustCompile(`-([0-9]{8}T[0-9]{6}Z)$`)

// lifeRecoverBound says whether a nonce was made within two minutes of the call that opened the gate: the
// marker then names the gate the transcript shows, and no other session's.
func lifeRecoverBound(nonce, openedAt string) bool {
	m := lifeRecoverMintRE.FindStringSubmatch(nonce)
	if m == nil || !strings.HasSuffix(openedAt, "Z") {
		return false
	}
	made, err := time.Parse("20060102T150405Z", m[1])
	if err != nil {
		return false
	}
	opened, err := time.Parse(time.RFC3339, openedAt)
	if err != nil {
		return false
	}
	return made.Sub(opened.Truncate(time.Second)).Abs() <= 2*time.Minute
}
