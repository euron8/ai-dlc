package record

import (
	"encoding/json"

	regexp "ai-dlc/internal/base/lazyre"
)

// AdvisorConsultTool is the tool an agent without the built-in advisor consults with.
const AdvisorConsultTool = "mcp__advisor__consult"

// AdvisorGrant is what the transcript says about the built-in advisor tool.
type AdvisorGrant int

const (
	AdvisorGrantNone AdvisorGrant = iota // no line ever granted or withdrew it
	AdvisorGrantOn
	AdvisorGrantOff // withdrawn, or voided by a turn on a model that cannot run it
)

// AdvisorRoster is what the transcript says about the consult tool.
type AdvisorRoster int

const (
	AdvisorRosterNone    AdvisorRoster = iota // no line named it
	AdvisorRosterListed                       // the last line naming it added it
	AdvisorRosterRemoved                      // the last line naming it removed it
)

// AdvisorResult is what the last advisor call answered.
type AdvisorResult int

const (
	AdvisorResultNone AdvisorResult = iota
	AdvisorResultAnswered
	AdvisorResultUnavailable
)

// AdvisorState is the fold over a transcript so far. The zero value is the state before the first line.
type AdvisorState struct {
	Grant   AdvisorGrant
	Roster  AdvisorRoster
	Result  AdvisorResult
	Attempt int // line of the last built-in advisor call, 0 for none
	Consult int // line of the last consult, 0 for none
}

// Held: the agent holds the consult tool. The roster lists it, or no line names it and a consult is on disk.
func (s AdvisorState) Held() bool {
	return s.Roster == AdvisorRosterListed || s.Roster == AdvisorRosterNone && s.Consult > 0
}

// AdvisorEvent is what one content block means to an advisor gate.
type AdvisorEvent int

const (
	AdvisorEventNone AdvisorEvent = iota
	AdvisorEventAttempt
	AdvisorEventConsult
	AdvisorEventAnswered
	AdvisorEventUnavailable
)

var advisorOurModel = regexp.MustCompile(`(?i)claude|opus|sonnet|haiku|fable`)

// AdvisorFold runs the fold over lines in file order. A line that repeats earlier messages counts for nothing,
// kept or dropped by the reader; sidechain lines count when the reader kept them.
func AdvisorFold(lines []TranscriptLine) AdvisorState {
	var s AdvisorState
	for _, l := range lines {
		s = AdvisorStep(s, l)
	}
	return s
}

// AdvisorStep folds one line into the state. A gate that follows more than the advisor on the same pass calls
// it once per line, beside its own reading of the line.
func AdvisorStep(s AdvisorState, l TranscriptLine) AdvisorState {
	if l.Type == "assistant" && s.Grant == AdvisorGrantOn && advisorForeign(l.Model()) {
		s.Grant = AdvisorGrantOff
	}
	if l.Type == "attachment" {
		return advisorAttachment(s, l.Fields["attachment"])
	}
	for _, b := range AdvisorBlocks(l) {
		switch AdvisorBlockEvent(b) {
		case AdvisorEventAttempt:
			s.Attempt = l.N
		case AdvisorEventConsult:
			s.Consult = l.N
		case AdvisorEventAnswered:
			s.Result = AdvisorResultAnswered
		case AdvisorEventUnavailable:
			s.Result = AdvisorResultUnavailable
		}
	}
	return s
}

// advisorForeign: a turn on this model cannot have run the built-in advisor. A turn with no model, or the
// harness's own synthetic one, says nothing.
func advisorForeign(model string) bool {
	return model != "" && model != "<synthetic>" && !advisorOurModel.MatchString(model)
}

func advisorAttachment(s AdvisorState, raw json.RawMessage) AdvisorState {
	a, ok := transcriptObject(raw)
	if !ok {
		return s
	}
	switch transcriptString(a["type"]) {
	case "advisor_tool":
		s.Grant = AdvisorGrantOn
		if string(a["available"]) == "false" || transcriptString(a["toolChange"]) == "remove" {
			s.Grant = AdvisorGrantOff
		}
	case "deferred_tools_delta":
		// A line that both removes and adds it leaves it listed.
		if advisorNames(a["removedNames"]) {
			s.Roster = AdvisorRosterRemoved
		}
		if advisorNames(a["addedNames"]) {
			s.Roster = AdvisorRosterListed
		}
	}
	return s
}

func advisorNames(raw json.RawMessage) bool {
	for _, n := range transcriptList(raw) {
		if transcriptString(n) == AdvisorConsultTool {
			return true
		}
	}
	return false
}

// AdvisorBlocks are the content blocks a gate may credit on a line: every block of an assistant line but a tool
// result, and only the tool results of a user line. Any other line has none: it repeats earlier blocks, and
// crediting them again would move the last call later than it happened.
func AdvisorBlocks(l TranscriptLine) []TranscriptBlock {
	if l.Type != "assistant" && l.Type != "user" {
		return nil
	}
	var out []TranscriptBlock
	for _, b := range l.Blocks() {
		if (b.Type == "tool_result") == (l.Type == "user") {
			out = append(out, b)
		}
	}
	return out
}

// AdvisorBlockEvent is what one credited block means.
func AdvisorBlockEvent(b TranscriptBlock) AdvisorEvent {
	switch {
	case b.Type == "server_tool_use" && b.Name == "advisor":
		return AdvisorEventAttempt
	case b.Type == "tool_use" && b.Name == AdvisorConsultTool:
		return AdvisorEventConsult
	case b.Type == "advisor_tool_result":
		if c, ok := transcriptObject(b.Fields["content"]); ok && transcriptString(c["error_code"]) == "unavailable" {
			return AdvisorEventUnavailable
		}
		return AdvisorEventAnswered
	}
	return AdvisorEventNone
}
