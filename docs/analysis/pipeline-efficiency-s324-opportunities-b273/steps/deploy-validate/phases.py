import collections, datetime
def P(ts): return datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S")
D = "2026-11-29T"
ph = [("0 entry+precheck", "13:38:01"), ("1 await sprint-PR approval", "13:39:17"), ("2 pre-merge, 3 pushes, merge, record", "13:56:09"),
      ("3 deploy agg/ui/cdk (+916 ask)", "14:07:17"), ("4 rebalancer (idle seat + tunnel seat)", "14:23:34"), ("5 smoke#1+record", "14:38:56"),
      ("6 3b probe seat", "14:46:45"), ("7 4 playwright seat", "15:00:57"), ("8 4b two seats", "15:13:02"), ("9 PVC write", "15:50:39"),
      ("10 decisions loop (4 seats, smoke#2)", "15:52:00"), ("11 final validate+route", "18:29:30"), ("end", "18:38:46")]
rows = []
for l in open("e666.calls.tsv"):
    p = l.rstrip("\n").split("\t")
    if len(p) >= 7 and p[2] != "-1" and D + "13:38:01" <= p[0] <= D + "18:38:46":
        rows.append(p)
for i in range(len(ph) - 1):
    a, b = D + ph[i][1], D + ph[i + 1][1]
    rr = [r for r in rows if a <= r[0] < b]
    c = collections.Counter(r[3].replace("mcp__plugin_context-mode_context-mode__", "ctx_").replace("mcp__advisor__", "") for r in rr)
    mins = (P(b) - P(a)).total_seconds() / 60
    print("%-40s %6.1f min  calls %3d  %s" % (ph[i][0], mins, len(rr), dict(c.most_common(5))))
print("total calls", len(rows))
