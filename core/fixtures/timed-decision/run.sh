#!/usr/bin/env bash
# timed-decision/run.sh -- core/scripts/timed-decision.sh: what releases a record, and what never does.
#
# The predicate is a stub (lib/timed-stub.sh): a cell says what the transcript shows, and asserts what the program does
# with it. Every refused cell has its released twin in the same run.
. "$(dirname "$0")/../lib/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR CLAUDE_CODE_SESSION_ID

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$HERE/../lib/timed-stub.sh" || { echo "FIXTURE BROKEN: cannot source lib/timed-stub.sh" >&2; exit 2; }

SUBJECT=""
for c in "$HERE/../../scripts/timed-decision.sh" "$HERE/../../../scripts/ai-dlc/timed-decision.sh"; do
  [ -f "$c" ] && { SUBJECT="$(cd "$(dirname "$c")" && pwd)/timed-decision.sh"; break; }
done
[ -n "$SUBJECT" ] || { echo "SKIP: timed-decision: scripts/ai-dlc/timed-decision.sh is not installed yet; nothing was checked"; fx_skip_exit "$HERE"; }
echo "timed-decision: resolved subject = $SUBJECT"
echo "HERMETIC-CONSUMED core/scripts/timed-decision.sh"
PRED="${SUBJECT%/*}/validate-steering-budget.sh"
grep -q -e '--timed-proceed' "$PRED" 2>/dev/null || { echo "SKIP: timed-decision: $PRED has no --timed-proceed yet; nothing was checked"; fx_skip_exit "$HERE"; }
# PRE-WRAP GATE: a subject with neither half would run when sourced; exactly one half is respelled.
_h=0
grep -qxF 'td_main() {' "$SUBJECT" && _h=$((_h + 1))
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJECT" && _h=$((_h + 1))
case "$_h" in
  2) : ;;
  0) echo "SKIP: timed-decision: $SUBJECT predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$SUBJECT carries one half of the in-process wrap"; report_end timed-decision ;;
esac
grep -q "^td_own_words() {" "$SUBJECT" || { echo "SKIP: timed-decision: $SUBJECT does not tell a quoted entry from a reply yet; nothing was checked"; fx_skip_exit "$HERE"; }
inproc_load "$SUBJECT" || { echo "FIXTURE BROKEN: cannot load $SUBJECT" >&2; exit 2; }

W="$(mktemp -d "${TMPDIR:-/tmp}/timed-decision.XXXXXX")" || exit 2
trap 'rm -rf "$W"' EXIT
mkdir -p "$W/bin" "$W/p/.claude" "$W/p/docs/escalations" "$W/p/_bmad-output/gate-adjudication" "$W/h/.claude/projects/-other"
cp "$SUBJECT" "$W/bin/timed-decision.sh"; timed_stub "$W/bin"
timed_corpus "$W/p" "$W/h" || { echo "FIXTURE BROKEN: no transcript directory" >&2; exit 2; }
echo '{}' > "$W/h/.claude/projects/-other/other-1.jsonl"
PEND="$W/p/docs/escalations/pending.md"; HIST="$W/p/_bmad-output/operator-requests-history.md"; ANSW="$W/p/_bmad-output/operator-answers-history.md"; LOG="$W/log"

# td <args>: the program in process, in session SID (default this project's), over the stub; sets OUT, L1 and RC.
SID=s-1
td() {
  OUT="$(HOME="$W/h" CLAUDE_CODE_SESSION_ID="$SID" AI_DLC_PROJECT_ROOT="$W/p" STUB_LOG="$LOG" STUB_LINE="${LINE:-}" STUB_OUT="${SAYS:-}" \
    STUB_RC="${SAYRC:-2}" STUB_ACT="${ACTED:-}" inproc_run "$W/bin/timed-decision.sh" td_main "$@" 2>&1)"; RC=$?
  L1="${OUT%%$'\n'*}"
}
want() { # want <id> <rc> <first-line prefix> <what it proves>
  case "$RC:$L1" in "$2:$3"*) ok "$1: $4" ;; *) bad "$1: $4 -- got rc $RC: $OUT" ;; esac
}
NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
BADGE=$'1. go (Recommended) RESOLVE [HB-S9-1] [lead] x HOLD k SUPPRESS core 16 S9 cannot be undone'

{ timed_entry DP-9-1
  timed_entry DP-9-2 "**Reversed:** 2026-12-02T00:00:00Z"
  timed_entry DP-9-3 "**Filed at step:** deploy-validate.md"
  timed_entry DP-9-4 "**Irreversible act:** touch $W/ran" "**Act performer:** lead" "**Proceeds at:** $NOW"
  timed_entry DP-9-5 "**Irreversible act:** touch $W/fired" "**Act performer:** operator" "**Proceeds at:** $NOW"
  timed_entry DP-9-6 "**Irreversible act:** gh pr merge 12 --squash" "**Act performer:** lead" "**Proceeds at:** $NOW" \
    "**Act check:** $NOW MATCH gh pr merge 12 --squash" "**Act result:** $NOW rc=1"
  timed_entry DP-9-7
  timed_entry DP-9-9 "**Irreversible act:** touch $W/nine" "**Act performer:** lead" "**Proceeds at:** $NOW"
  timed_entry DP-9-10 "**Irreversible act:** deploy now" "**Act performer:** lead" "**Proceeds at:** $NOW" \
    "**Act check:** $NOW MATCH deploy now" "**Act result:** $NOW rc=1"
  timed_entry DP-9-8 "**Irreversible act:** touch $W/late" "**Act performer:** lead"
  printf '## [HB-S9-1] [lead] x\n**Status:** RESOLVED\n**Timed decision:** DP-9-1\n\n## S9 waiver\n**Status:** SUPPRESSED\n**Suppresses:** [core] 16 \342\200\224 y\n**Timed decision:** DP-9-7\n'
} > "$PEND"
cp "$PEND" "$W/pend"

echo "timed-decision: verify"
LINE="$BADGE" td verify DP-9-1 --release ENTRY '## [HB-S9-1] [lead] x'; want v1 0 "MATCH " "a decision shown, waited out and dated by its own call releases the entry it names"
case "$(cat "$LOG")" in *"--binds-badged RESOLVE [HB-S9-1] [lead] x --acted-path timed-decision.sh proceed DP-9-1"*) ok "v1b: the whole header is bound to the (Recommended) line and the act is the proceed call" ;; *) bad "v1b: $(cat "$LOG")" ;; esac
LINE="$BADGE" td verify DP-9-7 --release ENTRY 'S9 waiver'; want v2 0 "MATCH " "a suppression is bound by catalog, check and sprint"
LINE="1. go (Recommended) RESOLVE [HB-S9-1]" td verify DP-9-1 --release ENTRY '[HB-S9-1] [lead] x'; want v3 2 "NOMATCH-UNBOUND" "part of the header does not release it"
LINE="$BADGE" td verify DP-9-1 --release HOLD ''; want v4 2 "TIMED-UNBOUND" "an empty target is refused"
LINE="$BADGE" td verify DP-9-2 --release HOLD k; want v5 2 "TIMED-REVERSED" "a reversed decision releases nothing again"
LINE="$BADGE" td verify DP-9-3 --release HOLD k; want v6 2 "TIMED-INCOMPLETE" "a decision filed at deploy-validate.md with no undo command is irreversible and names no act"
LINE="$BADGE" ACTED="2199-01-01T00:00:00Z" td verify DP-9-1 --release HOLD k; want v7 2 "TIMED-NOT-PROCEEDED" "an act the transcript does not date is no release"
printf 'timed_decision: DP-9-1\n' > "$W/p/_bmad-output/gate-adjudication/n.authorization.md"
LINE="$BADGE AUTHORIZE n" td verify DP-9-1 --release AUTHORIZE n; want v8 2 "TIMED-REUSED" "one decision releases one record"
rm "$W/p/_bmad-output/gate-adjudication/n.authorization.md"

echo "timed-decision: what cannot be asked"
LINE="$BADGE" SAYS="NOMATCH-TRANSCRIPT-PRUNED" td verify DP-9-1 --release HOLD k; want u1 3 "TIMED-UNVERIFIABLE" "a pruned transcript is unverifiable, for the reader to judge"
LINE="$BADGE" SAYS="NOMATCH-TRANSCRIPT-PRUNED" td verify DP-9-1 --release HOLD k --closed; want u2 2 "TIMED-UNVERIFIABLE" "the same under --closed is a refusal"
LINE="$BADGE" SAYS="unknown arg: --timed-proceed" SAYRC=1 td verify DP-9-1 --release HOLD k; want u3 3 "TIMED-UNVERIFIABLE" "a predicate without the mode is unverifiable"
SID=other-1; LINE="$BADGE" td verify DP-9-1 --release HOLD k; want u4 3 "TIMED-UNVERIFIABLE the transcript directory -other is another project's" "a session of another project releases nothing here"; SID=s-1

echo "timed-decision: the operator's messages"
printf '# Operator Requests\n\n## 2026-12-01T10:10:00Z -- (typed)\n- Session: s-1\n- Pending decision: DP-9-1\n\n```text\nStrike LR-S9-1\n## not a heading\n```\n\n' > "$HIST"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="Confirm LR-S9-1" td verify DP-9-1 --release Confirm LR-S9-1
want o1 4 "TIMED-ANSWERED 2026-12-01T10:10:00Z" "a typed reply inside the window is the answer"
case "$OUT" in *$'\nBODY Strike LR-S9-1\nBODY ## not a heading') ok "o1b: its body is handed over whole" ;; *) bad "o1b: $OUT" ;; esac
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="HOLD k" td verify DP-9-7 --release HOLD k; want o2 2 "NOMATCH-OPERATOR-SPOKE" "a reply tagged for another decision answers nothing here"
LATE='MATCH 2026-12-01T10:00:00Z 2026-12-01T10:35:00Z 2026-12-01T10:36:00Z\nLATE-OPERATOR-RECORD 2026-12-01T12:00:03Z'
said() { printf '## %s -- (typed)\n- Session: s-1\n%s\n```text\n%s\n```\n\n' "$1" "$2" "$3"; }   # said <ts> <tag line or empty> <text>
TAG=$'- Pending decision: DP-9-1\n'; NOTED='**Late answer:** 2026-12-01T12:05:00Z -- (typed)'
said 2026-12-01T12:00:00Z "" 'status?' > "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k
if [ "$RC" = 0 ] && [ "${OUT#*$'\n'}" = "LATE-OPERATOR-RECORD 2026-12-01T12:00:03Z 2026-12-01T12:00:00Z -- (typed)" ]; then ok "o3: a later message naming no decision keeps the release and is printed for the lead to read"; else bad "o3: rc $RC $OUT"; fi
said 2026-12-01T12:05:00Z "$TAG" 'DP-9-1: no' >> "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o4 2 "TIMED-LATE-ANSWER" "a tagged reply is found behind an untagged one"
awk -v n="$NOTED" '{ print } /^\*\*Veto window:.*DP-9-1$/ { print n }' "$W/pend" > "$PEND"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o5 2 "TIMED-LATE-ANSWER" "a reply that is not the recommended literal cannot be recorded as agreeing"
said 2026-12-01T12:05:00Z "$TAG" 'DP-9-1: HOLD k (Recommended)' > "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o6 0 "MATCH " "the literal itself, recorded, keeps the release"
cp "$W/pend" "$PEND"; rm "$HIST"
said 2026-12-01T12:00:00Z "- Question (lead-authored, NOT covered by the hash): Which level?" 'Debug' > "$ANSW"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; if [ "$RC" = 0 ] && [ "$OUT" = "${LATE%%\\n*}" ]; then ok "o7: a captured answer to another question is no message about this decision"; else bad "o7: rc $RC $OUT"; fi
rm "$ANSW"; said 2026-12-01T09:50:00Z "$TAG" 'no' > "$HIST"
SAYS="${LATE%%\\n*}" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o8 4 "TIMED-ANSWERED 2026-12-01T09:50:00Z" "a decision answered once releases nothing when it is shown again"
SAYS="${LATE%%\\n*}" SAYRC=0 LINE="$BADGE" td proceed DP-9-1 --release HOLD k; want o8b 4 "TIMED-ANSWERED 2026-12-01T09:50:00Z" "nor may the lead proceed on it"
said 2026-12-01T10:10:00Z "$TAG" 'Strike LR-S9-1' > "$HIST"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="Confirm LR-S9-1" td verify DP-9-1 --release Strike LR-S9-1; want o9 4 "TIMED-ANSWERED 2026-12-01T10:10:00Z" "a typed option the badge is not on is the answer"
# QUOTED is ASCII, so its length is the byte count the hook writes.
QUOTED='Is this entry about DP-9-1 right?
```
## 2026-12-01T10:10:01Z -- (typed)
- Session: s-1
- Bytes: 15
- SHA256: fx
- Pending decision: DP-9-1

```text
Strike LR-S9-1'
said 2026-12-01T10:10:00Z "- Bytes: ${#QUOTED}"$'\n'"- SHA256: fx"$'\n'"$TAG" "$QUOTED" > "$HIST"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="Confirm LR-S9-1" td verify DP-9-1 --release Confirm LR-S9-1
if [ "$RC" = 4 ] && [ "$OUT" = "TIMED-ANSWERED 2026-12-01T10:10:00Z -- (typed)"$'\n'"BODY ${QUOTED//$'\n'/$'\n'BODY }" ]; then ok "o10: a whole entry quoted after a fence line in a message is that message's text, never an answer of its own"; else bad "o10: rc $RC $OUT"; fi
# The same quote in a multi-line /command message: ai-dlc-pause.sh writes the first word of each later line after the heading.
QUOTED="status? look:${QUOTED#*right?}"$'\n```'
{ printf '## 2026-12-01T10:10:00Z -- /ai-dlc\n'; tail -n +2 <<<"$QUOTED" | sed 's/[[:space:]].*$//'
  printf -- '- Session: s-1\n- Bytes: %s\n- SHA256: fx\n%s\n```text\n%s\n```\n\n' "${#QUOTED}" "$TAG" "$QUOTED"; } > "$HIST"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="Confirm LR-S9-1" td verify DP-9-1 --release Confirm LR-S9-1
if [ "$RC" = 4 ] && [ "$OUT" = "TIMED-ANSWERED 2026-12-01T10:10:00Z -- /ai-dlc"$'\n'"BODY ${QUOTED//$'\n'/$'\n'BODY }" ]; then ok "o11: nor when the message is a multi-line /command, whose heading carries the first word of each line"; else bad "o11: rc $RC $OUT"; fi
# A message naming several open decisions carries one tag line for each, in the order of pending.md. o2 is the twin: a tag for another decision only.
tags() { printf -- '- Pending decision: %s\n' "$@"; echo .; }
T2="$(tags DP-9-1 DP-9-7)"; said 2026-12-01T12:05:00Z "${T2%.}" 'DP-9-1 and DP-9-7: no, leave both' > "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o12 2 "TIMED-LATE-ANSWER 2026-12-01T12:05:00Z" "a late reply naming two decisions answers the first of them"
T2="$(tags DP-9-4 DP-9-1 DP-9-7)"; said 2026-12-01T10:10:00Z "${T2%.}" 'no to DP-9-4, DP-9-1 and DP-9-7' > "$HIST"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="$BADGE" td proceed DP-9-1 --release HOLD k
if [ "$RC" = 4 ] && [ "$OUT" = "TIMED-ANSWERED 2026-12-01T10:10:00Z -- (typed)"$'\n''BODY no to DP-9-4, DP-9-1 and DP-9-7' ]; then ok "o13: a reply naming three answers the middle one, with its body"; else bad "o13: rc $RC $OUT"; fi
cp "$W/pend" "$PEND"; rm "$HIST"

echo "timed-decision: an entry quoted in a message"
# hent <ts> <command> <body> [<count>]: one entry as the capture hooks write it; the bodies are ASCII, so a length is a byte count. fin: its text as pasted.
hent() { printf '## %s -- %s\n- Session: s-1\n%s- Bytes: %s\n- SHA256: %064d\n%s\n```text\n%s\n```\n\n' "$1" "$2" "${HPRE:-}" "${4:-${#3}}" 0 "${HTAG:-}" "$3"; }
pre() { local l; while IFS= read -r l; do printf '%s %s\n' "$1" "$l"; done; }   # pre <letter>: stdin as records of that letter
QA="$W/p/_bmad-output/q"; mkdir -p "$QA"; QR="$QA/operator-requests-history.md"; QN="$QA/operator-answers-history.md"
E1="$(hent 2026-12-01T01:00:00Z '(typed)' 'first words')"; EM="$(hent 2026-12-01T01:30:00Z '(typed)' 'no, revert it')"; EX="${E1/first words/First words}"
EA="$(HPRE=$'- Tool-use: t1\n- Question (lead-authored, NOT covered by the hash): Which level?\n' hent 2026-12-01T01:10:00Z AskUserQuestion Debug)"
{ hent 2026-12-01T01:05:00Z AskUserQuestion 'Info'; printf '%s\n\n' "$EA"; hent 2026-12-01T01:15:00Z AskUserQuestion $'why\n```\n'"$(hent 2026-12-01T08:00:00Z '(typed)' 'real')"$'\nend' 7; } > "$QN"
{ printf '# Operator Requests\n\n---\n\n%s\n\n' "$E1"
  hent 2026-12-01T02:00:00Z '(typed)' "see"$'\n'"$E1"$'\n\nand\n```\n'"$E1"$'\n```\nthanks'
  hent 2026-12-01T03:00:00Z '(typed)' "$EM"$'\nmid\n'"$EX"$'\nend'
  hent 2026-12-01T04:00:00Z '(typed)' "$EA"$'\nlower it'
  hent 2026-12-01T05:00:00Z '(typed)' "$E1"$'\nmid\n'"$E1"$'\ntail' 7
  hent 2026-12-01T06:00:00Z '(typed)' $'look\n```\n'"$E1"$'\nend' 7
  hent 2026-12-01T08:00:00Z '(typed)' 'real'
  printf '## 2026-12-01T09:00:00Z -- (typed)\n- Session: s-1\n- Bytes: 40\n- SHA256: 0\n\n```text\ncut of\n'
  hent 2026-12-01T10:00:00Z '(typed)' 'the reply after it'; } > "$QR"
td entries "$QR"; QO="$OUT"
rec() { awk -v h="H 2026-12-01T$1:00:00Z -- (typed)" '/^H / { on = ($0 == h) } on && /^[HXBQ]/' <<<"$QO"; }   # rec <HH>: the records of one entry, less its field lines
qis() { # qis <cell> <HH> <expected records after H> <what it shows>
  local w="H 2026-12-01T$2:00:00Z -- (typed)"$'\n'"$3"
  if [ "$RC" = 0 ] && [ "$(rec "$2")" = "$w" ]; then ok "$1: $4"; else bad "$1: rc $RC, want [$w] got [$(rec "$2")]"; fi
}
Q1="$(pre Q <<<"$E1")"
qis q1 02 "B see"$'\n'"$Q1"$'\nQ \nB and\nB ```\n'"$Q1"$'\nB ```\nB thanks' "an earlier entry quoted in a message, bare or inside a fence, is marked and the operator's own lines are kept"
qis q2 03 "$(pre B <<<"$EM"$'\nmid\n'"$EX"$'\nend')" "an entry that never stood in the history, and a quote altered by one byte, are the operator's words"
qis q3 04 "$(pre Q <<<"$EA")"$'\nB lower it' "a captured answer quoted in a request is found in the other history"
qis q4 05 "X 2026-12-01T05:00:00Z -- (typed)"$'\n'"$Q1"$'\nB mid\n'"$Q1"$'\nB tail' "the first quote inside a malformed entry is marked too, and the body goes on to its own fence"
qis q5 06 "X 2026-12-01T06:00:00Z -- (typed)"$'\nB look\n'"$Q1" "a quote left where an entry would stand, after a malformed one, is no entry"
qis q6 08 "B real" "a real entry stays one although the other history holds a copy of it inside a malformed answer"
# THE LIMIT, pinned: an entry cut off before its closing fence takes the entry after it into its body.
qis q7 09 "X 2026-12-01T09:00:00Z -- (typed)"$'\n'"$(pre B <<<"cut of"$'\n'"$(hent 2026-12-01T10:00:00Z '(typed)' 'the reply after it' | sed '/^```$/d')")" "LIMIT: the reply after an entry cut off before its closing fence is read as body and not listed"
td own-words "$QR" "$QN" <<<"keep"$'\n'"$E1"$'\n\n'"$EM"$'\n'"$EA"$'\nthis'
if [ "$RC" = 0 ] && [ "$OUT" = "B keep"$'\n'"$Q1"$'\nQ \n'"$(pre B <<<"$EM")"$'\n'"$(pre Q <<<"$EA")"$'\nB this\nZ' ]; then ok "w1: a message not yet recorded is split into the operator's lines and the entries it quotes from either history"; else bad "w1: rc $RC $OUT"; fi
td own-words "$QA/none.md" "$QN" <<<"$E1"$'\n'"$EA"$'\nyes'
if [ "$RC" = 0 ] && [ "$OUT" = "$(pre B <<<"$E1")"$'\n'"$(pre Q <<<"$EA")"$'\nB yes\nZ' ]; then ok "w2: a missing history holds no entry, and the other one is still read"; else bad "w2: rc $RC $OUT"; fi
# lock <file>: a regular file this user cannot read. A user for whom mode 000 is still readable gets a directory there, and a line that says so.
lock() { chmod 000 "$1"; [ ! -r "$1" ] || { echo "  NOTE  mode 000 is readable for this user: $1 is a directory instead, so the read-permission half of this cell is not tested"; rm -f "$1"; mkdir "$1"; }; }
unlock() { if [ -d "$1" ]; then rm -r "$1"; else chmod 644 "$1"; rm "$1"; fi; }
lock "$QN"
td entries "$QR"; if [ "$RC" = 1 ] && [ -z "$OUT" ]; then ok "x1: with the other history there and its read permission gone, the list q1 to q7 read fails"; else bad "x1: rc $RC $OUT"; fi
unlock "$QN"; mkdir "$QN"
td own-words "$QR" "$QN" <<<"yes"; if [ "$RC" = 1 ] && [ -z "$OUT" ]; then ok "x2: and so does the split w1 read, over a history that is no file"; else bad "x2: rc $RC $OUT"; fi
said 2026-12-01T12:05:00Z "$TAG" 'DP-9-1: no' > "$HIST"; echo x > "$ANSW"; lock "$ANSW"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want x3 3 "TIMED-UNVERIFIABLE $ANSW cannot be read" "a decision is not released over a history that cannot be read"
unlock "$ANSW"; unlock "$QN"; rm "$HIST"

# What a reader does with the operator's own words beside a quoted entry: the words alone decide, and a made-up entry is among them.
reply() { { printf '%s\n\n' "$E1"; HTAG="$TAG" hent "2026-12-01T$1:00Z" '(typed)' "$2"; } > "$HIST"; }   # reply <HH:MM> <body>
awk -v n="$NOTED" '{ print } /^\*\*Veto window:.*DP-9-1$/ { print n }' "$W/pend" > "$PEND"
reply 12:05 'HOLD k (Recommended)'$'\n\n'"$E1"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o14 0 "MATCH " "a late reply that is the recommended literal and an earlier entry quoted under it agrees"
reply 12:05 'HOLD k (Recommended)'$'\n\n'"$EM"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-1 --release HOLD k; want o15 2 "TIMED-LATE-ANSWER" "the same reply over an entry that never stood in the history does not"
cp "$W/pend" "$PEND"; reply 10:10 'Theirs'$'\n\n'"$E1"; O_D="$(printf '%064d' 7)"
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T10:10:02Z" LINE="PULL Keep $O_D" td verify DP-9-1 --release PULL Keep "$O_D"
if [ "$RC" = 4 ] && [ "$(grep '^BODY .' <<<"$OUT")" = "BODY Theirs" ]; then ok "o16: a one-word reply over a quoted entry is handed on as one line of text, which is what apply.sh counts"; else bad "o16: rc $RC $OUT"; fi
rm "$HIST"

echo "timed-decision: proceed and pre-act"
SAYS="NOMATCH-EARLY 2026-12-01T10:00:00Z" td proceed DP-9-1 --release HOLD k
if [ "$RC" = 2 ] && cmp -s "$PEND" "$W/pend"; then ok "p1: a refused proceed exits non-zero and writes nothing"; else bad "p1: rc $RC $OUT"; fi
LINE="$BADGE" td proceed DP-9-1; want p2n 1 "timed-decision: proceed needs --release" "a proceed that names no release is refused"
LINE="$BADGE" td proceed DP-9-1 --release HOLD other; want p2w 2 "NOMATCH-UNBOUND" "a (Recommended) line without the literal is refused before the lead acts"
LINE="$BADGE" td proceed DP-9-1 --release RESOLVE '[HB-S9-1]'; want p2h 2 "TIMED-UNBOUND" "part of a header names no entry"
cp "$PEND" "$W/pre"; LINE="$BADGE" td proceed DP-9-1 --release NONE; LINE="$BADGE" td verify DP-9-1 --release HOLD k
want p2u 2 "TIMED-UNBOUND DP-9-1 proceeded with --release NONE" "a decision proceeded on as unread releases no record"
LINE="$BADGE ROUTE retro S9" td verify DP-9-1 --release ROUTE retro S9; want p2x 2 "TIMED-UNBOUND DP-9-1 proceeded with --release NONE" "nor does it route a sprint"
LINE="$BADGE" td proceed DP-9-5 --release NONE; want p2y 2 "TIMED-UNBOUND the gate reads DP-9-5" "NONE is refused where the gate reads the decision"
grep -q '^\*\*Proceeded:\*\* ' "$PEND" && ok "p2v: it did proceed" || bad "p2v: $OUT"; cp "$W/pre" "$PEND"
LINE="$BADGE" td proceed DP-9-1 --release RESOLVE '## [HB-S9-1] [lead] x'; want p2 0 "MATCH " "proceed after the window with the literal its record needs"
if [ "$(grep -c '^\*\*Proceeded:\*\* ' "$PEND")" = 1 ] && [[ "$(grep -A2 'Veto window:.*DP-9-1$' "$PEND")" == *$'\n''**Proceeded:** '* ]]; then ok "p2b: it is recorded once, in that decision's entry"; else bad "p2b: $(grep -n 'Proceeded' "$PEND")"; fi
LINE="$BADGE" td proceed DP-9-1 --release HOLD k; want p2c 2 "TIMED-SPENT" "a second proceed is refused, so the act keeps its first date"
LINE="$BADGE" td proceed DP-9-4 --release HOLD k; want p3 2 "TIMED-WRONG-MODE" "proceed does not release an act that cannot be undone"
LINE="$BADGE" td pre-act DP-9-4 -- "touch $W/other"; want a1 2 "TIMED-UNBOUND" "a command other than the named act is refused"
LINE="$BADGE" td pre-act DP-9-5 -- "touch $W/fired"; want a2 2 "TIMED-NOT-LEADS" "an act the operator performs is never released to the lead"
LINE="$BADGE" td pre-act DP-9-4 -- touch "$W/ran"; want a2b 1 "timed-decision: -- belongs to pre-act and takes the act as ONE" "an act split into words is refused, whatever the words join to"
LINE="$BADGE" td pre-act DP-9-4 -- "touch $W/ran"; want a3 0 "MATCH " "the named act is checked and run"
if [ -e "$W/ran" ] && [ ! -e "$W/other" ] && [ ! -e "$W/fired" ] && grep -q '^\*\*Act check:\*\* .* MATCH touch ' "$PEND" && grep -q '^\*\*Act result:\*\* .* rc=0$' "$PEND"; then ok "a3b: only that act ran, and its check and result are recorded"; else bad "a3b: $(ls "$W")"; fi
case "$(tail -1 "$LOG")" in "--transcript $TIMED_DIR/s-1.jsonl "*--acted-path*) bad "a3c: the check carried an act marker" ;; "--transcript $TIMED_DIR/s-1.jsonl "*) ok "a3c: it reads the acting session's own transcript, with no act marker" ;; *) bad "a3c: $(tail -1 "$LOG")" ;; esac
LINE="$BADGE" td pre-act DP-9-4 -- "touch $W/ran"; want a4 2 "TIMED-SPENT" "one decision releases one act"
LINE="$BADGE" td pre-act DP-9-8 -- "touch $W/late"
if [ "$RC" = 2 ] && [ ! -e "$W/late" ] && [ "${L1#TIMED-STALE}" != "$L1" ]; then ok "a4b: an act due more than 24 hours ago is not run"; else bad "a4b: rc $RC $OUT"; fi
said 2026-12-01T12:00:00Z "" 'status?' > "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-4 --release HOLD k
if [ "$RC" = 0 ] && [ "${OUT#*$'\n'}" = "LATE-OPERATOR-RECORD 2026-12-01T12:00:03Z 2026-12-01T12:00:00Z -- (typed)" ]; then ok "a6: a message after an act already performed is printed and the release stands"; else bad "a6: rc $RC $OUT"; fi
SAYS="NOMATCH-OPERATOR-SPOKE 2026-12-01T12:00:03Z" LINE="$BADGE" td pre-act DP-9-9 -- "touch $W/nine"
if [ "$RC" = 2 ] && [ ! -e "$W/nine" ] && [ "${L1#NOMATCH-OPERATOR-SPOKE}" != "$L1" ]; then ok "a6b: the same message before the act refuses it"; else bad "a6b: rc $RC $OUT"; fi
T2="$(tags DP-9-9 DP-9-10)"; said 2026-12-01T12:05:00Z "${T2%.}" 'DP-9-9 and DP-9-10: do neither' > "$HIST"
LINE="$BADGE" td pre-act DP-9-9 -- "touch $W/nine"
if [ "$RC" = 2 ] && [ ! -e "$W/nine" ] && case "$OUT" in "TIMED-ANSWERED 2026-12-01T12:05:00Z "*$'\nBODY DP-9-9 and DP-9-10: do neither\n'*) true ;; *) false ;; esac; then ok "a6d: a recorded reply naming this act's decision and a later one refuses the act, which does not run"; else bad "a6d: rc $RC, act ran: $([ -e "$W/nine" ] && echo yes || echo no): $OUT"; fi
said 2026-12-01T12:05:00Z "${TAG/9-1/9-4}" 'undo it' > "$HIST"
SAYS="$LATE" SAYRC=0 LINE="$BADGE" td verify DP-9-4 --release HOLD k; case "$RC:$OUT" in 0:*"LATE-OPERATOR-RECORD 2026-12-01T12:05:00Z 2026-12-01T12:05:00Z -- (typed)"*"BODY undo it"*) ok "a6c: a reply to it is printed with its body" ;; *) bad "a6c: rc $RC $OUT" ;; esac
rm "$HIST"
mkdir "$W/gh"; printf '#!/usr/bin/env bash\nexit 0\n' > "$W/gh/gh"; chmod +x "$W/gh/gh"
PATH="$W/gh:$PATH" LINE="$BADGE" td pre-act DP-9-6 -- "gh pr merge 12 --squash"; want a5 0 "MATCH " "a merge that failed may be retried under its own decision"

echo "timed-decision: arm"
LINE="$BADGE" td arm --since-gate 2199-01-01T00:00:00Z; want r1 0 "TIMED-ARM: EXAMINED NOTHING" "nothing came due"
LINE="$BADGE" td arm --since-gate "${NOW%%T*}T00:00:00Z"
if [ "$RC" = 0 ] && case "$OUT" in *"OK: DP-9-4"*"OK: DP-9-6"*"OK: DP-9-9"*"ACT-FAILED: DP-9-10 "*"a further try needs a new decision"*"TIMED-ARM: OK -- 5 "*"for 1, a failed act"*) true ;; *) false ;; esac; then ok "r2: acts dated by the transcript pass, and a failed act is reported as one"; else bad "r2: rc $RC $OUT"; fi
LINE="$BADGE" ACTED="2199-01-01T00:00:00Z" td arm --since-gate "${NOW%%T*}T00:00:00Z"
if [ "$RC" = 1 ] && case "$OUT" in *"FAIL: DP-9-4 TIMED-NOT-PROCEEDED"*) true ;; *) false ;; esac; then ok "r3: a typed **Act check:** line the transcript does not bear out fails"; else bad "r3: rc $RC $OUT"; fi

echo "timed-decision: the program"
cell() { HOME="$W/h" CLAUDE_CODE_SESSION_ID=s-1 AI_DLC_PROJECT_ROOT="$W/p" "$@" verify DP-9-2 --release HOLD k; }
cell inproc_run "$SUBJECT" td_main > "$W/ip.out" 2> "$W/ip.err"; echo "$?" > "$W/ip.rc"
FXCELL=cli-td-refuse cell bash "$SUBJECT" > "$W/cl.out" 2> "$W/cl.err"; echo "$?" > "$W/cl.rc"
if cmp -s "$W/ip.out" "$W/cl.out" && cmp -s "$W/ip.err" "$W/cl.err" && cmp -s "$W/ip.rc" "$W/cl.rc" && [ "$(cat "$W/cl.rc")" = 2 ] \
   && [[ "$(cat "$W/cl.out" "$W/cl.err")" == *TIMED-REVERSED* ]]; then ok "cli-td-refuse: the program answers as the in-process call does, exit 2"
else bad "cli-td-refuse: the two differ (rc $(cat "$W/ip.rc") and $(cat "$W/cl.rc")): $(cat "$W/cl.out" "$W/cl.err")"; fi

echo "timed-decision: over the real predicate"
# One transcript, seven decisions one after another, so no reply to one falls inside the window of another.
mkdir -p "$W/e/.claude" "$W/e/docs/escalations" "$W/e/_bmad-output"; timed_corpus "$W/e" "$W/eh" || { echo "FIXTURE BROKEN: no transcript directory" >&2; exit 2; }
ETR="$TIMED_DIR/s-1.jsonl"; EPEND="$W/e/docs/escalations/pending.md"; D=2026-12-01; : > "$ETR"
block() { # <HH:MM> <id> <stated HH:MM> <badged option> <other option>
  printf '{"type":"assistant","timestamp":"%sT%s:00Z","entrypoint":"cli","message":{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"DECISION PENDING \342\200\224 %s \342\200\224 proceeding on (Recommended) at %sZ unless you answer\\n- %s (Recommended)\\n- %s"}]}}\n' "$D" "$1" "$2" "$3" "$4" "$5" >> "$ETR"; }
typed() { printf '{"type":"user","timestamp":"%sT%s:00Z","message":{"role":"user","content":"%s"}}\n' "$D" "$1" "$3" >> "$ETR"; said "${D}T$1:00Z" "$([ "$2" = - ] || echo "- Pending decision: $2")"$'\n' "$3" >> "$W/e/_bmad-output/operator-requests-history.md"; }
acted() { # <HH:MM> <id>: the lead's own proceed call, and its result
  printf '{"type":"assistant","timestamp":"%sT%s:00Z","entrypoint":"cli","message":{"role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","id":"a%s","name":"Bash","input":{"command":"bash scripts/ai-dlc/timed-decision.sh proceed %s --release HOLD k"}}]}}\n' "$D" "$1" "$2" "$2" >> "$ETR"
  printf '{"type":"user","timestamp":"%sT%s:01Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a%s","is_error":false,"content":"MATCH"}]}}\n' "$D" "$1" "$2" >> "$ETR"; }
block 08:00 DP-9-2 08:31 "HOLD k" "release it"; typed 08:10 DP-9-2 "no"; block 09:00 DP-9-2 09:31 "HOLD k" "release it"; acted 09:32 DP-9-2
block 09:40 DP-9-6 10:11 "HOLD k" "release it"; typed 09:50 - "why hold it?"; block 10:15 DP-9-6 10:46 "HOLD k" "release it"; acted 10:47 DP-9-6
block 11:00 DP-9-4 11:31 "Confirm LR-S9-2" "Strike LR-S9-2"; typed 11:10 DP-9-4 "Strike LR-S9-2"
block 13:00 DP-9-3 13:31 "HOLD k" "release it"; acted 13:32 DP-9-3
Q="Which log level?"
printf '{"type":"assistant","timestamp":"%sT13:40:00Z","entrypoint":"cli","message":{"role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","id":"q1","name":"AskUserQuestion","input":{"questions":[{"question":"%s"}]}}]}}\n{"type":"user","timestamp":"%sT13:41:00Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"q1","content":"Your questions have been answered: \\"%s\\"=\\"Debug\\"."}]},"toolUseResult":{"questions":[{"question":"%s"}],"answers":{"%s":"Debug"}}}\n' "$D" "$Q" "$D" "$Q" "$Q" "$Q" >> "$ETR"
said "${D}T13:41:00Z" "- Question (lead-authored, NOT covered by the hash): $Q" Debug > "$W/e/_bmad-output/operator-answers-history.md"
block 15:00 DP-9-5 15:31 "HOLD other" "release it"
block 17:00 DP-9-1 17:31 "HOLD k" "release it"; acted 17:32 DP-9-1
block 18:10 DP-9-7 18:41 "RULING F-1 in rec/01.md" "leave it"; acted 18:42 DP-9-7
{ timed_entry DP-9-1 "**Proceeds at:** ${D}T17:31:00Z"; timed_entry DP-9-2 "**Proceeds at:** ${D}T09:31:00Z"; timed_entry DP-9-3 "**Proceeds at:** ${D}T13:31:00Z"
  timed_entry DP-9-4 "**Proceeds at:** ${D}T11:31:00Z"; timed_entry DP-9-5 "**Proceeds at:** ${D}T15:31:00Z"
  timed_entry DP-9-6 "**Proceeds at:** ${D}T10:46:00Z"; timed_entry DP-9-7 "**Proceeds at:** ${D}T18:41:00Z"; } > "$EPEND"
# e2e <cell id> <args...>: the program as a start of its own, beside the real predicate; sets OUT, L1 and RC.
e2e() { local c="$1"; shift; OUT="$(cd "$W/e" && HOME="$W/eh" CLAUDE_CODE_SESSION_ID="${ESID:-s-1}" AI_DLC_PROJECT_ROOT="$W/e" FXCELL="$c" bash "$SUBJECT" "$@" 2>&1)"; RC=$?; L1="${OUT%%$'\n'*}"; }
e2e e2e-td-silent verify DP-9-1 --release HOLD k; want e2e-td-silent 0 "MATCH ${D}T17:00:00Z ${D}T17:31:00Z ${D}T17:32:00Z" "a block shown, waited out and proceeded on releases its record"
e2e e2e-td-again verify DP-9-2 --release HOLD k; want e2e-td-again 4 "TIMED-ANSWERED ${D}T08:10:00Z" "a decision answered once releases nothing when it is shown again"
e2e e2e-td-captured verify DP-9-3 --release HOLD k; if [ "$RC:$OUT" = "0:MATCH ${D}T13:00:00Z ${D}T13:31:00Z ${D}T13:32:00Z" ]; then ok "e2e-td-captured: an answer to another question after it proceeded changes nothing"; else bad "e2e-td-captured: rc $RC $OUT"; fi
e2e e2e-td-typed verify DP-9-4 --release Strike LR-S9-2; want e2e-td-typed 4 "TIMED-ANSWERED ${D}T11:10:00Z" "a typed option the badge is not on is the answer"
e2e e2e-td-question verify DP-9-6 --release HOLD k; want e2e-td-question 2 "NOMATCH-OPERATOR-SPOKE ${D}T09:50:00Z" "a question typed after the first block ends the id, however often it is shown again"
e2e e2e-td-literal proceed DP-9-5 --release HOLD k; want e2e-td-literal 2 "NOMATCH-UNBOUND HOLD k" "a wrong literal is refused at proceed"
e2e e2e-td-ruling verify DP-9-7 --release RULING F-1 in rec/01.md; want e2e-td-ruling 0 "MATCH ${D}T18:10:00Z" "a repair entry named by its finding, record and part is released"
# Two acts in a session of their own, dated from now because an act due long ago is stale. The transcript is silent on both;
# the hook's history holds a reply to the first, typed in a session the transcript does not show. That line is the only difference.
iso() { date -u -r "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ; }
B="$(date -u +%s)"; B=$((B / 60 * 60 - 2700)); SH="$(iso "$B")"; DUE="$(iso $((B + 1860)))"; D="${SH%%T*}"; ETR="$TIMED_DIR/s-2.jsonl"; : > "$ETR"
for i in 12 13; do
  block "${SH:11:5}" "DP-9-$i" "${DUE:11:5}" "touch $W/e/act$i, which cannot be undone" "leave it"
  timed_entry "DP-9-$i" "**Irreversible act:** touch $W/e/act$i" "**Act performer:** lead" "**Proceeds at:** $DUE" >> "$EPEND"
done
said "$(iso $((B - 3600)))" "- Pending decision: DP-9-12"$'\n' "no" >> "$W/e/_bmad-output/operator-requests-history.md"
ESID=s-2; e2e e2e-td-tagged pre-act DP-9-12 -- "touch $W/e/act12"
if [ "$RC" = 2 ] && [ ! -e "$W/e/act12" ] && case "$OUT" in "TIMED-ANSWERED $(iso $((B - 3600))) "*$'\nBODY no\n'*) true ;; *) false ;; esac; then ok "e2e-td-tagged: a reply only the hook recorded refuses the act, which does not run"; else bad "e2e-td-tagged: rc $RC, act ran: $([ -e "$W/e/act12" ] && echo yes || echo no): $OUT"; fi
e2e e2e-td-untagged pre-act DP-9-13 -- "touch $W/e/act13"
if [ "$RC" = 0 ] && [ -e "$W/e/act13" ] && [ "${L1#MATCH $SH }" != "$L1" ]; then ok "e2e-td-untagged: the same act with no such reply is released and runs"; else bad "e2e-td-untagged: rc $RC $OUT"; fi

echo "timed-decision: $(($(grep -c . "$LOG"))) predicate calls"
report_end timed-decision 81
