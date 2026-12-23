#!/usr/bin/env bash
# BL-977 receipt: the CONSUMER pre-push hook's rule-file audit gates only a LOCALLY-OWNED (or
# unresolved) tier-1 finding. A core-owned tier-1 finding prints, enumerated with its `[core]` tag,
# and does not block the consumer's push; a local tier-1 finding does.
#
# usage:  bash receipt-bl977.sh [--root R] [--hook H]
#   --root R  the tree whose audit and hook are judged. Default: walk up from this file to the first
#             directory holding the audit in either layout (core/scripts/ or scripts/ai-dlc/).
#   --hook H  drive H instead of the resolved hook (run.sh passes the resolved hook this way).
# The two hook cells ask the hook in process (pph_main, lib/inproc.sh); a hook that predates that wrap is started as a
# process instead, and one carrying half of the wrap is a FAIL.
# exit 0 PASS, 1 FAIL, 2 the receipt could not run (no audit, no hook, no git).
#
# THE WHOLE HOOK IS DRIVEN, in a scratch consumer git repo holding the audit and its ownership resolver
# at scripts/ai-dlc/ and the hook at .githooks/pre-push. The verdict is the PASS/FAIL line closing the
# hook's `rule-file audit (origin tags` block, never the hook's exit, which other steps also move.
# Three cells, one world each, so no cell's verdict can be satisfied by another cell's seed:
#   core-t1   a tier-1 origin tag in a core-owned file   -> block PASS, and ORIGIN_TAG FLAGGED [core 1
#   local-t1  the same line in a consumer-owned file     -> block FAIL
#   local-t2  a tier-2-only drift line, consumer-owned, run through the audit's own
#             --fail-on=local-deterministic              -> rc 0, and NARRATIVE_DRIFT FLAGGED [core 0 / local 1;
#             run as a program and asked in process (arf_main), the two answers equal on stdout, stderr and exit
# The local-t2 cell is what separates the threshold from `--fail-on=local`, which counts the judgement
# tier and would block that push.
set -uo pipefail
# It git-inits scratch repos: an inherited GIT_DIR (a direct run from a linked worktree) would make `git init`
# create nothing and redirect git onto the caller's repository. The variables lib/preamble.sh unsets.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT=""; HOOK=""
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --root) ROOT="${2:-}"; shift 2 ;;
    --hook) HOOK="${2:-}"; shift 2 ;;
    *) echo "usage: receipt-bl977.sh [--root R] [--hook H]" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "receipt-bl977: $1 needs a value" >&2; exit 2; }
done
if [ -z "$ROOT" ]; then
  d="$HERE"
  while [ "$d" != "/" ]; do
    if [ -f "$d/core/scripts/audit-rule-files.sh" ] || [ -f "$d/scripts/ai-dlc/audit-rule-files.sh" ]; then ROOT="$d"; break; fi
    d="$(dirname "$d")"
  done
fi
[ -n "$ROOT" ] && [ -d "$ROOT" ] || { echo "receipt-bl977: BROKEN -- no root holding audit-rule-files.sh" >&2; exit 2; }
ROOT="$(cd "$ROOT" && pwd)"
if [ -f "$ROOT/core/scripts/audit-rule-files.sh" ]; then
  AUDIT="$ROOT/core/scripts/audit-rule-files.sh"; DEFHOOK="$ROOT/core/git-hooks/pre-push"
else
  AUDIT="$ROOT/scripts/ai-dlc/audit-rule-files.sh"; DEFHOOK="$ROOT/.githooks/pre-push"
fi
RESOLVER="$(dirname "$AUDIT")/core-paths.sh"
[ -n "$HOOK" ] || HOOK="$DEFHOOK"
case "$HOOK" in /*) ;; *) HOOK="$PWD/$HOOK" ;; esac
for f in "$AUDIT" "$RESOLVER" "$HOOK"; do
  [ -f "$f" ] || { echo "receipt-bl977: BROKEN -- $f not found" >&2; exit 2; }
done
command -v git >/dev/null 2>&1 || { echo "receipt-bl977: BROKEN -- git required" >&2; exit 2; }
echo "receipt-bl977: audit $AUDIT"
echo "receipt-bl977: hook  $HOOK"
grep -qxF 'pph_main() {' "$HOOK"; _hd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _hg=$?
case "$_hd$_hg" in
  00) HOOK_INPROC=1 ;;
  11) HOOK_INPROC=0; echo "receipt-bl977: note -- the hook predates the in-process wrap: each hook cell starts it as a process" ;;
  01|10) echo "receipt-bl977: FAIL -- the hook carries one half of the in-process wrap (pph_main line: grep $_hd, column-0 source guard: grep $_hg)"; exit 1 ;;
  *) echo "receipt-bl977: BROKEN -- cannot read $HOOK (grep exit $_hd/$_hg)" >&2; exit 2 ;;
esac
# The audit's own two halves, for the local-t2 cell's in-process twin: neither half skips that twin alone.
grep -qxF 'arf_main() {' "$AUDIT"; _ad=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$AUDIT"; _ag=$?
case "$_ad$_ag" in
  00) AUDIT_INPROC=1 ;;
  11) AUDIT_INPROC=0; echo "receipt-bl977: note -- the audit predates the in-process wrap: SKIP the local-t2 cell's in-process twin" ;;
  01|10) echo "receipt-bl977: FAIL -- the audit carries one half of the in-process wrap (arf_main line: grep $_ad, column-0 source guard: grep $_ag)"; exit 1 ;;
  *) echo "receipt-bl977: BROKEN -- cannot read $AUDIT (grep exit $_ad/$_ag)" >&2; exit 2 ;;
esac
. "$HERE/../lib/inproc.sh" || { echo "receipt-bl977: BROKEN -- cannot source lib/inproc.sh" >&2; exit 2; }

X="$(mktemp -d "${TMPDIR:-/tmp}/receipt-bl977.XXXXXX")" || exit 2
trap 'case "$X" in */receipt-bl977.*) rm -rf -- "$X" ;; esac' EXIT

world() { # <name> -> a scratch consumer git repo with the audit, its resolver and the hook installed
  local p="$X/$1"
  mkdir -p "$p/.claude/skills/ai-dlc" "$p/docs" "$p/scripts/ai-dlc" "$p/.githooks" || return 1
  printf '# Skill\n\nThe lead MUST NOT merge past a red gate.\n' > "$p/.claude/skills/ai-dlc/SKILL.md"
  printf '# Core manifest\n\ncore_manifest:\n  - SKILL.md\n' > "$p/.claude/skills/ai-dlc/core-manifest.md"
  printf '# Conventions\n\nEvery public function MUST carry a docstring.\n' > "$p/docs/coding-conventions.md"
  cp "$AUDIT" "$p/scripts/ai-dlc/audit-rule-files.sh" && cp "$RESOLVER" "$p/scripts/ai-dlc/core-paths.sh" \
    && cp "$HOOK" "$p/.githooks/pre-push" || return 1
  git -c init.defaultBranch=main init -q "$p" >/dev/null 2>&1 || return 1
  printf '%s\n' "$p"
}
# The hook starts the audit, and a `nested` row covers that child only when its logged parent is the hook: under a counted
# run the pass first appends one `#inproc` row to the start log (id i<pid>.<cell>, each cell driven once; the previous
# FXCOUNT_PARENT; the hook's path) and exports that id as FXCOUNT_PARENT. Called inside block's own $( ), so both exports
# end with it. The file asked is the world's own copy; INPROC_LOADED names $HOOK, so the pass is counted there.
hook_run() { # <cell>: the hook over the working directory
  export AI_DLC_READSET_LIVE_TRACE=0
  if [ "$HOOK_INPROC" = 0 ]; then bash .githooks/pre-push; return; fi
  if [ -n "${FXCOUNT_LOG:-}" ]; then
    printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$1" "${FXCOUNT_PARENT:-}" "$HOOK" 2>/dev/null >> "$FXCOUNT_LOG" || :
    export FXCOUNT_PARENT="i$$.$1"
  fi
  INPROC_LOADED="$HOOK"
  inproc_run .githooks/pre-push pph_main
}
block() { # <project> <cell> -> the hook's rule-file audit block, header through its closing PASS/FAIL
  local out
  out="$( cd "$1" && hook_run "$2" </dev/null 2>&1 )"
  awk '/^── rule-file audit \(origin tags/ {on=1} on {print} on && /^   (PASS|FAIL)$/ {exit}' <<<"$out"
}
verdict() { awk '/^   (PASS|FAIL)$/ {v=$1} END {print (v == "" ? "ABSENT" : v)}' <<<"$1"; }
TAG='The lead MUST re-run the gate; this replaced the v0.42.0 behaviour.'
fail=0

p="$(world core)" || { echo "receipt-bl977: BROKEN -- world core not built" >&2; exit 2; }
echo "$TAG" >> "$p/.claude/skills/ai-dlc/SKILL.md"
b="$(block "$p" hook-core-t1)"; v="$(verdict "$b")"
c1=no; grep -q 'ORIGIN_TAG: FLAGGED.*\[core 1 / local 0' <<<"$b" && c1=yes
echo "CELL core-t1 block=$v core1=$c1"
{ [ "$v" = PASS ] && [ "$c1" = yes ]; } || fail=1

p="$(world local)" || { echo "receipt-bl977: BROKEN -- world local not built" >&2; exit 2; }
echo "$TAG" >> "$p/docs/coding-conventions.md"
b="$(block "$p" hook-local-t1)"; v="$(verdict "$b")"
l1=no; grep -q 'ORIGIN_TAG: FLAGGED.*\[core 0 / local 1' <<<"$b" && l1=yes
echo "CELL local-t1 block=$v local1=$l1"
{ [ "$v" = FAIL ] && [ "$l1" = yes ]; } || fail=1

p="$(world drift)" || { echo "receipt-bl977: BROKEN -- world drift not built" >&2; exit 2; }
echo 'The dev MUST comply, because we lost a sprint to this.' >> "$p/docs/coding-conventions.md"
( cd "$p" && FXCELL=cli-local-drift bash scripts/ai-dlc/audit-rule-files.sh --fail-on=local-deterministic ) > "$X/drift.cl.out" 2> "$X/drift.cl.err"; rc=$?
d1=no; grep -q 'NARRATIVE_DRIFT: FLAGGED.*\[core 0 / local 1' "$X/drift.cl.out" && d1=yes
echo "CELL local-t2 rc=$rc drift-local=$d1"
{ [ "$rc" = 0 ] && [ "$d1" = yes ]; } || fail=1
# The twin asks the world's own copy, named as the program was; INPROC_LOADED names $AUDIT, so the pass is counted there.
if [ "$AUDIT_INPROC" = 1 ]; then
  ( cd "$p" || exit 125; INPROC_LOADED="$AUDIT"; inproc_run scripts/ai-dlc/audit-rule-files.sh arf_main --fail-on=local-deterministic ) > "$X/drift.ip.out" 2> "$X/drift.ip.err"; irc=$?
  tw=""
  cmp -s "$X/drift.cl.out" "$X/drift.ip.out" || tw="$tw stdout"
  cmp -s "$X/drift.cl.err" "$X/drift.ip.err" || tw="$tw stderr"
  [ "$rc" = "$irc" ] || tw="$tw exit($rc/$irc)"
  echo "CELL local-t2-twin differs=${tw:-none}"
  if [ -n "$tw" ]; then fail=1; diff "$X/drift.cl.out" "$X/drift.ip.out" | head -5; head -3 "$X/drift.ip.err"; fi
fi

if [ "$fail" = 0 ]; then echo "receipt-bl977: PASS"; exit 0; fi
echo "receipt-bl977: FAIL"
exit 1
