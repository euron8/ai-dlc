import json, sys
O = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
sp = sys.argv[1]
print("SEGS")
for l in open(O + "segs.jsonl"):
    d = json.loads(l)
    if str(d["sprint"]) == sp and d["step"] == "deploy-validate":
        print(d["unit"][:8], d["kind"], d["first"], d["last"], "act %.0f opw %.0f agw %.0f gap %.0f" % (d["active"], d["op_wait"], d["agent_wait"], d["gap"]), "comp", d["compactions"], "humans", d["humans"], "lines", d["lines"])
print("SPAWNS")
tot = 0; n = 0; m = 0
for l in open(O + "spawns.jsonl"):
    d = json.loads(l)
    if str(d["sprint"]) == sp and d["step"] == "deploy-validate":
        n += 1; tot += d["usd"]; m += d["minutes"]
        print(d["unit"][-6:], d["role"], d["model_ran"], d["start"][11:19], d["end"][11:19], d["minutes"], d["calls"], d["usd"], d["description"][:70])
print("n", n, "usd", round(tot, 2), "min", round(m, 1))
