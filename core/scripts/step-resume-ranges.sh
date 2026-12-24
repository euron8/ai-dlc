#!/bin/bash
# step-resume-ranges.sh -- the line ranges of a step file that a lead resuming inside it has to read.
#
# USAGE
#   step-resume-ranges.sh <file>.md#<value> <step file path> [--headings]
#     <file>.md#<value>  the snapshot's `- sub_step:` value, whole
#
# PRINTS `1-<b1> <a2>-<b2>`, or nothing when the value names no single section (read the whole file then):
#   1-<b1>     line 1 through the line before the next unfenced `## ` after the unfenced `## Resume`
#   <a2>-<b2>  the unique unfenced `### <value>. ` section, through the line before the next unfenced `#` or
#              `##` heading, or the next `### <row>. ` heading of another Resume row, or the end of the file
# Nothing is printed when the file has no `## Resume`, the value is no row of its table, zero or two headings
# carry the value, or the section does not start after line <b1>.
# With --headings, every unfenced `### ` heading follows as `<line>: <heading>`, ranges or none.
#
# EXIT 0 answered (ranges or none). 2 refused, nothing on stdout: bad arguments, an unreadable step file, or
# a <file> that is not the step file's basename.
#
# It never reads the snapshot: the caller hands it the value. ai-dlc-recover.sh runs it after a compaction and
# Rule 22 sends the lead to it at a pause-point resume.

srr_main() {
  local val="${1:-}" file="${2:-}" heads=0
  case "$#:${3:-}" in
    2:) ;;
    3:--headings) heads=1 ;;
    *) echo "usage: step-resume-ranges.sh <file>.md#<value> <step file path> [--headings]" >&2; return 2 ;;
  esac
  [[ "$val" =~ ^[A-Za-z0-9._-]+\.md#[A-Za-z0-9._-]+$ ]] \
    || { echo "step-resume-ranges: '$val' is not <file>.md#<value>" >&2; return 2; }
  [ "${val%%#*}" = "${file##*/}" ] \
    || { echo "step-resume-ranges: '$val' does not name ${file##*/}" >&2; return 2; }
  { [ -f "$file" ] && [ -r "$file" ]; } || { echo "step-resume-ranges: cannot read $file" >&2; return 2; }
  LC_ALL=C awk -v v="${val#*#}" -v heads="$heads" '
    function ranges(   i, r, b1, b2, a2, k, s, t, w, row) {
      r = 0
      for (i = 1; i <= n; i++) if (!F[i] && T[i] ~ /^## Resume[[:space:]]*$/) { r = i; break }
      if (!r) return
      b1 = n
      for (i = r + 1; i <= n; i++) if (!F[i] && T[i] ~ /^## /) { b1 = i - 1; break }
      for (i = r + 1; i <= b1; i++) if (!F[i] && T[i] ~ /^\|[[:space:]]*`[^`]+`[[:space:]]*\|/) {
        s = T[i]; sub(/^\|[[:space:]]*`/, "", s); sub(/`.*$/, "", s); row[s] = 1 }
      if (!(v in row)) return
      a2 = 0; k = 0
      for (i = 1; i <= n; i++) if (!F[i] && T[i] ~ /^### /) { split(T[i], w, " "); if (w[2] == v ".") { k++; a2 = i } }
      if (k != 1 || a2 <= b1) return
      b2 = n
      for (i = a2 + 1; i <= n; i++) {
        if (F[i]) continue
        if (T[i] ~ /^##?[[:space:]]/) { b2 = i - 1; break }
        if (T[i] ~ /^### /) { split(T[i], w, " "); t = w[2]
          if (substr(t, length(t)) == "." && (substr(t, 1, length(t) - 1) in row)) { b2 = i - 1; break } }
      }
      if (b1 >= 1 && b2 >= a2) print "1-" b1 " " a2 "-" b2
    }
    { T[NR] = $0
      if ($0 ~ /^[[:space:]]*(```|~~~)/) { fen = !fen; F[NR] = 1 } else F[NR] = fen }
    END {
      n = NR; ranges()
      if (heads) for (i = 1; i <= n; i++) if (!F[i] && T[i] ~ /^### /) print i ": " T[i]
    }' "$file" 2>/dev/null || return 2
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
srr_main "$@"
