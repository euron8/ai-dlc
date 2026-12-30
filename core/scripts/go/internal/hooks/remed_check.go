package hooks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func init() { Attach("gate-remediation-guard", evPre, 1, remedCheck) }

// remedCheck holds the lead back from repairing what a failing gate judged: while the newest gate pass records a
// failure nobody has repaired, waived or suppressed, the lead's edits of the artifacts, the documents and the
// gate's own records are refused, and a dispatched teammate's are not. It also refuses the lead's edits of
// product code in a pipeline session and a remediator's edit of the escalation record, and records who wrote
// which artifact.
//
// A question that cannot be answered refuses nothing, and a record that cannot be verified lifts nothing.
func remedCheck(w base.World, p Payload) Answer {
	c := remedCall{Tool: remedClean(p.ToolName), File: remedFile(p.ToolInput), Agent: remedClean(p.AgentID),
		Session: remedClean(p.SessionID), Transcript: remedClean(p.TranscriptPath), ToolUse: p.ToolUseID,
		Now: record.StatefileStampTime(w.Now())}
	if st, err := w.FS.Stat(record.SnapshotPath(w)); err != nil || st.IsDir {
		return Answer{} // no pipeline runs here
	}
	clock := remedClock{now: w.Now, end: p.Deadline}
	log := &remedLog{now: c.Now, session: c.Session}
	answer := remedDecide(w, clock, log, c)
	said := append(append([]string{answer.Message}, log.lost...), remedLogWrite(w, clock, log))
	answer.Message = strings.Join(slices.DeleteFunc(said, func(s string) bool { return s == "" }), frameJoin)
	return answer
}

// remedFile is the path a tool call names; "" when it names none.
func remedFile(input json.RawMessage) string {
	m, _ := remedObject(input)
	if v := m["file_path"]; !remedNull(v) && string(v) != "false" {
		return remedClean(remedText(v))
	}
	return ""
}

// remedLogWrite puts the call's events in the flow log, in one append, after the answer is known. A log that is not
// there yet is created only with the time to wait for another writer creating it. It returns "" when there was
// nothing to write or the row was written, else the sentence that tells the operator the row is not in the log and
// why. Such a row is not tried again. Nothing here changes what is allowed or refused.
func remedLogWrite(w base.World, clock remedClock, log *remedLog) string {
	if log.b.Len() == 0 {
		return ""
	}
	const lost = "gate-remediation-guard: this call's row is not in the flow log: "
	if _, err := w.FS.Stat(record.HandoffLogPath(w)); errors.Is(err, fs.ErrNotExist) && !clock.has(remedLogTime) {
		return lost + "too little time was left to start the log"
	}
	if err := record.HandoffLogAppend(w, log.b.String()); err != nil {
		return lost + err.Error()
	}
	return ""
}

func remedDecide(w base.World, clock remedClock, log *remedLog, c remedCall) Answer {
	if c.Agent != "" {
		if a := remedAgentCall(w, log, c); a.Deny != "" {
			return a
		}
		remedRecordAgent(w, log, c)
		return Answer{}
	}
	remedRecordLead(w, log, c)
	if !remedIsEdit(c.Tool) || c.File == "" {
		return Answer{}
	}
	place := remedPlaceOf(w, c.File)
	root := strings.TrimSuffix(w.Root, "/")
	if form, ok := remedDirForm(w, w.Root); ok {
		root = form.Held
	}
	product, ok, unsure := remedProductOf(w, place, root)
	where := "Tree: " + base.ShownName(product.Tree) + "; relative path: " + base.ShownName(product.Rel)
	if unsure != "" {
		where = "Not known: " + unsure
	}
	if unsure != "" && remedPipelineSession(w, clock, log, c, where) {
		log.event("LEAD_PRODUCT_EDIT_UNCHECKED", "Tool: "+c.Tool+" on "+base.ShownName(c.File), where,
			"Whether the file is in a worktree of this project was NOT checked. If it is product code there, the deny did not run.")
	}
	if ok && remedPipelineSession(w, clock, log, c, where) {
		log.event("LEAD_PRODUCT_EDIT_DENIED", "Tool denied: "+c.Tool, "Target: "+base.ShownName(c.File),
			where,
			"Session invoked /ai-dlc; the lead may not write product code (Rule 28)")
		return Answer{Deny: remedProductDeny(c.Tool, c.File, product)}
	}
	return remedGate(w, clock, log, c, remedHolds(place, w.Root, root))
}

// remedAgentCall refuses a remediator's edit of the escalation record. A dispatch whose definition cannot be read
// is not known to be a remediator's; one that readers disagree on is where one reader finds that name.
func remedAgentCall(w base.World, log *remedLog, c remedCall) Answer {
	if !remedIsEdit(c.Tool) || c.File == "" || c.Transcript == "" || !remedPendingFile(w, remedPlaceOf(w, c.File)) {
		return Answer{}
	}
	meta := record.TranscriptSubagentMetaPath(c.Transcript, c.Agent)
	if !remedRegular(w, meta) {
		return Answer{}
	}
	who, _ := record.TranscriptSubagentMeta(w, c.Transcript, c.Agent)
	role := who.CustomAgentType
	if role == "" {
		role = who.AgentType
	}
	if role != remedRole {
		data, err := w.FS.ReadFile(meta)
		if err != nil || !remedNamesRemediator(data) {
			return Answer{}
		}
	}
	log.event("REMEDIATOR_ESCALATION_EDIT_DENIED", "Tool denied: "+c.Tool, "Target: "+base.ShownName(c.File),
		"Agent: "+base.ShownName(c.Agent)+"; definition remediator, read from "+base.ShownName(meta),
		"A remediator records the correction as an escalated entry; the lead applies it")
	return Answer{Deny: remedPendingDeny(c.Tool, c.File, meta)}
}

// remedPendingFile says whether the edit is of the escalation record, by its name or by being the same file.
func remedPendingFile(w base.World, place remedPlace) bool {
	if remedPendingNamed(place) {
		return true
	}
	for _, f := range place.Leads {
		if same, err := w.FS.SameFile(f.Asked, strings.TrimSuffix(w.Root, "/")+"/"+remedPending); err == nil && same {
			return true
		}
	}
	return false
}

// remedPipelineSession says whether this is a pipeline session's lead: the transcript's last marker says so, or it
// has none and its attached skills name the pipeline and not the updater. What cannot be told refuses nothing;
// that the time ran out before it could be asked is written down, with where: what is known of the file's place.
func remedPipelineSession(w base.World, clock remedClock, log *remedLog, c remedCall, where string) bool {
	if c.Transcript == "" || !remedRegular(w, c.Transcript) {
		return false
	}
	if !clock.has(remedReadTime) {
		log.event("LEAD_PRODUCT_EDIT_UNCHECKED", "Tool: "+c.Tool+" on "+base.ShownName(c.File),
			where,
			"Whether this is a pipeline session was NOT checked: the time for this call ran out before the transcript could be read. The product-code deny did not run.")
		return false
	}
	facts, err := steer.SessionKind(w, c.Transcript)
	if err != nil {
		return false
	}
	if facts.Marker == steer.MarkerNone {
		return facts.AttachPipeline && !facts.AttachUpdater
	}
	return facts.Marker == steer.MarkerPipeline
}

// remedStems is the passes of the live gate directory that count: a verdict file under a name that is not hidden,
// that is a plain file. In name order. A gate directory that cannot be read is an error.
func remedStems(w base.World) ([]string, error) {
	look := w
	look.FS = base.FSOver(remedLook{w.FS}, w.FS)
	gate, err := derive.LiveGate(look, w.Root)
	if err != nil {
		return nil, err
	}
	var stems []string
	for _, s := range gate.Stems {
		if !strings.HasPrefix(s, ".") && remedRegular(w, record.AdjudVerdictPath(w, s)) {
			stems = append(stems, s)
		}
	}
	return stems, nil
}

// remedLedgerBytes reads a ledger. No such plain file is an empty one; one that cannot be read is ok == false.
func remedLedgerBytes(w base.World, path string) (data []byte, ok bool) {
	if !remedRegular(w, path) {
		return nil, true
	}
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true
	}
	return data, err == nil
}

func remedLedgersRead(w base.World) remedLedgers {
	writes, ok := remedLedgerBytes(w, record.StatefileVerdictPath(w))
	spawns, ok2 := remedLedgerBytes(w, record.SpawnLedgerPath(w))
	if !ok || !ok2 {
		return remedLedgers{}
	}
	return remedLedgersOf(writes, spawns)
}

// remedGate judges a lead's edit against the newest gate pass. held says whether a failing gate holds this path. Of
// passes with one time none is the newer: each is judged, and one that refuses the edit is the answer.
func remedGate(w base.World, clock remedClock, log *remedLog, c remedCall, held bool) Answer {
	stems, err := remedStems(w)
	if err != nil {
		log.event("GATE_STATE_UNADJUDICABLE", "The gate directory cannot be read: "+base.ShownName(err.Error()),
			"The Rule 28 gate-remediation deny is NOT armed for this edit. Failed OPEN.")
		return Answer{}
	}
	var passed strings.Builder
	for _, live := range remedNewest(stems) {
		one := &remedLog{now: log.now, session: log.session}
		if a := remedPassJudge(w, clock, one, c, held, stems, live); a.Deny != "" {
			log.b.WriteString(one.b.String())
			return a
		}
		passed.WriteString(one.b.String())
	}
	log.b.WriteString(passed.String())
	return Answer{}
}

func remedPassJudge(w base.World, clock remedClock, log *remedLog, c remedCall, held bool, stems []string, live string) Answer {
	data, err := w.FS.ReadFile(record.AdjudVerdictPath(w, live))
	l, ok := remedLive(data)
	if err != nil || !ok {
		log.event("GATE_STATE_UNADJUDICABLE", base.ShownName(live+remedVerdictSuffix)+" is the newest gate pass and does NOT parse as JSON.",
			"The Rule 28 gate-remediation deny is NOT armed for this edit. Failed OPEN.",
			"An unreadable verdict must never score as a clean one -- fix or remove the file.")
		return Answer{}
	}
	if !held {
		return Answer{}
	}
	ledgers := remedLedgersRead(w)
	facts := remedDenyFacts{Tool: c.Tool, File: c.File}
	if ledgers.unbound(live) {
		u := remedUnboundSet(w, ledgers, stems, live, l)
		u.log(log)
		if len(u.Set) == 0 {
			return Answer{}
		}
		facts.Unbound = &u
		facts.Cover = remedCoverOf(w, clock, c.Transcript, false)
		facts.Split = remedSplitSet(u.Set, facts.Cover.Cover)
	} else {
		if l.Fails.none() {
			return Answer{}
		}
		facts.Cover = remedCoverOf(w, clock, c.Transcript, len(l.Fails.Waived) > 0)
		facts.Split = remedSplitLive(live, l, facts.Cover.Cover)
	}
	if len(facts.Split.Owed) == 0 {
		log.event("GATE_REMEDIATION_SUPPRESSED", "Tool: "+c.Tool+" on "+base.ShownName(c.File),
			"Live pass "+base.ShownName(live)+": every recorded FAIL is covered -- by an in-force SUPPRESSED entry ("+remedNone(facts.Split.Suppressed)+"), or FAIL_WAIVED under a verified waiver ("+remedNone(facts.Split.Waived)+").",
			"Rule 28 does not apply: no repair is owed for a check the operator has dispositioned.",
			"Carve-out source: "+facts.Cover.Status)
		return Answer{}
	}
	return remedLiftOrDeny(w, clock, log, c, facts)
}

// remedUnboundSet reads the passes an unbound newest one is judged with: the newest bound pass and every pass not
// older than it, or every pass when none is bound; those that record a failure, newest first.
func remedUnboundSet(w base.World, ledgers remedLedgers, stems []string, live string, l remedLiveRead) remedUnbound {
	u := remedUnbound{Stem: live, Acquits: l.acquits(), Bound: ledgers.newestBound(stems)}
	for _, s := range remedSince(stems, u.Bound) {
		data, err := w.FS.ReadFile(record.AdjudVerdictPath(w, s))
		if p := remedConvict(s, data, err == nil); !p.Fails.none() {
			u.Set = append(u.Set, p)
		}
	}
	return u
}

// remedLiftOrDeny refuses the edit unless every pass that is owed a repair is lifted, by a repair record each or by
// an operator authorization each.
func remedLiftOrDeny(w base.World, clock remedClock, log *remedLog, c remedCall, facts remedDenyFacts) Answer {
	first := facts.first()
	pass := "Live pass " + base.ShownName(first.Stem) + " FAILs: " + strings.Join(first.Checks, " ")
	tool := "Tool: " + c.Tool + " on " + base.ShownName(c.File)
	repairs := remedRepairs(w, clock, log, c.Transcript, facts.Split.Owed)
	if !repairs.Miss {
		log.event("GATE_REMEDIATION_LIFTED", tool, pass, "Lifted by repair record: "+strings.Join(repairs.How, "; "))
		return Answer{}
	}
	auths := remedAuths(w, clock, c.Transcript, facts.Split.Owed)
	if !auths.Miss {
		held := "unbounded-citation: 0 -- verified within the window around " + auths.At
		if auths.Unbounded {
			held = "unbounded-citation: 1 -- operator_authorization carries no parseable ISO-8601 timestamp, so the quote was verified against the WHOLE transcript corpus rather than the moment this record claims. Write it as <YYYY-MM-DD>T<HH:MM:SS>Z."
		}
		log.event("GATE_REMEDIATION_LIFTED", tool, pass,
			"Lifted by VERIFIED operator authorization: "+strings.Join(auths.How, "; "), held)
		return Answer{}
	}
	facts.Why, facts.Late = repairs.Why, repairs.Late || auths.Late
	facts.log(log)
	return Answer{Deny: remedGateDeny(facts)}
}
