import pickle, collections
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
rows, usage = pickle.load(open(open(R + 'dump_on.path').read().strip() + '/rows.pkl', 'rb'))
A = collections.Counter(); N = collections.Counter(); Ty = collections.Counter(); L = collections.Counter()
for r in rows:
    if r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] == 'o' and r['why'] == 'pause' and r['gap'] <= 300:
        A[r['s'][:8]] += r['gap']; N[r['s'][:8]] += 1; Ty[(r['ty'], r['tr'])] += r['gap']; L[r['step']] += r['gap']
print({k: (round(v / 3600, 2), N[k]) for k, v in A.items()})
print({str(k): round(v / 3600, 2) for k, v in Ty.items()})
print({k: round(v / 3600, 2) for k, v in L.items()})
