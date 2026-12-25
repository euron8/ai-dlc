package record

import "sort"

// InflightLiveAnswer says how far the live set can be believed. The zero value is "not known".
type InflightLiveAnswer int

const (
	InflightLiveUnknown InflightLiveAnswer = iota // a file the answer needs is missing or could not be read
	InflightLiveNone                              // the transcript was read and starts no teammate
	InflightLiveKnown                             // the set is IDs, which may be empty
)

// InflightLiveSet is the teammates that were dispatched and have not ended.
type InflightLiveSet struct {
	Answer InflightLiveAnswer
	// IDs are tool use ids, sorted. With InflightLiveUnknown they are the ones the files that were there do
	// not rule out, and there may be others.
	IDs     []string
	Missing []string // the files that were not there, when Answer or BareAnswer is InflightLiveUnknown
	// Lines (and meta files) that were not a JSON object and so could say nothing.
	SkippedTranscript, SkippedSpawn, SkippedStopped, SkippedMeta int
	// Completed are the dispatches this answer left out ONLY because a completed task notification closed
	// them. The reading with no notification subtracted is BareAnswer with IDs and Completed together: a
	// notification can turn "not known" into "known", so the two answers can differ.
	Completed  []string
	BareAnswer InflightLiveAnswer
}

// InflightLiveInput is what the files hold.
type InflightLiveInput struct {
	Dispatched []TranscriptDispatch // by the session itself
	Metas      []TranscriptSubagent
	NoMetas    bool // there is no directory of teammates
	Spawned    []SpawnRow
	NoSpawned  bool // there is no spawn ledger
	Stopped    []SpawnStoppedRow
	DamagedIDs []string // ids named on damaged lines of the stopped-teammate ledger
	// How many spawn-ledger lines and meta files could not be read as an object. A dispatch whose row or
	// meta file is missing while some could not be read may be the one they held.
	SkippedSpawn, SkippedMeta int
	// Completed are the dispatches a completed task notification in the transcript closed: such a teammate
	// has ended even where no row of the stopped-teammate ledger says so.
	Completed []string
}

// InflightLiveDecide: a teammate is live when it was dispatched, by the session or by a teammate the session
// dispatched (one level, never deeper), is in the spawn ledger with a role, has a meta file, and has no row in
// the stopped-teammate ledger. A dispatch that was refused has neither of the middle two. A missing ledger or
// directory answers "not known" only while a teammate may be left that the other files do not rule out.
func InflightLiveDecide(in InflightLiveInput) (answer InflightLiveAnswer, ids []string) {
	if len(in.Dispatched) == 0 {
		return InflightLiveNone, nil
	}
	spawned := map[string]bool{}
	for _, r := range in.Spawned {
		if inflightLiveRow(r) {
			spawned[r.ToolUseID] = true
		}
	}
	agentOf := map[string]string{}
	for _, m := range in.Metas {
		if m.ToolUseID != "" {
			agentOf[m.ToolUseID] = m.AgentID
		}
	}
	started := map[string]bool{}
	dispatchers := map[string]bool{}
	for _, d := range in.Dispatched {
		agent, hasMeta := agentOf[d.ID]
		if hasMeta {
			dispatchers[agent] = true
		}
		if (in.NoSpawned || spawned[d.ID]) && (in.NoMetas || hasMeta) {
			started[d.ID] = true
		}
	}
	// Two meta files can name one dispatch (a teammate that was resumed): each of their agents dispatches.
	bySession := map[string]bool{}
	for _, d := range in.Dispatched {
		bySession[d.ID] = true
	}
	for _, m := range in.Metas {
		if m.ToolUseID != "" && bySession[m.ToolUseID] {
			dispatchers[m.AgentID] = true
		}
	}
	ended := map[string]bool{}
	for _, r := range in.Stopped {
		ended[r.ToolUseID] = true
	}
	for _, id := range in.DamagedIDs {
		ended[id] = true
	}
	for _, id := range in.Completed {
		ended[id] = true
	}
	unknown := len(started) > 0 && inflightLiveOpen(in, started, ended)
	// A damaged spawn line or meta file says nothing, so it cannot rule a teammate out: a dispatch that
	// has not ended and lacks exactly what a damaged line could have held is not known to be absent.
	anyRow := map[string]bool{}
	for _, r := range in.Spawned {
		anyRow[r.ToolUseID] = true
	}
	for _, d := range in.Dispatched {
		if ended[d.ID] || started[d.ID] {
			continue
		}
		if anyRow[d.ID] && !spawned[d.ID] {
			continue // its row is there and binds no role: it is known not to be a teammate
		}
		_, hasMeta := agentOf[d.ID]
		noRow := !in.NoSpawned && !spawned[d.ID]
		noMeta := !in.NoMetas && !hasMeta
		if (noRow && in.SkippedSpawn > 0 || !noRow) && (noMeta && in.SkippedMeta > 0 || !noMeta) {
			unknown = true
		}
	}
	// A teammate's OWN dispatch is named only by its ledger row: one lost to a damaged line cannot be
	// told from none, and it stays outside this answer (the caller has the skipped counts).
	for _, r := range in.Spawned {
		if _, hasMeta := agentOf[r.ToolUseID]; inflightLiveRow(r) && hasMeta && r.ParentAgentID != "" && dispatchers[r.ParentAgentID] {
			started[r.ToolUseID] = true
		}
	}
	for id := range started {
		if !ended[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if unknown {
		return InflightLiveUnknown, ids
	}
	return InflightLiveKnown, ids
}

// inflightLiveRow: the row records a dispatch bound to a role, in the one version of the row there is.
func inflightLiveRow(r SpawnRow) bool {
	return r.V == 1 && transcriptPresent(r.Fields["role"]) && r.ToolUseID != ""
}

// inflightLiveOpen: a file is missing, and what is there leaves a teammate that may be live. A nested one is
// linked to its dispatcher by both files, so with one of them gone every teammate the other names counts until
// it has ended; with both gone nothing can say.
func inflightLiveOpen(in InflightLiveInput, started, ended map[string]bool) bool {
	switch {
	case in.NoSpawned && in.NoMetas:
		return true
	case in.NoSpawned:
		for _, m := range in.Metas {
			if m.ToolUseID != "" && !ended[m.ToolUseID] {
				return true
			}
		}
	case in.NoMetas:
		for id := range started {
			if !ended[id] {
				return true
			}
		}
		for _, r := range in.Spawned {
			if inflightLiveRow(r) && r.ParentAgentID != "" && !ended[r.ToolUseID] {
				return true
			}
		}
	}
	return false
}
