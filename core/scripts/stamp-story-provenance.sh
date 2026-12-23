#!/usr/bin/env bash
# stamp-story-provenance.sh — the MECHANICAL WRITER of the terminal-pass residue on story files.
#
# Usage: ./scripts/ai-dlc/stamp-story-provenance.sh --terminal <terminal-adversarial-pass-file> \
#          <story-file> [<story-file> ...]
#        ./scripts/ai-dlc/stamp-story-provenance.sh --terminal <pass> --check <story-file> ...
#
# Check 17's story-readiness gate REQUIRES a SKILL_INVOCATION_PROVENANCE block on EVERY story
# file (validate-provenance-block.sh --require-skill ai-dlc-adversary-review, per story; a folded
# bug-fix story's one-shot stamp is read under --require-skill bmad-review). That
# block used to be TRANSCRIBED ONTO the story BY HAND, "per the S290/S291 precedent" — and it
# drifted exactly as a hand-copied schema always does: sprint 291's stories dropped artifact_sha,
# sprint 292's kept it, and each carried a different free-text `#` comment the parser silently
# ignores. A mandated, machine-READ artifact with a precedent-AUTHORED write side.
#
# This is the write side, made mechanical. Every batch-invariant field
# (invoked_at/tool_use_id/mode/lead_role/findings_*/verdict) is COPIED VERBATIM from the
# terminal pass — the single source of truth for what the convergence cycle concluded. The
# `skill` field is the one exception: it is written under its CURRENT name, normalised through
# the schema's superseded_skills, and a lens-pinned current name also gets the lens its old name
# implied (`lens_pins`). A superseded name is accepted on READ only and is never written. The only
# per-story fields are `artifact` (the story path) and `artifact_sha` (computed here). Nothing is
# authored; the lead invents nothing. Re-running is idempotent: the sha is taken over the story
# BODY with any existing provenance block stripped, so a stamp never notarizes itself.
#
# THE SCHEMA IS NOT IN THIS FILE. Envelope, field order, and the `story-provenance` profile are
# loaded from schemas/provenance-block.json — the same file validate-provenance-block.sh (the
# reader) loads, and the same file this script's own `--check` mode (the cross-check) re-reads.
# Add a field to the profile there and it appears in the writer, the reader, and the cross-check
# at once.
#
# SAFETY: refuses to stamp unless the terminal pass is EXIT_CONDITION_MET. Stamping a story with
# an unconverged verdict would notarize a cycle that has not closed — the opposite of the
# gate's intent. Exit codes: 0 wrote (or --check: all current); 1 error / --check drift; 2 usage.

sp_main() {
set -u

# --profile selects which schema profile governs the stamp. Two ship:
#
#   story-provenance      (default) the CONVERGENCE cycle's terminal-pass residue. Pinned to
#                         ai-dlc-adversary-review, and `verdict` is batch-invariant, so the
#                         EXIT_CONDITION_MET guard below applies exactly as it always has.
#   bug-story-provenance  the ONE-SHOT residue for a bug-fix story. Pinned to bmad-review (its
#                         adversarial lens; stamped `lens: adversarial`). A terminal pass citing
#                         the pre-6.11 name bmad-review-adversarial-general is accepted and
#                         stamped under bmad-review. It carries NO `verdict` — a one-shot
#                         stamps none (team-roles/adversary.md; Check 24 self-skips
#                         bug-investigation for the same reason), so requiring EXIT_CONDITION_MET
#                         would demand a field the producer is forbidden to write.
#
# The guard is DERIVED from the profile, never from a flag: a profile whose batch_invariant
# carries `verdict` demands EXIT_CONDITION_MET, and one that does not REFUSES a terminal pass
# carrying a verdict at all. So neither door can be used to enter the other, and adding a third
# profile cannot silently inherit the wrong rule.
TERMINAL=""
SERIES=""
TOOL_USE_ID=""
CHECK_ONLY="no"
PROFILE_NAME="story-provenance"
PRINT_SCHEMA="no"
STORIES=()

while [[ $# -gt 0 ]]; do _args_left=$#
    case "$1" in
        --terminal) TERMINAL="${2:-}"; shift 2 ;;
        --series)   SERIES="${2:-}"; shift 2 ;;
        --profile)  PROFILE_NAME="${2:-}"; shift 2 ;;
        --tool-use-id) TOOL_USE_ID="${2:-}"; shift 2 ;;
        --check)    CHECK_ONLY="yes"; shift ;;
        # Print the schema this writer WOULD load, then exit. Diagnostic, and the reason it
        # exists: the install mapping splits the writer from the schema — core/scripts/<x> lands
        # at <root>/scripts/ai-dlc/<x> while core/schemas/ lands at <root>/.claude/schemas/ — so
        # "walk up from the writer" is right in the distribution and wrong on every consumer.
        # A caller that needs the schema path must not re-derive it; the chain below is the one
        # home for that answer, and a second copy is a resolver fork waiting to happen.
        --print-schema) PRINT_SCHEMA="yes"; shift ;;
        --) shift; while [[ $# -gt 0 ]]; do STORIES+=("$1"); shift; done ;;
        -*) echo "ERROR: unknown argument: $1" >&2; exit 2 ;;
        *)  STORIES+=("$1"); shift ;;
    esac; [ "$#" -lt "$_args_left" ] || { echo "ERROR: $1 needs a value" >&2; exit 2; }
done

# --series <prefix> resolves the TERMINAL pass itself — the highest p<N> in the series — so the
# gate names "the terminal pass" the way Check 24 does (--series <path-prefix>, validate-
# adversarial-convergence.sh): ONE glob `"<prefix>"*`, minus the repair and resolution files that
# Check 24 excludes by name (`*-resolution-p*`, `*-repair-p*`, `*-repair-*`), so a repair pass
# `<stem>-adversarial-p2-repair-p7.md` or a `<stem>-adversarial-resolution-p9.md` never outranks
# the real terminal pass. N is the trailing p<N> of the file name; Check 24 orders by the last
# (pass|p)<N> token, and this writer reads only `p<N>.md` files. Highest p-number wins; a series
# with a gap or a dead-cycle tail is Check 24's problem, not this writer's. Every spelling of the
# prefix resolves: `<stem>-adversarial`, `<stem>-adversarial-` and `<stem>-adversarial-p`.
if [[ -n "$SERIES" && -z "$TERMINAL" ]]; then
    best_n=-1
    for f in "${SERIES}"*.md; do
        [[ -f "$f" ]] || continue
        case "$(basename "$f")" in
            *-resolution-p*|*-repair-p*|*-repair-*) continue ;;
        esac
        n="$(printf '%s' "$f" | sed -nE 's/.*p([0-9]+)\.md$/\1/p')"
        [[ -n "$n" ]] || continue
        if (( n > best_n )); then best_n="$n"; TERMINAL="$f"; fi
    done
    if [[ -z "$TERMINAL" ]]; then
        echo "ERROR: --series '$SERIES' matched no <prefix>*p<N>.md pass file (prefix forms: <stem>-adversarial, <stem>-adversarial-, <stem>-adversarial-p; repair and resolution files are excluded)." >&2
        exit 1
    fi
fi

if [[ "$PRINT_SCHEMA" != "yes" ]]; then
    if [[ -z "$TERMINAL" || ${#STORIES[@]} -eq 0 ]]; then
        echo "usage: ./scripts/ai-dlc/stamp-story-provenance.sh (--terminal <pass-file> | --series <prefix>, e.g. <stem>-adversarial[-[p]]) [--profile <name>] [--check] <story-file>... | --print-schema" >&2
        exit 2
    fi
    [[ -f "$TERMINAL" ]] || { echo "ERROR: terminal pass file not found: $TERMINAL" >&2; exit 1; }
fi

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. This script runs from three layouts:
#   <root>/core/scripts/X      distribution
#   <root>/scripts/ai-dlc/X    consumer, v0.126.0+
#   <root>/scripts/X           consumer, pre-v0.126.0
# and no fixed hop count fits all three. v0.126.0 moved the validators one level
# deeper, which silently turned every `dirname $0/..` root into <root>/scripts —
# here that put .claude/schemas/ out of reach and every invocation failed closed.
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. Duplication is correct
# here. core/fixtures/validator-path-resolution asserts both layouts agree.
ai_dlc_resolve_root() {
    local d="$1"
    while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
        if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
            printf '%s\n' "$d"; return 0
        fi
        d="$(dirname "$d")"
    done
    return 1
}
SP_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SP_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$SP_ROOT" ] || SP_ROOT="$(ai_dlc_resolve_root "$SP_SCRIPT_DIR" || true)"
[ -n "$SP_ROOT" ] || SP_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$SP_ROOT" ] || SP_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$SP_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${SP_SCRIPT_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

# The schema belongs to the INSTALL, not to whatever project AI_DLC_PROJECT_ROOT points at. An
# override naming a root with no .claude/schemas/ found nothing above and failed closed, although
# the schema sat beside this script the whole time. So the install root, walked up from this
# script's own directory, is the last candidate. LAST, and in the reader too: first would make this
# writer load the install's schema while validate-provenance-block.sh loads an override root's own,
# and the reader would refuse the stamp. An empty walk answer is skipped, never turned into
# /.claude/schemas/ at the filesystem root.
# The whole chain is the READER's order — root core/, root .claude/, script-relative, install — so
# both programs pick the same file under every override. Script-relative first made this writer load
# core/schemas/ in the distribution while the reader loaded an override root's own copy, and the
# reader refused the stamp (BL-302).
SP_INSTALL_ROOT="$(ai_dlc_resolve_root "$SP_SCRIPT_DIR" || true)"
SP_INSTALL_SCHEMA=""
[ -n "$SP_INSTALL_ROOT" ] && SP_INSTALL_SCHEMA="$SP_INSTALL_ROOT/.claude/schemas/provenance-block.json"
SCHEMA=""
for cand in \
    "${SP_ROOT:-/nonexistent}/core/schemas/provenance-block.json" \
    "${SP_ROOT:-/nonexistent}/.claude/schemas/provenance-block.json" \
    "$SP_SCRIPT_DIR/../schemas/provenance-block.json" \
    "$SP_INSTALL_SCHEMA"; do
    [ -n "$cand" ] && [ -f "$cand" ] && { SCHEMA="$cand"; break; }
done
if [ -z "$SCHEMA" ]; then
    echo "FAIL: schemas/provenance-block.json not found. The schema is the source of truth;" >&2
    echo "      this writer has no built-in copy and will not guess. Reinstall ai-dlc." >&2
    exit 1
fi

if [[ "$PRINT_SCHEMA" == "yes" ]]; then
    printf '%s\n' "$SCHEMA"
    exit 0
fi

SP_ROOT_FOR_PY="$SP_ROOT" python3 - "$SCHEMA" "$TERMINAL" "$CHECK_ONLY" "$TOOL_USE_ID" "$PROFILE_NAME" "${STORIES[@]}" <<'PYEOF'
import hashlib
import json
import os
import re
import sys

schema_path = sys.argv[1]
terminal_path = sys.argv[2]
check_only = sys.argv[3] == "yes"
tool_use_id_override = sys.argv[4] or None
profile_name = sys.argv[5]
story_paths = sys.argv[6:]

with open(schema_path, "r", encoding="utf-8") as fh:
    S = json.load(fh)

ENV = S["envelope"]
OPEN, CLOSE, MARKER = ENV["open"], ENV["close"], ENV["marker"]
if profile_name not in S["profiles"] or profile_name.startswith("$"):
    known = ", ".join(k for k in S["profiles"] if not k.startswith("$"))
    print(f"FAIL: --profile '{profile_name}' is not a profile in the schema. Known: {known}.", file=sys.stderr)
    sys.exit(2)
PROFILE = S["profiles"][profile_name]
ORDER = PROFILE["fields"]
PIN = PROFILE.get("pin", {})
REQUIRE = set(PROFILE.get("require", []))
PER_STORY = set(PROFILE.get("per_story", []))

BLOCK_RE = re.compile(re.escape(OPEN) + r"\s*\n(.*?)\n\s*" + re.escape(CLOSE), re.DOTALL)
# A whole envelope (open..close), used to STRIP existing blocks before hashing/rewriting.
WHOLE_RE = re.compile(re.escape(OPEN) + r".*?" + re.escape(CLOSE), re.DOTALL)
MARKER_RE = re.compile(re.escape(MARKER))


def parse_block(text):
    """Mirror validate-provenance-block.sh's parser: flat key: value, indented continuation,
    whole-line and trailing ' #' comments stripped."""
    fields, last = {}, None
    for raw in text.splitlines():
        s = raw.strip()
        if not s or s.startswith("#"):
            continue
        if re.match(r"^\s+", raw) and last is not None:
            fields[last] = f"{fields[last]} {s}".strip()
            continue
        m = re.match(r"^([a-z_]+):\s*(.*?)\s*$", raw)
        if not m:
            return None
        k, v = m.group(1), re.sub(r"\s+#.*$", "", m.group(2)).strip()
        fields[k] = v
        last = k
    return fields


def body_sha(text):
    """sha256 over the story BODY: every provenance block removed, trailing whitespace of the
    remainder normalized to a single final newline. Writer and cross-check MUST agree byte-for-byte,
    so the normalization lives in one function copied verbatim into both."""
    stripped = WHOLE_RE.sub("", text)
    stripped = stripped.rstrip() + "\n"
    return hashlib.sha256(stripped.encode("utf-8")).hexdigest()


# --- read the terminal pass (the single source of truth) ---
with open(terminal_path, "r", encoding="utf-8") as fh:
    tcontent = fh.read()
tblocks = BLOCK_RE.findall(tcontent)
if not tblocks:
    extra = " (a MARKER is present but unparseable — malformed envelope)" if MARKER_RE.search(tcontent) else ""
    print(f"FAIL: terminal pass {terminal_path} carries no parseable provenance block{extra}.", file=sys.stderr)
    sys.exit(1)
tfields = parse_block(tblocks[-1])
if tfields is None:
    print(f"FAIL: terminal pass {terminal_path}'s provenance block is malformed.", file=sys.stderr)
    sys.exit(1)

# THE PIN COMPARE IS ALIAS-AWARE, THROUGH THE SCHEMA'S superseded_skills, IN BOTH DIRECTIONS --
# the same set validate-provenance-block.sh's `--require-skill` accepts. A terminal pass written
# under the pre-rename name is a correct record of a correct run, and a profile pinned on the old
# name (a consumer override) must accept a current-name pass.
_SUP = {k: v for k, v in S.get("superseded_skills", {}).items() if not k.startswith("$")}
_LENS = {k: v for k, v in S.get("lens_pins", {}).items() if not k.startswith("$")}


def accepted_skills(name):
    return {name} | {v for k, v in _SUP.items() if k == name} | {k for k, v in _SUP.items() if v == name}


def canonical_skill(name):
    """The name a NEW record is written under: a superseded name maps to its current one."""
    return _SUP.get(name, name)


if tfields.get("skill") not in accepted_skills(PIN["skill"]):
    print(
        f"FAIL: terminal pass cites skill '{tfields.get('skill')}', expected '{PIN['skill']}'"
        f" (or a superseded name for it: {', '.join(sorted(accepted_skills(PIN['skill']) - {PIN['skill']})) or 'none'}).",
        file=sys.stderr,
    )
    sys.exit(1)

# A SCHEMA THAT LOST ITS LENS PIN IS REFUSED HERE EXACTLY AS THE READER REFUSES IT, with the same
# exit (2) and the same message stem. Without the pin this writer stamped `skill: bmad-review` with
# no lens -- a block validate-provenance-block.sh declines to judge under that same schema.
if PIN["skill"] in ("bmad-review", "bmad-review-adversarial-general") and _LENS.get("bmad-review") != "adversarial":
    print(
        f"FAIL: profile '{profile_name}' pins {PIN['skill']}, which needs the schema's lens_pins to "
        f"map bmad-review to adversarial, and {schema_path} does not (lens_pins: {_LENS}). Refusing "
        f"to stamp a block the reader would refuse to judge.",
        file=sys.stderr,
    )
    sys.exit(2)

# THE LENS, WHERE THE CURRENT SKILL RUNS MANY. The writer refuses exactly what the reader refuses
# (see tool_use_id below): a current-name pass with no `lens: <value>` would stamp a story block
# validate-provenance-block.sh then fails under the lens rule, which is a wedge rather than a loop.
_t_canon = canonical_skill(tfields.get("skill"))
if _t_canon in _LENS and tfields.get("skill") == _t_canon and tfields.get("lens") != _LENS[_t_canon]:
    print(
        f"FAIL: terminal pass cites {_t_canon} with lens '{tfields.get('lens', '')}', and a pin on "
        f"{_t_canon} requires lens: {_LENS[_t_canon]}. {_t_canon} runs many lenses; a block that "
        f"does not name the {_LENS[_t_canon]} lens does not say that evaluation ran. Add "
        f"`lens: {_LENS[_t_canon]}` to the terminal pass's block, then re-stamp.",
        file=sys.stderr,
    )
    sys.exit(1)
# The verdict rule is DERIVED from the profile, not from a flag — see the --profile comment
# above. A profile carrying `verdict` in batch_invariant is a CONVERGENCE profile and demands
# EXIT_CONDITION_MET. A profile without it is a ONE-SHOT profile, where a verdict is a field the
# producer is forbidden to write, so a terminal pass carrying one is the WRONG pass: refuse it
# rather than drop the field, or a convergence pass could be laundered onto a story through the
# one-shot door with its verdict silently discarded.
if "verdict" in PROFILE.get("batch_invariant", []):
    if tfields.get("verdict") != "EXIT_CONDITION_MET":
        print(
            f"FAIL: terminal pass verdict is '{tfields.get('verdict')}', not EXIT_CONDITION_MET. "
            f"Refusing to stamp: a story residue must notarize a CONVERGED cycle. Run more passes "
            f"(or resolve the hard block) until the terminal pass is EXIT_CONDITION_MET, then re-stamp.",
            file=sys.stderr,
        )
        sys.exit(1)
elif tfields.get("verdict"):
    print(
        f"FAIL: profile '{profile_name}' is a ONE-SHOT profile and its terminal pass must carry no "
        f"verdict, but this one stamps '{tfields.get('verdict')}'. A verdict means a CONVERGENCE "
        f"pass was passed to the one-shot door; stamp it with the convergence profile instead.",
        file=sys.stderr,
    )
    sys.exit(1)

# The batch-invariant values, copied verbatim from the terminal pass -- EXCEPT the skill name.
invariant = {k: tfields[k] for k in PROFILE["batch_invariant"] if k in tfields and tfields[k] != ""}

# THE ALIAS IS READ-ONLY BY CONSTRUCTION: no new record is written under a superseded name. A
# terminal pass citing the old name is stamped with the CURRENT name, and where the current name
# is a lens pin, with the lens the old name implied. This is the one line that turns an accepted
# alias into a written one, so it is the line to mutate (a verbatim copy here re-emits the old name).
def normalise_skill(inv):
    if "skill" in inv:
        inv["skill"] = canonical_skill(inv["skill"])
        if inv["skill"] in _LENS and "lens" in PROFILE["batch_invariant"]:
            inv["lens"] = _LENS[inv["skill"]]
    return inv


# The verbatim copy is kept ONLY for --check's read side: a story stamped before the rename
# carries the old name, and re-deriving it under the current name would read a correct historical
# stamp as drift. It is never rendered for writing.
legacy_invariant = dict(invariant)
invariant = normalise_skill(invariant)

# tool_use_id is the one batch-invariant field the terminal pass often CANNOT self-report: a
# subagent cannot observe the Agent tool_use_id that spawned it, so the pass file may carry a
# placeholder until it is recovered from the session transcript. Copying that placeholder onto
# every story would stamp a schema-INVALID block (and the reader would reject it downstream). So:
# validate the value against the schema's tool_use_id pattern; an explicit --tool-use-id override
# wins (a single verifiable token, recovered from the transcript — the sanctioned mitigation); and
# if neither the pass file nor the override yields a WELL-FORMED toolu_ id, REFUSE rather than
# propagate a placebo. The cure belongs in the SoR: backfill the terminal pass's tool_use_id, then
# re-stamp.
#
# WHAT THIS DOES NOT DO. The test below is the schema's charset pattern and nothing more, so it
# catches the placeholder SHAPES the pattern already excludes (empty, `toolu_`, `toolu_...`, and
# every marker shorter than six chars) and does NOT catch a well-formed invention such as
# `toolu_PLACEHOLDER` or `toolu_aaaaaaaa`. Nothing here — or in the reader — checks the id against
# a transcript, so neither side can tell a recovered id from a plausible one. Say "well-formed",
# never "real": this comment previously claimed the latter, which is how a shape check comes to be
# trusted as proof. Binding the id to a cited transcript — the way transcript_path is bound by
# validate-retro-evidence.sh — is the only thing that would make it evidence.
TID_RE = S["patterns"]["tool_use_id"]
tid = tool_use_id_override or invariant.get("tool_use_id", "")

# The WRITER refuses exactly what the READER refuses, resolved from the same schema field.
# The pattern alone is not that: it is a CHARSET test, and a placeholder literal clears it by
# construction — so the stamper wrote onto every story a value validate-provenance-block.sh
# then rejected, which is a wedge rather than a closed loop. Measured on both halves: the
# writer stamped `toolu_PLACEHOLDER` and `toolu_PLACEHOLDER_LEAD_TO_FILL` while the reader
# refused both. Read `forbidden` and `forbidden_match` off the same field the reader reads,
# rather than restating the list here — a second copy of a list is a copy that drifts, and the
# drift would reopen precisely this gap.
_tid_spec = next((f for f in S["fields"] if f["name"] == "tool_use_id"), {})
_tid_forbidden = _tid_spec.get("forbidden") or []
_tid_match = _tid_spec.get("forbidden_match", "exact")
if _tid_forbidden and _tid_match not in ("exact", "prefix_ci"):
    print(
        f"FAIL: the schema declares forbidden_match {_tid_match!r} on tool_use_id, which this "
        f"stamper does not implement. Refusing to stamp rather than falling back to a weaker "
        f"rule than the reader applies.",
        file=sys.stderr,
    )
    sys.exit(1)
if _tid_match == "prefix_ci":
    _tid_is_placeholder = any(tid.lower().startswith(f.lower()) for f in _tid_forbidden)
else:
    _tid_is_placeholder = tid in _tid_forbidden

if not re.match(TID_RE, tid) or _tid_is_placeholder:
    src = "the --tool-use-id override" if tool_use_id_override else f"terminal pass {terminal_path}"
    why = (
        "is a placeholder literal the schema forbids"
        if _tid_is_placeholder
        else "is not a valid toolu_ id"
    )
    print(
        f"FAIL: tool_use_id from {src} {why} ({tid!r}). The terminal pass could "
        f"not self-report its Agent-dispatch id (the tool_use_id self-introspection defect), so the "
        f"SoR still holds a placeholder. Recover the terminal Agent-dispatch tool_use_id from the "
        f"session transcript and either backfill it into {terminal_path} or pass it as "
        f"--tool-use-id <toolu_...>. Refusing to stamp a malformed id onto the stories.",
        file=sys.stderr,
    )
    sys.exit(1)
invariant["tool_use_id"] = tid

# If the SoR (terminal pass) still held a placeholder and we were handed the recovered id, correct
# the SoR ONCE — backfill the pass file's tool_use_id line inside its block. This mechanizes the
# hand-recovery the lead does today, and it is what lets the gate's --check run override-free: after
# a real stamp the pass file holds the real id, so --check re-derives it with nothing threaded in.
if not check_only and tfields.get("tool_use_id") != tid:
    def _backfill(m):
        return re.sub(r"(?m)^tool_use_id:.*$", f"tool_use_id: {tid}", m.group(0), count=1)
    new_tcontent = WHOLE_RE.sub(_backfill, tcontent, count=1)
    if new_tcontent != tcontent:
        with open(terminal_path, "w", encoding="utf-8") as fh:
            fh.write(new_tcontent)
        print(f"  backfilled tool_use_id in the terminal pass (SoR): {terminal_path}")


# A ONE-SHOT reviewed ONE story, and its `artifact:` names it. Check 17 routes a folded bug-fix
# story to this profile's lighter arm BY that field, so the field is the declaration and the
# story may not choose it: without this bind any story at all could be stamped, and then checked,
# through a one-shot that reviewed a different one. A convergence pass names the stories
# DIRECTORY and is bound by its own series instead, so the bind is keyed on the same profile
# property as the verdict rule above and never applies to it.
#
# The field is written by the one-shot's subagent as a project-root-relative path; the gate
# passes the story however it was invoked. So a candidate is taken as given (absolute), against
# the working directory, and against the project root, and the bind holds when any of them is
# the same file as the story. A field naming no file, or naming another story, refuses.
def artifact_binds(story_path):
    ref = tfields.get("artifact", "")
    if not ref:
        return False
    target = os.path.realpath(story_path)
    bases = [os.getcwd()]
    if os.environ.get("SP_ROOT_FOR_PY"):
        bases.append(os.environ["SP_ROOT_FOR_PY"])
    cands = [ref] if os.path.isabs(ref) else [os.path.join(b, ref) for b in bases]
    return any(os.path.exists(c) and os.path.realpath(c) == target for c in cands)


if "verdict" not in PROFILE.get("batch_invariant", []):
    unbound = [sp for sp in story_paths if not artifact_binds(sp)]
    if unbound:
        print(
            f"FAIL: terminal one-shot {terminal_path} reviewed "
            f"'{tfields.get('artifact', '')}', which is not the story being "
            f"{'checked' if check_only else 'stamped'}: {', '.join(unbound)}. A one-shot binds "
            f"only the story its artifact field names; that field is what routes a story to this "
            f"profile, so a story it does not name cannot take this profile's arm.",
            file=sys.stderr,
        )
        sys.exit(1)


legacy_invariant["tool_use_id"] = tid


def render(story_path, sha, inv=None):
    vals = dict(invariant if inv is None else inv)
    vals["artifact"] = story_path
    vals["artifact_sha"] = sha
    lines = [OPEN]
    for name in ORDER:
        if name in PER_STORY:
            lines.append(f"{name}: {vals[name]}")
        elif name in vals:
            lines.append(f"{name}: {vals[name]}")
    lines.append(CLOSE)
    return "\n".join(lines)


drift = []
wrote = []
for sp in story_paths:
    try:
        with open(sp, "r", encoding="utf-8") as fh:
            content = fh.read()
    except OSError as exc:
        print(f"FAIL: cannot read story file {sp}: {exc}", file=sys.stderr)
        sys.exit(1)

    sha = body_sha(content)
    block = render(sp, sha)
    body = WHOLE_RE.sub("", content).rstrip() + "\n"
    new_content = body + "\n" + block + "\n"

    # A story stamped BEFORE the rename, from the same terminal pass, carries the verbatim old name
    # and is current too: --check accepts that rendering on READ, and this writer never emits it.
    if check_only and content == body + "\n" + render(sp, sha, legacy_invariant) + "\n":
        continue

    if check_only:
        # Missing every required field, wrong value, or a stale sha all read as drift.
        if new_content != content:
            existing = BLOCK_RE.findall(content)
            cur = parse_block(existing[-1]) if existing else None
            why = "no provenance block" if not existing else (
                "block does not match the mechanically-derived one "
                "(fields differ from the terminal pass, or artifact_sha is stale)"
            )
            drift.append(f"  - {sp}: {why}")
        continue

    if new_content != content:
        with open(sp, "w", encoding="utf-8") as fh:
            fh.write(new_content)
        wrote.append(sp)

if check_only:
    if drift:
        print("STAMP-STORY-PROVENANCE --check: DRIFT", file=sys.stderr)
        for d in drift:
            print(d, file=sys.stderr)
        sys.exit(1)
    print(f"STAMP-STORY-PROVENANCE --check: OK ({len(story_paths)} story file(s) current)")
    sys.exit(0)

print(
    f"STAMP-STORY-PROVENANCE: stamped {len(wrote)} of {len(story_paths)} story file(s) "
    # A one-shot profile has no verdict, and printing Python's `None` there reads as a field
    # that failed to parse rather than one that correctly does not exist.
    f"from {terminal_path} "
    f"({'verdict ' + tfields['verdict'] if tfields.get('verdict') else 'one-shot, no verdict'}); "
    f"{len(story_paths) - len(wrote)} already current."
)
for w in wrote:
    print(f"  wrote {w}")
sys.exit(0)
PYEOF
}
# Loadable: sourcing defines sp_main and runs nothing; run as a program, it runs sp_main.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
sp_main "$@"
