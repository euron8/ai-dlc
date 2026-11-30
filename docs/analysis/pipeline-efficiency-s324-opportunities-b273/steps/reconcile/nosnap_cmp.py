import sys, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS')
import tables as t
R = t.R
NS = open(R + "dump_fix.path").read().strip()
for sp in (323, 324):
    Tn = t.build(NS, t.OO, True, sp)
    print('NO-SNAP s%d' % sp)
    for k in t.ROWS:
        n = Tn[k]
        if n['el']: print(f"  {k:24} el {t.h(n['el']):5.1f} lead-own {t.h(n['a:model']+n['a:tool']):4.1f} op {t.h(n['o']):4.1f} long {t.h(n['g']):4.1f} calls {n['calls']:5d} comp {n['comp']}")
