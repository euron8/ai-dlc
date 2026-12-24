# audit_layer_debt.py — the OPEN obligations the layer adjudications left behind.
#
# THE DEFECT THIS EXISTS TO END. `layer-adjudication-register.jsonl` records one of three
# verdicts per entry — `still-additive`, `contradicts-core`, `retire` — and none of them can
# say "keep it, AND something is owed". So an adjudicator who reaches `still-additive` only
# because somebody intends to fix something writes the obligation into the free-text `reason`
# and it stops existing the moment the row scrolls.
#
# Measured on the reference consumer at the pull this shipped for: 46 rows, verdict
# distribution 45 `still-additive` / 1 `contradicts-core` / 0 `retire`. Owed work appears in
# prose on 4 rows across 3 entries — reachable only by grepping reason fields for words like
# "deferred" and "follow-up". One says it in as many words: *"Nothing but this reason field is
# tracking that debt."* A debt nothing can enumerate is a debt nobody can act on, and a
# register that only ever says "keep it" is a ratchet wearing a verdict.
#
# FALSE-POSITIVE SET OF THE PROSE ARM, MEASURED BY READING EVERY MATCH: of the 4 flagged, 3
# are genuine obligations and 1 is prose describing CORE's behaviour ("gate-log rotation runs
# as a post-retro-merge follow-up commit") rather than work this entry owes. A 5th match was
# `debt` inside the filename `test-check18-debt-audit` and is excluded by the identifier rule
# below. 1-in-4 is accepted deliberately: this REPORTS, so a false positive costs a glance
# while a missed obligation costs the thing this file exists to prevent. Bias to recall.
#
# TWO ARMS, and the second is why this is useful on the day it ships rather than only for
# rows written after it:
#
#   OPEN     `owed` objects declared by some row and closed by none. Structured, exact.
#   UNDECLARED
#            rows whose `reason` PROSE reads like owed work while the row declares no `owed`
#            object. That is the migration backlog — the five above — and it is the only way
#            they ever become visible. Reported separately and never counted as OPEN, because
#            a prose match is a suspicion and an `owed` object is a commitment.
#
# REPORT-ONLY, exit 0 on findings. A debt is a normal state of a living consumer; gating a
# pull on having none would block every pull and get the reader switched off. What this owes
# the operator is a list they can act on, not a veto.
#
# `audit-layer-debt.sh` is the program; it calls main() here. The functions above main() are pure:
# rows in, report out, with the clock passed in as `now`. Only main() touches the filesystem, the
# clock, the environment or an output stream.
#
# Usage: audit-layer-debt.sh [--register <file>] [--json]
# Exit:  0 report produced (with or without findings) · 2 register unreadable / usage

import calendar
import json
import os
import re
import sys
import time

from ai_dlc import root

USAGE = "usage: audit-layer-debt.sh [--register <file>] [--json]"
DEFAULT_REGISTER = "_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"


def parse_register(lines):
    """(rows, malformed) from the register's lines, as iterating an open text file yields them.

    The caller supplies the lines so that a line ends at a newline and nowhere else:
    str.splitlines() would also split a row on a U+2028 inside its prose.
    """
    rows, malformed = [], 0
    for line in lines:
        line = line.strip()
        if not line:
            continue
        # A row that will not parse is not a row with no debt. Counted and reported, never dropped.
        try:
            rows.append(json.loads(line))
        except Exception:
            malformed += 1
    return rows, malformed


# A FUTURE INSTANT IS COUNTED AND NAMED, NEVER REFUSED (BL-751). The withdrawal arm below keys on
# (entry, recorded_utc), so a stamp later than the moment it was written is a valid key that every
# later correct record on the same entry sorts BEFORE: an append-only correction can then never
# withdraw it. Measured on the reference consumer during one pull: 9 of 20 new rows carried a
# hand-typed instant about 16 minutes ahead of `date -u`. A row is FUTURE when its `recorded_utc`
# parses in the schema form and lies more than SKEW seconds past this run; the allowance absorbs a
# clock read a little before the row was appended. An unparseable instant is not FUTURE, since
# this arm cannot place it. Report-only like the rest of this file, so it stays exit 0.
SKEW = 300


def future_rows(rows, now):
    """[(entry, recorded_utc)] for each row stamped more than SKEW seconds after `now`."""
    future = []
    for r in rows:
        u = r.get("recorded_utc")
        if not isinstance(u, str):
            continue
        try:
            t = calendar.timegm(time.strptime(u, "%Y-%m-%dT%H:%M:%SZ"))
        except Exception:
            continue
        if t > now + SKEW:
            future.append((r.get("entry", "") or "", u))
    return future


# ONE PREDICATE, ONE READER. `closes_owed` is now read by two arms — the debt join below and
# the migration arm at the foot — and a restated coercion is how those two come to disagree
# about whether a row discharges anything. A row that closes a debt for the join and does not
# for the migration arm is the worst of both: the debt goes closed AND the row is filed as
# undeclared. Single-sourced here so the two arms cannot drift apart.
#
# MISTYPED IS STILL A CLOSE. A bare-string `closes_owed` is a schema violation and is counted
# as one, but the row plainly MEANS to discharge, and the join already honours it — so the
# migration arm must honour it too or the two readers answer differently on the same row.
def closes_ids(r):
    """(ids, mistyped) — the ids this row discharges, coerced exactly as the join coerces."""
    co = r.get("closes_owed")
    if isinstance(co, str):
        return [co], 1
    if co is None:
        return [], 0
    if not isinstance(co, list):
        return [], 1
    return co, 0


def join_debts(rows):
    """(declared, closed, mistyped) — owed objects by id, the ids discharged, the coerced rows."""
    declared, closed, mistyped = {}, set(), 0
    for r in rows:
        o = r.get("owed")
        if isinstance(o, dict) and o.get("id"):
            declared.setdefault(o["id"], {
                "id": o["id"], "what": o.get("what", ""), "closes_when": o.get("closes_when", ""),
                "entry": r.get("entry", ""), "opened": r.get("recorded_utc", ""),
            })
        # THE TWO HALVES OF THE CONTRACT ARE READ WITH THE SAME RIGOUR, and until this they were
        # not: `owed` above is isinstance-guarded, this was a bare `or []`. The schema says
        # `closes_owed` is an array, but a row carrying it as a bare STRING is still valid JSON and
        # still parses — and `for cid in "OWED-X"` iterates CHARACTERS. `closed` fills with single
        # letters, none of which can match an id (the schema's own `^OWED-` pattern guarantees it),
        # so the close silently no-ops and the debt is reported OPEN on every run thereafter.
        #
        # THE FAILURE DIRECTION IS WHY THIS IS WORTH A FIX RATHER THAN A CONVENTION. It can only
        # produce a false OPEN, never a false close — so nothing is wrongly discharged, and the
        # operator who honestly RECORDS the discharge is punished exactly as much as the one who
        # forgot. Measured on the reference consumer's register, where one such row had been
        # reporting its debt open on every pull since the day it was closed, and filed as
        # PC-S302-AUDIT-LAYER-DEBT-SILENTLY-IGNORES-A-STRING-CLOSES-OWED.
        #
        # COERCED AND COUNTED, NOT SILENTLY REPAIRED. A quiet fix here would make the register's
        # schema unenforceable by making its violation harmless, which is the same defect one level
        # up; the count is surfaced beside `malformed` so the row still gets corrected.
        co, bad = closes_ids(r)
        mistyped += bad
        for cid in co:
            closed.add(cid)
    return declared, closed, mistyped


def open_debts(declared, closed):
    """The declared debts no row closes, oldest first."""
    open_items = [v for k, v in declared.items() if k not in closed]
    open_items.sort(key=lambda d: (d["opened"], d["id"]))
    return open_items


# A `contradicts-core` verdict is the ONE judgement in this system that no detector can
# re-derive. SKILL.md says so where the verdict is defined: `layer-drift.sh` emits
# EXTENSION-RESTATES-CORE when an extension COPIES core, but an extension asserting the
# OPPOSITE of core in its own words restates nothing and matches nothing, and core forbids
# building a textual contradiction detector instead. So the register row IS the finding.
#
# AND THE ROW EXPIRES. The adjudication key is (clause, entry, subject_digest), and the
# digest covers the entry and the core file it hooks — deliberately, because a verdict is "a
# record of a reading, not an exemption for a path". That is right for `still-additive`,
# where the reading is the whole claim. It is wrong for `contradicts-core`, where the reading
# expires and the CONFLICT does not: the moment either file moves, the ruling is keyed to a
# digest nothing will ever look up again. It is not overwritten, it becomes unaddressable,
# and no later row contradicts it because later rows carry different digests.
#
# Measured on the reference consumer: a contradicts-core ruling recorded 2026-08-05 sat
# unactioned for nine days while ten later rows on the same entry recorded `still-additive`
# against their own subjects, none of them wrong and none of them about it. Filed as
# PC-S330-A-CONTRADICTS-CORE-VERDICT-EXPIRES-LIKE-A-READING-AND-STOPS-BEING-SURFACED.
#
# `owed` IS THE ONLY DIGEST-INDEPENDENT HANDLE IN THE SYSTEM — the debt join above is
# (owed.id -> closes_owed) and never touches subject_digest — so an obligation declared here
# survives every future move of the entry. That is what this arm asks for.
#
# SCOPED TO THE ENTRY, NOT THE ROW, AND THAT IS A SATISFIABILITY PROPERTY RATHER THAN A
# NOISE ONE. This register is append-only: a historical row can never acquire an `owed`, so
# "this row declares no owed" is unsatisfiable by construction the instant the row is
# written, and would name the same rows on every run forever with no act available to clear
# them. The entry is the satisfiable unit, because a LATER row can still speak for it — which
# is how both real debts on the reference consumer were in fact declared.
#
# FALSE-POSITIVE SET, MEASURED ON THE ONLY REGISTER THAT EXISTS, BOTH WAYS: 1 of 7
# contradicts-core entries at the revision before the operator declared the debt, 0 of 7
# after. One known FP PATH remains and is why this reports rather than blocks: an operator
# who records the conflict and FIXES the file immediately owes nothing, declares nothing, and
# the append-only row stands forever. Blocking would wedge them for having acted fast.
def owed_entry_keys(rows):
    """{(clause, entry)} of the rows that declare an `owed` with an id."""
    return {(r.get("clause"), r.get("entry")) for r in rows
            if isinstance(r.get("owed"), dict) and r.get("owed", {}).get("id")}


def unowned_contradictions(rows, owed_entries):
    """Sorted (clause, entry) of the contradicts-core rulings with no declared debt."""
    return sorted({(r.get("clause") or "", r.get("entry") or "") for r in rows
                   if r.get("verdict") == "contradicts-core"} - owed_entries)


# THE MIGRATION ARM. Prose that reads like an obligation, on a row declaring none. A
# suspicion, not a commitment, so it is reported apart and never folded into the count.
# A cue EMBEDDED IN A LONGER IDENTIFIER is not prose about an obligation: `debt` inside
# `test-check18-debt-audit` is a filename, and it was 1 of the 2 false positives measured
# on the reference register. Require the cue to stand alone, not to sit between hyphens.
PROSE = re.compile(r"(?<![\w-])(?<!cue ')(?<!cues: ')(owed|still owed|deferred(?!\s+scope(?![\w-]))|remediation(?!\s+(?:protocol|edits?|guard|routing)(?![\w-]))|follow-?up|debt|TODO)(?![\w-])", re.I)
#
# A SIXTH FALSE-POSITIVE CLASS, AND IT IS LEXICAL LIKE THE FIRST: THE CUE IS PART OF A NAME. The
# construct is a MECHANISM NAME — `remediation protocol`, `remediation EDIT`, `remediation guard`,
# `remediation routing` — which is core's own vocabulary for a piece of machinery, not a statement
# that remediation is owed. An adjudicator comparing a consumer entry against core has to name
# that machinery to say the entry does not touch it, and the arm charged them for naming it. The
# same class carries a SELF-MENTION: a row quoting this tool's own output, `on cue 'deferred'`, is
# describing the report, not incurring a debt — the case the third class below records the tool
# scoring as an instance of its own subject.
#
# EVERY SUCH RULE LIVES INSIDE `PROSE`, AS A LOOKAROUND, AND NOT IN THE `hits` COMPREHENSION BELOW.
#
# MEASURED ON THE REFERENCE REGISTER, 568 rows: UNDECLARED 6 before, 0 after. Five of the six
# were flagged on `remediation` alone and all five are mechanism names; the sixth is the
# self-mention, flagged on `deferred`. `remediation` occurs 15 times on 13 rows. Twelve of those
# are mechanism names, and 11 of them are followed by a member of the closed noun set; the twelfth
# is `Remediation Rule 12`, whose noun is `Rule`. Two are the genuine debts, `OWED REMEDIATION,
# deferred by operator decision` and `OWED REMEDIATION, still outstanding`, and they STAY cues
# because a comma follows, not a mechanism noun. The fifteenth is `remediation writes`, a verb,
# and stays a cue. The self-mention form occurs exactly once on the register.
#
# THE NARROWING STORY, because the next author will want to widen it back.
#
# A CLOSED NOUN SET, NOT DROPPING `remediation`. Dropping the word loses real obligations spelled
# with it and no other cue — "Remediation of the anchor is still pending" is one, and this regex
# still reports it. The set is exactly the four nouns seen following the word on the register
# (`protocol`, `edit`/`edits`, `guard`, `routing`), and each must end at the same `(?![\w-])`
# boundary as the cue itself, so `remediation guardrail` or `remediation edit-queue` stays a cue.
# `rule`/`rules` is NOT in the set: its one occurrence sits on a row no arm flags, so admitting it
# would move nothing today, which is the vacuous widening `mechanism-design.md` refuses.
#
# THE EXACT `cue '` / `cues: '` PREFIX, NOT ANY QUOTED CUE. A quote alone does not make a mention:
# "The split is 'deferred' to a later pull" is an adjudicator stating a real obligation with
# emphasis, and it stays flagged. Only the tool's own reporting vocabulary marks the word as a
# quotation of this report. On the register a bare quoted cue occurs once, and that once is the
# self-mention, so the wider form would acquit nothing more today and would lose the constructible
# obligation above.
#
# FALSE-ACQUITTAL SET, ENUMERATED. On the register it is EMPTY: all 12 occurrences the new
# lookarounds deny, read in full, are 11 mechanism names and 1 self-mention. One false acquittal is
# constructible — "The remediation edit to this entry has not been applied yet" is an obligation
# spelled with a mechanism noun, and it is acquitted. That is the accepted cost: that sentence
# names an edit that is pending, and the register's adjudicators spell that case with `owed` or
# `deferred`, which this change does not touch.
#
# A SEVENTH FALSE-POSITIVE CLASS, LEXICAL AGAIN: `deferred scope` IS A NAME FOR A THING CORE FILES,
# NOT A STATEMENT THAT ANYTHING IS DEFERRED. The `deferred` alternative carries its own negative
# lookahead, so `deferred` followed by exactly the word `scope` is not a cue. The
# phrase is the ADJUDICATOR'S paraphrase of route.md Step 6, which core itself spells "deferred
# part": `deferred scope` occurs 0 times under core/skills/ai-dlc, against a control of 6 for
# `scope_deferred_items` in the same tree. The identifier form was already clean before this rule,
# because `_` is `\w` and the cue's own lookbehind refuses it; this rule does not re-implement that.
#
# MEASURED ON THE REFERENCE REGISTER at graph c00f387f, 683 rows: UNDECLARED 1 before, 0 after. The
# one mover is route-domain.md, LC-E4, recorded 2026-09-29T00:05:07Z, whose reason reads `route
# Step 6 now files deferred scope as CO- items and records scope_deferred_items`. On the live
# register at graph b6b68b3c, 689 rows, it is 0 before and 0 after, because that row was since
# retracted by a `withdraws` row (graph 522e8681) and the withdrawal skip already drops it.
#
# THE NARROWING STORY, beside the remediation one and for the same reason. The noun is exactly
# `scope`, ending at the same `(?![\w-])` boundary as the mechanism-noun set, so `deferred scopes`
# and `deferred scoped-work` stay cues. Widenings REFUSED, each measured at 0 cells moved on the
# register above, which is the vacuous widening `mechanism-design.md` refuses: `scopes`; `deferred
# part`; `deferred seams` (0-based row 680, entry-gated); `deferred to <script> constants` (0-based
# row 441, entry-gated). `scopes` and `deferred part` occur on no row at all. "Entry-gated" means an
# `owed` declared on the same entry already acquits the row, so admitting the phrase moves nothing.
#
# FALSE-ACQUITTAL SET, ENUMERATED. On the register it is EMPTY: the one acquitted occurrence is the
# mover above. One false acquittal is constructible — "the rest is deferred scope for S316" is an
# obligation spelled with the name, and it is acquitted. That is the accepted cost: the register's
# adjudicators spell a real deferral `deferred to …`, `still deferred` or `deferred by …`, and every
# one of those stays a cue, as does `scope is deferred` and `the split is deferred to a later pull`.
#
# A THIRD FALSE-POSITIVE CLASS, AND IT IS THE ONE THAT PUNISHES THE CORRECT ANSWER. The two
# above are lexical (a cue inside an identifier) and structural (a discharge row). This one is
# GRAMMATICAL: the cue sits inside a clause that DENIES an obligation. `no owed is declared
# because the fixture is consumer-side test coverage`, `No owed: nothing is left outstanding on
# this entry`, `no re-grain is owed`, `GAP CLOSED IN THIS COMMIT rather than deferred`. Every one
# of those is an adjudicator stating, explicitly and correctly, that this row owes nothing — and
# the arm charged them for writing it down.
#
# IT IS SELF-DEFEATING, WHICH IS WHY IT IS WORTH A FIX RATHER THAN A GLANCE. The remedy this
# report prints is "re-record each with an `owed` object". An adjudicator who instead does the
# right thing — says in the reason that no obligation exists — trips the cue by saying so, and
# the register is APPEND-ONLY, so that row can never be cleared by any act. One row on the
# reference register records `audit-layer-debt.sh lists this entry under UNDECLARED on cue
# 'deferred'` and is itself flagged for that sentence: the tool scores its own output as an
# instance of its own subject.
#
# MEASURED ON THE ONLY REGISTER THAT EXISTS — 318 rows, 29 flagged before, 18 after. All 11
# acquitted rows were read in full: 9 deny an obligation in as many words (`no owed`/`No owed:`/
# `no new owed`/`no re-grain is owed`), 2 draw an explicit contrast (`rather than deferred`,
# `rather than declared as consumer debt`). The false-acquittal set is EMPTY and enumerated.
#
# **AND THE FALSE-ACQUITTAL CLAIM ABOVE WAS OVERSTATED. TWO ADVERSARIAL HANDS CONVERGED ON THE
# SAME ROW INDEPENDENTLY.** Eight of the ten acquittals are unarguable denials. **Two are not:
# they rest on a ROUTING claim rather than on an absence** — `no owed is declared because the
# fixture is consumer-side test coverage rather than a layer obligation`, and `routed as
# push-candidate material rather than declared as consumer debt`. Both CONCEDE that work exists
# and assert it is tracked somewhere this arm never reads; the second names no id at all, so the
# claim cannot be checked. `no` and `rather than` cannot separate *there is no obligation* from
# *there is one and I filed it elsewhere*. The honest figure is **8 unarguable, 2 taken on the
# adjudicator's word**, not a measured zero.
#
# **AND THE MEASUREMENT WAS TAKEN AT THE WRONG GRAIN, WHICH IS THE REUSABLE PART.** The mechanism
# runs per OCCURRENCE; the false-acquittal set was read per ROW. A misfiring discount is therefore
# invisible unless it happens to deny a row's LAST surviving cue. Measured at occurrence grain —
# 41 cue occurrences on candidate rows, 13 denied, 11 by `no`, 2 by `rather than`, 0 by
# `instead of` — one denial is a genuine misfire: `a prose obligation in an earlier verdict's
# reason with no owed object` DESCRIBES an undeclared obligation, and the `owed` cue in it is
# denied by that `no`. That row is still reported, but only because a second cue survives. **Score
# a per-occurrence rule at occurrence grain; a row-grain null hides every misfire that was
# outvoted.**
#
# **`instead of` FIRES ON 0 OF THOSE 41.** It is a vacuous set member on the only corpus that
# exists. It is kept rather than deleted because dropping it would accept `rather than` and refuse
# its commonest synonym, and it is given a SUBJECT in the fixture instead — which is what
# `mechanism-design.md` asks for in place of deleting a guard that has not yet fired.
#
# PER OCCURRENCE, NEVER PER ROW, and that is what keeps recall. A row is still reported when ANY
# cue survives, so a reason that denies one obligation and states another is still caught. The
# two genuine debts on the reference register — both opening `OWED REMEDIATION, deferred by
# operator decision` and both saying `Nothing but this reason field is tracking that debt` —
# survive this narrowing, asserted as an arm rather than assumed.
#
# THE THREE WORDS THAT READ LIKE NEGATORS AND ARE NOT IN THE SET, each with what it actually
# costs. An earlier revision of this comment justified the first one from the wrong evidence, and
# the correction is the useful part.
#
# `nothing`. It is the word the strongest TRUE positive uses — *"Nothing but this reason field is
# tracking that debt."* — so admitting it silences that SENTENCE. What it does NOT do is silence
# the two rows carrying it: measured, admitting `nothing` acquits **0 of 29**, because both of
# those rows survive on an `OWED REMEDIATION, deferred by operator decision` cue five hundred
# characters earlier. **So the exclusion is free on this corpus and the sentence is not what
# protects those rows.** It stays because a row whose ONLY cue is that sentence is constructible
# and IS lost when `nothing` is admitted — `core/fixtures/layer-debt-due-and-discharge` seeds
# exactly that row. Load-bearing for a reachable case, zero-cost on the
# real one; both halves measured rather than either assumed.
#
# `never`. Vacuous on this corpus — admitting it acquits 0 of 29 and moves no row. A widening
# that changes nothing today is the loaded gun `mechanism-design.md` describes, so it stays out.
#
# `not`. Admitting it acquits exactly ONE further row, and that acquittal is ACCIDENTAL: the
# `not` governs a parenthetical about who dispatches a repair seat, several clauses from the
# `remediation` cue it would silence. The row is a false positive either way, so admitting `not`
# would reach the right verdict for the wrong reason — and a rule that is right by accident on
# the one case available is a rule nobody can predict on the next one.
#
# THE FILED REMEDY WAS REFUTED BY BUILDING IT, and the refutation is the reusable part.
# `PC-S340-UNDECLARED-CUE-CANNOT-TELL-A-REFERENCE-FROM-A-DECLARATION` asked to skip a row whose
# cue occurrences all sit inside a resolvable `OWED-<id>` token. That removes 0 of 29, because a
# cue occurrence INSIDE such a token is unconstructible: the `(?![\w-])` lookahead above already
# refuses it. Control: `OWED-DEBT` and `OWED-DEFERRED-X` — ids built entirely out of cue words —
# yield zero cue matches, while `debt deferred` standing alone yields two. The surviving half of
# that filing — a STANDALONE cue beside a citation — is the fifth class below, and it is keyed on
# the row rather than on the token for exactly the reason stated here. The citation shape is
# real, but the cue is always a SEPARATE word elsewhere in the reason, so the filing named a
# mechanism that cannot fire.
NEGATED = re.compile(r"\bno\b|\brather than\b|\binstead of\b", re.I)
# A clause ends at `.`, `;`, `:` — AND AT A COMMA. Bounding on those and searching only the text
# BEFORE the cue is what stops a negator in a neighbouring clause from acquitting an obligation
# further along, which is the failure a whole-reason search has.
#
# THE COMMA IS IN THIS SET BECAUSE LEAVING IT OUT WAS A CONSTRUCTIBLE FALSE ACQUITTAL, and false
# acquittal is the dangerous direction for a recall-biased arm. Adjudicators on the reference
# register write long comma-spliced reasons as a matter of course, so a negator opening such a
# sentence reached a cue much later in it. Measured on the shipping script, one register, two
# rows: `There is no restatement of core clause here, but the narrowing this row proposes is
# still deferred to a later pull.` was SILENCED, while the same obligation with the opening
# clause removed was reported — a genuine debt lost to a `no` governing something else.
#
# ITS COST IS EXACTLY ONE ROW AND IT WAS MEASURED BEFORE THE CHANGE, not asserted: on the
# reference register the comma bound takes the arm from 18 back to 19, and the single row that
# returns is a false positive of the `debt` cue rather than an obligation. A glance is the price
# of not losing a debt, which is the trade this file's header already declares.
CLAUSE_END = re.compile(r"[.;:,]")


def cue_denied(reason, m):
    """True when the cue's own clause denies an obligation before reaching the cue."""
    start = 0
    for b in CLAUSE_END.finditer(reason, 0, m.start()):
        start = b.end()
    return bool(NEGATED.search(reason, start, m.start()))


# A SEPARATE VOCABULARY FROM `NEGATED`, ON A DIFFERENT SUBJECT, AND THE SEPARATION IS WHAT
# ADMITS `not`. `NEGATED` filters a CUE — the question it answers is whether this row's prose
# asserts an obligation — and the exclusion of `not` recorded above is a measurement of that
# filter on the live corpus: admitting it there acquits exactly one further row, accidentally,
# on a `not` several clauses from the cue it would silence. This function answers a different
# question about a different token: whether the sentence carrying a declared-id MENTION denies
# that the mention is a handle. The idiom that motivates it is spelled with `not` — *"This is
# not tracked under OWED-<id> and a narrowing is still owed."* — so the two sets are measured
# separately and stay separate. Widening `NEGATED` instead would leak `not` into the cue
# filter, which is the one move this split exists to refuse.
#
# THE BOUND IS THE SENTENCE, NOT `CLAUSE_END`'S COMMA, AND THE COMMA FORM CANNOT REACH THE
# SUBJECT. The second idiom is *"Separately and not part of this verdict, OWED-<id>"*: the
# comma sits BETWEEN the negator and the mention, so a comma-bounded search starts after the
# `not` and finds nothing. A cue and a citation are denied at different grains — an adjudicator
# writing a comma-spliced sentence still means the whole sentence to govern the id it names —
# so this bound is `.;:` and the cue bound stays `[.;:,]`.
#
# `never` STAYS OUT for the reason it stays out of `NEGATED`: no seed in the corpus, and the
# search runs only BEFORE the mention, where the idiom does not put it.
#
# PER OCCURRENCE WITH `any`, BECAUSE ONE CLEAN MENTION IS A HANDLE. A row that denies one
# mention and cites the same id cleanly in the next clause has named a declaring row a reader
# can find, so the acquittal survives — `any(not citation_denied(...))` is the rule, and
# `all(...)` is not the same thing turned around: over an EMPTY generator `all()` is True, so
# an `all` form would acquit every row that mentions no declared id at all and silence the arm
# entirely.
#
# MEASURED ON THE REFERENCE REGISTER, 478 rows, 36 declared ids, 193 candidate rows reaching
# this acquittal: 1 row is acquitted by `CITED` before this change and the SAME 1 after
# (`checks/gate-validation-push-914.md`, whose mention carries no negator in its sentence), and
# UNDECLARED reads 6 before and 6 after, the same six entries. The false-positive set of the new
# vocabulary on that corpus is ZERO — no candidate row's mention is sentence-preceded by a
# member — so its cost there is nothing and its subject is the constructible row the fixture
# seeds. Both figures are the unchanged-behaviour control for this change.
CITATION_NEGATED = re.compile(r"\bno\b|\bnot\b|\brather than\b|\binstead of\b", re.I)
SENTENCE_END = re.compile(r"[.;:]")


def citation_denied(reason, m):
    """True when the declared-id mention's own sentence denies the handle before reaching it."""
    start = 0
    for b in SENTENCE_END.finditer(reason, 0, m.start()):
        start = b.end()
    return bool(CITATION_NEGATED.search(reason, start, m.start()))


# A SECOND FALSE-POSITIVE CLASS, AND IT IS STRUCTURAL WHERE THE ONE ABOVE IS LEXICAL. The
# cue narrowing cannot reach it: the prose on a DISCHARGE row is genuinely about a debt, and
# the row genuinely declares no new one. The correct way to close a debt is to carry
# `closes_owed` and to say so in `reason` — and every discharge row on the reference register
# opens its reason `Debt discharged.`, which trips the `debt` cue. So the arm charged the
# operator for doing the right thing, and its noise GREW BY ONE EVERY TIME A DEBT WAS
# CORRECTLY CLOSED: the consumer discharged six and watched the count rise by exactly six.
# Measured on the reference register at the time of this change: 33 flagged, 9 of them
# carrying `closes_owed`, i.e. 27% noise against a genuine remainder of 24.
#
# THE EXEMPTION DOES NOT COVER THIS ARM'S OWN SUBJECT, and that is asserted rather than
# assumed. Its subject is an obligation nobody declared. A discharge row that ALSO incurs a
# NEW obligation is still reachable: the schema permits `owed` and `closes_owed` on one row,
# so such a row declares the new debt explicitly and lands in the register proper. Requiring
# that explicit `owed` keeps the case in scope instead of exempting it — which is why the
# skip below reads `closes_ids`, not "mentions a debt".
#
# A FOURTH CLASS, AND IT IS THE SATISFIABILITY ONE THE contradicts-core ARM ABOVE ALREADY
# SOLVED. Everything above scopes this arm to the ROW, and the reasoning printed over
# `owed_entries` applies here word for word: the register is APPEND-ONLY, so "this row
# declares no owed" is unsatisfiable by construction the instant the row is written. None of
# the three row-local clearances is reachable by a historical row — it cannot grow an `owed`,
# it cannot grow a `closes_owed`, and its `reason` is frozen — so the arm names the same rows
# on every run forever with no act available to clear them. The ENTRY is the satisfiable unit
# here for exactly the reason it is there: a LATER row can still speak for it, and declaring
# the debt on a later row is how every real obligation in the reference register was in fact
# declared. The remedy this report prints is "re-record each with an `owed` object", and a
# row-scoped arm cannot see that remedy being performed.
#
# MEASURED ON THE REFERENCE CONSUMER'S REGISTER, 451 rows: the arm reported 32 rows, of which
# 25 sit on an entry that already declares an `owed` elsewhere — the migration this report asks
# for was performed and the rows were still named. The remaining 7 survive, on 6 entries that
# declare nothing anywhere. So the acquittal is 25 rows across 12 entries, and its
# false-acquittal exposure is the same one the contradicts-core arm carries and states: an
# entry that declares one obligation and leaves a SECOND in prose is acquitted on the first.
# That is accepted on the same ground — a declared debt is a handle the OPEN arm above
# enumerates and a reader can close, so the entry is already on the operator's list.
#
# A FIFTH CLASS, AND IT IS THE ONE THAT PROMPTS A WRONG WRITE RATHER THAN A GLANCE. The four
# above cost the reader a look. This one costs the reader an ACT: the remedy this report prints
# is "re-record each with an `owed` object", and a row whose reason CITES an obligation some
# other row already declares is told to declare a SECOND id for the same work.
#
# THE HANDLE IS THE DECLARING ROW ITSELF, NOT THE OPEN ARM'S OUTPUT, and getting that backwards
# is how this acquittal gets keyed wrongly. An `owed.id` is the only digest-independent handle
# in this register — the paragraph opening this file's contradicts-core arm says so — and it
# stays addressable through its discharge: `owed.id -> closes_owed` is a join over the whole
# append-only history, so the declaring row and the row that paid it are both findable by id
# long after the OPEN arm stops listing it. A citing row therefore names work that is already
# ON THE RECORD under an id, and the remedy would put it on the record a second time under a
# different one.
#
# SO THE JOIN IS AGAINST EVERY DECLARED id, DISCHARGED OR NOT, AND `declared - closed` WAS
# CONSIDERED AND REFUSED. Telling an adjudicator to "re-record with an `owed` object" a row
# citing a CLOSED id re-opens finished work under a new id, which is the same wrong write one
# step worse. This also matches the scope of the entry-scoped acquittal above it, which turns
# on `owed_entries` — declared ids regardless of closure — so the two acquittals in this loop
# cannot disagree about what counts as declared. Measured on the reference consumer: all 36
# declared ids are discharged there, so `declared - closed` is EMPTY and that key is a no-op,
# 7 rows reported before and after; the committed key takes it to 6.
#
# RESOLVABILITY IS A JOIN AGAINST `declared`, DERIVED, NEVER A TOKEN GRAMMAR. Spelling
# `OWED-[A-Za-z0-9-]+` here would acquit a citation of NOTHING — a row that invents an id no row
# declares has no handle either, and is exactly the genuine offender this arm exists to name.
# `declared` is the OPEN arm's own key, so the acquittal and that arm cannot disagree about
# which ids the register declares. With no declarations the pattern is None and the arm is
# unchanged.
#
# ROW SCOPE, NOT CLAUSE SCOPE, AND THE TABLE IS WHY. Both keys were built on copies and scored
# on the only register that exists — the reference consumer's, 471 rows, 44 declaring rows, 36
# distinct ids — and on a seven-row seed register, at OCCURRENCE grain as the `instead of`
# measurement above requires. Of 19 cue occurrences on the 189 candidate rows, 7 survive
# `cue_denied`; CLAUSE scope acquits 0 of those 7 and ROW scope acquits 1. The single mover is
# `checks/gate-validation-push-914.md`, whose reason cites `OWED-S330-914-RETRO-SCOPE` —
# declared by a row on `checks/gate-validation-push.md`, the entry it was split out of — while
# its surviving cue is `remediation routing`, a DIFFERENT clause describing core's delta. Clause
# scope cannot reach it, so on the live corpus it is a fix that fixes nothing, and a check that
# moves no cell is the vacuous guard `mechanism-design.md` refuses. Row scope's cost is measured
# and stated rather than assumed: it silences a row that cites one obligation and states a
# SECOND in prose, which the seed register seeds as its discriminating case. That is the same
# exposure the entry-scoped acquittal above already carries and states, at the same scope and on
# the same ground — a cited obligation is on the record under an id, and putting it there twice
# under two ids is the failure being fixed.
def cited_pattern(declared):
    """A pattern matching any declared id standing alone, longest first; None with none declared."""
    if not declared:
        return None
    return re.compile(r"(?<![\w-])(?:%s)(?![\w-])"
                      % "|".join(re.escape(i) for i in sorted(declared, key=len, reverse=True)))


# A SIXTH CLASS, AND IT IS THE CORRECTION CHANNEL. The register is append-only, so an
# adjudicator who finds that an earlier reason stated an obligation that does not exist can only
# say so on a LATER row — and that later row is very often a discharge row, which the skip below
# exempts. The claim was read and its retraction was not, permanently, with no act available to
# clear the row. `supersedes` cannot carry it: its schema description scopes it to a DIFFERENT
# verdict, and a withdrawn sentence leaves the verdict standing.
#
# SO THE RETRACTION IS A FIELD, NOT A PROSE PREDICATE. `withdraws` on a later row names the
# `recorded_utc` of the earlier records on its own entry whose reason it retracts. A retraction
# token (`withdrawn`, `CORRECTION`, `retract`) was scored first: 1 of 19 reported rows silenced,
# correctly, against 5 rows carrying such a token anywhere in the register — a corpus from which
# no false-positive set can be measured, keyed on free prose, which is the class this arm has
# been wrong on three separate times. A structured name has a false-positive set of zero by
# construction: it acquits only the rows it names.
#
# THE KEY IS (entry, recorded_utc), NOT (entry, clause, recorded_utc), AND THAT IS DELIBERATE.
# Measured on the reference register, 655 rows: (entry, recorded_utc) collides on 6 keys, and 5
# of the 6 are twin LC-E4 / LC-E19 rows one adjudicator wrote at one instant on one digest with
# one reason — one act, withdrawn as one. The sixth is a byte-identical duplicate. Adding the
# clause would make the adjudicator name each twin separately and leave the other reported.
#
# AN UNRESOLVABLE WITHDRAWAL IS REPORTED, NEVER HONOURED AND NEVER DROPPED. Three shapes: the
# value is not an array of strings; it names an instant at which no record on this entry sits;
# it names an instant at or after its own row's, which an append-only correction cannot do. A
# silent no-op on any of them would leave the adjudicator believing a row was retracted while it
# is still reported, which is this defect with its symptom moved.
#
# ONLY THE UNDECLARED ARM READS IT. A withdrawn row that declared an `owed` stays OPEN until a
# `closes_owed` names it — withdrawing prose does not discharge a structured commitment — and
# the verdict still answers every `layer-drift.sh` lookup.
def resolve_withdrawals(rows):
    """(withdrawn, bad): the (entry, recorded_utc) keys retracted, and the unresolvable values."""
    withdrawn, bad_withdrawals = set(), []
    instants = {}
    for w in rows:
        instants.setdefault(w.get("entry"), set()).add(w.get("recorded_utc"))
    for w in rows:
        if "withdraws" not in w:
            continue
        wv, went, wutc = w.get("withdraws"), w.get("entry"), w.get("recorded_utc") or ""
        if not isinstance(wv, list) or not all(isinstance(t, str) for t in wv):
            bad_withdrawals.append((went or "", wutc, repr(wv)[:60], "not an array of recorded_utc strings"))
            continue
        for t in wv:
            if t not in instants.get(went, set()):
                bad_withdrawals.append((went or "", wutc, t, "no record on this entry carries that recorded_utc"))
            elif not t < wutc:
                bad_withdrawals.append((went or "", wutc, t, "names a record at or after the withdrawing row's own instant"))
            else:
                withdrawn.add((went, t))
    return withdrawn, bad_withdrawals


def undeclared_rows(rows, owed_entries, cited, withdrawn):
    """The rows whose prose still reads as an obligation after every acquittal above."""
    undeclared = []
    # DERIVED FROM `owed_entries`, NEVER RESTATED, AND SITED WITH ITS ONLY READER. Two readers of
    # "which entries declare a debt" that spell the isinstance guard twice are two chances to
    # disagree about the same row, which is the defect `closes_ids` was lifted into a helper to end
    # one arm up. The derivation sits BELOW the loop header rather than beside `owed_entries`
    # because the loop is its only consumer, and because an absorption receipt that reads this arm's
    # body is otherwise blind to a fix made just above it.
    owed_any_entry = {e for _c, e in owed_entries}
    for r in rows:
        if isinstance(r.get("owed"), dict):
            continue
        if closes_ids(r)[0]:
            continue
        if r.get("entry") in owed_any_entry:
            continue
        if (r.get("entry"), r.get("recorded_utc")) in withdrawn:
            continue
        reason = r.get("reason", "") or ""
        # A CITATION OF A DECLARED id IS A HANDLE, so this row's prose is a REFERENCE to an
        # obligation some row of this register declares — discharged or not — and not an undeclared
        # one. The handle is that declaring row, findable by id through the whole append-only
        # history; it is NOT this run's OPEN list, which drops an id the moment it is paid. Sited
        # here rather than inside the cue filter deliberately: the discount is per ROW because the
        # handle is, and the `hits` comprehension below is the per-OCCURRENCE rule, which this is not.
        if cited is not None and any(not citation_denied(reason, m)
                                     for m in cited.finditer(reason)):
            continue
        # The surviving cues, not every cue. What is reported is what still reads as an obligation,
        # so the `cues:` column names the words that actually earned the row its place.
        hits = sorted({m.group(0).lower() for m in PROSE.finditer(reason)
                       if not cue_denied(reason, m)})
        if hits:
            undeclared.append({"entry": r.get("entry", ""), "recorded_utc": r.get("recorded_utc", ""),
                               "verdict": r.get("verdict", ""), "cues": hits})
    return undeclared


def compute_report(rows, malformed, now):
    """The whole report as data. `now` is the run's epoch second."""
    future = future_rows(rows, now)
    declared, closed, mistyped = join_debts(rows)
    open_items = open_debts(declared, closed)
    owed_entries = owed_entry_keys(rows)
    unowned = unowned_contradictions(rows, owed_entries)
    cited = cited_pattern(declared)
    withdrawn, bad_withdrawals = resolve_withdrawals(rows)
    return {
        "open": open_items,
        "undeclared": undeclared_rows(rows, owed_entries, cited, withdrawn),
        "rows": len(rows),
        "malformed": malformed,
        "mistyped": mistyped,
        "unowned": unowned,
        "bad_withdrawals": bad_withdrawals,
        "future": future,
    }


def render_json(report):
    """The report as one JSON document."""
    # `unresolved_withdrawals` is CONDITIONAL so a register carrying no `withdraws` field produces
    # output byte-identical to the reader that predates it.
    doc = {"open": report["open"], "undeclared": report["undeclared"],
           "rows": report["rows"], "malformed": report["malformed"],
           "mistyped_closes_owed": report["mistyped"],
           "contradicts_core_unowed": [{"clause": c, "entry": e}
                                       for c, e in report["unowned"]]}
    if report["bad_withdrawals"]:
        doc["unresolved_withdrawals"] = [{"entry": e, "recorded_utc": u, "names": t, "why": y}
                                         for e, u, t, y in report["bad_withdrawals"]]
    if report["future"]:
        doc["future_recorded_utc"] = [{"entry": e, "recorded_utc": u} for e, u in report["future"]]
    return json.dumps(doc, indent=1)


# A `closes_when` IS CLASSIFIED BY KIND, NOT BY ITS BYTES. The only kind this report can
# join is a trigger naming the debt's OWN id — "a later row names OWED-X in closes_owed"
# — because that is exactly the join `closed` above already runs; everything else is a
# prose condition no reader evaluates. The id must stand alone: a trigger naming a
# DIFFERENT id, or one merely prefixed by this one, joins nothing and reads as prose.
#
# THE NARROWING STORY. The filed remedy extracted a `\S+\.sh` token and was 3 of 3
# FALSE on the reference register: two conditions ABOUT a script's output and one
# script named as a noun. Keyed on kind instead, measured on the reference register's
# history (graph): at 8e53e4b4, 16 open, 3 join and 13 prose, and the 3 joins are
# exactly the three debts whose trigger names their own id; at 74268d2a, 10 open, 0
# join, 10 prose. False joins: 0. The live register at b6b68b3c has 0 open, so the
# line prints nowhere there and both report forms are byte-identical before and after.
def closes_by(debt):
    """How the debt's `closes_when` can be met: the register join, or a condition nobody reads."""
    if re.search(r"(?<![\w-])%s(?![\w-])" % re.escape(debt["id"]), debt["closes_when"]):
        return "the register join, when a later row names this id in closes_owed"
    return "a prose condition nothing evaluates; re-read it by hand"


def render_text(report, path):
    """Yield the text report line by line, without newlines.

    A generator because a row this cannot render raises part-way, and the lines before it are
    still printed.
    """
    open_items, undeclared = report["open"], report["undeclared"]
    malformed, mistyped = report["malformed"], report["mistyped"]
    unowned, bad_withdrawals, future = report["unowned"], report["bad_withdrawals"], report["future"]

    yield ("LAYER DEBT  register=%s  rows=%d%s%s%s"
          % (path, report["rows"], ("  MALFORMED=%d" % malformed) if malformed else "",
             ("  FUTURE=%d" % len(future)) if future else "",
             ("  MISTYPED_CLOSES_OWED=%d (coerced to a list for this run; the schema says array — fix the row)"
              % mistyped) if mistyped else ""))
    yield ""
    # Printed only when non-empty, so a register with no future instant reads byte-identically.
    if future:
        yield ("FUTURE recorded_utc (%d) — later than this run by more than %ds; a later correct record sorts before it:"
              % (len(future), SKEW))
        for e, u in future:
            yield "  %-44s %s" % (e.split("/")[-1][:44], u)
        yield ""
        yield "  Append a corrected row stamped from `date -u`; the register is append-only."
        yield ""
    if open_items:
        yield "OPEN (%d) — declared by a row, closed by none:" % len(open_items)
        for d in open_items:
            yield "  %s  [%s]" % (d["id"], d["entry"].split("/")[-1])
            yield "      what: %s" % d["what"]
            if d["closes_when"]:
                yield "      closes when: %s" % d["closes_when"]
                yield "      closes by: %s" % closes_by(d)
            yield "      opened: %s" % d["opened"]
    else:
        yield "OPEN (0) — no row declares an undischarged `owed` object."
    yield ""
    if undeclared:
        yield "UNDECLARED (%d) — reason prose reads like an obligation, entry declares no `owed`:" % len(undeclared)
        for u in undeclared:
            yield "  %-44s %-16s cues: %s" % (u["entry"].split("/")[-1][:44], u["verdict"], ",".join(u["cues"]))
        yield ""
        yield "  These are the migration backlog: re-record each with an `owed` object so it can be"
        yield "  enumerated and closed. A prose obligation is invisible to every reader but a grep."
    else:
        yield "UNDECLARED (0) — no row's prose reads like an undeclared obligation."
    yield ""
    # Printed only when non-empty, so a register with no `withdraws` field reads byte-identically.
    if bad_withdrawals:
        yield "WITHDRAWALS THAT RESOLVE TO NOTHING (%d) — honoured by no arm; the named row is still read:" % len(bad_withdrawals)
        for e, u, t, y in bad_withdrawals:
            yield "  %-44s %s  withdraws %s — %s" % (e.split("/")[-1][:44], u, t, y)
        yield ""
        yield "  `withdraws` names the `recorded_utc` of an EARLIER record on the SAME entry. Append a"
        yield "  corrected row; the register is append-only, so the bad value cannot be edited away."
        yield ""
    if unowned:
        yield "CONTRADICTS-CORE WITHOUT AN `owed` (%d) — a ruling nothing will surface again:" % len(unowned)
        for c, e in unowned:
            yield "  %-16s %s" % (c, e)
        yield ""
        yield "  A `contradicts-core` verdict is the one judgement no detector can re-derive, and it is"
        yield "  keyed on a subject_digest that expires the next time the entry or its hooked core file"
        yield "  moves. After that the ruling is not overwritten — it is unaddressable, and no later row"
        yield "  disagrees with it because later rows carry different digests. `owed` is the only handle"
        yield "  in this register that survives a digest change, because the debt join never reads one."
        yield "  Declare an `owed` on the entry naming the migration, or — if the conflict was already"
        yield "  resolved rather than deferred — record that resolution, so the ruling stops reading as"
        yield "  live work nobody is doing."
    else:
        yield "CONTRADICTS-CORE WITHOUT AN `owed` (0) — every contradicts-core entry declares its debt."


def say(stream, text):
    """Write one line in UTF-8 whatever the locale, returning an undecodable argument byte as given.

    Python sets a standard stream to None when its descriptor was closed at start; nothing is written then.
    """
    if stream is None:
        return
    raw = getattr(stream, "buffer", None)
    if raw is None:
        stream.write(text + "\n")
        return
    stream.flush()
    raw.write((text + "\n").encode("utf-8", "surrogateescape"))
    raw.flush()


def main(argv):
    """Print the report for argv (the arguments after the program name); return the exit status."""
    register, as_json = "", False
    args = list(argv)
    while args:
        arg = args.pop(0)
        if arg == "--register":
            if not args:
                return 2
            register = args.pop(0)
        elif arg == "--json":
            as_json = True
        elif arg in ("-h", "--help"):
            say(sys.stderr, USAGE)
            return 2
        else:
            say(sys.stderr, "audit-layer-debt: unexpected argument '%s'" % arg)
            return 2

    if not register:
        # FAIL CLOSED WITHOUT EXITING. An unresolved root becomes a path that cannot exist, so the
        # default register below is reported absent (DISARMED, exit 2) instead of being looked up
        # from `/`. Resolved only here: a caller passing --register needs no project root at all.
        register = "%s/%s" % (root.resolve() or "/nonexistent", DEFAULT_REGISTER)

    # FAIL LOUD ON AN ABSENT REGISTER rather than printing an empty report. "No open debts"
    # and "I could not read the ledger" are different claims and must not share an exit code —
    # this file's whole subject is obligations that went invisible.
    if not os.path.isfile(register):
        say(sys.stderr, "audit-layer-debt: DISARMED — EXAMINED NOTHING — no register at %s. "
                         "This is not 'zero open debts'; nothing was read." % register)
        return 2

    with open(register, encoding="utf-8") as fh:
        rows, malformed = parse_register(fh)
    report = compute_report(rows, malformed, int(time.time()))

    if as_json:
        print(render_json(report))
    else:
        # Printed as each line comes, so a row that fails part-way leaves the lines before it.
        for line in render_text(report, register):
            print(line)
    return 0
