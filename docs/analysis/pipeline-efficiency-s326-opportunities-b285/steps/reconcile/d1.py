import csv, json, collections, sys, datetime as dt
def tot(v):
    T = collections.defaultdict(float)
    for r in csv.DictReader(open(v + '/steps.csv')):
        if r['sprint'] == '324':
            T[r['bucket']] += float(r['elapsed_h'])
    return {k: round(x, 2) for k, x in T.items()}
for v in ('w_p1_new7off', 'w_p1_add_EXTRACT_LABEL_IN_FORCE', 'w_p1_add_EXTRACT_EDGE_CROSS', 'w_p1_def'):
    print(v, 's324 elapsed by bucket', tot(v))
# edge-cross: records now not charged in sprint-324 attributed rows
rows = [json.loads(l) for l in open('w_p1_add_EXTRACT_EDGE_CROSS/recs.jsonl')]
x = [r for r in rows if r.get('c') == 'x' and r['gap'] > 3600]
print('uncharged gaps >1h (edge cross + tails) in add_EDGE_CROSS:', len(x))
o = [json.loads(l) for l in open('w_p1_new7off/recs.jsonl')]
xo = [r for r in o if r.get('c') == 'x' and r['gap'] > 3600]
print('same in new7off:', len(xo))
ko = {(r['u'], r['t']) for r in xo}
for r in x:
    if (r['u'], r['t']) not in ko: print('newly uncharged', r['t'], round(r['gap'] / 3600, 2), 'h', r['sp'], r['ky'])
