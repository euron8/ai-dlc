<!-- reply 2026-12-23T06:41:43.603Z -->

**Requirements reader: s327 requirements step (engine 0.1350.0), against s325**

**Plain summary**
- s327's requirements step took **48.6 h elapsed against 6.9 h** for s325. About 38 h of that was waiting on the operator, and most of it was questions raised after the review series hit its three-pass limit.
- Up to that limit s327 looked much like s325: about $142 against $135, and about 4.7 h against 4.4 h without operator waits.
- Almost all the extra cost is what came after: four more full review passes, cuts to force the document under a byte count, and record-keeping about those cuts. That is about 78 agents, $124, 5.6 h of lead time and 34 h of operator waiting.
- The operator took the recommended option on all 15 questions.
- The sprint's requirements text grew from 61 KB to 131 KB while the number of requirements stayed at 16.

## 1. Like for like (Q1)

| | s325 | s327 |
|---|--:|--:|
| Elapsed h | 6.90 | 48.6 |
| Operator wait h | 2.52 | 38.37 |
| Lead active h | 3.48 | 8.55 |
| Agent wait h | 0.91 | 1.69 |
| Spawns | 115 | 190 |
| Subagent $ at 1 h / 5 m cache-write rate | 135 / 113 | 266 / 222 |
| Server-side advisor $, on top (iterations) | ~50 (95) | ~105 (208) |
| Compactions | 9 | 24 |

- Source: `out/steps.csv` and `spawns.jsonl`. The lead was local, so lead dollars are $0.
- The s325 $145/$123 in the previous report used sonnet cache reads at 0.2/M. The corrected pair is above.
- Advisor dollars are the `adv_sub_opus_*` tokens at opus 4/20.

**By role ($ at 1 h rate, spawns)**

| Role | s325 | s327 |
|---|--:|--:|
| Review-pass shards | 57.2 (29) | 170.9 (71) |
| Remediators | 31.9 (42) | 47.6 (81) |
| Party seats | 22.3 (32) | 22.0 (28) |
| Elicitation shards | 16.7 (10) | 14.3 (8) |
| Analyst and authoring | 7.4 (2) | 10.9 (2) |

**s327 split at the third-pass limit** (from `spawns.jsonl` and `lead.py` commit intervals)

| | Through p3 repair (13:17Z to 21:52Z, 12-13) | After it |
|---|--:|--:|
| Spawns | 112 | 78 |
| $ at 1 h / 5 m | 142 / ~118 | 124 / ~104 |
| Lead active | 3.4 h | 5.65 h |
| Ask wait | ~2.8 h | ~34.4 h |

Through p3, elapsed minus asks and one API-error stall (15:00Z to 16:07Z, 67 min) is about 4.7 h. s325 was 4.39 h.

## A. What the step is told to do

`steps/requirements.md` is 423 lines, 38,113 B, with 16 fence lines. It is unchanged from 0.1350.0 to the current tree.

| Part | Line |
|---|---|
| §0 analyst digest | :34 |
| §1 context and prior decisions | :61 |
| §2 option check | :92 |
| §3 locked requirements (lead) | :102 |
| §4 authoring chain | :200 |
| §5 validation cycle: party (seats at :388), elicitation, adversarial series with repairs | :321 |
| §6 gate (none on carry-over) | :417 |

- §3 and §5 bookkeeping is already scripted.
- `research-requirements.md` and `discovery.md` **did not run**. In the lead's window, executed calls naming them were 0 and 1, against 74 for `requirements.md`. The one is the authoring-chain Agent brief at 13:39Z, so the `discovery` segment label is an artifact.
- Graph has no requirements-specific override.

## B and C. Cost and output per part (s327)

| Part | Spawns | $ (1 h) | Lead min | Wall | Output (PRD s327 section + SPEC) |
|---|--:|--:|--:|--:|---|
| §0 to §4 | 3 | 11.5 | 22 | 43 min of spawns | 61 KB after authoring (38.5 + 22.2) |
| Party and repair | 36 | 32.7 | 33 | 10 + 42 min | 96 KB |
| Elicitation and repair | 17 | 20.1 | 37 | 8 + 19 min | 105 KB; 5C/17M/10m |
| p1 and repair | 17 | 21.5 | 47 | 10 + 19 min | 112 KB; 3C/25M/13m |
| p2 and repair | 18 | 28.4 | 31 | 19 + 19 min | 123 KB; 2C/14M/11m |
| p3 and repair | 21 | 27.5 | 33 | 11 + 16 min | 132 KB; 1C/12M/14m |
| p4 (stopped), p4v, CUT | 29 | 52.3 | 140 | ask waits 16 h and 4.8 h | CUT saved 17 B; 1C/11M |
| p5 and CUT | 21 | 31.4 | 66 | ask wait 12.4 h | 2C/8M |
| p5 record fixes | 0 | advisor only | 28 | 28 min | prose in one record |
| p6 and CUT | 14 | 22.9 | 66 | | 0C/6M |
| p7 and post-MET repair | 14 | 17.6 | 40 | | 0C/4M; MET |

The two parts the step names could not be split further: the server-side advisor dollars are not separated by part.

## D. Who reads the outputs (Q6)

Executed, non-error calls after 15:10Z 12-15 (`readers.py`), split at the architecture gate (20:35Z, taken as 20:55Z). Figures are Read calls, then other calls naming the file.

| File | Architecture | Stories |
|---|---|---|
| `prd.md` | 39 Reads (20 lead, 19 sub), 119 other | 35 Reads, 345 other |
| `SPEC.md` | 15 sub Reads, 36 other | 4 lead Reads, 36 other |
| `locked-requirements.md` | 2 Reads | 35 Reads |
| `requirements-context.md` | 4 Reads | 0 Reads |
| Adversarial records | 0 Reads | 0 Reads |
| Elicitation records | 0 calls | 0 calls |

- The control token returned nothing while the rows above are nonzero.
- After the step, `prd.md` changed by 6 lines and SPEC by 2 (commit `508a821d0`). The requirements text held.
- The product of this step is the PRD section, SPEC and locked file. The round records are bookkeeping.

## E and F. Findings and verdicts

### BLOCKER

**B1. The post-limit series is the sprint-over-sprint cost.** Figures are in the split above.
- I do not recommend cutting it. p4 and p5 have CRITICALs that look real: 38 backlog ids wrongly called status-less, and a triage set still defined the old way. The convergence reader judges the yield.
- By a crude regex, 23 of 32 post-limit CRITICAL and MAJOR findings mention a repair or ruling. Treat that as an upper bound on repair-caused findings.

**B2. The byte anchor (CUT) forced work that made new findings (Q2).**
- **What is counted:** the anchor is the whole of SPEC plus the whole of `prd.md`. At `10e9c49ac` that is 38,603 + 192,621 = 231,224, exactly the anchor.
- **What is reviewed:** the map assigns shards SPEC, two small NFR spans and the s327 section (prd lines 1133 to 1520). About 100 KB of older PRD (NFR alone is 79 KB) is in the count but assigned to no shard.
- **What it cost:** the p4 fixes grew the subject by 3,284 B. The lead asked how to close (288 min wait) and moved the derivation fences out, ending 17 B under.
- **What it caused:** p5 raised two MAJORs saying counts lost their derivation "since the CUT moved FENCE-1 out".
- **Change:** `validate-adversarial-convergence.sh:1491` (`CUT_SCOPE)`, current tree). For a planning subject, require a named removed FR or CAP rather than fewer bytes, or offer the operator one more pass directly. The p5 ruling was in effect that.
- **Upper bound:** 4.8 h operator wait, about 1.5 h lead, about $13 of CUT repair spawns, plus the p5 findings it caused.

### DEFECT

**D1. A whole review wave was dispatched past the limit and thrown away.**
- Ten p4 shards went out at 22:03Z. The lead stopped them with TaskStop at 22:10:38Z (one had already finished) and asked for a resolution at 22:12Z.
- p4v re-ran ten at 23:34Z.
- **Waste:** $23.0 / ~$19, measured spawn cost. Hours are about 0.1.
- The cause matches BL-1343 (a focus file beside the passes disarmed the cap guard). It is **fixed in 0.1354.0 and has not run on this step**. The match is from the release text; I did not reproduce it.

**D2. The cap asks are where the elapsed time went.**
- Asks after p3: 69, 961, 288, 742 and 1.4 min, or 34.4 h of the 37.1 h total ask wait.
- The 30-minute proceed rule from 0.1349.0 (`rule-11.md:245`) excludes decisions a step reserves to the operator and locked requirements. So none of the s327 asks qualified.
- All 15 questions took the badged option.
- **Option for the operator:** let a cap resolution whose recommendation is reversible (CHANGE_APPROACH) proceed on the timer. Upper bound about 34 h elapsed per sprint like this one, $0. This changes a standing safeguard, so it is the operator's ruling.

**D3. Elicitation reviewed text the operator had already overruled (Q4, item 28).**
- All D-answers were in by about 17:11Z. The shards went out at 17:20Z with the answers not yet in the text (`5074584bd` says so).
- About **14 of 32 findings** turn on those answers: 4 of 5 CRITICAL, 7 of 17 MAJOR, 3 of 10 MINOR. I classified these from headings and bodies by hand, with a regex assist.
- The reverted-swap answer (18:13Z) came after the shards.
- Item 28 was built only for carry-over evaluation. `requirements.md` has no fold-before-elicitation instruction.
- **Change:** at `requirements.md:321`, fold answered decisions through the party repair's last lane before dispatching elicitation.
- **Upper bound:** the elicitation repair, $5.8 / ~$4.9 and 19 min. Part of that work is needed anyway to apply the answers.

**D4. The SPEC and PRD twin still diverges (Q3, item 26).**
- The sentence shipped. It appears in only **2 of 6 to 11 remediator transcripts per repair round**, 16 of 81 in all.
- At least 6 MAJORs in p3 to p6 are CAP/FR mismatches, read by title and body. Examples: SPEC CAP-4 missing ruling 8, the CAP-5 trigger, and "deleted from FR-4 but left in CAP-4".
- **Larger redesign:** the same requirements live twice (SPEC 39 KB, PRD section 91 KB). Make the FR cite its CAP instead of restating it.
- **Upper bound:** about one pass, p6 ($21 and about 8 min of spawn wall, plus repair and about 1 h lead).
- **Change:** `requirements.md` §4 authoring and `gen-round-briefs.sh:152`.

**D5. Record mechanics (Q5).** Record-only commits took about 46 lead minutes, excluding the p4 prep and handoff intervals.

| Commits | What | Demanded by |
|---|---|---|
| `0a2258b05` | rulings record and map re-derive | Rule 12 record, partition map |
| `e56cfc366` | a ruling corrected, briefs re-gated | lead's own error |
| `9819e20a9` | snapshot history rows | snapshot budget mover |
| `b2ddf7c49`, `c7cfe6b48` | brief wording | pre-dispatch correction; which check is not established |
| `9f1eef13b`, `30ec1acbb` | CUT records | `validate-adversarial-convergence.sh --cycle-state` |
| `935bc7ec1` | focus file de-asserted | not established |
| `a702eabf5` to `611a172fe` (12:58Z to 13:11Z) | math, attribution and grammar in a record | **the advisor V1 consult** (`SKILL.md:398`), not a validator |
| `7f60ecf23` | focus and gated files | graph's `*.txt` ignore rule had kept them out |

- The V1 chain is the worst item. `--cycle-state` was already RESOLVED at `30ec1acbb`. The chain then took 28 min and 147 calls, and p6 did not go out until 13:19Z.
- **Change:** scope V1 (`SKILL.md:398`, `_gate-procedures.md:1523`) to the document repair, not to the prose of resolution records. Upper bound 28 min.
- What the consult would then miss: the wrong counts and attributions it fixed, in a record that no later step Read.

### NOTE
- **Item 24 (Check 29 graded at requirements) looks effective.** The clause text reached 59 of 79 adversary transcripts. Check 29 passed at the only architecture gate run (`planning-20261215T203546Z`), where s325 failed 3 of 4 passes. One sprint is consistent with the change, not proof.
- **Item 27 (stale-open join):** I saw no `PRECHECK ANSWERED` line in 34 bookkeeping calls. Two elicitation findings were "Summary still calls D-S327-1..5 open". The arm keys on decision headings, so it cannot see summary prose. I did not run it on its motivating case.
- **Size per spawn (Q2):** shards do not read all 231 KB. An adversary shard's first request is a median 35.6K tokens, and it reads a median 31 KB of PRD. Five of 79 read more than 100 KB. Estimated fixed-context cost is about $46 of the $185 adversary-role dollars. This is an estimate, not measured.
- **Text growth:** the PRD section went 38 to 93 KB and SPEC 22 to 39 KB with the FR ids unchanged at 16. The party round and its repair alone added 35 KB.
- **Engine changes after 0.1350.0, built and not yet run on this step:** 0.1351.0 lets `gen-round-briefs.sh` write subject review and elicitation briefs. The lead hand-wrote `gen-p5/p6/p7-briefs.py` in s327. 0.1354.0 has the cap guard fix, a PENDING after-value and the section-lane join.
- **Party and elicitation:** KEEP. Each found CRITICAL or MAJOR defects at $20 to $33.

## G. The smallest step that keeps the catches

Keep authoring, party, elicitation and three passes, then change four things:
1. Fold answers before elicitation (D3).
2. Keep one home per requirement (D4).
3. Replace byte-fall CUT for planning subjects (B2).
4. Keep V1 off record prose (D5).

The cap-ask timer (D2) is the only change that touches the 34 h, and it needs the operator's ruling. The dollar bounds above overlap inside the $124 post-limit block, so do not add them.

## H. Not measured, and whether it was available
- Catches per pass and overlap between rounds: available, left to the convergence reader.
- Advisor dollars per part: available from subagent transcripts, not split.
- Whether the post-limit findings would have surfaced at architecture: not available from this sprint.
- A clean lead split between record work and document work: my classifier was too loose to quote. The data is available.
- Why `_gate-procedures.md` and `requirements.md` were Read 75 and 74 times (s325: 36 and 43): counted, not diagnosed.
- Party findings by seat: available, not read.

Scripts and tables are in `/private/tmp/claude-501/s/993211726063/scratchpad/requirements.Aegtjq/`, with `README.txt` naming each.
