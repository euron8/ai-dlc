#!/usr/bin/env python3 -I
import json, re, collections
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
C = [c for c in json.load(open(D + 'tagged2.json')) if not c['err'] and c['text']]
P = {
 'stale-summary/next-step': r"summary['’]?s?[^.]{0,60}(stale|superseded)|(stale|superseded)[^.]{0,40}summary|do(n['’]t| not) (re-)?dispatch|already (been )?dispatched|do not re-fire",
 'unverified-claim (nothing in transcript backs it)': r"(nothing|no (validator|command|read|tool)[^.]{0,30}) (in|after|shows)[^.]{0,40}(transcript|window|compaction|this session)|unverified|not backed|unsupported|no evidence",
 'refused call assumed done (hook denied, never ran)': r"(was|were) (refused|denied|blocked)[^.]{0,60}(never|did not|didn['’]t|none of it)|never ran|never landed|did not run|neither (it|of)",
 'pause-flag / fire-state reset': r"pause flag|pipeline-paused|fire[- ]state|context_reminders|fire-field",
 'ctx_search detour (stale Nov-09 rows)': r"ctx_search[^.]{0,80}(stale|irrelevant|noise|old|nov(ember)?[- ]?0?9|feb)|(stale|irrelevant|noise)[^.]{0,60}ctx_search",
 'beat/--since/deliverable path wrong': r"beat[^.]{0,80}(wrong|mismatch|--since|epoch|stale)|--since[^.]{0,60}(epoch|iso)",
 'hand-recorded gate row / evidence wrong': r"(hand[- ]?recorded|hand-written|copied from|mirrored|fabricated|invented)",
 'operator approval claimed': r"operator[^.]{0,40}(approv|authoriz|pre-approved)|approval[^.]{0,40}(does not exist|not in|unsupported)",
 'truncated read (snapshot/step file omitted chars)': r"omitted|truncat|cut off|elided",
 'wrong timestamp / invented date': r"invented[^.]{0,30}(time|stamp|date)|estimated[^.]{0,20}time|date -u|clock",
}
res = collections.defaultdict(collections.Counter); tot = collections.Counter()
for c in C:
    tot[c['tp']] += 1; t = c['text']
    for k, p in P.items():
        if re.search(p, t, re.I): res[k][c['tp']] += 1
tps = ['R', 'G1', 'G2', 'I', 'V1', 'V2', 'P', 'OTHER']
print('advice texts by tp:', {t: tot[t] for t in tps}, 'total', sum(tot.values()))
for k in P: print('%-52s total %3d | ' % (k, sum(res[k].values())) + ' '.join('%s %d' % (t, res[k][t]) for t in tps))
