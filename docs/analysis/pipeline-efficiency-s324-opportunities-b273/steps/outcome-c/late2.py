import json, collections
S = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
seg = [json.loads(l) for l in open(S + "segs.jsonl")]
GR = {"sprint-review": ["sprint-review", "gate-validation[sprint-review]"],
      "deploy-validate": ["deploy-validate", "gate-validation[deploy-validate]"],
      "retro": ["retro", "gate-validation[retro]"]}
for g, st in GR.items():
    d = collections.defaultdict(lambda: [0.0, 0])
    for x in seg:
        if str(x["sprint"]) == "324" and x["step"] in st and x.get("kind") == "lead":
            k = x["first"][:13]
            d[k][0] += (x["active"] + x.get("gap", 0)) / 3600; d[k][1] += 1
    print(g, {k: (round(v[0], 2), v[1]) for k, v in sorted(d.items())})
