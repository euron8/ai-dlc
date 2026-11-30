# Q1 — ordering edges apart from content edges (BL-1186 item 1b)

Design only, batch 273, cluster Q1 (session ai-dlc-a2). No code ships with this file. Engine tree read: `origin/main`
70c7de7bb (0.1281.0). Consumer read: graph `main` 4a66b7ce2, read-only (`git show`, `git log`, `git grep`, transcript
reads). The consumer figures below are the Q1 read-only hand's derivations at that sha unless marked as another
reader's.

## 1. The question as filed, and what the record says instead

The filed opportunity (ai-dlc-6c's reader, `findings/step-impl-build.md` table K row 2): "Stories step marks ordering
edges separately from content edges, and the wave script ignores ordering-only ones." Evidence given: "1.3 and 3.2 story
files say the spine leaves the order to the lead". Bound given: "part of #1" (item 1a's 35 to 51 h calendar, an upper
bound on s324).

Four premises were checked. Three do not hold as filed.

1. **There is no wave script.** No engine program reads a story's dependency edges. The wave plan is lead-written prose
   (`core/skills/ai-dlc/steps/_dispatch-protocol.md:217-226`). A hold is a free-text Open Items line whose grammar
   `core/scripts/validate-held-stories.sh:10-23` owns. The only program that reads the stories directory for the plan is
   `core/scripts/validate-ac-falsifiability.sh`, and it prints `EARLIEST-CLOSE` from run windows only (`:102-105`,
   `:506-513`). The stories step's whole instruction on edges is "Order dependencies explicitly. Reference existing
   stories by ID." (`core/skills/ai-dlc/steps/stories-test-strategy.md:434`). Absence control: `git grep -n -i -E
   'depends?_on'` over `core/skills/ai-dlc/steps core/team-roles core/skills/ai-dlc/templates` returns 0 while `git grep
   -n 'held:' -- core` in the same session returns the held-stories grammar and its fixture.
2. **The committed s324 wave plan was already content-only.** Graph
   `_bmad-output/planning-artifacts/s324/wave-plan.md` was written at `1d21827b4` (2026-11-24T21:20Z); the only later
   commit, `53f4d670b` (a 11-29 squash-merge), carries an identical diff. Its DAG heading (:19) reads "content
   dependencies only". Its five `held:` lines (:66-72) are: 1.2 "dispatch with
   base `dev/sprint-324/story-1-1`" (also held on probes); 1.3 "unblock = 1.1's dev branch tip exists"; 2.2 "unblock =
   2.1's dev branch tip exists"; 3.2 "dispatch with base `dev/sprint-324/story-3-1`" (also held on probes); 1.4 the
   operator's press. Merge order has its own section, `## Land order (merge at close)` (:74). The ordering chain is not
   in it.
3. **The ordering edge entered at a resume, from story prose, and never became a line.** Lead transcript
   `07b5aa8d….jsonl`, 2026-11-26T17:26:47Z to 17:30:35Z, re-derives "serial chain after 5-1" for 1.3 and "serial chain
   after 1-3" for 3.2 from `story-1-3…md:28` and `story-3-2…md:30`. Transcript `12199375….jsonl` at 2026-11-27T02:21Z
   repeats "3-2 after 1-3 (serial chain config.py/api.py)". No committed snapshot carries the chain: `git log --all -p`
   on `pipeline-snapshot.md` over 2026-11-26T12:00Z to 2026-11-27T12:00Z matches `serial chain|chain head|after
   1-3|after 5-1` 0 times, against 67 for the control `dispatch` in the same window. The hold lived only in the lead's
   context.
4. **The chain was never an edge of any kind.** Its origin is requirements: graph `prd.md:1259` (NFR-S324-5, "one serial
   chain in an order the lead fixes"), then `ARCHITECTURE-SPINE.md:190` ("NFR-S324-5 leaves the order to the lead"), then
   `test-strategy.md:325`, then the two story files. The story text already labels it an ordering edge, says every AC
   holds in either order, and says "whichever of the three lands second rebases onto the first" and "the dev may write
   and test it earlier, the merge is what waits" (3-2 L30). That is the shared-source-file case
   `_dispatch-protocol.md:208-210` already rules on: stories that write one source file run together and merge in land
   order. The stories step did mark it, in prose. The lead read the prose after a resume and treated it as a hold.

So the defect is not "the wave script does not ignore ordering edges". There is no script, and the plan ignored them.
The defect has three parts. **After a resume the lead derived a hold from story prose, not from a committed hold.** The
plan's holds were never written as snapshot `held:` lines, so no program saw them. And no plan hold is typed: nothing
distinguishes a content hold, which a predecessor's tip satisfies, from an external one. §2 measures what each part cost.

The filed item's source is the findings file named above. BL-1186's text on `origin/main` has no "item 1b"; the lettering
is ai-dlc-6c's plan's.

## 2. Baseline (s323 and s324)

**s324 edges** (the wave plan plus every story file). Times UTC.

| edge | class | what it protects |
|---|---|---|
| 1.1 → 1.2 | content (ADR-S324-3 text 1.1 amends) + external (probe ii, landed `b9bdf035b` 11-24 21:46Z) | dispatch base |
| 1.1 → 1.3 | in the plan (:25, :68); no story text supports it (1.3 never cites 1.1; its `adrs: [ADR-S324-3]` was added at planning) | nothing; cost 0, the tip existed at +0 |
| 1.2 → 1.4 | content (1.4 builds inside 1.2's HODL block) | dispatch base |
| 1.3 → 1.4 | external (operator PUT and press) | operator act |
| 2.1 → 2.2 | content (extends 2.1's enumeration and count pin) | dispatch base |
| 3.1 → 3.2 | content (3.2 AC15 retires and re-binds 3.1's ACs) | dispatch base and merge order |
| 1.3 → 3.2 | content (3.2 AC20 compares to 1.3 AC9's staged body, present at 1.3's first dev commit `10fb1d0d8`) | dispatch base: 1.3's TIP, not its merge |
| 4.1 smoke → rebalancer rolls | external, deploy order | deploy only |
| 5.1, 1.3, 3.2 "serial chain" | ordering-only: shared `config.py`/`api.py`, order left to the lead | nothing at dispatch; land-order rebase |
| 5.1 → 1.3 and 3.2 operator PUTs | ordering-only (merge before an operator PUT) | operator PUT |
| 5.6 → 1.2 | content + merge ancestry (1-2 AC22 "the merge commit of story 5.6 is an ancestor of this story's head"); ABSENT from the plan; the lead rebased 1.2 by hand (07b5aa8d, 18:25Z) | merge order |
| 2.3 → 5.9 | content (5-9 L115 "dispatched only after 2.3 merges"); 5.9 was added after the plan | dispatch |
| 5.2 → 5.3, 5.4; 5.1-5.7 → 5.8; 4.1 smoke → 5.5 | merge-order-only (5-3 L26, 5-4 L26 "Lands after Story 5.2"; 5-8 L28; 5-5 AC6) | merge order |

**s323 edges** (`s323/wave-dag.md`, one revision `39b00293e`. Its holds :50-58 are all "unblocks when X merges". Source:
`s323/test-strategy.md:276`, the LOCKED `execution.py` edit order). Content: 1.1→1.2, 1.2→1.3, 2.2→2.3, 3.1→3.2,
1.2→5.2. Ordering-only: 1.3→1.4 (last writer of a byte-pin), 1.4→2.1, 2.1→2.2, 2.3→5.2, 5.4→5.5 (shared file and one UI
deploy), 5.1→4.1 (close record). s323's holds were merge-keyed, and seven stories started 5.0 to 8.4 h late behind a
predecessor's merge and gate cycle. That is BL-1186 item 4's measured waste (`docs/backlog.md:3974`), addressed at
0.1189.0 by the tip rule (`_dispatch-protocol.md:210-213`). It is not counted again here.

**How stories spell an edge** (all story files, s321-s324. Negative control `QZX_NEVER_7731_PRESENT`: 0 per sprint.
Positive control `^title:`: 25/25, 8/8, 18/18, 19/19). s321 uses a `## Dependencies` heading in 25 files and `Depends
on:` in 15. s322 uses each in 7. s323 uses neither, writing free prose under `Order:` (3), `Ordering:` (1) and
`Sequencing` (1). s324 uses neither: `Dependencies (` prose (2), `Ordering:` (1), `Sequencing` (1), `How this story is
ordered` (1). Inside the frontmatter, `depends_on|blocked_by|blocks|after|predecessors?|requires|dependencies` matches 0
in every sprint, against the in-block control `escalate_model` (14, 3, 18, 19). Several edges sit mid-AC (1-2 AC22, 3-2
AC15, 5-1 AC12, 5-5 AC6). The only content-or-ordering marker is prose: 1-3's "(ordering edges; …)" and 2-2's
"(ordering edge)".

**Measured waste, and what it is conditional on** (calendar hours, upper bounds, not separable into in-session time).

Item 1a (E1, ai-dlc-6f, batch 273, contract amended by its own adversary, not landed) reads only snapshot `held:` lines.
It frees a hold only when the hold's unblock action carries the predecessor's literal branch token
`dev/sprint-<N>/story-<idx>`. **s324's plan as written gets nothing from 1a**, for two reasons found by the Q1 adversary:

- graph's `pipeline-snapshot.md` carried 0 `^- held:` lines across all 189 revisions from 11-24 20:00Z to 11-28 12:00Z
  (control `dispatch`: 1607 in the same set). The holds lived only in `wave-plan.md:66-72`. The validator printed
  `held-stories: OK -- 19 stories` at 11-26T10:25:58Z (transcript `d624a92f`) because the shipped population counts
  `ready-for-dev` only, and every story was `draft` (E1's reading).
- 1.3's and 2.2's plan holds carry no token ("1.1's dev branch tip exists", :68; :69). Under 1a's grammar they are
  external holds: AGED-HOLD fires, UNBLOCKED never does.

E1's build closes the first gap. Under its item (4), while `current_step_file` is `implementation.md`, a `draft` story
with no snapshot hold and no In-Flight row reads UNACCOUNTED (exit 1, re-printed at every `--activity` call). E1 states
that s324's shape would have read UNACCOUNTED for 1.2, 2.2, 1.3, 3.2 and 1.4 from the first transition after wave 1. Its
false-positive set is being measured by E1. **Nothing closes the second gap.** A free-text hold silences UNACCOUNTED,
and no program checks that a content edge became a token hold (E1's words: "an OPEN GAP"). This item closes it for every declared content edge (§4 names what stays open).

Waste on the record, split by what recovers it:

- **2.2: up to 44.2 h, and only B recovers it.** 2.2 reads 2.1's output (2-2 L29 "follows story 2.1 (same stack file and
  test file)"; 2-1 L55 "story 2.2 extends the same enumeration … moves the pin from 21 to 23"). Its plan hold carries no
  token ("2.1's dev branch tip exists", `wave-plan.md:69`). Copied into the snapshot as written, it silences UNACCOUNTED,
  never reads UNBLOCKED, and only AGED-HOLD nags. With `needs_tip: [2.1]`, MISSING-HOLD forces the token hold that 1a then
  frees on 2.1's tip (first commit `4f481d163` 11-24 21:31:36Z). The 44.2 h is ai-dlc-6c's reader's late-start figure
  (dispatch 11-26 17:36Z), not re-derived.
- **1.3: up to 52.9 h, and only B recovers it** (ai-dlc-6c's reader's late-start figure). No story text supports a hold
  on 1.3 (§2's 1.1 → 1.3 row), so with B 1.3 carries no `needs_tip` and is in wave 1. The plan's tokenless hold on it (:68)
  is the same shape as 2.2's: 1a cannot free it. Of the 52.9 h, 8.7 h ran after 1.2 and 2.2's dispatch (11-26 17:36Z, the
  same reader's figure) to 1.3's base commit `d05736655` (11-27 02:16:20Z; dispatch record `3db2f0d3d` 02:19:56Z). Of
  that, 1.5 h was the chain predicate (5.1 merged, `1005f7728` 19:07:43Z) and 7.1 h lead latency. B recovers it only if
  the lead runs B's rendered holds instead of copying the plan's tokenless line (§4, what B does not make unreachable).
- **3.2: 1a's, not B's.** 3.2's plan hold already carries a literal token (`dispatch with base
  dev/sprint-324/story-3-1`, :70-71), and E1's UNACCOUNTED forces the plan's holds into the snapshot. Under 1a alone,
  3.2 is therefore freed on 3.1's tip (first commit `4e2428ab0`, author time 11-24 21:27:48Z; probes `b9bdf035b` 21:46Z),
  whichever reading of the 1.3 → 3.2 edge holds. The wait from 1.3's dev record (`b7fee21bc`, 11-27 03:10:07Z) to 3.2's
  promotion (`ca96dc32c`, 20:47:57Z), about 17.6 h, is the Q1 adversary's derivation and belongs to 1a. B adds only the
  missed 1.3 → 3.2 edge, under the reading where it is a dispatch content edge (3.2 AC20 compares to 1.3 AC9's staged
  body, present at 1.3's first dev commit `10fb1d0d8`). The plan's DAG row for 3.2 lists only 3.1 (`wave-plan.md:31`).
  Under the other reading, AC20 is a deferred deploy-time comparison (3-2 L20, L57). That catch is a correctness catch,
  and its cost is not measured.
- **Plan accuracy.** One unsupported edge (1.1 → 1.3, above). Three missing edges: 1.3 → 3.2 (above), 5.6 → 1.2 (merge
  ancestry, 1-2 AC22; the lead rebased 1.2 by hand, 07b5aa8d 18:25Z, minutes not derived) and 2.3 → 5.9 (5.9 was added
  after the plan).
- **s323: none attributable to ordering edges.** Its late starts are item 4's (above).
- None of these is separable into in-session time, and the 2.2 and 1.3 figures overlap each other and the generic stall.

## 3. Candidate mechanisms

**A. Text only, riding 1a's token grammar.** The stories step labels each cross-story mention as content, merge-order
or none. The wave plan writes each content edge as a snapshot token hold and each merge-order edge in its
`## Land order (merge at close)` section (s324's plan already has one, `wave-plan.md:74`). The resume and join paths say
holds come only from the committed `held:` lines. Cheap, but no program reads the labels, so nothing stops a tokenless
hold or a missed content edge. A tokenless hold for 1.3 and a missed 1.3 → 3.2 edge are exactly s324's recoverable waste
above. A rule with no enforcer is a suggestion (`CLAUDE.md`, "Prohibitions need mechanisms").

**B. A declared content edge, read by a program that renders the holds and checks them.** One optional story
frontmatter key, `needs_tip: [<story>, ...]`: this story reads output the named story creates, so it is dispatched from
that story's dev branch tip. It is the only edge that holds dispatch. Merge-order edges get no key. They go in the wave
plan's Land order section, which the lead already writes and which no measured failure implicates (s323 and s324 both
merged their ordering edges in an acceptable order). A shared file, an either-order chain, or an order left to the lead
gets nothing (`_dispatch-protocol.md:208-210`).

- Reader: `sprint-status.sh list-edges`, a new subcommand of the program that already parses story frontmatter
  (`derive-stories`, `core/skills/ai-dlc/templates/story-fields.md:11-13`) and whose `list-stories` the held-stories
  validator already calls. It prints one `<key>\t<predecessor key>` line per declared edge. It refuses (exit 2) a name
  that resolves to no story of the sprint, a self-edge, or a cycle.
- Rendered holds: with `--holds`, it prints, for each story with a `needs_tip`, the exact
  `snapshot-update.sh --open-item 'held: <id> until dispatch on dev/sprint-<N>/story-<idx> since <epoch>'` command, one
  per predecessor. The lead runs these lines and never retypes them (`.claude/rules/mechanism-design.md`, "Render
  safety-critical output"). The token form is 1a's; the build cites E1's landed grammar and does not restate it.
- Checks, two findings in `validate-held-stories.sh` (E1's file; the build rebases on E1's landing), same tier as E1's
  UNBLOCKED, and added to implementation's exit set beside it. `MISSING-HOLD <key> <predecessor>`: an undispatched story
  whose `needs_tip` predecessor has no token hold naming it. `UNDECLARED-HOLD <key> <predecessor>`: a token hold naming a
  predecessor that the story's `needs_tip` does not list. A sprint in which no story carries `needs_tip` prints one
  `edges: PENDING -- no story declares needs_tip` line and neither finding, so a consumer that has not adopted the key is
  not wedged (`.claude/rules/mechanism-design.md`, "Never ship a check that wedges live work").

**C. A whole wave-plan generator** (waves, holds and merge order from B's edges plus a per-story file-ownership manifest,
discharging `_dispatch-protocol.md:233-235`'s removal condition). No measured failure needs the ownership half, and no
story carries a manifest. Not proposed. B's `list-edges` is the input C would read.

## 4. Recommendation: B, plus A's text as its step carriers

B is the only candidate whose enforcer reaches a failure on the record that 1a does not. A tokenless hold on a real content
edge (2.2) reads MISSING-HOLD once 2.2 declares `needs_tip: [2.1]`. The lead then runs the rendered token hold, and 1a
frees it. A hold no story supports (1.3) does not arise from B's rendered lines at all, because 1.3 declares nothing.
MISSING-HOLD also fires on the plan's missed edges (3.2 ← 1.3, 5.9 ← 2.3). A's three-kind label becomes the stories step's
text for writing `needs_tip` and the Land order section.

**Where the resume rule lives.** s324's two re-derivations of the chain (transcript `07b5aa8d` 11-26 17:26-17:30Z;
`12199375` 11-27 02:21Z) both followed a fresh `SessionStart:startup` plus `/ai-dlc resume`. Neither followed a
compaction: the first `compact_boundary` in `07b5aa8d` is at 18:32:25Z, and the PostCompact block first appears then;
`12199375` has none. The shipped hook matcher is `"compact"` (`templates/settings.json.template`), so
`core/hooks/ai-dlc-recover.sh` was not loaded at either moment. The rule therefore goes on the two paths that run on
every resume and every join:

- `core/skills/ai-dlc/steps/route.md`'s resume branch (:70-83), which carries no hold rule today (`grep -c held` = 0);
- `_gate-procedures.md`'s join paragraph (:55), pinned as `gp-held-validator` at `core/fixtures/process-rule-pins/run.sh:537`.

`ai-dlc-recover.sh:686-689` gets the same sentence as a secondary carrier for compactions.

**What B makes unreachable.** This holds once a sprint declares `needs_tip`, and only for TOKEN-SHAPED holds and DECLARED
edges. Two states can then no longer reach implementation's exit undetected: a declared content edge with no token hold
(MISSING-HOLD), and a token hold with no declared edge, which includes a hand-written token hold for an ordering edge
(UNDECLARED-HOLD). An ordering edge has no key, so it gets no rendered hold. With 1a, a met token hold reads UNBLOCKED.
1a adds UNBLOCKED, HOLD-UNEVALUABLE and NEEDS-MERGE to the set that blocks implementation's exit (E1's amended contract,
by SendMessage, batch 273, not landed).

B does NOT make these unreachable:
- **A free-text hold** with no token, such as the plan's 1.3 line or the resume chain written as `held: 1.3 until 5.1
  merges`. It lies outside both findings' populations. It silences UNACCOUNTED, and only AGED-HOLD reaches it. By E1's
  contract, neither UNACCOUNTED nor AGED-HOLD is in implementation's exit set, so a tokenless hold for an undeclared story
  can be carried out of the step. That is the shape of the motivating case, and B does not fire on it unless the stalled
  story has a `needs_tip`. Closing this residual means adding UNACCOUNTED (or a tokenless hold on a story with no
  `needs_tip`) to the exit set. That set is E1's; this design names the residual and does not decide it.
- **A content edge the stories step failed to declare.** The successor is dispatched from the sprint HEAD, and its gate 1
  finds the missing content.
- **A sprint that declares nothing.** It reads PENDING, today's behaviour.

**Consumer cost.** One optional frontmatter key the stories step writes. A sprint with none reads PENDING. Once a sprint
declares any edge, the two findings block implementation's exit until the holds match the declarations. The fix is
always to run the rendered `--holds` lines or correct a key, never an operator decision.

**False-positive set, by hand back-fill (no shipping code exists; work item 7 re-measures with it).** s324 keys
back-filled from §2's content class: 1.2 `[1.1]`, 1.4 `[1.2]`, 2.2 `[2.1]`, 3.2 `[3.1, 1.3]`, 5.9 `[2.3]`. The plan's
holds as copied into the snapshot (`wave-plan.md:66-72`). MISSING-HOLD fires on 2.2 ← 2.1 (the tokenless hold), 3.2 ←
1.3 and 5.9 ← 2.3 (both missed edges): three true catches. UNDECLARED-HOLD fires on 1.3 ← 1.1 only if that hold is
written with a token, which would be a true catch at 0 h. As copied it is tokenless, so neither finding fires on it
(§4's residual). Result: 0 false positives. Hand classification choice recorded: 5.9's edge is written "dispatched only
after 2.3 merges" (5-9 L115), so it is a content edge whose author chose the merge. It is counted as content here, and
the build's contract adversary must rule on it. s323 cannot be scored the same way. Its holds were merge-keyed with no
token, so MISSING-HOLD would fire on all five content edges (1.2, 1.3, 2.3, 3.2, 5.2). Under the 0.1189.0 tip rule that
is correct, because each should have been a tip hold. All of this rests on one sprint's hand back-fill.

## 5. Build work list (next batch)

The build owner verifies each premise first and rebases on E1's 1a landing.

1. `core/skills/ai-dlc/steps/stories-test-strategy.md:434`: replace "Order dependencies explicitly" with the three
   kinds. Content writes `needs_tip`. Merge-order is a line for the wave plan's Land order section. None writes nothing.
   Cite `_dispatch-protocol.md`'s land-order rule. The contract adversary walks s323's and s324's story files under the
   new text, and its classification must match §2.
2. `core/scripts/sprint-status.sh`: `list-edges` and `list-edges --holds` (§3 B). A schema row for `needs_tip` if story
   frontmatter keys are declared in `core/schemas/sprint-status.json` (verify first).
3. `core/skills/ai-dlc/steps/_dispatch-protocol.md:217-226`: the wave plan's holds are the `--holds` lines, run, never
   retyped. Merge-order edges go in `## Land order (merge at close)`. Write it as a new paragraph, never mid-paragraph
   (the `dp-wave-held` pin, `core/fixtures/process-rule-pins/run.sh:538`).
4. `core/scripts/validate-held-stories.sh`: MISSING-HOLD, UNDECLARED-HOLD and the PENDING line. Header grammar extended.
   `core/skills/ai-dlc/steps/implementation.md:743` exit set extended.
5. The resume rule, "holds come only from the committed `held:` lines, never from story prose; dispatch each
   UNBLOCKED", goes in three places. `core/skills/ai-dlc/steps/route.md` resume branch. `_gate-procedures.md:55`, as a new
   sentence that keeps the `gp-held-validator` pin's anchor intact. `core/hooks/ai-dlc-recover.sh:686-689`, secondary.
6. Fixtures. `core/fixtures/held-stories`: MISSING-HOLD fires and its near-miss stays quiet; UNDECLARED-HOLD fires and
   its near-miss stays quiet; a sprint with no keys reads PENDING; an external hold stays quiet; arm S2 extended to the
   route.md sentence. A `list-edges` cell each for an unresolved name, a self-edge and a cycle, plus the exact `--holds`
   line.
7. Re-measure §4's false-positive set with the shipped validator on a `file://` clone of graph, with s324's story files
   back-filled, and record the reading in BL-1186.

Done condition stays BL-1186's `Outcome measured:` line, read on the first complete sprint after these items and 1a
ship. The baseline for this item is §2's, calendar upper bounds on s324 that overlap each other: 2.2 up to 44.2 h and 1.3
up to 52.9 h, recoverable only by B; 3.2's 17.6 h is 1a's; s323 none. Read the outcome against these and the residual in
§4: a tokenless hold carried out of implementation.

## 6. Choices for the lead (operator questions batched by ai-dlc-40)

The goal ("a story declares an ordering edge apart from a content edge, so wave planning ignores ordering-only edges")
can be met two ways. They differ in whether a program reads the declaration.

- **(a) B, plus A's text as its carriers (recommended).** One optional frontmatter key, `needs_tip`, with rendered holds
  and two findings. It is the only form whose enforcer reaches s324's waste that 1a cannot (2.2 up to 44.2 h behind a
  tokenless hold; 1.3 up to 52.9 h behind a hold no story supports). It leaves one residual for E1's exit set (§4): a
  tokenless hold on a story with no `needs_tip`.
- **(b) A only.** Text in the stories step, wave-plan rule, resume path and join paragraph, with no new field and no new
  finding. The declaration is a prose label no program reads, which narrows the goal to guidance. It leaves E1's open
  gap (a content edge written as a tokenless hold) open.
