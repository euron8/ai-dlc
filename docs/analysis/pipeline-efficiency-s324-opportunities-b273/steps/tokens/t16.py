import sys, collections, statistics
from datetime import datetime
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import D5
def ts(x): return datetime.fromisoformat(x.replace('Z', '+00:00')).timestamp()
for s in (323, 324):
    R = [r for r in load(s) if r['calls']]
    by = collections.defaultdict(list)
    for r in R: by[r['role']].append(r)
    wasted = 0.0; nlate = 0; hit = 0
    rows = []
    for role, v in by.items():
        v.sort(key=lambda r: r['start']); h = []; m = []; cwf = 0.0
        for i, r in enumerate(v):
            c = r['calls'][0]; F = c[1] + c[2] + c[3]
            frac = c[3] / F if F else 0
            gapok = i > 0 and ts(r['start']) - ts(v[i-1]['start']) < 240
            (h if gapok else m).append(frac)
            if gapok:
                nlate += 1
                # tokens written at call 1 beyond the brief (assume brief 5K tokens) that an identical prefix would have read
                extra = max(0, c[2] - 6000); a, b, cr_, cw_ = r['p']
                wasted += extra * (D5.get(r['model'], 0) - cr_) / 1e6
        rows.append((role, len(v), statistics.median(h) if h else None, len(h), statistics.median(m) if m else None))
    print(f's{s}: later-sibling first calls (same role, start <240 s after previous same-role spawn): {nlate}; cw beyond 6K tokens, premium over cache-read ${wasted:.1f}')
    for row in sorted(rows, key=lambda x: -x[1])[:10]:
        print(f'   {row[0]:22s} n {row[1]:4d} call-1 cache-read share: after-recent-sibling {row[2] if row[2] is None else round(row[2],2)} (n {row[3]}) | otherwise {row[4] if row[4] is None else round(row[4],2)}')
