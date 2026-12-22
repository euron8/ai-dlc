#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/preamble.sh"
# look-sh -- core/scripts/look.sh answers the lead's look-ups (story, round, script, gate, task, rule) as keyed rows,
# prints `ABSENT <what>` for a missing input, caps its output and closes with `look: <n> rows, <u> unresolved`. The
# `cites` cells are in core/fixtures/resolve-cited-paths, beside show-cites.sh's own.
#
# Usage: run.sh        Exit: 0 = every assertion holds, 1 = a regression, 2 = fixture broken.
#
# ONE WORLD, built once: a consumer-layout repository (.claude/skills/ai-dlc/steps/) with a sprint-7 implementation
# view of two stories, the second the one asked for (not first); a spawn ledger, escalation and gate-log headings
# naming it beside a near-miss id (11-2); two passes of a round, the newer one asked for by default; two gate plans
# for one story, the newer one by mtime; a checkpoint ledger with one FAIL row, and its worklist at the path
# gate_run.py's own worklist_path returns (its WORKLIST_PATH span, executed); a task output directory. Each
# subcommand is called once per distinct state, in process (lk_main in a subshell), always with --root, and one
# call is repeated from a different working directory and compared byte for byte.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
SUBJ=""
for c in "$HERE/../../scripts/look.sh" "$HERE/../../../scripts/ai-dlc/look.sh"; do
  [ -f "$c" ] && { SUBJ="$c"; break; }
done
[ -n "$SUBJ" ] || { echo "FIXTURE ERROR: cannot locate look.sh in either layout" >&2; exit 2; }
SUBJ="$(cd "$(dirname "$SUBJ")" && pwd)/$(basename "$SUBJ")"
echo "HERMETIC-CONSUMED $SUBJ"
SIB="$(dirname "$SUBJ")"
command -v git >/dev/null 2>&1 || { echo "FIXTURE BROKEN: git not on PATH" >&2; exit 2; }
PSET=""
for c in "$HERE/../../hooks/ai-dlc-protected-set.sh" "$HERE/../../../.claude/hooks/ai-dlc-protected-set.sh"; do
  [ -f "$c" ] && { PSET="$c"; break; }
done
[ -n "$PSET" ] || { echo "FIXTURE BROKEN: cannot locate ai-dlc-protected-set.sh in either layout" >&2; exit 2; }
[ -f "$SIB/gate_run.py" ] || { echo "FIXTURE BROKEN: no gate_run.py beside $SUBJ" >&2; exit 2; }

WORK="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/report.sh"
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/world.sh"
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"

grep -qxF 'lk_main() {' "$SUBJ"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJ"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SUBJ" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$SUBJ lacks the in-process wrap (lk_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end look-sh
fi
fx_inproc "$SUBJ"
. "$SUBJ" || { echo "FIXTURE BROKEN: sourcing $SUBJ failed" >&2; exit 2; }
declare -F lk_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $SUBJ defined no lk_main" >&2; exit 2; }
lk_ip() { fx_inproc "$SUBJ"; ( lk_main "$@" ); }

# --- the world ------------------------------------------------------------------------------------------------------
R="$WORK/repo"
world_repo "$R" || { echo "FIXTURE BROKEN: world_repo failed" >&2; exit 2; }
IA="$R/_bmad-output/implementation-artifacts"; PA="$R/_bmad-output/planning-artifacts"; SK="$R/.claude/skills/ai-dlc"
mkdir -p "$SK/steps" "$SK/rule-bodies" "$R/.claude/hooks" "$IA/s7/gate-transition" "$PA/s7/stories" \
  "$PA/s7/shards/demo-p1" "$PA/s7/shards/demo-p2" "$PA/s7/shards/demo-repair-p2" "$R/docs/reviews/s7" \
  "$R/docs/escalations" "$R/_bmad-output/.gate-checkpoint" "$WORK/tasks" "$WORK/elsewhere" \
  || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
cp "$PSET" "$R/.claude/hooks/ai-dlc-protected-set.sh" || { echo "FIXTURE BROKEN: cp failed" >&2; exit 2; }
cat > "$IA/sprint-status.yaml" <<'Y'
sprint: 7
name: "demo"
status: active
stories:
  story-7-1:
    status: review
    file: _bmad-output/planning-artifacts/s7/stories/story-1-1-alpha.md
  story-7-2:
    status: ready-for-dev
    file: _bmad-output/planning-artifacts/s7/stories/story-1-2-beta.md
Y
printf -- '---\nstatus: review\n---\n# Story 1.1\n' > "$PA/s7/stories/story-1-1-alpha.md"
printf -- '---\nstatus: ready-for-dev\n---\n# Story 1.2\n' > "$PA/s7/stories/story-1-2-beta.md"
printf '# Review\nverdict: CHANGES-REQUESTED\nreviewed-sha: abc123\n' > "$R/docs/reviews/s7/1-2-code-review.md"
cat > "$R/_bmad-output/spawn-ledger.jsonl" <<'J'
{"v":1,"ts":"2026-01-01T00:00:00Z","sprint":7,"name":"dev-11-2","role":"dev","shard":null}
{"v":1,"ts":"2026-01-01T00:01:00Z","sprint":7,"name":"dev-1-2","role":"dev","shard":null}
{"v":1,"ts":"2026-01-01T00:02:00Z","sprint":6,"name":"dev-1-2","role":"dev","shard":null}
J
printf '# Pending\n\n## ESC-S7-11-2-NEAR-MISS - 2026-01-01\n\n## ESC-S7-1-2-THE-ONE - 2026-01-01\nbody\n' > "$R/docs/escalations/pending.md"
printf '# Gate Log\n\n## [S7-1-2-GATE-ONE] [lead] - DECIDED - 2026-01-01T00:00Z\n' > "$IA/gate-log.md"
# Round: pass 1 and pass 2; pass 2 has a seat ending in its marker, one without, and a join plan naming a joined
# record that was never written.
printf 'x\n' > "$PA/s7/shards/demo-p1/01.md"
printf 'finding\n\nseat-complete: convergence adversary 01/02 demo.md sha=aa findings=1\n\n' > "$PA/s7/shards/demo-p2/01.md"
printf 'finding, unfinished\n' > "$PA/s7/shards/demo-p2/02.md"
# Sixty more unfinished seats: the round's rows pass the cap, as a real 18-seat pass with its repair dirs does.
i=3; while [ "$i" -le 62 ]; do printf 'unfinished\n' > "$PA/s7/shards/demo-p2/s$i.md"; i=$((i + 1)); done
printf 'part\n' > "$PA/s7/shards/demo-repair-p2/1.md"
printf 'JOINED: _bmad-output/planning-artifacts/s7/demo-repair-p2.md (1 parts, 1 writers)\nnested: noise\nLANE-COUNT: 1\nFANIN: CROSS: cross.md#F-1\n' \
  > "$PA/s7/shards/demo-repair-p2/.join-plan"
printf '# findings-partition v1\nserial\tcross.md#F-1\ta.md\nlane\t1.md#F-2\tb.md\nserial\tcross.md#F-3\ta.md\n' > "$PA/s7/shards/demo-repair-p2/.findings-partition"
# Gate: two plans for story 1-2, the p2 one newer by mtime; a checkpoint ledger and its worklist; a task output.
printf 'story: 1-2\ngate: 1\npass: 1\nsha: 1111\ngate-log: WARN old\n' > "$IA/s7/gate-transition/1-2-g1-p1.plan"
printf 'story: 1-2\ngate: 1\npass: 2\nsha: 2222\nroute: narrowed\ngate-log: WARN a\ngate-log: SKIP b\n' > "$IA/s7/gate-transition/1-2-g1-p2.plan"
touch -t 202601010000 "$IA/s7/gate-transition/1-2-g1-p1.plan"; touch -t 202601020000 "$IA/s7/gate-transition/1-2-g1-p2.plan"
printf '2a\tPASS\t2026-01-01T00:00:00Z\t_bmad-output/gate-run/n/2a.out:1\n17\tFAIL\t2026-01-01T00:00:00Z\treason=broken\n' \
  > "$R/_bmad-output/.gate-checkpoint/retro-20260101T000000Z.tsv"
# The worklist goes where the WRITER puts it: gate_run.py's WORKLIST_PATH span is executed and its function called.
WL="$(python3 -c '
import os, sys
src = open(sys.argv[1], encoding="utf-8").read()
span = src.split("\n# WORKLIST_PATH_BEGIN\n")[1].split("\n# WORKLIST_PATH_END\n")[0]
ns = {"os": os}
exec(span, ns)
print(ns["worklist_path"](sys.argv[2], sys.argv[3]))
' "$SIB/gate_run.py" "$R/_bmad-output" retro-20260101T000000Z)" || WL=""
case "$WL" in "$R/_bmad-output/"?*) : ;; *) echo "FIXTURE BROKEN: gate_run.py's worklist_path gave no path under the state directory: [$WL]" >&2; exit 2 ;; esac
mkdir -p "$(dirname "$WL")" && printf 'check 9 judgment row\n' > "$WL" || { echo "FIXTURE BROKEN: cannot plant $WL" >&2; exit 2; }
printf 'started\nGATE-RESULT 2a PASS examined=1 evidence=- ok\nGATE-RESULT 17 FAIL examined=1 evidence=- broken\nGATE-RUN retro arms FAIL nonce=- pass=1 fail=1 skip=0 pending=0\n' > "$WORK/tasks/t1.output"
printf 'plain output, no gate\n' > "$WORK/tasks/t0.output"
touch -t 202601010000 "$WORK/tasks/t0.output"; touch -t 202601020000 "$WORK/tasks/t1.output"
# Rule: a gate file whose check 1 holds a sub-heading (the section runs to check 2, not to the sub-heading), a
# step file with a fenced line that looks like a heading, and a phrase in its second section.
cat > "$SK/steps/gate-validation.md" <<'G'
# Gate

Preamble prose.

```
<!-- GATE_MANIFEST v1 -->
| Gate type | Required checks |
|---|---|
| universal | 1 |
| planning  | 2 |
<!-- GATE_MANIFEST_END -->
```

### 1. First.
<!-- CHECK_LOADED: 1 -->

body one

#### 1a. A sub-heading.

sub body

### 2. Second.
<!-- CHECK_LOADED: 2 -->

body two
G
cat > "$SK/steps/demo-step.md" <<'S'
# Demo step

## Alpha

alpha text
```
## not a heading
```

## Beta

the Needle Phrase lives here
S
world_commit "$R" world >/dev/null || { echo "FIXTURE BROKEN: world_commit failed" >&2; exit 2; }
printf -- '---\nstatus: in-progress\n---\n# Story 1.2\n' > "$PA/s7/stories/story-1-2-beta.md"   # dirty after the commit

# lk <label> <args...>: one in-process call; the output lands in $WORK/<label>.out, the rc in RC.
lk() { local l="$1"; shift; ( cd "$R" && lk_ip --root "$R" --sprint 7 "$@" ) > "$WORK/$l.out" 2> "$WORK/$l.err"; RC=$?; OUT="$(cat "$WORK/$l.out")"; }
has() { grep -qxF -- "$1" <<<"$OUT"; }
hasre() { grep -qE -- "$1" <<<"$OUT"; }
closing() { [ "$(tail -1 <<<"$OUT")" = "$1" ]; }

# --- help -----------------------------------------------------------------------------------------------------------
lk help --help
if [ "$RC" -eq 0 ] && hasre '^Usage: look.sh ' && hasre 'native Bash only' && ! hasre '^lk_main'; then ok "--help prints the header contract and stops before lk_main"
else bad "--help: rc=$RC out=[$OUT]"; fi

# --- story ----------------------------------------------------------------------------------------------------------
SHA="$(world_git -C "$R" rev-parse HEAD)"
lk story story 1-2
if [ "$RC" -eq 0 ] && has "at $SHA" \
   && has "row story-7-2 status=ready-for-dev file=_bmad-output/planning-artifacts/s7/stories/story-1-2-beta.md resolved=_bmad-output/planning-artifacts/s7/stories/story-1-2-beta.md" \
   && hasre "^story-status@${SHA:0:12} story=ready-for-dev " && hasre "^story-status@${SHA:0:12} row=ready-for-dev " \
   && hasre '^DIRTY _bmad-output/planning-artifacts/s7/stories/story-1-2-beta.md ' \
   && has "_bmad-output/planning-artifacts/s7/stories/story-1-2-beta.md:2:status: in-progress" \
   && has "docs/reviews/s7/1-2-code-review.md:2:verdict: CHANGES-REQUESTED" \
   && has "_bmad-output/spawn-ledger.jsonl:2 ts=2026-01-01T00:01:00Z name=dev-1-2 role=dev shard=-" \
   && ! hasre 'name=dev-11-2' && ! hasre 'jsonl:3 ' \
   && has "docs/escalations/pending.md:5:## ESC-S7-1-2-THE-ONE - 2026-01-01" && ! hasre 'NEAR-MISS' \
   && has "_bmad-output/implementation-artifacts/gate-log.md:3:## [S7-1-2-GATE-ONE] [lead] - DECIDED - 2026-01-01T00:00Z" \
   && has "ABSENT _bmad-output/.beat-inflight (no beat in flight)" && closing "look: 12 rows, 1 unresolved"; then
  ok "story 1-2: the HEAD row and story-status through sprint-status.sh, DIRTY, the working-tree status line, review, ledger, escalation and gate-log rows naming 1-2 and not 11-2, ABSENT for the missing beat marker"
else bad "story 1-2: rc=$RC out=[$OUT] err=[$(cat "$WORK/story.err")]"; fi
lk story9 story 9-9
if [ "$RC" -eq 0 ] && has "ABSENT implementation-view entry for story 9-9 at HEAD" && has "ABSENT review file docs/reviews/s7/9-9-*.md" \
   && has "ABSENT spawn-ledger row naming story" && hasre '^look: [0-9]+ rows, [1-9][0-9]* unresolved$'; then
  ok "story 9-9: an id with no entry prints ABSENT rows, never silence"
else bad "story 9-9: rc=$RC out=[$OUT]"; fi

# --- round ----------------------------------------------------------------------------------------------------------
lk round round demo
if [ "$RC" -eq 0 ] && has "round demo pass=2 sprint=7" && ! hasre 'demo-p1' \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-p2/ seats=62 marked=1" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-p2/ STATUS -- 0 delivered, 62 not. Nothing slept, nothing was written, no beat was charged." \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/ seats=1 marked=0" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.join-plan:3:LANE-COUNT: 1" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.join-plan:4:FANIN: CROSS: cross.md#F-1" \
   && has "ABSENT joined record _bmad-output/planning-artifacts/s7/demo-repair-p2.md" \
   && hasre '^_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.findings-partition: .*serial=2' \
   && has "ABSENT _bmad-output/planning-artifacts/s7/shards/demo-p2/.join-plan (not joined)" \
   && hasre '^WAITING +[^ ]*demo-p2/01.md -- no join armed' && hasre '^TRUNCATED [0-9]+ more rows' \
   && hasre '^look: [0-9]+ rows, 2 unresolved$'; then
  ok "round demo: past the cap, every dir's summary (seats, marked, STATUS, join-plan keys, partition lanes, ABSENT joined record) precedes the truncated seat rows; the newest pass (2, not 1); the WAITING reason passed through"
else bad "round demo: rc=$RC out=[$OUT] err=[$(cat "$WORK/round.err")]"; fi
lk roundx round nostep
if [ "$RC" -eq 0 ] && has "ABSENT shard dir _bmad-output/planning-artifacts/s7/shards/nostep-p<N> or nostep-*-p<N>" && closing "look: 1 rows, 1 unresolved"; then
  ok "round nostep: no shard dir prints ABSENT"
else bad "round nostep: rc=$RC out=[$OUT]"; fi

# --- script ---------------------------------------------------------------------------------------------------------
SREL="$SIB/show-cites.sh"
lk script script show-cites sc_file NO_SUCH_TOKEN_QZ
if [ "$RC" -eq 0 ] && hasre "show-cites.sh:[0-9]+ \[sc_file\] sc_file\(\) \{$" && hasre "show-cites.sh:[0-9]+ \[sc_main\] .*if ! sc_file" \
   && hasre "^ABSENT NO_SUCH_TOKEN_QZ in .*show-cites.sh$" && closing "look: $(grep -c . "$WORK/script.out" | awk '{ print $1 - 1 }') rows, 1 unresolved"; then
  ok "script show-cites: each matching line with its number and enclosing function, ABSENT for a token it lacks"
else bad "script: rc=$RC out=[$OUT]"; fi
lk scriptx script no-such-script-qz
if [ "$RC" -eq 0 ] && hasre '^ABSENT script no-such-script-qz beside look.sh' && closing "look: 1 rows, 1 unresolved"; then ok "script no-such-script: ABSENT"
else bad "script absent: rc=$RC out=[$OUT]"; fi
lk cap script look lk_
if [ "$RC" -eq 0 ] && [ "$(grep -c . "$WORK/cap.out")" -le 61 ] && [ "$(wc -c < "$WORK/cap.out")" -le 4300 ] \
   && hasre '^TRUNCATED [0-9]+ more rows \(narrow the query\)$' && hasre '^look: [0-9]+ rows, 0 unresolved$' \
   && [ "$(tail -1 <<<"$OUT" | awk '{ print $2 }')" -gt 59 ]; then
  ok "the output cap: more than 59 rows print at most 59 and about 4 KiB, a TRUNCATED row, and the full count"
else bad "cap: rc=$RC lines=$(grep -c . "$WORK/cap.out") out-tail=[$(tail -2 <<<"$OUT")]"; fi

# --- gate -----------------------------------------------------------------------------------------------------------
lk gate gate 1-2 --tasks-dir "$WORK/tasks"
if [ "$RC" -eq 0 ] && has "_bmad-output/implementation-artifacts/s7/gate-transition/1-2-g1-p2.plan:4:sha: 2222" \
   && has "_bmad-output/implementation-artifacts/s7/gate-transition/1-2-g1-p2.plan:5:route: narrowed" \
   && has "_bmad-output/implementation-artifacts/s7/gate-transition/1-2-g1-p2.plan: gate-log lines=2" && ! hasre 'sha: 1111' \
   && has "$WORK/tasks/t1.output:3:GATE-RESULT 17 FAIL examined=1 evidence=- broken" && ! hasre 'GATE-RESULT 2a PASS'; then
  ok "gate 1-2: the newer plan's key lines (not the older pass), and the FAIL/GATE-RUN lines of the newest task output carrying GATE-RUN"
else bad "gate 1-2: rc=$RC out=[$OUT]"; fi
lk gatestep gate retro --tasks-dir "$WORK/tasks"
if [ "$RC" -eq 0 ] && has "_bmad-output/.gate-checkpoint/retro-20260101T000000Z.tsv: rows=2 pass=1" \
   && hasre '^_bmad-output/.gate-checkpoint/retro-20260101T000000Z.tsv:2:17.FAIL' \
   && has "_bmad-output/gate-adjudication/retro-20260101T000000Z.worklist:1: check 9 judgment row"; then
  ok "gate retro: the newest checkpoint ledger's counts and non-PASS row, and its worklist head from the path gate_run.py writes"
else bad "gate retro: rc=$RC out=[$OUT]"; fi
lk gatex gate 9-9 --tasks-dir "$WORK/elsewhere"
if [ "$RC" -eq 0 ] && has "ABSENT gate-transition plan _bmad-output/implementation-artifacts/s7/gate-transition/9-9-g<N>-p<K>.plan" \
   && has "ABSENT task output carrying a GATE-RUN line" && closing "look: 2 rows, 2 unresolved"; then
  ok "gate 9-9: no plan and no gate task output print ABSENT"
else bad "gate 9-9: rc=$RC out=[$OUT]"; fi

# --- task -----------------------------------------------------------------------------------------------------------
lk task task newest --tasks-dir "$WORK/tasks"
if [ "$RC" -eq 0 ] && hasre "^DELIVERED $WORK/tasks/t1.output" && has "$WORK/tasks/t1.output lines=4" \
   && has "$WORK/tasks/t1.output:4:GATE-RUN retro arms FAIL nonce=- pass=1 fail=1 skip=0 pending=0" \
   && has "$WORK/tasks/t1.output:1: started" && ! hasre 't0.output'; then
  ok "task newest: the newest output (t1, not t0), its completion through wait-for-deliverable --status, its gate lines and tail"
else bad "task newest: rc=$RC out=[$OUT] err=[$(cat "$WORK/task.err")]"; fi
lk taskx task no-such-task --tasks-dir "$WORK/tasks"
if [ "$RC" -eq 0 ] && has "ABSENT task output no-such-task.output" && closing "look: 1 rows, 1 unresolved"; then ok "task no-such-task: ABSENT"
else bad "task absent: rc=$RC out=[$OUT]"; fi

# --- rule -----------------------------------------------------------------------------------------------------------
lk rule1 rule check 1
if [ "$RC" -eq 0 ] && has ".claude/skills/ai-dlc/steps/gate-validation.md:14 offset=14 limit=9 ### 1. First." && closing "look: 1 rows, 0 unresolved"; then
  ok "rule check 1: the section holding its anchor runs over its own sub-heading to check 2 (offset 14, limit 10)"
else bad "rule check 1: rc=$RC out=[$OUT]"; fi
lk rulestep rule demo-step
if [ "$RC" -eq 0 ] && has ".claude/skills/ai-dlc/steps/demo-step.md:1 offset=1 limit=12 # Demo step" \
   && has ".claude/skills/ai-dlc/steps/demo-step.md:3 offset=3 limit=7 ## Alpha" \
   && has ".claude/skills/ai-dlc/steps/demo-step.md:10 offset=10 limit=3 ## Beta" && closing "look: 3 rows, 0 unresolved"; then
  ok "rule demo-step: one Read plan row per level-1/2 section, a fenced heading-shaped line not counted"
else bad "rule demo-step: rc=$RC out=[$OUT]"; fi
lk rulephrase rule "needle phrase"
if [ "$RC" -eq 0 ] && has ".claude/skills/ai-dlc/steps/demo-step.md:10 offset=10 limit=3 ## Beta" && closing "look: 1 rows, 0 unresolved"; then
  ok "rule \"needle phrase\": the section enclosing the line holding it, case-folded"
else bad "rule phrase: rc=$RC out=[$OUT]"; fi
lk ruletype rule gate planning
if [ "$RC" -eq 0 ] && has ".claude/skills/ai-dlc/steps/gate-validation.md:1 offset=1 limit=27 checks=1,2" \
   && closing "look: 1 rows, 0 unresolved"; then
  ok "rule gate planning: a gate type is delegated to gate-slice.sh and its plan rows keyed by path"
else bad "rule planning: rc=$RC out=[$OUT] err=[$(cat "$WORK/ruletype.err")]"; fi
lk rulexp rule "no such phrase qz"
OUT2="$OUT"; lk rulex rule check 9
if [ "$RC" -eq 0 ] && has "ABSENT CHECK_LOADED anchor for check 9 in .claude/skills/ai-dlc/steps/gate-validation.md or extensions/" \
   && grep -qxF 'ABSENT "no such phrase qz" in .claude/skills/ai-dlc/steps/ or rule-bodies/' <<<"$OUT2"; then
  ok "rule check 9 and an unmatched phrase: ABSENT"
else bad "rule absent: out=[$OUT] phrase=[$OUT2]"; fi

# --- cwd-invariance: the same call from a directory outside the world ------------------------------------------------
( cd "$WORK/elsewhere" && lk_ip --root "$R" --sprint 7 rule check 1 ) > "$WORK/cwd.out" 2>&1
if cmp -s "$WORK/cwd.out" "$WORK/rule1.out" && [ -s "$WORK/cwd.out" ]; then ok "rule check 1 from another working directory prints the same bytes"
else bad "cwd: [$(cat "$WORK/cwd.out")] vs [$(cat "$WORK/rule1.out")]"; fi

lk usage
if [ "$RC" -eq 2 ] && grep -qF 'usage: look.sh' "$WORK/usage.err"; then ok "no subcommand is refused with the usage line and exit 2"
else bad "usage: rc=$RC err=[$(cat "$WORK/usage.err")]"; fi

report_end look-sh 20
