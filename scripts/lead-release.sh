#!/usr/bin/env bash
# lead-release.sh -- the lead's release steps, from member commits to a verified landing. Distribution-only.
#
# Usage:
#   lead-release.sh stamp [--version V] --branch B [--on <unlanded stamp sha>] [--subject-file F]
#                         [--consumer-candidate <id>]... [--not-discharged <id>]... <member sha>...
#       build the release commit in <home>/B/tree; without --version the release is unversioned; the two id options
#       write `Consumer candidate: <id>` and `Not-discharged: <id>` into the message as given
#   lead-release.sh precheck [--release <branch>]
#       run scripts/pregate-self-check.sh in the release worktree; log, exit and times go to files
#   lead-release.sh push [--release <branch>]
#       check, then print the one push line to run after the advisor call; this program never pushes
#   lead-release.sh verify-push [--release <branch>] [--accept-absent <fixture>]...
#       judge the finished push from its log, its exit file and the remote
#   lead-release.sh merge [--release <branch>]
#       find or open the pull request, squash-merge it, fetch
#   lead-release.sh landed [--release <branch>] [--no-detach] [--next-id <BL-n>] [--roster-file F] --handoff-dir D
#       check the landing from the remote, detach the main checkout there, write the handoff files
#   lead-release.sh window open [--release <branch>] --confirmed <session>...
#   lead-release.sh window close [--release <branch>] [--abandon]
#   lead-release.sh window status
#       hold the main checkout at a release that edits the push hook
#   lead-release.sh restack [--release <branch>] --branch <new B> [--version V]
#       move the stamp to the present origin/main; when its tree changes there, stamp its members again and void it;
#       --version gives that new stamp another version than the recorded one
#   lead-release.sh void [--release <branch>]
#       mark the stamp void and remove its worktree, which must be clean
#   lead-release.sh status [--release <branch>]
#
# --release names a release by its branch; it may be left out while exactly one release holds a worktree.
# <home> is $AI_DLC_RELEASE_HOME, default ~/.cache/ai-dlc/releases.
# Exit: 0 done or passed, 1 refused (`lead-release: REFUSED <row id>: ...`), 2 usage or cannot run.

LR_TAB="$(printf '\t')"
LR_PH=VERSION_PLACEHOLDER
LR_STATUS_PH='^(<br>)?[*][*](LANDED|PARTIAL).*vVERSION_PLACEHOLDER'
LR_ABSENT=lead-release-absent-control
LR_BUILDING=0
LR_AGAIN=""
LR_TMP=""

# --- output -----------------------------------------------------------------------------------------------
lr_say() { printf 'lead-release: %s\n' "$*"; }
lr_reading() { local n="$1"; shift; printf 'lead-release: READING %s: %s\n' "$n" "$*"; }
lr_die() { printf 'lead-release: cannot run: %s\n' "$*" >&2; lr_undo; exit 2; }
lr_refuse() { # <row id> <what> <control> [<remedy>]
  printf 'lead-release: REFUSED %s: %s\n' "$1" "$2" >&2
  printf 'lead-release:   control: %s\n' "$3" >&2
  [ -z "${4:-}" ] || printf 'lead-release:   remedy: %s\n' "$4" >&2
  lr_undo
  exit 1
}
lr_undo() { # a refused or failed stamp leaves no worktree behind
  [ "$LR_BUILDING" = 1 ] || return 0
  LR_BUILDING=0
  lr_drop_unstamped_tree
}

# --- small helpers ----------------------------------------------------------------------------------------
lr_awk() { LC_ALL=C awk "$@"; }
lr_short() { printf '%s' "${1:0:9}"; }
lr_first() { # <file>: LR_LINE = its first line, empty when there is none
  LR_LINE=""
  [ -f "$1" ] || return 0
  IFS= read -r LR_LINE < "$1" || :
}
lr_empty_dir() { # <dir>: delete the plain files directly in it, then the directory
  [ -n "${1:-}" ] && [ -d "$1" ] || return 0
  find "$1" -maxdepth 1 -type f -delete && rmdir "$1"
}
lr_drop_parts() {
  local d
  for d in "$LR_W/parts"/*/; do [ ! -d "$d" ] || lr_empty_dir "${d%/}"; done
  lr_empty_dir "$LR_W/parts"
}
lr_walk_up() { # <dir>: print the nearest directory at or above it that holds the distribution's markers
  local d="$1"
  while [ "$d" != / ] && [ -n "$d" ]; do
    if [ -f "$d/VERSION" ] && [ -f "$d/scripts/validate-release-version.sh" ]; then printf '%s\n' "$d"; return 0; fi
    d="$(dirname "$d")"
  done
  return 1
}

lr_init() { # LR_R the main checkout, LR_COMMON the common git dir, LR_HOME the state directory, LR_TMP scratch
  local self root
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_PREFIX
  self="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  root="$(lr_walk_up "$self")" || root=""
  [ -n "$root" ] || lr_die "no distribution root (VERSION beside scripts/validate-release-version.sh) above $self"
  LR_TMP="$(mktemp -d)" || LR_TMP=""
  [ -n "$LR_TMP" ] || lr_die "mktemp failed"
  ( git -C "$root" worktree list --porcelain ) > "$LR_TMP/wt" || lr_die "$root is not a git work tree"
  lr_first "$LR_TMP/wt"
  LR_R="${LR_LINE#worktree }"
  [ -d "$LR_R" ] || lr_die "the main checkout could not be found from $root"
  LR_COMMON="$(exec git -C "$LR_R" rev-parse --path-format=absolute --git-common-dir)" || LR_COMMON=""
  [ -d "$LR_COMMON" ] || lr_die "the common git directory of $LR_R could not be found"
  LR_HOME="${AI_DLC_RELEASE_HOME:-${HOME:-}/.cache/ai-dlc/releases}"
  case "$LR_HOME" in /*) ;; *) lr_die "the release home '$LR_HOME' is not an absolute path" ;; esac
  mkdir -p "$LR_HOME" || lr_die "$LR_HOME could not be made"
  LR_LOCK="$LR_HOME/.window"
}

lr_set_release() { # <state dir>
  LR_W="$1"
  LR_WT="$LR_W/tree"
  lr_first "$LR_W/branch"; LR_B="$LR_LINE"
  lr_first "$LR_W/base"; LR_BASE="$LR_LINE"
  lr_first "$LR_W/version"; LR_V="$LR_LINE"
  lr_first "$LR_W/on"; LR_ON="$LR_LINE"
  lr_first "$LR_W/stamp"; LR_STAMP="$LR_LINE"
  LR_TREE="$(exec git -C "$LR_R" rev-parse --verify --quiet "${LR_STAMP}^{tree}")" || LR_TREE=""
  [ -n "$LR_B" ] && [ -n "$LR_BASE" ] && [ -n "$LR_TREE" ] || lr_die "the state in $LR_W does not name a branch, a base and a stamp this repository holds"
}
lr_stamp_held() { # <state dir>: 0 when this repository holds the stamp that directory names
  lr_first "$1/stamp"
  [ -n "$LR_LINE" ] && ( git -C "$LR_R" cat-file -e "${LR_LINE}^{commit}" ) 2>/dev/null
}
lr_select() { # <branch or empty>
  local want="$1" d nm b held n=0 hit="" all=""
  for d in "$LR_HOME"/*/; do
    d="${d%/}"; nm="${d##*/}"
    case "$nm" in *.void-*) continue ;; esac
    [ -f "$d/stamp" ] || continue
    lr_first "$d/branch"; b="$LR_LINE"; held=0
    if lr_stamp_held "$d"; then held=1; all="$all $b"; fi
    if [ -n "$want" ]; then
      [ "$nm" = "$want" ] || [ "$b" = "$want" ] || continue
    else
      [ "$held" = 1 ] && [ -d "$d/tree" ] || continue
    fi
    n=$((n + 1)); hit="$d"
  done
  if [ "$n" != 1 ]; then
    if [ -n "$want" ]; then lr_die "$n releases answer to --release $want; stamped:${all:- none}"; fi
    lr_die "$n releases hold a worktree, so --release <branch> is needed; stamped:${all:- none}"
  fi
  lr_set_release "$hit"
}

lr_refs() { # <branch>: LR_RMAIN and LR_RB as the remote holds them now, from one read
  local sha ref
  LR_RMAIN=""; LR_RB=""; LR_RN=0
  ( git -C "$LR_R" ls-remote origin refs/heads/main "refs/heads/$1" "refs/heads/$LR_ABSENT" ) > "$LR_TMP/refs" || lr_die "origin could not be read"
  while read -r sha ref; do
    case "$ref" in
      refs/heads/main) LR_RMAIN="$sha" ;;
      "refs/heads/$LR_ABSENT") LR_RN=$((LR_RN + 1)) ;;
    esac
    [ "$ref" != "refs/heads/$1" ] || LR_RB="$sha"
  done < "$LR_TMP/refs"
  [ -n "$LR_RMAIN" ] || lr_die "origin holds no refs/heads/main"
}
lr_fetch_main() { # <sha it must bring>
  local n=0
  while [ "$n" -lt 5 ]; do
    [ "$n" = 0 ] || sleep 2
    n=$((n + 1))
    if ( git -C "$LR_R" fetch -q origin main ) && ( git -C "$LR_R" cat-file -e "${1}^{commit}" ); then return 0; fi
    lr_reading fetch "try $n of 5 did not bring $1"
  done
  lr_die "origin/main ($1) could not be fetched; run the same command again"
}

lr_drop_unstamped_tree() { # the worktree of a stamp that was never finished, which holds only what this program built
  local top
  [ -d "$LR_W/tree" ] || return 0
  [ ! -f "$LR_W/stamp" ] || return 0
  top="$(exec git -C "$LR_W/tree" rev-parse --show-toplevel)" || top=""
  if [ ! -f "$LR_W/tree/.git" ] || [ "${top##*/}" != tree ] || [ ! "$top" -ef "$LR_W/tree" ]; then
    printf 'lead-release: %s is not a worktree of this repository; it is left as it is\n' "$LR_W/tree" >&2; return 1
  fi
  ( git -C "$LR_W/tree" reset -q --hard ) && ( git -C "$LR_W/tree" clean -fdq ) \
    && ( git -C "$LR_R" worktree remove "$LR_W/tree" ) \
    || { printf 'lead-release: the unfinished worktree %s could not be removed\n' "$LR_W/tree" >&2; return 1; }
}
lr_clean_state() { # <dir>: LR_WHY = why it is not a clean checkout, empty when it is
  local s
  LR_WHY=""
  s="$(export GIT_OPTIONAL_LOCKS=0; exec git -C "$1" status --porcelain --untracked-files=normal)" || { LR_WHY="git status failed in $1"; return 0; }
  [ -z "$s" ] || LR_WHY="$1 is not clean: ${s%%$'\n'*}"
}
lr_tree_state() { # LR_WHY = why the release worktree is not the stamp, empty when it is
  local h
  LR_WHY=""
  [ -f "$LR_WT/.git" ] || { LR_WHY="the release worktree $LR_WT is gone"; return 0; }
  h="$(exec git -C "$LR_WT" rev-parse HEAD)" || h=""
  if [ "$h" != "$LR_STAMP" ]; then LR_WHY="HEAD of $LR_WT is ${h:-unreadable}, not the stamp $LR_STAMP"; return 0; fi
  lr_clean_state "$LR_WT"
}
lr_exit_of() { # <exit file>: LR_RC = its number, or absent, or malformed
  LR_RC=absent
  [ -f "$1" ] || return 0
  LR_RC="$(lr_awk 'NR == 1 { v = $0 } END { if (NR == 1 && v ~ /^[0-9]+$/) print v; else print "malformed" }' "$1")"
}

# --- ledger parts -----------------------------------------------------------------------------------------
# A ledger file is cut at its headings into one file per part under <work>/parts. The index of a cut holds, tab
# separated: part file, key, trailing blank lines, other lines, verify lines, landed (0|1), object id, key without
# its occurrence number. A part file ends at its last line that is not blank.
LR_CUT_AWK='
function done() { close(f); printf "%s\t%s\t%d\t%d\t%d\t%d\t%s\n", f, key, bl, n, vf, ld, id }
function open(k) { f = sprintf("%s/%06d", D, seq++); printf "" > f; id = k; occ[k]++; key = (occ[k] > 1) ? k "#" occ[k] : k; bl = 0; n = 0; vf = 0; ld = 0 }
BEGIN { open("@prelude") }
{
  cut = 0
  if (KIND == "N") { if ($0 ~ /^### /) { cut = 1; k = $0 } }
  else if ($0 ~ /^## /) {
    cut = 1; k = $0
    if (KIND == "C" && match($0, /^## \[[^]]*\]/)) k = substr($0, 4, RLENGTH - 3)
    else if (KIND == "B" && match($0, /^## BL-[0-9]+/)) k = substr($0, 4, RLENGTH - 3)
  }
  if (cut) { done(); gsub(/\t/, " ", k); open(k) }
  if ($0 == "") { bl++; next }
  while (bl > 0) { print "" > f; bl-- }
  print $0 > f; n++
  if ($0 ~ /^verify:/) vf++
  if ($0 ~ /^(<br>)?[*][*]LANDED [(]v[0-9]/) ld = 1
}
END { done() }'
LR_JOIN_AWK='
{ while ((r = (getline l < $PC)) > 0) print l
  if (r < 0) exit 3
  close($PC); for (i = 0; i < $BC; i++) print "" }'

lr_cut() { # <kind C|B|N> <file> <name for messages>: LR_D = the directory holding its parts and index
  local kind="$1" src="$2" name="$3" h a b
  h="$(exec git -C "$LR_R" hash-object --no-filters "$src")" || h=""
  [ -n "$h" ] || lr_die "$src could not be read"
  LR_D="$LR_W/parts/$kind.$h"
  [ ! -f "$LR_D/index" ] || return 0
  mkdir -p "$LR_D" || lr_die "$LR_D could not be made"
  lr_awk -v D="$LR_D" -v KIND="$kind" "$LR_CUT_AWK" < "$src" > "$LR_D/rows" || lr_die "$name could not be cut into parts"
  cut -f1 "$LR_D/rows" > "$LR_D/names"
  ( git -C "$LR_R" hash-object --no-filters --stdin-paths ) < "$LR_D/names" > "$LR_D/ids" || lr_die "the parts of $name could not be hashed"
  lr_awk -v PC=1 -v BC=3 -F'\t' "$LR_JOIN_AWK" "$LR_D/rows" > "$LR_D/joined" || lr_die "the parts of $name could not be read back"
  if ! ( cmp -s "$LR_D/joined" "$src" ); then
    a="$(wc -c < "$src")"; b="$(wc -c < "$LR_D/joined")"
    lr_empty_dir "$LR_D"
    lr_refuse S10 "the parts of $name do not join back to its bytes" "$((a)) bytes in the file, $((b)) bytes joined" \
      "a file with no newline at its end, or with a NUL byte, reads so; its owner repairs it"
  fi
  lr_awk -F'\t' -v OFS='\t' 'F == 1 { h[++n] = $0; next } { print $1, $2, $3, $4, $5, $6, h[FNR], $7; m++ } END { if (m != n) exit 3 }' \
    F=1 "$LR_D/ids" F=2 "$LR_D/rows" > "$LR_D/index.new" || lr_die "the index of $name could not be built"
  mv "$LR_D/index.new" "$LR_D/index"
}
lr_extract() { # <commit> <path> <file>: an absent path gives an empty file
  : > "$3"
  ( git -C "$LR_R" cat-file -e "${1}:${2}" ) 2>/dev/null || return 0
  ( git -C "$LR_R" cat-file blob "${1}:${2}" ) > "$3" || lr_die "${1}:${2} could not be read"
}
lr_cut_rev() { # <kind> <commit> <path>: LR_D = its parts
  mkdir -p "$LR_W/parts" || lr_die "$LR_W/parts could not be made"
  lr_extract "$2" "$3" "$LR_W/parts/source"
  lr_cut "$1" "$LR_W/parts/source" "$3 at $(lr_short "$2")"
  rm -f "$LR_W/parts/source"
}
# <parent index> <member index>: the member's own change, one row per key: op (A added, C changed, D removed), key,
# member part, trailing blanks, member id, parent part, parent id, the key before it in the member
lr_delta() {
  lr_awk -F'\t' -v OFS='\t' '
    F == 1 { P[$2] = $1; H[$2] = $7; O[++n] = $2; next }
    { S[$2] = 1
      if (!($2 in H)) print "A", $2, $1, $3, $7, "-", "-", (prev == "" ? "-" : prev)
      else if (H[$2] != $7) print "C", $2, $1, $3, $7, P[$2], H[$2], (prev == "" ? "-" : prev)
      prev = $2 }
    END { for (i = 1; i <= n; i++) if (!(O[i] in S)) print "D", O[i], "-", 0, "-", P[O[i]], H[O[i]], "-" }' F=1 "$1" F=2 "$2"
}
lr_member_delta() { # <kind> <path> <member> <output>: LR_MD and LR_PD are the two cuts; empty output when equal
  local a b
  : > "$4"; LR_MD=""; LR_PD=""
  a="$(exec git -C "$LR_R" rev-parse --verify --quiet "${3}:${2}")" || a=""
  b="$(exec git -C "$LR_R" rev-parse --verify --quiet "${3}^:${2}")" || b=""
  [ "$a" != "$b" ] || return 0
  lr_cut_rev "$1" "${3}^" "$2"; LR_PD="$LR_D"
  lr_cut_rev "$1" "$3" "$2"; LR_MD="$LR_D"
  lr_delta "$LR_PD/index" "$LR_MD/index" > "$4" || lr_die "the change of $(lr_short "$3") to $2 could not be read"
}

# --- building the ledgers ---------------------------------------------------------------------------------
# A list under construction holds, tab separated: key, part file, trailing blank lines, object id, who wrote it.
lr_new_file() { mkdir -p "$LR_W/parts/new"; LR_NEWN=$((${LR_NEWN:-0} + 1)); LR_NEW="$LR_W/parts/new/$LR_NEWN"; }
lr_hash() { LR_H="$(exec git -C "$LR_R" hash-object --no-filters "$1")" || LR_H=""; [ -n "$LR_H" ] || lr_die "$1 could not be hashed"; }
lr_list_start() { lr_awk -F'\t' -v OFS='\t' '{ print $2, $1, $3, $7, "base" }' "$1" > "$2"; }
lr_list_find() { # <list> <key>: LR_CF, LR_CH, LR_CO = file, id and writers of that key, empty when it is not there
  LR_CF=""; LR_CH=""; LR_CO=""
  K="$2" lr_awk -F'\t' '$1 == ENVIRON["K"] { print $2 "\t" $4 "\t" $5; exit }' "$1" > "$LR_TMP/find" || lr_die "$1 could not be searched"
  IFS="$LR_TAB" read -r LR_CF LR_CH LR_CO < "$LR_TMP/find" || :
}
lr_list_edit() { # <list> <op set|drop|append|after> <key> [<file> <blanks> <id> <who> [<after key>]]
  K="$3" PF="${4:-}" PB="${5:-0}" PH="${6:-}" PW="${7:-}" AK="${8:-}" lr_awk -F'\t' -v OFS='\t' -v OP="$2" '
    function row() { return ENVIRON["K"] OFS ENVIRON["PF"] OFS b OFS ENVIRON["PH"] OFS ENVIRON["PW"] }
    BEGIN { b = ENVIRON["PB"] + 0; if (OP != "set" && b < 1) b = 1 }
    { L[NR] = $0; k[NR] = $1; if ($1 == ENVIRON["AK"]) at = NR; if (!top && substr($1, 1, 1) == "[") top = NR }
    END {
      if (OP == "after" && !at) at = top ? top - 1 : NR
      for (i = 1; i <= NR; i++) {
        $0 = L[i]
        if (OP == "drop" && k[i] == ENVIRON["K"]) continue
        if (OP == "set" && k[i] == ENVIRON["K"]) { b = $3; print row(); continue }
        if ((OP == "append" && i == NR || OP == "after" && i == at) && $3 < 1 && $4 != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391") $3 = 1
        print
        if (OP == "after" && i == at) print row()
      }
      if (OP == "append" || OP == "after" && at == 0) print row()
    }' "$1" > "$1.new" && mv "$1.new" "$1" || lr_die "the list $1 could not be edited"
}
lr_merge3() { # <ours> <base> <theirs>: 0 and LR_NEW when the merge is clean
  local rc
  lr_new_file
  ( git merge-file -p "$1" "$2" "$3" ) > "$LR_NEW" 2>/dev/null; rc=$?
  [ "$rc" = 0 ]
}
lr_apply() { # <list> <delta> <member short> <row id> <path>: put one member's own changes on the list
  local op key mf mb mh pf ph prev who
  while IFS="$LR_TAB" read -r op key mf mb mh pf ph prev; do
    case "$key" in "[$LR_PH]"*) continue ;; esac
    lr_list_find "$1" "$key"
    if [ "$op" = A ]; then
      [ -z "$LR_CH" ] || lr_refuse "$4" "$5: $key is added by member $3 and is already there from $LR_CO" "the part from $LR_CO has id $LR_CH, the member's $mh" \
        "the owner of $3 takes another id, or builds on the other's commit"
      if [ "$5" = CHANGELOG.md ]; then lr_list_edit "$1" after "$key" "$mf" "$mb" "$mh" "$3" "$prev"
      else lr_list_edit "$1" append "$key" "$mf" "$mb" "$mh" "$3"; fi
      continue
    fi
    who="$3"; [ "$LR_CO" = base ] || who="$LR_CO,$3"
    [ -n "$LR_CH" ] || lr_refuse "$4" "$5: $key is changed by member $3 and is no longer there: the base or an earlier member removed it" "its parent's part has id $ph" \
      "the owner of $3 rebases it"
    if [ "$LR_CH" = "$ph" ]; then
      if [ "$op" = D ]; then lr_list_edit "$1" drop "$key"; else lr_list_edit "$1" set "$key" "$mf" "$mb" "$mh" "$who"; fi
    elif [ "$op" = D ]; then
      lr_refuse "$4" "$5: $key is removed by member $3 and changed by $LR_CO" "ids: parent $ph, now $LR_CH" "the two owners settle it in one commit"
    elif lr_merge3 "$LR_CF" "$pf" "$mf"; then
      lr_hash "$LR_NEW"
      lr_list_edit "$1" set "$key" "$LR_NEW" "$mb" "$LR_H" "$who"
      lr_reading merged "$5: $key is changed by $LR_CO and $3; the three-way merge is clean"
    else
      lr_refuse "$4" "$5: $key is changed by both $LR_CO and $3, and the three-way merge is not clean" "ids: parent $ph, $LR_CO $LR_CH, $3 $mh" \
        "one of the two owners builds on the other's commit"
    fi
  done < "$2"
}
lr_list_write() { # <list> <file> <trailing blanks, or - to keep them>
  lr_awk -F'\t' -v OFS='\t' -v T="$3" '{ L[NR] = $0 } END { for (i = 1; i <= NR; i++) { $0 = L[i]; if (i == NR && T != "-") $3 = T; print } }' "$1" > "$1.out" \
    && lr_awk -v PC=2 -v BC=3 -F'\t' "$LR_JOIN_AWK" "$1.out" > "$2" || lr_die "$2 could not be written"
  rm -f "$1.out"
}
lr_tail_of() { # <index>: LR_T = the blank lines at the end of that file
  LR_T="$(lr_awk -F'\t' '{ b = $3 } END { print b + 0 }' "$1")" || lr_die "$1 could not be read"
}
lr_stamp_text() { # <file> <version>: LR_NEW = the part with its status lines stamped; 1 when it has none
  local n
  n="$(grep -cE "$LR_STATUS_PH" "$1")" || n=0
  [ "$n" != 0 ] || return 1
  lr_new_file
  lr_awk -v V="v$2" '/^[*][*](LANDED|PARTIAL)/ { gsub(/vVERSION_PLACEHOLDER/, V) } { print }' "$1" > "$LR_NEW" || lr_die "$1 could not be stamped"
}

# A member's own block: LR_OWN its body file and LR_INH the inherited block's body it edits, each empty when none.
lr_own_block() { # <member index> <parent index> <member short>
  lr_awk -F'\t' -v ID="[$LR_PH]" '
    $8 != ID { next }
    F == 1 { np++; H[$7] = 1; pf = $1; next }
    { nm++; if (!($7 in H)) { no++; of = $1 } }
    END { print nm + 0, np + 0, no + 0, (of == "" ? "-" : of), (pf == "" ? "-" : pf) }' F=1 "$2" F=2 "$1" > "$LR_TMP/own" || lr_die "the placeholder blocks of $3 could not be counted"
  local nm np no of pf
  read -r nm np no of pf < "$LR_TMP/own"
  LR_OWN=""; LR_INH=""
  if [ "$((nm - np))" -gt 1 ] || [ "$no" -gt 1 ] || { [ "$no" = 1 ] && [ "$np" -gt 1 ] && [ "$nm" -le "$np" ]; }; then
    lr_refuse S6 "member $3 carries $no placeholder blocks of its own in CHANGELOG.md" "$nm in the member, $np in its parent" \
      "its owner puts the member's sections under one \`## [$LR_PH]\` heading"
  fi
  [ "$nm" -ge "$np" ] || lr_refuse S6 "member $3 removes a placeholder block it inherits" "$nm in the member, $np in its parent" "its owner puts the block back"
  [ "$no" = 1 ] || return 0
  lr_new_file; LR_OWN="$LR_NEW"
  lr_block_body "$of" "$LR_OWN"
  [ "$nm" = "$np" ] || return 0
  lr_new_file; LR_INH="$LR_NEW"
  lr_block_body "$pf" "$LR_INH"
}
lr_block_body() { lr_awk 'NR == 1 || !s && $0 == "" { next } { s = 1; print }' "$1" > "$2"; }
lr_block_find() { # <list> <id> <key> <ancestors>: LR_BN = the row of an ancestor holding that id, else that key; LR_CF, LR_CH, LR_CO
  LR_BN=0; LR_CF=""; LR_CH=""; LR_CO=""
  K="$3" lr_awk -F'\t' -v H="$2" -v A=" $4 " '
    index(A, " " $5 " ") == 0 { next }
    $4 == H { print NR "\t" $2 "\t" $4 "\t" $5; got = 1; exit }
    $1 == ENVIRON["K"] && !kn { kn = NR "\t" $2 "\t" $4 "\t" $5 }
    END { if (!got && kn) print kn }' "$1" > "$LR_TMP/find" || lr_die "$1 could not be searched"
  IFS="$LR_TAB" read -r LR_BN LR_CF LR_CH LR_CO < "$LR_TMP/find" || LR_BN=0
}
lr_block_set() { # <list> <row> <file or - to drop> <id>
  lr_awk -F'\t' -v OFS='\t' -v N="$2" -v PF="$3" -v PH="$4" 'NR != N { print; next } PF != "-" { $2 = PF; $4 = PH; print }' "$1" > "$1.new" && mv "$1.new" "$1"
}
lr_add_block() { # <block list> <member short> <ancestors, short>: put the member's own sections on the release block
  local empty d1 op key mf mb mh pf ph prev
  lr_new_file; : > "$LR_NEW"; empty="$LR_NEW"
  lr_cut N "${LR_INH:-$empty}" "the inherited block of $2"; d1="$LR_D"
  lr_cut N "$LR_OWN" "the block of $2"
  lr_delta "$d1/index" "$LR_D/index" > "$LR_TMP/blockdelta" || lr_die "the block of $2 could not be compared"
  [ ! -s "$LR_TMP/blockdelta" ] || LR_GAVE=1
  while IFS="$LR_TAB" read -r op key mf mb mh pf ph prev; do
    if [ "$key" = @prelude ] && [ "$op" != D ] && [ -s "$mf" ] && [ "$LR_MN" -gt 1 ]; then
      lr_refuse S6 "member $2 writes text in its placeholder block above the first \`### \` heading, and the release has $LR_MN members" "$(lr_awk 'END { print NR }' "$mf") such line(s)" "its owner puts that text under a \`### \` heading"
    fi
    if [ "$op" = A ] || { [ "$op" = C ] && [ ! -s "$pf" ]; }; then
      printf '%s\t%s\t1\t%s\t%s\n' "$key" "$mf" "$mh" "$2" >> "$1"; continue
    fi
    lr_block_find "$1" "$ph" "$key" "$3"
    [ "$LR_BN" != 0 ] || lr_refuse S4 "member $2 edits the section '$key' it inherits, and the release block no longer holds it" "its parent's part has id $ph" "its owner rebuilds the member"
    if [ "$LR_CH" = "$ph" ]; then
      lr_reading inherited "member $2 edits the section '$key' that $LR_CO wrote; the release takes the edit"
      if [ "$op" = D ]; then lr_block_set "$1" "$LR_BN" - -; else lr_block_set "$1" "$LR_BN" "$mf" "$mh"; fi
    elif [ "$op" = C ] && lr_merge3 "$LR_CF" "$pf" "$mf"; then
      lr_hash "$LR_NEW"; lr_block_set "$1" "$LR_BN" "$LR_NEW" "$LR_H"
    else
      lr_refuse S4 "the section '$key' of $LR_CO is changed by $2 and by another member, and the three-way merge is not clean" "ids: parent $ph, now $LR_CH, $2 $mh" "one of the owners builds on the other's commit"
    fi
  done < "$LR_TMP/blockdelta"
}

lr_build_ledgers() { # <version or empty>: write CHANGELOG.md, docs/backlog.md, docs/backlog.archive.md and VERSION in the worktree
  local v="$1" L="$LR_W/parts" m s i path kind chain p n tail_b tail_a tail_c key pf pb ph pw none=""
  mkdir -p "$L" || lr_die "$L could not be made"
  lr_cut_rev C "$LR_BASE" CHANGELOG.md; lr_list_start "$LR_D/index" "$L/list.C"; lr_tail_of "$LR_D/index"; tail_c="$LR_T"
  lr_cut_rev B "$LR_BASE" docs/backlog.md; lr_list_start "$LR_D/index" "$L/list.B"; lr_tail_of "$LR_D/index"; tail_b="$LR_T"
  lr_cut_rev B "$LR_BASE" docs/backlog.archive.md; lr_list_start "$LR_D/index" "$L/list.A"; lr_tail_of "$LR_D/index"; tail_a="$LR_T"
  : > "$L/list.N"
  : > "$L/chains"
  LR_MN="$(lr_awk 'END { print NR }' "$LR_W/members")" || lr_die "$LR_W/members could not be read"
  while read -r m; do
    s="$(lr_short "$m")"; LR_GAVE=0
    p="$(exec git -C "$LR_R" rev-parse "${m}^")" || lr_die "the parent of $s could not be read"
    chain="$(lr_awk -v P="$p" '$1 == P { $1 = ""; print; exit }' "$L/chains")"
    lr_member_delta C CHANGELOG.md "$m" "$L/delta"
    if [ -n "$LR_MD" ]; then
      lr_own_block "$LR_MD/index" "$LR_PD/index" "$s"
      if [ -n "$LR_OWN" ]; then
        [ -n "$v" ] || lr_refuse S6 "member $s carries a placeholder block in CHANGELOG.md and the release has no version" "$(grep -c . "$LR_OWN") lines in the block" "give --version, or its owner takes the block out"
        lr_add_block "$L/list.N" "$s" "$chain"
      fi
    fi
    lr_apply "$L/list.C" "$L/delta" "$s" S4 CHANGELOG.md
    for kind in B A; do
      path=docs/backlog.md; [ "$kind" = B ] || path=docs/backlog.archive.md
      lr_member_delta B "$path" "$m" "$L/delta"
      if [ -z "$v" ] && [ -n "$LR_MD" ]; then
        lr_status_ph "$m" "$path"; n="$LR_N"; lr_status_ph "${m}^" "$path"; i="$LR_N"
        [ "$n" -le "$i" ] || lr_refuse S6 "member $s writes a vVERSION_PLACEHOLDER status line in $path and the release has no version" "$n such lines in the member, $i in its parent" "give --version, or its owner writes no close"
      fi
      lr_apply "$L/list.$kind" "$L/delta" "$s" S9 "$path"
    done
    printf '%s%s %s\n' "$m" "$chain" "$s" >> "$L/chains"
    [ "$LR_GAVE" = 1 ] || none="$none $s"
  done < "$LR_W/members"
  if [ -n "$v" ]; then
    [ -s "$L/list.N" ] || lr_refuse S6 "no member carries a placeholder block in CHANGELOG.md, so the section of $v would be empty" "$LR_MN member(s) read:$none" "a member's owner adds a \`## [$LR_PH]\` block, or stamp without --version"
    [ -z "$none" ] || lr_reading no-block "no CHANGELOG.md block from:$none"
    printf '## [%s] - %s\n' "$v" "$(date +%Y-%m-%d)" > "$L/block"
    lr_awk -F'\t' '{ n = 0; while ((r = (getline l < $2)) > 0) { if (!n++) print ""; print l } if (r < 0) exit 3; close($2) }' "$L/list.N" >> "$L/block" || lr_die "the release block could not be written"
    lr_hash "$L/block"
    lr_awk -F'\t' 'substr($1, 1, 1) == "[" { exit } { p = $1 } END { print p }' "$L/list.C" > "$LR_TMP/prev"
    lr_first "$LR_TMP/prev"
    lr_list_edit "$L/list.C" after "[$v]" "$L/block" 1 "$LR_H" release "$LR_LINE"
    printf '%s\n' "$v" > "$LR_WT/VERSION"
    for kind in B A; do
      cp "$L/list.$kind" "$L/stamping"
      while IFS="$LR_TAB" read -r key pf pb ph pw; do
        [ "$pw" != base ] || continue
        lr_stamp_text "$pf" "$v" || continue
        lr_hash "$LR_NEW"; lr_list_edit "$L/list.$kind" set "$key" "$LR_NEW" "$pb" "$LR_H" "$pw"
      done < "$L/stamping"
    done
  fi
  mkdir -p "$LR_WT/docs"
  for kind in C B A; do
    case "$kind" in C) path=CHANGELOG.md; n="$tail_c" ;; B) path=docs/backlog.md; n="$tail_b" ;; A) path=docs/backlog.archive.md; n="$tail_a" ;; esac
    if [ ! -e "$LR_WT/$path" ]; then
      [ "$(lr_awk 'END { print NR }' "$L/list.$kind")" -gt 1 ] || continue
      n=0
    fi
    lr_list_write "$L/list.$kind" "$LR_WT/$path" "$n"
  done
}
lr_status_ph() { # <commit> <path>: LR_N = the number of status lines still holding the placeholder
  lr_extract "$1" "$2" "$LR_TMP/status"
  LR_N="$(grep -cE "$LR_STATUS_PH" "$LR_TMP/status")" || LR_N=0
}
lr_add_ledgers() {
  local f
  for f in CHANGELOG.md docs/backlog.md docs/backlog.archive.md VERSION; do
    [ ! -e "$LR_WT/$f" ] || ( git -C "$LR_WT" add -- "$f" ) || lr_die "$f could not be added"
  done
}
lr_rotate() { # backlog-rotate.sh in report mode, then --apply when a landed line is there, then the tail put back
  local n t
  [ -f "$LR_WT/docs/backlog.md" ] || return 0
  lr_cut_rev B "$LR_BASE" docs/backlog.md; lr_tail_of "$LR_D/index"; t="$LR_T"
  ( cd "$LR_WT" || exit 2; exec bash scripts/backlog-rotate.sh ) < /dev/null > "$LR_W/rotate.report" 2>&1 || lr_rotate_refused rotate.report
  n="$(grep -cE '^(<br>)?[*][*]LANDED [(]v[0-9]' "$LR_WT/docs/backlog.md")" || n=0
  lr_reading rotate "$n landed line(s) in docs/backlog.md; report: $LR_W/rotate.report"
  [ "$n" != 0 ] || return 0
  ( cd "$LR_WT" || exit 2; exec bash scripts/backlog-rotate.sh --apply ) < /dev/null > "$LR_W/rotate.apply" 2>&1 || lr_rotate_refused rotate.apply
  lr_awk -v T="$t" '$0 == "" { b++; next } { while (b > 0) { print ""; b-- } print } END { while (T-- > 0) print "" }' "$LR_WT/docs/backlog.md" > "$LR_W/parts/tail" \
    && cp "$LR_W/parts/tail" "$LR_WT/docs/backlog.md" || lr_die "the end of docs/backlog.md could not be put back"
}
lr_rotate_refused() {
  sed 's/^/  | /' "$LR_W/$1" >&2
  lr_refuse S7 "backlog-rotate.sh refused; its output is above" "output kept in $LR_W/$1" "the owner of the entry it names repairs it"
}

# --- the message ------------------------------------------------------------------------------------------
lr_plain_subject() { # <text>: LR_TEXT = it without a leading placeholder or version prefix
  LR_TEXT="$1"
  case "$LR_TEXT" in
    "$LR_PH: "*) LR_TEXT="${LR_TEXT#"$LR_PH: "}" ;;
    "$LR_PH — "*) LR_TEXT="${LR_TEXT#"$LR_PH — "}" ;;
    "$LR_PH "*) LR_TEXT="${LR_TEXT#"$LR_PH "}" ;;
  esac
  [ -z "$LR_V" ] || LR_TEXT="${LR_TEXT#"$LR_V: "}"
}
lr_message() { # <subject file or empty>: write subject, body and message in the work directory
  local m s n h trailer='tolower($0) ~ /^(co-authored-by|signed-off-by):/'
  if [ -n "$1" ]; then lr_first "$1"; s="$LR_LINE"
  else lr_first "$LR_W/members"; s="$(exec git -C "$LR_R" log -1 --format=%s "$LR_LINE")" || s=""; fi
  lr_plain_subject "$s"
  [ -n "$LR_TEXT" ] || lr_die "the release subject is empty"
  printf '%s\n' "${LR_V:+$LR_V: }$LR_TEXT" > "$LR_W/subject"
  : > "$LR_W/body"; : > "$LR_TMP/trailers"
  while read -r m; do
    s="$(exec git -C "$LR_R" log -1 --format=%s "$m")" || lr_die "the subject of $m could not be read"
    lr_plain_subject "$s"
    printf '== %s ==\n\n' "$LR_TEXT" >> "$LR_W/body"
    ( git -C "$LR_R" log -1 --format=%b "$m" ) > "$LR_TMP/mbody" || lr_die "the message of $m could not be read"
    lr_awk "$trailer"' { print }' "$LR_TMP/mbody" >> "$LR_TMP/trailers"
    lr_awk "$trailer"' { next } $0 == "" { b++; next } { while (b > 0) { if (s) print ""; b-- } s = 1; print } END { if (s) print "" }' "$LR_TMP/mbody" >> "$LR_W/body"
  done < "$LR_W/members"
  if [ -s "$LR_W/candidates" ]; then cat "$LR_W/candidates" >> "$LR_W/body"; printf '\n' >> "$LR_W/body"; fi
  n="$(lr_awk 'END { print NR }' "$LR_W/members")" || lr_die "$LR_W/members could not be read"
  h="$(lr_sections_added --cached "$LR_BASE")" || lr_die "the sections the release adds could not be counted"
  if [ "$n" -ge 2 ] || [ "$h" -ge 2 ]; then
    printf 'Members (commit, subject):\n' >> "$LR_W/body"
    while read -r m; do
      s="$(exec git -C "$LR_R" log -1 --format=%s "$m")" || lr_die "the subject of $m could not be read"
      lr_plain_subject "$s"
      printf -- '- %s %s\n' "$m" "$LR_TEXT" >> "$LR_W/body"
    done < "$LR_W/members"
    printf '\n' >> "$LR_W/body"
  fi
  lr_awk '!seen[$0]++' "$LR_TMP/trailers" >> "$LR_W/body"
  lr_awk '$0 == "" { b++; next } { while (b > 0) { print ""; b-- } print }' "$LR_W/body" > "$LR_TMP/mbody" && cp "$LR_TMP/mbody" "$LR_W/body"
  { cat "$LR_W/subject"; printf '\n'; cat "$LR_W/body"; } > "$LR_W/message"
  n="$(grep -c "$LR_PH" "$LR_W/message")" || n=0
  lr_reading message "$(lr_awk 'END { print NR }' "$LR_W/message") lines, $n naming $LR_PH"
}
lr_sections_added() { # <git diff arguments>: the number of `### ` lines the release adds to CHANGELOG.md
  ( git -C "$LR_WT" diff -U0 --no-color "$@" -- CHANGELOG.md ) > "$LR_TMP/added" || return 2
  lr_awk '/^[+]### / { n++ } END { print n + 0 }' "$LR_TMP/added"
}

# --- the stamp's checks: each reads the base, the release commit and the members from git ------------------
lr_check_members() { # S1: <base> <member>...; prints the full shas to <work>/members
  local base="$1" m sha p seen=" " a b
  shift
  : > "$LR_W/members"
  for m in "$@"; do
    sha="$(exec git -C "$LR_R" rev-parse --verify --quiet "${m}^{commit}")" || sha=""
    [ -n "$sha" ] || lr_refuse S1 "member $m does not name a commit here" "the base $base resolves" "fetch it, or ask its owner for the sha"
    ( git -C "$LR_R" rev-list --no-walk --parents "$sha" ) > "$LR_TMP/parents" || lr_die "$sha could not be read"
    read -r a p b < "$LR_TMP/parents"
    [ -n "$p" ] && [ -z "$b" ] || lr_refuse S1 "member $m does not have exactly one parent" "parents: ${p:-none} ${b:-}" "its owner sends one commit"
    case "$seen" in *" $sha "*) lr_refuse S1 "member $m is given twice" "members so far:$seen" "" ;; esac
    if [ "$p" != "$base" ] && ! ( git -C "$LR_R" merge-base --is-ancestor "$p" "$base" ); then
      case "$seen" in
        *" $p "*) ;;
        *) lr_refuse S1 "the parent of member $m is not the base, an ancestor of the base, or an earlier member" "parent $p, base $base" \
             "git rebase --onto $base $p   (run by the owner of $m; when $p is itself a member, give it first)" ;;
      esac
    fi
    a="$(exec git -C "$LR_R" rev-parse --verify --quiet "${sha}:VERSION")" || a=""
    b="$(exec git -C "$LR_R" rev-parse --verify --quiet "${p}:VERSION")" || b=""
    [ "$a" = "$b" ] || lr_refuse S1 "member $m changes VERSION" "VERSION id ${b:-none} in its parent, ${a:-none} in the member" "its owner takes VERSION out of the commit"
    seen="$seen$sha "
    printf '%s\n' "$sha" >> "$LR_W/members"
  done
}

LR_MARK_AWK='/^<<<<<<< / { o++ } /^>>>>>>> / { c++ } END { print (o && c) ? o + c : 0 }'
lr_check_code() { # S3: <base> <release>
  local base="$1" rel="$2" m n=0 path who one seed bad=0
  ( git -C "$LR_R" -c core.quotePath=false diff --raw --no-renames --no-abbrev "$base" "$rel" ) > "$LR_TMP/raw.rel" || lr_die "the release's change could not be read"
  set -- F=rel "$LR_TMP/raw.rel"
  while read -r m; do
    n=$((n + 1))
    ( git -C "$LR_R" -c core.quotePath=false diff --raw --no-renames --no-abbrev "${m}^" "$m" ) > "$LR_TMP/raw.m$n" || lr_die "the change of $m could not be read"
    ( git -C "$LR_R" -c core.quotePath=false diff --raw --no-renames --no-abbrev "${m}^" "$base" ) > "$LR_TMP/raw.b$n" || lr_die "the base's change since the parent of $m could not be read"
    set -- "$@" F=mem I="$n" S="$(lr_short "$m")" "$LR_TMP/raw.m$n" F=moved "$LR_TMP/raw.b$n"
  done < "$LR_W/members"
  lr_awk -F'\t' '
    { split($1, f, " "); old = substr(f[1], 2) " " f[3]; new = f[2] " " f[4]; p = $2 }
    F == "rel" { all++ }
    p == "CHANGELOG.md" || p == "docs/backlog.md" || p == "docs/backlog.archive.md" || p == "VERSION" { next }
    F == "rel" { R[p] = new; next }
    F == "mem" { k[p]++; who[p] = who[p] " " S; if (k[p] == 1) { at[p] = I; new_[p] = new; old_[p] = old } next }
    { moved[I, p] = 1 }
    END {
      print "N\t" all + 0
      for (p in k) {
        if (k[p] == 1 && !((at[p], p) in moved)) { got = (p in R) ? R[p] : old_[p]; one++; if (got != new_[p]) print "D\t" p "\t" who[p] " has " new_[p] ", the release " got }
        else print "M\t" p "\t" who[p] (((at[p], p) in moved) ? " and the base" : "")
      }
      for (p in R) if (!(p in k)) print "D\t" p "\t no member touches it, the release has " R[p]
      print "O\t" one + 0
    }' "$@" > "$LR_TMP/code" || lr_die "the release's paths could not be compared"
  n="$(lr_awk -F'\t' '$1 == "N" { print $2 }' "$LR_TMP/code")"
  one="$(lr_awk -F'\t' '$1 == "O" { print $2 }' "$LR_TMP/code")"
  if [ "$(grep -c '^D' "$LR_TMP/code")" != 0 ]; then
    lr_awk -F'\t' '$1 == "D" { print "  | " $2 ":" $3 }' "$LR_TMP/code" >&2
    lr_refuse S3 "a path outside the ledgers is not its member's (listed above)" "$n paths differ from the base, $one judged against one member" "when another member edits a file this one renames, one owner builds on the other's commit"
  fi
  { printf '%s HEAD\n' '<<<<<<<'; printf '%s x\n' '>>>>>>>'; } > "$LR_TMP/seed"
  seed="$(lr_awk "$LR_MARK_AWK" "$LR_TMP/seed")"
  [ "$seed" -gt 0 ] || lr_die "the conflict-marker scan does not see its own seed"
  while IFS="$LR_TAB" read -r m path who; do
    [ "$m" = M ] || continue
    lr_reading several-sides "$path:$who"
    lr_extract "$rel" "$path" "$LR_TMP/side"
    if [ "$(lr_awk "$LR_MARK_AWK" "$LR_TMP/side")" != 0 ]; then printf '  | %s holds a conflict marker\n' "$path" >&2; bad=1; fi
    lr_first "$LR_TMP/side"
    case "$path" in *.sh) LR_LINE='#!sh' ;; esac
    case "$LR_LINE" in '#!'*sh)
      ( exec bash -n "$LR_TMP/side" ) 2>"$LR_TMP/syntax" || { printf '  | %s does not parse: ' "$path" >&2; cat "$LR_TMP/syntax" >&2; bad=1; } ;;
    esac
  done < "$LR_TMP/code"
  [ "$bad" = 0 ] || lr_refuse S3 "a path with more than one side is broken (listed above)" "the marker scan counts $seed on its seed" "one of its members builds on the other's commit"
  lr_reading code "$n paths differ from the base; $one outside the ledgers have one side, each its member's"
}

# The expected text of every part: the base's, moved by each member's own change in order. Input rows: `B key id`, then
# `op key member-id parent-id stamped-id`. Output: key, the id expected (`several` when two sides changed it), changed.
LR_EXPECT_AWK='
$1 == "B" { u[$2] = $3; s[$2] = $3; o[++n] = $2; next }
$1 == "A" { if (!($2 in u)) o[++n] = $2; else if (u[$2] != "gone") { u[$2] = "several"; next } u[$2] = $3; s[$2] = $5; c[$2] = 1; next }
{ c[$2] = 1
  if (u[$2] == $4) { u[$2] = ($1 == "D") ? "gone" : $3; s[$2] = $5 }
  else u[$2] = "several" }
END { for (i = 1; i <= n; i++) print o[i], (u[o[i]] == "several" || u[o[i]] == "gone") ? u[o[i]] : s[o[i]], c[o[i]] + 0 }'

lr_check_changelog() { # S4: <base> <release> <version or empty>
  local m
  lr_cut_rev C "$1" CHANGELOG.md
  lr_awk -F'\t' -v OFS='\t' '{ print "B", $2, $7 }' "$LR_D/index" > "$LR_TMP/exp.in"
  cp "$LR_D/index" "$LR_TMP/base.idx"
  while read -r m; do
    lr_member_delta C CHANGELOG.md "$m" "$LR_TMP/delta"
    lr_awk -F'\t' -v OFS='\t' -v ID="[$LR_PH]" 'index($2, ID) != 1 { print $1, $2, $5, $7, $5 }' "$LR_TMP/delta" >> "$LR_TMP/exp.in"
  done < "$LR_W/members"
  lr_awk -F'\t' -v OFS='\t' "$LR_EXPECT_AWK" "$LR_TMP/exp.in" > "$LR_TMP/exp"
  lr_cut_rev C "$2" CHANGELOG.md
  lr_awk -F'\t' -v NEW="${3:+[$3]}" '
    F == 1 { E[$1] = $2; c[$1] = $3; next }
    F == 2 { bb[$2] = $3; bo[$2] = ++bn; next }
    $2 == NEW && NEW != "" && !seen { seen = 1; next }
    { got[$2] = 1; n++
      if (!($2 in E) || E[$2] == "gone") { print "D\t" $2 ": in the release, and neither the base nor a member carries it"; next }
      if (E[$2] == "several") print "M\t" $2 ": changed by more than one side"
      else if (E[$2] != $7) print "D\t" $2 ": " (c[$2] ? "a member changed it, and the release does not hold that text" : "no member changed it, and the release differs from the base")
      else if (!c[$2] && bb[$2] != $3) print "D\t" $2 ": the blank lines after it differ from the base"
      if ($2 in bo) { if (bo[$2] < last) print "D\t" $2 ": out of the order of the base"; last = bo[$2] } }
    END { for (k in E) if (E[k] != "gone" && !(k in got)) print "D\t" k ": missing from the release"; print "N\t" n + 0 }' \
    F=1 "$LR_TMP/exp" F=2 "$LR_TMP/base.idx" F=3 "$LR_D/index" > "$LR_TMP/cl" || lr_die "the released sections could not be compared"
  m="$(lr_awk -F'\t' '$1 == "N" { print $2 }' "$LR_TMP/cl")"
  if [ "$(grep -c '^D' "$LR_TMP/cl")" != 0 ]; then
    lr_awk -F'\t' '$1 == "D" { print "  | " $2 }' "$LR_TMP/cl" >&2
    lr_refuse S4 "a released CHANGELOG.md section is not the bytes it must have (listed above)" "$m sections compared" "stamp again; a repeat goes to the owner of this program"
  fi
  lr_awk -F'\t' '$1 == "M" { print "lead-release: READING several-sides: CHANGELOG.md " $2 }' "$LR_TMP/cl"
  lr_reading changelog "$m parts of CHANGELOG.md hold the base's or their member's bytes"
}

lr_check_stamped() { # S5: <base> <release> <version>
  local f n top h=0 s=0 a b
  lr_extract "$2" CHANGELOG.md "$LR_TMP/cl.rel"
  top="$(lr_awk '/^## \[/ { print; exit }' "$LR_TMP/cl.rel")"
  n="$(printf '%s\n' "$top" | V="$3" lr_awk '{ h = "## [" ENVIRON["V"] "] - "; print (index($0, h) == 1 && substr($0, length(h) + 1) ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/) ? 1 : 0 }')"
  [ "$n" = 1 ] || lr_refuse S5 "the top heading of CHANGELOG.md is not \`## [$3] - <date>\`" "it reads: ${top:-none}" "stamp again; a repeat goes to the owner of this program"
  h="$(lr_awk -v P="$LR_PH" '/^## \[/ && index($0, P) { n++ } END { print n + 0 }' "$LR_TMP/cl.rel")"
  for f in CHANGELOG.md docs/backlog.md docs/backlog.archive.md; do
    lr_status_ph "$2" "$f"; s=$((s + LR_N))
    lr_extract "$2" "$f" "$LR_TMP/ph"; a="$(grep -c "$LR_PH" "$LR_TMP/ph")" || a=0
    lr_extract "$1" "$f" "$LR_TMP/ph"; b="$(grep -c "$LR_PH" "$LR_TMP/ph")" || b=0
    [ "$a" = 0 ] && [ "$b" = 0 ] || lr_reading placeholder-mentions "$f: $a line(s) in the release, $b in the base"
  done
  [ "$h" = 0 ] && [ "$s" = 0 ] || lr_refuse S5 "a version placeholder is left in $h heading(s) of CHANGELOG.md and on $s status line(s)" "the top heading reads: $top" "the owner of that line writes it as \`**LANDED (vVERSION_PLACEHOLDER).**\` in an entry the member changes"
}

lr_check_backlog() { # S8, then S7: <base> <release> <version or empty>
  local base="$1" rel="$2" v="$3" m i=0 kind path role n f op key mf mb mh pf ph prev sh tb tr marker=""
  : > "$LR_TMP/tally"; : > "$LR_TMP/exp.in"
  for kind in B A; do
    path=docs/backlog.md; [ "$kind" = B ] || path=docs/backlog.archive.md
    lr_cut_rev B "$base" "$path"
    lr_awk -F'\t' -v OFS='\t' -v K="$kind" '{ print "base", K, $8, $4, $5, $6, $7 }' "$LR_D/index" >> "$LR_TMP/tally"
    lr_awk -F'\t' -v OFS='\t' -v K="$kind" '{ print "B", K " " $2, $7 }' "$LR_D/index" >> "$LR_TMP/exp.in"
    if [ "$kind" = B ]; then lr_tail_of "$LR_D/index"; tb="$LR_T"; fi
    while read -r m; do
      lr_member_delta B "$path" "$m" "$LR_TMP/delta"
      [ -n "$LR_MD" ] || continue
      lr_awk -F'\t' -v OFS='\t' -v K="$kind" '{ print "mem", K, $8, $4, $5, $6, $7 }' "$LR_MD/index" >> "$LR_TMP/tally"
      lr_awk -F'\t' -v OFS='\t' -v K="$kind" '{ print "par", K, $8, $4, $5, $6, $7 }' "$LR_PD/index" >> "$LR_TMP/tally"
      while IFS="$LR_TAB" read -r op key mf mb mh pf ph prev; do
        sh="$mh"
        if [ -n "$v" ] && [ "$op" != D ] && lr_stamp_text "$mf" "$v"; then lr_hash "$LR_NEW"; sh="$LR_H"; fi
        printf '%s\t%s %s\t%s\t%s\t%s\n' "$op" "$kind" "$key" "$mh" "$ph" "$sh" >> "$LR_TMP/exp.in"
      done < "$LR_TMP/delta"
    done < "$LR_W/members"
    lr_extract "$rel" "$path" "$LR_TMP/rel.$kind"
  done
  # an emptied ledger ends in the marker backlog-rotate.sh appends; the marker is no entry's line
  lr_awk '/^## BL-[0-9]/ { n++ } END { print n + 0 }' "$LR_TMP/rel.B" > "$LR_TMP/live"; lr_first "$LR_TMP/live"
  if [ "$LR_LINE" = 0 ] && [ -f "$LR_WT/scripts/backlog-reverify.sh" ]; then
    marker="$(exec bash "$LR_WT/scripts/backlog-reverify.sh" --print-marker < /dev/null 2>/dev/null)" || marker=""
  fi
  lr_cut B "$LR_TMP/rel.B" "docs/backlog.md at $(lr_short "$rel")"; lr_tail_of "$LR_D/index"; tr="$LR_T"
  if [ -n "$marker" ]; then
    lr_extract "$base" docs/backlog.md "$LR_TMP/ph"; n="$(grep -cxF -- "$marker" "$LR_TMP/ph")" || n=0
    if [ "$n" = 0 ]; then
      M="$marker" lr_awk '$0 != ENVIRON["M"] { print }' "$LR_TMP/rel.B" > "$LR_TMP/rel.B2"
      lr_cut B "$LR_TMP/rel.B2" "docs/backlog.md at $(lr_short "$rel")"
    fi
  fi
  lr_awk -F'\t' -v OFS='\t' '{ print "rel", "B", $8, $4, $5, $6, $7 }' "$LR_D/index" >> "$LR_TMP/tally"
  lr_cut B "$LR_TMP/rel.A" "docs/backlog.archive.md at $(lr_short "$rel")"
  lr_awk -F'\t' -v OFS='\t' '{ print "rel", "A", $8, $4, $5, $6, $7 }' "$LR_D/index" >> "$LR_TMP/tally"
  lr_awk -F'\t' -v OFS='\t' "$LR_EXPECT_AWK" "$LR_TMP/exp.in" > "$LR_TMP/exp"
  lr_awk -F'\t' -v VERSIONED="${v:+1}" '
    F == 1 { k = $1; sub(/^[AB] /, "", k); sub(/#[0-9]+$/, "", k); id = (k ~ /^BL-/) ? k : $1
             if ($2 == "several") sev[id] = 1; else if ($2 != "gone") { want[++w] = id; wh[w] = $2; wc[w] = $3 } next }
    { id = ($3 ~ /^BL-/) ? $3 : $2 " " $3; sg = ($1 == "par") ? -1 : 1; ids[id] = 1; q = ($1 == "rel") ? "r" : "e"
      ln[q, id] += sg * $4; vf[q] += sg * $5; ct[q, $2, id] += sg; if (id ~ /^BL-/) en[q] += sg
      if ($1 == "base") bl[id] += $4
      if (q == "r") { have[id, $7] = 1; if ($2 == "A" && $6) ld[id] = 1 } }
    END {
      for (id in ids) {
        if (ln["r", id] + 0 != ln["e", id] + 0) print "8\t" id ": " (ln["r", id] - bl[id]) " line(s) more than the base, the members add " (ln["e", id] - bl[id])
        rot = ct["r", "A", id] - ct["e", "A", id]
        if (rot < 0) print "7\t" id ": missing from docs/backlog.archive.md"
        if (ct["r", "B", id] + 0 != ct["e", "B", id] - rot) print "7\t" id ": " (ct["r", "B", id] + 0) " time(s) in docs/backlog.md, " (ct["e", "B", id] - rot) " expected"
        if (rot > 0) { moved += rot; names = names " " id; if (!ld[id]) print "7\t" id ": moved to the archive with no landed line"; if (!VERSIONED) print "7\t" id ": moved to the archive by a release with no version" }
      }
      for (i = 1; i <= w; i++) if (!(want[i] in sev) && !((want[i], wh[i]) in have)) print "7\t" want[i] ": its text is not " (wc[i] ? "its member\047s" : "the base\047s")
      if (vf["r"] + 0 != vf["e"] + 0) print "7\tverify lines: " (vf["r"] + 0) ", expected " (vf["e"] + 0)
      print "N\t" (en["r"] + 0) " entries and " (vf["r"] + 0) " verify lines over both files, " (en["e"] + 0) " and " (vf["e"] + 0) " expected; moved to the archive: " (moved + 0) names
    }' F=1 "$LR_TMP/exp" F=2 "$LR_TMP/tally" > "$LR_TMP/bl" || lr_die "the backlog could not be compared"
  n="$(lr_awk -F'\t' '$1 == "N" { print $2 }' "$LR_TMP/bl")"
  for i in 8 7; do
    [ "$(grep -c "^$i" "$LR_TMP/bl")" != 0 ] || continue
    lr_awk -F'\t' -v I="$i" '$1 == I { print "  | " $2 }' "$LR_TMP/bl" >&2
    [ "$i" = 7 ] || lr_refuse S8 "a backlog entry did not gain the lines its member added under it (listed above)" "$n" "stamp again; a repeat goes to the owner of this program"
    lr_refuse S7 "the backlog is not the base plus the members' own changes (listed above)" "$n" "stamp again; a repeat goes to the owner of this program"
  done
  if ( git -C "$LR_R" cat-file -e "${base}:docs/backlog.md" ) 2>/dev/null; then
    [ "$tb" = "$tr" ] || lr_refuse S7 "docs/backlog.md ends in $tr blank line(s), the base's in $tb" "$n" "stamp again; a repeat goes to the owner of this program"
  fi
  lr_reading backlog "$n"
}

lr_check_validator() { # S11: <base>, run in the release worktree
  local h n
  ( cd "$LR_WT" || exit 2; exec bash scripts/validate-release-version.sh --range "$1..HEAD" ) < /dev/null > "$LR_W/validator.log" 2>&1 || {
    sed 's/^/  | /' "$LR_W/validator.log" >&2
    lr_refuse S11 "validate-release-version.sh refuses the release; its output is above" "range $1..HEAD" "its own remedy lines are above"
  }
  h="$(lr_sections_added "$1" HEAD)" || lr_die "the sections the release adds could not be counted"
  n="$(grep -cE 'so no member is compared|bundle-ledger arm n/a|BUNDLE-LEDGER ARM NOT EVALUATED' "$LR_W/validator.log")" || n=0
  if [ "$h" -ge 2 ] && [ "$n" != 0 ]; then
    sed 's/^/  | /' "$LR_W/validator.log" >&2
    lr_refuse S11 "the release adds $h \`### \` lines and arm G compared no member" "$n line(s) of its output say so" "the message needs its Members paragraph"
  fi
  lr_reading validator "$h \`### \` line(s) added; $(grep '^PASS' "$LR_W/validator.log")"
}

LR_CAND_AWK='
F == "msg" { t = $0 }
F != "msg" { if ($0 !~ /^[+]/ || $0 ~ /^[+][+][+] /) next; t = substr($0, 2) }
{ b = ""
  while (match(t, /PC-S[0-9]+(-[A-Za-z0-9_.-]+)*/)) {
    id = substr(t, RSTART, RLENGTH); if (RSTART > 1) b = substr(t, RSTART - 1, 1)
    t = substr(t, RSTART + RLENGTH); sub(/[-_.]+$/, "", id)
    if (b !~ /[A-Za-z0-9_-]/) { if (F == "msg") M[id] = 1; else if (!(id in L)) { L[id] = 1; O[++n] = id } }
    b = "x"
  } }
END { for (i = 1; i <= n; i++) print ((O[i] in M) ? "named" : "missing") "\t" O[i] }'
lr_check_candidates() { # S13: <base> <release>: an id the release adds to a ledger is named in its message
  local n seed
  printf '+x PC-S0-SEED.\n' > "$LR_TMP/cand.seed"; : > "$LR_TMP/cand.none"
  seed="$(lr_awk "$LR_CAND_AWK" F=led "$LR_TMP/cand.seed" F=msg "$LR_TMP/cand.none")"
  [ "$seed" = "missing${LR_TAB}PC-S0-SEED" ] || lr_die "the consumer-candidate scan does not see its own seed"
  ( git -C "$LR_R" diff -U0 --no-color --no-renames "$1" "$2" -- CHANGELOG.md docs/backlog.md docs/backlog.archive.md ) > "$LR_TMP/cand.led" || lr_die "the ledger lines the release adds could not be read"
  ( git -C "$LR_R" log -1 --format=%B "$2" ) > "$LR_TMP/cand.msg" || lr_die "the message of $2 could not be read"
  lr_awk "$LR_CAND_AWK" F=led "$LR_TMP/cand.led" F=msg "$LR_TMP/cand.msg" > "$LR_TMP/cand" || lr_die "the consumer candidates could not be compared"
  n="$(lr_awk 'END { print NR }' "$LR_TMP/cand")"
  if [ "$(grep -c '^missing' "$LR_TMP/cand")" != 0 ]; then
    lr_awk -F'\t' '$1 == "missing" { print "  | " $2 ":"; print "      --consumer-candidate " $2 "    when this release discharges it"; print "      --not-discharged " $2 "    when it only names it" }' "$LR_TMP/cand" >&2
    lr_refuse S13 "the ledger text this release adds names a consumer candidate its message does not (listed above)" "$n candidate id(s) in the added lines; the scan sees its seed" \
      "stamp again with one of the two options above for each id; a token that is not a candidate id at all is rewritten by its member's owner in a shape that is not an id"
  fi
  lr_reading candidates "$n consumer candidate id(s) in the added ledger lines, each named in the message"
}

# --- commands ---------------------------------------------------------------------------------------------
lr_cmd_stamp() {
  local v="" b="" on="" sf="" left
  : > "$LR_TMP/candidates"
  while [ $# -gt 0 ]; do left=$#
    case "$1" in
      --version) v="${2:-}"; shift 2 ;;
      --branch) b="${2:-}"; shift 2 ;;
      --on) on="${2:-}"; shift 2 ;;
      --subject-file) sf="${2:-}"; shift 2 ;;
      --consumer-candidate) lr_candidate "Consumer candidate" "$1" "${2:-}"; shift 2 ;;
      --not-discharged) lr_candidate Not-discharged "$1" "${2:-}"; shift 2 ;;
      -*) lr_die "stamp: unknown argument $1" ;;
      *) break ;;
    esac; [ "$#" -lt "$left" ] || lr_die "stamp: $1 needs a value"
  done
  [ -n "$b" ] && [ $# -gt 0 ] || lr_die "usage: stamp [--version V] --branch B [--on <sha>] [--subject-file F] [--consumer-candidate <id>]... [--not-discharged <id>]... <member sha>..."
  ( git check-ref-format "refs/heads/$b" ) || lr_die "'$b' is not a branch name"
  case "$b" in */*|.*|*.void-*|main) lr_die "'$b' cannot name a release here" ;; esac
  [ -z "$v" ] || lr_version_ok "$v"
  [ -z "$sf" ] || [ -f "$sf" ] || lr_die "the subject file $sf is not there"
  lr_stamp "$v" "$b" "$on" "$sf" "$LR_TMP/candidates" "$@"
}
lr_version_ok() { [ "$(printf '%s\n' "$1" | grep -cE '^[0-9]+[.][0-9]+[.][0-9]+$')" = 1 ] || lr_die "'$1' is not a version"; }
lr_candidate() { # <line prefix> <option> <id>
  [ "$(printf '%s\n' "$3" | grep -cE '^PC-S[0-9]+(-[A-Za-z0-9_.-]+)*$')" = 1 ] || lr_die "$2 '$3' is not PC-S<n> or PC-S<n>-<SLUG>"
  [ "$(ID="$3" lr_awk 'substr($0, index($0, ": ") + 2) == ENVIRON["ID"] { n++ } END { print n + 0 }' "$LR_TMP/candidates")" = 0 ] || lr_die "$3 is given twice"
  printf '%s: %s\n' "$1" "$3" >> "$LR_TMP/candidates"
}
lr_stamp() { # <version> <branch> <on> <subject file> <candidate lines> <member>...
  local v="$1" b="$2" on="$3" sf="$4" cand="$5" m n s rc d base fix
  shift 5
  for d in "$LR_HOME"/*/; do
    d="${d%/}"; [ -f "$d/stamp" ] || continue
    case "${d##*/}" in *.void-*) continue ;; esac
    lr_first "$d/branch"
    if [ "$LR_LINE" = "$b" ] || [ "${d##*/}" = "$b" ]; then
      lr_first "$d/stamp"
      lr_refuse S12 "$b already holds a stamp" "stamp $LR_LINE in $d" "lead-release.sh void --release $b"
    fi
  done
  LR_W="$LR_HOME/$b"; LR_WT="$LR_W/tree"; LR_V="$v"
  mkdir -p "$LR_W" || lr_die "$LR_W could not be made"
  lr_refs "$b"
  lr_fetch_main "$LR_RMAIN"
  base="$LR_RMAIN"
  if [ -n "$on" ]; then
    base="$(exec git -C "$LR_R" rev-parse --verify --quiet "${on}^{commit}")" || base=""
    [ -n "$base" ] || lr_die "--on $on does not name a commit here"
    ! ( git -C "$LR_R" merge-base --is-ancestor "$base" "$LR_RMAIN" ) || lr_die "--on $on is already on origin/main; stamp without --on"
  fi
  LR_BASE="$base"
  if [ -n "$v" ]; then
    lr_extract "$base" VERSION "$LR_TMP/base.version"; lr_first "$LR_TMP/base.version"
    n="$(printf '%s\n%s\n' "$LR_LINE" "$v" | lr_awk -F. 'NR == 1 { for (i = 1; i <= 3; i++) b[i] = $i + 0; next } { for (i = 1; i <= 3; i++) if ($i + 0 != b[i]) { print ($i + 0 > b[i]) ? 1 : 0; exit } print 0; exit }')"
    fix="stamp with the next version"
    [ -z "$LR_AGAIN" ] || fix="lead-release.sh restack --release $LR_AGAIN --branch $b --version <the next version>"
    [ "$n" = 1 ] || lr_refuse S5 "version $v is not above the base's" "VERSION of the base $(lr_short "$base") reads ${LR_LINE:-nothing}" "$fix"
  fi
  lr_check_members "$base" "$@"
  lr_drop_unstamped_tree || lr_die "clear $LR_WT first"
  lr_drop_parts
  cp "$cand" "$LR_W/candidates" || lr_die "$LR_W/candidates could not be written"
  LR_BUILDING=1
  ( git -C "$LR_R" worktree add -q --detach "$LR_WT" "$base" ) || lr_die "the release worktree could not be made"
  : > "$LR_W/pick.log"
  while read -r m; do
    s="$(lr_short "$m")"
    ( git -C "$LR_WT" -c rerere.enabled=false cherry-pick -n "$m" ) >> "$LR_W/pick.log" 2>&1 < /dev/null; rc=$?
    ( git -C "$LR_WT" -c core.quotePath=false ls-files -u ) > "$LR_TMP/unmerged" || lr_die "the index of $LR_WT could not be read"
    lr_awk -F'\t' '{ n++ } $2 != "CHANGELOG.md" && $2 != "docs/backlog.md" && $2 != "docs/backlog.archive.md" && $2 != "VERSION" && !s[$2]++ { print $2 }
      END { if (!n) print "none" > "/dev/stderr" }' "$LR_TMP/unmerged" > "$LR_TMP/conflicts" 2> "$LR_TMP/noconf"
    if [ -s "$LR_TMP/conflicts" ]; then
      sed 's/^/  | /' "$LR_TMP/conflicts" >&2
      lr_first "$LR_TMP/conflicts"
      lr_refuse S2 "member $s does not apply: $LR_LINE is left unmerged (all such files are listed above)" "$(lr_awk 'END { print NR }' "$LR_W/members") members, base $(lr_short "$base")" "the owner of $s rebases it on the member or the base it meets"
    fi
    if [ "$rc" != 0 ] && [ -s "$LR_TMP/noconf" ]; then
      sed 's/^/  | /' "$LR_W/pick.log" >&2
      lr_refuse S2 "member $s could not be picked; git's own words are above" "exit $rc, no unmerged file" ""
    fi
    for d in CHANGELOG.md docs/backlog.md docs/backlog.archive.md VERSION; do
      if ( git -C "$LR_R" cat-file -e "${base}:${d}" ) 2>/dev/null; then
        ( git -C "$LR_WT" checkout -q "$base" -- "$d" ) || lr_die "$d could not be put back to the base's"
      else
        ( git -C "$LR_WT" rm -q --cached --ignore-unmatch -- "$d" ) || lr_die "$d could not be put back to the base's"
        rm -f "$LR_WT/$d"
      fi
    done
  done < "$LR_W/members"
  lr_build_ledgers "$v"
  lr_add_ledgers
  if [ -n "$v" ]; then lr_rotate; lr_add_ledgers; fi
  lr_message "$sf"
  if ( git -C "$LR_WT" diff --cached --quiet "$base" ); then lr_refuse S3 "the release changes no path" "0 paths differ from the base $base" ""; fi
  ( git -C "$LR_WT" commit -q --cleanup=verbatim -F "$LR_W/message" ) || lr_die "the commit could not be made"
  s="$(exec git -C "$LR_WT" rev-parse HEAD)" || lr_die "the commit could not be read"
  ( git -C "$LR_WT" cat-file commit "$s" ) | lr_awk 'b { print } $0 == "" { b = 1 }' > "$LR_TMP/committed"
  ( cmp -s "$LR_TMP/committed" "$LR_W/message" ) || lr_die "the commit does not carry $LR_W/message"
  lr_check_code "$base" "$s"
  lr_check_changelog "$base" "$s" "$v"
  [ -z "$v" ] || lr_check_stamped "$base" "$s" "$v"
  lr_check_backlog "$base" "$s" "$v"
  lr_check_candidates "$base" "$s"
  lr_check_validator "$base"
  lr_clean_state "$LR_WT"; [ -z "$LR_WHY" ] || lr_die "$LR_WHY"
  lr_drop_parts
  printf '%s\n' "$b" > "$LR_W/branch"
  printf '%s\n' "$base" > "$LR_W/base"
  printf '%s\n' "$v" > "$LR_W/version"
  if [ -n "$on" ]; then printf '%s\n' "$base" > "$LR_W/on"; else rm -f "$LR_W/on"; fi
  rm -f "$LR_W"/precheck.log "$LR_W"/precheck.rc "$LR_W"/push.log "$LR_W"/push.rc "$LR_W"/accept-absent
  printf '%s\n' "$s" > "$LR_W/stamp.new" && mv "$LR_W/stamp.new" "$LR_W/stamp" || lr_die "the stamp could not be recorded"
  LR_BUILDING=0
  lr_say "stamped $b: $s"
  lr_say "  tree $(git -C "$LR_WT" rev-parse 'HEAD^{tree}') parent $base${on:+ (stacked)} version ${v:-none}"
  lr_say "  worktree $LR_WT"
}

lr_precheck_state() { # LR_PC = pass|fail|none, LR_PCWHY why
  local n
  lr_exit_of "$LR_W/precheck.rc"
  [ -f "$LR_W/precheck.log" ] || { LR_PC=none; LR_PCWHY="no pre-check has run for this stamp"; return 0; }
  n="$(grep -cF "recorded green for tree $LR_TREE " "$LR_W/precheck.log")" || n=0
  LR_PC=fail
  if [ "$n" = 0 ]; then LR_PCWHY="the log names no green record for tree $LR_TREE (exit file: $LR_RC)"
  elif [ "$LR_RC" = 0 ]; then LR_PC=pass; LR_PCWHY="recorded green, exit 0"
  elif [ "$LR_RC" = absent ]; then LR_PC=pass; LR_PCWHY="recorded green in the log; the exit file is absent"
  else LR_PCWHY="the log names a green record and the exit file reads $LR_RC"; fi
}
lr_cmd_precheck() {
  local rc
  lr_tree_state
  [ -z "$LR_WHY" ] || lr_refuse P1 "$LR_WHY" "stamp $LR_STAMP" "put the worktree back, or void and stamp again"
  lr_refs "$LR_B"
  if [ -n "$LR_ON" ]; then lr_reading stacked "the base $LR_BASE is an unlanded stamp; origin/main is $LR_RMAIN"
  elif [ "$LR_RMAIN" != "$LR_BASE" ]; then lr_refuse P2 "origin/main moved since the stamp" "origin/main $LR_RMAIN, the stamp's base $LR_BASE" "lead-release.sh restack --release $LR_B --branch <new name>"; fi
  lr_fetch_main "$LR_RMAIN"
  rm -f "$LR_W/precheck.log" "$LR_W/precheck.rc" "$LR_W/precheck.end"
  date '+%Y-%m-%d %H:%M:%S %Z' > "$LR_W/precheck.start"
  lr_say "pre-check of $LR_B starts; log $LR_W/precheck.log"
  if [ -n "$LR_ON" ]; then set -- "$LR_BASE"; else set --; fi
  ( cd "$LR_WT" || exit 2; exec env -u AI_DLC_FIXTURE_JOBS AI_DLC_SLOT_CLASS=release bash scripts/pregate-self-check.sh "$@" ) < /dev/null > "$LR_W/precheck.log" 2>&1; rc=$?
  printf '%s\n' "$rc" > "$LR_W/precheck.rc"
  date '+%Y-%m-%d %H:%M:%S %Z' > "$LR_W/precheck.end"
  lr_precheck_state
  [ "$LR_PC" = pass ] || lr_refuse P4 "the pre-check did not pass: $LR_PCWHY" "$(lr_awk 'END { print NR }' "$LR_W/precheck.log") lines in $LR_W/precheck.log" "read the log; a red goes to its owner"
  lr_say "pre-check passed: $LR_PCWHY"
}

lr_cmd_push() {
  lr_precheck_state
  [ "$LR_PC" = pass ] || lr_refuse U1 "no passed pre-check for this tree: $LR_PCWHY" "tree $LR_TREE" "lead-release.sh precheck --release $LR_B"
  [ "$LR_RC" != absent ] || lr_reading precheck "$LR_PCWHY"
  lr_tree_state
  [ -z "$LR_WHY" ] || lr_refuse U1 "$LR_WHY" "stamp $LR_STAMP" "put the worktree back, or void and stamp again"
  lr_refs "$LR_B"
  [ -z "$LR_RB" ] || lr_refuse U2 "the branch $LR_B is on origin already" "it holds $LR_RB; main is present at $LR_RMAIN" "delete it there, or restack --branch <new name>"
  [ "$LR_RMAIN" = "$LR_BASE" ] || lr_refuse U3 "origin/main is not the stamp's base${LR_ON:+ (the stamp is stacked)}" "origin/main $LR_RMAIN, base $LR_BASE" "lead-release.sh restack --release $LR_B --branch <new name>"
  lr_push_hook; lr_extract "$LR_STAMP" .githooks/pre-push "$LR_TMP/hook"
  : > "$LR_TMP/hook.run"; [ ! -f "$LR_HOOK" ] || cp "$LR_HOOK" "$LR_TMP/hook.run" || lr_die "$LR_HOOK could not be read"
  if ! ( cmp -s "$LR_TMP/hook.run" "$LR_TMP/hook" ); then
    lr_refuse U4 "the hook this push would run is not the stamp's own" "it would run ${LR_HOOK:-none} ($(git hash-object --no-filters "$LR_TMP/hook.run")); .githooks/pre-push of the stamp is $(git hash-object --no-filters "$LR_TMP/hook")" "lead-release.sh window open --release $LR_B --confirmed <session>..."
  fi
  lr_say "run this line after the advisor call:"
  printf 'rm -f %q %q; env -u AI_DLC_FIXTURE_JOBS AI_DLC_SLOT_CLASS=release git -C %q push origin %s:refs/heads/%s > %q 2>&1; printf '"'%%s\\\\n'"' "$?" > %q\n' \
    "$LR_W/push.rc" "$LR_W/accept-absent" "$LR_WT" "$LR_STAMP" "$LR_B" "$LR_W/push.log" "$LR_W/push.rc"
}

lr_on_run_line() { # <name>: the run lines of the push log naming exactly it
  N="$1" lr_awk '/^   (ok|FAIL|REFUSED)  +[^ ]/ && $2 == ENVIRON["N"] { n++ } END { print n + 0 }' "$LR_W/push.log"
}
lr_on_skip_line() { # <name>: the skipped lines naming exactly it
  N="$1" lr_awk '/^   [.][.]    (verdict store|placement records): [0-9]+ .*skipped on / {
      s = $0; sub(/^.*skipped on [^:]*: ?/, "", s); k = split(s, t, " "); for (i = 1; i <= k; i++) if (t[i] == ENVIRON["N"]) { n++; break } }
    END { print n + 0 }' "$LR_W/push.log"
}
lr_verify() { # LR_VF = the row that refuses (empty when the push is verified), LR_VFWHAT, LR_VFCTL, LR_VFFIX
  local n g w fx run skip con missing="" count=0
  LR_VF=""; LR_VFWHAT=""; LR_VFCTL=""; LR_VFFIX=""
  lr_exit_of "$LR_W/push.rc"
  if [ "$LR_RC" != 0 ]; then
    LR_VF=V1; LR_VFWHAT="the push exit file is $LR_RC"; LR_VFCTL="read from $LR_W/push.rc"; LR_VFFIX="a red push: send each failing unit in push.log to its owner"
    return 0
  fi
  lr_refs "$LR_B"
  if [ "$LR_RB" != "$LR_STAMP" ]; then
    LR_VF=V2; LR_VFWHAT="origin holds ${LR_RB:-nothing} at $LR_B, not the stamp $LR_STAMP"; LR_VFCTL="an absent branch reads $LR_RN line(s), main reads $LR_RMAIN"; LR_VFFIX="the push did not land; run it again"
    return 0
  fi
  n=0; g=0
  if [ -f "$LR_W/push.log" ]; then
    n="$(grep -cF "pregate-self-check passed on this tree ($LR_TREE)" "$LR_W/push.log")" || n=0
    g="$(grep -cF 'pre-push: all gates green' "$LR_W/push.log")" || g=0
  fi
  if [ "$n" = 0 ] || [ "$g" = 0 ]; then
    LR_VF=V2; LR_VFWHAT="push.log does not show this tree's gate passing"; LR_VFCTL="$n line(s) name the tree $LR_TREE, $g say all gates green"; LR_VFFIX="the log is another push's, or the hook did not run"
    return 0
  fi
  ( git -C "$LR_R" -c core.quotePath=false diff --name-only --no-renames "$LR_BASE" "$LR_STAMP" -- core/fixtures ) > "$LR_TMP/fxpaths" || lr_die "the changed fixtures could not be read"
  lr_awk -F/ 'NF > 3 && !s[$3]++ { print $3 }' "$LR_TMP/fxpaths" > "$LR_TMP/fxdirs" || lr_die "the changed fixtures could not be listed"
  : > "$LR_TMP/fx"
  while read -r fx; do
    ! ( git -C "$LR_R" cat-file -e "${LR_STAMP}:core/fixtures/$fx/run.sh" ) 2>/dev/null || printf '%s\n' "$fx" >> "$LR_TMP/fx"
  done < "$LR_TMP/fxdirs"
  w="$(grep -cF 'SKIPPED -- this exact tree already passed the whole suite' "$LR_W/push.log")" || w=0
  [ "$w" = 0 ] || lr_reading whole-suite "the push skipped the suite: this exact tree already passed it"
  [ -s "$LR_TMP/fx" ] || lr_reading changed-fixtures "none: the release changes no fixture that holds a run.sh"
  while read -r fx; do
    count=$((count + 1))
    run="$(lr_on_run_line "$fx")" || lr_die "$LR_W/push.log could not be read"
    skip="$(lr_on_skip_line "$fx")" || lr_die "$LR_W/push.log could not be read"
    [ "$run" = 0 ] && [ "$skip" = 0 ] || { lr_reading fixture "$fx: $run run line(s), $skip skipped line(s)"; continue; }
    con=$(( $(lr_on_run_line "$fx@consumer") + $(lr_on_skip_line "$fx@consumer") ))
    [ "$con" = 0 ] || lr_reading fixture "$fx@consumer is on $con line(s); it does not stand for $fx"
    [ "$w" = 0 ] || continue
    n=0; [ ! -f "$LR_W/accept-absent" ] || n="$(grep -cxF -- "$fx" "$LR_W/accept-absent")" || n=0
    if [ "$n" != 0 ]; then lr_reading accepted-absent "$fx"; continue; fi
    missing="$missing $fx"
  done < "$LR_TMP/fx"
  if [ -n "$missing" ]; then
    LR_VF=V3; LR_VFWHAT="a changed fixture is on no run line and no skipped line of the push:$missing"
    LR_VFCTL="$count changed fixture(s) read; the absent name $LR_ABSENT reads $(( $(lr_on_run_line "$LR_ABSENT") + $(lr_on_skip_line "$LR_ABSENT") ))"
    LR_VFFIX="find why the push did not name it; --accept-absent <name> records that it was read"
  fi
}
lr_cmd_verify_push() {
  local left
  : > "$LR_TMP/accept"
  while [ $# -gt 0 ]; do left=$#
    case "$1" in
      --accept-absent) [ -z "${2:-}" ] || printf '%s\n' "$2" >> "$LR_TMP/accept"; shift 2 ;;
      *) lr_die "verify-push: unknown argument $1" ;;
    esac; [ "$#" -lt "$left" ] || lr_die "verify-push: $1 needs a value"
  done
  [ ! -s "$LR_TMP/accept" ] || cat "$LR_TMP/accept" >> "$LR_W/accept-absent"
  lr_verify
  [ -z "$LR_VF" ] || lr_refuse "$LR_VF" "$LR_VFWHAT" "$LR_VFCTL" "$LR_VFFIX"
  lr_say "push verified: $LR_B holds $LR_STAMP (tree $LR_TREE)"
}

lr_find_pr() { # LR_PR and LR_PRSTATE for the pull request of this stamp, empty when there is none
  local n st h
  LR_PR=""; LR_PRSTATE=""
  ( cd "$LR_R" || exit 2; exec gh pr list --head "$LR_B" --state all --json number,state,headRefOid --jq '.[] | "\(.number) \(.state) \(.headRefOid)"' ) < /dev/null > "$LR_TMP/prs" || lr_die "gh could not list the pull requests of $LR_B"
  while read -r n st h; do
    if [ "$h" != "$LR_STAMP" ]; then lr_reading pull-request "#$n ($st) of $LR_B holds $h, not the stamp"; continue; fi
    case "$st" in
      MERGED) LR_PR="$n"; LR_PRSTATE="$st" ;;
      OPEN) [ "$LR_PRSTATE" = MERGED ] || { LR_PR="$n"; LR_PRSTATE="$st"; } ;;
    esac
  done < "$LR_TMP/prs"
}
lr_cmd_merge() {
  local subject
  [ $# -eq 0 ] || lr_die "merge: unknown argument $1"
  lr_find_pr
  if [ "$LR_PRSTATE" = MERGED ]; then
    lr_reading pull-request "#$LR_PR is merged already"
  else
    lr_verify
    [ -z "$LR_VF" ] || lr_refuse M1 "the push is not verified ($LR_VF): $LR_VFWHAT" "$LR_VFCTL" "lead-release.sh verify-push --release $LR_B"
    [ "$LR_RMAIN" = "$LR_BASE" ] || lr_refuse M1 "origin/main is not the stamp's base" "origin/main $LR_RMAIN, base $LR_BASE" "lead-release.sh restack --release $LR_B --branch <new name>"
    lr_first "$LR_W/subject"; subject="$LR_LINE"
    if [ -z "$LR_PR" ]; then
      ( cd "$LR_R" || exit 2; exec gh pr create --base main --head "$LR_B" --title "${subject:0:250}" --body-file "$LR_W/body" ) < /dev/null || lr_die "gh could not open the pull request; run merge again"
      lr_find_pr
      [ -n "$LR_PR" ] || lr_die "gh lists no pull request of $LR_B after opening one; run merge again"
    fi
    if ! ( cd "$LR_R" || exit 2; exec gh pr merge "$LR_PR" --squash --subject "$subject (#$LR_PR)" --body-file "$LR_W/body" ) < /dev/null; then
      lr_find_pr
      [ "$LR_PRSTATE" = MERGED ] || lr_die "gh could not merge #$LR_PR; run merge again"
      lr_reading pull-request "gh failed, and #$LR_PR reads merged"
    fi
  fi
  lr_refs "$LR_B"
  lr_fetch_main "$LR_RMAIN"
  lr_say "merged #$LR_PR; origin/main is $LR_RMAIN"
  lr_say "  next: lead-release.sh landed --release $LR_B --handoff-dir <dir>"
}

lr_need() { [ -n "$2" ] || lr_die "the $1 of the landing reads empty"; } # <name> <value>: an empty value is never written
lr_values() { # <merge commit> <--next-id number> <output>: every value of the landing, derived from git
  local mc="$1" i t hooks id moved ver next subject head lines sum n=0
  ver="$(exec git -C "$LR_R" show "${mc}:VERSION")" || lr_die "VERSION at $mc could not be read"
  t="$(exec git -C "$LR_R" rev-parse "${mc}^{tree}")" || lr_die "the tree of $mc could not be read"
  ( git -C "$LR_R" -c core.quotePath=false diff --name-only --no-renames "${mc}^" "$mc" ) > "$LR_TMP/moved" || lr_die "the files $mc moves could not be read"
  moved="$(lr_awk 'END { print NR }' "$LR_TMP/moved")"
  hooks="$(lr_awk '$0 ~ /(^|\/)(\.githooks|git-hooks)\/pre-push$/ { s = s (s ? ", " : "") $0 } END { print s ? s : "none" }' "$LR_TMP/moved")"
  { printf 'origin/main: %s (PR #%s, tree %s, pushed commit %s, version %s)\n' "$mc" "$LR_PR" "$t" "$LR_STAMP" "${LR_V:-none, VERSION reads $ver}"
    subject="$(exec git -C "$LR_R" log -1 --format=%s "$mc")" || subject=""
    lr_need version "$ver"; lr_need subject "$subject"; lr_need "push-hook list" "$hooks"; lr_need "count of moved files" "$moved"
    printf 'subject: %s\n' "$subject"
    printf 'push hooks changed: %s\n' "$hooks"
    lr_extract "$mc" CHANGELOG.md "$LR_TMP/v.cl"
    for i in 1 2 3; do
      lr_awk -v N="$i" '/^## \[/ { n++ } n == N { print } n > N { exit }' "$LR_TMP/v.cl" > "$LR_TMP/v.sec" || lr_die "the sections of CHANGELOG.md at $mc could not be read"
      [ -s "$LR_TMP/v.sec" ] || continue
      head="$(lr_awk 'NR == 1 { print $2 }' "$LR_TMP/v.sec")"; lines="$(lr_awk 'END { print NR }' "$LR_TMP/v.sec")"; sum="$(md5 < "$LR_TMP/v.sec")"
      lr_need "heading of section $i" "$head"; lr_need "line count of section $i" "$lines"; lr_need "md5 of section $i" "$sum"
      n=$((n + 1)); printf 'section %s: %s lines md5 %s\n' "$head" "$lines" "$sum"
    done
    [ "$n" != 0 ] || lr_die "CHANGELOG.md at $mc holds no section"
    lr_extract "$mc" docs/backlog.md "$LR_TMP/v.bl"; lr_extract "$mc" docs/backlog.archive.md "$LR_TMP/v.ar"
    lr_awk '/^## BL-[0-9]/ { e++ } /^verify:/ { v++ } END { printf "docs/backlog.md: %d entries, %d verify lines\n", e, v }' "$LR_TMP/v.bl" || lr_die "docs/backlog.md at $mc could not be counted"
    lr_awk '/^## BL-[0-9]/ { e++ } /^verify:/ { v++ } END { printf "docs/backlog.archive.md: %d entries, %d verify lines\n", e, v }' "$LR_TMP/v.ar" || lr_die "docs/backlog.archive.md at $mc could not be counted"
    printf 'moved files: %s\n' "$moved"
    next="$(printf '%s\n' "$ver" | lr_awk -F. '{ print $1 "." ($2 + 1) ".0" }')"
    lr_need "next version" "$next"
    printf 'next version: %s\n' "$next"
    id="$(lr_awk -v G="$2" 'match($0, /^## BL-[0-9]+/) { n = substr($0, 7, RLENGTH - 6) + 0; if (n > m) m = n } END { m++; print (G + 0 > m) ? G + 0 : m }' "$LR_TMP/v.bl" "$LR_TMP/v.ar")"
    lr_need "next free id" "$id"
    printf 'next free id: BL-%s\n' "$id"
  } > "$3"
}
lr_check_rendered() { # D3: <written file> <values derived from git>
  local n
  n="$(lr_awk 'END { print NR }' "$2")"
  lr_awk 'F == 1 { w[FNR] = $0; n = FNR; next } { g[FNR] = $0 } END { for (i = 1; i <= n; i++) if (g[i] != w[i]) print "  | git: " w[i] "\n  | file: " g[i] }' F=1 "$2" F=2 "$1" > "$LR_TMP/render"
  [ ! -s "$LR_TMP/render" ] || { cat "$LR_TMP/render" >&2; lr_refuse D3 "$1 does not hold the values git gives (listed above)" "$n values read back" "run landed again"; }
}
lr_check_line() { # D3: <handoff file> <merge commit> <value>...: the landing's own line holds every value
  local f="$1" mc="$2" v n=0 bad=0
  shift 2
  lr_awk -v S="is origin/main $mc " '/^LANDED / && index($0, S) { print; exit }' "$f" > "$LR_TMP/line"
  for v in "$@"; do
    n=$((n + 1))
    [ "$(grep -cF -- "$v" "$LR_TMP/line")" != 0 ] || { printf '  | not in the line: %s\n' "$v" >&2; bad=1; }
  done
  [ "$bad" = 0 ] || lr_refuse D3 "the LANDED line of $f does not hold the values git gives (listed above)" "$n values read back" "correct or delete that line, then run landed again"
}
lr_cmd_landed() {
  local detach=1 nid=0 roster="" out="" left mc p t pt name line hooks held="" text="" n seam moved pushed next now
  while [ $# -gt 0 ]; do left=$#
    case "$1" in
      --no-detach) detach=0; shift ;;
      --next-id) nid="${2:-}"; nid="${nid#BL-}"; case "$nid" in ''|*[!0-9]*) lr_die "--next-id takes BL-<n>" ;; esac; shift 2 ;;
      --roster-file) roster="${2:-}"; shift 2 ;;
      --handoff-dir) out="${2:-}"; shift 2 ;;
      *) lr_die "landed: unknown argument $1" ;;
    esac; [ "$#" -lt "$left" ] || lr_die "landed: $1 needs a value"
  done
  [ -n "$out" ] && [ -d "$out" ] || lr_die "landed needs --handoff-dir <an existing directory>"
  if [ -n "$roster" ]; then
    [ -f "$roster" ] && [ "$(lr_awk 'END { print NR }' "$roster")" = 1 ] || lr_die "the roster file must hold one line"
    lr_first "$roster"; text="$LR_LINE"
  fi
  lr_find_pr
  [ "$LR_PRSTATE" = MERGED ] || lr_refuse D1 "no merged pull request holds the stamp" "gh reads: ${LR_PR:+#$LR_PR }${LR_PRSTATE:-none}" "lead-release.sh merge --release $LR_B"
  ( cd "$LR_R" || exit 2; exec gh pr view "$LR_PR" --json mergeCommit --jq .mergeCommit.oid ) < /dev/null > "$LR_TMP/mc" || lr_die "gh could not read #$LR_PR"
  lr_first "$LR_TMP/mc"; mc="$LR_LINE"
  lr_refs "$LR_B"
  lr_fetch_main "$LR_RMAIN"
  t="$(exec git -C "$LR_R" rev-parse --verify --quiet "${mc:-none}^{tree}")" || t=""
  if [ -z "$t" ] || ! ( git -C "$LR_R" merge-base --is-ancestor "$mc" "$LR_RMAIN" ); then
    lr_refuse D1 "the merge commit of #$LR_PR (${mc:-none}) is not on origin/main" "origin/main reads $LR_RMAIN" "read the pull request"
  fi
  p="$(exec git -C "$LR_R" rev-parse "${mc}^")" || p=""
  pt="$(exec git -C "$LR_R" rev-parse "${mc}^^{tree}")" || pt=""
  [ "$t" = "$LR_TREE" ] || lr_refuse D1 "what landed is not the tree that was pushed" "landed $t, pushed $LR_TREE, its parent $pt" "main moved before the merge: the landed tree was never gated"
  [ -n "$pt" ] && [ "$pt" != "$t" ] || lr_refuse D1 "the landed tree is also its parent's, so the comparison shows nothing" "landed $t, parent $pt" ""
  lr_say "landed: $mc (PR #$LR_PR), tree $t equals the pushed tree; its parent's is $pt"
  [ "$LR_RMAIN" = "$mc" ] || lr_reading origin-main "$LR_RMAIN is newer than this landing"
  # every value of the record and of the LANDED line is derived, and found not empty, before anything moves or is written
  name="${LR_V:-$(lr_short "$mc")}"
  lr_values "$mc" "$nid" "$LR_TMP/values"
  hooks="$(lr_awk 'sub(/^push hooks changed: /, "")' "$LR_TMP/values")"
  seam="$(lr_awk '/^section / { sub(/:/, ""); print; exit }' "$LR_TMP/values")"
  moved="$(lr_awk '/^moved files: / { print $3 }' "$LR_TMP/values")"
  next="$(lr_awk '/^next free id/ { sub(/:/, ""); sub(/^n/, "N"); print }' "$LR_TMP/values")"
  now="$(exec date '+%H:%M %Z %b %d')" || now=""
  lr_need time "$now"; lr_need parent "$p"; lr_need "push-hook list" "$hooks"; lr_need "seam section" "$seam"; lr_need "count of moved files" "$moved"; lr_need "next free id" "$next"
  if [ -f "$LR_LOCK" ]; then
    held="$(lr_lock_get stamp)"
    if [ "$held" != "$LR_STAMP" ] && [ "$detach" = 1 ]; then lr_refuse D2 "$(lr_lock_get branch) holds the window, so the main checkout stays where it is" "$LR_LOCK" "close that window, or give --no-detach"; fi
  fi
  if [ "$detach" = 1 ]; then
    lr_clean_state "$LR_R"
    [ -z "$LR_WHY" ] || lr_refuse D2 "the main checkout is dirty: $LR_WHY" "HEAD there is $(git -C "$LR_R" rev-parse HEAD)" "clean it, or give --no-detach"
    ( git -C "$LR_R" checkout -q --detach "$LR_RMAIN" ) || lr_die "the main checkout could not be detached at $LR_RMAIN"
    lr_say "main checkout detached at $LR_RMAIN"
    if [ "$held" = "$LR_STAMP" ]; then rm -f "$LR_LOCK"; lr_say "window closed"; fi
  else
    lr_reading main-checkout "left at $(git -C "$LR_R" rev-parse HEAD)"
    [ "$held" != "$LR_STAMP" ] || lr_reading window "still held by this release"
  fi
  if [ -d "$LR_WT" ]; then
    ( git -C "$LR_R" worktree remove "$LR_WT" ) && lr_say "worktree removed" || lr_reading worktree "$LR_WT was not removed"
  fi
  { cat "$LR_TMP/values"; [ -z "$roster" ] || cat "$roster"; } > "$out/landed-$name.txt" || lr_die "$out/landed-$name.txt could not be written"
  cp "$LR_TMP/moved" "$out/moved-by-$name.txt" || lr_die "$out/moved-by-$name.txt could not be written"
  lr_values "$mc" "$nid" "$LR_TMP/again"
  lr_check_rendered "$out/landed-$name.txt" "$LR_TMP/again"
  ( cmp -s "$LR_TMP/moved" "$out/moved-by-$name.txt" ) || lr_refuse D3 "$out/moved-by-$name.txt is not the list git gives" "$(lr_awk 'END { print NR }' "$LR_TMP/moved") paths" "run landed again"
  pushed="(PR #$LR_PR, tree $(lr_short "$t"), the stamp $(lr_short "$LR_STAMP") as pushed)"
  seam="Seam: $seam."
  moved="Moved files: moved-by-$name.txt ($moved)."
  line="LANDED $now:${LR_V:-an unversioned release} is origin/main $mc $pushed"
  if [ "$detach" = 1 ]; then line="$line; the main checkout is detached at $(lr_short "$LR_RMAIN")"; else line="$line; the main checkout was not moved"; fi
  if [ "$hooks" = none ]; then line="$line; no push hook changed."; else line="$line; push hooks changed: $hooks."; fi
  line="$line $seam $moved"
  line="$line A unit on $(lr_short "$p") moves once: git rebase --onto $mc $p.${text:+ $text} $next."
  n=0
  if [ -f "$out/handoff-line34-updates.md" ]; then n="$(lr_awk -v S="is origin/main $mc " '/^LANDED / && index($0, S) { n++ } END { print n + 0 }' "$out/handoff-line34-updates.md")"; fi
  if [ "$n" != 0 ]; then lr_reading handoff-line "handoff-line34-updates.md has it already"
  else
    if [ -f "$out/handoff-line34-updates.md" ] && [ -n "$(tail -c 1 "$out/handoff-line34-updates.md")" ]; then printf '\n' >> "$out/handoff-line34-updates.md"; fi
    printf '%s\n' "$line" >> "$out/handoff-line34-updates.md" || lr_die "the handoff line could not be appended"
    lr_say "$line"
  fi
  lr_check_line "$out/handoff-line34-updates.md" "$mc" "$pushed" "$seam" "$moved" "git rebase --onto $mc $p."
  lr_say "written: $out/landed-$name.txt, $out/moved-by-$name.txt"
}

lr_lock_get() { K="$1" lr_awk 'index($0, ENVIRON["K"] " ") == 1 { print substr($0, length(ENVIRON["K"]) + 2); exit }' "$LR_LOCK"; }
lr_live_gates() { # LR_GATES = the pids of live push gates, LR_DEAD the count of dead markers
  local f
  LR_GATES=""; LR_DEAD=0
  [ -f "$1/scripts/gate-wait.sh" ] || lr_die "$1/scripts/gate-wait.sh is not there"
  # shellcheck source=gate-wait.sh
  . "$1/scripts/gate-wait.sh"
  for f in "$LR_COMMON"/ai-dlc-gate-held.*; do
    [ -f "$f" ] || continue
    if gate_held_live "$f"; then LR_GATES="$LR_GATES ${f##*.}"; else LR_DEAD=$((LR_DEAD + 1)); fi
  done
}
lr_window_guard() { # <dir holding gate-wait.sh>: W2 and W3, for open and close alike
  lr_clean_state "$LR_R"
  [ -z "$LR_WHY" ] || lr_refuse W2 "the main checkout is dirty: $LR_WHY" "HEAD there is $(git -C "$LR_R" rev-parse HEAD)" "clean it"
  lr_live_gates "$1"
  [ -z "$LR_GATES" ] || lr_refuse W3 "a push gate is live (pid$LR_GATES); it must end before the main checkout moves" "$LR_DEAD dead marker(s) beside it" "wait for that push to end"
  [ "$LR_DEAD" = 0 ] || lr_reading dead-markers "$LR_DEAD push-gate marker(s) of ended processes"
}
lr_push_hook() { # LR_HOOK = the hook a push from the release worktree would run
  LR_HOOK="$(cd "$LR_WT" || exit 2; exec git rev-parse --git-path hooks/pre-push)" || LR_HOOK=""
  case "$LR_HOOK" in ''|/*) ;; *) LR_HOOK="$LR_WT/$LR_HOOK" ;; esac
}
lr_cmd_window() {
  local sub="${1:-}" names="" abandon=0 was to
  [ $# -eq 0 ] || shift
  case "$sub" in
    status)
      if [ -f "$LR_LOCK" ]; then lr_say "window held:"; sed 's/^/  /' "$LR_LOCK"; else lr_say "no window is held"; fi
      return 0 ;;
    open)
      [ "${1:-}" = --confirmed ] || [ $# -eq 0 ] || lr_die "window open: unknown argument $1"
      [ $# -eq 0 ] || shift
      names="$*"
      [ ! -f "$LR_LOCK" ] || lr_refuse W1 "$(lr_lock_get branch) holds the window" "opened $(lr_lock_get opened), restores $(lr_lock_get restore)" "lead-release.sh window close"
      [ -n "$names" ] || lr_refuse W4 "no --confirmed name is given" "0 names" "ask each session, then give the names that answered"
      lr_tree_state; [ -z "$LR_WHY" ] || lr_die "$LR_WHY"
      lr_window_guard "$LR_WT"
      if [ -f "$LR_WT/core/scripts/slot-pool.sh" ]; then
        lr_reading slots "slot-pool.sh status:"
        ( cd "$LR_WT" || exit 2; exec bash core/scripts/slot-pool.sh status ) < /dev/null 2>&1 | sed 's/^/  | /'
      else lr_reading slots "this tree has no slot-pool.sh"; fi
      lr_reading confirmed "$names"
      was="$(exec git -C "$LR_R" rev-parse HEAD)" || lr_die "HEAD of the main checkout could not be read"
      ( set -C; printf 'branch %s\nstamp %s\nrestore %s\nopened %s\nconfirmed %s\n' "$LR_B" "$LR_STAMP" "$was" "$(date '+%Y-%m-%d %H:%M:%S %Z')" "$names" > "$LR_LOCK" ) 2>/dev/null \
        || lr_refuse W1 "the window was taken while this one was opening" "$LR_LOCK" "lead-release.sh window status"
      ( git -C "$LR_R" checkout -q --detach "$LR_STAMP" ) || { rm -f "$LR_LOCK"; lr_die "the main checkout could not be detached at the stamp"; }
      lr_push_hook
      lr_extract "$LR_STAMP" .githooks/pre-push "$LR_TMP/hook"; lr_extract "$LR_BASE" .githooks/pre-push "$LR_TMP/hook.base"
      if [ ! -f "$LR_HOOK" ] || ! ( cmp -s "$LR_HOOK" "$LR_TMP/hook" ); then
        ( git -C "$LR_R" checkout -q --detach "$was" ) || lr_die "the main checkout could not be put back at $was; $LR_LOCK stays"
        rm -f "$LR_LOCK"
        lr_refuse W5 "the hook a push would run (${LR_HOOK:-none}) is not the stamp's; the main checkout is back at $(lr_short "$was") and the window is not held" "the stamp's hook is $(lr_awk 'END { print NR }' "$LR_TMP/hook") lines" "see core.hooksPath"
      fi
      if ( cmp -s "$LR_TMP/hook" "$LR_TMP/hook.base" ); then lr_reading hook "the stamp's hook is its base's: this release needs no window"
      else lr_reading hook "a push would run the stamp's hook, which differs from its base's"; fi
      lr_say "window open: the main checkout is at $LR_STAMP; close restores $was" ;;
    close)
      if [ "${1:-}" = --abandon ]; then abandon=1; shift; fi
      [ $# -eq 0 ] || lr_die "window close: unknown argument $1"
      [ -f "$LR_LOCK" ] || lr_die "no window is held"
      [ -z "$LR_WANT" ] || [ "$(lr_lock_get branch)" = "$LR_WANT" ] || lr_die "$(lr_lock_get branch) holds the window, not $LR_WANT"
      lr_window_guard "$LR_R"
      to="$(lr_lock_get restore)"
      if [ "$abandon" = 1 ]; then lr_refs main; lr_fetch_main "$LR_RMAIN"; to="$LR_RMAIN"; fi
      ( git -C "$LR_R" checkout -q --detach "$to" ) || lr_die "the main checkout could not be detached at $to; the window stays held"
      rm -f "$LR_LOCK"
      lr_say "window closed: the main checkout is at $to" ;;
    *) lr_die "usage: window open --confirmed <session>... | close [--abandon] | status" ;;
  esac
}

lr_cmd_restack() {
  local b="" v="" old new t held=""
  while [ $# -gt 0 ]; do
    [ $# -ge 2 ] && [ -n "$2" ] || lr_die "restack: $1 needs a value"
    case "$1" in --branch) b="$2" ;; --version) v="$2" ;; *) lr_die "restack: unknown argument $1" ;; esac
    shift 2
  done
  [ -n "$b" ] && ( git check-ref-format "refs/heads/$b" ) || lr_die "usage: restack [--release <branch>] --branch <new B> [--version V]"
  [ -z "$v" ] || lr_version_ok "$v"
  case "$b" in */*|.*|*.void-*|main) lr_die "'$b' cannot name a release here" ;; esac
  if [ "$b" != "$LR_B" ] && [ -f "$LR_HOME/$b/stamp" ] && [ "$LR_HOME/$b" != "$LR_W" ]; then lr_first "$LR_HOME/$b/stamp"; lr_refuse S12 "$b already holds a stamp" "stamp $LR_LINE" "choose another name"; fi
  lr_refs "$b"
  lr_fetch_main "$LR_RMAIN"
  lr_landed_as
  [ -z "$LR_LANDED" ] || lr_refuse R1 "the tree of $LR_B is on origin/main already, so there is nothing to restack" "the stamp's tree $LR_TREE; $LR_LANDED on origin/main has tree $(git -C "$LR_R" rev-parse "${LR_LANDED}^{tree}")" "lead-release.sh landed --release $LR_B --handoff-dir <dir>"
  [ -z "$v" ] || [ -n "$LR_V" ] || lr_refuse R1 "$LR_B has no version, and restack stamps the same release again, so it takes no --version" "the recorded version is empty, --version gives $v" "leave --version out, or void it and stamp with --version"
  lr_tree_state; [ -z "$LR_WHY" ] || lr_refuse R1 "$LR_WHY" "stamp $LR_STAMP" "put the worktree back"
  old="$LR_STAMP"
  if [ -f "$LR_LOCK" ]; then held="$(lr_lock_get stamp)" || held=""; [ -n "$held" ] || lr_die "$LR_LOCK names no stamp"; fi
  # the tree a move would give, computed with no worktree touched; a conflict gives none
  t="$(exec git -C "$LR_R" merge-tree --write-tree --merge-base="$LR_BASE" "$LR_RMAIN" "$old" 2> "$LR_TMP/mt")" || t=""
  if [ "$t" != "$LR_TREE" ]; then lr_restamp "$b" "$held" "${v:-$LR_V}"; return 0; fi
  [ -z "$v" ] || lr_refuse R1 "the tree does not change on origin/main, so the stamp only moves, and a move cannot change the version" "tree $LR_TREE on both; the recorded version is $LR_V, --version gives $v" "leave --version out"
  ( git -C "$LR_WT" -c rerere.enabled=false -c rebase.backend=merge rebase -q --onto "$LR_RMAIN" "$LR_BASE" ) < /dev/null > "$LR_W/restack.log" 2>&1 || {
    ( git -C "$LR_WT" rebase --abort ) 2>/dev/null
    ( git -C "$LR_WT" reset -q --hard "$old" ) || lr_die "$LR_WT could not be put back at $old"
    lr_refuse R1 "the stamp does not rebase onto origin/main" "origin/main $LR_RMAIN, base $LR_BASE; output in $LR_W/restack.log" "run restack again; a repeat goes to the owner of this program"
  }
  new="$(exec git -C "$LR_WT" rev-parse HEAD)" || lr_die "HEAD of $LR_WT could not be read; it is no longer at $old"
  ( cd "$LR_WT" || exit 2; exec bash scripts/validate-release-version.sh --range "$LR_RMAIN..HEAD" ) < /dev/null > "$LR_W/validator.log" 2>&1 || {
    sed 's/^/  | /' "$LR_W/validator.log" >&2
    ( git -C "$LR_WT" reset -q --hard "$old" ) || lr_die "$LR_WT could not be put back at $old"
    lr_refuse R1 "validate-release-version.sh refuses the moved stamp; its output is above" "range $LR_RMAIN..HEAD" "when a member has landed on its own, void it and stamp again without the member that landed; any other cause is in the output above"
  }
  rm -f "$LR_W/push.log" "$LR_W/push.rc" "$LR_W/accept-absent" "$LR_W/on"
  printf '%s\n' "$LR_RMAIN" > "$LR_W/base"
  printf '%s\n' "$b" > "$LR_W/branch"
  printf '%s\n' "$new" > "$LR_W/stamp"
  if [ -n "$held" ] && [ "$held" = "$old" ]; then
    B="$b" N="$new" lr_awk '/^branch / { print "branch " ENVIRON["B"]; next } /^stamp / { print "stamp " ENVIRON["N"]; next } { print }' "$LR_LOCK" > "$LR_LOCK.new" \
      && mv "$LR_LOCK.new" "$LR_LOCK" || lr_die "$LR_LOCK could not be rewritten; it still names $old"
    lr_reading window "$b holds the window now"
  fi
  lr_say "restacked: $new on origin/main $LR_RMAIN, tree unchanged, branch $b (was $(lr_short "$old") on $LR_B)"
  lr_stacked_on "$old"
}
lr_restamp() { # <new branch> <stamp holding the window> <version>: stamp the recorded members on origin/main, then void the old stamp
  local b="$1" v="$3" ow="$LR_W" ob="$LR_B" os="$LR_STAMP" m
  [ "$2" != "$os" ] || lr_refuse R2 "$ob holds the window and its tree changes on origin/main" "the main checkout stands at $os; origin/main $LR_RMAIN" "lead-release.sh window close --release $ob, restack, then window open for $b"
  [ "$b" != "$ob" ] && [ "$LR_HOME/$b" != "$ow" ] || lr_refuse R1 "the tree changes on origin/main, so the members are stamped again, and that needs a name $ob does not hold" "origin/main $LR_RMAIN, base $LR_BASE" "restack --branch <a new name>"
  [ -s "$ow/members" ] && [ -s "$ow/subject" ] || lr_die "$ow does not name the members and the subject"
  lr_reading restack "the tree changes on origin/main $LR_RMAIN: the members are stamped again as $b, and $ob stands until that stamp is recorded"
  set --
  while read -r m; do set -- "$@" "$m"; done < "$ow/members"
  lr_first "$ow/subject"; lr_plain_subject "$LR_LINE"
  printf '%s\n' "$LR_TEXT" > "$LR_TMP/subject"
  : > "$LR_TMP/candidates"; [ ! -f "$ow/candidates" ] || cp "$ow/candidates" "$LR_TMP/candidates"
  LR_AGAIN="$ob"
  lr_stamp "$v" "$b" "" "$LR_TMP/subject" "$LR_TMP/candidates" "$@"
  lr_set_release "$ow"
  lr_cmd_void
  lr_say "restacked: $ob is stamped again as $b; it needs its own pre-check"
}
lr_stacked_on() { # <stamp sha>: name every release stacked on it
  local d
  for d in "$LR_HOME"/*/; do
    d="${d%/}"
    case "${d##*/}" in *.void-*) continue ;; esac
    [ "$d" != "$LR_W" ] && [ -f "$d/stamp" ] || continue
    lr_first "$d/base"
    ( git -C "$LR_R" merge-base --is-ancestor "$1" "${LR_LINE:-none}" ) 2>/dev/null || continue
    lr_first "$d/branch"
    lr_reading stacked "$LR_LINE is stacked on $(lr_short "$1")"
  done
}
lr_cmd_void() {
  local to
  [ $# -eq 0 ] || lr_die "void: unknown argument $1"
  if [ -d "$LR_WT" ]; then
    ( export GIT_OPTIONAL_LOCKS=0; exec git -C "$LR_WT" status --porcelain --untracked-files=normal ) > "$LR_TMP/dirty" || lr_die "git status failed in $LR_WT"
    if [ -s "$LR_TMP/dirty" ]; then
      sed 's/^/  | /' "$LR_TMP/dirty" >&2
      lr_refuse X1 "the worktree of $LR_B is not clean (its paths are listed above); nothing is removed" "$(lr_awk 'END { print NR }' "$LR_TMP/dirty") path(s) in $LR_WT" "keep or remove them, then void again"
    fi
    ( git -C "$LR_R" worktree remove "$LR_WT" ) || lr_die "$LR_WT could not be removed"
  fi
  lr_refs "$LR_B"
  [ -z "$LR_RB" ] || lr_reading branch "$LR_B is on origin at $LR_RB; a new push needs another name or that branch deleted"
  if [ -f "$LR_LOCK" ] && [ "$(lr_lock_get stamp)" = "$LR_STAMP" ]; then lr_reading window "this release holds the window: lead-release.sh window close --abandon"; fi
  lr_stacked_on "$LR_STAMP"
  to="$LR_W.void-$(lr_short "$LR_STAMP")"
  [ ! -e "$to" ] || lr_die "$to is there already"
  mv "$LR_W" "$to" || lr_die "$LR_W could not be marked void"
  lr_say "void: $LR_B $LR_STAMP; kept in $to"
}

lr_landed_as() { # LR_LANDED = the commit of origin/main (fetched, LR_RMAIN) that holds the stamp's tree, empty when none does
  ( git -C "$LR_R" log -1 --format='%T %H' "$LR_RMAIN" ) > "$LR_TMP/log" || lr_die "$LR_RMAIN could not be read"
  ( git -C "$LR_R" log --first-parent --format='%T %H' "$LR_BASE..$LR_RMAIN" ) >> "$LR_TMP/log" || lr_die "the commits of origin/main could not be read"
  LR_LANDED="$(lr_awk -v T="$LR_TREE" '$1 == T { print $2; exit }' "$LR_TMP/log")" || lr_die "the commits of origin/main could not be compared"
}
lr_status_one() {
  local where
  lr_say "$LR_B: stamp $LR_STAMP, tree $LR_TREE, version ${LR_V:-none}${LR_ON:+, stacked}"
  lr_refs "$LR_B"
  if ( git -C "$LR_R" cat-file -e "${LR_RMAIN}^{commit}" ) 2>/dev/null; then
    lr_landed_as
    if [ -n "$LR_LANDED" ]; then lr_say "  landed: $LR_LANDED holds the stamp's tree on origin/main"; return 0; fi
  else lr_reading origin-main "$LR_RMAIN is not fetched here, so a landing cannot be read"; fi
  if [ "$LR_RMAIN" = "$LR_BASE" ]; then lr_say "  base: origin/main"; else lr_say "  base: $LR_BASE, origin/main is $LR_RMAIN"; fi
  lr_tree_state; lr_say "  worktree: ${LR_WHY:-clean at the stamp}"
  lr_precheck_state
  if [ "$LR_PC" != pass ] && [ -f "$LR_W/precheck.log" ] && [ "$LR_RC" = absent ]; then lr_say "  pre-check: running or stopped, no exit file"; return 0; fi
  lr_say "  pre-check: $LR_PC ($LR_PCWHY)"
  [ "$LR_PC" = pass ] || return 0
  lr_exit_of "$LR_W/push.rc"
  if [ -f "$LR_W/push.log" ] && [ "$LR_RC" = absent ]; then where="running or stopped, no exit file"
  elif [ "$LR_RC" = absent ] && [ -z "$LR_RB" ]; then where="waiting for the lead's push"
  elif [ "$LR_RC" != 0 ]; then where="exit $LR_RC, the branch on origin: ${LR_RB:-absent}"
  else lr_verify; if [ -z "$LR_VF" ]; then where="verified, ready to merge"; else where="not verified ($LR_VF): $LR_VFWHAT"; fi; fi
  lr_say "  push: $where"
}
lr_cmd_status() {
  local d n=0
  [ $# -eq 0 ] || lr_die "status: unknown argument $1"
  for d in "$LR_HOME"/*/; do
    d="${d%/}"; [ -f "$d/stamp" ] || continue
    lr_first "$d/branch"
    [ -z "$LR_WANT" ] || [ "$LR_LINE" = "$LR_WANT" ] || [ "${d##*/}" = "$LR_WANT" ] || continue
    n=$((n + 1))
    case "${d##*/}" in *.void-*) lr_say "${d##*/}: void"; continue ;; esac
    if ! lr_stamp_held "$d"; then lr_first "$d/branch"; lr_say "${LR_LINE:-${d##*/}}: its stamp object is gone"; continue; fi
    lr_set_release "$d"; lr_status_one
  done
  [ "$n" != 0 ] || lr_say "no release is stamped in $LR_HOME"
  if [ -f "$LR_LOCK" ]; then lr_say "window held by $(lr_lock_get branch)"; else lr_say "no window is held"; fi
}

lr_main() {
  set -uo pipefail
  local cmd="${1:-}" sub="" n a
  LR_WANT=""
  [ $# -eq 0 ] || shift
  case "$cmd" in
    stamp|precheck|push|verify-push|merge|landed|window|restack|void|status) ;;
    *) printf 'usage: lead-release.sh stamp|precheck|push|verify-push|merge|landed|window|restack|void|status ...\n' >&2; exit 2 ;;
  esac
  trap 'lr_empty_dir "$LR_TMP"' EXIT
  lr_init
  if [ "$cmd" = window ] && [ $# -gt 0 ]; then sub="$1"; shift; fi
  if [ "$cmd" != stamp ]; then
    n=$#
    while [ "$n" -gt 0 ]; do
      a="$1"; shift; n=$((n - 1))
      if [ "$a" != --release ]; then set -- "$@" "$a"; continue; fi
      [ "$n" -gt 0 ] && [ -n "$1" ] || lr_die "--release needs a value"
      LR_WANT="$1"; shift; n=$((n - 1))
    done
  fi
  case "$cmd$sub" in stamp|status|windowclose|windowstatus|window) ;; *) lr_select "$LR_WANT" ;; esac
  case "$cmd" in
    stamp) lr_cmd_stamp "$@" ;;
    precheck) [ $# -eq 0 ] || lr_die "precheck: unknown argument $1"; lr_cmd_precheck ;;
    push) [ $# -eq 0 ] || lr_die "push: unknown argument $1"; lr_cmd_push ;;
    verify-push) lr_cmd_verify_push "$@" ;;
    merge) lr_cmd_merge "$@" ;;
    landed) lr_cmd_landed "$@" ;;
    window) lr_cmd_window "$sub" "$@" ;;
    restack) lr_cmd_restack "$@" ;;
    void) lr_cmd_void "$@" ;;
    status) lr_cmd_status "$@" ;;
  esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
lr_main "$@"; exit $?
