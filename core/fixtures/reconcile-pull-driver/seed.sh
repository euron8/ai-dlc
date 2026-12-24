# shellcheck shell=bash
# reconcile-pull-driver/seed.sh -- the worlds run.sh drives reconcile/pull.sh in. SOURCED by run.sh after
# lib/world.sh; it defines functions and runs nothing. Every world is a directory holding `dist/` (a
# distribution repository with a base and a theirs commit) and `c/` (a committed consumer at base), with the
# two refs written beside them as `.B` and `.T`. run.sh builds each world once and copies it per arm.
#
#   prd_dist_commit <dist> <message>          commit everything in <dist>; prints the new sha
#   prd_consumer_commit <c>                   initialise and commit the consumer
#   prd_seed_main <world> <escalations.md> <validator>
#       the pull world: an UPSTREAM-ONLY machinery file (session-driver v1 -> v2, the write sentinel), a
#       BOTH-CHANGED file (a classify WORK row), a pristine consumer copy of a core script upstream deletes
#       (a pristine delete), an extension hooked to a step file upstream changes (an extension re-read), and
#       a pending escalation with one statusless dated entry beside the given escalation-status validator.
#   prd_seed_stray <world> <escalations.md> <validator>
#       the ask world: a stray at a relocated fixture path upstream never shipped (ORPHANED-UNKNOWN, an ASK
#       family) on top of one UPSTREAM-ONLY machinery file, and a statusless pending escalation beside the
#       given validator (run.sh hands this world one without the STATUSLESS-ENTRY signature).
#   prd_seed_ovr <world>
#       the override world: two overrides of SKILL.md at base. Rule 8's consumer edit touches the line theirs
#       changes (a conflict hunk); Rule 9's touches a different line (a clean 3-way merge).
#   prd_seed_res <world>
#       the resolution world: one override per Rule 21 to 47 of SKILL.md, each section a `Tail X` line theirs changes and,
#       past three filler lines, a `Tail Y` line it does not. Every override edits Tail Y (a clean merge); 21, 24, 31, 34,
#       36, 39 and 40 edit Tail X too (a conflict). Theirs is two commits: `.T1` changes Rule 37 only, `.T` every rule but 38. The
#       overrides of Rules 31 and 39 are untracked; `notes.txt` is a tracked file of the operator's.

prd_dist_commit() { # <dist> <message>
  world_commit "$1" "$2" >/dev/null || return 1
  world_git -C "$1" rev-parse HEAD
}
prd_consumer_commit() { # <c>
  world_git init -q "$1" || return 1
  world_commit "$1" consumer
}

prd_seed_main() { # <world> <escalations.md> <validator>
  local w="$1" d="$1/dist" c="$1/c" b t
  mkdir -p "$d/core/session-driver" "$d/core/scripts" "$d/core/fixtures/synthetic-fx" "$d/core/skills/ai-dlc/steps" || return 1
  world_git init -q "$d" || return 1
  printf '1.0.0\n' > "$d/VERSION"
  printf '# rules\nSTATUS-OK is a status.\n' > "$d/core/skills/ai-dlc/SKILL.md"
  printf '# alpha step\n\nDo alpha.\n' > "$d/core/skills/ai-dlc/steps/alpha.md"
  printf '#!/usr/bin/env bash\n# driver v1\n' > "$d/core/session-driver/ai-dlc-session-driver.sh"
  printf '#!/usr/bin/env bash\n# both v1\n' > "$d/core/session-driver/ai-dlc-both-changed.sh"
  printf '#!/usr/bin/env bash\necho v\n' > "$d/core/scripts/validate-synthetic.sh"
  printf '#!/usr/bin/env bash\necho gone\n' > "$d/core/scripts/validate-gone.sh"
  printf '#!/usr/bin/env bash\n# fx v1\n' > "$d/core/fixtures/synthetic-fx/run.sh"
  b="$(prd_dist_commit "$d" base)" || return 1
  printf '2.0.0\n' > "$d/VERSION"
  printf '#!/usr/bin/env bash\n# driver v2 UPSTREAM\n' > "$d/core/session-driver/ai-dlc-session-driver.sh"
  printf '#!/usr/bin/env bash\n# both v2 UPSTREAM\n' > "$d/core/session-driver/ai-dlc-both-changed.sh"
  printf '# alpha step\n\nDo alpha, then beta.\n' > "$d/core/skills/ai-dlc/steps/alpha.md"
  rm -f "$d/core/scripts/validate-gone.sh"
  t="$(prd_dist_commit "$d" theirs)" || return 1
  mkdir -p "$c/.claude/session-driver" "$c/tests/fixtures/synthetic-fx" "$c/scripts/ai-dlc" \
           "$c/.claude/skills/ai-dlc/steps" "$c/.claude/skills/ai-dlc/extensions/steps-domain" "$c/docs/escalations" || return 1
  printf '#!/usr/bin/env bash\n# driver v1\n' > "$c/.claude/session-driver/ai-dlc-session-driver.sh"
  printf '#!/usr/bin/env bash\n# both v1 CONSUMER EDIT\n' > "$c/.claude/session-driver/ai-dlc-both-changed.sh"
  printf '#!/usr/bin/env bash\n# fx v1\n' > "$c/tests/fixtures/synthetic-fx/run.sh"
  printf '#!/usr/bin/env bash\necho v\n' > "$c/scripts/ai-dlc/validate-synthetic.sh"
  printf '#!/usr/bin/env bash\necho gone\n' > "$c/scripts/ai-dlc/validate-gone.sh"
  printf '# rules\nSTATUS-OK is a status.\n' > "$c/.claude/skills/ai-dlc/SKILL.md"
  printf '# alpha step\n\nDo alpha.\n' > "$c/.claude/skills/ai-dlc/steps/alpha.md"
  printf -- '---\nhooks: steps/alpha.md\nreason: domain-local additions to alpha.\npush_candidate: false\n---\n\nDomain addition re-read whenever alpha.md moves.\n' \
    > "$c/.claude/skills/ai-dlc/extensions/steps-domain/alpha-domain.md"
  cp "$2" "$c/.claude/skills/ai-dlc/escalations.md" || return 1
  cp "$3" "$c/scripts/ai-dlc/validate-escalation-status-vocabulary.sh" || return 1
  printf '# Pending escalations\n\n## 2026-11-01 good entry\n\n**Status:** HARD_BLOCK\n\nbody\n\n## 2026-11-02 statusless entry\n\nbody, no status\n' \
    > "$c/docs/escalations/pending.md"
  printf 'version: 1.0.0\ncommit: %s\n' "$b" > "$c/.claude/.ai-dlc-version"
  prd_consumer_commit "$c" || return 1
  printf '%s\n' "$b" > "$w/.B"; printf '%s\n' "$t" > "$w/.T"
}

prd_seed_stray() { # <world> <escalations.md> <validator>
  local w="$1" d="$1/dist" c="$1/c" b t
  mkdir -p "$d/core/session-driver" "$d/core/scripts" "$d/core/fixtures/synthetic-fx" "$d/core/skills/ai-dlc" || return 1
  world_git init -q "$d" || return 1
  printf '1.0.0\n' > "$d/VERSION"
  printf '# rules\nSTATUS-OK is a status.\n' > "$d/core/skills/ai-dlc/SKILL.md"
  printf '#!/usr/bin/env bash\n# driver v1\n' > "$d/core/session-driver/ai-dlc-session-driver.sh"
  printf '#!/usr/bin/env bash\necho v\n' > "$d/core/scripts/validate-synthetic.sh"
  printf '#!/usr/bin/env bash\n# fx v1\n' > "$d/core/fixtures/synthetic-fx/run.sh"
  b="$(prd_dist_commit "$d" base)" || return 1
  printf '2.0.0\n' > "$d/VERSION"
  printf '#!/usr/bin/env bash\n# driver v2 UPSTREAM\n' > "$d/core/session-driver/ai-dlc-session-driver.sh"
  t="$(prd_dist_commit "$d" theirs)" || return 1
  mkdir -p "$c/.claude/session-driver" "$c/tests/fixtures/synthetic-fx" "$c/scripts/ai-dlc" "$c/.claude/fixtures/stray" "$c/.claude/skills/ai-dlc" || return 1
  printf '#!/usr/bin/env bash\n# driver v1\n' > "$c/.claude/session-driver/ai-dlc-session-driver.sh"
  printf '#!/usr/bin/env bash\n# fx v1\n' > "$c/tests/fixtures/synthetic-fx/run.sh"
  printf '#!/usr/bin/env bash\necho v\n' > "$c/scripts/ai-dlc/validate-synthetic.sh"
  printf '#!/usr/bin/env bash\n# a stray the consumer keeps\n' > "$c/.claude/fixtures/stray/run.sh"
  printf '# rules\nSTATUS-OK is a status.\n' > "$c/.claude/skills/ai-dlc/SKILL.md"
  mkdir -p "$c/docs/escalations" || return 1
  cp "$2" "$c/.claude/skills/ai-dlc/escalations.md" || return 1
  cp "$3" "$c/scripts/ai-dlc/validate-escalation-status-vocabulary.sh" || return 1
  printf '# Pending escalations\n\n## 2026-11-02 statusless entry\n\nbody, no status\n' > "$c/docs/escalations/pending.md"
  printf 'version: 1.0.0\ncommit: %s\n' "$b" > "$c/.claude/.ai-dlc-version"
  prd_consumer_commit "$c" || return 1
  printf '%s\n' "$b" > "$w/.B"; printf '%s\n' "$t" > "$w/.T"
}

prd_seed_ovr() { # <world>
  local w="$1" d="$1/dist" c="$1/c" b t o
  mkdir -p "$d/core/skills/ai-dlc" "$d/core/scripts" || return 1
  world_git init -q "$d" || return 1
  printf '1.0.0\n' > "$d/VERSION"
  printf '#!/usr/bin/env bash\necho v\n' > "$d/core/scripts/validate-synthetic.sh"
  printf '# Rules\n\nSTATUS-OK is a status.\n\n## Rule 8 -- Depth\n\nLine A base.\n\n## Rule 9 -- Tail\n\nTail X base.\n\nfiller one\nfiller two\nfiller three\n\nTail Y base.\n' > "$d/core/skills/ai-dlc/SKILL.md"
  b="$(prd_dist_commit "$d" base)" || return 1
  printf '2.0.0\n' > "$d/VERSION"
  printf '# Rules\n\nSTATUS-OK is a status.\n\n## Rule 8 -- Depth\n\nLine A THEIRS.\n\n## Rule 9 -- Tail\n\nTail X THEIRS.\n\nfiller one\nfiller two\nfiller three\n\nTail Y base.\n' > "$d/core/skills/ai-dlc/SKILL.md"
  t="$(prd_dist_commit "$d" theirs)" || return 1
  mkdir -p "$c/.claude/skills/ai-dlc/overrides" "$c/scripts/ai-dlc" || return 1
  world_git -C "$d" show "${t}:core/skills/ai-dlc/SKILL.md" > "$c/.claude/skills/ai-dlc/SKILL.md" || return 1
  printf '#!/usr/bin/env bash\necho v\n' > "$c/scripts/ai-dlc/validate-synthetic.sh"
  printf 'version: 1.0.0\ncommit: %s\n' "$b" > "$c/.claude/.ai-dlc-version"
  o="$c/.claude/skills/ai-dlc/overrides"
  printf -- '---\nshadows: SKILL.md#Rule 8\nbase_sha: %s\nreason: fixture\n---\n\n## Rule 8 -- Depth\n\nLine A OURS.\n' "$b" > "$o/SKILL__Rule-8.md"
  printf -- '---\nshadows: SKILL.md#Rule 9\nbase_sha: %s\nreason: fixture\n---\n\n## Rule 9 -- Tail\n\nTail X base.\n\nfiller one\nfiller two\nfiller three\n\nTail Y OURS.\n' "$b" > "$o/SKILL__Rule-9.md"
  prd_consumer_commit "$c" || return 1
  printf '%s\n' "$b" > "$w/.B"; printf '%s\n' "$t" > "$w/.T"
}

prd_seed_res() { # <world>
  local w="$1" d="$1/dist" c="$1/c" b t o n x
  mkdir -p "$d/core/skills/ai-dlc" "$d/core/scripts" || return 1
  world_git init -q "$d" || return 1
  printf '1.0.0\n' > "$d/VERSION"
  printf '#!/usr/bin/env bash\necho v\n' > "$d/core/scripts/validate-synthetic.sh"
  { printf '# Rules\n\nSTATUS-OK is a status.\n'
    for n in 21 22 23 24 25 26 27 28 29 30 31 32 33 34 35 36 37 38 39 40 41 42 43 44 45 46 47; do
      printf '\n## Rule %s -- Tail\n\nTail X base %s.\n\nfiller one\nfiller two\nfiller three\n\nTail Y base.\n' "$n" "$n"
    done; } > "$d/core/skills/ai-dlc/SKILL.md"
  b="$(prd_dist_commit "$d" base)" || return 1
  printf '1.5.0\n' > "$d/VERSION"
  sed 's/^Tail X base 37\.$/Tail X FIRST 37./' "$d/core/skills/ai-dlc/SKILL.md" > "$w/s" && cp "$w/s" "$d/core/skills/ai-dlc/SKILL.md" || return 1
  prd_dist_commit "$d" first > "$w/.T1" || return 1
  printf '2.0.0\n' > "$d/VERSION"
  sed '/ 38\.$/!s/^Tail X [A-Za-z]* \([0-9]*\)\.$/Tail X THEIRS \1./' "$w/s" > "$d/core/skills/ai-dlc/SKILL.md" && rm -f "$w/s" || return 1
  t="$(prd_dist_commit "$d" theirs)" || return 1
  o="$c/.claude/skills/ai-dlc/overrides"
  mkdir -p "$o" "$c/scripts/ai-dlc" || return 1
  cp "$d/core/skills/ai-dlc/SKILL.md" "$c/.claude/skills/ai-dlc/SKILL.md" || return 1
  printf '#!/usr/bin/env bash\necho v\n' > "$c/scripts/ai-dlc/validate-synthetic.sh"
  printf 'version: 1.0.0\ncommit: %s\n' "$b" > "$c/.claude/.ai-dlc-version"
  printf 'a note\n' > "$c/notes.txt"
  for n in 21 22 23 24 25 26 27 28 29 30 32 33 34 35 36 37 38 40 41 42 43 44 45 46 47; do
    case "$n" in 21|24|34|36|40) x=OURS ;; *) x=base ;; esac
    printf -- '---\nshadows: SKILL.md#Rule %s\nbase_sha: %s\nreason: fixture\n---\n\n## Rule %s -- Tail\n\nTail X %s %s.\n\nfiller one\nfiller two\nfiller three\n\nTail Y OURS.\n' \
      "$n" "$b" "$n" "$x" "$n" > "$o/SKILL__Rule-$n.md" || return 1
  done
  prd_consumer_commit "$c" || return 1
  sed 's/21/31/g' "$o/SKILL__Rule-21.md" | sed "s/^base_sha: .*/base_sha: $b/" > "$o/SKILL__Rule-31.md" || return 1
  sed 's/31/39/g' "$o/SKILL__Rule-31.md" | sed "s/^base_sha: .*/base_sha: $b/" > "$o/SKILL__Rule-39.md" || return 1
  printf '%s\n' "$b" > "$w/.B"; printf '%s\n' "$t" > "$w/.T"
}

# prd_instrument <reconcile copy> <switch file> -- stub-wraps each detector in a WORLD COPY of reconcile/: line 2
# of each sources <reconcile copy>/../prd-wrap.sh, which, only while <switch file> exists and only when the
# detector was STARTED (not sourced), appends one row `<detector> <pre|post> <canonical argv>` to the log the
# switch names. <switch file> lines: 1 the log, 2 the write sentinel (a consumer file the pull rewrites),
# 3 a fixed string the sentinel holds until the pull writes it, 4 (optional) a detector to refuse (exit 2).
# The canonical argv is pull-key.sh's: the operand after --bucket-rows, --ld-rows or --ud-rows is the blob id
# of that file. The rows are the in-world count of detector starts; nothing here reads elapsed time.
PRD_DETECTORS="preclassify.sh unregistered-drift.sh layer-drift.sh hard-blockers.sh ledger-reverify.sh relabel-extension-checks.sh retired-layer-token.sh predicate-differential.sh"
prd_instrument() { # <reconcile copy> <switch file>
  local r="$1" sw="$2" wrap det tmp n
  wrap="$(cd "$r/.." && pwd)/prd-wrap.sh" || return 1
  {
    printf '%s\n' '# prd-wrap.sh -- sourced at line 2 of a world-copy detector (reconcile-pull-driver/seed.sh prd_instrument).'
    printf 'if [ "${BASH_SOURCE[1]:-}" = "$0" ] && [ -f %q ]; then\n' "$sw"
    printf '  _prd_log=""; _prd_sf=""; _prd_fx=""; _prd_rf=""\n'
    printf '  { read -r _prd_log; read -r _prd_sf; read -r _prd_fx; read -r _prd_rf; } < %q\n' "$sw"
    cat <<'WRAP'
  _prd_st=post; grep -qF -- "$_prd_fx" "$_prd_sf" 2>/dev/null && _prd_st=pre
  _prd_c=""; _prd_p=""
  for _prd_a in "$@"; do
    _prd_v="$_prd_a"
    case "$_prd_p" in --bucket-rows|--ld-rows|--ud-rows) _prd_v="content:$(git hash-object --no-filters -- "$_prd_a" 2>/dev/null)" ;; esac
    _prd_c="$_prd_c $(printf '%q' "$_prd_v")"; _prd_p="$_prd_a"
  done
  printf '%s\t%s\t%s\n' "${0##*/}" "$_prd_st" "$_prd_c" >> "$_prd_log"
  [ -n "$_prd_rf" ] && [ "$_prd_rf" = "${0##*/}" ] && { echo "prd-wrap: refused by the fixture" >&2; exit 2; }
  unset _prd_log _prd_sf _prd_fx _prd_rf _prd_st _prd_c _prd_p _prd_a _prd_v
fi
WRAP
  } > "$wrap" || return 1
  # emit-report.sh is wrapped as well, so a render is counted the same way (its rows without --verify); its line 2
  # (the reconcile-region exemption) stays line 2.
  for det in $PRD_DETECTORS emit-report.sh; do
    [ -f "$r/$det" ] || return 1
    tmp="$r/$det.prd"
    n=1; [ "$det" = emit-report.sh ] && n=2
    { sed -n "1,${n}p" "$r/$det"; printf '. %q "$@"\n' "$wrap"; sed "1,${n}d" "$r/$det"; } > "$tmp" && mv -f "$tmp" "$r/$det" || return 1
    chmod +x "$r/$det"
  done
}

# --- the in-process passes (BL-878), for run.sh and reconcile-pull-driver-b/run.sh --------------------------------------
# Each ip_* function is what `bash <the world copy of the subject> <args>` prints and exits with, as one pass in a fresh-bash
# subshell (lib/inproc.sh). Stdin, redirections and prefix assignments (`PATH=... ip_pull ...`) reach the subject and end with the
# call. INPROC_LOADED names the real file, so the copy is sourced inside the subshell and the pass is logged under the subject.
# The caller sets REC (the world copy of reconcile/), REC_SRC, HOOK, HOOK_SRC and WORK.
#   ip_pull | ip_apply | ip_er | ip_ro | ip_pk | ip_hook <args>...     ip_pull_at <reconcile dir> <args>...
# readopt-override.sh sources reconcile/lib.sh, which as a program builds and exports a memo directory at source time and in a
# subshell does not: ip_ro exports one of its own, so its children share a memo as they do under the program. pull.sh and apply.sh
# source no lib.sh and emit-report.sh makes its memo in either form, so none of them is handed one.
ip_pull() { ip_pull_at "$REC" "$@"; }
ip_pull_at() { local r="$1"; shift; ( INPROC_LOADED="$REC_SRC/pull.sh"; ip_mark "$REC_SRC/pull.sh"; inproc_run "$r/pull.sh" pl_main "$@" ); }
ip_apply() { ( INPROC_LOADED="$REC_SRC/apply.sh"; ip_mark "$REC_SRC/apply.sh"; inproc_run "$REC/apply.sh" apl_main "$@" ); }
ip_er() { ( INPROC_LOADED="$REC_SRC/emit-report.sh"; inproc_run "$REC/emit-report.sh" er_main "$@" ); }
ip_ro() {
  local m rc
  m="$(mktemp -d "$WORK/ro-memo.XXXXXX")" || return 125
  ( INPROC_LOADED="$REC_SRC/readopt-override.sh"; export AI_DLC_RECONCILE_MEMO="$m"; inproc_run "$REC/readopt-override.sh" rov_main "$@" ); rc=$?
  rm -rf "$m"
  return "$rc"
}
ip_pk() { ( INPROC_LOADED="$REC_SRC/pull-key.sh"; inproc_run "$REC/pull-key.sh" pk_fingerprint "$@" ); }
ip_hook() { ( INPROC_LOADED="$HOOK_SRC"; inproc_run "${HOOK%/*}/ai-dlc-answer-capture.sh" aac_main "$@" ); }
# ip_mark <subject path>: under a counted run, one `#inproc` parent marker for the pass that follows, exported as FXCOUNT_PARENT in
# the pass's own subshell, so apply.sh, emit-report.sh, readopt-override.sh and core-paths.sh started by it name the pass as their
# parent (cells.decl's nested rows). One per pass of pull.sh and apply.sh: the judge holds the marker count to the inproc: row. The
# id's counter is a file, so a pass inside a command substitution never reuses one.
ip_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  local n=0
  [ ! -f "$WORK/.ipn" ] || read -r n < "$WORK/.ipn"
  n=$((n + 1)); printf '%s\n' "$n" > "$WORK/.ipn"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.p$n" "${FXCOUNT_PARENT:-}" "$1" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.p$n"
}
# ip_twin <cell> <world dir> <out prefix> <pull|apply|er|ro|pk|hook> <args>...: one cli cell. The subject runs as a program on the
# world, the world is put back from a copy at the same path, and the same call runs in process: <out prefix>.out/.err and
# <out prefix>.rc are the in-process answer, <out prefix>.cli.* the program's, and the world the program left is kept at
# $WORK/tw-<cell>. 0 when stdout, stderr and exit agree. Normalised, and nothing else: the pid of an exact
# `APPLY-STARTED pid=<n>` line, the name of a run directory this call made, a minted `reconcile-log-<utc second>`.
# Both sides read this call's stdin from the file IP_IN (default /dev/null); the detector log IP_LOG, when named, is emptied between them. The caller asserts the outcome itself.
ip_twin() {
  local id="$1" w="$2" o="$3" s="$4" sub; shift 4
  case "$s" in
    pull) sub="$REC/pull.sh" ;; apply) sub="$REC/apply.sh" ;; er) sub="$REC/emit-report.sh" ;;
    ro) sub="$REC/readopt-override.sh" ;; pk) sub="$REC/pull-key.sh" ;; hook) sub="$HOOK" ;;
    *) echo "FIXTURE BROKEN: ip_twin: no subject '$s'" >&2; return 2 ;;
  esac
  [ -d "$w" ] && [ ! -e "$w.tw" ] && [ ! -e "$WORK/tw-$id" ] && cp -Rp "$w" "$w.tw" || { echo "FIXTURE BROKEN: ip_twin $id: cannot copy $w" >&2; return 2; }
  ls "$w/c/.git/ai-dlc-pull" 2>/dev/null | grep '^run-' > "$o.runs0"
  FXCELL="$id" bash "$sub" "$@" > "$o.cli.out" 2> "$o.cli.err" < "${IP_IN:-/dev/null}"; echo "$?" > "$o.cli.rc"
  [ -z "${IP_LOG:-}" ] || : > "$IP_LOG"
  ip_norm "$w" "$o" "$o.cli.out" "$o.cli.err"
  mv "$w" "$WORK/tw-$id" && mv "$w.tw" "$w" || { echo "FIXTURE BROKEN: ip_twin $id: cannot put $w back" >&2; return 2; }
  case "$s" in
    pull) ip_pull "$@" ;; apply) ip_apply "$@" ;; er) ip_er "$@" ;; ro) ip_ro "$@" ;; pk) ip_pk "$@" ;; hook) ip_hook "$@" ;;
  esac > "$o.out" 2> "$o.err" < "${IP_IN:-/dev/null}"; echo "$?" > "$o.rc"
  ip_norm "$w" "$o" "$o.out" "$o.err"
  cmp -s "$o.cli.out.n" "$o.out.n" && cmp -s "$o.cli.err.n" "$o.err.n" && cmp -s "$o.cli.rc" "$o.rc"
}
ip_norm() { # <world> <out prefix> <file>...: <file>.n, normalised
  local w="$1" o="$2" f r
  shift 2
  r="$(ls "$w/c/.git/ai-dlc-pull" 2>/dev/null | grep '^run-' | grep -vxF -f "$o.runs0" | head -1)"
  for f in "$@"; do
    sed -e 's/^APPLY-STARTED pid=[0-9][0-9]*$/APPLY-STARTED pid=N/' -e "s/${r:-run-no-directory-was-made}/run-THIS/g" \
      -e 's/reconcile-log-[0-9]\{8\}T[0-9]\{6\}Z/reconcile-log-UTC/g' "$f" > "$f.n"
  done
}
ip_diff() { # <out prefix>: what a disagreeing twin printed, one line
  printf 'program rc=%s in process rc=%s; stdout: %s; stderr: %s' "$(cat "$1.cli.rc")" "$(cat "$1.rc")" \
    "$(diff "$1.cli.out.n" "$1.out.n" | head -4 | tr '\n' '|' | cut -c1-300)" "$(diff "$1.cli.err.n" "$1.err.n" | head -4 | tr '\n' '|' | cut -c1-300)"
}
# tw_arm <exit wanted> <what> <ip_twin arguments>...: the twin as one ok/bad arm; prefix assignments reach both sides.
tw_arm() {
  local want="$1" what="$2"; shift 2
  if ip_twin "$@" && [ "$(cat "$3.rc")" = "$want" ]; then ok "twin $1: $what: the program and the in-process pass agree byte for byte (stdout, stderr, exit $want)"
  else bad "twin $1: $what: want exit $want; $(ip_diff "$3")"; fi
}
# hook_twins: the answer hook as a program and in process, on a call it records and on another tool's call, which it ignores.
hook_twins() {
  local q="Twin question?" w
  for w in hook-rec hook-quiet; do
    mkdir -p "$WORK/$w/c" && jq -n --arg q "$q" --arg n "$([ "$w" = hook-rec ] && echo AskUserQuestion || echo Read)" \
      '{tool_name:$n,session_id:"fx-prd",tool_use_id:"fx-prd-tu",tool_response:{answers:{($q):"yes"}}}' > "$WORK/$w.json" || { echo "FIXTURE BROKEN: hook_twins $w" >&2; exit 2; }
  done
  CLAUDE_PROJECT_DIR="$WORK/hook-rec/c" IP_IN="$WORK/hook-rec.json" tw_arm 0 "an AskUserQuestion record" hook-rec "$WORK/hook-rec" "$WORK/hook-rec-o" hook
  CLAUDE_PROJECT_DIR="$WORK/hook-quiet/c" IP_IN="$WORK/hook-quiet.json" tw_arm 0 "another tool's record" hook-quiet "$WORK/hook-quiet" "$WORK/hook-quiet-o" hook
  if grep -q -- "$q" "$WORK/hook-rec/c/_bmad-output/operator-answers-history.md" && grep -q -- "$q" "$WORK/tw-hook-rec/c/_bmad-output/operator-answers-history.md" \
     && [ -z "$(ls -A "$WORK/hook-quiet/c")$(ls -A "$WORK/tw-hook-quiet/c")" ]; then
    ok "twin hook: both forms wrote the answered question to the history, and neither wrote anything for the other tool"
  else
    bad "twin hook: recorded in process/program: $(grep -c -- "$q" "$WORK/hook-rec/c/_bmad-output/operator-answers-history.md" 2>&1)/$(grep -c -- "$q" "$WORK/tw-hook-rec/c/_bmad-output/operator-answers-history.md" 2>&1); quiet left: $(ls -A "$WORK/hook-quiet/c" "$WORK/tw-hook-quiet/c" | tr '\n' ' ')"
  fi
}
