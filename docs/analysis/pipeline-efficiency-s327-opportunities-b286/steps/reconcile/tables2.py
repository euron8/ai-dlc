"""tables2.py RDIR: per-step tables s323-s326 from v_defaults (corrected), v_off (all switches off), v_on_EXTRACT_EDGES (old instrument, edges derived)."""
import sys, os, collections
R = sys.argv[1] + '/'
sys.path.insert(0, R)
import tables_lib as t
for d in ('v_defaults', 'v_off', 'v_on_EXTRACT_EDGES'):
    if not os.path.exists(R + d + '/rows.pkl'): raise SystemExit('run agg.py on ' + d)
sprints = [int(x) for x in sys.argv[2].split(',')] if len(sys.argv) > 2 else [323, 324, 325, 326]
for sp in sprints:
    Tn = t.build(R + 'v_defaults', R + 'v_defaults', True, sp)
    t.newtable(sp, Tn)
    for nm, d in (('all switches off (hand edges)', 'v_off'), ('edges derived only', 'v_on_EXTRACT_EDGES')):
        To = t.build(R + d, R + d, False, sp)
        print('\n#### old = ' + nm)
        t.oldnew(sp, To, Tn)
