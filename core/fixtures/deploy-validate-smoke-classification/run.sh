#!/usr/bin/env bash
# Pin deploy-validate.md §3's smoke-evidence classification text.
#
# SUBJECT. §3 (Smoke Tests) requires the `smoke_run_evidence` record to carry four
# fields -- `first_run_failures`, `transient_failures_cleared_on_retry`,
# `persistent_failures`, `per_action_attribution` -- requires one live mutation per
# smoke run (an operator-fired §2a operation included), and defines a transient failure as one a retry cleared with
# NO ACTION BY THE LEAD between the runs, and requires the smoke-failure loop's code-issue
# item to dispatch `dev` rather than leave the fix to the lead. The Production Validation Checkpoint's
# `Deployment` block reports the same split. §5's checkpoint template carries a
# `### Locked-Requirement Coverage` block -- one line per LOCKED_REQUIREMENTS bullet, delivered /
# deferred / descoped, with the HARD_BLOCK id and disposition token (approved-deferral / do-now /
# descope) -- and §5's prose withholds the checkpoint while a locked requirement lacks a recorded
# disposition. §5's prose also makes each coverage line name its bullet's kind, makes an `operation`
# bullet's `delivered` cite this deploy's record row showing the action succeed on each target (health-only,
# zero-activity, NOT_EVALUATED and test-double records excluded), and adds `partial` with its three clause
# forms, the undelivered clause owing a HARD_BLOCK (arms LOCKED-KIND .. LOCKED-PARTIAL-CARRY, one arm
# per sentence). After that block the template carries `### Decisions for You` (each item badged
# `(Recommended` and stating the consequence of each option) and then `### For Your Information`,
# both before `### Next Steps`, and `pvc`'s skeleton closes on `### Next Steps` and an `Operator action:` line
# (arm f-pvc-opaction); §5's **Decisions for the operator.** paragraph puts every item,
# whatever its source, under exactly one of the two blocks, presents no other list, gives each
# decision Rule 11(a)'s shape, keeps a no-ask item out of Decisions for You, keeps validation as the
# closing ask and does not put each item by AskUserQuestion; §6 waits for an answer to each
# Decisions item -- open HARD_BLOCK and DEFERRAL_REQUEST entries included, the whole of item 2 --
# offers an override of each DECIDED_AUTONOMOUSLY entry under For Your Information, and no longer
# carries the old "Approve or override autonomous decisions" item (an absence). §5's rule also makes every open DEFERRAL_REQUEST
# and HARD_BLOCK a decision built from its entry's fields, and every DECIDED_AUTONOMOUSLY entry one
# For Your Information line citing its id, never left out.
# Arms DECISIONS-BLOCK (heading, order, badge, consequence), DECISIONS-FYI (stands
# down while BLOCK's order fails), DECISIONS-RULE (§5 prose only, flattened, since the paragraph
# wraps) and DECISIONS-WAIT (§6). No script reads `smoke_run_evidence`, the coverage block or the
# decisions blocks; the executing lead reads this prose, so the prose is the mechanism and this
# fixture pins it.
#
# §5 IS ISOLATED FENCE-AWARE: its template fence holds `### ` lines, so only a `### ` outside the
# fence ends §5 (see sec5()). The block arms read the fence, the gating arm reads §5 prose only.
#
# KEYED ON THE SECTION, NOT THE FILE. Each field must be DEFINED as a `- \`<field>\` --`
# bullet inside §3's body (heading `### 3. Smoke Tests` up to the next `### ` heading).
# A whole-file grep is satisfied by a mention in any other section, and by the checkpoint
# block, which names the same concepts.
#
# THE RED-RUN ITEMS ARE READ WHERE §3 SENDS THE LEAD. Items 1 to 6 stand in
# `_deploy-validate-conditional.md`, "Red smoke run", behind §3's pointer. Arm RED-POINTER asserts that pointer
# with its firing condition in §3; the DISPATCH, STANDING-RULING and ITEM6 arms read the items through it, so a
# lost pointer reads as lost items. This fixture reaches a consumer ahead of its rulebook: with the conditional
# file absent there, those arms print a SKIP and assert nothing; in the distribution that is FIXTURE BROKEN.
#
# Exit 0 iff every arm holds; 1 on a finding; 2 (FIXTURE BROKEN) when the subject file
# cannot be located or §3 cannot be isolated. An absent subject is never green: a
# consumer that pulled this fixture ahead of the step file must see the gap.
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"

step_file() { # <basename> -> FOUND: that step file's path in whichever layout this fixture stands in, or empty
  local cand; FOUND=""
  for cand in \
    "$DIR/../../skills/ai-dlc/steps/$1" \
    "$DIR/../../../.claude/skills/ai-dlc/steps/$1"; do
    [ -f "$cand" ] && FOUND="$cand" && return
  done
}
step_file deploy-validate.md; STEP="$FOUND"
step_file _deploy-validate-conditional.md; COND="$FOUND"
if [ -z "$STEP" ]; then
  echo "deploy-validate-smoke-classification: FIXTURE BROKEN -- could not locate deploy-validate.md in either layout (core/skills/ai-dlc/steps/ or .claude/skills/ai-dlc/steps/). An absent subject is not a passing one." >&2
  exit 2
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/dv-smoke-class.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }

echo "deploy-validate-smoke-classification: subject $STEP"
if [ -z "$COND" ]; then
  echo "deploy-validate-smoke-classification: SKIP the red-smoke-run arms (RED-POINTER, DISPATCH, STANDING-RULING, ITEM6): _deploy-validate-conditional.md not found in either layout; nothing about them was asserted"
  . "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
  fx_dist_layout "$DIR" && { echo "FIXTURE BROKEN: _deploy-validate-conditional.md absent in the distribution layout" >&2; exit 2; }
fi

FIELDS="first_run_failures transient_failures_cleared_on_retry persistent_failures per_action_attribution"
# ONE VARIABLE PER SMOKE RUN: without it a run that follows two live mutations cannot say which
# one cleared a failure. The §2a clause settles that an operator-fired operation is one of them.
ONEVAR='One live mutation per smoke run.'
OPFIRED='A §2a destructive one-time operation fired by the operator is a live mutation'
DEF='A failure is transient ONLY when a retry cleared it with NO ACTION BY THE LEAD between the runs'
INRUN='in-run retry, same output'
# THE FIX LOOP DISPATCHES. Item 3 once said "route back to the dev teammate", which names no
# delegation, and a lead executed a code fix inline under it.
DISPATCH='^3\. If code issue: dispatch `dev` to fix'
LEADSCOPE='a lead that edits product code here is applying a fix inline, which Rule 28 makes a lead-conduct finding'

sec3() { # <file> -> §3 body, heading line excluded
  awk '/^### 3\. Smoke Tests/{on=1; next} on && /^### /{exit} on{print}' "$1"
}
RED_PTR='Smoke tests MUST pass. If any smoke test fails, do NOT proceed to the Production Validation Checkpoint: READ AND FOLLOW `_deploy-validate-conditional.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`), "Red smoke run".'
redrun() { # <§3 flattened> -> RED: the red-run items' text; REDP=1 iff §3's pointer reaches them
  RED=""; REDP=0
  case "$1" in *"$RED_PTR"*) REDP=1 ;; *) return ;; esac
  RED="$(awk '/^## Red smoke run/{on=1; next} on && /^## /{exit} on{print}' "$COND")"
}
item2() { # <red-run text> -> item 2 (the diagnosis item) only: its first line up to, not including, item 3
  <<<"$1" awk '/^2\. Diagnose the failure/{on=1} on && /^3\. If code issue/{exit} on{print}'
}
item6() { # <red-run text> -> I6: §3 item 6 only, from its first line up to, not including, the line after the list,
  # flattened as flat() does; bash expansion only, so it starts no process
  local t="$1" nl=$'\n'
  case "$t" in *"${nl}6. When the loop is exhausted"*) : ;; *) I6=""; return ;; esac
  t="6. When the loop is exhausted${t#*"${nl}6. When the loop is exhausted"}"
  t="${t%%"${nl}A deployment with failing smoke tests"*}"
  t="${t//$nl/ }"; t="${t//$'\t'/ }"; t="${t//\*\*/}"
  while :; do case "$t" in *'  '*) t="${t//  / }" ;; *) break ;; esac; done
  I6="$t"
}
flat() { # stdin -> one line, runs of whitespace collapsed, bold markers dropped
  tr '\n' ' ' | sed -e 's/\*\*//g' -e 's/[[:space:]][[:space:]]*/ /g'
}
sec4() { # <file> -> §4 body, heading line excluded
  awk '/^### 4\. Visual Verification/{on=1; next} on && /^### /{exit} on{print}' "$1"
}
deploy_block() { # <file> -> the checkpoint's `### Deployment` block
  awk '/^### Deployment$/{on=1; next} on && /^### /{exit} on{print}' "$1"
}
# §5 IS FENCE-AWARE. Its checkpoint template is a ``` fence holding `### ` lines of its own, so
# sec3()'s `/^### /{exit}` would stop at the template's first `### What Was Built`. Only a `### `
# OUTSIDE a fence ends §5. Every body line is tagged `F<TAB>` (inside the template fence) or
# `P<TAB>` (§5 prose), so an arm can say which of the two must carry its text.
sec5() { # <file> -> §5 body, heading line excluded, each line tagged F or P
  awk '/^### 5\. Production Validation Checkpoint/{on=1; next}
       on && /^```/{f=!f; print "F\t" $0; next}
       on && !f && /^### /{exit}
       on{print (f ? "F\t" : "P\t") $0}' "$1"
}
# The template's Locked-Requirement Coverage block: its heading up to the next fenced `### `.
# Keyed on the BLOCK BODY, because the template's Red-gate line already carries the three
# disposition tokens and the What Was Built line carries `delivered`.
locked_block() { # stdin: sec5 output -> the block body, tags stripped
  awk -F'\t' '$1=="F" && $2=="### Locked-Requirement Coverage"{on=1; next}
              on && $1=="F" && ($2 ~ /^### / || $2 ~ /^```/){exit}
              on{print $2}'
}
LOCKED_HEAD='### Locked-Requirement Coverage'
LOCKED_TOKENS='LOCKED_REQUIREMENTS delivered deferred descoped HARD_BLOCK approved-deferral do-now descope partial operator-owned'
# THE KIND AND THE CAPTURED ROW. An `operation` bullet was once marked `delivered` on a health-only
# smoke run and a function check whose rows named only the OTHER target, while the deployed system
# had never performed the action on the target the bullet names. Each sentence below is one arm, so a
# dropping one clause fires that arm alone. Matched against §5 P prose FLATTENED.
LOCKED_KIND='Every line names its bullet'"'"'s kind before its mark: `operation`'
LOCKED_ROW='An `operation` bullet is `delivered` only on the gate-log `file:line` of a §3, §3b, §4 or §4b record from this deploy together with the id of the row in that record that shows the bullet'"'"'s action succeeding'
LOCKED_TARGET='That row names the bullet'"'"'s target, and a bullet naming several targets cites one such row for each of them.'
# WHICH DEPLOY: any roll of this sprint, and beside each cited row the deployed sha of the service that
# WROTE it -- visibility only. Re-verification after a roll is §3's smoke re-run and §7's, not a §5 rule.
# A RENDERED FIELD: LOCKED-SHA asserts the template slot beside the row id and the prose sentence, and
# no arm anywhere treats the sha as a pass/fail condition on a row.
LOCKED_SHA='"This deploy" is any deploy made under this sprint'"'"'s deploy-validate, each later roll included, never a prior sprint'"'"'s; the line names, beside each cited row, the deployed sha of the service that wrote the row, so the operator can see a stale row, and no rule reads that sha as a verdict.'
LOCKED_SHA_SLOT='with <the writing service'"'"'s deployed sha> beside that row id'
LOCKED_INADMISSIBLE='Not admissible for an `operation` bullet: a unit, integration or test-double result; a health-only or availability-only record; a record none of whose rows names the bullet'"'"'s target; a §3b zero-expected-activity PASS; a `NOT_EVALUATED` record.'
# `partial`: a bullet only some of whose clauses shipped. Its three clause forms each own an arm, and
# the owed-HARD_BLOCK sentence owns its own, so `partial` cannot become a disposition-free mark.
LOCKED_PARTIAL='A bullet some of whose clauses are delivered and some not is `partial`, never `delivered`'
LOCKED_PARTIAL_PHASED='each other clause as `phased — <story>`, `operator-owned — <LR id>` or undelivered.'
LOCKED_PHASED_CLAUSE='A `phased —` clause is one a later phase of the same Rule 14 plan delivers: it owes nothing until the plan'"'"'s final checkpoint'
LOCKED_OPOWNED='An `operator-owned —` clause is one that the operator'"'"'s own locked text, a bullet carrying no `(lead interpretation)` label, assigns to the operator or excludes; it owes no disposition.'
LOCKED_PARTIAL_OWED='Every undelivered clause of a `partial` bullet owes the Tier 1 `HARD_BLOCK` with a recorded disposition that a deferred bullet owes, and the checkpoint is withheld for it as for a deferred bullet.'
LOCKED_EVIDENCE='An `artifact` bullet'"'"'s evidence is the trunk merge sha and the `file:line`, or a verification command'"'"'s output, at the deployed sha; a `constraint` bullet'"'"'s evidence is `honoured —` and a read showing the forbidden event absent, beside its control; a `decision` bullet'"'"'s evidence is the captured operator answer'"'"'s `file:line`.'
LOCKED_PARTIAL_CARRY='It carries every `phased —` clause of a line an earlier checkpoint of that plan marked `partial` the same way.'
# Phrases the block body must carry beyond its single-word tokens: the deferred-then-delivered
# clause (same-sprint delivery does not cleanse a slipped lock), the Rule 14 phased status, and
# the value reported when the sprint ships no locked-requirements.md.
LOCKED_PHRASES='<kind>: delivered — <evidence>|<kind> is operation / artifact / constraint / decision|each undelivered clause of a partial bullet|each bullet deferred and then delivered|phased — <the story or stories that deliver it>|carried from an earlier checkpoint of this plan: one line per bullet it marked phased|none recorded|operator-owned — <LR id>, or undelivered>'
# THE GATING SENTENCE: kept OUT of the template, so only §5 prose can satisfy it. "that needs one":
# delivered and phased bullets legitimately carry no disposition.
LOCKED_GATE='The checkpoint is not presented while any locked requirement that needs one lacks a recorded disposition.'
LOCKED_REPLY='An operator reply to the checkpoint does not stand in for a recorded disposition.'
# THE CHANNEL: the pause and the stop that happen BEFORE the checkpoint, so the disposition is not
# sought at the checkpoint being withheld.
# Through the citation: the LEAD records the operator's disposition with its `Operator authorization:`
# citation, the RESOLVED contract escalations.md states -- not "the operator records" it.
# THE EXPIRY: a locked-requirement approved-deferral writes the Deferred through field naming the CO items it parks.
LOCKED_DEFER='On an `approved-deferral` the lead writes `Deferred through: S<n> | <CO-id>[, <CO-id>...]` on the entry, in the same edit as its status, naming every `CO-` item of the carry-over backlog the deferral parks. A deferral that parks no `CO-` item is scoped to the sprint its header names, `S<N>`, and writes `Deferred through: S<N>` with no ids.'
LOCKED_DEFER_ASK='The lead names the last sprint the deferral covers in the same timed decision as the disposition, as section 3 item 6 puts it'
LOCKED_CHANNEL='puts it to the operator on the timed route with no pause flag, holds the checkpoint until it is settled, and records the disposition — `approved-deferral` / `do-now` / `descope` — on that entry with its `Operator authorization:` or `Timed decision:` citation.'
# `phased` is not an escape hatch. Keyed on the CHECKPOINT, not a sprint number: no disposition
# until the plan's FINAL checkpoint, an uncited line is deferred at any checkpoint, a slip defers.
# "final" is DEFINED in the sentence, by story status -- §7's "single sprint or final sprint" calls an
# in-sprint phase checkpoint final, which would defer every phased bullet at the first phase.
LOCKED_FINAL='A `phased` bullet owes no disposition until the plan'"'"'s final checkpoint — the one after which no story of the plan remains not `done` in `sprint-status.yaml` — where any bullet not delivered counts as deferred and owes its `HARD_BLOCK`.'
# A plan spanning sprint numbers: the block reads only this sprint's locked-requirements.md, so a
# bullet phased at an earlier sprint is carried forward or it never reaches the operator.
LOCKED_CARRY='At a later checkpoint of a Rule 14 plan the block also carries every bullet an earlier checkpoint of that plan marked `phased`, read from that earlier sprint'"'"'s `locked-requirements.md`.'
LOCKED_UNCITED='A `phased` line citing no story counts as deferred at any checkpoint.'
LOCKED_NOTPHASED='A `phased` line citing a story that is `done`, or one that does not carry the LR id, is not `phased` and counts as deferred.'
LOCKED_SLIP='A bullet that slips its planned phase becomes deferred the moment it slips.'
LOCKED_STORY='Each cited story carries the requirement'"'"'s LR id in its own LOCKED_REQUIREMENTS block, verbatim or in any form `steps/stories-test-strategy.md` §2a permits (`requires_context:` included), and its status in `sprint-status.yaml` is not `done`.'
LOCKED_SPLIT='A bullet split across phases cites every story that carries a part of it.'
# §6 and §7 CITE §5's rule rather than restating it at a narrower width.
LOCKED_WAIT='A generic validation reply is not a disposition: each locked requirement that needs one under §5'"'"'s locked-requirement coverage rule keeps its own recorded `HARD_BLOCK` disposition.'
LOCKED_ROUTE='Proceed to retro, once every locked requirement that needs a disposition under §5'"'"'s locked-requirement coverage rule carries its recorded `HARD_BLOCK` disposition'
sec6() { awk '/^### 6\. Wait for Human/{on=1; next} on && /^### /{exit} on{print}' "$1"; }
# §5's Decisions for You and For Your Information blocks, the any-source rule and §6's wait list.
DEC_HEAD='### Decisions for You'
FYI_HEAD='### For Your Information'
# The lead is matched on a raw P line: flat() drops the bold markers.
DEC_LEAD_RE='\*\*Decisions for the operator\.\*\*'
# Matched against §5 P prose FLATTENED: the paragraph wraps these phrases across lines.
# The last two are whole sentences: every open escalation entry IS a decision, built from its own
# fields, and every DECIDED_AUTONOMOUSLY entry is one FYI line, never left out. flat() strips the
# `**` inside `**Status:**` and `**Operator authorization:**` and leaves the backticks.
DEC_PHRASES='stays its closing ask|whatever its source|no other list of open items is presented|takes the shape `SKILL.md` Rule 11(a) gives every decision|never under `### Decisions for You`|Each is its own timed decision in the message section 6 ends the turn on|Every open `DEFERRAL_REQUEST` and every open `HARD_BLOCK` -- one whose `Status:` is not terminal and that carries no recorded `Operator authorization:` -- is a decision, built from its entry'"'"'s `Decision/Question`, `Options` and `Impact if skipped` fields and citing its id; a locked requirement'"'"'s `HARD_BLOCK` is not, since it is resolved before the checkpoint is presented.|Every `DECIDED_AUTONOMOUSLY` entry is one line under `### For Your Information` citing its id, never left out, so the operator can override it.'
# The WHOLE of §6 item 2: its tail names the escalation entries the answer must cover.
DEC_WAIT_ANSWER='Answer each item under §5'"'"'s `### Decisions for You`, open `HARD_BLOCK` and `DEFERRAL_REQUEST` entries included'
# ABSENCE: the review-and-approve item §6's list replaced must not stand beside the new items.
DEC_WAIT_OLD='Approve or override autonomous decisions'
DEC_WAIT_OVERRIDE='Override any `DECIDED_AUTONOMOUSLY` entry listed under §5'"'"'s `### For Your Information`'
fpos() { # <heading> ; stdin: sec5 output -> line number of that F heading, 0 when absent
  awk -F'\t' -v h="$1" '$1=="F" && $2==h {print NR; found=1; exit} END{if (!found) print 0}'
}
decisions_block() { # stdin: sec5 output -> the Decisions for You block body, tags stripped
  awk -F'\t' -v h="$DEC_HEAD" '$1=="F" && $2==h{on=1; next}
              on && $1=="F" && ($2 ~ /^### / || $2 ~ /^```/){exit}
              on{print $2}'
}
sec7() { awk '/^### 7\. Post-Validation Routing/{on=1; next} on && /^### /{exit} on{print}' "$1"; }

# check <file> -> prints one line per failing arm; prints nothing when every arm holds.
# Presence-shaped throughout: every arm demands a string APPEAR, so an empty §3 fails
# every arm rather than passing any.
check() {
  local f="$1" body fl blk fld n
  body="$(sec3 "$f")"
  if [ -z "$body" ]; then echo "SECTION: §3 could not be isolated"; return; fi
  for fld in $FIELDS; do
    n="$(grep -cE "^- \`$fld\` " <<<"$body")" || n=0
    [ "$n" = "1" ] || echo "FIELD $fld: $n defining bullet(s) in §3, expected 1"
  done
  fl="$(flat <<<"$body")"
  case "$fl" in *"$DEF"*) : ;; *) echo "DEFINITION: the no-action-by-the-lead transient definition is absent from §3" ;; esac
  case "$fl" in *"$INRUN"*) : ;; *) echo "INRUN: the value '$INRUN' is absent from §3" ;; esac
  case "$fl" in *'Every other failure is persistent'*) : ;; *) echo "PERSISTENT: §3 does not route every non-transient failure to persistent" ;; esac
  case "$fl" in *'Every test in `persistent_failures` makes the smoke run red and enters the loop below'*) : ;; *) echo "LOOP: §3 does not send persistent failures into the fix loop" ;; esac
  case "$fl" in *"$ONEVAR"*) : ;; *) echo "ONEVAR: §3 does not require one live mutation per smoke run" ;; esac
  case "$fl" in *"$OPFIRED"*) : ;; *) echo "OPFIRED: §3 does not count an operator-fired §2a operation as a live mutation" ;; esac
  if [ -n "$COND" ]; then  # the red-run arms, to the end of ITEM6-BADGE; an absent file was announced above
  redrun "$fl"
  [ "$REDP" = 1 ] || echo "RED-POINTER: §3 carries no READ AND FOLLOW of _deploy-validate-conditional.md \"Red smoke run\" under the condition that a smoke test fails"
  fl="$(flat <<<"$RED")"
  # DISPATCH: the fix loop's code-issue item must itself OPEN with the `dev` dispatch. Line-anchored
  # on the item, because §7 already carries `dispatch `dev`` and a comment or a later sentence
  # inside §3 would satisfy a substring match while the item still routes namelessly.
  grep -qE "$DISPATCH" <<<"$RED" || echo "DISPATCH: §3's code-issue loop item does not open with a mandatory dev dispatch"
  case "$fl" in *"$LEADSCOPE"*) : ;; *) echo "DISPATCH: §3 does not name a lead's inline product-code edit in the fix loop as a Rule 28 finding" ;; esac
  # STANDING-RULING: item 2 must send the diagnosis to the escalation archive and the retro records
  # for a recorded operator disposition on the failing test. Every STANDING-RULING arm reads ITEM 2
  # ONLY (item2(), flattened: the item wraps), never the rest of §3, so the ruling cannot be satisfied
  # from a later paragraph of §3. Each branch owns its own arm prefix, so a defect fires one arm.
  fl="$(item2 "$RED" | flat)"
  case "$fl" in *'docs/escalations/pending-archive.md'*) : ;; *) echo "STANDING-RULING: item 2 does not search the escalation archive for a standing ruling on the failing test" ;; esac
  case "$fl" in *'docs/retro/s*/retro.md'*) : ;; *) echo "STANDING-RULING: item 2 does not search the retro records for a standing ruling on the failing test" ;; esac
  # STANDING-RULING-ID: the id-match branch, the verbatim id the smoke output reports.
  case "$fl" in *'names the failing test id verbatim, the id the smoke output reports'*) : ;; *) echo "STANDING-RULING-ID: item 2 does not release only on a prior entry naming the failing test id verbatim" ;; esac
  # STANDING-RULING-AUTH: the prior entry must be terminal and carry its own Operator authorization line.
  case "$fl" in *'has a terminal status and an `Operator authorization:` line'*) : ;; *) echo "STANDING-RULING-AUTH: item 2 does not require a terminal prior entry carrying an Operator authorization line" ;; esac
  # STANDING-RULING-SEG / -WHOLE / -UNIQ / -SHARED / -SUBSTR: the final-segment branch and its bounds.
  case "$fl" in *'names exactly the final `::` segment of that pytest node id'*) : ;; *) echo "STANDING-RULING-SEG: item 2 does not limit the bare-name branch to exactly the final :: segment of the node id" ;; esac
  case "$fl" in *'as a whole token'*) : ;; *) echo "STANDING-RULING-WHOLE: item 2 does not require the final segment to match as a whole token" ;; esac
  case "$fl" in *"is the final segment of exactly one failing id in this run's smoke output"*) : ;; *) echo "STANDING-RULING-UNIQ: item 2 does not require the segment to be the final segment of exactly one failing id" ;; esac
  case "$fl" in *'Two failing ids that share a final segment do not match'*) : ;; *) echo "STANDING-RULING-SHARED: item 2 does not make two failing ids sharing a final segment a non-match" ;; esac
  case "$fl" in *'a prior name that is only a prefix or substring of a longer token does not match'*) : ;; *) echo "STANDING-RULING-SUBSTR: item 2 does not make a prefix or substring of a longer token a non-match" ;; esac
  # STANDING-RULING-RELEASE / -AUTHOR / -BOTHIDS: on a release the lead authors nothing terminal, cites the entry for information, quotes both ids.
  case "$fl" in *'On a release the lead authors nothing terminal and files no item-6 entry'*) : ;; *) echo "STANDING-RULING-AUTHOR: item 2 does not say the lead authors nothing terminal and files no item-6 entry on a release" ;; esac
  case "$fl" in *'it cites the prior entry under `### For Your Information` and in the gate log, by file:line, with that entry'"'"'s `Operator authorization:` line verbatim'*) : ;; *) echo "STANDING-RULING-RELEASE: item 2 does not cite the prior entry under For Your Information with its Operator authorization line verbatim" ;; esac
  case "$fl" in *'quoting both the failing id as the smoke output reports it and the id as the prior entry names it'*) : ;; *) echo "STANDING-RULING-BOTHIDS: item 2 does not quote both the reported id and the id the prior entry names" ;; esac
  # NOFILE: the old instruction to file item 6 already RESOLVED must not stand (the gate rejects a lead-authored RESOLVED entry).
  case "$fl" in *'already RESOLVED'*) echo "STANDING-RULING-NOFILE: item 2 tells the lead to file an already RESOLVED entry, which the escalation gate rejects" ;; *) : ;; esac
  # STANDING-RULING-FALLBACK and its three cells: each other disposition returns to item 6 with the prior ruling beside the Decision.
  case "$fl" in *'Any other disposition falls back to item 6 unchanged, with the prior ruling shown beside the Decision'*) : ;; *) echo "STANDING-RULING-FALLBACK: item 2 does not fall back to item 6 with the prior ruling beside the Decision on a non-matching disposition" ;; esac
  case "$fl" in *'an entry with no `Operator authorization:` line'*) : ;; *) echo "STANDING-RULING-FB-NOAUTH: item 2 does not fall back on an entry with no Operator authorization line" ;; esac
  case "$fl" in *'a disposition found only in a retro doc'*) : ;; *) echo "STANDING-RULING-FB-RETRO: item 2 does not fall back on a disposition found only in a retro doc" ;; esac
  case "$fl" in *'a different test id, the same test id failing a different assertion than the one the entry names, or an entry whose own words scope it to another sprint or condition'*) : ;; *) echo "STANDING-RULING-FB-ID: item 2 does not fall back on a different id, a different assertion or a scoped entry" ;; esac
  # STANDING-RULING-NORELEASE: nothing but such a prior entry releases the checkpoint; the verdict stays FAILED.
  case "$fl" in *'Nothing other than such a prior entry releases the checkpoint, and the smoke verdict stays FAILED either way'*) : ;; *) echo "STANDING-RULING-NORELEASE: item 2 does not state that only such a prior entry releases the checkpoint and the verdict stays FAILED" ;; esac
  # STANDING-RULING-PRIOR / -FILES: the release source is a PRIOR entry, in one of the two escalation files.
  case "$fl" in *'The only thing that releases item 6 is a prior escalation entry in one of the two escalation files'*) : ;; *) echo "STANDING-RULING-PRIOR: item 2 does not make the release source a prior escalation entry in one of the two escalation files" ;; esac
  case "$fl" in *'in one of the two escalation files'*) : ;; *) echo "STANDING-RULING-FILES: item 2 does not limit the release source to one of the two escalation files" ;; esac
  # STANDING-RULING-TERMINAL / -FB-STATUS: terminal is the Status FIELD, not prose; a non-terminal field falls back.
  case "$fl" in *'Terminal means the entry'"'"'s `Status:` field carries one of the terminal statuses `escalations.md` lists, not a status word in prose elsewhere in the entry'*) : ;; *) echo "STANDING-RULING-TERMINAL: item 2 does not define terminal as the entry's Status field in escalations.md's vocabulary" ;; esac
  case "$fl" in *'An entry whose `Status:` field is not terminal, even if prose later in it says RESOLVED, falls back the same way'*) : ;; *) echo "STANDING-RULING-FB-STATUS: item 2 does not fall back on an entry whose Status field is not terminal despite prose saying RESOLVED" ;; esac
  # STANDING-RULING-PERID: each failing id is matched on its own; unmatched ids go to item 6.
  case "$fl" in *'Each failing id is matched on its own: a release covers only the id it matched, and every unmatched failing id goes to item 6 as written'*) : ;; *) echo "STANDING-RULING-PERID: item 2 does not match each failing id on its own and send every unmatched id to item 6" ;; esac
  # STANDING-RULING-QUAL: a qualified prior name must equal the reported id verbatim.
  case "$fl" in *'The final-segment branch applies only when the prior entry'"'"'s name carries no `::`; a qualified prior name'*'must equal the reported id verbatim, else the fallback below applies'*) : ;; *) echo "STANDING-RULING-QUAL: item 2 does not require a qualified prior name to equal the reported id verbatim" ;; esac
  # STANDING-RULING-NEWEST / -DEFERONLY / -EXPIRY / -HDRBOUND: only the newest terminal entry naming the id releases
  # it, only by listing the id in a Deferred through field, only while the current sprint is at most n, and only when
  # n is at most its header sprint plus 3.
  case "$fl" in *'A matching entry releases the id only when it is the newest terminal entry, in either escalation file, that names the id under this match rule'*) : ;; *) echo "STANDING-RULING-NEWEST: item 2 does not release only on the newest terminal entry naming the id" ;; esac
  case "$fl" in *'and it lists that id in its `Deferred through: S<n> | <id>[, <id>...]` field (item 6 writes it)'*) : ;; *) echo "STANDING-RULING-DEFERONLY: item 2 does not release only on an entry listing the id in a Deferred through field" ;; esac
  case "$fl" in *'with the current sprint at most n'*) : ;; *) echo "STANDING-RULING-EXPIRY: item 2 does not release only while the current sprint is at most the Deferred through sprint" ;; esac
  case "$fl" in *'n at most the sprint its header names plus 3'*) : ;; *) echo "STANDING-RULING-HDRBOUND: item 2 does not bound the Deferred through sprint by the entry's header sprint plus 3" ;; esac
  # STANDING-RULING-SUPERSEDE / -NEWERSUP / -CITEONLY / -STAMP: an older entry is superseded; a newer one without the
  # field supersedes and releases nothing; a citing entry defers nothing; newest is decided by the authorization stamp.
  case "$fl" in *'An older entry naming the same id is superseded and releases nothing'*) : ;; *) echo "STANDING-RULING-SUPERSEDE: item 2 does not make an older entry naming the same id superseded" ;; esac
  case "$fl" in *'A newer terminal entry that names the id without listing it in a `Deferred through:` field (a `do-now`, a `descope`, or an entry that only cites a release) supersedes the same way and releases nothing itself'*) : ;; *) echo "STANDING-RULING-NEWERSUP: item 2 does not let a newer entry without the field supersede and release nothing" ;; esac
  case "$fl" in *'an entry that only cites a release under `### For Your Information` or in the gate log defers nothing'*) : ;; *) echo "STANDING-RULING-CITEONLY: item 2 does not say an entry that only cites a release defers nothing" ;; esac
  case "$fl" in *'The newest entry is the one with the latest `YYYY-MM-DD[THH:MM[:SS]]` prefix among its `Operator authorization:` lines, compared by date and then by time; two entries on the same date where either stamp lacks `THH:MM`, or a stamp with no such prefix, leave the newest undecided'*) : ;; *) echo "STANDING-RULING-STAMP: item 2 does not decide the newest entry by its Operator authorization stamp, undecided on a tie or no stamp" ;; esac
  # STANDING-RULING-FB-DEFER: the new fallback cells, a sentence of their own after FB-ID's.
  case "$fl" in *'The same fallback applies to a superseded entry, an entry that does not list the id in a `Deferred through:` field, an entry whose `Deferred through:` sprint is earlier than the current sprint or later than the sprint its header names plus 3, an entry whose header names no sprint, and an undecided newest entry'*) : ;; *) echo "STANDING-RULING-FB-DEFER: item 2 does not fall back on a superseded, unlisted, expired, over-long, sprintless or undecided entry" ;; esac
  # ITEM6-DEFERRED / ITEM6-ASK: item 6 writes the Deferred through field on an approved-deferral only, from a
  # same timed decision; the first Operator authorization line quotes both answers as one text. Reads
  # ITEM 6 ONLY (item6()).
  item6 "$RED"
  case "$I6" in *'On an `approved-deferral` the lead writes `Deferred through: S<n> | <id>[, <id>...]` on the entry, in the same edit as its status, with n from that sprint and each failing test id the deferral covers as the smoke output reports it. When the operator answered, the entry'"'"'s first `Operator authorization:` line quotes both answers whole, a ` (Recommended)` suffix included, in question order, as its one quoted text, `"<disposition answer> Deferred through S<n>"` (for example `"approved-deferral Deferred through S<n>"`). No other disposition writes the field'*) : ;; *) echo "ITEM6-DEFERRED: item 6 does not write the Deferred through field on an approved-deferral, both answers quoted on the first Operator authorization line" ;; esac
  case "$I6" in *'The lead puts the disposition as ONE timed decision (`escalations.md`, "Timed decisions") that also names the last sprint a deferral covers, whose options are exactly `Deferred through S<N>` to `Deferred through S<N+3>`'*) : ;; *) echo "ITEM6-ASK: item 6 does not name the through-sprint in the same timed decision, from S<N> to S<N+3>" ;; esac
  case "$I6" in *'one of them marked `(Recommended)`, and whose question text cites the `HARD_BLOCK` entry by `path:line`'*) : ;; *) echo "ITEM6-BADGE: item 6 does not badge one through-sprint option and cite the HARD_BLOCK entry by path:line" ;; esac
  fi
  # VISUAL: §4 must tell the writer to record the tokens Check 5 of validate-mandatory-rules.sh
  # reads in the gate-log section. Keyed on §4, so a mention elsewhere does not satisfy it.
  fl="$(sec4 "$f" | flat)"
  case "$fl" in *'write `USER-CONFIRMED` for a visual check the operator confirmed, and `playwright` with the trace path'*) : ;; *) echo "VISUAL: §4 does not name the USER-CONFIRMED and playwright tokens Check 5 reads" ;; esac
  blk="$(deploy_block "$f")"
  for n in 'First-run failures:' 'Transient, cleared on retry:' 'Persistent:'; do
    grep -qF -- "- Smoke tests:" <<<"$blk" || { echo "CHECKPOINT: no Smoke tests line in the Deployment block"; break; }
    grep -qF -- "$n" <<<"$blk" || echo "CHECKPOINT: '$n' absent from the Deployment block"
  done
  # §5 LOCKED-REQUIREMENT COVERAGE. Each arm owns one prefix so a defect fires one arm only:
  # SECTION5 (§5 unisolatable), LOCKED (block heading in the fence, then its tokens -- the token
  # arm stands down when the heading is absent, which the heading arm already reports), and
  # LOCKED-GATE (the no-presentation sentence in §5 PROSE, never the template).
  local s5 lb tok
  s5="$(sec5 "$f")"
  if [ -z "$s5" ]; then echo "SECTION5: §5 could not be isolated"; return; fi
  if ! grep -qxF -- "F"$'\t'"$LOCKED_HEAD" <<<"$s5"; then
    echo "LOCKED: no '$LOCKED_HEAD' block inside §5's fenced checkpoint template"
  else
    lb="$(locked_block <<<"$s5")"
    for tok in $LOCKED_TOKENS; do
      # -w: `descope` is a substring of `descoped`, so a bare -F grep lets the status word stand
      # in for the disposition token.
      grep -qwF -- "$tok" <<<"$lb" || echo "LOCKED: '$tok' absent from the Locked-Requirement Coverage block body"
    done
    fl="$(flat <<<"$lb")"
    local IFS='|' ph
    for ph in $LOCKED_PHRASES; do
      case "$fl" in *"$ph"*) : ;; *) echo "LOCKED: '$ph' absent from the Locked-Requirement Coverage block body" ;; esac
    done
    unset IFS
  fi
  fl="$(grep "^P"$'\t' <<<"$s5" | cut -f2- | flat)"
  case "$fl" in *"$LOCKED_GATE"*) : ;; *) echo "LOCKED-GATE: §5 prose does not withhold the checkpoint while a locked requirement lacks a recorded disposition" ;; esac
  case "$fl" in *"$LOCKED_REPLY"*) : ;; *) echo "LOCKED-GATE: §5 prose does not say an operator reply to the checkpoint is no recorded disposition" ;; esac
  case "$fl" in *"$LOCKED_CHANNEL"*) : ;; *) echo "LOCKED-CHANNEL: §5 prose does not hold the checkpoint for the disposition" ;; esac
  case "$fl" in *"$LOCKED_DEFER"*) : ;; *) echo "LOCKED-DEFER: §5 prose does not make a locked-requirement approved-deferral write Deferred through naming the CO items it parks" ;; esac
  case "$fl" in *"$LOCKED_DEFER_ASK"*) : ;; *) echo "LOCKED-DEFER: §5 prose does not ask the locked-requirement deferral's last sprint as section 3 item 6 asks it" ;; esac
  case "$fl" in *"$LOCKED_FINAL"*) : ;; *) echo "LOCKED-FINAL: §5 prose does not defer an undelivered phased bullet at the plan's final checkpoint" ;; esac
  case "$fl" in *"$LOCKED_CARRY"*) : ;; *) echo "LOCKED-CARRY: §5 prose does not carry an earlier checkpoint's phased bullets forward" ;; esac
  case "$fl" in *"$LOCKED_UNCITED"*) : ;; *) echo "LOCKED-PHASED: §5 prose does not count a phased line citing no story as deferred" ;; esac
  case "$fl" in *"$LOCKED_NOTPHASED"*) : ;; *) echo "LOCKED-NOTPHASED: §5 prose does not count a phased line citing a done or non-carrying story as deferred" ;; esac
  case "$fl" in *"$LOCKED_SPLIT"*) : ;; *) echo "LOCKED-SPLIT: §5 prose does not make a split bullet cite every story carrying a part" ;; esac
  case "$fl" in *"$LOCKED_SLIP"*) : ;; *) echo "LOCKED-SLIP: §5 prose does not defer a bullet that slips its planned sprint" ;; esac
  case "$fl" in *"$LOCKED_STORY"*) : ;; *) echo "LOCKED-STORY: §5 prose does not require the cited story to carry the bullet and be not done" ;; esac
  case "$fl" in *"$LOCKED_KIND"*) : ;; *) echo "LOCKED-KIND: §5 prose does not make every coverage line name its bullet's kind" ;; esac
  case "$fl" in *"$LOCKED_ROW"*) : ;; *) echo "LOCKED-ROW: §5 prose does not make an operation bullet's delivered cite this deploy's record and the row showing the action succeed" ;; esac
  case "$fl" in *"$LOCKED_TARGET"*) : ;; *) echo "LOCKED-TARGET: §5 prose does not make the cited row name the bullet's target, one row per target" ;; esac
  case "$fl" in *"$LOCKED_SHA"*) : ;; *) echo "LOCKED-SHA: §5 prose does not define this deploy as any roll of this sprint with the writing service's deployed sha named beside each cited row" ;; esac
  # The slot half stands down when the block heading is absent, which the LOCKED heading arm owns.
  if grep -qxF -- "F"$'\t'"$LOCKED_HEAD" <<<"$s5"; then
    case "$(locked_block <<<"$s5" | flat)" in *"$LOCKED_SHA_SLOT"*) : ;; *) echo "LOCKED-SHA: the Locked-Requirement Coverage block body carries no writing-service sha slot beside the row id" ;; esac
  fi
  case "$fl" in *"$LOCKED_INADMISSIBLE"*) : ;; *) echo "LOCKED-INADMISSIBLE: §5 prose does not exclude test-double, health-only, wrong-target, zero-activity and NOT_EVALUATED records" ;; esac
  case "$fl" in *"$LOCKED_EVIDENCE"*) : ;; *) echo "LOCKED-EVIDENCE: §5 prose does not name the artifact, constraint and decision kinds' evidence" ;; esac
  case "$fl" in *"$LOCKED_PARTIAL"*) : ;; *) echo "LOCKED-PARTIAL: §5 prose does not mark a part-delivered bullet partial, never delivered" ;; esac
  case "$fl" in *"$LOCKED_PARTIAL_PHASED"*) : ;; *) echo "LOCKED-PARTIAL-FORMS: §5 prose does not name the phased, operator-owned and undelivered clause forms of a partial line" ;; esac
  case "$fl" in *"$LOCKED_PHASED_CLAUSE"*) : ;; *) echo "LOCKED-PHASED-CLAUSE: §5 prose does not hold a partial line's phased clause to the plan's final checkpoint" ;; esac
  case "$fl" in *"$LOCKED_OPOWNED"*) : ;; *) echo "LOCKED-OPOWNED: §5 prose does not limit operator-owned to the operator's own unlabelled locked text" ;; esac
  case "$fl" in *"$LOCKED_PARTIAL_OWED"*) : ;; *) echo "LOCKED-PARTIAL-OWED: §5 prose does not make a partial bullet's undelivered clause owe its HARD_BLOCK" ;; esac
  case "$fl" in *"$LOCKED_PARTIAL_CARRY"*) : ;; *) echo "LOCKED-PARTIAL-CARRY: §5 prose does not carry a partial line's phased clauses forward" ;; esac
  case "$(sec6 "$f" | flat)" in *"$LOCKED_WAIT"*) : ;; *) echo "LOCKED-WAIT: §6 does not cite §5's rule that a generic validation reply is no disposition" ;; esac
  case "$(sec7 "$f" | flat)" in *"$LOCKED_ROUTE"*) : ;; *) echo "LOCKED-ROUTE: §7 does not hold the route to retro on §5's recorded dispositions" ;; esac
  # §5 DECISIONS FOR YOU / FOR YOUR INFORMATION. Four arms, one prefix each, so a defect fires one:
  # DECISIONS-BLOCK owns the Decisions heading, its order (after the Locked block when that block
  # is there -- LOCKED owns its absence -- and before FYI and Next Steps) and its body's badge and
  # consequence; DECISIONS-FYI stands down while BLOCK's order fails and otherwise owns the FYI
  # heading before Next Steps; DECISIONS-RULE reads §5 PROSE only; DECISIONS-WAIT reads §6.
  local ln dn fn nn db border=0
  ln="$(fpos "$LOCKED_HEAD" <<<"$s5")"; dn="$(fpos "$DEC_HEAD" <<<"$s5")"
  fn="$(fpos "$FYI_HEAD" <<<"$s5")";    nn="$(fpos '### Next Steps' <<<"$s5")"
  if [ "$dn" -eq 0 ]; then
    echo "DECISIONS-BLOCK: no '$DEC_HEAD' heading inside §5's fenced checkpoint template"
  else
    if [ "$ln" -gt 0 ] && [ "$dn" -lt "$ln" ]; then border=1; fi
    if [ "$fn" -gt 0 ] && [ "$dn" -gt "$fn" ]; then border=1; fi
    if [ "$nn" -gt 0 ] && [ "$dn" -gt "$nn" ]; then border=1; fi
    [ "$border" -eq 0 ] || echo "DECISIONS-BLOCK: '$DEC_HEAD' is not after the Locked-Requirement Coverage block and before For Your Information and Next Steps"
    db="$(decisions_block <<<"$s5")"
    grep -qF -- '(Recommended' <<<"$db" || echo "DECISIONS-BLOCK: '(Recommended' absent from the Decisions for You block body"
    grep -qF -- 'consequence' <<<"$db" || echo "DECISIONS-BLOCK: 'consequence' absent from the Decisions for You block body"
  fi
  if [ "$dn" -gt 0 ] && [ "$border" -eq 0 ]; then
    if [ "$fn" -eq 0 ] || [ "$nn" -eq 0 ] || [ "$fn" -gt "$nn" ]; then
      echo "DECISIONS-FYI: no '$FYI_HEAD' heading before '### Next Steps' in §5's fenced checkpoint template"
    fi
  fi
  grep -qE "^P"$'\t'"$DEC_LEAD_RE" <<<"$s5" || echo "DECISIONS-RULE: no paragraph in §5 prose opens with **Decisions for the operator.**"
  fl="$(grep "^P"$'\t' <<<"$s5" | cut -f2- | flat)"
  local IFS='|' ph
  for ph in $DEC_PHRASES; do
    case "$fl" in *"$ph"*) : ;; *) echo "DECISIONS-RULE: '$ph' absent from §5 prose" ;; esac
  done
  unset IFS
  fl="$(sec6 "$f" | flat)"
  case "$fl" in *"$DEC_WAIT_ANSWER"*) : ;; *) echo "DECISIONS-WAIT: §6 does not wait for an answer to each item under §5's Decisions for You" ;; esac
  case "$fl" in *"$DEC_WAIT_OVERRIDE"*) : ;; *) echo "DECISIONS-WAIT: §6 does not offer an override of each DECIDED_AUTONOMOUSLY entry under §5's For Your Information" ;; esac
  case "$fl" in *"$DEC_WAIT_OLD"*) echo "DECISIONS-WAIT: §6 still carries the old '$DEC_WAIT_OLD' item beside the new wait list" ;; *) : ;; esac
}

# --- the subject -------------------------------------------------------------
out="$(check "$STEP")"
RED_OK=""; [ -z "$COND" ] || RED_OK=" its pointer reaches the red-run items, whose fix loop dispatches dev;"
if [ -z "$out" ]; then
  ok "§3 defines all four fields, the transient definition, the in-run value, the loop routing and the one-live-mutation-per-run rule including operator-fired §2a operations;$RED_OK §4 names the Check 5 tokens; the checkpoint reports the split; §5's template carries the Locked-Requirement Coverage block with its status and disposition tokens and §5 prose withholds the checkpoint without a recorded disposition; §5's template carries Decisions for You (badged, with consequences) then For Your Information before Next Steps, §5 prose carries the any-source decisions rule and §6 waits on each decision and offers each override"
else
  while IFS= read -r l; do bad "$l"; done <<<"$out"
fi

# --- cwd invariance: the resolver keys on \$DIR, never on the process cwd ------
[ "${1:-}" = "--probe-only" ] && { [ "$fails" -eq 0 ] && exit 0; exit 1; }
if ( cd / && bash "$DIR/run.sh" --probe-only ) >/dev/null 2>&1; then
  ok "CWD: the fixture resolves its subject from / as well as from the repo root"
else
  bad "CWD: run from / the fixture could not resolve or pass its subject"
fi

# === the script: `smoke` classifies a first-run failure from the retry source the record names ====================
# IN PROCESS: deploy-validate-run.sh is loaded once (inproc_load; its column-0 guard returns after defining dvr_main) and
# every drive is inproc_run of dvr_main. The program itself starts only in the cells of cells.decl, one cli cell per
# distinct CLI outcome, each compared byte for byte with the in-process call on the same input. Every cell sets
# AI_DLC_PROJECT_ROOT and AI_DLC_STATE_DIR to this fixture's own world and asserts the printed RECORD: path is inside it.
# The expected bytes of the retry.xml path (arm d) are frozen text produced by the BASE script (origin/main before the
# --in-run-retry change) and are never produced by the script under test.
DVR=""
for cand in \
  "$DIR/../../scripts/deploy-validate-run.sh" \
  "$DIR/../../../scripts/ai-dlc/deploy-validate-run.sh"; do
  [ -f "$cand" ] && DVR="$cand" && break
done
if [ -z "$DVR" ]; then
  echo "deploy-validate-smoke-classification: SKIP the smoke script arms: deploy-validate-run.sh not found in either layout"
  . "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
  fx_dist_layout "$DIR" && { echo "FIXTURE BROKEN: deploy-validate-run.sh absent in the distribution layout" >&2; exit 2; }
else
DVR="$(cd "$(dirname "$DVR")" && pwd)/$(basename "$DVR")"
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a script with neither its `dvr_main() {` line nor the column-0 source guard
# predates the in-process wrap and reads SKIP through fx_skip_exit; exactly one half FAILs.
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
grep -q '^dvr_main() {$' "$DVR"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$DVR"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then
  echo "FIXTURE ERROR: cannot read $DVR (grep exit $_wd/$_wg), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
fi
case "$_wd$_wg" in
  00) ;;
  11) echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$DIR" ;;
  10) echo "  FAIL $DVR defines \`dvr_main() {\` but carries no column-0 source guard -- sourcing it would run dvr_main in this shell"; echo "FAIL: 1 of 1 assertions wrong."; exit 1 ;;
  *) echo "  FAIL $DVR carries the column-0 source guard but no \`dvr_main() {\` line -- a respelled subject this fixture cannot drive"; echo "FAIL: 1 of 1 assertions wrong."; exit 1 ;;
esac
echo "HERMETIC-CONSUMED $DVR"
. "$DIR/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$DIR/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$DIR/../lib/timed-stub.sh" || { echo "FIXTURE BROKEN: cannot source lib/timed-stub.sh" >&2; exit 2; }
. "$DIR/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
inproc_load "$DVR" || { echo "FIXTURE BROKEN: sourcing $DVR defined nothing" >&2; exit 2; }
declare -F dvr_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $DVR defined no dvr_main (the subject must be loadable)" >&2; exit 2; }
declare -F dvr_junit_id >/dev/null || { echo "FIXTURE BROKEN: sourcing $DVR defined no dvr_junit_id" >&2; exit 2; }

okf()  { local _m; printf -v _m "$@"; ok "$_m"; }
badf() { local _m; printf -v _m "$@"; bad "$_m"; }

W="$WORK/dvworld"; mkdir -p "$W" || { echo "FIXTURE BROKEN: cannot create $W" >&2; exit 2; }
EQ="$WORK/eq"; mkdir -p "$EQ"
HX='<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="pytest" errors="0" failures="F" skipped="0" tests="T">'
tc_ok()   { printf '<testcase classname="%s" name="%s" time="0.1" />' "$1" "$2"; }
tc_fail() { printf '<testcase classname="%s" name="%s" time="0.1"><failure message="boom">assert 0</failure></testcase>' "$1" "$2"; }
UA=server.test_live_smoke.TestUnifiedAnalysis
N200=test_unified_analysis_200_response
N4F=test_unified_analysis_diagnosis_has_four_factors
NSH=test_unified_analysis_response_shape
# first-a.xml: the graph shape, three failing TestUnifiedAnalysis testcases and one passing.
{ printf '%s' "$HX"; tc_ok server.test_live_smoke.TestHealth test_health; tc_fail "$UA" "$N200"; tc_fail "$UA" "$N4F"; tc_fail "$UA" "$NSH"
  printf '%s\n' '</testsuite></testsuites>'; } > "$W/first-a.xml"
PY="server/test_live_smoke.py::TestUnifiedAnalysis"
printf '%s\n' "$PY::$N200" "$PY::$N4F" "$PY::$NSH" "$PY::$N4F" > "$W/ids-all.txt"
printf '%s\n' "$PY::$N200" "$PY::$NSH" > "$W/ids-two.txt"
printf '%s\n' "$PY::test_not_run" > "$W/ids-unknown.txt"
printf '%s\n' "server/test_live_smoke.py::TestHealth::test_health" > "$W/ids-passing.txt"
# first2.xml, retry2.xml, retry3.xml: the retry.xml path (arm d) and the exact-id case.
{ printf '%s' "$HX"; tc_ok svc.TestA t_a; tc_fail svc.TestA t_b; tc_fail svc.TestA t_c; printf '%s\n' '</testsuite></testsuites>'; } > "$W/first2.xml"
{ printf '%s' "$HX"; tc_ok svc.TestA t_b; tc_fail svc.TestA t_c; printf '%s\n' '</testsuite></testsuites>'; } > "$W/retry2.xml"
{ printf '%s' "$HX"; tc_ok svc.TestA t_b; tc_ok svc.TestA t_c; printf '%s\n' '</testsuite></testsuites>'; } > "$W/retry3.xml"
printf '%s\n' "svc.TestA::t_b" > "$W/ids-exact.txt"

smk() { # <id> <args...>: the in-process answer -> $EQ/<id>.ip.{out,err,rc}
  local id="$1"; shift
  AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main smoke "$@" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err" </dev/null; echo "$?" > "$EQ/$id.ip.rc"
}
eqv() { # <id> <args...>: smk, then the program as a FXCELL=<id> start; true when stdout, stderr and exit agree byte for byte
  local id="$1"; shift
  smk "$id" "$@"
  AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output FXCELL="$id" bash "$DVR" smoke "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err" </dev/null; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
rc_of() { cat "$EQ/$1.ip.rc"; }
rec_inside() { # <id>: the printed RECORD: path is relative, climbs nowhere and names a file inside the world
  local p
  p="$(sed -n 's/^RECORD: //p' "$EQ/$1.ip.out")"
  [ -n "$p" ] || return 1
  case "$p" in /*|*..*) return 1 ;; esac
  [ -f "$W/$p" ]
}
rec_line() { grep -qxF -- "$2" "$EQ/$1.ip.out"; }

# --- arm a: in-run transient ---
TJ="$UA::$N200,$UA::$N4F,$UA::$NSH"
if eqv cli-transient 1 first-a.xml --in-run-retry ids-all.txt \
   && [ "$(rc_of cli-transient)" = 0 ] && rec_inside cli-transient \
   && rec_line cli-transient "first_run_failures: 3" \
   && rec_line cli-transient "transient_failures_cleared_on_retry: 3 $TJ cleared in in-run retry, same output" \
   && rec_line cli-transient "persistent_failures: none" && rec_line cli-transient "per_action_attribution: none"; then
  okf '%-18s three pytest nodeids (class included, one listed twice) are 3 transient in-run, no persistent, exit 0; the program answers as in process' "a-transient"
else badf '%-18s the in-run transient record is wrong or the program differs from the in-process call (rc=%s: %s)' "a-transient" "$(rc_of cli-transient)" "$(cat "$EQ/cli-transient.ip.out" "$EQ/cli-transient.ip.err")"; fi
if eqv cli-partial 2 first-a.xml --in-run-retry ids-two.txt \
   && [ "$(rc_of cli-partial)" = 1 ] && rec_inside cli-partial \
   && rec_line cli-partial "first_run_failures: 3" \
   && rec_line cli-partial "transient_failures_cleared_on_retry: 2 $UA::$N200,$UA::$NSH cleared in in-run retry, same output" \
   && rec_line cli-partial "persistent_failures: $UA::$N4F" && grep -qxF "RED smoke: 1 persistent failure(s) enter the fix loop" "$EQ/cli-partial.ip.out"; then
  okf '%-18s two listed ids are transient, the unlisted failure stays persistent, exit 1; the program answers as in process' "a-partial"
else badf '%-18s the partial in-run record is wrong or the program differs from the in-process call (rc=%s: %s)' "a-partial" "$(rc_of cli-partial)" "$(cat "$EQ/cli-partial.ip.out" "$EQ/cli-partial.ip.err")"; fi
smk a-exact 3 first2.xml --in-run-retry ids-exact.txt
if [ "$(rc_of a-exact)" = 1 ] && rec_inside a-exact \
   && rec_line a-exact "transient_failures_cleared_on_retry: 1 svc.TestA::t_b cleared in in-run retry, same output" \
   && rec_line a-exact "persistent_failures: svc.TestA::t_c"; then
  okf '%-18s an id already in junit form is accepted as written' "a-exact"
else badf '%-18s a junit-form id was not accepted as written (rc=%s: %s)' "a-exact" "$(rc_of a-exact)" "$(cat "$EQ/a-exact.ip.out" "$EQ/a-exact.ip.err")"; fi
mj="$(inproc_run "$DVR" dvr_junit_id 'pkg/test_m.py::Outer::Inner::test_z[a/b-1]')"
mj2="$(inproc_run "$DVR" dvr_junit_id 'server/test_live_smoke.py::TestUnifiedAnalysis::test_x')"
if [ "$mj" = 'pkg.test_m.Outer.Inner::test_z[a/b-1]' ] && [ "$mj2" = 'server.test_live_smoke.TestUnifiedAnalysis::test_x' ]; then
  okf '%-18s the nodeid mangle: nested classes join with a dot, parameters stay verbatim' "a-mangle"
else badf '%-18s the nodeid mangle answered [%s] and [%s]' "a-mangle" "$mj" "$mj2"; fi

# --- arm b: an id that is not a first-run failure ---
if eqv cli-unknown 4 first-a.xml --in-run-retry ids-unknown.txt \
   && [ "$(rc_of cli-unknown)" = 2 ] \
   && grep -qF "in-run-retry id '$PY::test_not_run' is not a first-run failure" "$EQ/cli-unknown.ip.err" \
   && [ ! -e "$W/_bmad-output/implementation-artifacts/s4/smoke-record.txt" ] && [ -f "$W/_bmad-output/implementation-artifacts/s1/smoke-record.txt" ]; then
  okf '%-18s an id outside the first-run failures exits 2 naming it and writes no record; the program answers as in process' "b-unknown"
else badf '%-18s the unknown id was not refused with exit 2 naming it (rc=%s: %s)' "b-unknown" "$(rc_of cli-unknown)" "$(cat "$EQ/cli-unknown.ip.err")"; fi
smk b-passing 5 first-a.xml --in-run-retry ids-passing.txt
if [ "$(rc_of b-passing)" = 2 ] && grep -qF "is not a first-run failure" "$EQ/b-passing.ip.err"; then
  okf '%-18s the id of a testcase that passed in the first run exits 2' "b-passing"
else badf '%-18s a passing testcase id was not refused (rc=%s)' "b-passing" "$(rc_of b-passing)"; fi

# --- arm c: two retry sources ---
if eqv cli-both 6 first-a.xml retry2.xml --in-run-retry ids-all.txt --no-action \
   && [ "$(rc_of cli-both)" = 2 ] && grep -qF "two retry sources for one record" "$EQ/cli-both.ip.err" \
   && [ ! -e "$W/_bmad-output/implementation-artifacts/s6/smoke-record.txt" ]; then
  okf '%-18s a <retry.xml> and --in-run-retry together exit 2 and write no record; the program answers as in process' "c-both"
else badf '%-18s both retry sources were not refused with exit 2 (rc=%s: %s)' "c-both" "$(rc_of cli-both)" "$(cat "$EQ/cli-both.ip.err")"; fi

# --- arm d: the old path, expected bytes frozen from the base script ---
cat > "$EQ/d1.exp" <<'EOF'
first_run_failures: 2
transient_failures_cleared_on_retry: 1 svc.TestA::t_b cleared in retry2.xml
persistent_failures: svc.TestA::t_c
per_action_attribution: none
RECORD: _bmad-output/implementation-artifacts/s7/smoke-record.txt
SMOKE: examined 3 testcase(s) in first2.xml
RED smoke: 1 persistent failure(s) enter the fix loop
EOF
cat > "$EQ/d2.exp" <<'EOF'
first_run_failures: 2
transient_failures_cleared_on_retry: 0 none none
persistent_failures: svc.TestA::t_b,svc.TestA::t_c
per_action_attribution: none
RECORD: _bmad-output/implementation-artifacts/s7/smoke-record.txt
SMOKE: examined 3 testcase(s) in first2.xml
RED smoke: 2 persistent failure(s) enter the fix loop
EOF
cat > "$EQ/d3.exp" <<'EOF'
first_run_failures: 2
transient_failures_cleared_on_retry: 2 svc.TestA::t_b,svc.TestA::t_c cleared in retry3.xml
persistent_failures: none
per_action_attribution: none
RECORD: _bmad-output/implementation-artifacts/s7/smoke-record.txt
SMOKE: examined 3 testcase(s) in first2.xml
EOF
if eqv cli-old 7 first2.xml retry2.xml --no-action \
   && [ "$(rc_of cli-old)" = 1 ] && cmp -s "$EQ/cli-old.ip.out" "$EQ/d1.exp" && [ ! -s "$EQ/cli-old.ip.err" ] && rec_inside cli-old; then
  okf '%-18s retry.xml plus --no-action: one transient, one persistent, byte-identical to the base script (exit 1); the program answers as in process' "d-retry-xml"
else badf '%-18s the retry.xml record differs from the base bytes (rc=%s: %s)' "d-retry-xml" "$(rc_of cli-old)" "$(cat "$EQ/cli-old.ip.out" "$EQ/cli-old.ip.err")"; fi
smk d-none 7 first2.xml
if [ "$(rc_of d-none)" = 1 ] && cmp -s "$EQ/d-none.ip.out" "$EQ/d2.exp" && [ ! -s "$EQ/d-none.ip.err" ] && rec_inside d-none; then
  okf '%-18s no retry source: both failures persistent, byte-identical to the base script (exit 1)' "d-none"
else badf '%-18s the no-retry record differs from the base bytes (rc=%s: %s)' "d-none" "$(rc_of d-none)" "$(cat "$EQ/d-none.ip.out" "$EQ/d-none.ip.err")"; fi
smk d-allclear 7 first2.xml retry3.xml --no-action
if [ "$(rc_of d-allclear)" = 0 ] && cmp -s "$EQ/d-allclear.ip.out" "$EQ/d3.exp" && [ ! -s "$EQ/d-allclear.ip.err" ] && rec_inside d-allclear; then
  okf '%-18s retry.xml clearing every failure: two transient, none persistent, byte-identical to the base script (exit 0)' "d-allclear"
else badf '%-18s the all-cleared record differs from the base bytes (rc=%s: %s)' "d-allclear" "$(rc_of d-allclear)" "$(cat "$EQ/d-allclear.ip.out" "$EQ/d-allclear.ip.err")"; fi

# --- arm e: `quiet` reads zero attempts as NOT_EVALUATED, attempts with no event as FAIL, an event as PASS ---
AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main quiet 0 none > "$EQ/q0.ip.out" 2> "$EQ/q0.ip.err" </dev/null; echo "$?" > "$EQ/q0.ip.rc"
AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output FXCELL=cli-quiet bash "$DVR" quiet 0 none > "$EQ/q0.cl.out" 2> "$EQ/q0.cl.err" </dev/null; echo "$?" > "$EQ/q0.cl.rc"
if [ "$(cat "$EQ/q0.ip.rc")" = 1 ] && grep -q '^NOT_EVALUATED function-verification:' "$EQ/q0.ip.out" && ! grep -q '^FAIL' "$EQ/q0.ip.out" \
   && cmp -s "$EQ/q0.ip.out" "$EQ/q0.cl.out" && cmp -s "$EQ/q0.ip.err" "$EQ/q0.cl.err" && cmp -s "$EQ/q0.ip.rc" "$EQ/q0.cl.rc"; then
  okf '%-18s zero attempts and no event print NOT_EVALUATED function-verification and no FAIL line, exit 1; the program answers as in process' "e-quiet-zero"
else badf '%-18s the zero-attempt window did not read NOT_EVALUATED with exit 1 (rc=%s: %s)' "e-quiet-zero" "$(cat "$EQ/q0.ip.rc")" "$(cat "$EQ/q0.ip.out")"; fi
q3="$(AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main quiet 3 none 2>&1)"; q3rc=$?
if [ "$q3rc" = 1 ] && grep -q '^FAIL function-verification: 3 attempt(s)' <<<"$q3" && ! grep -q '^NOT_EVALUATED' <<<"$q3"; then
  okf '%-18s attempts with no controlled event print FAIL function-verification naming the count, exit 1' "e-quiet-fail"
else badf '%-18s attempts with no event did not read FAIL with exit 1 (rc=%s: %s)' "e-quiet-fail" "$q3rc" "$q3"; fi
q1="$(AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main quiet 3 ev-1 2>&1)"; q1rc=$?
if [ "$q1rc" = 0 ] && grep -q '^PASS function-verification:' <<<"$q1"; then
  okf '%-18s a controlled event prints PASS function-verification, exit 0' "e-quiet-pass"
else badf '%-18s a controlled event did not read PASS with exit 0 (rc=%s: %s)' "e-quiet-pass" "$q1rc" "$q1"; fi
# --- arm g world: the gate log's discharge rows (§4b), seeded in $W before arm f so f's pvc run also renders the tally ---
# Per arm one offender and one near-miss one property apart; the discriminating rows are never the first row.
GL="$W/_bmad-output/implementation-artifacts/gate-log.md"
DR='unit=u at=2026-01-01T00:00:00Z epoch=1 cmd -> out'
mkdir -p "$W/_bmad-output/implementation-artifacts/s21" "$W/docs/escalations"
{ printf '%s\n' '### deploy-validate 4b' '' 'deferred_ac_discharge:' '```'
  printf '%s\n' "discharge: s-a AC1 $DR GREEN" '```'
  printf '%s\n' "discharge: s-a AC2 $DR PASSED" "discharge: s-a AC3 $DR NOT-YET-DUE"
  printf '%s\n' "FAIL literal: LIT_GONE (correct the predicate old -> new, or re-defer)"
  printf '%s\n' "discharge: s-b AC1 $DR reread; old -> new: the clause is read as something else GREEN"
  printf '%s\n' "discharge: s-b AC2 $DR old -> new: LIT_GONE -> LIT_NEW GREEN"
  printf '%s\n' "discharge: s-b AC3 $DR reread; old -> new: a ruling rewrite GREEN" "discharge: s-b AC3 $DR FAIL"
  printf '%s\n' "discharge: s-c AC1 $DR WAIVED-BY-RULING ESC-ONE" "discharge: s-c AC10 $DR WAIVED-BY-RULING ESC-ONE"
  printf '%s\n' "  - discharge: s-z AC9 $DR GREEN"; } > "$GL"
{ printf '%s\n' '# Pending' '' '### [ESC-ONE] [lead] - RESOLVED' '**Operator authorization:** "accept" naming s-c AC10' 'Lead note: no line here is an Operator authorization: naming s-c AC1.' ''
  printf '%s\n' '### [ESC-TWO] [lead] - RESOLVED' '**Operator authorization:** "accept" naming s-c AC1'; } > "$W/docs/escalations/pending.md"
gl_ln() { awk -v p="$1" '$0 ~ p { print NR; exit }' "$GL"; }
LW10="$(gl_ln 's-c AC10 ')"; LW1="$(gl_ln 's-c AC1 ')"; LG="$(gl_ln 's-a AC3 ')"
{ printf '%s\n' '## Production Validation Checkpoint' '### Escalation Log' "- ESC-ONE: delivered gate-log:$LW1" '### Locked-Requirement Coverage'
  printf '%s\n' "- LR-1: operation -- partial -- delivered: rows gate-log:$LG, $LW10; descoped: gate-log:$LW1" \
    "- LR-2: operation -- delivered: gate-log:$LW10; partial: gate-log:$LW1"; } \
  > "$W/_bmad-output/implementation-artifacts/s21/production-validation-checkpoint.md"
dch() { # <id> <args...>: one in-process discharge run -> $EQ/<id>.{out,rc}
  local id="$1"; shift
  AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main discharge "$@" > "$EQ/$id.out" 2>&1 </dev/null; echo "$?" > "$EQ/$id.rc"
}
dch g-main 21 --checkpoint
gh() { grep -qxF -- "$1" "$EQ/g-main.out"; }
gf() { grep -q -- "^FAIL discharge $1 line=$2:" "$EQ/g-main.out"; }
if [ "$(cat "$EQ/g-main.rc")" = 1 ] && gh "rows=9 distinct=8" && gh "KEY s-a AC1 GREEN line=5" \
   && gh "KEY s-c AC10 WAIVED-BY-RULING ESC-ONE line=$LW10" && gh "KEY s-b AC3 FAIL line=$(gl_ln 's-b AC3 .* FAIL$')" \
   && gh "GREEN=3 FAIL=1 NOT-YET-DUE=1 WAIVED-BY-RULING=2"; then
  okf '%-18s a fenced row counts, the latest row per (story, AC) governs, WAIVED-BY-RULING <id> is one two-token verdict, the tally sums the governing rows' "g-parse"
else badf '%-18s the discharge parse is wrong (rc=%s: %s)' "g-parse" "$(cat "$EQ/g-main.rc")" "$(cat "$EQ/g-main.out")"; fi
if gf 'verdict s-a AC2' 7 && ! grep -q '^FAIL discharge verdict s-a AC3 ' "$EQ/g-main.out"; then
  okf '%-18s an unknown trailing verdict FAILs; NOT-YET-DUE does not' "g-verdict"
else badf '%-18s the verdict arm is wrong: %s' "g-verdict" "$(cat "$EQ/g-main.out")"; fi
if gf 'correction s-b AC1' "$(gl_ln 's-b AC1 ')" && ! grep -q '^FAIL discharge correction s-b AC[23] ' "$EQ/g-main.out"; then
  okf '%-18s a GREEN old -> new quoting no FAIL literal FAILs; one quoting the FAIL literal, and one superseded by a FAIL row, do not' "g-correction"
else badf '%-18s the correction arm is wrong: %s' "g-correction" "$(cat "$EQ/g-main.out")"; fi
if gf 'waiver s-c AC1' "$LW1" && ! grep -q '^FAIL discharge waiver s-c AC10 ' "$EQ/g-main.out"; then
  okf '%-18s a waiver whose entry authorizes AC10 only FAILs AC1 (AC1 named in another entry, or in a prose line mentioning the field mid-line, does not count) and passes AC10' "g-waiver"
else badf '%-18s the waiver arm is wrong: %s' "g-waiver" "$(cat "$EQ/g-main.out")"; fi
if gf 'delivered-cites-waiver s-c AC10' "$LW10" && ! grep -q '^FAIL discharge delivered-cites-waiver s-c AC1 ' "$EQ/g-main.out" \
   && ! grep -q "^FAIL discharge delivered-cites-waiver s-a " "$EQ/g-main.out"; then
  okf '%-18s a delivered clause citing a WAIVED row FAILs; a descoped or partial clause and the Escalation Log citing one, and a delivered NOT-YET-DUE cite, do not' "g-delivered"
else badf '%-18s the delivered-cites-waiver arm is wrong: %s' "g-delivered" "$(cat "$EQ/g-main.out")"; fi
if gf 'unparsed - -' "$(gl_ln '  - discharge: s-z')" && ! grep -q '^FAIL discharge unparsed - - line=3:' "$EQ/g-main.out"; then
  okf '%-18s a row-shaped line outside the grammar FAILs in a log with rows; the deferred_ac_discharge: heading does not' "g-unparsed"
else badf '%-18s the unparsed arm is wrong: %s' "g-unparsed" "$(cat "$EQ/g-main.out")"; fi
dch g-nocp 22 --checkpoint
if [ "$(cat "$EQ/g-nocp.rc")" = 1 ] && grep -q '^FAIL discharge checkpoint - - line=0: .*s22/production-validation-checkpoint.md is absent' "$EQ/g-nocp.out"; then
  okf '%-18s --checkpoint with no checkpoint file FAILs, exit 1' "g-cp-absent"
else badf '%-18s a missing checkpoint did not FAIL (rc=%s: %s)' "g-cp-absent" "$(cat "$EQ/g-nocp.rc")" "$(cat "$EQ/g-nocp.out")"; fi
W0="$WORK/dvworld0"; mkdir -p "$W0/_bmad-output/implementation-artifacts"
printf '%s\n' 'deferred_ac_discharge:' "  - discharge: 1.1 AC1 $DR OWED-AT-PRESS" "  - discharge: 1.2 AC3 $DR NOT-DUE" > "$W0/_bmad-output/implementation-artifacts/gate-log.md"
AI_DLC_PROJECT_ROOT="$W0" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main discharge 5 --checkpoint > "$EQ/g-skip.out" 2>&1 </dev/null; echo "$?" > "$EQ/g-skip.rc"
if [ "$(cat "$EQ/g-skip.rc")" = 0 ] && grep -qxF "SKIP discharge: 0 rows in grammar, 2 unparsed" "$EQ/g-skip.out" && ! grep -q '^FAIL' "$EQ/g-skip.out"; then
  okf '%-18s a pre-grammar log (indented rows only) SKIPs with exit 0, before the checkpoint is asked for' "g-skip"
else badf '%-18s the pre-grammar log did not SKIP (rc=%s: %s)' "g-skip" "$(cat "$EQ/g-skip.rc")" "$(cat "$EQ/g-skip.out")"; fi
# not-yet-due world: AC1 offender; AC2 superseded by a later GREEN; AC3 records its item-2 CO id; AC4's CO-id row keys
# (story, CO id) and never supersedes AC4; a row against an earlier sprint's CO id is no owed AC.
W2="$WORK/dvworld2"; mkdir -p "$W2/_bmad-output/implementation-artifacts/s23"
{ printf '%s\n' 'deferred_ac_discharge:' "discharge: s-n AC1 $DR NOT-YET-DUE" "discharge: s-n AC2 $DR NOT-YET-DUE"
  printf '%s\n' "discharge: s-n AC3 $DR precondition unmet; item 2 filed CO-S23-N-AC3-WAIT NOT-YET-DUE" "discharge: s-n AC4 $DR NOT-YET-DUE"
  printf '%s\n' "discharge: s-n CO-S23-N-AC4-WAIT $DR GREEN" "discharge: s-n CO-S9-OLD $DR NOT-YET-DUE" "discharge: s-n AC2 $DR GREEN"; } \
  > "$W2/_bmad-output/implementation-artifacts/gate-log.md"
printf '%s\n' '## Production Validation Checkpoint' > "$W2/_bmad-output/implementation-artifacts/s23/production-validation-checkpoint.md"
for m in ck pl; do
  ckf=--checkpoint; [ "$m" = ck ] || ckf=
  AI_DLC_PROJECT_ROOT="$W2" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main discharge 23 $ckf > "$EQ/g-nyd-$m.out" 2>&1 </dev/null; echo "$?" > "$EQ/g-nyd-$m.rc"
done
nyd="$(grep -c '^FAIL discharge not-yet-due ' "$EQ/g-nyd-ck.out")" || nyd=0
if [ "$(cat "$EQ/g-nyd-ck.rc")" = 1 ] && [ "$nyd" = 2 ] && grep -q '^FAIL discharge not-yet-due s-n AC1 line=2:' "$EQ/g-nyd-ck.out" \
   && grep -q '^FAIL discharge not-yet-due s-n AC4 line=5:' "$EQ/g-nyd-ck.out"; then
  okf '%-18s --checkpoint FAILs a governing NOT-YET-DUE with no item-2 CO id (and one whose CO-id row only follows it); a later GREEN, a CO-S<N>- id on the row, and a row against an earlier CO id do not' "g-not-yet-due"
else badf '%-18s the not-yet-due arm is wrong (rc=%s: %s)' "g-not-yet-due" "$(cat "$EQ/g-nyd-ck.rc")" "$(cat "$EQ/g-nyd-ck.out")"; fi
if [ "$(cat "$EQ/g-nyd-pl.rc")" = 0 ] && grep -qxF 'GREEN=2 FAIL=0 NOT-YET-DUE=4 WAIVED-BY-RULING=0' "$EQ/g-nyd-pl.out" && ! grep -q '^FAIL' "$EQ/g-nyd-pl.out"; then
  okf '%-18s plain discharge (the §4b call) leaves the same NOT-YET-DUE rows quiet, exit 0' "g-nyd-plain"
else badf '%-18s plain discharge failed on NOT-YET-DUE rows (rc=%s: %s)' "g-nyd-plain" "$(cat "$EQ/g-nyd-pl.rc")" "$(cat "$EQ/g-nyd-pl.out")"; fi

# timed-waiver world: a waiver row whose entry carries a timed decision in place of the quote.
W3="$WORK/dvworld3"; mkdir -p "$W3/_bmad-output/implementation-artifacts" "$W3/docs/escalations" "$W3/bin"
cp "$DVR" "$W3/bin/deploy-validate-run.sh"; timed_answer "$W3/bin"
printf '%s\n' 'deferred_ac_discharge:' "discharge: s-t AC1 $DR WAIVED-BY-RULING ESC-T" > "$W3/_bmad-output/implementation-artifacts/gate-log.md"
printf '%s\n' '## [ESC-T] [lead] - x' '**Status:** OVERRIDDEN' '**Timed decision:** DP-31-1' > "$W3/docs/escalations/pending.md"
for m in "yes s-t AC1" "no s-t AC2"; do
  ( INPROC_LOADED="$DVR"; AI_DLC_PROJECT_ROOT="$W3" AI_DLC_STATE_DIR=_bmad-output STUB_RELEASES="DP-31-1 --release WAIVE ${m#* }" inproc_run "$W3/bin/deploy-validate-run.sh" dvr_main discharge 31 ) \
    > "$EQ/g-timed-${m%% *}.out" 2>&1 </dev/null; echo "$?" > "$EQ/g-timed-${m%% *}.rc"
done
if [ "$(cat "$EQ/g-timed-yes.rc")" = 0 ] && grep -q '^KEY s-t AC1 WAIVED-BY-RULING ' "$EQ/g-timed-yes.out" \
   && [ "$(cat "$EQ/g-timed-no.rc")" = 1 ] && grep -q '^FAIL discharge waiver s-t AC1 .*DP-31-1' "$EQ/g-timed-no.out"; then
  okf '%-18s a waiver whose timed decision releases this story and AC is met; one released for another AC FAILs by the decision id' "g-timed"
else badf '%-18s the timed waiver is wrong (yes rc=%s: %s / no rc=%s: %s)' "g-timed" "$(cat "$EQ/g-timed-yes.rc")" "$(cat "$EQ/g-timed-yes.out")" "$(cat "$EQ/g-timed-no.rc")" "$(cat "$EQ/g-timed-no.out")"; fi

# route world: step 7 writes the snapshot only for a released checkpoint; retro-close.sh asks `routed` the same question.
for b in snapshot-update.sh timed-decision.sh; do
  printf '%s\n' '#!/bin/bash' 'case "$1" in arm) echo "TIMED-ARM: ${STUB_ARM:-OK}"; [ -z "${STUB_ARM:-}" ]; exit ;; --set) echo "$2 $3" >> "$RT_LOG"; exit 0 ;; esac' > "$W3/bin/$b"
done
printf '%s\n' 'case "$*" in "verify ${STUB_RELEASES:-none}") echo "MATCH a b c"; exit 0 ;; esac; echo "TIMED-UNBOUND $*"; exit 2' >> "$W3/bin/timed-decision.sh"
# td_entries, which deploy-validate-run.sh loads, is the real reader's answer; STUB_ENTRIES=cut is a reader that prints one entry's heading, no closing `Z`, and succeeds.
{ sed -n 1p "$W3/bin/timed-decision.sh"; printf 'td_entries() { [ "${STUB_ENTRIES:-}" != cut ] || { echo "H 2999-01-01T00:00:00Z -- (typed)"; return 0; }; . "%s" && td_entries "$1"; }\n[ "${BASH_SOURCE[0]}" = "$0" ] || return 0\n' "${DVR%/*}/timed-decision.sh"
  sed 1d "$W3/bin/timed-decision.sh"; } > "$W3/td.new" && cp "$W3/td.new" "$W3/bin/timed-decision.sh"
cp "${DVR%/*}/file-mtime.sh" "$W3/bin/"
mkdir -p "$W3/_bmad-output/implementation-artifacts/s31"; : > "$W3/_bmad-output/implementation-artifacts/s31/production-validation-checkpoint.md"
rt_entry() { # <stamp> <body> [<count>] -> one entry as ai-dlc-pause.sh writes it (ASCII bodies; the reader never checks the SHA256 line)
  printf '## %s -- (typed)\n- Session: s-1\n- Bytes: %s\n- SHA256: 0\n\n```text\n%s\n```\n\n' "$1" "${3:-${#2}}" "$2"
}
# 2999-01-02 types a heading line; 2999-01-03 quotes whole an entry the file does not hold (2999-01-04), then the 2999-01-01 one; 2999-01-05's count is wrong.
# 2999-01-06 is a blank line and the whole 2999-01-02 entry, nothing else; 2999-01-07 is the same quote and one typed word.
{ printf '%s\n' '# Operator Requests' '' '---' ''
  rt_entry 2001-01-01T00:00:00Z validated; rt_entry 2026-12-01T10:00:01Z 'validated: early'; rt_entry 2999-01-01T00:00:00Z 'validated: go on'
  rt_entry 2999-01-02T00:00:00Z $'All good.\n\n## Open problems\nNOT yet: the login page is broken'
  rt_entry 2999-01-03T00:00:00Z "I wrote this before:"$'\n\n'"$(rt_entry 2999-01-04T00:00:00Z validated; rt_entry 2999-01-01T00:00:00Z 'validated: go on')"$'\n\n'"NOT now: fix the export first"
  q="$(rt_entry 2999-01-02T00:00:00Z $'All good.\n\n## Open problems\nNOT yet: the login page is broken')"
  rt_entry 2999-01-06T00:00:00Z $'\n'"$q"; rt_entry 2999-01-07T00:00:00Z $'\n'"$q"$'\n\nagreed'
  rt_entry 2999-01-05T00:00:00Z 'validated: half' 900; } > "$W3/_bmad-output/operator-requests-history.md"
printf '%s\n' '## [checkpoint DP-31-7] [lead] - 2026-12-01T10:00:00Z' '**Decision/Question:** source: recommendation, ROUTE retro S31' '**Veto window:** open - DP-31-7' > "$W3/docs/escalations/pending.md"
rt() { # <cell> <what the stub releases> <args...> -> $EQ/<cell>.{out,rc,set}
  local c="$1" r="$2"; shift 2; : > "$EQ/$c.set"
  ( INPROC_LOADED="$DVR"; AI_DLC_PROJECT_ROOT="$W3" AI_DLC_STATE_DIR=_bmad-output RT_LOG="$EQ/$c.set" STUB_RELEASES="$r" inproc_run "$W3/bin/deploy-validate-run.sh" dvr_main "$@" ) > "$EQ/$c.out" 2>&1 </dev/null; echo "$?" > "$EQ/$c.rc"
}
rt_is() { # <cell> <rc> <snapshot writes> <text> <what it shows> [<text that must not be printed>]
  local n; n="$(grep -c . "$EQ/$1.set")" || n=0
  if [ "$(cat "$EQ/$1.rc")" = "$2" ] && [ "$n" = "$3" ] && grep -qF -- "$4" "$EQ/$1.out" && { [ -z "${6:-}" ] || ! grep -qF -- "$6" "$EQ/$1.out"; }; then okf '%-18s %s' "$1" "$5"
  else badf '%-18s rc=%s writes=%s: %s' "$1" "$(cat "$EQ/$1.rc")" "$n" "$(cat "$EQ/$1.out")"; fi
}
RT_OK="DP-31-7 --closed --release ROUTE retro S31"
rt g-routed-open "" routed 31;                 rt_is g-routed-open 1 0 "DP-31-7, the checkpoint decision of S31, is neither released nor answered" "an open checkpoint decision holds the retro merge"
rt g-route-dp "$RT_OK" route retro 31 DP-31-7; rt_is g-route-dp 0 2 "released by timed decision DP-31-7" "a released decision routes, two snapshot writes"
rt g-route-other "$RT_OK" route next 31 DP-31-7; rt_is g-route-other 1 0 "does not release ROUTE next S31" "the same decision does not route to the other step, nothing written"
STUB_ARM=FAIL rt g-route-arm "$RT_OK" route retro 31 DP-31-7; rt_is g-route-arm 1 0 "ROUTE: HARD_BLOCK arm" "an undated irreversible decision stops the route"
rt g-route-old "" route retro 31 --operator-reply "2001-01-01T00:00:00Z -- (typed)"; rt_is g-route-old 1 0 "is not later than the checkpoint (2026-12-01T10:00:00Z)" "a message older than the checkpoint is not a reply to it"
rt g-route-none "" route retro 31 --operator-reply "2999-01-01T00:00:01Z -- (typed)"; rt_is g-route-none 1 0 "holds no message headed" "a heading the history does not hold is refused"
rt g-route-reply "" route retro 31 --operator-reply "2999-01-01T00:00:00Z -- (typed)"; rt_is g-route-reply 0 2 "  validated: go on" "a later message routes and its body is printed, with nothing of a later message that quotes it" "NOT now"
rt g-route-heading "" route next 31 --operator-reply "2999-01-02T00:00:00Z -- (typed)"; rt_is g-route-heading 0 2 "  NOT yet: the login page is broken" "a reply is printed past a heading line the operator typed in it"
rt g-route-tail "" route next 31 --operator-reply "2999-01-03T00:00:00Z -- (typed)"; rt_is g-route-tail 0 2 "  NOT now: fix the export first" "a reply is printed past the whole entries quoted in it"
rt g-route-quoted "" route retro 31 --operator-reply "2999-01-04T00:00:00Z -- (typed)"; rt_is g-route-quoted 1 0 "holds no message headed" "a heading that exists only as quoted text is no message"
rt g-route-malformed "" route retro 31 --operator-reply "2999-01-05T00:00:00Z -- (typed)"; rt_is g-route-malformed 1 0 "is malformed, so its text may be cut" "an entry whose count does not end at its fence is refused"
for m in retro next; do
  rt g-route-quoteonly-$m "" route $m 31 --operator-reply "2999-01-06T00:00:00Z -- (typed)"; rt_is g-route-quoteonly-$m 1 0 "ROUTE: HARD_BLOCK reply — that message only quotes an earlier entry" "route $m refuses a message that is only a quoted earlier entry" "NOT yet"
done
rt g-route-quoteword "" route next 31 --operator-reply "2999-01-07T00:00:00Z -- (typed)"; rt_is g-route-quoteword 0 2 "  agreed" "the same quote with one typed word routes, and only the typed word is printed" "NOT yet"
STUB_ENTRIES=cut rt g-route-reader "" route retro 31 --operator-reply "2999-01-01T00:00:00Z -- (typed)"; rt_is g-route-reader 1 0 "ROUTE: HARD_BLOCK reader" "a reader that stops before the end of the file refuses, though it listed the message"
cp "$W3/docs/escalations/pending.md" "$W3/pend.keep"; sed 's/^\*\*Operator reply:.*/**Operator reply:** 2001-01-01T00:00:00Z -- (typed)/' "$W3/pend.keep" > "$W3/docs/escalations/pending.md"
rt g-routed-old "" routed 31;                  rt_is g-routed-old 1 0 "is not later than the checkpoint (2026-12-01T10:00:00Z)" "a reply line naming a message older than the checkpoint answers nothing"
sed 's/^\*\*Operator reply:.*/**Operator reply:** 2026-12-01T10:00:01Z -- (typed)/' "$W3/pend.keep" > "$W3/docs/escalations/pending.md"
rt g-routed-touched "" routed 31;              rt_is g-routed-touched 0 0 "answered by the operator's message 2026-12-01T10:00:01Z" "one second after the decision was filed is later, though the checkpoint file was written since"
sed 's/^\*\*Operator reply:.*/**Operator reply:** 2999-01-04T00:00:00Z -- (typed)/' "$W3/pend.keep" > "$W3/docs/escalations/pending.md"
rt g-routed-quoted "" routed 31;               rt_is g-routed-quoted 1 0 "is neither released nor answered" "a reply line naming a heading that is only quoted text answers nothing"
sed 's/^\*\*Operator reply:.*/**Operator reply:** 2999-01-05T00:00:00Z -- (typed)/' "$W3/pend.keep" > "$W3/docs/escalations/pending.md"
rt g-routed-malformed "" routed 31;            rt_is g-routed-malformed 0 0 "answered by the operator's message 2999-01-05T00:00:00Z" "a recorded reply whose entry reads malformed is still the operator's message"
sed 's/^\*\*Operator reply:.*/**Operator reply:** 2999-01-06T00:00:00Z -- (typed)/' "$W3/pend.keep" > "$W3/docs/escalations/pending.md"
rt g-routed-quoteonly "" routed 31;            rt_is g-routed-quoteonly 0 0 "answered by the operator's message 2999-01-06T00:00:00Z" "a reply already recorded stays answered though its entry only quotes"
cp "$W3/pend.keep" "$W3/docs/escalations/pending.md"
STUB_ENTRIES=cut rt g-routed-reader "$RT_OK" routed 31; rt_is g-routed-reader 1 0 "ROUTED: HARD_BLOCK reader" "a reader that stops before the end of the file holds the retro merge, a released decision beside it or not"
rt g-routed-reply "" routed 31;                rt_is g-routed-reply 0 0 "answered by the operator's message 2999-01-01T00:00:00Z" "the reply route recorded answers the retro merge"

# --- arm f: `pvc` renders the layer-entry audit record into the Deployment block; twins one property apart ---
mkdir -p "$W/_bmad-output/implementation-artifacts/s11"
printf '%s\n' "exit 1" "validate-layer-entries: 1 error, 0 warnings" "ERROR extensions/x.md: bad entry" > "$W/_bmad-output/implementation-artifacts/s11/layer-entry-audit.txt"
AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main pvc 11 > "$EQ/f-present.out" 2> "$EQ/f-present.err" </dev/null
AI_DLC_PROJECT_ROOT="$W" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main pvc 12 > "$EQ/f-absent.out" 2> "$EQ/f-absent.err" </dev/null
if grep -qxF -- "- Layer-entry audit: exit 1 | validate-layer-entries: 1 error, 0 warnings | ERROR extensions/x.md: bad entry" "$EQ/f-present.out" \
   && ! grep -qF -- "Layer-entry audit: not run" "$EQ/f-present.out" \
   && grep -qxF -- "- Layer-entry audit: not run" "$EQ/f-absent.out"; then
  okf '%-18s pvc prints the layer-entry audit record on the Deployment block, and "not run" when the record is absent' "f-pvc-layer"
else badf '%-18s pvc did not render the layer-entry audit line (present: %s; absent: %s)' "f-pvc-layer" "$(cat "$EQ/f-present.out")" "$(cat "$EQ/f-absent.out")"; fi
if grep -qxF -- "- Deferred-AC discharge: rows=9 distinct=8; GREEN 3 / FAIL 1 / NOT-YET-DUE 1 / WAIVED-BY-RULING 2" "$EQ/f-present.out"; then
  okf '%-18s pvc renders the discharge tally from the same parse into the Deployment block' "g-pvc-tally"
else badf '%-18s pvc did not render the discharge tally: %s' "g-pvc-tally" "$(cat "$EQ/f-present.out")"; fi
# --- arm f-pvc-opaction: the whole skeleton closes on `### Next Steps`, after `### Decisions for You`, and its LAST
# line opens `Operator action:` (steps/deploy-validate.md's template). $W carries no merge record, so pvc stops at the
# Fix-Forward Cluster there; this world is the smallest that renders every block: a repo whose origin/main is the
# recorded squash, no escalations and no locked requirements.
PW="$WORK/pvcworld"
if world_repo "$PW" >/dev/null 2>&1 && _sq="$(world_git -C "$PW" rev-parse HEAD)" && world_git -C "$PW" update-ref refs/remotes/origin/main "$_sq" \
   && mkdir -p "$PW/_bmad-output/implementation-artifacts/s13" && printf 'pr 1 %s\n' "$_sq" > "$PW/_bmad-output/implementation-artifacts/s13/sprint-pr-merge.txt"; then
  AI_DLC_PROJECT_ROOT="$PW" AI_DLC_STATE_DIR=_bmad-output inproc_run "$DVR" dvr_main pvc 13 > "$EQ/f-full.out" 2> "$EQ/f-full.err" </dev/null
  if grep -qxF 'Cluster count: 0 (before the exclusions the lead records with PR and rationale)' "$EQ/f-full.out" \
     && awk '$0 == "### Decisions for You" { d = NR } $0 == "### Next Steps" { n = NR } { last = $0 }
             END { exit !(d > 0 && n > d && index(last, "Operator action: ") == 1) }' "$EQ/f-full.out"; then
    okf '%-18s pvc renders every block and closes on ### Next Steps after ### Decisions for You, its last line opening Operator action:' "f-pvc-opaction"
  else badf '%-18s pvc does not render the whole skeleton closing on ### Next Steps and an Operator action: line: %s' "f-pvc-opaction" "$(tail -n 5 "$EQ/f-full.out"; cat "$EQ/f-full.err")"; fi
else badf '%-18s FIXTURE BROKEN: could not seed the pvc world' "f-pvc-opaction"; fi
fi

echo
report_end deploy-validate-smoke-classification
