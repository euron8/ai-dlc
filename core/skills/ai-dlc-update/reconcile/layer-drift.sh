#!/usr/bin/env bash
# ai-dlc-update — layer-drift detection for the Rule 27 consumer layers.
#
# Mechanizes what was previously PROSE ONLY. `SKILL.md`'s "Layered consumers"
# section told the agent to check, per override, whether upstream changed the
# core rule it shadows. Nothing implemented it: `preclassify.sh` never referenced
# `extensions`/`overrides`/`base_sha`/`shadows`/`hooks`. So the check depended on
# an agent remembering to run `git diff` twelve times, and in practice it never
# ran. A real consumer accumulated 5 overrides whose `base_sha` pointed at the
# CONSUMER's own repo (so any diff would have died on `fatal: bad revision`), and
# two shipped upstream changes were silently discarded by a stale override.
#
# Self-contained per the skill's HARD CONSTRAINT: shells to git, reads only layer
# FRONTMATTER and markdown headings. It classifies text; it never interprets a
# pipeline rule.
#
# Usage: layer-drift.sh <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#   dist-repo      path to the distribution git checkout (source of core/)
#   base-sha       the `commit` field from the consumer's .ai-dlc-version stamp
#   theirs-ref     target upstream ref (e.g. main, HEAD, a tag)
#   consumer-root  the consumer project root (contains .claude/)
#
# Output: TSV to stdout — STATUS<TAB>ENTRY<TAB>TARGET<TAB>DETAIL
# Exit:   0 whenever every row was written (a classifier, not a gate). The CALLER decides;
#         statuses prefixed HARD- must block `apply` until the operator adjudicates.
#         Non-zero only when it REFUSED -- usage (2), an input it could not read (1, with
#         the reason on stderr), or a row it could not WRITE (2, with a line carrying
#         `layer-drift: REFUSED` on stderr; see ld_finish) -- never as a finding. A lost
#         row is a refusal and not a short clean sheet, because the row lost is as likely
#         to be the HARD- one as any other.
#
# Statuses
#   HARD-OVERRIDE-BASE-CONSUMER-SHA  base_sha resolves in the CONSUMER repo, so it
#                                    is the wrong repo's sha; drift undecidable
#   HARD-OVERRIDE-BASE-UNRESOLVABLE  base_sha resolves in neither repo
#   HARD-OVERRIDE-DRIFT-SECTION      shadowed section's text changed base..theirs, so
#                                    the override is now shadowing a rule that NO LONGER
#                                    EXISTS upstream. BLOCKS `apply` until adjudicated:
#                                    re-adopt the new clause into the override and
#                                    re-stamp base_sha, or confirm the old text still
#                                    applies and re-stamp anyway. Either way, LOOK.
#                                    Was advisory until v0.52.0, and that is precisely
#                                    how a core fix could land while the consumer went
#                                    on running the rule it replaced -- the lead reads
#                                    the OVERRIDE, not core. Distinct from
#                                    EXTENSION-CHECK-NUMBER-COLLISION below, which is
#                                    cosmetic, consumer-fixable, and must NOT block:
#                                    this one changes the RULES THE LEAD OBEYS.
#   OVERRIDE-DELEGATES-INTO-SHADOW   the override's BODY names a construct defined in a
#                                    heading INSIDE a section it shadows. Precedence is
#                                    overrides > extensions > core, so at load time the
#                                    override replaces that section -- including the
#                                    construct it is pointing the lead at. It reads as a
#                                    correct single-source delegation and behaves as a
#                                    dropped one. Every OTHER status here asks whether
#                                    UPSTREAM moved; this asks whether the override can
#                                    reach its own target, which is true or false today
#                                    and independent of any pull. Report-only: the
#                                    delegation is sometimes deliberate (the lead may be
#                                    expected to open core), so this must not block, but
#                                    it must be VISIBLE -- the reference consumer carried
#                                    two of these while every mechanical check reported
#                                    green, and the mechanism they broke is the one by
#                                    which any future change to the delegated-to construct
#                                    silently fails to arrive.
#   OVERRIDE-ASSERTS-SHADOW-SURVIVES the override's BODY asserts that the section it
#                                    shadows is UNCHANGED and still governs. The sibling of
#                                    OVERRIDE-DELEGATES-INTO-SHADOW and the same mechanism:
#                                    precedence replaces the whole section at load time, so
#                                    a body that replaces one paragraph of a three-paragraph
#                                    section and says the other two still govern is stating
#                                    something FALSE ABOUT ITS OWN EFFECT. The delegation
#                                    case points the lead at text that is gone; this one
#                                    tells the lead the text is still there. Both read as
#                                    careful authorship, which is why neither is visible.
#   OVERRIDE-BODY-UNCLAIMED        a section in the override's BODY that NO `shadows:` anchor
#                                    claims. The body is sliced PER ANCHOR (readopt-override.sh
#                                    slices it with span_of), so a section no anchor names is
#                                    applied by nothing -- it sits in the file, reads as live
#                                    consumer machinery, and reaches no lead. The state is
#                                    reached by REMOVING an anchor from `shadows:` and leaving
#                                    the body, which is exactly what LC-O15's narrowing remedy
#                                    instructs for a multi-anchor entry. Every other body-side
#                                    question here asks whether the body describes its own
#                                    effect truthfully; this asks whether the body is REACHED
#                                    at all. Report-only: the section may be deliberate dead
#                                    prose, and only the author knows.
#                                    Report-only, and independent of any pull: true or false
#                                    today, like its sibling.
#   OVERRIDE-SHADOWS-POINTER-STUB    a section the override shadows is, at theirs, a load-pointer
#                                    stub: it carries the `READ AND FOLLOW rule-bodies/rule-N.md`
#                                    sentence (lib.sh rule_body_pointers, invariant I130's
#                                    grammar) naming another file as the binding text. The entry
#                                    replaces the stub only; the binding file carries none of the
#                                    consumer's change, and a three-way merge against the stub
#                                    re-adopts the pointer, not the rule. Independent of any pull:
#                                    true or false at theirs. Report-only (LC-O17): its remedy
#                                    rests on a load-time question the code does not decide.
#   OVERRIDE-LOOSE-ANCHOR            a `shadows:` anchor resolves only by the REVERSE arm of
#                                    the containment match — the anchor CONTAINS the heading —
#                                    so it declares something finer than a heading and quietly
#                                    resolves to the WHOLE section instead. E7 errors on this
#                                    at authoring time; that validator is consumer-run and
#                                    SKIPPABLE and the pull is not, which is the whole reason
#                                    this exists. Report-only: resolution is unchanged and the
#                                    entry renders, so what is wrong is the operator's belief
#                                    about its extent, not the pull.
#   OVERRIDE-DOUBLE-SHADOW           two entries declare the same (file, normalised anchor).
#                                    Each is well-formed alone; only the PAIR is the finding,
#                                    which is why it is computed across entries after the
#                                    loop. Precedence resolves the overlap silently, so which
#                                    body governs is an ordering accident no entry declares,
#                                    and every commit touching the span invalidates BOTH
#                                    stamps. Report-only: the one live instance is deliberate
#                                    and says so in prose, and an ERROR would fire on a case
#                                    the consumer already reasoned about in writing.
#   OVERRIDE-DRIFT-FILE              anchor is not a locatable heading AND the file
#                                    changed -> cannot prove the section is safe;
#                                    surface for re-confirmation (never skip)
#   OVERRIDE-ANCHOR-UNRESOLVED       anchor not found in theirs (upstream restructured)
#   OVERRIDE-OK                      shadowed section unchanged
#   EXTENSION-HOOK-MISSING           hooks: target absent in theirs
#   EXTENSION-FIXTURE-UNBOUND        an entry declares `fixtures:` naming a directory this
#                                    consumer does not have. That binding is what puts a
#                                    consumer check's fixture into core H1's DERIVED set, so
#                                    a dangling one makes H1 report coverage it does not have
#                                    — the same shape as the hand-typed enumeration H1 deleted.
#                                    Level-triggered: a state of the tree, not an event.
#                                    A value with a `..` component or a leading `/` is this
#                                    row too, naming the escape, and is never tested on disk.
#   EXTENSION-RETIRE-CANDIDATE       theirs' core file NEWLY defines a section this
#                                    extension also defines, matched by TITLE (at the
#                                    same number or a different one) -> upstream
#                                    absorbed it this pull; the consumer copy is now
#                                    a duplicate. THE absorption-retirement signal.
#   EXTENSION-RESTATES-CORE          same, but core already had it AT BASE. The
#                                    consumer has been carrying a duplicate of a core
#                                    section for some number of releases and was never
#                                    told, because the old detector only fired on the
#                                    single pull that landed the absorption. Rule 27(c)
#                                    forbids restating core: retire it, or refile as an
#                                    override with a base_sha if it hardens core.
#   EXTENSION-TITLE-MATCHES-CORE     the two above join on a NUMBER, and 27 of the
#                                    reference consumer's 38 entries have none — every
#                                    role entry, every SKILL entry — so the absorption
#                                    pass was skipped for them entirely. This is the same
#                                    question asked of prose headings, and it is WEAKER on
#                                    purpose: a numbered anchor is an identity claim, a
#                                    prose heading is not, so a match here may be a
#                                    duplicate OR an entry naming the section it augments.
#                                    It reports the match and prescribes no delete. Two
#                                    exclusions, both derived: headings shared by two or
#                                    more core rulebook files (a document skeleton, not a
#                                    section), and headings that open with an anchor the
#                                    numbered arm already owns. Tagged NEW-THIS-PULL /
#                                    PRE-EXISTING.
#   EXTENSION-CHECK-NUMBER-COLLISION theirs' core file defines this extension's check
#                                    NUMBER with a DIFFERENT title -> one integer now
#                                    names two unrelated checks in the merged document,
#                                    so the bare "Check N" the lead commits to the gate
#                                    log has no referent. The exact complement of the
#                                    absorption signal. Report-only: a collision is
#                                    decidable and consumer-fixable, so it must not
#                                    block a pull (a consumer must never be unable to
#                                    take a security fix because its own catalog needs
#                                    relabelling). Tagged NEW-THIS-PULL / PRE-EXISTING.
#   EXTENSION-HOOK-DRIFT             hooked core file changed base..theirs, and the
#                                    entry declares no `extends:` anchor -> its drift
#                                    subject is the whole FILE. 1421 (entry, commit)
#                                    events on the reference consumer against 133 at
#                                    anchor grain; the other 91% is the cost of not
#                                    declaring one.
#   EXTENSION-ANCHOR-DRIFT           the entry DOES declare `extends:`, and that span
#                                    changed base..theirs. The same re-read duty,
#                                    narrowed to the section the entry named.
#   EXTENSION-ANCHOR-MISSING         `extends:` resolves to no heading at theirs ->
#                                    upstream renamed or absorbed the section away.
#                                    LOUD and deliberately not folded into -OK: a
#                                    span that resolves to nothing compares empty
#                                    against empty, so the natural failure of the
#                                    narrowing is silence on a real change.
#   EXTENSION-NO-HEADINGS            the entry's body carries NO markdown heading, so
#                                    BOTH absorption joins harvest empty from it and
#                                    neither can ever report it as absorbed. Its only
#                                    other row is EXTENSION-OK, which the report
#                                    filters — so the entry's unreachability has been
#                                    reading as a clean check. Not a finding about
#                                    content; a statement that nothing looked.
#   EXTENSION-OK                     hooked core file unchanged, OR it changed and the
#                                    declared `extends:` span did not

ld_main() {
set -uo pipefail
# GLOBBING OFF FOR THE WHOLE RUN. An unquoted expansion here word-splits on purpose (a `fixtures:`
# list, the manifest's rulebook globs) and must never be pathname-expanded against the caller's
# cwd, which is not a render input: `fixtures: x*` once tested whatever the cwd matched.
set -f

# EVERY CONSUMER READ GOES THROUGH consumer-read.sh (its header owns the contract), so a path with a
# `..` component or a leading `/` is refused, never read. Sourced before the first consumer path
# is resolved, which is the argument parse below.
# `${0%/*}`, not `dirname`: no fork. A slashless `$0` (`bash x.sh` from this directory) is `.` and
# `/x.sh` is `/`, which is what `dirname` answered.
case "${BASH_SOURCE[0]}" in */*) SELF="${BASH_SOURCE[0]%/*}"; SELF="${SELF:-/}" ;; *) SELF=. ;; esac
SELF="$(cd "$SELF" && pwd)"
. "$SELF/consumer-read.sh" || { echo "layer-drift: cannot source $SELF/consumer-read.sh" >&2; exit 2; }

# MODES
#   layer-drift.sh <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#       classify. The only mode a pull runs.
#   layer-drift.sh --adjudicated-codes <dist-repo> <theirs-ref>
#       print, one per line, the clause CODES this script will hold to the layer conformance
#       adjudication — derived from layer-contract.yaml at <theirs-ref> by the same grammar the
#       classifier uses, because it IS that grammar and not a copy of it. Exists so I58 can join
#       the reader against the declaration by RUNNING the reader: a restated extraction in the
#       invariant would agree with itself while the shipped one had gone inert. Exit 0 with no
#       output is a legitimate answer (no clause sits at that level).
#   layer-drift.sh --list-adjudications <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#       print every KEYED subject this run can see — entry, target, `subject_digest`, the
#       verdict recorded against that digest if there is one, and the `clause` id the firing
#       status maps to in layer-contract.yaml at <theirs-ref> — and emit no classification rows
#       and no blockers. Read-only; needs no gate state.
#
#       THE CLAUSE IS THE LAST COLUMN AND IS NOT PART OF THE JOIN KEY. It is here because the
#       register schema requires the field and the operator has nowhere else to read it from;
#       the lookup keys on the digest alone, which stays field 4 for every existing reader.
#
#       WHY THIS MODE EXISTS. The digest was reachable only from a row that was still BLOCKING.
#       `adj_check` prints it inside HARD-LAYER-ADJUDICATION-MISSING, and the moment a verdict is
#       recorded `adj_lookup` answers 0 and the function returns before printing anything; the
#       LC-E19 site below `continue`s past its own emit for the same reason. So the register was
#       writable exactly when it was empty and unreadable exactly when it was in use — and the
#       key is needed AFTER the first write, because `owed` is designed to be updated as a debt
#       is worked down and because a re-verification has to name the subject it re-read. The
#       reference consumer's operator got at their own key by withholding the register to
#       re-fire the block, reading the value, restoring the file and checking it byte-identical
#       by sha256. Deliberately breaking your own gate state is not a workaround.
#
#       MEASURED ON THE REFERENCE CONSUMER before this mode was written, `9fc216e..HEAD`, with
#       the register withheld as the control: **12 keyed subjects, 12 of them invisible** with
#       the register in place — and only ONE of the twelve is an `adj_check` row. The other
#       eleven are LC-E19 `EXTENSION-TITLE-MATCHES-CORE`, which keys on a digest without sitting
#       at level ADJUDICATED at all. A listing derived from the ADJUDICATED code set would
#       therefore have reported 1 of 12 and read like a complete answer.
#
#       THE SITE IS `adj_digest`, WHICH IS WHY THIS IS NOT A SECOND CANDIDATE JOIN. Every keyed
#       row in this script gets its key from that one function, so the listing records what the
#       classifier already computed rather than re-deriving who is adjudicable. A digest site
#       added tomorrow is listed without an edit here — which is the property the eleven rows
#       above prove is worth having, since they are exactly the site an ADJ_CODES-derived
#       listing would have missed.
#
#       PASS THE PULL'S BASE, as with classify: BASE decides which rows the pass produces, so a
#       degenerate range hides every drift-keyed subject. This mode says so on stderr.
MODE=classify
if [ "${1:-}" = "--adjudicated-codes" ]; then
  [ $# -eq 3 ] || { echo "usage: layer-drift.sh --adjudicated-codes <dist-repo> <theirs-ref>" >&2; exit 2; }
  MODE=codes; DIST="$2"; THEIRS="$3"; BASE=""; CONSUMER=""
else
  if [ "${1:-}" = "--list-adjudications" ]; then MODE=list; shift; fi
  [ $# -eq 4 ] || { echo "usage: layer-drift.sh [--list-adjudications] <dist-repo> <base-sha> <theirs-ref> <consumer-root>" >&2; exit 2; }
  DIST="$1"; BASE="$2"; THEIRS="$3"; CONSUMER="$4"
  # ABSOLUTIZE, BECAUSE ONE READER OF $CONSUMER RUNS INSIDE THE OTHER REPO.
  # `adj_digest` hashes the consumer's entry file with `git -C "$DIST" hash-object
  # "$CONSUMER/$1"` -- and `-C` moves git into the DISTRIBUTION first, so a RELATIVE
  # consumer root resolves there and the hash silently fails. Every ADJUDICATED row then
  # reports "subject digest could not be computed (entry or target unreadable)" instead of
  # carrying the digest the operator needs to record a verdict against.
  #
  # WHAT MAKES IT A DEFECT RATHER THAN A USAGE ERROR: the BLOCKER COUNT IS IDENTICAL either
  # way. Measured on the reference consumer at 0.263.0 -- 11 "could not be computed" under
  # `.`, 0 under the absolute path, and 13 HARD- rows in BOTH runs. Nothing in the output
  # tells the reader they are holding eleven unactionable messages, which is this repo's
  # "a check that cannot fire reads exactly like one that passed" in its reporting form.
  #
  # Fixed at parse time rather than at the call site so no LATER reader of $CONSUMER can
  # reintroduce it, and in preclassify.sh's donor form rather than a new one -- it has
  # absolutized both roots this way since it was written. The `codes` mode above leaves
  # CONSUMER empty by design and must not be absolutized into the current directory.
  CONSUMER="$(cr_run "$CONSUMER" pwd 2>/dev/null)" || { echo "layer-drift: consumer-root not a directory: ${4}" >&2; exit 2; }
fi

# EVERY REF THIS RUN READS MUST RESOLVE TO A COMMIT, OR THE RUN DOES NOT START. Before this, an
# unresolvable THEIRS -- a typo, a ref the distribution clone never fetched, a consumer sha passed
# where a distribution one belongs -- was indistinguishable from a distribution that carries no
# layer contract: every `have "$THEIRS" ...` answered non-zero, the contract read as ABSENT, the
# ADJUDICATED code set came back empty, and the adjudication tier switched itself off at rc 0.
# Measured on this tree: `--adjudicated-codes "$PWD" HEAD` printed 4 codes and the same call with
# a ref `rev-parse -q --verify` answers 1 for printed 0 bytes, rc 0 -- the output that mode
# documents as a LEGITIMATE answer. Classify mode had the same exposure: an earlier batch recorded
# 50 rows, rc 0, against a THEIRS that did not exist. A gate reading an empty tier as "nothing to adjudicate" is this
# repo's check-that-cannot-fire, arriving through the argument list.
#
# THEIRS IN ALL THREE MODES, BASE IN CLASSIFY AND LIST. `codes` takes no base. An unresolvable BASE
# fails the other way -- every `git_show "$BASE"` read comes back empty, which reads as MORE drift,
# not less -- but a run whose range names a commit that is not there has no range to classify, so
# it refuses too rather than reporting drift against nothing. `^{commit}` also closes three shapes
# that are not typos: DIST is not a git repository, a ref names a tree or blob, and an EMPTY ref,
# which would make every `"${ref}:${path}"` read the INDEX.
#
# HERE, BEFORE ANYTHING IS CREATED OR READ -- ahead of `ADJ_LIST_FILE`'s mktemp, so a list-mode
# refusal leaves no temp file, and ahead of `LD_T` and `ld_refuse`, which do not exist yet; the
# line is printed directly. It carries the `layer-drift: REFUSED` prefix `apply.sh`'s
# `detector_refused` keys on (`grep -m1 ': REFUSED'`), and emit-report.sh and hard-blockers.sh
# render any non-zero rc as DETECTOR-REFUSED.
#
# EXIT 1, NOT 2. The update SKILL.md's exit table reserves 2 for a usage error and for a scan that
# lost rows mid-stream (`ld_finish`); 1 is refusal to start, which is what this is and what every
# other input refusal in this file already exits.
#
# RESOLVED ONCE. The DRIFT-RANGE-DEGENERATE block below compares these shas rather than re-asking
# git, so it cannot disagree with the refusal about what the refs are.
ld_resolve_ref() { # ld_resolve_ref <base|theirs> <ref> -> the commit sha on stdout, or REFUSE
  local _sha _rr=0
  _sha="$(git -C "$DIST" rev-parse -q --verify "${2}^{commit}" 2>/dev/null)" || _rr=$?
  if [ "$_rr" -eq 0 ] && [ -n "$_sha" ]; then printf '%s' "$_sha"; return 0; fi
  echo "layer-drift: REFUSED — $1 ref '$2' does not resolve to a commit in $DIST (rev-parse exit $_rr); refusing rather than reading an unresolvable ref as an empty contract and an empty layer" >&2
  return 1
}
THEIRS_SHA="$(ld_resolve_ref theirs "$THEIRS")" || exit 1
BASE_SHA=""
if [ "$MODE" != codes ]; then BASE_SHA="$(ld_resolve_ref base "$BASE")" || exit 1; fi

# CONSUMER-RELATIVE, every one: they are read only through consumer-read.sh's cr_* functions,
# which take the root and a root-relative path. The walks below emit root-relative entry names.
SKILL_DIR=".claude/skills/ai-dlc"
EXT_DIR="$SKILL_DIR/extensions"
OVR_DIR="$SKILL_DIR/overrides"

# WHERE `--list-adjudications` ACCUMULATES ITS SUBJECTS. `adj_digest` runs inside command
# substitution at every call site, so a shell variable set there dies with the subshell; a file
# is the only accumulator that survives. Created ONLY in list mode, so the classify path a pull
# runs is byte-identical to what it was — no file, nothing to clean up, no behaviour to regress.
#
# AND NO `EXIT` TRAP, deliberately: the comment above shadow_keys records what installing one in
# this script cost — bash then reported `printf: write error: Broken pipe` from every
# `printf | grep -q` in the file, 90 lines of stderr on a classifier whose stderr the operator is
# meant to read, from pipelines the change never touched. The file is removed at the end of the
# list block instead. An aborted list run leaves one file in TMPDIR, which is the price of not
# reintroducing that.
ADJ_LIST_FILE=""
[ "$MODE" = list ] && ADJ_LIST_FILE="$(mktemp)"

# section_of()/norm() — shared with register-drift.sh and readopt-override.sh.
# Three copies of the section resolver drifted apart twice (v0.52.0, v0.54.2);
# see lib.sh for the history and why this one is sourced rather than inlined.
# SELF is set in the preamble, before consumer-read.sh is sourced.
# shellcheck source=lib.sh
. "$SELF/lib.sh" || { echo "layer-drift: cannot source $SELF/lib.sh" >&2; exit 1; }

# EVERY LOOP FEED AND SET OPERAND IS STAGED TO A FILE, AND ITS PRODUCER'S STATUS IS READ. These
# sites used to read `done < <(producer)` and `comm <(…) <(…)`, which discard the producer's
# status: a layer walk that failed read as an empty overrides/ or extensions/ directory and the
# classifier emitted no row for any entry in it -- the same output a clean layer produces. A
# producer that did not run is now a refusal: a message on stderr and exit 1, which is how this
# classifier already refuses an unreadable input, and which emit-report.sh and hard-blockers.sh
# render as DETECTOR-REFUSED rather than as a finding of 'none'.
#
# ONE DIRECTORY PER RUN, one file per site. The EXIT disposition below goes through lib.sh's
# composing `trap`, so it runs after lib.sh's own cleanup rather than replacing it; lib.sh
# already arms an EXIT handler in this shell, so this adds a command to it, not a trap.
LD_T="$(mktemp -d "${TMPDIR:-/tmp}/layer-drift.XXXXXX")" || {
  echo "layer-drift: could not create a staging directory, so no input can be read; refusing" >&2
  exit 1
}
trap 'rm -rf "$LD_T"' EXIT
ld_refuse() { # ld_refuse <what did not run> <its exit status>
  # A ROW ALREADY LOST TO A FAILED WRITE OWNS THE EXIT. After one, bash 3.2 can leak the unwritten
  # stdout buffer into a later `$( )` capture, so whatever fails next is reading garbage; the
  # refusal that is TRUE is `ld_finish`'s named write failure, exit 2. Measured: a lost row
  # followed by a skeleton read of that leaked text refused as a memo failure, exit 1.
  [ "${ld_emit_failed:-0}" -eq 0 ] || ld_finish
  # 125 is lib.sh's memo sentinel: a cached blob, listing or status that could not be SERVED. Named
  # here, once, so every refusal that carries it says so whichever call site raised it.
  [ "$2" != 125 ] || echo "layer-drift: REFUSED — $1 could not be served by the reconcile memo (lib.sh exit 125: a cached blob, listing or status that cannot be read); refusing rather than reading a core file that was never read as an empty one" >&2
  echo "layer-drift: $1 did not run (exit $2), so this run has no rows to give; refusing" >&2
  exit 1
}
# ld_memo_ok <status> <what> -- MAIN SHELL ONLY. For a `git_show … | reader` capture whose other
# failures keep their historical meaning (an ABSENT path is git's 128 and an empty text, which the
# base-side reads below rely on): only the memo's 125 refuses. Every reader fed this way reads to
# EOF, so a 125 is a read that failed, never a serve cut short by the reader.
ld_memo_ok() { [ "$1" -ne 125 ] || ld_refuse "$2" 125; }

# NO HERE-STRING ANYWHERE IN THIS FILE, AND THIS IS WHY. bash 3.2 stages every `<<<` to a temp
# file, and when that write fails -- `ulimit -f`, a full or read-only TMPDIR -- it prints `cannot
# create temp file for here document` and runs the command with EMPTY stdin. The command's exit is
# its own and says nothing about the lost input: a `$( )` capture comes back empty, a `grep -q`
# answers "absent", a `! grep -q` answers "present", a `done <<<` loop runs zero times. Measured on
# a consumer clone over one pull's range: the 78 KB layer contract lost at `ulimit -f 12` emptied
# ADJ_CODES, so no HARD-LAYER-ADJUDICATION-MISSING row could be generated; a 189 KB core file lost
# at 80..160 flipped OVERRIDE-OK rows to OVERRIDE-DRIFT-FILE. Every run rc 0.
#
# Three shapes replace it, each chosen so the empty-input state is either unconstructible or read:
#   * a whole-line MEMBERSHIP test is `ld_has_line` below -- a `case`, no file and no fork, so it
#     cannot fail at all;
#   * a CAPTURE is fed by a pipe from `printf` (immune to staging) or from a file staged once, and
#     the capture's own status is read;
#   * a LOOP reads a file staged with `ld_stage`, whose write status is read.
# `ld_stage` writes exactly the bytes the here-string fed (`printf '%s\n'`), so healthy output is
# byte-identical. A staging or producer failure refuses through `ld_refuse_staging`, whose first
# line is the `layer-drift: REFUSED` one `apply.sh` quotes; `ld_refuse`'s own line follows it
# unchanged. Refusals from inside a `$( )` cannot end this shell, so a function called there
# returns 3 and its CALLER refuses.
NL='
'
ld_refuse_staging() { # ld_refuse_staging <what> <its exit status>
  # A 125 is the memo failing to SERVE the input, not a staging write failing; `ld_refuse` names it.
  [ "$2" = 125 ] || echo "layer-drift: REFUSED — $1 could not be staged (exit $2); refusing rather than reading an empty input as clean" >&2
  ld_refuse "$1" "$2"
}
ld_stage() { # ld_stage <file> <value> <what> -- MAIN SHELL ONLY; the bytes a here-string would feed
  local _rc=0
  printf '%s\n' "$2" > "$1" || _rc=$?
  [ "$_rc" -eq 0 ] || ld_refuse_staging "$3" "$_rc"
}
ld_has_line() { # ld_has_line <haystack> <needle> -> 0 when <needle> is a WHOLE line of <haystack>
  case "$NL$1$NL" in *"$NL$2$NL"*) return 0 ;; esac
  return 1
}

# EVERY ROW'S WRITE IS COUNTED, AND THE SCRIPT'S EXIT IS DECIDED BY THE COUNT. The row writers
# used to discard printf's status and the script fell off its last line (list mode: an explicit
# `exit 0`), so a row that could not be written -- stdout closed, EFBIG on the regular file
# `apply.sh` stages it to, EPIPE with SIGPIPE ignored -- vanished with rc 0, and `apply.sh` read
# the truncated `ld.out` as a layer with no HARD- row. Measured on a consumer clone over one
# pull's range (59 rows healthy, 5 of them HARD-LAYER-ADJUDICATION-MISSING): stdout closed gave
# rc 0 and 51 `write error` lines with no refusal, and a `head -c` reader cut at 1000..12000
# bytes gave rc 0 with 2 to 5 of the 5 HARD rows lost every time. The shape is the one
# `unregistered-drift.sh` ships (its `emit` / `ud_finish`), which is where the reasoning for a
# COUNTER rather than a flag or a pre-flight probe of stdout is written down: a write that fails
# MID-STREAM is the case a probe at start cannot see.
#
# FOUR WRITERS, AND EVERY ONE OF THEM COUNTS, because a writer that does not is a row that can
# vanish at rc 0 with the rest of this block in place. W1 `emit` (classify rows; skipped in list
# mode). W2 `emit_raw`, which writes every HARD-LAYER-ADJUDICATION-MISSING row -- the rows that
# block `apply`, so an uncounted W2 is the worst of the four. W3 `adj_register_contradictions`'
# awk, the HARD-REGISTER-CONTRADICTION rows. W4 the --list-adjudications listing, which is the
# writer in that mode, so the N in its refusal is real there too. Each records into
# `ld_emit_ok` / `ld_emit_failed` IN THE MAIN SHELL: an increment inside `$( )` or a `| while`
# counts into a copy that is thrown away, which is why the OVERRIDE-DOUBLE-SHADOW block below
# is staged to a file rather than piped. `--adjudicated-codes` is not a writer here -- its only
# reader captures it with `$( )` -- and it exits before any of this runs.
#
# THE FIRST FAILED WRITE ENDS THE SCAN. After a failed printf, bash 3.2 keeps the unflushed row
# in its stdout buffer and that buffer LEAKS into every later `$( )` in this process (measured
# on `unregistered-drift.sh`, whose `cons="$(consumer_path ...)"` came back holding the leaked
# row and skipped every remaining file unscanned). So nothing after a failed write is trusted:
# every writer returns without writing once one has failed, and the two outer per-entry loops
# and the listing loop open with a break on the count. The refusal then counts the rows whose
# write SUCCEEDED -- a writer-side count, so a reader that truncates mid-row, as `head -c` does,
# can hold one row fewer whole than it says.
ld_emit_ok=0
ld_emit_failed=0
# ld_wrote <status> -- the one place a writer's status becomes the count.
ld_wrote() {
  if [ "$1" -eq 0 ]; then ld_emit_ok=$(( ld_emit_ok + 1 ))
  else ld_emit_failed=$(( ld_emit_failed + 1 )); fi
}
# ld_finish -- the ONLY healthy-path exit of classify mode and of --list-adjudications (the
# `exit 1` input refusals and the usage `exit 2`s above keep their own). Every row written: 0,
# whatever was found. A row lost: the named line on stderr and 2, which `apply.sh`'s
# `detector_run` reads as a refusal (`DECISION layer-drift-refused`, re-stamp withheld). The line
# OPENS WITH A NEWLINE because bash's own `printf: write error: ...` precedes it on stderr and a
# leaked stdout buffer has been measured flushing into fd 2 ahead of it, so the refusal could
# otherwise land mid-line. A reader keys on the `layer-drift: REFUSED` prefix UNANCHORED
# (`apply.sh`'s `grep -m1 ': REFUSED'` already does), never on "write error" and never on line 1.
ld_finish() {
  if [ "$ld_emit_failed" -gt 0 ]; then
    printf '\nlayer-drift: REFUSED — a row could not be written to stdout after %s row(s) were; the scan stopped there and its output is INCOMPLETE. Re-run layer-drift.sh.\n' "$ld_emit_ok" >&2
    exit 2
  fi
  exit 0
}

# emit() is also where the layer conformance adjudication is applied — see the ADJUDICATION
# block below for why the duty lives HERE and not at the two drift call sites.
# In list mode the classification row is SUPPRESSED and adj_check still runs: the pass is what
# produces the subjects, and the listing is the only thing that mode prints. Suppressing here
# rather than filtering downstream keeps one producer — a `grep -v` over this stream would be a
# second statement of which rows are keyed, which is the duplication the mode exists to avoid.
# After a failed write it returns before adj_check too: the duty adj_check would add is a row,
# and there is no stdout left to carry it.
emit() {
  [ "$ld_emit_failed" -eq 0 ] || return 0
  if [ "$MODE" != list ]; then
    printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4"; ld_wrote $?
    [ "$ld_emit_failed" -eq 0 ] || return 0
  fi
  adj_check "$1" "$2" "$3"
}

# --- A DEGENERATE RANGE DISARMS EVERY ADJUDICATED ARM, SILENTLY -----------------------------
#
# THE STATE THIS MAKES VISIBLE. Most clauses at `level: ADJUDICATED` are computed
# `base..theirs`, and `HARD-LAYER-ADJUDICATION-MISSING` (LC-A1) is demanded only on rows a
# clause at that level produces. So when BASE and THEIRS resolve to the SAME commit those arms
# yield no drift, no rows and no duty, and `hard-blockers.sh` prints a clean sheet on a tree
# where the adjudications are still owed. The check-that-cannot-fail defect, in the tool built
# to prevent it — which is `SKILL.md` step 7's own phrasing, in the step that was prescribing it.
#
# THIS COMMENT AND THE ROW BELOW USED TO NAME THE TWO CLAUSES, AND THAT LIST ROTTED THE FIRST
# TIME THE LEVEL SET CHANGED. v0.314.0 promoted LC-E6 and LC-O15, and LC-O15 is NOT range-keyed
# — it compares a declaration at THEIRS against the entry on disk — so "a degenerate range
# disarms EVERY adjudicated arm" stopped being true while the sentence asserting it stayed. The
# level set is already derivable (`--adjudicated-codes`, joined at build time by I58); which of
# those arms is range-keyed is not, so neither is claimed. What is stated is the part that holds
# for any set: this run cannot answer the drift-keyed questions, so its silence on them is not
# evidence.
#
# REPORTED BY THE REFERENCE CONSUMER AND REPRODUCED HERE on a scratch consumer before this was
# written, because a gate that prints zero is the shape this repo keeps shipping and a fix aimed
# at the wrong layer would leave it. Same seed, same tree, the two bases side by side:
#
#   base = the pull's base   EXTENSION-HOOK-DRIFT 1   HARD-LAYER-ADJUDICATION-MISSING 1
#   base = theirs            EXTENSION-OK         1   HARD-LAYER-ADJUDICATION-MISSING 0
#
# The second arm still emits a row, which is the control that the run WORKS: the zero is a real
# disarm and not a broken invocation.
#
# WHY A ROW AND NOT A REFUSAL. This is a classifier whose callers read rows; exiting non-zero
# would block `apply` on an invocation that is merely uninformative, and the two `HARD-` arms it
# CAN still answer are legitimate. So it reports what it cannot answer, which is the same remedy
# v0.287.0 applied to a validator folding three SKIPs into "all checks passed".
#
# RESOLVED COMMIT IDS, NOT THE ARGUMENT STRINGS. `theirs` arrives as a ref name and `base` as a
# sha in every real invocation, so `[ "$BASE" = "$THEIRS" ]` would compare `9036e0d` against
# `origin/main` and never fire on the one case it exists for.
#
# DELIBERATELY OUTSIDE THE CLAUSE VOCABULARY, AND SAID RATHER THAN LEFT TO I36's PREFIXES. Every
# other status this file emits is a verdict ABOUT AN ENTRY and is claimed by a layer-contract
# clause, which I36 joins in both directions. This one is about the INVOCATION — it names no
# entry and no clause could own it — so it takes a prefix outside I36's `HARD-`/`OVERRIDE-`/
# `EXTENSION-` scan rather than acquiring a clause that would have to describe a caller error as
# a property of the consumer's layer. Same posture, and the same reason, as `INPUT-UNRESOLVED` in
# `ledger-reverify.sh`. That the prefix scoping ALSO makes this the way to add an unclaimed
# status is a pre-existing property of I36, not a licence: a new status about an ENTRY still
# needs a clause.
#
# FALSE-POSITIVE SET: EMPTY, and derived rather than asserted. Every programmatic caller passes
# the pull's base — `apply.sh`, `emit-report.sh`, `hard-blockers.sh` — and the ONLY invocation
# that made the two equal was the step-7 instruction this release splits. A run where they are
# equal has nothing to say about drift by construction.
#
# LIST MODE CARRIES THE SAME WARNING, on stderr, because it has the same exposure and a worse
# failure shape: its whole output is a listing, so a range that produces no drift-keyed rows
# prints a SHORT listing rather than a visibly missing row, and short reads as complete.
#
# BOTH SHAS WERE RESOLVED AT STARTUP, where an unresolvable one already refused, so neither can be
# empty here and the comparison needs no guard of its own.
if [ "$MODE" = list ] && [ "$BASE_SHA" = "$THEIRS_SHA" ]; then
  echo "layer-drift --list-adjudications: base and theirs are the SAME commit ($BASE_SHA), so every arm keyed on that range produced no row and its subjects are absent from the listing below. Re-run with the PULL's base." >&2
fi
if [ "$MODE" = classify ]; then
  if [ "$BASE_SHA" = "$THEIRS_SHA" ]; then
    emit DRIFT-RANGE-DEGENERATE "(this run)" "${BASE}..${THEIRS}" "base and theirs resolve to the SAME commit ($BASE_SHA), so nothing can have drifted between them and EVERY arm keyed on that range is structurally unable to fire — including the ADJUDICATED clauses computed base..theirs, and therefore the HARD-LAYER-ADJUDICATION-MISSING duty demanded on their rows. Run \`layer-drift.sh --adjudicated-codes <dist> <theirs>\` for the clause codes this version holds you to; the ones NOT keyed on the range (LC-O15's OVERRIDE-SUPERSEDED compares a declaration at theirs against the entry on disk) are unaffected and their rows above are real. A clean sheet from THIS run is not evidence the adjudications are recorded; it is evidence the drift-keyed ones were never asked for. Re-run with the PULL's base to adjudicate the layer. Passing theirs as the base is correct for unregistered-drift.sh, whose statuses mean 'consumer edits vs base' — it is not correct here, and SKILL.md step 7 now says so per script."
  fi
fi

TAB="$(printf '\t')"

# Every (file, anchor) an override claims, accumulated across ALL entries for the duplicate check
# after the loop. bash 3.2 ships on macOS and has no associative arrays; a plain accumulating
# string is safe here only because nothing ever SEARCHES it -- it is handed whole to sort/awk,
# which key on the full field. A substring test against a growing string is how a normalised key
# that happens to be a prefix of another starts matching it.
#
# NOT A TEMP FILE WITH AN `EXIT` TRAP, and this cost a measurement to learn: installing the trap
# made bash report `printf: write error: Broken pipe` from every `printf | grep -q` in this
# script -- 90 lines of stderr on a classifier whose stderr an operator is meant to read, from
# pipelines the change did not touch. Removing the trap took it to 0 with byte-identical rows.
shadow_keys=""

# core/-relative layer target -> path INSIDE the distribution tree.
dist_path() {
  case "$1" in
    team-roles/*) printf 'core/%s' "$1" ;;
    *)            printf 'core/skills/ai-dlc/%s' "$1" ;;
  esac
}

fm() { # fm <file> <key>
  awk -v k="$2" '
    NR==1 && $0=="---" { inf=1; next }
    inf && $0=="---"   { exit }
    inf && index($0, k":")==1 { sub("^"k":[[:space:]]*", ""); print; exit }
  ' "$1"
}

# layer_files <consumer-relative dir> -- the layer entries under it, ROOT-RELATIVE, through cr_walk so
# the listing goes through the same door as every other consumer read. Each name
# is read through cr_read by the loop that consumes it. The argument is a fixed literal, so cr_test's
# refusal (2) cannot arise here.
# THE WALK IS STAGED TO A FILE, NEVER PIPED FROM THE FUNCTION: a shell function in a pipeline stage
# runs in a forked bash, and that fork's exit flushes whatever row an earlier failed write left in
# this shell's stdout buffer into the walk (measured under XFSZ: junk "entries" built from a leaked
# DS row, iterated with the loop's break removed). `find | sort`, the old spelling, exec'd both.
layer_files() {
  cr_test "$CONSUMER" -d "$1" || return 0
  cr_walk "$CONSUMER" "$1" -type f -name '*.md' ! -name 'README.md' > "$LD_T/layer-walk" 2>/dev/null || return $?
  sort "$LD_T/layer-walk"
}

# An entry's body — everything after the closing frontmatter `---`.
#
# awk, not `sed '1,/^---$/d'`: BSD sed rejects the multi-command form this needs, and
# the failure mode is an EMPTY body, which makes every predicate below report a clean
# zero. Measured during development: the first probe scanned 13 overrides, printed no
# findings, and had in fact read nothing.
body_of() {
  awk 'NR==1 && $0=="---" { fm=1; next } fm && $0=="---" { fm=0; next } !fm' "$1"
}

# Sections of an override BODY that no `shadows:` anchor claims — the join for
# OVERRIDE-BODY-UNCLAIMED.
#
# WHY PER-ANCHOR SPANS AND NOT A HEADING-SET DIFFERENCE. `readopt-override.sh` locates each
# anchor's text in the body with `span_of`, so what an anchor claims is a RANGE, not a heading.
# A sub-heading nested under a claimed heading is inside that range and is claimed with it;
# differencing heading sets would report every `####` child of every shadowed section.
#
# TWO NARROWINGS, BOTH MEASURED RATHER THAN ARGUED, and together they took the false-positive
# set to zero over the reference consumer's eight real overrides:
#
#   * A body that restates NO shadowed heading is the single-anchor shape readopt-override.sh
#     names at its own refusal site: the WHOLE body is that one anchor's span, so nothing in it
#     can be unclaimed. That entry is silent here, not clean-by-luck.
#   * Only a heading at a level some CLAIMED heading also uses is reported. An override body
#     opens with framing prose under headings of its own, and those are not failed claims. The
#     defect's signature is a section at the same grain as the sections that ARE claimed.
#
# SPANS CROSS INTO awk AS ONE LINE OF `lo:hi` TOKENS. `awk -v` carries no newline at all on the
# BSD awk this ships against; a multi-line value dies with `newline in string` and the arm then
# reports every body clean, which is the shape of a check that cannot fire.
unclaimed_body_sections() { # unclaimed_body_sections <entry-file> <shadow_parts-output>
  local _b _spans="" _id _sp _tab
  _tab="$(printf '\t')"
  _b="$(mktemp)" || return 0
  body_of "$1" > "$_b"
  # Runs inside `$( )`, so a failed staging write RETURNS 3 and the caller refuses.
  printf '%s\n' "$2" > "$LD_T/unclaimed-pairs" || { rm -f "$_b"; return 3; }
  while IFS= read -r _pair; do
    [ -n "$_pair" ] || continue
    _id="${_pair#*"$_tab"}"
    [ -n "$_id" ] || continue
    _sp="$(span_of "$_id" < "$_b")"
    [ -n "$_sp" ] && _spans="${_spans}${_sp%% *}:${_sp##* } "
  done < "$LD_T/unclaimed-pairs"
  if [ -n "$_spans" ]; then
    awk -v spans="$_spans" '
      BEGIN { n = split(spans, S, " ")
              for (i = 1; i <= n; i++) {
                if (S[i] == "") continue
                split(S[i], P, ":"); lo[i] = P[1] + 0; hi[i] = P[2] + 0 } }
      /^#{2,6}[ \t]/ {
        match($0, /^#+/); lvl = RLENGTH; covered = 0; isstart = 0
        for (i = 1; i <= n; i++) {
          if (lo[i] == "") continue
          if (NR >= lo[i] && NR <= hi[i]) { covered = 1; if (NR == lo[i]) isstart = 1 } }
        if (isstart) { claimed[lvl + 0] = 1; next }
        if (covered) next
        h = $0; sub(/^#+[ \t]+/, "", h); o++; olvl[o] = lvl + 0; otxt[o] = h }
      END { for (i = 1; i <= o; i++) if (olvl[i] in claimed) print otxt[i] }
    ' "$_b"
  fi
  rm -f "$_b"
}

# Backticked constructs in a stream, lowercased and deduped — the join key for
# OVERRIDE-DELEGATES-INTO-SHADOW.
#
# Backticks, not heading TEXT. A delegation names the construct (`## Machine Audits`),
# never the full title of the heading that defines it ("`## Machine Audits` — one table,
# not five transcriptions"). Matching whole heading text found ZERO of the two real
# instances; matching the backticked span found both with no false positives.
ticks_of() { grep -o '`[^`]\{3,60\}`' | tr 'A-Z' 'a-z' | sort -u; }

# memo_show/memo_has_path (lib.sh) — a SHARED filesystem cache, keyed on <ref>:<path>, that
# survives across the separate reconcile/*.sh PROCESSES one emit-report.sh render forks.
# `git_show`/`have` are this file's own spellings so every existing call site (dozens) is
# unchanged; only the two bodies below moved.
git_show() { memo_show "$DIST" "$1" "$2"; }

# have <ref> <path> -> 0 PRESENT, 1 ABSENT, and a path the tree NAMES but git cannot read REFUSES.
#
# WHY `have` CANNOT JUST BE `memo_has_path`. That is a `cat-file -e`, which answers 128 for a path
# that is not there AND for one whose object cannot be read, so every caller below read a damaged
# object store as an absent file. At the contract site that is the adjudication tier switching
# itself off at rc 0 (see the startup ref check for the same outcome through a bad ref); at the
# anchor and hook sites it is an OVERRIDE-ANCHOR-UNRESOLVED or EXTENSION-HOOK-MISSING row that
# tells the operator to delete an entry whose target is in fact still shipped.
#
# THE DISCRIMINATOR IS `ls-tree --full-tree <ref> -- <path>`, ASKED ONLY WHEN THE MEMO SAYS NO, so
# the healthy present path costs nothing new. Measured on this contract's own path, in depth-1
# `file://` clones with every object unpacked loose and one object deleted by hand per state:
#
#   state                        cat-file -e   rev-parse -q --verify <ref>:<path>   ls-tree
#   healthy                      0             0                                     0, one line
#   blob missing                 1             0                                     0, one line
#   the parent subtree missing   128           1                                     1, no line
#   the root tree missing        128           1                                     128, no line
#   genuinely absent             128           1                                     0, no line
#   a PREFIX of a real path      128           1                                     0, no line
#   a NON-CANONICAL spelling     128           1                                     0, one line naming
#     (`a/./b`, `a//b`, `a/x/../b`)                                                      the CANONICAL path
#   a `..` spelling that climbs  128           1                                     128, no line
#     OUT of the tree
#
# `rev-parse <ref>:<path>` WAS THE FIRST PROPOSAL AND IT IS WRONG: it answers exactly as for an
# absent path when the path's SUBTREE or the ROOT tree is the missing object, so the tier would
# still switch off at rc 0 on those two rows. Only ls-tree separates them, and it matches the path
# literally -- the prefix row is the absent answer, not a match. So: rc 0 and no line is ABSENT,
# today's meaning; rc 0 with a line naming EXACTLY the asked path (the blob is what is missing), or
# a non-zero rc on a path that stays inside the tree, is a read failure, and a read failure is never
# evidence of absence.
#
# THE LAST TWO ROWS ARE ABSENT, NOT REFUSALS, BECAUSE THE PATH COMES FROM THE CONSUMER. `hooks:` and
# `shadows:` are hand-written frontmatter, and `ls-tree` NORMALISES its pathspec where `cat-file`
# does not: `steps/./gate-validation.md` gets cat-file 128 and one ls-tree line naming
# `core/skills/ai-dlc/steps/gate-validation.md`. Read as "named but unreadable", that REFUSED a
# healthy clone and blocked the pull over a spelling -- measured on a consumer extension, rc 0 with
# an advisory EXTENSION-HOOK-MISSING row before BL-370 and rc 1 after it. The line ls-tree prints
# is compared against the path asked, field after the TAB, read with `-z` so `core.quotePath`
# cannot octal-escape a non-ASCII name into a false mismatch; a mismatch means the caller's spelling
# is not the tree's, and every later read of that spelling (`git show "${ref}:${path}"`) would miss
# too, so it is the advisory absent row the pre-BL-370 engine gave. A `..` that climbs past the
# root is refused by git as "outside repository" at 128 before any object is read, so it says
# nothing about the store; a `..` component can never name a tree entry, so it is absent too. A
# non-zero rc on a spelling with no `..` component keeps its refusal.
#
# STAGED TO A FILE, NEVER CAPTURED WITH `$( )`. Every call site runs in the MAIN shell, so an
# `exit` here ends the run; and the leaked-stdout-buffer hazard recorded above `ld_emit_ok` means
# a `$( )` after a failed row write can come back holding that row -- the capture shape let three
# procsub-staged-refusal-boot mutants survive where this one kills them. `LD_T` exists before any
# call site: it is created at startup, long above the contract read that is the first `have`.
#
# EXIT 1, the refusal-to-start code, like every other input refusal in this file.
#
# THE MESSAGE NAMES WHICH OF THE TWO REFUSING STATES THIS IS, because only one of them is "named by
# the tree": at exit 0 the tree listed the path and its object is what failed; at a non-zero exit a
# tree on the way to it could not be read, and whether it names the path is unknown.
have() {
  memo_has_path "$DIST" "$1" "$2" && return 0
  local _lr=0 _e="" _why
  git -C "$DIST" ls-tree -z --full-tree "$1" -- "$2" > "$LD_T/have-ls" 2>/dev/null || _lr=$?
  if [ "$_lr" -eq 0 ]; then
    [ -s "$LD_T/have-ls" ] || return 1
    IFS= read -r -d '' _e < "$LD_T/have-ls"
    [ "${_e#*$'\t'}" = "$2" ] || return 1
    _why="the tree names it and its object is missing"
  else
    case "/$2/" in */../*) return 1 ;; esac
    _why="a tree on its path could not be read"
  fi
  echo "layer-drift: REFUSED — $2 at $1 could not be read: $_why (ls-tree exit $_lr); refusing rather than reading an unreadable path as an absent one" >&2
  exit 1
}

# supersessions_of <ref> — TSV rows `shadows<TAB>since<TAB>settings_env_key` from core's
# `override_supersessions:` block at that ref. PARSED, not sourced: the contract is data
# the pull reads, and this file's HARD CONSTRAINT is that it shells to git and reads
# frontmatter and headings, never interprets a pipeline rule. Read at THEIRS rather than
# at the consumer's stamp, because the whole point is a supersession the consumer has not
# seen yet. Top-level-key detection ends the block, so a later key cannot leak rows in.
supersessions_of() {
  git_show "$1" core/skills/ai-dlc/layer-contract.yaml | awk -v TAB="$TAB" '
    /^override_supersessions:/ { inblk=1; next }
    inblk && /^[a-z_]+:/       { inblk=0 }
    !inblk                     { next }
    /^[[:space:]]*-[[:space:]]*shadows:[[:space:]]*/ {
      if (sh != "") print sh TAB si TAB en
      sh=$0; sub(/^[[:space:]]*-[[:space:]]*shadows:[[:space:]]*/,"",sh); si=""; en=""; next
    }
    /^[[:space:]]*since_core_version:[[:space:]]*/ {
      si=$0; sub(/^[[:space:]]*since_core_version:[[:space:]]*/,"",si); gsub(/"/,"",si); next
    }
    /^[[:space:]]*settings_env_key:[[:space:]]*/ {
      en=$0; sub(/^[[:space:]]*settings_env_key:[[:space:]]*/,"",en); inkeys=0; next
    }
    # settings_env_keys: -- the LIST form, for a supersession that needs more than one
    # key. One key per row was not a considered limit, it was the only shape anyone had
    # needed; a retirement requiring two of them could not be expressed at all, so the
    # entry stayed shadowed over a mechanism gap rather than over a disagreement.
    #
    # Collected into the SAME comma-joined field the single form fills, so the TSV shape
    # and every reader of it are unchanged, and apply.sh splits on the comma. The item
    # pattern is deliberately narrow -- a bare, deeper-indented, ALL-CAPS token with no
    # colon -- because the rows of this block also begin with a dash, and a looser
    # pattern would swallow the next `- shadows:` and attribute one set of keys to the
    # wrong entry.
    /^[[:space:]]*settings_env_keys:[[:space:]]*$/ { inkeys=1; next }
    inkeys && /^[[:space:]]*-[[:space:]]*[A-Z][A-Z0-9_]*[[:space:]]*$/ {
      k=$0; sub(/^[[:space:]]*-[[:space:]]*/,"",k); sub(/[[:space:]]*$/,"",k)
      en = (en == "" ? k : en "," k); next
    }
    inkeys { inkeys=0 }
    END { if (sh != "") print sh TAB si TAB en }
  '
}

# ---------------------------------------------------------------------------
# THE LAYER CONFORMANCE ADJUDICATION
#
# A clause at `level: ADJUDICATED` has a mechanized candidate set and a HUMAN verdict. This
# block is the enforcement: every row whose status is such a clause's code must have a verdict
# recorded in the consumer's register under the subject digest it fired on, or the pull blocks.
#
# WHY THE DUTY LIVES IN emit() AND NOT AT THE DRIFT CALL SITES. A per-call-site opt-in is a
# hand-list wearing control flow: a future clause moved to ADJUDICATED whose call site was not
# also edited would carry the level and none of the duty, and a clause that cannot fire reads
# exactly like one that passed. Sited here, the level in the contract is the ONLY thing that
# decides, so migrating a clause is a one-line edit to that file and no edit to this script.
#
# WHY THE SUBJECT IS THE WHOLE TARGET FILE, INCLUDING AT ANCHOR GRAIN. emit() knows the entry
# and the target path and nothing else; deriving a finer subject would need the call site to
# hand one over, which is the opt-in this siting exists to avoid. File grain therefore over-
# fires for LC-E14 relative to the span it narrowed to. That asymmetry is deliberate and it is
# the safe one: an extra re-fire costs one adjudication, and the failure it forecloses is a
# stale verdict silently inherited across a core change — the direction this repo has shipped
# wrong before (see EXTENSION-ANCHOR-MISSING's own header, one narrowing over).
#
# THE DIGEST IS COMPUTED HERE AND NOWHERE ELSE, and it is PRINTED in the blocking row. The
# operator copies a value; nobody re-derives one. A digest an operator can compute two ways is
# a digest that will be computed two ways.
# CONSUMER-RELATIVE: tested with cr_test and read with cr_read, never opened by path. The messages'
# `${ADJ_REGISTER#"$CONSUMER"/}` prefix strip is a no-op on it and prints the same relative path.
ADJ_REGISTER="_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"
ADJ_SCHEMA_REL="core/schemas/layer-adjudication-register.json"
ADJ_CONTRACT_REL="core/skills/ai-dlc/layer-contract.yaml"

# THE CONTRACT AT THEIRS, READ ONCE. Both derivations below are awk passes over THIS text and
# not two `git show` calls, so a clause whose level says one thing to the first reader and whose
# id says another to the second is not constructible: there is one snapshot.
#
# ITS STATUS IS READ, AND BEFORE THE `codes` BRANCH, so `--adjudicated-codes` refuses too rather
# than printing an empty set -- which that mode documents as a LEGITIMATE answer. Both awk passes
# are fed by a pipe from `printf`, which has no temp file to lose, and each capture's status is
# read: under pipefail a failed writer or reader is the capture's status.
#
# A CONTRACT ABSENT AT THEIRS IS NOT A READ FAILURE, and stays what it always was: an empty text
# and no adjudication tier. Only a contract `have` says is THERE and that could not be read
# refuses -- `git show` answers 128 for an absent path and for a failed one alike.
_ac_rc=0
ADJ_CONTRACT_TEXT=""
if have "$THEIRS" "$ADJ_CONTRACT_REL"; then
  ADJ_CONTRACT_TEXT="$(git_show "$THEIRS" "$ADJ_CONTRACT_REL")" || _ac_rc=$?
fi
[ "$_ac_rc" -eq 0 ] || ld_refuse_staging "reading $ADJ_CONTRACT_REL at $THEIRS" "$_ac_rc"

# The ADJUDICATED code set, DERIVED from the contract at THEIRS — the version being pulled is
# the version the consumer is held to. `level:` precedes `code:` in every clause, which is what
# lets one pass carry the level forward onto the code it belongs to.
_ac_rc=0
ADJ_CODES="$(printf '%s\n' "$ADJ_CONTRACT_TEXT" | awk '
  /^  - id:/       { lvl=""; next }
  /^    level:/    { lvl=$2; next }
  /^    code:/     { if (lvl == "ADJUDICATED") print $2; next }
')" || _ac_rc=$?
[ "$_ac_rc" -eq 0 ] || ld_refuse_staging "the ADJUDICATED code set out of $ADJ_CONTRACT_REL" "$_ac_rc"

# A CONTRACT THAT CARRIES A CLAUSE AT ADJUDICATED AND AN EMPTY CODE SET IS A READER THAT DID NOT
# READ, and empty ADJ_CODES is the state that switches the whole tier off (`adj_active`). Keyed on
# the level LINE's own grammar -- four spaces, `level:`, the token, nothing after -- never on the
# token anywhere in the text: the contract's prose mentions ADJUDICATED, and I58's negative probe
# rewrites the level to ADJUDICATEDX, and neither is a clause. Zero clauses at that level is a
# sanctioned state and passes. Counted through a pipe and `grep -c`, which reads to EOF, so the
# writer cannot EPIPE; `grep -c`'s exit 1 on a zero count is an answer, not a failure.
_ac_n="$(printf '%s\n' "$ADJ_CONTRACT_TEXT" | grep -c '^    level:[[:space:]]*ADJUDICATED[[:space:]]*$')" || _ac_n=0
if [ "$_ac_n" -gt 0 ] && [ -z "$ADJ_CODES" ]; then
  echo "layer-drift: REFUSED — $ADJ_CONTRACT_REL at $THEIRS carries ${_ac_n} clause(s) at level ADJUDICATED and the code set read out of it is EMPTY, so the adjudication tier would be switched off and no HARD-LAYER-ADJUDICATION-MISSING row could be generated; refusing rather than reading that as a layer with nothing to adjudicate" >&2
  ld_refuse "the ADJUDICATED code set out of $ADJ_CONTRACT_REL" 1
fi

# STATUS -> CLAUSE ID, over EVERY clause and not only the adjudicable ones, because the row that
# most needs the id is LC-E19's — level WARN, prescribing a register record all the same.
#
# WHY THE ROW HAS TO CARRY THIS. The record the row prescribes is validated against
# `core/schemas/layer-adjudication-register.json`, which lists `clause` in `required`; and the
# value is not derivable from the row's own text, because two clauses at the same duty print
# messages that differ only in the quoted status name. Measured on the reference consumer: 9 of
# 441 records carry a clause the fired status does not map to, and nothing in the register, the
# row or the listing could have said so. The digest is printed for exactly this reason already
# — the operator copies a value, nobody re-derives one — and the clause is the other half of the
# same key.
#
# `id:` PRECEDES `code:` in every clause block, the same single-pass carry ADJ_CODES relies on,
# in the other direction. A status this map cannot spell yields EMPTY and never a guess: a
# wrong-but-well-formed clause passes the schema's pattern and lands in an append-only register,
# so a missing field an operator must supply is strictly better than a plausible wrong one.
_ac_rc=0
ADJ_CLAUSE_MAP="$(printf '%s\n' "$ADJ_CONTRACT_TEXT" | awk -v TAB="$TAB" '
  /^  - id:/    { id=$3; next }
  /^    code:/  { if (id != "") print $2 TAB id; next }
')" || _ac_rc=$?
[ "$_ac_rc" -eq 0 ] || ld_refuse_staging "the status-to-clause map out of $ADJ_CONTRACT_REL" "$_ac_rc"

# Never a `case` and never a hand-written pair: a restated map drifts tighter than the contract
# and reads as correct while it does. Whole-line field match, for the reason adj_is_adjudicated
# matches whole lines — a code that is a prefix of another must not inherit its id.
adj_clause_of() { # $1 status -> the clause id, or nothing
  [ -n "$1" ] || return 0
  # Fed by a pipe, and the reader reads to EOF (first match wins, no `exit`), so it cannot EPIPE
  # the writer under pipefail.
  printf '%s\n' "$ADJ_CLAUSE_MAP" | awk -F"$TAB" -v s="$1" '$1 == s && !hit { print $2; hit = 1 }'
}

# The verdict vocabulary, read from the schema's own `verdict` enum rather than restated. A
# record whose verdict is outside it does not satisfy the duty: otherwise any string clears a
# blocking row and the adjudication is a formality a typo passes.
#
# The FIRST draft of this extractor kept only tokens containing a hyphen, which silently dropped
# `retire` — two of three values survived and every probe still looked like it worked. Hence the
# emptiness guard below, and hence reading the enum the schema already validates against instead
# of a second array beside it.
# The anchor is the PROPERTY (`"verdict": {`), not the token: `"verdict"` also appears in the
# schema's `required` array, and anchoring on the bare token would start the scan at whichever
# of the two came first in the file.
#
# THE SCHEMA IS READ ONCE, ITS STATUS READ, AND ONLY THEN FED TO THE EXTRACTOR. The extractor
# `exit`s at the enum's closing bracket, so a memo serve piped straight into it can be cut short
# on a large schema and report 125 for a read that succeeded; and the 125 a real serve failure
# returns was discarded, so a schema `.c` that could not be read emptied the vocabulary at rc 0.
# An ABSENT schema keeps its old reading (git's 128, an empty text, the guard below).
_av_rc=0
_av_text="$(git_show "$THEIRS" "$ADJ_SCHEMA_REL")" || _av_rc=$?
[ "$_av_rc" -ne 125 ] || ld_refuse "reading $ADJ_SCHEMA_REL at $THEIRS" 125
ADJ_VERDICTS="$(printf '%s\n' "$_av_text" | awk '
  /"verdict"[[:space:]]*:[[:space:]]*\{/ { inv=1; next }
  inv && /"enum"[[:space:]]*:/           { f=1; next }
  f && /\]/                              { exit }
  f                                      { gsub(/[^a-z-]/, ""); if ($0 != "") print }
')"

if [ "$MODE" = codes ]; then
  [ -z "$ADJ_CODES" ] || printf '%s\n' "$ADJ_CODES"
  exit 0
fi

# The vocabulary adj_lookup matches a recorded verdict against is ADJ_VERDICTS itself, tested with
# `ld_has_line`: no file, so nothing to stage and nothing to lose inside the `$( )` most of its
# call sites run in. It used to be a staged pattern file read by `grep -f` against a here-string.

adj_active() { [ -n "$ADJ_CODES" ]; }

# A vocabulary that came back empty while clauses sit at ADJUDICATED means the extraction broke,
# not that there are no verdicts. Left silent it would reject every record and read as a consumer
# who had adjudicated nothing — a broken reader wearing an unadjudicated tree's clothes.
if adj_active && [ -z "$ADJ_VERDICTS" ]; then
  echo "layer-drift: the verdict vocabulary could not be read out of ${ADJ_SCHEMA_REL} at ${THEIRS}, while layer-contract.yaml carries clauses at level ADJUDICATED. Every record would be rejected and the tree would report as wholly unadjudicated. Fix the schema's verdict enum or this extractor; do not read the resulting rows as findings." >&2
  exit 1
fi

# Does this status name a clause at ADJUDICATED? Whole-line match: a substring test would let
# one code that is a prefix of another inherit its level.
adj_is_adjudicated() { adj_active && ld_has_line "$ADJ_CODES" "$1"; }

# (entry file at the consumer) + (target file at THEIRS). Either moving moves the digest.
#
# THIS IS ALSO WHERE `--list-adjudications` GETS ITS SUBJECT SET, and siting it here is the whole
# design. Every keyed row in this script — adj_check's ADJUDICATED arms, the LC-E19 title-join
# below, the OVERRIDE-SUPERSEDED detail prefix — asks THIS function for its key, so recording the
# call records the candidate set without restating who is adjudicable. Deriving that set from
# ADJ_CODES instead would have listed 1 of the reference consumer's 12 keyed subjects, because
# LC-E19 keys on a digest at level WARN. The listing is a byproduct of the classification, not a
# second opinion about it.
#
# THE UNKEYABLE CASE IS RECORDED TOO, as `-`. A row whose entry or target cannot be read is the
# one an operator most needs to see named; dropping it would make the listing quietly shorter in
# exactly the case adj_check itself treats as blocking.
#
# THE THIRD PARAMETER IS THE FIRING STATUS, and it is OPTIONAL because it is a property of the
# listing and never of the key. Every existing caller passes two arguments and computes the same
# digest it always did; a caller that knows its status hands it over so the accumulated row can
# carry the clause the record requires. Absent, the clause column is empty — which is what the
# unkeyable arm and any future caller that does not know its own status will print, and an empty
# cell an operator must resolve is better than a plausible wrong one.
adj_digest() { # $1 entry (consumer-relative), $2 core-relative target, [$3 firing status]
  local ef tb dg cl
  cl="$(adj_clause_of "${3:-}")"
  # `--no-filters`: the dist's work-tree attributes must not rewrite the consumer's bytes.
  # Through cr_hash (the same `--no-filters` blob id, no repository's attributes involved). A refused
  # path (2) leaves ef empty, which is the unkeyable branch below, never a match.
  ef="$(cr_hash "$CONSUMER" "$1" 2>/dev/null)"
  # NOT memo_rev_parse: that helper is `-q --verify`, and this call site is bare
  # `rev-parse <ref>:<path>` deliberately unconverted (CLAUDE.md's own note: bare rev-parse on
  # a missing path ECHOES ITS ARGUMENT and exits 128, `-q --verify` prints nothing — a different
  # failure mode). Reusing memo_rev_parse here would be a correctness change riding on a caching
  # change, not caching alone.
  tb="$(git -C "$DIST" rev-parse "$THEIRS:$(dist_path "$2")" 2>/dev/null)"
  # The fifth column is the STATUS, so the listing can hand adj_verdict the same clause-keyed core
  # source the gate used. The listing prints only the first four columns' worth plus the clause.
  if [ -z "$ef" ] || [ -z "$tb" ]; then
    [ -n "$ADJ_LIST_FILE" ] && printf '%s\t%s\t-\t%s\t%s\n' "$1" "$2" "$cl" "${3:-}" >> "$ADJ_LIST_FILE"
    return 1
  fi
  dg="$(printf '%s\n%s\n' "$ef" "$tb" | git -C "$DIST" hash-object --stdin)"
  [ -n "$dg" ] || return 1
  [ -n "$ADJ_LIST_FILE" ] && printf '%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$dg" "$cl" "${3:-}" >> "$ADJ_LIST_FILE"
  printf '%s\n' "$dg"
}

# jq is already a reconcile dependency (preclassify.sh, settings-merge.sh). Its ABSENCE must be
# loud: a register that cannot be read is not a register with nothing in it, and answering the
# second way round would turn a missing tool into a silent blanket exemption.
# NOT A PIPELINE INTO `grep -q`, and I54's message is the reason even though its grammar does
# not reach this shape: under `pipefail` a reader that stops at its first match SIGPIPEs the
# writer, and the pipeline then reports the WRITER's status — so a MATCH answers non-zero once
# the value clears the pipe buffer. Here a match means "adjudicated", so the failure direction
# would be a blocking row on a consumer who had recorded the verdict. Both sides are read into
# variables first and the test is a `case` per recorded line -- no pipe, and no here-string
# either (see `ld_has_line`).
# ONE SELECTION, THREE READERS. adj_records decides, per record under a digest, whether that
# record CLEARS; adj_lookup answers "does a vocabulary verdict clear this row", adj_verdict answers
# "which verdicts clear it", and `--list-adjudications` reads adj_verdict. None of them re-decides,
# so the gate, the `adjudicated=` prefix apply.sh keys on and the listing cannot disagree about
# what counts as a record.
#
# A VERDICT WITH NO EVIDENCE OF A READ USED TO CLEAR THE ROW, AND THAT IS WHAT THIS SELECTION
# FILTERS. The key was (digest, vocabulary verdict) and nothing else, so a schema-valid line whose
# digest was copied out of the listing cleared LC-A1 whatever its `reason` said. Measured on the
# reference consumer: 0 of 1011 register records carry any read evidence, and the nine records of
# one pull's re-read duty were written after 0 Read calls, on the strength of a rule-NUMBER grep
# that cannot find an extension restating a rule's content without citing its number.
#
# SO A RECORD CLEARS ONLY WHEN IT CARRIES `read`: {"entry_line", "core_line"}, and BOTH are found.
# entry_line must be a whole line of the BODY of the entry file the digest pins (frontmatter is
# excluded: it is quotable without opening the body); core_line must be a whole line of THIS CLAUSE'S CORE-SIDE TEXT, which is
# adj_core_text below. Both compare after tabs become spaces and leading and trailing whitespace is
# trimmed, and each must be at least 20 characters with at least 10 letters or digits and not a markdown heading -- a heading or a
# fragment is what a reader who never opened the file can still produce. Evidence is a LINE the
# row does not print, so it cannot be copied from the row: a draft that took hunk headers and a
# file hash could be satisfied by a loop over the listing without one line being read.
#
# THE CORE SIDE IS PER CLAUSE, AND A RANGE DIFF IS THE WRONG ANSWER FOR TWO OF THEM. LC-O15
# compares against the entry's own base_sha and LC-E19 fires on a title match core may have
# carried for releases, so `git diff BASE THEIRS` is EMPTY for both on an unchanged target --
# measured on a scratch copy of the reference consumer, all 8 keyed subjects of one range were
# LC-E19 on unchanged targets. Keyed on the range diff, those rows could never clear, and through
# adj_prefix apply.sh would re-prescribe retire over a recorded `still-additive`.
#
# THE LIMIT, STATED: this proves the recorder had a line of each side in hand. It acquits a script
# that quotes the first qualifying line of each side without judging, and a sound quote on a wrong
# verdict. It rules out a reason pasted nine times, evidence copied from the row, and a verdict
# whose recorder never held a line of the entry or of the core text. The record's own `entry` and
# `clause` fields are NOT consulted here: the digest keys the record, and the caller supplies the
# status and the target the core text is derived from.
#
# THREE READERS STAY UNFILTERED, ON PURPOSE. adj_register_contradictions compares verdicts under
# one key whether or not they clear -- a contradiction is a property of what was WRITTEN.
# adj_spent_note quotes a prior verdict to explain a re-fire, which is history, not clearance.
# audit-layer-debt.sh's owed / closes_owed / withdraws are obligations a record declares, and an
# older record without `read` still declared them. Only "does this record clear" changed: older
# records keep their history and every one of those readers, and do not clear.
#
# The core text and the entry are read only when a record under the digest carries `read`, so a
# register with none costs one jq pass per lookup, as before.
ADJ_READ_WHY=""
ADJ_READ_HALF=""; ADJ_READ_TOK="unrecorded"

adj_trim() { # $1 -> $1 with tabs as spaces and leading and trailing whitespace removed
  local s="${1//"$TAB"/ }"
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]}"}"
  printf '%s' "$s"
}
# At least 20 characters, at least 10 of them letters or digits, and not a heading: a table
# separator `|---|---|` or a rule line is content-free and could be quoted from any file unread.
adj_qualifies() { # $1 trimmed line -> 0 when it qualifies as read evidence
  [ "${#1}" -ge 20 ] || return 1
  local h="$1" an
  an="${1//[!A-Za-z0-9]/}"
  [ "${#an}" -ge 10 ] || return 1
  while [ "${h#\#}" != "$h" ]; do h="${h#\#}"; done
  if [ "$h" != "$1" ] && [ "${h# }" != "$h" ]; then return 1; fi
  return 0
}
adj_stage_trimmed() { # $1 source file, $2 destination -> the source with every line trimmed as adj_trim does
  LC_ALL=C tr '\t' ' ' < "$1" | LC_ALL=C sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' > "$2"
}
adj_line_in() { # $1 trimmed needle, $2 trimmed haystack file -> 0 when the needle is a WHOLE line of it
  ( LC_ALL=C grep -Fxq -e "$1" "$2" ) 2>/dev/null
}

# THE CLAUSE'S CORE-SIDE TEXT, keyed on the firing STATUS, which every caller already holds and
# which this file emits -- so the table cannot drift from the contract's ids. Every source is text
# this script already reads through git_show or git diff, in every mode including a degenerate
# range. Run with stdin from /dev/null: two call sites sit inside a loop reading a staged file.
#
# EVERY PRODUCER'S STATUS IS READ, AND A FAILURE MEANS "THIS RECORD DOES NOT CLEAR", NEVER A RUN
# REFUSAL. This helper decides whether ONE record clears, and adj_prefix reaches it from inside a
# `$( )`, where ld_refuse_staging would end only the subshell. So a read that fails returns 3, the
# caller marks the core half `core-unread`, and the row stays HARD naming that half: the failure
# direction is a blocking row the operator can read, not an empty core text that a quote then fails
# against silently, and not an exemption. A path ABSENT at a ref is not a failure -- it has no lines,
# which is the true answer (adj_show tells the two apart through the tree, as `have` does).
adj_show() { # $1 ref, $2 dist path, $3 destination -> 0 read (or absent at that ref, empty), 3 unreadable
  local _rc=0 _ls
  git_show "$1" "$2" > "$3" 2>/dev/null || _rc=$?
  [ "$_rc" -ne 0 ] || return 0
  _ls="$(git -C "$DIST" ls-tree --name-only "$1" -- "$2" 2>/dev/null)" || return 3
  [ -z "$_ls" ] || return 3
  : > "$3" || return 3
  return 0
}
adj_core_text() { # $1 status, $2 entry (consumer-relative), $3 core-relative target -> text on stdout; 3 = unreadable
  local cpath f _x _b _pl _fl _an _d _ut _ct
  # The entry is STAGED through cr_read and every reader below reads the stage. An unreadable entry
  # stages empty, as the direct read did; a REFUSED path (2) is unread core text, never an empty one.
  cpath="$(dist_path "$3")"; f="$LD_T/adj-core-entry"
  : > "$f" || return 3
  cr_read "$CONSUMER" "$2" > "$f" || { [ "$?" -ne 2 ] || return 3; }
  case "$1" in
    # LC-E4 / LC-E6, range-keyed: an added or removed line of the range diff, marker stripped. The
    # options are pinned so a consumer's diff config cannot move which lines count. Staged, so the
    # diff's own status is read rather than the awk's.
    EXTENSION-HOOK-DRIFT|EXTENSION-RETIRE-CANDIDATE)
      git -C "$DIST" -c diff.algorithm=myers diff --no-ext-diff --no-textconv --no-color -U0 \
          "$BASE" "$THEIRS" -- "$cpath" > "$LD_T/adj-diff" 2>/dev/null || return 3
      awk '/^@@/ { h = 1; next } /^diff --git / { h = 0; next } h && /^[-+]/ { print substr($0, 2) }' "$LD_T/adj-diff" || return 3 ;;
    # LC-E14: the span(s) the entry's extends: declares in the target, at BASE or at THEIRS.
    # EACH PART IS SPLIT BY PARAMETER EXPANSION, NOT BY `IFS=<tab> read _fl _an`. A tab is IFS
    # WHITESPACE, so read collapses the EMPTY file field shadow_parts emits for an anchor-only part
    # (`'#Anchor'`, the spelling E11 prescribes): the anchor landed in _fl, _an came back empty, the
    # part was skipped, and no core_line could clear the row (BL-711). Measured: `#X` read as
    # _fl=[X] _an=[], while the control `f.md#X` read as _fl=[f.md] _an=[X].
    EXTENSION-ANCHOR-DRIFT)
      _x="$(unquote "$(fm "$f" extends)")"
      shadow_parts "$_x" > "$LD_T/adj-parts" || return 3
      while IFS= read -r _pl; do
        _fl="${_pl%%"$TAB"*}"; _an="${_pl#*"$TAB"}"
        [ -n "$_an" ] || continue
        [ -n "$_fl" ] || _fl="$3"
        [ "$_fl" = "$3" ] || continue
        adj_show "$BASE" "$cpath" "$LD_T/adj-blob" || return 3
        section_of "$_an" < "$LD_T/adj-blob" || return 3
        adj_show "$THEIRS" "$cpath" "$LD_T/adj-blob" || return 3
        section_of "$_an" < "$LD_T/adj-blob" || return 3
      done < "$LD_T/adj-parts" ;;
    # LC-O15: the section(s) the override's shadows: names in the target, at its base_sha or THEIRS.
    # Split as LC-E14's arm above is, for the same reason: a tab is IFS whitespace, and read would
    # collapse an empty file field into the anchor's place.
    OVERRIDE-SUPERSEDED)
      _x="$(fm "$f" shadows)"; _b="$(fm "$f" base_sha)"
      shadow_parts "$_x" > "$LD_T/adj-parts" || return 3
      while IFS= read -r _pl; do
        _fl="${_pl%%"$TAB"*}"; _an="${_pl#*"$TAB"}"
        [ -n "$_an" ] || continue
        [ -n "$_fl" ] || _fl="$3"
        [ "$_fl" = "$3" ] || continue
        if [ -n "$_b" ]; then
          adj_show "$_b" "$cpath" "$LD_T/adj-blob" || return 3
          section_of "$_an" < "$LD_T/adj-blob" || return 3
        fi
        adj_show "$THEIRS" "$cpath" "$LD_T/adj-blob" || return 3
        section_of "$_an" < "$LD_T/adj-blob" || return 3
      done < "$LD_T/adj-parts" ;;
    # LC-E19: the core section(s) at THEIRS whose heading the title-join matched to this entry's,
    # re-derived with the same predicate and the same skeleton exclusion the firing arm uses.
    EXTENSION-TITLE-MATCHES-CORE)
      unnumbered_titles_of_file "$f" > "$LD_T/adj-ext-titles" || return 3
      adj_show "$THEIRS" "$cpath" "$LD_T/adj-theirs-blob" || return 3
      heading_titles_of_stream < "$LD_T/adj-theirs-blob" > "$LD_T/adj-theirs-heads" || return 3
      titles_only < "$LD_T/adj-theirs-heads" > "$LD_T/adj-theirs-titles" || return 3
      while IFS="$TAB" read -r _d _ut; do
        [ -n "$_ut" ] || continue
        ld_has_line "${SKELETON_TITLES:-}" "$_ut" && continue
        while IFS= read -r _ct; do
          [ -n "$_ct" ] || continue
          same_section "$_ut" "$_ct" || continue
          section_of "$_ct" < "$LD_T/adj-theirs-blob" || return 3
        done < "$LD_T/adj-theirs-titles"
      done < "$LD_T/adj-ext-titles" ;;
    # Any other clause that reaches this helper: the target file at THEIRS. A source, never a pass.
    *) adj_show "$THEIRS" "$cpath" "$LD_T/adj-blob" || return 3
       cat "$LD_T/adj-blob" || return 3 ;;
  esac
}

# WHERE TO LOOK, for the row. Never a line: anything printed here that would pass if pasted is
# evidence copied from the row. Hunk ranges are numbers, and core_line is matched against content.
adj_core_where() { # $1 status, $2 core-relative target -> a phrase naming the clause's core source
  local cpath hk
  cpath="$(dist_path "$2")"
  case "$1" in
    EXTENSION-HOOK-DRIFT|EXTENSION-RETIRE-CANDIDATE)
      hk="$(git -C "$DIST" -c diff.algorithm=myers diff --no-ext-diff --no-textconv --no-color -U0 \
              "$BASE" "$THEIRS" -- "$cpath" 2>/dev/null </dev/null \
            | awk '/^@@/ { n++; if (n <= 8) s = s (s == "" ? "" : ", ") $2 " " $3 } END { if (n > 8) s = s ", and " n - 8 " more"; print s }')"
      printf '%s' "an added or removed line (marker stripped) of \`git diff ${BASE} ${THEIRS} -- ${cpath}\`${hk:+, hunks ${hk}}" ;;
    EXTENSION-ANCHOR-DRIFT)
      printf '%s' "a line of the span(s) this entry's extends: declares in ${cpath}, at ${BASE} or at ${THEIRS}" ;;
    OVERRIDE-SUPERSEDED)
      printf '%s' "a line of the section(s) this entry's shadows: names in ${cpath}, at this entry's base_sha or at ${THEIRS}" ;;
    EXTENSION-TITLE-MATCHES-CORE)
      printf '%s' "a line of the core section in ${cpath} at ${THEIRS} whose heading this row matched" ;;
    *) printf '%s' "a line of ${cpath} at ${THEIRS}" ;;
  esac
}

# The instruction every keyed row carries, naming the field and its two members.
adj_read_ask() { # $1 status, $2 core-relative target
  printf '%s' " The record must also carry \`read\`: {\"entry_line\": <a line copied verbatim from this entry's body>, \"core_line\": <${1:+$(adj_core_where "$1" "$2")}>}, each at least 20 characters after trimming, at least 10 of them letters or digits, and not a heading. Copy both from what you READ: a grep with no hit gives you nothing to quote, which is the point, and a verdict without them does not clear."
}

# THE SELECTION. One `verdict<TAB>state` line per record under the digest, state one of `clears`,
# `no-read`, `entry`, `core`. Every field is prefixed with `x` because a TAB is IFS whitespace and
# `read` would collapse an empty field into its neighbour's place.
# THE ENTRY SIDE IS THE BODY, via body_of: frontmatter (`hooks:`, `shadows:`, `base_sha:`) is
# what a script can quote without opening the body. THE CORE SIDE IS CACHED per (status, target)
# for the run, so adj_prefix's lookup + verdict and adj_check's lookup derive it once, not three
# times; the key is a cksum of the pair, and a failed derivation is not cached.
adj_records() { # $1 digest, $2 status, $3 entry (consumer-relative), $4 core-relative target
  local v has el cl st hay_e="" hay_c="" ck
  # The register is staged through cr_read and jq reads the stage. A read that FAILED selects no
  # record, which is what the direct `jq … <file>` read gave on an unreadable file: its status went
  # to the empty `adj-recs` test below and nowhere else. The stage is never written as an empty
  # file standing in for the read: the failure returns here, on the same no-record path.
  cr_read "$CONSUMER" "$ADJ_REGISTER" > "$LD_T/adj-reg" 2>/dev/null || return 0
  jq -r --arg d "$1" 'select(.subject_digest == $d)
      | [ (.verdict // "" | tostring),
          (if (.read | type) == "object" then "1" else "0" end),
          (if (.read | type) == "object" then (.read.entry_line // "" | tostring) else "" end),
          (if (.read | type) == "object" then (.read.core_line // "" | tostring) else "" end) ]
      | map("x" + gsub("[\t\r\n]"; " ")) | join("\t")' "$LD_T/adj-reg" > "$LD_T/adj-recs" 2>/dev/null
  [ -s "$LD_T/adj-recs" ] || return 0
  while IFS="$TAB" read -r v has el cl; do
    v="${v#x}"; has="${has#x}"; el="$(adj_trim "${el#x}")"; cl="$(adj_trim "${cl#x}")"
    if [ "$has" != 1 ]; then
      st=no-read
    else
      if [ -z "$hay_e" ]; then
        if cr_read "$CONSUMER" "$3" > "$LD_T/adj-entry-raw" 2>/dev/null \
           && body_of "$LD_T/adj-entry-raw" > "$LD_T/adj-entry-body" \
           && adj_stage_trimmed "$LD_T/adj-entry-body" "$LD_T/adj-hay-entry"; then hay_e=ok; else hay_e=bad; fi
      fi
      if [ "$hay_e" != ok ] || ! adj_qualifies "$el" || ! adj_line_in "$el" "$LD_T/adj-hay-entry"; then
        st=entry
      else
        if [ -z "$hay_c" ]; then
          ck="$(printf '%s\t%s\t%s' "$2" "$3" "$4" | cksum | tr ' ' '-')"
          if [ -f "$LD_T/adj-hay-core.$ck" ]; then
            hay_c=ok
          elif ( adj_core_text "$2" "$3" "$4" ) < /dev/null > "$LD_T/adj-core-raw" \
             && adj_stage_trimmed "$LD_T/adj-core-raw" "$LD_T/adj-hay-core.$ck.tmp" \
             && mv "$LD_T/adj-hay-core.$ck.tmp" "$LD_T/adj-hay-core.$ck"; then hay_c=ok; else hay_c=bad; fi
        fi
        if [ "$hay_c" != ok ]; then
          st=core-unread
        elif ! adj_qualifies "$cl" || ! adj_line_in "$cl" "$LD_T/adj-hay-core.$ck"; then
          st=core
        else
          st=clears
        fi
      fi
    fi
    printf '%s\t%s\n' "$v" "$st"
  done < "$LD_T/adj-recs"
}

adj_verdict() { # $1 digest, $2 status, $3 entry, $4 target -> the verdict of every record that CLEARS
  cr_test "$CONSUMER" -f "$ADJ_REGISTER" || return 1
  command -v jq >/dev/null 2>&1 || return 2
  adj_records "$@" > "$LD_T/adj-vsel" || return 1
  awk -F'\t' '$2 == "clears" { print $1 }' "$LD_T/adj-vsel"
}

# 0 = a record with a vocabulary verdict clears this row. 1 = none recorded. 2 = jq absent.
# 3 = a record with a vocabulary verdict EXISTS under this digest and its `read` evidence is absent
# or not found; ADJ_READ_WHY then says which half failed, for the row. 3 is NOT this file's staging
# refusal: every caller reads it in the main shell, and adj_prefix's `|| return 0` takes it as "no
# token" -- the HARD row this writes is what blocks.
adj_lookup() { # $1 digest, $2 status, $3 entry, $4 target
  local _v _st _fv="" _fs=""
  ADJ_READ_WHY=""; ADJ_READ_HALF=""; ADJ_READ_TOK="unrecorded"
  cr_test "$CONSUMER" -f "$ADJ_REGISTER" || return 1
  command -v jq >/dev/null 2>&1 || return 2
  adj_records "$@" > "$LD_T/adj-sel" || return 1
  while IFS="$TAB" read -r _v _st; do
    ld_has_line "$ADJ_VERDICTS" "$_v" || continue
    [ "$_st" = clears ] && return 0
    [ -n "$_fs" ] || { _fv="$_v"; _fs="$_st"; }
  done < "$LD_T/adj-sel"
  [ -n "$_fs" ] || return 1
  case "$_fs" in
    no-read) ADJ_READ_HALF="no read evidence"; ADJ_READ_TOK="no-read-evidence"
             ADJ_READ_WHY="the record carries no \`read\` evidence" ;;
    entry)   ADJ_READ_HALF="read.entry_line not in the entry"; ADJ_READ_TOK="entry-line-absent"
             ADJ_READ_WHY="its read.entry_line is not a line of this entry's body: a substring is not a line; record one whole verbatim line of the entry body (at least 20 characters, 10 letters or digits, not a heading)" ;;
    core-unread)
             ADJ_READ_TOK="core-text-unread"
             ADJ_READ_HALF="the $(adj_clause_of "${2:-}") core text could not be read"
             ADJ_READ_WHY="the core text its read.core_line is checked against, $(adj_core_where "${2:-}" "${4:-}"), could not be read in this run, so the record is not cleared on an unread input; re-run, and if it persists the distribution clone is damaged" ;;
    *)       ADJ_READ_TOK="core-line-absent"
             ADJ_READ_HALF="read.core_line not in the $(adj_clause_of "${2:-}") core text"
             ADJ_READ_WHY="its read.core_line is not $(adj_core_where "${2:-}" "${4:-}") (verbatim, at least 20 characters, 10 letters or digits, not a heading)" ;;
  esac
  ADJ_READ_WHY="a record under this digest carries verdict '${_fv}' and does NOT clear it: ${ADJ_READ_WHY}"
  return 3
}

# WHY A SPENT VERDICT AND A NEVER-RECORDED ONE PRINTED THE SAME ROW, AND WHY THAT IS THE WHOLE
# DEFECT. A row can prescribe BOTH an edit to the entry AND a verdict keyed on adj_digest, which
# covers that entry's WORKING-TREE blob -- so an operator who records first and edits second has
# spent the record on the edit the row itself demanded. The register behaved exactly as designed;
# the PRESCRIPTION had no stated order. Measured on the reference consumer's own register at the
# 0.525.0 -> 0.526.0 apply: `steps-domain/retro-push-party-mode.md` carries `e92e17b43c9b` and
# `984d207e1fc1`, same verdict, 114 seconds apart.
#
# This does NOT re-grain the digest, and re-graining is the change NOT being made -- :509-517
# argues file-grain is the deliberately safe asymmetry, and expiry is the design. The operator's
# problem is only that an EXPIRED verdict and a NEVER-RECORDED one are indistinguishable in the
# row. This makes the first one say so.
#
# NARROWED ON A DIRTY WORKING TREE, AND THE NARROWING IS THE CHECK RATHER THAN POLISH. Unnarrowed,
# "a verdict exists for this entry under some other digest" fires on ordinary CROSS-PULL EXPIRY --
# core moved, nobody edited anything -- which is the normal state of every long-lived entry.
# Measured against the consumer's real register over that same range, with the current-key records
# withheld to reproduce the mid-pull state: 6 rows fired and ALL SIX WERE FALSE, every one clean in
# git with 2-28 historical digests apiece. Requiring the entry to be dirty takes that 6 to 0 while
# keeping the positive arm. A 100% false-positive rate is a check the operator switches off.
#
# THE GIT GUARD IS NOT OPTIONAL: outside a git repo `git diff --quiet` exits 128, which is neither
# 0 nor 1, and a bare `if git diff --quiet` would read that as "dirty" and restore the unnarrowed
# behaviour on exactly the consumers least able to diagnose it. Resolve the repo first and stay
# silent when there is none -- a note is a courtesy, and it is never worth a false one.
# NARROWED TO THE CLAUSE AS WELL, AND THAT NARROWING IS ALSO THE CHECK. An entry accumulates
# records under SEVERAL clauses -- the same file is keyed by the hook-drift re-read, by the
# anchor-grain re-read and by the title-join -- and `tail -1` over the entry alone answers with
# whichever question was decided LAST. Measured on the reference consumer's register, 471 rows: 8
# entries carry an LC-E19 record and for 3 of them the most recent record is LC-E4 or LC-E14, so
# an unnarrowed note would quote a ruling about a different question and tell the operator to
# re-record it. The control is the other 5, whose latest record IS the clause being reported.
#
# AN ABSENT CLAUSE ARGUMENT IS SILENCE, NOT A WILDCARD. A caller that cannot name its clause is
# the case where cross-clause quoting is guaranteed, so the empty string matches no record rather
# than every one -- a note is a courtesy and is never worth a false one.
#
# BOTH CALL SITES PASS `adj_clause_of`, NEVER `adj_clause_cell`, AND THE GUARD BELOW IS WHY. The
# CELL form prints a 135-character sentence on the unresolvable branch ("<no clause in ... carries
# code ...>"), so `$3` would never be empty, the guard could never fire, and the silence on an
# unresolvable clause would be produced by that sentence matching no register row instead. That
# reads identically to a guard that works and is this repo's check-that-cannot-fire shape: the
# cell's text is a MESSAGE for an operator and is not a clause id. `adj_clause_of` returns empty.
#
# THE CURRENT-DIGEST EXCLUSION IS LOAD-BEARING AND NOT A TIDINESS CLAUSE. A record under the row's
# OWN digest is reachable at the title-join emit -- `adj_lookup` answers 1 there for a verdict
# outside the schema's vocabulary and the `continue` does not fire -- so without `.subject_digest
# != $d` the helper quotes the operator's own current record back at them and accuses them of
# spending a verdict they have not spent.
adj_spent_note() { # $1 entry (consumer-relative), $2 the CURRENT digest, $3 the clause id -> prints a note, or nothing
  local prior
  cr_test "$CONSUMER" -f "$ADJ_REGISTER" || return 0
  command -v jq >/dev/null 2>&1 || return 0
  [ -n "${3:-}" ] || return 0
  cr_git "$CONSUMER" rev-parse --git-dir >/dev/null 2>&1 || return 0
  cr_git "$CONSUMER" diff --quiet --no-textconv -- "$1" 2>/dev/null && return 0
  cr_read "$CONSUMER" "$ADJ_REGISTER" > "$LD_T/adj-reg-note" 2>/dev/null || return 0
  prior="$(jq -r --arg e "$1" --arg d "$2" --arg c "$3" \
    'select(.entry == $e and .subject_digest != $d and .clause == $c)
     | "\(.verdict) (recorded \(.recorded_utc) under \(.subject_digest[0:12]))"' \
    "$LD_T/adj-reg-note" 2>/dev/null | tail -1)"
  [ -n "$prior" ] || return 0
  printf ' A verdict for this ENTRY under THIS CLAUSE is already recorded under a DIFFERENT subject digest [%s], and this entry has UNCOMMITTED edits — so this is a SPENT verdict rather than an unanswered one: the entry or its hooked core file moved after you recorded. Make every edit this pull prescribes FIRST, then read the digest, then record; recording before an edit to the same entry spends the record you just wrote. Re-record under the digest above.' "$prior"
}

# THE TOKEN A CONSUMER OF THIS ROW KEYS ON. Declared here, next to the only writer, and
# read by apply.sh -- which had no register reader of its own and therefore prescribed
# destructive work the project had already decided against (PC-S326's sibling, PC-S327).
ADJ_ROW_TOKEN="adjudicated"

# WHICH VERDICT MEANS "KEEP THE OVERRIDE". The vocabulary is the schema's, read above into
# ADJ_VERDICTS and never restated; what is NOT in the schema is which member says the shadow
# stays. That is a disposition, and it is declared here -- beside the token, in the file that
# already owns every other property of this row -- so apply.sh can resolve it rather than
# carrying a second copy of a vocabulary member.
#
# WHY THE DISPOSITION HAD TO BE NAMED AT ALL. apply.sh matched the token's PRESENCE and
# suppressed the retire sequence for ANY recorded verdict, so the suppression fired at 2 of 3:
# recording the honest `retire` is what made the retire steps unreachable, and the NOTE then
# told the operator that acting on them "would undo a decision, not complete one" -- true of
# this verdict alone. Hit live on the reference consumer's 0.427.0 -> 0.430.1 pull and filed as
# PC-S307. The over-generalisation ran from PC-S327's fix, which correctly stopped the sequence
# from overrunning a recorded keep and then applied it to the whole vocabulary without asking
# what the exemption ACQUITS.
#
# A NAME AND AN ENUM THAT DISAGREE ARE THE ONE WAY THIS CAN GO WRONG QUIETLY: rename the member
# in the schema and this string keeps resolving, apply.sh keeps branching, and every subject
# takes the OTHER arm forever. The membership assertion below is that join, and it can fire --
# it is checked against the schema enum this run actually read, not against a copy.
ADJ_KEEP_VERDICT="still-additive"

if adj_active && ! ld_has_line "$ADJ_VERDICTS" "$ADJ_KEEP_VERDICT"; then
  echo "layer-drift: ADJ_KEEP_VERDICT is '${ADJ_KEEP_VERDICT}', which is not a member of the verdict vocabulary read from ${ADJ_SCHEMA_REL} at ${THEIRS} ($(printf '%s' "$ADJ_VERDICTS" | tr '\n' ' ')). apply.sh branches the override retire-sequence on this name, so every recorded verdict would take the wrong arm. Fix the declaration or the schema enum; do not read the resulting rows as findings." >&2
  exit 1
fi

# THE "A VERDICT IS ALREADY RECORDED" PREFIX, IN ONE PLACE. Prints `adjudicated=<verdict> :: ` when
# the register already holds a verdict for this exact subject, and nothing otherwise.
#
# WHY IT IS A FUNCTION. The override-supersession block computed this inline and the two EXTENSION
# emits did not, so a recorded verdict cleared the `HARD-` block for an extension and `apply.sh`
# STILL emitted `WORKLIST extension-reread` for it — an unclosable work item, since `apply` is not
# clean while a WORKLIST row is outstanding and the only way to close it is a second register row
# under a digest that already has one, which is `HARD-REGISTER-CONTRADICTION` if the verdicts ever
# differ. Filed by the reference consumer as
# `PC-S331` (apply.sh's extension re-read ignoring a recorded verdict) after one run produced the `NOTE`
# and the `WORKLIST` shapes together, with all three verdicts recorded before the driver ran.
#
# The override block's own comment already argued for this ("Computed ONCE for all four emits below
# rather than pasted into each, so a fifth emit cannot forget it") — the scope was just one block
# too small, and the emit that forgot it was in a different one.
# Written with `${ADJ_ROW_TOKEN}=` spelled out rather than through a `printf` format, because I86
# greps for exactly that shape to prove the token has an EMITTER and not just a home. A `printf
# '%s=%s'` form writes the identical bytes and I86 cannot see it — the invariant would have gone
# green over a token nothing wrote. Keeping the literal shape keeps the check able to fire.
#
# THE STATUS IS PASSED THROUGH, AND NOT PASSING IT WOULD DOUBLE THE LISTING. This function and
# adj_check both ask adj_digest for the SAME subject on every adjudicable row, and the listing
# dedupes those two calls with `sort -u`. Once the accumulated row carries a clause, a call that
# withheld the status would write a clause-less twin of a row adj_check wrote with one, and the
# listing would name every adjudicable subject twice — a count that doubles is exactly the shape
# the mode's own stderr control is there to make readable, and it would be reporting a defect in
# this line.
adj_prefix() { # $1 entry, $2 target, [$3 firing status]
  local _d _v
  case "$2" in ''|'?') return 0 ;; esac
  _d="$(adj_digest "$1" "$2" "${3:-}" 2>/dev/null || true)"
  [ -n "$_d" ] || return 0
  adj_lookup "$_d" "${3:-}" "$1" "$2" 2>/dev/null || return 0
  _v="$(adj_verdict "$_d" "${3:-}" "$1" "$2" 2>/dev/null | head -1)"
  printf '%s' "${ADJ_ROW_TOKEN}=${_v} :: "
}

# WHAT THE ROW SAYS WHEN THE STATUS MAPS TO NO CLAUSE. Spelled out rather than left blank: a row
# that silently omits a required field is the defect this whole change exists to close, one level
# up. The status is quoted back so the operator can join it to the contract by hand.
adj_clause_cell() { # $1 status -> `LC-E14`, or a stated absence
  local c; c="$(adj_clause_of "$1")"
  if [ -n "$c" ]; then printf '%s' "$c"
  else printf '%s' "<no clause in ${ADJ_CONTRACT_REL} at ${THEIRS} carries code '$1' — resolve it there before recording>"; fi
}

# THE MACHINE-READABLE KEY EVERY HARD-LAYER-ADJUDICATION-MISSING ROW ENDS WITH, BUILT HERE ONCE.
# hard-blockers.sh and emit-report.sh carry ONLY this fragment of the detail (never the whole
# column), extracted by consumer-read.sh's CR_ADJKEY_FN. No value holds a space or `]`.
adj_key_frag() { # $1 status, $2 digest (or unkeyable|jq-absent), $3 read token
  local _c; _c="$(adj_clause_of "$1")"; [ -n "$_c" ] || _c="(unmapped)"
  printf ' [adjudication-key clause=%s subject_digest=%s read=%s]' "$_c" "$2" "$3"
}

adj_check() { # $1 status, $2 entry, $3 target
  adj_is_adjudicated "$1" || return 0
  case "$3" in ''|'?') return 0 ;; esac
  local d rc cl
  # THE CLAUSE ID IS PRINTED BESIDE THE DIGEST IN EVERY ARM, and for the same reason the digest is:
  # the record this row prescribes is refused without it (`clause` sits in the schema's `required`)
  # and it is not derivable from the row, because two clauses at one duty print messages differing
  # only in the quoted status name. Copied, never guessed — measured on the reference consumer, an
  # operator following the ONE worked example writes the example's id for every row, and a
  # wrong-but-well-formed id passes the schema and lands in an append-only register.
  cl="$(adj_clause_cell "$1")"
  d="$(adj_digest "$2" "$3" "$1")" || {
    # In list mode the unkeyable subject has already been recorded by adj_digest; a blocking row
    # is the classifier's job, and this mode is a reader.
    [ "$MODE" = list ] && return 0
    emit_raw HARD-LAYER-ADJUDICATION-MISSING "$2" "$3" \
      "row '$1' is clause ${cl} at level ADJUDICATED, but its subject digest could not be computed (entry or target unreadable), so no recorded verdict can be matched against it. This blocks rather than passes: an unkeyable row is the one case where 'no record found' and 'nothing to look up' are indistinguishable.$(adj_key_frag "$1" unkeyable unrecorded)"
    return 0
  }
  [ "$MODE" = list ] && return 0
  adj_lookup "$d" "$1" "$2" "$3"; rc=$?
  case "$rc" in
    0) return 0 ;;
    2) emit_raw HARD-LAYER-ADJUDICATION-MISSING "$2" "$3" \
         "row '$1' is clause ${cl} and needs a recorded verdict, and jq is not on PATH, so ${ADJ_REGISTER#"$CONSUMER"/} cannot be read. A register that cannot be read is not an empty one.$(adj_key_frag "$1" jq-absent unrecorded)" ;;
    3) emit_raw HARD-LAYER-ADJUDICATION-MISSING "$2" "$3" \
         "row '$1' is clause ${cl} at level ADJUDICATED, and ${ADJ_READ_WHY} [${ADJ_READ_HALF}]. A verdict clears only with evidence the entry was read against the core change. Append a NEW line to ${ADJ_REGISTER#"$CONSUMER"/} with clause ${cl}, subject_digest ${d}, your verdict and reason.$(adj_read_ask "$1" "$3")$(adj_key_frag "$1" "$d" "$ADJ_READ_TOK")" ;;
    *) emit_raw HARD-LAYER-ADJUDICATION-MISSING "$2" "$3" \
         "row '$1' is the layer conformance adjudication: its candidate set is mechanized and its verdict is yours. Record one line in ${ADJ_REGISTER#"$CONSUMER"/} with clause ${cl} and subject_digest ${d} and a verdict of $(printf '%s' "$ADJ_VERDICTS" | tr '\n' '|' | sed 's/|$//'), plus a reason. Both of those are COPIED from this row, not derived: the clause is the code this status maps to in ${ADJ_CONTRACT_REL} at ${THEIRS}, and a different clause produces a textually similar row. The digest covers this entry AND the core file it hooks at ${THEIRS}, so the verdict is spent the next time either one moves — it is not an exemption for the path.$(adj_read_ask "$1" "$3")$(adj_spent_note "$2" "$d" "$(adj_clause_of "$1")")$(adj_key_frag "$1" "$d" "$ADJ_READ_TOK")" ;;
  esac
}

# The raw printer, for rows adj_check itself emits: routing those back through emit() would
# recurse, and a blocking row is never itself adjudicable. Counted like emit (W2 above): every
# HARD-LAYER-ADJUDICATION-MISSING row is written here, so this is the writer whose lost row is an
# `apply` that proceeds.
emit_raw() {
  [ "$ld_emit_failed" -eq 0 ] || return 0
  printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4"; ld_wrote $?
}

# A contradiction is a property of the REGISTER, not of a row, so it is checked once. Records
# are compared in FILE ORDER: the later of two differing verdicts under one key is the one that
# must declare what it overturns.
#
# W3 above: the awk writes its rows straight to stdout, so its EXIT is the write status, and
# `/usr/bin/awk` exits 2 on a closed stdout and on EPIPE with SIGPIPE ignored (measured, both).
# A FAILED awk counts as ONE failure unit, because how many rows it printed before its write
# failed is not recoverable from here; N in the refusal is therefore a floor when this writer is
# the one that failed. A clean awk adds the rows it printed, not one unit -- the usual register
# has no contradiction, and a unit per run would put a row into every N that no row earned. The
# awk's OWN status is read, from PIPESTATUS,
# and not the pipeline's: under pipefail the pipeline answers with the rightmost non-zero stage,
# so an unparseable register (jq non-zero, awk clean) would read as a lost row, and jq failing
# on the EPIPE the awk's failure causes upstream says nothing the awk has not already said. What
# a failed jq means for the register is unchanged by this. The call site is in the main shell,
# which is what makes the count land.
adj_register_contradictions() {
  [ "$ld_emit_failed" -eq 0 ] || return 0
  adj_active || return 0
  cr_test "$CONSUMER" -f "$ADJ_REGISTER" || return 0
  command -v jq >/dev/null 2>&1 || return 0
  local _rc=0 _n=0
  # Staged through cr_read. A read that FAILED returns before the awk writer: the direct jq read
  # of an unreadable file printed nothing, its status was not the writer's, and no row came of it.
  cr_read "$CONSUMER" "$ADJ_REGISTER" > "$LD_T/adj-reg-contra" 2>/dev/null || return 0
  jq -r '[(.clause // ""), (.entry // ""), (.subject_digest // ""), (.verdict // ""), (.supersedes // ""), (.reason // "")] | @tsv' \
    "$LD_T/adj-reg-contra" 2>/dev/null \
  | awk -F'\t' -v OFS='\t' -v ldn="$LD_T/contradiction-rows" '
      { key = $1 "\x01" $2 "\x01" $3 }
      seen[key] && prev[key] != $4 && ($5 == "" || $6 == "") {
        print "HARD-REGISTER-CONTRADICTION", $2, $1,
          "the register states two different verdicts under one key (" prev[key] " then " $4 ") and the later record declares no supersedes plus reason. Undeclared, a lookup answers with whichever record is read and the blocking half of this tier depends on file order. Retraction is available; declare it."
        nrow++
      }
      { seen[key] = 1; prev[key] = $4 }
      END { print nrow + 0 > ldn }
    '
  _rc="${PIPESTATUS[1]}"
  # A clean awk adds the rows it printed (its END writes the count beside the other staged files),
  # so N stays "rows whose write returned 0"; a failed one is the single failure unit above. An
  # unreadable count on a clean exit adds nothing, which can only make N a floor.
  if [ "$_rc" -eq 0 ]; then
    _n="$(cat "$LD_T/contradiction-rows" 2>/dev/null)" || _n=0
    case "$_n" in ''|*[!0-9]*) _n=0 ;; esac
    ld_emit_ok=$(( ld_emit_ok + _n ))
  else
    ld_wrote "$_rc"
  fi
}
# Not in list mode: it prints a HARD- row in the classifier's four-field shape, and the listing
# is a five-field stream with one producer. The contradiction is a property of the register and
# is reported by every classify run, which is the run that gates.
[ "$MODE" = list ] || adj_register_contradictions

# Section anchors a markdown STREAM defines: `### 5c. T` headings + `**7a-post. T**`
# bold anchors (a layer entry may define 7a-post the bold way; see
# bold_anchors_of_file below for how a bold anchor is told from a bold prose list).
#
# Three tolerances, each paid for by a real miss:
#   `Check `  core wrote one check as `### Check 24.` while every other is
#             `### 24.`; a digit-anchored regex skipped it, so the v0.48.0 number
#             collision was invisible to the tool built to surface layer drift.
#   letter    two consumer extensions head their checks `## Check AP — …` /
#             `## Check VH — …`, which yielded ZERO anchors. Both are
#             `push_candidate: true` — they ARE the push queue, the entries most
#             likely to be absorbed — so absorption of either could never fire.
#   `—`       those same headings separate id from title with an em-dash, not a dot.
#
# The id shape stays deliberately narrow -- `24`, `3b`, `11a`, `H1`, `AP` -- and is
# NOT a general word. A permissive `[A-Z]*[a-z-]*` would read `### Scope.` as an
# anchor named "Scope" and start diffing prose sections against each other.
ANCHOR_RE='^#{2,4}[[:space:]]+(Check[[:space:]]+)?([0-9]+[a-z-]*|[A-Z]{1,3}[0-9]*)[[:space:]]*(\.|—)'
strip_anchor() { sed -E 's/^#+[[:space:]]+(Check[[:space:]]+)?//; s/[[:space:]]*(\.|—)$//'; }
anchors_of_stream() {
  { grep -Eho "$ANCHOR_RE" | strip_anchor
  } 2>/dev/null | grep -E '.' | sort -u
}
# A bold section ANCHOR (`**7a-post. Log Rotation …**`) against a bold PROSE LIST
# item (`**1. Narrative drift.** Rule text continues…`). Both open identically, so
# the opening is not the signal: what follows the CLOSING `**` is. An anchor's bold
# span IS the heading — it ends the line, or the heading wraps and never closes on
# it. A list item closes its label and then continues in plain prose.
#
# Paid for by a real miss, like the tolerances above. Matching the opening alone read
# a consumer's three-item rule-weakness triage list as sections 1/2/3 and collided
# them with core's retro steps 1/2/3: a defect reported on every pull, forever, in
# text that defines no section — and the remedy the message prescribes ("label the
# heading `### 1. [ext:<id>] …`") cannot be applied to a sentence. A detector that
# cannot be silenced by following its own advice teaches the operator to stop
# reading it, which is the failure the whole file is written against.
bold_anchors_of_file() {
  awk '
    /^\*\*(Check[ \t]+)?[0-9]+[a-z-]*\./ {
      if ($0 ~ /^\*\*[^*]*\*\*[ \t]*[^ \t]/) next   # label closes, prose follows -> list item
      id = $0
      sub(/^\*\*(Check[ \t]+)?/, "", id)
      sub(/\..*$/, "", id)
      print id
    }' "$1" 2>/dev/null
}
anchors_of_file() {
  { grep -Eho "$ANCHOR_RE" "$1" 2>/dev/null | strip_anchor
    bold_anchors_of_file "$1"
  } | grep -E '.' | sort -u
}

# --- THE UNNUMBERED ARM ---------------------------------------------------------------
# EVERYTHING ABOVE JOINS ON A NUMBER, AND MOST OF A REAL LAYER HAS NONE.
#
# `anchors_of_file` harvests only headings whose text begins with an integer or a short
# uppercase id, and the absorption block below is gated on its result being non-empty. An
# entry whose headings are ordinary prose -- `### Sprint-Ship Verification`, `## Rule 931
# -- Teammates deliver by file` -- yields nothing, so the ENTIRE catalog reconciliation is
# skipped for it and the entry can never be reported as absorbed, no matter how exactly
# core has since adopted it.
#
# Measured on the reference consumer with these very functions: 11 of its 38 extension
# entries yield an anchor, 27 yield none. Every one of its 8 role entries is in the blind
# 27, and so is every SKILL entry. The control is the same call against core's
# gate-validation.md, which yields 42 -- so the harvester works and the 27 is a real
# absence, not a broken probe. The consumer had already filed it
# (PC-S316-ABSORPTION-DETECTOR-JOINS-ONLY-ON-NUMBERED-ANCHORS, "both duplications found
# this pull were found by hand"), which is the shape of the whole defect: the tool whose
# job is to find duplicates was being used as a reason to trust that there were none.
#
# WHY THIS IS A SECOND PASS AND NOT A WIDER ANCHOR_RE. Widening the anchor grammar to
# accept prose would feed unnumbered headings into the number-keyed arms, and
# EXTENSION-CHECK-NUMBER-COLLISION has no meaning without a number -- it would start
# reporting that two sections "name TWO different checks" under an integer neither of them
# has. The comment above ANCHOR_RE names the same hazard from the other side. So the
# unnumbered set gets its own pass that can emit only the two absorption statuses.
#
# GRAIN LIMIT, STATED SO IT IS NOT MISTAKEN FOR COVERAGE: this pass reads markdown HEADINGS
# only. A bold prose anchor (`**Falsification ladder.**`) is not a heading and stays
# invisible here, so a clean run over an entry built out of bold labels is silence about a
# question that was never asked. That is the next arm, not this one.

# Every ##/###/#### heading in a stream as `depth<TAB>title`, normalized with any leading
# anchor and any [ext:]/[core] catalog label stripped. Same normalization as heading_text_for,
# because a title harvested one way and compared against a title harvested another way is two
# predicates wearing one name -- this file has already been bitten three times by exactly that
# (see heading_labelled_for).
heading_titles_of_stream() {
  awk '
    function nrm(s){ s=tolower(s); gsub(/[`*]/,"",s); gsub(/[^a-z0-9]+/," ",s); gsub(/^ +| +$/,"",s); return s }
    /^#{2,4}[ \t]+/ {
      h=$0; sub(/^#+[ \t]+/,"",h)
      d=0; while (substr($0, d+1, 1) == "#") d++
      gsub(/\[ext:[A-Za-z0-9_.-]+\][ \t]*/, "", h); gsub(/\[core\][ \t]*/, "", h)
      sub(/^(Check[ \t]+)?([0-9]+[a-z-]*|[A-Z]{1,3}[0-9]*)[ \t]*(\.|—)[ \t]*/, "", h)
      t = nrm(h); if (t != "") printf "%d\t%s\n", d, t
    }' 2>/dev/null | sort -u
}
titles_only() { cut -f2 | sort -u; }

# The extension's own heading titles MINUS the ones the numbered arm already owns.
# Derived by subtraction against `anchors_of_file`/`heading_text_for` rather than by a second
# "is this numbered" grammar, so the two passes cannot disagree about which headings they
# each cover, and a heading can never be reported twice for one absorption.
#
# RUNS INSIDE `$( )`, so a failed staging write RETURNS 3 and the caller refuses. Every other
# path ends in an explicit `return 0`: the status of the final pipeline was never read, and it is
# not read now -- the caller keys on the 3 alone.
unnumbered_titles_of_file() {
  _f="$1"; _claimed=""; _anchors="$(anchors_of_file "$_f")"
  printf '%s\n' "$_anchors" > "$LD_T/unnumbered-anchors" || return 3
  while IFS= read -r _a; do
    [ -n "$_a" ] || continue
    _t="$(heading_text_for "$_a" < "$_f")"
    [ -n "$_t" ] && _claimed="${_claimed}${_t}
"
  done < "$LD_T/unnumbered-anchors"

  # A CONTAINER FOR A NUMBERED SECTION BELONGS TO THE NUMBERED ARM.
  #
  # `## XH1 (harness meta-check)` wrapping `### XH1. [ext:gate-validation-domain] Harness
  # meta-check — …` is one section written at two levels, and only the inner one carries the
  # anchor. The outer one has no number, so it lands here, and its title still matches core's
  # `### H1. Harness meta-check …` — a row against an entry that had ALREADY done the one
  # thing core asks for, labelling its catalog at the point of use. That is the resolved state
  # being reported as a defect, which is the failure `heading_labelled_for` was added to end,
  # arriving through a heading that function never looks at.
  #
  # So an unnumbered heading that OPENS with an anchor this same file declares is the numbered
  # arm's subject, not this one's. Derived from the same harvest, so the two arms cannot
  # disagree about which heading each owns.
  _anchor_re=""
  while IFS= read -r _a; do
    [ -n "$_a" ] || continue
    _anchor_re="${_anchor_re}${_anchor_re:+|}$(printf '%s' "$_a" | sed 's/[][\.*^$(){}?+|/]/\\&/g')"
  done < "$LD_T/unnumbered-anchors"

  grep -nE '^#{2,4}[[:space:]]+' "$_f" 2>/dev/null | while IFS= read -r _line; do
    _raw="${_line#*:}"
    _bare="$(printf '%s' "$_raw" | sed -E 's/^#+[[:space:]]+//')"
    # A COUNT FROM A PIPE, NOT `grep -q`. `printf | grep -q` under pipefail answers with the
    # WRITER's EPIPE once the value clears the pipe buffer, so the test reports 'not found' on
    # input that contains the pattern — permanently, and here that would silently re-admit the
    # container headings this block exists to drop (I54/I54b). `grep -c` reads to EOF, so the
    # writer cannot EPIPE; and a here-string, the previous spelling, reads a value that could
    # not be staged as an EMPTY one (see `ld_has_line`). `grep -c`'s 1 on zero is an answer.
    _hit=0
    if [ -n "$_anchor_re" ]; then
      _hit="$(printf '%s\n' "$_bare" | grep -cE "^(Check[[:space:]]+)?(${_anchor_re})([^A-Za-z0-9]|$)")" || _hit=0
    fi
    [ "$_hit" -gt 0 ] && continue
    printf '%s\n' "$_raw"
  done | heading_titles_of_stream | while IFS="$TAB" read -r _d _t; do
    [ -n "$_t" ] || continue
    ld_has_line "$_claimed" "$_t" || printf '%s\t%s\n' "$_d" "$_t"
  done
  return 0
}

# --- SKELETON HEADINGS ARE NOT SECTIONS -----------------------------------------------
# `## Identity`, `## Responsibilities`, `## Context Loading`, `## Validation Checklist` are
# the SHAPE of a role file, not the content of one. A consumer role extension that adds
# bullets under `## Responsibilities` shares that heading with core because both are filling
# in the same document skeleton -- it is not carrying a duplicate of core's section, and
# telling the operator to retire it would be telling them to delete the only copy of the
# consumer's own text.
#
# Measured: on the reference consumer this class was 6 of the 20 rows the title join produced
# on first contact, and it is the class with no defensible reading at all -- `identity` vs
# `identity` scores a perfect match and means nothing.
#
# DERIVED, NEVER LISTED. A title is skeletal iff it heads a section in TWO OR MORE core
# rulebook files at `theirs`. That is what "part of a shared document shape" MEANS, and it
# needs no judgement call: a section that exists once in the rulebook is a section, and one
# that recurs across files is a form field. The rulebook set itself comes out of
# core-manifest.md's `rulebook:` list rather than a glob written here, so a new rulebook
# subtree is covered the release it is declared, not the release someone remembers this file.
#
# THE MANIFEST'S PATHS ARE CONSUMER-RELATIVE AND THE TWO LAYOUTS DO NOT SHARE A PARENT.
# `team-roles/*.md` lives at `core/team-roles/` in the distribution while every other rulebook
# glob lives under `core/skills/ai-dlc/`, so listing one subtree and matching the globs inside
# it silently drops the entire role set. That is not a hypothetical: the first cut of this
# function did exactly that, and the result was not an error — it was a set of 24 files with
# every role file missing, which reads exactly like a complete one. `dist_path` is the single
# home of that mapping (invariant I33 forbids walking up from one core file to find another),
# so every glob goes through it.
#
# A GLOB THAT MATCHES NOTHING IS THE FAILURE, so it is reported per glob rather than by
# checking whether the total is non-empty. A partial set and a complete set are both non-empty.
glob_lines() { # glob_lines <shell-glob>  < lines -> the non-empty lines the glob matches, in order
  local _p
  while IFS= read -r _p; do
    [ -n "$_p" ] || continue
    case "$_p" in $1) printf '%s\n' "$_p" ;; esac
  done
}
#
# A 125 FROM THE MEMO RETURNS 125, from the manifest read, the tree listing, and every rulebook
# blob `skeleton_titles_of` reads; its caller refuses. It used to be discarded at all three, and
# one unreadable cached object moved the skeleton set at rc 0: measured on the layer-title-join
# world, the tree listing, the manifest, or one role file whose `.c` could not be read each added
# a FALSE EXTENSION-TITLE-MATCHES-CORE row on the document skeleton `## Shared Skeleton`, and the
# other role file's dropped a true one. Any OTHER failure keeps its old reading: 1, and the warning.
rulebook_files_of() {
  local _gr=0 _lt=0
  _globs="$(git_show "$1" core/skills/ai-dlc/core-manifest.md | awk '
    /^rulebook:/ { inblk=1; next }
    inblk && /^[a-z_]+:/ { inblk=0 }
    !inblk { next }
    /^[[:space:]]*-[[:space:]]*/ { g=$0; sub(/^[[:space:]]*-[[:space:]]*/,"",g); print g }')" || _gr=$?
  [ "$_gr" -ne 125 ] || return 125
  [ -n "$_globs" ] || return 1
  # memo_ls_tree (lib.sh) caches the FULL, unfiltered `ls-tree -r --name-only <ref>` per
  # <dist,ref> in the SHARED cross-process cache, so every other call site in this render
  # that wants the same ref's tree (with a different or no pathspec) is a cache hit rather
  # than a second `git ls-tree`. The `core/` prefix filter that used to be git's `-- core/`
  # pathspec is applied here instead, on the cached full listing -- `ls-tree` matches a
  # pathspec by literal PREFIX (never a glob), so this is byte-identical to what git would
  # have returned for `-- core/`.
  _tree="$(memo_ls_tree "$DIST" "$1")" || _lt=$?
  [ "$_lt" -ne 125 ] || return 125
  _tree="$(printf '%s\n' "$_tree" | grep '^core/' || true)"
  [ -n "$_tree" ] || return 1
  # FED BY A PIPE, AND ITS STATUS IS READ. This runs in a pipeline stage inside `$( )`, where a
  # staged file would have nowhere to refuse from; a pipe has no temp file to lose, the loop reads
  # to EOF so its writer cannot EPIPE, and a failure RETURNS 3, which `skeleton_titles_of`'s
  # caller reads. The matches are collected and printed with the `printf '%s\n'` each one was
  # printed with before, and `_n` is whether any matched.
  # The filter is a FUNCTION rather than an inline loop because bash 3.2 closes a `$( )` at the
  # first unbalanced `)` -- a `case` pattern inside one is a syntax error there.
  local _m
  for _g in $_globs; do
    _dg="$(dist_path "$_g")"
    _n=0
    _m="$(printf '%s\n' "$_tree" | glob_lines "$_dg")" || return 3
    [ -n "$_m" ] && { printf '%s\n' "$_m"; _n=1; }
    [ "$_n" -gt 0 ] || printf '%s\n' \
      "layer-drift: WARNING — core-manifest.md declares rulebook glob '${_g}' (distribution path '${_dg}') and it matches NO file at $1. The skeleton-heading exclusion is running on a PARTIAL rulebook set, which reads exactly like a complete one." >&2
  done
}

skeleton_titles_of() {
  rulebook_files_of "$1" | while IFS= read -r _p; do
    [ -n "$_p" ] || continue
    # Both readers run to EOF, so the serve cannot be cut short; a 125 is a read that failed.
    git_show "$1" "$_p" | heading_titles_of_stream | titles_only || { [ "$?" -ne 125 ] || exit 125; }
  done | sort | uniq -d
}

# Normalized heading TEXT for a given anchor, from a stream on stdin.
# e.g. anchor "1a" in "### 1a. Prior-Decision Search (settled corpus)" -> "prior decision search settled corpus"
heading_text_for() { # heading_text_for <anchor>  < stream
  # LC_ALL=C for the reason at the anchor_arm call site: a Latin-1 byte before the match aborts awk.
  LC_ALL=C awk -v a="$1" '
    function nrm(s){ s=tolower(s); gsub(/[`*]/,"",s); gsub(/[^a-z0-9]+/," ",s); gsub(/^ +| +$/,"",s); return s }
    $0 ~ ("^#{2,4}[ \t]+(Check[ \t]+)?" a "(\\.|—)") || $0 ~ ("^\\*\\*(Check[ \t]+)?" a "\\.") {
      h=$0; sub(/^#+[ \t]+/,"",h); sub(/^\*\*/,"",h); sub(/^Check[ \t]+/,"",h)
      sub("^" a "(\\.|—)[ \t]*","",h)
      # Strip the catalog label before normalizing, or "[ext:foo]" becomes part of the
      # title and a correctly-labelled heading can never match the core title.
      gsub(/\[ext:[A-Za-z0-9_.-]+\][ \t]*/, "", h); gsub(/\[core\][ \t]*/, "", h)
      print nrm(h); exit
    }' 2>/dev/null
}

# Does the heading at <anchor> carry an explicit catalog label?
#
# A labelled heading is the RESOLVED state of a number collision, not a violation:
# `### 25. [ext:foo] …` and core's `### 25.` name their catalogs at the point of use,
# which is exactly what the v0.49.0 crosswalk asks for.
#
# `validate-layer-entries.sh` learned this in v0.53.0. THIS script did not, so after a
# consumer correctly relabelled all 16 of its colliding headings, layer-drift went on
# reporting 11 collisions — on every pull, forever, for entries that are FIXED. It is
# report-only, so it corrupts nothing; it just trains the operator to stop reading the
# reconcile report. A report that is always wrong is a report nobody reads.
#
# Third instance in this project of the same defect: TWO implementations of one
# predicate, drifting apart. (readopt-override's resolver vs layer-drift's;
# register-drift's resolver vs layer-drift's; now this.)
heading_labelled_for() { # heading_labelled_for <anchor>  < stream
  awk -v a="$1" '
    $0 ~ ("^#{2,4}[ \t]+(Check[ \t]+)?" a "(\\.|—)") || $0 ~ ("^\\*\\*(Check[ \t]+)?" a "\\.") {
      print ($0 ~ /\[ext:[A-Za-z0-9_.-]+\]|\[core\]/) ? "yes" : "no"; exit
    }' 2>/dev/null
}

# Do two normalized headings describe the same section? Jaccard over significant
# tokens (>=0.6), OR near-total containment of the shorter title in the longer
# (>=0.75, which forgives an appended provenance tag like "[PI-S259-1 addendum]").
#
# The old rule -- >=2 shared tokens among the first 4 significant words -- was far
# too loose to carry the weight now placed on it. Verified: consumer check 22
# "Smoke test evidence (deploy-validate gate only)" and core check 11 "Smoke test
# coverage for user-facing changes?" share {smoke, test} and were judged the SAME
# section. Since a title match now drives EXTENSION-RETIRE-CANDIDATE, that pair
# would have told a consumer to delete a live deploy-validate check. A loose title
# match is worse than no title match: it turns a reporting tool into a data-loss bug.
#
# Consumer gate-validation check NUMBERS remain a sanctioned separate namespace
# (core's "Consumer-catalog crosswalk"), so a bare number match is never evidence
# of absorption on its own — the titles must agree too.
# --- OVERRIDE-ASSERTS-SHADOW-SURVIVES -------------------------------------------------
# THE BODY MUST BE FLATTENED BEFORE MATCHING, and this is not a style choice. Layer bodies
# are hard-wrapped at ~72 columns, so the claim splits across a newline: the reference
# consumer's second instance wraps between "Every other part of" and "Check 14". Every
# line-based grep for it returns ZERO, which reads exactly like the claim not being there.
# That false zero was measured while choosing this predicate, on a probe written to be the
# CONTROL for a different question.
#
# WHAT DISCRIMINATES, MEASURED. A bare survival-vocabulary scan (unchanged / still governs /
# untouched / survives) matches 5 of the reference consumer's 13 overrides and only 2 are
# real -- the unshippable shape this repo forbids. The three false ones are each a claim
# about something OUTSIDE the shadowed span, and they separate on ONE structural signal: the
# noun the claim is about.
#   - "the seven-precondition evaluation ... apply unchanged"    -> subject is another FILE
#   - "a repair edits the artifact on UNCHANGED scope"           -> adjectival; no referent
#   - "(Rule 5 fast-track still applies)"                        -> a DIFFERENT named unit
#   - "the audit basis recorded below holds unchanged"           -> the override is own body
# So the predicate requires a scope phrase whose noun is the SHADOWED GRAIN -- section,
# check, rule, clause. That takes the false-positive set to ZERO across all 13, and it is
# also why no separate carve-out is needed for the legitimate shape the grain warning names:
# "the rest of the FILE is unchanged" is TRUE for an override shadowing one section, and
# `file` is not in the noun set, so it cannot match. That is a structural exclusion, not a
# suppression list.
#
# THE GAP IS PUNCTUATION-FREE (`[a-z0-9 ]{0,20}`) on purpose. Allowing punctuation lets the
# phrase bleed across clause boundaries and join a scope word in one sentence to a noun in
# the next, which is the same containment degeneracy same_section() records below.
#
# WHAT IT DOES NOT CATCH, STATED PLAINLY. An override shadowing a SUB-heading whose body
# correctly says the surrounding PARENT section is unchanged would match, because the noun is
# still `section`. No instance exists on the reference consumer, and the status is
# report-only, so the cost is one line an operator dismisses. Closing it means joining each
# named construct to the shadowed span's text at base_sha -- both real instances name the
# constructs they claim survive, in an em-dash list -- which is the strengthening path if an
# operator ever reports that false positive.
SURVIVAL_SCOPE_RE='(surrounding|rest of the|remainder of the|every other part of|other parts of|rest of this)[ ]?[a-z0-9 ]{0,20}(section|check|rule|clause)'
SURVIVAL_CLAIM_RE="unchanged|untouched|still governs?|still applies|still holds?|remains in force|survives?|is core's"
asserts_shadow_survives() { # asserts_shadow_survives <body-text>  -> 0 if it makes the claim
  # NOT A PIPE INTO `grep -q`, AND NOT A HERE-STRING EITHER. lib.sh arms an EXIT trap in every
  # sourcing shell, and with one armed bash reports a builtin writer's EPIPE (`printf: write error:
  # Broken pipe`) when its reader leaves early, which `grep -q` does at its first match. A
  # here-string reads a value that could not be staged as EMPTY (see `ld_has_line`). So both
  # readers take a pipe and read to EOF: `grep -o` prints every match, `grep -c` counts them.
  local _flat _scoped _n
  _flat="$(printf '%s' "$1" | tr '\n' ' ' | tr -s ' ')"
  _scoped="$(printf '%s\n' "$_flat" | grep -oiE "$SURVIVAL_SCOPE_RE.{0,250}")" || return 1
  _n="$(printf '%s\n' "$_scoped" | grep -ciE "$SURVIVAL_CLAIM_RE")" || _n=0
  [ "$_n" -gt 0 ]
}

same_section() { # same_section <textA> <textB>
  [ -n "$1" ] && [ -n "$2" ] || return 1
  ( awk -v A="$1" -v B="$2" '
    BEGIN {
      split("the a an of and for to in on this its only gate gates", s, " ")
      for (i in s) stop[s[i]] = 1
      n = split(A, x, " "); for (i = 1; i <= n; i++) if (!(x[i] in stop)) a[x[i]] = 1
      n = split(B, y, " "); for (i = 1; i <= n; i++) if (!(y[i] in stop)) b[y[i]] = 1
      for (k in a) { na++; u++; if (k in b) inter++ }
      for (k in b) { nb++; if (!(k in a)) u++ }
      if (u == 0 || na == 0 || nb == 0) exit 1
      smaller = (na < nb) ? na : nb
      # NOTE: this awk is a single-quoted string. No apostrophes below, ever.
      #
      # Containment forgives an appended provenance tag -- but it DEGENERATES when the
      # shorter title has ONE significant token: inter/smaller is then 1/1 = 1.00 for any
      # title containing that word, and the OR short-circuits the jaccard test. The core
      # heading "### 2. Deploy" reduces to {deploy} (the stoplist eats gate/gates), so
      # every consumer heading naming deploy matched it at jaccard 0.12-0.20. Twelve of
      # the 166 anchored core headings reduce to one token: not a one-file accident.
      #
      # Requiring smaller >= 2 is the same rule as "containment needs >=2 shared
      # significant tokens": at 0.75, smaller=2 already forces inter=2.
      #
      # The cost is a real false NEGATIVE, not the impossibility it looks like: with a
      # 1-token core title and inter=1, jaccard is 1/nb, so a 2-token ext title scores
      # 0.5 and is now missed. That is the correct trade here -- this predicate drives
      # EXTENSION-RETIRE-CANDIDATE, which proposes DELETION, and a loose title match is
      # worse than no title match (see above).
      exit (inter / u >= 0.6 || (smaller >= 2 && inter / smaller >= 0.75)) ? 0 : 1
    }' )
}

# Extract the section named by <id> from a markdown stream on stdin.
# Prints nothing (rc 1) if no heading matches.  Defined in lib.sh — one resolver.

# ---------------------------------------------------------------------------
# Overrides
# ---------------------------------------------------------------------------
_lw_rc=0
layer_files "$OVR_DIR" > "$LD_T/overrides" || _lw_rc=$?
[ "$_lw_rc" -eq 0 ] || ld_refuse "the walk of $OVR_DIR" "$_lw_rc"
while IFS= read -r f; do
  # A failed write ends the scan here -- see ld_emit_failed. An entry scanned after it would run
  # its `$( )` captures against a leaked stdout buffer, and emit nothing anyway.
  [ "$ld_emit_failed" -eq 0 ] || break
  [ -n "$f" ] || continue
  # The walk names the entry ROOT-RELATIVE; its bytes are STAGED once through cr_read, and every
  # reader below reads the stage as `$f`. An unreadable entry stages empty, as a direct read of it
  # yielded nothing; the walk's names never carry `..`, so cr_read's refusal cannot arise here.
  entry="$f"; f="$LD_T/entry-ovr"
  # The status is READ, never folded into success: a failure on a READABLE entry is the stage's write
  # failing, which refuses; on an unreadable entry the stage holds what the direct read yielded
  # (the redirect has already emptied it), exactly as `fm` reading the entry itself saw it.
  _st_rc=0; cr_read "$CONSUMER" "$entry" > "$f" 2>/dev/null; _st_rc=$?
  if [ "$_st_rc" -ne 0 ] && cr_test "$CONSUMER" -r "$entry"; then ld_refuse_staging "staging the override ${entry}" "$_st_rc"; fi
  shadows="$(fm "$f" shadows)"; base_sha="$(fm "$f" base_sha)"
  tgt="$(printf '%s' "${shadows%%#*}" | tr -d ' ' | sed 's/,.*//')"
  [ -n "$tgt" ] || { emit OVERRIDE-ANCHOR-UNRESOLVED "$entry" "?" "no shadows: target"; continue; }
  cp="$(dist_path "$tgt")"

  # base_sha provenance — fail LOUD, never skip (this is the whole point).
  if [ -z "$base_sha" ]; then
    emit HARD-OVERRIDE-BASE-UNRESOLVABLE "$entry" "$tgt" "no base_sha in frontmatter"; continue
  fi
  if ! git -C "$DIST" rev-parse -q --verify "${base_sha}^{commit}" >/dev/null 2>&1; then
    if cr_git "$CONSUMER" rev-parse -q --verify "${base_sha}^{commit}" >/dev/null 2>&1; then
      subj="$(cr_git "$CONSUMER" log -1 --format='%s' "$base_sha" 2>/dev/null | cut -c1-40)"
      emit HARD-OVERRIDE-BASE-CONSUMER-SHA "$entry" "$tgt" "base_sha $base_sha is a CONSUMER commit (${subj}); must be a distribution sha"
    else
      emit HARD-OVERRIDE-BASE-UNRESOLVABLE "$entry" "$tgt" "base_sha $base_sha resolves in neither repo"
    fi
    continue
  fi

  # The fourth separately-asked question, and the only one whose answer is DELETE THIS ENTRY.
  # Every other status asks whether the override is still correct. This asks whether it is still
  # NEEDED -- core may since have provided the thing the entry was written to work around. The
  # pull could not previously tell the difference: a superseded override presents as ordinary
  # section drift, which reads as "re-adopt the new wording", not "you can retire this". So the
  # entry survives, and because an override replaces its whole section it goes on freezing every
  # unrelated line in that span at its base_sha. That is how v0.268.0's Check 14 fix failed to
  # reach the reference consumer. The declaration lives in core's layer-contract.yaml; matching
  # is on the SAME normalised shadows: key the double-shadow arm uses, so a spelling difference
  # cannot hide a supersession.
  # A SUPERSESSION NEEDS NO CONFIGURATION TO BE ONE, and gating the emission on
  # `settings_env_key` made the cheapest retirement class UNDECLARABLE.
  #
  # The v0.271.0 precedent is the CONFIGURED shape: core turned a hardcoded set into data and
  # handed the consumer an AI_DLC_* key to declare its own value in. That is one of two ways
  # core stops needing an override. The other is simply ADOPTING the entry's prose -- core
  # takes the paragraph, and the consumer's copy is now a duplicate that freezes its whole
  # shadowed span for nothing. There is no key to write, because there is nothing to
  # configure. That row could be authored in layer-contract.yaml and this line would silently
  # never fire on it, so the contract would carry a declaration with no reader: exactly the
  # cannot-fire class I36 exists to catch, arriving through the data side where I36 does not
  # look. Measured against the reference consumer, three of its eleven overrides retire by
  # adoption and none of them by configuration.
  #
  # `supersessions_of` already emits the row with an empty env field, and apply.sh already
  # branches on the absence of the `replaces_with=` token to render the single worklist row
  # instead of the two ATOMIC ones. Both ends worked; only this guard did not. So the flag is
  # WHETHER A ROW MATCHED, and `s_env` decides only which sentence the operator reads --
  # and the env-less detail must not carry the token at all, or apply.sh parses an empty key
  # out of it and emits a 1/2 row telling the operator to write nothing into settings.json.
  #
  # THE JOIN IS PER (file, anchor) PAIR. IT WAS AGAINST THE WHOLE `shadows:` STRING, WHICH IS A
  # CHECK THAT CANNOT FIRE ON THE ENTRIES MOST WORTH FIRING ON. `norm` of
  # `steps/retro.md#3. A, #4a. B, #5. C` is not `norm` of `steps/retro.md#4a. B`, so an entry
  # bundling four anchors could never match a declaration naming one of them -- and the more
  # anchors an entry bundles the more unrelated core text it freezes, which is exactly the entry
  # a retirement signal exists for. Every drift arm below already reads this value through
  # `shadow_parts` (lib.sh, the ONE reading of `shadows:`, and its own header records two prior
  # forks of that reading); this arm alone did not.
  #
  # MEASURED ON THE REFERENCE CONSUMER AT 0.310.0, AND IT IS A LIVE MISS, NOT A HYPOTHETICAL:
  # `overrides/steps__retro__domain-sections.md` shadows four retro anchors, one of which is
  # `steps/retro.md#4a. Close-Out Sweep` -- declared superseded by core at 0.281.0 with
  # `AI_DLC_SNAPSHOT_STRIKETHROUGH`. Whole-string join, real tree, real pull range: 0 rows. Same
  # tree, same range, that one anchor alone in `shadows:`: 1 row. The entry's own `reason:`
  # records two successive re-adoptions of that very section, one of which it calls WRONG, so
  # the signal it never received is the one it needed most.
  #
  # AND A MULTI-ANCHOR HIT PRESCRIBES A DIFFERENT ACTION, so this could not be a one-line join
  # fix. `readopt-override.sh --stamp retire` DELETES THE FILE -- there is no per-anchor retire --
  # and on that entry it would throw away three anchors core has NOT superseded. A multi-anchor
  # hit therefore carries a `retire_anchor=` token and prescribes NARROWING `shadows:`. The
  # single-anchor detail is unchanged byte for byte: apply.sh's `replaces_with=` prefix contract
  # is asserted downstream, and for a single-anchor entry deleting the file really is the remedy.
  #
  # Both sides go through `shadow_parts` and `norm`, so a single-part entry matches exactly what
  # it matched before. The key is `norm(file)#norm(anchor)`; `norm` collapses everything outside
  # [a-z0-9] to spaces, so its output can never contain a `#` and neither side can forge the
  # separator out of its own text.
  #
  # Every feed below is STAGED with its producer's status read (`shadow_parts`, `supersessions_of`)
  # or piped with the capture's status read -- see `ld_has_line` for why no here-string survives.
  ent_keys=""
  _sp_rc=0; _sp_v="$(shadow_parts "$shadows")" || _sp_rc=$?
  [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the shadow parts of ${entry}" "$_sp_rc"
  ld_stage "$LD_T/ent-parts" "$_sp_v" "the shadow parts of ${entry}"
  # Each part split by parameter expansion, as adj_core_text's are: a tab is IFS whitespace, and
  # read would move an anchor-only part's anchor into p_file. Latent here, because an entry whose
  # first part names no file is OVERRIDE-ANCHOR-UNRESOLVED above and never reaches this loop.
  while IFS= read -r p_line; do
    p_file="${p_line%%"$TAB"*}"; p_anchor="${p_line#*"$TAB"}"
    [ -n "$p_file$p_anchor" ] || continue
    ent_keys="${ent_keys}$(norm "$p_file")#$(norm "$p_anchor")${TAB}${p_file}#${p_anchor}
"
  done < "$LD_T/ent-parts"
  _sp_rc=0
  ent_nparts="$(printf '%s\n' "$ent_keys" | awk 'NF{n++} END{print n+0}')" || _sp_rc=$?
  [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the anchor count of ${entry}" "$_sp_rc"

  # A contract ABSENT at theirs declares no supersession, as it always did (`git show` of an absent
  # path is 128, which the here-string this replaced discarded); only a present one that could not
  # be read refuses. Measured: a world with no layer-contract.yaml refused here before this guard.
  _sp_rc=0; _sp_v=""
  if have "$THEIRS" "$ADJ_CONTRACT_REL"; then _sp_v="$(supersessions_of "$THEIRS")" || _sp_rc=$?; fi
  [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the override_supersessions block of layer-contract.yaml at $THEIRS" "$_sp_rc"
  ld_stage "$LD_T/supersessions" "$_sp_v" "the override_supersessions block of layer-contract.yaml at $THEIRS"
  # Each row split by parameter expansion: the producer leaves `since` empty when a declaration
  # carries no since_core_version, and a tab is IFS whitespace, so `IFS=<tab> read` would collapse
  # the empty middle field and move the env key into s_since.
  while IFS= read -r s_row; do
    s_shadows="${s_row%%"$TAB"*}"; s_rest="${s_row#*"$TAB"}"
    s_since="${s_rest%%"$TAB"*}"; s_env="${s_rest#*"$TAB"}"
    [ -n "$s_shadows" ] || continue
    _sp_rc=0; _sp_v="$(shadow_parts "$s_shadows")" || _sp_rc=$?
    [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the shadow parts of a supersession declaration" "$_sp_rc"
    ld_stage "$LD_T/sup-parts" "$_sp_v" "the shadow parts of a supersession declaration"
    # Split by parameter expansion for the same reason as the entry's parts above. An anchor-only
    # declaration keys as `#anchor` and matches no entry key, every one of which names a file.
    while IFS= read -r d_line; do
      d_file="${d_line%%"$TAB"*}"; d_anchor="${d_line#*"$TAB"}"
      [ -n "$d_file$d_anchor" ] || continue
      # First match wins and the reader runs to EOF, so its writer cannot EPIPE under pipefail.
      _sp_rc=0
      sup_raw="$(printf '%s\n' "$ent_keys" | awk -F"$TAB" -v k="$(norm "$d_file")#$(norm "$d_anchor")" '$1==k && !hit {print $2; hit=1}')" || _sp_rc=$?
      [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the supersession join for ${entry}" "$_sp_rc"
      [ -n "$sup_raw" ] || continue

      # IF A VERDICT IS ALREADY RECORDED FOR THIS EXACT SUBJECT, SAY SO IN THE ROW.
      # The row still prints -- the operator wants to see that core superseded something --
      # but apply.sh reads this token and stops prescribing the retire sequence, which it
      # was otherwise emitting straight over a recorded `still-additive`. Computed ONCE for
      # all four emits below rather than pasted into each, so a fifth emit cannot forget it.
      #
      # DIGEST-KEYED, WHICH IS THE PROPERTY THAT MAKES THE SUPPRESSION SAFE. adj_digest
      # covers the entry AND the core file it hooks at theirs, so a verdict is SPENT the
      # moment either side moves: a stale one cannot suppress anything, and the worklist
      # comes straight back. This is a record of a reading, never an exemption for a path.
      # Through `adj_prefix`, which is the same computation the two EXTENSION emits now share.
      # It was inline here until an emit in another block forgot it; the scope of "computed once"
      # is the file, not this loop.
      sup_adj="$(adj_prefix "$entry" "$tgt" OVERRIDE-SUPERSEDED)"

      # THE SURPLUS, MEASURED. Every emit below already said, in prose, that narrowing or
      # retiring "releases every unrelated line that anchor's span froze at base_sha". It never
      # said HOW MANY, and an unquantified warning beside a concrete instruction reads as
      # boilerplate -- the operator does the concrete thing.
      #
      # WHY THIS IS THE FIX RATHER THAN AN ARM-GRAINED JOIN, which is what the consumer's report
      # asked for. Their case: core superseded ONE ARM of `steps/retro.md#4a. Close-Out Sweep`
      # (the `--fail-on` machinery and a strikethrough posture) while their entry's span under
      # that anchor carries 119 lines core does not have. The clause asks about the ANCHOR; core's
      # change was to an arm inside it. So the obvious remedy is "declare the ARM" -- and an arm
      # IS NOT ADDRESSABLE, measured rather than assumed:
      #
      #   * `override_supersessions` keys on `<file>#<anchor>`; there is no span vocabulary, and
      #     adding one requires the span to exist in core's prose.
      #   * core's 4a is 231 lines with exactly ONE sub-heading, at offset 207. `--fail-on` and
      #     `warn-only` occur BOTH inside and outside it, so no sub-anchor names the arm.
      #   * `strikethrough` does not appear in that span AT ALL -- the second superseded arm lives
      #     in `validate-artifact-budget.sh`, so no anchor in the shadowed file could name it.
      #
      # Making an arm addressable therefore means restructuring core's rule prose around a
      # declaration format. What the operator actually needs is the size of what they are about to
      # drop, and that is derivable today from inputs this loop already holds.
      #
      # THE COMPARISON IS AGAINST base_sha, NOT THEIRS, and that is the whole point: an override
      # replaces its WHOLE section, so what it froze is what core said when the entry was written.
      # Blank lines are excluded from the surplus and counted in neither total.
      #
      # UNMEASURABLE IS SAID OUT LOUD. If either span is unreadable the clause states that instead
      # of falling back to the old qualitative sentence -- a warning that quietly loses its number
      # reads exactly like one that never had a subject.
      sup_measure() { # $1 "<core-rel-file>#<anchor>" -> a sentence, always non-empty
        local a fpart es cs en cn on
        fpart="${1%%#*}"; a="${1#*#}"
        es="$(section_of "$a" < "$f" 2>/dev/null)"
        cs="$(git_show "$base_sha" "$(dist_path "$fpart")" 2>/dev/null | section_of "$a" 2>/dev/null)" \
          || { [ "$?" -ne 125 ] || return 125; }
        if [ -z "$es" ] || [ -z "$cs" ]; then
          printf '%s' "The surplus under that anchor could NOT be measured here (this entry's span or core's span at ${base_sha} was unreadable), so decide it by reading both rather than by assuming the spans match."
          return 0
        fi
        en="$(printf '%s\n' "$es" | grep -cv '^[[:space:]]*$')"
        cn="$(printf '%s\n' "$cs" | grep -cv '^[[:space:]]*$')"
        # Core's span is staged as the pattern file. sup_measure runs inside `$( )`, so a failed
        # write returns 3 and the caller refuses; an unread pattern file matched nothing and
        # reported every line of the entry as surplus.
        printf '%s\n' "$cs" > "$LD_T/sup-core-span" || return 3
        # EVERY STAGE'S STATUS IS READ, because pipefail reports the RIGHTMOST non-zero one: a
        # `grep -Fxv` that died (2) left the count grep reading nothing and exiting 1, and that 1
        # was the pipeline's status -- so the row said "0 of yours appear nowhere in core", the
        # measurement telling the operator this action drops nothing. Each grep's 1 is healthy.
        on="$(printf '%s\n' "$es" | grep -v '^[[:space:]]*$' | grep -Fxv -f "$LD_T/sup-core-span" | grep -c .
              for _ps in "${PIPESTATUS[@]}"; do [ "$_ps" -le 1 ] || exit 3; done)" || return 3
        printf '%s' "MEASURED: your span under that anchor is ${en} non-blank line(s) against core's ${cn} at ${base_sha}, and ${on} of yours appear nowhere in core's -- that is what this action drops out of the rendered rulebook. If those lines are yours and you still want them, the answer is \`still-additive\` with a reason, not a narrowing you undo next sprint."
      }
      # THE BASE READ IS GATED HERE, IN THE MAIN SHELL, NOT INSIDE sup_measure. `have` refuses by
      # `exit 1`, and inside the `$( )` below that would end only the subshell: the caller's
      # ld_refuse would then report a STAGING failure for what is an unreadable base object. A
      # path ABSENT at base_sha returns 1 and falls through to the read, which comes back empty and
      # says "could NOT be measured" as it always did.
      have "$base_sha" "$(dist_path "${sup_raw%%#*}")" || :
      sup_surplus="$(sup_measure "$sup_raw")" || ld_refuse "staging core's span for the surplus measure of ${entry}" "$?"

      # ONE ROW PER SUPERSEDED ANCHOR, which is why the old `break` is gone. Two anchors of one
      # entry can be superseded by two different core releases needing two different keys;
      # collapsing them to one row would hand the operator one of the two actions and drop the
      # other silently. For a single-anchor entry nothing changes -- there is one key to match.
      if [ "$ent_nparts" -gt 1 ]; then
        if [ -n "$s_env" ]; then
          emit OVERRIDE-SUPERSEDED "$entry" "$tgt" \
            "${sup_adj}replaces_with=${s_env} :: retire_anchor=${sup_raw} :: core ${s_since} provides what this entry's \`${sup_raw}\` shadow was written to work around, so that ANCHOR can be dropped rather than re-adopted: set ${s_env} in .claude/settings.json (see override_supersessions in layer-contract.yaml for how to derive its value), then remove \`${sup_raw}\` from this entry's shadows: and leave its other $(( ent_nparts - 1 )) anchor(s) exactly as they are. DO NOT run readopt-override.sh --stamp retire on this entry: that deletes the whole file, and core has superseded only ${sup_raw} of its ${ent_nparts} anchors. Narrowing still releases every unrelated line that anchor's span froze at base_sha -- an override replaces its WHOLE section, so those lines stop shadowing away later core fixes. ${sup_surplus} The clause is ADJUDICATED, so this row needs a RECORDED verdict before the pull applies -- and keeping the shadow IS one of them: a consumer that still wants it for its own reasons records \`still-additive\` with a reason and the block clears. What is refused is proceeding without an answer, never the answer."
        else
          emit OVERRIDE-SUPERSEDED "$entry" "$tgt" \
            "${sup_adj}retire_anchor=${sup_raw} :: core ${s_since} ADOPTED what this entry says under \`${sup_raw}\`, so that ANCHOR can be dropped rather than re-adopted -- and there is nothing to configure first: remove \`${sup_raw}\` from this entry's shadows: and leave its other $(( ent_nparts - 1 )) anchor(s) exactly as they are. DO NOT run readopt-override.sh --stamp retire on this entry: that deletes the whole file, and core has superseded only ${sup_raw} of its ${ent_nparts} anchors. See override_supersessions in layer-contract.yaml for the reason core recorded and the verify: command that checks the adoption landed. Narrowing still releases every unrelated line that anchor's span froze at base_sha -- an override replaces its WHOLE section, so those lines stop shadowing away later core fixes. ${sup_surplus} The clause is ADJUDICATED, so this row needs a RECORDED verdict before the pull applies -- and keeping the shadow IS one of them: a consumer that still wants it for its own reasons records \`still-additive\` with a reason and the block clears. What is refused is proceeding without an answer, never the answer."
        fi
      elif [ -n "$s_env" ]; then
        emit OVERRIDE-SUPERSEDED "$entry" "$tgt" \
          "${sup_adj}replaces_with=${s_env} :: core ${s_since} provides what this entry was written to work around, so it can be RETIRED rather than re-adopted: set ${s_env} in .claude/settings.json (see override_supersessions in layer-contract.yaml for how to derive its value) and run readopt-override.sh --stamp retire. Retiring it also releases every unrelated line this entry froze at its base_sha -- an override replaces its WHOLE section, so those lines stop shadowing away later core fixes. ${sup_surplus} The clause is ADJUDICATED, so this row needs a RECORDED verdict before the pull applies -- and keeping the shadow IS one of them: a consumer that still wants it for its own reasons records \`still-additive\` with a reason and the block clears. What is refused is proceeding without an answer, never the answer."
      else
        emit OVERRIDE-SUPERSEDED "$entry" "$tgt" \
          "${sup_adj}core ${s_since} ADOPTED what this entry says, so it can be RETIRED rather than re-adopted -- and there is nothing to configure first: run readopt-override.sh --stamp retire on its own. See override_supersessions in layer-contract.yaml for the reason core recorded and the verify: command that checks the adoption landed. Retiring it also releases every unrelated line this entry froze at its base_sha -- an override replaces its WHOLE section, so those lines stop shadowing away later core fixes. ${sup_surplus} The clause is ADJUDICATED, so this row needs a RECORDED verdict before the pull applies -- and keeping the shadow IS one of them: a consumer that still wants it for its own reasons records \`still-additive\` with a reason and the block clears. What is refused is proceeding without an answer, never the answer."
      fi
    done < "$LD_T/sup-parts"
  done < "$LD_T/supersessions"

  have "$THEIRS" "$cp" || { emit OVERRIDE-ANCHOR-UNRESOLVED "$entry" "$tgt" "target absent at $THEIRS"; continue; }

  file_changed=no
  if ! git -C "$DIST" diff --quiet --no-textconv "$base_sha" "$THEIRS" -- "$cp" 2>/dev/null; then file_changed=yes; fi

  # Evaluate every (file, anchor) pair in a possibly multi-anchor `shadows:` value.
  #
  # THE FILE IS NOW PER PAIR. This read ONE file for the whole entry — part one's — and checked
  # every harvested anchor against it, so `a.md#One, b.md#Two` resolved `Two` inside `a.md`.
  # Latent only because no live entry names two files. `shadow_parts` is the one reading of
  # `shadows:`, byte-identical to the authoring linter's under I40, and it also supplies the
  # file-inheriting spelling (`a.md#One, #Two`) that the linter was skipping until v0.191.0.
  #
  # `tgt`/`cp`/`file_changed` above stay as the ENTRY-level values: they are what the emitted
  # row's third column has always named, and what the base_sha provenance arm resolved against.
  _pr_rc=0
  pairs="$(shadow_parts "$shadows")" || _pr_rc=$?
  [ "$_pr_rc" -eq 0 ] || ld_refuse_staging "the shadow pairs of ${entry}" "$_pr_rc"
  [ -n "$pairs" ] || pairs="$(printf '%s\t' "$tgt")"
  ld_stage "$LD_T/ov-pairs" "$pairs" "the shadow pairs of ${entry}"

  # A multi-anchor override must report EVERY affected anchor, not just the last
  # one examined. Accumulate per category and compose the detail after the loop:
  # a single-section message on an override shadowing eight sections invites the
  # operator to reconcile that one and silently drop the rest.
  worst=OVERRIDE-OK
  drifted=""; unprovable=""; unresolved=""; whole_file=""; delegated=""; loose=""; stubbed=""
  ov_ticks="$(body_of "$f" | ticks_of)"
  while IFS= read -r pair; do
    [ -n "$pair" ] || continue
    # Split by parameter expansion: a tab is IFS WHITESPACE, so `IFS=<tab> read a b` absorbs a
    # leading one and a target-less part arrives as a target named after its own anchor.
    a_tgt="${pair%%"$TAB"*}"; id="${pair#*"$TAB"}"
    if [ -z "$a_tgt" ]; then
      [ "$worst" = OVERRIDE-OK ] && worst=OVERRIDE-ANCHOR-UNRESOLVED
      unresolved="${unresolved:+$unresolved, }#${id} (no target file: no earlier comma-part names one)"
      continue
    fi
    a_cp="$(dist_path "$a_tgt")"
    if ! have "$THEIRS" "$a_cp"; then
      [ "$worst" = OVERRIDE-OK ] && worst=OVERRIDE-ANCHOR-UNRESOLVED
      unresolved="${unresolved:+$unresolved, }#${id} (${a_tgt} absent at theirs)"
      continue
    fi
    a_changed=no
    ( git -C "$DIST" diff --quiet --no-textconv "$base_sha" "$THEIRS" -- "$a_cp" ) 2>/dev/null || a_changed=yes

    # Record the (file, anchor) key for the cross-entry duplicate check below. Normalised on
    # both halves, because `#4a. Close-Out Sweep` and `#4a Close-Out sweep` are one anchor to
    # the resolver and must be one key here or the collision hides behind its own spelling.
    shadow_keys="${shadow_keys}$(norm "$a_tgt")|$(norm "$id")${TAB}${entry}${TAB}${a_tgt}${id:+#$id}
"

    if [ -z "$id" ]; then
      [ "$a_changed" = yes ] && { worst=OVERRIDE-DRIFT-FILE; whole_file="yes"; }
      continue
    fi

    # A STAGED FILE, NOT A PIPE, and the blob read ONCE. `anchor_arm` exits its awk program the
    # moment it finds a forward match, which closes a pipe under a still-writing writer -- a
    # `write error: Broken pipe` per anchor on stderr, and under pipefail a false refusal. It also
    # re-ran `git show` three times per anchor on a 200+ line file. It was a here-string, which
    # reads a blob that could not be staged as EMPTY: measured on a 189 KB core file at `ulimit -f`
    # 80..160, every anchor then resolved to nothing and OVERRIDE-OK read OVERRIDE-DRIFT-FILE at
    # rc 0. So the read's status, the staging write's status and each reader's status are read.
    _at_rc=0
    a_text="$(git_show "$THEIRS" "$a_cp")" || _at_rc=$?
    [ "$_at_rc" -eq 0 ] || ld_refuse_staging "reading ${a_cp} at ${THEIRS} for ${entry} #${id}" "$_at_rc"
    ld_stage "$LD_T/a_text" "$a_text" "${a_cp} at ${THEIRS} for ${entry} #${id}"

    # LOOSE ANCHOR — resolves only by the REVERSE arm of the containment match, so it silently
    # widens the shadow to the whole section. The authoring linter errors on this (E7); the
    # authoring linter is consumer-run and skippable, and the pull is not.
    # LC_ALL=C AT THE CALL, as span_of carries it inside lib.sh and section_of inherits it: in a
    # UTF-8 locale awk aborts (rc 2, `illegal byte sequence`) on one Latin-1 byte ahead of the
    # match, which used to misclassify silently and now refuses. Prefixed here rather than inside
    # anchor_arm() because I40 binds that body byte-identical to validate-layer-entries.sh's copy.
    arm="$(LC_ALL=C anchor_arm "$id" < "$LD_T/a_text")" || _at_rc=$?
    [ "$_at_rc" -eq 0 ] || ld_refuse_staging "anchor_arm for ${entry} #${id}" "$_at_rc"
    case "$arm" in
      REVERSE:*) loose="${loose:+$loose; }#${id} -> '${arm#REVERSE:}'" ;;
    esac

    # section_of stages its OWN copy of stdin to a mktemp file; its status is that copy's.
    s_theirs="$(section_of "$id" < "$LD_T/a_text")" || _at_rc=$?
    [ "$_at_rc" -eq 0 ] || ld_refuse_staging "section_of for ${entry} #${id}" "$_at_rc"

    # Does this override delegate INTO the section it replaces?  See the status
    # note in the header.  `s_theirs` is the exact text the override displaces, so
    # a construct named in a heading there is one the lead can no longer reach.
    # Line 1 is the anchor heading itself and is dropped: an override naming the
    # section it overrides is not a delegation, and leaving it in reported every
    # entry whose anchor carries a backticked term (measured: 1 of 13, the sole
    # false positive, and it went to zero when the heading was excluded).
    if [ -n "$s_theirs" ] && [ -n "$ov_ticks" ]; then
      inner="$(printf '%s\n' "$s_theirs" | awk 'NR>1 && /^#{2,6}[ \t]/' | ticks_of)"
      if [ -n "$inner" ]; then
        _dl_rc=0
        printf '%s\n' "$ov_ticks" > "$LD_T/deleg-ov-ticks" || _dl_rc=$?
        printf '%s\n' "$inner" > "$LD_T/deleg-inner" || _dl_rc=$?
        comm -12 "$LD_T/deleg-ov-ticks" "$LD_T/deleg-inner" > "$LD_T/deleg-both" || _dl_rc=$?
        [ "$_dl_rc" -eq 0 ] || ld_refuse "the delegation intersection for ${entry} #${id}" "$_dl_rc"
        both="$(tr '\n' ' ' < "$LD_T/deleg-both")"
        both="${both% }"
        [ -n "$both" ] && delegated="${delegated:+$delegated; }#${id} -> ${both}"
      fi
    fi
    # Is the shadowed section, at theirs, a load-pointer stub? The grammar is lib.sh's
    # rule_body_pointers, the one I130 binds; rc 1 is "no pointer", anything past it refuses.
    if [ -n "$s_theirs" ]; then
      ld_stage "$LD_T/stub-sec" "$s_theirs" "the shadowed section of ${entry} #${id} for the pointer-stub read"
      _pb_rc=0; _pb="$(rule_body_pointers < "$LD_T/stub-sec")" || _pb_rc=$?
      case "$_pb_rc" in
        0) stubbed="${stubbed:+$stubbed; }#${id} -> rule-bodies/$(printf '%s' "$_pb" | tr '\n' ' ' | sed 's/ $//; s# # rule-bodies/#g')" ;;
        1) ;;
        *) ld_refuse_staging "the pointer-stub read for ${entry} #${id}" "$_pb_rc" ;;
      esac
    fi
    if [ -z "$s_theirs" ]; then
      if [ "$a_changed" = yes ]; then
        [ "$worst" = HARD-OVERRIDE-DRIFT-SECTION ] || worst=OVERRIDE-DRIFT-FILE
        unprovable="${unprovable:+$unprovable, }#$id"
      else
        [ "$worst" = OVERRIDE-OK ] && worst=OVERRIDE-ANCHOR-UNRESOLVED
        unresolved="${unresolved:+$unresolved, }#$id"
      fi
      continue
    fi
    have "$base_sha" "$a_cp" || :
    s_base="$(git_show "$base_sha" "$a_cp" | section_of "$id")" || ld_memo_ok "$?" "reading ${a_cp} at ${base_sha} for ${entry} #${id}"
    if [ "$s_base" != "$s_theirs" ]; then
      worst=HARD-OVERRIDE-DRIFT-SECTION
      drifted="${drifted:+$drifted, }#$id"
    fi
  done < "$LD_T/ov-pairs"

  # `emit` writes one tab-separated line, so the detail stays on one line.
  n_of() { printf '%s' "$1" | awk -F', ' '{print NF}'; }
  detail=""
  [ -n "$whole_file" ] && detail="whole-file shadow; file changed"
  if [ -n "$drifted" ]; then
    detail="${detail:+$detail; }$(n_of "$drifted") shadowed section(s) changed ${base_sha}..${THEIRS}: ${drifted}"
  fi
  if [ -n "$unprovable" ]; then
    detail="${detail:+$detail; }$(n_of "$unprovable") anchor(s) not a locatable heading in theirs; file changed -> cannot prove section safe: ${unprovable}"
  fi
  if [ -n "$unresolved" ]; then
    detail="${detail:+$detail; }$(n_of "$unresolved") anchor(s) not found in theirs: ${unresolved}"
  fi
  [ -n "$detail" ] || detail="shadowed section(s) unchanged"
  emit "$worst" "$entry" "$tgt" "$detail"

  # Reported SEPARATELY from `worst`, never folded into it: this is a different
  # question. `worst` asks whether the shadowed section moved upstream; this asks
  # whether the override's own body can still reach what it points at. An entry can
  # be OVERRIDE-OK on every anchor and still delegate into its own shadow -- both
  # of the real instances do exactly that.
  [ -n "$delegated" ] && emit OVERRIDE-DELEGATES-INTO-SHADOW "$entry" "$tgt" \
    "the body names construct(s) defined INSIDE the section(s) it replaces, so at load time (overrides > extensions > core) the delegation target is gone: ${delegated}. Every future upstream change to those constructs also fails to arrive here while every check stays green. Restate the construct in this override, narrow shadows: to the sub-headings actually rewritten, or delegate to something outside the shadowed span. Report-only -- delegating to a construct the lead is expected to open core for is sometimes deliberate."

  # Asked separately again: not whether the stub moved, but whether what this entry shadows is the
  # rule at all. An entry can read OK on every anchor (the stub unchanged) and still replace only a
  # pointer to the binding text.
  [ -n "$stubbed" ] && emit OVERRIDE-SHADOWS-POINTER-STUB "$entry" "$tgt" \
    "shadowed section(s) that are, at ${THEIRS}, a load-pointer stub naming another file as the rule's binding text: ${stubbed}. This entry replaces the stub only; the binding file carries none of this entry's changes, and a three-way merge against the stub re-adopts the pointer, not the rule. While shadows: names the stub, readopt-override.sh refuses --merge, --check and --stamp readopt|reaffirm on this entry; --stamp retire stays open. Remedy: run readopt-override.sh <dist> <theirs> <consumer> <override> --stamp retire, then file this override's rows upstream as a change to the intensity table of the stub that owns the rule (the SKILL.md stub, per distribution invariants I19 and I131; rule-bodies/rule-N.md holds a copy). Report-only."

  # The sibling question, asked separately for the same reason: `worst` asks whether upstream
  # moved, and this asks whether the override's own body describes its own effect truthfully.
  # An entry can be OVERRIDE-OK on every anchor and still assert that the span it deletes
  # survives -- both real instances do exactly that.
  if asserts_shadow_survives "$(body_of "$f")"; then
    emit OVERRIDE-ASSERTS-SHADOW-SURVIVES "$entry" "$tgt" \
      "the body asserts that the section(s) it shadows are unchanged and still govern. Precedence is overrides > extensions > core, so at load time this entry replaces the WHOLE shadowed span -- if the body rewrites one paragraph of it and states the rest still governs, that sentence is false about this entry's own effect, and the dropped text is exactly what nobody will look for. Narrow shadows: to the sub-heading actually rewritten, or restate the surviving text in this body. Report-only -- an override shadowing a sub-heading may be describing the surrounding PARENT section correctly."
  fi

  # The sixth: not whether the body is truthful, but whether it is REACHED. An anchor removed
  # from `shadows:` leaves its section in the body, claimed by nothing and applied by nothing --
  # and LC-O15's own narrowing remedy for a multi-anchor entry is the act that creates it.
  _uc_rc=0
  unclaimed="$(unclaimed_body_sections "$f" "$pairs")" || _uc_rc=$?
  [ "$_uc_rc" -eq 3 ] && ld_refuse_staging "the shadow pairs of ${entry} for the unclaimed-body check" 3
  if [ -n "$unclaimed" ]; then
    emit OVERRIDE-BODY-UNCLAIMED "$entry" "$tgt" \
      "body section(s) that no shadows: anchor claims: $(printf '%s' "$unclaimed" | tr '\n' ';' | sed 's/;$//'). The body is sliced PER ANCHOR, so a section no anchor names is applied by nothing: it renders nowhere, reaches no lead, and every mechanical check stays green while the consumer machinery in it silently stops governing. Restore the anchor to shadows:, move the text to a section an anchor does claim, or delete it. Report-only -- deliberate dead prose is indistinguishable from a dropped claim, and only the author knows which this is."
  fi

  # The fifth separately-asked question: not whether upstream moved, but whether this entry's
  # own DECLARATION addresses what its author meant. E7 asks it at authoring time and errors;
  # that validator is consumer-run and skippable, and the pull is not.
  [ -n "$loose" ] && emit OVERRIDE-LOOSE-ANCHOR "$entry" "$tgt" \
    "anchor(s) that resolve only by the REVERSE arm of the containment match -- the anchor CONTAINS the heading rather than the heading containing the anchor: ${loose}. An anchor finer than a heading (a paragraph, a sub-clause, a renamed section) is not a grain the resolver can address, so it silently resolves to the WHOLE section instead: you believe you shadowed a narrower span and you have shadowed everything under that heading. Write the anchor as the heading named above, or narrow shadows: to the sub-headings actually rewritten. Report-only -- the resolution is unchanged and the entry still renders; what is wrong is what the operator believes it covers."
done < "$LD_T/overrides"

# ---------------------------------------------------------------------------
# OVERRIDE-DOUBLE-SHADOW — two entries claiming one (file, anchor)
# ---------------------------------------------------------------------------
# Asked ACROSS entries, which is why it cannot live in the loop above: each entry is individually
# well-formed and only the pair is the finding. At load time both bodies claim the same span and
# precedence resolves it silently, so which one wins is an ordering accident nobody declared.
#
# It also multiplies drift: every commit touching that span invalidates BOTH entries' stamps, and
# an operator who reconciles one has reconciled half. Measured on the reference consumer, the one
# live collision is the largest shadowed span it has.
#
# Report-only, and the reason is on the record: the live collision is DELIBERATE and
# self-documented -- one of the two entries states in prose that it does not restate the other's
# body and names the file that does. An ERROR would fire on a case the consumer already reasoned
# about in writing.
if [ -n "$shadow_keys" ]; then
  # `sort -u` first: one entry declaring the same anchor twice is a different (and harmless)
  # shape, and counting it as a collision with itself would be a false positive nothing could act
  # on. The duplicate must be across two DIFFERENT entries.
  #
  # STAGED, AND BOTH LOOPS RUN IN THE MAIN SHELL. This block used to read `| while | while`, so
  # its emit ran in a subshell and its write status counted into a copy that was thrown away --
  # a lost OVERRIDE-DOUBLE-SHADOW row exited 0 with every other writer counted. The pairs are
  # staged under $LD_T and the per-entry split reads a here-string, so no emit in this block can
  # run where ld_emit_failed cannot see it. The producer's status is read, as at every other
  # staged site: a grouping that did not run reads as "no collision", the same output a clean
  # layer produces.
  _ds_rc=0
  printf '%s' "$shadow_keys" | sort -u | awk -F'\t' '
    { if (k[$1]) { k[$1] = k[$1] ", " $2 } else { k[$1] = $2; lbl[$1] = $3 }; n[$1]++ }
    END { for (key in n) if (n[key] > 1) printf "%s\t%s\t%d\n", lbl[key], k[key], n[key] }
  ' | sort > "$LD_T/double-shadow" || _ds_rc=$?
  [ "$_ds_rc" -eq 0 ] || ld_refuse "the grouping of shadow targets for OVERRIDE-DOUBLE-SHADOW" "$_ds_rc"
  while IFS="$TAB" read -r label entries cnt; do
    [ "$ld_emit_failed" -eq 0 ] || break
    # One row PER PARTICIPATING ENTRY: the report is read per entry, and a single row filed under
    # one of the two leaves the other reading clean on the very finding it is half of.
    # The entry split is staged with its status read, like the grouping above: a `done <<< "$( )"`
    # would read a failed split as an empty one and file the collision under no entry at all.
    _dse_rc=0
    printf '%s\n' "$entries" | tr ',' '\n' | sed 's/^ *//' > "$LD_T/double-shadow-entries" || _dse_rc=$?
    [ "$_dse_rc" -eq 0 ] || ld_refuse "the entry split for OVERRIDE-DOUBLE-SHADOW '${label}'" "$_dse_rc"
    while IFS= read -r one; do
      [ -n "$one" ] || continue
      emit OVERRIDE-DOUBLE-SHADOW "$one" "${label%%#*}" \
        "${cnt} override entries declare the same shadow target '${label}': ${entries}. At load time both bodies claim that span and precedence picks one silently, so which body governs is an ordering accident no entry declares. Every upstream commit touching the span also invalidates BOTH base_sha stamps, and reconciling one of them looks complete. Narrow one entry's shadows: to the sub-heading it actually rewrites, or merge the two. Report-only -- a deliberate split can be correct, but it has to be stated in the bodies."
    done < "$LD_T/double-shadow-entries"
  done < "$LD_T/double-shadow"
fi

# ---------------------------------------------------------------------------
# Extensions
#
# The comparison base here is $BASE (the consumer's stamp commit — the last core
# it received), NOT any per-override base_sha. Unset that loop-local so a stale
# value can never leak in: reusing it silently made every hooked file look
# drifted, because a poisoned override sha does not resolve in the distribution.
# ---------------------------------------------------------------------------
unset base_sha

# Hoisted: one derivation for the whole loop, not one per entry.
#
# ZERO IS NOT A FINDING HERE EITHER. An empty skeleton set is indistinguishable from "the
# rulebook has no recurring headings", and it would make the title arm QUIETLY noisier rather
# than quietly cleaner -- so the failure direction is loud by construction. Say so on stderr
# and keep going: suppressing the arm on a failed derivation would trade visible noise for
# invisible silence, which is the trade this whole file exists to refuse.
# Keyed on 3 ALONE, which is `rulebook_files_of`'s staging failure: its 1 (no rulebook: list, no
# tree) has always fallen through to the warning below, and still does.
_sk_rc=0
SKELETON_TITLES="$(skeleton_titles_of "$THEIRS")" || _sk_rc=$?
[ "$_sk_rc" -eq 3 ] && ld_refuse_staging "the rulebook tree listing at $THEIRS for the skeleton-heading set" 3
[ "$_sk_rc" -eq 125 ] && ld_refuse "the rulebook read at $THEIRS for the skeleton-heading set" 125
[ -n "$SKELETON_TITLES" ] || printf '%s\n' \
  "layer-drift: WARNING — derived NO skeleton headings from core-manifest.md's rulebook: list at $THEIRS. The unnumbered title arm is running WITHOUT its shared-heading exclusion, so expect rows on structural headings (Identity, Responsibilities). Check that core-manifest.md is readable at that ref." >&2

_lw_rc=0
layer_files "$EXT_DIR" > "$LD_T/extensions" || _lw_rc=$?
[ "$_lw_rc" -eq 0 ] || ld_refuse "the walk of $EXT_DIR" "$_lw_rc"
while IFS= read -r f; do
  [ "$ld_emit_failed" -eq 0 ] || break   # as in the overrides loop
  [ -n "$f" ] || continue
  # Staged through cr_read as in the overrides loop; `$f` below is the stage, `$entry` the name.
  entry="$f"; f="$LD_T/entry-ext"
  _st_rc=0; cr_read "$CONSUMER" "$entry" > "$f" 2>/dev/null; _st_rc=$?
  if [ "$_st_rc" -ne 0 ] && cr_test "$CONSUMER" -r "$entry"; then ld_refuse_staging "staging the extension ${entry}" "$_st_rc"; fi
  hooks="$(fm "$f" hooks | awk '{print $1}')"
  [ -n "$hooks" ] || { emit EXTENSION-HOOK-MISSING "$entry" "?" "no hooks: frontmatter"; continue; }
  cp="$(dist_path "$hooks")"

  have "$THEIRS" "$cp" || { emit EXTENSION-HOOK-MISSING "$entry" "$hooks" "hooks target absent at $THEIRS"; continue; }

  # A `fixtures:` binding is how a consumer check's adversarial fixture reaches core H1's
  # DERIVED set. The binding is the whole mechanism, so a binding that points at nothing is
  # H1 reporting coverage it does not have — the exact failure H1's own enumeration was
  # deleted to end, reintroduced one layer out. LEVEL-TRIGGERED, like ORPHANED-RELOCATED: it
  # is a state of the consumer tree, so a pull that changes nothing here must still report it.
  #
  # A VALUE THAT ESCAPES tests/fixtures/ IS REFUSED, NOT TESTED: a `..` component or a leading `/`.
  # `tests/fixtures/../../docs/x` would test a directory outside the consumer's fixture tree. H1
  # binds a fixture by its directory under tests/fixtures/, so an
  # escaping value binds nothing whether or not the path exists: it renders as UNBOUND, naming the
  # escape, and the filesystem is not consulted. This is the ONE reader of the value, and no other
  # file keeps a copy of the rule.
  # THE LIST IS WORD-SPLIT, NEVER GLOBBED: `set -f` (preamble) keeps `fixtures: x*` a literal word.
  # Unglobbed, a value expanded against the caller's cwd tested a directory list no key field held.
  for fx in $(fm "$f" fixtures | tr ',' ' '); do
    [ -n "$fx" ] || continue
    case "$fx" in
      /*|..|../*|*/..|*/../*)
        emit EXTENSION-FIXTURE-UNBOUND "$entry" "$hooks" \
          "declares fixtures: $fx, which escapes tests/fixtures/ (a .. component or a leading /), so it binds no fixture and is not tested on disk. Name the fixture directory under tests/fixtures/."
        continue ;;
    esac
    case "$fx" in tests/fixtures/*) ;; *) fx="tests/fixtures/$fx" ;; esac
    # cr_test answers 2 for a path it refuses; the case above already sends every such value to the
    # escape row, so a 2 here is that same row, never a "not a directory".
    _fx_rc=0; cr_test "$CONSUMER" -d "$fx" 2>/dev/null || _fx_rc=$?
    if [ "$_fx_rc" -eq 2 ]; then
      emit EXTENSION-FIXTURE-UNBOUND "$entry" "$hooks" \
        "declares fixtures: $fx, which escapes tests/fixtures/ (a .. component or a leading /), so it binds no fixture and is not tested on disk. Name the fixture directory under tests/fixtures/."
    elif [ "$_fx_rc" -ne 0 ]; then
      emit EXTENSION-FIXTURE-UNBOUND "$entry" "$hooks" \
        "declares fixtures: $fx, which is not a directory in this consumer. H1 derives its coverage set from these bindings, so a dangling one reads exactly like coverage."
    fi
  done

  # Catalog reconciliation between this extension and the core file it hooks.
  #
  # The old rule tested ONE thing -- "is a section this extension defines NEWLY
  # defined upstream (present at theirs, absent at base)?" -- and reported nothing
  # otherwise. That is edge-triggered: it can only fire on the single pull that
  # lands an absorption, and never again. Miss that one report and the duplicate
  # rots forever, which is exactly what happened. A real consumer has carried the
  # SAME check as core since v0.13.0 (core says so in its own prose: "This is
  # graph's Check 21 absorbed as distribution Check 20") across ~35 minor versions
  # of pulls, and this tool said nothing on any of them, because by the time anyone
  # looked the section was no longer "new".
  #
  # Absorption is a STATE ("upstream now defines this section"), not an EVENT. So
  # test the state on every pull and use $BASE only to TAG the finding. And join on
  # BOTH axes, because the old number-keyed join was blind in both directions:
  #
  #   same number, same title   -> RESTATES-CORE / RETIRE-CANDIDATE (a duplicate)
  #   same number, diff  title  -> CHECK-NUMBER-COLLISION  (one integer, two checks)
  #   diff number, same title   -> absorbed-but-RENUMBERED (invisible to a number
  #                                join -- this is how the v0.13.0 duplicate hid)
  #   diff number, diff title   -> nothing; the catalogs are simply disjoint here
  ext_anchors="$(anchors_of_file "$f")"
  if [ -n "$ext_anchors" ]; then
    # EVERY BASE READ IS GATED ON `have`, and the gate's ABSENT answer is deliberately DISCARDED.
    # `git_show` reads an object it cannot read as an empty file, which here is an empty base
    # catalog: every same-number duplicate core carried for releases came back NEW-THIS-PULL and
    # told the operator an absorption landed on this pull. `have` refuses only a path the tree
    # names and git cannot read. A path genuinely ABSENT at base -- a core file new this pull --
    # returns 1 and MUST fall through to the empty read, because that empty catalog is the true
    # answer and is what tags its rows NEW-THIS-PULL. `|| continue` here would drop every entry
    # hooked on a new core file. The same gate, same reason, sits before the other base reads
    # (the unnumbered title arm, the extends: span compare, and both override base_sha reads).
    have "$BASE" "$cp" || :
    base_anchors="$(git_show "$BASE" "$cp")" || ld_memo_ok "$?" "reading ${cp} at ${BASE} for ${entry}"
    # READ, STATUS READ, THEN HARVESTED. `anchors_of_stream` ends in a `grep -E '.'` that exits 1
    # on an empty stream, and under pipefail that 1 is the rightmost failure, so a memo serve that
    # failed EMPTY (125) reached the guard as 1 and every same-number anchor read NEW-THIS-PULL:
    # measured, a PRE-EXISTING duplicate turned EXTENSION-RETIRE-CANDIDATE ("retire your copy") at rc 0.
    base_anchors="$(printf '%s\n' "$base_anchors" | anchors_of_stream)"
    # THE BLOB IS STAGED ONCE PER FILE AND READ FROM THE FILE. `heading_text_for` exits its awk at
    # the first match, so a pipe would EPIPE its writer; a here-string, the previous spelling, read
    # a blob that could not be staged as EMPTY, so every same-number check read as untitled. The
    # read's status is read too: `have` above established the path exists at theirs.
    _tb_rc=0
    theirs_blob="$(git_show "$THEIRS" "$cp")" || _tb_rc=$?
    [ "$_tb_rc" -eq 0 ] || ld_refuse_staging "reading ${cp} at ${THEIRS} for ${entry}" "$_tb_rc"
    ld_stage "$LD_T/theirs_blob" "$theirs_blob" "${cp} at ${THEIRS} for ${entry}"
    theirs_anchors="$(printf '%s' "$theirs_blob" | anchors_of_stream)"
    ld_stage "$LD_T/ext-anchors" "$ext_anchors" "the numbered anchors of ${entry}"
    ld_stage "$LD_T/theirs-anchors" "$theirs_anchors" "the numbered anchors of ${cp} at ${THEIRS}"

    while IFS= read -r a; do
      [ -n "$a" ] || continue
      t_ext="$(heading_text_for "$a" < "$f")"
      [ -n "$t_ext" ] || continue

      if ld_has_line "$theirs_anchors" "$a"; then
        # -- same NUMBER upstream. Title decides which defect this is.
        _tb_rc=0
        t_up="$(heading_text_for "$a" < "$LD_T/theirs_blob")" || _tb_rc=$?
        [ "$_tb_rc" -eq 0 ] || ld_refuse_staging "heading_text_for '$a' in ${cp} at ${THEIRS}" "$_tb_rc"
        if ld_has_line "$base_anchors" "$a"; then tag=PRE-EXISTING; else tag=NEW-THIS-PULL; fi

        if same_section "$t_ext" "$t_up"; then
          if [ "$tag" = NEW-THIS-PULL ]; then
            emit EXTENSION-RETIRE-CANDIDATE "$entry" "$hooks" \
              "NEW-THIS-PULL: upstream ${BASE}..${THEIRS} now defines '$a. $t_up', which this entry also defines — absorbed; retire the consumer copy"
          else
            emit EXTENSION-RESTATES-CORE "$entry" "$hooks" \
              "PRE-EXISTING: defines '$a. $t_ext', which core already defines at the SAME number and title — and did so at base, so the absorption signal never fired. Rule 27(c): an extension MUST NOT restate a core section; the copy cannot drift-check against the original, so it forks silently. If it only duplicates core, retire it; if it hardens or restricts core, refile it in overrides/ with a base_sha so drift is tracked."
          fi
          continue
        fi

        # A labelled heading is the RESOLVED state. Reporting it anyway means the
        # remedy this very message prescribes can never silence the message.
        if [ "$(heading_labelled_for "$a" < "$f")" = yes ]; then
          continue
        fi

        emit EXTENSION-CHECK-NUMBER-COLLISION "$entry" "$hooks" \
          "${tag}: '$a' names TWO different checks — here \"$t_ext\", in core \"$t_up\". Extensions are ADDITIVE, so both render into ONE merged list under ONE integer: the bare \"Check $a\" the lead writes into the gate log has no referent. Label the catalogs at the point of use (core \"### $a. [core] …\" vs this entry \"### $a. [ext:<id>] …\") and never attribute fire history across catalogs by number."
        # NO `continue` here. A number collision does NOT mean upstream lacks this
        # CHECK -- it may carry it under a DIFFERENT number, and then the entry is
        # both a collision and a duplicate. That is not hypothetical: a consumer's
        # push check 21 collides with core's 21 (test-strategy presence) AND *is*
        # core's 20 (validation-intensity), which core's own prose records as
        # "graph's Check 21 absorbed as distribution Check 20". Returning early here
        # would report the collision and silently drop the absorption -- the single
        # most important fact about that entry. Fall through to the title search.
      fi

      # -- is the same CHECK upstream under a DIFFERENT number?
      while IFS= read -r b; do
        [ "$b" = "$a" ] && continue
        [ -n "$b" ] || continue
        _tb_rc=0
        t_up="$(heading_text_for "$b" < "$LD_T/theirs_blob")" || _tb_rc=$?
        [ "$_tb_rc" -eq 0 ] || ld_refuse_staging "heading_text_for '$b' in ${cp} at ${THEIRS}" "$_tb_rc"
        same_section "$t_ext" "$t_up" || continue
        if ld_has_line "$base_anchors" "$b"; then
          emit EXTENSION-RESTATES-CORE "$entry" "$hooks" \
            "PRE-EXISTING (renumbered): this entry's '$a. $t_ext' IS core's '$b. $t_up'. Upstream absorbed it under a DIFFERENT number, so a number-keyed retirement signal could never fire and the duplicate has been carried silently ever since. Retire it, or refile as an override if it hardens core."
        else
          emit EXTENSION-RETIRE-CANDIDATE "$entry" "$hooks" \
            "NEW-THIS-PULL (renumbered): upstream now defines this entry's '$a. $t_ext' as core '$b' — absorbed under a different number; retire the consumer copy"
        fi
        break
      done < "$LD_T/theirs-anchors"
    done < "$LD_T/ext-anchors"
  fi

  # The same absorption question, asked of the headings that carry no number. Deliberately
  # NOT nested in the block above: an entry can have both kinds, and gating this on the
  # numbered harvest succeeding is the exact bug being fixed.
  #
  # IT DOES NOT EMIT THE ABSORPTION STATUSES, AND THAT IS THE WHOLE DESIGN.
  #
  # A numbered check anchor is an IDENTITY claim -- `### 921.` asserts "this is check 921" --
  # so two catalogs agreeing on number and title is duplication, and RESTATES-CORE's "retire
  # it" follows. A prose heading asserts nothing of the kind. `## Block: Step 1 Read Project
  # State` names the core step the entry AUGMENTS; it is a pointer, not a copy, and telling
  # that operator to retire the entry would delete text core does not have. Measured on the
  # reference consumer, 6 of 20 first-contact rows were exactly this. Reusing RESTATES-CORE
  # here would have made a reporting tool into a data-loss suggestion -- the same trap the
  # `same_section` comment above records paying for once already.
  #
  # So the unnumbered evidence gets its own weaker status that states the dispositions.
  #
  # THIS COMMENT USED TO CALL `extends:` THE ONE REMEDY THAT SILENCED THIS ROW, AND THE EMIT
  # BELOW PROMISED THE SAME, TEN LINES UNDER THE BLOCK THAT DELETED THAT SUPPRESSION.
  # (Paraphrased deliberately: a comment carrying the retired sentence verbatim is what a later
  # grep for the behaviour finds, and this repo has shipped that mistake before.)
  # Both were true of the first cut and neither survived it. The reference consumer followed the
  # row's own instruction on 13 rows, declared `extends:`, and every row kept firing --
  # `retro-push-sprint-ship-verification` had already declared it and was still in the set, which
  # is the exact entry the block below names as the reason for removing the suppression. The only
  # disposition left that cleared a row was `retire`, and the affected entries state their own
  # additivity, so a literal reading of "burn this set to zero" meant deleting augmenting content.
  # The consumer stopped and filed rather than comply, which is the only reason nothing was lost.
  #
  # A detector that cannot be silenced by following its own advice teaches the operator to stop
  # reading it -- and that is an argument for ACCURATE advice, not for a suppression that removes
  # true findings. The row is report-only. It clears by DISPOSITION: retire if the body
  # duplicates core's section, or record an adjudication if it augments one. `extends:` is still
  # worth declaring and the emit still says so, because it narrows the DRIFT subject to that
  # span -- it just was never what stops this row.
  _ut_rc=0
  ext_titles="$(unnumbered_titles_of_file "$f")" || _ut_rc=$?
  [ "$_ut_rc" -eq 3 ] && ld_refuse_staging "the anchors of ${entry} for the unnumbered title arm" 3
  if [ -n "$ext_titles" ]; then
    theirs_titles="$(git_show "$THEIRS" "$cp" | heading_titles_of_stream | titles_only)" || ld_memo_ok "$?" "reading ${cp} at ${THEIRS} for ${entry}"
    have "$BASE" "$cp" || :
    base_titles="$(git_show "$BASE" "$cp" | heading_titles_of_stream | titles_only)" || ld_memo_ok "$?" "reading ${cp} at ${BASE} for ${entry}"
    # Each loop feed staged with its write status read (see `ld_has_line` for why not `<<<`).
    ld_stage "$LD_T/ext-titles" "$ext_titles" "the unnumbered headings of ${entry}"
    ld_stage "$LD_T/theirs-titles" "$theirs_titles" "the headings of ${cp} at ${THEIRS}"
    ld_stage "$LD_T/base-titles" "$base_titles" "the headings of ${cp} at ${BASE}"

    # A DECLARED `extends:` ON THE MATCHED SECTION IS NOT A REASON TO STAY QUIET, and the
    # first cut of this arm suppressed on exactly that. It looked right — the entry has
    # already said "I augment this section", so the pointer reading is settled — and it
    # removed a TRUE finding: `retro-push-sprint-ship-verification` declares
    # `extends: '#Sprint-Ship Verification'` and core has since absorbed that section
    # wholesale, which is the retirement case, silenced by the very declaration that makes it
    # legible. `extends:` answers "which span do I augment", never "does core now carry my
    # body". Only reading the body answers that, which is why the status below prescribes
    # nothing and the promotion path for it is the adjudication register, not a suppression.
    cand=""
    while IFS="$TAB" read -r ud ut; do
      [ -n "$ut" ] || continue
      ld_has_line "$SKELETON_TITLES" "$ut" && continue
      hit=""
      while IFS= read -r ct; do
        [ -n "$ct" ] || continue
        same_section "$ut" "$ct" || continue
        hit="$ct"; break
      done < "$LD_T/theirs-titles"
      [ -n "$hit" ] || continue
      cand="${cand}${ud}${TAB}${ut}${TAB}${hit}
"
    done < "$LD_T/ext-titles"

    # The deepest-heading reduction, staged with its producer's status read: a reduction that did
    # not run would read as "no title match", the same output a clean entry produces.
    _cd_rc=0
    printf '%s' "$cand" | awk -F"$TAB" 'NF>=3 { if ($1 > d[$3]) { d[$3]=$1; r[$3]=$0 } } END { for (k in r) print r[k] }' > "$LD_T/title-cands" || _cd_rc=$?
    [ "$_cd_rc" -eq 0 ] || ld_refuse_staging "the deepest-heading reduction for ${entry}" "$_cd_rc"

    # DEEPEST HEADING WINS. `## Handoff -- No self-scheduling skill re-entry` wrapping
    # `### No self-scheduling skill re-entry` is ONE claim written at two levels; emitting
    # both reports one duplication twice and inflates the count the operator triages by.
    while IFS="$TAB" read -r ud ut hit; do
      [ -n "$hit" ] || continue
      was_at_base=""
      while IFS= read -r bt; do
        [ -n "$bt" ] || continue
        same_section "$ut" "$bt" || continue
        was_at_base=yes; break
      done < "$LD_T/base-titles"
      # PRE-EXISTING is decided by the same predicate against BASE, not by a string compare:
      # core may have reworded the heading between base and theirs while still having carried
      # the section all along, and calling that NEW-THIS-PULL would date the duplication to
      # this pull and hide how long it has been rotting.
      if [ -n "$was_at_base" ]; then when="PRE-EXISTING"; extra="core carried it at base too, so this has been true for some number of releases and no number-keyed join could ever have said so"
      else when="NEW-THIS-PULL"; extra="core did NOT carry it at base — upstream ${BASE}..${THEIRS} added it, so this is an absorption landing on this pull"
      fi
      # KEYED, SO THE READING CAN BE RECORDED AND CAN EXPIRE. v0.290.0 corrected this row's
      # remedy text to say a register verdict clears it, and left the mechanism untouched --
      # the code is not in ADJ_CODES, so nothing emitted a digest and NO CONFORMING RECORD
      # COULD BE WRITTEN AT ALL. The reference consumer proved it by running
      # `--adjudicated-codes` (EXTENSION-HOOK-DRIFT, EXTENSION-ANCHOR-DRIFT; this code absent),
      # with the control that the mechanism does work -- HOOK-DRIFT is in the set and 18
      # recorded verdicts took its count to zero. A corrected sentence in front of an inert
      # mechanism is worse than the wrong sentence was: it reads as actionable.
      #
      # SUPPRESSING ON A REGISTER VERDICT IS NOT THE SUPPRESSION THIS ARM DELETED, and the
      # difference is the whole reason this is safe. That one keyed on a declared `extends:`,
      # which answers "which span do I augment" and says nothing about whether core now carries
      # the body -- so it removed true findings. A verdict keyed on `adj_digest` is a human
      # having READ the body, and the digest is (entry blob + core target blob at theirs), so
      # it is spent the moment either side moves. It cannot go stale into silence.
      #
      # The level stays WARN. This row still blocks nothing; recording a verdict makes a
      # considered entry stop being re-raised cold on every pull, which is the only thing the
      # consumer was asking for.
      # The status is handed to adj_digest so the LISTING carries this row's clause too. It is
      # level WARN and still prescribes a register record, which is exactly why the id has to
      # travel with the key: eleven of the reference consumer's twelve keyed subjects are this
      # row, so a clause column that covered only the blocking arm would cover one of twelve.
      tm_digest="$(adj_digest "$entry" "$hooks" EXTENSION-TITLE-MATCHES-CORE 2>/dev/null || true)"
      ADJ_READ_WHY=""
      if [ -n "$tm_digest" ] && adj_lookup "$tm_digest" EXTENSION-TITLE-MATCHES-CORE "$entry" "$hooks"; then
        continue
      fi
      tm_read=""
      [ -z "$ADJ_READ_WHY" ] || tm_read=" Not cleared: ${ADJ_READ_WHY} [${ADJ_READ_HALF}]; append a NEW record."
      # THE SPENT-VERDICT NOTE REACHES THIS ROW TOO, for the reason `adj_check`'s
      # HARD-LAYER-ADJUDICATION-MISSING arm carries it: this row also prescribes an ENTRY EDIT and a
      # digest-keyed verdict in one sentence, so an operator following it in order spends the record
      # they just wrote and the row returns looking never-adjudicated. The call is GUARDED on a
      # non-empty digest because `adj_spent_note`'s `.subject_digest != ""` would match every prior
      # record of the entry, turning an unkeyable row into a false accusation. The clause is
      # DERIVED through `adj_clause_of` rather than written as a literal -- a literal here and a
      # derived id in the row's own cell would disagree the first time the contract renamed the
      # clause -- and it is `adj_clause_of` rather than `adj_clause_cell` because only the former
      # answers EMPTY when the code resolves to nothing, which is what the helper's guard reads.
      emit EXTENSION-TITLE-MATCHES-CORE "$entry" "$hooks" \
        "${when}: this entry's heading '$ut' names the same section as core's '$hit' in '$hooks', matched on TEXT because neither side carries a number. ${extra}. THREE dispositions, and the entry decides which: if the body DUPLICATES core's section, retire it per Rule 27(b) — an absorbed-but-kept entry starts as an exact copy and diverges from there. If it AUGMENTS that section, record it in ${ADJ_REGISTER#"$CONSUMER"/} with clause $(adj_clause_cell EXTENSION-TITLE-MATCHES-CORE) and subject_digest ${tm_digest:-<unkeyable: entry or target unreadable>} and a verdict of $(printf '%s' "$ADJ_VERDICTS" | tr '\n' '|' | sed 's/|$//'), plus a reason -- that is what clears this row, and it is the only thing that does. The digest covers this entry AND the core file it hooks at ${THEIRS}, so the verdict is spent the next time either one moves; it is a record of a reading, not an exemption for the path. If it REPRODUCES core's section in order to append to it, neither of those is the answer and the grain is: \`kind: qualifier\` with \`extends: '#${hit}'\` and \`position: append\`, which renders your addition INSIDE core's section and carries no obligation on the prose you did not write. Recording an augmenting verdict on a reproduction clears this row and leaves the copy frozen, and a frozen copy cannot receive an upstream improvement -- measured on the reference consumer at this exact clause: 165 lines reproducing a 133-line core section to carry 49 additive ones, and core's step 1 had already gained guidance the copy never received. That is Rule 27(c)'s silent fork, and the verdict channel is not where it gets fixed. Declaring \`extends: '#${hit}'\` (spelled as the core heading actually reads) is worth doing anyway because it narrows the DRIFT subject to that span, but it does NOT silence this row and never has: \`extends:\` answers 'which span do I augment', never 'does core now carry my body'. Weaker than EXTENSION-RESTATES-CORE on purpose: a numbered anchor is an identity claim, a prose heading is not, so this reports the match and does not prescribe the delete.${tm_read}$(adj_read_ask EXTENSION-TITLE-MATCHES-CORE "$hooks")$([ -n "$tm_digest" ] && adj_spent_note "$entry" "$tm_digest" "$(adj_clause_of EXTENSION-TITLE-MATCHES-CORE)")"
    done < "$LD_T/title-cands"
  fi

  # --- AN ENTRY WITH NO HEADING AT ALL IS CHECKED BY NOTHING, AND SAYS SO -----------------
  #
  # Both absorption arms join on a HEADING. The numbered one keys on `anchors_of_file`, the
  # unnumbered one on `unnumbered_titles_of_file`. An entry whose body carries no markdown
  # heading anywhere harvests EMPTY from both, so `cand` is never populated, the block above
  # never runs, and there is no `else`. The only row such an entry can produce is the drift
  # arm's `EXTENSION-OK`, which `emit-report.sh` filters out of the operator-facing section by
  # design — so an entry that no duplication join can see reads to the operator exactly like
  # an entry that was checked and found clean. That is this repo's named defect class wearing
  # a clean status, and it is silent in the direction that matters.
  #
  # THE GUARD IS "NO HEADINGS AT ALL", NOT "ext_titles IS EMPTY", AND THE DIFFERENCE IS
  # MEASURED. `ext_titles` is this file's headings MINUS the ones the numbered arm owns, so an
  # entry built entirely out of NUMBERED headings harvests empty here and IS fully checked --
  # by the numbered arm, forty lines up. A row keyed on the empty `ext_titles` would accuse it
  # of being unreachable while the joins were reading it. Measured on the reference consumer's
  # 40 registered entries with these very functions: 14 have an empty `ext_titles`, and only 4
  # of those have no heading at all -- a 10-entry false-positive set for the naive guard, and
  # ZERO for the one shipped. The 4 are real: they carry frontmatter and prose, no headings,
  # and neither join has ever been able to see them. The control in the same measurement is
  # `anchors_of_file` against core's gate-validation.md, which yields 42, so the harvesters
  # work and the 4 is an absence rather than a broken probe.
  #
  # THE PREDICATE IS `#{2,6}`, WIDER THAN EITHER JOIN'S `#{2,4}`, on purpose: this row's claim
  # is "no heading of any kind is present", and a `#####` heading would make that claim false
  # while still being invisible to both joins. Reporting the wider shape keeps the row honest
  # about what it establishes -- a body of h5 headings is a DIFFERENT gap and is not this row's
  # to state.
  #
  # HERE-STRING IS NOT NEEDED HERE because `grep -qE` reads the FILE directly, not a pipe.
  # Stated because the sibling call forty lines up is a here-string for exactly that reason and
  # the asymmetry otherwise reads as an oversight.
  #
  # WARN, NEVER ADJUDICATED. An ADJUDICATED code creates a register duty -- the operator must
  # record a verdict keyed on a digest before `apply` proceeds -- and the whole content of this
  # row is "no mechanism looked at this entry". There is nothing for a verdict to be a reading
  # OF. Promoting it would demand a recorded judgement about an absence of evidence.
  if [ -z "$ext_titles" ] && ! grep -qE '^#{2,6}[[:space:]]+' "$f"; then
    emit EXTENSION-NO-HEADINGS "$entry" "$hooks" \
      "this entry's body carries NO markdown heading, so BOTH absorption joins harvest empty from it: the numbered arm has no anchor to key on and the title arm has no title. Neither has ever been able to report this entry as absorbed, no matter how exactly core has since adopted its content, and the only other row it can produce is EXTENSION-OK — which the report filters out, so its silence has been reading as a clean check. This row is that silence made visible; it is NOT a finding about the entry's content. To make the entry joinable, give its sections markdown headings (\`### <Title>\`, or \`### <N>. [ext:$(printf '%s' "$entry" | sed -E 's#.*/##; s#\.md$##')] <Title>\` where it augments a numbered core section). If the entry is deliberately heading-less prose, nothing here is wrong with it and this row will keep reporting — that is the honest state, not a defect to suppress."
  fi

  # --- drift, at whichever grain the entry declared --------------------------
  #
  # An entry that declares only `hooks:` has a FILE as its drift subject, so any
  # change anywhere in that file lands on the operator's re-read worklist. That is
  # not a conservative default, it is a loud one: measured over the reference
  # consumer's 33 entries and the full history of the 17 core files they hook,
  # file grain produces 1421 (entry, commit) drift events against an expected 133
  # at anchor grain. Nine of every ten re-reads are a change to a part of the file
  # the entry never referred to, and a worklist that is 91% noise is one the
  # operator learns to clear rather than read.
  #
  # `extends:` is the consumer's declaration of the finer subject, so when it is
  # present the comparison is the ANCHOR'S SPAN rather than the file.
  #
  # THE NARROWING MUST NOT BE ABLE TO INVENT SILENCE. Narrowing a check is how a
  # loud true report becomes a quiet false one: if the anchor stops resolving
  # upstream — core renamed the heading, or absorbed the section away — then a
  # span-vs-span comparison has nothing to compare and the natural failure is to
  # report clean. That is this repo's named defect class arriving through the door
  # marked "improvement". So a span that does not resolve at THEIRS is its own
  # LOUD status, and it is deliberately not folded into EXTENSION-OK.
  #
  # `shadow_parts` and `section_of` are lib.sh's, byte-identical to the authoring
  # linter's under I40 — the linter's E11 and this arm must agree about which span
  # an entry declares, or whichever the operator did not run is the one that is
  # wrong.
  #
  # EVERY DECLARED SPAN IS COMPARED, NOT THE FIRST. `extends:` may name several anchors
  # (E11 allows it on every kind but qualifier), and reading only the first would watch one
  # span while the entry's other dependencies moved in silence — the narrowing inventing
  # silence, through the door marked "several spans". Any span that no longer resolves is
  # ANCHOR-MISSING; any span that changed is ANCHOR-DRIFT naming WHICH spans moved; OK only
  # when neither. MISSING and DRIFT are NOT alternatives: an entry with one span renamed and
  # another rewritten in the same range gets BOTH rows. Folding the moved span into MISSING
  # would drop it — DRIFT is the row that carries adj_prefix, so it is the only one LC-E14 can
  # adjudicate, and the next pull's BASE is already past the change. The adjudication key
  # (entry + hooked file + status) is the same shape it has always been.
  extends="$(unquote "$(fm "$f" extends)")"
  ext_ancs=""
  if [ -n "$extends" ]; then
    _sp_rc=0; _sp_v="$(shadow_parts "$extends")" || _sp_rc=$?
    [ "$_sp_rc" -eq 0 ] || ld_refuse_staging "the extends: parts of ${entry}" "$_sp_rc"
    ld_stage "$LD_T/ext-parts" "$_sp_v" "the extends: parts of ${entry}"
    while IFS= read -r ext_line; do
      [ -n "$ext_line" ] || continue
      ext_file="$(printf '%s' "$ext_line" | cut -f1)"
      ext_anc="$(printf '%s' "$ext_line" | cut -f2)"
      [ -n "$ext_file" ] || ext_file="$hooks"
      # A mismatch (or an empty anchor) is E11's ERROR at authoring time. Here it means
      # the entry declares a dependency this loop cannot narrow to, so the WHOLE entry
      # falls back to file grain rather than report on a subset of what it declared.
      if [ "$ext_file" != "$hooks" ] || [ -z "$ext_anc" ]; then ext_ancs=""; break; fi
      ext_ancs="${ext_ancs}${ext_anc}
"
    done < "$LD_T/ext-parts"
  fi

  if ( git -C "$DIST" diff --quiet --no-textconv "$BASE" "$THEIRS" -- "$cp" ) 2>/dev/null; then
    emit EXTENSION-OK "$entry" "$hooks" "hooked core file unchanged"
  elif [ -n "$ext_ancs" ]; then
    ext_missing=""; ext_moved=""; ext_all=""
    ld_stage "$LD_T/ext-ancs" "$ext_ancs" "the extends: anchors of ${entry}"
    while IFS= read -r ext_anc; do
      [ -n "$ext_anc" ] || continue
      ext_all="${ext_all}${ext_all:+, }'${ext_anc}'"
      ext_new="$(git_show "$THEIRS" "$cp" | section_of "$ext_anc")" || ld_memo_ok "$?" "reading ${cp} at ${THEIRS} for ${entry}"
      if [ -z "$ext_new" ]; then
        ext_missing="${ext_missing}${ext_missing:+, }'${ext_anc}'"
        continue
      fi
      have "$BASE" "$cp" || :
      ext_old="$(git_show "$BASE" "$cp" | section_of "$ext_anc")" || ld_memo_ok "$?" "reading ${cp} at ${BASE} for ${entry}"
      [ "$ext_old" = "$ext_new" ] || ext_moved="${ext_moved}${ext_moved:+, }'${ext_anc}'"
    done < "$LD_T/ext-ancs"
    if [ -n "$ext_missing" ]; then
      emit EXTENSION-ANCHOR-MISSING "$entry" "$hooks" \
        "declares extends: ${ext_missing}, which resolves to NO heading in '$hooks' at ${THEIRS}. Upstream renamed or removed the section this entry augments, so there is no longer a span to narrow drift to — and an anchor that resolves to nothing would otherwise compare empty against empty and report clean forever. Re-anchor extends: to the heading that replaced it, or retire the entry if the section was absorbed away."
    fi
    if [ -z "$ext_moved" ]; then
      [ -n "$ext_missing" ] || emit EXTENSION-OK "$entry" "$hooks" "hooked core file changed ${BASE}..${THEIRS} but the declared extends: span(s) ${ext_all} did not"
    else
      emit EXTENSION-ANCHOR-DRIFT "$entry" "$hooks" \
        "$(adj_prefix "$entry" "$hooks" EXTENSION-ANCHOR-DRIFT)the declared extends: span(s) ${ext_moved} in '$hooks' changed ${BASE}..${THEIRS} — re-read this entry against the new core text for that section. This is the file-grain re-read narrowed to the span(s) the entry actually declared; everything else that moved in this file is not this entry's business."
    fi
  else
    emit EXTENSION-HOOK-DRIFT "$entry" "$hooks" "$(adj_prefix "$entry" "$hooks" EXTENSION-HOOK-DRIFT)hooked core file changed ${BASE}..${THEIRS} — this entry declares no extends: anchor, so its drift subject is the whole file; re-read it against the new core text"
  fi
done < "$LD_T/extensions"

# --- `--list-adjudications`: THE REPORT -----------------------------------------------------
#
# One line per keyed subject, joined to the register through `adj_verdict` — the SAME reader
# `adj_lookup` is written in terms of, so the listing and the gate can never disagree about
# what counts as a record.
#
# THE JOIN KEY IS THE DIGEST ALONE, AND THE CLAUSE COLUMN IS NOT PART OF IT. That is stated
# here because the column's presence otherwise reads as a second key: `adj_verdict` selects on
# `subject_digest` and on nothing else, and two records under one digest with different clauses
# both answer that lookup. The column is LAST for the same reason — the digest stays field 4,
# where every reader of this stream already finds it.
#
# WHY THE COLUMN IS HERE AT ALL. `clause` sits in the register schema's `required`, so it is a
# field the operator MUST supply and cannot obtain from anywhere else in this stream: the row
# that prescribes the record hands over the digest verbatim and the listing is the documented
# way to re-read a key after the block has cleared. Two clauses produce keyed rows whose text
# differs only in a quoted status name, so a reader following the one worked example writes that
# example's id every time. Measured on the reference consumer over one pull's range: of the 16
# keyed subjects this listing prints, 3 carry a recorded clause the fired status does not map
# to; and 2 of its 441 register records carry a value that is not a contract clause id at all.
# Neither the row nor this listing could have said so.
#
# THE COUNT LINE IS ON STDERR AND IS ALWAYS PRINTED, INCLUDING AT ZERO. This mode's answer is
# frequently an ABSENCE, and an empty stdout is what a broken pass, a wrong consumer root and a
# genuinely unkeyed layer all look like. The count states which one it was; a reader that
# extracted nothing says so in the same words a clean tree does, and this is the repo's rule
# about a zero being reported with its own control.
if [ "$MODE" = list ]; then
  _n=0; _withv=0; _without=0
  # STAGED, WITH THE DEDUPE'S STATUS READ: a failed dedupe read as a layer with no keyed subject,
  # and the count line below then said ZERO -- the one reading it warns is not a clean.
  _al_rc=0
  sort -u "$ADJ_LIST_FILE" 2>/dev/null | awk -F"$TAB" -v OFS="$TAB" '
      { k = $1 OFS $2 OFS $3
        if (!(k in seen)) { seen[k] = 1; order[++nk] = k }
        if ($4 != "" && index("," cl[k] ",", "," $4 ",") == 0) cl[k] = (cl[k] == "" ? $4 : cl[k] "," $4)
        if ($5 != "" && index("," st[k] ",", "," $5 ",") == 0) st[k] = (st[k] == "" ? $5 : st[k] "," $5) }
      END { for (i = 1; i <= nk; i++) print order[i], cl[order[i]], st[order[i]] }
    ' > "$LD_T/adj-list-subjects" || _al_rc=$?
  if [ "$_al_rc" -ne 0 ]; then
    rm -f "$ADJ_LIST_FILE"
    ld_refuse "the subject dedupe of the adjudication listing" "$_al_rc"
  fi
  # W4: this mode's writer, counted like the classify rows, so the N in its refusal is real. A
  # failed row ends the listing -- the break, and the count line below is withheld: a count of
  # subjects LISTED beside a listing that is missing some is the short-reads-as-complete shape.
  # THE VERDICT COLUMN IS WHAT CLEARS, read through adj_verdict with each status that keyed the
  # subject, so the listing answers exactly as the gate does. A record that exists and does not
  # clear prints `(recorded, not clearing: <which half failed>)` rather than `(none)`: the
  # operator opened the listing to find that record, and `(none)` would say it was never written.
  # Each row split by parameter expansion: the clause column is empty whenever adj_clause_of finds
  # no mapping, and a tab is IFS whitespace, so `IFS=<tab> read` would collapse the empty field and
  # shift the status into the clause variable.
  while IFS= read -r _row; do
    [ "$ld_emit_failed" -eq 0 ] || break
    _e="${_row%%"$TAB"*}"; _rest="${_row#*"$TAB"}"
    _t="${_rest%%"$TAB"*}"; _rest="${_rest#*"$TAB"}"
    _d="${_rest%%"$TAB"*}"; _rest="${_rest#*"$TAB"}"
    _c="${_rest%%"$TAB"*}"; _s="${_rest#*"$TAB"}"
    [ -n "$_e" ] || continue
    _n=$((_n + 1))
    if [ "$_d" = "-" ]; then
      printf 'ADJUDICABLE\t%s\t%s\t(unkeyable: entry or target unreadable)\t(none)\t%s\n' "$_e" "$_t" "${_c:-(unmapped)}"; ld_wrote $?
      _without=$((_without + 1)); continue
    fi
    # A SUBJECT KEYED BY SEVERAL STATUSES CLEARS ONLY WHEN EVERY ONE OF THEM CLEARS -- the gate
    # judges each status's row on its own, so a listing that showed a verdict because one clause
    # cleared would call adjudicated a subject whose other row still blocks.
    _v=""; _rc=0; _nc=""; _all=1
    _srest="${_s},"
    while [ -n "$_srest" ]; do
      _st="${_srest%%,*}"; _srest="${_srest#*,}"
      adj_lookup "$_d" "$_st" "$_e" "$_t"; _lrc=$?
      case "$_lrc" in
        0) _sv="$(adj_verdict "$_d" "$_st" "$_e" "$_t")"; _v="${_v}${_v:+$NL}${_sv}" ;;
        2) _rc=2; break ;;
        3) _all=0; [ -n "$_nc" ] || _nc="${ADJ_READ_HALF} for $(adj_clause_of "$_st")" ;;
        *) _all=0 ;;
      esac
    done
    if [ "$_rc" -eq 2 ]; then
      _v="(register unreadable: jq is not on PATH)"; _without=$((_without + 1))
    elif [ "$_all" -eq 0 ] && [ -n "$_nc" ]; then
      _v="(recorded, not clearing: ${_nc})"; _without=$((_without + 1))
    elif [ "$_all" -eq 0 ] || [ -z "$(printf '%s' "$_v" | tr -d '\n')" ]; then
      _v="(none)"; _without=$((_without + 1))
    else
      # Comma-joined rather than first-wins: two DIFFERING verdicts under one key is the state
      # adj_register_contradictions blocks on, and a reader that showed one of them would hide
      # the thing the operator opened the listing to find. Deduped, because this column answers
      # "which verdict is recorded" — the reference consumer carries one key with the same
      # verdict written twice, and rendering that as `still-additive,still-additive` reads like
      # a contradiction when it is a duplicate line.
      _v="$(printf '%s\n' "$_v" | sort -u | grep -v '^$' | tr '\n' ',' | sed 's/,$//')"; _withv=$((_withv + 1))
    fi
    printf 'ADJUDICABLE\t%s\t%s\t%s\t%s\t%s\n' "$_e" "$_t" "$_d" "$_v" "${_c:-(unmapped)}"; ld_wrote $?
    # THE DEDUPE KEY IS THE SUBJECT, NOT THE WHOLE LINE, AND THAT IS A CORRECTION THIS CHANGE
    # FORCED. `sort -u` over the accumulated rows was a subject dedupe only while every column
    # was a property of the subject. The clause is a property of the ROW: one entry can be keyed
    # by two clauses in a single pass — the reference consumer has two subjects keyed by both
    # LC-E19's title-join and LC-E4's hook-drift — so the whole-line unique split each of them in
    # two and the listing grew 16 subjects to 18. Measured on a clone of the reference consumer
    # over eb49b783..a798e215; the count line said 18 and would have been counting rows while
    # calling them subjects. Comma-joined and sorted, for the reason the verdict column beside it
    # is: showing one of two would hide the thing the operator opened the listing to find.
  done < "$LD_T/adj-list-subjects"
  rm -f "$ADJ_LIST_FILE"
  [ "$ld_emit_failed" -eq 0 ] && echo "layer-drift --list-adjudications: ${_n} keyed subject(s) in ${BASE}..${THEIRS} — ${_withv} with a clearing verdict, ${_without} without. A subject is any row this pass asked adj_digest to key; ZERO means the pass produced no keyed row, not that the layer is clean." >&2
  ld_finish
fi
ld_finish
}
# Sourced (BL-878): define ld_main and return; run as a program: run it.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ld_main "$@"
