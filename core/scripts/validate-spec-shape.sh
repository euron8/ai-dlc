#!/bin/bash
#
# validate-spec-shape.sh — the SHAPE half of Check 29 (spec kernel integrity), enforcement-map id 29a.
# A SPEC.md written by bmad-spec is read for five shape properties; the substance half stays with the
# gate adjudicator, which reads this script's output and does not re-derive it.
#
# USAGE
#   validate-spec-shape.sh <SPEC.md>
#       File form: the author's and every repair's last action.
#   validate-spec-shape.sh --sprint <N> --gate-step <step.md>
#       Gate form: resolves <root>/_bmad-output/specs/s<N>/*/SPEC.md itself and requires exactly one.
#       <root> is found by walking up from this script for a .git, .claude/ or core/skills/ai-dlc marker;
#       AI_DLC_PROJECT_ROOT overrides the walk, and CLAUDE_PROJECT_DIR is consulted only when the walk
#       finds nothing. The opening planning steps are vrc_opening_steps (validate-request-coverage.sh,
#       sourced) over the route-fresh-start.md that gate_run.py's find_skill_dir resolves under <root>.
#
# GRAMMAR
#   A capability block opens at `- **CAP-<n>[a-z]***` (the bold closing right after the id), only inside
#   `## Capabilities`, and runs to the next block or the next `#`/`##` heading. A field is a 2-space list
#   item opening with a bold label: `  - **intent:**`, `  - **success:**`, `  - **success (<label>):**`.
#   A success bullet is the field's inline value, or a list item indented exactly 4 spaces under it.
#   Deeper items join the item above; a non-blank line with no list marker is a wrapped continuation and
#   joins the item above; a 2-space item with no bold field label ends the field.
#   A fenced line is never structure: a line whose stripped text starts with 3 or more backticks or
#   tildes opens a fence, which closes only on a line holding nothing but a run of the same character at
#   least as long as the opener's (CommonMark: a shorter run inside a longer fence is body text); the
#   opener, the body and the closer match no heading, block, field or item pattern. A fence still open at
#   the end of the file is a refusal (exit 2) naming its opening line.
#
# ARMS (only these)
#   S1  each CAP block has a non-empty intent and at least one success bullet
#   S2  each success bullet, after stripping code-fence backticks and a leading bold label (`**x:**` or
#       `**x**:`), matches
#       ^(THE|WHILE|WHEN|WHERE|IF)\b.*\bSHALL\b
#   S3  `## Non-goals` holds at least one bullet
#   S4  no CAP id is defined twice
#   S5  WARN only: no sentence of 8 or more words appears twice in the unwrapped body; one WARN per
#       pair of lines, naming both
#   Each finding prints `<file>:<line> <arm> <CAP-id> <text>`.
#
# EXIT
#   0  clean (WARN lines may print)
#   1  a finding; in the gate form also specs/s<N>/ absent at a non-opening step, or present with no SPEC
#   2  refusal: unreadable file, a code fence never closed, no `## Capabilities` heading, no capability block, more than one SPEC in
#      the gate form, bad arguments, or an unresolvable root or route table
#   3  NOT-YET-AUTHORED: gate form, --gate-step is an opening planning step and specs/s<N>/ is absent
#
# Compatible with bash 3.2+ and Python 3.

# In process: source this file and call vss_main with the same argv (the guard at the end returns
# before vss_main runs). The vss_ prefix keeps clear of vrc_opening_steps and vrc_main, which the gate
# form sources from validate-request-coverage.sh.

vss_usage() {
  echo "usage: validate-spec-shape.sh <SPEC.md> | --sprint <N> --gate-step <step.md>" >&2
  exit 2
}

vss_lint_file() { # vss_lint_file <SPEC.md> -> the arms' exit
  if [ ! -f "$1" ] || [ ! -r "$1" ]; then
    echo "ERROR: validate-spec-shape: cannot read $1" >&2
    return 2
  fi
  python3 -B - "$1" <<'PYEOF'
import re, sys

path = sys.argv[1]
try:
    lines = open(path, encoding="utf-8", errors="replace").read().split("\n")
except OSError as e:
    print("ERROR: validate-spec-shape: cannot read %s: %s" % (path, e))
    sys.exit(2)

H2 = re.compile(r"^#{1,2}\s")
CAP_HEAD = re.compile(r"^##\s+Capabilities\s*$")
NONGOALS_HEAD = re.compile(r"^##\s+Non-goals\s*$", re.I)
CAP_OPEN = re.compile(r"^- \*\*(CAP-[0-9]+[a-z]*)\*\*")
FIELD = re.compile(r"^  [-*+] \*\*([^*]+?)\*\*(.*)$")
ITEM = re.compile(r"^( *)(?:[-*+]|[0-9]+[.)])\s+(.*)$")
EARS = re.compile(r"^(THE|WHILE|WHEN|WHERE|IF)\b.*\bSHALL\b")
LABEL = re.compile(r"^\*\*(?:[^*]+:\*\*|[^*]+\*\*:)\s*")

FENCE_OPEN = re.compile(r"^(`{3,}|~{3,})")

# The one fence mask: fenced[i] is True for a fence's opener, body and closer. Every structural pattern
# below and S5 read it; none tracks a fence of its own.
fenced = [False] * len(lines)
fence_ch, fence_len, fence_at = None, 0, 0
for i, l in enumerate(lines):
    st = l.strip()
    if fence_ch is None:
        fo = FENCE_OPEN.match(st)
        if fo:
            fence_ch, fence_len, fence_at = fo.group(1)[0], len(fo.group(1)), i + 1
            fenced[i] = True
    else:
        fenced[i] = True
        if len(st) >= fence_len and st == fence_ch * len(st):
            fence_ch = None
if fence_ch is not None:
    print("ERROR: validate-spec-shape: %s: the code fence opened at line %d is never closed" % (path, fence_at))
    sys.exit(2)

findings, warns = [], []

def find(n, arm, cap, text):
    findings.append("%s:%d %s %s %s" % (path, n, arm, cap, text))

cap_line = next((i for i, l in enumerate(lines) if not fenced[i] and CAP_HEAD.match(l)), None)
if cap_line is None:
    print("ERROR: validate-spec-shape: %s has no '## Capabilities' heading" % path)
    sys.exit(2)

# ---- capability blocks -------------------------------------------------------------------
blocks = []          # dicts: id, line, intent (str), success (list of [line, text])
cur = None           # current block
field = None         # None | "intent" | "success" | "other"
item = None          # the item continuations join into: [line, text] or None
i = cap_line + 1
while i < len(lines):
    l = lines[i]
    n = i + 1
    if not fenced[i] and H2.match(l):
        break
    m = None if fenced[i] else CAP_OPEN.match(l)
    if m:
        cur = {"id": m.group(1), "line": n, "intent": "", "success": []}
        blocks.append(cur)
        field, item = None, None
        i += 1
        continue
    if cur is None or not l.strip():
        i += 1
        continue
    fm = None if fenced[i] else FIELD.match(l)
    im = None if fenced[i] else ITEM.match(l)
    if fm:
        label = fm.group(1).strip()
        rest = fm.group(2)
        if label.endswith(":"):
            label = label[:-1].strip()
        else:
            rest = re.sub(r"^:", "", rest)
        rest = rest.strip()
        low = label.lower()
        if low == "intent":
            field = "intent"
            cur["intent"] = rest
            item = None
        elif low == "success" or re.match(r"^success\s*\(.*\)$", low):
            field = "success"
            item = None
            if rest:
                item = [n, rest]
                cur["success"].append(item)
        else:
            field, item = "other", None
    elif im:
        ind = len(im.group(1))
        text = im.group(2).strip()
        if ind < 2:
            field, item = None, None
        elif ind < 4:
            field, item = None, None          # a 2-space item with no bold field label ends the field
        elif field == "success":
            if ind == 4:
                item = [n, text]
                cur["success"].append(item)
            elif item is not None:
                item[1] += " " + text
        elif field == "intent":
            cur["intent"] += " " + text
    else:
        text = l.strip()
        if field == "success" and item is not None:
            item[1] += " " + text
        elif field == "intent":
            cur["intent"] += " " + text
    i += 1

if not blocks:
    print("ERROR: validate-spec-shape: %s has no '- **CAP-<n>**' block under '## Capabilities'" % path)
    sys.exit(2)

seen = {}
nbul = 0
for b in blocks:
    if not b["intent"].strip():
        find(b["line"], "S1", b["id"], "no non-empty intent")
    if not b["success"]:
        find(b["line"], "S1", b["id"], "no success bullet")
    if b["id"] in seen:
        find(b["line"], "S4", b["id"], "defined twice (first at line %d)" % seen[b["id"]])
    else:
        seen[b["id"]] = b["line"]
    for ln, text in b["success"]:
        nbul += 1
        t = text.replace("`", "").strip()
        t = LABEL.sub("", t, count=1).strip()
        if not EARS.match(t):
            find(ln, "S2", b["id"], "success bullet is not '(THE|WHILE|WHEN|WHERE|IF) ... SHALL': %s" % text)

# ---- S3: Non-goals ------------------------------------------------------------------------
ng = next((i for i, l in enumerate(lines) if not fenced[i] and NONGOALS_HEAD.match(l)), None)
if ng is None:
    find(1, "S3", "-", "no '## Non-goals' section")
else:
    j, has = ng + 1, False
    while j < len(lines) and (fenced[j] or not H2.match(lines[j])):
        if not fenced[j] and ITEM.match(lines[j]) and ITEM.match(lines[j]).group(2).strip():
            has = True
            break
        j += 1
    if not has:
        find(ng + 1, "S3", "-", "'## Non-goals' holds no bullet")

# ---- S5 (WARN): a sentence of 8+ words stated twice, on the unwrapped body ----------------
def cap_at(n):
    c = "-"
    for b in blocks:
        if b["line"] <= n:
            c = b["id"]
    return c

units, u = [], None          # [first line, text]
for i, l in enumerate(lines):
    s = l.strip()
    if fenced[i] or not s:
        u = None
        continue
    if l.startswith("#") or ITEM.match(l) or u is None:
        im = ITEM.match(l)
        u = [i + 1, (im.group(2) if im else s.lstrip("#")).strip()]
        units.append(u)
    else:
        u[1] += " " + s
sent_seen, pairs = {}, set()     # one WARN per (line, earlier line) pair
for ln, text in units:
    for sent in re.split(r"(?<=[.!?])\s+", text):
        key = " ".join(sent.split())
        if len(key.split()) < 8:
            continue
        if key in sent_seen and sent_seen[key] != ln:
            if (ln, sent_seen[key]) not in pairs:
                pairs.add((ln, sent_seen[key]))
                warns.append("%s:%d S5 %s WARN sentence also at line %d: %s" % (path, ln, cap_at(ln), sent_seen[key], key))
        else:
            sent_seen.setdefault(key, ln)

for f in findings:
    print(f)
if findings:
    print("FAIL: validate-spec-shape: %d finding(s) in %s" % (len(findings), path))
else:
    print("OK: validate-spec-shape: %s: %d capability block(s), %d success bullet(s), %d WARN" % (path, len(blocks), nbul, len(warns)))
for w in warns:
    print(w)
sys.exit(1 if findings else 0)
PYEOF
}

vss_main() {
set -u

SPRINT=""
GATE_STEP=""
FILE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --sprint)    [ $# -ge 2 ] || vss_usage; SPRINT="$2"; shift 2 ;;
    --gate-step) [ $# -ge 2 ] || vss_usage; GATE_STEP="$2"; shift 2 ;;
    -h|--help)   vss_usage ;;
    -*)          echo "ERROR: unknown argument: $1" >&2; vss_usage ;;
    *)           [ -z "$FILE" ] || vss_usage; FILE="$1"; shift ;;
  esac
done

# ---- file form -------------------------------------------------------------------------------
if [ -n "$FILE" ]; then
  [ -z "$SPRINT" ] && [ -z "$GATE_STEP" ] || vss_usage
  vss_lint_file "$FILE"
  exit $?
fi

# ---- gate form -------------------------------------------------------------------------------
[ -n "$SPRINT" ] && [ -n "$GATE_STEP" ] || vss_usage
[[ "$SPRINT" =~ ^[0-9]+$ ]] || { echo "ERROR: --sprint must be digits, got: $SPRINT" >&2; exit 2; }
[[ "$GATE_STEP" =~ ^[A-Za-z0-9_.-]+\.md$ ]] || {
  echo "ERROR: --gate-step must be a step file basename (<name>.md), got: $GATE_STEP" >&2; exit 2; }

# --- AI_DLC_ROOT ------------------------------------------------------------
# Walk UP for a marker, never a fixed number of `..` hops: this script runs from <root>/core/scripts/,
# <root>/scripts/ai-dlc/ and <root>/scripts/. Inline in every script that needs it, because locating a
# shared lib is the same problem. core/fixtures/validator-path-resolution asserts both layouts agree.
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

SPECS="$AI_DLC_ROOT/_bmad-output/specs/s$SPRINT/"

if [ ! -d "$SPECS" ]; then
  # Every line on this path names the absolute $SPECS, so a wrong root reads differently.
  VRC="$AI_DLC_SELF_DIR/validate-request-coverage.sh"
  [ -f "$VRC" ] || {
    echo "ERROR: $SPECS is absent and validate-request-coverage.sh (vrc_opening_steps) is not beside this" >&2
    echo "       script at $VRC, so --gate-step $GATE_STEP cannot be classified." >&2
    exit 2
  }
  # shellcheck source=/dev/null
  . "$VRC" || { echo "ERROR: $SPECS is absent and sourcing $VRC failed." >&2; exit 2; }
  ROUTE=""
  if [ -f "$AI_DLC_SELF_DIR/gate_run.py" ]; then
    ROUTE="$(python3 -B -c '
import sys
sys.path.insert(0, sys.argv[1])
import gate_run
try:
    print(gate_run.find_skill_dir(sys.argv[2]) + "/steps/route-fresh-start.md")
except gate_run.Exit:
    pass' "$AI_DLC_SELF_DIR" "$AI_DLC_ROOT" 2>/dev/null)" || ROUTE=""
  fi
  if [ -z "$ROUTE" ] || [ ! -f "$ROUTE" ]; then
    echo "ERROR: $SPECS is absent and route-fresh-start.md was not found through gate_run.py's" >&2
    echo "       find_skill_dir under $AI_DLC_ROOT, so --gate-step $GATE_STEP cannot be classified." >&2
    exit 2
  fi
  OPEN="$(vrc_opening_steps "$ROUTE")"
  [ -n "$OPEN" ] || {
    echo "ERROR: $SPECS is absent and $ROUTE yields no opening planning step; the route table did not parse." >&2
    exit 2
  }
  case "
$OPEN
" in
    *"
$GATE_STEP
"*)
      echo "NOT-YET-AUTHORED: $SPECS is not owed at the opening planning gate ($GATE_STEP)"
      exit 3 ;;
  esac
  echo "FAIL: $SPECS is absent at $GATE_STEP, which is not an opening planning step." >&2
  echo "      Author this sprint's kernel with bmad-spec." >&2
  exit 1
fi

N_SPEC=0
ONE=""
for f in "$SPECS"*/SPEC.md; do
  [ -f "$f" ] || continue
  N_SPEC=$((N_SPEC + 1))
  ONE="$f"
done
if [ "$N_SPEC" -eq 0 ]; then
  echo "FAIL: $SPECS holds no */SPEC.md at $GATE_STEP. Author this sprint's kernel with bmad-spec." >&2
  exit 1
fi
if [ "$N_SPEC" -gt 1 ]; then
  echo "ERROR: $SPECS holds $N_SPEC */SPEC.md files; the gate form requires exactly one." >&2
  exit 2
fi
vss_lint_file "$ONE"
exit $?
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vss_main "$@"
