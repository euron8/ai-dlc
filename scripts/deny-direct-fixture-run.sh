#!/usr/bin/env bash
# deny-direct-fixture-run.sh -- PreToolUse hook of THIS repository's sessions: a fixture run typed without
# core/scripts/pool-run.sh takes no worker slot, so it is refused and the reason prints the pooled command.
#
# REFUSED: a simple command, in a Bash call or in shell code of ctx_execute, whose program is
#   <root>/core/fixtures/<fx>/run.sh   or   <root>/core/scripts/hermetic-run.sh
# started by bash, sh, zsh or by its path, after any assignments, env, timeout, nohup and the like, where <root> has a
# .git entry AND core/scripts/pool-run.sh. A relative path is read from the hook's cwd field and the command's own cd's.
# PASSED: everything else. hermetic-run.sh --key-only runs no fixture. A tree with no pool-run.sh has no replacement to name; a toy world has no .git; a command
# with PREPUSH_POOL_DEPTH of 1 or more already sits inside a slot; heredoc bodies, comments and quoted text are not
# commands. It fails open: no jq, no awk, unreadable input or any error is silence and exit 0.
#
# KNOWN GAPS, all passed: text run by another reader (bash -c, eval, xargs, find -exec, a heredoc fed to bash,
# backticks), a sourced run.sh, a path whose root is a variable this command does not set to a literal (a loop variable
# holding the whole path), and a fixture started by a script file.
#
# PROTOCOL: a deny is permissionDecision "deny" on stdout, the form core/hooks/*.sh use. Distribution-only: install.sh
# ships core/scripts/, never scripts/. Bash 3.2.

# dfr_scan <cwd>: the command text on stdin -> one row per direct run, `<root>\t<fixture or empty>`.
dfr_scan() {
  DFR_CWD="$1" awk '
  function expand(w,   n, v, out) { # literal variables of this command; an unknown one stays as written
    out = ""
    while (match(w, /\$([A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})/)) {
      n = substr(w, RSTART + 1, RLENGTH - 1); gsub(/[{}]/, "", n)
      v = (n in var) ? var[n] : "$" n
      out = out substr(w, 1, RSTART - 1) v; w = substr(w, RSTART + RLENGTH)
    }
    return out w
  }
  function abspath(p) { # empty when it hangs on something unknown
    if (p ~ /^~\//) p = ENVIRON["HOME"] substr(p, 2)
    if (p !~ /^\//) { if (cwd == "" || p ~ /^\$/) return ""; p = cwd "/" p }
    while (gsub(/\/\.\//, "/", p)) ;
    gsub(/\/\/+/, "/", p); sub(/\/\.?$/, "", p)
    while (match(p, /\/[^\/]+\/\.\.(\/|$)/) && substr(p, RSTART, 4) != "/../")
      p = substr(p, 1, RSTART - 1) "/" substr(p, RSTART + RLENGTH)
    sub(/\/$/, "", p)
    return p
  }
  function judge(p, i, k,   r, f) {
    p = abspath(p)
    if (p ~ /\/core\/fixtures\/[^\/]+\/run\.sh$/) {
      r = p; sub(/\/core\/fixtures\/[^\/]+\/run\.sh$/, "", r)
      f = p; sub(/\/run\.sh$/, "", f); sub(/^.*\//, "", f)
    } else if (p ~ /\/core\/scripts\/hermetic-run\.sh$/) {
      for (i++; i <= k; i++) if (word[i] == "--key-only") return # prints a key and runs nothing
      r = p; sub(/\/core\/scripts\/hermetic-run\.sh$/, "", r); f = ""
    } else return
    if (r !~ /[$]/) print r "\t" f
  }
  function depth(w) { return w ~ /^PREPUSH_POOL_DEPTH=[1-9]/ }
  function endword() { if (has) { word[++nw] = cur; cur = ""; has = 0 } }
  function endcmd(   i, w, b, wrap, k) {
    endword(); i = 1; wrap = 0; k = nw; nw = 0
    for (; i <= k; i++) {
      w = word[i]
      if (w ~ /^[A-Za-z_][A-Za-z0-9_]*=/) {
        if (depth(w)) return
        if (i == k && !wrap) { b = w; sub(/=.*/, "", b); sub(/^[^=]*=/, "", w); var[b] = expand(w) }
      } else if (w ~ /^(!|\{|if|then|elif|else|do|while|until|time|nohup|exec|command|env|timeout|gtimeout|nice|caffeinate)$/) wrap = 1
      else if (wrap && w == "-u") i++
      else if (wrap && w ~ /^(-.*|[0-9.]+[smh]?)$/) ;
      else break
    }
    if (i > k) return
    w = expand(word[i]); b = w; sub(/^.*\//, "", b)
    if (b == "export") { for (i++; i <= k; i++) if (depth(word[i])) exported = 1; return }
    if (exported) return
    if (b == "cd" || b == "pushd") {
      if (word[i + 1] == "--") i++
      cwd = (i < k && word[i + 1] !~ /^-/) ? abspath(expand(word[i + 1])) : ""
      if (cwd ~ /[$]/) cwd = ""
      return
    }
    if (b ~ /^(bash|sh|zsh)$/) {
      for (i++; i <= k && word[i] ~ /^[-+]/; i++) {
        if (word[i] ~ /^-[a-z]*[nc]/) return
        if (word[i] ~ /^[-+][a-z]*[oO]$/) i++
      }
      if (i <= k) judge(expand(word[i]), i, k)
    } else if (w ~ /\//) judge(w, i, k)
  }
  function push(sub_,   i) { # a ( or $( opens a list of its own; the outer command waits
    d++; kind[d] = sub_; sq[d] = q; scur[d] = cur; shas[d] = has; scwd[d] = cwd; snw[d] = nw
    for (i = 1; i <= nw; i++) sword[d, i] = word[i]
    q = ""; cur = ""; has = 0; nw = 0
  }
  function pop(   i) {
    endcmd(); if (!d) return
    q = sq[d]; cur = scur[d]; has = shas[d]; cwd = scwd[d]; nw = snw[d]
    for (i = 1; i <= nw; i++) word[i] = sword[d, i]
    if (kind[d]) { cur = cur "$()"; has = 1 }
    d--
  }
  BEGIN { cwd = ENVIRON["DFR_CWD"]; SQ = "\047"; q = "" }
  hd < hn { # inside a heredoc body
    l = $0; if (hdash[hd + 1]) sub(/^\t+/, "", l)
    if (l == hdoc[hd + 1]) hd++
    next
  }
  {
    n = length($0); cont = 0
    for (i = 1; i <= n; i++) {
      c = substr($0, i, 1); x = substr($0, i + 1, 1)
      if (q == SQ) { if (c == SQ) q = ""; else cur = cur c; continue }
      if (c == "\\") { if (i == n) cont = 1; else { cur = cur x; has = 1; i++ } continue }
      if (c == "$" && x == "(") { push(1); i++; continue }
      if (q == "\"") { if (c == "\"") q = ""; else cur = cur c; continue }
      if (c == SQ || c == "\"") { q = c; has = 1; continue }
      if (c == " " || c == "\t") { endword(); continue }
      if (c == "#" && !has) break
      if (c == "<" && x == "<") {
        if (substr($0, i + 2, 1) == "<") { cur = cur "<<<"; has = 1; i += 2; continue }
        l = substr($0, i + 2); dash = sub(/^-/, "", l); sub(/^[ \t]+/, "", l)
        i = n - length(l)
        if (match(l, /^[^ \t;&|()<>]+/)) {
          i += RLENGTH; l = substr(l, 1, RLENGTH); gsub(/[\\"\047]/, "", l)
          hdoc[++hn] = l; hdash[hn] = dash
        }
        endword(); continue
      }
      if (c == "&" && (x == ">" || cur ~ /[<>]$/)) { cur = cur c; has = 1; continue }
      if (c == ";" || c == "&" || c == "|") { endcmd(); continue }
      if (c == "(") { if (cur ~ /[<>=]$/) push(1); else { endcmd(); push(0) } continue } # <( >( =( stay in their word
      if (c == ")") { pop(); continue }
      cur = cur c; has = 1
    }
    if (q != "") cur = cur "\n"
    else if (!cont) endcmd()
  }
  END { if (q == "") while (d) pop() }
  '
}

dfr_main() {
  set -u
  local in root fx hit=""
  in="$(jq -r '(if .tool_name == "Bash" then .tool_input.command
      elif .tool_name == "mcp__plugin_context-mode_context-mode__ctx_execute" and .tool_input.language == "shell"
        then .tool_input.code
      else "" end) as $c
    | if ($c | type) == "string" and ($c | contains("run.sh")) then (.cwd // "" | tostring), $c else empty end' 2>/dev/null)" || exit 0
  [ -n "$in" ] || exit 0
  while IFS=$'\t' read -r root fx; do
    if [ -e "$root/.git" ] && [ -f "$root/core/scripts/pool-run.sh" ]; then hit=1; break; fi
  done <<EOF
$(printf '%s\n' "${in#*$'\n'}" | dfr_scan "${in%%$'\n'*}" 2>/dev/null)
EOF
  [ -n "$hit" ] || exit 0
  # Only plain name characters reach the JSON string; a loop variable or a hermetic run prints the placeholder.
  case "$fx" in ''|*[!A-Za-z0-9._-]*) fx='<fixture>' ;; esac
  printf '%s\n' '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"A direct fixture run holds no worker slot of the shared pool, so it is refused. From the repository root run: bash core/scripts/pool-run.sh '"$fx"' -- or, for the hermetic (sandboxed) run: bash core/scripts/pool-run.sh -- bash core/scripts/hermetic-run.sh '"$fx"' . That run counts nothing: invocations.decl rows are set only from scripts/seed-verdict-store.sh."}}'
  exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
dfr_main "$@"
