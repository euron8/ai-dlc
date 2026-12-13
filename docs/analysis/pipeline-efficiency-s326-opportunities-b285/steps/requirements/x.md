# requirements -- adversarial pass 3 (merged from 9 shards)

Verdict RECOMPUTED by merge-adversarial-shards.sh from the summed residue; shard verdicts are advisory.

## Shard ordinal map

```text
1	_bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md	1	137	SPEC (whole file)
2	_bmad-output/planning-artifacts/prd.md	1167	1199	prd ## 4. Non-Functional Requirements
3	_bmad-output/planning-artifacts/prd.md	1203	1297	prd ## Sprint 325 — Base sweep → Coinbase offramp (Rule 13 / §2a)
4	_bmad-output/planning-artifacts/prd.md	1298	1325	prd ### Non-functional requirements (Sprint 325)
5	_bmad-output/planning-artifacts/prd.md	1326	1406	prd ### Functional requirements — the headline, Base sweep → Coinbase offramp
6	_bmad-output/planning-artifacts/prd.md	1407	1420	prd ### Functional requirements — carry-over items
7	_bmad-output/planning-artifacts/prd.md	1421	1562	prd ### Functional requirements — carry-over items
8	_bmad-output/planning-artifacts/prd.md	1564	1667	prd ### Operator decisions
9	_bmad-output/planning-artifacts/prd.md	1668	1729	prd ### Operator decisions
```

## Shard: part 1

# Adversarial review p3 -- requirements subject, shard 1/9 (SPEC, whole file)

shard: 1/9 SPEC SPEC (whole file)


No divergence: 0 CRITICALs in prior scope and 0 overall. The residue is 0 MAJOR and 3 MINOR, so this shard stamps `EXIT_CONDITION_MET`. The stamp is advisory; the merge recomputes the pass verdict.

The three p2 part-1 findings are repaired, and the SPEC half of cross F-2 is too. Every code cite I ran lands on its claimed content. The three MINORs below are a dangling parameter, an overclaimed rationale, and an unrealigned span framing. None of them blocks.

## Findings

### F-1 — MINOR — CAP-3's committed non-HODL predicate binds `$1` to the PUT timestamp but lists no term that reads `$1`
sections: 1

SPEC.md:48 (text the p2 repair wrote, memlog :77) enumerates the predicate's terms: `action_type`, `trigger`, `hodl = 'false'`, `status`, `transfer_tx_hash` not null, `destination_address`. It then says "with `$1` the PUT timestamp from the CAP-2 PUT record". None of those terms compares a column to `$1`.

The template it is modeled on, the committed `CLOSE_PREDICATE_SQL` (`rebalancer/tests/test_s324_1_4_close_predicate.py:27`), carries `WHERE timestamp > $1` at `:29`. The `before_put` mutation at `:89` pins that clause as load-bearing. The repair record (requirements-repair-p2.md:50) says CAP-3 "carries the `action_type`, `trigger` and `$1` terms", but no `$1` term is in the text. The PRD twin (prd.md:1403) has the same gap, so this is not a twin misalignment.

This is MINOR, not MAJOR. I cannot name a failure that ships from the tree:
- The companion read keeps the `destination_address` term.
- Every FAILED and PARTIAL offramp write passes the configured `dest_addr` (`execution.py:25419`, `:25513`, `:25820`, `:25838`).
- The committed Base yaml carries no `offramp:` block.
- An implementer copying the template's shape will add the bound anyway.

Repair: add `timestamp > $1` to CAP-3's enumerated terms (and to the PRD twin).

### F-2 — MINOR — CAP-6's "cannot read SKIPPED in the gate's run" holds only where `docker info` succeeds
sections: 1

SPEC.md:69 (p2 repair, memlog :76) requires the new file to join the forced lane, and says this means "the test cannot read SKIPPED in the gate's run". The lane at `scripts/ci-local.sh:759-770` runs only under `if docker info >/dev/null 2>&1`. Otherwise it prints a NOTE that enumerates the skipped files and returns success. On a host with no Docker daemon, the CAP-6 test therefore does not run at all, and the gate still passes.

The graded part of the AC is unaffected: the file must join both the file list and the skip-fails check, and that is checkable as a `ci-local.sh` diff. The three files already in the lane share the same exposure. Only the rationale clause overclaims.

Repair (optional): "cannot read SKIPPED where the forced lane runs (Docker present); the no-Docker NOTE names it as not run".

### F-3 — MINOR — CAP-10's intent places the bounded budget "inside the re-baselined `EXECUTE_LAYER_CHUNKED_SHA256` span", while its first read and the scoped inner fallback sit outside it
sections: 1

SPEC.md:97 says the gas read "has a bounded budget ... inside the re-baselined `EXECUTE_LAYER_CHUNKED_SHA256` span". The span runs from `_execute_layer_chunked(` (`execution.py:6013`) to `_execute_burn(` (`:12296`), per the markers at `test_245_2_gated_execution.py:814-815`. The renew's call site and its bounded fallback (`:10618-10630`) are inside it. Two pieces of the budget are not:
- The adjudicated first read, `eth_feeHistory` at `:17946-17947`, is inside `_build_gas_fields` (`:17835`).
- The inner legacy fallback that CAP-10 itself requires to be removed or scoped (`:18051`) is in the same method.

The p2 pass raised the same placement against D-S325-6's option reach (p2 merged pass :469). The repair rewrote that line to "at most 2 reads per renew (FR-S325-14)" (prd.md:1616) and dropped the span clause. The SPEC intent kept it, and so does FR-S325-14 at prd.md:1417. The PRD half is outside this shard.

Repair: "the renew's call site and its bounded fallback sit inside the re-baselined span".

## Prior-pass findings (p2)

- **p2 part-1 F-1 (CAP-6 `db_required` lane): repaired.** SPEC.md:69 requires both the forced-lane file list and the skip-fails check. Replayed derivation: `conftest.py:167` has the `pytest.skip("db_required...` line; `ci-local.sh:761` has the forced run. One residual overclaim remains in the rationale clause (F-2 above, MINOR).
- **p2 part-1 F-2 (CAP-3 SUCCESS-only predicate): repaired.** SPEC.md:48 carries the `action_type`/`trigger` terms, the companion read, and FAILED/PARTIAL routing. SPEC.md:50 splits the timeout fixture into an engine half and a reader half. Replayed derivations:
  - `grep -c '"PARTIAL" if leg1_tx_hash else "FAILED"' rebalancer/execution.py` gives `6`.
  - The `if transfer_hash_twohop is None:` anchor sits at `25505`.
  - The new cites hold: `:23725-23728` (receipt None returns None), `:25513-25514` (FAILED with no hash), `:25419` (PARTIAL), `:25838` (PARTIAL/FAILED).
  - The `$1` term the record claims is absent (F-1 above, MINOR).
- **p2 part-1 F-3 (CAP-8 `_retry_request` misdescription): repaired.** SPEC.md:85 now attributes the no-retry to `_get`'s return. `server/test_live_smoke.py:313-319` (status ≥400 returned), `:379` (`except urllib.error.HTTPError`) and `:1658` (`except urllib.error.URLError`) all hold.
- **p2 cross F-2, SPEC half (route change confined to `execute_offramp_sweep`): repaired.** SPEC.md:31 now says only "outside the `_execute_sweep` and `_execute_layer_chunked` pinned spans". Span probe: `_offramp_hodl_base` (23797) and `execute_offramp_sweep` (24028) fall outside [6013, 12296) and [19364 `_execute_sweep`, 20604 `execute_compound`).
- p2 cross F-1, F-3 and F-4 are PRD-side and out of this shard's scope.

## Probes

- **Cite sweep, execution.py.** Each anchor holds its claimed content:
  - `:25583` matic-only message.
  - `:25569` dry-run branch, before the chain gate at `:25580`.
  - `:24083-24085` quoter resolution.
  - `:24108` stable_token None guard.
  - `:24150-24154` two_hop_mode.
  - `:24158` the `0xE592427A…` default.
  - `:24320` empty-allowlist pass.
  - `:23843` HODL empty-allowlist refusal.
  - `:24425-24430` `native_input_unsupported`.
  - `:25314` selector `0x414bf389`.
  - `:23797` `_offramp_hodl_base`.
  - `:25915-25945` details_json writer, which has no destination-side balance.
  - `:10619-10630` renew fallback shape.
  - `:18051` inner capped legacy read.
  - `:11904` unset-ceiling string compare, inside the chunked span.
  - `:677` threshold of 500.
- **Cite sweep, other files.** Each anchor holds its claimed content:
  - `api.py:4548` `offramp_disabled` 400.
  - `storage.py:305` `idx_sweep_pending_tx_active`; `:1967` pending-only read.
  - `conftest.py:154-167` skip hook.
  - `ConfigEditor.jsx:31-34` `BASE_DEAD_GLOBAL_PATHS`; `:466` the `!== undefined` filter.
  - `test_s324_1_4_close_predicate.py:27` predicate; `:32` `hodl = 'true'`.
  - `test_s324_1_2_base_hodl_venue.py:333` dispatch matrix.
  - `test_s321_offramp_native_sizing.py:302` aggregator_unavailable cell.
  - `test_s237_1_sweep_tx_idempotency.py:173`; `:224` `test_03_pending_reverted_receipt_blocks_sweep`.
  - `config/rebalancer-base.yaml:37` quoter `0x3d4e44Eb…`; the yaml has no `offramp:` block.
  - `operator-answers-history.md:9718` reads `Enable + allowlist`.
- **Companion-read reach.** Every FAILED/PARTIAL `_log` call on the offramp path passes `dest_addr` as `destination_address`, so the companion read (no status term, no hash term) reaches the money-path rows CAP-3 routes. `hodl` is written as a JSON boolean (`"hodl": bool(hodl)`), so `->> 'hodl' = 'false'` matches a non-HODL row.
- **Pin constraint vs CAP-10 edits.** `_build_gas_fields` (17835) and `_read_capped_gas_price_wei` (17807) sit before `_wait_for_swap_nonce_clearance` (18079) and after `_execute_subscribe` (13240). The `:18051` edit therefore does not enter the `_execute_sweep`/`execute_compound` span or the chunked span. I did not trace where `_body_sha` ends for the two untouched baselines.
- **SPEC.md:36 / :39 / :110 (PUT body vs allowlist edit), which the p2 repair touched at :39.** This holds:
  - :110's "only ... values below" is followed by OQ-4 (:137), which names the allowlist edit under the same authorization.
  - `[S325-ROUTER-KEY-IN-PUT]` targets a router key, not an allowlist entry.
  - :40 leaves the compliant path of firing the allowlist edit on its own.
  - No finding.
- **Locked and adjudicated text.** CAP-8 :82 (D-S325-19 close predicate) and CAP-10 :99-100 (the FR-S325-14 allocation) match both lead adjudications as written. They are not re-raised.

## Shard: part 3

# Adversarial review shard 3/9 -- sprint 325 requirements subject, pass 3

shard: 3/9 prd prd ## Sprint 325 — Base sweep → Coinbase offramp (Rule 13 / §2a)


First line: 0 CRITICAL (0 prior-scope), 0 MAJOR; part 3 (`prd.md:1203-1297`) holds after the p2 repair; no divergence.

Scope: `_bmad-output/planning-artifacts/prd.md` lines 1203-1297 (Summary, Supersessions, Success signal, the "deposit credited" gap, the LOCKED block and its fence, the anchor notes and their fence). The p2 repair touched this part at the anchor note (a) rewrite (`prd.md:1279`) and the added two-hop fence (`prd.md:1287-1295`), per `git diff -U0 8031f92f6~1 HEAD -- prd.md`; both were reviewed in full, with the rest of the part.

## Probes

Every recipe in the part was RUN this pass against the live tree; output beside each.

- `sed -n '25881,25887p' rebalancer/execution.py`: prints the seven lines the fence shows (`swap_tx_hash` .. `destination_address: str,`); `_log_offramp_execution` def at `:25873`. Holds.
- `grep -c -i 'deposit_credit' rebalancer/execution.py`: `0`. Holds.
- `grep -c -e '^- LR-S325-'` on slot and prd: `21` and `21`. Holds.
- Block hash pair 1 (prd Source..LR-18 vs slot 2-21): both `4ebc2ac2...cc0b0`. Holds.
- Block hash pair 2 (prd Source..LR-21 vs slot 2-25): both `19b2972a...b072`. Holds; the slot's blank line 22 is reproduced at `prd.md:1254`.
- Distinct CO items in slot LR-S325-7..17: `10`. Holds, matching the Summary's "ten distinct `CO-` items".
- Anchor grep: `24028` def, `24108` guard, `24150` `two_hop_mode = `, `24312` `if two_hop_mode:`, `25583` matic-only string, `25982` guard inside `check_startup_stable_balance` (def `:25972`). All cites in anchor note (a) hold.
- `sed -n '24150,24154p'`: prints the five lines the fence shows. Holds.
- The two-hop claim in anchor note (a) ("settlement token USDC, differing from both pool tokens"): `config/rebalancer-base.yaml:12-14` is `ETH/TEL`, token0 the zero address, token1 `0x7E13...0731` (TEL); USDC `0x8335...2913` equals neither, so `two_hop_mode` is True. Holds.
- `:25583` context (`execution.py:25577-25585`): sits in the non-dry-run `else:` of the single-hop path behind `active_chain_context().chain != "matic"`. "Non-matic single-hop swap branch" holds.
- Operator locators: `operator-answers-history.md:9663` "Use live Base quoter", `:9707` "On-chain read only", `:9718` "Enable + allowlist" (the 2026-12-01T23:07:32Z entry whose question is the offramp.enabled / allowlist question), `:9740` "Body omits it". Every operator attribution in the part carries its quote and locator, and each one resolves.
- Supersession quotes: `prd-history.md:37972` (NFR-S324-2) carries "no pin re-baseline is authorized" and "shows no change to any `*_SHA256*` constant"; the `grep -F` for "the operator fires (Rule 916)" matched in the same file. The quoted clauses exist.
- Rule-13 check: the Summary, the Gap paragraph and anchor note (b) restate D-S325-13/-16/-18 and OQ-4 consistently with the locked answers in the brief; none changes a locked value.

## Findings

None.

## Shard: part 4

# Adversarial review — s325 requirements subject, part 4/9, pass 3 (prd `### Non-functional requirements (Sprint 325)`, prd.md:1298-1325)

shard: 4/9 prd ### Non-functional requirements (Sprint 325)


Verdict: 0 CRITICAL (0 in prior scope, so no divergence), 0 MAJOR, 0 MINOR. p2 F-1 is repaired. Every claim in prd.md:1298-1325 that I checked reproduces against the live tree and the re-rendered SPEC (sha 42d40f00).

## Findings

None.

## Prior-pass dispositions (p2 shard 4)

- **p2 F-1 (MAJOR, OQ-4 attribution without a locator): repaired.**
  - I diffed this section between the p2 snapshot (`adversarial-snapshots/f14e6418…`) and the current prd.md. The only change is in NFR-S325-3: `(the OQ-4 answer "Enable + allowlist", `_bmad-output/operator-answers-history.md:9718`)`.
  - operator-answers-history.md:9718 is `Enable + allowlist`. It sits inside the hashed `text` answer block of the `2026-12-01T23:07:32Z` AskUserQuestion entry, so the locator is correct.
  - The repair changed nothing else in this part.

## Probes (no finding)

- **Derivation replay.** `scripts/ai-dlc/validate-artifact-derivations.sh _bmad-output/planning-artifacts/prd.md` printed `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD.` That covers the part-4 fence at prd.md:1310-1324. I also re-ran the fence's greps by hand and got identical output: 20/48/49/55/93, config.py:501, configSchema.js:342, config.py:669 and :679.
- **"Four tagged ACs" control on the moved SPEC (42d40f00).** I ran `grep -n -i -e "passive-monitoring" -e "passive monitoring"`, which also catches the space spelling, and it returned lines 20, 48, 49, 55, 93, 114 and 122.
  - Line 20 is the tag-key definition.
  - Line 114 is the `CO-S323-GAS-CEILING` passive-monitoring bullet (LR-S325-13) and carries no `Tag:`. This also confirms "LR-S325-13's gas-ceiling watch carries no AC".
  - Line 122 is the out-of-scope bullet and carries no tag.
  - So there are exactly four tagged ACs: 48, 49, 55 and 93.
- **SPEC line mapping.**
  - 48 is the Coinbase close read under the non-HODL predicate, and it carries a discharge predicate.
  - 49 is the deposit-credited receipt read, and it carries no "Discharge predicate" text. NFR-S325-1 says so, and FR-S325-4 at prd.md:1403 defines the on-chain observable that supplies it.
  - 55 is the HODL read-back.
  - 93 is the 903B organic-window read, with staleness ceiling 2026-12-08T14:34:40Z.
- **NFR-S325-2 pin inventory.** `grep -rn -E "^[A-Z0-9_]*SHA256[A-Z0-9_]* = " rebalancer/tests/` returns exactly four constants: `EXECUTE_LAYER_CHUNKED_SHA256` (test_245_2:117), `EXECUTE_SUBSCRIBE_SHA256_BASELINE` (test_s248_2:180), `WAIT_FOR_SWAP_NONCE_CLEARANCE_SHA256_BASELINE` (test_s248_2:201) and `EXECUTE_SWEEP_SHA256` (test_245_4:199). NFR-S325-2 names all four, so no byte pin goes unlisted.
- **NFR-S325-2 span markers.** test_245_4:289-290 slices `    async def _execute_sweep(` to `\n    async def execute_compound(`, and test_245_2:814-815 slices `    async def _execute_layer_chunked(` to `\n    async def _execute_burn(`. Both match the NFR text.
- **Method defs in execution.py, current tree.** `_execute_layer_chunked` 6013, `_permit2_renew` 10502, `_execute_burn` 12296, `_execute_subscribe` 13240, `_read_capped_gas_price_wei` 17807, `_build_gas_fields` 17835, `_wait_for_swap_nonce_clearance` 18079, `_execute_sweep` 19364, `execute_compound` 20604, `_offramp_hodl_base` 23797, `execute_offramp_sweep` 24028.
  - FR-S325-14's in-span sites (10618-10630) and FR-S325-15's read site (11904) both lie inside the chunked span. That supports NFR-S325-3's premise "Both of those FRs edit inside the chunked span".
  - The FR-S325-1 route sites (24xxx) lie outside the sweep span, so only FR-S325-9 moves `EXECUTE_SWEEP_SHA256`, as NFR-S325-2 states.
- **NFR-S325-5 once-check, run as written**, with `<sprint-base>` = manifest base `0151af734c0c88063f69c0ce14ed6e49ed4a1d04`:
  - The range form on `EXECUTE_LAYER_CHUNKED_SHA256` printed nothing.
  - The range form on `EXECUTE_SWEEP_SHA256` printed nothing.
  - Both empty results are correct, because no re-capture has happened yet.
  - Controls with `-3` and no range: CHUNKED printed `eabdc576e b3c67f924 fcb6afe96` and SWEEP printed `4598c4530 5b2e53f79 8dd3283d6`. The recipe is therefore not vacuous on either constant.
- **NFR-S325-4 keys.**
  - `offramp_token` and `stable_token` are at config.py:380/372 and configSchema.js:122/111. The headline fence at prd.md:1376 greps both in both files, below the claim, so "(derived below)" holds.
  - `v3_swap_router_address` is at config.py:690 and configSchema.js:607.
  - `destination_address` and `settlement_token` are at configSchema.js:579/595 as well as in config.py.
  - `PI-S266-1` resolves: a fixed-string search returns many defining and citing files, including `.claude/skills/ai-dlc/extensions/checks/gate-validation-domain.md` and `docs/retro/s266/retro.md`.
- **Locked-text cross-check.** LR-S325-3 (separate press AC), LR-S325-5 (press-ready re-read starts the 7-day ceiling), LR-S325-7 (FR-S325-9 before the Coinbase leg deploy), LR-S325-13 (no test story) and LR-S325-14 (roll holds until the read records PASS) all match the NFR text in `s325/locked-requirements.md`. FR-S325-2 (prd.md:1401) carries the same `:9718` locator and the same "because it was there before or because the PUT carried the edit" wording that NFR-S325-3 quotes.
- **Locked facts.** No probe touches D-S325-1..19, OQ-4, the two Tier-2 records, the 2026-12-02T00:47:10Z answers, the no-router-key decision or either lead adjudication.
- **Verification-pass duty.** None applies. The merged p2 pass stamped `EXIT_CONDITION_NOT_MET` and was not a p3, so `resolves_divergence` is omitted.

## Cross-references (not findings)

- SPEC.md:40 attributes "Enable + allowlist" to the operator ("PRD Operator decisions OQ-4") without the `operator-answers-history.md:9718` locator. SPEC.md:137 carries that locator. Line 40 is outside ordinal 4, so it is for the SPEC part shard or the cross shard to weigh.

## Shard: part 5

# Adversarial review — s325 requirements subject, pass 3, part 5/9

shard: 5/9 prd ### Functional requirements — the headline, Base sweep → Coinbase offramp

Pass 3, part 5 (prd.md:1326-1406). 0 CRITICAL, 0 prior-scope CRITICAL, 0 MAJOR, 1 MINOR. Every derivation and locator in the part reproduces against the live tree, and all three p2 findings for this part are repaired.


## Probes

### Prior-pass findings (p2 shard 5.md), verified against the current text

- p2 F-1 (MAJOR, the timeout fixture grades a row the reader never reaches): **repaired**. prd.md:1403 now hands the close-record reader a `SUCCESS` row with a recorded `transfer_tx_hash` whose receipt read returns none, and separates the engine's `FAILED`-with-no-hash half. Closed on the record at `requirements-repair-p2.md:137-139`.
- p2 F-2 (MINOR, the trace names one swap): **repaired**. prd.md:1400 now reads "any approval or wrap, each swap leg, and the transfer".
- p2 F-3 (MINOR, empty-allowlist cell): **repaired**. prd.md:1398 now reads "router absent from a non-empty `contract_allowlist`", and the guard text it cites matches `execution.py:24320` verbatim.

### Derivations run this pass

- `scripts/ai-dlc/validate-artifact-derivations.sh _bmad-output/planning-artifacts/prd.md` → `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD.` That includes the part-5 fence at prd.md:1330-1390.
- Locators the fence does not derive, each read live:
  - `test_s321_offramp_native_sizing.py:307`: `grep -n` prints `307:    assert s.sign.call_count == 0 and s.eng._log_offramp_execution.call_count == 0`, which matches. The "only" in "asserted today only by the S321 exposure test" is scoped to the two pinned unconfigured-route tests: the dispatch-matrix arm carries no such assert (`:345-348`). The other zero-log asserts in that file (`:174`, `:427`) belong to tests outside the pin pair.
  - `test_s324_1_2_base_hodl_venue.py:345-348`: matches (`spy.await_count == 0`, the reason, `s.sign.call_count == 0`).
  - The `_cfg` helper couples `settlement` with the router: confirmed at `test_s321_offramp_native_sizing.py:69-71`.
  - `execution.py:24083-24085` is the quoter resolution, `:24320` is the allowlist guard, `:23725-23728` makes `_send_erc20_transfer` return `None` on a receipt timeout, and `:25505-25514` is the two-hop `FAILED` log with a `None` transfer hash. All match.
  - `_log_offramp_execution` (`:25873`) writes `"hodl": bool(hodl)` unconditionally (`:25917`), so the "boolean on every row" universal holds.
  - `base-put-fired.md:71`: the S324 PUT set only four `offramp_hodl.*` leaves. Its response also shows the router `0x8b61ab…3789` already in the Base `contract_allowlist`, which is consistent with FR-S325-2's "because it was there before".
  - `operator-answers-history.md` :9498 "Strike: agent fires it", :9674 "token0 (ETH side)", :9677/:9685 "Confirmed for USDC on Base", :9718 "Enable + allowlist", :9729 "You already have this value…", :9740 "Body omits it". All match.
- FR-S325-2's stable-side read-back ("`offramp_token`/`stable_token` equal `token0`") can be graded. Both schemas store the pool-scoped key as the enum `token0|token1|null` (`config.py:372-383`, `configSchema.js:111-130`), so a byte-equal `token0` read-back can pass.
- Locked facts (D-S325-14/17/18, the OQ-4 answer and the no-router-key Tier-2 decision) were checked for consistency across FR-S325-1 and FR-S325-2 and not re-litigated. FR-S325-1 leaves the router binding key to the architecture, and FR-S325-2 forbids a router key in the body. Together these mean the binding has to resolve the existing `chains.base.swap_router_address` live key. The "router binding unresolved" zero-sign cell guards that, so there is no contradiction.

## Findings

### F-1 — MINOR — FR-S325-4 quotes the committed CLOSE_PREDICATE_SQL's hodl filter in a form the committed text does not carry

sections: 5

prd.md:1403 says the committed predicate "filters `details_json->>'hodl' = 'true'`". The committed constant (`rebalancer/tests/test_s324_1_4_close_predicate.py:32`, the only definition in `rebalancer/` and `scripts/`) reads `details_json::jsonb ->> 'hodl' = 'true'`. The same paragraph spells the new non-HODL predicate with the `::jsonb` cast correctly, so the graded predicate is unaffected. Only the literal attributed to the committed text is wrong, and a reader copying it uncast against a text column would get an operator error. Repair: quote the committed form verbatim.

## Shard: part 6

# Requirements adversarial review p3 -- shard 6/9 (prd, Functional requirements -- carry-over items)

shard: 6/9 prd prd ### Functional requirements — carry-over items


First line: 0 CRITICAL (0 prior scope), 1 MAJOR (derived, below the exit ceiling of 3), 2 MINOR. No divergence. MET is stamped because the one MAJOR is a one-clause repair to a cell the lead can make out of band; another pass would only re-read it.

Scope: `_bmad-output/planning-artifacts/prd.md` lines 1407-1420 (FR-S325-6 .. FR-S325-15 and the citation-anchor lead-in), read against the twin SPEC capabilities CAP-4 .. CAP-10 (`SPEC.md:52-103`) and the live tree.

## Prior pass (p2) findings on this part

- p2 `6.md` F-1 (MINOR, FR-S325-14 cells cannot tell the fallback-site allocation from its mirror image): **repaired**. FR-S325-14 now requires the all-fail fixture to assert the second read is the one issued at `execution.py:10625`, after the "gas fields error" warning, with the inner legacy read of the 10618 call spending no read. Line numbers re-verified below.

## Findings

### F-1 — MAJOR — FR-S325-14 endorses an allocation whose fail-then-succeed renew pages the Base gas-refusal alarm, and no pinned cell catches it

sections: 6

quote: prd: with a retry count that empties its loop raises `GAS_PRICE_READ_FAILED` without reading, so the allocation needs no change to the shared defaults
quote: prd: the first read failing and the fallback succeeding makes exactly 2 reads and the subscribe/renew proceeds

FR-S325-14 (`prd.md:1417`) offers emptying the inner legacy loop (passing a `price_read_retries` that empties `_read_capped_gas_price_wei`'s loop) as sufficient for the allocation: it "needs no change to the shared defaults". Running that path against the tree gives this result:

- `_read_capped_gas_price_wei` (`execution.py:17807-17821`): when its loop is empty, the `for ... else` runs, logs `"[%s] %s: %s", _GAS_PRICE_REFUSAL_LOG, GAS_PRICE_READ_FAILED` and raises. `_GAS_PRICE_REFUSAL_LOG = "gas price refusal raised"` (`execution.py:212`).
- That literal is the deployed Base alarm pattern. `infra/lib/rebalancer-log-alarm-patterns.json:7` (`"gasPriceRefusal": "gas price refusal raised"`) feeds `BaseGasPriceRefusalFilter` (`infra/lib/monitoring-stack.ts:546`), and `BaseGasPriceRefusalAlarm` (`:561`) breaches at Sum >= 1 in 5 minutes with an SNS action (`:575-580`).
- Today, when `eth_feeHistory` fails and the inner `eth_gasPrice` read succeeds, no refusal line is logged. Under the endorsed mechanism, the FR's own fail-then-succeed cell (`eth_feeHistory` fails, the fallback at 10625 succeeds, the renew proceeds) logs one "gas price refusal raised: gas_price_read_failed" for a read that never happened. That pages the operator on a renew that succeeded.
- None of the four cells, nor the mutation-RED condition, asserts on the refusal log. An implementation that pages on every fee-history miss passes all of them.

The adjudicated risk is the read count (adjudication (1)), and it is not re-raised here. This finding is about a log and alarm side effect that the read budget does not cover, and it is new evidence: the alarm wiring under `infra/`.

Repair: add one clause to the fail-then-succeed cell (in both FR-S325-14 and the SPEC CAP-10 cell) saying that no `gas price refusal raised` line is logged on that cell. Alternatively, drop the "needs no change to the shared defaults" sufficiency sentence and add the same clause. Rule 26(d): deleting the sentence alone is not enough. The four cells are what bind the story, so the call-site mechanism remains "the story's to fix", and without the log assertion the story can still choose the emptied loop.

### F-2 — MINOR — FR-S325-15 omits CAP-10's named grep/AST no-string-comparison check

sections: 6

SPEC CAP-10 (`SPEC.md:102`) requires a named grep or AST assertion over `rebalancer/` for the unset-ceiling literal used in a comparison, with a planted-comparison control. FR-S325-15 (`prd.md:1418`) carries only the decoupling fixture and the 17828 control. The subject is one subject, so the SPEC still binds this. A story drafted from the PRD FR alone would miss it. Aligning the PRD twin costs one clause.

### F-3 — MINOR — FR-S325-9 omits CAP-6's forced `PYTEST_AUDIT_DB_REQUIRED=1` lane join

sections: 6

SPEC CAP-6 (`SPEC.md:69`) requires the new real-index test file to join the forced `db_required` lane of `scripts/ci-local.sh`, so the test cannot read SKIPPED. FR-S325-9 (`prd.md:1412`) says the fixtures "run against the real partial-unique index `idx_sweep_pending_tx_active`" but leaves out the lane. `CLOSE_PREDICATE_SQL`'s own test module is `pytestmark = [pytest.mark.db_required]` (`test_s324_1_4_close_predicate.py:21`), the same skip class. As with F-2, the SPEC binds this. This is only a twin-alignment gap.

## Probes (no finding)

These were run against the live tree this pass, one read-only command per call:

- **FR-S325-6:** `CLOSE_PREDICATE_SQL` is at `test_s324_1_4_close_predicate.py:27` (SELECT id, `hodl`='true', SUCCESS, transfer hash, key `?`, LIMIT 1). The Base HODL path writes its PARTIAL rows without the key at `execution.py:23967-23972` (balance unreadable) and `:24007-24012` (transfer revert). The timeout PARTIAL at `:23939-23945` carries the key. The SUCCESS row at `:24020-24026` always carries it, because `_read_token_balance` returns an int or raises (`:23739`). So with zero predicate rows, any companion row is non-SUCCESS, and outcomes (a)/(b)/(c) are exhaustive. `base-put-fired.md` exists.
- **FR-S325-9:** S237-1 starts at `execution.py:23109`, inside `execute_sweep_standalone` (22849). The `_execute_sweep` callers are 4834 (`_run_pipeline` 3765), 21096 (`_run_compound` 20776) and 23421 (standalone). `SWEEP_TX_EVICTION_BLOCK_THRESHOLD: int = 500` (`:677`). The guard evicts at `> 500` and skips at or below 500 (`:23290`, `:23309-23325`). The skip cells are blockNumber `:23137`, receipt `:23156`, byHash `:23229`, mempool `:23273` and unexpected error `:23326`. A non-ok receipt marks the row `reverted` and returns (`:23197-23221`). A confirmed receipt sets `cleared_by="idempotency_guard"` (`:23181-23184`). `get_pending_sweep_tx` reads only `pending_unconfirmed` (`storage.py:1967`). The index is `ON sweep_pending_tx (status) WHERE status = 'pending_unconfirmed'` (`storage.py:305-306`). The FR matches the code on every point.
- **FR-S325-10:** The universal holds. Storage has exactly three `sweep_pending_tx` methods (`storage.py:1932`, `1956`, `1971`). Their `execution.py` call sites are 19683 and 19840 (inside `_execute_sweep`), and 23117, 23181, 23200, 23293 and 23549/23551 (inside standalone). All of them sit before `execute_offramp_sweep` (24028). The only callers of `execute_offramp_sweep` are `api.py:4595` and `:4702`.
- **FR-S325-11:** `ConfigEditor.jsx:466` is the `BASE_DEAD_GLOBAL_PATHS.filter(...)` line. Dead paths render null on Base at `:615`, so an absent key gives no row (D-S325-3 holds). The present-key test is at `__tests__/ConfigEditor.perChain.324-3-1.test.jsx:444` and the Matic control at `:455` (that basename is unique).
- **FR-S325-12:** `_retry_request` is at `server/test_live_smoke.py:1635`, and the second copy is at `server/tests/test_161_6_retry_request.py:28`. No other caller exists. `:8697` is `test_retries_zero_suppresses_internal_retry`. `_get` returns a status of 400 or above at once (`:313-319`). `_RETRY_DELAYS` has 5 entries, so the default of 5 attempts cannot index out of range. `TIMEOUT = 10`. The `Overall:` line is padded and the `Retries (Check 6)` line is printed only on a retry (`scripts/test-aws-smoke.sh:3979-3985`), which matches the adjudicated predicate.
- **FR-S325-14:** The span runs from `_execute_layer_chunked` 6013 to `_execute_burn` 12296 and contains `_permit2_renew` (10502). Lines 10618 (build), 10619 (`except Exception`), 10620-10623 (warning), 10625 (fallback) and 10626 (`except GasPriceRefusal`) are exact, with 10630 at the `gas_fields` assignment. `_build_gas_fields(step_gas, session_id)` is called at exactly 10618, 14593, 18363 and 22609. The legacy read is at 18051. The only `GasPriceRefusal` raises are 17821, 17825 and 17828. `eth_feeHistory` failures are caught broadly at 17949/18038. The cache TTL is 5.0 s (`:778`). `_execute_subscribe` is at 13240 and its read at 13559. The answers at `operator-answers-history.md:9762` ("Every read incl. feeHistory") and `:9773` ("Refusal may trigger the fallback") are verbatim. An empty `range(retries + 1)` reaches the `for ... else` raise without reading, so the FR's claim holds. Its side effect is F-1.
- **FR-S325-15:** `:11904` is the string comparison. `GasPriceRefusal.__init__` makes `str(exc)` = detail or reason (`:1030-1032`). SA-5 is at `test_s323_1_2_build_gas_fields_cap.py:137`.
- **Fence lead-in (`:1420-1434`):** The `storage.py` 1956/1967, close-predicate :27, `ConfigEditor.jsx` 466 and `execution.py` 11904/19364/19683 outputs reproduce.

## Shard: part 7

# Adversarial review — s325 requirements subject, pass 3, part 7/9

shard: 7/9 prd prd ### Functional requirements — carry-over items


There are 0 CRITICAL in prior scope and 0 CRITICAL overall, so there is no divergence. The residue is 1 MAJOR, which is underived only and so does not block, plus 1 MINOR. The blocking MAJOR count is 0, so the verdict is EXIT_CONDITION_MET. This verdict is advisory: the merge recomputes the pass verdict.

Scope: `_bmad-output/planning-artifacts/prd.md` lines 1421-1562. That covers the citation-anchor fences, the prose between them, and `### Out of scope`.

## Probes

- **Fence replay.** `scripts/ai-dlc/validate-artifact-derivations.sh _bmad-output/planning-artifacts/prd.md` printed `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD.` That run includes the three fences in this part (1422-1450, 1454-1477, 1483-1555).
- **prd.md:1452, "up to the next def, `_post_verify` at 19878".** I ran an awk over execution.py lines 19364-19878 that prints each line matching `^ *(async )?def `. It printed only `19364` (`_execute_sweep`) and `19878` (`_post_verify`). The claim is true, and both inserts (19683, 19840) fall inside the body. The artifact's fence does not derive this negative (F-1).
- **prd.md:1452, "the standalone guard at 23117".** I ran an awk over lines 22849-23421 that prints each line matching `^    (async )?def `. It printed only `22849: async def execute_sweep_standalone(`. So 23117 and the 23421 caller both lie inside the standalone function. The claim is true but has no derivation (F-1).
- **prd.md:1452, "the three `_execute_sweep` callers".** I ran `grep -rn -F '_execute_sweep(' rebalancer --include=*.py --exclude-dir=tests`. It returns the def at 19364, non-call mentions at 19429, 22865, 23110 and 23400, and exactly three `await self._execute_sweep(` calls, at 4834, 21096 and 23421. The claim is true.
- **prd.md:1479, "the only constructions of the refusal with that reason".** I ran `grep -rn 'GasPriceRefusal(\|GAS_PRICE_ABOVE_CEILING' rebalancer --include=*.py --exclude-dir=tests`. Its only `GasPriceRefusal(GAS_PRICE_ABOVE_CEILING` constructions are at 17825 and 17828. The other hits are the constant at 1021, the class at 1026, the read-failed raise at 17821, and log or cause strings at 3607, 11919, 17824 and 17827. Both raises come after 12296, and 11904 lies in the span 6013-12296. The claim is true.
- **FR-S325-10's sweep_pending_tx universal, which this part's fences anchor.** `grep -n -E '_storage\.[a-z_]*sweep[a-z_]*tx' rebalancer/execution.py` returns:
  - inserts at 19683 and 19840;
  - reads at 23117 and 23549;
  - updates at 23181, 23200, 23293 and 23551.

  Every hit lies in `_execute_sweep` (19364-19878) or `execute_sweep_standalone` (22849 onward, before 24028). The claim holds.
- **The FR-S325-14 renew block.** `sed -n '10615,10632p' rebalancer/execution.py` shows the following lines:
  - 10618, the `_build_gas_fields` call;
  - 10619, `except Exception as gas_exc:`;
  - 10620-10623, the "gas fields error" `logger.warning`;
  - 10625, the fallback read;
  - 10626, `except GasPriceRefusal`;
  - 10630, the legacy `gas_fields` dict.

  Every part-6 cite is true today. The fences do not carry 10620-10623 or the 10630 end of the range (F-2).
- **Anchor coverage of the carry-over FRs (1407-1420), checked mechanically.** I collected every `file:line` cite of 200 or more in lines 1407-1420 and compared it against every output line and `sed` range in all prd.md fences. Only three are missing: `:10620-10623` (both ends), and 10630, the end of `execution.py:10619-10630`. Each of the other cites in the carry-over FRs has an anchor.
- **Out of scope against the tree and the SPEC twin.**
  - `s298/bug-analysis-disposition.md:606-608` carries the 2026-07-24 operator quote verbatim. The quote opens on line 607, and the quote and its locator are both present.
  - Each locked requirement the section cites says what the section says it does (`locked-requirements.md:9, 16, 23-25`):
    - LR-S325-13: passive monitoring, `rare_event: true`, no test story.
    - LR-S325-6: the CO-S317 quoter item is NOT-IN-SCOPE.
    - LR-S325-19 and -20: the deposit address, the settlement token and the stable side `token0`.
    - LR-S325-21: the quoter is derived from the live config at the PUT.
  - The SPEC twins all agree: SPEC.md:110 (the operator-owned value list, the same seven values), :114 (LR-S325-13), and :118-121 (wallet-level rejection, CO-S317, release note, `CONFIG_SCHEMA`).
- **Status of the prior findings on this part.**
  - p2 part-7 F-1 (MINOR, the fences did not carry the FR-S325-14 cites): **partially repaired**. The p2 repair (`requirements-repair-p2.md` 7.md#F-1) added 10619, 10626, 17821, 9762 and 9773, and all of them reproduce. The 10630 end of `10619-10630` is still unanchored (F-2).
  - p2 cross F-3 (MAJOR, the "not in the span" parenthetical at the old prd.md:1443): **repaired**. The parenthetical is gone from prd.md:1452, and the remaining text says only "body", which is true (probe above).

## Findings

### F-1 — MAJOR — prd.md:1452 asserts two "no def in between" negatives that its fence does not derive

sections: 7
quote: prd: up to the next def, `_post_verify` at 19878
quote: prd: with the standalone guard at 23117

prd.md:1452 makes two negative claims:

1. The `_execute_sweep` body runs "up to the next def, `_post_verify` at 19878". This implies that no def sits between 19364 and 19878.
2. The guard at 23117 is "the standalone guard". This implies that 23117 lies inside `execute_sweep_standalone`, with no def between 22849 and 23117.

The fence at 1454-1477 prints only where `_post_verify` (19878) and the 23117 read sit. A grep that prints an endpoint does not show that nothing sits between the two endpoints. D-S325-1's reach to both inserts depends on the first claim, and FR-S325-9's S237-1 argument depends on the second, so the fence replay should guard both.

I ran both negatives (Probes) and both are true. That makes this an underived-claim MAJOR (counted in `findings_major_underived`), not a falsified one. The p2 pass verified the first claim with a probe, but a probe in a review record is not a derivation in the artifact.

The repair is a derivation, not a rewrite. Add to the 1454-1477 fence `$ awk 'NR>=19364 && NR<=19878 && /^    (async )?def /{print NR": "$0}' rebalancer/execution.py` with its two output lines. Add the same line over `NR>=22849 && NR<=23421`, which prints only `22849`. `awk` is on the validator's allowlist.

### F-2 — MINOR — The cites the p2 repair added to FR-S325-14 (`:10620-10623`) and the `10630` end of `10619-10630` have no anchor

sections: 7

The anchor fences at 1483-1555 now carry 10618, 10619, 10625 and 10626. Nothing carries the "gas fields error" warning at `:10620-10623`. The p2 repair of part 6 (`requirements-repair-p2.md` 6.md#F-1) introduced that cite and derived line 10621 in its own record, but the derivation never reached prd.md's fence. The `10630` end of the pinned structure `execution.py:10619-10630` is also unanchored.

Both cites are true today (`sed -n '10615,10632p'`, Probes). The gap is drift exposure only: a later edit that moves those lines would not fail the fence replay.

The repair is to add one line to the 1483-1555 fence, `$ sed -n '10619,10630p' rebalancer/execution.py`, with its output. That anchors both the range and the warning.

## Shard: part 8

# Adversarial review -- s325 requirements subject, pass 3, part 8/9 (prd ### Operator decisions)

shard: 8/9 prd prd ### Operator decisions


Scope: `_bmad-output/planning-artifacts/prd.md` lines 1564-1667. This covers `### Operator decisions`: the 17-line answer fence, D-S325-1 to D-S325-15, OQ-4, and D-S325-16 through its derived fence. No divergence: 0 CRITICAL overall and 0 in prior scope. The verdict is MET at 0 CRITICAL, 0 MAJOR and 0 MINOR. It is advisory, since the merge recomputes the pass verdict.

## Findings

(none)

## Prior-pass findings (p2 shard 8), repair status

- p2 F-1 (MINOR, D-S325-6 option reach "2 reads total inside the chunked span"): **repaired**. The p2 repair's only change in this range (`git diff -U0 8819e8fd8 8031f92f6 -- prd.md`, hunk `@@ -1594 +1616 @@`) replaced it with "at most 2 reads per renew (FR-S325-14)". That text agrees with the adjudicated cells: all-fail cache-miss = 2 then the refusal, fail-then-succeed = 2, success-first = 1, cache-hit = 0. It also no longer places `_build_gas_fields` (`:17835`, outside `[6013, 12296)`) in the chunked span.
- The p1 F-1..F-5 repairs, which p2 recorded as repaired, were re-checked against the current bytes and still hold (locators below).
- The p2 merged verdict was not `DIVERGENT_HARD_BLOCK`; this shard is not a verification pass.

## Probes run (no finding)

- `scripts/ai-dlc/validate-artifact-derivations.sh prd.md` printed `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD`. `prd.md` is unmodified in the working tree. Each fence in range was also run by hand, and each matched its recorded output exactly:
  - the 17-pattern answer fence (9498 through 9685);
  - the D-S325-1 span fence (19364 / 19683 / 19840 / 20604);
  - the OQ-4 fences (`^offramp:` count 0; `api.py` 4539 and 4548);
  - the D-S325-16 Gap-clause count (1).
- Pin span for D-S325-1: `test_245_4_no_sweep_guarantee_recovery.py` states the hash range as `[_execute_sweep, execute_compound)`, which matches the PRD's 19364 to 20604. Both inserts sit inside it. `_post_verify` is defined at `:19878`, after both inserts.
- Pin span for D-S325-8: the chunked range is `[_execute_layer_chunked, _execute_burn)`, which is `:6013` to `:12296`.
  - `:11904` (`str(ref) == "no gas ceiling configured"`) and the D-S325-6 fallback at `:10619` both sit inside it, so "one re-capture shared with D-S325-6's edit" holds.
  - `git grep -nE '^[A-Z_]+_SHA256 *=' -- rebalancer/tests` finds only `EXECUTE_LAYER_CHUNKED_SHA256` and `EXECUTE_SWEEP_SHA256`. `_build_gas_fields` (`:17835`, the inner fallback at `:18051`) is therefore under no pin, and no second re-capture is needed.
- Answer locators on `operator-answers-history.md`:
  - `:3359` reads "Stage-only, router later" (entry 2026-10-04T20:23:56Z).
  - `:7248` is lead question text containing "Base stays disabled until you enable it". `:7253` reads "Push, PR, merge (Recommended)" (entry 2026-11-08T03:23:47Z).
  - `:9707` "On-chain read only", `:9718` "Enable + allowlist" (entry 2026-12-01T23:07:32Z, matching the brief's locked OQ-4 locator), `:9740` "Body omits it".
  - Every operator attribution in range carries a verbatim quote and a locator.
- Code cites, re-read this pass:
  - `config.py`: `:226-238` (`chain_value`; an absent key, or an empty one on a non-matic chain, raises `ConfigError`); `:257`; `:374` and `:382` (enum `["token0", "token1", None]`).
  - `config.py:1024`, `:1033` and `:1042` (`_validate_offramp_address`: early return on empty, zero-address refusal, skip when `eth_utils` is absent). The D-S325-11 claim that a wrong value passes the validator holds.
  - `execution.py`: `:24083-24085` (the `or` short-circuit, resolved before the lock acquires at `:24128`/`:24136`); `:24108` (`if stable_token is None:`); `:24150-24154` (`two_hop_mode`); `:24158` (`_V3_SWAP_ROUTER` Polygon constant; `:24160` reads `offramp.v3_swap_router_address` first); `:24308-24310` (TWO-HOP comment).
  - `config/rebalancer-base.yaml:12-14` (ETH/TEL, token0 zero address) and `:37` (quoter `0x3d4e...B76a`). `config/rebalancer.yaml:296` is the only `destination_address`, `0xF0E1...3A3B`.
  - `ConfigEditor.jsx:466` is the `BASE_DEAD_GLOBAL_PATHS.filter` line. `pipeline-snapshot-history.md:77` records the 05:50:29Z DELETE of row 25675.
- Two-hop and route facts agree with the locked D-S325-17 and the Tier-2 no-router-key decision:
  - USDC on Base equals neither pool token, so `two_hop_mode` is True.
  - D-S325-14's native-zero leg-2 input agrees with "the leg-2 input is native ETH".
  - The Polygon router default is stated only as an input to the architecture step's route decision.
- SPEC twin, checked against D-S325-11..15, D-S325-18 and OQ-4: `SPEC.md:134-137` (OQ-1..OQ-4) and `:39-40` (allowlist under OQ-4) carry the same values, decision ids and the `:9718` locator. No alignment landed in one file only.
- Observation, not filed. D-S325-16's option reach says the Gap clause "stands in the FR-S325-4 text (the Gap paragraph preceding the FR-S325-4 entry)". The Gap paragraph is `prd.md:1215` and the FR-S325-4 entry is `:1403`, so it is a separate paragraph 188 lines earlier, not text inside the entry. The parenthetical names the right paragraph and the fence proves the clause exists once. p2 probed this locator and cleared it, and no graded predicate depends on the wording, so a remediator edit here would be churn.

## Shard: part 9

# Adversarial review — s325/requirements-adversarial-p3 — shard 9/9

shard: 9/9 prd prd ### Operator decisions


0 CRITICAL (0 prior-scope), 0 MAJOR, 0 MINOR. There is no divergence and the part holds.

Scope: `_bmad-output/planning-artifacts/prd.md` lines 1668-1729. That range holds:
- D-S325-17, with its fence and the live-config paragraph;
- D-S325-18;
- D-S325-19;
- Research Findings;
- the Capability map.

## Prior-pass findings (requirements-p2/9.md)

The p2 shard 9 recorded zero findings, so there is nothing to verify as repaired.

The p2 repair commit (`8031f92f6`) left this part's text alone. `git diff 8031f92f6~1 8031f92f6 -- prd.md` has no hunk past old line 1594, and this part was old lines 1646-1707. The text moved down by 22 lines because of insertions above it.

The SPEC did change since p2: p2 notarized it at `ffb80973…` and it is now `42d40f00…`. So the Capability map's cross-reference to the SPEC was derived again below and not carried forward from p2.

## Probes run (not findings)

- **Derivations.** `scripts/ai-dlc/validate-artifact-derivations.sh _bmad-output/planning-artifacts/prd.md` printed `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD.` This covers:
  - the D-S325-17 fence (the capture-file greps, the labelled `config/rebalancer-base.yaml` / `rebalancer/config.py` read, and the s324 allowlist count and lines);
  - the D-S325-18 and D-S325-19 fences;
  - the Research Findings fence (OQ count 4, answered 4, memlog `(question)` 3).
- **Fence inputs are tracked.** `git ls-files` lists all four:
  - `_bmad-output/implementation-artifacts/s325/base-live-config-read-2026-12-01.txt`
  - `_bmad-output/planning-artifacts/s324/base-allowlist-live-read.md`
  - `config/rebalancer-base.yaml`
  - `rebalancer/config.py`
- **Capability map against the current SPEC §Capabilities.** The LR set of each CAP block was extracted from `SPEC.md` (lines 22-104). Every pair the PRD states matches:

  | CAP | LRs in the SPEC |
  |---|---|
  | CAP-1 | intent {1,2}, body adds {20} |
  | CAP-2 | {6,19,20,21} |
  | CAP-3 | {3,4,5,18} |
  | CAP-4 | {3,8,15} |
  | CAP-5 | {9} |
  | CAP-6 | {7,10} |
  | CAP-7 | {11} |
  | CAP-8 | {12} |
  | CAP-9 | {14} |
  | CAP-10 | {16,17} |

  - `LR-S325-13` appears only at `SPEC.md:114`, under `## Constraints`, in no CAP. That matches "carries no capability".
  - The FR `(CAP-n)` tags at prd.md:1394-1418 cover all 16 FRs and match the map's FR lists.
- **Operator-answer locators**, all in `_bmad-output/operator-answers-history.md`:
  - `:9707` reads "On-chain read only".
  - `:9729` reads "You already have this value. We perform swaps on Base network with the rebalancer and other sweeps functions." (the line has a trailing space).
  - `:9740` reads "Body omits it".
  - `:9751` reads "Predicate, no number".
  - `:9718` reads "Enable + allowlist".
- **Code cites.**
  - `rebalancer/execution.py:25311` / `:25314` hold the `0x414bf389` selector, inside the cited `:25307-25314`.
  - `:25317` holds `# tokenIn = WETH`.
  - `:24160` holds the `v3_swap_router_address` fallback.
  - `scripts/test-aws-smoke.sh:3979-3981` is the padded `Overall:` echo with the `SKIPPED` suffix branch.
  - `:3983-3984` is the `Retries (Check 6)` line, printed only when `SMOKE_RETRY_COUNT -gt 0`.
- **The "no other router" claim.**
  - The `chains.base keys` list in the capture (line 17) holds `swap_router_address`, `swap_router_kind`, `v3_quoter_v2_address` and `v4_quoter_address`, and no other router-type key.
  - `uniswap_router: {}` is at line 16.
  - The claim holds on the captured key set.
- **Escalation anchors**, in `docs/escalations/pending.md`:
  - `[S325-BASE-ROUTER-EXISTING-VALUE]` is at `:7264`, with its raw-capture pointer at `:7268`.
  - `[S325-ROUTER-KEY-IN-PUT]` is at `:7270`, status DECIDED_AUTONOMOUSLY Tier 2.
  - `[S325-COUNTER-PREDICATE-CLOSE]` is at `:7278`.
- **Twin alignment of the D-S325-19 predicate.** The same three conjuncts appear in D-S325-19 (prd.md:1706), FR-S325-12 (prd.md:1415) and SPEC CAP-8 (SPEC.md:82):
  - a full-profile run whose PASS verdict has no `SKIPPED` suffix;
  - Check 6 run;
  - no `Retries (Check 6)` line.

  This is consistent with the lead's adjudication (2).
- **The OQ-4 cross-reference.** Research Findings points to "the OQ-4 entry under Operator decisions". That entry exists at prd.md:1650 and reads "Enable + allowlist" (`:9718`).
- **Advisor.** The second advisor call, before this final rewrite, returned a rate-limit error. I continued without it, as the contract allows.

## Findings

None. The part holds at p3.

## Shard: cross-part

# Adversarial review p3 -- sprint 325 requirements subject -- cross-part shard

shard: cross/9 g1/1 1 2 3 4 5 6 7 8 9


Summary: findings_critical_prior_scope 0 (no CRITICAL); 2 blocking MAJOR, both cross-file twin gaps, within the exit ceiling; MET.

## Findings

### F-1 — MAJOR — The p2 CAP-6 forced-lane repair landed in the SPEC only; FR-S325-9, its PRD twin, still lets the real-index test sit on a `db_required` harness that every default run skips

sections: 1, 6

quote: SPEC: THE new test file SHALL join the forced `PYTEST_AUDIT_DB_REQUIRED=1` lane of `scripts/ci-local.sh`
quote: prd: they run against the real partial-unique index `idx_sweep_pending_tx_active`, and the pre-fix RED is the unique violation at one of the two inserts

The p2 part-1 F-1 repair (requirements-repair-p2.md, shard 1.md F-1) added a clause to SPEC CAP-6 (`SPEC.md:69`). Because `rebalancer/tests/conftest.py:154-167` skips every `db_required` test unless `PYTEST_AUDIT_DB_REQUIRED` is set, the new test file must join the forced lane of `scripts/ci-local.sh` (`:759-770`), in both its file list and its skip-fails check. FR-S325-9 (`prd.md:1412`) is the PRD twin. It requires the same real-index harness ("they run against the real partial-unique index `idx_sweep_pending_tx_active`") but carries none of that clause: `PYTEST_AUDIT_DB_REQUIRED`, `db_required`, `ci-local.sh` and "forced" all have 0 hits in the Sprint 325 section of `prd.md` (the `grep -n -o -E` over both files hits only `SPEC.md:69`). Neither the p2 serial lane nor the render single mentions it (0 hits for `db_required|forced|1412|FR-S325-9` in `requirements-serial-repair-p2.md` and `requirements-render-repair-p2.md`).

This is the same class as the p2 cross F-1 (the CAP-8 conditional fixture that landed in the SPEC only). A story built from FR-S325-9 writes a `db_required` real-index test, and the plain `pytest rebalancer/tests` run, the gate's default, reports it SKIPPED. Its six RED-first fixtures then never run in CI, and FR-S325-9 reads green with no evidence behind it. Tree read this pass: `conftest.py` calls `pytest.skip("db_required: ...")` when the env var is unset, and the `ci-local.sh` forced lane (`:759-770`) lists exactly three files today (`test_s321_two_instance_independence.py`, `test_s322_1_organic_predicate.py`, `test_s324_1_4_close_predicate.py`). Not CRITICAL: the SPEC is the canonical contract and carries the SHALL, so a story graded against CAP-6 is held to it.

Repair: carry the SPEC CAP-6 forced-lane sentence into FR-S325-9 beside "they run against the real partial-unique index", with the same two cites. This adds no mechanism, because it copies a requirement the canonical contract already imposes.

### F-2 — MAJOR — The SPEC's PUT-scope constraint lists the values the PUT carries "only", and the list leaves out `offramp.enabled: true` and the allowlist edit, which CAP-2, FR-S325-2 and the PRD's own Out-of-scope twin all put in the PUT

sections: 1, 5, 7

quote: SPEC: the PUT carries only the operator-supplied or operator-adjudicated values below
quote: SPEC: Adjudicated values the PUT carries (carried, not re-litigated)
quote: SPEC: and `offramp.enabled: true` (without which the press returns `offramp_disabled`)
quote: prd: and the `offramp.enabled` key (OQ-4) being written only by FR-S325-2's agent-fired PUT

`SPEC.md:110` says the PUT carries "only the operator-supplied or operator-adjudicated values below". `SPEC.md:111` then lists them: `offramp.destination_address`, `offramp.settlement_token` and the `offramp_token`/`stable_token` = `token0` binding, with the quoter key omitted. `offramp.enabled` is named as an operator-owned value on `:110` itself but is absent from the list. So is the Base `contract_allowlist` edit, which the OQ-4 answer ("Enable + allowlist", `operator-answers-history.md:9718`) lets the PUT carry. The same SPEC requires both in the PUT: at `:36` the body writes `offramp.enabled: true`, and `:39`/`:40` allow the PUT to carry the allowlist edit. The PRD twin of the constraint, Out of scope (`prd.md:1561`), was updated for OQ-4 and names "the `offramp.enabled` key (OQ-4)" among the values only FR-S325-2's PUT writes. FR-S325-2 (`prd.md:1401`) stages `offramp.enabled: true` and the allowlist edit. Only the SPEC constraint was not carried forward.

Consequence: a PUT-body check graded on `SPEC.md:110-111` finds a correct staged body, one carrying `offramp.enabled: true` and possibly the allowlist edit, outside the "only ... below" set. A stager reading the constraint as the whitelist omits `offramp.enabled`, and the press then returns `offramp_disabled`. Not CRITICAL: CAP-2's own read-back (`:37`, `offramp.enabled` equals `true`) catches the omission before any press, so no wrong behaviour ships. The defect is an AC and a constraint of the same contract that cannot both be satisfied as worded.

Repair: add `offramp.enabled: true` (OQ-4) and the Base `contract_allowlist` edit when needed (OQ-4, CAP-2) to the `SPEC.md:111` list, matching `prd.md:1561`. This is a correction of an enumeration, not new mechanism.

### F-3 — MINOR — CAP-3 seeds both reads empty; FR-S325-4 seeds only the predicate read and asserts that the companion read is therefore empty, which does not follow

sections: 1, 5

`SPEC.md:50`: "The empty-read fixture seeds both the non-HODL predicate read and its companion read with no matching row (an empty row-set from both)". `prd.md:1403`: "seeds the non-HODL predicate read with no matching row (an empty row-set, so the companion read is empty too)". The companion read is the predicate with its `status` and `transfer_tx_hash` terms dropped, so it is a superset. An empty SUCCESS-only read does not make the companion read empty: a FAILED or PARTIAL row leaves the first empty and the second not. A fixture author working from FR-S325-4 who mocks the two reads separately can leave the companion read unseeded. The SPEC wording is the correct one. Repair: replace the PRD parenthetical with the SPEC's "seeds both ... (an empty row-set from both)".

### F-4 — MINOR — SPEC Assumptions makes the quoter an entry condition "only for the two-hop shape"; the tree resolves it for every Base offramp, as D-S325-13 and CAP-2 both treat it

sections: 1, 8

`SPEC.md:130`: "The V4 same-pool venue quotes through its V4 quoter, so the quoter value is an entry condition only for the two-hop shape." The tree resolves the quoter unconditionally. In `execute_offramp_sweep`, lines `24083-24085` run before the `if hodl:` at `:24087` and before the `two_hop_mode` selection at `:24150`, and the comment at `:24078-24082` says a missing key "makes chain_value raise ConfigError here" on every chain. D-S325-13 (`prd.md:1646`) says the same: "for every Base offramp when no `offramp.v3_quoter_address` is set". CAP-2 (`SPEC.md:41`) and FR-S325-2 hold the PUT on a failed quoter read whatever the route shape. A single-hop V4 shape therefore still needs the quoter to resolve unless the architecture moves that resolution. No AC changes, because CAP-2 already gates unconditionally. Repair: cut "so the quoter value is an entry condition only for the two-hop shape", or say that the tree resolves the quoter for every offramp at `:24083-24085` unless the architecture moves it.

## Probes run (no finding)

- Derivations: `scripts/ai-dlc/validate-artifact-derivations.sh _bmad-output/planning-artifacts/prd.md` printed `OK: 71 derivation(s) in 16 block(s) across 1 file(s) reproduce at HEAD`. The 16 blocks are the Sprint 325 section's fences (at 1217, 1260, 1281, 1310, 1330, 1422, 1454, 1483, 1567, 1594, 1652, 1664, 1671, 1701, 1708, 1717), so none of the re-renders left a fence stale.
- Operator citations: `operator-answers-history.md` lines 9707 "On-chain read only", 9718 "Enable + allowlist", 9729 "You already have this value. ...", 9740 "Body omits it", 9751 "Predicate, no number", 9762 "Every read incl. feeHistory" and 9773 "Refusal may trigger the fallback" all read as both files cite them. The SPEC (OQ-4 at `:137`) and the PRD (Summary `:1209`, NFR-S325-3, FR-S325-2, OQ-4) cite the same `:9718`.
- CAP-10 / FR-S325-14 twin (against the lead's adjudication (1)): both carry the same four cells, the same first-read-is-`eth_feeHistory` unit, the fallback as a single `eth_gasPrice` read with `retries=0`, and the inner 18051 legacy read "removed or scoped for the renew call". Tree: `_read_capped_gas_price_wei` loops `range(retries + 1)` (`:17811`), so `retries=0` is one read and `retries=-1` empties the loop and raises `GAS_PRICE_READ_FAILED` without reading (`:17819-17821`), as FR-S325-14 says. The `eth_feeHistory` success path issues no `eth_gasPrice` (`:17945-18037`), so the success-first cell is 1 read. `_rpc_call` (`:20588-20598`) has no internal retry. The renew shape is at `:10617-10630` as cited.
- CAP-8 / FR-S325-12 / D-S325-19: the predicate wording matches in all three. `scripts/test-aws-smoke.sh:3977-3984` prints the padded `Overall:` line, the `SKIPPED` suffix branch and the conditional `Retries (Check 6)` line. The status-400 conditional (p2 cross F-1) now reads the same in `SPEC.md:87` and `prd.md:1415`.
- CAP-1 / FR-S325-1: the trace parenthetical "(any approval or wrap, each swap leg, and the transfer)", the decoded swap `to` `0x8b61...`, the Polygon-default control and the per-leg quoter clause read the same in `SPEC.md:25,30` and `prd.md:1396,1400`. The p2 cross F-2 location-clause deletion holds at `SPEC.md:31`. The `0x414bf389` selector is at `execution.py:25311/25314`.
- CAP-2 / FR-S325-2 / NFR-S325-3: in both files the running-image read-back names CAP-1's and CAP-6's merge commits (FR-S325-1/-9), the allowlist is checked in the read-back after the PUT, the body carries no router key, and the pre/post resolving-quoter equality and the case-insensitive byte-equal compares are present.
- CAP-6 / FR-S325-9 case tables: unresolved = S237-1 skip cells, in-mempool refuses, `0x0` marks reverted and refuses its own send, after-reverted proceeds, evicted past 500 blocks proceeds, and a by-hash failure past the threshold refuses. These match. The embedded callers `_run_pipeline` (4834) and `_run_compound` (21096) are confirmed by their enclosing defs. The only gap is F-1.
- CAP-7 / FR-S325-11: "no row" in both (the p2 cross F-4 reword holds).
- Capability map (`prd.md:1728`) against the SPEC CAP intents' LR cites: consistent.

## Prior-pass cross findings (p2) re-verified

- p2 cross F-1 (CAP-8 conditional into FR-S325-12): repaired (`prd.md:1415`).
- p2 cross F-2 (CAP-1 location clause): repaired (`SPEC.md:31`).
- p2 cross F-3 (span parenthetical): repaired (0 hits in `prd.md`).
- p2 cross F-4 (FR-S325-11 reword): repaired (`prd.md:1414`). This is my own read of the bytes; the lane's record was not taken as evidence.
- The p2 part-1 F-1 forced-lane repair is partially repaired across the twins: see F-1.

<!-- SKILL_INVOCATION_PROVENANCE v1
skill: ai-dlc-adversary-review
invoked_at: 2026-12-02T08:39:01Z
tool_use_id: toolu_CbTfwKpFwA3kbFRQcTpEq-_M
shard_tool_use_ids: 1=toolu_ie-mcC5wwSpRcN1-RAHUjj4K 3=toolu_9hfdAhLETKJDDi4dVAnY0rSd 4=toolu_GyclQ9lhP32Oh_-XtwTGPbkV 5=toolu_fQ4yUlEQ11Lnz_CnX6X96vP4 6=toolu_r0hzWeOK5VwNspfurM_7te_b 7=toolu_Hj2pGAn-4r1lPuQx8DPHF4oM 8=toolu_43sQ8OFmo5b9Es3BxDg4KXkp 9=toolu_nh_LNBn80yC0qtxLS8Cm5U45 cross=toolu_CbTfwKpFwA3kbFRQcTpEq-_M
mode: subagent
lead_role: requirements.md
artifact: _bmad-output/planning-artifacts/s325/requirements-subject.md
artifact_sha: SPEC@42d40f001356e051236143f4f067a098a3f641532280c59feb0c3f57cac90552 prd@567c79de4adba74f8ac488b2bbb045b0510124e03702e18c0c698d582dc524ce
part_sha: 1=42d40f001356e051236143f4f067a098a3f641532280c59feb0c3f57cac90552 2=86c78de9b730cdba2cd583ccb771f5c3a3b08b98d63f86b2a6bdf17eec845b2d 3=c60410355e5115dcb45c7c290b82fdb39583538472870f4e6f9b00a7c1615af2 4=53e6162d7628f873c57098bd25e275e9c55f1fde10497f2497656e0193ff2d5c 5=ff029ce2ad16a2b9db9150b7b3b7f65f96777b9cdf08f5e50a6bd3db5e99ee8b 6=6e1b1a39577f8c876776cf01b2fa3747986df022a8fc54e06df350d228ffce88 7=67034bc856ff2b5961e66541a2fd71ae866756f6881de79c60e6c74e0f591a76 8=5a517ce48cc076f1760d19b90857e4e33cbefa9ebbefbcd3e0e3ddc01735ac64 9=81c114fb957b29fa864db1fa4997f2bc1dc3c46b13a0fc6451eee2c5201c31cb
part_run: 6,7;8,9
findings_critical: 0
findings_critical_prior_scope: 0
findings_major: 4
findings_major_underived: 1
findings_major_repair_introduced: 0
findings_major_unjoined: 0
findings_minor: 9
shard_set_derived_from: requirements-adversarial-p2.md
verdict: EXIT_CONDITION_MET
SKILL_INVOCATION_PROVENANCE_END -->
