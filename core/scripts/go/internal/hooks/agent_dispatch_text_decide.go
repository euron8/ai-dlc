package hooks

import (
	"errors"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

var (
	errAgentNoFile   = errors.New("it is no plain file")
	errAgentSettings = errors.New("they are not JSON to their end, so no role is known to be declared")
	errAgentBrief    = errors.New("the brief its prompt names is not there, is empty or is not one the check reads")
	errAgentSprint   = errors.New("the sprint's number is too large")
)

func agentIsGenerated(def []byte) bool { return state.SyncAgentsGenerated(def) }

func agentChars(s string) int { return utf8.RuneCountInString(s) }

// agentJoin stands between the parts of a context line, and agentSayOpening before the first.
const (
	agentJoin       = " \u2014 "
	agentSayOpening = "dispatch-guard: "
)

// agentRefused opens a refusal, up to its reason.
func agentRefused(role string) string {
	if role == "" {
		return "AI/DLC dispatch guard: refused a dispatch, "
	}
	return "AI/DLC dispatch guard: refused a `" + role + "` dispatch, "
}

func agentHeldText(description string) string {
	return "AI/DLC dispatch guard: refused a re-send. An `Agent` call with description \"" + base.ShownName(description) + "\" was rejected by the concurrency cap (\"" + agentHoldText + " ... Do not retry\"), and no agent of this session has exited since: this transcript holds no agent notification and no non-error Agent/Task result after that rejection, so no slot has freed. Rule 28: \"Hold the rejected set, and re-dispatch exactly that set only after an agent of this session has exited since the rejection -- never in the next message.\" Arm one bounded-join beat over the launched agents' paths and re-dispatch this spawn after the next agent notification."
}

// agentWaiverRefusal is why the gate would discard an adjudicator's pass, "" when it would not. failed is why it
// could not be told which rows a later dispatch cleared; none counts as cleared then.
func agentWaiverRefusal(sprint string, unnamed []string, left []agentWaiverRow, failed string) string {
	var say []string
	if len(unnamed) > 0 {
		var heads []string
		for _, h := range unnamed {
			heads = append(heads, base.ShownName(h))
		}
		say = append(say, "An OVERRIDDEN entry for sprint "+sprint+" in docs/escalations/pending.md dispositions Check 22 and names no spawn of that sprint: "+strings.Join(heads, " ")+" -- Check 22 clears exactly the spawns an entry names (gate-validation.md, Check 22 clearing arm 1), so this waiver clears nothing and the gate would fail on it. Name each waived spawn verbatim: its spawn-ledger tool_use_id, its agent id, or its dispatch name (a name equal to the role, such as `dev`, names no one spawn; nor does a name that two spawns of the sprint share: give the tool_use_id there).")
	}
	if len(left) > 0 {
		var keys []string
		for _, r := range left {
			keys = append(keys, base.ShownName(r.key()))
		}
		text := "Sprint " + sprint + " has spawn-ledger rows recorded `shard: " + agentShardInvalid + "` that are neither remediated by a sharded re-dispatch nor named and remediated by an OVERRIDDEN entry: " + strings.Join(keys, " ") + ". Check 22 arm S3 fails each one until it is repaired. The operator-free repair: re-dispatch the row's role SHARDED (a real `shard: <i>/<N> <key>` or `shard: cross/<N> <key>` line; `none (<n>)` is not a repair) with one brief line `remediates: <tool_use_id>` naming that row, and let it run; the row then counts as remediated and the gate needs no escalation entry. The alternative is an OVERRIDDEN entry that names the row and remediates it one of the two ways Check 22 clearing arm 4 accepts -- the work was re-dispatched sharded, stated in the entry's Remediation (`**Remediation:** the work was re-dispatched sharded as <names>`), or the exception that actually applied is named (`exception (3)`, or its short name such as `authoring-chain`). A sentence saying none of the four applies, or naming them only as \"the four\", remediates nothing."
		if failed != "" {
			text += "\nWhich rows were remediated could not be told, so no row was counted remediated: " + failed + "."
		}
		say = append(say, text)
	}
	if say == nil {
		return ""
	}
	return agentRefused(agentRoleAdjudicator) + "because the gate would discard its pass. " + strings.Join(say, " ")
}

func agentShardText(role, raw string) string {
	return agentRefused(role) + "because its brief declares a serial exception that is not one of Rule 28's four: \"shard: " + base.ShownName(raw) + "\". `" + role + "` is a shardable role, so the spawn-ledger row this dispatch would write is one Check 22 arm S3 fails at the gate. 'shard: none (<1-4>)' names one of the four exceptions, by number or short name: 1 data-dependency, 2 pass-repair-pass, 3 authoring-chain, 4 serial-document. A single-voice or unsharded dispatch is 'shard: 1/1 <key>', which the grammar accepts (N may be 1). The serial remediator dispatched after `" + round.JoinVerb + "`, appending to its joined record, carries 'shard: none (authoring-chain)'; any other remediator over several files is sharded instead. Only the first parenthesised group is read, so put any commentary AFTER the closing parenthesis, as in 'shard: none (authoring-chain) -- after the join'. A quoted 'shard:' line counts as a shard line, so fence any pasted output (``` or ~~~). Re-dispatch sharded, or with the exception that actually applies: exactly one line 'shard: <i>/<N> <key>', 'shard: cross/<N> <key>' or 'shard: none (<1-4>)'."
}

func agentShardDirText(said string) string {
	return "AI/DLC dispatch guard: refused an `adversary` dispatch, because its brief names a shard directory the merge will refuse, so every shard written there is rewritten after the pass finishes. `" + round.MergeAdversarialVerb + "` answers: " + said + " Re-send the brief naming <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/ (the artifact under review, never its -adversarial series stem)."
}

// agentCitationRefusal refuses a declared role that its contract line reached by no way.
func agentCitationRefusal(b agentBinding) string {
	if b.Cited || !b.Pins.Declared {
		return ""
	}
	return agentRefused(b.Role) + "because the Rule 19(b) role-contract line reached the teammate by neither carrier: the brief does not name `.claude/team-roles/" + b.Role + ".md`, and no bound `.claude/agents/" + b.Role + ".md` definition carrying that line was selected. `" + b.Role + "` is a declared aiDlcRoles role, so the spawn-ledger row this dispatch would write is one Check 22 fails at the gate (role_contract_cited=false). Re-send it with the brief line \"" + agentContractSay + "`.claude/team-roles/" + b.Role + ".md`. Read it first.\", or select the rendered definition that carries it (re-render with `" + round.WaitCommand(state.SyncAgentsVerb) + "` if it is stale)."
}

func agentCoverText(role, shard, missing string) string {
	_, of, _ := agentShardParts(shard)
	return agentRefused(role) + "because its brief declares the ONE cross agent of the dispatch (\"shard: " + base.ShownName(shard) + "\") and its ordinal list omits part(s) " + missing + " of 1.." + of + ". One cross agent replaces the per-group crosses only when its brief covers the whole partition, so the spawn-ledger row this dispatch would write is one Check 22 arm S4 fails at the gate. Re-send it covering all K: the ordinal list after `g1/1` must name every ordinal 1..K, comma-separated, as in 'shard: cross/3 g1/1 1,2,3'."
}

func agentMarkRefusal(engine string, m agentMark) string {
	if !m.Refused {
		return ""
	}
	return "AI/DLC dispatch guard: refused a dispatch whose brief tells the teammate to run a `" + round.WaitMarkVerb + "` that will be refused after the work is done: the last field must be " + round.WaitFindingsField + "<n> (got '" + base.ShownName(m.Last) + "'). The line: " + base.ShownName(m.Line) + " -- Re-dispatch with the line rendered as: " + base.ShownName(m.Remedy) + " -- the grammar is " + agentMarkGrammar(engine, "<file>", "<role>") + ", with <n> the number of findings in the file (0 when it carries none). Any other count goes in the deliverable, not on the marker line."
}

func agentMarkGrammar(engine, file, role string) string {
	return base.EngineCommand(engine, round.WaitMarkVerb, file, "<step>", role, "<shard>", round.WaitFindingsField+"<n>")
}

func agentSeatText(engine, role, seat string, l agentLines, m agentMark) string {
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return base.ShownName(s)
	}
	return agentRefused(role) + "because its prompt names the party seat file " + base.ShownName(seat) + " and its spawn-ledger row would carry neither a `mark_file` naming a seat of this role and sprint (recorded: " + or(m.File, "none; no one well-formed `"+round.WaitMarkVerb+"` line") + ") nor a `shard: <i>/<K>` or `shard: cross/<K>` value (recorded: " + or(l.Shard, "null") + "). The party join (`" + round.JoinVerb + "`) refuses a seat file whose row carries neither, so this seat would be refused by the party join after the repair runs. Nothing was launched. Re-dispatch the seat with `role: " + role + "` plus a `" + record.BriefPromptKey + " <path>` line naming a brief under " + record.OutputName + "/planning-artifacts/ that carries its `" + agentMarkGrammar(engine, "<seat file>", role) + "` line and a `shard: <i>/<K> <part-key>` line (the one cross seat: `shard: cross/<K> g1/1 <ordinals>`), as `" + round.WaitCommand(round.BriefPartyVerb) + "` writes them."
}

// agentWorktreeKey opens the line by which a brief puts its teammate in a worktree.
const agentWorktreeKey = "Worktree:"

// agentEngineText refuses a worktree dispatch that gives no engine (named false) or another one. The line to add
// stands on a line of its own, as it is to be pasted.
func agentEngineText(role, given string, named bool, own string) string {
	key := record.BriefEngineKey
	why := "because its brief has a `" + agentWorktreeKey + "` line and no `" + key + "` line"
	where := "at the start of a line"
	if named {
		says := "names " + base.ShownName(given) + ", which is not the engine of this dispatch by its whole path"
		if given == "" {
			says = "names no path"
		}
		why = "because the first `" + key + "` line of its brief " + says
		where = "above any other `" + key + "` line"
	}
	return agentRefused(role) + why + ". In a worktree a relative `scripts/ai-dlc` is that worktree's own engine, not the lead's. Nothing was launched. Add this one line to the prompt, " + where + ", and nothing else, then send the same dispatch again:\n" + key + " " + base.ShellWord(own)
}

func agentDeliverableText(role string) string {
	key := record.BriefDeliverableKey
	return agentRefused(role) + "because its brief carries no `" + key + " <path>` line, so no In-Flight row could be written for it and you would write that row by hand. Nothing was launched. Re-send the same dispatch with one line at the start of a line in the prompt: `" + key + " <the one path this teammate writes>` (the path the brief already names, never an invented one; a sharded dispatch names its own shard path; several files: the primary one). A `" + round.WaitMarkVerb + "` line whose file argument still carries a `<...>` placeholder (such as `<your file>`) names no file for the row: fill in the real path, or add the `" + key + "` line. The row is then written with its dispatched-at stamp. A dispatch with no file to wait on (a commit, an edit set, a reply) is run in the foreground with `run_in_background: false`, which this check does not judge. Grammar: the FIRST line beginning `" + key + "`, its first token carrying a `/` or a dotted extension (_gate-procedures.md, Sub-step snapshot update, item 3)."
}

func agentSerialNote(engine, file, pass string) string {
	f := base.ShownName(file)
	return "WARN: this remediator brief seals the serial repair record " + f + " with `" + round.WaitMarkVerb + "`, so the record will not carry repair-complete: serial. When this call returns its agentId, message the agent to close with `" + base.EngineCommand(engine, round.WaitMarkRepairVerb, f, pass) + "` instead, and join " + f + " with " + round.WaitCompleteRepairFlag + " " + round.WaitDispatchFlag + " <agentId> (a plain wait waits for a seat-complete: line that never comes)."
}

// agentRewriteText is what a corrected dispatch says: the reason of its permission, and the line for the lead.
func agentRewriteText(b agentBinding, requested string) (reason, say string) {
	e, pin := b.Edits, "aiDlcRoles."+b.Role
	def := ".claude/agents/" + b.Role + ".md"
	reason = "AI/DLC dispatch guard: bound `" + b.Role + "` from `" + pin + "` in .claude/settings.json."
	say = agentSayOpening + b.Role + " bound from " + pin
	if !b.RoleReadable {
		reason = "AI/DLC dispatch guard: the role file of `" + b.Role + "` is not readable, so nothing was bound."
		say = agentSayOpening + b.Role + " not bound, its role file is not readable"
	}
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return base.ShownName(s)
	}
	add := func(r, s string) {
		if r != "" {
			reason += " " + r
		}
		say += agentJoin + s
	}
	if e.Model != "" {
		note := "no `model` param was passed"
		if requested != "" {
			note = "`model: \"" + base.ShownName(requested) + "\"` did not carry the configured key `" + e.Model + "`"
		}
		add("Set `model` to \""+e.Model+"\" ("+b.PinModel+")"+agentJoin+note+".",
			"model="+e.Model+" ("+b.PinModel+"), requested: "+or(requested, "<absent>"))
	}
	if e.Type != "" {
		add("Set `subagent_type` to \""+b.Role+"\" and removed `name` and `model`, so "+def+" is selected: a definition binds the role's effort, which no tool parameter can, and a `name` routes the spawn to the teammate runner that drops it.",
			"subagent_type="+b.Role+" (definition "+def+": model="+or(b.DefModel, "<none>")+", effort="+or(b.DefEffort, "<none>")+"); name and model params removed")
	}
	if e.Cite != "" {
		add("Added the Rule 19(b) role-contract line for `.claude/team-roles/"+b.Role+".md` to the head of the prompt, because the selected "+def+" is not a current carrier for this session (no snapshot of it taken at this session's start, or its embedded contract differs from the role file).",
			"the Rule 19(b) line for .claude/team-roles/"+b.Role+".md was added to the prompt: the definition is not a current role-contract carrier for this session")
	}
	switch {
	case e.Base != "":
		add("Opened the prompt with `"+agentBaseKey+" "+e.Base+"`, because the copy of the base contract this session loaded equals the installed role file.",
			"the prompt opens with "+agentBaseKey+" "+e.Base)
	case e.Strip:
		add("Removed a `"+agentBaseKey+"` line from the prompt: only this guard writes it, and it did not find the base copy current.",
			"an incoming "+agentBaseKey+" line was removed from the prompt")
	}
	reason += " Config is authoritative for both; a call site does not override it. To change either value, edit that config entry."
	render := "`" + round.WaitCommand(state.SyncAgentsVerb) + "`"
	unrendered := !b.Bound && b.Pins.DefModel != "" && b.Pins.DefEffort != ""
	switch {
	case b.Pins.Refused != nil && (b.Stale || unrendered):
		what := "no rendered " + def
		if b.Stale {
			against := " against the settings' " + or(b.Pins.DefModel, "<none>") + "/" + or(b.Pins.DefEffort, "<none>")
			if b.Pins.DefModel+b.Pins.DefEffort == "" {
				against = ", and what the settings pin is not known"
			}
			what = def + " is STALE (it declares model=" + or(b.DefModel, "<none>") + "/effort=" + or(b.DefEffort, "<none>") + against + "), so it was NOT selected"
		}
		add("", "NOTE: "+what+", and nothing binds this role's effort. No definition can be rendered from .claude/settings.json as it stands ("+writeWhy(b.Pins.Refused.Error())+"): mend that file first, then render: "+render)
	case b.Stale && b.Pins.DefModel == "":
		add("", "NOTE: "+def+" is STALE (it declares model="+or(b.DefModel, "<none>")+"/effort="+or(b.DefEffort, "<none>")+", and a render writes no definition for this role from the settings as they stand), so it was NOT selected and nothing binds this role's effort. Mend "+pin+" if the role is to have one, then render: "+render)
	case b.Stale:
		add("", "NOTE: "+def+" is STALE (it declares model="+or(b.DefModel, "<none>")+"/effort="+or(b.DefEffort, "<none>")+" against the "+or(b.Pins.DefModel, "<none>")+"/"+or(b.Pins.DefEffort, "<none>")+" that a render writes from "+pin+"), so it was NOT selected and nothing binds this role's effort. Re-render: "+render)
	case unrendered:
		add("", "NOTE: no rendered "+def+", so the configured effort ("+b.Pins.DefEffort+") binds nothing and this teammate runs at whatever effort its session resolved. Render it: "+render)
	}
	return reason, say
}

// agentSprintNote is said of a dispatch in a project whose snapshot names no sprint that can be read.
func agentSprintNote() string {
	return "WARN: the pipeline snapshot names no sprint that can be read, so this dispatch's spawn-ledger row carries none and the spawn check counts it for no sprint. If a sprint is running, the lead writes its number, in digits, before the next dispatch: `" +
		round.WaitCommand(record.SnapshotUpdateVerb, record.SnapshotSetSprint) + "`. A snapshot without that section gets it first: `" +
		round.WaitCommand(record.SnapshotUpdateVerb, record.SnapshotAddSprint) + "`. If one of them is refused, only the operator can mend " + record.SnapshotName +
		": one line `" + record.SnapshotSprintLine + "`, at the left margin, under `## " + record.SnapshotSectionSprint + "`, and no other sprint line."
}
