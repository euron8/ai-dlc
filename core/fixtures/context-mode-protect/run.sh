#!/usr/bin/env bash
# context-mode-protect/run.sh — drive the REAL ai-dlc-protect.sh hook with
# synthesized PreToolUse JSON on stdin and prove the verbatim-load boundary
# holds on the shapes a live consumer actually emits.
#
# THE DEFECTS THIS EXISTS TO CATCH. The hook shipped in v0.23.0 and its
# protected set was never touched again while the pipeline gained byte-enforced
# artifacts. Auditing 376KB of the graph consumer's own protection log across
# s289-s296 found four ways a protected file reached context-mode anyway, all
# of them logged as `allowed`:
#
#   1. an absolute path through a story WORKTREE (the literal $CLAUDE_PROJECT_DIR
#      prefix strip missed it, so it matched no pattern)
#   2. a GLOB spanning the file (`cat gate-log*.md` — the token equals no pattern)
#   3. a bare DIRECTORY reference (`wc -l .claude/skills/ai-dlc`)
#   4. ctx_index, which was not in the matcher at all, and which persists what
#      it consolidates into an FTS base that outlives the session
#
# And one that made every one of them moot: on bash 3.2 (the macOS system bash)
# expanding an EMPTY array under `set -u` is an error, so a hook that grew one
# would exit non-zero, emit no decision, and let the tool proceed — a silent
# fail-open that logs nothing. Assertion 0b pins the exit code for that reason.
set -uo pipefail

# The pre-push gate exports every AI_DLC_* tunable a consumer set in settings.json
# into this process. Scrub them so the hook is tested against its own defaults.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"
# The file seed.sh resolved, named here by a path scripts/validate-fixture-inprocess.sh can read from this file.
ROOT="$(cd "$HERE/../../.." && pwd)" || exit 2
HOOK="$ROOT/core/hooks/ai-dlc-protect.sh"
[ -f "$HOOK" ] || HOOK="$ROOT/.claude/hooks/ai-dlc-protect.sh"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# IN PROCESS (BL-878). The subject is loaded once and every drive calls prot_main through inproc_run. A CORE FIXTURE SHIPS AHEAD
# OF ITS SUBJECT, so the shape is checked before anything is loaded: a subject with neither half of the wrap (the
# `prot_main() {` line, the column-0 source guard) predates it and SKIPs; exactly one half is a respelled subject this
# fixture cannot drive and FAILs; an unreadable one is a fixture error.
wrap_bit() { # wrap_bit <grep exit> -> 1 the line is there, 0 it is not; exit 2 on an unreadable subject
  [ "$1" -le 1 ] || { echo "FIXTURE ERROR: cannot read $HOOK (grep exit $1) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  printf '%s' $((1 - $1))
}
grep -qxF 'prot_main() {' "$HOOK"; _wrap="$(wrap_bit $?)" || exit 2
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _wrap="$_wrap$(wrap_bit $?)" || exit 2
case "$_wrap" in
  11) : ;;
  00) echo "SKIP: context-mode-protect: $HOOK predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;;
  *) bad "$HOOK carries one half of the in-process wrap (prot_main line, column-0 source guard: $_wrap) -- a respelled subject this fixture cannot drive"
     report_end context-mode-protect ;;
esac
# Named only past the gate: a SKIP above names no `!` input, so on a consumer core/scripts/hermetic-run.sh excuses the inputs and
# records a PENDING row, not an ordinary pass.
[ -r "$(dirname "$HOOK")/ai-dlc-context-provenance.sh" ] && echo "HERMETIC-CONSUMED core/hooks/ai-dlc-context-provenance.sh"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-protect.sh"
# The load sources the subject in THIS shell: a top-level `exit` in it would end the fixture with nothing asserted, so the
# EXIT trap names that and still removes the seeded tree; the cleanup trap is reinstalled once the load is over.
trap 'echo "FIXTURE BROKEN: loading $HOOK ended the run" >&2; rm -rf "$WORK"; exit 2' EXIT
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: inproc_load of $HOOK failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT

# THE PASS LEDGER. A drive sits in `$( )` and in pipelines, where its status is lost, so each pass clears $PASS_RC, writes
# its status there, and adds a `start` and an `end <want> <got>` row to $PASSES. inproc_run answers a refusal with 125 or 126
# and an EMPTY stdout, which would read as an allow or as silence; passes_ok refuses it.
PASS_RC="$WORK/pass.rc"; PASSES="$WORK/passes"; : > "$PASSES"
pass_start() { : > "$PASS_RC"; echo start >> "$PASSES"; }
pass_end() { echo "$2" > "$PASS_RC"; echo "end $1 $2" >> "$PASSES"; return "$2"; } # pass_end <want> <got>
pass_rc() { local r=""; read -r r < "$PASS_RC"; printf '%s' "${r:-none}"; }
passes_ok() { # -> 0 when at least one pass ran, every one that started ended, and each ended with the status it wanted
  PASS_WHY="$(awk '$1 == "start" { s++ } $1 == "end" { e++; if ($2 != $3) { b++; w = w " " $3 "(want " $2 ")" } }
    END { printf "%d started, %d ended, %d with another status%s", s, e, b, w; exit !(s > 0 && s == e && b == 0) }' "$PASSES")"
}
drive() { # drive <project_dir> <stderr file>, the payload on stdin -> the hook's stdout; one in-process pass
  pass_start
  ( CLAUDE_PROJECT_DIR="$1" inproc_run "$HOOK" prot_main ) 2> "$2"
  pass_end 0 "$?"
}

# raw <project_dir> <json> -> hook stdout (JSON on deny, empty on allow)
raw() { printf '%s' "$2" | drive "$1" /dev/null; }

# decision <project_dir> <json> -> "deny" | "allow", or "exit-<n>" for a pass that did not exit 0: an empty output is an
# allow only at exit 0.
decision() {
  local o; o="$(raw "$1" "$2")"
  [ "$(pass_rc)" = 0 ] || { echo "exit-$(pass_rc)"; return; }
  if grep -q '"permissionDecision": *"deny"' <<<"$o"; then echo deny; else echo allow; fi
}

# JSON builders, one per tool arm.
jf() { jq -nc --arg p "$1" '{tool_name:"mcp__plugin_context-mode_context-mode__ctx_execute_file", tool_input:{path:$p, language:"javascript", code:"x"}}'; }
ji() { jq -nc --arg p "$1" '{tool_name:"mcp__plugin_context-mode_context-mode__ctx_index", tool_input:{path:$p, source:"s"}}'; }
jb() { jq -nc --arg c "$1" '{tool_name:"mcp__plugin_context-mode_context-mode__ctx_batch_execute", tool_input:{commands:[{label:"l", command:$c}]}}'; }
# jbm <label1> <command1> [<label2> <command2> ...] -> a multi-command batch, in order.
jbm() { jq -nc '{tool_name:"mcp__plugin_context-mode_context-mode__ctx_batch_execute",
  tool_input:{commands:[range(0; $ARGS.positional|length; 2) as $i | {label:$ARGS.positional[$i], command:$ARGS.positional[$i+1]}]}}' --args "$@"; }

# expect <want> <project_dir> <json> <label>
expect() {
  local got; got="$(decision "$2" "$3")"
  [ "$got" = "$1" ] && ok "$4" || bad "$4 — classified '$got', expected '$1'"
}

echo "context-mode-protect:"

# --- Assertion 0: SANITY -----------------------------------------------------
[ -x "$HOOK" ] || bad "hook not executable: $HOOK"

# --- Assertion 0b: the hook EXITS 0 (no silent fail-open) --------------------
# A non-zero exit emits no decision and the tool proceeds. The hook must never
# take that path, on any arm, protected or not.
for _j in "$(jf .claude/skills/ai-dlc/SKILL.md)" "$(jf _bmad-output/planning-artifacts/prd.md)" \
          "$(jb 'npm test')" "$(ji .claude/team-roles)"; do
  raw "$PLAIN" "$_j" >/dev/null \
    || bad "hook exited non-zero (silent fail-open: no decision reaches the harness)"
done
ok "hook exits 0 on every arm (no silent fail-open)"

# --- Assertion 1: the ordinary case — a rule file by relative path -----------
expect deny "$PLAIN" "$(jf .claude/skills/ai-dlc/steps/implementation.md)" \
  "rule file (relative) → deny"

# --- Assertion 2: GLOB spanning a protected file -----------------------------
# `gate-log*.md` expands inside the sandbox to include the live gate-log. The
# literal token equals no pattern, so a one-directional match waves it through.
expect deny "$PLAIN" "$(jb 'cat _bmad-output/implementation-artifacts/gate-log*.md')" \
  "glob spanning the live gate-log → deny"
expect deny "$PLAIN" "$(jb 'cat .claude/team-roles/*')" \
  "glob over the role files → deny"

# --- Assertion 3: bare DIRECTORY reference to a rulebook dir -----------------
expect deny "$PLAIN" "$(jb 'wc -l .claude/skills/ai-dlc')" \
  "directory reference to the skill root → deny"
expect deny "$PLAIN" "$(ji .claude/team-roles)" \
  "ctx_index of the team-roles directory → deny"

# --- Assertion 4: WORKTREE / foreign-root absolute path ----------------------
# The project dir is PLAIN; the path is reached through a sibling worktree.
expect deny "$PLAIN" "$(jf "$WORKTREE/docs/coding-conventions.md")" \
  "rule file via a sibling worktree (absolute) → deny"
expect deny "$PLAIN" "$(jf "$WORKTREE/CLAUDE.md")" \
  "CLAUDE.md via a sibling worktree (absolute) → deny"
expect deny "$PLAIN" "$(jf "$PLAIN/docs/coding-conventions.md")" \
  "rule file via the project root (absolute) → deny"

# --- Assertion 5: the artifacts added since v0.23.0 --------------------------
expect deny "$PLAIN" "$(jf _bmad-output/audit-anchors.md)"                       "audit-anchors.md → deny"
expect deny "$PLAIN" "$(jf _bmad-output/planning-artifacts/stories/s1-x.md)"     "story file → deny"
expect deny "$PLAIN" "$(jf _bmad-output/implementation-artifacts/sprint-status.yaml)" "sprint-status.yaml (impl) → deny"
expect deny "$PLAIN" "$(jf _bmad-output/planning-artifacts/sprint-status.yaml)"  "sprint-status.yaml (planning) → deny"
expect deny "$PLAIN" "$(jf .claude/schemas/sprint-status.json)"                  "core schema → deny"

# --- Assertion 6: the planning corpus stays OFFLOADABLE ----------------------
# Rule 24 exists to keep this out of the lead. Its byte-exactness claims are
# enforced script-side by validate-locked-anchor.sh, so consolidating it cannot
# forge a passing anchor. A false deny here costs hundreds of native Reads.
expect allow "$PLAIN" "$(jf _bmad-output/planning-artifacts/prd.md)"                "prd.md → allow (Rule 24 offload)"
expect allow "$PLAIN" "$(jf _bmad-output/planning-artifacts/carry-over-backlog.md)" "carry-over-backlog.md → allow"
expect allow "$PLAIN" "$(jb 'grep -rn x _bmad-output/planning-artifacts/')"         "planning-artifacts sweep → allow"
expect allow "$PLAIN" "$(jb 'ls _bmad-output/planning-artifacts/stories/')"         "stories directory sweep → allow"

# --- Assertion 7: ARCHIVES are excluded BY DECISION --------------------------
# The retro reads these to summarize them; that is what consolidation is for.
expect allow "$PLAIN" "$(jf _bmad-output/implementation-artifacts/gate-log-archive-s287.md)" "gate-log archive → allow"
expect allow "$PLAIN" "$(jf _bmad-output/pipeline-snapshot-history.md)"                      "snapshot history → allow"
expect allow "$PLAIN" "$(jf docs/escalations/pending-archive.md)"                            "escalations archive → allow"
expect allow "$PLAIN" "$(jf docs/pre-ai-dlc/20260423-184725/CLAUDE.md)"                      "pre-ai-dlc snapshot → allow"

# --- Assertion 8: no OVER-capture of the consumer's own tree ----------------
expect allow "$PLAIN" "$(jf .claude/skills/bmad-agent-dev/SKILL.md)" "another skill's SKILL.md → allow"
expect allow "$PLAIN" "$(jf .claude/skills/ai-dlc-update/reconcile/emit-report.sh)" "a reconcile script → allow"
expect allow "$PLAIN" "$(jb 'cat docs/retro/2026-01-01.md')"         "a retro doc → allow"

# --- Assertion 9: the CONSUMER LAYER extends the set ------------------------
# docs/architecture.md is graph's architecture SoR. Core cannot name it without
# shipping one project's vocabulary to every consumer; the layer file declares it.
expect allow "$PLAIN"   "$(jf docs/architecture.md)" "consumer path with NO layer file → allow (core is project-agnostic)"
expect deny  "$LAYERED" "$(jf docs/architecture.md)" "consumer path declared in extensions/protected-paths.json → deny"
expect deny  "$LAYERED" "$(jf "$LAYERED/docs/architecture-index.md")" "declared consumer path, absolute → deny"
expect allow "$LAYERED" "$(jf docs/architecture-drafts/wip.md)"       "consumer-declared exclusion → allow"
expect deny  "$LAYERED" "$(jf _bmad-output/pipeline-snapshot.md)"     "core set still enforced under a layer file → deny"
expect allow "$LAYERED" "$(jf _bmad-output/planning-artifacts/prd.md)" "layer file does not over-protect → allow"

# --- Assertion 9b: the layer file extends the BATCH arm's extraction too -----
# The batch alternation is derived from the pattern list. If it were still the
# hand-written prefix list, a consumer path outside it would be invisible here
# while the file arm denied it.
expect deny "$LAYERED" "$(jb 'cat docs/architecture.md')" \
  "consumer path seen by the BATCH arm (derived alternation) → deny"

# --- Assertion 9c: the deny's CONTEXT never calls a consumer-protected path unprotected ---
# Core cannot know a consumer's layer. A CONTEXT sentence saying the planning corpus
# (architecture.md among it) is NOT protected contradicted the same deny's own REASON on a
# consumer whose layer protects docs/architecture.md. The arm is PRESENCE-shaped: a hook that
# emits nothing fails the third conjunct. ctxarm -> 0 when all three hold.
ctxarm() {
  local o; o="$(printf '%s' "$(jb 'cat docs/architecture.md')" | drive "$LAYERED" /dev/null)"
  grep -q '"permissionDecision": *"deny"' <<<"$o" || return 1
  ! grep -qF 'NOT protected' <<<"$o" || return 1
  grep -qF 'Use the native Read tool' <<<"$o" || return 1
}
if ctxarm; then ok "layered deny CONTEXT: deny, no 'NOT protected', names the native Read tool"
else bad "layered deny CONTEXT: deny + no 'NOT protected' + 'Use the native Read tool' did not all hold"; fi

# --- Assertion 9d: a batch deny NAMES its offending commands ----------------
# The deny used to name the paths but not which commands carried them, so the
# agent re-sent the whole batch blind. The DECISION is unchanged and still comes
# from every element joined (labels and string elements included); the naming is
# a separate step that only changes REASON. offending <json> -> the
# REASON's "Offending: ..." clause, empty when there is none.
J_HIT2="$(jbm a 'npm test' rd 'cat .claude/skills/ai-dlc/SKILL.md' c 'ls docs')"
J_HIT3="$(jbm a 'npm test' b 'ls docs' rd 'cat .claude/team-roles/lead.md')"
J_NONE="$(jbm a 'npm test' b 'ls docs' c 'cat docs/retro/2026-01-01.md')"
J_LABEL="$(jbm a 'npm test' '.claude/skills/ai-dlc/SKILL.md' 'ls docs' c 'pwd')"
J_STR='{"tool_name":"mcp__plugin_context-mode_context-mode__ctx_batch_execute","tool_input":{"commands":["cat .claude/skills/ai-dlc/SKILL.md"]}}'
reason() { printf '%s' "$1" | drive "$PLAIN" /dev/null | jq -r '.hookSpecificOutput.permissionDecisionReason // empty' 2>/dev/null; }
offending() { reason "$1" | grep -oE 'Offending: [^.]*' ; }
# hit2arm -> 0 when the command-2 deny names command 2 of 3, its label, and nothing else.
hit2arm() {
  local r; r="$(reason "$J_HIT2")"
  [ "$(offending "$J_HIT2")" = 'Offending: command 2 of 3 (label "rd")' ] || return 1
  grep -qF 'The other 2 of 3 carry no protected path' <<<"$r" || return 1
  grep -qF 'Use native Read' <<<"$r" || return 1
  grep -qF '.claude/skills/ai-dlc/SKILL.md' <<<"$r" || return 1
}
# labelarm -> 0 when a path carried ONLY by a label still denies.
labelarm() { grep -q '"permissionDecision": *"deny"' <<<"$(printf '%s' "$J_LABEL" | drive "$PLAIN" /dev/null)"; }

expect deny "$PLAIN" "$J_HIT2" "3-command batch, protected path in command 2 → deny"
if hit2arm; then ok "batch deny REASON names exactly 'command 2 of 3 (label \"rd\")', the 2 clean commands, and native Read"
else bad "batch deny REASON does not name exactly command 2 of 3 — got '$(offending "$J_HIT2")'"; fi
[ "$(offending "$J_HIT3")" = 'Offending: command 3 of 3 (label "rd")' ] \
  && ok "batch deny with the hit in command 3 names 'command 3 of 3'" \
  || bad "batch deny with the hit in command 3 — got '$(offending "$J_HIT3")'"
expect allow "$PLAIN" "$J_NONE" "3-command batch with no protected path → allow"
expect deny "$PLAIN" "$J_LABEL" "protected path carried ONLY by a label → deny (decision reads the whole element)"
if labelarm; then ok "label-only batch: the label arm denies the hook"
else bad "labelarm helper disagrees with expect on the label-only batch"; fi
expect deny "$PLAIN" "$J_STR" "string-element batch naming a protected path → deny"
[ "$(offending "$J_STR")" = 'Offending: command 1 of 1' ] \
  && ok "string-element deny names 'command 1 of 1' with no label" \
  || bad "string-element deny — got '$(offending "$J_STR")'"
grep -qF -- '- Offending commands: command 2 of 3 (label "rd")' "$PLAIN/_bmad-output/context-mode-protection-log.md" \
  && ok "protection log carries the '- Offending commands:' line" \
  || bad "protection log lacks '- Offending commands: command 2 of 3 (label \"rd\")'"

# Allowed-batch cost arm, structural rather than timed: the naming step's output is read only in
# the deny branch, so an ALLOWED batch must not run it. Its observable is its one jq fork. A jq shim
# on PATH counts invocations; an allowed 3-command batch must fork jq exactly as often as an
# allowed ctx_execute_file call (tool_name, session_id, one extraction), and a deny must fork MORE
# (the step ran) so the counter is shown to see the step at all. The counter is a bash function (no
# shim file, so no chmod and no tool outside tools.decl), which the hook resolves ahead of PATH.
# inproc_run removes every function the subject did not define, the counter among them, so this drive
# calls the loaded prot_main in a plain subshell with the options a fresh bash starts with.
# jqcount <json> -> number of jq invocations the hook made for that input.
jqcount() {
  local f="$WORK/jqcount.$$.$RANDOM" n; : > "$f"
  pass_start
  (
    jq() { echo x >> "$JQ_COUNT_FILE"; command jq "$@"; }
    export JQ_COUNT_FILE="$f" CLAUDE_PROJECT_DIR="$PLAIN"
    set +u; set +o pipefail
    printf '%s' "$1" | { fx_inproc "$HOOK"; prot_main; }
  ) >/dev/null 2>&1
  pass_end 0 "$?"
  n="$(grep -c x "$f")" || n=0
  printf '%s' "$n"
}
J_ALLOWF="$(jf _bmad-output/planning-artifacts/prd.md)"
_cn="$(jqcount "$J_NONE")"; _cd="$(jqcount "$J_HIT2")"; _cf="$(jqcount "$J_ALLOWF")"
if [ "${_cn:-0}" -gt 0 ] && [ "${_cd:-0}" -gt "${_cn:-0}" ] && [ "$_cn" = "$_cf" ]; then
  ok "allowed batch does not run the naming step (jq forks: allowed batch $_cn = allowed file call, deny $_cd)"
else
  bad "allowed batch ran the naming step, or the jq counter is blind (allowed batch ${_cn:-?}, deny ${_cd:-?}, file call ${_cf:-?})"
fi
# --- Assertion 9e: the context-mode 2.x tools and the `mcp add` prefix -------
# context-mode 2.x registers ctx_execute (its `file` is read inside the sandbox) and ctx_batch
# (string commands); an `mcp add` install names every tool mcp__context-mode__<tool>. Each deny
# sits beside its allow twin, one property apart: the file, the command, the server prefix.
jx() { jq -nc --arg t "$1" --arg f "$2" '{tool_name:$t, tool_input:{language:"shell", code:"x", file:$f}}'; }
jbs() { jq -nc --arg c "$1" '{tool_name:"mcp__plugin_context-mode_context-mode__ctx_batch", tool_input:{commands:[$c], queries:["q"]}}'; }
expect deny  "$PLAIN" "$(jx mcp__plugin_context-mode_context-mode__ctx_execute .claude/team-roles/remediator.md)" \
  "ctx_execute with file= a role file → deny"
expect allow "$PLAIN" "$(jx mcp__plugin_context-mode_context-mode__ctx_execute _bmad-output/planning-artifacts/prd.md)" \
  "ctx_execute with file= prd.md → allow"
expect deny  "$PLAIN" "$(jbs 'cat .claude/skills/ai-dlc/SKILL.md')" "ctx_batch string command reading SKILL.md → deny"
expect allow "$PLAIN" "$(jbs 'cat docs/retro/x.md')"                "ctx_batch string command reading a retro doc → allow"
expect deny  "$PLAIN" "$(jx mcp__context-mode__ctx_execute .claude/team-roles/remediator.md)" \
  "mcp__context-mode__ctx_execute (mcp add install) with file= a role file → deny"
expect allow "$PLAIN" "$(jx mcp__other__ctx_execute .claude/team-roles/remediator.md)" \
  "mcp__other__ctx_execute (another server) with file= a role file → allow"

# --- Assertion 9f: a ctx_* call RUNNING look.sh is a protected read ----------
# look.sh prints story files and the gate log while naming no protected path. A ctx_execute whose
# code runs it is denied with a native-Bash remedy; its twin one token apart (outlook.sh) is
# allowed; native Bash running look.sh is allowed; the batch arm finds it in a newline-led command.
jxc() { jq -nc --arg t "$1" --arg c "$2" '{tool_name:$t, tool_input:{language:"shell", code:$c}}'; }
OUTL="$(raw "$PLAIN" "$(jxc mcp__plugin_context-mode_context-mode__ctx_execute 'bash scripts/ai-dlc/look.sh story s1-x')")"
if grep -q '"permissionDecision": *"deny"' <<<"$OUTL" && grep -q 'run it via native Bash' <<<"$OUTL"; then
  ok "ctx_execute code running look.sh → deny, remedy names native Bash"
else
  bad "ctx_execute code running look.sh was not denied with the native-Bash remedy: ${OUTL:-<allow>}"
fi
expect allow "$PLAIN" "$(jxc mcp__plugin_context-mode_context-mode__ctx_execute 'bash scripts/ai-dlc/outlook.sh story s1-x')" \
  "ctx_execute code running outlook.sh (look.sh is not its own token) → allow"
expect allow "$PLAIN" "$(jq -nc '{tool_name:"Bash", tool_input:{command:"bash scripts/ai-dlc/look.sh story s1-x"}}')" \
  "native Bash running look.sh → allow"
expect deny  "$PLAIN" "$(jb "$(printf 'cd x\nbash scripts/ai-dlc/look.sh gate s1-x')")" \
  "ctx_batch_execute command running look.sh after a newline → deny"

# --- Assertion 10: a MALFORMED layer file fails CLOSED ----------------------
expect deny "$BROKEN" "$(jf _bmad-output/planning-artifacts/prd.md)" \
  "malformed layer file → deny even an unprotected path (fail closed)"
OUTB="$(raw "$BROKEN" "$(jf _bmad-output/planning-artifacts/prd.md)")"
grep -q 'protected-paths.json' <<<"$OUTB" \
  && ok "fail-closed deny names the file to fix" \
  || bad "fail-closed deny does not name protected-paths.json — a refusal with no route gets the hook turned off"

# --- Assertion 10b: fail-closed does NOT wedge pathless calls ---------------
# An enforcer with no release is a deadlock. A typo in the layer file must not
# stop a test run from being offloaded.
expect allow "$BROKEN" "$(jb 'npm test')" \
  "malformed layer file + no path in the call → allow (fail-closed, not wedged)"

# --- Assertion 10c: a TRUNCATED protected-set library fails CLOSED ----------
# A library cut inside `PROTECTED_PATTERNS=(` sources with an error and defines no matcher; a hook
# that went on would match nothing and allow. Its twin is the same copied hook beside the whole
# library, one property apart, which allows the same unprotected path.
# THE TRUNCATED COPY IS A STARTED PROGRAM (cells.decl e2e-libtrunc): on bash 3.2 a parse error in a file sourced inside
# a subshell ends that subshell (exit 1, no output), where the started hook carries on and denies. Its twin runs in
# process. Each copy sits at the hook's own repo-relative path, which is how the invocation judge knows it for the hook.
_LT="$WORK/libtrunc/core/hooks"; _LW="$WORK/libwhole/core/hooks"; mkdir -p "$_LT" "$_LW"
cp "$HOOK" "$_LT/ai-dlc-protect.sh"; cp "$HOOK" "$_LW/ai-dlc-protect.sh"
cp "${HOOK%/*}/ai-dlc-protected-set.sh" "$_LW/ai-dlc-protected-set.sh"
awk '{ print } /^PROTECTED_PATTERNS=\(/ { getline; print; exit }' "${HOOK%/*}/ai-dlc-protected-set.sh" > "$_LT/ai-dlc-protected-set.sh"
if grep -q '^PROTECTED_PATTERNS=(' "$_LT/ai-dlc-protected-set.sh" && ! grep -q '^is_protected_norm()' "$_LT/ai-dlc-protected-set.sh"; then
  OUTT="$(printf '%s' "$(jf _bmad-output/planning-artifacts/prd.md)" | CLAUDE_PROJECT_DIR="$PLAIN" FXCELL=e2e-libtrunc bash "$_LT/ai-dlc-protect.sh" 2>/dev/null)"
  pass_start
  OUTW="$(printf '%s' "$(jf _bmad-output/planning-artifacts/prd.md)" | ( CLAUDE_PROJECT_DIR="$PLAIN" inproc_run "$_LW/ai-dlc-protect.sh" prot_main ) 2>/dev/null)"
  pass_end 0 "$?"; _LWRC="$(pass_rc)"
  if grep -q '"permissionDecision": *"deny"' <<<"$OUTT" && grep -qF "$_LT/ai-dlc-protected-set.sh" <<<"$OUTT" \
     && [ "$_LWRC" = 0 ] && ! grep -q '"permissionDecision": *"deny"' <<<"$OUTW"; then
    ok "a protected-set library truncated inside PROTECTED_PATTERNS denies an unprotected path naming the library; the whole library beside the same hook allows it"
  else
    bad "truncated library: deny-and-name='$(grep -c '"deny"' <<<"$OUTT")' (want 1), whole-library twin deny='$(grep -c '"deny"' <<<"$OUTW")' (want 0) exit=$_LWRC (want 0)"
  fi
else
  bad "FIXTURE BROKEN — the truncated library seed does not cut inside PROTECTED_PATTERNS=("
fi

# --- the cli cells (cells.decl): the hook run as a PROGRAM once per distinct CLI outcome ---
# The hook exits 0 on every path, so its outcomes are output classes: a deny prints the decision JSON, an allow prints
# nothing. Each class is one tagged start, byte-compared with the in-process pass on the same payload on stdout, stderr
# and exit, and asserted on its own outcome. The provenance wrap on a deny mints a random nonce unless the store holds
# one, so one is seeded and both sides read it.
EQ="$WORK/eq"
mkdir -p "$EQ" && printf '2026-01-01T00:00:00Z 00112233445566ff\n' > "$PLAIN/_bmad-output/.ai-dlc-context-nonce" \
  || { echo "FIXTURE ERROR: cannot seed the provenance nonce store" >&2; exit 2; }
twin() { # twin <cell> <json> -> $EQ/<cell>.{ip,cl}.{out,err,rc}; 0 when the two sides are byte-identical
  local f
  printf '%s' "$2" | drive "$PLAIN" "$EQ/$1.ip.err" > "$EQ/$1.ip.out"; pass_rc > "$EQ/$1.ip.rc"
  printf '%s' "$2" | CLAUDE_PROJECT_DIR="$PLAIN" FXCELL="$1" bash "$HOOK" > "$EQ/$1.cl.out" 2> "$EQ/$1.cl.err"; printf '%s' "$?" > "$EQ/$1.cl.rc"
  for f in out err rc; do cmp -s "$EQ/$1.ip.$f" "$EQ/$1.cl.$f" || return 1; done
}
twin_show() { local s f; for s in ip cl; do for f in rc out err; do printf '%s.%s=[%s] ' "$s" "$f" "$(head -c 300 "$EQ/$1.$s.$f")"; done; done; }
allowed_rows() { local n; n="$(grep -c -- '-- allowed$' "$PLAIN/_bmad-output/context-mode-protection-log.md")" || n=0; printf '%s' "$n"; }
if twin cli-deny "$J_HIT2" && [ "$(cat "$EQ/cli-deny.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-deny.cl.err" ] \
   && grep -q '"permissionDecision": *"deny"' "$EQ/cli-deny.cl.out" && grep -qF 'command 2 of 3' "$EQ/cli-deny.cl.out"; then
  ok "cli-deny: the program denies a batch exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-deny: the program and the in-process call differ, or the outcome is not exit 0 with a deny naming command 2 of 3: $(twin_show cli-deny)"; fi
_ar="$(allowed_rows)"
if twin cli-allow "$J_NONE" && [ "$(cat "$EQ/cli-allow.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-allow.cl.out" ] && [ ! -s "$EQ/cli-allow.cl.err" ] \
   && [ "$(allowed_rows)" -eq $((_ar + 2)) ]; then
  ok "cli-allow: the program allows a batch exactly as the in-process call does (no output, exit 0), and each side logs its allow"
else bad "cli-allow: the program and the in-process call differ, or the outcome is not exit 0 with no output and one logged allow a side (log $_ar -> $(allowed_rows)): $(twin_show cli-allow)"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-allow.cl.out"; then ok "cli cells discriminate: the denied and the allowed batch give different stdout"
else bad "cli cells do not discriminate: cli-deny and cli-allow gave the same stdout"; fi

# --- Assertion 11: the log records both decisions ---------------------------
LOG="$PLAIN/_bmad-output/context-mode-protection-log.md"
grep -q -- '-- PROTECTED' "$LOG" && grep -q -- '-- allowed' "$LOG" \
  && ok "protection log records both PROTECTED and allowed events" \
  || bad "protection log is missing one of the two decision classes — the retro reads this file"

if passes_ok; then ok "every in-process pass ran to its end with the exit status its arm expects"
else bad "an in-process pass did not run as its arm expects ($PASS_WHY) -- its empty output is not an answer"; fi

echo
report_end context-mode-protect
