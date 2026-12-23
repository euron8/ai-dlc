<!-- reply 2026-12-23T06:44:02.089Z -->

**Plain summary**
- In s327's planning steps the pipeline waited **163.2 h** on the operator. **162.0 h** of that is 20 questions. s325 spent 13.4 h on the same four steps and s324 spent 22.0 h.
- **130.8 h** went on questions the review-series mechanics force: how to resolve a capped series, or whether to raise its ceiling. Every one was answered with the lead's recommendation, like all 40 answers.
- The 30-minute auto-proceed shipped, but it **never fired**. By its own wording it excludes every decision that cost time, and none was filed through it.
- The new ask-shape hook worked: recommendations went from about half of questions to all of them. The waits did not shrink, because nobody was at the machine.

## 1. The asks
Population: executed `AskUserQuestion` calls in graph lead sessions, 12-12T19:47Z to the pin. There were 31 calls: **11 denied** by the hook and **20 executed** (40 questions). All 20 were asked in five sprint sessions (fb59fa3a, 4eb4a9a3, 3616ea71, 41f7cec6, e295338f).

No ask spans a session end, so minutes are tool_use to tool_result. Times are UTC. "Rec" means a Recommended option was present; "Prem" means a path:line premise. Every answer was the recommended option.

Class: **C** = took the marked recommendation. **B** = same decision answered before. Script: `view.py`, then `view.txt`.

| # | Asked → answered | Min | Step | Question (paraphrase) | Options per question | Rec/Prem | Class |
|--|--|--:|--|--|--|--|--|
|1|13 07:04→07:04|0.5|carry-over|sprint scope and 3 carve-outs|3,2,2,2|y/y|C|
|2|13 08:16→09:45|89|carry-over|epic criteria, row discharge, count basis|3,3,3,3|y/y|C|
|3|13 09:46→10:24|39|carry-over|timeout discharge, check tolerance|3,3|y/y|C|
|4|13 13:33→13:38|5|requirements|confirm 4 lead interpretations|3,3,3,3|y/y|C|
|5|13 16:11→17:11|60|requirements|4 money-path semantics|2,3,4,2|y/y|C|
|6|13 17:11→17:11|0.2|requirements|capture window counting|2|y/y|C|
|7|13 18:13→19:56|103|requirements|reverted swap leg cost|3|y/y|C (mostly follows from #5)|
|8|13 22:12→23:21|69|req p3|how to resolve the cap|3|y/y|C|
|9|13 23:54→14 15:55|961|req p4|second cap kind|2|y/y|C|
|10|14 16:23→21:11|288|req p4|the chosen cut cannot close arithmetically|4|y/y|C (follow-up to #9)|
|11|14 23:29→15 11:51|742|req p5|diverged: re-rule and run p6, revert, or stop|4|y/y|C|
|12|15 13:37→13:38|1.4|req p6|last release: cut, revert or hold|3|y/**no**|B (#9–#11)|
|13|16 01:26→17 02:14|1489|stories p2|restart as p3, plus 3 unrelated items|3,3,3,2|y/y|C (the parity question repeats #1)|
|14|17 02:20→18 04:32|1572|stories p3 running|4 passive operator items|2,2,2,2|y/y|C (class set repeats #5)|
|15|18 04:41→19:19|878|stories p3|cap kind, plus a tolerance number|3,3|y/y|C (number repeats #14)|
|16|18 20:22→20 22:21|2999|stories p4|raise ceiling to 2|4|y/y|C|
|17|20 23:40→21 01:05|85|stories p5|fix five, fix two, or stop|3|y/y|C|
|18|21 01:15→04:41|206|stories p5|ceiling to 3 (the #17 choice could not run)|2|y/y|B (#17, #16)|
|19|22 11:37→13:47|130|stories p6|ceiling to 4|3|y/y|B|
|20|22 15:01→15:02|1.6|stories p7|ceiling to 5|2|y/y|B|

**Totals by class**

| Class | s324 asks / h | s325 | s326 | s327 |
|--|--|--|--|--|
| Needed and unforeseeable | 7 / 8.0 | 3 / 3.2 | 4 / 1.1 | 0 / 0 |
| Same decision answered before | 22 / 10.7 | 2 / 3.0 | 3 / 0.3 | 4 / 5.65 |
| Took the marked recommendation | 24 / 17.7 | 14 / 21.2 | 15 / 6.1 | 16 / 156.3 |
| No recommendation | 13 / 15.6 | 19 / 13.2 | 12 / 6.8 | 0 / 0 |
| Not a decision | 3 / 9.1 | 5 / 0.4 | 2 / 0.0 | 0 / 0 |

- s324 comes from the b273 report's class table (69 asks at its pin). s325 and s326 come from b285 section 6.2.
- "No recommendation" falling to 0 is true by construction because the hook denies it. Those hours did not disappear.
- "Needed" is 0 because every answer matched the recommendation. That does not show the questions were foreseeable.

**Question-less pause turns** (`turns.py`, 24 turns that preceded an operator message)
- A 67-minute stall on an API/compaction failure is booked as operator wait. It is the whole non-ask part of requirements.
- One 11.7 h "Handoff blocked" turn (3616ea71, 12-21 04:55→16:36) is **not** in the booked wait and is not counted here. That turn also did not say what it needed from the operator (NOTE).
- In the ai-dlc pull sessions there were four merge or filing waits, 67.7 min together.
- The rest were API errors, short commit waits, or the operator asking for an ETA on background work.

## 2. Did 0.1349.0 engage?

**Hook: yes.** The installed hook is `graph/.claude/hooks/ai-dlc-ask-shape.sh`. Lines :59 and :62 build the refusal text and :69 emits the deny.
- 11 denials, 35% of calls: 7 for a missing premise only, 4 for both recommendation and premise.
- The deny text reads "no premise locator -- cite each premise stated as fact as path:line…".
- Ten were re-asked, mostly within seconds (one took 171 s). One, a "present these now or later?" status question at 12-15 22:43, was dropped and the lead carried on. That is a correct catch.

| Per question (`base.py`, `pres.py`) | s324 | s325 | s326 | s327 |
|--|--|--|--|--|
| Recommendation present | 50/96 | 22/65 | 31/54 | 40/40 |
| Premise present | 14/96 | 26/65 | 8/54 | 39/40 |
| Denied calls | 2 | 4 | 2 | 11 |

**DEFECT (hook leniency)**
- #12 has no path:line. It passed because a byte count "~180" near a `.md` name matches the `~N` arm (`core/hooks/ai-dlc-ask-shape.sh:44`). I ran the hook on that input: allowed; the no-locator control was denied.
- Line :48 uses `any`, so two questions (#2 Q2, #3 Q1) passed with **two** Recommended badges.

**30-minute proceed: never fired.** 15 asks waited over 30 min, 154.3 h beyond the 30th minute.
- **0** filed through the timed route. In graph `docs/escalations/pending.md`: "DP-327-" 0, "Proceeds at:" 0, "Veto window:" 0. `git log --all -S` for each since 12-12 is also 0. The control `DECIDED_AUTONOMOUSLY` returns 438 lines. `_bmad-output/.dp/` does not exist.
- **Eligible hours under the rule as written: 0.** `rule-bodies/rule-11.md:247` excludes money path, live mutation, locked requirement, scope, step-reserved and operator-owned values (:142 names "a cap, a ceiling"). Question by question:
  - #2, #5, #7: money path or scope.
  - #3: operator-owned tolerance.
  - #9, #10, #11, #15–#19: the step reserves the choice to the operator, or it is a ceiling.
  - #13: restart, a ceiling disposition, money, and the operator's own values.
  - #14: a live-service rule, a live database read, and two operator values.
  - #8 (69 min) is the same as #9.

**Can it fire at all? Yes, mechanically, but only for decisions the lead routes there at ask time.**
- The only timer is a background beat the lead must arm itself (`rule-11.md:249`, `AI_DLC_WAIT_BEAT_SECS=1800`). The foreground-budget hook allows a `run_in_background` beat; it denies only a shell `&` (`ai-dlc-foreground-budget.sh:65-74`).
- The Stop hook accepts the timed block (`ai-dlc-continue.sh:1811-1817`).
- Choosing that route is **prose only**. No hook converts or times an `AskUserQuestion`, and no hook denies an ask that was eligible for the timed route. `reversib` matches one hook, `continue.sh`, in a comment.
- **A pending ask holds the lead completely.** No assistant line appears inside any of the 20 pending spans. Direct proof on #14: a task notification was queued at 12-17T02:25:53Z and removed at 12-18T04:32:20Z, just after the answer. A beat armed beside a pending ask could not wake the lead.
- `rule-11.md` was never read by any of the five sprint sessions (0 executed calls; `_gate-procedures.md` had 215). The 30-minute sentence does sit in `SKILL.md:162`.
- NOTE, not tested: `rule-11.md:251` says "proceed" but does not say to clear the pause flag, and a capped series raises that flag.
- Version check: the hook and `rule-11.md` are byte-identical from 0.1350.0 to 0.1368.0. The validator, `_gate-procedures.md` and `continue.sh` changed, but the cited operator-reservation and quote lines also exist at 0.1350.0.

## 3. Standing rulings (item 2b)
- **Built in the engine:** yes. Graph has the hook (registered) and `standing-rulings.sh`.
- **Created in graph:** no. `_bmad-output/operator-standing-rulings.md` is absent with 0 commits on any ref. No "Standing ruling proposal" appears in `pending.md` or in any ask.
- **It could not have covered the costly ones.** Step-reserved and tier-1 classes can never become a row (`core/schemas/operator-standing-rulings.json:13-14`).
- **Ceiling rulings: confirmed, and there were four raises, not three.** #16, #18, #19 and #20 took the ceiling from 1 to 5 (graph `.claude/settings.json` commits show 2→3→4→5 after the first). Each was the same choice: raise by one and fix the named wording defects, or stop. Each was answered "raise". They hold **55.6 h**.

## 4. Asks the series mechanics forced
These are #8–#13 and #15–#20: 12 asks, **130.8 h**. #13 and #15 also carry unrelated questions.

**Does the engine require the operator?** Yes, three times over.
- `_gate-procedures.md:927`: "The operator picks the kind."
- `validate-adversarial-convergence.sh:1602-1716`: the resolution record must quote a genuine operator message. `:1667-1668` requires that message to be **after** the blocking pass, so a quote given at sprint start cannot satisfy it.
- `:2028` and `:2063`: a ceiling of 1 by default. A second unanchored resolution denies every dispatch.

**Would a default be reversible?** In plain terms yes. Each repair edits repo-local planning files and can be reverted with git, and the ceiling is one settings value. The rule's text still classes it as operator-owned.

**The restart at #13** was forced by the adversarial-merge cross-directory bug. BL-1339 fixed it in 0.1351.0, so do not re-propose it.

## 5. Overnight or daytime
Window 22:00–07:00 at -0500: **66.9 h** of the 162.0 h is overnight and 95.0 h is daytime (`pend.py`).

This does not separate asleep from deliberating, because the operator was **away**. Inside every ask over 30 min there are **0** typed operator messages in any project on this machine; the control is 140 such messages in the window (`pres.py`, `h.py`). #16's 50 h runs from Friday afternoon to Sunday evening. The count omits answers to asks in other projects and any other device.

## 6. Opportunities (UPPER BOUND; they overlap, do not add them; about $0)
Dollars are about $0 for all of them: the s327 lead is local and idle while waiting.

1. **Let a capped series proceed on the recommendation after 30 min.** ≤101.5 h over #8–#12 and #15–#19; ≤125.8 h with #13.
   - Change `rule-11.md:243,247`, `_gate-procedures.md:927`, and `validate-adversarial-convergence.sh:1602-1716` to accept a recorded delegation instead of a fresh quote.
   - The ask must become a DP block, not an `AskUserQuestion`.
   - This reverses "operator picks the kind", so it is the operator's decision.
2. **Or pre-rule once per sprint** ("on a cap, take the recommendation; raise the ceiling up to N; stop if X").
   - Same ceiling as item 1; the ceiling part alone is ≤55.6 h.
   - Carrying #16's answer forward would cover ≤5.6 h (#18–#20).
   - Change `validate-adversarial-convergence.sh:1667-1668` (the after-the-pass bound) and `operator-standing-rulings.json:13-14`.
3. **Do not block on questions that gate nothing.** ≤25.7 h (#14).
   - Four passive items were asked while the p3 reviewers ran. They finished at 02:26Z and could not be merged until the answer a day later.
   - `rule-11.md:235-237` ("Never wait for a running lane before asking") drives this. Items that gate no work should be non-blocking `pending.md` entries.
4. **Tell the operator a question is waiting.**
   - Graph's `.claude/settings.json` has `"Notification": []`, and core has no notify code (control: `DECISION PENDING` does match). No notification was ever sent.
   - Change `templates/settings.json.template`.
   - Hours are unmeasured: up to the 154.3 h in theory, with no evidence an alert would have been answered sooner.
5. **Offer only options that can run.** ≤8.2 h (#10 and #18).
   - #9's cut could not close by arithmetic, and #17's choice needed a ceiling raise it did not mention.
   - At `_gate-procedures.md:936-940`, have the lead dry-run each option's preconditions before presenting it.
   - #15 also re-asked a number because #14 recommended "name a number" without giving one.
6. **Batch planning questions.** ≤2.3 h (#3 folded into #2; #7 into #5).
7. **Fix the two hook leniencies** in section 2. No hours; they are correctness fixes.

**Should these asks exist?** The evidence says the ceiling raises should not, as separate asks: four times the same choice. The cap-kind asks were answered as recommended every time (s327 only, so this is not proof they always will be). Fewer review passes would remove them at source, which overlaps with the convergence reader.

## Not measured, and whether it was available
- Whether the operator would have overruled a timed default: not available.
- Whether the operator was on another device or saw the questions: not available.
- Hours a non-blocking lead could actually have used during series-blocked asks: not measured. It needs a dependency replay, and only #14 has direct evidence.
- Reply-to-next-dispatch latency after each answer: not measured, though available.
- The reconciler's handoff-idle audit: it belongs to the sibling. My ask spans sum to the booked wait per session (3616ea71: 120.47 h both ways).

Scripts and tables are kept in `/private/tmp/claude-501/s/993211726063/scratchpad/operator-asks.qTks0G/` (`README.txt` lists them).
