### Rule 20 -- Validation evaluations run in independent subagents with provenance

This file is the full text of Rule 20 of `SKILL.md`; the stub in that file is the load pointer. It ships with the skill and is audited as rule prose under the same standard as the stub.

Validation evaluations -- the four sub-skills (`/bmad-party-mode`,
`/bmad-advanced-elicitation`, `/bmad-review lenses=adversarial`,
`/bmad-prd`) **and the native `ai-dlc-adversary-review` convergence
review** -- MUST be evaluated by **real, independent subagents** -- never
roleplayed solo in the lead's own context. Independence is the point: a single LLM
evaluating an artifact it (or its own conversation) authored produces convergent
opinions and defeats the validation, and it absorbs delegable work into the lead's
context (Rule 28). The `mode` field of the emitted provenance block MUST be
`subagent` for ALL FIVE; `mode: solo` is forbidden for every one of them (not only
party-mode) and FAILS gate-validation Check 17.

Three provenance-bearing execution shapes, all `mode: subagent` (plus a fourth native shape
(iv) below, which carries its own schema instead of a provenance block, and a fifth shape
(v), the per-seat sharded party round, whose record is the spawn ledger instead of a
provenance block):

**(i) Persona-spawning (`/bmad-party-mode --mode subagent --non-interactive`).**
This shape is an unsharded party round only; a sharded party round is shape (v).
The lead invokes it via the Skill tool in its own conversation, **with both flags**;
the sub-skill then spawns real persona subagents internally (bound by the
role-manifest preamble below), and those internal spawns satisfy independence.

**The flags are the mechanism. Without them this shape does not hold.**
`bmad-party-mode` ships `party_mode = "session"` in its `customize.toml` —
documented there as *"never spawn — one mind voices every persona inline"* — which
is precisely the solo roleplay this rule forbids. Only `--mode subagent` overrides
it. For 30+ sprints ai-dlc asserted the internal spawn as a fact, hardcoded
`mode: subagent` into the provenance template, and had Check 17 fail `mode: solo`
— while passing no flag and nothing ever observing the actual mode. The block the
lead writes is a self-declaration, so the check could only ever confirm what the
lead already believed.

`--non-interactive` is not optional and not cosmetic. The sub-skill's own contract
is *"a party is interactive and open-ended… it runs round after round until the
**user** signals done,"* with `--non-interactive` named as the one exception. Under
the old solo default that was absorbed — the lead voiced the personas in its own
context and simply stopped. Under `subagent` it is a live stall. **The two flags
must be passed together or the fix creates the deadlock.**

Before relying on this shape, verify with `/bmad-party-mode --list-groups`:
it returns the group menu and starts no party. If a party starts instead, the
arguments did not arrive, and the round runs as per-seat `Agent` spawns on
per-seat deliverables (their path is prescribed once, in
`steps/_gate-procedures.md` under "Validation cycle", and is not restated here).

**(ii) Single-voice (`/bmad-advanced-elicitation`,
`/bmad-review lenses=adversarial`, `/bmad-prd`).** These have no
internal spawn — `bmad-review` would spawn one subagent per lens where it can, so it is
invoked with its one lens run inline in the invoking agent's context and no per-lens
subagent — so the lead MUST dispatch the invocation to ONE spawned
`adversary` teammate per Rule 28 part -- one in all, unless the subject is
sharded under Rule 28 "Split dispatch", where it is one per part plus the
cross-part agent (Rule 19 binding to `.claude/team-roles/adversary.md` --
the role purpose-built for independent validation of a planning artifact: no
ownership stake, the sub-skill drives the method, the role supplies the
independence + model). The `adversary` runs the named sub-skill in its OWN
context, by Reading `.claude/skills/<skill>/SKILL.md` whole and following it, and writes the provenance block with `mode: subagent`; the lead applies
the returned findings. For the requirements subject, the findings are applied by
the elicitation repair a `remediator` runs (`_gate-procedures.md`, "Validation
cycle" item 2), never by the lead inline. One role serves all three single-voice sub-skills -- the
binding does not vary by sub-skill (the sub-skill selects the method; the role
is constant). `code-reviewer` (diff-scoped) and `analyst` (read-only,
non-adversarial) are the WRONG bind here -- neither is an independent critic of
a planning artifact. Inline invocation of a single-voice sub-skill is
solo by construction (there is no internal spawn to make it independent), which
is exactly the failure this rule forbids. In ai-dlc's autonomous mode
(Rules 9/10: no mid-pipeline human dialogue) advanced-elicitation runs without
operator back-and-forth, so subagent dispatch does not break an interactive loop.

**(iii) Native convergence review (`ai-dlc-adversary-review`).** The Rule 8 cycle
invokes **no Skill at all**. Each pass is ONE `adversary` (same Rule 19 binding
as (ii)), dispatched as Rule 28 "A wide round is run by a round-dispatcher." says, sharded per file with ONE cross-file shard when the artifact is two or
more files, and joined by `scripts/ai-dlc/go/ai-dlc round merge adversarial` (Rule 28, "Split dispatch": files
axis), or sharded by section or subject part under that clause's sections and subject axes;
the METHOD is `team-roles/adversary.md` itself.
Procedure: `_gate-procedures.md`, "Adversarial review dispatch".
**Why it is not a sub-skill:** the bmad review skill demands *at least ten
findings*, *re-checks rather than stopping on zero*, and emits *no severity or ranking* -- so a loop whose
exit criteria are a bounded severity residue has no fixed point under it, and the
skill forbids the very severity fields Check 24 adjudicates. The counts the gate
reads had no source of truth. bmad remains correct, and still runs, for the
ONE-SHOT reviews (`bug-investigation`, `sprint-review`),
where nothing loops and no verdict is counted.

**(iv) Gate-check adjudication (`gate-adjudicator`, native — no provenance block).** At
every gate the lead dispatches `gate-adjudicator` shards under ONE nonce, sliced by
`scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type> --shard <i>/<N>` and joined by `scripts/ai-dlc/go/ai-dlc check adjudication merge`
(Rule 28, "Split dispatch": worklist-items axis; N may be 1). Each is bound per Rule 19 to
`.claude/team-roles/gate-adjudicator.md`, and together they evaluate every `adjudication: llm` check for
the gate type in a fresh, independent context and delivers a `GATE_ADJUDICATION_VERDICT v1` file (its
own schema, `.claude/schemas/gate-adjudication-verdict.json`). This is NOT one of the five validation
sub-skills: no Skill runs, and it emits no `SKILL_INVOCATION_PROVENANCE` block — it is off the
Check 17 path. The lead adopts its per-check verdicts ONLY through fail-closed Check 26 (verdicts are PASS or FAIL; `FAIL_WAIVED` is a FAIL the operator waived, carrying the waiver id, never a PASS) and
never evaluates an `llm` check inline; roleplaying those judgments in the lead's own context
is exactly the solo failure this rule forbids, and escalating them to a fresh, independent
context is what keeps the gate's judgment out of the context whose work it judges. Procedure:
`_gate-procedures.md`, "Gate-adjudication dispatch".

**(v) Per-seat sharded party round (native — no provenance block).** A party round
sharded under Rule 28 "Split dispatch" (seats x parts, seats x sections, seats x
subject-parts) invokes no Skill: the lead, or a round-dispatcher under Rule 28, spawns
one role-bound `Agent` per (seat, ordinal) plus one cross agent per seat, each bound per
Rule 19 (its role-contract line only when the dispatch does not select the role's rendered definition). The record of each seat is the dispatch guard's
spawn-ledger row for its spawn, written by the hook, and the seat's completion line,
written by `scripts/ai-dlc/go/ai-dlc round mark`. Its seats write no `SKILL_INVOCATION_PROVENANCE`
block, and Check 17 runs no arm on a seat file; a block stamped onto a seat file after
the fact is a forged record, never a remediation. Procedure: `_gate-procedures.md`,
"Validation cycle" item 1.

**Provenance block.** Every invocation of shapes (i) to (iii) MUST emit a
`SKILL_INVOCATION_PROVENANCE v1` block into the artifact it produces,
**including `findings_critical` / `findings_major` / `findings_minor` —
what this evaluation actually found, at each severity.** An unsharded party
round's block goes into `_bmad-output/party-mode/s<N>/<step>-round.md`
(`_gate-procedures.md`, "Validation cycle" item 1). All five owe the
counts, not only the convergence review; zero is a valid reading and the
honest one when nothing surfaced. Do NOT stamp a `verdict` unless you are
a Rule 8 convergence pass: a verdict enrols the block in a pass series
(Check 24). An evaluation that records no residue cannot be told apart
from one that found nothing, which is how a validation step accumulates
cost nobody can defend or cut on evidence.
The block's field schema lives in `.claude/schemas/provenance-block.json`, which
the reader loads and every taught example is rendered from.
`scripts/ai-dlc/go/ai-dlc provenance check` parses the block;
`scripts/ai-dlc/go/ai-dlc check retro-evidence` enforces transcript artifact +
byte-matched SHA citation for retro party-mode (see
`gate-validation.md` Check 17). Both run at the Step 5c pre-commit gate;
a consumer that ships `.github/workflows/validate-retro-compliance.yml`
also re-runs them on the retro PR, but a script-based consumer with no
`.github/workflows/` enforces them locally only — the local gate is
authoritative either way. Absence of the block at gate-validation is a
HARD_BLOCK.

**Forbidden failure mode.** Skill-shaped output (role-played personas,
findings lists) WITHOUT running the skill (a Skill tool invocation or, for the
`adversary`, its SKILL.md Read and followed) and WITHOUT provenance
block is a rule violation. A shape (v) seat is not Skill-shaped output: its
record is its spawn-ledger row and its completion line. "The findings are real" is not a valid
rationalization — the process IS the validation.

**The brief names the file.** Every dispatch that expects content back MUST state
the exact path the teammate writes to, in the brief itself. A brief whose delivery
contract is a chat reply ("reply with your analysis", "return your findings") is
MALFORMED and MUST NOT be issued. This rule and Rule 29 already say the file is the
handle; nothing stopped a dispatch from not having one.

The failure is not that the content is lost — it is that the loss is unreadable. A
teammate told to reply produces an idle notification and no file, and the post-compact
guidance then correctly reads unreachability as handle-loss rather than death. So the
lead sees a symptom that means "you lost the handle" for a teammate that never had a
deliverable to lose, and re-dispatches. A teammate whose contract names a path
delivers on the next beat with no re-dispatch; the same teammate on a chat-reply
contract returns nothing. The contract, not the teammate, decides this.

The path in the brief is the same path that goes in the In-Flight Teammates row at
dispatch (`_gate-procedures.md`, "Sub-step snapshot update") and the same path the
bounded join is armed over (Rule 29). One value, written once, in three places that
must agree — so a dispatch with no path produces no row, and there is nothing to arm the
join over, which is exactly the observed failure.

**File-write deliverable.** A party-mode persona delivers its verdict by
writing it to the canonical output/transcript path the invocation
defines and returning ONLY that path. A text-only final message from a
subagent is an unreliable transport; the lead MUST treat an absent file
as non-delivery and re-dispatch. A PRESENT file is never absent: when a
`--complete` beat reports `UNFINISHED <path>` (no closing `seat-complete:`
line, or one whose `sha=` no longer matches) or `UNSETTLED <path>` (closed
with no `sha=`, still changing), read the file and
decide from what it holds — a re-dispatch over it discards the seat's
findings. Build no detector for this — the lead's
own read of the expected path is the check (Rule 26: audit before adding
mechanism).

*How long to wait for that file is not a judgment call.* The `Skill` tool
returns no `task_id`, so Rule 29's `TaskOutput` join cannot reach a persona.
Wait for it with Rule 29's **bounded file-wait beat** — never with a single
open-ended poll.

**Solo mode is forbidden -- for ALL FIVE evaluations.** Every validation
evaluation MUST run with real subagents (shape (i), (ii), (iii) or (v) above), never
roleplayed inline. Roleplaying perspectives / running a single-voice pass or a
convergence review in the lead's own context (solo mode) produces convergent
opinions from a single LLM and defeats independent evaluation. Any evaluation
that emits `mode: solo` -- or generates evaluation output without a real
subagent -- is a rule violation and FAILS Check 17 (enforced by
`scripts/ai-dlc/go/ai-dlc provenance check`, which rejects `mode: solo` on **any**
provenance block, unconditionally).

**Role-manifest preamble (persona-spawning sub-skills).** A validation
sub-skill that spawns personas (`/bmad-party-mode`) spawns real
subagents whose perspective must be governed by an ai-dlc role contract,
not left to the sub-skill's generic persona. Every such invocation MUST
carry this preamble, defined ONCE here and *referenced* (never restated)
by the call sites -- same single-source-of-truth discipline as Rule 19:

> Each participant persona MUST, as its FIRST action, Read (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) and follow
> its ai-dlc role contract file, then debate from that lens:
> PM -> `.claude/team-roles/pm.md`,
> Architect -> `.claude/team-roles/architect.md`,
> Dev -> `.claude/team-roles/dev.md`,
> QA -> `.claude/team-roles/qa.md`,
> TEA -> `.claude/team-roles/tea.md`,
> UX -> `.claude/team-roles/ux.md`,
> SM -> `.claude/team-roles/sm.md`,
> CIS -> `.claude/team-roles/cis.md`.
> A persona not in this map debates as its BMAD default.

Pass only the map rows for the personas that invocation actually
convenes. Injection reaches the personas through the invocation context;
ai-dlc does not own `/bmad-party-mode` internals, so the mandate is
"MUST pass the preamble," not "MUST verify the sub-skill obeyed it."
Absence of the preamble at a persona-spawning call site is a
lead-conduct retro finding. The preamble binds the Skill shape (i) only; a
shape (v) seat brief is bound per Rule 19 (the role-contract line only when the dispatch does not select the role's rendered definition), which the dispatch
guard records.
