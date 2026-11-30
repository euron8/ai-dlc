#!/usr/bin/env python3 -I
"""(a) snapshot-update result classes over ALL calls (timestamped rows only: api-request-blob rows repeat history and carry no timestamp).
(b) implementation.md re-reads in first 30 calls after a compaction: s323 (whole-file mandates) vs s324 narrowed vs s324 whole: KB and read calls per compaction.
(c) the 40 'push has NOT landed' guard fires of s324: was a git push tool_result carrying backgroundTaskId (no later completion) before each fire?
(d) session start split resume vs fresh, AskUserQuestion time removed."""
import json, re, collections, statistics as S
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
# (a)
for sp in (323, 324):
    c = collections.Counter()
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        pend = set()
        for l in open(R + s['sess'] + '.jsonl'):
            if 'snapshot-update' not in l and not pend: continue
            try: r = json.loads(l)
            except Exception: continue
            if not r.get('timestamp'): continue
            m = r.get('message', {}); cc = m.get('content') if isinstance(m, dict) else None
            if not isinstance(cc, list): continue
            for b in cc:
                if b.get('type') == 'tool_use' and b['name'] == 'Bash' and 'snapshot-update.sh' in b['input'].get('command', ''): pend.add(b['id'])
                elif b.get('type') == 'tool_result' and b.get('tool_use_id') in pend:
                    pend.discard(b['tool_use_id'])
                    x = b.get('content'); t = x if isinstance(x, str) else ' '.join(y.get('text', '') for y in x if isinstance(y, dict))
                    c['calls'] += 1
                    if 'REFUSED by the budget' in t: c['budget-refused'] += 1
                    elif 'REFUSED by the stamp' in t: c['stamp-refused'] += 1
                    elif 'REFUSED by the conservation' in t: c['conservation-refused'] += 1
                    elif 'REFUSED' in t or 'refused' in t: c['other-refused'] += 1
    print('(a) s%d' % sp, dict(c))
# (b)
o = json.load(open(D + 'recov2.json'))
for lab, sel in (('s323 all (whole-file mandates)', lambda a: a['sprint'] == 323), ('s324 narrowed', lambda a: a['sprint'] == 324 and a['narrowed']), ('s324 whole', lambda a: a['sprint'] == 324 and not a['narrowed'])):
    x = [a for a in o if sel(a) and a['step'] == 'implementation.md']
    if not x: print('(b)', lab, 'none'); continue
    kb = [sum(nb for kk, fp, off, lim, nb in a['reads'] if fp.endswith('steps/implementation.md')) / 1024 for a in x]
    nc = [sum(1 for kk, fp, off, lim, nb in a['reads'] if fp.endswith('steps/implementation.md')) for a in x]
    allc = [len(a['reads']) for a in x]
    print('(b) implementation.md recoveries %-32s n %3d  implementation.md KB/compaction mean %.1f median %.1f  reads/compaction %.2f  all reads in first 30 calls %.1f' % (lab, len(x), S.mean(kb), S.median(kb), S.mean(nc), S.mean(allc)))
# also gate-validation / other step
for sp in (323, 324):
    x = [a for a in o if a['sprint'] == sp]
    gv = sum(nb for a in x for kk, fp, off, lim, nb in a['reads'] if fp.endswith('gate-validation.md')) / 1e6
    gvn = sum(1 for a in x for kk, fp, off, lim, nb in a['reads'] if fp.endswith('gate-validation.md'))
    non = sum(nb for a in x for kk, fp, off, lim, nb in a['reads'] if fp.startswith('steps/') and not fp.endswith('gate-validation.md')) / 1e6
    print('(b2) s%d gate-validation.md MB %.2f (%d reads); other step files MB %.2f over %d compactions' % (sp, gv, gvn, non, len(x)))
# (c)
tot = 0; withbg = 0; detail = []
for s in ses:
    if s['sprint'] != 324: continue
    bgpush = {}  # task id -> (tool_use ts) for push tool_results with backgroundTaskId; closed on a task-notification naming the id
    open_bg = set(); pushids = set()
    for l in open(R + s['sess'] + '.jsonl'):
        try: r = json.loads(l)
        except Exception: continue
        if not r.get('timestamp'): continue
        m = r.get('message', {}); cc = m.get('content') if isinstance(m, dict) else None
        if isinstance(cc, list):
            for b in cc:
                if b.get('type') == 'tool_use' and b['name'] == 'Bash' and re.search(r'git push', b['input'].get('command', '')): pushids.add(b['id'])
                if b.get('type') == 'tool_result' and b.get('tool_use_id') in pushids:
                    tid = (r.get('toolUseResult') or {}).get('backgroundTaskId') if isinstance(r.get('toolUseResult'), dict) else None
                    if tid: open_bg.add(tid)
        txt = cc if isinstance(cc, str) else (' '.join(b.get('text', '') for b in cc if isinstance(b, dict)) if isinstance(cc, list) else '')
        if txt.startswith('<task-notification') or 'task-notification' in txt[:40]:
            for tid in list(open_bg):
                if tid in txt: open_bg.discard(tid)
        if txt.startswith('Stop hook feedback') and 'HANDOFF GUARD' in txt[:60] and 'push has NOT landed' in txt:
            tot += 1
            if open_bg: withbg += 1; detail.append((s['sess'][:8], r['timestamp'][11:19], sorted(open_bg)[:1]))
print('(c) push-NOT-landed guard fires in s324 %d; with a backgrounded git push (backgroundTaskId, no completion notice yet) open at the time: %d' % (tot, withbg), detail[:6])
# (d)
import datetime
for sp in (323, 324):
    rows = []
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        ev = s['events']; t0 = ev[0][0]; pre = False; ask = 0.0; n = 0; kind = 'fresh'; end = None
        for e in ev:
            if e[1] == 'cb': break
            if e[1] != 'tu': continue
            if e[2] == 'Bash' and 'resume-preflight' in e[3]: kind = 'resume'
            if e[2] == 'Read' and 'route-fresh-start' in e[3]: kind = 'fresh'
            if e[2] == 'Read' and '/steps/' in e[3] and not re.search(r'steps/(route[^/]*|handoff)\.md', e[3]) and 'extensions' not in e[3]:
                end = e[0]; break
            n += 1
            if e[2] == 'AskUserQuestion' and len(e) > 6: ask += e[6] - e[0]
        if end is None: continue
        has_pf = any(e[1] == 'tu' and e[2] == 'Bash' and 'resume-preflight' in e[3] for e in ev[:200])
        has_fs = any(e[1] == 'tu' and e[2] == 'Read' and 'route-fresh-start' in e[3] for e in ev[:200])
        rows.append((s['sess'][:8], 'fresh' if has_fs else ('resume' if has_pf else 'resume(pre-preflight)' if sp == 323 else 'other'), (end - t0 - ask) / 60, n, ask / 60))
    for k in sorted(set(r[1] for r in rows)):
        x = [r for r in rows if r[1] == k]
        print('(d) s%d %s n %d lead minutes (operator ask removed) sum %.1f median %.1f mean %.1f | calls sum %d median %s | ask min removed %.1f' % (sp, k, len(x), sum(r[2] for r in x), S.median(r[2] for r in x), S.mean(r[2] for r in x), sum(r[3] for r in x), S.median(r[3] for r in x), sum(r[4] for r in x)))
