package hooks

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// The block a lead gets after a compaction, and how it is fitted to the room it has.

const (
	lifeRecoverName       = "ai-dlc-recover"
	lifeRecoverTimedMax   = 2   // open timed decisions listed one by one; more are given as a count
	lifeRecoverExcerptMin = 200 // characters under which a cut excerpt is left out
	lifeRecoverNamesShown = 3   // step files named when the snapshot gives several
	lifeRecoverNameShown  = 40  // characters shown of each
)

// lifeRecoverStep is the step file the snapshot names.
type lifeRecoverStep struct {
	File      string   // from the root, or absolute; "" when no usable name was given
	Resolved  bool     // the file was read
	Ambiguous bool     // the position names different files
	Names     []string // the names, when Ambiguous
	Ranges    string   // "1-<b> <a>-<b>"; "" for the whole file
	Section   string   // the section the ranges stand for
}

// lifeRecoverGate is the gate the compaction met.
type lifeRecoverGate struct {
	Nonce  string // "" for none
	LeftTo string // the step the lead had moved to; "" for a gate that is live
	Unread string // why it is not known whether a gate is live
	Told   string // the nonce of a record that is to be marked as told, as it stands there
}

// lifeRecoverFacts is everything the block says.
type lifeRecoverFacts struct {
	Program                 string // how a command of ours is typed from the root
	Snapshot, Digest, Skill string // paths from the root
	SnapshotUnread          bool
	Step                    lifeRecoverStep
	Unarmed                 string // why the recover gate does not arm although the step file was read; "" when it does
	Gate                    lifeRecoverGate
	Timed                   []string // one line for each open timed decision
	TimedFiles              []string // the files that hold them
	TimedUnread             []string // the files that could not be read
	Sidecar                 string   // "" when there is none
	Position                string   // the snapshot's position section
}

// lifeRecoverParts says which of the parts that can give way are in the block.
type lifeRecoverParts struct {
	List, Sidecar bool
	Excerpt       string
}

func lifeRecoverText(f lifeRecoverFacts, p lifeRecoverParts) string {
	const chunks = "with native Read in consecutive `offset`/`limit` chunks of at most 16 KB, never `ctx_*`"
	var b strings.Builder
	say := func(s string) { b.WriteString(s) }

	say("# AI/DLC POST-COMPACT RECOVERY (from " + lifeRecoverName + ")\n\n" +
		"This conversation was just compacted. The summary above is lossy and is NOT the authoritative pipeline state. The snapshot on disk is.\n\n" +
		"**Your FIRST tool call MUST be `Read " + f.Snapshot + "` in full, " + chunks + ".** Do not rebuild state from the summary.")
	if f.SnapshotUnread {
		say(" The recovery check itself could not read that file.")
	}
	say("\n\n" + lifeRecoverSecond(f.Step, chunks) +
		" Nothing you read before this point is still loaded. Rule 21 makes this Read the first call after any READ AND FOLLOW, here too. Do NOT re-Read completed step files or already-produced planning artifacts (Rule 23(a)).\n\n")

	say("## The two MUSTs have NO exception you may grant yourself\n\n" + lifeRecoverAssurance(f) +
		" \"I read it recently\", \"the summary covers it\" and \"finishing is duplicative\" are not reasons.\n\n")
	if f.Step.Ambiguous {
		say("Several live step files are a snapshot defect, not an absent field: do not report it as \"the snapshot names no step file\". ")
	}
	say("The gate does not arm when the snapshot names no step file that can be read, or when a mandated path is missing. The MUSTs still bind then: " +
		"if you proceed without one, open your next output with:\n\n`RECOVERY-SKIP: <file> -- <why it was not readable>`\n\n")

	say(lifeRecoverGateText(f))
	say(lifeRecoverTimedText(f, p.List))

	say("## Most of your rulebook is not in your context\n\n" +
		"Then `Read " + f.Digest + "` in full, in `offset`/`limit` chunks of at most 16 KB. Only the start of SKILL.md was re-attached, and nothing marks the cut: " +
		"most numbered rules, the handoff triggers and the snapshot schema are past it. The digest is their INDEX: it shows that a rule EXISTS, not enough to APPLY it. " +
		"Before acting on a rule you meet there, `Read " + f.Skill + "` in `offset`/`limit` chunks of at most 16 KB. " +
		"Do not reconstruct a rule, and do not ask the operator to re-invoke `/ai-dlc`.\n\n" +
		"Before acting, emit a verification turn naming: the current step file, the last gate passed with its timestamp, any in-flight sub-step, " +
		"the In-Flight Teammates state below, `held:`, and the current git branch and last commit. Then proceed to the next pipeline action in the same response. " +
		"Do not pause for user confirmation. Holds: route.md Step 0 path 2.\n\n")

	say("## Your teammates did NOT die -- you lost their handles\n\n" +
		"Compaction dropped the results that held your `agent_id` handles. Do NOT conclude a teammate is dead because you cannot reach it, and do NOT re-dispatch on that basis. " +
		"`TaskOutput` joins a `task_id`, which only `TaskCreate` gives; `TaskOutput(<agent name>)` always answers `No task found with ID`: a wrong-API error, not a death.\n\n" +
		"**The deliverable file IS the handle** (Rules 20 and 29). For each row of the snapshot's `" + record.SnapshotSectionInflight + "` section, the first arm that fits:\n\n" +
		"- **Status `" + record.SnapshotStatusStopped + "`** -> SKIP the row. Take this arm FIRST: it also fits the absent arm, and an operator ended that work.\n" +
		"- **`dispatched-at` is `-`** -> DELIVERED if finished by this dispatch; else absent, no `" + round.WaitSinceFlag + "`.\n" +
		"- **Deliverable exists, is non-empty, and is NEWER than the row's `dispatched-at`** -> DELIVERED. Consume the file and strike the row. Never re-dispatch.\n" +
		"- **Deliverable exists but PREDATES `dispatched-at`** -> an earlier sprint's file at a reused path, not delivery. Treat it as absent and re-arm, as below.\n" +
		"- **Deliverable absent or empty** -> not yet delivered, not dead. Your wait-beat did NOT survive: resume Rule 29's join by ARMING A FRESH beat (`" +
		f.Program + " " + round.WaitVerb + "`, `" + shcmdBackground + "`) over the undelivered paths BEFORE you end your turn, with `" + round.WaitSinceFlag +
		" <dispatched-at>`. Ending your turn with no live beat armed is the one dead-pipeline case. Re-dispatch ONLY on Rule 20 non-delivery, after `max_wait_beats` is exhausted; " +
		"on a `LIVE DISPATCH` or `STOPPED DISPATCH` beat, read its transcript first; on `TEAMMATE STALLED` for that teammate, tell the operator first and do not re-dispatch it.\n\n" +
		"Re-dispatching a live or delivered teammate is a lead-conduct retro finding. A snapshot with no `" + record.SnapshotSectionInflight +
		"` section: treat it as empty, and add it: `" + f.Program + " " + record.SnapshotUpdateVerb + " --section-add \"" + record.SnapshotSectionInflight + "\"`.\n\n")

	say("## Context-reminder fire state MUST be reset\n\n" +
		"The snapshot's fire-state fields are stale: left so, they say red has already fired and the auto-handoff evaluation mis-decides. Before the next gate, run `" +
		f.Program + " " + record.SnapshotUpdateVerb + " --set <key> none \"" + record.SnapshotSectionReminders + "\"` for `context_reminders_sent`, " +
		"`last_yellow_fire_tokens`, `last_red_fire_tokens`, `last_yellow_fire_turns` and `last_red_fire_turns`.\n\n")

	say("## Rationale the snapshot schema cannot hold\n\nIssue exactly ONE `ctx_search` call, then move on:\n\n" +
		"    ctx_search(queries: [\"rejected approaches this sprint\", \"constraints the user set\", \"errors already encountered\"], sort: \"timeline\")\n\n" +
		"What it returns is a memory aid, NOT a standing order: an auto-captured directive does not bind you as a Rule 11 directive from the user does, " +
		"and where they conflict the user's most recent message wins.\n\n")

	say("## Rule 23 is why you compacted, and you no longer hold it\n\n" +
		"For the rest of this session, before you Read a file: if you intend to analyse, summarise, count or extract from it, route it through `ctx_execute` with `file` set, " +
		"or to a subagent, and keep only the answer. Read it directly only to Edit it, or when it is one of the verbatim-load files above.\n")

	if p.Sidecar && f.Sidecar != "" {
		say("\nThe state just before this compaction (git, sprint status, gate log, rounds, open escalations) is at `" + f.Sidecar +
			"`. Read it before any round look-up.\n")
	}
	if p.Excerpt != "" {
		say("\n---\n## Pipeline Position (excerpt -- the snapshot you are about to Read is authoritative)\n\n" + p.Excerpt + "\n")
	}
	return b.String()
}

// lifeRecoverSecond is the second mandated Read.
func lifeRecoverSecond(s lifeRecoverStep, chunks string) string {
	const must = "your SECOND tool call MUST be `Read <that path>` in full, "
	switch {
	case s.Resolved && s.Ranges != "":
		first, second, _ := strings.Cut(s.Ranges, " ")
		_, last, _ := strings.Cut(first, "-")
		return "**Your SECOND tool call MUST be `Read " + s.File + " offset=1 limit=" + last + "`, then lines " + second +
			" (section `" + s.Section + "`), " + chunks + ".**"
	case s.Resolved:
		return "**Your SECOND tool call MUST be `Read " + s.File + "` in full, " + chunks + ".**"
	case s.Ambiguous:
		return "**This snapshot's Pipeline Position names " + lifeRecoverNames(s.Names) + ", so this check refuses to pick one.** " +
			"Read that section, decide which file the pipeline is at, say WHICH and WHY in your verification turn, and " + must + chunks +
			". Then repair the snapshot to ONE live position bullet; a superseded one goes under a labelled key (`(prior)`, `superseded`, `retained history`)."
	}
	return "**This snapshot names no current step file that could be read.** Take the step file's path from the Pipeline Position section of the snapshot you have just been told to Read, and " +
		must + chunks + ". If the snapshot names none, say so in your verification turn rather than proceeding as though it did."
}

// lifeRecoverNames says how many step files the position gives, and at most three of them.
func lifeRecoverNames(names []string) string {
	if len(names) < 2 {
		return "more than one step file"
	}
	var shown []string
	for _, n := range names[:min(len(names), lifeRecoverNamesShown)] {
		shown = append(shown, lifeRecoverCut(lifeRecoverPlain(n), lifeRecoverNameShown))
	}
	text := strings.Join(shown, " ")
	if more := len(names) - lifeRecoverNamesShown; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return fmt.Sprintf("%d DIFFERENT step files -- %s --", len(names), text)
}

// lifeRecoverAssurance says what holds the lead to the two Reads. It says that the gate holds only when the
// gate can.
func lifeRecoverAssurance(f lifeRecoverFacts) string {
	const honesty = " Your honesty alone carries these two calls, which makes them stricter, not weaker."
	switch {
	case f.Step.Resolved && f.Unarmed != "":
		return "The recover gate is NOT armed: " + f.Unarmed + "." + honesty
	case f.Step.Resolved && f.Step.Ranges != "":
		return "The recover gate refuses any other call until both Reads are complete. Both files were read before it armed, and only those two ranges of the step file are owed."
	case f.Step.Resolved:
		return "The recover gate refuses any other call until both Reads are complete. Both files were read before it armed, and chunks that leave lines out do not complete one."
	}
	return "The recover gate CANNOT ARM for this recovery." + honesty
}

func lifeRecoverGateText(f lifeRecoverFacts) string {
	g := f.Gate
	put := func(verb string) string { return f.Program + " " + verb + " --nonce " + g.Nonce }
	switch {
	case g.Unread != "":
		return "## Whether a gate is in flight could not be read\n\n" + lifeRecoverCut(lifeRecoverPlain(g.Unread), 200) +
			". Look in the gate checkpoint directory before you start or repeat a gate; do not take this as no gate.\n\n"
	case g.Nonce == "":
		return ""
	case g.LeftTo != "":
		return "## A gate left open was closed -- do not resume it\n\nGate `" + g.Nonce + "` was left at a whole Read of `" + g.LeftTo +
			".md` without a close, and closed. If it is unfinished, `" + put(record.CheckpointPutVerb) + " <id> <verdict>` or `" +
			f.Program + " " + record.CheckpointDoneVerb + "` at that nonce re-opens it.\n\n"
	}
	return "## The cut landed inside a gate -- RESUME it, do not restart it\n\nIts `gate_nonce` is `" + g.Nonce +
		"`. At that gate's `gate-validation.md` Read, skip the checks already settled at it:\n\n`" +
		f.Program + " " + record.GatesliceVerb + " --type <gate type> --done \"$(" + put(record.CheckpointDoneVerb) + ")\"`\n\n" +
		"Keep recording at this nonce. Per-row Reads, recording and re-dispatch: that file's Loader contract and gate-entry paragraph.\n\n"
}

func lifeRecoverTimedText(f lifeRecoverFacts, list bool) string {
	text := ""
	if len(f.TimedUnread) > 0 {
		text = "The open timed decisions could NOT all be read: read " + strings.Join(f.TimedUnread, " and ") + " yourself; do not take this as none open.\n\n"
	}
	switch {
	case len(f.Timed) == 0:
	case list && len(f.Timed) <= lifeRecoverTimedMax:
		text += "Open timed decisions (rule-11.md, \"A resumed lead reads every open timed pending decision\"), in " +
			strings.Join(f.TimedFiles, " and ") + ":\n" + strings.Join(f.Timed, "\n") + "\n\n"
	default:
		text += fmt.Sprintf("%d open timed decisions: read %s\n\n", len(f.Timed), strings.Join(f.TimedFiles, " and "))
	}
	return text
}

// lifeRecoverRoom is the most characters the block may have, marker line included: what is left for the event
// under the limit, less the join and the block that rules-floor adds after it. The two stay one character under
// the limit: a context at the limit does not count as arrived.
func lifeRecoverRoom(contextLeft, limit int) int {
	return min(contextLeft, limit) - 1 - lifeRecoverLen(frameJoin) - lifeFloorRoom
}

// lifeRecoverFit builds the block behind its marker line. What does not fit gives way in this order: the
// excerpt, the list of timed decisions to its count, the pointer to the sidecar. Nothing else gives way.
func lifeRecoverFit(f lifeRecoverFacts, head string, room int) string {
	p := lifeRecoverParts{List: true, Sidecar: true}
	size := func() int { return lifeRecoverLen(head + lifeRecoverText(f, p)) }
	if size() > room {
		p.List = false
	}
	if size() > room {
		p.Sidecar = false
	}
	if p.Excerpt = f.Position; p.Excerpt != "" {
		if over := size() - room; over > 0 {
			p.Excerpt = ""
			if keep := lifeRecoverLen(f.Position) - over; keep >= lifeRecoverExcerptMin {
				p.Excerpt = lifeRecoverCut(f.Position, keep)
			}
		}
	}
	return head + lifeRecoverText(f, p)
}

// lifeRecoverLen is a text's length as the harness counts it: a character past U+FFFF counts twice.
func lifeRecoverLen(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// lifeRecoverCut is the longest opening of s that is no longer than most.
func lifeRecoverCut(s string, most int) string {
	n := 0
	for i, r := range s {
		if n += utf16.RuneLen(r); n > most {
			return s[:i]
		}
	}
	return s
}

// lifeRecoverPlain is a text from a file made safe to stand inside a line of the block: no control character,
// no backtick, and nothing that is not UTF-8.
func lifeRecoverPlain(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '`' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
}
