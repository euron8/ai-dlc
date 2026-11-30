import json, collections
S = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/"
for name in ("outoff.yzxEqK", "out.efQCR6"):
    units = [json.loads(l) for l in open(S + name + "/units.jsonl")]
    upd = {}
    for x in units:
        if x.get("kind") == "lead" and "ai-dlc-update" in json.dumps(x.get("skills", "")):
            upd[x["unit"]] = x["sprint"]
    print("==", name, "update lead units by sprint:", sorted(collections.Counter(upd.values()).items()))
    sess8 = {k[:8]: v for k, v in upd.items()}
    sp = [json.loads(l) for l in open(S + name + "/spawns.jsonl")]
    c = collections.Counter(); usd = collections.Counter()
    for s in sp:
        if s["sess"][:8] in sess8:
            n = sess8[s["sess"][:8]]; c[n] += 1; usd[n] += s.get("usd", 0)
    print("spawns from update sessions by sprint (count, usd):", {n: (c[n], round(usd[n], 2)) for n in sorted(c)})
    ask = collections.Counter(); lat = collections.Counter(); skl = collections.Counter(); calls = collections.Counter()
    for l in open(S + name + "/tools.jsonl"):
        t = json.loads(l)
        if t.get("kind") != "lead" or t.get("sess") not in upd: continue
        n = upd[t["sess"]]; calls[n] += 1
        if t["tool"] == "AskUserQuestion": ask[n] += 1; lat[n] += t.get("lat", 0)
        if t["tool"] == "Skill": skl[n] += 1
    print("lead tool calls in update sessions:", dict(sorted(calls.items())))
    print("AskUserQuestion calls / wait min:", {n: (ask[n], round(lat[n] / 60)) for n in sorted(upd.values()) if n in ask})
    print("Skill tool calls:", dict(sorted(skl.items())))
