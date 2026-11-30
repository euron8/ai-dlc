#!/usr/bin/env python3 -I
"""Session start per pipeline session (skills has 'ai-dlc'): first record -> first route read, first step-file read (steps/*.md other than route*.md, handoff.md),
first Agent; tool calls before first step-file read, by class. Input ev.jsonl. Output printed."""
import json, re, collections, statistics as S
from datetime import datetime
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
def cls(e):
    n, a = e[2], e[3]
    if n == 'Read':
        if re.search(r'steps/route', a): return 'read-route'
        if 'snapshot' in a or 'sprint-snapshot' in a: return 'read-snapshot'
        if 'SKILL' in a: return 'read-skill'
        return 'read-other'
    if n == 'ToolSearch': return 'toolsearch'
    if n in ('AskUserQuestion',): return 'ask'
    if n.startswith('mcp__advisor') or n == 'advisor': return 'advisor'
    if n.endswith('ctx_execute') or n.endswith('ctx_batch'): return 'ctx_execute'
    if n == 'Bash':
        if 'snapshot-update' in e[3] or 'snapshot' in e[3]: return 'bash-snapshot'
        if 'pause' in e[3]: return 'bash-pause'
        if 'preflight' in e[3] or 'check-owed' in e[3] or 'recover.sh' in e[3]: return 'bash-preflight'
        return 'bash-other'
    return n
rows = []
for s in ses:
    if 'ai-dlc' not in s['skills']: continue
    ev = s['events']
    if not ev: continue
    t0 = ev[0][0]
    # session start only; compaction segments excluded: stop at first cb
    first_route = first_step = first_agent = None
    calls = collections.Counter(); ncall = 0; tool_bytes = 0
    for e in ev:
        if e[1] == 'cb': break
        if e[1] != 'tu': continue
        a = e[3]; el = (e[0] - t0) / 60
        if e[2] == 'Read' and re.search(r'steps/route[^/]*\.md', a) and first_route is None: first_route = el
        if e[2] == 'Read' and '/steps/' in a and not re.search(r'steps/(route[^/]*|handoff)\.md', a) and 'extensions' not in a and first_step is None:
            first_step = el; break
        if e[2] == 'Agent' and first_agent is None: first_agent = el
        calls[cls(e)] += 1; ncall += 1; tool_bytes += e[4]
    fresh = any(e[1] == 'tu' and e[2] == 'Read' and 'route-fresh-start' in e[3] for e in ev)
    rows.append((s['sprint'], s['sess'][:8], s['first'][5:16], round(first_route, 1) if first_route is not None else None,
                 round(first_step, 1) if first_step is not None else None, round(first_agent, 1) if first_agent is not None else None, ncall, tool_bytes // 1024, fresh, dict(calls)))
for r in sorted(rows): print(r[:9], r[9])
for sp in (321, 322, 323, 324):
    x = [r for r in rows if r[0] == sp and r[4] is not None]
    if x:
        print(sp, 'n(with step read)', len(x), 'sum min to first step read', round(sum(r[4] for r in x), 1), 'median', round(S.median(r[4] for r in x), 1), 'calls sum', sum(r[6] for r in x), 'median', S.median(r[6] for r in x), 'KB', sum(r[7] for r in x))
