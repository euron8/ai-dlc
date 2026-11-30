<!-- reply 2026-11-29T22:26:07.944Z -->

I split sections 9a and 9b into individual changes and searched `docs/backlog.md`, `docs/backlog.archive.md` and `core/` for each. Controls were `BL-1175` (5 hits in the open backlog), a hit on `bug-analysis-adversarial` in `core/.../bug-investigation.md`, and a known-absent token (`zzqq9x`, 0 hits).

**(a) Changes with no backlog work item and no code**

| Change | Row | Evidence searched |
|---|---|---|
| Fix the two stories-step stalls. (D1) `wait-for-deliverable.sh` refuses at the first beat on a permanent header failure. (D2) A silent-shard rule keyed on a tool_use with no result. | Stories (section 6.5; claimed in the section 6.5 numbered list at line 1151, 88 min of idle) | BL-1175 item 25 lists the stories changes and omits the stalls. Section 8 row 15 cites BL-975 and BL-716 for "silent-shard rule", but "silent-shard" appears in the open backlog 0 times and the archive once, and "permanent header" appears nowhere. `core/scripts/wait-for-deliverable.sh` has 63 "header" lines, but none of the "first beat" hits is a permanent-header refusal. Control: 52 "deliverable" lines in the same file. |
| bug-investigation's fixed adversarial output path (`bug-analysis-adversarial.md`) overwrites prior files (named a defect). | Minor steps (section 6.14, NOTE at line 2443) | 0 hits in the open backlog. The 4 archive hits are an old, unrelated entry. `bug-investigation.md:122` still writes the fixed path (control: 1 hit in that file). |

I read 9b's "Kind vocabulary" and "premises" changes as covered, but only by BL-1175 item 25 and item 23's wording. I did not check that either was built.

Not additive, so excluded: the 9b Kept rows (post-compaction advisor call, elicitation, sprint-review panel, dev evidence checklist, minor steps kept), 9a items 1, 6, 8 and 9, and the withdrawn 9a item 5.

**(b) Changes that do have an item** (BL id, then built status where I could tell)

- **Admission wall.** BL-1186 items 1-3, built in part. The 0.1186.x-era notes were not checked individually.
- **Implementation gates.** BL-1186 item 6 (gates 1 and 2 together on one frozen sha) and item 7 (gate 3 script arms plus one adjudicator). Both are PARTIAL through 0.1281.0. Check 7 is a script as of 0.1280.0 and 0.1281.0. Checks 3, 8, 10 and 19 are held or failed proof.
- **Implementation build.** BL-1186 items 8-12 (dispatch script, handoff check last, run summaries, bookkeeping script, dead sections). Item 4 states the dependency-only wave rule.
- **Gate validation.** BL-819 item 11 (one program per gate) and item 12 (validators move to the producing step; `gate_types`).
- **Route, handoff and session.**
  - BL-819 items 13-16: pre-flight script, fresh-start file, snapshot budget, handoff one beat, guard treats a live backgrounded push as pending, recovery state excerpt.
  - Items 21 and 22 are built.
  - Item 18 is the Kept post-compaction advisor call.
- **Requirements, stories, architecture and carry-over.**
  - BL-1175 item 23 (requirements: brief and architecture-impact out of the reviewed subject, SPEC rendered once, scripted bookkeeping, premises settled, MINORs recorded, NFR shard split).
  - Item 24 (carry-over, including pass 2 replaced by one final pass and the mechanical join).
  - Item 25 (stories, minus the stalls). Item 26 (architecture). Item 27 (a commit after each review round). Item 28 (elicitation kept).
  - Whether 23-26 are built was not checked.
- **Sprint review.** BL-1189 items 1-6 are all PARTIAL (the items 1, 4 and 6 are built at 0.1194.0 and 0.1229.0; the 914/915/929 counts are consumer-owned).
- **Deploy-validate.** BL-1189 items 7-8: scripted spine, visual confirm merged into browser smoke, quiet-window controlled event, fix branches pushed from a clean checkout, approval not re-asked.
- **Retro.**
  - BL-1189 item 9 (7-analyst drafting cut, `gate[retro]` adjudicators scripted, `validate-artifact-paths` added, 7b bundle cut).
  - Item 10 (three-seat party).
  - Item 11 (one-push scripting, commentary pause moved after the PR push, steerability FAIL routed to the engine, the `rm -rf retro-artifacts` fix, sprint-ship counters cut).
  - Built status was not read.
- **Update flow.** BL-1190 items 1-5 all built (0.1191.0).
- **9a item 2 (runbook and push-time coverage check).** BL-1191. Item 4 is built as `scripts/validate-efficiency-report-coverage.sh`, arm PE1.
- **9a item 3 (boundary records).** BL-819 item 20 and BL-1174.
- **9a item 4 (standing rulings and proceed on recommendation).** BL-972 items 6 and 7, owed. Also BL-972 item 9 (fix-forward asks dropped).
- **9a item 5 replacement.** BL-1166 item 4: refuse head-missing, placeholder and empty-section captures, delivered 0.1189.0 (`core/scripts/validate-handoff-evidence.sh:1661`, `:1644`, `:2062`).
- **9a item 6 and item 7.** BL-1175 item 2, closed on its own condition. BL-819 item 11 replaces its old item 6.

**(c) The five engine build briefs**

No backlog entry or analysis text defines them. The only mentions are the report's own two lines (2729, 2769, held at lead ai-dlc-1d) and three archive provenance lines that name ai-dlc-1d as the lead who allocated ids. From the records, the likely five are the five entries section 8 names as goal entries with "batch 261, cluster E" releases:

1. BL-1186, unit E2: implementation admission wall and gates.
2. BL-1189, unit E5: late steps (sprint review, deploy-validate, retro).
3. BL-1190, unit E6: update flow as one driver.
4. BL-1187, unit E7: subagent fixed-context dollars.
5. BL-1191, unit E8: repeatable efficiency analysis. Its `PARTIAL (batch 261, cluster E8)` line sits at `docs/backlog.md:4230`.

That mapping is inferred from the release markers (E2, E5, E6, E7, E8 all carry batch 261 PARTIAL lines). I found no text that names the briefs themselves. BL-1175 (planning) has a different cluster label (C4b/C5), so I do not count it among the five.
