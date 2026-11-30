import csv, json, collections, sys
S = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/"
def f(x):
    try: return float(x)
    except: return 0.0
for name in ("out.efQCR6", "outoff.yzxEqK", "out0b.C8MPoG"):
    rows = list(csv.DictReader(open(S + name + "/steps.csv")))
    print("==", name)
    for n in ("321", "322", "323", "324"):
        R = [r for r in rows if r["sprint"] == n and r["bucket"] == "ai-dlc-update"]
        if not R: print(n, "none"); continue
        act = sum(f(r["active_h"]) for r in R); el = sum(f(r["elapsed_h"]) for r in R)
        aw = sum(f(r["agent_wait_h"]) for r in R); ow = sum(f(r["op_wait_h"]) for r in R)
        cp = sum(f(r["compactions"]) for r in R); hu = sum(f(r["humans"]) for r in R)
        lc = sum(f(v) for r in R for k, v in r.items() if k.startswith("lead_") and k.endswith("_calls"))
        sc = sum(f(v) for r in R for k, v in r.items() if k.startswith("sub_") and k.endswith("_calls"))
        print(f"s{n}: lead active {act:.2f} h, elapsed {el:.2f} (agent wait {aw:.2f} + op wait {ow:.2f}), lead calls {lc:.0f}, sub calls {sc:.0f}, compactions {cp:.0f}, humans {hu:.0f}")
u = [json.loads(l) for l in open(S + "out.efQCR6/units.jsonl")]
print("unit keys:", sorted(u[0].keys()))
c = collections.Counter(); sk = collections.Counter()
for x in u:
    if x.get("kind") == "lead" and "ai-dlc-update" in json.dumps(x.get("skills", x.get("skill", ""))):
        c[x.get("sprint")] += 1
print("lead update units by sprint:", sorted(c.items()))
