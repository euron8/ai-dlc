package hooks

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func init() { Attach("pause", evPrompt, 1, OperPause) }

// OperPause records what the operator typed and pauses the pipeline when it was typed to its lead. The
// record comes first and waits on nothing else. It never refuses a prompt: what could not be written is told
// to the operator.
func OperPause(w base.World, p Payload) Answer {
	at := operPauseStamp(w)
	raw := operPauseRaw(p.Prompt, p.Raw)
	origin, oerr := steer.OriginRead(w) // with an error no prompt is the harness's
	class := operPauseClassOf(raw, origin.Prefixes)
	var notes []string
	if class == operPauseProse {
		notes = append(operPauseRecord(w, origin, at, p.SessionID, raw), operPauseBare(w, at, p.SessionID, raw)...)
	}
	done := func(context string) Answer { return Answer{Context: context, Message: operPauseNotes(notes)} }

	live, err := operPauseLive(w)
	if err != nil {
		notes = append(notes, "it is not known whether a pipeline is live, so this message is taken as if one is: "+err.Error())
	}
	if !live {
		return done("")
	}
	skip := func(lines []string) Answer {
		if err := record.HandoffLogAppend(w, operPauseRow(at, operPauseKindSkipped, p.SessionID, lines...)); err != nil {
			notes = append(notes, "the flow log could not be written: "+err.Error())
		}
		return done("")
	}
	if class != operPauseProse {
		return skip(operPauseSkipClass(class, raw, oerr != nil))
	}
	if word := operPauseSession(w, p.TranscriptPath, raw); word != "" {
		return skip(operPauseSkipSession(word, raw))
	}
	routing, rerr := record.HandoffRoutingRead(w)
	notes = append(notes, operPauseRaise(w, operPauseRow(at, record.OperKindPause, p.SessionID, operPauseLines(raw, oerr != nil, rerr != nil)...))...)
	if rerr != nil {
		return done("")
	}
	context, _ := record.ProvenanceWrap(w, "ai-dlc-pause", evPrompt, routing.PromptPreamble+routing.BranchText)
	return done(context)
}

// operPauseStamp is the time of now as an entry's heading gives it.
func operPauseStamp(w base.World) string { return w.Now().UTC().Format("2006-01-02T15:04:05Z") }

// operPauseLive says whether a pipeline is live: its snapshot is a file. An answer that could not be had is
// live, with the error.
func operPauseLive(w base.World) (bool, error) {
	st, err := w.FS.Stat(record.SnapshotPath(w))
	if base.NothingThere(err) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	return st.IsRegular, nil
}

// operPauseRaise puts the flag up, then writes the row; the row's time stands for the pause also when the
// flag could not be written again. It returns what went wrong.
func operPauseRaise(w base.World, row string) (notes []string) {
	if err := record.HandoffPauseRaise(w); err != nil {
		notes = append(notes, "the pause flag could not be raised: "+err.Error())
	}
	if err := record.HandoffLogAppend(w, row); err != nil {
		notes = append(notes, "the flow log could not be written: "+err.Error())
	}
	return notes
}

// operPauseRecord appends the message to the history of requests. A message with nothing but a command is
// not recorded: it holds none of the operator's prose.
func operPauseRecord(w base.World, origin steer.Origin, at, session, raw string) (notes []string) {
	command, body := operPauseSplit(raw)
	if base.TrimSpaceC(body) == "" {
		return nil
	}
	to, notes := operPauseReply(w, command, body)
	if !strings.HasPrefix(command, "/") && steer.OperatorPrompt(origin, raw) == "" {
		to.Shared, to.Scope = nil, "" // the steering check holds these words for no decision
	}
	if err := record.HistoryRequestsAppend(w, record.DecHistFormat(operPauseEntry(at, session, command, body, to))); err != nil {
		notes = append(notes, "this message could not be recorded: "+err.Error())
	}
	return notes
}

// operPauseBare records an update command that has no body, which no history holds, where the updater looks for it: it ends
// an approval typed before it. Only such a command asks git anything.
func operPauseBare(w base.World, at, session, raw string) []string {
	if command, body := operPauseSplit(raw); command != "/ai-dlc-update" || base.TrimSpaceC(body) != "" {
		return nil
	}
	if err := record.UpdateBareAppend(w, at, session); err != nil {
		return []string{"this update command could not be recorded, so a merge approval typed before it may still stand: " + err.Error()}
	}
	return nil
}

// operPauseReply is the pending decisions a message is recorded for. The
// histories are read only when the message names one and may quote: they say which of its lines are quoted. With a history that cannot be read every line is its own.
func operPauseReply(w base.World, command, body string) (to operPauseReplyTo, notes []string) {
	entries, err := record.DecEntriesRead(w, record.DecPendingPaths(w)[:1])
	if err != nil {
		return to, []string{"this message is recorded without the decision it may answer: " + err.Error()}
	}
	own := body
	if len(operPauseIDs(body, entries)) > 0 {
		if lines, err := steer.OwnLines(w, "", "")(body); err != nil {
			notes = append(notes, "a quoted entry in this message is read as the operator's own words: "+err.Error())
		} else {
			own = operPauseOwn(lines)
		}
	}
	return operPauseAnswered(command, body, own, entries), notes
}

// operPauseAsks is the first of a text's runs that asks for a handoff, on one line. known is false when the pause-routing
// declaration cannot be read.
func operPauseAsks(w base.World, runs []string) (run string, asks, known bool) {
	known = true
	for _, r := range runs {
		// The bare word counts only as the whole run or its last sentence, so the run is judged on one line.
		r = record.OperOneLine(r)
		request, ok := record.HandoffRequest(w, r)
		if known = known && ok; known && request {
			return r, true, true
		}
	}
	return "", false, known
}

// operPauseSession is the word the pause is skipped with because of the session the message was typed in,
// "" when it pauses. The message itself decides when it is a pipeline or updater command; else the
// transcript does. One that is not there yet, in a directory that is, is a new session's. Any other
// transcript that cannot be read pauses.
func operPauseSession(w base.World, transcript, raw string) string {
	if m := operPauseCommanded(raw); m != steer.MarkerNone {
		return operPauseKindOf(steer.SessionFacts{Marker: m})
	}
	if transcript == "" {
		return ""
	}
	st, err := w.FS.Stat(transcript)
	if err != nil {
		dir := transcript[:strings.LastIndex(transcript, "/")+1]
		if dir == "" {
			dir = "."
		}
		if d, derr := w.FS.Stat(dir); errors.Is(err, fs.ErrNotExist) && derr == nil && d.IsDir {
			return operPauseNewSession
		}
		return ""
	}
	if !st.IsRegular {
		return ""
	}
	facts, err := steer.SessionKind(w, transcript)
	if err != nil {
		return ""
	}
	return operPauseKindOf(facts)
}
