# check-23-draft-stamps — adversarial fixture

Proves `scripts/ai-dlc/validate-draft-stamps.sh` (gate-validation Check 23) actually
fails on an unstamped per-sprint planning-artifact write path, and does not fire
on the things that merely look like one.

## Run

```sh
bash tests/fixtures/check-23-draft-stamps/run.sh
```

Exit 0 iff all six trees get the correct verdict and the script, started as a program once per exit code
(1, 0 and 2), answers byte for byte as it does when `run.sh` loads it and asks it in process. On a project it
also exits 0, printing SKIP, when the installed script is absent or predates the wrap.

## The six cases

| tree | what it is | expected |
|---|---|---|
| `bad-disk` | An unstamped draft sitting in `planning-artifacts/`. Whatever wrote it destroyed the prior sprint's draft. | **FAIL** |
| `bad-layer` | Core is correct — the draft on disk *is* stamped — but a `kind: step-domain` extension restates Section 0 with the unstamped write path. | **FAIL** |
| `bad-test-strategy` | An unstamped `test-strategy.md` at the area root, its own H1 naming one sprint (`# S272 Sprint Test Strategy`) while the path claims the durable root. Added v0.324.0. | **FAIL** |
| `good` | Stamped artifacts on disk, and a layer that restates the *stamped* path. | PASS |
| `decoy` | Everything a naive grep would wrongly flag. | PASS |
| `bare` | An empty directory: no artifacts and no layer. | PASS WITH SKIPS |

## Why `bad-layer` is the case that matters

It is not hypothetical. It is the real graph consumer's
`extensions/steps-domain/carry-over-evaluation-domain.md` verbatim: a
`step-domain` layer hooking `steps/carry-over-evaluation.md` re-states that
step's whole Section 0 — **including the output path** — and the layer is what
renders. So a consumer can silently revert the sprint stamp while core looks
perfectly correct, and the only visible symptom is that next sprint's draft
overwrites this one.

This is the v0.34.0 lesson in fixture form: judge layer correctness against the
*rendered* pipeline, not core alone. It is also why the validator's disk half
exists at all — the disk half fires on the rendered **outcome**, so it catches
this even if the layer half's pattern ever misses the restatement.

## Why `decoy` decides whether the script ships

Four separate false-positive traps, all in one tree:

1. **Step-file name collision.** `route.md`'s pipeline table legitimately names
   the *step* `carry-over-evaluation.md`. Every step file's own name collides
   with its artifact's name. A bare-basename grep flags all of them.
2. **One-shot onboarding artifacts.** `codebase-analysis.md`,
   `brownfield-inventory.md`, `doc-reconciliation.md` are written once, are read
   by path downstream (`discovery.md`, `doc-repair-backfill.md`), and have no
   sprint key. They are unstamped **by design**.
3. **`bug-analysis-<bug-slug>.md` and its `bug-analysis-oneshot-<bug-slug>.md` sibling.**
   Bug-keyed, one pair per investigation — two bugs in one sprint would collide on a
   sprint stamp. The unslugged `bug-analysis.md`, which a consumer's root can still
   hold and no step writes, is in the tree too.
4. **A layer entry hooking `steps/stories-test-strategy.md`.** The step file's own
   name contains `test-strategy`, which entered scope at v0.324.0. This trap sits
   in `extensions/`, which the layer half **does** scan — putting it under
   `steps/` instead would make the arm vacuous, since neither half reads that
   directory and it would pass however the matching were written.

The validator therefore anchors every match on the full
`_bmad-output/planning-artifacts/` path prefix, never on a basename, and scopes
itself to exactly the six per-sprint artifacts. A linter that errors on first
contact gets disabled, and then catches nothing.

## Scope

In: `carry-over-evaluation`, `discovery-context`, `research-notes`,
`requirements-context`, `architecture-context` — the five drafts that are written per sprint, read by
nothing, and have no archive pair, so an unstamped overwrite is unrecoverable
outside git — and `test-strategy`, which is none of those things and belongs
anyway. It is a TEA deliverable, it IS read downstream, and the failure mode is
identical because it does not depend on the producer: one basename, one area
root, one write per sprint, nothing consolidating and nothing rotating.

Out: the three onboarding artifacts, `bug-analysis-<bug-slug>` and
`bug-analysis-oneshot-<bug-slug>`, and an unslugged `bug-analysis` left at a root (see above).

## Two hand-run proofs, and what each shows

Each was run once, by hand, on a scratch copy; no mutant is committed.

- **Take `test-strategy` out of `DRAFTS`.** `bad-test-strategy` is accepted, so
  its cell goes red. `good`, `decoy` and the program comparison on `good` go red
  with it, because a passing tree must report all six names checked on disk.
  Taking out any other name turns those three red and leaves the refusing cells
  green, unless it is the name a refusing tree seeds.
- **Make the layer half basename-anchored** instead of path-anchored. `decoy`
  goes red on `hooks: steps/stories-test-strategy.md`, which is what makes trap 4
  load-bearing. `good` goes red too, on `hooks: steps/carry-over-evaluation.md`:
  two independent witnesses of one property, not two entangled assertions. The
  program comparison on `good` goes red with it.
