#!/bin/bash
#
# AI/DLC shared predicates: is a human-requested handoff PENDING right now, and is a
# dispatched teammate still LIVE (the second, at the end of this file)?
#
# NOT A HOOK. No event invokes this; sibling hooks `.`-source it. Both the
# distribution's I13 and the consumer's validate-hook-registration.sh derive their
# library exemption from the OTHER side of the join -- a file in core/hooks/ is a library
# exactly while some sibling sources it -- so this needs no entry in any skip list and no
# registration in settings.json. Registering it would wire a consumer's settings to a
# command that reads no stdin and decides nothing.
#
# WHY ONE PREDICATE AND NOT TWO COPIES. Two hooks ask this question at two different
# moments -- ai-dlc-continue.sh at the Stop seam (did the handoff actually complete?) and
# ai-dlc-recover.sh after a compaction (which step file is the pending work?). They had
# begun to answer it differently, which is the drift schemas/pause-routing.json already
# exists to prevent one level down. The handoff vocabulary is declared there and read
# here; it is not spelled in this file either.
#
# ------------------------------------------------------------------------------------
# THE THREE KEYS, AND WHY THERE ARE THREE
#
# A handoff is pending when the pipeline is paused AND at least one key holds. They are
# ordered by how much LEAD COOPERATION each requires, and the last one requires none --
# which matters because the episode that produced this predicate is one where the lead
# never loaded steps/handoff.md at all.
#
#   1. THE ENTRY MARKER. steps/handoff.md writes it as its first action, so a compaction
#      landing anywhere inside the 5-step procedure is detectable. Precise, and the only
#      key that positively means "the procedure is in progress" rather than "was asked
#      for". It exists because a marker written at the END records only handoffs that did
#      not need recording.
#   2. THE SNAPSHOT'S HANDOFF SECTION. What real snapshots carry today: a lead that
#      improvises a handoff record writes this heading. Kept as a key because key 1 only
#      starts appearing on the NEXT handoff after this ships, while a consumer mid-handoff
#      at pull time has this one and nothing else.
#   3. THE CONTINUATION LOG, THIS SESSION'S ROWS. ai-dlc-pause.sh and
#      ai-dlc-answer-capture.sh write the operator's request with no lead cooperation at
#      all. This is the key that fires when the lead did nothing.
#
# KEY 3 IS BOUNDED TO THE CURRENT SESSION, AND THAT BOUND IS THE CROSS-SESSION DISCHARGE.
# The log is rotated per sprint (Rule 25(c)), so "any handoff row" stays true for every later
# session in the sprint and would block ordinary work at its first Stop -- a guard that wedges
# correct sessions is worse than the defect it catches. Measured on the reference consumer's
# episode: the request and every turn for the next 37 minutes carry one session id, which
# changes at the next session.
#
# THE IN-SESSION DISCHARGE IS THE VERIFIED COMPLETION STAMP. When `.handoff-complete` parses
# and its `session:` line is the session being asked about, a row counts only if its
# `## <ts> -- USER_PAUSE` header timestamp is >= the stamp's `completed_at`. A tie counts, a row
# whose timestamp does not parse counts, and the comparison is by VALUE, never log position.
# With no parseable stamp, or a stamp from another session, every row of the session counts.
# The pause flag discharges nothing: every operator message re-raises it.
#
# AND IT IS NOT "THE MOST RECENT ROW". That spelling was built, measured against the
# consumer's real log at each of its 22 recorded compactions, and REJECTED: it fires on 1
# of 22 and not on the episode this exists for. The operator asked for the handoff, then
# asked ABOUT it four minutes later, and the second row is newer -- asking whether a
# handoff ran is the most likely thing to type just before the compaction that lands
# inside one. Scanning this session's rows finds the request; reading only the newest
# finds the question and reports nothing.
#
# THE OPERATOR-PROSE FIELDS ARE THE SIGNAL, AND `- Question` IS NOT ONE OF THEM.
# ai-dlc-answer-capture.sh labels that field "NOT the intent signal" in the row it writes,
# because it is lead-authored; letting it count would hand the lead a way to route its own
# guard.
#
# THE PATTERNS ARE APPLIED TO THE EXTRACTED FIELD VALUE, NEVER TO THE LOG LINE. The
# declared vocabulary spells a terse request as the anchored `^ *hand[ -]?off *$`, which
# cannot match a line still carrying its `- Prompt (first 120 chars): ` prefix. A line-wise
# grep therefore scores a real request as a non-instance and returns a clean, plausible
# zero -- the failure mode where the search grammar cannot spell its own subject.
#
# FAIL CLOSED TO "NOT PENDING". Every unreadable input returns 1. A false PENDING reroutes
# a mandated Read and blocks a Stop; a false NOT-PENDING leaves today's behaviour standing.
# Only one of those can wedge a correct session.
#
# A LEAD-STARTED HANDOFF (context pressure, no operator request row) is armed by key 1, the
# entry marker, or by a NEW snapshot record line inside the grammar below. Nothing else arms it.

# THE RECORD GRAMMAR, defined once. ai-dlc-continue.sh's stamp writer and key 2 both select
# record lines through ai_dlc_handoff_records, the same `grep -iE` on this one expression; a
# second copy of the regex is a second grammar. The optional `- ` is the list-item spelling.
AI_DLC_HANDOFF_RECORD_RE='^[[:space:]]*(-[[:space:]]+)?(#{1,6}[[:space:]]*)?(\*\*)?HANDOFF POINT'
ai_dlc_handoff_records() { # <snapshot> -> every record line, verbatim; exit 1 when there is none
  # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
  ( grep -iE "$AI_DLC_HANDOFF_RECORD_RE" "$1" 2>/dev/null )
}

# ai_dlc_handoff_stamp <stamp>: sets AI_DLC_HC_AT and AI_DLC_HC_SESS from a stamp whose line 1
# parses as `completed_at: <UTC ISO>`; exit 1 and both empty otherwise (absent, legacy 0-byte,
# unparseable). Builtins only: every Stop pays for this call.
ai_dlc_handoff_stamp() {
  local _l1="" _l2="" _re='^completed_at: ([0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z)$'
  AI_DLC_HC_AT=""; AI_DLC_HC_SESS=""
  [ -f "$1" ] && [ -r "$1" ] || return 1
  { IFS= read -r _l1; IFS= read -r _l2; } < "$1" 2>/dev/null
  [[ $_l1 =~ $_re ]] || return 1
  AI_DLC_HC_AT="${BASH_REMATCH[1]}"
  case "$_l2" in "session: "*) AI_DLC_HC_SESS="${_l2#session: }" ;; esac
  return 0
}

# ai_dlc_handoff_pending <state_dir> <session_id> <pause_routing_schema>
# Exit 0 = a handoff is pending. Exit 1 = it is not, or the question could not be answered.
# Sets AI_DLC_HANDOFF_KEY to the key that fired, for the caller's log line.
ai_dlc_handoff_pending() {
  local _sd="${1:-}" _sess="${2:-}" _schema="${3:-}"
  AI_DLC_HANDOFF_KEY=""

  [ -n "$_sd" ] || return 1
  # THE PAUSE FLAG IS NECESSARY AND NOWHERE NEAR SUFFICIENT. It is raised by every Rule 3
  # pause point and by every operator message, and steps/handoff.md step 5 creates it
  # itself -- so on its own it is as true after a completed handoff as during a pending
  # one. It is here only to bound the keys below to a pipeline that is actually paused. It
  # discharges nothing: every operator message re-raises it, so in-session a stale key is
  # discharged by the completion stamp (keys 2 and 3) and across sessions by key 3's session
  # bound.
  [ -f "${_sd}/pipeline-paused.flag" ] || return 1

  # Key 1 -- the entry marker.
  if [ -f "${_sd}/.handoff-in-progress" ]; then
    AI_DLC_HANDOFF_KEY="entry-marker"
    return 0
  fi

  # Key 2 -- a handoff record in the snapshot. Anchored to the START OF A LINE so a MENTION in
  # prose ("see the HANDOFF POINT section below") is not a key; the record opens its own line.
  #
  # THE HEADING IS OPTIONAL, AND REQUIRING IT SCORED ZERO ON THE ONLY REAL INSTANCE THAT EXISTS.
  # The first cut demanded `^#{1,6}`. The reference consumer's live record is a BOLD PARAGRAPH
  # LEAD-IN with no `#` at all -- `**HANDOFF POINT (operator-requested, mid gate-3 ...).**` --
  # so the grammar missed the very record this key was added to detect, against a control of 1
  # on a synthetic heading. Isolated by prepending `## ` to that one line and nothing else,
  # which flipped it to PENDING.
  #
  # THE CAUSE IS THAT THE SHAPE CAME FROM THE READER. Nothing in this tree PRODUCES this record
  # -- a lead writes it, by hand, improvising -- so there was no producer to seed from and the
  # first grammar was written from the same imagination as its own test case. It matched
  # everything I invented and nothing a consumer had actually written.
  #
  # AND THE RECORD HAS NO LIFECYCLE OF ITS OWN, WHICH IS WHY THE COMPLETION STAMP IS PART OF THE
  # KEY. Key 1 is a FILE a completing handoff deletes, so it is self-clearing by construction.
  # Key 2 is PROSE in a document whose only writer APPENDS -- nothing in this distribution ever
  # removes the line, against an impossible-token control of 0 over the same corpus -- so once
  # true it was true permanently, and every later Stop of a paused session armed the guard on a
  # handoff that had finished days earlier. Measured on the reference consumer: one record, two
  # days old, the guard firing five times across one maintenance session that owed no handoff
  # protocol at all. Widening or narrowing the grammar changes WHICH stale line arms it, never
  # that a stale line arms it; the repair is a lifecycle, at the key.
  #
  # THE STAMP IS WRITTEN BY THE GUARD, NEVER BY THE PROCEDURE. ai-dlc-continue.sh writes
  # `.handoff-complete` on the branch where every Check 0 arm is satisfied -- steps 1, 3, 4 and
  # 5 all recorded -- and NOT on the branch where the backoff releases, which allows a Stop it
  # could not verify. A record a program writes from its own input attests intent and not
  # completion; this one is written by the reader that just checked the five steps.
  #
  # THE DISCHARGE IS BY RECORD LINE, NEVER BY MTIME, WHEN THE STAMP PARSES. The stamp holds
  # `completed_at:`, `session:` and every record line the snapshot carried when it was written.
  # Key 2 fires iff the snapshot now carries a record line that is NOT among those lines, by
  # exact whole-line set membership in awk: an ordinary later snapshot write leaves the record
  # lines unchanged and stays discharged, and a new or edited record line arms it. Not
  # session-bound: the snapshot is a shared document.
  #
  # WITH NO PARSEABLE STAMP (absent, legacy 0-byte, unparseable) THE TEST IS "SNAPSHOT NEWER
  # THAN STAMP", never the inverse: bash 3.2's `-nt` is whole-second, two files written in one
  # second are `-nt` in NEITHER direction, and this form arms that case. An absent stamp fires.
  local _snap="${_sd}/pipeline-snapshot.md" _hc="${_sd}/.handoff-complete" _rec=""
  if [ -r "$_snap" ]; then
    if ai_dlc_handoff_stamp "$_hc"; then
      if _rec="$(ai_dlc_handoff_records "$_snap")" \
         && ( LC_ALL=C awk 'NR == FNR { if (FNR > 2) done[$0] = 1; next } !($0 in done) { hit = 1 } END { exit !hit }' "$_hc" - <<<"$_rec" ); then
        AI_DLC_HANDOFF_KEY="snapshot-section"
        return 0
      fi
    elif ai_dlc_handoff_records "$_snap" >/dev/null \
         && { [ ! -f "$_hc" ] || [ "$_snap" -nt "$_hc" ]; }; then
      AI_DLC_HANDOFF_KEY="snapshot-section"
      return 0
    fi
  fi

  # Key 3 -- this session's request rows in the continuation log.
  local _log="${_sd}/pipeline-continuation-log.md"
  [ -n "$_sess" ] && [ -r "$_log" ] && [ -n "$_schema" ] && [ -r "$_schema" ] || return 1
  command -v jq >/dev/null 2>&1 || return 1

  local _hi _hm _prose
  _hi="$(jq -rj '.handoff_intent_pattern // ""' "$_schema" 2>/dev/null)"
  _hm="$(jq -rj '.handoff_mention_exclusion_pattern // ""' "$_schema" 2>/dev/null)"
  [ -n "$_hi" ] && [ -n "$_hm" ] || return 1

  # THE USER_PAUSE RULE FLUSHES BEFORE IT RESETS, and leaving that out is not a style point:
  # this rule ends in `next`, so without the flush a second USER_PAUSE header discards the
  # first block's prose and only the LAST block of the session survives. That degenerates
  # into exactly the "most recent row" reading this predicate exists to avoid, silently, and
  # a log with one row cannot tell the two apart. Caught by a probe seeding two rows where
  # the request is first and a question about it is second -- the episode's own shape.
  #
  # THE STAMP BOUNDS THE ROWS, BY VALUE. `since` is the stamp's `completed_at` only when the
  # stamp parses AND names this session; a row whose header timestamp (field 2) parses and is
  # strictly below it is discharged. Compared as strings under LC_ALL=C on one fixed-width UTC
  # format; never by position, because rows can be printed out of order.
  local _since=""
  ai_dlc_handoff_stamp "${_sd}/.handoff-complete" && [ "$AI_DLC_HC_SESS" = "$_sess" ] && _since="$AI_DLC_HC_AT"
  _prose="$(LC_ALL=C awk -v sess="$_sess" -v since="$_since" '
    /^##[[:space:]].*--[[:space:]]USER_PAUSE[[:space:]]*$/ {
      if (inb && mine) out = out buf; inb=1; mine=0; buf=""
      t = $2 ""
      live = (since == "" || t !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z$/ || t >= since)
      next
    }
    /^##[[:space:]]/ { if (inb && mine) out = out buf; inb=0 }
    inb && live && /^-[[:space:]]+Session:[[:space:]]/ { if (index($0, sess) > 0) mine=1 }
    inb && /^-[[:space:]]+(Prompt|Answer)[[:space:]]*\(first[[:space:]]+120[[:space:]]+chars\)[[:space:]]*:/ {
      line=$0; sub(/^[^:]*:[[:space:]]*/, "", line); buf = buf line "\n"
    }
    END { if (inb && mine) out = out buf; printf "%s", out }' "$_log" 2>/dev/null)"

  [ -n "$_prose" ] || return 1
  # PER ROW, NEVER OVER THE SESSION'S PROSE JOINED. The exclusion is a veto on the row that
  # DISCUSSES the mechanism; applied to every row at once it vetoed the whole session the
  # moment any row carried an excluded token -- and `/ai-dlc` is one. Every session the
  # operator starts with `/ai-dlc resume` therefore had key 3 disarmed for its whole life, and
  # the request row this key exists to see (`handoff`, typed mid-turn, never a transcript
  # message) was scored NOT PENDING. Measured by driving this function on the reference
  # consumer's real log for the session that filed
  # PC-S308-HANDOFF-PROCEDURE-5-STEP-NOT-FOLLOWED: rc=1; the same rows with the `/ai-dlc resume`
  # row removed: rc=0; a synthetic two-row log, `/ai-dlc resume` then `handoff`: rc=1. A row is
  # a request when IT matches the intent pattern and IT does not match the exclusion.
  #
  # Fed by here-strings, never a pipe: `grep -q` leaves at its first match and the writer
  # then takes EPIPE, which under pipefail reports NOT-FOUND on input that matches.
  local _row
  while IFS= read -r _row; do
    [ -n "$_row" ] || continue
    if ( grep -qiE "$_hi" <<<"$_row" ) && ! grep -qiE "$_hm" <<<"$_row"; then
      AI_DLC_HANDOFF_KEY="log-request"
      return 0
    fi
  done <<<"$_prose"
  return 1
}

# ====================================================================================
# THE LIVE-AGENT PREDICATE, shared by ai-dlc-continue.sh (Check 0, the handoff guard) and
# ai-dlc-commit-inflight-guard.sh (a PreToolUse deny on a lead-tree `git commit`). Both hooks
# ask whether a dispatched teammate is still live, so one copy answers for both: the
# commit guard then cannot pass a commit the Stop guard would call unsafe, or the reverse.
# Two functions, the two halves of Check 0: the In-Flight Teammates table, and the open
# dispatches no table row has to name.
#
# The teammate-sweep arm. Reads the LAST cell of every table row inside the
# `## In-Flight Teammates` section, which is the `status` column route.md defines. The
# last NON-EMPTY cell, because a markdown row's trailing pipe makes split() produce an
# empty final field and a positional index would read that instead of the status.
#
# THE LEADING `|` IS OPTIONAL. Markdown renders a row with or without it and the
# reference consumer writes the bare form, so a gate keyed on it saw NONE of the rows
# in that section. Measured on the live snapshot: this arm found 1 in-flight row
# where the relaxed form finds 5, the 4 it could not see all being live teammates --
# a handoff allowed with teammates still running, which is the exact state this arm
# exists to block. The sibling check_inflight_status in validate-artifact-budget.sh
# carried the same gate and is relaxed in the same change; check_inflight_rows beside
# it never did, being content-keyed on the strikethrough.
#
# A PIPELESS LINE MUST CARRY THE COLUMN COUNT THE HEADER DECLARES, because that header is
# pipeless too and so is prose. Recorded at the row whose last cell is `status`, which
# is the table declaring its own width -- derived, not a fitted constant. Measured on
# the discriminating input: a section whose prose ends `... is | in-flight` is convicted
# by the bare `/\|/` form and not by this one, and that false positive would block every
# handoff in that sprint with no row to strike. The header exits at the `status` arm
# before any token test, so it is never read as a teammate.
#
# THE WIDTH TEST IS RESTRICTED TO PIPELESS LINES. Applied to every row it LOSES a
# finding this arm has today: a piped row carrying a stray `|` inside a cell splits one
# field wide, and the uniform form acquits it. Measured 1 hit against 1 for the shipped
# gate on that input; the relaxation is a strict superset over the consumer corpus.
#
# THE SAME awk ALSO COUNTS DATA ROWS, and there is deliberately no second table
# grammar. The In-Flight arm of Check 0 needs to know whether the table has ANY data row,
# which is the identical parse this one already performs -- header detection, the
# derived width, the pipeless relaxation and all. A second reader written beside it
# would drift from this one silently and would be wrong in exactly the ways the four
# paragraphs above enumerate. The separator row is excluded from the COUNT alone and
# the sweep verdict is untouched by that: a separator can never carry the token.
#
# ai_dlc_inflight_table <snapshot> [list]: line 1 is the sweep verdict (0 = an `in-flight`
# row exists, 1 = none), line 2 the data-row count. With a non-empty second argument every
# `in-flight` row follows as `R<TAB><cell 1><TAB>...` (the cells before the status), for a
# caller that names the rows. Without it the output is exactly the two lines.
ai_dlc_inflight_table() {
  awk -v list="${2:-}" '
  /^##[[:space:]]+In-Flight Teammates/ { inb=1; ncols=0; next }
  inb && /^##[[:space:]]/              { inb=0 }
  inb && /\|/ {
    piped = ($0 ~ /^[[:space:]]*\|/)
    row = $0
    sub(/^[[:space:]]*\|/, "", row)
    sub(/\|[[:space:]]*$/, "", row)
    n = split(row, c, "|")
    last = ""
    for (i = n; i >= 1; i--) {
      gsub(/^[ \t]+/, "", c[i]); gsub(/[ \t]+$/, "", c[i])
      if (c[i] != "") { last = c[i]; break }
    }
    if (tolower(last) == "status") { ncols = n; next }
    if (!piped && n != ncols) next
    # LEADING TOKEN, NOT THE WHOLE CELL, and this was an equality test until
    # v0.483.0. check_inflight_status() in validate-artifact-budget.sh has always
    # split the leading token off, because the live rows of the reference consumer
    # carry `in-flight, since <ts>`, `in-flight, retrying Write` and `in-flight
    # (VERIFY pass, ...)`. Against `==` all three compared unequal, so `found`
    # stayed 0 and this guard ALLOWED a handoff with teammates genuinely still
    # running -- it fired only on the bare token. Measured on the four real forms:
    # 1 blocked, 3 allowed. The fixture could not see it because it seeded the bare
    # token, which is the form the reader already accepted.
    #
    # NO APOSTROPHE MAY APPEAR IN THIS COMMENT. It sits inside a single-quoted awk
    # program, so one closes the string and breaks the whole hook -- which is how
    # this comment was first written, and the fixture caught it.
    #
    # The delimiter set is the one the sibling uses: whitespace, comma or semicolon.
    tok = tolower(last)
    sub(/[[:space:],;].*$/, "", tok)
    if (tok == "in-flight") found = 1
    if (list != "" && tok == "in-flight") {
      r = ""
      for (i = 1; i < n; i++) { x = c[i]; gsub(/^[ \t]+/, "", x); gsub(/[ \t]+$/, "", x); r = r "\t" x }
      inf[++ni] = "R" r
    }
    # THE SEPARATOR IS NOT A DATA ROW, and it is excluded from the COUNT alone.
    # `|---|---|` survives every test above -- its last cell is `---`, which is
    # neither `status` nor an in-flight token -- so the sweep verdict never had
    # to exclude it. A count that includes it reads EVERY table carrying a
    # separator as having a row, which acquits exactly the empty table the arm
    # below exists to catch.
    if (row !~ /^[-:|[:space:]]+$/) rows++
  }
  END { print (found ? "0" : "1"); print rows+0; for (i = 1; i <= ni; i++) print inf[i] }' "$1"
}

# THE PREDICATE, and every set in it is DERIVED from a file some other event wrote:
#   open = { Agent|Task tool_use ids in this session TRANSCRIPT }
#        n { spawn-ledger rows with v==1, role!=null, tool_use_id!=null }
#        n { ids with a spawn meta.json under the transcript sibling subagents/ dir
#            whose .toolUseId matches }
#        \ { ids present in subagent-context.jsonl }
# BLOCK iff open is non-empty AND the In-Flight table carries ZERO data rows.
#
# THE KEY IS `tool_use_id` AND THE CHOICE IS NOT RE-ARGUED HERE. the effort join in
# core/scripts/validate-spawn-ledger.sh joins these same two ledgers on the same key,
# and its header carries the measurement that rejected every ordered alternative -- the
# ledger is written in DISPATCH order and the stop record in COMPLETION order, and the
# id join paired 4 of 4 where the ordered join paired 2 of 4. A hook cannot source a
# standalone validator, so this REIMPLEMENTS that join; the two are joined by nothing
# mechanical and the backlog entry records that drift risk by name.
#
# THE TABLE CHECK IS A PRESENCE TEST, NOT AN IDENTITY JOIN, AND THAT IS THE KNOWN
# ACQUITTAL: one unrelated row anywhere in the table acquits the whole turn. The reason
# is COVERAGE, not a missing key. Measured over every tracked revision of every
# `_bmad-output/pipeline-snapshot*` file on the reference consumer -- 647 documents --
# 115 distinct In-Flight data-row first cells exist and 2 of them resolve to a spawn
# meta at all; the other 113 are dispatch NAMES. Both of those 2 chain to a toolUseId
# that NO ledger row carries. So the `agent` column holds a name or an id the ledger
# row does not carry, and an identity join would false-positive on essentially the
# whole historical population while catching nothing extra.
#
# BLIND TO NAMED IN-PROCESS TEAMMATES, AS A FIRST-CLASS LIMIT RATHER THAN AN OVERSIGHT.
# A NAMED dispatch routes to the in-process teammate runner, whose meta sidecar carries
# `teamName` and NO `toolUseId` -- partitioned over the harness meta corpus: 330
# toolUseId-only, 672 teamName-only, 0 carrying both, 0 carrying neither. The ledger
# mirrors it: of the last 96 role-bound rows, 17 carry no `tool_use_id`, all 17 written
# before the ledger began recording the key at all. That scope matters and is stated
# rather than turned into a rate: from the first row carrying a `tool_use_id`, 79 of 79
# role-bound rows carry one. A NAME-keyed join was BUILT and REFUTED -- 115 false blocks
# over 303 rows, prefixes that are ambiguous between dispatches, and
# `subagent-context.jsonl` carrying no name field at all (0 of 4056 rows). So a live
# named teammate at a handoff is invisible to this arm, permanently, and the fixture
# seeds that case as a near-miss that must ALLOW.
#
# A CLEAN RETURN DOES NOT GUARANTEE A STOP RECORD, WHICH IS WHY THE RELEASE IS THE ROW
# AND NOT A TaskStop. The one true positive returned normally -- its tool_result carries
# no error -- and no `subagent-context.jsonl` row was ever written for it. Partitioned
# over the 79 era dispatches: 63 normal-with-record, 1 completed-with-no-record, 2
# denied by Rule 29 before the agent existed, and the rest outside the replayed
# sessions. TaskStop cannot clear a state whose record was never written, so the block
# message in ai-dlc-continue.sh tells the lead to WRITE the In-Flight row that steps/handoff.md step 1
# already requires. That row, not a tool call, is what the successor session reads.
#
# FAIL-OPEN ON EVERY ABSENCE: no jq, an unreadable transcript, no sibling subagents
# directory, no spawn ledger. Same posture as the sweep arm above and for the same
# reason -- a handoff must never be wedged by bookkeeping, and every one of these
# absences is a legitimate state (a consumer with no dispatch guard installed, a
# session whose transcript the harness has rotated, a fresh pipeline). An arm that
# convicts on a missing input converts an install gap into a blocked handoff.
#
# COST: the whole predicate measures 78ms on a 4.4MB session and the transcript scan
# alone 130ms on the consumer largest, a 22MB one. The transcript is read WHOLE and
# unconditionally. A `tail -n 200` prefilter of the shape Check 0b uses does NOT
# transfer: dispatches are spread through a session rather than clustered at its end,
# and across every session in the measured population the tail sees 1 dispatch of 80.
# The meta directory is read with ONE `jq -rs` over the glob (19ms) rather than a
# per-file loop (63ms).
#
# Removal condition: retire when the In-Flight row is written by a mechanism rather
# than by the lead, at which point the absence this arm detects is unconstructible.
#
# ai_dlc_live_dispatches <transcript> <state dir>: sets OPEN_IDS (one tool_use id per line) and
# OPEN_N (their count) in the caller. Every absence above leaves OPEN_IDS empty and OPEN_N 0.
ai_dlc_live_dispatches() {
  local _if_meta _if_ledger _if_ctx _if_disp _if_metaout _if_metaids _if_par _if_l _if_ledout
  local _if_led _if_mem _if_stop _if_t _if_cand
  OPEN_IDS=""
  OPEN_N=0
  if command -v jq >/dev/null 2>&1 && [ -n "${1:-}" ] && [ -f "$1" ]; then
    _if_meta="${1%.jsonl}/subagents"
    _if_ledger="${2:-}/spawn-ledger.jsonl"
    _if_ctx="${2:-}/subagent-context.jsonl"
    if [ -d "$_if_meta" ] && [ -r "$_if_ledger" ]; then
      _if_disp="$(jq -r 'select(.message.content | type == "array")
          | .message.content[]
          | select(type == "object" and .type == "tool_use"
                   and (.name == "Agent" or .name == "Task"))
          | .id' "$1" 2>/dev/null | sort -u)" || _if_disp=""
      # ONE LEVEL OF NESTED DISPATCH. A round-dispatcher subagent spawns the round's
      # members, so a member's tool_use id lives in the DISPATCHER's transcript and never
      # in the lead's: without this block a handoff taken mid-round reads 0 open teammates
      # while the members run. The dispatcher is an agent whose meta `toolUseId` is in the
      # lead's dispatched set; its members are the role-bound ledger rows whose
      # `parent_agent_id` is that agent's id (file name `agent-<id>.meta.json`). ONE LEVEL
      # ONLY, never recursive. Both extra reads ride the existing passes, tagged `P ` (a
      # dispatcher id) and `M ` (a member id), and are split with shell builtins, so a
      # session with no nested dispatch costs no process beyond the two it always paid.
      # ONE PASS OVER THE META GLOB (`-n` + `inputs` so `input_filename` names each file;
      # an empty glob is harmless: the missing path errors to /dev/null and the result is
      # empty, the same answer the fail-open path gives).
      _if_metaout="$(jq -rn --arg d "$_if_disp" '($d | split("\n")) as $D
          | inputs | select(type == "object") | select((.toolUseId // "") != "")
          | .toolUseId,
            (select(.toolUseId as $t | any($D[]; . == $t))
             | "P " + (input_filename | split("/") | last | sub("^agent-"; "") | sub("\\.meta\\.json$"; "")))' \
          "$_if_meta"/agent-*.meta.json 2>/dev/null </dev/null | sort -u)" || _if_metaout=""
      _if_metaids=""; _if_par=""
      while IFS= read -r _if_l; do
        case "$_if_l" in
          "P "*) _if_par="${_if_par}${_if_l#P }"$'\n' ;;
          ?*) _if_metaids="${_if_metaids}${_if_l}"$'\n' ;;
        esac
      done <<< "$_if_metaout"
      _if_metaids="${_if_metaids%$'\n'}"
      _if_ledout="$(jq -r --arg p "$_if_par" '($p | split("\n")) as $P
          | select(type == "object" and .v == 1 and .role != null and .tool_use_id != null)
          | .tool_use_id,
            (select((.parent_agent_id // "") != "" and (.parent_agent_id as $x | any($P[]; . == $x)))
             | "M " + .tool_use_id)' "$_if_ledger" 2>/dev/null | sort -u)" || _if_ledout=""
      _if_led=""; _if_mem=""
      while IFS= read -r _if_l; do
        case "$_if_l" in
          "M "*) _if_mem="${_if_mem}${_if_l#M }"$'\n' ;;
          ?*) _if_led="${_if_led}${_if_l}"$'\n' ;;
        esac
      done <<< "$_if_ledout"
      _if_led="${_if_led%$'\n'}"
      # The member ids join the dispatched set only when there are any (sort is the one
      # extra process, paid only by a session that nested a dispatch).
      if [ -n "$_if_mem" ]; then
        _if_disp="$(printf '%s\n%s' "$_if_disp" "$_if_mem" | sort -u)" || _if_disp=""
      fi
      _if_stop="$(jq -r 'select(type == "object" and .tool_use_id != null)
          | .tool_use_id' "$_if_ctx" 2>/dev/null | sort -u)" || _if_stop=""
      # THE SET ALGEBRA IS THREE NAMED STEPS AND NOT ONE CHAINED PIPELINE. Each step
      # is separately wrong in a way that reads as working -- dropping the stop-record
      # difference blocks a teammate that returned, dropping the meta narrowing blocks a
      # dispatch that never spawned -- and a fixture cannot anchor a mutation on a
      # sub-expression of a single line without editing its neighbours too.
      #
      # BOTH OPERANDS ARE STAGED TO FILES, AND A FAILED STAGE FAILS OPEN. These read
      # `comm <(…) <(…)`, which discards each producer's status: a failed stop-record side
      # read as "no teammate returned", so every open dispatch stayed open and the arm
      # BLOCKED -- a failure converted into a wedge, the direction this arm's header refuses.
      # Each helper now returns 1 when it could not stage or compare, and every caller
      # already maps a failed call to the empty set, which is OPEN_N=0: allow. One directory
      # per hook run, made only on this path and removed as soon as the set algebra is done.
      _if_t="$(mktemp -d "${TMPDIR:-/tmp}/ai-dlc-continue-inflight.XXXXXX" 2>/dev/null)" || _if_t=""
      _if_setop() { # _if_setop <comm-flag> <a> <b>
        [ -n "$_if_t" ] || return 1
        printf '%s\n' "$2" > "$_if_t/a" || return 1
        printf '%s\n' "$3" > "$_if_t/b" || return 1
        comm "$1" "$_if_t/a" "$_if_t/b" || return 1
      }
      _if_isect() { _if_setop -12 "$1" "$2"; }
      _if_minus() { _if_setop -23 "$1" "$2"; }
      _if_cand="$(_if_isect "$_if_disp" "$_if_led")" || _if_cand=""
      _if_cand="$(_if_isect "$_if_cand" "$_if_metaids")" || _if_cand=""
      OPEN_IDS="$(_if_minus "$_if_cand" "$_if_stop" | sed '/^$/d')" || OPEN_IDS=""
      [ -z "$_if_t" ] || rm -rf "$_if_t"
      OPEN_N="$(printf '%s\n' "$OPEN_IDS" | sed '/^$/d' | wc -l | tr -d ' ')"
      case "${OPEN_N:-}" in ''|*[!0-9]*) OPEN_N=0 ;; esac
    fi
  fi
}
