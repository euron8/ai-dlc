#!/usr/bin/env bash
vgm_main() {
set -euo pipefail

# validate-gate-manifest.sh — two-way resolve between the GATE_MANIFEST table and
# the `<!-- CHECK_LOADED: <id> -->` anchors in gate-validation.md.
#
# Gate-type slicing loads checks by gate type. A manifest ID with no matching
# anchor, or an anchor no manifest row claims, silently mis-slices a gate: the
# gate runs, reports PASS, and the missing check never fires.
#
# THE TABLE THIS RESOLVES IS THE ONE THE LEAD LOADS, NOT NECESSARILY CORE'S.
# Under Rule 27 an `overrides/` entry shadowing the manifest section REPLACES it
# at load time, and `extensions/checks/` entries add checks with anchors of their
# own. Through v0.176.0 this script read core and nothing else, so on a layered
# consumer it validated a table nobody reads and reported PASS on it. That is not
# a weaker version of the guarantee in the paragraph above — it is the exact
# failure that paragraph describes, produced by the guard against it. Measured on
# the reference consumer at 0.176.0: an override added `34` to the `implementation`
# row, `34` was defined in `extensions/checks/` with no anchor, and every gate that
# should have loaded that consumer's protected-core-path guard passed without it
# while this script printed PASS.
#
# So the resolve runs against the RENDERED manifest:
#   manifest = the overrides/ entry that shadows the manifest section, else core's
#   anchors  = core ∪ extensions/ hooking this file ∪ overrides/ shadowing it
#   claimed  = every manifest row's ids ∪ the anchors of every extension that
#              declares `gate_types:`
#
# CODES (claimed by layer-contract.yaml; I36 joins this vocabulary both ways):
#   GM1 a check DEFINED as a heading in an extensions/ entry hooking this file that
#       carries no CHECK_LOADED anchor and is named by no manifest row. It is neither
#       MISSING (that needs a row) nor an ORPHAN (that needs an anchor), so it fell
#       through both directions of the resolve and this script printed PASS while the
#       check had never run. Measured on the reference consumer at 0.196.0: THREE
#       (`19b`, `35`, and the retired tombstone `33`) — and the consumer had already
#       hand-remediated this same state twice, for Check 25 and Check 2a, each time
#       by adding an integer to a row rather than by anything that would catch the
#       next one.
#   GM4 a `carry_by_gate:` or `read_roots:` declaration the carry-forward cannot act on: a gate type that
#       is not planning, story or sprint-review, a check whose effective class there is not llm, a gate
#       with no root list, a root that is not project-root-relative with only {sprint} as a token, or any
#       key on Check 3. A `carry_exclude` member with no literal text to search a check body for is refused too.
#   GM2 a `gate_types:` declaration no loader can act on — declared on an entry
#       hooking another file, on an entry with no anchor to file, or naming a gate
#       type the rendered manifest has no row for.
#
# CARRY-BIND joins `carry_exclude` in enforcement-map.yaml to the transient half of pipeline-state-paths.json, both
# ways, less the exceptions listed beside the arm. It has no GM code: a GM code is a clause of layer-contract.yaml,
# and both files of this join are core's, so no layer entry can break it.
#
# WHY `gate_types:` EXISTS AT ALL. Before it, the only way to make an extension's
# check loadable was an overrides/ entry SHADOWING this whole manifest section, since
# the row is the only place an id can be claimed. That is a 130-line shadow carrying
# the whole section's base_sha drift in order to add one integer to one row, and on
# the reference consumer that shadow also silently dropped two paragraphs of core
# prose — including the canonical gate-type enum — while its own first line claimed
# it was "identical to core, with one change". The key removes the reason to write it.
#
# MINIMUM MECHANISM (Rule 26(c)). Failure caught: a consumer's effective manifest
# and effective anchor set disagree, so a claimed check never loads. NOT caught:
# the anchor set is a UNION, so an override that shadows a CHECK section and drops
# that check's anchor stays invisible — core's copy of the anchor survives in the
# pool. Closing that needs section-level rendering through precedence, which is a
# document renderer, not a resolver; the union is the cheapest thing that catches
# the observed failure. False-positive cost: measured on the reference consumer,
# the layered resolve reports MISSING none / ORPHAN none — 42 ids, 42 anchors — so
# the set is empty, not merely small. Remove this note when the manifest is
# resolved by rendering sections through precedence rather than unioning anchors.
#
# usage:
#   validate-gate-manifest.sh [<gate-validation.md>]
#
# WITH NO ARGUMENT the file is resolved under the PROJECT ROOT, never relative to the
# process cwd. The cwd form read whichever tree the caller happened to be standing in:
# driven from another ai-dlc checkout it resolved THAT checkout's gate-validation.md and
# reported about it by name, and every other cwd was a refusal — so the one cwd that
# produces a wrong answer is the one that looks like a working run. An explicit `$1` is
# still the contract and still wins; only the default moved.
#
# exit 0 = both directions resolve
# exit 1 = MISSING or ORPHAN ids, or a GM1, GM3, GM4 or CARRY-BIND finding
# exit 2 = the scan could not be performed (usage, unreadable file, unparseable
#          manifest, or an undecidable layer state). Never degrades to a pass: a
#          comparison of nothing reads exactly like a clean resolve, which is the
#          defect this file exists to make impossible.
#
# Every id is DERIVED from the file. No check id is hard-coded here, and neither
# is the manifest section's heading: it is read back out of the core file so the
# override anchors join against what core actually spells.

# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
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

FILE="${1:-}"
if [ -z "$FILE" ]; then
  for c in "$AI_DLC_ROOT/.claude/skills/ai-dlc/steps/gate-validation.md" \
           "$AI_DLC_ROOT/core/skills/ai-dlc/steps/gate-validation.md"; do
    [ -f "$c" ] && { FILE="$c"; break; }
  done
fi
# THE REFUSAL NAMES THE ROOT IT SEARCHED. Without it the message is identical from
# every tree, which is both unhelpful to an operator and unfalsifiable to a fixture:
# `core/fixtures/validator-path-resolution` scores a script inert when a wrong root
# produces the same bytes, and an inert script's agreement assertion proves nothing.
[ -n "$FILE" ] || {
  echo "usage: validate-gate-manifest.sh [<gate-validation.md>]" >&2
  echo "validate-gate-manifest: FAIL — no gate-validation.md found in either layout under ${AI_DLC_ROOT}" >&2
  exit 2
}
[ -f "$FILE" ] || { echo "validate-gate-manifest: FAIL — cannot read '$FILE'" >&2; exit 2; }
command -v python3 >/dev/null 2>&1 || { echo "validate-gate-manifest: FAIL — python3 required" >&2; exit 2; }

# Locate the layer dirs WITHOUT walking up a fixed number of `..` from a resolved
# script path (invariant I33). `install.sh` copies `core/skills/ai-dlc/` to
# `.claude/skills/ai-dlc/` as ONE subtree, so `overrides/` and `extensions/` are
# siblings of `steps/` in both layouts and the skill dir is a suffix strip, not a
# traversal. A `$1` pointing anywhere else gets a core-only resolve that SAYS so:
# a layered pass and an unlayered one must not print the same thing.
SKILL_DIR=""
LAYER_NOTE=""
case "$FILE" in
  */skills/ai-dlc/steps/gate-validation.md|skills/ai-dlc/steps/gate-validation.md)
    SKILL_DIR="${FILE%/steps/gate-validation.md}" ;;
  *)
    LAYER_NOTE="'$FILE' is not <…>/skills/ai-dlc/steps/gate-validation.md, so the sibling overrides/ and extensions/ cannot be located" ;;
esac

# The check-HEADING grammar. This assignment is byte-identical to the one in
# `core/scripts/validate-layer-entries.sh` and I47 asserts it — and, since the widening
# below, to `ANCHOR_RE` in `reconcile/relabel-extension-checks.sh` too, which I47 also
# asserts. It lives here in BASH rather than in the python below because python's `re` has
# no `[[:space:]]`, so a python spelling could not be the same string — and a second
# spelling of an anchor grammar is the defect I40's header records five times over.
CHECK_HEAD_RE='^#{2,4}[[:space:]]+(Check[[:space:]]+)?([0-9]+[a-z-]*|[A-Z]{1,3}[0-9]*)[[:space:]]*(\.|—)'

# Every check id a layer entry DEFINES as a heading, as `<file>\t<id>` lines. The
# python filters these to the entries that hook this file; collecting them here keeps
# the grammar single-spelled. A heading is how a check enters the rendered document,
# so a check that has one and never became an anchor is invisible to BOTH directions
# of the resolve below — see the UNLOADABLE arm.
EXT_HEADINGS=""
if [ -n "$SKILL_DIR" ] && [ -d "$SKILL_DIR/extensions" ]; then
  while IFS= read -r entry; do
    [ -n "$entry" ] || continue
    while IFS= read -r h; do
      [ -n "$h" ] || continue
      cid="$(printf '%s' "$h" | sed -E 's/^#+[[:space:]]+(Check[[:space:]]+)?//' | sed -E 's/[[:space:]]*(\.|—)$//')"
      EXT_HEADINGS="${EXT_HEADINGS}${entry}	${cid}
"
    done <<EOH
$(grep -Eho "$CHECK_HEAD_RE" "$entry" 2>/dev/null || true)
EOH
  done <<EOF
$(find "$SKILL_DIR/extensions" -name '*.md' ! -name 'README.md' 2>/dev/null | sort)
EOF
fi

AI_DLC_GM_SELF="$AI_DLC_SELF_DIR" AI_DLC_GM_ROOT="$AI_DLC_ROOT" python3 - "$FILE" "$SKILL_DIR" "$LAYER_NOTE" "$EXT_HEADINGS" <<'PY'
import json, os, re, subprocess, sys

path, skill_dir, layer_note = sys.argv[1], sys.argv[2], sys.argv[3]
ext_headings_raw = sys.argv[4] if len(sys.argv) > 4 else ""
src = open(path, encoding="utf-8", errors="replace").read()

ANCHOR_RE   = r"^<!-- CHECK_LOADED: (\S+) -->$"
MANIFEST_RE = ("GATE_MANIFEST v1", "GATE_MANIFEST_END")
HEADING_RE  = re.compile(r"^#{1,6}[ \t]+(.*?)[ \t]*$", re.M)


def read(p):
    return open(p, encoding="utf-8", errors="replace").read()


def anchors_in(text):
    return set(re.findall(ANCHOR_RE, text, re.M))


def manifest_block(text):
    """The GATE_MANIFEST region, or None. Same substring find the loader's own
    delimiters imply — the markers are HTML comments inside a fenced block, so a
    line-anchored regex would have to know the fence."""
    a, b = text.find(MANIFEST_RE[0]), text.find(MANIFEST_RE[1])
    return text[a:b] if (a >= 0 and b > a) else None


def heading_above(text, offset):
    """The nearest heading before `offset` — the section a shadow anchor has to
    name to replace this block. Derived, never spelled here. None is legitimate
    (a manifest under no heading at all): it means no ANCHORED shadow can claim
    the section, so only a whole-file shadow replaces it."""
    last = None
    for m in HEADING_RE.finditer(text, 0, offset):
        last = m.group(1)
    return last


def norm(s):
    return re.sub(r"\s+", " ", s.strip().lstrip("#").strip()).casefold()


def frontmatter(text, key):
    m = re.search(r"^%s:[ \t]*(.*)$" % re.escape(key), text, re.M)
    return m.group(1).strip() if m else ""


def target_file(value):
    """The core-relative FILE part of a `hooks:`/`shadows:` value. Same reduction
    validate-layer-entries.sh applies: everything before the first '#', spaces
    stripped, anything after a comma dropped (multi-anchor shadows)."""
    return value.split("#", 1)[0].replace(" ", "").split(",")[0]


def target_anchor(value):
    return value.split("#", 1)[1].strip() if "#" in value else ""


def layer_entries(d):
    out = []
    for root, _, files in os.walk(d):
        for n in sorted(files):
            if n.endswith(".md") and n != "README.md":
                out.append(os.path.join(root, n))
    return sorted(out)


def rel(p):
    return os.path.relpath(p, skill_dir) if skill_dir else p


def die(msg):
    sys.stderr.write(msg if msg.endswith("\n") else msg + "\n")
    sys.exit(2)


# --- core, first. A layered resolve still needs core to parse. ---------------
core_anchors = anchors_in(src)
if not core_anchors:
    die(f"validate-gate-manifest: FAIL — no '<!-- CHECK_LOADED: <id> -->' anchors in {path}.\n"
        "  Every manifest id would report as MISSING and every anchor as absent; the\n"
        "  resolve would be a comparison against an empty set.")

core_block = manifest_block(src)
if core_block is None:
    die(f"validate-gate-manifest: FAIL — no 'GATE_MANIFEST v1' … 'GATE_MANIFEST_END' region in {path}.")

section_heading = heading_above(src, src.find(MANIFEST_RE[0]))

# --- the layers -------------------------------------------------------------
ovr_dir = os.path.join(skill_dir, "overrides") if skill_dir else ""
ext_dir = os.path.join(skill_dir, "extensions") if skill_dir else ""
this_file = "steps/" + os.path.basename(path)

ext_anchors, ovr_anchors = set(), set()
bearing = []        # overrides that carry a manifest region
empty_shadow = []   # overrides that claim the section but carry no region

ext_hooking = set()   # entries whose `hooks:` names this file
ext_gt = {}           # those entries' declared gate types, by file
ext_per = {}          # per-check effective types by file: the `<!-- GATE_TYPES: ... -->` marker, else the entry's
gt_wrong_hook = []    # entries declaring gate_types: that hook something else


def unquote(v):
    """`gate_types:` is read back exactly as validate-layer-entries.sh reads it —
    a bare `#` opens a YAML comment, so an anchor-bearing value has to be quotable,
    and fm() returns the quotes literally. v0.196.0 shipped that defect on
    `extends:` and it parsed as a file named `'`."""
    v = v.strip()
    if len(v) >= 2 and v[0] == v[-1] and v[0] in "\"'":
        return v[1:-1].strip()
    return v


def gate_types_of(text):
    """A comma-separated list, or a YAML flow list — the spelling
    `enforcement-map.yaml` already uses for this same key per check
    (`gate_types: [universal]`). Accepting both means the one thing an author
    already knows how to write cannot be the thing that silently declares nothing."""
    v = unquote(frontmatter(text, "gate_types"))
    if v.startswith("[") and v.endswith("]"):
        v = v[1:-1]
    return [t.strip() for t in v.split(",") if t.strip()]


def check_types(text, gts):
    """{check id: types}: the `<!-- GATE_TYPES: a, b -->` line directly after an anchor (blank lines
    allowed) selects that check alone; an anchor without one takes the entry's `gate_types:`.
    gate-slice.sh reads the same marker, by the same rule."""
    out, lines = {}, text.split("\n")
    for i, l in enumerate(lines):
        m = re.match(ANCHOR_RE, l)
        if not m:
            continue
        out[m.group(1)] = list(gts)
        for nl in lines[i + 1:]:
            if not nl.strip():
                continue
            mm = re.match(r"^<!-- GATE_TYPES:([^>]*)-->[ \t]*$", nl.lstrip())
            if mm:
                out[m.group(1)] = [t.strip() for t in mm.group(1).split(",") if t.strip()]
            break
    return out


if skill_dir and os.path.isdir(ext_dir):
    for f in layer_entries(ext_dir):
        body = read(f)
        gts = gate_types_of(body)
        per = check_types(body, gts)
        if target_file(frontmatter(body, "hooks")) == this_file:
            ext_hooking.add(f)
            ext_anchors |= anchors_in(body)
            if gts or any(v for v in per.values()):
                ext_gt[f] = sorted({t for v in per.values() for t in v} | set(gts))
                ext_per[f] = per
        elif gts:
            gt_wrong_hook.append(f)

if skill_dir and os.path.isdir(ovr_dir):
    for f in layer_entries(ovr_dir):
        body = read(f)
        shadows = frontmatter(body, "shadows")
        if target_file(shadows) != this_file:
            continue
        ovr_anchors |= anchors_in(body)
        anchor = target_anchor(shadows)
        claims_section = (anchor == "") or (
            section_heading is not None and norm(anchor) == norm(section_heading))
        if manifest_block(body) is not None:
            bearing.append(f)
        elif claims_section:
            empty_shadow.append(f)

if empty_shadow:
    die("validate-gate-manifest: FAIL — an overrides/ entry replaces the manifest section\n"
        "  and carries no 'GATE_MANIFEST v1' … 'GATE_MANIFEST_END' region:\n"
        + "".join(f"    {rel(f)}\n" for f in empty_shadow) +
        "  The rendered document has NO manifest, so the lead loads no row at all.\n"
        "  Resolving core's table instead would validate a table nobody reads.")

if len(bearing) > 1:
    die("validate-gate-manifest: FAIL — two or more overrides/ entries each carry a\n"
        "  GATE_MANIFEST region:\n"
        + "".join(f"    {rel(f)}\n" for f in bearing) +
        "  Precedence between two shadows of one section is undefined, so the effective\n"
        "  table is undecidable. Picking one would make this scan's PASS unattributable.")

if bearing:
    manifest_src = rel(bearing[0])
    block = manifest_block(read(bearing[0]))
else:
    manifest_src = "core"
    block = core_block

anchors = core_anchors | ext_anchors | ovr_anchors

# --- resolve ----------------------------------------------------------------
rows = re.findall(r"^\|[ ]*([a-z][a-z-]*)[ ]*\|([^|]*)\|", block, re.M)
if not rows:
    die("validate-gate-manifest: FAIL — GATE_MANIFEST parsed zero rows. The scan would\n"
        "  pass by comparing nothing.")
if not any(g == "universal" for g, _ in rows):
    die("validate-gate-manifest: FAIL — GATE_MANIFEST has no 'universal' row. The\n"
        "  always-loaded set would be unreadable and every universal check would\n"
        "  report as an orphan.")

ids = set()
for _, cell in rows:
    ids.update(t.strip() for t in cell.split(",") if t.strip())

# --- GM2: a `gate_types:` declaration that no loader can act on ------------------
# Three ways to declare a loading rule that never happens, each reported in its own
# words. Checked BEFORE the merge below, because a declaration that cannot resolve
# must not be allowed to claim an id and silence the resolve on it.
row_types = {g for g, _ in rows}
gm2 = []
for f in gt_wrong_hook:
    gm2.append(f"    {rel(f)}: declares gate_types: but hooks '{target_file(frontmatter(read(f), 'hooks'))}', "
               f"not '{this_file}'. The manifest lives in {this_file}; nothing merges a row for a check "
               f"defined against another file.")
for f in sorted(ext_gt):
    a = anchors_in(read(f))
    if not a:
        gm2.append(f"    {rel(f)}: declares gate_types: {','.join(ext_gt[f])} and carries no "
                   f"'<!-- CHECK_LOADED: <id> -->' anchor. There is no check id to put in a row, so the "
                   f"declaration claims loading for nothing.")
        continue
    unknown = [t for t in ext_gt[f] if t not in row_types]
    if unknown:
        gm2.append(f"    {rel(f)}: declares gate type(s) {', '.join(sorted(unknown))}, which the rendered "
                   f"manifest has no row for (rows: {' '.join(g for g, _ in rows)}). A gate declares one of "
                   f"those types, so a check filed under any other never loads at any gate.")
if gm2:
    die("validate-gate-manifest: FAIL GM2 — a gate_types: declaration cannot load:\n"
        + "\n".join(gm2) + "\n"
        "  The key states which gate types load an extension's checks. Declared against a\n"
        "  type, a file or an anchor set that does not exist, it reads as a registration and\n"
        "  performs none — the unloadable-check state this resolve exists to make impossible.")

# --- the merge: a declared entry's anchors are claimed ---------------------------
# This is what lets a consumer register a check WITHOUT shadowing the whole manifest
# section in an overrides/ entry. That shadow is the only route there was, and it
# carries the whole section's base_sha drift to add one integer to one row.
declared = {}
for f in sorted(ext_gt):
    for i in sorted(anchors_in(read(f))):
        declared[i] = ext_per.get(f, {}).get(i) or ext_gt[f]
ids |= set(declared)

missing = sorted(i for i in ids if i not in anchors)
orphan = sorted(a for a in anchors if a not in ids)

# --- GM1: a check heading that is neither anchored nor claimed -------------------
# THE STATE BOTH DIRECTIONS OF THE RESOLVE MISS. `missing` needs a manifest row and
# `orphan` needs an anchor; a check defined only as a HEADING has neither, so it falls
# between them and this script prints PASS while the check has never run once.
#
# The subject set is derived by subtraction and needs no core-vs-consumer test: a
# heading whose id core anchors is already in `anchors`, so an extension AUGMENTING a
# core check drops out on its own rather than by a rule that could rot.
#
# WHAT IT CAN NOW SEE, AND WHAT THE PREVIOUS NOTE HERE GOT WRONG. This block used to say
# that an alphabetic check id was outside the subject set and that widening was blocked
# because `reconcile/relabel-extension-checks.sh` could not rewrite one. Both halves were
# false. The rewriter's ANCHOR_RE has carried `[A-Z]{1,3}[0-9]*` and the `—` terminator
# since the release that widened it for `### H1.`, so it could already rewrite exactly the
# headings this could not report; and the invariant named there (I34) binds RULE_RE, a
# different namespace, not this grammar at all. The two check grammars had simply forked,
# and the note read as a reason rather than as the defect it was.
#
# Unloadability's remedy was never the relabeller in any case: the relabeller adds an
# `[ext:<id>]` label to resolve a NUMBER COLLISION. What clears an UNLOADABLE is an anchor
# plus a `gate_types:` declaration, or deletion — stated in the FAIL message below, and
# available to a consumer with an alphabetic id exactly as to one with a numeric id.
head_ids = {}
for line in ext_headings_raw.splitlines():
    if "\t" not in line:
        continue
    hf, cid = line.split("\t", 1)
    if hf in ext_hooking:
        head_ids.setdefault(cid.strip(), hf)
unloadable = sorted(i for i in head_ids if i not in anchors and i not in ids)

# Only the NOT-RESOLVED case gets a line of its own. "layered but empty" and
# "no layer dirs at all" are the same answer and must print the same thing — the
# `anchor sources:` counts already say which layers contributed, and a line that
# varies with a directory's mere existence makes two identical resolves compare
# unequal.
if layer_note:
    print("layers: NOT RESOLVED —", layer_note)
print("manifest source:", manifest_src)
print(f"anchor sources: core({len(core_anchors)}) + extensions({len(ext_anchors)})"
      f" + overrides({len(ovr_anchors)}) = {len(anchors)} unique")
print("rows:", " ".join(g for g, _ in rows))
print(f"manifest ids: {len(ids)}   anchors: {len(anchors)}")
print("extension gate_types:",
      " ".join(f"{i}->{'|'.join(declared[i])}" for i in sorted(declared)) or "none")
print("MISSING (manifest id, no anchor):", " ".join(missing) or "none")
print("ORPHAN  (anchor, no manifest claim):", " ".join(orphan) or "none")
print("UNLOADABLE (check heading, no anchor and no row):", " ".join(unloadable) or "none")

if missing or orphan or unloadable:
    if unloadable:
        sys.stderr.write(
            "validate-gate-manifest: FAIL GM1 — check(s) defined as a heading that no gate can load: "
            + " ".join(unloadable) + "\n"
            "  Each is defined in an extensions/ entry that hooks this file, carries no\n"
            "  CHECK_LOADED anchor, and is named by no manifest row — so it is neither MISSING\n"
            "  nor an ORPHAN, and every gate passes without ever running it. Give it an anchor\n"
            "  and declare `gate_types:` on its entry, or delete it if it is retired.\n"
            "  THE TWO WRITES MUST LAND TOGETHER: an anchor with no `gate_types:` is an ORPHAN\n"
            "  (exit 1) and a `gate_types:` with no anchor trips GM2 (exit 2), so doing one half\n"
            "  trades this FAIL for a different one. `.claude/skills/ai-dlc-update/reconcile/\n"
            "  adopt-extension-checks.sh <consumer-root>` writes both atomically per entry: it\n"
            "  derives the anchors from the heading ids and asks you for the `gate_types:`, which\n"
            "  is one question per ENTRY rather than one per check.\n")
    if missing or orphan:
        sys.stderr.write("validate-gate-manifest: FAIL — the manifest and the anchors disagree.\n")
    sys.exit(1)
# --- GM3: the gates/*.arms files bind to the RENDERED set and to the enforcement map ----------
# Rendered = universal row + the declared type's row of the manifest resolved above (overrides
# applied), the same set gate-slice.sh plans. A gate whose id equals its gate_type declares the
# whole set; any other id (implementation-g3) declares a subset of it. Class agreement reads the
# EFFECTIVE class: adjudication_by_gate[<gate_type>] when the map names the type, else adjudication.
gm3 = []
gm4 = []
gm4_note = "no gates/ directory"
gm3_note = "no gates/ directory"
bind = []
bind_note = "not compared (no gates/ directory)"
if skill_dir and os.path.isdir(os.path.join(skill_dir, "gates")):
    arms_files = sorted(f for f in os.listdir(os.path.join(skill_dir, "gates")) if f.endswith(".arms"))
    gm3_note = "%d .arms file(s)" % len(arms_files)
    mp = os.path.join(skill_dir, "enforcement-map.yaml")
    mapped = {}
    roots = {}
    excl = []
    if os.path.isfile(mp):
        cur = None
        in_nc = False
        in_roots = False
        for line in read(mp).split("\n"):
            m = re.match(r"^carry_exclude:\s*\[(.*)\]\s*$", line)
            if m:
                excl = [t.strip().strip("\"'") for t in m.group(1).split(",") if t.strip()]
                continue
            if re.match(r"^read_roots:\s*$", line):
                in_roots = True
                continue
            if in_roots:
                m = re.match(r"^  ([A-Za-z0-9_-]+):\s*\[(.*)\]\s*$", line)
                if m:
                    roots[m.group(1)] = [t.strip().strip("\"'") for t in m.group(2).split(",") if t.strip()]
                    continue
                if line.strip() and not line.startswith("#"):
                    in_roots = False
            if re.match(r"^non_catalog_units:\s*$", line):
                in_nc = True
            m = re.match(r'^  - id:\s*"?([^"\n]+?)"?\s*$', line)
            if m:
                cur = m.group(1)
                mapped[cur] = {"adj": None, "by": {}, "gts": [], "nc": in_nc, "subj": None, "never": False}
                continue
            if cur is None:
                continue
            m = re.match(r"^    adjudication:\s*([A-Za-z0-9_]+)", line)
            if m:
                mapped[cur]["adj"] = m.group(1)
            m = re.match(r"^    adjudication_by_gate:\s*\{(.*)\}\s*$", line)
            if m:
                for kv in m.group(1).split(","):
                    if ":" in kv:
                        k, v = kv.split(":", 1)
                        mapped[cur]["by"][k.strip().strip("\"'")] = v.strip().strip("\"'")
            if re.match(r"^    carry:\s*never\s*$", line):
                mapped[cur]["never"] = True
            m = re.match(r"^    carry_by_gate:\s*\[(.*)\]\s*$", line)
            if m:
                mapped[cur]["subj"] = [t.strip() for t in m.group(1).split(",") if t.strip()]
            m = re.match(r"^    gate_types:\s*\[(.*)\]\s*$", line)
            if m:
                mapped[cur]["gts"] = [t.strip() for t in m.group(1).split(",") if t.strip()]
    if not arms_files:
        gm3.append("    gates/ holds no .arms file: the runner has no gate to run")
    if not mapped:
        gm3.append("    enforcement-map.yaml is absent or lists no check: the .arms ids bind to nothing")
    by_type = {}
    for g, cell in rows:
        by_type[g] = [c.strip() for c in cell.split(",") if c.strip()]
    for fn in arms_files:
        gid = fn[:-5]
        gtype, rws, seen = None, [], set()
        for ln, line in enumerate(read(os.path.join(skill_dir, "gates", fn)).split("\n"), 1):
            m = re.match(r"^#\s*gate_type:\s*(\S+)\s*$", line)
            if m:
                gtype = m.group(1)
                continue
            if not line.strip() or line.startswith("#"):
                continue
            f = line.split("\t")
            if len(f) < 4:
                gm3.append("    %s:%d: %d column(s), want 4 or 5" % (fn, ln, len(f)))
                continue
            if f[0] in seen:
                gm3.append("    %s:%d: duplicate id %s" % (fn, ln, f[0]))
            seen.add(f[0])
            rws.append((f[0], f[1]))
        if gtype is None or gtype not in by_type or gtype == "universal":
            gm3.append("    %s: header gate_type %r is not a declarable gate type (rows: %s)" % (fn, gtype, " ".join(sorted(by_type))))
            continue
        rendered = list(dict.fromkeys(by_type["universal"] + by_type[gtype]))
        have = {i for i, _ in rws}
        if gid == gtype:
            for i in rendered:
                if i not in have:
                    gm3.append("    %s: rendered check %s has no row" % (fn, i))
        if gid == gtype:
            for i in sorted(mapped):
                if mapped[i]["nc"] and gtype in mapped[i]["gts"] and i not in have:
                    gm3.append("    %s: non-catalog map unit %s names gate type %s and has no row" % (fn, i, gtype))
        for i in sorted(have):
            nc = mapped.get(i)
            if i not in rendered and not (nc and nc["nc"] and gtype in nc["gts"]):
                gm3.append("    %s: row %s is not in the rendered %s set" % (fn, i, gtype))
        for i, kind in rws:
            ent = mapped.get(i)
            if ent is None:
                if mapped:
                    gm3.append("    %s: row %s is in no enforcement-map entry" % (fn, i))
                continue
            eff = ent["by"].get(gtype) or ent["adj"]
            want = {"llm": ("judgment",), "script": ("script", "rule", "multi"), "project": ("script", "rule", "multi"),
                    "lead": ("lead",)}.get(eff)
            if want is None or kind not in want:
                gm3.append("    %s: row %s is kind %s but its effective class at %s is %s (wants %s)" % (
                    fn, i, kind, gtype, eff, "|".join(want) if want else "?"))
        # extension-style ids that are not map ids never appear in .arms (they are lead rows at run time)
    # --- GM4: a `carry_by_gate:` declaration and the `read_roots:` it hashes ---------------------------
    # A check's PASS at an earlier pass of a non-implementation gate stands when the gate's read roots hash
    # the same (gate_adjudication.py --carry-plan). `read_roots:` is one list per gate type, planning, story
    # or sprint-review only, each root project-root-relative with no `..` and no token but {sprint}, and
    # non-empty; core ships none and a consumer's extensions/gate-read-roots.json supplies them.
    # `carry_by_gate:` names only where the check's effective class is llm, and never sits on Check 3, whose derivation moves on files no root names.
    ovp = os.path.join(skill_dir, "extensions", "gate-read-roots.json")
    if os.path.isfile(ovp):
        try:
            ov = json.loads(read(ovp))
        except ValueError:
            ov = None
        if not isinstance(ov, dict) or not all(isinstance(v, list) and all(isinstance(t, str) and t for t in v) for v in ov.values()):
            gm4.append("    extensions/gate-read-roots.json is not an object of string lists keyed by gate type")
        else:
            for gt, lst in ov.items():
                roots[gt] = lst
    for gt, lst in sorted(roots.items()):
        if gt not in ("planning", "story", "sprint-review"):
            gm4.append("    read_roots names %s; only planning, story and sprint-review carry" % gt)
        if not lst:
            gm4.append("    read_roots lists no root for %s" % gt)
        for t in lst:
            if t.startswith("/") or ".." in t.split("/") or re.search(r"\{(?!sprint\})", t) or t.replace("{sprint}", "").count("}"):
                gm4.append("    read_roots root %r for %s is not project-root-relative with only {sprint} as a token" % (t, gt))
            elif "**" in (t[:-3] if t.endswith("/**") else t):
                gm4.append("    read_roots root %r for %s uses `**` other than as a trailing `/**`" % (t, gt))
    for i in sorted(mapped):
        sj = mapped[i]["subj"]
        if sj is None:
            continue
        if i in ("3", "3a"):
            gm4.append("    check %s declares carry_by_gate: Check %s is never carried" % (i, i))
        if not sj:
            gm4.append("    check %s: carry_by_gate names no gate type" % i)
        for gt in sj:
            eff = mapped[i]["by"].get(gt) or mapped[i]["adj"]
            if eff != "llm":
                gm4.append("    check %s: carry_by_gate names %s, where its effective class is %s, not llm" % (i, gt, eff))
            if gt not in ("planning", "story", "sprint-review"):
                gm4.append("    check %s: carry_by_gate names %s; only planning, story and sprint-review carry" % (i, gt))
        if mapped[i]["never"]:
            gm4.append("    check %s is marked `carry: never` and declares carry_by_gate" % i)
    # A check whose BODY names the gate's own run-written state (carry_exclude) is never carried: its judgment
    # reads what the subject hash leaves out. The body is the span gate-slice.sh plans for that one check
    # (--done every other id), less the preamble span, so the span grammar stays gate-slice.sh's.
    # A member's token is its literal stem: the longest run of its file stem (or directory name) that holds no
    # glob character, since a body spells the name and never the glob. A member with no such run would match
    # every body, so it is refused.
    tokens = []
    for e in excl:
        tree = e.endswith("/**")
        stem = e[:-3].rstrip("/").split("/")[-1] if tree else os.path.splitext(os.path.basename(e))[0]
        lit = max(re.split(r"\[[^\]]*\]?|[*?]+", stem), key=len)
        if not lit:
            gm4.append("    carry_exclude member %r has no literal name to search a check body for" % e)
            continue
        tokens.append((lit + "/" if tree else lit, e))
    gs = os.path.join(os.environ.get("AI_DLC_GM_SELF", ""), "gate-slice.sh")
    decl = [i for i in sorted(mapped) if mapped[i]["subj"]]
    if decl and excl and os.path.isfile(gs):
        slines = src.split("\n")

        def plan(gt, done):
            cmd = ["bash", gs, "--type", gt, "--file", path, "--root", os.environ.get("AI_DLC_GM_ROOT", "."), "--format", "json"]
            if done:
                cmd += ["--done", ",".join(done)]
            r = subprocess.run(cmd, capture_output=True, text=True, stdin=subprocess.DEVNULL)
            return json.loads(r.stdout) if r.returncode == 0 else None

        def lines_of(win):
            return set(range(win["offset"], win["offset"] + win["limit"]))

        # One gate-slice.sh run per gate type: --done every mapped id that does not declare, so each window
        # holds the declaring checks alone. A window naming exactly one check is that check's body; one that
        # starts at line 1 has the preamble merged in, which one more run (--done every id) subtracts.
        # Adjacent declarers share a window and fall back to a run per check.
        by_gt = {}
        for i in decl:
            by_gt.setdefault(mapped[i]["subj"][0], []).append(i)
        for gt, group in sorted(by_gt.items()):
            batch = plan(gt, [c for c in sorted(mapped) if c not in group]) or {}
            req = batch.get("required") or []
            pre = None
            for i in group:
                if i not in req or not batch:
                    gm4.append("    check %s: its body in gate-validation.md cannot be located through gate-slice.sh at %s" % (i, gt))
                    continue
                wins = [w for w in batch.get("reads", []) if i in w.get("checks", [])]
                if len(wins) == 1 and wins[0]["checks"] == [i]:
                    body = lines_of(wins[0])
                    preamble = set()
                    if wins[0]["offset"] == 1:
                        if pre is None:
                            pre = plan(gt, sorted(mapped)) or {}
                        for w in pre.get("reads", []):
                            preamble |= lines_of(w)
                else:
                    one = plan(gt, [c for c in req if c != i]) or {}
                    if not one:
                        gm4.append("    check %s: its body in gate-validation.md cannot be located through gate-slice.sh at %s" % (i, gt))
                        continue
                    if pre is None:
                        pre = plan(gt, sorted(mapped)) or {}
                    preamble = set()
                    for w in pre.get("reads", []):
                        preamble |= lines_of(w)
                    body = set()
                    for w in one.get("reads", []):
                        if i in w.get("checks", []):
                            body |= lines_of(w)
                text = "\n".join(slines[n - 1] for n in sorted(body - preamble) if 0 < n <= len(slines))
                for tk, e in tokens:
                    if tk in text:
                        gm4.append("    check %s declares carry_by_gate but its body names %s (carry_exclude %s)" % (i, tk, e))
                        break
    gm4_note = "%d declaring check(s), read_roots for %d gate type(s)" % (sum(1 for i in mapped if mapped[i]["subj"] is not None), len(roots))
    # --- CARRY-BIND: carry_exclude and the transient paths of pipeline-state-paths.json -----------------
    # Every transient entry's `ignore` pattern (a trailing `/` read as `/**`) is a carry_exclude member, and every
    # member is such a pattern. The exceptions are listed here, each with its reason; one that names no real
    # difference fails, so neither list outlives its cause.
    schema_only = {
        "_bmad-output/retro-artifacts/**": "the retro step authors these files, so a change to one is a change to what a check judges",
    }
    map_only = {
        "_bmad-output/gate-adjudication/**": "durable: the verdicts the gate itself writes",
        "_bmad-output/implementation-artifacts/gate-log.md": "durable: the gate appends its own result",
        "_bmad-output/implementation-artifacts/gate-metrics.jsonl": "durable: the gate appends its own metrics",
        "_bmad-output/implementation-artifacts/sprint-status.yaml": "durable: the pipeline's own status record moves between passes",
        "_bmad-output/pipeline-snapshot.md": "durable: the session's own position record moves at every step",
        "_bmad-output/planning-artifacts/.artifact-writes.jsonl": "durable: a hook appends a row per artifact write",
        "_bmad-output/planning-artifacts/sprint-status.yaml": "durable: the pipeline's own status record moves between passes",
        "_bmad-output/spawn-ledger.jsonl": "durable: a hook appends a row per dispatch",
        "_bmad-output/subagent-context.jsonl": "durable: a hook appends a row per teammate stop",
    }
    groot = os.environ.get("AI_DLC_GM_ROOT", ".")
    sp = next((p for p in (os.path.join(groot, d, "schemas", "pipeline-state-paths.json") for d in ("core", ".claude"))
               if os.path.isfile(p)), None)
    if sp is None:
        bind_note = "not compared (no pipeline-state-paths.json in core/schemas or .claude/schemas under %s)" % groot
    else:
        try:
            trans = [p for p in json.loads(read(sp))["paths"] if p.get("transient") is True]
        except (ValueError, KeyError, TypeError, AttributeError):
            trans = None
        if not trans:
            bind.append("    %s does not parse as a path schema with a transient entry" % sp)
        else:
            pats = set()
            for p in trans:
                ig = p.get("ignore")
                if not isinstance(ig, str) or not ig:
                    bind.append("    transient path %s declares no ignore pattern" % p.get("name"))
                    continue
                pats.add(ig + "**" if ig.endswith("/") else ig)
            mem = set(excl)
            for t in sorted(pats - mem - set(schema_only)):
                bind.append("    transient path %s is not a carry_exclude member" % t)
            for t in sorted(mem - pats - set(map_only)):
                bind.append("    carry_exclude member %s is no transient path" % t)
            for t in sorted(set(schema_only) - (pats - mem)):
                bind.append("    exception %s (transient, not a member) names no difference" % t)
            for t in sorted(set(map_only) - (mem - pats)):
                bind.append("    exception %s (a member, not transient) names no difference" % t)
            bind_note = "ok (%d carry_exclude member(s), %d transient path(s), %d exception(s))" % (
                len(mem), len(trans), len(schema_only) + len(map_only))
if gm3:
    sys.stderr.write("validate-gate-manifest: FAIL GM3 — a gates/*.arms file disagrees with the rendered set or the map:\n"
                     + "\n".join(gm3) + "\n")
    sys.exit(1)
if gm4:
    sys.stderr.write("validate-gate-manifest: FAIL GM4 — a carry_by_gate or read_roots declaration cannot carry:\n" + "\n".join(gm4) + "\n")
    sys.exit(1)
if bind:
    sys.stderr.write("validate-gate-manifest: FAIL CARRY-BIND — carry_exclude in %s and the transient paths of %s disagree:\n" % (mp, sp)
                     + "\n".join(bind) + "\n")
    sys.exit(1)
print("gates: GM3 ok (%s)" % gm3_note)
print("gates: GM4 ok (%s)" % gm4_note)
print("gates: CARRY-BIND %s" % bind_note)
print("validate-gate-manifest: PASS — both directions resolve.")
PY
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vgm_main "$@"
