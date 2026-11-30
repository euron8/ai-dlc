import csv, json, collections, re, sys
S = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
rows = list(csv.DictReader(open(S + "steps.csv")))
GR = {"sprint-review": ["sprint-review", "gate-validation[sprint-review]"],
      "deploy-validate": ["deploy-validate", "gate-validation[deploy-validate]"],
      "retro": ["retro", "gate-validation[retro]"]}
sp = [json.loads(l) for l in open(S + "spawns.jsonl")]
seg = [json.loads(l) for l in open(S + "segs.jsonl")]
def f(x):
    try: return float(x)
    except: return 0.0
print("group sprint | elapsed active agentwait opwait compactions humans leadcalls | spawns subUSD subMin | first..last (segs)")
for g, steps in GR.items():
    for n in ("322", "323", "324"):
        R = [r for r in rows if r["sprint"] == n and r["bucket"] == "pipeline" and r["step"] in steps]
        el = sum(f(r["elapsed_h"]) for r in R); ac = sum(f(r["active_h"]) for r in R)
        aw = sum(f(r["agent_wait_h"]) for r in R); ow = sum(f(r["op_wait_h"]) for r in R)
        cp = sum(f(r["compactions"]) for r in R); hu = sum(f(r["humans"]) for r in R)
        lc = sum(f(v) for r in R for k, v in r.items() if k.startswith("lead_") and k.endswith("_calls"))
        SP = [s for s in sp if str(s["sprint"]) == n and s["step"] in steps]
        usd = sum(s.get("usd", 0) for s in SP); mins = sum(s.get("minutes", 0) for s in SP)
        SG = [x for x in seg if str(x["sprint"]) == n and x["step"] in steps and x.get("kind") == "lead"]
        fi = min((x["first"] for x in SG), default="-"); la = max((x["last"] for x in SG), default="-")
        print(f"{g:16} s{n} | {el:6.2f} {ac:6.2f} {aw:6.2f} {ow:6.2f} {cp:4.0f} {hu:4.0f} {lc:6.0f} | {len(SP):4d} ${usd:8.2f} {mins:7.1f} | {fi[:16]} .. {la[:16]}")
