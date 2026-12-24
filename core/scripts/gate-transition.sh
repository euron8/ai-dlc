#!/usr/bin/env bash
# gate-transition.sh -- run, in the step files' order, every check one implementation gate
# prescribes for one story, and write the gate PLAN only once all of them have passed.
#
# usage:
#   gate-transition.sh <story-index> 1|2|3|close [--pass M] -C <worktree> --base <sha>
#                      --sprint <N> --story-file <path> [--transcript-dir <dir>]
#   gate-transition.sh -h|--help
#
#   <story-index>   the index every shard brief names (`shard: 1/1 <story-index>`), byte for byte.
#   1, 2, 3, close  the gate. `close` is the closing writer's transition (below).
#   --pass M        the review or validation pass, default 1. Pass M >= 2 is a re-review.
#   -C <worktree>   the frozen dev worktree. The frozen sha is its HEAD, resolved in full.
#   --base <sha>    the two-dot base gate 1 used (the gate-1 manifest's `base`).
#   --sprint <N>    the sprint, for docs/reviews/s<N>/ and the gate-3 arms. Passed, never read
#                   out of the snapshot: the snapshot sprint_id reader is one expression held in
#                   three copies by invariant I104, and this script does not grow a fourth.
#   --story-file    the story file, relative to the worktree top. The same path under the
#                   project root is the canonical sprint-branch copy the DAR-fold preflight reads.
#   --transcript-dir  gate 3: the directory this session's transcript sits in (Check 2a). On `close` it also starts the
#                   first story whose gates 1 and 2 have both passed, in place of printing its `next:` line
#                   (merge-review-shards.sh, header PERSIST-START).
#
# WHAT IT RUNS, PER GATE, IN THE STEP FILES' ORDER (steps/implementation.md, gate-validation.md):
#   gate 1   commit presence (base..sha has a non-merge commit); validate-handoff-evidence.sh
#            handoff mode, then --strategy; --list-captures (exit 2: partition without
#            --exclude-captures, the line recorded); pass M >= 2: after a gate-3 rework, Rule A from the
#            pass M-1 reviewed-sha (g1_after_g3: GATE1-SKIP writes a `gate: skip` plan with no shard
#            lines, which authorizes no seat); then --route, then --narrow and the
#            narrowed map with its two fallbacks; partition-review-diff.sh --map;
#            pass M >= 2: validate-carried-findings.sh --list.
#   gate 2   --list-captures at the frozen sha; pass M >= 2: --gate1-rerun from Rule A's base. GATE1-RERUN (or any
#            refusal of that question) is a code-changing delta: gate 1 and gate 2 run TOGETHER on this frozen sha, so
#            this call runs `gate-transition.sh <g1idx> 1 --pass <P+1>` itself, records its plan path on a `gate1-plan:`
#            line, and goes on to write the gate-2 plan; the lead dispatches the seats of both plans in one wave and
#            sends the dev ONE merged rework list. GATE1-SKIP (a records-only delta) leaves gate 1 unrun. The base is the prior QA pass's reviewed-sha, or the reviewed-sha of
#            the LATEST gate-1 review (the highest pass by number, `<g1idx>-code-review[-p<P>].md`, worktree then root)
#            when its verdict, read by merge-review-shards.sh --read-verdict, is APPROVED and that sha descends from the
#            QA sha and is an ancestor of the frozen sha; the plan's `rule-a-base:` line names which file decided.
#            <g1idx> is the one index form (the gate-2 index, or it with its first `-` made `.` or its first `.` made
#            `-`) that carries gate-1 review files. Files under
#            two forms, a reviewed-sha that is not ancestor-related to the QA sha or not in the frozen history, an
#            unreadable verdict or sha each REFUSE `gate1-review`; the DAR-fold preflight,
#            VERIFIED and never performed; handoff --gate2; --smoke; pass M >= 2: --route;
#            --map; merge-review-shards.sh --record-partition, AFTER --map and only when --map
#            wrote a manifest; pass M >= 2: the carried-findings list.
#   gate 3   first the freeze: `merge-review-shards.sh --freeze-story <N> <idx> <worktree>` (its header, FREEZE-STORY) asks whether
#            HEAD is still what gate 2 judged. Held goes on, its `note:` line, if any, a
#            `gate-log:` line; no gate-2 plan goes on with a `gate-log:` line; void or deferred is
#            `REFUSED freeze` with the printed remedy, before any arm (no nonce, OPEN unchanged, no plan); any other answer is
#            `REFUSED freeze` as could-not-run, quoting it. No flag skips it. Then the script arms that no row of gates/implementation-g3.arms carries: Check 2's suppression lifetimes, 5
#            (check-stories, derive-stories --check on the lead checkout; derive-stories --check --story on the frozen
#            worktree), 17's implementation fold arm and 22; then `gate-run.sh arms
#            --gate implementation-g3` runs the arms file's script rows (2a, 2c, 4, 5, 7, 16, 19m, 25, H2), mints the
#            nonce, runs gate-checkpoint.sh open and writes the adjudicator worklist, whose path the plan carries on
#            a `worklist:` line. `open` runs at gate 3 ONLY: it writes the one global OPEN marker, and a gate 1 or 2
#            that opened would overwrite a live gate 3. Check 26 needs the adjudicator's verdict and is not run
#            here; `gate-run.sh close` runs it.
#   close    verifies that the story's last gate-3 ledger carries a `26 PASS` row, read through
#            gate-checkpoint.sh list, and writes a close plan. It never calls open. The nonce is the
#            newest g3 plan's (the highest pass by number, whose Check 22 record close also reads), else the newest gate-adjudication verdict whose gate_series_id
#            carries this story's slug and sprint (gate-validation.md, the series id), else the
#            newest whose gate_series_id is the storyless `implementation-s<N>-<TS>` (a multi-story
#            gate 3); that plan carries a `gate3-scope:` line, since no verdict field names a story.
#
# THE PLAN. `_bmad-output/implementation-artifacts/s<N>/gate-transition/<idx>-g<gate>-p<M>.plan`
# under the project root, `gclose` for close. It lives in a declared area with the sprint in the
# directory only, never in the basename (artifact-path-grammar.md, held by I82 and I82b). Any plan already at that path is removed BEFORE the first
# check; at gate 3 one carrying a `nonce: <N>` line is instead renamed to `<that path>.<N>` (an aside already at that
# name is kept and the stale plan removed), outside the `*.plan` names, so re-arming a pass keeps the earlier nonce's plan. The new one is written only after every check has passed, through a temporary file
# and mv. So a plan on disk is a completion record. Lines, in order:
#   story: <idx> / gate: <1|2|3|skip|close> / pass: <M> / sha: <frozen sha> / worktree: <abs> /
#   manifest: <shard-dir>/.manifest, or none / route: <kind> <answer line> / nonce: <gate_nonce>
#   (gate 3 and close only) / lead-rows: <ids>|none (gate 3 only: gate-run.sh arms's LEAD-ROWS line, the rows close
#   demands) / the --map stdout lines, byte-equal / the brief inputs, each `<key>: <value>`.
#
# exit:
#   0  every check passed; the plan is written and its path printed on stdout (at gate 3 a last line follows it,
#      `lead rows owed at <nonce>: <ids> -- record each: ...`, or `lead rows owed at <nonce>: none`)
#   1  a REFUSAL: each refused check is printed on stderr with its remedy, and no plan exists
#   2  it could not run: bad usage, a missing sibling script, an unresolvable root or worktree, or (gate 3) gate-run.sh
#      arms printed no LEAD-ROWS line

gtr_main() {
set -uo pipefail

# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

ROOT="$AI_DLC_ROOT"
SELF="$AI_DLC_SELF_DIR"
USAGE='usage: gate-transition.sh <story-index> 1|2|3|close [--pass M] -C <worktree> --base <sha> --sprint <N> --story-file <path> [--transcript-dir <dir>]'
die() { printf 'gate-transition: %s\n' "$1" >&2; exit 2; }

IDX=""; GATE=""; PASS=1; WT=""; BASE=""; SPRINT=""; STORY=""; TDIR=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help) sed -n '2,/^gtr_main() {/p' "${BASH_SOURCE[0]}" | sed '$d'; exit 0 ;;
    --pass) [ "$#" -ge 2 ] || die "$USAGE"; PASS="$2"; shift 2 ;;
    -C) [ "$#" -ge 2 ] || die "$USAGE"; WT="$2"; shift 2 ;;
    --base) [ "$#" -ge 2 ] || die "$USAGE"; BASE="$2"; shift 2 ;;
    --sprint) [ "$#" -ge 2 ] || die "$USAGE"; SPRINT="$2"; shift 2 ;;
    --story-file) [ "$#" -ge 2 ] || die "$USAGE"; STORY="$2"; shift 2 ;;
    --transcript-dir) [ "$#" -ge 2 ] || die "$USAGE"; TDIR="$2"; shift 2 ;;
    -*) die "unknown flag $1. $USAGE" ;;
    *) if [ -z "$IDX" ]; then IDX="$1"; elif [ -z "$GATE" ]; then GATE="$1"; else die "unexpected argument $1. $USAGE"; fi; shift ;;
  esac
done
case "$GATE" in 1|2|3|close) ;; *) die "the gate must be 1, 2, 3 or close. $USAGE" ;; esac
case "$IDX" in '' | -* | *[!A-Za-z0-9_.-]*) die "story index '$IDX' is not one path component of letters, digits, '.', '_' and '-'. $USAGE" ;; esac
case "$PASS" in '' | *[!0-9]* | 0) die "--pass takes a positive integer. $USAGE" ;; esac
case "$SPRINT" in '' | *[!0-9]*) die "--sprint takes the sprint number. $USAGE" ;; esac

STATE_DIR="${ROOT}/_bmad-output"
PDIR="${ROOT}/_bmad-output/implementation-artifacts/s${SPRINT}/gate-transition"
GKEY="$GATE"; [ "$GATE" = close ] && GKEY=close
PLAN="${PDIR}/${IDX}-g${GKEY}-p${PASS}.plan"
# A stale plan is removed from $PLAN BEFORE any check, so a refusal below can never leave one standing. That
# includes the exit-2 refusals that follow: the plan's path needs only the story, gate, pass and
# sprint, all validated above, so no later exit, refusal or could-not-run, can leave an older plan.
# At gate 3 a stale plan whose first `nonce:` line names one path component N is set aside, not deleted:
# it is renamed to `$PLAN.N`, outside the `*.plan` names every plan reader globs, so a same-pass re-arm keeps
# the earlier nonce's plan on disk and that plan can never authorize a seat. An aside already at `$PLAN.N`
# is kept and the stale plan removed; every other stale plan is removed as before.
if [ "$GATE" = 3 ] && [ -f "$PLAN" ]; then
  ONONCE=""
  while IFS= read -r l; do case "$l" in 'nonce: '*) ONONCE="${l#nonce: }"; break ;; esac; done < "$PLAN"
  case "$ONONCE" in
    '' | . | .. | *[!A-Za-z0-9_.-]*) ;;
    *) [ -e "$PLAN.$ONONCE" ] || mv -f "$PLAN" "$PLAN.$ONONCE" 2> /dev/null ;;
  esac
fi
rm -f "$PLAN"
[ -n "$WT" ] && [ -n "$BASE" ] && [ -n "$STORY" ] || die "$USAGE (no plan stands at $PLAN)"
WT_ARG="$WT"
WT="$(cd "$WT" 2> /dev/null && pwd)" || die "worktree $WT_ARG is not a directory; no plan stands at $PLAN"
SHA="$(git -C "$WT" rev-parse -q --verify 'HEAD^{commit}' 2> /dev/null)" || die "git names no HEAD commit in $WT; no plan stands at $PLAN"
[ "$GATE" != 3 ] || [ -n "$TDIR" ] || die "gate 3 needs --transcript-dir: Check 2a verifies operator citations against that corpus; no plan stands at $PLAN. $USAGE"
for s in validate-handoff-evidence.sh partition-review-diff.sh merge-review-shards.sh validate-carried-findings.sh gate-checkpoint.sh verdict.sh validate-escalation-resolution.sh sprint-status.sh validate-stub-audit.sh validate-spawn-ledger.sh validate-provenance-block.sh validate-steering-budget.sh validate-h2-attestation.sh gate-run.sh gate_run.py gate-slice.sh validate-gate-adjudication.sh validate-gate3-tables.sh; do
  [ -f "$SELF/$s" ] || die "$s is not beside this script at $SELF; reinstall the engine (no plan stands at $PLAN)"
done

mkdir -p "$PDIR" || die "cannot create $PDIR"
W="${PLAN}.work.$$"
CAP="${PDIR}/${IDX}-g${GKEY}-p${PASS}.captures"
cleanup() { rm -f "$W.out" "$W.err" "$W.map" "$W.carried" "$W.inputs" "$W.dar1" "$W.dar2" "$W.story" "$W.plan"; }
trap cleanup EXIT

NREF=0
refuse() { # <check> <detail> <remedy>
  NREF=$((NREF + 1))
  printf 'gate-transition: REFUSED %s: %s\n  remedy: %s\n' "$1" "$2" "$3" >&2
}
stop_if_refused() {
  [ "$NREF" -eq 0 ] && return 0
  printf 'gate-transition: %d refusal(s); no plan written (%s)\n' "$NREF" "$PLAN" >&2
  exit 1
}
: > "$W.inputs"
input() { printf '%s: %s\n' "$1" "$2" >> "$W.inputs"; }
# run <sibling> <args...>: the sibling under bash, stdout to $W.out, stderr to $W.err, status in RC.
run() { local s="$1"; shift; ( bash "$SELF/$s" "$@" > "$W.out" 2> "$W.err" < /dev/null ); RC=$?; }
first_line() { local l=""; IFS= read -r l < "$1" || true; printf '%s' "$l"; }
tail_of() { cat "$W.out" "$W.err" 2> /dev/null | sed -n '1,12p'; }

SHA12="$(printf '%s' "$SHA" | cut -c1-12)"
SFX=""; [ "$PASS" -ge 2 ] && SFX="-p${PASS}"
PSFX=""; [ "$PASS" -ge 3 ] && PSFX="-p$((PASS - 1))"
input base "$BASE"
input story-file "$STORY"

# prior_file <gate suffix: code-review|qa-validation> -> the newest earlier pass's review file, in the worktree first, else the root.
# Pass M-1 is the first candidate. A pass whose own plan at this gate is `gate: skip` (GATE1-SKIP, GATE2-SKIP) dispatched no
# seat and wrote no file, so the walk goes down past it to the newest pass with a file; any other missing file returns 1.
prior_file() {
  local g=1 p=$((PASS - 1)) rel ps
  [ "$1" = qa-validation ] && g=2
  while [ "$p" -ge 1 ]; do
    ps=""; [ "$p" -ge 2 ] && ps="-p${p}"
    rel="docs/reviews/s${SPRINT}/${IDX}-$1${ps}.md"
    if [ -f "$WT/$rel" ]; then printf '%s' "$WT/$rel"; return 0; elif [ -f "$ROOT/$rel" ]; then printf '%s' "$ROOT/$rel"; return 0; fi
    ( grep -qx 'gate: skip' "$PDIR/${IDX}-g${g}-p${p}.plan" ) 2> /dev/null || return 1
    p=$((p - 1))
  done
  return 1
}
# reviewed_sha <file> -> the prior's reviewed sha, read as partition-review-diff.sh's prior_delta reads the same
# file for --route and --narrow (the same extraction, except that a bare `reviewed-sha:` line with an empty value counts here): every column-0 `reviewed-sha:` line OUTSIDE a ``` / ~~~ fence, each value with
# the label, backticks, CR and blanks stripped. A merged (sharded) review carries one such line per shard, so the
# file answers when its lines name exactly ONE distinct value and that value is hex. Otherwise exit 1, the cause
# on stdout: no line, N distinct values, or a non-hex value (a value carrying prose).
reviewed_sha() {
  ( awk '
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { f = 0; next }
    !f && /^[ \t]*(```|~~~)/ { f = 1; next }
    f { next }
    /^reviewed-sha:/ { v = $0; sub(/^reviewed-sha:[ \t]*/, "", v)
      gsub(/[`\r \t]/, "", v)
      if (!(v in S)) { S[v] = 1; n++; s = v } }
    END {
      if (n == 0) { print "no column-0 reviewed-sha line outside a fence"; exit 1 }
      if (n > 1) { print n " distinct column-0 reviewed-sha values outside a fence, where every line must name the one reviewed sha"; exit 1 }
      if (s !~ /^[0-9a-f]+$/) { print "a column-0 reviewed-sha value that is not a hex object name (" s ")"; exit 1 }
      print s
    }' "$1" )
}

# g1_scan: Rule A's gate-1 candidate (header, gate 2). The index forms are IDX, IDX with its first `-` made `.`, and
# IDX with its first `.` made `-`, deduplicated. A form's gate-1 review files sit under docs/reviews/s<N>/ in $WT or
# $ROOT: `<form>-code-review.md` (pass 1) and `<form>-code-review-p<P>.md` (P >= 2, no leading zero); no other name
# counts, so `*.md.draft` never does. Sets G1FORMS (the forms carrying a file), G1NF (their count), G1IDX (the first
# such form, else IDX), G1P (that form's highest pass, compared as a NUMBER, 0 when none), G1REL (its name under
# the root) and G1F (that file, resolved worktree first; empty when G1P is 0). Gate 2's Rule A reads it, and gate 3
# hands it to Check 19m as gate-run.sh's --review.
g1_scan() {
  local f2="$IDX" f3="$IDX" fm d f b n_ fp_ frel_ seen=" "
  case "$IDX" in *-*) f2="${IDX%%-*}.${IDX#*-}" ;; esac
  case "$IDX" in *.*) f3="${IDX%%.*}-${IDX#*.}" ;; esac
  G1FORMS=""; G1NF=0; G1IDX="$IDX"; G1P=0; G1REL=""; G1F=""
  for fm in "$IDX" "$f2" "$f3"; do
    case "$seen" in *" $fm "*) continue ;; esac
    seen="$seen$fm "; fp_=0; frel_=""
    for d in "$WT" "$ROOT"; do
      for f in "$d/docs/reviews/s${SPRINT}/${fm}-code-review.md" "$d/docs/reviews/s${SPRINT}/${fm}-code-review-p"*.md; do
        [ -f "$f" ] || continue
        b="${f##*/}"
        if [ "$b" = "${fm}-code-review.md" ]; then n_=1
        else
          n_="${b#"${fm}"-code-review-p}"; n_="${n_%.md}"
          case "$n_" in '' | *[!0-9]* | 0* | 1) continue ;; esac
        fi
        if [ "$n_" -gt "$fp_" ]; then fp_="$n_"; frel_="docs/reviews/s${SPRINT}/$b"; fi
      done
    done
    [ "$fp_" -gt 0 ] || continue
    G1NF=$((G1NF + 1)); G1FORMS="${G1FORMS:+$G1FORMS, }$fm"
    if [ "$G1NF" = 1 ]; then G1IDX="$fm"; G1P="$fp_"; G1REL="$frel_"; fi
  done
  [ -z "$G1REL" ] || { G1F="$WT/$G1REL"; [ -f "$G1F" ] || G1F="$ROOT/$G1REL"; }
}
# is_anc <a> <b>: ANC is yes when <a> is an ancestor of (or equal to) <b> in $WT, no when it is not, and err on any
# other git answer, which the caller refuses and never reads as no.
is_anc() {
  ( git -C "$WT" merge-base --is-ancestor "$1" "$2" ) > /dev/null 2>&1 < /dev/null
  case "$?" in 0) ANC=yes ;; 1) ANC=no ;; *) ANC=err ;; esac
}

# captures <sha>: --list-captures into $CAP. Sets XCAP to the --exclude-captures pair, or empty on exit 2.
XCAP_ON=1
captures() {
  run validate-handoff-evidence.sh -C "$WT" --list-captures "$STORY" "$1"
  case "$RC" in
    0) cp "$W.out" "$CAP" || die "cannot write $CAP"; XCAP_ON=1; input captures "$CAP" ;;
    2) XCAP_ON=0; rm -f "$CAP"; input gate-log "list-captures exit 2, partitioned without --exclude-captures: $(first_line "$W.err")" ;;
    *) refuse list-captures "validate-handoff-evidence.sh --list-captures exited $RC: $(first_line "$W.err")" "fix the story's capture citations at $SHA12, then re-run gate-transition.sh"; stop_if_refused ;;
  esac
}
xcap() { [ "$XCAP_ON" = 1 ] && printf '%s\n%s\n' --exclude-captures "$CAP"; }

# handoff <check name> <args...>: a validate-handoff-evidence.sh arm. 1 refuses; 2 is recorded, never refuses.
handoff() {
  local name="$1"; shift
  run validate-handoff-evidence.sh -C "$WT" "$@"
  case "$RC" in
    0) ;;
    2) input gate-log "$name exit 2 (nothing checked): $(first_line "$W.err")" ;;
    *) refuse "$name" "validate-handoff-evidence.sh $* exited $RC:
$(grep -E '^(REFUSED|FAIL)' "$W.out" "$W.err" 2> /dev/null | sed -n '1,20p')" "send the dev these REFUSED lines verbatim; once the dev re-hands off, re-run gate-transition.sh" ;;
  esac
  awk '/^(SKIP|WARN|SMOKE NO-SURFACE)/ { print "gate-log: " $0 }' "$W.out" 2> /dev/null >> "$W.inputs"
}

MANIFEST=none; ROUTE=""; NONCE=""; LEADROWS=""; : > "$W.map"
# map <shard dir> <base> [extra args...]: one --map run. MAPRC is its exit; on 0 the map is in $W.map.
map() {
  local sd="$1" b="$2"; shift 2
  set -f
  # shellcheck disable=SC2046
  ( bash "$SELF/partition-review-diff.sh" --map "$WT" "$b" "$SHA" $(xcap) "$@" --shard-dir "$sd" > "$W.out" 2> "$W.err" < /dev/null )
  MAPRC=$?
  set +f
  MAPLINE="$(first_line "$W.out")"; [ -n "$MAPLINE" ] || MAPLINE="$(first_line "$W.err")"
  [ "$MAPRC" = 0 ] && cp "$W.out" "$W.map"
  return 0
}
map_answer() { # <shard dir> -> sets MANIFEST and ROUTE from the last map run
  case "$MAPRC" in
    0) MANIFEST="$1/.manifest"; ROUTE="${ROUTE:-partitioned}"; input shard-dir "$1" ;;
    3) MANIFEST=none; ROUTE="serial $MAPLINE"; : > "$W.map" ;;
    *) MANIFEST=none; ROUTE="refused $MAPLINE"; : > "$W.map"; input gate-log "$MAPLINE" ;;
  esac
}
carried() { # <prior file>
  run validate-carried-findings.sh --list "$1"
  [ "$RC" = 0 ] || { refuse carried-findings "validate-carried-findings.sh --list $1 exited $RC: $(first_line "$W.err")" "repair the pass $((PASS - 1)) review file's findings, then re-run gate-transition.sh"; return; }
  while IFS= read -r l; do [ -n "$l" ] && input carried "$l"; done < "$W.out"
}

# dar_section <file> -> the `## Dev Agent Record` section, to the next level-1 or level-2 heading.
dar_section() { awk '/^## Dev Agent Record([[:space:]]|$)/ { on = 1; next } on && /^##?[[:space:]]/ { exit } on { sub(/\r$/, ""); print }' "$1"; }

write_plan() {
  {
    printf 'story: %s\ngate: %s\npass: %s\nsha: %s\nworktree: %s\nmanifest: %s\nroute: %s\n' \
      "$IDX" "$1" "$PASS" "$SHA" "$WT" "$MANIFEST" "$ROUTE"
    [ -z "$NONCE" ] || printf 'nonce: %s\n' "$NONCE"
    [ -z "$LEADROWS" ] || printf 'lead-rows: %s\n' "$LEADROWS"
    cat "$W.map" "$W.inputs"
  } > "$W.plan" && mv "$W.plan" "$PLAN" || die "cannot write $PLAN"
  printf '%s\n' "$PLAN"
  # Gate 3: the rows the lead owes at this nonce, as gate-run.sh arms printed them, on a last line of their own.
  if [ -n "$LEADROWS" ] && [ "$LEADROWS" != none ]; then
    printf 'lead rows owed at %s: %s -- record each: scripts/ai-dlc/gate-checkpoint.sh --nonce %s record <id> <PASS|FAIL|SKIP> <note; a SKIP cites the path:line of its clause>\n' "$NONCE" "$LEADROWS" "$NONCE"
  elif [ -n "$LEADROWS" ]; then
    printf 'lead rows owed at %s: none\n' "$NONCE"
  fi
  exit 0
}

# g1_after_g3 (header, gate 1 pass M >= 2): RULE A AT GATE 1, after a gate-3 rework. It applies when the story's
# newest g3 plan (g3_newest_any: current or set aside) names a sha that the pass M-1 review's PSHA is an ancestor of or equal
# to, so gate 3 judged on or after gate 1's last review. A gate-1 pass at the very sha gate 3 judged (no new commit)
# is the re-review gate 3 asked for against the gate-1 record, and always runs. A pass M-1 whose verdict is not
# APPROVED is a same-gate re-review, and always runs. Otherwise it asks --gate1-rerun from PSHA: GATE1-SKIP writes a
# `gate: skip` plan with no shard lines, which authorizes no seat, and the lead runs its `next:` gate-2 command;
# GATE1-RERUN or any refusal is recorded and the pass goes on as a re-review below. Returns 0 unless it wrote a plan.
# g3_newest: the story's newest g3 plan (the highest p<K> in $PDIR, compared as a number; a set-aside `.plan.<N>`
# is never one). Sets G3K (0 when none), G3SHA, G3NONCE and G3PLAN (its path).
g3_newest() {
  local p k l v n
  G3K=0; G3SHA=""; G3NONCE=""; G3PLAN=""
  for p in "$PDIR/${IDX}-g3-p"*.plan; do
    [ -f "$p" ] || continue
    k="${p##*-g3-p}"; k="${k%.plan}"
    case "$k" in '' | *[!0-9]* | 0*) continue ;; esac
    [ "$k" -gt "$G3K" ] || continue
    v=""; n=""; while IFS= read -r l; do case "$l" in 'sha: '*) [ -n "$v" ] || v="${l#sha: }" ;; 'nonce: '*) [ -n "$n" ] || n="${l#nonce: }" ;; esac; done < "$p"
    G3K="$k"; G3SHA="$v"; G3NONCE="$n"; G3PLAN="$p"
  done
}
# g3_newest_any: g3_newest, then the set-aside plans (`<plan>.<nonce>`, each naming that nonce itself, so a leftover work file
# is none). The highest pass wins; at one pass the current plan wins, then the highest nonce. A gate-3 re-arm sets its pass's
# plan aside before any check, so a refused one leaves only the aside to say what gate 3 judged. Read by Rule A at gates 1
# and 2; `close` reads g3_newest alone.
g3_newest_any() {
  local p k x l v n ck
  g3_newest; ck="$G3K"
  for p in "$PDIR/${IDX}-g3-p"*.plan.*; do
    [ -f "$p" ] || continue
    k="${p##*/}"; k="${k#"${IDX}-g3-p"}"; x="${k#*.plan.}"; k="${k%%.plan.*}"
    case "$k" in '' | *[!0-9]* | 0*) continue ;; esac
    [ "$k" -gt "$ck" ] && [ "$k" -ge "$G3K" ] || continue
    v=""; n=""; while IFS= read -r l; do case "$l" in 'sha: '*) [ -n "$v" ] || v="${l#sha: }" ;; 'nonce: '*) [ -n "$n" ] || n="${l#nonce: }" ;; esac; done < "$p"
    [ -n "$n" ] && [ "$n" = "$x" ] || continue
    if [ "$k" = "$G3K" ] && ! [[ "$n" > "$G3NONCE" ]]; then continue; fi
    G3K="$k"; G3SHA="$v"; G3NONCE="$n"; G3PLAN="$p"
  done
}
g1_after_g3() {
  local l g3k g3sha
  g3_newest_any; g3k="$G3K"; g3sha="$G3SHA"
  [ "$g3k" -gt 0 ] || return 0
  is_anc "$PSHA" "$g3sha"
  [ "$ANC" = yes ] || { input gate-log "Rule A at gate 1: the g3 plan p$g3k names $g3sha, which does not descend from the pass $((PASS - 1)) reviewed-sha $PSHA (ancestry $ANC); not a gate-3 rework, so the pass is a re-review"; return 0; }
  if [ "$g3sha" = "$SHA" ]; then
    input gate-log "Rule A at gate 1: the frozen sha $SHA12 is the sha the g3 plan p$g3k judged, no new commit: a re-review gate 3 asked for, so it runs"; return 0
  fi
  ( cd "$ROOT" && bash "$SELF/merge-review-shards.sh" --read-verdict "$PRIOR" --gate code-review ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
  case "$RC:$l" in
    "0:VERDICT: "*" verdict=APPROVED") ;;
    *) input gate-log "Rule A at gate 1: the pass $((PASS - 1)) review $PRIOR is not read as APPROVED (merge-review-shards.sh --read-verdict exited $RC: $l), so the pass is a re-review"; return 0 ;;
  esac
  set -f
  # shellcheck disable=SC2046
  bash "$SELF/partition-review-diff.sh" --gate1-rerun "$WT" "$PSHA" "$SHA" $(xcap) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  set +f
  l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
  case "$RC:$l" in
    0:GATE1-SKIP*)
      MANIFEST=none; ROUTE="skip $l"
      input rule-a-base "gate1 $PSHA $PRIOR"
      input next "gate-transition.sh $IDX 2 --pass <next QA pass> -C $WT --base $BASE --sprint $SPRINT --story-file $STORY"
      printf 'gate-transition: Rule A at gate 1 answered %s; after the gate-3 rework gate 1 dispatches no seat. This plan authorizes no seat; the lead runs the next: gate-2 command.\n' "$l" >&2
      write_plan skip ;;
    *) input gate-log "Rule A at gate 1: $l" ;;
  esac
}

# g2_after_g3 (header, gate 2 pass M >= 2): GATE 2 AFTER A GATE-3 REWORK. It applies when the story has a g3 plan and the
# QA pass M-1 file ($PRIOR) reads PASS. It asks partition-review-diff.sh --route-g3 from GO, that file's reviewed-sha,
# through the newest g3 plan's sha (g3_newest_any) to the frozen sha: ROUTE writes a `gate: skip` plan (GATE2-SKIP) with no shard lines,
# which authorizes no seat, and the lead runs its `next:` gate-3 command, never close. FULL, any refusal, a PRIOR that
# is not read as PASS, or no g3 plan is recorded and the pass goes on exactly as without it. Returns 0 unless it wrote a plan.
g2_after_g3() {
  local l
  g3_newest_any
  [ "$G3K" -gt 0 ] || return 0
  ( cd "$ROOT" && bash "$SELF/merge-review-shards.sh" --read-verdict "$PRIOR" --gate qa ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
  case "$RC:$l" in
    "0:VERDICT: "*" verdict=PASS") ;;
    *) input gate-log "Rule A at gate 2: the pass $((PASS - 1)) QA file $PRIOR is not read as PASS (merge-review-shards.sh --read-verdict exited $RC: $l), so the pass is a full validation"; return 0 ;;
  esac
  set -f
  # shellcheck disable=SC2046
  bash "$SELF/partition-review-diff.sh" --route-g3 "$WT" "$GO" "$G3SHA" "$SHA" "$STORY" $(xcap) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  set +f
  l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
  case "$RC:$l" in
    0:ROUTE:*)
      MANIFEST=none; ROUTE="skip GATE2-SKIP: $l"
      input g3-base "gate2 go=$GO g3=$G3SHA p$G3K"
      input next "gate-transition.sh $IDX 3 -C $WT --base $BASE --sprint $SPRINT --story-file $STORY --transcript-dir <transcript dir>"
      printf 'gate-transition: gate 2 answered GATE2-SKIP after the gate-3 rework; gate 2 dispatches no seat. This plan authorizes no seat; the lead runs the next: gate-3 command.\n' >&2
      write_plan skip ;;
    *) input gate-log "Rule A at gate 2: --route-g3 from the QA reviewed-sha ${GO:0:12} through the g3 plan p$G3K: $l; the pass is a full validation" ;;
  esac
}

case "$GATE" in
1)
  n="$(git -C "$WT" rev-list --no-merges --count "${BASE}..${SHA}" 2> /dev/null)" || n=""
  case "$n" in
    '') refuse commit-presence "git cannot read ${BASE}..${SHA12} in $WT" "pass the gate-1 manifest's base as --base" ;;
    0) refuse commit-presence "${BASE}..${SHA12} has no non-merge commit: the dev produced no deliverable" "resume or re-dispatch the dev before gating" ;;
  esac
  stop_if_refused
  handoff handoff-evidence "$STORY" "$BASE" "$SHA"
  handoff handoff-strategy --strategy "$SHA" "$STORY"
  stop_if_refused
  captures "$SHA"
  SD="$WT/docs/reviews/s${SPRINT}/shards/${IDX}-code-review-${SHA12}${SFX}"
  if [ "$PASS" -ge 2 ]; then
    PRIOR="$(prior_file code-review)" || { refuse prior-review "no pass $((PASS - 1)) review file docs/reviews/s${SPRINT}/${IDX}-code-review${PSFX}.md in $WT or $ROOT" "merge pass $((PASS - 1)) before re-reviewing"; stop_if_refused; }
    PSHA="$(reviewed_sha "$PRIOR")" || { refuse prior-review "$PRIOR carries $PSHA" "every column-0 reviewed-sha line of the pass $((PASS - 1)) review (one per shard in a merged review) must name the one full sha it reviewed"; stop_if_refused; }
    input prior "$PRIOR"
    g1_after_g3
    set -f
    # shellcheck disable=SC2046
    ( bash "$SELF/partition-review-diff.sh" --route "$WT" "$PRIOR" "$SHA" $(xcap) > "$W.out" 2> "$W.err" < /dev/null ); RC=$?
    set +f
    if [ "$RC" = 0 ]; then
      MANIFEST=none; ROUTE="record-only $(first_line "$W.out")"
      handoff handoff-evidence "$STORY" "$BASE" "$SHA"
      carried "$PRIOR"; stop_if_refused; write_plan 1
    fi
    set -f
    # shellcheck disable=SC2046
    bash "$SELF/partition-review-diff.sh" --narrow "$WT" "$PRIOR" "$SHA" $(xcap) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
    set +f
    if [ "$RC" = 0 ]; then
      while IFS= read -r l; do input narrow "$l"; done < "$W.out"
      ROUTE=narrowed
      map "$SD" "$PSHA" --narrow-from "$PRIOR"
      if [ "$MAPRC" = 2 ]; then input gate-log "$MAPLINE"; ROUTE=""; map "$SD" "$PSHA"; fi
    else
      map "$SD" "$PSHA"
    fi
    if [ "$MAPRC" = 2 ]; then input gate-log "$MAPLINE"; map "$SD" "$BASE"; fi
    map_answer "$SD"
    handoff handoff-evidence "$STORY" "$BASE" "$SHA"
    carried "$PRIOR"
  else
    map "$SD" "$BASE"
    map_answer "$SD"
  fi
  stop_if_refused
  write_plan 1
  ;;
2)
  captures "$SHA"
  if [ "$PASS" -ge 2 ]; then
    PRIOR="$(prior_file qa-validation)" || { refuse prior-validation "no QA pass $((PASS - 1)) file docs/reviews/s${SPRINT}/${IDX}-qa-validation${PSFX}.md in $WT or $ROOT" "merge QA pass $((PASS - 1)) first"; stop_if_refused; }
    GO="$(reviewed_sha "$PRIOR")" || { refuse prior-validation "$PRIOR carries $GO" "every column-0 reviewed-sha line of the QA pass $((PASS - 1)) file (one per shard in a merged validation) must name the one full go-signal sha it validated"; stop_if_refused; }
    input prior "$PRIOR"
    # RULE A's BASE (header, gate 2): the QA sha, unless the latest gate-1 review is an APPROVED re-review of the rework.
    g1_scan
    G1REM="repair the gate-1 review record of story $G1IDX (a full-range re-review pass names a sha in the frozen history), then re-run gate-transition.sh $IDX 2 --pass $PASS"
    [ "$G1NF" -le 1 ] || { refuse gate1-review "gate-1 review files sit under $G1NF index forms ($G1FORMS) in docs/reviews/s${SPRINT}/ of $WT or $ROOT; ambiguous, refusing to guess which one gate 1 wrote" "keep story $IDX's gate-1 review files under the one index form gate 1 ran under, then re-run gate-transition.sh $IDX 2 --pass $PASS"; stop_if_refused; }
    BASE_A="$GO"; BKIND=qa; BFILE="$PRIOR"; NEXTP='<next gate-1 pass>'
    if [ "$G1P" = 0 ]; then
      input gate-log "Rule A: no gate-1 review file docs/reviews/s${SPRINT}/${G1IDX}-code-review[-p<P>].md in $WT or $ROOT; the base is the QA reviewed-sha"
    else
      NEXTP=$((G1P + 1))
      G1SHA="$(reviewed_sha "$G1F")" || { refuse gate1-review "the latest gate-1 review $G1F carries $G1SHA" "$G1REM"; stop_if_refused; }
      # The lifted Check 1 reader, run from the project root as --record-partition is, so its role files resolve there.
      ( cd "$ROOT" && bash "$SELF/merge-review-shards.sh" --read-verdict "$G1F" --gate code-review ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
      l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
      case "$RC:$l" in
        "0:VERDICT: "*" verdict="*) G1V="${l##* verdict=}" ;;
        *) refuse gate1-review "merge-review-shards.sh --read-verdict $G1F --gate code-review exited $RC: $l" "$G1REM"; stop_if_refused ;;
      esac
      if [ "$G1V" != APPROVED ]; then
        input gate-log "Rule A: the latest gate-1 review $G1F reads verdict=$G1V, not APPROVED, so it does not count; the base is the QA reviewed-sha"
      else
        GOR="$(git -C "$WT" rev-parse -q --verify "${GO}^{commit}" 2> /dev/null)" || { refuse gate1-review "the QA reviewed-sha $GO of $PRIOR names no commit in $WT" "$G1REM"; stop_if_refused; }
        G1R="$(git -C "$WT" rev-parse -q --verify "${G1SHA}^{commit}" 2> /dev/null)" || { refuse gate1-review "the reviewed-sha $G1SHA of $G1F names no commit in $WT" "$G1REM"; stop_if_refused; }
        is_anc "$G1R" "$GOR"; A_G1GO="$ANC"; is_anc "$GOR" "$G1R"; A_GOG1="$ANC"; is_anc "$G1R" "$SHA"; A_G1SHA="$ANC"
        case "$A_G1GO $A_GOG1 $A_G1SHA" in *err*) refuse gate1-review "git merge-base --is-ancestor gave no yes or no over $G1R ($G1F), $GOR ($PRIOR) and $SHA12 in $WT" "$G1REM"; stop_if_refused ;; esac
        if [ "$A_G1GO" = yes ]; then
          input gate-log "Rule A: the latest gate-1 review $G1F is APPROVED at $G1R, the QA reviewed-sha or an ancestor of it, so it predates the rework; the base is the QA reviewed-sha"
        elif [ "$A_GOG1" = yes ] && [ "$A_G1SHA" = yes ]; then
          BASE_A="$G1R"; BKIND=gate1; BFILE="$G1F"
        elif [ "$A_GOG1" = yes ]; then
          refuse gate1-review "the latest gate-1 review $G1F is APPROVED at $G1R, which descends from the QA reviewed-sha $GOR ($PRIOR) but is not an ancestor of the frozen sha $SHA: the reviewed sha is not in the frozen history" "$G1REM"
        else
          refuse gate1-review "the latest gate-1 review $G1F is APPROVED at $G1R and the QA reviewed-sha $GOR ($PRIOR) is neither its ancestor nor its descendant: not ancestor-related; refusing to guess" "$G1REM"
        fi
        stop_if_refused
      fi
    fi
    input rule-a-base "$BKIND $BASE_A $BFILE"
    set -f
    # shellcheck disable=SC2046
    ( bash "$SELF/partition-review-diff.sh" --gate1-rerun "$WT" "$BASE_A" "$SHA" $(xcap) > "$W.out" 2> "$W.err" < /dev/null ); RC=$?
    set +f
    l="$(first_line "$W.out")"; [ -n "$l" ] || l="$(first_line "$W.err")"
    case "$RC:$l" in
      0:GATE1-SKIP*) input gate-log "$l" ;;
      *) input gate-log "Rule A: $l; the delta changes code, so gate 1 re-runs together with this gate 2 on the frozen sha $SHA12"
         G1P2="$NEXTP"; [ "$G1P" != 0 ] || G1P2=1
         ( bash "$SELF/gate-transition.sh" "$G1IDX" 1 --pass "$G1P2" -C "$WT" --base "$BASE" --sprint "$SPRINT" --story-file "$STORY" > "$W.out" 2> "$W.err" < /dev/null ); RC=$?
         if [ "$RC" = 0 ]; then
           input gate1-plan "$(first_line "$W.out")"
         else
           refuse gate1-together "the gate-1 transition that runs with this gate 2 (gate-transition.sh $G1IDX 1 --pass $G1P2) exited $RC: $(grep -m1 -E 'REFUSED|gate-transition:' "$W.err" 2> /dev/null)" "fix what that gate-1 refusal names, then re-run gate-transition.sh $IDX 2 --pass $PASS"
           stop_if_refused
         fi ;;
    esac
  fi
  # The DAR-fold preflight, verified: the canonical sprint-branch story's Dev Agent Record is
  # non-empty and equal to the story branch's at the go-signal sha. Nothing is copied here.
  if [ ! -f "$ROOT/$STORY" ]; then
    refuse dar-fold "the canonical story $ROOT/$STORY does not exist" "copy the story branch's Dev Agent Record into the canonical sprint-branch story file, then re-run gate-transition.sh"
  elif ! git -C "$WT" show "${SHA}:${STORY}" > "$W.story" 2> /dev/null; then
    refuse dar-fold "$STORY is not committed at $SHA12 in $WT" "commit the story file on the story branch"
  else
    dar_section "$ROOT/$STORY" > "$W.dar1"; dar_section "$W.story" > "$W.dar2"
    if ! ( grep -q '[^[:space:]]' "$W.dar1" ); then
      refuse dar-fold "the canonical $STORY has an empty or absent Dev Agent Record" "copy the story branch's Dev Agent Record into the canonical sprint-branch story file, then re-run gate-transition.sh"
    elif ! ( cmp -s "$W.dar1" "$W.dar2" ); then
      refuse dar-fold "the canonical $STORY Dev Agent Record differs from the story branch's at $SHA12 (stale)" "copy the story branch's Dev Agent Record into the canonical sprint-branch story file, then re-run gate-transition.sh"
    fi
  fi
  handoff handoff-gate2 --gate2 "$STORY" "$BASE" "$SHA"
  handoff handoff-smoke --smoke "$STORY" "$BASE" "$SHA"
  stop_if_refused
  [ "$PASS" -lt 2 ] || g2_after_g3
  if [ "$PASS" -ge 2 ]; then
    set -f
    # shellcheck disable=SC2046
    ( bash "$SELF/partition-review-diff.sh" --route "$WT" "$PRIOR" "$SHA" $(xcap) > "$W.out" 2> "$W.err" < /dev/null ); RC=$?
    set +f
    if [ "$RC" = 0 ]; then
      MANIFEST=none; ROUTE="record-only $(first_line "$W.out")"
      carried "$PRIOR"; stop_if_refused; write_plan 2
    fi
  fi
  SD="$WT/docs/reviews/s${SPRINT}/shards/${IDX}-qa-validation-${SHA12}${SFX}"
  map "$SD" "$BASE"
  map_answer "$SD"
  if [ "$MAPRC" = 0 ]; then
    # After --map and before any QA seat: it trusts the manifest only while no seat has touched it.
    ( cd "$ROOT" && exec bash "$SELF/merge-review-shards.sh" --record-partition "$SD" ) > "$W.out" 2> "$W.err" < /dev/null \
      || refuse record-partition "merge-review-shards.sh --record-partition $SD failed: $(grep -m1 -E 'REFUSED|refuse' "$W.err" "$W.out" 2> /dev/null)" "run gate-transition.sh from the lead checkout, with the worktree added from it"
  fi
  [ "$PASS" -lt 2 ] || carried "$PRIOR"
  stop_if_refused
  write_plan 2
  ;;
3)
  # THE FREEZE (header, gate 3), before the first arm: one read-only question to the persist's own freeze.
  ( cd "$ROOT" && ( bash "$SELF/merge-review-shards.sh" --freeze-story "$SPRINT" "$IDX" "$WT" ) ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  l="$(first_line "$W.out")"
  case "$RC:$l" in
    0:FREEZE-HELD*) r="$(sed -n '2p' "$W.out")"; case "$r" in "note: "*) input gate-log "$r" ;; esac ;;
    3:FREEZE-UNPINNED*) input gate-log "$l: the gate-2 freeze was not checked" ;;
    1:FREEZE-VOID:* | 1:FREEZE-DEFERRED:*) r="$(sed -n '2p' "$W.out")"; refuse freeze "$l" "${r#remedy: }" ;;
    *) refuse freeze "merge-review-shards.sh --freeze-story $SPRINT $IDX $WT could not run (exit $RC): $(tail_of)" "repair what it names, then re-run gate-transition.sh $IDX 3" ;;
  esac
  stop_if_refused
  # Each arm runs from the project root, as the lead runs it there.
  arm() { # <check id> <sibling> <args...>
    local id="$1" s="$2"; shift 2
    ( cd "$ROOT" && exec bash "$SELF/$s" "$@" ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
    [ "$RC" = 0 ] || refuse "check-$id" "$s $* exited $RC:
$(tail_of)" "take Check $id through gate-validation.md Gate Failure now, while no adjudicator runs; then re-run gate-transition.sh $IDX 3"
  }
  # The rows of gates/implementation-g3.arms (2a, 2c, 4, 5, 7, 16, 19m, 25, H2) run in gate-run.sh below; this block
  # holds only what no one row carries: the script of 2t, the script halves of 5 and 22, and 17.
  arm 2 verdict.sh validate-suppression-lifetime --escalations docs/escalations/pending.md
  arm 5 sprint-status.sh check-stories
  arm 5 sprint-status.sh derive-stories --check
  # Check 5's derive half on the frozen worktree, the gated story only (row 5 is its check-stories half). Exit 5:
  # the story's entry is absent from the story worktree and present on the lead checkout (a story added mid-sprint):
  # SKIP reason=story-absent, recorded on a gate-log line; the unfiltered arms above compared it there. An entry
  # absent from both trees is exit 3, a refusal.
  ( cd "$ROOT" && exec bash "$SELF/sprint-status.sh" derive-stories --check --root "$WT" --sprint "$SPRINT" --story "$STORY" --lead-root "$ROOT" ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  if [ "$RC" = 5 ]; then
    input gate-log "Check 5 derive-stories --check --story ${STORY##*/}: SKIP reason=story-absent (entry absent from the story worktree $WT)"
  elif [ "$RC" != 0 ]; then refuse check-5 "sprint-status.sh derive-stories --check --root $WT --story ${STORY##*/} exited $RC:
$(tail_of)" "repair the story's status in the story worktree $WT (its story file and both sprint-status.yaml copies), commit it, then re-run gate-transition.sh $IDX 3 at the new sha"
  fi
  SLOT="_bmad-output/planning-artifacts/s${SPRINT}"
  for os in "$ROOT/$SLOT"/bug-fix-oneshot-*.md; do
    [ -f "$os" ] || continue
    slug="${os##*/bug-fix-oneshot-}"; slug="${slug%.md}"
    arm 17 validate-spawn-ledger.sh --fold-architect "$SLOT/fold-architecture-${slug}.md" "$SLOT/bug-fix-oneshot-${slug}.md" --ledger _bmad-output/spawn-ledger.jsonl --route .claude/skills/ai-dlc/steps/route-fresh-start.md
    if ( grep -qE "^[[:space:]]*artifact:[[:space:]]*['\"]?([^[:space:]'\"]*/)?${STORY##*/}['\"]?[[:space:]]*$" "$os" ); then
      arm 17 validate-provenance-block.sh "$STORY" --require-skill bmad-review
    fi
  done
  if [ -f "$ROOT/$SLOT/bug-fix-oneshot.md" ]; then
    arm 17 validate-spawn-ledger.sh --fold-architect "$SLOT/fold-architecture.md" "$SLOT/bug-fix-oneshot.md" --ledger _bmad-output/spawn-ledger.jsonl --route .claude/skills/ai-dlc/steps/route-fresh-start.md
  fi
  # Check 22 exit codes (validate-spawn-ledger.sh header "3  NOTHING WAS COMPARED"; gate-validation.md "Exit 3, PRE-LEDGER"):
  # 3 is NOT a FAIL -- nothing was compared, and the lead falls back to the gate log's spawn table. Two causes, each
  # with its own first output line: `PRE-LEDGER: ...` (no row of this sprint) and `NO ROLE-BOUND ROWS: EXAMINED
  # NOTHING ...` (rows exist, none judged). The script's own first line is recorded, plus its COUNTS: line if any.
  # Recorded as an input, never a clean pass and never a refusal.
  # --escalations docs/escalations/pending.md is passed when that file exists. Exit 4 (RECORDED: every violation is
  # named by a current-sprint OVERRIDDEN entry) records `gate-log: Check 22 exit 4 ...` and one `check22-waiver:
  # <header>` per distinct header of its VIOLATION lines, and the gate goes on to the adjudicator; `close` then
  # refuses unless row 22 reads WAIVED or the verdict's check 22r is FAIL_WAIVED with a waiver_id in that set. Exit 1 refuses, naming the
  # unnamed keys; any other non-zero exit refuses, as Check 16's does.
  # ROW 22 (the script half; 22r is the adjudicator's judgment row). This one validator run decides it, and gate 3
  # records it in the ledger once gate-run.sh has minted the nonce: exit 0 `22 PASS`; exit 3 `22 SKIP reason=pre-ledger`;
  # exit 4 `22 WAIVED <header>` when EVERY header is STANDING (c22_standing), else `22 SKIP reason=new-waiver`. Each
  # exit-4 header is recorded as `check22-waiver: <header> digest=<c22_digest>` (the bare header when no digest
  # resolves, which is never standing). It is not an arms-file row: gate-run.sh runs one argv per row and classifies
  # its output, while this run also feeds the exit-1 refusal's remedy, the plan's check22-waiver lines, and a join
  # over this sprint's plan directory, which gate-run.sh does not read.
  # c22_digest <header>: THE one extent and normalisation of a Check 22 waiver entry. The extent is
  # validate-spawn-ledger.sh's --escalations grammar: in docs/escalations/pending.md, the `## ` or `### ` line whose
  # text after that prefix, trailing whitespace stripped, equals <header>, through the line before the next `## ` or
  # `### ` line, or the end of the file. Normalised: each line's trailing whitespace (a CR included) stripped, the
  # trailing empty lines dropped. Printed as `git hash-object --stdin` of those lines; nothing when the file is absent
  # or the header heads no entry or more than one.
  c22_digest() {
    local b
    [ -f "$ROOT/docs/escalations/pending.md" ] || return 0
    b="$(C22_HDR="$1" LC_ALL=C awk '
      BEGIN { h = ENVIRON["C22_HDR"] }
      /^#{2,3} / { k = $0; if (!sub(/^### /, "", k)) sub(/^## /, "", k); sub(/[[:space:]]+$/, "", k)
                   on = (k == h); if (on) { n++; nl = 0; last = 0 } }
      on { l = $0; sub(/[[:space:]]+$/, "", l); line[++nl] = l; if (l != "") last = nl }
      END { if (n == 1) for (i = 1; i <= last; i++) print line[i] }' "$ROOT/docs/escalations/pending.md")" || return 0
    [ -n "$b" ] || return 0
    printf '%s\n' "$b" | git hash-object --stdin 2> /dev/null
  }
  # c22_standing <header> <digest>: 0 when a gate-3 plan of this sprint already on disk (a `.plan`, or a set-aside
  # `.plan.<nonce>`) records `check22-waiver: <header> digest=<digest>` and a close plan of this sprint
  # (`<idx>-gclose-p<M>.plan`) carries that plan's nonce: a gate 3 that never closed confers no standing.
  c22_standing() {
    local h="$1" d="$2" p n l hit c
    [ -n "$d" ] || return 1
    for p in "$PDIR"/*-g3-p*.plan "$PDIR"/*-g3-p*.plan.implementation-*; do
      [ -f "$p" ] || continue
      n=""; hit=0
      while IFS= read -r l; do
        l="${l%"${l##*[![:space:]]}"}"
        case "$l" in
          'nonce: '*) [ -n "$n" ] || n="${l#nonce: }" ;;
          "check22-waiver: $h digest=$d") hit=1 ;;
        esac
      done < "$p"
      [ "$hit" = 1 ] && [ -n "$n" ] || continue
      for c in "$PDIR"/*-gclose-p*.plan; do
        [ -f "$c" ] && ( grep -qxF "nonce: $n" "$c" ) && return 0
      done
    done
    return 1
  }
  ESCF=""; [ ! -f "$ROOT/docs/escalations/pending.md" ] || ESCF=docs/escalations/pending.md
  ( cd "$ROOT" && exec bash "$SELF/validate-spawn-ledger.sh" --ledger _bmad-output/spawn-ledger.jsonl --sprint "$SPRINT" --probe _bmad-output/subagent-context.jsonl --settings .claude/settings.json ${ESCF:+--escalations "$ESCF"} ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  CL="$(grep -m1 '^COUNTS:' "$W.out")" || CL=""
  C22H=""; C22U=""; C22R=""
  if [ "$RC" = 1 ] || [ "$RC" = 4 ]; then
    while IFS= read -r l; do
      case "$l" in
        "RECORDED: "*) [ -n "$C22R" ] || C22R="$l" ;;
        "VIOLATION	"*"	-") l="${l#VIOLATION	}"; C22U="${C22U} ${l%%	*}" ;;
        "VIOLATION	"*) l="${l#VIOLATION	*	*	}"
           case "${C22H}" in *"
${l}
"*) ;; *) C22H="${C22H:-
}${l}
" ;; esac ;;
      esac
    done < "$W.out"
  fi
  C22U="${C22U# }"; [ -n "$C22U" ] || C22U="the tool_use_id of each violation the FAIL lines above print"
  C22RES=""; C22NOTE=""
  case "$RC" in
    0) C22RES=PASS; C22NOTE="validate-spawn-ledger.sh --sprint $SPRINT exit 0" ;;
    3) input gate-log "Check 22 exit 3: $(first_line "$W.out")"; [ -z "$CL" ] || input gate-log "Check 22 $CL"
       C22RES=SKIP; C22NOTE="reason=pre-ledger $(first_line "$W.out")" ;;
    4) if [ -z "$C22R" ] || [ -z "$C22H" ]; then
         refuse check-22 "validate-spawn-ledger.sh --sprint $SPRINT exited 4 and printed no RECORDED line or no named VIOLATION header:
$(tail_of)" "repair the validator install, then re-run gate-transition.sh $IDX 3"
       else
         input gate-log "Check 22 exit 4: $C22R"; [ -z "$CL" ] || input gate-log "Check 22 $CL"
         C22ST=1; C22W=""; C22N=""
         while IFS= read -r l; do
           [ -n "$l" ] || continue
           C22D="$(c22_digest "$l")"
           input check22-waiver "$l${C22D:+ digest=$C22D}"
           if c22_standing "$l" "$C22D"; then C22W="${C22W:+$C22W ; }$l"; else C22ST=0; C22N="${C22N:+$C22N ; }$l"; fi
         done <<EOF
$C22H
EOF
         if [ "$C22ST" = 1 ]; then
           C22RES=WAIVED; C22NOTE="$C22W"
           input gate-log "Check 22 WAIVED: every header is standing (an earlier closed gate 3 of sprint $SPRINT recorded it with the same entry digest): $C22W"
         else
           C22RES=SKIP; C22NOTE="reason=new-waiver $C22N"
         fi
       fi ;;
    1) refuse check-22 "validate-spawn-ledger.sh --sprint $SPRINT exited 1:
$(tail_of)" "write a current-sprint OVERRIDDEN entry naming ${C22U} in docs/escalations/pending.md per gate-validation.md Check 22's four arms (or, for cite/shard/cover, re-dispatch with \`remediates:\`), then re-run gate-transition.sh $IDX 3" ;;
    *) refuse check-22 "validate-spawn-ledger.sh --sprint $SPRINT exited $RC:
$(tail_of)" "repair what the validator names, then re-run gate-transition.sh $IDX 3" ;;
  esac
  stop_if_refused
  # gate-run.sh arms runs the arms file's script rows, mints the nonce, runs `open`, records the ledger rows and
  # writes the adjudicator worklist; it is the only place gate 3 mints a nonce. --review is Check 19m's input: the
  # story's latest gate-1 review as g1_scan resolves it, `none` when there is none, `multi-index` when files sit
  # under more than one index form (19m SKIPs both; Check 19 itself is Gate 2 only and SKIPS here).
  g1_scan
  G3REV="$G1F"; [ "$G1P" != 0 ] || G3REV=none; [ "$G1NF" -le 1 ] || G3REV=multi-index
  ( cd "$ROOT" && exec bash "$SELF/gate-run.sh" arms --gate implementation-g3 --sprint "$SPRINT" --step implementation.md --story "$STORY" --base "$BASE" --sha "$SHA" --worktree "$WT" --review "$G3REV" --transcript-dir "$TDIR" --root "$ROOT" ) > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  case "$RC" in
    0) ;;
    # Check 16's repair (the stub audit) commits code or test text in $WT after the gate-2 pin: the re-run's own freeze decides
    # whether that voids it. Every other check keeps gate-run.sh's remedy.
    1) while IFS= read -r l; do case "$l" in
         "REMEDY 16 "*) refuse check-16 "gate-run.sh arms: $(grep -m1 "^GATE-RESULT 16 " "$W.out")" "take Check 16 through gate-validation.md Gate Failure now, while no adjudicator runs; commit its repair in $WT, then re-run gate-transition.sh $IDX 3: the freeze decides whether the gate-2 pin still holds, and on REFUSED freeze re-pin gate 2 as that refusal says" ;;
         "REMEDY "*) l="${l#REMEDY }"; refuse "check-${l%% *}" "gate-run.sh arms: $(grep -m1 "^GATE-RESULT ${l%% *} " "$W.out")" "${l#* }; then re-run gate-transition.sh $IDX 3" ;;
       esac; done < "$W.out"
       [ "$NREF" -gt 0 ] || refuse gate-run "gate-run.sh arms exited 1: $(tail_of)" "re-run gate-transition.sh $IDX 3"
       stop_if_refused ;;
    *) refuse gate-run "gate-run.sh arms exited $RC: $(tail_of)" "repair the named input, then re-run gate-transition.sh $IDX 3"; stop_if_refused ;;
  esac
  NONCE="$(sed -n 's/^GATE-RUN implementation-g3 arms [A-Z]* nonce=\([^ ]*\) .*/\1/p' "$W.out")"
  [ -n "$NONCE" ] || { refuse gate-run "gate-run.sh arms exited 0 and printed no nonce" "re-run gate-transition.sh $IDX 3"; stop_if_refused; }
  # Row 22's result, decided above, goes into the ledger gate-run.sh just opened.
  ( bash "$SELF/gate-checkpoint.sh" --root "$ROOT" --nonce "$NONCE" record 22 "$C22RES" "$C22NOTE" > /dev/null 2> "$W.err" < /dev/null ) \
    || { refuse check-22 "gate-checkpoint.sh record 22 $C22RES at nonce $NONCE failed: $(first_line "$W.err")" "repair the ledger directory, then re-run gate-transition.sh $IDX 3"; stop_if_refused; }
  LRSEEN=0
  while IFS= read -r l; do
    case "$l" in
      "LEAD-ROWS: "*) LEADROWS="${l#LEAD-ROWS: }"; LRSEEN=1 ;;
      "ADJUDICATE "*) input worklist "$(printf '%s' "$l" | sed 's/^ADJUDICATE \([^ ]*\) .*/\1/')" ;;
      "GATE-RESULT 25 PASS "*) input steering-count "$(printf '%s' "$l" | sed 's/^GATE-RESULT 25 PASS examined=[^ ]* evidence=[^ ]* //')" ;;
      "GATE-RESULT 25 SKIP "*) input gate-log "Check 25 SKIP: no transcript" ;;
      "GATE-RESULT 16 SKIP "*) input gate-log "Check 16 audited nothing (exit 4): no in-scope hot-path file in ${BASE}..${SHA12}" ;;
      "GATE-RESULT 8 SKIP "*|"GATE-RESULT 10 SKIP "*) input gate-log "$(printf '%s' "$l" | sed 's/^GATE-RESULT \([0-9]*\) SKIP examined=[^ ]* evidence=[^ ]* /Check \1 SKIP: /')" ;;
      "GATE-RESULT H2 PASS "*) input h2 "$(printf '%s' "$l" | sed 's/^GATE-RESULT H2 PASS examined=[^ ]* evidence=[^ ]* //')" ;;
    esac
  done < "$W.out"
  # The lead's rows come only from gate-run.sh's LEAD-ROWS line (the list close demands); never a plan without it.
  [ "$LRSEEN" = 1 ] && [ -n "$LEADROWS" ] || die "gate-run.sh printed no LEAD-ROWS line at nonce $NONCE; no plan stands at $PLAN"
  MANIFEST=none; ROUTE="gate3 adjudicator"
  write_plan 3
  ;;
close)
  # The nonce and the plan whose Check 22 record is read are the newest g3 plan's (the highest pass by number).
  g3_newest; NONCE="$G3NONCE"; NPLAN=""; [ -z "$NONCE" ] || NPLAN="$G3PLAN"
  if [ -z "$NONCE" ]; then
    slug="$(printf '%s' "$IDX" | sed -e 's/[[:punct:]]*$//' | tr 'A-Z.-' 'a-zxx')"
    for v in "$STATE_DIR"/gate-adjudication/implementation-*.verdict.json; do
      [ -f "$v" ] || continue
      ( grep -qE "\"gate_series_id\"[[:space:]]*:[[:space:]]*\"implementation-story${slug}-s${SPRINT}-" "$v" ) || continue
      n="${v##*/}"; NONCE="${n%.verdict.json}"
    done
  fi
  # The sprint-scoped fallback: a multi-story or storyless gate 3 carries the series id
  # `implementation-s<N>-<TS>`, no slug, and writes no g3 plan. Matched exactly, so a slugged or
  # other-sprint id is never taken. RESIDUAL: the verdict schema names no story (its fields are the
  # envelope and per-check rows), so this cannot bind the gate to THIS story; the 26 PASS row below
  # still binds it to a gate 3 that passed, and the plan records that it rests on a sprint gate.
  if [ -z "$NONCE" ]; then
    for v in "$STATE_DIR"/gate-adjudication/implementation-*.verdict.json; do
      [ -f "$v" ] || continue
      ( grep -qE "\"gate_series_id\"[[:space:]]*:[[:space:]]*\"implementation-s${SPRINT}-[0-9]{8}T[0-9]{6}Z\"" "$v" ) || continue
      n="${v##*/}"; NONCE="${n%.verdict.json}"
    done
    [ -z "$NONCE" ] || input gate3-scope "sprint-scoped gate 3 (implementation-s${SPRINT}-<TS>, no story slug): its verdict names no story, so this close cannot bind to story $IDX"
  fi
  if [ -z "$NONCE" ]; then
    refuse close "no gate-3 plan and no gate-adjudication verdict for story $IDX in sprint $SPRINT names a nonce" "run gate-transition.sh $IDX 3 and pass gate 3"; stop_if_refused
  fi
  bash "$SELF/gate-checkpoint.sh" --nonce "$NONCE" list > "$W.out" 2> "$W.err" < /dev/null; RC=$?
  if [ "$RC" != 0 ] || ! grep -q '[^[:space:]]' "$W.out"; then
    refuse close "no gate-3 ledger for nonce $NONCE in this checkout (ledgers are checkout-local)" "close from the checkout that ran gate 3, or re-run gate 3"
  elif ! ( awk -F'\t' '$1 == "26" && $2 == "PASS" { f = 1 } END { exit !f }' "$W.out" ); then
    refuse close "the gate-3 ledger for nonce $NONCE has no '26 PASS' row" "gate 3 has not passed; finish it through Check 26"
  fi
  C22L="$(awk -F'\t' '$1 == "22" { r = $2 } END { print r }' "$W.out")" || C22L=""
  stop_if_refused
  # A gate 3 that recorded `Check 22 exit 4` closes only on a verdict whose check 22r (check 22 on a verdict written
  # before the split) is FAIL_WAIVED with a waiver_id (trailing whitespace stripped) among that plan's
  # `check22-waiver:` headers (a ` digest=<id>` suffix dropped); never on a PASS. When the ledger's row 22 reads
  # WAIVED, the waiver was standing and decided by script at gate 3: close does not ask for it again, and 22r's
  # own verdict is validate-gate-adjudication.sh's (gate-run.sh close) to judge.
  C22X=0; C22H=""
  if [ -n "$NPLAN" ]; then
    while IFS= read -r l; do
      case "$l" in
        'gate-log: Check 22 exit 4'*) C22X=1 ;;
        'check22-waiver: '*) l="${l#check22-waiver: }"; l="${l%"${l##*[![:space:]]}"}"
           case "$l" in *' digest='*) l="${l% digest=*}" ;; esac
           C22H="${C22H}
${l}
" ;;
      esac
    done < "$NPLAN"
  fi
  if [ "$C22X" = 1 ] && [ "$C22L" = WAIVED ]; then
    input check22 "row 22 WAIVED in the gate-3 ledger for nonce $NONCE: a standing waiver, decided by script"
  elif [ "$C22X" = 1 ]; then
    VF="$STATE_DIR/gate-adjudication/${NONCE}.verdict.json"
    C22V="$(jq -r '[.verdicts[]? | select((.check_id | tostring) == "22r")] as $r | (if ($r | length) > 0 then $r else [.verdicts[]? | select((.check_id | tostring) == "22")] end) | if length == 1 then (.[0].verdict // "" | tostring) + "\t" + (.[0].waiver_id // "" | tostring | sub("[[:space:]]+$"; "")) else "" end' "$VF" 2> /dev/null)" || C22V=""
    C22W="${C22V#*	}"
    if [ "${C22V%%	*}" != FAIL_WAIVED ] || [ -z "$C22W" ]; then
      refuse close "gate 3 recorded Check 22 exit 4 ($NPLAN), and $VF does not carry one check 22r verdict FAIL_WAIVED with a waiver_id (read: '${C22V:-none}')" "record check 22r FAIL_WAIVED with waiver_id set to the naming entry's header, then re-run gate-transition.sh $IDX close"
    else
      case "$C22H" in
        *"
${C22W}
"*) ;;
        *) refuse close "check 22r is FAIL_WAIVED with waiver_id '$C22W', which is not a header gate 3 recorded as naming the violations ($NPLAN check22-waiver lines)" "set waiver_id to one of the recorded check22-waiver headers, then re-run gate-transition.sh $IDX close" ;;
      esac
    fi
  fi
  stop_if_refused
  MANIFEST=none; ROUTE="close 26 PASS"
  ( write_plan close ) || exit "$?"
  # After the close plan, the gate-3 command for every story of the sprint whose gates 1 and 2 have both passed
  # (merge-review-shards.sh, header NEXT-GATE3); only its `next:` lines are printed, and its exit is never this one.
  # With this close's own --transcript-dir the first of them is started instead (merge-review-shards.sh, header
  # PERSIST-START): its GATE3-STARTED, GATE3-REFUSED or GATE3-QUEUED line and the remaining `next:` lines print.
  if [ -n "$TDIR" ]; then
    ( cd "$ROOT" && bash "$SELF/merge-review-shards.sh" --next-gate3 "$SPRINT" --transcript-dir "$TDIR" ) 2> /dev/null < /dev/null || true
  else
    ( cd "$ROOT" && bash "$SELF/merge-review-shards.sh" --next-gate3 "$SPRINT" ) 2> /dev/null < /dev/null | grep '^next: '
  fi
  exit 0
  ;;
esac
}

[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
gtr_main "$@"
