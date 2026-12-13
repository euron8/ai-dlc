import csv, sys, glob, os
for v in ['w_p1_new7off'] + sorted(glob.glob('w_p1_add_*')) + ['w_p1_def'] + sorted(glob.glob('w_p1_drop_*')):
    v = os.path.basename(v)
    c = {'pipeline': 0.0, 'ai-dlc-update': 0.0}; comp = {'pipeline': 0.0, 'ai-dlc-update': 0.0}; sub = 0.0
    for r in csv.DictReader(open(v + '/steps.csv')):
        if r['sprint'] != '324' or r['bucket'] not in c: continue
        c[r['bucket']] += sum(float(x or 0) for k, x in r.items() if k.startswith('lead_') and k.endswith('_calls'))
        comp[r['bucket']] += float(r['compactions'])
    print(f"{v:42s} s324 pipeline calls {c['pipeline']:.0f} comp {comp['pipeline']:.0f} | update-bucket calls {c['ai-dlc-update']:.0f} comp {comp['ai-dlc-update']:.0f}")
