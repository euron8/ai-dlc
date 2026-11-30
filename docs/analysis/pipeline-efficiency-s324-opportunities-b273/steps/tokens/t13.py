import json, os, collections, statistics
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
u = [json.loads(l) for l in open(S + 'units.jsonl')]
for sp in ('323', '324'):
    L = [r for r in u if r['kind'] == 'lead' and str(r['sprint']) == sp]
    f0 = []; shp = []; sizes = []
    for r in L:
        f = P + r['sess'] + '.jsonl'
        if not os.path.exists(f): continue
        first = None; shape = None; mx = 0; nc = 0; prevmax = 0; drops = 0; last = 0
        for line in open(f):
            try: o = json.loads(line)
            except: continue
            t = o.get('type')
            if t == 'api-request-shape' and shape is None: shape = o['shape']
            if t == 'assistant':
                us = o['message'].get('usage') or {}
                ctx = us.get('input_tokens', 0) + us.get('cache_creation_input_tokens', 0) + us.get('cache_read_input_tokens', 0)
                if ctx == 0: continue
                if first is None: first = ctx
                if last > 80000 and ctx < 0.5 * last: drops += 1
                last = ctx; mx = max(mx, ctx); nc += 1
        if first: f0.append((first, mx, nc, drops, r['compactions']))
        if shape: shp.append((len(json.dumps(shape.get('tools', []))), sum(len(x.get('text', '')) for x in shape.get('system', []))))
    print(sp, 'lead sessions', len(L), 'with transcripts', len(f0), 'median first-call ctx', statistics.median(x[0] for x in f0) if f0 else None, 'median max ctx', statistics.median(x[1] for x in f0) if f0 else None, 'context drops(>50%, from >80K)', sum(x[3] for x in f0), 'recorded compactions', sum(int(x[4]) for x in f0), 'shape tools/sys bytes median', statistics.median(x[0] for x in shp) if shp else None, statistics.median(x[1] for x in shp) if shp else None, 'n shapes', len(shp))
