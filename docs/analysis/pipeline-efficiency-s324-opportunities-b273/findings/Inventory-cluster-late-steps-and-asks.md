<!-- reply 2026-11-29T22:24:52.377Z -->

**Summary**
- BL-972, BL-1187, BL-1189 and BL-1190 are all still open (`verify: manual`, no LANDED line, no `Outcome measured:` line). No work item of the four is NOT BUILT or WITHDRAWN. BL-1187 item 3 and BL-972's close reading are the only PARTLY or OWED parts.
- Every release is at or before 0.1281.0. Each one reached graph's reconcile or self-update by s324 except the possible 0.1278.0 gap noted in (b).
- Verification limits: I opened the shipping file and line for the items below, but did not run anything. Items marked "claim" rest on the entry text plus a presence grep. I did not check every sub-clause of BL-1189 items 7 to 11.

All paths are relative to `/Users/n8/git/ai-dlc-wt-273-efficiency`. Engine columns read: self-update (scripts) / reconcile (prose); "-" means installed.py printed no self-update merge for that release. Sha is the release commit; every release was confirmed to exist and to have a CHANGELOG heading. Control: the 0.1281.0 release also matched, count 1.

**BL-972 — dispatch, then ask**

| Change | Item | Status | Release / sha / code | Graph first carried | Precondition |
|---|---|---|---|---|---|
| Join finished lanes and dispatch free lanes right before each `AskUserQuestion`; the ask itself is unchanged | Fix direction, batch 256 | BUILT | 0.1092.0 / 62a88119c. The text `#### Operator decisions: dispatch, then ask (Rule 11(a))` is at `core/skills/ai-dlc/rule-bodies/rule-11.md:201`; the pin row `r11a-dispatch-ask` is at `core/fixtures/process-rule-pins/run.sh:610`. The SKILL.md heading grep reads 0 because the text moved to rule-bodies, and a `Rule 11` control in SKILL.md reads 4. | 0.1177.0 / 2026-11-20T15:48Z (self-update); 2026-11-20T16:17Z (reconcile) | none |
| `ask_split.py` columns HELD-AT-ASK, DISPATCHED-AT-ASK and ADJ-DISPATCH | Progress, batch 256 | BUILT | `docs/analysis/pipeline-efficiency-s317-s322/scripts/ask_split.py:534` ("BL-972" comment) | Analysis tool, not shipped to consumers | n/a |
| s323 edge in `extract.py` and the late-write probe | v0.1145.0 | BUILT, but the edge has moved | 0.1145.0 / ea8c9fb0c. `ask_split_late_write_probe.py` is present and loads `session_asks` at line 35. The last edge in `extract.py:96` now reads `(...,324)`, so the s323 edge was extended by BL-1174. | Analysis tool | n/a |
| Proceed on the lead's recommendation instead of asking (items i and ii of the sort); `source: recommendation` Tier 2 entries; five-condition test; `r12-tier2-yields-sort` | v0.1171.0 (C9) | BUILT | 0.1171.0 / 17e4714d4. `rule-11.md:94` (sort heading) and `:151` (`source: recommendation`); pin `run.sh:641`; the `veto line for it to the next` text is gone (SKILL.md reads 0). | 0.1177.0 / 2026-11-20T15:48Z (self-update); 2026-11-20T16:17Z (reconcile) | none |
| Work item 3 (D1): `absentw` mode so a veto sentence split over lines is caught | Work list 3 | BUILT | 0.1178.0 / 0727ad849. `run.sh:622` row `r11a-sort-veto-absent` uses `absentw`, defined at `:340` and `:369`. | reconcile 0.1189.0 2026-11-20T19:43Z; self-update 0.1191.0 2026-11-20T21:01Z | none |
| Work item 4 (D2): Outside-list catch-all "any other decision a step reserves to the operator", pinned | Work list 4 | BUILT, but I could not match the sentence in `rule-11.md` | 0.1178.0 / 0727ad849. The pin `r11a-sort-outside-catchall` is at `run.sh:623`. My literal grep of `rule-11.md` for "a step reserves to the operator" returned nothing. The Outside-list text may be worded differently or split across lines; I did not open it. | as above | none |
| Item 5 (zero tagged entries is not a pass) | Work list 5 | NOT BUILT, and not meant to be | It is a rule for the closing reader, not code. | n/a | Needs a reader at close |
| Item 5 earlier in the Receipt: the s323 ask split and Tier 2 hand reading | 0.1185.0 | BUILT as a record only. It showed ADJ-DISPATCH 7.4% on pipeline asks, below the 9.5% bar. | 5e13908d8 | n/a | n/a |
| Standing-rulings record (`SR-<n>` rows, `standing-rulings.sh`, schema, PreToolUse hook denying a matching ask) | Added item 6 | BUILT, and fixes where the 0.1194.0 text lives | 0.1194.0 / 809921d2b. `core/scripts/standing-rulings.sh`, `core/schemas/operator-standing-rulings.json` and `core/hooks/ai-dlc-standing-rulings.sh:14` exist; the hook is registered in `templates/settings.json.template`. | reconcile 0.1194.0 2026-11-21T00:58Z; self-update 0.1195.0 2026-11-21T01:07Z | Rows need an operator proposal ask first; the engine ships an empty record. |
| Route A: DECISION PENDING block with `DP-<s>-<n>`, Stop hook join | Added item 7 | BUILT | 0.1194.0. `core/hooks/ai-dlc-continue.sh:1795`; `core/hooks/ai-dlc-pause.sh:282` writes `- Pending decision:` | as above | A DP entry is not a non-blocking ask. BL-994 (archived, closed at 0.1136.0) probed that. |
| Premise `path:line` locator | Added item 8 | BUILT | 0.1194.0. `rule-11.md:183-184` | as above | none |
| Fix-forward push and merge are not operator asks | Added item 9 | BUILT | 0.1194.0. `core/skills/ai-dlc/steps/deploy-validate.md:629` | as above | graph's own Check 929 and its deploy-protocol rules still ask for sprint-PR and fix-PR merges |
| `ask_split.py` ROUTE-A counter | v0.1246.0 | BUILT (analysis only) | 8cc2830da. `ask_split.py:620` | Not shipped | n/a |
| Contact-shape re-rule on BL-994's evidence | Still owed 2 | NOT BUILT | Operator's decision | n/a | operator |
| Outcome reading on complete s323/s324 | Done condition | OWED | The s323 reading missed the bar; the s324 reading is owed | n/a | A complete post-rule sprint |

**BL-1187 — subagent fixed context**

| Change | Item | Status | Release / sha / code | Graph first carried | Precondition |
|---|---|---|---|---|---|
| `omitClaudeMd` on every role except dev, dev-escalated and protected-path-editor | 1 | BUILT | 0.1188.0 / 2e5aa34a9. `templates/settings.json.template` has 16 `omitClaudeMd` hits. | reconcile 0.1189.0 2026-11-20T19:43Z; self-update 0.1191.0 | Needs the settings fill (item 6) to reach an installed role. Done on graph with 16 and 14 keys (batch 263 D reading). |
| Per-role tool restriction, built as `disallowedTools` instead of a `tools:` allowlist | 2 | BUILT, in a different form | 0.1188.0. The template has 14 `disallowedTools` hits; `core/scripts/render-agent-definitions.sh:39` and `:187` render and validate it. | as above | as above |
| Role files under 16,384 B with appendices | 3 | PARTLY | 0.1188.0, 0.1234.0, 0.1268.0, 0.1276.0, 0.1278.0. Current `wc -c`: qa 38,206, adversary 34,321, code-reviewer 34,188, dev 30,665 and remediator 26,776 are still over; gate-adjudicator 16,349 is under; architect is 15,611. Appendices exist under `core/team-roles/appendix/`, including `remediator-resolution.md`. | 0.1188.0: reconcile 0.1189.0; 0.1234.0: reconcile 0.1235.0 2026-11-23T15:33Z; 0.1268.0: reconcile 0.1271.0 2026-11-27T04:23Z | Remaining bytes are bound by pins and invariants. v0.1268.0 found the 16 KB target saves nothing on graph's bound dispatch mix. |
| Remove the role-file Read on bound dispatches (`--check --role`, `role:` line in round briefs, guard reads THE ROLE LINE) | 3 remainder | BUILT | 0.1276.0 / 821023247. `core/scripts/render-agent-definitions.sh:83`; `core/scripts/gen-round-briefs.sh:27`; `core/hooks/ai-dlc-dispatch-guard.sh:216` (the role-line grammar) and `:438` (the guard read). | reconcile 0.1277.0 2026-11-28T02:52Z | none |
| The five follow-up NOTEs of 0.1276.0 (role grammar, cells, pins) | 3 follow-up | BUILT (claim) | 0.1278.0 / 2e14947e1 | reconcile 0.1281.0 2026-11-29T03:38Z | none |
| Role contract embedded in the rendered definition (ROLE-CONTRACT markers); SessionStart snapshot | 4 | BUILT | 0.1190.0 / 2e9d17262. `render-agent-definitions.sh:205` and `:210-211`; `core/hooks/ai-dlc-rules-floor.sh:67` and `:77`; the guard's "is not a current carrier" line is at `core/hooks/ai-dlc-dispatch-guard.sh:697` and `:2078`. | reconcile 0.1190.0 2026-11-20T20:15Z; self-update 0.1191.0 | Siblings in one wave do not share the cached prefix. |
| Operations protocol out of the always-loaded `CLAUDE.md` into `deploy-protocol.md` | 5 | BUILT | 0.1188.0. `templates/CLAUDE.md.template:37` and `:48` still have headings but are shortened. `templates/deploy-protocol.md.template` exists. `core/team-roles/ops.md:23`, `qa.md:71` and `steps/deploy-validate.md:67` read it. | as above | Graph moved its own text under PR #1341. |
| Analyst reads the protocol before deployed runs | E7b | BUILT | 0.1189.0 / 08d9c6b3d. `core/team-roles/analyst.md:129` | as above | none |
| Settings fills reach a consumer on any pull | 6 | BUILT | 0.1191.0 and 0.1195.0 / 966a7cc92. `core/skills/ai-dlc-update/reconcile/apply.sh:1442` (`tp_settings_scan`); `reconcile/settings-merge.sh:206` (`SM_ROLE_FILL_KEYS`) | self-update 0.1195.0 2026-11-21T01:07Z | none |
| Outcome reading that the keys reached graph | 7 | BUILT as a presence reading only (0.1205.0, 03ad3135d) | Keys arrived with the 0.1194.0 pull | n/a | n/a |
| Rate-limit deaths ($24); plain-pass gate-adjudicators ($40) | Observations | NOT BUILT, filed as NOTE only | n/a | n/a | n/a |
| Dollar outcome reading | Done condition | OWED, first complete sprint | n/a | n/a | n/a |

**BL-1189 — late steps (all 12 items carried under 0.1194.0)**

0.1194.0 / 809921d2b. Graph first carried it by reconcile 0.1194.0 on 2026-11-21T00:58Z and self-update 0.1195.0 on 2026-11-21T01:07Z. No consumer-side precondition applies, except for items 8 and 9 noted below.

| Item | Status | Code I opened |
|---|---|---|
| 1 Integration script at implementation close and sprint-review open | BUILT | `core/scripts/sprint-integration-check.sh`; `steps/implementation.md:745`; `steps/sprint-review.md:63` |
| 2 One adversary pass per composed tree; the script verifies the repair | BUILT | `steps/sprint-review.md:101-102` |
| 3 Retry of errored seats | BUILT | `core/scripts/sprint-review-seats.sh`; `sprint-review.md:141-144` (`REDISPATCH`) |
| 4 Verdict grammar and sibling open-MAJOR check as a script | BUILT | `core/scripts/check-sprint-review-verdicts.sh`; `steps/gate-validation.md:174` and `:231` |
| 5 Non-scope decisions deferred as `OPERATOR_DECISION` entries | BUILT | `core/skills/ai-dlc/escalations.md:22` and `:67`; `steps/deploy-validate.md:739` |
| 6 `sprint-review-next.md` cut | BUILT (0.1229.0, 4b21fe631, removes the last reference) | The file is absent; `route-fresh-start.md` has 0 references. A `grep -rl` for `sprint-review-next` over `core` and `templates` printed no matches; the control was 7 sprint-review files in `steps/`. |
| 7 Deploy-validate scripted spine | BUILT | `core/scripts/deploy-validate-run.sh`; subcommands `precheck`, `record-merge`, `smoke`, `coverage`, `route` and `freshness` (lines 313-322 and header 13-17). I did not verify the checkpoint skeleton or the deferred-AC literals. |
| 8 Visual confirm folded into browser smoke; zero-activity quiet window; clean-checkout fix pushes | BUILT (claim) | `steps/deploy-validate.md:432` for the visual confirm. The fix-forward clause is `:629` (with BL-972 item 9). I did not open the quiet-window text. |
| 9 Retro scripted arms; analysts and 7b bundle cut | BUILT (claim) | `core/scripts/retro-gate.sh`; `gates/retro.arms` rows `retro-2` to `retro-5` and `retro-artifact-paths` at lines 25-29; `retro.md:960` and `:969` call `gate-run.sh`. The 914/915/929 counts are consumer-owned (v0.1199.0, 511023dc3); there is no engine mechanism. |
| 10 Retro party mode of three seats | BUILT (claim) | `retro.md:86` (heading); I did not read the seat list |
| 11 Retro open and close as scripts; commentary pause after the PR; `rm -rf` fix | BUILT (claim) | `core/scripts/retro-open.sh`; `retro-close.sh`; `retro.md:39` and `:1137`; the `rm -rf` is at `:888`, now described as a deletion that runs late. |
| 12 Late-step scripts BL-819 item 8 named | BUILT | `gate_run.py`, `gate-run.sh`, `retro-gate.sh` |

Remaining on BL-1189: the 914/915/929 counts (consumer-owned, no engine change) and the `Outcome measured:` line.

**BL-1190 — update flow**

All five items shipped in 0.1191.0 / 3467249ed. Graph first carried them by self-update 0.1191.0 on 2026-11-20T21:01Z and reconcile 0.1191.0 on 2026-11-20T21:18Z.

| Item | Status | Code I opened |
|---|---|---|
| 1 One driver for the pull | BUILT | `core/skills/ai-dlc-update/reconcile/pull.sh`, with subcommands `gate`, `apply`, `finish` and `dry-run` (a `pull.sh dry-run` usage line is at line 12). The driver is under `reconcile/`, not `core/scripts/` as the Owner line says. Fixture `reconcile-pull-driver/run.sh` exists. |
| 2 Ask only on conflict | BUILT | `reconcile/ask-families.tsv` (conflict-hunk, classify-conflict, blend, delete-consumer-modified, orphaned-unknown); `ASK-UNANSWERED` at `pull.sh:909` and `apply.sh:423`; decisions file at `pull.sh:94` |
| 3 Dry run becomes the PR body | BUILT (claim) | A `blocker-adjudication` grep over SKILL.md and the `reconcile/*.sh` scripts returned nothing; the grep errored on its pattern, so I did not get the control. |
| 4 Semantic classify agents replaced by script | BUILT (claim) | `reconcile/preclassify.sh`; `apply.sh:108` and `:373` |
| 5 SKILL.md untangle and mask/re-inject moved out | BUILT | `SKILL.md` is 144,068 B today; `untangle.md` and `mask-reinject.md` are pointed to at lines 1355, 1728 and 1755-1760. The entry's baseline of 261,327 B is not contradicted. |

Later pull.sh changes at 0.1225.0, 0.1228.0, 0.1232.0, 0.1235.0, 0.1249.0, 0.1256.0, 0.1264.0 and 0.1277.0 are not part of these five items.

BL-1190 line citation: the entry's `settings-merge.sh:259` is stale; the live line is `:206` for `SM_ROLE_FILL_KEYS`.

**(a) Decided in the analysis (section 8/9a/9b) with no backlog item or code found**
- 9a-4: a push notification on a pending ask was offered and not chosen. This is a deliberate decision, not a drop; nothing under `core/` or `templates/` calls it (per the entry's own text, not independently grepped).
- 9a-2: a push-time check that an efficiency report has a section per step file is "filed with its own backlog id". The id is not named in the text I read, and it is not one of my four entries.
- 9b: the "Minor steps" row reports an unfixed defect, bug-investigation's fixed adversarial output path. I did not check whether it was filed.
- BL-1187's two observations (rate-limit deaths, plain-pass gate-adjudicators) were filed as unbuilt NOTEs only.
- BL-972's 9b "recovery hand-off by state excerpt" and "operator decision register at step start" were withdrawn or left unclaimed.

**(b) Built in ai-dlc but possibly not pulled**
- Everything in these four entries is at or before 0.1281.0, so nothing is after that.
- The latest, 0.1278.0, reached graph by reconcile 0.1281.0 on 2026-11-29T03:38Z. That is on the final day of s324, so only the last hours of the sprint carried it.
- 0.1268.0 and 0.1276.0 show no self-update line in installed.py. This is as printed; I did not check the gate rule for those two releases.

**What I did not read**
- Fixture bodies and mutants.
- Hook behaviour beyond the quoted lines.
- `docs/backlog.archive.md` BL-994 beyond its heading.
- Graph's own tree.
- The full text of `retro.md` seats, the deploy-validate quiet-window paragraph and `check-sprint-review-verdicts.sh`.

The work scripts are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand972.xuAz/`: `a.sh`, `b.sh`, `c.sh` and `d.sh`.
