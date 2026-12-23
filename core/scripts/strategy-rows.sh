#!/usr/bin/env bash
# strategy-rows.sh -- derive the test-strategy ids and lettered case rows from the stories' acceptance criteria.
#
# Usage: strategy-rows.sh --sprint <N> --stories-dir <dir> [--rows | --bind | --check-strategy <test-strategy.md>]
#
# Stories-test-strategy §5. The strategy id of an acceptance criterion and the letters of its cases are
# mechanical, so a script writes them and a seat does not:
#   - stories are taken in story order, the numeric order of the frontmatter `id:` (`S323-1.1`, `S323-1.2`, ... `S323-5.5`);
#   - every `- **AC<n>` line under a story's one Acceptance Criteria section heading (any level 1-6, any case, optional bold
#     and trailing colon, the whole heading; or the bold label `**Acceptance Criteria:**` alone on its line, which takes the
#     level of the nearest heading above it: both forms are the ones Check 31 in validate-ac-falsifiability.sh accepts) opens
#     one acceptance criterion, whose id is `ST<N>-<epic>.<story>-AC<label>` (`ST324-1.3-AC2`, `ST324-1.3-AC3a`), the
#     label `[0-9]+[a-z]?` read from that line, so adding or removing an AC moves no other AC's id; a story whose section
#     repeats a label is refused (exit 2, the label named); the section
#     ends at the next heading of the same or a shallower level (a label with no heading above it, at any heading), a deeper heading ends the criterion open at it and not the section, and an AC-form line
#     outside the section (`## Deferred ACs`, `## Dev Agent Record`) is ignored;
#   - an AC gets lettered cases exactly when its own text enumerates its own sub-items as parenthesized lowercase letters
#     in sequence from `(a)`, at least `(a)` and `(b)`. A `(x)` directly after a letter, digit, `_` or `)` (`AC3(c)`,
#     `f(a)`), after the word Rule, option, story, FR, AD, step, item, section or arm (any case of the first letter) alone
#     or as an id with hyphenated segments (`FR-S324-2 (a)`, `AD-12 (b)`), after an AC label `AC<n>` (`AC3 (a)`,
#     `AC2a (b)`), or after the word answer, is a citation and is not counted. When any unfenced continuation line of the AC opens with a parenthesized letter (after blanks, an optional list
#     marker `-`, `*`, `+` or `<digits>.` with blanks, and an optional `**`) and those list-headed letters run from `(a)`,
#     at least `(a)` and `(b)`, the AC's cases are those list-headed letters only and no `(x)` in its running prose is
#     counted; list-headed letters that do not run from `(a)` leave the prose collection in force. Every other AC is one
#     row with Case `-`.
#   - fences are the FINDING GRAMMAR's (merge-adversarial-shards.sh header; its FENCE RULE in parse_shard, copied byte for
#     byte into each story scanner here and bound by finding-grammar-binding): a fenced line, delimiters included, is never
#     a heading, an Acceptance Criteria label, an AC opener, nor a `## Strategy Test IDs` heading or table row; inside an
#     open AC it stays that AC's text but is never read for its lettering (neither its prose letters nor a list-headed one), and --bind leaves it byte-identical. Each scanner reads the story twice in one awk
#     (pass 1 marks the unfenced lines, pass 2 does the work). --check-strategy reads mapping rows from unfenced lines only.
#     A fence still open at end of file (a story's or the strategy document's) is refused, exit 2, naming the line it opened on.
#
#   --letters <story id>:AC<label>=<k>   (repeatable) force k lettered cases on one AC whose text names a case it does not
#                       letter (`S323-5.4:AC2=3`: "(a), (b) and the security-critical case"); the strategy says so where it uses it.
#
# MODES (exactly one; default --rows)
#   --rows              print `| Strategy id | Case | Story id |` rows, one per bindable case, in story order.
#   --bind              write each story's `## Strategy Test IDs` table: header, separator, one row per case with Kind and
#                       Resolves-to EMPTY (the dev fills them). Refuses (exit 3) a table that already has a filled Kind or
#                       Resolves-to cell; rewrites an empty or id-only table in place.
#   --check-strategy F  compare the mapping rows in the strategy document F (lines of the form
#                       `| ST<N>-<epic>.<story>-AC<label> | <case> | <story id> |`) with the derived rows; exit 1 on any
#                       difference, naming it.
# --check-strategy reads PENDING (exit 0) when a story table already has a filled Kind or Resolves-to cell, and when the
# strategy carries no mapping row of the grammar: such a series is past authoring or older than this grammar and is never a
# difference.
# Exit: 0 ok or PENDING, 1 difference, 2 usage, an unreadable input, or a story with a frontmatter id that carries no
# Acceptance Criteria section heading or bold label, more than one, no `- **AC<n>` line under it, or one AC label twice under it
# (every such story is listed on stderr), or a story or strategy document with a fence never closed, 3 --bind refused.
sr_main() {
set -u
LC_ALL=C; export LC_ALL
# The era token (core/scripts/era-token.sh, the one definition): --bind writes it as its own whole line ahead of every table it
# writes, and strategy-self-check.sh judges the Kind vocabulary only in a story whose Strategy Test IDs section carries that line.
# shellcheck source=era-token.sh
. "$(dirname "${BASH_SOURCE[0]:-$0}")/era-token.sh" || { echo "strategy-rows: cannot source era-token.sh beside this script" >&2; exit 2; }
ERA_TOKEN="$AI_DLC_ERA_TOKEN"

MODE=rows; SPRINT=""; DIR=""; STRAT=""; OVR=" "
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --sprint) SPRINT="${2:-}"; shift 2 ;;
    --stories-dir) DIR="${2:-}"; shift 2 ;;
    --rows) MODE=rows; shift ;;
    --bind) MODE=bind; shift ;;
    --check-strategy) MODE=strategy; STRAT="${2:-}"; shift 2 ;;
    --letters) OVR="$OVR${2:-} "; shift 2 ;;
    *) echo "strategy-rows: unknown argument '$1'" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "strategy-rows: $1 needs a value" >&2; exit 2; }
done
case "$SPRINT" in ''|*[!0-9]*) echo "strategy-rows: --sprint <N> is required and numeric" >&2; exit 2 ;; esac
[ -d "$DIR" ] || { echo "strategy-rows: --stories-dir '$DIR' is not a directory" >&2; exit 2; }

TMP="$(mktemp -d "${TMPDIR:-/tmp}/strategy-rows.XXXXXX")" || exit 2
trap 'rm -rf "$TMP"' EXIT

# Story files in story order: a sort key from the frontmatter id.
: > "$TMP/order"
n=0
for f in "$DIR"/*.md; do
  [ -f "$f" ] || continue
  id="$(awk 'NR==1 && $0!="---"{exit} /^id:/{print $2; exit}' "$f")"
  [ -n "$id" ] || continue
  key="${id#*-}"
  ep="${key%%.*}"; st="${key#*.}"
  case "$ep$st" in ''|*[!0-9]*) echo "strategy-rows: $f: id '$id' is not S<N>-<epic>.<story>" >&2; exit 2 ;; esac
  printf '%05d%05d\t%s\t%s\n' "$ep" "$st" "$id" "$f" >> "$TMP/order"
  n=$((n + 1))
done
[ "$n" -gt 0 ] || { echo "strategy-rows: no story file with a frontmatter id under $DIR" >&2; exit 2; }
sort "$TMP/order" > "$TMP/order.s"

# Derive: story-id <TAB> ST id <TAB> case, from the ACs.
: > "$TMP/derived"
while IFS="$(printf '\t')" read -r _ id f; do
  awk -v sp="$SPRINT" -v sid="$id" -v ovr="$OVR" -v sf="$TMP/secs.$id" '
    function flush(   s, tok, pre, nl, cnt, lab, sti, nh, j, lh, k) {
      if (!inac) return
      nl = 1; cnt = 0; delete seen
      nh = split(blk, acln, "\n"); lh = 0
      s = acln[1]; for (j = 2; j <= nh; j++) if (substr(bf, j, 1) == "1") s = s "\n" acln[j]
      for (j = 2; j <= nh; j++) {
        if (substr(bf, j, 1) == "1" && match(acln[j], /^[ \t]*(([-*+]|[0-9]+\.)[ \t]+)?(\*\*)?\([a-z]\)/)) {
          seen[index("abcdefghijklmnopqrstuvwxyz", substr(acln[j], RSTART + RLENGTH - 2, 1))] = 1; lh = 1
        }
      }
      if (lh) { for (k = 1; k in seen; k++) ; if (k > 2) s = ""; else delete seen }
      while (match(s, /\([a-z]\)/)) {
        tok = substr(s, RSTART + 1, 1); pre = substr(s, 1, RSTART - 1)
        s = substr(s, RSTART + RLENGTH)
        if (pre ~ /[A-Za-z0-9_)]$/) continue
        if (pre ~ /([Rr]ule|[Oo]ption|[Ss]tory|FR|AD|[Ss]tep|[Ii]tem|[Ss]ection|[Aa]rm|AC[0-9]+[a-z]?)(-[A-Za-z0-9.]+)* $/) continue
        if (pre ~ /[Aa]nswer $/) continue
        if (tok == "a" && !(1 in seen) && pre ~ /(^|[^A-Za-z])(of|to|in|for|by|from|at|on|with|per|see|under|than|against) $/) continue
        seen[index("abcdefghijklmnopqrstuvwxyz", tok)] = 1
      }
      while (nl in seen) { nl++; cnt++ }
      match(blk, /AC[0-9]+[a-z]?/); lab = substr(blk, RSTART, RLENGTH)
      if (lab in labs) dups = dups " " lab
      labs[lab] = 1
      if (i = index(ovr, " " sid ":" lab "=")) { cnt = substr(ovr, i + 2 + length(sid ":" lab)) + 0 }
      sti = "ST" sp "-" es "-" lab
      if (cnt >= 2) { for (i = 1; i <= cnt; i++) printf "%s\t%s\t%s\n", sid, sti, substr("abcdefghijklmnopqrstuvwxyz", i, 1) }
      else printf "%s\t%s\t-\n", sid, sti
      inac = 0; blk = ""; bf = ""
    }
    # The heading form is the one validate-ac-falsifiability.sh Check 31 DISARM trigger (grep -qiE on
    # `^#{1,6}[[:space:]]*\**[[:space:]]*Acceptance[[:space:]]+Criteria`) accepts: level 1-6, any case, optional bold; matched
    # WHOLE here (optional closing bold and `:`, then end of line), so `## Acceptance Criteria Evidence` is not one.
    function isac(r) {
      r = tolower(r)
      return r ~ /^[ \t]*\**[ \t]*acceptance[ \t]+criteria[ \t]*\**[ \t]*:?[ \t]*\**[ \t]*$/
    }
    # The second alternative of the same trigger, `^[[:space:]]*\*\*Acceptance[[:space:]]+Criteria`, is the bold label that
    # opens the section without a heading; matched WHOLE (bold, optional `:` inside or outside it, nothing after), so
    # `**Acceptance Criteria Evidence:**` is not one.
    function isl(r) {
      r = tolower(r)
      return r ~ /^[ \t]*\*\*[ \t]*acceptance[ \t]+criteria[ \t]*:?[ \t]*\*\*[ \t]*:?[ \t]*$/
    }
    BEGIN { es = sid; sub(/^[^-]*-/, "", es); sec = 0; secl = 0; curh = 0; nsec = 0; nac = 0; dups = "" }
    # Pass 2 (the story read again): a line pass 1 recorded unfenced (uf) may be a heading, a label or an AC opener;
    # a fenced one stays body text of the AC open at it.
    NR != FNR && (FNR in uf) && /^#/ {
      flush(); l = match($0, /^#+/) ? RLENGTH : 0; curh = l
      if (l <= 6 && isac(substr($0, l + 1))) { sec = 1; secl = l; nsec++; next }
      if (sec && l <= secl) sec = 0
      next
    }
    NR != FNR && (FNR in uf) && isl($0) { flush(); sec = 1; secl = curh ? curh : 7; nsec++; next }
    NR != FNR && (FNR in uf) && sec && /^- \*\*AC[0-9]+/ { flush(); inac = 1; nac++; blk = $0; bf = "1"; next }
    NR != FNR { if (inac) { blk = blk "\n" $0; bf = bf ((FNR in uf) ? "1" : "0") }; next }
    # Pass 1: the FENCE RULE of the FINDING GRAMMAR (merge-adversarial-shards.sh parse_shard, byte copy), then record
    # every line it leaves unfenced; fo is the line a fence still open at the end opened on (the record parse_shard keeps).
    !fence { fo = FNR }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    { uf[FNR] = 1 }
    END { flush(); print nsec, nac, (dups == "" ? "-" : substr(dups, 2)), (fence ? fo : 0) >> sf }
  ' "$f" "$f" >> "$TMP/derived" || exit 2
done < "$TMP/order.s"
# A fence still open at the end of a story fences every later line, so its ACs would vanish silently: refused in every
# mode (exit 2, each such story listed), ahead of PENDING.
OPEN=0
while IFS="$(printf '\t')" read -r _ id f; do
  read -r _ _ _ fo < "$TMP/secs.$id" || fo=0
  [ "${fo:-0}" = 0 ] || { echo "strategy-rows: $f: a fence opened at line $fo is never closed" >&2; OPEN=1; }
done < "$TMP/order.s"
[ "$OPEN" -eq 0 ] || exit 2
# A table with a filled Kind or Resolves-to cell is past authoring (the dev's work, ACs amended since): --check-strategy
# reads PENDING there, never a difference, and ahead of the section refusal below (--rows and --bind still refuse).
FILLED_ANY=0
while IFS="$(printf '\t')" read -r _ _ f; do
  r="$(awk -F'|' '
    function trim(x) { gsub(/^[ \t]+|[ \t]+$/, "", x); return x }
    NR != FNR && (FNR in uf) && /^## Strategy Test IDs[ \t]*$/ { sec = 1; next }
    NR != FNR && (FNR in uf) && /^## / { sec = 0 }
    NR != FNR && (FNR in uf) && sec && /^\|/ { c1 = trim($2); if (c1 == "Strategy id" || c1 ~ /^-+$/) next; if (trim($4) != "" || trim($5) != "") { print "F"; exit } }
    NR != FNR { next }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    { uf[FNR] = 1 }
  ' "$f" "$f")"
  [ -z "$r" ] || { FILLED_ANY=1; break; }
done < "$TMP/order.s"
pending() { echo "strategy-rows: PENDING -- $1"; exit 0; }
case "$MODE:$FILLED_ANY" in
  strategy:1) pending "a Strategy Test IDs table already carries a filled Kind or Resolves-to cell; the story is past authoring and this mode judges authoring-time tables only" ;;
esac

# Acceptance criteria are read only under the story's one Acceptance Criteria section (heading or bold label): judge every story, list every refusal.
BAD=0
while IFS="$(printf '\t')" read -r _ id f; do
  read -r ns na dl _ < "$TMP/secs.$id" || { echo "strategy-rows: $f: section count unreadable" >&2; BAD=1; continue; }
  [ "$dl" = "-" ] || { echo "strategy-rows: $f: AC label(s) $dl appear more than once under its Acceptance Criteria section; each AC label names one strategy id, so a story carries each label once" >&2; BAD=1; }
  if [ "$ns" -eq 0 ]; then echo "strategy-rows: $f: no Acceptance Criteria section heading or bold label; add a '## Acceptance Criteria' heading or the bold label '**Acceptance Criteria:**' over the story's AC lines" >&2; BAD=1
  elif [ "$ns" -gt 1 ]; then echo "strategy-rows: $f: $ns Acceptance Criteria sections; a story carries exactly one" >&2; BAD=1
  elif [ "$na" -eq 0 ]; then echo "strategy-rows: $f: no '- **AC<n>' line under its Acceptance Criteria section" >&2; BAD=1; fi
done < "$TMP/order.s"
[ "$BAD" -eq 0 ] || exit 2


case "$MODE" in
  rows)
    awk -F'\t' '{ printf "| %s | %s | %s |\n", $2, $3, $1 }' "$TMP/derived"
    ;;
  strategy)
    [ -f "$STRAT" ] || { echo "strategy-rows: --check-strategy '$STRAT' is not a file" >&2; exit 2; }
    awk -F'\t' '{ printf "| %s | %s | %s |\n", $2, $3, $1 }' "$TMP/derived" | sort > "$TMP/want"
    # Mapping rows are read from unfenced lines only: the FENCE RULE (FINDING GRAMMAR, byte copy) skips a fenced example.
    awk -v sp="$SPRINT" -v sfn="$STRAT" '
      BEGIN { re = "^\\| ST" sp "-[0-9]+\\.[0-9]+-AC[0-9]+[a-z]? \\| ([a-z]|-) \\| S" sp "-[0-9]+\\.[0-9]+ \\|$" }
      !fence { fo = FNR }
      fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
      !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
      fence { next }
      $0 ~ re { print }
      END { if (fence) { print "strategy-rows: " sfn ": a fence opened at line " fo " is never closed" > "/dev/stderr"; exit 2 } }
    ' "$STRAT" > "$TMP/have.u" || exit 2
    sort "$TMP/have.u" > "$TMP/have"
    [ -s "$TMP/have" ] || pending "$STRAT carries no mapping row of the \`| ST${SPRINT}-<epic>.<story>-AC<label> | <case> | <story id> |\` grammar (a strategy written before this grammar)"
    if cmp -s "$TMP/want" "$TMP/have"; then
      echo "strategy-rows: ok -- $(wc -l < "$TMP/want" | tr -d ' ') mapping row(s) in $STRAT equal the derived rows"; exit 0
    fi
    echo "strategy-rows: DIFFERENT -- '<' derived from the ACs only, '>' in $STRAT only:" >&2
    diff "$TMP/want" "$TMP/have" >&2 || true
    exit 1
    ;;
  bind)
    rc=0
    while IFS="$(printf '\t')" read -r _ id f; do
      awk -F'\t' -v sid="$id" '$1 == sid { printf "| %s | %s |\n", $2, $3 }' "$TMP/derived" > "$TMP/want.$$"
      awk '
        NR != FNR && (FNR in uf) && /^## Strategy Test IDs[[:space:]]*$/ { sec = 1; next }
        NR != FNR && (FNR in uf) && /^## / { sec = 0 }
        NR != FNR && (FNR in uf) && sec && /^\|/ { print }
        NR != FNR { next }
        fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
        !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
        fence { next }
        { uf[FNR] = 1 }
      ' "$f" "$f" > "$TMP/have.raw.$$"
      # data rows only: drop the header and the separator
      awk -F'|' '
        function trim(x) { gsub(/^[ \t]+|[ \t]+$/, "", x); return x }
        { c1 = trim($2); if (c1 == "Strategy id" || c1 ~ /^-+$/) next
          printf "| %s | %s |\n", c1, trim($3)
          if (trim($4) != "" || trim($5) != "") filled = 1 }
        END { if (filled) print "FILLED" > "/dev/stderr" }
      ' "$TMP/have.raw.$$" > "$TMP/have.$$" 2> "$TMP/filled.$$"
      if [ -s "$TMP/filled.$$" ]; then
        echo "strategy-rows: REFUSED $f: the table has a filled Kind or Resolves-to cell; --bind never overwrites the dev's work" >&2
        rc=3; continue
      fi
      awk -v want="$TMP/want.$$" -v tok="$ERA_TOKEN" '
        function emit(   l) {
          print tok; print ""
          print "| Strategy id | Case | Kind | Resolves to |"; print "|---|---|---|---|"
          while ((getline l < want) > 0) print substr(l, 1, length(l) - 2) " |  |  |"
          close(want); done = 1
        }
        NR != FNR && (FNR in uf) && /^## Strategy Test IDs[[:space:]]*$/ { print; sec = 1; print ""; next }
        NR != FNR && (FNR in uf) && sec && /^## / { if (!done) emit(); print ""; sec = 0 }
        NR != FNR && (FNR in uf) && sec && $0 == tok { next }
        NR != FNR && (FNR in uf) && sec && /^\|/ { if (!done) emit(); next }
        NR != FNR && (FNR in uf) && sec && /^[[:space:]]*$/ { next }
        NR != FNR { print; next }
        fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
        !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
        fence { next }
        { uf[FNR] = 1 }
        END { if (sec && !done) emit() }
      ' "$f" "$f" > "$TMP/new.$$" && cat "$TMP/new.$$" > "$f"
      rm -f "$TMP/want.$$" "$TMP/have.raw.$$" "$TMP/have.$$" "$TMP/filled.$$" "$TMP/new.$$"
    done < "$TMP/order.s"
    exit "$rc"
    ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
sr_main "$@"
