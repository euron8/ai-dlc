# Ledger re-verify: the rarer statuses

Read on demand from `SKILL.md` step 3f, for each of these statuses `reconcile/ledger-reverify.sh` printed: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N; "the rule below" is step 3f's receipt rules, in SKILL.md.

   - `NAMED-UPSTREAM-DOCS-ONLY` → upstream's history names this entry's id, and **none** of the
     naming commits changes a path under `core/` or `templates/` — the two trees a consumer
     installs — or cuts a release (changes `VERSION`). A plan, a review or a ledger drain that
     cross-references an id matches the message search exactly as a fix does; this kind keeps
     the row and its full sha list but says the naming is not evidence of an absorption. **Not
     a close on its own** — read the commits for a withdrawal or a split, then read the entry's
     subject at `theirs`, because a fix that never names the id is invisible to this search.
     A release commit that names the id counts as reaching even when it changes only
     `CHANGELOG.md` and `VERSION`: that is the release a consumer pulls, and its parent usually
     carries the fix. The converse does not hold: a commit that touches `core/` can still merely
     mention an id, so a plain `NAMED-UPSTREAM` remains "upstream named it", never "upstream
     took it".
   - `NAMED-UPSTREAM-OFF-SUBJECT` → upstream's history names this entry's id and the naming
     commits change installed paths, but **none** of them changes any of the entry's own
     `theirs_has` / `theirs_lacks` receipt paths, which the row names. A naming commit that
     changes `VERSION` is judged over its whole release span — every commit after the previous
     `VERSION` change up to it — so a release whose fix sits in an unnamed parent still counts
     as touching. A consumer-layout receipt path is resolved by unique basename at `theirs`;
     an entry with no path receipt, or with any path that does not resolve, keeps
     `NAMED-UPSTREAM`. **Not a close and not a refusal**: the id may already have been
     dispositioned by an earlier release with this naming a later mention, or the fix may sit
     on a path the receipt does not name. Read the commits, then the entry's subject at
     `theirs`. A plain `NAMED-UPSTREAM` with a path receipt means a naming commit changed the
     receipt's FILE — never that it changed the receipt's substring.
   - `NAMED-UPSTREAM-SIBLING-ATTRIBUTED` → a naming commit changes the entry's receipt file,
     but on every changed block of that file **none** of the entry's own receipt substrings is
     on a changed line, while a **sibling** entry the same commit names by its full slug has its
     receipt substring there. The row names the sibling(s). Every naming commit is judged, a
     release over its span, and the sibling must be an OPEN entry in the live ledger — a closed
     or archived sibling attributes nothing, so this row reads the plain kind once the sibling
     is annotated, and never depends on the archive. **Not a close
     and not a refusal**: a release that fixed the sibling and cross-referenced this entry reads
     this way, but so does a fix that left this entry's anchor stale. Read the commits and the
     sibling's entry, then this entry's subject at `theirs`.
   - `NEEDS-REVIEW` → the receipt is at fault. The DETAIL field opens with the cause; report
     them separately.
     - *unresolved* — the `verify:` line is malformed, its path resolves neither as given
       nor by unique basename at theirs, or an `sh` one-liner does not PARSE (the engine
       reads ONE line, so a receipt written across two arrives cut inside its quote; the row
       says MALFORMED and the receipt was never run). Correct the path or rewrite the receipt
       on one line, then re-run.
     - *vacuous predicate* — the STILL-LIVE side was never reachable: a `theirs_has`
       substring absent at BOTH base and theirs, or a `theirs_lacks` substring present at
       both. Read the body and check whether the verb is inverted. **Never drain on this
       verdict.**
     - *unfalsifiable predicate* — a `theirs_lacks` substring absent at base, at theirs, AND
       from the consumer's own tracked tree, so no adoption can satisfy it and the entry
       reports STILL-LIVE on every pull. Re-anchor it per the rule below, or declare
       `verify: manual` if the entry is a proposal nobody has built yet. **Never drain on
       this verdict.** A DETAIL reporting reachability NOT checked means unchecked, not
       clean.
     - *unreadable* — git could not READ the receipt's path or blob at theirs or at base and
       could not confirm it absent (a missing object in the distribution checkout, or an
       unresolvable ref). The predicate was not evaluated and no basename was guessed, because an
       unread blob reads exactly like an empty one. Repair the distribution (`git fsck`, re-fetch)
       and re-run; the entry is untouched. A `VERSION` at theirs that is unreadable refuses the
       whole run instead, because every close row names that version.
     - *mis-anchored predicate* — a `theirs_lacks` substring absent at base AND at theirs
       while a near-miss spelling of it is absent at base and PRESENT at theirs: upstream
       moved, and the receipt anchors on a token the fix was not written with. Re-anchor on
       the reported spelling and re-run; the spelling is never adopted automatically.
     - *mid-line receipt* — the entry has no line-anchored `verify:` line but its body carries
       `verify: <verb>` mid-sentence. The anchored grammar cannot see it (deliberately: a prose
       mention is not a receipt), so the receipt was never run and the entry emitted no row —
       indistinguishable from one with no receipt. Move it to its own line, then re-run. A
       mention inside backticks, inside a fence, inside a blockquote or inside an HTML comment
       is a quotation and is not reported; nor is an entry that also carries a real anchored
       receipt, which is not silent.
   - `ENTRY-SWALLOWED` → a line-leading `- **…**` **annotation** inside an entry body. The
     entry-boundary rule opens a new entry on any such line, so the annotation truncates the
     entry it was annotating: everything below it — **including the `verify:` receipt** — is
     attributed to the annotation, and the real entry stops emitting any row under its own id.
     A silent disappearance, and it reads exactly like an entry with nothing to report. The
     signal is the colon: an annotation is a lead-in (`- **The share:** …`) and its bold span
     ends in one, while an entry title does not. The DETAIL names the nearest id-shaped entry
     above it and says whether a receipt was captured. **Fix the ledger, not the entry** —
     re-indent the annotation so it does not start a line, or drop the bold, then re-run and
     confirm the id reappears. Report-only; it never blocks.
     **Two more causes share the status.** An id-keyed entry line INSIDE a fenced code block
     (the fence is unterminated, or it quotes an entry heading) still opens an entry, because
     hiding an id is the worse failure, and is reported with the entry it truncated; close the
     fence or indent the quoted line. A fence still open at the END of the ledger is reported
     under the entry that opened it. A fenced line that is NOT id-keyed — recorded output such
     as `## <timestamp> -- EVENT` inside a `derived` block — is simply not a boundary and
     needs no report.
   - `INPUT-UNRESOLVED` → an ARGUMENT does not resolve, so **nothing was re-verified**. Run-
     scoped rather than entry-scoped: the entry column carries the offending path. Two causes,
     named in the DETAIL — the consumer root is not a directory, or an explicitly-supplied
     arg-5 ledger path is not a readable file. This row exists because that state would otherwise be
     spelled as **zero rows and exit 0**, which is exactly how a clean corpus is spelled, and
     the argument order is the trap: this tool takes consumer THIRD and theirs FOURTH while
     every sibling in `reconcile/` takes `<dist> <base> <theirs> <consumer>`. Fix the
     invocation and re-run before reading any other verdict from that run. **Never drain on a
     run that emitted this** — a zero close count from it means nothing was examined.
