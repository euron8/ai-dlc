#!/usr/bin/env python3 -I
import json, re, sys
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
S = json.load(open(D + 'dossiers.json'))
OK = [(i, r) for i, r in enumerate(S) if 'adv' in r]
a, b = int(sys.argv[1]), int(sys.argv[2]); advn = int(sys.argv[3]) if len(sys.argv) > 3 else 900
for k, (i, r) in enumerate(OK[a:b], a):
    print('### k=%d idx=%d %s#%d ln%d %s %s s=%.0f den=%d' % (k, i, r['sess'][:6], r['n'], r['adv']['ln'], r['cts'][5:16], 'EARLY' if r['pop'].startswith('advisor before') else 'LATE', r['adv']['secs'] or -1, r['denied']))
    pre = r['pre']
    says = [l for l in pre if l.startswith('SAY')]; th = [l for l in pre if l.startswith('THINK')]
    for l in says[-1:]: print(' ', l[:220])
    tools = [l for l in pre if not l.startswith(('SAY', 'THINK'))]
    t = re.sub(r'^advisor-mcp consulted \(model \w+, session transcript\) \| ', '', r['adv']['text'] or '')
    print(' ADV:', t[:advn].replace('\n', ' '))
    print(' POST:')
    for l in [x for x in r['post'] if x.startswith(('SAY','THINK'))][:2]: print('   ', l[:260])
    print('    ACT:', ' | '.join(x[:60] for x in r['post'] if not x.startswith(('SAY','THINK')))[:420])
