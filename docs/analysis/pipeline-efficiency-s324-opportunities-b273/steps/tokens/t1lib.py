from lib import *
D5 = {'opus': 5, 'sonnet': 2.5, 'haiku': .125}
def dol(r, rate):
    a, b, c, d = r['p']
    m = r['model']
    w1 = sum(x[6] for x in r['calls'])
    if rate == '1h': cw = r['cw'] * d
    elif rate == '5m': cw = r['cw'] * D5.get(m, 0)
    else: cw = w1 * d + (r['cw'] - w1) * D5.get(m, 0)
    return (r['i'] * a + r['o'] * b + r['cr'] * c + cw) / 1e6
