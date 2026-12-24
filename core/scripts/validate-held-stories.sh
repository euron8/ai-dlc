#!/usr/bin/env bash
# validate-held-stories.sh -- while the account is owed (see ACCOUNTED), every ready-for-dev story of
# the sprint is either dispatched or held; in every phase, every hold names its unblock action, is not
# stale, and is not old.
#
# THE DEFECT (BL-839). A story the lead decides to hold (a wave-2 story waiting on its predecessor,
# a story waiting on an amendment) lived only in the lead's context. A compaction dropped it, and
# nothing at a wave join or at implementation's exit noticed a story that was neither in flight nor
# held: it stayed `ready-for-dev` and the sprint moved on without it.
#
# THE GRAMMAR (this header is its one home; every prose carrier cites it). A hold is ONE line under
# `## Open Items` in pipeline-snapshot.md:
#
#   - held: <story-id> until <unblock action> since <epoch>
#
#   <story-id>       one word: the sprint-status yaml key (`story-320-4`), the `<epic>.<index>` form
#                    (`2.1`), the `story-<epic>-<index>` stem (`story-2-1`) or the dispatch name
#                    `s<N>-<epic>-<index>` (`s320-2-1`), the last three derived from the entry's
#                    `file:` basename. An id that resolves to no story is a MALFORMED-HOLD.
#   <unblock action> free text, non-empty, with no ` since ` inside it
#   <epoch>          integer seconds (`date +%s`) at which the hold was written or last re-confirmed
#
# A CONTENT hold is one whose <unblock action> is only predecessor dev-branch tokens
# `dev/sprint-<N>/story-<index>`, comma-separated (`until dev/sprint-324/story-1-1` or
# `until dev/sprint-324/story-1-1,dev/sprint-324/story-2-1`): the story waits on that work existing.
# Any other prerequisite (a probe, an amendment, an operator action) is its OWN hold line for the
# same story, in free text, closed by hand. An ordering-only edge (land after, no content read)
# writes no hold line.
#
# A story FILE declares a content edge with the frontmatter key `needs_tip: [<story>, ...]` (one
# single-line inline list of story names, spelled as a <story-id>); `sprint-status.sh list-edges`
# reads it and `list-edges --holds` prints the hold lines for it. A TOKEN HOLD is a hold line that
# is a content hold, judged one line at a time, whether or not the story also carries a free-text
# hold; the whole token is compared, sprint number included. This program compares tokens against
# the third field of `list-edges` and never derives one itself.
#
# The lead writes a hold with `snapshot-update.sh --open-item 'held: <id> until <action> since <epoch>'`
# when it holds a story, and removes it when it dispatches the story with
# `snapshot-update.sh --close-item 'held: <id> until <action> since '`: the whole action and the
# trailing ` since ` keep two hold lines for one story, and `held: story-320-1` against
# `held: story-320-10`, apart.
#
# MET (a content hold's branch). The predecessor's lead record `<git common dir>/ai-dlc/stories/
# s<N>-<index>` (written by dispatch-story.sh) carries `dispatch:`, `worktree:` and `deliverable:`;
# MET reads those recorded values and never recomputes a path. A branch is met when
#   - the branch exists, carries a commit past the recorded dispatch sha (`git rev-list
#     <dispatch>..<branch>` non-empty), the worktree `git worktree list` shows on it, when one is
#     present, has no tracked modification (`git status --porcelain --untracked-files=no` empty), and
#     the recorded deliverable is committed, non-empty, at the branch tip; or
#   - the branch no longer exists and the deliverable's path below the recorded worktree is in the
#     lead checkout's HEAD tree (the work merged into the sprint branch).
# MET says the report is committed and the tracked tree is clean, no more. A report that is only on
# disk is never enough: a live branch short of MET by that commit alone prints PENDING (FINDINGS). No
# commit past the dispatch sha, or a tracked modification, is a silent not-met.
# A branch with no record, a record with no `deliverable:` line, a record whose deliverable is not
# below its worktree (no `worktree:` line included), or a gone branch whose deliverable is not in
# HEAD, is HOLD-UNEVALUABLE, never a silent not-met (the one carve-out is CHAINS). git runs only when
# at least one content hold names a story that is still pre-dispatch.
# A record lacks `worktree:` or `deliverable:` when it was written before dispatch-story.sh wrote the
# lines, or by a dispatch that failed after its record call (a re-run is refused and
# `--record-dispatch` never writes them). Remedy: make the record carry both `worktree: <path>` and
# `deliverable: <path>`, the second below the first, by appending each missing line and correcting a
# wrong one in place (the first line of a key is the one read). The worktree path is the one the
# predecessor was dispatched in; the deliverable path is copied from the predecessor's brief
# `Deliverable:` line (its In-Flight Teammates row), never derived from the story index. With either
# path unknown, decide MET by hand on the criteria above.
#
# ACCOUNTED. A story is PRE-DISPATCH when its implementation-view status is `ready-for-dev`, or is
# `draft` while the snapshot's `current_step_file:` is `implementation.md`. The account is OWED unless
# the first `current_step_file:` line's value, trimmed and stripped of any path prefix, is a bare step
# file name (`^[A-Za-z0-9_.-]+\.md$`) other than `implementation.md`. An absent line, an empty value or
# a decorated value (`implementation.md (Story 2.1)`, backticks) owes it: never a silent pass on an
# absent or unreadable phase. Only UNACCOUNTED and MISSING-HOLD read whether the account is owed;
# every other finding reads PRE-DISPATCH alone, in every phase. A story is accounted when it
# is not pre-dispatch, or it has a dispatch record `<git common dir>/ai-dlc/stories/s<N>-<e>-<i>`
# (<N> from the story file's `s<N>/stories/` directory; a file elsewhere has no record name, and git
# runs only for a story that would otherwise read UNACCOUNTED, in a root carrying `.git`), or it
# has a hold line, or an In-Flight Teammates row of ANY status names it in its role or deliverable
# cell. A cell names a story when it carries the yaml key, `story <epic>.<index>` or
# `story-<epic>-<index>` (the file stem carries the last), bounded so `1.3` is not `1.30` and
# `story-320-1` is not `story-320-10`. A dispatched story stays ready-for-dev until gate 1, which is
# why a row is evidence and the status alone is not. The spawn ledger is NEVER read: its dev and ops
# rows carry no story token (14 of 14 on the reference consumer's s320).
#
# FINDINGS (stdout, one per line; the second form in parentheses is `-` when the file is not a
# `story-<e>-<i>-*.md`):
#   UNACCOUNTED <key> (<e>.<i>)          the account owed, pre-dispatch, no hold, no row
#   STALE-HOLD <key> (<e>.<i>)           a hold on a story no longer pre-dispatch: close it
#   AGED-HOLD <key> (<e>.<i>) <hours>h   now - since exceeds AI_DLC_HOLD_MAX_HOURS (default 4):
#                                        take the unblock action, or re-confirm and re-stamp `since`
#   MALFORMED-HOLD <line>                an Open Items line opening `- held:` that does not parse,
#                                        or whose <story-id> resolves to no story
#   UNBLOCKED <key> (<e>.<i>) <branch>[,<branch>...]
#                                        every hold line on a pre-dispatch story is a content hold
#                                        and every branch it names is MET; followed by the commands
#                                        to run, in order, in the same turn:
#                                          `  run: bash scripts/ai-dlc/dispatch-story.sh s<N>-<e>-<i> <base>`
#                                          `  run: bash scripts/ai-dlc/snapshot-update.sh --close-item '<close>'`
#                                        (one close per hold line). <base> is the one branch, or the
#                                        branch tip that contains every other; a gone (merged) branch
#                                        leaves the lead checkout's branch. No story file
#                                        `story-<e>-<i>-*.md` prints `  run: -` for the dispatch.
#   HOLD-UNEVALUABLE <key> (<e>.<i>) <branch> <reason>
#                                        a content hold's branch MET cannot be decided (see MET); for
#                                        a record whose `worktree:` or `deliverable:` line is
#                                        missing or wrong, the remedy is in MET above
#   PENDING <key> (<e>.<i>) <branch> <text>
#                                        printed (not a finding, the exit status is unchanged), one
#                                        per branch: the branch is met but for its report, which is
#                                        not committed at the tip. The story prints no UNBLOCKED; do
#                                        what the text says
#   NEEDS-MERGE <key> (<e>.<i>) <branch>,<branch>...
#                                        every branch is MET but no tip contains the others: merge
#                                        them into one base, then dispatch; no command is printed
#   MISSING-HOLD <key> <pred-key>        (then `  run: <the line `list-edges --holds` renders>`, as
#                                        is) evaluated only while the account is owed (ACCOUNTED): a
#                                        story that is pre-dispatch, has no dispatch record and no
#                                        In-Flight row, and declares `needs_tip: [<pred>]`, with no
#                                        token hold carrying that predecessor's token: write the
#                                        `list-edges --holds` line
#   UNDECLARED-HOLD <key> <token>        (then `  run: bash scripts/ai-dlc/snapshot-update.sh
#                                        --close-item 'held: <id> until <action> since '`) a token
#                                        hold on a story whose `needs_tip` does not give that
#                                        token (a story of another sprint included): close the hold,
#                                        or declare the edge in the story file
#   EDGE-INVALID <reason>                `list-edges` exited non-zero (2: an unresolved name, a
#                                        self-edge, a cycle, a predecessor with no s<N>/stories/
#                                        file, a block list; any other exit: its first stderr
#                                        line); reported last, under exit 1, never exit 2
#   edges: PENDING -- no story declares needs_tip
#                                        printed (not a finding) when no story declares an edge; then
#                                        neither MISSING-HOLD nor UNDECLARED-HOLD is evaluated
# CHAINS. A content hold whose predecessor is itself pre-dispatch with no dispatch record AND no
# In-Flight Teammates row naming it reads as not met, silently, never HOLD-UNEVALUABLE. A predecessor
# a row names was dispatched, so its missing record stays HOLD-UNEVALUABLE.
#
# GATE POPULATION (`--gate-population`). Which holds leave the population of Checks 1 and 4 at the
# sprint-review and retro gates (gate-validation.md). For each held story (hold lines naming one story
# by different ids are one story), in snapshot order, it prints ONE line and evaluates nothing else
# (no account, no age, no MET):
#   HELD <key> (<e>.<i>)          an escalation entry of the story's sprint N (a `## ` or `### `
#                                 heading of docs/escalations/pending.md, or of pending-archive.md
#                                 when that file is readable, and its body; the heading names `S<N>`
#                                 or `s<N>` not followed by a digit, the token
#                                 validate-escalation-resolution.sh scopes by; N is the story file's
#                                 `s<N>/stories/` directory) carries a line OPENING
#                                 with `Operator authorization:` (after blanks, an optional `-`/`>` and
#                                 `**`) that names the story by its hold id, yaml key, `<e>.<i>` or
#                                 file stem, as a whole token: `1.3` is not `1.30`, and neither `1.3`
#                                 nor `2.1` is inside `2.1.3` (deploy-validate-run.sh's waiver-AC rule,
#                                 with a dotted neighbour also refused).
#                                 Story ids restart per sprint, so another sprint's entry rules nothing
#   HELD-UNRULED <key> (<e>.<i>)  no such line, or a story file outside any `s<N>/stories/`: the
#                                 story stays in the population
#   MALFORMED-HOLD <line>         a `- held:` or column-0 `held:` line outside the grammar, or an
#                                 Open Items `held:` line indented or behind `*`/`+`: no story
#                                 leaves for it
# A column-0 `held:` line with no bullet (the line `snapshot-update.sh --line-replace` wrote before it
# added the bullet) is read as its `- held:` form. An id that resolves to no story prints itself with
# `(-)` as HELD-UNRULED. Then
#   RESULT held=<n> unruled=<n> malformed=<n>
# and exit 0. Exit 2 (one stderr line naming which) on no snapshot, no pending.md, no
# `## Open Items`, an unclosed fence or a list-stories refusal. The default mode reads only the
# bulleted `- held:` line, so the story an unbulleted line names reads UNACCOUNTED there while the
# account is owed.
#
# usage: validate-held-stories.sh [--root <dir>] [--snapshot <path>] [--gate-population]
#   --root defaults to the project root found by walking up for a marker (never by counting `..`);
#   --snapshot defaults to <root>/_bmad-output/pipeline-snapshot.md.
#   The stories come from the sibling `sprint-status.sh list-stories --root <root>` and `list-edges`; this
#   program never parses the yaml itself. AI_DLC_NOW (integer seconds) overrides the clock.
#
# FENCES. A snapshot line inside a code fence (opened by 3+ backticks whose info string carries no
# backtick, or 3+ tildes; closed only by the opener's character, at least as long, alone on its line)
# is read by no rule: not `current_step_file:`, a `## ` section, `- held:` or an In-Flight row; a
# fence still open at the end of the snapshot is unevaluable.
#
# exit: 0 clean; 1 any finding; 2 unevaluable -- no snapshot, no `## Open Items` section, an unclosed
#   fence, the sibling absent or exiting non-zero or printing a line that is not three tab-separated
#   fields, a bad AI_DLC_NOW / AI_DLC_HOLD_MAX_HOURS. Never a silent pass on an absent
#   input. An EMPTY list-stories answer (exit 0) is a sprint with no stories, accounted trivially.
#
vhs_main() {
set -u

# --- AI_DLC_ROOT ------------------------------------------------------------
# Walk UP for a marker, never a fixed number of `..` hops: this runs from <root>/core/scripts/ and
# from a consumer's <root>/scripts/ai-dlc/. Inline on purpose, as in every script that needs it.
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
  echo "held-stories: UNEVALUABLE -- cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root, or pass --root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

unevaluable() { printf 'held-stories: UNEVALUABLE -- %s\n' "$1" >&2; exit 2; }

ROOT=""; SNAP=""; GP=0
while [ $# -gt 0 ]; do
  case "$1" in
    --root)     [ $# -ge 2 ] && [ -n "$2" ] || unevaluable "--root needs a directory"; ROOT="$2"; shift 2 ;;
    --snapshot) [ $# -ge 2 ] && [ -n "$2" ] || unevaluable "--snapshot needs a path"; SNAP="$2"; shift 2 ;;
    --gate-population) GP=1; shift ;;
    -h|--help)  awk '$0 == "vhs_main() {" { exit } NR >= 2' "${BASH_SOURCE[0]}"; exit 0 ;;
    *)          unevaluable "unknown argument '$1'" ;;
  esac
done
[ -n "$ROOT" ] || ROOT="$AI_DLC_ROOT"
[ -d "$ROOT" ] || unevaluable "the project root $ROOT is not a directory"
ROOT="$(cd "$ROOT" && pwd)"
[ -n "$SNAP" ] || SNAP="$ROOT/_bmad-output/pipeline-snapshot.md"

NOW="${AI_DLC_NOW:-$(date +%s)}"
case "$NOW" in ''|*[!0-9]*) unevaluable "AI_DLC_NOW '$NOW' is not integer seconds" ;; esac
MAXH="${AI_DLC_HOLD_MAX_HOURS:-4}"
case "$MAXH" in ''|*[!0-9]*) unevaluable "AI_DLC_HOLD_MAX_HOURS '$MAXH' is not a whole number of hours" ;; esac

# HS_FENCE: the snapshot's code-fence reader (header: FENCES; the grammar of join-remediator-shards.sh src_ids), the one
# copy that evaluate and gate_population both splice into their awk program. It skips every line inside a fence, so each
# program places it after the rules that read its other input files and end in `next`.
HS_FENCE='
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
'

# evaluate <stories.tsv> <snapshot> -> findings on stdout; awk exit 0 clean, 1 findings, 3 no Open Items,
# 4 an unclosed fence
evaluate() {
  awk -F '\t' -v now="$NOW" -v maxs="$((MAXH * 3600))" -v candf="$3" -v edgeon="$5" '
    function has_lit(t, needle,    s, p, off, a, pre, post) {
      if (needle == "") return 0
      s = t; off = 0
      while ((p = index(s, needle)) > 0) {
        a = off + p
        pre = (a == 1) ? "" : substr(t, a - 1, 1)
        post = substr(t, a + length(needle), 1)
        if (pre !~ /[a-z0-9]/ && post !~ /[0-9]/) return 1
        off = a; s = substr(t, off + 1)
      }
      return 0
    }
    function row_names(t, k) {
      return has_lit(t, tolower(key[k])) || has_lit(t, stem[k]) || (ei[k] != "" && has_lit(t, "story " ei[k]))
    }
    function hold_story(id,    k, x) {
      for (k = 1; k <= n; k++) {
        if (id == key[k] || id == ei[k] || id == stem[k]) return k
        if (ei[k] != "") { x = ei[k]; sub(/\./, "-", x); if (id ~ ("^s[0-9]+-" x "$")) return k }
      }
      return 0
    }
    function declared(k, t,    e) {
      for (e = 1; e <= ne; e++) if (ek[e] == key[k] && et[e] == t) return 1
      return 0
    }
    function pre(k) { return st[k] == "ready-for-dev" || (impl && st[k] == "draft") }
    # header: ACCOUNTED; acct starts true and only a bare non-implementation step file clears it
    function owed(k) { return acct && pre(k) }
    function label(k) { return key[k] " (" (ei[k] == "" ? "-" : ei[k]) ")" }
    function trim(s) { sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s); return s }
    BEGIN { acct = 1 }
    # Keyed on the file NAME, never `FNR == NR`: an EMPTY stories answer (a sprint with no
    # entries) would otherwise make the snapshot read as the stories file.
    FILENAME == ARGV[1] {
      n++; key[n] = $1; st[n] = $2; b = $3; sub(/.*\//, "", b)
      ei[n] = ""; stem[n] = ""; rec[n] = ""
      if (match(b, /^story-[0-9]+-[0-9]+/)) {
        stem[n] = substr(b, 1, RLENGTH); x = substr(b, 7, RLENGTH - 6); split(x, q, "-"); ei[n] = q[1] "." q[2]
        if (match($3, /(^|\/)s[0-9]+\/stories\//)) { y = substr($3, RSTART, RLENGTH); sub(/^\//, "", y); sub(/\/.*/, "", y); rec[n] = y "-" q[1] "-" q[2] }
      }
      next
    }
    FILENAME == ARGV[3] { ne++; ek[ne] = $1; ep[ne] = $2; et[ne] = $3; next }
    { sub(/\r$/, "") }
'"$HS_FENCE"'
    !csf &&/^-[ \t]*current_step_file:/ {
      csf = 1; v = $0; sub(/^-[ \t]*current_step_file:/, "", v); v = trim(v); sub(/.*\//, "", v)
      impl = (v == "implementation.md")
      if (v ~ /^[A-Za-z0-9_.-]+\.md$/ && !impl) acct = 0
    }
    /^## / { sec = trim(substr($0, 4)); if (sec == "Open Items") oi = 1; hdr = 0; next }
    sec == "Open Items" && /^-[ \t]*held:/ {
      L = $0; sub(/[ \t]+$/, "", L)
      ok = (L ~ /^- held: [^ ]+ until [^ ].* since [0-9]+$/)
      if (ok) {
        split(L, w, " "); id = w[3]
        match(L, / since [0-9]+$/); since = substr(L, RSTART + 7)
        act = substr(L, length("- held: " id " until ") + 1); act = substr(act, 1, length(act) - (length(L) - RSTART + 1))
        if (index(act, " since ") > 0 || trim(act) == "") ok = 0
      }
      if (!ok) { print "MALFORMED-HOLD " L; f++; next }
      nh++; hid[nh] = id; hs[nh] = since + 0; hl[nh] = L; ha[nh] = trim(act)
      next
    }
    sec == "In-Flight Teammates" && /\|/ {
      line = $0; sub(/^[ \t]*\|/, "", line); sub(/\|[ \t]*$/, "", line)
      nc = split(line, c, "|")
      if (trim(c[1]) ~ /^-+$/) next
      if (!hdr) {
        hdr = 1; ri = 2; di = 3
        for (j = 1; j <= nc; j++) { h = tolower(trim(c[j])); if (h == "role") ri = j; if (h == "deliverable") di = j }
        next
      }
      rows = rows " | " tolower(c[ri]) " | " tolower(c[di])
      next
    }
    END {
      if (fence) exit 4
      if (!oi) exit 3
      for (h = 1; h <= nh; h++) {
        k = hold_story(hid[h]); if (!k) { print "MALFORMED-HOLD " hl[h]; f++; continue }
        if (!pre(k)) { print "STALE-HOLD " label(k); f++; continue }
        if (!held[k]) { ord[++no] = k; allc[k] = 1; brs[k] = ""; cls[k] = "" }
        held[k] = 1
        if (now - hs[h] > maxs) { printf "AGED-HOLD %s %dh\n", label(k), int((now - hs[h]) / 3600); f++ }
        # a CONTENT hold (header: THE GRAMMAR): only dev-branch tokens, comma-separated
        a = ha[h]; gsub(/[ \t]*,[ \t]*/, ",", a)
        if (a !~ /^dev\/sprint-[0-9]+\/story-[A-Za-z0-9_][A-Za-z0-9_-]*(,dev\/sprint-[0-9]+\/story-[A-Za-z0-9_][A-Za-z0-9_-]*)*$/) { allc[k] = 0; continue }
        nb = split(a, bb, ",")
        for (j = 1; j <= nb; j++) if (index("," brs[k] ",", "," bb[j] ",") == 0) brs[k] = brs[k] (brs[k] == "" ? "" : ",") bb[j]
        if (edgeon) for (j = 1; j <= nb; j++) {
          tk[k] = tk[k] "," bb[j] ","
          if (!declared(k, bb[j])) { print "UNDECLARED-HOLD " key[k] " " bb[j]; print "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item \047held: " hid[h] " until " ha[h] " since \047"; f++ }
        }
        cls[k] = cls[k] "\t" "held: " hid[h] " until " ha[h] " since "
      }
      for (o = 1; o <= no; o++) {
        k = ord[o]; if (!allc[k] || brs[k] == "") continue
        dn = "-"
        nb = split(brs[k], bb, ",")
        for (j = 1; j <= nb; j++) for (k2 = 1; k2 <= n; k2++) {
          if (!pre(k2) || rec[k2] == "" || row_names(rows, k2)) continue
          r = rec[k2]; i = index(r, "-")
          if (bb[j] == "dev/sprint-" substr(r, 2, i - 2) "/story-" substr(r, i + 1)) print "P\t" bb[j] > candf
        }
        if (rec[k] != "") dn = rec[k]
        else if (ei[k] != "") { x = ei[k]; sub(/\./, "-", x); s = brs[k]; sub(/^dev\/sprint-/, "", s); sub(/\/.*/, "", s); dn = "s" s "-" x }
        print "C\t" label(k) "\t" dn "\t" brs[k] cls[k] > candf
      }
      if (edgeon) for (k = 1; k <= n; k++) {
        if (!owed(k) || row_names(rows, k)) continue
        for (e = 1; e <= ne; e++)
          if (ek[e] == key[k] && index(tk[k], "," et[e] ",") == 0) print "M\t" key[k] "\t" (rec[k] == "" ? "-" : rec[k]) "\t" ep[e] "\t" e > candf
      }
      for (k = 1; k <= n; k++) {
        if (!owed(k) || held[k]) continue
        if (row_names(rows, k)) continue
        # the dispatch record decides in the shell (header: ACCOUNTED); no record name, no lookup
        if (rec[k] != "") print "U\t" label(k) "\t" rec[k] > candf
        else { print "UNACCOUNTED " label(k); f++ }
      }
      exit (f > 0) ? 1 : 0
    }
  ' "$1" "$2" "$4"
}

# --- content holds (header: MET) --------------------------------------------
# hs_git <git args...>: git in the lead checkout with no leaked GIT_* location, stdin closed.
hs_git() { ( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE; cd "$ROOT" && git "$@" < /dev/null ); }
# hs_phys <dir> -> its physical path, or empty
hs_phys() { ( cd "$1" 2> /dev/null && pwd -P ); }
# hs_met <branch> -> 0 met, 1 not met, 2 unevaluable, 3 met but for the report's commit (HM_WHY is the text of 2 and 3);
# reads HS_GCD, HS_WTL
hs_met() {
  local b="$1" rn rf k v dsp="" wtr="" dlv="" rel="" wtl="" ln fix
  rn="${b#dev/sprint-}"; rn="s${rn%%/*}-${b#dev/sprint-*/story-}"
  rf="$HS_GCD/ai-dlc/stories/$rn"
  [ -f "$rf" ] || { HM_WHY="no dispatch record at $rf"; return 2; }
  while IFS= read -r ln || [ -n "$ln" ]; do
    k="${ln%%: *}"; v="${ln#*: }"
    case "$k" in
      dispatch) [ -n "$dsp" ] || dsp="$v" ;;
      worktree) [ -n "$wtr" ] || wtr="$v" ;;
      deliverable) [ -n "$dlv" ] || dlv="$v" ;;
    esac
  done < "$rf"
  fix="the record needs both worktree: <path> (the predecessor worktree) and deliverable: <path> (copied from the predecessor brief Deliverable: line), the second below the first: append each missing line, correct a wrong one in place, or decide MET by hand"
  [ -n "$dlv" ] || { HM_WHY="the dispatch record $rf carries no deliverable: line; $fix"; return 2; }
  case "$dlv" in "$wtr"/?*) [ -n "$wtr" ] && rel="${dlv#"$wtr"/}" ;; esac
  [ -n "$rel" ] || { HM_WHY="the dispatch record $rf deliverable: line ($dlv) is not below its worktree: line (${wtr:-none}); $fix"; return 2; }
  if ! hs_git rev-parse -q --verify "refs/heads/${b}^{commit}" > /dev/null 2>&1; then
    hs_git cat-file -e "HEAD:$rel" 2> /dev/null && return 0
    HM_WHY="the branch is gone and $rel is not in the lead checkout HEAD"; return 2
  fi
  [ -n "$dsp" ] || { HM_WHY="the dispatch record $rf carries no dispatch: line"; return 2; }
  v="$(hs_git rev-list --max-count=1 "$dsp..refs/heads/$b" 2> /dev/null)" || { HM_WHY="git rev-list $dsp..$b failed"; return 2; }
  [ -n "$v" ] || return 1
  while IFS= read -r ln; do
    case "$ln" in "$b"$'\t'*) wtl="${ln#*$'\t'}"; break ;; esac
  done <<< "$HS_WTL"
  if [ -n "$wtl" ] && [ -d "$wtl" ]; then
    v="$( ( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE; cd "$wtl" && git status --porcelain --untracked-files=no < /dev/null ) 2> /dev/null )" \
      || { HM_WHY="git status failed in $wtl"; return 2; }
    [ -z "$v" ] || return 1
  else wtl=""; fi
  v="$(hs_git cat-file -s "refs/heads/$b:$rel" 2> /dev/null)" || v=0
  [ "${v:-0}" -gt 0 ] && return 0
  HM_WHY="the predecessor's report $rel is not committed at the branch tip (absent or empty there): wait for the predecessor dev's own commit; commit it yourself only when that dev has reported done and named the report as left uncommitted"
  [ -n "$wtl" ] || HM_WHY="$HM_WHY; no worktree is present for the branch: restore the report, or decide MET by hand"
  return 3
}
# hs_content <candidates file>: one line per pre-dispatch story whose every hold is a content hold,
# `<label>TAB<dispatch name>TAB<branch,...>TAB<close>...`; prints UNBLOCKED, HOLD-UNEVALUABLE,
# NEEDS-MERGE or PENDING. Returns 1 when it printed a finding (PENDING is not one).
HS_GCD=""; HS_GCD_DONE=0
# hs_gcd -> HS_GCD, the root's physical git common dir, resolved once; empty when <root> has no .git
hs_gcd() {
  [ "$HS_GCD_DONE" = 0 ] || return 0
  HS_GCD_DONE=1
  [ -e "$ROOT/.git" ] || return 0
  HS_GCD="$(hs_git rev-parse --git-common-dir 2> /dev/null)" || HS_GCD=""
  case "$HS_GCD" in "") ;; /*) ;; *) HS_GCD="$(hs_phys "$ROOT/$HS_GCD")" ;; esac
}
# hs_unacc <candidates file>: its `U<TAB><label><TAB>s<N>-<e>-<i>` lines, pre-dispatch stories with
# no hold and no row; prints UNACCOUNTED for each with no dispatch record. Returns 1 when it printed one.
hs_unacc() {
  local t lab rn uf=0
  while IFS=$'\t' read -r t lab rn; do
    [ "$t" = U ] || continue
    hs_gcd
    [ -n "$HS_GCD" ] && [ -f "$HS_GCD/ai-dlc/stories/$rn" ] && continue
    printf 'UNACCOUNTED %s\n' "$lab"; uf=1
  done < "$1"
  return "$uf"
}
# hs_missing <candidates file>: its `M<TAB><key><TAB><dispatch name or -><TAB><pred key>` lines; prints
# MISSING-HOLD for each whose story has no dispatch record. Returns 1 when it printed one.
hs_missing() {
  local t k rn pk ei mf=0 n hl
  while IFS=$'\t' read -r t k rn pk ei; do
    [ "$t" = M ] || continue
    hs_gcd
    [ "$rn" != - ] && [ -n "$HS_GCD" ] && [ -f "$HS_GCD/ai-dlc/stories/$rn" ] && continue
    printf 'MISSING-HOLD %s %s\n' "$k" "$pk"; mf=1
    # the remedy is `list-edges --holds`' own line for this edge (one renderer), run once and read by edge number
    if [ ! -f "$TSV.holds" ]; then
      if ! AI_DLC_PROJECT_ROOT="$ROOT" bash "$LS" list-edges --holds --root "$ROOT" > "$TSV.holds" 2> /dev/null; then : > "$TSV.holds"; fi
    fi
    n=0
    while IFS= read -r hl; do
      n=$((n + 1))
      [ "$n" = "$ei" ] && { printf '  run: %s\n' "$hl"; break; }
    done < "$TSV.holds"
  done < "$1"
  return "$mf"
}
hs_content() {
  local t lab dn brs rest b o met unev live base hf=0 hw=0 pend="," rn
  while IFS=$'\t' read -r t lab dn; do [ "$t" = P ] && pend="$pend$lab,"; done < "$1"
  while IFS=$'\t' read -r t lab dn brs rest; do
    [ "$t" = C ] || continue
    if [ "$hw" = 0 ]; then
      hw=1; hs_gcd
      HS_WTL="$(hs_git worktree list --porcelain 2> /dev/null | awk '/^worktree / { w = substr($0, 10) } /^branch refs\/heads\// { print substr($0, 19) "\t" w }')"
    fi
    met=1; unev=0; live=""
    for b in ${brs//,/ }; do
      case "$pend" in *",$b,"*)
        rn="${b#dev/sprint-}"; rn="s${rn%%/*}-${b#dev/sprint-*/story-}"
        if [ -n "$HS_GCD" ] && [ ! -f "$HS_GCD/ai-dlc/stories/$rn" ]; then met=0; continue; fi ;;
      esac
      if [ -z "$HS_GCD" ]; then HM_WHY="$ROOT is not a git checkout"; o=2; else hs_met "$b"; o=$?; fi
      case "$o" in
        0) hs_git rev-parse -q --verify "refs/heads/${b}^{commit}" > /dev/null 2>&1 && live="$live $b" ;;
        1) met=0 ;;
        3) met=0; printf 'PENDING %s %s %s\n' "$lab" "$b" "$HM_WHY" ;;
        *) unev=1; printf 'HOLD-UNEVALUABLE %s %s %s\n' "$lab" "$b" "$HM_WHY"; hf=1 ;;
      esac
    done
    [ "$met" = 1 ] && [ "$unev" = 0 ] || continue
    base=""
    for b in $live; do
      base="$b"
      for o in $live; do
        [ "$o" = "$b" ] || hs_git merge-base --is-ancestor "refs/heads/$o" "refs/heads/$b" 2> /dev/null || { base=""; break; }
      done
      [ -z "$base" ] || break
    done
    if [ -z "$live" ]; then
      base="$(hs_git symbolic-ref -q --short HEAD 2> /dev/null)" || base="$(hs_git rev-parse HEAD 2> /dev/null)"
    fi
    hf=1
    if [ -z "$base" ]; then printf 'NEEDS-MERGE %s %s\n' "$lab" "$brs"; continue; fi
    printf 'UNBLOCKED %s %s\n' "$lab" "$brs"
    if [ "$dn" = "-" ]; then printf '  run: -\n'; else printf '  run: bash scripts/ai-dlc/dispatch-story.sh %s %s\n' "$dn" "$base"; fi
    while [ -n "$rest" ]; do
      o="${rest%%$'\t'*}"; printf "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item '%s'\n" "$o"
      case "$rest" in *$'\t'*) rest="${rest#*$'\t'}" ;; *) rest="" ;; esac
    done
  done < "$1"
  return "$hf"
}

# --- the gate population (header: GATE POPULATION) ---------------------------
# gate_population -> HELD / HELD-UNRULED / MALFORMED-HOLD lines and the RESULT line; reads $TSV, $SNAP, $PEND, $PARC.
# awk exit 0 evaluated, 3 no Open Items, 4 an unclosed fence.
gate_population() {
  local out rc key dp ok="" asks arc=0
  out="$(HS_TIMED="" gate_population_awk)"; rc=$?
  case "$out" in "TIMED-ASK "*|*"
TIMED-ASK "*) ;; *) [ -z "$out" ] || printf '%s\n' "$out"; return "$rc" ;; esac
  # An unruled hold whose entry names a timed decision: each is put to timed-decision.sh once, bound to the story.
  asks="$(grep '^TIMED-ASK ' <<<"$out")" || arc=$?
  [ "$arc" -le 1 ] || { echo "timed decisions: the holds could not be listed (grep exit $arc), so none was asked" >&2; asks=""; }
  while IFS=$'\t' read -r _ key dp; do
    [ -n "$dp" ] || continue
    if out="$( ( AI_DLC_PROJECT_ROOT="$ROOT" bash "$AI_DLC_SELF_DIR/timed-decision.sh" verify "$dp" --release HOLD "$key" 2>&1 ) )"; then ok="$ok|$key $dp|"
    else echo "timed decision $dp does not release HOLD $key: ${out%%$'\n'*}" >&2; fi
  done <<<"$asks"
  HS_TIMED="$ok" gate_population_awk | grep -v '^TIMED-ASK '
  return "${PIPESTATUS[0]}"
}
gate_population_awk() {
  HS_TIMED="${HS_TIMED:-}" awk -F '\t' '
    # deploy-validate-run.sh wholetok, also refusing a dotted neighbour: 1.3 never matches 1.30 or 2.1.3
    function wholetok(s, t,   p, rest, off, b, a) {
      if (t == "") return 0
      off = 0; rest = s
      while ((p = index(rest, t)) > 0) {
        b = (off + p > 1) ? substr(s, off + p - 1, 1) : ""
        a = substr(s, off + p + length(t), 1)
        # a dotted id is neither the tail nor the head of a longer one: 1.3 is not in 2.1.3, 2.1 not in 2.1.3
        if (b !~ /[A-Za-z0-9_.-]/ && a !~ /[A-Za-z0-9]/ && !(a == "." && substr(s, off + p + length(t) + 1, 1) ~ /[0-9]/)) return 1
        off += p; rest = substr(s, off + 1)
      }
      return 0
    }
    function hold_story(id,    k, x) {
      for (k = 1; k <= n; k++) {
        if (id == key[k] || id == ei[k] || id == stem[k]) return k
        if (ei[k] != "") { x = ei[k]; sub(/\./, "-", x); if (id ~ ("^s[0-9]+-" x "$")) return k }
      }
      return 0
    }
    function trim(s) { sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s); return s }
    FILENAME == ARGV[1] {
      n++; key[n] = $1; b = $3; sub(/.*\//, "", b); ei[n] = ""; stem[n] = ""; sn[n] = ""
      if (match(b, /^story-[0-9]+-[0-9]+/)) { stem[n] = substr(b, 1, RLENGTH); x = substr(b, 7, RLENGTH - 6); split(x, q, "-"); ei[n] = q[1] "." q[2] }
      # the story sprint N, from the file s<N>/stories/ directory (header: ACCOUNTED); none, no entry rules it
      if (match($3, /(^|\/)s[0-9]+\/stories\//)) { y = substr($3, RSTART, RLENGTH); sub(/^\/?s/, "", y); sub(/\/.*/, "", y); sn[n] = y }
      next
    }
    { sub(/\r$/, "") }
    # an escalation entry is a ## or ### heading and its body; only a line OPENING with the field authorizes
    # (the rule of deploy-validate-run.sh part esc), so a preamble line or a mid-line mention is not one.
    # Each entry keeps its heading: only an entry whose heading names the story sprint rules it.
    FILENAME != ARGV[2] {
      if (FNR == 1) ent = 0
      if ($0 ~ /^#+ /) { lv = index($0, " ") - 1; if (lv <= 3) { ent = (lv >= 2); if (ent) { ne++; eh[ne] = $0; ea[ne] = ""; et[ne] = "" } }; next }
      if (ent && $0 ~ /^\*\*Timed decision:\*\*/ && match($0, /DP-[0-9]+-[0-9]+/)) et[ne] = substr($0, RSTART, RLENGTH)
      if (ent && $0 ~ /^[ \t]*([->][ \t]*)?(\*\*)?Operator authorization:/) ea[ne] = ea[ne] "\n" $0
      next
    }
'"$HS_FENCE"'
    /^## / { sec = trim(substr($0, 4)); if (sec == "Open Items") oi = 1; next }
    # an unbulleted `held:` line at column 0 is read as the bulleted form (the shape snapshot-update.sh --line-replace wrote before it added the bullet)
    sec == "Open Items" && /^(-[ \t]*)?held:/ {
      L = $0; sub(/[ \t]+$/, "", L); G = L; if (substr(G, 1, 1) != "-") G = "- " G
      if (G !~ /^- held: [^ ]+ until [^ ].* since [0-9]+$/) { bad[++nb] = L; next }
      split(G, w, " "); k = hold_story(w[3]); u = k ? ("\001" k) : w[3]
      if (!(u in seen)) { seen[u] = 1; hid[++nh] = w[3] }
      next
    }
    sec == "Open Items" && /^[ \t]*([-*+][ \t]*)?held:/ { bad[++nb] = $0 }
    END {
      if (fence) exit 4
      if (!oi) exit 3
      for (h = 1; h <= nh; h++) {
        id = hid[h]; k = hold_story(id); lab = id " (-)"; r = 0
        if (k) {
          lab = key[k] " (" (ei[k] == "" ? "-" : ei[k]) ")"
          # the sprint token of validate-escalation-resolution.sh: S<N> (either case) not followed by a digit
          if (sn[k] != "") for (e = 1; e <= ne && !r; e++) {
            if (ea[e] == "" || eh[e] !~ ("[Ss]" sn[k] "([^0-9]|$)")) continue
            r = wholetok(ea[e], id) || wholetok(ea[e], key[k]) || wholetok(ea[e], ei[k]) || wholetok(ea[e], stem[k])
          }
          # an entry with no quote may name a timed decision; the caller asks whether it released this story
          if (sn[k] != "") for (e = 1; e <= ne && !r; e++) {
            if (ea[e] != "" || et[e] == "" || eh[e] !~ ("[Ss]" sn[k] "([^0-9]|$)")) continue
            if (index(ENVIRON["HS_TIMED"], "|" key[k] " " et[e] "|")) r = 1
            else print "TIMED-ASK \t" key[k] "\t" et[e]
          }
        }
        if (r) { print "HELD " lab; nh1++ } else { print "HELD-UNRULED " lab; nu++ }
      }
      for (j = 1; j <= nb; j++) print "MALFORMED-HOLD " bad[j]
      printf "RESULT held=%d unruled=%d malformed=%d\n", nh1, nu, nb
      exit 0
    }
  ' "$TSV" "$SNAP" "$PEND" ${PARC:+"$PARC"}
}

TSV="$(mktemp "${TMPDIR:-/tmp}/held-stories-tsv.XXXXXX")" || unevaluable "no temp file"
trap 'rm -f "$TSV" "$TSV.cand" "$TSV.edges" "$TSV.edgeerr" "$TSV.holds"' EXIT

# --- the real read ----------------------------------------------------------
[ -f "$SNAP" ] || unevaluable "no snapshot at $SNAP"
PEND="$ROOT/docs/escalations/pending.md"
[ "$GP" = 0 ] || [ -f "$PEND" ] || unevaluable "no escalations file at $PEND"
LS="$AI_DLC_SELF_DIR/sprint-status.sh"
[ -f "$LS" ] || unevaluable "sprint-status.sh is not beside this program ($AI_DLC_SELF_DIR)"
AI_DLC_PROJECT_ROOT="$ROOT" bash "$LS" list-stories --root "$ROOT" > "$TSV"; lrc=$?
[ "$lrc" -eq 0 ] || unevaluable "sprint-status.sh list-stories exited $lrc"
bad="$(awk -F '\t' 'NF != 3 { print NR; exit }' "$TSV")"
[ -z "$bad" ] || unevaluable "sprint-status.sh list-stories line $bad is not <key>TAB<status>TAB<file>"

if [ "$GP" = 1 ]; then
  PARC=""; [ -r "$ROOT/docs/escalations/pending-archive.md" ] && PARC="$ROOT/docs/escalations/pending-archive.md"
  gate_population; rc=$?
  case "$rc" in
    0) exit 0 ;;
    3) unevaluable "no '## Open Items' section in $SNAP" ;;
    4) unevaluable "an unclosed code fence in $SNAP" ;;
    *) unevaluable "the gate-population evaluator exited $rc" ;;
  esac
fi

: > "$TSV.cand" || unevaluable "cannot write $TSV.cand"
AI_DLC_PROJECT_ROOT="$ROOT" bash "$LS" list-edges --root "$ROOT" > "$TSV.edges" 2> "$TSV.edgeerr"; erc=$?
edgeon=""
if [ "$erc" -ne 0 ]; then : > "$TSV.edges"
elif [ -s "$TSV.edges" ]; then edgeon=1; fi
evaluate "$TSV" "$SNAP" "$TSV.cand" "$TSV.edges" "$edgeon"; rc=$?
if [ "$rc" -le 1 ] && [ -s "$TSV.cand" ]; then
  hs_unacc "$TSV.cand" || rc=1
  hs_missing "$TSV.cand" || rc=1
  hs_content "$TSV.cand" || rc=1
fi
if [ "$rc" -le 1 ]; then
  if [ "$erc" -ne 0 ]; then
    eln=""; IFS= read -r eln < "$TSV.edgeerr" || true
    printf 'EDGE-INVALID %s\n' "${eln#*UNEVALUABLE — }"; rc=1
  elif [ -z "$edgeon" ]; then
    printf 'edges: PENDING -- no story declares needs_tip\n'
  fi
fi
nst="$(awk 'END { print NR }' "$TSV")"
case "$rc" in
  0) printf 'held-stories: OK -- %s stories, every story the account owes held or in flight\n' "$nst" ;;
  1) printf 'held-stories: FAIL -- see the findings above; dispatch or hold each UNACCOUNTED story, close each STALE-HOLD, act on or re-stamp each AGED-HOLD, rewrite each MALFORMED-HOLD to the grammar in this script header, run the printed commands of each UNBLOCKED, act on each HOLD-UNEVALUABLE as this header MET remedy names, merge the branches of each NEEDS-MERGE, write the `list-edges --holds` line of each MISSING-HOLD, close each UNDECLARED-HOLD or declare its edge, fix each EDGE-INVALID\n'
     exit 1 ;;
  3) unevaluable "no '## Open Items' section in $SNAP" ;;
  4) unevaluable "an unclosed code fence in $SNAP" ;;
  *) unevaluable "the evaluator exited $rc" ;;
esac
exit 0
}
# Executed, it runs; sourced, it has defined vhs_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vhs_main "$@"
