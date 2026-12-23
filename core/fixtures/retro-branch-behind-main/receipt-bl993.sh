#!/usr/bin/env bash
# receipt-bl993.sh [retro.md] [deploy-validate.md] -- the BL-993 receipt. Deploy-validate Step 2's
# record block writes the sprint PR number, its head and its squash sha to the sprint branch, and
# retro Step 1 reads that record instead of deriving the PR head. Each cell builds a world here,
# extracts deploy-validate.md's record block and RUNS it, and asks retro-open.sh in process of an engine
# copy (never a grep of the prose).
#
# Every world is the RE-POINTED shape: the sprint branch is reset onto its own squash and committed
# on afterwards, so no sprint tree equals a trunk tree and the tree match finds nothing. A gh stub on
# PATH logs every call and exits 97, so any retro that asks gh fails and the log shows it asked.
#
#   record     the deploy-validate block, run on the re-pointed sprint branch with PR #7, its head P
#              and squash M. PASS when it prints `RECORD: PR #7 ...committed at <path>` and the
#              sprint tip holds exactly `7 P M` at that path.
#   stale      the same world's sprint branch gains a newer tip P2 after the squash M landed P, and the
#              block runs first with P2 as <pr-head>. PASS when it prints `RECORD: HARD_BLOCK content`
#              naming the merge-tree tree of M^1 and P2 and M's tree, and commits no record.
#   carry      retro Step 1 on that branch after three more commits. PASS on exactly
#              `CARRY: 4 commit(s) past PR head P (merged PR #7, from the sprint-merge record) ...`
#              (the record commit and the three) with the gh log empty.
#              (The record-less control is run.sh part 2's repointed-ghfail world: the same
#              re-pointed shape with no record reads HB-underivable after asking gh.)
#   badrecord  the same world with a hand-committed record whose squash is not on origin/main.
#              PASS when Step 1 prints `CARRY: HARD_BLOCK underivable — the sprint-merge record`
#              and the gh log is empty: a refused record is never overridden by a derivation.
#   multiline  the block's record with a blank line and a CORRECTION line appended and committed.
#              PASS when Step 1 exits 3 on `CARRY: HARD_BLOCK underivable` naming the 3 lines and
#              `record-merge 900 7 P M`, the retro branch holds only origin/main, and gh is silent.
#   statedir   record and carry with AI_DLC_STATE_DIR=state exported. PASS when the record is at the
#              default path, no `state` exists in either clone or at the sprint tip, and Step 1 carries
#              from the record with the gh log empty.
#
# Exit 0 when every cell PASSes, 1 when any FAILs, 9 when it cannot measure: no retro.md, no
# Step 1 block in it, no deploy-validate.md, or a world that did not build. The step files are $1
# and $2, else the ones found by walking up from this file in either layout. Invoked by run.sh.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY

HERE="$(cd "$(dirname "$0")" && pwd)"
RETRO="${1:-}"
DV="${2:-}"
d="$HERE"
while [ -n "$d" ] && [ "$d" != "/" ] && { [ -z "$RETRO" ] || [ -z "$DV" ]; }; do
  for l in core .claude; do
    [ -z "$RETRO" ] && [ -f "$d/$l/skills/ai-dlc/steps/retro.md" ] && RETRO="$d/$l/skills/ai-dlc/steps/retro.md"
    [ -z "$DV" ] && [ -f "$d/$l/skills/ai-dlc/steps/deploy-validate.md" ] && DV="$d/$l/skills/ai-dlc/steps/deploy-validate.md"
  done
  d="$(dirname "$d")"
done
[ -n "$RETRO" ] && [ -f "$RETRO" ] || { echo "receipt-bl993: no retro.md (given: ${1:-none}; none found above $HERE)" >&2; exit 9; }
[ -n "$DV" ] && [ -f "$DV" ] || { echo "receipt-bl993: no deploy-validate.md (given: ${2:-none}; none found above $HERE)" >&2; exit 9; }
[ -n "${RETRO_OPEN:-}" ] && [ -f "$RETRO_OPEN" ] || { echo "receipt-bl993: RETRO_OPEN (retro-open.sh) is not set to a file" >&2; exit 9; }
grep -q '^# retro Step 1: cut the retro branch' "$RETRO_OPEN" || { echo "receipt-bl993: $RETRO_OPEN has no '# retro Step 1:' block" >&2; exit 9; }
command -v git >/dev/null 2>&1 || { echo "receipt-bl993: git not on PATH" >&2; exit 9; }

W="$(mktemp -d)" || exit 9
W="$(cd "$W" && pwd -P)"
trap 'rm -rf "$W"' EXIT
SB=ai-dlc/sprint-900
REC=_bmad-output/implementation-artifacts/s900/sprint-pr-merge.txt
fail=0
die() { echo "receipt-bl993: $1" >&2; exit 9; }
gi() { git -c init.defaultBranch=main init -q "$1" && cfg "$1"; }
cfg() { git -C "$1" config user.email r@example.com && git -C "$1" config user.name Receipt \
        && git -C "$1" config commit.gpgsign false; }
cm() { git -C "$1" add -A && git -C "$1" commit -q -m "$2"; }

mkdir -p "$W/gh" || exit 9
cat > "$W/gh/gh" <<'STUB'
#!/bin/bash
printf '%s\n' "$*" >> "$(dirname "$0")/calls"
exit 97
STUB
chmod +x "$W/gh/gh" || exit 9

# retro-open.sh is asked IN PROCESS (rop_main) of an engine copy at $W/eng/core/scripts, which run.sh's pre-wrap gate
# has already found wrapped.
ENG="$W/eng/core/scripts"
mkdir -p "$ENG" && cp "$RETRO_OPEN" "$ENG/retro-open.sh" || die "could not copy retro-open.sh to the engine copy $ENG"
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$ENG/retro-open.sh" || die "inproc_load of $ENG/retro-open.sh failed (not the wrapped rop_main?)"
DVRUN="$(dirname "$RETRO_OPEN")/deploy-validate-run.sh"
[ -f "$DVRUN" ] || { echo "receipt-bl993: deploy-validate-run.sh is not beside $RETRO_OPEN" >&2; exit 9; }
{ awk '/^# deploy-validate Step 2: record the sprint-PR merge$/{on=1} on && /^```$/{exit} on{print}' "$DV" \
    | sed -e "s@bash scripts/ai-dlc/deploy-validate-run.sh@bash $DVRUN@"; } > "$W/record.tmpl"

# world <name> <block|bad> -> builds $W/<name>-c (the retro clone) and sets P, M, ROUT. A non-empty
# SD is the AI_DLC_STATE_DIR the record block and Step 1 run under; empty leaves it unset.
SD=""
STALE=""
world() {
  local n="$1" mode="$2" s="$W/$1-src" r="$W/$1-remote.git" dc="$W/$1-d"
  mkdir -p "$s/gl" || die "$n: mkdir"
  gi "$s" || die "$n: init"
  printf 'REVISION 1\n' > "$s/gl/log.md"; cm "$s" C1 || die "$n: C1"
  git -C "$s" checkout -q -b "$SB" || die "$n: branch"
  printf 'REVISION 1\nREVISION 2\n' > "$s/gl/log.md"; cm "$s" "PR head" || die "$n: P"
  P="$(git -C "$s" rev-parse HEAD)"
  git -C "$s" checkout -q main && git -C "$s" merge -q --squash "$SB" >/dev/null 2>&1 && cm "$s" "squash" || die "$n: squash"
  M="$(git -C "$s" rev-parse HEAD)"
  P2=""
  if [ -n "$STALE" ]; then
    git -C "$s" checkout -q "$SB" && printf 'REVISION 1\nREVISION 2\nREVISION 3\n' > "$s/gl/log.md" \
      && cm "$s" "newer local tip" && P2="$(git -C "$s" rev-parse HEAD)" && git -C "$s" checkout -q main || die "$n: stale tip"
  fi
  git clone -q --bare "$s" "$r" 2>/dev/null || die "$n: bare clone"
  git -C "$r" update-ref refs/keep/p "$P" || die "$n: keep ref"
  git clone -q "file://$r" "$dc" 2>/dev/null && cfg "$dc" || die "$n: deploy clone"
  git -C "$dc" checkout -q -b "$SB" "origin/$SB" && git -C "$dc" reset -q --hard "$M" || die "$n: re-point"
  ROUT=""; SOUT=""; SREC=""
  if [ -n "$P2" ]; then
    sed -e 's@<N>@900@g' -e 's@<pr-number>@7@g' -e "s@<pr-head>@$P2@g" -e "s@<squash>@$M@g" \
      "$W/record.tmpl" > "$W/$n-stale.sh" || die "$n: stale block"
    SOUT="$( cd "$dc" && env AI_DLC_PROJECT_ROOT="$dc" bash "$W/$n-stale.sh" 2>&1 )"
    SREC="$(git -C "$dc" show "HEAD:$REC" 2>/dev/null)"
  fi
  case "$mode" in
    block|multi)
      sed -e 's@<N>@900@g' -e 's@<pr-number>@7@g' -e "s@<pr-head>@$P@g" -e "s@<squash>@$M@g" \
        "$W/record.tmpl" > "$W/$n-record.sh" || die "$n: record block"
      ROUT="$( cd "$dc" && env AI_DLC_PROJECT_ROOT="$dc" ${SD:+AI_DLC_STATE_DIR="$SD"} bash "$W/$n-record.sh" 2>&1 )"
      if [ "$mode" = multi ]; then
        printf '\nCORRECTION (hand-appended): the PR head above is the head as merged.\n' >> "$dc/$REC" \
          && cm "$dc" "hand-appended correction" || die "$n: correction"
      fi ;;
    bad)
      mkdir -p "$dc/$(dirname "$REC")" && printf '7 %s %s\n' "$P" 0123456789abcdef0123456789abcdef01234567 > "$dc/$REC" \
        && cm "$dc" "hand-written record" || die "$n: bad record" ;;
  esac
  for k in 1 2 3; do echo "$k" > "$dc/post-$k.txt"; cm "$dc" "post-squash $k" || die "$n: post $k"; done
  git -C "$dc" push -q origin "+$SB" 2>/dev/null || die "$n: push sprint"
  git -C "$s" checkout -q main && echo t > "$s/t.txt" && cm "$s" "trunk after" || die "$n: trunk"
  git -C "$r" fetch -q "$s" +main:main 2>/dev/null || die "$n: remote advance"
  git clone -q "file://$r" "$W/$n-c" 2>/dev/null && cfg "$W/$n-c" || die "$n: retro clone"
  git -C "$W/$n-c" checkout -q -b "$SB" "origin/$SB" || die "$n: sprint checkout"
  git -C "$W/$n-c" fetch -q origin refs/keep/p 2>/dev/null && git -C "$W/$n-c" cat-file -e "$P^{commit}" || die "$n: PR head not local"
}
step1() { # <name> -> Step 1's output; the gh log is $W/gh/calls
  rm -f "$W/gh/calls"
  ( cd "$W/$1-c" && { [ -z "$SD" ] || export AI_DLC_STATE_DIR="$SD"; } \
      && PATH="$W/gh:$PATH" inproc_run "$ENG/retro-open.sh" rop_main "$SB" 900 2>&1 )
}
ghcalls() { if [ -s "$W/gh/calls" ]; then echo asked; else echo silent; fi; }

# ---- record + carry ---------------------------------------------------------------------------
if [ ! -s "$W/record.tmpl" ]; then
  echo "CELL record FAIL $DV has no '# deploy-validate Step 2: record the sprint-PR merge' block"; fail=1
  echo "CELL carry FAIL no record block to write the record retro Step 1 reads"; fail=1
  echo "CELL stale FAIL no record block to refuse a PR head the squash did not land"; fail=1
else
  STALE=1; world rec block; STALE=""
  mt="$(git -C "$W/rec-d" merge-tree --write-tree "$M^1" "$P2" 2>/dev/null | sed -n 1p)"
  st="$(git -C "$W/rec-d" rev-parse "$M^{tree}")"
  if [ -n "$P2" ] && [ "$mt" != "$st" ] \
      && grep -qxF "RECORD: HARD_BLOCK content — merging PR head $P2 into $M^1 gives tree $mt (merge-tree exit 0), the squash $M has tree $st: the squash did not land this head" <<<"$SOUT" \
      && [ -z "$SREC" ]; then
    echo "CELL stale PASS a PR head newer than the content the squash landed is refused naming both trees, and no record is committed"
  else
    echo "CELL stale FAIL block printed [$(grep -m1 '^RECORD: ' <<<"$SOUT" || echo 'no RECORD line')], tip holds [${SREC:-nothing}], trees ${mt:-none} vs ${st:-none}"; fail=1
  fi
  have="$(git -C "$W/rec-c" show "origin/$SB:$REC" 2>/dev/null)"
  if grep -qxF "RECORD: PR #7 head $P squash $M committed at $REC" <<<"$ROUT" && [ "$have" = "7 $P $M" ]; then
    echo "CELL record PASS the deploy-validate block committed '7 <head> <squash>' at $REC on the sprint branch"
  else
    echo "CELL record FAIL block printed [$(grep -m1 '^RECORD: ' <<<"$ROUT" || echo 'no RECORD line')], tip holds [${have:-nothing}]"; fail=1
  fi
  cout="$(step1 rec)"; g="$(ghcalls)"
  want="CARRY: 4 commit(s) past PR head $P (merged PR #7, from the sprint-merge record) carried onto the retro branch"
  if grep -qxF "$want" <<<"$cout" && [ "$g" = silent ]; then
    echo "CELL carry PASS Step 1 carried the record commit and 3 more from the PR head the record names, and never asked gh"
  else
    echo "CELL carry FAIL gh $g; $(grep -m1 '^CARRY: ' <<<"$cout" || echo 'no CARRY line')"; fail=1
  fi
fi

# ---- badrecord --------------------------------------------------------------------------------
world bad bad
cout="$(step1 bad)"; g="$(ghcalls)"
if grep -q '^CARRY: HARD_BLOCK underivable — the sprint-merge record' <<<"$cout" && [ "$g" = silent ]; then
  echo "CELL badrecord PASS a record whose squash is not on origin/main is refused by name, and gh is never asked"
else
  echo "CELL badrecord FAIL gh $g; $(grep -m1 '^CARRY: ' <<<"$cout" || echo 'no CARRY line')"; fail=1
fi
# ---- multiline --------------------------------------------------------------------------------
if [ -s "$W/record.tmpl" ]; then
  world ml multi
  cout="$(step1 ml)"; mrc=$?; g="$(ghcalls)"
  cl="$(grep -m1 '^CARRY: ' <<<"$cout")"
  rb="$(git -C "$W/ml-c" rev-parse -q --verify ai-dlc/retro/sprint-900 2>/dev/null)"
  om="$(git -C "$W/ml-c" rev-parse origin/main)"
  if grep -qxF "RECORD: PR #7 head $P squash $M committed at $REC" <<<"$ROUT" && [ "$mrc" = 3 ] \
      && grep -q '^CARRY: HARD_BLOCK underivable — the sprint-merge record at the sprint tip is refused: the record has 3 lines and its line 1 is a well-formed record' <<<"$cl" \
      && grep -qF "record-merge 900 7 $P $M" <<<"$cl" && [ "$rb" = "$om" ] && [ "$g" = silent ]; then
    echo "CELL multiline PASS a record with a correction appended after the writer's line is refused (exit 3) with the record-merge re-run from line 1, nothing carried, gh never asked"
  else
    echo "CELL multiline FAIL exit $mrc, gh $g, retro branch ${rb:-absent} vs origin/main $om; ${cl:-no CARRY line}"; fail=1
  fi
else
  echo "CELL multiline FAIL no record block to write the record the correction is appended to"; fail=1
fi
# ---- statedir ---------------------------------------------------------------------------------
if [ -s "$W/record.tmpl" ]; then
  SD=state
  world sd block
  have="$(git -C "$W/sd-c" show "origin/$SB:$REC" 2>/dev/null)"
  cout="$(step1 sd)"; g="$(ghcalls)"
  SD=""
  moved="$(git -C "$W/sd-c" ls-tree --name-only "origin/$SB" state)"
  for k in d c; do [ ! -e "$W/sd-$k/state" ] || moved="$moved sd-$k/state"; done
  want="CARRY: 4 commit(s) past PR head $P (merged PR #7, from the sprint-merge record) carried onto the retro branch"
  if [ "$have" = "7 $P $M" ] && [ -z "$moved" ] && grep -qxF "$want" <<<"$cout" && [ "$g" = silent ]; then
    echo "CELL statedir PASS with AI_DLC_STATE_DIR=state exported the record is written and read at the default path and nothing is created at state/"
  else
    echo "CELL statedir FAIL the default path holds [${have:-nothing}], created at state/ [${moved:-nothing}], gh $g; $(grep -m1 '^CARRY: ' <<<"$cout" || echo 'no CARRY line')"; fail=1
  fi
else
  echo "CELL statedir FAIL no record block to run under a non-default AI_DLC_STATE_DIR"; fail=1
fi
exit "$fail"
