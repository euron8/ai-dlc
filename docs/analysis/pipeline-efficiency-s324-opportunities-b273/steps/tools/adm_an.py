import json, re, collections, datetime as dt
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/"
A = [json.loads(l) for l in open(D + "admlines.jsonl")]
print("records", len(A), collections.Counter((a["sprint"], a["kind"]) for a in A))
OLD = re.compile(r"predicate: (\d+) x ([\d.]+) \+ (\d+) = ([\d.]+) GiB <= headroom ([\d.]+) GiB: REFUSED")
OLD2 = re.compile(r"admission: REFUSED")
# 1) control: old detector on s323 (agent, predicate line)
for S in (323, 324):
    dist = set(); cnt = 0; units = set(); readings = 0
    for a in A:
        if a["sprint"] != S: continue
        for ln in a["lines"]:
            m = OLD.search(ln)
            if m:
                dist.add((a["unit"], m.group(0))); units.add(a["unit"])
    print(f"S{S}: OLD detector distinct (agent,predicate line) refusals {len(dist)} agents {len(units)}")
    print("   results carrying 'admission: REFUSED':", sum(1 for a in A if a["sprint"] == S and any(OLD2.search(l) for l in a["lines"])))
# 2) line variants in s324
c = collections.Counter()
ex = {}
for a in A:
    if a["sprint"] != 324: continue
    for ln in a["lines"]:
        k = re.sub(r"[\d.]+", "N", ln)[:110]
        c[k] += 1; ex.setdefault(k, (a["tool"], a["cmd"][:90], ln[:230]))
for k, v in c.most_common(25):
    print(v, "|", ex[k][2][:230], "| tool", ex[k][0])
