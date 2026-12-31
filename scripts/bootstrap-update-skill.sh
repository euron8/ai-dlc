#!/bin/bash
# AI/DLC Update-Skill Bootstrap
# One-time landing of the `ai-dlc-update` skill, and of the Go source it runs, into a
# diverged consumer project — WITHOUT the blunt full-rulebook overwrite that
# install.sh performs.
#
# Why this exists (consumer-sync spec §6.2, the chicken-and-egg):
#   The tool that lands upstream changes SAFELY (ai-dlc-update) must itself
#   first be landed by some OTHER means, because it is not present yet — and
#   the only other landing mechanism, install.sh, is exactly the destructive
#   overwrite ai-dlc-update exists to avoid. So the first install of
#   ai-dlc-update cannot go through install.sh.
#
#   Both directories it lands (.claude/skills/ai-dlc-update/ and scripts/ai-dlc/go/)
#   are NET-NEW in such a consumer, so copying ONLY them collides with nothing in
#   the consumer's divergence. The skill needs its own files, the Go source, git
#   and the .ai-dlc-version stamp.
#
# What this deliberately does NOT do:
#   - Does NOT touch the consumer's rulebook (SKILL.md, steps/, team-roles/).
#   - Does NOT move the merge-base. The stamp's `version` and `commit` are what
#     ai-dlc-update pulls FROM; rewriting them would erase the base and the first
#     pull would diff from nothing.
#   - Does NOT archive or overwrite anything else in the consumer.
#
# What it writes into .claude/.ai-dlc-version: the lines `skill_version` and `skill_commit`,
# both or neither, and nothing else. They say which release the Go source here came from. An
# update replaces that source only when it is, whole, the source of a release the stamp names or
# of the incoming one, so without the two lines the first pull would be refused as soon as a
# newer release is out.
#
# After bootstrap, run `/ai-dlc-update` from the consumer. The skill
# self-updates thereafter (spec §6.1) — this bootstrap is needed exactly once
# per consumer.
#
# Usage:
#   scripts/bootstrap-update-skill.sh [project-root] [--force]
#
# Exit codes:
#   0  landed (fresh copy, or --force refresh)
#   1  usage / target / source error, or the project is below its repository's top
#   2  already bootstrapped (one of the two directories exists, no --force)

set -e
unset CDPATH # with it, `cd` can go to another directory, and prints it
# What git exported is dropped: from inside a hook it points git and the verbs at the calling repository. The names are
# base.GitVars, in its order (TestGitVarsAreDropped).
unset GIT_DIR GIT_REFERENCE_BACKEND GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_PREFIX GIT_NAMESPACE \
  GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_IMPLICIT_WORK_TREE GIT_GRAFT_FILE GIT_SHALLOW_FILE \
  GIT_REPLACE_REF_BASE GIT_LITERAL_PATHSPECS GIT_GLOB_PATHSPECS GIT_NOGLOB_PATHSPECS GIT_ICASE_PATHSPECS

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
AI_DLC_ROOT="$(cd "$SCRIPT_DIR/.." && pwd -P)"

PROJECT_ROOT="."
FORCE=false
for arg in "$@"; do
  case "$arg" in
    --force) FORCE=true ;;
    -*)      echo "Error: unknown flag $arg" >&2; exit 1 ;;
    *)       PROJECT_ROOT="$arg" ;;
  esac
done

# Normalize (strip trailing slash; keep root as "/")
PROJECT_ROOT="${PROJECT_ROOT%/}"
[ -z "$PROJECT_ROOT" ] && PROJECT_ROOT="/"

if [ -f "$AI_DLC_ROOT/VERSION" ]; then
  AI_DLC_VERSION="$(tr -d '[:space:]' < "$AI_DLC_ROOT/VERSION")"
else
  AI_DLC_VERSION="unknown"
fi

SKILL_SRC="core/skills/ai-dlc-update"
GO_SRC="core/scripts/go"
SKILL_REL=".claude/skills/ai-dlc-update"
GO_REL="scripts/ai-dlc/go"

echo "AI/DLC Update-Skill Bootstrap"
echo "============================="
echo "Version: $AI_DLC_VERSION"
echo "Target project: $PROJECT_ROOT"
echo ""

# Source present? (are we in a distribution checkout?)
for src in "$SKILL_SRC" "$GO_SRC"; do
  if [ ! -d "$AI_DLC_ROOT/$src" ]; then
    echo "Error: source not found at $AI_DLC_ROOT/$src" >&2
    echo "Run this from an ai-dlc distribution checkout." >&2
    exit 1
  fi
done

# Target project present, and actually an ai-dlc consumer?
if [ ! -d "$PROJECT_ROOT" ]; then
  echo "Error: target directory $PROJECT_ROOT does not exist" >&2
  exit 1
fi
if [ ! -d "$PROJECT_ROOT/.claude" ]; then
  echo "Error: $PROJECT_ROOT/.claude not found — is this an ai-dlc consumer?" >&2
  echo "Bootstrap lands ai-dlc-update ALONGSIDE an existing install; it is not" >&2
  echo "a first-time installer. Run install.sh for a fresh project." >&2
  exit 1
fi

PROJECT_PHYS="$(cd "$PROJECT_ROOT" && pwd -P)"
{ # on stderr; the lines inside are install.sh's, byte for byte (TestBelowTheTopIsOneText)
# A project below its repository's top is refused, as `pullAtTop` of the update refuses it: git looks for
# core.hooksPath from the repository's top, so the push gate installed here would never run, and an update cannot
# commit there. Git's own prefix is asked, and it is empty at a top. When git fails, the project is in no repository,
# and passes, only if nothing from it upward holds a `.git` (the rule of `ignoreWorkTree`).
if ! ai_dlc_below="$(git -C "$PROJECT_ROOT" rev-parse --show-prefix 2>/dev/null)"; then
  up="$PROJECT_PHYS"
  while ! [ -e "$up/.git" ] && ! [ -L "$up/.git" ] && [ "$up" != / ]; do up="$(dirname "$up")"; done
  if [ -e "$up/.git" ] || [ -L "$up/.git" ]; then
    echo "Error: git cannot read the repository at $up, so ${0##*/} cannot tell whether the project is at its top:"
    git -C "$PROJECT_ROOT" rev-parse --show-prefix 2>&1 || :
    echo "Put that right and run ${0##*/} again. Nothing was written to $PROJECT_ROOT."
    exit 1
  fi
fi
if [ -n "$ai_dlc_below" ]; then
  echo "Error: the project is the directory $ai_dlc_below of a larger repository, and AI/DLC works only in a project at its repository's top. Make the project a repository of its own, or install at the top of this one. Nothing was written to $PROJECT_ROOT."
  exit 1
fi
} >&2

# Additive guard — never silently overwrite an existing directory.
if [ "$FORCE" = false ]; then
  for rel in "$SKILL_REL" "$GO_REL"; do
    if [ -e "$PROJECT_ROOT/$rel" ]; then
      echo "Already bootstrapped: $PROJECT_ROOT/$rel exists."
      echo ""
      echo "The skill self-updates on its own cycle — run /ai-dlc-update and let"
      echo "step 2 (autonomous self-update) refresh it. Re-copy from this"
      echo "distribution only if that path is unavailable:"
      echo "  scripts/bootstrap-update-skill.sh $PROJECT_ROOT --force"
      exit 2
    fi
  done
fi

# The source must be a git work tree of its own with no uncommitted change. What lands is what git tracks there, and
# the stamp names the commit it came from: bytes no commit holds would make the first pull refuse the Go source as
# edited. A call from inside a hook must not ask about the calling repository, so what git exported is scrubbed.
src_git() { git -C "$AI_DLC_ROOT" "$@"; }
src_top="$(src_git rev-parse --show-toplevel 2>/dev/null)" || src_top=""
[ -z "$src_top" ] || src_top="$(cd "$src_top" && pwd -P)"
if [ "$src_top" != "$AI_DLC_ROOT" ]; then
  echo "Error: $AI_DLC_ROOT is not a git work tree of its own. Bootstrap from a clone of the distribution" >&2
  echo "(git clone ...), not from a tarball, an archive or a copied directory. Nothing was written." >&2
  exit 1
fi
if ! src_git diff --quiet HEAD --; then
  echo "Error: $AI_DLC_ROOT has uncommitted changes, so no commit names what would land." >&2
  echo "Commit or put them away there, then run this again. Nothing was written." >&2
  exit 1
fi
AI_DLC_COMMIT="$(src_git rev-parse --short HEAD)"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/ai-dlc-bootstrap.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# land <source directory> <directory in the project>: the tracked files, whole, with their modes, and no other file.
land() {
  src_git ls-files -z -- ":(literal)$1" > "$WORK/tracked"
  [ -s "$WORK/tracked" ] || { echo "Error: the distribution tracks no file under $1" >&2; exit 1; }
  if [ -e "$PROJECT_ROOT/$2" ]; then
    echo "Refreshing existing $2 (--force)..."
    rm -rf "${PROJECT_ROOT:?}/$2"
  fi
  mkdir -p "$PROJECT_ROOT/$2"
  while IFS= read -r -d '' path; do printf '%s\0' "${path#"$1"/}"; done < "$WORK/tracked" > "$WORK/names"
  ( set -o pipefail; tar -C "$AI_DLC_ROOT/$1" -cf - --null -T "$WORK/names" | { tar -C "$PROJECT_ROOT/$2" -xmpf - && cat >/dev/null; } ) \
    || { echo "Error: copying $1 failed; run this again with --force" >&2; exit 1; }
  echo "  Landed $2/"
}
land "$SKILL_SRC" "$SKILL_REL"
land "$GO_SRC" "$GO_REL"

# The stamp: the two skill lines and nothing else, by the rule the update program writes them by. Every other line
# stays. When either is missing, both go in after the `commit` line.
STAMP="$PROJECT_ROOT/.claude/.ai-dlc-version"
# stamp_value <name>: the value of that line, blanks around it dropped.
stamp_value() { sed -n "s/^$1:[[:blank:]]*//p" "$STAMP" | sed 's/[[:blank:]]*$//' | head -1; }
echo ""
if [ ! -e "$STAMP" ] && [ ! -L "$STAMP" ]; then
  echo "WARNING: no .claude/.ai-dlc-version stamp found; none was written."
  echo "  ai-dlc-update needs a merge-base commit to three-way against. With no"
  echo "  stamp the first run cannot tell what upstream content the consumer"
  echo "  already has, and will ask you for it. If you know the install point,"
  echo "  add a stamp before running (see install.sh for the schema)."
elif [ -L "$STAMP" ] || [ ! -f "$STAMP" ]; then
  echo "WARNING: .claude/.ai-dlc-version is not a plain file, so it was left as it is."
  echo "  Its skill_version and skill_commit lines should read $AI_DLC_VERSION and $AI_DLC_COMMIT."
elif [ -z "$(stamp_value version)" ] || [ -z "$(stamp_value commit)" ]; then
  echo "WARNING: .claude/.ai-dlc-version has no version and commit lines, so it was left as it is:"
  echo "  $(head -1 "$STAMP")"
  echo "  Rewrite it with the lines install.sh writes, keeping its version and commit as the merge-base,"
  echo "  and give skill_version and skill_commit as $AI_DLC_VERSION and $AI_DLC_COMMIT."
else
  awk -v v="$AI_DLC_VERSION" -v c="$AI_DLC_COMMIT" '
    NR == FNR { if (/^skill_version:/) hv = 1; if (/^skill_commit:/) hc = 1; next }
    /^skill_version:/ { if (hv && hc) print "skill_version: " v; next }
    /^skill_commit:/  { if (hv && hc) print "skill_commit: " c; next }
    { print }
    /^commit:/ && !(hv && hc) && !put { print "skill_version: " v; print "skill_commit: " c; put = 1 }
  ' "$STAMP" "$STAMP" > "$WORK/stamp"
  cat "$WORK/stamp" > "$STAMP"
  if ! cmp -s "$WORK/stamp" "$STAMP" || [ "$(stamp_value skill_commit)" != "$AI_DLC_COMMIT" ]; then
    echo "Error: $STAMP was written and does not read back as written: look at it before the next pull" >&2
    exit 1
  fi
  echo "Stamped the update skill: $AI_DLC_VERSION @ $AI_DLC_COMMIT"
  echo "Merge-base (left untouched): version $(stamp_value version), commit $(stamp_value commit)"
fi

# Everything is in place, so no trouble with this text makes the run fail. `cat` prints it: an echo of this shell gives
# up when a child's end interrupts its write.
cat <<EOF || :

Bootstrap complete. Next:
  1. Open Claude Code in $PROJECT_ROOT
  2. Run /ai-dlc-update    (bare = full pull and update PR; add 'dry-run' for the report only)

The skill needs git and Go on PATH; $GO_REL/go.mod names the Go version.
EOF
