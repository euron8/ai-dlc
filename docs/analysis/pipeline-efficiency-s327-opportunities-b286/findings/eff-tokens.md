<!-- message to team-lead 2026-12-23T06:40:48.840Z -->

TOKENS AND SUBAGENT DOLLARS, s327 to the pin (engine 0.1350.0). All $ are roll.py list prices, shown as 5-min / 1-h cache-write rate where both matter. "UB" = upper bound.

SUMMARY
1. s327 subagents: 689 spawns, $702 / $846, plus $297 of advisor. Cost per adversarial shard is flat (median $1.28 / $1.27 / $1.29 in s324 / s325 / s327). The extra planning money is more passes and shards, not dearer agents.
2. The advisor is 42% on top of subagent execution and 21% of subagent agent-hours. It re-reads the whole transcript uncached every time.
3. The "large subject document" tax is mostly not there. File shards already read their own part; narrowing reads saves about $5.
4. Turning the skills list off for remediator and tea worked. The remaining $35 is mostly the adversary.
5. Passes 4 to 7 of the requirements and stories adversarial series cost about $249 in shards plus their consults.

CONTROLS: my script reproduces $702.5 / $845.5 / $296.9 / 599 iterations. Baselines differ from the b285 report because roll.py now prices sonnet cache read at $0.10.

| | s324 | s325 | s326 (no planning) | s327 (partial) |
|---|--:|--:|--:|--:|
| Spawns | 1412 | 729 | 332 | 689 |
| Exec $ 5m / 1h | 1300 / 1564 | 735 / 884 | 487 / 570 | 702 / 846 |
| Advisor $ (iterations) | 470 (947) | 276 (535) | 157 (264) | 297 (599) |
| Fixed first request $ (share) | 268 (20.6%) | 146 (19.9%) | 62 (12.7%) | 144 (20.5%) |
| Skills list $ | 75.8 | 41.3 | 9.5 | 35.2 |

Subagent hours are 51.5 summing spawns.jsonl `minutes`; the roll's 44 is, I infer, the gap-stripped figure.
$5m split for s327: write 238, read 266, output 198.

1. BY SEAT (s327; exec 5m / 1h, advisor, median and p90 exec 5m)
| Seat | n | 5m | 1h | adv | med | p90 |
|---|--:|--:|--:|--:|--:|--:|
| adversarial shard | 194 | 271.9 | 330.3 | 131.5 | 1.29 | 2.23 |
| party seat | 156 | 132.5 | 159.2 | 25.8 | 0.57 | 1.82 |
| cross shard | 19 | 69.9 | 83.9 | 27.2 | 3.37 | 5.29 |
| elicitation adversary | 40 | 63.5 | 76.6 | 22.7 | 1.36 | 1.98 |
| remediator part | 177 | 59.5 | 73.0 | 34.3 | 0.26 | 0.59 |
| author chain | 8 | 26.4 | 30.1 | 9.9 | 2.26 | max 9.27 |
| fan-in | 21 | 26.2 | 29.4 | 16.2 | 0.66 | 2.22 |
| serial remediator lane | 38 | 22.6 | 26.1 | 16.9 | 0.23 | 0.99 |
| dispatcher | 18 | 15.0 | 19.3 | 2.0 | 0.44 | 1.83 |
| analyst 5, adjudicator 6, other 7 | | 15.2 | | 10.3 | | |

By model: opus 334 spawns $533 / $640 + $212 advisor; sonnet 355 spawns $170 / $205 + $85.

Ten largest seat x step types hold $636 of $999 (exec 5m + advisor). Exec 5m + adv:
- requirements adversarial shard 115+52
- stories adversarial shard 96+47
- stories party 50+8
- architecture party 44+8
- architecture adversarial shard 33+17
- stories cross shard 27+11
- requirements cross shard 28+10
- requirements remediator part 21+14
- stories elicitation 23+6
- stories remediator part 19+9

By step, exec 5m + adv (s324 / s325 / s327):
- requirements 96+45 / 113+50 / 222+105
- stories incl. gate 372+118 / 137+54 / 266+109
- architecture incl. gate 172+79 / 148+59 / 145+53
- carry-over evaluation 73+33 / 75+32 / 69+30

Adversarial shards by pass, exec 5m (+adv):
- requirements p1..p7: 14(6), 19(9), 19(7), 39(17), 23(8), 18(6), 13(8). p4 had 20 spawns against 7 to 10 elsewhere.
- stories p1..p7: 25(8), 23(8), 19(6), 23(7), 16(13), 16(16), 17(11).

2. FIXED CONTEXT (s327 $144 / $178; first-request tokens split in proportion to component bytes, ~2.7 B/token)
| Component | 5m / 1h |
|---|--:|
| embedded role contract | 55 / 68 |
| skills list | 35 / 43 |
| tool definitions | 31 / 38 |
| other (attribution, agent list, deferred block) | 18 / 23 |
| CLAUDE.md + rules | 2.8 / 3.9 |
| spawn prompt | 2.2 / 2.8 |

- By role: adversary $93 (contract 35, skills 28, tools 19), remediator $20, architect $13, tea $6, dev $4, pm $3.
- The brief file read on turn 1 adds $17 (s325 $9.9, s326 $2.2). 77% of brief bytes are lines identical across sibling shards.
- BL-1187 in its own form (all first-request tokens written once, then read): s327 $165 = 23.5%, $0.240 per spawn (s325 $161.5 / $0.222; s323 baseline $371 / 28%). s327 is partial, so this is not yet its outcome line.
- Skills list (0.1346.0): 0 of 237 remediator and 39 tea spawns carry it; control 254 of 254 adversary spawns do. By the s325 per-spawn rate it avoided about $17.
- Still loading it: adversary $28.0, architect $4.9, pm $1.3, general-purpose $0.3, pm-escalated $0.2, dispatchers.
- Skill use in s327: elicitation adversary 40 of 40 (`bmad-advanced-elicitation`); adversarial and cross shards 0 of 213; architect 1 of 40. In s326 the adversary used `bmad-review` 14 of 14. So a blanket disallow breaks real uses.
- Controlled by templates/settings.json.template: adversary entry lines 9-12 and architect 20-23 carry no `disallowedTools`; pm line 63 lists only "Agent".

3. SUBJECT DOCUMENTS (stories, SPEC, PRD, architecture, carry-over files; Read + Bash + ctx results)
- Carried cost: $103 of $702 (cache write $48, later cache reads $55). s325: $98 of $735.
- Median per adversarial shard: stories 40 KB (35 KB its story), requirements 45 KB (PRD 29, SPEC 11), architecture 53 KB.
- Outside the declared part:
  - architecture party and shards: under $0.5
  - stories shards: $1.4 of $10.3 (82 spawns)
  - requirements shards: PRD $2.2 + SPEC $1.1 (58 of 63 spawns; SPEC may be a legitimate whole read), plus $2.4 of Bash reads I did not classify
  - remediator parts: not measured by span
- Part-scoped extracts: UB about $5 a sprint. Not worth building.
- Whole-document loading sits in cross shards by design (median 450 KB stories, 145 KB requirements, 458 KB architecture).
- Every shard does pay a fresh cache write for its copy. A shared prefix would save at most about $46 (UB), but the Agent tool gives no way to place a document before the per-spawn prompt.

4. MODEL CHOICE
- No role ran both models in s327, so there is no quality comparison. The one record is BL-971 (archived): sonnet/high adversary cost more per spawn and ran slower than opus/medium.
- Repricing every opus seat at sonnet, execution only, same tokens: UB $266 / $320 (adversarial shards 136, party 55, cross 35, elicitation 32, author 8).
- Party output, raw finding headings (not de-duplicated, different lenses, so no value claim):

| seat | model | spawns | headings | majors | criticals | $ exec+adv |
|---|---|--:|--:|--:|--:|--:|
| architect | opus | 39 | 189 | 96 | 1 | 65 |
| tea | opus | 38 | 218 | 131 | 2 | 69 |
| dev | sonnet | 39 | 161 | 58 | 0 | 12 |
| pm | sonnet | 24 | 100 | 38 | 0 | 6 |
| sm | sonnet | 15 | 68 | 19 | 0 | 4 |

A model change in the template would not reach graph by pull: settings-merge fills only `omitClaudeMd` and `disallowedTools` (core/skills/ai-dlc-update/reconcile/settings-merge.sh:208).

5. ADVISOR (s327)
- 936 attempts: 599 results, 221 `too_many_requests` errors, 116 with no recorded result (unexplained).
- Every billed iteration had 0 cache read and 0 cache write. Input 53.1M tokens (median 80K) = $213; output 4.21M (median 5.9K) = $84. Priced as opus $4/$20 (533 opus-5-5, 66 opus-5-6).
- It is not uniform:

| seat | spawns with a result | $ |
|---|--:|--:|
| adversarial shard | 145/194 (89 had two) | 131.5 |
| remediator part | 108/177 (mostly one) | 34.3 |
| cross shard | 15/19 | 27.2 |
| party seat | 31/156 (sonnet seats 0) | 25.8 |
| elicitation | 27/40 | 22.7 |
| serial lane | 35/38 | 16.9 |
| fan-in | 21/21 | 16.2 |

- Second and later successful consults: 196 iterations, $124 (adversarial shards $62).
- Stories p5 to p7: advisor $40 against $49 execution (p1 to p4: $29 against $90).
- Wall clock: successful consults total 10.9 agent-hours of 51.5 (s325 10.6 of 82.5, s326 6.1 of 43.6).
  - On the critical path, UB about 3.1 h for removing all consults: 1.06 h on the last member of 51 parallel waves (capped at the gap to the next finisher; 1.99 h uncapped) plus 2.04 h in serial seats (fan-in, serial lanes, author, analyst, adjudicator).
  - Failed attempts cost 201 s in all.
- What drives it: "call it before your first edit or write, and again before you write your deliverable" (core/team-roles/adversary.md:262-263; same block remediator.md:254, pm.md:122, dev.md:332 and others).

6. OUTPUT
$198 (28% of execution). Adversarial shards 3.62M tokens / $72; party 2.25M / $40; remediator parts 2.22M / $22. Thinking share 36 to 46% on opus shards, 13% on remediator parts. I could not establish "checked only for existence": join scripts and the lead read the shards, and I did not trace them.

7. CACHE
All subagent writes are 5-minute. Only 12 full rewrites after a >5 min gap ($3.5; s325 28 / $23), mostly dispatchers. A 1-hour tier would add $143. Keep 5-minute.

FINDINGS AND OPPORTUNITIES ($ per sprint, UB, 5m / 1h; advisor $ has no tier; they overlap, do not add)

DEFECT
D1. 221 of 936 advisor attempts were rate-limited (s325 176, s326 37), and the role files then have the agent proceed without the consult. No dollar cost; a quality and record gap. By day: Dec 15 113, Dec 13 61.
D2. Agents are reading their own role file again although it is embedded: $8.4 / $10 (s326 $0.1), plus roughly $5 more advisor input. 44 adversary and 56 remediator spawns did it.
- The rendered definition says to Read if the brief says so, because the file is then "newer" (core/scripts/render-agent-definitions.sh:267).
- Briefs do say so (58 of the spawns matched my pattern; 45 did not and I did not examine them).
- core/skills/ai-dlc/steps/_gate-procedures.md:759-760 and requirements.md:38 order the "standing role-contract Read line", contradicting _dispatch-protocol.md:261-262, which limits it to dispatches without a definition.
- Text checked on the 0.1368.0 tree; I did not diff these lines against 0.1350.0.

OPPORTUNITIES
O1. Passes 4+ of both adversarial series: $164 execution (/ about $200) + $85 advisor = $249. Value belongs to the convergence reader. Hours not measured.
O2. One consult instead of two: $124; hours a part of the 3.1 h UB (not split). adversary.md:262-263 and siblings.
O3. Cheaper model on opus shard and party seats: $266 / $320, quality unknown; operator's choice. templates/settings.json.template:10 (adversary), :21 (architect), :106 (tea). Party architect + tea alone: $55 / $65.
O4. Skills list off for adversarial and cross shards and architect party seats: $28 / $34, plus about $13 advisor input. Needs a separate shard role or inlined skill text so elicitation and authoring keep Skill. Template lines 9-12, 20-23.
O5. Dispatcher seat: $15 / $19 + $2 advisor. It buys lead context, which under this local lead has no dollar price; not measured, so no removal recommendation. _dispatch-protocol.md:271.
O6. Disallow `Agent` on adversary and architect (0 uses in 294 spawns; control Bash 254 of 254 adversary): $5.4 / $6.6, plus about $3 advisor input. `ListAgents` and `ReportFindings` (0 uses, on 129 adversaries) about $2 more. Template lines 9-12, 20-23.
O7. Fix D2: $8 / $10 + about $5.
O8. Put the common brief text at the head of the spawn prompt instead of a per-file Read: about $6 (dispatch-protocol.md:256-269 already states the ordering rule).
O9. Rejected: part-scoped extracts (about $5); 1-hour cache (+$143 against $3.5).

NOTE: BL-1187 item 1 (omitClaudeMd) is working: CLAUDE.md + rules is $2.8 of s327's fixed context.

NOT MEASURED, and whether it was available
- Findings per shard with vs without a successful consult (available; the only quality evidence on the $297; I recommend running it).
- Which rounds or findings justify passes 4+ (available; convergence reader).
- Span adherence of remediator parts, and the $2.4 of Bash subject reads in requirements shards (available).
- Long-context restart bound (predecessor's $26 to $33; not re-run, available).
- Why 116 advisor attempts have no result (partly available).
- Lead context saved by the dispatcher (available from lead transcripts).
- Price table against a current list price (not checked).
- Wall clock of O3 to O8 (not in the transcripts).

Scripts and README: /private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/
Nothing was written under graph.

<!-- reply 2026-12-23T06:40:53.707Z -->

I sent the full tokens and subagent-dollars findings to `team-lead` with SendMessage. They cover by-seat tables, fixed context, subject documents, model choice, the advisor, cache writes, nine opportunities and what was not measured.

In short, for s327 up to the cut-off:

- **Spend:** subagents cost $702 (5-minute cache-write rate) or $846 (1-hour rate), plus $297 of advisor consults.
- **Where the growth is:** cost per adversarial review shard is flat against s324 and s325. The extra planning money comes from more review passes and more shards.
- **Advisor:** it took about 21% of subagent working time. Removing every consult would shorten the run by at most about 3.1 hours.
- **Subject documents:** having shards read only their own part of each document would save about $5 a sprint, so it is not worth building.
- **Largest open items:** the figures below are upper bounds and should not be added together.
  - A cheaper model on the opus seats: $266, with quality unknown.
  - Review passes 4 and later: about $249.
  - One advisor consult per agent instead of two: $124.

Nothing was written under graph. Scripts and README are in `/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/`.
