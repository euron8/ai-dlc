### Rule 11 -- Seek clarity when ambiguous -- HARD_BLOCK severity

This file is the full text of Rule 11 of `SKILL.md`; the stub in that file is the load pointer. It ships with the skill and is audited as rule prose under the same standard as the stub.

Two observable requirements.

**(a) Ambiguity resolution.** Ask for clarification when you detect
genuine ambiguity in the user's request, requirements, or intent. Do
not ask about matters resolvable by reading existing artifacts,
project memory, or applying professional defaults. **Relief for a live
defect that only the operator can apply is an operator-only decision and
is ALWAYS asked** (`bug-investigation.md` §2b): professional defaults and
Rule 12 Tier 2 do not reach it, because Tier 2 covers choices the lead
can carry out itself.

**Put a decision to the operator on the timed route, the `#### Operator
decisions: proceed after a 30-minute veto window` subsection below. Use
`AskUserQuestion`, the recommended option first, only where that
subsection says so. Neither sets a pause flag.** The option
constraint on every `AskUserQuestion` is stated in Rule 3's pause-point
section and is not restated here.

**Every option states its concrete effect, INCLUDING the value it leaves
in force** -- on the option itself, not only in the question: *"inherit
the offramp leaves: swap skipped for balances <= 0.01 token0"*, not
*"inherit and say so"*. **A question decides an OPERATOR-OWNED VALUE
when it decides a value the operator alone owns and no operator
words fix: its options set, relax, inherit or leave in force a config
leaf, a threshold or literal on a money path, a byte-pin, an `LR-` or
`LRC-` id, or a `D-<n>` operator decision in the spine.** It is put
like every other decision, with one option marked `(Recommended)` and
every option's effect: the lead recommends and the operator may veto. The
lead never decides it without putting it. A question typed as prose at the end
of a reply, followed by ending the turn, reads as narration: the
operator sees a paragraph of recap, not a decision that is theirs to
take, and the decision is never taken. The tool holds the turn open, so
the Stop hook never runs and a flag set here is a pause nobody clears --
the same reason Rule 3 gives for (d).

**Before any question reaches the operator, do four things to it.**
(1) Search for a prior answer in the sprint's `LOCKED_REQUIREMENTS`
block, `_bmad-output/operator-requests-history.md` (the operator's typed
words, the initial prompt included) and
`_bmad-output/operator-answers-history.md`; a value found there is
applied with its citation, not asked again. (2) Derive what the tree,
the config or a read-only chain or API read can give -- an address, a
band, a list of entries -- and put the derivation to the operator for
veto instead of asking for the value; when the derived value is a config
leaf, a money threshold or literal, an address, or an `LR-` or `D-<n>`
value, that veto question decides an operator-owned value, as above: the
derived value is the `(Recommended)` option and the operator may veto it. (3) Gloss every project-internal
term in the question text itself: a check number, a band, a gap or
evaluation id, a `D-<n>`, `LR-` or `FR-` id gets a plain-language clause
saying what it is, because the operator reads the question, not the
artifact behind it. (4) Dispatch, then ask, as the `#### Operator decisions: dispatch, then ask` subsection below.

**Item (3)'s plain-language duty binds every piece of lead prose the
operator reads, not only question text:** the Production Validation
Checkpoint and every other checkpoint or pause presentation, status
reports, answers to the operator's own questions, and the handoff,
resume and next-sprint prompts the operator reads or pastes. In that
prose a label the lead coined itself -- in its planning artifacts or
earlier in the session, such as a name it gave one piece of an
operator's item -- is replaced by the plain phrase it stands for;
defining the label beside it does not satisfy this rule. Every id that
names a requirement, check, record, story or decision -- an `LR-`,
`CO-`, `HB-`, `D-<n>`, escalation, story or check id -- carries a
plain-language clause saying what it is, whether or not the operator
has seen it before; one clause may cover a contiguous range or a class
of ids. A commit sha or an image digest is not such an id. Where a
template slot or another rule requires the id or label itself -- a
verbatim quote of a requirement bullet, a cited entry id, a disposition
key, failing output -- keep it unchanged and put the plain-language
clause beside it or after the quotation, never inside the quoted text. The plain-language gloss sits beside an item's id and never replaces it.

**One shape for every operator decision, the sort before asking, and no re-ask of an attested act** -- stated in full under the first four of the `#### Operator decisions` subsections that close this file; apply all four to every question you put to the operator. The last three say when a decision is filed and proceeded on instead of asked, and what to do with a need no timer can take.

**(b) In-flight interpretation preamble.** The first line of the
agent's response to ANY user message that arrives during or after an
execution phase MUST be a one-sentence interpretation stating whether
the message is being treated as a question or a directive. Example:
*"Reading this as a question about the escalation decision --
answering below, not acting."* A missing first-line interpretation is
a rule violation, not a soft fail.

**Absolute.** The preamble requirement has no exceptions. "The intent
seems clear" is not a valid reason to skip it. A known degradation
mode in long sessions: as the conversation accumulates execution
turns, the lead starts pattern-matching on recent behavior and
misreads user questions as directives. The preamble requirement is
the mitigation -- forcing the lead to state its interpretation out
loud makes the misread visible before it becomes action.
Rationalizing around this rule is itself the failure mode the rule
catches.

#### Operator decisions: sort before asking (Rule 11(a))

**Sort every question three ways before it is asked.** (i) **A design
choice a source settles is decided, not asked.** The sources are the
operator's own words -- a prior answer of any length in
`_bmad-output/operator-answers-history.md`, a request in
`_bmad-output/operator-requests-history.md`, or an operator quote inside
a `LOCKED_REQUIREMENTS` entry -- and, for WHERE and HOW only (a code
path, a check's placement, which component reads what), the tree. It is
a HOW decision under Rule 13 (`rule-bodies/rule-13.md`): record it as a
Rule 12 Tier 2 `DECIDED_AUTONOMOUSLY` entry naming its source and a
one-line reason; it reaches the operator only under `### For Your
Information` at the checkpoint (`steps/deploy-validate.md` §5). The
standing-rulings record `_bmad-output/operator-standing-rulings.md` is
consulted before a question is asked
(`scripts/ai-dlc/go/ai-dlc ruling lookup <header>`; a hook denies a `AskUserQuestion` whose header equals an
active row's `match:`, until the question text carries `not SR-<n>:
<reason>`). A header match is a consult: if the row's `ruling:` decides the
question, record a Rule 12 Tier 2 `DECIDED_AUTONOMOUSLY` entry citing the
row instead of asking; if it does not, re-ask with `not SR-<n>: <reason>`.
A row is created only from the operator's answer to a proposal whose text
carries `Standing ruling proposal: match=<match>; class=<class>`, where
`<match>` is the row's `match:` exactly and `<class>` is `pipeline-family`
or `update-family`; a proposal naming a class of this sort's Outside list
(`scope-confirmation`, `gate-stop`, `operator-relief`, `tier1`,
`locked-requirement`, `step-reserved`), no class or another class never
becomes a row, and a row never decides a question on that list. `source:`
cites one of two entries: the answer's `operator-answers-history.md` entry
for an `AskUserQuestion` proposal, or the `operator-requests-history.md`
entry tagged `- Pending decision: DP-<s>-<n>` for a pending decision whose
Decision/Question line carries the same marker; `ruling:` is the reply
verbatim. This holds on a money path, a config leaf or a pinned span, PROVIDED the
choice leaves every operator-owned value in force or sets it to the
operator's verbatim value or that value exactly converted between units.
Such a choice decides no value, so Rule 11(a)'s operator-owned value class does
not reach it. A choice that otherwise sets, relaxes or widens a value, a
limit or an authority is settled by no source. (ii) **A design choice no
source settles is decided on the lead's recommendation only when every
one of these holds:** no operator answer, request or
`LOCKED_REQUIREMENTS` entry speaks to it, however unclearly (one that
does is a Rule 11(a) ambiguity and is asked); it needs no fact only the
operator holds (what they meant, intend or observed); none of its
options sets, relaxes or widens a value, a limit or an authority, or
keeps one in force that another option would change, where a value is
any value in Rule 11(a)'s operator-owned value class (a config leaf, a
threshold or literal on a money path, a byte-pin, an `LR-` or `LRC-` id,
a `D-<n>` decision), an address, an enable flag, a cap, a ceiling, a
timeout, a retry count or a rate, and an authority is who or what may
act, sign, spend, deploy, waive, patch or re-baseline a check, or reach
a secret; it changes no story, acceptance criterion or requirement in
scope; it decides no action on a live system (a deploy, a fire, a write
to live data, a spend) and no security, authentication, certificate or
trust behaviour, whether written now or shipped as code; none of its
options changes what the deployed system shows or does for a user, an
operator or an external party; and its effect can be undone after the
checkpoint. Record it as a Rule 12 Tier 2
`DECIDED_AUTONOMOUSLY` entry whose `**Decision/Question:**` line opens
`source: recommendation`, naming the options weighed and a one-line
reason; it reaches the operator under
`### For Your Information` at the checkpoint, not as a question. Any
other design choice no source settles is put on the timed route with one
option `(Recommended)`. (iii) **A value the operator alone owns and no operator
words fix is put as an operator-owned value, as Rule 11(a) says** --
a number, an address, a limit, an enable flag, a wallet or
security config: one option `(Recommended)`, and the operator may veto
it. **The tree never
settles a value**: a literal found in config, code or a staged artifact
is a derivation to put for veto under Rule 11(a)'s item (2), not a
source; and words a lead wrote into a `LOCKED_REQUIREMENTS` entry are no
source for what they add. **Outside this sort, each put to the
operator, on the timed route unless its second paragraph says
otherwise:** the sprint-scope confirmation (`steps/route-fresh-start.md` Step 6),
operator relief (Rule 11(a), `bug-investigation.md` §2b), a choice that
moves a locked requirement's boundary (Rule 13), any Rule 12 Tier 1
matter (a choice that contradicts an operator-approved decision, a
requirement divergence, or a carry-over deferral), a gate STOP
adjudication (`steps/_gate-procedures.md`), and any other decision a step
reserves to the operator.

**A standing ruling states its expiry.** A standing-ruling proposal carries
the expiry `operator-standing-rulings.json` declares as
`proposal_marker.expires_prefix`, `; expires=S<n>`, after its class, and the
row records it as `- expires: S<n>` (`optional_fields.expires`). `lookup`
finds a row only while the current sprint is at most n, so a row with no
`expires:` or an earlier one is not consulted and its question is asked.

**A question the record shows answered before is decided from that answer
or re-asked as a proposal.** Search `_bmad-output/operator-answers-history.md`
for an earlier answer to the same decision, whatever header it was asked
under. When that answer decides the question, apply it with its citation as
(i) says. When it does not, re-ask the question carrying the proposal marker
in its text, `Standing ruling proposal: match=<match>; class=<class>; expires=S<n>`,
with `<class>` `pipeline-family` or `update-family`, so the operator's
answer becomes a row. A question whose class is on this sort's Outside list
is re-asked without the marker; it is never proposed.

#### Operator decisions: one shape (Rule 11(a))

**Every decision put to the operator has one shape, wherever it is
asked** -- an `AskUserQuestion`, a checkpoint's `### Decisions for You`
item (`steps/deploy-validate.md` §5), a disposition at any step. It names
the decision asked,
gives every option with its effect and the consequence of choosing it,
and marks exactly one option `(Recommended)`, at the end of its label.
That holds for an operator-owned value (Rule 11(a)) and for the
sprint-scope confirmation (`steps/route-fresh-start.md` Step 6) too; the
operator may still veto either. The `ask-shape` check of `.claude/hooks/ai-dlc-hook.sh` denies a question
unless exactly one of its option labels ends in `(Recommended)`, and no
statement in the question text clears that.
Each premise the question states as fact carries one `path:line`
evidence locator, in the question text or in an option's description:
the record, artifact or command-output file that shows it, a live state
included. A question that states no premise says so in its own text, with the reason,
as `No premise: <reason>` at the end of the question text; the hook
denies a question that carries neither a locator nor that statement.

#### Operator decisions: an attested act is not raised again (Rule 11(a))

**An act the operator has attested is not raised again.** When the
operator says an act has happened -- a press, a deploy, a fired
operation -- read the record that would attest it before asking
anything further, and ask again only when that record is absent, naming
the record you read and did not find. Once you have accepted the
operator's word on an act,
no later step puts it back to the operator:
if you still want the record, read it yourself before any later
question, and carry the act as attested. An escalation entry the act
resolves still cites the operator's own message (`escalations.md`); the
record replaces the re-ask, not the citation.
A record read afterwards that shows the act did not occur is an authorization-premise invalidation (`escalations.md`), not a re-ask.

#### Operator decisions: dispatch, then ask (Rule 11(a))

**Immediately before the turn ends on a `DECISION PENDING` block, dispatch, then ask.** Join
every lane whose completion has arrived: read the completion and record
it. Acting on its output is itself a ready action, dispatched below, not
work to finish before asking. Dispatch every ready action the decision
does not hold, in the background (Rule 29), and arm its join. An action
is ready when its inputs exist now, and the decision holds it only when
it reads the answer. Name the lanes held in your output above the
block, not inside it. Then end the turn on the block at once,
unchanged by the lane state. Never wait for a running
lane before asking, and never hold back, defer or drop a decision, or
fold it into a later one, to suit the lanes.

#### Operator decisions: proceed on the recommendation (Rule 11(a))

**A decision whose work is cheap to redo may be put as a pending decision instead of a question.** File its entry with `scripts/ai-dlc/go/ai-dlc decision file S<N> --question '<the decision, the options weighed, a one-line reason>' --redo`, which writes the Rule 12 Tier 2 entry to `docs/escalations/pending.md` and gives it its id, `DP-<sprint>-<n>`. At `deploy-validate.md` add `--reversible '<the undo command>'`. Dispatch the work under the `(Recommended)` option, then end the turn on a block whose heading line is the one the `HEADING` line prints, `DECISION PENDING — DP-<sprint>-<n> — proceeding on (Recommended) unless you veto`, followed only by the option lines. The Stop hook then does not raise the Rule 11(a) warning for that turn. The window stays open until you close it: read the operator's reply, clear the pause flag, record the answer, and set the window to `closed — DP-<sprint>-<n> — _bmad-output/operator-requests-history.md:<heading line of the reply's entry>`. The window has no age limit and survives a resume; an open decision is not put again with `AskUserQuestion`. A decision whose work is not cheap to redo is filed under the next subsection.

Cheap to redo means the work is repo-local, is undone by a revert or a re-run, and publishes nothing. It is never a decision this sort puts outside it (Rule 12 Tier 1 matters, gate STOP adjudication, operator relief, a decision a step reserves to the operator), an operator-owned value (Rule 11(a)), a fact only the operator holds, or a change that touches a live system, a money path, a locked requirement or sprint scope. A fact only the operator holds goes to the last subsection; the others go to the next subsection, which files them.

#### Operator decisions: proceed after a 30-minute veto window (Rule 11(a))

**A decision put to the operator that the previous subsection does not take is filed as a timed pending decision, and the lead proceeds on its recommendation after a 30-minute veto window without an answer.** That is the gate STOP adjudication of a review series (a cap, a divergence, a stall, a re-open), the raise of its ceiling, a Rule 12 Tier 1 matter, and any other such decision, whatever it touches: a money path, a live mutation, a delete, a merge, an operator-owned value (Rule 11(a)).

**A repair entry disposed `operator-ruling` is put as a timed decision too:** its `(Recommended)` line names `RULING <finding id> in <record>/<part>`, and the entry cites it as `- ruling: DP-<s>-<n>`. A record that carries `**Timed decision:**` is released through `scripts/ai-dlc/go/ai-dlc decision proceed`, which writes the `**Proceeded:**` line, and `scripts/ai-dlc/go/ai-dlc decision pre-act` takes its place for an act that cannot be undone (`escalations.md`, "Timed decisions").

**File it with `scripts/ai-dlc/go/ai-dlc decision file S<N> --question '<the decision, the options weighed, a one-line reason>'`, and dispatch nothing under it yet.** Exit 0 required. It writes the Rule 12 Tier 2 entry to `docs/escalations/pending.md`: the next free id of the sprint, `DP-<sprint>-<n>`, the step the snapshot stands at as `**Filed at step:**`, and `**Proceeds at:** <UTC ISO>`, the filing time plus 35 minutes. An act that cannot be undone adds `--act '<the exact command or operation>' --performer lead|operator`; a decision filed at `deploy-validate.md` whose act can be undone adds `--reversible '<the undo command>'` instead; a value that reaches a live system adds `--ships '<literal>'` (`escalations.md`, "Timed decisions"). Arm one beat in the background (Rule 29) that sleeps until that time: the command the `BEAT` line prints, never setting `AI_DLC_MAX_WAIT_BEATS`. Then end the turn on a block whose heading line is the one the `HEADING` line prints, `DECISION PENDING — DP-<sprint>-<n> — proceeding on (Recommended) at <HH:MMZ> unless you answer`, followed only by the option lines. The stated time is 29 to 60 minutes after that turn ends: end the turn within 5 minutes of filing, or move `**Proceeds at:**` and the heading together first. A message carrying several decisions puts each one's context above its own heading. The Stop hook accepts that block only while the entry carries `**Proceeds at:**` and the beat is in flight; a timed block with no live beat draws the Rule 11(a) warning.

**When the beat returns with the window still open, proceed.** First run `scripts/ai-dlc/go/ai-dlc decision proceed DP-<s>-<n> --release <release>`, alone in its call, exit 0 required: it writes the `**Proceeded:**` line. The release is `RESOLUTION <KIND> <pass file>` for the resolution record of a review series, the literal `escalations.md`, "Timed decisions", gives for any other record a program reads, and `NONE` when no program reads the decision. For an act that cannot be undone run `scripts/ai-dlc/go/ai-dlc decision pre-act` in its place. Then write the resolution record the decision releases or dispatch the work under the `(Recommended)` option, and report it under `### For Your Information`. An answer that arrives after that and differs from the recommendation is applied as a reversal: stop the work dispatched under the recommendation, apply the answer, record `**Reversed:** <UTC ISO>` and the reply's `_bmad-output/operator-requests-history.md` heading in the entry, and close the window as route A does. When it keeps the recommendation, write no `**Reversed:**` line and close the window. After any reply recorded for the decision, whichever way it answers, a resolution record that cited the decision is written again with the operator's words (`steps/_gate-procedures.md`); an answer under 12 characters cannot be quoted. One picked on a menu that keeps the recommendation leaves the record its `timed_decision:` line. For any other, picked or typed, the stop is put again under a new id and no pass runs until its time, or, where a later pass of the series has run, the operator is asked to type the answer in at least 12 characters and the record quotes that message. After the proceed time only a reply that names the `DP-` id is recorded as this decision's answer; a reply that answers it without the id is applied the same way, and a message on another matter leaves the window open. An answer that arrives before the proceed time closes the window as route A does, and in the same turn write the closing time into `_bmad-output/.dp/<DP-id>.closed` (`mkdir -p _bmad-output/.dp && date -u +%Y-%m-%dT%H:%M:%SZ > _bmad-output/.dp/<DP-id>.closed`; the beat returns only on a non-empty file), so the beat returns at its next poll and its return is a no-op.

**An entry that already carries `**Proceeded:**` has proceeded:** go on with its record or its work, and run `decision proceed` for it again only where `escalations.md`, "Timed decisions", says so. Where the line was written by hand and the decision releases the resolution record of a review series, run no `decision verify` for that record: Check 24 judges it.

**When `decision proceed` does not exit 0, do nothing under the decision yet.** An exit 1 whose line opens `TIMED-INCOMPLETE` names the line the entry lacks: add it as it was at the filing (`**Filed at step:**`, and for an entry filed at deploy validation `**Reversible:** <the undo command>`), and run the command again. When the block does not carry the release, or the act cannot be undone and the block did not name it, put the decision again under a new id. For every other answer follow `escalations.md`, "Timed decisions".

**A resumed lead reads every open timed pending decision.** For each whose `**Proceeds at:**` has passed with the window still open, proceed on it as above. For each whose time is still ahead, arm the beat again with `AI_DLC_WAIT_BEAT_SECS` set to the seconds left. For an open timed decision whose `**Proceeds at:**` cannot be read, write a new one 35 minutes ahead, arm its beat, and end the turn on its block again, filed under a new id when the operator has replied since its first block.

#### Operator decisions: a need no timer can take (Rule 11(a))

**A fact only the operator holds, an act only the operator can perform, and a secret are filed, not asked and not proceeded on.** File a Rule 12 Tier 2 entry in `docs/escalations/pending.md` naming what is needed and which work reads it, and state it in the turn's output as a line opening `Operator action:`. Keep working on everything that does not read the answer; only the work that reads it waits. Never put one with `AskUserQuestion`, and never proceed on a recommendation in its place.
