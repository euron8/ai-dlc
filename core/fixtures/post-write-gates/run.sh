#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# Ambient AI_DLC_* cleared, as the suite does: the R arms drive the real hook-registration gate, and
# an inherited tunable would test the operator's config, not the runner. AI_DLC_PROJECT_ROOT is set
# per invocation below, never inherited, so clearing it here loses nothing.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# post-write-gates — reconcile/post-write-gates.sh keys every post-write gate's verdict on the gate's
# OWN exit code, never on its text, and a gate whose exit code was not observed is UNDECIDED.
#
# THE DEFECT. A consumer session ran the update skill's post-write gates as
# `setup-site-drift.sh … | tail -3; echo "rc=${pipestatus[1]}"`, read `rc=` with nothing after it,
# and passed the gates on the last three lines of prose. A gate that prints a clean last line and
# exits non-zero, or prints its refusal above the last three lines, read as clean.
#
# TWO KINDS OF ARM.
#   A*  every gate replaced by a stub (`--stub <gate>=<script>`) whose output and exit code this
#       fixture controls, so each arm separates the two: a clean last line over a non-zero exit, a
#       refusal above three clean lines, the word FAIL in prose over exit 0, a gate program that is
#       not there, a gate that exits 127, the hard-blockers rows its print mode exits 0 over.
#   R*  ONE gate left REAL and the other four stubbed, against a seeded world the real program
#       accepts, so the runner's own INVOCATION of that gate — its flags and argument order — is
#       what the arm reads. A stub-only suite cannot see that wiring at all: dropping `--root` from
#       the hook-registration call, `--post-apply` from the hard-blockers call, or swapping
#       setup-site-drift's arguments all passed every A arm. R0 runs all five real and is the only
#       arm that can reach exit 0, so the standard is shown SATISFIABLE.
# Every arm is PRESENCE-shaped — it requires a specific `GATE`/`POST-WRITE-GATES` line, or a line in
# the gate's own out file, to APPEAR — so a runner that prints nothing fails all of them.
#
# A RUN WITH ANY OVERRIDE EXITS 1. The runner exits 0 only when every gate passed AND no gate was
# stubbed, and says `overrides-in-force` on its summary otherwise; every A and R arm but R0 is a
# stubbed run and expects exactly that.
#
# THE RUNNER IS ASKED IN PROCESS. It is loadable (pwg_main), so every arm reads one inproc_run pass of it (pwg_ip below).
# Three CLI starts remain, one per distinct exit (R0 = 0, A1 = 1, A7 = 2), each compared byte for byte with that arm's own
# in-process pass: stdout, stderr, exit and the per-gate .out files. The real leftover-tokens gate is still a program: the
# runner starts itself for it.
#
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: an absent runner, or one that carries neither half of the in-process wrap,
# prints SKIP and exits 0 on a consumer, never an ok; in the distribution either is FIXTURE BROKEN.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
PWG="$(pick "$HERE/../../skills/ai-dlc-update/reconcile/post-write-gates.sh" \
            "$HERE/../../../.claude/skills/ai-dlc-update/reconcile/post-write-gates.sh")"
if [ -z "$PWG" ]; then
  echo "SKIP: subject absent — reconcile/post-write-gates.sh predates this fixture's pull"
  fx_skip_exit "$HERE"
fi
RDIR="$(cd "$(dirname "$PWG")" && pwd)"
# The hook-registration gate runs the CONSUMER's installed validator, so the seeded consumer gets a
# copy of the real one: core/scripts/ in the distribution, scripts/ai-dlc/ on a consumer.
HRV="$(pick "$HERE/../../scripts/validate-hook-registration.sh" \
            "$HERE/../../../scripts/ai-dlc/validate-hook-registration.sh")"
# The taught-schema gate runs the CONSUMER's installed sync-taught-schema.sh against the consumer's
# .claude/schemas/: core/scripts/ + core/schemas/ in the distribution, scripts/ai-dlc/ + .claude/schemas/
# on a consumer.
STS="$(pick "$HERE/../../scripts/sync-taught-schema.sh" \
            "$HERE/../../../scripts/ai-dlc/sync-taught-schema.sh")"
SPB="$(pick "$HERE/../../schemas/provenance-block.json" \
            "$HERE/../../../.claude/schemas/provenance-block.json")"
SGV="$(pick "$HERE/../../schemas/gate-adjudication-verdict.json" \
            "$HERE/../../../.claude/schemas/gate-adjudication-verdict.json")"

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }

# THE PRE-WRAP GATE. A runner with neither half of the wrap (`pwg_main() {`, the column-0 source guard) predates it and
# SKIPs; exactly one half is a respelled subject this fixture cannot drive, and FAILs before anything is loaded.
pwg_halves() { # pwg_halves <file> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF 'pwg_main() {' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_ph="$(pwg_halves "$PWG")" || exit 2
case "$_ph" in
  11) : ;;
  00) echo "SKIP: post-write-gates: $PWG predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$PWG carries one half of the in-process wrap (pwg_main line, column-0 source guard: $_ph) -- a respelled subject this fixture cannot drive"
     report_end post-write-gates ;;
esac
inproc_load "$PWG" || { echo "FIXTURE BROKEN: inproc_load of $PWG failed" >&2; exit 2; }

W="$(mktemp -d "${TMPDIR:-/tmp}/pwg-fx-XXXXXX")" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
trap 'chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"' EXIT
S="$W/stubs"; mkdir -p "$S"
for need in hard-blockers.sh setup-site-drift.sh settings-merge.sh; do
  [ -f "$RDIR/$need" ] || { echo "FIXTURE BROKEN: reconcile/$need is not beside the runner at $RDIR" >&2; exit 2; }
done
[ -n "$HRV" ] || { echo "FIXTURE BROKEN: validate-hook-registration.sh found in neither layout" >&2; exit 2; }
[ -n "$STS" ] && [ -n "$SPB" ] && [ -n "$SGV" ] \
  || { echo "FIXTURE BROKEN: sync-taught-schema.sh or its two schemas found in neither layout (script='$STS' schemas='$SPB' '$SGV')" >&2; exit 2; }
STS="$(cd "${STS%/*}" && pwd)/sync-taught-schema.sh"
HRV="$(cd "${HRV%/*}" && pwd)/validate-hook-registration.sh"
echo "post-write-gates: taught-schema from $STS, $SPB, $SGV"
# IN PROCESS (BL-878). The fixture's own drives of sync-taught-schema.sh are sts_f calls (sts_main, a pass of $STS); one program
# start per distinct outcome (cli-ts-render, cli-ts-decoy) is compared byte for byte with its in-process twin.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A script with neither the `sts_main() {` line nor the column-0 source guard
# predates the wrap: SKIP and exit 0 (FIXTURE BROKEN in the distribution). Exactly one half FAILS; an unreadable one is FIXTURE ERROR.
ts_halves() { # ts_halves <file> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF 'sts_main() {' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_th="$(ts_halves "$STS")" || exit 2
case "$_th" in
  11) : ;;
  00) echo "SKIP: post-write-gates: $STS predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$STS carries one half of the in-process wrap (sts_main line, column-0 source guard: $_th) -- a respelled subject this fixture cannot drive"
     report_end post-write-gates ;;
esac
sts_f() { # sts_f <installed copy> [args...] -> sts_main's stdout, stderr and exit, logged as a pass of $STS
  local _f="$1"; shift
  case "$_f" in */sync-taught-schema.sh) ;; *) echo "FIXTURE BROKEN: sts_f was handed $_f, not a sync-taught-schema.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$STS" ] || INPROC_LOADED="$STS"; inproc_run "${_f%/*}/sync-taught-schema.sh" sts_main "$@" )
}
# The two world controls below ask hard-blockers.sh and the consumer copy of the hook-registration validator in process too.
# Neither is ever inproc_load-ed: INPROC_LOADED is the runner and pwg_ip relies on it. Each is gated like the two above.
wc_halves() { # wc_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_bh="$(wc_halves "$RDIR/hard-blockers.sh" hb_main)" || exit 2
case "$_bh" in
  11) : ;;
  00) echo "SKIP: post-write-gates: $RDIR/hard-blockers.sh predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$RDIR/hard-blockers.sh carries one half of the in-process wrap (hb_main line, column-0 source guard: $_bh) -- a respelled subject this fixture cannot drive"
     report_end post-write-gates ;;
esac
_rh="$(wc_halves "$HRV" hr_main)" || exit 2
case "$_rh" in
  11) : ;;
  00) echo "SKIP: post-write-gates: $HRV predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$HRV carries one half of the in-process wrap (hr_main line, column-0 source guard: $_rh) -- a respelled subject this fixture cannot drive"
     report_end post-write-gates ;;
esac
# Every `!` input is named here, below every SKIP gate: a run that ends in a SKIP names none, and hermetic-run.sh reports it
# as PENDING on a consumer, never as a pass.
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/post-write-gates.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/hard-blockers.sh"
echo "HERMETIC-CONSUMED core/scripts/validate-hook-registration.sh"
echo "HERMETIC-CONSUMED core/scripts/sync-taught-schema.sh"
echo "HERMETIC-CONSUMED core/schemas/provenance-block.json"
echo "HERMETIC-CONSUMED core/schemas/gate-adjudication-verdict.json"
hb_f() { # hb_f [args...] -> hb_main's stdout, stderr and exit: a pass of hard-blockers.sh at its own path
  ( INPROC_LOADED=""; inproc_run "$RDIR/hard-blockers.sh" hb_main "$@" )
}
hr_f() { # hr_f <installed copy> [args...] -> hr_main's stdout, stderr and exit, logged as a pass of $HRV
  local _f="$1"; shift
  case "$_f" in */validate-hook-registration.sh) ;; *) echo "FIXTURE BROKEN: hr_f was handed $_f, not a validate-hook-registration.sh" >&2; return 125 ;; esac
  ( INPROC_LOADED="$HRV"; inproc_run "${_f%/*}/validate-hook-registration.sh" hr_main "$@" )
}
ts_same() { # ts_same <cell-id> -> 0 when $W/<id>.{ip,cl}.{out,err,rc} agree
  cmp -s "$W/$1.ip.out" "$W/$1.cl.out" && cmp -s "$W/$1.ip.err" "$W/$1.cl.err" && cmp -s "$W/$1.ip.rc" "$W/$1.cl.rc"
}

stub() { # stub <name> <exit> <line>... — a gate that prints the lines and exits <exit>
  local n="$1" x="$2"; shift 2
  { echo '#!/usr/bin/env bash'; for l in "$@"; do printf 'echo %q\n' "$l"; done; echo "exit $x"; } > "$S/$n.sh"
}
stub ok-lt   0 "LEFTOVER-TOKENS none"
stub ok-ssd  0 "SETUP-SITE-SCANNED 4 files" "SETUP-SITE-OK"
stub ok-hr   0 "UNREGISTERED none" "DANGLING none"
stub ok-ts   0 "sync-taught-schema: PASS — 1 taught example(s), all rendered from their schemas; 0 hand-written."
# A9: the taught-schema gate fails — a stale region, exit 1.
stub ts-fail 1 "FAIL  .claude/skills/ai-dlc/steps/taught.md: the generated 'provenance-block/adversary-pass' example is STALE" \
               "sync-taught-schema: FAIL — the taught schema and the read schema are not the same schema."
stub ok-hb   0 "<!-- BEGIN GENERATED: hard-blockers -->" "0 HARD blockers." "<!-- END GENERATED: hard-blockers -->"
# A1: the filed shape — a clean last line over a non-zero exit.
stub cleanlast 1 "SETUP-SITE-SCANNED 4 files" "SETUP-SITE-OK"
# A3: the refusal is printed ABOVE the last three lines, which are clean.
stub buried 1 "SETUP-SITE-DRIFT steps/deploy-validate.md:26 outside every declared span" \
              "SETUP-SITE-OK team-roles/dev.md" "SETUP-SITE-OK team-roles/qa.md" "SETUP-SITE-SCANNED 4 files"
# A4: the ALLOW twin — the word FAIL in prose, exit 0. A runner keyed on words calls this a FAIL.
stub prosefail 0 "note: a FAIL here would name the file" "SETUP-SITE-OK"
# A5b: the gate's own file exists and a program IT runs does not — the validator's body is python3.
stub gate127 127 "validate-hook-registration.sh: line 147: python3: command not found"
# A6: hard-blockers shapes. The degenerate row is spelled as hard-blockers.sh prints it
# (`%-32s %s`, inside the generated region, under the affirmative line), at exit 0.
stub hb-rc1   1 "0 HARD blockers."
stub hb-ref   0 "DETECTOR-REFUSED                 layer-drift.sh exited 2 without classifying"
stub hb-hard  0 "HARD-OVERRIDE-DRIFT-SECTION      .claude/skills/ai-dlc/steps/x.md"
stub hb-deg   0 "<!-- BEGIN GENERATED: hard-blockers — rendered by reconcile/hard-blockers.sh; do not hand-edit -->" \
                "0 HARD blockers." \
                "DRIFT-RANGE-DEGENERATE           this run could not fire layer-drift.sh's range-keyed adjudication arms — base and theirs resolve to the same commit — so the list above is silent about the layer rather than clean on it. Re-run with the PULL's base; post-apply, pass --post-apply." \
                "<!-- END GENERATED: hard-blockers -->"

ARGS="$W/dist $W/base $W/consumer $W/theirs"
OK_LT="leftover-tokens=$S/ok-lt.sh"; OK_SSD="setup-site-drift=$S/ok-ssd.sh"
OK_HR="hook-registration=$S/ok-hr.sh"; OK_HB="hard-blockers=$S/ok-hb.sh"
GATE_NAMES="leftover-tokens setup-site-drift hook-registration taught-schema hard-blockers"
okstub() { case "$1" in leftover-tokens) echo "$S/ok-lt.sh" ;; setup-site-drift) echo "$S/ok-ssd.sh" ;;
                         hook-registration) echo "$S/ok-hr.sh" ;; taught-schema) echo "$S/ok-ts.sh" ;;
                         hard-blockers) echo "$S/ok-hb.sh" ;; esac; }

# --- the real-gate world ------------------------------------------------------------------------
# A distribution repo with two commits and a consumer that each real gate accepts post-apply:
#   setup-site-drift   the four files setup-sites.md declares, with every site locatable in theirs;
#                      the consumer fills the two heading-block sites and is byte-identical elsewhere.
#   leftover-tokens    the consumer's team-role files carry no `{token}` on a live line.
#   hook-registration  one ai-dlc hook on disk, registered in settings.json, and settings-merge.sh
#                      where the validator binds its ownership pattern.
#   hard-blockers      a non-degenerate range, and the reconcile-blocking-list seed's wrong-base
#                      artefact: a non-machinery step file whose non-token line moved upstream, which
#                      the consumer carries at theirs with its token substituted. Against the PULL's
#                      base it is HARD-UNREGISTERED-CORE-DRIFT; under --post-apply it is not. That
#                      is what lets an arm see a dropped `--post-apply`.
#   taught-schema      the consumer's own copy of sync-taught-schema.sh and both taught schemas, and
#                      one provenance region (steps/taught.md, in dist and consumer alike) RENDERED by
#                      that script's sync mode, so --check reads it current.
# A DECOY tree is exported as AI_DLC_PROJECT_ROOT for every R run. Its one registration DANGLES, so a
# validator invoked without `--root` judges the decoy and exits 1; with `--root` it judges the
# consumer. Without the decoy the validator would walk up from its own install path to the same
# consumer and a dropped `--root` would be invisible. The decoy also carries the schemas and a STALE
# taught.md region, so a taught-schema gate that drops its own AI_DLC_PROJECT_ROOT=<consumer> prefix
# inherits the decoy root and fails.
RW="$W/world"; RD="$RW/dist"; RC="$RW/consumer"; RX="$RW/decoy"
mkdir -p "$RD/core/team-roles" "$RD/core/skills/ai-dlc/steps" \
         "$RC/.claude/team-roles" "$RC/.claude/skills/ai-dlc/steps" "$RC/.claude/hooks" \
         "$RC/.claude/skills/ai-dlc-update/reconcile" "$RC/scripts/ai-dlc" \
         "$RX/.claude/skills/ai-dlc-update/reconcile" "$RC/.claude/schemas" "$RX/.claude/schemas" \
         "$RX/.claude/skills/ai-dlc/steps"
role() { printf '# %s\n\n## Ownership\n\n%s\n\n## Responsibilities\n\n- build\n' "$1" "$2"; }
role dev '{ownership_paths}' > "$RD/core/team-roles/dev.md"
role qa  '{ownership_paths}' > "$RD/core/team-roles/qa.md"
printf '%s\n' '# Deploy' '' '### 2. Deploy' '' "Run the project's deployment command:" '```' '{deploy_command}' '```' \
  '' '### 3. Smoke Tests' '' '```' '{smoke_test_command} 2>&1 | tee test-results/smoke-test-output.txt' '```' \
  > "$RD/core/skills/ai-dlc/steps/deploy-validate.md"
printf '%s\n' '# Implementation' '' '- Dev teammates run live smoke tests' \
  '  ({smoke_test_command}) and log output in the story file. Unit tests' '  alone are not sufficient.' \
  > "$RD/core/skills/ai-dlc/steps/implementation.md"
moved() { printf '# Moved step\n\nowner: %s\npad line one, unchanged across the range.\npad line two, unchanged across the range.\nrule: %s\n' "$1" "$2"; }
moved '{project_name}' base-text > "$RD/core/skills/ai-dlc/steps/moved.md"
cp "$STS" "$RC/scripts/ai-dlc/sync-taught-schema.sh"
cp "$SPB" "$SGV" "$RC/.claude/schemas/"; cp "$SPB" "$SGV" "$RX/.claude/schemas/"
ts_region() { printf '# Taught\n\n<!-- BEGIN GENERATED: provenance-block/adversary-pass — source: .claude/schemas/provenance-block.json; do not edit by hand -->\n%s<!-- END GENERATED: provenance-block -->\n' "$1"; }
ts_region '' > "$RC/.claude/skills/ai-dlc/steps/taught.md"
ts_region $'stale example\n' > "$RX/.claude/skills/ai-dlc/steps/taught.md"
# Rendered by the real producer, never hand-written: sync mode fills the empty region in the consumer.
# The program renders a copy of the consumer taken before the write; cli-ts-render, below, compares the two.
RCC="$RW/consumer-cli"; cp -R "$RC" "$RCC"
AI_DLC_PROJECT_ROOT="$RC" sts_f "$RC/scripts/ai-dlc/sync-taught-schema.sh" > "$W/cli-ts-render.ip.out" 2> "$W/cli-ts-render.ip.err"; ts_rr=$?
echo "$ts_rr" > "$W/cli-ts-render.ip.rc"
AI_DLC_PROJECT_ROOT="$RCC" FXCELL=cli-ts-render bash "$RCC/scripts/ai-dlc/sync-taught-schema.sh" > "$W/cli-ts-render.cl.out" 2> "$W/cli-ts-render.cl.err"; echo "$?" > "$W/cli-ts-render.cl.rc"
[ "$ts_rr" = 0 ] && grep -qF 'rendered 1 example(s) from the taught schemas; 1 file(s) updated.' "$W/cli-ts-render.ip.out" \
  || { echo "FIXTURE BROKEN: sync-taught-schema.sh sync mode did not render the seeded region (rc=$ts_rr)" >&2; sed 's/^/  /' "$W/cli-ts-render.ip.out" "$W/cli-ts-render.ip.err" >&2; exit 2; }
cp "$RC/.claude/skills/ai-dlc/steps/taught.md" "$RD/core/skills/ai-dlc/steps/taught.md"
gd() { git -C "$RD" -c user.email=f@f -c user.name=fixture "$@" >/dev/null 2>&1; }
world_git -C "$RD" init -q && gd add -A && gd commit -q -m base || { echo "FIXTURE BROKEN: could not commit the world's base" >&2; exit 2; }
R_BASE="$(git -C "$RD" rev-parse HEAD)"
moved '{project_name}' theirs-text > "$RD/core/skills/ai-dlc/steps/moved.md"
gd add -A && gd commit -q -m theirs || { echo "FIXTURE BROKEN: could not commit the world's theirs" >&2; exit 2; }
R_THEIRS="$(git -C "$RD" rev-parse HEAD)"
role dev 'src/'   > "$RC/.claude/team-roles/dev.md"
role qa  'tests/' > "$RC/.claude/team-roles/qa.md"
cp "$RD/core/skills/ai-dlc/steps/deploy-validate.md" "$RD/core/skills/ai-dlc/steps/implementation.md" "$RC/.claude/skills/ai-dlc/steps/"
moved acme theirs-text > "$RC/.claude/skills/ai-dlc/steps/moved.md"
printf '#!/usr/bin/env bash\n# probe hook for the post-write-gates fixture\nexit 0\n' > "$RC/.claude/hooks/ai-dlc-probe.sh"
printf '{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"bash \\"$CLAUDE_PROJECT_DIR\\"/.claude/hooks/%s"}]}]}}\n' \
  ai-dlc-probe.sh > "$RC/.claude/settings.json"
printf '{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"bash \\"$CLAUDE_PROJECT_DIR\\"/.claude/hooks/%s"}]}]}}\n' \
  ai-dlc-gone.sh > "$RX/.claude/settings.json"
cp "$RDIR/settings-merge.sh" "$RC/.claude/skills/ai-dlc-update/reconcile/"
cp "$RDIR/settings-merge.sh" "$RX/.claude/skills/ai-dlc-update/reconcile/"
cp "$HRV" "$RC/scripts/ai-dlc/validate-hook-registration.sh"
R_ARGS="$RD $R_BASE $RC $R_THEIRS"
# A second consumer, identical but for a STALE taught.md region, for the real taught-schema FAIL arm.
RCS="$RW/consumer-stale"; cp -R "$RC" "$RCS"
ts_region $'stale example\n' > "$RCS/.claude/skills/ai-dlc/steps/taught.md"
RS_ARGS="$RD $R_BASE $RCS $R_THEIRS"

# pwg_ip <tag> [<runner args>] — ONE in-process pass of the runner: its stdout, stderr and exit are the runner's. Under a
# counted run the pass first appends one `#inproc` parent marker to the start log (id i<fixture pid>.<tag>, the previous
# FXCOUNT_PARENT, the runner's path) and exports FXCOUNT_PARENT as that id inside its own subshell, so a program the runner
# starts names the pass as its parent. The id is the caller's tag, unique per pass: the arms run inside $( ), where a
# counter's increment is lost. Every pass goes through here, so the markers equal the runner's `inproc:` passes.
pwg_ip() { (
  _pt="$1"; shift
  if [ -n "${FXCOUNT_LOG:-}" ]; then
    printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$_pt" "${FXCOUNT_PARENT:-}" "$PWG" 2> /dev/null >> "$FXCOUNT_LOG" || :
    export FXCOUNT_PARENT="i$$.$_pt"
  fi
  inproc_run "$PWG" pwg_main "$@"
) }
# merged <tag> — $W/<tag>.o, the text the arms grep, from the pass's two captures $W/<tag>.{out,err}.
merged() { cat "$W/$1.out" "$W/$1.err" > "$W/$1.o"; }
# drive <tag> <ssd-stub> <hb-stub> [extra stub args] — every gate stubbed; writes $W/<tag>.{out,err,o,rc}
# The taught-schema stub is $TS when set (A9), else the passing one.
drive() {
  local t="$1" ssd="$2" hb="$3" ts="${TS:-$S/ok-ts.sh}"; shift 3
  pwg_ip "$t" --out "$W/out-$t" --stub "$OK_LT" --stub "setup-site-drift=$ssd" --stub "$OK_HR" \
       --stub "taught-schema=$ts" --stub "hard-blockers=$hb" "$@" $ARGS > "$W/$t.out" 2> "$W/$t.err"
  echo $? > "$W/$t.rc"; merged "$t"
}
# drive_real <tag> <gate|all> [<runner args>] — that gate real (or all five), the rest stubbed,
# in the world (default args: the current consumer).
drive_real() {
  local t="$1" g="$2" ra="${3:-$R_ARGS}" a sa=""
  for a in $GATE_NAMES; do
    [ "$g" = all ] || [ "$a" = "$g" ] || sa="$sa --stub $a=$(okstub "$a")"
  done
  AI_DLC_PROJECT_ROOT="$RX" pwg_ip "$t" --out "$W/out-$t" $sa $ra > "$W/$t.out" 2> "$W/$t.err"
  echo $? > "$W/$t.rc"; merged "$t"
}
hasre() { grep -qE -- "$2" "$W/$1.o"; }
rc_of() { cat "$W/$1.rc"; }
outf() { printf '%s' "$W/out-$1/$2.out"; }
SUM_ALL_STUBBED='^POST-WRITE-GATES PASS gates=5/5 pass=5 fail=0 undecided=0 overridden=5 overrides-in-force out='
SUM_ONE_REAL='^POST-WRITE-GATES PASS gates=5/5 pass=5 fail=0 undecided=0 overridden=4 overrides-in-force out='

# --- the arms: each prints its own id when it holds -----------------------------------------------
arm_A2() { local t="$1A2"; drive "$t" "$S/ok-ssd.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && [ "$(grep -c '^GATE ' "$W/$t.o")" = 5 ] \
  && hasre "$t" '^GATE leftover-tokens PASS rc=0 ' && hasre "$t" '^GATE setup-site-drift PASS rc=0 ' \
  && hasre "$t" '^GATE hook-registration PASS rc=0 ' && hasre "$t" '^GATE taught-schema PASS rc=0 ' && hasre "$t" '^GATE hard-blockers PASS rc=0 hard=0 refused=0 degenerate=0 ' \
  && hasre "$t" "$SUM_ALL_STUBBED" && echo A2; }
arm_A1() { local t="$1A1"; drive "$t" "$S/cleanlast.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift FAIL rc=1 ' \
  && hasre "$t" '^POST-WRITE-GATES FAIL gates=5/5 pass=4 fail=1 undecided=0 ' && echo A1; }
arm_A3() { local t="$1A3"; drive "$t" "$S/buried.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift FAIL rc=1 ' \
  && grep -qF 'SETUP-SITE-DRIFT steps/deploy-validate.md:26' "$(outf "$t" setup-site-drift)" && echo A3; }
arm_A4() { local t="$1A4"; drive "$t" "$S/prosefail.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift PASS rc=0 ' \
  && hasre "$t" "$SUM_ALL_STUBBED" && echo A4; }
arm_A5() { local t="$1A5"; drive "$t" "$S/no-such-gate.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift UNDECIDED rc=none ' \
  && hasre "$t" '^POST-WRITE-GATES UNDECIDED gates=5/5 pass=4 fail=0 undecided=1 ' && echo A5; }
arm_A5b() { local t="$1A5b"; drive "$t" "$S/gate127.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift UNDECIDED rc=127 ' \
  && hasre "$t" '^POST-WRITE-GATES UNDECIDED gates=5/5 pass=4 fail=0 undecided=1 ' && echo A5b; }
arm_A6a() { local t="$1A6a"; drive "$t" "$S/ok-ssd.sh" "$S/hb-rc1.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hard-blockers FAIL rc=1 ' && echo A6a; }
arm_A6b() { local t="$1A6b"; drive "$t" "$S/ok-ssd.sh" "$S/hb-ref.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hard-blockers FAIL rc=0 hard=0 refused=1 degenerate=0 ' && echo A6b; }
arm_A6c() { local t="$1A6c"; drive "$t" "$S/ok-ssd.sh" "$S/hb-hard.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hard-blockers PASS rc=0 hard=1 refused=0 degenerate=0 ' \
  && hasre "$t" "$SUM_ALL_STUBBED" && echo A6c; }
arm_A6d() { local t="$1A6d"; drive "$t" "$S/ok-ssd.sh" "$S/hb-deg.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hard-blockers FAIL rc=0 hard=0 refused=0 degenerate=1 ' \
  && hasre "$t" '^POST-WRITE-GATES FAIL gates=5/5 pass=4 fail=1 undecided=0 ' && echo A6d; }
# A9: a failing taught-schema gate is a FAIL; A2 is its passing twin, one stub apart.
arm_A9() { local t="$1A9"; TS="$S/ts-fail.sh" drive "$t" "$S/ok-ssd.sh" "$S/ok-hb.sh"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE taught-schema FAIL rc=1 ' \
  && hasre "$t" '^POST-WRITE-GATES FAIL gates=5/5 pass=4 fail=1 undecided=0 ' && echo A9; }
arm_A7() { local t="$1A7"; pwg_ip "$t" --stub "no-such-gate=$S/ok-ssd.sh" $ARGS > "$W/$t.out" 2> "$W/$t.err"; local a7=$?
  echo "$a7" > "$W/$t.rc"; merged "$t"
  [ "$a7" = 2 ] && grep -q "names no gate 'no-such-gate'" "$W/$t.o" && echo A7; }
# A8d: grep's own 2 with the directory PRESENT — one unreadable file under it. The readable file is
# clean, so a runner that took grep's 2 as "no match" would print `LEFTOVER-TOKENS none` and exit 0.
arm_A8d() { local t="$1A8d"; pwg_ip "$t" --leftover-tokens "$LT/unread" > "$W/$t.o" 2>&1; echo $? > "$W/$t.rc"
  [ "$(rc_of "$t")" = 2 ] && hasre "$t" '^LEFTOVER-TOKENS REFUSED — grep exited 2 reading ' && echo A8d; }
# R arms. Each asserts the GATE line AND a line only the REAL program prints, read off its out file.
arm_RLT() { local t="$1RLT"; drive_real "$t" leftover-tokens
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE leftover-tokens PASS rc=0 ' && hasre "$t" "$SUM_ONE_REAL" \
  && grep -qxF 'LEFTOVER-TOKENS none' "$(outf "$t" leftover-tokens)" && echo RLT; }
arm_RSSD() { local t="$1RSSD"; drive_real "$t" setup-site-drift
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE setup-site-drift PASS rc=0 ' && hasre "$t" "$SUM_ONE_REAL" \
  && grep -qE '^SETUP-SITE-SCANNED.*across 4 file\(s\)' "$(outf "$t" setup-site-drift)" \
  && grep -qE '^SETUP-SITE-OK[[:space:]]+\.claude/team-roles/dev\.md[[:space:]]+differs from theirs only inside declared spans' "$(outf "$t" setup-site-drift)" \
  && echo RSSD; }
arm_RHR() { local t="$1RHR"; drive_real "$t" hook-registration
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hook-registration PASS rc=0 ' && hasre "$t" "$SUM_ONE_REAL" \
  && grep -qxF "hook-registration: root $RC" "$(outf "$t" hook-registration)" \
  && grep -qF 'UNREGISTERED: none (1 present hook(s) checked)' "$(outf "$t" hook-registration)" && echo RHR; }
arm_RHB() { local t="$1RHB"; drive_real "$t" hard-blockers
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE hard-blockers PASS rc=0 hard=0 refused=0 degenerate=0 ' \
  && hasre "$t" "$SUM_ONE_REAL" && grep -qxF '0 HARD blockers.' "$(outf "$t" hard-blockers)" && echo RHB; }
# RTS: the real taught-schema gate PASSes on the consumer while the exported root is the stale decoy,
# so it holds only if the gate passes its own AI_DLC_PROJECT_ROOT=<consumer>.
arm_RTS() { local t="$1RTS"; drive_real "$t" taught-schema
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE taught-schema PASS rc=0 ' && hasre "$t" "$SUM_ONE_REAL" \
  && grep -qF 'sync-taught-schema: PASS — 1 taught example(s), all rendered from their schemas; 0 hand-written.' \
       "$(outf "$t" taught-schema)" && echo RTS; }
# RTSF: the real gate against a consumer whose region is stale reads FAIL and names the file.
arm_RTSF() { local t="$1RTSF"; drive_real "$t" taught-schema "$RS_ARGS"
  [ "$(rc_of "$t")" = 1 ] && hasre "$t" '^GATE taught-schema FAIL rc=1 ' \
  && hasre "$t" '^POST-WRITE-GATES FAIL gates=5/5 pass=4 fail=1 undecided=0 ' \
  && grep -qF "FAIL  .claude/skills/ai-dlc/steps/taught.md: the generated 'provenance-block/adversary-pass' example is STALE" \
       "$(outf "$t" taught-schema)" && echo RTSF; }
arm_R0() { local t="$1R0"; drive_real "$t" all
  [ "$(rc_of "$t")" = 0 ] && ! grep -q '^OVERRIDE ' "$W/$t.o" && [ "$(grep -c ' PASS rc=0 ' "$W/$t.o")" = 5 ] \
  && hasre "$t" '^GATE taught-schema PASS rc=0 ' \
  && hasre "$t" '^POST-WRITE-GATES PASS gates=5/5 pass=5 fail=0 undecided=0 overridden=0 out=' && echo R0; }

ALL_ARMS="A1 A2 A3 A4 A5 A5b A6a A6b A6c A6d A7 A8d A9 RLT RSSD RHR RHB RTS RTSF R0"
# arms <tag-prefix> [arm ids] — runs the named arms (default: all); prints the ids that held.
arms() { local p="$1" a; shift; [ $# -gt 0 ] || set -- $ALL_ARMS
  for a in "$@"; do "arm_$a" "$p"; done; }

# --- A8: the leftover-tokens subcommand, against real team-role trees -------------------------
LT="$W/lt"; mkdir -p "$LT/live/.claude/team-roles" "$LT/comment/.claude/team-roles" "$LT/none" "$LT/unread"
printf '# dev\n\n## Ownership\n{ownership_paths}\n' > "$LT/live/.claude/team-roles/dev.md"
printf '# dev\n<!-- {ownership_paths} is filled by setup -->\nsrc/\n' > "$LT/comment/.claude/team-roles/dev.md"
mkdir -p "$LT/unread/.claude/team-roles"
printf '# dev\nsrc/\n' > "$LT/unread/.claude/team-roles/dev.md"
printf '# qa\n{qa_ownership_paths}\n' > "$LT/unread/.claude/team-roles/qa.md"
chmod 000 "$LT/unread/.claude/team-roles/qa.md"

echo "post-write-gates:"
# WORLD CONTROLS — each proves the world can tell a defective gate from a clean one, before any arm is read.
if [ -r "$LT/unread/.claude/team-roles/qa.md" ]; then
  bad "WORLD: chmod 000 left qa.md readable (running as root?) — A8d cannot construct grep's exit 2"
else
  ok "WORLD: an unreadable team-role file is constructible, so A8d reaches grep's exit 2"
fi
wc_hb="$(hb_f "$RD" "$R_BASE" "$RC" "$R_THEIRS" 2>/dev/null)"
grep -qE '^HARD-[A-Z-]+ +(\.claude/)?skills/ai-dlc/steps/moved\.md' <<<"$wc_hb" \
  && ok "WORLD: hard-blockers WITHOUT --post-apply names the wrong-base artefact, so RHB can see a dropped flag" \
  || bad "WORLD: hard-blockers without --post-apply printed no HARD row for moved.md — RHB cannot discriminate"
hr_f "$RC/scripts/ai-dlc/validate-hook-registration.sh" --root "$RX" > "$W/wc-decoy.o" 2>&1; wc_x=$?
[ "$wc_x" = 1 ] && grep -qF 'ai-dlc-gone.sh' "$W/wc-decoy.o" \
  && ok "WORLD: the decoy tree fails hook-registration (DANGLING), so RHR can see a dropped --root" \
  || bad "WORLD: the decoy tree read rc=$wc_x, not 1 with a DANGLING row — RHR cannot discriminate"
AI_DLC_PROJECT_ROOT="$RX" sts_f "$RC/scripts/ai-dlc/sync-taught-schema.sh" --check > "$W/cli-ts-decoy.ip.out" 2> "$W/cli-ts-decoy.ip.err"; wc_t=$?
echo "$wc_t" > "$W/cli-ts-decoy.ip.rc"
[ "$wc_t" = 1 ] && grep -qF 'taught.md: the generated' "$W/cli-ts-decoy.ip.err" \
  && ok "WORLD: the consumer's taught-schema check under the decoy root reads STALE, so RTS can see a dropped AI_DLC_PROJECT_ROOT" \
  || bad "WORLD: the consumer's taught-schema check under the decoy root read rc=$wc_t, not 1 with a STALE row — RTS cannot discriminate"
AI_DLC_PROJECT_ROOT="$RX" FXCELL=cli-ts-decoy bash "$RC/scripts/ai-dlc/sync-taught-schema.sh" --check > "$W/cli-ts-decoy.cl.out" 2> "$W/cli-ts-decoy.cl.err"; echo "$?" > "$W/cli-ts-decoy.cl.rc"
ts_same cli-ts-render && [ "$(cat "$W/cli-ts-render.cl.rc")" = 0 ] && [ -s "$W/cli-ts-render.cl.out" ] \
  && cmp -s "$RC/.claude/skills/ai-dlc/steps/taught.md" "$RCC/.claude/skills/ai-dlc/steps/taught.md" \
  && ok "cli-ts-render: the program renders the same region and prints the same summary, exit 0, exactly as the in-process call does" \
  || bad "cli-ts-render: the program and the in-process call differ, or the outcome is not exit 0 (program rc=$(cat "$W/cli-ts-render.cl.rc"))"
ts_same cli-ts-decoy && [ "$(cat "$W/cli-ts-decoy.cl.rc")" = 1 ] && [ -s "$W/cli-ts-decoy.cl.err" ] \
  && ok "cli-ts-decoy: the program refuses the stale region on stderr, exit 1, exactly as the in-process call does" \
  || bad "cli-ts-decoy: the program and the in-process call differ, or the outcome is not the exit-1 refusal (program rc=$(cat "$W/cli-ts-decoy.cl.rc"))"

got=" $(echo $(arms t-)) "
for a in $ALL_ARMS; do
  case "$got" in *" $a "*) ok "$a on the shipped runner" ;; *) bad "$a on the shipped runner"; sed 's/^/        /' "$W/t-$a.o" 2>/dev/null ;; esac
done

pwg_ip lt-live --leftover-tokens "$LT/live" > "$W/lt-live.o" 2>&1; r1=$?
pwg_ip lt-comment --leftover-tokens "$LT/comment" > "$W/lt-comment.o" 2>&1; r2=$?
pwg_ip lt-none --leftover-tokens "$LT/none" > "$W/lt-none.o" 2>&1; r3=$?
[ "$r1" = 1 ] && grep -qF '{ownership_paths}' "$W/lt-live.o" && ok "A8a a live {token} line exits 1 and is named" || bad "A8a live token: rc=$r1"
[ "$r2" = 0 ] && grep -qxF 'LEFTOVER-TOKENS none' "$W/lt-comment.o" && ok "A8b a {token} inside an HTML comment exits 0" || bad "A8b comment token: rc=$r2"
[ "$r3" = 2 ] && grep -qF 'LEFTOVER-TOKENS REFUSED' "$W/lt-none.o" && ok "A8c no team-roles dir is a refusal (2), never a clean" || bad "A8c no dir: rc=$r3"

# --- the CLI starts, each against its arm's in-process pass ----------------------------------------
# twin <arm> <exit> <n .out files> <the arm's runner args> — the runner as a program under FXCELL=cli-<arm>, against the pass
# arm_<arm> made: $W/t-<arm>.{out,err,rc} and its --out directory $W/out-t-<arm>, which that pass alone has written. Holds
# when both exit <exit>, stdout, stderr and the --out directory are byte-identical, the directory holds <n> .out files (0:
# neither side made one) and the run printed something. The runner truncates its .out files, so the arm's directory is moved
# aside before the program writes the same path.
twin() {
  local a="$1" want="$2" nf="$3" p="$W/t-$1" d="$W/out-t-$1" k f n=0 r=""; shift 3
  [ ! -e "$d" ] || mv "$d" "$d.ip"
  FXCELL="cli-$a" bash "$PWG" "$@" > "$p.cli.out" 2> "$p.cli.err"; echo $? > "$p.cli.rc"
  for k in out err rc; do cmp -s "$p.$k" "$p.cli.$k" || r="$r $k-differs"; done
  [ "$(cat "$p.cli.rc")" = "$want" ] || r="$r exit-$(cat "$p.cli.rc")-not-$want"
  [ -s "$p.cli.out" ] || [ -s "$p.cli.err" ] || r="$r printed-nothing"
  for f in "$d"/*.out; do [ ! -f "$f" ] || n=$((n + 1)); done
  [ "$n" = "$nf" ] || r="$r $n-out-files-not-$nf"
  if [ "$nf" = 0 ]; then
    [ ! -e "$d" ] && [ ! -e "$d.ip" ] || r="$r out-dir-made"
  else
    diff -r "$d.ip" "$d" > "$p.dirs" 2>&1 || r="$r out-files-differ"
  fi
  if [ -z "$r" ]; then
    ok "TWIN-$a the runner started as a program exits $want and is byte-identical to its in-process pass (stdout, stderr, $nf .out files)"
  else
    bad "TWIN-$a the runner started as a program and its in-process pass:$r"
    for k in out err rc; do diff "$p.$k" "$p.cli.$k" | sed 's/^/        /'; done
    [ ! -s "$p.dirs" ] || sed 's/^/        /' "$p.dirs"
  fi
}
AI_DLC_PROJECT_ROOT="$RX" twin R0 0 5 --out "$W/out-t-R0" $R_ARGS
twin A1 1 5 --out "$W/out-t-A1" --stub "$OK_LT" --stub "setup-site-drift=$S/cleanlast.sh" --stub "$OK_HR" \
     --stub "taught-schema=$S/ok-ts.sh" --stub "$OK_HB" $ARGS
twin A7 2 0 --stub "no-such-gate=$S/ok-ssd.sh" $ARGS

echo
report_end post-write-gates
