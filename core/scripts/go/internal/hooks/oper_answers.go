package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func init() { Attach("answer-capture", evPost, 1, OperAnswers) }

// OperAnswers records what the operator answered to each question of one call, one entry an answer, in the
// call's order, and raises the pause when an answer asks for a handoff while a pipeline is live. An
// entry of a history that an answer quotes asks for nothing. It never refuses and gives no feedback: what could
// not be written or known is told to the operator.
func OperAnswers(w base.World, p Payload) Answer {
	if p.ToolName != operAnswersTool {
		return Answer{}
	}
	at := operPauseStamp(w)
	pairs, why := operAnswersRead(p.ToolResponse)
	var notes []string
	if why != "" {
		notes = append(notes, "an operator answer may not be recorded: "+why)
	}
	var asked *operAnswersPair
	unknown := false
	split, noted := steer.OwnLines(w, "", ""), false
	for _, a := range pairs {
		if a.Null {
			notes = append(notes, "the harness gave no answer (null) to "+operAnswersNamed(a)+", so none is recorded")
		}
		if !operAnswersSays(a) {
			continue
		}
		if a.NotText {
			notes = append(notes, "the answer to "+operAnswersNamed(a)+" is not text; it is recorded as its JSON")
		}
		if err := record.HistoryAnswersAppend(w, record.DecHistFormat(operAnswersEntry(at, p.SessionID, p.ToolUseID, a))); err != nil {
			notes = append(notes, "the answer to "+operAnswersNamed(a)+" could not be recorded: "+err.Error())
		}
		runs, err := operPauseOwnRuns(split, a.Text)
		if err != nil && !noted {
			noted = true
			notes = append(notes, operPauseQuoteCounts+": "+err.Error())
		}
		run, asks, known := operPauseAsks(w, runs)
		unknown = unknown || !known
		if asks && asked == nil {
			asked = &operAnswersPair{Question: a.Question, Text: run}
		}
	}
	if unknown {
		notes = append(notes, "the pause-routing declaration cannot be read, so it is not known whether an answer asks for a handoff, and none paused the pipeline")
	}
	var out Answer
	if asked != nil {
		live, err := operPauseLive(w)
		if err != nil {
			notes = append(notes, "it is not known whether a pipeline is live, so it was paused: "+err.Error())
		}
		if live {
			notes = append(notes, operPauseRaise(w, operAnswersPauseRow(at, p.SessionID, p.ToolUseID, *asked))...)
			if r, err := record.HandoffRoutingRead(w); err != nil {
				notes = append(notes, "the lead was given no routing text for the handoff: "+err.Error())
			} else {
				out.Context, _ = record.ProvenanceWrap(w, "ai-dlc-answer-capture", evPost, r.AnswerPreamble+r.BranchText)
			}
		}
	}
	out.Message = operPauseNotes(notes)
	return out
}
