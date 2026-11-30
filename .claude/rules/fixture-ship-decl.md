---
paths:
  - "core/fixtures/**"
  - "scripts/install.sh"
  - "scripts/uninstall.sh"
---

# Whether a fixture ships is ONE declaration, and it lives in the fixture

A fixture ships to consumers unless its own directory carries a `.dist-only` file.
**`install.sh` derives its copy loop from that marker**; nothing hand-lists the shipped
set there any more.

**The criterion: a fixture is `.dist-only` when its SUBJECT is not present on a
consumer.** Two measured shapes, and every marker on disk is one of them:

- the subject is a distribution-only program (`scripts/validate-enforcement-map.sh`,
  `validate-plan-shape.sh`, `suite-content-key.sh`, the distribution `.githooks/pre-push`);
- the subject is a corpus only this repo holds, so the same run on a consumer scans a
  smaller set and prints the same clean line — a narrower check reading identically to a
  full one.

**Write the reason in the marker.** It is required to be non-empty, because a marker with
no reason is a decision nobody can audit — and most of the markers on disk when this rule
was written were zero bytes. Getting it wrong in the shipping direction is how a distribution-only
battery once became the reference consumer's suite pole; getting it wrong the other way
means a fixture reaches no consumer while this repo's own suite stays green over it.

**A fixture carrying `inputs.decl` is keyed on its declaration and owes no trace**: it has no
read-set rows, and the committed map drops any it is given. A read it adds goes into `inputs.decl`.
**Declare the files and spans a fixture reads**: `fixture-contract.md` C12-C14 and C23 own the grammar, the narrowest-read rule and its enforcers.
**An UNdeclared new fixture has no read-set entry until someone traces it**, and the pre-push
runner runs an unmapped fixture on every push, silently. Trace it yourself with the sandbox
tracer, which needs no root — `bash core/scripts/derive-fixture-readsets.sh --list "<name>"
--tracer sandbox` — and commit the map it writes (`operator-rulings.md` owns the ruling). The
same is owed when a change makes an existing undeclared fixture READ a new file — the runner
cannot see that case at all.

A new fixture is built in-process from the start, as the reference fixtures in BL-878 are; `scripts/validate-fixture-inprocess.sh` and the invocation judge's C arms refuse one that runs its subject as a separate program outside a cell declared in its `cells.decl`. `core/fixtures/reconcile-pull-driver` and `core/fixtures/reconcile-pull-driver-b` are KNOWN OFFENDERS owed conversion to in-process cells: they run `pull.sh` from a `cp -R` copy in their work dir, which neither enforcer's path match (a start path equal to or ending in the subject's row path) sees, so neither carries a `cells.decl` or an allowlist row.

**Three hand-written lists remain and they are deliberate.** `uninstall.sh` bounds a
DESTRUCTIVE loop and runs on a consumer where `core/fixtures/` does not exist, so it cannot
derive and must not glob the consumer's `tests/fixtures/` — that would delete fixtures the
consumer wrote. `core-manifest.md` and the ai-dlc-update copy are glob declarations read by
roughly twenty programs; that copy's fixture entries live in `core/skills/ai-dlc-update/fixture-manifest.md`,
never in `reconcile/setup-sites.md` (I5 holds the partition). All three are joined to the derived set by **I74**, in both
directions — so they can be stale for exactly as long as one push.

---

NOTE: the wildcard-with-exclusion alternative for `core-manifest.md` and `setup-sites.md`
was considered and rejected. Those two are read by roughly twenty programs (the core guard
hook, `core-paths.sh`, `validate-layer-entries.sh`, the drift scan, a dozen fixtures);
changing their grammar touches every one of those readers, and that blast radius is larger
than the four edits it would save. This is the history of a settled decision, not a live
constraint — it is here so the question is not reopened, and it prescribes nothing.
