package hooks

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// remedProgram is how a printed command names the program: the entry file's installed place.
const remedProgram = base.ProgramPath

var remedWindow = fmt.Sprintf("%ds", int(checks.AdjudDispatchWindow/time.Second))

// remedLog gathers what one call puts in the flow log, in the order it happened, and what the operator is told of
// ledger rows that were not written.
type remedLog struct {
	now, session string
	b            strings.Builder
	lost         []string
}

// unwritten notes a ledger row whose append failed; with no error there is nothing to note.
func (l *remedLog) unwritten(ledger string, err error) {
	if err != nil {
		l.lost = append(l.lost, "gate-remediation-guard: this call's row was not written whole to the "+ledger+": "+err.Error())
	}
}

// event adds one event. A value that holds a line end or another control character is written quoted, so no event
// writes a line that is not its own.
func (l *remedLog) event(name string, lines ...string) {
	session := l.session
	if session == "" {
		session = "<none>"
	}
	fmt.Fprintf(&l.b, "## %s -- %s\n- Session: %s\n", l.now, name, base.ShownName(session))
	for _, s := range lines {
		l.b.WriteString("- " + base.ShownName(s) + "\n")
	}
	l.b.WriteString("\n")
}

func remedPendingDeny(tool, file, meta string) string {
	file, meta = base.ShownName(file), base.ShownName(meta)
	return "AI/DLC: A REMEDIATOR DOES NOT EDIT THE ESCALATION RECORD. `" + tool + "` on `" + file + "` is DENIED: this dispatch's definition is `remediator` (read from `" + meta + "`), and `" + remedPending + "` is the record the lead and the operator adjudicate. A correction written into it by a repair seat changes the premise the operator rules on.\n\n" +
		"DO THIS INSTEAD: record the correction as an `escalated` entry in YOUR OWN repair record (`disposition: escalated`, with an `edit:` line naming `" + remedPending + "` and the line(s) the correction is about, and the evidence). The lead reads your record and applies the correction to the escalation record itself.\n\n" +
		"STILL ALLOWED: every other file your brief names, and your repair record. The lead's own edit to `" + remedPending + "` is not affected by this arm."
}

func remedProductDeny(tool, file string, p remedProduct) string {
	file = base.ShownName(file)
	return "AI/DLC Rule 28: THE LEAD DOES NOT EDIT PRODUCT CODE. `" + tool + "` on `" + file + "` is DENIED: it is product code (`" + base.ShownName(p.Rel) + "` in the tree at `" + base.ShownName(p.Tree) + "`) and this is an /ai-dlc pipeline session.\n\n" +
		"Rule 28: \"The lead MUST delegate any action a subagent can service.\" Writing product code is not in the non-delegable set -- (a) orchestration, (b) routing, (c) gate-validation decisions -- and no gate state changes that.\n\n" +
		"DO THIS INSTEAD: DISPATCH a `dev` teammate (`.claude/team-roles/dev.md`), or `dev-escalated` (`.claude/team-roles/dev-escalated.md`) where the story's `escalate_model` routes it there, with the file, the change and the acceptance it must meet. This arm does not deny a dispatched teammate, whose call carries an `agent_id`, its edit of product code.\n\n" +
		"STILL ALLOWED: everything under `.claude/`, `" + remedState + "` and `docs/`; repo-root dotfiles; repo-root `CLAUDE.md`, `CLAUDE.local.md` and `AGENTS.md`; a file carrying a `<<<<<<< ` conflict marker (merge-conflict resolution is Rule 28(a) orchestration); any path outside this repo and its registered worktrees; all git operations and every read-only tool."
}

// remedUnbound is what is said of a newest pass that nothing binds.
type remedUnbound struct {
	Stem    string
	Acquits bool   // by itself or its own waivers it would have cleared the lead
	Bound   string // the newest bound pass, "" when none is
	Set     []remedPass
}

func (u remedUnbound) note() string {
	return base.ShownName(u.Stem+remedVerdictSuffix) + " is the newest pass by nonce and NO dispatch record binds it"
}

// unreadable is the passes of the set nobody can check, for the lead to repair or remove.
func (u remedUnbound) unreadable() string {
	var out []string
	for _, p := range u.Set {
		if p.Unread {
			out = append(out, "`"+p.Stem+remedVerdictSuffix+"`")
		}
	}
	return strings.Join(out, ", ")
}

func (u remedUnbound) log(l *remedLog) {
	how := "every pass in the directory, since NONE is bound -- each one itself unbound"
	if u.Bound != "" {
		how = "the newest BOUND pass, " + base.ShownName(u.Bound) + ", and every pass newer than it"
	}
	own := "Its own FAILs still convict; what it may not do is ACQUIT -- not by SUPPRESSED cover alone, not by its own waivers, not by a lift keyed on its nonce."
	if u.Acquits {
		own = "It records no plain FAIL, so it would have cleared the Rule 28 deny; it may not."
	}
	if len(u.Set) == 0 {
		l.event("GATE_VERDICT_UNBOUND", u.note()+".", own,
			"No pass in "+how+" records a FAIL, so there is nothing to convict on: ALLOWED.")
		return
	}
	var others, fails []string
	for _, p := range u.Set {
		if p.Stem != u.Stem {
			others = append(others, p.Stem)
		}
		fails = append(fails, p.Stem+": "+strings.Join(p.ids(), " "))
	}
	on := "no other pass"
	if len(others) > 0 {
		on = strings.Join(others, ", ")
	}
	l.event("GATE_VERDICT_UNBOUND", u.note()+".", own,
		"Adjudicating on "+on+" ("+how+"), together with the live pass's own FAILs.",
		"FAILs recorded, newest first, each pass under its own catalog's SUPPRESSED cover and no waiver: "+strings.Join(fails, "; ")+".",
		"A verdict binds by a .verdict-writes.jsonl row for its own stem, or by a gate-adjudicator",
		"dispatch within "+remedWindow+" AFTER its nonce. A nonce minted after the work has neither.")
}

// remedStatus is where the suppressions of a standing deny were read, or why none counts.
func remedStatus(c remedCoverRead) string {
	switch {
	case c.Late:
		return "out-of-time: the time for this call ran out before the entries' operator messages could be verified, so they suppress nothing"
	case c.Unverified > 0:
		return fmt.Sprintf("unverified-citation:%d in-force entr(y/ies) cite an operator message that is NOT in this session's transcript corpus, so they suppress nothing", c.Unverified)
	}
	return c.Status
}

// remedCoverNote is the sentence the deny carries on what was and was not subtracted.
func remedCoverNote(c remedCoverRead, s remedSplit) string {
	note := ""
	if !c.Read || c.Late || c.Unverified > 0 {
		note = " No SUPPRESSED carve-out was applied (" + remedStatus(c) + "); a suppression that cannot be read covers nothing."
	} else if len(s.Suppressed) > 0 {
		note = fmt.Sprintf(" %d other FAIL(s) are under an in-force suppression; these are not.", len(s.Suppressed))
	}
	if len(s.Waived) > 0 {
		note += fmt.Sprintf(" %d other check(s) are FAIL_WAIVED under a verified waiver; these are not.", len(s.Waived))
	}
	if c.Waivers != "" {
		note += " No FAIL_WAIVED waiver was verified (" + c.Waivers + "), so every FAIL_WAIVED here reads as FAIL."
	}
	return note
}

// remedDenyFacts is what the deny of a failing gate is written from.
type remedDenyFacts struct {
	Tool, File string
	Split      remedSplit
	Cover      remedCoverRead
	Unbound    *remedUnbound // nil when the newest pass is taken at its word
	Why        string        // why no repair record lifted it
	Late       bool          // the clock ran out while a lift was verified
}

func (f remedDenyFacts) first() remedOwed { return f.Split.Owed[0] }

func (f remedDenyFacts) others() string {
	var out []string
	for _, o := range f.Split.Owed[1:] {
		out = append(out, "`"+base.ShownName(o.Stem)+"` ("+strings.Join(o.Checks, " ")+")")
	}
	return strings.Join(out, ", ")
}

func (f remedDenyFacts) clauses() string {
	stem, out := f.first().Stem, ""
	gateDir := remedState + remedGateDir
	if u := f.Unbound; u != nil {
		head := "THE NEWEST FILE IN THE GATE DIRECTORY IS NOT THIS PASS."
		if stem == remedSafeStem(u.Stem) {
			head = "THIS PASS IS UNBOUND, SO NOTHING IN THE CONVICT SET COULD BE ACQUITTED."
		}
		out += "\n\n" + head + " " + u.note() + ", so it was not allowed to clear this deny -- a verdict binds by a `.verdict-writes.jsonl` row for its own stem written when a dispatched agent wrote it, or by a `gate-adjudicator` dispatch recorded within " + remedWindow + " AFTER its nonce. A nonce minted after the work it reports has neither. If that file is a real pass, re-run the gate: mint the nonce at gate ENTRY, then dispatch."
		if bad := u.unreadable(); bad != "" {
			out += "\n\nUNREADABLE GATE RECORDS: " + bad + " in `" + gateDir + "` could not be read, parsed as verdict objects, or named safely (an unsafe byte is shown as `?`), so each counts as an outstanding FAIL (`(unreadable)`) -- an unbound newest pass may not be acquitted past a record nobody can check. If a gate-adjudicator is still writing one, wait for it to finish and retry the edit. Otherwise repair it: re-run the gate that produced it, or remove the malformed file."
		}
	}
	if others := f.others(); others != "" {
		out += "\n\nOTHER PASSES STILL OWED A REPAIR, newest first: " + others + ". Each is lifted only by a repair record (or a verified operator authorization) bound to ITS OWN nonce, at `" + gateDir + "<that nonce>.repair.md`; a record for `" + base.ShownName(stem) + "` alone does not lift them."
	}
	if f.Late || f.Cover.Late {
		out += "\n\nTHE VERIFICATION RAN OUT OF TIME: this call's time ended before every record that could lift the denial was checked against the transcript, and one that was not checked lifts nothing. Retry the edit."
	}
	return out
}

func remedGateDeny(f remedDenyFacts) string {
	o := f.first()
	n, file := base.ShownName(o.Stem), base.ShownName(f.File)
	return "AI/DLC Rule 28: GATE REMEDIATION IS DELEGATED. Gate pass `" + n + "` recorded FAIL on check(s) `" + strings.Join(o.Checks, " ") + "` and no repair has been dispatched, so `" + f.Tool + "` on `" + file + "` is DENIED." + remedCoverNote(f.Cover, f.Split) + f.clauses() + "\n\n" +
		"You are the lead. You own PASS/FAIL, the disposition and the escalation. You do not own the edit.\n\n" +
		"WHY YOU AND NOT SOMEONE ELSE. You are the most context-saturated agent in the pipeline -- `_gate-procedures.md` opens its repair-dispatch procedure with exactly that sentence. Repairing from a compacted summary rather than the document is how a one-check failure becomes an eleven-pass cascade: each pass fixes the hop it remembers and the dependents it cannot see re-fail.\n\n" +
		"DO THIS INSTEAD:\n" +
		"1. DISPATCH a `remediator` (`.claude/team-roles/remediator.md`), one per failing check or one for the set, with the failing check_ids, the verdict's own evidence strings, and the artifact paths. The dispatch procedure is `_gate-procedures.md` -- 'Adversarial repair dispatch', which covers gate remediation too.\n" +
		"2. JOIN it on its deliverable, the bounded file-wait beat (Rule 29). Do not block on a foreground Agent call.\n" +
		"3. The remediator puts `gate_nonce: " + n + "`, its own `remediator_agent_id:` and `repaired_checks:` (naming a FAILed check) in its REPAIR RECORD:\n" +
		"     " + remedState + remedPlanning + "s<N>/gate-<type>-repair-p<M>.md\n" +
		"   When the repair was sharded, the one serial-round remediator writes them to `" + remedGateFile(n, "repair") + "` instead. Each field opens its own line at column 0 or after a `- ` bullet, the grammar every repair record uses (`.claude/team-roles/remediator.md`). Either record, bound to `" + n + "`, lifts this denial. This arm does not deny a dispatched teammate, whose call carries an `agent_id`; a remediator's edit of `" + remedPending + "` is denied by another arm.\n" +
		"4. THEN re-run the derivations before the next pass, and re-run the failed check PLUS every check whose inputs the repair touched.\n\n" +
		"WHAT DOES NOT LIFT THIS:\n" +
		"- A `DECIDED_AUTONOMOUSLY` record. A Rule 12 Tier 2 citation. Any disposition you write yourself. This hook does not read the snapshot at all -- there is no field you can write that reaches it, and that exclusion is the point: it is the lead dispositioning its own violation.\n" +
		"- Deciding the edit is small, or that dispatching costs more than doing it. Rule 28 inverts the burden: you must name the exclusion that authorizes an inline act, and (a)/(b)/(c) do not contain 'repairing a failed gate check'.\n" +
		"- Writing the repair record yourself. It is bound to a real dispatched `agent_id` from this session's transcript.\n\n" +
		"STILL ALLOWED right now: the pipeline snapshot and its history, the gate and continuation logs, any `sprint-status.yaml`, everything under `" + remedEsc + "` (the HARD_BLOCK escalation is your sanctioned exit), any `*-resolution-p*.md`, all git operations, and every read-only tool.\n\n" +
		"IF THE REPAIR IS GENUINELY NOT A REMEDIATOR'S CALL -- a provenance re-stamp, a governance judgment, a rule rewrite -- that is an ESCALATION, not an exception. Write it to `" + remedPending + "` and put it to the operator. An operator authorization recorded at " + remedGateFile(n, "authorization") + ", carrying `operator_authorization: <ISO ts> | \"<verbatim quote>\"`, lifts this once the quote is verified against the harness transcript. A quote the operator never said does not. In its place the file may carry `timed_decision: DP-<s>-<n>`, once the operator was shown that decision with `AUTHORIZE " + n + "` on its (Recommended) line, its window passed unanswered, and you ran `" + remedProgram + " " + record.DecProceedVerb + " DP-<s>-<n> --release AUTHORIZE " + n + "`; it is checked against the same transcript."
}

func (f remedDenyFacts) log(l *remedLog) {
	o := f.first()
	owed := "Live gate pass: " + base.ShownName(o.Stem) + "; FAILed check(s) still owed a repair: " + strings.Join(o.Checks, " ")
	if others := f.others(); others != "" {
		owed += "; other passes still owed: " + others
	}
	cover := "SUPPRESSED carve-out: " + remedStatus(f.Cover)
	if len(f.Split.Suppressed) > 0 {
		cover += "; covered: " + strings.Join(f.Split.Suppressed, " ")
	}
	why := "No bound remediator repair record and no verified operator authorization"
	if f.Late {
		why += "; the verification ran out of time"
	}
	if f.Why != "" {
		why += " (" + f.Why + ")"
	}
	l.event("GATE_REMEDIATION_DENIED", "Tool denied: "+f.Tool, "Target: "+base.ShownName(f.File), owed, cover, why)
}

func remedNone(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, " ")
}
