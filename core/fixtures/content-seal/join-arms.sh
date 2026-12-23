#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# content-seal/join-arms.sh -- the content seal at join-remediator-shards.sh. Driven by run.sh.
# Worlds, parts and the guard's write rows come from remediator-shard-join/lib.sh; every seal row
# comes from driving the REAL recorder with a PostToolUse payload.
NAME="content-seal-join"
CS_HERE="$(cd "$(dirname "$0")" && pwd)"
_rsj="$CS_HERE/../remediator-shard-join/lib.sh"
[ -f "$_rsj" ] || { echo "FIXTURE BROKEN: $_rsj is absent; nothing was asserted" >&2; exit 2; }
. "$_rsj"
. "$CS_HERE/seal-lib.sh"
. "$CS_HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; } # fx_inproc, for the in-process passes
echo "HERMETIC-CONSUMED $JOIN"
cs_route "$JOIN"
# join_eq <cell id> <world> -> RC, $JO: run_join's command line as a program (the cell's one tagged start) and in process on the
# SAME world, compared byte for byte; the world is left as the in-process run made it. Every other join call is in process.
join_eq() {
  local u; u="$(jnow)"; stamp "$2"
  if AI_DLC_PROJECT_ROOT="$2" cs_eq "$1" "$2" "$JOIN" --sprint 305 --artifact stories --pass 1 --artifact-path "$SLOT" --since 2000-01-01T00:00:00Z --until "$u"; then
    ok "$1: the join in process answers byte-for-byte what the CLI does ($(head -1 "$CS_EQ_OUT" | cut -c1-40))"
  else bad "$1: the in-process join differs from the CLI:$CS_EQ_WHY"; fi
  RC="$CS_EQ_RC"; cp "$CS_EQ_OUT" "$JO"
}
TOKEN="changed after its last sealed write"
PD=_bmad-output/planning-artifacts/s305/shards/stories-repair-p1
world3() { local w; w="$(new_world)"; three_writers "$w"; part "$w" 01 2.1; part "$w" 02 2.2; part "$w" 03 3.1; stamp "$w"; printf '%s' "$w"; }
seal3() { seal_hook "$1" Write "$1/$PD/01.md" "$AG1"; seal_hook "$1" Write "$1/$PD/02.md" "$AG2"; seal_hook "$1" Write "$1/$PD/03.md" "$AG3"; }

echo "$NAME:"

# CS-J0: control, unsealed parts join.
w0="$(world3)"; run_join "$JOIN" "$w0"
if [ "$RC" -eq 0 ] && has "$JO" "JOINED:" && has "$JO" "(3 parts, 3 writers)"; then ok "CS-J0: unsealed parts join (the control)"
else bad "CS-J0: the unsealed control did not join (rc=$RC): $(head -3 "$JO")"; fi

# CS-J1: each part sealed by its writer, untouched -> JOINED; the program seals its record.
w1="$(world3)"; seal3 "$w1"; L1="$w1/_bmad-output/planning-artifacts/.artifact-writes.jsonl"; n1="$(seal_count "$L1")"
join_eq cs-join-joined "$w1"
if [ "$RC" -eq 0 ] && has "$JO" "(3 parts, 3 writers)" && [ "$n1" -ge 3 ]; then ok "CS-J1: three sealed untouched parts ($n1 seal rows): JOINED"
else bad "CS-J1: sealed untouched parts: rc=$RC seals=$n1: $(head -3 "$JO")"; fi
if grep -q '"actor":"program:join-remediator-shards"' "$L1" 2>/dev/null; then ok "CS-J1b: the join appended its own program seal row"
else bad "CS-J1b: no program:join-remediator-shards seal row after a sealed join"; fi

# CS-J2: a python3 open-for-write of a sealed part -> REFUSED, naming the part and its sealed writer.
w2="$(world3)"; seal3 "$w2"
python3 -c "import sys;p=sys.argv[1];t=open(p).read();open(p,'w').write(t.replace('repaired','repaired '))" "$w2/$PD/02.md"
join_eq cs-join-refused "$w2"
if refused "$w2" "02.md $TOKEN" && has "$JO" "agent $AG2 (Write)"; then ok "CS-J2: python3 open-for-write of a sealed part: REFUSED naming 02.md and agent $AG2"
else bad "CS-J2: a python3 rewrite of a sealed part was not refused (rc=$RC): $(head -3 "$JO")"; fi

# CS-J3: `git checkout` of a sealed part back to its committed bytes -> REFUSED.
w3="$(world3)"
( cd "$w3" && GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git init -q . && git add -A \
  && git -c user.email=f@example.invalid -c user.name=f -c core.hooksPath=/dev/null -c commit.gpgsign=false commit -qm seed ) >/dev/null 2>&1
[ -d "$w3/.git" ] || { echo "FIXTURE BROKEN: CS-J3's world is not a repository" >&2; exit 2; }
printf '\n- a later line the writer added with Write\n' >> "$w3/$PD/03.md"; seal3 "$w3"
( cd "$w3" && GIT_CONFIG_GLOBAL=/dev/null git checkout -q -- "$PD/03.md" )
grep -q 'a later line the writer added' "$w3/$PD/03.md" && { echo "FIXTURE BROKEN: CS-J3's git checkout restored nothing" >&2; exit 2; }
run_join "$JOIN" "$w3"
if refused "$w3" "03.md $TOKEN" && has "$JO" "agent $AG3 (Write)"; then ok "CS-J3: git checkout of a sealed part: REFUSED naming 03.md and agent $AG3"
else bad "CS-J3: git checkout of a sealed part was not refused (rc=$RC): $(head -3 "$JO")"; fi

# The joined record is read by the SHIPPING reader: `join-remediator-shards.sh --escalations`, the
# mode the lead runs after the serial remediator appends, which compares the record with its seal at
# mode entry. Asking content-seal.sh directly would prove only that the library refuses a file.
run_esc() { # <world> <record> -> RC, $JO
  AI_DLC_PROJECT_ROOT="$1" bash "$JOIN" --escalations "$2" > "$JO" 2>&1; RC=$?
}

# CS-J4: a program write followed by an Edit append on the JOINED record -> --escalations reads it:
# the Edit's PostToolUse writes a newer seal row, and that row is the one compared.
rec="$(out_of "$w1")"
[ -f "$rec" ] || { echo "FIXTURE BROKEN: CS-J4 has no joined record from CS-J1" >&2; exit 2; }
printf '\n- appended by the serial remediator with Edit\n' >> "$rec"; seal_hook "$w1" Edit "$rec" "$AG4"
run_esc "$w1" "$rec"
# The pass must come from a NEWER seal row (the Edit's), not from the record being outside the set:
# an unsealed record reads clean too, so the newest row is asserted to be the Edit's.
r4="$(bash "$SEAL" --row "$w1/_bmad-output" "$rec" 2>/dev/null)"
case "$r4" in *'"tool":"Edit"'*'"agent_id"'*|*'"agent_id"'*'"tool":"Edit"'*) t4=1 ;; *) t4=0 ;; esac
if [ "$RC" -eq 0 ] && [ "$t4" = 1 ] && has "$JO" "ESCALATED-COUNT:" && ! has "$JO" "$TOKEN"; then
  ok "CS-J4: program write then an Edit append on the joined record: the Edit re-seals it (newest row is the Edit's) and join --escalations reads it"
else bad "CS-J4: a program write then an Edit append on the joined record: --escalations rc=$RC, newest row ${r4:-none}: $(head -2 "$JO")"; fi

# CS-J5: a program write followed by a python3 rewrite of the joined record -> join --escalations
# REFUSES at mode entry, naming the program's seal row.
w5="$(world3)"; seal3 "$w5"; run_join "$JOIN" "$w5"; rec5="$(out_of "$w5")"
[ "$RC" -eq 0 ] && [ -f "$rec5" ] || { echo "FIXTURE BROKEN: CS-J5's join did not write a record (rc=$RC)" >&2; exit 2; }
python3 -c "import sys;p=sys.argv[1];t=open(p).read();open(p,'w').write(t+'\n- rewritten through python3\n')" "$rec5"
run_esc "$w5" "$rec5"
if [ "$RC" -eq 2 ] && has "$JO" "REFUSED:" && has "$JO" "$TOKEN" && has "$JO" "program join-remediator-shards" && ! has "$JO" "ESCALATED-COUNT:"; then
  ok "CS-J5: program write then a python3 rewrite of the joined record: join --escalations REFUSED naming the program's seal row"
else bad "CS-J5: a python3 rewrite of the program-written joined record was not refused by join --escalations (rc=$RC): $(head -2 "$JO")"; fi

# ---- --mark-repair: the serial remediator's ONE sanctioned Bash write to the joined record.
PROW='"actor":"program:wait-for-deliverable"'
ST=_bmad-output
joined() { # -> a world whose record the join wrote and sealed with its program row; RW, RREC
  # ONE joined world, built once (the real recorder and the real join) and restored per call: seal rows record the
  # world's physical root, so the dirty copy is moved aside and the pristine one put back at the SAME path.
  if [ -z "${JW:-}" ]; then
    JW="$(world3)"; seal3 "$JW"; run_join "$JOIN" "$JW"
    [ "$RC" -eq 0 ] && [ -f "$(out_of "$JW")" ] || { echo "FIXTURE BROKEN: the join wrote no record (rc=$RC)" >&2; exit 2; }
    cp -Rp "$JW" "$JW.pristine" || { echo "FIXTURE BROKEN: cannot copy the joined world" >&2; exit 2; }
    JN=0
  else
    JN=$((JN + 1)); mv "$JW" "$JW.dirty$JN" && cp -Rp "$JW.pristine" "$JW" || { echo "FIXTURE BROKEN: cannot restore the joined world" >&2; exit 2; }
  fi
  RW="$JW"; RREC="$(out_of "$RW")"
}
# IN PROCESS: the engine is sourced in a subshell (its guard returns before wfd_mark_main); wfd_mark_main takes the CLI's arguments.
mark_rep() { ( set +o pipefail; fx_inproc core/scripts/wait-for-deliverable.sh; . "$1"; wfd_mark_main --mark-repair "$2" 1 ) > "$WORK/mark.out" 2>&1; MRC=$?; } # <engine> <record> -> MRC
sk() { ( . "$SRCDIR/content-seal.sh"; fx_inproc core/scripts/content-seal.sh; "$@" ); } # a library function a reader's mode calls, asked in a subshell

# CS-J6: the program-sealed record closed with --mark-repair -> the program re-seals it and
# --escalations reads it. The serial remediator first appends its OWN block with Edit -- its sha
# triple and both check lines, as remediator.md requires -- because a serial terminator closing no
# block of its own is refused by the join (BL-557): its check lines could not be told from the last
# shard's.
joined
printf '\n- artifact: _bmad-output/planning-artifacts/s305/stories/story-2.1.md\n- artifact_sha_before: 0\n- artifact_sha_after: 0\n- advisor: called\n- derivations: replayed 0\n' >> "$RREC"
seal_hook "$RW" Edit "$RREC" "$AG4"
mark_rep "$WFD" "$RREC"; r6="$(sk seal_row "$RW/$ST" "$RREC" 2>/dev/null)"
sk seal_check "$RW/$ST" "$RREC" > "$WORK/j6.chk" 2>&1; RC=$?
if [ "$MRC" = 0 ] && grep -qF "$PROW" <<<"$r6" && tail -1 "$RREC" | grep -q '^repair-complete: serial 1 sha=' \
   && [ "$RC" -eq 0 ] && ! has "$WORK/j6.chk" "$TOKEN"; then
  ok "CS-J6: a sealed joined record closed with --mark-repair: re-sealed by the program, --escalations reads it"
else bad "CS-J6: --mark-repair on a sealed record: mark rc=$MRC, newest row ${r6:-none}, seal check rc=$RC: $(head -2 "$WORK/j6.chk")"; fi

# CS-J7: the record rewritten through python3, then --mark-repair -> refused (64), untouched, no row.
joined; python3 -c "import sys;p=sys.argv[1];open(p,'a').write('\n- appended through python3\n')" "$RREC"
cp "$RREC" "$WORK/j7.before"; L7="$RW/$ST/planning-artifacts/.artifact-writes.jsonl"; nb7="$(seal_count "$L7")"
mark_rep "$WFD" "$RREC"; na7="$(seal_count "$L7")"
if [ "$MRC" = 64 ] && cmp -s "$RREC" "$WORK/j7.before" && [ "$na7" = "$nb7" ] && has "$WORK/mark.out" "changed through Bash after its last Write or Edit"; then
  ok "CS-J7: a Bash-amended sealed record: --mark-repair refuses (64), writes nothing, appends no row"
else bad "CS-J7: --mark-repair over a Bash-amended record: rc=$MRC, rows $nb7 -> $na7: $(head -1 "$WORK/mark.out")"; fi

# CS-J8: an unsharded repair record with NO seal row, beside a sealed part -> marked, and left with no row.
# CS-J8p: the same bytes at their part path -> refused (64) printing the --mark line to run, the part byte-identical, no row.
w8="$(world3)"; seal_hook "$w8" Write "$w8/$PD/02.md" "$AG2"; L8="$w8/$ST/planning-artifacts/.artifact-writes.jsonl"
R8="$(out_of "$w8")"; cp "$w8/$PD/01.md" "$R8"; cp "$R8" "$WORK/j8.before"
nb8="$(seal_count "$L8")"; mark_rep "$WFD" "$w8/$PD/01.md"; na8="$(seal_count "$L8")"
if [ "$MRC" = 64 ] && has "$WORK/mark.out" "run: scripts/ai-dlc/wait-for-deliverable.sh --mark $w8/$PD/01.md stories remediator 01 findings=<n>" \
   && cmp -s "$w8/$PD/01.md" "$WORK/j8.before" && [ "$na8" = "$nb8" ]; then
  ok "CS-J8p: --mark-repair on a remediator's part: 64, the --mark command printed, the part byte-identical, no row"
else bad "CS-J8p: --mark-repair on a part was not refused: rc=$MRC, rows $nb8 -> $na8: $(head -1 "$WORK/mark.out")"; fi
mark_rep "$WFD" "$R8"; na8="$(seal_count "$L8")"
r8="$(bash "$SEAL" --row "$w8/$ST" "$R8" 2>/dev/null)"
if [ "$MRC" = 0 ] && tail -1 "$R8" | grep -q '^repair-complete: serial 1 sha=' && [ "$r8" = null ] && [ "$na8" = "$nb8" ] && [ "$nb8" -ge 1 ]; then
  ok "CS-J8: a repair file with no seal row is marked and stays with none (rows $nb8 -> $na8)"
else bad "CS-J8: --mark-repair on an unsealed record: rc=$MRC, its row ${r8:-none}, rows $nb8 -> $na8"; fi

# CS-J9: a Bash write between --mark-repair's move and its row (stub sibling) -> no program row,
# 64, and --escalations refuses the record on the join's own seal row.
joined; re9="$(race_engine "$WORK/race-j")" || { echo "FIXTURE BROKEN: CS-J9 race engine" >&2; exit 2; }
# As CS-J6: the serial remediator's own triple and check lines close the block this call seals, and its
# `derivations: replayed 0` is the claim the BL-816 replay checks (the joined shards' lines are other segments').
printf '\n- artifact: _bmad-output/planning-artifacts/s305/stories/story-2.1.md\n- artifact_sha_before: 0\n- artifact_sha_after: 0\n- advisor: called\n- derivations: replayed 0\n' >> "$RREC"
seal_hook "$RW" Edit "$RREC" "$AG4"
mark_rep "$re9" "$RREC"
n9="$(grep -c called "$WORK/race-j/validator.calls" 2>/dev/null)" || n9=0; m9="$(head -c 600 "$WORK/mark.out")"
# As CS-K4r: the race is forced only when the record carries a seal row. Its absence is this arm's verdict.
if grep -q 'written through Bash after the move' "$RREC"; then ok "CS-J9r: race forced: the record carried a seal row and the stub wrote after --mark-repair's move"
else bad "CS-J9r: race not forced: no seal row, so --mark-repair never reached --record-expect and the stub never wrote"; fi
sk seal_check "$RW/$ST" "$RREC" > "$WORK/j9.chk" 2>&1; RC=$?
if [ "$MRC" = 64 ] && ! grep -qF "$PROW" "$RW/$ST/planning-artifacts/.artifact-writes.jsonl" && [ "$RC" -eq 1 ] && has "$WORK/j9.chk" "$TOKEN"; then
  ok "CS-J9: a write between --mark-repair's move and its row: no row recorded, 64, --escalations refuses the record"
else bad "CS-J9: the write after --mark-repair's move was sealed or not refused: mark rc=$MRC, seal check rc=$RC: $(head -2 "$WORK/j9.chk")"; fi

# CS-J9v: the BL-816 replay RAN on CS-J9's mark (the engine copy's validator sibling was invoked), and the
# same engine reads 0 calls on a record the prefilter skips (no `derivations: replayed` line).
joined; sed '/derivations: replayed/d' "$RREC" > "$RREC.nr" && cp "$RREC.nr" "$RREC"
re9c="$(race_engine "$WORK/race-j-ctl")" || { echo "FIXTURE BROKEN: CS-J9v control engine" >&2; exit 2; }
mark_rep "$re9c" "$RREC"
n9c="$(grep -c called "$WORK/race-j-ctl/validator.calls" 2>/dev/null)" || n9c=0
if [ "$n9" -ge 1 ] && [ "$n9c" = 0 ]; then ok "CS-J9v: the replay ran on the mark (validator called ${n9}x; 0x on a record the prefilter skips)"
else bad "CS-J9v: [$m9] validator calls: $n9 on the replayed-record mark (want >=1), $n9c on a prefilter-skipped one (want 0)"; fi

# ---- CS-J10: the seal judges a PARTY repair record's source: grammar with the join's own scan (wait-for-deliverable.sh
# header "--mark", term 9). Worlds from remediator-shard-join/lib.sh seal_src_world; the s325 shape is the offender.
# src_in <record>... -> RC, $JO: join --sources over the records, in process (the join's own join_main).
src_in() { ( set +o pipefail; export AI_DLC_PROJECT_ROOT="$SSW"; _a=(); for _r in "$@"; do _a+=(--sources "$_r"); done; set --
  fx_inproc core/scripts/join-remediator-shards.sh; . "$JOIN" || exit 125; join_main "${_a[@]}" --sprint 305 ) > "$JO" 2>&1; RC=$?; }
BF="architecture-party-serial-repair-p1.md: '- source: n/a' names no <seat-file>.md#<finding-id>"
seal_src_world off || { echo "FIXTURE BROKEN: CS-J10 world" >&2; exit 2; }
cp "$SSR2" "$WORK/j10.before"
mark_rep "$WFD" "$SSR2"
if [ "$MRC" = 64 ] && grep -qxF "REFUSED: $BF" "$WORK/mark.out" && has "$WORK/mark.out" "written as prose under its section heading with no field lines at all" \
   && cmp -s "$SSR2" "$WORK/j10.before" && ! grep -q '^repair-complete:' "$SSR2"; then
  ok "CS-J10: --mark-repair on the s325 party record (a sweep entry carrying '- source: n/a'): 64, the join's BADFORM line relayed, the remedy, the file byte-identical, no marker"
else bad "CS-J10: --mark-repair over a BADFORM source: line in a party record: rc=$MRC: $(head -3 "$WORK/mark.out")"; fi
# CS-J10a: the offender with EXACTLY the lines the relayed remedy names deleted -> marked, and --sources accepts it.
seal_src_world rem || { echo "FIXTURE BROKEN: CS-J10a world" >&2; exit 2; }
grep -q '^### sweep' "$SSR2" && ! grep -q 'source: n/a' "$SSR2" || { echo "FIXTURE BROKEN: CS-J10a's remedied record" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"; src_in "$SSR1" "$SSR2"
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && [ "$RC" -eq 0 ] && has "$JO" "SOURCES: " && ! has "$JO" "REFUSED:"; then
  ok "CS-J10a: the sweep rewritten as the remedy says (no field lines): --mark-repair marks it and join --sources accepts the marked record"
else bad "CS-J10a: the remedied record: mark rc=$MRC, --sources rc=$RC: $(head -2 "$WORK/mark.out") / $(grep REFUSED "$JO" | head -2)"; fi
# CS-J10b: a NON-party name whose src_kind reads PARTY (a seat token) and a `source: gate arithmetic` line -> marked.
seal_src_world np || { echo "FIXTURE BROKEN: CS-J10b world" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && ! has "$WORK/mark.out" "names no"; then
  ok "CS-J10b: a non-party serial record (requirements-elicitation-serial-repair-p1.md) carrying a seat token and 'source: gate arithmetic' is marked; the name rule, not src_kind, decides"
else bad "CS-J10b: a non-party record was judged by the source grammar: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
# CS-J10f: the same body under stories-party-escalation-repair-p1.md, which carries `-party` (past the seal's pre-filter)
# and which the join's name rule does not admit -> marked: party_name, not the pre-filter, decides.
seal_src_world npp || { echo "FIXTURE BROKEN: CS-J10f world" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && ! has "$WORK/mark.out" "names no"; then
  ok "CS-J10f: a name carrying -party that party_name does not admit (stories-party-escalation-repair-p1.md) with 'source: gate arithmetic' is marked"
else bad "CS-J10f: a -party name the name rule rejects was judged by the source grammar: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
# CS-J10c: the remedied record with '- source: n/a' inside the sweep's fence -> marked.
seal_src_world fen || { echo "FIXTURE BROKEN: CS-J10c world" >&2; exit 2; }
grep -q '^- source: n/a$' "$SSR2" || { echo "FIXTURE BROKEN: CS-J10c carries no fenced source: line" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && ! has "$WORK/mark.out" "names no"; then
  ok "CS-J10c: a '- source: n/a' line inside a fence is not judged: marked"
else bad "CS-J10c: a fenced source: line was judged: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
# CS-J10d: the BADFORM line in an EARLIER segment (closed by repair-complete:), this call's segment clean -> marked, one WARN.
seal_src_world seg || { echo "FIXTURE BROKEN: CS-J10d world" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && grep -qxF "WARN: the join will refuse: $BF -- a line above the segment this call closes, in an earlier writer's sealed segment; report it to the lead, do not edit it." "$WORK/mark.out"; then
  ok "CS-J10d: a BADFORM line in an earlier writer's sealed segment: marked, with the join's text as one WARN line"
else bad "CS-J10d: an earlier segment's BADFORM line: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi

# CS-J10e: a joined lane part carrying the BADFORM line, sealed by its own seat-complete: line, then this call's clean
# serial segment -> marked, one WARN (the lane part is another writer's sealed segment).
seal_src_world lane || { echo "FIXTURE BROKEN: CS-J10e world" >&2; exit 2; }
grep -q '^seat-complete: ' "$SSR2" || { echo "FIXTURE BROKEN: CS-J10e carries no seat-complete: line" >&2; exit 2; }
mark_rep "$WFD" "$SSR2"; _w="$(grep -c "^WARN: the join will refuse: $BF" "$WORK/mark.out")" || _w=0
if [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && [ "$_w" = 1 ]; then
  ok "CS-J10e: a BADFORM line in a joined lane part sealed by its seat-complete: line: the serial writer's mark succeeds, with one WARN"
else bad "CS-J10e: a lane part's BADFORM line refused the serial writer or gave no WARN: rc=$MRC warn=$_w: $(head -2 "$WORK/mark.out")"; fi

# CS-J10g..o: NOSOURCE, a dispositioned entry with no source: line (term 9). mk_ns <variant> [engine]: seal that world.
NS="architecture-party-serial-repair-p1.md: the entry 'sweep — after every lane' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"
mk_ns() { seal_src_world "$1" || { echo "FIXTURE BROKEN: the $1 world" >&2; exit 2; }; cp "$SSR2" "$WORK/j10.before"; mark_rep "${2:-$WFD}" "$SSR2"; }
ns_marked() { [ "$MRC" = 0 ] && tail -1 "$SSR2" | grep -q '^repair-complete: serial 1 sha=' && ! grep -q '^REFUSED:' "$WORK/mark.out"; }
ns_lines() { local n; n="$(grep -c "carries a disposition and no 'source:' line" "$WORK/mark.out")" || n=0; printf '%s' "$n"; }
mk_ns ns
if [ "$MRC" = 64 ] && grep -qxF "REFUSED: $NS" "$WORK/mark.out" && [ "$(ns_lines)" = 1 ] && has "$WORK/mark.out" "An entry carrying 'closes:' keeps its field lines" \
   && cmp -s "$SSR2" "$WORK/j10.before" && ! grep -q '^repair-complete:' "$SSR2"; then
  ok "CS-J10g: --mark-repair on a party record whose sweep entry carries a disposition and no source: line: 64, the join's NOSOURCE line byte for byte, the remedy, the file byte-identical, no marker"
else bad "CS-J10g: a NOSOURCE entry in the segment this call closes: rc=$MRC: $(head -3 "$WORK/mark.out")"; fi
mk_ns nss; src_in "$SSR1" "$SSR2"
if ns_marked && [ "$(ns_lines)" = 0 ] && [ "$RC" -eq 0 ] && has "$JO" "SOURCES: " && ! has "$JO" "REFUSED:"; then
  ok "CS-J10h: the same entry with a '- source: <seat>.md#<id>' line: marked, and join --sources accepts the marked record"
else bad "CS-J10h: the sourced entry: mark rc=$MRC, --sources rc=$RC: $(head -2 "$WORK/mark.out") / $(grep REFUSED "$JO" | head -2)"; fi
mk_ns nsr
if ns_marked && [ "$(ns_lines)" = 0 ] && grep -q '^- ruling: ' "$SSR2"; then ok "CS-J10i: an operator-ruling entry with '- ruling:' and no source: line is marked"
else bad "CS-J10i: an operator-ruling entry was judged as NOSOURCE: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
mk_ns nsg
if ns_marked && [ "$(ns_lines)" = 1 ] && grep -qxF "WARN: the join will refuse: $NS -- an entry above the segment this call closes, in an earlier writer's sealed segment; report it to the lead, do not edit it." "$WORK/mark.out"; then
  ok "CS-J10j: a NOSOURCE entry in an earlier sealed segment, this call's segment clean: marked, with the join's text as one WARN line"
else bad "CS-J10j: an earlier segment's NOSOURCE entry: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
mk_ns nsc
if ns_marked && [ "$(ns_lines)" = 1 ] && has "$WORK/mark.out" "WARN: --sources would refuse: architecture-party-serial-repair-p1-correction.md: the entry 'sweep"; then
  ok "CS-J10k: the CS-J10g body in a ...-party-serial-repair-p1-correction.md record: marked, with one WARN line"
else bad "CS-J10k: a correction record carrying a NOSOURCE entry: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
mk_ns nsx; src_in "$SSR1" "$SSR2"
if ns_marked && [ "$(ns_lines)" = 1 ] && has "$WORK/mark.out" "WARN: --sources may refuse: architecture-party-serial-repair-p1.md: the entry '(before any heading)'" && [ "$RC" -eq 0 ] && has "$JO" "SOURCES: "; then
  ok "CS-J10l: an entry split across an earlier repair-complete: line, its source: above it: marked with one WARN line, and join --sources accepts the marked record"
else bad "CS-J10l: a split entry: mark rc=$MRC, --sources rc=$RC: $(head -2 "$WORK/mark.out") / $(grep REFUSED "$JO" | head -2)"; fi
mk_ns nsn
if ns_marked && [ "$(ns_lines)" = 0 ]; then ok "CS-J10m: the CS-J10g body under a -party name party_name does not admit: marked, no WARN"
else bad "CS-J10m: a name party_name rejects was judged for NOSOURCE: rc=$MRC: $(head -2 "$WORK/mark.out")"; fi
# CS-J10o: a bare -repair name, and a (before any heading) entry with NO earlier seal line, so neither warn-only case applies.
mk_ns nso
if [ "$MRC" = 64 ] && grep -qxF "REFUSED: requirements-party-repair.md: the entry '(before any heading)' ${NS#*every lane\' }" "$WORK/mark.out" && [ "$(ns_lines)" = 1 ] \
   && cmp -s "$SSR2" "$WORK/j10.before" && ! grep -q '^repair-complete:' "$SSR2"; then
  ok "CS-J10o: requirements-party-repair.md whose one entry is a disposition under no heading, with no earlier seal line: 64, the join's NOSOURCE line byte for byte, the file byte-identical, no marker"
else bad "CS-J10o: a bare -repair record with an unheaded NOSOURCE entry: rc=$MRC: $(head -3 "$WORK/mark.out")"; fi
# CS-J10n: pull safety. The seal beside a join that has the sentinel and no src_nosource: BADFORM is still judged, NOSOURCE
# is not. A src_nosource already defined in the calling shell must not stand in for the join's.
OE="$WORK/old-join"; OJ="$OE/join-remediator-shards.sh"
mkdir -p "$OE" && cp "$WFD" "$SRCDIR/content-seal.sh" "$OE/" \
  && awk '/^src_nosource\(\) \{/ { d = 1 } !d { print } d && $0 == "}" { d = 0 }' "$JOIN" > "$OJ" \
  && grep -qx '# SRC-TOKENS-MARK v1' "$OJ" && grep -q '^src_nosource() {' "$JOIN" && ! grep -q '^src_nosource() {' "$OJ" \
  || { echo "FIXTURE BROKEN: CS-J10n's join copy" >&2; exit 2; }
src_nosource() { SRC_NOSOURCE="$1: a definition the join does not carry"; }
mk_ns off "$OE/wait-for-deliverable.sh"; _nb="$MRC"; grep -qxF "REFUSED: $BF" "$WORK/mark.out" || _nb="$MRC without the BADFORM line"
mk_ns ns "$OE/wait-for-deliverable.sh"
unset -f src_nosource
if [ "$_nb" = 64 ] && ns_marked && ! grep -q '^WARN:' "$WORK/mark.out"; then
  ok "CS-J10n: beside a join with the sentinel and no src_nosource: the BADFORM record is still refused (64), the NOSOURCE record is marked with no WARN"
else bad "CS-J10n: an older join beside this seal: BADFORM rc=$_nb, NOSOURCE rc=$MRC: $(head -2 "$WORK/mark.out")"; fi

echo "$NAME: $fails failure(s)"
[ "$fails" -eq 0 ]
