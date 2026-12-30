package hooks

import (
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// The reply the turn ends on: is a question left in it as prose, and does it say what the operator must do.

const (
	lifeAskTool = "AskUserQuestion"
	// lifeRejected opens the result of a question the operator turned down; the apostrophe may be any character.
	lifeRejected = `^The user doesn.t want to proceed with this tool use`
)

var (
	lifeRejectedRe = regexp.MustCompile(lifeRejected)
	// lifeVetoRe is the heading of a decision the lead goes on with unless the operator vetoes it.
	lifeVetoRe = regexp.MustCompile(`^` + base.SpaceEitherClass + `*DECISION PENDING \x{2014} (DP-[0-9]+-[0-9]+) \x{2014} proceeding on \(Recommended\) unless you veto` + base.SpaceEitherClass + `*$`)
)

// opens says whether the line holds words given to the lead: any prompt with text, a harness prompt included,
// or a message typed while it was working.
func (r lifeRec) opens() bool {
	return !r.Line.Sidechain && (r.Role == "user" && !lifeStopBlank(r.Text) || !lifeStopBlank(r.Queued))
}

// lifeActionWords opens the line that names what the operator is to do.
const lifeActionWords = "Operator action:"

var lifeRemindersRe = regexp.MustCompile(`^(?:` + base.SpaceEitherClass + `*<system-reminder>(?s:.*?)</system-reminder>)+` + base.SpaceEitherClass + `*`)

// lifeLastWork is the lines after the last one that gave the lead new work: one that opens a turn, less what the
// harness raised by itself. harness is how such a prompt opens; a notice of an ended task and a typed command are new
// work, and what the harness puts ahead of a prompt is not read.
func lifeLastWork(recs []lifeRec, harness []string) []lifeRec {
	for i := len(recs) - 1; i >= 0; i-- {
		if !recs[i].opens() {
			continue
		}
		text := recs[i].Text
		if recs[i].Queued != "" {
			text = recs[i].Queued
		}
		text = lifeRemindersRe.ReplaceAllString(text, "")
		if !lifeStopBlank(text) && !slices.ContainsFunc(harness, func(p string) bool { return strings.HasPrefix(text, p) }) {
			return recs[i+1:]
		}
	}
	return recs
}

// lifeLastTurn is the lines after the last one that opens a turn; all of them when none does.
func lifeLastTurn(recs []lifeRec) []lifeRec {
	for i := len(recs) - 1; i >= 0; i-- {
		if recs[i].opens() {
			return recs[i+1:]
		}
	}
	return recs
}

// lifeReply is the last text of the turn, and whether a question was put to the operator with the tool in it.
// A question that was refused before it reached the operator is not one that was put.
func lifeReply(turn []lifeRec) (text string, asked bool) {
	refused := map[string]bool{}
	for _, r := range turn {
		for _, b := range r.Blocks {
			if b.Type == "tool_result" && b.IsError && !lifeRejectedRe.MatchString(lifeStr(b.Fields["content"])) {
				refused[b.ToolUseID] = true
			}
		}
	}
	for _, r := range turn {
		if r.Role != "assistant" || r.Line.Sidechain {
			continue
		}
		if !lifeStopBlank(r.Text) {
			text = r.Text
		}
		for _, b := range r.Blocks {
			asked = asked || b.Type == "tool_use" && b.Name == lifeAskTool && (b.ID == "" || !refused[b.ID])
		}
	}
	return text, asked
}

// lifeLastSaid is the last text any assistant line holds, one of blanks alone and a teammate's included. The
// handoff's resume block must stand in it too: words after the block may have buried it.
func lifeLastSaid(recs []lifeRec) string {
	for i := len(recs) - 1; i >= 0; i-- {
		if recs[i].Role == "assistant" && recs[i].Text != "" {
			return recs[i].Text
		}
	}
	return ""
}

// lifeFinalLine is a text's last line that is not blank.
func lifeFinalLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if !lifeStopBlank(lines[i]) {
			return lines[i]
		}
	}
	return ""
}

// lifeQuestionInProse says whether the turn ends on a question that was not put with the tool. A reply that
// ends on the block of one open decision of the pending file asks nothing: the lead goes on with it by itself.
// The timed form needs a time in the entry and a live wait, which is what wakes the lead then.
func lifeQuestionInProse(turn []lifeRec, pending []record.DecEntry, waiting bool) bool {
	text, asked := lifeReply(turn)
	if asked || !strings.Contains(lifeFinalLine(text), "?") {
		return false
	}
	id, timed := lifeDecisionBlock(text)
	if id == "" || timed && !waiting {
		return true
	}
	var mine []record.DecEntry
	for _, e := range pending {
		if e.ID == id {
			mine = append(mine, e)
		}
	}
	if len(mine) != 1 || !record.DecEntryOpen(mine[0]) {
		return true
	}
	return timed && (mine[0].ProceedsAt == "" || mine[0].ProceedsAt == "-")
}

// lifeDecisionBlock is the decision whose block ends a text: the last heading, with nothing but option lines
// after it. timed: the heading names the time the lead proceeds at.
func lifeDecisionBlock(text string) (id string, timed bool) {
	for _, l := range strings.Split(text, "\n") {
		switch veto, at := lifeVetoRe.FindStringSubmatch(l), steer.DecisionHeadingRe.FindStringSubmatch(l); {
		case veto != nil:
			id, timed = veto[1], false
		case at != nil:
			id, timed = at[1], true
		case !lifeStopBlank(l) && !steer.DecisionOptionRe.MatchString(l):
			id = ""
		}
	}
	return id, timed
}

// lifeRaisedFacts is what the arm for a pause the lead raised itself is decided on.
type lifeRaisedFacts struct {
	HeldOnce, Waiting, JobLive, ResumeRead bool
	Kind                                   lifeStopKind
	Turn                                   []lifeRec // the lines after the last one that opens a turn
	Work                                   []lifeRec // the lines after the last one that gave the lead new work
	Notified                               map[string]bool
	PauseName                              string    // the pause flag's file name
	LatestPause                            time.Time // the operator's newest pause in the flow log, zero with none; the flag's own time does not say who touched it
	LatestKnown                            bool      // LatestPause could be read; when not, it means nothing
}

// lifeRaisedStep is the arm: a pause the lead raised in this turn is held once when the reply names no operator
// action. It holds only a session known to be a pipeline lead's. A pause of the operator's after the lead's lets go;
// when the lead's has no time, or the operator's latest pause could not be read, none is known to be after it.
func lifeRaisedStep(f lifeRaisedFacts) bool {
	if f.HeldOnce || f.Kind != lifeKindLead || f.Waiting || f.JobLive || f.ResumeRead {
		return false
	}
	at, timed, touched := lifeFlagTouched(f.Work, f.PauseName)
	text, asked := lifeReply(f.Turn)
	if !touched || asked || lifeNamesAction(text) || lifeWatched(f.Work, f.Notified) {
		return false
	}
	return !(f.LatestKnown && timed && f.LatestPause.Unix() > at)
}

var (
	lifeActionRe    = regexp.MustCompile(`^` + base.SpaceEitherClass + `*` + lifeActionWords)
	lifeBlockEndRe  = regexp.MustCompile("^" + base.SpaceEitherClass + "*(-{4,}|```+|~~~+)" + base.SpaceEitherClass + "*$")
	lifeResumeWords = "/" + steer.SkillPipeline + " resume"
)

// lifeNamesAction says whether a reply tells the operator what to do: its last line names the resume command,
// opens as an operator action or closes a block, or its last paragraph asks or holds a decision's heading.
func lifeNamesAction(text string) bool {
	last := lifeFinalLine(text)
	if strings.Contains(last, lifeResumeWords) || lifeActionRe.MatchString(last) || lifeBlockEndRe.MatchString(last) {
		return true
	}
	lines := strings.Split(text, "\n")
	end := len(lines)
	for end > 0 && lifeStopBlank(lines[end-1]) {
		end--
	}
	for i := end - 1; i >= 0 && !lifeStopBlank(lines[i]); i-- {
		if strings.Contains(lines[i], "?") || strings.Contains(lines[i], "DECISION PENDING \u2014 DP-") {
			return true
		}
	}
	return false
}

// lifeFlagTouched says whether the lead wrote or removed the pause flag in these lines, and when the last such
// call ended: its result's time. timed is false when that cannot be read, when a call has no result yet and when one
// went on in the background; the call's own time does not stand in for it, because the touch is later than that. A
// result that is an error does not say that nothing was touched: a command line can raise the pause and fail after it.
func lifeFlagTouched(work []lifeRec, name string) (at int64, timed, touched bool) {
	calls, late := map[string]bool{}, false
	for _, r := range work {
		if r.Line.Sidechain {
			continue
		}
		for _, b := range r.Blocks {
			if b.Type == "tool_use" && r.Role == "assistant" && lifeTouches(b, name) {
				calls[b.ID], touched = true, true
			}
			if b.Type == "tool_result" && calls[b.ToolUseID] {
				if at, timed = lifeStopTime(r.Stamp); lifeStr(r.Result["backgroundTaskId"]) != "" {
					late = true // it still ran after its result
				}
				delete(calls, b.ToolUseID)
			}
		}
	}
	return at, timed && !late && len(calls) == 0, touched
}

// lifeTouches says whether a call writes or removes the flag: as its command is read, or as its text alone could
// say it, whatever starts the touch and however the write is spelled.
func lifeTouches(b record.TranscriptBlock, name string) bool {
	in := lifeObj(b.Fields["input"])
	if b.Name == "Write" || b.Name == "Edit" {
		return strings.Contains(lifeStr(in["file_path"]), name)
	}
	if b.Name != "Bash" {
		return false
	}
	text, flag := lifeStr(in["command"]), regexp.QuoteMeta(name)
	for _, re := range []string{
		`(^|[^A-Za-z0-9_.-])(touch|rm)` + base.SpaceEitherClass + `[^;&|\n]*` + flag,
		`>` + base.SpaceEitherClass + `*["']?[^\s;&|]*` + flag,
	} {
		if regexp.MustCompile(re).MatchString(text) {
			return true
		}
	}
	segs, _ := lifeCommandSegs(text, 0)
	for _, s := range segs {
		if p := s.Prog(); p == "touch" || p == "rm" {
			for _, w := range s.Words[1:] {
				if strings.HasSuffix(w.Text, name) {
					return true
				}
			}
		}
		for _, r := range s.Redirs {
			if strings.Contains(r.Op, ">") && strings.HasSuffix(r.Target.Text, name) {
				return true
			}
		}
		_, finish := shcmdVerb(s, state.SessionHandoffFinishVerb)
		_, blocked := shcmdVerb(s, state.SessionHandoffBlockedVerb)
		if finish || blocked || s.Prog() == shcmdOldHandoffRun && len(s.Words) > 1 && (s.Words[1].Text == "finish" || s.Words[1].Text == "blocked") {
			return true
		}
	}
	return false
}

// lifeWatched says whether a background command or a monitor started in these lines has not reported.
func lifeWatched(work []lifeRec, notified map[string]bool) bool {
	open := map[string]bool{}
	for _, r := range work {
		if r.Line.Sidechain {
			continue
		}
		for _, b := range r.Blocks {
			if b.Type == "tool_use" && (b.Name == "Monitor" || b.Name == "Bash" && string(lifeObj(b.Fields["input"])["run_in_background"]) == "true") {
				open[b.ID] = b.ID != "" && !notified[b.ID]
			}
			if b.Type == "tool_result" && b.IsError {
				delete(open, b.ToolUseID)
			}
		}
	}
	for _, on := range open {
		if on {
			return true
		}
	}
	return false
}
