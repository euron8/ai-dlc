#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# lead-release -- scripts/lead-release.sh carries a release from member commits to a verified landing, and refuses
# at each named row on the way.
#
# Usage: run.sh        Exit: 0 every assertion holds, 1 a regression, 2 fixture broken.
#
# WORLDS. One small seed (a repository with every member commit, and a bare origin) is built once and copied:
#   bundle    two members, versioned: stamp to landing, with the refusals of each step before its passing run
#   hook      one member that edits the push hook and deletes a fixture: window open, held, closed by the landing
#   single    one unversioned member, stamp to landing
#   stack     a release stamped on an unlanded one, restacked when that one lands; then a merge main moved under
#   offenders one repository, one release home per stamp: every stamp row, by a member or by an altered release commit
# The program runs in process (lead, checks); two starts of it as a program are cells.decl's cli rows.
#
# NO PRE-PUSH HOOK RUNS HERE. The line `push` prints is executed as printed, with core.hooksPath=/dev/null handed to
# git from outside it, and the lines the real hook would have added are appended to push.log. Each of those lines, and
# the stand-in pre-check's, is printed through the FORMAT STRING read out of its producer (fmt_of), so a producer that
# rewords its line fails this fixture.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc-drive.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc-drive.sh" >&2; exit 2; }
broken() { echo "FIXTURE BROKEN: $*" >&2; exit 2; }

WORK="$(mktemp -d)" || broken "mktemp failed"
WORK="$(cd "$WORK" && pwd -P)" || broken "the scratch directory cannot be entered"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT
mkdir "$WORK/bin" "$WORK/tmp" || broken "mkdir failed"
export TMPDIR="$WORK/tmp" PATH="$WORK/bin:$PATH" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
OUT="$WORK/out"; RC=0
PH=VERSION_PLACEHOLDER

# --- the producers' lines ---------------------------------------------------------------------------------
# fmt_of <file> <exact text holding one `printf '<format>'`>: FMT = that format, once the text is found on exactly one
# line that is no comment. The format is a literal, and nothing of the producer is evaluated.
fmt_of() {
  local n q="'"
  n="$(T="$2" awk '!/^[ \t]*#/ && index($0, ENVIRON["T"]) { n++ } END { print n + 0 }' "$1")"
  [ "$n" = 1 ] || broken "$1 holds $n line(s) with [$2], want 1: the producer was reworded, and lead-release.sh reads its line"
  FMT="${2#*printf "$q"}"
  case "$FMT" in *"$q"*) FMT="${FMT%%"$q"*}" ;; *) broken "[$2] does not hold a whole format" ;; esac
  case "$FMT" in ''|*'$'*|*'`'*) broken "[$2] is not one literal format" ;; esac
}
# rec_of <text>: REC = the placement-record line whose awk `print` holds that text on exactly one line that is no
# comment, for one unit, fx-b@consumer.
rec_of() {
  local n t='print "   ..    placement records: " '
  n="$(T="$1" awk '!/^[ \t]*#/ && index($0, ENVIRON["T"]) { n++ } END { print n + 0 }' "$HOOK")"
  [ "$n" = 1 ] || broken "$HOOK holds $n line(s) with [$1], want 1: the producer was reworded, and lead-release.sh reads its line"
  REC="${1#"$t"? \"}"; REC="   ..    placement records: 1${REC%\"*} fx-b@consumer"
}
HOOK="$ROOT/.githooks/pre-push"
rec_of 'print "   ..    placement records: " n " <fx>@consumer unit(s) skipped on a confirmed record:" s'; REC_N="$REC"
rec_of 'print "   ..    placement records: " m " <fx>@consumer unit(s) skipped on a content-keyed pass (a side record of exactly these keys):" t'; REC_M="$REC"
case "$REC_N" in '   ..    placement records: 1 <fx>@consumer unit(s) skipped on '*': fx-b@consumer') ;; *) broken "the placement-record line was not built: [$REC_N]" ;; esac
fmt_of "$HOOK" "printf 'pre-push: pregate-self-check passed on this tree (%s).\\n'"; F_GATE="$FMT"
fmt_of "$HOOK" "*) printf '   ok    %s\\n'"; F_OK="$FMT"
fmt_of "$HOOK" "if [ -s \"\$out/.vs\" ]; then printf '   ..    verdict store: %s fixture(s) skipped on a pass recorded elsewhere: %s\\n'"; F_STORE="$FMT"
fmt_of "$HOOK" "[ ! -s \"\$c/.vs.all\" ] || printf '   ..    verdict store: %s fixture(s) skipped on a pass recorded elsewhere: %s\\n'"; F_CONS="$FMT"
fmt_of "$HOOK" "printf '   SKIPPED -- this exact tree already passed the whole suite.\\n'"; F_WHOLE="$FMT"
fmt_of "$HOOK" "printf '\\npre-push: all gates green%s.\\n\\n'"; F_GREEN="$FMT"
fmt_of "$HOOK" "printf '\\npre-push: all gates green -- FIXTURE SUITE SKIPPED -- %s%s.\\n\\n'"; F_BANNER="$FMT"
fmt_of "$HOOK" "printf '%s %s\\n' \"\$\$\" \"\$(ps -o lstart= -p \"\$\$\" 2>/dev/null)\" > \"\$gate_held_f\""; F_HELD="$FMT"
PRE="$ROOT/scripts/pregate-self-check.sh"
fmt_of "$PRE" "&& printf 'pregate-self-check: recorded green for tree %s in %s; a push delivering it may proceed\\n'"; F_REC="$FMT"
fmt_of "$PRE" "printf 'pregate-self-check: NO RECORD written: the work tree was not clean, or moved, during this run; a push of it will be refused\\n'"; F_NOREC="$FMT"
export RELFX_REC="$F_REC" RELFX_NOREC="$F_NOREC"

# --- the seed ---------------------------------------------------------------------------------------------
SEED="$WORK/seed"; S="$SEED/repo"
world_repo "$S" || broken "the seed repository could not be made"
mkdir -p "$S/scripts" "$S/docs" "$S/src" "$S/.githooks" "$S/core/scripts" "$S/core/fixtures/fx-a" "$S/core/fixtures/fx-b" \
  "$S/core/skills/ai-dlc-update/reconcile" || broken "mkdir failed in the seed"
echo "HERMETIC-CONSUMED scripts/lead-release.sh"
echo "HERMETIC-CONSUMED scripts/backlog-rotate.sh"
echo "HERMETIC-CONSUMED scripts/validate-release-version.sh"
cp "$ROOT/scripts/lead-release.sh" "$S/scripts/lead-release.sh" \
  && cp "$ROOT/scripts/backlog-rotate.sh" "$S/scripts/backlog-rotate.sh" \
  && cp "$ROOT/scripts/validate-release-version.sh" "$S/scripts/validate-release-version.sh" \
  && cp "$ROOT/scripts/cite-grammar.sh" "$S/scripts/cite-grammar.sh" \
  && cp "$ROOT/scripts/backlog-reverify.sh" "$S/scripts/backlog-reverify.sh" \
  && cp "$ROOT/scripts/backlog-receipt-lib.sh" "$S/scripts/backlog-receipt-lib.sh" \
  && cp "$ROOT/scripts/gate-wait.sh" "$S/scripts/gate-wait.sh" \
  && cp "$ROOT/core/skills/ai-dlc-update/reconcile/lib.sh" "$S/core/skills/ai-dlc-update/reconcile/lib.sh" \
  || broken "a program the world runs could not be copied"
# The stand-in pre-check: the real one's two endings, through its own formats. It logs how it was started.
cat > "$S/scripts/pregate-self-check.sh" <<'STUB'
#!/usr/bin/env bash
printf 'class=%s args=%s\n' "${AI_DLC_SLOT_CLASS:-none}" "$*" >> "$RELFX_WORLD/pregate.calls"
cmp -s "$(git rev-parse --git-path hooks/pre-push)" .githooks/pre-push || { echo "stand-in pre-check: the hook a push would run is not this tree's" >&2; exit 2; }
if [ -f "$RELFX_WORLD/pregate.norecord" ]; then printf "$RELFX_NOREC" >&2; exit 0; fi
printf "$RELFX_REC" "$(git rev-parse 'HEAD^{tree}')" "$RELFX_WORLD/vs"
STUB
cat > "$S/core/scripts/slot-pool.sh" <<'STUB'
#!/usr/bin/env bash
echo "slot 3 live pid 4242 class seed"
STUB
printf '#!/usr/bin/env bash\n# the world push hook; nothing here runs it\nexit 0\n' > "$S/.githooks/pre-push"
# The stand-in gh: `pr merge` squashes the branch onto what the bare origin's main holds at that moment. Its state is
# <world>/prs, one `number state head branch merge-commit` line per pull request; any other call is refused.
cat > "$WORK/bin/gh" <<'STUB'
#!/usr/bin/env bash
S="$RELFX_WORLD/prs"; O="$RELFX_WORLD/origin.git"; [ -f "$S" ] || : > "$S"
sub="${1:-} ${2:-}"; shift 2
n=""; case "$sub" in "pr merge"|"pr view") n="$1"; shift ;; esac
b=""; base=""; subject=""; body=""; json=""; squash=0; state=""
while [ $# -gt 0 ]; do left=$#
  case "$1" in
    --head) b="$2"; shift 2 ;;
    --base) base="$2"; shift 2 ;;
    --title|--subject) subject="$2"; shift 2 ;;
    --body-file) body="$2"; shift 2 ;;
    --json) json="$2"; shift 2 ;;
    --state) state="$2"; shift 2 ;;
    --jq) shift 2 ;;
    --squash) squash=1; shift ;;
    *) echo "gh stand-in: unknown argument $1" >&2; exit 97 ;;
  esac; [ "$#" -lt "$left" ] || exit 97
done
case "$sub" in
  "pr list")
    [ "$json" = number,state,headRefOid ] && [ "$state" = all ] || exit 97
    awk -v b="$b" '$4 == b { print $1, $2, $3 }' "$S" ;;
  "pr create")
    [ "$base" = main ] && [ -f "$body" ] || exit 97
    h="$(git -C "$O" rev-parse --verify --quiet "refs/heads/$b")" || { echo "gh stand-in: no branch $b on the remote" >&2; exit 1; }
    n="$(awk 'END { print NR + 71 }' "$S")"
    echo "$n OPEN $h $b -" >> "$S"; printf '%s\n' "$subject" > "$RELFX_WORLD/pr.title"; echo "https://example.invalid/pull/$n" ;;
  "pr merge")
    [ "$squash" = 1 ] && [ -f "$body" ] || exit 97
    h="$(awk -v n="$n" '$1 == n && $2 == "OPEN" { print $3 }' "$S")"
    [ -n "$h" ] || { echo "gh stand-in: #$n is not open" >&2; exit 1; }
    t="$(git -C "$O" merge-tree --write-tree main "$h")" || { echo "gh stand-in: #$n does not merge cleanly" >&2; exit 1; }
    { printf '%s\n\n' "$subject"; cat "$body"; } > "$RELFX_WORLD/squash.message"
    c="$(git -C "$O" commit-tree "$t" -p main -F "$RELFX_WORLD/squash.message")" && git -C "$O" update-ref refs/heads/main "$c" || exit 1
    awk -v n="$n" -v c="$c" '$1 == n { $2 = "MERGED"; $5 = c } { print }' "$S" > "$S.new" && mv "$S.new" "$S" ;;
  "pr view")
    [ "$json" = mergeCommit ] || exit 97
    awk -v n="$n" '$1 == n { print $5 }' "$S" ;;
  *) echo "gh stand-in: unknown command $sub" >&2; exit 97 ;;
esac
STUB
chmod +x "$WORK/bin/gh" "$S/.githooks/pre-push" || broken "chmod failed"

echo 0.3.0 > "$S/VERSION"
cat > "$S/CHANGELOG.md" <<'DOC'
# Changelog

Newest first.

## [0.3.0] - 2026-01-03

### Third

Text three.

## [0.2.0] - 2026-01-02

### Second

Text two.

## [0.1.0] - 2026-01-01

### First

Text one.
DOC
cat > "$S/docs/backlog.md" <<'DOC'
# Backlog

Open entries.

## BL-1 — the first

Body one.

verify: manual

## BL-2 — the second

Body two.

verify: manual

## BL-3 — the third

Body three.

verify: manual
DOC
cat > "$S/docs/backlog.archive.md" <<'DOC'
# Backlog archive

## BL-7 — closed before

Body seven.

**LANDED (v0.2.0).** Done.

verify: sh true
DOC
echo 'echo a' > "$S/src/a.sh"; echo 'echo b' > "$S/src/b.sh"
printf 'echo %s\n' 1 2 3 4 5 6 7 8 9 > "$S/src/long.sh"
printf '%s\n' 1 2 3 4 5 6 7 8 9 > "$S/src/n.txt"
echo 'exit 0' > "$S/core/fixtures/fx-a/run.sh"; echo 'exit 0' > "$S/core/fixtures/fx-b/run.sh"

rewrite() { # <file> <awk program> [NAME=value ...]: replace the file by the program's output, which must differ
  local f="$1" p="$2"; shift 2
  awk "$@" "$p" "$f" > "$WORK/tmp/rewrite" || broken "awk failed on $f"
  ! cmp -s "$WORK/tmp/rewrite" "$f" || broken "an edit of $f changed nothing"
  cp "$WORK/tmp/rewrite" "$f"
}
save() { # <variable> <message>: commit the seed's tree and keep the sha
  world_commit "$S" "$2" || broken "the seed commit for $1 was not made"
  eval "$1=\"\$(world_git -C \"\$S\" rev-parse HEAD)\""
}
from() { world_git -C "$S" checkout -q --detach "$1" || broken "the seed could not go to $1"; }
block() { # <title>: a placeholder block above the first released heading
  rewrite "$S/CHANGELOG.md" '/^## \[/ && !d { d = 1; print "## [" p "] - 2026-01-01\n\n### " t "\n\nText of " t ".\n" } { print }' -v "t=$1" -v "p=$PH"
}
under() { # <BL id> <line>: that line under the entry's heading
  rewrite "$S/docs/backlog.md" '{ print } index($0, e " ") == 1 { print ""; print l }' -v "e=## $1" -v "l=$2"
}
entry() { printf '\n## %s\n\n%s\n\nverify: %s\n' "$1" "$2" "$3" >> "$S/docs/backlog.md"; }

# Two consumer candidate ids no ledger carries.
CAND=PC-S99999-FIXTURE-SEED; CAND2=PC-S99999-FIXTURE-OTHER

save BASE "0.3.0: the base"
# A: a section, a status line on an entry it did not file, a new entry, a fixture.
echo 'echo a2' >> "$S/src/a.sh"; echo '# a' >> "$S/core/fixtures/fx-a/run.sh"; block "Title A"
under BL-2 "**PARTIAL (v$PH).** A did one item."; entry "BL-8 — filed by A" "Body A." manual
save A "$PH: member A does a

Body of A.

Co-Authored-By: One <one@example.invalid>"
# D, stacked on A: edits the section it inherits and adds one line under A's entry.
rewrite "$S/CHANGELOG.md" '{ sub(/^Text of Title A[.]$/, "Text of A, edited by D."); print }'; under BL-8 "D adds a line."
save D "$PH: member D builds on A"
from "$BASE"
# B: a section, a deliberate edit of a released section, an entry it files and closes, a second fixture.
echo 'echo b2' >> "$S/src/b.sh"; echo '# b' >> "$S/core/fixtures/fx-b/run.sh"; block "Title B"
rewrite "$S/CHANGELOG.md" '{ print } /^Text two[.]$/ { print "B corrects this section." }'
entry "BL-9 — filed and closed by B" "Body B.

**LANDED (v$PH).** Done." "sh true"
save B "$PH: member B does b

Body of B.

Co-Authored-By: One <one@example.invalid>
Co-Authored-By: Two <two@example.invalid>"
from "$BASE"; echo u > "$S/src/u.txt"; save U "member U adds a file"
from "$BASE"; echo z > "$S/src/z.txt"; save Z "member Z adds another file"
from "$BASE"; echo '# changed by H' >> "$S/.githooks/pre-push"; rm -r "$S/core/fixtures/fx-b"; save H_COMMIT "member H edits the push hook"
from "$BASE"; echo 0.4.0 > "$S/VERSION"; save VB "$PH: writes VERSION"
from "$BASE"; rewrite "$S/src/n.txt" '{ sub(/^5$/, "five"); print }'; save X1 "$PH: five"
from "$BASE"; rewrite "$S/src/n.txt" '{ sub(/^5$/, "FIVE"); print }'; save X2 "$PH: FIVE"
from "$BASE"; under BL-2 "line of E1"; save E1 "$PH: E1"
from "$BASE"; under BL-2 "line of E2"; save E2 "$PH: E2"
from "$BASE"; rewrite "$S/CHANGELOG.md" '{ sub(/^Text two[.]$/, "Text two by L1."); print }'; save L1 "$PH: L1"
from "$BASE"; rewrite "$S/CHANGELOG.md" '{ sub(/^Text two[.]$/, "Text two by L2."); print }'; save L2 "$PH: L2"
from "$BASE"; block Two; block One; save PP "$PH: two blocks"
from "$BASE"; printf 'a last line with no newline' >> "$S/docs/backlog.md"; save NL "$PH: no newline"
from "$BASE"; block Left; rewrite "$S/CHANGELOG.md" '{ print } /^Text of Left[.]$/ { print "\n### Right\n\nText of Right." }'; save LR "$PH: two sections and nothing else"
from "$BASE"; entry "BL-8 — closed on a red receipt" "**LANDED (v$PH).** Done." "sh false"; block Red; save NR "$PH: red receipt"
from "$BASE"; printf '%s ours\n%s theirs\n' '<<<<<<<' '>>>>>>>' >> "$S/src/n.txt"; save MK "$PH: markers"
from "$A"; rewrite "$S/CHANGELOG.md" '{ sub(/^Text of Title A[.]$/, "Text of A, edited by D2."); print }'; save D2 "$PH: a second edit of A's section"
from "$A"; rewrite "$S/CHANGELOG.md" '/^## \[VERSION_PLACEHOLDER\]/ { s = 1; next } /^## / { s = 0 } !s'; save RB "$PH: removes A's block"
from "$BASE"; world_git -C "$S" mv src/long.sh src/moved.sh || broken "git mv failed"; save RN "$PH: renames long"
from "$BASE"; block Lead; rewrite "$S/CHANGELOG.md" '/^### Lead/ { print "Text above the first heading.\n" } { print }'; save PL "$PH: text above a heading"
from "$BASE"; entry "BL-8 — cites two candidates" "Body cites $CAND and $CAND2." manual; save CC "$PH: cites two candidates"
from "$BASE"; echo 'echo other' > "$S/src/a.sh"; save CF "another landing changes a.sh"
from "$BASE"; echo 0.4.0 > "$S/VERSION"; rewrite "$S/CHANGELOG.md" '/^## \[/ && !d { d = 1; print "## [0.4.0] - 2026-01-04\n\n### Other\n\nText of the other.\n" } { print }'; save VN "0.4.0: another landing takes the version"
from "$BASE"; echo 'if [ 1' >> "$S/src/long.sh"; save PB "$PH: end of long"
from "$BASE"; rewrite "$S/src/long.sh" '{ sub(/^echo 1$/, "echo one"); print }'; save PC "$PH: start of long"
MG="$(world_git -C "$S" commit-tree "$U^{tree}" -p "$U" -p "$Z" -m "a merge")" || broken "the merge commit was not made"
EM="$(world_git -C "$S" commit-tree "$BASE^{tree}" -p "$BASE" -m "$PH: nothing")" || broken "the empty commit was not made"
# A member naming an object this repository does not hold: the pick fails and leaves no unmerged file.
MO="$({ world_git -C "$S" ls-tree "$BASE:src"; printf '100644 blob %040d\tgone.txt\n' 7; } | world_git -C "$S" mktree --missing)" \
  && MO="$({ world_git -C "$S" ls-tree "$BASE" | awk -F'\t' '$2 != "src"'; printf '040000 tree %s\tsrc\n' "$MO"; } | world_git -C "$S" mktree)" \
  && MO="$(world_git -C "$S" commit-tree "$MO" -p "$BASE" -m "$PH: an object that is not here")" || broken "the unreadable member was not made"
from "$BASE"; rewrite "$S/docs/backlog.md" '/^## BL-2 / { s = 1 } /^## BL-3 / { s = 0 } !s'; save GB "$PH: removes BL-2"
from "$BASE"; rewrite "$S/CHANGELOG.md" '/^## \[0[.]2/ { s = 1 } /^## \[0[.]1/ { s = 0 } !s'; save GC "$PH: removes a released section"
from "$A"; rewrite "$S/CHANGELOG.md" '{ sub(/^### Title A$/, "### Title R"); print }'; save DR "$PH: another title for A's section"
from "$BASE"; under BL-2 "**PARTIAL (v$PH).** One item."; save ST "$PH: a status line and no block"
NONE="$(printf '%040d' 7)"
from "$BASE"
for v in A D D2 RB B U Z H_COMMIT VB X1 X2 E1 E2 L1 L2 PP NL LR NR PB PC MK MG EM RN PL CC CF VN GB GC DR ST; do
  eval "world_git -C \"\$S\" update-ref \"refs/keep/$v\" \"\$$v\"" || broken "refs/keep/$v was not made"
done
world_git init -q --bare "$SEED/origin.git" || broken "the bare origin was not made"
world_git -C "$S" push -q "$SEED/origin.git" "$BASE:refs/heads/main" "$Z:refs/seed/z" "$CF:refs/seed/cf" "$VN:refs/seed/vn" "$E1:refs/seed/e1" || broken "the seed push failed"
world_git -C "$S" remote add origin "$SEED/origin.git"
for v in user.name=lead user.email=lead@example.invalid commit.gpgsign=false maintenance.auto=false gc.auto=0; do
  world_git -C "$S" config "${v%%=*}" "${v#*=}" || broken "the seed's $v was not set"
done

# --- driving ----------------------------------------------------------------------------------------------
world() { # <name>: a copy of the seed, W
  W="$WORK/w.$1"
  cp -R "$SEED" "$W" && mkdir "$W/hand" "$W/user" || broken "the world $1 could not be copied"
  world_git -C "$W/repo" remote set-url origin "$W/origin.git" \
    && world_git -C "$W/repo" config core.hooksPath "$W/repo/.githooks" || broken "the world $1 could not be configured"
  home home
  export RELFX_WORLD="$W" HOME="$W/user"
}
PLACED=""
placed() { # <release>: PLACED gains where the world's release put its state: the release home it was given, or HOME
  PLACED="$PLACED$([ -s "$W/home/$1/stamp" ] && echo given)$([ -e "$W/user/.cache/ai-dlc/releases" ] && echo +home) "
}
drop() { case "$W" in "$WORK"/w.?*) rm -rf "$W" ;; esac; }
home() { export AI_DLC_RELEASE_HOME="$W/$1"; }
drive() { # <directory> <argument>...: the program's whole answer, in process, run from that directory
  local d="$1"; shift
  ( cd "$d" || exit 96
    . "$W/repo/scripts/lead-release.sh" || exit 97
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_main "$@" ) < /dev/null
}
lead() { drive "$@" > "$OUT" 2>&1; RC=$?; drive_note "$RC" "lead-release.sh ${2:-}" || :; }
TC=""
checks() { # <release> <check>...: the stamp's own checks, in order, over the commit TC
  local r="$1"; shift
  ( . "$W/repo/scripts/lead-release.sh" || exit 97
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_init
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_select "$r"
    for c in "$@"; do
      case "$c" in
        code) inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_code "$BASE" "$TC" ;;
        changelog) inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_changelog "$BASE" "$TC" 0.4.0 ;;
        stamped) inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_stamped "$BASE" "$TC" 0.4.0 ;;
        backlog) inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_backlog "$BASE" "$TC" 0.4.0 ;;
        validator) inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_validator "$BASE" ;;
        *) exit 97 ;;
      esac
    done ) < /dev/null > "$OUT" 2>&1; RC=$?
  drive_note "$RC" "the stamp's checks" || :
}
has() { grep -qF -- "$2" "$1"; }
count() { local n; n="$(grep -cF -- "$2" "$1")" || n=0; printf '%s' "$n"; }
missing() { # <text>...: WHY gains each text the output lacks
  local t
  for t in "$@"; do has "$OUT" "$t" || WHY="$WHY; the output lacks [$t]"; done
}
verdict() { # <label>: ok when WHY is empty
  if [ -z "$WHY" ]; then ok "$1"; else bad "$1 -- ${WHY#; }"; sed 's/^/        /' "$OUT"; fi
}
refused() { # <row> <label> <text>...: the last run refused at exactly that row, with its control and every text
  local row="$1" lab="$2"; shift 2
  WHY=""
  [ "$RC" = 1 ] || WHY="$WHY; exit $RC, want 1"
  [ "$(count "$OUT" 'lead-release: REFUSED ')" = 1 ] && has "$OUT" "lead-release: REFUSED $row: " || WHY="$WHY; want one refusal, at $row"
  missing 'lead-release:   control: ' "$@"
  verdict "$row: $lab"
}
passed() { # <label> <text>...: the last run ended 0 with no refusal and every text
  local lab="$1"; shift
  WHY=""
  [ "$RC" = 0 ] || WHY="$WHY; exit $RC, want 0"
  [ "$(count "$OUT" 'REFUSED')" = 0 ] || WHY="$WHY; it refused"
  missing "$@"
  verdict "$lab"
}
cannot() { # <label> <text>...: the last run ended 2, could not run, refused nothing and says every text
  local lab="$1"; shift
  WHY=""
  [ "$RC" = 2 ] || WHY="$WHY; exit $RC, want 2"
  [ "$(count "$OUT" 'REFUSED')" = 0 ] || WHY="$WHY; it refused"
  missing 'lead-release: cannot run: ' "$@"
  verdict "$lab"
}
same() { # <label> <got> <want>
  if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 -- got [$2], want [$3]"; fi
}
bare() { world_git -C "$W/origin.git" "$@"; }
on_origin() { bare rev-parse --verify --quiet "refs/heads/$1" || echo absent; }
whole() { # <new name>: the state of the release at H, for a restack to that name that must not touch it
  printf '%s/%s/%s/%s' "$(cat "$H/stamp" "$H/branch" "$H/base" | tr '\n' ' ')" "$(world_git -C "$H/tree" rev-parse HEAD)" "$(world_git -C "$H/tree" status --porcelain)" "$(ls -d "$AI_DLC_RELEASE_HOME/$1/tree" "$AI_DLC_RELEASE_HOME/$1/stamp" 2>/dev/null)"
}
main_to() { bare update-ref refs/heads/main "$1" || broken "origin's main could not be set to $1"; }
state() { # <release>: H, STAMP and TREE of it
  H="$AI_DLC_RELEASE_HOME/$1"
  read -r STAMP < "$H/stamp" || broken "$1 holds no stamp"
  TREE="$(world_git -C "$W/repo" rev-parse "$STAMP^{tree}")"
}
run_line() { # execute the line the last run printed, as printed
  local n line
  n="$(grep -c '^rm -f .* git -C .* push origin ' "$OUT")" || n=0
  line="$(grep '^rm -f .* git -C .* push origin ' "$OUT")"
  [ "$n" = 1 ] || { bad "push printed $n line(s) to run, want 1"; return 0; }
  ( export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/dev/null
    cd / && eval "$line" ) < /dev/null
}
gate_lines() { # <fixture>...: what a green gate adds to push.log: this tree, a run line per fixture, the closing line
  local f
  printf "$F_GATE" "$TREE" >> "$H/push.log"
  for f in "$@"; do printf "$F_OK" "$f" >> "$H/push.log"; done
  if [ $# -gt 0 ]; then printf "$F_GREEN" "" >> "$H/push.log"
  else printf "$F_BANNER" 'the read-set skip found no fixture whose inputs changed (the content key had changed)' "" >> "$H/push.log"; fi
}

echo "lead-release"

# --- bundle: two members, versioned -----------------------------------------------------------------------
world bundle
lead / stamp --version 0.4.0 --branch b1 "$A" "$B"
state b1
passed "stamp: two members make one release commit on origin's main" "stamped b1: $STAMP" "parent $BASE version 0.4.0" \
  "1 landed line(s) in docs/backlog.md" "parts of CHANGELOG.md hold the base's or their member's bytes" "moved to the archive: 1 BL-9"
world_git -C "$W/repo" show "$STAMP:CHANGELOG.md" > "$WORK/cl"; world_git -C "$W/repo" show "$STAMP:docs/backlog.md" > "$WORK/bl"
world_git -C "$W/repo" show "$STAMP:docs/backlog.archive.md" > "$WORK/ar"
same "stamp: a member's edit of a released section is in the release, in that section" \
  "$(awk '/^## \[/ { s = $2 } /^B corrects this section[.]$/ { print s }' "$WORK/cl")" "[0.2.0]"
same "stamp: the release block is dated, on top, and holds each member's section once, in member order" \
  "$(awk '/^## \[/ { n++; if (n == 1) h = ($0 ~ /^## \[0[.]4[.]0\] - [0-9-]+$/) ? "dated" : $0 } n == 1 && /^### / { t = t "|" $0 } END { print h t }' "$WORK/cl")" \
  "dated|### Title A|### Title B"
same "stamp: the status lines carry the version, and the landed entry is in the archive only" \
  "$(count "$WORK/bl" '**PARTIAL (v0.4.0).** A did one item.')/$(count "$WORK/bl" '## BL-9 ')/$(count "$WORK/ar" '## BL-9 ')/$(count "$WORK/ar" '**LANDED (v0.4.0).** Done.')" "1/0/1/1"
same "stamp: the message names the release, both members and each trailer once" \
  "$(world_git -C "$W/repo" log -1 --format=%B "$STAMP" | awk -v a="- $A member A does a" -v b="- $B member B does b" '
     NR == 1 { s = $0 } $0 == a || $0 == b { m++ } /^Co-Authored-By: / { t++ } END { print s "/" m "/" t }')" "0.4.0: member A does a/2/2"
lead / stamp --version 0.4.0 --branch b1 "$A" "$B"
refused S12 "a branch that holds a stamp is not stamped again" "stamp $STAMP" "void --release b1"

# cli-fail: the program refuses as the in-process run does.
drive / push > "$WORK/ip.out" 2> "$WORK/ip.err"; echo "$?" > "$WORK/ip.rc"
( cd / && FXCELL=cli-fail bash "$W/repo/scripts/lead-release.sh" push ) < /dev/null > "$WORK/cl.out" 2> "$WORK/cl.err"; echo "$?" > "$WORK/cl.rc"
if cmp -s "$WORK/ip.out" "$WORK/cl.out" && cmp -s "$WORK/ip.err" "$WORK/cl.err" && cmp -s "$WORK/ip.rc" "$WORK/cl.rc" \
  && [ "$(cat "$WORK/cl.rc")" = 1 ] && has "$WORK/cl.err" 'lead-release: REFUSED U1: no passed pre-check for this tree: no pre-check has run'; then
  ok "U1: push refuses before a pre-check, and the program and the in-process run answer alike"
else bad "U1: the program and the in-process run differ, or push did not refuse at U1"; sed 's/^/        /' "$WORK/cl.err"; fi

echo q > "$H/tree/stray"
lead / precheck
refused P1 "a dirty release worktree is not pre-checked" "is not clean: ?? stray"
rm "$H/tree/stray"
main_to "$Z"
lead / precheck
refused P2 "origin/main moved since the stamp" "origin/main $Z, the stamp's base $BASE"
main_to "$BASE"
: > "$W/pregate.norecord"
lead / precheck
refused P4 "exit 0 with no green record is not a pass" "names no green record for tree $TREE (exit file: 0)"
rm "$W/pregate.norecord"
lead / precheck
passed "precheck: the recorded green line for this tree and exit 0 pass" "pre-check passed: recorded green, exit 0"
same "precheck: it runs in the release class with no base argument" "$(tail -1 "$W/pregate.calls")" "class=release args="
world_git -C "$H/tree" checkout -q --detach "$BASE"
lead / push
refused U1 "a worktree whose HEAD is not the stamp" "is $BASE, not the stamp $STAMP"
world_git -C "$H/tree" checkout -q --detach "$STAMP"
bare update-ref refs/heads/b1 "$Z"
lead / push
refused U2 "the branch name is on origin already" "it holds $Z; main is present at $BASE"
bare update-ref -d refs/heads/b1
main_to "$Z"
lead / push
refused U3 "origin/main is not the stamp's base" "origin/main $Z, base $BASE"
main_to "$BASE"
rm "$H/precheck.rc"; echo stale > "$H/push.log"; echo 0 > "$H/push.rc"; echo fx-b > "$H/accept-absent"
lead / push
passed "push: the green record passes with its exit file absent, and that is printed as a reading" \
  "READING precheck: recorded green in the log; the exit file is absent" "rm -f $H/push.rc $H/accept-absent; env -u " "push origin $STAMP:refs/heads/b1"
same "push: it changes nothing a running push writes" "$(cd "$H" && cat push.log push.rc accept-absent 2>&1 | tr '\n' ' ')" "stale 0 fx-b "
cp "$OUT" "$WORK/push.out"; rm "$H/push.log" "$H/push.rc" "$H/accept-absent"

# The answer does not depend on where it is asked from, and the program gives it too.
drive / status > "$WORK/cwd.1" 2>&1; drive "$W/repo/docs" status > "$WORK/cwd.2" 2>&1; drive "$H/tree/src" status > "$WORK/cwd.3" 2>&1
if cmp -s "$WORK/cwd.1" "$WORK/cwd.2" && cmp -s "$WORK/cwd.1" "$WORK/cwd.3" && has "$WORK/cwd.1" "push: waiting for the lead's push"; then
  ok "status: the same answer from /, from inside the main checkout and from inside the release worktree"
else bad "status: the answer depends on the working directory, or it does not wait for the push"; sed 's/^/        /' "$WORK/cwd.1" "$WORK/cwd.2"; fi
( cd / && FXCELL=cli-pass bash "$W/repo/scripts/lead-release.sh" status ) < /dev/null > "$WORK/cl.out" 2> "$WORK/cl.err"; RC=$?
if [ "$RC" = 0 ] && cmp -s "$WORK/cl.out" "$WORK/cwd.1" && [ ! -s "$WORK/cl.err" ]; then
  ok "status: run as a program it exits 0 with the in-process answer"
else bad "status: the program's answer (exit $RC) is not the in-process one"; sed 's/^/        /' "$WORK/cl.out" "$WORK/cl.err"; fi

lead / verify-push
refused V1 "no push has written its exit file" "the push exit file is absent"
cp "$WORK/push.out" "$OUT"; echo stale > "$H/push.log"; echo 7 > "$H/push.rc"; echo fx-b > "$H/accept-absent"; run_line
same "push: the printed line, run as printed, lands the stamp, writes its own log and exit, and drops accepted absences" \
  "$(on_origin b1)/$(cat "$H/push.rc")/$(count "$H/push.log" stale)/$(ls "$H/accept-absent" 2>/dev/null)" "$STAMP/0/0/"
gate_lines fx-a; cp "$H/push.log" "$WORK/log.a"
printf '0\n0\n' > "$H/push.rc"
lead / verify-push
refused V1 "a two-line exit file" "the push exit file is malformed"
echo 1 > "$H/push.rc"
lead / verify-push
refused V1 "a push that ended 1" "the push exit file is 1"
echo 0 > "$H/push.rc"
bare update-ref refs/heads/b1 "$Z"
lead / verify-push
refused V2 "origin holds another commit at the branch" "origin holds $Z at b1, not the stamp $STAMP" "an absent branch reads 0 line(s)"
bare update-ref refs/heads/b1 "$STAMP"
{ printf "$F_GATE" "$BASE"; printf "$F_OK" fx-a fx-b; printf "$F_GREEN" ""; } > "$H/push.log"
lead / verify-push
refused V2 "a log of another tree's push" "0 line(s) name the tree $TREE, 1 say all gates green"
{ printf "$F_GATE" "$TREE"; printf "$F_OK" fx-a fx-b; } > "$H/push.log"
lead / verify-push
refused V2 "a log with no closing green line" "1 line(s) name the tree $TREE, 0 say all gates green"

{ cat "$WORK/log.a"; printf "$F_OK" fx-bb; printf "$F_CONS" 1 fx-b@consumer; printf '%s\n' "$REC_N" "$REC_M"; } > "$H/push.log"
lead / verify-push
refused V3 "a changed fixture named only as <fx>@consumer and as a longer name" "no skipped line of the push: fx-b" \
  "READING fixture: fx-a: 1 run line(s), 0 skipped line(s)" "READING fixture: fx-b@consumer is on 3 line(s); it does not stand for fx-b" \
  "2 changed fixture(s) read; the absent name lead-release-absent-control reads 0"
lead / merge
refused M1 "an unverified push is not merged" "the push is not verified (V3)"
lead / landed --handoff-dir "$W/hand"
refused D1 "nothing merged holds the stamp" "no merged pull request holds the stamp" "gh reads: none"
{ cat "$WORK/log.a"; printf "$F_WHOLE"; } > "$H/push.log"
lead / verify-push
passed "verify-push: the whole-suite line is its own reading and passes" "READING whole-suite: the push skipped the suite" "push verified: b1 holds $STAMP"
{ cat "$WORK/log.a"; printf "$F_STORE" 2 'fx-z fx-b'; } > "$H/push.log"
lead / verify-push
passed "verify-push: a fixture named second on the verdict-store line is found there" "READING fixture: fx-b: 0 run line(s), 1 skipped line(s)" "push verified"
cp "$WORK/log.a" "$H/push.log"
lead / verify-push --accept-absent fx-b
passed "verify-push: an accepted absence is printed" "READING accepted-absent: fx-b" "push verified"
rm "$H/accept-absent"
{ cat "$WORK/log.a"; printf "$F_OK" fx-b; } > "$H/push.log"
lead / verify-push
passed "verify-push: both changed fixtures on run lines pass" "READING fixture: fx-b: 1 run line(s), 0 skipped line(s)" "push verified"
main_to "$Z"
lead / merge
refused M1 "origin/main moved after the push" "origin/main $Z, base $BASE"
main_to "$BASE"
lead / merge
MERGED="$(on_origin main)"
passed "merge: the release is squashed onto origin's main" "merged #71; origin/main is $MERGED"
same "merge: main holds the stamp's tree on its base, under the release's subject and body" \
  "$(bare rev-parse main^)/$(bare rev-parse 'main^{tree}')/$(bare log -1 --format=%s main)/$(bare log -1 --format=%b main | grep -c "^- $B ")" \
  "$BASE/$TREE/0.4.0: member A does a (#71)/1"
lead / merge
passed "merge: run again it finds the pull request merged" "READING pull-request: #71 is merged already"

# Another release holds the window: landed leaves the main checkout alone; the gate marker holds close; abandon goes
# to origin's main, not to the recorded sha.
main_to "$Z"
lead / landed --release b1 --handoff-dir "$W/hand"
refused D1 "the merge commit is not on origin's main" "the merge commit of #71 ($MERGED) is not on origin/main" "origin/main reads $Z"
main_to "$MERGED"
lead / stamp --branch u1 "$U"
lead / window open --release u1 --confirmed ai-dlc-aa
passed "window open: a release that leaves the hook alone is told it needs no window" "the stamp's hook is its base's: this release needs no window"
lead / landed --release b1 --handoff-dir "$W/hand"
refused D2 "another release holds the window" "u1 holds the window"
lead / window close --abandon
passed "window close --abandon: the main checkout goes to origin's main as it is now" "the main checkout is at $MERGED"
same "window close --abandon: and it is there" "$(world_git -C "$W/repo" rev-parse HEAD)" "$MERGED"
world_git -C "$W/repo" checkout -q --detach "$BASE"
echo q > "$W/repo/stray"
lead / landed --release b1 --handoff-dir "$W/hand"
refused D2 "a dirty main checkout is not moved" "is not clean: ?? stray"
rm "$W/repo/stray"
ln -s /dev/null "$W/hand/moved-by-0.4.0.txt" || broken "ln failed"
lead / landed --release b1 --no-detach --handoff-dir "$W/hand"
refused D3 "a moved-files list that does not read back" "moved-by-0.4.0.txt is not the list git gives" "8 paths"
rm "$W/hand/moved-by-0.4.0.txt" "$W/hand/landed-0.4.0.txt"
echo "Roster sentence of the lead." > "$W/roster"
lead / landed --release b1 --handoff-dir "$W/hand" --roster-file "$W/roster" --next-id BL-40
passed "landed: the landing is read from origin and the main checkout is detached there" \
  "landed: $MERGED (PR #71), tree $TREE equals the pushed tree" "main checkout detached at $MERGED"
F="$W/hand/landed-0.4.0.txt"
SEC="$(world_git -C "$W/repo" show "$BASE:CHANGELOG.md" | awk '/^## \[0[.]2/ { exit } /^## \[0[.]3/ { f = 1 } f' > "$WORK/sec"; md5 < "$WORK/sec")"
WHY=""; cp "$F" "$OUT"
missing "origin/main: $MERGED (PR #71, tree $TREE, pushed commit $STAMP, version 0.4.0)" "section [0.3.0]: 6 lines md5 $SEC" \
  "docs/backlog.md: 4 entries, 4 verify lines" "docs/backlog.archive.md: 2 entries, 2 verify lines" "push hooks changed: none" \
  "next version: 0.5.0" "next free id: BL-40" "Roster sentence of the lead."
verdict "landed: the values file holds the landing, the sections below it, the counts, the next version and id, the roster line"
same "landed: the moved-files list is the release's own" \
  "$(tr '\n' ' ' < "$W/hand/moved-by-0.4.0.txt")" "CHANGELOG.md VERSION core/fixtures/fx-a/run.sh core/fixtures/fx-b/run.sh docs/backlog.archive.md docs/backlog.md src/a.sh src/b.sh "
lead / landed --release b1 --handoff-dir "$W/hand" --roster-file "$W/roster" --next-id BL-40
passed "landed: run again it appends no second line" "READING handoff-line: handoff-line34-updates.md has it already"
same "landed: one LANDED line, naming the landing and the file count" \
  "$(grep -c "^LANDED .*0[.]4[.]0 is origin/main $MERGED .*moved-by-0[.]4[.]0[.]txt (8)" "$W/hand/handoff-line34-updates.md")/$(count "$W/hand/handoff-line34-updates.md" LANDED)" 1/1
sed 's/ Moved files: moved-by-0[.]4[.]0[.]txt (8)[.]/ Moved files: moved-by-0.4.0.txt (7)./' "$W/hand/handoff-line34-updates.md" > "$WORK/altered"
cp "$WORK/altered" "$W/hand/handoff-line34-updates.md"
lead / landed --release b1 --handoff-dir "$W/hand" --roster-file "$W/roster" --next-id BL-40
refused D3 "a LANDED line that does not hold git's values" "| not in the line: Moved files: moved-by-0.4.0.txt (8)." "4 values read back"
rendered() { # <written file>: the values derived again from git, then compared with that file
  ( . "$W/repo/scripts/lead-release.sh" || exit 97
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_init
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_select b1
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_find_pr
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_values "$MERGED" 40 "$WORK/values"
    inproc_mark scripts/lead-release.sh; fx_inproc scripts/lead-release.sh; lr_check_rendered "$1" "$WORK/values"
    echo "values read back alike" ) < /dev/null > "$OUT" 2>&1; RC=$?
}
rendered "$F"
passed "landed: the written file read back equals the values git gives" "values read back alike"
awk '/^section \[0[.]3[.]0\]/ { sub(/6 lines/, "5 lines") } { print }' "$F" > "$WORK/altered"
rendered "$WORK/altered"
refused D3 "a written value that differs from git's" "| git: section [0.3.0]: 6 lines md5 $SEC" "| file: section [0.3.0]: 5 lines md5 $SEC"
placed b1; drop

# --- hook: a single release that edits the push hook -------------------------------------------------------
world hook
lead "$W/repo/src" stamp --branch h1 "$H_COMMIT"
state h1
passed "stamp: one member with no version leaves VERSION alone" "stamped h1: $STAMP" "version none"
lead / precheck
refused P4 "a release that edits the hook, pre-checked with no window open" "names no green record for tree $TREE (exit file: 2)"
lead / push
refused U1 "and it has no passed pre-check to push on" "names no green record for tree $TREE (exit file: 2)"
lead / window open
refused W4 "no session is named as confirmed" "no --confirmed name is given"
echo q > "$W/repo/stray"
lead / window open --confirmed ai-dlc-aa
refused W2 "a dirty main checkout" "is not clean: ?? stray"
rm "$W/repo/stray"
# A live push gate: this fixture's own process. No process is started here, because bash 3.2 can lose a later command's
# status while a background child is not waited for.
STARTED="$(ps -o lstart= -p "$$" 2>/dev/null)"; [ -n "$STARTED" ] || broken "ps gives no start time for this process"
MARK="$W/repo/.git/ai-dlc-gate-held.$$"
printf "$F_HELD" "$$" "$STARTED" > "$MARK"
lead / window open --confirmed ai-dlc-aa
refused W3 "a live push gate holds the window shut" "a push gate is live (pid $$)" "0 dead marker(s) beside it"
mv "$MARK" "$WORK/marker"
mkdir "$W/other"; printf '#!/usr/bin/env bash\nexit 0\n' > "$W/other/pre-push"; chmod +x "$W/other/pre-push"
world_git -C "$W/repo" config core.hooksPath "$W/other"
lead / window open --confirmed ai-dlc-aa
refused W5 "the hook a push would run is not the stamp's" "the hook a push would run ($W/other/pre-push) is not the stamp's"
same "W5: the main checkout is back and the window is free" "$(world_git -C "$W/repo" rev-parse HEAD)/$(ls -A "$AI_DLC_RELEASE_HOME")" "$BASE/h1"
world_git -C "$W/repo" config core.hooksPath "$W/repo/.githooks"
ln -s "$W/nowhere" "$AI_DLC_RELEASE_HOME/.window" || broken "ln failed"
lead / window open --confirmed ai-dlc-aa
refused W1 "a lock that appears between the look and the take" "the window was taken while this one was opening"
same "W1: the main checkout did not move" "$(world_git -C "$W/repo" rev-parse HEAD)" "$BASE"
rm "$AI_DLC_RELEASE_HOME/.window"
lead / window open --confirmed ai-dlc-aa ai-dlc-bb
passed "window open: the main checkout is at the stamp, whose hook differs from its base's; slots and names are printed" \
  "READING confirmed: ai-dlc-aa ai-dlc-bb" "| slot 3 live pid 4242 class seed" "a push would run the stamp's hook, which differs from its base's" "the main checkout is at $STAMP; close restores $BASE"
lead / window open --confirmed ai-dlc-aa
refused W1 "a second open of a held window" "h1 holds the window" "restores $BASE"
lead "$W/repo/src" precheck; lead / window close; lead "$W/repo/src" push
refused U4 "the window is closed again before the push" "the hook this push would run is not the stamp's own" "it would run $W/repo/.githooks/pre-push (" "window open --release h1 --confirmed"
lead / window open --confirmed ai-dlc-aa
mv "$WORK/marker" "$MARK"
lead / window close
refused W3 "a live push gate holds the window open" "a push gate is live (pid $$)"
lead / window status
passed "window status: the held window names its release" "window held:" "branch h1" "stamp $STAMP"
lead "$W/repo/src" push
passed "push: the same release is pushed with the window open" "push origin $STAMP:refs/heads/h1"
run_line; gate_lines
lead "$W/repo/src" verify-push
passed "verify-push: a deleted fixture directory is no changed fixture" "READING changed-fixtures: none" "push verified: h1 holds $STAMP"
lead "$W/repo/src" merge; MERGED="$(on_origin main)"
lead "$W/repo/src" landed --handoff-dir "$W/hand"
passed "landed: the hook release lands and closes its own window beside a live gate" "landed: $MERGED" "main checkout detached at $MERGED" "window closed" "push hooks changed: .githooks/pre-push"
same "landed: no lock is left and the main checkout is at origin's main" \
  "$([ -e "$AI_DLC_RELEASE_HOME/.window" ] && echo held || echo free)/$(world_git -C "$W/repo" rev-parse HEAD)" "free/$MERGED"
# The marker of an ended gate, with a pid above the system's highest: a reading, and close restores where the main
# checkout was.
lead / stamp --branch u1 "$U"
rm "$MARK"; printf "$F_HELD" 99999999 "$STARTED" > "$W/repo/.git/ai-dlc-gate-held.99999999"
lead / window open --release u1 --confirmed ai-dlc-aa
lead / window close
passed "window close: the marker of an ended gate is a reading, and the main checkout is restored" \
  "READING dead-markers: 1 push-gate marker(s) of ended processes" "window closed: the main checkout is at $MERGED"
placed h1; drop

# --- single: one unversioned member ------------------------------------------------------------------------
world single
awk 'BEGIN { for (i = 0; i < 300; i++) printf "%d", i % 10; print "" }' > "$W/subject"
lead "$ROOT" stamp --branch u/1 "$U"
cannot "stamp: a branch name with a slash is not taken" "'u/1' cannot name a release here"
lead "$ROOT" stamp --branch u1 --subject-file "$W/subject" "$U"
state u1
lead "$ROOT" precheck; lead "$ROOT" push; run_line; gate_lines
lead "$ROOT" verify-push
passed "verify-push: a release that changes no fixture passes with the empty list as a reading" "READING changed-fixtures: none" "push verified: u1 holds $STAMP"
lead "$ROOT" merge; MERGED="$(on_origin main)"
lead "$ROOT" landed --no-detach --handoff-dir "$W/hand"
passed "landed: an unversioned release lands; --no-detach leaves the main checkout" "landed: $MERGED" "READING main-checkout: left at $BASE" "an unversioned release is origin/main $MERGED"
same "landed: its files take the short sha, VERSION is the base's, and the next id counts the archive" \
  "$(sed -n 's/^next free id: //p' "$W/hand/landed-${MERGED:0:9}.txt")/$(bare show main:VERSION)/$(cat "$W/hand/moved-by-${MERGED:0:9}.txt")" "BL-8/0.3.0/src/u.txt"
same "merge: the pull request's title is cut at 250 characters, the squash subject is whole" \
  "$(cat "$W/pr.title")|$(bare log -1 --format=%s main)" "$(cut -c1-250 "$W/subject")|$(cat "$W/subject") (#71)"
lead "$ROOT" status
passed "status: the landed release reads as landed" "landed: $MERGED holds the stamp's tree on origin/main"
placed u1; drop
same "the three releases kept their state in the release home they were given, and none in HOME" "$PLACED" "given given given "

# --- stack: a release stamped on an unlanded one ------------------------------------------------------------
world stack
lead / stamp --version 0.4.0 --branch b1 "$A" "$U"
passed "stamp: one member with a block is enough, and the member without one is named" "READING no-block: no CHANGELOG.md block from: ${U:0:9}" "stamped b1: "
state b1; FIRST="$STAMP"; FIRST_TREE="$TREE"
lead / stamp --version 0.5.0 --branch b2 --on "$FIRST" "$B"
state b2
passed "stamp --on: a release stacked on an unlanded stamp" "parent $FIRST (stacked) version 0.5.0"
mkdir -p "$AI_DLC_RELEASE_HOME/a0/tree"; printf '%040d\n' 7 > "$AI_DLC_RELEASE_HOME/a0/stamp"; echo a0 > "$AI_DLC_RELEASE_HOME/a0/branch"
lead / status
passed "status: both releases are listed after one whose stamp object is gone" "a0: its stamp object is gone" "b1: stamp $FIRST" "b2: stamp $STAMP"
lead / push
cannot "a command with no --release is not run while two releases are stamped; the one with no stamp object is not named" "2 releases hold a worktree, so --release <branch> is needed; stamped: b1 b2"
lead / precheck --release a0
cannot "the release whose stamp object is gone cannot be run by name" "does not name a branch, a base and a stamp this repository holds"
lead / precheck --release b2
same "precheck: a stacked stamp is checked against its base" "$(tail -1 "$W/pregate.calls")" "class=release args=$FIRST"
lead / push --release b2
refused U3 "a stacked stamp is not pushed before its base lands" "the stamp is stacked" "restack --release b2"
lead / restack --release b2 --branch b1
refused S12 "a restack onto a name that holds a stamp" "b1 already holds a stamp"
lead / void --release b1
passed "void: the stamp stacked on it is named" "READING stacked: b2 is stacked on ${FIRST:0:9}" "void: b1 $FIRST"
same "void: its directory is kept under a void name, with no worktree" "$(cd "$AI_DLC_RELEASE_HOME" && ls -d b1*)/$(ls -d "$AI_DLC_RELEASE_HOME"/b1*/tree 2>/dev/null)" "b1.void-${FIRST:0:9}/"
NEWMAIN="$(world_git -C "$W/repo" commit-tree "$FIRST_TREE" -p "$BASE" -m '0.4.0: landed (#70)')"
world_git -C "$W/repo" push -q origin "$NEWMAIN:refs/heads/main" || broken "the first release could not be landed"
lead / window open --confirmed ai-dlc-aa
echo fx-b > "$H/accept-absent"
lead / restack --branch b3
state b2
passed "restack: once its base has landed with an equal tree the stamp moves under a new branch name, and so does its window" "READING window: b3 holds the window now" "restacked: $STAMP on origin/main $NEWMAIN, tree unchanged, branch b3"
same "restack: the moved stamp's parent and its recorded base are origin's main, and earlier accepted absences are gone" "$(world_git -C "$W/repo" rev-parse "$STAMP^")/$(cat "$H/base")/$(ls "$H/accept-absent" 2>/dev/null)" "$NEWMAIN/$NEWMAIN/"
lead / window status
passed "window status: the moved window names the new branch and stamp" "branch b3" "stamp $STAMP" "restore $BASE"
lead / window close --release b3
passed "window close: the moved window closes under the new name" "window closed: the main checkout is at $BASE"
lead / push --release b2; run_line; gate_lines fx-b
lead / verify-push --release b3
passed "verify-push: the restacked stamp answers to both its names and is pushed under the new one on the earlier pre-check" "push verified: b3 holds $STAMP"
# Main moves after the push, and the pull request is merged by hand on GitHub.
world_git -C "$W/repo" checkout -q --detach "$NEWMAIN"; echo late > "$W/repo/src/late.txt"
world_commit "$W/repo" "a landing in between" && world_git -C "$W/repo" push -q origin HEAD:refs/heads/main || broken "main could not be moved"
( cd "$W/repo" && gh pr create --base main --head b3 --title t --body-file "$H/body" && gh pr merge 71 --squash --subject t --body-file "$H/body" ) > "$WORK/gh.out" 2>&1 \
  || broken "the merge by hand failed: $(cat "$WORK/gh.out")"
lead / merge; MERGED="$(on_origin main)"
lead / landed --handoff-dir "$W/hand"
refused D1 "main moved before the merge, so what landed was never gated" "what landed is not the tree that was pushed" "pushed $TREE"
same "D1: nothing is written and the main checkout is not moved" "$(ls -A "$W/hand")/$([ "$(world_git -C "$W/repo" rev-parse HEAD)" = "$MERGED" ] && echo moved || echo still)" "/still"

# The release's tree reaches main by hand first, and its pull request is merged on top of that.
home byhand; main_to "$BASE"
lead / stamp --branch t1 "$U"
state t1; world_git -C "$W/repo" push -q origin "$STAMP:refs/heads/t1" || broken "t1 could not be pushed"
HAND="$(bare commit-tree "$TREE" -p "$BASE" -m 'landed by hand')" || broken "the landing by hand was not made"
LATER="$(bare commit-tree "$Z^{tree}" -p "$HAND" -m 'a landing after it')" || broken "the later landing was not made"
main_to "$LATER"
lead / restack --branch t2 --version 0.6.0
refused R1 "a restack of a release that landed, with another landing after it" "the tree of t1 is on origin/main already, so there is nothing to restack" \
  "the stamp's tree $TREE; $HAND on origin/main has tree $TREE" "lead-release.sh landed --release t1 --handoff-dir <dir>"
same "R1: the landed release with another after it stands whole" "$(whole t2)" "$STAMP t1 $BASE /$STAMP//"
main_to "$HAND"
lead / restack --branch t2
refused R1 "a restack of a release that is origin/main's tip" "the tree of t1 is on origin/main already, so there is nothing to restack" "$HAND on origin/main has tree $TREE"
same "R1: the release that is the tip stands whole" "$(whole t2)" "$STAMP t1 $BASE /$STAMP//"
( cd "$W/repo" && gh pr create --base main --head t1 --title t --body-file "$H/body" && gh pr merge 72 --squash --subject t --body-file "$H/body" ) > "$WORK/gh.out" 2>&1 \
  || broken "the merge onto the landing by hand failed: $(cat "$WORK/gh.out")"
lead / landed --handoff-dir "$W/hand"
refused D1 "a landed tree that is its parent's too" "the landed tree is also its parent's, so the comparison shows nothing" "landed $TREE, parent $TREE"
same "D1: nothing is written for it" "$(ls -A "$W/hand")/$(bare rev-parse main^)" "/$HAND"
drop

# --- restack: origin/main moves so that the stamp's tree would change ------------------------------------------
world restack
lead / stamp --version 0.4.0 --branch r1 --not-discharged "$CAND" "$A"
state r1; FIRST="$STAMP"
WAS="$FIRST r1 $BASE /$FIRST//"
main_to "$CF"
lead / restack --branch r2
refused S2 "the members do not apply on the new main" "READING restack: the tree changes on origin/main $CF: the members are stamped again as r2, and r1 stands until that stamp is recorded" "member ${A:0:9} does not apply: src/a.sh"
same "restack: a new stamp that is refused leaves the old one whole" "$(whole r2)" "$WAS"
main_to "$Z"
lead / window open --confirmed ai-dlc-aa; cp "$AI_DLC_RELEASE_HOME/.window" "$WORK/lock"
lead / restack --branch r2
refused R2 "a stamp that holds the window is not stamped again" "r1 holds the window and its tree changes on origin/main" "origin/main $Z" "window close --release r1"
same "R2: the lock and the stamp are as they were" "$(whole r2)/$(cmp "$WORK/lock" "$AI_DLC_RELEASE_HOME/.window" 2>&1)" "$WAS/"
lead / window close
lead / restack --branch r1
refused R1 "a new stamp under the old one's name" "that needs a name r1 does not hold" "origin/main $Z, base $BASE"
echo q > "$H/tree/stray"
lead / restack --branch r2
refused R1 "a restack from a dirty release worktree" "is not clean: ?? stray" "stamp $FIRST"
same "R1: the stamp with the dirty worktree stands" "$(whole r2)" "$FIRST r1 $BASE /$FIRST/?? stray/"
rm "$H/tree/stray"; world_git -C "$H/tree" checkout -q --detach "$BASE"
lead / restack --branch r2
refused R1 "a restack from a worktree whose HEAD is not the stamp" "is $BASE, not the stamp $FIRST"
same "R1: that stamp stands, and its worktree is left where it was" "$(whole r2)" "$FIRST r1 $BASE /$BASE//"
world_git -C "$H/tree" checkout -q --detach "$FIRST"
lead / restack --branch r2
state r2
passed "restack: when the tree changes the members are stamped again on origin/main and the old stamp is void" "stamped r2: $STAMP" "parent $Z version 0.4.0" "void: r1 $FIRST" "restacked: r1 is stamped again as r2; it needs its own pre-check"
same "restack: the new stamp has the members, subject and candidate line of the old, which keeps only a void directory" \
  "$(cat "$H/members")/$(world_git -C "$W/repo" log -1 --format=%s "$STAMP")/$(world_git -C "$W/repo" log -1 --format=%B "$STAMP" | grep -c "^Not-discharged: $CAND\$")/$(cd "$AI_DLC_RELEASE_HOME" && ls -d r1*)" \
  "$A/0.4.0: member A does a/1/r1.void-${FIRST:0:9}"
lead / push
refused U1 "a new stamp has no pre-check" "no pre-check has run for this stamp"
echo q > "$H/tree/stray"
lead / void
refused X1 "a dirty worktree is not voided" "the worktree of r2 is not clean" "| ?? stray" "1 path(s) in $H/tree"
same "X1: nothing is removed" "$(cat "$H/stamp" "$H/tree/stray" | tr '\n' ' ')" "$STAMP q "
rm "$H/tree/stray"
lead / void
passed "void: a clean worktree is removed" "void: r2 $STAMP"
lead / stamp --version 0.4.0 --branch r2 "$PL"
passed "stamp: a voided branch name and version are stamped again" "stamped r2: "
state r2; world_git -C "$W/repo" show "$STAMP:CHANGELOG.md" > "$WORK/cl"
passed "stamp: a single member keeps text above its first heading" "stamped r2: $STAMP"
same "stamp: and that text stands above the heading" "$(awk '/^Text above the first heading[.]$/ { a = NR } /^### Lead$/ { print (a && a < NR) ? "above" : "lost" }' "$WORK/cl")" above
lead / stamp --branch u1 "$U"; lead / window open --release u1 --confirmed ai-dlc-aa; cp "$AI_DLC_RELEASE_HOME/.window" "$WORK/lock"
EQ="$(bare commit-tree "$Z^{tree}" -p "$Z" -m 'an empty landing')" || broken "the empty landing was not made"
main_to "$EQ"
# A rebase left open in the release worktree: HEAD is the stamp and the tree is clean, and git starts no second one.
state r2
world_git -C "$H/tree" rebase -q -x false "$Z" > "$WORK/open.log" 2>&1
[ -d "$(world_git -C "$H/tree" rev-parse --path-format=absolute --git-path rebase-merge)" ] || broken "no rebase was left open: $(cat "$WORK/open.log")"
same "the release worktree with a rebase left open still reads as the stamp" "$(whole r3)" "$STAMP r2 $Z /$STAMP//"
lead / restack --release r2 --branch r3
refused R1 "a move that git does not rebase" "the stamp does not rebase onto origin/main" "origin/main $EQ, base $Z" "run restack again"
same "R1: the stamp that did not rebase stands whole" "$(whole r3)" "$STAMP r2 $Z /$STAMP//"
lead / restack --release r2 --branch r3
passed "restack: an equal tree moves while another release holds the window" "on origin/main $EQ, tree unchanged, branch r3"
same "restack: that window is unchanged" "$(count "$WORK/lock" "branch u1")/$(cmp "$WORK/lock" "$AI_DLC_RELEASE_HOME/.window" 2>&1)" "1/"
state u1
lead / restack --release u1 --branch u2 --version 0.6.0
refused R1 "a version for a release that has none" "u1 has no version, and restack stamps the same release again, so it takes no --version" "--version gives 0.6.0"
same "R1: the unversioned stamp stands whole" "$(whole u2)" "$STAMP u1 $Z /$STAMP//"

# Main took the version: the same members are stamped again under the next one.
home versions; main_to "$BASE"
lead / stamp --version 0.4.0 --branch r1 "$A" "$B"
state r1; FIRST="$STAMP"; WAS="$FIRST r1 $BASE /$FIRST//"
lead / restack --branch
cannot "restack: an option with no value" "restack: --branch needs a value"
lead / restack --branch r2 --on x
cannot "restack: an option it does not have" "restack: unknown argument --on"
lead / restack --branch r2 --version 0.5
cannot "restack: a version that is none" "'0.5' is not a version"
main_to "$VN"
lead / restack --branch r2
refused S5 "a restack onto a main that took the version" "version 0.4.0 is not above the base's" "VERSION of the base ${VN:0:9} reads 0.4.0" "lead-release.sh restack --release r1 --branch r2 --version <the next version>"
same "restack: without another version the old stamp stands whole" "$(whole r2)" "$WAS"
lead / restack --branch r2 --version 0.5.0
state r2
passed "restack --version: the members are stamped again under the next version" "parent $VN version 0.5.0" "void: r1 $FIRST" "restacked: r1 is stamped again as r2; it needs its own pre-check"
world_git -C "$W/repo" show "$STAMP:CHANGELOG.md" > "$WORK/cl"; world_git -C "$W/repo" show "$STAMP:docs/backlog.md" > "$WORK/bl"
world_git -C "$W/repo" show "$STAMP:docs/backlog.archive.md" > "$WORK/ar"
same "restack --version: heading, sections, VERSION, subject and both status lines carry the new version, and only the other landing the old one" \
  "$(awk '/^## \[/ { n++ } n < 3 && /^##/ { print ($1 == "##") ? $2 : $0 }' "$WORK/cl" | tr '\n' ' ')/$(world_git -C "$W/repo" show "$STAMP:VERSION")/$(world_git -C "$W/repo" log -1 --format=%s "$STAMP")/$(count "$WORK/bl" '**PARTIAL (v0.5.0).**')$(count "$WORK/ar" '**LANDED (v0.5.0).**')$(count "$WORK/bl" 'v0.4.0')$(count "$WORK/ar" 'v0.4.0')" \
  "[0.5.0] ### Title A ### Title B [0.4.0] ### Other /0.5.0/0.5.0: member A does a/1100"
EQ="$(bare commit-tree "$VN^{tree}" -p "$VN" -m 'an empty landing')" || broken "the empty landing was not made"
main_to "$EQ"
lead / restack --branch r3 --version 0.6.0
refused R1 "another version for a stamp that only moves" "the tree does not change on origin/main, so the stamp only moves, and a move cannot change the version" "the recorded version is 0.5.0, --version gives 0.6.0"
same "R1: the stamp stands whole" "$(whole r3)" "$STAMP r2 $VN /$STAMP//"

# One member of the release landed on its own: the release's tree stays the same on that main, and its message now
# names a member whose lines the new parent holds already.
home alone; main_to "$BASE"
lead / stamp --version 0.4.0 --branch r1 "$LR" "$E1"
state r1; WAS="$STAMP r1 $BASE /$STAMP//"
main_to "$E1"
lead / restack --branch r2
refused R1 "a move the release validator refuses, and its words are shown" "validate-release-version.sh refuses the moved stamp" "BL-2: changed by ${E1:0:9}" "range $E1..HEAD" "void it and stamp again without the member that landed"
same "R1: the stamp the validator refused on the new main stands whole" "$(whole r2)" "$WAS"
drop

# --- offenders: one release home per stamp --------------------------------------------------------------------
world offenders
stamp_of() { home "home.$1"; shift; lead / stamp --version 0.4.0 --branch b1 "$@"; }
plain_of() { home "home.$1"; shift; lead / stamp --branch b1 "$@"; }
stamp_of parent "$D"
refused S1 "a member whose parent is no earlier member" "git rebase --onto $BASE $A" "parent $A, base $BASE"
stamp_of merge "$MG"
refused S1 "a member that is a merge" "does not have exactly one parent"
stamp_of version "$A" "$VB"
refused S1 "a member that writes VERSION" "member $VB changes VERSION"
stamp_of nocommit "$A" "$NONE"
refused S1 "a member that names no commit" "member $NONE does not name a commit here"
stamp_of twice "$A" "$B" "$A"
refused S1 "a member given twice" "member $A is given twice" "members so far: $A $B"
stamp_of conflict "$X1" "$X2"
refused S2 "a file two members change in one place" "member ${X2:0:9} does not apply: src/n.txt is left unmerged"
same "S2: the refused stamp leaves no worktree" "$([ -e "$AI_DLC_RELEASE_HOME/b1/tree" ] && echo left || echo gone)" gone
stamp_of missing "$MO"
refused S2 "a member git cannot pick, with no unmerged file" "member ${MO:0:9} could not be picked; git's own words are above" "no unmerged file"
plain_of markers "$X1" "$MK"
refused S3 "a conflict marker in a file with two sides" "| src/n.txt holds a conflict marker" "the marker scan counts 2 on its seed"
plain_of empty "$EM"
refused S3 "a release that changes nothing" "the release changes no path"
plain_of sides "$PB" "$PC"
refused S3 "a file with two sides that no longer parses" "READING several-sides: src/long.sh: ${PB:0:9} ${PC:0:9}" "| src/long.sh does not parse" "the marker scan counts 2 on its seed"
plain_of rename "$RN" "$PC"
refused S3 "one member renames a file another edits" "| src/" "when another member edits a file this one renames, one owner builds on the other's commit"
stamp_of released "$L1" "$L2"
refused S4 "two members change one released section" "[0.2.0] is changed by both ${L1:0:9} and ${L2:0:9}"
stamp_of inherited "$A" "$D" "$D2"
refused S4 "two members edit one inherited section" "the section '### Title A'"
stamp_of unheld "$A" "$DR" "$D"
refused S4 "a member edits an inherited section another member took out" "member ${D:0:9} edits the section '### Title A' it inherits, and the release block no longer holds it"
stamp_of nosection "$GC" "$L1"
refused S4 "a released section one member removes and another changes" "CHANGELOG.md: [0.2.0] is changed by member ${L1:0:9} and is no longer there"
home home.low; lead / stamp --version 0.3.0 --branch b1 "$A"
refused S5 "a version that is not above the base's" "version 0.3.0 is not above the base's" "VERSION of the base ${BASE:0:9} reads 0.3.0"
stamp_of noblock "$U"
refused S6 "a versioned release with no member block" "no member carries a placeholder block in CHANGELOG.md, so the section of 0.4.0 would be empty" "1 member(s) read: ${U:0:9}"
stamp_of prelude "$PL" "$B"
refused S6 "text above a member's first heading, in a release of two" "member ${PL:0:9} writes text in its placeholder block above the first \`### \` heading, and the release has 2 members"
stamp_of blocks "$PP"
refused S6 "a member with two placeholder blocks" "member ${PP:0:9} carries 2 placeholder blocks of its own"
stamp_of unblock "$A" "$RB"
refused S6 "a member that removes the block it inherits" "member ${RB:0:9} removes a placeholder block it inherits"
plain_of unversioned "$A"
refused S6 "a member with a block in a release with no version" "member ${A:0:9} carries a placeholder block in CHANGELOG.md and the release has no version"
plain_of status "$ST"
refused S6 "a status line in a release with no version" "member ${ST:0:9} writes a vVERSION_PLACEHOLDER status line in docs/backlog.md and the release has no version" "1 such lines in the member, 0 in its parent"
plain_of line "$E1"
state b1
passed "stamp: another line under the same entry needs no version" "stamped b1: $STAMP" "version none"
stamp_of red "$NR"
refused S7 "backlog-rotate.sh refuses, and its words are shown" "backlog-rotate.sh refused; its output is above" "BL-8"
stamp_of entry "$E1" "$E2"
refused S9 "two members change one backlog entry" "BL-2 is changed by both ${E1:0:9} and ${E2:0:9}"
stamp_of sameid "$A" "$CC"
refused S9 "two members add one id" "docs/backlog.md: BL-8 is added by member ${CC:0:9} and is already there from ${A:0:9}"
stamp_of noentry "$GB" "$E1"
refused S9 "an entry changed after another member removed it" "docs/backlog.md: BL-2 is changed by member ${E1:0:9} and is no longer there"
stamp_of undone "$E1" "$GB"
refused S9 "an entry removed after another member changed it" "docs/backlog.md: BL-2 is removed by member ${GB:0:9} and changed by ${E1:0:9}"
plain_of removed "$U" "$GB"
state b1; world_git -C "$W/repo" show "$STAMP:docs/backlog.md" > "$WORK/bl"
passed "stamp: an entry one member removes and no other touches is taken out" "stamped b1: $STAMP"
same "stamp: and only that entry" "$(grep -o '^## BL-[0-9]*' "$WORK/bl" | tr '\n' ' ')" "## BL-1 ## BL-3 "
stamp_of newline "$NL"
refused S10 "a ledger with no final newline does not join back" "the parts of docs/backlog.md at ${NL:0:9} do not join back to its bytes"
awk 'BEGIN { for (i = 0; i < 900; i++) printf "x"; print "" }' > "$W/subject"
plain_of subject --subject-file "$W/subject" "$U"
refused S11 "the release validator refuses, and its words are shown" "validate-release-version.sh refuses the release" "subject is 900 long, over the ceiling of" "(arm H)"

plain_of uncited "$CC"
refused S13 "ledger text that names two consumer candidates the message does not" "2 candidate id(s) in the added lines" \
  "| $CAND:" "--consumer-candidate $CAND    when this release discharges it" "--not-discharged $CAND    when it only names it" \
  "| $CAND2:" "--consumer-candidate $CAND2    when this release discharges it" "--not-discharged $CAND2    when it only names it"
same "S13: what to do with a token that is no id is said once, not per id" "$(count "$OUT" "a token that is not a candidate id at all is rewritten by its member's owner in a shape that is not an id")" 1
home home.cited; lead / stamp --branch b1 --consumer-candidate "$CAND" --not-discharged "$CAND2" "$CC"
state b1
passed "stamp: the same member with both candidates named" "READING candidates: 2 consumer candidate id(s) in the added ledger lines, each named in the message" "stamped b1: $STAMP"
same "stamp: the message carries each candidate line as given" "$(world_git -C "$W/repo" log -1 --format=%B "$STAMP" | grep "$CAND\|$CAND2" | tr '\n' '|')" "Consumer candidate: $CAND|Not-discharged: $CAND2|"

# Altered release commits: each check over a commit one edit away from a good stamp, whose own commit passes first.
stamp_of good "$A" "$B" "$D"
state b1; TC="$STAMP"
passed "stamp: a member that edits the section it inherits, and adds a line under its predecessor's entry" \
  "READING inherited: member ${D:0:9} edits the section '### Title A' that ${A:0:9} wrote" "2 \`### \` line(s) added; PASS" "stamped b1: $STAMP"
world_git -C "$W/repo" show "$STAMP:CHANGELOG.md" > "$WORK/cl"
same "stamp: the inherited section is there once, with the edit" "$(count "$WORK/cl" '### Title A')/$(count "$WORK/cl" 'Text of A, edited by D.')/$(count "$WORK/cl" 'Text of Title A.')" 1/1/0
checks b1 code changelog stamped backlog
passed "four checks pass on the stamp's own commit" "each its member's" "parts of CHANGELOG.md hold" "moved to the archive: 1 BL-9"
alter() { # <file> <awk program>: TC = the stamp with that one file rewritten
  local t
  rewrite "$H/tree/$1" "$2"
  world_git -C "$H/tree" add -A && t="$(world_git -C "$H/tree" write-tree)" \
    && TC="$(world_git -C "$H/tree" commit-tree "$t" -p "$BASE" -F "$H/message")" && world_git -C "$H/tree" reset -q --hard "$STAMP" \
    || broken "the altered release commit was not made"
}
alter src/b.sh '{ print } END { print "echo more" }'
checks b1 code
refused S3 "a one-sided file that is not its member's" "| src/b.sh: ${B:0:9} has "
alter src/long.sh '{ print } END { print "echo 10" }'
checks b1 code
refused S3 "a changed path no member touches" "| src/long.sh: no member touches it"
alter CHANGELOG.md '$0 != "B corrects this section."'
checks b1 changelog
refused S4 "a member's edit of a released section is dropped" "| [0.2.0]: a member changed it, and the release does not hold that text"
alter CHANGELOG.md '{ sub(/^Text one[.]$/, "Text 1."); print }'
checks b1 changelog
refused S4 "a released section no member changed differs from the base's" "| [0.1.0]: no member changed it, and the release differs from the base"
alter CHANGELOG.md '/^## \[0[.]3/ { h = 1 } /^## \[0[.]2/ { h = 0 } h { k = k $0 "\n"; next } /^## \[0[.]1/ { printf "%s", k } { print }'
checks b1 changelog
refused S4 "released sections in another order" "out of the order of the base"
alter CHANGELOG.md '{ print } /^Text three[.]$/ { print "" }'
checks b1 changelog
refused S4 "one more blank line after an unchanged section" "| [0.3.0]: the blank lines after it differ from the base"
alter CHANGELOG.md '/^## \[0[.]3/ { print "## [VERSION_PLACEHOLDER] - 2026-01-01\n" } { print }'
checks b1 stamped
refused S5 "a placeholder left in a heading" "left in 1 heading(s) of CHANGELOG.md and on 0 status line(s)"
alter CHANGELOG.md '{ sub(/^## \[0[.]4[.]0\].*/, "## [0.4.0]"); print }'
checks b1 stamped
refused S5 "an undated top heading" "it reads: ## [0.4.0]"
alter docs/backlog.md '{ print } /^Body A[.]$/ { print "\n<br>**LANDED (vVERSION_PLACEHOLDER).** Done." }'
checks b1 stamped
refused S5 "a status line in a form the stamp does not write" "left in 0 heading(s) of CHANGELOG.md and on 1 status line(s)" '`**LANDED (vVERSION_PLACEHOLDER).**`'
alter docs/backlog.md '$0 != "D adds a line." { print } /^## BL-1 / { print ""; print "D adds a line." }'
checks b1 backlog
refused S8 "an added line under another entry's heading" "| BL-1: 1 line(s) more than the base, the members add 0"
alter docs/backlog.md '{ sub(/^Body A[.]$/, "Body Q."); print }'
checks b1 backlog
refused S7 "an entry whose text is not its member's" "| BL-8: its text is not its member's"
alter docs/backlog.md '{ print } END { print "" }'
checks b1 backlog
refused S7 "a backlog that ends in another shape than the base's" "docs/backlog.md ends in 1 blank line(s), the base's in 0"
awk '/^Members/ { f = 1 } f && $0 == "" { f = 0 } !f' "$H/message" > "$WORK/message"
world_git -C "$H/tree" commit -q --amend -F "$WORK/message" || broken "the message could not be amended"
checks b1 validator
refused S11 "two sections and no Members paragraph, so no member was compared" "arm G compared no member" "no member is compared"
drop

drive_check lead-release
report_end lead-release 191
