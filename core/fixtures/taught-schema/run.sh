#!/usr/bin/env bash
# taught-schema — assert the schema an agent is TAUGHT and the schema the gate READS
# are the same schema, and that they cannot become different ones.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# THE DEFECT THIS EXISTS TO CATCH.
#
# SKILL_INVOCATION_PROVENANCE v1 was described in four places at once: a regex in
# validate-provenance-block.sh, a schema comment in that script's own header, an example in
# gate-validation.md Check 17, and an example in team-roles/adversary.md — the only one the
# adversary actually reads. Four hand-synchronised copies, in three languages, with nothing
# comparing them.
#
# They diverged. adversary.md taught a bare ``` fence with no SKILL_INVOCATION_PROVENANCE_END
# terminator. The adversary emitted exactly what it was shown. The reader's regex matched
# nothing, and the reader said "no provenance block required or present" and exited 0 —
# because MALFORMED and ABSENT shared an exit code. Everything Check 17 owns (the enum, the
# unconditional mode: solo rejection, the retired pin) sat downstream of a parse that never
# happened. Two full adversarial passes of the reference consumer's sprint 290 went
# unadjudicated, and the gate called them clean. An unparseable block scores exactly like a
# clean artifact.
#
# WHY THE EXISTING FIXTURES COULD NOT SEE IT — the part that generalises:
# check-17-bypass HAND-AUTHORS its own well-formed blocks. So the fixture and the reader
# agreed with each other, and BOTH disagreed with the role file. The one artifact the LLM
# actually reads was the one artifact nothing validated. A suite that tests a checker against
# its own idea of the format cannot see the format drift out from under the instruction it
# ships to the agent.
#
# So V1 below is the assertion that matters, and it is not "the parser works." It is:
# THE EXAMPLE THE DOC TEACHES, PARSED BY THE PARSER THE GATE RUNS.
#

set -uo pipefail

# HERMETIC -- scrub the operator's tuning before invoking anything (I10). The validator takes
# AI_DLC_PROJECT_ROOT ahead of its script-relative walk when choosing the schema, so an inherited
# override points the COPY under test at a schema outside its package, and the arm that edits
# the package's schema (V6) then proves nothing.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

FIXTURE_DIR="$(cd "$(dirname "$0")" && pwd)"

# Two layouts:
#   distribution — core/fixtures/taught-schema/  beside  core/scripts/, core/schemas/
#   consumer     — tests/fixtures/taught-schema/  beside  <root>/scripts/ai-dlc/, <root>/.claude/schemas/
UP2="$(cd "$FIXTURE_DIR/../.." && pwd)"           # core/  (dist)   |  tests/  (consumer)
UP3="$(cd "$FIXTURE_DIR/../../.." && pwd)"        # repo root in both

if [ -d "$UP2/scripts" ] && [ -d "$UP2/schemas" ]; then
    SCRIPTS="$UP2/scripts"
    SCHEMA="$UP2/schemas/provenance-block.json"
    ROLE="$UP2/team-roles/adversary.md"
else
    # v0.126.0 moved consumer validators to scripts/ai-dlc/; prefer it, keep bare
    # scripts/ as a pre-relocation fallback. Assigning bare scripts/ here made this
    # fixture fail in every installed tree while passing in the distribution.
    if [ -f "$UP3/scripts/ai-dlc/validate-provenance-block.sh" ]; then
        CONSUMER_SCRIPTS="$UP3/scripts/ai-dlc"
    else
        CONSUMER_SCRIPTS="$UP3/scripts"
    fi
    SCRIPTS="$CONSUMER_SCRIPTS"
    SCHEMA="$UP3/.claude/schemas/provenance-block.json"
    ROLE="$UP3/.claude/team-roles/adversary.md"
fi

VALIDATOR="$SCRIPTS/validate-provenance-block.sh"
SYNC="$SCRIPTS/sync-taught-schema.sh"

for f in "$VALIDATOR" "$SYNC" "$SCHEMA" "$ROLE"; do
    [ -e "$f" ] || { echo "FIXTURE BROKEN: missing $f" >&2; exit 2; }
done
# Reached only once both subjects were found under it; the directory is what gets copied below.
echo "HERMETIC-CONSUMED $(cd "$SCRIPTS" && pwd -P)/"

# shellcheck source=/dev/null
. "$FIXTURE_DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$FIXTURE_DIR/../lib/layout.sh" || { echo "FIXTURE ERROR: lib/layout.sh not found" >&2; exit 2; }

# The two subjects under their OWN paths: VALIDATOR and SYNC are reassigned to the sandbox copies below, and every
# in-process pass of a copy is logged under the program it is a copy of.
VALIDATOR_LIVE="$(cd "$SCRIPTS" && pwd -P)/validate-provenance-block.sh"
SYNC_LIVE="$(cd "$SCRIPTS" && pwd -P)/sync-taught-schema.sh"

# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A subject with neither its `<p>_main() {` line nor the column-0 source guard
# predates the in-process wrap, and loading it would run its whole body: SKIP (FIXTURE BROKEN in the distribution).
# Exactly one half FAILS; an unreadable subject is FIXTURE ERROR. Read on the installed files, before anything is loaded.
wrap_halves() { # wrap_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
    local d=0 g=0 x
    grep -qxF "$2() {" "$1"; x=$?
    [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
    [ "$x" -ne 0 ] || d=1
    grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
    [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
    [ "$x" -ne 0 ] || g=1
    printf '%s%s' "$d" "$g"
}
_pbh="$(wrap_halves "$VALIDATOR_LIVE" pb_main)" || exit 2
_sth="$(wrap_halves "$SYNC_LIVE" sts_main)" || exit 2
for _h in "$_pbh $VALIDATOR_LIVE" "$_sth $SYNC_LIVE"; do
    case "$_h" in
        01\ *|10\ *) bad "${_h#* } carries one half of the in-process wrap (entry line, column-0 source guard: ${_h%% *}) -- a respelled subject this fixture cannot drive"
                     report_end taught-schema; exit 1 ;;
    esac
done
for _h in "$_pbh $VALIDATOR_LIVE" "$_sth $SYNC_LIVE"; do
    case "$_h" in
        11\ *) : ;;
        *) echo "SKIP: taught-schema: ${_h#* } predates the in-process wrap"; fx_skip_exit "$FIXTURE_DIR" ;;
    esac
done
# shellcheck source=/dev/null
. "$FIXTURE_DIR/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
echo "HERMETIC-CONSUMED $VALIDATOR_LIVE"
echo "HERMETIC-CONSUMED $SYNC_LIVE"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# ---------------------------------------------------------------------------------------
# EVERYTHING BELOW RUNS AGAINST A COPY. THE FIXTURE DOES NOT WRITE INTO THE TREE IT TESTS.
#
# V5 drops a hand-written probe into team-roles/ and V6 edits the schema. Writing those into the
# LIVE tree races every concurrent reader under the parallel suite (a seed enumerating team-roles/
# finds the probe gone; a reader sees a schema no release shipped), so they run against a copy.
#
# Copying is cheap here -- scripts/, schemas/, skills/ and team-roles/, not the fixtures
# tree -- and `sync-taught-schema.sh` resolves its root SCRIPT-RELATIVE first, so the copy's
# own validator sees the copy and nothing else. Verified: with this in place the branch runs
# 5 of 5 clean where it was 3 of 5 red.
PKG="$TMP/pkg"
if [ "$SCRIPTS" = "$UP2/scripts" ]; then
    # distribution: core/ is the package
    mkdir -p "$PKG/core"
    for d in scripts schemas skills team-roles; do
        [ -d "$UP2/$d" ] && cp -R "$UP2/$d" "$PKG/core/$d"
    done
    SCRIPTS="$PKG/core/scripts"
    SCHEMA="$PKG/core/schemas/provenance-block.json"
    ROLE="$PKG/core/team-roles/adversary.md"
else
    # consumer: scripts/ai-dlc/ beside .claude/{schemas,skills,team-roles}. The copy always takes the installed path, the
    # one the invocation judge counts a start of; both subjects find their root by walking up to .claude/.
    mkdir -p "$PKG/root/.claude" "$PKG/root/scripts"
    cp -R "$CONSUMER_SCRIPTS" "$PKG/root/scripts/ai-dlc"
    for d in schemas skills team-roles; do
        [ -d "$UP3/.claude/$d" ] && cp -R "$UP3/.claude/$d" "$PKG/root/.claude/$d"
    done
    SCRIPTS="$PKG/root/scripts/ai-dlc"
    SCHEMA="$PKG/root/.claude/schemas/provenance-block.json"
    ROLE="$PKG/root/.claude/team-roles/adversary.md"
fi
VALIDATOR="$SCRIPTS/validate-provenance-block.sh"
SYNC="$SCRIPTS/sync-taught-schema.sh"

# The copy is re-checked rather than assumed. A partial copy would let every assertion below
# fail for a reason that has nothing to do with what it tests, and a MISSING schema makes
# `--check` exit non-zero -- which V5 scores as its own success.
for f in "$VALIDATOR" "$SYNC" "$SCHEMA" "$ROLE"; do
    [ -e "$f" ] || { echo "FIXTURE BROKEN: the sandbox copy is missing $f" >&2; exit 2; }
done

# ---------------------------------------------------------------------------------------
# IN PROCESS (BL-878). Every arm asks the sandbox COPY through pb or sts: the copy is sourced at its own path inside the
# subshell, so it finds the sandbox's schemas and docs, and the pass is logged under the installed program. One program
# start per distinct outcome (`cli`) is compared with its in-process twin on stdout, stderr and exit by T1 and T2.
# ---------------------------------------------------------------------------------------
drive() { # drive <id> <installed subject> <copy> <entry> [args...] -> $TMP/<id>.ip.{out,err,rc}, both streams in $TMP/<id>; the exit
    local id="$1" live="$2" copy="$3" entry="$4" rc
    shift 4
    ( INPROC_LOADED="$live"; inproc_run "$copy" "$entry" "$@" ) >"$TMP/$id.ip.out" 2>"$TMP/$id.ip.err"
    rc=$?
    echo "$rc" >"$TMP/$id.ip.rc"
    cat "$TMP/$id.ip.out" "$TMP/$id.ip.err" >"$TMP/$id"
    return "$rc"
}
pb()  { local id="$1"; shift; drive "$id" "$VALIDATOR_LIVE" "$VALIDATOR" pb_main "$@"; }
sts() { local id="$1"; shift; drive "$id" "$SYNC_LIVE" "$SYNC" sts_main "$@"; }
cli() { # cli <id> <copy> [args...] -> $TMP/<id>.cl.{out,err,rc}: the same question, asked of the program
    local id="$1" copy="$2"
    shift 2
    FXCELL="cli-$id" bash "$copy" "$@" >"$TMP/$id.cl.out" 2>"$TMP/$id.cl.err"
    echo "$?" >"$TMP/$id.cl.rc"
}
twins() { # twins <arm> <what> <id>|<exit>|<words only this outcome prints>...
    local arm="$1" what="$2" row other id want tok x why="" n=0
    shift 2
    for row in "$@"; do
        id="${row%%|*}"; want="${row#*|}"; tok="${want#*|}"; want="${want%%|*}"; n=$((n + 1))
        for x in out err rc; do
            diff "$TMP/$id.ip.$x" "$TMP/$id.cl.$x" >/dev/null 2>&1 || why="$why; $id: the two answers differ on $x"
        done
        [ "$(cat "$TMP/$id.cl.rc")" = "$want" ] || why="$why; $id: the program exited $(cat "$TMP/$id.cl.rc"), not $want"
        for other in "$@"; do
            other="${other%%|*}"
            case "$(cat "$TMP/$other.cl.out" "$TMP/$other.cl.err")" in
                *"$tok"*) [ "$other" = "$id" ] || why="$why; $other also prints '$tok', so it is not a distinct outcome from $id" ;;
                *) [ "$other" != "$id" ] || why="$why; $id does not print '$tok'" ;;
            esac
        done
    done
    if [ -z "$why" ]; then
        ok "$arm $what: the in-process answer is the program's on stdout, stderr and exit for $n outcomes, each printing words no other prints"
    else
        bad "$arm $what: ${why#; }"
    fi
}

# ---------------------------------------------------------------------------------------
# V1. THE ROUND TRIP. Lift the example adversary.md TEACHES, feed it to the parser the gate
#     RUNS, and require the parser to see exactly one block. This is the assertion whose
#     absence let sprint 290 happen: nothing ever ran the taught example through the reader.
# ---------------------------------------------------------------------------------------
python3 - "$ROLE" "$SCHEMA" "$TMP/taught.md" <<'PYEOF'
import json, re, sys
role, schema_path, out = sys.argv[1], sys.argv[2], sys.argv[3]
S = json.load(open(schema_path))
env = S["envelope"]
content = open(role, encoding="utf-8").read()

# The block as the doc actually presents it to the agent, inside its fence.
m = re.search(r"^```[^\n]*\n(.*?)^```", content[content.find("BEGIN GENERATED: provenance-block"):], re.S | re.M)
if not m:
    print("FIXTURE BROKEN: adversary.md teaches no fenced provenance example", file=sys.stderr)
    sys.exit(2)
taught = m.group(1)

# Substitute the <placeholders> for schema-valid values. We are testing the ENVELOPE and the
# FIELD SET the doc teaches — not the author's ability to fill in a sha.
subs = {
    "invoked_at": "2026-07-14T18:20:00Z",
    "tool_use_id": "toolu_01ABCDEFGHIJKLMNOP",
    "lead_role": "carry-over-evaluation",
    "artifact": "_bmad-output/pipeline-snapshot.md",
    "artifact_sha": "0" * 64,
    "findings_critical": "0",
    "findings_critical_prior_scope": "0",
    "findings_critical_paired": "0",
    "findings_major": "0",
    "findings_major_underived": "0",
    "findings_major_repair_introduced": "0",
    "findings_major_unjoined": "0",
    "findings_minor": "1",
    "verdict": "EXIT_CONDITION_MET",
}
lines = []
for line in taught.splitlines():
    key = re.match(r"^([a-z_]+):", line)
    if key and key.group(1) in subs:
        lines.append(f"{key.group(1)}: {subs[key.group(1)]}")
    elif key and key.group(1) == "resolves_divergence":
        continue          # optional, and only legal on a verification pass
    else:
        lines.append(line)
open(out, "w", encoding="utf-8").write("\n".join(lines) + "\n")
PYEOF
[ $? -eq 0 ] || { echo "FIXTURE BROKEN: could not lift the taught example" >&2; exit 2; }

cli v1 "$VALIDATOR" "$TMP/taught.md"
if pb v1 "$TMP/taught.md"; then
    ok "V1 the example adversary.md TEACHES parses in the validator the gate RUNS"
else
    bad "V1 the taught example does NOT parse in the reader — the teaching and the reading have diverged again"
    sed 's/^/        /' "$TMP/v1" >&2
fi

# ---------------------------------------------------------------------------------------
# V2. MALFORMED != ABSENT. The real sprint-290 defect: the block in a ``` fence, no
#     terminator. Must FAIL as malformed — not pass as "no block present".
# ---------------------------------------------------------------------------------------
cat >"$TMP/fenced.md" <<'EOF'
# Adversarial Review, Pass 1

```
SKILL_INVOCATION_PROVENANCE v1
skill: ai-dlc-adversary-review
mode: subagent
verdict: EXIT_CONDITION_NOT_MET
```
EOF
cli v2 "$VALIDATOR" "$TMP/fenced.md"
if pb v2 "$TMP/fenced.md"; then
    bad "V2 a fenced block (no delimiters) PASSED — malformed is being read as absent again"
else
    if grep -q "MALFORMED, not absent" "$TMP/v2"; then
        ok "V2 a fenced block FAILS as MALFORMED (not silently as 'no block present')"
    else
        bad "V2 failed, but not as malformed — the diagnosis is wrong: $(head -1 "$TMP/v2")"
    fi
fi

# ---------------------------------------------------------------------------------------
# V3. MALFORMED != ABSENT, read from the OTHER side. V2 requires an unparseable marker to
#     FAIL as malformed; V3 requires an artifact with genuinely no marker at all to fail as
#     ABSENT, and to be acquitted by `--allow-missing`. The two verdicts share exit code 1
#     by design — the header says 1 covers missing OR malformed — so the exit code alone
#     cannot separate them and the arm reads the DIAGNOSIS.
#
#     THIS ARM USED TO ASSERT THE OPPOSITE. It required the blockless artifact to PASS, on
#     the grounds that the malformed check must not over-fire. That contract is gone: a
#     flagless caller has already decided the artifact is in scope, so an absent block is a
#     finding and silence is not a declaration. The over-fire question it was asking is
#     still asked here, and more precisely — over-firing would now mean reporting the absent
#     case with the MALFORMED wording, which sends the caller to re-wrap a block that is not
#     there.
#
#     BOTH DIRECTIONS IN ONE ARM, WITH A CONTROL. "The message does not carry MALFORMED" is
#     satisfied by a validator that emits nothing at all, so the same grammar is fired at
#     V2's answer for the fenced file, taken in this same run: if it does not match THERE, the absence here is a
#     scan that cannot spell its own subject.
# ---------------------------------------------------------------------------------------
printf '# a doc\n\nNo provenance here.\n' >"$TMP/none.md"
cli v3 "$VALIDATOR" "$TMP/none.md"
pb v3 "$TMP/none.md"
v3_rc=$?
cli v3.allow "$VALIDATOR" "$TMP/none.md" --allow-missing
pb v3.allow "$TMP/none.md" --allow-missing
v3_allow_rc=$?
if [ "$v3_rc" -eq 0 ]; then
    bad "V3 an artifact with no block at all PASSED flagless — a reader that answers OK to 'I examined nothing' puts the burden of remembering a flag on every gate"
elif ! grep -q -- '--allow-missing' "$TMP/v3"; then
    bad "V3 the flagless-absent deny fired but never names --allow-missing, so the caller is told it failed and not what to do about it: $(head -1 "$TMP/v3")"
elif ! grep -qE 'MALFORMED|CANNOT PARSE' "$TMP/v2"; then
    bad "V3 CONTROL — the MALFORMED grammar did not match on the fenced file either, so the 'not malformed' half of this arm is a scan that cannot spell its own subject"
elif grep -qE 'MALFORMED|CANNOT PARSE' "$TMP/v3"; then
    bad "V3 the ABSENT case is reported with the MALFORMED wording — the two verdicts have different fixes and the caller is being sent to re-wrap a block that is not there"
elif [ "$v3_allow_rc" -ne 0 ]; then
    bad "V3 --allow-missing did not acquit the very case it exists for (exit $v3_allow_rc) — every call site that has legitimately decided its artifact carries no block is blocked: $(head -1 "$TMP/v3.allow")"
else
    ok "V3 an artifact with no block FAILS as ABSENT naming --allow-missing (not as MALFORMED — control: that grammar matches on V2's fenced file), and --allow-missing accepts it"
fi

# ---------------------------------------------------------------------------------------
# V4. mode: solo is refused. v0.58.0's only teeth. Unreachable while the block did not parse.
# ---------------------------------------------------------------------------------------
sed 's/^mode: subagent/mode: solo/' "$TMP/taught.md" >"$TMP/solo.md"
cli v4 "$VALIDATOR" "$TMP/solo.md"
if pb v4 "$TMP/solo.md"; then
    bad "V4 mode: solo PASSED — Rule 20's only enforcement is dark"
else
    ok "V4 mode: solo is refused (v0.58.0's rung is reachable again)"
fi

# ---------------------------------------------------------------------------------------
# V4b. A placeholder tool_use_id literal that CLEARS the toolu_ charset (toolu_PLACEHOLDER)
#      is refused as forbidden. tool_use_id is checked for SHAPE ONLY, so a value that
#      passes the pattern but was never emitted by a real Skill/Agent call is a forged
#      evidence cell — the same class as mode: solo. The schema carries the forbidden list;
#      check_value enforces it for every field that declares one.
# ---------------------------------------------------------------------------------------
sed 's/^tool_use_id: .*/tool_use_id: toolu_PLACEHOLDER/' "$TMP/taught.md" >"$TMP/placeholder.md"
if pb v4b "$TMP/placeholder.md"; then
    bad "V4b a placeholder tool_use_id (toolu_PLACEHOLDER) PASSED — a forged evidence cell is unpoliced"
elif grep -q "is forbidden" "$TMP/v4b"; then
    ok "V4b a placeholder tool_use_id is refused as forbidden (clears the charset, not from the run)"
else
    bad "V4b failed, but not as forbidden — the diagnosis is wrong: $(head -1 "$TMP/v4b")"
fi

# ---------------------------------------------------------------------------------------
# V4c. A DECORATED placeholder is the same forged cell and must be refused too. V4b seeded
#      only the BARE literal, so for as long as it has existed it could not tell exact
#      matching from prefix matching — and under exact matching
#      `toolu_PLACEHOLDER_LEAD_TO_FILL` PASSED, on the reference consumer's live artifact.
#      The near-miss is seeded BESIDE the offender, in this same arm rather than in a
#      second clean run, because a separate run can only ask whether the check fires at
#      all and never whether it fires on the right values.
# ---------------------------------------------------------------------------------------
sed 's/^tool_use_id: .*/tool_use_id: toolu_PLACEHOLDER_LEAD_TO_FILL/' \
    "$TMP/taught.md" >"$TMP/decorated.md"
sed 's/^tool_use_id: .*/tool_use_id: toolu_01ABCdefGHIjklMNOpqrST/' \
    "$TMP/taught.md" >"$TMP/nearmiss.md"
if pb v4c "$TMP/decorated.md"; then
    bad "V4c a DECORATED placeholder (toolu_PLACEHOLDER_LEAD_TO_FILL) PASSED — decoration defeats the forbidden list"
elif ! grep -q "is forbidden" "$TMP/v4c"; then
    bad "V4c failed, but not as forbidden — the diagnosis is wrong: $(head -1 "$TMP/v4c")"
elif ! pb v4c.near "$TMP/nearmiss.md"; then
    bad "V4c NEAR-MISS a real-shaped tool_use_id was REJECTED — the match is too wide: $(head -2 "$TMP/v4c.near" | tail -1)"
else
    ok "V4c a decorated placeholder is refused and a real-shaped id is not (the match is by prefix, and it discriminates)"
fi

# T1. The validator's outcomes: a passing block, an unparseable one, none at all, none and declared acceptable, and a
#     parsed block refused on a field (V4b, V4c are that same outcome).
twins T1 validate-provenance-block.sh \
    'v1|0|VALIDATE-PROVENANCE-BLOCK: PASS' \
    'v2|1|MALFORMED, not absent' \
    'v3|1|carries no SKILL_INVOCATION_PROVENANCE v1 block' \
    'v3.allow|0|--allow-missing declared that acceptable' \
    'v4|1|mode: solo is forbidden'

# ---------------------------------------------------------------------------------------
# V5. INVARIANT: no hand-written example may exist in an agent-read file. This is the one
#     that stops the regression from coming back — a generated region beside a hand-written
#     one is three copies with a fresh coat of paint.
# ---------------------------------------------------------------------------------------
SENTINEL="$(dirname "$ROLE")/zz-taught-schema-fixture-probe.md"
cat >"$SENTINEL" <<'EOF'
# probe

```
<!-- SKILL_INVOCATION_PROVENANCE v1
skill: ai-dlc-adversary-review
SKILL_INVOCATION_PROVENANCE_END -->
```
EOF
cli v5 "$SYNC" --check
if sts v5 --check; then
    bad "V5 a HAND-WRITTEN example in an agent-read file was NOT caught — the schema can fork again"
else
    if grep -q "HAND-WRITTEN" "$TMP/v5"; then
        ok "V5 a hand-written example in an agent-read file is refused (the schema cannot fork)"
    else
        bad "V5 --check failed for the wrong reason: $(head -1 "$TMP/v5")"
    fi
fi
rm -f "$SENTINEL"

# ---------------------------------------------------------------------------------------
# V6. INVARIANT: a schema edit must reach every taught example, or --check fails. Proves the
#     docs are DERIVED, not merely consistent-right-now.
# ---------------------------------------------------------------------------------------
cp "$SCHEMA" "$TMP/schema.bak"
python3 - "$SCHEMA" <<'PYEOF'
import json, sys
p = sys.argv[1]
S = json.load(open(p))
for f in S["fields"]:
    if f["name"] == "verdict":
        f["placeholder"] = "<MUTANT_PLACEHOLDER_THE_DOCS_HAVE_NOT_SEEN>"
json.dump(S, open(p, "w"), indent=2, ensure_ascii=False)
PYEOF
cli v6 "$SYNC" --check
if sts v6 --check; then
    bad "V6 the schema changed and every taught example still passed --check — the docs are NOT derived from it"
else
    if grep -q "STALE" "$TMP/v6"; then
        ok "V6 a schema edit makes the taught examples STALE until re-rendered (the docs derive from the schema)"
    else
        bad "V6 --check failed for the wrong reason: $(head -1 "$TMP/v6")"
    fi
fi

# T3. THE WRITING MODE, while the schema edit above still makes the docs stale. The docs are put back to that same stale
#     state, at the same path, between the two renders, and the two rewritten trees are compared whole.
DOCS="$(dirname "$(dirname "$ROLE")")"
mkdir -p "$TMP/docs.stale" "$TMP/docs.ip"
for d in skills team-roles; do
    [ -d "$DOCS/$d" ] || continue
    cp -R "$DOCS/$d" "$TMP/docs.stale/$d" || { echo "FIXTURE BROKEN: could not copy $DOCS/$d" >&2; exit 2; }
done
sts render
for d in skills team-roles; do
    [ -d "$DOCS/$d" ] || continue
    mv "$DOCS/$d" "$TMP/docs.ip/$d" && mv "$TMP/docs.stale/$d" "$DOCS/$d" \
        || { echo "FIXTURE BROKEN: could not put the stale $DOCS/$d back" >&2; exit 2; }
done
if grep -rqF MUTANT_PLACEHOLDER_THE_DOCS_HAVE_NOT_SEEN "$DOCS"/skills "$DOCS"/team-roles; then
    echo "FIXTURE BROKEN: the docs were not stale before the program's render" >&2; exit 2
fi
cli render "$SYNC"
t3=""
for d in skills team-roles; do
    [ -d "$DOCS/$d" ] || continue
    diff -r "$TMP/docs.ip/$d" "$DOCS/$d" >"$TMP/t3.$d" 2>&1 || t3="$t3 $d"
done
if [ -n "$t3" ]; then
    bad "T3 the in-process render and the program's wrote different files under:$t3"
elif ! grep -qF MUTANT_PLACEHOLDER_THE_DOCS_HAVE_NOT_SEEN "$ROLE"; then
    bad "T3 sync mode did not write the edited schema into adversary.md -- the two renders agree on having written nothing"
else
    ok "T3 sync mode renders the edited schema into the stale docs, and the in-process render writes the same files as the program"
fi

cp "$TMP/schema.bak" "$SCHEMA"

# Leave the tree exactly as we found it: the docs T3 rendered from the edited schema are rendered back from the restored one.
sts restore
if ! sts clean --check; then
    echo "FIXTURE BROKEN: could not restore the tree to a synced state" >&2
    exit 2
fi
cli clean "$SYNC" --check

# T2. The renderer's outcomes: a hand-written example, a stale region, a render, and a clean check.
twins T2 sync-taught-schema.sh \
    'v5|1|a HAND-WRITTEN provenance-block example' \
    'v6|1|example is STALE' \
    'render|0|example(s) from the taught schemas' \
    'clean|0|sync-taught-schema: PASS'

echo ""
report_end taught-schema
