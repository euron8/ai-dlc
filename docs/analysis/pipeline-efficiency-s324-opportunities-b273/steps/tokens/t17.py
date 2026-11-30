import csv, collections, json
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
def f(x):
    try: return float(x or 0)
    except: return 0.0
rows = list(csv.DictReader(open(S + 'steps.csv')))
models = ['deepseek41', 'qwen38flash']
for sp in ('323', '324'):
    c = sum(f(r[f'lead_{m}_calls']) for r in rows if r['sprint'] == sp and r['bucket'] == 'pipeline' for m in models)
    t = sum(f(r[f'lead_{m}_{k}']) for r in rows if r['sprint'] == sp and r['bucket'] == 'pipeline' for m in models for k in ('cr', 'cw', 'in', 'out'))
    print(f'LEAD pipeline s{sp}: calls {c:.0f} tokens {t/1e9:.2f}B tokens/call {t/c/1e3:.0f}K')
h = list(csv.DictReader(open(S + 'hooks.csv')))
for kind in ('lead', 'sub'):
    for sp in ('323', '324'):
        d = collections.defaultdict(lambda: [0, 0])
        for r in h:
            if r['sprint'] == sp and r['kind'] == kind and r['att'] == 'hook_additional_context':
                d[r['hook']][0] += int(r['firings']); d[r['hook']][1] += int(r['bytes_total'])
        print('HOOKS', kind, sp, 'KB', round(sum(v[1] for v in d.values()) / 1e3), [(k, v[0], round(v[1] / 1e3)) for k, v in sorted(d.items(), key=lambda kv: -kv[1][1])[:4]])
d = collections.defaultdict(int)
for l in open(S + 'spawns.jsonl'):
    r = json.loads(l)
    if r['sprint'] in (323, 324) and r['model_ran'] == 'opus' and r['step'].split('[')[0] in ('gate-validation', 'implementation'):
        d[(r['step'].split('[')[0], r['role'], r['sprint'])] += r['calls']
for k in sorted({(a, b) for a, b, c in d}): print('OPUS calls', k, d.get((k[0], k[1], 323), 0), d.get((k[0], k[1], 324), 0))
