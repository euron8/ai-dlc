#!/usr/bin/env bash
# validate-gate3-tables.sh -- rule-table checkers for implementation gate 3, checks 4, 7, 8, 10 and 19m.
#
# Usage: validate-gate3-tables.sh <check> (--plan <g3 plan> | --story-file <p> --base <sha> --sha <sha>) [--root <repo>] [--sprint-status <path>]
#                                 [--sprint <N|sN> --lead-root <dir>]
#        validate-gate3-tables.sh 19m --review <file|none|multi-index>
#        validate-gate3-tables.sh 7-reads --story-file <p> --base <pin> --sha <head> [--root <repo>]
#   <check>  one of 4 7 8 10 19m (or 7-reads, below)
#   --plan   the gate-3 plan (reads `sha:`, `base:`, `story-file:`); sha is the frozen head. Check 19m refuses it (exit 2):
#            a plan carries no review input.
#   --root   the repo whose objects are read (default: the cwd's git toplevel). Checks 4, 8 and 10 make only git object
#            reads: nothing is written and no worktree is needed, so a past gate can be re-judged from its plan.
#   --review check 19m's only input, and only check 19m's: gate-transition.sh's gate-1 review resolution (g1_scan, the
#            highest code-review pass of the story's index form, worktree first) passed through gate-run.sh's {REVIEW}:
#            the review file's path, `none` (no review file: SKIP no-review-file) or `multi-index` (files under more
#            than one index form: SKIP multi-index, the judge decides). The file is read from disk.
#   7-reads  not a check: prints, one per line, the worktree paths check 7 reads (the planning artifacts the story
#            names at --base, docs/architecture.md, the PRD and every architecture doc under planning-artifacts/ at
#            --sha), from the same code check 7 runs (c7_reads, fed the story at --base), and exits 0; exit 2 as check 7
#            refuses or when the story is absent at --base. merge-review-shards.sh's freeze
#            check (fz_diff) admits a change to exactly these paths, so a Check 7 docs repair past the pin is no VOID.
#   --sprint, --lead-root  required by check 7, never defaulted (exit 2 without them). Check 7's arm C reads the lead
#            checkout's WORKING TREE as files (its sprint-status.yaml is uncommitted lead state) through the sibling
#            `sprint-status.sh list-stories --resolved --root <lead-root>`. Every state path is under
#            _bmad-output, the one state dir sprint-status.sh reads.
#
# Output (one line, the generic gate program's native-arm protocol):
#   GATE-ARM <id> <PASS|FAIL|SKIP> examined=<n> <path:line | reason=<tok> | ok> <message>
# Exit: 0 PASS or SKIP, 1 FAIL, 2 usage/unreadable input. PASS is impossible when examined=0: that prints
# FAIL reason=examined-nothing. A SKIP may carry examined=0; its reason token is the caller's, and gate-run.sh
# reads a token the row's skip column does not declare as a FAIL.
# Input: --plan <g3 plan>, or --story-file <repo path> --base <sha> --sha <sha>; check 19m takes --review alone.
#
# Each arm is the mechanical half of the check text in gate-validation.md; a check whose table cannot decide
# the whole text stays with the adjudicator (the map row says which: adjudication_by_gate).
# Wired: gates/implementation-g3.arms rows 4, 7 and 19m call this through gate-run.sh (gate-transition.sh <story> 3). Checks 8 and 10 are proven
# here but held with the adjudicator pending an operator decision. Check 3 stays judgment by operator ruling (its
# weakening clause is semantic). Check 19 is Gate 2 only and SKIPS at gate 3, so no adjudicator judges it there (operator
# ruling); 19m decides its map half: a FAIL-only companion that SKIPs where no map can be read.
vg3_main() {
set -u

check="${1:-}"; shift || true
plan=""; root=""; ss_override=""; a_sha=""; a_base=""; a_story=""; a_sprint=""; lead_root=""; a_review=""; story=""
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --plan) plan="${2:-}"; shift 2 ;;
    --root) root="${2:-}"; shift 2 ;;
    --sha) a_sha="${2:-}"; shift 2 ;;
    --base) a_base="${2:-}"; shift 2 ;;
    --story-file) a_story="${2:-}"; shift 2 ;;
    --sprint-status) ss_override="${2:-}"; shift 2 ;;
    --sprint) a_sprint="${2:-}"; shift 2 ;;
    --lead-root) lead_root="${2:-}"; shift 2 ;;
    --review) a_review="${2:-}"; shift 2 ;;
    *) echo "usage: ${BASH_SOURCE[0]} <4|7|8|10> (--plan <plan> | --story-file <p> --base <sha> --sha <sha>) [--root <repo>] [--sprint <N> --lead-root <dir>] | ${BASH_SOURCE[0]} 19m --review <file|none|multi-index> | ${BASH_SOURCE[0]} 7-reads --story-file <p> --base <pin> --sha <head> [--root <repo>]" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "validate-gate3-tables: $1 needs a value" >&2; exit 2; }
done
case "$check" in 4|7|7-reads|8|10|19m) ;; *) echo "usage: ${BASH_SOURCE[0]} <4|7|7-reads|8|10|19m> ..." >&2; exit 2 ;; esac

verdict() { # <PASS|FAIL|SKIP> <examined> <message> [<SKIP reason token | FAIL evidence path:line>]
  # GATE-ARM protocol: evidence is path:line (FAIL) or reason=<tok> (SKIP); only a PASS needs examined > 0.
  local v="$1" n="$2" r="$3" ev="ok"
  if [ "$n" -eq 0 ] && [ "$v" = "PASS" ]; then v="FAIL"; r="examined nothing: $r"; ev="reason=examined-nothing"; fi
  if [ "$v" = "FAIL" ] && [ "$ev" = "ok" ]; then ev="${4:-${story}:1}"; fi
  if [ "$v" = "SKIP" ]; then
    [ -n "${4:-}" ] || { echo "REFUSED: check $check: a SKIP names no reason token" >&2; exit 2; }
    ev="reason=$4"
  fi
  echo "GATE-ARM $check $v examined=$n $ev $r"
  if [ "$v" = "FAIL" ]; then exit 1; fi
  exit 0
}

if [ "$check" = 19m ]; then
  # Check 19m, the map half of check 19 (gate-validation.md `### 19m.`). Scope is the reviewer's own
  # Self-Discrimination Map heading (`^#+ *Self-Discrimination Map`, any case, outside a ``` / ~~~ fence; its section
  # runs to the next heading of the same or a higher level): no such heading SKIPs no-map-heading. Each of Pattern
  # 1, 2, 3 is named by `Pattern *<k>` or its check-19 slug, and dispositioned by CLEAR, REVISED, N/A, N-A or
  # `not[- ]matched` (any case) on a line from one of its mentions down to the line before the next mention of any
  # pattern. Patterns are looked for in each map section, then in the whole review file; a complete section makes
  # the whole file complete, so the whole file decides PASS and the heading decides scope only. When every map
  # section names no pattern and says N/A, SKIP map-not-applicable. Otherwise FAIL, citing the first map heading.
  [ -z "$plan" ] || { echo "REFUSED: check 19m takes --review from gate-transition.sh (gate-run.sh {REVIEW}); a --plan cannot supply it" >&2; exit 2; }
  case "$a_review" in
    '') echo "REFUSED: check 19m needs --review <file|none|multi-index>" >&2; exit 2 ;;
    none) verdict SKIP 0 "no gate-1 code-review file under the story's index form; check 19 SKIPS at gate 3 (Gate 2 only)" no-review-file ;;
    multi-index) verdict SKIP 0 "gate-1 code-review files under more than one index form; check 19 SKIPS at gate 3 (Gate 2 only)" multi-index ;;
  esac
  [ -f "$a_review" ] && [ -r "$a_review" ] || { echo "REFUSED: check 19m: review file unreadable: $a_review" >&2; exit 2; }
  res="$(awk '
    function men(s, k) {
      if (k == 1 && index(s, "reviewer-asserts-without-rerun")) return 1
      if (k == 2 && index(s, "ancestor-check-fabrication")) return 1
      if (k == 3 && index(s, "rubber-stamp-without-repl")) return 1
      return s ~ ("pattern[[:space:]]*" k "([^a-z0-9_]|$)")
    }
    function disp(s) {
      return s ~ /(^|[^a-z0-9_])(clear|revised|n\/a|n-a)([^a-z0-9_]|$)/ || s ~ /not[- ]matched/
    }
    # judge lines a..b: "ok", "missing=<k,..>" or "undispositioned=<k,..>"; NM = how many patterns it names
    function judge(a, b,   i, j, k, nm, ok, miss, und, s1, s2) {
      miss = ""; und = ""; s1 = ""; s2 = ""; NM = 0
      for (k = 1; k <= 3; k++) {
        nm = 0; ok = 0
        for (i = a; i <= b; i++) {
          if (!MK[i, k]) continue
          nm = 1
          for (j = i; j <= b && (j == i || !M[j]); j++) if (D[j]) { ok = 1; break }
          if (ok) break
        }
        if (!nm) { miss = miss s1 k; s1 = "," } else { NM++; if (!ok) { und = und s2 k; s2 = "," } }
      }
      if (miss != "") return "missing=" miss
      if (und != "") return "undispositioned=" und
      return "ok"
    }
    {
      n = NR; t = tolower($0); H[n] = 0; inf = 1
      if (f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/) f = 0
      else if (!f && $0 ~ /^[ \t]*(```|~~~)/) f = 1
      else if (!f) inf = 0
      if (!inf) {
        if (match($0, /^#+[[:space:]]/)) H[n] = RLENGTH - 1
        if (t ~ /^#+[[:space:]]*self-discrimination map/) { match($0, /^#+/); H[n] = RLENGTH; S[++ns] = n }
      }
      M[n] = 0
      for (k = 1; k <= 3; k++) { MK[n, k] = men(t, k); if (MK[n, k]) M[n] = 1 }
      D[n] = disp(t)
      NA[n] = (t ~ /(^|[^a-z0-9_])(n\/a|n-a)([^a-z0-9_]|$)/ || t ~ /not[- ]applicable/)
    }
    END {
      if (ns == 0) { print "SKIP 0 -"; exit }
      allna = 1
      for (s = 1; s <= ns; s++) {
        a = S[s]; lv = H[a]
        for (b = a + 1; b <= n && !(H[b] && H[b] <= lv); b++) ;
        r = judge(a, b - 1)
        if (r == "ok") { print "PASS " a " map-section-" s "-of-" ns; exit }
        na = 0; for (i = a; i <= b - 1; i++) if (NA[i]) na = 1
        if (NM > 0 || !na) allna = 0
      }
      r = judge(1, n)
      if (r == "ok") { print "PASS " S[1] " whole-review"; exit }
      if (allna) { print "NA " S[1] " -"; exit }
      print "FAIL " S[1] " " r
    }' "$a_review")" || { echo "REFUSED: check 19m: awk failed on $a_review" >&2; exit 2; }
  set -f; set -- $res; set +f
  case "${1:-}" in
    PASS) verdict PASS 1 "Self-Discrimination Map at line $2: Patterns 1-3 named and dispositioned ($3)" ;;
    SKIP) verdict SKIP 1 "no Self-Discrimination Map heading in $a_review; check 19 SKIPS at gate 3 (Gate 2 only)" no-map-heading ;;
    NA) verdict SKIP 1 "every Self-Discrimination Map section names no pattern and says N/A" map-not-applicable ;;
    FAIL) verdict FAIL 1 "Self-Discrimination Map present, Patterns 1-3 incomplete in every map section and in the whole review: $3 (each of Pattern 1, 2, 3 must be named with CLEAR, REVISED, N/A or not matched)" "$a_review:$2" ;;
    *) echo "REFUSED: check 19m: no reading from $a_review: '$res'" >&2; exit 2 ;;
  esac
fi

if [ "$check" = 7 ]; then
  sn="${a_sprint#[sS]}"
  case "$sn" in ''|*[!0-9]*) echo "REFUSED: check 7 needs --sprint <N> (digits, or sN); got '$a_sprint'" >&2; exit 2 ;; esac
  [ -n "$lead_root" ] && [ -d "$lead_root" ] || { echo "REFUSED: check 7 needs --lead-root <dir> (the lead checkout); got '$lead_root'" >&2; exit 2; }
fi
if [ -n "$plan" ]; then [ -r "$plan" ] || { echo "REFUSED: plan unreadable: $plan" >&2; exit 2; }; fi
if [ -z "$root" ]; then root="$(git rev-parse --show-toplevel 2>/dev/null)" || { echo "REFUSED: no repo" >&2; exit 2; }; fi
G() { git -C "$root" "$@"; }

field() { [ -n "$plan" ] || return 0; awk -v k="$1" 'index($0, k ":")==1 { sub(/^[^:]*:[ \t]*/, ""); print; exit }' "$plan"; }
head_sha="${a_sha:-$(field sha)}"; base_sha="${a_base:-$(field base)}"; story="${a_story:-$(field story-file)}"
[ -n "$head_sha" ] && [ -n "$base_sha" ] && [ -n "$story" ] || { echo "REFUSED: need sha, base and story-file (flags or --plan)" >&2; exit 2; }
G cat-file -e "${head_sha}^{commit}" 2>/dev/null || { echo "REFUSED: head $head_sha not in $root" >&2; exit 2; }
G cat-file -e "${base_sha}^{commit}" 2>/dev/null || { echo "REFUSED: base $base_sha not in $root" >&2; exit 2; }

tmp="$(mktemp -d "${TMPDIR:-/tmp}/g3t.XXXXXX")" || exit 2
trap 'rm -rf "$tmp"' EXIT
G cat-file -e "${head_sha}:${story}" 2>/dev/null || { echo "REFUSED: story file $story absent at $head_sha" >&2; exit 2; }
G show "${head_sha}:${story}" > "$tmp/story.head"
G diff --name-only "$base_sha" "$head_sha" > "$tmp/changed"
G diff -U0 "$base_sha" "$head_sha" > "$tmp/diff"
awk '/^\+/ && !/^\+\+\+/' "$tmp/diff" > "$tmp/added"
n_changed="$(grep -c . "$tmp/changed")" || n_changed=0
sdir="${story%/*}"

# c7_reads: check 7's worktree read set at the head, the ONE source for check 7 and for 7-reads. $tmp/r: the planning
# artifacts the story names (itself excluded); $tmp/arch: the architecture docs present at the head.
c7_reads() {
  sd="_bmad-output"; pa="$sd/planning-artifacts"
  pa_re="$(printf '%s' "$pa" | sed 's/\./\\./g')"
  # A fenced line (the FINDING GRAMMAR's FENCE RULE, merge-adversarial-shards.sh parse_shard, byte copy) names no input.
  # A fence still open at the end fences every later line: its opener's line number goes to $tmp/fopen (empty otherwise).
  : > "$tmp/fopen"
  P="$pa_re" FO="$tmp/fopen" awk '
    !fence { fo = FNR }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    { s = $0; while (match(s, ENVIRON["P"] "/[A-Za-z0-9_./-]+")) { print substr(s, RSTART, RLENGTH); s = substr(s, RSTART + RLENGTH) } }
    END { if (fence) print fo > ENVIRON["FO"] }
  ' "$tmp/story.head" | sed 's/[./]*$//' | awk '/\.[A-Za-z0-9]+$/' | sort -u > "$tmp/refs"
  S="$story" awk '$0 != ENVIRON["S"]' "$tmp/refs" > "$tmp/r"
  G ls-tree -r --name-only "$head_sha" -- docs/architecture.md "$pa/" \
    | awk '{ b=$0; sub(/.*\//, "", b) } $0=="docs/architecture.md" || b=="ARCHITECTURE-SPINE.md" || b ~ /^architecture[A-Za-z0-9_.-]*\.md$/' > "$tmp/arch"
}
if [ "$check" = 7-reads ]; then
  # The story's references are read at --base (the pin), never at --sha: a story edit past the pin is admitted outside
  # its AC section, so references taken at the head would let that edit name what it admits.
  G cat-file -e "${base_sha}:${story}" 2>/dev/null || { echo "REFUSED: story file $story absent at $base_sha" >&2; exit 2; }
  G show "${base_sha}:${story}" > "$tmp/story.head"
  c7_reads
  fo=""; read -r fo < "$tmp/fopen" || :
  [ -z "$fo" ] || { echo "REFUSED: 7-reads: $story: a fence opened at line $fo is never closed" >&2; exit 2; }
  { cat "$tmp/r" "$tmp/arch"; printf '%s\n' docs/architecture.md "$pa/prd.md"; } | sort -u
  exit 0
fi

case "$check" in
4)
  G ls-tree -r --name-only "$head_sha" -- "$sdir/" | awk '/\.md$/' > "$tmp/files"
  n="$(grep -c . "$tmp/files")" || n=0
  hits=0; empt=0; fof=""; fo=0
  while IFS= read -r f; do
    G show "${head_sha}:${f}" > "$tmp/f"
    h="$(grep -cE '\{\{.*\}\}|\[TODO\]|\[TBD\]|<placeholder>' "$tmp/f")" || h=0
    hits=$((hits + h))
    # Pass 2 (the file read again): only a line pass 1 recorded unfenced (uf) may be a heading that opens or ends the
    # Dev Agent Record; a fenced line stays the section's body text.
    e="$(awk '
      NR != FNR && (FNR in uf) && /^#+[ \t]+.*Dev Agent Record/ { on=1; lv=match($0,/[^#]/); pend=""; next }
      NR != FNR && (FNR in uf) && on && /^#+[ \t]/ { l=match($0,/[^#]/); if (pend!="") bad++; pend=""; if (l<=lv) on=0; next }
      NR != FNR && on && /^[ \t]*$/ { next }
      NR != FNR && on { ind=match($0,/[^ \t]/); bul=($0 ~ /^[ \t]*[-*][ \t]/)
           isf=($0 ~ /^[ \t]*[-*]?[ \t]*\*{0,2}[A-Za-z][^:]{0,60}:\*{0,2}([ \t]|$)/)
           if (pend!="") { if (isf && ind<=pind && (!bul || pbul)) bad++; pend="" }
           if ($0 ~ /^[ \t]*[-*]?[ \t]*\*{0,2}[A-Za-z][^:]{0,60}:\*{0,2}[ \t]*$/) { pend=$0; pind=ind; pbul=bul } }
      NR != FNR { next }
      # Pass 1: the FENCE RULE of the FINDING GRAMMAR (merge-adversarial-shards.sh parse_shard, byte copy), then record
      # every line it leaves unfenced. fo: the opener line of a fence still open at the end (the check FAILs on it).
      !fence { fo = FNR }
      fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
      !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
      fence { next }
      { uf[FNR] = 1 }
      END { if (pend!="") bad++; print bad+0, (fence ? fo : 0) }' "$tmp/f" "$tmp/f")" || e=0
    o="${e#* }"; e="${e%% *}"
    if [ -z "$fof" ] && [ "$o" != 0 ]; then fof="$f"; fo="$o"; fi
    empt=$((empt + e))
  done < "$tmp/files"
  [ -z "$fof" ] || verdict FAIL "$n" "a fence opened at line $fo is never closed" "$fof:$fo"
  if [ "$hits" -gt 0 ] || [ "$empt" -gt 0 ]; then verdict FAIL "$n" "placeholders=$hits empty_dev_record_fields=$empt"; fi
  verdict PASS "$n" "placeholders=0 empty_dev_record_fields=0"
  ;;
7)
  # Artifact consistency. A: every planning artifact the story names exists at the head; one absent there is missing if
  # present at the base, else acquitted when committed at the lead root's HEAD (lead=), else when under the gated
  # sprint dir outside stories/ and named on a deferred-AC bullet or before a "(...)" naming a deferred AC (produced=). B: an architecture doc and
  # the PRD exist; the architecture is stale only when older than the PRD AND the sprint has no architecture artifact
  # of its own. C (lead working tree, through sprint-status.sh's parser and resolver): the story and every sibling
  # story file of the sprint resolve from some entry. Entry-side defects (no entries, an entry naming no file) are
  # check 5's `check-stories`, which gate-transition.sh runs before gate-run.
  sp="s$sn"
  lead_root="${lead_root%/}"; case "$lead_root" in /*) ;; *) lead_root="$PWD/$lead_root" ;; esac
  rs=""
  c7_reads
  fo=""; read -r fo < "$tmp/fopen" || :
  [ -z "$fo" ] || verdict FAIL 1 "a fence opened at line $fo is never closed" "$story:$fo"
  nall="$(grep -c . "$tmp/r")" || nall=0
  sed "s|^|${head_sha}:|" "$tmp/r" | G cat-file --batch-check > "$tmp/rc"
  awk 'FILENAME == ARGV[1] { a[FNR] = $0; next } / missing$/ { print a[FNR] }' "$tmp/r" "$tmp/rc" > "$tmp/m0"
  nm0="$(grep -c . "$tmp/m0")" || nm0=0
  sed "s|^|${base_sha}:|" "$tmp/m0" | G cat-file --batch-check > "$tmp/bc"
  awk 'FILENAME == ARGV[1] { a[FNR] = $0; next } !/ missing$/ { print a[FNR] }' "$tmp/m0" "$tmp/bc" > "$tmp/inbase"
  awk 'FILENAME == ARGV[1] { b[$0] = 1; next } !($0 in b)' "$tmp/inbase" "$tmp/m0" > "$tmp/m1"
  sed 's|^|HEAD:|' "$tmp/m1" > "$tmp/m1h"
  if ! git -C "$lead_root" cat-file --batch-check < "$tmp/m1h" 2>/dev/null > "$tmp/lc"; then : > "$tmp/lc"; fi
  awk 'FILENAME == ARGV[1] { a[FNR] = $0; next } !/ missing$/ { print a[FNR] }' "$tmp/m1" "$tmp/lc" > "$tmp/lead"
  awk 'FILENAME == ARGV[1] { b[$0] = 1; next } !($0 in b)' "$tmp/lead" "$tmp/m1" > "$tmp/m2"
  nlead="$(grep -c . "$tmp/lead")" || nlead=0
  P="$pa/$sp/" PS="$pa/$sp/stories/" awk '
    FILENAME == ARGV[1] { ref[++nref] = $0; next }
    FNR == 1 { fm = ($0 == "---") }
    fm && FNR > 1 && $0 == "---" { fm = 0; next }
    fm && /^deferred_acs:/ { inda = 1; s = $0; while (match(s, /AC[0-9]+/)) { dac[substr(s, RSTART, RLENGTH)] = 1; s = substr(s, RSTART + RLENGTH) } next }
    fm && inda && /^[ \t]+-[ \t]*AC[0-9]+/ { match($0, /AC[0-9]+/); dac[substr($0, RSTART, RLENGTH)] = 1 }
    fm && /^[^ \t]/ { inda = 0 }
    fm { line[++nl] = $0; next }
    # Past the front matter a fenced line (the FENCE RULE of the FINDING GRAMMAR, merge-adversarial-shards.sh parse_shard,
    # byte copy) is never a deferred-AC bullet nor a line that names a path.
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    { line[++nl] = $0 }
    END {
      for (i = 1; i <= nref; i++) {
        r = ref[i]
        if (index(r, ENVIRON["P"]) != 1 || index(r, ENVIRON["PS"]) == 1) continue
        ok = 0
        for (j = 1; j <= nl && !ok; j++) {
          t = line[j]; k = index(t, r); if (!k) continue
          bul = 0
          if (match(t, /^[ \t]*[-*][ \t]+\*\*AC[0-9]+ \(/)) {
            s = substr(t, RSTART, RLENGTH); match(s, /AC[0-9]+/); if (substr(s, RSTART, RLENGTH) in dac) bul = 1
          }
          while (!ok && k) {
            c = substr(t, k + length(r), 1); u = substr(t, k + length(r))
            if (c !~ /[A-Za-z0-9_.\/-]/) {
              if (bul) ok = 1
              if (substr(u, 1, 1) == "`") u = substr(u, 2)
              if (substr(u, 1, 2) == " (") {
                u = substr(u, 3); e = index(u, ")"); if (e) u = substr(u, 1, e - 1)
                while (match(u, /AC[0-9]+/)) { if (substr(u, RSTART, RLENGTH) in dac) ok = 1; u = substr(u, RSTART + RLENGTH) }
              }
            }
            p = index(substr(t, k + 1), r); k = p ? k + p : 0
          }
        }
        if (ok) print r
      }
    }' "$tmp/m2" "$tmp/story.head" > "$tmp/prod"
  nprod="$(grep -c . "$tmp/prod")" || nprod=0
  cat "$tmp/lead" "$tmp/prod" > "$tmp/ok"
  awk 'FILENAME == ARGV[1] { b[$0] = 1; next } !($0 in b)' "$tmp/ok" "$tmp/m0" > "$tmp/m3"
  nr=$((nall - nm0 + nlead))
  miss="$(awk '{ printf "%s%s", s, $0; s = "," }' "$tmp/m3")"
  [ "$nr" -gt 0 ] || rs="$rs empty-referenced-set"
  [ -z "$miss" ] || rs="$rs missing=$miss"
  na="$(grep -c . "$tmp/arch")" || na=0
  if [ "$na" -eq 0 ]; then rs="$rs no-architecture-doc"
  elif ! G cat-file -e "${head_sha}:${pa}/prd.md" 2>/dev/null; then rs="$rs no-prd"
  elif ! grep -q "^${pa_re}/${sp}/" "$tmp/arch"; then
    set --; while IFS= read -r p; do set -- "$@" "$p"; done < "$tmp/arch"
    ta="$(G log -1 --format=%ct "$head_sha" -- "$@")"; tp="$(G log -1 --format=%ct "$head_sha" -- "$pa/prd.md")"
    [ "${ta:-0}" -ge "${tp:-0}" ] || rs="$rs stale=arch:${ta}<prd:${tp}"
  fi
  case "${BASH_SOURCE[0]}" in */*) ssh_="${BASH_SOURCE[0]%/*}/sprint-status.sh" ;; *) ssh_="./sprint-status.sh" ;; esac
  bash "$ssh_" list-stories --resolved --root "$lead_root" > "$tmp/ls" 2> "$tmp/ls.err"; lrc=$?
  [ "$lrc" -eq 0 ] || { echo "REFUSED: sprint-status.sh list-stories --resolved --root $lead_root exited $lrc: $(head -1 "$tmp/ls.err")" >&2; exit 2; }
  ne="$(grep -c . "$tmp/ls")" || ne=0
  awk -F'\t' '$4 != "-" && $4 != "" { print $4 }' "$tmp/ls" > "$tmp/res"
  grep -qxF -- "$story" "$tmp/res" || rs="$rs story-not-in-sprint-status"
  : > "$tmp/sib"
  for f in "$lead_root/$pa/$sp/stories/"*.md; do
    [ -e "$f" ] || continue
    printf '%s\n' "${f#"$lead_root"/}" >> "$tmp/sib"
  done
  case "$story" in
    */stories/*.md) grep -qxF -- "$story" "$tmp/sib" || { echo "REFUSED: $story is not among the sprint's story files ($pa/$sp/stories/*.md under $lead_root)" >&2; exit 2; } ;;
  esac
  unl="$(awk 'FILENAME == ARGV[1] { r[$0] = 1; next } !($0 in r) { sub(/.*\//, ""); printf "%s%s", s, $0; s="," }' "$tmp/res" "$tmp/sib")"
  [ -z "$unl" ] || rs="$rs story-files-without-entry=$unl"
  n=$((nr + na + ne))
  if [ -n "$rs" ]; then verdict FAIL "$n" "${rs# }"; fi
  xs=""; [ "$nlead" -eq 0 ] || xs="$xs lead=$nlead"; [ "$nprod" -eq 0 ] || xs="$xs produced=$nprod"
  verdict PASS "$n" "refs=$nr architecture=$na entries=$ne$xs"
  ;;
8)
  awk 'tolower($0) ~ /deployment (is )?complete|deployed (to|and|successfully)|deploy(ment)? (succeeded|done)/ && tolower($0) !~ /deploy-pending|not deployed|will be deployed|to be deployed|pending/' "$tmp/added" > "$tmp/claims"
  nc="$(grep -c . "$tmp/claims")" || nc=0
  [ "$n_changed" -gt 0 ] || verdict SKIP 0 "empty delta" not-in-scope
  if [ "$nc" -eq 0 ]; then verdict SKIP "$n_changed" "no deployment claim in added lines" not-in-scope; fi
  miss=""
  for k in first_run_failures transient_failures_cleared_on_retry persistent_failures per_action_attribution; do
    grep -qF "$k" "$tmp/added" || miss="$miss $k"
  done
  if [ -n "$miss" ]; then verdict FAIL "$nc" "deployment claimed ($nc line(s)); smoke fields missing:$miss"; fi
  verdict PASS "$nc" "deployment claimed with all four smoke fields"
  ;;
10)
  awk '!/^(docs\/|_bmad-output\/|\.claude\/)/ && !/(^|\/)tests?\// && !/\.md$/ && tolower($0) ~ /\.(graphql|gql|proto)$|schema|openapi|swagger|(^|\/)queries?\/|(^|\/)api\//' "$tmp/changed" > "$tmp/sch"
  ns="$(grep -c . "$tmp/sch")" || ns=0
  if [ "$ns" -eq 0 ]; then verdict SKIP "$n_changed" "no query/schema/API file in the delta" not-in-scope; fi
  if grep -qiE 'field[- ]by[- ]field' "$tmp/added" "$tmp/story.head"; then verdict PASS "$ns" "schema files touched; field-by-field evidence present"; fi
  verdict FAIL "$ns" "schema/API files touched ($(head -3 "$tmp/sch" | tr '\n' ' ')) with no field-by-field verification evidence"
  ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vg3_main "$@"
