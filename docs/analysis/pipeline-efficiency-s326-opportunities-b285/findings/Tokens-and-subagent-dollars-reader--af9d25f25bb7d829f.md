<!-- reply 2026-12-12T22:03:16.407Z -->

Reader tokens: the fixed first-request context is $171.6 of $801.8 in s325 and $76.4 of $534.7 in s326. The skills list is down to $50.6 and $12.2, and the embedded role contract is now the biggest single piece.

All script and table names below are under `/private/tmp/claude-501/s/585330788598/scratchpad/tokens.VFGWt1/`, with a `README.txt`. Prices are the `roll.py` table; the 5-minute write rate is 1.25x input. The 1-hour rate is the table's write column.

**Summary**
- Subagent dollars at the 5-minute and 1-hour rates are s325 $801.8 / $950.9 (729 spawns, 20,530 calls) and s326 $534.7 / $618.5 (332 spawns, 12,810 calls). s324 was $1,436.1 / $1,700.5 and s323 $1,335.2 / $1,585.0. Every subagent cache write in s325 and s326 is 5-minute tier.
- Per story (10 stories each, from `roll.txt`): s325 $80.2 and 72.9 spawns; s326 $53.5 and 33.2 spawns. s326 had no planning steps, so it is not like for like. s324 was $75.6 and 74.3 spawns on 19 stories.
- The fixed first-request context is now a smaller share each sprint: 28% in s323, 25% in s324, 23.3% in s325 and 15.4% in s326. My re-derivation matches BL-1187's figures to the cent: $186.9 of $801.8, $82.5 of $534.7, $0.256 per spawn.
- Decomposing it, the embedded role contract is the biggest piece. In s325 it is $63.0 of $171.6, against $50.6 for the skills list, $35.7 for tool definitions, $7.5 for the project block and $14.8 other. In s326 it is $27.8 of $76.4.
- Skills list and own-role-file reads are the fixes that worked. The skills list fell from $94.8 (s324) to $50.6 (s325) and $12.2 (s326). Redundant reads of a spawn's own role file went from $49.3 to $7.4 to $0.1.
- The skills list is still loaded by six managed roles (adversary, architect, pm, pm-escalated, remediator, tea) plus unmanaged general-purpose. Remediator, tea and general-purpose never used the Skill tool in s325 or s326.
- The hosted s326 lead cost $221.5, which reproduces `roll.txt`. Cache reads are $148.5 of it (67%), at about 260K mean context per opus call.
- s326's dollars are concentrated differently: ops (opus, 20 spawns) is $119.8, 22% of the sprint, against $43.9 in s325. Gate 1 code review also moved to the escalated seat: code-reviewer-escalated is 24 spawns and $47.5 against $3.5 for the sonnet reviewer.
- No hours claim anywhere below. Spawn first-call latency is not in the transcripts, so every opportunity is dollars only.

**Controls**
- Both `t8.out` figures equal BL-1187's. The s326 lead sums to $221.5 against `roll.txt`'s $221.
- The all-write assumption in `t8.py` overstates the fixed context. Crediting first-call sibling cache hits at the read rate, as `m1.py` does, gives $171.6 for s325 and $76.4 for s326. That is $15.3 and $6.1 below BL-1187. Hit shares of first-request tokens are 27.0% (s324), 22.5% (s325) and 25.9% (s326).
- Bytes per token is 2.5, assumed as the s324 hand did.
- The skills list is 30,026 of 34,969 bytes in the tail system-reminder (148 skills), measured on one remediator request (`peek.py`). Graph itself holds 9 project skills, so the other ~139 come from user or plugin level.
- Absence claims, each with a positive control in the same run (`m2.py`, `m11.py`, `m12.py`):
  - Remediator and tea use the Skill tool 0 times; adversary uses it 40 times in s325.
  - Adversary, architect and pm-escalated use the Agent tool 0 times; dev-escalated uses it 5.
  - Haiku calls are 0 in s325 and s326; s319 had 8,470 (`roll.txt`).
  - Own-role-file reads cost $0.1 in s326; the same query gives $49.3 in s324.

**Tables** (subagent $ at the 5-minute rate)

By role, spawns and dollars (`tab.py`):

| Role | s324 | s325 | s326 |
|---|--:|--:|--:|
| adversary | 234 / 359.3 | 141 / 217.6 | 14 / 35.8 |
| remediator | 387 / 228.7 | 210 / 145.1 | 40 / 54.1 |
| dev-escalated | 17 / 150.2 | 6 / 78.2 | 11 / 75.3 |
| architect | 90 / 146.2 | 51 / 82.3 | 12 / 25.6 |
| tea | 77 / 91.7 | 49 / 84.2 | 12 / 21.9 |
| ops | 18 / 50.3 | 16 / 43.9 | 20 / 119.8 |
| dev | 116 / 90.1 | 61 / 27.7 | 27 / 15.9 |
| qa | 137 / 70.9 | 43 / 21.9 | 59 / 28.3 |
| gate-adjudicator | 74 / 65.8 | 31 / 27.6 | 33 / 21.0 |
| code-reviewer-escalated | 20 / 54.1 | 6 / 16.3 | 24 / 47.5 |
| analyst | 11 / 21.2 | 6 / 13.9 | 23 / 48.7 |

Model mix. Bindings are unchanged: adversary, architect, tea, ops, dev-escalated, code-reviewer-escalated and pm-escalated are opus; everything else is sonnet (`bind.py`, `roll.txt`).

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| Opus share of subagent calls | 48% | 53% | 51% |
| Opus share of subagent dollars | 60.5% | 65.8% | 65.7% |

Dollar split, miss/write/read/out, at the 5-minute rate (`m5.py`):

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| In (uncached) | 0% | 0% | 0% |
| Write | 31% | 31% | 26% |
| Read | 45% | 44% | 49% |
| Out | 24% | 25% | 25% |
| Token share read | 96.4% | 96.5% | 97.3% |

Cache writes are 3.5% of tokens in s325 and 2.7% in s326.

First-request composition at the 5-minute rate (`m1.py`; `m1h.py` is the same at the 1-hour rate):

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| Skills list | 94.8 | 50.6 | 12.2 |
| Role contract embedded | 114.5 | 63.0 | 27.8 |
| Tool definitions | 63.8 | 35.7 | 17.3 |
| Project block | 18.7 | 7.5 | 6.7 |
| Other | 31.4 | 14.8 | 12.5 |
| Sum | 323.2 | 171.6 | 76.4 |
| Sum at 1-hour rate | 385.6 | 206.5 | 87.6 |

- "Other" includes the task brief, so it is not all fixed.
- Role contracts at 1 KB cost about $0.55 to $0.60 per sprint at s325 volumes in adversary (36,977 B) and remediator (30,931 B).
- Median first request in tokens, s324 / s325 / s326: adversary 35.6K / 35.3K / 36.2K, remediator 32.7K / 31.2K / 32.2K, dev 49.0K / 37.1K / 37.3K, qa 24.8K / 24.7K / 24.6K, ops 14.5K / 15.0K / 15.6K.

**BL-1187 decomposed.** In s325 the $186.9 splits as skills list 29%, role contract 37%, tool definitions 21%, project block 4% and other 9%. In s326 the split is 16%, 36%, 23%, 9% and 16%. The skills list is the only large piece with a cheap fix.

**DEFECT (a measured cost with a cheap remover)**

1. **Skills list in roles that never use Skill** (`m1.py`, `m1h.py`, `m2.py`).
   - Measured: remediator and tea are bound without `Skill` in their `disallowedTools`, and so is unmanaged general-purpose. Their skills-list cost was $23.7 (5-minute) or $28.4 (1-hour) in s325, and $6.0 or $6.9 in s326. Adding 6% for the Skill tool definition (1,846 B) gives about $25 in s325.
   - Per spawn: roughly 12K tokens (30 KB) for the list plus 0.74K for the definition.
   - Caution: pm used Skill in 2 of 17 s326 spawns (`bmad-sprint-planning`) and its list costs $1.7 in s325 and $1.0 in s326, so pm is not in the never-used set.
   - Adversary used Skill 40 of 141 times in s325 (38 `bmad-advanced-elicitation`) and 14 of 14 in s326 (`bmad-review`). Its list costs $18.1 and $2.3. A disallow there would need the skill text inlined, which I did not measure.
   - Roles still carrying the list are `adversary`, `architect`, `pm`, `pm-escalated`, `remediator` and `tea` (graph `.claude/settings.json` `aiDlcRoles`, at `afec3a889`).
   - Opportunity: **UPPER BOUND $25 (s325) and $6.4 (s326)**, up to $29.9 and $7.3 at the 1-hour rate. Hours: none claimed.

**NOTE (opportunities and observations)**

2. **Embedded role contracts** cost $63.0 in s325 and $27.8 in s326 (the largest component).
   - Largest bodies: qa 42.5 KB, adversary 37.0 KB, code-reviewer 36.8 KB, remediator and dev 30.9 KB.
   - Trimming or section-loading a contract is worth the $/KB figure above times the KB removed. I have no catch data on which sections matter, so I give no total.
   - Own-role-file reads are already gone: $49.3, then $7.4, then $0.1.
   - Other-role file reads remain at $6.1 and $9.1 (s326: code-reviewer-escalated $5.1, dev-escalated $3.2). These are escalated seats reading the base role file. **UPPER BOUND $9.1.**

3. **Same large documents read across spawns** (`m3.py`).
   - Read results carried across later calls cost $184.1 (23.0% of subagent dollars) in s325 and $93.1 (17.4%) in s326.
   - Files read by 5 or more spawns account for $122.5 and $51.6.
   - The largest is `docs/architecture.md` in s325: $27.9, 82 spawns, 545 chunked reads, 6.9 MB. The file is 426,120 B, so each spawn read about 84 KB.
   - Others in s325: `prd.md` $10.7 over 109 spawns, `carry-over-evaluation.md` $7.3, and story files $3 to $6 each. In s326 the story files, `deploy-protocol.md` and `code-reviewer.md` are $2 to $5 each.
   - Identical re-reads inside one spawn are negligible: $0.1 in s325, $0.0 in s326 (`m4.py`).
   - The reads are the work itself, so this is a ceiling on any shared-digest design, **UPPER BOUND $122.5 and $51.6**, not a saving.

4. **Long-context spawns** (`m7.py`).
   - Restarting a spawn at its midpoint at 250K final context or more, with a 10K handoff, bounds the saving at $33.0 in s325 (20 spawns) and $25.6 in s326 (12 spawns). s324 was $31.5.
   - At 150K it is $49.2 and $64.5. These are **UPPER BOUND**; handoff quality is unmeasured.
   - The worst spawns are dev-escalated: $30.6 and $21.6 in s325, $24.7 and $20.0 in s326, and ops at $18.6 in s326.
   - dev-escalated is 6 spawns / $78.2 in s325 and 11 / $75.3 in s326, about 15% to 16% of each sprint. Mean context is 221K and 158K.

5. **Opus seats** (`m5.py`, upper bound = the same tokens at sonnet price, ignoring extra calls and quality):

   | Role | s325 | s326 |
   |---|--:|--:|
   | adversary | 65.8 | 10.9 |
   | tea | 24.3 | 6.2 |
   | architect | 23.6 | 6.9 |
   | ops | 14.2 | 28.5 |
   | dev-escalated | 18.4 | 20.1 |
   | code-reviewer-escalated | 4.5 | 14.0 |
   | All opus | 152.1 | 93.3 |

   - Do not move adversary on cost. BL-971 (`docs/backlog.md:656`) shows opus/medium was cheaper per spawn ($2.14 against $2.89) and roughly twice as fast as sonnet/high.
   - I gathered no catch data. The seats to test on catches are tea, ops and code-reviewer-escalated.
   - In s326 Gate 1 code review ran on the escalated opus seat as the primary reviewer: 24 spawns at about $2 against $0.19 for the sonnet seat, which only ran closing-writer and re-review tasks (`m10.py`). That is the candidate: $14.0.
   - ops in s326 is 20 spawns and $119.8, mostly live index builds and runbooks at 154K mean context and 158 to 272 calls each. The saving figure is $28.5, but that work is high consequence and I would not downgrade it without catch evidence.

6. **Hosted s326 lead, $221.5** (`m8.py`).
   - By model and component: opus $160.8 (cache read 101.4, write 42.8, out 16.6) and sonnet $60.7 (read 47.1, write 8.8, out 4.8).
   - Steps: `gate-validation[implementation]` on opus $88.2 (1,056 calls, 265K mean context), `implementation` $27.7, `bug-investigation` $21.0, and `retro` on sonnet $16.9.
   - Lead cache writes are 1-hour tier, but `ENABLE_PROMPT_CACHING_1H` is set in graph's env and no subagent write reached that tier (0 one-hour tokens).
   - Repricing the lead's opus calls at sonnet prices gives $131.1, a saving of $29.7 (**UPPER BOUND**; the model choice is the operator's).
   - Cache read is 67% of lead dollars. At the table's read price, 10K less mean context across the 1,946 opus calls is worth about $3.9, before the cost of extra compactions.

7. **Cache expiry and the 1-hour tier** (`m5.py`, `m13.py`).
   - Calls that rewrote more than 80% of context after a gap over 300 s: 28 in s325 ($23.1 over a read) and 28 in s326 ($19.6).
   - 15 of 28 in s325 are dev-escalated or dev, with a median gap of 27 min. 15 of 28 in s326 are dev-escalated.
   - A 1-hour tier for subagents costs more than it saves: premium $149.2 against $23.1 (net +$126.1) in s325, and $83.9 against $19.6 (net +$64.3) in s326. This repeats the s324 hand's finding.

8. **Small items.**
   - The Agent tool definition (5,508 B) is carried by adversary, architect and pm-escalated, who never use it: $4.6 in s325 and $0.9 in s326.
   - ToolSearch's definition costs $3.5 and $1.9, with uses in 82 of 729 and 97 of 332 spawns.
   - The 4.9 KB deferred-tool, environment and advisor block rides every spawn: $11.6 and $6.5. It is operator and plugin level, outside the consumer repo.
   - The project block still reaches dev, dev-escalated and general-purpose: $7.5 and $6.7. The 17.5 KB `MEMORY.md` is about half of it.
   - dev and dev-escalated now disallow Skill, and analyst disallows Skill and Agent, since s324.
   - 7 or fewer trivial spawns (3 calls or fewer) cost under $1 in each sprint.

9. **Price table.**
   - In `roll.py`'s `P`, opus cache read is 0.2, the same as sonnet, so 0.05x of opus input against 0.1x for sonnet. If opus read were 0.4, opus dollars would rise by $378.8 (s324), $223.5 (s325) and $164.8 (s326).
   - I did not check the table against a current list. It affects every "most expensive role" figure and the opus-to-sonnet bounds above.

10. **Mix, not a saving.**
    - s326's lower per-spawn cost ($1.61 against $1.10) comes with more calls per spawn (38.6 against 28.2) and no planning steps.
    - s325's per-story dollars (80.2) are slightly above s324's (75.6).

**Disagreement with expected ai-dlc-32 readings.** My figure for BL-1187 equals the cited $186.9 and $82.5. The refined component sums of $171.6 and $76.4 are lower only because first-call cache hits are priced at the read rate. If BL-1187's outcome line should reflect that, say so.

**Not measured, and whether it was available**
- First-call latency and any hours effect of a smaller prefix. The transcripts carry no prefill timing; the call timestamps cannot separate it.
- Quality or catch data for any model downgrade. It was available in the step-value and gate-adjudication records but is outside this reader.
- Which sections of each role file a spawn actually uses. It would need a per-section read trace, and none is recorded.
- Lead cache reuse across compactions and the cost of extra compactions at a lower context ceiling. The per-compaction transcripts were available but not read.
- The 1-hour premium on the lead's writes against the rewrites it avoids.
- Token-equivalent dollars for the local lead in s325. That belongs to the lead reader.
- The s324 hand's $8 `roll.txt` gap and its story count (14 against `roll.txt`'s 19) were not re-derived. I used `roll.txt`'s 19 for s324.
- I did not check pricing with the Claude API skill, because that skill was not loaded. See finding 9.
