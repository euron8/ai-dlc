"""per-story sum of the named pipeline steps from roll.py --seats output. usage: grp4.py <roll.seats.txt> <sprints> <step,step,...>"""
import re, sys
PAT = re.compile(r"^\s+s(\d+) pipeline ([\w\[\]-]+) \((\d+) stories\): ([\d.]+) h gap-inclusive \(gap ([\d.]+) h\), token-equivalent \$([\d.]+)(?: \(API \$([\d.]+)\))?, ([\d.]+)M tokens; lead active ([\d.]+) h, lead \$([\d.]+)(?: \(API \$[\d.]+\))?, subagent active ([\d.]+) h, subagent \$([\d.]+)")
want = [int(x.lstrip("s")) for x in sys.argv[2].split(",")]
steps = sys.argv[3].split(",")
tot = {}; seen = {}
for l in open(sys.argv[1]):
    m = PAT.match(l)
    if not m: continue
    sp, st = int(m.group(1)), m.group(2)
    if sp not in want or st not in steps: continue
    v = [float(m.group(i) or m.group(6)) if i == 7 else float(m.group(i)) for i in (4, 5, 6, 7, 8, 9, 10, 11, 12)]
    t = tot.setdefault(sp, [int(m.group(3)), [0.0] * 9]); t[1] = [a + b for a, b in zip(t[1], v)]
    seen.setdefault(sp, []).append(st)
N = ["gap-incl h", "gap h", "tok-eq $", "API $", "M tokens", "lead act h", "lead $", "sub act h", "sub $"]
for sp in want:
    if sp not in tot: print("s%d: NO LINES" % sp); continue
    n, v = tot[sp]
    print("s%d (%d stories) steps %s: " % (sp, n, sorted(seen[sp])) + "; ".join("%s %.2f" % (a, b) for a, b in zip(N, v)))
