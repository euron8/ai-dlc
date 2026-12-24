#!/usr/bin/env bash
# pregate-self-check.sh -- a builder's own diff, checked in seconds, before a push asks for a gate slot.
#
# WHAT. The pre-push hook finds some classes of red only after the fixture pool; this runs those checks before a push
# asks for a slot. Of the hook's steps above the fixture suite it runs nine, and only when the diff can move them
# (section v); the push's own prefix is the one run of the others. Sections, in order:
#
#   h. the hook a push runs equals this tree's hook (HOOK-RESOLVE, below): a refusal (exit 2) otherwise.
#   rv. with a STACKED <base> only, the release triple over <base>..HEAD (see the usage block).
#   c. core/fixtures/procsub-staged-refusal/procsub-spell.awk over `git diff -U0 <base> -- 'core/*.sh' ':(exclude)core/fixtures/**'`
#      -- the diff the fixture builds, with <base> in place of its PIN. The grammar and its seeded
#      probe (procsub-spell-probe.diff beside it) are SINGLE-SOURCED: the fixture reads the same two
#      files, and neither reader restates them.
#   v. the hook's fixture hygiene step, its in-process cells step, its two backlog receipts steps, its claude-rules step,
#      its verdict-store identity step, its inputs.decl whole-row ratchet, its fixture git-env scrub and its plan shape step, each when the diff
#      touches a path that can move it (v_fires), run with the command text read out of the tree's hook. LIMITS, each of which leaves a red for
#      the push to find: a changed tracked file outside the trigger lists that a ledger line cites, a receipt reads, or a
#      fixture receipt is run from; origin/main moving after this run, since the receipts arms, the P2 ratchet, the
#      whole-row ratchet's arm r3 and the allowlist arm M4 compare with it; a diff that adds or removes a file which an invocations.decl `<c>+<k>x<glob>`
#      row counts, which does not fire the in-process step (no such row exists today); and the
#      --archive form on an unstamped tip, which does not read the owner's own entries: they are still in docs/backlog.md.
#      On such a tip neither form judges an efficiency close (E1, E2): the live form reads only `**LANDED (v<digit>`.
#      On a stacked <base>, receipts arm R11 also accepts a `verified <sha>` naming an unlanded commit of the predecessor,
#      an ancestor in the clone; the squash leaves it off main, so the push refuses it. There, too, a red that belongs to the
#      predecessor is not reported by the steps that compare with origin/main: they compare with the predecessor's tree.
#      The claude-rules, verdict-store identity, git-env and plan shape steps compare with nothing: they judge the whole tree. Triggered on a
#      stacked <base>, they report a predecessor's red too; not triggered, they are SKIPPED and that red is left to the push.
#   d. core/scripts/hermetic-run.sh validator-fork-budget, invocation counter armed -- the fork-budget fixture
#      itself, the most frequent catcher in the failure captures, with its invocations.decl rows judged (J3) as
#      the gate judges them; named `d:fork-budget`. On a clean tree it runs through scripts/seed-verdict-store.sh,
#      so its pass is recorded in the counted store the push reads and the push does not run it again.
#   e. the hook-driving fixtures, when the diff touches a pre-push hook or a script one names.
#   f. the fixtures the push would run that reach a changed path; every other fixture that reaches one is named as not run,
#      and so is every fixture the push would run that reaches none.
#   g. the hook's invalidation guard over the predicted set, with the units this run passed and recorded taken as reused,
#      as the push will take them. Such a unit whose git-range row differs from its key record stays selected: a new commit of the
#      same tree moves that row, and the push then runs the unit. LIMITS: it judges the key records and the counted store as
#      they stand now, so a record another run writes before the push can change the answer; a push of this very commit reuses
#      such a git-range unit, so the guard line here counts it as one more selected than the push does; with an empty diff
#      there is no prediction and it is SKIPPED. A unit the prediction already skips on a stored
#      pass is not reselected here, although a push of another commit runs it when its git-range row moved.
#
# THE SPELLING ARM'S SELF-PROBE RUNS FIRST, in both directions (the seeded offenders flagged r1-r4,
# the six correct spellings not flagged). A grammar that cannot flag its seed has not scanned the diff.
# A diff that adds ZERO lines to core/*.sh is reported as "EXAMINED NOTHING", never as a pass of the grammar.
#
# DISTRIBUTION-ONLY. This reads scripts/validate-*.sh and the enforcement map, none of which a consumer has.
#
# AI_DLC_PREGATE_ROOT, when set, names the tree whose hook (h) is compared and whose diff (c, v, e, f, g) is taken;
# the grammar and probe are always loaded from THIS script's own tree. That split is what lets the self-check
# be pointed at an older checkout (its validators judge that tree) while the grammar stays the current one. A checkout is
# refused (exit 2) when its hook lacks one of the four functions read out of it (inputs_decl_ratchet,
# readset_invalidation_guard, readset_excluded_re, ps_slug), its `PS_DECL_ROOT="..."` line or a step statement section v
# reads, when its scripts/validate-verdict-identity.sh lacks the `w2_pkg=...; w2_decl=...` line, or when the plan shape
# step's inputs.decl is missing, empty or holds a `*` line.
#
# The hook a push runs is the one git resolves (core.hooksPath honoured); it must exist and be byte-identical to
# $ROOT/.githooks/pre-push, else exit 2. A scratch root with no core.hooksPath therefore refuses (no hook would run).
#
# Usage: pregate-self-check.sh [--member] [<base>]     (default base: origin/main)
# A STACKED BASE (BL-1156): when <base> is absent from origin/main and a proper ancestor of HEAD (a release stacked on
# an unlanded one; pass the predecessor's sha), section rv runs `scripts/validate-release-version.sh --range
# <base sha>..HEAD` from $ROOT, so the release triple ranges from it rather than origin/main. That run scopes out arm D
# (local-main inheritance); the push still judges in default mode. Any other <base> prints one rv line and runs nothing.
# Exit: 0 = clean, 1 = at least one finding (the check and the lines are named), 2 = cannot run.
# A RED UNIT'S WHOLE OUTPUT IS KEPT (BL-1272): the printed red shows only its evidence lines and a capped tail, and the
# scratch dir is deleted on exit, so each red unit of sections d, e and f (a seeded unit, an `<fx>@consumer` unit, an
# undeclarable fixture run plain) is copied to `$(git rev-parse --git-common-dir)/ai-dlc-pregate-red/<unit>/`: `run`
# (tree, base, UTC time), `seed.out` (the section's whole seed-verdict-store.sh output) and `unit.out` (the unit's whole
# output; an `@consumer` unit's census log). Its red line names that dir. The three files are overwritten the next time
# that unit reds and are never removed by a green; read `run` to tell a stale dir from this run's. A green unit keeps
# nothing. A keep that fails prints `could not be kept` and changes no verdict or exit code. When the seeder of section e or f
# gives a unit no verdict (`cannot run`, exit 2), the same three files go to `ai-dlc-pregate-red/cannot-run.<e|f>/`, `unit.out`
# being the consumer census's whole output, with everything the seeder kept in `keep/` beside them.
# MANDATORY: .githooks/pre-push refuses a push of any tree this script has not recorded green (PREGATE_GATE span).
#
# --member: THE MEMBER MODE, for a release that edits .githooks/pre-push, whose tree hook can never equal the hook a
# push runs until the main checkout holds it. Section h does not apply the byte-identity refusal (it still refuses an
# absent hook); every other section runs as above.
# It NEVER writes the pregate record, so its pass never stands in for the gate: the push still needs a run without
# --member where the resolved hook equals the tree's.
#
# --stack-diff <owner-base> <owner-tip> <stacked>   (BL-1270; opt-in, read-only, its own exit code)
# What a STACKED or re-parented release changes beyond its owner's range, printed by path instead of reported by the
# hand that stacked it. <owner-base>..<owner-tip> is the owner's RANGE (not one commit); <stacked> is the stacking
# commit, taken against its first parent. It runs none of sections h, rv, c, v, d, e, f, g, never writes the pregate record, and the
# default path above is unchanged. One tab row per path the owner range touched or a finding names, ZERO rows included
# so an absence prints (`docs/backlog.md ... deleted=0`) instead of silence:
#   ROW <path> owner-del=N owner-add=N stack-del=N deleted=N nonowner-add=N lost-tokens=N
#   UNEXPECTED deleted <path>: <line>        a line <stacked> removes that the owner range did not remove
#   UNEXPECTED nonowner-add <path>: <line>   a line <stacked> adds that the owner range did not add
#   UNEXPECTED lost-token <path>: <token>    a token the owner range ADDED that <stacked>'s file no longer contains
#   UNEXPECTED nonowner-add-word <path>: <word>   a word <stacked> adds to the uninstall.sh `for fixture_dir in` list that the owner range did not add
#   UNEXPECTED deleted-word <path>: <word>        a word <stacked> removes from that list
#   NORMALIZED <class> <path> N              counted, never UNEXPECTED
# TOKENS: every `--flag` word on an owner-added USAGE line (one holding `usage:` in any case, or `USAGE=`) of a file
# outside docs/ and CHANGELOG.md, and every word holding a `/` on an owner-added line of an uninstall.sh. A flag token
# is lost when no USAGE line of the stacked file holds it (the same word in code does not count); a path token, when
# the stacked file does not hold it. A token the owner-base file already held (same scope) is not owner-added.
# Lines compare with VERSION_PLACEHOLDER and 0.NNNN.N version strings read as VER. NORMALIZED classes: version (the
# VERSION file; CHANGELOG.md `## ` heading lines; a line <stacked> removes and adds back at the same path, equal after
# that reading, once each: a status line stamped in place), changelog (CHANGELOG.md added lines: the stacked release's own entry), rotate (docs/backlog.md lines removed that docs/backlog.archive.md
# gains, and the reverse; and archive lines <stacked> adds that the owner range added to docs/backlog.md, once per owner-added line: an entry rotated after the owner wrote it), decl (invocations.decl files), uninstall-list (the one-line `for fixture_dir in` list of an
# uninstall.sh that <stacked> re-merges: judged by WORDS, not by line; every word <stacked> adds must be a word the
# owner range added and <stacked> removes none; N = the words it adds).
# CLEAN = exit 0 and no UNEXPECTED line. Exit: 0 clean, 1 at least one UNEXPECTED line, 2 cannot run.
# --- STACK-DIFF MODE (BL-1270): see the header usage; defined before psc_main, dispatched at the foot --------------
psc_stack_diff() {
  set -uo pipefail
  export LC_ALL=C
  [ "$#" -eq 4 ] || { echo "usage: $(basename "${BASH_SOURCE[0]}") --stack-diff <owner-base> <owner-tip> <stacked>" >&2; return 2; }
  local ob ot st sp d r W rc=0 p t
  d="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)" || return 2
  r="$(git -C "$d" rev-parse --show-toplevel 2>/dev/null)" || { echo "pregate-self-check: not inside a git work tree" >&2; return 2; }
  cd "$r" || return 2
  ob="$(git rev-parse --verify --quiet "${2}^{commit}")" && ot="$(git rev-parse --verify --quiet "${3}^{commit}")" \
    && st="$(git rev-parse --verify --quiet "${4}^{commit}")" && sp="$(git rev-parse --verify --quiet "${4}^1")" \
    || { echo "pregate-self-check: an argument does not resolve to a commit (stacked needs a parent)" >&2; return 2; }
  W="$(mktemp -d)" || return 2
  psd_tsv() { git diff -U0 --no-color --no-renames "$1" "$2" | awk '/^diff --git/{p=$4; sub(/^b\//,"",p); h=1; next} /^@@/{h=0; next} h{next} /^[+-]/{print p "\t" substr($0,1,1) "\t" substr($0,2)}'; }
  psd_tsv "$ob" "$ot" > "$W/O" || { rm -rf "$W"; return 2; }
  psd_tsv "$sp" "$st" > "$W/S" || { rm -rf "$W"; return 2; }
  # 1. lines: the owner file first, then the stacked's own diff; both read as VER-normalized text.
  awk -F'\t' -v OFS='\t' -v OWNER="$W/O" '
    function norm(t) { gsub(/VERSION_PLACEHOLDER/, "VER", t); gsub(/0[.][0-9][0-9][0-9][0-9][.][0-9]+/, "VER", t); return t }
    function words(txt, out,   n, w, i) { n = split(txt, w, /[ \t;]+/); for (i = 1; i <= n; i++) if (w[i] != "" && w[i] !~ /^(for|fixture_dir|in|do)$/) out[w[i]] = 1 }
    FILENAME == OWNER { if ($1 ~ /(^|\/)uninstall[.]sh$/ && $3 ~ /for fixture_dir in /) { if ($2 == "-") words($3, ownw_d); else words($3, ownw_a) }
      t = norm($3); if ($2 == "-") { od[$1 SUBSEP t]++; ond[$1]++ } else { oa[$1 SUBSEP t]++; ona[$1]++ }; seen[$1] = 1; next }
    { sl[++n] = $0
      p = $1; t = norm($3)
      if ($2 == "+") sa[p SUBSEP t]++
      if (p == "docs/backlog.md" && $2 == "-") bl_del[t] = 1
      if (p == "docs/backlog.archive.md" && $2 == "+") ar_add[t] = 1 }
    END {
      for (i = 1; i <= n; i++) {
        split(sl[i], a, "\t"); p = a[1]; k = a[2]; txt = a[3]; t = norm(txt)
        cls = ""
        if (k == "-") sdel[p]++
        if (p == "VERSION" || (p == "CHANGELOG.md" && txt ~ /^## /)) cls = "version"
        else if (p == "CHANGELOG.md" && k == "+") cls = "changelog"
        else if (p ~ /(^|\/)invocations[.]decl$/) cls = "decl"
        else if (p == "docs/backlog.md" && k == "-" && (t in ar_add)) cls = "rotate"
        else if (p == "docs/backlog.archive.md" && k == "+" && (t in bl_del)) cls = "rotate"
        else if (p == "docs/backlog.archive.md" && k == "+" && (("docs/backlog.md" SUBSEP t) in oa) && (++rot_u[t] <= oa["docs/backlog.md" SUBSEP t])) cls = "rotate"
        if (cls != "") { nm[cls SUBSEP p]++; continue }
        if (p ~ /(^|\/)uninstall[.]sh$/ && txt ~ /for fixture_dir in /) { ulp = p; if (k == "-") words(txt, uw_d); else words(txt, uw_a); continue }
        if (k == "-") {
          if ((p SUBSEP t) in od) { odu[p SUBSEP t]++; if (odu[p SUBSEP t] <= od[p SUBSEP t]) continue }
          if (((p SUBSEP t) in sa) && ++sv[p SUBSEP t] <= sa[p SUBSEP t]) { nm["version" SUBSEP p]++; continue }
          dl[p]++; seen[p] = 1; print "UNEXPECTED", "deleted " p ": " txt
        } else {
          if ((p SUBSEP t) in oa) { oau[p SUBSEP t]++; if (oau[p SUBSEP t] <= oa[p SUBSEP t]) continue }
          na[p]++; seen[p] = 1; print "UNEXPECTED", "nonowner-add " p ": " txt
        }
      }
      for (w in uw_a) if (!(w in uw_d)) { if ((w in ownw_a) && !(w in ownw_d)) ulok++; else { na[ulp]++; seen[ulp] = 1; print "UNEXPECTED", "nonowner-add-word " ulp ": " w } }
      for (w in uw_d) if (!(w in uw_a)) { dl[ulp]++; seen[ulp] = 1; print "UNEXPECTED", "deleted-word " ulp ": " w }
      if (ulok > 0) nm["uninstall-list" SUBSEP ulp] = ulok
      for (c in nm) { split(c, b, SUBSEP); print "NORMALIZED", b[1] " " b[2] " " nm[c] }
      for (p in seen) print "ROW", p, "owner-del=" (ond[p] + 0), "owner-add=" (ona[p] + 0), "stack-del=" (sdel[p] + 0), "deleted=" (dl[p] + 0), "nonowner-add=" (na[p] + 0)
    }' "$W/O" "$W/S" > "$W/out" || { rm -rf "$W"; return 2; }
  # 2. lost tokens, per owner-touched path: tokens of owner-added lines absent from the owner-base file, then from the stacked file.
  : > "$W/lost"
  cut -f1 "$W/O" | sort -u > "$W/paths"
  while IFS= read -r p; do
    case "$p" in docs/*|CHANGELOG.md) continue ;; esac
    awk -F'\t' -v P="$p" '$1 == P && $2 == "+" { n = split($3, w, /[ \t]+/); for (i = 1; i <= n; i++) {
        if (w[i] ~ /^--[A-Za-z0-9_-]+/ && $3 ~ /[Uu][Ss][Aa][Gg][Ee]:|USAGE=/) { t = w[i]; sub(/[^A-Za-z0-9_-]+$/, "", t); print t }
        else if (P ~ /(^|\/)uninstall[.]sh$/ && index(w[i], "/") > 0) print w[i] } }' "$W/O" | sort -u > "$W/tok"
    [ -s "$W/tok" ] || continue
    git show "${ob}:${p}" > "$W/obf" 2>/dev/null || : > "$W/obf"
    git show "${st}:${p}" > "$W/stf" 2>/dev/null || : > "$W/stf"
    while IFS= read -r t; do
      case "$t" in --*) grep -iE 'usage:|USAGE=' "$W/obf" > "$W/obu"; grep -iE 'usage:|USAGE=' "$W/stf" > "$W/stu" ;; *) cp "$W/obf" "$W/obu"; cp "$W/stf" "$W/stu" ;; esac
      grep -qF -- "$t" "$W/obu" && continue
      grep -qF -- "$t" "$W/stu" || printf '%s\t%s\n' "$p" "$t" >> "$W/lost"
    done < "$W/tok"
  done < "$W/paths"
  # 3. print: findings, then one row per path with the lost-token column joined in.
  grep -E '^(UNEXPECTED|NORMALIZED)' "$W/out" | sort
  awk -F'\t' '{ print "UNEXPECTED\tlost-token " $1 ": " $2 }' "$W/lost"
  awk -F'\t' -v OFS='\t' -v LOST="$W/lost" '
    FILENAME == LOST { lc[$1]++; seen[$1] = 1; next }
    $1 == "ROW" { r[$2] = $3 "\t" $4 "\t" $5 "\t" $6 "\t" $7; seen[$2] = 1 }
    END { for (p in seen) print "ROW", p, (p in r ? r[p] : "owner-del=0\towner-add=0\tstack-del=0\tdeleted=0\tnonowner-add=0"), "lost-tokens=" (lc[p] + 0) }' "$W/lost" "$W/out" | sort
  if grep -q '^UNEXPECTED' "$W/out" || [ -s "$W/lost" ]; then rc=1; fi
  rm -rf "$W"
  return "$rc"
}
# psc_red_keep <unit> <seed output|''> <unit output>: THE RED KEEP (BL-1272). Writes <git common dir>/ai-dlc-pregate-red/
# <unit>/ as `run` (tree, base, UTC time), `seed.out` and `unit.out`, overwriting the three names, and prints the dir.
# Run from $ROOT. Returns 1 and prints nothing when it cannot keep; a caller never turns that into a verdict or an exit.
psc_red_keep() {
  local u="$1" s="$2" o="$3" g k
  case "$u" in ''|.|..|*[!A-Za-z0-9._@-]*) return 1 ;; esac
  g="$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" && [ -d "$g" ] || return 1
  k="$g/ai-dlc-pregate-red/$u"
  mkdir -p "$k" || return 1
  printf 'tree %s\nbase %s\nwhen %s\n' "$(git rev-parse --verify --quiet 'HEAD^{tree}')" "${BASE:-}" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$k/run" || return 1
  if [ -n "$s" ]; then cp "$s" "$k/seed.out" || return 1; else printf 'no seed: this unit ran plain\n' > "$k/seed.out" || return 1; fi
  if [ -f "$o" ]; then cp "$o" "$k/unit.out" || return 1; else printf 'no unit output was written at %s\n' "$o" > "$k/unit.out" || return 1; fi
  printf '%s\n' "$k"
}
# psc_cannot_keep <section letter> <section dir>: THE SAME KEEP for a section whose seeder gave a unit no verdict (BL-1379):
# `cannot-run.<letter>`, plus the seeder's whole --keep directory as `keep/`, the last run's removed first.
psc_cannot_keep() {
  local k
  k="$(psc_red_keep "cannot-run.$1" "$2/seed" "$2/keep/consumer.out")" || return 1
  rm -rf "${k:?}/keep" && cp -R "$2/keep" "$k/keep" || return 1
  printf '%s\n' "$k"
}
psc_main() {
# An inherited GIT_DIR overrides `git -C`, for writes too, so section v's checkout and update-ref in its clone would move
# the caller's repository. The list is the one scripts/validate-backlog-receipts.sh unsets; nothing below reads any of them.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT
set -uo pipefail
PSC_LC="${LC_ALL-unset}" # the caller's locale, which section v hands back to the hook's steps
export LC_ALL=C

# NO -e, SO AN EXPANSION DEATH IS NOT A REFUSAL BY ITSELF. Under bash 3.2 a fatal arithmetic-expansion error
# under -u ends the script with the PREVIOUS command's status, which is usually 0, and the steps never run: a
# false clean. So exit 0 or 1 is honoured only once `done_` is set, as the last act before the verdict; any
# exit before it that is not an explicit refusal (2) becomes exit 2 here, with this message.
done_=0
W=""
on_exit() {
  local rc=$?
  [ -n "$W" ] && rm -rf "$W"
  if [ "$done_" != 1 ] && [ "$rc" -ne 2 ]; then
    printf 'pregate-self-check: the run died before its verdict (shell status %s) -- an early death is a refusal, never a clean run\n' "$rc" >&2
    exit 2
  fi
}
trap on_exit EXIT

MEMBER=0
if [ "${1:-}" = --member ]; then MEMBER=1; shift; fi
BASE="${1:-origin/main}"
[ "$#" -le 1 ] || { echo "usage: $(basename "${BASH_SOURCE[0]}") [--member] [<base>]" >&2; exit 2; }

# Walk UP for the marker, never count `..` hops.
walk_up() {
  local d="$1"
  while [ "$d" != "/" ] && [ ! -f "$d/VERSION" ]; do d="$(dirname "$d")"; done
  [ -f "$d/VERSION" ] || return 1
  printf '%s\n' "$d"
}
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SELF_ROOT="$(walk_up "$SELF_DIR")" || { echo "pregate-self-check: no VERSION marker above ${BASH_SOURCE[0]}" >&2; exit 2; }
if [ -n "${AI_DLC_PREGATE_ROOT:-}" ]; then
  ROOT="$(cd "$AI_DLC_PREGATE_ROOT" 2>/dev/null && pwd)" || { echo "pregate-self-check: AI_DLC_PREGATE_ROOT is not a directory" >&2; exit 2; }
  [ -f "$ROOT/VERSION" ] || { echo "pregate-self-check: no VERSION marker in AI_DLC_PREGATE_ROOT $ROOT" >&2; exit 2; }
else
  ROOT="$SELF_ROOT"
fi

command -v git >/dev/null 2>&1 || { echo "pregate-self-check: git is not on PATH" >&2; exit 2; }
AWK_FILE="$SELF_ROOT/core/fixtures/procsub-staged-refusal/procsub-spell.awk"
PROBE_FILE="$SELF_ROOT/core/fixtures/procsub-staged-refusal/procsub-spell-probe.diff"
for f in "$AWK_FILE" "$PROBE_FILE" "$ROOT/.githooks/pre-push"; do
  [ -s "$f" ] || { echo "pregate-self-check: missing or empty sibling $f" >&2; exit 2; }
done
cd "$ROOT" || exit 2
git rev-parse --git-dir >/dev/null 2>&1 || { echo "pregate-self-check: $ROOT is not a git work tree" >&2; exit 2; }
git rev-parse --verify --quiet "${BASE}^{commit}" >/dev/null 2>&1 \
  || { echo "pregate-self-check: base '$BASE' does not resolve to a commit in $ROOT" >&2; exit 2; }
# rv_base -> the base sha when it is a stacked base (see the usage block), else nothing.
rv_base() {
  local b h
  b="$(git rev-parse --verify --quiet "${BASE}^{commit}")" || return 0
  h="$(git rev-parse --verify --quiet 'HEAD^{commit}')" || return 0
  git rev-parse --verify --quiet 'origin/main^{commit}' >/dev/null 2>&1 || return 0
  [ "$b" != "$h" ] || return 0
  git merge-base --is-ancestor "$b" origin/main 2>/dev/null && return 0
  git merge-base --is-ancestor "$b" "$h" 2>/dev/null || return 0
  printf '%s\n' "$b"
}
RV_BASE="$(rv_base)"

W="$(mktemp -d)" || exit 2
# THE PREGATE RECORD (BL-1055). .githooks/pre-push refuses a push that delivers a tree with no record written here.
# One is written only on exit 0, and only when $ROOT's work tree is clean (no tracked change, no untracked
# non-ignored path) at the start AND at the end of this run with the same HEAD tree, so the record names exactly the
# tree every section judged. Path: <verdict store base>/pregate-green/<root commit>/<HEAD tree>; body `#format pg1`, then the
# tree, the base commit and the UTC time.
pg_state() { local t s; t="$(exec git rev-parse --verify --quiet 'HEAD^{tree}')" || return 1
  s="$(export GIT_OPTIONAL_LOCKS=0; exec git status --porcelain --untracked-files=normal)" || return 1; printf '%s\n%s' "$t" "$s"; }
PG_START="$(pg_state)" || PG_START=""
fail=0
fail_checks=""
note_fail() { fail=1; fail_checks="${fail_checks}${fail_checks:+, }$1"; }
# Per-arm wall seconds, from bash's own SECONDS (no fork): the figure BL-585 owes for each catcher alone.
t0=0
arm_start() { t0=$SECONDS; }
arm_took() { printf '   (%ss)\n' "$((SECONDS - t0))"; }

# --- (c) first, the part that is not already a script: the grammar's self-probe ------------------
printf '== c0. spelling grammar self-probe (seeded diff, both directions)\n'
PROBE_GOT="$(awk -f "$AWK_FILE" "$PROBE_FILE" | cut -d: -f1 | tr '\n' ' ')"
if [ "$PROBE_GOT" = "r1 r2 r3 r4 " ]; then
  printf '   ok: r1-r4 each flagged once, the six correct spellings not flagged\n'
else
  printf '   FAIL: the grammar read "%s" on its seeded probe, expected "r1 r2 r3 r4 " -- it cannot be trusted on a real diff\n' "$PROBE_GOT" >&2
  exit 2
fi

# --- (h) the hook a push runs equals this tree's hook ---------------------------------------------------
# Byte-identity is what makes this run's records the push's own: sections d, e and f seed through
# scripts/seed-verdict-store.sh and scripts/predict-push-set.sh, which read $ROOT's hook (its fxcount_arm and its
# composer), so the passes they record are the ones the push reuses; and the pregate record (the RECORD_HOME eval at the
# foot) is resolved from $ROOT's hook, so it lands where the push looks. A mismatch fails safe: a refusal, no record.
printf '== h. the hook a push runs equals this tree'"'"'s hook\n'
# HOOK-RESOLVE-BEGIN
# The hook a push from $ROOT would run is git's own answer (core.hooksPath honoured, absolute or relative, from a
# linked worktree too), never a hand-built $ROOT/.githooks path. A relative answer is relative to the cwd `-C` sets,
# so it is joined to $ROOT. That join is DEFENSIVE: the script has already `cd "$ROOT"`, so git's relative answer
# would resolve the same either way, and no receipt cell can fail it. When the resolved hook equals the base blob and
# only the tree hook differs, the tree hook is also compared with the MERGE-BASE copy of the hook: equal means the
# branch is behind ("rebase onto <base>"); different means the branch EDITED the hook, so rebasing would repeat the
# refusal, and the message says the push runs the resolved hook, not the edit, and that the checkout holding it must be
# updated or the push made from it. When no merge-base (or no hook blob at it) exists, the message says so and gives
# both remedies. When only the resolved hook moved, the message names the checkout holding it and three readings:
# <BASE> is an unlanded predecessor release that edited the hook (wait for it to land, then rebase and rerun); the
# checkout is detached at an unlanded hook-editing release for that release's push (wait for it to land and the
# re-detach at origin/main, then rerun); or it is stale or locally edited (ask the lead to re-detach it at origin/main).
# When both hooks moved, the message gives the same waits (an unlanded release the checkout is detached at, or a
# stacked <BASE>), --member for gating the branch's own edit, and the re-detach for a stale or edited checkout. An ABSENT resolved hook means a push runs no pre-push hook: refused. A resolved hook that
# is not byte-identical to $ROOT/.githooks/pre-push is refused, naming both paths and which side moved relative to
# <BASE>:.githooks/pre-push (BASE is the positional argument; when that blob is absent the side is reported unknown).
TREE_HOOK="$ROOT/.githooks/pre-push"
HOOK_REL="$(git -C "$ROOT" rev-parse --git-path hooks/pre-push 2>/dev/null)" && [ -n "$HOOK_REL" ] \
  || { printf 'pregate-self-check: git could not resolve the pre-push hook path of %s\n' "$ROOT" >&2; exit 2; }
case "$HOOK_REL" in /*) HOOK="$HOOK_REL" ;; *) HOOK="$ROOT/$HOOK_REL" ;; esac
[ -f "$HOOK" ] \
  || { printf 'pregate-self-check: a push from %s would run no pre-push hook (resolved %s is absent; set core.hooksPath .githooks)\n' "$ROOT" "$HOOK" >&2; exit 2; }
if [ "$MEMBER" = 0 ] && ! cmp -s "$HOOK" "$TREE_HOOK"; then
  if git -C "$ROOT" show "${BASE}:.githooks/pre-push" > "$W/base-hook" 2>/dev/null; then
    r_moved=1; t_moved=1; remedy=""
    cmp -s "$HOOK" "$W/base-hook" && r_moved=0
    cmp -s "$TREE_HOOK" "$W/base-hook" && t_moved=0
    if [ "$r_moved" = 1 ] && [ "$t_moved" = 0 ]; then
      side="the resolved hook moved"
      remedy="; the push will run ${HOOK}, held by the checkout whose hooks git resolves (in this repo's setup, the main checkout): if ${BASE} is an unlanded predecessor release that edited the hook (a stacked base), wait for it to land, then rebase and rerun; if that checkout is detached at an unlanded hook-editing release for that release's push, wait for that push to land and the main checkout to be re-detached at origin/main, then rerun; otherwise it is stale or its hook is locally edited: ask the lead to re-detach it at origin/main"
    elif [ "$r_moved" = 0 ] && [ "$t_moved" = 1 ]; then
      side="the tree hook moved"
      mb="$(git -C "$ROOT" merge-base HEAD "$BASE" 2>/dev/null)" || mb=""
      if [ -n "$mb" ] && git -C "$ROOT" show "${mb}:.githooks/pre-push" > "$W/mb-hook" 2>/dev/null; then
        if cmp -s "$TREE_HOOK" "$W/mb-hook"; then remedy="; the branch is behind: rebase onto ${BASE}"
        else remedy="; the branch edited the hook, but the push will run ${HOOK}, not the edit: update the checkout holding it (the main checkout) or push from that checkout; before READY run this script with --member, which skips this byte-identity refusal and records nothing"; fi
      else
        remedy="; the merge-base with ${BASE} is unavailable, so behind cannot be told from edited: rebase onto ${BASE}, or update the checkout holding ${HOOK} if the edit is intended"
      fi
    else
      side="both hooks moved"
      remedy="; the branch edited the hook while the checkout holding ${HOOK} (in this repo's setup, the main checkout) holds a different hook: if that checkout is detached at an unlanded hook-editing release for its push, or ${BASE} is a stacked base not yet landed, wait for it to land, then rebase and rerun; if the edit is this branch's own and must be gated, the push runs ${HOOK}, not the edit, so before READY run this script with --member, which skips this byte-identity refusal and records nothing; otherwise the checkout is stale or locally edited: ask the lead to re-detach it at origin/main"
    fi
    side="$side relative to ${BASE}:.githooks/pre-push${remedy}"
  else
    side="which side moved is unknown: ${BASE}:.githooks/pre-push is absent"
  fi
  printf 'pregate-self-check: the hook a push would run (%s) is not byte-identical to the tree hook (%s): %s\n' "$HOOK" "$TREE_HOOK" "$side" >&2
  exit 2
fi
# HOOK-RESOLVE-END
# THE MEMBER MODE skips the byte-identity refusal above; it names both hooks here, outside the HOOK-RESOLVE block.
if [ "$MEMBER" = 1 ]; then # member: identity not applied
  m_rel="same bytes as"; cmp -s "$HOOK" "$ROOT/.githooks/pre-push" || m_rel="NOT the bytes of"
  printf '   member mode: byte-identity not applied; the tree'"'"'s hook %s is %s the hook a push would run (%s); no pregate record will be written\n' "$ROOT/.githooks/pre-push" "$m_rel" "$HOOK"
else
  printf '   ok: %s is byte-identical to the tree'"'"'s hook\n' "$HOOK"
fi

# --- (rv) the release triple from a STACKED base (BL-1156) ------------------------------------------------
# The exact call the hook's rv_triple step makes, with the stacked base in place of origin/main. With no stacked base
# nothing runs here: the push judges the release triple.
printf '== rv. release version triple from a stacked base\n'
if [ -n "$RV_BASE" ]; then
  if ( bash scripts/validate-release-version.sh --range "$RV_BASE..HEAD" ) < /dev/null > "$W/rv.out" 2>&1; then
    printf '   ok: validate-release-version.sh --range %s..HEAD (arm D scoped out; the push still judges in default mode)\n' "$RV_BASE"
  else
    printf '   FAIL: validate-release-version.sh --range %s..HEAD:\n' "$RV_BASE"
    sed 's/^/     /' "$W/rv.out"
    note_fail "rv:release-triple-stacked"
  fi
else
  printf '   not stacked: %s is not a stacked base, so nothing runs here; the push judges the release triple\n' "$BASE"
fi

# --- (c) the spelling grammar over this diff ---------------------------------------------------------
printf '== c. procsub spelling arm r1-r4 over the diff against %s\n' "$BASE"
if ( git diff -U0 "$BASE" -- 'core/*.sh' ':(exclude)core/fixtures/**' ) > "$W/c.diff" 2> "$W/c.err"; then
  n_added="$(grep -c '^+[^+]' "$W/c.diff")" || n_added=0
  hits="$(awk -f "$AWK_FILE" "$W/c.diff")"
  if [ -n "$hits" ]; then
    printf '   FAIL: added line(s) discard a producer status (rule named first):\n'
    printf '%s\n' "$hits" | sed 's/^/     /'
    note_fail "c:spelling"
  elif [ "$n_added" -eq 0 ]; then
    printf '   EXAMINED NOTHING -- the diff adds no lines to core/*.sh outside core/fixtures/ (this is not a pass of the grammar)\n'
  else
    printf '   ok: %s added line(s), none reintroduces a discarded status\n' "$n_added"
  fi
else
  printf '   cannot run: git diff against %s failed: %s\n' "$BASE" "$(head -1 "$W/c.err")" >&2
  exit 2
fi

# red_print, read by sections v, d, e and f: a red unit's output, indented under its FAIL line. Lines matching
# <drop ERE> are skipped; every evidence line (`      | `, seed-verdict-store.sh's own pattern) prints, in source order,
# with the line directly above its block; the other lines are capped to their last <cap>, since a red with no verdict
# line prints its whole output.
red_print() { # <drop ERE> <cap> <file>
  awk -v drop="$1" -v cap="$2" '$0 ~ drop { next }
    { L[++n] = $0; if ($0 ~ /^      [|] /) E[n] = 1; else m++ }
    END { k = 0; for (i = 1; i <= n; i++) { if (!E[i]) k++; if (E[i] || E[i + 1] || k > m - cap) print "     " L[i] } }' "$3"
}
# THE MERGE-BASE every later section diffs from.
E_MB="$(exec git merge-base HEAD "$BASE" 2>/dev/null)" \
  || { printf 'pregate-self-check: no merge-base between HEAD and %s, so the diff sections v, e and f read is unknown\n' "$BASE" >&2; exit 2; }

# THE HOOK FUNCTIONS this script calls, cut out of $ROOT/.githooks/pre-push as scripts/predict-push-set.sh cuts fxcount_arm:
# from `<name>() {` at column 0 to the first `}` at column 0, or that one line when it ends in `; }`. Nothing of them is restated here. Each cut is made and checked on
# every run, before any fixture runs: an empty or unclosed one is a refusal, and so is one of the two that start
# scripts/invalidation-guard.sh when it no longer names the call, or when that script is absent, since each function then
# returns 0 having judged nothing.
hook_fn() { # <function name>: its text into $W/fn/<name>
  ( awk -v F="$1() {" 'index($0, F) == 1 { on = 1 } on { print } on && (/^}/ || (index($0, F) == 1 && /; }$/)) { ok = 1; exit } END { exit ok ? 0 : 1 }' "$TREE_HOOK" ) > "$W/fn/$1"
}
mkdir -p "$W/fn" "$W/g/out" || exit 2
: > "$W/g/passed" # the distribution units of sections d, e and f that passed AND were recorded in the counted store
for h_f in inputs_decl_ratchet readset_invalidation_guard readset_excluded_re ps_slug; do
  hook_fn "$h_f" || { printf 'pregate-self-check: the function %s could not be read out of %s\n' "$h_f" "$TREE_HOOK" >&2; exit 2; }
done
[ -s "$ROOT/scripts/invalidation-guard.sh" ] || { printf 'pregate-self-check: missing or empty %s\n' "$ROOT/scripts/invalidation-guard.sh" >&2; exit 2; }
for h_f in 'inputs_decl_ratchet --ratchet' 'readset_invalidation_guard --out'; do
  ( grep -qE "^[^#]*bash scripts/invalidation-guard[.]sh ${h_f#* }( |\$)" "$W/fn/${h_f% *}" ) \
    || { printf 'pregate-self-check: the function %s of %s does not call scripts/invalidation-guard.sh %s\n' "${h_f% *}" "$TREE_HOOK" "${h_f#* }" >&2; exit 2; }
done
# X_RE: the paths no fixture key holds, as the hook's own regex over the EXCLUDE names of scripts/suite-content-key.sh.
X_RE="$( . "$W/fn/readset_excluded_re" && readset_excluded_re )" && [ -n "$X_RE" ] \
  || { printf 'pregate-self-check: readset_excluded_re of %s named no excluded path\n' "$TREE_HOOK" >&2; exit 2; }

# --- (v) the pre-suite validators this diff can move (BL-1268 item 17) -------------------------------------
# Nine of the hook's own steps, each run only when a path of the diff from the merge-base to the work tree fires it:
#   hygiene    scripts/validate-fixture-hygiene.sh                 finding v:fixture-hygiene
#   inprocess  scripts/validate-fixture-inprocess.sh               finding v:fixture-inprocess
#   receipts   scripts/validate-backlog-receipts.sh, the live form  finding v:backlog-receipts
#   archive    the same script, the --archive form                  finding v:backlog-archive
#   rules      scripts/validate-claude-rules.sh                    finding v:claude-rules
#   identity   scripts/validate-verdict-identity.sh                finding v:verdict-identity
#   ratchet    the hook's inputs_decl_ratchet function             finding v:inputs-decl-ratchet
#   gitenv     scripts/validate-fixture-git-env.sh                 finding v:fixture-git-env
#   planshape  scripts/validate-plan-shape.sh                      finding v:plan-shape
# THE COMMAND IS THE HOOK'S. Each `step "` statement is read out of $ROOT/.githooks/pre-push and evaluated as the hook
# evaluates it, in the caller's locale; no flag is restated here. The hook must hold exactly one hygiene statement,
# one in-process statement, two receipts statements, one of them --archive, one claude-rules statement, one identity
# statement, one ratchet statement, one git-env statement and one plan shape statement, none holding `$` or a backtick. The ratchet's command is a
# function of the hook: its text (hook_fn) is defined in the subshell that evaluates the statement, and a run of it that
# prints a SKIP line is a refusal, since it judged nothing. That count, the allowlist names, the declared subjects, the
# names the rules, identity and plan shape triggers take and the self-probes are read on every run, triggered or not; anything else is a refusal (exit 2).
# THE TRIGGERS are v_fires, one path at a time. The hygiene allowlists are read from the validator's `*_ALLOW_REL=` lines.
# core/fixtures/<f>/.dist-only fires hygiene: its arm H15 reads the marker to decide whether each fixture ships.
# The in-process step also reads each fixture's DECLARED SUBJECTS (its guard line, its entry functions, its presence), so
# v_subjects derives them from the tree's inputs.decl files: each required (`!`) file line whose name ends in `.sh` or has no dot.
# The identity trigger is what the validator's three parts read: the pathspec of its arm W1, which holds the validator and
# both pre-push hooks, and for its arm W2 every path under the package directory, whatever its extension, and the one
# inputs.decl. Both W2 names are read on every run out of the validator's own `w2_pkg=...; w2_decl=...` line.
# The rules step also opens each file the fixture contract cites (arm A7) and fails a `paths:` glob that matches no tracked
# file (arm A2), so its trigger takes a names list, derived on every run: every path v_cited reads out of the contract, a
# superset of the files A7 opens, and every path the diff deletes, since only a deletion can empty a glob.
# The plan shape trigger is the hook's own: the inputs.decl by which the hook keys that step, found as the hook finds it, at
# <PS_DECL_ROOT><ps_slug of the step's title>/inputs.decl. A `dir/` line fires on any path under it, any other on that path.
# A STACKED BASE: the receipts forms, the P2 ratchet, the whole-row ratchet and M4 compare with origin/main whatever <base> says. That would judge
# the unlanded predecessor's entries as this release's own, and pass a row the predecessor removed and this release restores.
# There every step runs in one shared clone of HEAD under $W whose origin/main is the stacked base, and a red is a finding
# as anywhere else. The rules, identity, git-env and plan shape steps compare with nothing, so there they judge the predecessor's part too.
printf '== v. pre-suite validators the diff can move (fixture hygiene, fixture in-process cells, backlog receipts, claude-rules, verdict-store identity, inputs.decl whole-row ratchet, fixture git-env scrub, plan shape)\n'
V_HYG=scripts/validate-fixture-hygiene.sh
V_INP=scripts/validate-fixture-inprocess.sh
V_REC=scripts/validate-backlog-receipts.sh
V_RUL=scripts/validate-claude-rules.sh
V_VID=scripts/validate-verdict-identity.sh
V_RAT=scripts/invalidation-guard.sh
V_ENV=scripts/validate-fixture-git-env.sh
V_PLA=scripts/validate-plan-shape.sh
V_CON=.claude/rules/fixture-contract.md
V_NL='
'
mkdir -p "$W/v" || exit 2
v_refuse() { printf 'pregate-self-check: section v cannot run: %s\n' "$1" >&2; [ -z "${2:-}" ] || sed 's/^/     /' "$2" >&2; exit 2; }
v_stmts() { # <validator path or function name>: the hook's column-0 step statements whose COMMAND holds that word, one joined line each
  awk -v V="$1" '
    !on && /^step "/ { on = 1; s = "" }
    !on { next }
    { l = $0; more = sub(/\\$/, "", l); s = s l; if (more) next
      on = 0; c = s; sub(/^step "[^"]*"/, "", c); n = split(c, w, /[ \t]+/)
      for (i = 1; i <= n; i++) if (w[i] == V) { print s; break } }' "$ROOT/.githooks/pre-push"
}
v_read() { # <the command's word: a validator path, or a hook function> <count> <file> [<the script a function starts>]
  local n
  [ -s "$ROOT/${4:-$1}" ] || v_refuse "${4:-$1} is missing or empty"
  v_stmts "$1" > "$3" || v_refuse "the hook could not be read for $1"
  n="$(grep -c . "$3")" || n=0
  [ "$n" -eq "$2" ] || v_refuse "$ROOT/.githooks/pre-push holds $n step statement(s) running $1, expected $2; read:" "$3"
  ! ( grep -q '[$`]' "$3" ) || v_refuse "a step statement running $1 holds a \$ or a backtick, so it cannot be evaluated outside the hook; read:" "$3"
}
v_read "$V_HYG" 1 "$W/v/hygiene.stmt"
v_read "$V_INP" 1 "$W/v/inprocess.stmt"
v_read "$V_REC" 2 "$W/v/rec.stmt"
v_read "$V_RUL" 1 "$W/v/rules.stmt"
v_read "$V_VID" 1 "$W/v/identity.stmt"
v_read inputs_decl_ratchet 1 "$W/v/ratchet.stmt" "$V_RAT"
v_read "$V_ENV" 1 "$W/v/gitenv.stmt"
v_read "$V_PLA" 1 "$W/v/planshape.stmt"
grep -E -- ' --archive( |$)' "$W/v/rec.stmt" > "$W/v/archive.stmt"
grep -vE -- ' --archive( |$)' "$W/v/rec.stmt" > "$W/v/receipts.stmt"
[ "$(grep -c . "$W/v/archive.stmt")" = 1 ] || v_refuse "of the two step statements running $V_REC not exactly one is the --archive form; read:" "$W/v/rec.stmt"
v_subjects() { # <inputs.decl>...: the declared subjects, one a line; the parse is FXC_REQ_AWK's (validate-fixture-invocations.sh)
  ( awk '{ sub(/\r$/, "") } $0 == "" || /^#/ { next }
    { r = 0; while ((c = substr($0, 1, 1)) == "!" || c == "+") { if (c == "!") r = 1; $0 = substr($0, 2) }
      b = $0; sub(/.*\//, "", b); if (r && b != "" && (b ~ /[.]sh$/ || b !~ /[.]/) && !S[$0]++) print }' "$@" )
}
v_cited() { # <file>: each segment between backticks that holds a `/` and no whitespace, once each, one a line. The WHOLE file
  # is split, never a line at a time: a code span there wraps lines, and pairing backticks per line misreads what follows it.
  ( awk 'BEGIN { RS = "`" } /\// && !/[[:space:]]/ && !S[$0]++' "$1" )
}
v_w2() { # <validator>: arm W2's package directory, then its inputs.decl, one a line
  ( awk '/^w2_pkg=[A-Za-z0-9_.\/-]+; w2_decl=[A-Za-z0-9_.\/-]+$/ { split($0, a, /[=;]/); print a[2]; print a[4] }' "$1" )
}
v_decl() { # <a step's inputs.decl>: its paths, one a line, one leading `!` or `+` dropped; non-zero when it names none or a line holds `*`
  ( awk '{ sub(/\r$/, "") } !/[^ \t]/ || /^#/ { next } { sub(/^[!+]/, ""); if ($0 == "" || /[*]/) b = 1; n++; print }
    END { exit (n && !b) ? 0 : 1 }' "$1" )
}
v_fires() { # <hygiene|inprocess|receipts|rules|identity|ratchet|gitenv|planshape> <path> <names, one a line: hygiene's allowlists,
  # inprocess's declared subjects, the contract's cited paths and the deleted paths for rules, v_w2's two lines for identity,
  # v_decl's lines for planshape; receipts, ratchet and gitenv read none>
  local v_d
  case "$1" in
    hygiene) case "$2" in
        core/fixtures/*.sh|core/fixtures/*/tools.decl|core/fixtures/*/.dist-only|.githooks/*|scripts/receipt*.sh) return 0 ;;
        scripts/validate-fixture-hygiene.sh|scripts/validate-fixture-invocations.sh) return 0 ;;
      esac
      case "
$3
" in *"
$2
"*) return 0 ;; esac ;;
    inprocess) case "$2" in
        core/fixtures/*.sh|core/fixtures/*/inputs.decl|core/fixtures/*/invocations.decl|core/fixtures/*/cells.decl) return 0 ;;
        core/fixtures/*/.dist-only|core/fixtures/*/.undeclarable|.githooks/pre-push|scripts/install.sh) return 0 ;;
        scripts/validate-fixture-inprocess.sh|scripts/validate-fixture-invocations.sh|scripts/validate-fixture-hygiene.sh) return 0 ;;
        scripts/fixture-inprocess-allowlist.txt|scripts/fixture-copystart-allowlist.txt) return 0 ;;
      esac
      case "
$3
" in *"
$2
"*) return 0 ;; esac ;;
    receipts) case "$2" in
        docs/backlog.md|docs/backlog.archive.md|CHANGELOG.md|VERSION|.githooks/pre-push) return 0 ;;
        docs/analysis/*|core/skills/ai-dlc/steps/*) return 0 ;;
        scripts/validate-backlog-receipts.sh|scripts/cite-grammar.sh|scripts/backlog-receipt-lib.sh) return 0 ;;
        scripts/backlog-reverify.sh|scripts/backlog-rotate.sh|scripts/validate-backlog-size.sh) return 0 ;;
        core/skills/ai-dlc-update/reconcile/lib.sh|core/skills/ai-dlc-update/reconcile/ledger-reverify.sh) return 0 ;;
      esac ;;
    rules) case "$2" in
        .claude/*|CLAUDE.md|docs/invariant-index.md|.githooks/pre-push|scripts/validate-claude-rules.sh) return 0 ;;
        core/fixtures/lib/*.sh|core/fixtures/*/*.decl|core/fixtures/*/.dist-only|core/fixtures/*/.undeclarable) return 0 ;;
      esac
      case "
$3
" in *"
$2
"*) return 0 ;; esac ;;
    identity) case "$2" in
        "${3%%$V_NL*}"/*|"${3#*$V_NL}") return 0 ;; # W2, first: its inputs.decl is under core/fixtures/
        core/fixtures/*) ;; # W1's pathspec excludes it, and core/*.sh below would match it
        .githooks/*|core/git-hooks/*|core/*.sh|scripts/*.sh) return 0 ;;
      esac ;;
    ratchet) case "$2" in
        core/fixtures/*/inputs.decl|docs/inputs-decl-whole-rows.tsv) return 0 ;;
        .githooks/pre-push|core/git-hooks/pre-push|scripts/invalidation-guard.sh) return 0 ;;
      esac ;;
    gitenv) case "$2" in
        core/fixtures/*.sh|.githooks/pre-push|scripts/validate-fixture-git-env.sh) return 0 ;;
      esac ;;
    planshape) while IFS= read -r v_d; do
        case "$v_d" in */) case "$2" in "$v_d"?*) return 0 ;; esac ;; "$2") return 0 ;; esac
      done <<<"$3" ;;
  esac
  return 1
}
v_hits() { local p; while IFS= read -r p; do v_fires "$1" "$p" "$2" && printf '%s\n' "$p"; done; return 0; } # <kind> <names>, paths on stdin
# The self-probe: v_subjects, v_cited, v_w2 and v_decl each read their seed exactly, then every path of <kind>.yes fires and none of <kind>.no does.
printf '%s\n' '# !p/comment.sh' '!p/x.sh' '!.p/noext' '+p/plus.sh' '!p/dir/' '!p/x.md' '' > "$W/v/seed.decl"
printf '!+p/cr.sh\r\n' >> "$W/v/seed.decl"
v_subjects "$W/v/seed.decl" > "$W/v/seed.got" || v_refuse "the declared-subject derivation failed on its seeded inputs.decl"
printf '%s\n' p/x.sh .p/noext p/cr.sh | cmp -s - "$W/v/seed.got" \
  || v_refuse "the declared-subject derivation misread its seeded inputs.decl, so it cannot be trusted on the tree; it read:" "$W/v/seed.got"
printf '%s\n' 'A `p/a.sh` and `p/run --x' 'q/tail` then `p/b.decl`, `p/a.sh`, `noslash` and `<f>/c`.' 'Last `p/d`' > "$W/v/cited.seed"
v_cited "$W/v/cited.seed" > "$W/v/cited.got" || v_refuse "the cited-path derivation failed on its seeded contract"
printf '%s\n' p/a.sh p/b.decl '<f>/c' p/d | cmp -s - "$W/v/cited.got" \
  || v_refuse "the cited-path derivation misread its seeded contract, so it cannot be trusted on the tree; it read:" "$W/v/cited.got"
printf '%s\n' '# w2_pkg=p/no; w2_decl=p/no.decl' 'w2_pkg=p/pkg; w2_decl=core/fixtures/pd/inputs.decl' '  w2_pkg=p/no' > "$W/v/w2.seed"
v_w2 "$W/v/w2.seed" > "$W/v/w2.got" || v_refuse "the arm W2 name derivation failed on its seeded line"
printf '%s\n' p/pkg core/fixtures/pd/inputs.decl | cmp -s - "$W/v/w2.got" \
  || v_refuse "the arm W2 name derivation misread its seeded line, so it cannot be trusted on $V_VID; it read:" "$W/v/w2.got"
printf '%s\n' '# c/no' '' core/ '!p/need.txt' '+q/plus.txt' '!d/' .h/x > "$W/v/decl.seed"; printf 'r/cr\r\n' >> "$W/v/decl.seed"
v_decl "$W/v/decl.seed" > "$W/v/decl.got" || v_refuse "the step declaration parse failed on its seed"
printf '%s\n' core/ p/need.txt q/plus.txt d/ .h/x r/cr | cmp -s - "$W/v/decl.got" \
  || v_refuse "the step declaration parse misread its seed, so it cannot be trusted on the tree; it read:" "$W/v/decl.got"
printf 'core/\np/*.sh\n' > "$W/v/decl.star"; printf '# only\n\n' > "$W/v/decl.none"
! v_decl "$W/v/decl.star" > /dev/null && ! v_decl "$W/v/decl.none" > /dev/null || v_refuse "the step declaration parse accepted a seed holding a \`*\` line, or one naming no path"
printf '%s\n' core/fixtures/a/run.sh core/fixtures/a/b/c.sh core/fixtures/a/tools.decl core/fixtures/f/.dist-only .githooks/pre-push .githooks/commit-msg \
  scripts/receipt-x.sh scripts/validate-fixture-hygiene.sh scripts/validate-fixture-invocations.sh p/allow.txt > "$W/v/hygiene.yes"
printf '%s\n' core/fixturesx/a.sh core/fixtures/a/README.md core/fixtures/a/inputs.decl core/fixtures/a/tools.declx core/fixtures/f/.dist-onlyx core/git-hooks/pre-push \
  scripts/areceipt.sh scripts/validate-fixture-hygiene.sh.bak xp/allow.txt docs/backlog.md core/hooks/a.sh > "$W/v/hygiene.no"
printf '%s\n' core/fixtures/a/run.sh core/fixtures/a/b/c.sh core/fixtures/a/inputs.decl core/fixtures/a/invocations.decl core/fixtures/a/cells.decl \
  core/fixtures/f/.dist-only core/fixtures/f/.undeclarable .githooks/pre-push scripts/install.sh scripts/validate-fixture-inprocess.sh \
  scripts/validate-fixture-invocations.sh scripts/validate-fixture-hygiene.sh scripts/fixture-inprocess-allowlist.txt \
  scripts/fixture-copystart-allowlist.txt p/x.sh .p/noext p/cr.sh > "$W/v/inprocess.yes"
printf '%s\n' core/fixturesx/a.sh core/fixtures/a/README.md core/fixtures/a/tools.decl core/fixtures/a/cells.declx core/fixtures/f/.dist-onlyx \
  .githooks/pre-pushx .githooks/commit-msg scripts/uninstall.sh scripts/fixture-inprocess-allowlist.txt.bak xp/x.sh p/x.shx p/plus.sh p/x.md \
  docs/backlog.md core/hooks/a.sh > "$W/v/inprocess.no"
printf '%s\n' docs/backlog.md docs/backlog.archive.md CHANGELOG.md VERSION .githooks/pre-push docs/analysis/a.md core/skills/ai-dlc/steps/a.md \
  scripts/validate-backlog-receipts.sh scripts/cite-grammar.sh scripts/backlog-receipt-lib.sh scripts/backlog-reverify.sh scripts/backlog-rotate.sh \
  scripts/validate-backlog-size.sh core/skills/ai-dlc-update/reconcile/lib.sh core/skills/ai-dlc-update/reconcile/ledger-reverify.sh > "$W/v/receipts.yes"
printf '%s\n' docs/backlog.md.bak docs/analysisx/a.md core/skills/ai-dlc/stepsx/a.md core/VERSION core/CHANGELOG.md .githooks/pre-pushx \
  scripts/cite-grammar.shx core/skills/ai-dlc-update/reconcile/apply.sh core/fixtures/a/run.sh core/hooks/a.sh > "$W/v/receipts.no"
printf '%s\n' .claude/rules/a.md .claude/agents/a.md .claude/a CLAUDE.md docs/invariant-index.md .githooks/pre-push scripts/validate-claude-rules.sh \
  core/fixtures/lib/a.sh core/fixtures/a/inputs.decl core/fixtures/a/x.decl core/fixtures/f/.dist-only core/fixtures/f/.undeclarable p/allow.txt > "$W/v/rules.yes"
printf '%s\n' .claudex/a.md core/CLAUDE.md CLAUDE.md.bak docs/invariant-index.md.bak docs/backlog.md .githooks/pre-pushx .githooks/commit-msg \
  scripts/validate-claude-rules.sh.bak scripts/a.sh core/fixtures/a/run.sh core/fixtures/libx/a.sh core/fixtures/a/inputs.declx \
  core/fixtures/f/.dist-onlyx core/fixtures/f/.undeclarablex xp/allow.txt > "$W/v/rules.no"
printf '%s\n' .githooks/pre-push .githooks/commit-msg core/git-hooks/pre-push core/scripts/a.sh core/skills/a/b/c.sh core/fixturesx/a.sh \
  scripts/validate-verdict-identity.sh scripts/a/b.sh p/pkg/a.py p/pkg/tests/data.txt core/fixtures/pd/inputs.decl > "$W/v/identity.yes"
printf '%s\n' core/fixtures/a/run.sh core/fixtures/lib/a.sh p/allow.txt .githooksx/a core/scripts/a.awk core/scripts/a.shx scripts/a.txt \
  xscripts/a.sh CLAUDE.md docs/backlog.md p/pkgx/a.py xp/pkg/a.py p/pkg core/fixtures/pd/inputs.declx core/fixtures/pd/run.sh \
  core/fixtures/pdx/inputs.decl core/fixtures/a/inputs.decl > "$W/v/identity.no"
printf '%s\n' core/fixtures/a/inputs.decl docs/inputs-decl-whole-rows.tsv .githooks/pre-push core/git-hooks/pre-push \
  scripts/invalidation-guard.sh > "$W/v/ratchet.yes"
printf '%s\n' core/fixturesx/a/inputs.decl core/fixtures/a/inputs.declx core/fixtures/a/xinputs.decl core/fixtures/a/spans.decl \
  core/fixtures/a/run.sh docs/inputs-decl-whole-rows.tsv.bak docs/backlog.md .githooks/pre-pushx .githooks/commit-msg \
  core/git-hooks/commit-msg scripts/invalidation-guard.sh.bak xscripts/invalidation-guard.sh p/allow.txt > "$W/v/ratchet.no"
printf '%s\n' core/fixtures/a/run.sh core/fixtures/a/b/c.sh core/fixtures/lib/preamble.sh .githooks/pre-push \
  scripts/validate-fixture-git-env.sh > "$W/v/gitenv.yes"
printf '%s\n' core/fixturesx/a.sh core/fixtures/a/run.shx core/fixtures/a/inputs.decl core/git-hooks/pre-push .githooks/pre-pushx \
  .githooks/commit-msg scripts/validate-fixture-git-env.sh.bak scripts/a.sh core/hooks/a.sh p/allow.txt > "$W/v/gitenv.no"
printf '%s\n' core/a core/a/b.sh p/need.txt q/plus.txt d/a .h/x r/cr > "$W/v/planshape.yes"
printf '%s\n' corex/a core xcore/a x/core/a p/need.tx p/need.txtx p/need.txt/a xp/need.txt q/plus d .h c/no README.md > "$W/v/planshape.no"
for v_k in hygiene inprocess receipts rules identity ratchet gitenv planshape; do
  v_n=p/allow.txt; [ "$v_k" != inprocess ] || v_n="$(cat "$W/v/seed.got")"; [ "$v_k" != identity ] || v_n="$(cat "$W/v/w2.got")"
  [ "$v_k" != planshape ] || v_n="$(cat "$W/v/decl.got")"
  cat "$W/v/$v_k.yes" "$W/v/$v_k.no" | v_hits "$v_k" "$v_n" > "$W/v/$v_k.got"
  ( cmp -s "$W/v/$v_k.got" "$W/v/$v_k.yes" ) || v_refuse "the $v_k trigger matcher misread its seeded probe, so it cannot be trusted on the diff; it fired on:" "$W/v/$v_k.got"
done
V_ALLOW="$(sed -n 's/^[A-Z0-9]*_ALLOW_REL="\([^"$]*\)".*/\1/p' "$ROOT/$V_HYG")"
v_n="$(grep -c '^[A-Z0-9]*_ALLOW_REL=' "$ROOT/$V_HYG")" || v_n=0
[ -n "$V_ALLOW" ] && [ "$(grep -c . <<<"$V_ALLOW")" = "$v_n" ] \
  || v_refuse "$V_HYG has $v_n allowlist name line(s) (*_ALLOW_REL=), and these names were read from them: ${V_ALLOW:-none}"
V_SUBJ="$(v_subjects "$ROOT"/core/fixtures/*/inputs.decl)" && [ -n "$V_SUBJ" ] \
  || v_refuse "no declared subject could be read from $ROOT/core/fixtures/*/inputs.decl"
V_W2="$(v_w2 "$ROOT/$V_VID")" && [ "$(grep -c . <<<"$V_W2")" = 2 ] \
  || v_refuse "$V_VID holds no single \`w2_pkg=<dir>; w2_decl=<file>\` line; read: ${V_W2:-nothing}"
V_PLD="$(sed -n 's/^PS_DECL_ROOT="\([^"$]*\)"$/\1/p' "$TREE_HOOK")"
[ "$(grep -c . <<<"$V_PLD")" = 1 ] || v_refuse "$TREE_HOOK holds no single PS_DECL_ROOT=\"<dir>\" line; read: ${V_PLD:-nothing}"
v_n="$( . "$W/fn/ps_slug" && ps_slug "$(sed -n 's/^step "\([^"]*\)".*/\1/p' "$W/v/planshape.stmt")" )" && [ -n "$v_n" ] \
  || v_refuse "ps_slug of $TREE_HOOK gave the plan shape step no name"
V_PLD="$V_PLD$v_n/inputs.decl"
[ -s "$ROOT/$V_PLD" ] || v_refuse "the plan shape step's declaration $V_PLD is missing or empty"
V_PLN="$(v_decl "$ROOT/$V_PLD")" || v_refuse "the plan shape step's declaration $V_PLD names no path, or holds a line with \`*\`; read: ${V_PLN:-nothing}"
( git -c core.quotePath=false diff --name-only --no-renames "$E_MB" -- ) > "$W/v/changed" 2> "$W/v/err" \
  || v_refuse "git diff against $E_MB failed:" "$W/v/err"
V_CITE=""
if [ -e "$ROOT/$V_CON" ]; then
  V_CITE="$(v_cited "$ROOT/$V_CON")" && [ -n "$V_CITE" ] || v_refuse "no cited path could be read from $V_CON"
fi
( git -c core.quotePath=false diff --name-only --no-renames --diff-filter=D "$E_MB" -- ) > "$W/v/deleted" 2> "$W/v/err" \
  || v_refuse "git diff for deleted paths against $E_MB failed:" "$W/v/err"
for v_k in hygiene receipts; do v_hits "$v_k" "$V_ALLOW" < "$W/v/changed" > "$W/v/$v_k.hits"; done
v_hits inprocess "$V_SUBJ" < "$W/v/changed" > "$W/v/inprocess.hits"
v_hits rules "$V_CITE
$(cat "$W/v/deleted")" < "$W/v/changed" > "$W/v/rules.hits"
v_hits identity "$V_W2" < "$W/v/changed" > "$W/v/identity.hits"
for v_k in ratchet gitenv; do v_hits "$v_k" "" < "$W/v/changed" > "$W/v/$v_k.hits"; done
v_hits planshape "$V_PLN" < "$W/v/changed" > "$W/v/planshape.hits"
V_CLONE=""
v_clone() { # a stacked release's tree for every step here: HEAD, with origin/main read as the stacked base; made at most once
  local d="" h
  [ -z "$V_CLONE" ] || return 0
  V_CLONE="$W/v/clone"
  # The clone fills origin/main from $ROOT's local main, which may be stale, so the ref is set after it and read back.
  { h="$(git rev-parse --verify 'HEAD^{commit}')" && git clone -q --shared --no-checkout "$ROOT" "$V_CLONE" \
    && ( git -C "$V_CLONE" checkout -q --detach "$h" ) && git -C "$V_CLONE" update-ref refs/remotes/origin/main "$RV_BASE" \
    && [ "$(git -C "$V_CLONE" rev-parse --verify 'refs/remotes/origin/main^{commit}')" = "$RV_BASE" ]
  } < /dev/null > "$W/v/clone.err" 2>&1 \
    || v_refuse "the clone of HEAD that judges a stacked release could not be made with origin/main at $RV_BASE:" "$W/v/clone.err"
  [ -n "$PG_START" ] && [ "$PG_START" = "${PG_START%%
*}" ] || d="; the work tree is not clean, and its uncommitted changes were not judged"
  printf '   stacked: every step of this section that runs is judged at HEAD, on a clone with origin/main read as %s%s\n' "$RV_BASE" "$d"
}
# `( : )` in step() is the pid refresh of BL-1387, stated above seed_set: the statement's first command follows it.
v_step() { # <statement name> <trigger kind> <finding name> <what it is>
  local n rc stmt dir="$ROOT"
  n="$(grep -c . "$W/v/$2.hits")" || n=0
  if [ "$n" -eq 0 ]; then
    printf '   SKIPPED %s: the diff from %s touches none of its trigger paths\n' "$4" "$(git rev-parse --short "$E_MB")"; return 0
  fi
  printf '   %s, triggered by: %s' "$4" "$(head -5 "$W/v/$2.hits" | paste -sd ' ' -)"
  [ "$n" -le 5 ] || printf ' and %s more' "$((n - 5))"
  printf '\n'
  if [ -n "$RV_BASE" ]; then v_clone; dir="$V_CLONE"; fi
  stmt="$(cat "$W/v/$1.stmt")"
  arm_start
  ( trap '' PIPE; if [ "$PSC_LC" = unset ]; then unset LC_ALL; else LC_ALL="$PSC_LC"; fi
    cd "$dir" || exit 2; [ "$1" != ratchet ] || . "$W/fn/inputs_decl_ratchet" || exit 2
    step() { shift; ( : ); "$@"; }; eval "$stmt" ) < /dev/null > "$W/v/$1.out" 2>&1
  rc=$?
  arm_took
  if [ "$rc" -eq 0 ] && [ "$1" = ratchet ] && ( grep -qE '^   SKIP  |^invalidation-guard ratchet: SKIP ' "$W/v/$1.out" ); then
    v_refuse "$4 judged nothing; it printed:" "$W/v/$1.out"
  fi
  if [ "$rc" -eq 0 ]; then printf '   ok: %s\n' "$4"; return 0; fi
  printf '   FAIL (exit %s): %s\n' "$rc" "$4"
  red_print '^H8 SCRUBBED ' 1000000 "$W/v/$1.out"
  note_fail "$3"
}
v_step hygiene hygiene v:fixture-hygiene "$V_HYG"
v_step inprocess inprocess v:fixture-inprocess "$V_INP"
v_step receipts receipts v:backlog-receipts "$V_REC"
v_step archive receipts v:backlog-archive "$V_REC --archive"
v_step rules rules v:claude-rules "$V_RUL"
v_step identity identity v:verdict-identity "$V_VID"
v_step ratchet ratchet v:inputs-decl-ratchet "$V_RAT --ratchet"
v_step gitenv gitenv v:fixture-git-env "$V_ENV"
v_step planshape planshape v:plan-shape "$V_PLA"

# --- (d) the validator fork budget, single-sourced -----------------------------------------------------
# The fixture IS the reader of FORK_BUDGET (arms A0-A5 and its mutants); this runs it the way the gate does,
# through core/scripts/hermetic-run.sh with the invocation counter ARMED, so neither the budget, the arithmetic
# nor the invocations.decl rows are restated here. Run plainly, the fixture's J3 rows were never judged: the
# self-check printed ok on a tree whose gate went red on that fixture's `*` row (BL-1026). Armed means the three
# FXCOUNT_* variables the hook's fxcount_arm sets. hermetic-run.sh runs UNCOUNTED if any of the three is unset
# and says nothing, so `ok` needs the judge's own pass line for the fixture as well as exit 0; exit 0 without it
# is a refusal. Runner and judge come from $ROOT, so under AI_DLC_PREGATE_ROOT this judges that tree's fixture by
# that tree's judge. About 40s solo.
# ON A CLEAN TREE THE PASS IS THE PUSH'S OWN (BL-1064): the run goes through this script's own tree's
# scripts/seed-verdict-store.sh from $ROOT, which arms with the hook's fxcount_arm (extracted from $ROOT's hook,
# never restated) and so records the pass in the counted store the push reads; the push then skips the fixture.
# ON A DIRTY TREE THE SAME SEED RUNS WITH --dirty-ok (BL-1066): hermetic-run.sh copies the sandbox from the work tree
# and keys the entry on that same work tree, so the pass lands in the counted store under the content that ran, and
# only a push of a tree holding the same bytes reuses it.
printf '== d. validator fork budget (core/fixtures/validator-fork-budget, counted, about 40s)\n'
FB="$ROOT/core/fixtures/validator-fork-budget/run.sh"
HR="$ROOT/core/scripts/hermetic-run.sh"
FXJ="$ROOT/scripts/validate-fixture-invocations.sh"
SEED="$SELF_ROOT/scripts/seed-verdict-store.sh"
for f in "$FB" "$HR" "$FXJ" "$SEED"; do
  [ -s "$f" ] || { printf 'pregate-self-check: missing sibling %s\n' "$f" >&2; exit 2; }
done
if [ -n "$PG_START" ] && [ "$PG_START" = "${PG_START%%
*}" ]; then
  d_dok=""; d_tree="clean tree: a pass is the push's own"
else
  d_dok="--dirty-ok"; d_tree="dirty tree: a pass is keyed on the work tree's bytes"
fi
mkdir -p "$W/fx/keep" || exit 2
arm_start
bash "$SEED" --keep "$W/fx/keep" ${d_dok:+"$d_dok"} validator-fork-budget > "$W/d.seed" 2>&1
arm_took
d_rc="$(sed -n 's/^validator-fork-budget rc=\([0-9][0-9]*\)$/\1/p' "$W/d.seed")"
[ -n "$d_rc" ] || d_rc=2
if [ -f "$W/fx/keep/validator-fork-budget.out" ]; then cp "$W/fx/keep/validator-fork-budget.out" "$W/d.out" || exit 2
else cp "$W/d.seed" "$W/d.out" || exit 2; fi
printf '   %s (%s)\n' "$(sed -n 's/^counted store: /counted store /p' "$W/d.seed")" "$d_tree"
d_judged="$(grep -c '^validator-fork-budget: invocation budget ok: ' "$W/d.out")" || d_judged=0
if [ "$d_rc" -eq 0 ] && [ "$d_judged" -eq 1 ]; then
  printf '   ok: %s\n' "$(grep '^validator-fork-budget: invocation budget ok: ' "$W/d.out")"
  if ( grep -q '^hermetic-run: validator-fork-budget: verdict recorded in ' "$W/d.out" ); then printf 'validator-fork-budget\n' >> "$W/g/passed"; fi
elif [ "$d_rc" -eq 0 ]; then
  printf '   cannot run: the counted run exited 0 but the judge printed no pass line for validator-fork-budget, so its invocations.decl rows were not judged:\n' >&2
  tail -5 "$W/d.out" | sed 's/^/     /' >&2
  exit 2
elif [ "$d_rc" -eq 2 ]; then
  printf '   cannot run: the fixture refused (exit 2):\n' >&2
  head -5 "$W/d.out" | sed 's/^/     /' >&2
  exit 2
else
  d_kept="$(psc_red_keep validator-fork-budget "$W/d.seed" "$W/fx/keep/validator-fork-budget.out")" || d_kept=""
  d_km="whole output could not be kept"; [ -z "$d_kept" ] || d_km="whole output kept in $d_kept"
  printf '   FAIL (exit %s; %s):\n' "$d_rc" "$d_km"
  red_print '^HERMETIC-CONSUMED|^ *ok ' 12 "$W/d.out"
  note_fail "d:fork-budget"
fi

# THE BOX-WIDE SLOT POOL (BL-1373): on, the seeder's units draw their own slots and, with AI_DLC_FIXTURE_JOBS unset, its
# width is the seeder's own choice (no --jobs is passed); section f's plain loop takes one slot per fixture. Off, nothing here
# changes.
sp_on=0; sp_lib=""; sp_b="${AI_DLC_VERDICT_STORE:-}"
[ -n "$sp_b" ] || [ -z "${HOME:-}" ] || sp_b="$HOME/.cache/ai-dlc/verdicts"
case "$sp_b" in */counted-*) sp_b="${sp_b%/counted-*}" ;; esac
if [ "${PREPUSH_POOL_DEPTH:-0}" = 0 ] && [ -n "$sp_b" ] && { [ -z "${AI_DLC_VERDICT_STORE:-}" ] || [ -r "$sp_b/slot-pool/policy" ]; }; then
  for c in scripts/ai-dlc/slot-pool.sh core/scripts/slot-pool.sh; do [ -f "$ROOT/$c" ] && { sp_lib="$ROOT/$c"; break; }; done
  if [ -z "$sp_lib" ]; then [ ! -r "$sp_b/slot-pool/policy" ] || echo "slot pool: off for this run: no slot-pool.sh at scripts/ai-dlc/ or core/scripts/" >&2
  elif . "$sp_lib" && slot_init pregate; then sp_on=1; fi
fi
# psc_jobs <NAME>: the seeder's --jobs value into <NAME>, empty when the pool decides; J_W is what the count lines say of it.
psc_jobs() { J_W="as wide as the slot pool lets it"; if [ "$sp_on" = 1 ]; then printf -v "$1" '%s' "${AI_DLC_FIXTURE_JOBS:-}"; else printf -v "$1" '%s' "${AI_DLC_FIXTURE_JOBS:-12}"; fi; [ -z "${!1}" ] || J_W="${!1}-way"; }

# THE PREDICTION, run at most once and read by sections e and f: $ROOT's scripts/predict-push-set.sh, the hook's own
# composer, into $W/e/pred. P_OK=1 when it printed its `RUN <n>` line; $W/e/predrun then holds the units it would run.
E_PRED="$ROOT/scripts/predict-push-set.sh"
P_DONE=0; P_OK=0
pred_once() {
  [ "$P_DONE" = 1 ] && return 0
  P_DONE=1
  mkdir -p "$W/e" || exit 2
  if [ -f "$E_PRED" ] && ( bash "$E_PRED" "$ROOT" "$W/e/pred" ) > "$W/e/pred.out" 2> "$W/e/pred.err" < /dev/null \
     && ( grep -q '^RUN [0-9][0-9]*$' "$W/e/pred.out" ); then
    sed -n 's/^run //p' "$W/e/pred.out" | sort -u > "$W/e/predrun"; P_OK=1
  fi
}
# THE SEED of one section's units, $1/torun, through this tree's seed-verdict-store.sh into the counted store a push
# reads: one rc line per unit (a unit with none is a refusal), and any red is a finding under $4. The one exception
# is the seeder's own non-failure line for an @consumer unit the selection no longer holds,
# `<fx>@consumer not-selected (record current; nothing ran)`: it is printed as not-selected and counted neither as
# red nor as a run or recorded pass. A unit with rc 0 whose own kept output says its verdict was recorded is added to
# $W/g/passed, which section g reads.
# A STATUS READ FROM AN EXTERNAL COMMAND THAT DECIDES A VERDICT IS TAKEN FROM A SUBSHELL HOLDING THAT ONE COMMAND: `( cmd )`,
# or `$(exec cmd ...)` where a command substitution carries a redirect or an assignment. A status that a later check repeats may stay plain.
# bash 3.2 reports 0 for a plain command whose pid equals that of the shell's previous plain command (BL-1387).
# A subshell inherits that held pid, so `( function )` and `( cd x && cmd )` are exposed at their first plain command. A
# function of this script takes the form above at the command itself; where the command belongs to a hook function or a
# hook statement (v_step, section g), `( : )` goes directly before it, inside the subshell: it replaces the held pid,
# starts no program, and protects the first plain command after it only.
# THE UNDECLARED DROP: core/scripts/hermetic-run.sh refuses (exit 2) a fixture whose directory has no inputs.decl, so
# such a unit cannot be counted-seeded; the push runs it plain. It leaves $1/torun, printed as undeclared, and
# u_drop counts it. An `<fx>@consumer` unit is run by the consumer census, not hermetic-run.sh, and stays. Builtins only.
drop_undeclared() { # <section dir>
  local d="$1" u; u_drop=0
  { while IFS= read -r u; do
      case "$u" in *@consumer) ;; *)
        [ -f "core/fixtures/$u/inputs.decl" ] || { printf '     %s undeclared: runs plain in the push\n' "$u" >&3; u_drop=$((u_drop + 1)); continue; } ;;
      esac
      printf '%s\n' "$u"
    done < "$d/torun"; } 3>&1 > "$d/torun.kept"
  while IFS= read -r u; do printf '%s\n' "$u"; done < "$d/torun.kept" > "$d/torun"
}
seed_set() { # <section dir> <jobs> <unit count> <finding name> [<why nothing ran, when nothing does>] [<ok line, when nothing ran because every unit is a reused pass>]
  local d="$1" j="$2" k="$3" s_rc s_red="" s_rec=0 s_ns=0 n r
  arm_start
  if [ "$k" -gt 0 ]; then
    bash "$SEED" --keep "$d/keep" ${j:+--jobs "$j"} ${d_dok:+"$d_dok"} $(cat "$d/torun") > "$d/seed" 2>&1
    s_rc=$?
  else
    : > "$d/seed"; s_rc=0
  fi
  arm_took
  while IFS= read -r n; do
    r="$(sed -n "s/^${n} rc=\([0-9][0-9]*\)\$/\1/p" "$d/seed")"
    if [ -z "$r" ]; then
      case "$n" in
        *@consumer)
          if ( grep -qxF "$n not-selected (record current; nothing ran)" "$d/seed" ); then
            printf '     %s not-selected (record current)\n' "$n"; s_ns=$((s_ns + 1)); continue
          fi ;;
      esac
    fi
    if [ -z "$r" ]; then
      printf '   cannot run: seed-verdict-store.sh (exit %s) gave %s no rc; its own lines, then the last 5 of its output:\n' "$s_rc" "$n" >&2
      { grep '^seed-verdict-store:' "$d/seed"; tail -5 "$d/seed"; } | sed 's/^/     /' >&2
      s_kept="$(psc_cannot_keep "${4%%:*}" "$d")" || s_kept=""
      if [ -n "$s_kept" ]; then printf '     whole output kept in %s\n' "$s_kept" >&2; else printf '     whole output could not be kept\n' >&2; fi
      exit 2
    fi
    if [ "$r" = 0 ]; then printf '     %s rc=%s\n' "$n" "$r"
    else
      s_kept="$(psc_red_keep "$n" "$d/seed" "$d/keep/$n.out")" || s_kept=""
      s_km="whole output could not be kept"; [ -z "$s_kept" ] || s_km="whole output kept in $s_kept"
      printf '     %s rc=%s (%s)\n' "$n" "$r" "$s_km"
      s_red="$s_red $n"
    fi
    if ( grep -q "^hermetic-run: ${n}: verdict recorded in " "$d/keep/$n.out" 2>/dev/null ); then
      s_rec=$((s_rec + 1)); [ "$r" != 0 ] || printf '%s\n' "$n" >> "$W/g/passed"
    fi
  done < "$d/torun"
  if [ -n "$s_red" ]; then
    printf '   FAIL: red:%s\n' "$s_red"
    red_print '^[A-Za-z0-9._-]+ rc=[0-9]+$|^counted store: ' 20 "$d/seed"
    note_fail "$4"
  elif [ "$((k - s_ns))" -eq 0 ] && [ -n "${6:-}" ]; then
    # Nothing ran because the prediction holds every selected unit as a reused counted pass: those are passes.
    printf '   ok: %s\n' "$6"
  elif [ "$((k - s_ns))" -eq 0 ]; then
    # Nothing ran, so nothing passed: reported as section c reports an empty diff, never as ok and never as a finding.
    printf '   EXAMINED NOTHING -- %s' "${5:-no unit was left to run}"
    [ "$s_ns" -eq 0 ] || printf '; %s not-selected (record current)' "$s_ns"
    printf ' (this is not a pass)\n'
  else
    printf '   ok: %s fixture(s) run green; %s pass(es) recorded in the counted store (%s)' "$((k - s_ns))" "$s_rec" "$(sed -n 's/^counted store: //p' "$d/seed")"
    [ "$s_ns" -eq 0 ] || printf '; %s not-selected (record current)' "$s_ns"
    printf '\n'
  fi
}

# --- (e) the hook-driving fixtures, when the diff touches a hook or a script a hook names (BL-1069) -------------
# A change to either pre-push hook, or to a script either hook names, can break a fixture world that drives the
# hook, and the gate finds that only in the bundle. So when the diff from the merge-base with <base> to the work
# tree touches one of them, every hook-driving fixture runs here, through this tree's seed-verdict-store.sh at
# the width the slots give (12 only with the pool off), and any red is a finding. Every pass lands in the counted store.
#   TRIGGER: .githooks/pre-push, core/git-hooks/pre-push, and every tracked path under scripts/ or core/scripts/
#     that either hook of $ROOT names (core/scripts/<x> also when named as the consumer's scripts/ai-dlc/<x>). A
#     name is a whole path: a letter, digit, `_`, `.` or `-` on either side, or a `/` after it, makes it part of a
#     longer name; a `/` before it is a directory prefix (`$ROOT/`). Its self-probe runs first.
#   SET: the fixtures whose shell files name a pre-push hook, plus backlog-real-ledger and hermetic-runner, kept
#     only where core/fixtures/<name>/run.sh exists; then, until a round adds none, every fixture whose shell files
#     name `<member>/run.sh` (a wrapper drives the hook through another fixture's run.sh).
printf '== e. hook-driving fixtures (when the diff touches a pre-push hook or a script one names)\n'
E_AWK='FNR == NR { C[++n] = $0; next }
{ T = T $0 "\n" }
function named(t, p,   s, k, b, a) {
  s = t
  while ((k = index(s, p)) > 0) {
    b = (k > 1) ? substr(s, k - 1, 1) : ""; a = substr(s, k + length(p), 1)
    if (b !~ /[A-Za-z0-9_.-]/ && a !~ /[A-Za-z0-9_.-]/) return 1
    s = substr(s, k + 1)
  }
  return 0
}
END { for (i = 1; i <= n; i++) { p = C[i]; q = p; if (sub(/^core\/scripts\//, "scripts/ai-dlc/", q) == 0) q = ""
        if (named(T, p) || (q != "" && named(T, q))) print p } }'
mkdir -p "$W/e/keep" || exit 2
printf '%s\n' core/scripts/x.sh core/scripts/y.sh core/scripts/z.sh core/scripts/w.sh > "$W/e/probe.cand"
printf '%s\n' 'bash core/scripts/x.sh' '"$ROOT/scripts/ai-dlc/y.sh" --check' 'cat core/scripts/z.shx' 'bash xcore/scripts/w.sh' > "$W/e/probe.hook"
e_probe="$(awk "$E_AWK" "$W/e/probe.cand" "$W/e/probe.hook" | tr '\n' ' ')"
if [ "$e_probe" != "core/scripts/x.sh core/scripts/y.sh " ]; then
  printf '   cannot run: the path matcher read "%s" on its seeded probe, expected "core/scripts/x.sh core/scripts/y.sh " -- it cannot be trusted on the hooks\n' "$e_probe" >&2
  exit 2
fi
( git diff --name-only "$E_MB" -- ) > "$W/e/changed" 2> "$W/e/err" \
  || { printf 'pregate-self-check: git diff against %s failed: %s\n' "$E_MB" "$(head -1 "$W/e/err")" >&2; exit 2; }
( git ls-files -- scripts core/scripts ) > "$W/e/cand" || exit 2
: > "$W/e/hooks"
for h in .githooks/pre-push core/git-hooks/pre-push; do [ -f "$ROOT/$h" ] && printf '%s\n' "$h" >> "$W/e/hooks"; done
if [ -s "$W/e/cand" ]; then
  ( awk "$E_AWK" "$W/e/cand" $(cat "$W/e/hooks") ) > "$W/e/named" || exit 2
else : > "$W/e/named"; fi
e_hits="$(cat "$W/e/hooks" "$W/e/named" | awk 'NR == FNR { T[$0] = 1; next } ($0 in T)' - "$W/e/changed" | tr '\n' ' ')"
if [ -z "$e_hits" ]; then
  printf '   SKIPPED: the diff from %s touches neither pre-push hook nor any of the %s script(s) they name\n' \
    "$(git rev-parse --short "$E_MB")" "$(awk 'END { print NR }' "$W/e/named")"
else
  printf '   triggered by: %s\n' "$e_hits"
  git ls-files -- 'core/fixtures/*/run.sh' > "$W/e/runs" || exit 2
  e_ctl="$(git grep -l -e '' -- 'core/fixtures/*/run.sh' | awk 'END { print NR }')"
  if [ ! -s "$W/e/runs" ] || [ "$e_ctl" -ne "$(awk 'END { print NR }' "$W/e/runs")" ]; then
    printf '   cannot run: git grep over core/fixtures/*/run.sh read %s file(s), git lists %s\n' "$e_ctl" "$(awk 'END { print NR }' "$W/e/runs")" >&2
    exit 2
  fi
  { git grep -l -E 'githooks/pre-push|git-hooks/pre-push' -- 'core/fixtures/*/run.sh' 'core/fixtures/*/*.sh' | awk -F/ '{ print $3 }'
    printf '%s\n' backlog-real-ledger hermetic-runner
  } | sort -u | while IFS= read -r n; do [ -f "core/fixtures/$n/run.sh" ] && printf '%s\n' "$n"; done > "$W/e/set"
  e_base="$(awk 'END { print NR }' "$W/e/set")"
  [ "$e_base" -ge 1 ] || { printf '   cannot run: no fixture names a pre-push hook\n' >&2; exit 2; }
  # The wrapper pattern's self-probe, both directions: it must flag the two spellings a wrapper uses and pass over a
  # longer name and a different file.
  printf '%s\n' 'IMPL="$HERE/../m-1/run.sh"' '. "$EDIR/../m-1/run.sh"' 'x core/fixtures/m-1/run.sh' 'IMPL="$HERE/../m-1x/run.sh"' 'cat ../m-1/seed.sh' > "$W/e/probe.wrap"
  e_wp="$(grep -nE "(\.\./|core/fixtures/)(m-1)/run\.sh" "$W/e/probe.wrap" | cut -d: -f1 | tr '\n' ' ')"
  [ "$e_wp" = "1 2 3 " ] || { printf '   cannot run: the wrapper pattern read lines "%s" of its seeded probe, expected "1 2 3 "\n' "$e_wp" >&2; exit 2; }
  e_rounds=0
  while :; do
    e_pat="$(sed 's/[.]/\\./g' "$W/e/set" | paste -sd '|' -)"
    git grep -l -E "(\.\./|core/fixtures/)(${e_pat})/run\.sh" -- 'core/fixtures/*/*.sh' | awk -F/ '{ print $3 }' \
      | sort -u | while IFS= read -r n; do [ -f "core/fixtures/$n/run.sh" ] && printf '%s\n' "$n"; done > "$W/e/wrap"
    sort -u "$W/e/set" "$W/e/wrap" > "$W/e/next"
    e_rounds=$((e_rounds + 1))
    ( cmp -s "$W/e/next" "$W/e/set" ) && break
    mv "$W/e/next" "$W/e/set" || exit 2
  done
  e_n="$(awk 'END { print NR }' "$W/e/set")"
  psc_jobs E_JOBS
  printf '   %s fixture(s): %s naming a hook or named by the ruling, %s wrapper(s) in %s round(s); %s\n' \
    "$e_n" "$e_base" "$((e_n - e_base))" "$e_rounds" "$J_W"
  # ONLY WHAT THE PUSH WOULD RUN: $ROOT's scripts/predict-push-set.sh decides with the hook's own composer which of
  # the set lack a counted pass on their current key rows; the rest reuse theirs, as the push does. With no
  # prediction the whole set runs, and the line says so.
  pred_once
  if [ "$P_OK" = 1 ]; then
    awk 'NR == FNR { R[$0] = 1; next } ($0 in R)' "$W/e/predrun" "$W/e/set" > "$W/e/torun"
    e_k="$(awk 'END { print NR }' "$W/e/torun")"
    printf '   predict-push-set.sh: %s of %s hold a counted pass on their current key rows (reused); %s to run\n' \
      "$((e_n - e_k))" "$e_n" "$e_k"
    # Keyed on FILENAME, never NR == FNR: with every unit reused, torun is empty.
    e_not="$(awk 'FILENAME == ARGV[1] { R[$0] = 1; next } !($0 in R)' "$W/e/torun" "$W/e/set" | paste -sd ' ' -)"
    printf '   not run: %s\n' "${e_not:-none, every unit of the set runs}"
  else
    ( cp "$W/e/set" "$W/e/torun" ) || exit 2
    e_k="$e_n"
    printf '   PREDICTION UNAVAILABLE (%s): running all %s\n' \
      "$( [ -f "$E_PRED" ] && { head -1 "$W/e/pred.err" 2>/dev/null; true; } || echo "no $E_PRED")" "$e_n"
  fi
  e_reused=""
  [ "$P_OK" = 1 ] && e_reused="all $e_n selected unit(s) hold a counted pass on their current key rows (reused); 0 to run"
  seed_set "$W/e" "$E_JOBS" "$e_k" e:hook-fixtures "" "$e_reused"
fi

# --- (f) every fixture the push would run that reaches a changed path (BL-1122, BL-1129) ----------------------
# A change to a script's child starts moves the `<n> *` J3 row of EVERY fixture that runs the script, whether its
# invocations.decl rows the child or not, and whether it names the script or sweeps its whole directory. So every fixture
# of predict-push-set's RUN set that reaches a path of the diff from the merge-base with <base> to the work tree (added,
# modified or deleted, anywhere in the tree) runs here, through this tree's seed-verdict-store.sh at
# the width the slots give, and any red is a finding. F_AWK reads the one `status<TAB>path` listing and alone decides which
# route a path feeds. The read-set map .ai-dlc-fixture-readsets.tsv contributes no route (none of its rows holds
# gate_run.py). Every pass lands in the counted store, so the push reuses it. The member set (a `<fx>@consumer` unit by its fixture's routes) is the RUN fixtures with any route:
#   DIR       a D row of the composer's own parse (predict-push-set's out/.dparse, readset_decl_parse) is a directory
#             holding a changed path. A core/fixtures/<fx>/inputs.decl or invocations.decl feeds it only when added or
#             deleted: the push keys neither file's content through a directory, only its presence;
#   DECLFILE  an F row of that parse is a changed path;
#   OWN       a changed path under core/fixtures/<base>/;
#   NAME      a shell file under core/fixtures/<fx>/ names the basename of a changed *.sh under core/scripts, scripts,
#             core/hooks, core/skills or core/session-driver (nested included), bounded as section e bounds a name (a `/`
#             before it is a directory prefix).
# A PATH NO KEY HOLDS (X_RE: the EXCLUDE names of scripts/suite-content-key.sh) feeds neither DIR nor DECLFILE, since a change
# there cannot be why the push runs a fixture, except to a fixture whose own parse holds a P row for it (`<path>`, a `+`
# line, or `<path>#<NAME>`, a spans.decl line), which keys it, or an X row naming it, a refusal the push runs the
# fixture on. Those rows can follow the F and D rows they rescue, so such a hit is held until the parse is read whole.
# THE UNITS NOT RUN ARE NAMED: the same matcher runs a second time over every fixture, and every `<fx>@consumer` of a fixture
# that ships, outside the RUN set and other than the unit section d runs; UNDECLARABLE alone is not a reach there. The RUN
# units that no changed path reaches are named too, less those section d or e ran: the push runs them and this run does not.
# Units section e already ran are not run again. Its self-probe runs first, both directions. With no prediction, or a
# non-empty RUN set and no parse, the section cannot know what the push measures: a refusal.
printf '== f. fixtures that reach a changed path (when the diff is not empty)\n'
F_AWK='FILENAME == ARGV[1] { st = substr($0, 1, 1); p = substr($0, index($0, "\t") + 1); K[++nk] = p
  if (p ~ ENVIRON["F_XRE"]) EX[p] = 1
  if (st == "A" || st == "D" || p !~ /^core\/fixtures\/[^\/]+\/(inputs|invocations)\.decl$/) L[++nl] = p
  if (p ~ /^(core\/(scripts|hooks|skills|session-driver)|scripts)\/.*\.sh$/) { B[++nc] = p; sub(/.*\//, "", B[nc]) }
  next }
FILENAME == ARGV[2] { u = $0; b = u; sub(/@consumer$/, "", b); if (!(u in U)) { U[u] = 1; O[++no] = u; OB[no] = b; R[b] = 1 }; next }
FILENAME == ARGV[3] { n = split($0, f, "\t"); if (n < 3 || !(f[1] in R)) next
  if (f[2] == "P" || f[2] == "X") { p = f[(f[2] == "P") ? 3 : 4]; PK[f[1], p] = 1; sub(/#[A-Z0-9_]+$/, "", p); PK[f[1], p] = 1; next }
  for (i = 1; i <= nl; i++) if (f[2] == "D" && index(L[i], f[3] "/") == 1) hit(f[1], "D", f[3], L[i])
  for (i = 1; i <= nk; i++) if (f[2] == "F" && K[i] == f[3]) hit(f[1], "F", f[3], K[i])
  next }
{ split(FILENAME, q, "/"); x = q[3]; if (q[1] != "core" || q[2] != "fixtures" || !(x in R)) next
  for (i = 1; i <= nc; i++) if (!((x, "N", B[i]) in G) && named($0, B[i])) { G[x, "N", B[i]] = 1; why[x] = why[x] " NAME:" B[i] } }
function named(t, p,   s, k, b, a) {
  s = t
  while ((k = index(s, p)) > 0) {
    b = (k > 1) ? substr(s, k - 1, 1) : ""; a = substr(s, k + length(p), 1)
    if (b !~ /[A-Za-z0-9_.-]/ && a !~ /[A-Za-z0-9_.-]/) return 1
    s = substr(s, k + 1)
  }
  return 0
}
function route(x, kd, d) { if (!((x, kd, d) in G)) { G[x, kd, d] = 1; why[x] = why[x] ((kd == "D") ? " DIR:" : " DECLFILE:") d } }
function hit(x, kd, d, c) { if (c in EX) { HX[++nh] = x; HK[nh] = kd; HP[nh] = d; HC[nh] = c } else route(x, kd, d) }
END { for (i = 1; i <= nh; i++) if (((HX[i], HC[i]) in PK) || ((HX[i], HP[i]) in PK)) route(HX[i], HK[i], HP[i])
  for (i = 1; i <= nk; i++) { split(K[i], q, "/")
    # OWN: a changed path under core/fixtures/<base>/ selects that RUN unit.
    if (q[1] == "core" && q[2] == "fixtures" && q[4] != "" && (q[3] in R) && !((q[3], "O", K[i]) in G)) { G[q[3], "O", K[i]] = 1; why[q[3]] = why[q[3]] " OWN:" K[i] } }
  for (k = 1; k <= no; k++) {
  ud = ((getline l < ("core/fixtures/" OB[k] "/.undeclarable")) >= 0); close("core/fixtures/" OB[k] "/.undeclarable")
  if (OB[k] in why) print O[k] "\t" substr(why[OB[k]], 2) (ud ? " UNDECLARABLE" : "")
  else if (ud) print O[k] "\tUNDECLARABLE" } }'
mkdir -p "$W/f/keep" "$W/f/probe/core/fixtures/fname" "$W/f/probe/core/fixtures/fnear" "$W/f/probe/core/fixtures/fout" "$W/f/probe/core/fixtures/fund" "$W/f/probe/core/fixtures/fmdn" "$W/f/probe/core/fixtures/fdecl" "$W/f/probe/core/fixtures/fnrun" || exit 2
# fund is undeclarable and names no changed path: selected by UNDECLARABLE alone. fout carries .undeclarable too but is not in the RUN set.
# The probe: fnear sorts LAST in the RUN set and carries every near-miss (a longer directory, a longer file name, a
# longer basename on both sides); fout reaches x.sh by all three routes but is not in the RUN set.
# A changed non-.sh script path: fpy holds an F row for core/scripts/y.py (selected by DECLFILE), fmdd a D row over
# core/skills/doc, whose only change is z.md (selected by DIR), and fmdn's run.sh names z.md (not selected).
printf 'M\t%s\n' core/scripts/x.sh core/scripts/y.py core/skills/doc/z.md > "$W/f/probe.changed"
printf '%s\n' fdir ffile fname fname@consumer fund fpy fmdd fmdn fnear > "$W/f/probe.run0"
printf 'fdir\tN\nfdir\tD\tcore/scripts\t1\tcore/scripts\nffile\tF\tcore/scripts/x.sh\t0\tcore/scripts/x.sh\nfnear\tD\tcore/scriptsx\t1\tcore/scriptsx\nfnear\tF\tcore/scripts/x.shx\t1\tcore/scripts/x.shx\nfout\tD\tcore/scripts\t1\tcore/scripts\nfout\tF\tcore/scripts/x.sh\t1\tcore/scripts/x.sh\nfhold\tF\tcore/fixtures/fdecl/inputs.decl\t1\tx\nfnh\tF\tcore/fixtures/fdecl/inputs.decls\t1\tx\nfshard\tF\tcore/fixtures/fpar/run.sh\t1\tx\nfpy\tF\tcore/scripts/y.py\t1\tcore/scripts/y.py\nfmdd\tD\tcore/skills/doc\t1\tcore/skills/doc\n' > "$W/f/probe.dparse"
printf '%s\tD\t%s\t1\tx\n' fdh core/fixtures/fcell fdn core/fixtures/fcellx fdi core/fixtures/fdecl fdv core/fixtures/finv \
  fdr core/fixtures/frun fds core/fixtures/fseed fdt core/fixtures/ftool fda core/fixtures/fadd fdd core/fixtures/fdel \
  fdq core/fixtures/fnest fdm core/team-roles ftpl templates >> "$W/f/probe.dparse"
printf 'fver\tF\tVERSION\t1\tx\n' >> "$W/f/probe.dparse"
printf '%s\t%s\t%s\t1\tx\n' fxp F docs/p.md fxp P docs/p.md fxs F docs/s.md fxs P 'docs/s.md#SPAN_A' fxo F docs/p.md fxo P docs/other.md \
  fxd D docs fxn F docsx/p.md fxq D docs fxq P docs/p.md >> "$W/f/probe.dparse"
printf 'fxa\tF\tdocs/gone.md\t0\tdocs/gone.md\nfxa\tX\tabsf\tdocs/gone.md\tdocs/gone.md\n' >> "$W/f/probe.dparse"
F_PRE='^VERSION(/|$)|^docs(/|$)' # the probe's own excluded set, whatever the tree's is
printf '%s\n' 'bash "$ROOT/core/scripts/x.sh" --check' > "$W/f/probe/core/fixtures/fname/run.sh"
printf '%s\n' 'bash core/scripts/wx.sh' 'cat core/scripts/x.shy' > "$W/f/probe/core/fixtures/fnear/run.sh"
printf '%s\n' 'bash core/scripts/x.sh' > "$W/f/probe/core/fixtures/fout/run.sh"
printf '%s\n' 'true' > "$W/f/probe/core/fixtures/fund/run.sh"
printf '%s\n' 'cat core/skills/doc/z.md' > "$W/f/probe/core/fixtures/fmdn/run.sh"
: > "$W/f/probe/core/fixtures/fund/.undeclarable"; : > "$W/f/probe/core/fixtures/fout/.undeclarable"
f_probe="$( cd "$W/f/probe" && F_XRE="$F_PRE" awk "$F_AWK" "$W/f/probe.changed" "$W/f/probe.run0" "$W/f/probe.dparse" core/fixtures/fname/run.sh core/fixtures/fnear/run.sh core/fixtures/fout/run.sh core/fixtures/fund/run.sh core/fixtures/fmdn/run.sh | cut -f1 | tr '\n' ' ')"
# The DECLFILE feed: fhold holds an F row for fdecl/inputs.decl, fshard one for its parent fpar/run.sh (both
# selected), fnh a near-miss F.
# The excluded paths, VERSION and docs/. Selected: fxp (a `+` file, its P row after its F row), fxs (a declared span), fxq (a
# directory holding its `+` file), fxa (a declared file the diff deleted, refused by an X row), fxn (docsx/, a near-miss of
# the set). Not selected: fver (a plain F row for VERSION), fxd (a D row for docs), fxo (its P row names another path).
# The DIR feed, one D row per unit, each over a directory holding one change. Selected: fdh (cells.decl), fdr (run.sh), fds
# (seed.txt), fdt (tools.decl), fda (an added inputs.decl), fdd (a deleted invocations.decl), fdq (an inputs.decl one level
# deeper), fdm (a file under core/team-roles), ftpl (a deleted file outside core/). Not selected: fdi (a modified inputs.decl), fdv (a modified
# invocations.decl), fdn (a near-miss directory).
# The OWN probe: fdecl, fcell, fcell@consumer, finv, frun are RUN units; fdeclx and fnone are not. Own inputs.decl,
# cells.decl, invocations.decl and run.sh select their unit; a neighbour fdeclx and an outside-RUN fnone select nothing.
# fown (its seed.txt deleted) and fnew (its seed.txt added) are selected by OWN alone.
# No fixture path feeds NAME: fnrun's run.sh names the changed frun/run.sh, fdecl's names inputs.decl (neither a hit).
# The NAME roots beside core/scripts: fnsc names a changed script under scripts, fnhk core/hooks, fnsk core/skills, fnsd
# core/session-driver, each by basename alone (selected by NAME).
printf '%s\n' 'cat core/fixtures/fdeclx/inputs.decl inputs.decl' > "$W/f/probe/core/fixtures/fdecl/run.sh"
printf '%s\n' 'bash core/fixtures/frun/run.sh' > "$W/f/probe/core/fixtures/fnrun/run.sh"
for f_d in fnsc:v fnhk:h fnsk:k fnsd:d; do
  mkdir -p "$W/f/probe/core/fixtures/${f_d%:*}" && printf 'bash %s.sh\n' "${f_d#*:}" > "$W/f/probe/core/fixtures/${f_d%:*}/run.sh" || exit 2
done
printf '%s\n' fdir ffile fname fname@consumer fund fnear fdecl fcell fcell@consumer finv frun fhold fnh fdh fdn fdi fshard fdv fdr fds fdt fda fdd fdq fdm fnrun ftpl fver fown fnew fnsc fnhk fnsk fnsd fxp fxs fxo fxd fxn fxq fxa > "$W/f/probe.run"
printf '%s\t%s\n' M core/fixtures/fdecl/inputs.decl M core/fixtures/fcell/cells.decl M core/fixtures/finv/invocations.decl \
  M core/fixtures/frun/run.sh M core/fixtures/fpar/run.sh M core/fixtures/fseed/seed.txt M core/fixtures/ftool/tools.decl \
  A core/fixtures/fadd/inputs.decl D core/fixtures/fdel/invocations.decl M core/fixtures/fnest/sub/inputs.decl \
  M core/team-roles/dev.md D templates/t.md M VERSION D core/fixtures/fown/seed.txt A core/fixtures/fnew/seed.txt \
  M scripts/v.sh M core/hooks/h.sh M core/skills/k/k.sh M core/session-driver/d.sh \
  M docs/p.md M docs/s.md D docs/gone.md M docsx/p.md > "$W/f/probe.decl1"
printf 'M\t%s\n' core/fixtures/fdeclx/inputs.decl core/fixtures/fnone/inputs.decl > "$W/f/probe.decl2"
for f_d in decl1 decl2; do
  f_probe="$f_probe|$( cd "$W/f/probe" && F_XRE="$F_PRE" awk "$F_AWK" "$W/f/probe.$f_d" "$W/f/probe.run" "$W/f/probe.dparse" core/fixtures/fdecl/run.sh core/fixtures/fnrun/run.sh core/fixtures/fnsc/run.sh core/fixtures/fnhk/run.sh core/fixtures/fnsk/run.sh core/fixtures/fnsd/run.sh | cut -f1 | tr '\n' ' ')"
done
f_want="fdir ffile fname fname@consumer fund fpy fmdd |fund fdecl fcell fcell@consumer finv frun fhold fdh fshard fdr fds fdt fda fdd fdq fdm ftpl fown fnew fnsc fnhk fnsk fnsd fxp fxs fxn fxq fxa |fund "
if [ "$f_probe" != "$f_want" ]; then
  printf '   cannot run: the route matcher read "%s" on its seeded probe, expected "%s" -- it cannot be trusted on the RUN set\n' "$f_probe" "$f_want" >&2
  exit 2
fi
f_reach() { # <units file> <out file> <what the units are>: F_AWK over those units and their shell files; on a failed listing
  # or matcher, one line on stderr naming both, and 1
  local rc=0 why="git ls-files could not list the shell files"
  sed 's/@consumer$//' "$1" | sort -u | sed 's|.*|core/fixtures/&/*.sh|' > "$2.globs"
  : > "$2.sh"
  set -f
  if [ -s "$2.globs" ]; then ( git ls-files -- $(cat "$2.globs") ) > "$2.sh" || rc=1; fi
  if [ "$rc" = 0 ]; then why="the route matcher failed"; ( F_XRE="$X_RE" awk "$F_AWK" "$W/f/changed" "$1" "$W/f/dparse" $(cat "$2.sh") ) > "$2" || rc=1; fi
  set +f
  [ "$rc" = 0 ] || printf '   cannot run: %s for %s\n' "$why" "$3" >&2
  return "$rc"
}
( git diff --name-status --no-renames "$E_MB" -- ) > "$W/f/changed" 2> "$W/f/err" \
  || { printf 'pregate-self-check: git diff against %s failed: %s\n' "$E_MB" "$(head -1 "$W/f/err")" >&2; exit 2; }
f_nc="$(awk 'END { print NR }' "$W/f/changed")"
if [ "$f_nc" -eq 0 ]; then
  printf '   SKIPPED: the diff from %s to the work tree is empty, so no changed path is reached\n' "$(git rev-parse --short "$E_MB")"
else
  printf '   %s changed path(s): %s\n' "$f_nc" "$(tr '\t\n' '  ' < "$W/f/changed")"
  pred_once
  [ "$P_OK" = 1 ] || { printf '   cannot run: no prediction of the RUN set (%s), so the fixtures a push measures are unknown\n' \
    "$( [ -f "$E_PRED" ] && { head -1 "$W/e/pred.err" 2>/dev/null; true; } || echo "no $E_PRED")" >&2; exit 2; }
  f_run="$(awk 'END { print NR }' "$W/e/predrun")"
  if [ "$f_run" -gt 0 ] && [ ! -f "$W/e/pred/out/.dparse" ]; then
    printf '   cannot run: predict-push-set.sh named %s RUN unit(s) but wrote no parse (%s), so no DIR or DECLFILE route can be read\n' "$f_run" "$W/e/pred/out/.dparse" >&2
    exit 2
  fi
  if [ -f "$W/e/pred/out/.dparse" ]; then cp "$W/e/pred/out/.dparse" "$W/f/dparse" || exit 2; else : > "$W/f/dparse"; fi
  f_reach "$W/e/predrun" "$W/f/sel" "the RUN set" || exit 2
  for f_d in core/fixtures/*/run.sh; do
    [ -f "$f_d" ] || continue
    f_d="${f_d%/run.sh}"; printf '%s\n' "${f_d##*/}"; [ -f "$f_d/.dist-only" ] || printf '%s@consumer\n' "${f_d##*/}"
  done > "$W/f/units"
  # Section d's unit is left out by name: it ran here, whatever its verdict and whether or not it was recorded.
  awk 'FILENAME == ARGV[1] { R[$0] = 1; next } !($0 in R) && $0 != "validator-fork-budget"' "$W/e/predrun" "$W/f/units" > "$W/f/other"
  f_reach "$W/f/other" "$W/f/other.sel" "the units outside the RUN set" || exit 2
  awk -F'\t' '$2 != "UNDECLARABLE" { print $1 }' "$W/f/other.sel" > "$W/f/notrun"
  f_sel="$(awk 'END { print NR }' "$W/f/sel")"
  : > "$W/f/done"; [ -f "$W/e/torun" ] && cp "$W/e/torun" "$W/f/done"
  awk -F'\t' 'FILENAME != ARGV[3] { R[$1] = 1; next } !($1 in R) && $1 != "validator-fork-budget"' "$W/f/sel" "$W/f/done" "$W/e/predrun" > "$W/f/unreached"
  # Keyed on FILENAME, never NR == FNR: an empty done file (section e ran nothing) would read the selection as itself.
  cut -f1 "$W/f/sel" | awk 'FILENAME == ARGV[1] { D[$0] = 1; next } !($0 in D)' "$W/f/done" - > "$W/f/torun"
  f_k="$(awk 'END { print NR }' "$W/f/torun")"
  psc_jobs F_JOBS
  # The drop runs before the count line, so "to run" excludes undeclared units; its lines print after the selection.
  drop_undeclared "$W/f" > "$W/f/undeclared"
  printf '   predict-push-set.sh: %s of %s RUN unit(s) reach a changed path (DIR %s, DECLFILE %s, NAME %s, OWN %s); %s already run in section e; %s to run, %s\n' \
    "$f_sel" "$f_run" "$(grep -c 'DIR:' "$W/f/sel")" "$(grep -c 'DECLFILE:' "$W/f/sel")" "$(grep -c 'NAME:' "$W/f/sel")" "$(grep -c 'OWN:' "$W/f/sel")" \
    "$((f_sel - f_k))" "$((f_k - u_drop))" "$J_W"
  awk -F'\t' '{ printf "     %s  %s\n", $1, $2 }' "$W/f/sel"
  f_not="$(awk 'END { print NR }' "$W/f/notrun")"
  if [ "$f_not" -eq 0 ]; then printf '   not run: no unit outside the RUN set reaches a changed path\n'
  else printf '   %s unit(s) outside the RUN set reach a changed path (not run: its key record is unchanged or it holds a recorded pass): %s\n' "$f_not" "$(paste -sd ' ' - < "$W/f/notrun")"; fi
  f_not="$(awk 'END { print NR }' "$W/f/unreached")"
  [ "$f_not" -eq 0 ] || printf '   %s RUN unit(s) the push runs that no changed path reaches, not run here: %s\n' "$f_not" "$(paste -sd ' ' - < "$W/f/unreached")"
  while IFS= read -r u_line; do printf '%s\n' "$u_line"; done < "$W/f/undeclared"
  f_why="no RUN unit that reaches a changed path is left to run"
  [ "$u_drop" -eq 0 ] || f_why="every selected unit is undeclared and runs plain in the push"
  seed_set "$W/f" "$F_JOBS" "$((f_k - u_drop))" f:reached-fixtures "$f_why"
  # An `.undeclarable` fixture has no inputs.decl, so the drop above leaves it out of the seed: it runs plain here, as
  # the push runs it, from the repo root.
  awk -F'\t' '$2 ~ /UNDECLARABLE/ && $1 !~ /@consumer$/ { print $1 }' "$W/f/sel" > "$W/f/plain"
  f_pl_red=""
  while IFS= read -r u_pl; do
    [ "$sp_on" = 0 ] || slot_take_one "$u_pl" < /dev/null
    if ( bash "core/fixtures/$u_pl/run.sh" ) < /dev/null > "$W/f/keep/$u_pl.plain.out" 2>&1; then printf '     %s plain rc=0\n' "$u_pl"
    else f_kept="$(psc_red_keep "$u_pl" '' "$W/f/keep/$u_pl.plain.out")" || f_kept=""
      f_km="whole output could not be kept"; [ -z "$f_kept" ] || f_km="whole output kept in $f_kept"
      printf '     %s plain rc=1 (%s)\n' "$u_pl" "$f_km"
      f_pl_red="$f_pl_red $u_pl"; tail -5 "$W/f/keep/$u_pl.plain.out" | sed 's/^/       /'; fi
    [ "$sp_on" = 0 ] || slot_free_one
  done < "$W/f/plain"
  [ -z "$f_pl_red" ] || { printf '   FAIL: undeclarable fixture(s) red:%s\n' "$f_pl_red"; note_fail f:undeclarable-fixtures; }
fi

# --- (g) the invalidation guard over the predicted set ----------------------------------------------------------
# The push runs readset_invalidation_guard before it dispatches a fixture: it refuses when a declared fixture is selected only
# by a change it cannot read. This runs the hook's own function (hook_fn), from $ROOT, on a COPY of the one prediction above
# and the key records that prediction read. In the copy, the `run` row of a distribution unit this run passed and recorded
# ($W/g/passed) reads `skip`, as the push will reuse that pass; a red, an unrecorded and a plain `.undeclarable` unit stay
# `run`. So does a passed unit with a `git-range:<n>` row whose value differs from the one in its key record ($W/g/moved): the
# row hashes commit ids, so a push of another commit of this tree runs it. One whose range rows all equal the record is
# reused: keeping it `run` could refuse a tree the push accepts. An absent .dkeys or key record, or a record without that row, moves no unit, and a unit the
# prediction already skips on a stored pass stays skipped. No row is added or dropped: the guard does not judge a decision
# with fewer rows than there are fixtures.
# Exit 1 is a finding and any other non-zero exit a refusal. Exit 0 is ok only beside the guard's own count line: with
# any SKIP line it judged nothing, and that is printed as not judged.
printf '== g. invalidation guard over the predicted set\n'
if [ "$P_OK" != 1 ]; then
  printf '   SKIPPED: no prediction was made, since the diff from %s to the work tree is empty\n' "$(git rev-parse --short "$E_MB")"
else
  for g_f in .kdec .dfx .dkeys; do
    [ ! -f "$W/e/pred/out/$g_f" ] || ( cp "$W/e/pred/out/$g_f" "$W/g/out/$g_f" ) || exit 2
  done
  g_dk="$W/e/pred/out/.dkeys"; [ -f "$g_dk" ] || g_dk=/dev/null
  ( awk -F'\t' -v K="$W/e/pred/keys" 'FILENAME == ARGV[1] { P[$0] = 1; next }
      FILENAME == ARGV[2] { if ($2 == "run" && ($1 in P)) S[$1] = 1; next }
      ($1 in S) && index($2, "git-range:") == 1 { f = K "/" $1 ".key"; r = $3
        while ((getline l < f) > 0) if (index(l, $2 "\t") == 1) r = substr(l, length($2) + 2)
        close(f); if (r != $3 && !($1 in M)) { M[$1] = 1; print $1 } }' \
    "$W/g/passed" "$W/e/pred/out/.kdec" "$g_dk" ) > "$W/g/moved" || exit 2
  ( awk 'FILENAME == ARGV[1] { M[$0] = 1; next } !($0 in M)' "$W/g/moved" "$W/g/passed" ) > "$W/g/reused" || exit 2
  ( awk -F'\t' -v OFS='\t' 'FILENAME == ARGV[1] { P[$0] = 1; next } $2 == "run" && ($1 in P) { $2 = "skip" } { print }' \
    "$W/g/reused" "$W/e/pred/out/.kdec" ) > "$W/g/out/.kdec" || exit 2
  ( READSET_NO_CHANGE=0; KEYS_DIR="$W/e/pred/keys"; . "$W/fn/readset_invalidation_guard" || exit 2
    ( : ) # the pid refresh, stated above seed_set
    readset_invalidation_guard "$W/g/out" ) < /dev/null > "$W/g/log" 2>&1
  g_rc=$?
  printf '   %s unit(s) this run passed and recorded are read as reused\n' "$(awk 'END { print NR }' "$W/g/reused")"
  [ ! -s "$W/g/moved" ] || printf '   %s unit(s) that passed here stay selected, since their git-range row moved and a push of another commit reruns them: %s\n' \
    "$(awk 'END { print NR }' "$W/g/moved")" "$(paste -sd ' ' - < "$W/g/moved")"
  sed 's/^/  /' "$W/g/log"
  if [ "$g_rc" -eq 1 ]; then
    printf '   FAIL (exit 1): the push would be refused by its invalidation guard\n'
    note_fail g:invalidation-guard
  elif [ "$g_rc" -ne 0 ]; then
    printf '   cannot run: the invalidation guard refused (exit %s); its lines are above\n' "$g_rc" >&2
    exit 2
  elif ( grep -q '^   [.][.]    invalidation guard: [0-9][0-9]* selected; ' "$W/g/log" ); then
    printf '   ok: no fixture is selected only by a change it cannot read\n'
  else
    printf '   NOT JUDGED: the guard examined no selection, so this is not a pass; the push judges it\n'
  fi
fi

printf '\n'
done_=1
if [ "$fail" -ne 0 ]; then
  printf 'pregate-self-check: FINDINGS in %s\n' "$fail_checks" >&2
  exit 1
fi
printf 'pregate-self-check: clean against %s\n' "$BASE"
if [ "$MEMBER" = 1 ]; then # member: no pregate record
  printf 'pregate-self-check: member mode wrote no pregate record: this pass is not the gate; a push of this tree still needs a green run without --member where the hook a push runs equals the tree'"'"'s\n'
  exit 0
fi
PG_END="$(pg_state)" || PG_END=""
# A clean state is the tree line alone (an empty status adds nothing once $( ) strips the trailing newline).
pg_tree="${PG_START%%
*}"
if [ -n "$PG_START" ] && [ "$PG_START" = "$pg_tree" ] && [ "$PG_END" = "$PG_START" ]; then
  # THE RECORD'S HOME IS THE HOOK'S OWN RECORD_HOME span (the hook a push runs equals $ROOT's here), so the gate and
  # this writer resolve one path. A record that cannot be written is a refusal (exit 2), never a clean exit.
  pg_dir=""
  eval "$(sed -n '/^# READSET_VS_BEGIN$/,/^# READSET_VS_END$/p;/^# RECORD_HOME_BEGIN$/,/^# RECORD_HOME_END$/p' "$ROOT/.githooks/pre-push")"
  { rec_home pg_dir pregate-green && [ "$pg_dir" != "$REC_OFF" ]; } 2>/dev/null && mkdir -p "$pg_dir" \
    && printf '#format pg1\ntree %s\nbase %s\nwhen %s\n' "$pg_tree" "$(git rev-parse "${BASE}^{commit}")" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$pg_dir/$pg_tree.tmp" \
    && ( mv -f "$pg_dir/$pg_tree.tmp" "$pg_dir/$pg_tree" ) \
    && printf 'pregate-self-check: recorded green for tree %s in %s; a push delivering it may proceed\n' "$pg_tree" "$pg_dir" \
    || { printf 'pregate-self-check: could not write the pregate record for tree %s under %s (the verdict store is OFF when that reads %s); a push of it will be refused\n' "$pg_tree" "${pg_dir:-<unresolved>}" "${REC_OFF:-<no RECORD_HOME span>}" >&2; exit 2; }
else
  printf 'pregate-self-check: NO RECORD written: the work tree was not clean, or moved, during this run; a push of it will be refused\n' >&2
fi
exit 0
}
# Loadable: sourced, this file defines psc_main and runs nothing; executed, it runs it (core/fixtures/lib/inproc.sh).
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
case "${1:-}" in --stack-diff) psc_stack_diff "$@"; exit $? ;; esac
psc_main "$@"
