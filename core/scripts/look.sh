#!/usr/bin/env bash
# look.sh -- the lead's one look-up command: a keyed answer from the pipeline's records in one call.
#
# Usage: look.sh [--root D] [--sprint N] <subcommand> [args]
#   story <id>                  the story's implementation-view row and its story file's status, both read AT HEAD
#                               through `sprint-status.sh list-stories --ref` and `story-status --ref` (`at <sha>`;
#                               `DIRTY <path>` when the working-tree story file differs from HEAD's), the story
#                               file's status:/verdict: lines, review verdict:/reviewed-sha:/seat-complete: lines,
#                               spawn-ledger rows, .beat-inflight, pending escalations and the last gate-log rows
#                               naming it
#   round <step> [--pass N] | round --dir <shard dir>  [--from ROW] [--no-plan]
#                               one fan-out round from its shard dir: with --dir that directory (absolute, or from the
#                               project root; any name, `-p<N>` or not), with <step> every shard dir of that step's
#                               newest pass (or pass N). The rows, in this order:
#                                 1. the directory, its seats and completion markers, its kind (`-repair` in the name is
#                                    a repair round, anything else a review), then per plan count key present (JOINED,
#                                    ESCALATED-, CROSS-, LANE-, FANIN-, WORKLIST-COUNT) its .join-plan line
#                                 2. `record <path>`, the merged pass or joined record, or ABSENT; the partition's lanes;
#                                    the seats' STATUS from `wait-for-deliverable.sh --status --complete`
#                                 3. review: `header`, the pass's verdict, findings_* counts and resolves_divergence,
#                                    and `body`, its finding headings by severity
#                                    (`paired=<n>`: n CRITICALs the header counts once and the body holds twice, so the
#                                    header's CRITICAL count plus n is the body's). repair: `dispositions`, the entries by
#                                    disposition, and one `part` row each (entries, artifact_sha before..after, marker)
#                                 4. every escalated entry (`closed-by=` when a repaired entry of the same record names
#                                    it in `closes:`), and the plan's CROSS:/CROSS-OPEN: lines (its ESCALATED: lines too
#                                    while there is no record)
#                                 5. review: each CRITICAL and MAJOR finding. repair: each entry that is neither
#                                    `repaired` nor escalated. A row's `<file>:<line>` is a line of the record
#                                 6. the plan's LANE:, LANE-ITEM: and FANIN: lines
#                                 7. the seats not delivered, unmarked and marked. With no record the rows of 5 come
#                                    from the shard files; while a seat is unmarked they follow the unmarked seats
#                               --from prints from that row on (the TRUNCATED line names the command); --no-plan leaves
#                               out every .join-plan row
#   script <name> [TOKEN...]    with no TOKEN the script's header contract; per TOKEN each matching line with its
#                               number and enclosing function
#   gate <story|step> [--gate N]  the newest gate-transition plan's key lines (a story), or the newest checkpoint
#                               ledger's non-PASS rows and its worklist head (a step), and the GATE-RESULT/GATE-RUN
#                               lines of the newest task output carrying them
#   task <id|newest> [--tasks-dir D]  a background task's .output: completion through `wait-for-deliverable.sh
#                               --status`, its GATE-RESULT/GATE-RUN/exit lines, and its last lines
#   cites <findings-file> [show-cites.sh args] | cites --cite path:a-b[,path:a-b...] [--root D]
#                               show-cites.sh, sourced and run unchanged; --cite reads several spans in one call. A
#                               cite whose PATH is in the protected set (ai-dlc-protected-set.sh is_protected) prints
#                               `UNRESOLVED <cite> protected` and a Read plan, not its lines; the path is tested, not
#                               a symlink's target, so an unprotected symlink to a protected file prints; with no protected-set
#                               library, or a cite it cannot re-resolve, every such cite is withheld the same way
#   rule <step|check K|gate TYPE|"phrase">  a Read plan, never the prose: `gate TYPE` is delegated to
#                               gate-slice.sh --type; a step is its level-1/2 sections; a check is the section
#                               holding its CHECK_LOADED anchor; a phrase is the section enclosing each line holding
#                               it (case-folded) in steps/ and rule-bodies/. This is the one heading-span reader: a
#                               section runs from its heading line through the line before the next heading of the
#                               same or higher level, printed as `path:offset offset=<a> limit=<n> <heading>`
#
# Output contract, every subcommand: keyed lines (`path:line` or a key before the value), never a section of prose;
# at most 59 rows and about 4 KiB, then `TRUNCATED <k> more rows`; a missing input prints `ABSENT <what>`, never
# silence; the last line is `look: <n> rows, <u> unresolved` (<u> counts ABSENT and UNRESOLVED rows).
# Exit: 0 an answer was printed (absences included); 2 usage, or the project root cannot be resolved.
#
# Run it with native Bash only, never through a ctx_* tool: `story`, `gate` and `cites` read protected files
# (Rule 23(c)), and a ctx_* tool would consolidate what they print.
#
# Root: --root, else AI_DLC_PROJECT_ROOT, else the walk-up below (both layouts). Siblings are this file's own
# directory: core/scripts/ in the distribution, scripts/ai-dlc/ installed.
lk_main() {
set -uo pipefail
lk_usage() { echo "usage: look.sh [--root D] [--sprint N] story|round|script|gate|task|cites|rule ... (look.sh --help)" >&2; exit 2; }
LK_SELF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
lk_help() { sed -n '2,/^lk_main() {$/p' "$LK_SELF/look.sh" | sed '$d' | sed 's/^# \{0,1\}//'; exit 0; }
LK_OPT_ROOT=""; LK_SPRINT=""; LK_FROM=1; LK_MORE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --root)   [ $# -ge 2 ] || lk_usage; LK_OPT_ROOT="$2"; shift 2 ;;
    --sprint) [ $# -ge 2 ] || lk_usage; LK_SPRINT="$2"; shift 2 ;;
    --help) lk_help ;;
    -h) lk_help ;;
    *) break ;;
  esac
done
[ $# -ge 1 ] || lk_usage
LK_SUB="$1"; shift
# --root is the operator override: it takes AI_DLC_PROJECT_ROOT's place at the head of the canonical chain.
[ -z "$LK_OPT_ROOT" ] || AI_DLC_PROJECT_ROOT="$LK_OPT_ROOT"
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
[ -d "$AI_DLC_ROOT" ] || { echo "look: the project root is not a directory: $AI_DLC_ROOT" >&2; exit 2; }
LK_ROOT="$(cd "$AI_DLC_ROOT" && pwd)"
LK_STATE="$LK_ROOT/_bmad-output"
LK_IA="$LK_ROOT/_bmad-output/implementation-artifacts"
LK_PA="$LK_ROOT/_bmad-output/planning-artifacts"

LK_T="$(mktemp -d "${TMPDIR:-/tmp}/look.XXXXXX")" || exit 2
# shellcheck disable=SC2064
trap "rm -rf '$LK_T'" EXIT
LK_OUT="$LK_T/out"; : > "$LK_OUT"

lk_row()    { printf '%s\n' "$*" >> "$LK_OUT"; }
lk_absent() { printf 'ABSENT %s\n' "$*" >> "$LK_OUT"; }
lk_rel()    { case "$1" in "$LK_ROOT"/*) printf '%s' "${1#"$LK_ROOT"/}" ;; *) printf '%s' "$1" ;; esac; }
# lk_numbered <file> <grep -E pattern> [max]: `path:line text` for the last <max> matching lines (cut to 200 bytes).
lk_numbered() {
  local f="$1" pat="$2" max="${3:-5}" hits
  hits="$(grep -nE -- "$pat" "$f" 2>/dev/null)" || hits=""
  [ -n "$hits" ] || return 1
  printf '%s\n' "$hits" | tail -n "$max" | cut -c1-200 | sed "s#^#$(lk_rel "$f"):#" >> "$LK_OUT"
}
lk_sprint() {
  [ -n "$LK_SPRINT" ] && return 0
  LK_SPRINT="$(bash "$LK_SELF/sprint-status.sh" sprint-id --root "$LK_ROOT" 2>/dev/null)" || LK_SPRINT=""
  case "$LK_SPRINT" in ''|*[!0-9]*) LK_SPRINT=""; return 1 ;; esac
}
# lk_idre <id>: an ERE matching the story id as a token (`1-2`, `1.2`, `story-1-2`, `S324-1-2`); lk_idtail: the same
# with no leading anchor, for `<prefix>[^0-9]<tail>`.
lk_idtail() { local a="${1%%[-.]*}" b="${1#*[-.]}"; printf '%s[-.]%s([^0-9]|$)' "$a" "$b"; }
lk_idre() { printf '(^|[^0-9])%s' "$(lk_idtail "$1")"; }
lk_newest() { ls -t "$@" 2>/dev/null | head -1; }

# --- story ----------------------------------------------------------------------------------------------------------
lk_story() {
  [ $# -eq 1 ] || lk_usage
  local arg="$1" id="$1" key="" st="" decl="" res="" sha="" re tail f n
  case "$id" in story-[0-9]*) id="${id#story-}" ;; esac
  case "$id" in [0-9]*[-.][0-9]*) : ;; *) lk_usage ;; esac
  id="$(printf '%s' "$id" | tr '.' '-')"; id="${id%%-[a-z]*}"
  re="$(lk_idre "$id")"; tail="[^0-9]$(lk_idtail "$id")"
  sha="$(git -C "$LK_ROOT" rev-parse --verify --quiet HEAD 2>/dev/null)" || sha=""
  if [ -z "$sha" ]; then lk_absent "HEAD commit in $LK_ROOT (story rows are read at HEAD)"; else lk_row "at $sha"; fi
  if [ -n "$sha" ]; then
    local ls_out
    ls_out="$(bash "$LK_SELF/sprint-status.sh" list-stories --ref "$sha" --root "$LK_ROOT" 2>"$LK_T/ls.err")" || ls_out=""
    while IFS="$(printf '\t')" read -r k s d r; do
      [ -n "$k" ] || continue
      case "$k|${r##*/}|${d##*/}" in
        "$arg|"*|*"|story-$id-"*|*"|$id-"*) key="$k"; st="$s"; decl="$d"; res="$r"; break ;;
      esac
    done <<< "$ls_out"
    if [ -z "$ls_out" ]; then lk_absent "implementation view at HEAD ($(head -1 "$LK_T/ls.err" | cut -c1-160))"
    elif [ -z "$key" ]; then lk_absent "implementation-view entry for story $id at HEAD"
    else
      f="${res##*/}"; f="${f#story-}"
      case "$f" in [0-9]*-[0-9]*) f="$(printf '%s' "$f" | sed 's/^\([0-9]*-[0-9]*\).*/\1/')"
        [ "$f" = "$id" ] || { id="$f"; re="$(lk_idre "$id")"; tail="[^0-9]$(lk_idtail "$id")"; } ;; esac
      lk_row "row $key status=$st file=$decl resolved=$res"
      if [ "$res" != "-" ]; then
        local ss_out ss_rc
        ss_out="$(bash "$LK_SELF/sprint-status.sh" story-status --ref "$sha" --root "$LK_ROOT" "$res" 2>"$LK_T/ss.err")"; ss_rc=$?
        if [ "$ss_rc" -ne 0 ]; then
          lk_absent "story-status at HEAD for $res (sprint-status.sh exit $ss_rc: $(head -1 "$LK_T/ss.err" | cut -c1-140))"
        fi
        while IFS="$(printf '\t')" read -r w v why; do
          [ -n "$w" ] && lk_row "story-status@${sha:0:12} $w=${v:--} ${why}"
        done <<< "$ss_out"
        f="$LK_ROOT/$res"
        if [ ! -f "$f" ]; then lk_absent "story file $res in the working tree"
        else
          git -C "$LK_ROOT" diff --quiet "$sha" -- "$res" 2>/dev/null || lk_row "DIRTY $res (working tree differs from HEAD; the lines below are the working tree's)"
          lk_numbered "$f" '^(status|verdict|Status|Verdict):' 4 || lk_absent "status:/verdict: line in $res"
        fi
      fi
    fi
  fi
  lk_sprint || true
  if [ -n "$LK_SPRINT" ]; then
    n=0
    for f in "$LK_ROOT/docs/reviews/s$LK_SPRINT/$id-"*.md; do
      [ -f "$f" ] || continue; n=$((n + 1))
      lk_numbered "$f" '^(verdict|reviewed-sha):|^seat-complete:' 3 || lk_row "$(lk_rel "$f"): no verdict:/reviewed-sha:/seat-complete: line"
    done
    [ "$n" -gt 0 ] || lk_absent "review file docs/reviews/s$LK_SPRINT/$id-*.md"
  else lk_absent "sprint id (sprint-status.sh sprint-id; pass --sprint N)"; fi
  f="$LK_STATE/spawn-ledger.jsonl"
  if [ -f "$f" ]; then
    awk -v sp="${LK_SPRINT:-x}" -v re="$re" -v p="$(lk_rel "$f")" '
      function fld(k,   m) { if (match($0, "\"" k "\":\"[^\"]*\"")) { m = substr($0, RSTART, RLENGTH); sub("^\"" k "\":\"", "", m); sub("\"$", "", m); return m } return "-" }
      index($0, "\"sprint\":" sp ",") && (fld("name") ~ re || fld("shard") ~ re) { r[++k] = p ":" NR " ts=" fld("ts") " name=" fld("name") " role=" fld("role") " shard=" fld("shard") }
      END { for (i = (k > 5 ? k - 4 : 1); i <= k; i++) print substr(r[i], 1, 200); if (!k) print "ABSENT spawn-ledger row naming story" }
    ' "$f" >> "$LK_OUT"
  else lk_absent "$(lk_rel "$f")"; fi
  f="$LK_STATE/.beat-inflight"
  if [ -f "$f" ]; then lk_numbered "$f" '.' 3 || lk_row "$(lk_rel "$f"): empty"; else lk_absent "$(lk_rel "$f") (no beat in flight)"; fi
  f="$LK_ROOT/docs/escalations/pending.md"
  if [ -f "$f" ]; then
    lk_numbered "$f" "^## .*$tail" 5 || lk_absent "pending escalation heading naming $id in $(lk_rel "$f")"
  else lk_absent "$(lk_rel "$f")"; fi
  n=0
  for f in "$LK_IA/gate-log.md" ${LK_SPRINT:+"$LK_IA/s$LK_SPRINT"/gate-log*.md}; do
    [ -f "$f" ] || continue; n=$((n + 1))
    lk_numbered "$f" "^## .*$tail" 3 || :
  done
  [ "$n" -gt 0 ] || lk_absent "gate log ($(lk_rel "$LK_IA/gate-log.md"))"
  grep -qE "gate-log[^ ]*\.md:" "$LK_OUT" || lk_absent "gate-log row naming $id"
}

# --- round ----------------------------------------------------------------------------------------------------------
# lk_disp <label prefix> <file>...: the one reader of a repair record's or part's entries. Markers for the
# parts it did not see come from $LK_T/rd.parts (`<part> <complete|unmarked>`). Writes the part rows to rd.head, the
# escalated rows to rd.esc and every other entry that is not `repaired` to rd.find.
lk_disp() {
  local pre="$1"; shift
  awk -v pre="$pre" -v H="$LK_T/rd.head" -v E="$LK_T/rd.esc" -v O="$LK_T/rd.find" \
    -v DK='^([[:space:]-]*[*_`]*disposition|[[:space:]]*-[[:space:]]*[*_`]*[Dd][Ii][Ss][Pp][Oo][Ss][Ii][Tt][Ii][Oo][Nn])[*_`]*:' '
    function trim(v) { gsub(/^[ \t`*_]+|[ \t\r`*_]+$/, "", v); return v }
    # The join compares a heading with a `closes:` value byte for byte after this strip, so emphasis stays in both.
    function jtrim(v) { gsub(/^[ \t`]+|[ \t`]+$/, "", v); return v }
    function jval(v) { sub(/^[^:]*:/, "", v); sub(/^[*_`]+/, "", v); return jtrim(v) }
    function val(v) { sub(/^[^:]*:/, "", v); return trim(v) }
    function sha(v) { return match(v, /[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]/) ? substr(v, RSTART, RLENGTH) : "-" }
    function see(p) { if (!(p in P)) { P[p] = 1; ord[++np] = p } }
    function flush(   i) {
      if (disp != "") {
        see(part); ne[part]++; nd[part, disp]++; tot[disp]++; all++
        if (!(disp in vs)) { vs[disp] = 1; vo[++nv] = disp }
        at = pre base ":" hl
        if (disp == "repaired") for (i = 1; i <= ncl; i++) if (!(cl[i] in by)) by[cl[i]] = at
        if (disp != "repaired") { k = ++nr; row[k] = at; key[k] = part " " cur; rd[k] = disp
          rest[k] = " part=" part " " cur (src != "" ? " source=" src : ""); tail[k] = (ncl ? " closes=" cl[1] : "") }
      }
      disp = ""; src = ""; ncl = 0
    }
    FILENAME == ARGV[1] { see($1); mark[$1] = $2; next }
    FNR == 1 { flush(); fence = 0; base = FILENAME; sub(/.*\//, "", base); part = (pre == "" ? "(record)" : base); cur = "(before any heading)"; hl = 1 }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^<!-- shard: [^ ]+ -->[ \t]*$/ { flush(); part = $0; sub(/^<!-- shard: /, "", part); sub(/ -->.*$/, "", part); cur = "(before any heading)"; hl = FNR; next }
    /^#+[ \t]/ { flush(); cur = $0; sub(/^#+[ \t]+/, "", cur); gsub(/[\t\r]/, " ", cur); cur = jtrim(cur); hl = FNR; next }
    $0 ~ DK { v = tolower(val($0)); gsub(/[*_`]/, "", v); sub(/[^a-z-].*$/, "", v); disp = (v == "" ? "(none)" : v); next }
    /^[ \t-]*[*_`]*source[*_`]*:/ { src = substr(val($0), 1, 60); next }
    /^[ \t-]*[*_`]*closes[*_`]*:/ { cl[++ncl] = jval($0); next }
    /^[ \t-]*[*_`]*artifact_sha_before[*_`]*:/ { see(part); nb[part]++; if (!(part in sb)) sb[part] = sha(val($0)); next }
    /^[ \t-]*[*_`]*artifact_sha_after[*_`]*:/ { see(part); if (!(part in sa)) sa[part] = sha(val($0)); next }
    END {
      flush()
      s = "dispositions entries=" all + 0
      for (i = 1; i <= nv; i++) s = s " " vo[i] "=" tot[vo[i]]
      print s >> H
      for (j = 1; j <= np; j++) { p = ord[j]
        s = "part " p " entries=" ne[p] + 0
        for (i = 1; i <= nv; i++) if ((p, vo[i]) in nd) s = s " " vo[i] "=" nd[p, vo[i]]
        if ((p in sb) || (p in sa)) s = s " artifact_sha=" ((p in sb) ? sb[p] : "-") ".." ((p in sa) ? sa[p] : "-") (nb[p] > 1 ? " (first of " nb[p] ")" : "")
        print s (p == "(record)" ? "" : " marker=" ((p in mark) ? mark[p] : "no-part-file")) >> H }
      for (k = 1; k <= nr; k++) {
        if (rd[k] ~ /^escalat/) print substr(row[k] " escalated" ((key[k] in by) ? " closed-by=" by[key[k]] : "") rest[k] tail[k], 1, 200) >> E
        else print substr(row[k] " " rd[k] rest[k] tail[k], 1, 200) >> O }
    }' "$LK_T/rd.parts" "$@"
}
# lk_findings <out file> <label prefix> <file>...: the review half. Each file goes through the merge own parse_shard
# (merge-adversarial-shards.sh, sourced in this subshell: its header, severity, id and fence rules, no copy here). The
# CRITICAL and MAJOR rows go to <out file>; the counts of every file are summed into $LK_T/rd.counts, and $LK_T/rd.hdr
# holds the last file header row.
lk_findings() (
  out="$1" pre="$2"; shift 2
  [ -f "$LK_SELF/merge-adversarial-shards.sh" ] || exit 1
  # shellcheck source=/dev/null
  . "$LK_SELF/merge-adversarial-shards.sh" || exit 1
  declare -F parse_shard >/dev/null || exit 1
  : > "$LK_T/rd.x"
  for f in "$@"; do
    # shellcheck disable=SC2034
    CITE=stories OTHER=""
    grep -q '^sections:' "$f" && CITE=sections
    parse_shard "$f" > "$LK_T/rd.parse" || exit 1
    awk -v pre="$pre" -v cite="$CITE" -v X="$LK_T/rd.x" -v HD="$LK_T/rd.hdr" '
      FILENAME == ARGV[1] {
        if ($1 == "S") { ns++; sl[ns] = $2; sf[ns] = $3 }
        else if ($1 == "X") { c[$3]++; if ($3 == "CRITICAL" || $3 == "MAJOR") { cit[$2] = $5; w[$2] = 1 } }
        else if ($1 == "F" && ($2 == "verdict" || $2 == "resolves_divergence" || $2 ~ /^findings_/)) hd = hd " " (($2 == "findings_critical_paired" && $3 + 0 > 0) ? "paired" : $2) "=" $3
        next }
      FNR == 1 { b = FILENAME; sub(/.*\//, "", b) }
      (FNR in w) { s = ""; for (i = 1; i <= ns; i++) if (sl[i] < FNR) s = " shard=" sf[i]
        t = $0; sub(/^#+[ \t]+/, "", t); print substr(pre b ":" FNR s " " cite "=" substr(cit[FNR], 1, 40) " " t, 1, 200) }
      END { print "header" (hd == "" ? " (no provenance counts)" : hd) > HD
        print c["CRITICAL"] + 0, c["MAJOR"] + 0, c["MINOR"] + 0, c["NIT"] + 0 >> X }' "$LK_T/rd.parse" "$f" >> "$out" || exit 1
  done
  awk '{ a += $1; b += $2; c += $3; d += $4 } END { print "body CRITICAL=" a + 0 " MAJOR=" b + 0 " MINOR=" c + 0 " NIT=" d + 0 }' "$LK_T/rd.x" > "$LK_T/rd.counts"
)
# lk_unmerged <dir>: true when the merge's own dispatch-time answer for it is SKIP, a directory name no convergence merge
# takes. The one such directory a merge does read is requirements-elicitation (its --elicitation form), which the caller
# leaves out.
lk_unmerged() {
  case "$1" in *-p[0-9]*) return 1 ;; esac
  case "$(bash "$LK_SELF/merge-adversarial-shards.sh" --check-shard-dir "$1" 2>/dev/null < /dev/null)" in SKIP*) return 0 ;; esac
  return 1
}
# lk_round_dir <dir>: its counts to LK_OUT; its detail rows to the round.* files lk_round prints after every directory.
lk_round_dir() {
  local d="$1" b kind rec par f ln seats="" nm=0 ns=0 key jp n
  d="${d%/}"; b="${d##*/}"
  # The record is derived from the directory name, never from a path the plan carries.
  par="$(dirname "$d")"; [ "${par##*/}" = shards ] && par="$(dirname "$par")"
  rec="$par/$b.md"
  case "$b" in
    *-repair|*-repair-p[0-9]*) kind=repair ;;
    *) kind=review
       case "$b" in *-p[0-9]*) [ -f "$rec" ] && [ ! -f "$par/${b%-p*}-adversarial-p${b##*-p}.md" ] || rec="$par/${b%-p*}-adversarial-p${b##*-p}.md" ;; esac ;;
  esac
  : > "$LK_T/rd.head"; : > "$LK_T/rd.parts"; : > "$LK_T/rd.esc"; : > "$LK_T/rd.find"
  for f in "$d"/*.md; do
    [ -f "$f" ] || continue; seats="$seats $f"; ns=$((ns + 1))
    ln="$(awk 'NF { n = NR; l = $0 } END { if (n) print n ":" l }' "$f")"
    case "${ln#*:}" in
      seat-complete:*|repair-complete:*) nm=$((nm + 1)); printf '%s:%s\n' "$(lk_rel "$f")" "$(printf '%s' "$ln" | cut -c1-180)" >> "$LK_T/round.marked"; echo "${f##*/} complete" >> "$LK_T/rd.parts" ;;
      *) printf '%s:%s no seat-complete: last line\n' "$(lk_rel "$f")" "${ln%%:*}" >> "$LK_T/round.detail"; echo "${f##*/} none" >> "$LK_T/rd.parts" ;;
    esac
  done
  lk_row "$(lk_rel "$d")/ seats=$ns marked=$nm kind=$kind"
  jp="$d/.join-plan"
  if [ "$LK_NOPLAN" -eq 0 ] && [ -f "$jp" ]; then
    n=0
    for key in JOINED ESCALATED-COUNT CROSS-COUNT LANE-COUNT FANIN-COUNT WORKLIST-COUNT; do lk_numbered "$jp" "^$key:" 1 && n=$((n + 1)); done
    [ "$n" -gt 0 ] || lk_row "$(lk_rel "$jp"): no JOINED or COUNT line"
    grep -nE '^(CROSS|CROSS-OPEN):' "$jp" | cut -c1-180 | sed "s#^#$(lk_rel "$jp"):#" >> "$LK_T/rd.esc"
    [ -s "$rec" ] || grep -nE '^ESCALATED:' "$jp" | cut -c1-180 | sed "s#^#$(lk_rel "$jp"):#" >> "$LK_T/rd.esc"
    grep -nE '^(LANE|LANE-ITEM|FANIN):' "$jp" | cut -c1-180 | sed "s#^#$(lk_rel "$jp"):#" >> "$LK_T/round.lane"
  fi
  if [ -s "$rec" ]; then lk_row "record $(lk_rel "$rec")"
  elif [ "$b" != requirements-elicitation ] && [ "$kind" = review ] && lk_unmerged "$d"; then lk_row "record none: no merge reads $(lk_rel "$d")/, the shard files are the record"
  elif [ "$kind" = review ]; then lk_absent "merged pass $(lk_rel "$rec") (not merged)"
  elif [ -f "$jp" ]; then lk_absent "joined record $(lk_rel "$rec")"
  else lk_absent "$(lk_rel "$jp") (not joined)"; fi
  f="$d/.findings-partition"
  [ -f "$f" ] && lk_row "$(lk_rel "$f"): $(awk -F'\t' '!/^#/ && NF { c[$1]++ } END { for (l in c) printf "%s=%d ", l, c[l] }' "$f")"
  if [ -n "$seats" ]; then
    # shellcheck disable=SC2086
    ( cd "$LK_ROOT" && bash "$LK_SELF/wait-for-deliverable.sh" --status --complete $seats 2>&1 < /dev/null ) > "$LK_T/wfd.out"
    grep -E '^STATUS' "$LK_T/wfd.out" | sed "s#^#$(lk_rel "$d")/ #" | cut -c1-200 >> "$LK_OUT"
    grep -E '^(WAITING|UNFINISHED|UNSETTLED|DISPATCH)' "$LK_T/wfd.out" | awk -v r="$LK_ROOT/" '
      { i = index($0, r); if (i) $0 = substr($0, 1, i - 1) substr($0, i + length(r)); print substr($0, 1, 200) }' >> "$LK_T/round.wfd"
  fi
  # The rows below name a file by its basename: the `record` row above, or the directory row, carries its path.
  if [ -s "$rec" ]; then set -- "" "$rec"; else set -- "$b/" $seats; fi
  if [ $# -gt 1 ]; then
    if [ "$kind" = repair ]; then
      lk_disp "$@" || lk_absent "dispositions of $(lk_rel "$d")/ (its entries could not be read)"
      cat "$LK_T/rd.head" >> "$LK_OUT"
    elif lk_findings "$LK_T/rd.find" "$@"; then
      [ -s "$rec" ] && cat "$LK_T/rd.hdr" >> "$LK_OUT"
      cat "$LK_T/rd.counts" >> "$LK_OUT"
    else lk_absent "finding rows of $(lk_rel "$d")/ (merge-adversarial-shards.sh parse_shard is not beside look.sh, or failed)"; fi
  fi
  cat "$LK_T/rd.esc" >> "$LK_T/round.esc"
  if [ -s "$rec" ] || [ "$nm" -eq "$ns" ]; then cat "$LK_T/rd.find" >> "$LK_T/round.find"; else cat "$LK_T/rd.find" >> "$LK_T/round.open"; fi
}
lk_round() {
  local step="" pass="" dir="" sd d k best=0 rest
  LK_NOPLAN=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --pass) [ $# -ge 2 ] || lk_usage; pass="$2"; shift 2 ;;
      --dir)  [ $# -ge 2 ] || lk_usage; dir="$2"; shift 2 ;;
      --from) [ $# -ge 2 ] || lk_usage; LK_FROM="$2"; shift 2 ;;
      --no-plan) LK_NOPLAN=1; shift ;;
      -*) lk_usage ;;
      *) [ -z "$step" ] || lk_usage; step="$1"; shift ;;
    esac
  done
  case "$pass" in ''|[0-9]*) : ;; *) lk_usage ;; esac
  case "$LK_FROM" in ''|0*|*[!0-9]*) lk_usage ;; esac
  for k in marked detail wfd esc find open lane; do : > "$LK_T/round.$k"; done
  if [ -n "$dir" ]; then
    [ -z "$step$pass" ] || lk_usage
    case "$dir" in /*) d="$dir" ;; *) d="$LK_ROOT/$dir"; [ -d "$d" ] || d="$PWD/$dir" ;; esac
    [ -d "$d" ] || { lk_absent "shard dir $dir"; return 0; }
    d="$(cd "$d" && pwd)"
    rest="--dir $(lk_rel "$d")"
    lk_round_dir "$d"
  else
    [ -n "$step" ] || lk_usage
    lk_sprint || { lk_absent "sprint id (sprint-status.sh sprint-id; pass --sprint N)"; return 0; }
    sd="$LK_PA/s$LK_SPRINT/shards"
    [ -d "$sd" ] || { lk_absent "$(lk_rel "$sd")/"; return 0; }
    if [ -z "$pass" ]; then
      for d in "$sd/$step"-p[0-9]* "$sd/$step"-*-p[0-9]*; do
        [ -d "$d" ] || continue
        k="${d##*-p}"; case "$k" in ''|*[!0-9]*) continue ;; esac
        [ "$k" -gt "$best" ] && best="$k"
      done
      [ "$best" -gt 0 ] || { lk_absent "shard dir $(lk_rel "$sd")/$step-p<N> or $step-*-p<N>"; return 0; }
      pass="$best"
    fi
    lk_row "round $step pass=$pass sprint=$LK_SPRINT"
    rest="$step --pass $pass"
    k=0
    for d in "$sd/$step-p$pass" "$sd/$step"-*-p"$pass"; do
      [ -d "$d" ] || continue; k=$((k + 1))
      lk_round_dir "$d"
    done
    [ "$k" -gt 0 ] || lk_absent "shard dir $(lk_rel "$sd")/$step-p$pass or $step-*-p$pass"
  fi
  # Every directory's counts are already out, so the cap cuts detail and never a count.
  cat "$LK_T/round.esc" "$LK_T/round.find" "$LK_T/round.lane" "$LK_T/round.wfd" "$LK_T/round.detail" "$LK_T/round.open" "$LK_T/round.marked" >> "$LK_OUT"
  [ "$LK_NOPLAN" -eq 0 ] || rest="$rest --no-plan"
  if [ "$PWD" = "$LK_ROOT" ]; then LK_MORE="$(lk_rel "$LK_SELF")/look.sh ${LK_SPRINT:+--sprint $LK_SPRINT }round $rest"
  else LK_MORE="$LK_SELF/look.sh --root $LK_ROOT ${LK_SPRINT:+--sprint $LK_SPRINT }round $rest"; fi
}

# --- script ---------------------------------------------------------------------------------------------------------
lk_script() {
  [ $# -ge 1 ] || lk_usage
  local n="$1" f t hits; shift
  f="$LK_SELF/$n"; [ -f "$f" ] || f="$LK_SELF/$n.sh"
  [ -f "$f" ] || { lk_absent "script $n beside look.sh ($(lk_rel "$LK_SELF")/)"; return 0; }
  if [ $# -eq 0 ]; then
    hits="$(awk -v p="$(lk_rel "$f")" 'NR == 1 && /^#!/ { next } /^#/ { print p ":" NR ": " substr($0, 1, 180); c++; if (c >= 40) exit; next } { exit }' "$f")"
    if [ -n "$hits" ]; then printf '%s\n' "$hits" >> "$LK_OUT"; else lk_absent "header comment in $(lk_rel "$f")"; fi
    return 0
  fi
  for t in "$@"; do
    hits="$(awk -v t="$t" -v p="$(lk_rel "$f")" '
      /^def [A-Za-z_]/ { fn = $0; sub(/^def /, "", fn); sub(/[ \t]*\(.*/, "", fn); d = 0 }
      /^[A-Za-z_][A-Za-z0-9_]*[ \t]*\(\)[ \t]*\{/ && !/\}[ \t]*$/ { s = $0; sub(/[ \t]*\(.*/, "", s); st[++d] = s; fn = s }
      /^\}/ && d > 0 { d--; fn = (d > 0 ? st[d] : "") }
      index($0, t) { print p ":" NR " [" (fn == "" ? "-" : fn) "] " substr($0, 1, 170) }
    ' "$f")"
    if [ -n "$hits" ]; then printf '%s\n' "$hits" >> "$LK_OUT"; else lk_absent "$t in $(lk_rel "$f")"; fi
  done
}

# --- task -----------------------------------------------------------------------------------------------------------
LK_TASKS=""
lk_tasks_dirs() {
  local slug u d
  if [ -n "$LK_TASKS" ]; then printf '%s\n' "$LK_TASKS"; return 0; fi
  if [ -n "${AI_DLC_LOOK_TASKS_DIR:-}" ]; then printf '%s\n' "$AI_DLC_LOOK_TASKS_DIR"; return 0; fi
  slug="$(printf '%s' "$LK_ROOT" | sed 's/[^A-Za-z0-9]/-/g')"; u="$(id -u)"
  for d in "/private/tmp/claude-$u/$slug"/*/tasks "/tmp/claude-$u/$slug"/*/tasks; do [ -d "$d" ] && printf '%s\n' "$d"; done
}
# lk_task_file <id|newest> [pattern]: sets LK_TF (newest .output, optionally one whose text matches pattern).
lk_task_file() {
  local id="$1" pat="${2:-}" d f best="" dirs
  LK_TF=""; dirs="$(lk_tasks_dirs)"
  [ -n "$dirs" ] || return 2
  while IFS= read -r d; do
    [ -d "$d" ] || continue
    if [ "$id" != newest ]; then
      [ -f "$d/$id.output" ] && { LK_TF="$d/$id.output"; return 0; }
      continue
    fi
    for f in $(ls -t "$d"/*.output 2>/dev/null); do
      [ -n "$pat" ] && { grep -qE -- "$pat" "$f" 2>/dev/null || continue; }
      if [ -z "$best" ] || [ "$f" -nt "$best" ]; then best="$f"; fi
      break
    done
  done <<< "$dirs"
  LK_TF="$best"; [ -n "$LK_TF" ]
}
lk_task_lines() {
  local f="$1"
  lk_numbered "$f" '^(GATE-RESULT [^ ]+ (FAIL|PENDING)|GATE-RUN |REMEDY |ADJUDICATE |exit[ =:]|EXIT[ =:]|rc=)' 12 \
    || lk_row "$(lk_rel "$f"): no GATE-RESULT/GATE-RUN/exit line"
}
lk_task() {
  local id="" f
  while [ $# -gt 0 ]; do
    case "$1" in --tasks-dir) [ $# -ge 2 ] || lk_usage; LK_TASKS="$2"; shift 2 ;; -*) lk_usage ;; *) [ -z "$id" ] || lk_usage; id="$1"; shift ;; esac
  done
  [ -n "$id" ] || lk_usage
  lk_task_file "$id"; case $? in
    0) : ;;
    2) lk_absent "task output directory (pass --tasks-dir D or set AI_DLC_LOOK_TASKS_DIR)"; return 0 ;;
    *) lk_absent "task output $id.output"; return 0 ;;
  esac
  f="$LK_TF"
  ( cd "$LK_ROOT" && bash "$LK_SELF/wait-for-deliverable.sh" --status --since 0 "$f" 2>&1 < /dev/null ) \
    | grep -E '^(DELIVERED|WAITING|UNFINISHED|UNSETTLED)' | cut -c1-200 >> "$LK_OUT"
  lk_row "$f lines=$(awk 'END { print NR }' "$f")"
  lk_task_lines "$f"
  awk -v p="$f" '{ l[NR] = $0 } END { for (i = (NR > 8 ? NR - 7 : 1); i <= NR; i++) print p ":" i ": " substr(l[i], 1, 170) }' "$f" >> "$LK_OUT"
}

# --- gate -----------------------------------------------------------------------------------------------------------
# lk_worklist_rel: gate_run.py's own WORKLIST_REL (the worklist's path under the state directory, holding `<nonce>`),
# read from its WORKLIST_PATH span; prints nothing unless exactly one assignment line there has that form.
lk_worklist_rel() {
  awk '
    $0 == "# WORKLIST_PATH_BEGIN" { on = 1; next }
    $0 == "# WORKLIST_PATH_END" { on = 0 }
    on && /^WORKLIST_REL = "[^"]*<nonce>[^"]*"$/ { n++; v = $0 }
    END { if (n == 1) { sub(/^[^"]*"/, "", v); sub(/"$/, "", v); print v } }
  ' "$LK_SELF/gate_run.py" 2>/dev/null
}
lk_gate() {
  local subj="" g="" f nonce gt wl
  while [ $# -gt 0 ]; do
    case "$1" in
      --gate) [ $# -ge 2 ] || lk_usage; g="$2"; shift 2 ;;
      --tasks-dir) [ $# -ge 2 ] || lk_usage; LK_TASKS="$2"; shift 2 ;;
      -*) lk_usage ;; *) [ -z "$subj" ] || lk_usage; subj="$1"; shift ;;
    esac
  done
  [ -n "$subj" ] || lk_usage
  case "$subj" in
    [0-9]*[-.][0-9]*)
      subj="$(printf '%s' "$subj" | tr '.' '-')"
      lk_sprint || { lk_absent "sprint id (sprint-status.sh sprint-id; pass --sprint N)"; return 0; }
      gt="$LK_IA/s$LK_SPRINT/gate-transition"
      if [ -n "$g" ]; then f="$(lk_newest "$gt/$subj-g$g"-p*.plan)"; else f="$(lk_newest "$gt/$subj"-g*-p*.plan)"; fi
      if [ -n "$f" ] && [ -f "$f" ]; then
        lk_numbered "$f" '^(story|gate|pass|sha|base|route|worktree|story-file|captures|prior|shard-dir|manifest|lead-rows):' 20 || :
        lk_row "$(lk_rel "$f"): gate-log lines=$(grep -c '^gate-log: ' "$f")"
      else lk_absent "gate-transition plan $(lk_rel "$gt")/$subj-g${g:-<N>}-p<K>.plan"; fi
      ;;
    *)
      f="$(lk_newest "$LK_STATE/.gate-checkpoint/$subj"-*.tsv)"
      if [ -n "$f" ] && [ -f "$f" ]; then
        lk_row "$(lk_rel "$f"): rows=$(grep -c . "$f") pass=$(awk -F'\t' '$2 == "PASS"' "$f" | grep -c .)"
        lk_numbered "$f" "$(printf '\t')(FAIL|PENDING|SKIP)$(printf '\t')" 15 || lk_row "$(lk_rel "$f"): every row PASS"
        nonce="$(basename "$f" .tsv)"
        wl="$(lk_worklist_rel)" || wl=""
        if [ -z "$wl" ]; then lk_absent "worklist location: cannot read WORKLIST_REL in $(lk_rel "$LK_SELF/gate_run.py")"
        else
          wl="$LK_STATE/${wl%%"<nonce>"*}$nonce${wl#*"<nonce>"}"
          if [ -f "$wl" ]; then
            awk -v p="$(lk_rel "$wl")" 'NR <= 5 { print p ":" NR ": " substr($0, 1, 170) }' "$wl" >> "$LK_OUT"
          else lk_absent "worklist $(lk_rel "$wl")"; fi
        fi
      else lk_absent "checkpoint ledger $(lk_rel "$LK_STATE/.gate-checkpoint")/$subj-<nonce>.tsv"; fi
      ;;
  esac
  lk_task_file newest '^GATE-RUN '; case $? in
    0) lk_row "task $(lk_rel "$LK_TF")"; lk_task_lines "$LK_TF" ;;
    2) lk_absent "task output directory (pass --tasks-dir D or set AI_DLC_LOOK_TASKS_DIR)" ;;
    *) lk_absent "task output carrying a GATE-RUN line" ;;
  esac
}

# --- cites ----------------------------------------------------------------------------------------------------------
# lk_pset: load the protected-set library from the RESOLVED project root, consumer layout first.
lk_pset() {
  local c
  for c in "$LK_ROOT/.claude/hooks/ai-dlc-protected-set.sh" "$LK_ROOT/core/hooks/ai-dlc-protected-set.sh"; do
    [ -f "$c" ] || continue
    # shellcheck source=/dev/null
    CLAUDE_PROJECT_DIR="$LK_ROOT"; AI_DLC_PSET_LAZY=1
    . "$c" && declare -F is_protected >/dev/null && { ps_load_ext; return 0; }
  done
  return 1
}
# lk_cite_file <cited path> <subject dir>: the file a cite resolves to, root-relative first, then a unique suffix.
lk_cite_file() {
  local c="$1" base hits k
  [ -f "$LK_CROOT/$c" ] && { printf '%s' "$LK_CROOT/$c"; return 0; }
  for base in "$LK_CROOT" "$2"; do
    hits="$(cd "$base" 2>/dev/null && /usr/bin/find . \( -name .git -o -name node_modules \) -prune -o -type f -path "*/$c" -print 2>/dev/null)"
    k="$(printf '%s' "$hits" | grep -c .)" || k=0
    [ "$k" -eq 1 ] && { printf '%s' "$base/${hits#./}"; return 0; }
  done
  return 1
}
# lk_stem_file <name> <subject dir>: the file a quote-form cite was printed from, found as show-cites.sh's quote branch
# finds it (`find -name <name>` under the subject dir, exactly one hit).
lk_stem_file() {
  local hits k
  hits="$(cd "$2" 2>/dev/null && /usr/bin/find . \( -name .git -o -name node_modules \) -prune -o -type f -name "$1" -print 2>/dev/null)"
  k="$(printf '%s' "$hits" | grep -c .)" || k=0
  [ "$k" -eq 1 ] && { printf '%s' "$2/${hits#./}"; return 0; }
  return 1
}
lk_cites() {
  local a raw="" subj="" f c p span lo hi skip=0 cite ccount=0 qf
  LK_CROOT=""
  local args=() i=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --cite) [ $# -ge 2 ] || lk_usage; raw="${raw}${raw:+,}$2"; shift 2 ;;
      --root) [ $# -ge 2 ] || lk_usage; LK_CROOT="$2"; args[i]="$1"; args[i+1]="$2"; i=$((i + 2)); shift 2 ;;
      --subject-dir) [ $# -ge 2 ] || lk_usage; subj="$2"; args[i]="$1"; args[i+1]="$2"; i=$((i + 2)); shift 2 ;;
      *) args[i]="$1"; i=$((i + 1)); shift ;;
    esac
  done
  [ -n "$LK_CROOT" ] || { LK_CROOT="$LK_ROOT"; args[i]="--root"; args[i+1]="$LK_ROOT"; i=$((i + 2)); }
  [ -n "$subj" ] || subj="$LK_CROOT"
  if [ -n "$raw" ]; then
    [ "$i" -le 2 ] || lk_usage   # --cite takes no findings file
    printf '%s\n' "$raw" | tr ',' '\n' | sed '/^$/d; s/^/See `/; s/$/`./' > "$LK_T/cites.md"
    args[i]="$LK_T/cites.md"; i=$((i + 1))
  fi
  [ "$i" -ge 1 ] || lk_usage
  [ -f "$LK_SELF/show-cites.sh" ] || { lk_absent "show-cites.sh beside look.sh"; return 0; }
  # shellcheck source=/dev/null
  . "$LK_SELF/show-cites.sh" || { lk_absent "show-cites.sh (did not source)"; return 0; }
  ( sc_main "${args[@]}" ) > "$LK_T/sc.out" 2> "$LK_T/sc.err"; a=$?
  if [ "$a" -ne 0 ]; then cat "$LK_T/sc.err" >&2; exit "$a"; fi
  # Fail CLOSED, as the protect hook does: no library, or a printed cite this reader cannot re-resolve to one file,
  # is withheld exactly as a protected one is.
  local why=""
  lk_pset || why="protected-set unavailable (no .claude/hooks/ or core/hooks/ai-dlc-protected-set.sh under $LK_ROOT)"
  while IFS= read -r p; do
    case "$p" in
      "CITE "*)
        skip=0; cite="${p#CITE }"; c="${cite%:*}"; span="${cite##*:}"; lo="${span%%-*}"; hi="${span##*-}"
        # A label with no `/` may come from the quote branch, which printed the stem file under the subject dir: that
        # file is checked too, so a same-named unprotected file elsewhere under the root cannot pass its lines.
        qf=""; case "$c" in */*) ;; *) qf="$(lk_stem_file "$c" "$subj")" || qf="" ;; esac
        if [ -n "$why" ]; then f="$c"; a="$why"
        elif [ -n "$qf" ] && is_protected "$(lk_rel "$qf")"; then f="$qf"; a="protected"
        elif f="$(lk_cite_file "$c" "$subj")"; then
          if is_protected "$(lk_rel "$f")"; then a="protected"; else a=""; fi
        elif [ -n "$qf" ]; then f="$qf"; a=""
        else f="$c"; a="unresolvable (cannot re-resolve $c to one file)"; fi
        if [ -n "$a" ]; then
          printf 'UNRESOLVED %s %s\nPLAN %s offset=%s limit=%s\n' "$cite" "$a" "$(lk_rel "$f")" "$lo" "$((hi - lo + 1))" >> "$LK_OUT"
          skip=1; ccount=$((ccount + 1))
        else printf '%s\n' "$p" >> "$LK_OUT"; fi ;;
      "show-cites: "*)
        if [ "$ccount" -gt 0 ]; then
          printf '%s (%s withheld as protected)\n' "$p" "$ccount" >> "$LK_OUT"
        else printf '%s\n' "$p" >> "$LK_OUT"; fi ;;
      [0-9]*": "*) [ "$skip" -eq 1 ] || printf '%s\n' "$p" >> "$LK_OUT" ;;
      *) skip=0; printf '%s\n' "$p" >> "$LK_OUT" ;;
    esac
  done < "$LK_T/sc.out"
}

# --- rule -----------------------------------------------------------------------------------------------------------
# lk_sections <file> <mode> [arg]: THE heading-span reader. A section is its heading line through the line before the
# next heading of the same or higher level (end of file for the last). mode toc: every level-1/2 heading; line N: the
# section enclosing line N. Lines inside ``` fences are never headings.
lk_sections() {
  awk -v mode="$2" -v want="${3:-0}" -v p="$(lk_rel "$1")" '
    /^```/ { fence = !fence }
    { lvl[NR] = 0 }
    !fence && /^#{1,6}[ \t]/ { m = $0; sub(/[ \t].*/, "", m); lvl[NR] = length(m); txt[NR] = substr($0, 1, 100) }
    END {
      for (i = 1; i <= NR; i++) {
        if (!lvl[i]) continue
        if (mode == "toc" && lvl[i] > 2) continue
        e = NR + 1
        for (j = i + 1; j <= NR; j++) if (lvl[j] && lvl[j] <= lvl[i]) { e = j; break }
        if (mode == "line") { if (!(i <= want && want < e)) continue; best = i; bend = e; continue }
        print p ":" i " offset=" i " limit=" (e - i) " " txt[i]
      }
      if (mode == "line" && best) print p ":" best " offset=" best " limit=" (bend - best) " " txt[best]
    }
  ' "$1"
}
lk_rule() {
  [ $# -ge 1 ] || lk_usage
  local sk="" c f ln hits phrase out
  for c in "$LK_ROOT/.claude/skills/ai-dlc" "$LK_ROOT/core/skills/ai-dlc"; do [ -d "$c/steps" ] && { sk="$c"; break; }; done
  [ -n "$sk" ] || { lk_absent "skill steps/ under $LK_ROOT (.claude/skills/ai-dlc/ or core/skills/ai-dlc/)"; return 0; }
  case "$1" in
    gate)
      [ $# -eq 2 ] || lk_usage
      out="$(bash "$LK_SELF/gate-slice.sh" --type "$2" --root "$LK_ROOT" 2>"$LK_T/gs.err")" || { lk_absent "gate-slice plan for $2 ($(head -1 "$LK_T/gs.err" | cut -c1-160))"; return 0; }
      printf '%s\n' "$out" | awk -F'\t' -v p="$(lk_rel "$sk")/steps/gate-validation.md" 'NF == 3 { print p ":" $1 " offset=" $1 " limit=" $2 " checks=" $3 }' >> "$LK_OUT"
      grep '^gate-slice: ALSO LOAD' "$LK_T/gs.err" | cut -c1-200 >> "$LK_OUT"
      return 0 ;;
    check)
      [ $# -eq 2 ] || lk_usage
      hits="$(grep -nxF -- "<!-- CHECK_LOADED: $2 -->" "$sk/steps/gate-validation.md" 2>/dev/null)" || hits=""
      for f in "$sk"/extensions/*.md "$sk"/extensions/*/*.md; do
        [ -n "$hits" ] && break
        [ -f "$f" ] || continue
        ln="$(grep -nxF -- "<!-- CHECK_LOADED: $2 -->" "$f" 2>/dev/null | head -1)" && { lk_sections "$f" line "${ln%%:*}" >> "$LK_OUT"; return 0; }
      done
      [ -n "$hits" ] || { lk_absent "CHECK_LOADED anchor for check $2 in $(lk_rel "$sk")/steps/gate-validation.md or extensions/"; return 0; }
      lk_sections "$sk/steps/gate-validation.md" line "${hits%%:*}" >> "$LK_OUT"
      return 0 ;;
  esac
  if [ $# -eq 1 ] && { [ -f "$sk/steps/$1.md" ] || [ -f "$sk/steps/$1" ]; }; then
    f="$sk/steps/$1.md"; [ -f "$f" ] || f="$sk/steps/$1"
    lk_sections "$f" toc >> "$LK_OUT"
    return 0
  fi
  phrase="$*"
  # An empty rule-bodies/ leaves its glob literal, and grep's exit 2 for it must not discard the steps/ hits.
  hits="$(grep -ilF -- "$phrase" "$sk"/steps/*.md "$sk"/rule-bodies/*.md 2>/dev/null)"
  [ -n "$hits" ] || { lk_absent "\"$phrase\" in $(lk_rel "$sk")/steps/ or rule-bodies/"; return 0; }
  while IFS= read -r f; do
    for ln in $(grep -niF -- "$phrase" "$f" | cut -d: -f1); do
      out="$(lk_sections "$f" line "$ln")"
      if [ -n "$out" ]; then printf '%s\n' "$out"; else echo "$(lk_rel "$f"):1 offset=1 limit=$ln (before the first heading)"; fi
    done | awk '!seen[$0]++' >> "$LK_OUT"
  done <<< "$hits"
}

case "$LK_SUB" in
  story)  lk_story "$@" ;;
  round)  lk_round "$@" ;;
  script) lk_script "$@" ;;
  gate)   lk_gate "$@" ;;
  task)   lk_task "$@" ;;
  cites)  lk_cites "$@" ;;
  rule)   lk_rule "$@" ;;
  *) lk_usage ;;
esac

# --- the output contract: cap, then the closing count -----------------------------------------------------------------
LK_N="$(grep -c . "$LK_OUT")" || LK_N=0
LK_U="$(grep -cE '^(ABSENT|UNRESOLVED) ' "$LK_OUT")" || LK_U=0
# Rows LK_FROM.. are printed (1 but for `round --from`); LK_LAST is the last one that fits.
LK_LAST="$(awk -v a="$LK_FROM" -v o="$LK_T/shown" 'NR < a { n = NR; next } { b += length($0) + 1; if (NR - a >= 59 || b > 4096) exit; print > o; n = NR } END { print n + 0 }' "$LK_OUT")"
[ ! -f "$LK_T/shown" ] || cat "$LK_T/shown"
if [ "$LK_LAST" -lt "$LK_N" ]; then
  if [ -n "$LK_MORE" ]; then echo "TRUNCATED $((LK_N - LK_LAST)) more rows (the rest: $LK_MORE --from $((LK_LAST + 1)))"
  else echo "TRUNCATED $((LK_N - LK_LAST)) more rows (narrow the query)"; fi
fi
echo "look: $LK_N rows, $LK_U unresolved"
exit 0
}
# Executed, it runs; sourced, it has defined lk_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
lk_main "$@"
