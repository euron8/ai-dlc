#!/bin/bash
# AI/DLC Installation Script
# Copies core files into a target project and generates config scaffolding

# The whole program is ai_dlc_install_main, so bash has read all of it before its first line runs.
ai_dlc_install_main() {
set -e
unset CDPATH # with it, `cd <relative project>` can go to another directory, and prints it
# What git exported is dropped: from inside a hook it points git and the verbs at the calling repository. The names are
# base.GitVars, in its order (TestGitVarsAreDropped).
unset GIT_DIR GIT_REFERENCE_BACKEND GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_PREFIX GIT_NAMESPACE \
  GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_IMPLICIT_WORK_TREE GIT_GRAFT_FILE GIT_SHALLOW_FILE \
  GIT_REPLACE_REF_BASE GIT_LITERAL_PATHSPECS GIT_GLOB_PATHSPECS GIT_NOGLOB_PATHSPECS GIT_ICASE_PATHSPECS

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
PROJECT_ROOT="${1:-.}"
AI_DLC_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Read upstream version (semver source of truth)
if [ -f "$AI_DLC_ROOT/VERSION" ]; then
  AI_DLC_VERSION="$(tr -d '[:space:]' < "$AI_DLC_ROOT/VERSION")"
else
  AI_DLC_VERSION="unknown"
fi

ai_dlc_src_git() { git -C "$AI_DLC_ROOT" "$@"; }

# Capture upstream commit sha if installer is running from a git checkout
if ai_dlc_src_git rev-parse --short HEAD >/dev/null 2>&1; then
  AI_DLC_COMMIT="$(ai_dlc_src_git rev-parse --short HEAD)"
  if ! ai_dlc_src_git diff-index --quiet HEAD -- 2>/dev/null; then
    AI_DLC_COMMIT="${AI_DLC_COMMIT}-dirty"
  fi
else
  AI_DLC_COMMIT="unknown"
fi

INSTALL_TIMESTAMP="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "AI/DLC Installer"
echo "================"
echo "Version: $AI_DLC_VERSION ($AI_DLC_COMMIT)"
echo "Target project: $PROJECT_ROOT"
echo ""

# Verify target exists
if [ ! -d "$PROJECT_ROOT" ]; then
  echo "Error: Target directory $PROJECT_ROOT does not exist"
  exit 1
fi

# Verify BMAD is installed
if [ ! -d "$PROJECT_ROOT/_bmad" ]; then
  echo "Warning: BMAD Method not detected in target project."
  echo "AI/DLC requires BMAD Method v6.11.0 or later (npx bmad-method install)."
  echo "Install BMAD first, then re-run this script."
  exit 1
fi

# The source must be a git work tree whose top level IS this distribution (BL-892).
#
# WHAT SHIPS IS READ FROM THE INDEX, NOT FROM THE DIRECTORY. A directory copy carries whatever
# happens to sit beside the tracked files -- an editor swap file, a built program, a scratch log --
# into a real project, silently. This check runs before anything is written, so a refusal leaves the
# target untouched. The documented install runs from a clone of the distribution. A tarball or
# `git archive` extraction has no index to read, and it is REFUSED here rather than falling back to a
# directory copy. THE TOP-LEVEL COMPARISON IS LOAD-BEARING. A copy extracted inside some other
# repository answers `rev-parse` with rc 0 and an `ls-files` with nothing in it, which would ship
# nothing and print no error. Both sides are physical paths, because `/tmp` and
# `/var/folders` are symlinks on macOS and `rev-parse --show-toplevel` resolves them.
AI_DLC_ROOT_PHYS="$(cd "$AI_DLC_ROOT" && pwd -P)"
ai_dlc_src_top="$(ai_dlc_src_git rev-parse --show-toplevel 2>/dev/null)" || ai_dlc_src_top=""
[ -n "$ai_dlc_src_top" ] && ai_dlc_src_top="$(cd "$ai_dlc_src_top" 2>/dev/null && pwd -P)"
if [ -z "$ai_dlc_src_top" ] || [ "$ai_dlc_src_top" != "$AI_DLC_ROOT_PHYS" ]; then
  echo "Error: $AI_DLC_ROOT is not a git work tree of its own, so install.sh cannot tell which"
  echo "files the distribution ships. Install from a clone of the distribution"
  echo "(git clone ...), not from a tarball, an archive or a copied directory."
  echo "Nothing was written to $PROJECT_ROOT."
  exit 1
fi

# A distribution inside the directory this install replaces would move itself away while it runs.
PROJECT_PHYS="$(cd "$PROJECT_ROOT" && pwd -P)"
up="$AI_DLC_ROOT_PHYS" # asked of the disk, not compared as text: a path can be spelled in more than one way
while [ "$up" != / ] && ! [ "$up" -ef "$PROJECT_PHYS/scripts/ai-dlc" ]; do up="$(dirname "$up")"; done
if [ "$up" != / ]; then
  echo "Error: this distribution is in $PROJECT_PHYS/scripts/ai-dlc, the directory the installed scripts go to."
  echo "Move the clone out of the project and run install.sh from there. Nothing was written to $PROJECT_ROOT."
  exit 1
fi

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

# Go, checked before anything is written. `ai-dlc` and `ai-dlc-update` do part of the install below, and both are
# built from this distribution's source on first use. Asking each for its verbs finds Go, holds its version against
# go.mod and builds the program, so no version is restated here; the launcher prints the reason when one cannot run.
#
# EVERY VERB RUNS FROM THIS DISTRIBUTION'S ENTRY FILE, ON THE PROJECT: AI_DLC_PROJECT_ROOT names it, and a file
# argument is absolute. Without the first, a verb would take the distribution for the project. What git exported is
# scrubbed as above.
ai_dlc_go() {
  ( export AI_DLC_PROJECT_ROOT="$PROJECT_PHYS"
    ai_dlc_prog="$1"; shift
    exec "$AI_DLC_ROOT_PHYS/core/scripts/go/$ai_dlc_prog" "$@" )
}
echo "Checking Go (the first run builds two programs)..."
for go_prog in ai-dlc ai-dlc-update; do
  if ! ai_dlc_go "$go_prog" verbs > /dev/null; then
    echo "Error: the program $go_prog cannot run (see above). AI/DLC needs git and Go; core/scripts/go/go.mod"
    echo "names the Go version. Install Go from your package manager or https://go.dev/dl/, put \`go\` on PATH,"
    echo "and run install.sh again. Nothing was written to $PROJECT_ROOT."
    exit 1
  fi
done
AI_DLC_LS="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-install.XXXXXX")"
trap 'rm -f "$AI_DLC_LS"' EXIT

# Create directories
echo "Creating directories..."
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/steps"
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc-setup"
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc-update"
mkdir -p "$PROJECT_ROOT/.claude/team-roles"
mkdir -p "$PROJECT_ROOT/docs"
mkdir -p "$PROJECT_ROOT/docs/ai-dlc-patterns"
mkdir -p "$PROJECT_ROOT/docs/escalations"
mkdir -p "$PROJECT_ROOT/docs/reviews"
mkdir -p "$PROJECT_ROOT/docs/retro"
mkdir -p "$PROJECT_ROOT/_bmad-output/implementation-artifacts"
# NO stories/ DIRECTORY IS SCAFFOLDED, and its absence is the correct state rather than an
# omission. Under artifact-path-grammar.md the corpus lives at `planning-artifacts/s<N>/stories/`,
# so there is no sprint-independent directory to create — and creating one for a guessed sprint
# would scaffold a home the pipeline then has to be told to ignore. The step that writes the first
# story creates it. Check 6 reports an empty corpus as a SKIP, which is what a project before its
# first story is.
mkdir -p "$PROJECT_ROOT/_bmad-output/planning-artifacts"

# Archive existing files that AI/DLC will replace, BEFORE any overwrite.
# Each install gets a timestamped archive so previous backups aren't clobbered.
#
# Two archive layouts within docs/pre-ai-dlc/$ARCHIVE_TS/:
#   - Flat (archive root): files that /ai-dlc-setup Step 0 reads for
#     project-specific config absorption — CLAUDE.md, QUICKSTART.md,
#     coding-conventions.md, team role files.
#   - _divergence/ (mirrors project-relative paths): files that Step 0 does
#     NOT read but that the export tool needs to diff against installed
#     upstream — skill files, step files, setup skill, pattern files.
#     Preserving directory structure lets the export tool walk the tree
#     with `diff -r`.
ARCHIVED=false
ARCHIVE_TS="$(date +%Y%m%d-%H%M%S)"
# Two installs in one second would share an archive, and the second would lay its files over the first's.
while [ -e "$PROJECT_ROOT/docs/pre-ai-dlc/$ARCHIVE_TS" ]; do sleep 1; ARCHIVE_TS="$(date +%Y%m%d-%H%M%S)"; done
ARCHIVE_DIR="$PROJECT_ROOT/docs/pre-ai-dlc/$ARCHIVE_TS"

_ensure_archive_root() {
  if [ "$ARCHIVED" = false ]; then
    mkdir -p "$ARCHIVE_DIR"
    echo "Archiving existing files to docs/pre-ai-dlc/$ARCHIVE_TS/..."
    ARCHIVED=true
  fi
}

# A FILE THAT IS A LINK is archived as what it reads and, beside that, as the link (<name>.ai-dlc-link). Where install
# is going to write, the link is taken away once everything is archived: a copy over it would put our text into the file
# it points at. A link under a name AI/DLC does not ship stays, and so does that of the settings, which are merged.
LINKS=()
archive_link() { # <file> <its copy in the archive>
  [ -L "$1" ] || return 0
  local rel="${1#"$PROJECT_ROOT"/}"
  [ "$rel" != .claude/settings.json ] || return 0
  ln -s "$(readlink "$1")" "$2.ai-dlc-link"
  case "$rel" in
    .claude/*) [ -e "$AI_DLC_ROOT/core/${rel#.claude/}" ] || return 0 ;;
    docs/ai-dlc-patterns/*) [ -e "$AI_DLC_ROOT/patterns/${rel##*/}" ] || return 0 ;;
  esac
  LINKS+=("$1")
}

# Flat archive — Step 0 absorption targets.
archive_if_exists() {
  local file="$1"
  local basename="$(basename "$file")"
  if [ -f "$file" ] || [ -L "$file" ]; then
    _ensure_archive_root
    [ ! -f "$file" ] || cp "$file" "$ARCHIVE_DIR/$basename"
    archive_link "$file" "$ARCHIVE_DIR/$basename"
    echo "  Archived $basename"
  fi
}

# Structured archive — preserves the project-relative path under _divergence/.
archive_tree_file() {
  local file="$1"
  local rel_path="${file#"$PROJECT_ROOT"/}"
  if [ -f "$file" ] || [ -L "$file" ]; then
    _ensure_archive_root
    local dest_dir="$ARCHIVE_DIR/_divergence/$(dirname "$rel_path")"
    mkdir -p "$dest_dir"
    [ ! -f "$file" ] || cp "$file" "$dest_dir/"
    archive_link "$file" "$dest_dir/${file##*/}"
    echo "  Archived $rel_path"
  fi
}

# Archive every file in a directory matching a glob, preserving relative path.
archive_tree_glob() {
  local dir="$1"
  local glob="$2"
  if [ -d "$dir" ]; then
    shopt -s nullglob
    for file in "$dir"/$glob; do
      archive_tree_file "$file"
    done
    shopt -u nullglob
  fi
}

# Flat archive — consumer-owned files that /ai-dlc-setup Step 0 absorbs.
archive_if_exists "$PROJECT_ROOT/CLAUDE.md"
archive_if_exists "$PROJECT_ROOT/QUICKSTART.md"
archive_if_exists "$PROJECT_ROOT/docs/coding-conventions.md"

# Structured archive — ai-dlc-owned files (reference/diff only, NOT absorbed
# by setup). Upstream is authoritative on reinstall; team roles, skills,
# steps, patterns, and hooks are reset to the installed versions and any
# consumer drift lives only under _divergence/ for historical reference.
archive_tree_file "$PROJECT_ROOT/.claude/skills/ai-dlc/SKILL.md"
archive_tree_glob "$PROJECT_ROOT/.claude/skills/ai-dlc/steps" "*.md"
archive_tree_file "$PROJECT_ROOT/.claude/skills/ai-dlc-setup/SKILL.md"
archive_tree_glob "$PROJECT_ROOT/.claude/skills/ai-dlc-update" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/skills/ai-dlc-update/reconcile" "*"
archive_tree_glob "$PROJECT_ROOT/docs/ai-dlc-patterns" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/team-roles" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/team-roles/appendix" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/hooks" "ai-dlc-*.sh"
archive_tree_glob "$PROJECT_ROOT/.claude/rules" "ai-dlc-*.md"
archive_tree_file "$PROJECT_ROOT/.claude/settings.json"
archive_tree_file "$PROJECT_ROOT/.githooks/pre-push"
# The files install writes over by their own names in directories the project may use too.
for shipped in "$AI_DLC_ROOT"/core/rules/*.md "$AI_DLC_ROOT"/core/schemas/*.json "$AI_DLC_ROOT"/core/session-driver/*.sh; do
  rel="${shipped#"$AI_DLC_ROOT"/core/}"
  case "$rel" in rules/ai-dlc-*) continue ;; esac # archived above
  archive_tree_file "$PROJECT_ROOT/.claude/$rel"
done
for wf in "$AI_DLC_ROOT"/core/ci-templates/*.yml; do
  archive_tree_file "$PROJECT_ROOT/.github/workflows/${wf##*/}"
done

if [ "$ARCHIVED" = true ]; then
  echo ""
  echo "  Originals saved to docs/pre-ai-dlc/$ARCHIVE_TS/"
  echo "  The /ai-dlc-setup wizard will absorb your project-specific"
  echo "  content from the most recent archive during configuration."
  echo ""
fi

# Nothing of the project's has been changed up to here. SKILL.md is the first file written: uninstall knows by it that
# an install had begun.
[ "${#LINKS[@]}" -eq 0 ] || rm "${LINKS[@]}"
# Copy core skill files (always overwrite with AI/DLC versions)
echo "Installing AI/DLC skill..."
cp "$SCRIPT_DIR/../core/skills/ai-dlc/SKILL.md" "$PROJECT_ROOT/.claude/skills/ai-dlc/"
cp "$SCRIPT_DIR/../core/skills/ai-dlc/steps/"*.md "$PROJECT_ROOT/.claude/skills/ai-dlc/steps/"
# core skill docs that live at the skill root (not under steps/).
# core-manifest.md is the authoritative core file set: the gate-validation
# Core-layer immutability check, the protected-path-editor role, and the
# edit-time core guard all READ it from the consumer, so it must
# be present. It is upstream-owned and overwrite-on-pull like the rest.
# enforcement-map.yaml is in this list because gate adjudication DERIVES the escalated
# check set from it and refuses when it is absent.
# THE LIST IS HAND-WRITTEN: a new flat file under core/skills/ai-dlc/ is added here, or it reaches no project.
for doc in escalations.md rule-authoring.md artifact-path-grammar.md core-manifest.md enforcement-map.yaml layer-contract.yaml postcompact-digest.md; do
  [ -f "$SCRIPT_DIR/../core/skills/ai-dlc/$doc" ] && \
    cp "$SCRIPT_DIR/../core/skills/ai-dlc/$doc" "$PROJECT_ROOT/.claude/skills/ai-dlc/"
done
# Skill templates cited by step files with a skill-root-relative path
# (retro.md's finding-class table). These were once kept in a dev-repo directory
# outside core/ that nothing copied (since deleted), so retro.md pointed at a file
# no consumer had. A reader that cannot resolve the pointer applies no finding-class at all
# and nothing reports it -- the same shape as a check whose PASS is identical to
# its never having run.
#
# Upstream-owned and overwrite-on-pull like the rest of core, NOT an additive
# scaffold like extensions/ and overrides/. They sit under core/skills/ai-dlc/,
# so an update already scans them for unregistered edits (at skill
# granularity): a consumer that adds its own domain finding-classes in place is
# reported and routed to an extensions/ entry, which is Rule 27 working. The
# reference consumer HAS such a copy today, drifted and unmanaged, precisely
# because nothing shipped or tracked this file.
if [ -d "$SCRIPT_DIR/../core/skills/ai-dlc/templates" ]; then
  mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/templates"
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/"*.md \
     "$SCRIPT_DIR/../core/skills/ai-dlc/templates/"*.txt \
     "$PROJECT_ROOT/.claude/skills/ai-dlc/templates/" 2>/dev/null || true
fi
# Rule bodies: the full text of the six phase-bound rules whose SKILL.md stubs
# carry a READ AND FOLLOW pointer. Shipped whole like steps/; guarded glob like
# templates/ above. The name deviates from the plan's `rules/` because the
# core-manifest.md prefix table reserves `rules/` for `.claude/rules/`.
if [ -d "$SCRIPT_DIR/../core/skills/ai-dlc/rule-bodies" ]; then
  mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/rule-bodies"
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/rule-bodies/"*.md \
     "$PROJECT_ROOT/.claude/skills/ai-dlc/rule-bodies/" 2>/dev/null || true
fi

# Layered rulebook (Rule 27 / spec §7): consumer-owned extensions/ + overrides/.
# ADDITIVE — create if absent and seed the README contract; NEVER overwrite a
# consumer's populated layer (that is the whole point of the split).
echo "Installing rulebook layer scaffolds (extensions/, overrides/)..."
for layer in extensions overrides; do
  mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/$layer"
  if [ ! -f "$PROJECT_ROOT/.claude/skills/ai-dlc/$layer/README.md" ]; then
    cp "$SCRIPT_DIR/../core/skills/ai-dlc/$layer/README.md" \
       "$PROJECT_ROOT/.claude/skills/ai-dlc/$layer/"
    echo "  $layer/ scaffolded"
  else
    echo "  $layer/ preserved (consumer-owned)"
  fi
done

# The catalog crosswalk table. SCAFFOLDED ONCE, NEVER OVERWRITTEN, and the path is not
# spelled here — it is read from the `consumer_crosswalk_file:` declaration the validator
# reads, so the installer and the reader cannot drift apart.
#
# It is a separate file rather than a section of extensions/README.md because that README
# is CORE's: the distribution ships it and every pull compares a consumer's copy against
# base, so rows written there read as unregistered core drift. LC-N6 is an ERROR whose only
# compliant output used to be an unregistered edit to upstream's tree.
CROSSWALK_REL="$(sed -n 's/^consumer_crosswalk_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$CROSSWALK_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_crosswalk_file:' — cannot scaffold the crosswalk table." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$CROSSWALK_REL")"
if [ ! -f "$PROJECT_ROOT/$CROSSWALK_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/crosswalk.md" "$PROJECT_ROOT/$CROSSWALK_REL"
  echo "  $CROSSWALK_REL scaffolded"
else
  echo "  $CROSSWALK_REL preserved (consumer-owned)"
fi

# The ai-dlc machinery inventory. SCAFFOLDED ONCE, NEVER OVERWRITTEN, path read from the
# `consumer_machinery_file:` declaration rather than spelled here, for the reason the
# crosswalk above states.
MACHINERY_REL="$(sed -n 's/^consumer_machinery_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$MACHINERY_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_machinery_file:' — cannot scaffold the machinery inventory." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$MACHINERY_REL")"
if [ ! -f "$PROJECT_ROOT/$MACHINERY_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/machinery.md" "$PROJECT_ROOT/$MACHINERY_REL"
  echo "  $MACHINERY_REL scaffolded"
else
  echo "  $MACHINERY_REL preserved (consumer-owned)"
fi

# The PR-class taxonomy the post-merge trunk audit reads. Same rule as the two above:
# scaffolded once, never overwritten, path read from `consumer_pr_class_file:` rather than
# spelled here.
PRCLASS_REL="$(sed -n 's/^consumer_pr_class_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$PRCLASS_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_pr_class_file:' — cannot scaffold the PR-class taxonomy." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$PRCLASS_REL")"
if [ ! -f "$PROJECT_ROOT/$PRCLASS_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/pr-classes.md" "$PROJECT_ROOT/$PRCLASS_REL"
  echo "  $PRCLASS_REL scaffolded"
else
  echo "  $PRCLASS_REL preserved (consumer-owned)"
fi

# The derivable story-field list `sprint derive` reads. Same rule as the
# three above: scaffolded once, never overwritten, path read from the declaration.
STORYF_REL="$(sed -n 's/^consumer_story_fields_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$STORYF_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_story_fields_file:' — cannot scaffold the derivable story-field list." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$STORYF_REL")"
if [ ! -f "$PROJECT_ROOT/$STORYF_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/story-fields.md" "$PROJECT_ROOT/$STORYF_REL"
  echo "  $STORYF_REL scaffolded"
else
  echo "  $STORYF_REL preserved (consumer-owned)"
fi

# The artifact kinds and areas rule 4 of artifact-path-grammar.md reads. Same rule as the four
# above: scaffolded once, never overwritten, path read from the declaration rather than spelled
# here so the installer and the reader cannot drift apart.
ARTPATH_REL="$(sed -n 's/^consumer_artifact_paths_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$ARTPATH_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_artifact_paths_file:' — cannot scaffold the artifact kind set." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$ARTPATH_REL")"
if [ ! -f "$PROJECT_ROOT/$ARTPATH_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/artifact-paths.md" "$PROJECT_ROOT/$ARTPATH_REL"
  echo "  $ARTPATH_REL scaffolded"
else
  echo "  $ARTPATH_REL preserved (consumer-owned)"
fi

# The smoke surface the handoff-evidence check reads. Same rule as the five above:
# scaffolded once, never overwritten, path read from the declaration rather than spelled here.
SMOKES_REL="$(sed -n 's/^consumer_smoke_surface_file:[[:space:]]*//p' \
  "$SCRIPT_DIR/../core/skills/ai-dlc/layer-contract.yaml" | head -1 | sed 's/[[:space:]]*$//')"
if [ -z "$SMOKES_REL" ]; then
  echo "  ERROR: layer-contract.yaml declares no 'consumer_smoke_surface_file:' — cannot scaffold the smoke surface." >&2
  exit 1
fi
mkdir -p "$PROJECT_ROOT/$(dirname "$SMOKES_REL")"
if [ ! -f "$PROJECT_ROOT/$SMOKES_REL" ]; then
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/templates/smoke-surface.txt" "$PROJECT_ROOT/$SMOKES_REL"
  echo "  $SMOKES_REL scaffolded"
else
  echo "  $SMOKES_REL preserved (consumer-owned)"
fi

# Copy setup skill (always overwrite with AI/DLC versions)
echo "Installing setup skill..."
cp "$SCRIPT_DIR/../core/skills/ai-dlc-setup/SKILL.md" "$PROJECT_ROOT/.claude/skills/ai-dlc-setup/"

# Copy the update skill (always overwrite — upstream-owned tooling, overwrite-safe: the consumer never edits it.
# This is the SAME skill scripts/bootstrap-update-skill.sh lands additively into an already-diverged consumer that
# predates it; shipping it here means fresh installs get the distribution->consumer pull path (ai-dlc-update) from
# day one.) DERIVED from the index, never enumerated: SKILL.md sends its reader to the files beside it, and one left
# off a list would send them to nothing. An untracked file does not arrive.
echo "Installing update skill..."
ai_dlc_src_git ls-files -z -- ":(literal)core/skills/ai-dlc-update" > "$AI_DLC_LS" \
  || { echo "Error: git ls-files failed for core/skills/ai-dlc-update/"; exit 1; }
[ -s "$AI_DLC_LS" ] || { echo "Error: the distribution tracks no file of core/skills/ai-dlc-update/"; exit 1; }
# One tar pipeline, modes kept (-p). It writes each file anew, so a file that was there does not keep its old mode.
( set -o pipefail; while IFS= read -r -d '' up_path; do printf '%s\0' "${up_path#core/skills/ai-dlc-update/}"; done < "$AI_DLC_LS" \
  | tar -C "$AI_DLC_ROOT/core/skills/ai-dlc-update" -cf - --null -T - \
  | { tar -C "$PROJECT_ROOT/.claude/skills/ai-dlc-update" -xmpf - && cat >/dev/null; } ) || { echo "Error: copying core/skills/ai-dlc-update/ failed" >&2; exit 1; }
echo "  ai-dlc-update installed"

# Install team roles (always overwrite with AI/DLC versions)
echo "Installing team roles..."
# Glob over every core role file so new roles (analyst, tea, ux, sm, cis,
# protected-path-editor, and any future additions) install automatically —
# no enumerated list to drift from core/team-roles/.
for role_file in "$SCRIPT_DIR/../core/team-roles/"*.md; do
  cp "$role_file" "$PROJECT_ROOT/.claude/team-roles/"
  echo "  ${role_file##*/} installed"
done
# Role appendices: situational rule text a role file points at by path and a teammate reads on
# demand. They are not roles, so they live one level down where every flat `team-roles/*.md`
# reader (the role set, aiDlcRoles, the dispatch guard) never sees them.
for appendix_file in "$SCRIPT_DIR/../core/team-roles/appendix/"*.md; do
  [ -f "$appendix_file" ] || continue
  mkdir -p "$PROJECT_ROOT/.claude/team-roles/appendix"
  cp "$appendix_file" "$PROJECT_ROOT/.claude/team-roles/appendix/"
  echo "  appendix/${appendix_file##*/} installed"
done

# Install templates (always overwrite with AI/DLC versions)
echo "Installing templates..."
for tmpl in CLAUDE.md QUICKSTART.md; do
  cp "$SCRIPT_DIR/../templates/$tmpl.template" "$PROJECT_ROOT/$tmpl"
  echo "  $tmpl installed"
done

cp "$SCRIPT_DIR/../templates/coding-conventions.md.template" "$PROJECT_ROOT/docs/coding-conventions.md"
echo "  coding-conventions.md installed"

# The on-demand operations protocol. SCAFFOLDED ONCE, NEVER OVERWRITTEN: the consumer fills
# and owns it, and a consumer may already keep its own file at this path.
DEPLOY_PROTOCOL_REL="docs/operator-runbooks/deploy-protocol.md"
mkdir -p "$PROJECT_ROOT/docs/operator-runbooks"
if [ ! -f "$PROJECT_ROOT/$DEPLOY_PROTOCOL_REL" ]; then
  cp "$SCRIPT_DIR/../templates/deploy-protocol.md.template" "$PROJECT_ROOT/$DEPLOY_PROTOCOL_REL"
  echo "  $DEPLOY_PROTOCOL_REL scaffolded"
else
  echo "  $DEPLOY_PROTOCOL_REL preserved (consumer-owned)"
fi

# Copy pattern files for setup reference (always overwrite with AI/DLC versions)
echo "Installing patterns reference..."
cp "$SCRIPT_DIR/../patterns/"*.md "$PROJECT_ROOT/docs/ai-dlc-patterns/"
echo "  Patterns copied to docs/ai-dlc-patterns/ (reference for /ai-dlc-setup)"

# Install the hook program's entry file (always overwrite with AI/DLC versions). A hook file of ours from an older
# release is removed further down, once the settings no longer name it.
echo "Installing hooks..."
mkdir -p "$PROJECT_ROOT/.claude/hooks"
for hook_file in "$SCRIPT_DIR/../core/hooks/"*.sh; do
  cp "$hook_file" "$PROJECT_ROOT/.claude/hooks/"
  chmod +x "$PROJECT_ROOT/.claude/hooks/${hook_file##*/}"
done
echo "  hooks installed"

# Install the auto session-chaining driver (operator-run tmux launcher)
mkdir -p "$PROJECT_ROOT/.claude/session-driver"
cp "$SCRIPT_DIR/../core/session-driver/"*.sh "$PROJECT_ROOT/.claude/session-driver/"
chmod +x "$PROJECT_ROOT/.claude/session-driver/"*.sh
echo "  session-driver installed (.claude/session-driver/)"

# Install settings.json
# No settings.json -> it is made from the template. An existing one is merged in place:
#   * Preserve user-owned permissions, env, mcpServers, etc.
#   * Upsert ai-dlc hook blocks (stale ai-dlc entries from prior installs are
#     stripped before template entries are appended, so reinstalls propagate).
#   * Shallow-merge enabledPlugins; user values win on conflict, except that a
#     `context-mode@context-mode: true` enable is retired (user-scope install).
# A block counts as ai-dlc-owned when any inner command references
# .claude/hooks/ai-dlc-*.sh OR the legacy "RULE 3 CONTINUATION MANDATE" echo
# (left over from pre-hook-script versions of this installer).
TEMPLATE_SETTINGS="$AI_DLC_ROOT_PHYS/templates/settings.json.template"
USER_SETTINGS="$PROJECT_PHYS/.claude/settings.json"

# The merge itself is a verb of ai-dlc-update, so an install and an update apply the SAME contract.
#
# -----------------------------------------------------------------------------
# AI_DLC_MODEL_<FAMILY>_WINDOW -- the context sensor's ceiling, declared per family.
#
# The transcript records `claude-opus-4-8` for BOTH the 200K and the 1M variant,
# so the context sensor cannot read the window size off it, and it does not
# infer or cache one: the consumer declares one window per model family (FABLE,
# OPUS, SONNET, HAIKU, OTHER) in the settings `env` block, which propagates into
# hook subprocesses (verified against Claude Code 2.1.206). A family with no
# declaration is assumed at 200,000 tokens -- the safe direction: yellow and red
# fire early on a larger model, and imminent stays off.
#
# Nothing is provisioned here and no default ships in the template. The values are
# the consumer's own facts about the models they run, no single value is right for
# every family, and `env` is consumer-owned -- the reconcile preserves it untouched.
# `settings check` reports whether any family is declared, as one line
# `model_window_needed=yes` or `=no`; the note after the merge names the vars when none
# is, on interactive and non-interactive installs alike. No such line is a failure, never "no".
# -----------------------------------------------------------------------------
settings_failed() {
  echo "  Error: failed to merge settings.json. Existing file left untouched."
  echo "  Its hooks still name the files they named before, and those are still in place."
  exit 1
}
SET_OUT="$(ai_dlc_go ai-dlc-update settings check --settings "$USER_SETTINGS" --template "$TEMPLATE_SETTINGS")" || {
  printf '%s\n' "$SET_OUT" | sed 's/^/  /'
  settings_failed
}
NEEDED="$(printf '%s\n' "$SET_OUT" | sed -n 's/^model_window_needed=//p')"
case "$NEEDED" in
  yes|no) ;;
  *) echo "  settings check gave no single model_window_needed line."; settings_failed ;;
esac

# One call, one contract: merge hooks, preserve user config, atomically.
# Capture rather than pipe: `cmd | sed` reports sed's exit status, so a failed
# merge would read as a success.
SET_OUT="$(ai_dlc_go ai-dlc-update settings merge --settings "$USER_SETTINGS" --template "$TEMPLATE_SETTINGS")" || {
  printf '%s\n' "$SET_OUT" | sed 's/^/  /'
  settings_failed
}
[ -z "$SET_OUT" ] || printf '%s\n' "$SET_OUT" | sed 's/^/  /'

# Remove the hook files of ours that this release does not have. ONLY NOW: the merge above took their registrations
# out, and a registered hook whose file is gone errors on every event it is wired to. The `ai-dlc-` prefix is the
# boundary, so a hook of the project's own beside ours stays. Each was archived above.
for hook_file in "$PROJECT_ROOT/.claude/hooks/"ai-dlc-*.sh; do
  [ -f "$hook_file" ] || continue
  [ ! -f "$SCRIPT_DIR/../core/hooks/${hook_file##*/}" ] || continue
  rm -f "$hook_file"
  echo "  Removed .claude/hooks/${hook_file##*/} (not in this release; archived)"
done

if [ "$NEEDED" = "yes" ]; then
  echo "  No AI_DLC_MODEL_<FAMILY>_WINDOW is declared in .claude/settings.json env."
  echo "    The context sensor assumes a 200,000-token ceiling for an undeclared model"
  echo "    family: yellow/red fire early on a larger model and imminent stays off."
  echo "    Declare one window per family you run, e.g. \"AI_DLC_MODEL_OPUS_WINDOW\": \"1m\","
  echo "    also FABLE, SONNET, HAIKU and OTHER. See the QUICKSTART's context section."
fi

# Install the Go source and the other files of core/scripts (always overwrite with AI/DLC versions)
echo "Installing scripts/ai-dlc/..."
# scripts/ai-dlc/ IS OURS WHOLE, AND ONLY OURS: the edit-time core guard and core-manifest.md claim the directory,
# not a list of names, so nothing of the project's belongs in it.
#
# REPLACED WHOLE, NEVER LAID OVER. A file this release no longer has would stay behind: a dropped Go file can break
# the build, and an update refuses a Go tree that holds a path its release does not. So the directory that is there
# goes into this install's archive as it is, with any file somebody put or edited in it. It is moved here, after the
# settings merge, because an install that ends before this line must leave the scripts its settings still name.
if [ -e "$PROJECT_ROOT/scripts/ai-dlc" ] || [ -L "$PROJECT_ROOT/scripts/ai-dlc" ]; then
  _ensure_archive_root
  mkdir -p "$ARCHIVE_DIR/_divergence/scripts"
  mv "$PROJECT_ROOT/scripts/ai-dlc" "$ARCHIVE_DIR/_divergence/scripts/ai-dlc"
  echo "  Archived the previous scripts/ai-dlc/ to docs/pre-ai-dlc/$ARCHIVE_TS/_divergence/scripts/ai-dlc/"
fi
mkdir -p "$PROJECT_ROOT/scripts/ai-dlc"
# DERIVED from core/scripts/, never enumerated: a hand-written list ships a new file absent on every fresh install.
#
# THE MEMBERS ARE THE INDEX'S, AT ANY DEPTH: a tracked file lands at the same relative path, and an untracked one
# never reaches a project. A file takes its executable bit from the index.
STALE_CORE_SCRIPTS=()
ai_dlc_src_git ls-files -s -z -- ":(literal)core/scripts" > "$AI_DLC_LS" \
  || { echo "Error: git ls-files failed for core/scripts/"; exit 1; }
core_cp=(); core_top_x=(); core_top_nx=(); core_nst=(); core_nst_x=(); core_nst_nx=()
while IFS= read -r -d '' _cs_row; do
  _cs_path="${_cs_row#*$'\t'}"; script="${_cs_path#core/scripts/}"
  script_path="$SCRIPT_DIR/../core/scripts/$script"
  [ -f "$script_path" ] || continue
  case "$script" in
    */*)
      core_nst+=("$script")
      case "$_cs_row" in
        100755*) core_nst_x+=("$PROJECT_ROOT/scripts/ai-dlc/$script") ;;
        *) core_nst_nx+=("$PROJECT_ROOT/scripts/ai-dlc/$script") ;;
      esac
      continue ;;
  esac
  # One cp and at most two chmods after the loop, not one pair per script.
  core_cp+=("$script_path")
  case "$_cs_row" in
    100755*) core_top_x+=("$PROJECT_ROOT/scripts/ai-dlc/$script") ;;
    *) core_top_nx+=("$PROJECT_ROOT/scripts/ai-dlc/$script") ;;
  esac
  echo "  ai-dlc/$script installed"
  # MIGRATION, NOT CLEANUP. A pre-0.126.0 consumer has this script loose in
  # scripts/, possibly with local edits (the reference consumer had one). Deleting
  # it here would discard those silently, so the old copy is REPORTED and left in
  # place. Removing it is the operator's call, after they have looked at it.
  # Top-level names only: that layout had no directory, so a nested name there is the consumer's.
  if [ -f "$PROJECT_ROOT/scripts/$script" ]; then
    STALE_CORE_SCRIPTS+=("scripts/$script")
  fi
done < "$AI_DLC_LS"
if [ "${#core_cp[@]}" -eq 0 ] && [ "${#core_nst[@]}" -eq 0 ]; then
  echo "  Error: core/scripts/ is empty or missing — refusing to install zero validators."
  echo "  A silent no-op here yields a project whose every check is absent and inert."
  exit 1
fi
if [ "${#core_cp[@]}" -gt 0 ]; then
  cp "${core_cp[@]}" "$PROJECT_ROOT/scripts/ai-dlc/"
  [ "${#core_top_x[@]}" -eq 0 ] || chmod +x "${core_top_x[@]}"
  [ "${#core_top_nx[@]}" -eq 0 ] || chmod -x "${core_top_nx[@]}"
fi
# One tar pipeline for every nested file.
if [ "${#core_nst[@]}" -gt 0 ]; then
  ( set -o pipefail; printf '%s\0' "${core_nst[@]}" | tar -C "$AI_DLC_ROOT/core/scripts" -cf - --null -T - \
    | { tar -C "$PROJECT_ROOT/scripts/ai-dlc" -xmpf - && cat >/dev/null; } ) || { echo "Error: copying the directories of core/scripts/ failed" >&2; exit 1; }
  [ "${#core_nst_x[@]}" -eq 0 ] || chmod +x "${core_nst_x[@]}"
  [ "${#core_nst_nx[@]}" -eq 0 ] || chmod -x "${core_nst_nx[@]}"
  echo "  ${#core_nst[@]} files installed in the directories of scripts/ai-dlc/"
fi

# bash 3.2 (macOS default) errors on "${arr[@]}" for an EMPTY array under set -u,
# so the count is tested before the array is ever expanded.
if [ "${#STALE_CORE_SCRIPTS[@]}" -gt 0 ]; then
  echo ""
  echo "  NOTE: ${#STALE_CORE_SCRIPTS[@]} core script(s) remain at the pre-0.126.0 location."
  echo "  They are superseded by scripts/ai-dlc/ and nothing invokes them any more."
  echo "  They were NOT deleted: a consumer that edited one in place (which the old"
  echo "  layout permitted) would lose that change without ever seeing it."
  echo ""
  for s in "${STALE_CORE_SCRIPTS[@]}"; do
    echo "    $s"
  done
  echo ""
  echo "  Diff each against scripts/ai-dlc/ before removing. A difference is a local"
  echo "  edit that belongs upstream as a push candidate, not in the bin."
fi

# Install CI workflow templates (copy only if .github/workflows/ exists)
if [ -d "$PROJECT_ROOT/.github/workflows" ]; then
  echo "Installing CI workflow templates..."
  for wf in validate-retro-compliance.yml validate-ci-gates.yml; do
    if [ -f "$SCRIPT_DIR/../core/ci-templates/$wf" ]; then
      cp "$SCRIPT_DIR/../core/ci-templates/$wf" "$PROJECT_ROOT/.github/workflows/"
      echo "  $wf installed"
    fi
  done
else
  echo "Skipping CI workflows (.github/workflows/ not found)"
  echo "  Copy from ai-dlc/core/ci-templates/ when ready"
fi

# Install the local pre-push gate (always overwrite — upstream-owned).
#
# The FILE is installed automatically; the hook is NOT ENABLED here. Enabling is
# `git config core.hooksPath .githooks`, and it is deliberately left to the operator:
# if the project's layer entries are currently dirty, enabling a blocking hook would
# fail the very next push. A linter that errors on first contact is a linter that gets
# turned off. Install now, enable when clean.
echo "Installing local pre-push gate..."
mkdir -p "$PROJECT_ROOT/.githooks"
cp "$SCRIPT_DIR/../core/git-hooks/pre-push" "$PROJECT_ROOT/.githooks/pre-push"
chmod +x "$PROJECT_ROOT/.githooks/pre-push"
if [ "$(git -C "$PROJECT_ROOT" config core.hooksPath 2>/dev/null)" = ".githooks" ]; then
  echo "  .githooks/pre-push installed (ENABLED)"
else
  echo "  .githooks/pre-push installed (not enabled)"
  echo "  Enable with: git config core.hooksPath .githooks"
  echo "  Check first: scripts/ai-dlc/go/ai-dlc check layer-entries"
fi

# Install schemas (always overwrite with AI/DLC versions)
# SKILL_INVOCATION_PROVENANCE v1 lives here and NOWHERE ELSE: the provenance check LOADS this file at
# runtime, and every provenance example an agent is taught is RENDERED from it. The reader has no built-in
# copy and fails closed without it -- deliberately, because a reader that falls back to a stale built-in
# schema is exactly the drift this design removed.
echo "Installing schemas..."
mkdir -p "$PROJECT_ROOT/.claude/schemas"
for schema_file in "$SCRIPT_DIR/../core/schemas/"*.json; do
  [ -f "$schema_file" ] || continue
  cp "$schema_file" "$PROJECT_ROOT/.claude/schemas/"
  echo "  ${schema_file##*/} installed"
done

# Render the transient pipeline state into the project's .gitignore, so per-run coordination state is never
# committed. The rules come from the installed schema, and an update runs the same verb on a project that is
# already installed. A failure warns and the install goes on.
echo "Installing transient-state ignore rules..."
if ! ai_dlc_go ai-dlc sync ignore; then
  echo "  WARNING: transient-state ignore rules were not written (see above)."
  echo "    Transient pipeline state under _bmad-output/ will be reported as untracked changes."
fi

# Render the agent definitions that bind each role's model AND its reasoning effort.
#
# The Agent tool takes a model and no effort, and a prompt cannot set one, so `.claude/agents/<role>.md`
# frontmatter is the only channel by which `aiDlcRoles.<role>.effort` reaches a spawned role.
#
# RUN AFTER THE SETTINGS MERGE ABOVE, DELIBERATELY: `aiDlcRoles` is the input, and the merge is what puts it there
# on a project that did not have it. A project whose settings pin no role is exit 0.
echo "Installing agent definitions (role model + reasoning effort)..."
ra_rc=0
ai_dlc_go ai-dlc sync agents || ra_rc=$?
if [ "$ra_rc" -ne 0 ]; then
  echo "  WARNING: agent definitions were not fully rendered (exit $ra_rc, see above). Roles"
  echo "    with no .claude/agents/<role>.md run at the session's launch-flag or"
  echo "    settings-resolved effort, not at the role's."
fi

# Install the unconditional rule files that Claude Code's own loader reads.
#
# NO VERSION GATE HERE, DELIBERATELY. `.claude/rules/` did not exist before Claude Code 2.0.64, and below that
# floor these files are inert, but this copy is the wrong place to say so: an existing project gets the files
# from an update, which copies core files by a derived mapping and knows nothing about versions, and a project
# installed on a current build can be downgraded later. So the file always ships, and the hook program is the
# SINGLE detector, in every session, whatever path the file arrived by.
echo "Installing rule files..."
mkdir -p "$PROJECT_ROOT/.claude/rules"
for rule_file in "$SCRIPT_DIR/../core/rules/"*.md; do
  [ -f "$rule_file" ] || continue
  cp "$rule_file" "$PROJECT_ROOT/.claude/rules/"
  echo "  ${rule_file##*/} installed"
done

# Create feedback log
if [ ! -f "$PROJECT_ROOT/docs/ai-dlc-feedback.md" ] && [ ! -L "$PROJECT_ROOT/docs/ai-dlc-feedback.md" ]; then
  cat > "$PROJECT_ROOT/docs/ai-dlc-feedback.md" << 'FEEDBACK'
# AI/DLC Feedback Log

Lessons learned from this project that may be generalizable to the
AI/DLC core framework. Reviewed during retros and periodically
contributed back to the upstream AI/DLC project.

## Format

```
## [Date] [Sprint/Context]
**Pattern:** [Name of the generalizable pattern]
**What happened:** [The incident or discovery]
**Current mitigation:** [What this project added]
**Generalizable?:** YES / NO / MAYBE
**If YES:** [How to generalize — what config would other projects need?]
```
FEEDBACK
  echo "  ai-dlc-feedback.md created (feedback loop log)"
fi

# Report every create-once scaffold path the project's git ignore rules hide (BL-992): `git add -A` skips such a
# path and a plain `git add <path>` refuses it, so it never reaches history. This runs AFTER the transient-state
# ignore rules above are written, so it judges the rules the install leaves behind. A hidden path is a warning and
# exit 0. Exit 2 with an `unchecked=<path>` line is one path that could not be judged: the install says so and goes
# on. Any other failure means no path was judged, and the install ends here, before the version stamp.
echo "Checking scaffolded files against the project's git ignore rules..."
ig_rc=0
IG_OUT="$(ai_dlc_go ai-dlc-update ignore check)" || ig_rc=$?
[ -z "$IG_OUT" ] || printf '%s\n' "$IG_OUT" | sed 's/^/  /'
if [ "$ig_rc" -eq 2 ] && grep -q '^unchecked=' <<< "$IG_OUT"; then
  echo "  WARNING: the paths named by unchecked= above could not be checked. Look at each with: git check-ignore -v <path>"
elif [ "$ig_rc" -ne 0 ]; then
  echo "  Error: scaffolded files could not be checked against the git ignore rules (exit $ig_rc, see above)."
  echo "  The install stopped before the version stamp. Fix the cause and run install.sh again."
  exit 2
fi

# Write version stamp so consumers can detect drift from upstream
VERSION_STAMP="$PROJECT_ROOT/.claude/.ai-dlc-version"
# Unified stamp schema (v0.17.0+): two independently-advancing versions.
#   version/commit       -> the rulebook (core) merge-base; advanced by an
#                           ai-dlc-update rulebook apply. This is the pull base.
#   skill_version/commit -> the ai-dlc-update tool itself; advanced by its own
#                           autonomous self-update cycle. Read this to know the
#                           installed skill version.
# At install time both pairs equal the installed distribution version.
rm -f "$VERSION_STAMP" # it may be a link
cat > "$VERSION_STAMP" <<EOF
version: $AI_DLC_VERSION
commit: $AI_DLC_COMMIT
skill_version: $AI_DLC_VERSION
skill_commit: $AI_DLC_COMMIT
installed_at: $INSTALL_TIMESTAMP
upstream: https://github.com/euron8/ai-dlc
EOF
echo "  .claude/.ai-dlc-version stamped (rulebook $AI_DLC_VERSION @ $AI_DLC_COMMIT; skill $AI_DLC_VERSION)"

echo ""
echo "Installation complete!"
echo ""
echo "IMPORTANT: AI/DLC requires these for autonomous execution:"
echo "  export CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1"
echo "  claude --dangerously-skip-permissions"
echo ""
echo "Without these, the pipeline will stall at every action waiting"
echo "for manual approval. See QUICKSTART.md for launch function examples."
echo ""
echo "Next steps:"
echo "1. Open Claude Code in your project directory (with the flags above)"
echo "2. Run /ai-dlc-setup for guided configuration (recommended)"
if [ "$ARCHIVED" = true ]; then
echo "   The wizard will absorb content from your archived files"
fi
echo "   Or manually: search for {template_variable} placeholders"
echo "3. Review patterns in docs/ai-dlc-patterns/ for optional enforcement"
echo "4. Run /ai-dlc to start your first pipeline"
}
# Executed, it runs; sourced, it has defined ai_dlc_install_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ai_dlc_install_main "$@"
