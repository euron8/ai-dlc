#!/usr/bin/env bash
# Seed for the push-candidate ledger closer (reconcile/ledger-reverify.sh).
#
# Builds a throwaway DISTRIBUTION git repo with a `base` and a `theirs` commit, and a
# consumer root whose ledger has three OPEN-looking entries that differ ONLY in what
# `theirs` contains:
#
#   Entry A  verify: theirs_lacks … "MARKER_A"  — theirs STILL lacks it  -> STILL-LIVE
#   Entry B  verify: theirs_lacks … "MARKER_B"  — theirs ADDED it        -> CLOSE-CANDIDATE
#   Entry C  same verify as B, but annotated ADOPTED UPSTREAM            -> skipped (closed)
#
# A and B carry IDENTICAL verify directives except the substring; the only reason they
# classify differently is what `theirs` holds. A closer that reads `base` (not `theirs`)
# sees neither marker and calls BOTH still-live — which is the defect the fixture catches.
#
# Usage: seed.sh   -> prints "<dist> <base> <consumer> <theirs>" on one line.
set -eu

TMP="$(mktemp -d "${TMPDIR:-/tmp}/ledger-reverify-XXXXXX")"
DIST="$TMP/dist"
CONS="$TMP/consumer"
mkdir -p "$DIST" "$CONS"

# A SUBJECT FOR THE CWD ARM, and it exists because every other `sh` receipt in this seed names
# an ABSOLUTE path (`/nonexistent/...`) or interpolates `$CONSUMER`. Both resolve the same from
# any directory, so none of them could ever have detected a receipt being evaluated at the
# caller's cwd instead of the consumer root -- which is how that defect shipped. The real
# ledger's receipts are written the other way: a BARE consumer-relative path.
mkdir -p "$CONS/.claude/skills/ai-dlc-update/reconcile"
printf 'MARKER_RELATIVE_SUBJECT\n' > "$CONS/.claude/skills/ai-dlc-update/reconcile/ledger-rotate.sh"

git -C "$DIST" init -q
git -C "$DIST" config user.email seed@fixture
git -C "$DIST" config user.name seed

mkdir -p "$DIST/core/skills/ai-dlc" "$DIST/core/scripts"
SK="$DIST/core/skills/ai-dlc/SKILL.md"

# `SKILL.md` is UNIQUE in this tree — that is what lets a consumer-namespace path resolve by
# basename. `validate-thing.sh` is DELIBERATELY duplicated across two directories so the
# ambiguous case has something to be ambiguous about: the fallback must refuse to guess when
# a basename matches more than one file, not pick the first.
printf '#!/bin/sh\necho thing\n' > "$DIST/core/scripts/validate-thing.sh"
printf '#!/bin/sh\necho thing\n' > "$DIST/core/skills/ai-dlc/validate-thing.sh"

# --- pre-base: THE ABSORPTION COMMIT, DELIBERATELY BEFORE base ---
#
# `named_absorbed()` searches history reachable from THEIRS, not `BASE..THEIRS`, and this commit
# is what makes that difference testable. On the reference consumer every measured absorption
# predated the pull's own base, so a bounded search fires on exactly one pull and then goes
# silent forever if the operator missed it. Placing the naming commit before base means a
# search re-bounded to BASE..THEIRS loses the row, and nothing else changes.
#
# The message also names Entry A's PROSE label verbatim. That is the id-shape guard's control:
# a label is whatever precedes the first em dash, and for a bullet with no em dash that is its
# whole bold title. Feeding prose to `git log --grep` matches by common words, so the guard must
# refuse a label that is not id-shaped even when the history genuinely contains those words.
printf '# SKILL\nrule one\n' > "$SK"
printf '0.099.0\n' > "$DIST/VERSION"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'feat(v0.099.0): land two consumer-filed entries' \
  -m 'Absorbs PC-FIXTURE-NAMED-BUT-RECEIPT-STUCK and PC-FIXTURE-NAMED-MANUAL.' \
  -m 'Prose-guard control: this line says Entry A still lacked upstream. verbatim.' \
  -m 'PC-S901 and PC-S902 also land here.'

# THE SHORT-ID COMMITS. Upstream cites `PC-S<n>`, never the full slug -- measured against it at
# 0.328.0, the slug search found 20 of 128 ledger entries while 20 of 29 prefixes appeared. The
# message above therefore names PC-S901 and PC-S902 and NOT their slugs, which is the shape the
# join was blind to. PC-S901 is carried by exactly ONE open ledger entry and PC-S902 by TWO, and
# BOTH get one unattributed NAMED-UPSTREAM-AMBIGUOUS row: a bare prefix does not say which entry
# it means (the sprint may have filed others since closed or rotated), and naming one would tell
# the operator to close an entry upstream may never have touched.

# --- pre-base: THE MIDDLE-COMMIT CASE, AND THE TWO NEAR-MISSES THAT SIT BESIDE IT ---
#
# `named_absorbed()` reported the NEWEST and the OLDEST commit whose message names the id and
# nothing between them. The two ends are the worst pair to elect: the oldest mention is the commit
# that FILED the entry, or a plan, and the newest is the withdrawal or the docs commit written
# after the fix landed. The absorbing commit sits in the MIDDLE and was never shown.
#
#   PC-S904  THREE naming commits, the ABSORBING one in the MIDDLE. Newest is a WITHDRAWAL,
#            oldest is a docs handoff, and NEITHER touches a subject. This is the motivating
#            shape, and the arm that reads it fires here or the population is not what it looks.
#   PC-S906  TWO naming commits, so the two ends ARE the whole set and nothing can be hidden.
#            THE NEAR-MISS, and it is in the SAME ledger and the SAME run as PC-S904 carrying a
#            byte-identical receipt, so both entries emit the same two rows and the run is the
#            same size whichever is being read. An implementation that keys on the COUNT
#            (`n > 1`) and reads no sha classifies the two identically and cannot pass. In a
#            SEPARATE run it could only ever ask whether the arm fires at all, never whether it
#            fires on the right commits.
#   PC-S905  ONE naming commit -- the single-commit branch, which the list must leave alone.
#
# ALL OF THEM SIT BEFORE base, for the same reason the commit above does: a search bounded to
# `BASE..THEIRS` must lose every named row together, and a naming commit inside that range would
# survive the bound.
#
# EACH ABSORBING COMMIT TOUCHES A FILE OF ITS OWN. "Which commit did the work" is then derivable
# from the repo, so the fixture's precondition arm does not have to read it off the row it is
# about to test.
mkdir -p "$DIST/docs"

printf 'a handoff that files the entry\n' > "$DIST/docs/s904-handoff.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(plan): file PC-S904-ABSORBED-IN-THE-MIDDLE-COMMIT as a handoff' \
  -m 'Lands no fix. OLDEST of the three commits naming this id.'

printf '#!/bin/sh\necho s904 fixed\n' > "$DIST/core/scripts/s904-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S904-ABSORBED-IN-THE-MIDDLE-COMMIT' \
  -m 'THE ABSORBING COMMIT, and it is neither end of the range.'

printf 'a handoff that files the entry\nwithdrawn\n' > "$DIST/docs/s904-handoff.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(ledger): withdraw PC-S904-ABSORBED-IN-THE-MIDDLE-COMMIT, premise was false' \
  -m 'Lands no fix. NEWEST of the three commits naming this id.'

printf '#!/bin/sh\necho s905 fixed\n' > "$DIST/core/scripts/s905-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S905-ONE-NAMING-COMMIT-ONLY'

printf '#!/bin/sh\necho s906 fixed\n' > "$DIST/core/scripts/s906-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S906-TWO-NAMING-COMMITS-NOTHING-HIDDEN'

printf 'landed\n' > "$DIST/docs/s906-note.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(ledger): record PC-S906-TWO-NAMING-COMMITS-NOTHING-HIDDEN as landed'

# THE NAMING COMMIT FOR THE ENTRY WHOSE RECEIPT IS REFUSED. `NAMED-UPSTREAM` is emitted above the
# verb dispatch, so a refusal that `continue`s must leave it standing; without a naming commit the
# arm asserting that has no subject and would pass against an engine that dropped the row.
printf '#!/bin/sh\necho s907 fixed\n' > "$DIST/core/scripts/s907-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S907-NAMED-UPSTREAM-SURVIVES-A-REFUSED-RECEIPT'

# THE NAMING COMMIT FOR THE RECEIPT-LESS PAIR. An open id-keyed entry with NO receipt reaches the
# naming query through a `0/0` extraction row; without a commit naming one such entry the arm
# asserting that has no subject. The same message names an ALL-CAPS HYPHENATED heading that is
# NOT an entry id: it passes `named_absorbed()`'s local case guard (charset and a hyphen) and fails
# the shared `ledger_entry_id()`, so the extraction filter is the only thing keeping it silent.
printf '#!/bin/sh\necho receiptless fixed\n' > "$DIST/core/scripts/receiptless-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-FIXTURE-NORECEIPT-NAMED-UPSTREAM' \
  -m 'Also names FIXTURE-CAPS-HEADING-NOT-AN-ID, which is a heading and not an entry id.'

# --- pre-base: WHAT A NAMING SET CHANGED (the reach of NAMED-UPSTREAM) ---
#
# A naming commit that changes nothing a consumer installs cannot have absorbed a consumer defect,
# and `ledger-reverify.sh` reports such a set as NAMED-UPSTREAM-DOCS-ONLY. Every naming commit
# above touches `core/`, so each of these is the one subject of its own arm:
#
#   PC-S950  ONE naming commit, docs/ only           -> NAMED-UPSTREAM-DOCS-ONLY, never NAMED-UPSTREAM
#   PC-S951  ONE naming commit, templates/ only      -> NAMED-UPSTREAM. `templates/` is installed too,
#            so a predicate keyed on `core/` alone demotes it -- the near-miss for the S950 arm.
#   PC-S952  a MERGE commit names it; its side branch touches core/ and names nothing. `git log
#            --name-only` lists NO files for a merge without `-m`, so a predicate that forgets `-m`
#            scores this as docs-only.
#   PC-S953  a SHARED prefix (two entries) cited by ONE docs-only commit -> the AMBIGUOUS row says
#            none of its commits changes core/ or templates/.
#   PC-S902  gains a SECOND citing commit here, so its AMBIGUOUS row has a list to get wrong: the
#            row used to print the newest sha alone.
printf 'a plan that cross-references an entry\n' > "$DIST/docs/s950-plan.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(plan): cross-reference PC-S950-DOCS-ONLY-NAMING in the resume block'

mkdir -p "$DIST/templates"
printf 'a template line\n' > "$DIST/templates/s951.md.template"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S951-TEMPLATES-ONLY-NAMING'

S952_MAIN="$(git -C "$DIST" symbolic-ref --short HEAD)"
git -C "$DIST" checkout -q -b s952-side
printf '#!/bin/sh\necho s952 fixed\n' > "$DIST/core/scripts/s952-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'side work, names no entry'
git -C "$DIST" checkout -q "$S952_MAIN"
printf 'main-line note\n' > "$DIST/docs/s952-mainline.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs: a main-line note, names no entry'
git -C "$DIST" merge -q --no-ff --no-edit s952-side -m 'Merge: absorb PC-S952-MERGE-NAMING'
git -C "$DIST" branch -q -D s952-side
[ "$(git -C "$DIST" rev-list --parents -n 1 HEAD | wc -w | tr -d ' ')" = 3 ] \
  || { echo 'seed: the PC-S952 naming commit is not a merge' >&2; exit 1; }

printf 'a ledger note\n' > "$DIST/docs/s953-note.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(ledger): PC-S953 cited for both entries, no fix'

# A heading whose dash sits INSIDE a parenthetical (label_cut): the label keeps its whole
# parenthetical, label_entry_id accepts id + one balanced group, and this full-slug commit names it.
printf 'a paren-dash note\n' > "$DIST/docs/s975-note.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(ledger): PC-S975-PAREN-DASH-HEADING named in full'

# One prefix whose first entry is named by its full slug and whose second is not (the AMBIGUOUS row must
# state the search for the entry it is emitted from, never for every entry), and one prefix whose second
# entry carries a label label_entry_id refuses (no slug search ran for it; the row names it).
printf 'a prefix note\n' > "$DIST/docs/s976-note.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(ledger): PC-S976 and PC-S977 cited; PC-S976-ONE-NAMED-IN-FULL named'

#   PC-S954  THE RELEASE SHAPE this distribution ships: the parent carries the core/ fix and names
#            nothing, and the ONLY naming commit is the release, which changes VERSION and
#            CHANGELOG.md and nothing else -> NAMED-UPSTREAM. A predicate keyed on core/ and
#            templates/ alone reads it docs-only, and that row told the operator not to close a
#            real absorption.
printf '#!/bin/sh\necho s954 fixed\n' > "$DIST/core/scripts/s954-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix(reconcile): the subject the next release discharges'
printf '0.099.5\n' > "$DIST/VERSION"
printf '# Changelog\n\n## 0.099.5\n\n- PC-S954 discharged.\n' > "$DIST/CHANGELOG.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m '0.099.5 -- discharges PC-S954-RELEASE-COMMIT-NAMING'
[ "$(git -C "$DIST" show --name-only --format= HEAD | sort | tr '\n' ' ')" = 'CHANGELOG.md VERSION ' ] \
  || { echo 'seed: the PC-S954 naming commit does not change exactly VERSION and CHANGELOG.md' >&2; exit 1; }
git -C "$DIST" log -1 --format=%B HEAD~1 | grep -q 'PC-S954' \
  && { echo 'seed: the PC-S954 fix commit names the id, so the release is not the only naming commit' >&2; exit 1; }

# --- pre-base: THE NOT-DISCHARGED CITATION FORM (BL-145's producer half) ---
#
# A release that cites an entry it did NOT discharge names it on a body line reading exactly
# `Not-discharged: PC-S<n>[-<SLUG>]`, column 0. Every commit below touches core/, so the reach
# predicate scores each `code` and only the citation filter can tell them apart:
#
#   PC-S955  ONE core commit, names the id ONLY in the form   -> NAMED-UPSTREAM-CITED-ONLY
#   PC-S956  ONE core commit, names it in the SUBJECT and in the form -> NAMED-UPSTREAM (both forms:
#            the ordinary mention still counts)
#   PC-S957  ONE core commit discharging -X in the subject and citing -Y in the form: X reads
#            NAMED-UPSTREAM, Y reads CITED-ONLY -- a filter that drops a whole commit for ANY form
#            line would take X with it
#   PC-S958  a core commit naming it only in the form, plus a DOCS commit naming it ordinarily ->
#            NAMED-UPSTREAM-DOCS-ONLY: reach is computed over the RESIDUE, never the whole set
#   PC-S959  ONE core commit carrying the form INLINE (not at column 0) -> NAMED-UPSTREAM: only the
#            canonical line form is a citation
printf '#!/bin/sh\necho s955\n' > "$DIST/core/scripts/s955-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m '0.099.6 -- a release that fixes something else' \
  -m 'Not-discharged: PC-S955-FORM-ONLY-CITATION'
printf '#!/bin/sh\necho s956\n' > "$DIST/core/scripts/s956-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S956-BOTH-FORMS-CITATION' \
  -m 'Not-discharged: PC-S956-BOTH-FORMS-CITATION'
printf '#!/bin/sh\necho s957\n' > "$DIST/core/scripts/s957-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S957-ORDINARY-X' \
  -m 'Not-discharged: PC-S957-FORM-Y'
printf '#!/bin/sh\necho s958\n' > "$DIST/core/scripts/s958-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix(reconcile): a change to another subject' \
  -m 'Not-discharged: PC-S958-FORM-CORE-ORDINARY-DOCS'
printf 'a plan that cross-references s958\n' > "$DIST/docs/s958-plan.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(plan): cross-reference PC-S958-FORM-CORE-ORDINARY-DOCS'
printf '#!/bin/sh\necho s959\n' > "$DIST/core/scripts/s959-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: an unrelated change' \
  -m 'The text Not-discharged: PC-S959-INLINE-FORM-CITATION sits mid-line here.'
# THE SHAPES, ASSERTED AGAINST THE REPO. One column-0 form line for each of S955/S956/S957-Y/S958,
# and NONE for S959, whose only mention is the inline one.
s95x_form="$(git -C "$DIST" log -5 --format=%B HEAD~1 | grep -cE '^Not-discharged: PC-S95[5-8]-[A-Z0-9-]+$')" || s95x_form=0
s959_form="$(git -C "$DIST" log -1 --format=%B HEAD | grep -cE '^Not-discharged: ')" || s959_form=0
s959_any="$(git -C "$DIST" log -1 --format=%B HEAD | grep -c 'Not-discharged: PC-S959-INLINE-FORM-CITATION')" || s959_any=0
[ "$s95x_form" = 4 ] && [ "$s959_form" = 0 ] && [ "$s959_any" = 1 ] \
  || { echo "seed: the not-discharged shapes are wrong (column-0 form lines $s95x_form want 4; S959 column-0 $s959_form want 0, inline $s959_any want 1)" >&2; exit 1; }

printf '#!/bin/sh\necho s902 second\n' > "$DIST/core/scripts/s902-second.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a second change citing PC-S902'

# --- pre-base: IDS IN THE SHARED CLASS `[A-Za-z0-9_.-]`, AND THE PREFIX BOUNDARY THAT CLASS IMPLIES ---
#
# `named_absorbed` and `named_ambiguous` opened with a local `[A-Z0-9-]` guard, so an id carrying
# `.` or `_` got no naming row at all; the sprint-prefix search read `_` and an id-continuing `.` as
# the END of the prefix. Every commit below touches core/ and each entry's receipt path, so the
# reach and subject predicates score the plain kind and only the id class decides:
#
#   PC-S810  a DOTTED+UNDERSCORED bullet id named by full slug          -> NAMED-UPSTREAM
#   PC-S811  the same, as a `## ` HEADING with an em-dash subtitle      -> NAMED-UPSTREAM
#            (the reference consumer's real instance is this shape)
#   PC-S812  a dash-only id named by the SAME commit, the control       -> NAMED-UPSTREAM
#   PC-S802  a prefix shared ONLY by two dotted entries, named by prefix -> one AMBIGUOUS row
#   PC-S816  a dotted id cited only on a `Not-discharged:` line         -> NAMED-UPSTREAM-CITED-ONLY
#   PC-S813  prefix mentioned only as `PC-S813_…`, a longer id          -> no naming row
#   PC-S814  prefix mentioned only as `PC-S814.3-…`, a longer id        -> no naming row
#   PC-S817  a SHARED prefix mentioned only as `PC-S817_…`              -> no AMBIGUOUS row
#   PC-S815  prefix followed by a FULL STOP and a space                 -> one AMBIGUOUS row
#   validate-fixture-gates.sh  a RECEIPTED lowercase prose label with a dash and a dot, named
#            verbatim by a commit -> no naming row: a widened class admits it, the shared rule not
for f in s810-subject s811-subject s812-subject; do printf '#!/bin/sh\necho %s\n' "$f" > "$DIST/core/scripts/$f.sh"; done
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S810-3.2-DOTTED_SLUG-NAMED, PC-S811-4.1_HEADING-FORM and PC-S812-DASH-ONLY-CONTROL'
printf '#!/bin/sh\necho s802\n' > "$DIST/core/scripts/s802-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a change citing PC-S802 for both of its dotted entries'
printf '#!/bin/sh\necho s816\n' > "$DIST/core/scripts/s816-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m '0.099.7 -- a release that fixes something else again' \
  -m 'Not-discharged: PC-S816-5.2-DOTTED_CITED'
printf '#!/bin/sh\necho s813\n' > "$DIST/core/scripts/s813-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a change to PC-S813_UNDERSCORE_CONTINUES, a longer id'
printf '#!/bin/sh\necho s814\n' > "$DIST/core/scripts/s814-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a change to PC-S814.3-DOT-CONTINUES, a longer id'
printf '#!/bin/sh\necho s817\n' > "$DIST/core/scripts/s817-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a change to PC-S817_SHARED_CONTINUES, a longer id'
printf '#!/bin/sh\necho s815\n' > "$DIST/core/scripts/s815-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb the defect filed as PC-S815. Nothing else.'
printf '#!/bin/sh\necho gates\n' > "$DIST/core/scripts/validate-fixture-gates.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: tighten validate-fixture-gates.sh'
# THE SHAPES, ASSERTED AGAINST THE REPO. The shared-prefix slugs appear in no message and the bare
# PC-S802 token in exactly one; the three continuation prefixes are followed by an id byte in one
# message each and by a boundary byte in none; the full stop is followed by a space.
s8_msgs="$(git -C "$DIST" log -9 --format=%B HEAD)"
s8_slug="$(printf '%s\n' "$s8_msgs" | grep -cE 'PC-S802-|PC-S817-')" || s8_slug=0
s8_tok="$(printf '%s\n' "$s8_msgs" | grep -cE 'PC-S802 ')" || s8_tok=0
s8_cont="$(printf '%s\n' "$s8_msgs" | grep -cE 'PC-S81[347][_.][A-Z0-9]')" || s8_cont=0
s8_bnd="$(printf '%s\n' "$s8_msgs" | grep -cE 'PC-S81[347]([^0-9A-Za-z_.-]|[.][^0-9A-Za-z_-]|[.]?$)')" || s8_bnd=0
s8_stop="$(printf '%s\n' "$s8_msgs" | grep -cE 'PC-S815[.] ')" || s8_stop=0
[ "$s8_slug" = 0 ] && [ "$s8_tok" = 1 ] && [ "$s8_cont" = 3 ] && [ "$s8_bnd" = 0 ] && [ "$s8_stop" = 1 ] \
  || { echo "seed: the id-class shapes are wrong (shared slugs $s8_slug want 0, PC-S802 token $s8_tok want 1, continuations $s8_cont want 3, bare boundaries $s8_bnd want 0, full stop $s8_stop want 1)" >&2; exit 1; }

# THE SUBJECTS OF THREE `sh` CLOSE-CANDIDATE DETAIL CELLS (run.sh lr_unit_id_class, which appends
# their entries to its own cut ledger, so the main ledger and its RECEIPTS-UNDECIDED row do not
# move). s818 and s819 exist from here on, so a receipt asserting their ABSENCE at a ref exits
# non-zero at base AND at theirs: closed already at base. Only s818's id is named by a commit.
printf '#!/bin/sh\necho s818\n' > "$DIST/core/scripts/s818-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S818-6.1-SH_CLOSED_AT_BASE'
printf '#!/bin/sh\necho s819\n' > "$DIST/core/scripts/s819-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: a subject no entry id is named beside'
# s822: cited ONLY on a Not-discharged: line. s823: named only by a docs-only commit. Each commit
# adds the file its entry's receipt asserts absent, so both receipts are closed at base already.
printf '#!/bin/sh\necho s822\n' > "$DIST/core/scripts/s822-other.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m '0.099.8 -- a release that fixes something else once more' \
  -m 'Not-discharged: PC-S822-7.1-SH_CITED_ONLY'
printf 'a plan line\n' > "$DIST/docs/s823-plan.md"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'docs(plan): cross-reference PC-S823-7.2-SH_DOCS_ONLY'
# s824: a DUPLICATE id (two consecutive entries share it). This core commit names it and adds the
# file its first copy's receipt reads, so that copy is a plain NAMED-UPSTREAM.
printf '#!/bin/sh\necho s824\n' > "$DIST/core/scripts/s824-subject.sh"
git -C "$DIST" add -A
git -C "$DIST" commit -q -m 'fix: absorb PC-S824-DUPLICATE-ID'

# --- base: neither marker present ---
printf '# SKILL\nrule one\nrule two\n' > "$SK"
printf '0.100.0\n' > "$DIST/VERSION"
# THE BACKSLASH SUBJECT, and the three shapes the reference consumer's own ledger has carried.
# Line 2 is prose with BARE backticks, present here and gone at theirs: a receipt quoting it
# with markdown-escaped backticks is the filed defect, and the same receipt written bare is the
# near-miss control. Line 3 carries a LITERAL backslash-backtick pair, the shell-printf shape an
# earlier consumer entry anchored on where the backslashes WERE the defect text; theirs drops
# them. Line 4 is the text a regex-shaped anchor is aimed at, kept identical at both refs.
# printf's `\\` yields one backslash and `%%` one percent sign, so the file holds exactly
# `_base_ \`%s\`` on line 3 -- asserted by the seed rather than trusted.
RT="$DIST/core/skills/ai-dlc/steps/route.md"
mkdir -p "$(dirname "$RT")"
printf '# route\nReply `trim` to have me trim it to its budget.\n_base_ \\`%%s\\`\nversion: 9.9.9\n' > "$RT"
grep -qF -- '_base_ \`%s\`' "$RT" || { echo 'seed: route.md line 3 is not the literal backslash-backtick pair' >&2; exit 1; }
# THE PATH-FIELD SUBJECT: a file whose name carries an underscore, so a markdown author may
# write it `route\_notes.md`. Its token is present here and gone at theirs; a correctly spelled
# receipt on it closes, an escaped one must be refused rather than resolved by basename.
RN="$DIST/core/skills/ai-dlc/steps/route_notes.md"
printf '# notes\nTHE_DEFECT_TOKEN lives here at base\n' > "$RN"
git -C "$DIST" add -A
git -C "$DIST" commit -qm base
BASE="$(git -C "$DIST" rev-parse HEAD)"

# --- mid: MARKER_B added HERE, at 0.101.0 (Entry B absorbed) ---
# The absorption is deliberately NOT at the tip. A close row names the version where the
# substring actually appeared, and with base->theirs adjacent that claim is indistinguishable
# from naming theirs' VERSION — which is what the code used to do, wrongly, for every
# absorption that predated the pull.
printf '# SKILL\nrule one\nrule two\nMARKER_B a rule upstream just absorbed\n' > "$SK"
printf '0.101.0\n' > "$DIST/VERSION"
git -C "$DIST" add -A
git -C "$DIST" commit -qm mid

# --- mid2: MARKER_C added HERE, and VERSION IS NOT BUMPED (the FIX-THEN-RELEASE shape) ---
# The two shapes are both real and a fix for one is the mirror defect for the other, so the seed
# carries BOTH. `mid` above is FIX-IS-RELEASE: the commit that introduced MARKER_B bumped VERSION
# in the same commit, so the release IS that commit. This one is the other shape: the change
# lands while VERSION still reads 0.101.0 and the bump arrives separately, below. Reading the
# VERSION blob AT this commit reports 0.101.0 -- one release early, and permanently, because the
# operator copies it into `ADOPTED UPSTREAM (v…)`.
printf '# SKILL\nrule one\nrule two\nMARKER_B a rule upstream just absorbed\nMARKER_C absorbed one commit before its release\n' > "$SK"
git -C "$DIST" add -A
git -C "$DIST" commit -qm 'fix: absorb MARKER_C, no version bump in this commit'

# --- rel: the release that CARRIES MARKER_C. VERSION -> 0.102.0, nothing else changes ---
# Deliberately NOT the tip. If it were, "the release containing the fix" and "VERSION at theirs"
# would be the same string and the arm could not tell a correct forward walk from the old
# fall-back-to-theirs behaviour.
printf '0.102.0\n' > "$DIST/VERSION"
git -C "$DIST" add -A
git -C "$DIST" commit -qm 'release: v0.102.0'

# --- theirs: an unrelated change, VERSION moves on to 0.103.0 ---
printf '#!/bin/sh\necho thing\necho more\n' > "$DIST/core/skills/ai-dlc/validate-thing.sh"
# route.md at theirs: the bare-backtick prose is GONE (the fix the escaped receipt should have
# closed on), the backslashes on line 3 are gone (the shell-printf fix), the version line stays.
printf '# route\nStep 0a trims the snapshot itself.\n_base_ %%s\nversion: 9.9.9\n' > "$RT"
printf '# notes\nfixed at theirs\n' > "$RN"
printf '0.103.0\n' > "$DIST/VERSION"
git -C "$DIST" add -A
git -C "$DIST" commit -qm theirs
THEIRS="$(git -C "$DIST" rev-parse HEAD)"

# --- past-theirs: THE CHECKOUT IS NOT THE REF BEING PULLED -------------------------------------
#
# `$DIST` is the distribution WORKING TREE, checked out wherever the operator left it, and it is
# under no obligation to sit at `$THEIRS`. Until this commit existed the seed's dist HEAD WAS
# theirs, so a receipt reading `$DIST/VERSION` as a filesystem path and one reading it through
# `git -C "$DIST" show "${THEIRS}:VERSION"` agreed on every run and the whole class was invisible
# to this fixture. Measured on the reference consumer pulling 0.557.0 -> 0.564.0 with its
# distribution checkout three commits past theirs: two `sh` receipts read the checkout, both
# flipped STILL-LIVE -> CLOSE-CANDIDATE, and CLOSE is the verdict this tool's own header names as
# the direction that loses information permanently.
#
# ONE COMMIT PAST, NOT A DETACHED ONE: the defect is that HEAD is a DIFFERENT TREE from theirs,
# and one commit expresses that as fully as ten. VERSION moves to 0.104.0 so a path read and a
# rev-spec read return DIFFERENT STRINGS -- if they returned the same string the arms below could
# not tell a fixed engine from a broken one. PAST_MARKER is the second observable, so an arm is
# not forced to key on a version number that other arms already read for a different reason.
printf '0.104.0\n' > "$DIST/VERSION"
printf 'PAST_THEIRS_MARKER only the checkout carries this\n' > "$DIST/core/skills/ai-dlc/past-theirs.md"
git -C "$DIST" add -A
git -C "$DIST" commit -qm 'past-theirs: the checkout moves on, THEIRS stays where it was'
PAST="$(git -C "$DIST" rev-parse HEAD)"
# ASSERTED, NOT ASSUMED. A seed whose HEAD silently equals THEIRS again -- a later edit moving
# this block, a `git checkout` added above -- would make every DIST-as-path arm below pass for
# the wrong reason, and a fixture that cannot express its defect proves nothing.
[ "$PAST" != "$THEIRS" ] || { echo 'seed: dist HEAD equals THEIRS, so no arm can see a $DIST path read' >&2; exit 1; }
[ "$(cat "$DIST/VERSION")" = "0.104.0" ] || { echo 'seed: the checkout does not read 0.104.0' >&2; exit 1; }
[ "$(git -C "$DIST" show "${THEIRS}:VERSION")" = "0.103.0" ] || { echo 'seed: VERSION at THEIRS is not 0.103.0' >&2; exit 1; }

# --- consumer ledger ---
LED="$CONS/_bmad-output/ai-dlc-update/push-candidate-ledger.md"
mkdir -p "$(dirname "$LED")"
cat > "$LED" <<'LEDGER'
# AI/DLC Push-Candidate Ledger

## Open — filed for the fixture

- **Entry A still lacked upstream.** A generalizable improvement core does not carry.
  <br>Some prose. More prose describing the receipt.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **Entry B was live, now absorbed.** Another improvement, since taken upstream.
  <br>Receipt prose here.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

- **Entry V was absorbed one commit BEFORE its release.** The forward-walk case: `MARKER_C`
  arrived while VERSION still read 0.101.0 and shipped in 0.102.0, and theirs is 0.103.0 — so
  the correct answer, the blob-at-the-commit answer and the tip answer are three different
  strings.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_C"

- **Entry C already closed.** This one was adopted last pull.
  <br>ADOPTED UPSTREAM (v0.99.0, verified 2026-07-19). Closed.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

- **Entry D has no verify line.** A legacy prose entry, hand-review as today.
  <br>No machine-runnable receipt and a prose label, not an entry id, so the closer emits no row
  for it: a receipt-less entry reaches only the naming query, and only when it is id-keyed.

- **PC-FIXTURE-ENTRY-E-DECLARES-MANUAL — Entry E declares manual.** No mechanical predicate
  exists for this claim.
  <br>Hand-review is the DECLARATION, not a malformed line — it must not share a verdict
  with a typo.
  <br>ID-KEYED, AND THAT IS THIS SEED'S SECOND SUBJECT. Its FIRST is the verb: a declaration
  must not share a verdict with a typo. It was prose-titled, which made it indistinguishable
  from the narrative-record seeds below, and a fix that routes a non-id `manual` elsewhere
  would have moved this arm as collateral rather than being caught by it. The two properties
  are now separable: this one varies the VERB under a stable id, those vary the LABEL under a
  stable verb.
  verify: manual

- **PC-FIXTURE-ENTRY-F-MANUAL-BACKTICK — Entry F declares manual with a stray backtick.**
  Prose formatting leaked into the verb.
  <br>A formatting slip must not change the verdict.
  verify: manual`

- **Entry G is Entry B filed in the consumer's install namespace.** Same claim, same
  substring; only the path layout differs (`core/.claude/skills/…` instead of
  `core/skills/…`). It MUST classify identically to Entry B — a closer that cannot resolve
  the path never compares the substring and silently reports nothing about the claim.
  verify: theirs_lacks core/.claude/skills/ai-dlc/SKILL.md "MARKER_B"

- **PC-S901-SHORT-ID-UNIQUE-PREFIX** — upstream cites the short id, and this ledger carries one
  open entry under it. It is STILL not attributed: the bare prefix gets one unattributed AMBIGUOUS
  row, because a count of one is a fact about what this ledger still holds, not about what the
  commit meant. The full slug appears NOWHERE in the distribution's history, which is the normal
  case and is what the slug-only join was blind to.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **PC-S902-SHARED-PREFIX-FIRST** — upstream cites `PC-S902`, and TWO entries here carry it.
  Attributing the commit to either would tell the operator to close one upstream never touched.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **PC-S902-SHARED-PREFIX-SECOND** — the other half of the ambiguous pair. Exactly ONE
  `NAMED-UPSTREAM-AMBIGUOUS` row may be emitted across both, keyed on the prefix rather than on
  either entry: the same fact repeated per entry is a report an operator scrolls past.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **PC-S903-NEVER-CITED-AT-ALL** — the control for both arms. Id-shaped, unique prefix, and
  upstream names neither its slug nor `PC-S903`. It must stay silent, or the prefix arm is
  matching on shape rather than on evidence.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

<!-- id-class block: the run.sh unit lr_unit_id_class cuts its small ledger between these markers -->
- **PC-S810-3.2-DOTTED_SLUG-NAMED** — an id carrying `.` and `_`, named by its full slug in a core
  commit. The shared id rule admits it, so it must read NAMED-UPSTREAM like any dash-only id.
  verify: theirs_lacks core/scripts/s810-subject.sh "MARKER_A"

- **PC-S812-DASH-ONLY-CONTROL** — named by the SAME commit as the two dotted ids, the control: a
  dash-only id every engine has named.
  verify: theirs_lacks core/scripts/s812-subject.sh "MARKER_A"

- **PC-S802-1.1-FIRST_DOTTED** — shares `PC-S802` with the entry below, and upstream cites only the
  prefix. Both carriers are dotted, so the AMBIGUOUS row exists only if the guard admits them.
  verify: theirs_lacks core/scripts/s802-subject.sh "MARKER_A"

- **PC-S802-2.0-SECOND_DOTTED** — the other half of the dotted pair.
  verify: theirs_lacks core/scripts/s802-subject.sh "MARKER_A"

- **PC-S816-5.2-DOTTED_CITED** — cited ONLY on a `Not-discharged:` line, dotted. It must read
  NAMED-UPSTREAM-CITED-ONLY, never the plain kind.
  verify: theirs_lacks core/scripts/s816-other.sh "MARKER_A"

- **PC-S813-UNDERSCORE-BOUNDARY** — upstream mentions only `PC-S813_…`, a longer id. `_` extends an
  id, so the prefix is not cited and no naming row may appear.
  verify: theirs_lacks core/scripts/s813-other.sh "MARKER_A"

- **PC-S814-DOT-BOUNDARY** — upstream mentions only `PC-S814.3-…`, a longer id. A `.` followed by an
  id byte extends the id, so no naming row may appear.
  verify: theirs_lacks core/scripts/s814-other.sh "MARKER_A"

- **PC-S817-SHARED-FIRST** — shares `PC-S817` with the entry below; upstream mentions only
  `PC-S817_…`, so no AMBIGUOUS row may appear.
  verify: theirs_lacks core/scripts/s817-other.sh "MARKER_A"

- **PC-S817-SHARED-SECOND** — the other half of that pair.
  verify: theirs_lacks core/scripts/s817-other.sh "MARKER_A"

- **PC-S815-FULL-STOP-PREFIX** — upstream cites `PC-S815.` at the end of a sentence. A full stop
  followed by a space is punctuation, so the prefix IS cited and the row is NAMED-UPSTREAM-AMBIGUOUS
  PC-S815.
  verify: theirs_lacks core/scripts/s815-subject.sh "MARKER_A"

- **`validate-fixture-gates.sh`** — a RECEIPTED prose label: lowercase, a dash and a dot, and a
  pre-base commit names it verbatim. It is not an entry id, so no naming row may appear.
  verify: theirs_lacks core/scripts/validate-fixture-gates.sh "MARKER_A"

## PC-S811-4.1_HEADING-FORM — a heading id in the shared class, with an em-dash subtitle

The reference consumer's real instance is this shape. Named by the same commit as PC-S810's slug.

verify: theirs_lacks core/scripts/s811-subject.sh "MARKER_A"
<!-- end id-class block -->

<!-- Each PC-S904..S906 and PC-S950..S959 entry anchors its receipt on a file its OWN naming commit
(or, for S954, its release span) touches. A naming set that reaches code and changes none of the
entry's receipt paths reads NAMED-UPSTREAM-OFF-SUBJECT, so a receipt left on SKILL.md moves the
plain-kind rows to that kind -- and the docs-only and cited-only entries too, for any engine
that lifts them back to the plain kind.
The subject test reads the RESIDUE after the citation filter, so S958 anchors on the docs file its
residue (the ordinary docs mention) touches, not on the core file its filtered-out form commit
touches. Every substring stays MARKER_A, which none of those files carries, so each STILL-LIVE
verdict is unchanged. The two PC-S953 entries keep SKILL.md: their row is the per-prefix AMBIGUOUS one, which
the subject predicate does not read. -->


- **PC-S904-ABSORBED-IN-THE-MIDDLE-COMMIT** — THREE commits name this id and the one that
  absorbed it is the MIDDLE. Its two ends are a docs handoff and a withdrawal, so the pair the
  two-ends form advertised is exactly the pair that did not land the fix.
  verify: theirs_lacks core/scripts/s904-subject.sh "MARKER_A"

- **PC-S905-ONE-NAMING-COMMIT-ONLY** — one naming commit, so there is no list to get wrong. The
  single-commit branch has to stay unchanged, or the fix rewrites every row it was not about.
  verify: theirs_lacks core/scripts/s905-subject.sh "MARKER_A"

- **PC-S906-TWO-NAMING-COMMITS-NOTHING-HIDDEN** — TWO naming commits, so the two ends ARE the
  whole set and nothing is hidden. The near-miss for the entry three above, deliberately in the
  same ledger and carrying the same receipt: both emit a STILL-LIVE and a NAMED-UPSTREAM row,
  both take the `n > 1` branch, and only the SHA SET tells them apart.
  verify: theirs_lacks core/scripts/s906-subject.sh "MARKER_A"

- **PC-S950-DOCS-ONLY-NAMING** — named by ONE `docs(plan):` commit that changes nothing under
  `core/` or `templates/`. It must read NAMED-UPSTREAM-DOCS-ONLY and never NAMED-UPSTREAM.
  verify: theirs_lacks docs/s950-plan.md "MARKER_A"

- **PC-S951-TEMPLATES-ONLY-NAMING** — named by ONE commit that changes only `templates/`, which a
  consumer installs. It must stay NAMED-UPSTREAM.
  verify: theirs_lacks templates/s951.md.template "MARKER_A"

- **PC-S952-MERGE-NAMING** — named by a MERGE whose side branch changes `core/`. It must stay
  NAMED-UPSTREAM.
  verify: theirs_lacks core/scripts/s952-subject.sh "MARKER_A"

- **PC-S954-RELEASE-COMMIT-NAMING** — named ONLY by a release commit that changes `VERSION` and
  `CHANGELOG.md`; its parent carries the `core/` fix and names nothing. It must read
  NAMED-UPSTREAM, never NAMED-UPSTREAM-DOCS-ONLY.
  verify: theirs_lacks core/scripts/s954-subject.sh "MARKER_A"

- **PC-S955-FORM-ONLY-CITATION** — named ONLY on a `Not-discharged:` line of a core commit. It
  must read NAMED-UPSTREAM-CITED-ONLY.
  verify: theirs_lacks core/scripts/s955-other.sh "MARKER_A"

- **PC-S956-BOTH-FORMS-CITATION** — named in a core commit's subject AND on its form line. It must
  stay NAMED-UPSTREAM.
  verify: theirs_lacks core/scripts/s956-subject.sh "MARKER_A"

- **PC-S957-ORDINARY-X** — discharged in the subject of a commit whose form line cites another id.
  It must stay NAMED-UPSTREAM.
  verify: theirs_lacks core/scripts/s957-subject.sh "MARKER_A"

- **PC-S957-FORM-Y** — cited only on that commit's form line. It must read
  NAMED-UPSTREAM-CITED-ONLY.
  verify: theirs_lacks core/scripts/s957-subject.sh "MARKER_A"

- **PC-S958-FORM-CORE-ORDINARY-DOCS** — cited on a core commit's form line and named ordinarily by
  a docs commit. It must read NAMED-UPSTREAM-DOCS-ONLY.
  verify: theirs_lacks docs/s958-plan.md "MARKER_A"

- **PC-S959-INLINE-FORM-CITATION** — the form appears mid-line, not at column 0. It must stay
  NAMED-UPSTREAM.
  verify: theirs_lacks core/scripts/s959-other.sh "MARKER_A"

- **PC-S953-SHARED-DOCS-FIRST** — shares `PC-S953` with the entry below; the one citing commit is
  docs-only.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **PC-S953-SHARED-DOCS-SECOND** — the other half of the pair.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

## PC-S975-PAREN-DASH-HEADING (filed for the fixture; renamed from an older id — see the note below)
Receipt-less heading entry whose first em dash sits inside the parenthetical.

## PC-S976-ONE-NAMED-IN-FULL
Receipt-less heading entry named by its full slug.

## PC-S976-TWO-NOT-NAMED
Receipt-less heading entry named by nothing but the bare prefix.

## PC-S977-ACCEPTED-NOT-NAMED
Receipt-less heading entry, id-shaped, named by nothing but the bare prefix.

## PC-S977-REFUSED prose title
Receipt-less heading entry whose label label_entry_id refuses.

- **Entry H names an ambiguous basename.** Two files at theirs are called
  `validate-thing.sh`, so the fallback has no unique answer and must refuse to guess.
  verify: theirs_lacks core/scripts/ai-dlc/validate-thing.sh "MARKER_B"

- **Entry I names a basename that exists nowhere at theirs.** Nothing to fall back to.
  verify: theirs_has core/scripts/ai-dlc/no-such-file.sh "MARKER_B"

- **Entry J has an inverted verb.** MARKER_A names the FIX the entry wants, so the author
  reached for `theirs_has` when the claim needs `theirs_lacks`.
  <br>MARKER_A is absent at base AND at theirs, so this predicate could never have reported
  STILL-LIVE — it was born closed and no upstream change produced the verdict.
  verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"

- **Entry K is the same vacuity in the other direction.** `rule one` is present at base AND
  at theirs, so `theirs_lacks` could never have reported STILL-LIVE either.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "rule one"

- **Entry L names TWO substrings.** Both are absent at theirs, so the entry is genuinely
  still live — but only if each is matched separately.
  <br>Joined into one literal (quotes and all) it matches nothing, which reports
  "still lacks" for the right verdict by accident.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A" "MARKER_C"

- **Entry M names two substrings that theirs BOTH carries.** `rule one` and `MARKER_B` are
  each present at theirs, so upstream holds everything the entry asked for.
  <br>This is the case the joined literal gets WRONG: it matches nothing, reports
  "still lacks", and the entry stays open forever against an upstream that already has it.
  Base carries `rule one` but NOT `MARKER_B`, so the close is real, not vacuous.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "rule one" "MARKER_B"

- **Entry ONLY-IN-TICKS** the mention sits inside an inline code span and nothing else does.
  A body explaining the convention has to quote it, and the ledger is full of bodies that do.
  This entry declares `verify: manual` only in that span, so it declares no receipt at all and
  must emit NO row of any kind — exactly like Entry D.

- **Entry ROW-ANCHORED-PLUS-MENTION** carries a real line-anchored receipt AND a bare mid-line
  mention of the token in a summary line.
  <br>status: live · merge: standalone · verify: manual — a summary line an operator writes at
  the top of a long entry, and it is not a second receipt.
  <br>The anchored receipt below RAN, so this entry is not silent and the mid-line report must
  stay quiet on it. Reporting it would tell the operator to move a receipt that already works.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **Entry ORPHAN-RECEIPT-MIDLINE** is THE SUBJECT, seeded in the shape the real producer wrote
  it: a body paragraph whose author reached the end of a sentence and appended the receipt to
  it rather than opening a line.
  <br>A session resuming from that snapshot reads a fully-shipped sprint as pending work. verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"
  <br>The anchored grammar cannot see that line, so the receipt was never run and this entry
  emits no verdict — byte-identical to an entry that declares no receipt.

- **Entry ZAPPED-CLOSED-MIDLINE — ADOPTED UPSTREAM (v0.99.0, verified for the fixture)** the
  close annotation sits on the ENTRY LINE, which is where the fork-retirement records carry it.
  <br>Its body then carries the same mid-line shape as the subject above. A closed entry is
  skipped by the classifier by design, so a receipt it never runs costs nothing. Prose here, and then verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"
  <br>THE ENTRY-LINE CLOSE RULE IS THE ONE THAT DECIDES THIS ONE. The body rule is anchored at
  the line start and a boundary line begins `- **`, so the body rule is INERT here.

- **Entry WALLED-BY-BODY-ANNOTATION** is the other half of the close conjunct, and it needs its
  own entry because the two close predicates are different rules with different anchors.
  <br>**ADOPTED UPSTREAM (v0.99.0, verified for the fixture).** Upstream took it.
  <br>Prose that ends in the same mid-line shape, and it must stay quiet. verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"

- **Entry PENNED-IN-A-FENCE** carries its only mid-line mention inside a fenced block, where it
  is recorded OUTPUT rather than a directive. The consumer archive carries worked examples of
  exactly this shape — a transcript of the tool being driven, quoted back into the ledger.

  ```
  $ printf 'prose then verify: theirs_has core/VERSION "0"' > "$t"; reverify "$t"
  NEEDS-REVIEW	PC-CTRL	mid-line receipt: …
  ```

  Nothing above is a receipt, so this entry must emit no row.

- **Entry QUOTED-IN-A-BLOCKQUOTE** quotes somebody else's receipt inside a blockquote, which is
  how a defect report against another entry is written.

  > verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"

  A quotation is not a directive and must stay silent, or the report tells the operator to move
  a receipt that was never one.

- **Entry NOTED-IN-AN-HTML-COMMENT** carries a commented-out receipt, which the rendered
  document does not even show. <!-- verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A" -->
  <br>Same ruling as the blockquote above: silent.

- **Entry TWO-MIDLINE-RECEIPTS** carries the offending shape TWICE, and the finding is one fact
  about the entry rather than one per line.
  <br>The first offending body line, and it is the one the row must name. verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_A"
  <br>A second one further down, which must NOT produce a second row. verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

---

- **Entry SH-MOVED runs an `sh` receipt whose subject no longer exists.** A RENAMED subject
  exits 127 (command not found), which the `sh` verb read as "no longer reproduces" and
  closed. That is an absorption that never happened, and closing is the direction that
  loses information permanently — measured on a reference consumer where ONE relocation
  commit flipped five entries to CLOSE-CANDIDATE in a single run, every one still
  reproducing at its new path.
  <br>The `theirs_*` verbs have always emitted NEEDS-REVIEW for an unresolvable path; `sh`
  is the verb that runs arbitrary commands, where paths are most volatile, and it was the
  one without the guard.
  verify: sh bash /nonexistent/path/that/was/renamed.sh

---

- **Entry SH-REAL runs an `sh` receipt that genuinely stops reproducing.** The OVER-FIRE
  CONTROL for the entry above: a plain non-zero exit that is NOT 126/127 must still close,
  or the guard would pin every `sh` entry open forever and be worse than the defect.
  verify: sh test -e /nonexistent-so-this-exits-1

---

- **Entry SH-SUBJECT-GONE runs an `sh` receipt whose subject MOVED, inside an `&&` chain.**
  The chain short-circuits on the missing file and the whole receipt exits 1 — the same status
  a genuine fix produces, which is why the 126/127 guard above cannot see this one. Measured on
  the reference consumer: an artifact-path migration moved one subject and the entry proposed
  closing a defect that still reproduced at its new path.
  verify: sh test -e "$CONSUMER/docs/retro/sprint-249.md" && grep -q x "$CONSUMER/docs/retro/sprint-249.md"

---

- **Entry SH-DIST-PATH runs an `sh` receipt naming a DISTRIBUTION path in a rev-spec.** The
  receipt reads a file out of the distribution at theirs; it names nothing on the consumer's own
  disk. `receipt_absent_subjects` must not see a consumer path inside it. It used to: an
  unanchored regex found `scripts/validate-x.sh` INSIDE `core/scripts/validate-x.sh`, that
  spelling exists on no consumer (the installed one is `scripts/ai-dlc/<x>`), and a working
  receipt was reported unresolved with an instruction to re-anchor it. SH-SUBJECT-GONE above is
  the paired control: a genuinely absent CONSUMER path in the same position must still be flagged,
  or this arm is satisfied by an extractor that sees nothing at all.
  verify: sh git -C "$DIST" show "$THEIRS:core/scripts/validate-artifact-derivations.sh" >/dev/null 2>&1; exit 1

---

- **Entry SH-DIST-BARE-CORE names a distribution path OUTSIDE a rev-spec.** `core/scripts/<x>` here
  is a `git diff` pathspec, so no rev-spec strip can remove it: only the whitelist's
  first-character test keeps it out. SH-DIST-PATH above lost that role once rev-specs were
  stripped whole, which is why the prefix-anchoring arm reads this entry.
  verify: sh git -C "$DIST" diff --quiet "$BASE" "$THEIRS" -- core/scripts/validate-artifact-derivations.sh; exit 1

---

- **Entry SH-REVPATH-DOCS reads a distribution `docs/` path at a ref.** `docs/` IS a consumer
  prefix, so splitting the rev-spec at its colon left a token the whitelist admits, and a working
  receipt read as naming a missing consumer subject. Every spelling of the ref is here: unbraced,
  braced, a closing quote before the colon, a sha, and `HEAD~1`.
  verify: sh git -C "$DIST" show "$THEIRS:docs/zz-dist-only-a.md" >/dev/null 2>&1; git -C "$DIST" show "${THEIRS}:docs/zz-dist-only-b.md" >/dev/null 2>&1; git -C "$DIST" show "$THEIRS":docs/zz-dist-only-c.md >/dev/null 2>&1; git -C "$DIST" show 0123abcd:.claude/zz-dist-only-d.md >/dev/null 2>&1; git -C "$DIST" show HEAD~1:_bmad-output/zz-dist-only-e.md >/dev/null 2>&1; exit 1

---

- **Entry SH-GITHOOK-GONE names an absent subject under `.git/`, which no consumer top-level
  home covers.** `git clone` does not carry `.git/hooks/`, so a hook path is the subject a fresh
  checkout most often lacks — and it matched none of the four prefixes the whitelist carried, so
  the guard SKIPPED it and the receipt's non-zero exit for the ABSENCE read as a fix. Measured on
  the reference consumer: the 0.471.0→0.479.0 rehearsal recorded 2 CLOSE-CANDIDATE where the live
  run correctly reported 1, and the extra one was exactly this shape. SH-SUBJECT-GONE is the
  paired control on a home the whitelist already had; SH-DIST-PATH and the two entries below are
  the over-fire controls that must NOT move with it.
  verify: sh test -e "$CONSUMER/.git/hooks/pre-push" && grep -q sentinel "$CONSUMER/.git/hooks/pre-push"

---

- **Entry SH-GIT-BARE-TOKEN names the BARE token `.git` and nothing under it.** `.git` is a
  DIRECTORY that `-e` passes on any real consumer, so admitting it would put a token nobody wrote
  into the accusing population; here the seeded consumer is not a repository, so the bare token is
  ABSENT and a whitelist spelled `.git*` instead of `.git/?*` would flag it. That is what makes
  this a discriminating input rather than a restatement of the entry above. Exit 1 with every
  token it names outside the whitelist -> CLOSE-CANDIDATE.
  verify: sh [ -n ".git" ] && false

---

- **Entry SH-GLOB-BARE-EXT writes a GLOB, and the tokenizer strips the `*` before any guard sees
  it.** `receipt_path_tokens` splits on every character a path cannot contain, and `*` is one of
  them — so `core/hooks/*.sh` yields the bare token `.sh`, which carries no `*`, `?` or `$` for
  the glob guard to refuse. A whitelist arm admitting any bare root dotfile therefore admits
  `.sh`, finds it absent, and turns EVERY `*.ext` in every receipt into a spurious NEEDS-REVIEW —
  which SUPPRESSES A REAL CLOSE, the opposite failure and the one with volume behind it. The
  receipt exits non-zero naming no consumer subject, so it must read CLOSE-CANDIDATE.
  verify: sh for f in core/hooks/*.sh; do :; done; false

---

- **Entry SH-THEIRS-TREE reads the distribution AT THEIRS through `$THEIRS_TREE`.** The
  materialized tree carries VERSION 0.103.0 (theirs) while the distribution CHECKOUT this seed
  builds sits one commit past it at 0.104.0. Exit 0 -> STILL-LIVE, and it can only be 0 if the
  engine handed the receipt a tree at theirs rather than the checkout; bound to `$DIST` instead,
  the same receipt reads 0.104.0 and the entry flips to CLOSE-CANDIDATE. That flip is the whole
  defect: a close on a ref the pull is not pulling, in the direction this tool's header names as
  permanent.
  <br>THE `exit 127` GUARD IS PART OF THE RECEIPT, not decoration. Re-verify runs on the engine
  the consumer LAST INSTALLED, and for one pull after this value ships that engine does not
  export it — unguarded, `$THEIRS_TREE/VERSION` reads `/VERSION`, exits non-zero, and the OLD
  engine scores that as CLOSE-CANDIDATE. 127 is the status every shipped engine already turns
  into NEEDS-REVIEW. The BASE-ENGINE arm in run.sh drives exactly that pair.
  verify: sh [ -n "${THEIRS_TREE:-}" ] || exit 127; [ "$(cat "$THEIRS_TREE/VERSION")" = "0.103.0" ]

---

- **Entry SH-THEIRS-TREE-BRACED is the same read in the BRACED spelling.** `${THEIRS}` requires a
  `}` right after `THEIRS`, so `${THEIRS_TREE}` does NOT match the rc=0 partition's `$THEIRS`
  alternations while the UNBRACED `$THEIRS_TREE` matches one of them by accident, being a prefix.
  Without its own alternation this receipt falls into the consumer-only partition and is accused
  of being unfalsifiable while it is reading upstream at theirs. The unbraced entry above is the
  near-miss that cannot see it.
  verify: sh [ -n "${THEIRS_TREE:-}" ] || exit 127; [ "$(cat "${THEIRS_TREE}/VERSION")" = "0.103.0" ]

---

- **Entry SH-THEIRS-TREE-BRACED-SUBJECT is the braced read that ALSO names a consumer
  path-shaped subject upstream ships.** The entry above diverges from the tip only in its
  DETAIL, because a receipt naming no path-shaped subject reaches STILL-LIVE down either
  partition. This one names `scripts/ai-dlc/validate-thing.sh`, which `map_consumer()` derives
  from `core/scripts/validate-thing.sh` — a file this seed's dist ships at theirs — so under a
  partition missing the `${THEIRS_TREE}` alternations it falls through to the falsifiability
  branch, finds an upstream-shipped subject, and reads NEEDS-REVIEW "unfalsifiable predicate".
  A STATUS divergence, which is the observable an arm keyed on status can see and the
  detail-only pair above cannot.
  verify: sh [ -n "${THEIRS_TREE:-}" ] || exit 127; [ "$(cat "${THEIRS_TREE}/VERSION")" = "0.103.0" ] && [ ! -e scripts/ai-dlc/validate-thing.sh ]

---

- **Entry SH-THEIRS-TREE-PATH names DISTRIBUTION paths beneath `$THEIRS_TREE`.** The
  `SH-DIST-PATH` pairing one spelling along: `receipt_absent_subjects` must not read
  `$THEIRS_TREE/docs/<x>` or `$THEIRS_TREE/scripts/<x>` as consumer subjects that do not exist.
  The `docs/` and `scripts/` forms are seeded deliberately and `core/` is not the only one,
  because those two ARE consumer top-level homes and are exactly what the whitelist would claim.
  It exits non-zero on a path absent at theirs, which is a legitimate close, and a consumer-path
  reader would downgrade it to NEEDS-REVIEW instead. SH-SUBJECT-GONE is the paired control: a
  genuinely absent CONSUMER path in the same position must still be flagged.
  verify: sh [ -n "${THEIRS_TREE:-}" ] || exit 127; test -e "$THEIRS_TREE/docs/no-such-doc.md" || test -e "$THEIRS_TREE/scripts/no-such-script.sh"

---

- **Entry SH-THEIRS-TREE-LEAK records where the temp tree lived, so the fixture can assert it is
  gone.** The materializer removes its tree on EXIT, and a leak is invisible from the row set:
  the run reports identically whether the directory survives or not, and under a twelve-wide
  fixture pool a leak per invocation fills the temp filesystem silently. This receipt writes the
  path to a file the consumer root already owns and exits 0.
  verify: sh [ -n "${THEIRS_TREE:-}" ] || exit 127; printf '%s\n' "$THEIRS_TREE" > "$CONSUMER/theirs-tree-path.txt"; test -d "$THEIRS_TREE"

---

- **Entry SH-DIST-AS-PATH reads `$DIST` as a filesystem path — the SLASH shape.** THE RECEIPT IS
  WRITTEN AS AN HONEST TEST OF THEIRS: it asks whether the distribution reads 0.103.0, which is
  the version AT theirs. `$DIST` is the CHECKOUT, at 0.104.0 here, so the comparison fails, the
  entry exits 1 and reads CLOSE-CANDIDATE — a confident close, naming theirs, taken against a ref
  the pull is not pulling. That is the measured consumer failure verbatim, and the arm asserts it
  as the BASE reading so the refusal at tip is shown to discriminate rather than to be the only
  behaviour this fixture has ever seen.
  verify: sh [ "$(cat "$DIST/VERSION")" = "0.103.0" ]

---

- **Entry SH-DIST-AS-ENV reads `$DIST` with NO SLASH after it — the shape the consumer wrote.**
  Both live offenders on the reference consumer were `AI_DLC_PROJECT_ROOT="$DIST" bash "$W/v.sh"`,
  where `$DIST` is followed by a quote and never by a `/`. A refusal keyed on `$DIST/` misses
  every one of them while passing the entry above, which is why both shapes are seeded and why
  they are separate entries rather than two arms of one receipt. Same false close at base.
  verify: sh AI_DLC_PROJECT_ROOT="$DIST" bash -c '[ "$(cat "$AI_DLC_PROJECT_ROOT/VERSION")" = "0.103.0" ]'

---

- **Entry SH-DIST-AS-PATH-ZERO reads `$DIST` as a path and EXITS 0 at the checkout.** The two
  entries above exit 1, so a refusal sited AFTER the run would leave a CLOSE-CANDIDATE behind and
  be caught by its verdict. This one leaves a STILL-LIVE behind instead, which is the residue
  that reads as healthy. Both directions are seeded because a refusal that fails to WITHHOLD is
  invisible from whichever side the fixture happens not to carry.
  verify: sh [ "$(cat "$DIST/VERSION")" = "0.104.0" ]

---

- **PC-S907-NAMED-UPSTREAM-SURVIVES-A-REFUSED-RECEIPT** — a refused receipt must still carry its
  `NAMED-UPSTREAM` row. That row is emitted above the verb dispatch and is a signal about the
  ENTRY, not about the receipt: it is the one signal a rewording cannot defeat, and a refusal
  that took it with it would silence the highest-value pair this tool prints — an entry upstream
  has named AND a receipt that cannot decide it. Its id is carried by exactly ONE seeded commit
  and by no other entry, so the row is derivable from history rather than from the receipt, while
  the receipt itself is a `$DIST` path read and must be refused.
  verify: sh [ "$(cat "$DIST/VERSION")" = "0.103.0" ]

---

- **Entry SH-DIST-REVSPEC hands `$DIST` to `git -C` and is BYTE-UNCHANGED by the refusal.** The
  over-fire control for the two entries above, and the reason the grammar strips the `git -C`
  form rather than flagging every mention of `$DIST`: 26 of the reference consumer's 28
  `$DIST`-naming receipts are written exactly this way, and a refusal that caught them all would
  file 26 healthy receipts as broken. Exit 0 -> STILL-LIVE, reading theirs (0.103.0) and not the
  checkout.
  verify: sh [ "$(git -C "$DIST" show "${THEIRS}:VERSION")" = "0.103.0" ]

---

- **Entry SH-DIST-REVSPEC-BRACED is the same control in the BRACED spelling.** `$DIST` is not a
  substring of `${DIST}`, so one strip pattern cannot cover the other, and the braced form is the
  one this distribution's own rev-path rule requires. A grammar that strips only the unbraced
  spelling refuses this receipt, which is a false positive on the form the rules mandate.
  verify: sh git -C "${DIST}" cat-file -e "${THEIRS}:core/skills/ai-dlc/SKILL.md"

---

- **Entry SH-DIST-CD-GIT reads theirs by `cd`ing to the repo first.** `cd "$DIST" && git show
  "${THEIRS}:…"` reads the same blob as `git -C "$DIST" show` and is equally correct; the
  reference consumer's ARCHIVE carries six receipts in this form, so a grammar exempting only the
  `git -C` spelling would accuse every one of them the moment a rotation brought one back. Exit 0
  -> STILL-LIVE, reading theirs and not the checkout.
  verify: sh cd "$DIST" && git show "${THEIRS}:VERSION" | grep -qx 0.103.0

---

- **Entry SH-DIST-CD-BARE `cd`s to `$DIST` and then reads the CHECKOUT relatively.** THE
  NEAR-MISS the entry above needs, ONE property apart: same `cd "$DIST"`, no `git` after it. The
  `cd` exemption REQUIRES the `git ` that follows, and without that requirement this receipt is
  acquitted by the exemption written for the one above — an exemption covering its own arm's
  subject.
  <br>IT NAMES `$DIST` EXACTLY ONCE, and that is what makes it a near-miss rather than a second
  offender. Written `cd "$DIST" …; cat "$DIST/VERSION"` it carries a SECOND `$DIST` that the
  refusal catches on its own merits, so a widened `cd` exemption would leave the
  verdict unmoved and the arm would pass without discriminating — measured, exactly that, on
  this battery's first cut. The read after the `cd` is therefore RELATIVE, which is also how the
  shape appears in the wild.
  verify: sh cd "$DIST" || exit 127; [ "$(cat VERSION)" = "0.103.0" ]

---

- **Entry SH-LIVE runs an `sh` receipt that still reproduces.** Exit 0. Pins the third
  outcome so the two above cannot both be satisfied by a verb that always reports one
  thing.
  verify: sh true

---

- **Entry SH-RELATIVE-SUBJECT names its subject the way the real ledger does: a BARE
  consumer-relative path.** Every other `sh` entry here writes an absolute path or interpolates
  `$CONSUMER`, and both resolve identically from any directory — so before this entry existed,
  no assertion in this fixture could see a receipt being evaluated at the CALLER's cwd instead
  of the consumer root. It reproduces (exit 0, STILL-LIVE) only when the receipt runs at the
  consumer root; from anywhere else `grep` exits 2 on a missing file and the entry reads as
  absorbed, which is the false close that direction produces.
  verify: sh grep -q MARKER_RELATIVE_SUBJECT .claude/skills/ai-dlc-update/reconcile/ledger-rotate.sh

---

- **Entry SH-CWD is a receipt whose own CLAIM is about absolute-path handling.** `$CONSUMER`
  is the only one of the four exported values a receipt can read as a path — `$DIST` goes to
  `git -C` and the two refs are shas — and callers routinely pass `.`, which is a valid
  consumer root. An entry about absolute-path handling is verified by a two-arm predicate in
  which the ABSOLUTE arm must behave differently from the relative one, so handing it a root
  in the wrong form inverts the `&&` chain and the entry reads CLOSE-CANDIDATE while it is
  still live. Measured on a reference consumer: 74 rows either way, ONE differing, and that
  one a FALSE CLOSE — the direction this tool's header names as the one that loses
  information permanently.
  <br>Exit 0 (STILL-LIVE) when the root arrives absolute, non-zero (a false close) when it
  arrives as `.`. This entry is what makes the relative-versus-absolute differential in
  run.sh able to fail at all.
  verify: sh case "$CONSUMER" in /*) exit 0 ;; *) exit 1 ;; esac

---

- **Entry TH-UNDECIDED anchors `theirs_has` on text that is present at BASE as well.** Nothing
  in `base..theirs` moved either side of this predicate, so its STILL-LIVE is a restatement of
  the previous run, not a new measurement. `rule two` is in SKILL.md at both refs.
  <br>This is the shape SKILL.md step 3f warns about and has no guard for — an anchor on text
  a fix would KEEP survives the fix, so the entry can never close. Measured on the reference
  consumer at 0.301.0: three of five hand-checked STILL-LIVE verdicts were false, every one of
  them this shape, and 24 of 24 `theirs_has` receipts there sit in this bucket.
  verify: theirs_has core/skills/ai-dlc/SKILL.md "rule two"

---

- **Entry TH-DECIDED is the CONTROL, and without it the tally counts everything.** Same verb,
  same file, also STILL-LIVE — but `MARKER_B` arrived at 0.101.0, INSIDE `base..theirs`, so this
  predicate demonstrably moved in range and its verdict IS a measurement this pull made. It must
  NOT be counted. A tally that cannot tell these two apart is a row-count wearing a finding's
  name.
  verify: theirs_has core/skills/ai-dlc/SKILL.md "MARKER_B"

---

## PC-FIXTURE-HEADING-ABSORBED — the heading entry shape (filed for the fixture)

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

Entries grow into this shape once the receipt outgrows a bullet. Identical directive to
Entry B, so it must classify identically — a parser that treats a heading as a pure
terminator drops it silently and reports nothing to close.

---

## PC-FIXTURE-HEADING-CLOSED — heading shape, already adopted

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

ADOPTED UPSTREAM (v0.101.0, verified for the fixture). Closed — must not be re-emitted.

---

## PC-FIXTURE-HEADING-NO-VERIFY — heading shape, no directive

Prose only. Must NOT inherit the directive of the heading entry above it: a heading opens
an entry, so it also ends the one before it.

---

- **PC-FIXTURE-BULLET-DASH — a bullet whose title is long enough past the em dash that the old
  seventy-character clip would have eaten the id itself and left prose behind**
  <br>The bullet arm never split on the em dash the way the heading arm did, so this entry's
  label used to be its whole prose title, clipped mid-sentence. It must label as the bare id.
  <br>verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

## PC-FIXTURE-HEADING-LONG-BEFORE-DASH (a parenthetical this long pushes the pre-dash text past seventy characters on its own) — the clip landed inside the parenthetical

A heading whose em dash comes AFTER a parenthetical: the split leaves more than seventy
characters, so the clip fired on text that was already correct and truncated it mid-word.
The label must be the complete pre-dash text.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-WITHDRAWN — the premise was false, so there is no defect to re-verify

**WITHDRAWN for the fixture.** The entry's load-bearing claim was wrong when written. Its
receipt would report STILL-LIVE forever, because no upstream change can make a defect that
never existed stop existing. A finished entry must not ask for a verdict on the next pull.

verify: manual

---

## PC-FIXTURE-PROSE-MENTIONS-THE-VOCABULARY — an OPEN entry that has to name the close markers

This entry is OPEN. Its body explains the convention, which means quoting it: close only once
the grep is non-zero, and annotate `ADOPTED UPSTREAM (vX.Y.Z, verified <date>)` then. It also
quotes the tool's own output, the way a defect report against the tool must:

> `theirs:$path now CONTAINS "$sub" — upstream absorbed this at $TV. … annotate 'ADOPTED UPSTREAM
> (v$TV, verified <date>)'`

and notes in passing that the sentinel was ADOPTED UPSTREAM in v0.135.0 as narrative prose.
None of that is an annotation. An unanchored close predicate read all three as one and deleted
this entry from the report — no row at all, which is worse than a wrong row.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-BOLD-ANNOTATION-WITH-A-PREFIX — a real close whose bold span opens with words

**BOTH ADOPTED UPSTREAM (verified for the fixture) — this section is now empty.** The marker is
not the first thing on the line, but the bold span that carries it is, which is what an
annotation looks like and a mention does not.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-WITHDRAWN (original text, retained for the record) — the copy a withdrawal supersedes

Retaining the original text of a withdrawn entry is the honest thing to do: the withdrawal is
only legible beside what it withdraws. But this copy carries no close marker of its own — the
withdrawal lives in the superseding entry's heading — so it re-reported forever, asking an
operator to adjudicate a defect that was already retracted as false.

verify: manual

---

## PC-FIXTURE-TWO-RECEIPTS — one entry, two line-leading receipts that DISAGREE

The strongest form of the last-match-wins defect: receipt one is genuinely still live (MARKER_A is
absent at theirs) and receipt two is a real close (MARKER_B was absorbed). A scalar `directive`
keeps only the LAST, so the entry reported CLOSE-CANDIDATE and the still-live half vanished with no
row at all — a close hiding a live claim, which is the direction that drains an open entry.

Both rows must appear, each tagged with its ordinal. An entry closes only when EVERY receipt closes,
and printing them all is what makes that enforceable by a human rather than assumed.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

---

## PC-FIXTURE-NAMED-BUT-RECEIPT-STUCK — upstream landed it; the receipt cannot ever say so

The pre-base commit NAMES this id, so upstream absorbed the entry. The receipt below is
anchored on MARKER_A, which is absent at base AND at theirs, so it reports STILL-LIVE on
every pull and will keep doing so after the absorption — the receipt is testing the wrong
token, and no amount of re-running it will reveal that.

Both rows must appear: STILL-LIVE from the receipt, NAMED-UPSTREAM from the history. The pair
IS the finding — one half says the entry is absorbed, the other says its receipt is wrong.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-NAMED-MANUAL — a manual entry upstream has already landed

`verify: manual` declares that no mechanical predicate exists, so HAND-REVIEW is correct and
permanent: the receipt can never close this entry, by design. The id in upstream's history is
therefore the ONLY mechanical signal available for this shape, which is the case that left five
entries reporting HAND-REVIEW two pulls after upstream absorbed them.

verify: manual

---

## A NON-ID `verify: manual` IS AN ENTRY-SHAPE DEFECT — four seeds, and the last two are the traps

The SUBJECT is a `manual` receipt declared under a label the shared id rule cannot spell. Its
harm is the JOIN: step 8 routes HAND-REVIEW to "adjudicate the entry body", the ENTRY column is
the key the operator greps back with, and a prose sentence does not survive this file's label
transform (truncate at the first em-dash, strip backticks). `emit-report.sh` drops HAND-REVIEW's
detail, so the unusable key is all that reaches the report.

FOUR SEEDS, TWO OFFENDERS AND TWO NEAR-MISSES, and the near-misses are what stop a fix from
narrowing the bullet grammar — the remedy `PC-S305-BARE-BOLD-ENTRY-IS-INVISIBLE-TO-EVERY-REVERIFY`
is filed against, and the one a trailing-space requirement already used to hide 43 of 63
bullet-form entries with.

- **A narrative closure record written as a bullet.** OFFENDER. The five items above were
  re-verified and closed; this line is a record of that pass, not a titled entry, and the
  receipt below it is authored FOR this record rather than inherited from a neighbour.
  verify: manual container record; names no upstream artifact and has no subject at theirs

- **`validate-fixture-prereq.sh` → RETIRED (no stock equivalent)** OFFENDER, SECOND SPELLING,
  and it is a different shape on purpose. Two properties separate it from the record above:
  it opens with an inline code span and an arrow rather than a capitalised sentence, and its
  bold span ends in NO SENTENCE PERIOD. Both matter, and the second one is the discriminating
  input rather than a stylistic variation — without it the corpus cannot tell this fix from one
  keyed on the surface form "a narrative record ends in a period", which convicts both offenders
  and every real entry whose title happens to end in one. Neither spelling is invented: both are
  lifted from the reference consumer's live ledger, where the arrow form is how every
  validator-fork retirement is written.
  verify: manual retirement record; upstream has never shipped this script

- **PC-FIXTURE-BARE-BOLD-MANUAL-STILL-SEEN**
  NEAR-MISS, AND THE MOST IMPORTANT SEED HERE: a bullet whose bold span closes IMMEDIATELY at
  end of line, carrying nothing else, with a `manual` receipt. It is a legitimate entry shape
  and must keep reporting HAND-REVIEW. A fix that narrows the bullet grammar to exclude prose
  kills this row, and a trailing-space requirement already hid 43 of 63 bullet-form entries
  here once.
  <br>THE COLUMN-ZERO FORM `**<id>**` WITH NO LIST MARKER IS DELIBERATELY NOT SEEDED HERE, and
  that is a measurement rather than an omission: the shape rule is `^- \*\*` or `^#{2,6}[ \t]`,
  so a column-zero bold span is not entry-shaped AT ALL and emits no row of any kind. That is
  the live defect `PC-S305-BARE-BOLD-ENTRY-IS-INVISIBLE-TO-EVERY-REVERIFY` names, it is a
  separate subject from this one, and seeding it here would assert an absence this fix neither
  causes nor repairs. Measured across four real corpora: 3 column-zero occurrences, all three
  invisible to every reverify today, against a control of 5 dash-bullet ids in the live ledger
  alone that are seen.
  verify: manual

- **PC-FIXTURE-DOTTED-0.242.0-AND-UNDER_SCORE-MANUAL — an id carrying `.` and `_`** — the
  SECOND near-miss, and it exists because the character class is where this has already been
  wrong. A `^[A-Z0-9-]+$` id rule excludes both characters and scored two real consumer entries
  as annotations; a fix that restates the id test locally instead of asking `ledger_entry_id()`
  will re-introduce exactly that, and this row is the only thing that would say so.
  verify: manual

---

## PC-FIXTURE-SWALLOWED-BY-ANNOTATION — an entry an annotation truncates

THE DEFECT. The entry-boundary rule opens a new entry on ANY line-leading `- **`, which is
correct for a ledger whose entries are bullets and is what makes an ANNOTATION in the same
shape indistinguishable from one. The lead-in below therefore ends THIS entry, and the
receipt after it is attributed to the annotation instead. This entry goes silent.

- **The derivation:** an annotation lead-in written the way an operator naturally writes one.
  Its bold span ends in a colon, which is what separates a lead-in from an entry title.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-COLON-CONTROL — a real entry whose receipt is NOT captured

THE CONTROL. Same section, same receipt shape, no annotation. It must report normally and must
NOT be named as swallowed, or the assertion above passes for a detector that flags every entry.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

- **`a-real-entry.sh` → a prose-titled entry that legitimately carries a receipt**

  THE SECOND CONTROL, and the measured false-positive class. A ledger may key an entry by prose
  rather than by an id — 49 of the reference consumer's 52 bullets do — and such an entry carries
  a receipt legitimately. An earlier predicate keyed on "receipt under a non-id label" and scored
  SEVEN rows there, SIX of them entries of exactly this shape. Its bold span does not end in a
  colon. It must stay SILENT.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-NO-COLON-SWALLOWED — the entry a NO-COLON annotation truncates

BL-013's SUBJECT, and the colon signal is structurally blind to it. This entry carries no
receipt of its own above the annotation and no close, so it emits NO row at all; the bullet
below opens a new entry and CAPTURES the receipt that was written for this one. The bold span
below ends in no colon, which is the only thing separating this from the case above it.

- **False CLOSE-CANDIDATE** this bold span ends in no colon at all, which is how an operator
  writes a lead-in when the next word is a noun rather than an explanation.

  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-RECEIPT-ABOVE-ANNOTATION — the BENIGN direction, which must stay SILENT

THE FALSE-NEGATIVE CONTROL, and it is deliberate. This entry's own receipt sits ABOVE the
annotation, so it still emits its row and NOTHING is lost. The harm the conjunction reports is
the LOSS of a row, never the presence of an annotation — an arm that fires here is watching
shape rather than damage.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **Second no-colon prose bullet** which captures a second copy of the same receipt

  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-CLOSED-BEFORE-PROSE — a CLOSED entry, and a REAL entry follows it

THE `!prev_id_closed` SUBJECT. A closed entry emits no row BY DESIGN — the classifier skips
it — so "the entry above emitted no row of its own" is satisfied by every single entry that
follows a close. Without that clause every real prose-titled entry in this position is
falsely reported, and this adjacency is ordinary in a pre-rotation ledger.

<br>**ADOPTED UPSTREAM (v0.099.0, verified 2026-01-01).** Upstream took it.

- **`legacy-entry.sh` → repoint the dormant-gate scan at the installed tree**

  A REAL entry in the older id-less format the reference consumer still carries, sitting
  directly below a closed one and carrying its own receipt legitimately.

  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-NO-ROW-ABOVE — emits no row of its own, so the conjunction's first half holds

THE CHARACTER-CLASS SUBJECT SITS BELOW THIS ONE. No receipt, no close: this entry emits
nothing, which is exactly the state the capture arm looks for. The bullet below is a REAL
entry whose id carries `_` and `.`, so the ONLY thing keeping it out of the report is the id
rule recognising those two characters.

- **PC-FIXTURE-ID_WITH.PUNCT-AT-0.242.0** — a real entry whose id carries an underscore and a dot

  `idshape()` used to require `^[A-Z0-9-]+$`, which admits neither. Measured on the reference
  consumer, `PC-S330-PREPUSH-LEAKS-GIT_DIR-INTO-EVERY-FIXTURE-SANDBOX` and
  `PC-S300-SEVEN-VALIDATORS-SHIPPED-NON-EXECUTABLE-AT-0.242.0` each failed it — one real entry
  in the live ledger and one in the archive, scored as annotations.

  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-UESCAPE-NEAR-MISS — a receipt substring that only LOOKS like a unicode escape

THE NEAR-MISS CONTROL for the detail-field escape arm in run.sh. The real producer echoes this
substring verbatim into the emitted detail, and it carries the three shapes ADJACENT to a unicode
escape without being one: the bare word u2026 with no backslash, a lone backslash before a
non-u character, and a backslash-u with only THREE hex digits. An arm keyed on a backslash alone,
on the token u2026, or on backslash-u without counting the digits, reports this entry and is wrong.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "NEARMISS-u2026-and-\x-and-\u202-END"

---

## PC-FIXTURE-FENCED-NON-ID-HEADING — a derived block whose recorded output carries `## <ts> -- EVENT` lines

THE SUBJECT OF PC-S308-LEDGER-REVERIFY-ENTRY-BOUNDARY-IGNORES-FENCED-HEADINGS. The consumer's
`pipeline-continuation-log.md` is a file of `## <timestamp> -- <event>` headings, so a derived
block that greps it records heading-shaped lines at column 0. A fence-blind boundary rule opened
a new entry on the first of them, labelled it with the timestamp, and attributed this entry's
receipt to that label — this entry then emitted no row under its own id, and the receipt was
reported under a label nobody could find.

```derived
$ grep '^## ' pipeline-continuation-log.md | head -2
## 2000-01-01T00:00:00Z -- FENCED-TS-EVENT-A
## 2000-01-01T00:00:01Z -- FENCED-TS-EVENT-B
```

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-TILDE-FENCE — a tilde fence at column 0

The tilde branch of the opener grammar had no subject on any real corpus: zero `~~~` lines on
the consumer's live ledger, its archive and both distribution backlog files. The heading inside
sits at column 0, because an indented heading is never entry-shaped and would prove nothing.

~~~
## 2000-01-01T00:00:03Z -- TILDE-TS-EVENT
~~~

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-INDENTED-FENCE — a fence indented two spaces, the consumer's second-commonest delimiter shape

The consumer's live ledger carries 10 two-space-indented delimiters against 51 at column 0, and
its archive 82 against 194. The rule tolerates indentation on the DELIMITER while still reading
the heading line unstripped, so a column-0 heading inside an indented fence is fenced.

  ```derived
## 2000-01-01T00:00:04Z -- INDENTED-TS-EVENT
  ```

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-INLINE-SPAN-LINE — a line that OPENS with an inline code span is not a fence
```derived``` is an inline span here, not a fence opener: its info string carries a backtick, which
CommonMark forbids. The reference consumer's live ledger carries exactly one such line, and a
naive "three backticks open a fence" rule read it as an opener, inverted parity for the rest of
the file, and hid six live ids. The prose-titled entry below is what that rule hides.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

- **`inline-span-control.sh` → a prose-titled entry right after an inline-span line**

  NOT id-keyed, deliberately: an id-keyed line survives any fence state by the reset rule, so
  only a prose-titled entry can show whether the inline-span line above opened a fence.

  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-QUOTING-ENTRY — an entry whose fence QUOTES an id-keyed entry heading

An id-keyed line inside a fence is the case the boundary rule cannot resolve: the fence is
either unterminated or is quoting a heading, and hiding an id-keyed entry is the worse
failure. So the rule opens an entry there anyway and reverify REPORTS it, under
ENTRY-SWALLOWED with the fence signal, naming this entry as the one truncated.

```
## PC-FIXTURE-QUOTED-INSIDE-FENCE — quoted, and it still opens an entry
```

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-AFTER-QUOTE — the entry after a quoted heading, and it must NOT be reported

THE STRAY-CLOSER CONTROL. The closing fence of the quotation above sits after the reset, so a
rule that read it as a new OPENER would place this whole entry inside a fence and report it as
fenced too — one quotation, two accusations. It must report STILL-LIVE and carry no
ENTRY-SWALLOWED row.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-QUOTING-TWICE — a fence that quotes TWO id-keyed headings

THE BATCH-50 ADVERSARIAL HAND'S CASE, AND THE STATED COST OF THE STRAY-CLOSER RULE. The first
quoted heading resets the fence and is reported; the second clears the stray flag, so the closer
below is read as a new opener and the entry after this one is reported as fenced too — one
false row beside a true one about the same fence. The alternative, letting the flag survive
entry-shaped lines, was measured on the reference consumer's archive: it turned two true resets
into nine. Nothing is HIDDEN in this shape; the receipt after the fence still reports.

```
## PC-FIXTURE-QUOTED-TWICE-A — the first quoted heading
## PC-FIXTURE-QUOTED-TWICE-B — the second, which clears the stray flag
```

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-AFTER-TWO-QUOTES — the entry after a two-quotation fence: reported, never hidden

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-UNTERMINATED-FENCE — a fence that never closes

The reference consumer's archive carries two of these, left by rotations that split entries
mid-fence — counted by driving the shipping rule and taking the openers that reach a reset or
the end of the file. Everything after this opener is inside the fence until an id-keyed boundary resets it.

```
this fence is never closed
## 2000-01-01T00:00:02Z -- FENCED-TS-EVENT-C

## PC-FIXTURE-AFTER-UNTERMINATED — id-keyed, so it opens an entry through the unterminated fence

A rule that let an unterminated fence swallow id-keyed lines would hide this entry and every
one after it — the 47-entry desync `scripts/backlog-rotate.sh` measured on the reference
consumer. It must report STILL-LIVE, and the reset is reported as ENTRY-SWALLOWED naming the
entry above.

verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-SH-TWO-LINE — an sh receipt written across two lines, cut inside its quote

The engine reads a receipt as ONE line, so this one arrives truncated at `"alpha` with the
quote still open. Evaluated, that fragment is a syntax error at exit 2, and the `*)` arm reads
exit 2 as "no longer reproduces" while every path the fragment names still exists — a
CLOSE-CANDIDATE on a receipt that never ran. It must be refused as NEEDS-REVIEW naming the
receipt MALFORMED. The second line below is prose to the parser and is what the author meant
as the rest of the command.

verify: sh grep -q "alpha
beta" VERSION

---

## PC-FIXTURE-SH-TRAILING-COMMENT — a valid one-line sh receipt that ends in a comment

The near-miss for the parse guard, and the subject of the wrapper's shape. This receipt parses
on its own and exits 0, so it must read STILL-LIVE. Wrapped as `{ … ; }` on one line the
comment swallows the closing brace and the WRAPPER is the syntax error — which, before the
guard, was a CLOSE-CANDIDATE too, and with a guard that parses the wrong string is a false
MALFORMED. The wrapper closes on its own line for this entry.

verify: sh true # exits 0, still reproduces

---

## PC-FIXTURE-SH-TRAILING-BACKSLASH — a two-line sh receipt joined by a trailing backslash

The canonical way to break a command across lines, and the shape a bare `bash -n` acquits: the
fragment `test -f VERSION \` parses clean and EXITS 0. Read by the consumer engine that exit
is STILL-LIVE and by the distribution engine it is a CLOSE — either way a verdict from half a
receipt. Under the two-line wrapper the closing brace becomes the continuation and the group
never closes, so this must be refused as MALFORMED.

verify: sh test -f VERSION \
  && test -f no-such-file-zz

---

## PC-FIXTURE-SH-OPEN-HEREDOC — a two-line sh receipt whose first line opens a heredoc

The other shape a bare parse acquits: `cat <<EOF` alone is a clean parse on bash 3.2. Under the
wrapper the closer line is heredoc body and the delimiter never arrives. Refused as MALFORMED.

verify: sh cat <<EOF | grep -q zz
zz
EOF

---

## PC-FIXTURE-NORECEIPT-NAMED-UPSTREAM — an open id-keyed entry with no receipt, named upstream

No receipt line at all. Upstream history names this id, and that is the only mechanical signal
this entry will ever get, so it must emit NAMED-UPSTREAM and nothing else. This block sits ABOVE
the backslash range the tiny-ledger arm cuts, so it does not change that corpus.

## PC-FIXTURE-NORECEIPT-NEVER-CITED — an open id-keyed entry with no receipt, never named

No receipt line and no naming commit. It must emit no row of any kind.

## FIXTURE-CAPS-HEADING-NOT-AN-ID — all caps and hyphenated, and still not an entry id

No receipt line. A pre-base commit names this exact text, and the local charset guard in
named_absorbed accepts it, so only the shared id rule at extraction keeps it silent.

- **PC-FIXTURE-DASHED-ABOVE-BARE-BOLD** — a dashed entry directly above a bare-bold record
  Its own receipt, and exactly one row. If the record below stops being a boundary, the record
  receipt lands here as a second one.
  verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"
**PC-FIXTURE-BARE-BOLD-RECORD** — a column-0 bold id with no leading dash, then an em dash
A real record form on the reference consumer. It opens its own entry and carries its own
receipt, which closes because theirs carries MARKER_B.
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_B"

## PC-FIXTURE-BARE-BOLD-MENTION-HOST — a body line opening with a bolded id is not a record

The next line starts at column 0 with a bold id and closes the bold before a comma, so it is a
MENTION inside this entry, not a new one. The receipt after it belongs to this entry.
**PC-FIXTURE-MENTIONED-IN-A-BODY**, reported from the consumer while annotating this entry.
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

**PC-FIXTURE-BARE-BOLD-EOL**
The second spelling of the record: the bold id alone on its line, nothing after it.
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"

---

## PC-FIXTURE-ESCAPED-BACKTICK — a receipt whose backticks are markdown-escaped

THE FILED DEFECT. Read with bare backticks the substring is present at base and gone at
theirs, a textbook close; written with a backslash before each backtick it is found at
neither ref. The reader must refuse the anchor and say why, not report the predicate vacuous.

verify: theirs_has core/skills/ai-dlc/steps/route.md "Reply \`trim\` to have me trim it to its"

---

## PC-FIXTURE-BARE-BACKTICK — the same receipt with its backticks bare, the near-miss control

Backticks themselves are not the problem. This one closes, which is also the proof that the
seed's base and theirs discriminate on this text.

verify: theirs_has core/skills/ai-dlc/steps/route.md "Reply `trim` to have me trim it to its"

---

## PC-FIXTURE-LITERAL-BACKSLASH — the anchor's backslashes ARE the source text, the stated limit

The shell-printf shape: route.md line 3 carries this literally at base and loses the backslashes
at theirs, so a literal reading would close it correctly. It is refused anyway, because the
reader cannot tell this spelling from the escaped one above, and the row tells the author to
re-anchor or write `sh`. If this arm ever fails because an escape mechanism was built, update
the arm deliberately; do not restore the literal search.

verify: theirs_has core/skills/ai-dlc/steps/route.md "_base_ \`%s\`"

---

## PC-FIXTURE-REGEX-ANCHOR — a regex written into a fixed-string grammar

The reference consumer's archive carries one of these. The text it aims at is at both refs;
searched literally the anchor matches nothing anywhere, so `theirs_lacks` would read still-live
forever. A backslash is a backslash whatever it precedes: this one is refused like the others.

verify: theirs_lacks core/skills/ai-dlc/steps/route.md "^version: 9\.9\.9$"

---

## PC-FIXTURE-SECOND-SUBSTRING — two anchors, and only the SECOND carries the backslash

THE BATCH-56 ADVERSARIAL HAND'S CASE. A guard that tests only the first substring passes every
single-anchor seed and then manufactures a CLOSE-CANDIDATE here: the first anchor is at both
refs, the second is the literal pair that theirs drops, so a first-only guard lets the run
reach the close. The whole quoted run is what the rule covers.

verify: theirs_has core/skills/ai-dlc/steps/route.md "version: 9.9.9" "_base_ \`%s\`"

---

## PC-FIXTURE-ESCAPED-QUOTE — a backslash before a double quote, the other escape a markdown author writes

Not a backtick and not a dot, so a guard narrowed to the escapes the other seeds happen to use
lets this one through and it reads vacuous again.

verify: theirs_has core/skills/ai-dlc/steps/route.md "to have me \"trim\" it"

---

## PC-FIXTURE-ESCAPED-PATH — the PATH field markdown-escaped, which the basename fallback would guess right

`route\_notes.md` resolves at neither ref, so it falls to the basename fallback, whose `awk -v`
strips the backslash and finds the real file — a verdict byte-identical to the correctly
spelled receipt below, on a path the author never wrote. Refused instead.

verify: theirs_has core/skills/ai-dlc/steps/route\_notes.md "THE_DEFECT_TOKEN"

---

## PC-FIXTURE-CLEAN-PATH — the same receipt with its path spelled bare, the control

The underscore is not what is refused. This one closes.

verify: theirs_has core/skills/ai-dlc/steps/route_notes.md "THE_DEFECT_TOKEN"

---

## PC-FIXTURE-ESCAPED-ON-MISSING-PATH — an escaped anchor on a path that resolves nowhere

The guard sits BEFORE path resolution. Sited after it, the unresolvable path would pre-empt the
backslash reason and the author would fix the path, re-run, and only then learn about the
anchor. The near-miss is the no-such-file entry above, whose anchor is clean and whose row
must still say the path does not resolve.

verify: theirs_has core/skills/ai-dlc/steps/no-such-step.md "Reply \`trim\` to have me"

---

## PC-FIXTURE-SH-WITH-BACKSLASH — the escape hatch the refusal row offers, pinned

The refusal tells the author to write text that genuinely contains a backslash as `sh`. A guard
that refused every verb carrying a backslash would silence that remedy and, measured on the
reference consumer, fifteen of its thirty-six live `sh` receipts with it. This one exits 0 and
must read STILL-LIVE.

verify: sh case 'a\b' in *\\*) exit 0 ;; *) exit 1 ;; esac

---

## Idl prose heading LR — an id-less heading whose entry is keyed by the backticked line below

`PC-FXIDL-RELABEL-LR` —

The receipt parse must key this entry on the id, not on the prose heading.

verify: manual

---

## Idl prose heading SW — an id-less heading, then the id line, then an annotation that captures

`PC-FXIDL-RELABEL-SW` —

This entry carries no receipt of its own; the annotation bullet below captures one.

- **Idl annotation lead-in SW** a non-id bold bullet with a receipt under it
  verify: manual

---

## Idl prose heading ML — an id-less heading, then the id line, then a mid-line receipt

`PC-FXIDL-RELABEL-ML` —

A body sentence that ends in its receipt verify: sh true

---

## PC-FXIDL-SAME-ID — a closed heading entry whose own id line follows it

ADOPTED UPSTREAM (v0.101.0, verified for the fixture). Closed.

`PC-FXIDL-SAME-ID` —

verify: manual

---

## Idl prose heading NODASH — an id-less heading, then an id line with no em dash

`PC-FXIDL-NO-DASH`

verify: manual

---

## PC-FIXTURE-EOF-FENCE — a fence still open at the end of the ledger

THE LAST ENTRY, and its fence never closes. No id-keyed line follows, so no reset can report
it; reverify's END rule does, under ENTRY-SWALLOWED with the unterminated signal. The receipts
below sit inside the open fence and still parse, because a verify: line is not a boundary.

TWO RECEIPTS, AND THAT IS WHAT LETS THIS LEDGER EXPRESS THE RECEIPT-SUFFIX LEAK. The suffix is
set per receipt inside reverify's receipt loop, so every row emitted after that loop wears
whatever the final iteration left behind. A one-receipt last entry leaves it EMPTY and the leak
is invisible; only a last entry carrying more than one makes those rows wear a receipt that did
not produce them. The shape has to sit on THIS entry, which is already last by construction: a
two-receipt entry seeded ahead of this heading is followed by this entry's own single receipt,
whose ordinal resets the suffix to empty before the loop ends, and one seeded after it takes the
unterminated fence's claim to being last and leaves the END-rule arm with no subject. Both were
driven; the earlier placement leaked zero rows against this one's seven. The two anchors differ
so the pair cannot classify alike for a reason unrelated to the accumulation.

```
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A"
verify: theirs_lacks core/skills/ai-dlc/SKILL.md "MARKER_A_SECOND_ANCHOR"
LEDGER

printf '%s %s %s %s\n' "$DIST" "$BASE" "$CONS" "$THEIRS"
