"""Latency histogram of wakes per mode from a wakes.sh detail section. usage: lat.py <wakes.run> <section header substring>"""
import sys, re, collections
lines = open(sys.argv[1]).read().split("\n")
on = False; rows = []
for l in lines:
    if l.startswith("== "): on = (sys.argv[2] in l); continue
    if not on: continue
    p = l.split()
    if len(p) == 6 and re.match(r"\d\d:\d\d:\d\d$", p[1]):
        rows.append(p)
def sec(t): h, m, s = map(int, t.split(":")); return h * 3600 + m * 60 + s
res = collections.defaultdict(collections.Counter)
cap = collections.defaultdict(list)
for sess, t, rec, mode, bg, w in rows:
    if bg != "bg": res[mode]["fg"] += 1; continue
    if w == "-": res[mode]["no-wake"] += 1; continue
    d = (sec(w) - sec(t)) % 86400
    k = "<=2s" if d <= 2 else ("3-299s" if d < 300 else ("300-579s" if d < 580 else ("cap580-620s" if d <= 620 else ">620s")))
    res[mode][k] += 1
    res[mode]["n"] += 1
for m, c in sorted(res.items()): print(m, dict(c))
print("distinct records with a join:", len({(r[0], r[2]) for r in rows}))
