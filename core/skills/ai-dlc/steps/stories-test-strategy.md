---
name: stories-test-strategy
description: Readiness check + epics/stories + sprint planning + test strategy + validation
nextStepFile_ui: ./ui-direction.md
nextStepFile_no_ui: ./implementation.md
---
<!-- STEP_LOADED_TOKEN: stories-test-strategy -->

# Stories and Test Strategy (Phase 2d-f)

**Purpose:** Implementation readiness, story creation, sprint planning,
and test strategy with full validation cycle.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step stories-test-strategy.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `2` | 2. Epics and Stories | list the story files written so far and author only the missing ones |
| `2a` | 2a. Propagate Locked Requirements to Stories | re-run the propagation over every story file and keep the stories already carrying their anchors |
| `4` | 4. Story Validation Cycle | read the newest pass file of the cycle's series in `offset`/`limit` chunks of at most 16 KB and continue at the next pass |
| `5` | 5. Test Strategy | join the test-strategy deliverable named in the snapshot's teammate rows before authoring any |
| `6` | 6. Commit Planning Artifacts | check `git status` for the planning files, then commit what is staged or unstaged |
| `7` | 7. UI Detection and Routing | read `is_ui_epic` in Sprint Context, then route |

## EXECUTION SEQUENCE

**First action of this step, before section 1:** `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file stories-test-strategy.md 'Pipeline Position'`

### 1. Implementation Readiness

Invoke `/bmad-sprint-planning intent=readiness` and do not create or modify sprint-status.yaml.
It validates that PRD + architecture have everything needed for stories. State both at the call:
the skill's full flow generates the tracking file after a PASS, and only the `readiness` intent stops at the verdict. Dispatch the `pm` (PRD gaps) and the
`architect` (architecture gaps), role-bound per Rule 19, to fix them directly
in the source artifacts. The lead owns the routing, not the edit.

**The verdict is a finding, never an operator question.** On PASS, proceed. On CONCERNS or FAIL,
write the verdict and its findings to
`_bmad-output/planning-artifacts/s<N>/implementation-readiness-stories.md`, route each finding as
above, then proceed. The gate's own "proceed anyway or fix first?" prompt is answered "fix first"
by that routing; it is never put to the operator (Rules 9/10).

### Story Routing Tags

A story's frontmatter MAY carry a **routing tag** that changes WHICH role
the lead binds when it dispatches the story, overriding the default `dev`.
This is the sanctioned way to give a story a different contract or a
different model: the model comes from the role's `aiDlcRoles` entry, not
from the dispatch call site (SKILL.md Rule 19; the dispatch guard binds the
model from `aiDlcRoles` and rebinds any call-site override back to it), so
"this story needs a different role/model" is always expressed as "route
this story to a different role file."

**Routing map (canonical — `implementation.md` binds from it at dispatch,
gate-validation Check 22 re-derives from it at the implementation gate;
add a row here, in ONE place, to add a route):**

| Frontmatter flag           | Routed role file                        | Why |
|----------------------------|-----------------------------------------|-----|
| `protected_path_editor: true` | `.claude/team-roles/protected-path-editor.md` | Editing the rulebook/governance surface needs the strictest change discipline and lead-reviewed diffs. |
| `escalate_model: true`     | `.claude/team-roles/dev-escalated.md`   | The standard Dev contract on the model and effort configured for `dev-escalated` in `aiDlcRoles`, for work that needs architectural judgment, cross-layer analysis, or an open-ended implementation approach, or whose owned paths are capital-path or high-blast-radius — the same criterion that routes a review to `code-reviewer-escalated`. |

Absent any routing tag, a story is dispatched to `dev` as usual.

**Protected-path editing** additionally uses these frontmatter fields:

- `protected_paths: [<path-glob-list>]` — list of paths the story
  edits that are in the protected-path catalog.
- `protected_path_editor: true` — routes per the map above. The
  `protected-path-editor` returns a review-ready diff the lead reviews
  before merge. The lead does NOT execute the story inline (Rule 28:
  protected-path editing is delegable) and does NOT delegate it to a dev
  teammate. Lead may invoke validation sub-skills via Skill tool per
  Rule 20.
- `single_dev_serialized: true` — when set, lead orchestration
  MUST NOT spawn parallel teammates that touch the same
  protected file; protected-path stories are dispatched one at a time
  (Rule 28, "Split dispatch", serial exception 1).

**Model escalation** uses one frontmatter field:

- `escalate_model: true` — routes per the map above to `dev-escalated`
  instead of `dev`. That role reads and follows `dev.md` in full (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) — same
  ownership boundaries and constraints — and differs ONLY in the model key
  it names. Use it for a story whose difficulty warrants the escalated
  route, and for a story whose owned paths meet the capital-path /
  high-blast-radius criterion in the routing map's row — one criterion, the
  judgment the review route applies; core names no path list, so a
  consumer's own conventions say which paths qualify. A well-scoped story
  with a precise checklist and no such path stays on `dev`. What the route
  resolves to is operator config; do not evaluate it. The tag is authored
  with the story (by PM/architect). The lead may ADD it once, before the
  story's FIRST dev dispatch (`implementation.md` "Pre-dispatch routing"),
  and never removes it, so the routing stays auditable from the persisted
  story file.

**Protected-path catalog** (default; consumers extend via
`CLAUDE.md` or a project-local override; a role whose agent definition
does not load `CLAUDE.md` Reads the project's `CLAUDE.md` explicitly,
native Read, never `ctx_*`, before applying this catalog):

- `.claude/skills/ai-dlc/SKILL.md`
- `.claude/skills/ai-dlc/steps/*.md`
- `.claude/team-roles/*.md`
- `CLAUDE.md`
- `docs/coding-conventions.md`

When a story file's `protected_paths` field intersects this
catalog, both `protected_path_editor: true` and
`single_dev_serialized: true` are MANDATORY. `implementation.md`
enforces every routing tag at dispatch time; gate-validation Check 22
re-derives the expected route from each story's persisted frontmatter
and verifies the story was serviced by the routed role (a
`protected-path-editor` spawn for `protected_path_editor: true`, a
`dev-escalated` spawn for `escalate_model: true`).

### Discriminating-AC Authoring Standard

The `code-reviewer.md` "Self-Discrimination Map" and gate-validation
Check 19 enforce discrimination for PRs that flip a CI gate or add a
detector. This standard extends the same discipline to every story's
unit and integration fixtures at authoring time: an AC that stays
green under an implementation which does not actually meet the
requirement is non-discriminating and MUST NOT be accepted.

**UNIVERSAL / EXISTENTIAL tagging.** Every acceptance criterion MUST
be tagged UNIVERSAL or EXISTENTIAL in its parenthetical; an untagged
AC defaults to EXISTENTIAL.

- **UNIVERSAL** — the property MUST hold for ALL instances of a set
  (every endpoint, every element, every call site). Verification
  requires exhaustive enumeration or a for-each assertion, AND a
  discriminating-failure fixture: a test that FAILS if the property is
  violated for any single instance. The fixture proves the assertion
  is load-bearing, not tautological.
- **EXISTENTIAL** — verification requires at least ONE instance
  exhibiting the behavior; a single witness suffices.

**One seeded fixture per routed outcome.** An AC that routes one
outcome, branch or verdict of a classification whose occurrence
depends on live data names, for each outcome it routes, a seeded
fixture at `unit` or `integration` that drives the classification to
that outcome and asserts the routing, on its own line inside the AC as
`branch_fixture: <path>::<test>`. A live read, or a human reading a
record, verifies only the outcome the live data produced; it is never
the test for an outcome the data did not produce. The AC keeps its own
layer; the fixture is additional. An AC with no such fixture is
non-discriminating, and the code reviewer classifies it under
`team-roles/appendix/code-reviewer-ac-discrimination.md`.

**LR→AC discriminating coverage (MANDATORY).** Every
`LOCKED_REQUIREMENT` (Rule 13) propagated into a story MUST map to ≥1
acceptance criterion whose test transitions PASS→FAIL when the
requirement's production code is replaced by its
degenerate-but-type-valid implementation — the minimal lawful behavior
that violates the LR while satisfying every type contract and safety
invariant. Record the mapping inline as one `LR→AC` line per locked
requirement, naming the degenerate implementation each mapped AC reds
against. An LR whose only ACs assert invariants that the degenerate
implementation also passes is NOT covered. An LR that no AC covers fails
gate-validation Check 3a, which judges coverage only. An LR covered only
by degenerate-passing ACs is rejected by QA
(`team-roles/appendix/qa-locked-requirements.md`, the
per-locked-requirement null-impl item) and classified Critical by the code
reviewer (`team-roles/appendix/code-reviewer-ac-discrimination.md`).
For any AC guarding a bound, limit, or ceiling, the AC MUST assert the
bound in the protective direction — the side that constrains the risk —
NOT merely the absence of the known failure mode; an AC satisfied by a
wrong-side bound is non-discriminating: QA rejects it
(`team-roles/appendix/qa-conditional-acs.md`, the protective-direction
check) and the code reviewer classifies it Critical.

**Cardinality-fixture sub-mandate.** Any AC asserting per-element
behavior ("per element", "per item", "per call") MUST run on a fixture
where the element count N≥2 and the elements differ in an observed
value, and MUST assert `mock.call_count` / `call_args_list` /
per-element arguments. A source-string presence check
(e.g. `assertIn("method_name", body)`) MUST NOT satisfy a per-element
AC — it passes on a single call and on a hardcoded string, so it
discriminates neither element count nor per-element values.

**Minimum-mechanism contract (Rule 26c).** This standard catches
tautological ACs that assert type-shape or symbol presence instead of
required behavior and so stay green under an implementation that does
not meet the requirement. False-positive cost is bounded: a
genuinely-covered LR flagged for a missing `LR→AC` line costs one
authoring line; a genuinely-exhaustive assertion flagged as
non-discriminating costs one fixture. Remove this standard if a static
analyzer proves per-test discrimination automatically, or if Check 19
is extended to cover every story's unit/integration fixtures.

**AC header form.** `/bmad-create-epics-and-stories` emits acceptance criteria as
unnumbered Given/When/Then blocks under a bold `**Acceptance Criteria:**` label,
carrying no `AC` token at all. Those are INPUT. When a story file is created,
re-author each block as a numbered acceptance criterion in the form below, carrying
its UNIVERSAL/EXISTENTIAL tag and its layer. A story file that keeps the raw
Given/When/Then form fails Check 31 as DISARMED — an AC the checker cannot read is
not an AC that passed, and Check 31 will not silently score it clean.

Every acceptance criterion MUST open with a header of
the form `- **AC<n> (<tags>).**` or `- **AC<n> — <title>.**`, where `<n>` is
a decimal ordinal optionally suffixed with one lowercase letter (`AC1`,
`AC4a`). One AC per header, and each label once per story. The AC's strategy
id is `ST<N>-<epic>.<story>-AC<label>` (`ST324-1.3-AC2`, `ST324-1.3-AC3a`),
named by its story and its own label. The header carries the AC; every following
line up to the next AC header or the next markdown heading belongs to it.

Each story file carries exactly one Acceptance Criteria section, opened by
either form `scripts/ai-dlc/go/ai-dlc check ac-falsifiability` Check 31 accepts, and
each matched on the whole line (stricter than Check 31's prefix trigger):
- a markdown heading of any level, `#` to `######`, in any case, with optional
  `**` bold and a trailing `:`;
- the bold label alone on its line, in any case, with the `:` inside or outside
  the bold (`**Acceptance Criteria:**`, `**Acceptance criteria**`,
  `**Acceptance Criteria**:`), which takes the level of the nearest heading above
  it.
`## Acceptance Criteria Evidence`, `## Acceptance Criteria Verification`,
`## Acceptance Criteria (cont.)` and `**Acceptance Criteria Evidence:**` are not
that section. Acceptance criteria are read only under it, up to the next
heading of the same or a shallower level (a label with no heading above it ends
at the next heading of any level); a deeper heading stays inside the section. An
AC-form line anywhere else (`## Deferred ACs`, `## Dev Agent Record`, a
restatement) is a record and mints no strategy id.
`scripts/ai-dlc/go/ai-dlc strategy rows` refuses (exit 1) a story with no such section,
with two (a heading and a label count as two), with no acceptance criterion
under it, or with one AC label twice under it.

`scripts/ai-dlc/go/ai-dlc strategy rows`, Check 31, gate Check 21 and the
handoff Kind check read a line inside a fenced block as none of the
headings, labels, AC headers or rows above; inside an AC it belongs to that
AC. A fence never closed is refused, naming the line that opened it. The
fences are those of FINDING GRAMMAR in
`scripts/ai-dlc/go/internal/round/merge_adv_grammar_decide.go`.

A single declared form is what lets Check 31 read acceptance criteria
without guessing. A story that declares acceptance criteria and presents
none in this form FAILS Check 31 as DISARMED — an AC the checker cannot
read is not an AC that passed.

**Falsifiable-predicate mandate.** An acceptance criterion MUST NOT state
its verification predicate with a qualifier that names no bounded set.
The terms below are FORBIDDEN in acceptance-criterion text — each names a
standard no verifier can fail, so an AC carrying one is green on sight:

<!-- AC_UNBOUNDED_TERMS v1 -->
exhaustive, exhaustively, comprehensive, comprehensively, definitively,
thoroughly, adequately, sufficiently, appropriately, robustly,
as needed, as appropriate, where appropriate, all relevant, if necessary
<!-- AC_UNBOUNDED_TERMS_END -->

Replace the term with the set it stands for: the enumerated members,
their count, and an assertion that the OBSERVED set EQUALS that
enumeration. Two constructions do NOT satisfy this mandate: a set the AC
describes but does not list, and a count the AC states but does not tie
to named members.

An AC whose set cannot be enumerated at authoring time carries
`falsifiability_waiver: <what is unbounded, and why it cannot be
enumerated>` on its own line inside that AC. Check 31 prints every
waiver it reads; a waiver suppresses the FAIL, never the report.

An AC with a dated earliest run time carries `run_not_before: <ISO-8601 UTC>`
on its own line inside that AC, and an AC planned for deferral carries
`defers_to: CO-S<N>-<descriptor>` on its own line.

Run `scripts/ai-dlc/go/ai-dlc check ac-falsifiability <story-file>` at
authoring time — it is the same enforcer Check 31 runs, and a term
rewritten here costs one word where the same term costs a story gate.

**Prior-evidence citation.** An AC that consumes a value, fixture,
baseline, or measurement produced BEFORE this story MUST cite it as
`prior_evidence: <repo-relative-path>[:<anchor>]`. Naming the producing
story, sprint, or measurement in prose is NOT a citation: prose names a
claim, a path names a retrievable artifact.

**Minimum-mechanism contract (Rule 26c).** This mandate catches an AC
whose predicate has no failing case, so the gate reading it records PASS
for a verification never performed, and an AC citing prior evidence that
is not retrievable at verification time. False-positive cost: an AC using
a forbidden term over a set it does enumerate costs one word rewritten; a
`prior_evidence:` typo costs one path correction. Remove this mandate when
Check 3a's adjudicator is required to construct and record a concrete
failing case per AC, which subsumes both halves.

### Layered AC Verification Accounting

Every story acceptance criterion carries exactly one layer below, and
an AC at any layer other than `not_applicable` MUST be verifiable at
that layer. Layer enum (story-frontmatter optional field
`layered_ac_count` records counts per layer):

- `unit` — function-scope test, no I/O, mocks for deps.
- `integration` — multi-component test, real local deps, no
  network beyond fixtures.
- `e2e` — full-stack against deployed dev environment.
- `live_ops` — verifies live production system state via
  read-only API/SSM/dashboard observation; mutations require
  operator approval, or a timed decision naming the mutation, per the "Project Operations Protocol" section of
  the project's `CLAUDE.md`, which a role whose agent definition does
  not load `CLAUDE.md` Reads explicitly (native Read, never `ctx_*`).
- `manual_operator` — requires human action (operator-executed
  runbook step, deploy verification, visual inspection).
- `not_applicable` — an AC that the story's own recorded decision
  makes not applicable. It counts toward the sum below and owes no
  verification at any layer. The AC carries, on its own line inside
  the AC, `prior_evidence: <path>[:<anchor>]` citing the recorded
  decision it rests on; gate-validation Check 31 resolves that path
  and anchor.

For every story, sum `layered_ac_count` values MUST equal
`acceptance_criteria` count. The `gate-validation.md` Check 11
"Smoke test coverage" reads layer tags to verify test type
matches change type — layered AC tags feed Check 11 evidence.

**A test double is named with what it changes.**
An AC verified at `unit` or `integration` against a double standing in for an external system names the double and every request field it rewrites, drops or defaults relative to the request the code sends.
Where it names at least one field, the story carries one `live_ops` AC that observes, read-only, the real system's handling of exactly those fields; the AC's own layer does not change.
That `live_ops` AC is listed in the story's `deferred_acs` at gate 3 with a `deploy-pending` predicate unless gate 3 recorded the real system's response to it, so `deploy-validate.md` §4b owes its discharge.
The closing writer copies the ids into `deferred_acs` (`qa.md` Deferred-AC discharge predicate), and `scripts/ai-dlc/go/ai-dlc sprint check` reports each one still owed to §4b.

**A new chain or external network gets one read-only simulation per request kind.**
A story whose code sends signed or state-changing requests to a chain or external network that no earlier deployed sprint sent to carries one `live_ops` AC per request kind, enumerated from the code paths that send them.
Each such AC is a read-only simulation of that exact request against the real target, one that changes nothing, recorded with its response, and it names its precondition on the target (a position that exists, an allowance, a router configured).
A kind whose precondition is unmet at gate 3 is listed in `deferred_acs` with the simulation as its predicate and discharged at `deploy-validate.md` §4b once the precondition holds.
A kind whose precondition cannot be met this sprint carries `defers_to: CO-S<N>-<descriptor>` on its own line inside that AC.
The simulation of a request kind runs and its response is recorded before the first real request of that kind reaches the target, including a request an operator action the lead enables would send; a kind whose precondition is unmet stays disabled on that target until its simulation is recorded.

**Minimum mechanism (Rule 26(c)).** Failure caught: an AC passed against a test double that dropped a request field the real external system rejects, and a signed request first sent to a new chain failed in production for a precondition no AC had observed. False-positive cost: one `live_ops` AC per named double and one per request kind, each a read-only observation the story would otherwise run by hand after deploy. Removal condition: retire once the gate-3 adjudicator diffs every double's request against the request the code sends and records the real target's response to it.

**A config leaf or threshold on a money path, in Rule 11(a)'s operator-owned value class, is read from live configuration.**
An AC, trace or simulation that uses such a value uses the value the target's live configuration resolves, read when the AC is written and again when it is run, never a repo default or an intended value.
Where the live value cannot be read, the AC names as its discharge predicate the read of that value from the running system (`qa.md` Deferred-AC discharge predicate), and the closing writer lists it in `deferred_acs` for `deploy-validate.md` §4b.
`deploy-validate.md`'s "Config-gated feature activation check" is the deploy-time form of this rule.

**A canonical run the requirement makes unmakeable is waived at planning.**
A story whose own requirement leaves no canonical full collection to run carries a `## Canonical-run waivers` section from planning, one line per waiving AC: `- **<AC-id>** waives the canonical run: <reason>`.
Write it before §4 stamps story provenance: `scripts/ai-dlc/go/ai-dlc provenance stamp` hashes the story body, and an entry written once implementation starts is not in the story at the base the gates read it at.
QA then writes `Canonical run: none, <AC-id> waives it`; the gate accepts it only when the story at that base carries the entry.
The section is never `## Deferred ACs`, which belongs to the closer and to `deploy-validate.md` §4b.

**Revise `carry-over-single` before any of its intensity gates in this step.**
If actual story count exceeds 2 at `stories-test-strategy`, intensity MUST be
revised upward: to `full` when 3 or more stories touch service code paths,
otherwise to `standard` (Rule 8). Record the revised value with
`scripts/ai-dlc/go/ai-dlc snapshot update --set validation_intensity <value> 'Sprint Context'`
before the first gate.

The story gate's Check 24 run refuses a `carry-over-single` declaration with more
than 2 story files in `stories/`, or on a variant that is not `carry-over`, and
reads the revised value from the pipeline snapshot.

**Intensity gate for carry-over-single.** When
`validation_intensity == carry-over-single`, skip `/bmad-create-epics-and-stories`
and create stories directly from carry-over items. The carry-over-evaluation
step already scoped and validated items; the epics/stories sub-skill adds
overhead without value for ≤2 stories.

### Story-Authoring Pre-Flight Checklist

Before creating any story file, verify:

**(a) Framework-import inspection.** For every test framework prescribed in
story ACs, the framework's presence in the codebase MUST be verified before
the AC is written. Dispatch an `analyst` (role-bound per Rule 19) to grep for
each framework's import/config and return a `{framework: present|absent}`
map; the lead consumes the map when authoring/fixing ACs. Absent framework =
AC unimplementable as written → fix the AC or add a setup story.

**(b) Role-file/step-file existence verification.** For every
`.claude/team-roles/<role>.md` and `.claude/skills/ai-dlc/steps/<step>.md`
referenced in story dispatch plans, verify the file exists on disk.
Missing role/step file = dispatch will fail silently.

### Strategy Test IDs Table

Each story file carries a `## Strategy Test IDs` table, one row per strategy test id
that names the story, and one row per case letter when the strategy row lists
lettered cases `(a)`, `(b)`, …:

| Strategy id | Case | Kind | Resolves to |
|---|---|---|---|

`Kind` is exactly one of `test`, `predicate`, `deploy-time`;
`scripts/ai-dlc/go/ai-dlc strategy handoff-check --story <that story file>` refuses any other value in that story alone. A `test`
row's `Resolves to` is the collectable test node id
(`<path>::<test name>`); a `predicate` row's is the shell predicate that
discharges it; a `deploy-time` row's is the deploy-validate step and the
probe that discharges it. `Case` is the letter, or `-` for an id with no
lettered cases. `strategy bind` (§4 and §5) writes the first two columns; the dev
writes the last two before QA handoff. A case letter with no row, or a
`test` row whose node is not on disk, fails gate-validation Check 21.

### Rename Verification

A story that renames or RE-POINTS an identifier, constant or path enumerates
its references with `git grep -n <old name>` and `git grep -n <new name>` over
the whole repository, every hit with a disposition, and a control: one
identifier the same command must find, with its non-zero count. A re-point
story's consumer list is this output, never a list recalled from the diff. A
rename of a test node re-binds every `## Strategy Test IDs` cell naming the old node,
across all story files, not only this story's; a fix that renames one
at sprint-review owes the same re-bind.

### Story-AC Out-of-Scope Declaration Rule

When a Day-0 survey enumerates more targets than the selected lane
covers, the story MUST include an explicit out-of-scope-declaration
AC naming uncovered targets verbatim. This prevents surprise gaps at
gate review where the reviewer discovers that "all targets handled"
was never an AC — it was an assumption. The out-of-scope AC is
verified at gate by confirming the named targets were not modified.

### AC Precision for Smoke Checks

Smoke-test ACs MUST use the phrasing "Check N MUST produce PASS"
rather than "zero SKIPs on Check N." SKIP is a legitimate status
for checks that do not apply to the current gate phase. Conflating
SKIP with FAIL produces false gate failures. The gate log records
PASS/FAIL/SKIP per check; the AC must target PASS specifically.

### 2. Epics and Stories

Invoke `/bmad-create-epics-and-stories` — break work into prioritized
stories with clear acceptance criteria. Four things MUST be supplied explicitly;
none of them can be left to the skill's own resolution:

- **The PRD path, named.** Its discovery globs are `{planning_artifacts}/*prd*.md`
  and `{planning_artifacts}/*prd*/index.md` — non-recursive, with no
  disambiguation rule when more than one matches. The per-sprint working files
  sit under `s<N>/`, out of a non-recursive glob's reach, so they cannot collide
  with it; the durable area root still holds several PRD-named files
  (`prd.md`, `prd-history.md`, `review-consolidation-prd.md`, …) and the skill
  would still pick among them arbitrarily. Name the file.
- **A sprint-scoped output path.** Its default is a single fixed
  `{planning_artifacts}/epics.md`, and no step checks whether that file exists.
  Writing there overwrites the previous sprint's epics silently. Direct it to
  `{planning_artifacts}/s<N>/epics/epics.md`.
- **The spec package and the architecture spine, by path.** Its step 1 lists
  `architecture.md` as a required prerequisite and mines it for additional
  requirements; `SPEC.md` and the spine appear in none of its search patterns, so a
  project carrying a spec layer cannot satisfy that prerequisite as written.
- **A facilitator, not a fire-and-forget dispatch.** Every one of its step files
  opens with "NEVER generate content without user input" and "YOU ARE A
  FACILITATOR, not a content generator", and it halts at nine interactive menus. It
  has no headless mode and no flag that relaxes this. The lead drives it and answers
  its gates; do NOT dispatch it and walk away expecting a finished artifact. This is
  the opposite of `bmad-spec`, whose default invocation IS headless.

**Its `FR Coverage Map` is NOT a traceability surface.** The strings `CAP` and
`LR-` appear NOWHERE in that skill — not in `SKILL.md`, not in `customize.toml`,
not in either template, not in any step file. Its instructed output is literally
`FR1: Epic 1 - [Brief description]`, which drops both the capability and the
locked-requirement linkage. Whether a run preserves richer FR labels is the
author's discretion, not the skill's behaviour. Never build a check on that map:
gate-validation Check 30 reads the capability citation off `prd.md`'s own FR
entries, which ai-dlc authors and can therefore mandate.

**Per-epic part agents close their part with `round mark`.** When the lead splits the
epics (Rule 28 "Split dispatch"), one agent writes each epic into
`{planning_artifacts}/s<N>/epics/part-<n>.md`, and each part agent's last act is
`<lead engine>/go/ai-dlc round mark <part path> stories-epic-<n> pm none findings=0`,
never a hand-appended `seat-complete:` line; the lead's join beat passes `--complete`
(`_gate-procedures.md` "Validation cycle" item 1; `pm.md`'s close instruction). A part
edited after its mark, by anyone, is marked again with the same `round mark` call before
any `--complete` join reads it. `<lead engine>` is the lead checkout's `scripts/ai-dlc` path
your brief carries when you run in a worktree, where a relative `scripts/ai-dlc` would resolve to an older engine; run the call from it, never from your worktree. In a worktree `scripts/ai-dlc` is that worktree's engine, not the lead's: if you run in a worktree and your brief gives no `<lead engine>` path, stop and tell the lead to add the `<lead engine>:` line and nothing else. In the primary tree `scripts/ai-dlc` is the lead's engine.

- For **feature**: create stories for the new feature ONLY. Include
  migration/refactoring stories if architecture needs changes.
- For **brownfield-a**: create stories for REMAINING work only. Do not
  create stories for already-completed features unless flagged for rework.
- For **carry-over**: create stories from the carry-over items that
  passed evaluation. The carry-over-evaluation step scoped and validated
  the items; this step creates the actual story files with full ACs.
- Order dependencies explicitly, by kind. Reference existing stories by ID.
  - CONTENT (gate 1 reads the predecessor's output): write `needs_tip: [<story>, ...]` in the story's frontmatter.
  - MERGE-ORDER: write nothing.
  - ANCESTRY CHECKED AT A GATE (an AC requires a predecessor's merge to be an ancestor of the branch): write `needs_tip: [<story>, ...]`; the successor is cut from the predecessor's tip.
  - NONE (a shared file, an either-order chain, an order left to the lead): write nothing.
  The tip rules are in `_dispatch-protocol.md`.

**Multi-sprint phasing check (Rule 14).** Make it once `s<N>/epics/epics.md` names every story of the work, and
before any story file is written. When the story count exceeds what can be delivered in a single sprint
(typically 3-5 stories), or when risk assessment suggests phasing, split the work into sprints autonomously:

1. Give each sprint a boundary that delivers standalone value, and record the phasing rationale and the
   boundaries in `s<N>/epics/epics.md`, which keeps every story.
2. This sprint is `<N>`. Number the later sprints in a row from `<N+1>`. For each later sprint `<M>` write
   `_bmad-output/planning-artifacts/s<M>/locked-requirements.md`: one closed `LOCKED_REQUIREMENTS` block in the form of
   `steps/discovery.md` §4a, holding a byte-identical copy, LR id included, of each bullet of
   `s<N>/locked-requirements.md` that sprint `<M>` delivers. Leave `s<N>/locked-requirements.md` whole.
3. Check that every bullet is delivered by sprint `<N>` or stands in a later sprint's file. A bullet of which
   several sprints deliver a part stands in the file of each, and the last of them owes the whole bullet.
4. Write story files for sprint `<N>` only. A later sprint's story files are written in this step when that sprint
   begins, after `scripts/ai-dlc/go/ai-dlc deploy route next` (`deploy-validate.md` section 7).

A later sprint is PLANNED while its `locked-requirements.md` is there and no `sprint-status.yaml` holds the sprint.

**In a sprint that was planned this way,** give the skill, beside the four things above, the epics file of the
sprint in which the plan was made and the production validation checkpoint of each earlier sprint of the plan. It
writes the stories that deliver this sprint's `locked-requirements.md`. When this sprint must split again, move
bullets into the next planned sprint's file; make a new file only after the last planned number.

**Withdrawing a planned sprint is the operator's decision.** Each bullet that only the withdrawn sprints' files hold
and that is not delivered first gets a Tier 1 `HARD_BLOCK` with the operator's recorded disposition, as a deferred bullet
does (`deploy-validate.md` section 5). Then remove, for the withdrawn sprint and every planned sprint after it, its
`locked-requirements.md` and what an undone `deploy route next` left of the copies: `_bmad-output/specs/s<N>/` and
`_bmad-output/planning-artifacts/s<N>/architecture-spine/`, `<N>` here being the number of the withdrawn sprint.

### 2a. Propagate Locked Requirements to Stories (Rule 13)

**Every story's frontmatter carries `id: S<N>-<epic>.<story>`**, `<N>` being the
sprint id: the file's line 1 is exactly `---`, the `id:` line stands before the closing `---` with a
blank after the colon, and no two story files share `<epic>.<story>`.

**Every story MUST carry a `capabilities:` frontmatter field** listing the
`CAP-<n>` identifiers it delivers, e.g. `capabilities: [CAP-3, CAP-7]`. A capability
inserted without renumbering carries a single lowercase suffix — `CAP-1a` — and is cited
in that exact form.
That field is the only mechanical link from a story to the spec; without it
the story's place in the chain
`LOCKED_REQUIREMENTS → CAP-<n> → FR-<n> → AC → test` is prose.
Gate-validation Check 30 FAILS a story missing the field, and FAILS one
citing a `CAP-<n>` that `SPEC.md` does not define — capability IDs are never
renumbered, so a dangling reference is a typo or a stale copy, never a
renumbering.

**A story that genuinely delivers no capability declares that, rather than
leaving the field blank.** `capabilities: []` on its own is an unexplained
claim about the chain, and Check 30 FAILS it as one — distinctly from a story
that carries no field at all, because those are different defects with
different remedies. Say why instead:

```
capabilities: []
capabilities_rationale: pipeline-infra only; implements no spec capability
```

That is a declared disposition, recorded in the gate log as a note. It is the
same shape as Check 33's `NOT-IN-SCOPE` line: an explicit, visible, per-item
disposition, which beats a blank nobody has to account for.

For each story created, propagate the relevant locked requirements from
the PRD's `LOCKED_REQUIREMENTS` block into the story file. Each story
gets its own `LOCKED_REQUIREMENTS` block containing only the requirements
that story is responsible for delivering. The story block must also
include:
- Source reference (carry-over item #, user input quote, escalation spec)
- Which PRD requirement(s) this story satisfies

Stories that do not trace back to a locked requirement (e.g., pure
technical stories, migration stories) do not need the block.

**Full-text claim vs. load pointer (Check 3b).** Inside the block,
distinguish two citation forms — they are NOT interchangeable:
- `full_text_source: <artifact>:<anchor>` — asserts the verbatim
  requirement text lives at this anchor. The artifact MUST be the
  byte-verbatim **source of record** —
  `_bmad-output/planning-artifacts/s<N>/locked-requirements.md`, where §4a
  writes the block — NOT a condensed index. `gate-validation.md`
  Check 3b (`scripts/ai-dlc/go/ai-dlc check locked-anchor`) byte-verifies that
  every bullet in the block is present verbatim at the cited anchor and
  FAILS the gate on a mis-anchored or summarized claim.
- `requires_context: <artifact>#<anchor>` — a dev-time load pointer.
  Honest cite-by-reference; the bullets under it are never byte-matched.
  Use this (not `full_text_source:`) when the block text is an abridged
  restatement and the full text is loaded from the brief at
  implementation time. **The pointer is still resolved**: Check 3b fails
  the gate when the artifact or the anchor is not there. Write an anchor
  that is a LITERAL PRESENT IN THE TARGET (a heading's own text, an
  `LR-` id, or a `<start>-<end>` line range) — a GitHub slug such as
  `#probe-1` matches neither the heading it was derived from nor any
  literal in the file, and is the measured way this dangles.

Do NOT cite a condensed index (e.g. `prd.md`) as `full_text_source`
"for full text" — the PRD's LR entries are §2a-propagated, and
`s<N>/locked-requirements.md` is the byte-verbatim source of record for a
locked requirement.

**The spec layer does not add an anchor target.** The accepted sources are the
ones `scripts/ai-dlc/go/ai-dlc check locked-anchor` enumerates and it is the authority on that set:
the sprint's `locked-requirements.md`, the legacy `product-brief.md`, and
`carry-over-backlog.md` for a quoted closure condition. A spec artifact is not
among them. Locked-requirement text originates in the sprint slot, written by
`discovery.md` §4a; the spec is DERIVED from it, so a spec artifact is a
downstream restatement — the same category as `prd.md`, which is already
forbidden here. Cite the spec with `requires_context:` when a dev needs it
loaded.

**A CROSS-SPRINT ANCHOR IS LEGAL, AND THE ANCHOR IS WHAT PICKS THE SLOT.** Rule 13
makes locked requirements cumulative, so a story can honestly cite a requirement
locked in an earlier sprint. Write the anchor as that sprint's id —
`full_text_source: locked-requirements.md:LR-S299-4` from a story in `s302/` — and
Check 3b reads `s299/locked-requirements.md`, **before** the story's own slot, which
would otherwise shadow it by basename. Nothing else changes: the bullet is still
byte-matched against the window the anchor names, so a summarized cross-sprint
propagation fails exactly as a same-sprint one does.

**Prefer re-extracting to citing across sprints.** `discovery.md` §4a extracts from
carry-over items into THIS sprint's block, and `carry-over-evaluation.md` routes them
there, so a carried requirement normally appears verbatim in the current sprint's
file and the citation is local. The cross-sprint form exists because the corpus
already contains cross-sprint `LR-S<n>-` references — **260 of 4019 on the reference
consumer**, against **0 of 62** in anchored citations — so the first one anchored
would otherwise have been rejected for the wrong reason.

**`product-brief.md` is still ACCEPTED and is on its way out.** It is the legacy anchor:
§4a writes each sprint's block to its own slot rather than appending it to the durable
brief, and stories written before §4a wrote to the slot cite `product-brief.md` — 31 of 62
anchored citations on the reference consumer, all resolvable and none defective.
`scripts/ai-dlc/go/ai-dlc check locked-anchor` accepts it and reports how many claims are still at the legacy name, so the migration is something
a run measures rather than something an operator estimates. **Write new citations against
`locked-requirements.md`.**

`SPEC.md` is the worst possible anchor: `bmad-spec` is its sole writer and
re-renders it from `.memlog.md` on every run, so an anchor there holds until
the next derive and then either reports a drift that never happened or passes
against reworded text. `scripts/ai-dlc/go/ai-dlc check locked-anchor` already refuses any
`full_text_source` that is not the source of record, so this needs no new
rule — it is stated here only so nobody adds one.

**Category error to avoid.** Context/tool thresholds (e.g. the ctx
`INTENT_SEARCH_THRESHOLD`, which auto-indexes tool output above ~5KB)
gate what re-enters the **conversation** on an intent-bearing tool
call. They NEVER gate what is written to a file. Never truncate,
summarize, or otherwise shape a story's inlined requirement text to
"stay under" a tooling threshold — the threshold does not apply to
file writes, and the degraded artifact FAILS Check 3b.

### 2b. Propagate Architecture Refs to Stories (Rule 25(b))

For each story created, add an `architecture_refs:` frontmatter field — the
list of `docs/architecture.md` section anchors (or exact heading titles) that
story's implementation and NFR validation need. Populate it here, at authoring
time, where the architecture design is fresh and the touched sections are known
(the party-mode SM+Architect walk in step 4 refines it). This field is the
**slice target** the dev and qa role contracts read instead of whole-reading the
architecture doc (`dev.md`/`qa.md` Context Loading), per Rule 25.

- Each entry is a section anchor/title that exists in `architecture.md` (or its
  regenerated `docs/architecture-index.md`). Verify each referenced section
  exists — a dangling ref sends dev/qa to `architecture-index.md` to relocate,
  or (worst case) back to a whole-read.
- A story that genuinely needs no architecture context (e.g., a doc-only fix)
  sets `architecture_refs: []` explicitly — an empty list is a positive signal,
  not a missing field, and tells dev/qa to skip the architecture read entirely.
- Stories touching cross-cutting NFRs may list the current-state head anchor
  plus the specific NFR section(s).

**Gate-2 HARD GATE mapping.** Before authoring a story, read each HARD GATE item line AND that item's sub-bullet lines (the indented `- ` lines under it, each with its indented continuation lines, up to the next unindented line), not whole files, from the installed `team-roles/qa.md` and from every consumer `extensions/roles/qa-*.md` and `overrides/team-roles__qa__*.md`, by running `find .claude/team-roles .claude/skills/ai-dlc -type f \( -path .claude/team-roles/qa.md -o -path '.claude/skills/ai-dlc/extensions/roles/qa-*.md' -o -path '.claude/skills/ai-dlc/overrides/team-roles__qa__*.md' \) -exec awk 'FNR==1{p=0;c=0} /^- \[ \] \*\*.*\(HARD GATE/{p=1;c=0;print FILENAME":"FNR":"$0;next} /^[^ \t]/{p=0;c=0} p&&/^[ \t]+- /{c=1;print FILENAME":"FNR":"$0;next} p&&c&&/^[ \t]+[^ \t]/{print FILENAME":"FNR":"$0}' {} +` from the consumer root, and map each triggered item or triggered sub-bullet to an AC or a strategy row; an unmapped triggered item blocks story authoring.

### 3. Sprint Planning

The lead, not `/bmad-sprint-planning`, writes the sprint into the sprint-status yaml, by these calls
and never by hand. Each call writes every canonical copy:

1. Once: `scripts/ai-dlc/go/ai-dlc sprint set --planned-close <YYYY-MM-DDTHH:MM:SSZ>`, the time in UTC.
2. Once for each story file of the sprint: `scripts/ai-dlc/go/ai-dlc sprint set --story <story file> --add`.

When a call is refused, run the command it prints, or fix what it names and run the call again.

**Intensity gate for carry-over-single.** When
`validation_intensity == carry-over-single`, skip `/bmad-sprint-planning`
and place all carry-over stories in a single sprint. Carry-over items are
already scoped and ≤2 stories are trivially plannable; the sprint-planning
sub-skill adds overhead without value. Proceed to Story Validation Cycle.

Invoke `/bmad-sprint-planning intent=readiness` and do not create or modify sprint-status.yaml.
It is the post-epics readiness gate: it validates the PRD and architecture against the epics and
stories authored above. State both at the call: the skill's full flow generates the tracking file
after a PASS, and only the `readiness` intent stops at the verdict. A CONCERNS or FAIL verdict is a finding, never an operator question: route each finding to
the `pm` or the `architect` as §1 does, then re-invoke ONCE after they land; a second CONCERNS or FAIL verdict is a HARD_BLOCK the lead routes.

When the work was split in section 2, state at the call which stories this sprint files, and which requirements
another sprint of the plan delivers: a later one by its `s<M>/locked-requirements.md`, an earlier one by its production
validation checkpoint. Give the epics file of the sprint in which the plan was made.

### 3a. Fold a Defect into This Sprint

**A defect folded into this sprint — by `route-fresh-start.md` Step 4's mixed-defect
MUST-ASK or by operator direction — is triaged, not written straight into a
story.** For each one:

**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/bug-investigation.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
sections 0–4 for that defect, §2c's adversarial verification of the root-cause
claim included, then resume here at section 4. A defect that `route.md` already
took through sections 0–2c runs sections 3–4 here.

Sections 5 (Sprint Setup) and 6 (Gate Validation and Proceed) of
`bug-investigation.md` are NOT run: this sprint already exists and this step
owns its gate. The fix story that section 3 writes lands in this sprint's
`stories/` directory, and its one-shot is the per-bug
`s<N>/bug-fix-oneshot-<slug>.md`. That story is a **folded bug-fix story** for
the rest of this step and for gate-validation Check 17. A story named only by a
legacy `s<N>/bug-fix-oneshot.md` is NOT folded and stays in the cycle below.
`bug-investigation.md` §4's fold architecture dispatch applies to every folded
story. Check 17's fold architecture gate owns the residue it writes. This step's
gate runs both halves of Check 17's bug-fix arm on the story, before any dev
dispatch; every later implementation gate runs Check 17's implementation gate
arm for it instead, which omits the cross-check.

After `bug-investigation.md` section 3 has written its fix stories, the lead adds their entries, one
call for each fix story's file: `scripts/ai-dlc/go/ai-dlc sprint set --story <story file> --add`.

### 4. Story Validation Cycle (Rule 8)

Run the validation cycle (`_gate-procedures.md`, "Validation cycle") on the
sprint's stories — its passes use the **Adversarial review dispatch** and
**Adversarial repair dispatch** sub-routines. Parameters:
- **party-mode seats / subject:** SM, Dev, Architect, TEA (seat word `stories`) — every story: every
  acceptance criterion, every edge case, every dependency. `stories/` is a files-axis
  subject (Rule 28, "Split dispatch"), so the round, each review pass and each repair
  are sharded per story ordinal plus ONE cross-story part (one per seat in the round), as the "Validation cycle", "Adversarial
  review dispatch" and "Adversarial repair dispatch" sub-routines say. Elicitation is sharded per
  story ordinal plus ONE cross-story part briefed with every ordinal (`cross.md`), as the
  "Validation cycle" item 2 says. Their joins are
  `scripts/ai-dlc/go/ai-dlc round merge adversarial` and `scripts/ai-dlc/go/ai-dlc round join`.
- **source-fidelity check:** for each story derived from a carry-over item or user
  instruction, verify every AC preserves the specific details from the source.
- **strategy tables:** before each review pass's dispatch the lead runs
  `scripts/ai-dlc/go/ai-dlc strategy bind --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories`,
  with `--letters` as §5 says and the same ones every time, but for a criterion edited since the last bind,
  whose value is decided again from its new text. After a repair of a story whose series met, drop the earlier
  `--letters` values and give one for each criterion whose table rows carry case letters: its count of rows
  as the table stands. So the reviewed bytes hold each story's
  `## Strategy Test IDs` table. After the bind and before the pass, the lead runs
  `scripts/ai-dlc/go/ai-dlc provenance stamp --strip <the series' story files>`, a folded bug-fix story left
  out, as in the stamp.
- **strategy values after a restore:** after a restore for a `REVERT_REPAIR` record, take each `--letters` value from the restored story's own
  `## Strategy Test IDs` table: its count of rows for that criterion.
- **adversarial focus:** missing acceptance criteria, untestable criteria, scope
  creep, missing NFRs, and over-engineering (Rule 26: ACs demanding mechanism no
  locked requirement needs — propose removals).
  Empty `Kind` and `Resolves to` cells in a `## Strategy Test IDs` table are expected at this stage.
- **`Seam D` label:** `stories-test-strategy adversarial pass <N>`.
- **changelog:** each repair pass writes its changelog entry into each story file it edits, so the
  next pass reviews it. When one story's repair is sharded by section, the lead appends that story's
  entry after the join and after the serial remediator, never between them, and before the next pass.
- **on convergence:** stamp story provenance (below). Nothing is appended to a story file after the
  terminal pass except by a recorded repair.

**Minimum mechanism (Rule 26(c)).** Failure caught: per story, the party round catches AC and
edge-case defects no later pass raises; the cross-story party catches a defect between stories,
such as a funds destination one story sets and another sweeps; sharded elicitation catches what
one voice over every story misses, such as an uncapped mint through a raised wallet read, where
a single voice found at most one unique defect. False-positive cost: for the party round, one
agent per (seat, story ordinal) and one cross agent per seat; for elicitation, one agent per
story ordinal and one cross-story agent; and their repairs. Removal condition: measured
sprints in which a round carries no unique MAJOR or CRITICAL catch that survives to the shipped
stories.

A SPEC.md or sprint artifact whose series already stamped MET and that this step must change is
amended by `_gate-procedures.md`'s amendment procedure, never edited in place.

**A folded bug-fix story (§3a) is NOT a subject of this cycle.** It keeps the
one-shot `bug-investigation.md` §4 ran on it and its `bug-story-provenance`
block, and it never enters convergence. Leave it out of the reviewed set and out
of the `--series` stamp below: the series' `artifact_sha` is taken over the
stories it reviewed, so a folded story inside that set moves it on every edit and
re-opens the series at its next pass (Check 24 arm J). Check 17 routes it to its bug-fix arm by the
`artifact:` field of its per-bug `s<N>/bug-fix-oneshot-<slug>.md`, and by no
other file.

   **Stamp the terminal-pass provenance block onto every story except a folded
   bug-fix story — MECHANICALLY,
   never by hand.** Check 17's story-readiness gate requires a
   `SKILL_INVOCATION_PROVENANCE` block on each story file. Do NOT transcribe it
   "per precedent" — that is how it drifted (one sprint carried `artifact_sha`,
   the next did not, each with a different free-text comment). Run:

   `scripts/ai-dlc/go/ai-dlc provenance stamp --series
   <this-sprint's-stories-adversarial-pass-prefix> <story-file>...`

   It reads the TERMINAL convergence pass (the single source of truth), copies
   every batch-invariant field verbatim, computes each story's `artifact_sha`,
   and writes a schema-conformant block — idempotently. An unsharded terminal pass
   carries `tool_use_id: NOT_ACCESSIBLE`, which the stamp refuses. Take the id from the
   `tool_use_id` of that adversary's row in `_bmad-output/spawn-ledger.jsonl`, the row
   whose `tool_use_id` is the `toolUseId` in `agent-<agentId>.meta.json`
   (`_gate-procedures.md`, "Bounded-join beat"), or from the session transcript, and
   pass `--tool-use-id <toolu_...>`; the writer backfills the terminal pass too,
   so it is corrected once at the source. You author nothing; the gate's
   `provenance stamp --check` re-derives the same block and fails on any drift.
   **Then immediately proceed to Test Strategy:**

### 5. Test Strategy

**WRITE PATH — `_bmad-output/planning-artifacts/s<N>/test-strategy.md`**, where `<N>`
is `sprint_id` from the pipeline snapshot's Sprint Context (resolved at `route.md`
Step 6). **The stamp is the DIRECTORY, not the basename** (`artifact-path-grammar.md`
rule 2). The sub-skills below are told this path; whatever default they carry is
overridden by it.

**This step once prescribed NO path at all, and the consumer filled the gap for
72 sprints.** The reference consumer's own convention was
`test-strategy-sprint-<N>.md` at the area root — a per-sprint artifact spelling its
sprint in the basename, which rule 2 forbids and which the s<N>/ migration renamed to
`s<N>/test-strategy.md` for s134 through s297. One copy was left at the area root and
its own H1 reads `# S272 Sprint Test Strategy`: one sprint's document standing in as
the durable one, 29 sprints stale, and it is what
`codebase-inventory.md`'s artifact audit and `bug-investigation.md`'s context load
both read. **An unprescribed path is not a wrong path — it is the author choosing,
every sprint, with nothing to be consistent with**, which is the same finding item 23b
made about this pipeline's consolidation byproducts.

**Intensity gate for carry-over-single.** When
`validation_intensity == carry-over-single`, skip `/bmad-testarch-test-design`
(in step 1 below) and derive the test strategy directly from the story
acceptance criteria. Test strategy for ≤2 already-scoped stories is
covered by the story validation cycle; the TEA sub-skill adds overhead
without value. Still run the step-2 adversarial review on the derived
strategy.

**The stories converge before the strategy is drafted.** Do not write the first draft of `test-strategy.md` until the
highest-numbered `_bmad-output/planning-artifacts/s<N>/stories-adversarial-p*.md` stamps
`verdict: EXIT_CONDITION_MET`. A sprint with no stories series is exempt.

**Execute back-to-back without pausing:**

1. The lead runs `/bmad-testarch-test-design` itself, then selects the test strategy — risk-based test
   strategy for the sprint.

   **The strategy's ids and its mapping table are command output.** Produce the ids `ST<N>-<epic>.<story>-AC<label>` and the
   `| Strategy id | Case | Story id |` rows with
   `scripts/ai-dlc/go/ai-dlc strategy rows --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories`
   and paste them verbatim; never type an id or a case letter.

   **The last leg of the chain, `AC → test`, is carried by the strategy and by
   Check 21, not by a requirements-to-tests trace.** No story is implemented at
   planning and no test exists, so this step takes no trace. At planning the leg
   is closed in the strategy itself: step 2's convergence review holds every
   acceptance criterion to a case, and step 3 binds every case to a row of the
   owning story's `## Strategy Test IDs` table. At the sprint-review gate,
   `gate-validation.md` Check 21 resolves each of those rows to a test on disk.
2. **Converge the test strategy.** Review and repair `test-strategy.md` until the
   series exits on the standard ladder in `team-roles/adversary.md` — 0 CRITICAL
   and at most three blocking MAJOR — with every pass writing its verdict envelope.
   - **Review passes:** `_gate-procedures.md`, "Adversarial review dispatch" — ai-dlc-native,
     no Skill. The strategy is one document, so each pass is sharded by section, or is one
     adversary when `scripts/ai-dlc/go/ai-dlc part map` reports it SERIAL (Rule 28, "Split
     dispatch": sections axis, serial exception 4); that procedure's "Shard a single
     document" owns the split. A sharded pass joins with
     `scripts/ai-dlc/go/ai-dlc round merge adversarial --document s<N>/test-strategy.md`.
   - **Repair passes:** `_gate-procedures.md`, "Adversarial repair dispatch" — section shards
     joined per its "Shard by section", or one remediator when the map reports the document
     SERIAL (exception 4). The lead owns the disposition, not the edit. **The repair edits
     `test-strategy.md` ONLY.** A finding that needs a story to change goes through
     `_gate-procedures.md`'s amendment procedure, per §4: §4 already stamped story
     provenance, and a remediator's edit to a story breaks it.
   - **adversarial focus — correctness only:** every acceptance criterion maps to a case;
     every case has a command that runs it at its level; the execution order obeys
     deploy-validate. Prose precision — stale citations, restated counts, non-verbatim
     quotes — is out of scope. The lettered-case count match is out of scope too, because
     step 3 makes it mechanically.
   - **`Seam D` label:** `stories-test-strategy test-strategy adversarial pass <N>`.
   - **Per-pass duties:** every pass carries `_gate-procedures.md`, "Validation cycle" item 3's
     per-pass duties with that label: the snapshot update after the pass, the auto-handoff
     evaluation at `Seam D`, and `DIVERGENT_HARD_BLOCK` or STALL routed to "Divergence resolution
     dispatch". The party round and elicitation do not run here.
   - The series is `_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p<M>.md`,
     so in this step `<artifact>` in `_gate-procedures.md`'s review and repair dispatch paths
     is `test-strategy`, never `test-strategy-adversarial` and never `stories`: the review
     shard dir is `s<N>/shards/test-strategy-p<M>/` and the repair record
     `s<N>/test-strategy-repair-p<M>.md`. The terminating pass stamps
     `verdict: EXIT_CONDITION_MET`. **Gate Check 24 reads it** with
     `--series _bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p`.
   - **A MET stamp does not close an open MAJOR.** A pass that stamps `EXIT_CONDITION_MET`
     with a MAJOR still open leaves Check 24 arm J3 open until a repair or a deferral record
     closes that MAJOR (`_gate-procedures.md`, "Every MAJOR the terminal MET pass leaves is
     closed on a record").
   - **Retired one-shot residue is not a pass.** Any residue of the retired one-shot
     test-strategy review, whatever path it sits under, is not a pass of this series and is
     never stamped into it: it carries no verdict envelope and was not scoped to
     correctness. The series starts at pass 1 over the current `test-strategy.md`.

   **The Rule 8 minimum for `test-strategy.md` is this convergence review alone.** It runs
   at every `validation_intensity`. §4's party round and elicitation, over the same seats,
   already cover the stories this document is derived from, so no party round and no
   elicitation run here.

   **Minimum mechanism (Rule 26(c)).** Failure caught: `test-strategy.md` is derived after
   the stories converge, so no other round has seen it, and a one-shot sweep that stops at
   its finding count left strategy-vs-AC defects — an acceptance criterion with no case, a
   case with no test that runs it — repaired into the strategy and never shipped, or never
   repaired at all. False-positive cost: one adversary per section shard and one remediator
   per repaired shard, per pass, until the ladder exits. Removal condition: measured sprints
   in which this series carries no unique MAJOR or CRITICAL strategy-vs-AC catch that
   survives to the shipped tests.
3. **Precondition — the step-2 series has exited.** If no
   `_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p*.md` exists, or the
   highest-numbered pass does not stamp `verdict: EXIT_CONDITION_MET`, this step does not
   run: return to step 2. `EXIT_CONDITION_MET` is the freeze point (`_gate-procedures.md`,
   "Divergence resolution dispatch"), so the bind reads the strategy the series notarized. A
   gate repair to `test-strategy.md` after MET writes its repair record with the
   `artifact:`, `artifact_sha_before:` and `artifact_sha_after:` triple, or Check 24 arm J2
   fails.

   **Bind every strategy case to a story row.** Run
   `scripts/ai-dlc/go/ai-dlc strategy bind --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories`,
   adding `--letters <story id>:AC<label>=<k>` for an acceptance criterion whose text names a case it does not letter (the values of a later bind: the strategy tables bullet above). It writes each story's
   `## Strategy Test IDs` table (the Strategy Test IDs Table section above) from the acceptance criteria: the id `ST<N>-<epic>.<story>-AC<label>`, and
   one row per lettered case, `Kind` and `Resolves to` left empty for the dev, who fills them before QA handoff; an
   empty cell or a `test` node that does not resolve is refused by
   `scripts/ai-dlc/go/ai-dlc check handoff strategy` before gate 1
   and again before the sprint-review gate. `strategy bind` refuses (exit 1) a table whose `Kind` or `Resolves to` is filled, and a story with no `## Strategy Test IDs` heading.
   Then run `scripts/ai-dlc/go/ai-dlc strategy check --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories --strategy _bmad-output/planning-artifacts/s<N>/test-strategy.md`,
   with the same `--letters` when bind took any (the strategy tables bullet above);
   exit 0 is the case-count match, except with a `PENDING` line, which compared nothing: when it says `test-strategy.md` carries no mapping row, paste the `strategy rows` output there and run it again. On exit 1, `< row` and `> row` lines are a difference, repaired in `test-strategy.md`; any other finding is repaired in the file it names, a story or `test-strategy.md`.

   **Authoring self-check.** Lint the spine before every run of this check, a re-run after a repair included:
   `uv run .claude/skills/bmad-architecture/scripts/lint_spine.py --workspace _bmad-output/planning-artifacts/s<N>/architecture-spine/ -o _bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json`.
   It must exit 0. A sprint below the Check 28 floor skips the lint. Then run
   `scripts/ai-dlc/go/ai-dlc strategy self-check --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories --spec <spec folder> --prd <prd path> --series _bmad-output/planning-artifacts/s<N>/stories-adversarial-p --transcript-dir <the directory this session's transcript sits in>`
   (add `--spine _bmad-output/planning-artifacts/s<N>/architecture-spine/ARCHITECTURE-SPINE.md --spine-lint _bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json` and `--locked-requirements` as Check 30 takes them) and repair every `FAILED` line before this step ends.
   Its last line is `STRATEGY-SELF-CHECK: PASS`, `FAIL` or `INCOMPLETE`; the step ends on PASS.

   **When done, immediately proceed to Commit Planning Artifacts:**

**Escalation vocabulary check, before the gate.** Run `scripts/ai-dlc/go/ai-dlc gate verdict check escalation-status docs/escalations/pending.md`; the required result is exit 0 with the line `PASS  check escalation-status`, or `SKIP  check escalation-status  reason=empty`, which it prints when the file is absent or blank. A `FAIL` names every escalation header whose status is outside the derived vocabulary, and a dated entry with no status line is one of them: repair each named entry (`escalations.md`) and re-run before the gate, because Check 2's script arm refuses the same file and the gate then fails with no adjudicator running.

**Spec-join check, the last check of this step's story work.** Lint the spine before every run of this check, a re-run after a repair included: `uv run .claude/skills/bmad-architecture/scripts/lint_spine.py --workspace _bmad-output/planning-artifacts/s<N>/architecture-spine/ -o _bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json`. It must exit 0. Then run `scripts/ai-dlc/go/ai-dlc gate verdict check spec-join --spec <spec-folder> --prd <prd> --story <each story file> --spine _bmad-output/planning-artifacts/s<N>/architecture-spine/ARCHITECTURE-SPINE.md --spine-lint _bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json --locked-requirements <this sprint's locked-requirements.md>` (one `--story` per story the sprint carries; `--locked-requirements` whenever the sprint has that file); the required result is a `PASS` line and exit 0, and a sprint below the Check 28 floor makes neither run. Check 30 runs the same command at the gate.

**Story provenance stamp, the last write to the sprint's stories in this step.** After the spec-join check, the lead runs `scripts/ai-dlc/go/ai-dlc provenance stamp --series <this-sprint's-stories-adversarial-pass-prefix> <story-file>...`, the command of §4, with its `--tool-use-id` where the terminal pass still carries `NOT_ACCESSIBLE`, over the same story list: a folded bug-fix story is left out. Then, for each folded bug-fix story, it runs `scripts/ai-dlc/go/ai-dlc provenance stamp --terminal _bmad-output/planning-artifacts/s<N>/bug-fix-oneshot-<slug>.md --profile bug-story-provenance <story-file>`, the write form of gate-validation's bug-fix story check. The required result of each command is exit 0.

### 6. Commit Planning Artifacts

Before transitioning to implementation, commit all planning artifacts
so they are captured in version control. This ensures the planning
record is preserved regardless of what happens during implementation.

Stage and commit:
- `_bmad-output/planning-artifacts/` (brief, PRD, architecture, stories,
  sprint-backlog, test-strategy, and any other planning output)
- `_bmad-output/specs/` (the spec package)
- `docs/escalations/pending.md` (if modified during planning)

Use a conventional commit message:
`docs(planning): sprint N planning artifacts`

Do NOT commit implementation files, source code, or test files — those
are committed per-story by dev teammates during implementation.

### 7. UI Detection and Routing

Scan all sprint stories for new visual surfaces (new UI components, pages,
layout changes):

- If **new visual surfaces found**: set `is_ui_epic = true` with
  `scripts/ai-dlc/go/ai-dlc snapshot update --set is_ui_epic true 'Sprint Context'`.
  Run auto-handoff evaluation at `Seam B` with the label
  `stories-test-strategy end-of-step pre-gate (UI)` (see
  `_gate-procedures.md` \"Auto-handoff evaluation\"). If evaluation
  returns CONTINUE, run gate validation [story] (`gate-validation.md`),
  then:
  **READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/ui-direction.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)

- If **no new visual surfaces**: set `is_ui_epic = false` with
  `scripts/ai-dlc/go/ai-dlc snapshot update --set is_ui_epic false 'Sprint Context'`.
  Run auto-handoff evaluation at `Seam B` with the label
  `stories-test-strategy end-of-step pre-gate (no-UI)` (see
  `_gate-procedures.md` \"Auto-handoff evaluation\"). If evaluation
  returns CONTINUE, run gate validation [story] (`gate-validation.md`),
  then:
  **READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/implementation.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
