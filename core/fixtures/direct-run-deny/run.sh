#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# direct-run-deny/run.sh -- drive scripts/deny-direct-fixture-run.sh, the hook that refuses a fixture run typed without
# core/scripts/pool-run.sh, with PreToolUse payloads on stdin.
#
# WORLDS, all under one mktemp dir: repo (.git and pool-run.sh), old (.git, no pool-run.sh), toy (pool-run.sh, no .git).
# Every unit is one in-process pass (dfr_main through inproc_run); two cli cells start the hook as a program.
# A deny cell reads the decision out of the JSON; its pass twin differs by the one property the cell names.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
HOOK="$(cd "$HERE/../../.." && pwd)/scripts/deny-direct-fixture-run.sh"
[ -f "$HOOK" ] || { echo "FIXTURE ERROR: $HOOK not found" >&2; exit 2; }
command -v jq >/dev/null 2>&1 || { echo "FIXTURE BROKEN: jq not found; the hook passes everything without it" >&2; exit 2; }
echo "HERMETIC-CONSUMED $HOOK"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }

W="$(mktemp -d "${TMPDIR:-/tmp}/direct-run-deny.XXXXXX")" || exit 2
trap 'rm -rf "$W"' EXIT
R="$W/repo"
mkdir -p "$R/.git" "$R/core/scripts" "$R/core/fixtures/x" "$W/old/.git" "$W/toy/core/scripts" "$W/none"
: > "$R/core/scripts/pool-run.sh"; : > "$W/toy/core/scripts/pool-run.sh"
CTX=mcp__plugin_context-mode_context-mode__ctx_execute

# judge <id> <deny|pass> <payload file>: one pass; the reason of a deny must name both pooled forms.
judge() {
  local out rc got
  out="$(inproc_run "$HOOK" dfr_main < "$3" 2>&1)"; rc=$?
  got=broken
  if [ -z "$out" ]; then got=pass
  elif [ "$(printf '%s' "$out" | jq -r '.hookSpecificOutput | .hookEventName + " " + .permissionDecision' 2>/dev/null)" = "PreToolUse deny" ]; then
    case "$out" in *"bash core/scripts/pool-run.sh "*"bash core/scripts/pool-run.sh -- bash core/scripts/hermetic-run.sh "*) got=deny ;; esac
  fi
  if [ "$rc" = 0 ] && [ "$got" = "$2" ]; then ok "$1: $2"; else bad "$1: want $2, got $got rc $rc: $out"; fi
}
# cell <id> <want> <command> [cwd]; the command is Bash text.
cell() { jq -n --arg c "$3" --arg d "${4-$R}" '{tool_name:"Bash",cwd:$d,tool_input:{command:$c}}' > "$W/$1.json"; judge "$1" "$2" "$W/$1.json"; }
F=core/fixtures/x/run.sh

# --- refused ---
cell plain       deny "bash $F"
cell env-assign  deny "FOO=1 bash $F 2>&1 | tail -3"
cell env-cmd     deny "env X=1 bash $F"
cell absolute    deny "bash $R/$F" /
cell var-root    deny "R=$R; bash \"\$R/$F\"" /
cell cd-name     deny "cd core/fixtures/x && bash run.sh"
cell cd-subshell deny "( cd $R/core/fixtures/x && bash ./run.sh )" /
cell sh          deny "sh $F"
cell zsh-opt     deny "zsh -x $F"
cell by-path     deny "./$F"
cell timeout     deny "timeout 60 bash $F"
cell captured    deny "out=\"\$(bash $F 2>&1)\"; echo \"\$out\""
cell loop        deny "for f in x y; do bash core/fixtures/\$f/run.sh; done"
cell second      deny "echo start
bash $F"
cell hermetic    deny "bash core/scripts/hermetic-run.sh x"
jq -n --arg t "$CTX" --arg d "$R" --arg c "bash $F" '{tool_name:$t,cwd:$d,tool_input:{language:"shell",code:$c}}' > "$W/ctx.json"
judge ctx-shell deny "$W/ctx.json"

# --- passed ---
cell pooled      pass "bash core/scripts/pool-run.sh x"
cell pooled-herm pass "FOO=1 bash core/scripts/pool-run.sh -- bash core/scripts/hermetic-run.sh x"
cell pooled-cmd  pass "bash core/scripts/pool-run.sh -- bash $F"
cell syntax      pass "bash -n $F"
cell readers     pass "grep -n ok $F; cat $F | wc -l; git diff -- $F && ls $F"
cell procsub     pass "diff <(git show HEAD:$F) $R/$F"
cell runners     pass "git push origin b # $F
bash scripts/seed-verdict-store.sh x; bash scripts/pregate-self-check.sh; bash core/scripts/derive-fixture-readsets.sh --list 'x'; : $F"
cell depth       pass "PREPUSH_POOL_DEPTH=1 bash $F"
cell depth-zero  deny "PREPUSH_POOL_DEPTH=0 bash $F"
cell key-only    pass "bash core/scripts/hermetic-run.sh --key-only x"
cell toy         pass "bash $W/toy/$F"
cell toy-cd      pass "cd $W/toy && bash $F"
cell toy-unknown pass "T=\$(mktemp -d); cd \"\$T\" && bash $F"
cell old-tree    pass "bash $F" "$W/old"
cell not-fixture pass "bash $R/other/run.sh"
cell heredoc     pass "cat > n.txt <<'EOF'
bash $F
EOF
echo done"
cell after-doc   deny "cat > n.txt <<'EOF'
text
EOF
bash $F"
cell quoted      pass "git commit -m 'say; bash $F
bash $F' && echo \"x; bash $F\""
cell comment     pass "ls # x; bash $F"
sed 's/"shell"/"python"/' "$W/ctx.json" > "$W/py.json"; judge ctx-python pass "$W/py.json"
sed 's/"Bash"/"Write"/' "$W/plain.json" > "$W/write.json"; judge other-tool pass "$W/write.json"

# --- never wedges ---
: > "$W/empty.json"; judge empty pass "$W/empty.json"
printf '{"tool_name":"Bash","tool_input":{"command":"bash %s"' "$F" > "$W/cut.json"; judge truncated pass "$W/cut.json"
printf '{"tool_name":"Bash","tool_input":"bash %s"}' "$F" > "$W/shape.json"; judge odd-shape pass "$W/shape.json"
out="$(PATH="$W/none" inproc_run "$HOOK" dfr_main < "$W/plain.json" 2>&1)"; rc=$?
if [ "$rc$out" = 0 ]; then ok "no-parser: pass"; else bad "no-parser: rc $rc: $out"; fi

# --- the program itself ---
eq() { # <cell id> <payload>
  local a b ra rb
  a="$(FXCELL="$1" bash "$HOOK" < "$2" 2>&1)"; ra=$?
  b="$(inproc_run "$HOOK" dfr_main < "$2" 2>&1)"; rb=$?
  if [ "$a" = "$b" ] && [ "$ra" = "$rb" ]; then ok "$1: the program answers as the in-process pass"; else bad "$1: program rc $ra [$a], in process rc $rb [$b]"; fi
}
eq cli.deny "$W/plain.json"
eq cli.pass "$W/pooled.json"
report_end direct-run-deny 43
