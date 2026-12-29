# Untangle mode

Read on demand from `SKILL.md`, only when the invocation carries `untangle`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N; the files named here without a path are beside SKILL.md.

## Untangle mode — one-time Phase-2 migration (`untangle` = dry-run, `untangle apply` = execute)

For a still-tangled consumer (core files mix upstream prose with in-place
consumer divergence — domain-local machinery, rewordings, un-pushed
innovations — because the Phase 2 layer split was never done), `untangle`
performs that split as a one-time migration, invoked from the consumer exactly
like the ordinary pull. It uses the same self-contained, consumer-side
posture and the same shared classifier, `classify-block.md`.

**Precondition check.** If `{skill}/extensions/` or `{skill}/overrides/`
already hold more than their scaffold `README.md`, this consumer has already
untangled — refuse and report that, rather than re-running blindly.

**Steps 1–4: identical to the pull procedure in SKILL.md's "Procedure" section**, with two changes. When step 1's
`pull resolve` prints `EMPTY-RANGE`, take `<base>` and `<theirs>` from that line, skip step 2 and go on. And step 3
runs `scripts/ai-dlc/go/ai-dlc-update classify --only untangle --base <theirs> --theirs <theirs>`, the same
ref twice. It lists every core-manifest file and buckets it by `ours` against that release alone, one
tab-separated row per file: `U`, core path, project path, bucket. The buckets are `ALREADY-AT-THEIRS`,
`UPSTREAM-ONLY-ADD`, `BOTH-CHANGED->CLASSIFY` and `NOT-PLACED->CLASSIFY`. A line `DETECTOR`, `untangle`, `ran` or `refused`, and the row count closes
the list; it is no file. `NOTE` lines on stderr are none either. It exits 0 whatever the rows say. Exit 2
means something could not be read: the rows are incomplete, so clear the cause it names and run it again before
going on. A file in `BOTH-CHANGED->CLASSIFY` is diffed and classified by `classify-block.md` exactly as on
an ordinary pull; a block only the consumer touched is its `consumer-only-in-block` bucket.

Before any block in a file with a setup site reaches the classifier, mask the
declared sites (`setup-sites.md`, `mask-reinject.md`) so
setup config is never misclassified as rulebook divergence and never routed
into an `extensions/`/`overrides/` file.

**5u. Migration-plan dry-run.** Write
`_bmad-output/ai-dlc-update/untangle-plan.md` (own filename; coexists with the
ordinary pull's `reconcile-report.md` in the same directory) with a header
stating `Generated: <UTC timestamp> by ai-dlc-update skill_version <X> @
<sha>`; the plan is a fixed filename overwritten on every run. Then: per-file bucket
tally, proposed `extensions/`/`overrides/` file list (`hooks:`/`shadows:`+`id`
per the entry contracts in `extensions/README.md`/`overrides/README.md`),
push-candidate list, conflict list, a **needs-confirmation list** (every
`needs_operator_confirmation: true` block per `classify-block.md`, each with
its specific question — separate from the conflict list, same as step 5),
the masked-site list (so the operator can
catch a missed site before it is acted on), every `NOT-PLACED->CLASSIFY` file by name,
**and an explicit list of any
consumer-only files with no upstream equivalent at all** (e.g. an extra
team-role file, an extra subdirectory under the skill root) — name them, state
they will be left untouched and queued to the push-candidate ledger. When there are none, say so
explicitly. **Unconditional stop unless invoked with `apply`** — identical
discipline to step 5: zero conflicts, an obviously-clean plan, inferred
intent, or convenience do NOT authorize proceeding. A bare `untangle` is a
dry-run, every time, no exceptions. **This includes conflict adjudication
given in conversation** — if the operator resolves a conflict, or asks
for a specific fix, while reviewing this report, record their answer in the
plan for the `apply` run to act on; do NOT edit any file now (step 5's
"A `dry-run` invocation never writes" paragraph binds here too).

**6. Isolate branch.** Reused as-is (`git checkout -b
ai-dlc-update/untangle-<ts>` off the current branch), with this in place of its dirty-tree check: when a
file the plan would write (the plan file itself aside) holds uncommitted changes, or anything is already staged, STOP
before the branch is cut and name each such file. The operator commits them or sets them aside first. Any other
uncommitted file does not stop it.

**7u. Extract + mask-aware overwrite — reached ONLY when the invocation
carried `apply`.** The **flagged-block checkpoint** (`bucket-actions.md`) applies here
unchanged: before executing any block's bucket action below, check
`needs_operator_confirmation` — if true, answer its question yourself by what you recommend before
authoring anything for that block, regardless of bucket, and write the answer beside the block in
`untangle-plan.md`; a conflict is settled and written down the same way. Per classify bucket, act:
- **rewording** → discard the consumer's version; core is restored to
  `theirs` at that block.
- **domain-local** → extract the block to `extensions/` with an explicit
  `push_candidate: false`, then restore core to `theirs` at that block. The
  flag is never omitted and never defaulted here: writing `false` is the
  positive claim that no core text at the entry's `hooks:` target — no gate, no
  breach message, no budget row, no cross-reference — depends on the machinery
  being kept local. Derive that claim against `theirs` before writing it. If
  core text DOES depend on it, core is incomplete without the block and the
  block is NOT domain-local: assign **un-pushed-innovation** and take the next
  bullet instead. This decision is
  per-BLOCK, so it never reaches a consumer-only FILE (queued to the ledger
  below) or anything already sitting in `overrides/` — ask the same dependency
  question at those two sites, where no bucket is assigned to carry it.
- **un-pushed-innovation** → extract to `extensions/` with `push_candidate:
  true`, then restore core to `theirs`.
- **conflict** → extract to `overrides/` with `shadows: <file>#<id>` and
  `base_sha: <current stamp sha>`, then restore core to `theirs` (the override
  now shadows the core rule for this consumer; core itself stays
  byte-reconcilable with upstream).

Then apply the **mask/reinject transform** (`mask-reinject.md`) to every file with a setup site as
part of its final overwrite. Files upstream has no equivalent for at all —
e.g. a consumer-only team-role file, or a whole consumer-only subdirectory
under the skill root — are left untouched entirely and queued to the
push-candidate ledger.

**The file-grain rows step 3 printed are acted on here too, and the bucket list
above never reaches them.** `ALREADY-AT-THEIRS` → write nothing.
`BOTH-CHANGED->CLASSIFY` → the per-block list above. `NOT-PLACED->CLASSIFY` → the update
program that ran knows no place for that file in a project (the row's project path is empty): write nothing, remove
nothing, and report it by name. `UPSTREAM-ONLY-ADD` →
write theirs' copy (at the row's project path, through mask/reinject if it has a setup site) AND
set its exec bit from theirs. That bucket also holds a copy already carrying
theirs' bytes with the wrong bit, in either direction; for it the mode IS the action. Read the mode with
`git --git-dir="$(git rev-parse --git-common-dir)/ai-dlc-dist" ls-tree <theirs> -- <path>`, where `<path>` is the
row's core path exactly as step 3
printed it: `100755` → `chmod +x`, `100644` →
`chmod -x`, any other mode → leave the bit alone, and an EMPTY answer is a STOP, never a
no-op. The same rule binds every file this step
writes: a file the write creates takes the umask's mode, not theirs'.

**7v. Runtime-verification gate — hard, unconditional, blocks delivery on any
failure.** Byte-equality is not sufficient evidence the migration worked. Before delivery:
1. For every `overrides/*` entry, resolve its `shadows: <file>#<id>` against
   the just-overwritten core file — FAIL on a dangling shadow (id not found).
2. For every `extensions/*` entry, confirm its `hooks:` target file exists in
   core. **Resolve the `hooks:` path via the core→consumer path mapping (SKILL.md's "Path
   mapping" table), NOT skill-relative:** a `steps/<x>.md` or
   bare `SKILL.md` hook lives under the skill dir
   (`.claude/skills/ai-dlc/…`), but a `team-roles/<role>.md` hook (used by
   `roles/*` extensions) lives at `.claude/team-roles/<role>.md` — OUTSIDE
   the skill dir. `hooks:` values
   mirror the `core/`-relative path convention (`team-roles/x`, `steps/x`,
   `SKILL.md`); map each the same way core files map to consumer files.
3. Render 2–3 sample overrides and extensions to show what Rule 27's
   precedence (`overrides > extensions > core`) would actually produce at
   load time — proof the shadow/addition takes effect, not just that the id
   string matches somewhere.
4. Confirm zero remaining `{...}` template tokens in any team-role file; that
   every role file has an `aiDlcRoles` entry in `.claude/settings.json`, that
   each entry's `model` resolves in `aiDlcModels`, and that each `effort` is one
   of `low`/`medium`/`high`/`xhigh`/`max`. The dispatch guard fails open on any
   of those, so a role would dispatch with nothing bound.
5. **Run `scripts/ai-dlc/go/ai-dlc-update classify --only setup-sites --base <theirs> --theirs <theirs>` and read
   every row.** Run it unpiped with its output sent to a file and
   `rc=$?` on the very next statement, then read the whole file (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB, never `ctx_*`). It
   compares every file that carries a setup site with `theirs` over the WHOLE file outside its declared sites. Exit 1
   means a row failed, which is a finding and not a broken program; exit 2 means it could not tell. This criterion passes
   only when it exited 0, it printed the
   line `DETECTOR`, `setup-sites`, `ran` and a row count above 0 (tab-separated), AND every row above the `DETECTOR` line reads
   `SETUP-SITE-OK` or `SETUP-SITE-ABSENT`. Any other row above it, a dropped config comment, a removed blank line or
   reordered prose included, is a FAIL even when the setup values themselves reinjected correctly. A run
   whose exit code was not observed is UNDECIDED and fails this criterion. Do not run
   `scripts/ai-dlc/go/ai-dlc-update apply gates` here: it is the ordinary pull's step 7 check and needs
   the pull's base, which untangle does not have.

Any failure here STOPS the run before delivery — the branch holds the
in-progress state for inspection/fix, nothing is delivered. No clean-looking result and no zero
conflict count skips this gate.

**8. Deliver — by these steps, never with `scripts/ai-dlc/go/ai-dlc-update pull deliver`, which refuses an
`ai-dlc-update/untangle-*` branch.**
1. Stage only the files this untangle wrote, each by explicit path: `git add -- <path>`, and `git rm` for a file it
   removed. The plan and the push-candidate ledger are among them. Never `git add -A` or `git add .`. Read
   `git diff --cached --name-only` and compare it with that list: a file on one and not on the other is a STOP, because
   the operator's own unfinished edits stay out of the commit. Then run `scripts/ai-dlc/go/ai-dlc check bmad-invocations`
   from the project root and report its `FAIL:` lines (exit 1) with the PR, or exit 2 as a SKIP; it never blocks.
2. Commit, with the subject `chore(ai-dlc-update): untangle core into extensions and overrides`.
3. Push with `git push -u origin <branch>`, in the background like every push. When the project's pre-push refuses,
   fix the cause on this branch, commit it the same way, and push again. With no remote, STOP and hand the operator the
   branch and its diff.
4. Read the PR's base from `scripts/ai-dlc/go/ai-dlc-update pull cut-from <branch>`. When it prints nothing, ask the
   operator for the base and never guess it. When it names a skill branch (step 1's grammar), STOP and report it.
5. Look for an open PR first: `gh pr list --head <branch> --state open`. With one, update its body by number:
   `gh pr edit <n> --body-file <file>`. With none, open it:
   `gh pr create --base <cut-from> --head <branch> --title '<the commit subject>' --body-file <file>`.
   The body is the migration plan's summary and the 7v gate's results.
6. Report the PR URL. Merge only once the PR's checks are green, and only on an operator message, typed in this session after the last push, that approves this
   PR; a pre-approval does not cover an untangle. Without one, end the turn. Before the merge,
   STOP unless `gh pr view <n> --json headRefOid` equals `git rev-parse <branch>`. If you hold the advisor tool, call it
   in a message of its own. Then merge with
   `gh pr merge <n> --squash --delete-branch=false --match-head-commit <that sha>`.

**9. Safety.** The same three recover layers: the branch, the `_divergence/` archive, and the
dry-run report — here, `untangle-plan.md`.

After the merge, the RETURN PROCEDURE in step 8 of SKILL.md returns the checkout from
`ai-dlc-update/untangle-<ts>` to the working branch, exactly as on an ordinary pull.
