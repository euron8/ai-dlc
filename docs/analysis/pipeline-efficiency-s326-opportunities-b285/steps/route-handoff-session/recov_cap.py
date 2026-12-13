#!/usr/bin/env python3 -I
"""Capped recovery stats from recov_pipeline.json: windows over CAP s are idle/operator gaps, reported apart."""
import json, statistics as S
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
R = json.load(open(D + 'recov_pipeline.json'))
CAP = 600
for sp in ('323', '324', '325', '326'):
    r = R[sp]
    A = [x['a_s'] for x in r if x['a_s'] is not None]
    B = [x['b_s'] for x in r if x['b_s'] is not None]
    Ac = [a for a in A if a <= CAP]; Bc = [b for b in B if b <= CAP]
    big = [round(a) for a in A if a > CAP]; bigb = [round(b) for b in B if b > CAP]
    print('s%s n %d | A<=%d: n %d median %.0f mean %.1f sum %.2f h | A over cap %s | B<=%d: n %d median %.0f mean %.1f sum %.2f h | B over cap %s' % (
        sp, len(r), CAP, len(Ac), S.median(Ac), S.mean(Ac), sum(Ac) / 3600, big, CAP, len(Bc), S.median(Bc), S.mean(Bc), sum(Bc) / 3600, bigb))
    ex = sum(1 for x in r if x['rn'].get('step'))
    print('   calls in A mean %.1f; compactions whose window-A read a step file: %d of %d; advisor first30 %d' % (S.mean(x['a_calls'] for x in r), ex, len(r), sum(1 for x in r if x['adv'] and x['adv'] <= 30)))
