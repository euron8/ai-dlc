import json, collections
O = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
acc = collections.defaultdict(lambda: collections.defaultdict(lambda: [0.0, 0.0, 0]))
for l in open(O + "classes.jsonl"):
    d = json.loads(l)
    if d["step"] == "deploy-validate" and d["kind"] == "lead" and d["sprint"] in (321, 322, 323, 324) and not d["unit"].startswith("422c8903"):
        a = acc[d["sprint"]][d["cls"]]
        a[0] += d["active"]; a[1] += d["gap"]; a[2] += d["calls"]
for s in sorted(acc):
    print("sprint", s)
    for c, (a, g, n) in sorted(acc[s].items(), key=lambda x: -x[1][0]):
        print("  %-24s active %6.1f min  gap %6.1f min  calls %5d" % (c, a / 60, g / 60, n))
    print("  TOTAL active %.1f min calls %d" % (sum(v[0] for v in acc[s].values()) / 60, sum(v[2] for v in acc[s].values())))
