# Q2 — Check 29 rubric and a SPEC shape lint (BL-819 item 4e)

Batch 273, cluster Q2, owner ai-dlc-a9, lead ai-dlc-40. Design only: no `core/`, `scripts/`, `templates/` or fixture
change. Graph was read with read-only git commands. Every program that read graph ran on a `file://` mirror clone with
`origin` removed.

## 1. The problem, from the record

**Where.** The planning gate at the end of graph sprint 324's architecture step, on the `carry-over` variant. Carry-over
has no requirements gate, so this gate is the first to grade `_bmad-output/specs/s324/base-capital-path-close-out/SPEC.md`
under Check 29 (`gate-validation.md`, `### 29. Spec kernel integrity`).

**Baseline (derived here).** Graph `main` 4a66b7ce2 holds six verdict files,
`_bmad-output/implementation-artifacts/s324/gate-adjudication/planning-20261123T<nonce>Z.verdict.json`. The times are
the nonce in the file name and the file's `generated_at`:

| Nonce | Non-PASS checks | Grading (min) | From the previous verdict to this nonce (min) | SPEC graded (sha256, as the verdict cites it) | Graph blob |
|---|---|--:|--:|---|---|
| 203015 | 29 | 6.4 | – | not cited | not identified |
| 205655 | 3, 29 | 6.8 | 20.2 | not cited | not identified |
| 211836 | 29 | 5.9 | 14.9 | 7a3e5327 | 7d1717b18 |
| 213658 | 29 | 6.9 | 12.5 | cb0e6bb6 | 9d29d42d7 |
| 215949 | 29 | 6.5 | 16.0 | a3ed1eb7 | 6ee585fe9 |
| 230026 | none | 5.4 | 54.1 | a989712b | 99731c1c7 |

From the first nonce to the last verdict took **155.6 min**: **37.9 min** of grading over six nonces and **117.7 min**
of repair between them. Each blob was mapped by hashing every s324 `SPEC.md` blob in the mirror with `shasum -a 256`
and matching it to the hash the verdict cites. ai-dlc-6c's reader gives 174 min, $18.7 in gate spawns, and 46.1 min of
operator wait inside the 54.1 min interval (`findings/step-architecture.md` J1, J2). Those figures cover a wider window
and were not re-derived here; they are hypotheses and an upper bound on s324. **Dollars are 6c's and were not
re-derived:** nonce 5 at about $2.1 and the whole loop at $12 to $14 (`findings/step-gate-validation.md` K5,
`step-architecture.md` J1).

**History.** Graph `main` holds Check 29 rows in two places: `_bmad-output/implementation-artifacts/s*/gate-adjudication/`
and the older `_bmad-output/gate-adjudication/`. Together they hold 101 rows and 10 FAILs:
- 4 FAILs in the older directory, from 2026-07-28 to 2026-08-29.
- 1 FAIL at s315 (`planning-20260929T051800Z`, clause 2), which the next pass cleared.
- 5 FAILs at s324, these nonces.

The PASS rows include NOT-YET-AUTHORED rows, such as s324's `planning-20261123T012050Z` and `T014039Z`.

**What each FAIL rested on** (each pass's evidence field, read in full):

| Pass | Clause | Criterion the grader applied | Sites |
|---|---|---|---|
| 1 | 5 | The subject of SHALL must be the system; a config value, file edit or process step fails | 12 lines |
| 2 | 5 | "A read/record/sweep in subject position does not change what the bullet requires" | 6 lines left after pass 1's subject swaps |
| 3 | 5 | It states its own line: a test outcome or a read of deployed state is observable; produce/enumerate/record/take/build is an obligation | 6 lines, called "NEW independent findings" |
| 4 | 8 | Restatement: the same rule in two places | Constraints (l)/(m) against (e)/(g), CAP-9, CAP-5 |
| 5 | 5 | Template shape: one bullet with no SHALL | `SPEC.md:127`, the CAP-17 pointer the dedup created |
| 6 | – | PASS; clause 8 "dense but acceptable" | – |

**Grader drift (measured).** For each line pass 3 flagged in blob 7d1717b18, `carry.py` searched the blobs pass 2 could
have graded for the same text. Pass 2's sha is not cited, so the candidates are the eight s324 blobs committed before
its nonce. Pass 3 flagged **3 of its 6 sites on lines pass 2 had already graded unchanged**:
- `:90` is unchanged in all eight candidates, so pass 1 had graded it too.
- `:53` is unchanged in seven of the eight. The exception is the first blob, 9ec69860d.
- `:55` is unchanged in the two latest candidates.

The other three were changed by the repair. Pass 4's three sites and pass 5's one site are all on lines the repairs
changed. So the loop had two separate causes:
- **Rubric drift.** Passes 1 to 3 each applied a different line, and none of them listed every site.
- **Repair damage.** Passes 4 and 5 failed on defects the repairs had introduced: a restatement, and then a pointer.

**Why the rubric drifts (the text, at `### 29.` on origin/main 70c7de7bb).**
- **Clause 5 defines no observable response.** It lists five templates, and it FAILs "a configuration value, a flag, or
  a file edit instead of an observable response". It does not say what an observable response is. It also does not say
  whether its unit is the field or each bullet. Each grader supplied its own answer.
- **Clause 5's templates are stricter than any grader applied.** Every pass accepted bullets that the literal grammar
  (`THE <system> SHALL`, `IF …, THEN THE …`) rejects. The PASS version has 6 such bullets, for example
  `IF …, THEN load and PUT SHALL refuse it` and `BOTH runs SHALL exit 0` (measured in §4).
- **Clause 8 is the two words "Lean prose."** BMAD's own Spec Law (graph `.claude/skills/bmad-spec/SKILL.md`, rule 8)
  says "Every sentence carries load-bearing content". Passes 1 to 3 flagged density and declined to FAIL on it. Pass 4
  FAILed on restatement, and pass 6 called density acceptable.
- **Nothing requires a complete list.** A FAIL may name some sites, so the next pass finds more.
- **No program checks shape.** The template scan that would have caught pass 5's defect in seconds exists only as a
  grep that the pass-6 grader composed for itself.

## 2. Candidate mechanisms

| # | Mechanism | Removes | Does not remove |
|---|---|---|---|
| A | Rubric text: define clause 5's line, per bullet; define clause 8; require a complete list | Pass 2/3 drift; the 3 unchanged-line sites move into pass 1's list | Pass 1's substance findings (real); pass 4's paraphrased restatements |
| B | Shape lint `validate-spec-shape.sh`, run as the author's last action and after every repair | Nonce 5: one bullet with no SHALL | Any substance judgment; any paraphrase |
| C | A planning-gate script arm running the same lint | A skipped lint, caught at the gate by a script and not by an LLM pass | Same as B |
| D | 6c J1's "re-grade only lines changed since the last pass" | Grading cost | — **rejected:** on s324 it would have PASSed the three real defects pass 3 found on unchanged lines (`:90`, `:53`, `:55`) |
| E | Move Check 29's LLM grading to the requirements step | The gate being the first grader on carry-over | Outside 4e: it moves a gate check between steps. Left to J1's owner. The rubric text A is what any grader there would apply. |

## 3. Recommendation

Build **A + B + C**. Do not build D.

### 3a. The rubric fix (Check 29 body; clause numbers unchanged, because verdicts and prose cite "clause 8")

Replace clause 5 and clause 8 with the following, and add the completeness and repair paragraphs.

- **5. Shape, per bullet.** Every bullet of every `success` field starts with one of `THE`, `WHILE`, `WHEN`, `WHERE`,
  `IF` and contains `SHALL`. A single-line `success:` value is one bullet. `scripts/ai-dlc/validate-spec-shape.sh`
  decides this. The grader reads that script's output and does not re-derive it.
- **5. Substance, per bullet: name the decider of each SHALL response.** The grader judges what each `SHALL` asserts.
  Each response is decided by one of:
  - a test outcome;
  - a program's output;
  - a read of the system's own built or deployed state or output (a response, refusal, log line, alarm, API reply,
    built default or stored config).

  A response decided only by a person's act is an obligation: an operator firing, a story editing, a read being
  taken, something being built. So is a response decided only by a record that evidences work: a diff read, close
  record, enumeration, disposition list, re-derivation, or backlog or ledger entry. An obligation response FAILs and
  moves to Constraints. A qualifier clause around an observable response is a NOTE, never a FAIL. A qualifier says
  how the response is evidenced ("with a recorded mutation-RED"), what ordering applies ("the test lands before …"),
  or what is recorded if the observation never comes ("recorded as an unresolved risk").
- **5. Substance, per capability.** At least one bullet states the system's response to a trigger, so a setting that
  does nothing fails some bullet. A capability whose bullets only state setting values FAILs. This is the
  config-delta case the clause exists for.
- **8. Lean prose.** A requirement stated twice FAILs. That means two `SHALL` responses, or a `SHALL` response and a
  Constraints item, or two Constraints items, that state the same requirement on the same subject with neither citing
  the other. The grader names both sites, and the repair keeps one home. A second mention that cites its home ("the
  ordering is the Order constraint's") is a reference. A qualifier clause that repeats a Constraint is a NOTE. Length
  and density alone are a NOTE, never a FAIL.
- **Complete list.** A FAIL lists every unmet site in the whole SPEC, per clause, with its line. A later pass that
  FAILs a line unchanged since an earlier pass of the same series graded it cites that earlier row.
- **Repair.** A repair recasts a bullet or moves it to Constraints. It never replaces a bullet with a pointer to
  another bullet. The repair's last action is `validate-spec-shape.sh` exit 0.

**Control: the line against every site on record.** This is a hand classification, so it is a judgment and not a
derived count. Sources are each pass's evidence and the bullet text in the graded blobs.

| Site (pass) | Decider under the line | Line says | Graders said |
|---|---|---|---|
| p1 `:26` "token1 SHALL stay TEL" | config file (record) | FAIL | FAIL |
| p1 `:38`, `:86`, `:102` deploy follows / operator fires / deploy waits | person's act | FAIL | FAIL |
| p1 `:40`, `:59` no story edits the flag / the edit changes no byte | diff (record) | FAIL | FAIL |
| p1 `:45`, `:92`, `:100`; p2 `:45`, `:91`, `:99` close record / backlog / window-read file | record | FAIL | FAIL |
| p1 `:84` "stored config SHALL already carry … through the operator's PUT"; `:85` "live Base config SHALL already show … by a read-only GET, or ELSE the staged PUT" (blob cbf944ee9) | stored-config read (observable); operator PUT and ELSE route are qualifiers | PASS, qualifier NOTE | FAIL (**differs**) |
| p1 `:28`, p2 `:28` sweep reports test dispositions | record of test-file edits | FAIL | FAIL |
| p2 `:40` "read of that diff SHALL find no edit" | diff (record) | FAIL | FAIL |
| p2 `:92`, p3 `:89` "the run SHALL count toward 2/5 only if …" | an accounting rule over records | FAIL | p2, p3 FAIL; p4 PASS on the recast `:88` "THE run SHALL pass … count SHALL equal" (test + deployed read) |
| p3 `:55` enumeration SHALL show; `:96` "SHALL find the surviving arms as the re-derivation finds them"; `:90` read SHALL be taken; `:58` SHALL NOT be built | record / person's act | FAIL | FAIL |
| p3 `:53` observable test-fail plus "added to the JSON … with a recorded mutation-RED" | observable + qualifier | PASS, qualifier NOTE | FAIL (**differs**) |
| p3 accepted `CAP-4 :48`, `CAP-6 :64`, `CAP-2 :37`, `CAP-13 :111` | deployed read / test | PASS | PASS |
| p4–p6 accepted `:26` staged config "a test pinning that value" (blob 99731c1c7) | test | PASS | PASS |
| p4–p6 accepted `:39` "built-in config SHALL report … true" | built default (system output) | PASS | PASS |
| p4–p6 accepted `:57` "WHEN the log group and filter set are read, no gas-abort alarm line SHALL exist" | deployed read | PASS | PASS |
| p5–p6 accepted `:80` "default config built from code, IT SHALL carry no …" | built default | PASS | PASS |
| p5 `:127` "The CAP-10 test-lane bullet applies…" | – (shape) | FAIL (shape) | FAIL |
| p4 (l)/(m) vs (e)/(g); CAP-9 `:88` vs (l); CAP-5 `:57` vs (g)/(m) | – (clause 8) | FAIL (restatement) | FAIL |
| p1–p3 density, `:136` "~5 KB run-on" | – (clause 8) | NOTE | not FAILed |

**Whole PASS version (blob 99731c1c7).** Every `SHALL` response in all 59 success bullets was extracted (graph lines
23 to 127) and classified. Every response is decided by a test, a program's output, or a read of the built or
deployed system. Examples: `:93` and `:94` "THE parametrized leaf-by-path table SHALL show" is a test table, and `:126`
"the one pinned structural parse" is a program's output. Every one of the 17 capabilities has a behaviour bullet.

The obligation clauses the adversary found in this version are all qualifiers, so each is a NOTE:
- `:49`, `:84`, `:104` "recorded as an unresolved risk"
- `:55` "or recorded deliberately unalerted"
- `:78` "the list taken from the redacted Matic GET"
- `:80` "written red-first"
- `:82` "lands first"
- `:109`, `:119` "with a recorded mutation-RED", and `:119` "the test lands before CAP-1's dispatch change"

Clause 8 over the same version:
- `:96` and `:82` cite the Order constraint, so they are references.
- `:119`'s ordering repeats Constraints `:150` inside a qualifier, so it is a NOTE.
- CAP-9 `:88` and CAP-14 `:114` hold the SSM-count rule for two different runs, so they are different subjects.

**So the line passes the version the graders passed.** It differs from a grader at 3 sites: p1 `:84`, p1 `:85` and p3
`:53`. Each grader FAILed one of these where the line gives PASS with a NOTE. No pass's verdict changes, because p1
had 10 other sites and p3 had 5 other sites. Pass 4's clause-8 sites are Constraints-to-Constraints and
`SHALL`-to-Constraints restatements with no citation, so the line FAILs them too. **Not classified:** the bullets of
the five FAILed versions that no pass named.

### 3b. The shape lint, `core/scripts/validate-spec-shape.sh`

**Two forms:**
- **File form.** `validate-spec-shape.sh <SPEC.md>` is what the author and every repair run as their last action:
  the `pm-escalated` dispatch in `requirements.md` §4(b) and `discovery.md` §4b, and any remediator repairing the
  SPEC. Both roles keep Bash; graph's rendered `pm-escalated.md` and `remediator.md` disallow only `Agent`.
- **Gate form.** `validate-spec-shape.sh --sprint <N> --gate-step <step.md>` resolves
  `_bmad-output/specs/s<N>/*/SPEC.md` itself, requiring exactly one. It is the form of the arm in §3c, because
  `gate_run.py`'s `build_argv` fills `{SPRINT}` and `{STEP}` and has no slug placeholder. A glob in an arm would exit
  2 when the directory is absent.

**Exit codes:**
- 0: clean. `WARN` lines may print.
- 1: a finding.
- 2: a refusal: the file is unreadable, there is no `## Capabilities` heading, or the gate form resolves more than one
  SPEC.
- 3: gate form only. It prints `NOT-YET-AUTHORED` when `--gate-step` is the variant's opening step and
  `_bmad-output/specs/s<N>/` does not exist. This is Check 29's own scope paragraph, and `validate-request-coverage.sh`
  uses the same convention. Where the directory exists and no SPEC is in it, the result is exit 1, a real absence.

Each finding prints `<file>:<line> <arm> <CAP-id> <text>`.

**Grammar.** A success field is either the inline value of `**success:**` or `**success (<label>):**`, or the list
items indented exactly 4 spaces under it. Items nested deeper belong to the item above them and are joined into it.
A line with no list marker is a wrapped continuation and is joined into the item above. A 2-space item with no bold
field label ends the field and is not a success bullet. Measured: 16 nested items in s322's `CAP-6` across four
versions, and 1 two-space item in s303.

Arms, and only these:

- **S1.** Each `- **CAP-<id>**` block has a non-empty `intent:` and at least one success bullet.
- **S2.** Each success bullet, after stripping a code fence and a leading bold label, matches
  `^(THE|WHILE|WHEN|WHERE|IF)\b.*\bSHALL\b`.
- **S3.** `## Non-goals` holds at least one bullet.
- **S4.** No `CAP-<id>` is defined twice.
- **S5 (WARN).** No sentence of 8 or more words appears twice in the file. The body is unwrapped before it is split
  into sentences. It prints `WARN` with both lines and exits 0, so the author resolves it and the grader decides it
  under clause 8. It is a WARN because its one real hit, the CAP-10/CAP-17 test-lane bullet, states the same text
  about two different capabilities' test files. That is not a restatement under §3a's same-subject definition.

Dropped, on measurement (§4):
- **Literal EARS grammar** (`THE <system>`, `IF …, THEN THE`). It fires on 100 bullets, including 6 in the PASS version.
- **Memlog CAP-id cross-check** for clause 6. It fires on 5 versions across 4 sprints whose graded rows PASSed.

Clauses 2, 3 and 6, the substance half of clause 5, and paraphrased restatements stay with the grader.

**What it makes unreachable.** After the lint, these cannot reach a gate adjudicator: a success bullet with no
leading EARS keyword or no SHALL, a missing intent or success, an empty Non-goals section, or a duplicate CAP id. The
one exception is the author skipping the lint, and arm C closes that.

**What it does not:**
- A pointer rewritten as `THE CAP-10 test-lane bullet SHALL apply to this capability` passes S2. The no-pointer repair
  rule in §3a stays the grader's.
- A paraphrased restatement stays the grader's.

### 3c. The gate arm

Add a new enforcement-map id **`29a`** with:
- `title`;
- `gate_types: [planning]`;
- `adjudication: script`;
- `hard_block: true`;
- `enforcer: [core/scripts/validate-spec-shape.sh]`;
- `call_sites`;
- `ci_workflow: ~`;
- `fixtures:` naming the new fixture.

Entry `28` is the pattern. Check 29 keeps `adjudication: llm`, and its body tells the adjudicator to read `29a`'s
output for the shape half.

The `planning.arms` row is
`29a<TAB>script<TAB>validate-spec-shape.sh --sprint {SPRINT} --gate-step {STEP}<TAB>legacy<TAB>skip=pre-adoption,rc3`.
- `skip=pre-adoption` runs Check 28's validator itself (`gate_run.py` `pre_adoption`).
- `rc3` is the exit-3 NOT-YET-AUTHORED case. Check 29's body says that case is deliberately not `EXAMINED NOTHING`,
  so `skip=empty` would be wrong.

The arms header says "one row per enforcement-map id rendered for this gate type". The rendered set is the
`GATE_MANIFEST` block in `gate-validation.md` (`validate-gate-manifest.sh` GM3). So `29a` also needs that block's
`planning` row, and a `CHECK_LOADED: 29a` anchor without the row is an orphan (exit 1).

## 4. False-positive set, measured on graph's real SPEC versions

**Population.** Every distinct `_bmad-output/specs/s*/*/SPEC.md` blob reachable from any ref of graph, via `git
rev-list --all` and `ls-tree` on a mirror clone: **78 commits, 65 distinct blobs, 24 paths (s299 to s324), 2,029
success bullets.** 16 of the 65 blobs are s324's.

Limits of this population:
- It holds committed versions only.
- It is graph only, the one consumer.
- The blobs passes 1 and 2 graded are not identified by sha.

**Program.** `lint.py`, a Python prototype of S1 to S5 plus the two dropped arms, using §3b's grammar. Nested items
are joined to their parent; with that rule S2 still reads 5. It is a second implementation. Build item 6 re-runs the
shipped script over the same population and must reproduce these counts.

The adversary counted bullets independently and found 1,643 list items under success fields: 1,626 at indent 4, 16 at
indent 6 and 1 at indent 2. All 17 non-4-space items are covered by the grammar rule.

| Arm | Versions hit | Bullets/items | Classification |
|---|--:|--:|---|
| S1 intent/success | 0 | 0 | Never fired. The first prototype run gave 4 hits, all parser false positives (`success (<label>):` fields in s304/s307/s308/s309), fixed in the grammar above. |
| S2 shape | 5 | 5 | All true. **s324 blob 6ee585fe9 `:127`**, the exact pass-5 FAIL, and the only hit in any s324 version. **s322 `CAP-6 :42`** in four versions ("BEFORE the wrap merges, a read-only GET … SHALL record"), repaired before s322's first graded version: that grader's 117-line SPEC is blob a4ffc035b, which has no hit. Before the code-fence and label fixes there were 46 hits in 11 versions. 41 of them, in 6 versions from s303 to s311, were EARS values that were backticked or labelled. |
| S3 non-goal | 0 | 0 | Never fired. |
| S4 duplicate id | 0 | 0 | Never fired. |
| S5 duplicate sentence (WARN) | 12 | 12 | One duplicate in 12 s324 versions: the CAP-10 test-lane bullet repeated verbatim under CAP-17. Its dedup created the pass-5 pointer. No grader named it. The two identified graded blobs that hold it, 7d1717b18 (pass 3) and 9d29d42d7 (pass 4), FAILed on other sites. Before the unwrap fix there was also one s314 hit, a hard-wrapped line fragment, now gone. |
| dropped: literal EARS | 25 | 100 | False positive against the graders: 6 of the bullets are in the PASSed s324 version (99731c1c7). |
| dropped: memlog CAP ids | 5 | 8 | s301 (4 ids), s302, s308, s317; each sprint's graded rows PASSed. |

**Controls.**
- Positive: S2 fires on the pass-5 blob, and only on `:127`.
- Near-miss: the PASSed blob 99731c1c7 reads 0 on S1 to S5.
- S1, S3 and S4 never fired, so each needs a seeded offender and a seeded near-miss at build (item 5).

**What the lint alone would have removed on s324.** Nonce 5: its 6.5 min of grading and the 54.1 min until nonce 6, of
which 46.1 min was operator wait (6c's figure). That is an upper bound. A clean lint would still have meant one repair
before nonce 5, and S5 would have flagged the duplicate at authoring. It removes nothing from passes 1 to 4.

## 5. Build work list (next batch)

1. `core/scripts/validate-spec-shape.sh`: both forms, the grammar, arms S1 to S5, and exit 0/1/2/3, as §3b states
   them. `scripts/install.sh` derives its copy set from `core/scripts/` and needs no edit.
2. `core/skills/ai-dlc/enforcement-map.yaml`: new entry `29a` with every field §3c lists, plus a sentence in entry
   `29`'s `why` naming `29a` as its shape half. Add the `core/skills/ai-dlc/gates/planning.arms` row exactly as §3c
   spells it.
3. `core/skills/ai-dlc/steps/gate-validation.md`. Anchor by heading, not line: another owner edits this file in batch
   273.
   - At `### 29. Spec kernel integrity`, replace clause 5 and clause 8 with §3a's text, add the completeness and repair
     paragraphs, and point the remediation at the lint.
   - Add the `29a` body with its `CHECK_LOADED: 29a` anchor.
   - Add `29a` to the `planning` row of the `GATE_MANIFEST` block. `validate-gate-manifest.sh` GM3 fails without it.
4. Make the restatements cite: `steps/discovery.md` §4b ("Every capability's `success` field MUST be in EARS form"),
   `steps/requirements.md` §4(b) (the EARS bullet), and `team-roles/pm-escalated.md` ("Restating an intent as an
   observable behavior"). Each cites Check 29 clause 5 and gains the instruction "run
   `scripts/ai-dlc/validate-spec-shape.sh <SPEC.md>` as your last action; return only on exit 0". Locate each by its
   text: other owners edit `requirements.md` in batch 273.
5. A new fixture under `core/fixtures/`. Read `.claude/rules/fixture-ship-decl.md` before creating it: it decides the
   fixture's ship declaration, and through that whether `uninstall.sh` and the manifests change. It holds a seeded
   offender and a seeded near-miss for each arm:
   - S1: a missing intent, against a labelled success.
   - S2: a `BEFORE …` bullet and a pointer bullet, against a backticked EARS bullet, a wrapped one, and an EARS
     bullet with nested non-SHALL items.
   - S3: an empty Non-goals section.
   - S4: a duplicate CAP id.
   - S5: a verbatim duplicate rule gives WARN and exit 0, against a hard-wrapped repeated fragment, which gives no WARN.
   - Exit 2 on a file with no Capabilities heading, and on a gate-form sprint holding two SPECs.
   - Exit 3 on a gate-form sprint with no specs directory at the opening step.
   - Exit 1 on a later step with no specs directory.
   BL-868 applies: no load-dependent assertion.
6. A one-time hand run (not a fixture) of the shipped script over §4's population. Pass it graph's SPEC.md blobs from
   a `file://` mirror. It must reproduce:
   - S2 = 5 hits: s324 `:127` and four s322 `CAP-6 :42`.
   - S5 = 12 WARNs.
   - S1, S3 and S4 at 0.
   Record the result in the release message.
7. Close condition for 4e: the next graph sprint with a SPEC records its Check 29 rows. The reading is the count of
   Check 29 FAILs per planning gate and the minutes from the first nonce to PASS, against this file's s324 baseline
   (5 FAILs, 155.6 min).

## 6. Operator choices (sent to ai-dlc-40)

1. **The clause-5 shape bar.**
   - **(A, recommended)** A leading keyword plus SHALL, per bullet. This reproduces every form all six s324 graders
     accepted. FP set 0 in 65 versions.
   - (B) The literal templates including `THE <system>`. That is 100 bullets in 25 versions, 6 of them in the s324
     version that passed; adopting it reopens SPECs the graders accepted.
2. **S5 (verbatim duplicate sentence) tier.**
   - **(A, recommended)** A WARN with exit 0. Its one real hit states the same text about two different capabilities,
     which is not a restatement under §3a's same-subject definition. An error would force a dedup, and the s324 dedup
     created the pass-5 pointer.
   - (B) An error. The pass-5 grader's remedy treated the pair as "one rule in one home".
3. **The clause-5 substance line.**
   - **(A, recommended)** §3a as written. It passes all 59 bullets of the version the graders passed. It differs from
     a grader at 3 sites, and no pass's verdict changes.
   - (B) Keep clause 5's literal "names a configuration value … FAILs" per bullet. That fails p1 `:84` and `:85`
     again, and the bullets `:39` and `:80` in the passed version, so it reopens that SPEC.

## Sources

- Graph `main` 4a66b7ce2 (read-only), s324 verdict files as named in §1.
- Check 29 rows, all sprints: every `gate-adjudication/*.verdict.json` on graph `main`.
- Scripts, kept in the owner's scratchpad and not shipped: `lint.py` (§4), `carry.py` (pass-3 drift), `labels.py`
  (Check 29 rows).
- ai-dlc origin/main 70c7de7bb: `gate-validation.md` `### 29.`, `enforcement-map.yaml` id `29`,
  `gates/planning.arms`.
- ai-dlc-6c's findings (uncommitted, read-only): `step-architecture.md` J1/J2, `step-gate-validation.md` K5. Their
  figures are an upper bound on s324.
