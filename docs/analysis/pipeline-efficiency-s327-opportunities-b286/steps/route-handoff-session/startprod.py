#!/usr/bin/env python3 -I
"""Per pipeline session start (before its first compaction): minutes from first event to the first PRODUCTIVE call (Agent, Edit, Write, or Bash that is not
read-only and not snapshot-update/pause-flag/preflight/check-owed/git-add-commit of chore files), operator-ask minutes (AskUserQuestion run) removed;
calls before it; KB read from owed-derivations.last; fresh vs resume. Input ev.jsonl. Control: >0 sessions classified."""
import json, re, collections, statistics as S
D = '/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
RO = re.compile(r'^\s*(cat|ls|head|tail|wc|grep|git (status|log|diff|branch|rev-parse|show|fetch|ls-remote|rev-list)|date|sed -n|echo|test|\[|find|stat|awk|bash scripts/ai-dlc/(resume-preflight|validate-held-stories|sprint-status)|scripts/ai-dlc/(check-owed|sprint-status|validate-held))')
BK = re.compile(r'snapshot-update|pause|resume-preflight|check-owed|git (add|commit)|rm -f _bmad-output|touch _bmad-output|ToolSearch|validate-held')
def productive(e):
    if e[2] in ('Agent', 'Edit', 'Write'): return True
    if e[2].endswith('ctx_execute') or e[2] == 'Read': return False
    if e[2] == 'Bash':
        a = e[3]
        if RO.match(a) or BK.search(a): return False
        return True
    return False
rows = []
for s in ses:
    if 'ai-dlc' not in s['skills'] or s['sprint'] not in (324, 325, 326, 327): continue
    ev = s['events']
    if not ev: continue
    t0 = ev[0][0]; ask = 0.0; n = 0; ow = 0; owk = 0; fresh = False; pre = False; tp = None; calls_to = None
    for e in ev:
        if e[1] == 'cb': break
        if e[1] != 'tu': continue
        end = e[6] if len(e) > 6 else e[0]
        if e[2] == 'AskUserQuestion' and tp is None: ask += end - e[0]
        if e[2] == 'Read' and 'owed-derivations' in e[3]: ow += 1; owk += e[4]
        if e[2] == 'Read' and 'route-fresh-start' in e[3]: fresh = True
        if e[2] == 'Bash' and 'resume-preflight' in e[3]: pre = True
        n += 1
        if tp is None and productive(e): tp = e[0]; calls_to = n
    rows.append((s['sprint'], s['sess'][:8], 'fresh' if fresh else ('resume' if pre else 'other'), None if tp is None else round((tp - t0 - ask) / 60, 1), round(ask / 60, 1), calls_to, ow, owk // 1024))
for sp in (324, 325, 326, 327):
    x = [r for r in rows if r[0] == sp]
    for r in x: print(r)
    y = [r[3] for r in x if r[3] is not None and r[2] == 'resume']
    print('s%d sessions %d | resume sessions with a productive call %d: median %.1f min mean %.1f sum %.1f | owed-derivations.last reads %d, %d KB' % (
        sp, len(x), len(y), S.median(y) if y else 0, S.mean(y) if y else 0, sum(y), sum(r[6] for r in x), sum(r[7] for r in x)))
