# What the lead took from finding and repair records (s327, to the pin)

Reader eff-recordreads, asked after the report was written, for the builder of the round digest (BL-819). Population:
the five s327 pipeline lead sessions to 2026-12-23T06:00Z, executed calls. One call is one assistant message classed by
its first tool, the rule of `steps/lead-time/bsub.py`. Scripts: `steps/record-reads/`. These figures were not
re-derived by a second reader.

- **Reproduction.** 1,327 record calls and 220 listings by the earlier rule (the report has 1,326 and 220); 1,292 and
  209 once failed and denied calls are dropped; 1,320 and 215 counting every executed tool call.
- **A findings digest cannot remove all of the 2.71 h.** 206 of the 1,292 touch only round briefs or focus files, and
  30 also write a file.

## By kind and tool (n=1,292)

| Kind | Read | grep | sed, awk, head, tail, cat, wc | ctx | other | total |
|---|--:|--:|--:|--:|--:|--:|
| Repair record or part | 99 | 277 | 109 | 31 | 23 | 539 |
| Several kinds in one call | 0 | 117 | 70 | 7 | 13 | 207 |
| Round brief or focus file | 12 | 88 | 86 | 8 | 12 | 206 |
| Merged adversarial pass | 33 | 116 | 19 | 23 | 6 | 197 |
| Resolution | 26 | 33 | 10 | 2 | 0 | 71 |
| Party | 1 | 19 | 9 | 0 | 1 | 30 |
| Elicitation | 0 | 19 | 5 | 3 | 0 | 27 |
| Shard file | 0 | 7 | 2 | 0 | 0 | 9 |
| Other | 0 | 3 | 1 | 2 | 0 | 6 |
| Total | 171 | 679 | 311 | 76 | 55 | 1,292 |

`look.sh` made 0 of these calls and 1 of all 5,406 lead Bash calls (control: 2,034 name `scripts/ai-dlc`). 129 of the
171 Reads used an offset or limit. Another 62 shard-content reads sit in the listings bucket.

## What the searches asked for (710 Bash calls with a parsed pattern)

| Field family | Calls |
|---|--:|
| Finding heading or id | 127 |
| Section headings | 61 |
| Artifact sha or bytes | 57 |
| Disposition or escalated | 56 |
| Completion marker | 53 |
| Shard headings | 53 |
| `source:` | 31 |
| Resolution or `resolves_divergence` | 31 |
| Severity | 28 |
| Verdict | 27 |
| Counts or blocking | 27 |
| `edit:` | 21 |
| `closes` | 18 |
| `repair_introduced`, underived | 18 |

130 sed uses were plain line ranges: much of the reading is by position.

## After a merge or a join

| Script | Invocations | Confirmed | Query or help | Refused | No success line |
|---|--:|--:|--:|--:|--:|
| `merge-adversarial-shards.sh` | 77 | 18 | 26 | 21 | 12 |
| `join-remediator-shards.sh` | 173 | 42 | 99 | 22 | 10 |

| Up to the next action | After a merge (18) | After a join (42) |
|---|---|---|
| Record reads, total and median | 99, 4 | 76, 1 |
| Events with no record read | 2 | 19 |
| Engine-script, step-prose, other reads | 40, 49, 42 | 23, 12, 48 |
| Next action | escalation 5, partition 4, commit 4, operator question 2, snapshot row 2, brief generation 1 | brief generation 19, hand-written brief 9, dispatch 4, escalation 4, snapshot row 3, other 3 |

Fields named in the patterns, by event. Merge: finding heading or id 12, severity 9, shard headings 8, counts 7,
verdict 6, `resolves_divergence` 5, `repair_introduced` 5. Join: disposition or escalated 7, `closes` 4, finding
heading 3, completion marker 2. These windows hold 175 of the 1,292 record reads.

## The listings bucket (n=209)

Brief content read 69, shard content read 62, other content read 33, pure listing 32, map or plan file 13. Next action:
hand-written brief 38, other edit 38, merge 35, dispatch 16, wait 15, brief generation 14, partition 12, other 41.

## From a compaction to the first productive call (72 windows of 74)

612 read-only Bash calls (the route reader counted 581) and 724 Reads.

| Bash | Calls | Read | Calls |
|---|--:|---|--:|
| `git log` | 44 | `pipeline-snapshot.md` | 180 |
| `git status` | 30 | `postcompact-digest.md` | 133 |
| `git diff` | 25 | `stories-test-strategy.md` | 65 |
| `git branch` | 22 | `requirements.md` | 61 |
| `git show` | 20 | `architecture.md` | 44 |
| grep of `prd.md` | 20 | `carry-over-evaluation.md` | 29 |
| grep of the pending-decisions file | 19 | `gate-validation.md` | 23 |
| grep of `join-remediator-shards.sh` | 16 | `_gate-procedures.md` | 10 |
| grep of the current adversarial pass | 14 | `join-remediator-shards.sh` | 8 |
| `python3`, unclassed | 13 | `gen-round-briefs.sh` | 7 |

## Not measured (all available in the transcripts)

What drove the 1,117 record reads outside the merge and join windows; what the Read ranges displayed, so use of a
finding's quoted text is not established; hours or bytes per kind; whether the 12 merges and 10 joins with no success
line succeeded; which calls recover live teammates.
