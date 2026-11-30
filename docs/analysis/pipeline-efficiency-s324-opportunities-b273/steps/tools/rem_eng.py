import json, collections, datetime as dt, statistics
O = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
B1 = T("2026-11-26T01:31:02Z")   # 0.1248.0 installed 11-25 20:31 EST (0.1246.0 included)
B2 = T("2026-11-27T01:08:09Z")   # 0.1260.0 installed 11-26 20:08 EST (carries 0.1261? no: 0.1260.0); 0.1265.0 at 20:43
def bucket(t):
    return "A <0.1248 (before 0.1246.0 reached)" if t < B1 else ("B 0.1248-0.1259" if t < B2 else "C >=0.1260")
sp = [json.loads(l) for l in open(O + "spawns.jsonl")]
for role in ("remediator", "adversary"):
    print("==", role)
    for S in (323, 324):
        by = collections.defaultdict(list)
        for x in sp:
            if x["sprint"] != S or x["role"] != role: continue
            k = bucket(T(x["start"])) if S == 324 else "s323 (0.1177-0.1195)"
            by[(k, "planning" if x["step"].split("[")[0] in ("requirements", "stories-test-strategy", "architecture", "carry-over-evaluation") else "other")].append(x)
        for k, L in sorted(by.items()):
            m = [x["minutes"] for x in L]
            print(f"s{S} {k[0]:38} {k[1]:8} n={len(L):4d} hours={sum(m)/60:5.1f} median={statistics.median(m):5.1f} p90={sorted(m)[int(.9*len(m))]:5.1f} usd={sum(x['usd'] for x in L):6.0f} per={sum(x['usd'] for x in L)/len(L):.2f}")
