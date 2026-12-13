# requirements repair — sprint 325, pass party (joined from 7 shard records)

Joined by join-remediator-shards.sh from _bmad-output/planning-artifacts/s325/shards/requirements-party-repair; window 2026-12-01T12:41:00Z .. 2026-12-01T21:50:59Z;
every subject file and section copy was written by exactly one agent in that window;
partition-subject.sh: prd ASSEMBLED: /Users/n8/git/graph/_bmad-output/planning-artifacts/prd.md sha256=f208e9147e00717b54ec3a93db27df5f326a0f63c39e5b521eae8c32c65277de

- artifact: _bmad-output/planning-artifacts/s325/requirements-subject.md
- artifact_sha_before: SPEC@f5fd75cb46b1a15375d1cb1c10f06c4625d9d72c10249ea9dc69d555301926f9 prd@9aba1bae062f58d77028401b11b2c0f80ad24991134cb990fee5ea620b36f49b
- artifact_sha_after: SPEC@5e74e4f79dae1c507aa51ff5b83df96623dcabcd509579f092b39dd9f38a7b4f prd@f208e9147e00717b54ec3a93db27df5f326a0f63c39e5b521eae8c32c65277de

<!-- shard: 1.md -->
# Requirements party repair, sprint 325, shard 1/7 SPEC (whole file)

- artifact: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
- artifact_sha_before: f5fd75cb46b1a15375d1cb1c10f06c4625d9d72c10249ea9dc69d555301926f9
- artifact_sha_after: 5e74e4f79dae1c507aa51ff5b83df96623dcabcd509579f092b39dd9f38a7b4f
- advisor: unavailable
- derivations: replayed 3

All 21 findings applied by appending (decision) entries to the memlog and re-rendering SPEC.md whole (render event appended to the memlog, `validate-spec-shape.sh` OK: 10 capability blocks, 40 success bullets, 0 WARN). Every finding below is a SPEC fix, so each `edit:` cites the memlog and the re-rendered SPEC. Locked values are carried unchanged; none edited. One tension for the lead, not a repair: LR-S325-2 reads the `execution.py:25583` refusal as the thing to stop on Base non-HODL, while TEA F-2 asks for the two pins to be kept as unconfigured-route guards if the two-hop shape is built; the SPEC makes the choice conditional on the architecture record and decides nothing.

### architect-1#F-1 — MAJOR
- source: requirements-architect-1.md#F-1
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (party-repair API-layer decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullet 3, CAP-2 bullet 1, Constraints, OQ-4)
- derivation: n/a (the architect's own derived fences at api.py:4547-4548 and config.py:977 are cited in the memlog; no new claim beyond them)
- claim now asserted: CAP-2 writes `offramp.enabled: true`, the operator-owned list names it, OQ-4 asks the operator; CAP-1 bullet 3 splits the disabled cell (API handler) from the unconfigured cell (engine).

### architect-1#F-2 — MAJOR
- source: requirements-architect-1.md#F-2
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (party-repair route-data decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullet 1, Constraints route-branch bullet, OQ-2)

- derivation:

```derived
$ grep -n -F 'and settlement_token_addr.lower() != token1_addr.lower()' rebalancer/execution.py
24153:            and settlement_token_addr.lower() != token1_addr.lower()
```

- claim now asserted: the OQ-2 answer selects the branch (`execution.py:24150-24154`); the adjudicated USDC settlement with stable side token0 selects two-hop; CAP-1 bullet 1 says "settlement asset" and OQ-2 is an entry condition of the architecture step.

### architect-1#F-3 — MAJOR
- source: requirements-architect-1.md#F-3
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (route-data and allowlist decisions), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-2 allowlist bullets, Constraints route-branch bullet, Assumptions)
- derivation: n/a (architect's fences at execution.py:25314, :24158, :24320, :23843 cited; the Uniswap SwapRouter02 fact is stated as external, not derived from this tree)
- claim now asserted: the Base router binding is sufficient only if the router speaks the V1 flat ABI, else a Leg-2 encoding change and an ADR; the allowlist AC requires a non-empty Base allowlist naming the router; the quoter value is an entry condition only for the two-hop shape.

### architect-1#F-4 — MAJOR
- source: requirements-architect-1.md#F-4 requirements-tea-1.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-3 credit-evidence decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-3 bullets 3-5, Success signal)
- derivation: n/a (the architect's fences at execution.py:25915-25945 and test_s324_1_4_close_predicate.py:32 are cited in the SPEC)
- claim now asserted: CAP-3 reads the row under a new non-HODL predicate for hash and status, and evidences the credit from the receipt's ERC-20 Transfer log plus the operator's Coinbase record; the Success signal matches.

### dev-1#F-1 — MAJOR
- source: requirements-dev-1.md#F-1
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (route-data decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullet 1, Constraints route-branch bullet)
- derivation: n/a (same data as architect-1#F-2)
- claim now asserted: the Constraints state the route branch is chosen by data and the adjudicated values select two-hop; CAP-1 is pinnable before the Base router decision.

### dev-1#F-2 — MAJOR
- source: requirements-dev-1.md#F-2 requirements-tea-1.md#F-8
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-7 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-7)

- derivation:

```derived
$ grep -n -F 'BASE_DEAD_GLOBAL_PATHS.filter' web/src/components/ConfigEditor/ConfigEditor.jsx
466:      ? BASE_DEAD_GLOBAL_PATHS.filter((p) => getNestedPath(config, p) !== undefined)
```

- claim now asserted: CAP-7 names `safeguards.max_gas_price_gwei` and `gas.priority_fee_floor_gwei`, states the filter at `:466` already yields no row for an absent key (parity pin), names the mutation (drop `!== undefined`), anchors it by symbol, and adds a present-key control.

### dev-1#F-3 — MAJOR
- source: requirements-dev-1.md#F-3 requirements-pm-1.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (allowlist decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-2 allowlist bullets)
- derivation: n/a (the two-hop allowlist check consults the router only: `execution.py:24315-24328`, read in this dispatch)
- claim now asserted: the story records whether the allowlist is consulted and shows a non-empty allowlist naming the router before the PUT; the allowlist edit is agent-staged and operator-fired unless the operator extends authorization by name.

### dev-1#F-4 — MINOR
- source: requirements-dev-1.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-10 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 last bullet, CAP-10 bullet 2)

- derivation:

```derived
$ grep -n -F 'str(ref) == "no gas ceiling configured"' rebalancer/execution.py
11904:                    "gas_ceiling_unset" if str(ref) == "no gas ceiling configured" else ref.reason
```

- claim now asserted: CAP-10 cites `execution.py:11904` as the comparison to replace, and CAP-1 states its change lands outside both pinned spans so no pin is re-captured for it.

### dev-1#F-5 — MINOR
- source: requirements-dev-1.md#F-5
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-3 credit-evidence and OQ decisions), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-2 last bullet, CAP-3 last bullet, OQ-3)
- derivation: n/a (no factual claim about code)
- claim now asserted: the RED-first fixtures target the close-record reader; a failed live quoter read blocks the PUT and live press, not the offline build.

### pm-1#F-1 — MAJOR
- source: requirements-pm-1.md#F-1
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (tagging decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (tag key, CAP-3 bullets 3-4, CAP-4 bullet 1, CAP-9 bullet 1)
- derivation: n/a (no factual claim about code)
- claim now asserted: the press- and window-dependent ACs (CAP-3 live reads, CAP-4 read, CAP-9) carry the tag `[probabilistic/passive-monitoring]` with the discharge predicate named; offline fixtures stay flat.

### pm-1#F-2 — MINOR
- source: requirements-pm-1.md#F-2 requirements-tea-1.md#F-7
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-8 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-8)
- derivation: n/a (counter artifact and close signal cited from carry-over-backlog.md:1644-1648, read in this dispatch)
- claim now asserted: the counter is the LR-5 clean-first-run counter; the latency AC fails when the measurement is absent or uncompared with the `_get` client timeout; root cause is named per test; the record states the counter is weaker than root-cause closure (D-S325-5 locked, so retry-absorbed passes still count clean).

### pm-1#F-3 — MINOR
- source: requirements-pm-1.md#F-3
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-5 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-5 bullet 2)
- derivation: n/a (no factual claim)
- claim now asserted: the item stays closed as delivered and the uncovered patterns move to a new OPEN item.

### pm-1#F-4 — MINOR
- source: requirements-pm-1.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (allowlist decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-2 allowlist bullet)
- derivation: n/a (same as dev-1#F-3)
- claim now asserted: the allowlist AC is a recorded, verifiable gate, not a conditional WHERE.

### tea-1#F-1 — CRITICAL
- source: requirements-tea-1.md#F-1
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-1 discrimination decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullets 1-2)
- derivation: n/a (tea's fences at execution.py:24312, :24158 and test_s321_offramp_native_sizing.py:295 are cited in the SPEC)
- claim now asserted: the CAP-1 test is captured RED pre-story, asserts the positive shape (complete, router not the Polygon default, one transfer of the settlement token to the destination, one SUCCESS row) and has a router-removed paired control.

### tea-1#F-2 — MAJOR
- source: requirements-tea-1.md#F-2
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-1 discrimination decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullet 4)
- derivation: n/a (tea's grep -c settlement count 0 for test_s324_1_2_base_hodl_venue.py is cited in the finding)
- claim now asserted: each of the two pins is re-pinned only if a Base single-hop venue is built, else kept as the unconfigured-route guard that still goes RED when the guard is removed; the architecture record names which.

### tea-1#F-3 — MAJOR
- source: requirements-tea-1.md#F-3
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-1 discrimination decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-1 bullet 6)
- derivation: n/a (tea's fences at execution.py:25574, :24345, :24750 cited)
- claim now asserted: pre-press evidence is an offline live-mode recorder test or read-only quote plus estimateGas, each with a Polygon-default-router control that fails.

### tea-1#F-4 — MAJOR
- source: requirements-tea-1.md#F-4
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-3 credit-evidence decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-3 bullets 4-5)
- derivation: n/a (same as architect-1#F-4)
- claim now asserted: the credit is evidenced from the receipt's Transfer log with a differing-`to` control; the RED-first fixtures target the close-record reader.

### tea-1#F-5 — MAJOR
- source: requirements-tea-1.md#F-5
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-6 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-6 bullets 1-3)
- derivation: n/a (tea's fences at test_s237_1_sweep_tx_idempotency.py:173 and storage.py:305 cited; test_03 at :224 read in this dispatch)
- claim now asserted: the CAP-6 test enters through the embedded caller, records RED pre-fix, uses a storage fake enforcing one pending_unconfirmed row, and pins the reverted-receipt cell as a refusal with the send mock never called.

### tea-1#F-6 — MAJOR
- source: requirements-tea-1.md#F-6
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-10 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-10 bullets 1-3)
- derivation: n/a (no factual claim beyond the `:11904` line derived under dev-1#F-4)
- claim now asserted: CAP-10 pins three read-count cells and a named grep/AST check with a planted-comparison control for the no-string-comparison rule.

### tea-1#F-7 — MAJOR
- source: requirements-tea-1.md#F-7
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-8 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-8)
- derivation: n/a (see pm-1#F-2)
- claim now asserted: CAP-8 requires a per-test root cause with a discriminating fixture or measurement, a measurement-versus-timeout comparison that can fail, and states the weaker counter semantics; excluding retry-absorbed passes from clean is not done because D-S325-5 locks that they count clean.

### tea-1#F-8 — MINOR
- source: requirements-tea-1.md#F-8
- disposition: repaired
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/.memlog.md (CAP-7 decision), _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md (CAP-7 bullets 1-2)
- derivation: n/a (same as dev-1#F-2)
- claim now asserted: the mutation operator (drop the `!== undefined` presence predicate) is named, anchored by symbol, with a present-key control.
seat-complete: requirements-party remediator 1 sha=0d26d0bcf171397e1eae4845222e580af5bbc4daf4d99f2aac12ee0731c4743a findings=21

<!-- shard: 2.md -->
# Repair record — requirements party, shard 2/7, prd.md lines 1167-1195 (closed-sprint index)

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/1.md
- artifact_sha_before: f6bec4c5aecce39096686613775ba4a9e368181501a7f62aa2be608d20e8396c
- artifact_sha_after: 9bb4a0508993c75abb767341b24f6cac681ffbd5202848e179dd23fb36780fed
- advisor: called
- derivations: deferred to the join (section/subject shard)

(before sha is that of prd.md lines 1167-1195, the span this section file was split from.)

### tea-2-F-1 — MAJOR
- source: requirements-tea-2.md#F-1 requirements-architect-2.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/1.md:31

- derivation:

```derived
$ grep -c '^- LR-S322-' _bmad-output/planning-artifacts/s322/locked-requirements.md
9
$ grep -c 'LR-S322-9' _bmad-output/planning-artifacts/prd-history.md
1
```

- claim now asserted: the S322 row names LR-S322-1..8 (text in `prd-history.md` and the slot file) and LR-S322-9 (text only in the slot file; `prd-history.md` cites it once, in FR-S322-9); the slot file carries nine locks.

### tea-2-F-2 — MINOR
- source: requirements-tea-2.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/1.md:3 and :5 (preamble note; column renamed)

- derivation:

```derived
$ grep -c 'full verbatim text has been' _bmad-output/planning-artifacts/prd-history.md
11
```

- claim now asserted: 11 stub sections exist, matching the 11 rows the preamble names.

### tea-2-F-3 — MINOR
- source: requirements-tea-2.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/1.md:21 (S313 row range) and :3 (e9ff06651 anchor)

- derivation:

```derived
$ git grep -n -e '^- \*\*LR-S313-7 ' -e '^- \*\*LR-S313-10 ' -e '^\*\*Capability map (`SPEC.md` §Capabilities):\*\* `CAP-1` ← `LR-S313' e9ff06651 -- _bmad-output/planning-artifacts/prd.md
e9ff06651:_bmad-output/planning-artifacts/prd.md:2359:- **LR-S313-7 (`CO-S308` definition-of-done additions, S313 re-scope findings 2 and 3):**
e9ff06651:_bmad-output/planning-artifacts/prd.md:2383:- **LR-S313-10 (operator directive, verbatim, mid-§5, 2026-09-22):** "I made a change to
e9ff06651:_bmad-output/planning-artifacts/prd.md:2389:**Capability map (`SPEC.md` §Capabilities):** `CAP-1` ← `LR-S313-3(a)`, `CAP-2` ← `LR-S313-3(b)`,
$ grep -c 'MOVED to live prd.md (Rule 13 locks LR-S313-7..10' _bmad-output/planning-artifacts/prd-history.md
1
```

- claim now asserted: the LR-S313-7..10 bullets start at 2359 and LR-S313-10 (five lines from 2383) ends at 2387, so the moved ranges are 2297-2358 and 2388-2484 at `e9ff06651`; 62 + 97 = 159 lines plus the one-line MOVED-to-live comment in the entry (one occurrence) is the 160 lines TEA measured.

### pm-2-F-1 — MINOR
- source: requirements-pm-2.md#F-1
- disposition: skipped (nit)
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/1.md:1 (none made; the "## 4. Non-Functional Requirements" label lives in the lead's map, not in the span, which holds no NFR content)

- derivation: n/a (no factual claim)

- claim now asserted: none.
seat-complete: requirements-party remediator 2 sha=29cabdfdad24b49742f30120071d8bd3610d1b873a8edc0998386278fb13033e findings=4

<!-- shard: 3.md -->
# requirements party repair, shard 3/7, prd `## Sprint 325 — Base sweep → Coinbase offramp` (lines 1199-1252)

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md
- artifact_sha_before: 6e3e1d7bc06ff272c2e63880e4ce3ac52c030c132b0d14a17b808fa4b80ad81f
- artifact_sha_after: 1a5e0823e5aff26eb570d512fd66f8bcd87c07597f9350d1636998e0dac4e3f2
- advisor: called
- derivations: deferred to the join (section/subject shard)

(before = sha256 of prd.md lines 1199-1252, the span the section file was split from; after = the section file's whole-file sha256. The prd-side line of the section's hash fence reads stale until assembly, by design.)

### A-F1 — MAJOR
- source: requirements-architect-3.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7, 54
- derivation:

```derived
$ grep -n -e '^- LR-S325-20 ' _bmad-output/planning-artifacts/s325/locked-requirements.md
24:- LR-S325-20 (D-S325-12, D-S325-14): Base settlement token = `0x833589fcd6edb6e08f4c7c32d4f71b54bda02913` (USDC on Base); the pool stable-side binding is `token0` (native ETH) per D-S325-14, NOT the USDC address; set offramp.settlement_token and stable_token=token0 so execution.py:24108 no longer raises on the non-HODL path.
```

- claim now asserted: LR-S325-20, propagated verbatim from the slot, binds the stable side to `token0`, not the USDC address; the Summary names D-S325-14.

### A-F1-esc — MAJOR
- source: requirements-architect-3.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: FR-S325-2 and FR-S325-1, outside this span, still cite only D-S325-11 and -12 for the staged binding; their owner needs D-S325-14 (`stable_token`/`offramp_token` = `token0`) there.

### A-F2 — MAJOR
- source: requirements-architect-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:13-26
- derivation:

```derived
$ grep -c -i 'deposit_credit' rebalancer/execution.py
0
$ sed -n '25881,25887p' rebalancer/execution.py
        swap_tx_hash: str | None,
        transfer_tx_hash: str | None,
        transfer_amount: int,
        slippage_bps_used: int,
        started_at: float,
        status: str,
        destination_address: str,
```

- claim now asserted: the row records the on-chain transfer only; the PRD states the gap. The on-chain Transfer-log read is named necessary but not sufficient, D-S325-15 is stated not to evidence a given credit, and LR-S325-4's ban on operator-statement-only acceptance is kept.

### A-F2-esc — MAJOR
- source: requirements-architect-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: how the Coinbase-side credit is read in FR-S325-4 is the lead's decision. Option 1: the AC is the on-chain read alone; the credit is then not row-evidenced and the Success signal's "deposit credited" stays unreadable. Option 2: add a Coinbase-side read independent of the sender (an account or deposit read); this adds an AC. Option 3: record the credit as an unresolved risk where no non-operator source exists. No option changes a locked value.

### A-F3 — MAJOR
- source: requirements-architect-3.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7, 53
- derivation:

```derived
$ grep -n -e '^- LR-S325-19 ' _bmad-output/planning-artifacts/s325/locked-requirements.md
23:- LR-S325-19 (D-S325-11, D-S325-15): Base offramp.destination_address = `0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B` — the Matic deposit address, applied on the Base network (same EVM address); the operator confirms Coinbase credits it for USDC on Base (D-S325-15).
```

- claim now asserted: the address stays as locked, and the locked block now carries the operator's confirmation for USDC on Base (D-S325-15); the Summary cites it.

### A-F3-esc — MAJOR
- source: requirements-architect-3.md#F-3
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: a timestamped record of the operator's confirmation before the press is declared ready is an FR-S325-2/-3 entry condition outside this span. Option 1: add it beside LR-S325-5's re-read; Option 2: rely on D-S325-15 as recorded. No locked value changes.

### A-F4 — MINOR
- source: requirements-architect-3.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7, 28, 52-56, 58-75
- derivation:

```derived
$ sed -n '2,25p' _bmad-output/planning-artifacts/s325/locked-requirements.md | shasum -a 256
19b2972a069df46775f1d3714695b593713c6ef0b881bc64838f175d04dfb072  -
$ grep -n -e 'END LOCKED' _bmad-output/planning-artifacts/s325/locked-requirements.md
26:<!-- END LOCKED_REQUIREMENTS -->
```

- claim now asserted: the END-closer prose says the slot carries its own closer (line 26); the slot's blank line 22 is reproduced; a second hash pair covers Source to LR-S325-21; the Summary says OQ-1 to OQ-3 are answered as D-S325-11 to -13. The section's own block hashed to 19b2972a... by hand.

### A-F5 — MINOR
- source: requirements-architect-3.md#F-5
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: the pre-PUT GET recording the live quoter value, and holding the PUT if neither key exists, belong in FR-S325-2, outside this span. The LR-S325-6 / LR-S325-21 source reading is reconciled in this section's anchor note (b).

### D-F1 — MAJOR
- source: requirements-dev-3.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:52-56, 58-75
- derivation: n/a (no factual claim beyond A-F4's fence)
- claim now asserted: the ordered hash check covers all 21 bullets, the slot's blank line is reproduced, and the closing sentence says 21.

### D-F2 — MINOR
- source: requirements-dev-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7
- derivation: n/a (no factual claim)
- claim now asserted: the Summary keeps D-S325-1 to -10 for the item answers and names D-S325-11 to -15.

### D-F2-esc — MINOR
- source: requirements-dev-3.md#F-2 requirements-tea-3.md#F-3
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1352 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: the Operator decisions section, outside this span, still says D-S325-11 to -13 are "unanswered and owed to the operator" and defines no D-S325-14 or D-S325-15, which this Summary and the locked block now cite; its owner reconciles it.

### D-F3 — MINOR
- source: requirements-dev-3.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:77
- derivation: n/a (applies D-S325-13's answer "Use live Base quoter" and LR-S325-6's carve-out as worded)
- claim now asserted: the live config is the source (LR-S325-21); the CO-S317 configuring item stays out of scope (LR-S325-6).

### D-F4 — MINOR
- source: requirements-dev-3.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:77-85
- derivation:

```derived
$ grep -n -e 'which is matic-only' -e 'if stable_token is None:' -e 'async def execute_offramp_sweep' rebalancer/execution.py
24028:    async def execute_offramp_sweep(
24108:        if stable_token is None:
25583:                        progress["error"] = "single-hop offramp needs 1inch, which is matic-only"
25982:                if stable_token is None:
```

- claim now asserted: `:25583` is the matic-only error string in the non-matic single-hop branch; `:24108` is the `stable_token is None` guard in `execute_offramp_sweep` (`:24028`).

### P-F1 — MAJOR
- source: requirements-pm-3.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:58-75
- derivation: n/a (see A-F4's derivation)
- claim now asserted: the fence and the claim both cover 21 bullets.

### P-F2 — MINOR
- source: requirements-pm-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:28, 75
- derivation: n/a (see A-F4's derivation)
- claim now asserted: the slot's own END closer is reproduced, not added by this document.

### P-F3 — MINOR
- source: requirements-pm-3.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7, 70-73
- derivation:

```derived
$ sed -n '/^- LR-S325-7 /,/^- LR-S325-17 /p' _bmad-output/planning-artifacts/s325/locked-requirements.md | grep -o 'CO-S32[0-9]-[A-Z0-9-]*' | sort -u | wc -l
      10
```

- claim now asserted: LR-S325-8 to -17 are the ten items; LR-S325-7 sequences item 3, which LR-S325-10 also carries; LR-S325-7 to -17 name ten distinct `CO-` ids.

### T-F1 — MAJOR
- source: requirements-tea-3.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:58-75
- derivation: n/a (see A-F4's derivation)
- claim now asserted: LR-S325-19 to -21, the on-chain literals, are inside the hashed run (slot 2-25).

### T-F2 — MAJOR
- source: requirements-tea-3.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:13-26
- derivation: n/a (see A-F2's derivation)
- claim now asserted: part (a), the on-chain Transfer-log read, is defined as necessary and discriminating, and the paragraph states it is not sufficient for the Coinbase credit.

### T-F2-esc — MAJOR
- source: requirements-tea-3.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: part (b), a Coinbase-side credit read from a source independent of the sender, lies in FR-S325-4; the options are those of A-F2-esc.

### T-F3 — MINOR
- source: requirements-tea-3.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/2.md:7
- derivation: n/a (no factual claim)
- claim now asserted: the Summary names LR-S325-19 to -21 as the answers to OQ-1 to OQ-3.

### T-F3-esc — MINOR
- source: requirements-tea-3.md#F-3
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1352 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: the reconcile of prd.md:1352 is the Operator decisions owner's, as in D-F2-esc.

### T-F4 — MINOR
- source: requirements-tea-3.md#F-4
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: recording retries-absorbed beside the clean count and a failing-fixture-per-failure AC belong in the LR-S325-12 FR, outside this span; LR-S325-12 and D-S325-5 stay as written.
seat-complete: requirements-party remediator 3 sha=0169ed959f86d7b13a95bdeb86ae7eea4041c6800dd9dc71fd16531b86f8abf4 findings=22

<!-- shard: 4.md -->
# Repair record, requirements party pass, shard 4/7 (prd ### Non-functional requirements (Sprint 325))

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md
- artifact_sha_before: 949a01bc7bc77931e08260ee91b899ef85ce254a7de1b540a984c54b21e28a93
- artifact_sha_after: bb57b49dc637c2cbd436d847b2b6b0ab80498a699ea7af9e0e6b7d9303fe4288
- advisor: unavailable
- derivations: deferred to the join (section/subject shard)

The new code facts the repairs assert are derived in the section file's own `derived` fences (14 derivations, replayed OK at HEAD); entries below point to them.

### requirements-architect-4.md#F-1 — MAJOR
- source: requirements-architect-4.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:12-13, 38-41
- derivation: n/a (derived in the section's code-facts fence: token0 native at yaml:13, `native_input_unsupported` at execution.py:24425-24427, `_offramp_hodl_base` at :23797)
- claim now asserted: the Base pool is native ETH / TEL; a two-hop Leg 2 refuses a native stable side; the route must carry a native-ETH Leg-2 input or settle from native ETH, and changing that refusal is an in-scope, deliberately re-pinned change; extend the existing branch rather than add a path.

### requirements-architect-4.md#F-1 (binding sub-part) — MAJOR
- source: requirements-architect-4.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:36 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: the finding's recommendation to make the stable-side binding an output of the architecture decision, not an operator value, would change a locked value (D-S325-12, D-S325-14, LR-S325-20: binding = token0). The artifact keeps the locked binding and records, in the section, that it fixes which route shapes work. Options for the lead: (a) keep token0 as locked, the route carries the native Leg-2 input (the edit as made); (b) re-open the binding by a new ruling. No recommendation (locked item).

### requirements-architect-4.md#F-2 — MINOR
- source: requirements-architect-4.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:38-41
- derivation: n/a (derived in section fence: pin test fixtures at test_s324_1_2 :333 and test_s321 :302)
- claim now asserted: both pins carry no settlement_token, so they stay unchanged as the unconfigured control under a two-hop shape and are re-pinned only under a single-hop shape.

### requirements-architect-4.md#F-3 — MINOR
- source: requirements-architect-4.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:8, 12, 38
- derivation: n/a (derived in section fence: `v3_swap_router_address` override at execution.py:24159-24161, config.py:690, configSchema.js:607)
- claim now asserted: the router binding is the existing `offramp.v3_swap_router_address` key; a parallel `chains.base.*` router key needs an ADR (Rule 26).

### requirements-dev-4.md#F-1 — MAJOR
- source: requirements-dev-4.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:39
- derivation: n/a (no factual claim; the confirmation is D-S325-15 / LR-S325-19 as locked)
- claim now asserted: the operator's confirmation that Coinbase credits the address for USDC on Base is recorded as an entry condition before the PUT. A minimal-value first press, offered as an alternative, is a scope/process decision and is not added (lead may elect it).

### requirements-dev-4.md#F-2 — MINOR
- source: requirements-dev-4.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:8
- derivation:

```derived
$ grep -n -e '"offramp_token"' -e '"stable_token"' web/src/utils/configSchema.js
111:          "stable_token": {
122:          "offramp_token": {
```

- claim now asserted: the finding's premise that configSchema.js lacks `offramp_token` is refuted (line 122); NFR-S325-4 now names `offramp_token`/`stable_token` = token0 (D-S325-14) as the parity subject, both already in schema and config.

### requirements-dev-4.md#F-3 — MINOR
- source: requirements-dev-4.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:38-56
- derivation: n/a (derived in section fence: `sed -n '24150,24161p'` and the two-hop open/return lines)
- claim now asserted: the "no chain gate" and two-hop branch facts are now backed by the 24150-24161 range and the 24312/25542 lines.

### requirements-pm-4.md#F-1 — MAJOR
- source: requirements-pm-4.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:79
- derivation: n/a (no factual claim)
- claim now asserted: FR-S325-3 states the discharge predicate and the 7-day ceiling from the FR-S325-5 re-read.

### requirements-pm-4.md#F-2 — MAJOR
- source: requirements-pm-4.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:80
- derivation: n/a (derived in section fence: row keys `transfer_tx_hash`, `transfer_amount`, `destination_address` at execution.py:25924-25926)
- claim now asserted: "credited" is the ERC-20 Transfer log in the transfer receipt (to, token, value); row fields are named.

### requirements-pm-4.md#F-3 — MINOR
- source: requirements-pm-4.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:7, 80
- derivation: n/a (no factual claim)
- claim now asserted: FR-S325-6 lands before FR-S325-4's persistence ACs (NFR-S325-3).

### requirements-pm-4.md#F-4 — MINOR
- source: requirements-pm-4.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:81-82
- derivation: n/a (no factual claim; sources are LR-S325-5 and LR-S325-18 in locked-requirements.md)
- claim now asserted: AC8 and the "lead interpretation" are sourced to the locked file; FR-16 says what it adds (the no-substitute prohibition), and is kept as its own id.

### requirements-tea-4.md#F-1 — MAJOR
- source: requirements-tea-4.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:38-42
- derivation: n/a (derived in section fence: two-hop entry 24150-24154, branch 24312/25542, REFUSAL at test_s321:246, :295 control)
- claim now asserted: the pin inventory lists every two-hop pin with go-RED/stay-green, a RED-first router-absent fixture never resolving the Polygon router, and the unconfigured cells are enumerated.

### requirements-tea-4.md#F-2 — MAJOR
- source: requirements-tea-4.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:38-40
- derivation: n/a (no factual claim)
- claim now asserted: re-pin targets are defined for the unconfigured cell (zero signs, zero log calls, reason literal named) and the configured cell (decoded token, recipient, amount; no 1inch; no `_offramp_hodl_base`).

### requirements-tea-4.md#F-3 — MAJOR
- source: requirements-tea-4.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:42
- derivation: n/a (no factual claim; the existing dry-run branch and lock acquire at execution.py:24128-24137 are as the finding derives)
- claim now asserted: the trace runs offline or on a fork, never a live-instance dry run, with a simulated-at-recorded-block artifact and a RED predicate.

### requirements-tea-4.md#F-4 — MAJOR
- source: requirements-tea-4.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:80
- derivation: n/a (derived in section fence: row keys at execution.py:25924-25926 and HODL-only pre-balance key at :25945)
- claim now asserted: the credited predicate is the receipt Transfer log; timeout's non-SUCCESS literal is named by the story before the fixture; the HODL read-back shape is not copied.

### requirements-tea-4.md#F-5 — MAJOR
- source: requirements-tea-4.md#F-5
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:7, 39
- derivation: n/a (no factual claim)
- claim now asserted: the PUT is gated on a pre-PUT running-image/commit read-back containing FR-S325-1 (and FR-S325-9); a PUT record without it is RED.

### requirements-tea-4.md#F-6 — MINOR
- source: requirements-tea-4.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:9 (new NFR-S325-5)
- derivation: n/a (no factual claim)
- claim now asserted: each re-capture carries an old-pin-fails capture and a one-byte-mutation-RED capture, and a `git log -L` single-change count.

### requirements-tea-4.md#F-7 — MINOR
- source: requirements-tea-4.md#F-7
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/3.md:81
- derivation: n/a (no factual claim)
- claim now asserted: the press-ready re-read record carries timestamp, Base block and balances read, with a RED fixture for an older-block or substituted pre-balance read.
seat-complete: requirements-party remediator 4 sha=0c0e41b82bb1daf33700548650b0c153592379263439874e9a0daaf26f1bd08f findings=18

<!-- shard: 5.md -->
# Requirements party repair, shard 5/7, prd carry-over items (lines 1297-1349)

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md
- artifact_sha_before: ce434dc85ad47ab97b69616f4184642252f76e18eefeb0c8e0e5fdf79b3cc71a
- artifact_sha_after: fd8beb92f97c666f7e91afb61656fa9ddbd15278a6f3fc603d520c33df14757e
- advisor: called
- derivations: replayed 6

### requirements-architect-5.md#F-4 — MINOR
- source: requirements-architect-5.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:12
- derivation:

```derived
$ grep -n -F -e 'GasPriceRefusal(GAS_PRICE_ABOVE_CEILING' -e 'async def _execute_layer_chunked(' -e 'async def _execute_burn(' rebalancer/execution.py
6013:    async def _execute_layer_chunked(
12296:    async def _execute_burn(
17825:            raise GasPriceRefusal(GAS_PRICE_ABOVE_CEILING, "no gas ceiling configured")
17828:            raise GasPriceRefusal(GAS_PRICE_ABOVE_CEILING)
```

- claim now asserted: the producer at 17825 lies outside the `_execute_layer_chunked` to `_execute_burn` span that holds line 11904, so the attribute is set at the unpinned raise site and read at 11904; `str(exc)` stays byte-unchanged so the SA-5 assertion stays green; a mutation-RED decoupling AC is required.

### requirements-architect-5.md#F-6 — MINOR
- source: requirements-architect-5.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:9
- derivation: n/a (no factual claim; the section's citation fence derives lines 1635 and 8697)
- claim now asserted: the second copy in `server/tests/test_161_6_retry_request.py` gets a stated disposition, and the `_retries=0` test at 8697 stays.

### requirements-dev-5.md#F-1 — MINOR
- source: requirements-dev-5.md#F-1 requirements-pm-5.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:46
- derivation:

```derived
$ grep -n -F -e 'async def _post_verify(' -e 'async def _execute_sweep(' rebalancer/execution.py
19364:    async def _execute_sweep(
19878:    async def _post_verify(
```

- claim now asserted: the `_execute_sweep` body runs from 19364 up to the next def `_post_verify` at 19878.

### requirements-dev-5.md#F-2 — MINOR
- source: requirements-dev-5.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:6
- derivation: n/a (no factual claim; names the existing terminal status `confirmed` and the existing `update_sweep_tx_status` route, with `cleared_by` a literal the story fixes)
- claim now asserted: FR-S325-9's fixture oracle for the confirmed-receipt branch is status `confirmed`, `cleared_at` set, a fixed `cleared_by` literal.

### requirements-pm-5.md#F-1 — MAJOR
- source: requirements-pm-5.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:10
- derivation:

```derived
$ grep -n -o -F -e 'against the AC3/AC4/AC5 predicates' -e 'closes when all three reads run GREEN on a non-zero organic window' -e 'The ceiling triggers disposition review' _bmad-output/planning-artifacts/carry-over-backlog.md
1654:against the AC3/AC4/AC5 predicates
1655:closes when all three reads run GREEN on a non-zero organic window
1656:The ceiling triggers disposition review
```

- claim now asserted: FR-S325-13 is tagged `probabilistic/passive-monitoring` and its discharge predicate is the backlog item's own (all three reads GREEN on a non-zero organic window, a zero-row window never greens, the ceiling triggers disposition review, not PASS).

### requirements-pm-5.md#F-2 — MINOR
- source: requirements-pm-5.md#F-2 requirements-tea-5.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:9
- derivation: n/a (no new code claim; the section's fence derives the `_retry_request` and `_get` lines)
- claim now asserted: the first-pass failure signature is an entry condition, an offline fixture is RED through the current wrapper and GREEN through the `_get` default, the cold-latency AC names ms, first-run against warm, at least 3 samples and the backoff-budget comparison, it is record-only for the value and fails on an absent artifact, and "surfaced" names retried test names plus `[RETRY]` lines.

### requirements-pm-5.md#F-3 — MINOR
- source: requirements-pm-5.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:3 and 11
- derivation: n/a (no factual claim)
- claim now asserted: AC6's predicate is restated inline and the FR-S325-14 bound is the first read plus one retry.

### requirements-tea-5.md#F-1 — MAJOR
- source: requirements-tea-5.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:3 and 4
- derivation: n/a (the seat's own fence stands: the predicate admits only SUCCESS rows)
- claim now asserted: a companion read has outcomes (a) pass, (b) routed as a money-path defect, (c) held as not-yet-pressed, and `$1` is sourced from the S324 PUT record; FR-S325-7 closes only on (a).

### requirements-tea-5.md#F-2 — MAJOR
- source: requirements-tea-5.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:6
- derivation:

```derived
$ grep -n -F -e 'await self._execute_sweep(' -e 'await self._storage.get_pending_sweep_tx()' rebalancer/execution.py
4834:                        await self._execute_sweep(action, gas_estimate, session_id, result, last_burn_sqrt_price)
21096:                await self._execute_sweep(
23117:                _pending_row = await self._storage.get_pending_sweep_tx()
23421:                await self._execute_sweep(
23549:                _cleanup_row = await self._storage.get_pending_sweep_tx()
```

- claim now asserted: RED fixtures enter `_execute_sweep` through an embedded caller (4834 or 21096), not the standalone path whose guard at 23117 already handles the row; one RED-first fixture per outcome, with zero `eth_sendRawTransaction` calls in the in-mempool case.

### requirements-tea-5.md#F-2b — MAJOR
- source: requirements-tea-5.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:6 (escalated)
- derivation: n/a (a decision, not a code claim)
- claim now asserted: the seat asks which branch takes a `pending_unconfirmed` row whose receipt exists with on-chain `status: 0`. The text of D-S325-1 and LR-S325-10 does not state the rule, so the PRD carries no sentence for it. Options and effect: (1) clear to `confirmed` and proceed, so the sweep resumes and the row is recorded as confirmed though the transaction reverted; (2) clear to `reverted` and proceed, so the sweep resumes with the row recorded truthfully and `get_pending_sweep_tx` no longer sees it; (3) refuse the send, so the sweep halts until an operator clears the row.

### requirements-tea-5.md#F-3 — MAJOR
- source: requirements-tea-5.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:12
- derivation: n/a (the 17825, 17828 and 11904 lines are in the architect F-4 fence above and the seat's own fence)
- claim now asserted: FR-S325-15 requires a decoupling fixture that is mutation-RED against the current line 11904 (either direction), a control at 17828 keeping `ref.reason`, states that the SA-5 pin at 137 stays, and says the span re-capture is not evidence.

### requirements-tea-5.md#F-5 — MAJOR
- source: requirements-tea-5.md#F-5
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:10
- derivation: n/a (the backlog derivation is under requirements-pm-5.md#F-1 above)
- claim now asserted: FR-S325-13 states the zero-organic-row outcome (never greens, the roll stays held) and what the ceiling does (disposition review, not PASS), by the backlog item's own text.

### requirements-tea-5.md#F-6 — MINOR
- source: requirements-tea-5.md#F-6
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:11
- derivation: n/a (no new code claim)
- claim now asserted: an all-reads-fail fixture asserts exactly 2 reads and a story-named exhaustion outcome, mutation-RED at plus one; the subscribe path gets its own fixture or is stated out of scope.

### requirements-tea-5.md#F-7 — MINOR
- source: requirements-tea-5.md#F-7
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:7
- derivation:

```derived
$ grep -n -F -e 'INSERT INTO sweep_pending_tx' rebalancer/storage.py
1949:                INSERT INTO sweep_pending_tx
$ grep -n -F -e 'insert_sweep_pending_tx(' rebalancer/execution.py
19683:                        await self._storage.insert_sweep_pending_tx(
19840:                    await self._storage.insert_sweep_pending_tx(
```

- claim now asserted: the only inserts into `sweep_pending_tx` are the two calls inside `_execute_sweep`, `execute_offramp_sweep` is not one of its callers, and the ordering evidence is the deploy record (FR-S325-9 image digest live before the Coinbase image).

### requirements-tea-5.md#F-7b — MINOR
- source: requirements-tea-5.md#F-7
- disposition: escalated
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:7 (escalated)
- derivation: n/a (a decision on a locked requirement)
- claim now asserted: LR-S325-7 states the Coinbase sweep writes through the same `sweep_pending_tx` path, which the current offramp path does not. Options and effect: (1) FR-S325-1 or the architecture states the Coinbase route's `sweep_pending_tx` write and an offline test pins it, which keeps LR-S325-7's reason and adds a build obligation to the headline route; (2) FR-S325-10 is restated as a plain operator-ordered deploy rule without the coupling claim, which keeps the deploy order and drops the reason; the section keeps LR-S325-7's words unchanged meanwhile.

### requirements-tea-5.md#F-8 — MINOR
- source: requirements-tea-5.md#F-8
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:5
- derivation: n/a (no factual claim)
- claim now asserted: the read enumerates filters via `describe-metric-filters` with a count, a matching sample per pattern with a match count of 1 or more, and a non-matching control with 0; an unmatched positive sample is a failed read.

### requirements-tea-5.md#F-9 — MINOR
- source: requirements-tea-5.md#F-9
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/4.md:8
- derivation: n/a (the section's fence derives line 466 and test lines 444 and 455)
- claim now asserted: the absent-key test targets the mutant "remove the `.filter(...)` predicate", and the render of an absent schema-declared Base gas key is asserted positively in both the unit and e2e tests.
seat-complete: requirements-party remediator 5 sha=c354528fb60671b5f249c1165af9184a54e1c15928da7ccc246b8c00a7fb3ae6 findings=17

<!-- shard: 6.md -->
# Requirements party repair, shard 6/7 (prd `### Operator decisions`, lines 1350-1413)

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md
- artifact_sha_before: 039649d405138577e364a3f365750332a6a2507ab9f6a915f1421f6a514ee699
- artifact_sha_after: 384f00dcb97b3b961ca809bdf7a0196f2c966ec8c869120e39f623c9d620f73b
- advisor: called
- derivations: replayed 6

The before sha is the sha256 of `_bmad-output/planning-artifacts/prd.md` lines 1350-1413 (the section's bytes at split). The section file is edited in place; the join reassembles it into prd.md. Locked values were read from `s325/locked-requirements.md` LR-S325-19..21 (already carrying D-S325-14/-15) and carried unchanged.

### F-1 — MAJOR
- source: requirements-architect-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:3-23, 58-74

- derivation:

```derived
$ grep -n -x -F -e 'The coinbase deposit address for Base is the same address as used for Matic, but on the Base network.' -e '0x833589fcd6edb6e08f4c7c32d4f71b54bda02913' -e 'Use live Base quoter' -e 'token0 (ETH side)' -e 'Confirmed for USDC on Base' _bmad-output/operator-answers-history.md
9641:The coinbase deposit address for Base is the same address as used for Matic, but on the Base network.
9652:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913
9663:Use live Base quoter
9674:token0 (ETH side)
9685:Confirmed for USDC on Base
$ grep -n -F 'destination_address: "0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B"' config/rebalancer.yaml
296:  destination_address: "0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B"
```

- claim now asserted: the preamble says all fifteen decisions are answered; the sub-heading is "Answered decisions"; D-S325-11..15 carry LR-S325-19, -20, -20, -19, -21 and their answer-line cites; the fence lists the five new answer lines; the 0xF0E1 literal is this PRD's resolution from `config/rebalancer.yaml:296`.

### F-2 — MAJOR
- source: requirements-architect-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:63-68

- derivation:

```derived
$ grep -n -E '^  (pair|token0|token1):' config/rebalancer-base.yaml
12:  pair: ETH/TEL
13:  token0: '0x0000000000000000000000000000000000000000'
14:  token1: '0x7E13B43065380aCdeC1c2d138c579cBbbafA0731'
$ grep -n -F -e 'if stable_token is None:' -e '_V3_SWAP_ROUTER = ' -e 'and settlement_token_addr.lower() != token1_addr.lower()' -e 'TWO-HOP PATH (S207-1)' rebalancer/execution.py
24108:        if stable_token is None:
24153:            and settlement_token_addr.lower() != token1_addr.lower()
24158:        _V3_SWAP_ROUTER = "0xE592427A0AEce92De3Edee1F18E0157C05861564"
24308:            # TWO-HOP PATH (S207-1): TEL → stable_addr/WETH (Leg 1, pool-internal) →
25982:                if stable_token is None:
$ grep -n -E '"enum": \["token0", "token1", None\]' rebalancer/config.py
374:                        "enum": ["token0", "token1", None],
382:                        "enum": ["token0", "token1", None],
```

- claim now asserted: D-S325-12 is split; the settlement-token half is answered (USDC, `:9652`) and the binding half is D-S325-14, answered `token0 (ETH side)` (`:9674`), the operator's own answer. The reach states two-hop on, Leg 2's input the native zero address, Leg 2's router the Polygon constant, and these as inputs to the architecture step's route decision.

### F-2 — MAJOR
- source: requirements-architect-6.md#F-2
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: FR-S325-2 (part 3, outside this shard) still attributes the binding to "(D-S325-11, D-S325-12)"; it should also cite D-S325-14 (binding `token0`) and D-S325-15. The serial remediator owns it.

### F-3 — MINOR
- source: requirements-architect-6.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:72-74
- derivation: n/a (the `execution.py:24084` quoter resolution and `ConfigError` are the pre-existing cited facts)
- claim now asserted: D-S325-13's reach names the pre-PUT live GET of `chains.base.v3_quoter_v2_address` as FR-S325-2's entry condition, recorded beside the readback, RED when absent or zero; an absent key halts the PUT and goes back to the operator, and the agent writes no quoter value.

### F-1 — MAJOR
- source: requirements-dev-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:3, 58, 72-74
- derivation: n/a (no factual claim)
- claim now asserted: no "unanswered" or "owed" wording remains in this part; D-S325-13's "very likely resolves one" inference is removed.

### F-1 — MAJOR
- source: requirements-dev-6.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1347 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: line 1347's "its value is an entry condition" wording lies in part 4, outside this shard; the serial remediator owns it.

### F-2 — MAJOR
- source: requirements-dev-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:63-68
- derivation: n/a (the derivations are under this record's first F-2 entry)
- claim now asserted: the binding is `token0` per D-S325-14 (LR-S325-20), so FR-S325-2's body is buildable from this part.

### F-3 — MINOR
- source: requirements-dev-6.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:5-23, 60
- derivation: n/a (the answer lines are derived under this record's first F-1 entry; the section's fence replays them)
- claim now asserted: answer-line cites `:9641`, `:9652`, `:9663`, `:9674`, `:9685` are in the section and its fence; the 0xF0E1 value is marked as derived from the Matic config.

### F-4 — MINOR
- source: requirements-dev-6.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:3
- derivation: n/a (the two "Re-baseline" answers sit at `:9520` and `:9597` in the section's fence)
- claim now asserted: a note says the two Re-baseline answers differ in text and are told apart by line number; "all ten" is replaced by "all fifteen".

### F-1 — MAJOR
- source: requirements-pm-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:3, 58
- derivation: n/a (no factual claim)
- claim now asserted: the block is retitled "Answered decisions" and the preamble says all fifteen are answered.

### F-2 — MINOR
- source: requirements-pm-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:5-23
- derivation: n/a (answer lines derived under this record's first F-1 entry)
- claim now asserted: the answers to D-S325-11..15 are in the replayed fence with their history lines.

### F-3 — MINOR
- source: requirements-pm-6.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:66-68, 72-74
- derivation: n/a (derivations under this record's first F-2 entry)
- claim now asserted: the binding is recorded as D-S325-14 `token0`, and D-S325-13 says the value is read at the PUT, not inferred.

### F-1 — MAJOR
- source: requirements-tea-6.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:63-68
- derivation: n/a (derivations under this record's first F-2 entry). The finding's repair option (a), an open half, is superseded by the operator's answer D-S325-14 (`:9674`).
- claim now asserted: the discriminating check is a byte-equal compare of the read-back `offramp_token`/`stable_token` against `token0`, so a `token1` body goes RED; two-hop is the reached branch.

### F-1 — MAJOR
- source: requirements-tea-6.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1297-1349 (escalated)
- derivation: n/a (no factual claim)
- claim now asserted: FR-S325-1's own text (part 4, outside this shard) must state that its offline `chain: base` tests exercise the two-hop branch; D-S325-12's reach states the reach, the FR text is the serial remediator's.

### F-2 — MAJOR
- source: requirements-tea-6.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:3-23, 58-62
- derivation: n/a (derivations under this record's first F-1 entry)
- claim now asserted: D-S325-11..15 sit under "Answered decisions", the fence carries the answers, and the address literal is attributed to this PRD.

### F-3 — MINOR
- source: requirements-tea-6.md#F-3
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:62, 65

- derivation:

```derived
$ grep -n -F -e '    if not addr:' -e 'eth_utils not available — skip ERC-55' rebalancer/config.py
1033:    if not addr:
1042:        # eth_utils not available — skip ERC-55 check (test environments)
```

- claim now asserted: the validator returns early on an empty address (`config.py:1033`) and skips the checksum without `eth_utils` (`:1042`), so the check that catches a wrong address is a case-insensitive byte-equal compare of the read-back value against the literal.

### F-4 — MINOR
- source: requirements-tea-6.md#F-4
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/5.md:72-74
- derivation: n/a (same as architect F-3)
- claim now asserted: the "very likely (SPEC assumption)" inference is replaced by the pre-PUT live read that goes RED when the key is absent or zero.
seat-complete: requirements-party remediator 6 sha=b942a18147bc158ce39ba4e449bebd7da58699192dabbda6411b563fff2fd5b6 findings=17

<!-- shard: 7.md -->
# Requirements party repair, shard 7/7 (prd `### Research Findings`)

- artifact: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/6.md
- artifact_sha_before: a757ea8a933848ea2957221b5beaecc6186d3f1b1091ac89d30d89e1a0ffcbd6
- artifact_sha_after: 70ed1375fa8b16091674d4b3ea13e7b1e4012e8fdd0e2727dfaac8d9029039ea
- advisor: called
- derivations: deferred to the join (section/subject shard)

### F-1 — MAJOR
- source: requirements-pm-7.md#F-1 requirements-architect-7.md#F-1 requirements-tea-7.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/6.md:3

- derivation:

```derived
$ grep -c -E '^- LR-S325-(19|20|21) ' _bmad-output/planning-artifacts/prd.md
3
```

- claim now asserted: the three OQs were put to the operator, are ANSWERED as D-S325-11 to -13 and locked as LR-S325-19 to -21; the token0 stable-side binding (D-S325-14) and the live-quoter derivation (D-S325-13) carry forward as entry conditions. D-S325-14 is defined by sibling sections of the same repair round, not yet in the assembled prd.md.

### F-1 (line 1352) — MAJOR
- source: requirements-pm-7.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1352 (escalated)

- derivation: n/a (no factual claim)
- claim now asserted: pm asked line 1352's "unanswered and owed to the operator" claim be aligned to the ANSWERED D-S325-11 to -13; that line is outside this section.

### F-1 (tea) — MAJOR
- source: requirements-tea-7.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/6.md:14

- derivation:

```derived
$ grep -n -F 'token0' _bmad-output/planning-artifacts/s325/locked-requirements.md
24:- LR-S325-20 (D-S325-12, D-S325-14): Base settlement token = `0x833589fcd6edb6e08f4c7c32d4f71b54bda02913` (USDC on Base); the pool stable-side binding is `token0` (native ETH) per D-S325-14, NOT the USDC address; set offramp.settlement_token and stable_token=token0 so execution.py:24108 no longer raises on the non-HODL path.
```

- claim now asserted: CAP-2 maps LR-S325-6, -19, -20, -21; -20 names the token0 binding per the anchor (tea's "bound to the same token" wording would contradict it and was not applied). This map entry now goes beyond SPEC.md CAP-2's intent, which cites LR-S325-6 only; the SPEC side is escalated below.

### F-1 (tea, FR-S325-2 AC) — MAJOR
- source: requirements-tea-7.md#F-1
- disposition: escalated
- edit: _bmad-output/planning-artifacts/prd.md:1291 (escalated)

- derivation: n/a (no factual claim)
- claim now asserted: the FR-S325-2 readback AC lies outside this section. Options, both on locked values: (a) the AC pins destination_address 0xF0E1f76150C040875f2f95A271F61DeE4E8e3A3B, settlement_token 0x833589fcd6edb6e08f4c7c32d4f71b54bda02913 and stable_token = token0, so a wrong value fails the readback; (b) the AC checks presence and validity only, so any checksummed wrong address stays green.

### F-1 (tea, SPEC CAP-2 and prd.md LR line) — MAJOR
- source: requirements-tea-7.md#F-1
- disposition: escalated
- edit: _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md:30 (escalated)

- derivation: n/a (no factual claim)
- claim now asserted: SPEC.md CAP-2 intent cites only LR-S325-6, so the map labelled `(SPEC.md §Capabilities)` now exceeds it; options are to add -19, -20, -21 to the SPEC intent or to keep the PRD map as the wider trace. Also prd.md:1236 (LR-S325-20 as written) says to bind offramp_token/stable_token to the settlement token while the anchor (locked-requirements.md:24) says token0; the prd line is outside this section.

### F-2 / F-1 — MINOR
- source: requirements-architect-7.md#F-2 requirements-dev-7.md#F-1
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/6.md:14

- derivation:

```derived
$ grep -c -F '(LR-S325-8, LR-S325-15, LR-S325-3)' _bmad-output/specs/s325/base-sweep-coinbase-offramp/SPEC.md
1
```

- claim now asserted: CAP-4 maps LR-S325-8, -15, -3, matching the SPEC's CAP-4 intent line.

### F-2 — MINOR
- source: requirements-pm-7.md#F-2
- disposition: repaired
- edit: _bmad-output/planning-artifacts/s325/shards/requirements-party-repair/prd/sections/6.md:14

- derivation:

```derived
$ grep -c -E '^- \*\*FR-S325-1 \(CAP-1\) \(← LR-S325-2\).*\(LR-S325-1\)' _bmad-output/planning-artifacts/prd.md
1
```

- claim now asserted: FR-S325-1's heading cites LR-S325-2 and its body cites LR-S325-1; the CAP-1 map entry says so.
seat-complete: requirements-party remediator 7 sha=fea9d33a4ef20e686da49da14c2545c3efc1a6e9f99181dda6d8e249cf0bcf32 findings=8

