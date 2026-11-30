#!/usr/bin/env python3 -I
"""Session-start phase minutes: for each pipeline session, from first record to the first step-file Read, attribute each interval
(previous event -> this call's result) to this call's class (generation gap + tool run). Input ev.jsonl. Sprints 323 and 324 (and 322 for context)."""
import json, re, collections
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
def cls(e):
    n, a = e[2], e[3]
    if n == 'Read':
        if re.search(r'steps/route', a): return 'read route.md'
        if 'snapshot' in a: return 'read snapshot'
        return 'read other'
    if n == 'ToolSearch': return 'ToolSearch'
    if n == 'AskUserQuestion': return 'AskUserQuestion'
    if n == 'Skill': return 'Skill'
    if n.startswith('mcp__advisor'): return 'advisor'
    if 'ctx_' in n: return 'ctx_*'
    if n == 'Bash':
        if 'pipeline-paused.flag' in a: return 'pause flag'
        if 'resume-preflight' in a: return 'resume-preflight'
        if 'check-owed' in a: return 'check-owed'
        if 'snapshot-update' in a or 'validate-artifact-budget' in a or 'conservation' in a: return 'snapshot ops'
        return 'bash other'
    return n
for sp in (322, 323, 324):
    tot = collections.Counter(); n = 0; first = []
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        ev = s['events']
        if not ev: continue
        prev = ev[0][0]; started = False; n_s = 0
        for e in ev:
            if e[1] == 'cb': break
            if e[1] != 'tu': continue
            if e[2] == 'Read' and '/steps/' in e[3] and not re.search(r'steps/(route[^/]*|handoff)\.md', e[3]) and 'extensions' not in e[3]:
                break
            end = e[6] if len(e) > 6 else e[0]
            tot[cls(e)] += end - prev; prev = end; n_s += 1
        n += 1; first.append(ev[0][0])
    print('s%d sessions %d total min %.1f' % (sp, n, sum(tot.values()) / 60), {k: round(v / 60, 1) for k, v in tot.most_common()})
