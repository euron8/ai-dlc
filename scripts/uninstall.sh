#!/bin/bash
# AI/DLC Uninstall Script
# Removes all AI/DLC components from a target project.
# Does NOT remove BMAD Method or _bmad-output/ (planning artifacts are yours).

# The whole program is ai_dlc_uninstall_main, so bash has read all of it before its first line runs.
ai_dlc_uninstall_main() {
set -e
unset CDPATH # with it, `cd <relative project>` can go to another directory, and prints it
# What git exported is dropped: from inside a hook it points git and the verbs at the calling repository. The names are
# base.GitVars, in its order (TestGitVarsAreDropped).
unset GIT_DIR GIT_REFERENCE_BACKEND GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_PREFIX GIT_NAMESPACE \
  GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_IMPLICIT_WORK_TREE GIT_GRAFT_FILE GIT_SHALLOW_FILE \
  GIT_REPLACE_REF_BASE GIT_LITERAL_PATHSPECS GIT_GLOB_PATHSPECS GIT_NOGLOB_PATHSPECS GIT_ICASE_PATHSPECS

# The distribution checkout this script runs from. uninstall.sh is never shipped to a
# consumer, so core/ and templates/ are on disk beside it, and the removal sets for the
# unprefixed shared directories (.claude/schemas/, .claude/rules/) are derived from there
# by basename rather than hand-listed. Absolute, because the caller may pass `.` as root.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
AI_DLC_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

PROJECT_ROOT="${1:-.}"
FORCE=false

for arg in "$@"; do
  case "$arg" in
    --force) FORCE=true ;;
  esac
done

# Normalize PROJECT_ROOT (strip trailing slash, resolve path)
PROJECT_ROOT="${PROJECT_ROOT%/}"

echo "AI/DLC Uninstaller"
echo "=================="
echo "Target project: $PROJECT_ROOT"
echo ""

# Verify target exists
if [ ! -d "$PROJECT_ROOT" ]; then
  echo "Error: Target directory $PROJECT_ROOT does not exist"
  exit 1
fi

# Verify AI/DLC is installed
if [ ! -f "$PROJECT_ROOT/.claude/skills/ai-dlc/SKILL.md" ]; then
  echo "AI/DLC does not appear to be installed in this project."
  [ ! -d "$PROJECT_ROOT/docs/pre-ai-dlc" ] || echo "docs/pre-ai-dlc/ in it holds what earlier installs replaced; the project's originals may be there."
  echo "(Expected: .claude/skills/ai-dlc/SKILL.md)"
  exit 1
fi

# Go, checked before anything is listed or removed. `ai-dlc` names the agent definitions that are ours and
# `ai-dlc-update` takes our entries out of the settings, so without them an uninstall would leave registrations
# of hook files it had just removed. Both run from this checkout's entry files, on the project that
# AI_DLC_PROJECT_ROOT names; what git exported is scrubbed, so a call from inside a hook asks about the project.
AI_DLC_ROOT_PHYS="$(cd "$AI_DLC_ROOT" && pwd -P)"
PROJECT_PHYS="$(cd "$PROJECT_ROOT" && pwd -P)"
up="$AI_DLC_ROOT_PHYS" # asked of the disk, not compared as text: a path can be spelled in more than one way
while [ "$up" != / ] && ! [ "$up" -ef "$PROJECT_PHYS/scripts/ai-dlc" ]; do up="$(dirname "$up")"; done
if [ "$up" != / ]; then
  echo "Error: this distribution is in $PROJECT_PHYS/scripts/ai-dlc, a directory uninstall removes."
  echo "Move the clone out of the project and run uninstall.sh from there. Nothing was removed from $PROJECT_ROOT."
  exit 1
fi
ai_dlc_go() {
  ( export AI_DLC_PROJECT_ROOT="$PROJECT_PHYS"
    ai_dlc_prog="$1"; shift
    exec "$AI_DLC_ROOT_PHYS/core/scripts/go/$ai_dlc_prog" "$@" )
}
echo "Checking Go (the first run builds two programs)..."
for go_prog in ai-dlc ai-dlc-update; do
  if ! ai_dlc_go "$go_prog" verbs > /dev/null; then
    echo "Error: the program $go_prog cannot run (see above). Uninstalling needs git and Go; core/scripts/go/go.mod"
    echo "names the Go version. Install Go from your package manager or https://go.dev/dl/, put \`go\` on PATH,"
    echo "and run uninstall.sh again. Nothing was removed from $PROJECT_ROOT."
    exit 1
  fi
done
echo ""

# Build removal list
echo "The following will be removed:"
echo ""

DIRS_TO_REMOVE=()
FILES_TO_REMOVE=()
KEPT_EDITED=""
KEPT_TUNED=""
KEPT_IGNORE=false

# -- Skills --
if [ -d "$PROJECT_ROOT/.claude/skills/ai-dlc-setup" ]; then
  DIRS_TO_REMOVE+=(".claude/skills/ai-dlc-setup/")
fi
if [ -d "$PROJECT_ROOT/.claude/skills/ai-dlc-update" ]; then
  DIRS_TO_REMOVE+=(".claude/skills/ai-dlc-update/")
fi

# -- Team roles (all AI/DLC role files; team-roles/ is ai-dlc-owned) --
if [ -d "$PROJECT_ROOT/.claude/team-roles" ]; then
  for role_file in "$PROJECT_ROOT/.claude/team-roles/"*.md; do
    [ -f "$role_file" ] || continue
    FILES_TO_REMOVE+=(".claude/team-roles/${role_file##*/}")
  done
fi
if [ -d "$PROJECT_ROOT/.claude/team-roles/appendix" ]; then
  for appendix_file in "$PROJECT_ROOT/.claude/team-roles/appendix/"*.md; do
    [ -f "$appendix_file" ] || continue
    FILES_TO_REMOVE+=(".claude/team-roles/appendix/${appendix_file##*/}")
  done
fi

# -- Hooks (the `ai-dlc-` prefix is the boundary) --
# `.claude/hooks/` is shared: a consumer may keep its own hooks beside ours, and
# core-manifest.md claims only `hooks/ai-dlc-*.sh` for that reason. Remove by prefix and
# never the directory. The prefix, not the set core ships today, so a hook an older install
# copied and core has since retired goes too. A hook left behind stays REGISTERED unless the
# settings.json un-merge below also runs, and a registered hook whose file is gone errors on
# every event it is wired to.
if [ -d "$PROJECT_ROOT/.claude/hooks" ]; then
  for hook_file in "$PROJECT_ROOT/.claude/hooks/"ai-dlc-*.sh; do
    [ -f "$hook_file" ] || continue
    FILES_TO_REMOVE+=(".claude/hooks/${hook_file##*/}")
  done
fi

# -- Rule files (the `ai-dlc-` prefix is the boundary, as it is for the hooks above) --
# `.claude/rules/` is NOT ai-dlc-owned the way team-roles/ is: Claude Code reads every
# `.md` there, so a consumer's own authoring rules live alongside ours. Remove by prefix
# and never the directory. Leaving one behind is worse than never shipping it -- an
# unconditional rule keeps loading into EVERY session of a repo that no longer has AI/DLC
# installed, and nothing in that tree would explain where the text came from.
if [ -d "$PROJECT_ROOT/.claude/rules" ]; then
  for rule_file in "$PROJECT_ROOT/.claude/rules/"ai-dlc-*.md; do
    [ -f "$rule_file" ] || continue
    FILES_TO_REMOVE+=(".claude/rules/${rule_file##*/}")
  done
fi

# -- Unprefixed core files in shared directories: DERIVED from core/, by basename --
# core/rules/ ships at least one rule WITHOUT the prefix, and core/schemas/ and
# core/session-driver/ carry no naming boundary at all, so no prefix loop can name them.
# install.sh copies each directory's whole glob; the same glob, read from the checkout this
# script runs in, names exactly what install wrote. Only a file core ships by that basename
# is removed, so a consumer's own schema or rule beside ours is never touched. An uninstall
# run from a NEWER checkout than the one installed leaves behind a file the old version
# shipped and the new one dropped -- residue, the safe direction.
#
# A NAME IS NOT PROOF OF AUTHORSHIP. A file whose BYTES differ from core's copy was edited
# after install, or is the consumer's own under a name core also ships, so it is kept and
# listed rather than removed. A byte-identical file is core's, so it goes.
if [ ! -d "$AI_DLC_ROOT/core" ]; then
  echo "  WARNING: $AI_DLC_ROOT/core is absent, so .claude/schemas/, .claude/session-driver/"
  echo "    and unprefixed .claude/rules/ files cannot be derived and are left in place."
fi
for pair in "rules:md" "schemas:json" "session-driver:sh"; do
  sub="${pair%%:*}"; ext="${pair##*:}"
  for core_file in "$AI_DLC_ROOT/core/$sub/"*."$ext"; do
    [ -f "$core_file" ] || continue
    name="${core_file##*/}"
    case "$sub:$name" in rules:ai-dlc-*) continue ;; esac   # the prefix loop above has it
    [ -f "$PROJECT_ROOT/.claude/$sub/$name" ] || continue
    if cmp -s "$core_file" "$PROJECT_ROOT/.claude/$sub/$name"; then
      FILES_TO_REMOVE+=(".claude/$sub/$name")
    else
      KEPT_EDITED="$KEPT_EDITED .claude/$sub/$name"
    fi
  done
done

# -- Version stamp --
if [ -f "$PROJECT_ROOT/.claude/.ai-dlc-version" ]; then
  FILES_TO_REMOVE+=(".claude/.ai-dlc-version")
fi

# -- Generated agent definitions --
# `sync agents` writes one `.claude/agents/<role>.md` per pinned role and starts a line of each with its marker.
# Only a file carrying that marker is ours; a consumer's own agent definition is left alone. The marker is ASKED of
# the verb rather than restated here, so the two cannot drift. If it does not come, no agent file is removed and the
# uninstall says so: an empty marker would match every file.
if [ -d "$PROJECT_ROOT/.claude/agents" ]; then
  AGENT_GEN_PREFIX="$(ai_dlc_go ai-dlc sync agents --prefix)" || AGENT_GEN_PREFIX=""
  if [ -z "$AGENT_GEN_PREFIX" ]; then
    echo "  WARNING: the marker of generated agent definitions could not be read (see above),"
    echo "    so no .claude/agents/ file is removed. Delete generated role definitions by hand."
  else
    for agent_file in "$PROJECT_ROOT/.claude/agents/"*.md; do
      [ -f "$agent_file" ] || continue
      AGENT_GEN_PREFIX="$AGENT_GEN_PREFIX" awk 'index($0, ENVIRON["AGENT_GEN_PREFIX"]) == 1 { f = 1; exit }
        END { exit !f }' "$agent_file" || continue
      FILES_TO_REMOVE+=(".claude/agents/${agent_file##*/}")
    done
  fi
fi

# -- Templates installed to root --
for file in CLAUDE.md QUICKSTART.md; do
  if [ -f "$PROJECT_ROOT/$file" ]; then
    FILES_TO_REMOVE+=("$file")
  fi
done

# -- Docs installed by AI/DLC --
if [ -f "$PROJECT_ROOT/docs/coding-conventions.md" ]; then
  FILES_TO_REMOVE+=("docs/coding-conventions.md")
fi
if [ -f "$PROJECT_ROOT/docs/ai-dlc-feedback.md" ]; then
  FILES_TO_REMOVE+=("docs/ai-dlc-feedback.md")
fi
# The on-demand operations protocol is consumer-owned: removed only while it is byte-identical
# to the unfilled template install.sh scaffolds; a filled or pre-existing file is kept.
if [ -f "$PROJECT_ROOT/docs/operator-runbooks/deploy-protocol.md" ]; then
  if cmp -s "$AI_DLC_ROOT/templates/deploy-protocol.md.template" "$PROJECT_ROOT/docs/operator-runbooks/deploy-protocol.md"; then
    FILES_TO_REMOVE+=("docs/operator-runbooks/deploy-protocol.md")
  else
    KEPT_EDITED="$KEPT_EDITED docs/operator-runbooks/deploy-protocol.md"
  fi
fi
if [ -d "$PROJECT_ROOT/docs/ai-dlc-patterns" ]; then
  DIRS_TO_REMOVE+=("docs/ai-dlc-patterns/")
fi

# -- Template backup files (created when install.sh finds existing files) --
for file in docs/ai-dlc-CLAUDE.md.template docs/ai-dlc-QUICKSTART.md.template docs/ai-dlc-coding-conventions.md.template; do
  if [ -f "$PROJECT_ROOT/$file" ]; then
    FILES_TO_REMOVE+=("$file")
  fi
done

# -- Escalations file (whatever it holds; the listing below names it) --
if [ -f "$PROJECT_ROOT/docs/escalations/pending.md" ]; then
  FILES_TO_REMOVE+=("docs/escalations/pending.md")
fi

# -- Scripts installed by AI/DLC --
# The whole directory, because the whole directory is ours -- that is the point of
# scripts/ai-dlc/, and what core-manifest.md's `scripts/ai-dlc/*` entry claims. A directory needs no list.
if [ -d "$PROJECT_ROOT/scripts/ai-dlc" ]; then
  DIRS_TO_REMOVE+=("scripts/ai-dlc")
fi

# -- CI workflows installed by AI/DLC --
for wf in validate-retro-compliance.yml validate-ci-gates.yml; do
  if [ -f "$PROJECT_ROOT/.github/workflows/$wf" ]; then
    FILES_TO_REMOVE+=(".github/workflows/$wf")
  fi
done

# -- Local pre-push gate installed by AI/DLC --
# Paired with install.sh's copy. Note we remove the FILE but never touch
# `core.hooksPath`: the operator set that, not us, and they may point it at hooks of
# their own.
if [ -f "$PROJECT_ROOT/.githooks/pre-push" ]; then
  FILES_TO_REMOVE+=(".githooks/pre-push")
fi

# The skill itself goes only once the originals are back, so an uninstall that stops before that can be run again.
if [ -d "$PROJECT_ROOT/.claude/skills/ai-dlc" ]; then
  DIRS_TO_REMOVE+=(".claude/skills/ai-dlc/")
fi

# Print what we found
for dir in "${DIRS_TO_REMOVE[@]}"; do
  echo "  [dir]  $dir"
done
for file in "${FILES_TO_REMOVE[@]}"; do
  echo "  [file] $file"
done

echo ""
echo "The following will NOT be removed:"
echo "  _bmad/                    (BMAD Method — uninstall separately)"
echo "  _bmad-output/             (your planning/implementation artifacts)"
echo "  docs/reviews/             (your code review output)"
echo "  docs/retro/               (your retrospectives)"
echo "  docs/escalations/         (directory preserved, pending.md removed)"
echo ""

# Confirm
if [ "$FORCE" != true ]; then
  read -p "Proceed with uninstall? [y/N] " confirm
  if [ "$confirm" != "y" ] && [ "$confirm" != "Y" ]; then
    echo "Aborted."
    exit 0
  fi
fi

echo ""
echo "Removing AI/DLC components..."

# Remove the managed transient-state block from the consumer's .gitignore.
#
# RUNS BEFORE ANY FILE IS REMOVED: its markers come from .claude/schemas/, which the file
# loop below now deletes. Placed after that loop, it would find the schema gone and fall to
# the NOTE branch on every uninstall, leaving the block behind while reporting success.
#
# CUT BY MARKER PAIR, never by matching the rules themselves. A consumer may legitimately have
# written its own rule for one of these paths before installing -- the reference consumer had
# four of them, hand-added -- and a removal keyed on the patterns would delete those too. The
# markers bound exactly what install.sh wrote.
#
# THE MARKERS ARE READ FROM THE INSTALLED SCHEMA, NOT RESTATED HERE. A second copy of the two
# strings is a second thing to drift, and the failure is silent: a stale marker in this file
# leaves the block behind while the uninstall reports success. If the schema is already gone,
# say so rather than guessing.
UNINSTALL_STATE_SCHEMA="$PROJECT_ROOT/.claude/schemas/pipeline-state-paths.json"
CONSUMER_GITIGNORE="$PROJECT_ROOT/.gitignore"
if [ -f "$CONSUMER_GITIGNORE" ]; then
  if [ -r "$CONSUMER_GITIGNORE" ] && [ -f "$UNINSTALL_STATE_SCHEMA" ] && command -v jq >/dev/null 2>&1; then
    UIG_BEGIN="$(jq -r '.block_begin' "$UNINSTALL_STATE_SCHEMA")"
    UIG_END="$(jq -r '.block_end' "$UNINSTALL_STATE_SCHEMA")"
    if grep -qxF -- "$UIG_BEGIN" "$CONSUMER_GITIGNORE"; then
      # Only a closed block is cut. After a begin line with no end line, or with a second begin line before it, what
      # is ours cannot be told from what the project wrote, and the file stays as it is. So does a file that holds a
      # NUL, which awk would cut lines at. The file is written through its own name: a link stays one, a mode stays.
      ig_new="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-uninstall.XXXXXX")" || ig_new=""
      if [ -z "$ig_new" ]; then
        KEPT_IGNORE=true
        echo "  WARNING: no temporary file could be made, so .gitignore was left as it is, with the AI/DLC block in it."
      elif LC_ALL=C tr -d '\000' < "$CONSUMER_GITIGNORE" | cmp -s - "$CONSUMER_GITIGNORE" && awk -v b="$UIG_BEGIN" -v e="$UIG_END" '
        $0 == b { if (skip) exit 1; skip = 1; next }
        skip && $0 == e { skip = 0; next }
        !skip { print }
        END { if (skip) exit 1 }
      ' "$CONSUMER_GITIGNORE" > "$ig_new"; then
        if cat "$ig_new" > "$CONSUMER_GITIGNORE"; then
          rm -f "$ig_new"
          echo "  Removed AI/DLC transient-state block from .gitignore"
        else
          echo "  WARNING: .gitignore could not be written (see above). What it should hold is in $ig_new"
          KEPT_IGNORE=true
        fi
      else
        rm -f "$ig_new"
        KEPT_IGNORE=true
        echo "  WARNING: the AI/DLC block in .gitignore is not closed, or the file holds a NUL byte, so .gitignore was left"
        echo "    as it is. Delete our lines by hand. The block starts at the first of these lines and should end at the second:"
        echo "      $UIG_BEGIN"
        echo "      $UIG_END"
      fi
    fi
  else
    echo "  NOTE: the markers of the managed .gitignore block could not be read (.claude/schemas/pipeline-state-paths.json"
    echo "    is absent, .gitignore cannot be read, or jq is not on PATH), so the block (if present) was left in place. Delete the lines between"
    echo "    the AI/DLC transient pipeline state markers by hand."
  fi
fi

# Un-merge .claude/settings.json: remove exactly what install.sh merged in, nothing else.
#
# RUNS BEFORE the archive restore below, which deletes docs/pre-ai-dlc/ -- the only record of
# what the consumer's settings.json held before AI/DLC touched it.
#
# WHAT IS OURS IS THE VERB'S TO SAY, so install and uninstall cannot disagree about it. It strips every command that
# names a hook of ours, removes a model, a role or another template value only while it still equals the template's
# and the settings from before the first install (the oldest archive) lacked it, and removes the file when nothing
# the consumer wrote remains and the install created it. A tuned entry -- a role pinned to another model, say -- is
# consumer data: it is KEPT, and the verb prints `kept=<name>` for each, one a line, for the closing listing.
# `removed=yes` or `=no` says whether the file itself went. The lines are read whole: a name can hold a blank.
SETTINGS_FILE="$PROJECT_ROOT/.claude/settings.json"
if [ -f "$SETTINGS_FILE" ]; then
  um_rc=0
  UM_OUT="$(ai_dlc_go ai-dlc-update settings unmerge --settings "$PROJECT_PHYS/.claude/settings.json" \
    --template "$AI_DLC_ROOT_PHYS/templates/settings.json.template")" || um_rc=$?
  UM_REMOVED="$(printf '%s\n' "$UM_OUT" | sed -n 's/^removed=//p')"
  case "$um_rc:$UM_REMOVED" in
    0:yes) echo "  settings.json held only what install.sh wrote; removed it" ;;
    0:no)
      KEPT_TUNED="$(printf '%s\n' "$UM_OUT" | sed -n 's/^kept=//p')"
      echo "  Un-merged AI/DLC hooks and config from .claude/settings.json (your own entries kept)" ;;
    *)
      [ -z "$UM_OUT" ] || printf '%s\n' "$UM_OUT" | sed 's/^/  /'
      echo "  WARNING: .claude/settings.json was NOT un-merged (exit $um_rc, see above). Its AI/DLC hook"
      echo "    registrations now point at removed files; delete every command naming"
      echo "    .claude/hooks/ai-dlc-*.sh by hand, and each block that this leaves empty." ;;
  esac
fi

# Remove files
for file in "${FILES_TO_REMOVE[@]}"; do
  rm -f "$PROJECT_ROOT/$file"
  echo "  Removed $file"
done

# Remove directories
for dir in "${DIRS_TO_REMOVE[@]}"; do
  [ "$dir" != .claude/skills/ai-dlc/ ] || continue
  rm -rf "$PROJECT_ROOT/$dir"
  echo "  Removed $dir"
done

# Give the project's originals back from the archives, then remove the archives or keep them.
#
# THE ORIGINALS ARE IN THE NEWEST ARCHIVE TAKEN WHILE AI/DLC WAS NOT THERE. Every install archives what it finds, so an
# install over an existing one archives OUR CLAUDE.md. Such an archive holds our SKILL.md as well, and nothing is given
# back from it. Install changes no file of the project before it writes SKILL.md, so one that stopped part way is known
# by it too. Where SKILL.md was taken out by hand and other files of ours were not, a file with the bytes this
# distribution ships is passed over for the one in the archive before.
#
# THE ARCHIVES GO ONLY WHEN EVERY FILE IN THEM IS IN THE PROJECT, AT ITS PLACE, WITH THE SAME BYTES. Otherwise one may
# be the only place of something the project's people wrote, and all are kept together under a name no later install or
# uninstall reads as its own.
RESTORED=false
KEPT_ARCHIVE=""
ARCHIVE_BASE="$PROJECT_PHYS/docs/pre-ai-dlc"
# archive_place <name in an archive>: sets PLACE, where that file belongs in the project.
archive_place() {
  case "$1" in
    _divergence/*) PLACE="${1#_divergence/}" ;;
    coding-conventions.md | coding-conventions.md.ai-dlc-link) PLACE="docs/$1" ;;
    architect.md | code-reviewer.md | dev.md | pm.md | qa.md) PLACE=".claude/team-roles/$1" ;; # an old layout
    *) PLACE="$1" ;;
  esac
}
# is_shipped <file> <its place>: true when it has the bytes this distribution installs there.
is_shipped() {
  local ship
  case "$2" in
    CLAUDE.md | QUICKSTART.md) ship="templates/$2.template" ;;
    docs/coding-conventions.md) ship="templates/coding-conventions.md.template" ;;
    docs/ai-dlc-patterns/*) ship="patterns/${2##*/}" ;;
    .githooks/pre-push) ship="core/git-hooks/pre-push" ;;
    .github/workflows/*) ship="core/ci-templates/${2##*/}" ;;
    *) ship="core/${2#.claude/}" ;;
  esac
  cmp -s "$1" "$AI_DLC_ROOT/$ship"
}
# restore_original <name in an archive>: a file that was a link comes back as that link. Nothing is written over. An
# archive that lacks the file ends the search: the project had none then.
restore_original() {
  local i from to
  archive_place "$1"; to="$PROJECT_PHYS/$PLACE"
  if [ -e "$to" ] || [ -L "$to" ]; then return 0; fi
  for ((i = ${#originals[@]} - 1; i >= 0; i--)); do
    from="${originals[$i]}/$1"
    if [ -L "$from.ai-dlc-link" ]; then
      mkdir -p "$(dirname "$to")"
      ln -s "$(readlink "$from.ai-dlc-link")" "$to"
    elif [ ! -f "$from" ]; then
      return 0
    elif is_shipped "$from" "$PLACE"; then
      continue
    else
      mkdir -p "$(dirname "$to")"
      cp "$from" "$to"
    fi
    echo "  Restored $PLACE (from ${originals[$i]#"$PROJECT_PHYS"/})"
    RESTORED=true
    return 0
  done
}
# archives_are_back: true when the project has every file of every archive. It counts the files it has compared, in this
# shell, against the number find listed; anything short of that is false.
archives_are_back() {
  local list held there total same=0
  list="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-uninstall.XXXXXX")" || return 1
  if ! find "$ARCHIVE_BASE" ! -type d -print0 > "$list"; then rm -f "$list"; return 1; fi
  total="$(LC_ALL=C tr -dc '\000' < "$list" | wc -c | tr -d ' ')"
  while IFS= read -r -d '' held; do
    there="${held#"$ARCHIVE_BASE"/}"
    case "$there" in [0-9]*-[0-9]*/*) there="${there#*/}" ;; esac
    archive_place "$there"; there="$PROJECT_PHYS/$PLACE"
    case "$held" in
      *.ai-dlc-link) [ -L "${there%.ai-dlc-link}" ] && [ "$(readlink "$held")" = "$(readlink "${there%.ai-dlc-link}")" ] || break ;;
      *) [ -f "$held" ] && [ -f "$there" ] && cmp -s "$held" "$there" || break ;;
    esac
    same=$((same + 1))
  done < "$list"
  rm -f "$list"
  [ "$same" -gt 0 ] && [ "$same" = "$total" ]
}
if [ -d "$ARCHIVE_BASE" ]; then
  echo ""
  echo "Restoring archived originals..."
  # The names are times, so the glob gives the newest last. The base itself is the layout of the first releases.
  originals=("$ARCHIVE_BASE")
  for archive in "$ARCHIVE_BASE"/*/; do
    archive="${archive%/}"
    if [ -d "$archive" ] && [ ! -e "$archive/_divergence/.claude/skills/ai-dlc/SKILL.md" ]; then originals+=("$archive"); fi
  done
  newest="${originals[${#originals[@]} - 1]}"
  for name in CLAUDE.md QUICKSTART.md coding-conventions.md architect.md code-reviewer.md dev.md pm.md qa.md _divergence/.githooks/pre-push; do
    restore_original "$name"
  done
  for dir in .claude/team-roles .claude/team-roles/appendix .claude/rules .claude/schemas .claude/session-driver .github/workflows docs/ai-dlc-patterns; do
    for name in "$newest/_divergence/$dir/"*; do
      if [ ! -f "$name" ] && [ ! -L "$name" ]; then continue; fi
      name="${name#"$newest"/}"
      case "$name" in _divergence/.claude/rules/ai-dlc-*) continue ;; esac # ours by its prefix, of whatever release
      restore_original "${name%.ai-dlc-link}"
    done
  done
fi
if [ -d "$PROJECT_ROOT/.claude/skills/ai-dlc" ]; then
  rm -rf "$PROJECT_ROOT/.claude/skills/ai-dlc"
  echo "  Removed .claude/skills/ai-dlc/"
fi
if [ -d "$ARCHIVE_BASE" ]; then
  if archives_are_back; then
    rm -rf "$ARCHIVE_BASE"
    echo "  Removed docs/pre-ai-dlc/ archive directory (every file in it is back in its place)"
  else
    KEPT_ARCHIVE="docs/pre-ai-dlc-kept-$(date +%Y%m%d-%H%M%S)"
    while [ -e "$PROJECT_ROOT/$KEPT_ARCHIVE" ]; do sleep 1; KEPT_ARCHIVE="docs/pre-ai-dlc-kept-$(date +%Y%m%d-%H%M%S)"; done
    mv "$ARCHIVE_BASE" "$PROJECT_ROOT/$KEPT_ARCHIVE"
    echo "  Kept the archives in $KEPT_ARCHIVE/"
  fi
fi

# Clean up empty directories (don't remove if they still have content)
# Children before parents: `.claude` can only go once every subdirectory above it has.
for dir in .claude/skills .claude/team-roles/appendix .claude/team-roles .claude/hooks .claude/rules .claude/schemas .claude/session-driver .claude/agents .claude .githooks docs/escalations docs; do
  if [ -d "$PROJECT_ROOT/$dir" ] && [ -z "$(ls -A "$PROJECT_ROOT/$dir")" ]; then
    rmdir "$PROJECT_ROOT/$dir"
    echo "  Removed empty directory $dir/"
  fi
done

echo ""
echo "Uninstall complete."
echo ""
if [ "$RESTORED" = true ]; then
  echo "Restored original files from pre-ai-dlc archive."
fi
echo "Preserved:"
echo "  - _bmad-output/ (your planning artifacts)"
echo "  - docs/reviews/ (your code review output)"
echo "  - docs/retro/ (your retrospectives)"
echo "  - Any non-AI/DLC files in .claude/"
if [ -d "$PROJECT_ROOT/tests/fixtures" ]; then
  echo "  - $PROJECT_PHYS/tests/fixtures (tests an older AI/DLC installed may remain there; delete those by hand)"
fi
if [ -n "$KEPT_ARCHIVE" ]; then
  echo "  - $PROJECT_PHYS/$KEPT_ARCHIVE (what earlier installs replaced, your own edits included; delete it when you"
  echo "    need nothing from it)"
fi
if [ -d "$PROJECT_ROOT/.claude/agents-replaced" ]; then
  echo "  - $PROJECT_PHYS/.claude/agents-replaced (your own agent files that AI/DLC's role definitions replaced; move back"
  echo "    to .claude/agents/ what you want in use):"
  for k in "$PROJECT_ROOT/.claude/agents-replaced/"*.md; do [ ! -f "$k" ] || echo "      ${k##*/}"; done
fi
if [ "$KEPT_IGNORE" = true ]; then
  echo "  - .gitignore, which may still hold the AI/DLC block (see above)"
fi
if [ -n "$KEPT_TUNED" ]; then
  echo "  - Consumer-tuned AI/DLC configuration left in place in .claude/settings.json"
  echo "    (it differs from what install.sh wrote, or predates the install):"
  printf '%s\n' "$KEPT_TUNED" | sed 's/^/      /'
fi
if [ -n "${KEPT_EDITED// /}" ]; then
  echo "  - Files that share a name with an AI/DLC file but differ from it (edited after"
  echo "    install, or your own), left in place:"
  for k in $KEPT_EDITED; do echo "      $k"; done
fi
echo ""
echo "To also remove BMAD Method: rm -rf _bmad/"
echo "To remove planning artifacts: rm -rf _bmad-output/"
}
# Executed, it runs; sourced, it has defined ai_dlc_uninstall_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ai_dlc_uninstall_main "$@"
