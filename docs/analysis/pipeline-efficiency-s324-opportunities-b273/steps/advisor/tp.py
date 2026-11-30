#!/usr/bin/env python3 -I
"""Touchpoint tag per advisor call + stats. In: calls.json. Out: tagged.json, prints tables."""
import json, re, collections, statistics
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
C = json.load(open(D + 'calls.json'))
def tag(c):
    nx = ' '.join(n + ' ' + a for n, a in c['nxt'])
    pt = ' '.join(c['pre_text'])
    if c['comp_ln'] and c['digread'] and c['advs_before'] == 0 and not c['gate_ok_before']: return 'R'
    if re.search(r'\bG1\b|gate[- ]entry|gate entry', pt): return 'G1'
    if re.search(r'\bG2\b|before (the )?(gate )?clos|gate close|close consult', pt): return 'G2'
    if re.search(r'\bV2\b', pt): return 'V2'
    if re.search(r'\bV1\b|after (a )?repair|repair record', pt): return 'V1'
    if re.search(r'\bP\b[- ]?touchpoint|touchpoint P\b|beat 2/|slow teammate', pt): return 'P'
    if re.search(r'R[- ]touchpoint|touchpoint R\b|post-?compact|recovery (complete|done)|\bR consult|Rule 32 R\b', pt): return 'R'
    if re.search(r'git push|gh pr (merge|create)|git merge|deploy', nx, re.I) or re.search(r'before (the |a )?(push|merge|deploy)|\bI[- ]touchpoint|touchpoint I\b|irreversible', pt, re.I): return 'I'
    if re.search(r'gate-checkpoint\.sh[^"]*close', nx): return 'G2'
    if re.search(r'gate-checkpoint|gate-transition|gate-run', nx): return 'G1'
    if c['comp_ln'] and c['advs_before'] == 0 and not c['gate_ok_before']: return 'R'
    return 'OTHER'
for c in C: c['tp'] = tag(c)
json.dump(C, open(D + 'tagged.json', 'w'))
cnt = collections.Counter(c['tp'] for c in C); print(cnt)
for tp in sorted(cnt):
    xs = [c['secs'] for c in C if c['tp'] == tp and c['secs'] is not None]
    er = sum(1 for c in C if c['tp'] == tp and c['err']); nr = sum(1 for c in C if c['tp'] == tp and c['noresult'])
    print(tp, len(xs), 'sum_s', round(sum(xs)), 'med', round(statistics.median(xs), 1) if xs else None, 'max', round(max(xs)) if xs else None, 'err', er, 'noresult', nr)
xs = [c['secs'] for c in C if c['secs'] is not None]
print('ALL', len(xs), round(sum(xs)), round(sum(xs) / 3600, 2), 'h', 'median', statistics.median(xs))
print('err total', sum(c['err'] for c in C), 'noresult', sum(c['noresult'] for c in C))
