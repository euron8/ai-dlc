#!/usr/bin/env bash
# core-script-boundary — assert the core validators are protected at edit time, and
# that the consumer's own scripts are not.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# THE DEFECT THIS EXISTS TO CATCH.
#
# ai-dlc-core-guard.sh derives its deny set from core-manifest.md and hand-lists
# nothing, which is right. But `scripts/*` was never IN the manifest, so the core
# validators -- the machinery every gate's teeth depend on -- were the one part of
# core a consumer could edit in place. Two of them had been, in the reference
# consumer, and neither edit was ever filed as a push candidate. An edited enforcer
# is a weakened gate: every check that cites it is only as good as the copy on disk.
#
# It could not simply be globbed in. `scripts/` is SHARED: the reference consumer's
# copy holds well over a hundred loose files, most of them theirs, and no prefix
# separates them -- ai-dlc ships `audit-rule-files.sh` while the consumer owns
# `audit-dormant-gates.sh`, `audit-main-since.sh` and `audit-rule-exercise.sh`. A
# `scripts/audit-*` glob denies the consumer's own files; that is the trap
# `hooks/*.sh` hit before v0.106.0 narrowed it to `hooks/ai-dlc-*.sh`.
#
# So v0.126.0 gave the core scripts a directory of their own and enumerated its
# contents, and v0.160.0 let the manifest claim the directory whole
# (`scripts/ai-dlc/*`) once the relocation had made that expressible.
#
# Assertions 2-4 are the half that matters: the boundary must be silent on
# everything that is not ours, including the names that collide. Assertion 8 pins
# the one behaviour the glob changed.

set -uo pipefail

# The pre-push gate inherits every AI_DLC_* tunable a consumer set in settings.json.
# A fixture that invokes a hook must scrub them, or a consumer who tunes one fails
# this fixture -- and blocks every push -- against a hook behaving correctly.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

GUARD="$ROOT/core/hooks/ai-dlc-core-guard.sh"
[ -f "$GUARD" ] || GUARD="$ROOT/.claude/hooks/ai-dlc-core-guard.sh"
[ -f "$GUARD" ] || { echo "FIXTURE ERROR: ai-dlc-core-guard.sh not found" >&2; exit 2; }
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq not on PATH" >&2; exit 2; }

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# IN PROCESS (BL-878). The subject is loaded once and every drive calls cwg_main through inproc_run. A CORE FIXTURE SHIPS AHEAD
# OF ITS SUBJECT, so the shape is checked before anything is loaded: a subject with neither half of the wrap (the
# `cwg_main() {` line, the column-0 source guard) predates it and SKIPs; exactly one half is a respelled subject this
# fixture cannot drive and FAILs; an unreadable one is a fixture error.
wrap_bit() { # wrap_bit <grep exit> -> 1 the line is there, 0 it is not; exit 2 on an unreadable subject
  [ "$1" -le 1 ] || { echo "FIXTURE ERROR: cannot read $GUARD (grep exit $1) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  printf '%s' $((1 - $1))
}
grep -qxF 'cwg_main() {' "$GUARD"; _wrap="$(wrap_bit $?)" || exit 2
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$GUARD"; _wrap="$_wrap$(wrap_bit $?)" || exit 2
case "$_wrap" in
  11) : ;;
  00) echo "SKIP: core-script-boundary: $GUARD predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;;
  *) bad "$GUARD carries one half of the in-process wrap (cwg_main line, column-0 source guard: $_wrap) -- a respelled subject this fixture cannot drive"
     report_end core-script-boundary ;;
esac
# Named only past the gate: a SKIP above names no `!` input, so on a consumer core/scripts/hermetic-run.sh excuses the inputs and
# records a PENDING row, not an ordinary pass.
[ -r "$(dirname "$GUARD")/ai-dlc-context-provenance.sh" ] && echo "HERMETIC-CONSUMED core/hooks/ai-dlc-context-provenance.sh"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-core-guard.sh"
# The load sources the subject in THIS shell: a top-level `exit` in it would end the fixture with nothing asserted.
trap 'echo "FIXTURE BROKEN: loading $GUARD ended the run" >&2; exit 2' EXIT
inproc_load "$GUARD" || { echo "FIXTURE BROKEN: inproc_load of $GUARD failed" >&2; exit 2; }
trap - EXIT

WORK="$(mktemp -d 2>/dev/null)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# THE PASS LEDGER. A drive sits in `$( )` and in pipelines, where its status is lost, so each pass clears $PASS_RC, writes
# its status there, and adds a `start` and an `end <want> <got>` row to $PASSES. inproc_run answers a refusal with 125 or 126
# and an EMPTY stdout, which would read as an allow or as silence; passes_ok refuses it.
PASS_RC="$WORK/pass.rc"; PASSES="$WORK/passes"; : > "$PASSES"
pass_start() { : > "$PASS_RC"; echo start >> "$PASSES"; }
pass_end() { echo "$2" > "$PASS_RC"; echo "end $1 $2" >> "$PASSES"; return "$2"; } # pass_end <want> <got>
pass_rc() { local r=""; read -r r < "$PASS_RC"; printf '%s' "${r:-none}"; }
passes_ok() { # -> 0 when at least one pass ran, every one that started ended, and each ended with the status it wanted
  PASS_WHY="$(awk '$1 == "start" { s++ } $1 == "end" { e++; if ($2 != $3) { b++; w = w " " $3 "(want " $2 ")" } }
    END { printf "%d started, %d ended, %d with another status%s", s, e, b, w; exit !(s > 0 && s == e && b == 0) }' "$PASSES")"
}

# A minimal layered consumer: the guard's activation gate needs all three.
mkdir -p "$WORK/.claude/skills/ai-dlc/overrides" \
         "$WORK/.claude/skills/ai-dlc/extensions" \
         "$WORK/scripts/ai-dlc" "$WORK/scripts/ai-dlc-local" || exit 2
: > "$WORK/.claude/.ai-dlc-version"

# The manifest the guard derives from. Deliberately a SMALL hand-written stand-in
# rather than a copy of the real one: this fixture tests the boundary mechanism, not
# the real file's contents. Two LITERAL script entries, which the shipped manifest no
# longer uses -- that is the point. Assertions 1-4 prove the guard consults the list;
# assertion 8 swaps in the shipped `scripts/ai-dlc/*` form and proves the two shapes
# reach opposite answers on the same path.
cat > "$WORK/.claude/skills/ai-dlc/core-manifest.md" <<'MANIFEST'
<!-- CORE_MANIFEST v1 -->
```yaml
core_manifest:
  - SKILL.md
  - steps/*.md
  - hooks/ai-dlc-*.sh
  - scripts/ai-dlc/verdict.sh
  - scripts/ai-dlc/audit-rule-files.sh
```
MANIFEST

# setup-sites.md must exist or the guard FAILS OPEN on every core file, by design:
# without the site manifest it cannot tell a declared /ai-dlc-setup config fill (a
# team-role model string, a deploy command) from a rulebook edit, and wedging setup
# is worse than missing one edit. A tree without it is not a tree this fixture can
# measure -- the first draft omitted it and every deny assertion read as allow.
mkdir -p "$WORK/.claude/skills/ai-dlc-update/reconcile" || exit 2
cat > "$WORK/.claude/skills/ai-dlc-update/reconcile/setup-sites.md" <<'SITES'
# Setup sites
No config regions are declared for this fixture, so every core edit routes to a
deny. Validators have no config region in the real file either.
SITES

# An ALLOW is the guard exiting 0 with NO output at all -- not a JSON document
# saying "allow". Piping straight into jq makes that indistinguishable from a
# crash, because jq on empty input prints nothing and the `// "allow"` default
# never runs. The first draft of this fixture did exactly that and reported all
# eleven assertions failing against a guard that was working.
# That is also why decision() reads the pass's status: an empty output is an allow only at exit 0.
payload() { printf '{"tool_name":"%s","tool_input":{"file_path":"%s/%s"}}' "$1" "$WORK" "$2"; }
drive() { # drive <stderr file>, the payload on stdin -> the guard's stdout; one in-process pass
  pass_start
  ( CLAUDE_PROJECT_DIR="$WORK" inproc_run "$GUARD" cwg_main ) 2> "$1"
  pass_end 0 "$?"
}
guard_out() { # guard_out <tool> <project-relative-path>
  payload "$1" "$2" | drive /dev/null
}

decision() { # decision <project-relative-path> [tool] -> deny | allow
  local out; out="$(guard_out "${2:-Edit}" "$1")"
  [ "$(pass_rc)" = 0 ] || { echo "exit-$(pass_rc)"; return; }
  [ -n "$out" ] || { echo allow; return; }
  printf '%s' "$out" | jq -r '.hookSpecificOutput.permissionDecision // "allow"'
}

expect() { # expect <want> <path> <label>
  local got; got="$(decision "$2")"
  [ "$got" = "$1" ] && ok "$3" || bad "$3 -- expected $1, got $got"
}

echo "core-script-boundary"

# --- 1. A core validator is refused --------------------------------------------
expect deny "scripts/ai-dlc/verdict.sh" "a core validator in scripts/ai-dlc/ is denied"

# --- 2. THE CONSUMER'S OWN SCRIPTS ARE NOT TOUCHED -----------------------------
# The half that decides whether this boundary is usable. A guard that also denies
# the consumer's tooling gets turned off, and takes the real protection with it.
expect allow "scripts/deploy.sh"            "a consumer script in scripts/ is allowed"
expect allow "scripts/ai-dlc-local/reset.sh" "a consumer script in scripts/ai-dlc-local/ is allowed"

# --- 3. A COLLIDING BASENAME IS STILL THE CONSUMER'S ---------------------------
# `audit-rule-files.sh` IS core. `audit-dormant-gates.sh` and `audit-rule-exercise.sh`
# are the reference consumer's, and share its prefix. Directory decides, never name.
expect deny  "scripts/ai-dlc/audit-rule-files.sh"  "core audit-rule-files.sh is denied"
expect allow "scripts/audit-rule-files.sh"         "the SAME basename outside scripts/ai-dlc/ is allowed"
expect allow "scripts/audit-dormant-gates.sh"      "a consumer script sharing the prefix is allowed"
expect allow "scripts/audit-rule-exercise.sh"      "  and another one"

# --- 4. THE MANIFEST IS THE AUTHORITY, NOT THE DIRECTORY NAME -------------------
# Under the LITERAL stub manifest above, a file in the core directory that the list
# does not name goes allow. This is the assertion that proves the guard is reading
# the manifest at all rather than pattern-matching the directory name -- without it,
# assertion 1's deny could come from anywhere. The shipped manifest reaches the
# opposite answer on this same path; assertion 8 asserts that.
expect allow "scripts/ai-dlc/not-in-manifest.sh" \
  "under a LITERAL manifest, a script in the core dir but absent from the list is NOT denied"

# --- 5. The deny message routes to the VALIDATOR arm ---------------------------
# The generic arm sends the reader to overrides/ or extensions/. Neither exists for
# machinery, so the generic text is actively wrong advice here -- it would send a
# consumer to build a shadow entry that nothing reads.
reason="$(guard_out Edit scripts/ai-dlc/verdict.sh | jq -r '.hookSpecificOutput.permissionDecisionReason')"
if grep -q 'CORE validator' <<<"$reason" \
   && grep -q 'ai-dlc-local' <<<"$reason"; then
  ok "the deny names it a validator and points consumer scripts at scripts/ai-dlc-local/"
else
  bad "the deny fell through to the generic overrides/extensions text -- wrong advice for machinery"
fi

# --- 6. Non-edit tools are still out of scope ----------------------------------
# apply.sh writes core through the shell on every pull. If the guard denied Bash it
# would wedge the update itself.
got="$(decision scripts/ai-dlc/verdict.sh Bash)"
[ "$got" = "allow" ] && ok "Bash is out of scope (the pull writes core through the shell)" \
                     || bad "Bash was denied ($got) -- /ai-dlc-update cannot write core"

# --- the cli cells (cells.decl): the hook run as a PROGRAM once per distinct CLI outcome ---
# The hook exits 0 on every path, so its outcomes are output classes: a deny prints the decision JSON, an allow prints
# nothing. Each class is one tagged start, byte-compared with the in-process pass on the same payload on stdout, stderr
# and exit, and asserted on its own outcome. The provenance wrap on a deny mints a random nonce unless the store holds
# one, so one is seeded and both sides read it.
# They sit here because assertion 8 replaces the literal manifest both payloads are judged under.
EQ="$WORK/eq"
mkdir -p "$EQ" "$WORK/_bmad-output" && printf '2026-01-01T00:00:00Z 00112233445566ff\n' > "$WORK/_bmad-output/.ai-dlc-context-nonce" \
  || { echo "FIXTURE ERROR: cannot seed the provenance nonce store" >&2; exit 2; }
twin() { # twin <cell> <project-relative-path> -> $EQ/<cell>.{ip,cl}.{out,err,rc}; 0 when the two sides are byte-identical
  local f
  payload Edit "$2" | drive "$EQ/$1.ip.err" > "$EQ/$1.ip.out"; pass_rc > "$EQ/$1.ip.rc"
  payload Edit "$2" | CLAUDE_PROJECT_DIR="$WORK" FXCELL="$1" bash "$GUARD" > "$EQ/$1.cl.out" 2> "$EQ/$1.cl.err"; printf '%s' "$?" > "$EQ/$1.cl.rc"
  for f in out err rc; do cmp -s "$EQ/$1.ip.$f" "$EQ/$1.cl.$f" || return 1; done
}
twin_show() { local s f; for s in ip cl; do for f in rc out err; do printf '%s.%s=[%s] ' "$s" "$f" "$(head -c 300 "$EQ/$1.$s.$f")"; done; done; }
if twin cli-deny scripts/ai-dlc/verdict.sh && [ "$(cat "$EQ/cli-deny.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-deny.cl.err" ] \
   && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny.cl.out")" = deny ] && grep -q 'CORE validator' "$EQ/cli-deny.cl.out"; then
  ok "cli-deny: the program denies a core validator exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-deny: the program and the in-process call differ, or the outcome is not exit 0 with a deny naming a CORE validator: $(twin_show cli-deny)"; fi
if twin cli-allow scripts/deploy.sh && [ "$(cat "$EQ/cli-allow.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-allow.cl.out" ] && [ ! -s "$EQ/cli-allow.cl.err" ]; then
  ok "cli-allow: the program allows a consumer script exactly as the in-process call does (no output, exit 0)"
else bad "cli-allow: the program and the in-process call differ, or the outcome is not exit 0 with no output: $(twin_show cli-allow)"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-allow.cl.out"; then ok "cli cells discriminate: the denied and the allowed path give different stdout"
else bad "cli cells do not discriminate: cli-deny and cli-allow gave the same stdout"; fi

# --- 8. THE SHIPPED GLOB FORM CLAIMS THE WHOLE DIRECTORY ------------------------
# v0.160.0 replaced the manifest's 27 filenames with `scripts/ai-dlc/*`. Under that
# entry the DIRECTORY is the answer and a file the distribution never shipped is
# denied too -- the same path assertion 4 sees allowed. That is the deliberate trade
# the enumeration was retired for: the list used to detect a consumer file squatting
# in our directory (measured across the reference consumer's installed validators:
# zero, ever), and the glob instead denies the edit AND the Write that would create
# it, routing the author to scripts/ai-dlc-local/ -- which is where the file belonged.
# Asserted here so the trade is a tested property rather than a changelog claim.
#
# Last, because it overwrites the manifest every assertion above depends on.
cat > "$WORK/.claude/skills/ai-dlc/core-manifest.md" <<'GLOBMANIFEST'
<!-- CORE_MANIFEST v1 -->
```yaml
core_manifest:
  - SKILL.md
  - hooks/ai-dlc-*.sh
  - scripts/ai-dlc/*
```
GLOBMANIFEST
expect deny  "scripts/ai-dlc/not-in-manifest.sh" \
  "under the shipped glob entry, ANY file in scripts/ai-dlc/ is denied"
expect allow "scripts/audit-rule-files.sh" \
  "  and the glob still stops at the directory boundary"
got="$(decision scripts/ai-dlc/brand-new.sh Write)"
[ "$got" = "deny" ] && ok "  and a Write that would CREATE a squatter is denied too" \
                    || bad "  a Write creating scripts/ai-dlc/brand-new.sh was $got -- a squatter can still be planted through the editor"

# --- 9. THE SECOND SHARED DIRECTORY, AND IT HAD NO HATCH UNTIL 0.525.0 ----------
# `templates/*.md` is the same shape as `scripts/ai-dlc/*`: a glob over a directory
# the consumer also writes into. The difference was the missing escape route. A
# consumer-authored template there is [core]-owned by the GLOB while upstream has
# never held the file, so retro.md Step 4's disposition for a [core] finding -- file
# a push candidate -- names nothing that exists, while the consumer's pre-push blocks
# on the tier-1 finding. Measured on the reference consumer: exactly one such file,
# authored at 37b3d15c3, absent from every upstream commit.
#
# THREE DIRECTIONS, the same three assertion 8 makes for scripts. The ALLOW arm is
# the one that matters and is the one a DENY-only probe cannot supply: a guard that
# denied both would be indistinguishable from one that denies unconditionally.
cat > "$WORK/.claude/skills/ai-dlc/core-manifest.md" <<'TPLMANIFEST'
<!-- CORE_MANIFEST v1 -->
```yaml
core_manifest:
  - SKILL.md
  - hooks/ai-dlc-*.sh
  - scripts/ai-dlc/*
  - templates/*.md
```

templates_local_home: .claude/skills/ai-dlc/templates-local/
TPLMANIFEST
expect deny  ".claude/skills/ai-dlc/templates/pvc-presentation-template.md" \
  "a consumer-authored template in the core-owned dir is denied, though upstream ships no such file"
expect allow ".claude/skills/ai-dlc/templates-local/pvc-presentation-template.md" \
  "  and the SAME basename in the declared local home is allowed"
got="$(decision .claude/skills/ai-dlc/templates/brand-new.md Write)"
[ "$got" = "deny" ] && ok "  and a Write that would CREATE one there is denied too" \
                    || bad "  a Write creating .claude/skills/ai-dlc/templates/brand-new.md was $got -- the unfixable-[core] state can still be entered"

if passes_ok; then ok "every in-process pass ran to its end with the exit status its arm expects"
else bad "an in-process pass did not run as its arm expects ($PASS_WHY) -- its empty output is not an answer"; fi

echo ""
report_end core-script-boundary
