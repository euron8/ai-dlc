#!/usr/bin/env bash
# core-write-guard/run.sh — drive the REAL ai-dlc-core-guard.sh hook with synthesized
# PreToolUse JSON on stdin and prove the core/override boundary is enforced at edit time.
#
# THE DEFECT THIS EXISTS TO CATCH. Rule 27 forbids a consumer editing a core (upstream-owned)
# file in place, but nothing STOPPED it at the keystroke — the retro gate catches it a whole
# sprint late, and by then /ai-dlc-update has a BOTH-CHANGED-on-core prose merge to untangle.
# This hook denies the write as it happens and routes it to overrides/ or extensions/. The
# assertions below prove it denies core, allows the layer, allows /ai-dlc-setup config fills,
# never touches shell writes, and no-ops in the distribution.
set -uo pipefail

# The pre-push gate exports every AI_DLC_* tunable a consumer set in settings.json into this
# process. Scrub them so the hook is tested against its own defaults, not the tester's env.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"

echo "HERMETIC-CONSUMED $(cd "$(dirname "$HOOK")" && pwd -P)/${HOOK##*/}"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. The manifest this seed copies is the consumer's
# INSTALLED one, which on an un-upgraded tree does not yet claim fixtures/ -- so the guard
# cannot deny a core fixture, and calling that a regression blocked the very self-update
# cycle that installs the claim. In the DISTRIBUTION the claim is always present, so an
# absent one is a hard error there and upstream cannot go green vacuously.
IS_DIST=0; [ -d "$HERE/../../../core/skills/ai-dlc" ] && IS_DIST=1
skip() { # skip <what> <why>
  if [ "$IS_DIST" = 1 ]; then bad "$1 -- $2 (HARD in the distribution: the claim must be present here)"
  else printf '  SKIP  %s -- %s\n' "$1" "$2"; fi
}

# IN PROCESS (BL-878). The hook is SOURCED once into this shell (its guard returns after defining cwg_main) and every
# drive calls cwg_main in a subshell with the payload on stdin, so the hook's own `exit`, `set -u` and variables end
# with that subshell. Each call is one fx_inproc pass (the inproc: row), paired on the line of the call.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A consumer can receive this file one pull before the wrapped hook, and
# sourcing a pre-wrap hook would run its body, which reads stdin, in this shell. So the shape is checked first, on its
# two halves: neither the `cwg_main() {` line nor the column-0 source guard is a hook that predates the wrap, which
# prints SKIP and ends through fx_skip_exit: exit 0 on a consumer, FIXTURE BROKEN in the distribution, never an ok.
# Exactly one half is a respelled hook this fixture can no longer drive, which FAILS. A hook that cannot be read is a
# fixture error, not a hook that predates the wrap.
cwg_def=0; cwg_guard=0
grep -q '^cwg_main() {$' "$HOOK"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $HOOK (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || cwg_def=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $HOOK (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || cwg_guard=1
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
if [ "$cwg_def$cwg_guard" = 00 ]; then echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; fi
if [ "$cwg_def" = 0 ]; then echo "   FAIL  $HOOK carries the column-0 source guard but no \`cwg_main() {\` line -- a respelled hook this fixture cannot drive" >&2; echo "core-write-guard: FAIL (1)" >&2; exit 1; fi
if [ "$cwg_guard" = 0 ]; then echo "   FAIL  $HOOK defines \`cwg_main() {\` but carries no column-0 source guard -- a respelled hook; sourcing it would run cwg_main in this shell" >&2; echo "core-write-guard: FAIL (1)" >&2; exit 1; fi
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"
. "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK failed" >&2; exit 2; }
declare -F cwg_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $HOOK defined no cwg_main" >&2; exit 2; }

# raw <project_dir> <json> -> the hook's stdout (JSON on deny, empty on allow): one in-process call of cwg_main
raw() { printf '%s' "$2" | ( export CLAUDE_PROJECT_DIR="$1"; fx_inproc "$HOOK"; cwg_main ) 2>/dev/null; }

# decision <project_dir> <json> -> "deny" | "allow"
decision() {
  if grep -q '"permissionDecision": *"deny"' <<<"$(raw "$1" "$2")"; then echo deny; else echo allow; fi
}

# mkjson <tool> <file_path> [old_string]
mkjson() {
  jq -nc --arg t "$1" --arg f "$2" --arg o "${3-}" '
    {tool_name: $t, tool_input: {file_path: $f}}
    | if   $t=="Edit"  then .tool_input.old_string=$o | .tool_input.new_string="REPLACED"
      elif $t=="Write" then .tool_input.content="WHOLE FILE REPLACED"
      else . end'
}

echo "core-write-guard:"

# --- Assertion 0: SANITY — the hook exists and is runnable -------------------
[ -x "$HOOK" ] || bad "hook not executable: $HOOK"

# --- Assertion 1: in-place CORE edit in a layered consumer → DENY ------------
CORE="$CONSUMER/.claude/skills/ai-dlc/steps/gate-validation.md"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")")"
[ "$d" = deny ] && ok "Edit to a core step file → deny" \
  || bad "Edit to a core step file classified '$d', expected deny — the core lock is not firing"

# --- Assertion 1b: the deny ROUTES (names overrides/ and extensions/) --------
OUT1="$(raw "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")")"
if grep -q 'overrides/' <<<"$OUT1" && grep -q 'extensions/' <<<"$OUT1"; then
  ok "deny message routes the author to overrides/ and extensions/"
else
  bad "deny message does not name overrides/ + extensions/ — a refusal without a route gets the hook turned off"
fi

# --- Assertion 2: edit to an overrides/ entry → ALLOW ------------------------
d="$(decision "$CONSUMER" "$(mkjson Edit "$SKILL/overrides/example-shadow.md" "Consumer-owned override body.")")"
[ "$d" = allow ] && ok "Edit to overrides/ → allow" \
  || bad "Edit to overrides/ classified '$d', expected allow — a false-deny on the layer wedges the consumer"

# --- Assertion 3: edit to an extensions/ entry → ALLOW ----------------------
d="$(decision "$CONSUMER" "$(mkjson Edit "$SKILL/extensions/example-rule.md" "Consumer-owned additive extension body.")")"
[ "$d" = allow ] && ok "Edit to extensions/ → allow" \
  || bad "Edit to extensions/ classified '$d', expected allow"

# --- Assertion 4: a SHELL write to core is UNAFFECTED (not an Edit-tool call) -
# apply.sh writes core via `git show > file`; that is a Bash tool call, which this
# hook must ignore entirely (it matches only Edit|Write|MultiEdit).
BASHJSON="$(jq -nc --arg c "git show theirs:core/skills/ai-dlc/steps/gate-validation.md > $CORE" \
  '{tool_name:"Bash", tool_input:{command:$c}}')"
d="$(decision "$CONSUMER" "$BASHJSON")"
[ "$d" = allow ] && ok "Bash shell write to core → allow (update flow exempt by construction)" \
  || bad "a Bash shell write to core classified '$d', expected allow — the hook must not see shell writes"

# --- Assertion 5: NO-OP in the distribution (no .ai-dlc-version stamp) -------
d="$(decision "$NOSTAMP" "$(mkjson Edit "$NOSTAMP/.claude/skills/ai-dlc/steps/gate-validation.md" "Fixed rulebook prose.")")"
[ "$d" = allow ] && ok "Edit to core in an unstamped tree (distribution) → allow (no-op)" \
  || bad "the hook fired '$d' in an unstamped tree, expected allow — it must no-op in the distribution"

# --- Assertion 6: a role's config POINTER is rulebook -> DENY ---------------
# Role files state no model and no effort; `aiDlcRoles.<role>` in settings.json does.
# What remains in the file is the line telling the teammate WHERE to look, and that is
# rulebook: a consumer editing it to point somewhere else would silently redirect
# dispatch. settings.json is not core, so the consumer changes values there freely —
# this asserts the pointer to it cannot be rewritten in place.
#
# This assertion has inverted twice as the design moved, which is the point of keeping
# it: it used to allow an Edit here, because the model string on this line was a
# declared setup site. There is no such site now, and asserting the deny is what would
# catch one being re-added.
PTR_LINE="$(grep -m1 'aiDlcRoles\.' "$CONSUMER/.claude/team-roles/architect.md" || true)"
[ -n "$PTR_LINE" ] || bad "FIXTURE STALE: architect.md carries no aiDlcRoles pointer line"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CONSUMER/.claude/team-roles/architect.md" "$PTR_LINE")")"
[ "$d" = deny ] && ok "Edit to a role's aiDlcRoles pointer line → deny (rulebook, not a config site)" \
  || bad "a role pointer edit classified '$d', expected deny — a setup site for the model/effort region has come back, or the region check exempts the whole file"

# --- Assertion 7: edit OUTSIDE the config regions of the SAME file → DENY ----
# A Responsibilities line in architect.md is rulebook, not a declared site.
RULE_LINE="$(awk '/^## Responsibilities/{f=1;next} f&&NF{print;exit}' "$CONSUMER/.claude/team-roles/architect.md")"
[ -n "$RULE_LINE" ] || bad "FIXTURE STALE: architect.md has no Responsibilities content line"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CONSUMER/.claude/team-roles/architect.md" "$RULE_LINE")")"
[ "$d" = deny ] && ok "Edit to a rulebook line of a config-bearing file → deny (region check is precise)" \
  || bad "an in-place rulebook edit classified '$d', expected deny — the region check exempts the whole file, not just its sites"

# --- Assertion 8: /ai-dlc-setup heading-block config fill → ALLOW -----------
# The dev.md ## Ownership block is a declared heading-block site.
OWN_LINE="$(awk '/^## Ownership/{f=1;next} f&&/^## Responsibilities/{exit} f&&NF{print;exit}' "$CONSUMER/.claude/team-roles/dev.md")"
[ -n "$OWN_LINE" ] || bad "FIXTURE STALE: dev.md has no content in the ## Ownership block"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CONSUMER/.claude/team-roles/dev.md" "$OWN_LINE")")"
[ "$d" = allow ] && ok "Edit within the dev.md ## Ownership heading-block site → allow" \
  || bad "an ownership-block fill classified '$d', expected allow — the heading-block region is not being honored"

# --- Assertion 9: WRITE (whole-file overwrite) of a core file → DENY --------
d="$(decision "$CONSUMER" "$(mkjson Write "$CORE")")"
[ "$d" = deny ] && ok "Write (whole-file overwrite) of a core file → deny" \
  || bad "a whole-file Write to core classified '$d', expected deny — a Write is never a token fill"

# --- Assertion 10: MultiEdit whose edits touch rulebook → DENY --------------
MULTI="$(jq -nc --arg f "$CORE" '{tool_name:"MultiEdit", tool_input:{file_path:$f, edits:[{old_string:"Fixed rulebook prose.", new_string:"X"}]}}')"
d="$(decision "$CONSUMER" "$MULTI")"
[ "$d" = deny ] && ok "MultiEdit to a core rulebook file → deny" \
  || bad "a MultiEdit to core classified '$d', expected deny"

# --- Assertion 10b: in-place edit to a CORE HOOK → DENY ---------------------
# Core hooks are upstream-owned machinery; the manifest lists hooks/ai-dlc-*.sh, so the
# guard denies an in-place edit to one. Before this, hooks were absent from the manifest
# and read as an editable target — two agents concluded they were consumer-owned (LD-S295-1).
HOOKF="$CONSUMER/.claude/hooks/ai-dlc-pause.sh"
d="$(decision "$CONSUMER" "$(mkjson Edit "$HOOKF" 'touch $PAUSE_FLAG')")"
[ "$d" = deny ] && ok "Edit to a core hook (.claude/hooks/ai-dlc-*.sh) → deny" \
  || bad "Edit to a core hook classified '$d', expected deny — hooks were an editable target"

# --- Assertion 10d: edit to a CONSUMER-OWNED hook → ALLOW -------------------
# The glob is hooks/ai-dlc-*.sh, not hooks/*.sh: a consumer may ship its own hooks
# (e.g. guarded-merge.sh) beside the core set. Those are consumer-owned — the guard MUST
# NOT deny them, or a consumer cannot edit its own hook. This is the over-capture fix.
CONSUMER_HOOK="$CONSUMER/.claude/hooks/guarded-merge.sh"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CONSUMER_HOOK" 'consumer body')")"
[ "$d" = allow ] && ok "Edit to a consumer-owned hook (non-ai-dlc) → allow" \
  || bad "Edit to a consumer hook classified '$d', expected allow — hooks/*.sh over-captures consumer hooks"

# --- Assertion 10c: the hook deny gives MACHINERY advice, not layer routing --
# A hook has no overrides/extensions grain; the message must say so and point at the
# hook's AI_DLC_* tunables / upstream, not send the author to a layer that cannot hold it.
OUTH="$(raw "$CONSUMER" "$(mkjson Edit "$HOOKF" 'touch $PAUSE_FLAG')")"
if grep -q 'machinery' <<<"$OUTH" \
   && grep -q 'AI_DLC_' <<<"$OUTH" \
   && ! grep -q 'Route it to the layer instead' <<<"$OUTH"; then
  ok "hook deny gives machinery/AI_DLC_ advice, not overrides/extensions routing"
else
  bad "hook deny gave layer-routing advice — a hook cannot go in overrides/ or extensions/"
fi

# --- Assertion 10e: in-place edit to an installed CORE FIXTURE → DENY -------
# The manifest claims each shipped fixture dir as fixtures/<name>/**. Until it did,
# upstream test data was the last part of core a consumer could edit in place, and the
# reference consumer had edited several fixture files. The deny message matters here more
# than elsewhere: a fixture's markers and counts ARE its assertion's input, so a tidying
# edit can leave it green while it tests nothing.
COREFIX="$CONSUMER/tests/fixtures/check-15-bypass/seed.sh"
CLAIMED=0
grep -q '^  - fixtures/' "$CONSUMER/.claude/skills/ai-dlc/core-manifest.md" 2>/dev/null && CLAIMED=1
if [ "$CLAIMED" = 0 ]; then
  skip "core-fixture deny (10e) and its message (10g)" \
    "the installed core-manifest.md does not claim fixtures/ yet; the claim lands with this same pull"
else
  d="$(decision "$CONSUMER" "$(mkjson Edit "$COREFIX" '# TODO reword this marker')")"
  [ "$d" = deny ] && ok "Edit to an installed core fixture (tests/fixtures/<core-name>/) → deny" \
    || bad "Edit to a core fixture classified '$d', expected deny — upstream test data is still editable in place"
fi

# --- Assertion 10f: edit to a CONSUMER-AUTHORED fixture → ALLOW -------------
# tests/fixtures/ is SHARED, and core and consumer dirs there share the `check-` prefix,
# which is why the entries are name-exact rather than a glob. A guard that denied a
# consumer's own fixture gets turned off, and takes 10e's protection with it. The name
# below shares every character of a core fixture's plus a suffix — the shape one dropped
# slash in a manifest entry would over-capture.
#
# NOT skipped when the claim is absent: allow is the answer either way, so this arm is
# meaningful on an un-upgraded tree too, and it is the half that catches over-capture.
OWNFIX="$CONSUMER/tests/fixtures/check-15-bypass-local/seed.sh"
d="$(decision "$CONSUMER" "$(mkjson Edit "$OWNFIX" 'consumer fixture body')")"
[ "$d" = allow ] && ok "Edit to a consumer-authored fixture at an adjacent name → allow" \
  || bad "Edit to a consumer fixture classified '$d', expected allow — the fixture entries over-capture"

# --- Assertion 10g: the fixture deny gives TEST-DATA advice ------------------
# Neither the layer routing nor the validator's AI_DLC_ tunable advice applies: you
# cannot override a seed, and a fixture has no knobs. The message must say the content
# is the assertion's input, or the reader tidies the file and vacates the test.
if [ "$CLAIMED" = 1 ]; then
  OUTF="$(raw "$CONSUMER" "$(mkjson Edit "$COREFIX" '# TODO reword this marker')")"
  if grep -q 'TEST DATA' <<<"$OUTF" \
     && grep -q 'VACATE' <<<"$OUTF" \
     && ! grep -q 'Route it to the layer instead' <<<"$OUTF"; then
    ok "fixture deny warns the content IS the assertion's input, not layer routing"
  else
    bad "fixture deny gave layer-routing or generic advice — a seed cannot go in overrides/"
  fi
fi

# --- the cli cells (cells.decl): the hook run as a PROGRAM once per distinct CLI outcome ----------------------------
# Every path of the hook exits 0, so the outcomes are output classes: a deny prints the decision JSON on stdout, an
# allow prints nothing. One `FXCELL=<id> bash "$HOOK"` start per class, each compared with the in-process call on the
# same payload: stdout, stderr and exit separately, byte for byte. A cell also asserts its own outcome (a positive
# conjunct, so two runs that both printed nothing cannot read as equivalent), and the two classes must differ.
EQ="$WORK/eq"; mkdir -p "$EQ"
eqv() { # <cell-id> <project_dir> <json> -> $EQ/<id>.{ip,cl}.{out,err,rc}
  local id="$1" proj="$2" json="$3"
  printf '%s' "$json" | ( export CLAUDE_PROJECT_DIR="$proj"; fx_inproc "$HOOK"; cwg_main ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  printf '%s' "$json" | CLAUDE_PROJECT_DIR="$proj" FXCELL="$id" bash "$HOOK" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
eq_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" \
  "$(cat "$EQ/$1.ip.out")" "$(cat "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(cat "$EQ/$1.cl.out")" "$(cat "$EQ/$1.cl.err")"; }
# The provenance wrap on a deny mints a random nonce unless the store already holds one, and a mint the sandbox does
# not persist would differ between the two runs of a cell. A well-formed store line is seeded so both read the same.
mkdir -p "$CONSUMER/_bmad-output" && printf '2026-01-01T00:00:00Z 00112233445566ff\n' > "$CONSUMER/_bmad-output/.ai-dlc-context-nonce" \
  || { echo "FIXTURE ERROR: cannot seed the provenance nonce store" >&2; exit 2; }
echo "== cli cells"
if eqv cli-deny "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")" && [ "$(cat "$EQ/cli-deny.cl.rc")" = 0 ] \
   && grep -q '"permissionDecision": *"deny"' "$EQ/cli-deny.cl.out" && [ ! -s "$EQ/cli-deny.cl.err" ]; then
  ok "cli-deny: the program denies a core edit exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-deny: the program and the in-process call differ, or the outcome is not exit 0 with a deny decision ($(eq_twin cli-deny))"; fi
if eqv cli-allow "$CONSUMER" "$(mkjson Edit "$SKILL/overrides/example-shadow.md" "Consumer-owned override body.")" \
   && [ "$(cat "$EQ/cli-allow.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-allow.cl.out" ] && [ ! -s "$EQ/cli-allow.cl.err" ]; then
  ok "cli-allow: the program allows an overrides/ edit exactly as the in-process call does (nothing on stdout or stderr, exit 0)"
else bad "cli-allow: the program and the in-process call differ, or the outcome is not exit 0 with no output ($(eq_twin cli-allow))"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-allow.cl.out"; then
  ok "cli cells discriminate: the denied and the allowed payload give different stdout"
else bad "cli cells do not discriminate: cli-deny and cli-allow gave the same stdout"; fi

# --- Assertion 11: derivation FALLBACK — remove core-manifest.md, keep sites -
# The hook must fall back to setup-sites.md's I5-synced core_manifest copy and still deny.
rm -f "$CONSUMER/.claude/skills/ai-dlc/core-manifest.md"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")")"
[ "$d" = deny ] && ok "core-manifest.md absent → derives core set from setup-sites.md, still denies" \
  || bad "with core-manifest.md gone the hook classified '$d', expected deny (setup-sites.md fallback failed)"

# --- Assertion 11b: the fallback's FIXTURE half is fixture-manifest.md -----------
# setup-sites.md carries no fixture entries; the guard's fallback reads the skill-root
# fixture-manifest.md beside reconcile/ for them. One arm, three conjuncts, one property apart:
# a core fixture is DENIED with fixture-manifest.md present; with it removed the same edit is
# ALLOWED while a rulebook file is STILL denied. The deny alone passes a guard that denies
# everything; the allow alone passes a guard that ignores the file; and the rulebook deny is what
# separates "the fixture entries vanished" from "the guard failed open on a missing file".
FIXMAN_C="$CONSUMER/.claude/skills/ai-dlc-update/fixture-manifest.md"
if [ ! -f "$FIXMAN_C" ] || ! grep -q '^FIXMAN=' "$HOOK"; then
  skip "fixture-manifest.md fallback (11b)" \
    "the installed guard or its fixture-manifest.md predates the split; both land with this same pull"
else
  d1="$(decision "$CONSUMER" "$(mkjson Edit "$COREFIX" '# TODO reword this marker')")"
  rm -f "$FIXMAN_C"
  d2="$(decision "$CONSUMER" "$(mkjson Edit "$COREFIX" '# TODO reword this marker')")"
  d3="$(decision "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")")"
  if [ "$d1" = deny ] && [ "$d2" = allow ] && [ "$d3" = deny ]; then
    ok "core-manifest.md absent → a core fixture is denied from fixture-manifest.md, and allowed once that file is gone while rulebook stays denied"
  else
    bad "fixture-manifest.md fallback: fixture edit '$d1' with it present (want deny), '$d2' with it removed (want allow), rulebook '$d3' with it removed (want deny) — the guard's fallback does not read fixture-manifest.md for the fixture entries, or reads every path as core"
  fi
fi

# --- Assertion 12: FAIL-OPEN — no manifest source at all → ALLOW ------------
# Remove the fallback too; with no way to derive the core set the hook must fail open.
rm -f "$CONSUMER/.claude/skills/ai-dlc-update/reconcile/setup-sites.md"
d="$(decision "$CONSUMER" "$(mkjson Edit "$CORE" "Fixed rulebook prose.")")"
[ "$d" = allow ] && ok "no manifest source anywhere → fail-open allow (never wedge on ambiguity)" \
  || bad "with no manifest source the hook classified '$d', expected allow — it must fail open, not closed"

echo
report_end core-write-guard
