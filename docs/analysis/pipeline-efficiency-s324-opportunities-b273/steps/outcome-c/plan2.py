import json, collections
S = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
seg = [json.loads(l) for l in open(S + "segs.jsonl")]
for st in ("carry-over-evaluation", "requirements", "architecture", "stories-test-strategy", "gate-validation[stories-test-strategy]", "implementation"):
    d = collections.defaultdict(float)
    for x in seg:
        if str(x["sprint"]) == "324" and x["step"] == st and x.get("kind") == "lead":
            # attribute hours by segment first-timestamp day
            d[x["first"][:10]] += (x["active"] + x.get("gap", 0)) / 3600
    tot = sum(d.values())
    print(st, f"total {tot:.1f} h", {k: round(v, 1) for k, v in sorted(d.items())})
