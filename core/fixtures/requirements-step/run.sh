#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# requirements-step — assert the `requirements` step replaced discovery +
# research-requirements in the `carry-over` and `feature` pipeline rows, and that
# every join release 3 (0.531.0) touches actually moved.
#
# Ships to consumers: the subject (installed step files under
# `.claude/skills/ai-dlc/steps/`) is present there. TWO LAYOUTS, BOTH ROOTED AT
# THIS FILE, AND NO VERSION-MARKER WALK: this fixture SHIPS, and an installed
# consumer has no VERSION file at its root (its stamp is
# `.claude/.ai-dlc-version`), so a walk up for one resolves to nothing there and
# the fixture would exit 2 on every consumer push. Three levels up from this file
# is the project root in BOTH layouts (I106). If `requirements.md` is absent in
# the resolved steps dir this prints `SKIP requirements-step: subject not
# installed` and exits 0 (FIXTURE BROKEN, exit 2, in the distribution) — but only after every arm's self-probe has run against
# a mktemp tree, so the SKIP is never printed by a fixture that could not fire.
#
# Arms, each proven against a seeded mktemp offender (fires) and a seeded
# near-miss (stays quiet) BEFORE the corpus is read:
#   (a) route.md: carry-over/feature name `requirements`, not the old sequence;
#       the other four variants still name the old sequence (the partition).
#   (b) requirements.md: loaded token, nextStepFile, both adversarial-dispatch
#       substrings.
#   (c) carry-over-evaluation.md: nextStepFile + READ AND FOLLOW name
#       requirements.md.
#   (d) gate-validation.md: Check 24's "Those steps are:" names `requirements`;
#       Check 1c names the requirements gate and carries the skip-record regex.
#   (e) requirements.md names architecture-impact.md and architecture_impact:.
#   (f) SKILL.md Rule 8 lightweight row names `requirements`.
#   (g) validate-draft-stamps.sh DRAFTS= contains requirements-context.
#   (h) every step file carrying the prior-decision disposition vocabulary (derived,
#       at least two) agrees on the four members and states the deferred-unfiled
#       filing mandate.
#   (i) requirements.md section 5 names partition-subject.sh and no longer says Rule 28
#       has no axis for a multi-artifact subject; 4(c) carries the `###` subheading
#       mandate.
#   (j) gate-validation.md names `s<N>/requirements-adversarial-p` at BOTH Check 24 sites
#       (the invocation paragraph and the post-planning sweep), each read as its own
#       region; requirements.md's series-naming bullet carries the B4 refusal sentence
#       for a --document merge of a subject file.
#   (k) gate-validation.md teaches arm H's three repair-record labels (`disposition:`, `edit:`,
#       `derivation:`), against a same-file arm-H control (moved from check-24 H-BIND).
#   (l) every J3_SUCCESSORS row of validate-adversarial-convergence.sh agrees with the step
#       files' nextStepFile: and the successor's s<N>/<ctx> digest; self-probed (J3-MAP, BL-814,
#       moved from check-24 unit j3).
#   (m) BL-723: Check 24's test-strategy prefix runs stories-test-strategy.md §5's series through
#       the shipping validator; §5 names no bmad-review (control: bug-investigation.md does) and
#       names its dispatches and step 3's precondition (moved from check-24 unit tstrat).
#   (n) BL-936: requirements.md §3's lead-interpretation bullet form, driven through the three shipped LR
#       parsers (request-coverage, spec-join's declared population, Check 3b); each parser scored on a
#       near-miss (label after the id) and an offender (label before it, or stripped).
#   (o) BL-936: requirements.md §3's derivation program (UNANSWERED / CONFIRMED / DESCOPE / UNDECIDED), read from its
#       fence and run over a history the shipped capture hook wrote.
#   (p) requirements-bookkeeping.sh --precheck class QUOTE over that same hook-written history: an attached quote
#       whose cite lands on the next entry is reported; the cite on its own entry (split, quote-before-cite) is clean.
#       In the same two runs, class ANSWERED: an open D-n heading an LR bullet names fires; the heading marked
#       ANSWERED, a name failing a word bound (D-20, CD-2), and a D-n no heading carries are quiet.
#
# Usage: run.sh
# Exit:  0 = every assertion holds (or subject not installed), 1 = a regression,
#        2 = fixture broken (a probe could not be proven in either direction).
set -uo pipefail
# Arm (o) drives the capture hook, so no inherited AI_DLC_* tunable may reach it (H8).
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done


HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# --- resolve the project root: three levels up from this file in BOTH layouts,
# never a VERSION-marker walk (I106) ---
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
[ -n "$ROOT" ] || { echo "FIXTURE ERROR: could not resolve project root three levels above $HERE" >&2; exit 2; }

# --- resolve the steps dir in both layouts, relative to ROOT ---
STEPS=""
for cand in "$ROOT/core/skills/ai-dlc/steps" "$ROOT/.claude/skills/ai-dlc/steps"; do
  [ -d "$cand" ] && { STEPS="$cand"; break; }
done
[ -n "$STEPS" ] || {
  echo "FIXTURE ERROR: ai-dlc steps dir not found in either layout under $ROOT" >&2
  exit 2
}
SKILLDIR="$(dirname "$STEPS")"

fails=0
probes=0
report() { printf '  %-4s %s\n' "$1" "$2"; [ "$1" = FAIL ] && fails=$((fails + 1)); }

# =====================================================================
# SELF-PROBES. Each arm's grammar is proven against a mktemp tree BEFORE
# it is ever pointed at the real corpus: a seeded offender must fire, a
# seeded near-miss must stay quiet. Both directions, printed.
# =====================================================================
PROBE="$(mktemp -d)"
trap 'rm -rf "$PROBE"' EXIT

probe_ok()  { probes=$((probes + 1)); report ok "PROBE: $1"; }
probe_bad() { probes=$((probes + 1)); report FAIL "PROBE: $1 -- $2"; }

# --- arm (a) probe: route.md partition grammar ---
# offender: a carry-over row that still names the old sequence and no `requirements`
# near-miss: a carry-over row that names `requirements` and not the old sequence
route_row_is_old_seq() { # <file> <variant-label>
  grep -E "^\| ${2} \|.*discovery.*research-requirements" "$1" >/dev/null 2>&1
}
# "requirements" alone, never as a substring of "research-requirements". Strip the
# compound token first, then look for the bare word in what remains.
route_row_names_requirements() { # <file> <variant-label>
  local row stripped
  row="$(grep -E "^\| ${2} \|" "$1")" || return 1
  stripped="$(sed -E 's/research-requirements//g' <<<"$row")"
  grep -qE '(^|[^A-Za-z-])requirements([^A-Za-z-]|$)' <<<"$stripped"
}
cat > "$PROBE/route-offender.md" <<'EOF'
| feature | discovery → research-requirements → architecture | `discovery.md` |
EOF
cat > "$PROBE/route-nearmiss.md" <<'EOF'
| feature | requirements → architecture | `requirements.md` |
EOF
if route_row_is_old_seq "$PROBE/route-offender.md" feature && ! route_row_names_requirements "$PROBE/route-offender.md" feature; then
  probe_ok "(a) route.md offender detected as old-sequence, not requirements"
else
  probe_bad "(a)" "offender probe did not classify as expected"
fi
if ! route_row_is_old_seq "$PROBE/route-nearmiss.md" feature && route_row_names_requirements "$PROBE/route-nearmiss.md" feature; then
  probe_ok "(a) route.md near-miss (already-fixed row) stays quiet on old-sequence check"
else
  probe_bad "(a)" "near-miss probe did not classify as expected"
fi
# Also prove the OTHER direction of the partition: a variant that MUST still carry
# the old sequence (e.g. greenfield) must not be flagged as missing it.
cat > "$PROBE/route-greenfield-ok.md" <<'EOF'
| greenfield | discovery → research-requirements → architecture | `discovery.md` |
EOF
cat > "$PROBE/route-greenfield-bad.md" <<'EOF'
| greenfield | requirements → architecture | `requirements.md` |
EOF
if route_row_is_old_seq "$PROBE/route-greenfield-ok.md" greenfield; then
  probe_ok "(a) greenfield near-miss: retains old sequence, correctly not flagged"
else
  probe_bad "(a)" "greenfield-ok probe did not detect old sequence"
fi
if ! route_row_is_old_seq "$PROBE/route-greenfield-bad.md" greenfield; then
  probe_ok "(a) greenfield offender: a greenfield row that lost the old sequence is caught"
else
  probe_bad "(a)" "greenfield-bad probe failed to detect the missing old sequence"
fi

# --- arm (b) probe: requirements.md token grammar ---
cat > "$PROBE/req-offender.md" <<'EOF'
---
name: requirements
---
Some text with no loaded token and no nextStepFile.
EOF
cat > "$PROBE/req-nearmiss.md" <<'EOF'
---
name: requirements
nextStepFile: ./architecture.md
---
<!-- STEP_LOADED_TOKEN: requirements -->
**Adversarial review dispatch** and **Adversarial repair dispatch** subroutines.
EOF
if ! grep -qF '<!-- STEP_LOADED_TOKEN: requirements -->' "$PROBE/req-offender.md"; then
  probe_ok "(b) offender missing loaded token, correctly flagged"
else
  probe_bad "(b)" "offender probe unexpectedly matched the loaded token"
fi
if grep -qF '<!-- STEP_LOADED_TOKEN: requirements -->' "$PROBE/req-nearmiss.md" \
  && grep -qF 'nextStepFile: ./architecture.md' "$PROBE/req-nearmiss.md" \
  && grep -qF 'Adversarial review dispatch' "$PROBE/req-nearmiss.md" \
  && grep -qF 'Adversarial repair dispatch' "$PROBE/req-nearmiss.md"; then
  probe_ok "(b) near-miss (well-formed file) passes all four checks"
else
  probe_bad "(b)" "near-miss probe failed to pass a well-formed file"
fi

# --- arm (c) probe: carry-over-evaluation.md grammar ---
cat > "$PROBE/coe-offender.md" <<'EOF'
---
nextStepFile: ./discovery.md
---
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/discovery.md`
EOF
cat > "$PROBE/coe-nearmiss.md" <<'EOF'
---
nextStepFile: ./requirements.md
---
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/requirements.md`
EOF
if ! grep -qF 'nextStepFile: ./requirements.md' "$PROBE/coe-offender.md" \
  && ! grep -qF 'steps/requirements.md' "$PROBE/coe-offender.md"; then
  probe_ok "(c) offender (still points at discovery.md) correctly flagged"
else
  probe_bad "(c)" "offender probe unexpectedly matched requirements.md"
fi
if grep -qF 'nextStepFile: ./requirements.md' "$PROBE/coe-nearmiss.md" \
  && grep -qF 'steps/requirements.md' "$PROBE/coe-nearmiss.md"; then
  probe_ok "(c) near-miss (already-fixed file) passes"
else
  probe_bad "(c)" "near-miss probe failed to pass a well-formed file"
fi

# --- arm (d) probe: gate-validation.md grammar ---
cat > "$PROBE/gv-offender.md" <<'EOF'
### 24. The adversarial cycle CONVERGED (Rule 8).
Those steps are:
`carry-over-evaluation`, `discovery`, `architecture`, `research-requirements`,
`stories-test-strategy`.

### 1c. Research-invocation enforcement (research-requirements gate only).
Scope: fires only at the research-requirements gate.
EOF
cat > "$PROBE/gv-nearmiss.md" <<'EOF'
### 24. The adversarial cycle CONVERGED (Rule 8).
Those steps are:
`carry-over-evaluation`, `discovery`, `architecture`, `research-requirements`,
`requirements`, `stories-test-strategy`.

### 1c. Research-invocation enforcement (research-requirements gate, and the requirements gate on the variants that replace it).
Scope: fires at the research-requirements gate and at the requirements gate.
Arm (b) additionally accepted by a skip record matching regex
`^(- )?\*{0,2}Research skipped\*{0,2}:[[:space:]]+\S`.
EOF
# The list can wrap across several lines (it does in the real corpus, where
# `requirements` sits alone on its own line before a parenthetical). Join every
# line from the header up to the terminating sentence (one ending in a period).
those_steps_line() {
  awk '
    /^Those steps are:/ { grab = 1; next }
    grab { buf = buf " " $0; if ($0 ~ /\.$/) { print buf; exit } }
  ' "$1"
}
# The `requirements` backtick token, never the tail of `research-requirements`.
those_steps_names_requirements() { grep -qF '`requirements`' <<<"$(those_steps_line "$1")"; }
# "the requirements gate", never the tail of "the research-requirements gate".
names_requirements_gate() { grep -qF 'the requirements gate' "$1"; }
if ! those_steps_names_requirements "$PROBE/gv-offender.md" \
  && ! names_requirements_gate "$PROBE/gv-offender.md"; then
  probe_ok "(d) offender missing 'requirements' in Check 24 list and Check 1c scope, flagged"
else
  probe_bad "(d)" "offender probe unexpectedly matched"
fi
if those_steps_names_requirements "$PROBE/gv-nearmiss.md" \
  && names_requirements_gate "$PROBE/gv-nearmiss.md" \
  && grep -qE 'Research skipped\\\*\{0,2\}:\[\[:space:\]\]\+\\S' "$PROBE/gv-nearmiss.md"; then
  probe_ok "(d) near-miss (well-formed file) passes"
else
  probe_bad "(d)" "near-miss probe failed to pass a well-formed file"
fi

# --- arm (e) probe ---
cat > "$PROBE/req-e-offender.md" <<'EOF'
No mention of the architecture impact record here.
EOF
cat > "$PROBE/req-e-nearmiss.md" <<'EOF'
Write `architecture-impact.md`. Each line: `architecture_impact: none` or a
one-line naming.
EOF
if ! grep -qF 'architecture-impact.md' "$PROBE/req-e-offender.md" \
  && ! grep -qF 'architecture_impact:' "$PROBE/req-e-offender.md"; then
  probe_ok "(e) offender missing both tokens, flagged"
else
  probe_bad "(e)" "offender probe unexpectedly matched"
fi
if grep -qF 'architecture-impact.md' "$PROBE/req-e-nearmiss.md" \
  && grep -qF 'architecture_impact:' "$PROBE/req-e-nearmiss.md"; then
  probe_ok "(e) near-miss passes"
else
  probe_bad "(e)" "near-miss probe failed to pass a well-formed file"
fi

# --- arm (f) probe ---
cat > "$PROBE/skill-offender.md" <<'EOF'
| `lightweight` | All stories touch only pipeline-infra paths | Adversarial Review at discovery + stories-test-strategy only |
EOF
cat > "$PROBE/skill-nearmiss.md" <<'EOF'
| `lightweight` | All stories touch only pipeline-infra paths | Adversarial Review at discovery + requirements + stories-test-strategy only |
EOF
_row="$(grep -E '^\| `lightweight`' "$PROBE/skill-offender.md")"
if grep -qF 'requirements' <<<"$_row"; then
  probe_bad "(f)" "offender probe unexpectedly matched 'requirements' in lightweight row"
else
  probe_ok "(f) offender lightweight row missing 'requirements', flagged"
fi
_row="$(grep -E '^\| `lightweight`' "$PROBE/skill-nearmiss.md")"
if grep -qF 'requirements' <<<"$_row"; then
  probe_ok "(f) near-miss (well-formed row) passes"
else
  probe_bad "(f)" "near-miss probe failed to pass a well-formed row"
fi

# --- arm (g) probe ---
cat > "$PROBE/draft-offender.sh" <<'EOF'
DRAFTS="carry-over-evaluation discovery-context research-notes architecture-context test-strategy"
EOF
cat > "$PROBE/draft-nearmiss.sh" <<'EOF'
DRAFTS="carry-over-evaluation discovery-context research-notes architecture-context test-strategy requirements-context"
EOF
_line="$(grep -E '^DRAFTS=' "$PROBE/draft-offender.sh")"
if ! grep -qF 'requirements-context' <<<"$_line"; then
  probe_ok "(g) offender DRAFTS= missing requirements-context, flagged"
else
  probe_bad "(g)" "offender probe unexpectedly matched"
fi
_line="$(grep -E '^DRAFTS=' "$PROBE/draft-nearmiss.sh")"
if grep -qF 'requirements-context' <<<"$_line"; then
  probe_ok "(g) near-miss (well-formed line) passes"
else
  probe_bad "(g)" "near-miss probe failed to pass a well-formed line"
fi

# --- arm (h): the prior-decision disposition vocabulary ---
# The CARRIER set is derived, never hand-listed: every step file whose text, with
# its lines joined, carries the anchor `one-line disposition per hit (`. Members are
# the backtick tokens inside THAT parenthetical only -- discovery.md names two of
# them again in its cost paragraph, and a whole-file grammar would count those.
# Joining lines first is what makes a reflow a non-event: the two carriers wrap at
# different widths. Three conjuncts, because agreement alone cannot fail on a tree
# where EVERY carrier dropped the member: >=2 carriers, identical sets, and the set
# is exactly the four members with `deferred-unfiled` among them. A fourth conjunct
# keys the member's mandate (file it before the gate passes) in every carrier.
DISPO_ANCHOR='one-line disposition per hit ('
DISPO_WANT='deferred-unfiled
not relevant
still binding
superseded'
DISPO_MANDATE='MUST be filed as a carry-over backlog item in `carry-over-backlog.md` before the gate passes'
flat_text() { tr '\n' ' ' < "$1" | tr -s ' '; }
disposition_set() { # <file> -> sorted members, one per line; nothing if no anchor
  local flat after
  flat="$(flat_text "$1")"
  case "$flat" in *"$DISPO_ANCHOR"*) ;; *) return 0 ;; esac
  after="${flat#*"$DISPO_ANCHOR"}"
  { grep -oE '`[^`]+`' <<<"${after%%)*}" || true; } | tr -d '`' | LC_ALL=C sort
}
DISPO_WHY=""
dispositions_agree() { # <steps-dir> -> 0 when every conjunct holds; DISPO_WHY says which failed
  local f s first="" n=0 have
  DISPO_WHY=""
  for f in "$1"/*.md; do
    [ -f "$f" ] || continue
    s="$(disposition_set "$f")"
    [ -n "$s" ] || continue
    n=$((n + 1))
    if [ "$n" -eq 1 ]; then first="$s"; have="$(basename "$f")"
    elif [ "$s" != "$first" ]; then
      DISPO_WHY="carriers disagree: $have has [$(tr '\n' ',' <<<"$first")] but $(basename "$f") has [$(tr '\n' ',' <<<"$s")]"
      return 1
    fi
    case "$(flat_text "$f")" in *"$DISPO_MANDATE"*) ;; *)
      DISPO_WHY="$(basename "$f") carries the vocabulary but not the deferred-unfiled filing mandate"
      return 1 ;;
    esac
  done
  [ "$n" -ge 2 ] || { DISPO_WHY="only $n carrier(s) of the anchor found; agreement over fewer than two is vacuous"; return 1; }
  [ "$first" = "$DISPO_WANT" ] || { DISPO_WHY="carriers agree on [$(tr '\n' ',' <<<"$first")], not the four-member set"; return 1; }
  return 0
}
mk_carrier() { # <file> <parenthetical-members> <wrap: one|two> [extra prose]
  if [ "$3" = one ]; then
    printf 'Cite the hit count, and a one-line disposition per hit (%s). %s\nA hit dispositioned `deferred-unfiled` %s, and the item is cited.\n' "$2" "${4:-}" "$DISPO_MANDATE" > "$1"
  else
    printf 'Cite the hit count, and a one-line disposition per\nhit (%s).\n%s A hit dispositioned\n`deferred-unfiled` %s, and\nthe item is cited.\n' "$2" "${4:-}" "$DISPO_MANDATE" > "$1"
  fi
}
M4='`superseded` / `still binding` / `not relevant` / `deferred-unfiled`'
M3='`superseded` / `still binding` / `not relevant`'
dprobe() { # <label> <expect: fire|quiet> <dir>
  if dispositions_agree "$3"; then got=quiet; else got=fire; fi
  if [ "$got" = "$2" ]; then probe_ok "(h) $1 -> $got${DISPO_WHY:+ ($DISPO_WHY)}"
  else probe_bad "(h) $1" "expected $2, got $got${DISPO_WHY:+ ($DISPO_WHY)}"; fi
}
for w in nm-reflow off-one off-all off-prose off-single off-mandate; do mkdir -p "$PROBE/h-$w"; done
mk_carrier "$PROBE/h-nm-reflow/a.md" "$M4" one
mk_carrier "$PROBE/h-nm-reflow/b.md" "$M4" two 'Other prose names `superseded` again.'
printf 'No anchor here, only `superseded`.\n' > "$PROBE/h-nm-reflow/c.md"
mk_carrier "$PROBE/h-off-one/a.md" "$M4" one
mk_carrier "$PROBE/h-off-one/b.md" "$M3" two
mk_carrier "$PROBE/h-off-all/a.md" "$M3" one
mk_carrier "$PROBE/h-off-all/b.md" "$M3" two
mk_carrier "$PROBE/h-off-prose/a.md" "$M4" one
mk_carrier "$PROBE/h-off-prose/b.md" "$M3" two 'Elsewhere `deferred-unfiled` is named in prose.'
mk_carrier "$PROBE/h-off-single/a.md" "$M4" one
mk_carrier "$PROBE/h-off-mandate/a.md" "$M4" one
printf 'Cite the hit count, and a one-line disposition per hit (%s).\n' "$M4" > "$PROBE/h-off-mandate/b.md"
dprobe "near-miss: same four members, different wrap, extra prose tokens, a non-carrier" quiet "$PROBE/h-nm-reflow"
dprobe "offender: one carrier dropped deferred-unfiled" fire "$PROBE/h-off-one"
dprobe "offender: every carrier dropped deferred-unfiled (agreement alone would pass)" fire "$PROBE/h-off-all"
dprobe "offender: deferred-unfiled in prose but not in the parenthetical" fire "$PROBE/h-off-prose"
dprobe "offender: a single carrier" fire "$PROBE/h-off-single"
dprobe "offender: a carrier without the filing mandate" fire "$PROBE/h-off-mandate"

# --- arm (i): the subject axis in section 5, and the `###` mandate in 4(c) ---
# Each predicate reads ONE region of requirements.md, never the whole file: section 5 is
# from its `### 5.` heading to the next `### `, 4(c) from its `**(c) Update the PRD.**`
# opener to `**Write `architecture-impact.md`**`. The mandate key is its sentence, not the bare `###`
# token, which every step file carries as headings.
SUBJ_TOOL='partition-subject.sh'
OLD_SENT='has no axis for a multi-artifact subject'
MANDATE='The sprint'"'"'s PRD content MUST carry `###` subheadings'
region() { # <file> <start-literal> <stop-literal> -> the joined text between them
  awk -v a="$2" -v b="$3" '
    !on && index($0, a) { on = 1; print; next }
    on && index($0, b) { exit }
    on { print }' "$1" | tr '\n' ' ' | tr -s ' '
}
sec5() { region "$1" '### 5. ' '### 6. '; }
sec4c() { region "$1" '**(c) Update the PRD.**' '**Write `architecture-impact.md`**'; }
I_WHY=""
subject_axis_ok() { # <requirements.md> -> 0 when section 5 names the tool and lacks the old sentence
  local s; s="$(sec5 "$1")"; I_WHY=""
  [ -n "$s" ] || { I_WHY="section 5 not found"; return 1; }
  case "$s" in *"$SUBJ_TOOL"*) ;; *) I_WHY="section 5 does not name $SUBJ_TOOL"; return 1 ;; esac
  case "$s" in *"$OLD_SENT"*) I_WHY="section 5 still says it '$OLD_SENT'"; return 1 ;; esac
  return 0
}
mandate_ok() { # <requirements.md> -> 0 when 4(c) carries the mandate sentence
  local s; s="$(sec4c "$1")"; I_WHY=""
  [ -n "$s" ] || { I_WHY="4(c) not found"; return 1; }
  case "$s" in *"$MANDATE"*) return 0 ;; esac
  I_WHY="4(c) does not carry the \`###\` subheading mandate"; return 1
}
iprobe() { # <label> <expect: ok|fire> <predicate> <file>
  if "$3" "$4"; then got=ok; else got=fire; fi
  if [ "$got" = "$2" ]; then probe_ok "(i) $1 -> $got${I_WHY:+ ($I_WHY)}"
  else probe_bad "(i) $1" "expected $2, got $got${I_WHY:+ ($I_WHY)}"; fi
}
mk_req() { # <file> <section-5 body> <4(c) body>
  printf '### 4. Authoring\n**(c) Update the PRD.** Integrate.\n%s\n**Write `architecture-impact.md`** Run it.\n### 5. Validation Cycle\n%s\n### 6. Gate\nThe tail names %s and says it %s, outside section 5.\n' \
    "$3" "$2" "$SUBJ_TOOL" "$OLD_SENT" > "$1"
}
GOOD5="Map with \`scripts/ai-dlc/$SUBJ_TOOL --map <N>\`."
mk_req "$PROBE/i-nm.md"      "$GOOD5" "$MANDATE — every section."
mk_req "$PROBE/i-old.md"     "$GOOD5 Rule 28 $OLD_SENT, so one agent." "$MANDATE — every section."
mk_req "$PROBE/i-notool.md"  "Run the cycle over one subject." "$MANDATE — every section."
mk_req "$PROBE/i-nomand.md"  "$GOOD5" "Quote the source; headings like ### Scope appear here."
# Mandate sentence present in the file but OUTSIDE 4(c): a whole-file grep would pass it.
mk_req "$PROBE/i-mandout.md" "$GOOD5 $MANDATE." "Quote the source."
iprobe "near-miss: tool in section 5, old sentence only outside it" ok subject_axis_ok "$PROBE/i-nm.md"
iprobe "offender: old sentence restored inside section 5" fire subject_axis_ok "$PROBE/i-old.md"
iprobe "offender: section 5 does not name the tool (named only outside it)" fire subject_axis_ok "$PROBE/i-notool.md"
iprobe "near-miss: mandate in 4(c)" ok mandate_ok "$PROBE/i-nm.md"
iprobe "offender: 4(c) carries bare ### tokens but no mandate" fire mandate_ok "$PROBE/i-nomand.md"
iprobe "offender: mandate sentence present only outside 4(c)" fire mandate_ok "$PROBE/i-mandout.md"

# --- arm (j) probe: the requirements series is NAMED at both Check 24 sites, and requirements.md
# says B4 refuses a --document merge of a subject file (BL-461). Each predicate reads ONE region, so a
# whole-file count cannot be satisfied by two mentions in one paragraph.
J_TOK='s<N>/requirements-adversarial-p'
J_CHECK_A='**Check.** Invoke `scripts/ai-dlc/validate-adversarial-convergence.sh'
J_SWEEP_A='**At every gate after the first planning gate'
J_SWEEP_Z='Each arm emits its own named failure'
J_REQ_A='**The adversarial series is named'
J_REQ_Z='**party-mode seats'
J_REFUSE_1='No `--document` merge of a subject file'
J_REFUSE_2='refuses one (its B4)'
J_WHY=""
j_check_ok() { local s; s="$(region "$1" "$J_CHECK_A" "$J_SWEEP_A")"; J_WHY=""
  [ -n "$s" ] || { J_WHY="the Check 24 invocation paragraph not found"; return 1; }
  case "$s" in *"$J_TOK"*) return 0 ;; esac; J_WHY="the Check 24 invocation paragraph does not name $J_TOK"; return 1; }
j_sweep_ok() { local s; s="$(region "$1" "$J_SWEEP_A" "$J_SWEEP_Z")"; J_WHY=""
  [ -n "$s" ] || { J_WHY="the post-planning sweep paragraph not found"; return 1; }
  case "$s" in *"$J_TOK"*) return 0 ;; esac; J_WHY="the post-planning sweep paragraph does not name $J_TOK"; return 1; }
j_refuse_ok() { local s; s="$(region "$1" "$J_REQ_A" "$J_REQ_Z")"; J_WHY=""
  [ -n "$s" ] || { J_WHY="the series-naming bullet not found"; return 1; }
  case "$s" in *"$J_REFUSE_1"*"$J_REFUSE_2"*) return 0 ;; esac
  J_WHY="the series-naming bullet does not say a --document merge of a subject file is refused by B4"; return 1; }
jprobe() { # <label> <expect: ok|fire> <predicate> <file>
  if "$3" "$4"; then got=ok; else got=fire; fi
  if [ "$got" = "$2" ]; then probe_ok "(j) $1 -> $got${J_WHY:+ ($J_WHY)}"
  else probe_bad "(j) $1" "expected $2, got $got${J_WHY:+ ($J_WHY)}"; fi
}
mk_gv() { # <file> <check-paragraph extra> <sweep-paragraph extra>
  printf '%s --series\n<prefix>`; exit 0 required. %s\n\n%s sprint.** Run it. %s\n%s here.\n' \
    "$J_CHECK_A" "$2" "$J_SWEEP_A" "$3" "$J_SWEEP_Z" > "$1"
}
mk_gv "$PROBE/j-gv-nm.md" "Prefix \`_bmad-output/planning-artifacts/$J_TOK\`." "The series \`_bmad-output/planning-artifacts/$J_TOK\` is one."
# Both offenders carry the token TWICE in the file, in the other paragraph: a whole-file count of 2 passes them.
mk_gv "$PROBE/j-gv-nocheck.md" "Prefix of the step." "The series \`$J_TOK\` is one, and so is \`$J_TOK\`."
mk_gv "$PROBE/j-gv-nosweep.md" "Prefix \`$J_TOK\`, or \`$J_TOK\`." "Each series."
printf '%s `s<N>/requirements-adversarial-p<M>`.** %s\n  while the manifest exists, and `merge-adversarial-shards.sh` %s.\n%s / subject:** x\n' \
  "$J_REQ_A" "$J_REFUSE_1" "$J_REFUSE_2" "$J_REQ_Z" > "$PROBE/j-req-nm.md"
# Offender: the sentence sits in the file, but OUTSIDE the series-naming bullet.
printf '%s `s<N>/requirements-adversarial-p<M>`.** Merged by --subject.\n%s / subject:** x\n%s, and it %s.\n' \
  "$J_REQ_A" "$J_REQ_Z" "$J_REFUSE_1" "$J_REFUSE_2" > "$PROBE/j-req-out.md"
jprobe "near-miss: both paragraphs name the series" ok j_check_ok "$PROBE/j-gv-nm.md"
jprobe "near-miss: both paragraphs name the series (sweep)" ok j_sweep_ok "$PROBE/j-gv-nm.md"
jprobe "offender: invocation paragraph silent, token twice in the sweep" fire j_check_ok "$PROBE/j-gv-nocheck.md"
jprobe "offender: sweep paragraph silent, token twice in the invocation" fire j_sweep_ok "$PROBE/j-gv-nosweep.md"
jprobe "near-miss: the refusal sentence in the bullet" ok j_refuse_ok "$PROBE/j-req-nm.md"
jprobe "offender: the refusal sentence only outside the bullet" fire j_refuse_ok "$PROBE/j-req-out.md"

echo "requirements-step: $probes self-probe assertion(s), $fails failed"
if [ "$fails" -gt 0 ]; then
  echo "FIXTURE ERROR: a self-probe could not discriminate offender from near-miss; corpus arms below would not be trustworthy." >&2
  exit 2
fi
echo

# =====================================================================
# CORPUS. If requirements.md is not installed, print SKIP and end through
# fx_skip_exit (exit 0 on a consumer, FIXTURE BROKEN in the distribution) —
# but only now, after every probe above has proven it can fire.
# =====================================================================
REQMD="$STEPS/requirements.md"
if [ ! -f "$REQMD" ]; then
  echo "SKIP requirements-step: subject not installed"
  fx_skip_exit "$HERE"
fi
for _hc in steps/route-fresh-start.md steps/requirements.md steps/carry-over-evaluation.md steps/gate-validation.md SKILL.md; do
  echo "HERMETIC-CONSUMED core/skills/ai-dlc/$_hc"
done

# IN PROCESS (BL-878). Arms (m)-(p) ask their subjects in process: each is loaded inside the call (rs_ip, a pass of the
# subject through inproc_run) and its command-line answer is kept for the outcomes cells.decl names (rs_pair: stdout,
# stderr, exit code and files written compared byte for byte). A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECTS: a subject with
# neither its `<entry>() {` line nor the column-0 source guard predates the wrap and reads SKIP through fx_skip_exit (exit 0
# on a consumer, FIXTURE BROKEN in the distribution); exactly one half FAILs; an unreadable one is FIXTURE ERROR.
rs_prewrap=""
rs_gate() { # <subject path> <entry>
  local f="$1" e="$2" d g
  [ -f "$f" ] || return 0
  grep -q "^${e}() {\$" "$f"; d=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$f"; g=$?
  if [ "$d" -gt 1 ] || [ "$g" -gt 1 ]; then
    echo "FIXTURE ERROR: cannot read $f (grep exit $d/$g), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
  fi
  case "$d$g" in
    00) ;;
    11) rs_prewrap="$rs_prewrap $f" ;;
    01) echo "  FAIL $f defines \`${e}() {\` but carries no column-0 source guard -- a respelled subject"; echo "requirements-step: FAIL (1 assertion(s))"; exit 1 ;;
    *) echo "  FAIL $f carries the column-0 source guard but no \`${e}() {\` line -- a respelled subject this fixture cannot drive"; echo "requirements-step: FAIL (1 assertion(s))"; exit 1 ;;
  esac
}
for cand in "$ROOT/core" "$ROOT"; do
  if [ -d "$cand/scripts" ] && [ -f "$cand/scripts/validate-adversarial-convergence.sh" ]; then RS_SC="$cand/scripts"; RS_HK="$cand/hooks"; break; fi
  if [ -d "$cand/scripts/ai-dlc" ] && [ -f "$cand/scripts/ai-dlc/validate-adversarial-convergence.sh" ]; then RS_SC="$cand/scripts/ai-dlc"; RS_HK="$cand/.claude/hooks"; break; fi
done
RS_SC="${RS_SC:-$ROOT/scripts/ai-dlc}"; RS_HK="${RS_HK:-$ROOT/.claude/hooks}"
[ -f "$RS_HK/ai-dlc-answer-capture.sh" ] || RS_HK="$ROOT/.claude/hooks"
rs_gate "$RS_SC/validate-adversarial-convergence.sh" vac_main
rs_gate "$RS_SC/validate-request-coverage.sh" vrc_main
rs_gate "$RS_SC/validate-spec-join.sh" vsj_main
rs_gate "$RS_SC/validate-locked-anchor.sh" vla_main
rs_gate "$RS_SC/requirements-bookkeeping.sh" rbk_main
rs_gate "$RS_HK/ai-dlc-answer-capture.sh" aac_main
if [ -n "$rs_prewrap" ]; then
  echo "SKIP: subject predates the in-process wrap:$rs_prewrap"; fx_skip_exit "$HERE"
fi
RSD="$PROBE/rs"; mkdir -p "$RSD" || { echo "FIXTURE ERROR: cannot create $RSD" >&2; exit 2; }
# Each pass appends a `#inproc` parent marker (one id per pass) and exports it as FXCOUNT_PARENT, so the starts the subject makes
# (the parsers' --emit-blocks calls into validate-locked-anchor.sh, the nested rows of cells.decl) are children of a real marker.
rs_ip() { # <subject> <entry> [args...] -> as `bash <subject> <args>`, in process
  ( INPROC_LOADED=""
    [ -z "${FXCOUNT_LOG:-}" ] || { _rs_p="$1"; case "$_rs_p" in /*) ;; *) _rs_p="$PWD/$_rs_p" ;; esac; _rs_i="i$$.rs.${1##*/}.$RANDOM$RANDOM"
      printf '#inproc\t%s\t\t%s\t%s\n' "$_rs_i" "${FXCOUNT_PARENT:-}" "$_rs_p" 2> /dev/null >> "$FXCOUNT_LOG" || :; export FXCOUNT_PARENT="$_rs_i"; }
    # inproc_run logs the pass itself (fx_inproc inside it); each operand names its subject's basename literally, which is
    # what ARM P2 reads (an inproc_run on an operand it cannot resolve is a row no fx_inproc can pair).
    case "$1" in
      */validate-adversarial-convergence.sh) inproc_run "${1%/*}/validate-adversarial-convergence.sh" "${@:2}" ;;
      */validate-request-coverage.sh) inproc_run "${1%/*}/validate-request-coverage.sh" "${@:2}" ;;
      */validate-spec-join.sh) inproc_run "${1%/*}/validate-spec-join.sh" "${@:2}" ;;
      */validate-locked-anchor.sh) inproc_run "${1%/*}/validate-locked-anchor.sh" "${@:2}" ;;
      */requirements-bookkeeping.sh) inproc_run "${1%/*}/requirements-bookkeeping.sh" "${@:2}" ;;
      */ai-dlc-answer-capture.sh) inproc_run "${1%/*}/ai-dlc-answer-capture.sh" "${@:2}" ;;
      *) echo "FIXTURE BROKEN: rs_ip has no subject for $1" >&2; exit 125 ;;
    esac )
}
# rs_pair <cell id> <subject> <entry> [args...]: the in-process answer (RS_OUT = its stdout then stderr, RS_RC) and the
# command-line answer as the cells.decl cli cell <id>, stdin from $RS_IN (default /dev/null); reports their agreement.
rs_pair() {
  local id="$1" s="$2" e="$3" in="${RS_IN:-/dev/null}"; shift 3
  rs_ip "$s" "$e" "$@" < "$in" > "$RSD/$id.ip.out" 2> "$RSD/$id.ip.err"; echo "$?" > "$RSD/$id.ip.rc"
  FXCELL="$id" bash "$s" "$@" < "$in" > "$RSD/$id.cl.out" 2> "$RSD/$id.cl.err"; echo "$?" > "$RSD/$id.cl.rc"
  RS_OUT="$(cat "$RSD/$id.ip.out" "$RSD/$id.ip.err")"; RS_RC="$(cat "$RSD/$id.ip.rc")"
  if cmp -s "$RSD/$id.ip.out" "$RSD/$id.cl.out" && cmp -s "$RSD/$id.ip.err" "$RSD/$id.cl.err" && cmp -s "$RSD/$id.ip.rc" "$RSD/$id.cl.rc"; then
    ok "cli-$id: the program and $e agree byte for byte (stdout, stderr, exit $(cat "$RSD/$id.cl.rc"))"
  else
    bad "cli-$id: the program and $e differ (rc ip=$(cat "$RSD/$id.ip.rc") cl=$(cat "$RSD/$id.cl.rc")); $(diff "$RSD/$id.ip.out" "$RSD/$id.cl.out" | head -3 | tr '\n' '|')$(diff "$RSD/$id.ip.err" "$RSD/$id.cl.err" | head -3 | tr '\n' '|')"
  fi
}

ROUTEMD="$STEPS/route-fresh-start.md"
COEMD="$STEPS/carry-over-evaluation.md"
GVMD="$STEPS/gate-validation.md"
SKILLMD="$SKILLDIR/SKILL.md"
DRAFTSTAMPS=""
for cand in "$ROOT/core/scripts/validate-draft-stamps.sh" "$ROOT/scripts/ai-dlc/validate-draft-stamps.sh"; do
  [ -f "$cand" ] && { DRAFTSTAMPS="$cand"; break; }
done

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }

echo "requirements-step: running arms against the corpus"
echo

# --- (a) route.md partition ---
if [ -f "$ROUTEMD" ]; then
  for v in carry-over feature; do
    if ! route_row_is_old_seq "$ROUTEMD" "$v" && route_row_names_requirements "$ROUTEMD" "$v"; then
      ok "(a) route.md '$v' row names requirements, not the old sequence"
    else
      bad "(a) route.md '$v' row does not carry the expected requirements sequence"
    fi
  done
  for v in greenfield brownfield-a brownfield-b brownfield-c; do
    if route_row_is_old_seq "$ROUTEMD" "$v"; then
      ok "(a) route.md '$v' row still carries discovery -> research-requirements (unchanged)"
    else
      bad "(a) route.md '$v' row lost the discovery -> research-requirements sequence"
    fi
  done
else
  bad "(a) route.md not found at $ROUTEMD"
fi

# --- (b) requirements.md tokens ---
if grep -qF '<!-- STEP_LOADED_TOKEN: requirements -->' "$REQMD"; then
  ok "(b) requirements.md carries the loaded token"
else
  bad "(b) requirements.md missing the loaded token"
fi
if grep -qF 'nextStepFile: ./architecture.md' "$REQMD"; then
  ok "(b) requirements.md nextStepFile: ./architecture.md"
else
  bad "(b) requirements.md missing nextStepFile: ./architecture.md"
fi
if grep -qF 'Adversarial review dispatch' "$REQMD"; then
  ok "(b) requirements.md carries 'Adversarial review dispatch'"
else
  bad "(b) requirements.md missing 'Adversarial review dispatch'"
fi
if grep -qF 'Adversarial repair dispatch' "$REQMD"; then
  ok "(b) requirements.md carries 'Adversarial repair dispatch'"
else
  bad "(b) requirements.md missing 'Adversarial repair dispatch'"
fi

# --- (c) carry-over-evaluation.md ---
if [ -f "$COEMD" ]; then
  if grep -qF 'nextStepFile: ./requirements.md' "$COEMD"; then
    ok "(c) carry-over-evaluation.md nextStepFile: ./requirements.md"
  else
    bad "(c) carry-over-evaluation.md missing nextStepFile: ./requirements.md"
  fi
  if grep -qF 'steps/requirements.md' "$COEMD"; then
    ok "(c) carry-over-evaluation.md READ AND FOLLOW line names requirements.md"
  else
    bad "(c) carry-over-evaluation.md does not name steps/requirements.md"
  fi
else
  bad "(c) carry-over-evaluation.md not found at $COEMD"
fi

# --- (d) gate-validation.md ---
if [ -f "$GVMD" ]; then
  if those_steps_names_requirements "$GVMD"; then
    ok "(d) gate-validation.md Check 24 'Those steps are:' names requirements"
  else
    bad "(d) gate-validation.md Check 24 'Those steps are:' does not name requirements"
  fi
  if names_requirements_gate "$GVMD"; then
    ok "(d) gate-validation.md Check 1c body names the requirements gate"
  else
    bad "(d) gate-validation.md Check 1c body does not name the requirements gate"
  fi
  if grep -qE 'Research skipped\\\*\{0,2\}:\[\[:space:\]\]\+\\S' "$GVMD"; then
    ok "(d) gate-validation.md Check 1c carries the skip-record regex"
  else
    bad "(d) gate-validation.md Check 1c does not carry the skip-record regex"
  fi
else
  bad "(d) gate-validation.md not found at $GVMD"
fi

# --- (e) requirements.md architecture-impact ---
if grep -qF 'architecture-impact.md' "$REQMD"; then
  ok "(e) requirements.md names architecture-impact.md"
else
  bad "(e) requirements.md does not name architecture-impact.md"
fi
if grep -qF 'architecture_impact:' "$REQMD"; then
  ok "(e) requirements.md carries the token architecture_impact:"
else
  bad "(e) requirements.md does not carry the token architecture_impact:"
fi

# --- (f) SKILL.md lightweight row ---
if [ -f "$SKILLMD" ]; then
  LIGHTWEIGHT_ROW="$(grep -E '^\| `lightweight`' "$SKILLMD" | head -1)"
  if grep -qF 'requirements' <<<"$LIGHTWEIGHT_ROW"; then
    ok "(f) SKILL.md Rule 8 lightweight row names requirements"
  else
    bad "(f) SKILL.md Rule 8 lightweight row does not name requirements"
  fi
else
  bad "(f) SKILL.md not found at $SKILLMD"
fi

# --- (g) validate-draft-stamps.sh DRAFTS= ---
if [ -n "$DRAFTSTAMPS" ] && [ -f "$DRAFTSTAMPS" ]; then
  echo "HERMETIC-CONSUMED core/scripts/validate-draft-stamps.sh"
  DRAFTS_LINE="$(grep -E '^DRAFTS=' "$DRAFTSTAMPS" | head -1)"
  if grep -qF 'requirements-context' <<<"$DRAFTS_LINE"; then
    ok "(g) validate-draft-stamps.sh DRAFTS= contains requirements-context"
  else
    bad "(g) validate-draft-stamps.sh DRAFTS= does not contain requirements-context"
  fi
else
  bad "(g) validate-draft-stamps.sh not found"
fi

# --- (h) the disposition vocabulary agrees across every derived carrier ---
if dispositions_agree "$STEPS"; then
  ok "(h) every step file carrying the prior-decision disposition vocabulary agrees on the four members, and carries the deferred-unfiled filing mandate"
else
  bad "(h) prior-decision disposition vocabulary: $DISPO_WHY"
fi
# --- (i) subject axis in section 5; `###` mandate in 4(c) ---
if subject_axis_ok "$REQMD"; then
  ok "(i) requirements.md section 5 names $SUBJ_TOOL and no longer says it '$OLD_SENT'"
else
  bad "(i) requirements.md: $I_WHY"
fi
if mandate_ok "$REQMD"; then
  ok "(i) requirements.md 4(c) carries the \`###\` subheading mandate"
else
  bad "(i) requirements.md: $I_WHY"
fi
# --- (j) the requirements series named at both Check 24 sites; B4's refusal in requirements.md ---
if [ -f "$GVMD" ]; then
  if j_check_ok "$GVMD"; then ok "(j) gate-validation.md's Check 24 invocation paragraph names $J_TOK"; else bad "(j) gate-validation.md: $J_WHY"; fi
  if j_sweep_ok "$GVMD"; then ok "(j) gate-validation.md's post-planning sweep paragraph names $J_TOK"; else bad "(j) gate-validation.md: $J_WHY"; fi
else
  bad "(j) gate-validation.md not found at $GVMD"
fi
if j_refuse_ok "$REQMD"; then ok "(j) requirements.md's series bullet says B4 refuses a --document merge of a subject file"; else bad "(j) requirements.md: $J_WHY"; fi

# =====================================================================
# (k) (l) (m): Check 24's prose bound to validate-adversarial-convergence.sh. Moved here from
# check-24-adversarial-convergence (shards a and b), whose every other arm drives the validator over
# seeded series and reads none of this prose: keyed there, every edit to these step files re-ran a
# 4000-line fixture whose verdicts they cannot move. This fixture already keys the whole steps dir.
# =====================================================================
broken() { printf '  FAIL  %s\n' "$1" >&2; echo "requirements-step: FIXTURE BROKEN" >&2; exit 2; }
VALIDATOR=""
for cand in "$ROOT/core/scripts/validate-adversarial-convergence.sh" "$ROOT/scripts/ai-dlc/validate-adversarial-convergence.sh"; do
  [ -f "$cand" ] && { VALIDATOR="${cand%/*}/validate-adversarial-convergence.sh"; break; }
done
[ -n "$VALIDATOR" ] || broken "validate-adversarial-convergence.sh is not under either layout from $ROOT"
case "$VALIDATOR" in
  */core/scripts/validate-adversarial-convergence.sh)   echo "HERMETIC-CONSUMED core/scripts/validate-adversarial-convergence.sh" ;;
  */scripts/ai-dlc/validate-adversarial-convergence.sh) echo "HERMETIC-CONSUMED scripts/ai-dlc/validate-adversarial-convergence.sh" ;;
esac

# --- (k) gate-validation.md teaches arm H's three repair-record labels to the lead --------------
# The same three labels the validator's repair_field reads and remediator.md's template writes
# (check-24 H-BIND joins those two). It is prose, so this is a token join, not a grammar one --
# but a label dropped from it is a label nobody is taught.
gv_miss=""
for lbl in disposition edit derivation; do
  grep -qF "\`$lbl:\`" "$GVMD" || gv_miss="$gv_miss $lbl"
done
gv_ctl="$(grep -c 'REPAIR-RECORD\|arm H' "$GVMD")" || gv_ctl=0
if [ "$gv_ctl" -eq 0 ]; then
  broken "$GVMD names no arm H at all, so the label check below reads a file that moved"
elif [ -n "$gv_miss" ]; then
  bad "(k) H-BIND: $GVMD teaches arm H but no longer names:$gv_miss (control: $gv_ctl arm-H mentions in the same file)"
else
  ok "(k) H-BIND: gate-validation.md names all 3 labels the reader reads"
fi

# --- (l) J3-MAP (BL-814): the deferral map is bound to the step files -------------------------
# Each J3_SUCCESSORS row `<stem>:<step>:<succ>:<ctx>` of the validator names a step file whose
# `nextStepFile:` is `./<succ>.md`, and a successor step file that writes `s<N>/<ctx>`.
# Self-probe first, both directions: a seeded row whose successor is wrong is refused.
J3_STEPS="$STEPS"
j3_bind() {  # $1 one map row -> 0 when it agrees with the step files
  local step succ ctx r="$1"
  r="${r#*:}"; step="${r%%:*}"; r="${r#*:}"; succ="${r%%:*}"; ctx="${r#*:}"
  [ -f "$J3_STEPS/$step.md" ] && [ -f "$J3_STEPS/$succ.md" ] || return 1
  grep -qx "nextStepFile: ./$succ.md" "$J3_STEPS/$step.md" || return 1
  grep -qF "s<N>/$ctx" "$J3_STEPS/$succ.md"
}
if ! j3_bind "coe:carry-over-evaluation:requirements:requirements-context.md" \
   || j3_bind "coe:carry-over-evaluation:architecture:architecture-context.md" \
   || j3_bind "requirements:requirements:architecture:requirements-context.md"; then
  bad "(l) J3-MAP: the binding self-probe did not discriminate (a true row, a wrong successor, a wrong digest)"
else
  j3_rows="$(awk '/^J3_SUCCESSORS="/ { on = 1; sub(/^J3_SUCCESSORS="/, "") } on { l = $0; e = sub(/"$/, "", l); print l; if (e) exit }' "$VALIDATOR")"
  j3_n=0; j3_off=""
  while IFS= read -r j3_r; do
    [ -n "$j3_r" ] || continue
    j3_n=$((j3_n + 1))
    j3_bind "$j3_r" || j3_off="$j3_off {$j3_r}"
  done <<J3EOF
$j3_rows
J3EOF
  if [ "$j3_n" -lt 2 ] || [ -n "$j3_off" ]; then
    bad "(l) J3-MAP: $j3_n J3_SUCCESSORS row(s) read; disagreeing with the step files:${j3_off:- none (too few rows read)}"
  else
    ok "(l) J3-MAP: $j3_n J3_SUCCESSORS rows each agree with nextStepFile: and the successor digest"
  fi
fi

# --- (m) BL-723: THE TEST-STRATEGY SERIES, bound from Check 24's own text to the program ---------
# stories-test-strategy.md §5 step 2 converges `test-strategy.md` through the native cycle, and
# Check 24 runs that series. Two documents name one prefix, and nothing but this arm joins them:
#   bind    the prefix is EXTRACTED from Check 24's section (`### 24.` to `### 25.`), never typed
#           here. `s<N>` resolves to a seeded sprint, the series is seeded at the prefix §5 names,
#           and the SHIPPING validator runs with Check 24's prefix: exit 0 on a terminal MET pass at
#           0 CRITICAL and 3 derived MAJOR, exit 1 with rung A on a verdict-less pass. An empty
#           extraction is a FAIL naming the token; a prefix §5 does not write matches nothing.
#   absent  §5 (`### 5.` to `### 6.`) names no bmad-review (nor its old name), against a
#           same-invocation control that bug-investigation.md does (control zero is BROKEN).
#   names   §5 names test-strategy-adversarial-p, "Adversarial review dispatch", "Adversarial repair
#           dispatch", and step 3's precondition (the highest pass "does not stamp
#           `verdict: EXIT_CONDITION_MET`" -> return to step 2), each once-unique in §5 today.
# Arm L's silence on this series is a CHARACTERIZATION (L keys on stories-adversarial-p only), not
# a kill. An absence passes for a span that read nothing, so each cell is PRESENCE-shaped toward `ok`
# and the absence arm carries a same-invocation control. Each validator run is in process, with its cli cell in cells.decl,
# tagged by ts_eval.
TS_GATE="$GVMD"; TS_STEP="$STEPS/stories-test-strategy.md"; TS_CTL="$STEPS/bug-investigation.md"
[ -f "$TS_STEP" ] && [ -f "$TS_CTL" ] || broken "BL-723: stories-test-strategy.md and bug-investigation.md are not beside gate-validation.md in $STEPS"
TS_TOKEN='_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p'
TS_RE='_bmad-output/planning-artifacts/s<N>/test-strategy[A-Za-z0-9_-]*-p'
# The one-shot runs under its current name, `bmad-review` (BMAD 6.11 renamed it from
# bmad-review-adversarial-general). The current name is a SUBSTRING of the old one, so one fixed-string
# count sees both spellings.
TS_BMAD='bmad-review'
ts_span() { awk -v s="$2" -v e="$3" 'index($0, s) == 1 { f = 1; next } index($0, e) == 1 { f = 0 } f' "$1"; }
ts_prefixes() { ts_span "$1" "$2" "$3" | grep -oE -- "$TS_RE" | sort -u; }
ts_count() { local n; n="$(ts_span "$1" "$2" "$3" | grep -cF -- "$4")" || n=0; printf '%s\n' "$n"; }
TSW="$(mktemp -d "${TMPDIR:-/tmp}/rs-tstrat.XXXXXX")" || broken "cannot create the test-strategy worlds dir"
trap 'rm -rf "$PROBE" "$TSW"' EXIT
mkdir -p "$TSW/probe" || broken "cannot create $TSW/probe"
# The validator's citation arm reads a transcript; none of these passes cites one, so one operator turn suffices.
TRANSCRIPT="$TSW/operator-transcript.jsonl"
printf '%s\n' '{"type":"user","timestamp":"2026-07-12T01:00:00Z","message":{"content":"/ai-dlc Sprint 9. Converge the test strategy."}}' > "$TRANSCRIPT"

# SELF-PROBE, BEFORE THE CORPUS, BOTH DIRECTIONS. The extractor reports the in-section token and
# stays quiet on the same grammar one section either side; the span count sees a §5 offender and
# stays quiet on one in §6.
printf '%s\n' '### 23. a' 'x `_bmad-output/planning-artifacts/s<N>/test-strategy-before-p` x' '### 24. b' \
  'y `_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p` y' '### 25. c' \
  'z `_bmad-output/planning-artifacts/s<N>/test-strategy-after-p` z' > "$TSW/probe/hit.md"
printf '%s\n' '### 23. a' 'x `_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p` x' '### 24. b' 'y' \
  '### 25. c' 'z `_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p` z' > "$TSW/probe/miss.md"
printf '%s\n' '### 5. a' '2. `/bmad-review-adversarial-general` x' '### 6. b' > "$TSW/probe/s5hit.md"
printf '%s\n' '### 5. a' '2. converge' '### 6. b' '`/bmad-review-adversarial-general`' > "$TSW/probe/s5miss.md"
if [ "$(ts_prefixes "$TSW/probe/hit.md" '### 24.' '### 25.')" != "$TS_TOKEN" ] \
   || [ -n "$(ts_prefixes "$TSW/probe/miss.md" '### 24.' '### 25.')" ] \
   || [ "$(ts_count "$TSW/probe/s5hit.md" '### 5.' '### 6.' "$TS_BMAD")" != 1 ] \
   || [ "$(ts_count "$TSW/probe/s5miss.md" '### 5.' '### 6.' "$TS_BMAD")" != 0 ]; then
  broken "BL-723: the section extractor's self-probe did not discriminate (in-section hit, out-of-section near-miss)"
fi
echo "  [TS0] section extractor self-probe: reports the in-section token, silent one section either side"

ts_sha() { if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }
ts_pass() { # <pass file> <artifact sha> <verdict line | ""> -- one unsharded pass, the shipped block shape
  { printf '# test-strategy -- adversarial pass 1\n\n<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: ai-dlc-adversary-review\n'
    printf 'mode: subagent\nlead_role: architect\ninvoked_at: 2026-07-12T02:00:00Z\ntool_use_id: toolu_fixture_ts1\n'
    printf 'artifact: test-strategy.md\nartifact_sha: %s\nfindings_critical: 0\nfindings_critical_prior_scope: 0\n' "$2"
    printf 'findings_major: 3\nfindings_major_underived: 0\nfindings_minor: 0\n'
    if [ -n "$3" ]; then printf '%s\n' "$3"; fi
    printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'; } > "$1"
}
# ts_eval <label> <gate doc> <step doc> -> TS_BIND TS_ABS TS_NAMES (ok|FAIL), each with a _WHY, and
# TS_MET_OUT (the MET run's output). Every cell is PRESENCE-shaped toward `ok`: a cell reads ok only
# when its program ran and said the specific thing, so a harness that ran nothing cannot score `ok ok ok`.
# The two validator runs are in process (vac_main); each keeps one cli cell, ts-<slug>-met (exit 0) and ts-<slug>-unk
# (exit 1), compared byte for byte with the in-process call.
ts_eval() {
  local s1 w g="$2" s="$3" n gp sp ng nsp sprint f sha out rc tok
  s1="$(printf '%s' "$1" | tr -c 'A-Za-z0-9_-' '_')"; w="$TSW/$s1"
  TS_BIND=ok; TS_ABS=ok; TS_NAMES=ok; TS_BIND_WHY=""; TS_ABS_WHY=""; TS_NAMES_WHY=""; TS_MET_OUT=""
  n="$(ts_span "$s" '### 5.' '### 6.' | grep -c .)" || n=0
  if [ "$n" -eq 0 ]; then
    TS_ABS=FAIL; TS_ABS_WHY="the §5 span (### 5. to ### 6.) of $(basename "$s") is empty -- an absence over nothing"
  else
    n="$(ts_count "$s" '### 5.' '### 6.' "$TS_BMAD")"
    [ "$n" -eq 0 ] || { TS_ABS=FAIL; TS_ABS_WHY="§5 names $TS_BMAD on $n line(s); the test strategy converges through the native cycle"; }
  fi
  for tok in 'test-strategy-adversarial-p' 'Adversarial review dispatch' 'Adversarial repair dispatch' \
             'does not stamp `verdict: EXIT_CONDITION_MET`'; do
    n="$(ts_count "$s" '### 5.' '### 6.' "$tok")"
    [ "$n" -gt 0 ] || { TS_NAMES=FAIL; TS_NAMES_WHY="$TS_NAMES_WHY §5 does not name \"$tok\";"; }
  done
  gp="$(ts_prefixes "$g" '### 24.' '### 25.')"; sp="$(ts_prefixes "$s" '### 5.' '### 6.')"
  ng="$(printf '%s' "$gp" | grep -c .)" || ng=0
  nsp="$(printf '%s' "$sp" | grep -c .)" || nsp=0
  if [ "$ng" -eq 0 ]; then
    TS_BIND=FAIL; TS_BIND_WHY="Check 24's section (### 24. to ### 25.) names no \`$TS_TOKEN\` -- the gate runs no test-strategy series"; return 0
  elif [ "$ng" -ne 1 ]; then
    TS_BIND=FAIL; TS_BIND_WHY="Check 24's section names $ng distinct test-strategy prefixes: $(echo $gp)"; return 0
  elif [ "$nsp" -ne 1 ]; then
    TS_BIND=FAIL; TS_BIND_WHY="§5 names $nsp distinct test-strategy series prefixes (want 1): $(echo $sp)"; return 0
  fi
  # s9 carries the terminal MET pass; s8 the same pass with no verdict: key (rung A). Each artifact_sha
  # is the sha of the test-strategy.md beside it, so nothing but the verdict separates them.
  for sprint in s9 s8; do
    f="$w/${sp/s<N>/$sprint}"
    mkdir -p "${f%/*}" || { TS_BIND=FAIL; TS_BIND_WHY="could not seed ${f%/*}"; return 0; }
    printf '# Sprint %s test strategy\n\nEvery acceptance criterion maps to a case.\n' "${sprint#s}" > "${f%/*}/test-strategy.md"
    sha="$(ts_sha "${f%/*}/test-strategy.md")"
    [ "${#sha}" -eq 64 ] || { TS_BIND=FAIL; TS_BIND_WHY="no sha256 of the seeded test-strategy.md"; return 0; }
    if [ "$sprint" = s9 ]; then ts_pass "${f}1.md" "$sha" 'verdict: EXIT_CONDITION_MET'; else ts_pass "${f}1.md" "$sha" ''; fi
  done
  rs_pair "ts-$s1-met" "$VALIDATOR" vac_main --series "$w/${gp/s<N>/s9}" --transcript "$TRANSCRIPT" --transcript-dir "$TSW"
  TS_MET_OUT="$RS_OUT"; rc="$RS_RC"
  if [ "$rc" -ne 0 ]; then
    TS_BIND=FAIL; TS_BIND_WHY="Check 24's prefix over a terminal MET pass (0C, 3 derived MAJOR) exits $rc, want 0: $(printf '%s' "$TS_MET_OUT" | head -3 | tr '\n' ' ')"; return 0
  fi
  rs_pair "ts-$s1-unk" "$VALIDATOR" vac_main --series "$w/${gp/s<N>/s8}" --transcript "$TRANSCRIPT" --transcript-dir "$TSW"
  out="$RS_OUT"; rc="$RS_RC"
  if [ "$rc" -ne 1 ] || ! grep -qF -- "FAIL (A -- VOCABULARY)" <<<"$out" || ! grep -qF -- "declares no 'verdict:'" <<<"$out"; then
    TS_BIND=FAIL; TS_BIND_WHY="Check 24's prefix over a verdict-less pass exits $rc without rung A (want 1, FAIL (A -- VOCABULARY))"; return 0
  fi
  return 0
}

ts_eval shipped "$TS_GATE" "$TS_STEP"
if [ "$TS_BIND" = ok ]; then
  ok "(m) ts-bind: Check 24's own prefix runs the §5 series: MET exits 0, a verdict-less pass fails rung A"
else
  bad "(m) ts-bind: $TS_BIND_WHY"
fi
ts_ctl="$(grep -cF -- "$TS_BMAD" "$TS_CTL")" || ts_ctl=0
if [ "$ts_ctl" -eq 0 ]; then
  broken "BL-723 CONTROL: bug-investigation.md names $TS_BMAD 0 times -- the absence arm below cannot tell a clean §5 from a token no file carries"
elif [ "$TS_ABS" = ok ]; then
  ok "(m) ts-absent: §5 names no $TS_BMAD (control: bug-investigation.md names it $ts_ctl times)"
else
  bad "(m) ts-absent: $TS_ABS_WHY"
fi
if [ "$TS_NAMES" = ok ]; then
  ok "(m) ts-names: §5 names test-strategy-adversarial-p, both Adversarial dispatches and step 3's MET precondition"
else
  bad "(m) ts-names: ${TS_NAMES_WHY# }"
fi
# CHARACTERIZATION, not a kill: arm L keys on stories-adversarial-p and has nothing to say here.
if [ "$TS_BIND" = ok ]; then
  if grep -qi -- 'elicitation' <<<"$TS_MET_OUT"; then
    bad "(m) ts-arm-l-silent: arm L spoke about elicitation on the test-strategy series"
  else
    ok "(m) ts-arm-l-silent: arm L says nothing about elicitation on the test-strategy series"
  fi
fi


# --- (n) BL-936: a lead-interpretation bullet keeps its id at line start, through the SHIPPED parsers ---
# requirements.md §3 fixes `- LR-S<N>-<m> (lead interpretation, of LR-S<N>-<k>): <clause>` because the readers
# key on the id opening the bullet. This arm runs the three shipped scripts, never a copy of their regexes. One
# slot pair differs ONLY in bullet 11: label after the id (counted) vs label before it (the forbidden form).
# Expected, measured: request-coverage counts 3 bullets / PASS on the good slot and 2 bullets / FAIL naming
# LR-S42-11 on the bad one; spec-join's declared population reads 3 vs 2; Check 3b PASSes a story quoting bullet
# 10 with its label and FAILs the same story with the label stripped. Each pair is its own self-probe.
N_RC=""; N_SJ=""; N_LA=""
for cand in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  [ -f "$cand/validate-request-coverage.sh" ] && [ -f "$cand/validate-spec-join.sh" ] && [ -f "$cand/validate-locked-anchor.sh" ] && {
    N_RC="$cand/validate-request-coverage.sh"; N_SJ="$cand/validate-spec-join.sh"; N_LA="$cand/validate-locked-anchor.sh"; break; }
done
if [ -z "$N_RC" ]; then
  bad "(n) the three LR parsers (request-coverage, spec-join, locked-anchor) are not installed under $ROOT -- the arm has no subject"
else
  for _hc in validate-request-coverage.sh validate-spec-join.sh validate-locked-anchor.sh; do
    echo "HERMETIC-CONSUMED core/scripts/$_hc"
  done
  NW="$PROBE/n"; mkdir -p "$NW" || { echo "FIXTURE ERROR: cannot create $NW" >&2; exit 2; }
  n_slot() { # <file> <bullet-11 line>
    printf '%s\n' '<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->' '<!-- Source: user input -->' \
      '- LR-S42-9: "Index the widget pool."' \
      '- LR-S42-10 (lead interpretation, of LR-S42-9): the index covers the primary pool only.' \
      "$2" '<!-- END LOCKED_REQUIREMENTS -->' > "$1"
  }
  n_slot "$NW/good.md" '- LR-S42-11 (lead interpretation, of LR-S42-9): the backfill is out of scope.'
  n_slot "$NW/bad.md"  '- (lead interpretation) LR-S42-11 the backfill is out of scope.'
  N_ASK='Sprint 42: deliver LR-S42-9, LR-S42-10 and LR-S42-11.'
  N_SHA="$(printf '%s' "$N_ASK" | shasum -a 256 | cut -d' ' -f1)"
  printf '# Operator Requests\n\n---\n\n## 2026-08-02T18:00:34Z -- /ai-dlc\n- Session: sess-1\n- Bytes: %s\n- SHA256: %s\n\n```text\n%s\n```\n\n' \
    "$(printf '%s' "$N_ASK" | wc -c | tr -d ' ')" "$N_SHA" "$N_ASK" > "$NW/req.md"
  # request-coverage: the ask parser (:357) must read three DISTINCT ids, and the bullet parser (:392) must
  # count 9 and 10 as two committed bullets and drop the forbidden 11.
  rs_pair n-rc-good "$N_RC" vrc_main --requests "$NW/req.md" --brief "$NW/good.md" --sprint 42; n_out="$RS_OUT"; n_rc="$RS_RC"
  if [ "$n_rc" -eq 0 ] && grep -qxF 'identifiers_scanned: 3' <<<"$n_out" \
     && grep -qF 'committed_bullets_for_sprint_42: 3' <<<"$n_out" && grep -qF 'PASS: every identifier' <<<"$n_out"; then
    ok "(n) request-coverage near-miss: label after the id, 3 distinct ids scanned, 3 bullets counted, PASS"
  else bad "(n) request-coverage near-miss: want rc 0, 3 scanned, 3 bullets, PASS; got rc $n_rc: $(head -3 <<<"$n_out" | tr '\n' ' ')"; fi
  rs_pair n-rc-bad "$N_RC" vrc_main --requests "$NW/req.md" --brief "$NW/bad.md" --sprint 42; n_out="$RS_OUT"; n_rc="$RS_RC"
  if [ "$n_rc" -eq 1 ] && grep -qxF 'identifiers_covered: 2' <<<"$n_out" \
     && grep -qF 'committed_bullets_for_sprint_42: 2' <<<"$n_out" && grep -qxF '        LR-S42-11' <<<"$n_out"; then
    ok "(n) request-coverage offender: label before the id drops LR-S42-11; LR-S42-9 and LR-S42-10 stay two counted bullets"
  else bad "(n) request-coverage offender: want rc 1, 2 covered, 2 bullets, LR-S42-11 uncovered; got rc $n_rc: $(head -3 <<<"$n_out" | tr '\n' ' ')"; fi
  # spec-join: its declared-population reader (the `--locked-requirements` leg) counts distinct line-start ids.
  mkdir -p "$NW/spec"
  printf '# SPEC\n\n## Capabilities\n\n- **CAP-1** intent: index. success: WHEN a leg runs, THE router SHALL be the venue.\n' > "$NW/spec/SPEC.md"
  printf -- '- (capability by bmad-spec) CAP-1 realises LR-S42-%s: index\n' 9 10 11 > "$NW/spec/.memlog.md"
  printf '# PRD\n\n## Functional Requirements\n\n- **FR-S42-1 (CAP-1) (<- LR-S42-9) - index.** body\n\n### FR Coverage Map\n\nFR1: Epic 1 - index\n' > "$NW/prd.md"
  rs_pair n-sj-good "$N_SJ" vsj_main --spec "$NW/spec" --prd "$NW/prd.md" --locked-requirements "$NW/good.md"; n_out="$RS_OUT"
  if grep -qF 'join (1) reads 3 locked requirement(s) from' <<<"$n_out"; then
    ok "(n) spec-join near-miss: the declared population reads 3 distinct ids"
  else bad "(n) spec-join near-miss: want 'join (1) reads 3'; got: $(grep -m1 -e 'join (1)' -e DISARM <<<"$n_out")"; fi
  # Both spec-join slots exit 0 (one CLI outcome, the cli cell above); the offender slot is asked in process only.
  n_out="$(rs_ip "$N_SJ" vsj_main --spec "$NW/spec" --prd "$NW/prd.md" --locked-requirements "$NW/bad.md" 2>&1)"
  if grep -qF 'join (1) reads 2 locked requirement(s) from' <<<"$n_out"; then
    ok "(n) spec-join offender: label before the id drops LR-S42-11 from the declared population (reads 2)"
  else bad "(n) spec-join offender: want 'join (1) reads 2'; got: $(grep -m1 -e 'join (1)' -e DISARM <<<"$n_out")"; fi
  # Check 3b: the label is part of the bullet's bytes, so a story quoting it verbatim passes and one that
  # strips it fails. The slot sits beside the story so the first resolution candidate is the right file.
  mkdir -p "$NW/s42/stories"; cp "$NW/good.md" "$NW/s42/stories/locked-requirements.md"
  printf '%s\n' '# Story' '<!-- LOCKED_REQUIREMENTS -->' 'full_text_source: locked-requirements.md#LR-S42-10' \
    '- LR-S42-10 (lead interpretation, of LR-S42-9): the index covers the primary pool only.' \
    '<!-- END LOCKED_REQUIREMENTS -->' > "$NW/s42/stories/labelled.md"
  sed 's/ (lead interpretation, of LR-S42-9)//' "$NW/s42/stories/labelled.md" > "$NW/s42/stories/stripped.md"
  if cmp -s "$NW/s42/stories/labelled.md" "$NW/s42/stories/stripped.md"; then
    bad "(n) Check 3b: the label-strip did not apply, so the stripped story proves nothing"
  else
    rs_pair n-la-labelled "$N_LA" vla_main "$NW/s42/stories/labelled.md"; n_out="$RS_OUT"; n_rc="$RS_RC"
    if [ "$n_rc" -eq 0 ] && grep -qF '1 full_text_source claim(s) verified' <<<"$n_out"; then
      ok "(n) Check 3b near-miss: a story quoting bullet 10 with its label verbatim PASSes (1 claim verified)"
    else bad "(n) Check 3b near-miss: want rc 0 and 1 claim verified; got rc $n_rc: $(head -2 <<<"$n_out" | tr '\n' ' ')"; fi
    rs_pair n-la-stripped "$N_LA" vla_main "$NW/s42/stories/stripped.md"; n_out="$RS_OUT"; n_rc="$RS_RC"
    if [ "$n_rc" -ne 0 ] && grep -qF 'not byte-present at the cited anchor' <<<"$n_out"; then
      ok "(n) Check 3b offender: the same story with the label stripped FAILs as not byte-present"
    else bad "(n) Check 3b offender: want a non-zero exit and 'not byte-present'; got rc $n_rc: $(head -2 <<<"$n_out" | tr '\n' ' ')"; fi
  fi
fi

# --- (o) BL-936: §3's answered/confirmed derivation, run over a history the SHIPPED capture hook wrote ---
# The awk program is read out of requirements.md §3's fence (never a copy), and the history is written by
# core/hooks/ai-dlc-answer-capture.sh from two AskUserQuestion payloads, so the seed is what the producer emits.
# Expected, measured: 10 CONFIRMED (exact-id confirm, the positive control); 11 DESCOPE (a captured strike is an
# answer that keeps nothing in force); 12 UNANSWERED (only the parent LR-S42-9 is asked); 13 UNANSWERED (only the
# digit-extended LR-S42-130 is asked); 14 and 15 UNANSWERED (one question names both); 16 UNANSWERED (its id is in
# the answer body only); 17 DESCOPE (confirmed in the first call, struck in the newer one); 18 CONFIRMED (the
# Confirm option the lead badged, captured with its ` (Recommended)` suffix, as Rule 11(a) asks); 19 UNDECIDED (a badged
# confirm of the digit-extended LR-S42-190, which a prefix match would read as confirming 19); 20 UNDECIDED (graph
# S321's real free-text reply, oah:7220, which the S321 lead read as no disposition); 21 UNDECIDED (an exact Confirm
# followed by a second line, so a first-line reader confirms it); 22 DESCOPE (an exact Reword; 11 is the exact Strike);
# 23 UNANSWERED (its question opens with LR-S42-23 and also names LR-S42-230, another id); 24 CONFIRMED (its question
# restates its own id, once bare and once inside a HARD_BLOCK name, as 3 of 8 real S321 LR questions do); 25 UNANSWERED
# (its question opens with the exact id but carries no `(lead interpretation)` label; 13 is held by the label AND by the
# residual-id guard, so only the label guard decides this id).
O_HOOK=""
for cand in "$ROOT/core/hooks" "$ROOT/.claude/hooks"; do
  [ -f "$cand/ai-dlc-answer-capture.sh" ] && { O_HOOK="$cand/ai-dlc-answer-capture.sh"; break; }
done
O_PROG="$(awk '/^### 3\. Locked Requirements/{s=1} s && /^### 4\./{exit}
  s && index($0, "awk -v id='"'"'LR-S<N>-<m>'"'"' '"'"'") == 1 {print}' "$REQMD")"
O_PROG="${O_PROG#"awk -v id='LR-S<N>-<m>' '"}"; O_PROG="${O_PROG%"' _bmad-output/operator-answers-history.md"}"
O_WANT='10=CONFIRMED 11=DESCOPE 12=UNANSWERED 13=UNANSWERED 14=UNANSWERED 15=UNANSWERED 16=UNANSWERED 17=DESCOPE 18=CONFIRMED 19=UNDECIDED 20=UNDECIDED 21=UNDECIDED 22=DESCOPE 23=UNANSWERED 24=CONFIRMED 25=UNANSWERED'
if [ -z "$O_HOOK" ]; then
  bad "(o) ai-dlc-answer-capture.sh is not installed under $ROOT -- the arm has no producer"
elif [ -z "$O_PROG" ] || [ "${O_PROG#BEGIN}" = "$O_PROG" ]; then
  bad "(o) requirements.md §3 carries no derivation program (awk -v id='LR-S<N>-<m>' ...) between ### 3. and ### 4."
else
  echo "HERMETIC-CONSUMED core/hooks/ai-dlc-answer-capture.sh"
  OW="$PROBE/o"; mkdir -p "$OW/_bmad-output" || { echo "FIXTURE ERROR: cannot create $OW" >&2; exit 2; }
  O_P1='{"tool_name":"AskUserQuestion","session_id":"s1","tool_use_id":"t1","tool_response":{"answers":{
"LR-S42-10 (lead interpretation): the index covers the primary pool only.":"Confirm LR-S42-10",
"LR-S42-11 (lead interpretation): the backfill is out of scope.":"Strike LR-S42-11",
"LR-S42-9: index the widget pool, as you asked?":"Confirm LR-S42-12",
"LR-S42-130 (lead interpretation): a different bullet.":"Confirm LR-S42-130",
"LR-S42-14 (lead interpretation): one clause; and LR-S42-15 (lead interpretation): another.":"Confirm LR-S42-14",
"Which halt behaviour should this sprint build?":"Confirm LR-S42-16",
"LR-S42-17 (lead interpretation): the reserve is a cap.":"Confirm LR-S42-17",
"LR-S42-18 (lead interpretation): the cache is per tenant.":"Confirm LR-S42-18 (Recommended)",
"LR-S42-19 (lead interpretation): the export is nightly.":"Confirm LR-S42-190 (Recommended)",
"LR-S42-20 (lead interpretation): a router is derived.":"How is there still no router derived? Absolutely unacceptable that you refuse to figure this out.",
"LR-S42-21 (lead interpretation): both chains run.":"Confirm LR-S42-21\nbut only on Matic",
"LR-S42-22 (lead interpretation): the pool is capped.":"Reword LR-S42-22",
"LR-S42-23 (lead interpretation): the limit follows LR-S42-230.":"Confirm LR-S42-23",
"LR-S42-24 (lead interpretation): LR-S42-24 caps the pool (HARD_BLOCK S42-LR-S42-24-POOL).":"Confirm LR-S42-24",
"LR-S42-25: is the pool capped?":"Confirm LR-S42-25"}}}'
  O_P2='{"tool_name":"AskUserQuestion","session_id":"s1","tool_use_id":"t2","tool_response":{"answers":{
"LR-S42-17 (lead interpretation): the reserve is a cap.":"Strike LR-S42-17"}}}'
  # The hook runs in process (aac_main) into OW, the world the derivation and arm (p) read. Both payloads exit 0 with no
  # output, one CLI outcome, so one cli cell: o-hook-1 starts the program on the first payload in a second world OWC and
  # is compared with the in-process call (stdout, stderr, exit, and the history it wrote, its timestamps masked).
  OWC="$PROBE/oc"; mkdir -p "$OWC/_bmad-output" || { echo "FIXTURE ERROR: cannot create $OWC" >&2; exit 2; }
  printf '%s' "$O_P1" | CLAUDE_PROJECT_DIR="$OW" rs_ip "$O_HOOK" aac_main > "$RSD/o-hook-1.ip.out" 2> "$RSD/o-hook-1.ip.err"; echo "$?" > "$RSD/o-hook-1.ip.rc"
  printf '%s' "$O_P1" | FXCELL=o-hook-1 CLAUDE_PROJECT_DIR="$OWC" bash "$O_HOOK" > "$RSD/o-hook-1.cl.out" 2> "$RSD/o-hook-1.cl.err"; echo "$?" > "$RSD/o-hook-1.cl.rc"
  o_mask() { sed -E 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z/<TS>/g' "$1"; }
  o_mask "$OW/_bmad-output/operator-answers-history.md" > "$RSD/o-hook-1.ip.hist" 2>/dev/null
  o_mask "$OWC/_bmad-output/operator-answers-history.md" > "$RSD/o-hook-1.cl.hist" 2>/dev/null
  if [ -s "$RSD/o-hook-1.ip.hist" ] && cmp -s "$RSD/o-hook-1.ip.hist" "$RSD/o-hook-1.cl.hist" \
     && cmp -s "$RSD/o-hook-1.ip.out" "$RSD/o-hook-1.cl.out" && cmp -s "$RSD/o-hook-1.ip.err" "$RSD/o-hook-1.cl.err" \
     && cmp -s "$RSD/o-hook-1.ip.rc" "$RSD/o-hook-1.cl.rc" && [ "$(cat "$RSD/o-hook-1.cl.rc")" = 0 ]; then
    ok "cli-o-hook-1: the program and aac_main agree byte for byte (stdout, stderr, exit 0, the non-empty history written)"
  else
    bad "cli-o-hook-1: the program and aac_main differ (rc ip=$(cat "$RSD/o-hook-1.ip.rc") cl=$(cat "$RSD/o-hook-1.cl.rc"), history $(wc -c < "$RSD/o-hook-1.ip.hist")/$(wc -c < "$RSD/o-hook-1.cl.hist") bytes)"
  fi
  printf '%s' "$O_P2" | CLAUDE_PROJECT_DIR="$OW" rs_ip "$O_HOOK" aac_main
  O_H="$OW/_bmad-output/operator-answers-history.md"
  o_rec="$(grep -c '^## ' "$O_H" 2>/dev/null)" || o_rec=0
  o_states() { # <awk program> -> "10=<state> 11=<state> ..." over the hook-written history
    local p="$1" i s=""
    for i in 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25; do s="$s $i=$(awk -v id="LR-S42-$i" "$p" "$O_H" 2>/dev/null)"; done
    printf '%s' "${s# }"
  }
  o_cell() { # <states> <ids...> -> the states of those ids only
    local st="$1" i w r=""; shift
    for i in "$@"; do for w in $st; do case "$w" in "$i="*) r="$r $w" ;; esac; done; done
    printf '%s' "${r# }"
  }
  o_want() { o_cell "$O_WANT" "$@"; }
  if [ "$o_rec" -ne 16 ]; then
    bad "(o) the capture hook wrote $o_rec record(s), want 16 (one per question/answer pair) -- the seed is not the producer's"
  else
    O_BASE="$(o_states "$O_PROG")"
    o_check() { # <cell> <ids...>
      local nm="$1"; shift
      if [ "$(o_cell "$O_BASE" "$@")" = "$(o_want "$@")" ]; then ok "$nm: §3's derivation reads $(o_want "$@") over the hook-written history"
      else bad "$nm: §3's derivation reads '$(o_cell "$O_BASE" "$@")', want $(o_want "$@")"; fi
    }
    o_check o-confirm 10
    o_check o-strike 11
    o_check o-parent 12
    o_check o-digit 13
    o_check o-two 14 15
    o_check o-body 16
    o_check o-newest 17
    o_check o-badged 18
    o_check o-badge-digit 19
    o_check o-freetext 20
    o_check o-confirm-tail 21
    o_check o-reword-exact 22
    o_check o-self-prefix 23
    o_check o-self-repeat 24
    o_check o-unlabelled 25
  fi
fi

# --- (p) requirements-bookkeeping.sh --precheck class QUOTE, over the history arm (o)'s capture hook wrote ---
# Two worlds, one --precheck run each, sharing that history and differing in ONE slot cite. The quotes are attached in
# graph s323's two shipped forms: `- LR-...: ... `_bmad-output/operator-answers-history.md:<L>` — "q"` and
# `"q" (`_bmad-output/operator-answers-history.md:<L>`)`. Line numbers are derived from the hook-written file.
# Near-miss world: LR-S42-18's answer cited at the LAST line of its entry (the line before the next `## `), LR-S42-21's
# two-line answer quoted split by `…`, LR-S42-22's answer quoted before its cite; want rc 0 and `PRECHECK clean`.
# Offender world: LR-S42-18's cite moved one line down, onto the next entry's heading, whose entry does not hold the
# quote (the file still does); want rc 1 and exactly ONE QUOTE line, naming that cite, so the split and the
# quote-before-cite cites were judged in a run where the block demonstrably fired and stayed quiet.
P_RB=""
for cand in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  [ -f "$cand/requirements-bookkeeping.sh" ] && [ -f "$cand/validate-artifact-derivations.sh" ] && { P_RB="$cand/requirements-bookkeeping.sh"; break; }
done
if [ -z "$P_RB" ]; then
  bad "(p) requirements-bookkeeping.sh is not installed under $ROOT -- the arm has no subject"
elif [ "${o_rec:-0}" -ne 16 ]; then
  bad "(p) arm (o)'s hook-written history is absent -- the arm has no producer-seeded history"
else
  echo "HERMETIC-CONSUMED core/scripts/requirements-bookkeeping.sh"
  p_ln() { grep -nxF -- "$1" "$O_H" | head -1 | cut -d: -f1; }
  P18="$(p_ln 'Confirm LR-S42-18 (Recommended)')"; P21="$(p_ln 'Confirm LR-S42-21')"; P22="$(p_ln 'Reword LR-S42-22')"
  P18N="$(awk -v a="${P18:-0}" 'NR > a && /^## / {print NR; exit}' "$O_H")"
  if [ -z "$P18" ] || [ -z "$P21" ] || [ -z "$P22" ] || [ -z "$P18N" ] || ! grep -qxF 'but only on Matic' "$O_H"; then
    echo "FIXTURE BROKEN: (p) the hook-written history lacks an answer line the worlds cite (18=$P18 next=$P18N 21=$P21 22=$P22)" >&2; exit 2
  fi
  P18E=$((P18N - 1)); P_CITE='_bmad-output/operator-answers-history.md'
  # ANSWERED (graph s324's pre-party shape): the PRD carries decision headings, the slot the answer-minted bullets.
  # D-5's heading is ANSWERED in the near world and open in the offender world (the one ANSWERED line there); D-2 is
  # open in both and named only as D-20 and CD-2 (word bounds); D-26 is named by a bullet but is no heading. The
  # sprint-qualified grammar (graph s325's `D-S325-<n>`): D-S42-6 follows D-5's marker; D-S9-1 is open in both and
  # named only as D-S9-12 (an id followed by a digit is another id).
  p_world() { # <dir> <LR-S42-18 cite line> <D-5 heading marker> [<extra slot bullet>]
    mkdir -p "$1/_bmad-output/planning-artifacts/s42" || { echo "FIXTURE ERROR: cannot create $1" >&2; exit 2; }
    cp "$O_H" "$1/$P_CITE"
    printf '%s\n' '# PRD' '' 'Sprint 42 carries no locked bullet here.' '' \
      '- **D-2 (LR-S42-21) — Which rows the select reads.** Question: organic rows only?' \
      "- **D-5 (LR-S42-22) — Which keys move.$3** Question: migrate all seven keys?" \
      "- **D-S42-6 — Which chain pays.$3** Question: Matic only?" \
      '- **D-S9-1 — Which reserve holds.** Question: keep it?' > "$1/_bmad-output/planning-artifacts/prd.md"
    printf '%s\n' '<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->' \
      "- LR-S42-18 (lead interpretation): the cache is per tenant. Operator answer, \`$P_CITE:$2\` — \"Confirm LR-S42-18 (Recommended)\"." \
      "- LR-S42-21 (lead interpretation): both chains run. Operator answer, \`$P_CITE:$P21\` — \"Confirm LR-S42-21 … but only on Matic\"." \
      "- LR-S42-22 (lead interpretation): the pool is capped. Operator answered \"Reword LR-S42-22\" (\`$P_CITE:$P22\`)." \
      '<!-- END LOCKED_REQUIREMENTS -->' > "$1/_bmad-output/planning-artifacts/s42/locked-requirements.md"
    # ATTRIB (uncited attributions): the requests record is seeded by hand here -- the match is by content, so only the
    # words matter -- holding one phrase that is in NEITHER the answers history nor the slot's cites.
    printf '%s\n' '## 2026-01-01T00:00:00Z' '' 'please keep the retry budget at three attempts' > "$1/_bmad-output/operator-requests-history.md"
    if [ -n "${4:-}" ]; then printf '%s\n' "$4" >> "$1/_bmad-output/planning-artifacts/s42/locked-requirements.md"
    else
      printf '%s\n' '- LR-S42-26 (lead interpretation): retries. Operator typed "keep the retry budget at three attempts".' \
        '- LR-S42-27 (lead interpretation): reserve. Operator answer: "Confirm LR-S42-23".' \
        '- LR-S42-28 (lead interpretation): note. A lead remark "zz unrecorded aside" with no attribution.' >> "$1/_bmad-output/planning-artifacts/s42/locked-requirements.md"
    fi
    printf '%s\n' '- LR-S42-30 (item 3, D-5 key migration): operator answer, migrate all seven keys.' \
      '- LR-S42-31 (D-20 follow-up): the CD-2 select filters organic rows.' \
      '- LR-S42-32 (item 3, D-26 reach): operator answer, keep the reserve.' \
      '- LR-S42-33 (item 4, D-S42-6 payer): operator answer, Matic only.' \
      '- LR-S42-34 (D-S9-12 follow-up): the reserve is kept.' >> "$1/_bmad-output/planning-artifacts/s42/locked-requirements.md"
  }
  p_world "$PROBE/p-near" "$P18E" ' ANSWERED: migrate all seven.'
  p_world "$PROBE/p-off" "$P18N" '' '- LR-S42-29 (lead interpretation): cap. Operator answer: "zz never recorded phrase".'
  AI_DLC_PROJECT_ROOT="$PROBE/p-near" rs_pair p-quote-near "$P_RB" rbk_main --precheck 42; p_out="$RS_OUT"; p_rc="$RS_RC"
  if [ "$p_rc" -eq 0 ] && grep -qxF 'PRECHECK clean' <<<"$p_out" && ! grep -q '^PRECHECK QUOTE\|^PRECHECK ATTRIB\|^PRECHECK ANSWERED' <<<"$p_out"; then
    ok "(p) QUOTE near-miss: an entry-end cite, a split quote and a quote-before-cite, each on its own entry, read PRECHECK clean; ATTRIB near-misses (requests-history-only quote, answers-history quote, unattributed quote) too; ANSWERED near-misses (D-5 and D-S42-6 headings ANSWERED, open D-2 named only as D-20 and CD-2, open D-S9-1 named only as D-S9-12, foreign D-26) too"
  else bad "(p) QUOTE near-miss: want rc 0 and PRECHECK clean with no QUOTE line; got rc $p_rc: $(tr '\n' ' ' <<<"$p_out")"; fi
  AI_DLC_PROJECT_ROOT="$PROBE/p-off" rs_pair p-quote-off "$P_RB" rbk_main --precheck 42; p_out="$RS_OUT"; p_rc="$RS_RC"
  p_want="PRECHECK QUOTE _bmad-output/planning-artifacts/s42/locked-requirements.md:2 \"Confirm LR-S42-18 (Recommended)\" is not in the operator-answers-history.md entry holding :$P18N"
  p_nq="$(grep -c '^PRECHECK QUOTE' <<<"$p_out")" || p_nq=0
  if [ "$p_rc" -eq 1 ] && grep -qxF -- "$p_want" <<<"$p_out" && [ "$p_nq" -eq 1 ]; then
    ok "(p) QUOTE offender: the cite moved onto the next entry's heading is reported, and only it"
  else bad "(p) QUOTE offender: want rc 1 and exactly '$p_want'; got rc $p_rc, $p_nq QUOTE line(s): $(tr '\n' ' ' <<<"$p_out")"; fi
  p_wa="PRECHECK ATTRIB _bmad-output/planning-artifacts/s42/locked-requirements.md:6 \"zz never recorded phrase\" is attributed to the operator and is in neither operator-answers-history.md nor operator-requests-history.md"
  p_na="$(grep -c '^PRECHECK ATTRIB' <<<"$p_out")" || p_na=0
  if grep -qxF -- "$p_wa" <<<"$p_out" && [ "$p_na" -eq 1 ]; then
    ok "(p) ATTRIB offender: an uncited operator-answer quote in neither record is reported, and only it"
  else bad "(p) ATTRIB offender: want exactly '$p_wa'; got $p_na ATTRIB line(s): $(tr '\n' ' ' <<<"$p_out")"; fi
  p_wn="PRECHECK ANSWERED _bmad-output/planning-artifacts/prd.md:6 D-5 is named by LR-S42-30 (_bmad-output/planning-artifacts/s42/locked-requirements.md:7) and its heading carries no ANSWERED"
  p_wq="PRECHECK ANSWERED _bmad-output/planning-artifacts/prd.md:7 D-S42-6 is named by LR-S42-33 (_bmad-output/planning-artifacts/s42/locked-requirements.md:10) and its heading carries no ANSWERED"
  p_nn="$(grep -c '^PRECHECK ANSWERED' <<<"$p_out")" || p_nn=0
  if grep -qxF -- "$p_wn" <<<"$p_out" && grep -qxF -- "$p_wq" <<<"$p_out" && [ "$p_nn" -eq 2 ]; then
    ok "(p) ANSWERED offender: open D-5 and D-S42-6 headings whose ids LR bullets name are reported, and only they (D-S9-1, named only as D-S9-12, is not)"
  else bad "(p) ANSWERED offender: want exactly '$p_wn' and '$p_wq'; got $p_nn ANSWERED line(s): $(tr '\n' ' ' <<<"$p_out")"; fi
fi


echo
report_end requirements-step
