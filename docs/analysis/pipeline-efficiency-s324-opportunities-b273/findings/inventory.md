<!-- reply 2026-11-29T22:30:49.529Z -->

**Inventory reader — PART 1 of 3.** Part 2 holds the per-change rows for BL-1186, BL-1005, BL-1212, BL-846, BL-397, BL-508, BL-512, BL-819, BL-538, BL-541, BL-804, BL-716, BL-974 and BL-975. Part 3 holds the rows for BL-1175, BL-1166, BL-1030, BL-1167, BL-1168, BL-972, BL-1187, BL-1189 and BL-1190, the report-row crosswalk and the BL-971 to BL-1173 fixes. Ask for the next part.

## Summary
- Nearly everything the engine can ship is built. Every release from 0.1177.0 to 0.1281.0 reached graph by 2026-11-29T03:38Z. No change built in ai-dlc stayed unpulled, and nothing in these entries is newer than 0.1281.0.
- Two things stop that from meaning s324 saw the effect. First, several built changes arrived after the step they target had started or finished. Second, a few need a graph-side setting graph has not made.
- The largest case is the admission wall (lever 1, 4.3 h). It is built in 0.1189.0 (graph installed 2026-11-20T19:43Z). It is inert without `AI_DLC_SUITE_ADMISSION_PROBE`, and graph's `.claude/settings.json` does not set it. The variable appears in graph only in `settings-merge.sh:258,262` and `scripts/ai-dlc/suite-admission.sh:41`. The reconcile log calls it "operator's to add". A 2026-11-28T20:33Z snapshot line records an operator bypass of a memory refusal.
- The levers that are still not built or only partly built:
  - gate-3 scripts for checks 19, 5 and 22;
  - the carry-over "operator-scoped items only" change;
  - the requirements reshape (three of its items);
  - the stories-step stall fixes.
- Of the 98 releases from 0.1177.0 to 0.1281.0, 25 are pipeline-efficiency changes, 39 are consumer correctness fixes and 34 are ai-dlc-internal. Of 37 distinct pull targets, 17 carried at least one pipeline-efficiency release. The brief's "about 80" releases and "36 pulls" are 98 and 37 here.

## Population
- Report rows: s317-s322 has 13, and the b259 update has 12.
- Section 8 of the b261 report has 17 levers. Section 9b has 21 rows, split into individual changes. Section 9a has 9 decisions.
- The b261 tables at lines 209-253 hold 21 fixes.
- The 23 backlog entries split into about 190 work items. The hands' rows were consolidated by hand, so the counts below are approximate, not machine-derived.

## Counts by goal entry
Format: built / partly / not built / withdrawn.

| Entry | Built | Partly | Not built | Withdrawn |
|---|--:|--:|--:|--:|
| BL-1186 | 17 | 2 | 2 | 3 |
| BL-1005 | 4 | 0 | 0 | 0 |
| BL-1212 | 8 | 0 | 1 (upstream denial) | 0 |
| BL-846 | 2 | 0 | 0 | 1 |
| BL-397 | 7 | 0 | 0 | 1 |
| BL-508 | 2 (+1 built then removed) | 0 | 0 | 0 |
| BL-512 | 1 | 0 | 0 | 0 |
| BL-819 | ~20 | 2 | 1 | 3 |
| BL-538 | 7 | 0 | 1 (reading owed) | 1 |
| BL-541 | 7 | 0 | 2 | 0 |
| BL-804 | 2 | 0 | 1 | 0 |
| BL-716 | 6 | 0 | 1 (reading owed) | 1 |
| BL-974 | 4 | 0 | 1 (outcome clause 2) | 1 |
| BL-975 | 5 | 0 | 0 | 0 |
| BL-1175 (items 0-28) | 16 | 5 | 4 (items 1, 2, 5, 28) | 0; 4 more closed on a reading with no change (9, 10, 14, 16) |
| BL-1166 | 5 | 0 | 0 | 1 |
| BL-1030 | 3 | 0 | 0 | 0 |
| BL-1167 | 2 | 0 | 2 (a, b) | 0; 1 attributed only (c) |
| BL-1168 | 2 | 0 | 1 | 0 |
| BL-972 | 8 | 0 | 2 | 0 |
| BL-1187 | 8 | 1 (role files under 16 KiB) | 1 | 0 |
| BL-1189 | 12 | 0 | 0 | 0 |
| BL-1190 | 5 | 0 | 0 | 0 |

- None of the 23 entries is closed, except BL-975 (LANDED 0.1201.0).
- Almost every entry still owes its `Outcome measured:` line.
- BL-1189 items 8-11 and BL-1190 items 3-4 are "claim" rows: I presence-checked them but did not open every sub-clause.

## Built, but could not show an effect in s324
Install times are the earliest merged graph PR (UTC), from `installed.py`. I used `updates-all.txt`, the `ai-dlc-update` merges in `git log --all` of graph. Step spans are provisional until the `timeline` reader reports. All eight steps (carry-over, requirements, architecture, stories, implementation, sprint review, deploy-validate, retro) ran in s324 (`out.efQCR6/steps.csv`, rows for sprint 324).

**A. Built and carried before carry-over began (01:57Z 11-21). These could act on every step.**
- 0.1178.0 and 0.1181.0: installed 11-20T19:43Z. Contents: BL-716 route-file fixes, BL-972 pins, `--own-job`.
- 0.1188.0, 0.1189.0 and 0.1190.0 to 0.1192.0: installed 11-20T19:43Z to 11-20T22:12Z. Contents: admission wall (inert), gates 1 and 2 on one sha, subagent fixed context, update driver, planning scripts.
- 0.1194.0 (bundle B: standing-rulings record, retro and deploy-validate scripts, lead items): reconcile 11-21T00:58Z, self-update 0.1195.0 at 01:07Z.
- 0.1195.0: settings fill reached graph 11-21T01:07Z.

**B. Installed after the step they target had probably started or run.** Provisional until `timeline` reports.
- 0.1199.0 and 0.1200.0, installed 11-21T18:52Z:
  - gate 3 through the gate runner;
  - the held-label check;
  - SKILL.md a third smaller.
- 0.1205.0, installed 11-21T20:27Z: compaction re-read only the step section.
- 0.1216.0, 0.1218.0 and 0.1219.0, installed 11-21T20:27Z to 11-22T03:00Z: carry-over and planning review changes (BL-1175, BL-812). Carry-over began on 0.1195.0, so these missed its first pass.
- 0.1234.0, installed 11-23T15:33Z: role appendices.
- 0.1246.0, installed 11-26T01:31Z: no serial remediator for sibling checks.
- 0.1261.0, installed 11-27T01:43Z: adjudicator deal removed.
- 0.1268.0 and 0.1270.0, installed 11-27T04:23Z: every gate closes through the gate program.
- 0.1272.0 and 0.1273.0, installed 11-27T05:38Z.
- 0.1275.0 and 0.1276.0, installed 11-28T02:52Z: compaction backstop, STORY-BIND, round briefs skip the bound role file.
- 0.1278.0, 0.1279.0, 0.1280.0 and 0.1281.0, installed 11-29T03:38Z, about 18 h before s324 closed: gate-3 check 7 and 19m as script, whole-Read fixes, shard-close line.
  - The squash merge of s324 was 11-29T14:07Z. Of these, only the 0.1280.0 and 0.1281.0 gate-3 check-7 scripts had any chance to run on late stories. Do not score them "no effect".

**C. Pulled only as reconcile, with no self-update row.** `installed.py` shows 0.1261.0 and later with no self-update merge. The last self-update merge is 0.1260.0 (11-27T00:48Z). I infer that a self-update commit exists only when the update skill itself changed, so a reconcile-only pull would still ship scripts. I did not confirm this against the update skill.

## Preconditions not met on graph
- Admission probe unset (lever 1): BL-1186 items 1-3 are inert. Control: `"env"` is present in the same `settings.json`.
- Standing-rulings record (0.1194.0): the engine ships it empty. It fills only after operator proposals. Graph has 3 files with that name; I did not read their rows.
- Graph's Check 929 and its deploy-protocol rules still ask for sprint-PR and fix-PR merges. This is the 9a-5 "graph's seam".
- Graph's `overrides/team-roles__qa__bug-class-sweep.md:249` keeps the old background-wait text for BL-538 option C.
- BL-1186 item 13 is strict only where the validator carries `# HE_STRICT_TIER: 1`. Graph's own copy carries it at `scripts/ai-dlc/validate-handoff-evidence.sh:668`, so this is met.
- BL-847: `smoke-not-updated` is inert until graph authors `docs/smoke-surface.txt`.
- BL-1212 item 3: the context-mode denial itself is upstream and not built.

## Decided in the reports, with no work item and no code
Each was grepped in `docs/backlog.md`, `docs/backlog.archive.md` and `core/`. Controls: `BL-1175` returned 5 open hits, `bug-analysis-adversarial` 1, and the `zzqq9x` negative 0.
1. The two stories-step stalls (permanent-header refusal at the first beat, and a `tool_use`-without-result silent-shard rule). Section 6.5 (line 1151) and lever 11 name them. BL-1175 item 25 omits them. `silent-shard` has 0 open hits and 1 archive hit.
2. `bug-investigation`'s fixed adversarial output path that overwrites prior files, named a defect in 9b. It is still written at `bug-investigation.md:122`.
3. Gate-3 script arms for checks 22 and 5 (9b "22, 16, 5"). Only 16 and 2c shipped, and no entry records the drop. The 19, 10, 8, 4, 7, 3 rule table is closed out individually: 4 and 7 built, 8, 10 and 3 withdrawn by ruling, 19 judgment.
4. b259 row 9, `validate-mutation-red` slowdown: no entry. Pattern hits were 0, with `sprint-status.yaml` as a control (12 open hits, 36 archive hits).
5. Carry-over "operator-scoped items only" and "262 unscoped items stay in the backlog" (9b): 0 hits for `operator-scoped|unscoped` in `carry-over-evaluation.md`. The "live reads with the party round" and "sections 4-6 edits before fences" parts are unchecked.
6. s317-s322 row 12 (deploy-validate): never filed as such. It is now carried by BL-1189.
7. The five engine build briefs have no backlog definition. By inference from the batch 261 cluster markers they are BL-1186, BL-1189, BL-1190, BL-1187 and BL-1191.

## Still not built, ranked by the b261 section 8 upper bound
1. Admission wall (4.3 h): built but inert, a graph setting.
2. Gate-3 checks 19, 5 and 22 as scripts: not built. Lever 4 had 145 min, or 427 min once the wall is fixed.
3. The lead's own time (lever 2, up to 2.7 h): the extension checks as `lead` rows in `gate_run.py:371` are not built.
4. Requirements reshape (2.1 h): brief and impact-doc out of the reviewed subject, SPEC rendered once, NFR shard split.
5. Operator-wait lever (6): the record and proceed-on-recommendation are built. The push notification was not chosen. The contact-shape re-rule is operator-owned.
6. Stories lever 11 (stalls 88 min; strategy ids and self-check built).
7. Carry-over lever 12.
8. Architecture lever 14 (about 50 min): the trim refusal and step-label fix are not confirmed.
9. BL-1167(b) large-set bucket (2 runs, 3,438 s).
10. BL-1187 observations: rate-limit deaths ($24) and plain-pass gate-adjudicators ($40), NOTE only.

## Release classification, 0.1177.0 to 0.1281.0
The 98 releases were classified by hand from each subject. I did not read bodies.

| Class | Count | Examples |
|---|--:|---|
| Pipeline-efficiency (P) | 25 | 0.1178, 0.1181, 0.1188-0.1192, 0.1194, 0.1195, 0.1199, 0.1200, 0.1205, 0.1216, 0.1218, 0.1219, 0.1234, 0.1246, 0.1261, 0.1268, 0.1270, 0.1273, 0.1275, 0.1276, 0.1280, 0.1281 |
| Consumer correctness (C) | 39 | update-pull fixes, Read-cap fixes, hook and guard fixes |
| ai-dlc-internal (I) | 34 | fixtures, read sets, the pre-push gate, backlog checks |

Ambiguous calls: 0.1233.0 and 0.1229.0 carry BL-1212 pieces and are counted I and C. 0.1272.0 is counted C. 0.1279.0 is counted I, but it also changes a consumer validator.

Pull targets: 37 distinct (`pulls.py` over `updates-all.txt`).
- 8 of the 37 targets, 0.1177.0 to 0.1195.0, were installed on 11-20 before carry-over began.
- 17 of 37 carried at least one P release.
- 34 of 37 carried a P or C release.
- 3 carried neither: 0.1177.0, 0.1221.0 and 0.1259.0, each carrying one I release.

## Commands and scripts
All in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/inventory.A4HHzR/`:
- `updates-all.txt`: `git log --all` of graph, `ai-dlc-update` subjects since 11-20.
- `installed.py <version>`: first graph self-update and reconcile merge at or above a release.
- `releases.txt`: `git log --reverse origin/main` with the release-subject pattern.
- `pulls.py`, with output `pulls.out`: classification counts and pulls carrying P.
- `BRIEF-hands.md`: the brief given to five read-only hands. Their scratch scripts are `h5*.sh` and `h5*.out` here, plus `hand-bl/` and `hand972.xuAz/` beside this directory.
- Graph checks: `git grep` of `AI_DLC_SUITE_ADMISSION_PROBE` and `HE_STRICT_TIER` at graph `HEAD`.

I read no fixtures and ran no timing, gate or suite.

## Not measured, and whether it was available
- Exact s324 step spans: the `timeline` reader owns them, so every "before or after the step" line is provisional.
- Whether graph's operator populated its standing-rulings record: available, not read.
- Whether the BL-1187 role-file bytes reached the dispatch Reads in s324: available in transcripts, not read.
- The five hands' "claim" rows, noted above.
- The effect of any change: other readers cover it.

[PART 1 of 3 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:33:17.776Z -->

The Write of findings.md was DENIED by a hook ("Subagents should return findings as text"), so no file exists. Per your fallback, here are the four sections now. The per-change rows follow as two more messages (A: rows for BL-1186, BL-1005, BL-1212, BL-846/397/508/512, and the lead/remediator entries; B: rows for BL-1175, BL-1166, BL-1030, BL-1167, BL-1168, BL-972, BL-1187, BL-1189, BL-1190, plus the crosswalk). Scratch dir: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/inventory.A4HHzR/ (updates-all.txt, installed.py, releases.txt, pulls.py, pulls.out).

Install times are the earliest merged graph ai-dlc-update PR (UTC). RC = reconcile merge, SU = self-update merge. Carry-over began 11-21T01:57Z on 0.1195.0. Step spans are provisional until the `timeline` reader reports.

(1) BUILT BUT NOT EFFECTIVE IN s324
- 0.1189.0 admission wall (BL-1186 items 1-3, lever 1, 4.3 h): RC 11-20T19:43Z. INERT: graph's `.claude/settings.json` does not set `AI_DLC_SUITE_ADMISSION_PROBE`. It appears in graph only in `settings-merge.sh:258,262` and `suite-admission.sh:41`. The reconcile log calls it "operator's to add". A 11-28T20:33Z snapshot line shows an operator bypass of a memory refusal. Control: `"env"` is present in the same file.
- 0.1199.0 and 0.1200.0 (gate 3 through the gate runner, held-label check, SKILL.md a third smaller): RC 11-21T18:52Z, after carry-over began.
- 0.1205.0 (compaction re-reads only the step section): RC 11-21T20:27Z.
- 0.1216.0, 0.1218.0, 0.1219.0 (carry-over and planning review checks, BL-1175 and BL-812): 11-21T20:27Z to 11-22T03:00Z. Carry-over ran its first pass on 0.1195.0 and missed them.
- 0.1234.0 (role appendices, BL-1187 item 3): RC 11-23T15:33Z.
- 0.1246.0 (no serial remediator for sibling checks): RC 11-26T01:31Z.
- 0.1261.0 (adjudicator deal removed): RC 11-27T01:43Z.
- 0.1268.0 and 0.1270.0 (every gate closes through the gate program): RC 11-27T04:23Z.
- 0.1272.0 and 0.1273.0 (BL-1005 full shard map, BL-541 sealing notice): RC 11-27T05:38Z.
- 0.1275.0 and 0.1276.0 (compaction backstop, STORY-BIND, round briefs skip the bound role file): RC 11-28T02:52Z.
- 0.1278.0 to 0.1281.0 (gate-3 check 7 and 19m as script, whole-Read fixes, shard-close line): RC 11-29T03:38Z, about 18 h before close and 10 h before the squash merge. Only late stories could use them. Do not score these "no effect".
- Everything at or before 0.1195.0 (0.1178, 0.1181, 0.1188 to 0.1192, 0.1194, 0.1195) was installed before carry-over began and could act on all steps. 0.1194.0 landed 51 minutes before carry-over (SU 11-21T01:07Z).
- No release at or below 0.1281.0 stayed unpulled. Nothing is newer than 0.1281.0.
- Inference, not confirmed: `installed.py` shows no SU merge for 0.1261.0 and later (last SU is 0.1260.0, 11-27T00:48Z). I assume SU commits exist only when the update skill itself changed, so reconcile-only pulls still ship scripts.

(2) DECIDED IN 9b, NO BACKLOG ITEM, NO CODE
Controls: `BL-1175` 5 open hits; `bug-analysis-adversarial` 1; `zzqq9x` 0.
1. The two stories-step stalls (permanent-header refusal at first beat; silent-shard rule). BL-1175 item 25 omits them. `silent-shard` has 0 open hits and 1 archive hit.
2. bug-investigation's fixed adversarial output path overwrites prior files. Still written at `bug-investigation.md:122`.
3. Gate-3 script arms for checks 22 and 5. Only 16 and 2c shipped. 22 and 5 stay judgment with no recorded drop. Checks 8, 10 and 3 were withdrawn by operator ruling, so those are recorded.
4. b259 row 9, `validate-mutation-red` slowdown: 0 hits (control `sprint-status.yaml` 12 open, 36 archive).
5. Carry-over "operator-scoped items only", with the 262 unscoped items left in the backlog: 0 hits for `operator-scoped|unscoped` in `carry-over-evaluation.md`. The "live reads with the party round" and "sections 4-6 edits before fences" parts are unchecked.
6. s317-s322 row 12 (deploy-validate) was never filed as such. It is now carried by BL-1189.
7. The five engine build briefs have no backlog definition. By inference from the batch 261 cluster markers they are BL-1186, BL-1189, BL-1190, BL-1187 and BL-1191.

(3) STILL NOT BUILT, RANKED BY b261 SECTION 8 UPPER BOUND
1. Admission wall, 4.3 h: built but inert (a graph setting).
2. Gate-3 checks 19, 5 and 22 as scripts: not built. Lever 4 is 145 min, or 427 min with the wall fixed. Check 7 and 19m are built. Check 3, 8 and 10 are withdrawn.
3. The lead's own time (lever 2, up to 2.7 h): extension checks as `lead` rows (`gate_run.py:371`) are not built.
4. Requirements reshape, 2.1 h: brief and impact doc out of the reviewed subject, SPEC rendered once, and NFR shard split are not shown by program. The `--precheck` pieces are built.
5. Operator-wait lever 6 (380 + 83 min): the standing-rulings record and proceed-on-recommendation are built. The contact-shape re-rule is owed by the operator.
6. Stories lever 11 (stalls 88 min).
7. Carry-over lever 12: operator-scoped only. The pass-1 merge is undecided.
8. Architecture lever 14, about 50 min: trim refusal and step-label fix unconfirmed.
9. BL-1167(b) large-set bucket (2 runs, 3,438 s).
10. BL-1187 observations: rate-limit deaths ($24) and plain-pass gate-adjudicators ($40) are NOTE only.
Plus owed `Outcome measured:` lines on almost every entry.

(4) CONSUMER-SIDE PRECONDITIONS NOT MET ON GRAPH
- `AI_DLC_SUITE_ADMISSION_PROBE` is unset, so BL-1186 items 1-3 are inert.
- The standing-rulings record (0.1194.0) ships empty and fills only after operator proposals. Graph has 3 files of that name; rows not read.
- Graph's Check 929 and its deploy-protocol rules still ask for sprint-PR and fix-PR merges (the 9a-5 seam).
- Graph's `overrides/team-roles__qa__bug-class-sweep.md:249` keeps the old background-wait text, so BL-538 option C does not reach that override.
- BL-847 `smoke-not-updated` is inert until graph authors `docs/smoke-surface.txt`.
- BL-1212 item 3: the context-mode denial is upstream.
- Met: BL-1186 item 13 strict mode needs `# HE_STRICT_TIER: 1`. Graph's copy carries it at `scripts/ai-dlc/validate-handoff-evidence.sh:668`.

CLASS COUNTS, 98 releases 0.1177.0 to 0.1281.0: 25 pipeline-efficiency, 39 consumer correctness, 34 ai-dlc-internal. There are 37 distinct pull targets. 17 carried at least one pipeline-efficiency release; 34 carried one or more of the P or C classes; 3 carried neither (0.1177.0, 0.1221.0, 0.1259.0). 8 targets (0.1177 to 0.1195) were pulled on 11-20 before carry-over. The full per-pull table is in `pulls.out`.

<!-- message to team-lead 2026-11-29T22:33:45.051Z -->

ROWS A. All code lines were opened at origin/main 70c7de7bb. "<=0.1174" means the release was already on graph at s324 start. Times are UTC.

BL-1186 (open; PARTIAL records 0.1189, 0.1199, 0.1270, 0.1276, 0.1280, 0.1281). All rows built unless stated.
- Item 1, capacity check before wave 1: 0.1189.0 08d9c6b3d, `steps/implementation.md:130`. RC 11-20T19:43 #1345. Needs the probe, which is unset.
- Item 2, single-flight suite queue: `scripts/suite-admission.sh:13,19-20,35` (exit 75), `dev.md:156`, `qa.md:33`. Same install, same precondition.
- Item 3, escalate after bounded refusals: `suite-admission.sh:20,97,114` (exit 76). Same.
- Item 4, wave plan by content dependency: `_dispatch-protocol.md:36,220,230`. RC #1345.
- Item 5, held-label source: PARTLY. 0.1199.0 511023dc3, `label-source-check.sh`, `carry-over-evaluation.md:138`, `implementation.md:747`. RC 11-21T18:52. Not built: labels outside Status lines and the standing-rulings lookup.
- Item 6, gates 1+2 on one sha: `implementation.md:503,516,529`. RC #1345.
- Item 7, checks 16 and 2c as script: `enforcement-map.yaml:165,238,285`, `implementation-g3.arms:14,29`. SU #1348 (11-20T21:01).
- Item 7a, check 4 and `gate-run.sh arms`: 0.1199.0, `implementation-g3.arms:16`.
- Checks 8, 10 and 3: WITHDRAWN by operator ruling (0.1199.0 and 0.1280.0).
- Check 7 as script: 0.1280.0 3cd05bf88, `validate-gate3-tables.sh:200`. Fix-forward 0.1281.0 3adf6453e, `:200-202,229,295`. RC 11-29T03:38 #1395.
- Check 19m as script: 0.1280.0, `validate-gate3-tables.sh:2-12`.
- Checks 19, 5 and 22 as scripts: NOT BUILT (`implementation-g3.arms` rows judgment; control: 16 is script).
- `.arms` for gates 1 and 2: WITHDRAWN 0.1270.0 786978878.
- Bug-investigation gate closes via `gate-run.sh`: 0.1270.0, RC 11-27T04:23.
- Items 8 to 12: `dispatch-story.sh:16`, `dev.md:350`, `dev.md:341`, `story-transition.sh:2`, dead sections cut. All 0.1189.0.
- Item 13, records-only refusal: PARTLY. `validate-handoff-evidence.sh:276,668,676`. Strict only with the marker, which graph carries.
- Item 14, `.plan.<N>`: 0.1276.0 821023247, `gate-transition.sh:62,135,334-336`. RC 11-28T02:52.

BL-1005 (open):
- `--derived-map` full map: 0.1272.0 ef99eb33d, `merge-adversarial-shards.sh:223,588,3064`, RC 11-27T05:38.
- Prose: `adversary-later-pass.md:26`, `_gate-procedures.md:770,798`.
- `artifact_sha` pair rule: 0.1276.0, `gen-round-briefs.sh:170`.
- Fixture arms DVa/DVb/DVc: built.
- Document and subject mode narrowing: kept by design.
- Owed: Outcome line. s324 p3 ran before the fix reached graph.

BL-1212 (open):
- Item 1, four instruction sites: 0.1229.0 8ef9b6eb4, `gen-round-briefs.sh:113-114`, `render-agent-definitions.sh:254`, `ai-dlc-continue.sh:2142,2151`. SU 11-25T12:23.
- Item 2, `--open` for escalations: 0.1233.0, `validate-escalation-status-vocabulary.sh:46-72`.
- Item 3, read-intent guard: 0.1241.0, `ai-dlc-recover-gate.sh:260-268`, `ai-dlc-handoff-entry.sh:122-181`. RC 11-25T14:03.
- Item 3, the denial itself: NOT BUILT (upstream).
- Item 4, digest and SKILL.md bounded Reads: 0.1257.0 and 0.1260.0, `ai-dlc-recover.sh:381,391`, `SKILL.md:30,52,87`. RC 11-26T15:29, SU 11-27T00:48.
- Item 5, hint cap 16384 B: 0.1241.0, `ai-dlc-handoff-entry.sh:181`.
- Item 6, `rule-23.md:48`: 0.1243.0.
- Item 7, raw-path exclusion: 0.1243.0, `ai-dlc-protected-set.sh:16,109`.
- Item 4 remainder, 26 whole-Read sites: 0.1278.0 2e14947e1, RC 11-29T03:38. Leftovers by intent: `gate-validation.md:830,842`, `ai-dlc-recover.sh:390`, `ai-dlc-recover-gate.sh:6`.

BL-846, BL-397, BL-508, BL-512 (all PARTIAL, on graph before s324 unless stated):
- BL-846: QA class sweep, `qa.md:432-438,467`, `appendix/qa-shard.md:29`. Dev brief carries `Instances:`, `implementation.md:273`. Fixture arm WITHDRAWN.
- BL-397:
  - Evidence headings: `stories-test-strategy.md:326-346`.
  - Dev handoff evidence: `dev.md:265,271`.
  - QA REJECT: WITHDRAWN 0.1199.0.
  - Arm (r): 0.1134.0, `validate-handoff-evidence.sh:566,2061`.
  - `full-collection-filtered`: 0.1129.0, `:499,1301`.
  - Working-directory arm: 0.1136.0, `:512`.
- BL-508:
  - Serial remediator for sibling checks: built 0.786.0, REMOVED 0.1246.0 8cc2830da. `SERIAL-REQUIRED` has 0 hits; control `ESCALATED-COUNT` has 9. RC 11-26T01:31.
  - New dispatch rule: `_gate-procedures.md:1160`.
  - Crashed worklist routes serial: 0.1254.0, `join-remediator-shards.sh:967,2684,2742`.
- BL-512: dispatch guard Check 22 waiver, 0.784.0 d48807246, `ai-dlc-dispatch-guard.sh:156-162`. Newer entries are records only.
- Owed on all four: Outcome line.

BL-538:
- Prose, lead takes no turn for a covered notification: 0.794.0, <=0.1174.
- Hook blocking a hand-back while a beat is armed: WITHDRAWN (0.879.0 added, 0.928.0 retired; `ai-dlc-hookwake.sh` absent).
- Round-dispatcher: 0.1000.0, `_dispatch-protocol.md:252`, `rule-28.md:14`.
- Per-seat spawns and `mark_file`: `ai-dlc-dispatch-guard.sh:1842`.
- Option A, dispatcher-run repair: 0.1155.0 375e2e177, `join-remediator-shards.sh:2783,2850`.
- Option B, adversarial pass: 0.1163.0, `rule-28.md:198`.
- Option C, foreground wait for own jobs: `dev.md:406`, `qa.md:419`, `code-reviewer.md:526`, `protected-path-editor.md:121`, `ai-dlc-foreground-budget.sh:440`. Graph's QA override keeps old text.
- `--own-job`: 0.1181.0 3147ee648, `wait-for-deliverable.sh:239,3132`. RC 11-20T19:43, SU 21:01.
- Per-wake idle reading: NOT BUILT, owed. No sprint has run >=0.1181.

BL-541:
- Prose `repair-complete: serial`: 0.794.0, `remediator.md:155`.
- `--complete-repair --dispatch`: 0.796.0 and 0.815.0, `wait-for-deliverable.sh:23`.
- Lease race: 0.828.0, `ai-dlc-continue.sh:170`.
- `live_extend`: `wait-for-deliverable.sh:2128,2146`. The carrier release is uncertain.
- WARN arms: 0.1273.0 4fd882fa9, `:1923,2245`. RC 11-27T05:38.
- `mark_file` containing `<`: 0.1276.0, `ai-dlc-dispatch-guard.sh:1842`.
- Shard-close line: 0.1278.0, `render-brief.sh:2`. RC 11-29T03:38.
- Producer WARN: NOT BUILT (measured false-positive set).
- Guard WARN at dispatch, outcome reading, two unsealed s324 records: NOT BUILT, owed.

BL-804:
- Replay before join: 0.949.0, `wait-for-deliverable.sh:702`, `remediator.md:125-127`.
- Join verifier for stated replay count: NOT BUILT, decided against.
- Re-key refusal count: 0.1246.0 (record only).

BL-716:
- Parallel lanes: 0.913.0, `join-remediator-shards.sh:981,261`.
- `ADJUDICATE` deal: built 0.1058.0, REMOVED 0.1261.0 f7b952d0d. RC 11-27T01:43.
- `PLAN-FILE`: 0.1133.0, `:988`.
- Partition, `CROSS-COUNT`, `CROSS-OPEN`: 0.1173.0 cd008b9a5, `:991,1000`.
- Route-file D1 and D3: 0.1178.0, `:2502`.
- One writer per file and section lanes: 0.1192.0, `:256`.
- "Measured:" narrative removed: 0.1205.0.
- Width-1 tail outcome: NOT BUILT, owed (needs a sprint on >=0.1261).

BL-974:
- Seal runs the join check: 0.1057.0, `wait-for-deliverable.sh:649,700`.
- Seat checks: 0.1068.0, `join-remediator-shards.sh:66`.
- Block-less shard refusal: 0.1108.0, `merge-adversarial-shards.sh:947`.
- `part_fields`: 0.1199.0, `:52`. RC 11-21T18:52.
- Batch-name grammar: WITHDRAWN (built 0.1161.0, removed 0.1261.0).
- Outcome clause 2: owed.

BL-975 (closed, LANDED 0.1201.0):
- `DISPATCH FAILED`: 0.1056.0, `wait-for-deliverable.sh:273,298`.
- Round-dispatcher coverage: 0.1133.0, `:1807`.
- `scan.sh`: analysis only.
- `REVIEW SEAT HUNG`: 0.1192.0, `:2682`.

BL-819:
- Items 1 to 3, lead time by class: PARTLY. 0.1026.0, `extract.py:315,41`. The closing sprint is owed.
- Beat `--status`, one-call snapshot, edit deny: 0.947.0 and 0.952.0, `_gate-procedures.md:213,23`, `ai-dlc-snapshot-edit-deny.sh:5`.
- `Deliverable:` guard: 0.1052.0, `ai-dlc-dispatch-guard.sh:1848`.
- Items 4, 5, 7 to 11, 13 to 15, 17 (sidecar, `render-brief.sh`, `show-cites.sh`, gate runner, resume pre-flight, advisor at start, continue hook): 0.1194.0 809921d2b, `gate-run.sh:2`, `gate_run.py:371`, `resume-preflight.sh:2`, `SKILL.md:452`, `ai-dlc-continue.sh:2033`, `ai-dlc-recover.sh:449`. RC 11-21T00:58, SU 01:07. Items 11, 12, 14, 15 and 20 are claim rows.
- Item 6, split `gate-validation.md`: WITHDRAWN.
- Item 18, post-compaction advisor: WITHDRAWN as a change.
- Item 19, SKILL.md to ~8 KB: PARTLY then WITHDRAWN. SKILL.md is 39,073 B.
- Item 21, `sub_step`: 0.1199.0, `snapshot-update.sh:85`.
- Item 22, rule bodies out: 0.1200.0 34d544aa6, `SKILL.md:119`.
- Item 16, recover hook ranges: 0.1205.0, `ai-dlc-recover.sh:42`.
- Gates close via the gate program: 0.1243.0 and 0.1270.0, `gates/bug-investigation.arms`. Gates 1 and 2 conversion WITHDRAWN.
- Item 23: 0.1275.0 d880ebf4a, `ai-dlc-recover.sh:477`. RC 11-28T02:52.
- Extension checks as `lead` rows: NOT BUILT.

<!-- message to team-lead 2026-11-29T22:34:11.756Z -->

ROWS B. Format: change, item, status, release and code, first graph install.

BL-1175 (planning, open):
- Item 0, class table: BUILT (reading), 0.1169.0.
- Items 1 and 2: NOT BUILT. Item 1 closed on reading (`rule-bodies/rule-8.md:15` still sprint-wide). Item 2 closed on its own condition, operator 2026-11-20.
- Item 3, one readiness run: PARTLY. `intent=readiness` kept (`stories-test-strategy.md:33,587`). `intent=sprint-planning` is gone. "§3 only if §1 failed" not built. Saving 0 h. 0.1169.0. SU/RC 0.1177 (11-20T15:48 and 16:17).
- Item 4, trace run removed: BUILT, 0.1169.0, `gate-validation.md:2955,3031`.
- Item 5: NOT BUILT, closed on reading (BL-911 owns it).
- Item 6, quote join: BUILT, 0.1174.0, `merge-adversarial-shards.sh:1471,1511`, `validate-adversarial-convergence.sh:414`, `adversary.md:105`.
- Item 7: BUILT, 0.1181.0, `receipt-bl814.sh:141`. RC 11-20T19:43, SU 21:01.
- Item 8, 25% ceiling and rename pairing: BUILT, 0.1199.0 and 0.1216.0. RC 11-21T18:52.
- Items 9, 10, 14, 16: closed on reading, no change.
- Items 11 to 13, 17 to 20: BUILT, 0.1181.0.
  - 11: `content-seal.sh:103`, `validate-adversarial-convergence.sh:798`.
  - 12: `merge-adversarial-shards.sh:3077`.
  - 13: `:1981,810`.
  - 17: `stories-test-strategy.md:576`, `bug-investigation.md:264`.
  - 19: `validate-spec-join.sh:1078,150`.
  - 20: `_gate-procedures.md:1025`.
- Item 15, merge starts per series: PARTLY. `--batch` `:1995`, `ac_inproc` `validate-adversarial-convergence.sh:743`. 0.1216, 0.1266, 0.1279. The last is RC 11-29T03:38 only.
- Item 21: BUILT, `validate-adversarial-convergence.sh:4152,4170`, 0.1199 and 0.1216.
- Item 22, fence and record scripts: BUILT, 0.1192.0, `architecture-close.sh`, `requirements-bookkeeping.sh`. RC 11-20T22:12, SU 23:07.
- Item 23, requirements reshaped: PARTLY. `--precheck` QUOTE/ATTRIB at `requirements-bookkeeping.sh:11-13`. Brief and impact doc out of the reviewed subject, SPEC rendered once, and NFR shard split are not shown by program.
- Item 24, carry-over reshaped: PARTLY. `carry-over-evaluation.md:224`, `--check-keys` `merge-adversarial-shards.sh:1938`. No marker for the operator-scoped analyst (0 hits).
- Item 25, stories scripts: BUILT, 0.1192 to 0.1216, `strategy-rows.sh`, `strategy-self-check.sh:17`.
- Item 26, architecture scripts: PARTLY. Trim refusal and step-label fix unconfirmed.
- Item 27: BUILT, `join-remediator-shards.sh:2314-2327`, `era-token.sh:16`.
- Item 28: NOT BUILT (decision).
- P1J follow-on: BUILT, `validate-adversarial-convergence.sh:4885`. 0.1219 (SU 11-22T03:00), 0.1229 (SU 11-25T12:23), 0.1246 (SU 11-26T02:24).
- The BL-1175 entry cites s323 reconcile commits cc040a2cb and e670e71ec as carrying 0.1174.0. They are not in `installed.py`'s merge list, so for releases at or below 0.1174 the entry's dates are better evidence.

BL-1166:
- Pre-reviewer mechanism: BUILT, 0.1168.0, `pre-reviewer.md`, `dev.md:254`, `implementation.md:241`, `settings.json.template:68-72`. SU/RC 0.1177.
- Write tools denied and invariant I22: BUILT, 0.1199.0, `validate-enforcement-map.sh:5200-5206`.
- Capture-commit check (item 3): WITHDRAWN.
- Refuse a capture with missing head, placeholder or empty section (item 4): BUILT, 0.1189.0, `validate-handoff-evidence.sh:668,680,1644,1661,2062`.
- Prior role-key values replaced on a pull (item 5): BUILT, 0.1198.0, `settings-merge.sh:41-74`. SU 11-21T13:04.
- Outcome line: OWED.

BL-1030:
- Gate 1 after a gate-3 rework: BUILT, 0.1137.0, `gate-transition.sh:348`.
- Gate 2: BUILT, 0.1168.0, `:384`, `partition-review-diff.sh:78`, `implementation.md:546`.
- `prior_file`: BUILT, `:189,196`.
- Outcome line: OWED.

BL-1167:
- Concurrent consumer pre-push: BUILT, 0.1170.0, `core/git-hooks/pre-push:71-304,276,301`.
- Key the three keyable steps (a): NOT BUILT, closed on measurement.
- Large-set bucket (b): NOT BUILT, no work item.
- Update pushes (c): attributed only.
- `layer entries` memo (d): BUILT, 0.1263.0, `validate-layer-entries.sh:340-362`. RC 11-27T01:43.

BL-1168:
- spawn-ledger: BUILT, 0.1168.0, `validate-spawn-ledger.sh:1381,1434`.
- Dead `probe_effort`: BUILT, 0.1178.0 (0 hits, control `pin_key` 9).
- `wait-for-deliverable.sh` split: NOT BUILT (97.5% is waiting).
- Outcome: OWED.

BL-972:
- Dispatch-then-ask: BUILT, 0.1092.0 62a88119c, `rule-bodies/rule-11.md:201`.
- Proceed on recommendation: BUILT, 0.1171.0 17e4714d4, `rule-11.md:94,151`. SU/RC 0.1177.
- `absentw` pin: BUILT, 0.1178.0, `process-rule-pins/run.sh:622`.
- Outside-list catch-all pin: BUILT as a pin (`:623`). I could not match the sentence in `rule-11.md`.
- Standing-rulings record and hook: BUILT, 0.1194.0, `standing-rulings.sh`, `schemas/operator-standing-rulings.json`, `hooks/ai-dlc-standing-rulings.sh:14`. RC 11-21T00:58, SU 01:07. It ships empty.
- DECISION PENDING block: BUILT, `ai-dlc-continue.sh:1795`, `ai-dlc-pause.sh:282`.
- Premise locator: BUILT, `rule-11.md:183-184`.
- Fix-forward push and merge are not asks: BUILT, `deploy-validate.md:629`. Graph's Check 929 still asks.
- Item 5, zero tagged entries: NOT BUILT (reader rule).
- Contact-shape re-rule: NOT BUILT (operator).
- Outcome: OWED.

BL-1187:
- `omitClaudeMd` (item 1) and `disallowedTools` (item 2): BUILT, 0.1188.0 2e5aa34a9, `render-agent-definitions.sh:39,187`. RC 11-20T19:43, SU 21:01.
- Role files under 16 KiB (item 3): PARTLY. qa 38,206, adversary 34,321, code-reviewer 34,188, dev 30,665 and remediator 26,776 are still over. 0.1268 found the target saves nothing on graph's bound mix.
- No role-file Read on bound dispatches: BUILT, 0.1276.0, `render-agent-definitions.sh:83`, `gen-round-briefs.sh:27`, `ai-dlc-dispatch-guard.sh:216,438`. RC 11-28T02:52.
- 0.1278 follow-ups: BUILT (claim).
- Role contract in the agent definition (item 4): BUILT, 0.1190.0, `render-agent-definitions.sh:205,210`, `ai-dlc-rules-floor.sh:67,77`.
- Operations protocol out of CLAUDE.md (item 5): BUILT, `CLAUDE.md.template:37,48`, `deploy-protocol.md.template`.
- Analyst reads the protocol: BUILT, `analyst.md:129`.
- Settings fills on any pull (item 6): BUILT, 0.1195.0 966a7cc92, `apply.sh:1442`, `settings-merge.sh:206`. SU 11-21T01:07.
- Item 7: presence reading only.
- Observations ($24 and $40): NOT BUILT, NOTE only.

BL-1189 (all 12 items in 0.1194.0 809921d2b; RC 11-21T00:58, SU 01:07):
- 1: `sprint-integration-check.sh`, `implementation.md:745`, `sprint-review.md:63`.
- 2: `sprint-review.md:101-102`.
- 3: `sprint-review-seats.sh`, `sprint-review.md:141-144`.
- 4: `check-sprint-review-verdicts.sh`.
- 5: `escalations.md:22,67`.
- 6: `sprint-review-next.md` cut (0.1229.0 4b21fe631; file absent; control 7 sprint-review files).
- 7: `deploy-validate-run.sh:13-17`.
- 8 to 11: claim rows. `deploy-validate.md:432,629`, `retro-gate.sh`, `gates/retro.arms:25-29`, `retro.md:86,960,969`, `retro-open.sh`, `retro-close.sh`.
- 12: `gate_run.py`, `gate-run.sh`.
- Remaining: the 914/915/929 counts (consumer-owned) and the Outcome line.

BL-1190 (all 5 items in 0.1191.0 3467249ed; SU 11-20T21:01, RC 21:18):
- One driver: `reconcile/pull.sh` (gate, apply, finish, dry-run).
- Ask only on conflict: `reconcile/ask-families.tsv`, `pull.sh:909`.
- Dry run becomes the PR body: claim (my control grep errored).
- Script replaces classify agents: claim, `preclassify.sh`.
- SKILL.md untangle: 144,068 B today.

CROSSWALK s317-s322 rows (rows 1 to 13):
1. Adversary seat, BL-971: BUILT, 0.1048.0 edcfbe242, `settings.json.template:9-11`.
2. Operator questions, BL-972/841/1175 item 2: PARTLY. The declare-and-batch half was withdrawn (11 min).
3. Lead bookkeeping, BL-912/913/819: PARTLY.
4. Serial repair tail, BL-716: PARTLY.
5. Join refusal, BL-974: PARTLY.
6. Dead agent, BL-975: BUILT.
7. Shard dir, BL-976: BUILT, 0.1055.0, `ai-dlc-dispatch-guard.sh:1477-1481`.
8. Gate-1 rework, BL-1166: BUILT.
9. `validate-mutation-red`: NOT BUILT, no entry.
10. Spawn-ledger, BL-1168: BUILT.
11. Push, BL-1167: PARTLY.
12. Deploy-validate: not filed then, now BL-1189.
13. Lead compaction, BL-819: PARTLY (worse in s323).

CROSSWALK b259 rows 1 to 12:
1. BL-819/912: PARTLY (`_gate-procedures.md:23`).
2. BL-972: PARTLY.
3. Adversary half BUILT; BL-716 PARTLY.
4. BL-1166: BUILT.
5 and 6. BL-1171 superseded by BL-1175 item 2: WITHDRAWN.
7. BL-1169/BL-1175 item 3: PARTLY.
8. BL-1170/BL-1175 item 4: BUILT as removal.
9. BL-1167.
10. BL-1168.
11. BL-1173: BUILT. 0.1169.0 step 7z, blocking check 0.1217.0 0d0be5471, `validate-bmad-invocations.sh`, `pull.sh:96,1304-1325`. RC 11-21T20:27, SU 11-22T03:00.
12. BL-812: records only.

b261 lines 209-253 fixes (all pre-0.1174, on graph at start unless noted):
- BL-971: BUILT.
- BL-838: BUILT, 0.968.0 909249c28, `settings.json.template:37-39`.
- BL-514: BUILT, 0.782.0, `ai-dlc-foreground-budget.sh`.
- BL-976: BUILT.
- BL-1168: BUILT.
- BL-810: BUILT, 0.1205.0 close, `carry-over-evaluation.md:207-208`.
- BL-515: BUILT, 0.784.0, `ai-dlc-dispatch-guard.sh:144,1070,261`.
- BL-695: BUILT in part. The detector `audit-party-wave-barrier.sh` was DELETED in 0.1146.0.
- BL-912: BUILT, 0.1163.0, LANDED 0.1221.0.
- BL-911: BUILT, LANDED 0.1229.0.
- BL-507: BUILT, 0.1063.0.
- BL-808: BUILT, 0.1108.0.
- BL-809: PARTLY, 0.1134.0. Item 3 open.
- BL-841: PARTLY, LANDED 0.1218.0 with claim 2 dropped.
- BL-550: BUILT, 0.1135.0, LANDED 0.1254.0.
- BL-398: BUILT, LANDED 0.1218.0.
- BL-913: BUILT, 0.1108.0, `gate-transition.sh`.
- BL-811: BUILT, 0.1071.0.
- BL-1173: BUILT.
- BL-843: BUILT, closed 0.1205.0.
- BL-847: PARTLY. `smoke-not-updated` is inert until graph authors `docs/smoke-surface.txt`.

NOT READ: fixture bodies and runs; claim rows as marked; whether graph's standing-rulings record has rows; exact s324 step spans (timeline reader).

<!-- reply 2026-11-29T22:34:18.782Z -->

I could not write `findings.md`: a hook denied the Write ("Subagents should return findings as text"). So there is no file and no `wc -c`. I sent everything to you as three messages instead.

1. The four sections you asked for: built but not effective in s324, decided in 9b and dropped, still not built, and consumer preconditions graph has not met. This message also has the release class counts.
2. Rows A: the per-change rows for BL-1186, BL-1005, BL-1212, BL-846, BL-397, BL-508, BL-512, BL-819, BL-538, BL-541, BL-804, BL-716, BL-974 and BL-975.
3. Rows B: the per-change rows for BL-1175, BL-1166, BL-1030, BL-1167, BL-1168, BL-972, BL-1187, BL-1189 and BL-1190, the crosswalk of the s317-s322 and b259 report rows, and the fixes in the b261 tables at lines 209-253.

- **Not read:** exact s324 step spans (the `timeline` reader owns them, so "arrived after the step ran" is provisional), fixture bodies and runs, and graph's standing-rulings rows. Entries marked "claim" in the rows were checked for presence only.
- **Unconfirmed:** I assumed reconcile-only pulls (0.1261.0 and later) still ship scripts, because the last self-update merge on graph is 0.1260.0. I did not check this against the update skill.
- **Counts:** the per-entry counts are hand-consolidated from five read-only helper agents' tables, so treat them as approximate. I spot-checked the admission-probe and strict-tier findings against graph myself.

Scripts and outputs are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/inventory.A4HHzR/`:
- `updates-all.txt`: graph's `ai-dlc-update` commits since 11-20.
- `installed.py`: first graph merge at or above a given release.
- `releases.txt`: release commits on `origin/main`.
- `pulls.py` and `pulls.out`: releases carried per pull, by class.
- `BRIEF-hands.md`: the brief given to the five read-only helper agents.
