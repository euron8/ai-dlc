import json, re
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/"
A = [json.loads(l) for l in open(D + "admlines.jsonl")]
SP = {}
for l in open("/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl"):
    x = json.loads(l); SP[x["unit"]] = x
for a in sorted(A, key=lambda a: a["ts"]):
    if a["sprint"] != 324 or a["tool"] == "Read": continue
    for ln in a["lines"]:
        if "REFUSED" in ln and ("predicate" in ln or "headroom" in ln or "admission: REFUSED" in ln):
            s = SP.get(a["unit"], {})
            print(a["ts"][:19], a["kind"], s.get("role", "lead"), (s.get("description") or "")[:35], f"{s.get('minutes')}min", "|", ln[:170]); break
