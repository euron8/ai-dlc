# requirements-party-serial repair — sprint 325, pass 1 (joined from 2 shard records)

Joined by join-remediator-shards.sh from _bmad-output/planning-artifacts/s325/shards/requirements-party-serial-repair-p1; window 2026-12-01T21:54:29Z .. 2026-12-01T22:09:57Z;
every file under _bmad-output outside _bmad-output/planning-artifacts/s325/shards/ and _bmad-output/planning-artifacts/s325/rounds/ was written by exactly one agent in that window.

<!-- shard: lane-1.md -->
# Requirements party repair, serial round 1, lane 1 (prd.md)

- artifact: _bmad-output/planning-artifacts/prd.md
- artifact_sha_before: f208e9147e00717b54ec3a93db27df5f326a0f63c39e5b521eae8c32c65277de
- artifact_sha_after: e66be5bf278740a158c43a6d89ee4248fb0279b4dd33366007f0f28fe23e69f8
- advisor: called
- derivations: replayed 33

Lane 1 edits only `_bmad-output/planning-artifacts/prd.md`. The before sha is the round-one join's after sha for prd (`prd@f208e914...`), equal to the disk sha before my first edit. The validator on prd.md before my edits reported one STALE fence (the SPEC's OQ count, now 4), repaired below. The seat files `requirements-architect-2.md` and `requirements-architect-5.md` were run through the validator: architect-5 reproduces (12 derivations); architect-2 reports 4 STALE, all in cites of the pre-repair prd bytes (prd line numbers) that this record re-derives where a finding depends on them.

## Escalations of the round-one parts

### A-F1-esc — MAJOR
- source: requirements-architect-3.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374
- closes: 3.md A-F1-esc — MAJOR
- derivation:

```derived
$ grep -n -o -F -e 'D-S325-12, D-S325-14: `offramp_token`/`stable_token` = `token0`' _bmad-output/planning-artifacts/prd.md
1374:D-S325-12, D-S325-14: `offramp_token`/`stable_token` = `token0`
```

- claim now asserted: FR-S325-2 cites D-S325-14 for the staged stable-side binding (`token0`); FR-S325-1 already cites it, so both FRs carry the locked binding.

### A-F2-esc (edits applied) — MAJOR
- source: requirements-architect-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1213, 1376
- derivation:

```derived
$ grep -n -o -F -e 'plus the operator'"'"'s Coinbase deposit record) shows the deposit credited' -e 'the operator'"'"'s Coinbase deposit record is named in the close record as operator-side corroboration only' _bmad-output/planning-artifacts/prd.md
1213:plus the operator's Coinbase deposit record) shows the deposit credited
1376:the operator's Coinbase deposit record is named in the close record as operator-side corroboration only
```

- claim now asserted: the Success signal carries the SPEC's current success line; FR-S325-4 names the operator's Coinbase deposit record as operator-side corroboration and does not make it the acceptance predicate. These two edits are applied; whether that satisfies LR-S325-4's "deposit credited" is the next entry's open decision.

### A-F2-esc — MAJOR
- source: requirements-architect-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1215 (escalated)
- supersedes: 3.md A-F2-esc — MAJOR
- derivation: n/a (no factual claim)
- claim now asserted: the Gap paragraph states that the on-chain Transfer-log read "is not sufficient: it passes whether or not Coinbase credits the deposit", yet LR-S325-4 (locked) requires a row-level read of "deposit credited". Which reading satisfies the locked requirement is the lead's or operator's call, and the SPEC's wording is not a ruling (its success line reads the Transfer log and the deposit record together; FR-S325-4 as written has the record as corroboration only). Option 1 (the current text): acceptance is the on-chain read, the deposit record is corroboration; a transfer Coinbase does not credit stays green. Option 2: the operator's Coinbase deposit record is required alongside the receipt read; a non-credit goes RED, and the evidence is operator-supplied but is not an operator statement alone. Option 3: a Coinbase-side read independent of the sender (an account or deposit API read); a non-credit goes RED, and it is a new AC. No recommendation (LR-S325-4 is locked).

### A-F3-esc — MAJOR
- source: requirements-architect-3.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374
- closes: 3.md A-F3-esc — MAJOR
- derivation:

```derived
$ grep -n -F -e '## 2026-12-01T06:30:29Z -- AskUserQuestion' -e 'Confirmed for USDC on Base' _bmad-output/operator-answers-history.md
9666:## 2026-12-01T06:30:29Z -- AskUserQuestion
9677:## 2026-12-01T06:30:29Z -- AskUserQuestion
9685:Confirmed for USDC on Base
$ grep -n -o -F -e 'heading at `:9677`, answer at `:9685`' _bmad-output/planning-artifacts/prd.md
1374:heading at `:9677`, answer at `:9685`
```

- claim now asserted: the confirmation's timestamped record is the `2026-12-01T06:30:29Z` entry (heading `:9677`, answer `:9685`), cited in FR-S325-2 as the entry condition's record (the finding's Option 2, D-S325-15 as recorded); a press-time re-confirmation beside LR-S325-5's re-read (Option 1) is not added, since it would add an AC.

### A-F5 — MINOR
- source: requirements-architect-3.md#F-5
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374, 1596
- closes: 3.md A-F5 — MINOR
- derivation:

```derived
$ sed -n '24083,24085p' rebalancer/execution.py
        v3_quoter_addr: str = (
            offramp_cfg.get("v3_quoter_address") or chain_value(self._cfg, "v3_quoter_v2_address")
        )
$ sed -n '233,238p' rebalancer/config.py
    chain = active_chain_context().chain
    block = ((cfg or {}).get("chains") or {}).get(chain) or {}
    val = block.get(key)
    if val is not None and (val or chain == "matic"):
        return val
    raise ConfigError(f"chains.{chain}.{key} is not configured")
```

- claim now asserted: FR-S325-2 records the resolving quoter from a live GET before the PUT and holds the PUT when neither `offramp.v3_quoter_address` nor `chains.base.v3_quoter_v2_address` resolves; D-S325-13's reach is corrected from "chains key absent goes RED" (which would false-RED when `offramp.v3_quoter_address` is set) to the `or` short-circuit at `:24083-24085`.

### D-F2-esc — MINOR
- source: requirements-dev-3.md#F-2 requirements-tea-3.md#F-3
- disposition: repaired
- edit: n/a (already landed by the round-one part 6 and 7 repairs)
- closes: 3.md D-F2-esc — MINOR
- derivation:

```derived
$ grep -n -o -E 'D-S325-14 and D-S325-15 are the two follow-up questions|All fifteen are answered|^- \*\*D-S325-1[45] ' _bmad-output/planning-artifacts/prd.md
1525:D-S325-14 and D-S325-15 are the two follow-up questions
1525:All fifteen are answered
1588:- **D-S325-14 
1591:- **D-S325-15
$ grep -c -F -e 'unanswered and owed' -e 'owed to the operator before FR-S325-2' _bmad-output/planning-artifacts/prd.md
0
```

- claim now asserted: the Operator decisions section defines D-S325-14 and D-S325-15 and says all fifteen are answered; the "unanswered and owed" wording is gone (count 0).

### T-F2-esc — MAJOR
- source: requirements-tea-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1215 (escalated)
- supersedes: 3.md T-F2-esc — MAJOR
- derivation: n/a (no factual claim)
- claim now asserted: part (b), a Coinbase-side credit read from a source independent of the sender, is the same open decision as A-F2-esc: Option 1 (the current text, the deposit record as corroboration; a non-credit stays green), Option 2 (the deposit record required alongside the receipt read; a non-credit goes RED), Option 3 (an independent Coinbase-side read; a non-credit goes RED, a new AC). The edits applied toward it are those of the A-F2-esc (edits applied) entry. No recommendation (LR-S325-4 is locked).

### T-F3-esc — MINOR
- source: requirements-tea-3.md#F-3
- disposition: repaired
- edit: n/a (same landed fix as D-F2-esc)
- closes: 3.md T-F3-esc — MINOR
- derivation: n/a (see D-F2-esc's grep: D-S325-14/-15 defined, no "unanswered" wording)
- claim now asserted: the Operator decisions section is reconciled with the Summary's D-S325-11 to -15.

### T-F4 — MINOR
- source: requirements-tea-3.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1388
- closes: 3.md T-F4 — MINOR
- derivation:

```derived
$ grep -n -o -F -e 'An offline fixture per named failure' -e 'the record states the retries absorbed beside the clean count' _bmad-output/planning-artifacts/prd.md
1388:An offline fixture per named failure
1388:the record states the retries absorbed beside the clean count
```

- claim now asserted: FR-S325-12 requires one offline fixture per named failure (or one when the capture shows a shared signature), RED through the current wrapper and GREEN through `_get`'s default, so the root-cause claim can fail apart from the counter; the record states retries absorbed beside the clean count; LR-S325-12 and D-S325-5 are unchanged (an absorbed retry still counts clean; "GREEN without a retry" was not adopted because Option D relies on `_get`'s default retries).

### 6.md F-2 — MAJOR
- source: requirements-architect-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374
- closes: 6.md F-2 — MAJOR
- derivation: n/a (same edit and grep as A-F1-esc: FR-S325-2 cites D-S325-12 and D-S325-14)
- claim now asserted: FR-S325-2 attributes the binding to D-S325-11, -12 and -14.

### 6.md F-1 (dev-6) — MAJOR
- source: requirements-dev-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1520
- closes: 6.md F-1 — MAJOR
- derivation:

```derived
$ grep -n -o -F -e 'derived from the live Base config at the PUT and read as FR-S325-2' -e 'its value is an entry condition' _bmad-output/planning-artifacts/prd.md
1520:derived from the live Base config at the PUT and read as FR-S325-2
```

- claim now asserted: the Out of scope line no longer says "its value is an entry condition"; it says the quoter is derived from the live config at the PUT and read as FR-S325-2's entry condition, never written by a story.

### 6.md F-1 (tea-6) — MAJOR
- source: requirements-tea-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1367
- closes: 6.md F-1 — MAJOR
- derivation:

```derived
$ grep -n -o -F -e 'so they enter the two-hop branch' -e 'a Base fixture that leaves `settlement_token` unset or equal to a pool token passes while testing the wrong branch' _bmad-output/planning-artifacts/prd.md
1367:so they enter the two-hop branch
1367:a Base fixture that leaves `settlement_token` unset or equal to a pool token passes while testing the wrong branch
```

- claim now asserted: FR-S325-1's own text states the offline `chain: base` tests carry the adjudicated values and enter the two-hop branch (`two_hop_mode`, `execution.py:24150-24154`, derived under D-S325-12), and that an unset or pool-token `settlement_token` fixture is not route evidence.

### 7.md F-1 (line 1352) — MAJOR
- source: requirements-pm-7.md#F-1
- disposition: repaired
- edit: n/a (already landed by part 6's rewrite of the Operator decisions preamble)
- closes: 7.md F-1 (line 1352) — MAJOR
- derivation: n/a (see D-F2-esc's grep: `All fifteen are answered`, `unanswered and owed` count 0)
- claim now asserted: the Operator decisions preamble says D-S325-11 to -15 are answered.

### 7.md F-1 (tea, FR-S325-2 AC) — MAJOR
- source: requirements-tea-7.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374
- closes: 7.md F-1 (tea, FR-S325-2 AC) — MAJOR
- derivation:

```derived
$ grep -n -o -F -e 'it passes only when the read-back `offramp.destination_address` equals `0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B`' -e 'a case-insensitive byte-equal compare, and `offramp_token`/`stable_token` equal `token0`' _bmad-output/planning-artifacts/prd.md
1374:it passes only when the read-back `offramp.destination_address` equals `0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B`
1374:a case-insensitive byte-equal compare, and `offramp_token`/`stable_token` equal `token0`
```

- claim now asserted: the FR-S325-2 readback passes only on the locked literals (Option (a), the values LR-S325-19 and -20 already lock and D-S325-11, -12 and -14 already state as byte-equal compares), so a wrong value fails it; no locked value changes.

## CROSS items

### requirements-architect-2.md#F-1 — MAJOR
- source: requirements-architect-2.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1198, 1199, 1211
- derivation:

```derived
$ grep -n -o -F -e 'NFR-S324-2 (byte-guard' -e 'NFR-S324-3 (operator seams)' -e 'shows no change to any `*_SHA256*` constant' -e 'and the operator fires (Rule 916)' _bmad-output/planning-artifacts/prd-history.md
37972:NFR-S324-2 (byte-guard
37972:shows no change to any `*_SHA256*` constant
37973:NFR-S324-3 (operator seams)
37973:and the operator fires (Rule 916)
$ grep -n -o -F -e 'NFR-S323-2 (byte-guard invariant, with two authorized exceptions)' -e 'No edit touches the bytes behind `EXECUTE_SWEEP_SHA256`' -e 'NFR-S323-5 (deploy and operator seams)' -e 'are operator actions (LR-S323-20, LR-S323-21, Rule 916)' _bmad-output/planning-artifacts/prd-history.md
37740:NFR-S323-2 (byte-guard invariant, with two authorized exceptions)
37740:No edit touches the bytes behind `EXECUTE_SWEEP_SHA256`
37743:NFR-S323-5 (deploy and operator seams)
37743:are operator actions (LR-S323-20, LR-S323-21, Rule 916)
$ grep -n -o -F -e 'its NFR-S323-1..6 likewise stay in force' -e 'its NFR-S324-1..5 likewise stay in force' -e '(iv) The moved NFR-S324-1..5 and NFR-S323-1..6 stay in force' -e 'superseded for the Base offramp config PUT only (FR-S325-2) by LR-S325-6' _bmad-output/planning-artifacts/prd.md
1198:its NFR-S323-1..6 likewise stay in force
1199:its NFR-S324-1..5 likewise stay in force
1211:(iv) The moved NFR-S324-1..5 and NFR-S323-1..6 stay in force
1211:superseded for the Base offramp config PUT only (FR-S325-2) by LR-S325-6
```

- claim now asserted: the S323 and S324 index rows state their NFRs stay in force except where a later section supersedes a clause by name, and the Sprint 325 supersessions add (iv): NFR-S324-2's close signal and NFR-S323-2's byte-guard clause (each for the two re-captured constants, by NFR-S325-2), and NFR-S324-3's operator-fires clause with NFR-S323-5's operator-actions list to the extent it would cover that PUT (for the Base offramp config PUT only, by LR-S325-6); the other NFR-S324-3 seams are not superseded. The finding's second option (NFRs lapse) was not taken, because supersession (ii) already treats NFR-S324-2 as in force. NFR-S323-2 and -5 are named because the S323 clauses (read at `prd-history.md:37740` and `:37743`) would otherwise contradict NFR-S325-2 and LR-S325-6; NFR-S323-1, -3, -4 and -6 were not read for conflict and are only covered by the status rule.

### requirements-architect-5.md#F-1 — MAJOR
- source: requirements-architect-5.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1385
- derivation:

```derived
$ grep -n -F -e 'S237-1 AC3: Pre-sweep idempotency guard' -e 'SWEEP_TX_EVICTION_BLOCK_THRESHOLD: int' -e 'async def execute_sweep_standalone(' -e 'async def execute_offramp_sweep(' rebalancer/execution.py
677:SWEEP_TX_EVICTION_BLOCK_THRESHOLD: int = 500
22849:    async def execute_sweep_standalone(
23109:            # S237-1 AC3: Pre-sweep idempotency guard
24028:    async def execute_offramp_sweep(
$ grep -n -F -e 'Prior tx reverted — block sweep' -e 'cleared_by="idempotency_guard",' rebalancer/execution.py
23183:                                    cleared_by="idempotency_guard",
23198:                            # Prior tx reverted — block sweep. Operator must clear.
23202:                                    cleared_by="idempotency_guard",
23295:                                        cleared_by="idempotency_guard",
$ grep -n -o -F -e 'Whether S237-1 stays as the standalone pre-check or is consolidated into the in-function guard is the architecture step' -e 'marks it `reverted` and skips this run, as S237-1 does' -e '(iv) a `pending_unconfirmed` row whose receipt has status `0x0` is marked `reverted`' _bmad-output/planning-artifacts/prd.md
1385:Whether S237-1 stays as the standalone pre-check or is consolidated into the in-function guard is the architecture step
1385:marks it `reverted` and skips this run, as S237-1 does
1385:(iv) a `pending_unconfirmed` row whose receipt has status `0x0` is marked `reverted`
```

- claim now asserted: FR-S325-9 states its relation to S237-1 (standalone, outside the pin; the guard-consolidation is the architecture step's decision, ADR if both remain), adds the reverted-receipt case (mark `reverted`, skip this run, per S237-1 and `[S325-PASS1-REPAIR-ITEM3-OPEN-DECISIONS]` (q)) with a RED-first fixture (iv); the evicted case is escalated below.

### requirements-architect-5.md#F-1 (evicted case) — MAJOR
- source: requirements-architect-5.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1385 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: the evicted case (no receipt, no mempool entry, past `SWEEP_TX_EVICTION_BLOCK_THRESHOLD` = 500 blocks) is the lead's decision, because the Tier-2 decision `[S325-DECISION-CORRECTIONS]` (b) says only "an unresolved/in-mempool pending row refuses the send", which does not say whether a dropped transaction is "unresolved". Option 1: adopt S237-1's rule (mark the row `evicted`, proceed): a dropped transaction clears itself with no operator action; a transaction that is merely delayed beyond 500 blocks could be re-sent. Option 2: refuse every run: no double-send risk, but a dropped transaction blocks the sweep until an operator clears the row. Recommendation (a lead Tier-2 item, not operator-locked): Option 1, since it is the behavior S237-1 already ships and Option 2 has no exit. FR-S325-9 states the case as open and gives it a RED-first fixture once decided.

### requirements-architect-5.md#F-2 — MINOR
- source: requirements-architect-5.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1386
- derivation:

```derived
$ grep -n -o -F -e 'is not borne out by the code, so this FR does not repeat it' -e 'The order is therefore a sequencing rule, not a data dependency' -e 'the live stale row 25675 is on matic and cannot block a Base sweep' _bmad-output/planning-artifacts/prd.md
1386:is not borne out by the code, so this FR does not repeat it
1386:The order is therefore a sequencing rule, not a data dependency
1386:the live stale row 25675 is on matic and cannot block a Base sweep
$ grep -n -F -e 'await engine.execute_offramp_sweep(' rebalancer/api.py
4595:                    await engine.execute_offramp_sweep(
4702:                    await engine.execute_offramp_sweep(
$ grep -n -F -e 'CREATE UNIQUE INDEX IF NOT EXISTS idx_sweep_pending_tx_active' -e "ON sweep_pending_tx (status) WHERE status = 'pending_unconfirmed'" rebalancer/storage.py
305:    CREATE UNIQUE INDEX IF NOT EXISTS idx_sweep_pending_tx_active
306:        ON sweep_pending_tx (status) WHERE status = 'pending_unconfirmed'
```

- claim now asserted: FR-S325-10 no longer asserts "both write through `sweep_pending_tx`"; it states the code facts (every sweep_pending_tx access lies in `_execute_sweep` and `execute_sweep_standalone`, before `execute_offramp_sweep`, which is called directly from `api.py` and is no caller of `_execute_sweep`; the index is keyed on `status`, so the matic row 25675 cannot block a Base sweep) and calls the order a sequencing rule as locked. I did not assert that the Base pool sweep precedes the offramp (no grep supports it).

### requirements-architect-5.md#F-2 (LR-S325-7 rationale) — MINOR
- source: requirements-architect-5.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1386 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: LR-S325-7's own stated rationale ("the Coinbase sweep writes sweep rows through the same `sweep_pending_tx` path") is refuted by the code facts above and sits in the locked block, which this lane cannot edit. Option 1: leave LR-S325-7 as locked and let FR-S325-10 carry the corrected facts (the edit as made); the locked reason stays false in the locked block. Option 2: re-open the lock's wording by a new ruling, keeping the order. Neither option changes the order. No recommendation (locked item).

### requirements-architect-5.md#F-3 — MAJOR
- source: requirements-architect-5.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1390
- derivation:

```derived
$ grep -n -F -e 'async def _permit2_renew(' -e 'gas_fields = await self._build_gas_fields(step_gas, session_id)' -e 'gp_wei = await self._read_capped_gas_price_wei(session_id)' -e 'async def _execute_subscribe(' -e 'tx_payload["gasPrice"] = hex(await self._read_capped_gas_price_wei(session_id))' -e 'gas_price_int = await self._read_capped_gas_price_wei(session_id, price_read_retries)' -e 'class GasPriceRefusal(Exception):' -e '_FEE_HISTORY_CACHE_TTL_SEC: float' rebalancer/execution.py
778:_FEE_HISTORY_CACHE_TTL_SEC: float = 5.0
1026:class GasPriceRefusal(Exception):
10502:    async def _permit2_renew(
10618:                gas_fields = await self._build_gas_fields(step_gas, session_id)
10625:                    gp_wei = await self._read_capped_gas_price_wei(session_id)
13240:    async def _execute_subscribe(
13559:            tx_payload["gasPrice"] = hex(await self._read_capped_gas_price_wei(session_id))
14593:            gas_fields = await self._build_gas_fields(step_gas, session_id)
15560:                gp_wei = await self._read_capped_gas_price_wei(session_id)
18051:        gas_price_int = await self._read_capped_gas_price_wei(session_id, price_read_retries)
18363:                gas_fields = await self._build_gas_fields(step_gas, session_id)
22609:            gas_fields = await self._build_gas_fields(step_gas, session_id)
$ grep -n -F -e 'async def _read_capped_gas_price_wei(self, session_id: str, retries: int = 1)' -e 'for _attempt in range(retries + 1):' rebalancer/execution.py
17807:    async def _read_capped_gas_price_wei(self, session_id: str, retries: int = 1) -> int:
17811:        for _attempt in range(retries + 1):
$ grep -n -F -e 'price_read_retries: int = 1,' rebalancer/execution.py
15833:        price_read_retries: int = 1,
17839:        price_read_retries: int = 1,
```

- claim now asserted: FR-S325-14 names the two in-span call sites (10618, 10625) where the budget is set, says the shared defaults (outside the span) stay unchanged because `_build_gas_fields` is also called at 14593, 18363 and 22609, and says `_execute_subscribe`'s read (13559, outside the span, pin unchanged under NFR-S325-2) is not edited here without a new ruling. I did not narrow LR-S325-16's "subscribe/renew" to renew only: the FR keeps "the story states the disposition of the subscribe path or binds it by its own fixture".

### requirements-architect-5.md#F-3 (unit and refusal rule) — MAJOR
- source: requirements-architect-5.md#F-3
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1390 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: two points D-S325-6's words ("2 total", one bounded retry) do not cover, with no edit applying either (an operator-owned money-path threshold). (1) The counted unit. Option 1: `eth_gasPrice` reads only; the count is fixed at 2 whatever the fee-history cache holds, and `eth_feeHistory` reads are outside the budget. Option 2: `eth_feeHistory` reads count too; the count varies with the 5 s fee-history cache state, so a fixture must pin the cache. (2) The refusal rule. Option 1: a `GasPriceRefusal` from the first call (a ceiling refusal included) may trigger the fallback read; the renew can spend its second read after a ceiling refusal. Option 2: a `GasPriceRefusal` from the first call ends the renew; no second read after a ceiling refusal. The value left in force by each option is D-S325-6's 2 total. No recommendation.

### requirements-architect-5.md#F-5 — MINOR
- source: requirements-architect-5.md#F-5
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1376
- derivation:

```derived
$ grep -n -F -e '"hodl": bool(hodl),' -e 'trigger="manual_offramp",' -e 'action_type="OFFRAMP_SWEEP",' rebalancer/execution.py
25917:            "hodl": bool(hodl),
25959:            action_type="OFFRAMP_SWEEP",
25960:            trigger="manual_offramp",
$ grep -n -o -F -e 'a new committed non-HODL predicate over' -e 'writes `hodl` as a boolean on every row' -e 'the same `WHERE` clause without its `status` and `transfer_tx_hash` terms, returning `id` and `status`' _bmad-output/planning-artifacts/prd.md
1376:a new committed non-HODL predicate over
1376:writes `hodl` as a boolean on every row
1376:the same `WHERE` clause without its `status` and `transfer_tx_hash` terms, returning `id` and `status`
```

- claim now asserted: FR-S325-4 names a new committed non-HODL predicate (`hodl` is written as a boolean on every row, so `->> 'hodl' = 'false'` matches; `trigger` is `manual_offramp`, `action_type` `OFFRAMP_SWEEP`), bound to the PUT timestamp, and a companion read without the `status` and `transfer_tx_hash` terms so a FAILED or PARTIAL Coinbase row is routed as a money-path defect and no row is held as not-yet-pressed.

## Worklist HITs

### HIT prd.md:1213 — success signal text
- source: requirements-architect-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1213
- derivation:

```derived
$ grep -n -o -F -e 'The operator presses the Base Coinbase offramp and the read-back shows a Base `execution_log` row with the transfer hash and a final SUCCESS status under the non-HODL predicate' _bmad-output/planning-artifacts/prd.md
1213:The operator presses the Base Coinbase offramp and the read-back shows a Base `execution_log` row with the transfer hash and a final SUCCESS status under the non-HODL predicate
```

- claim now asserted: the "Success signal (from the SPEC)" paragraph carries the SPEC's current success line (non-HODL predicate; Transfer-log plus the operator's Coinbase deposit record), not the replaced text.

### HIT prd.md:1523 — settlement asset rationale
- source: requirements-architect-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1586
- derivation:

```derived
$ grep -n -o -F -e 'the settlement asset delivered to the Coinbase address is the operator' _bmad-output/planning-artifacts/prd.md
1586:the settlement asset delivered to the Coinbase address is the operator
```

- claim now asserted: D-S325-12's "Not derivable because" matches the SPEC's replaced wording ("the operator-named settlement asset"); the replaced sentence "which asset Coinbase credits" is gone.

## Worklist MOVED-CITEs

All 18 cites sit in the S313 and S317 to S324 Closed-sprint index rows, where each is the verbatim text of a `prd-history.md` MOVED entry heading, or a commit-anchored source range (`at commit e9ff06651`). They name the prd.md of the moment of the move, not a live line of this file, so none is re-pointed. One derivation serves all nine entries; each entry names its two cites.

### MOVED-CITE prd.md:1134 (cites 2359, 2387)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change: a commit-anchored historical cite)
- derivation:

```derived
$ grep -n -o -F -e 'source `prd.md:2359-2387` at commit `e9ff06651`' -e 'lines 2359-2387, the LR-S313-7..10 bullets, stayed in `prd.md`' _bmad-output/planning-artifacts/prd.md
1134:source `prd.md:2359-2387` at commit `e9ff06651`
1187:lines 2359-2387, the LR-S313-7..10 bullets, stayed in `prd.md`
```

- claim now asserted: line 1134's `prd.md:2359-2387` is qualified "at commit `e9ff06651`", a historical source range, not a live line.

### MOVED-CITE prd.md:1191 (cites 1321, 1383)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change: the cites are a history heading's text)
- derivation:

```derived
$ grep -n -o -F -e 'MOVED 2026-10-12T09:10:00Z from prd.md:1321-1383' -e 'MOVED 2026-10-15T22:07:04Z from prd.md:1179-1395' -e 'MOVED 2026-10-24T21:57:24Z from prd.md:1182-1523' -e 'MOVED 2026-10-30T00:57:02Z from prd.md:1184-1384' -e 'MOVED 2026-11-09T14:30:56Z from prd.md:1185-1902' -e 'MOVED 2026-11-17T03:18:18Z from prd.md:1184-1551' -e 'MOVED 2026-11-23T02:28:48Z from prd.md:1195-1448' -e 'MOVED 2026-12-01T06:03:30Z from prd.md:1196-1463' _bmad-output/planning-artifacts/prd-history.md
35549:MOVED 2026-10-12T09:10:00Z from prd.md:1321-1383
35764:MOVED 2026-10-15T22:07:04Z from prd.md:1179-1395
36003:MOVED 2026-10-24T21:57:24Z from prd.md:1182-1523
36348:MOVED 2026-10-30T00:57:02Z from prd.md:1184-1384
36561:MOVED 2026-11-09T14:30:56Z from prd.md:1185-1902
37282:MOVED 2026-11-17T03:18:18Z from prd.md:1184-1551
37653:MOVED 2026-11-23T02:28:48Z from prd.md:1195-1448
37910:MOVED 2026-12-01T06:03:30Z from prd.md:1196-1463
```

- claim now asserted: the S317 row's `prd.md:1321-1383` is the literal heading of the history entry at `prd-history.md:35549`; re-pointing it would break the lookup the row exists for.

### MOVED-CITE prd.md:1193 (cites 1179, 1395)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1179-1395` is the heading at `prd-history.md:35764`)
- claim now asserted: the S318 row's cites are its history heading's text.

### MOVED-CITE prd.md:1194 (cites 1182, 1523)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1182-1523` is the heading at `prd-history.md:36003`)
- claim now asserted: the S319 row's cites are its history heading's text.

### MOVED-CITE prd.md:1195 (cites 1184, 1384)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1184-1384` is the heading at `prd-history.md:36348`)
- claim now asserted: the S320 row's cites are its history heading's text.

### MOVED-CITE prd.md:1196 (cites 1185, 1902)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1185-1902` is the heading at `prd-history.md:36561`)
- claim now asserted: the S321 row's cites are its history heading's text.

### MOVED-CITE prd.md:1197 (cites 1184, 1551)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1184-1551` is the heading at `prd-history.md:37282`)
- claim now asserted: the S322 row's cites are its history heading's text.

### MOVED-CITE prd.md:1198 (cites 1195, 1448)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1195-1448` is the heading at `prd-history.md:37653`)
- claim now asserted: the S323 row's cites are its history heading's text.

### MOVED-CITE prd.md:1199 (cites 1196, 1463)
- source: requirements-tea-2.md#F-1
- disposition: repaired
- edit: n/a (no change; derivation under the prd.md:1191 entry)
- derivation: n/a (see the prd.md:1191 entry: `prd.md:1196-1463` is the heading at `prd-history.md:37910`)
- claim now asserted: the S324 row's cites are its history heading's text.

## Validator-found stale fence and the SPEC's fourth open question

### OQ-4 stale fence (found by validate-artifact-derivations.sh on prd.md, STALE at the Research Findings fence) — MAJOR
- source: requirements-pm-7.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1209, 1612, 1614-1621
- derivation:

```derived
$ grep -n -E '^- OQ-[0-9]+ ' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
131:- OQ-1 (answered): the Coinbase deposit address is `0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B` (LR-S325-19, D-S325-11, D-S325-15).
132:- OQ-2 (answered): the settlement token is `0x833589fcd6edb6e08f4c7c32d4f71b54bda02913` and the pool stable-side binding is `token0` (LR-S325-20, D-S325-12, D-S325-14). The answer selects the two-hop branch and is an entry condition of the architecture step.
133:- OQ-3 (answered for derivation, owner: operator; owning item NOT-IN-SCOPE): `chains.base.v3_quoter_v2_address` is derived from the live Base config at the PUT (LR-S325-21, D-S325-13); committed `config/rebalancer-base.yaml:37` carries `0x3d4e44Eb1374240CE5F1B871ab261CD16335B76a`, and a failed live read blocks the PUT and the live press (CAP-2).
134:- OQ-4 (owner: operator): confirm that the PUT writes `offramp.enabled: true` on the Base instance (the committed Base yaml has no `offramp:` block and the default is `False`), and whether the in-session authorization also covers the Base `contract_allowlist` edit (CAP-2).
```

- claim now asserted: the SPEC carries four open-question entries, three answered (OQ-1 to OQ-3) and OQ-4 open; the Summary, the Research Findings paragraph and its fence say so, replacing "three open_questions" and "all answered".

### OQ-4 (open operator decision, the SPEC's fourth open question) — MAJOR
- source: requirements-pm-7.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1598-1608 (escalated)
- derivation:

```derived
$ grep -c -E '^offramp:' config/rebalancer-base.yaml
0
$ grep -n -F -e 'offramp_enabled = offramp_cfg.get("enabled", False)' -e 'return _err("offramp_disabled", 400)' rebalancer/api.py
4539:        offramp_enabled = offramp_cfg.get("enabled", False)
4548:            return _err("offramp_disabled", 400)
```

- claim now asserted: OQ-4 is an operator-owned value, unanswered, carried under Operator decisions with its options and no recommendation: (a) the PUT writes `offramp.enabled: true` and the press API accepts a Base press; (b) it leaves it unset and the press API returns `offramp_disabled` and signs nothing, so no Coinbase press can run; (c) the in-session authorization covers the `contract_allowlist` edit and FR-S325-2's PUT carries it; (d) it does not and the edit is put back to the operator. No option changes a locked value. FR-S325-2 states OQ-4 as open and does not apply either option.
seat-complete: requirements-party-serial remediator lane-1 sha=9e3595eeec24a45fffe712e455ebc71499a839c25160cf3f571df995ea4f17d4 findings=35

<!-- shard: lane-2.md -->
# Requirements party serial repair, lane 2 (SPEC)

- artifact: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
- artifact_sha_before: 5e74e4f79dae1c507aa51ff5b83df96623dcabcd509579f092b39dd9f38a7b4f
- artifact_sha_after: 5e74e4f79dae1c507aa51ff5b83df96623dcabcd509579f092b39dd9f38a7b4f
- advisor: called
- derivations: replayed 4

The worklist's HIT and MOVED-CITE lines all land in prd.md (lane 1 and the fan-in); none lands in SPEC.md or its memlog, so no further SPEC entry is owed.

### 7.md F-1 (tea, SPEC CAP-2 and prd.md LR line) — MAJOR
- source: requirements-tea-7.md#F-1
- disposition: repaired
- closes: 7.md F-1 (tea, SPEC CAP-2 and prd.md LR line) — MAJOR
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md:50-51
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:34

- derivation:

```derived
$ grep -c -F '(LR-S325-6, LR-S325-19, LR-S325-20, LR-S325-21)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'Serial-1 lane 2, CAP-2 trace' _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md
1
$ grep -c -E '^- LR-S325-20 .*binding is .token0. \(native ETH\) per D-S325-14' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -E '^- LR-S325-20 .*binding is .token0. \(native ETH\) per D-S325-14' _bmad-output/planning-artifacts/s325/locked-requirements.md
1
```

- claim now asserted: both conjuncts are closed. SPEC CAP-2's intent (now at SPEC.md line 34, not the escalation's cited line 30, which has moved into CAP-1) cites LR-S325-6, -19, -20 and -21, so the prd.md capability map no longer exceeds it; the wider trace is now a `(decision)` in the memlog, so a re-render keeps it (the SPEC was re-rendered whole from the memlog and its bytes are unchanged, hence equal shas). The prd.md LR-S325-20 bullet reads `token0` (native ETH) per D-S325-14, matching the anchor `locked-requirements.md`, so the escalated prd conjunct needs no fan-in edit. No locked value changed. Not part of this entry, left to lane 1 and the fan-in: the FR-S325-2 heading still reads `(← LR-S325-6)` and the readback-AC escalation (7.md F-1, FR-S325-2 AC) is a separate entry.
seat-complete: requirements-party-serial remediator lane-2 sha=2775ce64b5d2e856e5be2c9275e3038485d1dc7557787ba156340d660c37aec6 findings=1

# Requirements party repair, fan-in (serial round 1, after the lane join)

- artifact: _bmad-output/planning-artifacts/s325/requirements-subject.md
- artifact_sha_before: SPEC@5e74e4f79dae1c507aa51ff5b83df96623dcabcd509579f092b39dd9f38a7b4f prd@e66be5bf278740a158c43a6d89ee4248fb0279b4dd33366007f0f28fe23e69f8
- artifact_sha_after: SPEC@fd7556fec1ebcdf4e0992db70fbfb5e104258ad135cbe2d0f1ac16c0f8d8de54 prd@fd74b3fbee16658081e07a6b88151dbd9f23314abc527a07b6df5cf200e1af4b
- advisor: called
- derivations: replayed 94

The before shas are the lane join's after shas (SPEC unchanged by lane 2, prd as lane 1 left it), equal to the disk shas before my first edit. The cross findings were written against pre-part bytes; I re-read each cited text in the current files and ran the validator on the four `requirements-<seat>-cross.md` sources (architect OK; dev and pm carry no derivations; tea reports 3 STALE: its `unanswered and owed` fence, its `settlement_token` count fence and its SPEC LR-id listing, all because the parts and lanes repaired what they counted), so every entry below derives afresh. Edits kept existing line numbers stable: each prd edit appends a clause inside an existing paragraph and each SPEC edit extends an existing bullet, so the lane fences that cite lines 1209 to 1596 and SPEC lines 131 to 134 still replay. SPEC.md was re-derived whole from the memlog after two `(decision)` entries (the memlog `Fan-in, quoter wording` and `Fan-in, CAP-1 and CAP-6 and CAP-8 cells` lines); its render event is the last memlog line.

## Round-one FANIN escalations (mine to decide)

### requirements-architect-4.md#F-1 (binding sub-part) — MAJOR
- source: requirements-architect-4.md#F-1
- disposition: repaired
- edit: n/a (no change: the locked binding stands, and the section text the part wrote already carries option (a))
- closes: 4.md requirements-architect-4.md#F-1 (binding sub-part) — MAJOR
- derivation:

```derived
$ grep -c -F 'ANSWERED: "token0 (ETH side)"' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'the pool stable-side binding `offramp_token`/`stable_token` = `token0` (native ETH), not the USDC address (D-S325-14)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'taken with the stable side already bound to token0 (D-S325-14)' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: option (a) is taken: the stable-side binding is `token0`, the operator's own answer D-S325-14 ("token0 (ETH side)"), so the finding's recommendation to make the binding an architecture output is not adopted (it would change a locked value); the architecture step decides the route shape with the stable side already bound to `token0`, and FR-S325-1 states the route must carry a native-ETH Leg-2 input.

### requirements-tea-5.md#F-2b — MAJOR
- source: requirements-tea-5.md#F-2
- disposition: repaired
- edit: n/a (landed by lane 1's FR-S325-9 case (iv), prd.md:1385; SPEC CAP-6 line 70 extended here)
- closes: 5.md requirements-tea-5.md#F-2b — MAJOR
- derivation:

```derived
$ grep -c -F 'a reverted row blocks only the run that found it' docs/escalations/pending.md
1
$ grep -c -F 'marks it `reverted` and skips this run, as S237-1 does' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'the run that finds the `0x0` receipt marks the row `reverted` and refuses only its own send' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the rule for a `pending_unconfirmed` row whose receipt has on-chain status `0x0` is the Tier-2 decision `[S325-PASS1-REPAIR-ITEM3-OPEN-DECISIONS]` (q) ("a reverted row blocks only the run that found it", docs/escalations/pending.md): the run that finds it marks the row `reverted` and refuses its own send, and the next run proceeds. This is option (2) of the part's escalation read with S237-1's skip, and neither option (1) (recorded confirmed) nor an indefinite halt. FR-S325-9 (iv) and SPEC CAP-6 now say the same thing.

### requirements-tea-5.md#F-7b — MINOR
- source: requirements-tea-5.md#F-7
- disposition: repaired
- edit: n/a (landed by lane 1's FR-S325-10 rewrite, prd.md:1386; the locked LR-S325-7 bullet is unedited)
- closes: 5.md requirements-tea-5.md#F-7b — MINOR
- derivation:

```derived
$ grep -c -F 'LR-S325-7, the order as locked' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'is not borne out by the code, so this FR does not repeat it' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'whether LR-S325-7'"'"'s reason is corrected is the lead'"'"'s' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: option (2) of the part's escalation stands: FR-S325-10 is a plain operator-ordered deploy rule that keeps the locked order and drops the coupling claim; the locked LR-S325-7 reason stays in the locked block (unedited) and its correction is the lead's, carried by the separate escalated entry for `requirements-architect-5.md#F-2` below.

## The six lane escalations (the lead's adjudications; no `closes:`)

### A-F2-esc (Gap in "deposit credited") — MAJOR
- source: requirements-architect-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1215 (escalated)
- supersedes: lane-1.md A-F2-esc — MAJOR
- derivation:

```derived
$ grep -c -F 'whether that satisfies LR-S325-4' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: carried forward unchanged from the lane entry: LR-S325-4 (locked) requires "deposit credited" and FR-S325-4 accepts on the on-chain Transfer-log read with the operator's Coinbase deposit record as corroboration. Option 1: acceptance is the on-chain read, a transfer Coinbase does not credit stays green. Option 2: the operator's Coinbase deposit record is required alongside the receipt read, a non-credit goes RED. Option 3: a Coinbase-side read independent of the sender, a new AC, a non-credit goes RED. No recommendation (locked). The text stands in the Gap paragraph at prd.md:1215, not in Operator decisions.

### T-F2-esc (Gap in "deposit credited") — MAJOR
- source: requirements-tea-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1215 (escalated)
- supersedes: lane-1.md T-F2-esc — MAJOR
- derivation: n/a (no factual claim)
- claim now asserted: part (b) of the tea seat's finding, a Coinbase-side credit read from a source independent of the sender, is the same open decision as the A-F2-esc entry above (Options 1, 2 and 3 there). No recommendation (locked).

### requirements-architect-5.md#F-1 (evicted case) — MAJOR
- source: requirements-architect-5.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1385 (escalated)
- supersedes: lane-1.md requirements-architect-5.md#F-1 (evicted case) — MAJOR
- derivation:

```derived
$ grep -c -F 'whether FR-S325-9 adopts that rule' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: carried forward from the lane entry: a no-receipt, no-mempool pending row past `SWEEP_TX_EVICTION_BLOCK_THRESHOLD` (500 blocks) is S237-1's evicted case, and the Tier-2 decision `[S325-DECISION-CORRECTIONS]` (b) says only that an unresolved or in-mempool row refuses the send. Option 1: mark the row `evicted` and proceed (a dropped transaction clears itself; a transaction merely delayed beyond 500 blocks could be re-sent). Option 2: refuse every run (no double-send risk; a dropped transaction blocks the sweep until an operator clears the row). The lane's recommendation of Option 1 stays a lead Tier-2 item, not operator-locked. FR-S325-9 states the case as open at prd.md:1385.

### requirements-architect-5.md#F-2 (LR-S325-7 rationale) — MINOR
- source: requirements-architect-5.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1386 (escalated)
- supersedes: lane-1.md requirements-architect-5.md#F-2 (LR-S325-7 rationale) — MINOR
- derivation: n/a (the code facts are in the lane entry's fences)
- claim now asserted: LR-S325-7's own rationale ("the Coinbase sweep writes sweep rows through the same `sweep_pending_tx` path") is refuted by the code facts in FR-S325-10 and sits in the locked block. Option 1: leave LR-S325-7 as locked, FR-S325-10 carries the corrected facts (the state now). Option 2: re-open the lock's wording by a new ruling, keeping the order. Neither changes the order. No recommendation (locked).

### requirements-architect-5.md#F-3 (unit and refusal rule) — MAJOR
- source: requirements-architect-5.md#F-3
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1390 (escalated)
- supersedes: lane-1.md requirements-architect-5.md#F-3 (unit and refusal rule) — MAJOR
- derivation:

```derived
$ grep -c -F 'whether a `GasPriceRefusal` from the first call' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: carried forward from the lane entry, no edit applying either point (a money-path threshold, D-S325-6 "2 total"). (1) The counted unit: Option 1, `eth_gasPrice` reads only (the count is 2 whatever the 5 s fee-history cache holds); Option 2, `eth_feeHistory` reads count too (the count varies with the cache, a fixture pins it). (2) The refusal rule: Option 1, a `GasPriceRefusal` from the first call may trigger the fallback read; Option 2, it ends the renew. Each option leaves D-S325-6's 2 total in force. No recommendation.

### OQ-4 (open operator decision, the SPEC's fourth open question) — MAJOR
- source: requirements-pm-7.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1598-1608 (escalated)
- supersedes: lane-1.md OQ-4 (open operator decision, the SPEC's fourth open question) — MAJOR
- derivation:

```derived
$ grep -c -F '**OQ-4 — The Base `offramp.enabled` value' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -E '^- OQ-4 \(owner: operator\)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: carried forward from the lane entry, standing in Operator decisions at prd.md:1598-1608 and SPEC line 134: (a) the PUT writes `offramp.enabled: true` and the press API accepts a Base press; (b) it leaves it unset and the press API returns `offramp_disabled`, so no Coinbase press can run; (c) the in-session authorization covers the `contract_allowlist` edit and FR-S325-2's PUT carries it; (d) it does not and the edit is put back to the operator. No option changes a locked value. No recommendation (operator-owned).

## CROSS items, architect seat

### requirements-architect-cross.md#F-1 — MAJOR
- source: requirements-architect-cross.md#F-1
- disposition: repaired
- edit: n/a (selector half and single-hop half: no change; router-key half: escalated in its own entry below)
- derivation:

```derived
$ grep -c -F 'ANSWERED: "token0 (ETH side)"' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'select two-hop, which carries no chain gate' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'The architecture step decides the Base router binding' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the selector half is closed by D-S325-14 (the binding is `token0`, a position, stated as such in D-S325-14's question text). The single-hop half is not adopted: on the existing code path the answered values select the two-hop branch (SPEC Constraints), but a Base single-hop venue is a new build the architecture step may still choose (`_offramp_hodl_base` is the extension candidate), so declaring it unreachable would decide the route shape; FR-S325-1 and the SPEC state the two-hop selection by data and leave the shape to the architecture step.

### requirements-architect-cross.md#F-1 (router key) — MAJOR
- source: requirements-architect-cross.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1374 (escalated)
- derivation:

```derived
$ grep -c -F 'whether the in-session authorization covers it and who supplies its value is open and escalated to the lead' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: the two-hop branch takes `offramp.v3_swap_router_address` or else the Polygon default, and that key is not among the PUT keys of CAP-2 or FR-S325-2, nor among the adjudicated values (D-S325-11, -12, -14). FR-S325-2 now says so. Whether a Base router value enters the PUT (and who supplies it) is not decided: Option 1: the key is a PUT key, its value named by the architecture step, the operator extends the in-session authorization to it (as OQ-4 asks for the allowlist) or supplies the value; Option 2: the architecture step binds the router without a config key (a code-side per-chain binding), so no PUT key is added. Authorization scope and operator-owned config values are the operator's: no recommendation.

### requirements-architect-cross.md#F-2 — MAJOR
- source: requirements-architect-cross.md#F-2
- disposition: repaired
- edit: n/a (landed by the part and lane repairs of prd.md:1209, 1277, 1525, 1537, 1580 and SPEC lines 131-134)
- derivation:

```derived
$ grep -c -F 'unanswered and owed' _bmad-output/planning-artifacts/prd.md
0
$ grep -c -F 'All fifteen are answered' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -E '^- OQ-[0-9]+ \(answered' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
3
$ grep -c -F 'So all 21 bullets are propagated byte-verbatim' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: D-S325-11 to -13 sit under Answered decisions with their answers' lines, the SPEC carries OQ-1 to OQ-3 as answered (three of four) and only OQ-4 open, and the verbatim check covers all 21 bullets; the finding's "D-S325-12 keeps only its unanswered selector half" is superseded by D-S325-14's answer.

### requirements-architect-cross.md#F-3 — MAJOR
- source: requirements-architect-cross.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374
- derivation:

```derived
$ grep -c -F '(← LR-S325-6, LR-S325-19, LR-S325-20, LR-S325-21) — The Base offramp config PUT' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F '(LR-S325-6, LR-S325-19, LR-S325-20, LR-S325-21)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F '`CAP-2` ← `LR-S325-6`, `-19`, `-20`, `-21`' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: FR-S325-2's trace arrow cites LR-S325-6, -19, -20 and -21, matching the SPEC's CAP-2 intent and the capability map, so no locked bullet is untraced.

### requirements-architect-cross.md#F-4 — MAJOR
- source: requirements-architect-cross.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1374, 1520, 1521, 1596; _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:41, 107, 108; _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md:52
- derivation:

```derived
$ grep -c -F 'never written by a story' _bmad-output/planning-artifacts/prd.md
0
$ grep -c -F 'any story choice or derivation of an operator-owned value' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'After the PUT a second GET shows the same resolving quoter as the pre-PUT GET' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'THE resolving quoter read by a GET after it SHALL equal the one read before it' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'the pool stable-side binding, `offramp.enabled`, the gas ceiling' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'Fan-in, quoter wording' _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md
1
```

- claim now asserted: the contradiction with LR-S325-21's word "derived" is removed: the SPEC no longer lists the quoter among values never derived by a story and no longer says the PUT carries it, the PRD Out of scope no longer says "never written by a story" (lane 1's reading, not the locked words), and Out of scope now bars a story's choice or derivation of an operator-owned value while naming the agent-fired PUT as the only writer of the LR-S325-19 and -20 values. A new outcome check, true under either reading, is in FR-S325-2 and SPEC CAP-2: the resolving quoter after the PUT equals the one before it, so a PUT that drops the key or writes the committed `0x3d4e...` value over a different live one reads RED. The one point LR-S325-21's words do not settle, whether the PUT body carries the key, is not decided (entry below).

### requirements-architect-cross.md#F-4 / requirements-dev-cross.md#F-1 / requirements-pm-cross.md#F-2 / requirements-tea-cross.md#F-4 (body carries the quoter key) — MAJOR
- source: requirements-architect-cross.md#F-4 requirements-dev-cross.md#F-1 requirements-pm-cross.md#F-2 requirements-tea-cross.md#F-4
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1374, 1520, 1596 (escalated)
- derivation:

```derived
$ grep -c -F 'whether the PUT body carries the key is open and escalated to the lead' _bmad-output/planning-artifacts/prd.md
2
```

- claim now asserted: LR-S325-21 ("= the live Base quoter, derived from the live Base config at the PUT", locked) and D-S325-13 ("Use live Base quoter") do not state whether the PUT body carries `chains.base.v3_quoter_v2_address`. Lane 1's earlier text ("never written by a story", "the agent does not write a quoter value") chose Option B and is replaced by neutral wording. Option A: the body writes the key with the pre-PUT GET value (the end state is the same live quoter; if the live quoter resolves from `offramp.v3_quoter_address`, the chains key is newly set to it). Option B: the body omits the key and the pre-PUT GET is recorded as the entry-condition evidence. Both leave the live quoter in force and both pass the post-PUT resolving-quoter check. No recommendation (a locked item).

### requirements-architect-cross.md#F-5 — MINOR
- source: requirements-architect-cross.md#F-5
- disposition: repaired
- edit: n/a (landed: D-S325-15 and FR-S325-2's entry condition)
- derivation:

```derived
$ grep -c -F 'confirmed by D-S325-15' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'is recorded as an entry condition before the PUT' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: the operator's confirmation that Coinbase credits the address for USDC on Base (D-S325-15, answered `:9685`) is on record as FR-S325-2's entry condition, the finding's first option; no second confirmation step is added (it would add an AC).

### requirements-architect-cross.md#F-6 — MINOR
- source: requirements-architect-cross.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1293
- derivation:

```derived
$ grep -c -F 'the item-5 organic smoke signal' _bmad-output/planning-artifacts/prd.md
0
$ grep -c -F 'Tag: [probabilistic/passive-monitoring]' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
4
$ grep -c -F 'is a full-profile smoke run, not a passive-monitoring AC' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: NFR-S325-1 no longer binds an undefined "item-5 organic smoke signal"; it names the SPEC's tagged ACs (the four `Tag:` lines: the Coinbase press, its Transfer-log read, FR-S325-6's read-back and FR-S325-13's window) and says the TestUnifiedAnalysis item (FR-S325-12) is a smoke run, not a passive-monitoring AC, and that LR-S325-13's watch carries no AC. The finding's second option (drop the clause) is the one taken.

## CROSS items, dev seat

### requirements-dev-cross.md#F-2 — MAJOR
- source: requirements-dev-cross.md#F-2
- disposition: repaired
- edit: n/a (landed by the parts and lanes; see requirements-architect-cross.md#F-2)
- derivation:

```derived
$ grep -c -F 'unanswered and owed' _bmad-output/planning-artifacts/prd.md
0
$ grep -c -F 'So all 21 bullets are propagated byte-verbatim' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -E '^- OQ-[0-9]+ \(answered' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
3
```

- claim now asserted: the SPEC and PRD agree that OQ-1 to OQ-3 are answered, the preamble no longer says "unanswered", and the verbatim check covers 21 bullets and the slot's closer.

### requirements-dev-cross.md#F-3 — MAJOR
- source: requirements-dev-cross.md#F-3
- disposition: repaired
- edit: n/a (landed; the FR-S325-2 trace arrow is edited under requirements-architect-cross.md#F-3)
- derivation:

```derived
$ grep -c -F '`CAP-2` ← `LR-S325-6`, `-19`, `-20`, `-21`' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F '(LR-S325-6, LR-S325-19, LR-S325-20, LR-S325-21)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: LR-S325-19, -20 and -21 trace to CAP-2 and FR-S325-2 in the capability map, the SPEC intent and the FR trace arrow.

### requirements-dev-cross.md#F-4 — MAJOR
- source: requirements-dev-cross.md#F-4
- disposition: repaired
- edit: n/a (landed by D-S325-14 and the Option reach text)
- derivation:

```derived
$ grep -c -F 'ANSWERED: "token0 (ETH side)"' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'the Base pool is ETH(token0)/TEL(token1)' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'the pool stable-side binding `offramp_token`/`stable_token` = `token0` (native ETH), not the USDC address (D-S325-14)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the two keys are no longer conflated: `offramp.settlement_token` is the USDC address (D-S325-12), the pool binding is `token0` (D-S325-14), the Base pool is ETH(token0)/TEL(token1), and the PRD states the two-hop branch is selected, so the branch question is settled.

### requirements-dev-cross.md#F-5 — MAJOR
- source: requirements-dev-cross.md#F-5
- disposition: repaired
- edit: n/a (landed: SPEC CAP-2 allowlist bullets and OQ-4)
- derivation:

```derived
$ grep -c -F 'THE agent SHALL stage it and the operator SHALL fire it' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -E '^- OQ-4 \(owner: operator\)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'is OQ-4: open, operator-owned' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: the allowlist edit has an owner: the agent stages it and the operator fires it unless the operator extends the in-session authorization by name; whether it does is OQ-4, open and operator-owned (escalated above); the router value it must name is the router-key entry's open point.

### requirements-dev-cross.md#F-6 — MINOR
- source: requirements-dev-cross.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1295
- derivation:

```derived
$ grep -c -F 'The order in one place' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: NFR-S325-3 states the one sequence (FR-S325-9 deploy, FR-S325-1 built and tested, deploy and running-image read-back, quoter GET and PUT with read-back, on-chain trace against the PUT read-back values, press-ready re-read, press, row read), each step already required by its own FR, and says no locked requirement orders the trace against the press-ready re-read.

### requirements-dev-cross.md#F-7 — MINOR
- source: requirements-dev-cross.md#F-7
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1295
- derivation:

```derived
$ grep -c -F 'Every `rebalancer/**` roll, FR-S325-9' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'A `rebalancer/**` deploy runs only with both instances idle (Rule (d)) and not before CAP-9 records PASS' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the SPEC's gate reads "a `rebalancer/**` deploy", so CAP-9 gates FR-S325-9's roll too (NFR-S325-3 now says so); each pin re-capture ships with its own edit (`EXECUTE_SWEEP_SHA256` with FR-S325-9, `EXECUTE_LAYER_CHUNKED_SHA256` with FR-S325-14 and -15), and which merge carries FR-S325-14 and -15 is stated as not constrained by LR-S325-7, which orders FR-S325-9 before the Coinbase leg only.

### requirements-dev-cross.md#F-8 — MINOR
- source: requirements-dev-cross.md#F-8
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:70, 85; _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md:53
- derivation:

```derived
$ grep -c -F 'THE fix SHALL delete `_retry_request` and call `_get` with its default retries' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'WHEN a sweep runs after a row already marked `reverted`, THE embedded sweep SHALL proceed' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'Fan-in, CAP-1 and CAP-6 and CAP-8 cells' _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md
1
```

- claim now asserted: SPEC CAP-8 carries the fix (delete `_retry_request`, `_get` with default retries, the backlog item's option D) with an offline RED/GREEN fixture per named failure, and CAP-6 carries the cell that a sweep after a `reverted` row proceeds; the SPEC and the PRD no longer differ on those two cases.

### requirements-dev-cross.md#F-9 — MINOR
- source: requirements-dev-cross.md#F-9
- disposition: repaired
- edit: n/a (landed: SPEC tag key and CAP-3 tags)
- derivation:

```derived
$ grep -c -F 'Tag: [probabilistic/passive-monitoring]' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
4
$ grep -c -F 'Tag key: an AC tagged' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the SPEC defines the tag and its CAP-3 Coinbase-press ACs carry the tag and a named discharge predicate (the 7-day ceiling starts at the press-ready re-read, CAP-3), so a story built from the SPEC alone gets them.

## CROSS items, pm seat

### requirements-pm-cross.md#F-1 — MAJOR
- source: requirements-pm-cross.md#F-1
- disposition: repaired
- edit: n/a (landed by the parts and lanes; see requirements-architect-cross.md#F-2)
- derivation:

```derived
$ grep -c -E '^- OQ-[0-9]+ \(answered' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
3
$ grep -c -F 'owed to the operator' _bmad-output/planning-artifacts/prd.md
0
```

- claim now asserted: the SPEC and the PRD agree: OQ-1 to OQ-3 answered, OQ-4 open; the stale "owed to the operator" and "put to the operator" wording is gone from the PRD.

### requirements-pm-cross.md#F-2 — MAJOR
- source: requirements-pm-cross.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1521
- derivation:

```derived
$ grep -c -F 'being written only by FR-S325-2'"'"'s agent-fired PUT' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: the agent-fired PUT is stated as the one writer of the operator-supplied LR-S325-19 and -20 values, and no story chooses or derives an operator-owned value; the quoter half ("read, not written") is not adopted as stated, because the locked words do not say it (escalated above).

### requirements-pm-cross.md#F-3 — MINOR
- source: requirements-pm-cross.md#F-3
- disposition: repaired
- edit: n/a (landed)
- derivation:

```derived
$ grep -c -F 'So all 21 bullets are propagated byte-verbatim' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F '`CAP-2` ← `LR-S325-6`, `-19`, `-20`, `-21`' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: the hash and `sed` bound reaches LR-S325-21 and the capability map carries LR-S325-19 to -21 under CAP-2.

### requirements-pm-cross.md#F-4 — MINOR
- source: requirements-pm-cross.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:85 (CAP-3 tags landed earlier)
- derivation:

```derived
$ grep -c -F 'Tag: [probabilistic/passive-monitoring]' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
4
$ grep -c -F 'THE fix SHALL delete `_retry_request` and call `_get` with its default retries' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: SPEC CAP-3 carries the tag and the discharge predicate, and CAP-8 now carries Option D; the cold-latency AC is a measurement taken by a full-profile smoke run the story performs, not an operator press or organic window, so by the SPEC's tag key it stays untagged and flat.

## CROSS items, tea seat

### requirements-tea-cross.md#F-1 — MAJOR
- source: requirements-tea-cross.md#F-1
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:25; _bmad-output/planning-artifacts/prd.md:1369
- derivation:

```derived
$ grep -c -F 'the quote read from the resolving quoter (`execution.py:24083-24085`)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'and that the quote is read from the resolving quoter' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'WHEN the same fixture has the Base router binding removed, THE rebalancer SHALL refuse before signing anything' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: CAP-1's positive-shape test pins the router the swap is signed to (not the Polygon default, with a binding-removed control and a `matic` control in FR-S325-1) and, added here, the quoter the quote is read from, so an `aggregator_unavailable` absence alone no longer satisfies it.

### requirements-tea-cross.md#F-2 — MAJOR
- source: requirements-tea-cross.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1215 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: "deposit credited" is not a field of the `execution_log` row (the row holds `transfer_tx_hash`, `transfer_amount`, `destination_address`; the Gap paragraph's fence derives it), so which source reads the credit is the open decision of the A-F2-esc entry above (Options 1, 2 and 3 there); the part about an evidence point before the press that the address credits is answered by D-S325-15 (the operator's confirmation, FR-S325-2's entry condition). No recommendation (LR-S325-4 is locked).

### requirements-tea-cross.md#F-3 — MAJOR
- source: requirements-tea-cross.md#F-3
- disposition: repaired
- edit: n/a (landed by D-S325-14 and FR-S325-2's read-back clause)
- derivation:

```derived
$ grep -c -F 'and `offramp_token`/`stable_token` equal `token0`, so a PUT carrying any other value reads RED' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'unanswered and owed' _bmad-output/planning-artifacts/prd.md
0
```

- claim now asserted: the side selector has the operator's value (`token0`), and FR-S325-2's read-back passes only on the locked literals, so an agent-chosen `token1` reads RED; the part-6 self-contradiction is gone.

### requirements-tea-cross.md#F-4 — MAJOR
- source: requirements-tea-cross.md#F-4
- disposition: repaired
- edit: n/a (edits and derivation under requirements-architect-cross.md#F-4; open point under the escalated body-carries-key entry)
- derivation: n/a (see requirements-architect-cross.md#F-4's fences: the post-PUT resolving-quoter check is in FR-S325-2 and SPEC CAP-2)
- claim now asserted: the readback AC the finding asks for exists and holds under both choices: the post-PUT resolving quoter equals the pre-PUT one, so a PUT that drops the key or writes `0x3d4e...` over a different live value fails.

### requirements-tea-cross.md#F-5 — MAJOR
- source: requirements-tea-cross.md#F-5
- disposition: repaired
- edit: n/a (landed; see requirements-architect-cross.md#F-2 and #F-3)
- derivation:

```derived
$ grep -c -F 'So all 21 bullets are propagated byte-verbatim' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F '(LR-S325-6, LR-S325-19, LR-S325-20, LR-S325-21)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: the byte-verbatim check reaches LR-S325-21 and the "18 / no bullet added" prose is corrected; the SPEC and the capability map map LR-S325-19 to -21 to CAP-2.

### requirements-tea-cross.md#F-6 — MAJOR
- source: requirements-tea-cross.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/prd.md:1390
- derivation:

```derived
$ grep -c -F 'a fixture whose first read fails and second succeeds asserts exactly 2 reads' _bmad-output/planning-artifacts/prd.md
1
$ grep -c -F 'failing once then succeeding makes exactly 2 reads' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: both bounds are pinned in the SPEC (landed) and now in FR-S325-14: first-fail-then-success makes exactly 2 reads and uses the second value (RED under a zero-retry implementation), always-fail makes exactly 2, first-success makes exactly 1.

### requirements-tea-cross.md#F-7 — MAJOR
- source: requirements-tea-cross.md#F-7
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:85
- derivation:

```derived
$ grep -c -F 'THE fix SHALL delete `_retry_request` and call `_get` with its default retries' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'RED through the current `_retry_request(_get(_retries=0))` wrapper and GREEN through `_get`'"'"'s default' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: CAP-8 carries a fix cell that goes RED on the unfixed code (the offline fixture through the current wrapper) apart from the counter, as the finding asks; the counter's close signal stays the backlog item's (a full-profile smoke run with no `Retries (Check 6)` line).

### requirements-tea-cross.md#F-7 (counter number) — MAJOR
- source: requirements-tea-cross.md#F-7
- disposition: escalated
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:82 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: LR-S325-12 (locked) says "keeping the clean-first-run counter below 2/5" and CAP-8's intent says "advances"; the locked words give no starting value or closing value, and none is derivable from the tree. Option 1: the close signal stays the backlog item's run with no `Retries (Check 6)` line (a predicate a record can fail against), with no number. Option 2: the operator states the counter's starting and closing values. No recommendation (locked wording, an operator-owned counter definition, D-S325-5).

### requirements-tea-cross.md#F-8 — MINOR
- source: requirements-tea-cross.md#F-8
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:70
- derivation:

```derived
$ grep -c -F 'WHEN a sweep runs after a row already marked `reverted`, THE embedded sweep SHALL proceed' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
$ grep -c -F 'pinned as its own cell that goes RED against a guard which refuses every run after a revert' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: SPEC CAP-6 carries the reverted-row cell FR-S325-9 pins, RED against a guard that refuses every run after a revert, and reconciles it with the `0x0`-receipt cell (the run that finds the receipt refuses; later runs proceed).

## Sweep

```derived
$ grep -c -F -e 'never derived or written' -e 'never written by a story' -e 'does not write a quoter' -e 'which asset Coinbase credits' -e 'its value is an entry condition' -e 'the item-5 organic' -e 'all ten are answered' -e '18 bullets' -e 'unanswered and owed' -e 'owed to the operator' _bmad-output/planning-artifacts/prd.md
0
$ grep -c -F -e 'never derived or written' -e 'which asset Coinbase credits' -e 'single-hop offramp needs 1inch, which is matic-only", so the' -e 'quoter, `chains.base' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
0
```

Sweep (plan item FANIN: sweep): after every lane and this round, no text any lane or part replaced (the unanswered-OQ wording, "never derived or written", "never written by a story", the item-5 clause, the 18-bullet prose, the "which asset Coinbase credits" rationale) still stands in the assembled PRD or SPEC; the worklist's two HITs (prd.md:1213 and the D-S325-12 rationale) were repaired by lane 1 and are re-read here; the worklist's 18 MOVED-CITEs are commit-anchored history text, adjudicated by lane 1 (none re-pointed), and no line of the files this round moved (every edit extends an existing line), so no cite into a repaired file moved.
repair-complete: serial 1 sha=a78dbbcacc2246688e9817ee1aa62f27f19fa9ed30c5617225e56a2ee8c228bf
