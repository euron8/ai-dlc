#!/usr/bin/env bash
# gen-round-briefs.sh -- write the member briefs of one adversarial round, and the join command that waits on them.
#
# Usage: gen-round-briefs.sh --round review|elicitation|repair --axis files|sections --sprint <N> --artifact <name>
#          --pass <M> --shard-dir <dir> --map <file> --out-dir <dir> [--role-file <path>] [--focus <file>]
#          [--gated <file>] [--subject-dir <dir>] [--doc <path>] [--findings-dir <dir>] [--step-label <step file>]
#          [--procedures-file <path>] [--prior <path>]...
#        gen-round-briefs.sh --round repair-single ... (the one serial remediator's brief; SINGLE REMEDIATOR below)
#
# The lead used to write this program fresh every sprint; one hand-written line carried the wrong header flag into a
# repair round and stalled it. The round KIND decides the flag, here, and nowhere else:
#   review       adversary briefs;  join flag `--shard-header convergence`
#   elicitation  adversary briefs;  join flag `--shard-header elicitation`
#   repair       remediator briefs; NO header flag (a repair record carries no provenance block, so the header check can
#                never pass and `--complete` would loop its whole beat budget)
#
# INPUTS
#   --map FILE       files axis: one `<ordinal><TAB><basename>` per line (`merge-adversarial-shards.sh --map|--derived-map <dir>`).
#                    sections axis: `<ordinal><TAB><first-line><TAB><last-line><TAB><heading>` (`partition-document.sh --map`).
#   --shard-dir DIR  the pass directory `partition-document.sh --shard-dir` printed; each shard's deliverable is DIR/<ordinal>.md.
#   --subject-dir D  files axis: the directory the map's basenames live in (stories/).   --doc P  sections axis: the document.
#   --focus FILE     review and elicitation: the round's declared focus, copied verbatim into every brief (required).
#   --gated FILE     optional locked-facts block, copied verbatim into every review brief.
#   --findings-dir D repair: D/<ordinal>.txt holds that shard's finding tokens, one `<seat-file>#<id> (<severity>)` per line;
#                    a shard with no file has no findings and gets no brief.
#   --role-file P    the role contract the brief tells the member to read (default `.claude/team-roles/adversary.md`, or
#                    `.claude/team-roles/remediator.md` for repair). Every adversary and remediator part brief carries a
#                    `role: <r>` line beside its `shard:` line, <r> being this file's basename without `.md`. The sentence telling the
#                    member to read the role file is omitted when BOTH hold: this path is literally `.claude/team-roles/<r>.md`, and
#                    the sibling `render-agent-definitions.sh --check --role <r> --root "$PWD"` exits 0 (the bound definition already
#                    embeds the current role file); that is decided once per run, and the sentence is kept when the renderer is absent or not executable.
#                    It is also kept in any one brief whose embedded text (focus, gated text, prior records, findings, subject)
#                    contains `team-roles/`: the dispatch guard binds the first such path in the prompt, so the brief's own sentence
#                    must come first.
#                    Review briefs copy the generated
#                    `provenance-block/adversary-pass` region out of the adversary role file, never a retyped field list.
#   --procedures-file P  elicitation only: the file holding the generated `provenance-block/elicitation` region (default
#                    `.claude/skills/ai-dlc/steps/_gate-procedures.md`). Elicitation briefs copy that region, which carries
#                    the sub-skill's `skill:` and no `verdict:`, and name that skill as the shard's method.
#   --step-label S   `lead_role:` value and the `--mark` step word's owner (default stories-test-strategy.md).
#   --prior P        pass 2+ review: a prior pass's findings or a repair record the member must read (repeatable).
#   --plan-file P    repair, SECOND run: the `PLAN-FILE:` path the parallel join printed (`<shard dir>/.join-plan`). This run
#                    checks that every `--findings-dir`/cross.txt token is the key of EXACTLY ONE `CROSS:` item of the plan (a
#                    LANE-ITEM or a FANIN line, which is how the join already deals a routed finding) and writes `cross.brief`, a
#                    note for the lane and fan-in briefs that carry such an item; it exits 3 on a token with no or two owners. The
#                    FIRST run (no --plan-file) adds a `serial<TAB><token><TAB>-` row to `<shard dir>/.findings-partition` for each
#                    cross.txt token the lead's own route file does not already name, so a cross finding is owned in every shape
#                    and the join's CROSS-OPEN report sees it. No cross.md is dispatched: a file a cross shard and a lane part both
#                    wrote is refused ("written by more than one agent").
#
# OUTPUT (--out-dir): one `<ordinal>.brief` per shard, `cross.brief` for a review or elicitation round, `join.cmd` holding the
# beat-join command with every deliverable path and the flag the round kind owns; the join command is also printed. A repair
# run without --plan-file never briefs cross; with a non-empty cross.txt it routes it and prints `cross: ...` naming the second run.
# The --plan-file run writes `cross.brief` (the CROSS NOTE; no deliverable, no `lane.cmd`) and prints the lane join's `--artifact`,
# `--pass` and `--artifact-path`.
# Loadable: the body is grb_main, behind a column-0 BASH_SOURCE guard, so sourcing defines functions and runs nothing.
# Exit: 0 written, 2 usage or an unreadable input, 3 a refusal (empty map, ordinal gap, provenance region absent or naming no skill; a repair
# run whose cross.txt token is also listed in a part's <ordinal>.txt; with --plan-file: no LANE-ARTIFACT line in the plan,
# no cross.txt findings, or a cross.txt token with no or two CROSS items in the plan).
#
# SINGLE REMEDIATOR (--round repair-single): the brief of the ONE remediator of a serial, unsharded or J3 repair, rendered by
# the sibling render-brief.sh so it closes with `--mark-repair <record> <pass>`, never `--mark`.
#   gen-round-briefs.sh --round repair-single --sprint <N> --artifact <name> --pass <M> --deliverable <dir>/<name>-repair-p<M>.md
#     --findings <file> --subject <path>... --out-dir <dir> [--role-file <path>]
# --findings holds one finding token per line; --subject is repeatable. A subject `<dir>/SPEC.md` with a `<dir>/.memlog.md`
# beside it adds the render clause: the remediator re-derives SPEC.md and appends its Render line before its --mark-repair
# (_gate-procedures.md "Join"). Prints `Brief: <path>`. Exit 2 usage, 3 a deliverable that is not a serial repair record
# of --pass, or render-brief.sh's own exit.
grb_single() {
  [ -n "$SPRINT" ] && [ -n "$ART" ] && [ -n "$PASS" ] && [ -n "$OUTD" ] || grb_die "--round repair-single needs --sprint, --artifact, --pass and --out-dir"
  case "$SPRINT$PASS" in *[!0-9]*) grb_die "--sprint and --pass are numeric" ;; esac
  case "/$SDELIV" in
    */shards/*) grb_die "--deliverable '$SDELIV' is a shard part, not the serial repair record" 3 ;;
    *-repair-p"$PASS".md) ;;
    *) grb_die "--deliverable '$SDELIV' is not a serial repair record <dir>/<artifact>-repair-p$PASS.md" 3 ;;
  esac
  [ -s "$SFIND" ] || grb_die "--findings FILE (one finding token per line) is required and non-empty"
  [ -n "$SSUBJ" ] || grb_die "--subject PATH is required"
  [ -n "$ROLE" ] || ROLE=".claude/team-roles/remediator.md"
  gs_rn="${ROLE##*/}"; gs_rn="${gs_rn%.md}"
  gs_rb="$(dirname "${BASH_SOURCE[0]:-$0}")/render-brief.sh"
  [ -f "$gs_rb" ] || grb_die "render-brief.sh is not installed beside gen-round-briefs.sh ($gs_rb)"
  gs_sl=""; gs_rc=""
  while IFS= read -r gs_s; do
    [ -n "$gs_s" ] || continue
    gs_sl="${gs_sl:+$gs_sl, }$gs_s"
    case "/$gs_s" in
      */SPEC.md)
        gs_d="${gs_s%SPEC.md}"; gs_d="${gs_d%/}"; [ -n "$gs_d" ] || gs_d=.
        [ -f "$gs_d/.memlog.md" ] || continue
        gs_rc="${gs_rc:+$gs_rc }Render before you mark: a finding whose fix lies in \`$gs_d/SPEC.md\` is repaired by appending a \`(decision)\` entry to \`$gs_d/.memlog.md\`, never by an Edit to SPEC.md. When your repair appended one, re-derive \`$gs_d/SPEC.md\` WHOLE from \`$gs_d/.memlog.md\` under the bmad-spec instructions, then append \`- (event) Render $PASS: re-derived from memlog through <last decision>\` to \`$gs_d/.memlog.md\`, both BEFORE your --mark-repair; the lead dispatches no render agent and does not re-render after you." ;;
    esac
  done <<GRB_SUBJ
$SSUBJ
GRB_SUBJ
  gs_fl=""
  while IFS= read -r gs_t; do [ -z "$gs_t" ] || gs_fl="${gs_fl:+$gs_fl; }$gs_t"; done < "$SFIND"
  set -- --role remediator --step "$ART-p$PASS" --shard "none (serial-document)" --deliverable "$SDELIV" --mark-step repair \
    --field "role=$gs_rn" \
    --field "task=You are the single remediator of the AI/DLC $ART repair (sprint $SPRINT, pass $PASS). FIRST action: Read $ROLE (whole file, consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it exactly." \
    --field "subject=$gs_sl" \
    --field "findings=$gs_fl (apply ALL; read each finding's full text in its source file, the token is \`<file>#<id>\`)"
  [ -z "$gs_rc" ] || set -- "$@" --field "render=$gs_rc"
  set -- "$@" --field "edit=Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path." --out "$OUTD"
  gs_out="$(bash "$gs_rb" "$@")" || { gs_x=$?; grb_die "render-brief.sh refused the single brief (exit $gs_x)" "$gs_x"; }
  echo "Brief: $gs_out"
}

grb_main() {
set -u
LC_ALL=C; export LC_ALL

ROUND=""; AXIS=""; SPRINT=""; ART=""; PASS=""; SDIR=""; MAP=""; OUTD=""; ROLE=""; FOCUS=""; GATED=""; SUBJ=""; DOC=""; FIND=""
STEP="stories-test-strategy.md"; PRIOR=""; PLANF=""; PROCF=".claude/skills/ai-dlc/steps/_gate-procedures.md"
SDELIV=""; SFIND=""; SSUBJ=""
while [ $# -gt 0 ]; do
  case "$1" in
    --round) ROUND="${2:-}"; shift 2 ;;
    --axis) AXIS="${2:-}"; shift 2 ;;
    --sprint) SPRINT="${2:-}"; shift 2 ;;
    --artifact) ART="${2:-}"; shift 2 ;;
    --pass) PASS="${2:-}"; shift 2 ;;
    --shard-dir) SDIR="${2:-}"; shift 2 ;;
    --map) MAP="${2:-}"; shift 2 ;;
    --out-dir) OUTD="${2:-}"; shift 2 ;;
    --role-file) ROLE="${2:-}"; shift 2 ;;
    --focus) FOCUS="${2:-}"; shift 2 ;;
    --gated) GATED="${2:-}"; shift 2 ;;
    --subject-dir) SUBJ="${2:-}"; shift 2 ;;
    --doc) DOC="${2:-}"; shift 2 ;;
    --findings-dir) FIND="${2:-}"; shift 2 ;;
    --step-label) STEP="${2:-}"; shift 2 ;;
    --plan-file) PLANF="${2:-}"; shift 2 ;;
    --procedures-file) PROCF="${2:-}"; shift 2 ;;
    --prior) PRIOR="$PRIOR
${2:-}"; shift 2 ;;
    --deliverable) SDELIV="${2:-}"; shift 2 ;;
    --findings) SFIND="${2:-}"; shift 2 ;;
    --subject) SSUBJ="$SSUBJ
${2:-}"; shift 2 ;;
    -h|--help) awk 'NR == 1 { next } !/^#/ { exit } { print }' "${BASH_SOURCE[0]:-$0}"; exit 0 ;;
    *) echo "gen-round-briefs: unknown argument '$1' (see --help)" >&2; exit 2 ;;
  esac
done
grb_die() { echo "gen-round-briefs: $1" >&2; exit "${2:-2}"; }
[ "$ROUND" != repair-single ] || { grb_single; exit $?; }
case "$ROUND" in review|elicitation) KIND=adv ;; repair) KIND=rep ;; *) grb_die "--round must be review, elicitation or repair" ;; esac
case "$AXIS" in files|sections) ;; *) grb_die "--axis must be files or sections" ;; esac
case "$SPRINT" in ''|*[!0-9]*) grb_die "--sprint <N> is required and numeric" ;; esac
case "$PASS" in ''|*[!0-9]*) grb_die "--pass <M> is required and numeric" ;; esac
[ -n "$ART" ] && [ -n "$SDIR" ] && [ -n "$OUTD" ] || grb_die "--artifact, --shard-dir and --out-dir are required"
[ -f "$MAP" ] || grb_die "--map '$MAP' is not a file; pass the map merge-adversarial-shards.sh --map <shard dir> (files axis) or partition-document.sh --map (sections axis) printed"
[ -n "$ROLE" ] || { [ "$KIND" = adv ] && ROLE=".claude/team-roles/adversary.md" || ROLE=".claude/team-roles/remediator.md"; }
if [ "$KIND" = adv ]; then
  [ -f "$FOCUS" ] || grb_die "--focus FILE is required for a $ROUND round; write the round's declared focus to a file and pass it"
  [ -f "$ROLE" ] || grb_die "--role-file '$ROLE' is not a file; run from the project root, where .claude/team-roles/ resolves, or pass --role-file <path>"
  [ "$ROUND" != elicitation ] || [ -f "$PROCF" ] || grb_die "--procedures-file '$PROCF' is not a file; run from the project root, where .claude/skills/ai-dlc/steps/ resolves, or pass --procedures-file <path>"
else
  [ -d "$FIND" ] || grb_die "--findings-dir DIR is required for a repair round; pass the directory holding <ordinal>.txt finding tokens per shard"
fi
[ -z "$PLANF" ] || [ "$KIND" = rep ] || grb_die "--plan-file belongs to a repair round; drop it, or pass --round repair"
if [ "$AXIS" = files ]; then [ -d "$SUBJ" ] || grb_die "--subject-dir DIR is required on the files axis; pass the directory the map's basenames live in (stories/)"; else [ -f "$DOC" ] || grb_die "--doc FILE is required on the sections axis; pass the document the map was partitioned from"; fi
mkdir -p "$OUTD" || grb_die "cannot create $OUTD; pass an --out-dir under a writable directory"
ROLE_NAME="${ROLE##*/}"; ROLE_NAME="${ROLE_NAME%.md}"
ROLE_SENT=1
if [ "$ROLE" = ".claude/team-roles/$ROLE_NAME.md" ]; then
  RAD="$(dirname "${BASH_SOURCE[0]:-$0}")/render-agent-definitions.sh"
  if [ -x "$RAD" ] && "$RAD" --check --role "$ROLE_NAME" --root "$PWD" >/dev/null 2>&1; then ROLE_SENT=0; fi
fi
ADV_FULL=" FIRST read your full role contract: $ROLE (whole file, in consecutive \`offset\`/\`limit\` Read chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it."
REP_FULL=" FIRST action: Read $ROLE (whole file, consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it exactly."
ADV_SENT=""; REP_SENT=""
if [ "$ROLE_SENT" -eq 1 ]; then ADV_SENT="$ADV_FULL"; REP_SENT="$REP_FULL"; fi
# A brief whose embedded text names a `team-roles/` path keeps the sentence: the dispatch guard binds the FIRST such path in
# the prompt, so the brief's own sentence must come first. Decided per brief over the written file, no fork.
grb_keep_sent() { # $1 brief file, $2 the sentence
  [ "$ROLE_SENT" -eq 0 ] || return 0
  gb_t=""; IFS= read -r -d '' gb_t < "$1" || true
  case "$gb_t" in *team-roles/*) ;; *) return 0 ;; esac
  { printf '%s%s\n' "${gb_t%%$'\n'*}" "$2"; printf '%s' "${gb_t#*$'\n'}"; } > "$1"
}

# The map: ordinals in file order, K = their count; ordinals must be unique.
ORD="$(awk -F'\t' 'NF >= 2 && $1 != "" { print $1 }' "$MAP")"
K="$(printf '%s\n' "$ORD" | grep -c .)" || K=0
[ "$K" -gt 0 ] || grb_die "--map $MAP has no row; regenerate it with merge-adversarial-shards.sh --map <shard dir> or partition-document.sh --map" 3
dup="$(printf '%s\n' "$ORD" | sort | uniq -d | head -1)"
[ -z "$dup" ] || grb_die "--map $MAP repeats ordinal $dup; regenerate it with merge-adversarial-shards.sh --map <shard dir> or partition-document.sh --map" 3
ALLORD="$(printf '%s\n' "$ORD" | paste -sd, - | sed 's/,/, /g')"
# The cross shard line's cover is POSITIONAL, 1..K (rule-28 <ordinals>); a derived map's own ordinals are not.
COVER=""; i=1
while [ "$i" -le "$K" ]; do COVER="${COVER:+$COVER, }$i"; i=$((i + 1)); done

PROV=""; METHOD=""
if [ "$KIND" = adv ]; then
  if [ "$ROUND" = elicitation ]; then PREG="elicitation"; PSRC="$PROCF"; else PREG="adversary-pass"; PSRC="$ROLE"; fi
  PROV="$(awk -v r="<!-- BEGIN GENERATED: provenance-block/$PREG " 'index($0, r) == 1 { on = 1 } on { print } /<!-- END GENERATED: provenance-block/ { if (on) exit }' "$PSRC")"
  case "$PROV" in *"SKILL_INVOCATION_PROVENANCE v1"*"<!-- END GENERATED"*) ;; *) grb_die "no generated provenance-block/$PREG region in $PSRC; reinstall ai-dlc, or render it with sync-taught-schema.sh" 3 ;; esac
  if [ "$ROUND" = elicitation ]; then
    ESKILL="$(printf '%s\n' "$PROV" | sed -n 's/^skill:[[:space:]]*\([^[:space:]#]*\).*/\1/p' | head -1)"
    [ -n "$ESKILL" ] || grb_die "the provenance-block/elicitation region in $PSRC names no skill; reinstall ai-dlc, or render it with sync-taught-schema.sh" 3
    METHOD="Method: invoke \`/$ESKILL\` with the Skill tool, scoped to your part; it supplies the method. Record findings and edit nothing."
  fi
  FOCUS_TXT="$(cat "$FOCUS")"
  GATED_TXT=""; [ -z "$GATED" ] || GATED_TXT="$(cat "$GATED")"
fi

if [ "$ROUND" = elicitation ]; then HDR="elicitation"; else HDR="convergence"; fi
SUBJ_LABEL="$ART"; STEPWORD="$HDR"
PRIORBLK=""; [ -z "$PRIOR" ] || PRIORBLK="Pass $PASS reviews the REPAIR, not the document again. Read these prior records first:$PRIOR
"
# A files-axis PART shard of a later pass reviews its story WHOLE when the story is unchanged since the previous pass.
# The previous pass record is taken from the --prior paths themselves: the one whose basename is *-adversarial-p<k>.md
# with the highest k below --pass (the engine's predecessor is the highest existing k < M, never literal M-1). With no
# such prior there is no sentence.
PREDREC=""; PREDK=-1
while IFS= read -r grb_p; do
  grb_b="${grb_p##*/}"
  case "$grb_b" in *-adversarial-p*.md) ;; *) continue ;; esac
  grb_k="${grb_b##*-adversarial-p}"; grb_k="${grb_k%.md}"
  case "$grb_k" in ''|*[!0-9]*) continue ;; esac
  if [ $((10#$grb_k)) -lt $((10#$PASS)) ] && [ $((10#$grb_k)) -gt "$PREDK" ]; then PREDK=$((10#$grb_k)); PREDREC="$grb_p"; fi
done <<GRB_PRIOR
$PRIOR
GRB_PRIOR
WHOLEBLK=""
[ -z "$PREDREC" ] || WHOLEBLK="Your story is reviewed WHOLE, not only the repair, when it is unchanged since the previous pass. Decide it this way: read the previous pass record \`$PREDREC\` (one of the prior records above) and its \`artifact_sha:\` line, a list of \`<stem>@<sha>\` or \`<stem>=<sha>\` pairs; take the pair whose \`<stem>\` is your story file's basename without \`.md\`; run \`shasum -a 256 <your story file>\` as one read-only Bash call. When the two shas match, the story is unchanged: review the WHOLE story, not only the repair. When they differ, or your stem has no pair, review the repair."

grb_adv_tail() { # $1 deliverable path, $2 shard value
  cat <<EOF

Record shape: the merge's grammar is the contract (\`merge-adversarial-shards.sh\` header: FINDING GRAMMAR and THE FINDING ID). Write the header EARLY: the title line, the \`shard:\` line, then the provenance block. Each finding is a \`### \` heading inside \`## Findings\` with an UPPERCASE severity word; on the convergence axis each CRITICAL or MAJOR finding carries its id. You are a SHARD: write the literal \`NOT_ACCESSIBLE\` for tool_use_id, \`mode: subagent\`, \`lead_role: $STEP\`; delete each line's trailing \` #\` comment because the merge reads every value literally. Fill \`invoked_at\` with the real UTC time and the counts truthfully.

$PROV

Write the deliverable with Write or Edit, never Bash. Once you have finished, and only then, close with ONE Bash call: \`scripts/ai-dlc/wait-for-deliverable.sh --mark $1 $STEPWORD adversary $2 findings=<n>\` where <n> is the number of \`### \` findings you wrote.
EOF
}

grb_write_adv() { # $1 ordinal-or-cross, $2 shard value, $3 subject text
  f="$OUTD/$1.brief"
  {
    echo "You are an AI/DLC ADVERSARIAL $ROUND shard for sprint $SPRINT's $SUBJ_LABEL ($AXIS axis, pass $PASS).$ADV_SENT"
    [ -z "$METHOD" ] || { echo; echo "$METHOD"; }
    echo
    echo "Deliverable: $SDIR/$1.md"
    echo "shard: $2"
    echo "role: $ROLE_NAME"
    echo
    printf '%s\n' "$3"
    echo
    echo "Review focus: $FOCUS_TXT"
    [ -z "$PRIORBLK" ] || { echo; printf '%s' "$PRIORBLK"; }
    [ -z "$PRIORBLK" ] || [ -z "$WHOLEBLK" ] || [ "$AXIS" != files ] || [ "$1" = cross ] || { echo; printf '%s\n' "$WHOLEBLK"; }
    [ -z "$GATED_TXT" ] || { echo; printf '%s\n' "$GATED_TXT"; }
    grb_adv_tail "$SDIR/$1.md" "$2"
  } > "$f"
  grb_keep_sent "$f" "$ADV_FULL"
}

# ONE OWNER PER FINDING: a cross.txt token must not also sit in a part's <ordinal>.txt (compared by `<file>.md#<id>`), or
# a part remediator and the lane or fan-in both repair it. Both runs judge it.
if [ "$KIND" = rep ] && [ -s "$FIND/cross.txt" ]; then
  XDUP=""
  for o in $ORD; do
    [ -s "$FIND/$o.txt" ] || continue
    while IFS= read -r ln; do
      tok="${ln%% *}"; tb="${tok##*/}"; [ -n "$tb" ] || continue
      c="$(sed 's/ .*//; s@.*/@@' "$FIND/$o.txt" | grep -cxF -- "$tb")" || c=0
      [ "$c" -eq 0 ] || XDUP="${XDUP}${XDUP:+; }$tok in $o.txt"
    done < "$FIND/cross.txt"
  done
  XFIX="delete it from the part's file"
  [ -z "$PLANF" ] || XFIX="delete the token from the part's file, or from cross.txt if the part already repaired it"
  [ -z "$XDUP" ] || grb_die "a cross.txt finding is also listed in a part's findings file: $XDUP; a cross finding is routed to one lane or the fan-in, never to a part: $XFIX" 3
fi

if [ -n "$PLANF" ]; then
  # The CROSS NOTE for the lane and fan-in briefs: name, pass and path copied from the parallel join's plan, never inferred.
  [ -f "$PLANF" ] || grb_die "--plan-file '$PLANF' is not a file; pass the PLAN-FILE: path the parallel join printed (<shard dir>/.join-plan)"
  LA="$(awk '$1 == "LANE-ARTIFACT:" && $3 == "--pass" && NF == 4 { print $2 " " $4; exit }' "$PLANF")"
  [ -n "$LA" ] || grb_die "--plan-file $PLANF has no 'LANE-ARTIFACT: <name> --pass <M>' line (a lane round's own join or a record-mode join opens no lane round)" 3
  LNAME="${LA% *}"; LPASS="${LA#* }"
  case "$LPASS" in ''|*[!0-9]*) grb_die "--plan-file $PLANF: LANE-ARTIFACT pass '$LPASS' is not numeric; pass the .join-plan the parallel join wrote, unedited" 3 ;; esac
  LPATH="$(awk '$1 == "LANE-ARTIFACT-PATH:" { print $2; exit }' "$PLANF")"
  [ -s "$FIND/cross.txt" ] || grb_die "no cross shard findings: $FIND/cross.txt is absent or empty; a round with no cross findings needs no --plan-file run" 3
  # EXACTLY ONE OWNER: every cross.txt token must be the key of exactly one CROSS item of the plan (a LANE-ITEM or a FANIN line),
  # compared by `<file>.md#<id>` so a bare route key and a path-qualified token are one finding.
  OWN="$(awk '$1 == "LANE-ITEM:" && $3 == "CROSS:" { print $4 } $1 == "FANIN:" && $2 == "CROSS:" { print $3 }' "$PLANF" | sed 's@.*/@@')"
  BADOWN=""
  while IFS= read -r ln; do
    tok="${ln%% *}"; [ -n "$tok" ] || continue
    tb="${tok##*/}"
    c="$(printf '%s\n' "$OWN" | grep -cxF -- "$tb")" || c=0
    [ "$c" -eq 1 ] || BADOWN="${BADOWN}${BADOWN:+; }$tok has $c owner line(s)"
  done < "$FIND/cross.txt"
  [ -z "$BADOWN" ] || grb_die "--plan-file $PLANF: a cross finding needs exactly one CROSS item in the plan (a LANE-ITEM or FANIN line): $BADOWN; the route file the first run wrote was overwritten or deleted before the join: re-run the FIRST gen-round-briefs run (without --plan-file) and the join, or brief each cross finding by hand as _gate-procedures.md 'Adversarial repair dispatch' says for a lead-written route file" 3
  LCNT="$(awk '$1 == "LANE-COUNT:" { print $2; exit }' "$PLANF")"; case "$LCNT" in ''|*[!0-9]*) LCNT=0 ;; esac
  if [ "$LCNT" -gt 0 ]; then STALE_WHO="the bytes from BEFORE the parallel part repairs, and the lane remediators' edits come after those: they are two rounds of edits stale"
  else STALE_WHO="the bytes from BEFORE the parallel part repairs: they are one round of edits stale (this round has no lane remediators)"; fi
  {
    echo "CROSS NOTE of the AI/DLC $ART repair (sprint $SPRINT, $AXIS axis, pass $LPASS): append this text to the brief of every lane remediator and of the fan-in remediator whose plan lines carry a \`CROSS:\` item. The plan line owns each cross finding; no cross.md repair deliverable exists and no separate agent writes one (each token's source is the adversary pass's cross shard record, \`shards/<stem>-p<M>/cross.md\`, the token's directory)."
    echo
    echo "Each \`CROSS:\` item's key is a finding token \`<file>#<id>\`; read its full text in its source file (in \`offset\`/\`limit\` chunks of at most 16 KB, halving the limit when one is refused for size). These cross findings are listed in $FIND/cross.txt:"
    cat "$FIND/cross.txt"
    echo
    echo "The cross findings were written against $STALE_WHO. Before applying a CROSS item, run \`scripts/ai-dlc/validate-artifact-derivations.sh\` on each source file from the project root and re-derive every finding it reports STALE; re-read every finding's cited text in the current files before editing on it."
    echo "Each entry you write for a CROSS item carries a \`source:\` line naming that finding's token, so the join's CROSS-OPEN report closes it."
  } > "$OUTD/cross.brief"
  echo "gen-round-briefs: wrote cross.brief (the CROSS NOTE for the lane and fan-in briefs of the round $LNAME --pass $LPASS) under $OUTD"
  [ "$LCNT" -gt 0 ] && echo "lane join: scripts/ai-dlc/join-remediator-shards.sh --sprint $SPRINT --artifact $LNAME --pass $LPASS --artifact-path ${LPATH:-<LANE-ARTIFACT-PATH>} --since <ISO> --until <ISO>"
  exit 0
fi

PATHS=""
if [ "$KIND" = adv ]; then
  while IFS="$(printf '\t')" read -r o a b c; do
    [ -n "$o" ] || continue
    if [ "$AXIS" = files ]; then
      grb_write_adv "$o" "$o/$K $a" "Subject: ONE story file, $SUBJ/$a. Read it fully (in one Read; a file over 16 KB in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit), plus the locked-requirements block and the sources it cites. Cite ONLY your own ordinal in \`stories:\` lines; cross-story defects are the cross shard's job."
    else
      grb_write_adv "$o" "$o/$K $c" "Your span: lines $a-$b of the REAL document $DOC (read that range of the real file, read-only, never a copy; you may read the whole document for context, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit, but raise findings only on your span). Every finding carries exactly one \`sections:\` line citing ONLY your own ordinal ($o)."
    fi
    PATHS="$PATHS $SDIR/$o.md"
  done < "$MAP"
  if [ "$AXIS" = files ]; then CS="Subject: EVERY story file under $SUBJ (the whole map). Read them all (each in one Read; a file over 16 KB in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit). Raise cross-story defects only; every finding carries one \`stories:\` line citing two or more of the map ordinals ($ALLORD)."
  else CS="Subject: the whole document $DOC (read it in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit). Raise cross-section defects only; every finding carries one \`sections:\` line citing two or more of the map ordinals ($ALLORD)."; fi
  grb_write_adv cross "cross/$K g1/1 $COVER" "$CS"
  PATHS="$PATHS $SDIR/cross.md"
  FLAG="--shard-header $HDR"
else
  n=0
  while IFS="$(printf '\t')" read -r o a b c; do
    [ -n "$o" ] || continue
    [ -s "$FIND/$o.txt" ] || continue
    if [ "$AXIS" = files ]; then sv="$o/$K $a"; sub="Subject: ONE story file, $SUBJ/$a."; else sv="$o/$K $c"; sub="Subject: lines $a-$b of the REAL document $DOC."; fi
    {
      echo "You are one shard of the AI/DLC $ART repair (sprint $SPRINT, $AXIS axis, pass $PASS).$REP_SENT"
      echo
      echo "Deliverable: $SDIR/$o.md"
      echo "shard: $sv"
      echo "role: $ROLE_NAME"
      echo
      echo "$sub Apply ALL of these findings; read each finding's full text in its source file, in \`offset\`/\`limit\` chunks of at most 16 KB (the token is \`<file>#<id>\`):"
      cat "$FIND/$o.txt"
      echo
      echo "Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path."
    } > "$OUTD/$o.brief"
    grb_keep_sent "$OUTD/$o.brief" "$REP_FULL"
    PATHS="$PATHS $SDIR/$o.md"; n=$((n + 1))
  done < "$MAP"
  [ "$n" -gt 0 ] || grb_die "no shard has a findings file under $FIND; write <ordinal>.txt for each shard with findings, then rerun" 3
  FLAG=""
  if [ -s "$FIND/cross.txt" ]; then
    # The cross findings are never a part of this join: each becomes a `serial` row of the route file (join header 4d) with files `-`
    # unless the lead's own row already names the finding, so the join deals it to exactly one lane or to the fan-in.
    RF="$SDIR/.findings-partition"; RADD=0
    mkdir -p "$SDIR" || grb_die "cannot create $SDIR; pass a --shard-dir under a writable directory" 2
    if [ -f "$RF" ]; then [ "$(sed -n 1p "$RF")" = "# findings-partition v1" ] || grb_die "$RF exists and is not a findings-partition v1 file; its first line must read '# findings-partition v1'; fix the route file's header, or move it aside and rerun" 3
    else printf '# findings-partition v1\n' > "$RF" || grb_die "cannot write $RF; make --shard-dir writable and rerun" 2; fi
    while IFS= read -r ln; do
      tok="${ln%% *}"; [ -n "$tok" ] || continue
      tb="${tok##*/}"
      c="$(awk -F'\t' '$1 == "serial" { print $2 }' "$RF" | sed 's@.*/@@' | grep -cxF -- "$tb")" || c=0
      [ "$c" -eq 0 ] || continue
      printf 'serial\t%s\t-\n' "$tok" >> "$RF"; RADD=$((RADD + 1))
    done < "$FIND/cross.txt"
    echo "cross: $FIND/cross.txt is routed through $RF ($RADD row(s) added, files -); after this join prints PLAN-FILE, run again with --plan-file $SDIR/.join-plan"
  fi
fi

JOIN="scripts/ai-dlc/wait-for-deliverable.sh --complete${FLAG:+ $FLAG}$PATHS"
printf '%s\n' "$JOIN" > "$OUTD/join.cmd"
echo "gen-round-briefs: wrote $(ls "$OUTD"/*.brief | wc -l | tr -d ' ') brief(s) under $OUTD"
echo "join: $JOIN"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
grb_main "$@"
