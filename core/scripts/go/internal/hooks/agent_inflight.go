package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// agentFlightLaunchRow writes the lead's In-Flight row of a dispatch that ran. When it cannot, it tells the lead so,
// with the command that writes the row: the agent runs whether or not its row is there.
func agentFlightLaunchRow(w base.World, p Payload) Answer {
	f, ok := agentFlightOf(p)
	if p.Event != evPost || !ok {
		return Answer{}
	}
	on, err := agentFlightsOn(w, p)
	if err != nil {
		return Answer{Message: agentFlightUnread(f, err)}
	}
	if !on {
		return Answer{}
	}
	ledger, err := w.FS.ReadFile(record.SpawnLedgerPath(w))
	if err != nil && !base.NothingThere(err) {
		return Answer{Message: agentFlightUnread(f, err)}
	}
	row, ok := agentFlightLedgerRow(ledger, f.Use)
	if !ok {
		return Answer{}
	}
	c := agentCallOf(p)
	f.Role = agentFlightRole(row, c.Type)
	brief, expanded, briefErr := agentBrief(w, c.Prompt)
	text := c.Prompt
	if expanded {
		text += "\n" + string(brief)
	}
	f.Deliverable = agentFlightFile(text, row)
	at := round.WaitDispatchTime(agentFlightWorld(w, p), f.Use, "")
	if at.Found {
		f.Time = at.TS
	}
	if briefErr != nil {
		f.Deliverable = ""
		return Answer{Feedback: agentFlightAdvice(f, "the brief its prompt names could not be read: "+base.ShownName(briefErr.Error()), false)}
	}
	if f.Status == record.SnapshotStatusDelivered && !agentFlightThere(w, f.Deliverable) {
		return Answer{} // a foreground call that left no file: nothing is in flight
	}
	if f.Deliverable == "" {
		return Answer{Feedback: agentFlightAdvice(f, "the brief carries no `"+record.BriefDeliverableKey+" <path>` line with a path, and the spawn ledger row carries no mark_file.", false)}
	}
	if !at.Found {
		return Answer{Feedback: agentFlightAdvice(f, "`"+base.Command(round.WaitDispatchTsVerb, base.ShellWord(f.Use))+"` gives no ledger time: "+base.ShownName(at.Why), false)}
	}
	table, _, err := record.InflightRead(w)
	if err != nil {
		return Answer{Feedback: agentFlightAdvice(f, "the snapshot could not be read: "+base.ShownName(err.Error()), false)}
	}
	op := []string{"--row-add", f.row()}
	if _, _, _, there := table.RowOf(f.key()); there {
		if f.Status != record.SnapshotStatusDelivered {
			return Answer{}
		}
		op = []string{"--row-status", f.key(), f.Status}
	}
	res := agentFlightWrite(w, p, op...)
	if res.Exit == 0 {
		if says := res.Values[record.SnapshotUnrecordedKey]; says != "" {
			// Context and not Feedback, which would block: the row is there, and nothing is to be done again.
			return Answer{Context: "The row was written: do not write it again. What the write did not do:\n" + says}
		}
		return Answer{}
	}
	return Answer{Feedback: agentFlightAdvice(f, "`"+base.Command(record.SnapshotUpdateVerb, op[0])+"` was refused: "+agentFirstLines(string(res.PrintedErr)),
		res.Values[record.SnapshotRefusedKey] == record.SnapshotRefusedRowExists)}
}

// agentFlightStopRow sets the row of a teammate that ended to delivered, when its file is there. It never answers,
// whatever fails: an answer here could hold the teammate's stop.
func agentFlightStopRow(w base.World, p Payload) Answer {
	if p.Event != evSub || p.AgentID == "" {
		return Answer{}
	}
	if on, err := agentFlightsOn(w, p); err != nil || !on {
		return Answer{}
	}
	table, _, err := record.InflightRead(w)
	if err != nil {
		return Answer{}
	}
	_, status, file, ok := table.RowOf(p.AgentID)
	if ok && status == record.SnapshotStatusInFlight && agentFlightThere(w, strings.ReplaceAll(file, "`", "")) {
		agentFlightWrite(w, p, "--row-status", p.AgentID, record.SnapshotStatusDelivered)
	}
	return Answer{}
}

func agentFlightUnread(f agentFlight, err error) string {
	return "AI/DLC in-flight row: whether dispatch " + f.cell() + " is owed a row could not be judged, and none was written: " + base.ShownName(err.Error())
}

// agentFlightsOn says whether rows are written here: the project's step files say that a hook writes them, a
// pipeline run is in progress, and this session is not an update of AI/DLC.
func agentFlightsOn(w base.World, p Payload) (bool, error) {
	var said []byte
	for _, dir := range []string{agentStepsDir, "/core/skills/ai-dlc/steps/"} {
		data, err := w.FS.ReadFile(w.Root + dir + agentProceduresDoc)
		if err == nil {
			said = data
			break
		}
		if !base.NothingThere(err) {
			return false, err
		}
	}
	if !strings.Contains(string(said), agentEraSentence) {
		return false, nil
	}
	if st, err := w.FS.Stat(record.SnapshotPath(w)); err != nil || !st.IsRegular {
		return false, writeUnless(err)
	}
	if p.TranscriptPath != "" {
		// A transcript that cannot be read shows no update: the row is written.
		if facts, err := steer.SessionKind(w, p.TranscriptPath); err == nil && facts.Marker == steer.MarkerUpdater {
			return false, nil
		}
	}
	return true, nil
}

// agentFlightThere says whether a deliverable is on disk with something in it.
func agentFlightThere(w base.World, file string) bool {
	if file == "" {
		return false
	}
	if !strings.HasPrefix(file, "/") {
		file = w.Root + "/" + file
	}
	st, err := w.FS.Stat(file)
	return err == nil && st.Size > 0
}

// agentFlightWorld is the world as the payload's session sees it: what is asked and written here is that session's.
func agentFlightWorld(w base.World, p Payload) base.World {
	if p.SessionID == "" {
		return w
	}
	env := w.Env
	w.Env = func(name string) string {
		if name == steer.SessionEnv {
			return p.SessionID
		}
		return env(name)
	}
	return w
}

// agentFlightWrite makes one change to the snapshot through its writer, as the payload's session.
func agentFlightWrite(w base.World, p Payload, op ...string) base.Result {
	w = agentFlightWorld(w, p)
	env := w.Env
	tenths := agentLockTenths(env(record.SnapshotLockTenthsEnv), w.Now(), p.Deadline)
	w.Env = func(name string) string {
		if name == record.SnapshotLockTenthsEnv {
			return tenths
		}
		return env(name)
	}
	return base.Call(w, record.SnapshotUpdateVerb, op...)
}
