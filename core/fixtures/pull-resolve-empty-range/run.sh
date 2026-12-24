#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# pull-resolve-empty-range/run.sh -- `pull.sh resolve` ends a pull with an EMPTY-RANGE line when the range delivers
# nothing to the consumer and the consumer owes nothing from an earlier pull, and prints its RESOLVE line in every
# other case. The stopping arms and the others share one seeded world, one property apart.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }

ROOT="$(cd "$HERE/../../.." && pwd)"
PULL="$ROOT/core/skills/ai-dlc-update/reconcile/pull.sh"
[ -f "$PULL" ] || PULL="$ROOT/.claude/skills/ai-dlc-update/reconcile/pull.sh"
if [ ! -f "$PULL" ]; then
  [ -f "${PULL%/*}/apply.sh" ] || { echo "FIXTURE BROKEN: neither reconcile/pull.sh nor reconcile/apply.sh found under $ROOT in either layout" >&2; exit 2; }
  echo "SKIP pull-resolve-empty-range: reconcile/pull.sh is not installed; it arrives with the pull that carries this fixture"
  fx_skip_exit "$HERE"
fi

# A core fixture ships ahead of its subject: a pull.sh with no pl_range_empty predates the stop and reads SKIP.
grep -q '^pl_range_empty() (' "$PULL"; g=$?
[ "$g" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $PULL (grep exit $g)" >&2; exit 2; }
[ "$g" -eq 0 ] || { echo "SKIP: $PULL predates the empty-range stop"; fx_skip_exit "$HERE"; }
echo "HERMETIC-CONSUMED $PULL"
echo "pull-resolve-empty-range:"
grep -qxF 'pl_main() { set -uo pipefail' "$PULL" && grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$PULL" \
  || { echo "FIXTURE BROKEN: $PULL carries no pl_main line or no column-0 source guard, so it cannot be driven in process" >&2; exit 2; }
inproc_load "$PULL" || { echo "FIXTURE BROKEN: sourcing $PULL defined nothing" >&2; exit 2; }
PLS="$PULL"
pl() { inproc_run "$PLS" pl_main "$@"; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/pull-resolve-empty.XXXXXX")" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd -P)"
trap 'chmod 755 "$WORK/refuses/.claude/ci-templates" 2>/dev/null; rm -rf "$WORK"' EXIT
broken() { echo "FIXTURE BROKEN: $*" >&2; exit 2; }

# A file in a directory of core/scripts/: an apply.sh that lists core/scripts/ one level deep predates it.
NEST=1; NARMS=19
if ! grep -qF 'ls-tree -r --name-only "$THEIRS" -- core/scripts/' "${PULL%/*}/apply.sh" && ! fx_dist_layout "$HERE"; then
  NEST=0; NARMS=18; echo "  SKIP  nested-own: the installed apply.sh predates nested core/scripts/ files"
fi

# --- the distribution: OLD -> BASE (a hook changes) -> DOCS -> DISTONLY -> CORE -> TPL, one commit each -----------
D="$WORK/dist"; mkdir -p "$D"
world_repo "$D" || broken "the distribution could not be created"
mkdir -p "$D/core/scripts" "$D/core/hooks" "$D/core/rules" "$D/core/fixtures/kept-here" "$D/templates" "$D/docs"
printf 'a\n' > "$D/core/scripts/a.sh"; printf 'b\n' > "$D/core/scripts/b.sh"
[ "$NEST" = 0 ] || { mkdir "$D/core/scripts/pkg" && printf 'n\n' > "$D/core/scripts/pkg/n.py"; } || broken "the nested script"
printf 'hook 1\n' > "$D/core/hooks/ai-dlc-x.sh"; printf 'rule 1\n' > "$D/core/rules/r.md"
printf 'subject is distribution-only\n' > "$D/core/fixtures/kept-here/.dist-only"; printf 'run 1\n' > "$D/core/fixtures/kept-here/run.sh"
printf 'template 1\n' > "$D/templates/CLAUDE.md.template"; printf 'doc 1\n' > "$D/docs/notes.md"; printf '1.0.0\n' > "$D/VERSION"
at() { world_commit "$D" "$1" || broken "commit $1"; world_git -C "$D" rev-parse HEAD; }
OLD="$(at old)" || exit 2
printf 'hook 2\n' > "$D/core/hooks/ai-dlc-x.sh"; BASE="$(at base)" || exit 2
printf 'doc 2\n' > "$D/docs/notes.md"; DOCS="$(at docs)" || exit 2
printf 'run 2\n' > "$D/core/fixtures/kept-here/run.sh"; DISTONLY="$(at dist-only)" || exit 2
printf 'rule 2\n' > "$D/core/rules/r.md"; CORE="$(at core)" || exit 2
printf 'template 2\n' > "$D/templates/CLAUDE.md.template"; TPL="$(at template)" || exit 2

# --- the consumer at BASE, with an earlier pull recorded and delivered -------------------------------------------
C0="$WORK/c0"; mkdir -p "$C0"
world_repo "$C0" || broken "the consumer could not be created"
stamp() { printf 'version: 1.0.0\ncommit: %s\nskill_commit: %s\nupstream: %s\n' "$2" "$3" "$D" > "$1/.claude/.ai-dlc-version"; } # <consumer> <commit> <skill_commit>
mkdir -p "$C0/scripts/ai-dlc" "$C0/.claude/hooks" "$C0/.claude/rules"
cp "$D/core/scripts/a.sh" "$D/core/scripts/b.sh" "$C0/scripts/ai-dlc/"
[ "$NEST" = 0 ] || cp -R "$D/core/scripts/pkg" "$C0/scripts/ai-dlc/" || broken "the consumer's nested script"
printf 'hook 2\n' > "$C0/.claude/hooks/ai-dlc-x.sh"; printf 'rule 1\n' > "$C0/.claude/rules/r.md"; printf 'mine\n' > "$C0/CLAUDE.md"
stamp "$C0" "$BASE" "$BASE"
world_commit "$C0" consumer || broken "the consumer commit"
mkdir -p "$C0/.git/ai-dlc-pull"
printf 'ai-dlc-pull-writes 1 %s\nCLAUDE.md\tx\n' "$OLD" > "$C0/.git/ai-dlc-pull/pull-writes"
printf '%s\n' "$OLD" > "$C0/.git/ai-dlc-pull/pull-writes.delivered"
# The first resolve builds the private clone; every other world is a copy that carries it.
pl resolve "$C0" "$TPL" > "$WORK/seed.out" 2>&1 || broken "the seeding resolve failed: $(head -c 300 "$WORK/seed.out")"
world() { cp -R "$C0" "$WORK/$1" || broken "copy $1"; } # <name>

# stops <arm> <theirs> <what> / goes_on <arm> <theirs> <what> -- one in-process resolve of $WORK/<arm>, judged on the
# whole line it must print.
drive() { pl resolve "$WORK/$1" "$2" > "$WORK/$1.out" 2> "$WORK/$1.err"; echo "$?" > "$WORK/$1.rc"; }
saw() { printf 'rc=%s out=[%s] err=[%s]' "$(cat "$WORK/$1.rc")" "$(head -c 300 "$WORK/$1.out")" "$(head -c 200 "$WORK/$1.err")"; }
stops() {
  cp "$WORK/$1/.claude/.ai-dlc-version" "$WORK/$1.stamp"; drive "$1" "$2"
  if [ "$(cat "$WORK/$1.rc")" = 0 ] && [ "$(wc -l < "$WORK/$1.out")" -eq 1 ] && grep -q "^EMPTY-RANGE base=$BASE theirs=$2 .*the stamp is unchanged" "$WORK/$1.out" \
     && cmp -s "$WORK/$1.stamp" "$WORK/$1/.claude/.ai-dlc-version"; then ok "$1: $3 stops, naming base and theirs, stamp unchanged"
  else bad "$1: $3 did not stop ($(saw "$1"))"; fi
}
goes_on() {
  drive "$1" "$2"
  if [ "$(cat "$WORK/$1.rc")" = 0 ] && [ "$(cat "$WORK/$1.out")" = "RESOLVE dist=$WORK/$1/.git/ai-dlc-dist base=$BASE theirs=$2" ]; then ok "$1: $3 prints RESOLVE"
  else bad "$1: $3 did not print its RESOLVE line ($(saw "$1"))"; fi
}

# Two drives run a copy of the reconcile/ files a resolve reads (the reconcile/ lines of inputs.decl) whose preclassify.sh logs its start and is otherwise unchanged.
mkdir "$WORK/rec" || broken "mkdir rec"
for f in apply.sh consumer-read.sh dist-clone.sh lib.sh pull-key.sh pull.sh setup-sites.md; do cp "${PULL%/*}/$f" "$WORK/rec/$f" || broken "copy $f"; done
awk -v l="$WORK/starts" 'NR == 2 { print "echo started >> \"" l "\"" } { print }' "${PULL%/*}/preclassify.sh" > "$WORK/rec/preclassify.sh" \
  || broken "the logging copy of reconcile/"
: > "$WORK/starts"
PLS="$WORK/rec/pull.sh"; world docs; stops docs "$DOCS" "a docs-only range"; PLS="$PULL"
docs_pc="$(wc -l < "$WORK/starts" | tr -d ' ')"; : > "$WORK/starts"
world dist-only; stops dist-only "$DISTONLY" "a range whose only core path is in a .dist-only fixture"
PLS="$WORK/rec/pull.sh"; world core; goes_on core "$CORE" "a range that changes one delivered core file"; PLS="$PULL"
core_pc="$(wc -l < "$WORK/starts" | tr -d ' ')"
if [ "$core_pc" -eq 0 ] && [ "$docs_pc" -eq 1 ]; then ok "core-first: a delivered core path is decided without starting the classifier, which a docs-only range starts once"
else bad "core-first: classifier starts core=$core_pc docs=$docs_pc, 0 and 1 expected"; fi
# TPL's parent also changes core/, so a template is the only delivered change of CORE..TPL.
world template; stamp "$WORK/template" "$CORE" "$CORE"
b="$BASE"; BASE="$CORE"; goes_on template "$TPL" "a range that changes one template"; BASE="$b"

# Each world below is the docs-only one with ONE property changed, so the property is what keeps the pull going.
world script-missing; rm -f "$WORK/script-missing/scripts/ai-dlc/b.sh"
goes_on script-missing "$DOCS" "a consumer that lacks a declared script"
world script-old-path; cp "$D/core/scripts/b.sh" "$WORK/script-old-path/scripts/b.sh"
goes_on script-old-path "$DOCS" "a consumer with a script copy at its old path"
# The old layout had no directory, so a consumer's own scripts/pkg/n.py is not an old copy.
if [ "$NEST" = 1 ]; then
  world nested-own; mkdir "$WORK/nested-own/scripts/pkg"; printf 'mine\n' > "$WORK/nested-own/scripts/pkg/n.py"
  stops nested-own "$DOCS" "a docs-only range for a consumer whose own scripts/pkg/n.py shares a nested script's name"
fi
world slice-owed; stamp "$WORK/slice-owed" "$BASE" "$OLD"
goes_on slice-owed "$DOCS" "a stamp whose skill_commit is behind on a machinery file"
world no-skill-commit; grep -v '^skill_commit:' "$C0/.claude/.ai-dlc-version" > "$WORK/no-skill-commit/.claude/.ai-dlc-version"
stops no-skill-commit "$DOCS" "a docs-only range under a stamp with no skill_commit line"
world skill-empty; sed 's/^skill_commit: .*/skill_commit:/' "$C0/.claude/.ai-dlc-version" > "$WORK/skill-empty/.claude/.ai-dlc-version"
goes_on skill-empty "$DOCS" "a stamp whose skill_commit line has no value"
world orphan; mkdir -p "$WORK/orphan/.claude/ci-templates"; printf 'x\n' > "$WORK/orphan/.claude/ci-templates/old.yml"
goes_on orphan "$DOCS" "a consumer with a file at a relocated path, which only the classifier's rows show,"
world in-flight; printf '%s\n' "$DOCS" > "$WORK/in-flight/.claude/.ai-dlc-applying"
goes_on in-flight "$DOCS" "an apply in flight for the same theirs"
world undelivered; rm -f "$WORK/undelivered/.git/ai-dlc-pull/pull-writes.delivered"
goes_on undelivered "$DOCS" "a pull recorded and not delivered"
world on-branch; world_git -C "$WORK/on-branch" checkout -q -b ai-dlc-update/1.0.0-reconcile || broken "checkout"
goes_on on-branch "$DOCS" "a checkout left on an update branch"
world detached; world_git -C "$WORK/detached" checkout -q --detach || broken "checkout --detach"
goes_on detached "$DOCS" "a detached checkout"
# An orphan directory the classifier cannot walk makes it refuse (exit 2).
world refuses; mkdir -p "$WORK/refuses/.claude/ci-templates"; chmod 000 "$WORK/refuses/.claude/ci-templates"
if bash "${PULL%/*}/preclassify.sh" "$D" "$BASE" "$DOCS" "$WORK/refuses" > /dev/null 2>&1; then
  broken "the unreadable directory does not make the classifier refuse"
fi
goes_on refuses "$DOCS" "a classifier that refuses"

# --- the cli cells (cells.decl): the program once per outcome, against the in-process answer above -----------------
cli() { # <cell id> <arm> <theirs> <line prefix>
  FXCELL="$1" bash "$PULL" resolve "$WORK/$2" "$3" > "$WORK/$1.out" 2> "$WORK/$1.err"; echo "$?" > "$WORK/$1.rc"
  if cmp -s "$WORK/$1.out" "$WORK/$2.out" && cmp -s "$WORK/$1.err" "$WORK/$2.err" && cmp -s "$WORK/$1.rc" "$WORK/$2.rc" && grep -q "^$4 " "$WORK/$1.out"; then
    ok "$1: the program prints the $4 line exactly as the in-process call does (stdout, stderr, exit)"
  else bad "$1: the program and the in-process call differ (program $(saw "$1"); in process $(saw "$2"))"; fi
}
cli cli-empty docs "$DOCS" EMPTY-RANGE
cli cli-resolve core "$CORE" RESOLVE

echo
report_end pull-resolve-empty-range "$NARMS"
