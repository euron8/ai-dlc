#!/usr/bin/env bash
# reconcile/pull-key.sh — the pull fingerprint F and the raw-detector store (BL-1190 D-7).
#
# F names the ONE pre-write input state a pull's detectors read. A detector output recorded under
# one F may stand in for a fresh run only while F is unchanged and the call's argv is exactly the
# recorded argv. emit-report.sh (`--keep-raw`, `--reuse`), apply.sh (under AI_DLC_PULL_RUN) and
# pull.sh source this file; nothing else computes F or reads the store.
#
# F covers, in this order:
#   base and theirs, each resolved to a commit in <dist>
#   the hash of <dist>'s `for-each-ref` listing and its HEAD
#   the consumer's working tree as a temp-index tree, with these paths excluded and no other:
#     _bmad-output/ai-dlc-update/reconcile-report.md  (the driver writes the region there)
#     .claude/.ai-dlc-applying                         (apply.sh writes it between the gate and ud)
#     every path of PK_HOOK_LOG_RELS below             (the consumer's own hooks append to them mid-render)
#   the hash of the consumer's real `git ls-files -s` (a staged-only change moves F), without the rows of
#     PK_HOOK_LOG_RELS
#   the stamp's bytes (.claude/.ai-dlc-version)
#   every file beside this one in reconcile/, by blob (data files are read too)
#   the tools a detector resolves on PATH, PATH itself, the bash version and the locale variables
# Anything that cannot be computed makes F `UNAVAILABLE <why>`, and an UNAVAILABLE F never matches.
#
# Usage, as a program:  pull-key.sh <dist> <base> <consumer> <theirs>
#   prints `pull-key 1 <sha256>` or `pull-key UNAVAILABLE <why>`; exit 0 either way, 2 = usage.
#
# THE RAW STORE (`<raw>/`): `F` holds the line above; `det/<key>/` holds one detector call as
# `argv` (its canonical argv), `out`, `err` and `rc`, captured BEFORE any caller post-processing.
# The key is the git blob id of the canonical argv. The canonical argv is every argument printed
# with `%q`, one per line, except the operand after `--bucket-rows`, `--ld-rows` or `--ud-rows`,
# which is replaced by `content:<blob id of that file>` (its path is a temp name; its bytes are the
# input).

PK_SELF_DIR="${BASH_SOURCE[0]%/*}"
[ "$PK_SELF_DIR" = "${BASH_SOURCE[0]}" ] && PK_SELF_DIR=.
PK_SELF_DIR="$(cd "$PK_SELF_DIR" 2>/dev/null && pwd)"
PK_REPORT_REL="_bmad-output/ai-dlc-update/reconcile-report.md"
PK_MARKER_REL=".claude/.ai-dlc-applying"
PK_REGISTER_REL="_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"
PK_DECISIONS_REL="_bmad-output/ai-dlc-update/pull-decisions.tsv"
# THE HOOK-WRITTEN STATE THAT LEAVES F, BOTH FORMS. A member is a durable `_bmad-output/` path whose producer is
# a hook (core/schemas/pipeline-state-paths.json) and that no detector ANSWERED FROM A STORE reads, itself or
# through a program it starts. Two can: predicate-differential.sh, through the validators it starts (one reads
# every tracked `*.md`), and ledger-reverify.sh, through the ledger's `verify: sh` receipts, which are any shell
# text. emit-report.sh's er_fresh names both, so neither is ever answered from a store.
# derivation-differential.sh and apply.sh's vd_join open the current sprint's and the living `*.md`, living logs too;
# their output is never stored. The distribution's I137 joins this list and the kept one below to that schema.
PK_HOOK_LOG_RELS="_bmad-output/arm-log.jsonl
_bmad-output/compaction-log.md
_bmad-output/context-mode-protection-log.md
_bmad-output/gate-adjudication/.verdict-writes.jsonl
_bmad-output/operator-requests-history.md
_bmad-output/pipeline-continuation-log.md
_bmad-output/pipeline-snapshot.precompact.md
_bmad-output/spawn-ledger.jsonl
_bmad-output/subagent-context.jsonl"
# The other durable paths with a hook producer STAY in F, one `kept <path> -- <why>` row each:
#   kept _bmad-output/ai-dlc-update -- layer-drift.sh, ledger-reverify.sh and warn-shadowed-local-validators.sh read the register and the ledger in it
#   kept _bmad-output/gate-adjudication -- predicate-differential.sh reads its `*.verdict.json`
#   kept _bmad-output/implementation-artifacts -- predicate-differential.sh reads its gate-metrics.jsonl and its adversarial passes
#   kept _bmad-output/operator-answers-history.md -- pull.sh and apply.sh read the operator's answers from it
#   kept _bmad-output/pipeline-snapshot-history.md -- the snapshot edits of the pipeline write it, not a hook
#   kept _bmad-output/pipeline-snapshot.md -- predicate-differential.sh reads it
#   kept _bmad-output/planning-artifacts -- predicate-differential.sh reads its adversarial passes
#   kept _bmad-output/planning-artifacts/.artifact-writes.jsonl -- a row in it comes with an artifact write that moves F anyway, so leaving it out would keep no store

# pk_sha256 -- sha256 of stdin as 64 hex; empty output and status 1 when no working tool exists.
pk_sha256() {
  local d
  if command -v shasum >/dev/null 2>&1; then d="$(shasum -a 256 2>/dev/null)" || return 1
  elif command -v sha256sum >/dev/null 2>&1; then d="$(sha256sum 2>/dev/null)" || return 1
  else cat >/dev/null; return 1
  fi
  d="${d%% *}"
  case "$d" in *[!0-9a-f]*|'') return 1 ;; esac
  [ "${#d}" -eq 64 ] || return 1
  printf '%s\n' "$d"
}

# pk_components <dist> <base> <consumer> <theirs> -- the F input, one labelled block per component.
# A subshell body: it turns pathname expansion back on for the reconcile/ listing, and its temp
# index is removed by its own trap whatever exits.
pk_components() (
  set +f
  dist="$1"; base="$2"; cons="$3"; theirs="$4"
  b="$(git -C "$dist" rev-parse -q --verify "${base}^{commit}" 2>/dev/null)" || { echo "UNAVAILABLE base-unresolved"; exit 1; }
  t="$(git -C "$dist" rev-parse -q --verify "${theirs}^{commit}" 2>/dev/null)" || { echo "UNAVAILABLE theirs-unresolved"; exit 1; }
  printf 'base %s\ntheirs %s\n' "$b" "$t"
  refs="$( { git -C "$dist" for-each-ref --format='%(objectname) %(refname)' && git -C "$dist" rev-parse -q --verify HEAD; } 2>/dev/null | git hash-object --stdin 2>/dev/null)" \
    || { echo "UNAVAILABLE dist-refs"; exit 1; }
  printf 'dist-refs %s\n' "$refs"
  top="$(git -C "$cons" rev-parse --show-toplevel 2>/dev/null)" || { echo "UNAVAILABLE consumer-not-a-repository"; exit 1; }
  [ "$(cd "$top" 2>/dev/null && pwd -P)" = "$(cd "$cons" 2>/dev/null && pwd -P)" ] || { echo "UNAVAILABLE consumer-not-a-top-level"; exit 1; }
  idx="$(git -C "$cons" rev-parse --git-path index 2>/dev/null)" || { echo "UNAVAILABLE index-path"; exit 1; }
  case "$idx" in /*) ;; *) idx="$cons/$idx" ;; esac
  tmpi="$(mktemp "${TMPDIR:-/tmp}/pull-key-index.XXXXXX" 2>/dev/null)" || { echo "UNAVAILABLE mktemp"; exit 1; }
  trap 'rm -f "$tmpi"' EXIT
  if [ -f "$idx" ]; then cp "$idx" "$tmpi" 2>/dev/null || { echo "UNAVAILABLE index-copy"; exit 1; }
  else rm -f "$tmpi"; fi
  # The left-out paths are added and then removed: a `:(exclude)` pathspec that names an existing git-ignored
  # path makes `git add` exit 1.
  xr=("$PK_REPORT_REL" "$PK_MARKER_REL"); xi=" "
  IFS=$' \t\n'
  for f in $PK_HOOK_LOG_RELS; do xr[${#xr[@]}]="$f"; xi="$xi$f "; done
  if [ "${PK_PARTIAL:-0}" = 1 ]; then
    xr[${#xr[@]}]="$PK_REGISTER_REL"; xr[${#xr[@]}]="$PK_DECISIONS_REL"; xi="$xi$PK_REGISTER_REL $PK_DECISIONS_REL "
    printf 'partial 1\n'
  fi
  GIT_INDEX_FILE="$tmpi" git -C "$cons" add -A -- . >/dev/null 2>&1 \
    || { echo "UNAVAILABLE worktree-index"; exit 1; }
  GIT_INDEX_FILE="$tmpi" git -C "$cons" rm -q --cached --ignore-unmatch -- "${xr[@]}" >/dev/null 2>&1 \
    || { echo "UNAVAILABLE worktree-index-exclude"; exit 1; }
  tree="$(GIT_INDEX_FILE="$tmpi" git -C "$cons" write-tree 2>/dev/null)" || { echo "UNAVAILABLE worktree-tree"; exit 1; }
  printf 'consumer-tree %s\n' "$tree"
  ls="$(git -C "$cons" ls-files -s 2>/dev/null | awk -F'\t' -v x="$xi" '!index(x, " " $2 " ")' | git hash-object --stdin 2>/dev/null)" || { echo "UNAVAILABLE ls-files"; exit 1; }
  printf 'index %s\n' "$ls"
  if [ -f "$cons/.claude/.ai-dlc-version" ]; then
    printf 'stamp %s\n' "$(git hash-object --no-filters -- "$cons/.claude/.ai-dlc-version" 2>/dev/null || echo unreadable)"
  else
    printf 'stamp ABSENT\n'
  fi
  for f in "$PK_SELF_DIR"/*; do
    [ -f "$f" ] || continue
    printf 'reconcile %s %s\n' "${f##*/}" "$(git hash-object --no-filters -- "$f" 2>/dev/null || echo unreadable)"
  done
  for x in bash git awk sed grep sort comm diff cmp cat tr cut paste head find mktemp shasum sha256sum jq python3; do
    printf 'tool %s %s\n' "$x" "$(command -v "$x" 2>/dev/null || echo ABSENT)"
  done
  printf 'path %s\nbash %s\n' "${PATH:-}" "${BASH_VERSION:-}"
  printf 'locale LC_ALL=%s LANG=%s LC_COLLATE=%s LC_CTYPE=%s\n' "${LC_ALL:-}" "${LANG:-}" "${LC_COLLATE:-}" "${LC_CTYPE:-}"
)

# pk_fingerprint <dist> <base> <consumer> <theirs> -- prints `pull-key 1 <sha256>` or
# `pull-key UNAVAILABLE <why>`. Always returns 0.
pk_fingerprint() {
  local c d
  if ! c="$(pk_components "$@")"; then
    printf 'pull-key UNAVAILABLE %s\n' "${c##*UNAVAILABLE }"; return 0
  fi
  if d="$(printf '%s\n' "$c" | pk_sha256)"; then printf 'pull-key 1 %s\n' "$d"
  else printf 'pull-key UNAVAILABLE no-sha256-tool\n'; fi
  return 0
}

# pk_partial_fingerprint <dist> <base> <consumer> <theirs> -- F with the layer-adjudication register and the
# pull-decisions file left out (worktree tree and staged listing both), prefixed `pull-key-partial 1`, or
# `pull-key-partial UNAVAILABLE <why>`. The two files are the ones the model edits between a refused round
# and the next; only layer-drift reads the register and only pull.sh reads the decisions. Always returns 0.
pk_partial_fingerprint() {
  local r
  r="$(PK_PARTIAL=1 pk_fingerprint "$@")"
  printf 'pull-key-partial %s\n' "${r#pull-key }"
}

# pk_partial_ok <seed-dir> <dist> <base> <consumer> <theirs> -- 0 when <seed-dir>/FP is a computed partial
# fingerprint equal to the partial fingerprint now; else 1, with the reason in PK_WHY.
PK_WHY=""
pk_partial_ok() {
  local raw="$1" now rec
  shift
  PK_WHY="the refused round's store has no FP file"
  [ -f "$raw/FP" ] || return 1
  rec="$(cat "$raw/FP" 2>/dev/null)"
  PK_WHY="the refused round's FP file holds no computed partial fingerprint"
  case "$rec" in "pull-key-partial 1 "*) ;; *) return 1 ;; esac
  now="$(pk_partial_fingerprint "$@")"
  case "$now" in
    "pull-key-partial 1 "*) PK_WHY="the partial fingerprint moved since the refused round" ;;
    *) PK_WHY="partial fingerprint ${now#pull-key-partial }" ;;
  esac
  [ "$now" = "$rec" ] || return 1
  PK_WHY=""
}

# pk_timing <program> <SECONDS at its start> <ran|reused|seeded> -- one row in the pull driver's timing file,
# `<phase><TAB><program basename><TAB><whole seconds><TAB><how>`, when pull.sh exported AI_DLC_PULL_TIMING (the
# file) and AI_DLC_PULL_PHASE; nothing otherwise. Always 0 and never a byte on the caller's stdout or stderr. The
# subshell is what keeps a failed write's unflushed bytes out of the caller's stdout buffer (bash 3.2).
pk_timing() {
  [ -n "${AI_DLC_PULL_TIMING:-}" ] || return 0
  ( printf '%s\t%s\t%s\t%s\n' "${AI_DLC_PULL_PHASE:--}" "${1##*/}" "$((SECONDS - $2))" "$3" ) 2>/dev/null >> "$AI_DLC_PULL_TIMING"
  return 0
}

# pk_canon <args...> -- the canonical argv (see the header).
pk_canon() {
  local a prev="" h
  for a in "$@"; do
    if [ "$prev" = --bucket-rows ] || [ "$prev" = --ld-rows ] || [ "$prev" = --ud-rows ]; then
      h="$(git hash-object --no-filters -- "$a" 2>/dev/null)" || h="unreadable:$a"
      printf 'content:%q\n' "$h"
    else
      printf '%q\n' "$a"
    fi
    prev="$a"
  done
}

# pk_store <raw-dir> <out> <err> <rc> <args...> -- records one call under <raw-dir>/det/<key>/.
pk_store() {
  local raw="$1" o="$2" e="$3" rc="$4" canon key d
  shift 4
  canon="$(pk_canon "$@")" || return 1
  key="$(printf '%s\n' "$canon" | git hash-object --stdin 2>/dev/null)" || return 1
  d="$raw/det/$key"
  ( mkdir -p "$d" ) 2>/dev/null || return 1
  printf '%s\n' "$canon" > "$d/argv" && ( cp "$o" "$d/out" ) && ( cp "$e" "$d/err" ) && printf '%s\n' "$rc" > "$d/rc"
}

# pk_fetch <raw-dir> <out> <err> <args...> -- 0 and PK_RC set when <raw-dir> holds a call whose
# recorded argv EQUALS this canonical argv: its stdout and stderr are copied to <out> and <err>.
# 1 otherwise (the caller runs the detector). The argv file is compared whole, not trusted by key.
PK_RC=""
pk_fetch() {
  local raw="$1" o="$2" e="$3" canon key d rc
  shift 3
  PK_RC=""
  [ -n "$raw" ] && [ -d "$raw/det" ] || return 1
  canon="$(pk_canon "$@")" || return 1
  key="$(printf '%s\n' "$canon" | git hash-object --stdin 2>/dev/null)" || return 1
  d="$raw/det/$key"
  [ -f "$d/argv" ] && [ -f "$d/out" ] && [ -f "$d/err" ] && [ -f "$d/rc" ] || return 1
  [ "$(cat "$d/argv")" = "$canon" ] || return 1
  rc="$(cat "$d/rc")"
  case "$rc" in ''|*[!0-9]*) return 1 ;; esac
  ( cp "$d/out" "$o" ) 2>/dev/null && ( cp "$d/err" "$e" ) 2>/dev/null || return 1
  [ -n "${PK_HITLOG:-}" ] && printf 'HIT %s\n' "$key" >> "$PK_HITLOG" 2>/dev/null
  PK_RC="$rc"
  return 0
}

# pk_reuse_ok <raw-dir> <dist> <base> <consumer> <theirs> -- 0 when <raw-dir>/F is a computed F
# equal to F now.
pk_reuse_ok() {
  local raw="$1" now rec
  shift
  [ -f "$raw/F" ] || return 1
  rec="$(cat "$raw/F" 2>/dev/null)"
  case "$rec" in "pull-key 1 "*) ;; *) return 1 ;; esac
  now="$(pk_fingerprint "$@")"
  [ "$now" = "$rec" ]
}

# pk_ask_ctx <dist> <theirs> <consumer> <path> -- the pull a digest belongs to: `theirs <commit>` and
# `blob <the consumer's COMMITTED blob of path, or ->`. Every ask digest carries it, so an answer given
# for one theirs or one committed copy never answers the same row once either moves. The committed
# blob is the pre-merge state: a pull's writes stay uncommitted until deliver.
pk_ask_ctx() {
  local t b
  t="$(git -C "$1" rev-parse -q --verify "${2}^{commit}" 2>/dev/null)" || t="unresolved:$2"
  b="$(git -C "$3" rev-parse -q --verify "HEAD:$4" 2>/dev/null)" || b="-"
  printf 'theirs %s\nblob %s\n' "$t" "$b"
}

# pk_region_asks <region-file> <ask-families.tsv> <dist> <theirs> <consumer> -- one
# `family<TAB>path<TAB>digest<TAB>row` line per region row that belongs to an ASK family whose source is
# `bucket`. Rows are whitespace-normalised as emit-report.sh's norm_rows does and made unique; the path
# is the row's last field; the digest is the sha256 of the normalised row, a newline and the row's
# pk_ask_ctx. Status 1 when either file cannot be read or no sha256 tool works, so a caller never reads
# "no ask row" off a failure.
pk_region_asks() {
  local reg="$1" fam="$2" dist="$3" th="$4" cons="$5" rows row f d
  [ -r "$reg" ] && [ -r "$fam" ] || return 1
  rows="$(awk -F'\t' 'NR == FNR { if ($0 !~ /^#/ && NF >= 4 && $2 == "bucket") { n++; nm[n] = $1; re[n] = $3 } next }
           { r = $0; gsub(/[[:space:]]+/, " ", r); for (i = 1; i <= n; i++) if (r ~ re[i]) { print nm[i] "\t" r; break } }' \
           "$fam" "$reg" | LC_ALL=C sort -u)" || return 1
  [ -n "$rows" ] || return 0
  local stg rc=0
  stg="$(mktemp "${TMPDIR:-/tmp}/pull-key-asks.XXXXXX" 2>/dev/null)" || return 1
  printf '%s\n' "$rows" | cat > "$stg" || { rm -f "$stg"; return 1; }
  while IFS="$(printf '\t')" read -r f row; do
    [ -n "$row" ] || continue
    d="$( { printf '%s\n' "$row"; pk_ask_ctx "$dist" "$th" "$cons" "${row##* }"; } | pk_sha256)" || { rc=1; break; }
    printf '%s\t%s\t%s\t%s\n' "$f" "${row##* }" "$d" "$row"
  done < "$stg"
  ( rm -f "$stg" )
  return "$rc"
}

# pk_conflict_ledger <consumer> <override> <theirs commit> -- the ONE writer of a `conflict-hunk` ask-ledger
# row. For an override whose body carries merge markers it appends
# `conflict-hunk<TAB><rel><TAB><digest><TAB>markers<TAB><theirs commit>` (the full commit id pull.sh's
# pl_theirs_sha prints) to <consumer git-dir>/ai-dlc-pull/asks.tsv, first-wins per digest, and prints the digest. The digest
# is the sha256 of `conflict-hunk<TAB><rel>` and every line from each `<<<<<<< ` to its `>>>>>>> `.
# readopt-override.sh --merge calls it on every CONFLICT, whoever invoked it, so apply.sh's CONFLICT
# GUARD and `pull.sh finish` see a hunk resolved by hand. Status 1, nothing written, when no git-dir
# resolves, the body carries no marker, or no sha256 tool works.
pk_conflict_ledger() {
  local c="$1" o="$2" ca oa rel gd d
  ca="$(cd "$c" 2>/dev/null && pwd -P)" || return 1
  case "$o" in /*) ;; *) o="$c/$o" ;; esac
  oa="$(cd "${o%/*}" 2>/dev/null && pwd -P)/${o##*/}" || return 1
  rel="${oa#"$ca"/}"
  [ "$rel" != "$oa" ] || return 1
  gd="$(git -C "$ca" rev-parse --absolute-git-dir 2>/dev/null)" || return 1
  [ -n "$gd" ] && [ -d "$gd" ] || return 1
  grep -q '^<<<<<<< ' "$oa" 2>/dev/null || return 1
  d="$( { printf 'conflict-hunk\t%s\n' "$rel"; awk '/^<<<<<<< /{f=1} f{print} /^>>>>>>> /{f=0}' "$oa"; } | pk_sha256)" || return 1
  mkdir -p "$gd/ai-dlc-pull" 2>/dev/null || return 1
  if ! grep -q "	${d}	" "$gd/ai-dlc-pull/asks.tsv" 2>/dev/null; then
    printf 'conflict-hunk\t%s\t%s\tmarkers\t%s\n' "$rel" "$d" "$3" >> "$gd/ai-dlc-pull/asks.tsv" 2>/dev/null || return 1
  fi
  printf '%s\n' "$d"
}

# THE OVERRIDE RECORD, `<git-dir>/ai-dlc-pull/override-resolutions`: what a pull resolved in each override, so deliver can
# tell it from an edit of the operator's. One tab-separated row per override path:
#   <path> <O> <X> <HEAD blob> <state> <index stamp>
#   O      the operator's side, without the resolution; `?` when it is not known
#   X      the file as readopt-override.sh last left it; `-` once retired
#   HEAD   HEAD's blob for the path when the row was written, `-` for none. HEAD's blob moved: the row is void
#   state  `merged` | `stamped` | `unsure` (the two sides cannot be told apart) | `retired`
#   index  the path's index entry at the last merge, `<ctime>/<inode>`: `git checkout -- <path>` moves it
# O and X are raw blobs (`--no-filters`). pk_ovr_record is the one writer, called by readopt-override.sh; pull.sh reads
# the live rows at its dirty snapshot and at deliver.
#
# pk_merge3 <consumer> <ours> <base> <theirs> -- `git merge-file` over three blobs: writes and prints the merged blob.
# Status 1 on a conflict, 2 when a blob cannot be read or the merge did not run. With ours a file, base X and theirs O
# it is the file with the recorded change O to X taken out.
pk_merge3() {
  local t rc
  t="$(mktemp -d "${TMPDIR:-/tmp}/pull-key-merge3.XXXXXX" 2>/dev/null)" || return 2
  if ( git -C "$1" cat-file blob "$2" ) > "$t/ours" 2>/dev/null && ( git -C "$1" cat-file blob "$3" ) > "$t/base" 2>/dev/null \
     && ( git -C "$1" cat-file blob "$4" ) > "$t/theirs" 2>/dev/null; then
    ( git merge-file -p "$t/ours" "$t/base" "$t/theirs" ) > "$t/out" 2>/dev/null; rc=$?
    # merge-file exits with the conflict count, capped at 127; above it the merge did not run.
    if [ "$rc" -gt 127 ]; then rc=2
    elif [ "$rc" -gt 0 ]; then rc=1
    else ( git -C "$1" hash-object -w --no-filters "$t/out" ) 2>/dev/null || rc=2; fi
  else rc=2; fi
  ( rm -rf "$t" )
  return "$rc"
}
# pk_ovr_live <consumer> <git-dir> -- the record's rows whose HEAD blob is still HEAD's.
pk_ovr_live() {
  local f="$2/ai-dlc-pull/override-resolutions"
  [ -s "$f" ] || return 0
  awk -F'\t' '{ print "HEAD:" $1 }' "$f" | git -C "$1" cat-file --batch-check='%(objectname)' 2>/dev/null | paste - "$f" \
    | awk -F'\t' '{ h = ($1 ~ / missing$/) ? "-" : $1 } h == $5 { print substr($0, index($0, "\t") + 1) }'
}
# pk_ovr_index <consumer> <path> -- `<index blob> <ctime>/<inode>`, or `- -` with no entry.
pk_ovr_index() {
  GIT_LITERAL_PATHSPECS=1 git -C "$1" ls-files -s --debug -- "$2" 2>/dev/null | awk '
    NR == 1 { b = $2 } $1 == "ctime:" { c = $2 } { for (i = 1; i < NF; i++) if ($i == "ino:") n = $(i + 1) }
    END { if (b == "") print "- -"; else print b " " c "/" n }'
}
# pk_ovr_restored <consumer> <path> <HEAD blob> <index stamp> -- 0 when the path's index entry moved since that stamp
# while its blob is still HEAD's: git wrote the file again. A `git add` of the resolution moves the blob too.
pk_ovr_restored() {
  local b s
  [ "$4" != - ] || return 1
  read -r b s <<< "$(pk_ovr_index "$1" "$2")"
  [ "$b" = "$3" ] && [ "$s" != "$4" ]
}
# pk_ovr_sha <consumer> <blob> -- the blob's base_sha line.
pk_ovr_sha() { git -C "$1" cat-file blob "$2" 2>/dev/null | awk '/^base_sha:/ && !n++ { sub(/^base_sha:[[:space:]]*/, ""); print }'; }
# pk_ovr_unstamped <consumer> <W> <O> <X> -- 0 when W's base_sha line is O's and not X's: the file went back to before the stamp.
pk_ovr_unstamped() {
  local s
  s="$(pk_ovr_sha "$1" "$2")"
  [ "$s" = "$(pk_ovr_sha "$1" "$3")" ] && [ "$s" != "$(pk_ovr_sha "$1" "$4")" ]
}
# pk_ovr_rel <consumer> <override> -- the override's path relative to the consumer; status 1 outside it.
pk_ovr_rel() {
  local ca oa
  ca="$(cd "$1" 2>/dev/null && pwd -P)" || return 1
  oa="$(cd "$(dirname "$2")" 2>/dev/null && pwd -P)/${2##*/}" || return 1
  [ "${oa#"$ca"/}" != "$oa" ] || return 1
  printf '%s\n' "${oa#"$ca"/}"
}
# pk_ovr_blob <consumer> <override> -- the override's raw content as a written blob: W, taken before the write.
pk_ovr_blob() {
  local rel
  rel="$(pk_ovr_rel "$1" "$2")" && git -C "$1" hash-object -w --no-filters -- "$rel" 2>/dev/null
}
# pk_ovr_record <merge|stamp|retire> <consumer> <override> <W> -- writes the override's row, after the file's own write.
# Status 1, the record unchanged, when no git-dir resolves or a write fails.
pk_ovr_record() {
  local kind="$1" c="$2" w="$4" rel gd f h wf p o="" x="" ph="" st="" ix="" new r rc
  rel="$(pk_ovr_rel "$c" "$3")" && [ -n "$w" ] || return 1
  gd="$(git -C "$c" rev-parse --absolute-git-dir 2>/dev/null)" && [ -d "$gd" ] || return 1
  mkdir -p "$gd/ai-dlc-pull" 2>/dev/null || return 1
  f="$gd/ai-dlc-pull/override-resolutions"
  h="$(git -C "$c" rev-parse -q --verify "HEAD:$rel" 2>/dev/null)" || h=-
  IFS="$(printf '\t')" read -r p o x ph st ix <<< "$(pk_ovr_live "$c" "$gd" | awk -F'\t' -v p="$rel" '$1 == p')"
  case "$kind" in merge) new=merged ;; retire) new=retired ;; *) new=stamped ;; esac
  # HEAD's blob is in repository form, so W is compared with it in that form.
  wf="$(git -C "$c" cat-file blob "$w" 2>/dev/null | git -C "$c" hash-object --stdin --path="$rel" 2>/dev/null)" || return 1
  if [ "$wf" = "$h" ]; then o="$w"
  elif [ -z "$st" ]; then
    # No row, and the file already differed from HEAD: before a merge that is the operator's side; before a stamp it
    # may hold a resolution made by hand.
    if [ "$kind" = merge ]; then o="$w"; else o="?"; new=unsure; fi
  else
    r=""; rc=2
    if [ "$o" != "?" ] && [ "$x" != - ]; then r="$(pk_merge3 "$c" "$w" "$x" "$o")"; rc=$?; fi
    if [ "$kind" = retire ]; then
      [ "$rc" = 0 ] && [ "$(git -C "$c" cat-file blob "$r" 2>/dev/null | git -C "$c" hash-object --stdin --path="$rel" 2>/dev/null)" = "$h" ] || new=unsure
    elif [ "$rc" = 0 ] && [ "$r" = "$w" ]; then o="$w" # the recorded change is not in the file
    elif [ "$rc" = 0 ]; then
      [ "$kind" != merge ] || o="$r"
      [ "$st" != unsure ] || new=unsure
    elif [ "$rc" = 2 ] || [ "$kind" = merge ]; then new=unsure
    elif [ "$st" = stamped ] && pk_ovr_unstamped "$c" "$w" "$o" "$x"; then
      o="$w" # restored after that stamp, then edited on the resolved lines
    elif [ "$st" = unsure ] || { [ "$st" = merged ] && pk_ovr_restored "$c" "$rel" "$h" "$ix"; }; then new=unsure
    fi
  fi
  # A staged version that is neither HEAD's nor the file just removed is the operator's, and a retire would drop it.
  if [ "$new" = retired ]; then
    read -r r _ <<< "$(pk_ovr_index "$c" "$rel")"
    case "$r" in "$h"|"$wf"|-) : ;; *) new=unsure ;; esac
  fi
  if [ "$kind" = retire ]; then x=-; else x="$(git -C "$c" hash-object -w --no-filters -- "$rel" 2>/dev/null)" || return 1; fi
  if [ "$kind" = merge ] || [ -z "$ix" ]; then ix="$(pk_ovr_index "$c" "$rel")"; ix="${ix#* }"; fi
  { [ ! -f "$f" ] || awk -F'\t' -v p="$rel" '$1 != p' "$f"
    printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$rel" "$o" "$x" "$h" "$new" "$ix"; } > "$f.$$" 2>/dev/null && mv -f "$f.$$" "$f" 2>/dev/null \
    || { rm -f "$f.$$" 2>/dev/null; return 1; }
}

[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
[ $# -eq 4 ] || { echo "usage: pull-key.sh <dist> <base> <consumer> <theirs>" >&2; exit 2; }
pk_fingerprint "$@"
