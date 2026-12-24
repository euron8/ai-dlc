#!/usr/bin/env bash
# answer-handoff-routing — assert that a handoff request arriving as an AskUserQuestion
# ANSWER is routed, and that nothing else is.
#
# THE DEFECT THIS FIXTURE EXISTS FOR. At 01:25 the lead asked an AskUserQuestion about a
# gate-3 disposition. At 01:35 the operator answered "handoff". The lead read the intent
# correctly and then improvised -- one TaskStop, a snapshot edit, a touched pause flag --
# without ever loading steps/handoff.md, and confirmed afterwards: "no full teammate sweep,
# no commit, no push attempt, no bare resume line."
#
# The root cause is structural, not a lapse. `ai-dlc-pause.sh` was the only thing in the
# system that routes a handoff request, and it fires on UserPromptSubmit. An AskUserQuestion
# answer NEVER raises that event -- `ai-dlc-answer-capture.sh`'s own header says so -- and
# that hook recorded the answer without routing it. The continuation log carries no
# USER_PAUSE across the whole episode.
#
# ASSERTION 5 IS THE LOAD-BEARING ONE. Routing on an answer is easy to do too widely, and
# the failure direction there is a pipeline that pauses on every AskUserQuestion the lead
# ever asks. Assertion 5 is the one that would catch it.
set -uo pipefail

# HERMETIC — scrub the operator's tuning before invoking any hook. A fixture that INHERITS
# ambient config tests the config, not the code, and the pre-push gate inherits every
# AI_DLC_* tunable a consumer set in settings.json. Unset ALL of them by pattern so a NEW
# tunable cannot reintroduce it; per-command assignments below still work, and those are the
# deliberate tests.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] \
  && { printf '%s/%s' "$(cd "$(dirname "$c")" && pwd)" "$(basename "$c")"; return; }; done; }

# Both install layouts. `../../hooks/` is the distribution (core/fixtures/<x>/ ->
# core/hooks/); `../../../.claude/hooks/` is the consumer (tests/fixtures/<x>/ ->
# .claude/hooks/). Canonicalised by pick(), so the printed path is one a
# human can compare against the file they changed.
HOOK="$(pick "$HERE/../../hooks/ai-dlc-answer-capture.sh" \
             "$HERE/../../../.claude/hooks/ai-dlc-answer-capture.sh" \
             "$HERE/../../../core/hooks/ai-dlc-answer-capture.sh")"
PAUSE_HOOK="$(pick "$HERE/../../hooks/ai-dlc-pause.sh" \
                   "$HERE/../../../.claude/hooks/ai-dlc-pause.sh" \
                   "$HERE/../../../core/hooks/ai-dlc-pause.sh")"
SCHEMA="$(pick "$HERE/../../schemas/pause-routing.json" \
               "$HERE/../../../.claude/schemas/pause-routing.json" \
               "$HERE/../../../core/schemas/pause-routing.json")"

command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq required" >&2; exit 2; }

ROOT="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$ROOT"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE ERROR: cannot source lib/layout.sh" >&2; exit 2; }

# PRE-WRAP GATE, both hooks. A hook without the wrap would RUN when sourced (reading this shell's stdin and exiting), a
# silent green, so both halves of each are required before any load. Neither half of either predates the wrap: SKIP on a
# consumer, FIXTURE BROKEN in the distribution. Exactly one half of either is a respelled hook this fixture cannot drive.
for _pw_h in "$HOOK:aac_main" "$PAUSE_HOOK:hkpause_main"; do
  _pw_f="${_pw_h%:*}"; _pw_m="${_pw_h##*:}"
  [ -r "$_pw_f" ] || { echo "FIXTURE ERROR: cannot read ${_pw_f:-<unresolved hook>} -- an unreadable hook is not one that predates the wrap" >&2; exit 2; }
  _pw_d=0; _pw_g=0
  grep -qxF "$_pw_m() {" "$_pw_f" && _pw_d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$_pw_f" && _pw_g=1
  case "$_pw_d$_pw_g" in
    11) : ;;
    00) echo "SKIP: answer-handoff-routing: $_pw_f predates the in-process wrap"; fx_skip_exit "$HERE" ;;
    *) echo "  FAIL  $_pw_f carries one half of the in-process wrap ($_pw_m line, column-0 source guard: $_pw_d$_pw_g) -- a respelled hook this fixture cannot drive" >&2; echo "answer-handoff-routing: 1 assertion(s) FAILED" >&2; exit 1 ;;
  esac
done
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: cannot source lib/inproc.sh" >&2; exit 2; }
# The answer hook is the loaded subject; the pause hook is run by path (inproc_run sources it in its own subshell, and
# the pass is logged under the loaded subject).
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }
declare -F aac_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $HOOK defined no aac_main" >&2; exit 2; }

echo "answer-handoff-routing:"

# --- Assertion 0: SANITY — the subject and its declaration both resolve -----------------
# Without these every assertion below passes for the wrong reason: an absent hook produces no
# flag and no stdout, which is exactly what the negative cases assert.
if [ -z "$HOOK" ] || [ -z "$PAUSE_HOOK" ] || [ -z "$SCHEMA" ]; then
  bad "FIXTURE BROKEN — could not resolve hook=${HOOK:-<none>} pause=${PAUSE_HOOK:-<none>} schema=${SCHEMA:-<none>} in either layout"
  echo; echo "answer-handoff-routing: FIXTURE BROKEN" >&2; exit 2
fi
ok "subject and declaration resolve ($HOOK)"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-answer-capture.sh"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-pause.sh"
if [ -f "$(dirname "$HOOK")/ai-dlc-context-provenance.sh" ]; then echo "HERMETIC-CONSUMED core/hooks/ai-dlc-context-provenance.sh"; fi

# ---------------------------------------------------------------------------------------
# Drive the hook exactly as the harness does: the PostToolUse payload on stdin.
# ---------------------------------------------------------------------------------------
# `.tool_response.answers` is the {question: answer} map the harness actually sends -- the
# hook's own header records that it is identical to the `toolUseResult.answers` the
# transcript stores later, and that reading it from the transcript instead is dead because
# the transcript does not yet carry it when PostToolUse fires.
#
# A FRESH PROJECT DIR PER CASE. The subject writes a pause flag and appends to a log; a
# shared dir lets one case's flag satisfy the next case's assertion and the arm never fires.
#
# THE DIR IS CREATED BY newcase(), NOT BY fire(), and that split is a bug fix rather than a
# style. Every call site captures fire()'s stdout, so fire() runs inside `$( )` -- a
# subshell -- and an assignment made there is discarded at the closing paren. With the
# mktemp inside fire(), $CASE_DIR still held the PREVIOUS case's directory when the
# assertions read it, so five arms inspected a project the run under test had never touched
# and reported the subject doing nothing. Measured here before it was split.
CASE_DIR=""
newcase() { # newcase <with-snapshot: yes|no>
  CASE_DIR="$(mktemp -d)"; mkdir -p "$CASE_DIR/_bmad-output"
  [ "$1" = yes ] && cp "$ROOT/snapshot.md" "$CASE_DIR/_bmad-output/pipeline-snapshot.md"
  return 0
}
fire() { # fire <question> <answer> [hook] -> the hook's stdout on stdout
  local q="$1" a="$2" hk="${3:-$HOOK}"
  jq -nc --arg q "$q" --arg a "$a" \
    '{tool_name:"AskUserQuestion",session_id:"fx",tool_use_id:"tu-fx",
      tool_response:{answers:{($q):$a}}}' \
    | CLAUDE_PROJECT_DIR="$CASE_DIR" AI_DLC_PAUSE_ROUTING_SCHEMA="$SCHEMA" \
      inproc_run "$hk" aac_main 2>/dev/null
}
flag()      { [ -f "$CASE_DIR/_bmad-output/pipeline-paused.flag" ] && echo yes || echo no; }
pauses()    { grep -c '^## .*-- USER_PAUSE' "$CASE_DIR/_bmad-output/pipeline-continuation-log.md" 2>/dev/null || echo 0; }
captured()  { grep -c '^## .*-- AskUserQuestion' "$CASE_DIR/_bmad-output/operator-answers-history.md" 2>/dev/null || echo 0; }

Q_REAL="How should I dispose of gate-3 Check 16?"

# --- Assertion 1: a handoff answer creates the pause flag ------------------------------
newcase yes; OUT="$(fire "$Q_REAL" "handoff")"
[ "$(flag)" = yes ] && ok "answer 'handoff' -> pause flag created" \
  || bad "an answer of 'handoff' left NO pause flag — the pipeline runs on through the operator's request, which is the s305 defect verbatim"

# --- Assertion 2: it is RECORDED, and the record names the channel ---------------------
# The continuation log is what retro.md reads to say whether the operator intervened. An
# episode with no USER_PAUSE row reads as a sprint the operator never touched.
[ "$(pauses)" = "1" ] && ok "USER_PAUSE logged (exactly one row)" \
  || bad "USER_PAUSE rows = $(pauses), expected 1 — a pause nothing recorded is one the retro cannot see"
if grep -q '^- Channel: AskUserQuestion answer' "$CASE_DIR/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then
  ok "the USER_PAUSE record names its channel"
else
  bad "the USER_PAUSE row does not name its channel — USER_PAUSE now has two producers and the entry is the only thing that can say which one wrote it"
fi

# --- Assertion 3: the routing block reaches the lead -----------------------------------
if printf '%s' "$OUT" | jq -e '.hookSpecificOutput.hookEventName=="PostToolUse"' >/dev/null 2>&1; then
  ok "additionalContext emitted as a PostToolUse hookSpecificOutput"
else
  bad "no valid PostToolUse routing block on stdout — the flag exists but nothing tells the lead why, which is the state the lead improvised its way out of"
fi

# --- Assertion 4: SINGLE-SOURCED — the branch text is the SAME text pause.sh emits -----
# This is the assertion that makes the declaration load-bearing rather than decorative. Two
# hooks now hand the lead a three-way branch; if each carried its own copy they would drift,
# and the lead would get different instructions depending on which channel the operator used.
BRANCH="$(jq -rj '.pause_branch_text // ""' "$SCHEMA")"
A_CTX="$(printf '%s' "$OUT" | jq -r '.hookSpecificOutput.additionalContext // ""')"
PPROJ="$(mktemp -d)"; mkdir -p "$PPROJ/_bmad-output"
cp "$ROOT/snapshot.md" "$PPROJ/_bmad-output/pipeline-snapshot.md"
P_CTX="$(printf '{"session_id":"fx","prompt":"hand off the sprint please"}' \
         | CLAUDE_PROJECT_DIR="$PPROJ" AI_DLC_PAUSE_ROUTING_SCHEMA="$SCHEMA" \
           inproc_run "$PAUSE_HOOK" hkpause_main 2>/dev/null | jq -r '.hookSpecificOutput.additionalContext // ""')"
rm -rf "$PPROJ"
if [ ${#BRANCH} -lt 100 ]; then
  bad "FIXTURE BROKEN — pause_branch_text is ${#BRANCH} bytes; a near-empty needle is contained by everything and this arm would pass against two hooks that share nothing"
elif [ -z "$A_CTX" ] || [ -z "$P_CTX" ]; then
  bad "FIXTURE BROKEN — one side emitted no context (answer=${#A_CTX}B prompt=${#P_CTX}B); two empty strings would compare equal"
else
  case "$A_CTX" in *"$BRANCH") a_has=1 ;; *) a_has=0 ;; esac
  case "$P_CTX" in *"$BRANCH") p_has=1 ;; *) p_has=0 ;; esac
  if [ "$a_has" = 1 ] && [ "$p_has" = 1 ]; then
    ok "both channels close with the SAME ${#BRANCH}-byte branch text from the declaration"
  else
    bad "the two channels do not share the declared branch text (answer=$a_has prompt=$p_has) — one of them is emitting a copy, and copies drift"
  fi
  # The preambles must DIFFER, or the split is doing nothing and a single string would have
  # been the simpler design. This is the arm that keeps the schema honest in the other
  # direction: three fields where one would do is its own defect.
  [ "$A_CTX" != "$P_CTX" ] && ok "the two channels' preambles differ, so the split earns its keep" \
    || bad "the two channels emit byte-identical context — the per-channel preamble is vacuous and the lead cannot tell which event paused it"
fi

# --- Assertion 5: A NON-HANDOFF ANSWER ROUTES NOTHING ----------------------------------
# THE LOAD-BEARING ONE. Everything above widens the hook; this is what stops the widening
# from pausing the pipeline on every question the lead asks.
newcase yes; OUT="$(fire "Which remediation do you want?" "option B — fix the validator first")"
if [ "$(flag)" = no ] && [ "$(pauses)" = "0" ] && [ -z "$OUT" ]; then
  ok "an ordinary answer routes nothing: no flag, no USER_PAUSE, no stdout"
else
  bad "AN ORDINARY ANSWER PAUSED THE PIPELINE (flag=$(flag) pauses=$(pauses) stdout=${#OUT}B) — the predicate is scoped too widely and every AskUserQuestion now stops the sprint"
fi

# --- Assertion 6: an answer ABOUT the mechanism is not a request ------------------------
# The exclusion half of the vocabulary. Without it the injected pipeline-control text, which
# itself contains the word 'handoff', makes the hook fire on its own output.
newcase yes; OUT="$(fire "What does the guard check?" "the handoff guard checks the resume prompt")"
[ "$(flag)" = no ] && ok "an answer DISCUSSING the handoff guard routes nothing" \
  || bad "fired on an answer about the mechanism rather than a request for one — a bare-substring match, and it will fire on the hook's own injected context"

# --- Assertion 6b: the terse request as the FINAL SENTENCE of a longer answer ------------
# The reference consumer's own row from PC-S308-HANDOFF-INTENT-PATTERN-MISSES-TRAILING-TERSE-
# PHRASING, verbatim. This hook reads the declaration through the same jq line as the Stop
# guard, so the answer channel must route what the guard was taught -- and must NOT route a
# denial that merely ends in the word, which is the shape a trailing-word match would admit.
newcase yes; OUT="$(fire "$Q_REAL" "I'm solving this issue. handoff.")"
[ "$(flag)" = yes ] && ok "a terse 'handoff.' as the final sentence after unrelated context -> pause flag created" \
  || bad "the trailing terse request routed NOTHING (flag=$(flag)) — the answer channel misses the phrasing the Stop guard reads, and the two readers of one declaration disagree"
newcase yes; OUT="$(fire "$Q_REAL" "I did not request handoff")"
[ "$(flag)" = no ] && ok "near-miss: a denial that merely ENDS in the word routes nothing" \
  || bad "a denial ending in the word PAUSED the pipeline (flag=$(flag)) — the final-sentence alternative has widened into a trailing-word match"
# And the PUNCTUATED denial, the consumer's own row: a trailing-word regression that REQUIRES a
# terminal period passes the unpunctuated near-miss above and is caught only here.
newcase yes; OUT="$(fire "$Q_REAL" "continue. Note for retro that you weren't supposed to be able to pause the pipeline to ask me if I wanted to handoff.")"
[ "$(flag)" = no ] && ok "near-miss: a punctuated denial, the word after a verb and before a period, routes nothing" \
  || bad "an operator saying a handoff was NOT wanted PAUSED the pipeline (flag=$(flag)) — the alternative has widened to a trailing word plus period"

# --- Assertion 6c: a multi-line answer is ONE field, not a set of lines -----------------
# The declared patterns anchor on `^` and `$`, and grep anchors per line, so an answer whose
# MIDDLE line ends in the terse form -- the operator pasting the incident row into a longer
# reply -- matched on that line alone and paused the pipeline. The hook matches a collapsed
# copy now (the record keeps the newlines). The sibling is the same shape with the request on
# the LAST line, which routes whether or not it is collapsed.
A_PASTED="$(printf 'Look at this row:\nI am solving this issue. handoff.\nIs the fix right?')"
A_LASTLINE="$(printf 'Everything is committed.\nI am solving this issue. handoff.')"
newcase yes; OUT="$(fire "$Q_REAL" "$A_PASTED")"
[ "$(flag)" = no ] && ok "a three-line answer whose MIDDLE line ends in the terse form routes nothing (one field, not a set of lines)" \
  || bad "a pasted row on a middle line PAUSED the pipeline (flag=$(flag)) — the answer is matched per line, so quoting a request on its own line routes"
newcase yes; OUT="$(fire "$Q_REAL" "$A_LASTLINE")"
[ "$(flag)" = yes ] && ok "control: the same shape with the terse form on the LAST line -> pause flag created (collapsing did not disarm the alternative)" \
  || bad "a two-line answer ending in the terse request routed NOTHING (flag=$(flag)) — the collapse broke the final-sentence alternative, or the arm is dead and 6c is unreadable"

# --- Assertion 7: intent is read from the ANSWER, never the QUESTION --------------------
# The question is text the LEAD authored. A hook that matched on it would route on the
# lead's own words, which is the self-referential provenance hole this hook's header already
# refuses to reopen for the SHA.
newcase yes; OUT="$(fire "Should I hand off the sprint or keep going?" "keep going")"
[ "$(flag)" = no ] && ok "handoff phrasing in the LEAD's question does not route; only the answer does" \
  || bad "routed on the lead's own question text — the lead can now pause the pipeline by phrasing a question, with no operator involved"

# --- Assertion 8: no snapshot means no pipeline — but the CAPTURE still happens ---------
# The gate is the same one ai-dlc-pause.sh uses. The capture is deliberately NOT behind it:
# the first /ai-dlc of a project has no snapshot by definition, and that is the one request
# no later artifact can reconstruct.
newcase no; OUT="$(fire "$Q_REAL" "handoff")"
if [ "$(flag)" = no ] && [ "$(captured)" = "1" ]; then
  ok "no snapshot: no flag dropped into a non-AI/DLC session, and the answer is still captured"
else
  bad "the no-pipeline gate misbehaved (flag=$(flag) captured=$(captured)) — either a flag was littered into a session with no pipeline, or the capture was lost to the routing gate"
fi

# --- Assertion 9: the capture is ADDITIVE, not replaced by the routing ------------------
# The routing arm was bolted onto a hook whose whole job was provenance. If it ever short-
# circuits the record, the operator's own words stop reaching disk and the field that cites
# them becomes a lead's account again.
# The hook runs with a stand-in `cat` that keeps a copy of what each call was given: the whole entry, and the
# whole row of the flow log, each went through ONE call. One written piece by piece interleaves with another hook's.
CATS="$ROOT/cats"; mkdir -p "$CATS/bin"
printf '#!/usr/bin/env bash\nf="$(mktemp "%s/c.XXXXXX")"; "%s" "$@" > "$f"; "%s" "$f"\n' "$CATS" "$(command -v cat)" "$(command -v cat)" > "$CATS/bin/cat"; chmod +x "$CATS/bin/cat"
whole() { # <file> <offset> -> how many calls were given exactly the bytes the hook added to the file past the offset
  local w n=0 c; w="$(tail -c "+$(($2 + 1))" "$1" | sed -n '/^## [0-9]/,$p'; echo .)"
  [ "${#w}" -gt 100 ] || { echo "nothing added"; return; }
  for c in "$CATS"/c.*; do [ "$(cat "$c" 2>/dev/null; echo .)" = "$w" ] && n=$((n + 1)); done; echo "$n"
}
newcase yes; OUT="$(PATH="$CATS/bin:$PATH"; fire "$Q_REAL" "handoff")"
[ "$(captured)" = "1" ] && ok "a ROUTED answer is still written to operator-answers-history.md" \
  || bad "the routed answer was not captured (rows=$(captured)) — routing has displaced provenance, which is the thing this hook was built for"
ONE_GOT="$(whole "$CASE_DIR/_bmad-output/operator-answers-history.md" 0)|$(whole "$CASE_DIR/_bmad-output/pipeline-continuation-log.md" 0)"
if [ "$ONE_GOT" = "1|1" ]; then ok "the answer entry and the USER_PAUSE row are each appended whole by one command, so a second hook cannot write inside them"
else bad "THE ANSWER ENTRY OR THE USER_PAUSE ROW IS NOT APPENDED BY ONE COMMAND: calls given the whole entry|row [$ONE_GOT], expected [1|1] -- two hooks at once interleave their lines"; fi

# --- the cli cells (cells.decl): the answer hook started as a PROGRAM once per distinct outcome -----------------
# A routed answer prints a PostToolUse hookSpecificOutput and raises the pause flag; an ordinary answer prints nothing
# and routes nothing. Each is started as FXCELL=<id> bash "$HOOK" on a copy of a seeded project and compared with the
# in-process call on another copy: stdout, stderr, exit and the project tree (timestamps and the copy's path
# normalised). Each cell asserts its own outcome, so two runs that both did nothing cannot read as equal.
EQ="$ROOT/eq"; rm -rf "$EQ"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir $EQ" >&2; exit 2; }
proj_sig() { # <dir> -> the tree's file list and contents, timestamps and the dir path normalised
  ( cd "$1" && find . -type f | sort | while read -r f; do printf '== %s\n' "$f"; cat "$f"; done ) \
    | sed -E -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+Z?/TS/g' -e 's/^TS [0-9a-f]{16}$/TS NONCE/' -e 's/[0-9]{10}/EPOCH/g' -e "s|$1|DIR|g"
}
cli_cell() { # <id> <answer> <outcome test on $EQ/<id>/cl.out and $cl> <outcome words>
  local id="$1" ans="$2" ip="$EQ/$1/ip" cl="$EQ/$1/cl" pl
  pl="$(jq -nc --arg q "$Q_REAL" --arg a "$ans" '{tool_name:"AskUserQuestion",session_id:"fx",tool_use_id:"tu-fx",tool_response:{answers:{($q):$a}}}')"
  mkdir -p "$ip/_bmad-output" "$cl/_bmad-output" && cp "$ROOT/snapshot.md" "$ip/_bmad-output/pipeline-snapshot.md" && cp "$ROOT/snapshot.md" "$cl/_bmad-output/pipeline-snapshot.md" \
    || { bad "$id: could not seed the project"; return; }
  printf '%s' "$pl" | CLAUDE_PROJECT_DIR="$ip" AI_DLC_PAUSE_ROUTING_SCHEMA="$SCHEMA" inproc_run "$HOOK" aac_main > "$EQ/$id/ip.out" 2> "$EQ/$id/ip.err"; echo "$?" > "$EQ/$id/ip.rc"
  printf '%s' "$pl" | CLAUDE_PROJECT_DIR="$cl" AI_DLC_PAUSE_ROUTING_SCHEMA="$SCHEMA" FXCELL="$id" bash "$HOOK" > "$EQ/$id/cl.out" 2> "$EQ/$id/cl.err"; echo "$?" > "$EQ/$id/cl.rc"
  # the provenance block carries a fresh nonce per start; the rest of stdout must be byte-equal
  for _s in ip cl; do sed -E 's/nonce=[0-9a-f]+/nonce=N/g' "$EQ/$id/$_s.out" > "$EQ/$id/$_s.out.n" && mv "$EQ/$id/$_s.out.n" "$EQ/$id/$_s.out"; done
  proj_sig "$ip" > "$EQ/$id/ip.sig"; proj_sig "$cl" > "$EQ/$id/cl.sig"
  if cmp -s "$EQ/$id/ip.out" "$EQ/$id/cl.out" && cmp -s "$EQ/$id/ip.err" "$EQ/$id/cl.err" && cmp -s "$EQ/$id/ip.rc" "$EQ/$id/cl.rc" \
     && cmp -s "$EQ/$id/ip.sig" "$EQ/$id/cl.sig" && [ "$(cat "$EQ/$id/cl.rc")" = 0 ] && [ -s "$EQ/$id/cl.sig" ] && eval "$3"; then
    ok "$id: the program $4 exactly as the in-process call does (stdout, stderr, exit 0 and the project tree)"
  else
    bad "$id: the program and the in-process call differ, or the outcome is not: $4"
  fi
}
cli_cell cli-route "handoff" \
  'jq -e ".hookSpecificOutput.hookEventName==\"PostToolUse\"" "$EQ/$id/cl.out" >/dev/null 2>&1 && [ -f "$cl/_bmad-output/pipeline-paused.flag" ]' "routes a handoff answer: PostToolUse output and the pause flag"
cli_cell cli-silent "option B — fix the validator first" \
  '[ ! -s "$EQ/$id/cl.out" ] && [ ! -f "$cl/_bmad-output/pipeline-paused.flag" ] && [ -f "$cl/_bmad-output/operator-answers-history.md" ]' "routes an ordinary answer nowhere: no stdout, no flag, the answer still recorded"

echo ""
report_end answer-handoff-routing
