import csv, json, collections
def agg(v):
    C = collections.Counter(); S = collections.Counter()
    for r in csv.DictReader(open(v + '/steps.csv')):
        C[r['sprint']] += sum(float(x or 0) for k, x in r.items() if k.startswith('lead_') and k.endswith('_calls'))
    for l in open(v + '/spawns.jsonl'): S[str(json.loads(l)['sprint'])] += 1
    return C, S
a = agg('v_off'); b = agg('v_on_EXTRACT_RELABEL')
print('RELABEL-only vs all-off, sprint: calls off/on, spawns off/on')
for s in sorted(a[0]): print(s, int(a[0][s]), int(b[0][s]), a[1][s], b[1][s], 'EQUAL' if (a[0][s], a[1][s]) == (b[0][s], b[1][s]) else 'DIFF')
print('total calls', int(sum(a[0].values())), int(sum(b[0].values())), 'spawns', sum(a[1].values()), sum(b[1].values()))
print('control: steps rows off/on', sum(1 for _ in open('v_off/steps.csv')), sum(1 for _ in open('v_on_EXTRACT_RELABEL/steps.csv')), '(differ => relabel did move rows)')
