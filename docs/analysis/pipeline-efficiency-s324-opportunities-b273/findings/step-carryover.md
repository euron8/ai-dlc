<!-- reply 2026-11-29T22:31:10.158Z -->

**PART 1 of 2 (ask for the next part).** Step reader `step-carryover`, carry-over evaluation, graph sprint 324 (s324).

**Summary**
- s324's carry-over evaluation took 2.93 h in-session, against 8.08 h in s323 and 13.38 h in s322 (`steps.csv`, defaults extraction).
- It used 116 spawns and $96.0 at the 1-hour cache-write rate ($80.2 at the 5-minute rate). s323 was 88 spawns, $166.1 / $143.2. s322 was 112 spawns, $191.2 / $173.8.
- Scope was smaller, so this is not a clean before/after. s324 evaluated 5 operator items from a 26 KB analyst draft. s323 evaluated 11 items plus 262 unscoped ones from a 135 KB draft.
- Every change the previous report decided for this step was built in 0.1192.0 (commit `afc999d21`, 2026-11-20 15:39 EST). All were installed when the first s324 part ran (0.1195.0). Pass 3 was narrowed in 0.1218.0, which was installed from the second session on. The effect shows: the final pass cost 2 spawns and $3.5 where s323's passes 2 and 3 cost 19 spawns and $28.1.
- The step's gate is where the saving went. The gate took 3.14 h, against 0.32 h in s323. 2.12 h of that was operator wait on a Check 33 HARD_BLOCK, fixed in 0.1238.0 and not yet re-observed.
- The evaluation was never restarted. It ran across 3 lead sessions with 2 operator-typed handoffs. Re-entry overhead was about 51 lead minutes.
- The review rounds grew the document from 26 KB to 134 KB. The party, elicitation and pass-1 rounds still carry about 85% of the dollars.

**A. What the step is told to do** (`core/skills/ai-dlc/steps/carry-over-evaluation.md` at 0.1281.0: 337 lines, 22,309 B, 0 code blocks)
- :17 snapshot set. :19-43 analyst dispatch (Rule 24), join on completion, scoped to the confirmed items only.
- :45-55 context load. :57-64 audit anchor (1a). :66-80 trunk audit (1b). :82-84 backlog health.
- :86-142 item evaluation. This includes the defect ladder (:97-128), process-exercise rule (:130-135) and label-source-check (:137-142).
- :144-158 party round, with the live reads dispatched in the same message.
- :160-241 validation cycle. It holds the minimum-mechanism rationale (:186-216), the order rule (:218-222), and pass 2 / pass 3 as one adversary each (:224-241).
- :243-279 deferrals and rare_event. :281-297 recurrence cross-check (4a). :299-310 close and update backlog. :312-337 Seam B, gate, and read-and-follow of `requirements.md`.
- Rationale text (Catches, Removed-when, False-positive cost) is 5,091 B, or 22.8% of the file.
- The file grew 45 lines and 4.5 KB since the previous report (292 lines, 17,779 B). The "move the rationale out" shrink was not done.
- A script could carry sections 1a, 1b, the 4a cross-check and the section 5-6 backlog marks. The lead already ran the marks as "a verified script" at 22:46. Everything else is judgment.
- Graph's extension is 2,677 B, three clauses. Clause 900 restates core §0, which is drift risk. 901a (re-derive intensity) and 901b (subgraph prune check) are domain-specific.
- The installed step file at the s324 sessions was 0.1195.0, 0.1218.0 and 0.1232.0. I did not diff the s324 copies against HEAD.

**B. Cost by part, s324** (`spawns.jsonl`, spawn start windows; wall from the lead transcripts)

| Part | spawns | agent-min | $ (1h) | wall min | s323 spawns / $ |
|---|--:|--:|--:|--:|---|
| analyst | 1 | 13.8 | 1.9 | 14 | 1 / 6.0 |
| party review (dispatcher, 4 cross, 28 parts) | 33 | 78.4 | 26.8 | 11.1 | 29 / 35.6 |
| party repair (7 sections), adjudication (8 + dispatcher), lane-1 and fan-in serial | 18 | 70.4 | 15.8 | about 25 | 8 / 32.6 (incl. closure writer) |
| live reads | 4 | 20.0 | 5.1 | beside | 4 / 6.3 |
| elicitation chain | 26 | 82.7 | 20.5 | about 31 | 11 / 26.0 |
| pass 1 chain | 23 | 69.2 | 18.4 | 26.3 | 12 / 29.5 |
| pass 2 plus repair | 2 | 9.7 | 3.5 | 11 | 13 / 19.5 |
| pass 3 | 0 | 0 | 0 | 0 | 6 / 8.6 |
| gate adjudicators | 9 | 19.2 | 3.9 | 22 (clean about 4) | 4 / 2.0 |

- The s324 spawn rows sum to 116 spawns, 363.4 agent-minutes and $95.9. This matches `spawns.jsonl` ($96.0).
- The s323 column was re-derived with the previous report's windows (`rounds_t.py` logic) and matches its figures.
- By role in s324 (spawns / $): remediator 46 / 29.3, adversary 17 / 25.7, architect 8 / 11.7, tea 8 / 8.1, ops 3 / 4.8, gate-adjudicator 9 / 3.9, general-purpose (the 7 round dispatchers) 7 / 5.6, dev 8 / 2.6, pm 8 / 2.1, analyst 2 / 2.2.
- The lead ran local models in s322, s323 and s324, so lead dollars are $0 in all three.

Elapsed split (hours, `steps.csv`):

| | elapsed | lead active (gaps up to 300 s) | agent wait over 300 s | operator wait |
|---|--:|--:|--:|--:|
| s322 evaluation | 13.38 | 3.52 | 4.19 | 5.67 |
| s323 evaluation | 8.08 | 3.78 | 1.24 | 3.06 |
| s324 evaluation | 2.93 | 2.62 | 0.30 | 0.005 |
| s322 gate | 0.33 | 0.33 | 0 | 0 |
| s323 gate | 0.32 | 0.32 | 0 | 0 |
| s324 gate | 3.14 | 1.01 | 0 | 2.13 |

- The previous report corrected s323 to 8.4 h. I use the default extraction here.
- Lead calls and active minutes for evaluation plus gate (`classes.jsonl`): s322 1,050 calls, 268 min. s323 811 calls, 271 min. s324 1,112 calls, 218 min.
- s324 lead active classes, in minutes: other 113, idle-wait 37, snapshot 24, merge 21, step re-read 7.4 (70 calls), dispatch 6, gate-run 4.6, compaction recovery 2.4.
- Compactions in the evaluation and its gate were 4 in s324, against 8 in s323.

**I. The decided changes**

| Change (previous report §9b / §8 row 12) | Built, version, `core/` location | Installed at s324? | Measured effect on s324 |
|---|---|---|---|
| Pass 2 replaced by one final pass plus a mechanical join of every pass-1 CRITICAL/MAJOR to a repair entry | 0.1192.0. Step :224-241. Arm P1J at `core/scripts/validate-adversarial-convergence.sh:4833`. `merge-adversarial-shards.sh --check-keys` at :1938 | Yes, 0.1195.0 at the start. Pass 2 dispatched under 0.1218.0 | One adversary, 7.0 min, $2.9, read all 7 parts, found 2 MAJOR. P1J held with all 14 pass-1 MAJOR named. Pass 2 plus repair was 2 spawns and $3.5, against 13 / $19.5 in s323. Wall was 11 min, against 39-60 min in s323 (report figure). One snag is in K2 |
| Pass 3 as one adversary, no shards (BL-911 cap, arm M) | 0.1218.0. Step :232-241. Arm M at :2069 | Yes (session 2 and 3) | Not exercised: pass 2 stamped MET. s323 pass 3 was 6 spawns / $8.6 |
| Analyst evaluates operator-scoped items only | 0.1192.0. Step :36-38 | Yes | The draft was 26 KB and 172 lines for 5 items. 1b reports OPEN 223 with no per-item text. Final document 134 KB, against 329 KB in s323. Per scoped item the final document is larger (see K4) |
| Join waits for the analyst's completion | 0.1192.0. Step :30-35 | Yes | The first-write beat fired 01:52:50. The lead held the party until completion at 01:57:20. The seats reviewed the full 26 KB draft. This replaces s323's half-draft join |
| Live reads dispatched with the party round | 0.1192.0. Step :156-158 | Yes | The `APP_ENV` ops read and the 1inch fetch went in the same message as the party round (02:01:30). Two more reads were owed later (903b read 12.8 min, 52 read 3.2 min), dispatched at 22:36 and 23:19 after the findings named them |
| Sections 4-6 edits before fences | 0.1192.0. Step :218-222 | Yes | Partly worked. Backlog marks were done at 22:46, before the elicitation. A live read then closed item 52 at 23:23 and made 3 fences stale. The fix was a $0.40, 2.8-min remediator, plus a $0.14 "add four closes lines" writer. The s323 closure writer was $2.9 / 10 min |
| Operator-stood decision not re-decided | 0.1192.0. Step :220-222 | Yes | The lead checked the answer bytes at 23:17 before the fan-in brief. No re-decision loop. s323's loop cost 12 min of operator wait |
| One cross agent per seat in party, one in elicitation, one in pass 1 (BL-810) | 0.952.0. Step :195-216 | Yes | Party had 4 crosses ($3.4, 20 MAJOR, 6 unique). Elicitation cross $2.1 (17 findings). Pass-1 cross $1.5 (5 findings) |
| BL-1175 carry-over items (H3) | 0.1192.0 | Yes | The "cycle restarted at a higher pass gets no era token" item was fixed in 0.1229.0 (BL-911 closed, installed from 0.1232.0). No restart occurred |

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:32:47.594Z -->

step-carryover 1 of 7 (hook denied findings.md; scratch dir with scripts and README: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-carryover.OOiNzc).
SUMMARY
- s324 carry-over evaluation: 2.93 h in-session (s323 8.08, s322 13.38; steps.csv defaults). Its gate: 3.14 h (s323 0.32).
- 116 spawns, $96.0 at 1h cache-write ($80.2 at 5m). s323 88 spawns $166.1/$143.2; s322 112 spawns $191.2/$173.8. Lead $0 in all three (local models).
- Scope smaller, so not a clean before/after: s324 = 5 operator items from a 26 KB draft; s323 = 11 items + 262 unscoped from a 135 KB draft.
- Every change the previous report decided was built in 0.1192.0 (afc999d21, 11-20 15:39 EST), installed at the first s324 part (0.1195.0). Pass 3 narrowing = 0.1218.0 (installed sessions 2-3). Effect: pass 2 + repair = 2 spawns/$3.5 vs s323 pass 2+3 = 19 spawns/$28.1.
- The gate ate the gain: 2.12 h operator wait on a Check 33 HARD_BLOCK; fixed in 0.1238.0 (graph has it from 0.1241.0), not yet re-observed.
- No restart; 3 lead sessions, 2 operator-typed handoffs; re-entry overhead about 51 lead min.
- Review rounds grew the document 26 KB -> 134 KB; party, elicitation, pass 1 are about 85% of dollars.
A. STEP FILE core/skills/ai-dlc/steps/carry-over-evaluation.md @0.1281.0: 337 lines, 22,309 B, 0 code blocks. Parts: :17 snapshot; :19-43 analyst dispatch/join/scope; :45-84 context load, 1a anchor, 1b trunk audit, backlog health; :86-142 item eval (defect ladder :97-128, process-exercise :130-135, label-source-check :137-142); :144-158 party + live reads; :160-241 validation cycle (rationale :186-216, order :218-222, pass 2/3 :224-241); :243-279 deferrals/rare_event; :281-297 4a recurrence; :299-310 close/update backlog; :312-337 Seam B, gate, read-and-follow. Rationale text 5,091 B (22.8%). File grew +45 lines/+4.5 KB since previous report (292 lines/17,779 B); the "move rationale out" SHRINK was not done. Scriptable: 1a, 1b, 4a match, section 5-6 marks (lead already ran marks as "a verified script" at 22:46). Rest is judgment. Graph extension carry-over-evaluation-domain.md: 2,677 B, 3 clauses; 900 restates core section 0 (drift risk; PR #1351 and 0.1192.0 landed the same scoping the same day); 901a, 901b domain-specific.

<!-- message to team-lead 2026-11-29T22:32:52.573Z -->

step-carryover 2 of 7. B. COST s324 (scratch rounds.py -> rounds.out; spawn start windows; wall from lead transcripts)
| part | spawns | agent-min | $1h | wall min | s323 spawns/$ |
| analyst | 1 | 13.8 | 1.9 | 14 | 1/6.0 |
| party review (dispatcher+4 cross+28) | 33 | 78.4 | 26.8 | 11.1 | 29/35.6 |
| party repair (7), adjudication (8+disp), lane-1, fan-in | 18 | 70.4 | 15.8 | ~25 | 8/32.6 incl closure writer |
| live reads | 4 | 20.0 | 5.1 | beside | 4/6.3 |
| elicitation chain | 26 | 82.7 | 20.5 | ~31 | 11/26.0 |
| pass 1 chain | 23 | 69.2 | 18.4 | 26.3 | 12/29.5 |
| pass 2 + repair | 2 | 9.7 | 3.5 | 11 | 13/19.5 |
| pass 3 | 0 | 0 | 0 | 0 | 6/8.6 |
| gate adjudicators | 9 | 19.2 | 3.9 | 22 (clean ~4) | 4/2.0 |
Sum 116 / 363.4 min / $95.9 (spawns.jsonl $96.0). s323 column re-derived, matches previous report. Roles s324 n/$: remediator 46/29.3, adversary 17/25.7, architect 8/11.7, tea 8/8.1, ops 3/4.8, gate-adj 9/3.9, dispatchers 7/5.6, dev 8/2.6, pm 8/2.1, analyst 2/2.2.
Elapsed h (steps.csv): evaluation s322 13.38 (lead active 3.52, agent wait>300s 4.19, operator 5.67); s323 8.08 (3.78/1.24/3.06); s324 2.93 (2.62/0.30/0.005). Gate: s322 0.33, s323 0.32 (no wait); s324 3.14 (active 1.01, operator 2.13). Previous report corrected s323 to 8.4; defaults used here.
Lead calls/active min (evaluation+gate, classes.jsonl): s322 1,050/268; s323 811/271; s324 1,112/218. s324 classes min: other 113, idle-wait 37, snapshot 24, merge 21, step re-read 7.4 (70 calls), dispatch 6, gate-run 4.6, compaction recovery 2.4. Compactions s324 4 vs s323 8.

<!-- message to team-lead 2026-11-29T22:32:58.966Z -->

step-carryover 3 of 7. I. DECIDED CHANGES (built / installed / effect)
1. Pass 2 -> one final pass + P1J join: built 0.1192.0; step :224-241; arm P1J core/scripts/validate-adversarial-convergence.sh:4833; merge-adversarial-shards.sh --check-keys :1938. Installed (0.1195.0 at start; pass 2 ran under 0.1218.0). Effect: one adversary 7.0 min $2.9, read all 7 parts (diff map = whole doc because repairs touched every part), 2 MAJOR; P1J held, all 14 pass-1 MAJOR named. Pass 2+repair 2 spawns/$3.5/11 min vs s323 13/$19.5/39-60 min (report fig). Snag K2.
2. Pass 3 one adversary, cap arm M (BL-911): 0.1218.0; step :232-241; arm M :2069. Installed sessions 2-3. Not exercised (pass 2 MET). s323 pass 3 = 6 spawns/$8.6.
3. Analyst scoped to operator items: 0.1192.0, step :36-38. Draft 26 KB/172 lines for 5 items; 1b says OPEN 223, no per-item text. Final doc 134 KB vs s323 329 KB, but per scoped item larger (K4).
4. Join on completion: 0.1192.0, step :30-35. Beat fired 01:52:50; lead held until completion 01:57:20; seats saw the full draft (s323: half draft).
5. Live reads with party: 0.1192.0, step :156-158. APP_ENV ops + 1inch fetch in the party message (02:01:30). Two later reads (903b 12.8 min, 52 read 3.2 min) named by findings, dispatched 22:36 and 23:19.
6. Sections 4-6 before fences: 0.1192.0, step :218-222. Partly: marks at 22:46 before elicitation; a live read closed item 52 at 23:23 -> 3 stale fences -> $0.40/2.8-min remediator + $0.14 closes-line writer (s323 closure writer $2.9/10 min).
7. Operator-stood decision not re-decided: 0.1192.0, :220-222. Lead checked answer bytes 23:17; no loop (s323 12 min wait).
8. One cross per seat/round (BL-810): 0.952.0, :195-216. Party 4 crosses $3.4 (20 MAJOR, 6 unique); elicitation cross $2.1 (17 findings); pass-1 cross $1.5 (5).
9. BL-1175 carry-over items (H3): 0.1192.0; the "restart at higher pass gets no era" item fixed 0.1229.0 (BL-911 closed; installed from 0.1232.0). No restart occurred.
Evidence: git log -S on each step phrase returns afc999d21 (pick.sh/pick.out, d.sh/d.out). 0.1218.0 = db35fc43a (11-21 14:42 EST, pulled 16:09); 0.1229.0 = 8ef9b6eb4 (pulled with 0.1230.0, 11-22 12:44). Engine per session: A 0.1195.0, B 0.1218.0, C 0.1232.0.

<!-- message to team-lead 2026-11-29T22:33:05.167Z -->

step-carryover 4 of 7. C/D/E.
C OUTPUTS (graph s324): planning-artifacts/s324/carry-over-evaluation.md (draft b00756c1e 26,163 B); party seats _bmad-output/party-mode/s324/carry-over-evaluation-{pm,architect,dev,tea}-{1..7,cross}.md; repair records carry-over-evaluation-party-repair-p1.md / -party-serial-repair-p1.md; shards/coe-elicitation, coe-p1; coe-adversarial-p1/p2.md, coe-repair-p1/p2.md; reads app-env-prod-read.md, 903b-organic-window-read.md, 52-merkl-claim-read.md. Doc size by commit (fence.py): 26.2 KB draft; 92.0 after party repair; 107.6 after party serial; 123.4 after elicitation; 133.2 after pass 1; 134.2 final (417 lines). Derived fences only 5% of bytes; growth is prose.
D READERS: final doc cited by requirements-context.md (3), prd.md (2), architecture-context.md, implementation-readiness-stories.md, requirements-adversarial p1/p2, requirements-elicitation, gate adjudication parts (git grep at graph HEAD; control: prd.md "S324" count 76). Downstream MAJOR sharing 2+ backtick tokens with a COE finding (a ceiling): requirements p1 1/10, p2 2/4, architecture p1 6/11.
E CATCHES (cnt.py, titles.py, disp.py, ovl.py)
- party 178 findings, 94 MAJOR/84 minor, 0 CRITICAL. Repair entries 102 repaired/16 escalated/2 skipped; serial 37/7/20. Unique MAJOR (no 2-token overlap with another seat; ceiling on re-raise) 38 of 94: architect 16/32 ($11.7), tea 12/28 ($8.1), pm 8/20 ($2.1), dev 2/14 ($2.6); cross files 6/20 ($3.4).
- elicitation 70 findings, 38 MAJOR/32 minor; about 20 of 38 substantive (AC infeasible for 2 of 6 Matic filters; "AC4 DISCHARGED rests on tests nobody ran"; sqrtPriceLimit does not bound output; conflicting story placement). 15 of 38 share 2+ tokens with a party finding. Entries 73 repaired/4 escalated/5 skipped.
- pass 1: 22 findings, 14 MAJOR/8 minor; 3 substantive (gas-refusal enumeration, PUT model wrong in 3 places, AC4 contradiction), 11 provenance/count/contradiction; 8 of 14 share 2+ tokens with earlier findings. 12 repaired + 8 serial, 5 escalated.
- pass 2: 5 findings (2 MAJOR, 3 minor), both MAJOR on pass-1-repair-written text. Pass 3 none.
Every repaired entry changed the document by construction; survival in shipped stories not traced. s323 comparison (report figures): party 180 (4 CRITICAL), elicitation 40, pass 1 13 MAJOR, pass 2 7, pass 3 1.

<!-- message to team-lead 2026-11-29T22:33:09.900Z -->

step-carryover 5 of 7. F/G/J.
F VERDICTS: analyst, party review, party repair+adjudication KEEP. Elicitation KEEP (about 20 substantive MAJOR; reads repair text). Pass 1 SHRINK/MERGE candidate by trial only (K6). Pass 2 KEEP as built. Pass 3 KEEP as cap. Dev seat CUT candidate ($2.6, 8 spawns, 2 unique MAJOR, no wall; previous report kept it). 1a/1b/4a SCRIPT. Step rationale 5,091 B MOVE to notes channel.
G SMALLEST VERSION: analyst draft, party round, section repair + adjudication, elicitation, one final adversary reading the whole document whose findings always get a repair record, then gate. Pass 1 merge only after K6 trial.
J RE-ENTRIES: no restart, no re-run of the evaluation ("carry-over" in the branch name is the variant). Sessions (windows.py/timeline.py):
- A 5ccc89cc 11-21 01:41Z-02:45Z, 61.7 min; operator typed `handoff`; handoff 12.1 min (advisor caught two bad claims; push).
- B 5eb61aa1 11-21 22:26Z-11-22 00:07Z, 100 min; resume to first dispatch 9.3 min (router, preflight, snapshot, step re-read, disk check); 2 compactions; operator typed `handoff` again; handoff 11.4 min.
- d9129a87 11-22 13:45Z: /ai-dlc resume mis-sent to an update session, aborted, 7 min wall/about 1 min active; no step cost.
- C 02774920 11-22 22:34Z-11-23 02:00Z; resume to first dispatch 8.6 min; 2 compactions; gate slices (165 KB) and the 1,068-line domain file partly reloaded after compaction (about 1.3 min).
- Total re-entry: handoffs 23.5 + resumes 17.9 + compaction recovery/step re-read about 10 = about 51 min of 218 lead-active min (23%). Gaps between sessions (about 19.5 h and 22 h) excluded.
- "Pulled repeatedly": 11 engine pulls fell in the step window (0.1195.0 to 0.1232.0, 11-21 08:58 to 11-22 17:27 EST), in separate update sessions bucketed outside this step. Not a restart.

<!-- message to team-lead 2026-11-29T22:33:15.868Z -->

step-carryover 6 of 7. K OPPORTUNITIES (wall first)
K1 DEFECT (fixed, unverified): the carry-over opening planning gate HARD_BLOCKed on Check 33. Operator wait 119.6+7.7 = 127 min (steps.csv 2.13 h), about 45 extra lead min, 12 min arms re-run. Fix = 0.1238.0 (c6b760edd; --gate-step in core/scripts/validate-request-coverage.sh), graph has it from 0.1241.0. Same release fixes gate-part briefs marking JSON files; s324 re-dispatched 3 "no-mark" gate shards (about 7 min, $1.2). Upper bound about 2.1 h + 30 min per carry-over sprint; confirm at the next carry-over gate.
K2 DEFECT: a final pass that stamps MET with open MAJOR is refused by Check 24 J3 ("MET stamp over 2 open MAJORs, repair records read: none"). Step :224-241 says only a non-MET pass is repaired; the adversary told the lead it could fix out-of-band. Cost: 14.5 lead min, an advisor call, $0.64/2.7-min remediator, a session boundary. Fix: any pass with a MAJOR gets a repair record. About 15 min per sprint.
K3 NOTE: 14 legacy statusless pending.md entries (S302/S304/S319/S321) failed Check 2 under the fail-closed STATUSLESS rule added in 0.1194.0: arms re-run 3.8 min plus a second shard wave, about 18 min and $2.6 over a clean gate. One-time per consumer; the pull's reconcile could list them.
K4 NOTE: repair growth. Party repair alone tripled the doc (26->92 KB, 139 repaired entries, about 475 B each); elicitation and pass 1 then review 5x the draft. Final KB per scoped item: s324 134/5 = 27; s323 about (329-124)/11 = 19. Unmeasured upper bound: halving repair growth would cut elicitation+pass 1 ($38.9) in proportion to review bytes.
K5 NOTE: dev seat $2.6, 2 unique MAJOR of 14; cross files 6 unique of 20 for $3.4.
K6 hypothesis (trial, not change): pass 1 chain = 23 spawns, $18.4, 26 min wall plus about 26 lead min, 14 MAJOR (3 substantive, 2 of them share 3+ tokens with earlier findings). Pass-2 single adversary read the whole 133 KB doc in 7 min for $2.9 and found 2 MAJOR. Trial: one unsharded adversary on the elicitation-repaired doc for one sprint, compare with sharded pass 1. Upper bound about $15 and 20 min; risk: a single reader finds less.
K7 NOTE: 7 round dispatchers $5.6/44 agent-min, each under 1 min of wall (elicitation dispatcher 7.3 min vs slowest shard 6.4).
K8 NOTE: lead "other" 113 min and snapshot 24 min of 218: hand-written briefs per round, snapshot refreshes forced by context sensors. gen-round-briefs.sh exists for stories; none for coe adjudicate/lane/fan-in rounds.

<!-- message to team-lead 2026-11-29T22:33:20.736Z -->

step-carryover 7 of 7. STATUS-QUO CHALLENGE and NOT MEASURED.
If the step were a script plus one judgment call, we would lose: the 5 operator questions the party escalated (answered later at requirements in 4 min), the live reads (APP_ENV fired on both rebalancers; 903b; the 52 read closed an item), and about 20 substantive elicitation MAJOR. We would not lose the 11 provenance/count pass-1 MAJOR (a script derives counts) or pass 2's two findings (repair-written text). Rounds that found nothing shipped: pass 3 (not run). Not shown: whether any one round's catches reached the shipped stories.
Operator asks in the step proper: 1 (item-2 scope, answered in 24 s); gate: 2 asks, 127 min wait (K1); requirements asked 2 more, answered in 4 min.
Contradictions with the brief or earlier reports: (a) the lead's "pulled repeatedly" is engine pulls between sessions, not a restart of carry-over; (b) the previous report's SHRINK of the step file was not done and the file grew 25%; (c) the previous report expected the diff-scoped pass to narrow; in s324 it read all 7 parts.
NOT MEASURED (availability): survival of each finding in shipped stories/PRD (available, long); s320 and s322 round-level data (available; totals only, s322/s323 findings per round are the previous report's); whether the 0.1238.0 fixes work (not observable until the next carry-over gate); answer times of the party operator questions beyond requirements (available, not read); the s324-installed gate-validation.md and step copies were not diffed against HEAD (available). Overlap counts use shared backtick tokens, 2 or more (control: a nonsense token gave 0), so unique counts are floors. rounds.py output reproduces every figure in 2 of 7; none failed to reproduce.
Scripts: see README.md in the scratch directory named in message 1.

<!-- reply 2026-11-29T22:33:28.975Z -->

Findings are in 7 messages sent to you, and there is no `findings.md`. A hook denied the Write ("subagents should return findings as text"), so I used the numbered-message fallback from RETURN-FORMAT.md. The scratch directory holds the scripts and `README.md`: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-carryover.OOiNzc`. The earlier cut-off message is superseded by these 7.

**Summary**
- s324's carry-over evaluation took 2.93 h, against 8.08 h in s323 and 13.38 h in s322. Its gate took 3.14 h, against 0.32 h in s323.
- It used 116 spawns and $96.0 at the 1-hour cache-write rate ($80.2 at the 5-minute rate). s323 was $166.1 / $143.2, with 88 spawns.
- Scope was smaller: 5 operator items from a 26 KB draft, against 11 items plus 262 unscoped from a 135 KB draft. So it is not a clean before/after.
- Every change the previous report decided was built in 0.1192.0 (`afc999d21`), and 0.1195.0 was installed when the first s324 part ran. Pass 3 narrowing is 0.1218.0, installed for sessions 2 and 3.
- There was no restart. The step ran across 3 lead sessions with 2 operator-typed handoffs, about 51 lead minutes of re-entry.

**Three most important findings**
1. **Final pass:** it cost 2 spawns and $3.5 (7.0 min for the adversary), against 19 spawns and $28.1 for s323's passes 2 and 3. It read all 7 document parts, because the repairs touched every part, so the diff scope did not narrow. Review rounds grew the document from 26 KB to 134 KB. Party, elicitation and pass 1 are about 85% of the dollars.
2. **DEFECT, gate:** a Check 33 HARD_BLOCK at the opening planning gate cost 127 min of operator wait and about 45 extra lead minutes. Release 0.1238.0 fixes it, and graph has it from 0.1241.0. It is not yet re-observed.
3. **DEFECT, step text:** a final pass that stamps MET with open MAJOR findings is refused by Check 24 arm J3. The step file does not say such a pass still needs a repair record. It cost 14.5 lead minutes, an advisor call and a $0.64 remediator.

**Contradicts the brief or the previous report**
- "Pulled repeatedly" was 11 engine pulls in separate update sessions, not a carry-over restart.
- The previous report's SHRINK of the step file was not done. The file grew 25%, to 337 lines and 22,309 B, with 5,091 B of rationale.

No BLOCKER. The Not-measured list is in message 7.

<!-- reply 2026-11-29T22:34:13.398Z -->

# step-carryover: carry-over evaluation and its gate, graph sprint 324 (s324)

Scripts and a README are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-carryover.OOiNzc`. Re-running `rounds.py` there reproduces the cost, role and elapsed tables. The window and class figures come from `windows.py` and `classes.jsonl`.

## Summary

- s324's carry-over evaluation took 2.93 h in-session, against 8.08 h in s323 and 13.38 h in s322 (`steps.csv`, defaults extraction). Its gate then took 3.14 h, against 0.32 h in s323.
- It used 116 spawns and $96.0 at the 1-hour cache-write rate ($80.2 at the 5-minute rate).
  - s323 was 88 spawns, $166.1 / $143.2.
  - s322 was 112 spawns, $191.2 / $173.8.
  - Lead dollars are $0 in all three (local lead models).
- Scope was smaller, so this is not a clean before/after. s324 evaluated 5 operator items from a 26 KB analyst draft. s323 evaluated 11 operator items plus 262 unscoped ones from a 135 KB draft.
- Every change the previous report decided for this step was built in 0.1192.0 (`afc999d21`, 2026-11-20 15:39 EST) and was installed when the first s324 part ran (0.1195.0). Pass 3 narrowing came in 0.1218.0, installed for sessions 2 and 3.
- The effect shows in the final pass. Pass 2 plus its repair was 2 spawns and $3.5. s323's passes 2 and 3 were 19 spawns and $28.1.
- The gate ate the gain: 2.12 h of operator wait on a Check 33 HARD_BLOCK. It is fixed in 0.1238.0, which graph has from 0.1241.0, but not yet re-observed.
- The evaluation never restarted. It ran across 3 lead sessions with 2 operator-typed handoffs, about 51 lead minutes of re-entry overhead.
- The review rounds grew the document from 26 KB to 134 KB. Party, elicitation and pass 1 are about 85% of the dollars.

## A. What the step is told to do

`core/skills/ai-dlc/steps/carry-over-evaluation.md` at 0.1281.0 is 337 lines, 22,309 B, with 0 code blocks.

- `:17` snapshot set.
- `:19-43` analyst dispatch (Rule 24), join on completion, scope limited to the confirmed items.
- `:45-84` context load, audit anchor 1a, trunk audit 1b, backlog health.
- `:86-142` item evaluation: defect ladder `:97-128`, process-exercise rule `:130-135`, label-source-check `:137-142`.
- `:144-158` party round, with the live reads dispatched in the same message.
- `:160-241` validation cycle: minimum-mechanism rationale `:186-216`, order rule `:218-222`, pass 2 and pass 3 as one adversary each `:224-241`.
- `:243-279` deferrals and rare_event. `:281-297` recurrence cross-check (4a). `:299-310` close and update backlog. `:312-337` Seam B, gate, read-and-follow `requirements.md`.

Size and what could be a script:

- Rationale text (Catches, Removed-when, False-positive cost) is 5,091 B, 22.8% of the file.
- The file grew 45 lines and 4.5 KB since the previous report (292 lines, 17,779 B). That report's "move the rationale out" shrink was not done.
- A script could carry 1a, 1b, the 4a incident match and the section 5-6 backlog marks. The lead already ran the marks as "a verified script" at 22:46. The rest is judgment.
- Graph's extension (`carry-over-evaluation-domain.md`, 2,677 B, three clauses):
  - Clause 900 restates core section 0, a drift risk. Graph PR #1351 and core 0.1192.0 landed the same scoping on the same day.
  - Clauses 901a (re-derive intensity) and 901b (subgraph prune check) are domain-specific.
- The installed step file at the sessions was 0.1195.0, 0.1218.0 and 0.1232.0. I did not diff those copies against HEAD.

## B. What each part cost

Source: `rounds.py` over `spawns.jsonl`, with parts assigned by spawn start window. Wall time comes from the lead transcripts (`timeline.py`, `windows.py`).

| Part | spawns | agent-min | $ (1h) | wall min | s323 spawns / $ |
|---|--:|--:|--:|--:|---|
| analyst | 1 | 13.8 | 1.9 | 14 | 1 / 6.0 |
| party review (dispatcher, 4 cross, 28 parts) | 33 | 78.4 | 26.8 | 11.1 | 29 / 35.6 |
| party repair (7 sections), adjudication (8 + dispatcher), lane-1, fan-in | 18 | 70.4 | 15.8 | about 25 | 8 / 32.6 (incl. closure writer) |
| live reads | 4 | 20.0 | 5.1 | beside | 4 / 6.3 |
| elicitation chain | 26 | 82.7 | 20.5 | about 31 | 11 / 26.0 |
| pass 1 chain | 23 | 69.2 | 18.4 | 26.3 | 12 / 29.5 |
| pass 2 plus repair | 2 | 9.7 | 3.5 | 11 | 13 / 19.5 |
| pass 3 | 0 | 0 | 0 | 0 | 6 / 8.6 |
| gate adjudicators | 9 | 19.2 | 3.9 | 22 (clean run about 4) | 4 / 2.0 |

The rows sum to 116 spawns, 363.4 agent-minutes and $95.9 (`spawns.jsonl` says $96.0). The s323 column was re-derived with the previous report's windows and matches it.

Roles in s324 (spawns / $):

- remediator 46 / 29.3
- adversary 17 / 25.7
- architect 8 / 11.7
- tea 8 / 8.1
- ops 3 / 4.8
- gate-adjudicator 9 / 3.9
- general-purpose (the 7 round dispatchers) 7 / 5.6
- dev 8 / 2.6
- pm 8 / 2.1
- analyst 2 / 2.2

Elapsed hours (`steps.csv`):

| | elapsed | lead active (gaps up to 300 s) | agent wait over 300 s | operator wait |
|---|--:|--:|--:|--:|
| s322 evaluation | 13.38 | 3.52 | 4.19 | 5.67 |
| s323 evaluation | 8.08 | 3.78 | 1.24 | 3.06 |
| s324 evaluation | 2.93 | 2.62 | 0.30 | 0.005 |
| s322 gate | 0.33 | 0.33 | 0 | 0 |
| s323 gate | 0.32 | 0.32 | 0 | 0 |
| s324 gate | 3.14 | 1.01 | 0 | 2.13 |

- The previous report corrected s323 to 8.4 h. I use the default extraction here.
- Lead calls and active minutes (evaluation plus gate, `classes.jsonl`): s322 1,050 / 268, s323 811 / 271, s324 1,112 / 218.
- s324 lead classes in minutes: other 113, idle-wait 37, snapshot 24, merge 21, step re-read 7.4 (70 calls), dispatch 6, gate-run 4.6, compaction recovery 2.4.
- Compactions: 4 in s324, 8 in s323.

## C. What each part produced

- **Analyst:** `s324/carry-over-evaluation.md`, draft `b00756c1e`, 26,163 B.
- **Party:** 32 seat files `_bmad-output/party-mode/s324/carry-over-evaluation-{pm,architect,dev,tea}-{1..7,cross}.md`, plus `carry-over-evaluation-party-repair-p1.md` and `-party-serial-repair-p1.md`.
- **Elicitation and passes:** `shards/coe-elicitation`, `shards/coe-p1`, `coe-adversarial-p1.md` and `-p2.md`, `coe-repair-p1.md` and `-p2.md`.
- **Live reads:** `app-env-prod-read.md`, `903b-organic-window-read.md`, `52-merkl-claim-read.md`.
- **Gate:** `implementation-artifacts/s324/gate-adjudication/planning-*`.

Document size by commit (`fence.py`):

| Stage | Size |
|---|--:|
| analyst draft | 26.2 KB |
| after party repair | 92.0 KB |
| after party serial | 107.6 KB |
| after elicitation | 123.4 KB |
| after pass 1 | 133.2 KB |
| final (417 lines) | 134.2 KB |

Derived fences are only 5% of the bytes, so the growth is prose.

## D. Who reads it

- The final document is cited by:
  - `requirements-context.md` (3 cites) and `prd.md` (2 cites)
  - `architecture-context.md` and `implementation-readiness-stories.md`
  - `requirements-adversarial-p1/p2.md` and `requirements-elicitation*.md`
  - the gate adjudication parts
- That is from `git grep` at graph HEAD. The control is `prd.md`, which returned 76 hits for "S324".
- Downstream MAJOR findings that share 2 or more backtick tokens with a carry-over finding (`ovl.py`, a ceiling): requirements p1 1 of 10, requirements p2 2 of 4, architecture p1 6 of 11. Architecture re-reviews the most of the same claims.

## E. What each round caught

Source: `cnt.py`, `titles.py`, `disp.py`, `ovl.py`.

- **Party:** 178 findings, 94 MAJOR and 84 minor, 0 CRITICAL.
  - Repair entries: 102 repaired, 16 escalated, 2 skipped. The serial repair added 37 repaired, 7 escalated, 20 skipped.
  - Unique MAJOR (no 2-token overlap with another seat, a ceiling on re-raise): 38 of 94.
  - Per seat: architect 16 of 32 ($11.7), tea 12 of 28 ($8.1), pm 8 of 20 ($2.1), dev 2 of 14 ($2.6). The cross files had 6 of 20 ($3.4).
- **Elicitation:** 70 findings, 38 MAJOR and 32 minor.
  - About 20 of the 38 MAJOR are substantive:
    - an AC that cannot be carried out for 2 of 6 Matic filters
    - "AC4 DISCHARGED rests on unit tests nobody ran"
    - a sqrtPriceLimit that does not bound output
    - conflicting story placement
  - 15 of 38 share 2 or more tokens with a party finding.
  - Entries: 73 repaired, 4 escalated, 5 skipped.
- **Pass 1:** 22 findings, 14 MAJOR and 8 minor.
  - 3 are substantive: the gas-refusal enumeration, a PUT model wrong in three places, and an AC4 contradiction.
  - 11 are provenance, count or contradiction findings.
  - 8 of 14 share 2 or more tokens with an earlier finding.
  - 12 were repaired plus 8 in the serial repair; 5 were escalated.
- **Pass 2:** 5 findings, 2 MAJOR and 3 minor. Both MAJOR sit on text the pass-1 repair wrote.
- **Pass 3:** none.

Every repaired entry changed the document by construction. I did not trace survival into the shipped stories. The s323 figures from the previous report are party 180 (4 CRITICAL), elicitation 40, pass 1 13 MAJOR, pass 2 7, pass 3 1. I did not re-derive them.

## F. Verdicts

- **KEEP:** analyst, party review, party repair and adjudication. Elicitation too, since it reads the repair text and caught about 20 substantive MAJOR.
- **SHRINK or MERGE by trial only:** pass 1 (K6).
- **KEEP as built:** pass 2. **KEEP as a cap:** pass 3.
- **CUT candidate:** the dev seat ($2.6, 8 spawns, 2 unique MAJOR, no wall). The previous report kept it.
- **SCRIPT:** 1a, 1b and 4a.
- **MOVE:** the 5,091 B of step rationale to the notes channel.

## G. Smallest version that keeps the earned catches

Analyst draft, then the party round, then section repair with adjudication, then elicitation. After that comes one final adversary that reads the whole document and whose findings always get a repair record, then the gate. Merging pass 1 into that final pass waits on the K6 trial.

## I. The decided changes

| Change | Built (version, location) | Installed at s324? | Effect on s324 |
|---|---|---|---|
| Pass 2 replaced by one final pass plus a mechanical join of pass-1 CRITICAL/MAJOR to repair entries | 0.1192.0. Step `:224-241`. Arm P1J at `core/scripts/validate-adversarial-convergence.sh:4833`. `merge-adversarial-shards.sh --check-keys` at `:1938` | Yes (0.1195.0 at start; pass 2 ran under 0.1218.0) | One adversary, 7.0 min, $2.9, read all 7 parts, 2 MAJOR. All 14 pass-1 MAJOR were named, so P1J held. Pass 2 plus repair was 2 spawns / $3.5 / 11 min wall, against 13 / $19.5 / 39-60 min in s323 (report figure). K2 describes one snag |
| Pass 3 as one adversary, no shards (BL-911 cap, arm M) | 0.1218.0. Step `:232-241`. Arm M at `validate-adversarial-convergence.sh:2069` | Yes (sessions 2 and 3) | Not exercised, because pass 2 stamped MET. s323 pass 3 was 6 spawns / $8.6 |
| Analyst evaluates operator-scoped items only | 0.1192.0. Step `:36-38` | Yes | Draft 26 KB for 5 items. Section 1b reports OPEN 223 with no per-item text. Final document 134 KB against 329 KB in s323, but larger per scoped item (K4) |
| Join waits for the analyst's completion | 0.1192.0. Step `:30-35` | Yes | The first-write beat fired at 01:52:50. The lead held the party until completion at 01:57:20. The seats saw the full draft, where s323's seats saw half |
| Live reads dispatched with the party round | 0.1192.0. Step `:156-158` | Yes | The `APP_ENV` ops read and the 1inch fetch went in the party message at 02:01:30. Two later reads (903b, 12.8 min; item 52, 3.2 min) were named by findings and went out at 22:36 and 23:19 |
| Sections 4-6 edits before fences | 0.1192.0. Step `:218-222` | Yes | Partly worked. Backlog marks were done at 22:46, before elicitation. A live read then closed item 52 at 23:23 and made 3 fences stale. The fix was a $0.40, 2.8-min remediator plus a $0.14 "four closes lines" writer. The s323 closure writer cost $2.9 and 10 min |
| Operator-stood decision not re-decided by a repair | 0.1192.0. Step `:220-222` | Yes | The lead checked the answer bytes at 23:17 before the fan-in brief. There was no re-decision loop. In s323 that loop cost 12 min of operator wait |
| One cross agent per seat in party, one in elicitation, one in pass 1 (BL-810) | 0.952.0. Step `:195-216` | Yes | Party: 4 crosses, $3.4, 20 MAJOR, 6 unique. Elicitation cross: $2.1, 17 findings. Pass-1 cross: $1.5, 5 findings |
| BL-1175 carry-over items (H3) | 0.1192.0 | Yes | The "cycle restarted at a higher pass gets no era token" item was fixed in 0.1229.0 (BL-911 closed), installed from 0.1232.0. No restart occurred |

How I established the versions:

- `git log -S` on each phrase of the step file returns `afc999d21` (`pick.sh`, `d.sh`).
- 0.1218.0 is `db35fc43a` (11-21 14:42 EST, pulled 16:09).
- 0.1229.0 is `8ef9b6eb4`, pulled with 0.1230.0 on 11-22 at 12:44.
- Engine per session: A 0.1195.0, B 0.1218.0 (pulled before it ran), C 0.1232.0 (pulled 17:27 EST before it ran 17:34-21:00).

## J. Re-entries

There was no restart and no re-run of the evaluation. "carry-over" in the branch name is the variant name.

- **Session A** (`5ccc89cc`), 11-21 01:41Z to 02:45Z, 61.7 min.
  - The operator typed `handoff`. The handoff took 12.1 min. The advisor caught two bad claims, then the push.
- **Session B** (`5eb61aa1`), 11-21 22:26Z to 11-22 00:07Z, 100 min.
  - It took 9.3 min from resume to the first dispatch: router, preflight, snapshot, step re-read, disk verification.
  - It had 2 compactions. The operator typed `handoff` again, and the handoff took 11.4 min.
- **`d9129a87`**, 11-22 13:45Z. An `/ai-dlc` resume was mis-sent to an update session and aborted. That was 7 min wall, about 1 min active, with no step cost.
- **Session C** (`02774920`), 11-22 22:34Z to 11-23 02:00Z.
  - It took 8.6 min from resume to the first dispatch.
  - It had 2 compactions. After the 01:53 compaction the gate slices were partly reloaded, about 1.3 min.
- **Re-entry total:** handoffs 23.5 min, resumes 17.9 min, compaction recovery and step re-read about 10 min. That is about 51 of 218 lead-active minutes (23%).
- The idle gaps between sessions (about 19.5 h and 22 h) are excluded.
- **"Pulled repeatedly":** 11 engine pulls fell inside the step window (0.1195.0 to 0.1232.0, 11-21 08:58 to 11-22 17:27 EST). They ran in separate update sessions, bucketed outside this step. They are not a restart.

## K. Opportunities, wall clock first

- **K1, DEFECT, fixed but unverified.** The carry-over opening planning gate hit a Check 33 HARD_BLOCK.
  - Cost: 127 min of operator wait (119.6 + 7.7), about 45 extra lead minutes, a 12-min arms re-run.
  - The fix is 0.1238.0 (`c6b760edd`, `--gate-step` in `core/scripts/validate-request-coverage.sh`).
  - The same release fixes gate-part briefs marking JSON files. s324 re-dispatched 3 "no-mark" gate shards (about 7 min, $1.2).
  - Upper bound: about 2.1 h plus 30 min per carry-over sprint. Confirm at the next carry-over gate.
- **K2, DEFECT.** Check 24 arm J3 refuses a final pass that stamps MET with open MAJOR findings. Its message was "MET stamp over 2 open MAJORs, repair records read: none".
  - Step `:224-241` says only a non-MET pass is repaired, and the adversary told the lead it could fix them out-of-band.
  - Cost: 14.5 lead minutes, an advisor call, a $0.64 / 2.7-min remediator, a session boundary.
  - Fix: any pass with a MAJOR gets a repair record. Saves about 15 min per sprint.
- **K3, NOTE.** 14 legacy statusless `pending.md` entries (S302, S304, S319, S321) failed Check 2 under the fail-closed rule added in 0.1194.0.
  - Cost: a 3.8-min arms re-run plus a second shard wave, about 18 min and $2.6 over a clean gate.
  - It is one-time per consumer. The pull's reconcile could list them.
- **K4, NOTE, repair growth.** The party repair alone tripled the document (26 to 92 KB, 139 repaired entries, about 475 B each).
  - Elicitation and pass 1 then review 5 times the analyst draft.
  - Final KB per scoped item: s324 134 / 5 = 27; s323 about (329 − 124) / 11 = 19.
  - Unmeasured upper bound: halving repair growth would cut elicitation plus pass 1 ($38.9) in proportion to review bytes.
- **K5, NOTE.** Dev seat: $2.6 for 2 unique MAJOR of 14. Cross files: 6 unique of 20 for $3.4.
- **K6, hypothesis for a trial, not a change.** The pass 1 chain is 23 spawns, $18.4, 26 min wall plus about 26 lead minutes, for 14 MAJOR.
  - 3 of those are substantive, and 2 of the 3 share 3 or more tokens with earlier findings.
  - The pass-2 single adversary read the whole 133 KB document in 7 min for $2.9 and found 2 MAJOR.
  - Trial: one unsharded adversary on the elicitation-repaired document for one sprint, compared with a sharded pass 1.
  - Upper bound about $15 and 20 min. Risk: a single reader finds less.
- **K7, NOTE.** The 7 round dispatchers cost $5.6 and 44 agent-minutes, and each added under 1 min of wall. The elicitation dispatcher took 7.3 min against 6.4 for its slowest shard.
- **K8, NOTE.** The lead's "other" class (113 min) and snapshot class (24 min) make up 137 of 218 minutes. Briefs are hand-written each round, and snapshots are refreshed under context-sensor pressure. `gen-round-briefs.sh` exists for stories, but nothing generates the adjudicate, lane and fan-in briefs for this step.

**Status-quo challenge: what a script plus one judgment call would lose**

- The 5 operator questions the party escalated, answered later at requirements in 4 min.
- The live reads. `APP_ENV` was set on both rebalancers; the 903b read; the item-52 read closed an item.
- About 20 substantive elicitation MAJOR.

It would not lose the 11 provenance and count MAJOR in pass 1, since a script derives counts. It would not lose pass 2's two findings either, which sit on repair-written text. The only round that found nothing that shipped is pass 3, which did not run. I did not show whether any single round's catches reached the shipped stories.

Operator asks in the step proper: 1 (the item-2 scope question, answered in 24 s). The gate had 2 (127 min of wait, K1). Requirements asked 2 more, answered in 4 min.

## Contradictions with the brief or the previous report

- "Pulled repeatedly" is engine pulls between sessions, not a restart of carry-over.
- The previous report's step-file shrink was not done, and the file grew 25%.
- The previous report expected the diff-scoped pass to narrow its reading. In s324 it read all 7 parts.

## Not measured, and whether it was available

- Survival of each finding in the shipped stories and PRD. Available but long; not run.
- Round-level data for s320 and s322. Available; I re-derived totals only. The s322 and s323 findings-per-round figures are the previous report's.
- Whether the 0.1238.0 fixes work. Not observable until the next carry-over gate.
- Answer times of the party operator questions beyond the requirements step. Available, not read.
- The s324-installed `gate-validation.md` and step copies were not diffed against HEAD. Available.
- Overlap counts use shared backtick tokens (2 or more), so unique counts are floors. A nonsense control token gave 0 overlaps.
- Everything reported reproduces from the scripts in the scratch directory. Nothing failed to reproduce.
