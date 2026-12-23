import os, pickle, collections, re
D = os.path.dirname(os.path.abspath(__file__))
C, ids, inp, out, T = pickle.load(open(D + "/s327.pkl", "rb"))
def norm(t):
    t = re.sub(r"/[\w./-]+/", "", t)
    t = re.sub(r"\d+", "N", t)
    return t[:110].replace("\n", " | ")
G = collections.defaultdict(collections.Counter); n = collections.Counter()
for i, (t, e, ts) in out.items():
    if e:
        nm = inp[i][0]; n[nm] += 1; G[nm][norm(t)] += 1
print("errors", sum(n.values()), "of", len(out), dict(n))
for nm in n:
    print("==", nm)
    for k, v in G[nm].most_common(14 if nm in ("Bash", "Read") else 4): print(v, k)
# non-error results that carry refusal text
H = collections.Counter()
for i, (t, e, ts) in out.items():
    if e: continue
    for l in t.split("\n"):
        m = re.match(r"\s*(FAIL(?:ED)?\b[^:]{0,20}|REFUSE[D]?\b[^:]{0,20}|BLOCK(?:ED)?\b|DENIED\b|ERROR\b|([\w-]+(?:\.sh)?): (?:FAIL|REFUS|ERROR))", l)
        if m and inp[i][0] == "Bash":
            sc = re.findall(r"scripts/ai-dlc/([\w.-]+)\.sh", inp[i][1].get("command", ""))
            H[(sc[0] if sc else "-", norm(l)[:80])] += 1; break
print("== non-error bash results with FAIL/REFUSE lines", sum(H.values()))
for k, v in H.most_common(40): print(v, k)
