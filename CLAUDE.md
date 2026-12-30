# Authoring rules — ai-dlc itself

Scope: work in THIS repo (`core/`, `scripts/`).

Everything under `templates/` is the consumer distribution's output, not this repo's rulebook.
`install.sh` copies `coding-conventions.md.template` to the consumer's `docs/coding-conventions.md` and
`CLAUDE.md.template` to the consumer's `CLAUDE.md`. **That last one shares this file's basename and is a
different file** — put no ai-dlc-authoring rules in the template, do not treat the template as binding here,
and check which of the two you have open before editing.

## A zero is not a finding

Any command whose answer is an ABSENCE carries a control, in the same invocation, that must come back
non-zero. Report both. Without one you have established that your search ran, not that the thing is missing.

False-zero sources:

- **Unbraced `$ref:path` in zsh.** Always `"${r}:core/..."`; `.claude/rules/tool-hazards.md` owns the rest.
- **Case-sensitive grep against a differently-cased token** (`v8` against `V8`).
- **A per-file grep against a glob-declared list.** `core-manifest.md` declares `steps/*.md`; grepping it for
  one step file's name returns 0 for every file.
- **An empty or `.` pathspec.** `:(exclude)` with no value excludes the whole tree, and `git grep` then exits
  **1, not 128**.

**The control can be the thing that is wrong.** A negative control must be a token NO commit, file or corpus
entry carries — verify it is absent before trusting the zero beside it, and never reuse an id this repo's own
prose mentions. A control returning non-zero where zero was expected means the control is bad, not the query.

## A check that cannot fire reads exactly like one that passed

Before shipping a check, prove it can fail. Guard headers that restate this rule locally stay; do not
consolidate them here.

## A push is its own gate

- `.githooks/pre-push` runs `core/scripts/go/ai-dlc-push`, `core/scripts/go/ai-dlc-release check`, `go vet ./...` and,
  through `core/scripts/go/ai-dlc-release release go-gate`, the tests of every package that has no recorded pass for the
  same inputs, a fixed number of packages at once, in that order, then `core/scripts/go/ai-dlc-release check pushed-tree` once more. Each runs whatever the ones
  before it answered, and the push is refused when any failed.
- A green push delivers that exact sha, merged as pushed. Never push to a throwaway ref.
- `core.hooksPath` is the main checkout's `.githooks`, which runs on the PUSHING worktree's working tree. Push from a
  clean worktree whose `git rev-parse HEAD` is the exact sha; `core/scripts/go/ai-dlc-release check pushed-tree`
  refuses a push whose tree is not that worktree's HEAD tree, and a working tree with a change.

## Some authoring rules live in `.claude/rules/`

Rules that bind one subsystem are path-scoped files under `.claude/rules/` with a `paths:` frontmatter list.
A scoped rule loads on the first matching Read or Edit (not Write, Grep, Glob or Bash), once per session, only
in the session or subagent that read it, and is NOT re-injected after a compaction. Only rules with no
`paths:` are re-injected (`load_reason:"compact"`), and this file is too. The three-clause scoping test is
stated once, in [`resident-context.md`](.claude/rules/resident-context.md).

A prose-only rule — one with no enforcer — must not be SCOPED. A `.claude/rules/` file with no `paths:` key is
durable like this file; it carries `paths:` or an `<!-- unconditional: <reason> -->` marker, never neither and
never both (arm A3).

**The unconditional rulebooks**: [`verification-discipline.md`](.claude/rules/verification-discipline.md)
(how a thing is established true), [`tool-hazards.md`](.claude/rules/tool-hazards.md) (tool behaviours that
return a wrong answer rather than an error), [`consumer-boundary.md`](.claude/rules/consumer-boundary.md)
(what a session may write), [`mechanism-design.md`](.claude/rules/mechanism-design.md) (how to build an
enforcer), [`resident-context.md`](.claude/rules/resident-context.md) (what may occupy this channel), and
[`operator-rulings.md`](.claude/rules/operator-rulings.md) (standing decisions).

**The scoped rules**: [`plan-shape.md`](.claude/rules/plan-shape.md),
[`plan-shape-measured.md`](.claude/rules/plan-shape-measured.md). Arms A1–A4 of
`core/scripts/go/ai-dlc-release check rulebook-joins` bind both directions (a rule with no reader, a pointer with no
rule). Bold invariant citations are joined to the live set by arm A5 — see `docs/invariant-index.md`.

**One trigger cannot fire on its own.** A plan you are still writing lives at `~/.claude/plans/<slug>.md`. The moment
it becomes a HANDOFF (the thing a later session is told to READ AND FOLLOW), promote it to `docs/plans/<slug>.md` and
commit it, so `core/scripts/go/ai-dlc-release plan shape` covers it. A `PostToolUse` hook warns on writes under
`~/.claude/plans/`. Never turn that hook into a `PreToolUse` deny: plan mode requires the file under
`~/.claude/plans/` to exist. It stays in the operator's home directory and is not part of the distribution
(`.claude/*` is gitignored and arm A1 fails the push on any tracked `.claude/` path that is not
`.claude/rules/**/*.md` or `.claude/agents/*.md`).

## The evidence behind these rules is not in this repo

The episodes behind these rules live in the operator's per-project memory directory,
`~/.claude/projects/-Users-n8-git-ai-dlc/memory/`, indexed by its own `MEMORY.md`. Read it before weakening or
deleting a rule that looks arbitrary or over-specified. No gate reaches it. When an
episode there carries a standing rule, the rule belongs in this file or a rulebook beside it.

## Prohibitions need mechanisms

A rule with no enforcer is a suggestion. Prefer deriving both sides of a join over hand-listing either; when
two files must agree, bind them — the numbered invariants of `core/scripts/go/ai-dlc-release check enforcement-map`
are the pattern, and `docs/invariant-index.md` enumerates the live ones.

- `docs/invariant-index.md` is DERIVED. Never hand-edit it: change the invariant's row in the rule table of package
  `release` and run `core/scripts/go/ai-dlc-release render invariant-index`.
- A closed VOCABULARY is bound the same way: `docs/vocabulary-index.md`, rendered by
  `core/scripts/go/ai-dlc-release render vocabulary-index`. Read it before restating a set from memory; change the
  OWNER, never this file.

## An instruction that ships its own opt-out is not an instruction

Write the instruction and stop. No decision table beside it, no "for the record" figures, no argument for why
this target and not that one, no sentence telling the reader when the rule need not bind. A genuinely
conditional action states its condition in the numbered action list, where the executor decides it
deliberately. This applies to what is written into `CLAUDE.md` too; P7 of `core/scripts/go/ai-dlc-release plan shape`
flags one form.

## Before adding a check, measure its false-positive set

Ship it only if you have run it and the set is empty or enumerated.

## Build process

Builder:
1. Create a worktree outside the repo, detached at `origin/main`.
2. Decide the change from the code and the record (the push log, the backlog entry).
3. Make one commit on `origin/main`, carrying the entry's LANDED or PARTIAL line. When that line is LANDED or
   the change alters what `install.sh` ships, the subject, `VERSION` and the CHANGELOG heading name the next version
   and the commit runs `core/scripts/go/ai-dlc-release backlog rotate-apply`; otherwise the subject names no version.
4. Run the tests of the packages you changed, `bash -n` on every edited shell file, and one probe that fails without
   the change plus a mutant it kills (by hand, once; the output goes in the sha message, never into a test). Fold
   tip-adv BLOCKERs and every DEFECT inside the release's own files.
5. The session, not a hand: on the exact tree, in `core/scripts/go`, run `go vet -trimpath ./...`, the tests of the packages
   you changed and of the packages that import what you changed (`core/scripts/go/ai-dlc-release release go-test <package>...`, which runs
   two packages at a time and passes over one that has a recorded pass for the same inputs), and
   `core/scripts/go/ai-dlc-release check enforcement-map`. The push gate is the one check of the whole module. The push hook is
   the lead's to run.
6. Send the lead the sha; remove worktree and scratch copies.

Lead:
1. A brief states, from the record, its subject's cost, a failure it caught, and who would notice it gone. With no
   catch on record, delete the subject instead.
2. The steps below are verbs of `core/scripts/go/ai-dlc-release`. `release stamp`: squash commits that ship together
   into one commit on `origin/main`.
3. Call the advisor in its own message, then run the line `release push` prints, backgrounded; `release verify-push`.
4. On a red, send each failing unit from the log to its owner.
5. If `origin/main` moved since the push: `release restack`, push again. Then `release merge`: it
   opens the pull request and squash-merges it.
6. `release landed`: verify once: `origin/main`'s tree equals the pushed tree, with the previous main tree as a DIFF control.
7. `release landed`: detach the main checkout at the new `origin/main`.

While builder sessions are active, the lead runs the roll call in `docs/roll-call.md`, as written.

## Releases

Commit subject, `VERSION`, and the `CHANGELOG` heading are one claim, joined at pre-push by
`core/scripts/go/ai-dlc-release check release-version`. Squash-merge only single-version branches: a squash of several takes the
first version in the subject. The range arms key on the CHANGELOG heading set across the range. Cut release
branches from `origin/main`, never from a local `main` that may be ahead of it.
