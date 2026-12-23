import sys, re, collections
R = sys.argv[1] + '/'; D = sys.argv[2]
sys.path.insert(0, R)
import tables_lib as t
SP = [321, 322, 323, 324, 325, 326]
roll = open(R + D + '/roll.txt').read().splitlines()
info = {}
for l in roll:
    m = re.match(r'^s(\d+) TOTAL elapsed ([\d.]+)h .*?API \$(\d+) \(lead (\d+) sub (\d+)\) \| token-eq (\$[\d,]+|PENDING)', l)
    if m:
        sp = int(m.group(1)); st = re.search(r'per story \((\d+)\): ([\d.]+)h, API \$([\d.]+)', l)
        info[sp] = dict(el=float(m.group(2)), api=int(m.group(3)), lead=int(m.group(4)), subapi=int(m.group(5)), te=m.group(6), n=int(st.group(1)) if st else 1, ps=float(st.group(2)) if st else None, apis=float(st.group(3)) if st else None)
T = {sp: t.build(R + D, R + D, True, sp) for sp in SP}
tot = {}
for sp in SP:
    c = collections.Counter()
    for k in t.ROWS:
        for key, v in T[sp][k].items(): c[key] += v
    tot[sp] = c
h = lambda x: x / 3600
def row(label, f): print('| ' + label + ' | ' + ' | '.join(f(sp) for sp in SP) + ' |')
print('| | ' + ' | '.join('s%d' % s for s in SP) + ' |'); print('|---|' + '--:|' * len(SP))
row('Stories (roll.py)', lambda s: str(info[s]['n']))
row('In-session hours (gap-inclusive)', lambda s: '%.1f' % h(tot[s]['el']))
row('of which lead model generating', lambda s: '%.1f' % h(tot[s]['a:model']))
row('of which lead tool execution', lambda s: '%.1f' % h(tot[s]['a:tool']))
row('of which lead idle, no agent running', lambda s: '%.1f' % h(tot[s]['a:idle']))
row('of which lead waiting on running agents (<5 min)', lambda s: '%.1f' % h(tot[s]['a:waitag']))
row('of which operator wait', lambda s: '%.1f' % h(tot[s]['o']))
row('of which long waits on agents (>5 min)', lambda s: '%.1f' % h(tot[s]['g']))
row('class sum - elapsed (h)', lambda s: '%.4f' % h(tot[s]['a:model'] + tot[s]['a:tool'] + tot[s]['a:idle'] + tot[s]['a:waitag'] + tot[s]['o'] + tot[s]['g'] - tot[s]['el']))
row('Hours per story', lambda s: '%.1f' % (h(tot[s]['el']) / info[s]['n']))
row('Hours per story w/o operator and long agent waits', lambda s: '%.2f' % ((h(tot[s]['el']) - h(tot[s]['o']) - h(tot[s]['g'])) / info[s]['n']))
row('Subagent $ 1 h / 5 min cache write (spawn-joined)', lambda s: '%.1f / %.1f' % (tot[s]['d1'], tot[s]['d5']))
row('roll.py API $ (lead hosted + subagents, tiered)', lambda s: '%d (lead %d + sub %d)' % (info[s]['api'], info[s]['lead'], info[s]['subapi']))
row('Token-equivalent $', lambda s: info[s]['te'])
row('Spawns (pipeline bucket)', lambda s: '%d' % tot[s]['n'])
row('Lead calls', lambda s: '%d' % tot[s]['calls'])
row('Lead compactions (pipeline sessions)', lambda s: '%d' % tot[s]['comp'])
