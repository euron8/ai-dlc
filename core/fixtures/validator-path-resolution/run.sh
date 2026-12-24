#!/usr/bin/env bash
# validator-path-resolution — assert every core validator behaves IDENTICALLY when it
# lives in scripts/ai-dlc/ and when it lives in scripts/.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# THE DEFECT THIS EXISTS TO CATCH.
#
# v0.126.0 moved the ~25 core validators from scripts/ to scripts/ai-dlc/ so the core
# boundary could enumerate them. Four of them derived the project root as
# `dirname($0)/..` — correct at scripts/X, and one level short at scripts/ai-dlc/X,
# where it resolves to <root>/scripts. Same tree, same script, same commit:
#
#   from scripts/         DORMANT: gate 'build' ...  Scanned 1 retros   rc=1
#   from scripts/ai-dlc/  Scanned 0 retros, 0 gates declared, 0 dormant  rc=0
#
# That is the check-that-cannot-fire class in its purest form: the relocated copy
# scanned an empty tree, found nothing wrong, and exited 0. Nothing on screen
# distinguished it from a clean repo.
#
# Not one of the 51 fixtures caught it, and the reason is structural: they all invoke
# validators from the DISTRIBUTION layout (core/scripts/X) with an explicit --root.
# Passing --root is exactly what makes self-location irrelevant, so the entire suite
# was blind to where a validator thinks it is. This fixture is the only one that runs
# them the way a consumer does — from their installed path, with no --root.
#
# THE WRONG-ROOT PROBE.
#
# Asserting "the two locations agree" proves nothing about a script that never
# consults its own location — it would agree trivially, and pass forever. So every
# script is also run with AI_DLC_PROJECT_ROOT pointed at <root>/scripts, which is the
# precise wrong answer the old two-hop code computed. If that run is indistinguishable
# from the correct one, the script is not path-sensitive under this invocation and the
# agreement above is vacuous — the fixture says so, by name, and requires the four
# known-affected scripts to be sensitive.

set -uo pipefail

# The validators inherit every AI_DLC_* tunable a consumer set in settings.json, and
# this fixture's whole subject is which root they resolve. A leaked AI_DLC_PROJECT_ROOT
# or AI_DLC_CI_SURFACE would pin every run to the same answer and turn the comparison
# green against a script that is broken.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# CLAUDE_CODE_* too, and for the same reason one level over. These outrank the
# settings.json a validator reads OUT OF THE ROOT, so a set one makes the root
# irrelevant: validate-compact-window.sh printed byte-identical output from the
# right root and a nonexistent one while CLAUDE_CODE_AUTO_COMPACT_WINDOW was live,
# and scored inert. Anything that can make a root-dependent read root-independent
# belongs in this loop.
for _v in $(env | sed -n 's/^\(CLAUDE_CODE_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

# Where the core validators live, in each layout this fixture can run from. The first
# draft listed `core/scripts` and `.claude/scripts` — and `.claude/scripts` does not
# exist in ANY layout. An installed consumer keeps them at `scripts/ai-dlc/`, so this
# fixture shipped inert there: exit 2 FIXTURE ERROR, on the one tree whose layout it
# was written to defend. Nothing would have reported that, because a consumer's
# fixture directory is checked against a MANIFEST, not executed.
#
# Bare `scripts/` is deliberately NOT a candidate. Pre-relocation it holds the core
# validators, but it also holds ~78 consumer-authored scripts that carry no
# location-agnosticism obligation, and this fixture cannot tell them apart. A
# consumer that has not yet pulled the relocation has nothing here to test.
resolve_src() { # resolve_src <root> -> prints the core-validator dir, or fails
  local root="$1" cand
  for cand in "$root/core/scripts" "$root/scripts/ai-dlc"; do
    [ -d "$cand" ] && { printf '%s\n' "$cand"; return 0; }
  done
  return 1
}
SRC="$(resolve_src "$ROOT" || true)"
[ -n "$SRC" ] || {
  echo "FIXTURE ERROR: core validators not found under $ROOT" >&2
  echo "  looked in: $ROOT/core/scripts (distribution), $ROOT/scripts/ai-dlc (consumer)" >&2
  exit 2
}
for cand in "$ROOT/core/schemas" "$ROOT/.claude/schemas"; do
  [ -d "$cand" ] && SCHEMAS="$cand" && break
done
[ -n "${SCHEMAS:-}" ] || { echo "FIXTURE ERROR: schemas directory not found" >&2; exit 2; }

WORK="$(mktemp -d 2>/dev/null)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }

# --- a minimal installed consumer ----------------------------------------------
# .git is the walk-up marker. .claude/ carries the schemas and agent-read docs a
# consumer install lays down; docs/retro and .github/workflows give the gate
# validators something real to disagree about.
mkdir -p "$WORK/.git" \
         "$WORK/.claude/schemas" "$WORK/.claude/skills/ai-dlc" "$WORK/.claude/team-roles" \
         "$WORK/docs/retro" "$WORK/.github/workflows" \
         "$WORK/scripts/ai-dlc" || exit 2
cp "$SCHEMAS"/*.json "$WORK/.claude/schemas/" 2>/dev/null || {
  echo "FIXTURE ERROR: no schemas to copy from $SCHEMAS" >&2; exit 2; }

# A declared-but-dormant gate: docs/retro names it, no workflow references it. A
# validator that reads the right tree MUST report it; one reading <root>/scripts
# sees an empty world and says "0 dormant".
printf 'CI gate `build-and-test`\n' > "$WORK/docs/retro/sprint-1.md"
printf 'name: unrelated\non: push\n' > "$WORK/.github/workflows/unrelated.yml"

# Install every core validator into BOTH layouts: the pre-v0.126.0 consumer path and
# the current one. Derived from the directory, never hand-listed — a validator added
# later is covered the day it ships, which is the property a hand-list cannot have.
n_installed=0
for f in "$SRC"/*.sh; do
  [ -f "$f" ] || continue
  cp "$f" "$WORK/scripts/" && cp "$f" "$WORK/scripts/ai-dlc/" || exit 2
  n_installed=$((n_installed + 1))
done
[ "$n_installed" -ge 10 ] || {
  echo "FIXTURE ERROR: only $n_installed core scripts found in $SRC" >&2; exit 2; }
# A script may run a python module shipped beside it (validate-gate-adjudication.sh runs
# gate_adjudication.py); install.sh copies those too, so both layouts carry them. Only the .sh
# files are driven below.
for f in "$SRC"/*.py; do
  [ -f "$f" ] || continue
  cp "$f" "$WORK/scripts/" && cp "$f" "$WORK/scripts/ai-dlc/" || exit 2
done
# The Python package a wrapper runs, beside it in both layouts. Absent on a consumer that has not received it.
if [ -d "$SRC/ai_dlc" ]; then
  while IFS= read -r f; do
    for _d in "$WORK/scripts" "$WORK/scripts/ai-dlc"; do
      mkdir -p "$_d/${f%/*}" && cp "$SRC/$f" "$_d/$f" || exit 2
    done
  done <<<"$(cd "$SRC" && find ai_dlc -name __pycache__ -prune -o -type f -print)"
fi
echo "HERMETIC-CONSUMED core/scripts/"

# --- invocation table ----------------------------------------------------------
# Default is a bare run. Overrides exist for two reasons only:
#   - sync-taught-schema.sh defaults to WRITE mode, and a writer's second run
#     legitimately differs from its first, so it is pinned to --check;
#   - several validators parse arguments BEFORE they resolve a schema, so a bare run
#     exits at the usage line and never reaches the code under test. That is not a
#     pass, it is a question never asked — the wrong-root probe below names it as such.
mkdir -p "$WORK/docs/stories" || exit 2
printf '# artifact\n' > "$WORK/docs/artifact.md"
# A ```derived block whose command RESOLVES AGAINST THE ROOT. A subject with no such
# block makes validate-artifact-derivations.sh answer "0 derivation(s)" identically from
# any root, which scores INERT and takes its agreement assertion with it.
{ printf '```derived\n'
  printf '$ ls docs | wc -l\n'
  printf '%s\n' "$(ls "$WORK/docs" | wc -l)"
  printf '```\n'; } > "$WORK/docs/derived.md"
printf '# story\n' > "$WORK/docs/stories/story-1.md"

# THE PROVENANCE PAIR NO LONGER FAILS ON A WRONG ROOT BY LOSING ITS SCHEMA. Both scripts fall
# back to the schema of the install they sit in, so a bare terminal pass and a blockless
# artifact read identically from every root and scored both INERT. Each is handed the one input
# its remaining root-keyed read decides.
#
# The WRITER's is the one-shot bind, which resolves `artifact:` against the cwd AND the project
# root. The cwd here IS the correct root, so under the wrong root the bind's bases are a SUPERSET
# of the right ones: no field can bind under the right root and refuse under the wrong one. The
# only separable input binds from <root>/scripts alone, so the correct run REFUSES the bind and
# the poisoned one reaches --check. That is the honest floor for this arm: it proves the root is
# CONSULTED, not that the bind is correct — story-provenance's arm R owns that question.
#
# The READER's is the known_skills extension, found under the root. Its artifact cites a skill
# only that extension names, so the right root passes and the wrong one refuses the skill.
{ printf '# terminal one-shot\n<!-- SKILL_INVOCATION_PROVENANCE v1\n'
  printf 'skill: bmad-review-adversarial-general\ninvoked_at: 2026-01-02T05:06:07Z\n'
  printf 'tool_use_id: toolu_VPRPROBEaaaaaaaa\nmode: subagent\nlead_role: bug-investigation.md\n'
  printf 'artifact: ../docs/stories/story-1.md\n'
  printf 'findings_critical: 0\nfindings_major: 0\nfindings_minor: 0\n'
  printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'; } > "$WORK/docs/pass-p1.md"
mkdir -p "$WORK/.claude/skills/ai-dlc/extensions" || exit 2
printf '["vpr-root-probe-skill"]\n' > "$WORK/.claude/skills/ai-dlc/extensions/known-skills.json"
{ printf '# artifact\n<!-- SKILL_INVOCATION_PROVENANCE v1\n'
  printf 'skill: vpr-root-probe-skill\ninvoked_at: 2026-01-02T05:06:07Z\n'
  printf 'tool_use_id: toolu_VPRPROBEaaaaaaaa\nmode: subagent\nlead_role: vpr-probe\n'
  printf 'findings_critical: 0\nfindings_major: 0\nfindings_minor: 0\n'
  printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'; } > "$WORK/docs/artifact.md"

# Root-dependent inputs for the four validators whose bare run stops at a usage
# line. Each is placed ONLY under the correct root, never under $WORK/scripts, so a
# script reading the wrong root finds nothing and the probe separates. Without
# these the four reach no root-dependent code and score inert — "a question never
# asked", which the wrong-root probe below does not accept.
mkdir -p "$WORK/.claude/skills/ai-dlc/steps" || exit 2
printf '{"autoCompactWindow":"400k"}\n' > "$WORK/.claude/settings.json"
printf '# escalations\n\n**Terminal statuses**: `RESOLVED | OVERRIDDEN`\n' \
  > "$WORK/.claude/skills/ai-dlc/escalations.md"
printf '# stories-test-strategy\n\nfalsifiable acceptance criteria\n' \
  > "$WORK/.claude/skills/ai-dlc/steps/stories-test-strategy.md"
printf '# pending\n\n## [x] [lead] - 2026-01-01T00:00:00Z\n**Status:** RESOLVED\n' \
  > "$WORK/docs/pending.md"
# validate-request-coverage.sh reads schemas/harness-origin.json BEFORE it selects a request, so a
# capture and a brief with no LOCKED block get it past argument parsing to that read: under the
# right root it resolves the schema and stops at "no LOCKED bullet", under the poisoned one it
# refuses the schema. Both exit 2; the words differ, which is the separation the wrong-root probe reads.
printf '# requests\n\n## 2026-01-01T00:00:00Z -- /ai-dlc\n- Bytes: 6\n- SHA256: abc\n\n```text\nplease\n```\n' \
  > "$WORK/docs/requests.md"
printf '# brief\n' > "$WORK/docs/brief.md"
# validate-steering-budget.sh --cite: a corpus with one operator record that does not carry the
# quote, and an answers-log entry under the CORRECT root that does, naming a session with no
# transcript in the corpus. Only the right root can see the entry.
mkdir -p "$WORK/docs/vpr-steer" "$WORK/_bmad-output" || exit 2
printf '{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{"role":"user","content":"an unrelated operator turn"}}\n' \
  > "$WORK/docs/vpr-steer/vpr-live.jsonl"
printf '## 2026-01-01T00:00:00Z -- AskUserQuestion\n- Session: vpr-pruned-session\n\n```text\nvpr-steer-pruned-quote\n```\n\n' \
  > "$WORK/_bmad-output/operator-answers-history.md"
# check-owed-derivations.sh reads its record at <root>/_bmad-output/ai-dlc-update/owed-derivations.tsv, and an
# ABSENT record is a silent exit 0 from every root, which scored it INERT. Under the CORRECT root this one
# malformed row exists, so the reader refuses (exit 2) naming the record; under <root>/scripts it is absent
# and the reader exits 0. Same floor as the entries below: the root is CONSULTED.
mkdir -p "$WORK/_bmad-output/ai-dlc-update" || exit 2
printf 'not-a-record-row\n' > "$WORK/_bmad-output/ai-dlc-update/owed-derivations.tsv"
for d in check-h1-recursion check-17-bypass check-manifest-bypass; do
  mkdir -p "$WORK/tests/fixtures/$d" || exit 2
  printf 'seed\n' > "$WORK/tests/fixtures/$d/README.md"
done

# THE POISON SEED. Five scripts now fall back to the INSTALL's schema, walked up from their own
# directory, when the root carries none (BL-300). Their schema lookup was the only root-keyed read
# their argv reached, so a wrong root no longer changed their answer and all five scored INERT —
# the fixture went red on the commit that fixed them. The seed gives the wrong root something to
# say: an unparseable-as-a-schema `{"vpr_poison":true}` under <root>/scripts/core/schemas/ for each
# schema name, which is the `<root>/core/schemas/` candidate when the root is <root>/scripts. A
# script that consults the root BEFORE its install fallback loads the poison and its answer moves;
# one that puts the install FIRST never reads it and scores inert, so this arm is also what kills
# an install-first fallback here. The seed is not under the correct root, so the agreement runs
# above are untouched. No exemption list: each of the five proves sensitivity the ordinary way.
mkdir -p "$WORK/scripts/core/schemas" || exit 2
for _pz in sprint-status.json provenance-block.json audit-anchors.json gate-adjudication-verdict.json write-format-steering.json harness-origin.json pipeline-state-paths.json; do
  printf '{ "vpr_poison": true }\n' > "$WORK/scripts/core/schemas/$_pz"
done

# validate-gate-adjudication.sh needs a real enforcement-map.yaml under the CORRECT root to reach
# the python that parses its schema; without one it stops at "map not found" from every root and
# the poison above is never read. sprint-status.sh is driven with --render (below) for the same
# reason: a bare run never opens the schema's content.
for _em in "$ROOT/core/skills/ai-dlc/enforcement-map.yaml" "$ROOT/.claude/skills/ai-dlc/enforcement-map.yaml"; do
  [ -f "$_em" ] && { cp "$_em" "$WORK/.claude/skills/ai-dlc/enforcement-map.yaml" || exit 2; break; }
done
[ -f "$WORK/.claude/skills/ai-dlc/enforcement-map.yaml" ] || { echo "FIXTURE ERROR: no enforcement map" >&2; exit 2; }

argv_for() {
  case "$1" in
    sync-taught-schema.sh)          printf '%s' "--check" ;;
    sprint-status.sh)               printf '%s' "--render" ;;
    # A bare run stops at its usage line from every root. `check` with no record is zero rows, exit 0,
    # and its ok line names the record path it resolved under the root, so a wrong root answers differently.
    standing-rulings.sh)            printf '%s' "check" ;;
    # A bare run stops at its usage line from every root. `rule <step>` prints the Read plan of the world's
    # .claude/skills/ai-dlc/steps/stories-test-strategy.md, and from a wrong root an ABSENT row naming that root.
    look.sh)                        printf '%s' "rule stories-test-strategy" ;;
    # with no op it refuses "no op given" before it resolves a path; this op reaches "no snapshot at <root>/...", which names the root
    snapshot-update.sh)             printf '%s' "--activity vpr-probe" ;;
    # four args reach "no snapshot at <root>/...", which names the root (the usage refusal comes before it)
    story-transition.sh)            printf '%s' "vpr-1 a b vpr" ;;
    # A bare run stops at its usage refusal. An unknown gate id reaches the gates/ lookup, whose refusal names the root it resolved
    gate-run.sh)                    printf '%s' "arms --gate vpr-probe --sprint 1 --step x.md" ;;
    # A bare run stops at its usage text. A fixture name nobody has reaches "no fixture ... under <root>", which names the root
    pool-run.sh)                    printf '%s' "vpr-probe" ;;
    validate-audit-anchors.sh)     printf '%s' "--render" ;;
    validate-gate-adjudication.sh)  printf '%s' "--expected implementation" ;;
    validate-provenance-block.sh)   printf '%s' "$WORK/docs/artifact.md" ;;
    validate-artifact-derivations.sh) printf '%s' "$WORK/docs/derived.md" ;;
    stamp-story-provenance.sh)      printf '%s' "--terminal $WORK/docs/pass-p1.md --profile bug-story-provenance --check $WORK/docs/stories/story-1.md" ;;
    validate-ac-falsifiability.sh)  printf '%s' "$WORK/docs/stories/story-1.md" ;;
    validate-escalation-status-vocabulary.sh) printf '%s' "$WORK/docs/pending.md" ;;
    validate-suppression-lifetime.sh) printf '%s' "--escalations $WORK/docs/pending.md" ;;
    validate-request-coverage.sh)   printf '%s' "--requests $WORK/docs/requests.md --brief $WORK/docs/brief.md --sprint 1" ;;
    validate-h2-attestation.sh)     printf '%s' "--digest" ;;
    # `current` prints nothing from every root when no ledger exists, which is byte-identical
    # and scores the resolver INERT. `list` on a nonce that the seed does not carry is the
    # same. `record` WRITES under the resolved root, and its stderr names the nonce it wrote
    # at -- the file lands in one tree or the other, so the run is not the same either way.
    gate-checkpoint.sh)             printf '%s' "--nonce probe-19700101T000000Z record 1 PASS" ;;
    gate-slice.sh)                  printf '%s' "--type planning" ;;
    # A bare run stops at "no mode given", which is byte-identical from every root and
    # scores the resolver INERT — the agreement assertion above then holds for a script
    # nobody asked a root-dependent question of. `--scan-roots` is the cheapest mode that
    # reads a file out of the resolved tree, so the answer names the root either way.
    artifact-path-config.sh)        printf '%s' "--scan-roots" ;;
    # A base ref is a REQUIRED positional for this one, so a bare run stops at its
    # usage line — byte-identical from any root, which scored it inert and took its
    # agreement assertion down with it. The ref need not resolve: with one present the
    # script reaches its project-root code and reports which root it landed on, which
    # is the only thing the wrong-root probe below is asking.
    #
    # AND THAT IS THE HONEST FLOOR FOR THIS ONE, STATED SO A GREEN ARM IS NOT OVER-READ.
    # $WORK carries a `.git` DIRECTORY, not a repository — `git rev-parse --git-dir`
    # returns 128 there. This script derives its entire scope from a diff, so it
    # declines at that point and never reaches its corpus code. The arm therefore
    # proves the root is CONSULTED (the two roots produce different errors, each
    # naming the root it resolved to); it does NOT prove the scope it would then
    # build is correct. Making $WORK a real repository would close that gap and was
    # deliberately not done: it changes the world all ~45 scripts here run against,
    # to strengthen one arm, and nobody has measured what it does to the other 71
    # assertions. The scope-correctness question is answered elsewhere — the script's
    # own rc=3 scoping-failure contract — not here.
    report-propagation-fanout.sh)   printf '%s' "HEAD~1" ;;
    # Every flag is REQUIRED and parsed before the root block, so a bare run stops at a usage
    # refusal that is byte-identical from any root. With a full argv it reaches the shard-dir
    # read under the resolved root and its refusal names that path -- which proves the root is
    # CONSULTED, the same floor as the entry above, not that a join is correct.
    join-remediator-shards.sh)      printf '%s' "--sprint 1 --artifact stories --pass 1 --artifact-path _bmad-output/planning-artifacts/s1/stories --since 2026-01-01T00:00:00Z --until 2026-01-02T00:00:00Z" ;;
    # Its only root-keyed read is the operator answers log, consulted on --cite's plain-NOMATCH
    # path to tell a pruned transcript from a fabricated quote. A bare run stops at its usage
    # line from every root. With this argv the corpus holds a record that does not carry the
    # quote, so the run reaches the log: the right root finds the seeded entry and answers
    # NOMATCH-TRANSCRIPT-PRUNED, <root>/scripts has no log and answers plain NOMATCH.
    validate-steering-budget.sh)    printf '%s' "--dir $WORK/docs/vpr-steer --cite vpr-steer-pruned-quote" ;;
    # Its root-keyed reads are gate-validation.md (Check 1's pattern) and code-reviewer.md (the
    # verdict set), both made before the manifest is opened. A bare run stops at its usage line
    # from every root; with this argv the shard dir and the --out directory exist, so the run
    # reaches the gate-file lookup and its refusal names the root it resolved. Same floor as the
    # entries above: the root is CONSULTED, not that a merge is correct.
    merge-review-shards.sh)         printf '%s' "$WORK/_bmad-output --gate code-review --out $WORK/docs/vpr-steer/vpr-merged-review.md" ;;
    # A bare run stops at its usage refusal, before the root block. `--map 9 --read-only` reaches
    # the subject lookup under the resolved root, finds no spec kernel, and refuses naming that
    # root -- without writing a manifest. Same floor as the entries above: the root is CONSULTED.
    partition-subject.sh)           printf '%s' "--map 9 --read-only" ;;
    # --precheck needs the sprint's PRD and slot; absent under every root, it refuses naming the
    # path it resolved, so the two roots answer differently. Same floor: the root is CONSULTED.
    requirements-bookkeeping.sh)    printf '%s' "--precheck 9" ;;
    # --status sleeps and writes nothing. The progress path IS the state dir under the right root,
    # so the guard refuses naming it; under a wrong root the state dir moves and the guard passes.
    wait-for-deliverable.sh)        printf '%s' "--status --progress-path $WORK/_bmad-output x.md" ;;
    # A relative <repair-dir> resolves under the project root and the refusal names the path it
    # resolved, so the two roots answer differently. Same floor: the root is CONSULTED.
    serial-remediation-worklist.sh) printf '%s' "_bmad-output/planning-artifacts/s1/shards/vpr-repair" ;;
    # A bare run stops at "the gate must be 1, 2, 3 or close", byte-identical from any root. With a
    # full argv and a -C that names no directory, the run removes any stale plan under the resolved
    # root and refuses naming that plan path, without creating a directory. Same floor: the root is CONSULTED.
    # Each refusal names the project root it resolved, so the two roots answer differently: the root is CONSULTED.
    deploy-validate-run.sh)         printf '%s' "cluster 1" ;;
    retro-gate.sh)                  printf '%s' "--nonce vpr-1 --sprint 1" ;;
    retro-close.sh)                 printf '%s' "commit 1" ;;
    # A bare run stops at its usage line from every root. `--all` reaches the backlog lookup; with no
    # backlog or snapshot under the resolved root its SKIPPED line names both paths, so the roots answer
    # differently. Same floor as the entries above: the root is CONSULTED.
    label-source-check.sh)          printf '%s' "--all" ;;
    # specs/s1/ is absent under every root; each line on that path names the absolute specs dir it
    # resolved, so the two roots answer differently. Same floor: the root is CONSULTED.
    validate-spec-shape.sh)  printf '%s' "--sprint 1 --gate-step x.md" ;;
    # A bare run stops at its usage line. With this argv the escalation files under the resolved root carry no such
    # decision, and the refusal names that root. Same floor: the root is CONSULTED.
    timed-decision.sh)              printf '%s' "verify DP-1-1 --release HOLD k" ;;
    gate-transition.sh)             printf '%s' "vpr-1 1 -C $WORK/vpr-no-worktree --base vpr-base --sprint 1 --story-file docs/stories/story-1.md" ;;
    *)                              printf '%s' "" ;;
  esac
}

# Which scripts MUST prove path-sensitive. DERIVED FROM THE SOURCE, not listed: a
# script owes path-sensitivity iff it consults a project root at all. If one stops
# being sensitive its agreement assertion has gone vacuous, and this fixture would
# otherwise keep reporting a pass it no longer earns.
#
# THIS WAS A HAND-LIST OF SEVEN AND THAT IS WHY IT MISSED. The list named the seven a
# hand investigation had found; five more scripts consulted a root through a bare
# `${CLAUDE_PROJECT_DIR:-.}` and were never required to be sensitive, so they sat in
# the printed `inert_list` — which this fixture reported and did not fail on — for
# their whole existence. Two of them answered rc=0 about the WRONG REPOSITORY. The
# fixture's own header already argued for this: "three of the seven were invisible to
# reading; that is the argument for deriving the subject list from the directory
# rather than from what an investigation happened to notice." The argument was made
# and then not applied to this line.
#
# Scripts that take the root as an ARGUMENT (`${1:-$(pwd)}`, `ROOT="$PWD"`) match none
# of the three tokens and are correctly out of scope — a different and legitimate
# contract. That exemption is stated so it is a decision rather than an accident.
#
# A wrapper whose logic is in the Python package names none of the tokens itself: it owes path-sensitivity
# when the module it starts calls or imports the package's root lookup, or names a root variable. Every script
# that sources py-exec.sh must yield a module that exists; one that does not is an error, never a script left out.
PY_ROOT_RE='AI_DLC_PROJECT_ROOT|CLAUDE_PROJECT_DIR|root\.(resolve|require)\(|^[[:space:]]*(from|import)[[:space:]].*[^A-Za-z0-9_]root([^A-Za-z0-9_]|$)'
PY_ROOTED=""
while IFS= read -r p; do
  [ -n "$p" ] || continue
  mods="$(sed -nE 's/^[^#]*ai_dlc_py "[^"]*" ([a-z_][a-z0-9_]*).*/\1/p' "$p")"
  [ -n "$mods" ] || {
    echo "FIXTURE ERROR: $p sources py-exec.sh and no line names the module it starts as: ai_dlc_py \"<dir>\" <module>" >&2; exit 2; }
  for m in $mods; do
    t="$SRC/ai_dlc/$m"; [ -d "$t" ] || t="$t.py"
    [ -e "$t" ] || { echo "FIXTURE ERROR: $p starts module $m, and $SRC/ai_dlc has none of that name" >&2; exit 2; }
    ! grep -rqE "$PY_ROOT_RE" "$t" || PY_ROOTED="$PY_ROOTED$p
"
  done
done <<<"$(grep -lE '^[^#]*py-exec\.sh' "$SRC"/*.sh 2>/dev/null | grep -v '/py-exec\.sh$')"
SENSITIVE_REQUIRED="$({ grep -lE 'AI_DLC_PROJECT_ROOT|CLAUDE_PROJECT_DIR|ai_dlc_resolve_root' "$SRC"/*.sh 2>/dev/null
    printf '%s' "$PY_ROOTED"; } | while IFS= read -r p; do basename "$p"; done | sort -u | tr '\n' ' ')"
[ -n "${SENSITIVE_REQUIRED// /}" ] || {
  echo "FIXTURE ERROR: derived an EMPTY required-sensitive set from $SRC — every" >&2
  echo "  wrong-root assertion below would pass vacuously. A zero here is not a finding." >&2
  exit 2
}

# Normalize the one difference that is legitimate: the script's own path, which several
# validators echo in their usage text. Longest prefix first.
norm() {
  sed -e "s@$WORK/scripts/ai-dlc@SCRIPTDIR@g" \
      -e "s@$WORK/scripts@SCRIPTDIR@g" \
      -e "s@$WORK@PROJECT@g"
}

run_one() { # run_one <layout-dir> <script-name> <wrong-root|""> -> "rc=<n>\n<output>"
  # THE POISON GOES INTO EVERY ROOT CHANNEL, NOT ONE. Setting only
  # AI_DLC_PROJECT_ROOT probed a variable that five scripts never read: they fell
  # through to `${CLAUDE_PROJECT_DIR:-.}` = cwd = $WORK, the correct root under both
  # layouts, agreed trivially, and scored inert. A probe that leaves a channel open
  # tests the channel it closed, not the script.
  # THE SLOT POOL IS OFF: with no store named, pool-run.sh would start a pool under HOME. The subject here is where a script
  # looks for the repository, and the pool is no part of that answer.
  local dir="$1" name="$2" out rc
  out="$(cd "$WORK" && AI_DLC_SLOT_POOL=off AI_DLC_PROJECT_ROOT="${3:-}" CLAUDE_PROJECT_DIR="${3:-}" \
         exec bash "$WORK/$dir/$name" $(argv_for "$name") 2>&1)"
  rc=$?
  printf '%s\n' "rc=$rc"
  printf '%s\n' "$out" | norm
}

echo "validator-path-resolution"
echo "  subject dir: ${SRC#"$ROOT/"} (of $ROOT)"
echo "  installed $n_installed core script(s) into scripts/ and scripts/ai-dlc/"
echo ""

# --- the resolver's own control ------------------------------------------------
# resolve_src decides whether this fixture runs at all, and its failure mode is a
# silent no-op: a fixture that exits 2 in a consumer tree is indistinguishable from
# one that was never installed. So it is exercised against synthetic roots of each
# shape, including the negative. The v0.126.4 draft would fail the consumer case.
LAY="$WORK/.layouts"
mkdir -p "$LAY/dist/core/scripts" "$LAY/cons/scripts/ai-dlc" "$LAY/cons/scripts" \
         "$LAY/legacy/scripts" "$LAY/none" || exit 2
got="$(resolve_src "$LAY/dist" || echo "")"
[ "$got" = "$LAY/dist/core/scripts" ] && ok "resolve_src finds the distribution layout (core/scripts)" \
                                      || bad "resolve_src missed the distribution layout — got '${got:-<none>}'"
got="$(resolve_src "$LAY/cons" || echo "")"
[ "$got" = "$LAY/cons/scripts/ai-dlc" ] && ok "resolve_src finds the consumer layout (scripts/ai-dlc) — the case v0.126.4 shipped broken" \
                                        || bad "resolve_src missed the consumer layout — got '${got:-<none>}'"
# A consumer that has not pulled the relocation must NOT resolve: scripts/ there is
# 100+ files this fixture has no standing to hold to a location contract.
got="$(resolve_src "$LAY/legacy" || echo "")"
[ -z "$got" ] && ok "resolve_src declines a pre-relocation consumer (bare scripts/ is not a candidate)" \
              || bad "resolve_src accepted bare scripts/ — it would test consumer-authored scripts"
got="$(resolve_src "$LAY/none" || echo "")"
[ -z "$got" ] && ok "resolve_src fails closed on a tree with neither layout" \
              || bad "resolve_src invented a subject dir — got '$got'"
echo ""

# The other repository the WRONG REPO runs point CLAUDE_PROJECT_DIR at. Built before the loop
# below, which takes those runs, so every run in the loop sees the same $WORK.
WORK2="$WORK/.otherrepo"
mkdir -p "$WORK2/.git" "$WORK2/.claude/skills/ai-dlc/steps" "$WORK2/docs/retro" \
         "$WORK2/tests/fixtures" "$WORK2/.github/workflows" || exit 2
# Populated differently ON PURPOSE: if both roots looked alike, a script that read
# the wrong one would agree and the assertion would pass without looking.
printf 'CI gate `other-gate-never-declared-here`\n' > "$WORK2/docs/retro/sprint-99.md"
printf '{"autoCompactWindow":"1m"}\n' > "$WORK2/.claude/settings.json"

sensitive_list=""
inert_list=""
wrong_repo_same=""
wrong_repo_diff=""

for f in "$SRC"/*.sh; do
  name="$(basename "$f")"

  legacy="$(run_one "scripts"        "$name")"
  current="$(run_one "scripts/ai-dlc" "$name")"

  # THE WRONG REPO RUN, reported in its own section after this loop. It is compared with
  # `current`, so it runs directly after it: with other runs between the two, a clock or any
  # other run-order difference would read as a root defect. Nothing is saved to a file, because
  # a file under $WORK is visible to the scripts under test.
  #
  # CLAUDE_PROJECT_DIR is deliberately the ONLY channel poisoned here.
  # AI_DLC_PROJECT_ROOT is an operator override and outranking the walk is its job;
  # poisoning it too would assert the opposite of the contract.
  case " $SENSITIVE_REQUIRED " in
    *" $name "*)
      poisoned="$(cd "$WORK" && CLAUDE_PROJECT_DIR="$WORK2" \
                  bash "$WORK/scripts/ai-dlc/$name" $(argv_for "$name") 2>&1 | norm; )"
      # Compare OUTPUT only, so `current` drops its rc line: the output is what names the
      # tree. A script that read $WORK2 mentions it or reports its contents.
      if [ "$(printf '%s\n' "$current" | tail -n +2)" = "$poisoned" ]; then
        wrong_repo_same="$wrong_repo_same $name"
      else
        wrong_repo_diff="$wrong_repo_diff $name"
      fi ;;
  esac

  # THE ASSERTION. Same tree, same argv, same cwd — only the install path differs.
  if [ "$legacy" = "$current" ]; then
    ok "$name agrees from scripts/ and scripts/ai-dlc/"
  else
    bad "$name DIVERGES between layouts"
    printf '        scripts/       : %s\n' "$(printf '%s' "$legacy"  | tr '\n' '|' | cut -c1-160)"
    printf '        scripts/ai-dlc/: %s\n' "$(printf '%s' "$current" | tr '\n' '|' | cut -c1-160)"
  fi

  # THE WRONG-ROOT PROBE. <root>/scripts is exactly what `dirname($0)/..` computed from the new
  # location. A script that answers the same either way did not consult the root.
  wrong="$(run_one "scripts/ai-dlc" "$name" "$WORK/scripts")"
  if [ "$wrong" != "$current" ]; then
    sensitive_list="$sensitive_list $name"
  else
    inert_list="$inert_list $name"
  fi
done

echo ""
# --- non-vacuity ---------------------------------------------------------------
for want in $SENSITIVE_REQUIRED; do
  case " $sensitive_list " in
    *" $want "*) ok "$want changes behaviour when the root is wrong (its agreement is real)" ;;
    *) bad "NON-VACUITY: $want ignored a wrong project root — its agreement assertion proves nothing" ;;
  esac
done

# --- WRONG REPO: CLAUDE_PROJECT_DIR must not outrank the script's own location ---
# The non-vacuity arm above proves a script CONSULTS a root. This proves it consults the
# RIGHT one. They are different questions and only this one catches the shipped
# defect: five validators assigned `${CLAUDE_PROJECT_DIR:-.}` directly, so a stale
# value inherited from another repo won over their own install path. Measured in a
# real pair of trees, two of them then answered rc=0 about a repository they were
# not run against — a pass reachable by two structurally different roads.
#
# The runs were taken in the loop above, each beside the clean run it is compared with.
# A name in neither list was never run, and that is a failure, not a pass.
wrong_repo_checked=0
for name in $SENSITIVE_REQUIRED; do
  case " $wrong_repo_same " in
    *" $name "*) wrong_repo_checked=$((wrong_repo_checked+1)); continue ;;
  esac
  case " $wrong_repo_diff " in
    *" $name "*) bad "WRONG REPO: $name changed its answer when CLAUDE_PROJECT_DIR pointed at another tree — it outranked the script's own install path" ;;
    *)           bad "WRONG REPO: the poisoned run of $name never happened — nothing was compared for it" ;;
  esac
done
[ "$wrong_repo_checked" -gt 0 ] \
  && ok "WRONG REPO: $wrong_repo_checked script(s) ignored a CLAUDE_PROJECT_DIR pointing at a different consumer" \
  || bad "WRONG REPO: the probe checked ZERO scripts — a zero here is not a finding"

# Non-vacuity control for the WRONG REPO runs. The probe must still be able to SEE a
# script that reads CLAUDE_PROJECT_DIR: a copy with the walk removed has to be
# caught, or the run of oks above is the probe failing to look.
PROBE="$WORK/scripts/ai-dlc/.wrongrepo-probe.sh"
printf '#!/usr/bin/env bash\nR="${CLAUDE_PROJECT_DIR:-$(pwd)}"\necho "root: $R"\n' > "$PROBE"
p_clean="$(cd "$WORK" && bash "$PROBE" 2>&1 | norm)"
p_pois="$(cd "$WORK" && CLAUDE_PROJECT_DIR="$WORK2" bash "$PROBE" 2>&1 | norm)"
[ "$p_clean" != "$p_pois" ] \
  && ok "CONTROL: the probe still detects a script that DOES let CLAUDE_PROJECT_DIR win" \
  || bad "CONTROL: the probe could not detect a deliberately-broken script — every WRONG REPO ok above is silence"
rm -f "$PROBE"

# --- DECOY CWD: the two scripts that resolve a CORE FILE, not a project artifact ---
#
# The two arms above ask which ROOT a script resolves. These ask what it then OPENS,
# and they are a different question with a different failure: a script that resolves no
# root at all and names its candidates relative to the cwd never touches a root channel,
# so the wrong-root probe scores it inert and the WRONG REPO arm has nothing to poison. Both
# of these read a CORE file — gate-validation.md, and the artifact-path grammar plus the
# layer contract — and both used to name it relative to wherever the process was
# standing. Every cwd but one is then a refusal, and the one that is not is another
# ai-dlc tree: it reads that tree's file, reports about it by name, and exits 0.
#
# THE DECOY IS PLACED IN $WORK2, WHICH IS A TREE. That is deliberate and it is what
# makes the arm honest: the canonical chain's last step is a walk up from the cwd, so a
# cwd carrying a decoy at a candidate path is a legitimately resolvable root and the
# only thing separating right from wrong is that the script's OWN LOCATION outranks it.
# Seeding the decoy somewhere unresolvable would test nothing, because the decoy's own
# parent directory (`.claude/`, `core/skills/ai-dlc/`) is itself a root marker.
#
# EACH ARM CARRIES ITS POSITIVE CONTROL IN THE SAME RUN. "Did not name the decoy" is
# satisfied by a script that died, by a decoy that was never written, and by a $WORK2
# this fixture spelled wrong; the control drives the same copy at the same decoy through
# the argument or the flag that IS supposed to reach it, and requires the decoy back.
printf '# decoy — the gate-validation.md of ANOTHER tree\n' \
  > "$WORK2/.claude/skills/ai-dlc/steps/gate-validation.md"
printf 'consumer_artifact_paths_file: DECOY-PATHS-FILE\n' \
  > "$WORK2/.claude/skills/ai-dlc/layer-contract.yaml"
{ printf '```scan-roots\n'; printf 'DECOY-SCAN-ROOT\n'; printf '```\n'
  printf 'areas:\n'; printf '  DECOY-AREA\n'; } \
  > "$WORK2/.claude/skills/ai-dlc/artifact-path-grammar.md"

DEC_GV="$WORK2/.claude/skills/ai-dlc/steps/gate-validation.md"
GM_S="$WORK/scripts/ai-dlc/validate-gate-manifest.sh"
if [ ! -f "$GM_S" ]; then
  bad "DECOY CWD: validate-gate-manifest.sh is not among the installed scripts — the arm did not run"
else
  # KEYED ON THE CANDIDATE PATH, NOT ON THE DECOY'S ABSOLUTE ONE, and that is a
  # measurement: a cwd-relative reader names the file `.claude/skills/…` with no
  # prefix at all, so an arm looking for "$WORK2/.claude/…" scored the probe SURVIVED
  # while the probe was reading the decoy and saying so. The suffix appears in both
  # spellings; the root assertion beside it is what makes the silent-refusal case fail
  # rather than pass, since a script that died also fails to name the decoy.
  gm_dec="$( cd "$WORK2" && bash "$GM_S" 2>&1 )"
  case "$gm_dec" in
    *".claude/skills/ai-dlc/steps/gate-validation.md"*)
      bad "DECOY CWD: validate-gate-manifest.sh with no argument read ANOTHER tree's gate-validation.md — it resolved its candidates against the cwd, not the root" ;;
    *"under $WORK"*)
      ok  "DECOY CWD: validate-gate-manifest.sh with no argument ignores another tree's gate-validation.md at the cwd, and names the root it did search" ;;
    *)
      bad "DECOY CWD: validate-gate-manifest.sh named neither the decoy nor its own root — it cannot be told from a run that died" ;;
  esac
  gm_ctl="$( cd "$WORK2" && bash "$GM_S" "$DEC_GV" 2>&1 )"
  case "$gm_ctl" in
    *".claude/skills/ai-dlc/steps/gate-validation.md"*)
      ok  "CONTROL: an explicit \$1 still reaches that same decoy, so the arm above is a discrimination and not a dead run" ;;
    *)
      bad "CONTROL: an explicit \$1 did not reach the decoy — the decoy is unreadable or the \$1 contract broke, and the arm above proves nothing" ;;
  esac
fi

APC_S="$WORK/scripts/ai-dlc/artifact-path-config.sh"
if [ ! -f "$APC_S" ]; then
  bad "DECOY CWD: artifact-path-config.sh is not among the installed scripts — the arm did not run"
else
  apc_dec="$( cd "$WORK2" && bash "$APC_S" --scan-roots 2>&1 )"
  case "$apc_dec" in
    *DECOY-SCAN-ROOT*) bad "DECOY CWD: artifact-path-config.sh --scan-roots read ANOTHER tree's artifact-path-grammar.md — its root defaulted to the cwd" ;;
    *)                 ok  "DECOY CWD: artifact-path-config.sh --scan-roots ignores another tree's grammar at the cwd" ;;
  esac
  apc_cf="$( cd "$WORK2" && bash "$APC_S" --consumer-file 2>&1 )"
  case "$apc_cf" in
    *DECOY-PATHS-FILE*) bad "DECOY CWD: artifact-path-config.sh --consumer-file read ANOTHER tree's layer-contract.yaml" ;;
    *)                  ok  "DECOY CWD: artifact-path-config.sh --consumer-file ignores another tree's layer contract at the cwd" ;;
  esac
  apc_ctl="$( cd "$WORK2" && bash "$APC_S" --scan-roots --root "$WORK2" 2>&1 )"
  case "$apc_ctl" in
    *DECOY-SCAN-ROOT*) ok  "CONTROL: --root still reaches that same decoy grammar, so the two arms above are discriminations and the documented flag survived the fix" ;;
    *)                 bad "CONTROL: --root did not reach the decoy grammar — either the flag stopped winning or the decoy is unreadable, and both arms above prove nothing" ;;
  esac
fi

# --- WRAPPER CLI: a Python-backed script passes its arguments, its status and its two streams through ---
#
# The main loop runs audit-layer-debt.sh with no argument and joins its streams. Its report rules are
# unit-tested on the module (core/scripts/ai_dlc/tests/), never through the wrapper. These two runs start
# the installed wrapper itself, from `/`, in each layout: one that reports on a register only this arm
# seeds, and one it refuses. Each needs its status and its text on the right stream, so a wrapper that
# drops "$@", swallows the status, joins the streams or prints nothing fails one of them.
ALD_REG="$WORK/docs/vpr-ald-register.jsonl"
printf '%s\n' '{"entry":"extensions/vpr.md","reason":"carries an obligation","owed":{"id":"OWED-VPR-CLI","what":"split X out","closes_when":"after the pull"}}' \
  > "$ALD_REG" || exit 2
for _d in scripts scripts/ai-dlc; do
  ALD_S="$WORK/$_d/audit-layer-debt.sh"
  if [ ! -f "$ALD_S" ]; then
    bad "WRAPPER CLI: audit-layer-debt.sh is not among the scripts installed in $_d/ — the arm did not run"
    continue
  fi
  ( cd / && exec bash "$ALD_S" --register "$ALD_REG" ) > "$WORK/.ald.out" 2> "$WORK/.ald.err"; ald_rc=$?
  if [ "$ald_rc" -eq 0 ] && [ ! -s "$WORK/.ald.err" ] \
     && grep -q '^OPEN (1) ' "$WORK/.ald.out" && grep -qF '  OWED-VPR-CLI  [vpr.md]' "$WORK/.ald.out"; then
    ok "WRAPPER CLI: $_d/audit-layer-debt.sh --register reports the seeded debt on stdout, nothing on stderr, exit 0"
  else
    bad "WRAPPER CLI: $_d/audit-layer-debt.sh --register gave exit $ald_rc, want 0 with the seeded debt on stdout and an empty stderr"
    sed -n '1,3s/^/        stdout: /p' "$WORK/.ald.out"; sed -n '1,3s/^/        stderr: /p' "$WORK/.ald.err"
  fi
  ( cd / && exec bash "$ALD_S" --bogus ) > "$WORK/.ald.out" 2> "$WORK/.ald.err"; ald_rc=$?
  if [ "$ald_rc" -eq 2 ] && [ ! -s "$WORK/.ald.out" ] \
     && grep -qxF "audit-layer-debt: unexpected argument '--bogus'" "$WORK/.ald.err"; then
    ok "WRAPPER CLI: $_d/audit-layer-debt.sh refuses an unknown argument on stderr, nothing on stdout, exit 2"
  else
    bad "WRAPPER CLI: $_d/audit-layer-debt.sh --bogus gave exit $ald_rc, want 2 with the refusal on stderr and an empty stdout"
    sed -n '1,3s/^/        stdout: /p' "$WORK/.ald.out"; sed -n '1,3s/^/        stderr: /p' "$WORK/.ald.err"
  fi
done

echo ""
n_sensitive=$(printf '%s' "$sensitive_list" | wc -w | tr -d ' ')
n_inert=$(printf '%s' "$inert_list" | wc -w | tr -d ' ')
echo ""
echo "  path-sensitive under this invocation: $n_sensitive"
echo "  not path-sensitive (agreement is trivially true for these): $n_inert"
echo "   ${inert_list# }"

echo ""
report_end validator-path-resolution
