import sys, json, collections
# usage: sessions.py OUT_DIR engine-timeline.txt   (engine file unused here; kept for a uniform interface)
out = sys.argv[1]
segs = [json.loads(l) for l in open(out + '/segs.jsonl')]
units = [json.loads(l) for l in open(out + '/units.jsonl')]
L = sorted([u for u in units if u['sprint'] == 324 and u['kind'] == 'lead'], key=lambda u: u['first'])
act = collections.defaultdict(float); opw = collections.defaultdict(float); day = collections.defaultdict(lambda: [0.0, 0.0, 0.0])
for x in segs:
    if x['sprint'] == 324 and x['kind'] == 'lead':
        act[x['unit']] += x['active'] / 3600; opw[x['unit']] += x['op_wait'] / 3600
        d = day[x['first'][:10]]; d[0] += x['active'] / 3600; d[1] += x['op_wait'] / 3600; d[2] += x['agent_wait'] / 3600
def kind(u):
    k = u['skills']
    if 'ai-dlc' in k or 'bmad-spec' in k: return 'P'
    if 'ai-dlc-update' in k: return 'U'
    return 'O'
cnt = collections.Counter(); hrs = collections.defaultdict(float); comp = collections.defaultdict(int)
print('session first last kind active_h op_wait_h compactions')
for u in L:
    k = kind(u); cnt[k] += 1; hrs[k] += act[u['unit']]; comp[k] += u['compactions']
    print(u['unit'][:8], u['first'][5:16], u['last'][5:16], k, '%.2f' % act[u['unit']], '%.2f' % opw[u['unit']], u['compactions'])
print('sessions', len(L), dict(cnt))
print('active h by kind', {k: round(v, 1) for k, v in hrs.items()})
print('compactions: pipeline', comp['P'], 'all', sum(comp.values()))
print('op_wait h total (sum of lead segs, sprint 324)', round(sum(opw.values()), 1))
print('per UTC day [active, op_wait, agent_wait] h')
for k in sorted(day): print(k, [round(v, 1) for v in day[k]])
