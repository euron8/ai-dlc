import re, glob, os
vs = ['v_off'] + sorted(glob.glob('v_on_*')) + ['v_defaults']
print('variant | ' + ' | '.join('s%d h/$' % s for s in range(321, 327)))
for v in vs:
    v = os.path.basename(v); d = {}
    for l in open(v + '/roll.txt'):
        m = re.match(r'^s(\d+) TOTAL elapsed ([\d.]+)h .*?API \$(\d+)', l)
        if m: d[int(m.group(1))] = (m.group(2), m.group(3))
    print(v.replace('v_on_', 'on ').replace('v_', ''), '| ' + ' | '.join('%s/%s' % d.get(s, ('-', '-')) for s in range(321, 327)))
