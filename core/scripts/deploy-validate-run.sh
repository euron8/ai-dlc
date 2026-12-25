#!/usr/bin/env bash
# deploy-validate-run.sh -- the scripted spine of steps/deploy-validate.md. Each subcommand does the
# mechanical part of one step and prints one verdict or record line per fact; the lead keeps the four
# judgments (red-smoke triage and fix dispatch, post-activation reads, 4b predicate discharge or
# re-deferral, "What Was Built" and "Decisions for You").
#
# usage: deploy-validate-run.sh <subcommand> [args]
#   enter                       the step-entry boundary write: current_step_file deploy-validate.md
#   record-merge <N> <pr-number> <pr-head> <squash>
#                               step 2: commit the sprint-PR merge record (HARD_BLOCK lines exit 1); refused
#                               unless `git merge-tree --write-tree <squash>^1 <pr-head>` writes <squash>'s tree
#   freshness <unit> <built-digest> <running-digest> <rollout-epoch> <merge-epoch>
#                               step 2b: PASS only when the digests are equal and the rollout is after the merge
#   smoke <N> <first.xml> [<retry.xml> | --in-run-retry <ids-file>] [--no-action] [--attribution <text>]
#                               step 3: writes the four smoke_run_evidence fields from junit XML to
#                               <state>/implementation-artifacts/s<N>/smoke-record.txt and prints them.
#                               A first-run failure is transient only with <retry.xml> passing it AND
#                               --no-action (no action by the lead between the runs), or when its id is a line
#                               of <ids-file> (the ids the harness reported passing on its own in-run retry;
#                               pytest nodeids accepted); else persistent. Both sources at once exit 2.
#   quiet <attempts> <event-id|none>   step 3b: a zero-activity window never PASSes; PASS needs a controlled event
#   literals <deployed-sha> <literal>...   step 4b: PASS|FAIL per literal, git grep -F at that sha, outside the
#                               state dir and docs/reviews (a story file quoting a literal is not the literal)
#   discharge <N> [--checkpoint]   step 4b/5: reads the gate log's `discharge:` rows, the latest row per (story, AC)
#                               governing; prints rows/distinct, one KEY line per AC and a verdict tally; FAIL on an
#                               unknown verdict, a GREEN `old -> new` quoting no FAIL literal, a WAIVED-BY-RULING id with
#                               no escalation entry whose Operator authorization names the AC, or whose verified timed decision
#                               released `WAIVE <story> <AC>`; --checkpoint also FAILs a
#                               `delivered` Locked-Requirement Coverage clause citing a WAIVED-BY-RULING row, and a
#                               governing NOT-YET-DUE row whose key records no item-2 CO-S<N>- id; both modes also FAIL
#                               a `pre_roll:` line still carrying <<PRE-ROLL READ>>
#   pre-roll <N>                step 2: one skeleton `pre_roll:` line per `pre-roll:` arm (never `pre-roll: none`) in
#                               the `## Deferred ACs` section of each story-*.md in sprint <N>'s stories_dir
#                               (schemas/sprint-status.json),
#                               every field and the line's end the placeholder <<PRE-ROLL READ>>; an unmarked arm is
#                               not printed
#   cluster <N>                 step 5: the fix-forward enumeration after the sprint-PR squash, by subject, and its count
#   escalations                 step 5: counts of docs/escalations/pending.md entries by status token
#   coverage <N>                step 5: Locked-Requirement Coverage skeleton, one line per LOCKED_REQUIREMENTS bullet
#   pvc <N>                     step 5: the checkpoint skeleton from records; the lead writes the two marked blocks
#   route retro|next <N> (DP-<s>-<n> | --operator-reply <heading>)
#                               step 7: the routing boundary writes, refused (exit 1) unless the checkpoint of
#                               sprint <N> was released: the timed decision verifies `ROUTE retro|next S<N>`, or
#                               <heading> heads an entry of operator-requests-history.md (as `timed-decision.sh
#                               entries` lists them) later than the checkpoint (its body is printed; a reply that asks for fixes, or answers
#                               only some items, is not a validation). `timed-decision.sh arm` must pass first
#   routed <N>                  retro 7a: exit 1 when sprint <N>'s newest `ROUTE retro` decision is neither verified
#                               nor carries the `**Operator reply:**` line route writes; 0 when there is none
#
# BOUNDARY RECORDS THIS PROGRAM WRITES (the prose wrote them before it), all through snapshot-update.sh:
#   enter        --set current_step_file deploy-validate.md 'Pipeline Position'
#   route retro  --set current_step_file retro.md 'Pipeline Position'
#                --set last_completed_step_file deploy-validate.md 'Pipeline Position'
#                with --operator-reply: `**Operator reply:** <heading>` on the sprint's newest ROUTE entry
#   route next   --set current_step_file implementation.md 'Pipeline Position'
#                --set last_completed_step_file deploy-validate.md 'Pipeline Position'
#   smoke        <state>/implementation-artifacts/s<N>/smoke-record.txt
#   record-merge <state>/implementation-artifacts/s<N>/sprint-pr-merge.txt, committed on the current branch
# It writes no gate-log entry and no GATE_METRIC row; the gate-log entry stays Check 12's write.
#
# Exit: 0 every printed verdict is PASS or a record; 1 a FAIL or NOT_EVALUATED verdict; 2 usage or an unreadable input.

# Loadable: the top level defines functions only; dvr_main runs when the file is executed (the guard at the end).
# dvr_init is the root resolution and the cwd/state setup the program ran at its top level before.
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
dvr_init() {
# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. Inline on purpose: a shared lib cannot fix this, because locating the lib is the
# same unsolved problem. core/fixtures/validator-path-resolution asserts the layouts agree.
  AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
  [ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
  [ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
  [ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
  [ -n "$AI_DLC_ROOT" ] || {
    echo "deploy-validate-run: cannot resolve the project root from ${AI_DLC_SELF_DIR}; set AI_DLC_PROJECT_ROOT" >&2
    exit 2
  }
# --- end AI_DLC_ROOT --------------------------------------------------------
  SELF_DIR="$AI_DLC_SELF_DIR"
  cd "$AI_DLC_ROOT" || exit 2
  STATE="_bmad-output"
  SNAP="$SELF_DIR/snapshot-update.sh"
}

die() { echo "deploy-validate-run: $*" >&2; exit 2; }
num() { case "${1:-}" in ''|*[!0-9]*) die "'${1:-}' is not a sprint number" ;; esac; }

snap_set() {
  [ -f "$SNAP" ] || die "snapshot-update.sh is not beside this script"
  ( bash "$SNAP" --set "$1" "$2" 'Pipeline Position' ) || die "snapshot write failed: $1 $2"
  echo "RECORD: $1: $2"
}

# junit_fail_ids <file>: ids (classname::name, or name) of testcases carrying a failure or error child.
junit_fail_ids() {
  awk '
    function attr(tag, key,   m, re) {
      re = "[ \t]" key "=\"[^\"]*\""
      if (match(tag, re)) { m = substr(tag, RSTART + length(key) + 3, RLENGTH - length(key) - 4); return m }
      return ""
    }
    { buf = buf $0 "\n" }
    END {
      n = split(buf, parts, "<testcase")
      if (parts[1] ~ /<(failure|error)[ >\/]/) print "suite-level::error"
      for (i = 2; i <= n; i++) {
        seg = parts[i]
        e = index(seg, ">"); if (e == 0) continue
        tag = substr(seg, 1, e)
        if (substr(tag, length(tag) - 1, 1) == "/") { if (substr(seg, e + 1) ~ /<(failure|error)[ >\/]/) print "suite-level::error"; continue }
        close_at = index(seg, "</testcase>")
        if (close_at && substr(seg, close_at + 11) ~ /<(failure|error)[ >\/]/) print "suite-level::error"
        body = (close_at ? substr(seg, e + 1, close_at - e - 1) : substr(seg, e + 1))
        if (body ~ /<failure|<error/) {
          id = attr(tag, "name"); cn = attr(tag, "classname")
          if (cn != "") id = cn "::" id
          print id
        }
      }
    }' "$1" | sort -u
}

cmd_record_merge() {
  [ "$#" = 4 ] || die "record-merge <N> <pr-number> <pr-head> <squash>"
  num "$1"
  local rec="$STATE/implementation-artifacts/s$1/sprint-pr-merge.txt" row r_n r_h r_m
  row="$2 $3 $4"; r_n="$2"; r_h="$3"; r_m="$4"
  git fetch -q origin main
  if ! ( grep -qxE '[0-9]+ [0-9a-f]{40} [0-9a-f]{40}' <<<"$row" ); then
    echo "RECORD: HARD_BLOCK malformed — want one line: PR number, 40-hex PR head, 40-hex squash commit"; exit 1
  elif ! ( git merge-base --is-ancestor "$r_m" origin/main ) 2>/dev/null; then
    echo "RECORD: HARD_BLOCK squash — $r_m is not on origin/main"; exit 1
  elif ! git cat-file -e "${r_h}^{commit}" 2>/dev/null; then
    echo "RECORD: HARD_BLOCK head — PR head $r_h is not a local commit"; exit 1
  fi
  # The squash landed the PR head's content: merging the head into the squash's parent writes the squash's own tree.
  # The tree id is stdout line 1 only; stderr never joins it (read again, alone, only for the refusal text).
  local mt mrc st me
  mt="$(git merge-tree --write-tree "${r_m}^1" "$r_h" 2>/dev/null)"; mrc=$?
  mt="$(sed -n 1p <<<"$mt")"; st="$(git rev-parse -q --verify "${r_m}^{tree}" 2>/dev/null)"
  if [ "$mrc" != 0 ] && [ "$mrc" != 1 ]; then
    me="$(git merge-tree --write-tree "${r_m}^1" "$r_h" 2>&1 >/dev/null | sed -n 1p)"
    echo "RECORD: HARD_BLOCK content — git merge-tree --write-tree ${r_m}^1 $r_h exited $mrc (${me:-no output}); it needs git 2.38 or later, and this record is not checked"; exit 1
  elif [ "$mrc" != 0 ] || [ -z "$st" ] || [ "$mt" != "$st" ]; then
    echo "RECORD: HARD_BLOCK content — merging PR head $r_h into ${r_m}^1 gives tree ${mt:-none} (merge-tree exit $mrc), the squash $r_m has tree ${st:-none}: the squash did not land this head"; exit 1
  fi
  if [ "$(git show "HEAD:$rec" 2>/dev/null)" = "$row" ]; then
    echo "RECORD: PR #$r_n head $r_h squash $r_m already committed at $rec"
  elif mkdir -p "$(dirname "$rec")" && printf '%s\n' "$row" > "$rec" && git add -f -- "$rec" \
      && ( git commit -q -m "deploy-validate: sprint-merge record, PR #$r_n squash $r_m" -- "$rec" ); then
    echo "RECORD: PR #$r_n head $r_h squash $r_m committed at $rec"
  else
    echo "RECORD: HARD_BLOCK write — $rec was not committed"; exit 1
  fi
}

cmd_enter() { snap_set current_step_file deploy-validate.md; }

dvr_timed() { ( AI_DLC_PROJECT_ROOT="$AI_DLC_ROOT" bash "$SELF_DIR/timed-decision.sh" "$@" ) 2>&1; }

# dvr_route_entry <retro|next> <N> -> RE_FILE, RE_DP, RE_REPLY, RE_AT (its filing time) of the newest open entry quoting `ROUTE <to> S<N>`; 1 when none.
dvr_route_entry() {
  local f hit=""
  RE_FILE=""; RE_DP=""; RE_REPLY=""; RE_AT=""
  for f in docs/escalations/pending-archive.md docs/escalations/pending.md; do
    [ -f "$f" ] || continue
    hit="$(LC_ALL=C awk -v w="ROUTE $1 S$2" '
      function flush() { if (q && dp != "" && !rev) hit = dp "\t" at "\t" rep }
      /^## / { flush(); q = 0; dp = ""; rev = 0; rep = ""; at = match($0, /[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9][0-9:]*Z/) ? substr($0, RSTART, RLENGTH) : "" }
      /^\*\*Reversed:\*\*/ { rev = 1 }
      /^\*\*Operator reply:\*\*/ { rep = $0; sub(/^\*\*Operator reply:\*\* */, "", rep) }
      /^\*\*Veto window:\*\*/ && match($0, /DP-[0-9]+-[0-9]+/) { dp = substr($0, RSTART, RLENGTH) }
      { i = index($0, w); if (i && substr($0, i + length(w), 1) !~ /[0-9A-Za-z_-]/) q = 1 }
      END { flush(); print hit }' "$f")"
    [ -n "$hit" ] || continue
    RE_FILE="$f"; RE_DP="${hit%%$'\t'*}"; hit="${hit#*$'\t'}"; RE_AT="${hit%%$'\t'*}"; RE_REPLY="${hit#*$'\t'}"
  done
  [ -n "$RE_DP" ]
}

# dvr_reply_body <heading> -> the body of the operator's message with that heading. td_entries of timed-decision.sh is the one reader of
# the history's format: a heading or a whole entry quoted inside a message is body, never an entry. 1 when no entry has the
# heading; 2 when the reader did not list the file to its closing `Z`; 3 when the entry is malformed, so its body may be cut;
# 4 when it holds no word of the operator's own: the reader lists a quoted earlier entry as `Q`, which is never printed.
dvr_reply_body() {
  local f="$STATE/operator-requests-history.md" rec
  [ -e "$f" ] || return 1
  # Loaded into the subshell, not started: the file defines its functions and returns.
  rec="$(. "$SELF_DIR/timed-decision.sh" && td_entries "$f" < /dev/null)" || return 2
  DVR_H="$1" LC_ALL=C awk '
    /^H / { on = (substr($0, 3) == ENVIRON["DVR_H"]); if (on) n++; next }
    /^X / { if (on) bad = 1; next }
    on && /^B / { l = substr($0, 3); print l; if (l ~ /[^ \t\r]/) own = 1 }
    $0 == "Z" { whole = 1 }
    END { exit (!whole ? 2 : !n ? 1 : bad ? 3 : !own ? 4 : 0) }' <<<"$rec"
}

# dvr_asked <N> -> ASKED, when the checkpoint of S<N> was put to the operator; 1 when no source gives it. The routing
# entry's own filing time, else the commit that added the checkpoint file: neither moves when the file is written again.
# A checkpoint with neither is dated by its file.
dvr_asked() {
  local to cp="$STATE/implementation-artifacts/s$1/production-validation-checkpoint.md"
  ASKED=""
  for to in retro next; do
    ! dvr_route_entry "$to" "$1" || [[ ! "$RE_AT" > "$ASKED" ]] || ASKED="$RE_AT"
  done
  [ -z "$ASKED" ] || return 0
  ASKED="$(TZ=UTC git log --diff-filter=A --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd -- "$cp" 2>/dev/null | tail -1)"
  [ -z "$ASKED" ] || return 0
  ASKED="$(bash "$SELF_DIR/file-mtime.sh" "$cp")" || return 1
  ASKED="${ASKED##*$'\t'}"
}

cmd_route() {
  local to="${1:-}" n="${2:-}" how="${3:-}" h="${4:-}" step out cp t
  case "$to" in retro) step=retro.md ;; next) step=implementation.md ;; *) die "route takes retro or next" ;; esac
  [ "$#" -ge 3 ] || die "route $to <N> (DP-<s>-<n> | --operator-reply <operator-requests-history heading>)"
  num "$n"
  out="$(dvr_timed arm --sprint "S$n")" || { printf '%s\n' "$out"; echo "ROUTE: HARD_BLOCK arm — a timed decision for an act that cannot be undone has no dated release"; exit 1; }
  case "$how" in
    DP-*)
      out="$(dvr_timed verify "$how" --closed --release ROUTE "$to" "S$n")" || {
        printf '%s\n' "$out"
        echo "ROUTE: HARD_BLOCK not released — $how does not release ROUTE $to S$n; when the operator replied, use --operator-reply <that message's heading>"; exit 1; }
      echo "ROUTE: released by timed decision $how, shown to the operator and not answered"
      case "$out" in *$'\n'"LATE-OPERATOR-RECORD "*) printf '%s\n' "${out#*$'\n'}" ;; esac ;;
    --operator-reply)
      [ -n "$h" ] || die "--operator-reply needs the message's heading in operator-requests-history.md"
      h="${h#\#\# }"; cp="$STATE/implementation-artifacts/s$n/production-validation-checkpoint.md"
      out="$(dvr_reply_body "$h")"
      case $? in
        0) ;;
        1) echo "ROUTE: HARD_BLOCK reply — operator-requests-history.md holds no message headed: $h"; exit 1 ;;
        3) echo "ROUTE: HARD_BLOCK reply — the entry of that message is malformed, so its text may be cut: $h; ask the operator to send the reply again and name that message"; exit 1 ;;
        4) echo "ROUTE: HARD_BLOCK reply — that message only quotes an earlier entry and holds no words of the operator's own, so it answers nothing: $h"; exit 1 ;;
        *) echo "ROUTE: HARD_BLOCK reader — $SELF_DIR/timed-decision.sh did not list the entries of operator-requests-history.md, so the reply was not read"; exit 1 ;;
      esac
      [ -f "$cp" ] && dvr_asked "$n" || { echo "ROUTE: HARD_BLOCK checkpoint — $cp is absent, so no reply to it exists"; exit 1; }
      t="${h%% *}"
      [[ "$t" > "$ASKED" ]] || { echo "ROUTE: HARD_BLOCK reply — that message ($t) is not later than the checkpoint ($ASKED)"; exit 1; }
      if dvr_route_entry "$to" "$n" && [ -z "$RE_REPLY" ]; then
        t="$(mktemp "$RE_FILE.XXXXXX")" || die "no temporary file beside $RE_FILE"
        if DVR_H="$h" awk -v id="$RE_DP" '{ print } /^\*\*Veto window:\*\*/ && match($0, /DP-[0-9]+-[0-9]+/) && substr($0, RSTART, RLENGTH) == id { print "**Operator reply:** " ENVIRON["DVR_H"] }' "$RE_FILE" > "$t" && cat "$t" > "$RE_FILE"; then rm -f "$t"; else rm -f "$t"; die "the reply could not be recorded in $RE_FILE"; fi
      fi
      echo "ROUTE: released by the operator's message $h:"; printf '%s\n' "$out" | sed 's/^/  /' ;;
    *) die "route takes DP-<s>-<n> or --operator-reply <heading>" ;;
  esac
  snap_set current_step_file "$step"
  snap_set last_completed_step_file deploy-validate.md
}

cmd_routed() {
  local out dp rep rc=1
  num "${1:-}"
  dvr_route_entry retro "$1" || { echo "ROUTED: no open checkpoint decision for S$1"; return 0; }
  dp="$RE_DP"; rep="${RE_REPLY#\#\# }"
  [ -z "$rep" ] || { dvr_reply_body "$rep" > /dev/null; rc=$?; }
  case "$rc" in 0|1|3|4) ;; *) echo "ROUTED: HARD_BLOCK reader — $SELF_DIR/timed-decision.sh did not list the entries of operator-requests-history.md, so the reply $dp names was not read"; exit 1 ;; esac
  # A malformed entry (3) or one that only quotes (4) answers here: the message exists, and `route` never replaces a recorded reply line, so a refusal could not be cleared.
  if [ "$rc" != 1 ]; then
    if dvr_asked "$1" && [[ "${rep%% *}" > "$ASKED" ]]; then echo "ROUTED: $dp, answered by the operator's message $rep"; return 0; fi
    echo "ROUTED: the message $dp names as its reply (${rep%% *}) is not later than the checkpoint (${ASKED:-undated})"
  fi
  if out="$(dvr_timed verify "$dp" --closed --release ROUTE retro "S$1")"; then echo "ROUTED: $dp, released"; return 0; fi
  printf '%s\n' "$out"
  echo "ROUTED: HARD_BLOCK $dp, the checkpoint decision of S$1, is neither released nor answered"
  exit 1
}

cmd_freshness() {
  [ "$#" = 5 ] || die "freshness <unit> <built-digest> <running-digest> <rollout-epoch> <merge-epoch>"
  local unit="$1" built="$2" run="$3" roll="$4" merge="$5"
  case "$roll$merge" in *[!0-9]*|'') die "epochs must be integers" ;; esac
  [ -n "$built" ] && [ -n "$run" ] || die "an empty digest is not a freshness reading"
  if [ "$built" = "$run" ] && [ "$roll" -gt "$merge" ]; then
    echo "PASS freshness $unit: running digest equals built digest, rollout $roll after merge $merge"
  else
    echo "FAIL freshness $unit: built=$built running=$run rollout=$roll merge=$merge (smoke MUST NOT run; return to deploy)"
    exit 1
  fi
}

# dvr_junit_id <harness id>: a pytest nodeid in the junit form (pytest's own mangle: the path part's `/` becomes `.` and its
# `.py` goes, the `::` between a class chain and its parts become `.`, the last `::` stays, `[params]` stay verbatim).
dvr_junit_id() {
  local s="$1" params="" first rest out
  case "$s" in *\[*) params="[${s#*\[}"; s="${s%%\[*}" ;; esac
  case "$s" in *::*) ;; *) printf '%s%s' "$s" "$params"; return 0 ;; esac
  first="${s%%::*}"; rest="${s#*::}"
  first="${first%.py}"; out="${first//\//.}"
  while case "$rest" in *::*) true ;; *) false ;; esac; do
    out="$out.${rest%%::*}"; rest="${rest#*::}"
  done
  printf '%s::%s%s' "$out" "$rest" "$params"
}

cmd_smoke() {
  num "${1:-}"; local n="$1" first="${2:-}" retry="" noact=0 attr=none a irr=""
  shift 2 2>/dev/null || die "smoke <N> <first.xml> [<retry.xml> | --in-run-retry <ids-file>] [--no-action] [--attribution <text>]"
  while [ $# -gt 0 ]; do
    case "$1" in
      --no-action) noact=1 ;;
      --attribution) shift; attr="${1:-none}" ;;
      --in-run-retry) shift; irr="${1:-}"; [ -n "$irr" ] || die "--in-run-retry needs an ids file" ;;
      *) [ -z "$retry" ] && retry="$1" || die "unexpected argument '$1'" ;;
    esac
    shift
  done
  [ -r "$first" ] || die "first-run junit '$first' is not readable"
  [ -z "$retry" ] || [ -r "$retry" ] || die "retry junit '$retry' is not readable"
  [ -z "$irr" ] || [ -z "$retry" ] || die "--in-run-retry and a <retry.xml> are two retry sources for one record: one retry source per record, the rest are persistent; record a second run as its own smoke record"
  [ -z "$irr" ] || [ -r "$irr" ] || die "in-run-retry ids file '$irr' is not readable"
  local ff rf="" transient="" persistent="" id nf nt np out ntc irids="" line jid
  ntc="$(grep -o '<testcase' "$first" | grep -c .)" || ntc=0
  [ "$ntc" -gt 0 ] || die "first-run junit '$first' holds 0 <testcase> elements: an empty or wrong file is not a smoke run (examined 0)"
  ff="$(junit_fail_ids "$first")"
  [ -z "$retry" ] || rf="$(junit_fail_ids "$retry")"
  if [ -n "$irr" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
      line="${line%$'\r'}"
      [ -n "$line" ] || continue
      jid="$line"
      grep -qxF -- "$jid" <<<"$ff" || jid="$(dvr_junit_id "$line")"
      grep -qxF -- "$jid" <<<"$ff" || die "in-run-retry id '$line' is not a first-run failure of $first"
      irids="$irids$jid
"
    done < "$irr"
  fi
  while IFS= read -r id; do
    [ -n "$id" ] || continue
    if { [ "$noact" = 1 ] && [ -n "$retry" ] && ! grep -qxF -- "$id" <<<"$rf"; } \
       || { [ -n "$irr" ] && ( grep -qxF -- "$id" ) <<<"$irids"; }; then
      transient="$transient$id
"
    else
      persistent="$persistent$id
"
    fi
  done <<<"$ff"
  nf="$(printf '%s' "$ff" | grep -c .)" || nf=0
  nt="$(printf '%s' "$transient" | grep -c .)" || nt=0
  np="$(printf '%s' "$persistent" | grep -c .)" || np=0
  [ "$nf" = $((nt + np)) ] || die "first_run_failures $nf != transient $nt + persistent $np"
  out="$STATE/implementation-artifacts/s$n/smoke-record.txt"
  mkdir -p "$(dirname "$out")" || die "cannot create $(dirname "$out")"
  {
    echo "first_run_failures: $nf"
    if [ "$nt" = 0 ]; then echo "transient_failures_cleared_on_retry: 0 none ${retry:-none}"
    elif [ -n "$irr" ]; then echo "transient_failures_cleared_on_retry: $nt $(printf '%s' "$transient" | paste -sd, -) cleared in in-run retry, same output"
    else echo "transient_failures_cleared_on_retry: $nt $(printf '%s' "$transient" | paste -sd, -) cleared in ${retry}"; fi
    if [ "$np" = 0 ]; then echo "persistent_failures: none"
    else echo "persistent_failures: $(printf '%s' "$persistent" | paste -sd, -)"; fi
    echo "per_action_attribution: $attr"
  } > "$out" || die "cannot write $out"
  cat "$out"
  echo "RECORD: $out"
  echo "SMOKE: examined $ntc testcase(s) in $first"
  [ "$np" = 0 ] || { echo "RED smoke: $np persistent failure(s) enter the fix loop"; exit 1; }
}

cmd_quiet() {
  [ "$#" = 2 ] || die "quiet <attempts> <event-id|none>"
  case "$1" in ''|*[!0-9]*) die "attempts is a count" ;; esac
  if [ "$2" = none ] || [ -z "$2" ]; then
    if [ "$((10#$1))" = 0 ]; then
      echo "NOT_EVALUATED function-verification: no controlled or injected event; a zero-activity window is NOT_EVALUATED, never PASS"
    else
      echo "FAIL function-verification: $1 attempt(s) and no controlled or injected event observed; attempts present with zero successes is FAIL (HARD_BLOCK)"
    fi
    exit 1
  fi
  echo "PASS function-verification: controlled event $2 observed ($1 attempts in window)"
}

cmd_literals() {
  [ "$#" -ge 2 ] || die "literals <deployed-sha> <literal>..."
  local sha="$1" rc=0 lit g; shift
  git cat-file -e "${sha}^{commit}" 2>/dev/null || die "deployed sha '$sha' is not a local commit"
  echo "deployed_sha: $sha"
  for lit in "$@"; do
    # The state dir and docs/reviews quote every predicate literal; a match there is not the deployed code carrying it.
    ( git grep -qF -e "$lit" "$sha" -- . ":(exclude)$STATE" ":(exclude)docs/reviews" ) 2>/dev/null; g=$?
    case "$g" in
      0) echo "PASS literal: $lit" ;;
      1) echo "FAIL literal: $lit (correct the predicate old -> new, or re-defer)"; rc=1 ;;
      *) die "git grep exited $g searching '$lit' at $sha (state dir '$STATE'): an error is not a missing literal" ;;
    esac
  done
  exit "$rc"
}

merge_squash() {
  local f="$STATE/implementation-artifacts/s$1/sprint-pr-merge.txt" row
  [ -r "$f" ] || die "$AI_DLC_ROOT/$f is absent: run the Step 2 merge record block first"
  row="$(head -n 1 "$f")"
  set -- $row
  [ "$#" = 3 ] || die "$f is not one line of three fields"
  printf '%s\n' "$3"
}

# cmd_pre_roll <N>: the §2 skeleton. An arm is one `pre-roll:` token inside a `- **<id>` entry (or its continuation lines)
# of a story's `## Deferred ACs` section, the mark qa.md's "Deferred-AC live clauses" writes; `pre-roll: none`, with or
# without a backtick before `none`, is no arm, and neither is a mention right after `no` ("no `pre-roll:` clause").
# The stories directory is `stories_dir` of schemas/sprint-status.json with its sprint placeholder substituted, the schema
# read script-relative first and then in the consumer and distribution layouts (validate-mandatory-rules.sh's order).
cmd_pre_roll() {
  num "${1:-}"; local sch="" t="" slot="" d f nf=0
  for f in "$SELF_DIR/../schemas/sprint-status.json" ".claude/schemas/sprint-status.json" "core/schemas/sprint-status.json"; do
    [ -f "$f" ] && { sch="$f"; break; }
  done
  [ -n "$sch" ] || die "no schemas/sprint-status.json beside this script or under .claude/schemas or core/schemas"
  t="$(sed -n 's/.*"stories_dir"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$sch" | head -1)"
  slot="$(sed -n 's/.*"stories_dir_sprint_placeholder"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$sch" | head -1)"
  [ -n "$t" ] && [ -n "$slot" ] || die "$sch declares no stories_dir and stories_dir_sprint_placeholder"
  d="${t//"$slot"/$1}"
  [ -d "$d" ] || die "$d is not a directory"
  set --
  for f in "$d"/story-*.md; do [ -f "$f" ] && { set -- "$@" "$f"; nf=$((nf + 1)); }; done
  [ "$nf" -gt 0 ] || die "no story-*.md under $d (examined 0)"
  awk -v nf="$nf" '
    { sub(/\r$/, "") }
    FNR == 1 { insec = 0; id = "" ; st = FILENAME; sub(/^.*\//, "", st); sub(/\.md$/, "", st) }
    /^## / { insec = ($0 ~ /^## Deferred ACs[ \t]*$/); id = ""; next }
    !insec { next }
    /^- \*\*/ { id = substr($0, 5); sub(/[ (.,*].*$/, "", id) }
    /^[^ \t]/ && !/^- \*\*/ { id = "" }
    id == "" { next }
    {
      s = $0
      while ((p = index(s, "pre-roll:")) > 0) {
        pre = substr(s, 1, p - 1); s = substr(s, p + 9); t = s; sub(/^[ \t`]*/, "", t)
        if (t ~ /^none([^A-Za-z0-9_-]|$)/) continue
        if (pre ~ /(^|[^A-Za-z])[Nn]o[ \t]+`?$/) continue
        n++
        printf "pre_roll: %s %s unit=<<PRE-ROLL READ>> at=<<PRE-ROLL READ>> epoch=<<PRE-ROLL READ>> <<PRE-ROLL READ>> -> <<PRE-ROLL READ>>\n", st, id
      }
    }
    END { printf "PRE-ROLL: %d marked arm(s) in %d story file(s); an unmarked arm whose result needs a read before the roll is not listed\n", n, nf }
  ' "$@"
}

cmd_cluster() {
  num "${1:-}"; local sq cnt
  sq="$(merge_squash "$1")" || exit 2
  git fetch -q origin main 2>/dev/null
  ( git cat-file -e "${sq}^{commit}" 2>/dev/null ) || die "squash $sq is not a local commit"
  echo "Cluster members (commit subjects after $sq on origin/main, merges excluded):"
  git log --no-merges --format='- %h %s' "$sq..origin/main"
  cnt="$(git log --no-merges --format='%h' "$sq..origin/main" | grep -c .)" || cnt=0
  echo "Cluster count: $cnt (before the exclusions the lead records with PR and rationale)"
}

cmd_escalations() {
  local f="docs/escalations/pending.md" t c
  [ -r "$f" ] || { echo "ESCALATIONS: $f absent: all counts 0"; return 0; }
  for t in DECIDED_AUTONOMOUSLY DEFERRAL_REQUEST OPERATOR_DECISION HARD_BLOCK; do
    c="$(grep -cE "^\*\*Status:\*\* $t([^A-Z_]|$)" "$f")" || c=0
    echo "$t entries: $c"
  done
}

cmd_coverage() {
  num "${1:-}"; local f="$STATE/planning-artifacts/s$1/locked-requirements.md"
  if [ ! -r "$f" ]; then echo "- no locked-requirements.md for this sprint: none recorded"; return 0; fi
  local anchor="$SELF_DIR/validate-locked-anchor.sh" blocks
  [ -f "$anchor" ] || die "validate-locked-anchor.sh is not beside this script"
  blocks="$(bash "$anchor" "$f" --emit-blocks)" || die "$f: LOCKED_REQUIREMENTS blocks could not be read"
  grep '^- ' <<<"$blocks" | awk '{print "- " substr($0,3) ": <kind>: <delivered|deferred|descoped|phased|partial> - <evidence>"}'
}

# dvr_discharge_parse <check|checkpoint|pvc> <N> [<checkpoint>]: the ONE parser of the gate log's discharge rows
# (deploy-validate.md §4b, "Each discharge row ends in one verdict from a closed set"). One awk pass over the gate
# log, then (check mode) the escalation files, then the checkpoint. A row is a line opening `discharge: <story> <AC> `,
# fenced or not; the latest row per (story, AC) governs; the verdict is the last token, or the last two for
# `WAIVED-BY-RULING <id>`; ` -> ` is never split on (nine real rows carry none). pvc mode prints the one Deployment
# line and returns 0; check mode prints KEY, tally and FAIL lines and returns 1 on any FAIL; checkpoint mode is
# check mode plus the not-yet-due arm (§5 only: rows legitimately sit NOT-YET-DUE during §4b).
dvr_discharge_parse() {
  local mode="$1" n="$2" cp="${3:-}" log="$STATE/implementation-artifacts/gate-log.md" f
  if [ ! -r "$log" ]; then
    [ "$mode" = pvc ] && { echo "- Deferred-AC discharge: gate log absent ($log)"; return 0; }
    die "$log is not readable"
  fi
  set -- part=log "$log"
  if [ "$mode" != pvc ]; then
    set -- "$@" part=esc
    for f in docs/escalations/pending.md docs/escalations/pending-archive.md; do [ -r "$f" ] && set -- "$@" "$f"; done
    [ -z "$cp" ] || set -- "$@" part=cp "$cp"
  fi
  # A waiver entry naming a timed decision prints `timed-ask`; each is put to timed-decision.sh once, and the
  # parse runs again over the ones it released.
  local out rc st ac dp
  out="$(DVR_TIMED="" dvr_discharge_awk "$mode" "$n" "$@")"; rc=$?
  case "$out" in *"timed-ask="*) ;; *) [ -z "$out" ] || printf '%s\n' "$out"; return "$rc" ;; esac
  local ok="" why="" ans asks
  asks="$(sed -n 's/^FAIL discharge waiver \([^ ]*\) \([^ ]*\) .* timed-ask=\(DP-[0-9]*-[0-9]*\)$/\1 \2 \3/p' <<<"$out")" || {
    why="
  timed decisions: the waivers could not be listed (sed exit $?), so none was asked"; asks=""; }
  while IFS=' ' read -r st ac dp; do
    [ -n "$dp" ] || continue
    if ans="$(AI_DLC_PROJECT_ROOT="$AI_DLC_ROOT" bash "$SELF_DIR/timed-decision.sh" verify "$dp" --release WAIVE "$st" "$ac" 2>&1)"; then ok="$ok|$st $ac $dp|"
    else why="$why
  timed decision $dp does not release WAIVE $st $ac: ${ans%%$'\n'*}"; fi
  done <<<"$asks"
  DVR_TIMED="$ok" dvr_discharge_awk "$mode" "$n" "$@"; rc=$?
  [ -z "$why" ] || printf '%s\n' "${why#?}"
  return "$rc"
}

# dvr_discharge_awk <mode> <N> <awk operands>...: the parse; $DVR_TIMED lists the released `|<story> <AC> <DP>|`.
dvr_discharge_awk() {
  local mode="$1" n="$2"; shift 2
  awk -v mode="$mode" -v sn="$n" -v timedok="${DVR_TIMED:-}" '
    function wholetok(s, t,   p, rest, off, b, a) {
      # t occurs in s with no id character on either side: AC1 never matches AC10, AC7 matches AC7`s.
      off = 0; rest = s
      while ((p = index(rest, t)) > 0) {
        b = (off + p > 1) ? substr(s, off + p - 1, 1) : ""
        a = substr(s, off + p + length(t), 1)
        if (b !~ /[A-Za-z0-9_-]/ && a !~ /[A-Za-z0-9]/) return 1
        off += p; rest = substr(s, off + 1)
      }
      return 0
    }
    { sub(/\r$/, "") }
    part == "log" {
      if ($0 ~ /^[ \t]*(-[ \t]+)?pre_roll: / && index($0, "<<PRE-ROLL READ>>")) ph[++nph] = FNR
      if ($0 ~ /^discharge: [^ \t]+ [^ \t]+[ \t]/) {
        line = $0; sub(/[ \t]+$/, "", line)
        nw = split(line, w, /[ \t]+/)
        v = w[nw]; wid = ""
        if (nw > 4 && w[nw - 1] == "WAIVED-BY-RULING") { v = "WAIVED-BY-RULING " w[nw]; wid = w[nw] }
        rows++; k = w[2] SUBSEP w[3]
        if (!(k in last)) { order[++nk] = k }
        last[k] = FNR; rv[FNR] = v; rs[FNR] = w[2]; ra[FNR] = w[3]; rid[FNR] = wid; if (wid != "") want[wid] = 1
        if (index(line, "old -> new")) rt[FNR] = line
        # §4b item 2 records the CO id against the AC; a row recorded against the CO id (:609) keys (story, CO id),
        # so it never supersedes the AC row: the CO-S<N>- token on any row of the key is the item-2 record.
        if (index(line, "CO-S" sn "-")) co[k] = 1
        next
      }
      # UNPARSED is narrowed to ROW-SHAPED lines: `discharge:` opening the line after blanks and an optional `- `
      # bullet. That keeps `deferred_ac_discharge:` headings and prose mentions out (s326 dbe939707: 751, 831 read 0)
      # and catches the pre-grammar indented `  - discharge:` rows (s325).
      if ($0 ~ /^[ \t]*(-[ \t]+)?discharge:/) { un[++nu] = FNR; next }
      if ($0 ~ /^[ \t]*(-[ \t]+)?FAIL literal: /) {
        l = $0; sub(/^[ \t]*(-[ \t]+)?FAIL literal: /, "", l)
        sfx = " (correct the predicate old -> new, or re-defer)"
        if (length(l) > length(sfx) && substr(l, length(l) - length(sfx) + 1) == sfx) l = substr(l, 1, length(l) - length(sfx))
        if (l != "") lit[++nl] = l
      }
      next
    }
    part == "esc" {
      if (FNR == 1) { delete act }
      if ($0 ~ /^#+ /) {
        lv = index($0, " ") - 1
        for (i in act) if (act[i] >= lv) delete act[i]
        if (lv == 2 || lv == 3) for (i in want) if (index($0, "[" i "]")) { act[i] = lv; found[i] = 1 }
        next
      }
      # Only a line OPENING with the field (after blanks, an optional `-`/`>` and `**`) authorizes: a prose line that
      # mentions or negates the field mid-line ("no single entry has an Operator authorization: naming AC10") is not one.
      if ($0 ~ /^[ \t]*([->][ \t]*)?(\*\*)?Operator authorization:/) for (i in act) auth[i] = auth[i] "\n" $0
      if ($0 ~ /^\*\*Timed decision:\*\*/ && match($0, /DP-[0-9]+-[0-9]+/)) for (i in act) tdp[i] = substr($0, RSTART, RLENGTH)
      next
    }
    part == "cp" {
      cpseen = 1
      if ($0 ~ /^#+ /) { inlr = ($0 ~ /^### Locked-Requirement Coverage[ \t]*$/); next }
      if (!inlr) next
      s = $0; off = 0
      while ((p = index(s, "delivered")) > 0) {
        b = (off + p > 1) ? substr($0, off + p - 1, 1) : ""
        if (b ~ /[A-Za-z]/) { off += p + 8; s = substr($0, off + 1); continue }
        cl = substr(s, p + 9)
        if (match(cl, /descoped|deferred|phased|partial|operator-owned|undelivered/)) cl = substr(cl, 1, RSTART - 1)
        c = cl
        while (match(c, /gate-log:[0-9]+([ \t]*,[ \t]*[0-9]+)*/)) {
          g = substr(c, RSTART + 9, RLENGTH - 9); c = substr(c, RSTART + RLENGTH)
          ng = split(g, gs, /[ \t]*,[ \t]*/)
          for (j = 1; j <= ng; j++) {
            ln = gs[j] + 0
            if ((ln in rv) && rv[ln] ~ /^WAIVED-BY-RULING/) {
              cpout = cpout sprintf("FAIL discharge delivered-cites-waiver %s %s line=%d: checkpoint line %d cites this WAIVED-BY-RULING row inside a delivered clause (a waived AC is never evidence for delivered)\n", rs[ln], ra[ln], ln, FNR)
              bad++
            }
          }
        }
        off += p + 8 + length(cl); s = substr($0, off + 1)
      }
      next
    }
    END {
      distinct = nk
      for (i = 1; i <= nk; i++) {
        r = last[order[i]]; v = rv[r]
        if (v == "GREEN") tg++; else if (v == "FAIL") tf++; else if (v == "NOT-YET-DUE") tn++; else if (v ~ /^WAIVED-BY-RULING /) tw++
      }
      if (mode == "pvc") {
        printf "- Deferred-AC discharge: rows=%d distinct=%d; GREEN %d / FAIL %d / NOT-YET-DUE %d / WAIVED-BY-RULING %d\n", rows, distinct, tg, tf, tn, tw
        exit 0
      }
      # A skeleton pre_roll: line is refused before the 0-row SKIP: skeletons exist exactly while no row does.
      for (i = 1; i <= nph; i++) { printf "FAIL discharge pre-roll-skeleton - - line=%d: a pre_roll: line still carries <<PRE-ROLL READ>>; the ops read fills every field before the roll\n", ph[i]; bad++ }
      if (rows == 0) { if (bad) exit 1; printf "SKIP discharge: 0 rows in grammar, %d unparsed\n", nu; exit 0 }
      printf "rows=%d distinct=%d\n", rows, distinct
      for (i = 1; i <= nk; i++) { r = last[order[i]]; printf "KEY %s %s %s line=%d\n", rs[r], ra[r], rv[r], r }
      printf "GREEN=%d FAIL=%d NOT-YET-DUE=%d WAIVED-BY-RULING=%d\n", tg, tf, tn, tw; printf "%s", cpout
      for (i = 1; i <= nu; i++) { printf "FAIL discharge unparsed - - line=%d: a discharge: line outside the row grammar in a log that has rows\n", un[i]; bad++ }
      for (i = 1; i <= nk; i++) {
        r = last[order[i]]; v = rv[r]
        if (v != "GREEN" && v != "FAIL" && v != "NOT-YET-DUE" && v !~ /^WAIVED-BY-RULING [^ ]/) {
          printf "FAIL discharge verdict %s %s line=%d: verdict \"%s\" is outside GREEN, FAIL, NOT-YET-DUE, WAIVED-BY-RULING <id>\n", rs[r], ra[r], r, v; bad++
        }
        if (mode == "checkpoint" && v == "NOT-YET-DUE" && !(order[i] in co) && ra[r] !~ /^CO-S[0-9]+-/) {
          printf "FAIL discharge not-yet-due %s %s line=%d: NOT-YET-DUE never clears an id; before §5 presents, a later row for the AC is GREEN, FAIL or WAIVED-BY-RULING, or a row records its item-2 CO-S%s- id\n", rs[r], ra[r], r, sn; bad++
        }
        if (v == "GREEN" && (r in rt)) {
          q = 0; for (j = 1; j <= nl; j++) if (index(rt[r], lit[j])) q = 1
          if (!q) { printf "FAIL discharge correction %s %s line=%d: a GREEN row carries old -> new but quotes no literal this gate log records as FAIL literal; a ruling-rewritten conjunct is WAIVED-BY-RULING, never GREEN\n", rs[r], ra[r], r; bad++ }
        }
        if (rid[r] != "") {
          i2 = rid[r]
          if (!(i2 in found)) { printf "FAIL discharge waiver %s %s line=%d: no ## or ### escalation entry headed [%s] in docs/escalations/pending.md or pending-archive.md\n", rs[r], ra[r], r, i2; bad++ }
          else if (!wholetok(auth[i2], ra[r]) && !(auth[i2] == "" && tdp[i2] != "" && index(timedok, "|" rs[r] " " ra[r] " " tdp[i2] "|"))) { printf "FAIL discharge waiver %s %s line=%d: entry [%s] carries no Operator authorization: line naming %s%s\n", rs[r], ra[r], r, i2, ra[r], (auth[i2] == "" && tdp[i2] != "" ? " and no released timed-ask=" tdp[i2] : ""); bad++ }
        }
      }
      exit (bad ? 1 : 0)
    }
  ' "$@"
}

cmd_discharge() {
  num "${1:-}"; local n="$1" cp="" m=check
  case "${2:-}" in
    '') ;;
    --checkpoint) m=checkpoint; cp="$STATE/implementation-artifacts/s$n/production-validation-checkpoint.md" ;;
    *) die "discharge <N> [--checkpoint]" ;;
  esac
  if [ -n "$cp" ] && [ ! -r "$cp" ]; then
    # A pre-grammar log (rows=0) SKIPs before the checkpoint is asked for: the check never wedges a pre-migration sprint.
    local out rc
    out="$(dvr_discharge_parse "$m" "$n")"; rc=$?
    printf '%s\n' "$out"
    case "$out" in "SKIP discharge:"*) return 0 ;; esac
    [ "$rc" -le 1 ] || exit "$rc"
    echo "FAIL discharge checkpoint - - line=0: $cp is absent; §5 writes the checkpoint there before it is presented"; exit 1
  fi
  dvr_discharge_parse "$m" "$n" "$cp" || exit 1
}

cmd_pvc() {
  num "${1:-}"; local n="$1" rec="$STATE/implementation-artifacts/s$1/smoke-record.txt" lea="$STATE/implementation-artifacts/s$1/layer-entry-audit.txt"
  echo "## Production Validation Checkpoint"
  echo
  echo "### What Was Built"
  echo "<<LEAD WRITES>>"
  echo
  echo "### Deployment"
  if [ -r "$rec" ]; then sed 's/^/- /' "$rec"; else echo "- smoke record absent: run the smoke subcommand"; fi
  if [ -s "$lea" ]; then awk 'NR==1{printf "- Layer-entry audit: "} NR>1{printf " | "} {printf "%s",$0} END{print ""}' "$lea"; else echo "- Layer-entry audit: not run"; fi
  dvr_discharge_parse pvc "$n"
  echo
  echo "### Fix-Forward Cluster"
  cmd_cluster "$n"
  echo
  echo "### Escalation Log"
  cmd_escalations
  echo
  echo "### Locked-Requirement Coverage"
  cmd_coverage "$n"
  echo
  echo "### Decisions for You"
  echo "<<LEAD WRITES>>"
  echo
  echo "### Next Steps"
  echo "<<LEAD WRITES: multi-sprint \"Sprint 1 of N complete. Awaiting your validation before proceeding to Sprint 2.\" or single sprint \"Sprint complete. Retro will run next.\">>"
  echo "Operator action: <<LEAD WRITES: the exact reply that validates the sprint, or the fixes to name first, and an answer to each item under Decisions for You>>"
}

dvr_main() {
  set -u
  dvr_init
  local sub="${1:-}"; [ $# -gt 0 ] && shift
  case "$sub" in
    enter) cmd_enter ;;
    record-merge) cmd_record_merge "$@" ;;
    route) cmd_route "$@" ;;
    routed) cmd_routed "$@" ;;
    freshness) cmd_freshness "$@" ;;
    smoke) cmd_smoke "$@" ;;
    quiet) cmd_quiet "$@" ;;
    literals) cmd_literals "$@" ;;
    cluster) cmd_cluster "$@" ;;
    escalations) cmd_escalations ;;
    coverage) cmd_coverage "$@" ;;
    pvc) cmd_pvc "$@" ;;
    discharge) cmd_discharge "$@" ;;
    pre-roll) cmd_pre_roll "$@" ;;
    *) awk 'NR == 1 { next } !/^#/ { exit } { print }' "$SELF_DIR/$(basename "${BASH_SOURCE[0]:-$0}")" >&2; exit 2 ;;
  esac
}

[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
dvr_main "$@"
