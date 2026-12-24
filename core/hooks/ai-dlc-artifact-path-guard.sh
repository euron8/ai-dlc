#!/usr/bin/env bash
#
# AI/DLC Artifact-Path Guard  (PreToolUse: Write | PostToolUse: Bash)
#
# Holds a NEW artifact file to `artifact-path-grammar.md` rule 2 when it is created:
# the reserved `s<N>/` directory is the only sprint slot, and a basename carrying
# the sprint is a violation. `validate-artifact-paths.sh` enforces the same rule
# at the consumer pre-push, over what is already committed; this hook judges the
# file at the call that names it.
#
# ---------------------------------------------------------------------------
# CONTRACT
#
#   ONE CLASSIFIER, TWO BRANCHES. `ai_dlc_apg_classify` judges one project-relative
#   path under a scan root and RETURNS 0 (blamed, `SUGGEST` set) or 1 (exempt). It
#   never exits; each branch decides what an exempt path means.
#
#   WRITE BRANCH (PreToolUse, tool `Write`). DENY iff the target sits under a
#   declared scan root, is not gitignored, and the classifier blames ITS BASENAME.
#   The deny names the conforming destination.
#
#   `Write` ONLY among the file tools, never Edit/MultiEdit: an edit does not choose
#   the name. The affordance removed is CREATING a misplaced artifact.
#
#   BASH BRANCH (PostToolUse, tool `Bash`). The call has already run; nothing is
#   denied. The population is the UNTRACKED, NON-IGNORED files under the scan roots
#   (`git ls-files -o --exclude-standard`, pathspecs `:(literal)<root>`) whose
#   BASENAME appears in the call's command text or in any string of its
#   `tool_response`. Each is put through the classifier; a blamed path is reported
#   ONCE, claimed by an atomic `mkdir` of `<cksum>` under
#   `git rev-parse --git-path ai-dlc-artifact-path-reported` with the path recorded
#   inside it. Markers whose path is no longer untracked are pruned on every run
#   that reaches `git`. Output, when at least one path is newly claimed: PostToolUse
#   `{"decision":"block","reason":...}` listing each path, its destination and the
#   remedy `mkdir -p '<dir>' && mv '<path>' '<dest>'`, each word single-quoted; the author moves a file IT created
#   and reports another agent's file to the lead. Tracked files are never judged
#   here; the pre-push arm owns them.
#
#   THE BASH PREFILTER RUNS BEFORE ANY `git` CALL: the command and response text,
#   split into words on every byte outside `[0-9a-zA-Z._-]`, must carry a word the
#   `--token-re` expression matches and the `--slot-re` expression does not, or the
#   hook exits 0.
#
#   THE BASENAME IS THE ONLY BLAMED COMPONENT. A path blamed on an ANCESTOR
#   DIRECTORY fails open: that directory was not named in this call, and it has two
#   legal remedies (move the slot up, or declare the deeper area), which
#   `validate-enforcement-map.sh` I82b owns.
#
#   FAIL-OPEN ON EVERYTHING ELSE; THIS LIST IS THE CLAIM. Not a consumer (no
#   `.claude/.ai-dlc-version`), no `jq`, no `git`, an unreadable resolver, empty
#   scan roots, any resolver refusal, a path outside the project, a path under no
#   scan root, a GITIGNORED path, a path naming two distinct sprints, a basename
#   carrying a character outside `[0-9a-zA-Z._-]`, a basename that IS a well-formed
#   slot, a basename carrying no token, a basename whose every token is a declared
#   `not-sprint-ids:` id, and, on the Bash branch: an event other than
#   PostToolUse or an empty command-and-response text, no token-bearing word in
#   that text other than a well-formed slot, an empty scan-root pathspec set, a failed `ls-files`, an
#   unresolvable or unwritable marker directory, a listed path that is not a file,
#   a basename not named in the call's text, and a failed marker write (that claim
#   is released, no later path is claimed, and paths already claimed are still
#   reported). The
#   Write branch normalises `./`, `//`, `/./` and `/../` before the scan-root test.
#   If you add an exit, add it here.
#
#   The suggested destination is composed from the sprint the basename names: the
#   token is stripped from the STEM at every occurrence, an emptied stem becomes
#   `artifact`, and the `s<N>/` slot is added unless the parent already is it.
#
# THE GRAMMAR IS RESOLVED, NEVER RESTATED. The scan roots and the sprint-token and
# slot expressions come from `artifact-path-config.sh`, their single home.
#
# NEITHER BRANCH CONTRADICTS A PRESCRIBED PATH: `validate-enforcement-map.sh` I82 fails
# the build if core prescribes an artifact path that breaks the grammar.
#
# INSTALL: wired by templates/settings.json.template (PreToolUse matcher "Write"
#   and PostToolUse matcher "Bash", one command). Upserted by
#   reconcile/settings-merge.sh on pull. Hooks ship by glob (install.sh copies
#   core/hooks/*.sh), so this file needs no packaging edit.

apg_main() {
set -u

INPUT="$(cat)"

command -v jq >/dev/null 2>&1 || exit 0

TOOL_NAME="$(printf '%s' "$INPUT" | jq -r '.tool_name // empty' 2>/dev/null)"

# Write (PreToolUse) and Bash (PostToolUse) only. An Edit does not choose the basename.
case "$TOOL_NAME" in
  Write|Bash) ;;
  *) exit 0 ;;
esac

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"

# ---------------------------------------------------------------------------
# Activation gate — a layered consumer only, the same stamp the core-layer guard
# uses. The distribution source repo governs its own paths through pre-push and
# has no `.claude/.ai-dlc-version`.
# ---------------------------------------------------------------------------
[ -f "$PROJECT_DIR/.claude/.ai-dlc-version" ] || exit 0

# ---------------------------------------------------------------------------
# THE CLASSIFIER, shared by both branches. Argument: a normalised project-relative
# path already known to sit under a scan root. Reads TOKEN_RE and SLOT_RE. Returns 0
# when the BASENAME is blamed (and sets SUGGEST), 1 when the path is exempt. It never
# exits: the Bash branch continues past an exempt path to the next one.
#
# It is the BASENAME half of the shipped classifier, not a reimplementation of the
# whole: the basename is never the slot, so "the basename carries a sprint token"
# needs no area resolution and cannot move when `areas:` changes. A basename that IS
# a bare slot spelling is the grammar's own form and is exempt.
#
# HERE-STRINGS, NEVER `printf | grep -q`: under pipefail the pipe form answers with the
# writer's EPIPE and reports NOT-FOUND on input that contains the pattern (I54).
# ---------------------------------------------------------------------------
_APG_NSI_LOADED=0
_APG_NSI_ON=0
ai_dlc_apg_classify() {
  local REL="$1" BASE NDISTINCT SPRINT DIR STEM EXT _n STRIPPED MREL MBASE _mr _nsi
  BASE="${REL##*/}"

  case "$BASE" in
    *[!0-9a-zA-Z._-]*) return 1 ;;   # anything exotic: not ours to judge
  esac

  # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
  ( grep -qE "$SLOT_RE" <<<"$BASE" ) && return 1
  grep -qE "$TOKEN_RE" <<<"$BASE" || return 1

  # THE CONSUMER'S not-sprint-ids, resolved only now, after a basename has already shown a
  # token, so a call with none pays nothing for them, and resolved AT MOST ONCE per hook
  # invocation (`_APG_NSI_LOADED`), never once per file. An id declared there is masked out of
  # a COPY of each component (the resolver's own apc_mask, sourced) before any token below is
  # read; a component that is wholly a sprint token is never masked. A resolver that cannot
  # answer, or cannot be sourced, leaves masking off for this invocation and the path judged
  # unmasked: a failed resolve never exempts a file.
  if [ "$_APG_NSI_LOADED" -eq 0 ]; then
    _APG_NSI_LOADED=1
    _nsi="$(bash "$CONFIG" --not-sprint-ids --root "$PROJECT_DIR" 2>/dev/null)" || _nsi=""
    if [ -n "$_nsi" ] && . "$CONFIG" 2>/dev/null && command -v apc_mask >/dev/null 2>&1; then
      apc_mask_load "$_nsi"; _APG_NSI_ON=1
    fi
  fi
  MREL="$REL"; MBASE="$BASE"
  if [ "$_APG_NSI_ON" -eq 1 ]; then
    MREL=""; _mr="$REL"
    while :; do
      case "$_mr" in
        */*) apc_mask "${_mr%%/*}"; MREL="${MREL}${_APC_MASK_OUT}/"; _mr="${_mr#*/}" ;;
        *)   apc_mask "$_mr"; MREL="${MREL}${_APC_MASK_OUT}"; break ;;
      esac
    done
    # The basename is masked LAST, so the placeholders apc_unmask restores below are its own.
    MBASE="${MREL##*/}"
    [[ $MBASE =~ $TOKEN_RE ]] || return 1
  fi

  # AMBIGUOUS is exempt, and the count is taken over THE WHOLE PATH: an ancestor naming
  # one sprint and the basename another is a path only a human can place, and
  # `validate-artifact-paths.sh` reports that class rather than blocking on it.
  NDISTINCT="$(sed 's/sprint-/s/g' <<<"$MREL" \
    | tr '/.-' '\n\n\n' \
    | grep -E '^[sS][0-9]+$' \
    | sed 's/^[sS]//' \
    | sed 's/^0*\([0-9]\)/\1/' \
    | sort -u | grep -c .)" || NDISTINCT=0
  [ "$NDISTINCT" -gt 1 ] && return 1

  # The conforming form, composed from the sprint the basename already names.
  SPRINT="$(printf '%s' "$MBASE" \
    | sed 's/sprint-/s/g' \
    | tr '.-' '\n\n' \
    | grep -E '^[sS][0-9]+$' \
    | head -1 | sed 's/^[sS]//')"
  DIR="${REL%/*}"

  # The strip runs over the STEM only (split the extension off first, or a trailing token
  # takes the `.` with it), and to a fixed point (every occurrence, or the suggested
  # remedy keeps a token and is itself refused).
  STEM="$MBASE"; EXT=""
  case "$MBASE" in
    ?*.*) EXT=".${MBASE##*.}"; STEM="${MBASE%.*}" ;;
  esac
  while :; do
    _n="$(printf '%s' "$STEM" | sed -E "s/(^|-)(s|S|sprint-)0*${SPRINT}(\$|-)/\1/")"
    [ "$_n" = "$STEM" ] && break
    STEM="$_n"
  done
  STEM="$(printf '%s' "$STEM" | sed -E 's/^-+//; s/-+$//; s/-{2,}/-/g')"
  # The declared ids go back as written: the strip read the masked stem and never touches them.
  if [ "$_APG_NSI_ON" -eq 1 ]; then
    apc_unmask "$STEM"; STEM="$_APC_UNMASK_OUT"
    apc_unmask "$EXT"; EXT="$_APC_UNMASK_OUT"
  fi
  STRIPPED="${STEM}${EXT}"
  # A basename that was only the token gets the generic stem `artifact`; falling back to
  # the basename would put the token back into the suggestion.
  [ -n "$STEM" ] || STRIPPED="artifact${EXT}"
  case "$DIR" in
    *"/s${SPRINT}") SUGGEST="${DIR}/${STRIPPED}" ;;
    *)              SUGGEST="${DIR}/s${SPRINT}/${STRIPPED}" ;;
  esac
  return 0
}

# ---------------------------------------------------------------------------
# BASH BRANCH (PostToolUse). See the contract above. Every exit here is a fail-open
# unless a path was newly claimed.
# ---------------------------------------------------------------------------
if [ "$TOOL_NAME" = "Bash" ]; then
  # Every string the call carries: the command, and each string anywhere inside
  # `tool_response` (a string, or an object such as {stdout, stderr}). Strings, never
  # `tostring`: JSON escaping glues `\n` onto the next word and hides a line-initial token.
  TEXT="$(printf '%s' "$INPUT" | jq -r 'select(.hook_event_name == "PostToolUse")
    | [(.tool_input.command // empty | strings), (.tool_response // empty | .. | strings)]
    | join("\n")' 2>/dev/null)"
  [ -n "$TEXT" ] || exit 0

  CONFIG="$PROJECT_DIR/scripts/ai-dlc/artifact-path-config.sh"
  [ -r "$CONFIG" ] || exit 0
  TOKEN_RE="$(bash "$CONFIG" --token-re 2>/dev/null)" || exit 0
  [ -n "$TOKEN_RE" ] || exit 0

  # PREFILTER, BEFORE ANY `git` CALL: a call whose text carries no token-bearing word
  # cannot name a blamed basename.
  # A word that IS a well-formed slot (`s326` out of `.../s326/x.md`) is the grammar's own
  # form and does not pass. SLOT_RE is resolved only once a token-bearing word exists, so
  # a call with none starts no second resolver. Captured, never `grep -q` fed by a pipe;
  # grep's exit 1 (nothing selected) and 2 (error) both exit 0.
  WORDS="$(tr -cs '0-9a-zA-Z._-' '\n' <<<"$TEXT")"
  HITS="$(grep -E "$TOKEN_RE" <<<"$WORDS")" || exit 0
  SLOT_RE="$(bash "$CONFIG" --slot-re 2>/dev/null)" || exit 0
  [ -n "$SLOT_RE" ] || exit 0
  grep -vE "$SLOT_RE" <<<"$HITS" >/dev/null || exit 0

  command -v git >/dev/null 2>&1 || exit 0
  SCAN_ROOTS="$(bash "$CONFIG" --scan-roots --root "$PROJECT_DIR" 2>/dev/null)" || exit 0
  [ -n "$SCAN_ROOTS" ] || exit 0

  set --
  while IFS= read -r r; do
    [ -n "$r" ] || continue
    set -- "$@" ":(literal)$r"
  done <<EOF
$SCAN_ROOTS
EOF
  [ "$#" -gt 0 ] || exit 0

  # The untracked, non-ignored set. A failed listing is a fail-open BEFORE the prune,
  # or an empty answer would read as "every marked path is gone".
  UNTRACKED="$(set -o pipefail
    git -C "$PROJECT_DIR" ls-files -o --exclude-standard -z -- "$@" 2>/dev/null | tr '\000' '\n')" || exit 0

  MARKS="$(git -C "$PROJECT_DIR" rev-parse --git-path ai-dlc-artifact-path-reported 2>/dev/null)" || exit 0
  [ -n "$MARKS" ] || exit 0
  case "$MARKS" in
    /*) ;;
    *) MARKS="$PROJECT_DIR/$MARKS" ;;
  esac

  # Prune: a marker whose recorded path is no longer untracked-present is removed, so a
  # file recreated under the same name is reported again.
  NL='
'
  if [ -d "$MARKS" ]; then
    for m in "$MARKS"/*; do
      [ -d "$m" ] || continue
      mp=""
      [ -r "$m/path" ] && IFS= read -r mp < "$m/path"
      if [ -n "$mp" ]; then
        case "$NL$UNTRACKED$NL" in *"$NL$mp$NL"*) continue ;; esac
      fi
      rm -f "$m/path"
      rmdir "$m" 2>/dev/null
    done
  fi

  # Single-quote one word for the remedy command, so a path with a blank or a quote
  # is one argument.
  ai_dlc_apg_q() { local s="$1" q="'" e="'\\''"; printf "'%s'" "${s//$q/$e}"; }

  REPORT=""
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    [ -f "$PROJECT_DIR/$p" ] || continue
    b="${p##*/}"
    # Attribution: the basename must appear in this call's own text.
    case "$TEXT" in *"$b"*) ;; *) continue ;; esac
    ai_dlc_apg_classify "$p" || continue
    # Report once: claim by an atomic mkdir; a failed claim means already reported.
    mkdir -p "$MARKS" 2>/dev/null || exit 0
    k="$(cksum <<<"$p")"
    k="${k// /-}"
    mkdir "$MARKS/$k" 2>/dev/null || continue
    # A failed marker write releases this claim and stops claiming; paths already
    # claimed in this call are still reported.
    if ! printf '%s\n' "$p" 2>/dev/null > "$MARKS/$k/path"; then
      rm -f "$MARKS/$k/path" 2>/dev/null
      rmdir "$MARKS/$k" 2>/dev/null
      break
    fi
    REPORT="${REPORT}- ${p} -> ${SUGGEST}    remedy: mkdir -p $(ai_dlc_apg_q "${SUGGEST%/*}") && mv $(ai_dlc_apg_q "$p") $(ai_dlc_apg_q "$SUGGEST")${NL}"
  done <<EOF
$UNTRACKED
EOF
  [ -n "$REPORT" ] || exit 0

  reason="AI/DLC artifact-path guard: rule 2 of \`artifact-path-grammar.md\` reserves the \`s<N>/\` DIRECTORY as the only sprint slot. These untracked files under a declared scan root, named by this Bash call, put the sprint in the BASENAME:
${REPORT}If YOUR call created a file listed here, move it now with the remedy beside it (plain \`mv\`: the file is untracked; never \`git mv\`), and cite the new path wherever you cite it. If another agent created it, leave it alone and report it to the lead. The call already ran; nothing was undone. Each path is reported once; the consumer pre-push (\`validate-artifact-paths.sh\`) refuses any that is committed under its blamed name."

  jq -n --arg reason "$reason" '{decision: "block", reason: $reason}'
  exit 0
fi

# ---------------------------------------------------------------------------
# WRITE BRANCH (PreToolUse).
# ---------------------------------------------------------------------------

# ---------------------------------------------------------------------------
# Target path -> project-relative. Same normalisation as ai-dlc-core-guard.sh:
# an absolute path outside the project is not ours to judge.
# ---------------------------------------------------------------------------
TARGET="$(printf '%s' "$INPUT" | jq -r '.tool_input.file_path // empty' 2>/dev/null)"
[ -n "$TARGET" ] || exit 0

# COLLAPSE `//` BEFORE THE PREFIX TEST, not only after it: a doubled slash at the project
# BOUNDARY (`$PROJECT_DIR//docs/...`) defeats the `"$PROJECT_DIR"/*` match itself.
REL="$(printf '%s' "${TARGET#./}" | sed 's|//*|/|g')"
case "$REL" in
  "$PROJECT_DIR"/*) REL="${REL#"$PROJECT_DIR"/}" ;;
  /*)
    abs="$(cd "$PROJECT_DIR" 2>/dev/null && pwd)"
    case "$REL" in
      "$abs"/*) REL="${REL#"$abs"/}" ;;
      *) exit 0 ;;
    esac ;;
esac

# NORMALISE `//`, `/./` AND `/../` BEFORE THE SCAN-ROOT TEST, or the test answers about a
# string rather than about a location (`docs/plans/../reviews/s312-x.md` resolves INTO
# `docs/reviews`). This normalises rather than refusing: a path that walks ABOVE the
# project is left with leading `../` segments, matches no scan root, and takes the fail-open
# exit below, which is the correct answer for a path outside the tree.
while :; do
  case "$REL" in
    *//*)   REL="$(printf '%s' "$REL" | sed 's|//*|/|g')" ;;
    ./*)    REL="${REL#./}" ;;
    */./*)  REL="$(printf '%s' "$REL" | sed 's|/\./|/|g')" ;;
    */../*) REL="$(printf '%s' "$REL" | sed -E 's|(^\|/)[^/]+/\.\./|\1|')" ;;
    *) break ;;
  esac
done

# ---------------------------------------------------------------------------
# The resolver is the single home of the scan roots and the token expression.
# It is a SIBLING of the shipped scripts directory in the consumer layout.
# Any refusal from it is a fail-open: a guard that cannot resolve the grammar
# must not invent one.
# ---------------------------------------------------------------------------
CONFIG="$PROJECT_DIR/scripts/ai-dlc/artifact-path-config.sh"
[ -r "$CONFIG" ] || exit 0

# THE SCAN-ROOT TEST COMES FIRST: most `Write` calls target no scan root, so only
# `--scan-roots` is resolved before the path is known to be this hook's subject.
SCAN_ROOTS="$(bash "$CONFIG" --scan-roots --root "$PROJECT_DIR" 2>/dev/null)" || exit 0
[ -n "$SCAN_ROOTS" ] || exit 0

# Under a declared scan root? A path the enforcement never reads is not ours.
UNDER=0
while IFS= read -r r; do
  [ -n "$r" ] || continue
  case "$REL" in "$r"/*) UNDER=1; break ;; esac
done <<EOF
$SCAN_ROOTS
EOF
[ "$UNDER" -eq 1 ] || exit 0

TOKEN_RE="$(bash "$CONFIG" --token-re 2>/dev/null)" || exit 0
[ -n "$TOKEN_RE" ] || exit 0
SLOT_RE="$(bash "$CONFIG" --slot-re 2>/dev/null)" || exit 0
[ -n "$SLOT_RE" ] || exit 0

# ---------------------------------------------------------------------------
# A GITIGNORED PATH IS NOT THIS GUARD'S SUBJECT, AND DENYING ONE IS UNAPPEALABLE.
#
# `validate-artifact-paths.sh`'s `$TMP/paths` loop builds its corpus with `git ls-files` — the TRACKED
# set. This hook's corpus is whatever an agent hands to `Write`. Those differ by exactly the
# ignored set, and the difference runs in the dangerous direction: for an ignored path the
# batched arm can never render a verdict, so a deny here is the ONLY verdict and there is no
# later gate to appeal to or to confirm it. (The Bash branch excludes the same set through
# `ls-files --exclude-standard`.)
#
# FAIL-OPEN, AS EVERYWHERE ELSE HERE: `git` absent, not a work tree, or any non-0/1 status
# leaves the path judged. `check-ignore` exits 0 when the path IS ignored, 1 when it is not.
# ---------------------------------------------------------------------------
if command -v git >/dev/null 2>&1; then
  git -C "$PROJECT_DIR" check-ignore -q -- "$REL" 2>/dev/null && exit 0
fi

ai_dlc_apg_classify "$REL" || exit 0

reason="${REL} puts the sprint in the BASENAME, and \`artifact-path-grammar.md\` rule 2 reserves the \`s<N>/\` DIRECTORY as the only sprint slot. Write it to \`${SUGGEST}\` instead. This is refused at the keystroke deliberately: the batched arm (\`validate-artifact-paths.sh\`, consumer pre-push) would not see it until \`git push\`, which on the measured episode was after the file had been committed, merged, and cited by name as established evidence in three other artifacts -- so the remedy there is a rename PLUS an edit to everything that quoted it. A basename carrying the sprint also makes every later reader search for the file, and search means sorting by mtime. If this path is genuinely not a sprint artifact, it does not belong under a declared scan root; if it names TWO sprints, this guard does not fire at all and the pre-push arm reports it for a human."

ctx="AI/DLC artifact-path guard: rule 2 of artifact-path-grammar.md -- the reserved s<N>/ directory is the only sprint slot, and a basename carrying the sprint is a violation. This hook denies ONLY a Write whose own BASENAME carries the token; a path blamed on an ancestor DIRECTORY fails open, because that directory was not named in this call and has two legal remedies (move the slot, or declare the deeper area). The suggested destination is composed from the sprint the basename already names, not from a search. The grammar, the scan roots and the token expression are resolved from scripts/ai-dlc/artifact-path-config.sh, never restated here."

# PROVENANCE MARKER -- the library is a SIBLING in both layouts (core/hooks/,
# .claude/hooks/), so this is a same-directory read and never a walk up from a
# resolved path. Fail-open: a hook that cannot mark its output still emits it.
_AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
ctx="$(ai_dlc_provenance_wrap ai-dlc-artifact-path-guard PreToolUse "$ctx")"

jq -n --arg reason "$reason" --arg ctx "$ctx" '{
  hookSpecificOutput: {
    hookEventName: "PreToolUse",
    permissionDecision: "deny",
    permissionDecisionReason: $reason,
    additionalContext: $ctx
  }
}'
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
apg_main "$@"
