#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/preamble.sh"
# look-sh -- core/scripts/look.sh answers the lead's look-ups (story, round, script, gate, task, rule) as keyed rows,
# prints `ABSENT <what>` for a missing input, caps its output and closes with `look: <n> rows, <u> unresolved`. The
# `cites` cells are in core/fixtures/resolve-cited-paths, beside show-cites.sh's own. Then core/scripts/round-run.sh,
# which runs a round's merge or join and prints `look.sh round --dir` after it.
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
#
# A SECOND WORLD for round-run.sh: an installed layout (scripts/ai-dlc/) holding copies of round-run.sh, look.sh and
# snapshot-update.sh beside STUBS of the merge, the join and the convergence validator, whose output and exit each cell
# writes. round-run.sh is called in process from the world's copy (rr_main in a subshell), so its siblings are the
# world's; the look.sh it starts is the nested cell of cells.decl.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
SUBJ=""
for c in "$HERE/../../scripts/look.sh" "$HERE/../../../scripts/ai-dlc/look.sh"; do
  [ -f "$c" ] && { SUBJ="$c"; break; }
done
[ -n "$SUBJ" ] || { echo "FIXTURE ERROR: cannot locate look.sh in either layout" >&2; exit 2; }
SUBJ="$(cd "$(dirname "$SUBJ")" && pwd)/$(basename "$SUBJ")"
RRUN="$(dirname "$SUBJ")/round-run.sh"
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# look.sh and round-run.sh arrive together: with no driver, or one that predates its wrap, this tree's look.sh is older than these cells.
[ -f "$RRUN" ] || { echo "SKIP: look-sh: no round-run.sh beside $SUBJ, which predates it"; fx_skip_exit "$HERE"; }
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
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

grep -qxF 'lk_main() {' "$SUBJ"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJ"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SUBJ" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$SUBJ lacks the in-process wrap (lk_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end look-sh
fi
grep -qxF 'rr_main() {' "$RRUN"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$RRUN"; g2=$?
case "$g1$g2" in
  00) : ;;
  11) echo "SKIP: look-sh: $RRUN predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  01|10) bad "$RRUN carries one half of the in-process wrap (rr_main line: rc $g1, column-0 source guard: rc $g2)"; report_end look-sh ;;
  *) echo "FIXTURE BROKEN: cannot read $RRUN" >&2; exit 2 ;;
esac
echo "HERMETIC-CONSUMED $SUBJ"
echo "HERMETIC-CONSUMED $RRUN"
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
# round --dir: a merged review pass (two shards, one of them with a fenced heading that is no finding) and a repair
# directory with no -p<N> in its name, whose joined record holds more entries than the cap has rows.
mkdir -p "$PA/s7/shards/rv-p3" "$PA/s7/shards/big-repair" || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
printf 'body\n\nseat-complete: x\n' > "$PA/s7/shards/rv-p3/1.md"; cp "$PA/s7/shards/rv-p3/1.md" "$PA/s7/shards/rv-p3/2.md"
cat > "$PA/s7/rv-adversarial-p3.md" <<'P'
# Pass 3

## Shard: story 1

## Findings

### F-1 — CRITICAL — the first one
stories: 1

### F-2 — MINOR — a small one
stories: 1

```
### F-9 — MAJOR — quoted, not a finding
```

## Shard: story 2

## Findings

### F-1 — MAJOR — the second one
stories: 2

<!-- SKILL_INVOCATION_PROVENANCE v1
verdict: EXIT_CONDITION_NOT_MET
resolves_divergence: rv-resolution-p2.md
findings_critical: 1
findings_major: 1
findings_minor: 1
SKILL_INVOCATION_PROVENANCE_END -->
P
# The next pass of the same series carries a CRITICAL that a part shard and the cross shard both filed: the header counts it
# once and records the pair, the body holds both. The count, measure and verdict lines are spelled and ordered as that merge
# writes them; its id, time and artifact lines are left out.
mkdir -p "$PA/s7/shards/rv-p4" || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
cp "$PA/s7/shards/rv-p3/1.md" "$PA/s7/shards/rv-p4/1.md"; cp "$PA/s7/shards/rv-p3/1.md" "$PA/s7/shards/rv-p4/cross.md"
cat > "$PA/s7/rv-adversarial-p4.md" <<'P'
# Pass 4

## Shard: story 1

## Findings

### C1 — CRITICAL — the deadline contradicts the answer
stories: 1

## Shard: cross-story

## Findings

### C1 — CRITICAL — two requirements disagree on the deadline
stories: 1, 2

<!-- SKILL_INVOCATION_PROVENANCE v1
skill: ai-dlc-adversary-review
mode: subagent
findings_critical: 1
findings_critical_prior_scope: 1
findings_critical_paired: 1
findings_major: 0
findings_major_underived: 0
findings_major_repair_introduced: 0
findings_major_unjoined: 0
repair_share_measure: words
findings_minor: 0
verdict: EXIT_CONDITION_NOT_MET
SKILL_INVOCATION_PROVENANCE_END -->
P
printf 'part\n\nseat-complete: x\n' > "$PA/s7/shards/big-repair/1.md"; printf 'part\n' > "$PA/s7/shards/big-repair/2.md"
printf 'JOINED: elsewhere/big-repair.md (2 parts, 2 writers)\nLANE-ITEM: 1 ESCALATED: 2.md F-1\nESCALATED-COUNT: 2\nLANE-COUNT: 1\n' > "$PA/s7/shards/big-repair/.join-plan"
{
  printf '# joined\n\n<!-- shard: 1.md -->\n- artifact_sha_before: %s\n- artifact_sha_after: %s\n' aaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbb
  i=1; while [ "$i" -le 70 ]; do printf '\n### F-%s — MINOR\n- source: 1.md#F-%s\n- disposition: skipped\n' "$i" "$i"; i=$((i + 1)); done
  printf '\n### F-71 — MAJOR\n- disposition: escalated\n\n```\n- disposition: repaired\n```\n'
  printf '\n<!-- shard: 2.md -->\n\n### F-1 — MAJOR\n- source: 2.md#F-1\n- disposition: escalated\n\n### F-2 — MAJOR\n- disposition: repaired\n- closes: 1.md F-71 — MAJOR\n'
} > "$PA/s7/big-repair.md"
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
   && has "_bmad-output/planning-artifacts/s7/shards/demo-p2/ seats=62 marked=1 kind=review" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-p2/ STATUS -- 0 delivered, 62 not. Nothing slept, nothing was written, no beat was charged." \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/ seats=1 marked=0 kind=repair" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.join-plan:3:LANE-COUNT: 1" \
   && has "_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.join-plan:4:FANIN: CROSS: cross.md#F-1" \
   && has "ABSENT joined record _bmad-output/planning-artifacts/s7/demo-repair-p2.md" \
   && hasre '^_bmad-output/planning-artifacts/s7/shards/demo-repair-p2/.findings-partition: .*serial=2' \
   && has "ABSENT merged pass _bmad-output/planning-artifacts/s7/demo-adversarial-p2.md (not merged)" \
   && hasre '^WAITING +[^ ]*demo-p2/01.md -- no join armed' && hasre '^TRUNCATED [0-9]+ more rows' \
   && hasre '^look: [0-9]+ rows, 2 unresolved$'; then
  ok "round demo: past the cap, every dir's summary (seats, marked, STATUS, join-plan keys, partition lanes, ABSENT joined record) precedes the truncated seat rows; the newest pass (2, not 1); the WAITING reason passed through"
else bad "round demo: rc=$RC out=[$OUT] err=[$(cat "$WORK/round.err")]"; fi
lk roundx round nostep
if [ "$RC" -eq 0 ] && has "ABSENT shard dir _bmad-output/planning-artifacts/s7/shards/nostep-p<N> or nostep-*-p<N>" && closing "look: 1 rows, 1 unresolved"; then
  ok "round nostep: no shard dir prints ABSENT"
else bad "round nostep: rc=$RC out=[$OUT]"; fi
S7=_bmad-output/planning-artifacts/s7
lk review round --dir "$S7/shards/rv-p3"
if [ "$RC" -eq 0 ] && [ "$(head -1 <<<"$OUT")" = "$S7/shards/rv-p3/ seats=2 marked=2 kind=review" ] \
   && has "record $S7/rv-adversarial-p3.md" \
   && has "header verdict=EXIT_CONDITION_NOT_MET resolves_divergence=rv-resolution-p2.md findings_critical=1 findings_major=1 findings_minor=1" \
   && has "body CRITICAL=1 MAJOR=1 MINOR=1 NIT=0" \
   && has "rv-adversarial-p3.md:7 shard=1.md stories=1 F-1 — CRITICAL — the first one" \
   && has "rv-adversarial-p3.md:21 shard=2.md stories=2 F-1 — MAJOR — the second one" \
   && [ "$(grep -c '^rv-adversarial-p3.md:' <<<"$OUT")" -eq 2 ] && hasre '^look: [0-9]+ rows, 0 unresolved$'; then
  ok "round --dir on a merged review: its record, the pass header's counts equal to the body's, one row per CRITICAL and MAJOR with its shard, no row for the MINOR or the fenced heading, and nothing reads as not joined"
else bad "round --dir review: rc=$RC out=[$OUT] err=[$(cat "$WORK/review.err")]"; fi
lk paired round --dir "$S7/shards/rv-p4"
if [ "$RC" -eq 0 ] && has "record $S7/rv-adversarial-p4.md" \
   && has "header findings_critical=1 findings_critical_prior_scope=1 paired=1 findings_major=0 findings_major_underived=0 findings_major_repair_introduced=0 findings_major_unjoined=0 findings_minor=0 verdict=EXIT_CONDITION_NOT_MET" \
   && has "body CRITICAL=2 MAJOR=0 MINOR=0 NIT=0"; then
  ok "round --dir on a pass whose header counts a twice-filed CRITICAL once: the header row reads paired=1 beside findings_critical=1, and the body row counts both"
else bad "round --dir paired: rc=$RC out=[$OUT] err=[$(cat "$WORK/paired.err")]"; fi
lk repair round --dir "$R/$S7/shards/big-repair"
MORE="$(sed -n 's/^TRUNCATED [0-9]* more rows (the rest: .* round --dir \([^ ]*\) --from \([0-9]*\))$/\1 \2/p' <<<"$OUT")"
if [ "$RC" -eq 0 ] && has "$S7/shards/big-repair/ seats=2 marked=1 kind=repair" && has "$S7/shards/big-repair/.join-plan:3:ESCALATED-COUNT: 2" \
   && has "$S7/shards/big-repair/.join-plan:4:LANE-COUNT: 1" && has "record $S7/big-repair.md" \
   && has "dispositions entries=73 skipped=70 escalated=2 repaired=1" \
   && has "part 1.md entries=71 skipped=70 escalated=1 artifact_sha=aaaaaaaaaaaa..bbbbbbbbbbbb marker=complete" \
   && has "part 2.md entries=2 escalated=1 repaired=1 marker=none" \
   && hasre '^big-repair.md:[0-9]+ escalated closed-by=big-repair.md:[0-9]+ part=1.md F-71 — MAJOR$' \
   && hasre '^big-repair.md:[0-9]+ escalated part=2.md F-1 — MAJOR source=2.md#F-1$' \
   && [ "${MORE% *}" = "$S7/shards/big-repair" ] && [ "$(wc -c <<<"$OUT")" -le 4500 ]; then
  ok "round --dir on a repair named without -p<N>, past the cap: every count row, each part's marker or none, both escalated entries (one closed by a later entry), and the command for the rest"
else bad "round --dir repair: rc=$RC more=[$MORE] out=[$OUT] err=[$(cat "$WORK/repair.err")]"; fi
OUT1="$OUT"; lk rest round --dir "$S7/shards/big-repair" --from "${MORE##* }"
if [ "$RC" -eq 0 ] && [ -n "$MORE" ] && [ "$(grep -c '^big-repair.md:[0-9]* skipped ' <<<"$OUT1$(printf '\n%s' "$OUT")")" -eq 70 ] \
   && has "$S7/shards/big-repair/.join-plan:2:LANE-ITEM: 1 ESCALATED: 2.md F-1" && ! hasre '^TRUNCATED' && [ "$(tail -1 <<<"$OUT")" = "$(tail -1 <<<"$OUT1")" ]; then
  ok "round --from: the two outputs together hold each of the 70 rows once, the plan's LANE-ITEM row follows them, and the closing count is the same"
else bad "round --from: rc=$RC more=[$MORE] out=[$OUT]"; fi
# An elicitation directory no merge reads: its shard files are the record, so nothing about it is ABSENT.
mkdir -p "$PA/s7/shards/demo-elicitation" || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
printf '## Findings\n\n### E-1 — MINOR — small\nstories: 1\n\nseat-complete: x\n' > "$PA/s7/shards/demo-elicitation/1.md"
printf '## Findings\n\n### E-2 — MAJOR — the big one\nstories: 2\n\nseat-complete: x\n' > "$PA/s7/shards/demo-elicitation/2.md"
lk elicit round --dir "$S7/shards/demo-elicitation"
if [ "$RC" -eq 0 ] && has "$S7/shards/demo-elicitation/ seats=2 marked=2 kind=review" && has "record none: no merge reads $S7/shards/demo-elicitation/, the shard files are the record" \
   && has 'body CRITICAL=0 MAJOR=1 MINOR=1 NIT=0' && grep -q '^demo-elicitation/2.md:3 .*E-2 — MAJOR — the big one$' <<<"$OUT" && ! grep -q '^ABSENT' <<<"$OUT"; then
  ok "round --dir on an elicitation directory no merge reads: the shard files are named as the record, their MAJOR is printed, and no row reads ABSENT"
else bad "round --dir elicitation: rc=$RC out=[$OUT] err=[$(cat "$WORK/elicit.err")]"; fi
# A closing entry names its escalation byte for byte, emphasis included, as the join compares them.
mkdir -p "$PA/s7/shards/bold-repair" || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
printf 'part\n\nrepair-complete: x\n' > "$PA/s7/shards/bold-repair/1.md"
printf '%s\n' '<!-- shard: 1.md -->' '### F-0 — MAJOR' '- disposition: escalated' '' '### **F-1** — MAJOR' '- disposition: escalated' '' '### F-2 — MAJOR' '- disposition: repaired' '- closes: 1.md **F-1** — MAJOR' > "$PA/s7/bold-repair.md"
lk bold round --dir "$S7/shards/bold-repair"
if [ "$RC" -eq 0 ] && has 'bold-repair.md:5 escalated closed-by=bold-repair.md:8 part=1.md **F-1** — MAJOR' && has 'bold-repair.md:2 escalated part=1.md F-0 — MAJOR'; then
  ok "round --dir on a record whose escalated heading is bold: the entry a later one closes reads closed-by, its heading is printed as written, and the open one does not"
else bad "round --dir bold: rc=$RC out=[$OUT] err=[$(cat "$WORK/bold.err")]"; fi
lk nodir round --dir "$S7/shards/no-such-dir"
if [ "$RC" -eq 0 ] && has "ABSENT shard dir $S7/shards/no-such-dir" && closing "look: 1 rows, 1 unresolved"; then ok "round --dir on a directory that is not there: ABSENT"
else bad "round --dir absent: rc=$RC out=[$OUT]"; fi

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

# --- round-run.sh ---------------------------------------------------------------------------------------------------
D="$WORK/drv"; DS="$D/scripts/ai-dlc"; DP=_bmad-output/planning-artifacts/s7; SNAP="$D/_bmad-output/pipeline-snapshot.md"
mkdir -p "$DS" "$D/.claude" "$D/$DP/shards" && cp "$RRUN" "$SUBJ" "$SIB/snapshot-update.sh" "$SIB/validate-artifact-budget.sh" "$SIB/validate-held-stories.sh" \
  "$SIB/validate-snapshot-conservation.sh" "$SIB/wait-for-deliverable.sh" "$SIB/wfd-start-of.sh" "$DS/" \
  && cp -R "$PA/s7/shards/rv-p3" "$PA/s7/shards/big-repair" "$D/$DP/shards/" && cp "$PA/s7/rv-adversarial-p3.md" "$PA/s7/big-repair.md" "$D/$DP/" \
  && world_git init -q "$D" \
  || { echo "FIXTURE BROKEN: cannot build the driver world" >&2; exit 2; }
# One stub for the merge and the join: it answers what the cell wrote. Sourced (look.sh does, for parse_shard), it is
# the real merge.
cat > "$DS/merge-adversarial-shards.sh" <<B
#!/usr/bin/env bash
if [ "\${BASH_SOURCE[0]}" != "\$0" ]; then . "$SIB/merge-adversarial-shards.sh"; return 0; fi
printf '%s\n' "\$@" > "$D/stub.args"
cat "$D/stub.out"; cat "$D/stub.err" >&2; exit "\$(cat "$D/stub.rc")"
B
cp "$DS/merge-adversarial-shards.sh" "$DS/join-remediator-shards.sh"
printf '#!/usr/bin/env bash\nprintf "CONVERGED\\t%%s\\n" "$2"; exit 0\n' > "$DS/validate-adversarial-convergence.sh"
RDPF="$WORK/dpn"; : > "$RDPF"
rr_mark() { # the #inproc parent marker of one pass (core/fixtures/gate-resume/run.sh gr_mark's form)
  local _n
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  _n="$(wc -l < "$RDPF" | tr -d ' ')"; echo x >> "$RDPF"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$_n" "${FXCOUNT_PARENT:-}" "$RRUN" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$_n"
}
# rr <label> <stub rc> <stub stdout> <args...>: one in-process call from the driver world's root.
rr() {
  local l="$1"; printf '%s' "$2" > "$D/stub.rc"; printf '%s' "$3" > "$D/stub.out"; printf 'stub stderr\n' > "$D/stub.err"; shift 3
  rm -f "$D/stub.args"
  ( cd "$D" && INPROC_LOADED="$RRUN" && rr_mark && inproc_run "$DS/round-run.sh" rr_main "$@" ) > "$WORK/$l.out" 2> "$WORK/$l.err" < /dev/null; RC=$?; OUT="$(cat "$WORK/$l.out")"
}
# rr_snap <open-item line>...: the snapshot every cell starts from.
rr_snap() {
  { printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: demo-step.md\n\n## Sprint Context\n- sprint_id: 7\n\n## Recent Activity\n- 2026-01-01T00:00:00Z older\n\n## Open Items\n'
    printf -- '- %s\n' "$@"; printf '\n## Context Reminders\n- none\n'; } > "$SNAP"; cp "$SNAP" "$WORK/snap.was"
}
MLINE="MERGED: $D/$DP/rv-adversarial-p3.md verdict=EXIT_CONDITION_NOT_MET shards=2 critical=1 major=1
"
rr_snap "fan-out round rv-p2 since 100" "fan-out round rv-p3 since 200" "something else"
rr d-merge 0 "$MLINE" merge --series "$DP/rv-adversarial-p" -- "$DP/shards/rv-p3"
if [ "$RC" -eq 0 ] && [ "$(head -1 "$WORK/d-merge.out")" = "${MLINE%?}" ] && [ "$(cat "$WORK/d-merge.err")" = "stub stderr" ] \
   && [ "$(cat "$D/stub.args")" = "$DP/shards/rv-p3" ] && has "body CRITICAL=1 MAJOR=1 MINOR=1 NIT=0" && has "cycle-state exit=0 CONVERGED $DP/rv-adversarial-p" \
   && grep -qE "^- 20[0-9TZ:-]+ merged round rv-p3: $DP/rv-adversarial-p3.md verdict=EXIT_CONDITION_NOT_MET shards=2 critical=1 major=1\$" "$SNAP" \
   && ! grep -qF 'fan-out round rv-p3 since' "$SNAP" && grep -qxF -- '- fan-out round rv-p2 since 100' "$SNAP" && grep -qxF -- '- something else' "$SNAP"; then
  ok "round-run merge: the merge gets its arguments and its output passes through; then the digest, the cycle state, one activity line, and the round's own open item closed and no other"
else bad "round-run merge: rc=$RC out=[$OUT] err=[$(cat "$WORK/d-merge.err")] snap=[$(cat "$SNAP")]"; fi
rr_snap "fan-out round rv-p3 since 200"
rr d-same 0 "UNCHANGED${MLINE#MERGED}" merge -- "$DP/shards/rv-p3"
if [ "$RC" -eq 0 ] && hasre '^UNCHANGED: ' && has "body CRITICAL=1 MAJOR=1 MINOR=1 NIT=0" && has "SKIPPED cycle-state (no --series)" && has "SNAPSHOT-UNCHANGED (re-run)" && cmp -s "$SNAP" "$WORK/snap.was"; then
  ok "round-run merge on an UNCHANGED record: the digest again, no --series reads SKIPPED, and the snapshot is byte-identical"
else bad "round-run UNCHANGED: rc=$RC out=[$OUT]"; fi
rr_snap "fan-out round rv-p3 since 200" "fan-out round rv-p3 since 300"
rr d-two 0 "$MLINE" merge -- "$DP/shards/rv-p3"
if [ "$RC" -eq 0 ] && grep -q ' merged round rv-p3: ' "$SNAP" && [ "$(grep -c '^- fan-out round rv-p3 since' "$SNAP")" -eq 2 ] && has "- fan-out round rv-p3 since 300" \
   && hasre '^OPEN-ITEM-NOT-CLOSED 2 ' && hasre "^close the one this round opened: scripts/ai-dlc/snapshot-update.sh .*--close-item "; then
  ok "round-run merge with two open items naming the round: the activity line is written, neither item is closed, and both are printed with the command that closes one"
else bad "round-run two items: rc=$RC out=[$OUT] snap=[$(cat "$SNAP")]"; fi
# The snapshot without the heading --activity writes under: the real snapshot-update.sh refuses on stderr.
rr_snap "fan-out round rv-p3 since 200"
grep -vxF '## Recent Activity' "$WORK/snap.was" > "$SNAP"; cp "$SNAP" "$WORK/snap.was"
rr d-snaperr 0 "$MLINE" merge -- "$DP/shards/rv-p3"
if [ "$RC" -eq 0 ] && hasre '^SNAPSHOT-NOT-WRITTEN snapshot-update\.sh exit 2 \(its reason is above\); the command: ' \
   && grep -qxF 'stub stderr' "$WORK/d-snaperr.err" && cmp -s "$SNAP" "$WORK/snap.was" \
   && grep -qxF 'snapshot-update: REFUSED: --activity: the snapshot has no section for it (rc 6); check the heading named, or add the section first with --section-add <heading>' "$WORK/d-snaperr.err"; then
  ok "round-run merge, snapshot refused: snapshot-update.sh's own reason is on stderr beside the merge's line, as SNAPSHOT-NOT-WRITTEN says"
else bad "round-run snapshot refusal: rc=$RC out=[$OUT] err=[$(cat "$WORK/d-snaperr.err")]"; fi
rr_snap "fan-out round rv-p3 since 200"
rr d-refuse 2 "REFUSED: shard 2 is missing
" merge -- "$DP/shards/rv-p3"
if [ "$RC" -eq 2 ] && cmp -s "$WORK/d-refuse.out" "$D/stub.out" && cmp -s "$WORK/d-refuse.err" "$D/stub.err" && [ -s "$WORK/d-refuse.out" ] && cmp -s "$SNAP" "$WORK/snap.was"; then
  ok "round-run merge, refused: both streams and exit 2 are the merge's own, with nothing after them and nothing written"
else bad "round-run refusal: rc=$RC out=[$OUT] err=[$(cat "$WORK/d-refuse.err")]"; fi
rr d-dry 0 "$MLINE" merge -- --dry-run "$DP/shards/rv-p3"
if [ "$RC" -eq 2 ] && [ ! -e "$D/stub.args" ] && grep -qF "Run it directly: scripts/ai-dlc/merge-adversarial-shards.sh --dry-run $DP/shards/rv-p3" "$WORK/d-dry.err" \
   && grep -qF 'round-run.sh join ' "$WORK/d-dry.err"; then
  ok "round-run merge -- --dry-run: refused before the merge runs, with the direct command and both forms printed"
else bad "round-run --dry-run: rc=$RC err=[$(cat "$WORK/d-dry.err")]"; fi
printf 'LANE-ITEM: 1 CROSS: cross.md#F-1 files: a.md\n' >> "$D/$DP/shards/big-repair/.join-plan"
JLINE="JOINED: $D/$DP/big-repair.md (2 parts, 2 writers)
"
rr_snap "none"
rr d-join 0 "${JLINE}PLAN-FILE: $D/$DP/shards/big-repair/.join-plan
" join -- --sprint 7
if [ "$RC" -eq 0 ] && has "dispositions entries=73 skipped=70 escalated=2 repaired=1" && ! hasre '^[^ ]*/\.join-plan:' && ! hasre '^PLAN-NOT-WRITTEN' \
   && grep -q ' joined round big-repair: .* (2 parts, 2 writers) entries=73 skipped=70 escalated=2 repaired=1$' "$SNAP" && hasre '^OPEN-ITEM-NOT-CLOSED 0 ' \
   && hasre "^NEXT scripts/ai-dlc/gen-round-briefs.sh .* --plan-file .*/shards/big-repair/.join-plan$"; then
  ok "round-run join: the digest of the plan's own directory without the plan rows the join printed, the dispositions in the activity line, and the next brief command for a plan with a CROSS: item"
else bad "round-run join: rc=$RC out=[$OUT] err=[$(cat "$WORK/d-join.err")] snap=[$(cat "$SNAP")]"; fi
rm -f "$SNAP"
rr d-nosnap 0 "$JLINE" join -- --sprint 7
if [ "$RC" -eq 0 ] && hasre '^PLAN-NOT-WRITTEN ' && has "record $DP/big-repair.md" \
   && hasre "^SNAPSHOT-NOT-WRITTEN no snapshot at _bmad-output/pipeline-snapshot.md; the command: scripts/ai-dlc/snapshot-update.sh .*--activity '" && [ ! -e "$SNAP" ]; then
  ok "round-run join with no plan line and no snapshot: both are rows, the digest still prints from the record's directory, and the exit is 0"
else bad "round-run no snapshot: rc=$RC out=[$OUT] err=[$(cat "$WORK/d-nosnap.err")]"; fi

report_end look-sh 35
