import sys, datetime
def P(ts): return datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S")
prev = None; prevl = ""; tot = 0
for l in open(sys.argv[1]):
    if not l[:4] == "2026":
        continue
    ts = l[:19]
    if prev is not None:
        g = (P(ts) - P(prev)).total_seconds()
        if g >= float(sys.argv[2]):
            tot += g
            print("%s -> %s  %5.0fs  | %s || %s" % (prev[11:], ts[11:], g, prevl[20:110].strip(), l[20:110].strip()))
    prev = ts; prevl = l
print("total in gaps >=", sys.argv[2], ":", tot / 60, "min")
