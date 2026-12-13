#!/usr/bin/env python3 -I
"""Handoffs: window = first Read of steps/handoff.md -> the `touch ... .driver/handoff` call (or end of session / next handoff read).
Per handoff: minutes, tool calls, push call count and push minutes (tool run), advisor calls, TaskStop, wait-for-deliverable beats, HANDOFF GUARD stop-hook fires,
snapshot-update calls, Agent calls (must be 0 by the one-beat rule). Input ev.jsonl."""
import json, re, collections, statistics as S
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
rows = []
for s in ses:
    ev = s['events']
    hs = [i for i, e in enumerate(ev) if e[1] == 'tu' and e[2] == 'Read' and re.search(r'steps/handoff\.md', e[3])]
    # group consecutive chunk reads of the same handoff (within 10 calls)
    starts = []
    for i in hs:
        if not starts or i - starts[-1][-1] > 60: starts.append([i])
        else: starts[-1].append(i)
    for g in starts:
        i0 = g[0]; end = None
        for j in range(i0, len(ev)):
            e = ev[j]
            if e[1] == 'tu' and e[2] == 'Bash' and (('.driver/handoff' in e[3] and 'touch' in e[3]) or 'handoff-run.sh finish' in e[3]):
                end = j; break
        completed = end is not None
        if end is None: end = min(len(ev) - 1, i0 + 400)
        w = ev[i0:end + 1]
        t0 = w[0][0]; t1 = w[-1][6] if (w[-1][1] == 'tu' and len(w[-1]) > 6) else w[-1][0]
        c = collections.Counter(); push = 0.0; npush = 0
        for e in w:
            if e[1] == 'sh' and 'HANDOFF GUARD' in e[3]: c['guard_fire'] += 1
            if e[1] == 'cb': c['compaction'] += 1
            if e[1] == 'hu': c['human'] += 1
            if e[1] != 'tu': continue
            c['calls'] += 1
            if e[2] == 'Agent': c['Agent'] += 1
            if e[2] == 'TaskStop': c['TaskStop'] += 1
            if e[2].startswith('mcp__advisor') or e[2] == 'advisor': c['advisor'] += 1
            if e[2] == 'Bash':
                if 'git push' in e[3]:
                    npush += 1
                    if len(e) > 6: push += e[6] - e[0]
                if 'wait-for-deliverable' in e[3]: c['beat'] += 1
                if 'snapshot-update' in e[3]: c['snap'] += 1
                if 'handoff-run.sh' in e[3]: c['hrun'] += 1
        rows.append((s['sprint'], s['sess'][:8], round((t1 - t0) / 60, 1), completed, round(push / 60, 1), npush, dict(c)))
for sp in (323, 324, 325, 326):
    x = [r for r in rows if r[0] == sp]
    print('== s%d handoffs %d (completed %d) minutes sum %.1f median %.1f | push-call minutes %.1f | calls sum %d median %s | guard fires %d | Agent calls %d | TaskStop %d | beats %d | advisor %d | snapshot-update %d | compactions inside %d | human turns %d'
          % (sp, len(x), sum(1 for r in x if r[3]), sum(r[2] for r in x), S.median([r[2] for r in x] or [0]), sum(r[4] for r in x), sum(r[6].get('calls', 0) for r in x), S.median([r[6].get('calls', 0) for r in x] or [0]),
             sum(r[6].get('guard_fire', 0) for r in x), sum(r[6].get('Agent', 0) for r in x), sum(r[6].get('TaskStop', 0) for r in x), sum(r[6].get('beat', 0) for r in x),
             sum(r[6].get('advisor', 0) for r in x), sum(r[6].get('snap', 0) for r in x), sum(r[6].get('compaction', 0) for r in x), sum(r[6].get('human', 0) for r in x)))
    if sp in (325, 326):
        for r in x: print('   ', r)
