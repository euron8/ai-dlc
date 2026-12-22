#!/usr/bin/env bash
# partition-document.sh -- the ONE speller of the section partition of a single document.
#
# USAGE
#   partition-document.sh --map <doc> [--scope-ref <sha>]
#       stdout: one line per part, `<ordinal>\t<first-line>\t<last-line>\t<heading>`, exit 0.
#       A document that does not partition prints ONE line `SERIAL: <reason>` on STDOUT and
#       exits 3. SERIAL is an answer, not an error: the caller dispatches one agent. --map writes nothing;
#       a SERIAL pass's era token comes from `--shard-dir <doc> <M>` (the one producer of every series' token).
#   partition-document.sh --split <doc> <dir> [--expect-sha <sha256>] [--scope-ref <sha>]
#       writes `<dir>/sections/<ordinal>.md` (byte slices of <doc>) and, LAST,
#       `<dir>/sections/.manifest`. Exit 0; exit 3 with the SERIAL line and nothing created
#       when the document does not partition.
#   partition-document.sh --assemble <dir>
#       writes the sections back over the document the manifest names. Exit 0 on
#       `ASSEMBLED:` or `UNCHANGED:` (stdout).
#   partition-document.sh --assemble <dir> --keep
#       as --assemble, but `sections/<ordinal>.md` stay on disk (serial lanes edit them, section-local).
#   partition-document.sh --reassemble <dir>
#       after an --assemble --keep: writes the kept copies over the document once, only while the document is
#       still the bytes that assembly wrote; the out-of-scope gaps are read from `sections/.before`. Prints
#       `REASSEMBLED: <doc> sha256=<new> from=<first assembly>` and removes the copies. Run again it prints
#       `UNCHANGED: <doc> sha256=<new> from=<first assembly>`, exit 0; a run that died part way is finished by
#       the next one. join-remediator-shards.sh calls it from the section-lane join.
#   partition-document.sh --part-sha <doc> [--expect-sha <sha256>]
#   partition-document.sh --part-sha --rows <root> [--scope-ref <sha>]
#       stdout: one `<ordinal>=<sha256>` line per part, in map order, then one `run:<o>,<o>,...` line per
#       CUT TABLE whose pieces landed in two or more parts (THE GRAMMAR's row cut; the first piece counted
#       in whatever part the packer put it, under whatever heading), the sha taken over the part's
#       lines first..last cut exactly as --split cuts them (`tail -n +<first> | head -n <count>`), so
#       a digest equals the sha of the `sections/<ordinal>.md` a split would write. The first form
#       slices the unscoped `--map` of <doc>, refuses a document that is not <sha256> (--expect-sha)
#       or that moved while it was sliced, and answers SERIAL as --map does (exit 3). The second
#       reads `<ordinal>\t<file>\t<first>\t<last>[\t...]` rows on stdin (a subject map's first four
#       columns, a whole-file part being lines 1..N), a relative <file> resolved under <root>; its runs
#       come from each file's map scoped at --scope-ref (the subject's base), joined to the rows by
#       (file, first, last), and with no --scope-ref it prints no run line.
#       The merge notarizes this list as `part_sha:` (merge-adversarial-shards.sh, THE DERIVED SET).
#
#   partition-document.sh --shard-dir [--existing] <artifact path> <M> [--sprint <N>]
#       stdout: ONE line, the physical absolute path of <state>/planning-artifacts/s<N>/shards/<name>-p<M>
#       (no trailing slash), created if absent. <name> is the artifact path's basename without `.md`
#       or a trailing `/`, except requirements-subject -> requirements and carry-over-evaluation ->
#       coe; a name ending -adversarial or carrying -repair, -elicitation or -party refuses. N is K
#       for a path under planning-artifacts/s<K>/ (a disagreeing --sprint refuses); else --sprint is
#       required. The artifact is never stat-ed for naming and the sprint-status envelope is never read.
#       <state> is AI_DLC_STATE_DIR when set; else the `_bmad-output`-style dir above planning-artifacts/s<K>/;
#       else <parent of the git common dir>/_bmad-output, the root content-seal.sh writes the write ledger
#       under (seal_review_locate), so a linked worktree's copy of an artifact resolves to the main checkout.
#       For a path under planning-artifacts/s<K>/ inside a git repo, that dir's parent must equal the common-dir
#       parent or the mode refuses (exit 2), the artifact belonging to another checkout's state. Any other
#       artifact that exists in a linked worktree must be byte-identical to the lead checkout's copy at the same
#       repo-relative path, else exit 2 (pass the lead checkout's copy). A tree with no git repo trusts the
#       planning-artifacts/s<K>/ ancestor as written and refuses any other path.
#       Refuses (exit 2, nothing created) when pass M has write-ledger rows under its
#       `<state-basename>/planning-artifacts/s<N>/shards/<name>-p<M>/` prefix, a merged record
#       s<N>/<name>-adversarial-p<M>.md, or a non-empty dir; the message names the next free pass.
#       --existing resumes a dispatched pass: creates nothing, skips the ledger and non-empty
#       refusals, refuses only an absent dir. A bad pass or sprint number is exit 64.
#       The mode reads no project-root environment variable: its root is the git common-dir parent
#       (or AI_DLC_STATE_DIR, or the planning-artifacts ancestor).
#
#   partition-document.sh --cross-groups <K>
#       stdout: the CROSS GROUPS over parts 1..K, one line per group, `<g>\t<ordinal,ordinal,...>`.
#   partition-document.sh --cross-owner <K> <ordinal,ordinal,...>
#       stdout: the one `<g>` that OWNS a cross finding citing those ordinals.
#       Both read no document. K must be an integer >= 2, and --cross-owner needs at least two
#       DISTINCT cited ordinals, each in 1..K; anything else is exit 64 with one stderr line
#       `partition-document: USAGE — <reason>` and nothing on stdout.
#
#   Every refusal is exit 2 with ONE stderr line `partition-document: REFUSED — <reason>`, and a
#   refusal writes nothing: not the document, not the manifest, not a section.
#
# THE CROSS GROUPS (this file is their one speller; every reader calls --cross-groups or
#   --cross-owner, and nothing restates the construction)
#   THE QUARTER CONSTRUCTION. Split 1..K into four contiguous quarters; quarter i (1..4) holds
#   int(K/4) + (i <= K%4 ? 1 : 0) ordinals, in order. Drop the empty quarters (K < 4 leaves some).
#   Emit ONE group per unordered pair of nonempty quarters, in lexicographic quarter order
#   ((1,2) (1,3) (1,4) (2,3) (2,4) (3,4)), numbered g = 1..G; a group is the union of its two
#   quarters' ordinals, ascending, comma-joined, unpadded. K=2 is the single row `1\t1,2`.
#   INVARIANTS, each asserted by core/fixtures/document-partition:
#     - every unordered pair of distinct ordinals in 1..K lies inside at least one group (two
#       ordinals in different quarters share exactly the group of that quarter pair; two in the
#       same quarter share every group holding that quarter);
#     - G is 1, 3, 6 for K = 2, 3, 4 and 6 for every K >= 5, so G <= 6 <= PART_CAP;
#     - no group holds more than 2*ceil(K/4) ordinals;
#     - the output is a pure function of K: byte-identical across runs;
#     - G = 1 iff K = 2.
#   There is no byte-compatibility with any earlier one-cross shape for K >= 3: that shape was
#   one group holding every ordinal, and every K >= 3 run differs from it.
#   THE OWNER RULE. A cross finding is OWNED by the LOWEST g whose group contains its two
#   SMALLEST cited ordinals (distinct, numerically). Every pair lies in some group, so every
#   finding citing two or more ordinals has exactly one owner. A group is a cross agent's FOCUS,
#   not its read scope: the groups cover every pair, not every triple, so a cross agent reads the
#   whole document and may cite any ordinal. The merges accept an out-of-owner finding unless
#   its owner's shard carries the IDENTICAL cited set, which they refuse as the same finding.
#
# THE GRAMMAR (nothing else in core may restate it; callers read `--map`)
#   Atoms are `## ` headings OUTSIDE fences and OUTSIDE HTML comments.
#   A FENCE opens on a line whose first non-blank run is 3+ backticks or 3+ tildes, and records
#   that run; it closes only on a line opening with a run of the SAME character at least as long.
#   So a ```` fence holding a ``` example stays open across the inner pair (a toggle closed it
#   there, and a `## ` inside became a boundary).
#   A COMMENT opens on a line beginning (after blanks) with `<!--` that carries no `-->` after
#   it, and closes on the next line containing `-->`. A single-line comment is one inert line.
#   Neither nests in the other: inside a fence nothing opens a comment, inside a comment nothing
#   opens a fence, so an odd count of ``` lines in a comment cannot swallow the document.
#   A `<!--` opened mid-line is not tracked. Setext headings are not atoms.
#   The preamble joins atom 1. A `##` atom over
#   half the document's bytes splits at its own `### ` headings. A piece STILL over MAX_SHARE_PCT
#   after that splits once more, before every line k where lines k-2, k-1 and k all begin with
#   `|` outside a fence or comment -- markdown TABLE ROWS, so one wide table carrying the bytes no
#   longer forces a single remediator -- AND the unbroken run of such lines holding k also holds
#   a GFM SEPARATOR ROW at or before line k-1. A separator row is a `|` line whose every cell is
#   dashes with an optional colon at either end, spaces and tabs around them, an optional final
#   `|`, and an optional trailing CR (stripped before the match, so a CRLF table cuts as an LF
#   one does). Because the separator must sit at or before k-1, it is never the first line of a
#   new piece: a header row and its separator stay together. The run is broken by any line that
#   is not a row, so a fence line between a separator and fenced `|` lines leaves those lines
#   uncuttable. Each such piece repeats its parent's heading in column 4.
#   THE CLAIM IS NARROW: a `|` run with no separator row (prose lines that begin with `|`) is
#   never cut. A run that DOES carry one still can be, whatever encloses it -- a `<pre>` block or
#   a comment opened mid-line holding a real table is cut like any table, because neither is
#   tracked (the comment tracker's blind spot above). Assembly is byte-exact either way.
#   No header row is re-emitted: a cut may leave a table's header and separator rows in the
#   previous piece, which is safe because every reader treats a part as a byte slice of the
#   document (the split self-check below refuses anything else, and a remediator that re-added
#   the header would duplicate it on --assemble). Nothing splits at a blank line, inside a
#   fence, or inside a line. Consecutive atoms are packed
#   greedily against a target of max(largest atom, total/PART_CAP); when that yields more than
#   PART_CAP parts the target is RAISED to the smallest value that yields at most PART_CAP (a
#   binary search -- the greedy part count only falls as the target rises). SERIAL when fewer than
#   two parts result, or the largest part is over MAX_SHARE_PCT of the bytes; that second answer
#   reads `SERIAL: largest part is NN% of the document (lines a-b, NN%, <why>)`, naming the
#   blocking part, where <why> is `single-line` when one line in it is itself over the cap and
#   `no-boundary` otherwise. A part's heading is
#   the heading line that OPENED its first atom, never a line found by scanning the part, so a
#   fenced `## ` can be neither a boundary nor a heading. Trailing CR is stripped from the heading
#   and a TAB in it becomes a space -- a heading must not break the TSV every caller parses.
#   Line numbers are 1-based. UNSCOPED (no --scope-ref), the parts tile the document: first=1, each
#   first is the previous last+1, the final last is the line count (a final line without a newline
#   counts). A SCOPED map does not tile; see below.
#
# THE SIZE RULE (unscoped maps only). In a document with two or more `##` atoms, an atom over two thirds of MAX_SHARE_PCT of the bytes (33%)
#   of more than 16384 bytes (one context read) that holds no `###` heading and no table row (a long run of bullets or paragraphs) splits before every non-blank
#   line that follows a blank line outside a fence or comment; the packer joins the small pieces. A one-`##`
#   document stays SERIAL.
# THE SCOPED SIZE RULE AND SPAN CAP (`--scope-ref`). In-scope edits scattered through one long section used to pack
#   into ONE part spanning the text between them (s323: the 1,015-line NFR part, 25 hunks in lines 219-1199). Now a
#   piece longer than a PART_CAP-th of the document bytes that holds out-of-scope lines splits at blank lines, pieces
#   with no in-scope byte drop, and a part may not span more than SC bytes of the document (SC starts at a PART_CAP-th
#   and grows by a quarter until the parts fit PART_CAP). Unscoped maps are unchanged.
# THE PER-ROUND COMMIT (`--shard-dir`, pass M >= 2, series whose opening pass carries the era token, era-token.sh's ai_dlc_era_open; `--shard-dir` writes `.era` when it opens pass 1 or a restarted cycle's first pass): refuses (exit 2) while `s<N>/<name>-repair-p<M-1>.md`
#   or the artifact has uncommitted changes in its repository. No such record, no repository, or an ignored path
#   is not judged.
#
# THE SCOPE (`--scope-ref <sha>` on --map and --split)
#   The in-scope lines are the WORKTREE file's lines that differ from the file in the base TREE
#   (`<sha>:<path>`), by `git diff --no-index --diff-algorithm=myers -U0` of that blob against the
#   file on disk -- not commit..commit, not the index. A hunk `+c,d` puts lines c..c+d-1 in scope;
#   a DELETION-ONLY hunk (d=0) puts line c in scope (line 1 when c=0), so the part holding the
#   deletion point is reviewed. A file absent at `<sha>:<path>` is wholly in scope. The ref must
#   resolve to a commit and the document must sit in a git work tree, or the run refuses -- an
#   unresolvable ref never reads as "absent at base".
#   Every byte quantity of the grammar above -- the `##` split threshold, the row-cut cap, the pack
#   target and its search bound, the SERIAL share -- is computed over IN-SCOPE bytes: a line out
#   of scope weighs 0. Atoms with no in-scope byte are dropped, and no part spans the run of
#   dropped atoms between two kept ones -- unless that forces more than PART_CAP parts, in which
#   case the gaps are bridged (a part may then carry out-of-scope lines inside it).
#   Scoped --map prints the in-scope parts only, in the same 4-column TSV, ordinals 1..K. Nothing
#   in scope prints nothing and exits 0; --split refuses it.
#   SERIAL UNDER A SCOPE: when the scoped map is SERIAL, the UNSCOPED map is asked too. Both
#   SERIAL: the answer is the unscoped SERIAL line, exit 3 -- the caller dispatches one agent over
#   the whole file. Unscoped partitions: the scoped parts are printed anyway, the one-part and
#   largest-share tests waived, so a small change in a partitionable file is one part, not the
#   whole file.
#
#   With UNSCOPED input every line weighs its own bytes and nothing is dropped, so the program
#   above IS the unscoped partitioner, byte for byte.
#
# THE MANIFEST (`<dir>/sections/.manifest` -- a dotfile, so no `*.md` glob over sections/ sees it)
#   document\t<ABSOLUTE path, resolved with `pwd -P`: physical, so /tmp reads /private/tmp>
#   sha256\t<hex of the document as split>
#   part\t<ordinal>\t<first>\t<last>\t<heading>     one per part, exactly the `--map` lines
#   gap\t<first>\t<last>\t<sha256 of those lines>   scoped only: one per out-of-scope range,
#                                                   interleaved with the parts in line order, so
#                                                   part and gap rows together tile the document
#   assembled\t<hex of the document as assembled>   appended by a successful --assemble, rewritten by
#                                                   --reassemble to the document as reassembled
#   reassembled_from\t<hex>                         written by --reassemble: the `assembled` sha it replaced
#   copy\t<ordinal>\t<hex>                         written by --reassemble, one per part: the section copy as staged;
#                                                   a copy is deleted only while it is at this sha
#   Beside it, `<dir>/sections/.before`: the document's bytes as split, never removed here.
#
# ASSEMBLY, IN THIS ORDER, AND EACH STEP IS WHY THE NEXT IS SAFE
#   0. `assembled` present: disk sha equal to it prints UNCHANGED and exits 0 (a re-run is not
#      an error); anything else refuses, because the sections are gone and the document has
#      moved since.
#   1a. Refuse on a `gap` row whose lines no longer hash to its sha, naming the range. Step 1
#      would refuse the same write; this one runs first so the refusal says WHICH range moved.
#      Each gap is re-read from the document at step 4, between the section files.
#   1. Refuse when the document is no longer the bytes it was split from -- something wrote it
#      in place while the sections were out, and assembling would silently erase that write.
#   2. Refuse on a foreign entry in sections/ (a non-dot name that is not `<ordinal>.md` of this
#      manifest -- a re-dispatch written beside the original must not be ignored), and on a
#      missing section.
#   3. Refuse when a section other than the last lacks a trailing newline. Measured: a lost
#      newline glued `p2 l30## Part 3` into one line, four `##` became three, and the assembly
#      exited 0 over a document with a section silently merged away. An EMPTY section is allowed
#      -- a remediator that deleted a whole section left nothing to glue.
#   4. Write the document atomically: a `cp -p` of the document beside it (so the mode survives
#      the rename; a mktemp file is 0600), the sections concatenated into it, one `mv`. The
#      document's sha is re-checked immediately before the `mv`.
#   5. Append `assembled\t<sha>` to the manifest.
#   6. Remove `sections/<ordinal>.md`. Measured: leftover copies under s<N>/ added seven
#      `FAIL (STALE)` lines to validate-artifact-derivations.sh's recursive walk. That walk
#      now skips everything under `shards/` for a directory target, so a slot run no longer
#      sees a leftover copy; only a FILE target or an `--all` run does. Removing them here is
#      what keeps them out of those runs.
#
# A SPLIT VERIFIES ITSELF. After writing the sections it concatenates them and compares the sha
#   to the document's; a mismatch refuses and removes the manifest-less sections it wrote. A
#   partitioner that corrupts a document does so silently, and this is the cheapest place to
#   make it loud.
#
# Portability: bash 3.2, BSD awk/tail/head, LC_ALL=C so awk's length() counts BYTES.
set -u

refuse() { printf 'partition-document: REFUSED — %s\n' "$*" >&2; exit 2; }

sha_of() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else sha256sum "$1" | cut -d' ' -f1; fi
}

abs_path() { # <existing file> -> physical absolute path
  local d
  d="$(cd "$(dirname "$1")" 2>/dev/null && pwd -P)" || return 1
  printf '%s/%s' "$d" "$(basename "$1")"
}

map_of() { # <doc> [<in-scope line list> [<relax>]] -> map on stdout (rc 0) or one SERIAL line (rc 3)
  # With no line list every line weighs its bytes and the program is the unscoped partitioner.
  # With one, a line not on the list weighs 0, and every byte quantity below is the in-scope sum.
  awk -v cap="$PART_CAP" -v maxpct="$MAX_SHARE_PCT" -v sf="${2:-}" -v relax="${3:-0}" -v runs="${PD_RUNS:-0}" '
    BEGIN {
      scoped = (sf != ""); bad = 0; nin = 0
      if (scoped) {
        while ((rr = (getline l < sf)) > 0) { IN[l + 0] = 1; nin++ }
        if (rr < 0) bad = 1
        close(sf)
      }
    }
    function pack(t,   i, n, s, f) {
      n = 1; s = 0; f = A1[1]
      for (i = 1; i <= na; i++) {
        if ((s > 0 && s + AS[i] > t) || (i > 1 && RN[i] != RN[i - 1]) || (capon && s > 0 && PB[A2[i]] - PB[f - 1] > SC)) { n++; s = 0; f = A1[i] }
        s += AS[i]
      }
      return n
    }
    function head_of(line) { sub(/\r$/, "", line); gsub(/\t/, " ", line); return line }
    { B[NR] = length($0) + 1
      r = $0; sub(/\r$/, "", r); SEP[NR] = (r ~ /^\|[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/) }
    fence != "" {
      t = $0; sub(/^[ \t]*/, "", t); c = substr(fence, 1, 1); n = 0
      while (substr(t, n + 1, 1) == c) n++
      if (n >= length(fence)) fence = ""
      next
    }
    cmt { if (index($0, "-->")) cmt = 0; next }
    /^[ \t]*(```|~~~)/ { match($0, /(`+|~+)/); fence = substr($0, RSTART, RLENGTH); next }
    /^[ \t]*<!--/ { if (!index(substr($0, index($0, "<!--") + 4), "-->")) cmt = 1; next }
    /^[ \t]*\r?$/ { BL[NR] = 1; next }
    /^\|/   { TR[NR] = 1; next }
    /^## /  { n2++; h2[n2] = NR; h2t[n2] = $0; next }
    /^### / { n3++; H3L[NR] = 1; h3[n3] = NR; h3t[n3] = $0; next }
    END {
      if (bad) { print "partition-document: cannot read the scope list " sf > "/dev/stderr"; exit 2 }
      tot = 0
      # THE SPAN CAP (scoped only): a part may not span more than SC bytes of the document, in-scope or not (SC starts
      # at tl/PART_CAP, never under 16384 bytes, one context read), so scattered edits in one long section are not packed into one part that carries the text
      # between them.
      tl = 0; PB[0] = 0
      for (k = 1; k <= NR; k++) { W[k] = (scoped ? (IN[k] ? B[k] : 0) : B[k]); tot += W[k]; tl += B[k]; PB[k] = tl }
      SC = int(tl / cap) + 1; if (SC < 16384) SC = 16384; capon = (scoped && nin < NR)
      if (scoped && tot == 0) exit 0
      if (n2 == 0) { print "SERIAL: no ## heading outside a fence"; exit 3 }
      na = 0
      for (i = 1; i <= n2; i++) {
        a = (i == 1 ? 1 : h2[i]); z = (i < n2 ? h2[i + 1] - 1 : NR)
        s = 0; for (k = a; k <= z; k++) s += W[k]
        if (s * 2 > tot) {
          st = a; stt = h2t[i]
          for (j = 1; j <= n3; j++) if (h3[j] > h2[i] && h3[j] <= z) {
            na++; A1[na] = st; A2[na] = h3[j] - 1; AH[na] = stt
            st = h3[j]; stt = h3t[j]
          }
          na++; A1[na] = st; A2[na] = z; AH[na] = stt
        } else { na++; A1[na] = a; A2[na] = z; AH[na] = h2t[i] }
      }
      for (k = 1; k <= NR; k++) RUNSEP[k] = (TR[k] ? (RUNSEP[k - 1] || SEP[k]) : 0)
      nb = 0
      for (i = 1; i <= na; i++) {
        s = 0; for (k = A1[i]; k <= A2[i]; k++) s += W[k]
        st = A1[i]; nb0 = nb
        if (s * 100 > tot * maxpct)
          for (k = A1[i] + 2; k <= A2[i]; k++) if (TR[k] && TR[k - 1] && TR[k - 2] && RUNSEP[k - 1]) {
            nb++; C1[nb] = st; C2[nb] = k - 1; CH[nb] = AH[i]; st = k
          }
        # THE SIZE RULE: a piece STILL over MAX_SHARE_PCT that no `###` heading and no table row cut
        # reached (a long run of bullets or paragraphs) splits before every non-blank line that follows
        # a blank line outside a fence or comment; the packer then joins the small pieces back.
        # THE SCOPED SIZE RULE: under --scope-ref a piece no row cut reached that is longer than a PART_CAP-th of the
        # document bytes and holds out-of-scope lines splits at blank-line runs (a run opens the piece after it); a piece left with no in-scope
        # byte is dropped below, so a part is the changed paragraphs and not the carried text around them.
        if (scoped && nb == nb0) {
          sb = 0; zz = 0; for (k = A1[i]; k <= A2[i]; k++) { sb += B[k]; if (W[k] == 0) zz = 1 }
          if (zz && sb * cap > tl && sb > 16384)
            for (k = A1[i] + 1; k <= A2[i]; k++) if (BL[k - 1] && !BL[k]) {
              r = k; while (r - 1 > st && BL[r - 1]) r--
              if (r > st) { nb++; C1[nb] = st; C2[nb] = r - 1; CH[nb] = AH[i]; st = r }
            }
        }
        hx = 0; for (k = A1[i]; k <= A2[i] && !hx; k++) if (TR[k] || H3L[k]) hx = 1
        if (!scoped && n2 > 1 && nb == nb0 && !hx && s > 16384 && s * 100 > tot * int(maxpct * 2 / 3))
          for (k = A1[i] + 1; k <= A2[i]; k++) if (BL[k - 1] && !BL[k] && W[k] > 0 && k > st) {
            nb++; C1[nb] = st; C2[nb] = k - 1; CH[nb] = AH[i]; st = k
          }
        nb++; C1[nb] = st; C2[nb] = A2[i]; CH[nb] = AH[i]
        # THE TABLE RUN: every piece of an atom the row cut split shares the id i (0: not cut).
        for (q = nb0 + 1; q <= nb; q++) TB[q] = (nb > nb0 + 1) ? i : 0
      }
      # Keep the atoms carrying in-scope bytes (every atom, unscoped: a line weighs at least its
      # newline). RN is a run id that changes across every dropped atom, so no part spans a gap.
      na = 0; mx = 0; run = 1
      for (i = 1; i <= nb; i++) {
        s = 0; for (k = C1[i]; k <= C2[i]; k++) s += W[k]
        if (scoped && s == 0) { if (na > 0 && RN[na] == run) run++; continue }
        na++; A1[na] = C1[i]; A2[na] = C2[i]; AH[na] = CH[i]; AS[na] = s; RN[na] = run; ATB[na] = TB[i]
        if (s > mx) mx = s
      }
      if (RN[na] > cap) for (i = 1; i <= na; i++) RN[i] = 1
      # The cap starts at a PART_CAP-th of the document and grows by a quarter until the parts fit PART_CAP.
      if (capon) for (g = 0; g < 60 && pack(tot) > cap; g++) SC = int(SC * 1.25) + 1
      target = int((tot + cap - 1) / cap); if (mx > target) target = mx
      if (pack(target) > cap) {
        lo = target; hi = tot
        while (hi - lo > 1) { mid = int((lo + hi) / 2); if (pack(mid) > cap) lo = mid; else hi = mid }
        target = hi
      }
      np = 1; P1[1] = A1[1]; PH[1] = AH[1]; PS[1] = 0
      for (i = 1; i <= na; i++) {
        if ((PS[np] > 0 && PS[np] + AS[i] > target) || (i > 1 && RN[i] != RN[i - 1]) || (capon && PS[np] > 0 && PB[A2[i]] - PB[P1[np] - 1] > SC)) { np++; P1[np] = A1[i]; PH[np] = AH[i]; PS[np] = 0 }
        PS[np] += AS[i]; P2[np] = A2[i]
        t = ATB[i]
        if (t > 0 && GL[t] != np) { GL[t] = np; GN[t]++; GM[t] = GM[t] (GN[t] > 1 ? "," : "") np; if (GN[t] == 1) GO[++ng] = t }
      }
      big = 0; for (i = 1; i <= np; i++) if (PS[i] > big) { big = PS[i]; bi = i }
      if (np < 2 && !relax) { print "SERIAL: one part"; exit 3 }
      if (big * 100 > tot * maxpct && !relax) {
        why = "no-boundary"
        for (k = P1[bi]; k <= P2[bi]; k++) if (W[k] * 100 > tot * maxpct) why = "single-line"
        printf "SERIAL: largest part is %d%% of the %s (lines %d-%d, %d%%, %s)\n", int(big * 100 / tot), (scoped ? "in-scope bytes" : "document"), P1[bi], P2[bi], int(big * 100 / tot), why
        exit 3
      }
      fmt = "%0" length(np "") "d\t%d\t%d\t%s\n"
      for (i = 1; i <= np; i++) printf fmt, i, P1[i], P2[i], head_of(PH[i])
      # PD_RUNS=1 (--part-sha alone sets it): one `run<TAB><o>,<o>,...` line per cut table whose pieces
      # landed in two or more parts, the first piece counted wherever the packer put it. --map never prints it.
      if (runs) for (g = 1; g <= ng; g++) if (GN[GO[g]] > 1) print "run\t" GM[GO[g]]
    }' "$1"
}

manifest_field() { # <manifest> <key> -> the first value of that key
  awk -F'\t' -v k="$2" '$1 == k { print $2; exit }' "$1"
}

scope_cleanup() { if [ -n "$SCOPE_TMP" ]; then rm -f "$SCOPE_TMP" "$SCOPE_TMP.base" "$SCOPE_TMP.diff"; fi; return 0; }

scope_lines() { # <doc> <ref> -> SCOPE_TMP holds the in-scope line numbers, SCOPE_SHA the resolved commit
  local dir top pre rel drc
  command -v git >/dev/null 2>&1 || refuse "--scope-ref needs git on PATH"
  dir="$(cd "$(dirname "$1")" 2>/dev/null && pwd -P)" || refuse "cannot resolve the directory of $1"
  top="$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null)" || refuse "$1 is not inside a git work tree; --scope-ref has nothing to diff against"
  [ -n "$top" ] || refuse "$1 is not inside a git work tree; --scope-ref has nothing to diff against"
  # The ref resolves FIRST: an unresolvable ref and a path absent at a good ref both fail
  # `cat-file -e`, and the second means "wholly in scope" -- a typo must not read as that.
  SCOPE_SHA="$(git -C "$dir" rev-parse --verify --quiet "${2}^{commit}" 2>/dev/null)" \
    || refuse "--scope-ref $2 does not name a commit in $top"
  pre="$(git -C "$dir" rev-parse --show-prefix 2>/dev/null)" || refuse "cannot locate $1 inside $top"
  rel="${pre}$(basename "$1")"
  SCOPE_TMP="$(mktemp "${TMPDIR:-/tmp}/partition-document-scope.XXXXXX")" || refuse "cannot stage the scope list"
  if ! git -C "$dir" cat-file -e "${SCOPE_SHA}:./$(basename "$1")" 2>/dev/null; then
    # Absent at the base: every line is in scope.
    awk 'END { for (i = 1; i <= NR; i++) print i }' "$1" > "$SCOPE_TMP" || refuse "cannot write the scope list"
    return 0
  fi
  git -C "$dir" cat-file blob "${SCOPE_SHA}:./$(basename "$1")" > "$SCOPE_TMP.base" 2>/dev/null \
    || refuse "cannot read ${rel} at ${SCOPE_SHA}"
  # The base TREE's blob against the WORKTREE file: not commit..commit, not the index. Myers is
  # pinned so a configured diff.algorithm cannot move a hunk boundary.
  git --no-pager diff --no-index --no-color --no-ext-diff --no-renames --diff-algorithm=myers -U0 \
    -- "$SCOPE_TMP.base" "$1" > "$SCOPE_TMP.diff" 2>/dev/null; drc=$?
  [ "$drc" -le 1 ] || refuse "git diff of ${rel} against ${SCOPE_SHA} failed (rc=$drc)"
  # A hunk `@@ -a[,b] +c[,d] @@` puts new lines c..c+d-1 in scope; a deletion-only hunk (d = 0)
  # counts at its deletion point, new line c (line 1 when c = 0).
  awk '/^@@ / {
         h = $3; sub(/^\+/, "", h); n = split(h, P, ","); c = P[1] + 0; d = (n > 1 ? P[2] + 0 : 1)
         if (d == 0) print (c > 0 ? c : 1)
         else for (i = c; i < c + d; i++) print i
       }' "$SCOPE_TMP.diff" > "$SCOPE_TMP" || refuse "cannot write the scope list"
  return 0
}

scoped_map() { # <doc> <ref> -> M and MRC, the scoped answer
  local u urc
  scope_lines "$1" "$2"
  M="$(map_of "$1" "$SCOPE_TMP")"; MRC=$?
  [ "$MRC" -eq 3 ] || return 0
  # Scoped SERIAL: SERIAL stands only when the unscoped map is SERIAL too, and then the answer is
  # the unscoped SERIAL line. Otherwise the in-scope parts are printed, one part allowed.
  u="$(map_of "$1")"; urc=$?
  if [ "$urc" -eq 3 ]; then M="$u"; MRC=3; return 0; fi
  M="$(map_of "$1" "$SCOPE_TMP" 1)"; MRC=$?
}

usage64() { printf 'partition-document: USAGE — %s\n' "$*" >&2; exit 64; }

cross_of() { # <K> [<ordinal list>] -> the group table (no list) or the owning g (list); awk rc
  awk -v K="$1" -v O="${2:-}" 'BEGIN {
    n = 0; s = 1
    for (i = 1; i <= 4; i++) {
      sz = int(K / 4) + (i <= K % 4 ? 1 : 0)
      if (sz > 0) { n++; lo[n] = s; hi[n] = s + sz - 1; s += sz }
    }
    G = 0
    for (a = 1; a <= n; a++) for (b = a + 1; b <= n; b++) { G++; QA[G] = a; QB[G] = b }
    if (O == "") {
      for (g = 1; g <= G; g++) {
        row = ""
        for (x = lo[QA[g]]; x <= hi[QA[g]]; x++) row = row (row == "" ? "" : ",") x
        for (x = lo[QB[g]]; x <= hi[QB[g]]; x++) row = row "," x
        printf "%d\t%s\n", g, row
      }
      exit 0
    }
    m = split(O, C, ","); s1 = 0; s2 = 0
    for (i = 1; i <= m; i++) {
      gsub(/^[ \t]+|[ \t]+$/, "", C[i])
      if (C[i] !~ /^[0-9]+$/ || C[i] + 0 < 1 || C[i] + 0 > K) {
        print "partition-document: USAGE — cited ordinal \"" C[i] "\" is not an integer in 1.." K > "/dev/stderr"; exit 64
      }
      v = C[i] + 0
      if (s1 == 0 || v < s1) { if (v != s1) s2 = s1; s1 = v }
      else if (v != s1 && (s2 == 0 || v < s2)) s2 = v
    }
    if (s2 == 0) { print "partition-document: USAGE — a cross finding cites at least two distinct ordinals" > "/dev/stderr"; exit 64 }
    for (q = 1; q <= n; q++) { if (s1 >= lo[q] && s1 <= hi[q]) q1 = q; if (s2 >= lo[q] && s2 <= hi[q]) q2 = q }
    for (g = 1; g <= G; g++)
      if ((QA[g] == q1 || QB[g] == q1) && (QA[g] == q2 || QB[g] == q2)) { print g; exit 0 }
    print "partition-document: USAGE — no group holds ordinals " s1 " and " s2 > "/dev/stderr"; exit 64
  }'
}

cross_k() { # <K> -> refuses (64) unless an integer >= 2
  case "$1" in ''|*[!0-9]*) usage64 "K must be an integer >= 2 (got '$1')" ;; esac
  [ "${#1}" -le 6 ] && [ "$1" -ge 2 ] || usage64 "K must be an integer >= 2 and at most 6 digits (got '$1')"
}

pdoc_main() {
export LC_ALL=C
PART_CAP=8
MAX_SHARE_PCT=50
[ -f "${BASH_SOURCE[0]%/*}/era-token.sh" ] && . "${BASH_SOURCE[0]%/*}/era-token.sh"
AI_DLC_ERA_TOKEN="${AI_DLC_ERA_TOKEN:-}"
declare -F ai_dlc_era_open >/dev/null || ai_dlc_era_open() { AI_DLC_ERA_OPEN=""; return 1; }   # absent copy: no era judged



SCOPE_TMP=""
trap scope_cleanup EXIT




case "${1:-}" in
  --cross-groups)
    [ "$#" -eq 2 ] || usage64 "--cross-groups <K>"
    cross_k "$2"
    cross_of "$((10#$2))"; exit $? ;;

  --cross-owner)
    [ "$#" -eq 3 ] || usage64 "--cross-owner <K> <ordinal,ordinal,...>"
    cross_k "$2"
    [ -n "$3" ] || usage64 "--cross-owner needs the cited ordinals"
    cross_of "$((10#$2))" "$3"; exit $? ;;

  --shard-dir)
    shift
    EXISTING=0; ART=""; PASS=""; SPR=""
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --existing) EXISTING=1; shift ;;
        --sprint) [ "$#" -ge 2 ] || usage64 "--sprint needs a value"; SPR="$2"; shift 2 ;;
        --*) usage64 "unknown flag $1" ;;
        *) if [ -z "$ART" ]; then ART="$1"; elif [ -z "$PASS" ]; then PASS="$1"; else usage64 "unexpected argument $1"; fi; shift ;;
      esac
    done
    [ -n "$ART" ] && [ -n "$PASS" ] || usage64 "--shard-dir [--existing] <artifact path> <pass> [--sprint <N>]"
    case "$PASS" in [1-9]*) ;; *) usage64 "pass must be a positive integer with no leading zero (got '$PASS')" ;; esac
    case "$PASS" in *[!0-9]*) usage64 "pass must be a positive integer with no leading zero (got '$PASS')" ;; esac
    [ "${#PASS}" -le 4 ] || usage64 "pass must be at most 4 digits (got '$PASS')"
    if [ -n "$SPR" ]; then
      case "$SPR" in [1-9]*) ;; *) usage64 "--sprint must be a positive integer with no leading zero (got '$SPR')" ;; esac
      case "$SPR" in *[!0-9]*) usage64 "--sprint must be a positive integer with no leading zero (got '$SPR')" ;; esac
    fi
    A="$ART"
    while [ "${#A}" -gt 1 ] && [ "${A%/}" != "$A" ]; do A="${A%/}"; done
    NAME="${A##*/}"; NAME="${NAME%.md}"
    case "$NAME" in
      requirements-subject) NAME=requirements ;;
      carry-over-evaluation) NAME=coe ;;
    esac
    case "$NAME" in
      ''|.|..) usage64 "cannot derive an artifact name from '$ART'" ;;
      *-adversarial) refuse "'$ART' derives the name '$NAME', which names the adversarial series and not an artifact; pass the artifact path" ;;
      *-repair*|*-elicitation*|*-party*) refuse "'$ART' derives the name '$NAME', which is a repair, elicitation or party round and not a review artifact; this mode creates review pass dirs only" ;;
    esac
    case "$A" in /*) ;; *) A="$PWD/$A" ;; esac
    PK=""
    case "$A" in
      */planning-artifacts/s[0-9]*/*)
        PK="${A#*/planning-artifacts/s}"; PK="${PK%%/*}"
        case "$PK" in ''|*[!0-9]*) PK="" ;; esac ;;
    esac
    if [ -n "$PK" ]; then
      [ -z "$SPR" ] || [ "$SPR" = "$PK" ] || refuse "--sprint $SPR disagrees with the sprint s$PK in '$ART'"
      SN="$PK"
    else
      [ -n "$SPR" ] || usage64 "'$ART' is not under planning-artifacts/s<N>/; pass --sprint <N> (the route snapshot's sprint_id)"
      SN="$SPR"
    fi
    # THE STATE DIR, by the artifact path alone: (1) AI_DLC_STATE_DIR when set, (2) the component above
    # planning-artifacts/s<K>/ when the path carries it, (3) the PARENT OF THE GIT COMMON DIR of the
    # path's nearest existing ancestor plus /_bmad-output. A relative AI_DLC_STATE_DIR is read against
    # (3)'s root. The common-dir parent is the root content-seal.sh writes the ledger under, resolved the
    # same way (seal_review_locate: GIT_* unset, --path-format=absolute with the older-git fallback,
    # physical), so a linked worktree's own copy of an artifact still yields the main checkout's dir.
    # Case (2) is checked against that root when a git repo exists: a state dir whose parent differs
    # refuses, because its ledger rows would land in the other checkout. No git repo: (2) is trusted
    # as written and (3) refuses. AI_DLC_STATE_DIR skips the check. In (3), an artifact that EXISTS in a
    # linked worktree must be byte-identical to the lead checkout's copy at the same repo-relative path
    # (the later --map and merge read the document), else it refuses; an absent artifact is not stat-ed.
    SD_TOP=""
    sd_top() {
      SD_P="${A%/*}"
      while [ ! -d "$SD_P" ] && [ -n "$SD_P" ]; do SD_P="${SD_P%/*}"; done
      SD_TOP="$( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "${SD_P:-/}" rev-parse --path-format=absolute --git-common-dir 2>/dev/null )"
      case "$SD_TOP" in
        /*) ;;
        *) SD_TOP="$( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "${SD_P:-/}" rev-parse --git-common-dir 2>/dev/null )" || SD_TOP=""
           case "$SD_TOP" in /*|'') ;; *) SD_TOP="${SD_P:-/}/$SD_TOP" ;; esac ;;
      esac
      [ -n "$SD_TOP" ] || return 1
      SD_O="$PWD"; cd -P "$SD_TOP" 2>/dev/null || return 1; SD_TOP="$PWD"; cd "$SD_O"
      SD_TOP="${SD_TOP%/*}"
    }
    sd_twin() { # the artifact, when it exists in a linked worktree, must equal the lead checkout's copy
      [ -f "$A" ] || return 0
      SD_WT="$( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "${SD_P:-/}" rev-parse --show-toplevel 2>/dev/null )" || return 0
      [ -n "$SD_WT" ] && [ "$SD_WT" != "$SD_TOP" ] || return 0
      SD_O="$PWD"; cd -P "${A%/*}" 2>/dev/null && SD_AP="$PWD/${A##*/}" || SD_AP="$A"; cd "$SD_O"
      case "$SD_AP" in "$SD_WT"/*) SD_TW="$SD_TOP/${SD_AP#"$SD_WT"/}" ;; *) return 0 ;; esac
      [ -f "$SD_TW" ] && cmp -s "$SD_AP" "$SD_TW" || refuse "'$SD_AP' is in the linked worktree $SD_WT and differs from, or has no counterpart at, the lead checkout's copy $SD_TW; pass the lead checkout's copy so the document partitioned and the document merged are one file"
    }
    if [ -n "${AI_DLC_STATE_DIR:-}" ]; then
      SD_STATE="${AI_DLC_STATE_DIR%/}"
      case "$SD_STATE" in /*) ;; *) sd_top || refuse "cannot find a git repository above '$ART'; give a path under planning-artifacts/s<N>/ or set AI_DLC_STATE_DIR"; SD_STATE="$SD_TOP/$SD_STATE" ;; esac
    else
      case "$A" in
        */planning-artifacts/s[0-9]*/*)
          SD_STATE="${A%%/planning-artifacts/s[0-9]*}"
          if sd_top; then
            SD_PAR="${SD_STATE%/*}"
            if [ -d "$SD_PAR" ]; then SD_O="$PWD"; cd -P "$SD_PAR" && SD_PAR="$PWD"; cd "$SD_O"; fi
            [ "$SD_PAR" = "$SD_TOP" ] || refuse "'$ART' sits under the state dir $SD_STATE, whose parent is $SD_PAR, but the write ledger for this repository is under $SD_TOP; the artifact belongs to another checkout's state"
          fi ;;
        *) sd_top || refuse "cannot find a git repository above '$ART'; give a path under planning-artifacts/s<N>/ or set AI_DLC_STATE_DIR"
           sd_twin
           SD_STATE="$SD_TOP/_bmad-output" ;;
      esac
    fi
    SD_PLAN="$SD_STATE/planning-artifacts"
    SD_LEDGER="$SD_PLAN/.artifact-writes.jsonl"
    # The ledger is read ONCE, with grep -F on the literal `"path":"<prefix>` (and the one-space
    # spelling) up to `-p`, and every pass is then tested in-shell: the ledger is one JSON object per
    # line written by one hook, the prefix carries regex metacharacters so -F is the safe matcher, and
    # this script has no jq. The quote before `path` keeps `transcript_path` from matching, and the
    # trailing `/` on each tested prefix keeps a -p10 sibling from matching p1.
    SD_BASE="${SD_STATE##*/}/planning-artifacts/s$SN/shards/$NAME-p"
    SD_ROWS=""
    if [ -f "$SD_LEDGER" ]; then SD_ROWS="$(grep -F -e "\"path\":\"$SD_BASE" -e "\"path\": \"$SD_BASE" "$SD_LEDGER")"; fi
    sd_nonempty() { # <dir>: 0 when the dir holds any entry (dotfiles included), no fork
      for _e in "$1"/* "$1"/.[!.]* "$1"/..?*; do [ "${_e##*/}" = .era ] && continue; [ -e "$_e" ] || [ -L "$_e" ] && return 0; done
      return 1
    }
    sd_why() { # <M>: sets SD_WHY to why pass M is spent, empty when it is free
      SD_WHY=""
      case "$SD_ROWS" in
        *"\"path\":\"$SD_BASE$1/"*|*"\"path\": \"$SD_BASE$1/"*) SD_WHY="the write ledger already holds rows under ${SD_BASE}$1/"; return 0 ;;
      esac
      if [ -e "$SD_PLAN/s$SN/$NAME-adversarial-p$1.md" ]; then SD_WHY="the merged record s$SN/$NAME-adversarial-p$1.md already exists"; return 0; fi
      if [ -d "$SD_PLAN/s$SN/shards/$NAME-p$1" ] && sd_nonempty "$SD_PLAN/s$SN/shards/$NAME-p$1"; then SD_WHY="$SD_PLAN/s$SN/shards/$NAME-p$1 is non-empty on disk"; fi
      return 0
    }
    SD_DIR="$SD_PLAN/s$SN/shards/$NAME-p$PASS"
    if [ "$EXISTING" -eq 1 ]; then
      [ -d "$SD_DIR" ] || refuse "pass $PASS has no shard dir at $SD_DIR; --existing resumes a dispatched pass and creates nothing"
    else
      sd_why "$PASS"
      if [ -n "$SD_WHY" ]; then
        SD_FIRST="$SD_WHY"; SD_NEXT=$((PASS + 1))
        case "$SD_WHY" in "the write ledger"*) [ -e "$SD_PLAN/s$SN/$NAME-adversarial-p$PASS.md" ] || SD_FIRST="$SD_FIRST (dispatched, unmerged: resume it with --existing)" ;; esac
        sd_why "$SD_NEXT"
        while [ -n "$SD_WHY" ] && [ "$SD_NEXT" -le 9999 ]; do SD_NEXT=$((SD_NEXT + 1)); sd_why "$SD_NEXT"; done
        refuse "pass $PASS of $NAME in s$SN is spent: $SD_FIRST; take pass $SD_NEXT (resume a dispatched pass with --existing)"
      fi
      # THE PER-ROUND COMMIT: round M opens only when round M-1's accepted repair (its joined record) and the
      # artifact it repaired are committed. A record that does not exist, a tree with no repository, or a path
      # the repository ignores is not judged: nothing is read as clean there.
      if [ "$PASS" -gt 1 ]; then
        SD_PREV="$SD_PLAN/s$SN/$NAME-repair-p$((PASS - 1)).md"
        if [ -f "$SD_PREV" ]; then
          # FORWARD-ONLY: only a series whose opening pass carries the era token (era-token.sh's ai_dlc_era_open) is judged.
          SD_ERA=SKIP
          ai_dlc_era_open "$SD_PLAN/s$SN" "$NAME" "$((PASS - 1))" && SD_ERA=OWED
          [ "$SD_ERA" = OWED ] || echo "partition-document: ROUND-COMMIT: SKIP pre-era $NAME" >&2
          SD_DIRTY=""
          [ "$SD_ERA" != OWED ] || SD_DIRTY="$( unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "${SD_PREV%/*}" status --porcelain --untracked-files=all -- "$SD_PREV" "$A" 2>/dev/null )"
          [ -z "$SD_DIRTY" ] || refuse "pass $PASS of $NAME in s$SN cannot open: pass $((PASS - 1))'s accepted repair is uncommitted ($(printf '%s' "$SD_DIRTY" | awk '{ printf "%s%s", (NR > 1 ? "; " : ""), $0 }')); commit the round (one commit per round) first"
        fi
      fi
      mkdir -p "$SD_DIR" || refuse "cannot create $SD_DIR"
      # THE ERA TOKEN: the unit this opens is a series when it is pass 1, or a RESTARTED cycle's first pass: pass M >= 2
      # opened while no merged record and no repair record of a pass below M stands in the sprint dir (RESTART_CYCLE
      # moved the dead cycle's passes to the archive; a continuing series holds its predecessor's merged or repair
      # record). Keyed on records only: write-ledger rows never expire, so they mark no cycle boundary. A dead cycle
      # whose repair records stayed behind reads as a continuation and stays pre-era (SKIP). The producer stamps it; a
      # restart's .era also carries era-token.sh's restart marker naming M, which arm P1J requires before judging pass M.
      SD_OPEN=1
      if [ "$PASS" -gt 1 ]; then
        SD_K=1
        while [ "$SD_K" -lt "$PASS" ]; do
          for SD_R in "$NAME-adversarial-p$SD_K.md" "$NAME-repair-p$SD_K.md" "$NAME-serial-repair-p$SD_K.md"; do
            [ -e "$SD_PLAN/s$SN/$SD_R" ] && { SD_OPEN=0; break 2; }
          done
          SD_K=$((SD_K + 1))
        done
      fi
      [ "$SD_OPEN" -eq 0 ] || [ -z "$AI_DLC_ERA_TOKEN" ] || printf '%s\n' "$AI_DLC_ERA_TOKEN" > "$SD_DIR/.era" || refuse "cannot write the era token into $SD_DIR"
      [ "$SD_OPEN" -eq 0 ] || [ "$PASS" -le 1 ] || [ -z "$AI_DLC_ERA_TOKEN" ] || [ -z "${AI_DLC_ERA_RESTART:-}" ] || printf '%s %s\n' "$AI_DLC_ERA_RESTART" "$PASS" >> "$SD_DIR/.era" || refuse "cannot write the restart marker into $SD_DIR"
    fi
    cd "$SD_DIR" 2>/dev/null || refuse "cannot resolve $SD_DIR"
    pwd -P
    exit 0 ;;

  --map)
    shift
    DOC=""; REF=""
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --scope-ref) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "--scope-ref needs a value"; REF="$2"; shift 2 ;;
        --*) refuse "unknown flag $1" ;;
        *) [ -z "$DOC" ] || refuse "usage: --map <doc> [--scope-ref <sha>]"; DOC="$1"; shift ;;
      esac
    done
    [ -n "$DOC" ] || refuse "usage: --map <doc> [--scope-ref <sha>]"
    [ -f "$DOC" ] || refuse "no document at $DOC"
    [ -r "$DOC" ] || refuse "cannot read $DOC"
    if [ -z "$REF" ]; then
      MRC=0; map_of "$DOC" || MRC=$?
      exit "$MRC"
    fi
    scoped_map "$DOC" "$REF"
    [ -n "$M" ] && printf '%s\n' "$M"
    exit "$MRC" ;;

  --part-sha)
    shift
    PS_ROOT=""; DOC=""; EXPECT=""; SHA=""; PS_RUNS=""; PS_REF=""
    if [ "${1:-}" = "--rows" ]; then
      [ "$#" -eq 2 ] || { [ "$#" -eq 4 ] && [ "$3" = "--scope-ref" ] && [ -n "$4" ]; } && [ -d "$2" ] \
        || refuse "usage: --part-sha <doc> [--expect-sha <sha256>] | --part-sha --rows <root> [--scope-ref <sha>]"
      PS_ROOT="$2"; PS_ROWS="$(cat)"; [ "$#" -eq 4 ] && PS_REF="$4"
      # The subject's runs: each sectioned file's SCOPED map at the base, its local run ordinals joined to
      # the global rows by (file, first, last). A run any member of which joins no row is not in this map.
      if [ -n "$PS_REF" ]; then
        PS_RF="$(mktemp "${TMPDIR:-/tmp}/partition-document.rows.XXXXXX")" || refuse "mktemp failed"
        # Every refusal below exits; the EXIT trap removes the rows file and the scope files either way.
        trap 'scope_cleanup; rm -f "$PS_RF"' EXIT
        printf '%s\n' "$PS_ROWS" > "$PS_RF" || refuse "cannot stage the rows"
        # One file per LINE (a path may hold a blank or a glob character), read on fd 3 so nothing in
        # the body can consume the list. The list is captured first so an awk failure refuses; an empty
        # list is one empty line, which the body's `[ -n "$f" ] || continue` skips.
        ps_files="$(awk -F'\t' 'NF >= 4 && !s[$2]++ { print $2 }' "$PS_RF")" || refuse "cannot list the subject files"
        while IFS= read -r f <&3; do
          [ -n "$f" ] || continue
          p="$f"; case "$f" in /*) ;; *) p="$PS_ROOT/$f" ;; esac
          [ -f "$p" ] || refuse "row file $p does not exist"
          PD_RUNS=1 scoped_map "$p" "$PS_REF"; scope_cleanup
          # 3 is SERIAL (a whole-file part, no run). Anything else but 0 is a map that did not run; its
          # runs are unknown, so the answer is a refusal, never a silently narrower record.
          [ "$MRC" -ne 3 ] || continue
          [ "$MRC" -eq 0 ] || refuse "the scoped map of $p at $PS_REF failed (rc=$MRC); its cut-table runs are unknown"
          PS_RUNS="$PS_RUNS$(printf '%s\n' "$M" | awk -F'\t' -v f="$f" -v rf="$PS_RF" '
            BEGIN { while ((getline l < rf) > 0) { split(l, c, "\t"); if (c[2] == f) G[c[3] + 0, c[4] + 0] = c[1] + 0 } }
            $1 == "run" { m = split($2, q, ","); out = ""; ok = 1
              for (i = 1; i <= m; i++) { if (!((L1[q[i] + 0], L2[q[i] + 0]) in G)) { ok = 0; break } out = out (i > 1 ? "," : "") G[L1[q[i] + 0], L2[q[i] + 0]] }
              if (ok) print "run:" out; next }
            { L1[$1 + 0] = $2 + 0; L2[$1 + 0] = $3 + 0 }')
"
        done 3<<< "$ps_files"
        rm -f "$PS_RF"
      fi
    else
      while [ "$#" -gt 0 ]; do
        case "$1" in
          --expect-sha) [ "$#" -ge 2 ] || refuse "--expect-sha needs a value"; EXPECT="$2"; shift 2 ;;
          --*) refuse "unknown flag $1" ;;
          *) [ -z "$DOC" ] || refuse "usage: --part-sha <doc> [--expect-sha <sha256>]"; DOC="$1"; shift ;;
        esac
      done
      [ -n "$DOC" ] || refuse "usage: --part-sha <doc> [--expect-sha <sha256>]"
      [ -f "$DOC" ] || refuse "no document at $DOC"
      SHA="$(sha_of "$DOC")"
      [ -n "$SHA" ] || refuse "cannot hash $DOC"
      [ -z "$EXPECT" ] || [ "$EXPECT" = "$SHA" ] || refuse "$DOC is not the expected bytes: sha256 $SHA, expected $EXPECT"
      M="$(PD_RUNS=1 map_of "$DOC")"; rc=$?
      if [ "$rc" -eq 3 ]; then printf '%s\n' "$M"; exit 3; fi
      [ "$rc" -eq 0 ] && [ -n "$M" ] || refuse "the partition of $DOC failed (awk rc=$rc)"
      PS_ROWS="$(printf '%s\n' "$M" | awk -F'\t' -v d="$DOC" '$1 != "run" { print $1 "\t" d "\t" $2 "\t" $3 }')"
      PS_RUNS="$(printf '%s\n' "$M" | awk -F'\t' '$1 == "run" { print "run:" $2 }')
"
    fi
    PS_T="$(mktemp "${TMPDIR:-/tmp}/partition-document.part.XXXXXX")" || refuse "mktemp failed"
    TAB="$(printf '\t')"; PS_OUT=""
    while IFS="$TAB" read -r o f a z _r; do
      [ -n "$o$f$a$z" ] || continue
      case "$o" in ""|*[!0-9]*) rm -f "$PS_T"; refuse "row ordinal '$o' is not a number" ;; esac
      case "$a$z" in *[!0-9]*) rm -f "$PS_T"; refuse "row $o: lines '$a'-'$z' are not numbers" ;; esac
      [ -n "$a" ] && [ -n "$z" ] && [ "$a" -ge 1 ] && [ "$z" -ge "$((a - 1))" ] || { rm -f "$PS_T"; refuse "row $o: lines '$a'-'$z' are not a range"; }
      p="$f"
      if [ -n "$PS_ROOT" ]; then case "$f" in /*) ;; *) p="$PS_ROOT/$f" ;; esac; fi
      [ -f "$p" ] || { rm -f "$PS_T"; refuse "row $o: no file at $p"; }
      tail -n "+$a" "$p" | head -n "$((z - a + 1))" > "$PS_T" || { rm -f "$PS_T"; refuse "cannot slice lines $a-$z of $p"; }
      s="$(sha_of "$PS_T")"
      [ -n "$s" ] || { rm -f "$PS_T"; refuse "cannot hash lines $a-$z of $p"; }
      PS_OUT="$PS_OUT$o=$s
"
    done <<EOF
$PS_ROWS
EOF
    rm -f "$PS_T"
    [ -n "$PS_OUT" ] || refuse "no part to hash"
    if [ -n "$DOC" ] && [ "$(sha_of "$DOC")" != "$SHA" ]; then refuse "$DOC moved while its parts were hashed"; fi
    printf '%s' "$PS_OUT"
    printf '%s\n' "$PS_RUNS" | awk 'NF'
    exit 0 ;;

  --split)
    shift
    DOC=""; DIR=""; EXPECT=""; REF=""
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --expect-sha) [ "$#" -ge 2 ] || refuse "--expect-sha needs a value"; EXPECT="$2"; shift 2 ;;
        --scope-ref) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "--scope-ref needs a value"; REF="$2"; shift 2 ;;
        --*) refuse "unknown flag $1" ;;
        *) if [ -z "$DOC" ]; then DOC="$1"; elif [ -z "$DIR" ]; then DIR="$1"; else refuse "unexpected argument $1"; fi; shift ;;
      esac
    done
    [ -n "$DOC" ] && [ -n "$DIR" ] || refuse "usage: --split <doc> <dir> [--expect-sha <sha256>] [--scope-ref <sha>]"
    [ -f "$DOC" ] || refuse "no document at $DOC"
    ABS="$(abs_path "$DOC")" || refuse "cannot resolve the directory of $DOC"
    SHA="$(sha_of "$DOC")"
    [ -n "$SHA" ] || refuse "cannot hash $DOC"
    if [ -n "$EXPECT" ] && [ "$EXPECT" != "$SHA" ]; then
      refuse "$ABS is not the reviewed bytes: sha256 $SHA, expected $EXPECT"
    fi
    [ -e "$DIR/sections" ] && refuse "$DIR/sections already exists; a split never overwrites"
    if [ -z "$REF" ]; then
      M="$(map_of "$DOC")"; rc=$?
    else
      scoped_map "$DOC" "$REF"; rc=$MRC
      [ "$rc" -ne 0 ] || [ -n "$M" ] || refuse "nothing in $ABS differs from $SCOPE_SHA; there is no part to split"
    fi
    if [ "$rc" -eq 3 ]; then printf '%s\n' "$M"; exit 3; fi
    [ "$rc" -eq 0 ] && [ -n "$M" ] || refuse "the partition of $ABS failed (awk rc=$rc)"
    # The rows in line order: every part, and (scoped) a `gap` row for each range between them.
    # Unscoped the parts tile the document, so no gap row is written and ROWS is the map.
    NL="$(awk 'END { print NR }' "$DOC")"
    ROWS="$(printf '%s\n' "$M" | awk -F'\t' -v L="$NL" '
      { if ($2 > nx) print "gap\t" nx "\t" ($2 - 1); print "part\t" $0; nx = $3 + 1 }
      BEGIN { nx = 1 }
      END { if (nx <= L) print "gap\t" nx "\t" L }')"
    mkdir -p "$DIR/sections" || refuse "cannot create $DIR/sections"
    SEC="$(cd "$DIR/sections" && pwd -P)" || refuse "cannot resolve $DIR/sections"
    # THE PRE-REPAIR COPY. `sections/.before` is the document as split, kept through --assemble
    # (step 6 removes only `<ordinal>.md`) so serial-remediation-worklist.sh can diff it against
    # the assembled bytes. A dotfile, so step 2's foreign-entry glob and every `*.md` walk skip it.
    # Written first, so a failed copy refuses before any section or manifest exists.
    cp -p "$DOC" "$SEC/.before" || { rmdir "$SEC" 2>/dev/null; refuse "cannot keep the pre-repair copy $SEC/.before"; }
    V="$SEC/.verify.$$"
    : > "$V" || refuse "cannot stage the split check in $SEC"
    G="$SEC/.gap.$$"
    TAB="$(printf '\t')"
    MROWS="$SEC/.rows.$$"
    : > "$MROWS" || { rm -f "$V"; refuse "cannot stage the manifest rows in $SEC"; }
    while IFS="$TAB" read -r kind f1 f2 f3 f4; do
      if [ "$kind" = "gap" ]; then
        tail -n "+$f1" "$DOC" | head -n "$((f2 - f1 + 1))" > "$G" \
          || { rm -f "$V" "$G" "$MROWS"; refuse "cannot stage gap lines $f1-$f2"; }
        cat "$G" >> "$V" || { rm -f "$V" "$G" "$MROWS"; refuse "cannot stage the split check"; }
        printf 'gap\t%s\t%s\t%s\n' "$f1" "$f2" "$(sha_of "$G")" >> "$MROWS" \
          || { rm -f "$V" "$G" "$MROWS"; refuse "cannot stage the manifest rows"; }
        continue
      fi
      tail -n "+$f2" "$DOC" | head -n "$((f3 - f2 + 1))" > "$SEC/$f1.md" \
        || { rm -f "$V" "$G" "$MROWS"; refuse "cannot write section $f1 into $SEC"; }
      cat "$SEC/$f1.md" >> "$V" || { rm -f "$V" "$G" "$MROWS"; refuse "cannot stage the split check"; }
      printf 'part\t%s\t%s\t%s\t%s\n' "$f1" "$f2" "$f3" "$f4" >> "$MROWS" \
        || { rm -f "$V" "$G" "$MROWS"; refuse "cannot stage the manifest rows"; }
    done <<EOF
$ROWS
EOF
    rm -f "$G"
    if [ "$(sha_of "$V")" != "$SHA" ]; then
      rm -f "$V" "$MROWS" "$SEC/.before"
      while IFS="$TAB" read -r o a z h; do rm -f "$SEC/$o.md"; done <<EOF
$M
EOF
      rmdir "$SEC" 2>/dev/null
      refuse "the sections of $ABS do not concatenate to its bytes (sha256 $SHA); the document moved during the split or the slicer is wrong -- nothing kept"
    fi
    rm -f "$V"
    { printf 'document\t%s\n' "$ABS"; printf 'sha256\t%s\n' "$SHA"
      cat "$MROWS"; } > "$SEC/.manifest" \
      || { rm -f "$MROWS"; refuse "cannot write $SEC/.manifest"; }
    rm -f "$MROWS"
    printf 'SPLIT: %s parts of %s into %s\n' "$(printf '%s\n' "$M" | grep -c .)" "$ABS" "$SEC"
    exit 0 ;;

  --reassemble)
    # THE SECOND ASSEMBLY of a join that kept its section copies (`--assemble <dir> --keep`): serial lanes
    # edit `sections/<ordinal>.md`, section-local, and this writes them over the document once, then rewrites
    # the `assembled` row. ORDER OF EFFECTS: the document, the manifest, the copies. A run that
    # died between two of them is finished by the next:
    #   (a) `reassembled_from` present and the document at the `assembled` sha: only copies can be left. Each is
    #       deleted when it is still at its `copy` row; any other is a late edit, so it is kept and refused.
    #   (b) the document already holds the bytes the copies make: the manifest was not written. Finish.
    #   (c) otherwise the document must still be the bytes the first assembly wrote; a foreign write refuses.
    [ "$#" -eq 2 ] || refuse "usage: --reassemble <dir>"
    DIR="$2"; MF="$DIR/sections/.manifest"
    [ -f "$MF" ] || refuse "no manifest at $MF"
    DOC="$(manifest_field "$MF" document)"; DONE="$(manifest_field "$MF" assembled)"
    [ -n "$DOC" ] && [ -f "$DOC" ] || refuse "the document the manifest names is gone"
    [ -n "$DONE" ] || refuse "$MF has no assembled row; --reassemble follows an --assemble --keep"
    TAB="$(printf '\t')"
    NL=$'\n'
    RFROM=""
    while IFS="$TAB" read -r kind f1 f2; do [ "$kind" != reassembled_from ] || RFROM="$f1"; done < "$MF"
    NOW="$(sha_of "$DOC")"
    ORDS="$(awk -F'\t' '$1 == "part" { print $2 }' "$MF")"
    [ -n "$ORDS" ] || refuse "$MF lists no part"
    HAVE=""; MISS=""
    for o in $ORDS; do
      if [ -f "$DIR/sections/$o.md" ]; then HAVE="$HAVE $o"; else MISS="${MISS:-$o}"; fi
    done
    T="$(dirname "$DOC")/.$(basename "$DOC").reassemble.$$"
    # restage: the manifest's rows into T, a part from its copy, a gap from `.before`.
    restage() {
      : > "$T" || return 1
      while IFS="$TAB" read -r kind f1 f2 f3; do
        case "$kind" in
          part) cat "$DIR/sections/$f1.md" >> "$T" 2>/dev/null || { RS_AT="section $f1"; return 1; } ;;
          gap) tail -n "+$f1" "$DIR/sections/.before" | head -n "$((f2 - f1 + 1))" >> "$T" || { RS_AT="gap lines $f1-$f2"; return 1; } ;;
        esac
      done < "$MF"
    }
    # copy_rows <ordinal>...: CROWS = one `copy` row per named section copy, by its bytes now, from one hash process.
    # Status 1 when any copy could not be hashed.
    copy_rows() {
      local o h out; local -a cr_f
      CROWS=""; cr_f=()
      for o in "$@"; do cr_f+=("$DIR/sections/$o.md"); done
      if command -v shasum >/dev/null 2>&1; then out="$(shasum -a 256 "${cr_f[@]}" 2>/dev/null)" || return 1
      else out="$(sha256sum "${cr_f[@]}" 2>/dev/null)" || return 1; fi
      while IFS=' ' read -r h _; do
        [ "$#" -gt 0 ] && [ -n "$h" ] || return 1
        CROWS="${CROWS}copy$TAB$1$TAB${h#\\}$NL"; shift
      done <<CR_OUT
$out
CR_OUT
      [ "$#" -eq 0 ]
    }
    # drop_copies <sha the document holds> <ordinal>...: delete each copy still at its `copy` row; keep and refuse the rest.
    drop_copies() {
      local at="$1" o h rows stay=""; local -a dc_f
      shift; dc_f=(); rows="$NL$(grep '^copy	' "$MF")$NL"
      copy_rows "$@" || refuse "cannot hash the section copies left in $DIR/sections; nothing deleted, run --reassemble again"
      while IFS="$TAB" read -r _ o h; do
        [ -n "$o" ] || continue
        case "$rows" in
          *"${NL}copy$TAB$o$TAB$h$NL"*) dc_f+=("$DIR/sections/$o.md") ;;
          *) stay="$stay $o.md" ;;
        esac
      done <<DC_ROWS
$CROWS
DC_ROWS
      [ "${#dc_f[@]}" -eq 0 ] || rm -f "${dc_f[@]}"
      [ -z "$stay" ] || refuse "$DOC is reassembled (sha256 $at), and these copies in $DIR/sections were written after their bytes were read for it:$stay. They are kept, and their late edits may not be in $DOC. Move them out of $DIR/sections and keep them, run the same command again, then make their edits in $DOC after the lane join has written its record"
    }
    RS_AT="$T"
    if [ -n "$RFROM" ] && [ "$NOW" = "$DONE" ]; then
      if [ -n "$HAVE" ]; then
        # shellcheck disable=SC2086
        drop_copies "$DONE" $HAVE
      fi
      printf 'UNCHANGED: %s sha256=%s from=%s\n' "$DOC" "$DONE" "$RFROM"
      exit 0
    fi
    MOVED="$DOC is no longer the bytes the first assembly wrote (sha256 $DONE); something wrote it while the lanes edited"
    if [ -n "$MISS" ]; then
      [ "$NOW" = "$DONE" ] || refuse "$MOVED"
      refuse "kept section $MISS is missing from $DIR/sections; --assemble was not run with --keep"
    fi
    [ -f "$DIR/sections/.before" ] || refuse "no $DIR/sections/.before to read the out-of-scope ranges from"
    LAST="$(printf '%s\n' "$ORDS" | tail -n 1)"
    for o in $ORDS; do
      [ "$o" = "$LAST" ] && continue
      [ -s "$DIR/sections/$o.md" ] || continue
      [ "$(tail -c 1 "$DIR/sections/$o.md" | wc -l | tr -d ' ')" -eq 1 ] || refuse "section $o does not end in a newline; it would glue onto the heading of the next section"
    done
    # Hashed BEFORE the staging read: a copy written at any point after this differs from its row and is kept.
    # shellcheck disable=SC2086
    copy_rows $ORDS || refuse "cannot hash the section copies in $DIR/sections; nothing written"
    STAGED="$CROWS"
    restage || { rm -f "$T"; refuse "cannot stage $RS_AT"; }
    if [ "$NOW" != "$DONE" ]; then
      cmp -s "$T" "$DOC" || { rm -f "$T"; refuse "$MOVED"; }
    else
      [ "$(sha_of "$DOC")" = "$DONE" ] || { rm -f "$T"; refuse "$DOC moved while it was being reassembled; nothing written"; }
      cp -p "$DOC" "$T.m" && cat "$T" > "$T.m" && mv "$T.m" "$DOC" || { rm -f "$T" "$T.m"; refuse "cannot write $DOC"; }
    fi
    rm -f "$T"
    NEW="$(sha_of "$DOC")"
    [ -n "$NEW" ] || refuse "$DOC was written but cannot be hashed; run --reassemble again"
    { grep -vE '^(assembled|reassembled_from|copy)	' "$MF" && printf '%sreassembled_from\t%s\nassembled\t%s\n' "$STAGED" "$DONE" "$NEW"; } > "$MF.$$" && mv "$MF.$$" "$MF" || refuse "$DOC was written but $MF could not record it (sha256 $NEW)"
    # shellcheck disable=SC2086
    drop_copies "$NEW" $ORDS
    printf 'REASSEMBLED: %s sha256=%s from=%s\n' "$DOC" "$NEW" "$DONE"
    exit 0 ;;

  --assemble)
    KEEP=0
    if [ "$#" -eq 3 ] && [ "$3" = "--keep" ]; then KEEP=1; set -- "$1" "$2"; fi
    [ "$#" -eq 2 ] || refuse "usage: --assemble <dir> [--keep]"
    DIR="$2"; MF="$DIR/sections/.manifest"
    [ -f "$MF" ] || refuse "no manifest at $MF"
    DOC="$(manifest_field "$MF" document)"
    SHA="$(manifest_field "$MF" sha256)"
    DONE="$(manifest_field "$MF" assembled)"
    [ -n "$DOC" ] && [ -n "$SHA" ] || refuse "$MF carries no document or sha256 line"
    case "$DOC" in /*) ;; *) refuse "$MF names a relative document path ($DOC)" ;; esac
    [ -f "$DOC" ] || refuse "the document $DOC is gone"
    NOW="$(sha_of "$DOC")"
    if [ -n "$DONE" ]; then
      [ "$NOW" = "$DONE" ] && { printf 'UNCHANGED: %s sha256=%s\n' "$DOC" "$NOW"; exit 0; }
      refuse "$DOC was already assembled (sha256 $DONE) and has moved since (sha256 $NOW); its sections are gone"
    fi
    # Gap rows (a --scope-ref split): each out-of-scope range must still be the bytes it was split
    # from. This runs BEFORE the whole-document check and names the range; the whole-document check
    # below would also refuse a moved gap, so this one buys the diagnosis, not a further refusal.
    TAB="$(printf '\t')"
    GT="$(dirname "$DOC")/.$(basename "$DOC").gap.$$"
    while IFS="$TAB" read -r kind ga gz gs; do
      [ "$kind" = "gap" ] || continue
      tail -n "+$ga" "$DOC" | head -n "$((gz - ga + 1))" > "$GT" || { rm -f "$GT"; refuse "cannot stage gap lines $ga-$gz"; }
      [ "$(sha_of "$GT")" = "$gs" ] || { rm -f "$GT"; refuse "gap lines $ga-$gz of $DOC moved since the split (sha256 $gs); an out-of-scope range was written while the sections were out"; }
    done < "$MF"
    rm -f "$GT"
    [ "$NOW" = "$SHA" ] || refuse "$DOC is no longer the bytes it was split from (sha256 $SHA, now $NOW); something wrote it in place while the sections were out"
    ORDS="$(awk -F'\t' '$1 == "part" { print $2 }' "$MF")"
    [ -n "$ORDS" ] || refuse "$MF lists no part"
    for f in "$DIR/sections"/*; do
      [ -e "$f" ] || continue
      b="$(basename "$f")"
      o="${b%.md}"
      if [ "$b" != "$o.md" ] || ! grep -qxF -- "$o" <<<"$ORDS" || [ ! -f "$f" ]; then
        refuse "$f is not a section of $MF"
      fi
    done
    LAST="$(printf '%s\n' "$ORDS" | tail -n 1)"
    for o in $ORDS; do
      [ -f "$DIR/sections/$o.md" ] || refuse "section $o is missing from $DIR/sections"
    done
    for o in $ORDS; do
      [ "$o" = "$LAST" ] && continue
      f="$DIR/sections/$o.md"
      [ -s "$f" ] || continue
      [ "$(tail -c 1 "$f" | wc -l | tr -d ' ')" -eq 1 ] \
        || refuse "section $o does not end in a newline; it would glue onto the heading of the next section"
    done
    T="$(dirname "$DOC")/.$(basename "$DOC").assemble.$$"
    cp -p "$DOC" "$T" || refuse "cannot stage $T"
    : > "$T" || { rm -f "$T"; refuse "cannot stage $T"; }
    # Manifest rows in line order: a part is its section file, a gap is its range of the document.
    while IFS="$TAB" read -r kind f1 f2 f3; do
      case "$kind" in
        part) cat "$DIR/sections/$f1.md" >> "$T" || { rm -f "$T"; refuse "cannot stage section $f1"; } ;;
        gap) tail -n "+$f1" "$DOC" | head -n "$((f2 - f1 + 1))" >> "$T" || { rm -f "$T"; refuse "cannot stage gap lines $f1-$f2"; } ;;
      esac
    done < "$MF"
    [ "$(sha_of "$DOC")" = "$SHA" ] || { rm -f "$T"; refuse "$DOC moved while it was being assembled; nothing written"; }
    mv "$T" "$DOC" || { rm -f "$T"; refuse "cannot write $DOC"; }
    NEW="$(sha_of "$DOC")"
    printf 'assembled\t%s\n' "$NEW" >> "$MF" || refuse "$DOC was written but $MF could not record it (sha256 $NEW)"
    if [ "$KEEP" -eq 0 ]; then for o in $ORDS; do rm -f "$DIR/sections/$o.md"; done; fi
    printf 'ASSEMBLED: %s sha256=%s\n' "$DOC" "$NEW"
    exit 0 ;;

  *) refuse "usage: partition-document.sh --map <doc> [--scope-ref <sha>] | --split <doc> <dir> [--expect-sha <sha256>] [--scope-ref <sha>] | --assemble <dir> | --part-sha <doc> [--expect-sha <sha256>] | --part-sha --rows <root> [--scope-ref <sha>] | --shard-dir [--existing] <artifact path> <pass> [--sprint <N>]" ;;
esac
}
# The program runs only when executed; sourced (a fixture asking a decision in process), it defines
# the functions above and pdoc_main, and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
pdoc_main "$@"
