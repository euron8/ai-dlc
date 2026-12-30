package checks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The remedies, printed under the rows they belong to. They are not interchangeable: trimming what should be
// moved loses the record the history exists to keep.

const (
	artifactBudgetWriter = "`" + base.ProgramPath + " " + record.SnapshotUpdateVerb

	artifactBudgetFutureLine = " carries stamp(s) later than the current UTC time -- rewrite each FUTURE stamp below in place (keep line order)" +
		" -- a Recent Activity stamp to `date -u`, an In-Flight dispatched-at cell to its dispatch's ledger ts, verbatim" +
		" -- then add ONE Recent Activity line `<date -u> CLOCK CORRECTION: rewrote <n> future stamp(s) to date -u: <old stamps as bare HH:MMZ>`" +
		" (written so even for dispatched-at cells, <n> counting every rewritten stamp); do this WITHOUT ASKING and before any trim or move." +
		" Edit the snapshot only through " + artifactBudgetWriter + "`: `--line-replace 'Recent Activity' <old-line> <new-line>` for a Recent Activity stamp," +
		" `--row-set <agent> dispatched-at <ts>` for an In-Flight cell, and `--line-add 'Recent Activity'` for the CLOCK CORRECTION line."

	artifactBudgetBackdatedLine = " carries an in-flight dispatched-at earlier than its dispatch -- re-stamp each row below from its spawn-ledger `ts`; never back-date a row to make an older deliverable count."

	artifactBudgetLateLine = " carries an in-flight dispatched-at that is not its dispatch's ledger ts -- replace each LATE row's dispatched-at cell below with the ts its line names, then re-run; never stamp dispatched-at from a clock"
)

// artifactBudgetUnsettledLine closes the list of the rows whose dispatch time is not known. A row in flight is judged by
// its time: where no record tells it, `-` in the cell settles a row whose teammate still works, and a status or a removal
// one whose teammate has ended.
const artifactBudgetUnsettledLine = "an in-flight row whose dispatch time is not known cannot be judged, and is no pass: " +
	"where its line prints a command, that command settles it, and the row stays in flight. Otherwise mend what its line names, or write the tool-use id of its dispatch, the tool_use_id of its spawn-ledger row, into its agent cell. " +
	"Only where its line names no time and neither of these can be done, settle the row without one. " +
	"While its teammate is still working, the row stays in flight with `-` as its dispatched-at, and the teammate is not stopped or re-dispatched. " +
	artifactBudgetWorking + "`" + artifactBudgetRowOp + "--row-set <agent> dispatched-at -`. " +
	"A row that a write adds is written with `-` as its dispatched-at and, while its teammate is still working, the status `" + record.SnapshotStatusInFlight + "`; once it has ended, `" + record.SnapshotStatusStopped + "` or `" + record.SnapshotStatusDelivered + "`. " +
	"Once the teammate of a row that is in the snapshot already has ended, one of three commands settles it. " +
	artifactBudgetStopped + "`" + artifactBudgetRowOp + "--row-status <agent> " + record.SnapshotStatusStopped + "`. " +
	artifactBudgetReachable + "`" + artifactBudgetRowOp + "--row-status <agent> " + record.SnapshotStatusDelivered + "`. " +
	artifactBudgetGone + "`" + artifactBudgetRowOp + "--row-delete <agent>`. " +
	"<agent> is the first word of the row's agent cell."

// When each of the printed commands is the one; the last three set a row's status as the gate procedures do.
const (
	artifactBudgetByLine    = "For a row that is in the snapshot already: "
	artifactBudgetRowOp     = mutateProgram + " " + record.SnapshotUpdateVerb + " "
	artifactBudgetWorking   = "If the row is in the snapshot already and its teammate is still working: "
	artifactBudgetStopped   = "If it was stopped before it delivered: "
	artifactBudgetReachable = "If it delivered and you may message it again: "
	artifactBudgetGone      = "Otherwise, when you will not message it again: "
)

const artifactBudgetStampsRemedy = `
      Fix it now, in the line you just wrote:
        FUTURE     rewrite the stamp to the current time from ` + "`date -u`" + `. A date the entry
                   RECORDS (a deadline) belongs in the body of a line that leads with its
                   own past stamp; only the leading stamp is read there.
        MALFORMED  write the real stamp from the record that holds it (a transcript, a
                   ledger row, a commit). If none does, write an explicit approximation
                   with full digits and a leading ` + "`~` (`~2026-10-15T19:30Z`)" + `.
        BACKDATED  stamp dispatched-at from the dispatch itself: that teammate's
                   spawn-ledger row ` + "`ts`" + `. Never subtract minutes to make an older
                   deliverable count.
        LATE       write the ts its line names as the row's dispatched-at cell, a
                   ` + "`-`" + ` or an empty one included, and make the write again.
                   Never stamp dispatched-at from a clock.
`

const artifactBudgetFutureRemedy = `
      A Recent Activity entry or an In-Flight dispatched-at cell stamped more than
      10 minutes after now records an event that has not happened. Every reader of
      the snapshot -- a gate, a resume, a recovery -- orders by these stamps.

      Remedy, applied by the lead WITHOUT ASKING, BEFORE any trim or section move:
        1. Rewrite each stamp named above in place. A Recent Activity stamp is
           rewritten to the current time from ` + "`date -u`" + ` (e.g.
           ` + "`date -u +%Y-%m-%dT%H:%MZ`" + `). An In-Flight dispatched-at cell is
           rewritten to its dispatch's ledger ts: that teammate's spawn-ledger
           row ` + "`ts`" + `, verbatim. A ` + "`date -u`" + ` there is not its dispatch's ledger ts,
           and the next run reports the row LATE. Keep every line where it is; do
           not re-order the section, and do not move the line to the history file --
           trimming a future stamp away hides it instead of correcting it.
        2. Add ONE Recent Activity line, stamped from ` + "`date -u`" + `, that reads
           ` + "`CLOCK CORRECTION: rewrote <n> future stamp(s) to date -u: <old>`" + ` and
           names each old stamp as a bare ` + "`HH:MMZ` (e.g. `02:30Z, 02:45Z`)" + `. Lead
           the line with its own stamp: a line that does has only that stamp read,
           and one that does not is read whole, old stamps included. ` + "`<n>`" + ` counts
           every rewritten stamp, dispatched-at cells included.
        3. Re-run this check.

      Never take a stamp from memory or from another line -- ` + "`date -u`" + ` is the only
      clock. Ranges (also spaced: ` + "` - `, ` to `" + `, an arrow, before a digit), ` + "`~`" + `
      approximations, ` + "`x`" + ` placeholders and date-only stamps are not checked.
`

const artifactBudgetBreachRemedy = `
      Every read of an over-budget artifact is context the pipeline does not get
      back, and the reads compound: the snapshot alone is whole-read at every gate,
      on every resume, and after every compaction.

      Remedies (they are NOT interchangeable):
        consolidate -> artifact-consolidation.md. Operator-invoked, fidelity-critical.
                       The WHOLE-READ POOL breaches as a SUM, so the remedy is chosen
                       across the four, not per file. Before consolidating: check
                       whether the growth is locked requirements (Rule 13), because
                       consolidation cannot retire one and relocating them needs
                       operator sign-off. Raising the pool is NOT a remedy.
        rotate      -> a rotation was MISSED. Move the epoch to
                       implementation-artifacts/s<N>/<basename>-archive-<k>.md
                       (Rule 25(c)); never rewrite a log. <N> is the sprint that
                       CLOSED. <k> is the first of 2, 3, 4 and so on whose file is not
                       there yet, whether or not <basename>-archive.md is there. State
                       the epoch's span in the archive's FIRST LINE. Overwriting an
                       existing archive is a Rule 25(a) no-loss breach and is
                       irreversible outside git recovery. Do NOT create the next
                       sprint's directory here, and do NOT put a date or status token
                       in the basename.
        prune       -> audit-anchors.md. Never move this file. When neither it nor
                       ` + record.OutputName + `/audit-anchors-archive.md has an entry for the
                       sprint that CLOSED, write that sprint's close record first
                       with the reason reset, abandoned or phased (retro.md section 5b):
                       ` + mutateProgram + ` ` + CloseAuditCloseVerb + ` ` + record.OutputName + `/audit-anchors.md <N> <reset|abandoned|phased> <sha>
                       Then run, <N> being the sprint that closed:
                       ` + mutateProgram + ` retro anchor <N>
                       It keeps the 3 most recent entries and moves the older ones to
                       ` + record.OutputName + `/audit-anchors-archive.md. If the file is
                       still over budget, move its other text verbatim to
                       ` + record.OutputName + `/audit-anchors-archive.md, directly below that
                       file's first line, # Audit Anchors — Archive; create the file with
                       that line when it is absent. Other text is all but the generated
                       header, ## Entries, the code fences, and each - sprint: line with the
                       field lines under it. Commit the two files in one commit.
        trim        -> MOVE superseded content verbatim to ` + record.SnapshotHistoryName + `
                       (write-only, Rule 25(a)), THEN delete it from the snapshot.
                       Never delete it outright. The live file keeps all seven
                       sections: a section is trimmed by moving its SUPERSEDED
                       ENTRIES out, never by dropping the section. In-Flight
                       Teammates is one of the seven -- it is the dispatch ledger,
                       and deleting it is how a lead re-dispatches a teammate that is
                       still alive.
`

const artifactBudgetPoolRemedy = `      Remedy, applied by the lead without asking: file ONE item in
      planning-artifacts/` + artifactBudgetBacklogName + ` under the state directory --
        ### CO-S<N>-WHOLE-READ-POOL-OVER -- <one line naming the pool figure>
        **Status:** OPEN
      -- whose body quotes this run's OVER line and names artifact-consolidation.md
      as the operator-supervised action owed before the next sprint's route. The
      heading or body must carry the token WHOLE-READ-POOL. Then re-run this check.
      Do NOT consolidate here: consolidation is never automatic.
`

func artifactBudgetSchemaRemedy() string {
	return `
      The seven sections are ` + strings.Join(record.SnapshotSections(), ", ") + `.
      gate-validation.md Check 14 defines them; nothing else may be added.

      Remedy: move each unknown section verbatim to ` + record.SnapshotHistoryName + `
      (write-only, Rule 25(a)) and delete it here, with
      ` + artifactBudgetWriter + ` --section-move-to-history <heading>` + "`" + `; a
      missing seven-section heading is added with ` + "`--section-add <heading>`" + `. Do NOT
      fold its content into one of the seven -- that keeps the bytes and loses the
      finding.

      A section nothing in core writes is a section nothing in core reads. It is
      not recovered after compaction, not consumed at any gate, and not part of the
      handoff contract -- it is context the pipeline pays for on every whole-read
      and never spends.
`
}

const artifactBudgetMisfiledRemedy = `
      A line that opens with a bullet and a timestamp is an ACTIVITY ENTRY. Those
      belong under ` + "`## " + record.SnapshotSectionActivity + "`" + ` and nowhere else.

      Remedy: MOVE each line above there. Do not delete it and do not rename the
      heading it is under -- both of those are a different remedy for a different
      finding. Filed elsewhere it is read as that section's content.

      This does NOT change the exit status, at any flag. Sections a project DECLARES
      in ` + artifactBudgetEnvExtra + ` are out of scope: a project that names its own
      section owns what goes under it.
`

const artifactBudgetMarkerRemedy = `
      Superseded content is MOVED, not marked. Strikethrough, a bracketed
      SUPERSEDED annotation, or a bare all-caps SUPERSEDED stamp all leave dead
      prose under a live heading.

      Remedy: move each marked line's superseded content VERBATIM to
      ` + record.SnapshotHistoryName + ` (write-only, Rule 25a) and delete it here.

      NOT flagged, deliberately: lowercase "superseded" as ordinary prose, and the
      compound category label WONTFIX/SUPERSEDED, which names a class of backlog
      item rather than marking this content. ` + "`## " + record.SnapshotSectionInflight + "`" + ` is out
      of scope here -- its struck rows belong to the In-Flight row check.
`

const artifactBudgetStruckRemedy = `
      Rows only. A row is DELETED when the teammate will not be messaged again --
      never struck.

      Remedy: DELETE each struck row whose teammate will not be messaged again.
      Give a delivered, still-reachable teammate the status
      ` + "`" + record.SnapshotStatusDelivered + "`" + ` instead of striking its row.
`

const artifactBudgetStatusRemedy = `
      The status column is a closed set of three, and the leading token of the
      cell must be one of them:

        ` + record.SnapshotStatusInFlight + `            -- dispatched, has not delivered yet
        ` + record.SnapshotStatusDelivered + `  -- delivered, and the lead can still message it
        ` + record.SnapshotStatusStopped + `              -- stopped before delivering, will not be reached

      A teammate that delivered and will not be messaged again has no token:
      DELETE its row. A teammate STOPPED at a handoff keeps its row and takes
      ` + "`" + record.SnapshotStatusStopped + "`" + `, because the successor session cannot tell a deleted row
      from a teammate that never existed. A trailing note after a comma is allowed;
      only the leading token is checked.

      Remedy: KEEP the row and set the leading token of its status cell to one of
      the three. Do not delete it.
`

const artifactBudgetUngovernedRemedy = `
      Each of these is named by a step file, so the pipeline reads it, and none of
      them has a budget or is exempt as a write-only *-history/*-archive sink. They
      are unmeasured, not necessarily too big.

      Decide per artifact, and record the decision in the table or the exemption:
        appended every sprint  -> give it a budget and a remedy (audit-anchors.md
                                  is the worked example).
        rewritten per run      -> a budget still bounds a runaway; pick one.
        write-only sink        -> rename it *-history.md / *-archive.md, which
                                  exempts it and says so out loud.

      Tune the floor with ` + artifactBudgetEnvFloor + `. Silencing a row by raising the
      floor is a decision too -- make it deliberately.
`

const artifactBudgetNoCellRemedy = `
      Check 14 must paste the measurement of the snapshot's budget into its evidence
      cell, and that line carries the measured token count.

      A cell reading ` + "`-`, or `done after this entry`, or a bare `PASS`" + `, records that
      nothing was measured -- not that the check passed. The two are
      indistinguishable afterwards.
`
