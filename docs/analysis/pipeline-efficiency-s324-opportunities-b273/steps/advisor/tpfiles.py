#!/usr/bin/env python3 -I
import json, random, re
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
C = json.load(open(D + 'tagged.json'))
ok = [c for c in C if not c['err'] and c['text']]
random.seed(324)
sets = {}
for tp in ('G1', 'G2', 'I'):
    pool = [c for c in ok if c['tp'] == tp]
    sets[tp] = sorted(random.sample(pool, 30), key=lambda c: (c['ts']))
sets['VPR'] = sorted([c for c in ok if c['tp'] in ('V1', 'V2', 'P')], key=lambda c: c['ts'])
meta = {}
for name, rows in sets.items():
    out = []
    for n, c in enumerate(rows):
        t = re.sub(r'^advisor-mcp consulted \(model \w+, session transcript\) \| ', '', c['text'] or '')
        out.append('### %s-%02d  %s ln%d %s tagged=%s s=%.0f' % (name, n, c['sess'][:6], c['ln'], c['ts'][5:16], c['tp'], c['secs'] or -1))
        for p in c['pre_text']: out.append('  LEAD-BEFORE: ' + re.sub(r'\s+', ' ', p)[:420])
        out.append('  ADVICE: ' + re.sub(r'\s+', ' ', t)[:1500])
        for p in c['post'][:12]: out.append('  AFTER: ' + p[:230])
        meta['%s-%02d' % (name, n)] = dict(sess=c['sess'], ln=c['ln'], ts=c['ts'], tp=c['tp'])
    open(D + 'dossier_%s.txt' % name, 'w').write('\n'.join(out) + '\n')
    print(name, len(rows), len('\n'.join(out)))
json.dump(meta, open(D + 'tp_meta.json', 'w'))
