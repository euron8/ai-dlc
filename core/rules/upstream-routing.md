# Where an AI/DLC finding goes

A finding about AI/DLC's own machinery goes UPSTREAM, as a push candidate. A finding about this
project's product, artifacts or content stays here, as a carry-over item. Routing one the wrong
way does not lose the finding — it loses the fix.

## The test

**Is the thing that must change a file AI/DLC installs?** Do not judge this by eye; ask the
tool that owns the answer:

```
scripts/ai-dlc/core-paths.sh --is-core <path>     # exit 0 = AI/DLC's, exit 1 = yours
```

Exit 0 means the next `/ai-dlc-update` overwrites that file, so a local edit to it is erased and
no upstream reader ever sees the defect. Exit 1 means it is yours to change and upstream cannot.

**It answers about the PATH, and that is deliberate — it does not require a file to be there.**
The manifest claims whole namespaces: `scripts/ai-dlc/*` is AI/DLC's in its entirety, so a name
nobody has created yet still answers 0. That is the same answer the edit-time guard gives, and it
has to be, because a `Write` is denied BEFORE the file exists — which is the only moment a deny is
worth anything. Consumer-authored pipeline tooling goes in `scripts/ai-dlc-local/`.

**So a path can answer 0 while naming no file, and the routing still differs.** Read the item:

- A file the item **proposes to create** at that destination is AI/DLC's. File the push candidate.
- A **renamed, deleted or fictional** path is a naming error, not a routing one. Filing it upstream
  produces a candidate against a subject no tree contains, which nobody can act on and nobody can
  close. Find the real path first.
- A **wildcard written in prose** — `.claude/hooks/ai-dlc-*.sh` — is not a filename. Name the file
  you mean.

`audit-upstream-routing.sh` marks such a path `[NO SUCH FILE HERE]` in its report so you can tell
the three apart without checking by hand. It marks them; it never drops them.

Your `overrides/` and `extensions/` entries are YOURS — `--is-core` returns 1 for them. They are
the supported way to change AI/DLC's behaviour here without editing AI/DLC's files.

## Where each one goes

| Verdict | File | Id |
|---|---|---|
| AI/DLC's own machinery | `_bmad-output/ai-dlc-update/push-candidate-ledger.md` | `PC-S<N>-<SLUG>` |
| This project's own work | `_bmad-output/planning-artifacts/carry-over-backlog.md` | `CO-S<N>-<SLUG>` |

**File the push candidate by default, and file a carry-over item IN ADDITION only when local work
remains** — a workaround you are applying now and must remove once the fix arrives. That second
item's subject is the workaround's removal, not the defect; the defect's record is the push
candidate. Cross-reference the two by id.

**Never file a machinery defect as a carry-over item alone.** The carry-over backlog is work this
project owes itself, and a defect in AI/DLC is work this project cannot do.

## Never edit AI/DLC's files to fix an AI/DLC defect

Editing the distribution's checkout directly, or editing an installed file in place, puts the fix
somewhere no review reaches and no pull preserves. If the defect blocks you now, the unblock is an
`overrides/` or `extensions/` entry plus a carry-over item to remove it — and the push candidate
still gets filed.

## What a push candidate must carry

State the defect against the INSTALLED file, name the path, and give the derivation that shows it
— the command you ran and its output, with a control in the same run that comes back non-zero. An
entry that names a file without a derivation is a hypothesis, and the base rate of expired
premises in that ledger is roughly one in two.

## Resolving an ambiguity in AI/DLC's files

A lead or seat that resolves an ambiguity whose subject is an installed AI/DLC file — two installed
files that contradict each other, a behaviour the installed docs leave open, or a reading chosen
from precedent or judgment — does two things in the same turn:

1. Files the `PC-S<N>-<SLUG>` row, carrying what the section above requires.
2. Records the resolution in a `docs/escalations/pending.md` entry, at whatever status Rule 12 gives
   it (a core-ambiguity resolution is never Tier 3: it always gets an entry), carrying a
   `**Core ambiguity:** <installed paths> — PC-S<N>-<SLUG>` line that cites that id.

A past sprint's precedent never substitutes for the push candidate.
`scripts/ai-dlc/validate-escalation-status-vocabulary.sh` (Check 2) fails a `Core ambiguity:` line
whose id no push-candidate ledger heading carries. A resolution nobody recorded is observed by no gate.

## The detector

`scripts/ai-dlc/audit-upstream-routing.sh` reports carry-over entries that name AI/DLC machinery
and cite no `PC-` id. It is REPORT-ONLY and exits 0 with findings, because routing is a judgement:
an entry may legitimately be your work that merely USES an AI/DLC tool. Read each before refiling.
Its measured false-positive set is enumerated in its own header.
