#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# setup-config-drift/run.sh — prove unregistered-drift.sh's setup-config-region exemption.
#
# THE DEFECT THIS EXISTS TO CATCH. ai-dlc-setup/SKILL.md is overwrite-on-pull core, but it was
# outside the drift detector's scan — so an in-place edit there fell to the both-changed
# classifier, whose default is keep-ours, silently perpetuating the drift the layer system
# forbids. The fix scans it AND exempts the declared heading-block config regions. This proves
# both halves: an edit inside a declared region is exempt; an edit outside it is HARD.
#
# Retargeted in v0.174.0 from `setup-model-strategy` (retired — model strings moved to the
# consumer-owned aiDlcModels block) to `dev-ownership-paths`. Same machinery, live site.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/unregistered-drift.sh"

CF="$CONSUMER/.claude/$REL"
BASECONTENT="$WORK/base.md"
git -C "$DIST" show "$BASE:core/$REL" > "$BASECONTENT"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }

# IN PROCESS (BL-878). unregistered-drift.sh is loadable: sourcing it defines ud_main and returns at its column-0
# guard. It is loaded ONCE (core/fixtures/lib/inproc.sh) and `ud_eng <engine> <args>` answers what `bash <engine>
# <args>` prints, in a subshell made to look like a fresh bash. <engine> is $SCRIPT, whose loaded definitions run, or
# a copy of the reconcile/ directory (the broken-terminator ENGINE, the shimmed FC/ctl), sourced inside that run's own
# subshell, so it locates its siblings (setup-sites.md, lib.sh, preclassify.sh) beside the copy exactly as the program
# did. Prefix assignments (`PATH=<shim>:$PATH ud_eng`) reach the run as they reached the child.
# THE BLOB MEMO. A CLI run sources lib.sh at the top of its own process and so builds a private memo for that one run;
# in a subshell lib.sh does not (it keys on `$BASH_SUBSHELL` 0). So `ud_eng` hands each run a FRESH memo, as private to
# that run as the CLI's, unless the caller exported one (the two memo cells do).
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A consumer can receive this file one pull before the wrapped subject, and
# sourcing a pre-wrap subject would run its whole body in this shell. So the shape is checked first, on its two halves:
# neither the `ud_main() {` line nor the column-0 source guard is a subject that predates the wrap, which prints SKIP
# and exits 0 -- never an ok. Exactly one half is a respelled subject this fixture can no longer drive, which FAILS.
ud_def=0; ud_guard=0
grep -q '^ud_main() {$' "$SCRIPT"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $SCRIPT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || ud_def=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SCRIPT"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $SCRIPT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || ud_guard=1
if [ "$ud_def$ud_guard" = 00 ]; then echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; fi
if [ "$ud_def" = 0 ]; then echo "   FAIL  $SCRIPT carries the column-0 source guard but no \`ud_main() {\` line -- a respelled subject this fixture cannot drive" >&2; echo "setup-config-drift: FAIL (1)" >&2; exit 1; fi
if [ "$ud_guard" = 0 ]; then echo "   FAIL  $SCRIPT defines \`ud_main() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run ud_main in this shell" >&2; echo "setup-config-drift: FAIL (1)" >&2; exit 1; fi
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" 2>/dev/null || { echo "FIXTURE BROKEN: core/fixtures/lib/inproc.sh absent beside $HERE" >&2; exit 2; }
inproc_load "${SCRIPT%/*}/unregistered-drift.sh" || { echo "FIXTURE BROKEN: sourcing $SCRIPT defined nothing" >&2; exit 2; }
declare -F ud_main >/dev/null || { echo "FIXTURE BROKEN: $SCRIPT defined no ud_main when sourced" >&2; exit 2; }
ud_eng() { # <engine> [args...] -> what `bash <engine> [args...]` prints and exits with
  local _m _rc
  case "$(declare -p AI_DLC_RECONCILE_MEMO 2>/dev/null)" in
    "declare -x"*) inproc_run "${1%/*}/unregistered-drift.sh" ud_main "${@:2}"; return ;;
  esac
  _m="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-memo.XXXXXX")" || return 125
  AI_DLC_RECONCILE_MEMO="$_m" inproc_run "${1%/*}/unregistered-drift.sh" ud_main "${@:2}"; _rc=$?
  rm -rf "$_m"
  return "$_rc"
}
# ud_eng_lim <blocks> <engine> [args...] -> what `trap '' XFSZ; ulimit -f <blocks>; exec bash <engine> [args...]` prints
# and exits with (97: the limit could not be set). The limit is set by the entry `inproc_run` calls, AFTER its fx_inproc
# (core/fixtures/lib/inproc.sh:99), so the pass is logged before any write is bounded; it binds only that subshell. The
# command is built with every argument %q-quoted because `inproc_run` unsets the caller's unexported variables.
ud_eng_lim() {
  local _l="$1" _m _rc _q; shift
  _q="$(printf ' %q' "${@:2}")"
  _m="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-memo.XXXXXX")" || return 125
  AI_DLC_RECONCILE_MEMO="$_m" inproc_run "${1%/*}/unregistered-drift.sh" eval "trap '' XFSZ; ulimit -f $_l || exit 97; ud_main$_q"; _rc=$?
  rm -rf "$_m"
  return "$_rc"
}

status_of() { # status_of [rel] -> the STATUS token unregistered-drift.sh emits for that core file
  ud_eng "$SCRIPT" "$DIST" "$BASE" "$CONSUMER" 2>/dev/null \
    | awk -F'\t' -v f="${1:-$REL}" '$2==f {print $1; exit}'
}

echo "setup-config-drift:"

# --- Assertion 0: SANITY — clean consumer is CORE-OK -------------------------
cp "$BASECONTENT" "$CF"
s="$(status_of)"
[ "$s" = "CORE-OK" ] && ok "byte-identical consumer → CORE-OK" \
  || { bad "FIXTURE BROKEN — clean consumer is '$s', not CORE-OK; negatives below are meaningless"; echo; echo "setup-config-drift: FIXTURE BROKEN" >&2; exit 2; }

# --- Assertion 1: declared-region config edit is EXEMPT (not drift) ----------
# Rewrite an ownership path inside `## Ownership` — a real per-project config choice.
sed 's|- `src/` (application source code)|- `lib/` (this project keeps its source here)|' "$BASECONTENT" > "$CF"
if ! cmp -s "$BASECONTENT" "$CF"; then
  s="$(status_of)"
  [ "$s" = "CORE-TEMPLATE-SUBSTITUTED" ] && ok "an edit inside ## Ownership → CORE-TEMPLATE-SUBSTITUTED (declared config, exempt)" \
    || bad "an ownership-paths edit classified '$s', expected CORE-TEMPLATE-SUBSTITUTED — the config region is not being exempted"
else
  bad "FIXTURE STALE: the ownership-paths line did not change (base text drifted)"
fi

# --- Assertion 2: an edit OUTSIDE the declared region is HARD drift ----------
sed 's/Fixed rulebook prose./Fixed rulebook prose EDITED IN PLACE by the consumer./' "$BASECONTENT" > "$CF"
if ! cmp -s "$BASECONTENT" "$CF"; then
  s="$(status_of)"
  [ "$s" = "HARD-UNREGISTERED-CORE-DRIFT" ] && ok "an in-place edit to ## Responsibilities (rulebook prose) → HARD-UNREGISTERED-CORE-DRIFT (blocks apply)" \
    || bad "a non-config in-place edit classified '$s', expected HARD-UNREGISTERED-CORE-DRIFT — the drift gate is not firing outside the config region"
else
  bad "FIXTURE STALE: the ## Responsibilities line did not change"
fi

# --- Assertion 3: RESTORE → CORE-OK -----------------------------------------
cp "$BASECONTENT" "$CF"
s="$(status_of)"
[ "$s" = "CORE-OK" ] && ok "restored consumer → CORE-OK" || bad "restored consumer is '$s', not CORE-OK"

# --- Assertion 3b: a SCHEMA edit is scanned and flagged HARD -----------------
# schemas/ is core the consumer must not edit — no {token}, no config region, so any edit is
# silent drift. Proves unregistered-drift.sh actually scans core/schemas/ (the v0.63.2 gap).
SCF="$CONSUMER/.claude/$SCHEMA_REL"
printf '{\n  "schema_id": "FIXTURE v1",\n  "rule": "consumer-loosened-it"\n}\n' > "$SCF"
s="$(status_of "$SCHEMA_REL")"
[ "$s" = "HARD-UNREGISTERED-CORE-DRIFT" ] && ok "an in-place edit to a core schema → HARD-UNREGISTERED-CORE-DRIFT (schemas/ is scanned)" \
  || bad "a schema edit classified '$s', expected HARD — core/schemas/ is not being scanned"
git -C "$DIST" show "$BASE:core/$SCHEMA_REL" > "$SCF"   # restore

# --- Assertion 4: the site is actually DECLARED -----------------------------
SITES="$(dirname "$SCRIPT")/setup-sites.md"
if grep -q "id: dev-ownership-paths" "$SITES" && grep -q "heading: '## Ownership'" "$SITES"; then
  ok "setup-sites.md declares the dev-ownership-paths heading-block site"
else
  bad "setup-sites.md does not declare the ownership config site — the exemption above rests on nothing"
fi

# --- Assertion 5: content PAST the terminator is NOT exempt ------------------
# A heading-block span is bounded at `next_heading`, exclusive. If the bound is wrong — or is
# silently widened — everything after it inherits the exemption, and rulebook prose the
# consumer edited in place stops being reported. That is not hypothetical: the retired
# `setup-model-strategy` site was originally bounded on the next STEP heading and swallowed
# ~140 lines of instructions, so upstream could add a block no layered consumer ever received.
#
# The edited line deliberately carries NO {token}. The token arm of the exemption is
# independent of the span and exempts any hunk whose base side holds one, so a `{token}` row
# proves nothing about the boundary — it would read as exempt under either declaration. Only a
# token-free line past the terminator isolates the span.
sed 's|More fixed rulebook prose, after the terminator.|EDITED IN PLACE by the consumer.|' "$BASECONTENT" > "$CF"
if ! cmp -s "$BASECONTENT" "$CF"; then
  s="$(status_of)"
  [ "$s" = "HARD-UNREGISTERED-CORE-DRIFT" ] && ok "an edit past the terminator → HARD-UNREGISTERED-CORE-DRIFT (outside the bounded span)" \
    || bad "an edit past the terminator classified '$s', expected HARD-UNREGISTERED-CORE-DRIFT — the span is reaching beyond next_heading and exempting rulebook prose"
else
  bad "FIXTURE STALE: the post-terminator row did not change (seed text drifted)"
fi
git -C "$DIST" show "$BASE:core/$REL" > "$CF"   # restore

# --- Assertion 6: an unresolvable terminator withholds the exemption ---------
# The old code widened the span to EOF when `next_heading` was not found at base — one stale
# anchor became a blanket exemption over the rest of the file, silently. Fail CLOSED instead:
# no exemption, so the drift is reported. Wrong in the recoverable direction.
# The engine is COPIED and the copy is perturbed — the real reconcile/ tree is never written
# to, so an interrupted run cannot leave the distribution dirty.
ENGINE="$WORK/engine"
mkdir -p "$ENGINE" && cp "$(dirname "$SCRIPT")/"* "$ENGINE/" 2>/dev/null
sed "s|next_heading: '## Responsibilities'|next_heading: '## NO SUCH TERMINATOR EXISTS'|" \
  "$SITES" > "$ENGINE/setup-sites.md"
if ! cmp -s "$SITES" "$ENGINE/setup-sites.md"; then
  sed 's|- `src/` (application source code)|- `lib/` (this project keeps its source here)|' "$BASECONTENT" > "$CF"
  s="$(ud_eng "$ENGINE/unregistered-drift.sh" "$DIST" "$BASE" "$CONSUMER" 2>/dev/null \
        | awk -F'\t' -v f="$REL" '$2==f {print $1; exit}')"
  [ "$s" = "HARD-UNREGISTERED-CORE-DRIFT" ] && ok "an unresolvable terminator withholds the exemption (fail-closed), never widens the span to EOF" \
    || bad "with an unresolvable terminator the config edit classified '$s' — the span is being widened to EOF again, which exempts the whole rest of the file on one stale anchor"
else
  bad "FIXTURE STALE: could not build the broken-terminator declaration — setup-sites.md's next_heading is not the expected line"
fi
git -C "$DIST" show "$BASE:core/$REL" > "$CF"   # restore

# --- BEHIND vs FORKED: the differential ---------------------------------------
#
# Every other status here measures the consumer against BASE, and BASE is the consumer's own
# stamp. A file excluded from apply — by a per-entry acceptance, say — freezes while the stamp
# advances, so its base-relative diff grows with staleness and reads as a fork that grew on its
# own. `absorbed_pct` cannot separate the two: a real fork upstream ignored scores 0 hits, and
# so does a stale file whose "added" lines are old upstream text upstream has since rewritten.
# On the reference consumer that produced three consecutive pulls of the wrong disposition.
#
# The pair below differ in ONE variable — which upstream blob the consumer's copy is anchored
# at. Assertion 2 above is the other half of this differential and must stay green: a consumer
# at base plus an edit is still DRIFT, because it best-matches base's own blob.
ASSERT_STALE="$(ud_eng "$SCRIPT" "$DIST" "$BASE" "$STALE" 2>/dev/null | awk -F'\t' -v f="$REL" '$2==f {print $1; exit}')"
[ "$ASSERT_STALE" = "HARD-CORE-BEHIND" ] \
  && ok "a copy frozen at an ancestor of base, plus one line of its own → HARD-CORE-BEHIND (remedy is take-theirs, not refile-as-override)" \
  || bad "a stale copy classified '$ASSERT_STALE', expected HARD-CORE-BEHIND — upstream's own change since the old release is being read as consumer drift"

# The DETAIL must carry both numbers. The disposition turns on their RATIO, and an operator
# who sees only the base-relative one adjudicates a fork that is not there.
D="$(ud_eng "$SCRIPT" "$DIST" "$BASE" "$STALE" 2>/dev/null | awk -F'\t' -v f="$REL" '$2==f {print $3; exit}')"
if grep -q 'differs from core@.* by [0-9]* lines, but from .* by only [0-9]*' <<<"$D"; then
  ok "the row states both distances — against base AND against the ancestor it is really anchored at"
else
  bad "the HARD-CORE-BEHIND detail does not carry both distances; the operator cannot see that the base-relative number is mostly upstream's own change"
fi

# --- A FAILED `diff` MUST NOT READ AS A VERDICT -------------------------------
#
# The template-substitution classifier and the ancestor search both parse `diff` output, and an
# empty stream from a diff that FAILED (fork refused, EAGAIN, unreadable file) used to be read as
# a clean answer: no hunk -> `no` -> CORE-TEMPLATE-SUBSTITUTED, and zero differing lines -> a
# perfect ancestor -> HARD-CORE-BEHIND. Both acquit or re-route a real in-place edit silently.
# Forced here with a `diff` shim on PATH, never with load: `shim-all` fails every call, `shim-old`
# fails ONLY the diff of the OLD-release blob (stdin lacking base's `## Escalation Protocol`),
# so base's own diff succeeds and exactly one ancestor candidate goes unread. Each shim drops a
# marker when it refuses, so an arm cannot pass on a shim that never fired.
#
# The arms drive a copy of the WHOLE reconcile dir (the script sources lib.sh and evals
# preclassify.sh beside itself) through the shim.
REAL_DIFF="$(command -v diff)"
mkdir -p "$WORK/shim-all" "$WORK/shim-old"
cat > "$WORK/shim-all/diff" <<SHIM
#!/usr/bin/env bash
: > "$WORK/shim-all.fired"
exit 2
SHIM
cat > "$WORK/shim-old/diff" <<SHIM
#!/usr/bin/env bash
if [ "\${1:-}" = "-" ]; then
  in="\$(cat)"
  case "\$in" in *"## Escalation Protocol"*) printf '%s\n' "\$in" | "$REAL_DIFF" "\$@"; exit \$? ;; esac
  : > "$WORK/shim-old.fired"
  exit 2
fi
exec "$REAL_DIFF" "\$@"
SHIM
chmod +x "$WORK/shim-all/diff" "$WORK/shim-old/diff"

drive() { # drive <script> <shim-dir> <rel> -> "STATUS<TAB>DETAIL" for rel, diff shimmed
  PATH="$2:$PATH" ud_eng "$1" "$DIST" "$BASE" "$CONSUMER" 2>/dev/null \
    | awk -F'\t' -v f="$3" '$2==f {print $1 "\t" $3; exit}'
}

FC="$WORK/failclosed"
mkdir -p "$FC/ctl"
cp "$(dirname "$SCRIPT")/"* "$FC/ctl/" 2>/dev/null

# World A: a schema edited in place, every diff failing.
printf '{\n  "schema_id": "FIXTURE v1",\n  "rule": "consumer-loosened-it"\n}\n' > "$SCF"
rm -f "$WORK/shim-all.fired"
r="$(drive "$FC/ctl/unregistered-drift.sh" "$WORK/shim-all" "$SCHEMA_REL")"
if [ ! -f "$WORK/shim-all.fired" ]; then
  bad "FIXTURE BROKEN — the failing diff shim never ran, so the fail-closed arm below asserts nothing"
elif [ "${r%%	*}" = "HARD-UNREGISTERED-CORE-DRIFT" ] && grep -q 'CLASSIFIER DID NOT RUN' <<<"$r"; then
  ok "a diff that FAILED on a drifted schema → HARD-UNREGISTERED-CORE-DRIFT carrying 'CLASSIFIER DID NOT RUN', not CORE-TEMPLATE-SUBSTITUTED"
else
  bad "with every diff failing the drifted schema classified '${r%%	*}' — a diff that did not run is being read as a verdict (expected HARD-UNREGISTERED-CORE-DRIFT / CLASSIFIER DID NOT RUN)"
fi
git -C "$DIST" show "$BASE:core/$SCHEMA_REL" > "$SCF"   # restore

# World B: rulebook prose edited in place (plain drift anchored at base), only the OLD blob's
# diff failing.
sed 's/Fixed rulebook prose./Fixed rulebook prose EDITED IN PLACE by the consumer./' "$BASECONTENT" > "$CF"
rm -f "$WORK/shim-old.fired"
r="$(drive "$FC/ctl/unregistered-drift.sh" "$WORK/shim-old" "$REL")"
if [ ! -f "$WORK/shim-old.fired" ]; then
  bad "FIXTURE BROKEN — the old-blob diff shim never refused, so the ancestor arm below asserts nothing"
elif [ "${r%%	*}" = "HARD-UNREGISTERED-CORE-DRIFT" ]; then
  ok "an ancestor candidate whose diff FAILED is skipped, not scored as a perfect match → HARD-UNREGISTERED-CORE-DRIFT, not HARD-CORE-BEHIND"
else
  bad "with the old blob's diff failing, plain drift classified '${r%%	*}' — a failed diff scored as zero differing lines (expected HARD-UNREGISTERED-CORE-DRIFT)"
fi
git -C "$DIST" show "$BASE:core/$SCHEMA_REL" > "$SCF"   # restore
git -C "$DIST" show "$BASE:core/$REL" > "$CF"           # restore

# --- A MEMO THAT CANNOT SERVE THE BASE BLOB REFUSES; IT NEVER CLASSIFIES -------------------------
# `git_show … | cmp -s - "$cons"` read no status, so a cached base blob lib.sh could not serve (its
# 125) fed `cmp` nothing and a byte-identical file fell through to HARD-UNREGISTERED-CORE-DRIFT at
# rc 0 -- a remedy telling the operator to refile or revert an edit nobody made. The blob is now
# staged with its status read; a 125 is `unregistered-drift: REFUSED`, exit 2, the memo named.
cp "$BASECONTENT" "$CF"
UM="$(mktemp -d "$WORK/ud-memo.XXXXXX")"
AI_DLC_RECONCILE_MEMO="$UM" ud_eng "$SCRIPT" "$DIST" "$BASE" "$CONSUMER" > "$WORK/um.ctl" 2>/dev/null; um_rc=$?
um_n=0
for um_f in "$UM"/"s "*" ${BASE}:core%2Fteam-roles%2Fdev.md.s"; do [ -f "$um_f" ] || continue; um_n=$((um_n + 1)); : > "$um_f"; : > "${um_f%.s}.c"; done
cp -R "$UM" "$WORK/ud-memo-cli"   # the cli-refuse cell's own copy of the emptied memo, taken before either run reads it
AI_DLC_RECONCILE_MEMO="$UM" ud_eng "$SCRIPT" "$DIST" "$BASE" "$CONSUMER" > "$WORK/um.out" 2> "$WORK/um.err"; um_frc=$?
if [ "$um_rc" != 0 ] || ! grep -q "^CORE-OK	$REL	" "$WORK/um.ctl" || [ "$um_n" -ne 1 ]; then
  bad "FIXTURE BROKEN — the memo cell's warm run was rc=$um_rc with no CORE-OK row for $REL, or found $um_n memo key(s) for it (want 1)"
elif [ "$um_frc" = 2 ] && grep -qF 'could not be served by the reconcile memo' "$WORK/um.err" \
     && ! grep -q "	$REL	" "$WORK/um.out"; then
  ok "a base blob the memo cannot serve REFUSES — exit 2, the memo named, no row decided for the file"
else
  bad "a base blob the memo cannot serve gave rc=$um_frc and '$(awk -F'\t' -v f="$REL" '$2==f {print $1}' "$WORK/um.out")' for a byte-identical file — a lost cached object decided its row"
fi

# --- the cli cells (cells.decl): the subject run as a PROGRAM once per distinct CLI outcome --------------------------
# The outcomes: exit 0 with the classified rows, and exit 2 with the memo refusal on stderr (cli-forced, the staging
# refusal under ulimit -f, is compared at its forced cell below). One `FXCELL=<id> bash
# "$SCRIPT"` start per outcome, compared with the in-process answer on the same input: stdout, stderr and exit, byte
# for byte. Each also asserts its own outcome, so two runs that both printed nothing cannot read as equivalent.
# cli-refuse reads its own copy of the emptied memo (ud-memo-cli), so the in-process run above cannot have touched it.
FXCELL=cli-refuse AI_DLC_RECONCILE_MEMO="$WORK/ud-memo-cli" bash "$SCRIPT" "$DIST" "$BASE" "$CONSUMER" > "$WORK/um.cl.out" 2> "$WORK/um.cl.err"; um_crc=$?
if [ "$um_crc" = 2 ] && [ "$um_frc" = 2 ] && grep -qF 'could not be served by the reconcile memo' "$WORK/um.cl.err" \
   && cmp -s "$WORK/um.out" "$WORK/um.cl.out" && cmp -s "$WORK/um.err" "$WORK/um.cl.err"; then
  ok "cli-refuse: the program refuses the unservable base blob exactly as the in-process call does (stdout, stderr, exit 2)"
else
  bad "cli-refuse: the program (rc=$um_crc, err [$(head -1 "$WORK/um.cl.err")]) and the in-process call (rc=$um_frc, err [$(head -1 "$WORK/um.err")]) differ, or the outcome is not exit 2 with the memo refusal"
fi
ud_eng "$SCRIPT" "$DIST" "$BASE" "$STALE" > "$WORK/rows.ip.out" 2> "$WORK/rows.ip.err"; rows_irc=$?
FXCELL=cli-rows bash "$SCRIPT" "$DIST" "$BASE" "$STALE" > "$WORK/rows.cl.out" 2> "$WORK/rows.cl.err"; rows_crc=$?
if [ "$rows_crc" = 0 ] && [ "$rows_irc" = 0 ] && grep -q "^HARD-CORE-BEHIND	$REL	" "$WORK/rows.cl.out" \
   && cmp -s "$WORK/rows.ip.out" "$WORK/rows.cl.out" && cmp -s "$WORK/rows.ip.err" "$WORK/rows.cl.err"; then
  ok "cli-rows: the program classifies the stale consumer exactly as the in-process call does (stdout, stderr, exit 0, a HARD-CORE-BEHIND row)"
else
  bad "cli-rows: the program (rc=$rows_crc, $(grep -c . "$WORK/rows.cl.out") rows) and the in-process call (rc=$rows_irc, $(grep -c . "$WORK/rows.ip.out") rows) differ, or the outcome is not exit 0 with a HARD-CORE-BEHIND row"
fi

# --- A MEMO THAT CANNOT SERVE AN ANCESTOR BLOB REFUSES; IT NEVER RE-ROUTES THE STALE COPY ---------
# `closest_ancestor_blob` piped each candidate into `diff -`. A memo serve that failed EMPTY (125)
# lost to diff's own 1 under pipefail, the candidate scored as wholly different, and the stale copy's
# HARD-CORE-BEHIND ("take theirs") fell to HARD-UNREGISTERED-CORE-DRIFT ("refile or revert") at rc 0.
# The candidate is now staged with its read status read. Warm on the STALE consumer, then empty the
# OLD-release blob's `.s` and `.c` -- the empty-serve mode; a full serve already propagated 125.
AM="$(mktemp -d "$WORK/ud-anc-memo.XXXXXX")"
AI_DLC_RECONCILE_MEMO="$AM" ud_eng "$SCRIPT" "$DIST" "$BASE" "$STALE" > "$WORK/am.ctl" 2>/dev/null; am_rc=$?
am_n=0
for am_f in "$AM"/"s "*" ${OLD}:core%2Fteam-roles%2Fdev.md.s"; do [ -f "$am_f" ] || continue; am_n=$((am_n + 1)); : > "$am_f"; : > "${am_f%.s}.c"; done
AI_DLC_RECONCILE_MEMO="$AM" ud_eng "$SCRIPT" "$DIST" "$BASE" "$STALE" > "$WORK/am.out" 2> "$WORK/am.err"; am_frc=$?
if [ "$am_rc" != 0 ] || ! grep -q "^HARD-CORE-BEHIND	$REL	" "$WORK/am.ctl" || [ "$am_n" -ne 1 ]; then
  bad "FIXTURE BROKEN — the ancestor memo cell's warm run was rc=$am_rc with no HARD-CORE-BEHIND row for $REL, or found $am_n memo key(s) for its ancestor blob (want 1)"
elif [ "$am_frc" = 2 ] && grep -qF 'could not be served by the reconcile memo' "$WORK/am.err" \
     && ! grep -q "	$REL	" "$WORK/am.out"; then
  ok "an ancestor blob the memo cannot serve REFUSES — exit 2, the memo named, the stale copy not re-routed to drift"
else
  bad "an ancestor blob the memo cannot serve gave rc=$am_frc and '$(awk -F'\t' -v f="$REL" '$2==f {print $1}' "$WORK/am.out")' for the stale copy — a lost cached object chose its remedy"
fi

# --- A CORE BLOB OR A HUNK STREAM THAT CANNOT BE STAGED: THE NAMED REFUSAL, NEVER DRIFT --------------
# Under a full disk (modelled: `trap '' XFSZ; ulimit -f N`, so a write fails with EFBIG and the script
# lives) a staged file or a `<<<` here-string that cannot be written is EMPTY. `exempt_ranges` once read
# the base blob through `<<<"$base"` and `is_unregistered` fed its hunk classifier from `<<<"$d"`: an
# empty base found no heading and no exemption, an empty hunk stream read `unknown`, and either way a
# declared config edit was reported HARD at rc 0. Each world is calibrated so that every write the scan
# makes BEFORE its guard fits under the limit (the consumer copy, staged first by cr_read; the tree
# listing; the memo fills) and the guarded write does not, so the refusal on stderr is that guard's own:
#   blob   ud_stage_blob (unregistered-drift.sh, the scan loop's one staging of the base blob that
#          `exempt_ranges` reads): the consumer copy is SMALL and the base blob LARGE.
#   hunks  the scan loop's `is_unregistered` status check: the consumer copy and the base blob fit and
#          their diff, every padding line of `## Ownership` edited, is about twice either.
# Both worlds read one padded distribution: the base role file with 400 config lines inserted INSIDE
# `## Ownership`, so deleting or editing them is a declared config edit (each unforced control reads
# CORE-TEMPLATE-SUBSTITUTED). /bin/bash: 3.2 stages every `<<<` in a file.
FD="$WORK/forced"; mkdir -p "$FD/cons/.claude/team-roles"
cp -R "$DIST" "$FD/dist"
awk '{ print } /^- `src\/` \(application source code\)$/ { for (i = 0; i < 400; i++) printf "- `pad%03d/` (a directory this project keeps, one config line of many)\n", i }' \
  "$BASECONTENT" > "$FD/dist/core/$REL"
git -C "$FD/dist" -c user.email=f@f -c user.name=fixture add -A
git -C "$FD/dist" -c user.email=f@f -c user.name=fixture commit -qm padded
FB="$(git -C "$FD/dist" rev-parse HEAD)"
sed 's|- `src/` (application source code)|- `lib/` (this project keeps its source here)|' "$BASECONTENT" > "$FD/cons/.claude/$REL"
FH="$WORK/forced-hunks"; mkdir -p "$FH/cons/.claude/team-roles"
sed 's|^\(- `pad[0-9]*/` (a directory\) this project keeps|\1 this consumer keeps|' "$FD/dist/core/$REL" > "$FH/cons/.claude/$REL"
f_blob="$(wc -c < "$FD/dist/core/$REL" | tr -d ' ')"
f_cons="$(wc -c < "$FD/cons/.claude/$REL" | tr -d ' ')"
h_cons="$(wc -c < "$FH/cons/.claude/$REL" | tr -d ' ')"
h_diff="$(diff "$FD/dist/core/$REL" "$FH/cons/.claude/$REL" | wc -c | tr -d ' ')"
f_ls="$(git -C "$FD/dist" ls-tree -r --name-only "$FB" | wc -c | tr -d ' ')"
f_blk="$( ( trap '' XFSZ; ulimit -f 1; printf '%08192d' 0 > "$FD/blk" ) 2>/dev/null; wc -c < "$FD/blk" | tr -d ' ')"
# fx_cal <blocks> <bytes that must land> <bytes that must not> -> 0 when, under the limit, a write of the first size
# lands whole and a here-string of the second is not staged
fx_cal() {
  local _hs
  [ -n "$1" ] && [ "$1" -gt 0 ] || return 1
  /bin/bash -c 'trap "" XFSZ; ulimit -f "$1" || exit 97; printf "%0${2}d" 0 > "$3"' _ "$1" "$2" "$FD/cal" 2>/dev/null
  [ "$(wc -c < "$FD/cal" | tr -d ' ')" = "$2" ] || return 1
  _hs="$(/bin/bash -c 'trap "" XFSZ; ulimit -f "$1" || exit 97; wc -c <<<"$2"' _ "$1" "$(printf "%0${3}d" 0)" 2>/dev/null)"
  case "$_hs" in *[1-9]*) return 1 ;; esac
  return 0
}
f_fit="$f_cons"; [ "$f_ls" -le "$f_fit" ] || f_fit="$f_ls"
h_fit="$f_blob"; [ "$h_cons" -le "$h_fit" ] || h_fit="$h_cons"; [ "$f_ls" -le "$h_fit" ] || h_fit="$f_ls"
f_lim=""; h_lim=""
case "$f_blk" in ''|*[!0-9]*|0) ;; *) f_lim=$(( ((f_fit + f_blob) / 2) / f_blk )); h_lim=$(( ((h_fit + h_diff) / 2) / f_blk )) ;; esac
f_st() { awk -F'\t' -v f="$REL" '$2==f {print $1; exit}' "$1"; }
if ! fx_cal "$f_lim" "$f_fit" "$f_blob"; then
  bad "FIXTURE BROKEN — calibration: under ulimit -f ${f_lim:-?} (block ${f_blk:-?} B) a ${f_fit}-byte write (consumer copy, listing) did not land whole or a ${f_blob}-byte base blob was staged; the blob cell cannot reach its guard"
else
  ud_eng "$SCRIPT" "$FD/dist" "$FB" "$FD/cons" > "$FD/u.out" 2>/dev/null; f_urc=$?
  if [ "$f_urc" = 0 ] && [ "$(f_st "$FD/u.out")" = CORE-TEMPLATE-SUBSTITUTED ]; then
    ok "unforced control: deleting the 400 config lines of the ${f_blob}-byte role file reads CORE-TEMPLATE-SUBSTITUTED"
  else
    bad "FIXTURE BROKEN — unforced control rc=$f_urc status '$(f_st "$FD/u.out")'; the blob cell has no healthy answer"
  fi
  # IN PROCESS, the limit set inside the pass (ud_eng_lim). The memo is the same either way: lib.sh's source-time block
  # (core/skills/ai-dlc-update/reconcile/lib.sh:1013) runs only at $BASH_SUBSHELL 0, but the in-process pass is handed
  # an exported memo that ai_dlc_memo_dir adopts (lib.sh:889), and every memo fill is written under the same limit.
  ud_eng_lim "$f_lim" "$SCRIPT" "$FD/dist" "$FB" "$FD/cons" > "$FD/f.out" 2> "$FD/f.err"; f_frc=$?
  # The cli twin of the forced outcome: the same run as a PROGRAM under the same limit, byte for byte. The tag is set
  # inside the `-c` wrapper, just before the exec, so it lands on the subject's own start.
  /bin/bash -c 'trap "" XFSZ; ulimit -f "$1" || exit 97; FXCELL="$2"; export FXCELL; shift 2; exec /bin/bash "$@"' _ "$f_lim" cli-forced "$SCRIPT" "$FD/dist" "$FB" "$FD/cons" > "$FD/c.out" 2> "$FD/c.err"; f_crc=$?
  if [ "$f_crc" = "$f_frc" ] && cmp -s "$FD/f.out" "$FD/c.out" && cmp -s "$FD/f.err" "$FD/c.err"; then
    ok "cli-forced: the program under ulimit -f $f_lim answers exactly as the in-process pass (stdout, stderr, rc=$f_crc)"
  else
    bad "cli-forced: the program under ulimit -f $f_lim (rc=$f_crc) and the in-process pass (rc=$f_frc) differ in status, stdout or stderr"
  fi
  if [ "$f_frc" -ne 0 ] && [ "$f_frc" -ne 97 ] && [ -z "$(f_st "$FD/f.out")" ] \
     && grep -qF "unregistered-drift: REFUSED — core/$REL at $FB could not be" "$FD/f.err"; then
    ok "forced blob: a ${f_blob}-byte base blob that cannot be staged under ulimit -f $f_lim refuses at the blob staging, naming the blob (rc=$f_frc)"
  else
    bad "forced blob: a base blob that cannot be staged under ulimit -f $f_lim gave rc=$f_frc status '$(f_st "$FD/f.out")' and no blob-staging refusal — stderr: $(grep -m1 REFUSED "$FD/f.err")"
  fi
fi
if ! fx_cal "$h_lim" "$h_fit" "$h_diff"; then
  bad "FIXTURE BROKEN — calibration: under ulimit -f ${h_lim:-?} (block ${f_blk:-?} B) a ${h_fit}-byte write (blob, consumer copy, listing) did not land whole or a ${h_diff}-byte hunk stream was staged; the hunks cell cannot reach its guard"
else
  ud_eng "$SCRIPT" "$FD/dist" "$FB" "$FH/cons" > "$FH/u.out" 2>/dev/null; h_urc=$?
  if [ "$h_urc" = 0 ] && [ "$(f_st "$FH/u.out")" = CORE-TEMPLATE-SUBSTITUTED ]; then
    ok "unforced control: a ${h_diff}-byte diff inside ## Ownership reads CORE-TEMPLATE-SUBSTITUTED"
  else
    bad "FIXTURE BROKEN — hunks unforced control rc=$h_urc status '$(f_st "$FH/u.out")'; the hunks cell has no healthy answer"
  fi
  ud_eng_lim "$h_lim" "$SCRIPT" "$FD/dist" "$FB" "$FH/cons" > "$FH/f.out" 2> "$FH/f.err"; h_frc=$?
  if [ "$h_frc" -ne 0 ] && [ "$h_frc" -ne 97 ] && [ -z "$(f_st "$FH/f.out")" ] \
     && grep -qF "unregistered-drift: REFUSED — the setup-site exemption ranges or the diff hunks of core/$REL at $FB could not be" "$FH/f.err"; then
    ok "forced hunks: a ${h_diff}-byte hunk stream that cannot be staged under ulimit -f $h_lim refuses at the hunk check, naming it (rc=$h_frc)"
  else
    bad "forced hunks: a hunk stream that cannot be staged under ulimit -f $h_lim gave rc=$h_frc status '$(f_st "$FH/f.out")' and no hunk refusal — stderr: $(grep -m1 REFUSED "$FH/f.err")"
  fi
fi

echo
report_end setup-config-drift
