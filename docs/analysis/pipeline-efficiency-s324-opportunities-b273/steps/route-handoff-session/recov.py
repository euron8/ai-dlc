#!/usr/bin/env python3 -I
"""Post-compaction recovery per compaction. Input ev.jsonl (ev.py). Windows:
 A = compact summary record -> first tool_use that is not Read/Grep/Glob (previous report's lib.py definition); calls = tool_use count before it.
 B = compact summary -> first Agent/Write/Edit or mutating Bash (git commit/push, snapshot-update, gate-run, touch, rm, mkdir, join/wait scripts).
Read bytes by class inside window A and inside the first 30 tool calls after the compaction.
Usage: recov.py [pipeline|all]"""
import json, re, sys, statistics as S, collections
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
mode = sys.argv[1] if len(sys.argv) > 1 else 'pipeline'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
def rclass(a):
    p = a.split('@')[0]
    if 'pipeline-snapshot' in p: return 'snapshot'
    if 'postcompact-digest' in p: return 'digest'
    if p.endswith('/SKILL.md') or '/ai-dlc/SKILL' in p: return 'skill'
    if '/steps/' in p or '/extensions/steps' in p: return 'step'
    return 'other'
MUT = re.compile(r'git (commit|push|add)|snapshot-update|gate-run|touch |rm |mkdir|wait-for-deliverable|render-brief|resume-preflight|verdict\.sh|\.sh')
def mutating(e):
    if e[2] in ('Agent', 'Write', 'Edit', 'NotebookEdit'): return True
    if e[2] == 'Bash' and MUT.search(e[3]) and not re.match(r'\s*(cat|ls|head|tail|wc|grep|git (status|log|diff|branch|rev-parse|show)|date|sed -n|echo)\b', e[3]): return True
    return False
res = collections.defaultdict(list)
for s in ses:
    if mode == 'pipeline' and 'ai-dlc' not in s['skills']: continue
    ev = s['events']
    for i, e in enumerate(ev):
        if e[1] != 'cb': continue
        t0 = e[0]
        # start after cs
        j = i + 1
        while j < len(ev) and ev[j][1] != 'cs' and j < i + 4: j += 1
        j = j + 1 if j < len(ev) and ev[j][1] == 'cs' else i + 1
        a_calls = 0; a_end = None; b_end = None; rb = collections.Counter(); rn = collections.Counter()
        first30 = collections.Counter(); first30n = collections.Counter(); k = 0; aA = True
        fname = None; adv = None
        for x in ev[j:]:
            if x[1] == 'cb': break
            if x[1] != 'tu': continue
            k += 1
            if x[2] == 'Read':
                c = rclass(x[3])
                if k <= 30: first30[c] += x[4]; first30n[c] += 1
                if aA: rb[c] += x[4]; rn[c] += 1
            if aA and x[2] not in ('Read', 'Grep', 'Glob'):
                aA = False; a_end = x[0]; fname = x[2]
            elif aA: a_calls += 1
            if adv is None and (x[2].startswith('mcp__advisor') or x[2] == 'advisor'): adv = k
            if b_end is None and mutating(x): b_end = x[0]
            if k > 60 and a_end and b_end: break
        res[s['sprint']].append(dict(sess=s['sess'][:8], t=t0, post=int(e[3] or 0), a_calls=a_calls, a_s=(a_end - t0) if a_end else None, b_s=(b_end - t0) if b_end else None,
                                     rb=dict(rb), rn=dict(rn), f30=dict(first30), f30n=dict(first30n), first=fname, adv=adv))
def stat(v): return (round(S.median(v), 1), round(S.mean(v), 1), round(sum(v), 1)) if v else None
print('mode', mode)
for sp in (321, 322, 323, 324):
    r = res[sp]
    if not r: print(sp, 'none'); continue
    A = [x['a_s'] for x in r if x['a_s'] is not None]; B = [x['b_s'] for x in r if x['b_s'] is not None]
    print('== s%d compactions %d | window A: n %d median/mean/sum_s %s h=%.2f | calls median %s mean %.1f | window B: n %d median/mean/sum_s %s h=%.2f'
          % (sp, len(r), len(A), stat(A), sum(A) / 3600, S.median(x['a_calls'] for x in r), S.mean(x['a_calls'] for x in r), len(B), stat(B), sum(B) / 3600))
    print('   postTokens median %.0fK mean %.0fK' % (S.median(x['post'] for x in r) / 1e3, S.mean(x['post'] for x in r) / 1e3))
    for key, lab in (('rb', 'window A read KB per compaction (mean)'), ('f30', 'first-30-calls read KB per compaction (mean)')):
        tot = collections.Counter()
        for x in r:
            for c, b in x[key].items(): tot[c] += b
        print('   %s: %s' % (lab, {c: round(b / len(r) / 1024, 1) for c, b in tot.items()}))
    n30 = collections.Counter()
    for x in r:
        for c, b in x['f30n'].items(): n30[c] += b
    print('   first-30 reads per compaction (mean count):', {c: round(b / len(r), 2) for c, b in n30.items()})
    print('   first call after reads:', dict(collections.Counter(x['first'] for x in r).most_common(6)))
    print('   advisor within first 30 calls: %d of %d; median k %s' % (sum(1 for x in r if x['adv'] and x['adv'] <= 30), len(r), S.median([x['adv'] for x in r if x['adv']] or [0])))
json.dump({str(k): v for k, v in res.items()}, open(D + 'recov_%s.json' % mode, 'w'))
