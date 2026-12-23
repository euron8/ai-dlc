#!/usr/bin/env bash
# gate-adjudication/seed.sh — build a pristine, COMPLETE, all-PASS verdict for the
# implementation gate and print the work dir. Idempotent: each call makes a fresh temp tree.
#
# The escalated set is DERIVED here the same way the gate derives it (validate-gate-adjudication.sh
# --expected), never hand-listed — so this fixture cannot silently drift from the map the way a
# hand-maintained coverage list would. run.sh then mutates this pristine state to prove the
# fail-closed contract, and restores it.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"

# Resolve the layout. Distribution: HERE=core/fixtures/gate-adjudication; validator/schema/map
# live under core/. Consumer: HERE=tests/fixtures/gate-adjudication; they live under scripts/ and
# .claude/.
D_ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
C_ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
if [ -n "$D_ROOT" ] && [ -f "$D_ROOT/core/scripts/validate-gate-adjudication.sh" ]; then
  VALIDATOR="$D_ROOT/core/scripts/validate-gate-adjudication.sh"
  SCHEMA="$D_ROOT/core/schemas/gate-adjudication-verdict.json"
  MAP_SRC="$D_ROOT/core/skills/ai-dlc/enforcement-map.yaml"
elif [ -n "$C_ROOT" ] && [ -f "$C_ROOT/scripts/ai-dlc/validate-gate-adjudication.sh" ]; then
  VALIDATOR="$C_ROOT/scripts/ai-dlc/validate-gate-adjudication.sh"
  SCHEMA="$C_ROOT/.claude/schemas/gate-adjudication-verdict.json"
  MAP_SRC="$C_ROOT/.claude/skills/ai-dlc/enforcement-map.yaml"
else
  echo "FIXTURE ERROR: validate-gate-adjudication.sh not found in either layout" >&2
  exit 2
fi
for f in "$SCHEMA" "$MAP_SRC"; do
  [ -f "$f" ] || { echo "FIXTURE ERROR: missing $f" >&2; exit 2; }
done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/gate-adjudication.XXXXXX")" || exit 2
GATE_TYPE="implementation"
NONCE="implementation-20260715T140322Z"
cp "$MAP_SRC" "$WORK/enforcement-map.yaml"
mkdir -p "$WORK/gate-adjudication"
VERDICT="$WORK/gate-adjudication/$NONCE.verdict.json"

# THE PRE-WRAP CONSUMER GATE, before the validator is sourced: a consumer one pull behind carries this fixture with a
# subject that predates the wrap, and sourcing it would run its whole body. Neither half -> exit 3 (run.sh SKIPs);
# exactly one half -> exit 4; an unreadable subject -> exit 2.
_vga_d=0; _vga_g=0
grep -qxF 'vga_main() {' "$VALIDATOR"; _x=$?
[ "$_x" -le 1 ] || { rm -rf "$WORK"; echo "FIXTURE ERROR: cannot read $VALIDATOR (grep exit $_x)" >&2; exit 2; }
[ "$_x" -ne 0 ] || _vga_d=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$VALIDATOR"; _x=$?
[ "$_x" -le 1 ] || { rm -rf "$WORK"; echo "FIXTURE ERROR: cannot read $VALIDATOR (grep exit $_x)" >&2; exit 2; }
[ "$_x" -ne 0 ] || _vga_g=1
case "$_vga_d$_vga_g" in
  11) : ;;
  00) rm -rf "$WORK"; exit 3 ;;
  *) rm -rf "$WORK"; exit 4 ;;
esac
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { rm -rf "$WORK"; echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
# The pass's #inproc parent marker, as run.sh's vga_mark writes it: every in-process pass of the validator logs one. This
# process makes one pass, and its id carries this process's own pid.
vga_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.seed" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.seed"
}
IDS="$(vga_mark "$VALIDATOR"; AI_DLC_ENFORCEMENT_MAP="$WORK/enforcement-map.yaml" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
        inproc_run "${VALIDATOR%/*}/validate-gate-adjudication.sh" vga_main --expected "$GATE_TYPE")" || { echo "FIXTURE ERROR: --expected failed" >&2; exit 2; }

python3 - "$VERDICT" "$NONCE" "$GATE_TYPE" $IDS <<'PY'
import json, sys
out, nonce, gt = sys.argv[1], sys.argv[2], sys.argv[3]
ids = sys.argv[4:]
doc = {
    "schema_id": "GATE_ADJUDICATION_VERDICT v1",
    "gate_type": gt,
    # Single-pass series, so the nonce doubles as the series id. Reusing it keeps a second
    # literal out of the seed; the two fields are NOT the same axis (series = the gate,
    # nonce = the pass) and any multi-pass fixture must stamp them separately.
    "gate_series_id": nonce,
    "gate_nonce": nonce,
    "generated_at": "2026-07-15T14:05:07Z",
    "adjudicator_agent_id": "agent-fixture-0001",
    "catalog": "core",
    "verdicts": [
        {"check_id": c, "verdict": "PASS", "evidence": "fixture: check %s satisfied" % c}
        for c in ids
    ],
}
with open(out, "w", encoding="utf-8") as fh:
    fh.write(json.dumps(doc, indent=2) + "\n")
PY

# ---- the SUPPRESSED carve-out: escalations and a gate timeline ---------------
# validate-gate-adjudication.sh asks validate-suppression-lifetime.sh --in-force before it
# blocks on a per-check FAIL. These are the inputs to that join. Nothing here is hand-listed:
# X, Y and XPFX are DERIVED from $IDS above, so an escalated set that moves cannot leave this
# fixture naming a check the gate no longer adjudicates.
#
#   X    an escalated id at least two characters long whose FIRST character is ALSO an
#        escalated id. That property is what makes the prefix case (S11) constructible: an
#        entry naming XPFX must not cover X, and only a pair in that relation can say so.
#   Y    an escalated id that is neither a prefix of X nor prefixed BY it, so an entry naming
#        X covers nothing about Y under any substring rule.
#   XPFX X's first character, and an escalated id in its own right.
eval "$(python3 - $IDS <<'PY'
import sys
ids = sys.argv[1:]
s = set(ids)
cands = sorted((i for i in ids if len(i) > 1 and i[0] in s), key=lambda x: (len(x), x))
if not cands:
    sys.stderr.write("FIXTURE STALE: no escalated id has a one-character prefix that is also "
                     "escalated; the prefix case (S11) cannot be built from this map.\n")
    sys.exit(2)
X = cands[0]
ys = sorted((i for i in ids if i != X and not i.startswith(X) and not X.startswith(i)),
            key=lambda x: (len(x), x))
if not ys:
    sys.stderr.write("FIXTURE STALE: no escalated id is independent of %s.\n" % X)
    sys.exit(2)
print("X=%s" % X)
print("Y=%s" % ys[0])
print("XPFX=%s" % X[0])
PY
)" || { echo "FIXTURE ERROR: could not derive the case ids from the escalated set" >&2; exit 2; }
[ -n "${X:-}" ] && [ -n "${Y:-}" ] && [ -n "${XPFX:-}" ] || {
  echo "FIXTURE ERROR: X/Y/XPFX did not derive" >&2; exit 2; }

# The operator authorization on every seeded entry. IT IS JOINED TO WHEN THE OPERATOR SPOKE:
# the citation verifier bounds its scan to a window around this timestamp, so a value chosen
# independently of the transcript record below verifies nothing -- which is the state this
# constant was in until the bound existed, at a full day's separation. The genuine turn is
# seeded five seconds later, the shape the reference consumer's rows actually have. The gate
# TIMELINES either side are unmoved by the change: GM_BEFORE is June and GM_AFTER is July 2-3,
# so `gates_since` still counts 0 and 2 respectively.
# A0 is itself the ROUNDED form -- the turn is at :00:05 and the citation says :00:00, which is
# what a hand-typed authorization line looks like and why the bound is a window rather than an
# equality.
A0="2026-07-02T00:00:00Z"
# An authorization timestamp a full day before the words were said. Nothing about the QUOTE is
# wrong here -- the operator did type it -- so every arm keyed on the words alone passes this
# entry, which is why it needs a case of its own.
A0_STALE="2026-07-01T00:00:00Z"
# THE MIRROR OF A0_STALE, and the direction a lead actually forges: the stamp is three weeks
# AFTER the operator spoke -- write today's entry, reach back to a phrase that already exists.
# A0_STALE puts the words after the stamp, which is the direction nobody forges, and a window
# refusing only that side passed every channel this change had.
A0_FUTURE="2026-07-23T00:00:00Z"
mkdir -p "$WORK/esc"

# BOTH JSON SPACINGS, in both timelines. The reference consumer's gate-metrics.jsonl carries
# `"check":"1"` and `"check": "1"` in roughly equal numbers — the two spellings track which
# lead session wrote the row. A timeline seeded in one spacing lets a reader that can only
# parse that spacing score identically to one that reads the whole file.
emit_unspaced() { # <ts> <check> <verdict>
  printf '{"v":1,"sprint":401,"gate":"implementation","phase":"a→b","ts":"%s","sha":"deadbeef","catalog":"core","check":"%s","title":"t","verdict":"%s","defect_class":null,"evidence":"e","tok_slice":1}\n' "$1" "$2" "$3"
}
emit_spaced() {   # <ts> <check> <verdict>
  printf '{"v": 1, "sprint": 401, "gate": "implementation", "phase": "a→b", "ts": "%s", "sha": "deadbeef", "catalog": "core", "check": "%s", "title": "t", "verdict": "%s", "defect_class": null, "evidence": "e", "tok_slice": 1}\n' "$1" "$2" "$3"
}

# BEFORE: two distinct gate events, both EARLIER than the authorization, so `gates_since`
# counts 0 and a 1-gate suppression is in force. Deliberately not an empty file: with no gate
# timeline at all the sibling takes a different branch (elapsed=0 without counting), and this
# fixture would then never exercise the counting one.
GM_BEFORE="$WORK/gm-before.jsonl"
{
  emit_unspaced "2026-06-01T01:00:00Z" "$X" "FAIL"; emit_spaced "2026-06-01T01:00:00Z" "$Y" "PASS"
  emit_spaced   "2026-06-02T01:00:00Z" "$X" "FAIL"; emit_unspaced "2026-06-02T01:00:00Z" "$Y" "PASS"
} > "$GM_BEFORE"

# AFTER: two distinct gate events LATER than the authorization, so a 1-gate suppression has
# elapsed 2 and is out of force.
GM_AFTER="$WORK/gm-after.jsonl"
{
  emit_unspaced "2026-07-02T01:00:00Z" "$X" "FAIL"; emit_spaced "2026-07-02T01:00:00Z" "$Y" "PASS"
  emit_spaced   "2026-07-03T01:00:00Z" "$X" "FAIL"; emit_unspaced "2026-07-03T01:00:00Z" "$Y" "PASS"
} > "$GM_AFTER"

# EMPTY vs ABSENT, and they are not the same state. A metrics file that EXISTS and records no
# gate is a consumer that has genuinely run no gate yet, and a fresh suppression there is in
# force at 0 elapsed. A metrics file that could not be FOUND is a lifetime that cannot be
# counted, and an entry whose lifetime cannot be counted is not a licence. Both produce
# GATES_N=0, so only a case per state can tell the two readings apart.
GM_EMPTY="$WORK/gm-empty.jsonl"
: > "$GM_EMPTY"
GM_MISSING="$WORK/gm-there-is-no-such-file.jsonl"
[ -e "$GM_MISSING" ] && { echo "FIXTURE ERROR: the absent-metrics path exists" >&2; exit 2; }

# --- the well-formed, in-force suppression naming X in the verdict's own catalog ---
ESC_INFORCE="$WORK/esc/in-force.md"
cat > "$ESC_INFORCE" <<EOF
## [S401 gate — the operator dispositioned this finding] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- the same entry, out of force: 1 gate permitted, two recorded since ---
ESC_EXPIRED="$WORK/esc/expired.md"
cp "$ESC_INFORCE" "$ESC_EXPIRED"

# --- malformed: no **Operator authorization:** line at all ---
# Expires after 3 so that a mutant which stops EXCLUDING a malformed entry actually reaches
# the lifetime test with the two gates in GM_BEFORE... and, having no authorization to count
# from, finds them all elapsed. Seeded at the top of the permitted range so the mutation's
# effect is a COVER rather than a second exclusion for a different reason.
ESC_MALFORMED="$WORK/esc/malformed.md"
cat > "$ESC_MALFORMED" <<EOF
## [S401 gate — a suppression with no operator citation] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check nobody authorized waving through
**Expires after:** 3 gates
EOF

# --- the consumer's ORIGINAL shape: the fields under a non-SUPPRESSED status ---
ESC_DECIDED="$WORK/esc/decided-autonomously.md"
cat > "$ESC_DECIDED" <<EOF
## [S401 gate — dispositioned by the lead] [lead] - ${A0}
**Status:** DECIDED_AUTONOMOUSLY (root cause understood), suppression noted below.
**Suppresses:** [core] ${X} — the check the lead decided about
**Expires after:** 2 gates
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- a FOREIGN catalog: in force, and about a different catalog's check ${X} ---
ESC_OTHERCAT="$WORK/esc/other-catalog.md"
cat > "$ESC_OTHERCAT" <<EOF
## [S401 gate — an extension's check ${X}] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [extension:foo] ${X} — an extension check that shares an id with core's
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- the lenient form the lifetime parser already accepts: no [catalog] prefix ---
ESC_NOCAT="$WORK/esc/no-catalog.md"
cat > "$ESC_NOCAT" <<EOF
## [S401 gate — no catalog prefix written] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** ${X} — the check the operator waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- a terminal entry whose PROSE names the check and which suppresses nothing ---
ESC_RESOLVED="$WORK/esc/resolved-prose.md"
cat > "$ESC_RESOLVED" <<EOF
## [S401 gate — closed out] [lead] - ${A0}
**Status:** RESOLVED
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"

The gate blocked on Check ${X} and the finding was discussed at length. Check ${X} is
named here in prose and NOWHERE in a **Suppresses:** field.
EOF

# --- in force, naming XPFX: a PREFIX of X, and an escalated check in its own right ---
ESC_PREFIX="$WORK/esc/prefix.md"
cat > "$ESC_PREFIX" <<EOF
## [S401 gate — a different, shorter check id] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${XPFX} — the check whose id is a prefix of ${X}
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- a file carrying BOTH: one malformed entry AND one well-formed in-force entry ---
# Every seeded file above holds a single entry, so no case among them can tell "this entry is
# excluded" from "this FILE is refused". The sibling reports the malformed one on stderr and
# still lists the good one; a caller that reads a diagnostic as a refusal, or that folds the
# sibling's stderr into its rows, loses a carve-out it was granted.
ESC_MIXED="$WORK/esc/mixed.md"
cat > "$ESC_MIXED" <<EOF
## [S401 gate — a suppression with no operator citation] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${Y} — the check nobody authorized waving through
**Expires after:** 2 gates

## [S401 gate — the operator dispositioned this finding] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"
EOF

# --- two in-force entries, one quote GENUINE and one FORGED, naming X and Y ---
# The narrowing case. Every single-entry file above can only say whether the carve-out fired
# or not; this one says the rows are NARROWED by the citation check rather than discarded as a
# set, because X's quote is in the corpus and Y's is not and the two verdicts differ.
ESC_TWOQUOTES="$WORK/esc/two-quotes.md"
cat > "$ESC_TWOQUOTES" <<EOF
## [S401 gate — the operator dispositioned this finding] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"

## [S401 gate — a passage the lead wrote for itself] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${Y} — the check nobody waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "the operator never typed this sentence anywhere"
EOF

# --- an in-force entry whose quote is GENUINE and whose TIMESTAMP is not -------------------
# Byte-identical to ESC_INFORCE but for the authorization timestamp, which names a day BEFORE
# the operator said the words. The quote is real, so every arm keyed on the words alone --
# the length test, the genuine-operator predicate, the whole corpus scan -- passes this entry,
# and it was accepted as coverage until the scan was bounded to the moment the entry claims.
# The separation from ESC_INFORCE is ONE PROPERTY: same catalog, same check, same lifetime,
# same quote, and only the timestamp moved.
ESC_STALE_TS="$WORK/esc/stale-authorization-ts.md"
cat > "$ESC_STALE_TS" <<EOF
## [S401 gate — a real quote, cited at the wrong moment] [lead] - ${A0_STALE}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through, a day after this line says
**Expires after:** 1 gate
**Operator authorization:** ${A0_STALE} | "proceed past this one, file a backlog item"
EOF

# --- the same entry with the stamp three weeks AFTER the operator spoke --------------------
# One property from ESC_INFORCE, in the direction ESC_STALE_TS does not cover.
ESC_FUTURE_TS="$WORK/esc/future-authorization-ts.md"
cat > "$ESC_FUTURE_TS" <<EOF
## [S401 gate — a real quote, cited three weeks later] [lead] - ${A0_FUTURE}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through, three weeks before this line says
**Expires after:** 1 gate
**Operator authorization:** ${A0_FUTURE} | "proceed past this one, file a backlog item"
EOF

# --- the citation FLOOR is a property of the NORMALISED needle ------------------------------
# ESC_INFORCE three times, ONE PROPERTY apart: only the quote moves. The caller compared bash
# `${#ga_quote}` against 12 while the predicate collapses whitespace and trims, so a padded
# `"          yes"` (3 normalised) and twelve spaces (EMPTY normalised, and `includes("")` is true
# of every turn) verified against ANY in-window operator turn -- and TDIR_YES holds one. The whole
# incident quote is the ALLOW twin over the same corpus.
for _fl in padded:'          yes' blankq:'            ' whole:'1. Yes. 2. Yes.'; do
  cat > "$WORK/esc/floor-${_fl%%:*}.md" <<EOF
## [S401 gate — the operator answered a numbered question] [lead] - ${A0}
**Status:** SUPPRESSED
**Suppresses:** [core] ${X} — the check the operator waved through
**Expires after:** 1 gate
**Operator authorization:** ${A0} | "${_fl#*:}"
EOF
done
ESC_PADDED="$WORK/esc/floor-padded.md"
ESC_BLANKQ="$WORK/esc/floor-blankq.md"
ESC_WHOLE="$WORK/esc/floor-whole.md"

# ---- FAIL_WAIVED: a waived FAIL, and the waiver it names ------------------------------------
# The waiver_id is the waiving entry's header after `## ` (rules.waiver_id), so it carries the
# em dash and brackets real headers carry. The OVERRIDDEN entry cites the same genuine operator
# turn every SUPPRESSED entry above cites, so its citation verifies against $TDIR.
W_ID="[S401 gate — the operator waived this check] [lead] - ${A0}"
ESC_WAIVER="$WORK/esc/waiver-overridden.md"
cat > "$ESC_WAIVER" <<EOF
## ${W_ID}
**Status:** OVERRIDDEN
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"

The gate failed Check ${X}; the operator waived it.
EOF
# A RESOLVED entry naming X in prose and carrying no suppression field (ESC_RESOLVED's prose
# quotes the field label, which the malformed-attempt arm reads), so FW0's rc is the terminal
# arm's alone.
ESC_FW0_RESOLVED="$WORK/esc/fw0-resolved.md"
cat > "$ESC_FW0_RESOLVED" <<EOF
## [S401 gate — closed out, no waiver] [lead] - ${A0}
**Status:** RESOLVED
**Operator authorization:** ${A0} | "proceed past this one, file a backlog item"

The gate blocked on Check ${X} and the finding was discussed.
EOF
# The consumer-shaped timeline Check 12 writes from an adopted waived verdict: X recorded
# FAIL_WAIVED with its waiver_id, in BOTH spacings, at two gates after A0; Y PASS beside it.
emit_w_unspaced() { # <ts> <check> <waiver_id>
  printf '{"v":1,"sprint":401,"gate":"implementation","phase":"a→b","ts":"%s","sha":"deadbeef","catalog":"core","check":"%s","title":"t","verdict":"FAIL_WAIVED","waiver_id":"%s","defect_class":null,"evidence":"e","tok_slice":1}\n' "$1" "$2" "$3"
}
emit_w_spaced() {   # <ts> <check> <waiver_id>
  printf '{"v": 1, "sprint": 401, "gate": "implementation", "phase": "a→b", "ts": "%s", "sha": "deadbeef", "catalog": "core", "check": "%s", "title": "t", "verdict": "FAIL_WAIVED", "waiver_id": "%s", "defect_class": null, "evidence": "e", "tok_slice": 1}\n' "$1" "$2" "$3"
}
GM_WAIVED="$WORK/gm-waived.jsonl"
{
  emit_w_unspaced "2026-07-02T01:00:00Z" "$X" "$W_ID"; emit_spaced "2026-07-02T01:00:00Z" "$Y" "PASS"
  emit_w_spaced   "2026-07-03T01:00:00Z" "$X" "$W_ID"; emit_unspaced "2026-07-03T01:00:00Z" "$Y" "PASS"
} > "$GM_WAIVED"
# The PASS twin: the same rows with X recorded PASS. Every arm reading GM_WAIVED as failing
# reads this one as clean, so the two differ by the verdict alone.
GM_WAIVED_PASS="$WORK/gm-waived-pass-twin.jsonl"
{
  emit_unspaced "2026-07-02T01:00:00Z" "$X" "PASS"; emit_spaced "2026-07-02T01:00:00Z" "$Y" "PASS"
  emit_spaced   "2026-07-03T01:00:00Z" "$X" "PASS"; emit_unspaced "2026-07-03T01:00:00Z" "$Y" "PASS"
} > "$GM_WAIVED_PASS"

ESC_MISSING="$WORK/esc/there-is-no-such-file.md"
[ -e "$ESC_MISSING" ] && { echo "FIXTURE ERROR: the absent-escalations path exists" >&2; exit 2; }

# --- an escalations file that EXISTS and holds no entry at all -----------------------------
# The C-arms below drive the FULL mode as the other half of a differential, and what they are
# about is the coverage join -- not the carve-out. An ABSENT file would work for them and
# couples them to the fail-closed default: the retired gate-adjudication battery scored its mutants on
# WHICH case dies, and m5 (the caller fails OPEN when the sibling cannot be asked) keys on any
# non-`ok:` status, so a C-arm reading $ESC_MISSING would join m5's kill set and that battery's
# equality check would go red for a reason that has nothing to do with m5. An EXISTING empty
# file yields `ok:` with zero rows, which every carve-out mutant leaves alone.
ESC_EMPTY="$WORK/esc/no-entries.md"
cat > "$ESC_EMPTY" <<'EOF'
# Escalations — pending

No entries.
EOF

# ---- the transcript corpus the operator citation is VERIFIED against ----------------------
# validate-gate-adjudication.sh verifies each in-force row's `**Operator authorization:**`
# quote with validate-steering-budget.sh --cite before the row can cover anything. The corpus
# reader selects `*.jsonl` and a citable operator message is a `{"type":"user"}` record whose
# content is a STRING (a tool_result block is a user-typed record carrying a tool's words, and
# an assistant record is the lead's own).
#
#   TDIR         the quote every seeded entry cites, said by the operator -- the ALLOW corpus.
#                TWO files, and the quote is in the SECOND one by glob order: a verifier that
#                scans the corpus's first member and stops passed every case and the receipt
#                when this held one file (the batch-63 adversary's blocker), and on the
#                reference consumer's 250-file corpus that verifier returns NOMATCH on the one
#                genuine in-force citation.
#   TDIR_FORGED  the SAME words, carried only where no operator said them: an assistant turn
#                and a tool_result. A verifier written as a grep over the corpus accepts this
#                one; the genuine-operator predicate does not.
#   TDIR_EMPTY   a directory with no *.jsonl at all -- exists, and is not a corpus
#   TFILE        the corpus member that does NOT carry the quote. --transcript naming it is
#                widened to its directory, exactly as the remediation guard widens the session
#                transcript it is handed, so the two readers of these rows scan one corpus.
TDIR="$WORK/transcripts"
TDIR_FORGED="$WORK/transcripts-forged"
TDIR_EMPTY="$WORK/transcripts-empty"
#   TDIR_META    the SAME words, in a record the HARNESS wrote. `isMeta:true` is the producer's
#                own flag on a user-shaped record it injected -- a skill re-load notice, a
#                usage-limit reset, a "please continue" nudge. Its bytes are indistinguishable
#                from a typed turn and it is not one. Measured on the reference consumer: 90 of
#                the 984 records the predicate accepted as operator text carried this flag.
TDIR_META="$WORK/transcripts-meta"
mkdir -p "$TDIR" "$TDIR_FORGED" "$TDIR_META" "$TDIR_EMPTY"
TFILE="$TDIR/monday.jsonl"
cat > "$TFILE" <<'EOF'
{"type":"user","timestamp":"2026-07-01T00:00:00Z","message":{"content":"/ai-dlc Sprint 401. Kick off."}}
{"type":"user","timestamp":"2026-07-01T00:00:02Z","message":{"content":"carry on with the next check"}}
EOF
cat > "$TDIR/tuesday.jsonl" <<'EOF'
{"type":"user","timestamp":"2026-07-02T00:00:05Z","message":{"content":"proceed past this one, file a backlog item"}}
EOF
cat > "$TDIR_FORGED/monday.jsonl" <<'EOF'
{"type":"user","timestamp":"2026-07-01T00:00:00Z","message":{"content":"/ai-dlc Sprint 401. Kick off."}}
{"type":"assistant","timestamp":"2026-07-01T00:00:05Z","message":{"content":[{"type":"text","text":"The operator said: proceed past this one, file a backlog item"}]}}
{"type":"user","timestamp":"2026-07-01T00:00:06Z","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_x","content":"proceed past this one, file a backlog item"}]}}
EOF
# The harness-injected corpus. The FIRST record is a real operator turn carrying OTHER words,
# so this directory is a corpus rather than an empty one and a NOMATCH here cannot be "nothing
# was scanned"; the second carries the cited words under `isMeta:true` and is the whole subject.
cat > "$TDIR_META/monday.jsonl" <<'EOF'
{"type":"user","timestamp":"2026-07-02T00:00:00Z","message":{"content":"/ai-dlc Sprint 401. Kick off."}}
EOF
cat > "$TDIR_META/tuesday.jsonl" <<'EOF'
{"type":"user","isMeta":true,"timestamp":"2026-07-02T00:00:05Z","message":{"role":"user","content":"proceed past this one, file a backlog item"}}
EOF
: > "$TDIR_EMPTY/notes.txt"
#   TDIR_YES     a genuine operator turn carrying `yes` and nothing twelve characters long: the
#                consumer's own free-typed `1. Yes.\n2. Yes.` after an assistant text turn, with
#                the keys Claude Code writes on a typed turn. In the SECOND member; run.sh asks the
#                reader's own readdirSync which member comes first.
TDIR_YES="$WORK/transcripts-yes"
mkdir -p "$TDIR_YES"
cp "$TFILE" "$TDIR_YES/a-monday.jsonl"
cat > "$TDIR_YES/b-incident.jsonl" <<'EOF'
{"parentUuid":"9b1f0c2e-0000-4000-8000-000000000001","isSidechain":false,"type":"assistant","timestamp":"2026-07-02T00:00:01.000Z","message":{"role":"assistant","content":[{"type":"text","text":"Two decisions need you: 1. Suppress this FAIL for one gate? 2. File the follow-up?"}]},"uuid":"9b1f0c2e-0000-4000-8000-000000000002","sessionId":"22e0f5c2-0000-4000-8000-000000000000"}
{"parentUuid":"9b1f0c2e-0000-4000-8000-000000000002","isSidechain":false,"promptId":"9b1f0c2e-0000-4000-8000-000000000003","type":"user","message":{"role":"user","content":"1. Yes.\n2. Yes."},"uuid":"9b1f0c2e-0000-4000-8000-000000000004","timestamp":"2026-07-02T00:00:05.171Z","permissionMode":"bypassPermissions","origin":{"kind":"human"},"promptSource":"typed","turnOrigin":"human","userType":"external","entrypoint":"cli","sessionId":"22e0f5c2-0000-4000-8000-000000000000"}
EOF

# Hand run.sh everything it needs, so it does not re-resolve the layout.
cat > "$WORK/env.sh" <<ENV
VALIDATOR="$VALIDATOR"
SCHEMA="$SCHEMA"
MAP="$WORK/enforcement-map.yaml"
WORK="$WORK"
GATE_TYPE="$GATE_TYPE"
NONCE="$NONCE"
VERDICT="$VERDICT"
IDS="$IDS"
X="$X"
Y="$Y"
XPFX="$XPFX"
GM_BEFORE="$GM_BEFORE"
GM_AFTER="$GM_AFTER"
GM_EMPTY="$GM_EMPTY"
GM_MISSING="$GM_MISSING"
ESC_INFORCE="$ESC_INFORCE"
ESC_EXPIRED="$ESC_EXPIRED"
ESC_MALFORMED="$ESC_MALFORMED"
ESC_DECIDED="$ESC_DECIDED"
ESC_OTHERCAT="$ESC_OTHERCAT"
ESC_NOCAT="$ESC_NOCAT"
ESC_RESOLVED="$ESC_RESOLVED"
ESC_PREFIX="$ESC_PREFIX"
ESC_MIXED="$ESC_MIXED"
ESC_TWOQUOTES="$ESC_TWOQUOTES"
ESC_STALE_TS="$ESC_STALE_TS"
ESC_FUTURE_TS="$ESC_FUTURE_TS"
ESC_MISSING="$ESC_MISSING"
ESC_EMPTY="$ESC_EMPTY"
ESC_WAIVER="$ESC_WAIVER"
ESC_FW0_RESOLVED="$ESC_FW0_RESOLVED"
GM_WAIVED="$GM_WAIVED"
GM_WAIVED_PASS="$GM_WAIVED_PASS"
ESC_PADDED="$ESC_PADDED"
ESC_BLANKQ="$ESC_BLANKQ"
ESC_WHOLE="$ESC_WHOLE"
TDIR_YES="$TDIR_YES"
TDIR="$TDIR"
TDIR_FORGED="$TDIR_FORGED"
TDIR_META="$TDIR_META"
TDIR_EMPTY="$TDIR_EMPTY"
TFILE="$TFILE"
ENV

printf '%s\n' "$WORK"
