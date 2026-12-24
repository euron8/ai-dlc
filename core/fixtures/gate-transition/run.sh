#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# gate-transition/run.sh -- drive the REAL core/scripts/gate-transition.sh over one seeded story world
# (story-evidence-scaffold's build_world, a lead checkout at the base and a frozen dev worktree), and
# assert each gate's plan by VALUE.
#
# THE ARMS, each with the control that must read the opposite:
#   MAP     gate 1, partitioned: the plan's shard lines are cmp-equal to a standalone
#           `partition-review-diff.sh --map ... --exclude-captures` on the same tree.
#           control: the same standalone map with one byte altered is NOT cmp-equal.
#   JOIN    the REAL dispatch guard ALLOWS a sharded code-reviewer brief whose `gate-plan:` is the path gate 1
#           printed, so the guard accepts the plan path and format the program writes.
#           control: the byte-identical brief citing that plan's twin with only `sha:` changed is DENIED on the
#           partition manifest, the brief with no `gate-plan:` line is DENIED, and the two cited briefs differ
#           in that one line only.
#   MAPX    gate 1 at the threshold where the captures decide (AI_DLC_REVIEW_SHARD_MIN_FILES=8): the plan
#           reads `manifest: none`, carries no shard line, and its route is `serial <the standalone line>`.
#           control: the standalone --map WITHOUT --exclude-captures partitions this tree (exit 0, shard lines).
#   DAR     gate 2 with a stale canonical Dev Agent Record exits 1 with `REFUSED dar-fold`, and the plan
#           pre-seeded at that path is gone: no plan file is on disk.
#           control: the same gate once the record is folded exits 0 and writes the plan.
#   RECP    gate 2: the lead record's `partition-sha.<shard dir>` equals the manifest's `sha` line, which
#           --map wrote, so --record-partition ran after --map.
#           control: --record-partition on a shard dir no --map has written refuses `no manifest`.
#   OPEN12  every gate-1 and gate-2 run leaves a live `.gate-checkpoint/OPEN` byte-identical.
#           control: the gate-3 run (G3) moves it.
#   RERUN   gate 2 pass 2 whose prior QA pass reviewed the base: Rule A answers GATE1-RERUN, so gate 1 runs TOGETHER:
#           the gate-2 plan reads `gate: 2` and a `gate1-plan:` line naming a written `gate: 1` plan for pass 1, and
#           no plan anywhere reads `gate: rerun`.
#           control: the prior QA pass reviewed the frozen sha, GATE1-SKIP, and the plan is `gate: 2` with shard lines.
#   PRIORM  gate 1 pass 2 over a pass-1 prior written by the REAL merge-review-shards.sh, one column-0 reviewed-sha
#           line per shard (non-adjacent, all naming MID, the commit between B and WK): exit 0, `gate: 1`, its `prior:`
#           line names that file, the manifest's `base` is MID, and no gate-log line records a --map refusal fallback.
#           control: PRIORD.
#   PRIORD  the same prior with its third line naming B (A A B A A): exit 1, `REFUSED prior-review` naming 2 distinct
#           values, no plan. control: PRIORM.
#   FENCE   the PRIORM prior plus a fenced `reviewed-sha: B`: the fenced line is not read, so exit 0 with manifest base
#           MID. control: FENCEC, the prior whose only reviewed-sha line sits in a fence, exits 1 naming no line.
#   PRIORX  the same prior with every line reading `reviewed-sha: <MID> (base <B>)`, the shape 7 consumer files carry: one
#           distinct value once normalised, so only the hex check can refuse it: exit 1, `REFUSED prior-review` naming
#           `not a hex object name`, no plan. control: PRIORM.
#   QAM     gate 2 pass 2 over a merged QA prior (byte-shape copy of a consumer one: three shard sections, one line each,
#           all naming WK, the middle one backticked): `gate: 2` with shard lines. control: QAD.
#   QAD     a merged QA prior naming WK, B, WK: exit 1, `REFUSED prior-validation` naming 2 distinct values, no plan.
#           control: QAM.
#   receipt-bl926.sh reads the PRIORM, PRIORD, QAM and QAD outputs and prints `receipt-bl926: PASS` (BL-926).
#   RULE A's GATE-1 CANDIDATE (BL-931), each gate 2 pass 2 over a rework worktree off WK (G1 adds a code line, the
#   frozen sha after it adds only a docs .md), its gate-2 index dash form and its gate-1 files dot form:
#   RA1     p1 APPROVED at B, p2 APPROVED at G1, a p3 .md.draft beside them: exit 0, `gate: 2`, `rule-a-base: gate1 <G1>
#           <p2 file>`, a GATE1-SKIP gate-log line. control: RA0.
#   RA0     the RA1 world without p2: `gate: 2`, `rule-a-base: qa <WK> ...`, a `gate1-plan:` line naming the `5.1` gate-1 plan.
#   RAN     p9 APPROVED and p10 NEEDS_REWORK at G1: p10 decides by number, base qa, `gate: 2` with the `6.1` pass-11 gate-1 plan. control: RA1.
#   RAX     the re-review APPROVED at a side commit not ancestor-related to WK: exit 1, REFUSED gate1-review, no plan.
#   RAA     gate-1 files under both the dot and the dash form: exit 1, REFUSED gate1-review ambiguous, no plan.
#   RAM     the re-review a MERGED file (the real merge's output, every reviewed-sha naming G1): RA1's answer.
#   receipt-bl931.sh reads the six outputs and prints `receipt-bl931: PASS` (BL-931), after asserting RA1 and RA0
#   differ by exactly the p2 file, --gate1-rerun from WK answers RERUN and from G1 answers SKIP.
#   G3K     RULE A AT GATE 1: gate 1 pass 2 over the rework worktree (frozen RSHA) after a gate-3 rework, the pass-1
#           gate-1 review APPROVED at G1 and the g3 p1 plan naming G1, so the delta G1..RSHA is a docs .md only: exit 0,
#           `gate: skip`, `manifest: none`, `route: skip GATE1-SKIP`, no shard line, `rule-a-base: gate1 <G1> ...`, a
#           next: gate-2 line. control: G3C, the same world with the g3 plan naming RSHA (the remedy gate 3 asked for
#           at the sha it judged): `gate: 1` and the remedy gate-log line.
#   G2K     GATE 2 AFTER A GATE-3 REWORK (BL-1030): gate 2 pass 2 over the rework worktree whose QA prior PASSed at G1, the
#           g3 p1 plan naming RSHA (strictly between G1 and the frozen RSHA2) and the delta G1..RSHA2 a docs .md only: exit 0,
#           `gate: skip`, `manifest: none`, `route: skip GATE2-SKIP`, no shard line, a g3-base line, a next: gate-3 line
#           (never close). Each refusal control changes one input and must read `gate: 2` with a gate-log line naming
#           its own arm: G2R1 a comment-only code edit after the g3 sha (Rule A's line filter skips it, the strict code
#           class does not), G2R2 GO -> code C -> g3 -> records with an APPROVED gate-1 review at C (Rule A's base is C and
#           sees only the records; the delta from GO carries the code), G2R3 the frozen sha is the g3 sha, G2R4 the QA sha
#           is not an ancestor of the g3 sha, G2R5 the QA prior reads NEEDS_REWORK, G2R6 a story-file edit outside its
#           Dev Agent Record, G2R7 no g3 plan. G2D is the positive control for G2R6: an edit inside the Dev Agent Record
#           skips. G2W1 and G2W2 are the prior_file wedge: pass 3 after a GATE2-SKIP (gate 2) or GATE1-SKIP (gate 1) at
#           pass 2 finds the pass-1 file and writes a plan, with no refusal naming the missing pass-2 file. G2W3 is their control:
#           a pass 2 that was DISPATCHED (plan `gate: 2`) and left no file stops the walk, and pass 3 refuses prior-validation.
#   G3X     gate 3 with one refusing arm exits 1, writes no g3 plan and leaves OPEN byte-identical.
#           control: G3.
#   G3      gate 3 with every arm passing exits 0, its plan carries `nonce: <N>`, and OPEN now reads <N>.
#           control: G3X.
#   G3L     that plan's next line is `lead-rows: 13 H1` (gate-run.sh arms's LEAD-ROWS), and G3's stdout ends on
#           `lead rows owed at <N>: 13 H1 -- record each: ...`, the plan path printed once before it.
#   G3Q     gate 3 with the Check 22 arm exiting 1 exits 1 and prints `REFUSED check-22`; any non-zero Check 22 exit but 3 refuses.
#           control: G3P.
#   G3P     gate 3 with the Check 22 arm exiting 3 (PRE-LEDGER, not a FAIL) still exits 0, writes the g3 plan, and the plan
#           carries the script's own first line as `gate-log: Check 22 exit 3: PRE-LEDGER: ...` and its COUNTS: line. control: G3Q.
#   G3N     the same exit 3 from the other branch (NO ROLE-BOUND ROWS: EXAMINED NOTHING): exit 0, and the plan carries that
#           message and no "PRE-LEDGER". control: G3P.
#   G3W     gate 3 (1-4) with the Check 22 arm exiting 4 on a header new to the sprint: ledger row 22 SKIP
#           reason=new-waiver and a `check22-waiver: <header> digest=<entry digest>` line. G3 and G3P read row 22 PASS
#           and SKIP reason=pre-ledger. control: G3S.
#   G3U     the same header and digest while 1-4 has not closed (1-1's close plan names another nonce): new-waiver.
#   G3S     after 1-4 closed (CLOSEWW): row 22 WAIVED <header>, a WAIVED gate-log line, 22r still on the worklist.
#   CLOSEWS close of G3S's story over a 22r PASS verdict: exit 0. CLOSEWP (the same over G3W's new waiver) refuses.
#   G3D     the entry body edited after the closes: a new digest, so new-waiver. control: G3S.
#   G3SA    the filtered check-stories (row 5) and derive-stories exit 5 (entry absent from the story worktree): the
#           plan is written, a story-absent SKIP gate-log line, ledger row 5 SKIP (skip=rc5). control: G3SN.
#   G3SN    the same runs exiting 3 (entry absent from both trees): exit 1, REFUSED check-5, no plan.
#   CLOSEX  `close` over a gate-3 ledger whose 26 row is FAIL exits 1 and leaves no close plan.
#           control: CLOSE.
#   CLOSE   `close` once the ledger carries `26 PASS` exits 0 with `gate: close` and the g3 plan's nonce.
#           control: CLOSEX.
#   CLOSEM  `close` for a story with no g3 plan and no slugged verdict, over the newest storyless
#           `implementation-s1-<TS>` verdict whose ledger carries `26 PASS`: exit 0, `gate: close`, that
#           nonce, and a `gate3-scope:` line. control: CLOSEMX.
#   CLOSEMX the same with the newest storyless s1 verdict's ledger lacking `26 PASS`, while a newer
#           `implementation-s12-` verdict, a newer `implementation-story4x1-s1-` verdict and an OLDER storyless
#           s1 verdict carry it: exit 1, and the refusal is the newest verdict's own (its nonce, "has no '26 PASS'
#           row"), no plan. Newest wins: the older 26-PASS verdict is never fallen back to. control: CLOSEM.
#   CLOSEP  a story whose slugged verdict is OLDER than the storyless one closes on the slugged nonce, with no
#           `gate3-scope:` line: the story-scoped lookup wins. control: CLOSEM.
#   ASIDE   after G3, G3P and G3N (three gate-3 arms at 1-1 pass 1), the plan carries the newest nonce and each earlier
#           nonce's plan stands at `1-1-g3-p1.plan.<nonce>` carrying that nonce. control: ANEW.
#   ANEW    gate 3 at a new pass (1-1 pass 2) sets nothing aside: the pass-1 plan keeps its name and nonce. control: ASIDE.
#   CLOSE10 `close` over g3 plans at p2 and p10 (the glob lists p10 first), distinct nonces and check22-waiver headers,
#           a FAIL_WAIVED verdict naming p10's header at p10's nonce only: exit 0 with p10's nonce. A reader taking the
#           last plan in glob order, or p10's nonce with p2's record, refuses.
#   ARULE   a same-pass gate-3 re-arm over a seeded g3 plan naming G1, then gate 1 pass 2 over the rework: the aside
#           names G1, the current plan names WK, and Rule A reads WK (`gate: 1`, "does not descend"); read from the
#           aside it would be G3K's GATE1-SKIP. control: G3K.
#   FSA     THE SET-ASIDE g3 PLAN (BL-1186): story 15-1 with a current g3 p1 plan naming WK and a g3 p2 plan naming RSHA. Gate 3
#           --pass 2 over RSHA2 is REFUSED freeze (a docs .md past the gate-2 pin), which leaves p2 set aside; gate 2 pass 2 then
#           answers GATE2-SKIP from p2's sha. Read from p1 it would be G2R4's full validation. control: ARULE, G2R4.
#   FS*     gate 3's freeze question (merge-review-shards.sh --freeze-story) and CM* the comment-only rule: headers beside the cells.
#   WC      render-brief.sh over a part key the REAL partition-review-diff.sh writes with `*` and `,` (FIXTURE BROKEN when
#           the map carries none). WCK: the part brief renders from the key verbatim, exit 0, a file name with neither
#           byte, the shard line `<i>/<N> <key>` byte for byte, the --mark shard word the ordinal. WCM: the REAL
#           wait-for-deliverable.sh --mark run with exactly the brief's words passes its word check and --check-shard and
#           stops at the content seal (SEAL-REFUSED); control: the words `<i>/<N> <key>` refuse on the word check. WCX:
#           `cross/4 g1/1 1,2,3,4` on cross.md renders with mark word `cross`. WCC: two keys at one <i>/<N> write two
#           files. WCR1-3: a double blank, a non-digit ordinal, and a backtick on a non-review deliverable refuse exit 2,
#           each beside its admitted twin one property apart. WCR4: `1/2 a*b.py` on a files-axis repair shard refuses
#           exit 2; `1/2 a.py,b.py` there and `1/2 a*b.py` on a review shard render. WCF: --field shard=x and a --field
#           with a line break refuse exit 2; control: --field shards=x renders. WCF4: --field 'shard: 1/2 x=y' refuses
#           exit 2; control: --field 'shard 1/2 x=y' renders. WCO: an old-class shard keeps its file name and bytes (literal).
#           WCP: `2/4 test-results/s326/1-6-x.txt`, `2/4 scripts/` and `2/4 foo-` (a plain key ending `-`) render to
#           `dev-dev-story-2-4-<digits>.md`, and `scripts/` to `dev-dev-story-<digits>.md`, each with its shard line verbatim.
#   WK      THE PART KEY (BL-1302). WKP: the REAL partition of a diff holding root files named `*` and `a,b.py` puts every
#           file in exactly one part. WKG: each map line's brief, rendered from its whole groups column, is allowed by the
#           REAL guard against a plan carrying the map byte for byte; control: one key of a packed part is denied with the
#           line to send. WKS: a groups column with a run of two blanks is SERIAL naming the file; control: one blank.
# Gate 3's script arms run from a COPY of the scripts directory in which the eight check siblings are
# stubs answering PASS (one refuses on demand, GT_FX_REFUSE); gate-transition.sh and gate-checkpoint.sh
# in that copy are the real files. A real gate-3 world needs a sprint canonical, a spawn ledger, settings
# and an H2 attestation, none of which is the subject's decision.
# Usage: run.sh
# Exit:  0 = every arm passed, 1 = an arm failed, 2 = fixture broken.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset GT_FX_REFUSE GT_FX_RC22 GT_FX_MSG22 GT_FX_RC5

HERE="$(cd "$(dirname "$0")" && pwd)"

# The engine is found by walking up for the directory that carries it, in either layout:
# <root>/core/scripts (the distribution) or <root>/scripts/ai-dlc (an installed consumer).
SCR=""; _d="$HERE"
while [ -n "$_d" ] && [ "$_d" != / ] && [ "$_d" != . ]; do
  if [ -f "$_d/core/scripts/gate-transition.sh" ]; then SCR="$_d/core/scripts"; break; fi
  if [ -f "$_d/scripts/ai-dlc/gate-transition.sh" ]; then SCR="$_d/scripts/ai-dlc"; break; fi
  _d="$(dirname "$_d")"
done
[ -n "$SCR" ] || { echo "FIXTURE BROKEN: no core/scripts/gate-transition.sh or scripts/ai-dlc/gate-transition.sh above $HERE" >&2; exit 2; }
GT="$SCR/gate-transition.sh"
GRAMMAR=""
for _c in "$_d/core/skills/ai-dlc/artifact-path-grammar.md" "$_d/.claude/skills/ai-dlc/artifact-path-grammar.md"; do
  [ -f "$_c" ] && { GRAMMAR="$_c"; break; }
done
[ -n "$GRAMMAR" ] || { echo "FIXTURE BROKEN: artifact-path-grammar.md is in neither layout under $_d" >&2; exit 2; }
# JOIN's guard and the step file whose sentinel arms it, in the layout the engine was found in:
# core/hooks + core/skills in the distribution, .claude/hooks + .claude/skills installed (install.sh).
case "$SCR" in
  */core/scripts) HOOK="$_d/core/hooks/ai-dlc-dispatch-guard.sh"; STEPF="$_d/core/skills/ai-dlc/steps/implementation.md" ;;
  *) HOOK="$_d/.claude/hooks/ai-dlc-dispatch-guard.sh"; STEPF="$_d/.claude/skills/ai-dlc/steps/implementation.md" ;;
esac
SKD="$(dirname "$(dirname "$STEPF")")"
GRSCH=""; for _c in "$_d/core/schemas" "$_d/.claude/schemas"; do [ -d "$_c" ] && { GRSCH="$_c"; break; }; done
[ -n "$GRSCH" ] || { echo "FIXTURE BROKEN: no schemas directory in $_d" >&2; exit 2; }
[ -f "$HOOK" ] && [ -f "$STEPF" ] || { echo "FIXTURE BROKEN: the dispatch guard $HOOK or the step file $STEPF is absent" >&2; exit 2; }
grep -q 'dg_gp_check' "$HOOK" || { echo "FIXTURE BROKEN: $HOOK carries no dg_gp_check; JOIN has no subject" >&2; exit 2; }
GH="$HOOK"   # the guard JOIN starts; the plain run repoints it at a core/hooks copy beside $GTR
WSH="$HERE/../story-evidence-scaffold/world.sh"
[ -f "$WSH" ] || { echo "FIXTURE BROKEN: $WSH is absent; the story world cannot be built" >&2; exit 2; }

T="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$T"' EXIT
# PHYSICAL: the program prints ROOT-prefixed plan paths and the guard prefix-matches its project dir, so a
# /var against /private/var split would turn JOIN's allow cell into a deny.
T="$(cd "$T" && pwd -P)" || { echo "FIXTURE BROKEN: the scratch dir has no physical path" >&2; exit 2; }
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# The subject runs IN PROCESS (gtrun: inproc_run of gtr_main). A copy that predates the wrap carries neither its
# `gtr_main() {` line nor the column-0 source guard and SKIPs; exactly one half is FIXTURE BROKEN.
grep -qxF 'gtr_main() {' "$GT"; _gtd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$GT"; _gtg=$?
{ [ "$_gtd" -le 1 ] && [ "$_gtg" -le 1 ]; } || { echo "FIXTURE BROKEN: cannot read $GT (grep exit $_gtd/$_gtg)" >&2; exit 2; }
case "$_gtd$_gtg" in
  11) echo "SKIP: gate-transition: $GT predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  00) : ;;
  *) echo "FIXTURE BROKEN: $GT carries one half of the in-process wrap (gtr_main line, column-0 source guard; grep exits $_gtd$_gtg)" >&2; exit 2 ;;
esac
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
# --- IN PROCESS (BL-878 item 7, validators and readers): validate-gate-adjudication.sh, validate-gate-manifest.sh,
# validate-gate3-tables.sh, sprint-integration-check.sh, sprint-status.sh, validate-handoff-evidence.sh, merge-review-shards.sh,
# gate-run.sh, gate-checkpoint.sh, partition-review-diff.sh, render-brief.sh and wait-for-deliverable.sh (--mark) are asked through inproc_run of their entry function (a pass of no bash). The pre-wrap SKIP below holds a consumer that receives this
# fixture one pull before those subjects: each carries its `<p>_main() {` line and its column-0 source guard, or neither.
# One command-line cell per distinct CLI outcome stays (cells.decl `cli`): ip_pass runs the subject both ways, and the
# `CLI` block before report_end compares stdout, stderr and exit status of the two separately. ip_pass is also called
# from inside subshells, so it writes each verdict to $IPV and the block reads the files.
_ip_pre=""
ip_halves() { # ip_halves <script> <entry>: neither half joins _ip_pre; exactly one half is FIXTURE BROKEN
  local _ip_f="$SCR/$1" _ip_d=0 _ip_g=0
  grep -qxF "$2() {" "$_ip_f"; _ip_x=$?
  [ "$_ip_x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $_ip_f (grep exit $_ip_x)" >&2; exit 2; }
  [ "$_ip_x" -ne 0 ] || _ip_d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$_ip_f"; _ip_x=$?
  [ "$_ip_x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $_ip_f (grep exit $_ip_x)" >&2; exit 2; }
  [ "$_ip_x" -ne 0 ] || _ip_g=1
  case "$_ip_d$_ip_g" in
    11) : ;;
    00) _ip_pre="$_ip_pre $1" ;;
    *) echo "FIXTURE BROKEN: $_ip_f carries one half of the in-process wrap ($2() line, column-0 source guard: $_ip_d$_ip_g)" >&2; exit 2 ;;
  esac
}
ip_halves validate-gate-adjudication.sh vga_main
ip_halves validate-gate-manifest.sh vgm_main
ip_halves validate-gate3-tables.sh vg3_main
ip_halves sprint-integration-check.sh sic_main
ip_halves sprint-status.sh ss_main
ip_halves validate-handoff-evidence.sh he_main
ip_halves merge-review-shards.sh mrs_main
ip_halves gate-run.sh gr_main
ip_halves gate-checkpoint.sh gck_main
ip_halves partition-review-diff.sh prd_main
ip_halves render-brief.sh rbf_main
ip_halves wait-for-deliverable.sh wfd_mark_main
[ -z "$_ip_pre" ] || { echo "SKIP: gate-transition: predates the in-process wrap of:$_ip_pre"; fx_skip_exit "$HERE"; }
# JOIN asks the dispatch guard in process (gdg_pass: dg_main). A guard that predates its wrap carries neither its `dg_main() {`
# line nor the column-0 source guard and SKIPs; exactly one half is FIXTURE BROKEN.
grep -qxF 'dg_main() {' "$HOOK"; _dgd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _dgg=$?
{ [ "$_dgd" -le 1 ] && [ "$_dgg" -le 1 ]; } || { echo "FIXTURE BROKEN: cannot read $HOOK (grep exit $_dgd/$_dgg)" >&2; exit 2; }
case "$_dgd$_dgg" in
  00) : ;;
  11) echo "SKIP: gate-transition: $HOOK predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) echo "FIXTURE BROKEN: $HOOK carries one half of the in-process wrap (dg_main() line, column-0 source guard; grep exits $_dgd$_dgg)" >&2; exit 2 ;;
esac
IPV="$T/ipv"; mkdir -p "$IPV"
# ip_mark <subject path>: in a pass's own subshell, the #inproc parent marker (scripts/validate-fixture-invocations.sh, "AN IN-PROCESS PARENT")
# for a subject whose pass starts counted children (validate-gate3-tables.sh starts sprint-status.sh; merge-review-shards.sh starts
# gate-transition.sh): the nested rows of cells.decl cover them through it. The judge's marker-row equality asks every pass of such a subject
# to carry one, and n7_run marks its own. The id comes from a counter file, since a pass may run in a $( ).
: > "$IPV.dpn"
ip_mark() {
  local _n
  case "${1##*/}" in validate-gate3-tables.sh|merge-review-shards.sh) ;; *) return 0 ;; esac
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  _n="$(wc -l < "$IPV.dpn" | tr -d ' ')"; echo x >> "$IPV.dpn"
  printf '#inproc\t%s\t\t%s\t%s\n' "ipp$$.$_n" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="ipp$$.$_n"
}
# sp_note <status> <what>: inproc_run's own refusals (125 redefined, 126 the load failed, 127 no such entry) are never a subject's answer.
# They are written to $IPV.broken before any caller can discard the status; sp_check ends the run on it.
sp_note() { case "$1" in 125|126|127) printf '%s (status %s)\n' "$2" "$1" >> "$IPV.broken" ;; esac; }
sp_check() { [ ! -s "$IPV.broken" ] || { echo "FIXTURE BROKEN: an in-process pass did not run its subject: $(tr '\n' ';' < "$IPV.broken")" >&2; exit 2; }; }
# sp_run <subject> <entry> [args...]: one in-process pass under the caller's redirections, stdin and prefix assignments; its status is
# the return. gck_main opens with `set -e`, which bash ignores inside an operand of `&&`, `||`, `if` or `!`: every gck_main pass, and
# every function that makes one, is called as a statement of its own and its status read on the next.
sp_run() {
  local rc
  inproc_run "$@"; rc=$?
  sp_note "$rc" "$1"
  return "$rc"
}
# ip_pass <cell> <cli 1|0> <out> <err> <subject> <entry> [args...]: one in-process pass, stdin /dev/null; its status is the return.
# With cli 1 the same call is also made as `bash <subject>` tagged FXCELL=<cell> (outputs <out>.cli and <err>.cli), and $IPV/<cell>
# records whether stdout, stderr and status agree. Both runs inherit the caller's cwd and exported environment.
# IP_WR=<file> (cli 1 only): the file the pass writes, `-` for the path it prints. It is moved to <out>.wr before the command-line run,
# which so starts without it, and the two written files are compared too.
ip_pass() {
  local c="$1" cli="$2" o="$3" e="$4" s="$5" en="$6" wr="${IP_WR:-}" wv="" rc crc=""; shift 6
  ( ip_mark "$s"; inproc_run "$s" "$en" "$@" ) > "$o" 2> "$e" < /dev/null; rc=$?
  sp_note "$rc" "$c $s"
  if [ "$cli" = 1 ]; then
    [ -z "${IP_RM:-}" ] || rm -f -- "$IP_RM" # a subject that writes a file answers UNCHANGED over its own result: the command-line run starts from the state the in-process one did
    [ "$wr" != - ] || wr="$(cat "$o")"
    [ -z "$wr" ] || { mv -f -- "$wr" "$o.wr" || rm -f -- "$o.wr"; }
    FXCELL="$c" bash "$s" "$@" > "$o.cli" 2> "$e.cli" < /dev/null; crc=$?
    [ -z "$wr" ] || { [ -s "$o.wr" ] && cmp -s "$o.wr" "$wr" && wv=" written=$(wc -c < "$wr" | tr -d ' ')"; } || wv=DIFF
    if [ "$wv" = DIFF ]; then printf 'DIFF the file written in process and the one the command line wrote (%s)\n' "$wr" > "$IPV/$c"
    elif cmp -s "$o" "$o.cli" && cmp -s "$e" "$e.cli" && [ "$rc" = "$crc" ]; then printf 'same rc=%s out=%s err=%s%s\n' "$rc" "$(wc -c < "$o" | tr -d ' ')" "$(wc -c < "$e" | tr -d ' ')" "$wv" > "$IPV/$c"
    else printf 'DIFF in-process rc=%s cli rc=%s: out %s err %s\n' "$rc" "$crc" "$(cmp -s "$o" "$o.cli" && echo same || echo differs)" "$(cmp -s "$e" "$e.cli" && echo same || echo differs)" > "$IPV/$c"; fi
  fi
  return "$rc"
}
# world.sh reads WORK, DIR, ok and bad; it defines build_world, gitw and STORY.
WORK="$T/work"; DIR="$HERE"; mkdir -p "$WORK"
# shellcheck source=/dev/null
. "$WSH" || { echo "FIXTURE BROKEN: sourcing $WSH failed" >&2; exit 2; }
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

# --- trees of the subject ---------------------------------------------------------------------
# mk_tree <dir> : a whole copy of the scripts directory at <dir>/core/scripts (so every copy of the
# subject ends in core/scripts/gate-transition.sh) plus a gate-3 copy at <dir>/stub/core/scripts whose
# eight check siblings are stubs. Prints nothing; 1 when a copy failed. Both copies carry every entry of the
# scripts directory except hermetic-run.sh, which no script in either tree reads: copying it would make the
# fixture read an input its inputs.decl cannot declare.
STUBS="verdict.sh validate-escalation-resolution.sh sprint-status.sh validate-stub-audit.sh validate-spawn-ledger.sh validate-provenance-block.sh validate-steering-budget.sh validate-h2-attestation.sh validate-gate3-tables.sh"
# scr_list : sets SCRX to every entry of the scripts directory except hermetic-run.sh (builtins only, no process start).
scr_list() {
  local s
  SCRX=()
  for s in "$SCR"/* "$SCR"/.[!.]*; do
    [ "${s##*/}" != hermetic-run.sh ] && [ -e "$s" ] && SCRX+=("$s")
  done
  return 0
}
# skx_list : sets SKX to every entry of the skills directory $SKD except the two research-citations files (the
# distribution holds them, a consumer tree never does, and no copy of the skills directory reads either); builtins only.
skx_list() {
  local s
  SKX=()
  for s in "$SKD"/* "$SKD"/.[!.]*; do
    case "${s##*/}" in research-citations.md|research-citations.md.not-shipped) ;; *) [ -e "$s" ] && SKX+=("$s") ;; esac
  done
  return 0
}
mk_tree() {
  local d="$1" s
  mkdir -p "$d/core/scripts" "$d/stub/core/scripts" || return 1
  scr_list
  cp -R "${SCRX[@]}" "$d/core/scripts/" && cp -R "${SCRX[@]}" "$d/stub/core/scripts/" || return 1
  for s in $STUBS; do
    [ -f "$d/stub/core/scripts/$s" ] || return 1
    printf '#!/usr/bin/env bash\n# gate-transition fixture stub for %s: PASS unless GT_FX_REFUSE names it.\n[ %s != validate-spawn-ledger.sh ] || [ -z "${GT_FX_RC22:-}" ] || { [ "$GT_FX_RC22" != 3 ] || { if [ "${GT_FX_MSG22:-}" = norole ]; then echo "NO ROLE-BOUND ROWS: EXAMINED NOTHING -- 2 S1 row(s) exist and NONE of them was judged"; else echo "PRE-LEDGER: 4 row(s) in ledger.jsonl, NONE of them S1."; fi; echo "COUNTS: examined 0 S1 spawn row(s) of 4 in ledger.jsonl;"; }; [ "$GT_FX_RC22" != 4 ] || { echo "VIOLATION\ttoolu_GTX1\tunread\t[S1-CHECK22-GT-OVERRIDE] fixture waiver"; echo "RECORDED: every one of the 1 violation(s) is named by a current-sprint OVERRIDDEN entry in docs/escalations/pending.md."; }; exit "$GT_FX_RC22"; }\n[ "${GT_FX_REFUSE:-}" != %s ] || { echo "stub %s: REFUSED by the fixture" >&2; exit 1; }\n[ %s != validate-h2-attestation.sh ] || echo "H2_ATTESTED v1 sprint=1 stub"\n[ %s != validate-steering-budget.sh ] || echo "steering-count 0"\n[ %s != validate-gate3-tables.sh ] || { [ -z "${GT_FX_G3ARGV:-}" ] || printf "%%s\\n" "$*" >> "$GT_FX_G3ARGV"; echo "GATE-ARM $1 PASS examined=1 ok stub"; }\n[ %s != sprint-status.sh ] || [ -z "${GT_FX_G3ARGV:-}" ] || printf "sprint-status.sh %%s\\n" "$*" >> "$GT_FX_G3ARGV"\n[ %s != sprint-status.sh ] || [ -z "${GT_FX_RC5:-}" ] || case " $* " in *" --story "*) echo "sprint-status: stub --story exit $GT_FX_RC5"; exit "$GT_FX_RC5" ;; esac\nexit 0\n' \
      "$s" "$s" "$s" "$s" "$s" "$s" "$s" "$s" "$s" > "$d/stub/core/scripts/$s" || return 1
  done
}

# --- the world --------------------------------------------------------------------------------
# new_world <dir> : the lead at <dir>/lead checked out at the base, the frozen worktree at <dir>/wt,
# the refs recorded IN the world (.B, .WK), a live OPEN marker and the standalone maps. Sets L WT B WK
# P OPEN WD for the steps below. Called as a statement of its own, never under `||` (sp_run).
new_world() {
  WD="$1"; L="$WD/lead"; WT="$WD/wt"
  mkdir -p "$WD/td" || return 1
  build_world "$L" clean || return 1
  B="$(cat "$L/.B")"
  mkdir -p "$L/src" "$L/.claude/skills/ai-dlc" || return 1
  for f in a b c; do printf 'def %s():\n    return 1\n' "$f" > "$L/src/$f.py"; done
  cp "$GRAMMAR" "$L/.claude/skills/ai-dlc/" || return 1
  gitw "$L" add src .claude && gitw "$L" commit -qm more || return 1
  WK="$(gitw "$L" rev-parse HEAD)" || return 1
  printf '%s\n' "$B" > "$WD/.B"; printf '%s\n' "$WK" > "$WD/.WK"
  gitw "$L" checkout -q --detach "$B" && gitw "$L" worktree add -q --detach "$WT" "$WK" || return 1
  cp "$L/$STORY" "$WD/story.stale" || return 1
  export AI_DLC_PROJECT_ROOT="$L"
  P="$L/_bmad-output/implementation-artifacts/s1/gate-transition"
  OPEN="$L/_bmad-output/.gate-checkpoint/OPEN"
  sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce implementation-20260101T000000Z open > /dev/null 2>&1; _nwc=$?
  [ "$_nwc" = 0 ] && [ -s "$OPEN" ] || return 1
  _hk=0; [ "${HECAP_CELL:-hecap}" != hecap ] || _hk=1 # the world's frozen sha listing is also the one command-line cell of the capture list
  ip_pass "${HECAP_CELL:-hecap}" "$_hk" "$WD/cap" "$WD/cap.err" "$SCR/validate-handoff-evidence.sh" he_main -C "$WT" --list-captures "$STORY" "$WK" || return 1
  AI_DLC_REVIEW_SHARD_MIN_FILES=2 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WT" "$B" "$WK" --exclude-captures "$WD/cap" > "$WD/sa2" 2> /dev/null || return 1
  AI_DLC_REVIEW_SHARD_MIN_FILES=8 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WT" "$B" "$WK" --exclude-captures "$WD/cap" > "$WD/sa8" 2> /dev/null
  [ "$?" = 3 ] || return 1
  AI_DLC_REVIEW_SHARD_MIN_FILES=8 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WT" "$B" "$WK" > "$WD/sa8n" 2> /dev/null || return 1
  # The lead checkout is also the guard's project: a layered-consumer stamp, a snapshot at implementation.md,
  # and this tree's own implementation.md, so the guard's era gate reads the real sentinel.
  mkdir -p "$L/.claude/team-roles" "$L/.claude/skills/ai-dlc/steps" "$L/_bmad-output" || return 1
  printf 'version: 0.70.0\ncommit: fixture\n' > "$L/.claude/.ai-dlc-version" && printf '{}\n' > "$L/.claude/settings.json" || return 1
  cp "$STEPF" "$L/.claude/skills/ai-dlc/steps/implementation.md" || return 1
  printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: steps/implementation.md\n- sprint_id: 1\n\n## Recent Activity\n- none\n' \
    > "$L/_bmad-output/pipeline-snapshot.md" || return 1
  # gate-run.sh reads the gate's arms file, the map and the manifest from the lead's skill tree; copied AFTER the
  # commit above, so the partition under test still sees only src/.
  skx_list; cp -R "${SKX[@]}" "$L/.claude/skills/ai-dlc/" && cp -R "$GRSCH" "$L/.claude/schemas"
}
shards() { grep -E '^[0-9]+	' "$1" 2> /dev/null; }
nshards() { local n; n="$(shards "$1" | grep -c .)" || n=0; printf '%s' "$n"; }
# gtrun <cell> <gt> <tag> <min-files> <refuse|-> <idx> <gate> [extra args] : one IN-PROCESS pass of the subject (inproc_run of
# gtr_main on the copy <gt>), its stdout and stderr in $WD/<tag>.out and .err. The pass logs an #inproc parent marker (gt_mark),
# so the starts it makes (the nested rows of cells.decl) are covered. GTCLI=<cell>:<rc>, set by the caller for one call, adds the
# command-line start of the same arguments (FXCELL=<cell>): its stdout, stderr and exit are compared with the pass's, each on
# its own, and its exit must be <rc>; the cell is the one `cli` row of its outcome.
GTDPN=0
gt_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.g$GTDPN" "${FXCOUNT_PARENT:-}" "$GTSUBJ" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.g$GTDPN"
}
gtrun() {
  local c="$1" g="$2" t="$3" n="$4" r="$5" cli="${GTCLI:-}" iprc ccrc; shift 5
  GTCLI=""
  [ "$r" = - ] && r=""
  cp "$OPEN" "$WD/open.pre" 2> /dev/null || : > "$WD/open.pre"
  GTDPN=$((GTDPN + 1)); GTSUBJ="$g"
  ( gt_mark && AI_DLC_REVIEW_SHARD_MIN_FILES="$n" GT_FX_REFUSE="$r" inproc_run "$g" gtr_main "$@" \
      -C "$WT" --base "$B" --sprint 1 --story-file "$STORY" ) > "$WD/$t.out" 2> "$WD/$t.err" < /dev/null
  RC=$?
  cmp -s "$OPEN" "$WD/open.pre" && OPEN_SAME=1 || OPEN_SAME=0
  [ -n "$cli" ] || return 0
  iprc="$RC"
  AI_DLC_REVIEW_SHARD_MIN_FILES="$n" GT_FX_REFUSE="$r" FXCELL="${cli%%:*}" bash "$g" "$@" \
    -C "$WT" --base "$B" --sprint 1 --story-file "$STORY" > "$WD/$t.cli.out" 2> "$WD/$t.cli.err" < /dev/null
  ccrc=$?
  if [ "$ccrc" = "${cli##*:}" ] && [ "$iprc" = "$ccrc" ] && { [ -s "$WD/$t.out" ] || [ -s "$WD/$t.err" ]; } \
    && cmp -s "$WD/$t.out" "$WD/$t.cli.out" && cmp -s "$WD/$t.err" "$WD/$t.cli.err"; then
    ok "CLI ${cli%%:*}: the command-line start answers as the in-process pass does (exit $ccrc, stdout $(wc -c < "$WD/$t.out" | tr -d ' ') bytes and stderr $(wc -c < "$WD/$t.err" | tr -d ' ') bytes, each byte-equal)"
  else
    bad "CLI ${cli%%:*}: exit in-process $iprc, cli $ccrc (want ${cli##*:}); out cmp=$(cmp -s "$WD/$t.out" "$WD/$t.cli.out" && echo eq || echo ne) err cmp=$(cmp -s "$WD/$t.err" "$WD/$t.cli.err" && echo eq || echo ne)"
  fi
  RC="$iprc"
}

# --- the steps: each one start, each sets the verdicts of the arms it decides ----------------
st_g1() { # gate 1, partitioned: MAP, OPEN12
  gtrun "$1" "$2" g1 2 - 1-1 1
  V_MAP=0; shards "$P/1-1-g1-p1.plan" > "$WD/g1.shards"
  [ "$RC" = 0 ] && [ -s "$WD/g1.shards" ] && cmp -s "$WD/g1.shards" "$WD/sa2" && V_MAP=1
  V_OPEN=$OPEN_SAME
}
# gdg_fresh: unset every unexported variable a fresh bash does not start with, and fresh shell options (the loaded-subject discipline of lib/inproc.sh).
gdg_fresh() {
  local _x _v
  _x=" $(compgen -e) "; _x="${_x//$'\n'/ }"
  for _v in $(compgen -v); do
    case "$_x" in *" $_v "*) continue ;; esac
    case "$_v" in
      _x|_v|_f|_e|_p|_h) continue ;;
      BASH|BASH_*|BASHOPTS|BASHPID|COMP_WORDBREAKS|DIRSTACK|EUID|FUNCNAME|GROUPS|HISTCMD|HOSTNAME|HOSTTYPE) continue ;;
      IFS|LINENO|MACHTYPE|OPTERR|OPTIND|OSTYPE|PIPESTATUS|PPID|PS4|PWD|OLDPWD|RANDOM|SECONDS|SHELL|SHELLOPTS) continue ;;
      SHLVL|TERM|UID|_) continue ;;
    esac
    unset "$_v" 2>/dev/null
  done
  OPTIND=1; set +eufx +o pipefail; hash -r
}
# gdg_pass <tag> : the guard's dg_main over $WD/<tag>.json as one in-process pass of $GH (stdin the brief's JSON, never the terminal);
# stdout, stderr in $WD/<tag>.gout and .gerr, the status returned. The project dir is $L, exported before the variable strip.
gdg_pass() {
  local _f="$GH" _h="$GH" _t="$1"
  ( export CLAUDE_PROJECT_DIR="$L"; gdg_fresh; fx_inproc "$_h"; . "$_f" || exit 126; dg_main ) < "$WD/$_t.json" > "$WD/$_t.gout" 2> "$WD/$_t.gerr"
}
# guard <tag> [gate-plan line] : one start of the real dispatch guard on a sharded code-reviewer brief for part 1
# of the gate-1 plan. The brief is written to $WD/<tag>.brief, so two briefs can be diffed. Sets DEC (deny|allow),
# WHY and GRC; the guard's stderr is kept in $WD/<tag>.gerr. Empty stdout reads as allow ONLY with exit 0.
guard() {
  local t="$1" o
  { printf 'Your operating contract is `.claude/team-roles/code-reviewer.md`. Read it first.\nshard: 1/%s %s\n' "$JN" "$JK"
    [ -z "${2:-}" ] || printf '%s\n' "$2"
    printf 'Do the work.\n'; } > "$WD/$t.brief"
  jq -nc --rawfile p "$WD/$t.brief" --arg n "gt-join-$t" '{tool_name:"Agent",tool_input:{name:$n,prompt:$p}}' > "$WD/$t.json"
  gdg_pass "$t"; GRC=$?
  o="$(cat "$WD/$t.gout")"
  case "$t" in jok|jsha) # one command-line start per distinct outcome (allow, deny), byte-compared with the in-process pass
    CLAUDE_PROJECT_DIR="$L" FXCELL="$JC-$t" bash "$GH" < "$WD/$t.json" > "$WD/$t.cli.out" 2> "$WD/$t.cli.err"; o_crc=$?
    if cmp -s "$WD/$t.gout" "$WD/$t.cli.out" && cmp -s "$WD/$t.gerr" "$WD/$t.cli.err" && [ "$GRC" = "$o_crc" ]; then J_TWIN="$J_TWIN$t "; fi ;;
  esac
  [ -n "$o" ] || o='{}'
  DEC="$(jq -r '.hookSpecificOutput.permissionDecision // "allow"' <<< "$o" 2> /dev/null)" || DEC=unreadable
  WHY="$(jq -r '.hookSpecificOutput.permissionDecisionReason // empty' <<< "$o" 2> /dev/null)"
  grep -qE 'No such file or directory|command not found' "$WD/$t.gerr" && DEC="broken"
}
st_join() { # <cell prefix> : the guard over the plan st_g1 just wrote, cited as the program printed it: JOIN
  local pl s1 s7 nd
  JC="$1"
  V_JOIN=0; J_OK=0; J_SHA=0; J_NO=0; J_DIFF=0; J_ODEC=unrun; J_OWHY=""; J_OGRC=-; J_TWIN=""
  pl="$(head -1 "$WD/g1.out")"
  JK="$(shards "$P/1-1-g1-p1.plan" | head -1 | cut -f2)"; JN="$(nshards "$P/1-1-g1-p1.plan")"
  # The wrong-sha twin: the program's own plan at another plan-shaped name, its sha line alone changed.
  sed 's/^sha: .*/sha: 0000000000000000000000000000000000000000/' "$P/1-1-g1-p1.plan" > "$P/1-1-g1-p7.plan"
  s1="$(sed -n 's/^sha: //p' "$P/1-1-g1-p1.plan")"; s7="$(sed -n 's/^sha: //p' "$P/1-1-g1-p7.plan")"
  { [ -n "$pl" ] && [ -n "$JK" ] && [ "$JN" -ge 2 ] && [ -n "$s1" ] && [ "$s1" != "$s7" ]; } || return 0
  guard jok "gate-plan: $pl"; J_ODEC="$DEC"; J_OWHY="$WHY"; J_OGRC="$GRC"
  [ "$DEC" = allow ] && [ "$GRC" = 0 ] && J_OK=1
  guard jsha "gate-plan: ${pl%-p1.plan}-p7.plan"
  case "$GRC:$DEC:$WHY" in 0:deny:*"partition manifest"*) J_SHA=1 ;; esac
  guard jno
  case "$GRC:$DEC:$WHY" in 0:deny:*"no \`gate-plan:\` line"*) J_NO=1 ;; esac
  # The allow brief and its wrong-sha twin differ in exactly one line each way, and it is the gate-plan line.
  nd="$(diff "$WD/jok.brief" "$WD/jsha.brief")"
  [ "$(grep -c '^[<>]' <<< "$nd")" = 2 ] && [ "$(grep -c '^[<>] gate-plan: ' <<< "$nd")" = 2 ] && J_DIFF=1
  [ "$J_OK$J_SHA$J_NO$J_DIFF" = 1111 ] && [ "$J_TWIN" = "jok jsha " ] && V_JOIN=1
}
st_g1x() { # gate 1 at the captures threshold: MAPX, OPEN12
  gtrun "$1" "$2" g1x 8 - 1-8 1
  V_MAPX=0
  [ "$RC" = 0 ] && grep -qx 'manifest: none' "$P/1-8-g1-p1.plan" && grep -qxF "route: serial $(cat "$WD/sa8")" "$P/1-8-g1-p1.plan" \
    && [ "$(nshards "$P/1-8-g1-p1.plan")" = 0 ] && V_MAPX=1
  V_OPEN=$OPEN_SAME
}
st_g2s() { # gate 2, stale canonical DAR, a stale plan pre-seeded: DAR, OPEN12
  cp "$WD/story.stale" "$L/$STORY" && printf 'story: stale\n' > "$P/1-1-g2-p1.plan"
  gtrun "$1" "$2" g2s 2 - 1-1 2
  V_DAR=0
  [ "$RC" = 1 ] && grep -q 'REFUSED dar-fold' "$WD/g2s.err" && [ ! -e "$P/1-1-g2-p1.plan" ] && V_DAR=1
  V_OPEN=$OPEN_SAME
}
st_g2() { # gate 2 after the fold: RECP, OPEN12, and DAR's control
  cp "$WT/$STORY" "$L/$STORY"
  gtrun "$1" "$2" g2 2 - 1-1 2
  V_DARC=0; [ "$RC" = 0 ] && [ -f "$P/1-1-g2-p1.plan" ] && V_DARC=1
  local sd ms rs; V_RECP=0
  sd="$(sed -n 's#^manifest: \(.*\)/\.manifest$#\1#p' "$P/1-1-g2-p1.plan" 2> /dev/null)"
  if [ -n "$sd" ] && [ -f "$sd/.manifest" ]; then
    ms="$(awk -F'\t' '$1 == "sha" { print $2 }' "$sd/.manifest")"
    rs="$(awk -F': ' -v k="partition-sha.${sd##*/}" '$1 == k { print $2 }' "$L/.git/ai-dlc/stories/s1-1-1" 2> /dev/null)"
    [ -n "$ms" ] && [ "$ms" = "$WK" ] && [ "$rs" = "$ms" ] && V_RECP=1
  fi
  V_OPEN=$OPEN_SAME
}
# g1with <gate-2 plan> <gate-1 plan basename>: the plan's gate1-plan: line names that file, and the file is a written gate-1 plan.
g1with() { local f; f="$(sed -n 's/^gate1-plan: //p' "$1" | sed -n 1p)"; [ -n "$f" ] && [ "${f##*/}" = "$2" ] && [ -f "$f" ] && grep -qx 'gate: 1' "$f"; }
st_g2r() { # gate 2 pass 2, prior QA reviewed the base: RERUN, OPEN12
  mkdir -p "$L/docs/reviews/s1" && printf '# QA Validation: 1-1\n\nreviewed-sha: %s\n' "$B" > "$L/docs/reviews/s1/1-1-qa-validation.md"
  gtrun "$1" "$2" g2r 2 - 1-1 2 --pass 2
  V_RERUN=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$P/1-1-g2-p2.plan" && ! grep -qx 'gate: rerun' "$P/1-1-g2-p2.plan" \
    && g1with "$P/1-1-g2-p2.plan" 1-1-g1-p1.plan && V_RERUN=1
  V_OPEN=$OPEN_SAME
}
st_g2k() { # gate 2 pass 2, prior QA reviewed the frozen sha: RERUN's control, OPEN12
  printf '# QA Validation: 1-1\n\nreviewed-sha: %s\n' "$WK" > "$L/docs/reviews/s1/1-1-qa-validation.md"
  gtrun "$1" "$2" g2k 2 - 1-1 2 --pass 2
  V_RERUNC=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$P/1-1-g2-p2.plan" && [ "$(nshards "$P/1-1-g2-p2.plan")" -gt 0 ] && V_RERUNC=1
  V_OPEN=$OPEN_SAME
}
# --- the pass-2 priors (BL-926): every column-0 reviewed-sha line of a merged review names one sha --------------
# seed_priors : the pass-1 priors under $L/docs/reviews/s1/, built once per world. 1-1 is a REAL merge-review-shards.sh
# output over shards reviewing MID (the commit between B and WK, so a fallback to --base reads differently): one
# reviewed-sha line per shard, non-adjacent, separated by the shard sections the merge writes. 1-2 is that file with
# its third reviewed-sha line naming B (A A B A A: two distinct values, the odd one in the middle). 1-3 is that file
# plus a fenced `reviewed-sha: B` block; 1-4 carries its one reviewed-sha line only inside a fence. The QA priors are
# byte-shape copies of a consumer merged QA validation (three shard sections, one reviewed-sha line each): 4-1 names
# WK on all three, the middle one backticked; 4-2 names WK, B, WK.
seed_priors() {
  local sd o k r="$L/docs/reviews/s1"
  MID="$(gitw "$L" rev-parse "$WK^")" || return 1
  sd="$WT/docs/reviews/s1/shards/1-1-code-review-$(printf '%s' "$MID" | cut -c1-12)"
  mkdir -p "$r" || return 1
  ip_pass hecapm 0 "$WD/capm" "$WD/capm.err" "$SCR/validate-handoff-evidence.sh" he_main -C "$WT" --list-captures "$STORY" "$MID" || return 1
  AI_DLC_REVIEW_SHARD_MIN_FILES=2 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WT" "$B" "$MID" --exclude-captures "$WD/capm" --shard-dir "$sd" > "$WD/mapm" 2> /dev/null || return 1
  for k in $(cut -f1 "$WD/mapm") cross; do
    { printf '# Code Review shard %s\n\nreviewed-sha: %s\nshard-verdict: APPROVED\nadvisor: called\n' "$k" "$MID"
      [ "$k" = cross ] || printf 'handovers: 0\n'
      printf '\n## Summary\nRead.\n\n## Findings\n\n### Critical (must fix before merge)\n\nNone.\n\n### Important (should fix, can be follow-up)\n\nNone.\n\n### Suggestions (optional improvements)\n\nNone.\n'
    } > "$sd/$k.md" || return 1
  done
  o="$r/1-1-code-review.md"
  ( cd "$L" && AI_DLC_PROJECT_ROOT="$_d" ip_pass m-seed 0 "$WD/merge.out" "$WD/merge.err" "$SCR/merge-review-shards.sh" mrs_main "$sd" --gate code-review --out "$o" ) || return 1
  cat "$WD/merge.err" >> "$WD/merge.out"
  grep -q '^MERGED: ' "$WD/merge.out" || return 1
  awk -v b="$B" '/^reviewed-sha:/ && ++n == 3 { print "reviewed-sha: " b; next } { print }' "$o" > "$r/1-2-code-review.md"
  awk -v b="$B" '{ print } NR == 1 { print ""; print "```"; print "reviewed-sha: " b; print "```" }' "$o" > "$r/1-3-code-review.md"
  awk -v m="$MID" '/^reviewed-sha:/ { next } { print } NR == 1 { print ""; print "```"; print "reviewed-sha: " m; print "```" }' "$o" > "$r/1-4-code-review.md"
  awk -v m="$MID" -v b="$B" '/^reviewed-sha:/ { print $0 " (base " b ")"; next } { print }' "$o" > "$r/1-5-code-review.md"
  qa_prior "$r/4-1-qa-validation.md" "$WK" "\`$WK\`" "$WK"
  qa_prior "$r/4-2-qa-validation.md" "$WK" "$B" "$WK"
}
qa_prior() { # <file> <sha of part 1> <of part 2> <of cross>
  { printf '# QA Validation: %s (merged from 3 shards)\n\n## Summary\n\nThree shards validated.\n\n## Verdict\n\nPASS\n' "${1##*/}"
    printf '\n## Shard: part 1\n\nshard-verdict: PASS\nreviewed-sha: %s\n\n## Findings\n\nNone.\n' "$2"
    printf '\n## Shard: part 2\n\nshard-verdict: PASS\nreviewed-sha: %s\n\n## Findings\n\nNone.\n' "$3"
    printf '\n## Shard: cross\n\nshard-verdict: PASS\nreviewed-sha: %s\n\n## Findings\n\nNone.\n' "$4"
  } > "$1"
}
nrs() { # <file> -> the count of distinct normalised reviewed-sha values, fences not consulted (the seeds carry none here)
  awk '/^reviewed-sha:/ { v = $0; sub(/^reviewed-sha:[[:space:]]*/, "", v); gsub(/[`[:space:]]/, "", v); if (!(v in S)) { S[v] = 1; n++ } } END { print n + 0 }' "$1"
}
mbase() { # <plan> -> the base line of the manifest the plan names
  local m; m="$(sed -n 's#^manifest: ##p' "$1" 2> /dev/null)"
  [ -f "$m" ] && awk -F'\t' '$1 == "base" { print $2 }' "$m"
}
p2run() { # <cell> <gt> <tag> <idx> <gate> : one pass-2 start, its exit kept beside its output
  gtrun "$1" "$2" "$3" 2 - "$4" "$5" --pass 2; printf '%s\n' "$RC" > "$WD/$3.rc"
}
st_pm() { # gate 1 pass 2 over the real merged prior, five identical lines: PRIORM
  p2run "$1" "$2" pm 1-1 1
  V_PRIORM=0
  [ "$RC" = 0 ] && grep -qx 'gate: 1' "$P/1-1-g1-p2.plan" && grep -qxF "prior: $L/docs/reviews/s1/1-1-code-review.md" "$P/1-1-g1-p2.plan" \
    && [ "$(mbase "$P/1-1-g1-p2.plan")" = "$MID" ] && ! grep -q '^gate-log: partition-review-diff' "$P/1-1-g1-p2.plan" && V_PRIORM=1
}
st_pd() { # gate 1 pass 2 over the same prior with its middle line naming B: PRIORD
  p2run "$1" "$2" pd 1-2 1
  V_PRIORD=0
  [ "$RC" = 1 ] && grep -q 'REFUSED prior-review: .* carries 2 distinct column-0 reviewed-sha values' "$WD/pd.err" && [ ! -e "$P/1-2-g1-p2.plan" ] && V_PRIORD=1
}
st_fe() { # gate 1 pass 2, the prior's A lines plus a fenced reviewed-sha B: FENCE
  p2run "$1" "$2" fe 1-3 1
  V_FENCE=0
  [ "$RC" = 0 ] && grep -qx 'gate: 1' "$P/1-3-g1-p2.plan" && [ "$(mbase "$P/1-3-g1-p2.plan")" = "$MID" ] && V_FENCE=1
}
st_fc() { # gate 1 pass 2, the prior's only reviewed-sha line inside a fence: FENCEC
  p2run "$1" "$2" fc 1-4 1
  V_FENCEC=0
  [ "$RC" = 1 ] && grep -q 'REFUSED prior-review: .* carries no column-0 reviewed-sha line outside a fence' "$WD/fc.err" && [ ! -e "$P/1-4-g1-p2.plan" ] && V_FENCEC=1
}
st_px() { # gate 1 pass 2, every line `reviewed-sha: <MID> (base <B>)`: PRIORX
  p2run "$1" "$2" px 1-5 1
  V_PRIORX=0
  [ "$RC" = 1 ] && grep -q 'REFUSED prior-review: .* carries a column-0 reviewed-sha value that is not a hex object name' "$WD/px.err" && [ ! -e "$P/1-5-g1-p2.plan" ] && V_PRIORX=1
}
st_qm() { # gate 2 pass 2 over a merged QA prior, three lines naming WK, the middle one backticked: QAM
  p2run "$1" "$2" qm 4-1 2
  V_QAM=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$P/4-1-g2-p2.plan" && [ "$(nshards "$P/4-1-g2-p2.plan")" -gt 0 ] \
    && grep -qxF "prior: $L/docs/reviews/s1/4-1-qa-validation.md" "$P/4-1-g2-p2.plan" && V_QAM=1
}
st_qd() { # gate 2 pass 2 over a merged QA prior naming WK, B, WK: QAD
  p2run "$1" "$2" qd 4-2 2
  V_QAD=0
  [ "$RC" = 1 ] && grep -q 'REFUSED prior-validation: .* carries 2 distinct column-0 reviewed-sha values' "$WD/qd.err" && [ ! -e "$P/4-2-g2-p2.plan" ] && V_QAD=1
}
# --- Rule A's gate-1 candidate (BL-931) -------------------------------------------------------------------------
# seed_ra : the rework worktree WRA off WK (the go-signal sha QA validated): G1, a commit adding a code line, then
# RSHA, a commit adding only a docs .md (records, never code). So --gate1-rerun answers RERUN from WK and SKIP from
# G1. XS is a commit off B on no branch: neither ancestor nor descendant of WK. The gate-2 indexes are dash form and
# their gate-1 files dot form, as the consumer's are; each start owns one index, so no start reads another's files.
# The lead checkout gets the two files the merge lifts its verdict reader from (it resolves them under its root).
seed_ra() {
  local i c g="" r=""
  WRA="$WD/wra"; RV="$L/docs/reviews/s1"
  gitw "$L" worktree add -q --detach "$WRA" "$WK" || return 1
  printf 'def a():\n    return 2\n' > "$WRA/src/a.py" && gitw "$WRA" commit -qam rework || return 1
  G1="$(gitw "$WRA" rev-parse HEAD)" || return 1
  mkdir -p "$WRA/docs" && printf '# notes\n' > "$WRA/docs/notes.md" && gitw "$WRA" add docs/notes.md && gitw "$WRA" commit -qm notes || return 1
  RSHA="$(gitw "$WRA" rev-parse HEAD)" || return 1
  XS="$(gitw "$L" commit-tree "${B}^{tree}" -p "$B" -m side)" || return 1
  for i in 5-1 6-1 7-1 8-1 9-1; do printf '# QA Validation: %s\n\nreviewed-sha: %s\n' "$i" "$WK" > "$RV/$i-qa-validation.md" || return 1; done
  for c in "$_d/core/skills/ai-dlc/steps/gate-validation.md" "$_d/.claude/skills/ai-dlc/steps/gate-validation.md"; do [ -f "$c" ] && { g="$c"; break; }; done
  for c in "$_d/core/team-roles/code-reviewer.md" "$_d/.claude/team-roles/code-reviewer.md"; do [ -f "$c" ] && { r="$c"; break; }; done
  [ -n "$g" ] && [ -n "$r" ] && cp "$g" "$L/.claude/skills/ai-dlc/steps/gate-validation.md" && cp "$r" "$L/.claude/team-roles/code-reviewer.md" || return 1
  # The shape the receipt checks first: the two bases separate, RERUN from WK and SKIP from G1.
  sp_run "$SCR/partition-review-diff.sh" prd_main --gate1-rerun "$WRA" "$WK" "$RSHA" > "$WD/ra-go.out" 2>&1
  sp_run "$SCR/partition-review-diff.sh" prd_main --gate1-rerun "$WRA" "$G1" "$RSHA" > "$WD/ra-g1.out" 2>&1
  printf '%s\n' "$WK" > "$WD/.GO"; printf '%s\n' "$G1" > "$WD/.G1"; printf '%s\n' "$RSHA" > "$WD/.RSHA"
}
g1f() { # <file> <verdict> <reviewed sha> : a serial gate-1 review file
  printf '# Code Review: %s\n\nreviewed-sha: %s\n\n## Verdict\n%s\n\n## Findings\n\nNone.\n' "${1##*/}" "$3" "$2" > "$1"
}
rarun() { # <cell> <gt> <tag> <idx> : one gate-2 pass-2 start over the rework worktree; its exit, plan and review listing kept
  local wt0="$WT"
  WT="$WRA"; gtrun "$1" "$2" "$3" 2 - "$4" 2 --pass 2; WT="$wt0"
  printf '%s\n' "$RC" > "$WD/$3.rc"
  rm -f "$WD/$3.plan"; [ ! -f "$P/$4-g2-p2.plan" ] || cp "$P/$4-g2-p2.plan" "$WD/$3.plan"
  ( cd "$RV" && for f in "${4%%-*}"[.-]*; do [ -f "$f" ] && printf '%s\n' "$f"; done ) > "$WD/$3.ls"
}
st_ra1() { # p1 APPROVED at B, p2 APPROVED at G1, a p3 .md.draft NEEDS_REWORK beside them: RA1
  g1f "$RV/5.1-code-review.md" APPROVED "$B"; g1f "$RV/5.1-code-review-p2.md" APPROVED "$G1"; g1f "$RV/5.1-code-review-p3.md.draft" NEEDS_REWORK "$G1"
  rarun "$1" "$2" ra1 5-1
  V_RA1=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/ra1.plan" && grep -qxF "rule-a-base: gate1 $G1 $RV/5.1-code-review-p2.md" "$WD/ra1.plan" \
    && grep -q '^gate-log: GATE1-SKIP' "$WD/ra1.plan" && V_RA1=1
  V_OPEN=$OPEN_SAME
}
st_ra0() { # the RA1 world without the p2 file: RA0
  rm -f "$RV/5.1-code-review-p2.md"
  rarun "$1" "$2" ra0 5-1
  V_RA0=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/ra0.plan" && grep -qxF "rule-a-base: qa $WK $RV/5-1-qa-validation.md" "$WD/ra0.plan" \
    && g1with "$WD/ra0.plan" 5.1-g1-p2.plan && V_RA0=1
  V_OPEN=$OPEN_SAME
}
st_ran() { # p9 APPROVED and p10 NEEDS_REWORK, both at G1: the numerically latest decides, RAN
  g1f "$RV/6.1-code-review-p9.md" APPROVED "$G1"; g1f "$RV/6.1-code-review-p10.md" NEEDS_REWORK "$G1"
  rarun "$1" "$2" ran 6-1
  V_RAN=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/ran.plan" && grep -qxF "rule-a-base: qa $WK $RV/6-1-qa-validation.md" "$WD/ran.plan" \
    && grep -qF "6.1-code-review-p10.md reads verdict=NEEDS_REWORK" "$WD/ran.plan" && g1with "$WD/ran.plan" 6.1-g1-p11.plan && V_RAN=1
  V_OPEN=$OPEN_SAME
}
st_rax() { # the re-review APPROVED at XS, on a side branch neither ancestor nor descendant of the QA sha: RAX
  g1f "$RV/7.1-code-review-p2.md" APPROVED "$XS"
  rarun "$1" "$2" rax 7-1
  V_RAX=0
  [ "$RC" = 1 ] && grep -q 'REFUSED gate1-review: .* not ancestor-related; refusing to guess' "$WD/rax.err" && grep -q '  remedy: repair the gate-1 review record of story 7\.1 (a full-range re-review pass' "$WD/rax.err" \
    && [ ! -e "$WD/rax.plan" ] && V_RAX=1
  V_OPEN=$OPEN_SAME
}
st_raa() { # gate-1 files under both the dot and the dash form: RAA
  g1f "$RV/8.1-code-review-p2.md" APPROVED "$G1"; g1f "$RV/8-1-code-review.md" APPROVED "$G1"
  rarun "$1" "$2" raa 8-1
  V_RAA=0
  [ "$RC" = 1 ] && grep -q 'REFUSED gate1-review: gate-1 review files sit under 2 index forms (8-1, 8\.1) .* ambiguous' "$WD/raa.err" && [ ! -e "$WD/raa.plan" ] && V_RAA=1
  V_OPEN=$OPEN_SAME
}
st_ram() { # the re-review a MERGED review (the real merge's output over the shards seed_priors built), every line naming G1: RAM
  awk -v g="$G1" '/^reviewed-sha:/ { print "reviewed-sha: " g; next } { print }' "$RV/1-1-code-review.md" > "$RV/9.1-code-review-p2.md"
  rarun "$1" "$2" ram 9-1
  V_RAM=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/ram.plan" && grep -qxF "rule-a-base: gate1 $G1 $RV/9.1-code-review-p2.md" "$WD/ram.plan" \
    && grep -q '^gate-log: GATE1-SKIP' "$WD/ram.plan" && V_RAM=1
  V_OPEN=$OPEN_SAME
}
# g3run <cell> <gt> <tag> <idx> <g3 sha> : gate 1 pass 2 over the rework worktree (frozen RSHA), after a gate-3 rework:
# the pass-1 gate-1 review APPROVED at G1 (so G1..RSHA, docs .md only, is the delta) and a g3 p1 plan naming <g3 sha>.
g3run() {
  local wt0="$WT"
  g1f "$RV/$4-code-review.md" APPROVED "$G1"
  printf 'story: %s\ngate: 3\npass: 1\nsha: %s\n' "$4" "$5" > "$P/$4-g3-p1.plan"
  WT="$WRA"; gtrun "$1" "$2" "$3" 2 - "$4" 1 --pass 2; WT="$wt0"
  rm -f "$WD/$3.plan"; [ ! -f "$P/$4-g1-p2.plan" ] || cp "$P/$4-g1-p2.plan" "$WD/$3.plan"
}
st_g3k() { # gate 3 judged G1, the rework after it is records only: G3K
  g3run "$1" "$2" g3k 10-1 "$G1"
  V_G3K=0
  [ "$RC" = 0 ] && grep -qx 'gate: skip' "$WD/g3k.plan" && grep -qx 'manifest: none' "$WD/g3k.plan" \
    && grep -q '^route: skip GATE1-SKIP: ' "$WD/g3k.plan" && [ "$(nshards "$WD/g3k.plan")" = 0 ] \
    && grep -qxF "rule-a-base: gate1 $G1 $RV/10-1-code-review.md" "$WD/g3k.plan" && grep -q '^next: gate-transition.sh 10-1 2 ' "$WD/g3k.plan" && V_G3K=1
  V_OPEN=$OPEN_SAME
}
st_g3c() { # gate 3 judged RSHA itself, so gate 1 at RSHA is the remedy gate 3 asked for: G3K's control
  g3run "$1" "$2" g3c 11-1 "$RSHA"
  V_G3C=0
  [ "$RC" = 0 ] && grep -qx 'gate: 1' "$WD/g3c.plan" && ! grep -q '^route: skip' "$WD/g3c.plan" \
    && grep -q '^gate-log: Rule A at gate 1: .* a re-review gate 3 asked for, so it runs$' "$WD/g3c.plan" && V_G3C=1
  V_OPEN=$OPEN_SAME
}
# --- gate 2 after a gate-3 rework (BL-1030) -------------------------------------------------------------------
# seed_g2g3 : worktrees off RSHA (the records-only commit after G1's code line), one frozen sha each: WR2 adds a docs .md
# (RSHA2), WRC a comment-only line in src/b.py, WRS a story-file edit outside its Dev Agent Record, WRD one inside it.
# The QA role file the merge's --read-verdict --gate qa lifts its verdict set from joins the lead checkout.
seed_g2g3() {
  local c q=""
  for c in "$_d/core/team-roles/qa.md" "$_d/.claude/team-roles/qa.md"; do [ -f "$c" ] && { q="$c"; break; }; done
  [ -n "$q" ] && cp "$q" "$L/.claude/team-roles/qa.md" || return 1
  WR2="$WD/wr2"; WRC="$WD/wrc"; WRS="$WD/wrs"; WRD="$WD/wrd"
  for c in "$WR2" "$WRC" "$WRS" "$WRD"; do gitw "$L" worktree add -q --detach "$c" "$RSHA" || return 1; done
  printf '# n2\n' > "$WR2/docs/n2.md" && gitw "$WR2" add docs/n2.md && gitw "$WR2" commit -qm n2 || return 1
  RSHA2="$(gitw "$WR2" rev-parse HEAD)" || return 1
  printf '# note\ndef b():\n    return 1\n' > "$WRC/src/b.py" && gitw "$WRC" commit -qam comment || return 1
  RSC="$(gitw "$WRC" rev-parse HEAD)" || return 1
  awk '/^## Dev Agent Record$/ { print "## Acceptance Criteria\n\nAC1 reworded.\n" } { print }' "$WRS/$STORY" > "$WD/story.ac" && cp "$WD/story.ac" "$WRS/$STORY" && gitw "$WRS" commit -qam ac || return 1
  RSS="$(gitw "$WRS" rev-parse HEAD)" || return 1
  awk '/^## Dev Agent Record$/ { print; print ""; print "Rework note."; next } { print }' "$WRD/$STORY" > "$WD/story.dar" && cp "$WD/story.dar" "$WRD/$STORY" && gitw "$WRD" commit -qam dar || return 1
  RSD="$(gitw "$WRD" rev-parse HEAD)" || return 1
  # The shape the arms need: G1 < RSHA < each frozen sha; the strict code class separates WK..RSHA2 (G1's code) from G1..RSHA2.
  { gitw "$WRA" merge-base --is-ancestor "$G1" "$RSHA" && gitw "$WRA" merge-base --is-ancestor "$RSHA" "$RSHA2" \
    && ! gitw "$WRA" merge-base --is-ancestor "$G1" "$WK"; } || return 1
}
qa_one() { # <file> <reviewed sha> <verdict> : a serial QA validation file
  printf '# QA Validation: %s\n\nreviewed-sha: %s\n\n## Verdict\n\n%s\n\n## Findings\n\nNone.\n' "${1##*/}" "$2" "$3" > "$1"
}
# g2g3run <cell> <gt> <tag> <idx> <worktree> <QA prior sha> <g3 sha or -> [verdict] : gate 2 pass 2 over <worktree>.
g2g3run() {
  local wt0="$WT" i="$4"
  qa_one "$RV/$i-qa-validation.md" "$6" "${8:-PASS}"
  [ "$7" = - ] || printf 'story: %s\ngate: 3\npass: 1\nsha: %s\n' "$i" "$7" > "$P/$i-g3-p1.plan"
  WT="$5"; gtrun "$1" "$2" "$3" 2 - "$i" 2 --pass 2; WT="$wt0"
  rm -f "$WD/$3.plan"; [ ! -f "$P/$i-g2-p2.plan" ] || cp "$P/$i-g2-p2.plan" "$WD/$3.plan"
}
# g2full <tag> <gate-log regex> : the pass wrote a gate-2 plan, no skip, and the gate-log line names the arm's own reason.
g2full() {
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/$1.plan" && ! grep -q '^route: skip' "$WD/$1.plan" && grep -qE "^gate-log: Rule A at gate 2: .*$2" "$WD/$1.plan"
}
st_sk() { # QA PASS at G1, g3 at RSHA, frozen RSHA2, records only: G2K
  g2g3run "$1" "$2" sk 12-1 "$WR2" "$G1" "$RSHA"
  V_G2K=0
  [ "$RC" = 0 ] && grep -qx 'gate: skip' "$WD/sk.plan" && grep -qx 'manifest: none' "$WD/sk.plan" \
    && grep -q '^route: skip GATE2-SKIP: ROUTE: ' "$WD/sk.plan" && [ "$(nshards "$WD/sk.plan")" = 0 ] \
    && grep -qxF "g3-base: gate2 go=$G1 g3=$RSHA p1" "$WD/sk.plan" && grep -q '^next: gate-transition.sh 12-1 3 ' "$WD/sk.plan" \
    && ! grep -q '^next:.* close' "$WD/sk.plan" && V_G2K=1
  V_OPEN=$OPEN_SAME
}
st_sr1() { # a comment-only code edit after the g3 sha: G2R1
  g2g3run "$1" "$2" sr1 12-2 "$WRC" "$G1" "$RSHA"
  V_G2R1=0; g2full sr1 'FULL: .*changes 1 code path\(s\), first src/b.py' && V_G2R1=1
  V_OPEN=$OPEN_SAME
}
st_sr2() { # GO -> code C -> g3 -> records -> frozen, an APPROVED gate-1 review at C: Rule A sees only the records: G2R2
  g1f "$RV/12-3-code-review.md" APPROVED "$G1"
  g2g3run "$1" "$2" sr2 12-3 "$WR2" "$WK" "$RSHA"
  V_G2R2=0
  g2full sr2 'FULL: .*changes 1 code path\(s\), first src/a.py' && grep -qxF "rule-a-base: gate1 $G1 $RV/12-3-code-review.md" "$WD/sr2.plan" && ! grep -qx 'gate: rerun' "$WD/sr2.plan" && V_G2R2=1
  V_OPEN=$OPEN_SAME
}
st_sr3() { # the frozen sha is the sha gate 3 judged: G2R3
  g2g3run "$1" "$2" sr3 12-4 "$WR2" "$G1" "$RSHA2"
  V_G2R3=0; g2full sr3 'FULL: the frozen sha is the sha gate 3 judged' && V_G2R3=1
  V_OPEN=$OPEN_SAME
}
st_sr4() { # the QA sha is not an ancestor of the g3 sha: G2R4
  g2g3run "$1" "$2" sr4 12-5 "$WR2" "$G1" "$WK"
  V_G2R4=0; g2full sr4 'FULL: the go-signal sha .* is not an ancestor of the gate-3 sha' && V_G2R4=1
  V_OPEN=$OPEN_SAME
}
st_sr5() { # the QA prior reads NEEDS_REWORK: G2R5
  g2g3run "$1" "$2" sr5 12-6 "$WR2" "$G1" "$RSHA" NEEDS_REWORK
  V_G2R5=0; g2full sr5 'QA file .* is not read as PASS' && V_G2R5=1
  V_OPEN=$OPEN_SAME
}
st_sr6() { # a story-file edit outside its Dev Agent Record: G2R6
  g2g3run "$1" "$2" sr6 12-7 "$WRS" "$G1" "$RSHA"
  V_G2R6=0; g2full sr6 'FULL: the story file .* changes outside its Dev Agent Record' && V_G2R6=1
  V_OPEN=$OPEN_SAME
}
st_sr7() { # no g3 plan: G2R7
  g2g3run "$1" "$2" sr7 12-8 "$WR2" "$G1" -
  V_G2R7=0
  [ "$RC" = 0 ] && grep -qx 'gate: 2' "$WD/sr7.plan" && ! grep -q '^route: skip' "$WD/sr7.plan" && ! grep -q 'Rule A at gate 2' "$WD/sr7.plan" && [ ! -e "$P/12-8-g3-p1.plan" ] && V_G2R7=1
  V_OPEN=$OPEN_SAME
}
st_sd() { # a story-file edit inside its Dev Agent Record, the canonical copy folded: G2D, G2R6's control
  local c0="$WD/story.canon"
  cp "$L/$STORY" "$c0" && cp "$WRD/$STORY" "$L/$STORY"
  g2g3run "$1" "$2" sd 12-9 "$WRD" "$G1" "$RSHA"
  cp "$c0" "$L/$STORY"
  V_G2D=0
  [ "$RC" = 0 ] && grep -qx 'gate: skip' "$WD/sd.plan" && grep -q '^route: skip GATE2-SKIP: ' "$WD/sd.plan" && V_G2D=1
  V_OPEN=$OPEN_SAME
}
st_sw1() { # pass 3 at gate 2 after the GATE2-SKIP at pass 2 (12-1): the prior is the pass-1 file: G2W1
  local wt0="$WT"
  WT="$WR2"; gtrun "$1" "$2" sw1 2 - 12-1 2 --pass 3; WT="$wt0"
  rm -f "$WD/sw1.plan"; [ ! -f "$P/12-1-g2-p3.plan" ] || cp "$P/12-1-g2-p3.plan" "$WD/sw1.plan"
  V_G2W1=0
  [ "$RC" = 0 ] && ! grep -q 'REFUSED prior-validation' "$WD/sw1.err" && grep -qxF "prior: $RV/12-1-qa-validation.md" "$WD/sw1.plan" && grep -qx 'gate: skip' "$WD/sw1.plan" && V_G2W1=1
  V_OPEN=$OPEN_SAME
}
st_sw2() { # pass 3 at gate 1 after the GATE1-SKIP at pass 2 (10-1, G3K): the prior is the pass-1 file: G2W2
  local wt0="$WT"
  WT="$WRA"; gtrun "$1" "$2" sw2 2 - 10-1 1 --pass 3; WT="$wt0"
  rm -f "$WD/sw2.plan"; [ ! -f "$P/10-1-g1-p3.plan" ] || cp "$P/10-1-g1-p3.plan" "$WD/sw2.plan"
  V_G2W2=0
  [ "$RC" = 0 ] && ! grep -q 'REFUSED prior-review' "$WD/sw2.err" && grep -qxF "prior: $RV/10-1-code-review.md" "$WD/sw2.plan" && grep -qx 'gate: skip' "$WD/sw2.plan" && V_G2W2=1
  V_OPEN=$OPEN_SAME
}
st_sw3() { # pass 3 at gate 2 after a DISPATCHED pass 2 (plan gate: 2) that left no QA file: the walk stops, prior-validation refuses: G2W3
  local wt0="$WT"
  qa_one "$RV/12-10-qa-validation.md" "$G1" PASS
  printf 'story: 12-10\ngate: 2\npass: 2\n' > "$P/12-10-g2-p2.plan"
  WT="$WR2"; gtrun "$1" "$2" sw3 2 - 12-10 2 --pass 3; WT="$wt0"
  V_G2W3=0
  [ "$RC" = 1 ] && grep -q 'REFUSED prior-validation' "$WD/sw3.err" && [ ! -e "$P/12-10-g2-p3.plan" ] && V_G2W3=1
  V_OPEN=$OPEN_SAME
}
st_g3x() { # gate 3, the H2 arm refusing: G3X
  gtrun "$1" "$2" g3x 2 validate-h2-attestation.sh 1-1 3 --transcript-dir "$WD/td"
  V_G3X=0
  [ "$RC" = 1 ] && grep -q 'REFUSED check-H2' "$WD/g3x.err" && [ ! -e "$P/1-1-g3-p1.plan" ] && [ "$OPEN_SAME" = 1 ] && V_G3X=1
}
st_g3q() { # gate 3, the Check 22 arm exiting 1: G3Q
  GT_FX_RC22=1 gtrun "$1" "$2" g3q 2 - 1-1 3 --transcript-dir "$WD/td"
  V_G3Q=0
  [ "$RC" = 1 ] && grep -q 'REFUSED check-22' "$WD/g3q.err" && [ "$OPEN_SAME" = 1 ] && V_G3Q=1
}
st_g3p() { # gate 3, the Check 22 arm exiting 3 (PRE-LEDGER): G3P
  GT_FX_RC22=3 gtrun "$1" "$2" g3p 2 - 1-1 3 --transcript-dir "$WD/td"
  V_G3P=0; X2="$(sed -n 's/^nonce: //p' "$P/1-1-g3-p1.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && grep -qxF "gate-log: Check 22 exit 3: PRE-LEDGER: 4 row(s) in ledger.jsonl, NONE of them S1." "$P/1-1-g3-p1.plan" \
    && grep -qxF "gate-log: Check 22 COUNTS: examined 0 S1 spawn row(s) of 4 in ledger.jsonl;" "$P/1-1-g3-p1.plan" \
    && [ "$(led22 "$X2")" = "SKIP reason=pre-ledger PRE-LEDGER: 4 row(s) in ledger.jsonl, NONE of them S1." ] && V_G3P=1
}
st_g3n() { # gate 3, the Check 22 arm exiting 3 from the NO ROLE-BOUND ROWS branch: G3N
  GT_FX_RC22=3 GT_FX_MSG22=norole gtrun "$1" "$2" g3n 2 - 1-1 3 --transcript-dir "$WD/td"
  V_G3N=0; X3="$(sed -n 's/^nonce: //p' "$P/1-1-g3-p1.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && grep -qxF "gate-log: Check 22 exit 3: NO ROLE-BOUND ROWS: EXAMINED NOTHING -- 2 S1 row(s) exist and NONE of them was judged" "$P/1-1-g3-p1.plan" \
    && ! grep -q 'PRE-LEDGER' "$P/1-1-g3-p1.plan" && V_G3N=1
}
# led22 <nonce> : the ledger's row 22 at <nonce> as `<result> <note>`, read from the file gate-checkpoint.sh writes.
led22() { awk -F'\t' '$1 == "22" { r = $2 " " $4 } END { print r }' "$L/_bmad-output/.gate-checkpoint/$1.tsv" 2> /dev/null; }
st_g3() { # gate 3, every arm passing: G3, G3A (the argv gate 3 hands rows 7 and 19m), and OPEN12's control
  : > "$WD/g3.argv"
  GT_FX_G3ARGV="$WD/g3.argv" gtrun "$1" "$2" g3 2 - 1-1 3 --transcript-dir "$WD/td"
  # The stub logs each call's argv, one line per call: 19m's --review must be the seeded gate-1 review (seed_priors,
  # under the lead root; the frozen worktree has none), row 7's --sprint the bare sprint and --lead-root the lead root.
  G3A_REV="$(awk '$1 == "19m" { for (i = 2; i < NF; i++) if ($i == "--review") print $(i + 1) }' "$WD/g3.argv")"
  G3A_SPR="$(awk '$1 == "7" { for (i = 2; i < NF; i++) if ($i == "--sprint") print $(i + 1) }' "$WD/g3.argv")"
  G3A_LR="$(awk '$1 == "7" { for (i = 2; i < NF; i++) if ($i == "--lead-root") print $(i + 1) }' "$WD/g3.argv")"
  # Row 5 (check-stories) and gate-transition.sh's derive half: --root the frozen worktree, --story the gated story file.
  G3A_5="$(awk -v w="$WT" -v s="${STORY##*/}" '$1 == "sprint-status.sh" { r = ""; t = ""; for (i = 2; i < NF; i++) { if ($i == "--root") r = $(i + 1); if ($i == "--story") t = $(i + 1) }
    sub(/.*\//, "", t); if (r == w && t == s) print $2 }' "$WD/g3.argv" | sort | tr '\n' ' ')"
  V_G3A=0
  [ "$G3A_REV" = "$L/docs/reviews/s1/1-1-code-review.md" ] && [ -f "$G3A_REV" ] && [ "$G3A_SPR" = 1 ] && [ "$G3A_LR" = "$L" ] \
    && [ "$G3A_5" = "check-stories derive-stories " ] && V_G3A=1
  V_G3=0; X="$(sed -n 's/^nonce: //p' "$P/1-1-g3-p1.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && [ -n "$X" ] && [ "$(head -1 "$OPEN")" = "$X" ] && [ "$X" != "$(head -1 "$WD/open.pre")" ] \
    && WLP="$(sed -n 's/^worklist: //p' "$P/1-1-g3-p1.plan")" && [ "$(cut -f1 "$WLP" 2> /dev/null | tr '\n' ' ')" = "1 2 3 5j 6 8 9 10 11 11a 22r " ] \
    && grep -q '^steering-count: ' "$P/1-1-g3-p1.plan" && [ "$(led22 "$X")" = "PASS validate-spawn-ledger.sh --sprint 1 exit 0" ] && V_G3=1
  # G3L: the plan carries gate-run.sh arms's LEAD-ROWS as `lead-rows:` right after `nonce:`, and stdout ends on the owed line.
  V_G3L=0
  [ "$V_G3" = 1 ] && [ "$(grep -A1 '^nonce: ' "$P/1-1-g3-p1.plan" | tail -1)" = "lead-rows: 13 H1" ] \
    && [ "$(tail -1 "$WD/g3.out")" = "lead rows owed at $X: 13 H1 -- record each: scripts/ai-dlc/gate-checkpoint.sh --nonce $X record <id> <PASS|FAIL|SKIP> <note; a SKIP cites the path:line of its clause>" ] \
    && [ "$(grep -cxF "$P/1-1-g3-p1.plan" "$WD/g3.out")" = 1 ] && V_G3L=1
  V_OPENC=0; [ "$OPEN_SAME" = 0 ] && V_OPENC=1
}
st_cx() { # close over a 26 FAIL ledger: CLOSEX
  if [ -n "$X" ]; then sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$X" record 26 FAIL > /dev/null 2>&1; fi
  gtrun "$1" "$2" cx 2 - 1-1 close
  V_CLOSEX=0
  [ "$RC" = 1 ] && grep -q "no '26 PASS' row" "$WD/cx.err" && [ ! -e "$P/1-1-gclose-p1.plan" ] && V_CLOSEX=1
}
st_c() { # close once 26 PASS is recorded: CLOSE
  if [ -n "$X" ]; then sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$X" record 26 PASS > /dev/null 2>&1; fi
  gtrun "$1" "$2" c 2 - 1-1 close
  V_CLOSE=0
  [ "$RC" = 0 ] && [ -n "$X" ] && grep -qx 'gate: close' "$P/1-1-gclose-p1.plan" && grep -qxF "nonce: $X" "$P/1-1-gclose-p1.plan" && V_CLOSE=1
}
# seed_v <nonce> <gate_series_id> [check id] : a gate-adjudication verdict at <nonce>, and its ledger carrying
# <check id> PASS (26 by default). Story 2-1 has no g3 plan and no slugged verdict, so only the sprint-scoped
# fallback can name its nonce; story 3-1 has a slugged verdict OLDER than the storyless one, so a fallback taken
# before the slug lookup would pick the storyless nonce.
seed_v() {
  mkdir -p "$L/_bmad-output/gate-adjudication"
  printf '{\n  "schema_id": "GATE_ADJUDICATION_VERDICT v1",\n  "gate_type": "implementation",\n  "gate_series_id": "%s",\n  "gate_nonce": "%s",\n  "verdicts": []\n}\n' \
    "$2" "$1" > "$L/_bmad-output/gate-adjudication/$1.verdict.json"
  sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$1" record "${3:-26}" PASS > /dev/null 2>&1
}
NM0=implementation-20260130T000000Z; NM1=implementation-20260201T000000Z; NM2=implementation-20260202T000000Z; NM3=implementation-20260131T000000Z; NM9=implementation-20260209T000000Z; NM4=implementation-20260201T120000Z
st_cmx() { # close, story 2-1, the newest storyless s1 verdict's ledger has no 26 row: CLOSEMX
  # OLDER than NM1, storyless, same sprint, 26 PASS: a fallback that skips a verdict lacking 26 PASS closes on it.
  seed_v "$NM0" "implementation-s1-20260130T000000Z"
  seed_v "$NM1" "implementation-s1-20260201T000000Z" 5
  # The newest verdict of all is sprint 12's, storyless, with 26 PASS: a sprint match by prefix would close on it.
  seed_v "$NM9" "implementation-s12-20260209T000000Z"
  # Newer than NM1, same sprint, 26 PASS, but ANOTHER story's slug: a fallback admitting a slug would close 2-1 on it.
  seed_v "$NM4" "implementation-story4x1-s1-20260201T120000Z"
  gtrun "$1" "$2" cmx 2 - 2-1 close
  V_CLOSEMX=0
  [ "$RC" = 1 ] && grep -qF "REFUSED close: the gate-3 ledger for nonce $NM1 has no '26 PASS' row" "$WD/cmx.err" \
    && [ ! -e "$P/2-1-gclose-p1.plan" ] && V_CLOSEMX=1
}
st_cm() { # close, story 2-1, a newer storyless s1 verdict whose ledger carries 26 PASS: CLOSEM
  seed_v "$NM2" "implementation-s1-20260202T000000Z"
  gtrun "$1" "$2" cm 2 - 2-1 close
  V_CLOSEM=0
  [ "$RC" = 0 ] && grep -qx 'gate: close' "$P/2-1-gclose-p1.plan" && grep -qxF "nonce: $NM2" "$P/2-1-gclose-p1.plan" \
    && grep -q '^gate3-scope: sprint-scoped gate 3 ' "$P/2-1-gclose-p1.plan" && V_CLOSEM=1
}
st_cp() { # close, story 3-1, its slugged verdict older than the storyless one: CLOSEP
  seed_v "$NM3" "implementation-story3x1-s1-20260131T000000Z"
  gtrun "$1" "$2" cp 2 - 3-1 close
  V_CLOSEP=0
  [ "$RC" = 0 ] && grep -qxF "nonce: $NM3" "$P/3-1-gclose-p1.plan" && ! grep -q '^gate3-scope:' "$P/3-1-gclose-p1.plan" && V_CLOSEP=1
}
# G3W: gate 3 for story 1-4, the Check 22 arm exiting 4 with one named VIOLATION line and its RECORDED line (the
# stub's GT_FX_RC22=4 output): admitted, a nonce minted into OPEN, the RECORDED gate-log line and the header's
# check22-waiver line recorded. G3Q (rc 1, no lines) is its refusing twin.
C22HDR='[S1-CHECK22-GT-OVERRIDE] fixture waiver'
# The naming entry, seeded just before G3W: trailing blanks on one body line and a trailing blank line, which the
# digest's normalisation drops. Every status is in the closed set: gate 3's row 2c runs the real vocabulary script here. C22DG is that normalised entry's blob id, the digest gate 3 must record.
c22_entry() {
  mkdir -p "$L/docs/escalations" || return 1
  { printf '# Escalations\n\n## %s\n**Status:** OVERRIDDEN\nNames toolu_GTX1.   \n%s\n\n' "$C22HDR" "${1:-}"
    printf '## [S1-OTHER] another entry\n**Status:** DECIDED_AUTONOMOUSLY\n'; } > "$L/docs/escalations/pending.md"
}
C22DG="$(printf '## %s\n**Status:** OVERRIDDEN\nNames toolu_GTX1.\n' "$C22HDR" | git hash-object --stdin)"
[ -n "$C22DG" ] || { echo "FIXTURE BROKEN: git hash-object gave no digest" >&2; exit 2; }
st_g3w() {
  GT_FX_RC22=4 gtrun "$1" "$2" g3w 2 - 1-4 3 --transcript-dir "$WD/td"
  V_G3W=0; Y="$(sed -n 's/^nonce: //p' "$P/1-4-g3-p1.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && [ -n "$Y" ] && [ "$(head -1 "$OPEN")" = "$Y" ] \
    && grep -qxF "gate-log: Check 22 exit 4: RECORDED: every one of the 1 violation(s) is named by a current-sprint OVERRIDDEN entry in docs/escalations/pending.md." "$P/1-4-g3-p1.plan" \
    && [ "$(grep -c '^check22-waiver: ' "$P/1-4-g3-p1.plan")" = 1 ] && grep -qxF "check22-waiver: $C22HDR digest=$C22DG" "$P/1-4-g3-p1.plan" \
    && [ "$(led22 "$Y")" = "SKIP reason=new-waiver $C22HDR" ] && V_G3W=1
}
# g3x22 <cell> <tag> <idx> : one gate 3 with the Check 22 arm exiting 4 on C22HDR. Sets G (the nonce) and V22 (row 22).
g3x22() {
  GT_FX_RC22=4 gtrun "$1" "$GT3" "$2" 2 - "$3" 3 --transcript-dir "$WD/td"
  G="$(sed -n 's/^nonce: //p' "$P/$3-g3-p1.plan" 2> /dev/null)"; V22="$(led22 "$G")"
}
st_g3u() { # 1-4 recorded the header with this digest but has not closed (1-1's close plan names another nonce): G3U
  g3x22 "$1" g3u 1-5
  V_G3U=0
  [ "$RC" = 0 ] && [ -n "$G" ] && [ -f "$P/1-1-gclose-p1.plan" ] && grep -qxF "check22-waiver: $C22HDR digest=$C22DG" "$P/1-5-g3-p1.plan" \
    && [ "$V22" = "SKIP reason=new-waiver $C22HDR" ] && V_G3U=1
}
# c22v <check id> <verdict> [waiver_id] : story 1-4's verdict at nonce Y (C22VN when set), carrying one check verdict.
c22v() {
  local n="${C22VN:-$Y}"
  mkdir -p "$L/_bmad-output/gate-adjudication"
  jq -n --arg n "$n" --arg c "$1" --arg v "$2" --arg w "${3:-}" '{schema_id: "GATE_ADJUDICATION_VERDICT v1", gate_type: "implementation",
    gate_series_id: "implementation-story1x4-s1-20260301T000000Z", gate_nonce: $n,
    verdicts: [{check_id: $c, verdict: $v} + (if $w == "" then {} else {waiver_id: $w} end)]}' \
    > "$L/_bmad-output/gate-adjudication/$n.verdict.json"
}
st_g3s() { # 1-4 closed on the header with this digest: 1-6's row 22 is WAIVED and 22r stays on the worklist: G3S
  g3x22 "$1" g3s 1-6; S="$G"
  V_G3S=0
  [ "$RC" = 0 ] && [ -n "$S" ] && grep -qxF "nonce: $Y" "$P/1-4-gclose-p1.plan" && [ "$V22" = "WAIVED $C22HDR" ] \
    && grep -qxF "gate-log: Check 22 WAIVED: every header is standing (an earlier closed gate 3 of sprint 1 recorded it with the same entry digest): $C22HDR" "$P/1-6-g3-p1.plan" \
    && [ "$(cut -f1 "$(sed -n 's/^worklist: //p' "$P/1-6-g3-p1.plan")" 2> /dev/null | grep -cx '22r')" = 1 ] && V_G3S=1
}
st_cws() { # close 1-6 over a 22r PASS verdict: row 22 WAIVED asks no waiver again: CLOSEWS (CLOSEWP is its refusing twin)
  if [ -n "$S" ]; then sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$S" record 26 PASS > /dev/null 2>&1; fi
  C22VN="$S" c22v 22r PASS
  gtrun "$1" "$2" cws 2 - 1-6 close
  V_CLOSEWS=0
  [ "$RC" = 0 ] && [ -n "$S" ] && grep -qxF "nonce: $S" "$P/1-6-gclose-p1.plan" \
    && grep -qxF "check22: row 22 WAIVED in the gate-3 ledger for nonce $S: a standing waiver, decided by script" "$P/1-6-gclose-p1.plan" && V_CLOSEWS=1
}
st_g3d() { # the entry body edited after 1-4 and 1-6 closed on it: a new digest, so a new waiver: G3D
  V_G3D=0
  c22_entry "Amended after the close." || return 1
  g3x22 "$1" g3d 1-7
  [ "$RC" = 0 ] && [ -n "$G" ] && grep -qF "check22-waiver: $C22HDR digest=" "$P/1-7-g3-p1.plan" \
    && ! grep -qxF "check22-waiver: $C22HDR digest=$C22DG" "$P/1-7-g3-p1.plan" && [ "$V22" = "SKIP reason=new-waiver $C22HDR" ] && V_G3D=1
}
st_g3sn() { # G3SA's near-miss: the filtered runs exit 3 (the entry absent from both trees): REFUSED check-5, no plan: G3SN
  GT_FX_RC5=3 gtrun "$1" "$2" g3sn 2 - 1-9 3 --transcript-dir "$WD/td"
  V_G3SN=0
  [ "$RC" = 1 ] && grep -q 'REFUSED check-5' "$WD/g3sn.err" && [ ! -e "$P/1-9-g3-p1.plan" ] && V_G3SN=1
}
st_g3sa() { # gate 3 for 1-9 with the filtered sprint-status.sh runs exiting 5 (entry absent from the story worktree): G3SA
  GT_FX_RC5=5 gtrun "$1" "$2" g3sa 2 - 1-9 3 --transcript-dir "$WD/td"
  V_G3SA=0; G="$(sed -n 's/^nonce: //p' "$P/1-9-g3-p1.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && [ -n "$G" ] \
    && grep -qxF "gate-log: Check 5 derive-stories --check --story ${STORY##*/}: SKIP reason=story-absent (entry absent from the story worktree $WT)" "$P/1-9-g3-p1.plan" \
    && [ "$(awk -F'\t' '$1 == "5" { print $2 }' "$L/_bmad-output/.gate-checkpoint/$G.tsv" 2> /dev/null)" = SKIP ] && V_G3SA=1
}
st_cwp() { # close after G3W over a check 22r PASS verdict: CLOSEWP
  if [ -n "$Y" ]; then sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$Y" record 26 PASS > /dev/null 2>&1; fi
  c22v 22r PASS
  gtrun "$1" "$2" cwp 2 - 1-4 close
  V_CLOSEWP=0
  [ "$RC" = 1 ] && grep -qF "REFUSED close: gate 3 recorded Check 22 exit 4" "$WD/cwp.err" && grep -qF "(read: 'PASS" "$WD/cwp.err" \
    && [ ! -e "$P/1-4-gclose-p1.plan" ] && V_CLOSEWP=1
}
st_cww() { # the same close over check 22 FAIL_WAIVED with the recorded header as waiver_id: CLOSEWW
  c22v 22r FAIL_WAIVED "$C22HDR"
  gtrun "$1" "$2" cww 2 - 1-4 close
  V_CLOSEWW=0
  [ "$RC" = 0 ] && [ -n "$Y" ] && grep -qx 'gate: close' "$P/1-4-gclose-p1.plan" && grep -qxF "nonce: $Y" "$P/1-4-gclose-p1.plan" && V_CLOSEWW=1
}
# --- a gate-3 re-arm keeps the earlier nonce's plan (BL-1186 item 14) ---------------------------------------------
# ASIDE reads the plans G3, G3P and G3N left (three gate-3 starts at story 1-1 pass 1, three nonces); no start of its own.
st_aside() {
  V_ASIDE=0
  # Nonces have one-second resolution, so two back-to-back arms may share one: no inequality is asserted.
  [ -n "$X" ] && [ -n "$X2" ] && [ -n "$X3" ] \
    && grep -qxF "nonce: $X" "$P/1-1-g3-p1.plan.$X" && grep -qxF "nonce: $X2" "$P/1-1-g3-p1.plan.$X2" \
    && grep -qxF "nonce: $X3" "$P/1-1-g3-p1.plan" && V_ASIDE=1
}
asides11() { # the 1-1 pass-1 and pass-2 asides on disk, one name per line (builtins only)
  local f
  for f in "$P/1-1-g3-p1.plan."* "$P/1-1-g3-p2.plan."*; do [ -e "$f" ] && printf '%s\n' "${f##*/}"; done
  return 0
}
st_anew() { # gate 3 at a NEW pass (1-1 pass 2): the run adds no aside, the pass-1 plan keeps its own name: ANEW
  local a0
  a0="$(asides11)"
  gtrun "$1" "$2" anew 2 - 1-1 3 --pass 2 --transcript-dir "$WD/td"
  V_ANEW=0; X4="$(sed -n 's/^nonce: //p' "$P/1-1-g3-p2.plan" 2> /dev/null)"
  [ "$RC" = 0 ] && [ -n "$X4" ] && grep -qxF "nonce: $X3" "$P/1-1-g3-p1.plan" \
    && [ "$(asides11)" = "$a0" ] && V_ANEW=1
}
# g3pl <idx> <pass> <sha> <nonce> [extra plan lines...] : a g3 plan in write_plan's line order.
g3pl() {
  local f="$P/$1-g3-p$2.plan" i="$1" p="$2" s="$3" n="$4" l; shift 4
  { printf 'story: %s\ngate: 3\npass: %s\nsha: %s\nworktree: %s\nmanifest: none\nroute: gate3 adjudicator\nnonce: %s\n' "$i" "$p" "$s" "$WT" "$n"
    for l in "$@"; do printf '%s\n' "$l"; done; } > "$f"
}
# ng_plan <plan dir> <idx> <gate> <pass> <sha> [gate value] : a gate-1 or gate-2 plan in write_plan's line order, its
# worktree WT and its brief inputs base B and story-file STORY (BL-1186 3c, NGC and NGM).
ng_plan() {
  printf 'story: %s\ngate: %s\npass: %s\nsha: %s\nworktree: %s\nmanifest: none\nroute: serial fixture\nbase: %s\nstory-file: %s\n' \
    "$2" "${6:-$3}" "$4" "$5" "$WT" "$B" "$STORY" > "$1/$2-g$3-p$4.plan"
}
NC2=implementation-20260310T000000Z; NC10=implementation-20260311T000000Z
H2HDR='[S1-CHECK22-GT-P2] pass-2 waiver'; H10HDR='[S1-CHECK22-GT-P10] pass-10 waiver'
st_cten() { # close over g3 plans at p2 and p10: the highest pass by NUMBER binds the nonce and the Check 22 record: CLOSE10
  g3pl 14-1 2 "$WK" "$NC2" 'gate-log: Check 22 exit 4: RECORDED: pass 2.' "check22-waiver: $H2HDR"
  g3pl 14-1 10 "$WK" "$NC10" 'gate-log: Check 22 exit 4: RECORDED: pass 10.' "check22-waiver: $H10HDR"
  sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$NC2" record 26 PASS > /dev/null 2>&1
  sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce "$NC10" record 26 PASS > /dev/null 2>&1
  jq -n --arg n "$NC10" --arg w "$H10HDR" '{schema_id: "GATE_ADJUDICATION_VERDICT v1", gate_type: "implementation",
    gate_series_id: "implementation-story14x1-s1-20260311T000000Z", gate_nonce: $n, verdicts: [{check_id: 22, verdict: "FAIL_WAIVED", waiver_id: $w}]}' \
    > "$L/_bmad-output/gate-adjudication/$NC10.verdict.json"
  # The glob lists p10 before p2, so a last-in-glob reader takes pass 2: the seeds must give that reader another answer.
  [ "$(cd "$P" && LC_ALL=C ls 14-1-g3-p*.plan | tail -1)" = 14-1-g3-p2.plan ] && [ "$H2HDR" != "$H10HDR" ] \
    || { echo "FIXTURE BROKEN: CLOSE10's seeds do not separate the highest pass from the last in glob order" >&2; exit 2; }
  gtrun "$1" "$2" cten 2 - 14-1 close
  V_CLOSE10=0
  [ "$RC" = 0 ] && grep -qx 'gate: close' "$P/14-1-gclose-p1.plan" && grep -qxF "nonce: $NC10" "$P/14-1-gclose-p1.plan" && V_CLOSE10=1
}
N13=implementation-20260312T000000Z
st_arule() { # a same-pass re-arm over a g3 plan naming G1, then gate 1 pass 2 over the rework: Rule A reads the CURRENT plan: ARULE
  g1f "$RV/13-1-code-review.md" APPROVED "$G1"
  g3pl 13-1 1 "$G1" "$N13"
  gtrun "$1-g3" "$GT3" arule3 2 - 13-1 3 --transcript-dir "$WD/td"
  V_ARULE3="$RC"
  local wt0="$WT"
  WT="$WRA"; gtrun "$1-g1" "$GTR" arule1 2 - 13-1 1 --pass 2; WT="$wt0"
  V_ARULE=0
  # The aside names G1 (gate 1 would answer GATE1-SKIP from it); the current plan names WK, which G1 is not below.
  [ "$V_ARULE3" = 0 ] && grep -qxF "sha: $G1" "$P/13-1-g3-p1.plan.$N13" && grep -qxF "sha: $WK" "$P/13-1-g3-p1.plan" \
    && [ "$RC" = 0 ] && grep -qx 'gate: 1' "$P/13-1-g1-p2.plan" && grep -qF "names $WK, which does not descend from the pass 1 reviewed-sha $G1" "$P/13-1-g1-p2.plan" && V_ARULE=1
}

echo "gate-transition:"
printf 'HERMETIC-CONSUMED %s\n' "$GT"
printf 'HERMETIC-CONSUMED %s\n' "$HOOK"
printf 'HERMETIC-CONSUMED core/scripts/validate-handoff-evidence.sh\nHERMETIC-CONSUMED core/scripts/record-only-diff.sh\n'
printf 'HERMETIC-CONSUMED core/scripts/gate-checkpoint.sh\nHERMETIC-CONSUMED core/scripts/partition-review-diff.sh\n'
printf 'HERMETIC-CONSUMED %s\n' "$SCR/merge-review-shards.sh"
printf '  subject %s\n' "$GT"


# --- the plain run ----------------------------------------------------------------------------
new_world "$T/w"; _nw=$?
[ "$_nw" = 0 ] || { echo "FIXTURE BROKEN: the story world did not build (build_world, the worktree, the live OPEN or a standalone --map)" >&2; exit 2; }
mk_tree "$T/real" || { echo "FIXTURE BROKEN: the gate-3 stub tree did not build" >&2; exit 2; }
GT3="$T/real/stub/core/scripts/gate-transition.sh"
# The real-subject cells start the unmutated COPY at $T/real/core/scripts, never $GT itself: installed, $GT is
# scripts/ai-dlc/gate-transition.sh, which the counter cannot match to the core/scripts/gate-transition.sh row, so
# a counted consumer run measured 8 of 16 and failed J3/C2/C3 (story-evidence-scaffold starts its mk_tree copy too).
GTR="$T/real/core/scripts/gate-transition.sh"
cmp -s "$GTR" "$GT" || { echo "FIXTURE BROKEN: the real-subject copy $GTR is not byte-identical to $GT" >&2; exit 2; }
# The guard likewise: installed, $HOOK is .claude/hooks/ai-dlc-dispatch-guard.sh, which the counter cannot match to
# the core/hooks/ai-dlc-dispatch-guard.sh row, so JOIN starts a whole copy of the hooks directory beside $GTR's tree.
mkdir -p "$T/real/core/hooks" && cp -R "$(dirname "$HOOK")/." "$T/real/core/hooks/" \
  || { echo "FIXTURE BROKEN: the hooks copy at $T/real/core/hooks did not build" >&2; exit 2; }
GH="$T/real/core/hooks/ai-dlc-dispatch-guard.sh"
cmp -s "$GH" "$HOOK" || { echo "FIXTURE BROKEN: the guard copy $GH is not byte-identical to $HOOK" >&2; exit 2; }
[ -s "$WD/sa2" ] && grep -q '^SERIAL: ' "$WD/sa8" && [ -n "$(shards "$WD/sa8n")" ] \
  || { echo "FIXTURE BROKEN: the standalone maps do not separate the threshold world (sa2, sa8 SERIAL, sa8n partitioned)" >&2; exit 2; }
O12=1

GTCLI=cli-usage:2; gtrun usage "$GTR" usage 2 - 1-1 9
GTCLI=cli-g1:0
st_g1 g1 "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_MAP" = 1 ] && ok "MAP gate-1 plan carries $(grep -c . "$WD/g1.shards") shard line(s), cmp-equal to a standalone --map with --exclude-captures" \
  || bad "MAP gate-1 rc=$RC: plan shard lines differ from the standalone --map, or are absent ($(head -3 "$WD/g1.err" | tr '\n' ' '))"
sed '1s/^./X/' "$WD/sa2" > "$WD/sa2.alt"
cmp -s "$WD/g1.shards" "$WD/sa2.alt" && bad "MAP control: a one-byte-altered map is still cmp-equal" || ok "MAP control: a one-byte-altered standalone map is NOT cmp-equal to the plan"
st_join join
[ "$J_OK" = 1 ] && ok "JOIN the real guard ALLOWS a sharded code-reviewer brief citing the plan gate-transition.sh printed ($(head -1 "$WD/g1.out" | sed "s#^$L/##"))" \
  || bad "JOIN the program's own plan read $J_ODEC from the guard (rc $J_OGRC): $(printf '%s' "$J_OWHY" | cut -c1-240)"
[ "$J_SHA" = 1 ] && ok "JOIN control: the byte-identical brief citing the plan's wrong-sha twin is DENIED (partition manifest)" \
  || bad "JOIN control: the wrong-sha twin was not denied on the partition manifest"
[ "$J_NO" = 1 ] && ok "JOIN control: the same brief with no gate-plan line is DENIED" || bad "JOIN control: the no-plan brief was not denied for its missing gate-plan line"
[ "$J_DIFF" = 1 ] && ok "JOIN control: the allow and wrong-sha briefs differ only in their gate-plan line" || bad "JOIN control: the allow and wrong-sha briefs differ outside the gate-plan line"
[ "$J_TWIN" = "jok jsha " ] && ok "JOIN CLI: the command-line guard answers as the in-process pass does for the allow (jok) and the deny (jsha) brief, stdout, stderr and exit each byte-equal" \
  || bad "JOIN CLI: the command-line twin differs from the in-process pass; the twins that agreed: '${J_TWIN}' (want 'jok jsha ')"

st_g1x g1x "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_MAPX" = 1 ] && ok "MAPX at min-files 8 the plan reads manifest: none, no shard line, route: serial $(cut -c1-48 "$WD/sa8")..." \
  || bad "MAPX rc=$RC: plan is not the standalone SERIAL answer ($(grep -E '^(manifest|route):' "$P/1-8-g1-p1.plan" 2> /dev/null | tr '\n' ' '))"
[ "$(nshards "$WD/sa8n")" -gt 0 ] && ok "MAPX control: the same tree WITHOUT --exclude-captures partitions ($(nshards "$WD/sa8n") shard lines)" \
  || bad "MAPX control: without --exclude-captures the tree does not partition, so MAPX cannot discriminate"

GTCLI=cli-g2s:1
st_g2s g2s "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_DAR" = 1 ] && ok "DAR stale Dev Agent Record: exit 1, REFUSED dar-fold, and the pre-seeded plan is gone (no plan on disk)" \
  || bad "DAR rc=$RC: $(grep -c 'REFUSED dar-fold' "$WD/g2s.err") dar-fold line(s), plan on disk: $([ -e "$P/1-1-g2-p1.plan" ] && echo yes || echo no)"

st_g2 g2 "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_DARC" = 1 ] && ok "DAR control: once the record is folded the same gate exits 0 and writes its plan" || bad "DAR control: folded gate 2 rc=$RC, $(head -3 "$WD/g2.err" | tr '\n' ' ')"
[ "$V_RECP" = 1 ] && ok "RECP the lead record's partition-sha equals the manifest's sha line ($WK)" \
  || bad "RECP the lead record's partition-sha does not equal the manifest sha (rc=$RC)"
mkdir -p "$WT/docs/reviews/s1/shards/1-1-qa-validation-000000000000"
( cd "$L" && ip_pass m-recp 1 "$WD/neg.out" "$WD/neg.err" "$SCR/merge-review-shards.sh" mrs_main --record-partition "$WT/docs/reviews/s1/shards/1-1-qa-validation-000000000000" )
nrc=$?
cat "$WD/neg.out" >> "$WD/neg.err" # the refusal is a command-line cell too: its stdout, stderr and status agree in both runs
[ "$nrc" != 0 ] && grep -q 'no manifest' "$WD/neg.err" && ok "RECP control: --record-partition on a shard dir --map never wrote refuses 'no manifest' (rc=$nrc)" \
  || bad "RECP control: --record-partition without a manifest did not refuse (rc=$nrc)"

st_g2r g2r "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_RERUN" = 1 ] && ok "RERUN GATE1-RERUN at gate 2 pass 2: gate 1 runs together, a gate: 2 plan naming the written gate-1 plan" \
  || bad "RERUN rc=$RC: $(grep -E '^(gate|manifest|route):' "$P/1-1-g2-p2.plan" 2> /dev/null | tr '\n' ' ')"
st_g2k g2k "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_RERUNC" = 1 ] && ok "RERUN control: GATE1-SKIP at gate 2 pass 2 writes gate: 2 with $(nshards "$P/1-1-g2-p2.plan") shard lines" \
  || bad "RERUN control rc=$RC: $(head -3 "$WD/g2k.err" | tr '\n' ' ')"
seed_priors || { echo "FIXTURE BROKEN: the pass-1 priors did not build (the real merge-review-shards.sh merge over MID's shards refused: $(head -2 "$WD/merge.out" | tr '\n' ' '))" >&2; exit 2; }
# The seeds separate what the arms need: the real merge wrote more than one line naming one sha, the A A B A A copy
# names two, and the backticked QA prior reads one distinct value only once normalised.
[ "$(grep -c '^reviewed-sha:' "$L/docs/reviews/s1/1-1-code-review.md")" -ge 2 ] && [ "$(nrs "$L/docs/reviews/s1/1-1-code-review.md")" = 1 ] \
  && [ "$(nrs "$L/docs/reviews/s1/1-2-code-review.md")" = 2 ] && [ "$(nrs "$L/docs/reviews/s1/1-5-code-review.md")" = 1 ] \
  && [ "$(grep -c '^reviewed-sha: .* (base ' "$L/docs/reviews/s1/1-5-code-review.md")" = "$(grep -c '^reviewed-sha:' "$L/docs/reviews/s1/1-5-code-review.md")" ] && [ "$MID" != "$B" ] && [ "$MID" != "$WK" ] \
  && [ "$(awk '/^reviewed-sha:/ { print $2 }' "$L/docs/reviews/s1/4-1-qa-validation.md" | sort -u | grep -c .)" = 2 ] \
  && [ "$(nrs "$L/docs/reviews/s1/4-1-qa-validation.md")" = 1 ] \
  || { echo "FIXTURE BROKEN: the seeded priors do not separate one distinct value from two, or raw from normalised" >&2; exit 2; }
st_pm pm "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_PRIORM" = 1 ] && ok "PRIORM gate 1 pass 2 over a real merged prior ($(grep -c '^reviewed-sha:' "$L/docs/reviews/s1/1-1-code-review.md") reviewed-sha lines, one sha): plan written, its prior line names the file, the manifest base is the prior's sha" \
  || bad "PRIORM rc=$RC: $(head -2 "$WD/pm.err" | tr '\n' ' ') base=$(mbase "$P/1-1-g1-p2.plan")"
st_pd pd "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_PRIORD" = 1 ] && ok "PRIORD control: the same prior with its middle line naming the base exits 1, REFUSED prior-review naming 2 distinct values, no plan" \
  || bad "PRIORD rc=$RC: $(head -2 "$WD/pd.err" | tr '\n' ' ')"
st_px px "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_PRIORX" = 1 ] && ok "PRIORX gate 1 pass 2 over a prior whose lines read 'reviewed-sha: <sha> (base <sha>)': exit 1, REFUSED prior-review naming a value that is not a hex object name, no plan" \
  || bad "PRIORX rc=$RC: $(head -2 "$WD/px.err" | tr '\n' ' ')"
st_fe fe "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_FENCE" = 1 ] && ok "FENCE a fenced reviewed-sha naming the base is not read: gate 1 pass 2 proceeds with manifest base $(printf '%s' "$MID" | cut -c1-12)" \
  || bad "FENCE rc=$RC: $(head -2 "$WD/fe.err" | tr '\n' ' ')"
st_fc fc "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_FENCEC" = 1 ] && ok "FENCE control: a prior whose only reviewed-sha line is fenced exits 1, REFUSED prior-review naming no line outside a fence" \
  || bad "FENCE control rc=$RC: $(head -2 "$WD/fc.err" | tr '\n' ' ')"
st_qm qm "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_QAM" = 1 ] && ok "QAM gate 2 pass 2 over a merged QA prior, three lines naming the frozen sha (one backticked): gate: 2 with $(nshards "$P/4-1-g2-p2.plan") shard lines" \
  || bad "QAM rc=$RC: $(head -2 "$WD/qm.err" | tr '\n' ' ')"
st_qd qd "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_QAD" = 1 ] && ok "QAD control: a merged QA prior naming WK, B, WK exits 1, REFUSED prior-validation naming 2 distinct values, no plan" \
  || bad "QAD rc=$RC: $(head -2 "$WD/qd.err" | tr '\n' ' ')"
# BL-926's receipt reads the outputs the PRIORM, PRIORD, QAM and QAD starts above left on disk; it starts no subject.
bash "$HERE/receipt-bl926.sh" "$WD" "$L" "$P" > "$WD/r926.out" 2>&1; r926=$?
case "$r926" in
  0) sed -n '1p' "$WD/r926.out"; ok "BL-926 receipt: the multi-line identical priors proceed and the distinct-value priors refuse" ;;
  9) echo "FIXTURE BROKEN: receipt-bl926.sh refused to measure: $(head -1 "$WD/r926.out")" >&2; exit 2 ;;
  *) bad "BL-926 receipt exited $r926: $(tr '\n' ' ' < "$WD/r926.out" | cut -c1-300)" ;;
esac
# --- Rule A's gate-1 candidate (BL-931): six starts of the real subject, then BL-931's receipt over their outputs ----
seed_ra || { echo "FIXTURE BROKEN: the Rule A rework world did not build (the worktree off WK, its two commits, or the lifted role files)" >&2; exit 2; }
for s in ra1:RA1 ra0:RA0 ran:RAN rax:RAX raa:RAA ram:RAM; do
  t="${s%%:*}"; a="${s#*:}"
  "st_$t" "$t" "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
  eval "v=\$V_$a"
  if [ "$v" = 1 ]; then
    ok "$a gate 2 pass 2 over the Rule A world: $(grep -E '^(gate|rule-a-base):' "$WD/$t.plan" 2> /dev/null | tr '\n' ' ')$(grep -m1 'REFUSED' "$WD/$t.err" | cut -c1-120)"
  else bad "$a rc=$RC: $(grep -E '^(gate|rule-a-base|next):' "$WD/$t.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/$t.err" | tr '\n' ' ' | cut -c1-400)"; fi
done
bash "$HERE/receipt-bl931.sh" "$WD" "$RV" > "$WD/r931.out" 2>&1; r931=$?
case "$r931" in
  0) sed -n '1p' "$WD/r931.out"; ok "BL-931 receipt: an APPROVED latest gate-1 re-review of the rework is Rule A's base, and the next: line names the gate-1 index form" ;;
  9) echo "FIXTURE BROKEN: receipt-bl931.sh refused to measure: $(head -1 "$WD/r931.out")" >&2; exit 2 ;;
  *) bad "BL-931 receipt exited $r931: $(tr '\n' ' ' < "$WD/r931.out" | cut -c1-300)" ;;
esac
st_g3k g3k "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G3K" = 1 ] && ok "G3K gate 1 pass 2 after a gate-3 rework over a records-only delta: gate: skip, route: skip GATE1-SKIP, no shard line" \
  || bad "G3K rc=$RC: $(grep -E '^(gate|route|rule-a-base|next|gate-log):' "$WD/g3k.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-400) $(head -3 "$WD/g3k.err" | tr '\n' ' ' | cut -c1-300)"
st_g3c g3c "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G3C" = 1 ] && ok "G3K control: the same pass at the sha gate 3 judged is the remedy gate 3 asked for: gate: 1, a seat" \
  || bad "G3K control rc=$RC: $(grep -E '^(gate|route|gate-log):' "$WD/g3c.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-400) $(head -3 "$WD/g3c.err" | tr '\n' ' ' | cut -c1-300)"
seed_g2g3 || { echo "FIXTURE BROKEN: the gate-2-after-gate-3 world did not build (qa.md, the four worktrees off RSHA, or G1 < RSHA < RSHA2 and G1 not below WK)" >&2; exit 2; }
st_sk sk "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G2K" = 1 ] && ok "G2K gate 2 pass 2 after a gate-3 rework over a records-only delta from the QA sha: gate: skip, route: skip GATE2-SKIP, no shard line, next: names gate 3" \
  || bad "G2K rc=$RC: $(grep -E '^(gate|route|g3-base|next|gate-log):' "$WD/sk.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-400) $(head -3 "$WD/sk.err" | tr '\n' ' ' | cut -c1-300)"
for s in sr1:G2R1:"a comment-only code edit after the g3 sha" sr2:G2R2:"GO -> code -> g3 -> records with an APPROVED gate-1 review at the code commit (the delta from GO carries the code)" \
         sr3:G2R3:"the frozen sha is the g3 sha" sr4:G2R4:"the QA sha is not an ancestor of the g3 sha" sr5:G2R5:"the QA prior reads NEEDS_REWORK" \
         sr6:G2R6:"a story-file edit outside its Dev Agent Record" sr7:G2R7:"no g3 plan" sd:G2D:"a story-file edit inside its Dev Agent Record (G2R6's control) skips"; do
  t="${s%%:*}"; r="${s#*:}"; a="${r%%:*}"; w="${r#*:}"
  "st_$t" "$t" "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
  eval "v=\$V_$a"
  if [ "$v" = 1 ]; then ok "$a gate 2 pass 2 after a gate-3 rework, $w: $(grep -E '^(gate|route):' "$WD/$t.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-120)"
  else bad "$a rc=$RC ($w): $(grep -E '^(gate|route|rule-a-base|gate-log: Rule A at gate 2)' "$WD/$t.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-300) $(grep -o 'Rule A at gate 2.*' "$WD/$t.plan" 2> /dev/null | cut -c1-400) $(head -3 "$WD/$t.err" | tr '\n' ' ' | cut -c1-300)"; fi
done
st_sw1 sw1 "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G2W1" = 1 ] && ok "G2W1 gate 2 pass 3 after a GATE2-SKIP at pass 2 reads the pass-1 QA file: no prior-validation refusal, a gate: skip plan naming that file" \
  || bad "G2W1 rc=$RC: $(grep -E '^(gate|prior):' "$WD/sw1.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/sw1.err" | tr '\n' ' ' | cut -c1-300)"
st_sw2 sw2 "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G2W2" = 1 ] && ok "G2W2 gate 1 pass 3 after a GATE1-SKIP at pass 2 reads the pass-1 review file: no prior-review refusal, a gate: skip plan naming that file" \
  || bad "G2W2 rc=$RC: $(grep -E '^(gate|prior):' "$WD/sw2.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/sw2.err" | tr '\n' ' ' | cut -c1-300)"
st_sw3 sw3 "$GTR"; [ "$V_OPEN" = 1 ] || O12=0
[ "$V_G2W3" = 1 ] && ok "G2W3 gate 2 pass 3 after a dispatched pass 2 with no QA file while the pass-1 file exists: exit 1, REFUSED prior-validation, no plan" \
  || bad "G2W3 rc=$RC: $(head -3 "$WD/sw3.err" | tr '\n' ' ' | cut -c1-300) plan $([ -e "$P/12-10-g2-p3.plan" ] && echo present || echo absent)"
[ "$O12" = 1 ] && ok "OPEN12 the live OPEN is byte-identical across every gate-1 and gate-2 run" || bad "OPEN12 a gate-1 or gate-2 run moved the live OPEN"

# Gate 3 asks the gate-2 freeze: 1-1's newest gate-2 plan is pass 2 at WK, so its QA record stands before any gate 3.
qa_one "$RV/1-1-qa-validation-p2.md" "$WK" PASS || { echo "FIXTURE BROKEN: 1-1's pass-2 QA record" >&2; exit 2; }
st_g3x g3x "$GT3"
[ "$V_G3X" = 1 ] && ok "G3X gate 3 with the H2 arm refusing: exit 1, no g3 plan, OPEN byte-identical" \
  || bad "G3X rc=$RC: plan $([ -e "$P/1-1-g3-p1.plan" ] && echo present || echo absent), OPEN same=$OPEN_SAME"

st_g3q g3q "$GT3"
[ "$V_G3Q" = 1 ] && ok "G3Q gate 3 with the Check 22 arm exiting 1: exit 1, REFUSED check-22, OPEN byte-identical" \
  || bad "G3Q rc=$RC: $(head -3 "$WD/g3q.err" | tr '\n' ' ')"

st_g3 g3 "$GT3"
[ "$V_G3" = 1 ] && ok "G3 gate 3 passing: exit 0, the plan carries nonce: $X, and OPEN now reads it" \
  || bad "G3 rc=$RC nonce=[$X]: $(head -3 "$WD/g3.err" | tr '\n' ' ')"
[ "$V_G3L" = 1 ] && ok "G3L the gate-3 plan carries lead-rows: 13 H1 after nonce:, and stdout ends on 'lead rows owed at $X: 13 H1 -- record each: ...' after the plan path" \
  || bad "G3L plan: $(grep -E '^(nonce|lead-rows):' "$P/1-1-g3-p1.plan" 2> /dev/null | tr '\n' ' ') last stdout line: $(tail -1 "$WD/g3.out" | cut -c1-200)"
[ "$V_G3A" = 1 ] && ok "G3A gate 3 hands 19m --review the seeded review ($(printf '%s' "$G3A_REV" | sed "s#^$L/##")), row 7 --sprint $G3A_SPR --lead-root the lead root, and check 5's check-stories and derive-stories --root the worktree --story the gated story" \
  || bad "G3A 19m --review [$G3A_REV] (want $L/docs/reviews/s1/1-1-code-review.md), 7 --sprint [$G3A_SPR] --lead-root [$G3A_LR] (want $L), check 5 on the worktree [$G3A_5] (want check-stories derive-stories); argv log: $(tr '\n' '|' < "$WD/g3.argv" 2> /dev/null | cut -c1-400)"
[ "$V_OPENC" = 1 ] && ok "OPEN12 control: the gate-3 open moves OPEN" || bad "OPEN12 control: gate 3 left OPEN unchanged, so OPEN12 cannot discriminate"

# NGC's story: 16-1 of sprint 1, gate 1 APPROVED and gate 2 PASS at WK, no g3 plan (BL-1186 3c).
ng_plan "$P" 16-1 1 1 "$WK" && ng_plan "$P" 16-1 2 1 "$WK" && g1f "$RV/16-1-code-review.md" APPROVED "$WK" && qa_one "$RV/16-1-qa-validation.md" "$WK" PASS \
  || { echo "FIXTURE BROKEN: NGC's story 16-1 did not seed" >&2; exit 2; }
NGCL="next: scripts/ai-dlc/gate-transition.sh 16-1 3 -C $WT --base $B --sprint 1 --story-file $STORY --transcript-dir <transcript dir>"
st_cx cx "$GTR"
[ "$V_CLOSEX" = 1 ] && ok "CLOSEX close over a 26 FAIL ledger: exit 1, no '26 PASS' row refused, no close plan" \
  || bad "CLOSEX rc=$RC: $(head -2 "$WD/cx.err" | tr '\n' ' ')"

st_c c "$GTR"
[ "$V_CLOSE" = 1 ] && ok "CLOSE close with 26 PASS: exit 0, gate: close, nonce: $X" || bad "CLOSE rc=$RC: $(head -2 "$WD/c.err" | tr '\n' ' ')"
[ "$RC" = 0 ] && [ "$(head -1 "$WD/c.out")" = "$P/1-1-gclose-p1.plan" ] && grep -qxF "$NGCL" "$WD/c.out" \
  && ok "NGC a successful close prints its plan path, then the gate-3 next: line for story 16-1, whose gates 1 and 2 passed" \
  || bad "NGC rc=$RC: the close's stdout is not its plan path then '$NGCL': $(tr '\n' '|' < "$WD/c.out" | cut -c1-400)"
grep -q '^next: ' "$WD/cx.out" && bad "NGC control: the refused close (CLOSEX) printed a next: line: $(grep -m1 '^next: ' "$WD/cx.out")" \
  || ok "NGC control: the refused close (CLOSEX) prints no next: line over the same plans"
st_g3p g3p "$GT3"
[ "$V_G3P" = 1 ] && ok "G3P gate 3 with the Check 22 arm exiting 3 (PRE-LEDGER): exit 0, g3 plan written, it carries the PRE-LEDGER gate-log line" \
  || bad "G3P rc=$RC: $(head -3 "$WD/g3p.err" | tr '\n' ' ')"
st_g3n g3n "$GT3"
[ "$V_G3N" = 1 ] && ok "G3N gate 3 with the Check 22 arm exiting 3 (NO ROLE-BOUND ROWS): exit 0, the plan carries that message and no PRE-LEDGER" \
  || bad "G3N rc=$RC: $(head -3 "$WD/g3n.err" | tr '\n' ' ')"
st_cmx cmx "$GTR"
[ "$V_CLOSEMX" = 1 ] && ok "CLOSEMX close over a storyless s1 verdict whose ledger lacks 26 PASS: exit 1, REFUSED close, no close plan (a newer s12 verdict with 26 PASS is not taken)" \
  || bad "CLOSEMX rc=$RC: $(head -2 "$WD/cmx.err" | tr '\n' ' ')"
st_cm cm "$GTR"
[ "$V_CLOSEM" = 1 ] && ok "CLOSEM close with no g3 plan over the newest storyless implementation-s1 verdict with 26 PASS: exit 0, gate: close, nonce: $NM2, a gate3-scope line" \
  || bad "CLOSEM rc=$RC: $(head -2 "$WD/cm.err" | tr '\n' ' ')"
st_cp cp "$GTR"
[ "$V_CLOSEP" = 1 ] && ok "CLOSEP a story-slug verdict ($NM3) wins over a newer storyless one ($NM2): no gate3-scope line" \
  || bad "CLOSEP rc=$RC: $(grep -E '^(nonce|gate3-scope):' "$P/3-1-gclose-p1.plan" 2> /dev/null | tr '\n' ' ') $(head -2 "$WD/cp.err" | tr '\n' ' ')"
c22_entry || { echo "FIXTURE BROKEN: cannot seed docs/escalations/pending.md" >&2; exit 2; }
st_g3w g3w "$GT3"
[ "$V_G3W" = 1 ] && ok "G3W gate 3 with the Check 22 arm exiting 4 (RECORDED, one named VIOLATION line, the header new to the sprint): exit 0, nonce: $Y in the plan and OPEN, the RECORDED gate-log line, one 'check22-waiver: $C22HDR digest=<entry digest>' line, ledger row 22 SKIP reason=new-waiver" \
  || bad "G3W rc=$RC nonce=[$Y] row22=[$(led22 "$Y")]: $(grep -E '^(gate-log: Check 22|check22-waiver)' "$P/1-4-g3-p1.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/g3w.err" | tr '\n' ' ')"
grep -qxF "gate-log: FREEZE-UNPINNED: no gate-2 plan for 1-4 in sprint 1: the gate-2 freeze was not checked" "$P/1-4-g3-p1.plan" && ! grep -q 'FREEZE-UNPINNED' "$P/1-1-g3-p1.plan" \
  && ok "FSU gate 3 for a story with no gate-2 plan (G3W's 1-4) goes on, its plan carrying the FREEZE-UNPINNED gate-log line; 1-1's, with one, carries none" \
  || bad "FSU 1-4: $(grep 'FREEZE' "$P/1-4-g3-p1.plan" 2> /dev/null) 1-1: $(grep 'FREEZE' "$P/1-1-g3-p1.plan" 2> /dev/null)"
st_g3u g3u
[ "$V_G3U" = 1 ] && ok "G3U gate 3 on the header 1-4 recorded with the same digest while 1-4 has not closed (another story's close plan stands): row 22 SKIP reason=new-waiver, not WAIVED" \
  || bad "G3U rc=$RC row22=[$V22]: $(grep '^check22-waiver' "$P/1-5-g3-p1.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/g3u.err" | tr '\n' ' ')"
st_cwp cwp "$GTR"
[ "$V_CLOSEWP" = 1 ] && ok "CLOSEWP close after G3W with 26 PASS and a check 22r PASS verdict: exit 1, REFUSED close naming the exit-4 record and reading 'PASS', no close plan" \
  || bad "CLOSEWP rc=$RC: $(head -2 "$WD/cwp.err" | tr '\n' ' ')"
st_cww cww "$GTR"
[ "$V_CLOSEWW" = 1 ] && ok "CLOSEWW the same close over check 22r FAIL_WAIVED with waiver_id the recorded header (the plan line's digest suffix dropped): exit 0, gate: close, nonce: $Y" \
  || bad "CLOSEWW rc=$RC: $(head -2 "$WD/cww.err" | tr '\n' ' ')"
st_g3s g3s
[ "$V_G3S" = 1 ] && ok "G3S gate 3 on the header 1-4 closed on, digest unchanged: row 22 WAIVED $C22HDR, the WAIVED gate-log line, 22r still on the worklist" \
  || bad "G3S rc=$RC row22=[$V22]: $(grep -E '^(gate-log: Check 22|check22-waiver|worklist)' "$P/1-6-g3-p1.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/g3s.err" | tr '\n' ' ')"
st_cws cws "$GTR"
[ "$V_CLOSEWS" = 1 ] && ok "CLOSEWS close of 1-6 over a 22r PASS verdict with row 22 WAIVED: exit 0, its nonce, the check22 WAIVED line" \
  || bad "CLOSEWS rc=$RC: $(head -2 "$WD/cws.err" | tr '\n' ' ')"
st_g3d g3d
[ "$V_G3D" = 1 ] && ok "G3D gate 3 after the entry body changed: a new digest on the plan line, row 22 SKIP reason=new-waiver" \
  || bad "G3D rc=$RC row22=[$V22]: $(grep '^check22-waiver' "$P/1-7-g3-p1.plan" 2> /dev/null | tr '\n' ' ') $(head -3 "$WD/g3d.err" | tr '\n' ' ')"
st_g3sn g3sn "$GT3"
[ "$V_G3SN" = 1 ] && ok "G3SN gate 3 with the filtered derive-stories exiting 3 (entry absent from both trees): exit 1, REFUSED check-5, no g3 plan" \
  || bad "G3SN rc=$RC: $(head -3 "$WD/g3sn.err" | tr '\n' ' ') plan $([ -e "$P/1-9-g3-p1.plan" ] && echo present || echo absent)"
st_g3sa g3sa "$GT3"
[ "$V_G3SA" = 1 ] && ok "G3SA gate 3 with the filtered check-stories and derive-stories exiting 5: exit 0, the g3 plan written with the story-absent SKIP gate-log line, ledger row 5 SKIP" \
  || bad "G3SA rc=$RC: row5=[$(awk -F'\t' '$1 == "5"' "$L/_bmad-output/.gate-checkpoint/$G.tsv" 2> /dev/null | tr '\t' ' ')] $(grep '^gate-log: Check 5' "$P/1-9-g3-p1.plan" 2> /dev/null) $(head -3 "$WD/g3sa.err" | tr '\n' ' ')"
st_aside
[ "$V_ASIDE" = 1 ] && ok "ASIDE three gate-3 arms at 1-1 pass 1: the plan reads the newest nonce and each earlier nonce's plan stands at 1-1-g3-p1.plan.<nonce>" \
  || bad "ASIDE nonces [$X] [$X2] [$X3]: $(cd "$P" && ls 1-1-g3-p1.plan* 2> /dev/null | tr '\n' ' ')"
st_anew anew "$GT3"
[ "$V_ANEW" = 1 ] && ok "ANEW gate 3 at a new pass (1-1 pass 2, nonce $X4): no plan is set aside, the pass-1 plan keeps its own name and nonce" \
  || bad "ANEW rc=$RC nonce=[$X4]: $(cd "$P" && ls 1-1-g3-p* 2> /dev/null | tr '\n' ' ') $(head -2 "$WD/anew.err" | tr '\n' ' ')"
mkdir -p "$L/_bmad-output/gate-adjudication"
st_cten cten "$GTR"
[ "$V_CLOSE10" = 1 ] && ok "CLOSE10 close over g3 plans at pass 2 and pass 10: binds pass 10's nonce and reads pass 10's check22-waiver record" \
  || bad "CLOSE10 rc=$RC: $(grep '^nonce:' "$P/14-1-gclose-p1.plan" 2> /dev/null) $(head -2 "$WD/cten.err" | tr '\n' ' ')"
st_arule arule
[ "$V_ARULE" = 1 ] && ok "ARULE gate 1 pass 2 after a same-pass gate-3 re-arm: Rule A reads the current plan's sha, not the set-aside plan's" \
  || bad "ARULE g3 rc=$V_ARULE3 g1 rc=$RC: $(cd "$P" && ls 13-1-* 2> /dev/null | tr '\n' ' ') $(grep -E '^(gate|gate-log: Rule A)' "$P/13-1-g1-p2.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-300) $(head -2 "$WD/arule3.err" "$WD/arule1.err" | tr '\n' ' ' | cut -c1-300)"
N15=implementation-20260313T000000Z; WT0="$WT"; WT="$WR2"
ng_plan "$P" 15-1 2 1 "$G1" && qa_one "$RV/15-1-qa-validation.md" "$G1" PASS && g3pl 15-1 1 "$WK" implementation-20260312T120000Z && g3pl 15-1 2 "$RSHA" "$N15" \
  || { echo "FIXTURE BROKEN: FSA's story 15-1 did not seed" >&2; exit 2; }
gtrun fsa3 "$GT3" fsa3 2 - 15-1 3 --pass 2 --transcript-dir "$WD/td"; FSA3="$RC$OPEN_SAME"
gtrun fsa2 "$GTR" fsa2 2 - 15-1 2 --pass 2; WT="$WT0"
[ "$FSA3" = 11 ] && grep -q 'REFUSED freeze: FREEZE-VOID: ' "$WD/fsa3.err" && [ -f "$P/15-1-g3-p1.plan" ] && [ ! -e "$P/15-1-g3-p2.plan" ] && [ -f "$P/15-1-g3-p2.plan.$N15" ] \
  && [ "$RC" = 0 ] && grep -qx 'gate: skip' "$P/15-1-g2-p2.plan" && grep -qxF "g3-base: gate2 go=$G1 g3=$RSHA p2" "$P/15-1-g2-p2.plan" \
  && ok "FSA a refused gate-3 --pass 2 re-arm leaves p2 set aside beside a current p1: gate 2 pass 2 answers GATE2-SKIP from the set-aside p2's sha" \
  || bad "FSA gate 3 rc/open=$FSA3 gate 2 rc=$RC: $(cd "$P" && ls 15-1-* | tr '\n' ' ') $(grep -E '^(gate|g3-base|gate-log: Rule A at gate 2)' "$P/15-1-g2-p2.plan" 2> /dev/null | tr '\n' ' ' | cut -c1-300) $(head -2 "$WD/fsa3.err" "$WD/fsa2.err" | tr '\n' ' ' | cut -c1-400)"

# --- NEXT-GATE3 (BL-1186 3c): the real merge-review-shards.sh merge, its MERGED: line followed by the gate-3 next: lines -----
#   NGM  sprint 7, eight stories, one property apart: the merge writes story 1-1's gate-1 review (APPROVED, its gate 2
#        PASS) from seed_priors' 1-1 shard set, whose directory name binds the index, and prints exactly the next: lines for 1-1, 21-6 (GATE1-SKIP plan, gate 2 PASS), 21-7 (a g3 plan at G1, gates 1 and 2
#        re-passed at pass 2 on RSHA: `--pass 2`) and 21-8 (its gate-1 plan and review under the dot form 21.8), in that
#        order, and none for 21-2 (QA NEEDS_REWORK), 21-3 (gate 1 NEEDS_REWORK), 21-4 (a g3 plan at RSHA, after both
#        gates at G1) or 21-5 (its newest gate-2 plan a `gate: skip` GATE2-SKIP plan, with no QA file at its pass, which
#        names its own next: line).
#        control: NGC's refused close; the base program prints the MERGED: line alone.
NGP="$L/_bmad-output/implementation-artifacts/s7/gate-transition"; NGR="$L/docs/reviews/s7"
mkdir -p "$NGP" "$NGR" || { echo "FIXTURE BROKEN: NGM's sprint-7 directories" >&2; exit 2; }
{ ng_plan "$NGP" 1-1 1 1 "$WK" && ng_plan "$NGP" 1-1 2 1 "$WK" && qa_one "$NGR/1-1-qa-validation.md" "$WK" PASS \
  && ng_plan "$NGP" 21-2 1 1 "$WK" && ng_plan "$NGP" 21-2 2 1 "$WK" && g1f "$NGR/21-2-code-review.md" APPROVED "$WK" && qa_one "$NGR/21-2-qa-validation.md" "$WK" NEEDS_REWORK \
  && ng_plan "$NGP" 21-3 1 1 "$WK" && ng_plan "$NGP" 21-3 2 1 "$WK" && g1f "$NGR/21-3-code-review.md" NEEDS_REWORK "$WK" && qa_one "$NGR/21-3-qa-validation.md" "$WK" PASS \
  && ng_plan "$NGP" 21-4 1 1 "$G1" && ng_plan "$NGP" 21-4 2 1 "$G1" && g1f "$NGR/21-4-code-review.md" APPROVED "$G1" && qa_one "$NGR/21-4-qa-validation.md" "$G1" PASS \
  && printf 'story: 21-4\ngate: 3\npass: 1\nsha: %s\n' "$RSHA" > "$NGP/21-4-g3-p1.plan" \
  && ng_plan "$NGP" 21-5 1 1 "$WK" && ng_plan "$NGP" 21-5 2 1 "$WK" && g1f "$NGR/21-5-code-review.md" APPROVED "$WK" && qa_one "$NGR/21-5-qa-validation.md" "$WK" PASS \
  && ng_plan "$NGP" 21-5 2 2 "$WK" skip \
  && ng_plan "$NGP" 21-6 1 1 "$WK" skip && ng_plan "$NGP" 21-6 2 1 "$WK" && qa_one "$NGR/21-6-qa-validation.md" "$WK" PASS \
  && ng_plan "$NGP" 21-7 1 1 "$G1" && ng_plan "$NGP" 21-7 2 1 "$G1" && g1f "$NGR/21-7-code-review.md" APPROVED "$G1" && qa_one "$NGR/21-7-qa-validation.md" "$G1" PASS \
  && printf 'story: 21-7\ngate: 3\npass: 1\nsha: %s\n' "$G1" > "$NGP/21-7-g3-p1.plan" \
  && ng_plan "$NGP" 21-7 1 2 "$RSHA" && ng_plan "$NGP" 21-7 2 2 "$RSHA" && g1f "$NGR/21-7-code-review-p2.md" APPROVED "$RSHA" && qa_one "$NGR/21-7-qa-validation-p2.md" "$RSHA" PASS \
  && ng_plan "$NGP" 21.8 1 1 "$WK" && ng_plan "$NGP" 21-8 2 1 "$WK" && g1f "$NGR/21.8-code-review.md" APPROVED "$WK" && qa_one "$NGR/21-8-qa-validation.md" "$WK" PASS; } \
  || { echo "FIXTURE BROKEN: NGM's sprint-7 plans and reviews did not seed" >&2; exit 2; }
for _i in 1-1 21-6 '21-7 3 --pass 2' 21-8; do
  case "$_i" in *' '*) _s="${_i%% *} 3 --pass 2" ;; *) _s="$_i 3" ;; esac
  printf 'next: scripts/ai-dlc/gate-transition.sh %s -C %s --base %s --sprint 7 --story-file %s --transcript-dir <transcript dir>\n' "$_s" "$WT" "$B" "$STORY"
done > "$WD/ngm.want"
( cd "$L" && AI_DLC_PROJECT_ROOT="$L" IP_RM="$NGR/1-1-code-review.md" ip_pass m-ngm 1 "$WD/ngm.out" "$WD/ngm.err" "$SCR/merge-review-shards.sh" mrs_main "$WT/docs/reviews/s1/shards/1-1-code-review-$(printf '%s' "$MID" | cut -c1-12)" \
    --gate code-review --out "$NGR/1-1-code-review.md" )
NGRC=$?
cat "$WD/ngm.err" >> "$WD/ngm.out" # the MERGED run is the command-line cell of a merge
grep '^next: ' "$WD/ngm.out" > "$WD/ngm.got"
[ "$NGRC" = 0 ] && grep -q "^MERGED: $NGR/1-1-code-review.md verdict=APPROVED " "$WD/ngm.out" && cmp -s "$WD/ngm.got" "$WD/ngm.want" \
  && ok "NGM the merge's MERGED: line is followed by exactly the gate-3 next: lines for 1-1, 21-6, 21-7 (--pass 2) and 21-8 of sprint 7" \
  || bad "NGM rc=$NGRC: $(head -1 "$WD/ngm.out" | cut -c1-200); next: lines got [$(tr '\n' '|' < "$WD/ngm.got" | cut -c1-700)] want [$(cut -d' ' -f3-5 "$WD/ngm.want" | tr '\n' '|')]"

# --- GATE-RUN (BL-819): the real gate-run.sh over a toy world, and GM3's binding -----------------------------------
# One toy root (a copy of the skill tree, schemas, a whole copy of the scripts directory plus three stub arms) and a
# gate `toy` of gate_type planning: a legacy script row (2a) and the judgment row 1. Each arm names the opposite twin.
#   GRF  a seeded legacy FAIL with two failing lines: exit 1, exactly one REMEDY line naming 2a and both offenders
#        (x:3 and y:7), no nonce, no OPEN marker, no worklist.
#        control: GRO.
#   GRO  the clean near-miss: exit 0, an ADJUDICATE line naming the worklist, and the printed GATE-RESULT ids equal the
#        arms file's ids; the ledger carries 2a PASS and 1 PENDING; row 2a's {STEP} is filled with the --step value.
#        control: GRF.
#   GRN  a native arm printing PASS with examined=0: exit 1, `examined-nothing`, no nonce. control: GRO (examined=4 passes).
#   GRC1 close with no snapshot on disk: exit 1, no gate-log entry, OPEN still set. control: GRC2.
#   GRC2 the same close once the snapshot exists: exit 0, exactly ONE `## Gate Log:` entry, OPEN cleared (D4). control: GRC1.
#   GRCP that close's snapshot held a lead activity line quoting `(nonce <n>)` and the last_gate_passed text: the op still
#        ran (last_gate_passed set, its activity line written). control: GRC3 (the op's own write is what skips a retry).
#   GRCE the snapshot after GRC3 moved on to a later gate: re-applying GRN's op leaves both position fields and the one
#        activity line as they are. Twin: that line gone and the field still GRN's: skipped too. control: GRCP (the op runs).
#   GRW22 the ledger carries `22 WAIVED` (gate-transition.sh's row, on no arms row): GRC2 still exits 0, and the
#        close writes one GATE_METRIC row 22 FAIL_WAIVED naming the first header, and a gate-log row. control: GRM.
#   GRWT that close's GATE-RUN line counts row 22 WAIVED and judgment row 1's FAIL_WAIVED (its waiver verified
#        against the transcript dir close is given) as waived=2, appended after pending=, apart from pass=4.
#   GRFW that close keeps row 1's FAIL_WAIVED verdict FAIL_WAIVED with its waiver_id in GATE_METRIC and the gate log;
#        the ledger records it PASS. control: GRM (26 PASS).
#   GRLR the arms run that GRC1/GRC2 close prints `LEAD-ROWS: H1` (toy's one lead row; 12/14/15/failure never owed) before
#        its ADJUDICATE line. GXA below holds the extension half (armed ZA absent, unarmed ZU owed).
#   GRCX close GRN while OPEN names another nonce, the snapshot on disk: exit 2 naming both nonces, and the snapshot is
#        byte-identical, no gate log and no metrics exist (nothing was written). control: GRC2 (OPEN = GRN closes).
#   GA*  a second toy nonce GAN (fixed, past) seeded from GRN's arms record, its verdict FAILing judgment row 1:
#        GAL  H1 unrecorded beside the FAIL (two refusals): exit 1, OPEN kept.  GAE  a verdict with a foreign
#        schema_id (an envelope refusal, validator exit 1): OPEN kept.  GAC  an in-force SUPPRESSED entry naming 1,
#        close given no transcript dir (the carve-out cannot verify): OPEN kept.  GAS  the per-check FAIL alone: exit 1,
#        OPEN cleared, the `closed on a FAIL verdict` line, a REMEDY 26 naming the re-dispatch and never
#        `re-run gate-run.sh close`, no gate-log entry added. Each near-miss is GAS's control (GAL and GAE keep the
#        `re-run gate-run.sh close` REMEDY).
#   GB1  arms --gate toy4 (gate_type story) while toy's GAN is open: exit 2 naming GAN and toy, OPEN and the gate-run
#        directory unchanged.  GB2  arms --gate toy over GAN (a same-gate re-arm): exit 0, OPEN moves. control of GB1.
#   GMX  validate-gate-manifest.sh over a skill tree whose planning.arms lost row 37: exit 1, GM3 names 37. control: GMO.
#   GMO  the same tree with the row restored: exit 0. GMB, over the same run: CARRY-BIND ok, its counts equal to the ones
#        taken here from the copied map and schema.
#   GMBX the copied map's carry_exclude lost one transient member and one excepted member and gained a stray: exit 1,
#        CARRY-BIND names each of the three and nothing else. control: GMB.
#   GMBN the schema removed from the copy (GM4O's run): the "not compared" line and no CARRY-BIND ok. control: GMB.
GRW="$T/gr"; GRR="$GRW/root"
SKD="$(dirname "$(dirname "$STEPF")")"
GRSCH=""; for _c in "$_d/core/schemas" "$_d/.claude/schemas"; do [ -d "$_c" ] && { GRSCH="$_c"; break; }; done
mkdir -p "$GRW/core/scripts" "$GRR/.claude/skills" "$GRR/_bmad-output/implementation-artifacts" || { echo "FIXTURE BROKEN: gate-run toy world" >&2; exit 2; }
# Every whole-skills copy (skx_list) omits the two research-citations files.
skx_list
mkdir -p "$GRR/.claude/skills/ai-dlc" || { echo "FIXTURE BROKEN: gate-run toy skills dir" >&2; exit 2; }
scr_list; cp -R "${SCRX[@]}" "$GRW/core/scripts/" && cp -R "${SKX[@]}" "$GRR/.claude/skills/ai-dlc/" && cp -R "$GRSCH" "$GRR/.claude/schemas" || { echo "FIXTURE BROKEN: gate-run toy copies" >&2; exit 2; }
world_repo "$GRR" > /dev/null 2>&1 || { echo "FIXTURE BROKEN: gate-run toy repo" >&2; exit 2; }
printf '#!/usr/bin/env bash\necho "FAIL seeded offender at x:3"\necho "  context for x:3"\necho "FAIL second offender at y:7"\nexit 1\n' > "$GRW/core/scripts/stub-fail.sh"
printf '#!/usr/bin/env bash\necho "ok fine $*"\n' > "$GRW/core/scripts/stub-ok.sh"
printf '#!/usr/bin/env bash\necho "GATE-ARM 25 PASS examined=0 f:1 read nothing"\n' > "$GRW/core/scripts/stub-n0.sh"
printf '#!/usr/bin/env bash\necho "GATE-ARM 25 PASS examined=4 f:1 read four"\n' > "$GRW/core/scripts/stub-n4.sh"
for _gp in gate-run validate-gate-manifest validate-gate-adjudication; do printf 'HERMETIC-CONSUMED core/scripts/%s.sh\n' "$_gp"; done
GRA="$GRR/.claude/skills/ai-dlc/gates/toy.arms"
gr_arms() { printf '# gate_type: planning\n1\tjudgment\t-\t-\n2a\tscript\t%s\tlegacy\n%s\n' "$1" "$2" > "$GRA"; }
# gate-run.sh runs IN PROCESS (BL-878): gr_main from the toy world's copy, through inproc_run; its `exec python3` replaces only the
# pass's subshell. Each pass logs an #inproc parent marker (gr_mark) so the validators gate_run.py starts are covered by the
# nested rows of cells.decl. gr_eqv keeps one program start per CLI outcome (cli cells), compared with its in-process twin.
GRSUBJ="$GRW/core/scripts/gate-run.sh"; GRDPN=0
gr_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.gr$GRDPN" "${FXCOUNT_PARENT:-}" "$GRSUBJ" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.gr$GRDPN"
}
gr_run() { # <cell> <args...>: one in-process pass, stdout+stderr in $GRW/<cell>.out; sets GRC
  local c="$1"; shift
  GRDPN=$((GRDPN + 1))
  ( gr_mark; AI_DLC_PROJECT_ROOT="$GRR" inproc_run "$GRSUBJ" gr_main "$@" --root "$GRR" ) > "$GRW/$c.out" 2>&1 < /dev/null; GRC=$?
}
gr_eqv() { # <cli cell> <args...>: the program and its in-process twin, stdout, stderr and exit kept apart; 0 when all three are byte-equal
  local c="$1"; shift
  GRDPN=$((GRDPN + 1))
  ( gr_mark; AI_DLC_PROJECT_ROOT="$GRR" inproc_run "$GRSUBJ" gr_main "$@" ) > "$GRW/$c.ip.out" 2> "$GRW/$c.ip.err" < /dev/null; echo "$?" > "$GRW/$c.ip.rc"
  AI_DLC_PROJECT_ROOT="$GRR" FXCELL="$c" bash "$GRSUBJ" "$@" > "$GRW/$c.cl.out" 2> "$GRW/$c.cl.err" < /dev/null; echo "$?" > "$GRW/$c.cl.rc"
  cmp -s "$GRW/$c.ip.out" "$GRW/$c.cl.out" && cmp -s "$GRW/$c.ip.err" "$GRW/$c.cl.err" && cmp -s "$GRW/$c.ip.rc" "$GRW/$c.cl.rc"
}
gr_ckpt() { ls "$GRR/_bmad-output/.gate-checkpoint" 2> /dev/null | wc -l | tr -d ' '; }
GRX=(--gate toy --sprint 7 --step requirements.md)

gr_arms stub-fail.sh $'25\tscript\tstub-n4.sh\tnative'; rm -rf "$GRR/_bmad-output/.gate-checkpoint" "$GRR/_bmad-output/gate-adjudication"
gr_run grf arms "${GRX[@]}"
GRF2="$(grep '^REMEDY 2a ' "$GRW/grf.out")"; GRF1="$(grep -c '^REMEDY 2a ' "$GRW/grf.out")" || GRF1=0
if [ "$GRC" = 1 ] && [ "$GRF1" = 1 ] && case "$GRF2" in *'offender at x:3'*'offender at y:7'*) true ;; *) false ;; esac && grep -q 'nonce=- ' "$GRW/grf.out" && [ "$(gr_ckpt)" = 0 ] && [ ! -e "$GRR/_bmad-output/gate-adjudication" ]; then
  ok "GRF a seeded FAIL with two failing lines: exit 1, one REMEDY 2a naming x:3 and y:7, nonce=-, no OPEN, no ledger, no worklist"
else bad "GRF rc=$GRC remedy-2a-lines=$GRF1: $(grep -E '^(GATE-RUN|REMEDY)' "$GRW/grf.out" | head -3 | tr '\n' ' ') checkpoint-files=$(gr_ckpt)"; fi
# The three CLI outcomes of gate-run.sh (close with no arms record 1, could-not-run 2, help 0; an arms run names a clock nonce or a pid-stamped evidence dir, so no arms output is byte-stable), each one program start against its in-process twin.
gr_eqv cli-gr-fail close --gate toy --nonce planning-00000000T000000Z --sprint 7 --step requirements.md --root "$GRR" && [ "$(cat "$GRW/cli-gr-fail.cl.rc")" = 1 ] && grep -q 'no arms record for nonce planning-00000000T000000Z' "$GRW/cli-gr-fail.cl.err" \
  && ok "cli-gr-fail: the program and gr_main agree byte for byte (stdout, stderr, exit 1, no arms record for the nonce)" \
  || bad "cli-gr-fail: the program and gr_main differ or lost the refusal (rc ip=$(cat "$GRW/cli-gr-fail.ip.rc") cl=$(cat "$GRW/cli-gr-fail.cl.rc"))"
gr_eqv cli-gr-usage arms --gate nosuch --sprint 7 --step requirements.md --root "$GRR" && [ "$(cat "$GRW/cli-gr-usage.cl.rc")" = 2 ] && [ -s "$GRW/cli-gr-usage.cl.err" -o -s "$GRW/cli-gr-usage.cl.out" ] \
  && ok "cli-gr-usage: the program and gr_main agree byte for byte (stdout, stderr, exit 2)" \
  || bad "cli-gr-usage: the program and gr_main differ or exit other than 2 (rc ip=$(cat "$GRW/cli-gr-usage.ip.rc") cl=$(cat "$GRW/cli-gr-usage.cl.rc"))"
gr_eqv cli-gr-help --help && [ "$(cat "$GRW/cli-gr-help.cl.rc")" = 0 ] && grep -q '^exit: ' "$GRW/cli-gr-help.cl.out" \
  && ok "cli-gr-help: the program and gr_main agree byte for byte (stdout, stderr, exit 0, the exit-code legend)" \
  || bad "cli-gr-help: the program and gr_main differ or lost the help text (rc ip=$(cat "$GRW/cli-gr-help.ip.rc") cl=$(cat "$GRW/cli-gr-help.cl.rc"))"

gr_arms 'stub-ok.sh --step {STEP}' $'25\tscript\tstub-n4.sh\tnative'
gr_run gro arms "${GRX[@]}"
GRN="$(grep -o 'nonce=[^ ]*' "$GRW/gro.out" | tail -1 | cut -d= -f2)"
GRP="$(grep '^GATE-RESULT' "$GRW/gro.out" | awk '{print $2}' | sort | tr '\n' ' ')"; GRE="$(awk -F'\t' '!/^#/ && NF {print $1}' "$GRA" | sort | tr '\n' ' ')"
ip_pass gck-list 1 "$GRW/gck-list.out" "$GRW/gck-list.err" "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GRN" list
GRL="$(awk -F'\t' '{print $1":"$2}' "$GRW/gck-list.out" | sort | tr '\n' ' ')"
if [ "$GRC" = 0 ] && grep -q '^ADJUDICATE .*\.worklist nonce=' "$GRW/gro.out" && [ "$GRP" = "$GRE" ] && [ -n "$GRP" ] && [ "$GRL" = "1:PENDING 25:PASS 2a:PASS " ] && [ -s "$GRR/_bmad-output/.gate-checkpoint/OPEN" ] \
   && grep -q '^GATE-RESULT 2a PASS .* ok fine --step requirements\.md$' "$GRW/gro.out"; then
  ok "GRO the clean near-miss: exit 0, ADJUDICATE, printed ids ($GRP) equal the arms ids, ledger $GRL, OPEN set, {STEP} filled as requirements.md"
else bad "GRO rc=$GRC printed=[$GRP] arms=[$GRE] ledger=[$GRL]: $(grep -E '^(GATE-RUN|ADJ)' "$GRW/gro.out" | tr '\n' ' ')"; fi
# GCKR: gate-checkpoint.sh's refusing command-line outcome, over GRO's ledger: a verdict outside the vocabulary writes nothing.
GCKL="$GRR/_bmad-output/.gate-checkpoint/$GRN.tsv"; cp "$GCKL" "$GRW/gckr.pre" || { echo "FIXTURE BROKEN: GCKR has no ledger" >&2; exit 2; }
ip_pass gck-refuse 1 "$GRW/gck-refuse.out" "$GRW/gck-refuse.err" "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GRN" record 2a MAYBE; GCKRC=$?
if [ "$GCKRC" = 2 ] && grep -qF "unknown verdict 'MAYBE' for check 2a" "$GRW/gck-refuse.err" && cmp -s "$GCKL" "$GRW/gckr.pre"; then
  ok "GCKR gate-checkpoint.sh record 2a MAYBE: exit 2 naming the verdict, GRO's ledger unchanged"
else bad "GCKR rc=$GCKRC: $(head -c 300 "$GRW/gck-refuse.err")"; fi

gr_arms stub-ok.sh $'25\tscript\tstub-n0.sh\tnative'; rm -rf "$GRR/_bmad-output/.gate-checkpoint"
gr_run grn arms "${GRX[@]}"
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT 25 FAIL examined=0 .* examined-nothing' "$GRW/grn.out" && [ "$(gr_ckpt)" = 0 ]; then
  ok "GRN a native PASS with examined=0 records FAIL examined-nothing: exit 1, no nonce, no ledger (GRO's examined=4 passes)"
else bad "GRN rc=$GRC: $(grep -E '^GATE-RESULT 25' "$GRW/grn.out")"; fi

# close: seed the verdict (Check 26's dispatch binding reads the guard's .verdict-writes.jsonl) and no snapshot yet
gr_arms stub-ok.sh $'25\tscript\tstub-n4.sh\tnative\n26\tscript\t@close\t-\nH1\tlead\t-\t-'; rm -rf "$GRR/_bmad-output/.gate-checkpoint" "$GRR/_bmad-output/gate-adjudication"
gr_run gra arms "${GRX[@]}"
GRN="$(grep -o 'nonce=[^ ]*' "$GRW/gra.out" | tail -1 | cut -d= -f2)"
GRALL="$(AI_DLC_PROJECT_ROOT="$GRR" inproc_run "$GRW/core/scripts/validate-gate-adjudication.sh" vga_main --expected planning 2> /dev/null | tr '\n' ' ')"
# Judgment row 1 is FAIL_WAIVED under an OVERRIDDEN entry whose operator turn is in the transcript dir close is given.
GRWV="[S7-GR-WAIVER] toy judgment waiver"; GRTD="$GRW/td"; mkdir -p "$GRTD" "$GRR/docs/escalations"
printf '{"type":"user","timestamp":"2026-11-20T14:00:05Z","message":{"content":"proceed past this one, file a backlog item"}}\n' > "$GRTD/t.jsonl"
printf '# Escalations\n\n## %s\n**Status:** OVERRIDDEN\n**Operator authorization:** 2026-11-20T14:00:00Z | "proceed past this one, file a backlog item"\n\nCheck 1 failed; the operator waived it.\n' "$GRWV" > "$GRR/docs/escalations/pending.md"
GRWV="$GRWV" python3 - "$GRR" "$GRN" $GRALL <<'PYE'
import json, os, sys, time
r, n = sys.argv[1:3]
ids = sys.argv[3:]
w = os.environ["GRWV"]
doc = {"schema_id": "GATE_ADJUDICATION_VERDICT v1", "gate_type": "planning", "gate_series_id": "planning-s7-" + n.split("-")[1],
       "gate_nonce": n, "generated_at": "2026-11-20T14:20:00Z", "adjudicator_agent_id": "probe", "catalog": "core",
       "verdicts": [({"check_id": i, "verdict": "FAIL_WAIVED", "waiver_id": w, "evidence": "probe:1 waived"} if i == "1" else
                     {"check_id": i, "verdict": "PASS", "evidence": "probe:1 seeded"}) for i in ids]}
d = r + "/_bmad-output/gate-adjudication/"
json.dump(doc, open(d + n + ".verdict.json", "w"))
open(d + ".verdict-writes.jsonl", "w").write(json.dumps({"v": 1, "ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "stem": n, "agent_id": "probe", "session": "t", "tool": "Write"}) + "\n")
PYE
sp_run "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GRN" record H1 PASS > /dev/null 2>&1
# Row 22 as gate-transition.sh's gate 3 records it (no arms row carries it): two standing headers, the first the waiver.
GR22="[S7-GR-STANDING] toy waiver"
sp_run "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GRN" record 22 WAIVED "$GR22 ; [S7-GR-OTHER] second" > /dev/null 2>&1
GRG="$GRR/_bmad-output/implementation-artifacts/gate-log.md"
gr_entries() { [ -f "$GRG" ] && grep -c '^## Gate Log:' "$GRG" || echo 0; }
gr_run grc1 close --gate toy --nonce "$GRN" --sprint 7 --step requirements.md --transcript-dir "$GRTD"
if [ "$GRC" = 1 ] && [ "$(gr_entries)" = 0 ] && [ -s "$GRR/_bmad-output/.gate-checkpoint/OPEN" ] && grep -q '^REMEDY 14 ' "$GRW/grc1.out"; then
  ok "GRC1 close with no snapshot: exit 1, REMEDY 14, no gate-log entry, OPEN still set"
else bad "GRC1 rc=$GRC entries=$(gr_entries): $(grep -E '^(GATE-RUN|REMEDY)' "$GRW/grc1.out" | head -2 | tr '\n' ' ')"; fi
if grep -qxF 'LEAD-ROWS: H1' "$GRW/gra.out" && [ "$(grep -A1 '^LEAD-ROWS: ' "$GRW/gra.out" | tail -1 | cut -c1-11)" = "ADJUDICATE " ]; then
  ok "GRLR arms prints LEAD-ROWS: H1 (the one lead row close demands) on the line before ADJUDICATE"
else bad "GRLR: $(grep -E '^(LEAD-ROWS|ADJUDICATE)' "$GRW/gra.out" | tr '\n' ' ')"; fi
# GRCP: the lead's own mid-gate activity line quotes both texts the op writes for this nonce, before any op has run.
GRTS="${GRN#planning-}"; GRTS="${GRTS:0:4}-${GRTS:4:2}-${GRTS:6:5}:${GRTS:11:2}:${GRTS:13:3}"
GRPROSE="- 2026-10-25T21:00Z GATE MERGE LANDED (nonce $GRN): both parts delivered; close writes - last_gate_passed: toy ($GRTS)"
GRCORE5="$(printf -- '- %s: none\n' context_reminders_sent last_yellow_fire_tokens last_yellow_fire_turns last_red_fire_tokens last_red_fire_turns)"
printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: old.md\n- last_gate_passed: none\n- branch: main\n\n## Sprint Context\n- sprint_id: 7\n\n## Recent Activity\n%s\n- 2026-10-25T20:00Z older entry\n\n## Context Reminders\n%s\n- hard_block_count: 1\n- 2026-12-01T00:00:00Z note\n- hard_block_class[]: [spec_ambiguity]\n- `last_red_fire_turns`: 3\n' "$GRPROSE" "$GRCORE5" > "$GRR/_bmad-output/pipeline-snapshot.md"
# GRCX: OPEN names another nonce; close GRN refuses before the snapshot op, the gate log and the metrics.
GROF="$GRR/_bmad-output/.gate-checkpoint/OPEN"; GRXO="planning-20261120T150000Z"
cp "$GRR/_bmad-output/pipeline-snapshot.md" "$GRW/snap.pre"; printf '%s\n' "$GRXO" > "$GROF"
gr_run grcx close --gate toy --nonce "$GRN" --sprint 7 --step requirements.md --transcript-dir "$GRTD"
if [ "$GRC" = 2 ] && grep -qF "gate-run: $GRN is not the open gate ($GRXO is): close $GRXO first; nothing was written" "$GRW/grcx.out" \
   && cmp -s "$GRW/snap.pre" "$GRR/_bmad-output/pipeline-snapshot.md" && [ ! -e "$GRG" ] && [ ! -e "$GRR/_bmad-output/implementation-artifacts/gate-metrics.jsonl" ] \
   && [ "$(head -1 "$GROF")" = "$GRXO" ]; then
  ok "GRCX close under another nonce's OPEN: exit 2 naming both, snapshot byte-identical, no gate log, no metrics, OPEN untouched"
else bad "GRCX rc=$GRC snapshot=$(cmp -s "$GRW/snap.pre" "$GRR/_bmad-output/pipeline-snapshot.md" && echo same || echo changed) gate-log=$([ -e "$GRG" ] && echo written || echo absent): $(head -2 "$GRW/grcx.out" | tr '\n' ' ' | cut -c1-300)"; fi
printf '%s\n' "$GRN" > "$GROF"
# GRCS: the context sensor's sidecar as the sensor writes it, at its imminent level; close copies it (asserted below).
printf 'last_level=imminent\nlast_fire_tokens=160000\nlast_fire_turn=55\nturn_counter=60\nlast_measured=160000\n' > "$GRR/_bmad-output/.context-sensor-state"
gr_run grc2 close --gate toy --nonce "$GRN" --sprint 7 --step requirements.md --transcript-dir "$GRTD"
if [ "$GRC" = 0 ] && [ "$(gr_entries)" = 1 ] && [ ! -e "$GRR/_bmad-output/.gate-checkpoint/OPEN" ] && grep -qx -- '- current_step_file: requirements.md' "$GRR/_bmad-output/pipeline-snapshot.md"; then
  ok "GRC2 the retry once the snapshot exists: exit 0, exactly one gate-log entry, OPEN cleared, current_step_file=requirements.md (D4)"
else bad "GRC2 rc=$GRC entries=$(gr_entries): $(grep -E '^(GATE-RUN|REMEDY)' "$GRW/grc2.out" | head -2 | tr '\n' ' ')"; fi

# GRCR: the entry's heading block copies the snapshot's two non-core `## Context Reminders` fields after hard_block_fail:,
# and neither a core field nor the dated bullet. GRCZ: a section of only core fields (and a backticked core key) copies
# nothing; the GRC2 snapshot read by the same function in the same pass is its control (two lines).
GRHB="$(awk '/^## Gate Log:/{h=1} h && /^\|/{exit} h' "$GRG")"
if grep -qx 'hard_block_count: 1' <<< "$GRHB" && grep -qx 'hard_block_class\[\]: \[spec_ambiguity\]' <<< "$GRHB" \
   && ! grep -q 'context_reminders_sent\|last_red_fire_turns\|2026-12-01' <<< "$GRHB" \
   && [ "$(grep -A3 '^hard_block_fail: ' <<< "$GRHB" | tail -1 | cut -d: -f1)" = story_status ]; then
  ok "GRCR the entry copies hard_block_count and hard_block_class[] from Context Reminders, before story_status; no core field, no dated bullet"
else bad "GRCR heading block: $(tr '\n' ' ' <<< "$GRHB")"; fi
GRCZ="$(python3 -c 'import sys; sys.path.insert(0, sys.argv[1]); import gate_run as g
z = g.reminder_fields("## Context Reminders\n" + sys.argv[3] + "\n- `hard_block_count`: 1\n\n## Open Items\n- hard_block_count: 1\n")
print("%d %d" % (len(z), len(g.reminder_fields(open(sys.argv[2]).read()))))' "$GRW/core/scripts" "$GRR/_bmad-output/pipeline-snapshot.md" "$GRCORE5")"
[ "$GRCZ" = "0 2" ] && ok "GRCZ a Context Reminders section of core fields only copies nothing (0), against the GRC2 snapshot's 2" \
  || bad "GRCZ copied/control = [$GRCZ], not [0 2]"
# GRCS: GRC2's close copied the imminent sidecar as red with the red fire pair; the yellow pair stays as seeded.
GRCSB="$(sed -n '/^## Context Reminders/,$p' "$GRR/_bmad-output/pipeline-snapshot.md")"
if grep -qx -- '- context_reminders_sent: red' <<< "$GRCSB" && grep -qx -- '- last_red_fire_tokens: 160000' <<< "$GRCSB" \
   && grep -qx -- '- last_red_fire_turns: 55' <<< "$GRCSB" && grep -qx -- '- last_yellow_fire_tokens: none' <<< "$GRCSB" \
   && grep -qx -- '- last_yellow_fire_turns: none' <<< "$GRCSB"; then
  ok "GRCS close copies an imminent sidecar (160000/55) as context_reminders_sent red with the red pair 160000/55; the yellow pair is untouched"
else bad "GRCS Context Reminders after close: $(tr '\n' ' ' <<< "$GRCSB")"; fi
# GRCA: with the sidecar gone (the recover hook deletes it at every compaction) close's snapshot write carries no
# Context Reminders op, so the fields stay byte-unchanged; the same call with the GRCS sidecar present is its control.
GRCA="$(python3 -c 'import os, sys; sys.path.insert(0, sys.argv[1]); import gate_run as g
r = sys.argv[2]; sn = open(r + "/_bmad-output/pipeline-snapshot.md").read(); p = r + "/_bmad-output/.context-sensor-state"
with_side = len(g.reminder_ops(r, sn)); os.remove(p)
print("%d %d" % (len(g.reminder_ops(r, sn)), with_side))' "$GRW/core/scripts" "$GRR")"
[ "$GRCA" = "0 12" ] && ok "GRCA an absent sidecar gives close no Context Reminders op (0), against 12 argv words with the GRCS sidecar present" \
  || bad "GRCA ops absent/present = [$GRCA], not [0 12]"

GRM="$GRR/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
if [ -s "$GRM" ] && grep -q '"check":"26".*"verdict":"PASS"' "$GRM" && grep -q '"check":"H1".*"verdict":"PASS"' "$GRM" && ! grep -q 'DEFERRED' "$GRM"; then
  ok "GRM the close's metrics carry Check 26 as PASS (a verdict was validated) and the ledger's H1 as PASS, and no row reads DEFERRED"
else bad "GRM gate-metrics rows for 26/H1: $(grep -E '"check":"(26|H1)"' "$GRM" 2> /dev/null | cut -c1-200 | tr '\n' ' ')"; fi
# GRW22: the ledger's row 22 WAIVED, which no arms row carries, reaches the gate log and GATE_METRIC (the row
# validate-suppression-lifetime.sh reads as Check 22's latest verdict) as FAIL_WAIVED naming the first header.
GRW22N="$(grep -c '"check":"22",' "$GRM" 2> /dev/null)" || GRW22N=0
GRW22R="$(grep '"check":"22",' "$GRM" 2> /dev/null)"
if [ "$GRW22N" = 1 ] && grep -qF '"verdict":"FAIL_WAIVED"' <<< "$GRW22R" \
   && grep -qF "\"waiver_id\":\"$GR22\"" <<< "$GRW22R" && grep -q '^| \[core\] 22 — .* | WAIVED | ledger ' "$GRG"; then
  ok "GRW22 the ledger's row 22 WAIVED reaches one GATE_METRIC row, FAIL_WAIVED with waiver_id its first header, and a gate-log row"
else bad "GRW22 rows=$GRW22N: $(grep '"check":"22",' "$GRM" 2> /dev/null | cut -c1-300) log: $(grep '\] 22 ' "$GRG" 2> /dev/null | cut -c1-200)"; fi
# GRWT: the same close's last line counts row 22 WAIVED and judgment row 1's FAIL_WAIVED in their own waived= field,
# appended after pending=, never in pass= (GRC2's toy gate: 2a, 25, 26 and H1 pass).
if grep -qE "^GATE-RUN toy close PASS nonce=$GRN pass=4 fail=0 skip=0 pending=0 waived=2\$" "$GRW/grc2.out" \
   && grep -qF 'GATE-RESULT 22 WAIVED ' "$GRW/grc2.out" && grep -qF 'GATE-RESULT 1 FAIL_WAIVED ' "$GRW/grc2.out"; then
  ok "GRWT the close line reads pass=4 ... pending=0 waived=2: row 22 WAIVED and row 1 FAIL_WAIVED counted apart from pass="
else bad "GRWT: $(grep -E '^(GATE-RUN|GATE-RESULT (1|22) )' "$GRW/grc2.out" | tr '\n' ' ')"; fi
# GRFW: the same close keeps judgment row 1's adopted FAIL_WAIVED verdict FAIL_WAIVED in GATE_METRIC, with the
# verdict's own waiver_id, while the ledger records it PASS (its vocabulary has no FAIL_WAIVED). Near-miss: GRM's 26 PASS.
GRFWR="$(grep '"check":"1",' "$GRM" 2> /dev/null)"
GRFWL="$(awk -F'\t' '$1 == "1" { print $2 }' "$GRR/_bmad-output/.gate-checkpoint/$GRN.tsv" 2> /dev/null)"
if grep -qF '"verdict":"FAIL_WAIVED"' <<< "$GRFWR" && grep -qF "\"waiver_id\":\"$GRWV\"" <<< "$GRFWR" && [ "$GRFWL" = PASS ] \
   && grep -q '^| \[core\] 1 — .* | FAIL_WAIVED | verdict.json ' "$GRG"; then
  ok "GRFW close keeps judgment row 1's FAIL_WAIVED verdict FAIL_WAIVED with its waiver_id in GATE_METRIC and the gate log; ledger row 1 PASS"
else bad "GRFW metrics: $(cut -c1-300 <<< "$GRFWR") ledger=[$GRFWL]"; fi
GRSN="$GRR/_bmad-output/pipeline-snapshot.md"
gr_act() { grep -cF "Z gate toy passed (nonce $GRN)" "$GRSN"; }
if [ "$(grep -cxF -- "$GRPROSE" "$GRSN")" = 1 ] && grep -qxF -- "- last_gate_passed: toy ($GRTS)" "$GRSN" && [ "$(gr_act)" = 1 ]; then
  ok "GRCP a lead prose line quoting (nonce <n>) and the last_gate_passed text did not stand in for the op: GRC2's close set last_gate_passed and wrote its activity line"
else bad "GRCP prose=$(grep -cxF -- "$GRPROSE" "$GRSN") activity=$(gr_act) want last_gate_passed: toy ($GRTS), got: $(grep '^- last_gate_passed' "$GRSN")"; fi
[ "$(gr_act)" = 1 ] || bad "GRC2 the op wrote $(gr_act) activity line(s) naming the nonce, not one"
gr_run grc3 close --gate toy --nonce "$GRN" --sprint 7 --step requirements.md --transcript-dir "$GRTD"
if [ "$GRC" = 0 ] && [ "$(gr_entries)" = 1 ] && [ "$(gr_act)" = 1 ]; then
  ok "GRC3 a close retried after the snapshot op had succeeded: exit 0, still one gate-log entry and one activity line (the op is not called twice)"
else bad "GRC3 rc=$GRC entries=$(gr_entries) activity=$(gr_act): $(grep -E '^(GATE-RUN|REMEDY)' "$GRW/grc3.out" | head -2 | tr '\n' ' ')"; fi
# GRCE: the guard close calls (snapshot_apply, on scratch copies of the GRC3 snapshot, with GRN's arms record): a later gate has
# since replaced the position; then the op's activity line has rotated out. Neither re-close writes.
mkdir -p "$GRW/re" || { echo "FIXTURE BROKEN: GRCE dir" >&2; exit 2; }
GRCE="$(python3 -c 'import json, sys; sys.path.insert(0, sys.argv[1]); import gate_run as g
r, src, d, n = sys.argv[2:6]; ts = json.load(open(r + "/_bmad-output/gate-run/" + n + ".json"))["ts"]; s = open(src).read()
act = "- %sZ gate toy passed (nonce %s)" % (ts[:-4], n)
later = s.replace("\n- last_gate_passed: toy (%s)" % ts, "\n- last_gate_passed: later (2026-12-31T00:00:00Z)").replace("\n- current_step_file: requirements.md", "\n- current_step_file: later.md")
out = [s.count(act), later.count("later")]
for t in (later, s.replace(act + "\n", "")):
    p = d + "/pipeline-snapshot.md"; open(p, "w").write(t)
    rc = g.snapshot_apply(r, p, "toy", ts, "requirements.md", n)[0]; a = open(p).read()
    pos = [l.split(": ", 1)[1].split(" ")[0] for l in a.split("\n") if l.startswith(("- current_step_file: ", "- last_gate_passed: "))]
    out += [rc, ",".join(pos), a.count(act)]
print(*out)' "$GRW/core/scripts" "$GRR" "$GRSN" "$GRW/re" "$GRN")"
[ "$GRCE" = "1 2 0 later.md,later 1 0 requirements.md,toy 0" ] \
  && ok "GRCE a gate re-closed after a later gate passed moves neither last_gate_passed nor current_step_file and adds no second activity line; with the activity line rotated out, the field alone skips it" \
  || bad "GRCE [$GRCE], not [1 2 0 later.md,later 1 0 requirements.md,toy 0]"

# GA*/GB*: a second toy nonce at a fixed past time (no clock read), its arms record and worklist copied from GRN's.
GAN="planning-20261120T142000Z"; GAD="$GRR/_bmad-output/gate-adjudication"; GARD="$GRR/_bmad-output/gate-run"
cp "$GAD/$GRN.worklist" "$GAD/$GAN.worklist" && cp "$GRR/_bmad-output/pipeline-snapshot.md" "$GRW/snap.ga" \
  && cp "$GRR/docs/escalations/pending.md" "$GRW/pending.ga" || { echo "FIXTURE BROKEN: GA world copies" >&2; exit 2; }
ga_verdict() { # <schema_id>: GAN's verdict, judgment row 1 FAIL and every other escalated id PASS, and its dispatch write
  python3 - "$GRR" "$GRN" "$GAN" "$1" $GRALL <<'PYE'
import json, sys, time
r, old, n, sid = sys.argv[1:5]
m = json.load(open(r + "/_bmad-output/gate-run/" + old + ".json"))
m["nonce"] = n
json.dump(m, open(r + "/_bmad-output/gate-run/" + n + ".json", "w"), indent=1)
d = r + "/_bmad-output/gate-adjudication/"
doc = {"schema_id": sid, "gate_type": "planning", "gate_series_id": "planning-s7-20261120T142000Z", "gate_nonce": n,
       "generated_at": "2026-11-20T14:20:00Z", "adjudicator_agent_id": "probe", "catalog": "core",
       "verdicts": [{"check_id": i, "verdict": "FAIL" if i == "1" else "PASS", "evidence": "probe:1 seeded"} for i in sys.argv[5:]]}
json.dump(doc, open(d + n + ".verdict.json", "w"))
open(d + ".verdict-writes.jsonl", "w").write(json.dumps({"v": 1, "ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "stem": n, "agent_id": "probe", "session": "t", "tool": "Write"}) + "\n")
PYE
}
ga_close() { gr_run "$1" close --gate toy --nonce "$GAN" --sprint 7 --step requirements.md "${@:2}"; }
ga_open() { [ -f "$GROF" ] && head -1 "$GROF" || echo ABSENT; }
ga_verdict "GATE_ADJUDICATION_VERDICT v1"
sp_run "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GAN" open > /dev/null 2>&1; GAORC=$?
[ "$GAORC" = 0 ] || { echo "FIXTURE BROKEN: GA open" >&2; exit 2; }
ga_close gal --transcript-dir "$GRTD"
if [ "$GRC" = 1 ] && [ "$(ga_open)" = "$GAN" ] && grep -q '^GATE-RESULT H1 FAIL .*has not recorded H1' "$GRW/gal.out" && grep -q '^GATE-RESULT 26 FAIL ' "$GRW/gal.out" \
   && ! grep -q 'closed on a FAIL verdict' "$GRW/gal.out" && grep -q '^REMEDY 26 .*; fix it and re-run gate-run.sh close$' "$GRW/gal.out"; then
  ok "GAL a FAIL verdict beside an unrecorded H1 (two refusals): exit 1, OPEN still $GAN"
else bad "GAL rc=$GRC OPEN=$(ga_open): $(grep -E '^(GATE-RESULT|gate-run:)' "$GRW/gal.out" | tr '\n' ' ' | cut -c1-300)"; fi
sp_run "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GAN" record H1 PASS > /dev/null 2>&1
ga_verdict "NOT_A_VERDICT v1"
ga_close gae --transcript-dir "$GRTD"
if [ "$GRC" = 1 ] && [ "$(ga_open)" = "$GAN" ] && [ "$(grep -c '^GATE-RESULT ' "$GRW/gae.out")" = 1 ] && grep -q '^GATE-RESULT 26 FAIL ' "$GRW/gae.out" \
   && ! grep -q 'closed on a FAIL verdict' "$GRW/gae.out" && grep -q '^REMEDY 26 .*; fix it and re-run gate-run.sh close$' "$GRW/gae.out"; then
  ok "GAE a FAIL verdict under a foreign schema_id (the envelope arm, validator exit 1, sole refusal): exit 1, OPEN kept"
else bad "GAE rc=$GRC OPEN=$(ga_open): $(grep -E '^(GATE-RESULT|gate-run:)' "$GRW/gae.out" | tr '\n' ' ' | cut -c1-300)"; fi
ga_verdict "GATE_ADJUDICATION_VERDICT v1"
printf '\n## [S7 gate - the operator dispositioned this finding] [lead] - 2026-11-20T14:00:00Z\n**Status:** SUPPRESSED\n**Suppresses:** [core] 1 - the check the operator waved through\n**Expires after:** 3 gates\n**Operator authorization:** 2026-11-20T14:00:00Z | "proceed past this one, file a backlog item"\n' >> "$GRR/docs/escalations/pending.md"
ga_close gac
cp "$GRW/pending.ga" "$GRR/docs/escalations/pending.md"
if [ "$GRC" = 1 ] && [ "$(ga_open)" = "$GAN" ] && [ "$(grep -c '^GATE-RESULT ' "$GRW/gac.out")" = 1 ] && grep -q '^GATE-RESULT 26 FAIL ' "$GRW/gac.out" \
   && ! grep -q 'closed on a FAIL verdict' "$GRW/gac.out"; then
  ok "GAC the FAIL under an in-force SUPPRESSED entry, close given no transcript dir (the carve-out cannot verify): exit 1, OPEN kept"
else bad "GAC rc=$GRC OPEN=$(ga_open): $(grep -E '^(GATE-RESULT|gate-run:)' "$GRW/gac.out" | tr '\n' ' ' | cut -c1-300)"; fi
# GB1/GB2 while GAN (gate toy) is open.
printf '# gate_type: story\n30\tscript\tstub-ok.sh\tlegacy\n' > "$GRR/.claude/skills/ai-dlc/gates/toy4.arms"
GBL0="$(ls "$GARD" | wc -l | tr -d ' ')"
gr_run gb1 arms --gate toy4 --sprint 7 --step stories-test-strategy.md
if [ "$GRC" = 2 ] && grep -qF "gate-run: nonce $GAN of gate toy is open; arms --gate toy4 would overwrite it, so nothing was written" "$GRW/gb1.out" \
   && grep -qF "gate-checkpoint.sh --nonce $GAN close" "$GRW/gb1.out" && [ "$(ga_open)" = "$GAN" ] && [ "$(ls "$GARD" | wc -l | tr -d ' ')" = "$GBL0" ]; then
  ok "GB1 arms --gate toy4 over toy's open $GAN: exit 2 naming the nonce, its gate and the close, OPEN and gate-run/ ($GBL0 entries) unchanged"
else bad "GB1 rc=$GRC OPEN=$(ga_open) entries=$GBL0->$(ls "$GARD" | wc -l | tr -d ' '): $(head -2 "$GRW/gb1.out" | tr '\n' ' ' | cut -c1-300)"; fi
gr_run gb2 arms "${GRX[@]}"
if [ "$GRC" = 0 ] && [ "$(ga_open)" != "$GAN" ] && [ "$(ga_open)" != ABSENT ] && grep -q '^GATE-RUN toy arms ADJUDICATE nonce=' "$GRW/gb2.out"; then
  ok "GB2 a same-gate re-arm over $GAN proceeds: exit 0, OPEN moves to the new nonce"
else bad "GB2 rc=$GRC OPEN=$(ga_open): $(grep -E '^(GATE-RUN|gate-run:)' "$GRW/gb2.out" | tr '\n' ' ' | cut -c1-300)"; fi
sp_run "$GRW/core/scripts/gate-checkpoint.sh" gck_main --root "$GRR" --nonce "$GAN" open > /dev/null 2>&1; GAORC=$?
[ "$GAORC" = 0 ] || { echo "FIXTURE BROKEN: GA re-open" >&2; exit 2; }
GAE0="$(gr_entries)"
ga_close gas --transcript-dir "$GRTD"
if [ "$GRC" = 1 ] && [ "$(ga_open)" = ABSENT ] && grep -qxF "gate-run: nonce $GAN closed on a FAIL verdict; the next pass mints a fresh nonce (gate-validation.md re-dispatch)" "$GRW/gas.out" \
   && grep -q '^GATE-RUN toy close FAIL ' "$GRW/gas.out" && [ "$(grep -c '^GATE-RESULT ' "$GRW/gas.out")" = 1 ] && [ "$(gr_entries)" = "$GAE0" ] \
   && grep -qxF "REMEDY 26 the adjudicator FAILed check(s) 1 and nonce $GAN is closed: take them through Gate Failure, then re-dispatch, which mints a fresh nonce: gate-run.sh arms --gate toy (gate-validation.md re-dispatch)" "$GRW/gas.out" \
   && ! grep -q 're-run gate-run.sh close' "$GRW/gas.out" \
   && cmp -s "$GRW/snap.ga" "$GRR/_bmad-output/pipeline-snapshot.md"; then
  ok "GAS the per-check FAIL verdict as close's only refusal: exit 1, OPEN cleared with its line, no gate-log entry, snapshot unchanged"
else bad "GAS rc=$GRC OPEN=$(ga_open) entries=$GAE0->$(gr_entries): $(grep -E '^(GATE-RESULT|GATE-RUN|gate-run:)' "$GRW/gas.out" | tr '\n' ' ' | cut -c1-300)"; fi
rm -f "$GRR/.claude/skills/ai-dlc/gates/toy4.arms"

# GM3: the binding over a copy of the real skill tree
GMS="$GRW/gm"; mkdir -p "$GMS/skills/ai-dlc" && skx_list && cp -R "${SKX[@]}" "$GMS/skills/ai-dlc/" || { echo "FIXTURE BROKEN: gm copy" >&2; exit 2; }
GMPS="$GMS/core/schemas/pipeline-state-paths.json"
mkdir -p "${GMPS%/*}" && cp "$GRSCH/pipeline-state-paths.json" "$GMPS" || { echo "FIXTURE BROKEN: gm schema copy" >&2; exit 2; }
GMA="$GMS/skills/ai-dlc/gates/planning.arms"
gm_run() { # <cell>: gmx and gmo (a refusal and a pass) are also command-line cells; the output file is stdout then stderr
  local _k=0; case "$1" in gmx|gmo) _k=1 ;; esac
  AI_DLC_PROJECT_ROOT="$GMS" ip_pass "$1" "$_k" "$GRW/$1.out" "$GRW/$1.err" "$GRW/core/scripts/validate-gate-manifest.sh" vgm_main "$GMS/skills/ai-dlc/steps/gate-validation.md"; GRC=$?
  cat "$GRW/$1.err" >> "$GRW/$1.out"
}
cp "$GMA" "$GMA.orig"; awk -F'\t' '$1 != "37"' "$GMA.orig" > "$GMA"
gm_run gmx
if [ "$GRC" = 1 ] && grep -q 'planning.arms: rendered check 37 has no row' "$GRW/gmx.out" && ! cmp -s "$GMA" "$GMA.orig"; then
  ok "GMX GM3 over a planning.arms that lost row 37: exit 1, names 37 (the two files differ)"
else bad "GMX rc=$GRC: $(grep -E 'GM3|^    ' "$GRW/gmx.out" | head -2 | tr '\n' ' ')"; fi
cp "$GMA.orig" "$GMA"; gm_run gmo
if [ "$GRC" = 0 ] && grep -q '^gates: GM3 ok' "$GRW/gmo.out"; then ok "GMO GM3 over the intact planning.arms: exit 0, GM3 ok"
else bad "GMO rc=$GRC: $(tail -3 "$GRW/gmo.out" | tr '\n' ' ')"; fi
GMM="$GMS/skills/ai-dlc/enforcement-map.yaml"; cp "$GMM" "$GMM.orig"
GMBM="$(awk -F', ' '/^carry_exclude: \[/ { print NF }' "$GMM")"; GMBT="$(grep -c '"transient": true' "$GMPS")"
if [ "$GRC" = 0 ] && grep -qxF "gates: CARRY-BIND ok ($GMBM carry_exclude member(s), $GMBT transient path(s), 10 exception(s))" "$GRW/gmo.out"; then
  ok "GMB CARRY-BIND over the real map and schema: ok over $GMBM members, $GMBT transient paths and 10 exceptions"
else bad "GMB rc=$GRC, want $GMBM members and $GMBT transient paths: $(grep 'CARRY-BIND' -A4 "$GRW/gmo.out" | tr '\n' ' ')"; fi
sed 's|, _bmad-output/\.wait-beats/\*\*||; s|, _bmad-output/pipeline-snapshot\.md,|, _bmad-output/stray.txt,|' "$GMM.orig" > "$GMM"
gm_run gmbx
if [ "$GRC" = 1 ] && ! cmp -s "$GMM" "$GMM.orig" && grep -qF "FAIL CARRY-BIND" "$GRW/gmbx.out" \
   && grep -qxF '    transient path _bmad-output/.wait-beats/** is not a carry_exclude member' "$GRW/gmbx.out" \
   && grep -qxF '    carry_exclude member _bmad-output/stray.txt is no transient path' "$GRW/gmbx.out" \
   && grep -qxF '    exception _bmad-output/pipeline-snapshot.md (a member, not transient) names no difference' "$GRW/gmbx.out" \
   && [ "$(grep -c '^    ' "$GRW/gmbx.out")" = 3 ]; then
  ok "GMBX CARRY-BIND over a map that lost .wait-beats/** and the excepted pipeline-snapshot.md and gained stray.txt: exit 1, names those three alone (the maps differ)"
else bad "GMBX rc=$GRC: $(grep -E 'CARRY-BIND|^    ' "$GRW/gmbx.out" | head -3 | tr '\n' ' ')"; fi
cp "$GMM.orig" "$GMM"

# GM4: a carry_by_gate or read_roots declaration that cannot carry. Core ships no read_roots, so the roots under test come
# from an extensions/gate-read-roots.json beside the map; the map is the tree's real one with one edit.
#   GM4X  Check 3, a carry:never check and a check whose body names a carry_exclude path carry; the override names a `..` story root,
#         an implementation list and a planning root with a mid-path `**`; the map spells that carry_exclude path with a
#         trailing glob and lists a member of glob characters alone: exit 1, GM4 names all seven. control: GM4O.
#   GM4O  the override holds one story list of a trailing `/**` root with a {sprint} token and a single-`*` root: exit 0, GM4 ok over one gate type.
GMX="$GMS/skills/ai-dlc/extensions/gate-read-roots.json"
mkdir -p "${GMX%/*}" || { echo "FIXTURE BROKEN: gm extensions dir" >&2; exit 2; }
awk '/^carry_exclude: / { sub(/gate-log\.md/, "gate-log*"); sub(/\]$/, ", _bmad-output/*.jsonl]") }
     { print }
     /^  - id: / { id = $3; gsub(/"/, "", id) }
     /^    adjudication: llm( |$)/ && (id == "3" || id == "2" || id == "16") { print "    carry_by_gate: [planning]" }' "$GMM.orig" > "$GMM"
printf '{"story": ["../x/s{sprint}/**"], "implementation": ["x/**"], "planning": ["docs/s{sprint}/**/*.md"]}\n' > "$GMX"
gm_run gm4x
if [ "$GRC" = 1 ] && ! cmp -s "$GMM" "$GMM.orig" && grep -q 'FAIL GM4' "$GRW/gm4x.out" && grep -q '^    check 3 declares carry_by_gate' "$GRW/gm4x.out" \
   && grep -q '^    read_roots names implementation; only planning' "$GRW/gm4x.out" && grep -q "^    read_roots root '../x/s{sprint}/\*\*' for story is not project-root-relative" "$GRW/gm4x.out" \
   && grep -q '^    check 2 is marked `carry: never` and declares carry_by_gate' "$GRW/gm4x.out" \
   && grep -q '^    read_roots root .docs/s{sprint}/\*\*/\*.md. for planning uses `\*\*` other than as a trailing' "$GRW/gm4x.out" && grep -qF '    check 16 declares carry_by_gate but its body names gate-log (carry_exclude _bmad-output/implementation-artifacts/gate-log*)' "$GRW/gm4x.out" \
   && grep -qF "    carry_exclude member '_bmad-output/*.jsonl' has no literal name" "$GRW/gm4x.out"; then
  ok "GM4X GM4 over a carry key on Check 3, on a carry:never check and on a check whose body names a globbed carry_exclude path, a member with no literal name, an implementation root list, a '..' story root and a mid-path \`**\` planning root: exit 1, names all seven (the maps differ)"
else bad "GM4X rc=$GRC: $(grep -E 'GM4|^    ' "$GRW/gm4x.out" | head -8 | tr '\n' ' ')"; fi
cp "$GMM.orig" "$GMM"
printf '{"story": ["docs/s{sprint}/**", "docs/s{sprint}/*.md"]}\n' > "$GMX"
mv "$GMPS" "$GMPS.away" || { echo "FIXTURE BROKEN: gm schema away" >&2; exit 2; }
gm_run gm4o
mv "$GMPS.away" "$GMPS" || { echo "FIXTURE BROKEN: gm schema back" >&2; exit 2; }
if [ "$GRC" = 0 ] && [ -s "$GMX" ] && grep -q '^gates: GM4 ok ([0-9]* declaring check(s), read_roots for 1 gate type(s))' "$GRW/gm4o.out"; then
  ok "GM4O GM4 over one ordinary story root with a {sprint} token and the real carry declarations: exit 0, GM4 ok over one gate type"
else bad "GM4O rc=$GRC: $(grep -E 'GM4|^    ' "$GRW/gm4o.out" | head -4 | tr '\n' ' ')"; fi
if [ "$GRC" = 0 ] && grep -qxF "gates: CARRY-BIND not compared (no pipeline-state-paths.json in core/schemas or .claude/schemas under $GMS)" "$GRW/gm4o.out" \
   && ! grep -qF 'CARRY-BIND ok' "$GRW/gm4o.out"; then
  ok "GMBN CARRY-BIND with no schema under the root: exit 0, the not-compared line, no ok line"
else bad "GMBN rc=$GRC: $(grep 'CARRY-BIND' "$GRW/gm4o.out" | tr '\n' ' ')"; fi
rm -f "$GMX"

# GMT: an indented `<!-- GATE_TYPES:` line under an extension anchor is read as that check's types (the stripped-line read
# gate-slice.sh shares), so GM2 judges its type.
#   GMTX  ZG (entry gate_types: [planning]) carries an indented GATE_TYPES: nosuchtype: exit 2, FAIL GM2 names nosuchtype.
#   GMTO  the same indented line naming planning: exit 0, GM3 ok.
GMT="$GMS/skills/ai-dlc/extensions/zg.md"
gmt_ext() { printf -- '---\nname: zg\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n# zg\n\n<!-- CHECK_LOADED: ZG -->\n  <!-- GATE_TYPES: %s -->\nZG text.\n' "$1" > "$GMT"; }
gmt_ext nosuchtype; gm_run gmtx
if [ "$GRC" = 2 ] && grep -q 'FAIL GM2' "$GRW/gmtx.out" && grep -q 'zg.md: declares gate type(s) nosuchtype, which the rendered manifest has no row for' "$GRW/gmtx.out"; then
  ok "GMTX an indented GATE_TYPES: nosuchtype under ZG: exit 2, FAIL GM2 names nosuchtype"
else bad "GMTX rc=$GRC: $(grep -E 'GM|^    ' "$GRW/gmtx.out" | head -3 | tr '\n' ' ' | cut -c1-300)"; fi
gmt_ext planning; gm_run gmto
if [ "$GRC" = 0 ] && grep -q '^gates: GM3 ok' "$GRW/gmto.out"; then ok "GMTO the same indented line naming planning: exit 0, GM3 ok"
else bad "GMTO rc=$GRC: $(grep -E 'GM|^    ' "$GRW/gmto.out" | head -3 | tr '\n' ' ' | cut -c1-300)"; fi
rm -f "$GMT"

# GRP/GRQ: a row declaring skip=pre-adoption does not run below the spec-layer floor (Check 28's verdict, reported as that token)
#   GRP  adopted_from_sprint 999, sprint 7: row 30 (a stub that would FAIL) is SKIP reason=pre-adoption, exit 0. control: GRQ.
#   GRQ  adopted_from_sprint 1: the same row RUNS and FAILs, exit 1 (an IN-FORCE world runs it).
mkdir -p "$GRR/_bmad-output/planning-artifacts"
printf '# gate_type: story\n30\tscript\tstub-fail.sh\tlegacy\tskip=pre-adoption\n' > "$GRR/.claude/skills/ai-dlc/gates/toy2.arms"
printf '<!-- SPEC_ADOPTION v1 -->\nadopted_from_sprint: 999\ndeclared_at_sha: abc1234\nrationale: fixture floor above the sprint\n' > "$GRR/_bmad-output/planning-artifacts/spec-adoption.md"
rm -rf "$GRR/_bmad-output/.gate-checkpoint"
gr_run grp arms --gate toy2 --sprint 7 --step stories-test-strategy.md
if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT 30 SKIP .*reason=pre-adoption' "$GRW/grp.out" && grep -q '^ADJUDICATE none' "$GRW/grp.out"; then
  ok "GRP below the floor: row 30 is SKIP reason=pre-adoption and never ran, exit 0"
else bad "GRP rc=$GRC: $(grep -E '^(GATE-RESULT|GATE-RUN)' "$GRW/grp.out" | tr '\n' ' ')"; fi
printf '<!-- SPEC_ADOPTION v1 -->\nadopted_from_sprint: 1\ndeclared_at_sha: abc1234\nrationale: fixture floor below the sprint\n' > "$GRR/_bmad-output/planning-artifacts/spec-adoption.md"
gr_run grq arms --gate toy2 --sprint 7 --step stories-test-strategy.md
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT 30 FAIL ' "$GRW/grq.out"; then ok "GRQ in force: row 30 runs and its seeded FAIL refuses, exit 1"
else bad "GRQ rc=$GRC: $(grep -E '^(GATE-RESULT|GATE-RUN)' "$GRW/grq.out" | tr '\n' ' ')"; fi

# GRW: each shipped gate's judgment rows are the escalated set the shipping validator derives (the worklist the runner writes)
for _t in planning story sprint-review retro; do
  _ipc=0; [ "$_t" != planning ] || _ipc=1
  AI_DLC_PROJECT_ROOT="$GRR" ip_pass "ge-$_t" "$_ipc" "$GRW/ge-$_t.out" "$GRW/ge-$_t.err" "$GRW/core/scripts/validate-gate-adjudication.sh" vga_main --expected "$_t"
  _ex="$(sort "$GRW/ge-$_t.out" | tr '\n' ' ')"
  _jr="$(awk -F'\t' '$2 == "judgment" {print $1}' "$GRR/.claude/skills/ai-dlc/gates/$_t.arms" | sort | tr '\n' ' ')"
  if [ -n "$_ex" ] && [ "$_ex" = "$_jr" ]; then ok "GRW $_t.arms judgment rows equal validate-gate-adjudication.sh --expected $_t ($_jr)"
  else bad "GRW $_t: arms judgment [$_jr] vs --expected [$_ex]"; fi
done

# VOC (BL-819): row 2c as the four real arms files carry it, run from a toy arms file. GM3 reads a row's id and kind only, so a
# wrong path in the arm string would SKIP empty, and read as a pass, at every gate.
#   VOCR the four rows are non-empty and identical. A consumer whose skill tree predates the row SKIPs the group.
#   VOCF a second entry on an off-set status: exit 1, REMEDY 2c names its path:line and not the first, in-set entry's. control: VOCP.
#   VOCP the same file with that status in the set: exit 0, row 2c PASS. control: VOCF.
#   VOCA VOCP's file plus a `Core ambiguity:` field line citing no push-candidate id: exit 1, REMEDY 2c names CORE-AMBIGUITY and that
#        line's path:line. control: VOCP (every status is in the set in both).
#   VOCS no pending.md: exit 0, row 2c SKIP reason=empty. control: VOCP (the same row reads the file when it is there).
VOCROW=""; VOCN=0; VOCSAME=1
for _t in planning story sprint-review retro; do
  _r="$(awk -F'\t' '$1 == "2c"' "$GRR/.claude/skills/ai-dlc/gates/$_t.arms")"
  [ -n "$_r" ] || continue
  VOCN=$((VOCN + 1)); [ -n "$VOCROW" ] || VOCROW="$_r"; [ "$_r" = "$VOCROW" ] || VOCSAME=0
done
if [ "$VOCN" = 0 ] && ! fx_dist_layout "$HERE"; then
  echo "  SKIP  VOC -- the installed planning, story, sprint-review and retro arms files predate row 2c"
else
  [ "$VOCN" = 4 ] && [ "$VOCSAME" = 1 ] && ok "VOCR planning, story, sprint-review and retro carry one identical row 2c" \
    || bad "VOCR row 2c is in $VOCN of 4 arms files, identical=$VOCSAME: [$VOCROW]"
  VOCP="$GRR/docs/escalations/pending.md"; cp "$VOCP" "$GRW/pending.voc" || { echo "FIXTURE BROKEN: VOC pending copy" >&2; exit 2; }
  printf '# gate_type: planning\n%s\n' "$VOCROW" > "$GRR/.claude/skills/ai-dlc/gates/toy5.arms"
  voc_run() { # <cell> <second entry's status, or - for no file> [a field line under that status]
    rm -rf "$GRR/_bmad-output/.gate-checkpoint"; rm -f "$VOCP"
    [ "$2" = - ] || printf '# Escalations\n\n## [S7-VOC-A] in the set - 2026-11-20\n**Status:** RESOLVED\n\n## [S7-VOC-B] the subject - 2026-11-20\n**Status:** %s\n' "$2" > "$VOCP"
    [ -z "${3:-}" ] || printf '%s\n' "$3" >> "$VOCP"
    gr_run "$1" arms --gate toy5 --sprint 7 --step requirements.md
  }
  voc_run vocf CLOSED_BY_LEAD
  VOCM="$(grep '^REMEDY 2c ' "$GRW/vocf.out")"
  if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT 2c FAIL ' "$GRW/vocf.out" && grep -qF 'docs/escalations/pending.md:7 ' <<< "$VOCM" && ! grep -qF 'docs/escalations/pending.md:4 ' <<< "$VOCM"; then
    ok "VOCF an off-set status in the second entry: exit 1, REMEDY 2c names docs/escalations/pending.md:7 alone"
  else bad "VOCF rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|gate-run:)' "$GRW/vocf.out" | tr '\n' ' ' | cut -c1-500)"; fi
  voc_run vocp DECIDED_AUTONOMOUSLY
  if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT 2c PASS ' "$GRW/vocp.out"; then ok "VOCP the same entry on an in-set status: exit 0, row 2c PASS"
  else bad "VOCP rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|gate-run:)' "$GRW/vocp.out" | tr '\n' ' ' | cut -c1-500)"; fi
  voc_run voca DECIDED_AUTONOMOUSLY '**Core ambiguity:** .claude/skills/ai-dlc/steps/retro.md - routed upstream'
  VOCM="$(grep '^REMEDY 2c ' "$GRW/voca.out")"
  if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT 2c FAIL ' "$GRW/voca.out" && grep -qF 'CORE-AMBIGUITY docs/escalations/pending.md:8 ' <<< "$VOCM"; then
    ok "VOCA a Core ambiguity line citing no push-candidate id: exit 1, REMEDY 2c names CORE-AMBIGUITY docs/escalations/pending.md:8"
  else bad "VOCA rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|gate-run:)' "$GRW/voca.out" | tr '\n' ' ' | cut -c1-500)"; fi
  voc_run vocs -
  if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT 2c SKIP .*reason=empty' "$GRW/vocs.out"; then ok "VOCS no pending.md: exit 0, row 2c SKIP reason=empty"
  else bad "VOCS rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|gate-run:)' "$GRW/vocs.out" | tr '\n' ' ' | cut -c1-500)"; fi
  cp "$GRW/pending.voc" "$VOCP"; rm -f "$GRR/.claude/skills/ai-dlc/gates/toy5.arms"
fi

# VOCG (BL-819): implementation gate 3's own row 2c, taken from the real implementation-g3.arms and run from a toy arms file.
#   VOCI that row is byte-identical to planning.arms's, the row VOCR holds the other three gates to.
#   VOCG two off-set statuses after an in-set one: exit 1, REMEDY 2c names both path:line and not the in-set entry's. A row that goes
#   through verdict.sh names none: its failing lines carry a line-number prefix gate_run.py does not read as failing. control: the
#   in-set entry in the same file; VOCP is the PASS twin of the same script. A consumer whose arms file predates the direct row SKIPs.
VOCGR="$(awk -F'\t' '$1 == "2c"' "$GRR/.claude/skills/ai-dlc/gates/implementation-g3.arms")"
if ! fx_dist_layout "$HERE" && case "$VOCGR" in ''|*verdict.sh*) true ;; *) false ;; esac; then
  echo "  SKIP  VOCG -- the installed implementation-g3.arms predates the direct row 2c"
else
  VOCM="$(awk -F'\t' '$1 == "2c"' "$GRR/.claude/skills/ai-dlc/gates/planning.arms")"
  [ -n "$VOCGR" ] && [ "$VOCGR" = "$VOCM" ] && ok "VOCI implementation-g3.arms carries planning.arms's row 2c byte for byte" \
    || bad "VOCI implementation-g3.arms row 2c [$VOCGR] is not planning.arms's [$VOCM]"
  VOCGP="$GRR/docs/escalations/pending.md"; cp "$VOCGP" "$GRW/pending.vocg" || { echo "FIXTURE BROKEN: VOCG pending copy" >&2; exit 2; }
  printf '# gate_type: implementation\n%s\n' "$VOCGR" > "$GRR/.claude/skills/ai-dlc/gates/toyg3.arms"
  printf '# Escalations\n\n## [S7-VOCG-A] in the set - 2026-11-20\n**Status:** RESOLVED\n\n## [S7-VOCG-B] off the set - 2026-11-20\n**Status:** CLOSED_BY_LEAD\n\n## [S7-VOCG-C] off the set too - 2026-11-20\n**Status:** WONTFIX_BY_LEAD\n' > "$VOCGP"
  rm -rf "$GRR/_bmad-output/.gate-checkpoint"
  gr_run vocg arms --gate toyg3 --sprint 7 --step implementation.md
  VOCM="$(grep '^REMEDY 2c ' "$GRW/vocg.out")"
  if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT 2c FAIL ' "$GRW/vocg.out" && grep -qF 'docs/escalations/pending.md:7 ' <<< "$VOCM" \
    && grep -qF 'docs/escalations/pending.md:10 ' <<< "$VOCM" && ! grep -qF 'docs/escalations/pending.md:4 ' <<< "$VOCM"; then
    ok "VOCG implementation gate 3's row 2c over two off-set statuses: exit 1, REMEDY 2c names docs/escalations/pending.md:7 and :10, not :4"
  else bad "VOCG rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|gate-run:)' "$GRW/vocg.out" | tr '\n' ' ' | cut -c1-500)"; fi
  cp "$GRW/pending.vocg" "$VOCGP"; rm -f "$GRR/.claude/skills/ai-dlc/gates/toyg3.arms"; rm -rf "$GRR/_bmad-output/.gate-checkpoint"
fi

# LT (BL-819): row 2t, the suppression lifetimes, taken from the real arms files and run from a toy arms file over the real script.
#   LTR planning, story, sprint-review, retro and bug-investigation carry one identical row 2t and implementation-g3.arms none
#       (gate-transition.sh runs the script there). A consumer whose five arms files all predate the row SKIPs the group.
#   LTF an expired suppression of check 32, recorded FAIL at two gates since: exit 1, nonce=-, no OPEN, REMEDY 2t names that entry
#       and not the RESOLVED one before it. control: LTC, LTM.
#   LTC LTF's file plus a fresh SUPPRESSED entry for the same check: exit 0, row 2t PASS citing the supersession. control: LTF.
#   LTM LTF's pending.md with no gate-metrics.jsonl: exit 0, row 2t PASS over one suppression, zero gates. control: LTF.
#   LTS no pending.md: exit 0, row 2t SKIP reason=empty. control: LTF (the same row reads the file when it is there).
LTROW=""; LTN=0; LTSAME=1
for _t in planning story sprint-review retro bug-investigation; do
  _r="$(awk -F'\t' '$1 == "2t"' "$GRR/.claude/skills/ai-dlc/gates/$_t.arms")"
  [ -n "$_r" ] || continue
  LTN=$((LTN + 1)); [ -n "$LTROW" ] || LTROW="$_r"; [ "$_r" = "$LTROW" ] || LTSAME=0
done
if [ "$LTN" = 0 ] && ! fx_dist_layout "$HERE"; then
  echo "  SKIP  LT -- the installed arms files predate row 2t"
else
  LTG3="$(awk -F'\t' '$1 == "2t" || $1 == "2c" { printf "%s ", $1 }' "$GRR/.claude/skills/ai-dlc/gates/implementation-g3.arms")"
  [ "$LTN" = 5 ] && [ "$LTSAME" = 1 ] && [ "$LTG3" = "2c " ] && ok "LTR planning, story, sprint-review, retro and bug-investigation carry one identical row 2t; implementation-g3 carries 2c and no 2t" \
    || bad "LTR row 2t is in $LTN of 5 arms files, identical=$LTSAME, implementation-g3 rows=[$LTG3]: [$LTROW]"
  LTP="$GRR/docs/escalations/pending.md"
  cp "$LTP" "$GRW/pending.lt" && cp "$GRM" "$GRW/metrics.lt" && [ ! -e "$GRR/docs/escalations/pending-archive.md" ] || { echo "FIXTURE BROKEN: LT world" >&2; exit 2; }
  printf '# gate_type: planning\n%s\n' "$LTROW" > "$GRR/.claude/skills/ai-dlc/gates/toylt.arms"
  lt_sup() { printf '\n## %s\n**Status:** SUPPRESSED\n**Suppresses:** [core] 32 — BMAD invocation ids resolve\n**Expires after:** 1 gates\n**Operator authorization:** %s | "Override, proceed, file backlog item"\n' "$1" "$2"; }
  lt_run() { # <cell>
    rm -rf "$GRR/_bmad-output/.gate-checkpoint"; gr_run "$1" arms --gate toylt --sprint 7 --step requirements.md
    LTM="$(grep '^REMEDY 2t ' "$GRW/$1.out")"; LTL="$(grep '^GATE-RESULT 2t ' "$GRW/$1.out")"
  }
  lt_gates() { local t; for t in 2026-05-01T01:00:00Z 2026-05-02T01:00:00Z; do printf '{"v":1,"sprint":7,"gate":"planning","phase":"requirements","ts":"%s","sha":"d","catalog":"core","check":"32","title":"t","verdict":"FAIL","defect_class":null,"evidence":"e","tok_slice":1}\n' "$t"; done > "$GRM"; }
  lt_bad() { bad "$1 rc=$GRC: $(grep -E '^(GATE-RESULT|REMEDY|GATE-RUN|gate-run:)' "$GRW/$2.out" | tr '\n' ' ' | cut -c1-600)"; }
  { printf '# Escalations\n\n## [S7-LT-A] a closed question - 2026-04-29\n**Status:** RESOLVED\n'; lt_sup '[S7-LT-B] the expired suppression - 2026-04-30' 2026-04-30T00:00:00Z; } > "$LTP"
  lt_gates
  lt_run ltf
  if [ "$GRC" = 1 ] && grep -q '^GATE-RUN toylt arms FAIL nonce=- ' "$GRW/ltf.out" && [ "$(gr_ckpt)" = 0 ] && [[ "$LTL" == 'GATE-RESULT 2t FAIL '* ]] \
    && grep -qF "suppression of check '32' is past its lifetime" <<< "$LTM" && grep -qF 'VIOLATION entry: ## [S7-LT-B] the expired suppression - 2026-04-30' <<< "$LTM" && ! grep -qF 'S7-LT-A' <<< "$LTM"; then
    ok "LTF an expired suppression of a still-failing check: exit 1, no nonce, no OPEN, REMEDY 2t names [S7-LT-B] alone"
  else lt_bad LTF ltf; fi
  rm -f "$GRM"; lt_run ltm
  if [ "$GRC" = 0 ] && [[ "$LTL" == 'GATE-RESULT 2t PASS '*' suppressed=1 '*' gates_recorded=0 '* ]]; then ok "LTM the same pending.md with no gate-metrics.jsonl: exit 0, row 2t PASS over suppressed=1, gates_recorded=0"
  else lt_bad LTM ltm; fi
  lt_gates
  lt_sup '[S7-LT-C] the renewal - 2026-05-02' 2026-05-02T02:00:00Z >> "$LTP"
  lt_run ltc
  if [ "$GRC" = 0 ] && [[ "$LTL" == 'GATE-RESULT 2t PASS '*"WARN: superseded: check '32' "*'[S7-LT-B]'* ]]; then ok "LTC a fresh SUPPRESSED entry for the same check: exit 0, row 2t PASS, [S7-LT-B] superseded"
  else lt_bad LTC ltc; fi
  rm -f "$LTP"; lt_run lts
  if [ "$GRC" = 0 ] && [[ "$LTL" == 'GATE-RESULT 2t SKIP '*'reason=empty'* ]]; then ok "LTS no pending.md: exit 0, row 2t SKIP reason=empty"
  else lt_bad LTS lts; fi
  cp "$GRW/pending.lt" "$LTP"; cp "$GRW/metrics.lt" "$GRM"; rm -f "$GRR/.claude/skills/ai-dlc/gates/toylt.arms"; rm -rf "$GRR/_bmad-output/.gate-checkpoint"
fi

# GRS (BL-1209): a repeated --series at a gate checks EVERY series, not only the last. Row 24 of gate toy3 is a stub that
# FAILs on a series naming "bad"; a {SERIES} row given two series is planned once per series (24.0, 24.1).
#   GRS1 bad-then-good: exit 1, the exact single-failure line (examined=-, one evidence cite with no comma, naming
#        bad-p), two outputs (a last-value parse acquits). control: GRS3.
#   GRS2 bad-a, good, bad-b: exit 1, exactly one GATE-RESULT 24 line, a FAIL naming BOTH bad-a-p and bad-b-p, three
#        outputs (a first-series-only expansion, or a first-failure-only verdict, acquits). control: GRS3.
#   GRS3 one good series: exit 0, GATE-RESULT 24 PASS naming good-p, one output 24.out.
printf '#!/usr/bin/env bash\ncase "$2" in *bad*) echo "FAIL seeded at $2:1"; exit 1 ;; esac\necho "ok series $2"\n' > "$GRW/core/scripts/stub-series.sh"
printf '# gate_type: planning\n1\tjudgment\t-\t-\n24\tscript\tstub-series.sh --series {SERIES}\tlegacy\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"
grs_run() { # <cell> <series...>: one gate-run.sh arms start; sets GRC and GRS_N (row-24 outputs written)
  local c="$1"; shift; local a=() s
  for s in "$@"; do a+=(--series "$s"); done
  rm -rf "$GRR/_bmad-output/gate-run" "$GRR/_bmad-output/.gate-checkpoint" "$GRR/_bmad-output/gate-adjudication"
  gr_run "$c" arms --gate toy3 --sprint 7 --step architecture.md "${a[@]}"
  GRS_N="$(ls "$GRR"/_bmad-output/gate-run/*/ 2> /dev/null | grep -c '^24.*\.out$')" || GRS_N=0
}
grs_run grs1 s7/bad-p s7/good-p
if [ "$GRC" = 1 ] && grep -qE '^GATE-RESULT 24 FAIL examined=- evidence=[^ ,]+:1 rc=1 FAIL seeded at s7/bad-p:1$' "$GRW/grs1.out" && [ "$GRS_N" = 2 ]; then
  ok "GRS 1 --series s7/bad-p --series s7/good-p: exit 1, GATE-RESULT 24 FAIL examined=- with one evidence cite names s7/bad-p, 2 outputs"
else bad "GRS 1 rc=$GRC outputs=$GRS_N: $(grep -E '^(GATE-RESULT 24|GATE-RUN)' "$GRW/grs1.out" | tr '\n' ' ')"; fi
grs_run grs2 s7/bad-a-p s7/good-p s7/bad-b-p
_g="$(grep -c '^GATE-RESULT 24 ' "$GRW/grs2.out")" || _g=0
if [ "$GRC" = 1 ] && [ "$_g" = 1 ] && grep -q '^GATE-RESULT 24 FAIL .*FAIL seeded at s7/bad-a-p:1' "$GRW/grs2.out" \
  && grep -q '^GATE-RESULT 24 FAIL .*FAIL seeded at s7/bad-b-p:1' "$GRW/grs2.out" && [ "$GRS_N" = 3 ]; then
  ok "GRS 2 --series s7/bad-a-p --series s7/good-p --series s7/bad-b-p: exit 1, one GATE-RESULT 24 FAIL names s7/bad-a-p and s7/bad-b-p, 3 outputs"
else bad "GRS 2 rc=$GRC lines=$_g outputs=$GRS_N: $(grep -E '^(GATE-RESULT 24|GATE-RUN)' "$GRW/grs2.out" | tr '\n' ' ')"; fi
grs_run grs3 s7/good-p
if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT 24 PASS .*ok series s7/good-p' "$GRW/grs3.out" && [ "$GRS_N" = 1 ]; then
  ok "GRS 3 one --series s7/good-p: exit 0, GATE-RESULT 24 PASS names s7/good-p, 1 output"
else bad "GRS 3 rc=$GRC outputs=$GRS_N: $(grep -E '^(GATE-RESULT 24|GATE-RUN)' "$GRW/grs3.out" | tr '\n' ' ')"; fi

# --- GX: a consumer extension check with a GATE_ARM line is a script row (BL-819) ---------------------------------
# A gate `toy3` of gate_type planning (judgment row 1) and one extension entry hooking steps/gate-validation.md. The armed
# check ZA runs a native script in the consumer machinery home (scripts/ai-dlc-local/, the declared default); the unarmed
# ZU stays a lead row.
#   GXA  armed ZA + unarmed ZU: exit 0, ZA is a script PASS with the script's examined count and evidence, ZU is exactly
#        PENDING examined=- evidence=- lead (extension extensions/zx.md). control: GXO (the same ZA with no GATE_ARM).
#   GXO  the same anchors with no GATE_ARM line: ZA reads PENDING lead, the script never runs.
#   GXT/GXN/GXK/GXI  a refused GATE_ARM (order, no-match, count, indented) is a FAIL row for ZA citing the entry line, exit 1,
#        never PENDING lead. GXU  the same line on a check the gate type does not select changes nothing. GXM  a well-formed
#        armed check in a second entry still runs beside a refused one.#   GXC  an armed id equal to the core row id 1: exit 2, names the core row. control: GXA.
GXL="$GRR/scripts/ai-dlc-local"; GXE="$GRR/.claude/skills/ai-dlc/extensions/zx.md"
mkdir -p "$GXL" "$GRR/.claude/skills/ai-dlc/extensions" || { echo "FIXTURE BROKEN: gx extension dirs" >&2; exit 2; }
printf '#!/usr/bin/env bash\necho "GATE-ARM ZA PASS examined=3 za:1 read three"\n' > "$GXL/za.sh"
printf '# gate_type: planning\n1\tjudgment\t-\t-\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"
gx_ext() { # <za's extra lines>: the entry, ZA's anchor first, then ZU's
  printf -- '---\nname: zx\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n# zx\n\n<!-- CHECK_LOADED: %s -->\n%s\nZA text.\n\n<!-- CHECK_LOADED: ZU -->\nZU text.\n' "${2:-ZA}" "$1" > "$GXE"
}
gx_run() { rm -rf "$GRR/_bmad-output/.gate-checkpoint" "$GRR/_bmad-output/gate-adjudication"; gr_run "$1" arms --gate toy3 --sprint 7 --step requirements.md; }

gx_ext '<!-- GATE_ARM: za.sh | native -->'; gx_run gxa
if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT ZA PASS examined=3 .*za:1' "$GRW/gxa.out" \
   && grep -qxF 'GATE-RESULT ZU PENDING examined=- evidence=- lead (extension extensions/zx.md)' "$GRW/gxa.out" \
   && grep -qxF 'LEAD-ROWS: ZU' "$GRW/gxa.out"; then
  ok "GXA armed ZA is a script PASS (examined=3, evidence za:1) and unarmed ZU is the exact PENDING lead line, exit 0; LEAD-ROWS: ZU (armed ZA not owed)"
else bad "GXA rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZU)|GATE-RUN|LEAD-ROWS)' "$GRW/gxa.out" | tr '\n' ' ')"; fi

gx_ext ''; gx_run gxo
if [ "$GRC" = 0 ] && grep -q '^GATE-RESULT ZA PENDING examined=- evidence=- lead (extension extensions/zx.md)$' "$GRW/gxo.out" && ! cmp -s "$GRW/gxa.out" "$GRW/gxo.out"; then
  ok "GXO the same ZA with no GATE_ARM line stays a PENDING lead row (GXA's output differs)"
else bad "GXO rc=$GRC: $(grep -E '^GATE-RESULT ZA' "$GRW/gxo.out" | tr '\n' ' ')"; fi

gx_ref() { # <label> <reason> <za's extra lines>: a refused GATE_ARM is a FAIL row for ZA citing the entry line, never PENDING lead
  gx_ext "$3"; gx_run "$1"
  if [ "$GRC" = 1 ] && grep -q "^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 GATE_ARM line refused ($2); expected <!-- GATE_ARM: <arm> | native" "$GRW/$1.out" \
     && ! grep -q '^GATE-RESULT ZA PENDING' "$GRW/$1.out" && grep -q '^GATE-RESULT ZU PENDING' "$GRW/$1.out" && grep -q '^GATE-RUN toy3 arms FAIL' "$GRW/$1.out"; then
    ok "$1 refused GATE_ARM ($2): exit 1, ZA is a FAIL row citing extensions/zx.md:9 (not PENDING lead), ZU still runs, GATE-RUN FAIL"
  else bad "$1 rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZU)|GATE-RUN)' "$GRW/$1.out" | tr '\n' ' ' | cut -c1-400)"; fi
}
gx_ref gxt order $'<!-- GATE_ARM: za.sh | native -->\n<!-- GATE_TYPES: planning -->'
gx_ref gxn no-match '<!-- GATE_ARM za.sh | native -->'
gx_ref gxk count '<!-- GATE_ARM: za.sh | lead -->'
gx_ref gxi indented '  <!-- GATE_ARM: za.sh | native -->'

# GXU: the same malformed line on a check the gate type does not select changes nothing: ZA carries GATE_TYPES: other, so toy3
# (planning) plans it exactly as with no GATE_ARM line (control: the same entry without the line, byte-identical output).
gx_ext $'<!-- GATE_TYPES: other -->\n<!-- GATE_ARM za.sh | native -->'; gx_run gxu1; GXU1C="$GRC"
gx_ext '<!-- GATE_TYPES: other -->'; gx_run gxu2; GXU2C="$GRC"
if [ "$GXU1C" = 0 ] && [ "$GXU2C" = 0 ] && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxu1.out" && ! grep -q 'GATE-RESULT ZA' "$GRW/gxu1.out" \
   && ! cmp -s "$GRW/gxu1.out" "$GRW/gxa.out" && [ "$(grep '^GATE-RESULT' "$GRW/gxu1.out")" = "$(grep '^GATE-RESULT' "$GRW/gxu2.out")" ] \
   && [ -n "$(grep '^GATE-RESULT' "$GRW/gxu1.out")" ]; then
  ok "GXU a malformed GATE_ARM on a check toy3 does not select: exit 0, output identical to the same entry without the line"
else bad "GXU rc1=$GXU1C rc2=$GXU2C: $(grep -E '^(GATE-RESULT|GATE-RUN)' "$GRW/gxu1.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXM: a refused check in one entry beside a well-formed armed check in a second entry: ZB still runs (PASS from its script).
printf '#!/usr/bin/env bash\necho "GATE-ARM ZB PASS examined=2 zb:1 read two"\n' > "$GXL/zb.sh"
GXE2="$GRR/.claude/skills/ai-dlc/extensions/zy.md"
printf -- '---\nname: zy\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n# zy\n\n<!-- CHECK_LOADED: ZB -->\n<!-- GATE_ARM: zb.sh | native -->\nZB text.\n' > "$GXE2"
gx_ext '<!-- GATE_ARM za.sh | native -->'; gx_run gxm
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 GATE_ARM line refused (no-match)' "$GRW/gxm.out" \
   && grep -q '^GATE-RESULT ZB PASS examined=2 .*zb:1' "$GRW/gxm.out"; then
  ok "GXM a refused ZA (zx.md) beside a well-formed armed ZB (zy.md): ZA FAIL, ZB a script PASS, exit 1"
else bad "GXM rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZB)|GATE-RUN)' "$GRW/gxm.out" | tr '\n' ' ' | cut -c1-300)"; fi
rm -f "$GXE2"

gx_ext '<!-- GATE_ARM: za.sh | native -->' 1; gx_run gxc
if [ "$GRC" = 2 ] && grep -q 'is a core row of toy3' "$GRW/gxc.out"; then
  ok "GXC an armed extension id equal to core row 1: exit 2, names the core row"
else bad "GXC rc=$GRC: $(head -3 "$GRW/gxc.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXR: a REFUSED GATE_ARM on the core id 1 is exit 2 too (control: GXC), not a FAIL row overwriting the core row.
gx_ext '<!-- GATE_ARM za.sh | native -->' 1; gx_run gxr
if [ "$GRC" = 2 ] && grep -q 'is a core row of toy3' "$GRW/gxr.out"; then
  ok "GXR a refused GATE_ARM on core row id 1: exit 2, names the core row"
else bad "GXR rc=$GRC: $(head -3 "$GRW/gxr.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXD: an indented GATE_TYPES line is refused whether or not a GATE_ARM follows; its types still select (planning -> ZA FAIL;
# other -> ZA absent, output identical to GXU2).
gx_ext $'  <!-- GATE_TYPES: planning -->\n<!-- GATE_ARM: za.sh | native -->'; gx_run gxd1
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 GATE_TYPES line refused (types-indented); expected <!-- GATE_TYPES:' "$GRW/gxd1.out" \
   && ! grep -q '^GATE-RESULT ZA PASS' "$GRW/gxd1.out" && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxd1.out"; then
  ok "GXD1 indented GATE_TYPES: planning above a GATE_ARM: exit 1, ZA FAIL (types-indented) citing extensions/zx.md:9, the arm never runs"
else bad "GXD1 rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZU)|GATE-RUN)' "$GRW/gxd1.out" | tr '\n' ' ' | cut -c1-400)"; fi
gx_ext $'  <!-- GATE_TYPES: other -->\n<!-- GATE_ARM: za.sh | native -->'; gx_run gxd2
if [ "$GRC" = 0 ] && ! grep -q 'GATE-RESULT ZA' "$GRW/gxd2.out" && [ -n "$(grep '^GATE-RESULT' "$GRW/gxd2.out")" ] \
   && [ "$(grep '^GATE-RESULT' "$GRW/gxd2.out")" = "$(grep '^GATE-RESULT' "$GRW/gxu2.out")" ]; then
  ok "GXD2 indented GATE_TYPES: other: toy3 does not select ZA, GATE-RESULT lines identical to GXU2"
else bad "GXD2 rc=$GRC: $(grep -E '^(GATE-RESULT|GATE-RUN)' "$GRW/gxd2.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXE: an armed extension check whose script is absent from an EXISTING machinery home FAILs only its own row; ZB (zy.md) still
# runs, unarmed ZU stays PENDING. Near-misses: a toy.arms script row naming an absent CORE script stays exit 2; a missing
# machinery home stays exit 2.
GXE2="$GRR/.claude/skills/ai-dlc/extensions/zy.md"
printf -- '---\nname: zy\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n# zy\n\n<!-- CHECK_LOADED: ZB -->\n<!-- GATE_ARM: zb.sh | native -->\nZB text.\n' > "$GXE2"
gx_ext '<!-- GATE_ARM: zm.sh | native -->'; gx_run gxe1
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 .*zm.sh.*scripts/ai-dlc-local/' "$GRW/gxe1.out" \
   && grep -q '^GATE-RESULT ZB PASS examined=2 .*zb:1' "$GRW/gxe1.out" && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxe1.out"; then
  ok "GXE1 a GATE_ARM naming an absent zm.sh: exit 1, ZA FAIL naming zm.sh and the machinery home, ZB PASS, ZU PENDING"
else bad "GXE1 rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZB|ZU)|GATE-RUN)' "$GRW/gxe1.out" | tr '\n' ' ' | cut -c1-400)"; fi
rm -f "$GXE2"
mv "$GXL" "$GXL.away"; gx_ext '<!-- GATE_ARM: za.sh | native -->'; gx_run gxe2; mv "$GXL.away" "$GXL"
if [ "$GRC" = 2 ] && grep -q 'not in the consumer machinery home' "$GRW/gxe2.out"; then
  ok "GXE2 a missing machinery home directory stays exit 2"
else bad "GXE2 rc=$GRC: $(head -3 "$GRW/gxe2.out" | tr '\n' ' ' | cut -c1-300)"; fi
printf '# gate_type: planning\n1\tjudgment\t-\t-\n2\tscript\tnosuch-core.sh\tnative\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"
gx_ext ''; gx_run gxe3
printf '# gate_type: planning\n1\tjudgment\t-\t-\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"
if [ "$GRC" = 2 ] && grep -q 'nosuch-core.sh is not beside gate-run.sh' "$GRW/gxe3.out"; then
  ok "GXE3 a core arms row naming an absent core script stays exit 2, not beside gate-run.sh"
else bad "GXE3 rc=$GRC: $(head -3 "$GRW/gxe3.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXP/GXV: an extension arm that does not build (an unfilled placeholder) or whose script emits a GATE-ARM line for an id
# it does not own FAILs only its own row; ZB (zy.md) still runs, core row 1 keeps its own verdict. Near-misses: the same
# defect on a core toy3.arms row stays exit 2.
#   GXP1 ZA's arm carries {NOSUCH}: exit 1, ZA FAIL citing extensions/zx.md:9 and naming {NOSUCH}, its REMEDY taking ZA
#        through Gate Failure and telling the author to fix the extension's GATE_ARM arm, ZB PASS, ZU PENDING.
#   GXP2 core row 2's arm carries {NOSUCH}: exit 2 naming row 2 and {NOSUCH}.
#   GXV1 zv.sh prints ZA PASS, then a GATE-ARM line for core id 1: exit 1, ZA FAIL naming '1' and its output line 2,
#        row 1 still PENDING adjudicator, ZB PASS.
#   GXV2 core native row 2 (stub-n4.sh) prints a GATE-ARM line for 25: exit 2 naming the undeclared id.
printf -- '---\nname: zy\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n# zy\n\n<!-- CHECK_LOADED: ZB -->\n<!-- GATE_ARM: zb.sh | native -->\nZB text.\n' > "$GXE2"
printf '#!/usr/bin/env bash\necho "GATE-ARM ZA PASS examined=3 zv:1 read three"\necho "GATE-ARM 1 FAIL examined=1 zv:2 stray"\n' > "$GXL/zv.sh"
gx_ext '<!-- GATE_ARM: za.sh {NOSUCH} | native -->'; gx_run gxp1
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 GATE_ARM arm refused: row ZA: placeholder {NOSUCH} is unfilled' "$GRW/gxp1.out" \
   && grep -q "^REMEDY ZA take Check ZA through gate-validation.md Gate Failure .*is unfilled; fix the extension.s GATE_ARM arm that names {NOSUCH}" "$GRW/gxp1.out" \
   && grep -q '^GATE-RESULT ZB PASS examined=2 .*zb:1' "$GRW/gxp1.out" && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxp1.out"; then
  ok "GXP1 an extension arm with an unfilled {NOSUCH}: exit 1, ZA FAIL citing extensions/zx.md:9 and naming {NOSUCH}, ZB PASS, ZU PENDING"
else bad "GXP1 rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZB|ZU)|GATE-RUN)|^gate-run:' "$GRW/gxp1.out" | tr '\n' ' ' | cut -c1-400)"; fi
gx_ext '<!-- GATE_ARM: zv.sh | native -->'; gx_run gxv1
if [ "$GRC" = 1 ] && grep -q "^GATE-RESULT ZA FAIL examined=- evidence=.* GATE_ARM script emitted GATE-ARM for undeclared id '1' (output line 2)" "$GRW/gxv1.out" \
   && grep -qxF 'GATE-RESULT 1 PENDING examined=- evidence=- adjudicator' "$GRW/gxv1.out" && grep -q '^GATE-RESULT ZB PASS examined=2 .*zb:1' "$GRW/gxv1.out"; then
  ok "GXV1 an extension script emitting GATE-ARM for core id 1: exit 1, ZA FAIL naming '1' at output line 2, row 1 PENDING adjudicator, ZB PASS"
else bad "GXV1 rc=$GRC: $(grep -E '^(GATE-RESULT (1|ZA|ZB)|GATE-RUN)|^gate-run:' "$GRW/gxv1.out" | tr '\n' ' ' | cut -c1-400)"; fi
rm -f "$GXE2" "$GXL/zv.sh"
gx_ext ''
printf '# gate_type: planning\n1\tjudgment\t-\t-\n2\tscript\tstub-ok.sh {NOSUCH}\tlegacy\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"; gx_run gxp2; GXP2C="$GRC"
printf '# gate_type: planning\n1\tjudgment\t-\t-\n2\tscript\tstub-n4.sh\tnative\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"; gx_run gxv2
printf '# gate_type: planning\n1\tjudgment\t-\t-\n' > "$GRR/.claude/skills/ai-dlc/gates/toy3.arms"
if [ "$GRC" = 2 ] && grep -q "gate-run: 2 emitted GATE-ARM for undeclared id '25'" "$GRW/gxv2.out"; then
  ok "GXV2 a core native row emitting GATE-ARM for an undeclared id stays exit 2"
else bad "GXV2 rc=$GRC: $(head -3 "$GRW/gxv2.out" | tr '\n' ' ' | cut -c1-300)"; fi
if [ "$GXP2C" = 2 ] && grep -q 'gate-run: row 2: placeholder {NOSUCH} is unfilled' "$GRW/gxp2.out" && ! grep -q '^GATE-RESULT' "$GRW/gxp2.out"; then
  ok "GXP2 a core row with an unfilled {NOSUCH} stays exit 2 naming row 2, no GATE-RESULT line"
else bad "GXP2 rc=$GXP2C: $(head -3 "$GRW/gxp2.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXQ: the near-miss for GXR/GXC, an UNARMED extension check whose id is core row 1: exit 0, row 1 printed once, its core
# verdict (PENDING adjudicator), ZU PENDING.
gx_ext '' 1; gx_run gxq
if [ "$GRC" = 0 ] && [ "$(grep -c '^GATE-RESULT 1 ' "$GRW/gxq.out")" = 1 ] && grep -qxF 'GATE-RESULT 1 PENDING examined=- evidence=- adjudicator' "$GRW/gxq.out" \
   && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxq.out"; then
  ok "GXQ an unarmed extension check with core id 1: exit 0, one GATE-RESULT 1 line, PENDING adjudicator, ZU PENDING"
else bad "GXQ rc=$GRC: $(grep -E '^(GATE-RESULT|GATE-RUN)|^gate-run:' "$GRW/gxq.out" | tr '\n' ' ' | cut -c1-300)"; fi

# GXD3: an indented GATE_TYPES line with NO GATE_ARM after it is refused too (GXD1 has one): exit 1, ZA FAIL types-indented.
gx_ext '  <!-- GATE_TYPES: planning -->'; gx_run gxd3
if [ "$GRC" = 1 ] && grep -q '^GATE-RESULT ZA FAIL examined=- evidence=extensions/zx.md:9 GATE_TYPES line refused (types-indented); expected <!-- GATE_TYPES:' "$GRW/gxd3.out" \
   && grep -q '^GATE-RESULT ZU PENDING' "$GRW/gxd3.out"; then
  ok "GXD3 an indented GATE_TYPES: planning with no GATE_ARM: exit 1, ZA FAIL (types-indented) citing extensions/zx.md:9"
else bad "GXD3 rc=$GRC: $(grep -E '^(GATE-RESULT (ZA|ZU)|GATE-RUN)' "$GRW/gxd3.out" | tr '\n' ' ' | cut -c1-300)"; fi
rm -f "$GXE"

# --- GXS: an armed check run once per story is judged on EVERY story, any FAIL wins (BL-819) -------------------------
# ZS takes {STORY}; the stories are a-fail.md (sorted FIRST, its text carries the word seeded) and b-ok.md (sorted last).
#   GXS1 the arm FAILs a-fail.md and PASSes b-ok.md: GATE-RESULT ZS FAIL naming a-fail.md, exit 1. control: GXS2.
#   GXS2 the same arm over two clean stories: GATE-RESULT ZS PASS examined=2 (the sum), exit 0.
GXD="$GRR/_bmad-output/planning-artifacts/s7/stories"
mkdir -p "$GXD" || { echo "FIXTURE BROKEN: gxs stories dir" >&2; exit 2; }
printf '#!/usr/bin/env bash\nif grep -q seeded "$1"; then echo "GATE-ARM ZS FAIL examined=1 $1:1 seeded offender"; else echo "GATE-ARM ZS PASS examined=1 $1:1 clean"; fi\n' > "$GXL/zs.sh"
printf '# b\nclean\n' > "$GXD/b-ok.md"
gx_ext '<!-- GATE_ARM: zs.sh {STORY} | native -->' ZS
printf '# a\nseeded\n' > "$GXD/a-fail.md"; gx_run gxs1; GXS1C="$GRC"
printf '# a\nclean\n' > "$GXD/a-fail.md"; gx_run gxs2; GXS2C="$GRC"
if [ "$GXS1C" = 1 ] && grep -q '^GATE-RESULT ZS FAIL .*a-fail\.md:1 seeded offender$' "$GRW/gxs1.out" && ! grep -q '^GATE-RESULT ZS PASS' "$GRW/gxs1.out" \
   && [ "$GXS2C" = 0 ] && grep -q '^GATE-RESULT ZS PASS examined=2 ' "$GRW/gxs2.out" && ! cmp -s "$GRW/gxs1.out" "$GRW/gxs2.out"; then
  ok "GXS an armed {STORY} check over a-fail.md (FAIL) and b-ok.md (PASS) reads FAIL naming a-fail.md, exit 1; the same over two clean stories reads PASS examined=2, exit 0"
else bad "GXS rc1=$GXS1C rc2=$GXS2C: $(grep -E '^GATE-RESULT ZS' "$GRW/gxs1.out" "$GRW/gxs2.out" | tr '\n' ' ')"; fi
rm -f "$GXE" "$GXD/a-fail.md" "$GXD/b-ok.md"

# --- C7A: check 7 arm A, a path the story names that is absent at its head (BL-1186) --------------------
# One head repo (a base commit holding gone.md, a head commit deleting it) and one lead repo that commits lead-rec.md and
# gone.md; story A names a deferred-AC deliverable and a lead-committed record, story B adds a non-deferred-AC path and
# the base-deleted one. The REAL validate-gate3-tables.sh 7 runs once per story.
C7P=_bmad-output/planning-artifacts; C7I=_bmad-output/implementation-artifacts
C7A="$C7P/s1/stories/story-1-1-a.md"; C7B="$C7P/s1/stories/story-1-2-b.md"; C7C="$C7P/s1/stories/story-1-3-c.md"
C7H="$T/c7h"; C7L="$T/c7l"
mkdir -p "$C7H/$C7P/s1/stories" "$C7L/$C7P/s1/stories" "$C7L/$C7I"
gitw "$C7H" init -q; gitw "$C7L" init -q
printf 'x\n' > "$C7H/$C7P/s1/gone.md"; printf 'x\n' > "$C7H/$C7P/prd.md"
gitw "$C7H" add -A && gitw "$C7H" commit -qm base; C7BASE="$(gitw "$C7H" rev-parse HEAD)"
rm "$C7H/$C7P/s1/gone.md"; printf 'x\n' > "$C7H/$C7P/s1/architecture-s1.md"
printf -- '---\ndeferred_acs: [AC4]\n---\n# A\n- **AC4 (EXISTENTIAL).** Record `%s/s1/produced-rec.md` is written later.\n- Lead input `%s/s1/lead-rec.md` read.\n- Output `%s/s1/x.md` (AC4, AC5) written at deploy.\n' "$C7P" "$C7P" "$C7P" > "$C7H/$C7A"
printf -- '---\ndeferred_acs:\n  - AC4: deploy-pending\n  - AC9\nstatus: ready\n---\n# C\n- Reads `%s/s1/architecture-s1.md`.\n- **AC4 (EXISTENTIAL).** Record `%s/s1/block-rec.md` is written later.\n' "$C7P" "$C7P" > "$C7H/$C7C"
printf -- '---\ndeferred_acs: [AC4]\n---\n# B\n- **AC4 (EXISTENTIAL).** Record `%s/s1/produced-rec.md` is written later.\n- **AC2 (UNIVERSAL).** Reads `%s/s1/nondeferred-rec.md` and `%s/s1/gone.md` and `%s/s1/lead-rec.md`.\n- Plain input `%s/s1/in.json`.\n- **AC4 (EXISTENTIAL).** Longer record `%s/s1/in.json.gz` is written later.\n- **AC4 (EXISTENTIAL).** Also `%s/s1/stories/y.md` and `%s/s10/z.md`.\n' "$C7P" "$C7P" "$C7P" "$C7P" "$C7P" "$C7P" "$C7P" "$C7P" > "$C7H/$C7B"
gitw "$C7H" add -A && gitw "$C7H" commit -qm head; C7HEAD="$(gitw "$C7H" rev-parse HEAD)"
cp "$C7H/$C7A" "$C7H/$C7B" "$C7H/$C7C" "$C7L/$C7P/s1/stories/"; printf 'x\n' > "$C7L/$C7P/s1/lead-rec.md"; printf 'x\n' > "$C7L/$C7P/s1/gone.md"
printf 'sprint: 1\nstatus: in_progress\nstories:\n  story-1:\n    status: review\n    file: %s\n  story-2:\n    status: review\n    file: %s\n  story-3:\n    status: review\n    file: %s\n' "$C7A" "$C7B" "$C7C" > "$C7L/$C7I/sprint-status.yaml"
gitw "$C7L" add -A && gitw "$C7L" commit -qm lead
printf 'HERMETIC-CONSUMED core/scripts/validate-gate3-tables.sh\n'
c7run() { # <cell> <story>: one start of the real check 7, output in $T/<cell>.out
  local _k=0; case "$1" in c7a|c7b) _k=1 ;; esac # a passing and a refusing check are also command-line cells
  ( cd "$C7H" && AI_DLC_PROJECT_ROOT="$C7H" ip_pass "$1" "$_k" "$T/$1.out" "$T/$1.err" "$SCR/validate-gate3-tables.sh" vg3_main 7 --story-file "$2" --base "$C7BASE" --sha "$C7HEAD" \
      --root "$C7H" --sprint 1 --lead-root "$C7L" ); C7RC=$?
}
c7run c7a "$C7A"; C7RA="$C7RC"; c7run c7b "$C7B"; C7RB="$C7RC"; c7run c7c "$C7C"; C7RCC="$C7RC"
if [ "$C7RA" = 0 ] && grep -qE "^GATE-ARM 7 PASS .* ok refs=1 architecture=1 entries=3 lead=1 produced=2\$" "$T/c7a.out"; then
  ok "C7A story A: a deferred-AC deliverable and one named before a parenthetical naming a deferred AC (produced=2) and a lead-committed record (lead=1) are not missing inputs: exit 0, PASS refs=1"
else bad "C7A story A rc=$C7RA: $(tr '\n' '|' < "$T/c7a.out") $(head -c 200 "$T/c7a.err")"; fi
C7MISS=1; C7WANT=none
for _m in s1/gone.md s1/in.json s1/nondeferred-rec.md s1/stories/y.md s10/z.md; do
  grep -qE "^GATE-ARM 7 FAIL .* missing=([^ ]*,)?$C7P/$_m(,[^ ]*)?\$" "$T/c7b.out" || { C7MISS=0; C7WANT="$_m"; }
done
if [ "$C7RB" = 1 ] && [ "$C7MISS" = 1 ] && ! grep -qE "missing=[^ ]*(produced-rec|lead-rec)" "$T/c7b.out"; then
  ok "C7B story B: a non-deferred-AC path, a base-deleted path, a path that a deferred bullet names only as the prefix of a longer one, one under stories/ and one under s10/ stay missing, while its produced and lead refs do not: exit 1"
else bad "C7B story B rc=$C7RB (not in missing=: $C7WANT): $(tr '\n' '|' < "$T/c7b.out") $(head -c 200 "$T/c7b.err")"; fi
if [ "$C7RCC" = 0 ] && grep -qE "^GATE-ARM 7 PASS .* ok refs=1 architecture=1 entries=3 produced=1\$" "$T/c7c.out"; then
  ok "C7C story C: a deferred_acs block list (AC4 with trailing text, AC9) acquits its deferred-AC deliverable: exit 0, PASS produced=1"
else bad "C7C story C rc=$C7RCC: $(tr '\n' '|' < "$T/c7c.out") $(head -c 200 "$T/c7c.err")"; fi

# --- C4F: check 4's Dev Agent Record reader honours the FINDING GRAMMAR fence rule (BL-1298) ----------------
# One head commit, one stories dir, one run of the REAL check 4. Story f: a ``` fence after `## Dev Agent Record` holding a
# bare `# ` shell comment, then an empty `Completion Notes:` (one empty field: the fenced `#` is not a heading). NEAR MISS,
# story n: an UNFENCED `## Notes` ends the section, so its empty `Completion Notes:` after it is not counted. Exactly 1:
# a fence-blind reader reads 0, one that ignores every heading reads 2.
C4W="$T/c4f"; mkdir -p "$C4W/st"
printf 'x\n' > "$C4W/x.md"; gitw "$C4W" init -q; gitw "$C4W" add -A && gitw "$C4W" commit -qm base; C4BASE="$(gitw "$C4W" rev-parse HEAD)"
printf '# F\n## Dev Agent Record\n\n```sh\n# a shell comment\n```\n\nCompletion Notes:\n' > "$C4W/st/f.md"
printf '# N\n## Dev Agent Record\n\n- Agent Model Used: x\n\n## Notes\n\nCompletion Notes:\n' > "$C4W/st/n.md"
gitw "$C4W" add -A && gitw "$C4W" commit -qm head; C4HEAD="$(gitw "$C4W" rev-parse HEAD)"
( cd "$C4W" && AI_DLC_PROJECT_ROOT="$C4W" ip_pass c4f 0 "$T/c4f.out" "$T/c4f.err" "$SCR/validate-gate3-tables.sh" vg3_main 4 --story-file st/f.md --base "$C4BASE" --sha "$C4HEAD" \
    --root "$C4W" ); C4RC=$?
if [ "$C4RC" = 1 ] && grep -qxF "GATE-ARM 4 FAIL examined=2 st/f.md:1 placeholders=0 empty_dev_record_fields=1" "$T/c4f.out"; then
  ok "C4F check 4: a fenced '# ' line inside the Dev Agent Record is not a heading, so the empty field after the fence counts; an unfenced '## Notes' still ends the section: FAIL empty_dev_record_fields=1, exit 1"
else bad "C4F check 4 rc=$C4RC: $(tr '\n' '|' < "$T/c4f.out") $(head -c 200 "$T/c4f.err")"; fi
# C4O: a ``` fence opened inside the Dev Agent Record and never closed fences every later line, hiding the `### Notes`
# subheading that would count the empty `File List:` before it; check 4 FAILs on the open fence, naming its opener line.
C4OW="$T/c4o"; mkdir -p "$C4OW/st"
printf 'x\n' > "$C4OW/x.md"; gitw "$C4OW" init -q; gitw "$C4OW" add -A && gitw "$C4OW" commit -qm base; C4OB="$(gitw "$C4OW" rev-parse HEAD)"
printf '# F\n## Dev Agent Record\n\n```sh\nFile List:\n### Notes\ndone\n' > "$C4OW/st/o.md"
gitw "$C4OW" add -A && gitw "$C4OW" commit -qm head; C4OH="$(gitw "$C4OW" rev-parse HEAD)"
( cd "$C4OW" && AI_DLC_PROJECT_ROOT="$C4OW" ip_pass c4o 0 "$T/c4o.out" "$T/c4o.err" "$SCR/validate-gate3-tables.sh" vg3_main 4 --story-file st/o.md --base "$C4OB" --sha "$C4OH" \
    --root "$C4OW" ); C4ORC=$?
if [ "$C4ORC" = 1 ] && grep -qxF "GATE-ARM 4 FAIL examined=1 st/o.md:4 a fence opened at line 4 is never closed" "$T/c4o.out"; then
  ok "C4O check 4: a fence opened at line 4 of the Dev Agent Record and never closed FAILs naming st/o.md:4, exit 1"
else bad "C4O check 4 rc=$C4ORC: $(tr '\n' '|' < "$T/c4o.out") $(head -c 200 "$T/c4o.err")"; fi

# --- C7F: check 7 reads no input from a fenced line and no deferred-AC bullet inside a fence (BL-1298) -------
# Its own head and lead repos (story D alone, so C7A-C7C keep their counts), one run of the REAL check 7. Story D names
# needed.md on an unfenced line, then a ``` fence holding a `- **AC4 (` bullet that names needed.md and a line naming
# fenced-only.md. The fenced bullet acquits nothing (needed.md stays missing) and the fenced path is no input
# (fenced-only.md is not missing). NEAR MISS: D's UNFENCED AC4 bullet still acquits produced-rec.md.
C7FH="$T/c7fh"; C7FL="$T/c7fl"; C7D="$C7P/s1/stories/story-1-1-d.md"
mkdir -p "$C7FH/$C7P/s1/stories" "$C7FL/$C7P/s1/stories" "$C7FL/$C7I"
gitw "$C7FH" init -q; gitw "$C7FL" init -q
printf 'x\n' > "$C7FH/$C7P/prd.md"; gitw "$C7FH" add -A && gitw "$C7FH" commit -qm base; C7FB="$(gitw "$C7FH" rev-parse HEAD)"
printf 'x\n' > "$C7FH/$C7P/s1/architecture-s1.md"
printf -- '---\ndeferred_acs: [AC4]\n---\n# D\n- Reads `%s/s1/architecture-s1.md`.\n- Input `%s/s1/needed.md` read.\n- **AC4 (EXISTENTIAL).** Record `%s/s1/produced-rec.md` is written later.\n\n```text\n- **AC4 (EXISTENTIAL).** Example `%s/s1/needed.md` is written later.\n- Example path `%s/s1/fenced-only.md`.\n```\n' "$C7P" "$C7P" "$C7P" "$C7P" "$C7P" > "$C7FH/$C7D"
gitw "$C7FH" add -A && gitw "$C7FH" commit -qm head; C7FHEAD="$(gitw "$C7FH" rev-parse HEAD)"
cp "$C7FH/$C7D" "$C7FL/$C7P/s1/stories/"
printf 'sprint: 1\nstatus: in_progress\nstories:\n  story-1:\n    status: review\n    file: %s\n' "$C7D" > "$C7FL/$C7I/sprint-status.yaml"
gitw "$C7FL" add -A && gitw "$C7FL" commit -qm lead
( cd "$C7FH" && AI_DLC_PROJECT_ROOT="$C7FH" ip_pass c7f 0 "$T/c7f.out" "$T/c7f.err" "$SCR/validate-gate3-tables.sh" vg3_main 7 --story-file "$C7D" --base "$C7FB" --sha "$C7FHEAD" \
    --root "$C7FH" --sprint 1 --lead-root "$C7FL" ); C7FRC=$?
if [ "$C7FRC" = 1 ] && grep -qxF "GATE-ARM 7 FAIL examined=3 $C7D:1 missing=$C7P/s1/needed.md" "$T/c7f.out"; then
  ok "C7F check 7: a fenced AC4 bullet acquits nothing and a fenced path is no input, while an unfenced AC4 bullet still acquits its record: FAIL missing=needed.md alone, exit 1"
else bad "C7F check 7 rc=$C7FRC: $(tr '\n' '|' < "$T/c7f.out") $(head -c 200 "$T/c7f.err")"; fi
# C7O: story O opens a ``` fence at line 4 and never closes it, hiding the path needed.md after it; check 7 FAILs on the
# open fence, naming its opener line, before any arm (C7FH and C7FL again, after C7F, each with a second commit that
# adds story O, so a fence-blind check 7 reads every arm and PASSes).
C7O="$C7P/s1/stories/story-1-2-o.md"
printf -- '# O\n- Reads `%s/s1/architecture-s1.md`.\n\n```text\nexample\n- Input `%s/s1/needed.md` read.\n' "$C7P" "$C7P" > "$C7FH/$C7O"
gitw "$C7FH" add -A && gitw "$C7FH" commit -qm open; C7OH="$(gitw "$C7FH" rev-parse HEAD)"
cp "$C7FH/$C7O" "$C7FL/$C7P/s1/stories/"
printf 'sprint: 1\nstatus: in_progress\nstories:\n  story-1:\n    status: review\n    file: %s\n  story-2:\n    status: review\n    file: %s\n' "$C7D" "$C7O" > "$C7FL/$C7I/sprint-status.yaml"
gitw "$C7FL" add -A && gitw "$C7FL" commit -qm lead-o
( cd "$C7FH" && AI_DLC_PROJECT_ROOT="$C7FH" ip_pass c7o 0 "$T/c7o.out" "$T/c7o.err" "$SCR/validate-gate3-tables.sh" vg3_main 7 --story-file "$C7O" --base "$C7FB" --sha "$C7OH" \
    --root "$C7FH" --sprint 1 --lead-root "$C7FL" ); C7ORC=$?
if [ "$C7ORC" = 1 ] && grep -qxF "GATE-ARM 7 FAIL examined=1 $C7O:4 a fence opened at line 4 is never closed" "$T/c7o.out"; then
  ok "C7O check 7: a fence opened at line 4 and never closed FAILs naming the story at line 4, exit 1"
else bad "C7O check 7 rc=$C7ORC: $(tr '\n' '|' < "$T/c7o.out") $(head -c 200 "$T/c7o.err")"; fi

# --- WC: a partition key carrying `*` and `,` renders a part brief whose --mark words wait-for-deliverable.sh takes ---
# The REAL partition-review-diff.sh splits a toy diff into two parts (--max-parts 2), one keyed by the root level label `*`
# packed with other groups; render-brief.sh renders that part's brief from the manifest key verbatim; the REAL
# wait-for-deliverable.sh --mark runs with exactly the words the brief prints, on a review shard in the manifest's dir.
WCW="$T/wc"; WCR="$WCW/repo"; WCB="$WCW/briefs"
mkdir -p "$WCR/.claude/skills/ai-dlc" "$WCB" && cp "$GRAMMAR" "$WCR/.claude/skills/ai-dlc/" \
  || { echo "FIXTURE BROKEN: WC's repo did not build" >&2; exit 2; }
gitw "$WCR" init -q && gitw "$WCR" add -A && gitw "$WCR" commit -qm base || { echo "FIXTURE BROKEN: WC's base commit failed" >&2; exit 2; }
WCB0="$(gitw "$WCR" rev-parse HEAD)"
mkdir -p "$WCR/app/sub" "$WCR/lib"
for _wc in app/a.py:40 app/b.py:40 app/sub/c.py:5 lib/e.py:10 top.py:3 top2.py:3; do
  awk -v n="${_wc##*:}" 'BEGIN { for (i = 0; i < n; i++) print "x" i }' > "$WCR/${_wc%%:*}"
done
gitw "$WCR" add -A && gitw "$WCR" commit -qm work || { echo "FIXTURE BROKEN: WC's work commit failed" >&2; exit 2; }
WCK="$(gitw "$WCR" rev-parse HEAD)"
WCSD="$WCR/docs/reviews/s1/shards/9-1-code-review-$(printf '%s' "$WCK" | cut -c1-12)"
mkdir -p "$WCSD"
AI_DLC_REVIEW_SHARD_MIN_FILES=2 IP_WR="$WCSD/.manifest" ip_pass prd-map 1 "$WCW/map" "$WCW/map.err" "$SCR/partition-review-diff.sh" prd_main \
  --map "$WCR" "$WCB0" "$WCK" --max-parts 2 --shard-dir "$WCSD" || { echo "FIXTURE BROKEN: WC's --map failed: $(head -c 300 "$WCW/map.err")" >&2; exit 2; }
WCN="$(grep -c . "$WCW/map")" || WCN=0
WCL="$(awk -F'\t' 'index($2, "*") && index($2, ",") { print; exit }' "$WCW/map")"
WCI="${WCL%%	*}"; WCKEY="${WCL#*	}"; WCKEY="${WCKEY%%	*}"
case "$WCKEY" in *"*"*","*|*","*"*"*) : ;; *) echo "FIXTURE BROKEN: WC's map carries no part key with both * and , ($(tr '\t\n' ' |' < "$WCW/map"))" >&2; exit 2 ;; esac
[ "$WCN" = 2 ] && [ -f "$WCSD/.manifest" ] || { echo "FIXTURE BROKEN: WC's map has $WCN parts or no manifest" >&2; exit 2; }
printf 'HERMETIC-CONSUMED core/scripts/render-brief.sh\nHERMETIC-CONSUMED core/scripts/wait-for-deliverable.sh\n'
# wc_rb <tag> [render-brief args]: one in-process pass of the real render-brief.sh; WRC its exit, WF the path it printed. WCCLI=<cell>, set
# by the caller for one call, adds that cell's command-line twin; IP_WR=- beside it compares the brief file the two write.
WCCLI=""
wc_rb() {
  local t="$1" c="$WCCLI"; shift; WCCLI=""
  ip_pass "${c:-$t}" "${c:+1}" "$WCW/$t.out" "$WCW/$t.err" "$SCR/render-brief.sh" rbf_main "$@" --out "$WCB"; WRC=$?
  WF="$(cat "$WCW/$t.out")"
}
# wc_mw <brief>: the --mark line's words before findings=<n>, in WMW_ (one per line) and their count WMN.
wc_mw() {
  local ml
  ml="$(sed -n 's/^When the deliverable is written, run `scripts\/ai-dlc\/wait-for-deliverable.sh --mark \(.*\) findings=<n>`.*/\1/p' "$1" 2> /dev/null)"
  set -f; set -- $ml; set +f
  WMN=$#; WMW_="$*"; WM4="${4:-}"
}
# WCK: the part keyed by `*` and `,` renders, its file name carries neither, its shard line is the key verbatim, its mark word the ordinal.
WCCLI=rbf-brief; IP_WR=- wc_rb wck --role code-reviewer --step code-review --shard "$WCI/$WCN $WCKEY" --deliverable "$WCSD/$WCI.md" --mark-step code-review
WCF1="$WF"; wc_mw "$WCF1"
case "${WCF1##*/}" in *"*"*|*","*) WCNM=bad ;; code-reviewer-code-review-"$WCI-$WCN"-[0-9]*.md) WCNM=ok ;; *) WCNM=bad ;; esac
if [ "$WRC" = 0 ] && [ -f "$WCF1" ] && [ "$WCNM" = ok ] && [ "$(sed -n 's/^shard: //p' "$WCF1")" = "$WCI/$WCN $WCKEY" ] \
   && [ "$WMN" = 4 ] && [ "$WM4" = "$WCI" ]; then
  ok "WCK render-brief: the part keyed '$WCKEY' renders (exit 0) to ${WCF1##*/}, its shard line is '$WCI/$WCN $WCKEY' byte for byte, its --mark shard word is $WCI"
else bad "WCK render-brief rc=$WRC file=${WCF1##*/} name=$WCNM words=$WMN:$WMW_ err=$(head -c 300 "$WCW/wck.err")"; fi
# WCM: wait-for-deliverable.sh --mark with exactly the brief's words gets past its word check and --check-shard to the seal;
# its twin, the words `<i>/<N> <key>` in the shard place, refuses on the word check.
{ printf '# Code Review shard %s\n\nreviewed-sha: %s\nshard-verdict: APPROVED\nadvisor: called\nhandovers: 0\n' "$WCI" "$WCK"
  printf '\n## Summary\nRead.\n\n## Findings\n\n### Critical (must fix before merge)\n\nNone.\n\n### Important (should fix, can be follow-up)\n\nNone.\n\n### Suggestions (optional improvements)\n\nNone.\n'
} > "$WCSD/$WCI.md"
set -f
( cd "$WCR" && AI_DLC_PROJECT_ROOT="$_d" ip_pass wfd-seal 1 "$WCW/wcm.out" "$WCW/wcm.err" "$SCR/wait-for-deliverable.sh" wfd_mark_main --mark $WMW_ findings=0 ); WCMRC=$?
( cd "$WCR" && AI_DLC_PROJECT_ROOT="$_d" ip_pass wfd-words 1 "$WCW/wcm2.out" "$WCW/wcm2.err" "$SCR/wait-for-deliverable.sh" wfd_mark_main \
    --mark "$WCSD/$WCI.md" code-review code-reviewer "$WCI/$WCN" "$WCKEY" findings=0 ); WCM2RC=$?
set +f
if [ "$WCMRC" = 64 ] && grep -q 'SEAL-REFUSED' "$WCW/wcm.err" && ! grep -q -e "is not this file's key" -e 'takes exactly' "$WCW/wcm.err" \
   && [ "$WCM2RC" = 64 ] && grep -q "a review shard's marker takes exactly" "$WCW/wcm2.err"; then
  ok "WCM wait-for-deliverable.sh --mark: the brief's words pass the word check and --check-shard and stop at the content seal; '$WCI/$WCN $WCKEY' in the shard place refuses on the word check"
else bad "WCM wait-for-deliverable.sh rc=$WCMRC: $(head -c 300 "$WCW/wcm.err") | twin rc=$WCM2RC: $(head -c 200 "$WCW/wcm2.err")"; fi
# WCX: the cross seat's value renders, mark word `cross`.
wc_rb wcx --role code-reviewer --step code-review --shard 'cross/4 g1/1 1,2,3,4' --deliverable "$WCSD/cross.md" --mark-step code-review
WCFX="$WF"; wc_mw "$WCFX"
case "${WCFX##*/}" in code-reviewer-code-review-cross-4-[0-9]*.md) WCXN=ok ;; *) WCXN=bad ;; esac
if [ "$WRC" = 0 ] && [ "$WCXN" = ok ] && grep -qxF 'shard: cross/4 g1/1 1,2,3,4' "$WCFX" && [ "$WMN" = 4 ] && [ "$WM4" = cross ]; then
  ok "WCX render-brief: 'cross/4 g1/1 1,2,3,4' renders to ${WCFX##*/} with --mark shard word cross"
else bad "WCX render-brief rc=$WRC file=${WCFX##*/} words=$WMN:$WMW_ err=$(head -c 300 "$WCW/wcx.err")"; fi
# WCC: a second key at the same <i>/<N> writes a second file.
wc_rb wcc --role code-reviewer --step code-review --shard "$WCI/$WCN $WCKEY,x" --deliverable "$WCSD/$WCI.md" --mark-step code-review
if [ "$WRC" = 0 ] && [ -f "$WF" ] && [ -f "$WCF1" ] && [ "$WF" != "$WCF1" ] && grep -qxF "shard: $WCI/$WCN $WCKEY" "$WCF1"; then
  ok "WCC render-brief: '$WCI/$WCN $WCKEY' and '$WCI/$WCN $WCKEY,x' write two files (${WCF1##*/}, ${WF##*/})"
else bad "WCC render-brief rc=$WRC: '${WF##*/}' against '${WCF1##*/}' err=$(head -c 300 "$WCW/wcc.err")"; fi
# WCR: each refusal (exit 2) beside its admitted twin one property apart (exit 0).
WCD="$WCW/docs/notes.md"
wc_twin() { # <arm> <refused shard> <admitted shard> <refused deliverable> <admitted deliverable> <what>
  local r1 r2
  wc_rb "$1-r" --role dev --step dev-story --shard "$2" --deliverable "$4" --mark-step dev-story; r1="$WRC"
  wc_rb "$1-a" --role dev --step dev-story --shard "$3" --deliverable "$5" --mark-step dev-story; r2="$WRC"
  if [ "$r1" = 2 ] && grep -q '^render-brief: ' "$WCW/$1-r.err" && [ ! -s "$WCW/$1-r.out" ] && [ "$r2" = 0 ] && [ -f "$WF" ] && grep -qxF "shard: $3" "$WF"; then
    ok "$1 render-brief: $6: '$2' refuses (exit 2), '$3' renders"
  else bad "$1 render-brief: $6: '$2' rc=$r1 ($(head -c 200 "$WCW/$1-r.err")), '$3' rc=$r2 ($(head -c 200 "$WCW/$1-a.err"))"; fi
}
wc_twin WCR1 '2/4 a  b,c' '2/4 a b,c' "$WCD" "$WCD" 'a run of two blanks in the key'
wc_twin WCR2 '1x/4 a,b' '1/4 a,b' "$WCD" "$WCD" 'an ordinal that is not digits only'
wc_twin WCR3 '1/4 a`b' '1/4 a`b' "$WCD" "$WCSD/1.md" 'a backtick in the key of a non-review deliverable, admitted for a review shard'
# WCR4: a `*` key on a files-axis repair shard (its --mark line names the shard) refuses; a comma-joined key there renders,
# and the same `*` key on a review shard renders.
WCRD="$WCW/docs/shards/doc-repair-p1/1.md"
wc_rb wcr4-r --role remediator --step code-review --shard '1/2 a*b.py' --deliverable "$WCRD" --mark-step code-review; WCR4R="$WRC"
wc_rb wcr4-c --role remediator --step code-review --shard '1/2 a.py,b.py' --deliverable "$WCRD" --mark-step code-review; WCR4C="$WRC"; WCR4CF="$WF"
wc_rb wcr4-v --role remediator --step code-review --shard '1/2 a*b.py' --deliverable "$WCSD/1.md" --mark-step code-review; WCR4V="$WRC"
if [ "$WCR4R" = 2 ] && grep -q 'shell metacharacter' "$WCW/wcr4-r.err" && [ ! -s "$WCW/wcr4-r.out" ] \
   && [ "$WCR4C" = 0 ] && grep -qxF 'shard: 1/2 a.py,b.py' "$WCR4CF" && grep -qF ' remediator 1/2 a.py,b.py findings=' "$WCR4CF" \
   && [ "$WCR4V" = 0 ] && grep -qxF 'shard: 1/2 a*b.py' "$WF"; then
  ok "WCR4 render-brief: '1/2 a*b.py' on a repair shard refuses (exit 2) naming the metacharacter rule; '1/2 a.py,b.py' there and '1/2 a*b.py' on a review shard render"
else bad "WCR4 render-brief: * on repair rc=$WCR4R ($(head -c 200 "$WCW/wcr4-r.err")), comma rc=$WCR4C ($(head -c 200 "$WCW/wcr4-c.err")), * on review rc=$WCR4V ($(head -c 200 "$WCW/wcr4-v.err"))"; fi
# WCF: --field cannot write the shard line: a shard key and a line break refuse, a near-miss key renders.
WCCLI=rbf-refuse; wc_rb wcf1 --role dev --step dev-story --deliverable "$WCD" --mark-step dev-story --field shard=x; WCF1RC="$WRC"
wc_rb wcf2 --role dev --step dev-story --deliverable "$WCD" --mark-step dev-story --field "$(printf 'note=a\nshard: 1/2 b')"; WCF2RC="$WRC"
wc_rb wcf3 --role dev --step dev-story --deliverable "$WCD" --mark-step dev-story --field shards=x; WCF3RC="$WRC"
if [ "$WCF1RC" = 2 ] && [ "$WCF2RC" = 2 ] && [ ! -s "$WCW/wcf1.out" ] && [ ! -s "$WCW/wcf2.out" ] && [ "$WCF3RC" = 0 ] && grep -qxF 'shards: x' "$WF" \
   && ! grep -q '^shard:' "$WF"; then
  ok "WCF render-brief: --field shard=x and a --field carrying a line break refuse (exit 2); --field shards=x renders its own line and no shard line"
else bad "WCF render-brief: shard=x rc=$WCF1RC, line break rc=$WCF2RC, shards=x rc=$WCF3RC ($(head -c 200 "$WCW/wcf1.err"))"; fi
# WCF4: a colon in a --field key refuses; the same key without the colon renders.
wc_rb wcf4 --role dev --step dev-story --deliverable "$WCD" --mark-step dev-story --field 'shard: 1/2 x=y'; WCF4RC="$WRC"
wc_rb wcf5 --role dev --step dev-story --deliverable "$WCD" --mark-step dev-story --field 'shard 1/2 x=y'; WCF5RC="$WRC"
if [ "$WCF4RC" = 2 ] && grep -q 'carries a colon' "$WCW/wcf4.err" && [ ! -s "$WCW/wcf4.out" ] && [ "$WCF5RC" = 0 ] && grep -qxF 'shard 1/2 x: y' "$WF" \
   && ! grep -q '^shard:' "$WF"; then
  ok "WCF4 render-brief: --field 'shard: 1/2 x=y' refuses (exit 2); --field 'shard 1/2 x=y' renders its own line and no shard line"
else bad "WCF4 render-brief: colon key rc=$WCF4RC ($(head -c 200 "$WCW/wcf4.err")), plain key rc=$WCF5RC ($(head -c 200 "$WCW/wcf5.err"))"; fi
# WCO: an old-class shard on a non-review deliverable keeps its file name and its bytes.
wc_rb wco --role dev --step dev-story --shard '4/4 server-tests-fixtures' --deliverable docs/x.md --mark-step dev-story
printf '# Brief: dev, dev-story, shard 4/4 server-tests-fixtures\n\nDeliverable: docs/x.md\nshard: 4/4 server-tests-fixtures\n\nWhen the deliverable is written, run `scripts/ai-dlc/wait-for-deliverable.sh --mark docs/x.md dev-story dev 4/4 server-tests-fixtures findings=<n>` with <n> the number of findings in it (0 when none).\n' > "$WCW/wco.want"
if [ "$WRC" = 0 ] && [ "$WF" = "$WCB/dev-dev-story-4-4-server-tests-fixtures.md" ] && cmp -s "$WF" "$WCW/wco.want"; then
  ok "WCO render-brief: '4/4 server-tests-fixtures' keeps the name dev-dev-story-4-4-server-tests-fixtures.md and the brief's bytes"
else bad "WCO render-brief rc=$WRC file=${WF##*/}: $(diff "$WCW/wco.want" "$WF" 2>&1 | head -c 300)"; fi
# WCP: a path-shaped key, a value ending in `/`, and a plain key ending `-`, render to a checksum name, never a copy of the path.
wc_rb wcp1 --role dev --step dev-story --shard '2/4 test-results/s326/1-6-x.txt' --deliverable docs/x.md --mark-step dev-story; WCP1RC="$WRC"; WCP1F="${WF##*/}"
wc_rb wcp2 --role dev --step dev-story --shard '2/4 scripts/' --deliverable docs/x.md --mark-step dev-story; WCP2RC="$WRC"; WCP2F="${WF##*/}"
wc_rb wcp3 --role dev --step dev-story --shard 'scripts/' --deliverable docs/x.md --mark-step dev-story; WCP3RC="$WRC"; WCP3F="${WF##*/}"
wc_rb wcp4 --role dev --step dev-story --shard '2/4 foo-' --deliverable docs/x.md --mark-step dev-story; WCP4RC="$WRC"; WCP4F="${WF##*/}"
WCPN=""
for _wcp in "$WCP1F" "$WCP2F" "$WCP4F"; do case "$_wcp" in dev-dev-story-2-4-[0-9]*.md) case "${_wcp#dev-dev-story-2-4-}" in *[!0-9]*.md|.md) ;; *) WCPN="${WCPN}a" ;; esac ;; esac; done
case "$WCP3F" in dev-dev-story-[0-9]*.md) case "${WCP3F#dev-dev-story-}" in *[!0-9]*.md|.md) ;; *) WCPN="${WCPN}b" ;; esac ;; esac
if [ "$WCP1RC$WCP2RC$WCP3RC$WCP4RC" = 0000 ] && [ "$WCPN" = aaab ] && [ "$WCP1F" != "$WCP2F" ] && [ "$WCP4F" != "$WCP1F" ] \
   && [ "$WCP4F" != "$WCP2F" ] && grep -qxF 'shard: 2/4 test-results/s326/1-6-x.txt' "$WCB/$WCP1F" \
   && grep -qxF 'shard: scripts/' "$WCB/$WCP3F" && grep -qxF 'shard: 2/4 foo-' "$WCB/$WCP4F"; then
  ok "WCP render-brief: '2/4 test-results/s326/1-6-x.txt' renders to $WCP1F, '2/4 scripts/' to $WCP2F, '2/4 foo-' to $WCP4F, 'scripts/' to $WCP3F"
else bad "WCP render-brief rc=$WCP1RC/$WCP2RC/$WCP3RC/$WCP4RC names='$WCP1F' '$WCP2F' '$WCP3F' '$WCP4F' err=$(head -c 300 "$WCW/wcp1.err")"; fi

# --- WK: THE PART KEY (BL-1302) -- one grammar from the partitioner through render-brief.sh to the dispatch guard ---
# The REAL partition-review-diff.sh splits a diff holding a root file literally named `*` and one named `a,b.py`; every
# diff file is in exactly one part (WKP). Each map line's brief, rendered by the REAL render-brief.sh from the whole
# groups column, is ALLOWED by the REAL guard in process against a gate-1 plan whose map lines are the partitioner's
# stdout byte for byte (the plan's other lines are hand-written; gate-transition.sh writes the same shape); the brief
# naming one key of a packed part is DENIED (WKG). A groups column with a run of two blanks answers SERIAL naming the
# file and writes no manifest; its twin with one blank partitions (WKS).
WKW="$T/wk"; WKR="$WKW/repo"; WKG="$WKW/proj"
mkdir -p "$WKR/.claude/skills/ai-dlc" && cp "$GRAMMAR" "$WKR/.claude/skills/ai-dlc/" \
  || { echo "FIXTURE BROKEN: WK's repo did not build" >&2; exit 2; }
gitw "$WKR" init -q && gitw "$WKR" add -A && gitw "$WKR" commit -qm base || { echo "FIXTURE BROKEN: WK's base commit failed" >&2; exit 2; }
WKB0="$(gitw "$WKR" rev-parse HEAD)"
mkdir -p "$WKR/lib"
for _wk in '*:40' 'a,b.py:40' 'top.py:3' 'lib/e.py:10' 'lib/*:2'; do
  awk -v n="${_wk##*:}" 'BEGIN { for (i = 0; i < n; i++) print "x" i }' > "$WKR/${_wk%:*}"
done
printf '%s\n' '*' 'a,b.py' 'lib/*' 'lib/e.py' 'top.py' > "$WKW/files.want"
gitw "$WKR" add -A && gitw "$WKR" commit -qm work || { echo "FIXTURE BROKEN: WK's work commit failed" >&2; exit 2; }
WKK="$(gitw "$WKR" rev-parse HEAD)"
WKSD="$WKR/docs/reviews/s1/shards/9-2-code-review-$(printf '%s' "$WKK" | cut -c1-12)"
AI_DLC_REVIEW_SHARD_MIN_FILES=2 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WKR" "$WKB0" "$WKK" --max-parts 2 --shard-dir "$WKSD" \
  > "$WKW/map" 2> "$WKW/map.err" < /dev/null || { echo "FIXTURE BROKEN: WK's --map failed: $(head -c 300 "$WKW/map.err")" >&2; exit 2; }
WKN="$(grep -c . "$WKW/map")" || WKN=0
awk -F'\t' '{ for (i = 3; i <= NF; i++) print $i }' "$WKW/map" | LC_ALL=C sort > "$WKW/files.got"
awk -F'\t' '{ for (i = 3; i <= NF; i++) if ($i == "*" || $i == "a,b.py") c++ } END { exit (c == 2 ? 0 : 1) }' "$WKW/map" \
  || { echo "FIXTURE BROKEN: WK's map carries no file named * or a,b.py ($(tr '\t\n' ' |' < "$WKW/map"))" >&2; exit 2; }
if [ "$WKN" = 2 ] && cmp -s "$WKW/files.want" "$WKW/files.got"; then
  ok "WKP partition-review-diff.sh: the diff's files *, a,b.py, lib/*, lib/e.py and top.py are each in exactly one of the $WKN parts ($(cut -f1,2 "$WKW/map" | tr '\t\n' ' |'))"
else bad "WKP partition-review-diff.sh: $WKN parts, files $(tr '\n' ' ' < "$WKW/files.got") (want $(tr '\n' ' ' < "$WKW/files.want"))"; fi
# The guard's project: this tree's implementation.md (the sentinel), a snapshot at implementation.md, and a gate-1 plan.
WKPD="_bmad-output/implementation-artifacts/s1/gate-transition"; WKPL="$WKPD/9-2-g1-p1.plan"
mkdir -p "$WKG/.claude/team-roles" "$WKG/.claude/skills/ai-dlc/steps" "$WKG/$WKPD" \
  && printf 'version: 0.70.0\ncommit: fixture\n' > "$WKG/.claude/.ai-dlc-version" && printf '{}\n' > "$WKG/.claude/settings.json" \
  && cp "$STEPF" "$WKG/.claude/skills/ai-dlc/steps/implementation.md" \
  && printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: steps/implementation.md\n- sprint_id: 1\n\n## Recent Activity\n- none\n' > "$WKG/_bmad-output/pipeline-snapshot.md" \
  && { printf 'story: 9-2\ngate: 1\npass: 1\nsha: %s\nworktree: %s\nmanifest: %s\nroute: full\n' "$WKK" "$WKR" "$WKSD/.manifest"; cat "$WKW/map"; } > "$WKG/$WKPL" \
  || { echo "FIXTURE BROKEN: WK's guard project did not build" >&2; exit 2; }
[ "$(grep -E '^[0-9]+	' "$WKG/$WKPL")" = "$(cat "$WKW/map")" ] || { echo "FIXTURE BROKEN: WK's plan map lines are not the partitioner's stdout" >&2; exit 2; }
wk_guard() { # wk_guard <tag> <brief file> : the guard in process over the brief as a code-reviewer dispatch; WKD its decision
  { printf 'Your operating contract is `.claude/team-roles/code-reviewer.md`. Read it first.\n'; cat "$2"; printf 'Do the work.\n'; } > "$WKW/$1.prompt"
  jq -nc --rawfile p "$WKW/$1.prompt" --arg n "gt-wk-$1" '{tool_name:"Agent",tool_input:{name:$n,prompt:$p}}' > "$WKW/$1.json"
  local _f="$GH" _h="$GH" # gdg_fresh keeps only these names among the unexported ones
  ( export CLAUDE_PROJECT_DIR="$WKG"; gdg_fresh; fx_inproc "$_h"; . "$_f" || exit 126; dg_main ) < "$WKW/$1.json" > "$WKW/$1.gout" 2> "$WKW/$1.gerr"
  WKRC=$?
  WKD="$(jq -r '.hookSpecificOutput.permissionDecision // "allow"' < "$WKW/$1.gout" 2> /dev/null)"; [ -s "$WKW/$1.gout" ] || WKD=allow
  [ "$WKRC" = 0 ] || WKD="rc$WKRC"
  WKY="$(jq -r '.hookSpecificOutput.permissionDecisionReason // empty' < "$WKW/$1.gout" 2> /dev/null)"
}
WKOK=0; WKAL=""
while IFS= read -r _wl; do
  _wi="${_wl%%	*}"; _wk="${_wl#*	}"; _wk="${_wk%%	*}"
  wc_rb "wk$_wi" --role code-reviewer --step code-review --shard "$_wi/$WKN $_wk" --deliverable "$WKSD/$_wi.md" --mark-step code-review --plan "$WKPL"
  [ "$WRC" = 0 ] && [ -f "$WF" ] && grep -qxF "shard: $_wi/$WKN $_wk" "$WF" || continue
  wk_guard "wk$_wi" "$WF"; WKAL="$WKAL $_wi:$WKD"
  [ "$WKD" = allow ] && WKOK=$((WKOK + 1))
done < "$WKW/map"
# The deny twin: the brief of the part holding the file a,b.py naming `a,b.py`, one key of its packed groups column.
# Its ordinal and groups column are read from the map, never assumed.
WKXL="$(awk -F'\t' '{ for (i = 3; i <= NF; i++) if ($i == "a,b.py") { print $1 "\t" $2; exit } }' "$WKW/map")"
WKXI="${WKXL%%	*}"; WKP2="${WKXL#*	}"
[ -n "$WKXI" ] && [ "$WKXI" != "$WKXL" ] || { echo "FIXTURE BROKEN: WK's map names no part holding a,b.py" >&2; exit 2; }
wc_rb wkx --role code-reviewer --step code-review --shard "$WKXI/$WKN a,b.py" --deliverable "$WKSD/$WKXI.md" --mark-step code-review --plan "$WKPL"
WKXF="$WF"; wk_guard wkx "$WKXF"
if [ "$WKOK" = "$WKN" ] && [ "$WKP2" != a,b.py ] && [ "$WKD" = deny ] && [ "$WKRC" = 0 ] \
   && case "$WKY" in *"no line of its plan"*"Send the line \`shard: $WKXI/$WKN $WKP2\`"*) true ;; *) false ;; esac; then
  ok "WKG dispatch guard: each part's rendered brief is allowed ($WKAL), and part $WKXI's brief naming one key 'a,b.py' of '$WKP2' is denied naming 'shard: $WKXI/$WKN $WKP2'"
else bad "WKG dispatch guard: allowed $WKOK of $WKN ($WKAL); the one-key brief read $WKD rc=$WKRC: $(printf '%s' "$WKY" | cut -c1-300)"; fi
# WKS: a run of two blanks in a directory name, then its one-blank twin, each from the base.
wk_tree() { # wk_tree <dir> : a commit off the base adding <dir>/x.py and lib/e.py; prints its sha
  gitw "$WKR" checkout -q --detach "$WKB0" && mkdir -p "$WKR/$1" "$WKR/lib" \
    && awk 'BEGIN { for (i = 0; i < 20; i++) print "x" i }' > "$WKR/$1/x.py" && cp "$WKR/$1/x.py" "$WKR/lib/e.py" \
    && gitw "$WKR" add -A && gitw "$WKR" commit -qm "tree $1" && gitw "$WKR" rev-parse HEAD
}
WKS2="$(wk_tree 'my  dir')" && WKS1="$(wk_tree 'my dir')" || { echo "FIXTURE BROKEN: WK's blank trees did not commit" >&2; exit 2; }
AI_DLC_REVIEW_SHARD_MIN_FILES=2 ip_pass prd-serial 1 "$WKW/s2.out" "$WKW/s2.err" "$SCR/partition-review-diff.sh" prd_main \
  --map "$WKR" "$WKB0" "$WKS2" --max-parts 2 --shard-dir "$WKW/sd2"; WKS2RC=$?
AI_DLC_REVIEW_SHARD_MIN_FILES=2 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WKR" "$WKB0" "$WKS1" --max-parts 2 \
  > "$WKW/s1.out" 2> "$WKW/s1.err" < /dev/null; WKS1RC=$?
if [ "$WKS2RC" = 3 ] && [ "$(grep -c . "$WKW/s2.out")" = 1 ] && grep -q "^SERIAL: .*a run of two blanks, from the file 'my  dir/x.py'" "$WKW/s2.out" \
   && [ ! -e "$WKW/sd2" ] && [ "$WKS1RC" = 0 ] && awk -F'\t' '$2 == "my dir/" && $3 == "my dir/x.py" && NF == 3 { f = 1 } END { exit !f }' "$WKW/s1.out"; then
  ok "WKS partition-review-diff.sh: a groups column 'my  dir/' answers one SERIAL line naming the file my  dir/x.py, exit 3, no shard dir; 'my dir/' partitions (exit 0)"
else bad "WKS partition-review-diff.sh: two blanks rc=$WKS2RC ($(head -c 300 "$WKW/s2.out")), one blank rc=$WKS1RC ($(tr '\t\n' ' |' < "$WKW/s1.out" | head -c 200))"; fi

# --- SIC: the implementation-close suite summary (sprint-integration-check.sh --suite) ---------------------
# One committed tree with one story file; the REAL script runs three times: a clean suite (PASS), a suite printing
# 1000 long failing lines (FAIL, 40 of them in the summary; the volume far exceeds a pipe buffer, so a reader that
# stops at 40 lines leaves its writer blocked), and a summary path that is a directory (the one refusal). A fourth,
# in process only, is a suite exiting 1 whose failures match no failing-line pattern: one `unmatched:` line names the
# exit and the kept log, which the cell then removes (sic-pass, exit 0, and sic-fail, exit 1 with `not ok` lines, are
# its two near-misses).
SICW="$T/sic"; mkdir -p "$SICW/repo" "$SICW/isdir"
printf '# s\n## Dev Agent Record\n' > "$SICW/repo/s.md"
mkdir -p "$SICW/repo/scripts" && printf '#!/usr/bin/env bash\n' > "$SICW/repo/scripts/ci-local.sh"
gitw "$SICW/repo" init -q && gitw "$SICW/repo" add -A && gitw "$SICW/repo" commit -qm one
printf 'HERMETIC-CONSUMED core/scripts/sprint-integration-check.sh\n'
sicrun() { # <cell> <suite> <summary>: one start of the real script, output in $T/<cell>.out, exit in SICRC
  ( cd "$SICW/repo" && ip_pass "$1" 1 "$T/$1.out" "$T/$1.err" "$SCR/sprint-integration-check.sh" sic_main --story-file s.md --suite "$2" \
      --suite-summary "$3" ); SICRC=$?
}
sicrun sic-pass 'printf "ok 1 a\nok 2 b\n"' "$SICW/pass/summary"; SICRP="$SICRC"
sicrun sic-fail 'awk "BEGIN { s = sprintf(\"%1000s\", \"\"); gsub(/ /, \"x\", s); for (i = 1; i <= 1000; i++) print \"not ok \" i \" \" s; exit 1 }"' "$SICW/fail/summary"; SICRF="$SICRC"
sicrun sic-dir 'printf "ok 1 a\n"' "$SICW/isdir"; SICRD="$SICRC"
( cd "$SICW/repo" && ip_pass sic-unm 0 "$T/sic-unm.out" "$T/sic-unm.err" "$SCR/sprint-integration-check.sh" sic_main --story-file s.md \
    --suite 'printf "E   assert 1 == 2\n=== 1 failed in 0.1s ===\n"; exit 1' --suite-summary "$SICW/unm/summary" ); SICRU=$?
SICS="$SICW/pass/summary"
if [ "$SICRP" = 0 ] && grep -qxF "SUITE-SUMMARY $SICS" "$T/sic-pass.out" && grep -qE '^RESULT PASS .* suites=1$' "$T/sic-pass.out" \
   && [ "$(cat "$SICS" 2>/dev/null)" = "$(printf 'suite_exit: 0\npass_lines: 2\nfail_lines: 0')" ]; then
  ok "SIC clean suite: RESULT PASS exit 0, the summary written with suite_exit 0, pass_lines 2, fail_lines 0 and no failing line"
else bad "SIC clean suite rc=$SICRP: $(tr '\n' '|' < "$T/sic-pass.out") $(head -c 200 "$T/sic-pass.err") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
SICS="$SICW/fail/summary"
SICN="$(grep -c '^failing: not ok ' "$SICS" 2>/dev/null)" || SICN=0
SICL="$(awk 'length($0) > m { m = length($0) } END { print m + 0 }' "$SICS" 2>/dev/null)" || SICL=0
if [ "$SICRF" = 1 ] && grep -qxF 'SUITE-FAIL 1' "$T/sic-fail.out" && grep -qE '^RESULT FAIL 1 .* suites=1$' "$T/sic-fail.out" \
   && grep -qxF 'fail_lines: 1000' "$SICS" && grep -qx 'failing: not ok 40 x*' "$SICS" && [ "$SICN" = 40 ] && [ "$SICL" = 209 ] \
   && [ "$(grep -c '^unmatched: ' "$SICS")" = 0 ] && [ "$(wc -l < "$SICS" | tr -d ' ')" = 43 ]; then
  ok "SIC 1000 failing lines: SUITE-FAIL 1, RESULT FAIL exit 1, fail_lines 1000, the first 40 failing lines cut to 200 columns, no unmatched: line"
else bad "SIC 1000 failing lines rc=$SICRF failing=$SICN longest=$SICL: $(tr '\n' '|' < "$T/sic-fail.out" | cut -c1-300) $(head -c 200 "$T/sic-fail.err")"; fi
if [ "$SICRD" = 2 ] && ! grep -q '^RESULT ' "$T/sic-dir.out"; then
  ok "SIC unwritable summary: a directory as --suite-summary refuses, exit 2 and no RESULT line"
else bad "SIC unwritable summary rc=$SICRD: $(tr '\n' '|' < "$T/sic-dir.out") $(head -c 200 "$T/sic-dir.err")"; fi
SICS="$SICW/unm/summary"; SICUL="$(sed -n 's/^unmatched: the suite exited 1 but no line matched the failing-line pattern .*; read the full suite log at //p' "$SICS" 2>/dev/null)"
if [ "$SICRU" = 1 ] && grep -qxF 'SUITE-FAIL 1' "$T/sic-unm.out" && grep -qE '^RESULT FAIL 1 .* suites=1$' "$T/sic-unm.out" \
   && [ "$(sed -n '1,3p' "$SICS")" = "$(printf 'suite_exit: 1\npass_lines: 0\nfail_lines: 0')" ] && [ "$(wc -l < "$SICS" | tr -d ' ')" = 4 ] \
   && case "$SICUL" in /?*/suite.log) true ;; *) false ;; esac && grep -qxF '=== 1 failed in 0.1s ===' "$SICUL"; then
  ok "SIC unmatched failures: a suite exiting 1 with no failing-line match: SUITE-FAIL 1, RESULT FAIL, one unmatched: line naming exit 1 and the kept log holding the suite's output"
else bad "SIC unmatched failures rc=$SICRU log=${SICUL:-none}: $(tr '\n' '|' < "$T/sic-unm.out") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
case "$SICUL" in /?*/suite.log) rm -f -- "$SICUL"; rmdir -- "${SICUL%/suite.log}" 2>/dev/null ;; esac

# --- SICR: the suite is the registry runner, read in its own vocabularies (in process, one run per state) -----------
# --registry scripts/ci-local.sh (committed in the SIC tree) with --base HEAD, so no new test file is examined.
#   sic-nr   the suite names no registry and exits 1 printing a ci-local `RAN, FLAGGED y` line and its summary `✗ y`
#            row: SUITE-NOT-REGISTRY and SUITE-FAIL, fail_lines 1 (one failed check counts once), no unmatched: line.
#   sic-py   names the registry, exits 0 printing only pytest's `6703 passed in 12.3s`: PASS, pass_lines 1.
#   sic-rc   names the registry, exits 0 printing ci-local's ANSI `RAN, CLEAN x` and its summary rows
#            (`RAN, CLEAN:   1`, `RAN, FLAGGED: 0`): PASS, pass_lines 1, fail_lines 0.
#   sic-vac  names the registry, exits 0 printing nothing: SUITE-VACUOUS, a vacuous: line naming the kept log.
#   sic-fl   names the registry, exits 1 printing ANSI `RAN, FLAGGED x`, its summary row and its `✗ x` row: fail_lines 1.
#   sic-zp   names the registry, exits 0 printing only pytest's `0 passed in 0.1s`: SUITE-VACUOUS, pass_lines 0.
sicreg() { # <cell> <suite>: summary in $SICW/<cell>/summary, exit in SICRC
  ( cd "$SICW/repo" && ip_pass "$1" 0 "$T/$1.out" "$T/$1.err" "$SCR/sprint-integration-check.sh" sic_main --story-file s.md --base HEAD \
      --registry scripts/ci-local.sh --suite "$2" --suite-summary "$SICW/$1/summary" ); SICRC=$?
}
sicreg sic-nr 'printf "  \033[0;31mRAN, FLAGGED\033[0m y (1s)\n    \033[0;31m✗\033[0m y\n"; exit 1'; SICRN="$SICRC"
sicreg sic-py ': scripts/ci-local.sh; printf "6703 passed in 12.3s\n"'; SICRY="$SICRC"
sicreg sic-rc ': scripts/ci-local.sh; printf "  \033[0;32mRAN, CLEAN\033[0m x (1s)\n\n  \033[0;32mRAN, CLEAN\033[0m:   1\n  \033[0;31mRAN, FLAGGED\033[0m: 0\n"'; SICRR="$SICRC"
sicreg sic-vac ': scripts/ci-local.sh'; SICRV="$SICRC"
sicreg sic-fl ': scripts/ci-local.sh; printf "  \033[0;31mRAN, FLAGGED\033[0m x (1s)\n  \033[0;31mRAN, FLAGGED\033[0m: 1\n    \033[0;31m✗\033[0m x\n"; exit 1'; SICRL="$SICRC"
sicreg sic-zp ': scripts/ci-local.sh; printf "0 passed in 0.1s\n"'; SICRZ="$SICRC"
SICS="$SICW/sic-nr/summary"
if [ "$SICRN" = 1 ] && grep -qxF 'SUITE-NOT-REGISTRY scripts/ci-local.sh' "$T/sic-nr.out" && grep -qxF 'SUITE-FAIL 1' "$T/sic-nr.out" \
   && grep -qE '^RESULT FAIL 2 .* suites=1$' "$T/sic-nr.out" \
   && [ "$(cat "$SICS" 2>/dev/null)" = "$(printf 'suite_exit: 1\npass_lines: 0\nfail_lines: 1\nfailing:   RAN, FLAGGED y (1s)')" ]; then
  ok "SICR suite not the registry: SUITE-NOT-REGISTRY scripts/ci-local.sh beside SUITE-FAIL 1, RESULT FAIL 2; the failed check is fail_lines 1, its ✗ row not counted again, no unmatched: line"
else bad "SICR suite not the registry rc=$SICRN: $(tr '\n' '|' < "$T/sic-nr.out") $(head -c 200 "$T/sic-nr.err") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
SICS="$SICW/sic-py/summary"
if [ "$SICRY" = 0 ] && grep -qE '^RESULT PASS .* suites=1$' "$T/sic-py.out" && ! grep -q '^SUITE-NOT-REGISTRY' "$T/sic-py.out" \
   && [ "$(cat "$SICS" 2>/dev/null)" = "$(printf 'suite_exit: 0\npass_lines: 1\nfail_lines: 0')" ]; then
  ok "SICR pytest summary: a suite naming the registry and printing only '6703 passed in 12.3s' is RESULT PASS, pass_lines 1, no SUITE-NOT-REGISTRY"
else bad "SICR pytest summary rc=$SICRY: $(tr '\n' '|' < "$T/sic-py.out") $(head -c 200 "$T/sic-py.err") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
SICS="$SICW/sic-rc/summary"
if [ "$SICRR" = 0 ] && grep -qE '^RESULT PASS .* suites=1$' "$T/sic-rc.out" \
   && [ "$(cat "$SICS" 2>/dev/null)" = "$(printf 'suite_exit: 0\npass_lines: 1\nfail_lines: 0')" ]; then
  ok "SICR ci-local RAN, CLEAN: ANSI-coloured per-check line is pass_lines 1; the RAN, CLEAN: and RAN, FLAGGED: 0 summary rows count as neither; RESULT PASS"
else bad "SICR ci-local RAN, CLEAN rc=$SICRR: $(tr '\n' '|' < "$T/sic-rc.out") $(head -c 200 "$T/sic-rc.err") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
SICS="$SICW/sic-vac/summary"; SICVL="$(sed -n 's/^vacuous: the suite exited 0 but no line matched the pass-line pattern .*; read the full suite log at //p' "$SICS" 2>/dev/null)"
if [ "$SICRV" = 1 ] && grep -qxF 'SUITE-VACUOUS' "$T/sic-vac.out" && grep -qE '^RESULT FAIL 1 .* suites=1$' "$T/sic-vac.out" \
   && [ "$(sed -n '1,3p' "$SICS")" = "$(printf 'suite_exit: 0\npass_lines: 0\nfail_lines: 0')" ] && [ "$(wc -l < "$SICS" | tr -d ' ')" = 4 ] \
   && case "$SICVL" in /?*/suite.log) [ -f "$SICVL" ] ;; *) false ;; esac; then
  ok "SICR vacuous suite: exit 0 with no pass line is SUITE-VACUOUS, RESULT FAIL 1, one vacuous: line naming the kept log"
else bad "SICR vacuous suite rc=$SICRV log=${SICVL:-none}: $(tr '\n' '|' < "$T/sic-vac.out") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
case "$SICVL" in /?*/suite.log) rm -f -- "$SICVL"; rmdir -- "${SICVL%/suite.log}" 2>/dev/null ;; esac
SICS="$SICW/sic-fl/summary"
if [ "$SICRL" = 1 ] && grep -qxF 'SUITE-FAIL 1' "$T/sic-fl.out" && grep -qE '^RESULT FAIL 1 .* suites=1$' "$T/sic-fl.out" \
   && [ "$(cat "$SICS" 2>/dev/null)" = "$(printf 'suite_exit: 1\npass_lines: 0\nfail_lines: 1\nfailing:   RAN, FLAGGED x (1s)')" ]; then
  ok "SICR ci-local RAN, FLAGGED: the ANSI-stripped per-check line is fail_lines 1 and the summary's failing line; the RAN, FLAGGED: 1 row and the ✗ x row are not; no unmatched: line"
else bad "SICR ci-local RAN, FLAGGED rc=$SICRL: $(tr '\n' '|' < "$T/sic-fl.out") $(head -c 200 "$T/sic-fl.err") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
SICS="$SICW/sic-zp/summary"; SICZL="$(sed -n 's/^vacuous: the suite exited 0 but no line matched the pass-line pattern .*; read the full suite log at //p' "$SICS" 2>/dev/null)"
if [ "$SICRZ" = 1 ] && grep -qxF 'SUITE-VACUOUS' "$T/sic-zp.out" && grep -qE '^RESULT FAIL 1 .* suites=1$' "$T/sic-zp.out" \
   && [ "$(sed -n '1,3p' "$SICS")" = "$(printf 'suite_exit: 0\npass_lines: 0\nfail_lines: 0')" ] && case "$SICZL" in /?*/suite.log) true ;; *) false ;; esac; then
  ok "SICR zero passed: an exit-0 suite printing only '0 passed in 0.1s' is SUITE-VACUOUS, pass_lines 0"
else bad "SICR zero passed rc=$SICRZ: $(tr '\n' '|' < "$T/sic-zp.out") summary: $(tr '\n' '|' < "$SICS" 2>/dev/null)"; fi
case "$SICZL" in /?*/suite.log) rm -f -- "$SICZL"; rmdir -- "${SICZL%/suite.log}" 2>/dev/null ;; esac

# --- C5: check 5's --story filter over a frozen tree (BL-1186) ---------------------------------------------
# Two stories in both canonical copies; neither key spells its file's index (story-1-9 is story-1-2-b.md, the gated
# one, entered FIRST; story-1-7 is story-1-1-a.md, the sibling, entered second). The REAL sprint-status.sh runs as
# row 5 runs it: from another directory, --root the tree, --story the gated story file.
#   C5F  the gated story's entries stale (draft vs review): exit 1, a STATUS MISMATCH naming story-1-9. control: C5P.
#   C5P  every entry agrees: exit 0, PASS over exactly 2 comparisons (a run ignoring --story compares 4).
#   C5S  the gated story clean, the sibling stale: check-stories and derive-stories --check exit 0 over the gated
#        story alone (an unfiltered run FAILs on story-1-7; a key-matching filter compares nothing, exit 4).
#   C5I  the same tree by gate index `1.2`: it resolves through story-1-2-b.md to story-1-9, exit 0.
#   C5A  the gated story's file present, its entry in neither view and in --lead-root's: both modes exit 5,
#        SKIPPED reason=story-absent. control: C5N (the entry absent from --lead-root too: exit 4 / 3, no SKIP).
C5W="$T/c5"
c5_tree() { # <dir> <gated entry status> <sibling entry status>: both views and both story files, all `review` on disk
  mkdir -p "$1/$C7P/s1/stories" "$1/$C7I" || return 1
  printf -- '---\nstatus: review\n---\n# A\n' > "$1/$C7P/s1/stories/story-1-1-a.md"
  printf -- '---\nstatus: review\n---\n# B\n' > "$1/$C7P/s1/stories/story-1-2-b.md"
  for _v in "$C7I" "$C7P"; do
    printf 'sprint: 1\nstatus: in_progress\nstories:\n  story-1-9:\n    status: %s\n    file: %s/s1/stories/story-1-2-b.md\n  story-1-7:\n    status: %s\n    file: %s/s1/stories/story-1-1-a.md\n' \
      "$2" "$C7P" "$3" "$C7P" > "$1/$_v/sprint-status.yaml" || return 1
  done
}
c5_tree "$C5W/f" draft review && c5_tree "$C5W/p" review review && c5_tree "$C5W/s" review draft \
  || { echo "FIXTURE BROKEN: check-5 trees" >&2; exit 2; }
printf 'HERMETIC-CONSUMED core/scripts/sprint-status.sh\n'
c5run() { # <cell> <tree> <--story value> <mode words...>: one start of the real sprint-status.sh, output in $T/<cell>.out; sets C5RC
  local c="$1" r="$2" s="$3"; shift 3
  local k=0; case "$c" in c5f|c5p) k=1 ;; esac # a refusing and a passing check are also command-line cells; the output file is stdout then stderr
  ( unset AI_DLC_PROJECT_ROOT; cd "$T" && ip_pass "$c" "$k" "$T/$c.out" "$T/$c.err" "$SCR/sprint-status.sh" ss_main "$@" --root "$r" --sprint 1 \
      --story "$s" ); C5RC=$?
  cat "$T/$c.err" >> "$T/$c.out"
}
C5G="$C7P/s1/stories/story-1-2-b.md"
c5run c5f "$C5W/f" "$C5G" check-stories; C5RF="$C5RC"
c5run c5p "$C5W/p" "$C5G" check-stories; C5RP="$C5RC"
c5run c5s "$C5W/s" "$C5G" check-stories; C5RS="$C5RC"
c5run c5d "$C5W/s" "$C5G" derive-stories --check; C5RD="$C5RC"
c5run c5i "$C5W/s" 1.2 check-stories; C5RI="$C5RC"
if [ "$C5RF" = 1 ] && grep -qF 'FINDING [implementation/story-1-9] STATUS MISMATCH' "$T/c5f.out" && ! grep -q 'story-1-7' "$T/c5f.out"; then
  ok "C5F the gated story's entries stale: exit 1, a STATUS MISMATCH names story-1-9 and nothing names the sibling"
else bad "C5F rc=$C5RF: $(tr '\n' '|' < "$T/c5f.out" | cut -c1-600)"; fi
if [ "$C5RP" = 0 ] && grep -qF 'check-stories PASS — 2 comparison(s) over 2 entries, 0 finding(s)' "$T/c5p.out"; then
  ok "C5P every entry agrees: exit 0, PASS over the gated story's 2 comparisons"
else bad "C5P rc=$C5RP: $(tr '\n' '|' < "$T/c5p.out" | cut -c1-600)"; fi
if [ "$C5RS" = 0 ] && grep -qF 'check-stories PASS — 2 comparison(s) over 2 entries, 0 finding(s)' "$T/c5s.out" \
  && [ "$C5RD" = 0 ] && grep -qF 'derive-stories --check PASS — 0 drifted key(s) over 1 story, 1 entry declared' "$T/c5d.out"; then
  ok "C5S the gated story clean, its sibling stale: check-stories and derive-stories --check exit 0 over the gated story alone"
else bad "C5S check-stories rc=$C5RS derive rc=$C5RD: $(tr '\n' '|' < "$T/c5s.out" | cut -c1-400) $(tr '\n' '|' < "$T/c5d.out" | cut -c1-400)"; fi
if [ "$C5RI" = 0 ] && grep -qF -- '--story 1.2 only (story-1-9)' "$T/c5i.out" && grep -qF 'check-stories PASS — 2 comparison(s) over 2 entries, 0 finding(s)' "$T/c5i.out"; then
  ok "C5I the gate index 1.2 resolves through its story file to story-1-9, a key that does not spell it: exit 0 over 2 comparisons"
else bad "C5I rc=$C5RI: $(tr '\n' '|' < "$T/c5i.out" | cut -c1-600)"; fi
# C5A: the gated story's file is on disk but neither view carries its entry (a story added mid-sprint, its entry on
# the lead checkout only): check-stories and derive-stories --check SKIP, exit 5, `SKIPPED reason=story-absent`.
c5_tree "$C5W/a" review review && for _v in "$C7I" "$C7P"; do
  printf 'sprint: 1\nstatus: in_progress\nstories:\n  story-1-7:\n    status: review\n    file: %s/s1/stories/story-1-1-a.md\n' "$C7P" > "$C5W/a/$_v/sprint-status.yaml"
done || { echo "FIXTURE BROKEN: check-5 absent-entry tree" >&2; exit 2; }
c5run c5a "$C5W/a" "$C5G" check-stories --lead-root "$C5W/p"; C5RA="$C5RC"
c5run c5ad "$C5W/a" "$C5G" derive-stories --check --lead-root "$C5W/p"; C5RAD="$C5RC"
if [ "$C5RA" = 5 ] && grep -qF 'check-stories SKIPPED reason=story-absent (exit 5)' "$T/c5a.out" \
  && [ "$C5RAD" = 5 ] && grep -qF 'derive-stories --check SKIPPED reason=story-absent (exit 5)' "$T/c5ad.out"; then
  ok "C5A the gated story's entry absent from the tree and present in --lead-root's: check-stories and derive-stories --check exit 5, SKIPPED reason=story-absent"
else bad "C5A check-stories rc=$C5RA derive rc=$C5RAD: $(tr '\n' '|' < "$T/c5a.out" | cut -c1-400) $(tr '\n' '|' < "$T/c5ad.out" | cut -c1-400)"; fi
# C5N, C5A's near-miss: the entry absent from the lead root too (--lead-root the same tree): no SKIP, the empty filter's 4 / 3.
c5run c5n "$C5W/a" "$C5G" check-stories --lead-root "$C5W/a"; C5RN="$C5RC"
c5run c5nd "$C5W/a" "$C5G" derive-stories --check --lead-root "$C5W/a"; C5RND="$C5RC"
if [ "$C5RN" = 4 ] && grep -qF 'absent from both, which is no SKIP' "$T/c5n.out" && ! grep -q 'SKIPPED' "$T/c5n.out" \
  && [ "$C5RND" = 3 ] && grep -qF 'absent from both, which is no SKIP' "$T/c5nd.out"; then
  ok "C5N the gated story's entry absent from both trees: check-stories exit 4 and derive-stories --check exit 3, no SKIP"
else bad "C5N check-stories rc=$C5RN derive rc=$C5RND: $(tr '\n' '|' < "$T/c5n.out" | cut -c1-400) $(tr '\n' '|' < "$T/c5nd.out" | cut -c1-400)"; fi


# --- PERSIST-START and FREEZE-CHECK (BL-1186 3c): the lead's merge commits both gates' review records in the frozen worktree, then starts gate 3 ---
# One world (N7). merge-review-shards.sh runs IN PROCESS (inproc_run of mrs_main, a start of no bash) from one of two trees:
# N7SC, whose gate-transition.sh is the real one (eight check siblings stubbed, as G3), for the cells whose outcome is a real
# start: STA, REF, POP and ORDER; and N7G3, the same scripts with ONLY gate-transition.sh replaced by a recorder, for every
# other cell. gate-checkpoint.sh (busy, ledger-dir) and the lock are real in both. Each in-process pass logs an #inproc
# parent marker (n7_mark), so the gate-transition.sh the pass starts is covered by the nested rows of cells.decl.
#   KEY   the merge without --transcript-dir: MERGED: and the E3 next: line alone, no commit, no start. twin: PST.
#   PST   the re-run with --transcript-dir (UNCHANGED:): PERSISTED:, HEAD^ the judged sha, the commit's paths exactly the untracked
#         records, a *.draft left out. twin: a re-run makes no second commit and no second start.
#   STA   the real gate 3 starts and its g3 plan's sha: is the PERSISTED sha. twin: KEY's call leaves no plan.
#   DEF   QA absent: PERSIST-DEFERRED, no commit, no start. twin: QA written, persists and starts.
#   DRT   an unrelated untracked file: PERSIST-REFUSED naming it, nothing staged, no start. twin: removed, persists.
#   ROOT  the review only under the root: PERSIST-REFUSED. twin: in the worktree.
#   HOOK  a pre-commit hook exiting 1: PERSIST-REFUSED: commit failed, index restored. twin: hook removed.
#   SER   --check-serial with --transcript-dir commits an uncommitted serial review. twin: without it commits nothing.
#   IDX   plans under 31.4 and 31-4: starts as 31-4.
#   BSY   OPEN, LEFT alone, the lock held by a live pid: GATE3-QUEUED each. twin: all clear, started.
#   LCK   the lock owned by a dead pid: taken over, started, lock gone. twin: BSY's live-owner lock.
#   REF   a real gate 3 whose check refuses: GATE3-REFUSED with its stderr. twin: BSY's clear start.
#   ORDER close with OPEN still at the closing nonce: GATE3-QUEUED, no plan. POP: the checkpoint closed first, the close starts the story.
#   POPR  the close pop over a story with unpersisted records and a stray file: PERSIST-REFUSED, no start. twin: stray removed, persists and starts.
#   FRZ   --freeze-check. twins: records-only commit, HEAD = pinned.
# The wrapped subject: merge-review-shards.sh carries its `mrs_main() {` line and its column-0 source guard, or neither (a copy that predates the
# in-process wrap SKIPs this block); exactly one half is FIXTURE BROKEN. The first in-process load of this block is below.
n7_halves() { # n7_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
_n7h="$(n7_halves "$SCR/merge-review-shards.sh" mrs_main)" || exit 2
case "$_n7h" in
  11) : ;;
  00) echo "SKIP: gate-transition: $SCR/merge-review-shards.sh predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) echo "FIXTURE BROKEN: $SCR/merge-review-shards.sh carries one half of the in-process wrap (mrs_main line, column-0 source guard: $_n7h)" >&2; exit 2 ;;
esac
HECAP_CELL=hecap-n7 new_world "$T/n7"; _nw=$?
[ "$_nw" = 0 ] || { echo "FIXTURE BROKEN: N7's world did not build" >&2; exit 2; }
N7SC="$T/real/stub/core/scripts"
N7G3="$T/n7g3/core/scripts"
for _c in code-reviewer.md qa.md; do
  for _p in "$_d/core/team-roles/$_c" "$_d/.claude/team-roles/$_c"; do [ -f "$_p" ] && { cp "$_p" "$L/.claude/team-roles/$_c" && break; }; done
  [ -f "$L/.claude/team-roles/$_c" ] || { echo "FIXTURE BROKEN: N7's role file $_c is in neither layout under $_d" >&2; exit 2; }
done
N7REC="$WD/n7.rec"; : > "$N7REC"; N7WT="$WT"; N7PD="$P"; export N7REC N7WT N7PD
mkdir -p "$N7G3" && cp -R "$N7SC/." "$N7G3/" \
  && printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> "$N7REC"\nprintf "%%s\\n" "$@" > "$N7REC.argv"\nprintf "story: %%s\\ngate: 3\\npass: 1\\nsha: %%s\\n" "$1" "$(git -C "$N7WT" rev-parse HEAD)" > "$N7PD/$1-g3-p1.plan"\necho "recorder: gate 3 for $1"\n' > "$N7G3/gate-transition.sh" \
  || { echo "FIXTURE BROKEN: N7's recorder tree" >&2; exit 2; }
cmp -s "$N7SC/gate-transition.sh" "$N7G3/gate-transition.sh" && { echo "FIXTURE BROKEN: N7's recorder is the real gate-transition.sh" >&2; exit 2; }
cmp -s "$N7SC/merge-review-shards.sh" "$N7G3/merge-review-shards.sh" && cmp -s "$N7SC/gate-checkpoint.sh" "$N7G3/gate-checkpoint.sh" \
  || { echo "FIXTURE BROKEN: N7's trees differ beyond gate-transition.sh" >&2; exit 2; }
N7MG="$N7G3/merge-review-shards.sh"
N7CK="$L/_bmad-output/.gate-checkpoint"
N7RV="$WT/docs/reviews/s1"
N7MID="$(gitw "$L" rev-parse "$WK^")" || { echo "FIXTURE BROKEN: N7's mid commit" >&2; exit 2; }
sp_run "$SCR/gate-checkpoint.sh" gck_main --nonce implementation-20260101T000000Z close > /dev/null 2>&1
sp_run "$SCR/gate-checkpoint.sh" gck_main --root "$L" busy > "$WD/n7-busy.out" 2> /dev/null; N7BRC=$?
sp_check
[ "$N7BRC" = 0 ] && [ ! -s "$WD/n7-busy.out" ] && [ -z "$(gitw "$WT" status --porcelain)" ] \
  || { echo "FIXTURE BROKEN: N7's world is not idle (a marker or a change in the worktree)" >&2; exit 2; }
# n7_run <tag> <merge copy> <args>: one in-process pass of mrs_main from the lead root, its output in $WD/n7-<tag>.out, its exit N7RC.
N7DPN=0
n7_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$N7DPN" "${FXCOUNT_PARENT:-}" "$N7SUBJ" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$N7DPN"
}
n7_run() {
  local t="$1" m="$2"; shift 2
  N7DPN=$((N7DPN + 1)); N7SUBJ="$m"
  ( cd "$L" && n7_mark && AI_DLC_PROJECT_ROOT="$L" GIT_AUTHOR_NAME=fx GIT_AUTHOR_EMAIL=fx@example.invalid GIT_COMMITTER_NAME=fx GIT_COMMITTER_EMAIL=fx@example.invalid \
      inproc_run "$m" mrs_main "$@" ) > "$WD/n7-$t.out" 2>&1 < /dev/null
  N7RC=$?
}
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
n7_head() { gitw "$WT" rev-parse HEAD; }
n7_nrec() { wc -l < "$N7REC" | tr -d ' '; }
n7_reset() { # idle again: no marker, no lock, nothing untracked under docs, the index clean
  rm -f "$N7CK/OPEN" "$N7CK/LEFT"; rm -f "$N7CK/gate3-start.lock" 2> /dev/null
  gitw "$WT" reset -q; gitw "$WT" clean -fdq -- docs
  [ -z "$(gitw "$WT" status --porcelain)" ]
}
n7_has() { grep -qxF -- "$2" "$WD/n7-$1.out"; }
N7NX() { printf 'next: scripts/ai-dlc/gate-transition.sh %s 3 -C %s --base %s --sprint 1 --story-file %s --transcript-dir <transcript dir>' "$1" "$WT" "$B" "$STORY"; }
n7_srv() { # <name> <file>: a serial code review at WK
  printf '# Code Review: %s\n\nreviewed-sha: %s\nadvisor: called\nhandovers: 0\n\n## Verdict\n\nAPPROVED\n\n## Summary\nRead.\n\n## Findings\n\n### Critical (must fix before merge)\n\nNone.\n\n### Important (should fix, can be follow-up)\n\nNone.\n\n### Suggestions (optional improvements)\n\nNone.\n' "$1" "$WK" > "$2"
}
n7_story() { # <idx> <qa 1|0> [gate-1 form] [review dir]: both gates' plans at WK, a serial review (N7SR) and, with qa 1, the QA file
  local i="$1" f="${3:-$1}" d="${4:-$N7RV}"
  mkdir -p "$P" "$N7RV" "$d" && ng_plan "$P" "$f" 1 1 "$WK" && ng_plan "$P" "$i" 2 1 "$WK" && n7_srv "$f" "$d/$f-code-review.md" || return 1
  N7SR="$d/$f-code-review.md"
  [ "$2" = 0 ] || qa_one "$N7RV/$i-qa-validation.md" "$WK" PASS
}
n7_ser() { # <tag> <merge copy> [args]: --check-serial over N7SR
  local t="$1" m="$2"; shift 2
  n7_run "$t" "$m" --check-serial "$N7SR" --gate code-review "$@"
}
n7_commit() { gitw "$WT" add docs && gitw "$WT" commit -qm "records" ; }
ip_pass hecap-n7m 0 "$WD/n7cap" "$WD/n7cap.err" "$SCR/validate-handoff-evidence.sh" he_main -C "$WT" --list-captures "$STORY" "$N7MID" \
  || { echo "FIXTURE BROKEN: N7's capture list" >&2; exit 2; }

# DEF 42-1: QA absent. twin: the QA file written, the same call persists and starts.
n7_story 42-1 0 || { echo "FIXTURE BROKEN: N7's story 42-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser def "$N7MG" --transcript-dir "$WD/td"; DEFRC=$N7RC
[ "$DEFRC" = 0 ] && n7_has def "PERSIST-DEFERRED: 42-1 waiting for qa" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-def.out" \
  && ok "DEF the review written and QA absent: PERSIST-DEFERRED: 42-1 waiting for qa, exit 0, no commit, no start" \
  || bad "DEF rc=$DEFRC: $(tr '\n' '|' < "$WD/n7-def.out" | cut -c1-400)"
qa_one "$N7RV/42-1-qa-validation.md" "$WK" PASS; n7_ser def2 "$N7MG" --transcript-dir "$WD/td"
n7_has def2 "GATE3-STARTED: 42-1" && grep -q '^PERSISTED: 42-1 ' "$WD/n7-def2.out" && [ "$(n7_head)" != "$H0" ] && [ "$(n7_nrec)" = "$((R0 + 1))" ] && grep -q '^42-1 3 ' <<< "$(tail -1 "$N7REC")" \
  && ok "DEF twin: with the QA file written the same call persists both records and starts gate 3" \
  || bad "DEF twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-def2.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 42-1" >&2; exit 2; }

# DRT 43-1: an unrelated untracked file in the frozen worktree. twin: the file removed, the same call persists.
n7_story 43-1 1 || { echo "FIXTURE BROKEN: N7's story 43-1 did not seed" >&2; exit 2; }
printf 'x\n' > "$WT/stray.txt"; H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser drt "$N7MG" --transcript-dir "$WD/td"; DRTRC=$N7RC
[ "$DRTRC" = 0 ] && grep -q '^PERSIST-REFUSED: .*stray\.txt' "$WD/n7-drt.out" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-drt.out" \
  && n7_has drt "$(N7NX 43-1)" && [ -z "$(gitw "$WT" diff --cached --name-only)" ] \
  && ok "DRT an unrelated untracked file: PERSIST-REFUSED naming stray.txt, exit 0, no commit, nothing staged, no start, the next: line printed" \
  || bad "DRT rc=$DRTRC: $(tr '\n' '|' < "$WD/n7-drt.out" | cut -c1-400)"
rm -f "$WT/stray.txt"; n7_ser drt2 "$N7MG" --transcript-dir "$WD/td"
n7_has drt2 "GATE3-STARTED: 43-1" && grep -q '^PERSISTED: 43-1 ' "$WD/n7-drt2.out" \
  && ok "DRT twin: with the stray file gone the same call persists and starts" \
  || bad "DRT twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-drt2.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 43-1" >&2; exit 2; }

# ROOT 44-1: the review only under the lead root. twin: the same review in the frozen worktree.
mkdir -p "$L/docs/reviews/s1" || exit 2
n7_story 44-1 1 44-1 "$L/docs/reviews/s1" || { echo "FIXTURE BROKEN: N7's story 44-1 did not seed" >&2; exit 2; }
N7RT="$N7SR"; H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser root "$N7MG" --transcript-dir "$WD/td"; ROOTRC=$N7RC
[ "$ROOTRC" = 0 ] && grep -qF "PERSIST-REFUSED: $N7RT is not in the frozen worktree $WT" "$WD/n7-root.out" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-root.out" \
  && ok "ROOT the review only under the lead root: PERSIST-REFUSED naming it as not in the frozen worktree, exit 0, no commit, no start" \
  || bad "ROOT rc=$ROOTRC: $(tr '\n' '|' < "$WD/n7-root.out" | cut -c1-400)"
cp "$N7RT" "$N7RV/44-1-code-review.md" && rm -f "$N7RT"; N7SR="$N7RV/44-1-code-review.md"; n7_ser root2 "$N7MG" --transcript-dir "$WD/td"
n7_has root2 "GATE3-STARTED: 44-1" && grep -q '^PERSISTED: 44-1 ' "$WD/n7-root2.out" \
  && ok "ROOT twin: the same review written under the frozen worktree persists and starts" \
  || bad "ROOT twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-root2.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 44-1" >&2; exit 2; }

# HOOK 45-1: a pre-commit hook exiting 1. twin: the hook removed, the same call persists.
n7_story 45-1 1 || { echo "FIXTURE BROKEN: N7's story 45-1 did not seed" >&2; exit 2; }
N7HK="$(gitw "$WT" rev-parse --path-format=absolute --git-common-dir)/hooks/pre-commit" || exit 2
mkdir -p "${N7HK%/*}" && printf '#!/bin/sh\necho "fixture hook: refused" >&2\nexit 1\n' > "$N7HK" && chmod +x "$N7HK" || { echo "FIXTURE BROKEN: N7's pre-commit hook" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser hook "$N7MG" --transcript-dir "$WD/td"; HOOKRC=$N7RC
[ "$HOOKRC" = 0 ] && grep -q '^PERSIST-REFUSED: commit failed: ' "$WD/n7-hook.out" && [ "$(n7_head)" = "$H0" ] && [ -z "$(gitw "$WT" diff --cached --name-only)" ] && [ "$(n7_nrec)" = "$R0" ] \
  && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-hook.out" && n7_has hook "$(N7NX 45-1)" \
  && ok "HOOK a pre-commit hook exiting 1: PERSIST-REFUSED: commit failed, exit 0, HEAD unchanged, the index restored, the next: line printed, no start" \
  || bad "HOOK rc=$HOOKRC: $(tr '\n' '|' < "$WD/n7-hook.out" | cut -c1-400)"
rm -f "$N7HK"; n7_ser hook2 "$N7MG" --transcript-dir "$WD/td"
n7_has hook2 "GATE3-STARTED: 45-1" && grep -q '^PERSISTED: 45-1 ' "$WD/n7-hook2.out" \
  && ok "HOOK twin: with the hook removed the same call persists and starts" \
  || bad "HOOK twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-hook2.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 45-1" >&2; exit 2; }

# SER 46-1: --check-serial over an uncommitted serial review (a serial QA check needs a recorded canonical run). twin: without --transcript-dir.
n7_story 46-1 1 || { echo "FIXTURE BROKEN: N7's story 46-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser ser0 "$N7MG"; SER0RC=$N7RC
[ "$SER0RC" = 0 ] && [ "$(wc -l < "$WD/n7-ser0.out" | tr -d ' ')" = 2 ] && grep -q "^SERIAL-OK: $N7SR verdict=APPROVED\$" "$WD/n7-ser0.out" && n7_has ser0 "$(N7NX 46-1)" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] \
  && ok "SER twin: --check-serial without --transcript-dir prints SERIAL-OK: and the next: line alone: no commit, no start" \
  || bad "SER twin rc=$SER0RC: $(tr '\n' '|' < "$WD/n7-ser0.out" | cut -c1-400)"
n7_ser ser "$N7MG" --transcript-dir "$WD/td"; SERRC=$N7RC; H1="$(n7_head)"
gitw "$WT" show --name-only --format= HEAD | LC_ALL=C sort > "$WD/n7-ser.paths"
[ "$SERRC" = 0 ] && grep -q '^SERIAL-OK: ' "$WD/n7-ser.out" && [ "$H1" != "$H0" ] && [ "$(gitw "$WT" rev-parse HEAD^)" = "$H0" ] && grep -qx "docs/reviews/s1/46-1-code-review.md" "$WD/n7-ser.paths" && grep -qx "docs/reviews/s1/46-1-qa-validation.md" "$WD/n7-ser.paths" \
  && n7_has ser "GATE3-STARTED: 46-1" && grep -q "^PERSISTED: 46-1 sha=$H1 parent=$H0 " "$WD/n7-ser.out" && [ "$(n7_nrec)" = "$((R0 + 1))" ] \
  && ok "SER --check-serial with --transcript-dir over an uncommitted serial review: SERIAL-OK:, the review and the QA file committed on the judged sha, gate 3 started" \
  || bad "SER rc=$SERRC: $(tr '\n' '|' < "$WD/n7-ser.out" | cut -c1-500)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 46-1" >&2; exit 2; }

# IDX 31.4: gate-1 plan and review under the dot form, gate-2 plan and QA file under the hyphen form.
n7_story 31-4 1 31.4 || { echo "FIXTURE BROKEN: N7's story 31-4 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser idx "$N7MG" --transcript-dir "$WD/td"; IDXRC=$N7RC
[ "$IDXRC" = 0 ] && grep -q "^PERSISTED: 31-4 sha=$(n7_head) parent=$H0 " "$WD/n7-idx.out" && n7_has idx "GATE3-STARTED: 31-4" && [ "$(n7_nrec)" = "$((R0 + 1))" ] && grep -q '^31-4 3 ' <<< "$(tail -1 "$N7REC")" \
  && grep -qx 'docs/reviews/s1/31.4-code-review.md' <<< "$(gitw "$WT" show --name-only --format= HEAD)" \
  && ok "IDX gate-1 plan and review under 31.4, gate-2 plan and QA under 31-4: persisted and started as story 31-4" \
  || bad "IDX rc=$IDXRC: $(tr '\n' '|' < "$WD/n7-idx.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 31-4" >&2; exit 2; }

# BSY 47-1: records already committed, so the call evaluates the start alone. OPEN, LEFT alone and the lock each queue it; twin: all clear starts it.
n7_story 47-1 1 && n7_commit || { echo "FIXTURE BROKEN: N7's story 47-1 did not seed" >&2; exit 2; }
NB1=implementation-20260102T000000Z; NB2=story-20260103T000000Z
sp_run "$SCR/gate-checkpoint.sh" gck_main --root "$L" --nonce "$NB1" open > /dev/null 2>&1; NB1RC=$?
[ "$NB1RC" = 0 ] || { echo "FIXTURE BROKEN: N7's OPEN marker" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser bsyo "$N7MG" --transcript-dir "$WD/td"; BSYORC=$N7RC
[ "$BSYORC" = 0 ] && n7_has bsyo "GATE3-QUEUED: 47-1 (gate $NB1 in flight, OPEN)" && n7_has bsyo "$(N7NX 47-1)" && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: ' "$WD/n7-bsyo.out" && [ "$(n7_head)" = "$H0" ] \
  && ok "BSY OPEN set: GATE3-QUEUED: 47-1 naming the nonce and OPEN, the next: line printed, no start, nothing to commit" \
  || bad "BSY OPEN rc=$BSYORC: $(tr '\n' '|' < "$WD/n7-bsyo.out" | cut -c1-400)"
rm -f "$N7CK/OPEN"; printf '%s\t%s\t%s\n' "$NB2" dev-story create-story > "$N7CK/LEFT"
n7_ser bsyl "$N7MG" --transcript-dir "$WD/td"; BSYLRC=$N7RC
[ "$BSYLRC" = 0 ] && n7_has bsyl "GATE3-QUEUED: 47-1 (gate $NB2 in flight, LEFT)" && n7_has bsyl "$(N7NX 47-1)" && [ "$(n7_nrec)" = "$R0" ] \
  && ok "BSY LEFT alone: GATE3-QUEUED: 47-1 naming the left gate's nonce and LEFT, no start" \
  || bad "BSY LEFT rc=$BSYLRC: $(tr '\n' '|' < "$WD/n7-bsyl.out" | cut -c1-400)"
rm -f "$N7CK/LEFT"; printf '%s\n' "$$" > "$N7CK/gate3-start.lock" || { echo "FIXTURE BROKEN: N7's lock file" >&2; exit 2; }
n7_ser bsyk "$N7MG" --transcript-dir "$WD/td"; BSYKRC=$N7RC
[ "$BSYKRC" = 0 ] && n7_has bsyk "GATE3-QUEUED: 47-1 (start in progress, lock $N7CK/gate3-start.lock pid $$)" && n7_has bsyk "$(N7NX 47-1)" && [ "$(n7_nrec)" = "$R0" ] && [ ! -e "$P/47-1-g3-p1.plan" ] && [ "$(cat "$N7CK/gate3-start.lock")" = "$$" ] \
  && ok "BSY lock held by a live pid (LCK's twin): GATE3-QUEUED: 47-1 naming the lock path and that pid, no start, no g3 plan, the held lock left alone" \
  || bad "BSY lock rc=$BSYKRC: $(tr '\n' '|' < "$WD/n7-bsyk.out" | cut -c1-400)"
rm -f "$N7CK/gate3-start.lock"; n7_ser bsyc "$N7MG" --transcript-dir "$WD/td"; BSYCRC=$N7RC
[ "$BSYCRC" = 0 ] && n7_has bsyc "GATE3-STARTED: 47-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] && [ ! -e "$N7CK/gate3-start.lock" ] && ! grep -q '^PERSISTED: ' "$WD/n7-bsyc.out" \
  && ok "BSY twin: no marker and no lock, the same call starts gate 3 (GATE3-STARTED: 47-1, no commit) and releases its lock" \
  || bad "BSY twin rc=$BSYCRC: $(tr '\n' '|' < "$WD/n7-bsyc.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 47-1" >&2; exit 2; }

# LCK 48-1: a start lock owned by a dead pid (a background `exit 0`, reaped by wait) is taken over: the call starts gate 3 and releases the lock. twin: BSY's lock held by a live pid.
n7_story 48-1 1 && n7_commit || { echo "FIXTURE BROKEN: N7's story 48-1 did not seed" >&2; exit 2; }
bash -c 'exit 0' & LCKDEAD=$!; wait "$LCKDEAD"
[ "$LCKDEAD" != "$$" ] && ! kill -0 "$LCKDEAD" 2> /dev/null && printf '%s\n' "$LCKDEAD" > "$N7CK/gate3-start.lock" || { echo "FIXTURE BROKEN: N7's dead-pid lock" >&2; exit 2; }
R0="$(n7_nrec)"; n7_ser lck "$N7MG" --transcript-dir "$WD/td"; LCKRC=$N7RC
[ "$LCKRC" = 0 ] && n7_has lck "GATE3-STARTED: 48-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] && [ ! -e "$N7CK/gate3-start.lock" ] && ! grep -q 'start in progress' "$WD/n7-lck.out" \
  && ok "LCK lock owned by dead pid $LCKDEAD: taken over, GATE3-STARTED: 48-1, the lock gone afterwards" \
  || bad "LCK rc=$LCKRC: $(tr '\n' '|' < "$WD/n7-lck.out" | cut -c1-400)"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 48-1" >&2; exit 2; }

# REF 52-1: the real gate 3 whose own check refuses (the H2 arm). twin: BSY's clear start.
n7_story 52-1 1 && n7_commit || { echo "FIXTURE BROKEN: N7's story 52-1 did not seed" >&2; exit 2; }
GT_FX_REFUSE=validate-h2-attestation.sh n7_ser ref "$N7SC/merge-review-shards.sh" --transcript-dir "$WD/td"; REFRC=$N7RC
[ "$REFRC" = 0 ] && n7_has ref "GATE3-REFUSED: 52-1 rc=1" && grep -q 'REFUSED check-H2' "$WD/n7-ref.out" && [ ! -e "$P/52-1-g3-p1.plan" ] && ! grep -q '^GATE3-STARTED' "$WD/n7-ref.out" \
  && ok "REF a real gate 3 that refuses: GATE3-REFUSED: 52-1 rc=1 with gate-transition.sh's REFUSED check-H2 text, exit 0, no gate-3 plan" \
  || bad "REF rc=$REFRC: $(tr '\n' '|' < "$WD/n7-ref.out" | cut -c1-400)"
rm -f "$P/52-1-g1-p1.plan" "$P/52-1-g2-p1.plan"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 52-1" >&2; exit 2; }

# KEY, PST, STA: story 41-1 over a real shard set, both records present, a *.draft beside them; PST and STA on the REAL gate 3.
n7_story 41-1 1 && N7SD="$N7RV/shards/41-1-code-review-$(printf '%s' "$N7MID" | cut -c1-12)" && N7OUT="$N7RV/41-1-code-review.md" \
  && AI_DLC_REVIEW_SHARD_MIN_FILES=2 sp_run "$SCR/partition-review-diff.sh" prd_main --map "$WT" "$B" "$N7MID" --exclude-captures "$WD/n7cap" --shard-dir "$N7SD" > "$WD/n7map.tsv" 2> /dev/null \
  && [ -s "$WD/n7map.tsv" ] || { echo "FIXTURE BROKEN: N7's story 41-1 shard map" >&2; exit 2; }
rm -f "$N7SR"
for k in $(cut -f1 "$WD/n7map.tsv") cross; do
  { printf '# Code Review shard %s\n\nreviewed-sha: %s\nshard-verdict: APPROVED\nadvisor: called\n' "$k" "$N7MID"
    [ "$k" = cross ] || printf 'handovers: 0\n'
    printf '\n## Summary\nRead.\n\n## Findings\n\n### Critical (must fix before merge)\n\nNone.\n\n### Important (should fix, can be follow-up)\n\nNone.\n\n### Suggestions (optional improvements)\n\nNone.\n'
  } > "$N7SD/$k.md" || { echo "FIXTURE BROKEN: N7's shard $k" >&2; exit 2; }
done
printf 'scratch\n' > "$N7OUT.draft"
H0="$(n7_head)"
n7_run key "$N7MG" "$N7SD" --gate code-review --out "$N7OUT"
KEYRC=$N7RC
[ "$KEYRC" = 0 ] && [ "$(wc -l < "$WD/n7-key.out" | tr -d ' ')" = 2 ] && [ "$(sed -n 1p "$WD/n7-key.out" | cut -c1-"$(printf '%s' "MERGED: $N7OUT verdict=APPROVED " | wc -c | tr -d ' ')")" = "MERGED: $N7OUT verdict=APPROVED " ] \
  && [ "$(sed -n 2p "$WD/n7-key.out")" = "$(N7NX 41-1)" ] && [ "$(n7_head)" = "$H0" ] && [ ! -e "$P/41-1-g3-p1.plan" ] \
  && ok "KEY the merge without --transcript-dir prints the MERGED: line and the E3 next: line alone: exit 0, no commit, no gate-3 plan" \
  || bad "KEY rc=$KEYRC: $(tr '\n' '|' < "$WD/n7-key.out" | cut -c1-500)"
gitw "$WT" status --porcelain -uall -- docs/reviews/s1 | sed 's/^?? //' | grep -v '\.draft$' | LC_ALL=C sort > "$WD/n7-want.paths"
n7_run pst "$N7SC/merge-review-shards.sh" "$N7SD" --gate code-review --out "$N7OUT" --transcript-dir "$WD/td"
PSTRC=$N7RC; H1="$(n7_head)"
gitw "$WT" show --name-only --format= HEAD | LC_ALL=C sort > "$WD/n7-got.paths"
PSTL="$(grep '^PERSISTED: ' "$WD/n7-pst.out")"
[ "$PSTRC" = 0 ] && [ "$H1" != "$H0" ] && [ "$(gitw "$WT" rev-parse HEAD^)" = "$H0" ] && [ -s "$WD/n7-want.paths" ] && cmp -s "$WD/n7-want.paths" "$WD/n7-got.paths" \
  && grep -qx "docs/reviews/s1/41-1-code-review.md" "$WD/n7-got.paths" && grep -qx "docs/reviews/s1/41-1-qa-validation.md" "$WD/n7-got.paths" && ! grep -q '\.draft$' "$WD/n7-got.paths" \
  && [ "$PSTL" = "PERSISTED: 41-1 sha=$H1 parent=$H0 paths=$(wc -l < "$WD/n7-got.paths" | tr -d ' ')" ] && grep -q '^UNCHANGED: ' "$WD/n7-pst.out" \
  && [ "$(gitw "$WT" status --porcelain -uall | tr -d '\n')" = "?? docs/reviews/s1/41-1-code-review.md.draft" ] \
  && ok "PST the re-run with --transcript-dir commits both records and the shard set on the judged sha: HEAD^ is the sha both gates judged, the commit's paths are exactly the untracked records, and the *.draft stays untracked" \
  || bad "PST rc=$PSTRC H0=$H0 H1=$H1: $(tr '\n' '|' < "$WD/n7-pst.out" | cut -c1-500); want [$(tr '\n' ' ' < "$WD/n7-want.paths")] got [$(tr '\n' ' ' < "$WD/n7-got.paths")]"
G3P1="$P/41-1-g3-p1.plan"
[ "$PSTRC" = 0 ] && n7_has pst "GATE3-STARTED: 41-1" && [ "$(sed -n 's/^sha: //p' "$G3P1" 2> /dev/null)" = "$H1" ] && [ "$H1" != "$WK" ] \
  && ok "STA the real gate 3 starts on that commit: GATE3-STARTED: 41-1, and the g3 plan's sha: is the PERSISTED sha, not the judged one" \
  || bad "STA rc=$PSTRC plan sha=[$(sed -n 's/^sha: //p' "$G3P1" 2> /dev/null)] want $H1: $(tr '\n' '|' < "$WD/n7-pst.out" | cut -c1-500)"
cp "$G3P1" "$WD/n7-g3p1.before"
n7_run pst2 "$N7MG" "$N7SD" --gate code-review --out "$N7OUT" --transcript-dir "$WD/td"
PST2RC=$N7RC
[ "$PST2RC" = 0 ] && [ "$(n7_head)" = "$H1" ] && [ "$(wc -l < "$WD/n7-pst2.out" | tr -d ' ')" = 1 ] && grep -q '^UNCHANGED: ' "$WD/n7-pst2.out" && cmp -s "$G3P1" "$WD/n7-g3p1.before" \
  && ok "PST twin: a re-run after the persist prints UNCHANGED: alone: no new commit, no second PERSISTED:, no second start (the story has its g3 plan)" \
  || bad "PST twin rc=$PST2RC: $(tr '\n' '|' < "$WD/n7-pst2.out" | cut -c1-400)"

# POP 50-1 and ORDER: story 41-1's gate 3 is open (OPEN names its nonce) and passed; story 50-1's records are committed and its gate 3 not started.
# ORDER: gate-transition.sh close with --transcript-dir while OPEN still names 41-1's nonce queues 50-1 and starts nothing.
# POP (its twin): the checkpoint closed first, the same close starts 50-1.
gitw "$WT" clean -fdq -- docs; rm -f "$N7OUT.draft"
n7_story 50-1 1 && n7_commit || { echo "FIXTURE BROKEN: N7's story 50-1 did not seed" >&2; exit 2; }
NX1="$(sed -n 's/^nonce: //p' "$G3P1" 2> /dev/null)"
NX1RC=1
if [ -n "$NX1" ] && [ ! -e "$P/50-1-g3-p1.plan" ]; then sp_run "$SCR/gate-checkpoint.sh" gck_main --root "$L" --nonce "$NX1" record 26 PASS > /dev/null 2>&1; NX1RC=$?; fi
[ "$NX1RC" = 0 ] || { echo "FIXTURE BROKEN: N7's story 41-1 has no nonce for the close" >&2; exit 2; }
gtrun n7-ord "$N7SC/gate-transition.sh" n7ord 2 - 41-1 close --transcript-dir "$WD/td"
ORDRC=$RC
[ "$ORDRC" = 0 ] && [ "$(head -1 "$WD/n7ord.out")" = "$P/41-1-gclose-p1.plan" ] && grep -qxF "GATE3-QUEUED: 50-1 (gate $NX1 in flight, OPEN)" "$WD/n7ord.out" && grep -qxF "$(N7NX 50-1)" "$WD/n7ord.out" && [ ! -e "$P/50-1-g3-p1.plan" ] \
  && ok "ORDER close with --transcript-dir while OPEN still names the closing nonce: the close plan, then GATE3-QUEUED: 50-1 (in flight, OPEN) and its next: line, no gate-3 plan for 50-1" \
  || bad "ORDER rc=$ORDRC: $(tr '\n' '|' < "$WD/n7ord.out" | cut -c1-500) $(head -2 "$WD/n7ord.err" | tr '\n' '|')"
sp_run "$SCR/gate-checkpoint.sh" gck_main --root "$L" --nonce "$NX1" close > /dev/null 2>&1; rm -f "$P/41-1-gclose-p1.plan"
gtrun n7-pop "$N7SC/gate-transition.sh" n7pop 2 - 41-1 close --transcript-dir "$WD/td"
POPRC=$RC
[ "$POPRC" = 0 ] && [ "$(head -1 "$WD/n7pop.out")" = "$P/41-1-gclose-p1.plan" ] && grep -qxF "GATE3-STARTED: 50-1" "$WD/n7pop.out" && [ -f "$P/50-1-g3-p1.plan" ] && ! grep -q '^GATE3-QUEUED' "$WD/n7pop.out" \
  && ok "POP the same close once the checkpoint is closed: the close plan, then GATE3-STARTED: 50-1 and its gate-3 plan" \
  || bad "POP rc=$POPRC: $(tr '\n' '|' < "$WD/n7pop.out" | cut -c1-500) $(head -2 "$WD/n7pop.err" | tr '\n' '|')"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 50-1" >&2; exit 2; }

# POPR 53-1: the close pop persists before it starts. 53-1's records are untracked and a stray file sits in its frozen worktree:
# the close prints PERSIST-REFUSED naming it, exit 0, starts nothing. twin: the stray file removed, the same close persists and starts.
n7_story 53-1 1 || { echo "FIXTURE BROKEN: N7's story 53-1 did not seed" >&2; exit 2; }
printf 'x\n' > "$WT/stray.txt"; rm -f "$P/41-1-gclose-p1.plan"; H0="$(n7_head)"
gtrun n7-popr "$N7SC/gate-transition.sh" n7popr 2 - 41-1 close --transcript-dir "$WD/td"
POPRRC=$RC
[ "$POPRRC" = 0 ] && [ "$(head -1 "$WD/n7popr.out")" = "$P/41-1-gclose-p1.plan" ] && grep -q '^PERSIST-REFUSED: .*stray\.txt' "$WD/n7popr.out" && grep -qxF "$(N7NX 53-1)" "$WD/n7popr.out" \
  && [ ! -e "$P/53-1-g3-p1.plan" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7popr.out" && [ "$(n7_head)" = "$H0" ] && [ -z "$(gitw "$WT" diff --cached --name-only)" ] \
  && ok "POPR the close pop with an unpersisted story and a stray file: PERSIST-REFUSED naming stray.txt, the next: line, no gate-3 plan, no commit, exit 0" \
  || bad "POPR rc=$POPRRC: $(tr '\n' '|' < "$WD/n7popr.out" | cut -c1-500) $(head -2 "$WD/n7popr.err" | tr '\n' '|')"
rm -f "$WT/stray.txt" "$P/41-1-gclose-p1.plan"
gtrun n7-popr2 "$N7SC/gate-transition.sh" n7popr2 2 - 41-1 close --transcript-dir "$WD/td"
POPR2RC=$RC
[ "$POPR2RC" = 0 ] && grep -q '^PERSISTED: 53-1 ' "$WD/n7popr2.out" && grep -qxF "GATE3-STARTED: 53-1" "$WD/n7popr2.out" && [ -f "$P/53-1-g3-p1.plan" ] \
  && ok "POPR twin: with the stray file gone the same close persists 53-1's records and starts its gate 3" \
  || bad "POPR twin rc=$POPR2RC: $(tr '\n' '|' < "$WD/n7popr2.out" | cut -c1-500) $(head -2 "$WD/n7popr2.err" | tr '\n' '|')"
n7_reset || { echo "FIXTURE BROKEN: N7's world did not return to idle after 53-1" >&2; exit 2; }

# SPC 54-1 (BL-1267 7e): the story's plans name a frozen worktree whose path holds a space. The persisted start reaches
# gate-transition.sh with `-C <wt one>` as ONE argument: the recorder's argv is 12 lines and one of them is the whole path.
# Its twin is every start above, whose path has no space.
N7SPW="$WD/wt one"; N7WT0="$WT"; N7RV0="$N7RV"
gitw "$L" worktree add -q --detach "$N7SPW" "$(n7_head)" || { echo "FIXTURE BROKEN: N7's spaced worktree" >&2; exit 2; }
WT="$N7SPW"; N7RV="$WT/docs/reviews/s1"
n7_story 54-1 1 || { echo "FIXTURE BROKEN: N7's story 54-1 did not seed" >&2; exit 2; }
: > "$N7REC.argv"; n7_ser spc "$N7MG" --transcript-dir "$WD/td"; SPCRC=$N7RC
n7_has spc "GATE3-STARTED: 54-1" && grep -q '^PERSISTED: 54-1 ' "$WD/n7-spc.out" && [ "$(wc -l < "$N7REC.argv" | tr -d ' ')" = 12 ] \
  && [ "$(head -1 "$N7REC.argv")" = 54-1 ] && grep -qxF -- "$N7SPW" "$N7REC.argv" \
  && ok "SPC a story whose frozen worktree path holds a space: PERSISTED, GATE3-STARTED: 54-1, gate-transition.sh's argv 12 arguments with '-C <wt one>' one of them" \
  || bad "SPC rc=$SPCRC argc=$(wc -l < "$N7REC.argv" | tr -d ' '): $(tr '\n' '|' < "$WD/n7-spc.out" | cut -c1-400) argv=$(tr '\n' '|' < "$N7REC.argv")"
n7_reset || { echo "FIXTURE BROKEN: N7's spaced worktree did not return to idle after 54-1" >&2; exit 2; }
WT="$N7WT0"; N7RV="$N7RV0"

# PERSIST FREEZE (BL-1186 cluster G): before it commits or starts, the persist holds the frozen worktree's HEAD to the
# newest gate-2 plan's sha: equal, or a chain past it changing only records and the plan's story file. Each cell runs on
# PFB, the worktree's records-only head here (past WK), and returns to it.
#   PFV   app2.py committed past the pin, records untracked: PERSIST-REFUSED: FREEZE-VOID naming it, no commit, no start,
#         no own next: line. twin PFH: a records-only commit instead, persists and starts.
#   PFN   records already committed, then app3.py: the nothing-to-commit branch refuses too, no start.
#   PFS   a commit to the plan's story-file past the pin, inside its Dev Agent Record, persists and starts.
#   PFA   gates pinned at a story carrying an Acceptance Criteria section, then AC1's text reworded: FREEZE-VOID.
#   PFF   the story file gaining a deferred_acs front-matter line past the pin: FREEZE-VOID.
#   PFD4  gate 1 re-ran (g1 p2) at a code commit past the gate-2 pin: PERSIST-DEFERRED: waiting for qa naming the gate-2
#         re-pin command, not VOID. twin PFD4R: g1 p2 at a records-only commit past the pin does not defer; HEAD then
#         carries app10.py, so the freeze reads FREEZE-VOID naming it (no gate-3 start in either).
#   PFD7  the same void with the QA record absent: PERSIST-DEFERRED (the earlier reason first), not VOID.
#   PFP   g2 p1 at WK, g2 p2 at a code commit S' past it with its QA -p2 record, HEAD = S': the newest g2 pin, PERSISTED.
#   PFR   the root dev-report.md, the story's flat dev-s1-<idx>.md, s1/dev-<idx>.md and a repair record past the pin: persists.
#         twin: another story's flat dev-s1-<idx>.md: FREEZE-VOID.
#   PFQ   the tree holds but the QA record's reviewed-sha: is N7MID, not the pin: FREEZE-VOID.
#   PFO   --freeze-check from a worktree no plan names, HEAD not descending from the pin: the ancestry line, not the scan's.
#   PFG   --next-gate3 1 --transcript-dir (g3_pop) whose first line is a void story: no own next: line, the rest as printed
#         by the plain --next-gate3 (PFG0, the control that the story's line is first).
#   PF16  a real gate 3 whose Check 16 refuses: its remedy is commit the repair and re-run gate 3, whose freeze decides the
#         re-pin. twin: REF's H2 remedy, unchanged.
#   PFC   --freeze-check pinned at WK over a Dev Agent Record edit of the gate-2 plans' story file: HELD, as the persist.
PFB="$(n7_head)"
pf_back() { gitw "$WT" reset -q --hard "$PFB" && n7_reset && [ "$(n7_head)" = "$PFB" ]; }
pf_code() { printf 'def g():\n    return 2\n' > "$WT/$1" && gitw "$WT" add -- "$1" && gitw "$WT" commit -qm "$1"; }
pf_void() { printf 'PERSIST-REFUSED: FREEZE-VOID: HEAD %s is past the pinned sha %s and %s (mode 100644) is no record of sprint 1 (the gate-2 plan %s pins %s)' "$1" "$2" "$3" "$4" "$2"; }
n7_story 55-1 1 && pf_code app2.py || { echo "FIXTURE BROKEN: N7's story 55-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfv "$N7MG" --transcript-dir "$WD/td"; PFVRC=$N7RC
[ "$PFVRC" = 0 ] && n7_has pfv "$(pf_void "$H0" "$WK" app2.py "$P/55-1-g2-p1.plan")" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] \
  && [ -z "$(gitw "$WT" diff --cached --name-only)" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pfv.out" && ! n7_has pfv "$(N7NX 55-1)" \
  && ok "PFV app2.py committed past the gate-2 pin: PERSIST-REFUSED: FREEZE-VOID naming it, exit 0, no commit, nothing staged, no start, no own next: line" \
  || bad "PFV rc=$PFVRC: $(tr '\n' '|' < "$WD/n7-pfv.out" | cut -c1-500)"
gitw "$WT" reset -q --hard HEAD^ && [ -n "$(gitw "$WT" status --porcelain -- docs)" ] || { echo "FIXTURE BROKEN: PFV's restore" >&2; exit 2; }
pf_code docs/reviews/s1/55-1-mark.md || { echo "FIXTURE BROKEN: PFH's mark commit" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfh "$N7MG" --transcript-dir "$WD/td"
[ "$H0" != "$WK" ] && grep -q "^PERSISTED: 55-1 sha=[0-9a-f]* parent=$H0 paths=2\$" "$WD/n7-pfh.out" && n7_has pfh "GATE3-STARTED: 55-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] \
  && ok "PFH twin: a records-only commit past the pin instead: PERSISTED with parent=<that commit>, GATE3-STARTED: 55-1" \
  || bad "PFH rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfh.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 55-1" >&2; exit 2; }
n7_story 56-1 1 && n7_commit && pf_code app3.py || { echo "FIXTURE BROKEN: N7's story 56-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfn "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfn "$(pf_void "$H0" "$WK" app3.py "$P/56-1-g2-p1.plan")" && ! grep -q '^GATE3-' "$WD/n7-pfn.out" && [ ! -e "$P/56-1-g3-p1.plan" ] \
  && [ "$(n7_nrec)" = "$R0" ] && [ "$(n7_head)" = "$H0" ] \
  && ok "PFN records committed, then app3.py: the nothing-to-commit branch also refuses FREEZE-VOID, no gate-3 start, no g3 plan" \
  || bad "PFN rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfn.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 56-1" >&2; exit 2; }
# pf_acpin <idx> [AC section body] [Notes body]: commit an Acceptance Criteria section into the story file and pin both gates, a
# serial review (N7SR) and a PASS QA record at that commit, PFK. fz_story admits no story edit over a pin with no AC line.
# A `## Notes` heading closes the section, so a line appended to the file later lands outside it.
pf_acpin() {
  printf '\n## Acceptance Criteria\n\n%s- **AC1** the route answers 200.\n\n## Notes\n%s' "${2:-}" "${3:-}" >> "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm acs \
    && PFK="$(n7_head)" && ng_plan "$P" "$1" 1 1 "$PFK" && ng_plan "$P" "$1" 2 1 "$PFK" && n7_srv "$1" "$N7RV/$1-code-review.md" \
    && N7SR="$N7RV/$1-code-review.md" && qa_one "$N7RV/$1-qa-validation.md" "$PFK" PASS
}
pf_acpin 57-1 && printf '\nStatus repaired.\n' >> "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm status \
  || { echo "FIXTURE BROKEN: N7's story 57-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfs "$N7MG" --transcript-dir "$WD/td"
grep -q "^PERSISTED: 57-1 sha=[0-9a-f]* parent=$H0 " "$WD/n7-pfs.out" && n7_has pfs "GATE3-STARTED: 57-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] \
  && ok "PFS a commit past the pin to the plan's story-file inside its Dev Agent Record: PERSISTED and GATE3-STARTED: 57-1 (PFA, PFF its deny twins)" \
  || bad "PFS rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfs.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 57-1" >&2; exit 2; }
pf_svoid() { printf 'PERSIST-REFUSED: FREEZE-VOID: HEAD %s is past the pinned sha %s and the story file %s (mode 100644) changes its Acceptance Criteria section or deferred_acs (the gate-2 plan %s pins %s)' "$1" "$WK" "$STORY" "$2" "$WK"; }
printf '\n## Acceptance Criteria\n\n- **AC1** the route answers 200.\n' >> "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm acs && PFA0="$(n7_head)" \
  && ng_plan "$P" 61-1 1 1 "$PFA0" && ng_plan "$P" 61-1 2 1 "$PFA0" && n7_srv 61-1 "$N7RV/61-1-code-review.md" && N7SR="$N7RV/61-1-code-review.md" \
  && qa_one "$N7RV/61-1-qa-validation.md" "$PFA0" PASS && awk '{ sub(/answers 200/, "answers 204"); print }' "$WT/$STORY" > "$WD/pfa.story" \
  && cp "$WD/pfa.story" "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm acs2 || { echo "FIXTURE BROKEN: N7's story 61-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfa "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfa "PERSIST-REFUSED: FREEZE-VOID: HEAD $H0 is past the pinned sha $PFA0 and the story file $STORY (mode 100644) changes its Acceptance Criteria section or deferred_acs (the gate-2 plan $P/61-1-g2-p1.plan pins $PFA0)" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pfa.out" \
  && ok "PFA gates pinned at a story file carrying an Acceptance Criteria section, then a commit rewording AC1's text: PERSIST-REFUSED: FREEZE-VOID naming it, no commit, no start (PFS its near-miss)" \
  || bad "PFA rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfa.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 61-1" >&2; exit 2; }
n7_story 62-1 1 && awk 'NR == 2 { print; print "deferred_acs: [AC6]"; next } { print }' "$WT/$STORY" > "$WD/pff.story" && cp "$WD/pff.story" "$WT/$STORY" \
  && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm deferred || { echo "FIXTURE BROKEN: N7's story 62-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pff "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pff "$(pf_svoid "$H0" "$P/62-1-g2-p1.plan")" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pff.out" \
  && ok "PFF a commit past the pin that adds deferred_acs to the story file's front matter: PERSIST-REFUSED: FREEZE-VOID naming it, no commit, no start" \
  || bad "PFF rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pff.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 62-1" >&2; exit 2; }
n7_story 58-1 1 && pf_code app4.py && ng_plan "$P" 58-1 1 2 "$(n7_head)" && n7_srv 58-1 "$N7RV/58-1-code-review-p2.md" \
  || { echo "FIXTURE BROKEN: N7's story 58-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfd4 "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfd4 "PERSIST-DEFERRED: 58-1 waiting for qa (gate-1 pass 2 reviewed $H0, past the gate-2 pin $WK with a change outside the sprint records: re-pin gate 2 at $H0, gate-transition.sh 58-1 2 --pass 2 -C $WT --base $B --sprint 1 --story-file $STORY)" && ! grep -q 'FREEZE-VOID\|^PERSISTED: \|^GATE3-' "$WD/n7-pfd4.out" && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] \
  && ok "PFD4 gate 1's pass 2 at a code commit past the gate-2 pin: PERSIST-DEFERRED: 58-1 waiting for qa naming the gate-2 re-pin at that sha (--pass 2), not FREEZE-VOID, no commit" \
  || bad "PFD4 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfd4.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 58-1" >&2; exit 2; }
n7_story 72-1 1 && pf_code docs/reviews/s1/72-1-mark.md && PFR1="$(n7_head)" && ng_plan "$P" 72-1 1 2 "$PFR1" && n7_srv 72-1 "$N7RV/72-1-code-review-p2.md" \
  && pf_code app10.py || { echo "FIXTURE BROKEN: N7's story 72-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfd4r "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfd4r "$(pf_void "$H0" "$WK" app10.py "$P/72-1-g2-p1.plan")" && ! grep -q 'PERSIST-DEFERRED\|^PERSISTED: \|^GATE3-' "$WD/n7-pfd4r.out" \
  && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] \
  && ok "PFD4R gate 1's pass 2 at a records-only commit past the gate-2 pin does not defer: the freeze judges HEAD and reads FREEZE-VOID naming app10.py (PFD4 its defer twin)" \
  || bad "PFD4R rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfd4r.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 72-1" >&2; exit 2; }
n7_story 59-1 0 && pf_code app5.py || { echo "FIXTURE BROKEN: N7's story 59-1 did not seed" >&2; exit 2; }
n7_ser pfd7 "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfd7 "PERSIST-DEFERRED: 59-1 waiting for qa" && ! grep -q 'FREEZE-VOID\|^PERSISTED: \|^GATE3-' "$WD/n7-pfd7.out" \
  && ok "PFD7 a void freeze with the QA record absent: PERSIST-DEFERRED: 59-1 waiting for qa comes first, not FREEZE-VOID" \
  || bad "PFD7 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfd7.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 59-1" >&2; exit 2; }
n7_story 60-1 1 && pf_code app6.py && PFS2="$(n7_head)" && ng_plan "$P" 60-1 2 2 "$PFS2" && qa_one "$N7RV/60-1-qa-validation-p2.md" "$PFS2" PASS \
  || { echo "FIXTURE BROKEN: N7's story 60-1 did not seed" >&2; exit 2; }
R0="$(n7_nrec)"; n7_ser pfp "$N7MG" --transcript-dir "$WD/td"
grep -q "^PERSISTED: 60-1 sha=[0-9a-f]* parent=$PFS2 paths=3\$" "$WD/n7-pfp.out" && n7_has pfp "GATE3-STARTED: 60-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] && ! grep -q 'FREEZE-VOID' "$WD/n7-pfp.out" \
  && ok "PFP g2 p2 pinned at a code commit past g1's and g2 p1's WK, its QA -p2 record there, HEAD = that pin: the newest g2 pin binds, PERSISTED and GATE3-STARTED: 60-1" \
  || bad "PFP rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfp.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 60-1" >&2; exit 2; }
IA="_bmad-output/implementation-artifacts"
n7_story 64-1 1 && mkdir -p "$WT/$IA/s1" "$WT/_bmad-output/planning-artifacts/s1" && pf_code dev-report.md && pf_code "$IA/dev-s1-64-1.md" \
  && pf_code "$IA/s1/dev-64-1.md" && pf_code _bmad-output/planning-artifacts/s1/gate-implementation-repair-p1.md \
  || { echo "FIXTURE BROKEN: N7's story 64-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfr "$N7MG" --transcript-dir "$WD/td"
grep -q "^PERSISTED: 64-1 sha=[0-9a-f]* parent=$H0 " "$WD/n7-pfr.out" && n7_has pfr "GATE3-STARTED: 64-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] \
  && ok "PFR commits past the pin of the root dev-report.md, the story's flat dev-s1-64-1.md, its s1/dev-64-1.md and a gate repair record: PERSISTED and GATE3-STARTED: 64-1" \
  || bad "PFR rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfr.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 64-1" >&2; exit 2; }
n7_story 65-1 1 && mkdir -p "$WT/$IA" && pf_code "$IA/dev-s1-64-1.md" || { echo "FIXTURE BROKEN: N7's story 65-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; n7_ser pfr2 "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfr2 "$(pf_void "$H0" "$WK" "$IA/dev-s1-64-1.md" "$P/65-1-g2-p1.plan")" && [ "$(n7_head)" = "$H0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pfr2.out" \
  && ok "PFR twin: another story's flat dev-s1-64-1.md past 65-1's pin: PERSIST-REFUSED: FREEZE-VOID naming it, no commit, no start" \
  || bad "PFR twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfr2.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 65-1" >&2; exit 2; }
n7_story 63-1 0 && qa_one "$N7RV/63-1-qa-validation.md" "$N7MID" PASS || { echo "FIXTURE BROKEN: N7's story 63-1 did not seed" >&2; exit 2; }
H0="$(n7_head)"; R0="$(n7_nrec)"; n7_ser pfq "$N7MG" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pfq "PERSIST-REFUSED: FREEZE-VOID: the QA record docs/reviews/s1/63-1-qa-validation.md reviewed $N7MID, not the pinned sha $WK (the gate-2 plan $P/63-1-g2-p1.plan pins $WK)" \
  && [ "$(n7_head)" = "$H0" ] && [ "$(n7_nrec)" = "$R0" ] && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pfq.out" \
  && ok "PFQ the QA record's reviewed-sha: is not the gate-2 pin (the tree held): PERSIST-REFUSED: FREEZE-VOID naming both, no commit, no start (every QA-at-WK persist its twin)" \
  || bad "PFQ rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfq.out" | cut -c1-500)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 63-1" >&2; exit 2; }
PFOW="$WD/pfo-unnamed"; gitw "$L" worktree add -q --detach "$PFOW" "$PFB" || { echo "FIXTURE BROKEN: PFO's worktree" >&2; exit 2; }
PFOP="$(gitw "$L" commit-tree -m orphan "$PFB^{tree}")" && [ -n "$PFOP" ] || { echo "FIXTURE BROKEN: PFO's parentless pin" >&2; exit 2; }
n7_run pfo "$SCR/merge-review-shards.sh" --freeze-check "$PFOW" "$PFOP"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-pfo.out")" = "FREEZE-VOID: HEAD $PFB does not descend from the pinned sha $PFOP" ] \
  && ok "PFO --freeze-check from a worktree no plan names, HEAD not descending from the pin: the ancestry VOID line, decided before the sprint scan" \
  || bad "PFO rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfo.out" | cut -c1-300)"
n7_story 0-2 1 && n7_story 0-1 1 && pf_code app7.py || { echo "FIXTURE BROKEN: N7's stories 0-1, 0-2 did not seed" >&2; exit 2; }
H0="$(n7_head)"; n7_run pfg0 "$N7MG" --next-gate3 1; n7_run pfg "$N7MG" --next-gate3 1 --transcript-dir "$WD/td"
PFGW="$(grep '^next: ' "$WD/n7-pfg0.out" | grep -vxF "$(N7NX 0-1)")"
[ "$N7RC" = 0 ] && [ "$(head -1 "$WD/n7-pfg0.out")" = "$(N7NX 0-1)" ] && grep -qxF "$(N7NX 0-2)" <<< "$PFGW" \
  && n7_has pfg "$(pf_void "$H0" "$WK" app7.py "$P/0-1-g2-p1.plan")" && ! n7_has pfg "$(N7NX 0-1)" && [ "$(grep '^next: ' "$WD/n7-pfg.out")" = "$PFGW" ] \
  && ! grep -q '^PERSISTED: \|^GATE3-' "$WD/n7-pfg.out" && [ "$(n7_head)" = "$H0" ] \
  && ok "PFG --next-gate3 1 --transcript-dir whose first line is a void story (0-1): PERSIST-REFUSED: FREEZE-VOID, no own next: line, every other story's line as the plain --next-gate3 prints it" \
  || bad "PFG rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfg.out" | cut -c1-600) plain: $(head -2 "$WD/n7-pfg0.out" | tr '\n' '|' | cut -c1-300)"
rm -f "$P/0-1-g1-p1.plan" "$P/0-1-g2-p1.plan" "$P/0-2-g1-p1.plan" "$P/0-2-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 0-1" >&2; exit 2; }
n7_story 67-1 1 && n7_commit || { echo "FIXTURE BROKEN: N7's story 67-1 did not seed" >&2; exit 2; }
GT_FX_REFUSE=validate-stub-audit.sh n7_ser pf16 "$N7SC/merge-review-shards.sh" --transcript-dir "$WD/td"
[ "$N7RC" = 0 ] && n7_has pf16 "GATE3-REFUSED: 67-1 rc=1" && grep -q 'REFUSED check-16' "$WD/n7-pf16.out" \
  && grep -qF "  remedy: take Check 16 through gate-validation.md Gate Failure now, while no adjudicator runs; commit its repair in $WT, then re-run gate-transition.sh 67-1 3: the freeze decides whether the gate-2 pin still holds, and on REFUSED freeze re-pin gate 2 as that refusal says" "$WD/n7-pf16.out" \
  && grep -q '^  remedy: .*; then re-run gate-transition.sh 52-1 3$' "$WD/n7-ref.out" && ! grep -q 're-pin' "$WD/n7-ref.out" \
  && ok "PF16 a real gate 3 whose Check 16 (stub audit) refuses: its remedy is commit the repair, then re-run gate 3, whose freeze decides the re-pin; REF's check-H2 remedy is unchanged (then re-run gate-transition.sh 52-1 3)" \
  || bad "PF16 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pf16.out" | cut -c1-700) REF: $(grep 'remedy' "$WD/n7-ref.out" | head -2 | tr '\n' '|')"
rm -f "$P/67-1-g1-p1.plan" "$P/67-1-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 67-1" >&2; exit 2; }
# FS*: gate 3 asks the freeze before its first arm. fs_gt runs the real gate 3 by hand over a live OPEN, its first arm (Check 2)
# refusing unless the 4th word says `-`: `REFUSED check-2` with no `REFUSED freeze` is a run that went past the freeze, and
# `REFUSED freeze` with no `REFUSED check-2` one that stopped before any arm.
#   FSV   app11.py past the pin: REFUSED freeze naming it with the re-pin remedy, exit 1, OPEN unchanged, no plan.
#   FSR   its records-only twin runs to a written plan; gate-1 plans under two forms put the freeze's note: in it.
#   FSC   app14.py past the pin and the QA file under the other index form alone: gate 2 pass 2 is REFUSED prior-validation, and
#         after the copy the refusal prints it is not, and writes its plan.
#   FSD   the QA file absent: FREEZE-DEFERRED with both ways out on one line. FSD2 the same call with the file written goes past.
#   FSL   a gate 2 passed before the freeze reached gate 3: plan at pass 1, the QA file under the other index form in the root,
#         no reviewed-sha line: goes past.
#   FSQ   the QA record reviewed another sha: FREEZE-VOID.
#   FSX   a merge-review-shards.sh that exits 0 silently: REFUSED freeze, could not run.
# On the function alone (--freeze-story):
#   FSW   another worktree than the plan's: VOID, exit 1. FSH its twin, the plan's own worktree: HELD.
#   FSK   a `gate: skip` pass 2 pinned past pass 1, no QA file at its pass: HELD at the skip plan's pin.
#   FSN   gate-2 plans under 87-1 (p1) and 87.1 (p2, HEAD): the higher pass binds. FST the same pass under both forms, 86.1's
#         sha descending from 86-1's: the descendant binds, not the glob's first and not the caller's form.
#   FQH   the QA record names R, a records-only commit past the pin (one new test-results/s1-<name>): PERSISTED and started with
#         HEAD = R, then HELD with HEAD one records commit past R. Its deny twins, each one condition away:
#   FQA   that R abbreviated.  FQE   a 40-character revision expression for HEAD, no hex name.  FQB   R is the parent of a records-only pin.  FQC   HEAD does not contain R.
#   FQD   R adds app15.py and the next commit reverts it, so HEAD's own diff is records alone: VOID naming app15.py.
#   FSO   the plan's own form holds the right QA record in the root, the other form a wrong one in the worktree: HELD.
#   FSG   gate 1 re-ran at a code commit past the pin: DEFERRED with the re-pin. FSM gate-1 plans under two forms: HELD, a note:.
fs_gt() { # fs_gt <tag> <idx> <gate-transition.sh copy> <refused arm|->
  printf 'implementation-20260102T000000Z\n' > "$N7CK/OPEN"
  gtrun "$1" "$3" "$1" 2 "$4" "$2" 3 --transcript-dir "$WD/td"
}
fs_past() { [ "$RC" = 1 ] && grep -q 'REFUSED check-2: ' "$WD/$1.err" && ! grep -q 'REFUSED freeze' "$WD/$1.err"; }
fs_ref() { # fs_ref <tag> <idx> <reason> <remedy>
  [ "$RC$OPEN_SAME" = 11 ] && grep -qxF "gate-transition: REFUSED freeze: $3" "$WD/$1.err" && grep -qxF "  remedy: $4" "$WD/$1.err" \
    && ! grep -q 'REFUSED check-' "$WD/$1.err" && [ ! -e "$P/$2-g3-p1.plan" ]
}
fs_pin() { printf 'repin: gate-transition.sh %s 2 --pass %s -C %s --base %s --sprint 1 --story-file %s' "$1" "$2" "${3:-$WT}" "$B" "$STORY"; }
fs_say() { printf 'rc=%s open-same=%s: %s' "$RC" "$OPEN_SAME" "$(tr '\n' '|' < "$WD/$1.err" | cut -c1-600)"; }
N7GT="$N7SC/gate-transition.sh"
n7_story 81-1 1 && pf_code app11.py || { echo "FIXTURE BROKEN: N7's story 81-1 did not seed" >&2; exit 2; }
fs_gt fsv 81-1 "$N7GT" verdict.sh
fs_ref fsv 81-1 "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $WK and app11.py (mode 100644) is no record of sprint 1 (the gate-2 plan $P/81-1-g2-p1.plan pins $WK)" "$(fs_pin 81-1 2)" \
  && ok "FSV gate 3 by hand with app11.py past the gate-2 pin: exit 1, REFUSED freeze naming it and the re-pin at pass 2, no arm ran, OPEN byte-identical, no plan" || bad "FSV $(fs_say fsv)"
gitw "$WT" reset -q --hard HEAD^ && n7_commit && ng_plan "$P" 81.1 1 1 "$WK" || { echo "FIXTURE BROKEN: FSR's records commit" >&2; exit 2; }
fs_gt fsr 81-1 "$N7GT" -
[ "$RC$OPEN_SAME" = 00 ] && grep -qxF "sha: $(n7_head)" "$P/81-1-g3-p1.plan" && grep -q '^nonce: ' "$P/81-1-g3-p1.plan" && [ "$(n7_head)" != "$WK" ] \
  && grep -qxF "gate-log: note: gate-1 plans of 81-1 sit under more than one index form, so no gate-1 pass past the gate-2 pin was looked for" "$P/81-1-g3-p1.plan" \
  && ok "FSR twin: records only past the pin: the same gate 3 goes on to a written plan at HEAD, which carries the freeze's note: on its two gate-1 index forms as a gate-log line" || bad "FSR $(fs_say fsr)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 81-1" >&2; exit 2; }
n7_story 82-1 0 || { echo "FIXTURE BROKEN: N7's story 82-1 did not seed" >&2; exit 2; }
fs_gt fsd 82-1 "$N7GT" verdict.sh; FSDQ="docs/reviews/s1/82-1-qa-validation.md"
fs_ref fsd 82-1 "FREEZE-DEFERRED: 82-1 waiting for qa: no $FSDQ in $WT or $L" \
  "dispatch QA from $P/82-1-g2-p1.plan (its run writes that file); or, when QA already ran on $WK and its record sits under another name, copy THAT record to $WT/$FSDQ; then re-run gate 3" \
  && ok "FSD gate 3 with the gate-2 pass's QA file absent: REFUSED freeze: FREEZE-DEFERRED, one remedy naming the QA dispatch and the copy of the record QA wrote on the pin, no plan, OPEN byte-identical" || bad "FSD $(fs_say fsd)"
qa_one "$N7RV/82-1-qa-validation.md" "$WK" PASS; fs_gt fsd2 82-1 "$N7GT" verdict.sh
fs_past fsd2 && ok "FSD2 twin: the QA file written, the same gate 3 goes past the freeze to its first arm" || bad "FSD2 $(fs_say fsd2)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 82-1" >&2; exit 2; }
n7_story 83-1 0 && printf '# QA Validation: 83.1\n\n## Verdict\n\nPASS\n' > "$L/docs/reviews/s1/83.1-qa-validation.md" || { echo "FIXTURE BROKEN: N7's story 83-1 did not seed" >&2; exit 2; }
fs_gt fsl 83-1 "$N7GT" verdict.sh
fs_past fsl && ok "FSL a gate 2 passed earlier (plan at pass 1, its QA file under the other index form in the root, no reviewed-sha line): gate 3 goes past the freeze" || bad "FSL $(fs_say fsl)"
rm -f "$L/docs/reviews/s1/83.1-qa-validation.md"
n7_story 92-1 0 && qa_one "$N7RV/92.1-qa-validation.md" "$WK" PASS && pf_code app14.py || { echo "FIXTURE BROKEN: N7's story 92-1 did not seed" >&2; exit 2; }
FSCQ="docs/reviews/s1/92-1-qa-validation.md"
fs_gt fsc 92-1 "$N7GT" verdict.sh
fs_ref fsc 92-1 "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $WK and app14.py (mode 100644) is no record of sprint 1 (the gate-2 plan $P/92-1-g2-p1.plan pins $WK)" \
  "repin: first copy $N7RV/92.1-qa-validation.md to $WT/$FSCQ, then $(fs_pin 92-1 2 | sed 's/^repin: //')"; FSC1=$?
gtrun fsc2 "$N7GT" fsc2 2 - 92-1 2 --pass 2; FSC2="$RC$(grep -c 'REFUSED prior-validation: ' "$WD/fsc2.err")"
FSCC="$(sed -n 's/^  remedy: repin: first copy \(.*\), then gate-transition.sh .*$/\1/p' "$WD/fsc.err")"
cp "$L/$STORY" "$WD/fsc.story" && cp "$WT/$STORY" "$L/$STORY" || { echo "FIXTURE BROKEN: FSC's story copy" >&2; exit 2; }
cp "${FSCC%% to *}" "${FSCC##* to }" 2> /dev/null || FSCC="did not run: $FSCC"
gtrun fsc3 "$N7GT" fsc3 2 - 92-1 2 --pass 2; cp "$WD/fsc.story" "$L/$STORY"
[ "$FSC1$FSC2" = 011 ] && ! grep -q 'REFUSED prior-validation' "$WD/fsc3.err" && [ "$RC" = 0 ] && grep -qxF "sha: $(n7_head)" "$P/92-1-g2-p2.plan" \
  && ok "FSC the QA file under the other index form alone, code past the pin: gate 3's re-pin opens with the copy gate 2 needs; gate 2 pass 2 is refused prior-validation before that copy and writes its plan after it" \
  || bad "FSC gate 3 match=$FSC1 before-copy=$FSC2 copy=[$FSCC] $(fs_say fsc3) $(cut -c1-500 "$WD/fsc.err" | tr '\n' '|')"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 92-1" >&2; exit 2; }
n7_story 84-1 0 && qa_one "$N7RV/84-1-qa-validation.md" "$N7MID" PASS || { echo "FIXTURE BROKEN: N7's story 84-1 did not seed" >&2; exit 2; }
fs_gt fsq 84-1 "$N7GT" verdict.sh
fs_ref fsq 84-1 "FREEZE-VOID: the QA record docs/reviews/s1/84-1-qa-validation.md reviewed $N7MID, not the pinned sha $WK (the gate-2 plan $P/84-1-g2-p1.plan pins $WK)" "$(fs_pin 84-1 2)" \
  && ok "FSQ gate 3 by hand over a QA record that reviewed another sha: REFUSED freeze: FREEZE-VOID naming both shas" || bad "FSQ $(fs_say fsq)"
mkdir -p "$T/n7fx/core/scripts" && cp -R "$N7SC/." "$T/n7fx/core/scripts/" && printf '#!/usr/bin/env bash\nexit 0\n' > "$T/n7fx/core/scripts/merge-review-shards.sh" \
  || { echo "FIXTURE BROKEN: FSX's tree" >&2; exit 2; }
fs_gt fsx 82-1 "$T/n7fx/core/scripts/gate-transition.sh" verdict.sh
[ "$RC$OPEN_SAME" = 11 ] && grep -q "REFUSED freeze: merge-review-shards.sh --freeze-story 1 82-1 $WT could not run (exit 0): " "$WD/fsx.err" && ! grep -q 'REFUSED check-' "$WD/fsx.err" \
  && ok "FSX a freeze question that exits 0 and prints nothing: REFUSED freeze, could not run, before any arm" || bad "FSX $(fs_say fsx)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 84-1" >&2; exit 2; }
fs_ask() { n7_run "$1" "$SCR/merge-review-shards.sh" --freeze-story 1 "$2" "${3:-$WT}"; } # <tag> <idx> [worktree]
fs_is() { [ "$N7RC" = "$2" ] && printf '%s\n' "$3" | cmp -s - "$WD/n7-$1.out"; } # <tag> <exit> <the whole output>
fs_held() { printf 'FREEZE-HELD: %s (the gate-2 plan %s pins %s)' "$1" "$P/$1-g2-p$2.plan" "$3"; }
fs_out() { printf 'rc=%s: %s' "$N7RC" "$(tr '\n' '|' < "$WD/n7-$1.out" | cut -c1-600)"; }
n7_story 85-1 1 || { echo "FIXTURE BROKEN: N7's story 85-1 did not seed" >&2; exit 2; }
fs_ask fsw 85-1 "$PFOW"
fs_is fsw 1 "FREEZE-VOID: $PFOW is not the worktree the gate-2 plan names, $WT (the gate-2 plan $P/85-1-g2-p1.plan pins $WK)
repin: first copy $N7RV/85-1-qa-validation.md to $PFOW/docs/reviews/s1/85-1-qa-validation.md, then $(fs_pin 85-1 2 "$PFOW" | sed 's/^repin: //')" \
  && ok "FSW --freeze-story from another worktree than the gate-2 plan's: FREEZE-VOID naming both, exit 1, the re-pin there after a copy of the QA file it lacks" || bad "FSW $(fs_out fsw)"
fs_ask fsh 85-1
fs_is fsh 0 "$(fs_held 85-1 1 "$WK")" && ok "FSH twin: the plan's own worktree: FREEZE-HELD, exit 0" || bad "FSH $(fs_out fsh)"
pf_code app12.py && FSC="$(n7_head)" && ng_plan "$P" 85-1 2 2 "$FSC" skip || { echo "FIXTURE BROKEN: FSK's skip plan" >&2; exit 2; }
fs_ask fsk 85-1
fs_is fsk 0 "$(fs_held 85-1 2 "$FSC")" && ok "FSK a gate: skip pass 2 pinned at a code commit past pass 1, no QA file at its pass: FREEZE-HELD at the skip plan's pin" || bad "FSK $(fs_out fsk)"
n7_story 87-1 1 && ng_plan "$P" 87.1 2 2 "$FSC" && qa_one "$N7RV/87.1-qa-validation-p2.md" "$FSC" PASS || { echo "FIXTURE BROKEN: FSN's plans" >&2; exit 2; }
fs_ask fsn 87-1
fs_is fsn 0 "$(fs_held 87.1 2 "$FSC")" && ok "FSN gate-2 plans under 87-1 (pass 1) and 87.1 (pass 2): the higher pass binds, FREEZE-HELD at its pin" || bad "FSN $(fs_out fsn)"
n7_story 86-1 1 && ng_plan "$P" 86.1 2 1 "$FSC" && qa_one "$N7RV/86.1-qa-validation.md" "$FSC" PASS || { echo "FIXTURE BROKEN: FST's plans" >&2; exit 2; }
fs_ask fst 86-1
fs_is fst 0 "$(fs_held 86.1 1 "$FSC")" && ok "FST gate-2 plans at pass 1 under 86-1 and 86.1, the second's sha descending from the first's: the descendant binds" || bad "FST $(fs_out fst)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 86-1" >&2; exit 2; }
n7_story 88-1 0 && qa_one "$L/docs/reviews/s1/88-1-qa-validation.md" "$WK" PASS && qa_one "$N7RV/88.1-qa-validation.md" "$N7MID" PASS || { echo "FIXTURE BROKEN: N7's story 88-1 did not seed" >&2; exit 2; }
fs_ask fso 88-1
fs_is fso 0 "$(fs_held 88-1 1 "$WK")" && ok "FSO the plan's own form holds the right QA record (root), the other form a record of another sha (worktree): FREEZE-HELD, the own form is read" || bad "FSO $(fs_out fso)"
rm -f "$L/docs/reviews/s1/88-1-qa-validation.md"
n7_story 89-1 1 && pf_code app13.py && FSC="$(n7_head)" && ng_plan "$P" 89-1 1 2 "$FSC" || { echo "FIXTURE BROKEN: N7's story 89-1 did not seed" >&2; exit 2; }
fs_ask fsg 89-1
fs_is fsg 1 "FREEZE-DEFERRED: gate-1 pass 2 reviewed $FSC, past the gate-2 pin $WK with a change outside the sprint records: re-pin gate 2 at $FSC
$(fs_pin 89-1 2)" \
  && ok "FSG gate 1's pass 2 at a code commit past the gate-2 pin: FREEZE-DEFERRED naming both passes' shas, the re-pin on the second line, exit 1" || bad "FSG $(fs_out fsg)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 89-1" >&2; exit 2; }
n7_story 90-1 1 && ng_plan "$P" 90.1 1 1 "$WK" || { echo "FIXTURE BROKEN: N7's story 90-1 did not seed" >&2; exit 2; }
fs_ask fsm 90-1
fs_is fsm 0 "$(fs_held 90-1 1 "$WK")
note: gate-1 plans of 90-1 sit under more than one index form, so no gate-1 pass past the gate-2 pin was looked for" \
  && ok "FSM gate-1 plans under 90-1 and 90.1: FREEZE-HELD with a note: line (the persist alone refuses them)" || bad "FSM $(fs_out fsm)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 90-1" >&2; exit 2; }
fq_void() { # fq_void <tag> <idx> <reviewed sha> <pin>: today's sentence, whole
  fs_is "$1" 1 "FREEZE-VOID: the QA record docs/reviews/s1/$2-qa-validation.md reviewed $3, not the pinned sha $4 (the gate-2 plan $P/$2-g2-p1.plan pins $4)
$(fs_pin "$2" 2)"
}
fq_anc() { gitw "$WT" merge-base --is-ancestor "$1" "$2"; }
fq_recs() { # fq_recs <a> <b>: a..b changes something, and only under docs/reviews/s1/ or test-results/s1-
  local o; o="$(gitw "$WT" diff --name-only "$1" "$2")" && [ -n "$o" ] && ! grep -qvE '^(docs/reviews/s1/|test-results/s1-)' <<< "$o"
}
fq_rec() { mkdir -p "$WT/test-results" && printf 'captured\n' > "$WT/$1" && gitw "$WT" add -f -- "$1" && gitw "$WT" commit -qm "$1"; } # -f: test-results is ignored
n7_story 93-1 0 && fq_rec test-results/s1-canonical-n8.txt && FQR="$(n7_head)" && qa_one "$N7RV/93-1-qa-validation.md" "$FQR" PASS \
  && fq_anc "$WK" "$FQR" && fq_recs "$WK" "$FQR" || { echo "FIXTURE BROKEN: N7's story 93-1 did not seed" >&2; exit 2; }
R0="$(n7_nrec)"; n7_ser fqh "$N7MG" --transcript-dir "$WD/td"; FQHRC=$N7RC; FQH1="$(n7_head)"
fs_ask fqh2 93-1
[ "$FQHRC" = 0 ] && grep -q "^PERSISTED: 93-1 sha=$FQH1 parent=$FQR paths=2\$" "$WD/n7-fqh.out" && n7_has fqh "GATE3-STARTED: 93-1" && [ "$(n7_nrec)" = "$((R0 + 1))" ] && [ "$FQH1" != "$FQR" ] \
  && fs_is fqh2 0 "$(fs_held 93-1 1 "$WK")" \
  && ok "FQH the QA record reviewed a records-only commit past the pin: PERSISTED and GATE3-STARTED: 93-1 with HEAD that commit, then --freeze-story FREEZE-HELD with HEAD one records commit past it" \
  || bad "FQH rc=$FQHRC: $(tr '\n' '|' < "$WD/n7-fqh.out" | cut -c1-500) then $(fs_out fqh2)"
FQS="$(printf '%s' "$FQR" | cut -c1-12)"; qa_one "$N7RV/93-1-qa-validation.md" "$FQS" PASS
[ "$(gitw "$WT" rev-parse -q --verify "$FQS^{commit}")" = "$FQR" ] || { echo "FIXTURE BROKEN: FQA's abbreviation does not resolve" >&2; exit 2; }
fs_ask fqa 93-1
fq_void fqa 93-1 "$FQS" "$WK" && ok "FQA the same commit named by a 12-character abbreviation: FREEZE-VOID, not the pinned sha" || bad "FQA $(fs_out fqa)"
FQX='HEAD~0~0~0~0~0~0~0~0~0~0~0~0~0~0~0~0~0~0'
[ "${#FQX}" = 40 ] && [ "$(gitw "$WT" rev-parse -q --verify "$FQX^{commit}")" = "$(n7_head)" ] || { echo "FIXTURE BROKEN: FQE's expression is not 40 characters naming HEAD" >&2; exit 2; }
qa_one "$N7RV/93-1-qa-validation.md" "$FQX" PASS; fs_ask fqe 93-1
fq_void fqe 93-1 "$FQX" "$WK" && ok "FQE a 40-character revision expression naming HEAD, records-only past the pin: FREEZE-VOID, not the pinned sha" || bad "FQE $(fs_out fqe)"
gitw "$WT" checkout -q -- docs && pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 93-1" >&2; exit 2; }
n7_story 94-1 0 && pf_code docs/reviews/s1/94-1-mark.md && FQP="$(n7_head)" && ng_plan "$P" 94-1 1 1 "$FQP" && ng_plan "$P" 94-1 2 1 "$FQP" \
  && qa_one "$N7RV/94-1-qa-validation.md" "$PFB" PASS && [ "$FQP" != "$PFB" ] && fq_anc "$PFB" "$FQP" && fq_recs "$FQP" "$PFB" || { echo "FIXTURE BROKEN: N7's story 94-1 did not seed" >&2; exit 2; }
fs_ask fqb 94-1
fq_void fqb 94-1 "$PFB" "$FQP" && ok "FQB the QA record reviewed the pin's parent, a records-only diff away: FREEZE-VOID, not the pinned sha" || bad "FQB $(fs_out fqb)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 94-1" >&2; exit 2; }
n7_story 95-1 0 && fq_rec test-results/s1-elsewhere.txt && FQR="$(n7_head)" && gitw "$WT" reset -q --hard HEAD^ && qa_one "$N7RV/95-1-qa-validation.md" "$FQR" PASS \
  && fq_anc "$WK" "$FQR" && fq_recs "$WK" "$FQR" && ! fq_anc "$FQR" "$(n7_head)" || { echo "FIXTURE BROKEN: N7's story 95-1 did not seed" >&2; exit 2; }
fs_ask fqc 95-1
fq_void fqc 95-1 "$FQR" "$WK" && ok "FQC the QA record reviewed a records-only commit past the pin that HEAD does not contain: FREEZE-VOID, not the pinned sha" || bad "FQC $(fs_out fqc)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 95-1" >&2; exit 2; }
n7_story 96-1 0 && pf_code app15.py && FQR="$(n7_head)" && gitw "$WT" rm -q -- app15.py && gitw "$WT" commit -qm revert && qa_one "$N7RV/96-1-qa-validation.md" "$FQR" PASS \
  && fq_anc "$WK" "$FQR" && fq_anc "$FQR" "$(n7_head)" && fq_recs "$WK" "$(n7_head)" || { echo "FIXTURE BROKEN: N7's story 96-1 did not seed" >&2; exit 2; }
fs_ask fqd 96-1
fs_is fqd 1 "FREEZE-VOID: the QA record docs/reviews/s1/96-1-qa-validation.md reviewed $FQR, past the pinned sha $WK and app15.py (mode 100644) is no record of sprint 1 (the gate-2 plan $P/96-1-g2-p1.plan pins $WK)
$(fs_pin 96-1 2)" \
  && ok "FQD the QA record reviewed a commit past the pin that adds app15.py, reverted before HEAD: FREEZE-VOID naming the reviewed sha and app15.py" || bad "FQD $(fs_out fqd)"
for _i in 81 82 83 84 85 86 87 88 89 90 92 93 94 95 96; do rm -f "$P/$_i-1-"g[123]-p*.plan "$P/$_i.1-"g[123]-p*.plan; done
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after 96-1" >&2; exit 2; }
printf '\nDev note.\n' >> "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm dar || { echo "FIXTURE BROKEN: PFC's story commit" >&2; exit 2; }
n7_run pfc0 "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$WK"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-pfc0.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $WK and the story file $STORY (mode 100644) changes its Acceptance Criteria section or deferred_acs" ] \
  && ok "PFC0 --freeze-check pinned at WK, whose story file has NO Acceptance Criteria section, over a Dev Agent Record edit: FREEZE-VOID (an empty AC extraction admits nothing; PFC its twin)" \
  || bad "PFC0 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfc0.out" | cut -c1-300)"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after PFC0" >&2; exit 2; }
# PFC, PC7, PC7V and PFK share one pin; PFK its own. Each pin's plans are removed after it.
#   PFC   pinned at an AC-carrying story, a Dev Agent Record edit past it: FREEZE-HELD records-only, the persist's set.
#   PC7   then docs/architecture.md and the PRD (paths gate 3's Check 7 reads, validate-gate3-tables.sh 7-reads): HELD.
#   PC7V  the same plus app8.py: FREEZE-VOID naming app8.py.
#   PFK   an AC section holding a fenced `# comment` before AC1, then AC1 reworded: FREEZE-VOID (the fence is no heading).
pf_acpin 68-1 && printf '\nDev note.\n' >> "$WT/$STORY" && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm dar || { echo "FIXTURE BROKEN: PFC's story commit" >&2; exit 2; }
n7_run pfc "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-pfc.out")" = "FREEZE-HELD records-only $(n7_head)" ] \
  && ok "PFC --freeze-check pinned at an AC-carrying story, the gate-2 plans' story file edited past it inside its Dev Agent Record: FREEZE-HELD records-only <HEAD>, the persist's set (PFA its deny twin)" \
  || bad "PFC rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfc.out" | cut -c1-300)"
mkdir -p "$WT/docs" "$WT/_bmad-output/planning-artifacts" && printf '# Architecture\n' > "$WT/docs/architecture.md" && printf '# PRD\n' > "$WT/_bmad-output/planning-artifacts/prd.md" \
  && gitw "$WT" add -- docs/architecture.md _bmad-output/planning-artifacts/prd.md && gitw "$WT" commit -qm c7docs || { echo "FIXTURE BROKEN: PC7's docs commit" >&2; exit 2; }
n7_run pc7 "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-pc7.out")" = "FREEZE-HELD records-only $(n7_head)" ] \
  && ok "PC7 a Check 7 docs repair past the pin (docs/architecture.md and the PRD, the paths validate-gate3-tables.sh 7-reads names): FREEZE-HELD records-only <HEAD> (PC7V its twin)" \
  || bad "PC7 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pc7.out" | cut -c1-300)"
pf_code app8.py || { echo "FIXTURE BROKEN: PC7V's code commit" >&2; exit 2; }
n7_run pc7v "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-pc7v.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $PFK and app8.py (mode 100644) is no record of sprint 1" ] \
  && ok "PC7V the same Check 7 docs repair plus app8.py: FREEZE-VOID naming app8.py, exit 1" \
  || bad "PC7V rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pc7v.out" | cut -c1-300)"
rm -f "$P/68-1-g1-p1.plan" "$P/68-1-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after PC7" >&2; exit 2; }
# PR7: the pin's story names planning-artifacts/s1/ref-a.md; a commit past it adds that file: HELD (a story-named
# reference, read at the pin). PR7V: then a story edit outside the AC naming ref-b.md, plus ref-b.md: FREEZE-VOID naming
# ref-b.md, because the references are the pin's, never the head's.
PA1="_bmad-output/planning-artifacts/s1"
pf_acpin 70-1 '' "See $PA1/ref-a.md.
" && mkdir -p "$WT/$PA1" && printf '# a\n' > "$WT/$PA1/ref-a.md" && gitw "$WT" add -- "$PA1/ref-a.md" && gitw "$WT" commit -qm refa \
  || { echo "FIXTURE BROKEN: PR7's commits" >&2; exit 2; }
n7_run pr7 "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-pr7.out")" = "FREEZE-HELD records-only $(n7_head)" ] \
  && ok "PR7 a planning artifact the story names at the pin, added past it: FREEZE-HELD records-only <HEAD> (PR7V its twin)" \
  || bad "PR7 rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pr7.out" | cut -c1-300)"
printf 'See %s/ref-b.md.\n' "$PA1" >> "$WT/$STORY" && printf '# b\n' > "$WT/$PA1/ref-b.md" && gitw "$WT" add -- "$STORY" "$PA1/ref-b.md" \
  && gitw "$WT" commit -qm refb || { echo "FIXTURE BROKEN: PR7V's commit" >&2; exit 2; }
n7_run pr7v "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-pr7v.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $PFK and $PA1/ref-b.md (mode 100644) is no record of sprint 1" ] \
  && ok "PR7V a story edit past the pin naming ref-b.md, plus ref-b.md: FREEZE-VOID naming it (references are read at the pin)" \
  || bad "PR7V rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pr7v.out" | cut -c1-300)"
rm -f "$P/70-1-g1-p1.plan" "$P/70-1-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after PR7" >&2; exit 2; }
pf_acpin 69-1 '```sh
# comment
```

' && awk '{ sub(/answers 200/, "answers 204"); print }' "$WT/$STORY" > "$WD/pfk.story" && cp "$WD/pfk.story" "$WT/$STORY" \
  && gitw "$WT" add -- "$STORY" && gitw "$WT" commit -qm acs2 || { echo "FIXTURE BROKEN: PFK's story commits" >&2; exit 2; }
n7_run pfk "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-pfk.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $PFK and the story file $STORY (mode 100644) changes its Acceptance Criteria section or deferred_acs" ] \
  && ok "PFK an AC section holding a fenced '# comment' before AC1, then AC1 reworded past the pin: FREEZE-VOID (a fenced line ends no section)" \
  || bad "PFK rc=$N7RC: $(tr '\n' '|' < "$WD/n7-pfk.out" | cut -c1-300)"
rm -f "$P/69-1-g1-p1.plan" "$P/69-1-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after PFK" >&2; exit 2; }
# PF7O: the pin's story opens a ``` fence in its Notes and never closes it, so 7-reads REFUSES; a code commit past the
# pin is VOID, and the VOID carries 7-reads' REFUSED line naming the opener (PC7V its twin: a closed story, no such line).
pf_acpin 71-1 '' '```text
example
' && pf_code app9.py || { echo "FIXTURE BROKEN: PF7O's commits" >&2; exit 2; }
PF7OL="$(awk '/^```text$/ { n = NR } END { print n + 0 }' "$WT/$STORY")"
n7_run pf7o "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$PFK"
[ "$N7RC" = 1 ] && [ "$PF7OL" -gt 0 ] && [ "$(cat "$WD/n7-pf7o.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $PFK and app9.py (mode 100644) is no record of sprint 1; gate 3's Check 7 read set is unknown: REFUSED: 7-reads: $STORY: a fence opened at line $PF7OL is never closed" ] \
  && ok "PF7O a story whose fence never closes at the pin, a code commit past it: FREEZE-VOID naming app9.py and 7-reads' refusal (a fence opened at line $PF7OL is never closed), exit 1" \
  || bad "PF7O rc=$N7RC line=$PF7OL: $(tr '\n' '|' < "$WD/n7-pf7o.out" | cut -c1-400)"
rm -f "$P/71-1-g1-p1.plan" "$P/71-1-g2-p1.plan"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after PF7O" >&2; exit 2; }

# CM*: a comment-only change past the pin (merge-review-shards.sh header, COMMENT-ONLY), one commit per row over one base commit,
# asked through --freeze-check. Each VOID row changes text a line-by-line reader could take for a comment, or a comment a tool obeys.
CMD="_bmad-output/implementation-artifacts/s1/dev-91-1.md.draft"
mkdir -p "$WT/cm" "$WT/${CMD%/*}" && printf 'x = 1  # keep\n' > "$WT/cm/c.py" && printf 'def f():\n    """doc"""\n    return 1\n' > "$WT/cm/d.py" && printf 's = """a\nb"""\n' > "$WT/cm/t.py" \
  && printf 'echo a # one\n' > "$WT/cm/s.sh" && printf 'cat <<E\nbody #one\nE\n' > "$WT/cm/h.sh" && printf 'x=a\necho ${x/ #a/b}\n' > "$WT/cm/p.sh" \
  && printf 'x="open\nbody #one\n"\n' > "$WT/cm/q.sh" && printf 'x=(1 & 2)\nf() { :; }\necho a # one\ncat <<\047}\047\nbody\n' > "$WT/cm/y.sh" && printf 'puts 1 # one\n' > "$WT/cm/j.rb" && printf '# /// script\n# deps = "a"\n# ///\nx = 1\n' > "$WT/cm/b.py" && printf '# /// script\n# deps = "a"\n# ///\necho a\n' > "$WT/cm/b.sh" && printf 'draft\n' > "$WT/$CMD" \
  && gitw "$WT" add -f -- cm "$CMD" && gitw "$WT" commit -qm cm && CMP="$(n7_head)" || { echo "FIXTURE BROKEN: CM's base commit" >&2; exit 2; }
cm_row() { # cm_row <id> <HELD|VOID> <path under the worktree> <printf text, or - to delete it> <what> [new mode]
  local want
  if [ "$4" = - ]; then rm -f "$WT/$3"; else printf "$4" > "$WT/$3"; fi
  [ -z "${6:-}" ] || chmod "${6#100}" "$WT/$3" || exit 2
  [ -n "$(gitw "$WT" status --porcelain)" ] && gitw "$WT" commit -qam "$1" || { echo "FIXTURE BROKEN: $1 changes nothing" >&2; exit 2; }
  n7_run "$1" "$SCR/merge-review-shards.sh" --freeze-check "$WT" "$CMP"
  if [ "$2" = HELD ]; then want="0 FREEZE-HELD records-only $(n7_head)"; else want="1 FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $CMP and $3 (mode ${6:-100644}) is no record of sprint 1"; fi
  [ "$N7RC $(cat "$WD/n7-$1.out")" = "$want" ] && ok "$1 $5: FREEZE-$2" || bad "$1 $5: want [$want] got rc=$N7RC $(tr '\n' '|' < "$WD/n7-$1.out" | cut -c1-300)"
  gitw "$WT" reset -q --hard "$CMP" || { echo "FIXTURE BROKEN: $1's restore" >&2; exit 2; }
}
cm_row CMP1 HELD cm/c.py 'x = 1  # kept\n' 'a reworded trailing Python comment'
cm_row CMP2 VOID cm/c.py 'x = 2  # keep\n' 'a Python code token'
cm_row CMP3 VOID cm/d.py 'def f():\n    """dox"""\n    return 1\n' 'a Python docstring'
cm_row CMP4 VOID cm/c.py 'x = 1  # NOQA\n' 'a Python comment gaining a directive'
cm_row CMP5 VOID cm/t.py 's = """a  \nb"""\n' 'trailing blanks inside a triple-quoted string'
cm_row CMS1 HELD cm/s.sh 'echo a # two\n' 'a reworded trailing shell comment'
cm_row CMS2 VOID cm/h.sh 'cat <<E\nbody #two\nE\n' 'a # line in a heredoc body'
cm_row CMS3 VOID cm/p.sh 'x=a\necho ${x/ #q/b}\n' 'a # inside a parameter expansion'
cm_row CMS4 VOID cm/q.sh 'x="open\nbody #two\n"\n' 'a # inside a multi-line quoted string'
cm_row CMS5 VOID cm/y.sh 'x=(1 & 2)\nf() { :; }\necho a # two\ncat <<\047}\047\nbody\n' 'a comment beside a syntax error bash -n reports on stderr alone (its wrapped form would run)'
cm_row CMS6 VOID cm/s.sh 'echo a # ShellCheck disable=SC2086\n' 'a shell comment gaining a directive'
cm_row CMJ VOID cm/j.rb 'puts 1 # two\n' 'a # comment in any other language, in text that parses as shell'
cm_row CMM VOID cm/s.sh 'echo a # two\n' 'a reworded shell comment with a mode change' 100755
cm_row CMB1 VOID cm/b.py '# /// script\n# deps = "b"\n# ///\nx = 1\n' 'a Python edit inside a # /// block'
cm_row CMB2 VOID cm/b.sh '# /// script\n# deps = "b"\n# ///\necho a\n' 'a shell edit inside a # /// block'
cm_row CMD HELD "$CMD" - "the dev draft's deletion"
pf_back || { echo "FIXTURE BROKEN: N7's world did not return to PFB after CM" >&2; exit 2; }

# FRZ: merge-review-shards.sh --freeze-check <worktree> <pinned sha>, in the frozen worktree at the pinned sha.
#   HEAD = pinned: FREEZE-HELD. HEAD one commit past it carrying review records only: FREEZE-HELD records-only <HEAD>.
#   the same one-commit step carrying ONE non-record path (app.py): FREEZE-VOID, exit 1.
#   FZC two commits past, both review records of sprint 1: FREEZE-HELD records-only <HEAD>. twin FZA: app.py then a record: VOID naming app.py.
#   FZS one commit past adding the FZR record under docs/reviews/s2/: VOID naming it, sprint 1. twin: FZR (docs/reviews/s1/).
#   FZU a second worktree at FZR that no plan names: pinned FZP, VOID sprint unknown. twin: FZR's own worktree; pinned FZR, FREEZE-HELD.
# The plans that name $WT all sit under s1 (ng_plan, g3pl), so sprint 1 is the worktree's sprint.
n7_fz() { n7_run fz "$SCR/merge-review-shards.sh" --freeze-check "${2:-$WT}" "$1"; cp "$WD/n7-fz.out" "$WD/n7-fz.last"; }
n7_fzc() { printf '# r\n' > "$WT/$1" && gitw "$WT" add -- "$1" && gitw "$WT" commit -qm "$2"; }
FZP="$(n7_head)"
n7_fz "$FZP"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-HELD" ] \
  && ok "FRZ HEAD is the pinned sha: FREEZE-HELD, exit 0" || bad "FRZ pinned rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
n7_fzc docs/reviews/s1/frz-code-review.md records || { echo "FIXTURE BROKEN: N7's records-only commit" >&2; exit 2; }
FZR="$(n7_head)"; n7_fz "$FZP"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-HELD records-only $FZR" ] && [ "$FZR" != "$FZP" ] \
  && ok "FRZ twin: HEAD one commit past the pinned sha adding a review record only: FREEZE-HELD records-only <HEAD>, exit 0" || bad "FRZ records-only rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
FZUW="$WD/frz-unnamed"; gitw "$L" worktree add -q --detach "$FZUW" "$FZR" || { echo "FIXTURE BROKEN: N7's unnamed worktree" >&2; exit 2; }
FZUP="$(cd "$FZUW" && pwd -P)" || { echo "FIXTURE BROKEN: N7's unnamed worktree path" >&2; exit 2; }
n7_fz "$FZP" "$FZUW"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-VOID: no gate-transition plan under $L/_bmad-output/implementation-artifacts names the worktree $FZUP, so its sprint is unknown" ] \
  && ok "FZU a worktree no plan names, HEAD one record past the pin: FREEZE-VOID, its sprint unknown, exit 1" || bad "FZU rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
n7_fz "$FZR" "$FZUW"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-HELD" ] \
  && ok "FZU twin: the same unnamed worktree with HEAD the pinned sha: FREEZE-HELD, exit 0, no plan read" || bad "FZU twin rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
n7_fzc docs/reviews/s1/frz-mark.md mark || { echo "FIXTURE BROKEN: N7's mark commit" >&2; exit 2; }
FZC="$(n7_head)"; n7_fz "$FZP"
[ "$N7RC" = 0 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-HELD records-only $FZC" ] && [ "$(gitw "$WT" rev-parse HEAD~2)" = "$FZP" ] \
  && ok "FZC two commits past the pinned sha, a review record then a mark record of sprint 1: FREEZE-HELD records-only <HEAD>, exit 0" || bad "FZC rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
gitw "$WT" reset -q --hard "$FZP" && mkdir -p "$WT/docs/reviews/s2" && n7_fzc docs/reviews/s2/frz-code-review.md other || { echo "FIXTURE BROKEN: N7's s2 commit" >&2; exit 2; }
n7_fz "$FZP"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $FZP and docs/reviews/s2/frz-code-review.md (mode 100644) is no record of sprint 1" ] \
  && ok "FZS HEAD one commit past the pinned sha adding the same record under docs/reviews/s2/: FREEZE-VOID naming it, not of sprint 1, exit 1" || bad "FZS rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
gitw "$WT" reset -q --hard "$FZP" && printf 'def f():\n    return 1\n' > "$WT/app.py" && gitw "$WT" add app.py && gitw "$WT" commit -qm app || { echo "FIXTURE BROKEN: N7's app commit" >&2; exit 2; }
[ "$(gitw "$WT" rev-parse HEAD^)" = "$FZP" ] || { echo "FIXTURE BROKEN: N7's app commit is not one past the pin" >&2; exit 2; }
n7_fz "$FZP"
[ "$N7RC" = 1 ] && grep -q '^FREEZE-VOID: ' "$WD/n7-fz.out" && grep -q 'app\.py' "$WD/n7-fz.out" && ! grep -q 'FREEZE-HELD' "$WD/n7-fz.out" \
  && ok "FRZ HEAD one commit past the pinned sha adding ONE non-record path (app.py): FREEZE-VOID naming it, exit 1" || bad "FRZ void rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"
n7_fzc docs/reviews/s1/frz2-code-review.md records2 || { echo "FIXTURE BROKEN: N7's second commit" >&2; exit 2; }
n7_fz "$FZP"
[ "$N7RC" = 1 ] && [ "$(cat "$WD/n7-fz.out")" = "FREEZE-VOID: HEAD $(n7_head) is past the pinned sha $FZP and app.py (mode 100644) is no record of sprint 1" ] \
  && ok "FZA two commits past the pinned sha, app.py then a review record: FREEZE-VOID naming app.py, exit 1 (twin: FZC)" || bad "FZA rc=$N7RC: $(tr '\n' '|' < "$WD/n7-fz.out" | cut -c1-300)"

echo
sp_check
# CLI: each command-line cell of the in-process subjects (cells.decl `cli`) gave the same stdout, stderr and status as its in-process pass.
for _ipc in ge-planning gmx gmo c7a c7b sic-pass sic-fail sic-dir c5f c5p hecap m-recp m-ngm; do
  _ipv="$(cat "$IPV/$_ipc" 2> /dev/null)"
  case "$_ipv" in
    same\ rc=*) ok "CLI $_ipc: bash and in-process stdout, stderr and status agree (${_ipv#same })" ;;
    *) bad "CLI $_ipc: ${_ipv:-no comparison was recorded}" ;;
  esac
done
# The two cells of each of gate-checkpoint.sh, partition-review-diff.sh, render-brief.sh and wait-for-deliverable.sh, each with its exit.
for _ipc in gck-list:0 gck-refuse:2 prd-map:0 prd-serial:3 rbf-brief:0 rbf-refuse:2 wfd-seal:64 wfd-words:64; do
  _ipv="$(cat "$IPV/${_ipc%:*}" 2> /dev/null)"
  case "$_ipv" in
    "same rc=${_ipc#*:} "*) ok "CLI ${_ipc%:*}: bash and in-process stdout, stderr and status agree (${_ipv#same })" ;;
    *) bad "CLI ${_ipc%:*}: want exit ${_ipc#*:}, got ${_ipv:-no comparison was recorded}" ;;
  esac
done
report_end gate-transition
