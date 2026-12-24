#!/bin/bash
# AI/DLC Installation Script
# Copies core files into a target project and generates config scaffolding

# The whole program is ai_dlc_install_main, so a fixture can SOURCE this file and call it in process; nothing above
# the guard at the end runs in the sourcing shell except that definition.
ai_dlc_install_main() {
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
PROJECT_ROOT="${1:-.}"
AI_DLC_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Read upstream version (semver source of truth)
if [ -f "$AI_DLC_ROOT/VERSION" ]; then
  AI_DLC_VERSION="$(tr -d '[:space:]' < "$AI_DLC_ROOT/VERSION")"
else
  AI_DLC_VERSION="unknown"
fi

# Capture upstream commit sha if installer is running from a git checkout
if git -C "$AI_DLC_ROOT" rev-parse --short HEAD >/dev/null 2>&1; then
  AI_DLC_COMMIT="$(git -C "$AI_DLC_ROOT" rev-parse --short HEAD)"
  if ! git -C "$AI_DLC_ROOT" diff-index --quiet HEAD -- 2>/dev/null; then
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

# Verify jq (required for settings.json merge and hook scripts)
if ! command -v jq >/dev/null 2>&1; then
  echo "Error: jq is required but not found on PATH."
  echo "Install jq from your package manager (e.g. apt, dnf, pacman,"
  echo "apk, brew, choco) or https://jqlang.github.io/jq/download/"
  exit 1
fi

# Verify Python 3.9 or newer (the floor every shipped Python program is written to). One interpreter start, before
# anything is written; a python3 that does not run prints no version and is refused like an old one.
if ! ai_dlc_py="$(command -v python3 2>/dev/null)"; then
  echo "Error: Python 3.9 or newer is required; found no python3 on PATH. Nothing was written to $PROJECT_ROOT."
  exit 1
fi
if ! ai_dlc_pyv="$(python3 -I -c 'import sys; print("%d.%d.%d" % sys.version_info[:3]); sys.exit(sys.version_info[:2] < (3, 9))' 2>/dev/null)"; then
  echo "Error: Python 3.9 or newer is required; found $ai_dlc_py ${ai_dlc_pyv:-(it did not run)}. Nothing was written to $PROJECT_ROOT."
  exit 1
fi

# The source must be a git work tree whose top level IS this distribution (BL-892).
#
# SHIPPING FIXTURES ARE COPIED FROM THE INDEX, NOT FROM THE DIRECTORY. A directory copy carries
# whatever happens to sit beside a fixture's tracked files -- a `__pycache__/` next to a fixture's
# .py file, an editor swap file, a scratch log -- into a real consumer's suite, silently. So the
# fixture loop below reads `git ls-files`, and this check runs before anything is written, so a
# refusal leaves the target untouched. The documented install runs from a clone of the
# distribution. A tarball or `git archive` extraction has no index to read, and it is REFUSED here
# rather than falling back to a directory copy: a fallback would ship stray files again on the one
# path nobody tests. THE TOP-LEVEL COMPARISON IS LOAD-BEARING. A copy extracted inside some other
# repository answers `rev-parse` with rc 0 and an `ls-files` with nothing in it, which would ship
# no fixture at all and print no error. Both sides are physical paths, because `/tmp` and
# `/var/folders` are symlinks on macOS and `rev-parse --show-toplevel` resolves them.
#
# GIT_DIR AND ITS SIBLINGS ARE SCRUBBED for every git call made for the copy, as
# core/fixtures/lib/preamble.sh does: run from inside a hook, an inherited GIT_DIR would point
# `git -C` at the CALLING repository.
ai_dlc_src_git() {
  ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
    git -C "$AI_DLC_ROOT" "$@" )
}
AI_DLC_ROOT_PHYS="$(cd "$AI_DLC_ROOT" && pwd -P)"
ai_dlc_src_top="$(ai_dlc_src_git rev-parse --show-toplevel 2>/dev/null)" || ai_dlc_src_top=""
[ -n "$ai_dlc_src_top" ] && ai_dlc_src_top="$(cd "$ai_dlc_src_top" 2>/dev/null && pwd -P)"
if [ -z "$ai_dlc_src_top" ] || [ "$ai_dlc_src_top" != "$AI_DLC_ROOT_PHYS" ]; then
  echo "Error: $AI_DLC_ROOT is not a git work tree of its own, so install.sh cannot tell which"
  echo "fixture files the distribution ships. Install from a clone of the distribution"
  echo "(git clone ...), not from a tarball, an archive or a copied directory."
  echo "Nothing was written to $PROJECT_ROOT."
  exit 1
fi

# The scaffold ignore check's two function files (BL-992), loaded here, before anything is
# written, so a missing one refuses the install instead of printing a clean report over no check.
# scaffold-ignore.sh holds the decision and the remedy text apply.sh uses for the same question;
# install-scaffold-ignore.sh beside this script holds the population and the report that call it.
# Both are located from SCRIPT_DIR, never from another core file.
for ai_dlc_si_lib in "$SCRIPT_DIR/../core/skills/ai-dlc-update/reconcile/scaffold-ignore.sh" \
                     "$SCRIPT_DIR/install-scaffold-ignore.sh"; do
  if [ ! -f "$ai_dlc_si_lib" ]; then
    echo "Error: $ai_dlc_si_lib is missing, so install.sh cannot check scaffolded files against git ignore rules."
    echo "Nothing was written to $PROJECT_ROOT."
    exit 1
  fi
  . "$ai_dlc_si_lib"
done
AI_DLC_FX_LS="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-install-fixtures.XXXXXX")"
trap 'rm -f "$AI_DLC_FX_LS"' EXIT

# Create directories
echo "Creating directories..."
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/steps"
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc-setup"
mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc-update/reconcile"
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
ARCHIVE_DIR="$PROJECT_ROOT/docs/pre-ai-dlc/$ARCHIVE_TS"

_ensure_archive_root() {
  if [ "$ARCHIVED" = false ]; then
    mkdir -p "$ARCHIVE_DIR"
    echo "Archiving existing files to docs/pre-ai-dlc/$ARCHIVE_TS/..."
    ARCHIVED=true
  fi
}

# Flat archive — Step 0 absorption targets.
archive_if_exists() {
  local file="$1"
  local basename="$(basename "$file")"
  if [ -f "$file" ]; then
    _ensure_archive_root
    cp "$file" "$ARCHIVE_DIR/$basename"
    echo "  Archived $basename"
  fi
}

# Structured archive — preserves the project-relative path under _divergence/.
archive_tree_file() {
  local file="$1"
  local rel_path="${file#$PROJECT_ROOT/}"
  if [ -f "$file" ]; then
    _ensure_archive_root
    local dest_dir="$ARCHIVE_DIR/_divergence/$(dirname "$rel_path")"
    mkdir -p "$dest_dir"
    cp "$file" "$dest_dir/"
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
archive_tree_glob "$PROJECT_ROOT/.claude/skills/ai-dlc/gates" "*.arms"
archive_tree_file "$PROJECT_ROOT/.claude/skills/ai-dlc-setup/SKILL.md"
archive_tree_file "$PROJECT_ROOT/.claude/skills/ai-dlc-update/SKILL.md"
archive_tree_file "$PROJECT_ROOT/.claude/skills/ai-dlc-update/fixture-manifest.md"
archive_tree_glob "$PROJECT_ROOT/.claude/skills/ai-dlc-update/reconcile" "*"
archive_tree_glob "$PROJECT_ROOT/docs/ai-dlc-patterns" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/team-roles" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/team-roles/appendix" "*.md"
archive_tree_glob "$PROJECT_ROOT/.claude/hooks" "ai-dlc-*.sh"
archive_tree_glob "$PROJECT_ROOT/.claude/rules" "ai-dlc-*.md"
archive_tree_file "$PROJECT_ROOT/.claude/settings.json"

if [ "$ARCHIVED" = true ]; then
  echo ""
  echo "  Originals saved to docs/pre-ai-dlc/$ARCHIVE_TS/"
  echo "  The /ai-dlc-setup wizard will absorb your project-specific"
  echo "  content from the most recent archive during configuration."
  echo ""
fi

# Copy core skill files (always overwrite with AI/DLC versions)
echo "Installing AI/DLC skill..."
cp "$SCRIPT_DIR/../core/skills/ai-dlc/SKILL.md" "$PROJECT_ROOT/.claude/skills/ai-dlc/"
cp "$SCRIPT_DIR/../core/skills/ai-dlc/steps/"*.md "$PROJECT_ROOT/.claude/skills/ai-dlc/steps/"
# core skill docs that live at the skill root (not under steps/).
# core-manifest.md is the authoritative core file set: the gate-validation
# Core-layer immutability check, the protected-path-editor role, and the
# ai-dlc-core-guard.sh edit-time hook all READ it from the consumer, so it must
# be present. It is upstream-owned and overwrite-on-pull like the rest.
# enforcement-map.yaml is in this list because validate-gate-adjudication.sh DERIVES
# the escalated check set from it and fails closed (exit 2, "will not guess") when it
# is absent. Without it here, Check 26's enforcer was inert on every fresh install --
# refusing rather than adjudicating, with nothing reporting that it never ran. It
# reached the reference consumer only through the ai-dlc-update pull path, which maps
# the whole skill dir, so the gap was invisible to anyone who had ever pulled.
# THE LIST IS HAND-WRITTEN AND I76 BINDS IT, which is the part that was missing rather
# than the list itself. Deriving it with a glob was tried and reverted: I23 decides which
# skill-root files ship by substring-searching THIS FILE's text, so a glob makes the
# shipped set unreadable to it — and a comment naming a file would then make I23 call
# that file shipped, which is the grep-satisfied-by-a-comment defect one file over.
#
# What I76 asserts instead: every flat file under core/skills/ai-dlc/ either lands in a
# probe install AND is claimed by core_manifest:, or carries a `<name>.not-shipped`
# marker and is claimed by neither. The ship side is measured by RUNNING this loop, so
# the list cannot drift from what it delivers.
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
# so unregistered-drift.sh already scans them (I12 classifies at skill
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

# Gate arms: the per-gate rows `gate-run.sh` reads (gates/<gate-id>.arms). Shipped whole, upstream is
# authoritative on reinstall (the archive_tree_glob above keeps any divergent copy); guarded glob.
if [ -d "$SCRIPT_DIR/../core/skills/ai-dlc/gates" ]; then
  mkdir -p "$PROJECT_ROOT/.claude/skills/ai-dlc/gates"
  cp "$SCRIPT_DIR/../core/skills/ai-dlc/gates/"*.arms \
     "$PROJECT_ROOT/.claude/skills/ai-dlc/gates/" 2>/dev/null || true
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
# reads, so the installer and the reader cannot drift apart. I67 binds them.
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
# crosswalk above states and I67 enforces.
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

# The derivable story-field list `sprint-status.sh derive-stories` reads. Same rule as the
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

# The smoke surface validate-handoff-evidence.sh's smoke arms read. Same rule as the five above:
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

# Copy update skill + reconcile engine (always overwrite — upstream-owned
# tooling, overwrite-safe: the consumer never edits it. This is the SAME skill
# scripts/bootstrap-update-skill.sh lands additively into an already-diverged
# consumer that predates it; shipping it here means fresh installs get the
# distribution->consumer pull path (ai-dlc-update) from day one.)
echo "Installing update skill..."
cp "$SCRIPT_DIR/../core/skills/ai-dlc-update/SKILL.md" "$PROJECT_ROOT/.claude/skills/ai-dlc-update/"
cp "$SCRIPT_DIR/../core/skills/ai-dlc-update/fixture-manifest.md" "$PROJECT_ROOT/.claude/skills/ai-dlc-update/"
cp "$SCRIPT_DIR/../core/skills/ai-dlc-update/reconcile/"* "$PROJECT_ROOT/.claude/skills/ai-dlc-update/reconcile/"
# chmod the whole glob, not named scripts: `cp` happens to preserve the source
# mode, so a newly added reconcile script works by luck until it does not.
chmod +x "$PROJECT_ROOT/.claude/skills/ai-dlc-update/reconcile/"*.sh 2>/dev/null || true
echo "  ai-dlc-update installed (skill + reconcile engine)"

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

# Install hooks (always overwrite with AI/DLC versions)
echo "Installing hooks..."
mkdir -p "$PROJECT_ROOT/.claude/hooks"
cp "$SCRIPT_DIR/../core/hooks/"*.sh "$PROJECT_ROOT/.claude/hooks/"
chmod +x "$PROJECT_ROOT/.claude/hooks/"*.sh
echo "  hooks installed"

# Install the auto session-chaining driver (operator-run tmux launcher)
mkdir -p "$PROJECT_ROOT/.claude/session-driver"
cp "$SCRIPT_DIR/../core/session-driver/"*.sh "$PROJECT_ROOT/.claude/session-driver/"
chmod +x "$PROJECT_ROOT/.claude/session-driver/"*.sh
echo "  session-driver installed (.claude/session-driver/)"

# Install settings.json
# Fresh project -> copy template. Existing settings.json -> merge in place:
#   * Preserve user-owned permissions, env, mcpServers, etc.
#   * Upsert ai-dlc hook blocks (stale ai-dlc entries from prior installs are
#     stripped before template entries are appended, so reinstalls propagate).
#   * Shallow-merge enabledPlugins; user values win on conflict, except that a
#     `context-mode@context-mode: true` enable is retired (user-scope install).
# A block counts as ai-dlc-owned when any inner command references
# .claude/hooks/ai-dlc-*.sh OR the legacy "RULE 3 CONTINUATION MANDATE" echo
# (left over from pre-hook-script versions of this installer).
TEMPLATE_SETTINGS="$SCRIPT_DIR/../templates/settings.json.template"
USER_SETTINGS="$PROJECT_ROOT/.claude/settings.json"

# The merge itself lives in ai-dlc-update's reconcile engine, so install and
# `ai-dlc-update` provably apply the SAME contract. Two copies of this jq is how
# an installed consumer and a reconciled consumer silently diverge.
SETTINGS_MERGE="$SCRIPT_DIR/../core/skills/ai-dlc-update/reconcile/settings-merge.sh"
if [ ! -r "$SETTINGS_MERGE" ]; then
  echo "  Error: missing $SETTINGS_MERGE" >&2
  exit 1
fi

# -----------------------------------------------------------------------------
# AI_DLC_MODEL_<FAMILY>_WINDOW -- the context sensor's ceiling, declared per family.
#
# The transcript records `claude-opus-4-8` for BOTH the 200K and the 1M variant,
# so ai-dlc-context-sensor.sh cannot read the window size off it, and it does not
# infer or cache one: the consumer declares one window per model family (FABLE,
# OPUS, SONNET, HAIKU, OTHER) in the settings `env` block, which propagates into
# hook subprocesses (verified against Claude Code 2.1.206). A family with no
# declaration is assumed at 200,000 tokens -- the safe direction: yellow and red
# fire early on a larger model, and imminent stays off.
#
# Nothing is provisioned here and no default ships in the template. The values are
# the consumer's own facts about the models they run, no single value is right for
# every family, and `env` is consumer-owned -- the reconcile preserves it untouched.
# --check reports whether any family is declared; the note after the merge names
# the vars when none is, on interactive and non-interactive installs alike.
# -----------------------------------------------------------------------------
NEEDED="$(bash "$SETTINGS_MERGE" --consumer "$USER_SETTINGS" --template "$TEMPLATE_SETTINGS" --check 2>/dev/null \
  | sed -n 's/^model_window_needed=//p' | head -1)"

# One call, one contract: merge hooks, preserve user config, atomically.
# Capture rather than pipe: `cmd | sed` reports sed's exit status, so a failed
# merge would read as a success.
if MERGE_OUT="$(bash "$SETTINGS_MERGE" \
       --consumer "$USER_SETTINGS" \
       --template "$TEMPLATE_SETTINGS" 2>&1)"; then
  printf '%s\n' "$MERGE_OUT" | sed 's/^/  /'
else
  printf '%s\n' "$MERGE_OUT" | sed 's/^/  /'
  echo "  Error: failed to merge settings.json. Existing file left untouched."
  echo "  Archived copy at docs/pre-ai-dlc/$ARCHIVE_TS/_divergence/.claude/settings.json"
  exit 1
fi

if [ "$NEEDED" = "yes" ]; then
  echo "  No AI_DLC_MODEL_<FAMILY>_WINDOW is declared in .claude/settings.json env."
  echo "    The context sensor assumes a 200,000-token ceiling for an undeclared model"
  echo "    family: yellow/red fire early on a larger model and imminent stays off."
  echo "    Declare one window per family you run, e.g. \"AI_DLC_MODEL_OPUS_WINDOW\": \"1m\","
  echo "    also FABLE, SONNET, HAIKU and OTHER. See the QUICKSTART's context section."
fi

# Install validation + pipeline scripts (always overwrite with AI/DLC versions)
echo "Installing validation scripts..."
# CORE SCRIPTS LIVE IN THEIR OWN DIRECTORY, AND ONLY CORE SCRIPTS LIVE THERE.
#
# They used to land loose in scripts/, mixed in with the consumer's own, and no
# prefix separates them -- ai-dlc ships `audit-rule-files.sh` while the consumer
# owns `audit-dormant-gates.sh`, `audit-main-since.sh`, `audit-rule-exercise.sh`.
#
# That mattered because the edit-time core guard derives its deny set from
# core-manifest.md, and no glob over a SHARED directory can name our set without
# also naming theirs. So the enforcers -- the scripts every gate's teeth depend
# on -- were the one part of core a consumer could edit in place, and two of them
# had been. The directory boundary is what makes the set expressible in one line:
# `scripts/ai-dlc/*` means exactly ours, which is why the manifest claims the whole
# directory rather than listing its contents (v0.160.0 -- before that it named every
# filename, in two files, with an invariant to keep them honest).
mkdir -p "$PROJECT_ROOT/scripts/ai-dlc"
# DERIVED from core/scripts/, never enumerated. A hand-listed loop ships a new
# validator absent-and-inert on every fresh install while all content
# verification stays green — the list becomes the bug. Unlike the fixture loop
# below (which uninstall.sh must mirror, and which validate-enforcement-map.sh
# I8 binds), nothing pairs with this one, so deriving it is strictly simpler
# than adding a check to guard it.
#
# THE MEMBERS ARE THE INDEX'S, AT ANY DEPTH, as the fixture copy below reads them: a tracked file under a
# directory of core/scripts/ lands at the same relative path, and an untracked one (a `__pycache__/`, a `.pyc`)
# never reaches a consumer. A file takes its executable bit from the index, at any depth. The -x is explicit because
# `cp` keeps the mode of a target that already exists.
STALE_CORE_SCRIPTS=()
ai_dlc_src_git ls-files -s -z -- ":(literal)core/scripts" > "$AI_DLC_FX_LS" \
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
      echo "  ai-dlc/$script installed"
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
done < "$AI_DLC_FX_LS"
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
# One tar pipeline for every nested file, as the fixture copy below does.
if [ "${#core_nst[@]}" -gt 0 ]; then
  ( set -o pipefail; printf '%s\0' "${core_nst[@]}" | tar -C "$AI_DLC_ROOT/core/scripts" -cf - --null -T - \
    | tar -C "$PROJECT_ROOT/scripts/ai-dlc" -xmpf - ) || { echo "Error: copying the directories of core/scripts/ failed" >&2; exit 1; }
  [ "${#core_nst_x[@]}" -eq 0 ] || chmod +x "${core_nst_x[@]}"
  [ "${#core_nst_nx[@]}" -eq 0 ] || chmod -x "${core_nst_nx[@]}"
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
  echo "  Check first: bash scripts/ai-dlc/validate-layer-entries.sh"
fi

# Install schemas (always overwrite with AI/DLC versions)
# SKILL_INVOCATION_PROVENANCE v1 lives here and NOWHERE ELSE: validate-provenance-block.sh
# LOADS this file at runtime, and every provenance example an agent is taught is RENDERED
# from it by sync-taught-schema.sh. The reader has no built-in copy and fails closed without
# it -- deliberately, because a reader that falls back to a stale built-in schema is exactly
# the drift this design removed.
echo "Installing schemas..."
mkdir -p "$PROJECT_ROOT/.claude/schemas"
for schema_file in "$SCRIPT_DIR/../core/schemas/"*.json; do
  [ -f "$schema_file" ] || continue
  cp "$schema_file" "$PROJECT_ROOT/.claude/schemas/"
  echo "  ${schema_file##*/} installed"
done

# Render the transient pipeline state into the consumer's .gitignore.
#
# THE DISTRIBUTION SHIPPED NO IGNORE RULE AT ALL until this step existed, and the cost was
# measured on the reference consumer: 138 files of per-run coordination state committed across
# three paths -- .wait-beats/ (134), .driver/ (3), .context-sensor-state (1) -- while four
# OTHER transient paths had been hand-added to that consumer's own .gitignore over roughly four
# hundred releases. A hand-written list on either side of that gap rots in silence, because
# nothing joins it to the hooks that create the paths.
#
# THE RENDERER IS A SHIPPED SCRIPT AND IS CALLED HERE RATHER THAN INLINED, and that is not
# tidiness. This installer is the path only a NEW consumer takes; an existing one arrives
# through ai-dlc-update, whose apply.sh copies core files by a derived mapping. An inline block
# would deliver the DECLARATION to every consumer on every pull and the thing that RENDERS it
# to none of them -- so the consumers that already have committed transient state, which is the
# entire reason this exists, would be exactly the ones it never reached.
echo "Installing transient-state ignore rules..."
SYNC_IGNORE="$PROJECT_ROOT/scripts/ai-dlc/sync-transient-ignore.sh"
if [ -x "$SYNC_IGNORE" ]; then
  # Run the copy that just landed in the consumer, not the one in this distribution: it is the
  # one the consumer will run from now on, and a difference between them is worth finding here
  # rather than on the consumer's next pull.
  bash "$SYNC_IGNORE" --root "$PROJECT_ROOT" || echo "  WARNING: transient-state ignore rules were not written (see above)"
else
  echo "  SKIPPED: $SYNC_IGNORE is absent or not executable, so no ignore rules were written."
  echo "    Transient pipeline state under _bmad-output/ will be reported as untracked changes."
fi

# Render the agent definitions that bind each role's model AND its reasoning effort.
#
# THE GAP THIS CLOSES. `aiDlcRoles.<role>.effort` had no channel that reached the subagent. The
# dispatch guard binds `model` through the Agent tool's parameter and STATES the effort in the
# prompt, because that tool has no effort parameter -- and a prompt cannot set effort. Measured
# on the reference consumer, every spawn ran at the effort the SESSION resolved (its launch
# flag, or the user's `effortLevel`/`modelSettings`) and never at the role's, whatever the
# prompt directive said. `.claude/agents/<role>.md` frontmatter is the channel that does bind
# it -- it OUTRANKS the session's resolution rather than filling a gap in it -- and this
# renderer is what writes it.
#
# RUN AFTER THE SETTINGS MERGE ABOVE, DELIBERATELY. `aiDlcRoles` is the input, and the merge is
# what puts it there on a consumer that did not have it. Rendering before that step would read
# the pre-merge file and write definitions for whatever set it happened to hold.
#
# THE CONSUMER'S COPY IS THE ONE DRIVEN, exactly as the transient-ignore call below does: it is
# the copy that runs from now on, and a difference between it and this distribution's is worth
# finding here rather than on the consumer's next pull.
#
# EXIT 3 IS `NOT APPLICABLE` AND IS NOT A FAILURE. A project whose settings declare no
# `aiDlcRoles` pins no roles; that is a normal state and the renderer says so in its own words.
echo "Installing agent definitions (role model + reasoning effort)..."
RENDER_AGENTS="$PROJECT_ROOT/scripts/ai-dlc/render-agent-definitions.sh"
if [ -x "$RENDER_AGENTS" ]; then
  bash "$RENDER_AGENTS" --root "$PROJECT_ROOT"; ra_rc=$?
  case "$ra_rc" in
    0|3) : ;;
    *) echo "  WARNING: agent definitions were not fully rendered (exit $ra_rc, see above). Roles"
       echo "    with no .claude/agents/<role>.md run at the session's launch-flag or"
       echo "    settings-resolved effort, not at the role's." ;;
  esac
else
  echo "  SKIPPED: $RENDER_AGENTS is absent or not executable, so no agent definitions were written."
  echo "    Every role's spawns will run at the session's launch-flag or settings-resolved"
  echo "    reasoning effort, not at the one aiDlcRoles configures for that role."
fi

# Install the unconditional rule files that Claude Code's own loader reads.
#
# NO VERSION GATE HERE, DELIBERATELY, AND THE FIRST VERSION OF THIS BLOCK HAD ONE.
# `.claude/rules/` did not exist before Claude Code 2.0.64, and below that floor these
# files are inert -- but gating the COPY is the wrong place to say so, measured on a copy
# of the reference consumer. `install.sh` is only the path a NEW consumer takes; an
# existing one arrives through `ai-dlc-update`, whose `apply.sh` copies core files by a
# derived mapping and knows nothing about versions. The real pull, run 0.347.0 -> 0.349.0
# with a shimmed 1.9.0, reported `RESOLVED pure-apply rules/...` and re-stamped the tree
# as current. A gate here and not there is a gate that reads as protection and is not.
#
# A second gate inside `apply.sh` would still miss a consumer who installs on a current
# build and later DOWNGRADES, and would put a per-path special case inside a deliberately
# derive-never-list copier. So the file always ships and
# `.claude/hooks/ai-dlc-rules-floor.sh` is the SINGLE detector, running every session
# whatever path the file arrived by.
echo "Installing rule files..."
mkdir -p "$PROJECT_ROOT/.claude/rules"
for rule_file in "$SCRIPT_DIR/../core/rules/"*.md; do
  [ -f "$rule_file" ] || continue
  cp "$rule_file" "$PROJECT_ROOT/.claude/rules/"
  echo "  ${rule_file##*/} installed"
done

# Install test fixture templates (always overwrite with AI/DLC versions)
echo "Installing test fixture templates..."
mkdir -p "$PROJECT_ROOT/tests/fixtures"
# THE SHIP LIST IS DERIVED, NOT WRITTEN. Every directory under core/fixtures/ ships
# EXCEPT one carrying a `.dist-only` marker, which is the fixture's own colocated
# declaration that its subject is distribution machinery a consumer does not have.
# The criterion for writing that marker is in CLAUDE.md; the marker's own body states
# why THIS fixture has one, and `validate-enforcement-map.sh` (I74) requires it to be
# non-empty, because a marker with no reason is a decision nobody can audit.
#
# THIS LOOP WAS A HAND-WRITTEN LIST OF 120 NAMES. Adding one fixture cost four edits
# across four files, and the two that were missed at v0.316.0 were found by a failed
# push rather than at authoring time. The list here and uninstall.sh's are the pair that
# disagreed; deriving this one means the disagreement has one fewer side that can drift.
# ONE `git ls-files` over core/fixtures for every fixture, and one `tar` pipeline for the copy, not one git, mkdir and cp per
# tracked file. The index order keeps a fixture's entries contiguous; a fixture not in the derived set is skipped.
_fx_set="
"
for fixture_dir in $(
  for _fd in "$SCRIPT_DIR/../core/fixtures/"*/; do
    [ -d "$_fd" ] || continue
    [ -f "$_fd.dist-only" ] && continue
    _fn="${_fd%/}"; printf '%s\n' "${_fn##*/}"
  done | sort
); do
  _fx_set="$_fx_set$fixture_dir
"
done
# TRACKED FILES ONLY, NESTED ONES INCLUDED, MODES KEPT (BL-892). The list is the index's,
# read through the scrubbed call above, so an untracked or ignored file beside a fixture's
# tracked ones (a `__pycache__/`, a scratch log) never reaches a consumer. A plain
# `cp dir/*` refused a subdirectory and aborted the install under `set -e`; `cp -pR dir/*`
# fixed that and copied every stray file on disk instead. A fixture directory with no
# tracked file at all (a deleted fixture's leftovers) gets no `mkdir`, so
# the consumer gets no empty directory that uninstall's hand list would never remove.
# Top-level dotfiles stay out, exactly as under the old `*` glob.
ai_dlc_src_git ls-files -z -- ":(literal)core/fixtures" > "$AI_DLC_FX_LS" \
  || { echo "Error: git ls-files failed for core/fixtures/"; exit 1; }
# Every destination directory is made by one `mkdir -p` first: a fixture's own directory (it has a tracked file) and each
# nested directory a non-dot tracked file sits in.
_fx_mk=(); _fx_cur=""; _fx_on=0; _fx_dest=""; _fx_run=(); _fx_chm=(); _fx_pd=""
while IFS= read -r -d '' _fx_path; do
  case "$_fx_path" in core/fixtures/*/*) ;; *) continue ;; esac
  _fx_n="${_fx_path#core/fixtures/}"; _fx_name="${_fx_n%%/*}"; _fx_rel="${_fx_n#*/}"
  if [ "$_fx_name" != "$_fx_cur" ]; then
    _fx_cur="$_fx_name"; _fx_on=0; _fx_pd=""
    case "$_fx_set" in *"
$_fx_name
"*) _fx_on=1; _fx_mk+=("$PROJECT_ROOT/tests/fixtures/$_fx_name") ;; esac
  fi
  [ "$_fx_on" = 1 ] || continue
  case "$_fx_rel" in .*) continue ;; esac
  case "$_fx_rel" in */*) _fx_d="${_fx_rel%/*}" ;; *) continue ;; esac
  if [ "$_fx_d" != "$_fx_pd" ]; then _fx_pd="$_fx_d"; _fx_mk+=("$PROJECT_ROOT/tests/fixtures/$_fx_name/$_fx_d"); fi
done < "$AI_DLC_FX_LS"
[ "${#_fx_mk[@]}" -eq 0 ] || mkdir -p "${_fx_mk[@]}"
_fx_cur=""
# chmod the whole glob, not two named scripts -- the same reasoning the reconcile
# loop above states. `cp` preserves the source mode on a NEW file, so a fixture
# shipping a third executable works by luck; on an OVERWRITE it keeps the
# destination's existing mode, which is 0644 forever and silent. That is how a
# guard once installed inert while every content diff stayed green. The chmod is one call after the last fixture.
_fx_close() {
  if [ "$_fx_on" = 1 ]; then
    for _fx_g in "$_fx_dest/"*.sh; do [ -e "$_fx_g" ] && _fx_chm+=("$_fx_g"); done
    echo "  $_fx_cur/ installed"
  fi
}
while IFS= read -r -d '' _fx_path; do
  case "$_fx_path" in core/fixtures/*/*) ;; *) continue ;; esac
  _fx_n="${_fx_path#core/fixtures/}"; _fx_name="${_fx_n%%/*}"; _fx_rel="${_fx_n#*/}"
  if [ "$_fx_name" != "$_fx_cur" ]; then
    [ -z "$_fx_cur" ] || _fx_close
    _fx_cur="$_fx_name"; _fx_on=0
    case "$_fx_set" in *"
$_fx_name
"*) _fx_on=1; _fx_dest="$PROJECT_ROOT/tests/fixtures/$_fx_name" ;; esac
  fi
  [ "$_fx_on" = 1 ] || continue
  case "$_fx_rel" in .*) continue ;; esac
  _fx_run+=("$_fx_n")
done < "$AI_DLC_FX_LS"
[ -z "$_fx_cur" ] || _fx_close
# ONE tar pipeline copies every listed file, MODE kept (-p), mtime not (-m): no reader of an installed fixture file's mtime
# exists. Two execs, not one `cp` per directory run.
if [ "${#_fx_run[@]}" -gt 0 ]; then
  ( set -o pipefail; printf '%s\0' "${_fx_run[@]}" | tar -C "$AI_DLC_ROOT/core/fixtures" -cf - --null -T - \
    | tar -C "$PROJECT_ROOT/tests/fixtures" -xmpf - ) || { echo "Error: copying core/fixtures/ failed" >&2; exit 1; }
fi
[ "${#_fx_chm[@]}" -eq 0 ] || chmod +x "${_fx_chm[@]}" 2>/dev/null || true

# Create feedback log
if [ ! -f "$PROJECT_ROOT/docs/ai-dlc-feedback.md" ]; then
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

# Report every create-once scaffold path the target's git ignore rules hide (BL-992): `git add -A`
# skips such a path and a plain `git add <path>` refuses it, so it never reaches history. This runs
# AFTER the transient-state ignore render above, which writes .gitignore, so it judges the rules the
# install leaves behind. A finding never changes the exit code; a fault in the check itself
# (return 2, named on stderr) stops the install here, before the version stamp.
ai_dlc_scaffold_ignore_report "$PROJECT_ROOT" "$AI_DLC_ROOT"

# Write version stamp so consumers can detect drift from upstream
VERSION_STAMP="$PROJECT_ROOT/.claude/.ai-dlc-version"
# Unified stamp schema (v0.17.0+): two independently-advancing versions.
#   version/commit       -> the rulebook (core) merge-base; advanced by an
#                           ai-dlc-update rulebook apply. This is the pull base.
#   skill_version/commit -> the ai-dlc-update tool itself; advanced by its own
#                           autonomous self-update cycle. Read this to know the
#                           installed skill version.
# At install time both pairs equal the installed distribution version.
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
