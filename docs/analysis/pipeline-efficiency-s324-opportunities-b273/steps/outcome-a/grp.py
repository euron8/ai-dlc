import sys, csv, importlib.util
D = sys.argv[1]
spec = importlib.util.spec_from_file_location('rollc', D + '/rollcopy/roll.py')
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
rows = list(csv.DictReader(open(D + '/outcopy/steps.csv')))
HM = {seat: m.hosted_mix(rows, seat) for seat in ('lead', 'sub')}
groups = [
    ('whole pipeline bucket', 'pipeline', None),
    ('implementation + gate[implementation]', 'pipeline', {'implementation', 'gate[implementation]'}),
    ('implementation', 'pipeline', {'implementation'}),
    ('gate[implementation]', 'pipeline', {'gate[implementation]'}),
]
pops = [('s320', (320,)), ('s321', (321,)), ('s322', (322,)), ('s323', (323,)), ('s324', (324,)),
        ('b244 pin proxy s318-s322 not computed', ())]
for label, bucket, steps in groups:
    print('--', label)
    for pl, ns in pops[:5]:
        sn = sum(m.STORIES[n] for n in ns)
        T = m.seat_sum(rows, HM, bucket, steps, set(ns))
        print(f'   {pl} ({sn} stories) ABS: el {T["el"]:.2f} h gap {T["gap"]:.2f} h; $e lead {T["lead$e"]:.1f} sub {T["sub$e"]:.1f} total {T["lead$e"]+T["sub$e"]:.1f}; API lead {T["lead$"]:.1f} sub {T["sub$"]:.1f}; tok {(T["leadtok"]+T["subtok"])/1e6:.1f}M; lead act {T["act"]:.2f} h sub act {T["subh"]:.2f} h')
        print('        PER STORY: ' + m.seat_line(T, sn))
