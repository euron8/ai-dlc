#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/preamble.sh"
# spec-shape-lint -- validate-spec-shape.sh (enforcement-map 29a), the SHAPE half of Check 29, holds each arm to a
# seeded offender and a seeded near-miss one property apart, and each exit of the gate form to its own world.
#
# Usage: run.sh        Exit: 0 = every assertion holds, 1 = a regression, 2 = fixture broken.
#
# THE STATES, one subject run each (in process: the subject is sourced once and vss_main runs in a subshell):
#   fa  file form, exit 1: S1 (CAP-1 has an empty intent) and S4 (CAP-3 defined twice). Near-misses: CAP-2's
#       labelled `success (<label>)` field is a success field; CAP-3a is not CAP-3; `- **CAP-2 calls ...**` opens
#       no block, so CAP-2 is defined once; a one-bullet Non-goals is not an S3 finding.
#   fb  file form, exit 1: S2 on a `BEFORE ...` bullet, a pointer bullet and a `**WHEN** ...` bullet (a bold label
#       is stripped only with a colon). Near-misses: a backticked EARS bullet, a `**edge case:** WHEN ...` bullet, an
#       EARS bullet hard-wrapped so SHALL sits on the continuation line, and one with nested non-SHALL items.
#       Fence length: a 3-backtick line inside a 4-backtick fence leaves the fenced `- **CAP-8**` masked; a
#       4-backtick run closes a 3-backtick fence, so CAP-6's bullet after it reads S2.
#   fc  file form, exit 1: S3 on a Non-goals section holding prose and no bullet.
#   fd  file form, exit 2: no `## Capabilities` heading (a `## Capability list` heading is not it).
#   fn  file form, exit 2: a `## Capabilities` heading with no CAP block under it.
#   g9  gate form, exit 0: one SPEC under specs/s9/; S5 WARNs once for a line pair repeating two sentences, naming
#       both lines, and stays quiet on two paragraphs whose hard-wrapped first lines repeat but whose unwrapped
#       sentences differ.
#   g7  gate form, exit 2: specs/s7/ holds two SPECs.
#   g8o gate form, exit 3: specs/s8/ absent at an opening planning step (NOT-YET-AUTHORED).
#   g8l gate form, exit 1: specs/s8/ absent at a later step; the line names bmad-spec.
# Each exit class (0, 1, 2, 3) also runs once as a PROGRAM (cells.decl), compared byte for byte with its state.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
V=""
for c in "$HERE/../../scripts/validate-spec-shape.sh" "$HERE/../../../scripts/ai-dlc/validate-spec-shape.sh"; do
  [ -f "$c" ] && { V="$c"; break; }
done
# The subject ships with this fixture; its absence is never a pass.
[ -n "$V" ] || { echo "FIXTURE BROKEN: cannot locate validate-spec-shape.sh in either layout -- an absent subject is not a clean one" >&2; exit 2; }
V="$(cd "$(dirname "$V")" && pwd)/$(basename "$V")"
echo "HERMETIC-CONSUMED $V"
command -v python3 >/dev/null 2>&1 || { echo "FIXTURE BROKEN: python3 not on PATH" >&2; exit 2; }

# The route table the gate form classifies opening steps by, in either layout.
RT=""
for c in "$HERE/../../skills/ai-dlc/steps/route-fresh-start.md" "$HERE/../../../.claude/skills/ai-dlc/steps/route-fresh-start.md"; do
  [ -f "$c" ] && { RT="$c"; break; }
done
[ -n "$RT" ] || { echo "FIXTURE BROKEN: cannot locate route-fresh-start.md in either layout" >&2; exit 2; }
OPENING=carry-over-evaluation.md
LATER=architecture.md
grep -qF "\`$OPENING\`" "$RT" || { echo "FIXTURE BROKEN: $RT names no \`$OPENING\`; pick the opening step this fixture drives anew" >&2; exit 2; }

WORK="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/report.sh"
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"

# The subject is new with this fixture, so there is no pre-wrap shape to SKIP: both halves of the wrap are required.
grep -qxF 'vss_main() {' "$V"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$V"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $V" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$V lacks the in-process wrap (vss_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end spec-shape-lint
fi
fx_inproc "$V"
. "$V" || { echo "FIXTURE BROKEN: sourcing $V failed" >&2; exit 2; }
declare -F vss_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $V defined no vss_main" >&2; exit 2; }

O="$WORK/out"; mkdir -p "$O"
ip() { # <state> <args...> -> $O/<state>.{out,err,rc}; one fx_inproc pass
  local id="$1"; shift
  ( fx_inproc "$V" && vss_main "$@" ) > "$O/$id.out" 2> "$O/$id.err"; echo "$?" > "$O/$id.rc"
}
cli() { # <cell-id> <state> <args...>: the same input as a program start, byte for byte against <state>
  local id="$1" st="$2"; shift 2
  FXCELL="$id" bash "$V" "$@" > "$O/$id.out" 2> "$O/$id.err"; echo "$?" > "$O/$id.rc"
  cmp -s "$O/$st.out" "$O/$id.out" && cmp -s "$O/$st.err" "$O/$id.err" && cmp -s "$O/$st.rc" "$O/$id.rc"
}
rc() { cat "$O/$1.rc"; }
all() { cat "$O/$1.out" "$O/$1.err"; }
n_of() { local n; n="$(all "$1" | grep -cF -- "$2")" || n=0; printf '%s' "$n"; }
lno() { awk -v s="$2" 'index($0, s) { print NR; exit }' "$1"; }
show() { printf 'rc=%s out=[%s]' "$(rc "$1")" "$(all "$1")"; }

# --- the seeds ------------------------------------------------------------------------------------------------------
F="$WORK/files"; mkdir -p "$F"
cat > "$F/a.md" <<'EOF'
# SPEC: S1 and S4

## Capabilities

- **CAP-1** Venue resolution
  - **intent:**
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.
- **CAP-2** Sweep bound
  - **intent:** bound the sweep.
  - **success (happy path):**
    - WHILE a position is immature, THE sweeper SHALL NOT act.
- **CAP-2 calls the sweeper** once per cycle.
- **CAP-3** Ledger
  - **intent:** keep the ledger.
  - **success:** WHEN a fill lands, THE ledger SHALL record it.
- **CAP-3a** Ledger detail
  - **intent:** detail the ledger.
  - **success:** IF a fill is partial, THE ledger SHALL mark it.
- **CAP-3** Ledger restated
  - **intent:** keep the ledger again.
  - **success:** WHEN a fill lands twice, THE ledger SHALL reject the second.

```md
- **CAP-3** Ledger fenced restatement
```

## Non-goals

```sh
# a shell comment, not a heading
```

- Cross-venue netting.
EOF
cat > "$F/b.md" <<'EOF'
# SPEC: S2

```md
## Capabilities
```

## Capabilities

- **CAP-1** Offenders
  - **intent:** hold the offenders.
  - **success:**
    - BEFORE a leg executes, THE router SHALL name the venue.
    - See CAP-2 for the venue rule.
    - **WHEN** a leg is cancelled, THE router SHALL release the venue.
- **CAP-2** Near-misses
  - **intent:** hold the near-misses.
  - **success:**
    - `WHEN a leg executes, THE router SHALL name the venue.`
    - **edge case:** WHEN a leg is cancelled, THE router SHALL release the venue.
    - WHEN a leg is retried after a timeout,
      THE router SHALL keep the venue it named first.
    - WHERE a fallback venue is configured, THE router SHALL use it in order:
      - the primary venue first
      - the fallback venue second

~~~sh
# a column-0 shell comment between blocks
- **CAP-7** a fenced opener opens no block
~~~

- **CAP-3** After the fence
  - **intent:** hold the block after the fence.
  - **success:**
    - AFTER a fence, THE linter SHALL still read this block.
- **CAP-4** Fenced field line
  - **intent:** hold a fenced success label.
```text
  - **success:**
```
    - BEFORE a fenced label, THE router SHALL read this as intent text.
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.
- **CAP-5** Fenced bullet line
  - **intent:** hold a fenced bullet.
  - **success:**
```text
    - BEFORE a fenced bullet, THE router SHALL add no success item.
```
    - WHEN a leg executes, THE router SHALL name the venue.
- **CAP-6** Longer fences
  - **intent:** hold a fence closed only by a run as long as its opener.
  - **success:**
    - WHEN a fence is longer than a run inside it, THE linter SHALL mask that run.

````text
```
- **CAP-8** a shorter run inside a longer fence closes nothing
````

```text
a shorter opener closed by a longer run
````
    - BEFORE a longer closer, THE linter SHALL read this bullet.

## Non-goals

- Cross-venue netting.
EOF
cat > "$F/c.md" <<'EOF'
# SPEC: S3

## Capabilities

- **CAP-1** Venue resolution
  - **intent:** resolve the venue.
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.

## Non-goals

None stated for this sprint.

## Sources

- the brief.
EOF
cat > "$F/d.md" <<'EOF'
# SPEC: no Capabilities heading

## Capability list

- **CAP-1** Venue resolution
  - **intent:** resolve the venue.
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.

## Non-goals

- Cross-venue netting.
EOF
cat > "$F/n.md" <<'EOF'
# SPEC: a Capabilities heading with no capability block

## Capabilities

- (none yet)
- **CAP-1 calls the router** once per leg.

## Non-goals

- Cross-venue netting.
EOF
cat > "$F/e.md" <<'EOF'
# SPEC: S5

## Capabilities

- **CAP-1** Venue resolution
  - **intent:** resolve the venue for every leg.
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.
  - **rule:** Every leg names exactly one venue before the router sends it. Every venue is checked against the allow list before its first use.
- **CAP-2** Sweep bound
  - **intent:** bound the sweep.
  - **success:**
    - WHILE a position is immature, THE sweeper SHALL NOT act.
  - **rule:** Every leg names exactly one venue before the router sends it. Every venue is checked against the allow list before its first use.

## Notes

The sweeper reads the whole ledger once per cycle and then
stops at the first immature position it meets.

The sweeper reads the whole ledger once per cycle and then
records every mature position it passes on the way.

## Non-goals

- Cross-venue netting.
EOF

cat > "$F/u.md" <<'EOF'
# SPEC: an unclosed fence

## Capabilities

- **CAP-1** Venue resolution
  - **intent:** resolve the venue.
  - **success:**
    - WHEN a leg executes, THE router SHALL name the venue.

```sh
# this fence never closes
- **CAP-2** Swallowed

## Non-goals

- Cross-venue netting.
EOF

# The gate world: a root with the skill directory gate_run.py's find_skill_dir requires and the real route table.
W="$WORK/root"
mkdir -p "$W/core/skills/ai-dlc/gates" "$W/core/skills/ai-dlc/steps" "$W/_bmad-output/specs/s9/kernel" \
  "$W/_bmad-output/specs/s7/a" "$W/_bmad-output/specs/s7/b"
cp "$RT" "$W/core/skills/ai-dlc/steps/route-fresh-start.md"
echo "HERMETIC-CONSUMED $RT"
cp "$F/e.md" "$W/_bmad-output/specs/s9/kernel/SPEC.md"
cp "$F/e.md" "$W/_bmad-output/specs/s7/a/SPEC.md"
cp "$F/e.md" "$W/_bmad-output/specs/s7/b/SPEC.md"
export AI_DLC_PROJECT_ROOT="$W"

echo "spec-shape-lint:"

# --- one in-process run per state -----------------------------------------------------------------------------------
ip fa "$F/a.md"
ip fb "$F/b.md"
ip fc "$F/c.md"
ip fd "$F/d.md"
ip fu "$F/u.md"
ip fn "$F/n.md"
ip g9 --sprint 9 --gate-step "$OPENING"
ip g7 --sprint 7 --gate-step "$LATER"
ip g8o --sprint 8 --gate-step "$OPENING"
ip g8l --sprint 8 --gate-step "$LATER"

# fa: S1 and S4, with their near-misses.
a1="$(lno "$F/a.md" '- **CAP-1** Venue')"; a3b="$(lno "$F/a.md" '- **CAP-3** Ledger restated')"; a3="$(lno "$F/a.md" '- **CAP-3** Ledger')"
if [ "$(rc fa)" = 1 ] && [ "$(n_of fa "$F/a.md:$a1 S1 CAP-1 no non-empty intent")" = 1 ] && [ "$(n_of fa ' S1 ')" = 1 ]; then
  ok "S1 fires on CAP-1's empty intent, and only there: CAP-2's labelled success field counts as a success"
else bad "S1: want exit 1 and exactly one S1 line, on CAP-1 at line $a1 ($(show fa))"; fi
if [ "$(n_of fa "$F/a.md:$a3b S4 CAP-3 defined twice (first at line $a3)")" = 1 ] && [ "$(n_of fa ' S4 ')" = 1 ]; then
  ok "S4 fires on the second CAP-3 only: CAP-3a is not CAP-3, '- **CAP-2 calls ...**' opens no block, and a fenced '- **CAP-3**' restatement is no third definition"
else bad "S4: want exactly one S4 line, CAP-3 at line $a3b naming line $a3 ($(show fa))"; fi
if [ "$(n_of fa ' S3 ')" = 0 ] && [ "$(n_of fa "FAIL: validate-spec-shape: 2 finding(s) in $F/a.md")" = 1 ]; then
  ok "S3 near-miss: a Non-goals with a fenced '#' line before its bullet is no finding, and the count line reads exactly the two findings (a fenced CAP-3 restatement adds none)"
else bad "fa: want no S3 line and '2 finding(s)' ($(show fa))"; fi

# fb: S2 on its two offenders and none of its three near-misses.
b1="$(lno "$F/b.md" 'BEFORE a leg')"; b2="$(lno "$F/b.md" 'See CAP-2')"; b3="$(lno "$F/b.md" '**WHEN** a leg')"
if [ "$(rc fb)" = 1 ] && [ "$(n_of fb "$F/b.md:$b1 S2 CAP-1 ")" = 1 ] && [ "$(n_of fb "$F/b.md:$b2 S2 CAP-1 ")" = 1 ] \
   && [ "$(n_of fb ' S2 CAP-2 ')" = 0 ]; then
  ok "S2 fires on the BEFORE bullet and the pointer bullet, and not on the backticked, wrapped or nested EARS bullets"
else bad "S2: want exit 1 and S2 lines at lines $b1 and $b2, none on CAP-2 ($(show fb))"; fi
if [ "$(n_of fb "$F/b.md:$b3 S2 CAP-1 ")" = 1 ] && [ "$(n_of fb ' S2 ')" = 5 ] \
   && [ "$(n_of fb 'FAIL: validate-spec-shape: 5 finding(s)')" = 1 ]; then
  ok "S2 strips a bold label only with a colon: '**WHEN** ...' fails and '**edge case:** WHEN ... SHALL' passes"
else bad "S2 bold label: want an S2 line at line $b3 and exactly five S2 lines ($(show fb))"; fi

# fc: S3.
c1="$(lno "$F/c.md" '## Non-goals')"
if [ "$(rc fc)" = 1 ] && [ "$(n_of fc "$F/c.md:$c1 S3 - '## Non-goals' holds no bullet")" = 1 ] && [ "$(n_of fc ' S3 ')" = 1 ] \
   && [ "$(n_of fc 'FAIL: validate-spec-shape: 1 finding(s)')" = 1 ]; then
  ok "S3 fires on a Non-goals section holding prose and no bullet, and nothing else fires"
else bad "S3: want exit 1 and exactly one S3 line at line $c1 ($(show fc))"; fi

# fb: a fenced '#' line (tilde fence, column 0) between blocks does not end CAP-2: CAP-3 after it is still linted.
b4="$(lno "$F/b.md" 'AFTER a fence')"
if [ "$(n_of fb "$F/b.md:$b4 S2 CAP-3 ")" = 1 ]; then
  ok "a fenced '#' line between blocks ends no block: the offender in the CAP-3 block after it reads S2"
else bad "fence mask: want an S2 line on CAP-3 at line $b4 ($(show fb))"; fi
# fb: a fenced '## Capabilities', a fenced '- **CAP-7**' opener, a fenced success label and a fenced bullet each change nothing.
if [ "$(n_of fb ' S1 ')" = 0 ] && [ "$(n_of fb ' S2 CAP-4 ')" = 0 ] && [ "$(n_of fb ' S2 CAP-5 ')" = 0 ] && [ "$(n_of fb ' S2 CAP-7 ')" = 0 ] \
   && [ "$(n_of fb "$F/b.md:$b1 S2 CAP-1 ")" = 1 ]; then
  ok "fence mask: a fenced Capabilities heading, CAP opener, success label and bullet read as text (no S1, no S2 on CAP-4, CAP-5 or CAP-7)"
else bad "fence mask: want no S1 and no S2 on CAP-4, CAP-5, CAP-7 ($(show fb))"; fi
# fb: a fence closes only on a run at least as long as its opener. Offender: a 3-backtick line inside a 4-backtick
# fence closes nothing, so the fenced '- **CAP-8**' after it opens no block. Near-miss: a 4-backtick run closes a
# 3-backtick fence, so the success bullet after it is read (S2 on CAP-6).
b6="$(lno "$F/b.md" 'BEFORE a longer closer')"
if [ "$(n_of fb ' CAP-8 ')" = 0 ] && [ "$(n_of fb "$F/b.md:$b6 S2 CAP-6 ")" = 1 ] && [ "$(rc fb)" = 1 ]; then
  ok "fence length: a shorter run inside a longer fence leaves '- **CAP-8**' masked, and a longer run closes a shorter fence so the CAP-6 bullet at line $b6 reads S2"
else bad "fence length: want no CAP-8 line and an S2 line on CAP-6 at line $b6 ($(show fb))"; fi

# fu: refusal, a fence never closed.
u1="$(lno "$F/u.md" '```sh')"
if [ "$(rc fu)" = 2 ] && [ "$(n_of fu "ERROR: validate-spec-shape: $F/u.md: the code fence opened at line $u1 is never closed")" = 1 ] \
   && [ "$(n_of fu 'FAIL')" = 0 ]; then
  ok "exit 2 on a fence still open at the end of the file, naming its opening line"
else bad "unclosed fence: want exit 2 naming line $u1 ($(show fu))"; fi

# fd: refusal, no Capabilities heading.
if [ "$(rc fd)" = 2 ] && [ "$(n_of fd "ERROR: validate-spec-shape: $F/d.md has no '## Capabilities' heading")" = 1 ]; then
  ok "exit 2 on a file with no '## Capabilities' heading (a '## Capability list' heading is not it)"
else bad "no-Capabilities: want exit 2 naming the heading ($(show fd))"; fi

# fn: refusal, a Capabilities heading with no CAP block under it (a lint that checked nothing must not pass).
if [ "$(rc fn)" = 2 ] && [ "$(n_of fn "ERROR: validate-spec-shape: $F/n.md has no '- **CAP-<n>**' block under '## Capabilities'")" = 1 ] \
   && [ "$(n_of fn 'OK: ')" = 0 ]; then
  ok "exit 2 on a '## Capabilities' heading with no CAP block under it ('- **CAP-1 calls ...**' opens none)"
else bad "no CAP block: want exit 2 naming the missing block ($(show fn))"; fi

# g9: the gate form resolves its one SPEC; S5 WARNs once and leaves exit 0.
S9="$W/_bmad-output/specs/s9/kernel/SPEC.md"
e1="$(lno "$F/e.md" '  - **rule:**')"; e2="$(awk 'index($0, "  - **rule:**") { n = NR } END { print n }' "$F/e.md")"
if [ "$(rc g9)" = 0 ] && [ "$(n_of g9 "OK: validate-spec-shape: $S9: 2 capability block(s), 2 success bullet(s), 1 WARN")" = 1 ] \
   && [ "$(n_of g9 "$S9:$e2 S5 CAP-2 WARN sentence also at line $e1:")" = 1 ] && [ "$(n_of g9 ' S5 ')" = 1 ]; then
  ok "S5 WARNs once per line pair, naming both lines ($e2 and $e1), though the pair repeats two sentences; exit 0; no WARN on the hard-wrapped repeated fragment"
else bad "S5 / gate exit 0: want exit 0, the OK line naming $S9 and exactly one S5 WARN ($(show g9))"; fi
if [ "$(n_of g9 'EXAMINED NOTHING')" = 0 ] && [ "$(n_of g9 'SKIPPED-PRE-ADOPTION')" = 0 ] && [ "$(n_of g9 'OK: ')" = 1 ]; then
  ok "exit 0 prints neither EXAMINED NOTHING nor SKIPPED-PRE-ADOPTION, which gate_run.py reads as an undeclared skip"
else bad "gate exit 0 printed a skip token ($(show g9))"; fi

# g7: two SPECs refused.
if [ "$(rc g7)" = 2 ] && [ "$(n_of g7 "ERROR: $W/_bmad-output/specs/s7/ holds 2 */SPEC.md files; the gate form requires exactly one.")" = 1 ]; then
  ok "exit 2 on a gate-form sprint holding two SPECs, naming the absolute specs directory"
else bad "two SPECs: want exit 2 naming $W/_bmad-output/specs/s7/ ($(show g7))"; fi

# g8o / g8l: specs/s8/ absent, one step property apart.
if [ "$(rc g8o)" = 3 ] && [ "$(n_of g8o "NOT-YET-AUTHORED: $W/_bmad-output/specs/s8/ is not owed at the opening planning gate ($OPENING)")" = 1 ] \
   && [ "$(n_of g8o 'FAIL')" = 0 ]; then
  ok "exit 3 NOT-YET-AUTHORED with no specs directory at the opening step $OPENING"
else bad "opening step: want exit 3 NOT-YET-AUTHORED naming $W/_bmad-output/specs/s8/ ($(show g8o))"; fi
if [ "$(rc g8l)" = 1 ] && [ "$(n_of g8l "FAIL: $W/_bmad-output/specs/s8/ is absent at $LATER, which is not an opening planning step.")" = 1 ] \
   && [ "$(n_of g8l 'bmad-spec')" = 1 ] && [ "$(n_of g8l 'NOT-YET-AUTHORED')" = 0 ]; then
  ok "exit 1 with no specs directory at the later step $LATER, naming bmad-spec as the remedy"
else bad "later step: want exit 1 naming $W/_bmad-output/specs/s8/ and bmad-spec ($(show g8l))"; fi

# --- the cli cells: one program start per exit class, byte for byte against its in-process state -------------------
if cli cli-clean g9 --sprint 9 --gate-step "$OPENING" && [ "$(rc cli-clean)" = 0 ]; then
  ok "cli-clean: the program answers the gate-form clean sprint exactly as the in-process call does (exit 0)"
else bad "cli-clean: program and in-process differ ($(show cli-clean))"; fi
if cli cli-finding fa "$F/a.md" && [ "$(rc cli-finding)" = 1 ]; then
  ok "cli-finding: the program answers the S1/S4 file exactly as the in-process call does (exit 1)"
else bad "cli-finding: program and in-process differ ($(show cli-finding))"; fi
if cli cli-refuse fd "$F/d.md" && [ "$(rc cli-refuse)" = 2 ]; then
  ok "cli-refuse: the program refuses the no-Capabilities file exactly as the in-process call does (exit 2)"
else bad "cli-refuse: program and in-process differ ($(show cli-refuse))"; fi
if cli cli-nya g8o --sprint 8 --gate-step "$OPENING" && [ "$(rc cli-nya)" = 3 ]; then
  ok "cli-nya: the program answers NOT-YET-AUTHORED exactly as the in-process call does (exit 3)"
else bad "cli-nya: program and in-process differ ($(show cli-nya))"; fi

report_end spec-shape-lint 21
