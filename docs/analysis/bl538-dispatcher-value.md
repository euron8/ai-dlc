# BL-538: what the round-dispatcher is worth

Read from the graph lead transcripts, sprints s321 to s327, at the pin `EXTRACT_WIN_END=2026-12-22T15:00:00Z`. s327 was in flight, so its figures are floors. Executed `Agent` calls only, duplicates removed. Each figure names its source: a script below, or a hand read with its session and UTC time.

| Mechanism | Failure caught |
|---|---|
| BL-538 round-dispatcher | A delay and lead context: the lead compacted inside a live round of 15 or more members in 13 of 32 lead-run rounds and 3 of 33 dispatched rounds; in the s325 stories party the last four seats went out about three minutes after that compaction |

Sources of that row: the counts are `growth.py`'s `rounds>0` column, first table below, less one lead-run round (s324, `a8a5d24b`, 2026-11-24T16:27:40Z): `growth.py` prints 7 for the 15-24 lead band, but all 20 of its members had finished 31 seconds before the compaction, and one resumed later. Hand read. The delay is a hand read of lead session `f4f0c775`: compaction 05:00:37Z on 2026-12-03, the lead's text "Recovery complete ... then dispatch wave 5" 05:03:10Z, the four seats launched 05:03:35Z. The link is the order of events and the lead's own text, not a measured cause; about 21 seats were running when wave 4 went out at 04:57:21Z, so wave 5 may have been ready earlier.

## From first dispatch to last member finished (medians)

Source: `growth.py`, the `pre 0` lines, with one change: the 15-24 lead band's last column reads 6 where `growth.py` prints 7, for the s324 round named above.

| Members | Run by | Rounds | Lead turns | Lead minutes | Context growth | Rounds with a compaction |
|---|---|---|---|---|---|---|
| 8-14 | dispatcher | 15 | 9 | 0.8 | 5k | 1 |
| 8-14 | lead | 80 | 22 | 1.7 | 40k | 21 |
| 15-24 | dispatcher | 18 | 14 | 0.8 | 10k | 1 |
| 15-24 | lead | 15 | 26 | 2.6 | 72k | 6 |
| 25-49 | dispatcher | 6 | 12 | 0.8 | 11k | 0 |
| 25-49 | lead | 17 | 37 | 3.9 | 107k | 7 |
| 50 or more | dispatcher | 9 | 25 | 1.7 | 31k | 2 |

## The same rounds, from 15 minutes earlier, so that preparation is counted (medians)

Source: `growth.py`, the `pre 15` lines.

| Members | Run by | Rounds | Lead turns | Lead minutes | Context growth | Rounds with a compaction |
|---|---|---|---|---|---|---|
| 8-14 | dispatcher | 15 | 82 | 7.8 | 98k | 5 |
| 8-14 | lead | 80 | 80 | 7.6 | 143k | 51 |
| 15-24 | dispatcher | 18 | 85 | 7.6 | 96k | 8 |
| 15-24 | lead | 15 | 68 | 10.4 | 163k | 14 |
| 25-49 | dispatcher | 6 | 65 | 6.1 | 98k | 4 |
| 25-49 | lead | 17 | 75 | 8.1 | 196k | 9 |
| 50 or more | dispatcher | 9 | 100 | 9.4 | 156k | 7 |

With preparation counted, rounds of 15 or more members with a compaction read 19 of 33 dispatched and 23 of 32 lead-run, and lead turns are mixed. The dispatcher mostly moves compactions out of the live round and lowers context growth; it does not clearly lower the lead's total turns.

## The entry's own measure, idle lead wakes

Quoted from the BL-538 readings of batches 270, 274 and 285, not taken again: `idle_wakes_by_role.py` over each sprint's lead transcripts.

| Sprint | Idle wakes | Share | Per story |
|---|---|---|---|
| s321 (baseline) | 520 of 1,070 | 49% | 20.8 |
| s322 | 143 of 538 | 27% | not recorded |
| s323 | 181 of 485 | 37% | not recorded |
| s324 | 174 of 737 | 24% | 9.2 |
| s325 | 152 of 538 | 28% | 15.2 |
| s326 | 230 of 417 | 55% | not recorded |

Below the baseline in s325, up from s324, and above the baseline in s326. The entry calls s326 not a close reading; that sprint had no planning steps and a part-hosted lead. None of this is proof of the dispatcher's effect: the rounds above are the evidence it is kept on.

## Whether a compaction cost a lead-run round its members

All 14 lead-run rounds that `rounds.py` counts, the s324 one above included, of 15 or more members in which the lead compacted were checked with `members_finished.py`.

- In 13 of them every launched seat's transcript ends on a normal text reply. That does not show that each deliverable was accepted, and it cannot see a seat that was never launched.
- In the other, the s321 stories elicitation (session `df04e9cd`, first spawn 2026-11-04T11:37:07Z), 12 of 26 seats were stopped unfinished at 12:12:01Z by a handoff the operator asked for, not by the compaction. The next session (`c2d27b66`) dispatched shards again. Hand read.
- In one of the 13, the s323 sprint-review rerun (session `64926214`, first spawn 2026-11-19T17:48:36Z), the lead relaunched the wrong seats after cap refusals at 17:51:48Z and 17:52:10Z: three seats (qa 17, qa 18, qa cross) sat undispatched until 17:58:57Z, about 7 minutes, and three others (qa 12, 13, 14) ran twice. The error came before the compaction, which did not cause it. All 95 seats were delivered in the end. Hand read; the lead says so at line 9875.

The other lead-run rounds were not searched for undispatched seats. The comparison with the dispatched rounds' 11 cap refusals, all launched again, is therefore not a rate.

## The dispatcher's own failures (59 dispatchers)

59 is the count of ` D ` rows that `rounds.py` prints. Unless marked, each item is a hand read of the dispatcher's closing message and the lead's next turns, at the session and spawn time given.

- Three launched nothing: s323 stories pass 2, a safety stop (`53b4296a`, 2026-11-18T08:38:18Z); s323 sprint-review party retry, a rate limit (`64926214`, 2026-11-19T17:38:05Z); s324 requirements pass 2, spawned as a remediator, which has no `Agent` tool (`02774920`, 2026-11-23T13:51:03Z). One more with no member, the s327 architecture pass 3 (`3616ea71`, 2026-12-15T19:39Z), made 10 tool calls and left no closing message; its cause was not read.
- One died on a rate limit without writing its return file: s323 sprint-review party (`64926214`, 2026-11-19T17:23:06Z). 39 of 95 seats were complete by the lead's own count, not recounted; the lead ran the remaining seats itself.
- One returned 47.2 minutes after its last member finished: s323 elicitation repair (`53b4296a`, 2026-11-18T06:21:12Z), on a wrong flag in the lead's brief. The minutes are the `lag` column of `rounds.py`; the cause is a hand read.
- One shortened its members' prompts: s324 stories party (`6192971c`, 2026-11-24T02:43:32Z), 76 seats run again from 03:21:38Z. About $49.9 and 24 minutes, quoted from `docs/analysis/pipeline-efficiency-s324-opportunities-b273/findings/step-stories.md`, not derived again.
- One member was never launched: s324 test-strategy pass 5 cross seat, refused twice by the dispatch guard on its brief (`aaafe3c2`, 2026-11-25T15:51:46Z); a second dispatcher ran it at 16:01:04Z.
- Eleven spawns were refused at the concurrency cap (the `cap` column of `rounds.py` on ` D ` rows, 8 in s321 and 1 each in s324, s326 and s327). All 11 were launched again: each has a later successful spawn with the same description, a check made by hand.

## Limits

- The rounds are not matched by sprint, step or lead model.
- A lead-run round is a burst of 8 or more spawns with gaps of 150 seconds or less, so a later wave can be missed or split. Gate adjudicators, developers, code reviewers, ops and protected-path editors are left out.
- No lead-run burst reached 50 members, so that band has no comparison; the s325 sprint-review party, 55 seats, counts as two bursts.
- Lead minutes are response-producing time, capped at 15 minutes a response.
- s327 stories pass 5 is left out of both tables: its window holds about five hours of idle time.

## Commands

`OUT` is an empty directory. The scripts read `EXTRACT_ROOT` (default `~/.claude/projects/-Users-n8-git-graph`) up to `EXTRACT_WIN_END`, and write only to `OUT`.

    export EXTRACT_WIN_END=2026-12-22T15:00:00Z
    python3 -I docs/analysis/bl538-dispatcher-value/index_spawns.py OUT
    python3 -I docs/analysis/bl538-dispatcher-value/rounds.py OUT
    python3 -I docs/analysis/bl538-dispatcher-value/growth.py OUT
    python3 -I docs/analysis/bl538-dispatcher-value/members_finished.py OUT
