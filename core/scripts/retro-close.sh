#!/usr/bin/env bash
# retro-close.sh <subcommand> ... -- the retro step's mutations and close, one program.
#
#   merge <pr>                       7a: merge the retro PR, then read its state from GitHub
#   land                             7a-post: land on the merged trunk; a dirty hook-written file the checkout
#                                    would replace is set aside and restored (see LAND HOOK DIRT)
#   archive-backlog <ids-file>       4a: move the listed carry-over entries to the archive, byte-verified
#   archive-escalations <ids-file>   4a: move the listed escalation entries to the archive, byte-verified
#   sprint-close <N> <evidence>      4a: close the sprint-status envelope (sprint-status.sh close)
#   falsifiers <N>                   4a: run each open deferral's Falsifier line; see cmd_falsifiers
#   anchor <N>                       5b: re-seed the audit-anchors header, append the PENDING entry, prune to 3
#   commit <N>                       6a: one commit of every tracked change, every DURABLE pipeline path and the
#                                    retro, review and escalation documents
#   finish <N> <pr> [--commentary-file <f>]
#                                    after 7a merged and `land` succeeded: operator-commentary amendment, retro
#                                    scratch removal, gate-log / compaction-log / gate-adjudication rotation,
#                                    audit-anchor SHA backfill, terminal snapshot, then ONE push of main
#   blocked                          6b: after `git push -u origin HEAD` exited non-zero, decide from the pre-push
#                                    hook's refusal record: re-push once, or pause
#
# THE PUSH DECISION (blocked, and finish when its push exits non-zero) reads the pre-push hook's refusal record for
# HEAD through the shared parser ai-dlc-prepush-refusal.sh, located under <root>/.claude/hooks/ then
# <root>/core/hooks/, never the push's output text. The newest line for HEAD BLOCKED, or its newest two REFUSED:
# paused-refused. One REFUSED: repush, the pause flag untouched and the answered line written to
# <git common dir>/ai-dlc-retro-repush; when that file already holds the same line, the re-push failed before the hook
# ran (git reaches the remote first) and wrote no verdict: paused-no-verdict. GREEN, no line for HEAD, no record
# file, or an unreadable record or parser: paused-no-verdict. Both paused outcomes touch
# <root>/_bmad-output/pipeline-paused.flag, the path the Stop guard reads, whatever AI_DLC_STATE_DIR says.
#
# <ids-file>: one id per line; an entry moves when its heading line (backlog: `##` or `###`; escalations: `##`)
# carries the id as a whole token. A listed id already a heading in the archive reads as already archived; an id
# that is neither live nor archived refuses the call (exit 2, ids named, nothing written). See archive_entries.
#
# BOUNDARY RECORDS it writes (the ones the prose wrote before it):
#   finish: snapshot `## Pipeline Position` current_step_file=retro.md and last_completed_step_file=
#           'retro.md (sprint <N> closed — retro PR merged, records rotated)', routing-record keys dropped
#           (snapshot-update.sh); gate-log.md -> s<N>/gate-log-archive.md with a fresh `# Gate Log` header;
#           compaction-log.md -> s<N>/compaction-log-archive.md; gate-adjudication verdicts rotated
#           (rotate-gate-adjudication.sh --apply); audit-anchors.md sha backfilled.
#   sprint-close: the sprint-status envelope and `sprint_<N>_housekeeping:` block (sprint-status.sh close).
#   anchor: the audit-anchors.md entry and its archive.
# It writes NO gate-log entry and no GATE_METRIC row: Check 12 writes the gate entry.
#
# exit: 0 done; 2 a refusal that wrote nothing further (a HARD_BLOCK line names it); 3 a no-loss check or a
#       sibling program failed, or the pause flag could not be touched; 64 bad usage.
#       The push decision: 4 repush (blocked: push once more, then run blocked again; finish: re-run finish once);
#       5 paused-refused (finish only; blocked exits 0 there); 6 paused-no-verdict. merge and land exit 1 on refusal.
#       falsifiers: 1 a MALFORMED Falsifier line; 2 neither file exists; 3 a sibling is missing or a reader
#       (the backlog or the escalation one) refused.
# Locates siblings beside itself; works from core/scripts/ and scripts/ai-dlc/. Resolves the repository root by walking
# up for a marker and runs there from any working directory; the state directory is its _bmad-output; a relative
# file argument (ids file, commentary file) is read against the caller's directory.
# Loadable: sourced, it defines rc_main and runs nothing. rc_main sets its EXIT trap in the process that runs it,
# so a source-and-call outside a subshell (inproc_run's) replaces the caller's trap and ends the caller on exit.

rc_main() {
# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. Inline on purpose: a shared lib cannot fix this, because locating the lib is the
# same unsolved problem. core/fixtures/validator-path-resolution asserts the layouts agree.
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
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "retro-close: cannot resolve the project root from ${AI_DLC_SELF_DIR}; set AI_DLC_PROJECT_ROOT" >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------
RC_HERE="${BASH_SOURCE[0]:-$0}"
RC_DIR="$AI_DLC_SELF_DIR"
RC_CALLER_PWD="$(pwd)"
cd "$AI_DLC_ROOT" || exit 2
SD="_bmad-output"
# rc_abs <path>: a relative path argument names a file under the caller's directory, not the repository root.
rc_abs() { case "$1" in ''|/*) printf '%s' "$1" ;; *) printf '%s/%s' "$RC_CALLER_PWD" "$1" ;; esac; }
IA="$SD/implementation-artifacts"

rc_die() { echo "retro-close: $*" >&2; exit "${RC_EXIT:-2}"; }

# retro 7a: merge the retro PR, then read its state from GitHub
cmd_merge() {
  local pr="$1" MERGE_RC PR_STATE rn=""
  # This sprint's checkpoint decision to route here: refused while it is open. A retro with none starts no child for this.
  if grep -q 'ROUTE retro S[0-9]' docs/escalations/pending.md 2>/dev/null; then
    rn="$(LC_ALL=C awk '{ l = $0; gsub(/[*`]/, "", l) } l ~ /^[ \t-]*sprint_id[ \t]*:/ { sub(/^[^:]*:/, "", l); gsub(/[^0-9]/, "", l); print l; exit }' "$SD/pipeline-snapshot.md" 2>/dev/null)"
    [ -n "$rn" ] || { echo "MERGE: HARD_BLOCK sprint — $SD/pipeline-snapshot.md names no sprint_id, so this sprint's checkpoint decision cannot be found; nothing was merged"; return 1; }
  fi
  if [ -n "$rn" ] && grep -qE "ROUTE retro S$rn([^0-9A-Za-z_-]|\$)" docs/escalations/pending.md; then
    ( bash "$RC_DIR/deploy-validate-run.sh" routed "$rn" ) || { echo "MERGE: HARD_BLOCK checkpoint — sprint $rn's checkpoint decision is open; nothing was merged"; return 1; }
  fi
  gh pr merge "$pr" --squash --delete-branch; MERGE_RC=$?
  PR_STATE="$(gh pr view "$pr" --json state --jq .state)" || PR_STATE=""
  if [ "$PR_STATE" = MERGED ] && [ "$MERGE_RC" = 0 ]; then
    echo "MERGE: merged"
  elif [ "$PR_STATE" = MERGED ]; then
    echo "MERGE: merged — gh's local cleanup failed; 7a-post lands explicitly"
  else
    echo "MERGE: HARD_BLOCK failed — ${PR_STATE:-state unreadable}"
    return 1
  fi
}

# LAND HOOK DIRT. The session's hooks append to their logs and rewrite the snapshot under the state directory
# while land runs, so `git checkout main` refuses on a dirty hook file it must replace. D is the dirty tracked
# paths whose blob differs between HEAD and main or origin/main (only those block the checkout or the
# fast-forward). When every path in D is a hook-written file (an entry of pipeline-state-paths.json whose
# producer is under core/hooks/), each is copied to <git common dir>/ai-dlc-land-hook-dirt/<utc stamp>-<pid>/
# and reset to HEAD; any other path in D, a file main changed whose HEAD blob is not a byte prefix of the working
# copy, or a partition that cannot be read, leaves today's refusal unchanged. A path enters the restore list only
# once its reset succeeded.
# Right before the checkout each file must still be HEAD's blob, else a hook wrote meanwhile and land refuses.
# lh_restore runs on every exit after the first reset (explicitly, and from the EXIT/INT/TERM/HUP traps): main's
# blob equal to HEAD's restores the working copy verbatim; HEAD's blob opening the working copy appends the rest
# to main's copy; otherwise main's version stays and the saved copy is named. Bytes a hook wrote after the reset
# are appended back. One LAND-HOOK-DIRT: line lists every path and how it was restored.
LH_DIR=""; LH_PATHS=""; LH_DONE=1; LH_GREW=""; LH_FAIL=""
# rc_state_schema: the pipeline-state partition, installed under .claude/schemas/, upstream under core/schemas/.
rc_state_schema() {
  local c top
  top="$(git rev-parse --show-toplevel)" || return 2
  for c in "$top/.claude/schemas/pipeline-state-paths.json" "$top/core/schemas/pipeline-state-paths.json"; do
    [ -f "$c" ] && { printf '%s\n' "$c"; return 0; }
  done
  return 2
}
# rc_state_root <schema>: the partition's root, read as the state directory SD.
rc_state_root() {
  local root
  command -v jq >/dev/null 2>&1 || return 2
  root="$(jq -r '.root // empty' "$1")" || return 2
  [ -n "$root" ] || return 2
  [ "$root" = "_bmad-output" ] && root="$SD"
  printf '%s\n' "$root"
}
lh_hook_owned() { # one <root>/<name> per partition entry a hook produces
  local schema root names nm
  schema="$(rc_state_schema)" || return 2
  root="$(rc_state_root "$schema")" || return 2
  names="$(jq -r '.paths[] | select(.producer | startswith("core/hooks/")) | .name' "$schema")" || return 2
  while IFS= read -r nm; do [ -n "$nm" ] && printf '%s/%s\n' "$root" "$nm"; done <<<"$names"
  return 0
}
lh_opens() { # <blob> <file>: the blob's bytes are a prefix of the file
  local n
  n="$(git cat-file -s "$1" 2>/dev/null)" || return 1
  [ "$(head -c "$n" "$2" | git hash-object --stdin)" = "$1" ]
}
lh_aside() {
  local dirty moving own p d="" nl gd hb tb
  nl='
'
  dirty="$(git diff --name-only --no-renames HEAD --)" || return 0
  [ -n "$dirty" ] || return 0
  moving="$( { git rev-parse -q --verify refs/heads/main >/dev/null && git diff --name-only --no-renames HEAD main --
    git diff --name-only --no-renames HEAD origin/main --; } | sort -u )"
  while IFS= read -r p; do
    case "$nl$moving$nl" in *"$nl$p$nl"*) d="$d$p$nl" ;; esac
  done <<<"$dirty"
  [ -n "$d" ] || return 0
  own="$(lh_hook_owned)" || return 0
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    case "$nl$own$nl" in *"$nl$p$nl"*) ;; *) return 0 ;; esac
    [ -f "$p" ] && [ ! -L "$p" ] || return 0
    hb="$(git rev-parse -q --verify "HEAD:$p")" && tb="$(git rev-parse -q --verify "origin/main:$p")" || return 0
    # main moved the file and HEAD's copy does not open the working copy: no restore can keep both, so refuse
    [ "$tb" = "$hb" ] || lh_opens "$hb" "$p" || return 0
  done <<<"$d"
  gd="$(cd "$(git rev-parse --git-common-dir)" && pwd)" || return 0
  LH_DIR="$gd/ai-dlc-land-hook-dirt/$(date -u +%Y%m%dT%H%M%SZ)-$$"
  mkdir -p "$LH_DIR" || { echo "LAND: HARD_BLOCK hook-dirt — could not create $LH_DIR; nothing set aside"; LH_FAIL=1; return 1; }
  LH_DONE=0
  trap 'lh_restore' EXIT
  trap 'lh_restore; exit 130' INT
  trap 'lh_restore; exit 143' TERM
  trap 'lh_restore; exit 129' HUP
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    if mkdir -p "$LH_DIR/$(dirname "$p")" && cp -p "$p" "$LH_DIR/$p" && cmp -s "$p" "$LH_DIR/$p"; then
      hb="$(git rev-parse "HEAD:$p")" && git checkout -q HEAD -- "$p" && { LH_PATHS="$LH_PATHS$p	$hb$nl"; continue; }
    fi
    echo "LAND: HARD_BLOCK hook-dirt — could not set $p aside into $LH_DIR"
    LH_FAIL=1; return 1
  done <<<"$d"
  return 0
}
lh_settled() { # every set-aside file is still HEAD's blob right before the checkout
  local p hb
  while IFS='	' read -r p hb; do
    [ -n "$p" ] || continue
    [ "$(git hash-object -- "$p" 2>/dev/null)" = "$hb" ] || LH_GREW="$LH_GREW $p"
  done <<<"$LH_PATHS"
  [ -z "$LH_GREW" ]
}
lh_restore() {
  [ "$LH_DONE" = 0 ] || return 0
  LH_DONE=1
  trap - EXIT INT TERM HUP
  local p hb nb cur sv how rep="" t="$LH_DIR/.final" g="$LH_DIR/.grown"
  while IFS='	' read -r p hb; do
    [ -n "$p" ] || continue
    sv="$LH_DIR/$p"
    nb="$(git rev-parse -q --verify "HEAD:$p" 2>/dev/null)" || nb=""
    : > "$g"
    if [ -f "$p" ]; then cur="$(git hash-object -- "$p")"; else cur=""; fi
    # never reset (or already restored): the working copy is on disk as saved
    if [ -n "$cur" ] && [ "$cur" = "$(git hash-object -- "$sv")" ]; then rep="$rep; $p untouched"; continue; fi
    if [ -n "$cur" ] && [ "$cur" != "$nb" ]; then
      # a hook wrote after the reset: keep its bytes past the checked-out blob, or keep the file if it was rewritten
      if [ -n "$nb" ] && lh_opens "$nb" "$p"; then
        tail -c "+$(( $(git cat-file -s "$nb") + 1 ))" "$p" > "$g"
      else
        rep="$rep; $p kept-current"
        echo "LAND-HOOK-DIRT: NOT RESTORED $p — a hook rewrote it while it was set aside; that version stays, the working copy is saved at $sv"
        continue
      fi
    fi
    if [ "$nb" = "$hb" ]; then
      cat "$sv" > "$t"; how=verbatim
    elif [ -n "$nb" ] && lh_opens "$hb" "$sv"; then
      git cat-file blob "$nb" > "$t" && tail -c "+$(( $(git cat-file -s "$hb") + 1 ))" "$sv" >> "$t"; how=appended
    else
      rep="$rep; $p not-restored"
      echo "LAND-HOOK-DIRT: NOT RESTORED $p — main changed it and HEAD's copy is not a prefix of the working copy; main's version stays, the working copy is saved at $sv"
      [ -s "$g" ] && cat "$g" >> "$p"
      continue
    fi
    cat "$g" >> "$t"
    [ -s "$g" ] && how="$how+hook-writes"
    if cat "$t" > "$p"; then rep="$rep; $p $how"
    else rep="$rep; $p FAILED"; echo "LAND-HOOK-DIRT: NOT RESTORED $p — the write failed; the working copy is saved at $sv"; fi
  done <<<"$LH_PATHS"
  ( rm -f "$t" "$g" )
  rep="${rep#; }"
  echo "LAND-HOOK-DIRT: set aside in $LH_DIR: ${rep:-nothing}"
}

# retro 7a-post step 1: land on the merged trunk
cmd_land() {
git fetch origin main
LAND_HOLD="$( cd "$(git rev-parse --show-toplevel)" || exit
  { git rev-parse -q --verify refs/heads/main >/dev/null && git diff -z --name-only --no-renames HEAD main
    git diff -z --name-only --no-renames HEAD origin/main; } | sort -zu |
  while IFS= read -r -d '' p; do
    if ! git cat-file -e "HEAD:$p" 2>/dev/null && { [ -e "$p" ] || [ -L "$p" ]; }; then echo "ON-DISK $p"; fi
  done )"
if [ -n "$LAND_HOLD" ]; then
  echo "LAND: HARD_BLOCK on-disk — main at origin/main tracks these paths, HEAD does not, and a file is on disk at each; move each aside and re-run the block"
  printf '%s\n' "$LAND_HOLD"
  return 1
elif lh_aside && ( git fetch origin main ) && lh_settled && ( git checkout main ) && git merge --ff-only origin/main \
    && [ "$(git symbolic-ref -q --short HEAD)" = main ]; then
  lh_restore
  echo "LAND: main at origin/main"
else
  lh_restore
  if [ -n "$LH_GREW" ]; then
    echo "LAND: HARD_BLOCK hook-dirt — a hook wrote${LH_GREW} while it was set aside; each file is restored with that write; main was not checked out: re-run land"
    return 1
  fi
  [ -z "$LH_FAIL" ] || return 1
  MAIN_WT="$(git worktree list --porcelain | awk '/^worktree /{w=substr($0,10)} $0=="branch refs/heads/main"{print w}')"
  SELF_WT="$(cd "$(git rev-parse --show-toplevel)" && pwd -P)"
  [ -n "$MAIN_WT" ] && [ "$(cd "$MAIN_WT" 2>/dev/null && pwd -P)" = "$SELF_WT" ] && MAIN_WT=""
  echo "LAND: HARD_BLOCK — not on main at origin/main; main is checked out in worktree: ${MAIN_WT:-none}"
  return 1
fi
}

# archive_entries <label> <live> <archive> <min level> <max level> <id-head prefix> <ids-file>: move whole
# entries, verbatim, and refuse unless live + moved reproduces the original line for line.
# AN ENTRY STARTS at a heading of level <min>..<max> carrying a listed id as a whole token. IT ENDS at the next
# heading that is (a) at or above the current block's level, or (b) at level <max> or above whose first token, a
# leading `[` stripped, begins with <id-head prefix> (an empty prefix: every heading). So a non-id `###` subheading
# inside a `##` entry travels with it, and a `### CO-...` entry directly after a `## CO-...` entry is its own
# entry. Measured on the reference consumer's carry-over backlog: 136 `##` and 203 `###` CO headings, 6 places a
# `### CO-` heading directly follows a `## CO-` entry (one carrying the same id), and one non-CO `###` inside a `##` CO entry. A heading
# below level <max> never ends anything.
# EVERY LISTED ID MUST BE ACCOUNTED FOR: moved now, or already a heading (same levels, same tokens) in <archive>,
# which reads as already archived so a re-run does not wedge. An id that is neither refuses the call with exit 2,
# names the id, and writes nothing.
archive_entries() {
  local label="$1" live="$2" arch="$3" lo="$4" hi="$5" pfx="$6" ids="$7" tmp moved before after missing done_ids ae_prog
  [ -f "$ids" ] || { echo "ARCHIVE: HARD_BLOCK $label — ids file $ids is absent"; return 2; }
  [ -s "$ids" ] || { echo "ARCHIVE: $label — empty id list, nothing moved"; return 0; }
  tmp="$RC_TMP"; [ -n "$tmp" ] || { echo "ARCHIVE: HARD_BLOCK $label — mktemp failed"; return 2; }
  : > "$tmp/keep"; : > "$tmp/moved"; : > "$tmp/hit"; : > "$tmp/archived"
  ae_prog='
    BEGIN { while ((getline l < ids) > 0) if (l != "") want[l] = 1; mv = 0; cur = hi }
    {
      if ($0 ~ /^#+ /) {
        h = $0; n = 0; while (substr(h, n + 1, 1) == "#") n++
        f = substr(h, n + 2); sub(/^\[/, "", f)
        if (n <= cur || (n <= hi && (pfx == "" || index(f, pfx) == 1))) {
          cur = n; mv = 0
          if (n >= lo && n <= hi) {
            t = substr(h, n + 2); gsub(/[^A-Za-z0-9_.-]+/, " ", t); c = split(t, w, " ")
            for (i = 1; i <= c; i++) if (w[i] in want) { mv = 1; print w[i] > hit }
          }
        }
      }
      if (mv) print > out; else print > keep
    }'
  if [ -f "$live" ]; then
    awk -v lo="$lo" -v hi="$hi" -v pfx="$pfx" -v ids="$ids" -v keep="$tmp/keep" -v out="$tmp/moved" -v hit="$tmp/hit" "$ae_prog" "$live"
  fi
  if [ -f "$arch" ]; then
    awk -v lo="$lo" -v hi="$hi" -v pfx="$pfx" -v ids="$ids" -v keep=/dev/null -v out=/dev/null -v hit="$tmp/archived" "$ae_prog" "$arch"
  fi
  missing="$(awk -v a="$tmp/hit" -v b="$tmp/archived" '
    BEGIN { while ((getline l < a) > 0) s[l] = 1; while ((getline l < b) > 0) s[l] = 1 }
    $0 != "" && !($0 in s) && !(($0) in seen) { seen[$0] = 1; printf "%s%s", (n++ ? " " : ""), $0 }' "$ids")"
  if [ -n "$missing" ]; then
    echo "ARCHIVE: HARD_BLOCK $label — listed id(s) match no heading in ${live} or ${arch}: $missing; nothing written"
    return 2
  fi
  done_ids="$(awk -v a="$tmp/hit" -v b="$tmp/archived" '
    BEGIN { while ((getline l < a) > 0) s[l] = 1; while ((getline l < b) > 0) r[l] = 1 }
    $0 != "" && !($0 in s) && ($0 in r) && !($0 in seen) { seen[$0] = 1; printf "%s%s", (n++ ? " " : ""), $0 }' "$ids")"
  [ -n "$done_ids" ] && echo "ARCHIVE: $label — already archived in ${arch}: $done_ids"
  [ -f "$live" ] || { echo "ARCHIVE: $label — $live is absent, nothing moved"; return 0; }
  moved="$(grep -c '' "$tmp/moved")"
  before="$(sort "$live" | cksum)"
  after="$(cat "$tmp/keep" "$tmp/moved" | sort | cksum)"
  if [ "$before" != "$after" ] || [ "$(( $(wc -c < "$tmp/keep") + $(wc -c < "$tmp/moved") ))" != "$(( $(wc -c < "$live") ))" ]; then
    echo "ARCHIVE: HARD_BLOCK $label — live plus moved does not reproduce $live; nothing written"
    return 3
  fi
  if [ "$moved" = 0 ]; then echo "ARCHIVE: $label — every listed id is already archived, nothing moved"; return 0; fi
  [ -f "$arch" ] || { mkdir -p "${arch%/*}" && : > "$arch"; }
  cat "$tmp/moved" >> "$arch" && cat "$tmp/keep" > "$live" || { echo "ARCHIVE: HARD_BLOCK $label — write failed"; return 3; }
  echo "ARCHIVE: $label — moved $moved line(s) to $arch"
}

cmd_sprint_close() {
  local n="$1" ev="$2" ss="$RC_DIR/sprint-status.sh"
  [ -f "$ss" ] || rc_die "sprint-status.sh not found beside $RC_HERE"
  ( bash "$ss" close --evidence "$ev" --retro-doc "docs/retro/s${n}/retro.md" ) || { echo "SPRINT-CLOSE: HARD_BLOCK sprint-status.sh close refused"; return 3; }
  echo "SPRINT-CLOSE: sprint $n envelope closed"
}

cmd_anchor() {
  local n="$1" f="$SD/audit-anchors.md" va="$RC_DIR/validate-audit-anchors.sh" tmp hdr pre post
  [ -f "$va" ] || rc_die "validate-audit-anchors.sh not found beside $RC_HERE"
  tmp="$RC_TMP"; [ -n "$tmp" ] || rc_die "mktemp failed"
  hdr="$tmp/header"
  bash "$va" --render > "$hdr" || rc_die "validate-audit-anchors.sh --render failed"
  if [ ! -f "$f" ]; then
    { cat "$hdr"; printf '\n## Entries\n\n```yaml\n```\n'; } > "$f"
  elif ! grep -q '^<!-- BEGIN GENERATED: audit-anchors-schema' "$f"; then
    { cat "$hdr"; printf '\n'; cat "$f"; } > "$tmp/seeded" && cat "$tmp/seeded" > "$f"
  else
    awk -v h="$hdr" '
      /^<!-- BEGIN GENERATED: audit-anchors-schema/ { while ((getline l < h) > 0) print l; skip = 1; next }
      skip && /^<!-- END GENERATED: audit-anchors-schema/ { skip = 0; next }
      !skip { print }' "$f" > "$tmp/seeded" && cat "$tmp/seeded" > "$f"
  fi
  if ( grep -q "^- sprint: ${n}\$" "$f" ); then echo "ANCHOR: sprint $n already has an entry"; else
    awk -v n="$n" '
      { lines[NR] = $0 }
      END {
        last = 0; for (i = 1; i <= NR; i++) if (lines[i] ~ /^```/) last = i
        if (!last) { for (i = 1; i <= NR; i++) print lines[i]; print "```yaml"; print "- sprint: " n; print "  sha: PENDING"; print "  closed_at: PENDING"; print "```"; exit }
        for (i = 1; i <= NR; i++) {
          if (i == last) { print "- sprint: " n; print "  sha: PENDING"; print "  closed_at: PENDING" }
          print lines[i]
        }
      }' "$f" > "$tmp/appended" && cat "$tmp/appended" > "$f"
    echo "ANCHOR: sprint $n entry appended"
  fi
  # prune: keep the 3 most recent entries, move older ones verbatim to the archive, no loss.
  pre="$(grep -c '^- sprint: ' "$f")"
  awk -v keepfile="$tmp/live-entries" -v movefile="$tmp/old-entries" '
    { lines[NR] = $0 }
    END {
      total = 0; for (i = 1; i <= NR; i++) if (lines[i] ~ /^- sprint: /) { total++; start[total] = i }
      cut = total - 3; if (cut < 0) cut = 0
      for (i = 1; i <= NR; i++) {
        if (cut > 0 && i >= start[1] && i < start[cut + 1]) print lines[i] > movefile
        else print lines[i] > keepfile
      }
    }' "$f"
  if [ -f "$tmp/old-entries" ]; then
    local arch="$SD/audit-anchors-archive.md"
    [ -f "$arch" ] || printf '# Audit Anchors — Archive\n' > "$arch"
    cat "$tmp/old-entries" >> "$arch"
    cat "$tmp/live-entries" > "$f"
    post="$(( $(grep -c '^- sprint: ' "$f") + $(grep -c '^- sprint: ' "$tmp/old-entries") ))"
    if [ "$post" != "$pre" ]; then echo "ANCHOR: HARD_BLOCK prune lost entries (live+moved $post, before $pre); restore from git"; return 3; fi
    echo "ANCHOR: pruned $(grep -c '^- sprint: ' "$tmp/old-entries") entr(ies) to $arch"
  fi
  ( bash "$va" "$f" ) || { echo "ANCHOR: HARD_BLOCK validate-audit-anchors.sh refused $f"; return 3; }
}

durable_paths() {
  local schema root names nm
  schema="$(rc_state_schema)" || return 2
  root="$(rc_state_root "$schema")" || return 2
  names="$(jq -r '.paths[] | select(.transient == false) | .name' "$schema")" || return 2
  while IFS= read -r nm; do
    [ -n "$nm" ] && printf '%s/%s\n' "$root" "$nm"
  done <<<"$names"
  return 0
}

# commit_rule_audit: the rule-file audit at the consumer pre-push threshold gates the retro commit. It scans the
# working tree. Exit 1 prints each gating finding (tier 1, locally owned or unresolved) and refuses; any other
# non-zero exit refuses as unevaluable. Either refusal leaves the staged changes uncommitted.
commit_rule_audit() {
  local ar="$RC_DIR/audit-rule-files.sh" out rc=0
  [ -f "$ar" ] || { echo "COMMIT: HARD_BLOCK audit-rule-files.sh not found beside $RC_HERE; nothing committed"; return 2; }
  out="$(exec bash "$ar" --fail-on=local-deterministic 2>&1)" || rc=$?
  case "$rc" in
    0) return 0 ;;
    1)
      echo "COMMIT: HARD_BLOCK rule-file audit — tier-1 finding(s) in locally-owned or unresolved rule files; nothing committed"
      awk '/^  \[(local|unknown)\] /{buf = buf $0 "\n"; next}
           /^  [A-Z0-9_]+: (CLEAN|FLAGGED)  n=/{if ($0 ~ /FLAGGED/ && $0 ~ /\(tier 1;/) printf "%s", buf; buf = ""}' <<<"$out"
      echo "COMMIT: fix each finding in the working tree, then re-run commit"
      return 3 ;;
    *)
      echo "COMMIT: HARD_BLOCK rule-file audit unevaluable — audit-rule-files.sh exited $rc; nothing committed"
      tail -n 5 <<<"$out"
      return 3 ;;
  esac
}

cmd_commit() {
  local n="$1" p dp
  dp="$(durable_paths)" || { echo "COMMIT: HARD_BLOCK under $AI_DLC_ROOT: pipeline-state-paths.json or jq unavailable — the durable set cannot be derived"; return 2; }
  [ -n "$dp" ] || { echo "COMMIT: HARD_BLOCK the durable path set is empty"; return 2; }
  git add -u
  while IFS= read -r p; do [ -e "$p" ] && git add -A -- "$p"; done <<<"$dp"
  for p in docs/retro docs/reviews docs/escalations docs/ai-dlc-feedback.md; do [ -e "$p" ] && git add -A -- "$p"; done
  if ( git diff --cached --quiet ); then echo "COMMIT: none — nothing to commit"; return 0; fi
  commit_rule_audit || return $?
  ( git commit -q -m "docs(retro): sprint ${n} retrospective, reviews, and process improvements" ) || { echo "COMMIT: HARD_BLOCK git commit refused"; return 3; }
  echo "COMMIT: $(git rev-parse HEAD)"
}

rotate_one() { # <live> <archive> <header-or-empty> [<sprint N: prepend a span line when the log holds earlier sprints>] -> no-loss rotation, skipped when already rotated
  local live="$1" arch="$2" hdr="$3" span_n="${4:-}" before first line
  if [ ! -f "$live" ]; then echo "ROTATE: $live absent — nothing to rotate"; return 0; fi
  if [ -f "$arch" ] && [ "$(cat "$live")" = "$hdr" ]; then
    echo "ROTATE: $live already rotated to $arch"; return 0
  fi
  if [ -f "$arch" ]; then
    echo "ROTATE: HARD_BLOCK $arch already exists and $live is live — rotate by hand, never overwrite"; return 3
  fi
  before="$(( $(wc -c < "$live") ))"
  mkdir -p "${arch%/*}" || return 3
  git mv "$live" "$arch" 2>/dev/null || mv "$live" "$arch" || { echo "ROTATE: HARD_BLOCK move of $live failed"; return 3; }
  if [ -n "$span_n" ]; then
    first="$(grep -o 'Gate Log: Sprint [0-9][0-9]*' "$arch" | grep -o '[0-9][0-9]*$' | sort -n | head -1)"
    if [ -n "$first" ] && [ "$first" -lt "$span_n" ]; then
      line="<!-- covers s${first}..s${span_n} -->"
      { printf '%s\n' "$line"; cat "$arch"; } > "$arch.tmp" && cat "$arch.tmp" > "$arch" && rm -f "$arch.tmp" || { echo "ROTATE: HARD_BLOCK span line write failed"; return 3; }
      before=$((before + ${#line} + 1))
    fi
  fi
  if [ -n "$hdr" ]; then printf '%s\n' "$hdr" > "$live"; else : > "$live"; fi
  if [ "$(( $(wc -c < "$arch") ))" != "$before" ]; then echo "ROTATE: HARD_BLOCK $arch holds $(( $(wc -c < "$arch") )) bytes, $live held $before; restore from git"; return 3; fi
  if [ -n "$hdr" ] && [ "$(cat "$live")" != "$hdr" ]; then echo "ROTATE: HARD_BLOCK new $live is not only its header"; return 3; fi
  echo "ROTATE: $live -> $arch ($before bytes verified)"
}

# rc_push_decide <prefix> <retry text>: the ONE push decision, after a push of HEAD exited non-zero. Prints the decided
# line under <prefix>. -> 4 repush; 5 paused-refused; 6 paused-no-verdict; 3 the pause flag could not be touched.
rc_push_decide() {
  local pfx="$1" retry="$2" lib="" c st="PARSER" rec="" why="" seen="" flag="$AI_DLC_ROOT/_bmad-output/pipeline-paused.flag" code=6
  for c in "$AI_DLC_ROOT/.claude/hooks/ai-dlc-prepush-refusal.sh" "$AI_DLC_ROOT/core/hooks/ai-dlc-prepush-refusal.sh"; do
    [ -f "$c" ] && { lib="$c"; break; }
  done
  if [ -n "$lib" ] && [ -r "$lib" ] && . "$lib" 2>/dev/null && declare -F ai_dlc_prepush_refused >/dev/null; then
    ai_dlc_prepush_refused "$AI_DLC_ROOT"
    st="${AI_DLC_PREPUSH_STATE:-UNREADABLE}"; rec="${AI_DLC_PREPUSH_RECORD:-}"
  fi
  case "$st" in
    BLOCKED)  code=5; why="its record's newest line for HEAD reads BLOCKED" ;;
    REFUSED2) code=5; why="its record's newest two lines for HEAD read REFUSED" ;;
    REFUSED1)
      seen="${rec%/*}/ai-dlc-retro-repush"
      if [ -f "$seen" ] && [ "$(cat "$seen" 2>/dev/null)" = "$AI_DLC_PREPUSH_LINE" ]; then
        why="no new verdict recorded for HEAD: the newest line in $rec is the one REFUSED already answered with a re-push, so the re-push failed before the hook ran"
      elif printf '%s\n' "$AI_DLC_PREPUSH_LINE" > "$seen" 2>/dev/null; then
        echo "$pfx: REPUSH the pre-push hook refused HEAD once (REFUSED in $rec: a fixture unit made no progress and was killed). The pause flag is not set. $retry Never --no-verify."
        return 4
      else
        why="no repush decision could be recorded at $seen, so a second refusal could not be told from a re-push that never reached the hook"
      fi ;;
    GREEN)    why="the newest line for HEAD in $rec is GREEN: the pre-push hook passed HEAD, so the push failed for another reason (network, remote, protected branch)" ;;
    NONE)     if [ -e "$rec" ]; then why="no verdict recorded for HEAD: $rec holds no line for it"
              else why="no verdict recorded for HEAD: the record $rec is absent (an installed pre-push hook that predates the record, or one that exited before its record trap)"; fi ;;
    PARSER)   why="no verdict recorded for HEAD: the refusal-record parser ai-dlc-prepush-refusal.sh is missing or unreadable under $AI_DLC_ROOT/.claude/hooks/ and $AI_DLC_ROOT/core/hooks/" ;;
    *)        why="no verdict recorded for HEAD: the record ${rec:-under the git common dir} or HEAD is unreadable" ;;
  esac
  { mkdir -p "${flag%/*}" && ( touch "$flag" ); } 2>/dev/null \
    || { echo "$pfx: HARD_BLOCK could not touch $flag after a failed push ($why); never --no-verify"; return 3; }
  if [ "$code" = 5 ]; then
    echo "REPORT to the operator in ONE line, then stop: \"Retro push refused by the pre-push hook at <failing gate slot>; work is committed locally, not pushed.\""
    echo "$pfx: HARD_BLOCK push refused by the pre-push hook ($why); pause flag set at $flag; never --no-verify"
  else
    echo "REPORT to the operator in ONE line, then stop: \"Retro push failed with no pre-push refusal on record for HEAD (<the error the push printed>); work is committed locally, not pushed.\""
    echo "$pfx: HARD_BLOCK push failed and the pre-push hook recorded no refusal ($why); pause flag set at $flag; never --no-verify"
  fi
  return "$code"
}

# retro 6b: the lead runs this after `git push -u origin HEAD` exited non-zero
cmd_blocked() {
  local x
  rc_push_decide PUSH "Push once more: git push -u origin HEAD (foreground, timeout 600000, nothing chained); if it exits non-zero, run retro-close.sh blocked again."
  x=$?
  [ "$x" = 5 ] && return 0
  return "$x"
}

cmd_finish() {
  local n="$1" pr="$2" cf="${3:-}" sha snap f routing
  [ "$(git symbolic-ref -q --short HEAD)" = main ] || { echo "FINISH: HARD_BLOCK not on main; run land first"; return 2; }
  ( git merge-base --is-ancestor origin/main HEAD ) 2>/dev/null || { echo "FINISH: HARD_BLOCK main lacks origin/main; run land first"; return 2; }
  sha="$(git rev-parse HEAD)"
  # operator-commentary amendment: its own commit
  if [ -n "$cf" ]; then
    echo "FINISH: phase commentary"
    [ -s "$cf" ] || { echo "FINISH: HARD_BLOCK commentary file $cf is absent or empty"; return 2; }
    if ! ( grep -q "retro-commentary-amendment s${n}" "docs/retro/s${n}/retro.md" ) 2>/dev/null; then
      { printf '\n<!-- retro-commentary-amendment s%s -->\n## Operator Commentary\n\n' "$n"; cat "$cf"; } >> "docs/retro/s${n}/retro.md"
      git add -- "docs/retro/s${n}/retro.md" && ( git commit -q -m "docs(retro): s${n} operator commentary" ) || { echo "FINISH: HARD_BLOCK commentary commit refused"; return 3; }
      echo "FINISH: operator commentary committed"
    fi
  fi
  # retro scratch: every reader has returned
  STATE_DIR="$SD"
  if [ -n "$STATE_DIR" ] && [ "$STATE_DIR" != "/" ] && [ -d "$STATE_DIR" ]; then rm -rf -- "${STATE_DIR}/retro-artifacts"; fi
  # rotation of the merge-sensitive records
  echo "FINISH: phase rotation (gate-log, compaction-log)"
  rotate_one "$IA/gate-log.md" "$IA/s${n}/gate-log-archive.md" "# Gate Log" "$n" || return $?
  rotate_one "$SD/compaction-log.md" "$IA/s${n}/compaction-log-archive.md" "" || return $?
  echo "FINISH: phase adjudication rotation (rotate-gate-adjudication.sh)"
  if [ -f "$RC_DIR/rotate-gate-adjudication.sh" ]; then
    ( bash "$RC_DIR/rotate-gate-adjudication.sh" --sprint "s${n}" --apply ) || { echo "FINISH: HARD_BLOCK rotate-gate-adjudication.sh refused; apply its printed remedy and re-run finish"; return 3; }
  else
    echo "FINISH: HARD_BLOCK rotate-gate-adjudication.sh not found beside $RC_HERE"; return 2
  fi
  for f in "$IA/gate-log.md" "$IA/s${n}/gate-log-archive.md" "$SD/compaction-log.md" "$IA/s${n}/compaction-log-archive.md" "$SD/gate-adjudication" "$IA/s${n}/gate-adjudication"; do
    [ -e "$f" ] && git add -A -- "$f"
  done
  if ! ( git diff --cached --quiet ); then
    ( git commit -q -m "chore(s${n}): rotate gate-log, compaction-log and gate-adjudication post-retro-merge" ) || { echo "FINISH: HARD_BLOCK rotation commit refused"; return 3; }
    echo "FINISH: rotation committed"
  fi
  # audit-anchor backfill: its own commit, nothing else in it
  echo "FINISH: phase anchor backfill"
  f="$SD/audit-anchors.md"
  if [ -f "$f" ] && ( grep -q "^- sprint: ${n}\$" "$f" ); then
    awk -v n="$n" -v sha="$sha" -v when="$(date -u +%Y-%m-%dT%H:%M:%SZ)" '
      $0 == "- sprint: " n { inb = 1; print; next }
      inb && /^- sprint: / { inb = 0 }
      inb && /^  sha: PENDING/ { print "  sha: " sha; next }
      inb && /^  closed_at: PENDING/ { print "  closed_at: " when; next }
      { print }' "$f" > "$f.tmp" && cat "$f.tmp" > "$f" && rm -f "$f.tmp"
    git add -- "$f"
    if ! ( git diff --cached --quiet ); then
      ( git commit -q -m "chore(s${n}): backfill audit-anchor SHA after retro PR #${pr} merge" ) || { echo "FINISH: HARD_BLOCK anchor commit refused"; return 3; }
      echo "FINISH: audit-anchor backfilled with $sha"
    fi
  else
    echo "FINISH: no audit-anchors entry for sprint $n — the anchor step did not run"
  fi
  # terminal Pipeline Position: ONE snapshot-update.sh call, so one lock and one stamp check: the two --set ops,
  # then one --key-delete per routing-record key the snapshot carries, in order.
  snap="$RC_DIR/snapshot-update.sh"
  [ -f "$snap" ] || { echo "FINISH: HARD_BLOCK snapshot-update.sh not found beside $RC_HERE"; return 2; }
  set -- --set current_step_file retro.md 'Pipeline Position' \
    --set last_completed_step_file "retro.md (sprint ${n} closed — retro PR merged, records rotated)" 'Pipeline Position'
  for routing in user_request_verbatim user_request_cite bug_signal_present carryover_or_sprint_signal_present clarification_asked scope_confirmed scope_confirmed_cite; do
    if ( grep -q "^- ${routing}:" "$SD/pipeline-snapshot.md" 2>/dev/null ); then
      set -- "$@" --key-delete 'Pipeline Position' "$routing"
    fi
  done
  echo "FINISH: phase terminal snapshot (one snapshot-update.sh call; its child processes with the same arguments are its own command substitutions, not a second writer: never kill them)"
  ( bash "$snap" "$@" ) || { echo "FINISH: HARD_BLOCK terminal snapshot write refused"; return 3; }
  for f in "$SD/pipeline-snapshot.md" "$SD/pipeline-snapshot-history.md"; do [ -e "$f" ] && git add -- "$f"; done
  if ! ( git diff --cached --quiet ); then
    ( git commit -q -m "chore(s${n}): finalize snapshot — sprint ${n} closed" ) || { echo "FINISH: HARD_BLOCK snapshot commit refused"; return 3; }
    echo "FINISH: terminal snapshot committed"
  fi
  echo "FINISH: phase push (git push origin main)"
  if ! ( git push origin main ); then
    rc_push_decide FINISH "Re-run finish ${n} ${pr} once, with run_in_background: true; it commits nothing new and pushes the same HEAD."
    return $?
  fi
  echo "FINISH: sprint ${n} closed and pushed"
}

# 4a falsifiers <N>: run each OPEN deferral's one-line Falsifier through the derivation allowlist.
# THE FIELD: one line in an entry, after its Status line: `Falsifier: `<command>`` (any case; the colon inside or
# outside the bold, `**Falsifier:**`/`**Falsifier**:`; an optional `- `), the value ONE backtick span (a
# double-backtick span for a command holding a backtick). A second field line, a field-shaped line not in that
# grammar (the label at line start, optionally plural, bold or italic, then its colon), a value that is not one
# span, or a field at or above the Status line: MALFORMED. Prose that names the label without its colon is not.
# ENTRIES AND STATUS: pending.md's from validate-escalation-status-vocabulary.sh --open-entries (its entries,
# winning status and terminal set, one entry per inline occurrence; a field line belongs to the narrowest entry
# holding it). The carry-over backlog's from label-source-check.sh --entries (its ITEM and STATUS rules and the
# normalised first Status token); OPEN, IN-SPRINT, PARTIAL and DEFERRED run (retro.md's live set), CLOSED does
# not, anything else or no Status is UNCLASSIFIED.
# RUN: validate-artifact-derivations.sh --run-cmd beside this script; a refused command is NOT-RUN, never executed.
# Writes $SD/retro-artifacts/s<N>/falsifiers.md (one section per entry carrying the field, output capped at 40
# lines of 200 characters). Exit 0 ran (a command's own status is data), 1 any MALFORMED, 2 neither file
# exists, 3 a sibling is missing or a reader refused.
RC_FAL_AWK='
function trim(x) { sub(/^[[:space:]]+/, "", x); sub(/[[:space:]]+$/, "", x); return x }
function fieldkind(line,   lc, v, inner) {
  FCMD = ""; lc = tolower(line)
  if (match(lc, /^[[:space:]]*(- )?(\*\*)?falsifier(:\*\*|\*\*:|:)/)) {
    v = trim(substr(line, RLENGTH + 1))
    if (v ~ /^``/ && length(v) > 4 && substr(v, length(v) - 1) == "``") {
      inner = substr(v, 3, length(v) - 4)
      if (inner ~ /^ / && inner ~ / $/) inner = substr(inner, 2, length(inner) - 2)
      if (index(inner, "``") || trim(inner) == "") return "bad"
      FCMD = inner; return "ok"
    }
    if (v ~ /^`[^`]+`$/) { FCMD = substr(v, 2, length(v) - 2); if (trim(FCMD) == "") return "bad"; return "ok" }
    return "bad"
  }
  if (lc ~ /^[[:space:]]*(- )?[*_]*falsifiers?[*_]*[[:space:]]*[*_]*:/) return "near"
  return ""
}
function addfield(i, ln, k, c) {
  nf[i]++
  if (nf[i] == 1) { fl1[i] = ln; fk1[i] = k; fc1[i] = c } else if (nf[i] == 2) fl2[i] = ln
}
mode == "pending" && FILENAME == efile {
  split($0, f, "\t"); split(f[2], r, "-")
  ne++; es[ne] = r[1] + 0; ee[ne] = r[2] + 0; est[ne] = f[3]; ecl[ne] = f[4]; eid[ne] = f[5]; sub(/^#+ /, "", eid[ne])
  sl[ne] = (f[5] ~ /^\*\*\[/ ? es[ne] : 0); next
}
mode == "pending" {
  best = 0
  for (i = 1; i <= ne; i++) if (FNR >= es[i] && FNR <= ee[i] && (best == 0 || ee[i] - es[i] < ee[best] - es[best])) best = i
  k = fieldkind($0)
  if (best == 0) { if (k != "") printf "UNCLASSIFIED\t%s:%d\t(no entry)\toutside any dated entry\t\n", FILENAME, FNR; next }
  if (!sl[best] && $0 ~ /\*\*[Ss]tatus:\*\*/) sl[best] = FNR
  if (k != "") addfield(best, FNR, k, FCMD)
  next
}
mode == "backlog" && FILENAME == efile {
  split($0, f, "\t"); ne++; es[ne] = f[2] + 0; sl[ne] = f[3] + 0; est[ne] = f[4]; eid[ne] = f[5]
  t = f[4]; ecl[ne] = "unclassified"
  if (t == "OPEN" || t == "IN-SPRINT" || t == "PARTIAL" || t == "DEFERRED") ecl[ne] = "open"; else if (t == "CLOSED") ecl[ne] = "closed"
  next
}
mode == "backlog" {
  while (cur < ne && FNR >= es[cur + 1]) cur++
  k = fieldkind($0); if (k == "") next
  if (!cur) { printf "UNCLASSIFIED\t%s:%d\t(no entry)\toutside any entry\t\n", FILENAME, FNR; next }
  addfield(cur, FNR, k, FCMD)
}
END {
  for (i = 1; i <= ne; i++) {
    print "E"
    if (!nf[i]) continue
    at = FILENAME ":" fl1[i]
    if (nf[i] > 1) printf "MALFORMED\t%s:%d\t%s\ta second Falsifier line in one entry (the first is line %d)\t\n", FILENAME, fl2[i], eid[i], fl1[i]
    else if (fk1[i] == "near") printf "MALFORMED\t%s\t%s\ta field-shaped line that is not Falsifier: followed by one backtick span\t\n", at, eid[i]
    else if (fk1[i] == "bad") printf "MALFORMED\t%s\t%s\tthe value is not one backtick span\t\n", at, eid[i]
    else if (!sl[i]) printf "UNCLASSIFIED\t%s\t%s\tthe entry has no Status line\t%s\n", at, eid[i], fc1[i]
    else if (fl1[i] <= sl[i]) printf "MALFORMED\t%s\t%s\tthe Falsifier line is not after the entry Status line (line %d)\t\n", at, eid[i], sl[i]
    else if (ecl[i] == "unclassified") printf "UNCLASSIFIED\t%s\t%s\tstatus %s is outside the open and closed sets\t%s\n", at, eid[i], est[i], fc1[i]
    else if (ecl[i] == "closed") printf "SKIPPED-CLOSED\t%s\t%s\tstatus %s\t%s\n", at, eid[i], est[i], fc1[i]
    else printf "RUN\t%s\t%s\tstatus %s\t%s\n", at, eid[i], est[i], fc1[i]
  }
}'
rc_fal_cap() { awk 'NR <= 40 { if (length($0) > 200) print substr($0, 1, 200) " [truncated]"; else print } END { if (NR > 40) printf "[truncated: %d more line(s)]\n", NR - 40; if (NR == 0) print "(no output)" }'; }
# rc_fal_fence: a backtick fence longer than any backtick run in stdin, at least four.
rc_fal_fence() { awk '{ l = $0; while (match(l, /`+/)) { if (RLENGTH > m) m = RLENGTH; l = substr(l, RSTART + RLENGTH) } } END { n = (m >= 4 ? m + 1 : 4); f = ""; for (i = 0; i < n; i++) f = f "`"; print f }'; }
rc_fal_span() { case "$1" in *'`'*) printf '`` %s ``' "$1" ;; *) printf '`%s`' "$1" ;; esac; }
cmd_falsifiers() {
  local n="$1" bl="$SD/planning-artifacts/carry-over-backlog.md" pe="docs/escalations/pending.md"
  local v="$RC_DIR/validate-artifact-derivations.sh" esv="$RC_DIR/validate-escalation-status-vocabulary.sh" lsc="$RC_DIR/label-source-check.sh"
  local od="$SD/retro-artifacts/s$1" recs="$RC_TMP/recs" ents="$RC_TMP/ents" kind at id det cmd res vrc body fence
  local ran=0 notrun=0 mal=0 unc=0 closed=0 ex=0 erc
  [ -f "$bl" ] || [ -f "$pe" ] || { echo "FALSIFIERS: HARD_BLOCK neither $bl nor $pe exists; nothing examined"; return 2; }
  [ -f "$v" ] || { echo "FALSIFIERS: HARD_BLOCK validate-artifact-derivations.sh not found beside $RC_HERE"; return 3; }
  : > "$recs"
  if [ -f "$bl" ]; then
    [ -f "$lsc" ] || { echo "FALSIFIERS: HARD_BLOCK label-source-check.sh not found beside $RC_HERE"; return 3; }
    ( AI_DLC_PROJECT_ROOT="$AI_DLC_ROOT" bash "$lsc" --entries "$bl" ) > "$ents.b" 2>/dev/null \
      || { echo "FALSIFIERS: HARD_BLOCK the backlog reader label-source-check.sh --entries refused $bl"; return 3; }
    ( awk -v mode=backlog -v efile="$ents.b" "$RC_FAL_AWK" "$ents.b" "$bl" >> "$recs" ) || { echo "FALSIFIERS: HARD_BLOCK reading $bl failed"; return 3; }
  else
    echo "FALSIFIERS: $bl is absent; reading $pe only"
  fi
  if [ -f "$pe" ]; then
    [ -f "$esv" ] || { echo "FALSIFIERS: HARD_BLOCK validate-escalation-status-vocabulary.sh not found beside $RC_HERE"; return 3; }
    ( bash "$esv" --open-entries "$pe" ) > "$ents" 2>/dev/null; erc=$?
    [ "$erc" -le 1 ] || { echo "FALSIFIERS: HARD_BLOCK the escalation reader refused $pe (exit $erc)"; return 3; }
    grep "^ENTRY	" "$ents" > "$ents.e"
    ( awk -v mode=pending -v efile="$ents.e" "$RC_FAL_AWK" "$ents.e" "$pe" >> "$recs" ) || { echo "FALSIFIERS: HARD_BLOCK reading $pe failed"; return 3; }
  else
    echo "FALSIFIERS: $pe is absent; reading $bl only"
  fi
  mkdir -p "$od" || { echo "FALSIFIERS: HARD_BLOCK cannot create $od"; return 3; }
  { printf '# Falsifiers, sprint %s\n\nOne section per entry carrying a Falsifier line (retro-close.sh falsifiers %s).\n' "$n" "$n"; } > "$od/falsifiers.md"
  while IFS="$(printf '\t')" read -r kind at id det cmd; do
    case "$kind" in
      E) ex=$((ex + 1)); continue ;;
      RUN)
        res="$(AI_DLC_PROJECT_ROOT="$AI_DLC_ROOT" exec bash "$v" --run-cmd "$cmd" 2>/dev/null </dev/null)"; vrc=$?
        if [ "$vrc" -eq 0 ]; then
          ran=$((ran + 1)); det="${res%%
*}"; det="${det#EXIT }"
          case "$res" in *'
'*) body="${res#*
}" ;; *) body="" ;; esac
          echo "FALSIFIER $id $at exit $det"
          if [ -n "$body" ]; then body="$(printf '%s\n' "$body" | rc_fal_cap)"; else body="(no output)"; fi
          fence="$(printf '%s\n' "$body" | rc_fal_fence)"
          printf '\n## FALSIFIER %s (%s)\n\n- command: %s\n- exit: %s\n- output:\n\n%stext\n%s\n%s\n' "$id" "$at" "$(rc_fal_span "$cmd")" "$det" "$fence" "$body" "$fence" >> "$od/falsifiers.md"
          continue
        fi
        notrun=$((notrun + 1))
        if [ "$vrc" -eq 1 ]; then det="allowlist: ${res#REFUSED }"; else det="unrun: ${res#UNRUN }"; fi
        kind=NOT-RUN; echo "NOT-RUN $id $at ($det)" ;;
      SKIPPED-CLOSED) closed=$((closed + 1)); echo "SKIPPED-CLOSED $id $at ($det)" ;;
      MALFORMED) mal=$((mal + 1)); echo "MALFORMED $at $id: $det" ;;
      UNCLASSIFIED) unc=$((unc + 1)); echo "UNCLASSIFIED $at $id: $det" ;;
      *) continue ;;
    esac
    { printf '\n## %s %s (%s)\n\n- %s\n' "$kind" "$id" "$at" "$det"
      [ -z "$cmd" ] || printf -- '- command: %s\n' "$(rc_fal_span "$cmd")"; } >> "$od/falsifiers.md"
  done < "$recs"
  echo "FALSIFIERS: wrote $od/falsifiers.md"
  echo "RESULT ran=$ran not_run=$notrun malformed=$mal unclassified=$unc closed=$closed examined=$ex"
  [ "$mal" -eq 0 ] || return 1
  return 0
}

sub="${1:-}"
RC_TMP=""
case "$sub" in
  archive-backlog|archive-escalations|anchor|falsifiers)
    RC_TMP="$(mktemp -d)" && trap 'rm -rf "$RC_TMP"' EXIT ;;
esac
case "$sub" in
  merge)               [ -n "${2:-}" ] || rc_die "usage: merge <pr>"; RC_EXIT=64; cmd_merge "$2"; exit $? ;;
  land)                cmd_land; exit $? ;;
  archive-backlog)     archive_entries backlog "$SD/planning-artifacts/carry-over-backlog.md" "$SD/planning-artifacts/carry-over-backlog-archive.md" 2 3 CO- "$(rc_abs "${2:-/nonexistent}")"; exit $? ;;
  archive-escalations) archive_entries escalations docs/escalations/pending.md docs/escalations/pending-archive.md 2 2 "" "$(rc_abs "${2:-/nonexistent}")"; exit $? ;;
  sprint-close)        [ -n "${2:-}" ] && [ -n "${3:-}" ] || { echo "usage: sprint-close <N> <evidence>" >&2; exit 64; }; cmd_sprint_close "$2" "$3"; exit $? ;;
  falsifiers)          [ -n "${2:-}" ] || { echo "usage: falsifiers <N>" >&2; exit 64; }; cmd_falsifiers "$2"; exit $? ;;
  anchor)              [ -n "${2:-}" ] || { echo "usage: anchor <N>" >&2; exit 64; }; cmd_anchor "$2"; exit $? ;;
  commit)              [ -n "${2:-}" ] || { echo "usage: commit <N>" >&2; exit 64; }; cmd_commit "$2"; exit $? ;;
  finish)
    [ -n "${2:-}" ] && [ -n "${3:-}" ] || { echo "usage: finish <N> <pr> [--commentary-file <f>]" >&2; exit 64; }
    if [ "${4:-}" = "--commentary-file" ]; then cmd_finish "$2" "$3" "$(rc_abs "${5:-}")"; else cmd_finish "$2" "$3"; fi
    exit $? ;;
  blocked)             [ -z "${2:-}" ] || { echo "usage: blocked (no arguments)" >&2; exit 64; }; cmd_blocked; exit $? ;;
  *) echo "usage: retro-close.sh merge|land|archive-backlog|archive-escalations|sprint-close|falsifiers|anchor|commit|finish|blocked ...  (exit: 0 done; 2 refused; 3 failed; 4 repush; 5 paused-refused; 6 paused-no-verdict; 64 usage)" >&2; exit 64 ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
rc_main "$@"
