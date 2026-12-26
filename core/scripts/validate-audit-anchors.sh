#!/usr/bin/env bash
# validate-audit-anchors.sh — the READER + RENDERER of the audit-anchors housekeeping schema.
#
# THE SCHEMA IS NOT IN THIS FILE. It is in schemas/audit-anchors.json, which this script LOADS:
# the entry field list, their patterns, and the header text all come from there. Adding a field
# there reaches the rendered header and this entry validator at once.
#
# It used to be otherwise: the schema was described in templates/audit-anchors.md.template (a
# canonical the installer never shipped) AND in each project's live _bmad-output/audit-anchors.md
# header (a hand-carried copy the retro reads). Nothing compared them; they diverged (the live
# header grew `audit_window` + a YAML list, the template stayed on `---` docs + `notes`). The
# de-facto schema survived only in whichever file was carried forward. This removes the second
# copy: the header is RENDERED from the schema and byte-checked; entries are validated against it.
#
# Usage:
#   validate-audit-anchors.sh --render            # print the canonical BEGIN/END GENERATED header
#   validate-audit-anchors.sh --check <file>      # fail if <file>'s header region is missing/stale
#   validate-audit-anchors.sh --entries <file>    # validate ONLY the entries (skip the header)
#   validate-audit-anchors.sh <file>              # validate entries AND the header region
#   validate-audit-anchors.sh --trunk-push        # pre-push: bound the Step 5b backfill commit
#   validate-audit-anchors.sh --prior-sprint-sha <file> <current-sprint-n>
#                                                 # print the sprint N-1 anchor, resolved to a commit
#
# `--trunk-push` reads git's pre-push protocol on stdin and is the ONLY reader of the commit
# `retro.md` Step 5b licenses. Step 5b cannot route that commit through a PR — the retro-PR merge
# SHA is not knowable until the retro PR has merged — so it tells the lead to push straight to the
# trunk. Core wrote that licence and, until now, defined nothing about what it licenses. The bound
# is declared in the schema's `backfill_commit` block; this mode is what reads it. Trunk name from
# AI_DLC_TRUNK (default `main`), the same tunable validate-cycle-commits.sh takes.
#
# It bounds the licensed commit; it does not police the trunk. A commit that claims the Step 5b
# subject may touch only the declared path; a commit that rewrites that path alone must claim the
# subject. Everything else on a trunk push is core's business to leave alone — core states no
# branch policy, and the schema's own $fields_comment records what a linter that errors on real
# data on first contact costs.
#
# `--entries` is the CONSUMER-side check (gate-validation Check 18): it enforces the entry shape a
# reader depends on without requiring the header region, so a consumer whose file predates this
# schema is not wedged before its next retro re-seeds the header. `<file>` (full) is the
# PRODUCER-side check (retro Step 5c), run right after the header is re-seeded.
#
# `--prior-sprint-sha` is the OTHER half of Check 18, and it is here because the check published a
# mechanical predicate and shipped no program for it: "resolve <prior_sprint_sha> from the most
# recent prior sprint entry (current sprint number minus one); if absent the gate FAILS CLOSED."
# Every term in that sentence is decidable — subtract one, find that entry, resolve its `sha` — and
# it was nonetheless performed by an agent reading a paragraph at every sprint-review gate. The
# resolution had in fact already been PROGRAMMED, as a second entry grammar inline in
# validate-mandatory-rules.sh's Check 5 (an awk that keyed on `$1=="-" && $2=="sprint:"`), which is
# a copy that could never reach a gate. This mode is the single home; that caller now calls it.
#
# It takes the CURRENT sprint number and does the minus-one itself: the subtraction is part of the
# predicate the check states, so leaving it to the caller leaves one term to infer. It prints the
# resolved commit on stdout and its reasoning on stderr, so a caller can capture the SHA cleanly.
#
# POSTURE IS THE CALLER'S. This mode reports a cause and exits non-zero; it does not decide whether
# that is fatal. Check 18 FAILS CLOSED on it (a sprint-review gate with no audit window has nothing
# to audit). validate-mandatory-rules.sh Check 5 SKIPS loudly on the same non-zero, for the reason
# recorded there: an undeterminable change set is "cannot check", not "no evidence". One resolver,
# two documented postures, and neither is silent.
#
# Exit codes:
#   0  — the requested checks pass. For --prior-sprint-sha a hole OLDER than the prior sprint
#         is still exit 0: it is reported as a `PENDING — contiguity` line on stderr (BL-007)
#   1  — header drifted/missing, an entry is malformed, or the schema is unreadable (fail-closed);
#         for --prior-sprint-sha, the prior-sprint anchor did not resolve (cause named on stderr)
#   2  — usage error
#
# Compatible with bash 3.2+ and Python 3 stdlib (no PyYAML — hence JSON, and a line parser for
# the flat YAML entry list).

vaa_main() {
set -uo pipefail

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
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$SCRIPT_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${SCRIPT_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

# Resolve the schema in both layouts (distribution core/schemas, consumer .claude/schemas), with
# an env override for tests. No built-in copy: if it cannot be found we fail closed, never guess.
# Script-relative first — that is the package THIS copy shipped in — then the resolved root.
# The INSTALL root, walked up from this script's own directory, is the LAST candidate: in the
# consumer layout the script-relative one is scripts/schemas/, which never exists, so an override
# naming a root with no .claude/schemas/ failed closed (BL-300). Last, as in BL-299's pair, so a
# root carrying its own schema still wins. An empty walk adds no candidate.
AI_DLC_INSTALL_ROOT="$(ai_dlc_resolve_root "$SCRIPT_DIR" || true)"
if [ -n "${AI_DLC_AUDIT_ANCHORS_SCHEMA:-}" ] && [ -f "${AI_DLC_AUDIT_ANCHORS_SCHEMA}" ]; then
  SCHEMA="$AI_DLC_AUDIT_ANCHORS_SCHEMA"
elif [ -f "$SCRIPT_DIR/../schemas/audit-anchors.json" ]; then
  SCHEMA="$(cd "$SCRIPT_DIR/../schemas" && pwd)/audit-anchors.json"
elif [ -n "$AI_DLC_ROOT" ] && [ -f "$AI_DLC_ROOT/core/schemas/audit-anchors.json" ]; then
  SCHEMA="$AI_DLC_ROOT/core/schemas/audit-anchors.json"
elif [ -n "$AI_DLC_ROOT" ] && [ -f "$AI_DLC_ROOT/.claude/schemas/audit-anchors.json" ]; then
  SCHEMA="$AI_DLC_ROOT/.claude/schemas/audit-anchors.json"
elif [ -n "$AI_DLC_INSTALL_ROOT" ] && [ -f "$AI_DLC_INSTALL_ROOT/.claude/schemas/audit-anchors.json" ]; then
  SCHEMA="$AI_DLC_INSTALL_ROOT/.claude/schemas/audit-anchors.json"
else
  echo "validate-audit-anchors: FAIL — cannot find schemas/audit-anchors.json (the source of truth;" >&2
  echo "  this script has no built-in copy and will not guess). Looked in $SCRIPT_DIR/../schemas/" >&2
  echo "  and ${AI_DLC_ROOT:-<unresolved project root>}/{core,.claude}/schemas/ and" >&2
  echo "  ${AI_DLC_INSTALL_ROOT:-<unresolved install root>}/.claude/schemas/." >&2
  exit 1
fi

USAGE="usage: validate-audit-anchors.sh --render | --check <file> | --entries <file> | --trunk-push | --prior-sprint-sha <file> <current-sprint-n> | --close-record <file> <sprint-n> <reason> <sha> | <file>"
MODE="validate"; FILE=""; SPRINT=""; REASON=""; CLOSE_SHA=""
case "${1:-}" in
  --render)     MODE="render" ;;
  --check)      MODE="check";   FILE="${2:-}" ;;
  --entries)    MODE="entries"; FILE="${2:-}" ;;
  --trunk-push) MODE="trunk-push" ;;
  --prior-sprint-sha) MODE="prior-sprint-sha"; FILE="${2:-}"; SPRINT="${3:-}" ;;
  --close-record) MODE="close-record"; FILE="${2:-}"; SPRINT="${3:-}"; REASON="${4:-}"; CLOSE_SHA="${5:-}" ;;
  "" )       echo "$USAGE" >&2; exit 2 ;;
  --*)       echo "validate-audit-anchors: unknown option '$1'" >&2; exit 2 ;;
  *)         MODE="validate"; FILE="$1" ;;
esac
# Same posture as --prior-sprint-sha below: a fumbled argument is exit 2, never exit 1. Exit 1 from
# this script means "the anchor chain is wrong", and a caller must not read a typo as that.
if [ "$MODE" = "close-record" ]; then
  case "$SPRINT" in
    ''|*[!0123456789]*) echo "validate-audit-anchors: --close-record needs <sprint-n> as a positive integer (got: '${SPRINT}')" >&2; exit 2 ;;
  esac
  [ -n "$REASON" ] || { echo "validate-audit-anchors: --close-record needs <reason>. The schema's close_reason enum is the closed set." >&2; exit 2; }
  [ -n "$CLOSE_SHA" ] || { echo "validate-audit-anchors: --close-record needs <sha> — the commit the sprint actually stopped at. A close record without a resolvable anchor is the hole this mode exists to fill, not a smaller version of it." >&2; exit 2; }
fi
# The sprint number is validated HERE, as a usage error, so a caller that fumbled the argument gets
# exit 2 and never gets exit 1 — which Check 18 reads as "the anchor is missing" and fails the gate
# on. A wrong argument and an absent anchor are different findings and must not share an exit code.
if [ "$MODE" = "prior-sprint-sha" ]; then
  case "$SPRINT" in
    ''|*[!0123456789]*) echo "validate-audit-anchors: --prior-sprint-sha needs <current-sprint-n> as a positive integer (got: '${SPRINT}')" >&2; exit 2 ;;
  esac
  [ "$SPRINT" -ge 1 ] 2>/dev/null || { echo "validate-audit-anchors: --prior-sprint-sha needs <current-sprint-n> >= 1 (got: '${SPRINT}')" >&2; exit 2; }
fi
case "$MODE" in render|trunk-push) ;; close-record)
  # The target must exist and be WRITABLE. --close-record appends; it never creates the chain,
  # because a file this mode invented would carry one entry and read as a complete history.
  if [ -z "$FILE" ]; then echo "$USAGE" >&2; exit 2; fi
  if [ ! -r "$FILE" ] || [ ! -w "$FILE" ]; then
    echo "validate-audit-anchors: FAIL — '$FILE' must exist and be writable to append a close record." >&2; exit 1
  fi ;;
  *)
  if [ -z "$FILE" ]; then
    echo "$USAGE" >&2; exit 2
  fi
  if [ ! -r "$FILE" ]; then
    echo "validate-audit-anchors: FAIL — cannot read '$FILE'" >&2; exit 1
  fi ;;
esac

command -v python3 >/dev/null 2>&1 || { echo "validate-audit-anchors: FAIL — python3 required" >&2; exit 1; }

# The analysis below is fed to python3 ON STDIN (`python3 - <<PY`), so the ref protocol has to be
# drained HERE or the mode reads the heredoc's leftovers — which is to say nothing at all, every
# time, on every push. Carried in an accumulating variable rather than a temp file: installing an
# EXIT trap in a reconcile-adjacent script once turned silent SIGPIPEs into 90 lines of
# `printf: write error: Broken pipe` from pipelines the change never touched.
REFS=""
[ "$MODE" = "trunk-push" ] && REFS="$(cat)"

MODE="$MODE" FILE="$FILE" SCHEMA="$SCHEMA" TRUNK="${AI_DLC_TRUNK:-main}" REFS="$REFS" SPRINT="$SPRINT" \
  REASON="$REASON" CLOSE_SHA="$CLOSE_SHA" python3 - <<'PY'
import json, os, re, subprocess, sys

mode   = os.environ["MODE"]
schema_path = os.environ["SCHEMA"]
file_path   = os.environ.get("FILE", "")

# --- load the schema, fail closed on anything malformed (never degrade to no-schema) ----------
try:
    with open(schema_path) as f:
        schema = json.load(f)
    fields   = schema["fields"]
    header   = schema["header_lines"]
    label    = schema["region_label"]
    assert isinstance(fields, dict) and isinstance(header, list) and isinstance(label, str)
except Exception as e:
    sys.stderr.write(f"validate-audit-anchors: FAIL — schema {schema_path} is unreadable/malformed: {e}\n")
    sys.exit(1)

BEGIN = (f"<!-- BEGIN GENERATED: {label} — source: schemas/audit-anchors.json; "
         f"rendered by scripts/ai-dlc/validate-audit-anchors.sh --render; do not edit by hand -->")
END   = f"<!-- END GENERATED: {label} -->"

def render():
    return "\n".join([BEGIN, *header, END]) + "\n"

if mode == "render":
    sys.stdout.write(render())
    sys.exit(0)

# --- trunk-push: bound the one direct-to-trunk commit Step 5b licenses -----------------------
# Reads git's pre-push protocol on stdin ("<local ref> <local sha> <remote ref> <remote sha>").
# EVERY outcome states what it decided. A run that judged nothing says so in its own words and
# never borrows the passing wording — a mode wired somewhere stdin does not reach would otherwise
# report exactly what a clean push reports, which is this repo's named defect class.
if mode == "trunk-push":
    ZERO = "0" * 40
    trunk = os.environ.get("TRUNK", "main")
    trunk_ref = f"refs/heads/{trunk}"
    try:
        bc = schema["backfill_commit"]
        subject_pat = bc["subject_pattern"]
        allowed = set(bc["paths"])
        example = bc.get("subject_example", "")
        assert isinstance(subject_pat, str) and allowed
        re.compile(subject_pat)
    except Exception as e:
        sys.stderr.write(f"validate-audit-anchors: FAIL — schema {schema_path} has no usable "
                         f"'backfill_commit' block: {e}\n")
        sys.exit(1)

    def git(*args):
        r = subprocess.run(["git", *args], capture_output=True, text=True)
        return r.returncode, r.stdout

    refs = [ln.split() for ln in os.environ.get("REFS", "").splitlines() if ln.strip()]
    if not refs:
        # Not a pass. Say which question went unasked, in wording no passing run emits.
        print(f"--trunk-push: EXAMINED NOTHING — NO REF LINES ON STDIN — nothing was judged. This mode reads git's "
              f"pre-push protocol; reaching it with empty stdin means the caller is not a pre-push "
              f"hook (or the hook consumed stdin before this arm).")
        sys.exit(0)

    judged, findings, notes = 0, [], []
    for parts in refs:
        if len(parts) < 3:
            continue
        local_sha, remote_ref, remote_sha = parts[-3:]  # from the end: the local ref is as typed and may hold blanks
        if remote_ref != trunk_ref:
            continue
        if local_sha == ZERO:
            notes.append(f"{trunk}: branch deletion — no commits to judge")
            continue
        if remote_sha == ZERO:
            # graph's own guard takes the whole history here and blocks a first push of the
            # trunk outright. Core will not: with no remote tip there is no delta, and judging
            # every ancestor makes a fresh consumer's first push unlandable.
            notes.append(f"{trunk}: creating the remote ref — no prior tip, so there is no "
                         f"delta to judge (core does not judge the whole history here)")
            continue
        rc, _ = git("cat-file", "-e", f"{remote_sha}^{{commit}}")
        if rc != 0:
            notes.append(f"{trunk}: remote tip {remote_sha[:9]} is not present locally — "
                         f"range unjudgeable; fetch and re-push")
            continue
        rc, out = git("log", "--format=%H", f"{remote_sha}..{local_sha}")
        if rc != 0:
            notes.append(f"{trunk}: cannot walk {remote_sha[:9]}..{local_sha[:9]}")
            continue
        for sha in out.split():
            judged += 1
            _, subj = git("log", "-1", "--format=%s", sha)
            subj = subj.strip()
            _, names = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha)
            paths = {p for p in names.split("\n") if p.strip()}
            claims = re.match(subject_pat, subj) is not None
            only_licensed = paths == allowed
            if claims and not only_licensed:
                extra = sorted(paths - allowed)
                findings.append(
                    f"  {sha[:9]} claims the Step 5b backfill subject while touching "
                    f"{len(extra)} path(s) outside it: {', '.join(extra[:4])}"
                    f"{' …' if len(extra) > 4 else ''}")
            elif only_licensed and not claims:
                findings.append(
                    f"  {sha[:9]} rewrites {', '.join(sorted(allowed))} alone on a direct push "
                    f"to {trunk}, under a subject Step 5b does not license: \"{subj}\"")

    for n in notes:
        print(f"--trunk-push: {n}")
    if findings:
        sys.stderr.write(
            f"validate-audit-anchors: FAIL — {len(findings)} commit(s) on the push to '{trunk}' "
            f"fall outside the one direct-to-trunk commit retro.md Step 5b licenses:\n")
        for f_ in findings:
            sys.stderr.write(f_ + "\n")
        sys.stderr.write(
            f"  The licensed commit edits {', '.join(sorted(allowed))} and nothing else, under:\n"
            f"    {example}\n"
            f"  Everything else reaches '{trunk}' through a PR (retro.md Step 6d).\n")
        sys.exit(1)
    if not judged and not notes:
        print(f"--trunk-push: PASS — this push does not target '{trunk}'")
    else:
        print(f"--trunk-push: PASS — {judged} commit(s) judged on the push to '{trunk}'")
    sys.exit(0)

# --- locate the generated region -------------------------------------------------------------
text = open(file_path).read()
end_idx = None
try:
    b = text.index(BEGIN)
    e = text.index(END, b) + len(END)
    end_idx = e
except ValueError:
    b = e = None

# `--check` and full `<file>` enforce the header region; `--entries` skips it (migration-safe:
# a consumer file predating this schema has no region yet and is not wedged before its retro).
if mode in ("check", "validate"):
    if end_idx is None:
        sys.stderr.write(
            f"validate-audit-anchors: FAIL — {file_path} has no '{label}' GENERATED header region.\n"
            f"  Re-seed it with: scripts/ai-dlc/validate-audit-anchors.sh --render\n")
        sys.exit(1)
    if text[b:e] + "\n" != render():
        sys.stderr.write(
            f"validate-audit-anchors: FAIL — {file_path}'s header region has drifted from the schema.\n"
            f"  It was hand-edited or the schema changed. Re-render: scripts/ai-dlc/validate-audit-anchors.sh --render\n")
        sys.exit(1)
    if mode == "check":
        sys.exit(0)

# --- validate / entries mode: check every entry against `fields` ------------------------------
# Parse the flat YAML entry list without PyYAML. An entry begins at a top-level "- key: value"
# line; subsequent indented "key: value" lines belong to it. When a region is present we parse
# only below it; otherwise the whole file (the header's "- `sprint:` ..." prose bullets start with
# a backtick, so they never match the entry regex either way).
def clean(v):
    # strip a trailing unquoted YAML "# comment" (whitespace + hash onward), then surrounding space
    return re.sub(r"\s+#.*$", "", v).strip()

body = text[end_idx:] if end_idx is not None else text
entries, cur = [], None
for raw in body.splitlines():
    line = raw.rstrip("\n")
    m = re.match(r"^-\s+([A-Za-z_]\w*):\s*(.*)$", line)          # start of a new entry
    if m:
        if cur is not None:
            entries.append(cur)
        cur = {}
        cur[m.group(1)] = clean(m.group(2))
        continue
    if cur is not None:
        m2 = re.match(r"^\s+([A-Za-z_]\w*):\s*(.*)$", line)      # a field of the current entry
        if m2:
            cur[m2.group(1)] = clean(m2.group(2))
        elif line.strip() == "" or line.strip() == "```":
            continue                                             # blanks / fence lines are fine
        else:
            entries.append(cur); cur = None                     # any other line ends the entry
if cur is not None:
    entries.append(cur)

# --- close-record: APPEND the anchor for a sprint that closed without a retro-PR merge --------
# THE ONLY WRITER OF A NON-RETRO ANCHOR. retro.md Step 5b writes the retro one; a sprint that was
# reset or abandoned after consuming its number reached neither, so the chain simply had a hole and
# the next sprint's Check 18 failed closed on it. That is the correct posture for a MISSING anchor
# and the wrong one for a DELIBERATE close, and until this mode existed the two were the same
# observation.
#
# IT IS A WRITER BECAUSE THE RECORD IS READ BY A FAIL-CLOSED GATE. The alternative was prose telling
# a lead the field order and the placeholder spelling, which is a record retyped at the one moment
# the sprint is already going wrong. Rendered here, validated by the same `fields` loop every other
# entry goes through, and refused outright if it would not pass that loop.
#
# IT DOES NOT WEAKEN THE GATE. `sha` is REQUIRED to resolve to a real commit — the point the sprint
# actually stopped at — so the next sprint's audit window keeps a true lower bound. This mode fills
# the hole; it never waives the anchor.
if mode == "close-record":
    reason = os.environ.get("REASON", "")
    sha    = os.environ.get("CLOSE_SHA", "")
    spec   = fields.get("close_reason", {})
    allowed = spec.get("enum") or []

    def wfail(msg):
        sys.stderr.write(f"validate-audit-anchors: FAIL — --close-record ({file_path}, "
                         f"sprint {os.environ.get('SPRINT','?')}): {msg}\n")
        sys.exit(1)

    # The closed set is READ FROM THE SCHEMA. Restating the members here would be the second
    # declaration this file's whole $comment exists to have deleted.
    if not allowed:
        wfail("the schema declares no close_reason enum, so there is no closed set to write "
              "against. Refusing to invent one.")
    if reason not in allowed:
        wfail(f"reason '{reason}' is not one of {', '.join(allowed)}.")

    # RESOLVE THE SHA BEFORE WRITING, not at read time. A close record whose anchor does not
    # resolve is exactly the wedge this mode removes, and writing one would move the failure from
    # the sprint that can still fix it to the next sprint's gate.
    try:
        r = subprocess.run(["git", "rev-parse", "--verify", "-q", f"{sha}^{{commit}}"],
                           capture_output=True, text=True)
    except OSError as e:
        wfail(f"git is not runnable here ({e}), so '{sha}' could not be resolved.")
    resolved = r.stdout.strip()
    if r.returncode != 0 or not resolved:
        wfail(f"sha '{sha}' does not resolve to a commit in the repository this ran in "
              f"({os.getcwd()}). A close record must carry the commit the sprint stopped at.")
    if "PENDING" in sha.upper():
        wfail(f"sha '{sha}' is a PENDING placeholder. A close record is written when the sprint "
              f"has already stopped, so the commit is knowable now — that is what distinguishes "
              f"it from a retro anchor awaiting its merge.")

    n = os.environ["SPRINT"]
    if any(e.get("sprint") == n for e in entries):
        wfail(f"an entry for sprint {n} already exists. Appending a second one leaves two "
              f"answers for the sprint Check 18 resolves, and this mode will not create that.")

    lines = [f"- sprint: {n}",
             f"  sha: {resolved}",
             f"  close_reason: {reason}"]
    with open(file_path, "r") as fh:
        existing = fh.read()
    sep = "" if existing.endswith("\n") else "\n"
    with open(file_path, "a") as fh:
        fh.write(sep + "\n".join(lines) + "\n")
    sys.stderr.write(f"validate-audit-anchors: --close-record OK — appended sprint {n} "
                     f"({reason}) anchored at {resolved}. Re-run --entries to validate the file.\n")
    print(resolved)
    sys.exit(0)

# --- prior-sprint-sha: resolve the anchor Check 18 opens its audit window on ------------------
# Reuses the entry parser above rather than adding a grammar. The one it replaces was an awk in
# validate-mandatory-rules.sh keyed on `$1=="-" && $2=="sprint:"`; that spelling could not see a
# fenced list, could not skip the GENERATED header, and was the second reader of one artifact.
#
# EVERY OUTCOME NAMES ITSELF AND ITS COUNTS. The four failure causes are distinct sentences, and a
# resolution says how many entries it scanned and how many matched — a resolver that found its
# answer in an empty file would otherwise report exactly what a real resolution reports.
if mode == "prior-sprint-sha":
    current = int(os.environ["SPRINT"])
    prior   = current - 1

    def fail(msg):
        sys.stderr.write(f"validate-audit-anchors: FAIL — --prior-sprint-sha ({file_path}, "
                         f"sprint {current} -> prior {prior}): {msg}\n")
        sys.exit(1)

    scanned = len(entries)
    if scanned == 0:
        fail(f"no entries at all in the file — nothing to resolve. Step 5b of the prior sprint's "
             f"retro appends the entry this gate opens its audit window on.")
    matches = [e for e in entries if e.get("sprint", "") == str(prior)]
    if not matches:
        seen = ", ".join(e.get("sprint", "?") for e in entries[-6:])
        fail(f"no entry for sprint {prior} among the {scanned} scanned "
             f"(last sprints seen: {seen}). Silent skip on a missing audit-anchor is forbidden.")
    if len(matches) > 1:
        sys.stderr.write(f"validate-audit-anchors: NOTE — {len(matches)} entries declare "
                         f"sprint {prior}; taking the last one appended.\n")
    raw = matches[-1].get("sha", "")
    if not raw:
        fail(f"the sprint {prior} entry has no 'sha'.")
    # PENDING is called out on its own because it is a different situation with a different
    # remedy: the prior retro's PR has not merged, so the SHA is not knowable yet. Decided by the
    # value, not by git, so the message is right even where the repo could not answer either way.
    if "PENDING" in raw.upper():
        fail(f"the sprint {prior} entry's sha is still the placeholder '{raw}'. The prior retro's "
             f"PR has not been merged and backfilled (retro.md Step 5b).")
    try:
        r = subprocess.run(["git", "rev-parse", "--verify", "-q", f"{raw}^{{commit}}"],
                           capture_output=True, text=True)
        resolved = r.stdout.strip()
        rc = r.returncode
    except OSError as e:
        fail(f"git is not runnable here ({e}), so '{raw}' could not be resolved. "
             f"This mode answers a question about a repository and will not guess without one.")
    if rc != 0 or not resolved:
        fail(f"the sprint {prior} entry's sha '{raw}' does not resolve to a commit in the "
             f"repository this ran in ({os.getcwd()}).")
    # A NON-RETRO BASE RESOLVES, AND IT SAYS SO. The window's lower bound is then the point an
    # abandoned or reset sprint stopped at, not a retro-PR merge. That is a legitimate anchor and
    # the gate passes on it — but an operator reading the audit window has to be able to tell the
    # two apart, and a resolution that looked identical either way would not let them.
    cr = matches[-1].get("close_reason", "")
    if cr:
        sys.stderr.write(f"validate-audit-anchors: NOTE — sprint {prior} was closed WITHOUT a "
                         f"retro-PR merge (close_reason: {cr}). The audit window opens at the "
                         f"commit that sprint stopped at, not at a merge.\n")
    # CONTIGUITY, BELOW THE PRIOR SPRINT (BL-007). The resolution above is a 1-deep link: a hole
    # at N-1 fails closed, and a hole at N-2 or older was invisible forever, because nothing
    # revisits it and retro Step 5b prunes the live file to its 3 newest entries.
    #
    # POSTURE: PENDING, NEVER A GATE FAILURE. Both callers read a non-zero exit as "the anchor did
    # not resolve" — Check 18 fails closed, Check 5 SKIPs — and the anchor HAS resolved. A hole
    # older than the prior sprint does not change the audit window's lower bound, and consumer
    # chains already carrying one (the reference consumer's archive has several) must not be
    # wedged by a check that arrived after the hole did. So the exit code and stdout are
    # untouched and the finding is one stderr line naming each missing sprint and the remedy.
    #
    # THE SET, AND WHY IT IS A SET. Membership, not adjacency: real chains carry entries out of
    # order (267 appended before 266), and an adjacency scan reads that as two holes.
    #
    # THE FLOOR, AND WHY IT READS THE ARCHIVE'S LAST SPRINT. The lowest sprint in the live file
    # alone misses exactly the case the entry describes: a hole at the live/archive seam is pruned
    # out of the live file's range by the very retro that would expose it. So the floor is one past
    # the archive's highest sprint when the sibling `<stem>-archive.md` exists and is lower than
    # the live minimum. Holes INSIDE the archive are not scanned: it is a write-only sink with no
    # validator by design, and indicting its history would fire on every consumer that has one.
    def sprint_ints(ents):
        out = set()
        for e_ in ents:
            try:
                out.add(int(e_.get("sprint", "")))
            except ValueError:
                pass
        return out
    present = sprint_ints(entries)
    archive_max = None
    arch_path = re.sub(r"\.md$", "", file_path) + "-archive.md"
    if arch_path != file_path and os.path.isfile(arch_path):
        try:
            atext = open(arch_path).read()
        except OSError:
            atext = ""
        anums = {int(m_.group(1)) for m_ in re.finditer(r"(?m)^-\s+sprint:\s*([0-9]+)\s*$", atext)}
        if anums:
            archive_max = max(anums)
    # Only the archive's MAXIMUM is read. The scanned range starts above it, so no archive member
    # can fall inside the range and adding them to `present` would change no verdict.
    live_below = [n_ for n_ in sprint_ints(entries) if n_ < prior]
    floor = min(live_below) if live_below else prior
    if archive_max is not None and archive_max + 1 < floor:
        floor = archive_max + 1
    missing = [n_ for n_ in range(floor, prior) if n_ not in present]
    if missing:
        shown = ", ".join(str(n_) for n_ in missing[:12]) + (" …" if len(missing) > 12 else "")
        sys.stderr.write(f"validate-audit-anchors: PENDING — contiguity: no entry for "
                         f"{len(missing)} sprint(s) between {floor} and prior {prior}: {shown}. "
                         f"The prior-sprint anchor resolved, so the exit status is unchanged and "
                         f"this is not a gate failure. Record each hole with --close-record "
                         f"<file> <N> <reset|abandoned> <sha> if that sprint was closed without "
                         f"a retro.\n")
    sys.stderr.write(f"validate-audit-anchors: --prior-sprint-sha OK — scanned {scanned} entr"
                     f"{'y' if scanned == 1 else 'ies'}, sprint {prior} -> {resolved}\n")
    print(resolved)
    sys.exit(0)

errors = []
if not entries:
    errors.append("no entries found below the header (expected at least the bootstrap entry)")

for i, ent in enumerate(entries):
    tag = ent.get("sprint", f"#{i}")
    for name, spec in fields.items():
        val = ent.get(name)
        if val is None or val == "":
            if spec.get("required"):
                errors.append(f"entry sprint={tag}: missing required field '{name}' ({spec.get('desc','')})")
            continue
        pat = spec.get("pattern")
        if pat and not re.match(pat, val):
            errors.append(f"entry sprint={tag}: field '{name}'='{val}' does not match {pat}")
        # A closed set is enforced FROM the schema's own `enum`, never from a pattern restating
        # it here. The members are read by scripts/render-vocabulary-index.sh out of the same
        # array, so the enforcement and the published vocabulary cannot disagree.
        allowed = spec.get("enum")
        if allowed and val not in allowed:
            errors.append(f"entry sprint={tag}: field '{name}'='{val}' is not one of "
                          f"{', '.join(allowed)}")

if errors:
    sys.stderr.write(f"validate-audit-anchors: FAIL — {file_path}:\n")
    for msg in errors:
        sys.stderr.write(f"  - {msg}\n")
    sys.exit(1)

# Say what was validated. A pass that names no count is indistinguishable from a pass that
# compared nothing, and the empty-entry case above is the only thing standing between the two.
print(f"validate-audit-anchors: {mode} PASS — {len(entries)} "
      f"entr{'y' if len(entries) == 1 else 'ies'} validated in {file_path}")
sys.exit(0)
PY
}
# Loadable: sourcing defines vaa_main and runs nothing; run as a program, it runs vaa_main.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vaa_main "$@"
