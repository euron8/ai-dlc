#!/bin/bash
#
# validate-request-coverage.sh — every identifier the OPERATOR named reaches this sprint's
# LOCKED block, or is dispositioned there by name.
#
# THE FAILURE THIS EXISTS FOR. A sprint's LOCKED block is authored by the lead from the
# operator's request across a hop with no mechanical join at all. Every byte-level guarantee
# downstream — Check 3b's anchor, Check 30's spec join — terminates at `product-brief.md`,
# which is the lead's own restatement of the ask. So a plan can be internally consistent from
# the brief forward while sharing nothing with what was asked for, and every gate reads green.
#
# Measured, on the reference consumer: the operator's request named `ETH-REWARDS`, `CO-S293`,
# `CO-S295`, `LR-S299-0..11`, `CAP-1..10` and `Epic-FVS`. The sprint's own LOCKED block
# contained NONE of them. Three stories were planned, four consecutive gates passed, and the
# dominant work of the sprint was simply absent. Nothing in the pipeline compared the two.
#
# WHY IDENTIFIERS AND NOT PROSE. Comparing an ask to a plan in general is a judgement, and a
# judgement needs an adjudicator — which is what Check 27 already was, `hard_block: true` with
# `enforcer: []`, passing on a routing record that pointed at the PREVIOUS sprint. But
# operators write identifiers: across 23 substantive `/ai-dlc` asks on the reference consumer,
# 18 named at least one `CO-`, `LR-`, `CAP-` or `Epic-` id, mean 3.13 and max 13. Those are
# machine-comparable, and that subset is enough to catch a sprint that dropped its own topic.
#
# HONEST LIMIT, stated rather than papered over: 5 of those 23 asks name ZERO identifiers.
# This check has no subject there and says so — `identifiers_scanned: 0` with a NOT-APPLICABLE
# verdict. It is not a general scope-fidelity check and must not be read as one.
#
# A MENTION IS NOT A COMMITMENT, and getting that wrong makes the check pass the very failure
# it exists for. A brief accumulates one LOCKED block per sprint, and blocks cite each other
# constantly: the reference sprint's own block refers to the PREVIOUS sprint's `LR-S299-` ids
# repeatedly, as background for why one of its defects matters. The first draft of this check
# asked "does the identifier appear in this sprint's block", scored those references as
# coverage, and reported the dropped work as covered — the same confusion between referring to
# work and committing to it that produced the failure.
#
# So coverage is measured against DECLARED scope only: bullets of the form
#
#     - **LR-S300-0 (`CO-S299-Q96-PRECISION-ROUNDING`, determinism defect):** ...
#
# each running to the next LR bullet of any sprint. What such a bullet cites is committed;
# what the surrounding prose mentions is not. This also removes any need to attribute a whole
# block to a sprint — the previous sprint's bullets are headed by its own ids and contribute
# nothing. If NO bullet declares an id for this sprint there is no declared scope to compare
# against, and that exits 2: an unanswerable question, never a pass.
#
# The block grammar itself is NOT re-derived here. The LOCKED sentinel has six measured
# spellings and an unrecognised closer extracts as zero blocks, which once read as a clean
# pass; that grammar lives in validate-locked-anchor.sh and this calls it via --emit-blocks.
#
# Nor is the capture's entry format: `td_entries <file>` of timed-decision.sh, beside this script, is its one reader, and every
# question asked of the capture here (which entry, its hash, its body, its session) is asked of that reader's records.
#
# USAGE
#   validate-request-coverage.sh --requests <file> --brief <file> --sprint <n> [--cite-sha <sha>]
#                                [--snapshot <file>] [--session <id>] [--gate-step <step.md>]
#
#     --requests   operator-requests-history.md, written by the UserPromptSubmit hook
#     --brief      product-brief.md carrying the LOCKED blocks
#     --sprint     sprint number, selecting which block is this sprint's
#     --cite-sha   pin the entry by its recorded SHA256 instead of taking the newest
#     --snapshot   the pipeline snapshot. Without --cite-sha, its `user_request_cite` pins the entry; with no snapshot
#                  there, no such field, or `none` in it, the newest entry is taken
#     --gate-step  the step file whose gate runs this check. When the brief is absent and this step is a
#                  variant's OPENING planning step, the brief is not owed yet (exit 3). The opening steps
#                  are derived from route-fresh-start.md's route table: every step before the first
#                  brief-authoring step of a route's sequence (vrc_opening_steps). The table is read
#                  from the skill directory gate_run.py's find_skill_dir resolves (gate_run.py beside this
#                  script); no gate_run.py, no skill directory or no table there is exit 2.
#
# A DISPOSITION, not a silence, is how an identifier is excluded. Inside the LOCKED block:
#
#     <!-- NOT-IN-SCOPE: CO-S299-PROMOTION-MANDATE-ENFORCEMENT-GAP — operator marked stretch -->
#
# EXIT
#   0  every named identifier is covered or dispositioned; or the ask named none
#   1  an identifier the operator named reaches neither the block nor a disposition
#   2  the requests file, the brief, or the sprint's block could not be resolved; or the entry reader failed; or a
#      malformed entry leaves the ask unknown; or the pinned entry is no request (the harness raised it, or it
#      holds nothing but an earlier entry it quotes)
#   3  NOT-YET-AUTHORED: the brief is absent, --gate-step names an opening planning step, and the
#      requests file holds at least one operator entry. Printed first on stdout.
#
# Compatible with bash 3.2+ and Python 3 (standard on macOS).

# vrc_opening_steps <route-fresh-start.md>: one line per opening planning step. Every step before the first
# step named in `authors` in a route's Pipeline Sequence is opening: the First Step as written, each later
# one as `<token>.md`. A route whose First Step is an author, or that names no author, adds none.
vrc_opening_steps() {
  local authors="discovery requirements"
  LC_ALL=C awk -v authors="$authors" '
    BEGIN { n = split(authors, a, " "); for (i = 1; i <= n; i++) au[a[i]] = 1 }
    /^\|/ {
      if (split($0, c, "|") < 5) next
      if (!match(c[4], /`[A-Za-z0-9_.-]+\.md`/)) next
      f = substr(c[4], RSTART + 1, RLENGTH - 2)
      m = split(c[3], s, "→")
      k = 0
      for (i = 1; i <= m; i++) {
        t = s[i]; gsub(/^[[:blank:]]+|[[:blank:]]+$/, "", t); s[i] = t
        if (t in au) { k = i; break }
      }
      if (k < 2) next
      if (!(f in seen)) { seen[f] = 1; print f }
      for (i = 2; i < k; i++) {
        t = s[i] ".md"
        if (!(t in seen)) { seen[t] = 1; print t }
      }
    }' "$1"
}

vrc_main() {
set -u

REQUESTS=""
BRIEF=""
SPRINT=""
CITE_SHA=""
SNAPSHOT=""
SESSION=""
GATE_STEP=""

while [ $# -gt 0 ]; do _args_left=$#
    case "$1" in
        --requests) REQUESTS="${2:-}"; shift 2 ;;
        --brief)    BRIEF="${2:-}";    shift 2 ;;
        --sprint)   SPRINT="${2:-}";   shift 2 ;;
        --cite-sha) CITE_SHA="${2:-}"; shift 2 ;;
        --snapshot) SNAPSHOT="${2:-}"; shift 2 ;;
        # OPTIONAL, and deliberately not a fourth required argument: every existing caller
        # passes three or four, and promoting this one would turn each of them into the
        # exit-2 usage fault this block exists to keep distinguishable from a finding.
        --session)  SESSION="${2:-}";  shift 2 ;;
        --gate-step) GATE_STEP="${2:-}"; shift 2 ;;
        *) echo "ERROR: unknown argument: $1" >&2; exit 2 ;;
    esac; [ "$#" -lt "$_args_left" ] || { echo "ERROR: $1 needs a value" >&2; exit 2; }
done

if [ -z "$REQUESTS" ] || [ -z "$BRIEF" ] || [ -z "$SPRINT" ]; then
    echo "usage: validate-request-coverage.sh --requests <file> --brief <file> --sprint <n> [--cite-sha <sha>] [--snapshot <file>] [--session <id>] [--gate-step <step.md>]" >&2
    exit 2
fi
if [ -n "$GATE_STEP" ] && ! [[ "$GATE_STEP" =~ ^[A-Za-z0-9_.-]+\.md$ ]]; then
    echo "ERROR: --gate-step must be a step file basename (<name>.md), got: $GATE_STEP" >&2
    exit 2
fi

# FAIL CLOSED on an absent capture. A missing requests file means the hook is not installed or
# the request predates it -- either way this check has no evidence, and "no evidence" must not
# render as "no problem". That direction is the whole defect being repaired: a routing record
# nothing could contradict.
if [ ! -r "$REQUESTS" ]; then
    echo "ERROR: operator-requests file not readable: $REQUESTS" >&2
    echo "       Without it there is no record of what was asked, and this check cannot" >&2
    echo "       distinguish a faithful plan from the reference failure. Install the" >&2
    echo "       UserPromptSubmit hook (ai-dlc-pause.sh), or record why it is absent." >&2
    exit 2
fi
# Resolve this script's directory so the sibling grammars are found in BOTH layouts
# (core/scripts/ in the distribution, scripts/ai-dlc/ in a consumer).
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# THE CAPTURE'S RECORDS. `H` opens an entry, `F` is a line outside its body, `B` a line of its body, `X` marks it malformed,
# `Q` a line of its body that belongs to an earlier entry it quotes, `Z` ends the output (td_entries' header in timed-decision.sh). A reader that is missing, fails or stops before its `Z`
# is a refusal: read as "no entries", or as fewer entries, it would let another entry stand in for the ask.
# It is loaded into this subshell, not started: the file defines its functions and returns.
if ! ENTRIES="$(. "$SELF_DIR/timed-decision.sh" && td_entries "$REQUESTS" < /dev/null)" || [[ $'\n'$ENTRIES != *$'\n'Z ]]; then
    echo "ERROR: $SELF_DIR/timed-decision.sh is missing or could not list the entries of $REQUESTS." >&2
    echo "       It is the one reader of the capture's format, and it failed or stopped before the end of its list." >&2
    echo "       Nothing was compared." >&2
    exit 2
fi

# ---- ZERO CAPTURED REQUESTS FOR THIS SESSION -------------------------------------------
# A session whose prompts were never captured is a DETECTABLE state that was silent until
# now, and the silence is the defect. Measured once on the reference consumer: one session's
# opening message -- 921 bytes, the `/ai-dlc` invocation carrying a whole sprint's scope --
# never reached operator-requests-history.md, while three other sessions active in the same
# window had every prompt captured including their own opening turns. The first reader that
# noticed was `--cite-sha` reporting "no captured request carries SHA256 <hash>", several
# pipeline steps later, in a message about a HASH rather than about a missing session.
#
# THE ROOT CAUSE IS NOT CLAIMED AND IS NOT WHAT THIS ARM IS FOR. The capture sits ABOVE the
# snapshot gate on purpose so a project's first message is kept, and its predicate is the
# prompt being non-empty once `<system-reminder>` blocks are stripped -- so a first-turn miss
# is not that gate. The classes that remain (the harness delivering an opening message before
# the hook is attached on a resume-from-compact or CLI-initial-prompt path; an ordering race
# in the session-start chain) are outside this hook's control flow and were not reproduced.
# One instance, no reproduction. This arm turns a silent miss into a NAMED one; it does not
# explain it.
#
# `- Session: <id>` is written on EVERY entry the hook records (`ai-dlc-pause.sh`, three
# sites), so the join key already exists and nothing new has to be emitted for this.
#
# PENDING-SHAPED, NOT FAIL-SHAPED, and that is deliberate: without `--session` there is
# nothing to compare and the arm stays quiet, so every existing caller is unaffected. A
# caller that passes the flag gets exit 2 -- "nothing was compared" -- rather than exit 1,
# because a session with no capture is an absent EVIDENCE base, not a plan that dropped a
# topic, and those two want different remedies.
if [ -n "$SESSION" ]; then
    # One field per entry, from the reader's records, so a `- Session:` line quoted in a message is not one.
    # Counted rather than tested, so the message can say how many entries the file holds for OTHER
    # sessions -- a zero beside a non-zero total is the shape that says "capture ran, and not for you".
    read -r _rc_mine _rc_all <<<"$(VRC_SESSION="$SESSION" LC_ALL=C awk '
        /^H / { s = 0 }
        /^F - Session: / && !s { s = 1; all++; if (index(substr($0, 14), ENVIRON["VRC_SESSION"]) == 1) mine++ }
        END { print mine + 0, all + 0 }' <<<"$ENTRIES")"
    if [ "$_rc_mine" -eq 0 ]; then
        echo "ERROR: no captured request for session ${SESSION} in ${REQUESTS}." >&2
        echo "       That file holds ${_rc_all} entr(ies) carrying a session id, and none of them" >&2
        echo "       is this one -- so the UserPromptSubmit capture ran and did not record this" >&2
        echo "       session. Everything downstream that cites a request by hash is citing a" >&2
        echo "       record that was never written: \`--cite-sha\` would report an unresolvable" >&2
        echo "       SHA several steps from here, which names the symptom and not this cause." >&2
        echo "       Nothing was compared. Re-run once the session's ask is captured, or record" >&2
        echo "       why it is absent before routing proceeds." >&2
        exit 2
    fi
fi

# With --gate-step, an absent brief is decided after the root is resolved (below).
if [ ! -r "$BRIEF" ] && [ -z "$GATE_STEP" ]; then
    echo "ERROR: brief not readable: $BRIEF" >&2
    exit 2
fi

ANCHOR="$SELF_DIR/validate-locked-anchor.sh"
if [ ! -x "$ANCHOR" ] && [ ! -f "$ANCHOR" ]; then
    echo "ERROR: validate-locked-anchor.sh not found beside this script at $ANCHOR." >&2
    echo "       It owns the LOCKED block grammar; re-deriving it here would be two" >&2
    echo "       grammars in two files, which is the drift this call avoids." >&2
    exit 2
fi

BLOCKS=""
if [ -r "$BRIEF" ]; then
BLOCKS="$(bash "$ANCHOR" "$BRIEF" --emit-blocks)" || {
    echo "ERROR: could not extract LOCKED blocks from $BRIEF (see above)." >&2
    exit 2
}
fi

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. This script runs from three layouts:
#   <root>/core/scripts/X      distribution
#   <root>/scripts/ai-dlc/X    consumer, v0.126.0+
#   <root>/scripts/X           consumer, pre-v0.126.0
# and no fixed hop count fits all three. The harness-origin lookup used to climb
# `$SELF_DIR/../..`, which is the consumer root only from scripts/ai-dlc/: from the
# pre-relocation scripts/X it lands one level above the project and HARNESS_ORIGIN
# came back empty (BL-327).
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
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

# ---- ABSENT BRIEF AT A GATE STEP (--gate-step) -------------------------------------------
# Exit 3 only when the step is an opening planning step derived from the route table AND the
# requests file holds an operator entry; every other absent-brief state is the exit-2 ERROR.
# Nothing is printed to stderr on the exit-3 path.
if [ ! -r "$BRIEF" ]; then
    # The skill directory comes from gate_run.py's find_skill_dir, the resolver the gate runner uses.
    _vrc_route=""
    if [ -f "$AI_DLC_SELF_DIR/gate_run.py" ]; then
        _vrc_route="$(python3 -B -c '
import sys
sys.path.insert(0, sys.argv[1])
import gate_run
try:
    print(gate_run.find_skill_dir(sys.argv[2]) + "/steps/route-fresh-start.md")
except gate_run.Exit:
    pass' "$AI_DLC_SELF_DIR" "$AI_DLC_ROOT" 2>/dev/null)" || _vrc_route=""
    fi
    if [ -z "$_vrc_route" ] || [ ! -f "$_vrc_route" ]; then
        echo "ERROR: brief not readable: $BRIEF" >&2
        echo "       route-fresh-start.md was not found through gate_run.py's find_skill_dir under" >&2
        echo "       $AI_DLC_ROOT (gate_run.py beside this script, then a skill directory with gates/ and" >&2
        echo "       steps/route-fresh-start.md), so --gate-step $GATE_STEP cannot be classified." >&2
        exit 2
    fi
    _vrc_open="$(vrc_opening_steps "$_vrc_route")"
    if [ -z "$_vrc_open" ]; then
        echo "ERROR: brief not readable: $BRIEF" >&2
        echo "       $_vrc_route yields no opening planning step; the route table did not parse." >&2
        exit 2
    fi
    case "
$_vrc_open
" in
        *"
$GATE_STEP
"*)
            if [[ $'\n'$ENTRIES == *$'\n''H '* ]]; then
                echo "NOT-YET-AUTHORED: $BRIEF is not owed at the opening planning gate ($GATE_STEP)"
                exit 3
            fi
            ;;
    esac
    echo "ERROR: brief not readable: $BRIEF" >&2
    exit 2
fi

# The harness-origin declaration is resolved HERE, in bash, and passed in. The Python below
# runs from a heredoc, so it has no `__file__` to walk from -- a path derived there resolves
# against the caller's cwd and finds nothing. Script-relative first (the package this copy
# shipped in), then the resolved root, distribution before consumer, because install.sh splits
# what shares a parent in core/. The INSTALL root, walked up from this script's own directory, is
# the LAST candidate, as in validate-write-format-steering.sh: an override naming a root with no
# schemas still finds the copy this script was installed beside. An empty walk adds none.
AI_DLC_INSTALL_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
HARNESS_ORIGIN=""
for _hoc in "$AI_DLC_SELF_DIR/../schemas/harness-origin.json" \
            "$AI_DLC_ROOT/core/schemas/harness-origin.json" \
            "$AI_DLC_ROOT/.claude/schemas/harness-origin.json" \
            "${AI_DLC_INSTALL_ROOT:+$AI_DLC_INSTALL_ROOT/.claude/schemas/harness-origin.json}"; do
  [ -n "$_hoc" ] && [ -f "$_hoc" ] && { HARNESS_ORIGIN="$_hoc"; break; }
done

# The snapshot's cite, read by the function Check 34 reads the routing record with (field_of, lifted from
# validate-scope-confirmation.sh by the boundaries its header names), so both checks read one value from one field.
if [ -z "$CITE_SHA" ] && [ -n "$SNAPSHOT" ] && [ -r "$SNAPSHOT" ]; then
    eval "$(sed -n '/^field_of() {/,/^}/p' "$SELF_DIR/validate-scope-confirmation.sh")"
    if ! declare -F field_of >/dev/null; then
        echo "ERROR: $SELF_DIR/validate-scope-confirmation.sh is missing or defines no field_of, so the" >&2
        echo "       user_request_cite of $SNAPSHOT cannot be read. Nothing was compared." >&2
        exit 2
    fi
    CITE_SHA="$(field_of user_request_cite "$SNAPSHOT")"
    [ "$CITE_SHA" != none ] || CITE_SHA=""
fi

REQUESTS="$REQUESTS" BLOCKS="$BLOCKS" SPRINT="$SPRINT" CITE_SHA="$CITE_SHA" BRIEF="$BRIEF" HARNESS_ORIGIN="$HARNESS_ORIGIN" python3 3<<<"$ENTRIES" <<'PYEOF'
import json
import os
import re
import sys

# The reader's records arrive on descriptor 3: the environment cannot carry a long history.
requests_path = os.environ["REQUESTS"]
blocks_raw = os.environ["BLOCKS"]
sprint = os.environ["SPRINT"]
cite_sha = os.environ["CITE_SHA"]
# The capture line is `- SHA256: <hex>`, and a routing record copied off it can carry the label:
# graph's user_request_cite read `SHA256:<hex>` in 22 snapshot commits, every one resolving bare.
# Strip exactly ONE literal `SHA256:` -- never any `<label>:`, never case-folded, never repeated.
# An EMPTY remainder is refused here: `if cite_sha:` below would otherwise read `SHA256:` alone as
# "no pin" and fall through to the newest entry, a fail-open path the strip itself would open.
if cite_sha.startswith("SHA256:"):
    cite_sha = cite_sha[len("SHA256:"):]
    if not cite_sha:
        sys.stderr.write(
            "ERROR: --cite-sha is 'SHA256:' with no digest after the label.\n"
            "       The routing record cites a hash that resolves to nothing.\n")
        sys.exit(2)

with os.fdopen(3, "rb") as fh:
    records = fh.read().decode("utf-8", "replace").split("\n")

# ---- select the request entry ----------------------------------------------
# The reader's records, in the file's order. The hash is the entry's first `- SHA256: ` line: after a
# malformed entry's body, a later one can be quoted text.
entries, cur = [], None
for rec in records:
    kind, line = rec[:1], rec[2:]
    if kind == "H":
        ts, _, cmd = line.partition(" -- ")
        cur = {"ts": ts, "cmd": cmd, "head": line, "sha": "", "body": [], "quotes": False, "malformed": False}
        entries.append(cur)
    elif cur is None:
        continue
    elif kind == "X":
        cur["malformed"] = True
    elif kind == "Q":
        cur["quotes"] = True
    elif kind == "B":
        cur["body"].append(line)
    elif kind == "F" and not cur["sha"] and line.startswith("- SHA256: "):
        cur["sha"] = line[len("- SHA256: "):].strip()

if not entries:
    sys.stderr.write(
        "ERROR: %s carries no operator-request entries.\n"
        "       An empty capture is not an empty ask -- it means nothing was recorded.\n"
        % requests_path)
    sys.exit(2)

# ---- entries the HARNESS wrote are not requests -----------------------------
# The capture hook records every UserPromptSubmit, and until v0.265.0 that included the
# events the harness raises when a backgrounded task completes. Those entries are shaped
# exactly like a typed one -- same `(typed)` command, same SHA -- so `entries[-1]` picked
# them, and a background-completion body names no identifier, so this check answered
# NOT-APPLICABLE and exited 0.
#
# MEASURED, because "would have" is not a finding: on the reference consumer's live capture,
# 4 of 6 entries were harness-raised and the newest three in a row were. Against a seeded
# brief the two paths were run side by side -- newest entry: `NOT-APPLICABLE ... rc=0`;
# pinned to the operator's real ask: `rc=1`, naming an uncovered CAP-. A background command
# finishing before the gate ran turned the check off, in the quiet direction.
#
# The hook no longer writes them, but this filter is not redundant with that fix and must not
# be removed as though it were: the file is APPEND-ONLY by design, so every consumer that
# ever ran an older hook still carries those entries at the end of its history, and they stay
# newest until the operator happens to type again.
#
# Prefixes come from schemas/harness-origin.json -- the same declaration the hook reads. A
# second copy here in Python is the drift this release exists to end.
_prefix_home = os.environ.get("HARNESS_ORIGIN", "")
_prefixes = []
if _prefix_home and os.path.isfile(_prefix_home):
    with open(_prefix_home, encoding="utf-8") as fh:
        _prefixes = json.load(fh).get("prefixes") or []
if not _prefixes:
    # A zero here would silently restore the defect: no prefixes means nothing is filtered,
    # and the run would look identical to one with nothing to filter.
    sys.stderr.write(
        "ERROR: schemas/harness-origin.json could not be resolved, so harness-raised entries\n"
        "       cannot be told from operator requests. Refusing to pick an entry: the failure\n"
        "       this guards against is a background task disarming the check, and it is\n"
        "       invisible in the output. Reinstall ai-dlc.\n")
    sys.exit(2)

def _harness_raised(e):
    body = "\n".join(e["body"]).lstrip()
    return any(body.startswith(p) for p in _prefixes)

def _quote_only(e):
    """The message repeats an earlier entry and adds no words of its own, so it asks for nothing new."""
    return e["quotes"] and not any(l.strip() for l in e["body"])

operator_entries = [e for e in entries if not _harness_raised(e) and not _quote_only(e)]

if cite_sha:
    picked = [e for e in entries if e["sha"] == cite_sha]
    if not picked:
        sys.stderr.write(
            "ERROR: no captured request carries SHA256 %s.\n"
            "       The routing record cites a hash that resolves to nothing.\n" % cite_sha)
        sys.exit(2)
    entry = picked[-1]
    if _harness_raised(entry):
        # A pinned hash is deliberate, which is exactly why this must be loud rather than
        # silently re-picked: the routing record asserts the operator asked for this.
        sys.stderr.write(
            "ERROR: SHA256 %s resolves to a HARNESS-RAISED entry, not an operator request\n"
            "       (its body starts with a prefix declared in %s).\n"
            "       The routing record cites a background event as the sprint's ask.\n"
            % (cite_sha, os.path.basename(_prefix_home)))
        sys.exit(2)
    if _quote_only(entry):
        sys.stderr.write(
            "ERROR: SHA256 %s resolves to an entry that only quotes an earlier one (%s).\n"
            "       It holds no words of the operator's own, so it is not a request. Cite the entry it quotes.\n"
            % (cite_sha, entry["head"]))
        sys.exit(2)
else:
    if not operator_entries:
        sys.stderr.write(
            "ERROR: %s carries %d entr(ies), and every one of them was raised by the harness\n"
            "       rather than typed by an operator, or only quotes an earlier one. There is no ask to compare the plan\n"
            "       against. This is not NOT-APPLICABLE -- it is a capture with no operator in it.\n"
            % (requests_path, len(entries)))
        sys.exit(2)
    entry = operator_entries[-1]

# ---- a malformed entry can hide words of the ask ----------------------------
# Its body ends at its first fence line, and what follows may be read as entries of their own. An entry
# quoted in a message is older than the message, so an unpinned pick no newer than a malformed entry may be
# that quote. A pinned pick is known by its hash and refused only when it is malformed itself.
unsure = [e for e in ([entry] if cite_sha else entries) if e["malformed"] and e["ts"] >= entry["ts"]]
if unsure:
    sys.stderr.write(
        "ERROR: %s holds a malformed entry (%s), so the operator's words cannot be read whole.\n"
        "       Its `- Bytes:` count does not end at its closing fence, and identifiers after that point would be\n"
        "       missed. Nothing was compared. %s\n"
        % (requests_path, unsure[-1]["head"],
           "Have the operator send the request again and cite that entry." if cite_sha else
           "Pin the sprint's ask with --cite-sha, or have the operator send it again."))
    sys.exit(2)

ask = "\n".join(entry["body"])

# ---- the identifiers an operator writes ------------------------------------
# Derived from 23 substantive asks on the reference consumer. A range (`LR-S299-0..11`,
# `CAP-1..10`) is satisfied by ANY member of its series -- the operator named a span, and a
# block citing one of them has plainly not dropped the topic.
PATTERNS = [
    (re.compile(r"\bCO-S\d+-[A-Z0-9][A-Z0-9-]*"), None),
    (re.compile(r"\bLR-S\d+-\d+(?:\.\.\d+)?"), re.compile(r"^(LR-S\d+-)")),
    (re.compile(r"\bCAP-\d+(?:\.\.\d+)?"), re.compile(r"^(CAP-)")),
    (re.compile(r"\bEpic-[A-Z]{2,}\b"), None),
]

wanted = []   # (as_written, satisfying_prefix_or_literal)
seen = set()
for pat, series in PATTERNS:
    for raw in pat.findall(ask):
        if raw in seen:
            continue
        seen.add(raw)
        if series and ".." in raw:
            m = series.match(raw)
            wanted.append((raw, m.group(1) if m else raw))
        else:
            wanted.append((raw, raw))

# ---- this sprint's DECLARED scope ------------------------------------------
# Scope is not "anywhere in the block". A brief accumulates one block per sprint and blocks
# cite each other constantly -- the reference sprint's own block mentions the PREVIOUS
# sprint's `LR-S299-` ids repeatedly, as background for why one of its defects matters. A
# check reading the whole block scores those mentions as coverage and passes the exact
# failure it exists to catch, for the exact reason the failure happened: confusing a
# reference to work with a commitment to do it.
#
# Scope is DECLARED, in bullets of the form
#
#     - **LR-S300-0 (`CO-S299-Q96-PRECISION-ROUNDING`, determinism defect):** ...
#
# so a bullet headed by an LR of THIS sprint, up to the next LR bullet of ANY sprint, is one
# committed item. What such a bullet cites is committed; what the surrounding prose mentions
# is not. This also removes the need to attribute a whole block to a sprint: the previous
# sprint's bullets are headed by its own ids and contribute nothing here.
blocks = [b for b in blocks_raw.split("\f") if b.strip()] if blocks_raw else []
LR_BULLET_RE = re.compile(r"^\s*[-*]\s+\**\s*LR-S(\d+)-\d+")


def bullet_header(bullet):
    """The declaring part of a LOCKED bullet: everything up to and including the first `:**`.

    A bullet's HEADER is where it says what it covers --

        - **LR-S299-9 (CO-S295, folded in, operator-specified):** ...

    -- and its body is prose that cites whatever it needs to explain itself, including other
    sprints' requirements. Measuring coverage over the body scores those citations as scope:
    a bullet that mentions `LR-S41-2` only to say "the failure mode resembles it" was enough
    to mark the operator's whole `LR-S41-0..7` span as covered. That is the same
    reference-versus-commitment confusion one level down, and the fixture's assertion 3 is
    what found it. Fall back to the first line when a bullet uses no `:**` terminator."""
    idx = bullet.find(":**")
    return bullet[:idx + 3] if idx != -1 else bullet.splitlines()[0]

own_bullets = []
for b in blocks:
    cur_sprint, buf = None, []
    for line in b.splitlines():
        m = LR_BULLET_RE.match(line)
        if m:
            if cur_sprint == sprint and buf:
                own_bullets.append(bullet_header("\n".join(buf)))
            cur_sprint, buf = m.group(1), [line]
            continue
        if cur_sprint is not None:
            buf.append(line)
    if cur_sprint == sprint and buf:
        own_bullets.append(bullet_header("\n".join(buf)))

if not own_bullets:
    sys.stderr.write(
        "ERROR: no LOCKED bullet in %s declares an LR-S%s- id (%d block(s) scanned).\n"
        "       This sprint has no declared scope to compare the request against. That is\n"
        "       not a pass -- it is an unanswerable question, and the failure this check\n"
        "       exists for looked exactly like a clean run.\n"
        % (os.path.basename(os.environ.get("BRIEF", "the brief")), sprint, len(blocks)))
    sys.exit(2)

scope = "\n".join(own_bullets)
# A disposition is authoritative wherever it appears in the LOCKED blocks -- it is an explicit
# statement ABOUT an identifier, so it does not need to live inside a committed bullet.
all_blocks_text = "\n".join(blocks)

# ---- dispositions ----------------------------------------------------------
DISPO_RE = re.compile(r"<!--\s*NOT-IN-SCOPE:\s*(\S+)")
dispositioned = set(DISPO_RE.findall(all_blocks_text))

covered, uncovered = [], []
for raw, needle in wanted:
    if needle in scope or raw in scope or raw in dispositioned:
        covered.append(raw)
    else:
        uncovered.append(raw)

# ---- report ----------------------------------------------------------------
# identifiers_scanned is printed on EVERY path, including the not-applicable one. A regex that
# matched nothing otherwise prints the same clean line as full coverage -- and a check whose
# clean line is indistinguishable from a check that had no subject is the failure class this
# whole release is about.
print("identifiers_scanned: %d" % len(wanted))
print("identifiers_covered: %d" % len(covered))
print("locked_blocks: %d  committed_bullets_for_sprint_%s: %d" % (len(blocks), sprint, len(own_bullets)))
print("request: %s (%s)" % (entry["ts"], entry["cmd"]))

if not wanted:
    print("NOT-APPLICABLE: EXAMINED NOTHING — the operator's request named no CO-/LR-/CAP-/Epic- identifier.")
    print("  This check has no subject here and is NOT evidence that scope is faithful;")
    print("  5 of 23 measured asks fall in this class.")
    sys.exit(0)

if uncovered:
    print("")
    print("FAIL: %d identifier(s) the operator named reach neither this sprint's LOCKED"
          % len(uncovered))
    print("      block nor a disposition inside it:")
    for u in uncovered:
        print("        %s" % u)
    print("")
    print("      Either the work is in scope -- in which case the LOCKED block must say so --")
    print("      or it is not, in which case say THAT, inside the block, by name:")
    print("        <!-- NOT-IN-SCOPE: %s — <reason> -->" % uncovered[0])
    print("      Do NOT resolve this by editing the operator's captured request. Rule 13")
    print("      reserves WHAT-changes to the operator.")
    sys.exit(1)

print("PASS: every identifier the operator named is covered or dispositioned.")
sys.exit(0)
PYEOF
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vrc_main "$@"
