package hooks

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// What the Stop check says: the reason for a block, the line for the operator, and the row of the flow log.

// lifeStopSaid is what the texts need beside the facts.
type lifeStopSaid struct {
	Facts       lifeStopFacts
	Step, Gate  string          // from the snapshot; "" when it does not say
	LongStep    bool            // the step file is longer than one Read
	Question    bool            // the reply ends on a question in prose
	Guard       lifeHandoffSaid // what the handoff guard read, when a handoff is asked for
	PauseFlag   string          // the pause flag, from the root
	LeaseFile   string
	Pending     string // the file of open decisions
	Lease       record.Lease
	Now         int64
	Due         string // the due decisions with the files they stand in
	RaisedNote  string // how the series stop's pause went
	Shut        string // why the transcript cannot be read, when the file is there
	PauseUnread string // why the operator's latest pause is not known
	Unkept      string // what could not be written, of a forced turn let go for it
}

func lifeRun(verb string) string { return "`" + shcmdProgram + " " + verb + "`" }

// lifeOwesWords is operAckOwesWords for a series.
func lifeOwesWords(series string) string {
	return operAckFill(operAckOwesWords, "`{CONFIRM}`", lifeRun(steer.VerbRoundConvergeState+" "+operAckSeries(series)), "`{CLEAR}`", lifeRun(steer.VerbSessionClearPause))
}

func lifeBase(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// lifeStopReason is the reason of a rung that holds.
func lifeStopReason(a lifeStopArm, s lifeStopSaid) string {
	switch a {
	case lifeArmHandoff:
		return lifeHandoffReason(s)
	case lifeArmRaised:
		whose := ""
		if s.PauseUnread != "" {
			whose = " Whether the operator paused it since could not be read, so the pause is taken as yours: " + s.PauseUnread + "."
		}
		return "AI/DLC: you paused the pipeline in this turn, and the reply does not say what you need from the operator." + whose + " End the turn on what you " +
			"need: put a decision as a timed DECISION PENDING block (rule-bodies/rule-11.md), one option badged (Recommended) and each premise " +
			"cited by path:line; or end the reply with a final line opening `" + lifeActionWords + "` that names the exact action (for a handoff, " +
			"the `/ai-dlc resume` block). This block fires once; the next Stop is allowed."
	case lifeArmSeries:
		return lifeSeriesReason(s)
	case lifeArmDue:
		return lifeDueReason(s)
	case lifeArmUnread:
		return "AI/DLC: whether the pipeline may stop could not be read: " + s.Facts.Unread + ". Make that file readable and go on with the " +
			"pipeline, or tell the operator what stands in the way. This block fires once; the next Stop is allowed."
	}
	return lifeDefaultReason(s)
}

func lifeSeriesReason(s lifeStopSaid) string {
	f, pass := s.Facts.Series, lifeBase(s.Facts.Series.Pass)
	of := " " + operAckSeries(f.Series) // without it converge-state can judge no series and exit 0, as if nothing had stopped
	again, only := "", "What the fix above names is the only thing wrong with it. "
	if f.Again != "" {
		only = ""
		why := "Something the rule reads could not be read"
		if f.Cut != "" {
			why = "Not everything was read: " + f.Cut
		}
		again = "THIS STATE MAY NOT STAND. " + why + ", and the state was found with that taken as not there. Before anything " +
			"below, run `" + f.Again + "`: it judges again and names what it still cannot read. Make that readable and run it once more. If it then " +
			"answers the state above, or none, do what is said below. If it answers anything else, the state above does not stand and NOTHING SAID BELOW " +
			"IS TO BE DONE: file no decision and write no resolution record for it. "
		if f.State != lifeSeriesUnfilled && s.RaisedNote == "" {
			again += "Clear the pause flag (" + s.PauseFlag + "), which this stop raised, unless the operator has paused since. "
		}
		again += "On " + lifeSeriesGoWords() + " go on with the pipeline: nothing is stopped. On any other state end the turn: this check then says what that state asks.\n\n"
	}
	if f.State == lifeSeriesUnfilled && f.Outcome == round.ConvOutcomeUnadjudicable {
		return "RULE 8 -- A REVIEW PASS CANNOT BE JUDGED AS WRITTEN (" + f.State + " at `" + pass + "`).\n\n" + again + f.Said + "\n\nThis is not a resolution " +
			"record that waits to be filled in, and no resolution record lifts it. The series may stand at a stop that nobody can name until the " +
			"pass is repaired. The pipeline is not paused for it, and every dispatch is denied until then. Repair the pass named above, confirm " +
			"that " + lifeRun(steer.VerbRoundConvergeState+of) + " no longer answers " + f.State + " for this series, and continue."
	}
	if f.Owes {
		return "RULE 8 -- A REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED (" + f.State + " at `" + pass + "`).\n\n" + again + f.Said + "\n\n" +
			lifeOwesWords(f.Series) +
			" The pipeline is not paused for this stop, and every dispatch is denied until the pass names them. Then continue."
	}
	if f.State == lifeSeriesUnfilled {
		return "RULE 8 -- A RESOLUTION RECORD IS NOT FILLED IN (" + f.State + " at `" + pass + "`).\n\n" + again + f.Said + "\n\n" + only +
			"NO OPERATOR DECISION IS OWED for filling the fields: the pipeline is not paused for it, do not escalate it, and do not write " +
			"a second record; " + round.ConvKindChosen + ". Every dispatch is denied until the record is filled in. Fill it in, confirm that " + lifeRun(steer.VerbRoundConvergeState+of) +
			" no longer answers " + f.State + " for this series, and continue."
	}
	what := f.Said
	if !lifeSeriesKnown(f.State) {
		what = "The rule reported stop state `" + lifeStopField(f.State) + "`, and this check carries no description of that state. Do not guess " +
			"its remedy from the list below: run " + lifeRun(steer.VerbRoundConvergeState+of) + " on this series and read the arm it names. " + what
	}
	paused := "the pipeline is PAUSED until this stop is adjudicated"
	if s.RaisedNote != "" {
		paused = s.RaisedNote
	}
	if f.Past != "" {
		return "RULE 8 -- THE ADVERSARIAL CYCLE HAS STOPPED (" + f.State + " at `" + pass + "`), and " + paused + ". " + again + what
	}
	return "RULE 8 -- THE ADVERSARIAL CYCLE HAS STOPPED (" + f.State + " at `" + pass + "`). " + again + what + `

ANOTHER PASS IS NOT THE REMEDY, and ` + paused + `.

THE EXIT:  STOP -> ADJUDICATE -> RESOLVE -> VERIFY

1. STOP. No further pass on the artifact as it stands: a dispatch of one is denied until step 3 is done.
2. ADJUDICATE. Put this as a TIMED decision now: file it in ` + s.Pending + " as DP-<sprint>-<n> with its `**Proceeds at:**`, arm its wait " +
		"(rule-bodies/rule-11.md, the timed route), and end the turn on its DECISION PENDING block, naming `" + pass + "` above the heading. With no " +
		"answer by the stated time, proceed on your recommendation with " + operAckProceed(f.Series, f.Pass) + ": step 3 records it as `timed_decision:`; an answer is quoted in " +
		"`operator_authorization:` instead. No AskUserQuestion: it holds you until it is answered. Present: (a) the finding and the repair " +
		"that caused it; (b) whether that repair deleted or weakened something LOAD-BEARING -- an AC, a predicate, a guard, a " +
		"LOCKED_REQUIREMENTS entry; a repair that makes a check unfalsifiable is the defect, not the fix; (c) one option line per resolution " +
		"KIND you offer, opening with that kind, with exactly one badged `(Recommended)`, and each option's effect on a LOCKED_REQUIREMENTS " +
		"entry it touches, including the value it leaves in force. " + lifeRun(steer.VerbRoundConvergeKinds+of) + ` names the kinds this series may take.
3. RESOLVE. A repair edits the artifact to close findings on UNCHANGED scope, and doing it again is not a resolution. A resolution changes
   WHAT IS UNDER REVIEW. Write the resolution record beside the passes, then clear the pause flag. Writing that record is ALLOWED while paused.
4. VERIFY. Run ONE pass on the resolved artifact, as the NEXT PASS NUMBER IN THIS SAME SERIES, declaring ` + "`resolves_divergence:`" + `. Do not
   start a new series. ` + lifeRun(steer.VerbRoundConvergeState+of) + ` says where the series stands.`
}

// lifeSeriesGoWords names the states that permit another pass, as the rule prints them.
func lifeSeriesGoWords() string {
	words := slices.Sorted(maps.Keys(operConvergeGoes))
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

func lifeDueReason(s lifeStopSaid) string {
	return "AI/DLC: the proceed time of " + s.Due + " has passed and no `**Proceeded:**` line is " +
		"recorded. For each one, proceed on its (Recommended) option now, unless the operator has answered THIS decision since its block: run " +
		lifeRun(record.DecProceedVerb) + " with its id and its release, which writes that line, then write its resolution record or dispatch the work. " +
		"The release is `--release " + record.DecReleaseReview + " <KIND> <pass file>` for the resolution record of a review series, the literal of " +
		"escalations.md, Timed decisions, for any other record a program reads, and `--release NONE` when no program reads it. For an act that " +
		"cannot be undone run " + lifeRun(record.DecPreActVerb) + " instead. If the operator did answer it, apply that answer and close its veto window instead " +
		"(rule-bodies/rule-11.md, the timed route). This block fires once; the next Stop is allowed."
}

func lifeDefaultReason(s lifeStopSaid) string {
	var b strings.Builder
	if s.Question {
		b.WriteString("RULE 11(a) -- THE LAST LINE OF YOUR REPLY IS A QUESTION AND THIS TURN CARRIES NO AskUserQuestion. A question left in prose " +
			"with no pause flag is not a pause. Take whichever of the two readings you are in.\n\n" +
			"(i) A Rule 11(a) AMBIGUITY QUESTION: put it as a timed DECISION PENDING block (rule-bodies/rule-11.md) or, only where a step " +
			"prescribes it, with AskUserQuestion: every option states its effect and the value it leaves in force, one option is badged " +
			"`(Recommended)`, an operator-owned value included, and each premise stated as fact is cited by path:line, or the question carries " +
			"`No premise: <reason>`. A design choice a source settles, that leaves every operator-owned value in force, is decided and listed " +
			"under the checkpoint's For Your Information, not asked. Set NO pause flag: either form waits by itself.\n\n" +
			"(ii) The PRODUCTION VALIDATION CHECKPOINT: that is asked in prose, with the timed decision that routes the sprint: end the turn on " +
			"both, keep that decision's wait armed and leave the pause flag alone.\n\n")
	}
	chunks := ""
	if s.LongStep {
		chunks = fmt.Sprintf(" (it is over %d bytes: Read it in consecutive `offset`/`limit` chunks of at most that through its last line; when a chunk is refused for size, halve its limit)", lifeReadChunk)
	}
	wait := shcmdProgram + " " + round.WaitVerb
	b.WriteString(`Pipeline is active. You ended your turn without a tool call. This may be legitimate (presenting results mid-phase before the next action) or a stall.

CHECK BEFORE ACTING: Did you just complete a sub-skill and need to present its output before invoking the next one? If so, this is a FALSE POSITIVE: combine the presentation with the next tool call in your next response. Do NOT skip steps to avoid this check.

If you genuinely have no next action: create the pause flag (touch ` + s.PauseFlag + `). Handoff and a push refused by its hook are EXAMPLES, not the closed set. While a timed decision is open, re-arm its wait and leave the pause flag alone. A Rule 11(a) AMBIGUITY QUESTION IS NOT ON THIS LIST at any severity: it is put as a timed DECISION PENDING block (rule-bodies/rule-11.md), and it sets no flag. An UNATTENDED SESSION is one too: no genuine operator turn has occurred at all, every user-role turn having been raised by the harness rather than typed by a human. DERIVE that, never feel it: ` + lifeRun(steer.VerbAudit) + ` tells the two apart. A quiet stretch is not evidence. Having no next action is the condition; not wanting to take one is not.

IF YOU ARE WAITING ON A TEAMMATE, this block means NO LIVE WAIT IS ARMED. Your turn may end during a join only while ` + s.LeaseFile + ` holds a future time, and the ONLY thing that writes it is ` + "`" + wait + "`" + `, while it sleeps. Four ways you can believe you have a wait and not have one: (1) a hand-rolled sleep/stat/until loop, which writes no lease and is a Rule 29 violation; (2) a foreground call, whose lease is gone before your turn ends; (3) a call that RETURNED INSTANTLY because every target was already on disk; (4) a second wait chained into the same Bash call as another. Do NOT emit filler tool calls to get past this block. Re-arm the real wait and end your turn in the SAME response: Bash(run_in_background: true) ` + wait + ` <path> [<path>...]; for a teammate's markdown result file whose dispatch is marked rendered, add ` + round.WaitCompleteFlag + " " + round.WaitDispatchFlag + ` <agentId>, exactly as _gate-procedures.md, Bounded-join beat, renders it.

If you have a next action but emitted text first: pair the text with the tool call in your next response. Text + tool call = valid turn. Text alone = this check fires.

IMPORTANT: This check exists to prevent 'should I continue?' stalls (Rule 3). It does NOT mean 'skip the current step to produce a tool call faster.' Every numbered section in the current step file must be completed in full (Rule 4). If a section produces text output (party-mode results, failure classification, gate announcements), emit that text WITH the next section's tool call in the same response.

FIDELITY CHECK: Do NOT pattern-match on prior sprint execution. Re-read the whole current step file` + chunks + `; then enumerate the remaining numbered sections and execute each one literally. The pipeline is designed for fidelity, not throughput. Rushing through deploy-validate and retro, treating them as formalities because implementation feels 'done', is the documented failure mode. Each section exists for a reason. Execute it.`)
	if s.Step != "" {
		b.WriteString(" Current step: " + lifeStopField(s.Step) + ".")
	}
	if s.Gate != "" {
		b.WriteString(" Last gate: " + lifeStopField(s.Gate) + ".")
	}
	return b.String()
}

const lifePausedQuestion = "the pipeline is PAUSED and the last line of the reply above is a question. If it is a decision for you, it is in that " +
	"final paragraph, inside the recap and easy to read past. A decision is put as a timed DECISION PENDING block (rule-bodies/rule-11.md), the " +
	"Production Validation Checkpoint included."

// lifeStopNotes is what a rung that lets the stop through tells the operator.
func lifeStopNotes(a lifeStopArm, s lifeStopSaid) []string {
	var out []string
	if a == lifeArmUnreadPassed {
		out = append(out, "whether the pipeline may stop could not be read, and the stop was let through: "+s.Facts.Unread)
	}
	if a == lifeArmUnkept {
		what := "the pipeline is active"
		if s.Facts.Handoff == lifeHandoffHold {
			what = "the handoff is not finished (" + lifeHandoffWhy(s.Guard) + ")"
		}
		if q := s.Facts.Series; lifeSeriesStops(q) && !s.Facts.SeriesRaised {
			what = "the review series stopped (" + lifeStopField(q.State) + " at " + lifeStopField(lifeBase(q.Pass)) + ") and waits to be adjudicated"
		}
		out = append(out, what+", and this stop was let through only because "+s.Unkept)
	}
	if s.Facts.Unread != "" && (a == lifeArmDefault || a == lifeArmStalled || a == lifeArmUnkept || a == lifeArmBeat || a == lifeArmJob) {
		out = append(out, "whether the pipeline is paused could not be read, and this stop was judged as if it is not: "+s.Facts.Unread)
	}
	if a != lifeArmPaused {
		return out
	}
	if s.Question {
		out = append(out, lifePausedQuestion)
	}
	if s.Facts.Kind == lifeKindLead && !s.Facts.HeldOnce {
		if len(s.Facts.Due) > 0 {
			out = append(out, "the proceed time of "+s.Due+" has passed, and nothing proceeds on it while the pipeline is paused")
		}
	}
	return out
}

// lifeStopRow is the flow log's text for the rung: its heading and lines, "" for a stop that leaves no row.
func lifeStopRow(a lifeStopArm, s lifeStopSaid, stamp, session string) string {
	f := s.Facts
	row := func(event string, lines ...string) string {
		text := "## " + stamp + " -- " + event + "\n- Session: " + lifeStopField(session) + "\n"
		for _, l := range lines {
			text += "- " + lifeStopField(l) + "\n"
		}
		return text + "\n"
	}
	deferred := lifeHandoffDeferredRow(row, s)
	switch a {
	case lifeArmHandoff:
		return row(fmt.Sprintf("HANDOFF_GUARD_BLOCK (%d/%d)", s.Guard.Facts.Run.Count, f.Most),
			"Handoff requested but the turn ends with "+lifeHandoffWhy(s.Guard), "Tool call since previous block: "+s.Guard.Facts.Run.Tool)
	case lifeArmHandoffReleased:
		return row("BACKOFF", "Handoff guard: "+s.Guard.Facts.Run.why(f.Most), "Unsatisfied: "+lifeHandoffWhy(s.Guard),
			"Allowing stop. Investigate transcript for upstream cause.")
	case lifeArmHandoffBlocked:
		return row("HANDOFF_GUARD_ALLOWED_BLOCKED", "HEAD: "+s.Guard.Record.Head, "Pre-push refusal record: "+s.Guard.Record.Line,
			"Steps 4 and 5 left for the next session")
	case lifeArmRaised:
		return deferred + row("PAUSE_WITHOUT_OPERATOR_ACTION", "The lead touched the pause flag this turn and the reply names no operator action; blocked once")
	case lifeArmSeries:
		how := "pipeline paused (Rule 8)"
		if s.RaisedNote != "" {
			how = s.RaisedNote
		}
		if f.Series.Again != "" {
			how += "; found with something the rule could not read"
			if f.Series.Cut != "" {
				how += ": " + f.Series.Cut
			}
		}
		return deferred + row("ADVERSARIAL_STOP", f.Series.State+" at "+lifeBase(f.Series.Pass)+"; "+how)
	case lifeArmDue:
		return deferred + row("TIMED_DECISION_DUE", "Due and not proceeded on: "+strings.Join(f.Due, ", ")+"; blocked once")
	case lifeArmUnread:
		return deferred + row("BLOCKED (state unreadable)", f.Unread+"; blocked once")
	case lifeArmUnreadPassed:
		return deferred + row("ALLOWED_STATE_UNREADABLE", f.Unread+"; blocked once before, stop allowed")
	case lifeArmPaused:
		text := deferred + row("ALLOWED_BY_PAUSE", "Pause flag present; stop allowed")
		if s.Question {
			text += row("PAUSE_QUESTION_IN_PROSE", "Pause allowed; the reply's final line is a question and the turn carries no AskUserQuestion")
		}
		return text
	case lifeArmNoPipeline:
		return deferred
	case lifeArmOther:
		return deferred + row("ALLOWED_NOT_AIDLC_SESSION", "This session's transcript's last ai-dlc marker: "+f.Kind.String()+"; stop allowed")
	case lifeArmBeat:
		return deferred + row("ALLOWED_BY_LIVE_BEAT", fmt.Sprintf("Backgrounded wait-beat live until epoch %d (now %d); yield allowed", s.Lease.Until, s.Now))
	case lifeArmJob:
		if f.Job.Queued {
			return deferred + row("ALLOWED_BY_LIVE_AGENT", fmt.Sprintf("Queued task-notification q:%s %ds old, not yet delivered (ceiling %ds); it re-invokes the lead; yield allowed", f.Job.ID, f.Job.Age, lifeJobQueue))
		}
		return deferred + row("ALLOWED_BY_LIVE_AGENT", fmt.Sprintf("Background agent %s launched %ds ago has no completion record (ceiling %ds); its notification re-invokes the lead; yield allowed", f.Job.ID, f.Job.Age, lifeStopFar))
	case lifeArmUnkept:
		return deferred + row("ALLOWED_STATE_UNWRITTEN", s.Unkept+"; blocked once before, stop allowed")
	case lifeArmStalled:
		return deferred + row("BACKOFF", f.Run.why(f.Most), "Allowing stop. Investigate transcript for upstream cause.")
	}
	var lines []string
	if s.Question {
		lines = append(lines, "Question in prose: yes")
	}
	if s.Step != "" {
		lines = append(lines, "Current step: "+s.Step)
	}
	if s.Gate != "" {
		lines = append(lines, "Last gate: "+s.Gate)
	}
	gap := fmt.Sprint(f.Run.Gap)
	if f.Run.First {
		gap = "first block (no previous block recorded)"
	}
	lines = append(lines, "Seconds since previous block: "+gap, "Tool call since previous block: "+f.Run.Tool,
		"Reason returned to Claude: forced continuation (Rule 3)")
	return deferred + row(fmt.Sprintf("BLOCKED (rapid-fire %d/%d)", f.Run.Count, f.Most), lines...)
}
