import pickle, json, re, collections, sys
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
ON = open(R + 'dump_on.path').read().strip()
rows, usage = pickle.load(open(ON + '/rows.pkl', 'rb'))
# label transitions in s323 pipeline sessions, deploy-validate -> retro
sess = collections.defaultdict(list)
for r in rows:
    if r['sp'] == 323 and r['bk'] == 'pipeline': sess[r['s']].append(r)
for s, rs in sess.items():
    prev = None
    for i, r in enumerate(rs):
        if r['step'] != prev:
            if prev is not None and ('deploy' in prev or 'retro' in r['step']): print(s[:8], i, r['t'], prev, '->', r['step'])
            prev = r['step']
