#!/usr/bin/env bash
# check-22-spawn-ledger — Check 22's mechanical arms.
#
# WHAT THIS EXISTS TO CATCH. gate-validation.md Check 22 published three field comparisons
# per spawn-ledger row — `model_bound` against `aiDlcRoles.<role>.model`,
# `role_contract_cited` true, `role_file_readable` not false — and its enforcement-map row
# carried `enforcer: []`, so a teammate performed all three by reading a paragraph at every
# implementation-phase gate. `validate-spawn-ledger.sh` is now their single home. (A row
# carrying `tier_pinned` is now judged against the pin in force at its dispatch -- the
# T-series at the end.) The
# comparison itself was never new: `ai-dlc-dispatch-guard.sh` already made it at PreToolUse
# (it is where `model_bound` gets its value) in a copy no gate could reach, so `pin_key()`
# and `matches_pin()` are shared byte-identically and I56 binds them —
# `enforcement-map-sites` assertion 31 proves that binding fires; this file proves the
# validator does.
#
# EVERY ARM IS ASSERTED ON ITS OWN WORDING AND HAS ITS OWN SCENARIO FILE. Four of the arms
# below exit 1 and would all match a grep for "FAIL", so each asserts its own token.
#
# PRE-LEDGER IS ITS OWN EXIT CODE and gets its own arm. "No violation found" and "no row was
# ever examined" are different facts, and a reader that cannot tell them apart passes
# vacuously on exactly the sprint where the mechanism was missing.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

# Both layouts, never by hop count (I33): core/scripts upstream, scripts/ai-dlc in a consumer.
if   [ -n "$ROOT" ] && [ -f "$ROOT/core/scripts/validate-spawn-ledger.sh" ]; then
  VSL="$ROOT/core/scripts/validate-spawn-ledger.sh"
elif [ -n "$ROOT" ] && [ -f "$ROOT/scripts/ai-dlc/validate-spawn-ledger.sh" ]; then
  VSL="$ROOT/scripts/ai-dlc/validate-spawn-ledger.sh"
else
  echo "FIXTURE ERROR: validate-spawn-ledger.sh not found in either layout" >&2
  exit 2
fi
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq not on PATH" >&2; exit 2; }
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

WORK="$(mktemp -d)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# THE SUBJECT IS DRIVEN IN PROCESS (BL-878). A present subject with neither its `<p>_main() {` line nor the column-0 source
# guard predates the wrap, and sourcing it would run its whole body: SKIP on a consumer, FIXTURE BROKEN in the
# distribution (fx_skip_exit). Exactly one half is a respelled subject this fixture cannot drive, which FAILS.
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
wrap_halves() { # wrap_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_vh="$(wrap_halves "$VSL" vsl_main)" || exit 2
case "$_vh" in
  11) : ;;
  00) echo "SKIP: check-22-spawn-ledger: $VSL predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$VSL carries one half of the in-process wrap (vsl_main line, column-0 source guard: $_vh) -- a respelled subject this fixture cannot drive"
     report_end check-22-spawn-ledger ;;
esac
# Consumed only past the gate: a SKIP above prints no consumed line, so the runner records PENDING, never a pass.
echo "HERMETIC-CONSUMED core/scripts/validate-spawn-ledger.sh"
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
# vsl <script> [args...]: the answer `bash <script> <args>` gives, in process. inproc_run's own exits (125 a redefined
# function, 126 a source that failed, 127 no such entry) are the harness failing, never a verdict: each leaves a line in
# $WORK/.broken, a file because every call but the evals sits in a subshell, and the fixture ends FIXTURE BROKEN on it.
vsl() {
  local r
  inproc_run "$1" vsl_main "${@:2}"; r=$?
  case "$r" in 125|126|127) echo "vsl ${*:2} -> exit $r" >> "$WORK/.broken" ;; esac
  return "$r"
}
echo "check-22-spawn-ledger:"

# --- the consumer config every arm resolves its pin against --------------------
# `dev` pins the key `sonnet`, `protected-path-editor` pins `opus`, and `tea` is a party
# persona with an effort and NO model — a legitimate no-pin role, not a finding.
cat > "$WORK/settings.json" <<'JSON'
{
  "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRoles": {
    "dev": { "model": "sonnet", "effort": "high" },
    "protected-path-editor": { "model": "opus" },
    "adversary": { "model": "opus" },
    "tea": { "effort": "medium" }
  }
}
JSON
chmod 000 "$WORK/unreadable.json" 2>/dev/null || :
printf '{}\n' > "$WORK/unreadable.json"
chmod 000 "$WORK/unreadable.json"

# A READABLE settings.json that has simply lost its role block — the key renamed, or the block
# dropped in a merge. `pin_key` returns empty for every role, so Rule 19(a) is compared zero
# times, and the readability refusal above cannot see this because the file reads fine.
cat > "$WORK/norolepins.json" <<'JSON'
{
  "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRolesXX": { "dev": { "model": "sonnet", "effort": "high" } }
}
JSON

row() { # role bound requested cited readable name
  jq -nc --arg r "$1" --arg b "$2" --arg q "$3" --argjson c "$4" --argjson k "$5" --arg n "$6" \
    '{v:1, sprint:900, name:$n, role:$r,
      model_bound:$b,
      model_requested:(if $q == "" then null else $q end),
      role_contract_cited:$c, role_file_readable:$k}'
}

# ONE SCENARIO FILE PER ARM. Every field is populated except where the arm's own subject is
# an absent one, so a change to the field mapping moves the F arm and nothing else.
row dev sonnet sonnet true true dev-clean                          > "$WORK/clean.jsonl"
row tea inherit inherit true true tea-party                       >> "$WORK/clean.jsonl"
row dev sonnet sonnet true false dev-norolefile                    > "$WORK/unreadable.jsonl"
row dev sonnet sonnet false true dev-nocite                        > "$WORK/uncited.jsonl"
row dev opus opus true true dev-wrongtier                          > "$WORK/mismatch.jsonl"
row protected-path-editor 'claude-opus-5[1m]' 'claude-opus-5[1m]' true true ppe-fullstring > "$WORK/tolerance.jsonl"
row dev sonnet opus true true dev-corrected                        > "$WORK/corrected.jsonl"
row dev sonnet '' true true dev-norequest                          > "$WORK/nullfield.jsonl"
jq -nc '{v:1,sprint:899,name:"dev-lastsprint",role:"dev",model_bound:"sonnet",model_requested:"sonnet",role_contract_cited:true,role_file_readable:true}' \
                                                                   > "$WORK/othersprint.jsonl"
# A crashed or concurrent append: a full row, then a truncated one. `jq -s` fails on the
# whole file, and reporting zero rows for it would route to PRE-LEDGER — "the guard was not
# installed yet" — for a file that is full of rows.
{ row dev sonnet sonnet true true dev-ok; printf '{"v":1,"sprint":900,"name":"dev-tr\n'; } > "$WORK/corrupt.jsonl"

# --- Rule 19 SCOPE. The dispatch guard derives `role` from `subagent_type` when the prompt
# cited no role file, and that accepts any lowercase agent type — so the harness's own
# built-in types land here carrying no contract and no role file, which are two violations
# each for a dispatch Rule 19 does not bind. The offender sits BESIDE a clean in-scope row
# in the SAME run: a near-miss in a separate run can only ask whether the filter fires at
# all, never whether it fires on the right rows.
# `model_requested` populated on purpose: a null field here would shift every later column,
# including the schema marker, so the skipped row would read as one the guard did not write.
row general-purpose inherit inherit false false gp-utility            > "$WORK/outscope.jsonl"
row dev sonnet sonnet true true dev-beside-gp                        >> "$WORK/outscope.jsonl"
# The disjunct that keeps the filter from being a disarm: this dispatch CITED a role
# contract, so it is judged whatever settings.json declares — and it is the input that keeps
# the fail-closed role_file_readable arm reachable for an undeclared role.
# Every field populated: the assertion is on the row being EXAMINED rather than on any
# violation, so it does not ride on the null-field or the fail-closed arm.
row general-purpose sonnet sonnet true true gp-cited                  > "$WORK/outscope-cited.jsonl"
# A DECLARED role outside Check 22's five gate-trigger roles. Narrowing the script to those
# five acquits this row; measured on the reference consumer, that narrowing dropped 23 of
# the 25 true findings.
#
# **UNCITED ON PURPOSE.** Spelled `cited=true` it would reach the loop through the CITED
# disjunct and assert nothing about the declaration it exists to test. Uncited, the
# DECLARATION is the only thing keeping it in scope. Its asserted violation stays the TIER
# MISMATCH rather than the missing citation, so the two arms stay independent.
row adversary sonnet sonnet false true adv-wrongtier                  > "$WORK/declared-nonfive.jsonl"
# Every in-sprint row out of scope. Nothing was compared, so this must not read as a pass.
row general-purpose inherit '' false false gp-only                    > "$WORK/allout.jsonl"
# THE SHAPE THE SCOPE FILTER CANNOT SEE BY ROLE. A real team role dispatched through the
# harness's generic agent type records `role: general-purpose`, so the role field carries the
# agent type and the violation at once. 18 of the 49 rows the filter skips on the reference
# consumer are this. The dispatch NAME is the only surviving signal.
row general-purpose inherit '' false false dev-story-1                > "$WORK/suspect.jsonl"
row dev sonnet sonnet true true dev-beside-suspect                   >> "$WORK/suspect.jsonl"
# THE NEAR-MISS SITS BESIDE THE OFFENDER, IN THE SAME RUN. `devops-audit` shares a prefix with
# the declared role `dev` and is not it; the match needs the role to be the whole name or to be
# followed by a dash. A second clean run could only ask whether the NOTE fires at all, never
# whether it fires on the right names.
row general-purpose inherit '' false false devops-audit             >> "$WORK/suspect.jsonl"
# Two skipped rows of the SAME role, so the COUNTS list has to de-duplicate more than its
# first element.
row general-purpose inherit '' false false gp-1                       > "$WORK/dupes.jsonl"
row fork inherit '' false false fk-1                                 >> "$WORK/dupes.jsonl"
row general-purpose inherit '' false false gp-2                      >> "$WORK/dupes.jsonl"
row dev sonnet sonnet true true dev-beside-dupes                     >> "$WORK/dupes.jsonl"

# battery <script> -> space-separated tokens, one per arm.
battery() {
  local S="$1" out rc t=""
  run() { out="$( vsl "$S" --ledger "$WORK/$1" --sprint 900 --settings "$WORK/${2:-settings.json}" 2>&1 )"; rc=$?; }

  run clean.jsonl
  if [ "$rc" -eq 0 ] && grep -q 'OK: all 2 S900 spawn row' <<<"$out"; then t="C:ok"; else t="C:$rc"; fi

  run unreadable.jsonl
  if [ "$rc" -eq 1 ] && grep -q 'role_file_readable=false' <<<"$out"; then t="$t R:named"; else t="$t R:$rc"; fi

  run uncited.jsonl
  if [ "$rc" -eq 1 ] && grep -q 'role_contract_cited=false' <<<"$out"; then t="$t B:named"; else t="$t B:$rc"; fi

  run mismatch.jsonl
  if [ "$rc" -eq 1 ] && grep -q 'Rule 19(a) tier' <<<"$out"; then t="$t M:named"; else t="$t M:$rc"; fi

  run tolerance.jsonl
  if [ "$rc" -eq 0 ]; then t="$t T:ok"; else t="$t T:$rc"; fi

  run othersprint.jsonl
  if [ "$rc" -eq 3 ] && grep -q 'PRE-LEDGER' <<<"$out"; then t="$t P:preledger"; else t="$t P:$rc"; fi

  run corrected.jsonl
  if [ "$rc" -eq 0 ] && grep -q '^NOTE: \[dev-corrected\]' <<<"$out"; then t="$t N:noted"; else t="$t N:$rc"; fi

  run nullfield.jsonl
  if [ "$rc" -eq 0 ] && ! grep -q '^NOTE:' <<<"$out"; then t="$t F:aligned"; else t="$t F:misread"; fi

  run clean.jsonl unreadable.json
  if [ "$rc" -eq 2 ]; then t="$t S:refused"; else t="$t S:$rc"; fi

  run corrupt.jsonl
  if [ "$rc" -eq 2 ] && grep -q 'not parseable as JSONL' <<<"$out"; then t="$t J:refused"; else t="$t J:$rc"; fi

  vsl "$S" --ledger "$WORK/clean.jsonl" --sprint 900 >/dev/null 2>&1; rc=$?
  if [ "$rc" -eq 2 ]; then t="$t A:usage"; else t="$t A:$rc"; fi

  # A ledger of genuinely mismatched rows, against a readable settings.json whose role block
  # has been renamed away. Every row resolves, cites its contract, and pins nothing, so 19(a)
  # runs zero comparisons — and the verdict must say that rather than claim the pin matched.
  run mismatch.jsonl norolepins.json
  if [ "$rc" -eq 0 ] && grep -q '^OK WITH NO PIN COMPARED:' <<<"$out"; then t="$t U:nopin"; else t="$t U:$rc"; fi

  # An out-of-scope row BESIDE an in-scope one: the built-in agent type is skipped and NAMED,
  # and the dev row beside it is still examined. Both halves, one run.
  run outscope.jsonl
  if [ "$rc" -eq 0 ] && grep -q '1 row(s) out of Rule 19 scope (roles: general-purpose)' <<<"$out" \
     && grep -q 'examined 1 S900 spawn row' <<<"$out" && ! grep -q '^FAIL: \[' <<<"$out"
  then t="$t X:skipped"; else t="$t X:$rc"; fi

  # Same undeclared role, but it CITED a contract: EXAMINED, not skipped.
  run outscope-cited.jsonl
  if [ "$rc" -eq 0 ] && grep -q 'examined 1 S900 spawn row' <<<"$out" \
     && grep -q '0 row(s) out of Rule 19 scope' <<<"$out"; then t="$t Y:judged"; else t="$t Y:$rc"; fi

  # A declared role outside the five gate-trigger roles is judged, not acquitted.
  run declared-nonfive.jsonl
  if [ "$rc" -eq 1 ] && grep -q 'Rule 19(a) tier' <<<"$out" \
     && grep -q 'examined 1 S900 spawn row' <<<"$out" \
     && grep -q "role 'adversary'" <<<"$out"; then t="$t D:judged"; else t="$t D:$rc"; fi

  printf '%s' "$t"
}

EXPECTED="C:ok R:named B:named M:named T:ok P:preledger N:noted F:aligned S:refused J:refused A:usage U:nopin X:skipped Y:judged D:judged"

# --- 1. the shipping validator answers every arm ------------------------------
GOT="$(battery "$VSL")"
if [ "$GOT" = "$EXPECTED" ]; then
  ok "all fifteen arms: clean, unreadable role file, missing 19(b) citation, tier mismatch, the containment tolerance, PRE-LEDGER, a guard-corrected request, a null field, an unreadable settings.json, an unparseable ledger, a fumbled invocation, a readable settings.json that pins no role at all, an out-of-scope built-in agent type beside an in-scope row, that same type when it CITED a contract, and a declared role outside the five gate-trigger roles"
else
  bad "battery: expected [$EXPECTED], got [$GOT]"
fi

# --- 1b. THE OK SENTENCE MAY ONLY CLAIM WHAT WAS TESTED -----------------------
# Rule 19(a) is compared only where the role pins a model, and the unpinned rows were already
# counted — the count was here, its comment already named the hazard, and NOTHING READ IT. So
# the closing sentence went on asserting "a model matching their role's configured pin" over a
# run in which the pin was never fetched. The two arms below are the same ledger under two
# readable configs, and they must not produce the same claim.
out="$(vsl "$VSL" --ledger "$WORK/mismatch.jsonl" --sprint 900 --settings "$WORK/norolepins.json" 2>&1)"
if grep -q 'Rule 19(a) was NOT tested on any row' <<<"$out" \
   && grep -q 'the comparison ran zero times' <<<"$out" \
   && ! grep -q 'a model matching their role' <<<"$out"; then
  ok "a settings.json with its role block renamed away clears every row and SAYS the pin was never compared — it does not borrow the verified sentence"
else
  bad "the no-pin run reused the verified OK wording — got: $out"
fi

out="$(vsl "$VSL" --ledger "$WORK/clean.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"
if grep -q 'a model matching their role' <<<"$out" \
   && grep -q '1 row(s) pin no model and were not compared' <<<"$out"; then
  ok "and the genuinely-verified sentence still carries its own exception — 1 of the 2 clean rows pinned nothing, and the OK line names that rather than folding it into the claim"
else
  bad "the verified OK sentence did not qualify its uncompared rows — got: $out"
fi

# --- 2. an absent ledger is PRE-LEDGER, not a clean pass ----------------------
# The file-absent and every-row-is-another-sprint's cases are ONE case, and this is the half
# the battery does not cover.
out="$(vsl "$VSL" --ledger "$WORK/no-such-file.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
if [ "$rc" -eq 3 ] && grep -q 'PRE-LEDGER: 0 row' <<<"$out"; then
  ok "an ABSENT ledger is PRE-LEDGER (exit 3) and says it read zero rows — never a clean pass"
else
  bad "an absent ledger reported rc=$rc: ${out%%$'\n'*}"
fi

# --- 3. it reports what it compared, on every path ----------------------------
# A verdict that does not say what it examined cannot be told apart from one that examined
# nothing — which is the whole reason this check has an enforcer.
out="$(vsl "$VSL" --ledger "$WORK/clean.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"
if grep -q 'COUNTS: examined 2 S900 spawn row(s) of 2' <<<"$out" \
   && grep -q '1 row(s) whose role pins no model' <<<"$out"; then
  ok "COUNTS names the rows examined, the rows in the file, and the rows whose role pins nothing (a party persona is a normal state, and a counted one)"
else
  bad "the clean run did not report its counts — got: $out"
fi

out="$(vsl "$VSL" --ledger "$WORK/mismatch.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"
if grep -q 'COUNTS: examined 1 S900 spawn row' <<<"$out" && grep -q '1 tier mismatch' <<<"$out"; then
  ok "the FAILING run reports its counts too (a gate log entry can cite them either way)"
else
  bad "the failing run printed no counts line — got: $out"
fi

# --- 4. a row WITHOUT `tier_pinned` is judged against the CONFIG, read at gate time ---
# These seeds predate the field, which is the legacy population: nothing on the row says
# what pin was in force at dispatch, so today's is the only one it can be judged against.
# Same row, two configs, two verdicts. A row that DOES carry `tier_pinned` is judged against
# that pin by its own transcript model -- the T-series at the end of this file.
cat > "$WORK/repinned.json" <<'JSON'
{ "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRoles": { "dev": { "model": "opus" } } }
JSON
vsl "$VSL" --ledger "$WORK/clean.jsonl" --sprint 900 --settings "$WORK/settings.json" >/dev/null 2>&1; a=$?
vsl "$VSL" --ledger "$WORK/clean.jsonl" --sprint 900 --settings "$WORK/repinned.json" >/dev/null 2>&1; b=$?
if [ "$a" -eq 0 ] && [ "$b" -eq 1 ]; then
  ok "a legacy row (no tier_pinned) follows settings.json — repinning dev to opus turns the same clean row into a mismatch"
else
  bad "the same ledger gave rc=$a and rc=$b across two different pins; expected 0 then 1 (the check is reading the guard's answer back, not the config)"
fi

# --- 5. every in-sprint row out of scope is NOT a pass ------------------------
# The filter's own failure mode: a settings.json that lost its `aiDlcRoles` block, on a
# sprint whose dispatches cited nothing, would drop every row and exit 0 having compared
# nothing. Kept OUT of the battery deliberately, so it stays its own arm.
out="$(vsl "$VSL" --ledger "$WORK/allout.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
if [ "$rc" -eq 3 ] && grep -q 'NO ROLE-BOUND ROWS' <<<"$out" && grep -q 'general-purpose' <<<"$out"; then
  ok "a sprint whose every row is out of scope exits 3 and NAMES the roles it skipped — not a pass, and the one way the filter could hide a real role is visible in the message"
else
  bad "an all-out-of-scope ledger reported rc=$rc: ${out%%$'\n'*}"
fi

# --- 6. the skipped row the ROLE field cannot describe ------------------------
# The scope filter's join key is the field the violation corrupts: a lead that dispatches a
# real team role through `subagent_type: general-purpose` with no contract citation produces a
# row whose role reads `general-purpose`, and naming the ROLE in COUNTS surfaces nothing.
# Kept out of the battery: the NOTE lives inside the skip branch, so it shares a code path
# with the X arm.
out="$(vsl "$VSL" --ledger "$WORK/suspect.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
if [ "$rc" -eq 0 ] && grep -q "^NOTE: \[dev-story-1\]" <<<"$out" \
   && grep -q "declared role 'dev'" <<<"$out" \
   && ! grep -q "^NOTE: \[devops-audit\]" <<<"$out" \
   && grep -q '1 of them named after a declared role' <<<"$out" \
   && ! grep -q '^FAIL: \[' <<<"$out"; then
  ok "a skipped row whose dispatch NAME is a declared role is NOTED by name and counted, while devops-audit BESIDE it stays quiet — the one signal left when the role field carries the agent type, and a NOTE rather than a FAIL because a utility named dev-* is a live false-positive path"
else
  bad "the suspect row was not surfaced (rc=$rc): $out"
fi

# --- 7. the COUNTS role list de-duplicates past its first element -------------
# Spelled as a SPACE-separated accumulator against a NEWLINE-delimited membership test, the
# de-duplication matched only the whole string: the first role de-duplicated and every later
# one repeated. Measured on the reference consumer before the repair:
# `(roles: general-purpose fork general-purpose fork)` for two distinct roles.
out="$(vsl "$VSL" --ledger "$WORK/dupes.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"
if grep -q '3 row(s) out of Rule 19 scope (roles: general-purpose fork),' <<<"$out"; then
  ok "three skipped rows over two distinct roles name each role ONCE — the accumulator and its membership test use the same delimiter"
else
  bad "the COUNTS role list did not de-duplicate: $(grep 'out of Rule 19 scope' <<<"$out")"
fi

# --- 8. an empty role is not a declared one -----------------------------------
# `DECLARED_NL` is two newlines when the settings file declares nothing, and that is exactly
# the pattern an empty role builds — so a role-less row matched the declared-membership test
# and was JUDGED, and its scope depended on whether the file declared any role at all. The
# guard never writes a null role, but the ledger has more than one writer.
row '' inherit '' false true norole                                   > "$WORK/norole.jsonl"

# A ROW THE GUARD DID NOT WRITE. `--ledger` is an append-only file any session can write to,
# and the single-writer premise was a convention rather than a guarantee: this is the
# hand-written provenance schema found on the reference consumer, where 14 such rows produced
# 24 of the 25 violations the check reported. Its absent fields are not observations — the
# missing `role_contract_cited` reads as false and the missing `model_bound` compares as the
# empty string against a real pin — so judging it manufactures two findings from nothing.
# It names a DECLARED role and sits beside a genuine guard row in the SAME ledger.
fgn() { # role name
  jq -nc --arg r "$1" --arg n "$2" \
    '{sprint:900, role:$r, dispatched_at:"2026-08-22T12:05:00Z",
      deliverable:("_bmad-output/" + $n + ".md"), sha:"983048af", step:"research-requirements.md"}'
}
fgn dev fgn-dev                                                       > "$WORK/foreign.jsonl"
row dev sonnet sonnet true true dev-beside-foreign                    >> "$WORK/foreign.jsonl"
cat > "$WORK/noroles-block.json" <<'JSON'
{ "aiDlcModels": { "opus": "claude-opus-5[1m]" }, "aiDlcRoles": {} }
JSON
vsl "$VSL" --ledger "$WORK/norole.jsonl" --sprint 900 --settings "$WORK/noroles-block.json" >"$WORK/nr-a.out" 2>&1; a=$?
vsl "$VSL" --ledger "$WORK/norole.jsonl" --sprint 900 --settings "$WORK/settings.json"      >"$WORK/nr-b.out" 2>&1; b=$?
if [ "$a" -eq 3 ] && [ "$b" -eq 3 ] && grep -q '<none>' "$WORK/nr-a.out"; then
  ok "a role-less row is out of scope under BOTH an empty aiDlcRoles block and a populated one, and is named <none> — its scope does not depend on how many roles the settings file happens to declare"
else
  bad "the role-less row answered rc=$a with an empty roles block and rc=$b with a populated one; expected 3 and 3"
fi

# --- 8b. a row the guard did not write is not a dispatch record ---------------
# Kept out of the battery: the skip shares the loop's top with the scope filter.
out="$(vsl "$VSL" --ledger "$WORK/foreign.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
if [ "$rc" -eq 0 ] && ! grep -q '^FAIL: \[' <<<"$out" \
   && grep -q '1 row(s) the dispatch guard did not write (roles: dev)' <<<"$out" \
   && grep -q 'examined 1 S900 spawn row' <<<"$out"; then
  ok "a hand-written row naming a DECLARED role is counted and named as not-a-dispatch-record rather than judged, while the guard row beside it in the same ledger is still examined — its absent fields are not observations about a dispatch"
else
  bad "the foreign row was judged or miscounted (rc=$rc): $out"
fi

# ============================================================================
# THE EFFORT ARM. Every other arm in this file compares two things the dispatch guard
# WROTE, so a guard that bound the wrong value writes a row agreeing with itself. This one
# joins the ledger's `effort_bound` to the `effort` the subagent probe read off the
# TEAMMATE'S OWN transcript -- the effort the API call was made at, written by the harness.
# ============================================================================
erow() { # role bound cited readable name definition_bound effort tool_use_id
  jq -nc --arg r "$1" --arg b "$2" --argjson c "$3" --argjson k "$4" --arg n "$5" \
         --argjson d "$6" --arg e "$7" --arg t "$8" \
    '{v:1, sprint:900, name:$n, role:$r, model_bound:$b, model_requested:$b,
      role_contract_cited:$c, role_file_readable:$k,
      definition_bound:$d, definition_stale:false, name_stripped:$n,
      effort_bound:(if $e == "" then null else $e end),
      tool_use_id:(if $t == "" then null else $t end)}'
}
prow() { # tool_use_id effort model transcript_version
  jq -nc --arg t "$1" --arg e "$2" --arg m "$3" --arg v "$4" \
    '{v:3, sprint:900, agent_id:("a" + $t), tool_use_id:$t,
      effort:$e, model:$m, transcript_version:$v,
      peak_tokens:1000, turns:1, compactions:0, duration_s:10}'
}
evsl() { # evsl <ledger> [probe] -> "<rc> <output>"
  local o r
  if [ -n "${2:-}" ]; then
    o="$(vsl "$VSL" --ledger "$WORK/$1" --sprint 900 --settings "$WORK/settings.json" --probe "$WORK/$2" 2>&1)"; r=$?
  else
    o="$(vsl "$VSL" --ledger "$WORK/$1" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; r=$?
  fi
  printf '%s\n%s' "$r" "$o"
}
ercv() { printf '%s' "$1" | head -1; }

# `dev` pins effort high in the settings block every arm here resolves against.
erow dev sonnet true true dev-agree    true high toolu_AGREE    > "$WORK/e-agree.jsonl"
prow toolu_AGREE high claude-sonnet-5 2.1.269                   > "$WORK/e-agree.probe"
erow dev sonnet true true dev-disagree true high toolu_DISAGREE > "$WORK/e-disagree.jsonl"
prow toolu_DISAGREE low claude-sonnet-5 2.1.269                 > "$WORK/e-disagree.probe"
# The PENDING seed's probe carries a row for a DIFFERENT dispatch. An EMPTY probe file
# would let a reader that never opened it score the same way -- the emptiness would be
# doing the work, not the join.
erow dev sonnet true true dev-pending  true high toolu_PENDING  > "$WORK/e-pending.jsonl"
prow toolu_SOMEONE_ELSE high claude-sonnet-5 2.1.269            > "$WORK/e-pending.probe"
# NOT definition-bound: the configured effort reached this teammate as prose the guard
# appended, which is advisory by construction. Its probe row DISAGREES, so an arm that
# ignored `definition_bound` would fail it.
erow dev sonnet true true dev-prose    false high toolu_PROSE   > "$WORK/e-prose.jsonl"
prow toolu_PROSE low claude-sonnet-5 2.1.269                    > "$WORK/e-prose.probe"

# --- E1. agreement is VERIFIED, and the verdict says against what -------------
R="$(evsl e-agree.jsonl e-agree.probe)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q 'effort: 1 verified' <<<"$R"; then
  ok "a definition-bound row whose own transcript records the configured effort is VERIFIED, and COUNTS says so -- the first thing in this check that reads ground truth rather than a record the guard wrote"
else
  bad "the agreeing row was not verified: $R"
fi

# --- E2. disagreement FAILS, names both values, and names the remedy ----------
R="$(evsl e-disagree.jsonl e-disagree.probe)"
if [ "$(ercv "$R")" -eq 1 ] && grep -q "records effort='low'" <<<"$R" \
   && grep -q "effort_bound=" <<<"$R" && grep -q "'high'" <<<"$R" \
   && grep -q "aiDlcRoles.dev.effort" <<<"$R" && grep -q 'effort: 0 verified.*1 mismatch' <<<"$R"; then
  ok "a definition-bound row whose transcript records a DIFFERENT effort FAILS, naming the LEDGER's bound level, the observed one, and the re-render remedy -- this is BL-240's whole subject, and nothing could see it before"
else
  bad "the disagreeing row did not fail as expected: $R"
fi

# --- E3. no joined probe row is PENDING, never FAIL and never a silent pass ---
# A consumer that pulls this release mid-sprint is in exactly this state for every row
# already dispatched. Failing it would wedge the sprint on a verification that could not
# have run; passing it silently would report a check that did not happen.
R="$(evsl e-pending.jsonl e-pending.probe)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q '1 PENDING (no probe row joined' <<<"$R" \
   && ! grep -q '^FAIL: \[' <<<"$R"; then
  ok "a definition-bound row with no joined probe row is PENDING and COUNTED -- 'verified nothing' and 'found nothing' cannot read alike"
else
  bad "the unjoined row was not reported PENDING: $R"
fi

# ...and with NO --probe at all, which is every caller that has not been updated.
R="$(evsl e-pending.jsonl)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q 'no --probe was passed' <<<"$R"; then
  ok "  and a caller passing no --probe is told so by name, rather than getting a clean-looking verdict over an arm that never ran"
else
  bad "an invocation without --probe did not say so: $R"
fi

# --- E4. a row that bound NO effort is UNDECLARED: never a FAIL, and never silent ------
# The prose-only dispatch got its configured level as a sentence the guard appended, which
# the Agent tool has no parameter to apply, so the teammate ran at whatever its session
# resolved. Its probe row DISAGREES on purpose: an arm that judged this row would fail it.
R="$(evsl e-prose.jsonl e-prose.probe)"
if [ "$(ercv "$R")" -eq 0 ] && ! grep -q '^FAIL: \[' <<<"$R"; then
  ok "a row that bound no effort is not judged on it even when its transcript disagrees -- the guard's prompt sentence is advisory by construction and failing it would be a FAIL on correct data"
else
  bad "a row that bound no effort was judged on effort: $R"
fi
# ...AND IT IS COUNTED, which is the half that stops the acquittal from being a skip. A row
# passed over in silence and a row examined and found to have bound nothing print the same
# verdict otherwise, and a sprint whose every row bound nothing would read exactly like one
# where every row was verified. The COUNTS line is what tells them apart.
if grep -q '1 row(s) that bound no effort' <<<"$R" \
   && grep -q 'effort: 0 verified' <<<"$R"; then
  ok "  and the COUNTS line REPORTS it as a row that bound no effort rather than passing over it -- 'nothing to verify' and 'nothing found wrong' cannot read alike"
else
  bad "  the row that bound no effort was acquitted without being counted, so it is indistinguishable from a row the arm never reached: $R"
fi

# --- E5. THE DISCRIMINATING SEED: two SAME-ROLE spawns, out of order ----------
# THE CASE EVERY ORDERED JOIN GETS WRONG, AND THE REASON THIS ARM EXISTS AT ALL. The
# ledger is written at DISPATCH; the probe fires at COMPLETION. Two `dev` spawns that
# finish in reverse dispatch order are indistinguishable to a join keyed on (role,
# most-recent-unmatched) -- and because both pin the SAME configured effort, the
# comparison PASSES on the wrong pairing and reports an agreement it never established.
#
# A seed with two DIFFERENT roles resolves 100% under any join and discriminates nothing,
# which is why both rows here are `dev`. `dev-first` ran at the wrong level; `dev-second`
# ran correctly; the telemetry is written in the order they COMPLETED, which is second
# then first.
{ erow dev sonnet true true dev-first  true high toolu_FIRST
  erow dev sonnet true true dev-second true high toolu_SECOND; } > "$WORK/e-sameRole.jsonl"
{ prow toolu_SECOND high claude-sonnet-5 2.1.269
  prow toolu_FIRST  low  claude-sonnet-5 2.1.269; } > "$WORK/e-sameRole.probe"
R="$(evsl e-sameRole.jsonl e-sameRole.probe)"
if [ "$(ercv "$R")" -eq 1 ] && grep -q 'FAIL: \[dev-first\]' <<<"$R" \
   && ! grep -q 'FAIL: \[dev-second\]' <<<"$R" \
   && grep -q 'effort: 1 verified.*1 mismatch' <<<"$R"; then
  ok "E5 two SAME-ROLE spawns completing in REVERSE dispatch order: the offender is named as dev-first and dev-second is verified -- the join resolves on the tool-use id, which no completion order can permute"
else
  bad "E5 the same-role out-of-order pair was mis-scored: $R"
fi

# THE MIRROR, in the same run. Reversing the TELEMETRY order must not move the verdict:
# that invariance IS the property, and a single ordering cannot establish it -- an ordered
# join is right on one of the two and wrong on the other, which reads exactly like working.
{ prow toolu_FIRST  low  claude-sonnet-5 2.1.269
  prow toolu_SECOND high claude-sonnet-5 2.1.269; } > "$WORK/e-sameRole2.probe"
R2="$(evsl e-sameRole.jsonl e-sameRole2.probe)"
if [ "$(ercv "$R2")" -eq 1 ] && grep -q 'FAIL: \[dev-first\]' <<<"$R2" \
   && ! grep -q 'FAIL: \[dev-second\]' <<<"$R2"; then
  ok "  and reversing the telemetry order names the SAME offender -- order-invariance asserted, not assumed"
else
  bad "  reversing the telemetry order changed the verdict, so the join IS order-dependent: $R2"
fi

# --- E6. the pre-2.1.267 refusal, with its own control -----------------------
# CC 2.1.259/2.1.267 fixed `effort:` on models whose launch effort is PINNED, so a value
# read off an earlier build is not evidence there. REFUSED is its own outcome and not
# PENDING: "no ground truth yet" and "ground truth I will not trust" have different
# remedies, and collapsing them makes an unverifiable row read as an unwritten one.
erow dev sonnet true true dev-pinned true high toolu_PINNED > "$WORK/e-pinned.jsonl"
prow toolu_PINNED low claude-opus-4-8 2.1.250               > "$WORK/e-old.probe"
prow toolu_PINNED low claude-opus-4-8 2.1.269               > "$WORK/e-new.probe"
R="$(evsl e-pinned.jsonl e-old.probe)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q '1 refused on a pre-2.1.267' <<<"$R" \
   && grep -q 'PENDING: \[dev-pinned\]' <<<"$R"; then
  ok "a pinned-effort model on a pre-2.1.267 transcript is REFUSED and named, not scored -- the field is not evidence on that build"
else
  bad "the pre-2.1.267 pinned row was not refused: $R"
fi
# THE CONTROL, and it is the half that proves the floor DISCRIMINATES. Same row, same
# disagreement, same model -- only the version differs. Without it the refusal could be
# refusing on the model alone, or on everything, and both read identically.
R="$(evsl e-pinned.jsonl e-new.probe)"
if [ "$(ercv "$R")" -eq 1 ] && grep -q '1 mismatch' <<<"$R"; then
  ok "  CONTROL: the SAME pinned model at 2.1.269 IS scored and fails -- the refusal keys on the version, not on the model alone"
else
  bad "  CONTROL: the pinned model at 2.1.269 was not scored, so the refusal is wider than the version floor: $R"
fi

# --- E7. WHICH SIDE THE COMPARISON READS, and no arm above can tell. Every seed so far
# gives the ledger and the settings block the SAME effort, so a validator reading either one
# scores identically on all of them -- the classic non-discriminating seed. The pair below
# makes them DISAGREE, which is the state a role reconfigured between the spawn and the gate
# is in, and it is the only input that separates the two readings.
#
# THE ROW IS A FACT ABOUT THE PAST. `effort_bound` says what the harness was asked to apply
# to THAT dispatch; settings at gate time says what the role is configured for NOW. Scoring a
# dispatch against a configuration written after it ran fails a teammate that did exactly what
# it was told, and passes one that did not, depending only on which way the edit went. Both
# directions are seeded here, in the same run, because one alone reads identically under a
# validator that has simply stopped comparing.
#
# THESE TWO ROWS ARE HAND-WRITTEN AND NO GUARD CAN EMIT THEM AGAINST THESE SETTINGS, WHICH IS
# THE POINT AND IS STATED SO NOBODY READS THEM AS OBSERVED DISPATCHES. The guard sets
# `definition_bound` only when the rendered definition agrees with settings on effort, so a
# row it wrote carries an `effort_bound` equal to the configured level AT DISPATCH. Reaching
# this state on a real consumer takes a settings edit BETWEEN the dispatch and the gate, which
# leaves the ledger untouched and is exactly the sequence under test -- unconstructible in one
# snapshot of a tree, so the row is written directly. It is reachable under the mechanism's own
# contract; it is only unreachable from a single reading of the config.
cat > "$WORK/settings-reconfigured.json" <<'JSON'
{
  "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRoles": {
    "dev": { "model": "sonnet", "effort": "low" },
    "protected-path-editor": { "model": "opus" },
    "adversary": { "model": "opus" },
    "tea": { "effort": "medium" }
  }
}
JSON
# CONTROL, and it runs before the arms: the two settings files must actually disagree on the
# field under test, or both arms below are asking one question twice.
S_OLD="$(jq -r '.aiDlcRoles.dev.effort' "$WORK/settings.json")"
S_NEW="$(jq -r '.aiDlcRoles.dev.effort' "$WORK/settings-reconfigured.json")"
if [ "$S_OLD" = "high" ] && [ "$S_NEW" = "low" ]; then
  ok "E7 CONTROL: the two settings files declare dev.effort as '$S_OLD' and '$S_NEW' -- the sides of this differential differ, so a null below would mean something"
else
  bad "E7 CONTROL is dead: settings declare '$S_OLD' and '$S_NEW'; with the two agreeing, neither arm below can discriminate"
fi

evslx() { # evslx <ledger> <probe> <settings> -> "<rc>\n<output>"
  local o r
  o="$(vsl "$VSL" --ledger "$WORK/$1" --sprint 900 --settings "$WORK/$3" --probe "$WORK/$2" 2>&1)"; r=$?
  printf '%s\n%s' "$r" "$o"
}

# The row bound `high` and the teammate ran at `high`: the dispatch did exactly what it was
# asked. Settings now say `low`. A validator reading the LEDGER verifies it; one reading
# SETTINGS reports a mismatch against a level no dispatch ever carried.
erow dev sonnet true true dev-reconf true high toolu_RECONF > "$WORK/e-reconf.jsonl"
prow toolu_RECONF high claude-sonnet-5 2.1.269              > "$WORK/e-reconf.probe"
R="$(evslx e-reconf.jsonl e-reconf.probe settings-reconfigured.json)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q 'effort: 1 verified' <<<"$R" \
   && ! grep -q '^FAIL: \[' <<<"$R"; then
  ok "E7 a row that bound 'high' and ran at 'high' is VERIFIED even though settings now say 'low' -- the comparison reads what the dispatch was asked to apply, not what the role was reconfigured to afterwards"
else
  bad "E7 the reconfigured-role row was not verified against its own effort_bound: $R"
fi

# THE MIRROR, same run, the disagreement inverted. The row bound `low`, the teammate ran at
# `high`, and settings say `high`: the dispatch did NOT get what it bound. A validator reading
# settings passes it; one reading the ledger fails it. Without this half the arm above is
# satisfied by a validator that stopped judging effort at all.
erow dev sonnet true true dev-reconf2 true low toolu_RECONF2 > "$WORK/e-reconf2.jsonl"
prow toolu_RECONF2 high claude-sonnet-5 2.1.269              > "$WORK/e-reconf2.probe"
R="$(evsl e-reconf2.jsonl e-reconf2.probe)"
if [ "$(ercv "$R")" -eq 1 ] && grep -q 'FAIL: \[dev-reconf2\]' <<<"$R" \
   && grep -q "'low'" <<<"$R" && grep -q "records effort='high'" <<<"$R" \
   && grep -q 'effort: 0 verified.*1 mismatch' <<<"$R"; then
  ok "E7 MIRROR a row that bound 'low' and ran at 'high' FAILS while settings declare 'high' -- the ledger value is the one compared, in both directions"
else
  bad "E7 MIRROR the row that bound 'low' was not failed against its own effort_bound: $R"
fi

# A row flagged definition-bound and carrying NO effort_bound bound nothing, so it is
# UNDECLARED rather than a mismatch against whatever settings happen to say. Its probe row
# JOINS and disagrees with settings, so a validator that fell back to the settings read would
# fail it -- which is what makes this the arm that separates the two readings on a row the old
# scope test DID judge.
erow dev sonnet true true dev-noeffort true '' toolu_NOEFFORT > "$WORK/e-noeffort.jsonl"
prow toolu_NOEFFORT low claude-sonnet-5 2.1.269               > "$WORK/e-noeffort.probe"
R="$(evsl e-noeffort.jsonl e-noeffort.probe)"
if [ "$(ercv "$R")" -eq 0 ] && grep -q '1 row(s) that bound no effort' <<<"$R" \
   && ! grep -q '^FAIL: \[' <<<"$R"; then
  ok "E7 a row flagged definition-bound with a NULL effort_bound is UNDECLARED and counted, not scored against settings -- the scope key is the field, not the flag"
else
  bad "E7 the null-effort_bound row was not reported UNDECLARED: $R"
fi

# ============================================================================
# THE CLEARING PATH, ON EVERY ROUTE INTO `VIOL`. Four FAIL routes reach one exit 1 -- a
# Rule 19(a) tier mismatch, a missing Rule 19(b) citation, an unreadable role file, and an
# effort mismatch. Only the tier route named a clearing path, so the other three read to a
# consumer as routes that fail forever with nothing anyone can do, which is the defect the
# clearing path exists to prevent.
#
# THE POPULATION IS DERIVED BEHAVIOURALLY, NOT FROM THE SOURCE. Counting `VIOL=$((VIOL + 1))`
# sites is a grammar over the script's TEXT: a one-space respelling empties it and reads as
# zero routes, and a helper function keeps the count at four with the wrong membership. One
# SEEDED ROW PER CLASS is the population, and each arm asserts the class's own FAIL token and
# the disposition sentence in the SAME run -- so a fifth route added later without the
# sentence is caught by seeding a fifth row, which is a change to this file either way.
#
# OUTSIDE THE `battery()` TOKEN VECTOR, the way the E-series arms above are. These arms drive
# the validator directly, so no EXPECTED token moves.
#
# LIVENESS BEFORE NAMING, in that order. A build that DELETES a class stops emitting its FAIL
# token, and an arm that only asked "does every FAIL line name the disposition" would score
# that build green over a route that no longer exists -- vacuously true of an empty set. Each
# arm therefore refuses on rc != 1 or on a missing class token BEFORE it reads the sentence.
# ============================================================================

# `dev` pins sonnet and effort high in the settings block above. THE OFFENDER IS NOT FIRST in
# any of these ledgers: a one-row ledger cannot tell "scanned the set" from "scanned its first
# row", and it makes the subject its own epoch.
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-clean.jsonl"
row dev sonnet sonnet true true  cp-clean2                     >> "$WORK/cp-clean.jsonl"
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-tier.jsonl"
row dev opus   opus   true true  cp-tier                       >> "$WORK/cp-tier.jsonl"
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-cite.jsonl"
row dev sonnet sonnet false true cp-cite                       >> "$WORK/cp-cite.jsonl"
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-unread.jsonl"
row dev sonnet sonnet true false cp-unread                     >> "$WORK/cp-unread.jsonl"
# The effort route is reachable ONLY with `--probe`, which the invocation published in
# gate-validation.md does not pass. Seeded WITH one, because a route the fixture cannot reach
# is a route the fixture says nothing about.
row  dev sonnet sonnet true true cp-epoch                      >  "$WORK/cp-eff.jsonl"
erow dev sonnet true true cp-eff true high toolu_CP            >> "$WORK/cp-eff.jsonl"
prow toolu_CP low claude-sonnet-5 2.1.269                      >  "$WORK/cp-eff.probe"
# THE FIFTH ROUTE, arm S3: a shardable row recording an invented Rule 28 serial exception. The
# epoch row is a clean dev row, so the shard row is not first; the shard row is otherwise
# Rule 19-clean (adversary pins opus and is bound opus, cited, readable), so S3 is the only
# route that can produce its exit 1.
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-shard.jsonl"
jq -nc '{v:1,sprint:900,name:"cp-shard",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:true,role_file_readable:true,shard:"invalid-exception",
  shard_raw:"none (serial cross-file repair: a, b)"}'           >> "$WORK/cp-shard.jsonl"
# The same ledger with only a VALID exception carrying trailing prose, as the guard records it.
row dev sonnet sonnet true true  cp-epoch                      >  "$WORK/cp-shard-ok.jsonl"
jq -nc '{v:1,sprint:900,name:"cp-shard-ok",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:true,role_file_readable:true,shard:"none (4)"}' >> "$WORK/cp-shard-ok.jsonl"
# THE WORLD WHERE NOTHING IS IN RULE 19 SCOPE: settings with no aiDlcRoles block and an UNCITED
# shard row, so CHECKED is 0 and the exit-3 branch is reachable. S3 must still exit 1 here.
jq -nc '{v:1,sprint:900,name:"cp-shard-oos",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:false,role_file_readable:true,shard:"invalid-exception",
  shard_raw:"none (made-up)",tool_use_id:"toolu_OOS7"}'          >  "$WORK/cp-shard-oos.jsonl"

# The sentence every FAIL route owes its reader. Spelled ONCE, here, and read by the class
# verdict below -- a per-arm copy is a second chance to drift.
DISP='four-arm disposition, never by re-running the gate.'
# THE REMEDIATION PATH, split per class. A missing Rule 19(b) citation (class i), an invented
# serial exception (class ii, arm S3) and an incomplete one-cross brief (arm S4) clear by REPAIR:
# a later clean re-dispatch of V's role whose brief carries `remediates: <V's tool_use_id>`, which
# the validator itself then accepts. Their FAIL texts must name that path AS WELL AS the four-arm
# one, which stays the alternative. The tier, unreadable and effort texts name the four-arm path
# alone, and a cell asserting the remediation phrase there would assert a remedy the operator did
# not rule for them. Spelled ONCE, here.
DISP_RM='Remediation path, no operator needed:'

# cverdict <script> <ledger> <class-token> [probe] [remedy] -> CLEAN-ish contract:
#   DEAD(rc=N)   the route did not fail at all         -> the class was deleted or acquitted
#   DEAD(token)  it failed without naming its class    -> a different route produced the 1
#   LIVE+UNNAMED it failed, named its class, no remedy  -> the defect under test
#   LIVE+NAMED   it failed, named its class AND the remedy -- the four-arm sentence, and for a
#                class that clears by repair the remediation phrase too (the 5th argument)
cverdict() { # script ledger classtoken [probe] [remedy]
  local S="$1" L="$2" TOK="$3" P="${4:-}" RM="${5:-}" o rc
  if [ -n "$P" ]; then
    o="$(vsl "$S" --ledger "$WORK/$L" --sprint 900 --settings "$WORK/settings.json" --probe "$WORK/$P" 2>&1)"; rc=$?
  else
    o="$(vsl "$S" --ledger "$WORK/$L" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
  fi
  if [ "$rc" -ne 1 ]; then printf 'DEAD(rc=%s)' "$rc"; return; fi
  grep -qF -- "$TOK" <<<"$o" || { printf 'DEAD(token)'; return; }
  grep -qF -- "$DISP" <<<"$o" || { printf 'LIVE+UNNAMED'; return; }
  if [ -n "$RM" ] && ! grep -qF -- "$RM" <<<"$o"; then printf 'LIVE+UNNAMED'; return; fi
  printf 'LIVE+NAMED'
}

# The CLEAN control, and it carries a POSITIVE conjunct. Asserting only "rc=0 and no
# disposition sentence" passes against a validator replaced by `exit 0`; demanding the OK row
# be THERE is what makes silence fail.
cleanv() { # script -> CLEAN | clean(rc=N,disp=N)
  local S="$1" o rc n
  o="$(vsl "$S" --ledger "$WORK/cp-clean.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
  n="$(grep -cF -- "$DISP" <<<"$o")" || n=0
  if [ "$rc" -eq 0 ] && [ "$n" -eq 0 ] && grep -q 'OK: all 2 S900 spawn row' <<<"$o"; then
    printf 'CLEAN'
  else
    printf 'clean(rc=%s,disp=%s)' "$rc" "$n"
  fi
}

# cpvec <script> -> six space-separated cells, one per class plus the clean control.
cpvec() {
  printf '%s %s %s %s %s %s' \
    "$(cleanv "$1")" \
    "$(cverdict "$1" cp-tier.jsonl   'Rule 19(a) tier')" \
    "$(cverdict "$1" cp-cite.jsonl   'role_contract_cited=false' '' "$DISP_RM")" \
    "$(cverdict "$1" cp-unread.jsonl 'role_file_readable=false')" \
    "$(cverdict "$1" cp-eff.jsonl    'records effort=' cp-eff.probe)" \
    "$(cverdict "$1" cp-shard.jsonl  'shard: none (serial cross-file repair: a, b)' '' "$DISP_RM")"
}
CP_EXPECTED="CLEAN LIVE+NAMED LIVE+NAMED LIVE+NAMED LIVE+NAMED LIVE+NAMED"
CP_NAMES="clean tier cite unread effort shard"

cpmoved() { # got -> names of the differing cells
  local got="$1" i=1 e m n out=""
  for e in $CP_EXPECTED; do
    m="$(printf '%s' "$got" | cut -d' ' -f$i)"
    n="$(printf '%s' "$CP_NAMES" | cut -d' ' -f$i)"
    [ "$e" != "$m" ] && out="$out $n"
    i=$((i+1))
  done
  printf '%s' "${out# }"
}

# --- C1. every VIOL route FAILS, names its own class, AND names the clearing path ---
CPGOT="$(cpvec "$VSL")"
if [ "$CPGOT" = "$CP_EXPECTED" ]; then
  ok "C1 all five FAIL routes -- a Rule 19(a) tier mismatch, a missing Rule 19(b) citation, an unreadable role file, an effort mismatch under --probe, and an invalid Rule 28 serial exception (S3, printing the brief's own text) -- each exit 1, name their own class, and name Check 22's four-arm clearing path in the SAME run, against a clean two-row control that exits 0 with the OK row present and no clearing sentence at all"
else
  bad "C1 the clearing path is not named on every VIOL route: expected [$CP_EXPECTED], got [$CPGOT] (differing: $(cpmoved "$CPGOT"))"
fi

# --- C2. the STEP FILE's disposition section names all four classes -----------------
# A WEAK PROSE ARM, and it is labelled one. It reads a document rather than driving a program,
# so anything that satisfies its four literals satisfies it -- the shipping half of this
# subject is C1 above, which drives the validator. This arm exists because the step file is
# where a consumer LOOKS for the clearing procedure, and a section headed for one class tells
# the other three that no path exists.
for _c in "$ROOT/core/skills/ai-dlc/steps" "$ROOT/.claude/skills/ai-dlc/steps"; do
  [ -d "$_c" ] && { GVDIR="$_c"; break; }
done
if [ -z "${GVDIR:-}" ]; then
  bad "FIXTURE BROKEN: the ai-dlc steps directory is in neither layout under $ROOT"
else
GV="$GVDIR/gate-validation.md"
[ -f "$GV" ] || bad "FIXTURE BROKEN: gate-validation.md not found at $GV"

# stepverdict <file> -> ALL-FOUR | HEADER-SCOPED-TO-TIER | MISSING:<tokens> | NOHEADER | NOEND
# The section is bounded by its own header and by the sentence that closes it, so a class
# named somewhere ELSE in a 3000-line file cannot satisfy this.
stepverdict() {
  local F="$1" h e sec miss="" t
  h="$(grep -n '^\*\*Disposition' "$F" | head -1)"; h="${h%%:*}"
  [ -n "$h" ] || { printf 'NOHEADER'; return; }
  e="$(grep -n '^This clears the RECORDED violation' "$F" | head -1)"; e="${e%%:*}"
  [ -n "$e" ] || { printf 'NOEND'; return; }
  [ "$e" -gt "$h" ] || { printf 'BADRANGE'; return; }
  # The HEADER itself, first: a section headed for one class has already told the reader the
  # other three are out of scope, whatever its body goes on to list.
  case "$(sed -n "${h}p" "$F")" in *'Rule 19(a)'*) printf 'HEADER-SCOPED-TO-TIER'; return ;; esac
  sec="$(sed -n "${h},${e}p" "$F")"
  for t in 'tier mismatch' 'role_contract_cited=false' 'role_file_readable=false' 'effort mismatch' 'invalid serial exception'; do
    grep -qF -- "$t" <<<"$sec" || miss="$miss $t"
  done
  [ -n "$miss" ] && { printf 'MISSING:%s' "$miss"; return; }
  printf 'ALL-FOUR'
}

# C2b. THE PUBLISHED INVOCATION MUST PASS `--probe`, AND THIS ARM DRIVES IT RATHER THAN
# READING IT. Every other arm in this file builds its own command line with `--probe`
# already on it, so the fixture was structurally incapable of noticing that the command
# gate-validation.md publishes carried no `--probe` at all. Measured before this arm existed:
# the effort join returns empty without a readable probe, every row lands in EFFORT_PENDING,
# and the effort route cannot reach VIOL -- so a consumer running the step file's own command
# got a clean verdict over an arm that never ran, while all 55 assertions here were green.
#
# THE FLAGS ARE EXTRACTED FROM THE STEP FILE AND EXECUTED, never grepped. A grep for the
# token is satisfied by the prose around the fence -- this file's own CHANGELOG entry carries
# `--probe` four times -- which is the text-about-a-program trap. The seed below is a real
# effort mismatch, so an invocation that reaches the arm exits 1 and one that cannot exits 0:
# the two are one flag apart and the difference IS the assertion.
gv_flags() { # -> the published flag list, one line, from the fenced block only
  # THE CLOSING FENCE IS TESTED BEFORE THE APPEND, NOT AFTER. Appending first and exiting
  # second puts the literal ``` on the end of the command line; both the published run and
  # its no-probe control then die of a syntax error at rc=1, the two agree, and the arm
  # reports "not discriminating" — a broken extractor reading exactly like the defect.
  # AND THE CONTINUATION IS HONOURED, NOT STRIPPED BLINDLY. An extractor that removes every
  # trailing `\` and joins the lines is MORE FORGIVING THAN A SHELL: a block whose continuation
  # was dropped mid-command still reassembles here into a valid command line, so the arm passes
  # while a consumer copy-pasting that block loses every flag after the break. Measured on this
  # branch, by the tip adversary and reproduced here: deleting the `\` after `--probe` leaves
  # `--settings .claude/settings.json` orphaned on its own line, and the old extractor still
  # scored C2b green. A line inside the fence that does NOT end in `\` therefore ENDS the
  # command, exactly as the shell would read it.
  LC_ALL=C awk '/^scripts\/ai-dlc\/validate-spawn-ledger\.sh/{p=1}
                p && /^```/{exit}
                p{ cont = /\\$/; gsub(/\\$/,""); b = b $0 " "; if (!cont) exit }
                END{printf "%s", b}' "$1"
}
GVF="$(gv_flags "$GV")"
if ! grep -q 'validate-spawn-ledger' <<<"$GVF"; then
  bad "FIXTURE BROKEN: could not extract Check 22's published invocation from $GV, so C2b tested nothing"
else
  c2b="$WORK/c2b"; mkdir -p "$c2b"
  erow dev sonnet true true c2b-d1 true high tc2b > "$c2b/ledger.jsonl"
  prow tc2b low claude-sonnet-5 2.1.300               > "$c2b/probe.jsonl"
  # The published line names consumer-relative paths; rewrite them onto this world and run it.
  c2b_cmd="$(printf '%s' "$GVF" \
    | sed -e "s#scripts/ai-dlc/validate-spawn-ledger\.sh#vsl '$VSL'#" \
          -e "s#_bmad-output/spawn-ledger\.jsonl#$c2b/ledger.jsonl#" \
          -e "s#_bmad-output/subagent-context\.jsonl#$c2b/probe.jsonl#" \
          -e "s#\.claude/settings\.json#$WORK/settings.json#" \
          -e 's#--sprint <N>#--sprint 900#')"
  eval "$c2b_cmd" >/dev/null 2>&1; c2b_rc=$?
  # The CONTROL, one flag apart and in the same invocation: strip --probe and its argument
  # from the very same command. It must go quiet, or the seed never reached the effort arm
  # and the rc=1 above was produced by some other route.
  c2b_ctl="$(printf '%s' "$c2b_cmd" | sed -e "s#--probe $c2b/probe.jsonl##")"
  eval "$c2b_ctl" >/dev/null 2>&1; c2b_ctl_rc=$?
  if [ "$c2b_rc" -eq 1 ] && [ "$c2b_ctl_rc" -eq 0 ]; then
    ok "C2b (behavioural: this arm EXECUTES the invocation gate-validation.md publishes) the published command reaches the effort arm — a seeded effort_bound=high against a probe recording low exits 1 as published, and exits 0 with --probe stripped from that same command line, so the flag is what makes the route reachable"
  elif [ "$c2b_rc" -eq "$c2b_ctl_rc" ]; then
    bad "C2b the published invocation and the same command WITHOUT --probe both exited $c2b_rc, so this arm is not discriminating: either the published command has lost its --probe (the effort route cannot fire at the gate, which is BL-263) or the seed never reaches the effort comparison"
  else
    bad "C2b the published invocation exited $c2b_rc (expected 1 on a seeded effort mismatch) and its no-probe control exited $c2b_ctl_rc (expected 0). Command was: $c2b_cmd"
  fi
fi

SV="$(stepverdict "$GV")"
if [ "$SV" = "ALL-FOUR" ]; then
  ok "C2 (weak prose arm: this one READS the step file rather than driving a program, and C1 is the arm that binds behaviour) gate-validation.md's disposition section is headed for a recorded Rule 19 violation rather than a Rule 19(a) one, and names all four FAIL classes between that header and the sentence closing the section"
else
  bad "C2 gate-validation.md's disposition section does not scope to every VIOL route: $SV"
fi

fi

# --- S3. AN INVALID RULE 28 SERIAL EXCEPTION FAILS, AND A VALID ONE DOES NOT ------------------
# C1's shard cell above is the FAIL direction on a Rule 19-clean ledger. These two arms add the
# near-miss (the same shape carrying a VALID exception exits 0) and the world the exit-3 branch
# owns (no row in Rule 19 scope, so CHECKED is 0) where S3 must still exit 1.
s3ok() { # script -> OK | rc=N...
  local o rc
  o="$(vsl "$1" --ledger "$WORK/cp-shard-ok.jsonl" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 0 ] && grep -q '1 shardable row(s) carry a shard line, 0 FAILED' <<<"$o" \
     && ! grep -q 'declared a serial exception' <<<"$o"; then printf 'OK'; else printf 'rc=%s' "$rc"; fi
}
s3oos() { # script -> FAIL1 | rc=N...
  local o rc
  o="$(vsl "$1" --ledger "$WORK/cp-shard-oos.jsonl" --sprint 900 --settings "$WORK/norolepins.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 1 ] && grep -qF '[cp-shard-oos] (tool_use_id toolu_OOS7) role '"'"'adversary'"'"' declared a serial exception' <<<"$o" \
     && grep -qF 'shard: none (made-up)' <<<"$o" \
     && grep -qF "'shard: 1/1 <key>'" <<<"$o"; then printf 'FAIL1'; else printf 'rc=%s' "$rc"; fi
}
[ "$(s3ok "$VSL")" = OK ] \
  && ok "S3 near-miss: a shardable row recording the VALID none (4) exits 0 with the row counted as carrying a shard line and no S3 FAIL" \
  || bad "S3 near-miss: a valid none (4) row scored [$(s3ok "$VSL")], expected OK"
[ "$(s3oos "$VSL")" = FAIL1 ] \
  && ok "S3 exit-3 world: with no row in Rule 19 scope (CHECKED=0), an invalid-exception row still exits 1, and the FAIL names the row WITH its tool_use_id, prints its shard_raw, and names the 'shard: 1/1 <key>' form" \
  || bad "S3 exit-3 world: scored [$(s3oos "$VSL")], expected FAIL1 -- S3 is being decided under the exit-3 branch"
# --- S4. THE ONE CROSS AGENT'S BRIEF NAMES EVERY SECTION --------------------------------------------
# A single cross agent (G=1) replaces the per-group crosses only if its brief covers ordinals 1..K.
# S4 binds the BRIEF's `shard:` line; the ledger records no reads. Three worlds, each Rule 19-clean
# and after an epoch row so S4 is the only route to an exit 1: a brief missing ordinal 4 of 4
# (REFUSE), a brief naming 1..4 plus a legacy per-group cross covering a subset (PASS, both), and
# the miss repeated with an out-of-order complete list (PASS: order is not coverage).
row dev sonnet sonnet true true cp-epoch >  "$WORK/cp-s4-miss.jsonl"
jq -nc '{v:1,sprint:900,name:"cp-s4-miss",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:true,role_file_readable:true,shard:"cross/4 g1/1 1,2,3",tool_use_id:"toolu_S4M"}' >> "$WORK/cp-s4-miss.jsonl"
row dev sonnet sonnet true true cp-epoch >  "$WORK/cp-s4-ok.jsonl"
jq -nc '{v:1,sprint:900,name:"cp-s4-ok",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:true,role_file_readable:true,shard:"cross/4 g1/1 3,1,4,2",tool_use_id:"toolu_S4O"}' >> "$WORK/cp-s4-ok.jsonl"
jq -nc '{v:1,sprint:900,name:"cp-s4-legacy",role:"adversary",model_bound:"opus",model_requested:"opus",
  role_contract_cited:true,role_file_readable:true,shard:"cross/6 g2/6 1,2,5",tool_use_id:"toolu_S4L"}' >> "$WORK/cp-s4-ok.jsonl"
s4v() { # script ledger -> REFUSE | OK | rc=N...
  local o rc
  o="$(vsl "$1" --ledger "$WORK/$2" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 1 ] && grep -qF '(tool_use_id toolu_S4M)' <<<"$o" && grep -qF 'does not name every section' <<<"$o" \
     && grep -qF 'shard: cross/4 g1/1 1,2,3' <<<"$o" && grep -qF -- "$DISP_RM" <<<"$o"; then printf 'REFUSE'
  elif [ "$rc" -eq 0 ] && grep -q '2 shardable row(s) carry a shard line, 0 FAILED' <<<"$o" \
     && grep -qF 'cover (S4): 0 one-cross' <<<"$o"; then printf 'OK'
  else printf 'rc=%s' "$rc"; fi
}
[ "$(s4v "$VSL" cp-s4-miss.jsonl)" = REFUSE ] \
  && ok "S4 offender: a one-cross dispatch (cross/4 g1/1) whose brief omits section 4 exits 1, naming the row's tool_use_id, the missing coverage, the brief's own shard line and the remediation path ($DISP_RM)" \
  || bad "S4 offender: scored [$(s4v "$VSL" cp-s4-miss.jsonl)], expected REFUSE"
[ "$(s4v "$VSL" cp-s4-ok.jsonl)" = OK ] \
  && ok "S4 near-miss: a complete out-of-order brief and a legacy per-group cross (G>1, a subset by design) both exit 0, counted as carrying a shard line, with S4 at zero" \
  || bad "S4 near-miss: scored [$(s4v "$VSL" cp-s4-ok.jsonl)], expected OK"
# --- S4N. ORDINALS ARE NORMALISED BEFORE THEY ARE COMPARED ------------------------------------------
# `partition-document.sh --map` zero-pads ordinals at K>=10 and not every emitter file teaches the
# unpadded spelling, so a lead copying from --map writes `01,02,...,12`; a space after each comma is
# the other natural spelling. S4 strips surrounding blanks and leading zeros, so both are COMPLETE
# briefs. The dropped-07 world is the discriminating input: the padded list is refused only because
# a real ordinal is missing, not because it is padded.
s4n_ledger() { # file shard-line tool_use_id
  row dev sonnet sonnet true true cp-epoch > "$WORK/$1"
  jq -nc --arg s "$2" --arg t "$3" '{v:1,sprint:900,name:"cp-s4n",role:"adversary",model_bound:"opus",model_requested:"opus",
    role_contract_cited:true,role_file_readable:true,shard:$s,tool_use_id:$t}' >> "$WORK/$1"
}
# LITERALS, not `seq | paste`: neither tool is in tools.decl, so under hermetic-run a generated
# list came out EMPTY and the padded arm could not pass.
s4n_pad='01,02,03,04,05,06,07,08,09,10,11,12'
s4n_padmiss='01,02,03,04,05,06,08,09,10,11,12'
s4n_ledger cp-s4n-pad.jsonl "cross/12 g1/1 ${s4n_pad}" toolu_S4NP
s4n_ledger cp-s4n-padmiss.jsonl "cross/12 g1/1 ${s4n_padmiss}" toolu_S4NM
s4n_ledger cp-s4n-space.jsonl "cross/4 g1/1 1, 2, 3, 4" toolu_S4NS
s4nv() { # script ledger -> PASS | REFUSE | rc=N...
  local o rc
  o="$(vsl "$1" --ledger "$WORK/$2" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 0 ] && grep -qF 'cover (S4): 0 one-cross' <<<"$o"; then printf 'PASS'
  elif [ "$rc" -eq 1 ] && grep -qF 'does not name every section' <<<"$o"; then printf 'REFUSE'
  else printf 'rc=%s' "$rc"; fi
}
s4n_pad_base="$(s4nv "$VSL" cp-s4n-pad.jsonl)"
[ "$s4n_pad_base" = PASS ] \
  && ok "S4N padded: a complete one-cross brief at K=12 spelled 01,02,...,12 (as --map prints it) exits 0 with S4 at zero" \
  || bad "S4N padded: scored [$s4n_pad_base], expected PASS"
[ "$(s4nv "$VSL" cp-s4n-padmiss.jsonl)" = REFUSE ] \
  && ok "S4N padded offender: the same padded brief with 07 dropped exits 1 (padding does not excuse a missing section)" \
  || bad "S4N padded offender: scored [$(s4nv "$VSL" cp-s4n-padmiss.jsonl)], expected REFUSE"
[ "$(s4nv "$VSL" cp-s4n-space.jsonl)" = PASS ] \
  && ok "S4N spaced: a complete one-cross brief at K=4 spelled '1, 2, 3, 4' exits 0 with S4 at zero" \
  || bad "S4N spaced: scored [$(s4nv "$VSL" cp-s4n-space.jsonl)], expected PASS"
# --- S4S. A PROSE SUFFIX AFTER THE ORDINAL LIST IS NOT PART OF IT (BL-887) ----------------------------
# The ordinal list is the longest leading run of digits, commas, blanks and tabs after `g1/1 `; the
# rest of the line is a suffix and is ignored. The two suffix shapes are the ones a consumer ledger
# recorded on one-cross dispatches: ` (you are the ONE cross QA ...)` and `. Step <step>. Brief: ...`.
# Each complete cell has a gap twin one property apart (the last ordinal dropped), so a reader that
# accepts any suffixed line cannot pass. The DECIDED EDGES are cells too: a trailing comma before the
# suffix and a digit-led suffix leave a bad token inside the run and stay REFUSED (a bare `1,2,3,4,`
# is refused, and accepting the suffixed form would accept it too); a suffix glued to the last digit
# (`1,2,3rd`) truncates to `1,2,3` and is ACCEPTED.
s4n_ledger cp-s4s-paren.jsonl 'cross/4 g1/1 1,2,3,4 (you are the ONE cross QA for this pass)' toolu_S4SP
s4n_ledger cp-s4s-parengap.jsonl 'cross/4 g1/1 1,2,3 (you are the ONE cross QA for this pass)' toolu_S4SQ
s4n_ledger cp-s4s-step.jsonl 'cross/8 g1/1 1,2,3,4,5,6,7,8. Step test-strategy-p3. Brief: cross QA' toolu_S4SS
s4n_ledger cp-s4s-stepgap.jsonl 'cross/8 g1/1 1,2,3,4,5,6,7. Step test-strategy-p3. Brief: cross QA' toolu_S4ST
s4n_ledger cp-s4s-tcomma.jsonl 'cross/4 g1/1 1,2,3,4, all sections' toolu_S4SC
s4n_ledger cp-s4s-digit.jsonl 'cross/4 g1/1 1,2,3,4 2 reviewers' toolu_S4SD
s4n_ledger cp-s4s-glued.jsonl 'cross/3 g1/1 1,2,3rd' toolu_S4SG
s4s_vec() { # script -> paren=..;parengap=..;step=..;stepgap=..;tcomma=..;digit=..;glued=..
  local c v=""
  for c in paren parengap step stepgap tcomma digit glued; do v="$v${v:+;}$c=$(s4nv "$1" "cp-s4s-$c.jsonl")"; done
  printf '%s' "$v"
}
S4S_WANT='paren=PASS;parengap=REFUSE;step=PASS;stepgap=REFUSE;tcomma=REFUSE;digit=REFUSE;glued=PASS'
S4S_TIP="$(s4s_vec "$VSL")"
if [ "$S4S_TIP" = "$S4S_WANT" ]; then
  ok "S4S suffix: complete+suffix PASS and gap+suffix REFUSE for both shapes, trailing comma and digit-led suffix REFUSE, glued 1,2,3rd PASS [$S4S_TIP]"
else
  _old_ifs="$IFS"; IFS=';'
  for _c in $S4S_WANT; do
    case ";$S4S_TIP;" in *";$_c;"*) ;; *) bad "S4S ${_c%%=*}: expected ${_c#*=}, got vector [$S4S_TIP]" ;; esac
  done
  IFS="$_old_ifs"
fi
# --- S4X. THE EMITTER'S OWN SPELLING IS IN S4's SCOPE (BL-811, cross-unit) ----------------------------
# S4 keys on `cross/<K> g1/1 <ordinals>`. The role, step and rule files every cross agent is briefed
# from teach the shard line; if they spelled it any other way (`cross/<K> <ordinals>`, `cross/<K>
# cross`), S4 would judge no real one-cross dispatch and stay green. So the row here is BUILT FROM their
# own template: every `shard: cross/<K> ...` they teach must be ONE spelling, instantiated at K=4 with
# every ordinal (the guard records the value with blank runs collapsed, which this text already is).
# Complete -> exit 0 with S4 at zero; one ordinal dropped -> exit 1 with S4 at ONE. The drop is the
# discriminating input: it refuses only if the spelling is in S4's scope.
# Every emitter is read: the three role files and the three step/rule files that brief a cross agent,
# each in the layout this tree has (core/ upstream, .claude/ in a consumer). All six must be found.
S4X_FILES=""; S4X_MISS=""
for _r in team-roles/adversary.md team-roles/code-reviewer.md team-roles/qa.md \
          skills/ai-dlc/steps/_gate-procedures.md skills/ai-dlc/steps/implementation.md skills/ai-dlc/rule-bodies/rule-28.md; do
  _f=""; for _c in "$ROOT/core/$_r" "$ROOT/.claude/$_r"; do [ -f "$_c" ] && { _f="$_c"; break; }; done
  if [ -n "$_f" ]; then S4X_FILES="$S4X_FILES $_f"; else S4X_MISS="$S4X_MISS $_r"; fi
done
s4x_tpl=""; s4x_sites=0
if [ -z "$S4X_MISS" ]; then
  # shellcheck disable=SC2086
  s4x_tpl="$(cat $S4X_FILES | grep -oE 'shard: cross/<K>[^`]*' | sort -u)"
  # shellcheck disable=SC2086
  s4x_sites="$(cat $S4X_FILES | grep -oE 'shard: cross/<K>[^`]*' | grep -c .)" || s4x_sites=0
fi
s4x_n="$(printf '%s\n' "$s4x_tpl" | grep -c .)" || s4x_n=0
if [ -n "$S4X_MISS" ]; then
  bad "S4X: FIXTURE BROKEN -- emitter file(s) not found in either layout:$S4X_MISS"
elif [ "$s4x_n" -ne 1 ]; then
  bad "S4X: FIXTURE BROKEN -- the six emitter files teach $s4x_n cross shard-line spelling(s) across $s4x_sites site(s), not one: [$(printf '%s' "$s4x_tpl" | tr '\n' '|')]"
else
  s4x_val="${s4x_tpl#shard: }"
  s4x_full="$(printf '%s' "$s4x_val" | sed -e 's/<K>/4/' -e 's/<ordinals>/1,2,3,4/')"
  s4x_drop="$(printf '%s' "$s4x_val" | sed -e 's/<K>/4/' -e 's/<ordinals>/1,2,3/')"
  s4x_row() { # <ledger> <name> <shard>
    row dev sonnet sonnet true true cp-epoch > "$WORK/$1"
    jq -nc --arg n "$2" --arg s "$3" '{v:1,sprint:900,name:$n,role:"adversary",model_bound:"opus",model_requested:"opus",
      role_contract_cited:true,role_file_readable:true,shard:$s,tool_use_id:"toolu_S4X"}' >> "$WORK/$1"
  }
  s4x_row cp-s4x-full.jsonl cp-s4x-full "$s4x_full"; s4x_row cp-s4x-drop.jsonl cp-s4x-drop "$s4x_drop"
  s4x_v() { # ledger -> rc=<n> cover=<n>
    local o rc c
    o="$(vsl "$VSL" --ledger "$WORK/$1" --sprint 900 --settings "$WORK/settings.json" 2>&1)"; rc=$?
    c="$(sed -n 's/^ *cover (S4): \([0-9]*\) one-cross.*/\1/p' <<<"$o" | head -1)"
    printf 'rc=%s cover=%s' "$rc" "${c:-none}"
  }
  s4x_f="$(s4x_v cp-s4x-full.jsonl)"; s4x_d="$(s4x_v cp-s4x-drop.jsonl)"
  if [ "$s4x_f" = "rc=0 cover=0" ] && [ "$s4x_d" = "rc=1 cover=1" ]; then
    ok "S4X: the one cross shard line [$s4x_val] the six emitter files teach at $s4x_sites site(s), instantiated at K=4, is judged by S4 -- every ordinal passes (rc=0, cover 0), one dropped refuses (rc=1, cover 1)"
  else
    bad "S4X: the role files' cross shard line [$s4x_val] is not bound to S4 -- full [$s4x_f] want [rc=0 cover=0], one ordinal dropped [$s4x_d] want [rc=1 cover=1]"
  fi
fi

# --- S3 ON THE GATE-1 REVIEWERS AND ON gate-2 qa, NOT ON dev -------------------------------------
# A code-reviewer or qa dispatch is a part of `partition-review-diff.sh --map`, the cross shard, or
# `shard: 1/1 <idx>`; never `shard: none (...)`. Gate 2 shards under the same files axis and joins
# with `merge-review-shards.sh --gate qa`, so qa is IN the shardable set. The allow direction is
# held by `dev`, a pinned role outside SHARD_ROLES carrying the same invented exception: without
# it a validator that judged EVERY role would pass every FAIL cell here. Settings PIN A MODEL for
# every role seeded, and no `team-roles/` directory sits beside settings-rev.json, so no party
# seat is derived here and the cells below can see SHARD_ROLES alone (the PT cells further down
# own the party-seat derivation).
# Every offender is Rule 19-clean (bound == pin, cited, readable) and sits after a dev epoch row,
# so S3 is the only route to its exit 1.
cat > "$WORK/settings-rev.json" <<'JSON'
{
  "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRoles": {
    "dev": { "model": "sonnet", "effort": "high" },
    "code-reviewer": { "model": "opus" },
    "code-reviewer-escalated": { "model": "opus" },
    "qa": { "model": "sonnet" },
    "remediator": { "model": "opus" }
  }
}
JSON
rvrow() { # role name shard [shard_raw]
  jq -nc --arg r "$1" --arg n "$2" --arg s "$3" --arg raw "${4:-}" \
    --arg b "$(jq -r --arg r "$1" '.aiDlcRoles[$r].model' "$WORK/settings-rev.json")" \
    '{v:1,sprint:900,name:$n,role:$r,model_bound:$b,model_requested:$b,
      role_contract_cited:true,role_file_readable:true,shard:$s,tool_use_id:("toolu_" + $n)}
     | if $raw == "" then . else . + {shard_raw:$raw} end'
}
for _r in code-reviewer code-reviewer-escalated qa remediator dev; do
  { row dev sonnet sonnet true true rv-epoch; rvrow "$_r" "rv-$_r" invalid-exception 'none (made up)'; } > "$WORK/rv-$_r.jsonl"
done
{ row dev sonnet sonnet true true rv-epoch; rvrow code-reviewer rv-ok '1/1 3'; } > "$WORK/rv-ok.jsonl"

# rv <script> <role|ok> -> FAIL1 | OK | rc=N
rv() {
  local o rc
  o="$(vsl "$1" --ledger "$WORK/rv-$2.jsonl" --sprint 900 --settings "$WORK/settings-rev.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 1 ] && grep -qF "role '$2' declared a serial exception" <<<"$o" \
     && grep -qF 'shard: none (made up)' <<<"$o" && grep -qF '(arm S3)' <<<"$o"; then printf 'FAIL1'
  elif [ "$rc" -eq 0 ] && grep -q 'OK: all 2 S900 spawn row' <<<"$o" \
     && grep -qF '0 FAILED on an invented serial exception (S3)' <<<"$o" \
     && ! grep -qF 'declared a serial exception' <<<"$o"; then printf 'OK'
  else printf 'rc=%s' "$rc"; fi
}
# The OK twin's positive conjunct: the 1/1 reviewer row is COUNTED as carrying a shard line.
rvok() {
  local o rc
  o="$(vsl "$1" --ledger "$WORK/rv-ok.jsonl" --sprint 900 --settings "$WORK/settings-rev.json" 2>&1)"; rc=$?
  if [ "$rc" -eq 0 ] && grep -qF '1 shardable row(s) carry a shard line, 0 FAILED' <<<"$o"; then printf 'OK'; else printf 'rc=%s' "$rc"; fi
}
rvvec() { printf '%s %s %s %s %s %s' "$(rv "$1" code-reviewer)" "$(rv "$1" code-reviewer-escalated)" \
  "$(rv "$1" qa)" "$(rv "$1" remediator)" "$(rvok "$1")" "$(rv "$1" dev)"; }
# The five membership cells, then the dev near-miss cell (R6).
RVGOT="$(rvvec "$VSL")"
set -- $RVGOT
[ "$1" = FAIL1 ] && ok "S3-R1 a code-reviewer row (model pinned, Rule 19-clean) with the invented 'shard: none (made up)' FAILS S3: exit 1, the role named, its shard_raw printed" \
  || bad "S3-R1 a code-reviewer row with an invented exception scored [$1], expected FAIL1"
[ "$2" = FAIL1 ] && ok "S3-R2 a code-reviewer-escalated row with the same invented exception FAILS S3 the same way" \
  || bad "S3-R2 a code-reviewer-escalated row with an invented exception scored [$2], expected FAIL1"
[ "$3" = FAIL1 ] && ok "S3-R3 a qa row (model pinned, so NOT a party seat) with the same invented exception FAILS S3 -- gate 2 shards and qa is in SHARD_ROLES; its control is S3-R6, a pinned dev row with the same seed, which is NOT judged" \
  || bad "S3-R3 a qa row with an invented exception scored [$3], expected FAIL1 -- qa is not being judged as shardable"
[ "$4" = FAIL1 ] && ok "S3-R4 a remediator row with the same invented exception FAILS S3 the same way" \
  || bad "S3-R4 the remediator row scored [$4], expected FAIL1"
[ "$5" = OK ] && ok "S3-R5 ALLOW twin: a code-reviewer row carrying 'shard: 1/1 3' exits 0 and is counted as carrying a shard line" \
  || bad "S3-R5 a code-reviewer row with 'shard: 1/1 3' scored [$5], expected OK"
[ "$6" = OK ] && ok "S3-R6 near-miss: a dev row (model pinned, outside SHARD_ROLES) with the same invented exception is NOT judged: exit 0, the OK row, 0 FAILED under S3 -- so the FAIL on qa above is about qa's membership, not about the seed" \
  || bad "S3-R6 the dev near-miss scored [$6], expected OK -- S3 judges a role outside SHARD_ROLES, so R3 proves nothing about membership"

# --- PARTY SEATS ARE DERIVED FROM THE ROLE FILE, AND A PERSONA WITH A MODEL IS STILL ONE ---------
# The shipped template gives cis/sm/tea/ux a model. The earlier derivation (an aiDlcRoles entry
# with NO model) then found no seat at all, and S1/S3 stopped judging every persona row with
# nothing printed. The seat is now read from the `team-roles/` directory beside --settings: a
# role file opening a line with `The lead spawns you as a party-mode persona`.
#
# THE ROLE FILES ARE COPIED FROM THE PRODUCER, NEVER RETYPED: the real tea.md (the seat) and the
# real dev.md (not a seat), from whichever layout this tree has. Three cells:
#   PT1  tea, MODEL-PINNED, Rule 19-clean, invented exception, team-roles beside settings -> FAIL1
#   PT2  dev near-miss with the same seed and the same settings                          -> OK
#   PT3  the PT1 ledger with NO team-roles beside settings -> the zero-seat WARN, tea unjudged, rc 0
PT_SRC=""
for _c in "$ROOT/core/team-roles" "$ROOT/.claude/team-roles"; do
  [ -f "$_c/tea.md" ] && [ -f "$_c/dev.md" ] && { PT_SRC="$_c"; break; }
done
mkdir -p "$WORK/pt/team-roles" "$WORK/pt-noroles"
cat > "$WORK/pt/settings.json" <<'JSON'
{
  "aiDlcModels": { "opus": "claude-opus-5[1m]", "sonnet": "claude-sonnet-5" },
  "aiDlcRoles": {
    "dev": { "model": "sonnet", "effort": "high" },
    "tea": { "model": "sonnet", "effort": "high" }
  }
}
JSON
cp "$WORK/pt/settings.json" "$WORK/pt-noroles/settings.json"
ptrow() { # role name
  jq -nc --arg r "$1" --arg n "$2" \
    '{v:1,sprint:900,name:$n,role:$r,model_bound:"sonnet",model_requested:"sonnet",
      role_contract_cited:true,role_file_readable:true,shard:"invalid-exception",
      shard_raw:"none (made up)",tool_use_id:("toolu_" + $n)}'
}
{ row dev sonnet sonnet true true pt-epoch; ptrow tea pt-tea; } > "$WORK/pt-tea.jsonl"
{ row dev sonnet sonnet true true pt-epoch; ptrow dev pt-dev; } > "$WORK/pt-dev.jsonl"
# ptvec <script> -> "PT1 PT2 PT3"
# ptcell <script> <ledger> <settings-dir> <role> -> FAIL1 | OK | OKW (OK with the zero-seat WARN) | rc=N
ptcell() {
  local o rc w=""
  o="$(vsl "$1" --ledger "$WORK/$2" --sprint 900 --settings "$WORK/$3/settings.json" 2>&1)"; rc=$?
  grep -qF 'no party seat was derived from' <<<"$o" && w=W
  if [ "$rc" -eq 1 ] && grep -qF "role '$4' declared a serial exception" <<<"$o" \
     && grep -qF '(arm S3)' <<<"$o"; then printf 'FAIL1'
  elif [ "$rc" -eq 0 ] && grep -q 'OK: all 2 S900 spawn row' <<<"$o" \
     && ! grep -qF 'declared a serial exception' <<<"$o"; then printf 'OK%s' "$w"
  else printf 'rc=%s' "$rc"; fi
}
# PT2 owns the near-miss and nothing about the WARN, so its cell drops the W: the WARN is
# PT3's subject, not PT2's.
ptvec() { local c2; c2="$(ptcell "$1" pt-dev.jsonl pt dev)"
  printf '%s %s %s' "$(ptcell "$1" pt-tea.jsonl pt tea)" "${c2%W}" "$(ptcell "$1" pt-tea.jsonl pt-noroles tea)"; }
if [ -z "$PT_SRC" ]; then
  bad "FIXTURE BROKEN: no team-roles directory carrying tea.md and dev.md in either layout under $ROOT -- the party-seat cells have no producer to copy"
elif ! grep -q '^The lead spawns you as a party-mode persona' "$PT_SRC/tea.md" \
     || grep -q '^The lead spawns you as a party-mode persona' "$PT_SRC/dev.md"; then
  bad "FIXTURE STALE: the real tea.md no longer opens a line with the persona sentence, or the real dev.md does -- the derivation's anchor moved, so these cells would test a seat set the shipped tree does not have"
else
  cp "$PT_SRC/tea.md" "$PT_SRC/dev.md" "$WORK/pt/team-roles/"
  PTGOT="$(ptvec "$VSL")"
  set -- $PTGOT
  [ "$1" = FAIL1 ] && ok "PT1 a tea row whose role PINS a model (the shipped template's persona shape), Rule 19-clean, with an invented exception FAILS S3 -- the seat is derived from the real tea.md beside --settings" \
    || bad "PT1 a model-pinned tea row with an invented exception scored [$1], expected FAIL1 -- a persona with a model has fallen out of the shardable set"
  [ "$2" = OK ] && ok "PT2 near-miss: a dev row with the same seed against the same settings and role files is NOT judged (exit 0, the OK row) -- so PT1 is about tea's seat, not about the seed" \
    || bad "PT2 the dev near-miss scored [$2], expected OK"
  [ "$3" = OKW ] && ok "PT3 the PT1 ledger against settings with NO team-roles beside it: the zero-seat WARN prints and tea is not judged -- an empty seat set is announced, never silent" \
    || bad "PT3 with no role directory the run scored [$3], expected OKW -- an empty seat derivation is silent"

  # PS: THE SHIPPED SEAT SET. The derivation only WARNs when it finds no seat, so losing ONE
  # persona (a reworded sentence in one role file) drops it from S1/S3 behind a normal-looking
  # seat line. This cell runs the shipped validator over EVERY real role file and requires the
  # seat line to name exactly the four personas the template declares.
  pscell() { # <team-roles dir> -> the derived seat list, or rc=N
    local d o rc
    d="$(dirname "$1")"
    o="$(vsl "$VSL" --ledger "$WORK/pt-dev.jsonl" --sprint 900 --settings "$d/settings.json" 2>&1)"; rc=$?
    [ "$rc" -eq 0 ] || { printf 'rc=%s' "$rc"; return; }
    sed -n 's/^  party seats judged as shardable: \(.*\) (derived from .*$/\1/p' <<<"$o"
  }
  # The four names are the DISTRIBUTION's persona set. On a consumer, .claude/team-roles may carry a
  # persona of the consumer's own with the same sentence, which is correct there, so PS runs only
  # where the role files are core's.
  if [ "$PT_SRC" != "$ROOT/core/team-roles" ]; then
    printf '  SKIP  PS the shipped seat set: role files are %s, not the distribution layout\n' "$PT_SRC"
  else
  mkdir -p "$WORK/ps/team-roles"
  cp "$PT_SRC"/*.md "$WORK/ps/team-roles/"
  cp "$WORK/pt/settings.json" "$WORK/ps/settings.json"
  PSGOT="$(pscell "$WORK/ps/team-roles")"
  [ "$PSGOT" = "cis sm tea ux" ] && ok "PS the shipped role files derive exactly the four persona seats [cis sm tea ux]" \
    || bad "PS the shipped role files derive the seat set [$PSGOT], expected [cis sm tea ux] -- a persona has lost (or a non-persona gained) the line-start sentence, and S1/S3 judge a different set with no WARN"
  fi
fi

# ============================================================================
# THE PIN IN FORCE AT DISPATCH. A guard-written row carries `tier_pinned`, the pin key the
# guard resolved when it dispatched. Such a row is judged against THAT pin, by the model its
# teammate's own transcript recorded (joined by tool_use_id); today's settings only decide a
# NOTE saying the pin changed since. A row WITHOUT the field keeps the gate-time comparison
# (arm 4 above, unchanged). Measured on the reference consumer: one mid-sprint pin commit
# moved Check 22 from 67 FAILs to 288 on the same ledger, every added one a correct dispatch.
#
# FIVE CELLS. Every ledger opens with an EPOCH
# row that is not the subject: a `tea` dispatch whose role pinned nothing at dispatch
# (`tier_pinned: null`) and pins nothing now -- UNPINNED on every implementation, so it can
# move no cell, and the subject is never the ledger's first row.
# `effort_bound` is null throughout so the effort arm reads UNDECLARED and cannot entangle.
# ============================================================================
trow() { # role tier(""=null) tool_use_id bound name
  jq -nc --arg r "$1" --arg tp "$2" --arg t "$3" --arg b "$4" --arg n "$5" \
    '{v:1, sprint:900, name:$n, role:$r, model_pinned:null,
      tier_pinned:(if $tp == "" then null else $tp end),
      model_requested:$b, model_bound:$b, effort_bound:null,
      role_contract_cited:true, contract_via:"prompt", role_file_readable:true,
      definition_bound:false, definition_stale:false, name_stripped:null,
      tool_use_id:(if $t == "" then null else $t end), shard:null}'
}
trow tea '' toolu_TEPOCH inherit t-epoch                  > "$WORK/t-post.jsonl"
trow dev sonnet toolu_TPOST sonnet t-postpin             >> "$WORK/t-post.jsonl"
{ prow toolu_TEPOCH medium claude-sonnet-5 2.1.269
  prow toolu_TPOST  high   claude-sonnet-5 2.1.269; }     > "$WORK/t-post.probe"
trow tea '' toolu_TEPOCH inherit t-epoch                  > "$WORK/t-dis.jsonl"
trow dev sonnet toolu_TDIS sonnet t-disagree             >> "$WORK/t-dis.jsonl"
{ prow toolu_TEPOCH medium claude-sonnet-5 2.1.269
  prow toolu_TDIS   high   'claude-opus-5[1m]' 2.1.269; } > "$WORK/t-dis.probe"
# The unjoined row's probe carries rows for OTHER dispatches: an empty probe file would let a
# reader that never opened it score the same way.
trow tea '' toolu_TEPOCH inherit t-epoch                  > "$WORK/t-pend.jsonl"
trow dev sonnet toolu_TPEND sonnet t-pending             >> "$WORK/t-pend.jsonl"
{ prow toolu_TEPOCH medium claude-sonnet-5 2.1.269
  prow toolu_TELSE  high   claude-sonnet-5 2.1.269; }     > "$WORK/t-pend.probe"
# KEY PRESENT AND NULL: dev pinned nothing when this ran, and `settings.json` pins it now.
# Not legacy -- the guard recorded the pin and it was none -- so it must NOTE, never FAIL.
trow tea '' toolu_TEPOCH inherit t-epoch                  > "$WORK/t-null.jsonl"
trow dev '' toolu_TNULL inherit t-null                   >> "$WORK/t-null.jsonl"
{ prow toolu_TEPOCH medium claude-sonnet-5 2.1.269
  prow toolu_TNULL  high   claude-sonnet-5 2.1.269; }     > "$WORK/t-null.probe"

# CONTROL: the two settings files must disagree on dev's pin, or the post-pin cells ask one
# question twice.
T_OLD="$(jq -r '.aiDlcRoles.dev.model' "$WORK/settings.json")"
T_NEW="$(jq -r '.aiDlcRoles.dev.model' "$WORK/repinned.json")"
if [ "$T_OLD" = "sonnet" ] && [ "$T_NEW" = "opus" ]; then
  ok "T CONTROL: settings.json pins dev '$T_OLD' and repinned.json pins it '$T_NEW' -- the pin-change cells below have two sides that differ"
else
  bad "T CONTROL is dead: dev pins '$T_OLD' and '$T_NEW'; the post-pin cells cannot discriminate"
fi

trun() { # script ledger probe settings -> "<rc>\n<output>"
  local o r
  o="$(vsl "$1" --ledger "$WORK/$2" --sprint 900 --settings "$WORK/$4" --probe "$WORK/$3" 2>&1)"; r=$?
  printf '%s\n%s' "$r" "$o"
}
tvec() { # script -> five cells: post postctl dis pend null
  local S="$1" R c=""
  # post: a correct dispatch under the OLD pin, gated after the pin changed -> NOTE, not FAIL.
  R="$(trun "$S" t-post.jsonl t-post.probe repinned.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -q 'NOTE: \[t-postpin\] was dispatched under' <<<"$R" \
     && grep -q 'tier_pinned, 1 verified' <<<"$R" && ! grep -q '^FAIL: \[' <<<"$R"
  then c="post:noted"; else c="post:$(ercv "$R")"; fi
  # postctl: the SAME ledger with no pin change -> verified and NO NOTE, so the NOTE above keys
  # on the change rather than firing on every tier row.
  R="$(trun "$S" t-post.jsonl t-post.probe settings.json)"
  if [ "$(ercv "$R")" -eq 0 ] && ! grep -q 'was dispatched under' <<<"$R" \
     && grep -q 'tier_pinned, 1 verified' <<<"$R"
  then c="$c postctl:quiet"; else c="$c postctl:$(ercv "$R")"; fi
  # dis: pinned sonnet at dispatch and its own transcript ran opus -> FAIL, naming both, with
  # the clearing path. Run with NO pin change, so a current-settings reader also fails it.
  R="$(trun "$S" t-dis.jsonl t-dis.probe settings.json)"
  if [ "$(ercv "$R")" -eq 1 ] && grep -q 'FAIL: \[t-disagree\]' <<<"$R" \
     && grep -qF "records model='claude-opus-5[1m]'" <<<"$R" && grep -qF -- "$DISP" <<<"$R"
  then c="$c dis:failed"; else c="$c dis:$(ercv "$R")"; fi
  # pend: no probe row joins -> PENDING and counted, never FAIL, even across a pin change.
  R="$(trun "$S" t-pend.jsonl t-pend.probe repinned.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -q '1 awaiting a transcript model' <<<"$R" \
     && ! grep -q '^FAIL: \[' <<<"$R"
  then c="$c pend:pending"; else c="$c pend:$(ercv "$R")"; fi
  # null: pinned nothing at dispatch, pinned now -> NOTE naming <none>, never FAIL.
  R="$(trun "$S" t-null.jsonl t-null.probe settings.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -qF "NOTE: [t-null] was dispatched under aiDlcRoles.dev.model='<none>'" <<<"$R" \
     && ! grep -q '^FAIL: \[' <<<"$R"
  then c="$c null:noted"; else c="$c null:$(ercv "$R")"; fi
  printf '%s' "$c"
}
T_EXPECTED="post:noted postctl:quiet dis:failed pend:pending null:noted"
tmoved() { local got="$1" i=1 e m out=""
  for e in $T_EXPECTED; do m="$(printf '%s' "$got" | cut -d' ' -f$i)"
    [ "$e" != "$m" ] && out="$out ${e%%:*}"; i=$((i+1)); done
  printf '%s' "${out# }"; }

TGOT="$(tvec "$VSL")"
if [ "$TGOT" = "$T_EXPECTED" ]; then
  ok "T1-T5 a row carrying tier_pinned is judged against the pin in force AT ITS DISPATCH: a correct pre-change dispatch gated after a pin change is NOTED and not failed (and the same ledger with no change is quiet), a transcript model disagreeing with tier_pinned FAILS with the clearing path, an unjoined row is PENDING across a pin change, and a role that pinned nothing at dispatch is NOTED, not judged against today's pin"
else
  bad "T1-T5: expected [$T_EXPECTED], got [$TGOT] (differing: $(tmoved "$TGOT"))"
fi

# LEGACY ROWS ARE UNCHANGED, and arm 4 above is that assertion (same row, two configs, two
# verdicts). This adds that such a row is COUNTED as legacy, so a run whose every row predates
# the field cannot read like one whose every row was judged at dispatch.
R="$(trun "$VSL" clean.jsonl t-post.probe settings.json)"
if grep -q '0 row(s) carry tier_pinned' <<<"$R" && grep -q '2 legacy row(s) without tier_pinned' <<<"$R"; then
  ok "  and rows without tier_pinned are counted as legacy, judged against today's pin as before"
else
  bad "  legacy rows were not counted as legacy: $R"
fi

# ============================================================================
# THE PIN KEY IS NOT THE MODEL. A consumer key `fast` naming `claude-sonnet-5-5` is not a
# substring of the model it resolves to, so comparing the transcript model against the KEY alone
# failed a teammate that ran exactly the model its role pinned. The tier arm retries a miss
# against the RESOLVED string: the row's `model_pinned`, else `aiDlcModels[<key>]` from settings.
# FOUR CELLS: resolved via model_pinned, resolved via settings (model_pinned null), a genuinely
# different model under the same key (must still FAIL), and a `<synthetic>` transcript model
# (no model produced the turn: PENDING, never FAIL).
# ============================================================================
cat > "$WORK/settings-fast.json" <<'JSON'
{"aiDlcModels":{"fast":"claude-sonnet-5-5","opus":"claude-opus-5-5"},
 "aiDlcRoles":{"dev":{"model":"fast"},"tea":{}}}
JSON
krow() { # tool_use_id model_pinned(""=null) name
  trow dev fast "$1" claude-sonnet-5-5 "$3" | jq -c --arg mp "$2" '.model_pinned = (if $mp == "" then null else $mp end)'
}
trow tea '' toolu_TEPOCH inherit t-epoch          > "$WORK/k-mp.jsonl";  krow toolu_KMP  claude-sonnet-5-5 k-modelpinned >> "$WORK/k-mp.jsonl"
trow tea '' toolu_TEPOCH inherit t-epoch          > "$WORK/k-set.jsonl"; krow toolu_KSET ''                k-settings    >> "$WORK/k-set.jsonl"
trow tea '' toolu_TEPOCH inherit t-epoch          > "$WORK/k-dis.jsonl"; krow toolu_KDIS claude-sonnet-5-5 k-disagree    >> "$WORK/k-dis.jsonl"
trow tea '' toolu_TEPOCH inherit t-epoch          > "$WORK/k-syn.jsonl"; krow toolu_KSYN claude-sonnet-5-5 k-synthetic   >> "$WORK/k-syn.jsonl"
{ prow toolu_TEPOCH medium claude-sonnet-5-5 2.1.269; prow toolu_KMP  high claude-sonnet-5-5 2.1.269; } > "$WORK/k-mp.probe"
{ prow toolu_TEPOCH medium claude-sonnet-5-5 2.1.269; prow toolu_KSET high claude-sonnet-5-5 2.1.269; } > "$WORK/k-set.probe"
{ prow toolu_TEPOCH medium claude-sonnet-5-5 2.1.269; prow toolu_KDIS high claude-opus-5     2.1.269; } > "$WORK/k-dis.probe"
{ prow toolu_TEPOCH medium claude-sonnet-5-5 2.1.269; prow toolu_KSYN high '<synthetic>'     2.1.269; } > "$WORK/k-syn.probe"
# CONTROL: the key must NOT be a substring of the model, or every cell below passes on the key.
case "claude-sonnet-5-5" in *fast*) bad "K CONTROL is dead: the key 'fast' is a substring of its model" ;;
  *) ok "K CONTROL: the pin key 'fast' is not a substring of 'claude-sonnet-5-5', so a key-only comparison cannot verify these rows" ;; esac
kvec() { # script -> four cells: mp set dis syn
  local S="$1" R c=""
  R="$(trun "$S" k-mp.jsonl k-mp.probe settings-fast.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -q 'tier_pinned, 1 verified' <<<"$R" && ! grep -q '^FAIL: \[' <<<"$R"
  then c="mp:verified"; else c="mp:$(ercv "$R")"; fi
  R="$(trun "$S" k-set.jsonl k-set.probe settings-fast.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -q 'tier_pinned, 1 verified' <<<"$R" && ! grep -q '^FAIL: \[' <<<"$R"
  then c="$c set:verified"; else c="$c set:$(ercv "$R")"; fi
  R="$(trun "$S" k-dis.jsonl k-dis.probe settings-fast.json)"
  if [ "$(ercv "$R")" -eq 1 ] && grep -q 'FAIL: \[k-disagree\]' <<<"$R" && grep -qF "records model='claude-opus-5'" <<<"$R"
  then c="$c dis:failed"; else c="$c dis:$(ercv "$R")"; fi
  R="$(trun "$S" k-syn.jsonl k-syn.probe settings-fast.json)"
  if [ "$(ercv "$R")" -eq 0 ] && grep -q '1 awaiting a transcript model' <<<"$R" && ! grep -q '^FAIL: \[' <<<"$R"
  then c="$c syn:pending"; else c="$c syn:$(ercv "$R")"; fi
  printf '%s' "$c"
}
K_EXPECTED="mp:verified set:verified dis:failed syn:pending"
kmoved() { local got="$1" i=1 e m out=""
  for e in $K_EXPECTED; do m="$(printf '%s' "$got" | cut -d' ' -f$i)"
    [ "$e" != "$m" ] && out="$out ${e%%:*}"; i=$((i+1)); done
  printf '%s' "${out# }"; }
KGOT="$(kvec "$VSL")"
if [ "$KGOT" = "$K_EXPECTED" ]; then
  ok "K1-K4 a custom pin key is matched through the model it resolves to: verified by the row's model_pinned and, with that null, by aiDlcModels[key]; a different model under the same key still FAILS; a <synthetic> transcript model is PENDING"
else
  bad "K1-K4: expected [$K_EXPECTED], got [$KGOT] (differing: $(kmoved "$KGOT"))"
fi
# ============================================================================
# REMEDIATION BY REPAIR (BL-842; operator rulings: "remediation-only for those two", and S4 added).
# A violating row V of a RULED class -- `cite` (Rule 19(b), role_contract_cited=false), `shard`
# (arm S3, an invented serial exception) or `cover` (arm S4, a one-cross brief missing an ordinal)
# -- stops being a violation when a LATER row R of the SAME sprint and the SAME role, whose brief
# carried `remediates: <V's key>`, RAN (its tool_use_id joins subagent-context.jsonl) and is itself
# CLEAN on V's class. The validator then exits 0, prints `REMEDIATED: <V> by <R> (<class>)` and
# counts `remediated=<n>` on COUNTS -- the history the PASS carries.
#
# EVERY JOIN KEY HAS ITS OWN NEAR-MISS, and each near-miss is ONE property away from a REM world:
# role, sprint, line order, ruled class, R's cleanliness per class, R having run, the guard's
# `remediates_invalid` record, R carrying no tool_use_id, a V name that is ambiguous, `none (3)`
# offered as a class (ii) remedy, and a same-role clean R that names nothing (laundering). Each
# asserts exit 1 AND that V's own FAIL line is still printed and carries V's tool_use_id, and that
# no REMEDIATED line names V -- so a validator that exits 1 for some OTHER reason (R's own dirt in
# the dirty-R worlds) does not score the cell. The REM cells assert the EXACT line and the count,
# so an `exit 0` stub fails all three.
#
# THE ORDER WORLD CONTRADICTS `ts`. R sits before V in the file but carries the later `ts`: a
# validator ordering by `ts` remediates, one ordering by ledger line does not. Without the
# contradiction the cell could not tell the two apart.
#
# SEEDS USE `row`, NOT `erow`. `erow` sets effort_bound, and with the context file on the command
# line the effort arm would compare it against the context row and entangle these cells with the
# E-series. Every world opens with an epoch row, so V is never the first row.
# ============================================================================
# The texts below are the validator's; spelled once.
RM_CTX_FLAG='--context'
RM_AMBIG='use the tool_use_id'
RM_INVALID='remediates_invalid'
mkdir -p "$WORK/rm"
rmb() { # role -> the model the settings block pins it to (so no row here is a tier mismatch unless it says so)
  case "$1" in dev) printf sonnet ;; *) printf opus ;; esac
}
rrow() { # sprint role name cited readable tool_use_id [jq-filter]
  jq -nc --argjson s "$1" --arg r "$2" --arg n "$3" --argjson c "$4" --argjson k "$5" --arg t "$6" \
    --arg b "$(rmb "$2")" \
    '{v:1, sprint:$s, name:$n, role:$r, model_bound:$b, model_requested:$b,
      role_contract_cited:$c, role_file_readable:$k,
      tool_use_id:(if $t == "" then null else $t end)} | '"${7:-.}"
}
rctx() { # tool_use_id... -> context rows, as SubagentStop writes them
  local t; for t in "$@"; do prow "$t" high claude-sonnet-5 2.1.269; done
}
# world <name> : the ledger is read from stdin; the context file is written by the caller.
world() { cat > "$WORK/rm/$1.jsonl"; }
RMEP() { rrow 900 dev r-epoch true true toolu_REPOCH; }
RMS='. + {shard:"invalid-exception", shard_raw:"none (serial cross-file repair: a, b)"}'
RMC='. + {shard:"cross/4 g1/1 1,2,3"}'

# --- the three REMEDIATED worlds (one per ruled class) ---
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 dev r-r1 true  true toolu_R1 '. + {remediates:"toolu_V1"}'; } | world rem-cite
rctx toolu_REPOCH toolu_V1 toolu_R1 > "$WORK/rm/rem-cite.ctx"
{ RMEP; rrow 900 adversary r-v2 true true toolu_V2 "$RMS"
        rrow 900 adversary r-r2 true true toolu_R2 '. + {shard:"1/1 3", remediates:"toolu_V2"}'; } | world rem-shard
rctx toolu_REPOCH toolu_V2 toolu_R2 > "$WORK/rm/rem-shard.ctx"
{ RMEP; rrow 900 adversary r-v3 true true toolu_V3 "$RMC"
        rrow 900 adversary r-r3 true true toolu_R3 '. + {shard:"cross/4 g1/1 1,2,3,4", remediates:"toolu_V3"}'; } | world rem-cover
rctx toolu_REPOCH toolu_V3 toolu_R3 > "$WORK/rm/rem-cover.ctx"

# --- near-misses, each one property from rem-cite unless it says otherwise ---
# R of a different role (protected-path-editor, clean, pinned and bound opus).
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 protected-path-editor r-r1 true true toolu_R1 '. + {remediates:"toolu_V1"}'; } | world nm-role
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-role.ctx"
# R in a different sprint (and its context row says so).
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 901 dev r-r1 true  true toolu_R1 '. + {remediates:"toolu_V1"}'; } | world nm-sprint
{ rctx toolu_REPOCH toolu_V1; rctx toolu_R1 | jq -c '.sprint = 901'; } > "$WORK/rm/nm-sprint.ctx"
# R EARLIER than V in line order, with a LATER ts: line order and ts disagree on purpose.
{ RMEP; rrow 900 dev r-r1 true  true toolu_R1 '. + {remediates:"toolu_V1", ts:"2026-10-02T00:00:00Z"}'
        rrow 900 dev r-v1 false true toolu_V1 '. + {ts:"2026-10-01T00:00:00Z"}'; } | world nm-order
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-order.ctx"
# V of a NON-ruled class: a Rule 19(a) tier mismatch (dev bound opus), otherwise clean.
{ RMEP; rrow 900 dev r-vt true true toolu_VT '. + {model_bound:"opus", model_requested:"opus"}'
        rrow 900 dev r-r1 true true toolu_R1 '. + {remediates:"toolu_VT"}'; } | world nm-tier
rctx toolu_REPOCH toolu_VT toolu_R1 > "$WORK/rm/nm-tier.ctx"
# R itself dirty on V's class: class (i), class (ii) (hand-seeded; a current guard never writes
# an invalid-exception row) and arm S4 (R's brief still missing an ordinal).
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 dev r-r1 false true toolu_R1 '. + {remediates:"toolu_V1"}'; } | world nm-dirty-cite
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-dirty-cite.ctx"
{ RMEP; rrow 900 adversary r-v2 true true toolu_V2 "$RMS"
        rrow 900 adversary r-r2 true true toolu_R2 '. + {shard:"invalid-exception", shard_raw:"none (made up)", remediates:"toolu_V2"}'; } | world nm-dirty-shard
cp "$WORK/rm/rem-shard.ctx" "$WORK/rm/nm-dirty-shard.ctx"
{ RMEP; rrow 900 adversary r-v3 true true toolu_V3 "$RMC"
        rrow 900 adversary r-r3 true true toolu_R3 '. + {shard:"cross/4 g1/1 1,2", remediates:"toolu_V3"}'; } | world nm-dirty-cover
cp "$WORK/rm/rem-cover.ctx" "$WORK/rm/nm-dirty-cover.ctx"
# R never RAN: the context file carries a row for a DIFFERENT dispatch, never an empty file.
cp "$WORK/rm/rem-cite.jsonl" "$WORK/rm/nm-pending.jsonl"
rctx toolu_REPOCH toolu_V1 toolu_SOMEONE_ELSE > "$WORK/rm/nm-pending.ctx"
# The guard recorded TWO `remediates:` lines: `remediates_invalid` in place of `remediates`.
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 dev r-r1 true  true toolu_R1 '. + {remediates_invalid:"multiple"}'; } | world nm-invalid
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-invalid.ctx"
# R carries no tool_use_id: it can neither be joined nor named, so a name is no key for R.
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 dev r-r1 true  true ''        '. + {remediates:"toolu_V1"}'; } | world nm-namekey
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-namekey.ctx"
# V named by `name` (name != role), and two violating rows carry that name.
{ RMEP; rrow 900 dev r-dup false true toolu_VD1
        rrow 900 dev r-dup false true toolu_VD2
        rrow 900 dev r-r1  true  true toolu_R1 '. + {remediates:"r-dup"}'; } | world nm-ambig
rctx toolu_REPOCH toolu_VD1 toolu_VD2 toolu_R1 > "$WORK/rm/nm-ambig.ctx"
# `none (3)` offered as a class (ii) remedy: a cited exception is a self-declaration, not a repair.
{ RMEP; rrow 900 adversary r-v2 true true toolu_V2 "$RMS"
        rrow 900 adversary r-r2 true true toolu_R2 '. + {shard:"none (3)", remediates:"toolu_V2"}'; } | world nm-none3
cp "$WORK/rm/rem-shard.ctx" "$WORK/rm/nm-none3.ctx"
# LAUNDERING: a later clean R of the same role that names nothing.
{ RMEP; rrow 900 dev r-v1 false true toolu_V1
        rrow 900 dev r-r1 true  true toolu_R1; } | world nm-launder
cp "$WORK/rm/rem-cite.ctx" "$WORK/rm/nm-launder.ctx"
# D2: V is uncited AND unreadable, R is clean. The cite increment is remediated; the unreadable
# one is not, so the run still exits 1 -- naming the unreadable violation AND printing the pair.
{ RMEP; rrow 900 dev r-vd false false toolu_VD
        rrow 900 dev r-rd true  true  toolu_RD '. + {remediates:"toolu_VD"}'; } | world d2
rctx toolu_REPOCH toolu_VD toolu_RD > "$WORK/rm/d2.ctx"

rmrun() { # script world -> "<rc>\n<output>"
  local o r
  o="$(vsl "$1" --ledger "$WORK/rm/$2.jsonl" --sprint 900 --settings "$WORK/settings.json" "$RM_CTX_FLAG" "$WORK/rm/$2.ctx" 2>&1)"; r=$?
  printf '%s\n%s' "$r" "$o"
}
# rmrem <script> <world> <V> <R> <class> -> REM | <world>:<why>
rmrem() {
  local R rc; R="$(rmrun "$1" "$2")"; rc="$(ercv "$R")"
  if [ "$rc" -eq 0 ] && grep -qxF "REMEDIATED: $3 by $4 ($5)" <<<"$R" && grep -qF 'remediated=1' <<<"$R"
  then printf 'REM'; else printf '%s:rc=%s' "$2" "$rc"; fi
}
# rmref <script> <world> <V-name> <V-id> [extra literal] [fail token] -> REF | <world>:<why>
# V's own FAIL block is still there and carries V's id, and no REMEDIATED line names V. The
# tier FAIL text is unchanged by this release and prints `[<name>]` only, so the tier world passes
# its own class phrase as the token its FAIL block must carry instead of the id.
rmref() {
  local R rc fl; R="$(rmrun "$1" "$2")"; rc="$(ercv "$R")"
  # V's FAIL BLOCKS: each `FAIL: [<V>]` line and the indented continuation lines under it.
  fl="$(awk -v h="FAIL: [$3]" 'index($0, h) == 1 { p = 1; print; next } p && /^      / { print; next } { p = 0 }' <<<"$R")"
  if [ "$rc" -ne 1 ]; then printf '%s:rc=%s' "$2" "$rc"; return; fi
  [ -n "$fl" ] && grep -qF -- "${6:-$4}" <<<"$fl" || { printf '%s:noVfail' "$2"; return; }
  grep -qF "REMEDIATED: $4 " <<<"$R" && { printf '%s:remediated' "$2"; return; }
  if [ -n "${5:-}" ] && ! grep -qF -- "$5" <<<"$R"; then printf '%s:noextra' "$2"; return; fi
  printf 'REF'
}
# rmd2 <script> -> D2 | d2:<why>
rmd2() {
  local R rc; R="$(rmrun "$1" d2)"; rc="$(ercv "$R")"
  if [ "$rc" -ne 1 ]; then printf 'd2:rc=%s' "$rc"; return; fi
  grep -qF 'FAIL: [r-vd] role_file_readable=false' <<<"$R" || { printf 'd2:nounread'; return; }
  grep -qF 'FAIL: [r-vd] role_contract_cited=false' <<<"$R" && { printf 'd2:citefail'; return; }
  grep -qxF 'REMEDIATED: toolu_VD by toolu_RD (cite)' <<<"$R" && grep -qF 'remediated=1' <<<"$R" \
    || { printf 'd2:nopair'; return; }
  printf 'D2'
}
rvec() { # script -> one cell per world, in R_NAMES order
  local S="$1" n c out=""
  for n in $R_NAMES; do
    case "$n" in
      rem-cite)        c="$(rmrem "$S" rem-cite  toolu_V1 toolu_R1 cite)" ;;
      rem-shard)       c="$(rmrem "$S" rem-shard toolu_V2 toolu_R2 shard)" ;;
      rem-cover)       c="$(rmrem "$S" rem-cover toolu_V3 toolu_R3 cover)" ;;
      nm-role)         c="$(rmref "$S" nm-role        r-v1 toolu_V1)" ;;
      nm-sprint)       c="$(rmref "$S" nm-sprint      r-v1 toolu_V1)" ;;
      nm-order)        c="$(rmref "$S" nm-order       r-v1 toolu_V1)" ;;
      nm-tier)         c="$(rmref "$S" nm-tier        r-vt toolu_VT 'Rule 19(a) tier' 'Rule 19(a) tier')" ;;
      nm-dirty-cite)   c="$(rmref "$S" nm-dirty-cite  r-v1 toolu_V1)" ;;
      nm-dirty-shard)  c="$(rmref "$S" nm-dirty-shard r-v2 toolu_V2)" ;;
      nm-dirty-cover)  c="$(rmref "$S" nm-dirty-cover r-v3 toolu_V3)" ;;
      nm-pending)      c="$(rmref "$S" nm-pending     r-v1 toolu_V1 'pending-remedy=1')" ;;
      nm-invalid)      c="$(rmref "$S" nm-invalid     r-v1 toolu_V1 "$RM_INVALID")" ;;
      nm-namekey)      c="$(rmref "$S" nm-namekey     r-v1 toolu_V1 'pending-remedy=0')" ;;
      nm-ambig)        c="$(rmref "$S" nm-ambig       r-dup toolu_VD1 "$RM_AMBIG")" ;;
      nm-none3)        c="$(rmref "$S" nm-none3       r-v2 toolu_V2)" ;;
      nm-launder)      c="$(rmref "$S" nm-launder     r-v1 toolu_V1)" ;;
      d2)              c="$(rmd2 "$S")" ;;
    esac
    out="$out $c"
  done
  printf '%s' "${out# }"
}
R_EXPECTED="REM REM REM REF REF REF REF REF REF REF REF REF REF REF REF REF D2"
R_NAMES="rem-cite rem-shard rem-cover nm-role nm-sprint nm-order nm-tier nm-dirty-cite nm-dirty-shard nm-dirty-cover nm-pending nm-invalid nm-namekey nm-ambig nm-none3 nm-launder d2"
rmoved() { local got="$1" i=1 e m n out=""
  for e in $R_EXPECTED; do m="$(printf '%s' "$got" | cut -d' ' -f$i)"; n="$(printf '%s' "$R_NAMES" | cut -d' ' -f$i)"
    [ "$e" != "$m" ] && out="$out $n"; i=$((i+1)); done
  printf '%s' "${out# }"; }
RGOT="$(rvec "$VSL")"
if [ "$RGOT" = "$R_EXPECTED" ]; then
  ok "R1-R17 remediation by repair: a later clean re-dispatch naming V clears V for class cite, shard and cover (exit 0, the exact REMEDIATED line, remediated=1); V still FAILS, by its own tool_use_id, when R is of another role, another sprint, EARLIER in line order (with a later ts), names a tier-mismatch V, is itself dirty on V's class (cite, shard, cover), never ran (pending-remedy=1), carries remediates_invalid, has no tool_use_id, names an ambiguous V name, offers none (3), or names nothing; and remediation clears only V's cite increment, never its unreadable one"
else
  bad "R1-R17: expected [$R_EXPECTED], got [$RGOT] (differing: $(rmoved "$RGOT"))"
fi

# ============================================================================
# W1-W4: the --escalations join (exit 4, RECORDED). One ledger: a clean epoch row, then V, an
# unread-role row carrying tool_use_id toolu_ESC1 (its name r-esc is unique, so it is a key too,
# and no entry below mentions it). One pending.md per channel, each one property from W1's:
#   W1 a current-sprint OVERRIDDEN entry names toolu_ESC1 as a whole token -> exit 4
#   W2 the same entry names the epoch row's toolu_REPOCH instead          -> exit 1
#   W3 W1's entry with Status DECIDED_AUTONOMOUSLY                         -> exit 1
#   W4 W1's entry names toolu_ESC10, which contains V's id but is not it   -> exit 1
# Every arm requires its VIOLATION line and the `violations=1` total to APPEAR.
# ============================================================================
{ RMEP; rrow 900 dev r-esc true false toolu_ESC1; } | world esc
rctx toolu_REPOCH toolu_ESC1 > "$WORK/rm/esc.ctx"
ESC_HDR='[S900-CHECK22-UNREAD-ROLE-OVERRIDE] dev ran with no readable role file'
escmd() { # status token -> one pending.md
  printf '# Escalations\n\n## %s\n\n**Status:** %s\n\nThe dispatch %s ran with no contract; the operator accepted it.\n' \
    "$ESC_HDR" "$1" "$2"
}
escmd OVERRIDDEN toolu_ESC1           > "$WORK/rm/esc-w1.md"
escmd OVERRIDDEN toolu_REPOCH         > "$WORK/rm/esc-w2.md"
escmd DECIDED_AUTONOMOUSLY toolu_ESC1 > "$WORK/rm/esc-w3.md"
escmd OVERRIDDEN toolu_ESC10          > "$WORK/rm/esc-w4.md"
escrun() { # pending-file -> "<rc>\n<output>"
  local o r
  o="$(vsl "$VSL" --ledger "$WORK/rm/esc.jsonl" --sprint 900 --settings "$WORK/settings.json" "$RM_CTX_FLAG" "$WORK/rm/esc.ctx" --escalations "$WORK/rm/$1.md" 2>&1)"; r=$?
  printf '%s\n%s' "$r" "$o"
}
TAB="$(printf '\t')"
# escnamed: rc 4, the RECORDED line, the one VIOLATION line carrying the header, violations=1.
escnamed() {
  local R rc; R="$(escrun "$1")"; rc="$(ercv "$R")"
  [ "$rc" = 4 ] || { printf '%s:rc=%s' "$1" "$rc"; return; }
  grep -qxF "VIOLATION${TAB}toolu_ESC1${TAB}unread${TAB}${ESC_HDR}" <<<"$R" || { printf '%s:noviol' "$1"; return; }
  [ "$(grep -c '^VIOLATION' <<<"$R")" = 1 ] || { printf '%s:violcount' "$1"; return; }
  grep -qxF '  violations=1' <<<"$R" || { printf '%s:nototal' "$1"; return; }
  grep -qF 'RECORDED: every one of the 1 violation(s)' <<<"$R" || { printf '%s:norecorded' "$1"; return; }
  printf 'NAMED'
}
# escunnamed: rc 1, V's VIOLATION line with header `-`, violations=1, the unnamed key listed, no RECORDED.
escunnamed() {
  local R rc; R="$(escrun "$1")"; rc="$(ercv "$R")"
  [ "$rc" = 1 ] || { printf '%s:rc=%s' "$1" "$rc"; return; }
  grep -qxF "VIOLATION${TAB}toolu_ESC1${TAB}unread${TAB}-" <<<"$R" || { printf '%s:noviol' "$1"; return; }
  grep -qxF '  violations=1' <<<"$R" || { printf '%s:nototal' "$1"; return; }
  grep -qF 'OVERRIDDEN entry in' <<<"$R" && grep -qF 'names: toolu_ESC1' <<<"$R" || { printf '%s:nounnamed' "$1"; return; }
  grep -qF 'RECORDED:' <<<"$R" && { printf '%s:recorded' "$1"; return; }
  printf 'UNNAMED'
}
WGOT="$(escnamed esc-w1) $(escunnamed esc-w2) $(escunnamed esc-w3) $(escunnamed esc-w4)"
W_EXPECTED="NAMED UNNAMED UNNAMED UNNAMED"
if [ "$WGOT" = "$W_EXPECTED" ]; then
  ok "W1-W4 --escalations: an unread-role violation named by tool_use_id as a whole token of a current-sprint OVERRIDDEN entry exits 4 with RECORDED, one VIOLATION<TAB>toolu_ESC1<TAB>unread<TAB><header> line and violations=1; the same entry naming another ledger row's id, carrying Status DECIDED_AUTONOMOUSLY, or naming only toolu_ESC10 (V's id as a substring) each exits 1 with V's VIOLATION line headed '-' and V's key listed unnamed"
else
  bad "W1-W4: expected [$W_EXPECTED], got [$WGOT]"
fi

# X1-X2: the join splits on `### ` as well as `## ` (BL-1239). A RESOLVED `##` parent holds a `###`
# sub-entry that names toolu_ESC1; the sub-entry's own Status decides, and a recorded violation is headed
# by the sub-entry's own header, never the parent's.
#   X1 sub-entry OVERRIDDEN                     -> exit 4, VIOLATION headed by the sub-entry's header
#   X2 the same sub-entry, DECIDED_AUTONOMOUSLY -> exit 1, VIOLATION headed '-'
subesc() { # status -> pending.md
  printf '# Escalations\n\n## [S900-PARENT] resolved parent\n\n**Status:** RESOLVED\n\nNothing here.\n\n### %s\n\n**Status:** %s\n\nThe dispatch toolu_ESC1 ran with no contract; the operator accepted it.\n' "$ESC_HDR" "$1"
}
subesc OVERRIDDEN > "$WORK/rm/esc-x1.md"
subesc DECIDED_AUTONOMOUSLY > "$WORK/rm/esc-x2.md"
XGOT="$(escnamed esc-x1) $(escunnamed esc-x2)"
if [ "$XGOT" = "NAMED UNNAMED" ]; then
  ok "X1-X2 --escalations: an OVERRIDDEN '###' sub-entry naming toolu_ESC1 under a RESOLVED '##' parent exits 4 with the VIOLATION line headed by the sub-entry's own header; its twin with Status DECIDED_AUTONOMOUSLY exits 1 with V headed '-'"
else
  bad "X1-X2: expected [NAMED UNNAMED], got [$XGOT]"
fi

# --- the CLI cells (cells.decl): the program beside the in-process call, one per distinct exit -------------------
twin() { # twin <cell> <want rc> <args...> -> 0 when stdout, stderr and exit agree and the exit is the wanted one
  local id="$1" want="$2" p="$WORK/$1"; shift 2
  vsl "$VSL" "$@" > "$p.ip.out" 2> "$p.ip.err"; echo $? > "$p.ip.rc"
  FXCELL="$id" bash "$VSL" "$@" > "$p.cl.out" 2> "$p.cl.err"; echo $? > "$p.cl.rc"
  cmp -s "$p.ip.out" "$p.cl.out" && cmp -s "$p.ip.err" "$p.cl.err" && cmp -s "$p.ip.rc" "$p.cl.rc" \
    && [ "$(cat "$p.cl.rc")" = "$want" ] && [ -s "$p.cl.out" -o -s "$p.cl.err" ]
}
twin_arm() { # twin_arm <cell> <want rc> <what> <args...>
  local id="$1" want="$2" what="$3"; shift 3
  if twin "$id" "$want" "$@"; then ok "[$id] the program answers $what with exit $want, byte-identical to the in-process call"
  else bad "[$id] the program and the in-process call differ on $what, or the exit is not $want (in process $(cat "$WORK/$id.ip.rc"), program $(cat "$WORK/$id.cl.rc"))"; fi
}
twin_arm cli-ok 0 "the clean ledger" --ledger "$WORK/clean.jsonl" --sprint 900 --settings "$WORK/settings.json"
twin_arm cli-violation 1 "a tier mismatch" --ledger "$WORK/mismatch.jsonl" --sprint 900 --settings "$WORK/settings.json"
twin_arm cli-usage 2 "a call with no --settings" --ledger "$WORK/clean.jsonl" --sprint 900
twin_arm cli-preledger 3 "an absent ledger" --ledger "$WORK/no-such-file.jsonl" --sprint 900 --settings "$WORK/settings.json"
twin_arm cli-recorded 4 "a violation an OVERRIDDEN escalation names" --ledger "$WORK/rm/esc.jsonl" --sprint 900 \
  --settings "$WORK/settings.json" "$RM_CTX_FLAG" "$WORK/rm/esc.ctx" --escalations "$WORK/rm/esc-w1.md"

echo
if [ -s "$WORK/.broken" ]; then
  echo "FIXTURE BROKEN: the in-process harness failed, so a non-zero answer above may be no verdict of the validator: $(head -3 "$WORK/.broken" | tr '\n' ';')" >&2
  exit 2
fi
report_end check-22-spawn-ledger
