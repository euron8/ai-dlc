#!/usr/bin/env bash
# shellcheck shell=bash
# cite-grammar.sh -- THE EVIDENCE-CITATION GRAMMAR, ONE SOURCE (BL-1217, BL-1326). Sourced, never run.
# Readers: scripts/validate-backlog-receipts.sh (eff_cite_ok and the CITE1 arm, cite_arm) and
# scripts/validate-release-version.sh (arm G's citation-restamp acquittal). Neither ships to a consumer.
#
# CITE_LOC_ERE is a location: a path of two or more `/`-joined segments (any extension or none,
# `.githooks/pre-push:N` included), or a bare basename carrying one of the listed extensions, then `:N`
# or `:N-M`. CITE_TAIL_ERE is the phrase bound to it: an optional closing backtick, then ONLY blanks,
# then a double-quoted phrase. A quote after any other text is not that location's phrase (BL-976's
# `lib.sh:2622` (two `. "$1"` binds none). No interval braces: awk reads both as dynamic regexes.
CITE_LOC_ERE='([A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+|[A-Za-z0-9_-][A-Za-z0-9_.-]*[.](md|sh|py|tsv|json|yml|yaml|awk)):[0-9]+(-[0-9]+)?'
CITE_TAIL_ERE='`?[ ]*"[^"]+"'
# Consumer prefixes: a path under one is not judged (those trees are not here). Passed to the awk as
# ENVIRON["CITE_CONS"].
CITE_CONS_PREFIXES="scripts/ai-dlc/ scripts/ai-dlc-local/ .claude/ _bmad-output/"
# The awk functions both readers load ahead of their own program. ENVIRON: CITE_LOC (CITE_LOC_ERE),
# CITE_TAIL (CITE_TAIL_ERE), CITE_CONS (CITE_CONS_PREFIXES).
#   cws(s)            whitespace collapsed and trimmed: the form a phrase is matched in.
#   cdq(s)            every `"..."` span blanked.
#   cite_fl_add(p)    one tracked path into the listing cres() resolves against (FL, BN).
#   cres(p)           the tracked file p names: itself; else, a bare basename, the root file of that name,
#                     else the unique tracked file of that name under core/ or scripts/. `@CONS@` for a
#                     consumer prefix, `@NOFILE@` for none or an ambiguous name.
#   cite_phrase_in(j, ph)  1 iff the phrase, whitespace collapsed, is in the joined line text j.
#   cite_ev(t)        1 iff t is an evidence line: `**LANDED (v`, `**PARTIAL (v`, `Failure caught:`, or
#                     `Outcome measured:` and the rest of its paragraph to the next blank line; never a
#                     `verify:` line. Stateful across calls (CEV_OC): set CEV_OC = 0 where an entry starts.
#   cite_toks(t, C)   the citations of t, in order: C[k, "p"] path as written, C[k, "nm"] `N` or `N-M`,
#                     C[k, "n"], C[k, "m"] (m = n without a range), C[k, "ph"] phrase ("" when none);
#                     C["sk"] is t with each N/N-M replaced by a mark (\001 single, \002 range). Returns
#                     the count.
# The text is a printf literal: no apostrophe may appear in it.
CITE_LIB_AWK='
function cws(s) { gsub(/[ \t]+/, " ", s); sub(/^ /, "", s); sub(/ $/, "", s); return s }
function cdq(s) { gsub(/"[^"]*"/, " ", s); return s }
function cite_fl_add(p,   b) {
  FL[p] = 1
  if (p ~ /^(core|scripts)\//) { b = p; sub(/^.*\//, "", b); BN[b] = (b in BN) ? "@AMBIG@" : p }
}
function cres(p,   i, n, c) {
  if (p in FL) return p
  if (index(p, "/")) {
    n = split(ENVIRON["CITE_CONS"], c, " ")
    for (i = 1; i <= n; i++) if (index(p, c[i]) == 1) return "@CONS@"
    return "@NOFILE@"
  }
  if ((p in BN) && BN[p] != "@AMBIG@") return BN[p]
  return "@NOFILE@"
}
function cite_phrase_in(j, ph) { return index(cws(j), cws(ph)) > 0 }
function cite_ev(t,   e) {
  if (CEV_OC && t ~ /^[ \t]*$/) CEV_OC = 0
  e = CEV_OC
  if (t ~ /\*\*(LANDED|PARTIAL) \(v/ || index(t, "Failure caught:")) e = 1
  if (t ~ /^(<br>)?(\*\*)?Outcome measured:/) { e = 1; CEV_OC = 1 }
  return e && t !~ /^[ \t]*verify:/
}
function cite_toks(t, C,   s, tok, ph, tl, p, nm, k, sk) {
  split("", C); s = t; k = 0; sk = ""
  while (match(s, ENVIRON["CITE_LOC"])) {
    tok = substr(s, RSTART, RLENGTH); sk = sk substr(s, 1, RSTART - 1); s = substr(s, RSTART + RLENGTH); ph = ""; tl = ""
    if (match(s, "^" ENVIRON["CITE_TAIL"])) { tl = substr(s, RSTART, RLENGTH); ph = tl; s = substr(s, RSTART + RLENGTH); sub(/^[^"]*"/, "", ph); sub(/"$/, "", ph) }
    k++
    p = tok; sub(/:[0-9][0-9-]*$/, "", p)
    nm = substr(tok, length(p) + 2)
    C[k, "p"] = p; C[k, "nm"] = nm; C[k, "n"] = nm + 0; C[k, "m"] = nm + 0; C[k, "ph"] = ph
    if (index(nm, "-")) C[k, "m"] = substr(nm, index(nm, "-") + 1) + 0
    sk = sk p ":" (index(nm, "-") ? "\002" : "\001") tl
  }
  C["sk"] = sk s
  return k
}
'
