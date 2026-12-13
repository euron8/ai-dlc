import csv, json, sys, collections
O = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
rows = list(csv.DictReader(open(O + "steps.csv")))
print([k for k in rows[0].keys() if not k.startswith("lead_")])
for r in rows:
    if r["sprint"] in ("321", "322", "323", "324") and "deploy" in r["step"]:
        print({k: v for k, v in r.items() if not k.startswith("lead_") or k.endswith("_calls")})
print(sorted(set(r["step"] for r in rows if r["sprint"] == "324")))
